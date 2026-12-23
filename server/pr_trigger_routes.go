package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The pull request triggers' routes, as the schedules' (schedule_routes.go):
// reading them takes a full client; creating and changing one (enabling
// it among them) takes canGrant (run_user_only): saving a trigger approves
// its template. Removing one takes the write role. Another Termote's
// browser reaches them over the bridge under the same rules. An author is given as a login and kept as GitHub's numeric
// id, read with gh when saved; a login already kept keeps its id. The
// default base a new trigger's form offers is read with gh too (GET
// default-base, a full client). A save that names the accounts the form
// showed (accounts: login and id) is refused when a login is another's now
// (pr_author_changed); one of an agent's proposal always names them
// (pr_trigger_proposal.go). Dismissing the banner of the review kind's
// triggers dropped takes the write role (DELETE legacy).

const (
	prTriggersRoute        = "/api/mux/pr-triggers"
	prTriggersLegacyRoute  = prTriggersRoute + "/legacy"
	prTriggersDefaultRoute = prTriggersRoute + "/default-base"
)

// prAuthorResolveMost bounds the time the logins of one save are read in.
var prAuthorResolveMost = 60 * time.Second

func (a *agentAPI) registerPRTriggerRoutes(mux *http.ServeMux) {
	mux.HandleFunc(prTriggersRoute, a.handlePRTriggers)
	mux.HandleFunc(prTriggersRoute+"/{id}", a.handlePRTrigger)
	mux.HandleFunc(prTriggersLegacyRoute, a.handlePRTriggersLegacy)
	mux.HandleFunc(prTriggersDefaultRoute, a.handlePRTriggersDefaultBase)
	a.registerPRProposalRoutes(mux)
	a.registerPRMatchRoutes(mux)
}

// prTriggerPRView is a pull request the trigger made a job for.
type prTriggerPRView struct {
	Number int    `json:"number"`
	Event  string `json:"event"`
	Round  int    `json:"round"`
	Head   string `json:"head"`
	Job    string `json:"job"`
	// Waiting: the job is recorded, not made yet (no workspace of the
	// repository open). JobTitle and JobState: the job as the ledger holds
	// it ("" once removed).
	Waiting  bool   `json:"waiting,omitempty"`
	JobTitle string `json:"jobTitle,omitempty"`
	JobState string `json:"jobState,omitempty"`
}

// prTriggerView is a trigger as a full client reads it: never its
// repository's path, only its folder's name and the workspace open on it.
type prTriggerView struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	RepoLabel string `json:"repoLabel"`
	Workspace string `json:"workspace,omitempty"`
	// Workspaces: every one open on it, when there are several.
	Workspaces   []string          `json:"workspaces,omitempty"`
	GHRepo       string            `json:"ghRepo,omitempty"`
	Authors      []prAuthor        `json:"authors"`
	Base         string            `json:"base"`
	Drafts       bool              `json:"drafts"`
	Rereview     bool              `json:"rereview"`
	QuietMinutes int               `json:"quietMinutes"`
	MaxRounds    int               `json:"maxRounds"`
	Prompt       string            `json:"prompt"`
	Run          scheduleRunView   `json:"run"`
	Enabled      bool              `json:"enabled"`
	Approved     bool              `json:"approved"`
	Loosens      bool              `json:"loosens,omitempty"`
	Unsupported  bool              `json:"unsupported,omitempty"`
	LastPoll     *time.Time        `json:"lastPoll,omitempty"`
	Error        string            `json:"error,omitempty"`
	PRs          []prTriggerPRView `json:"prs"`
	// Jobs: every job of the trigger in the ledger, newest first.
	Jobs    []scheduleJobRef `json:"jobs"`
	Updated string           `json:"updated"`
}

