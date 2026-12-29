package main

import (
	"cmp"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"time"
)

// The schedules' routes. Reading them takes a full client (the prompts are
// a job's); creating, changing (enabling among them) and running a missed
// run take canGrant (run_user_only), as approving a job's run does: saving a
// schedule approves its template. Removing one, skipping a missed run and
// dismissing a proposal take the write role. Another Termote's browser
// reaches them over the bridge under the same rules, signed in there.

const (
	schedulesRoute        = "/api/mux/schedules"
	schedulePreviewRoute  = "/api/mux/schedule-preview"
	scheduleProposalRoute = "/api/mux/schedule-proposals"
	schedulePreviewCount  = 5
)

func (a *agentAPI) registerScheduleRoutes(mux *http.ServeMux) {
	mux.HandleFunc(schedulesRoute, a.handleSchedules)
	mux.HandleFunc(schedulesRoute+"/{id}", a.handleSchedule)
	mux.HandleFunc(schedulesRoute+"/{id}/missed", a.handleScheduleMissed)
	mux.HandleFunc(schedulePreviewRoute, a.handleSchedulePreview)
	mux.HandleFunc(scheduleProposalRoute, a.handleScheduleProposals)
	mux.HandleFunc(scheduleProposalRoute+"/{id}", a.handleScheduleProposal)
}

// userOnly answers run_user_only unless r is the user's own say: a browser
// signed in here, or to the Termote that forwards it over the bridge.
func userOnly(w http.ResponseWriter, r *http.Request) bool {
	if !canGrant(r) {
		writeJobError(w, errRunUserOnly)
		return false
	}
	return true
}

// scheduleRunView is a schedule's run as a client edits it.
type scheduleRunView struct {
	Kind   string `json:"kind"`
	Mode   string `json:"mode,omitempty"`
	Branch string `json:"branch,omitempty"`
	Base   string `json:"base,omitempty"`
	Setup  string `json:"setup,omitempty"`
}

func runViewInput(r jobRun) scheduleRunView {
	v := scheduleRunView{Kind: r.Kind, Mode: r.Mode, Setup: r.Setup}
	if r.Worktree != nil {
		v.Branch, v.Base = r.Worktree.Branch, r.Worktree.Base
	}
	return v
}

type scheduleJobRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"`
}

// scheduleView is a schedule as a full client reads it: its repository's
// folder name, its main checkout, where a run without a worktree works, and
// the workspace open on it.
type scheduleView struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Cron      string `json:"cron"`
	Timezone  string `json:"timezone"`
	RepoLabel string `json:"repoLabel"`
	Checkout  string `json:"checkout"`
	// CheckoutClosed: its runs work in Checkout, and only other worktrees of
	// the repository are open.
	CheckoutClosed bool   `json:"checkoutClosed,omitempty"`
	Workspace      string `json:"workspace,omitempty"`
	// Workspaces: every one open on it, when there are several.
	Workspaces []string        `json:"workspaces,omitempty"`
	Prompt     string          `json:"prompt"`
	Run        scheduleRunView `json:"run"`
	Keep       int             `json:"keep"`
	Enabled    bool            `json:"enabled"`
	// Approved: the approval holds for the schedule as it is (false only
	// after a Termote that derives jobs otherwise).
	Approved    bool            `json:"approved"`
	Loosens     bool            `json:"loosens,omitempty"`
	Unsupported bool            `json:"unsupported,omitempty"`
	Next        *time.Time      `json:"next,omitempty"`
	LastFire    *time.Time      `json:"lastFire,omitempty"`
	Missed      *scheduleMissed `json:"missed,omitempty"`
	// Busy: a run is to do or under way, so the next one is skipped.
	Busy bool `json:"busy,omitempty"`
	// Jobs: its jobs in the ledger, newest first; Stale: the finished ones
	// past the newest Keep, which the PWA offers to clean up.
	Jobs    []scheduleJobRef `json:"jobs"`
	Stale   []string         `json:"stale,omitempty"`
	Updated string           `json:"updated"`
}

func (a *agentAPI) viewSchedule(sc schedule, jobs []job, repos []groupRepo) scheduleView {
	v := scheduleView{ID: sc.ID, Title: sc.Title, Cron: sc.Cron, Timezone: sc.Timezone, RepoLabel: sc.RepoLabel,
		Checkout: sc.Repo, CheckoutClosed: checkoutClosed(repos, sc.Repo, sc.Run),
		Workspace: openRepoGroup(repos, sc.Repo), Workspaces: openRepoGroups(repos, sc.Repo), Prompt: sc.Prompt, Run: runViewInput(sc.Run), Keep: sc.Keep, Enabled: sc.Enabled,
		Approved: sc.approved(), Loosens: sc.Run.Mode != "" && modeLoosens(sc.Run.Kind, sc.Run.Mode),
		Unsupported: !a.unattendedSupport(sc.Run.Kind).start, Missed: sc.Missed, Busy: scheduleBusy(jobs, sc),
		Updated: sc.Updated.Format(time.RFC3339Nano), Jobs: []scheduleJobRef{}}
	if !sc.LastFire.IsZero() {
		t := sc.LastFire
		v.LastFire = &t
	}
	if sc.Enabled {
		if expr, err := parseCron(sc.Cron); err == nil {
			if loc, err := loadScheduleZone(sc.Timezone); err == nil {
				if t, ok := expr.next(scheduleBase(sc), loc); ok {
					v.Next = &t
				}
			}
		}
	}
	// jobs are newest first (jobStore.jobs)
	for i, j := range scheduleJobs(jobs, sc.ID) {
		v.Jobs = append(v.Jobs, scheduleJobRef{ID: j.ID, Title: j.Title, State: j.State})
		if i >= sc.Keep && jobFinished(j.State) {
			v.Stale = append(v.Stale, j.ID)
		}
	}
	return v
}

// preambleView is the unattended preamble as a schedule's form shows it, read
// only: its text with <job> for the id of each job a run makes, its version,
// and the kinds that take it as their system instructions here (any other
// gets it before a prompt that is no "/" command).
type preambleView struct {
	Text   string   `json:"text"`
	V      int      `json:"v"`
	System []string `json:"system"`
}

func schedulePreambleView() preambleView { return preambleViewOf(false) }

// preambleViewOf is the preamble of a schedule's jobs, or with trigger of
// a pull request trigger's (its safety sentence added).
func preambleViewOf(trigger bool) preambleView {
	v := preambleView{Text: unattendedPreamble("<job>", trigger), V: unattendedPreambleV, System: []string{}}
	for _, kind := range slices.Sorted(maps.Keys(agentSystemFlag)) {
		if expectedPreambleVia(kind, "") == preambleSystem {
			v.System = append(v.System, kind)
		}
	}
	return v
}