func (a *agentAPI) viewPRTrigger(t prTrigger, jobs []job, repos []groupRepo) prTriggerView {
	v := prTriggerView{ID: t.ID, Title: t.Title, RepoLabel: t.RepoLabel, Workspace: openRepoGroup(repos, t.Repo),
		Workspaces: openRepoGroups(repos, t.Repo), GHRepo: t.GHRepo,
		Authors: slices.Clone(t.Authors), Base: t.Base, Drafts: t.Drafts, Rereview: t.Rereview, QuietMinutes: t.QuietMinutes,
		MaxRounds: t.MaxRounds, Prompt: t.Prompt, Run: runViewInput(t.Run), Enabled: t.Enabled, Approved: t.approved(),
		Loosens: t.Run.Mode != "" && modeLoosens(t.Run.Kind, t.Run.Mode), Unsupported: !a.unattendedSupport(t.Run.Kind).start,
		Error: t.Error, PRs: []prTriggerPRView{}, Jobs: []scheduleJobRef{}, Updated: t.Updated.Format(time.RFC3339Nano)}
	if !t.LastPoll.IsZero() {
		lp := t.LastPoll
		v.LastPoll = &lp
	}
	by := prTriggerSource + ":" + t.ID
	byID := map[string]job{}
	for _, j := range jobs {
		if j.CreatedBy == by {
			byID[j.ID] = j
			v.Jobs = append(v.Jobs, scheduleJobRef{ID: j.ID, Title: j.Title, State: j.State})
		}
	}
	for n, st := range t.PRs {
		pv := prTriggerPRView{Number: n, Event: st.Event, Round: st.Round, Head: st.Head[:min(12, len(st.Head))], Job: st.Job, Waiting: !st.Made}
		if j, ok := byID[st.Job]; ok {
			pv.JobTitle, pv.JobState = j.Title, j.State
		}
		v.PRs = append(v.PRs, pv)
	}
	slices.SortFunc(v.PRs, func(x, y prTriggerPRView) int { return y.Number - x.Number })
	return v
}

func (a *agentAPI) prTriggersReady(w http.ResponseWriter) bool {
	if a.schedules == nil || a.jobs == nil || a.prTriggers == nil {
		writeJobError(w, errSchedulesUnavailable)
		return false
	}
	return true
}

// handlePRTriggers: GET lists the triggers; POST makes one (approved). With
// an id (the form's own), a request sent again answers the trigger the first
// one made, without asking GitHub, never a second one; another trigger under
// that id is pr_trigger_changed.
func (a *agentAPI) handlePRTriggers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if msg := crossSiteRejection(a.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		if !requireWriteRole(w, r) || !a.prTriggersReady(w) {
			return
		}
		list, newer, err := a.schedules.triggers()
		if err != nil {
			writeJobError(w, err)
			return
		}
		jobs, _ := a.jobs.jobs()
		snap, _ := a.activity.lastSnapshot()
		repos := a.groupRepos(snap, true)
		out := make([]prTriggerView, 0, len(list))
		for _, t := range list {
			out = append(out, a.viewPRTrigger(t, jobs, repos))
		}
		w.Header().Set("Cache-Control", "no-store")
		dropped := false
		if f, _, err := a.schedules.read(); err == nil {
			dropped = f.LegacyTriggersDropped
		}
		body := map[string]any{"triggers": out, "readOnly": newer, "canGrant": canGrant(r), "legacyDropped": dropped,
			"preamble": preambleViewOf(true)}
		// Left out when they cannot be read, and by a Termote without them.
		if props, ok := a.prProposalViews(list, repos); ok {
			body["proposals"] = props
		}
		jsonOK(w, body)
	case http.MethodPost:
		a.createPRTrigger(w, r, "")
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// prTriggerSave is what a save sends.
type prTriggerSave struct {
	prTriggerInput
	// ID: a new trigger's own, made by the form.
	ID string `json:"id"`
	// Updated: the trigger being changed, as it was read.
	Updated string `json:"updated"`
	// Proposal: the agent's proposal this saves; the trigger takes its id.
	Proposal string `json:"proposal"`
	// Accounts: those the user was shown for the authors.
	Accounts []prAccount `json:"accounts"`
}

var errPRShownPath = invalidPRTrigger("a trigger saved as the accounts shown is posted to its own id")

// createPRTrigger makes a trigger. At pr-triggers/{id} (shown, that id) it is
// saved only as the accounts the user was shown, and may be an agent's
// proposal, or the change of a trigger there (updated). A path of its own, and not a field of the usual create: a Termote
// from before accounts were checked would leave such a field out and approve
// whoever the logins name by then, while it refuses the path (405).
func (a *agentAPI) createPRTrigger(w http.ResponseWriter, r *http.Request, shown string) {
	if !requireWriteRole(w, r) || !userOnly(w, r) {
		return
	}
	var in prTriggerSave
	if !decodeJobBodyOnly(w, r, &in) || !a.prTriggersReady(w) {
		return
	}
	if shown != "" && in.Updated != "" {
		a.changePRTrigger(w, r, shown, in, true)
		return
	}
	if in.ID != "" && !validTemplateID(in.ID) {
		writeJobError(w, invalidPRTrigger("id is 16 hex digits"))
		return
	}
	if in.ID != shown && (shown != "" || in.Proposal != "" || len(in.Accounts) > 0) {
		writeJobError(w, errPRShownPath)
		return
	}
	if in.Proposal != "" && in.ID != in.Proposal {
		writeJobError(w, invalidPRTrigger("a proposal's trigger is saved under the proposal's id"))
		return
	}
	if old, ok := a.schedules.trigger(in.ID); ok {
		// Sent again: the workspace may be closed, or the agent gone,
		// since the first made it.
		c, err := checkPRTriggerInput(in.prTriggerInput)
		if err == nil {
			next := prTriggerOf(c, a.savedRepo(in.Workspace, old.Repo))
			next.Authors, ok = knownAuthors(c.logins, old.Authors)
			// The one there may hold another account of a login than the
			// one shown here: not this save's.
			if !ok || !samePRTrigger(old, next) || shown != "" && accountsAsShown(old.Authors, in.Accounts) != nil {
				err = errPRTriggerChanged
			}
		}
		if err != nil {
			writeJobError(w, err)
			return
		}
		_ = a.proposalSaved(in.Proposal)
		a.respondPRTrigger(w, old)
		return
	}
	if in.Proposal != "" {
		if err := a.proposalToSave(in.Proposal); err != nil {
			writeJobError(w, err)
			return
		}
	}
	t, err := a.checkedPRTrigger(r.Context(), in.prTriggerInput, "", nil)
	if err == nil && shown != "" {
		err = a.asShown(t.Authors, in.Accounts)
	}
	if err != nil {
		writeJobError(w, err)
		return
	}
	by, via := auditWho(r)
	now := a.schedules.now().UTC().Round(0)
	t.ID = cmp.Or(in.ID, newTemplateID())
	t.Since, t.Created, t.Updated = now, now, now
	t.Run.Approval = &jobRunApproval{By: by, At: now, Digest: templateDigest(t.template())}
	var saved *prTrigger
	err = a.schedules.change(func(f *scheduleFile) error {
		// Saved while this request read GitHub.
		if i := slices.IndexFunc(f.Triggers, func(x prTrigger) bool { return x.ID == t.ID }); i >= 0 {
			if !samePRTrigger(f.Triggers[i], t) {
				return errPRTriggerChanged
			}
			old := f.Triggers[i].clone()
			saved = &old
			return errNoChange
		}
		if in.Proposal != "" {
			// Read again (no lock taken): another tab may have saved it and
			// removed its trigger, or the user dismissed it, while this
			// request read GitHub. A trigger's proposal is gone before its
			// trigger is, so none is made again after that.
			if err := a.proposalToSave(in.Proposal); err != nil {
				return err
			}
		}
		if len(f.Triggers) >= maxPRTriggers {
			return errTooManyPRTriggers
		}
		f.Triggers = append(f.Triggers, t)
		return nil
	})
	if saved != nil {
		_ = a.proposalSaved(in.Proposal)
		a.respondPRTrigger(w, *saved)
		return
	}
	if err != nil {
		writeJobError(w, err)
		return
	}
	auditf("pr_trigger_created", "trigger", t.ID, "digest", t.Run.Approval.Digest, "kind", t.Run.Kind,
		"mode", cmp.Or(t.Run.Mode, "default"), "base", t.Base, "setup", t.Run.Setup, "authors", len(t.Authors), "proposal", in.Proposal, "by", by, "via", via)
	_ = a.proposalSaved(in.Proposal)
	a.prTriggers.wake(t.ID)
	a.respondPRTrigger(w, t)
}

func (a *agentAPI) respondPRTrigger(w http.ResponseWriter, t prTrigger) {
	jobs, _ := a.jobs.jobs()
	snap, _ := a.activity.lastSnapshot()
	jsonOK(w, map[string]any{"trigger": a.viewPRTrigger(t, jobs, a.groupRepos(snap, true))})
}

// draftPRTrigger is in as a trigger without its authors (no id, times, state
// or approval either) and their logins: its fields checked, its repository
// read from the workspace it names (keep, a changed trigger's own, when it
// names none), and its agent, when it is to be on, one this server starts on
// its own. It asks GitHub nothing.
func (a *agentAPI) draftPRTrigger(in prTriggerInput, keep string) (prTrigger, []string, error) {
	c, err := checkPRTriggerInput(in)
	if err != nil {
		return prTrigger{}, nil, err
	}
	repo := keep
	if in.Workspace != "" || keep == "" {
		repo = a.workspaceMainRepo(in.Workspace)
	}
	if repo == "" {
		return prTrigger{}, nil, errScheduleNoRepo
	}
	if c.enabled && !a.unattendedSupport(c.run.Kind).start {
		return prTrigger{}, nil, errRunUnsupported
	}
	return prTriggerOf(c, repo), c.logins, nil
}

// prTriggerOf is checked input c as a trigger on repo, without its authors.
func prTriggerOf(c checkedPRTrigger, repo string) prTrigger {
	return prTrigger{Rule: prEventRule, Title: c.title, Repo: repo, RepoLabel: filepath.Base(repo), Base: c.base, Drafts: c.drafts,
		Rereview: c.rereview, QuietMinutes: c.quiet, MaxRounds: c.rounds, Prompt: c.prompt, Run: *c.run, Enabled: c.enabled}
}

// checkedPRTrigger is draftPRTrigger with its authors' logins read as ids
// (known keeps the ids already read).
func (a *agentAPI) checkedPRTrigger(ctx context.Context, in prTriggerInput, keep string, known []prAuthor) (prTrigger, error) {
	t, logins, err := a.draftPRTrigger(in, keep)
	if err != nil {
		return prTrigger{}, err
	}
	// Turned off with its repository and authors as saved, a trigger keeps
	// their ids without asking GitHub: it can be turned off with gh signed
	// out or GitHub out of reach.
	authors, ok := knownAuthors(logins, known)
	if t.Enabled || t.Repo != keep || !ok {
		if authors, err = a.resolveAuthors(ctx, t.Repo, logins, known); err != nil {
			return prTrigger{}, err
		}
	}
	t.Authors = authors
	return t, nil
}

// knownAuthors are the authors of known named by logins, in their order:
// false when one of the logins is not among them.
func knownAuthors(logins []string, known []prAuthor) ([]prAuthor, bool) {
	out := make([]prAuthor, 0, len(logins))
	for _, l := range logins {
		i := slices.IndexFunc(known, func(k prAuthor) bool { return strings.EqualFold(k.Login, l) })
		if i < 0 {
			return nil, false
		}
		if !slices.ContainsFunc(out, func(o prAuthor) bool { return o.ID == known[i].ID }) {
			out = append(out, known[i])
		}
	}
	return out, true
}

// knownAuthor is the one of known login names on host.
func knownAuthor(known []prAuthor, host, login string) (prAuthor, bool) {
	i := slices.IndexFunc(known, func(k prAuthor) bool { return strings.EqualFold(k.Login, login) && strings.EqualFold(k.Host, host) })
	if i < 0 {
		return prAuthor{}, false
	}
	return known[i], true
}

func authorOf(u ghUser, host string) prAuthor {
	return prAuthor{ID: u.ID, Login: u.Login, Bot: u.Type == "Bot", Host: host}
}

// asShown is accountsAsShown; accounts that are others now are read again at
// the form's next look.
func (a *agentAPI) asShown(authors []prAuthor, shown []prAccount) error {
	err := accountsAsShown(authors, shown)
	if err != nil {
		a.prLooks.forgetUsers()
	}
	return err
}

// resolveAuthors reads each login's account on the GitHub host of repo's
// repository; one known already on that host keeps its id.
func (a *agentAPI) resolveAuthors(ctx context.Context, repo string, logins []string, known []prAuthor) ([]prAuthor, error) {
	ctx, cancel := context.WithTimeout(ctx, prAuthorResolveMost)
	defer cancel()
	gr, err := a.ci.issueRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	host := gr.Host
	out := make([]prAuthor, 0, len(logins))
	for _, l := range logins {
		if k, ok := knownAuthor(known, host, l); ok {
			out = append(out, k)
			continue
		}
		u, err := a.ci.gh.userByLogin(ctx, host, l)
		switch {
		case errors.Is(err, errGhNotFound):
			return nil, errPRAuthorUnknown
		case err != nil:
			return nil, err
		}
		if !slices.ContainsFunc(out, func(o prAuthor) bool { return o.ID == u.ID }) {
			out = append(out, authorOf(u, host))
		}
	}
	// A gh call once started runs to its own end: a read that ended after
	// the save's time is up saves nothing.
	if ctx.Err() != nil {
		return nil, errCIBusy
	}
	return out, nil
}

// handlePRTrigger: PUT changes trigger {id} (approving it again); POST makes
// or changes it, as the accounts the user was shown; DELETE removes it (its jobs stay in
// the ledger, unapproved from then on).
func (a *agentAPI) handlePRTrigger(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.createPRTrigger(w, r, r.PathValue("id"))
		return
	}
	if r.Method != http.MethodPut && r.Method != http.MethodDelete {
		w.Header().Set("Allow", "POST, PUT, DELETE")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	id := r.PathValue("id")
	if r.Method == http.MethodDelete {
		updated := r.URL.Query().Get("updated")
		if updated == "" {
			writeJobError(w, invalidPRTrigger("updated is required"))
			return
		}
		if !a.prTriggersReady(w) {
			return
		}
		// The proposal it was saved from goes first, if it still waits: it
		// would show again with its trigger gone. One that cannot be read
		// shows nowhere, and never keeps the trigger.
		if _, ok := a.schedules.trigger(id); ok && a.proposalToSave(id) == nil {
			if err := a.proposalSaved(id); err != nil {
				writeJobError(w, err)
				return
			}
		}
		err := a.schedules.change(func(f *scheduleFile) error {
			i := slices.IndexFunc(f.Triggers, func(t prTrigger) bool { return t.ID == id })
			if i < 0 {
				return errPRTriggerNotFound
			}
			if f.Triggers[i].Updated.Format(time.RFC3339Nano) != updated {
				return errPRTriggerChanged
			}
			f.Triggers = slices.Delete(f.Triggers, i, i+1)
			return nil
		})
		if err != nil {
			writeJobError(w, err)
			return
		}
		by, via := auditWho(r)
		auditf("pr_trigger_removed", "trigger", id, "by", by, "via", via)
		jsonOK(w, map[string]any{"ok": true})
		return
	}
	if !userOnly(w, r) {
		return
	}
	var in prTriggerSave
	if !decodeJobBodyOnly(w, r, &in) || !a.prTriggersReady(w) {
		return
	}
	if len(in.Accounts) > 0 {
		writeJobError(w, errPRShownPath)
		return
	}
	a.changePRTrigger(w, r, id, in, false)
}

// changePRTrigger changes trigger id as in says, approving it again; shown:
// only as the accounts the user was shown.
func (a *agentAPI) changePRTrigger(w http.ResponseWriter, r *http.Request, id string, in prTriggerSave, shown bool) {
	if in.Updated == "" {
		writeJobError(w, invalidPRTrigger("updated is required"))
		return
	}
	old, ok := a.schedules.trigger(id)
	if !ok {
		writeJobError(w, errPRTriggerNotFound)
		return
	}
	// On or off as saved unless the request says.
	if in.Enabled == nil {
		in.Enabled = &old.Enabled
	}
	if !*in.Enabled {
		in.offPrompt = old.Prompt
	}
	next, err := a.checkedPRTrigger(r.Context(), in.prTriggerInput, old.Repo, old.Authors)
	if err == nil && shown {
		err = a.asShown(next.Authors, in.Accounts)
	}
	if err != nil {
		writeJobError(w, err)
		return
	}
	by, via := auditWho(r)
	now := a.schedules.now().UTC().Round(0)
	t, err := a.schedules.updateTrigger(id, in.Updated, true, func(cur *prTrigger) error {
		if cur.Repo != old.Repo {
			return errPRTriggerChanged
		}
		if next.Repo != cur.Repo {
			// Another repository: its pull requests are all new to it.
			cur.PRs, cur.GHRepo, cur.Since = nil, "", now
		} else if next.Base != cur.Base {
			// Another base: the pull requests into it are new to it.
			cur.PRs, cur.Since = nil, now
		}
		if next.Enabled && !cur.Enabled {
			// Pull requests opened while it was off are not new to it.
			cur.Since = now
		}
		cur.Rule, cur.Title, cur.Repo, cur.RepoLabel, cur.Authors, cur.Base, cur.Drafts = prEventRule, next.Title, next.Repo, next.RepoLabel,
			next.Authors, next.Base, next.Drafts
		cur.Rereview, cur.QuietMinutes, cur.MaxRounds, cur.Prompt = next.Rereview, next.QuietMinutes, next.MaxRounds, next.Prompt
		cur.Run, cur.Enabled = next.Run, next.Enabled
		cur.Run.Approval = &jobRunApproval{By: by, At: now, Digest: templateDigest(cur.template())}
		return nil
	})
	if err != nil {
		writeJobError(w, err)
		return
	}
	auditf("pr_trigger_updated", "trigger", id, "digest", t.Run.Approval.Digest, "kind", t.Run.Kind,
		"mode", cmp.Or(t.Run.Mode, "default"), "base", t.Base, "setup", t.Run.Setup, "authors", len(t.Authors), "enabled", t.Enabled,
		"by", by, "via", via)
	a.dispatch.wake()
	a.prTriggers.wake(id)
	a.respondPRTrigger(w, t)
}

// handlePRTriggersLegacy: DELETE dismisses the banner of the review kind's
// triggers dropped (schedules.json's legacyTriggersDropped), for every
// browser: the mark is the server's.
func (a *agentAPI) handlePRTriggersLegacy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireWriteRole(w, r) || !a.prTriggersReady(w) {
		return
	}
	err := a.schedules.change(func(f *scheduleFile) error {
		if !f.LegacyTriggersDropped {
			return errNoChange
		}
		f.LegacyTriggersDropped = false
		return nil
	})
	if err != nil && !errors.Is(err, errNoChange) {
		writeJobError(w, err)
		return
	}
	if err == nil {
		by, via := auditWho(r)
		auditf("pr_triggers_legacy_dismissed", "by", by, "via", via)
	}
	jsonOK(w, map[string]any{"ok": true})
}

// handlePRTriggersDefaultBase: GET ?workspace=<id> is the default branch of
// the GitHub repository of that workspace's main checkout, the base a new
// trigger's form offers.
func (a *agentAPI) handlePRTriggersDefaultBase(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !requireWriteRole(w, r) || !a.prTriggersReady(w) {
		return
	}
	if !a.ci.available() {
		writeJobError(w, errGhMissing)
		return
	}
	repo := a.workspaceMainRepo(r.URL.Query().Get("workspace"))
	if repo == "" {
		writeJobError(w, errScheduleNoRepo)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), prAuthorResolveMost)
	defer cancel()
	gr, err := a.ci.issueRepo(ctx, repo)
	if err != nil {
		writeJobError(w, err)
		return
	}
	base, err := a.ci.defaultBranch(ctx, gr)
	if err != nil {
		writeJobError(w, err)
		return
	}
	if !validBranchName(base) {
		writeJobError(w, errGhFailed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonOK(w, map[string]any{"base": base})
}