// scheduleProposalView is a proposal as the PWA shows it for the user to
// edit and apply: the input as the agent gave it, the workspace it named
// open or not.
type scheduleProposalView struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Cron     string `json:"cron"`
	Timezone string `json:"timezone"`
	// Workspace: the one open on the proposal's repository now, "" when
	// none is.
	Workspace string          `json:"workspace"`
	RepoLabel string          `json:"repoLabel,omitempty"`
	Prompt    string          `json:"prompt"`
	Run       scheduleRunView `json:"run"`
	Keep      int             `json:"keep,omitempty"`
	// From: another Termote's CLI proposed it (scheduleProposal.From).
	From    string    `json:"from,omitempty"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
}

func viewProposal(p scheduleProposal, repos []groupRepo) scheduleProposalView {
	v := scheduleProposalView{ID: p.ID, Title: p.Input.Title, Cron: p.Input.Cron, Timezone: p.Input.Timezone,
		Workspace: openRepoGroup(repos, p.Repo), RepoLabel: p.RepoLabel, Prompt: p.Input.Prompt, Keep: p.Input.Keep,
		From: p.From, Created: p.Created, Expires: p.Expires}
	if run, _, err := parseRunInput(p.Input.Run); err == nil && run != nil {
		v.Run = runViewInput(*run)
	}
	return v
}

// handleSchedules: GET lists the schedules and the proposals; POST makes
// a schedule (approved), from a proposal when it names one. With an id (the
// form's own), a request sent again answers the schedule the first one made,
// never a second one; another schedule under that id is schedule_changed.
func (a *agentAPI) handleSchedules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if msg := crossSiteRejection(a.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		if !requireWriteRole(w, r) {
			return
		}
		if a.schedules == nil {
			writeJobError(w, errSchedulesUnavailable)
			return
		}
		list, props, newer, err := a.schedules.list()
		if err != nil {
			writeJobError(w, err)
			return
		}
		jobs, _ := a.jobs.jobs()
		snap, _ := a.activity.lastSnapshot()
		repos := a.groupRepos(snap, true)
		out := make([]scheduleView, 0, len(list))
		for _, sc := range list {
			out = append(out, a.viewSchedule(sc, jobs, repos))
		}
		pv := make([]scheduleProposalView, 0, len(props))
		for _, p := range props {
			pv = append(pv, viewProposal(p, repos))
		}
		w.Header().Set("Cache-Control", "no-store")
		jsonOK(w, map[string]any{"schedules": out, "proposals": pv, "readOnly": newer, "canGrant": canGrant(r),
			"preamble": schedulePreambleView(), "checkouts": checkouts(repos)})
	case http.MethodPost:
		if !requireWriteRole(w, r) || !userOnly(w, r) {
			return
		}
		var in struct {
			scheduleInput
			ID       string `json:"id"`
			Proposal string `json:"proposal"`
		}
		if !decodeJobBodyOnly(w, r, &in) {
			return
		}
		if a.schedules == nil || a.jobs == nil {
			writeJobError(w, errSchedulesUnavailable)
			return
		}
		if in.ID != "" && !validTemplateID(in.ID) {
			writeJobError(w, invalidSchedule("id is 16 hex digits"))
			return
		}
		if old, ok := a.schedules.get(in.ID); ok {
			// Sent again: the workspace may be closed, or the agent gone,
			// since the first made it.
			c, err := checkScheduleInput(in.scheduleInput)
			if err == nil {
				next := scheduleOf(c, a.savedRepo(in.Workspace, old.Repo))
				next.Enabled = in.Enabled == nil || *in.Enabled
				if !sameSchedule(old, next) {
					err = errScheduleChanged
				}
			}
			if err != nil {
				writeJobError(w, err)
				return
			}
			a.respondSchedule(w, old)
			return
		}
		sc, err := a.checkedSchedule(in.scheduleInput, "", in.Enabled == nil || *in.Enabled)
		if err != nil {
			writeJobError(w, err)
			return
		}
		by, via := auditWho(r)
		now := a.schedules.now().UTC().Round(0)
		sc.ID = cmp.Or(in.ID, newTemplateID())
		sc.Enabled = in.Enabled == nil || *in.Enabled
		sc.Since, sc.Created, sc.Updated = now, now, now
		sc.Run.Approval = &jobRunApproval{By: by, At: now, Digest: templateDigest(sc.template())}
		var saved *schedule
		err = a.schedules.change(func(f *scheduleFile) error {
			if i := slices.IndexFunc(f.Schedules, func(x schedule) bool { return x.ID == sc.ID }); i >= 0 {
				// Saved since the look above, its proposal, if any, with it.
				if !sameSchedule(f.Schedules[i], sc) {
					return errScheduleChanged
				}
				old := f.Schedules[i].clone()
				saved = &old
				return errNoChange
			}
			if len(f.Schedules) >= maxSchedules {
				return errTooManySchedules
			}
			if in.Proposal != "" {
				// Once: a second tab saving the same proposal makes no
				// second schedule. change drops the expired ones after op.
				i := slices.IndexFunc(f.Proposals, func(p scheduleProposal) bool { return p.ID == in.Proposal })
				if i < 0 || !now.Before(f.Proposals[i].Expires) {
					return errProposalNotFound
				}
				f.Proposals = slices.Delete(f.Proposals, i, i+1)
			}
			f.Schedules = append(f.Schedules, sc)
			return nil
		})
		if saved != nil {
			a.respondSchedule(w, *saved)
			return
		}
		if err != nil {
			writeJobError(w, err)
			return
		}
		auditf("schedule_created", "schedule", sc.ID, "digest", sc.Run.Approval.Digest, "kind", sc.Run.Kind,
			"mode", cmp.Or(sc.Run.Mode, "default"), "proposal", in.Proposal, "by", by, "via", via)
		a.respondSchedule(w, sc)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *agentAPI) respondSchedule(w http.ResponseWriter, sc schedule) {
	jobs, _ := a.jobs.jobs()
	snap, _ := a.activity.lastSnapshot()
	jsonOK(w, map[string]any{"schedule": a.viewSchedule(sc, jobs, a.groupRepos(snap, true))})
}

// checkedSchedule is in as a schedule (no id, times or approval yet): its
// fields checked, its repository read from the workspace it names (keep,
// a changed schedule's own, when it names none: its repository may not be
// open), and its agent, when it is to be on (enabled, what is saved), one
// this server starts on its own.
func (a *agentAPI) checkedSchedule(in scheduleInput, keep string, enabled bool) (schedule, error) {
	c, err := checkScheduleInput(in)
	if err == nil {
		// Its length is checked above, a proposal's too
		err = templateBar(c.prompt, 0, in.offPrompt)
	}
	if err != nil {
		return schedule{}, err
	}
	repo := keep
	if in.Workspace != "" || keep == "" {
		repo = a.workspaceMainRepo(in.Workspace)
	}
	if repo == "" {
		return schedule{}, errScheduleNoRepo
	}
	if enabled && !a.unattendedSupport(c.run.Kind).start {
		return schedule{}, errRunUnsupported
	}
	return scheduleOf(c, repo), nil
}

// scheduleOf is checked input c as a schedule on repo.
func scheduleOf(c checkedSchedule, repo string) schedule {
	return schedule{Title: c.title, Cron: c.cron, Timezone: c.timezone, Repo: repo, RepoLabel: filepath.Base(repo),
		Prompt: c.prompt, Run: *c.run, Keep: c.keep}
}

// savedRepo is the repository a create sent again names, to compare with
// the entry it made on repo saved: its workspace's, or saved once that
// workspace is closed, when nothing says it was another's.
func (a *agentAPI) savedRepo(workspace, saved string) string {
	if workspace == "" {
		return ""
	}
	return cmp.Or(a.workspaceMainRepo(workspace), saved)
}

// workspaceMainRepo is the main checkout of open workspace id's repository, ""
// when it is not open or not known as one.
func (a *agentAPI) workspaceMainRepo(id string) string {
	if id == "" {
		return ""
	}
	snap, _ := a.activity.lastSnapshot()
	for _, r := range a.groupRepos(snap, true) {
		if r.id == id {
			return r.repo
		}
	}
	return ""
}

// handleSchedule: PUT changes schedule {id} (approving it again); DELETE
// removes it (its jobs stay in the ledger).
func (a *agentAPI) handleSchedule(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodDelete {
		w.Header().Set("Allow", "PUT, DELETE")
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
			writeJobError(w, invalidSchedule("updated is required"))
			return
		}
		if a.schedules == nil {
			writeJobError(w, errSchedulesUnavailable)
			return
		}
		err := a.schedules.change(func(f *scheduleFile) error {
			i := slices.IndexFunc(f.Schedules, func(x schedule) bool { return x.ID == id })
			if i < 0 {
				return errScheduleNotFound
			}
			if f.Schedules[i].Updated.Format(time.RFC3339Nano) != updated {
				return errScheduleChanged
			}
			f.Schedules = slices.Delete(f.Schedules, i, i+1)
			return nil
		})
		if err != nil {
			writeJobError(w, err)
			return
		}
		by, via := auditWho(r)
		auditf("schedule_removed", "schedule", id, "by", by, "via", via)
		jsonOK(w, map[string]any{"ok": true})
		return
	}
	if !userOnly(w, r) {
		return
	}
	var in struct {
		scheduleInput
		Updated string `json:"updated"`
	}
	if !decodeJobBodyOnly(w, r, &in) {
		return
	}
	if a.schedules == nil || a.jobs == nil {
		writeJobError(w, errSchedulesUnavailable)
		return
	}
	if in.Updated == "" {
		writeJobError(w, invalidSchedule("updated is required"))
		return
	}
	old, ok := a.schedules.get(id)
	if !ok {
		writeJobError(w, errScheduleNotFound)
		return
	}
	// On or off as saved unless the request says: a schedule kept off may
	// name an agent this server does not start.
	enabled := old.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	if !enabled {
		in.offPrompt = old.Prompt
	}
	next, err := a.checkedSchedule(in.scheduleInput, old.Repo, enabled)
	if err != nil {
		writeJobError(w, err)
		return
	}
	by, via := auditWho(r)
	now := a.schedules.now().UTC().Round(0)
	a.scheduleRun.fire.Lock()
	sc, err := a.schedules.update(id, in.Updated, func(cur *schedule) error {
		if cur.PendingFire != nil || cur.Repo != old.Repo {
			// A run being made: read it again after.
			return errScheduleChanged
		}
		enabled := cur.Enabled
		if in.Enabled != nil {
			enabled = *in.Enabled
		}
		if next.Cron != cur.Cron || next.Timezone != cur.Timezone || enabled && !cur.Enabled {
			// Runs count from now: a new time owes none from before.
			cur.Since = now
		}
		cur.Title, cur.Cron, cur.Timezone, cur.Repo, cur.RepoLabel = next.Title, next.Cron, next.Timezone, next.Repo, next.RepoLabel
		cur.Prompt, cur.Run, cur.Keep, cur.Enabled = next.Prompt, next.Run, next.Keep, enabled
		cur.Run.Approval = &jobRunApproval{By: by, At: now, Digest: templateDigest(cur.template())}
		return nil
	})
	a.scheduleRun.fire.Unlock()
	if err != nil {
		writeJobError(w, err)
		return
	}
	auditf("schedule_updated", "schedule", id, "digest", sc.Run.Approval.Digest, "kind", sc.Run.Kind,
		"mode", cmp.Or(sc.Run.Mode, "default"), "enabled", sc.Enabled, "by", by, "via", via)
	a.endBarredJobs(id)
	// Another waiting job of the schedule, made before, is unapproved now
	// unless it derives the same; the dispatcher reads that itself.
	a.dispatch.wake()
	a.respondSchedule(w, sc)
}

// barredWhy is the event of a schedule's job ended for its prompt's bar
// (promptBar).
var barredWhy = map[*codedError]string{
	errPromptTooLong:   "its prompt was too long to start, and its schedule was saved again",
	errRunPromptHidden: "its prompt had characters its reader would not see, and its schedule was saved again",
}

// endBarredJobs ends the jobs of schedule id, saved since, that wait to start
// with a prompt no job starts with (promptBar). They never could, and nobody can
// approve them again: the schedule would skip every run for them. One the
// ledger could not end is ended at the schedule's next run (scheduleHeld), and
// does not show the schedule as busy until then (scheduleBusy).
func (a *agentAPI) endBarredJobs(id string) {
	jobs, _ := a.jobs.jobs()
	for _, j := range scheduleJobs(jobs, id) {
		if !prRoundUnstarted(j) {
			continue
		}
		if bar := promptBar(j); bar != nil {
			a.endUnstartedJob(j.ID, barredWhy[bar], bar.code, func(j job) bool { return promptBar(j) == bar })
		}
	}
}

// handleScheduleMissed: POST {action: run|skip, at, count}. run makes the
// job of the schedule's missed run now (canGrant: it starts an approved
// mode); skip drops it. at and count are the missed entry the user saw: one
// the runner changed since is refused, for the Plan to read again.
func (a *agentAPI) handleScheduleMissed(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	var in struct {
		Action string `json:"action"`
		At     string `json:"at"`
		Count  int    `json:"count"`
	}
	if !decodeJobBodyOnly(w, r, &in) {
		return
	}
	if in.Action != "run" && in.Action != "skip" {
		writeJobError(w, invalidSchedule("action is run or skip"))
		return
	}
	if in.At == "" || in.Count < 1 {
		writeJobError(w, invalidSchedule("at and count name the missed run"))
		return
	}
	// seen: the missed entry is still the one the user saw
	seen := func(m *scheduleMissed) error {
		if m == nil {
			return errScheduleNoMissed
		}
		if m.At.Format(time.RFC3339Nano) != in.At || m.Count != in.Count {
			return errScheduleChanged
		}
		return nil
	}
	if in.Action == "run" && !userOnly(w, r) {
		return
	}
	if a.schedules == nil || a.jobs == nil {
		writeJobError(w, errSchedulesUnavailable)
		return
	}
	id := r.PathValue("id")
	by, via := auditWho(r)
	if in.Action == "skip" {
		sc, err := a.schedules.update(id, "", func(cur *schedule) error {
			if err := seen(cur.Missed); err != nil {
				return err
			}
			if cur.PendingFire != nil && cur.PendingFire.Missed {
				// Run now's job is still to be made: the next round makes
				// it, so the run is not skipped.
				return errScheduleRunPending
			}
			cur.Missed = nil
			return nil
		})
		if err != nil {
			writeJobError(w, err)
			return
		}
		auditf("schedule_missed_skip", "schedule", id, "by", by, "via", via)
		a.respondSchedule(w, sc)
		return
	}
	cur, ok := a.schedules.get(id)
	if !ok {
		writeJobError(w, errScheduleNotFound)
		return
	}
	if err := seen(cur.Missed); err != nil {
		writeJobError(w, err)
		return
	}
	if !cur.approved() {
		writeJobError(w, errRunNone)
		return
	}
	snap, _ := a.activity.lastSnapshot()
	repos := a.groupRepos(snap, true)
	group := openRunGroup(repos, cur.Repo, cur.Run)
	if group == "" {
		writeJobError(w, errScheduleRepoClosed)
		return
	}
	a.scheduleRun.fire.Lock()
	defer a.scheduleRun.fire.Unlock()
	// Read under fire: a job the loop made just now counts.
	if err := a.scheduleHeld(cur); err != nil {
		writeJobError(w, err)
		return
	}
	var p schedulePending
	_, err := a.schedules.update(id, "", func(s *schedule) error {
		if err := seen(s.Missed); err != nil {
			return err
		}
		if s.PendingFire != nil || !s.approved() {
			return errScheduleChanged
		}
		p = schedulePending{At: s.Missed.At, Job: newTemplateID(), Missed: true}
		s.PendingFire = &p
		return nil
	})
	if err != nil {
		writeJobError(w, err)
		return
	}
	j, err := a.completeFireLocked(id, p, repos, false)
	if err != nil {
		writeJobError(w, err)
		return
	}
	auditf("schedule_missed_run", "schedule", id, "job", j.ID, "by", by, "via", via)
	sc, _ := a.schedules.get(id)
	jobs, _ := a.jobs.jobs()
	jsonOK(w, map[string]any{"schedule": a.viewSchedule(sc, jobs, repos), "job": j.ID})
}

// handleSchedulePreview: GET ?cron=&timezone= is the next due times, for
// the form; nothing is saved.
func (a *agentAPI) handleSchedulePreview(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	q := r.URL.Query()
	expr, err := parseCron(q.Get("cron"))
	if err != nil {
		writeJobError(w, invalidSchedule(err.Error()))
		return
	}
	loc, err := loadScheduleZone(q.Get("timezone"))
	if err != nil {
		writeJobError(w, invalidSchedule(err.Error()))
		return
	}
	times := expr.nextN(time.Now(), loc, schedulePreviewCount)
	if len(times) == 0 {
		writeJobError(w, invalidSchedule("the cron expression is never due"))
		return
	}
	jsonOK(w, map[string]any{"next": times})
}
