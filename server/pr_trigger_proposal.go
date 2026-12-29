package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"time"
)

// An agent's proposal of a pull request trigger (termote agents trigger
// propose): taken over the local socket, or from another Termote's CLI over
// the bridge (originCLI), never a browser. It is checked as a trigger is
// when saved (checkPRTriggerInput: its variables, its mode, every field),
// its workspace must be open on a git repository and its base a branch
// GitHub has, so what the user is shown is a trigger this server could run.
// Its authors and reviewers stay logins: the user's own save reads their
// accounts. One with reviewers comes at a path of its own (prProposalsAskedRoute). The PWA
// shows each one in the trigger's form; saving that (POST pr-triggers with
// the proposal's id, canGrant) makes the trigger under the proposal's id,
// so two tabs never make two, then takes the proposal out.

const (
	prProposalsRoute = "/api/mux/pr-trigger-proposals"
	// prProposalsAskedRoute takes a proposal that names reviewers: a Termote
	// from before them would leave them out at prProposalsRoute, and refuses
	// this path (405).
	prProposalsAskedRoute = prProposalsRoute + "/reviewers"
	// prTriggerProposedKind names no proposal: an agent proposed a trigger.
	prTriggerProposedKind = "pr_trigger_proposed"
	// prProposeMost bounds the reads that look for a proposal's base.
	prProposeMost = 45 * time.Second
)

var errPRBaseUnknown = &codedError{"pr_trigger_base_unknown", "the repository has no such branch on GitHub, or gh cannot see the repository", http.StatusBadRequest}

// errPRProposalHidden: the user approves what the form shows, so an agent's
// prompt holds nothing the form cannot.
var errPRProposalHidden = &codedError{"pr_proposal_hidden", "the prompt has characters the user would not see (invisible, or changing how the text reads); write it without them", http.StatusBadRequest}

// showsNothing is the rest of what Unicode has shown as nothing
// (Default_Ignorable_Code_Point) and the line separators, beyond hiddenRune's
// and the joiners and variation selectors: ordinary accents are none of them.
func showsNothing(r rune) bool {
	switch r {
	case 0x034F, 0x115F, 0x1160, 0x17B4, 0x17B5, 0x180B, 0x180C, 0x180D, 0x180F, 0x2028, 0x2029, 0x2065, 0x3164, 0xFFA0:
		return true
	}
	return r >= 0xFFF0 && r <= 0xFFF8 || r >= 0xE0000 && r <= 0xE0FFF
}

// plainRune: r is in a range of letters with no character hidesText looks for
// (TestPlainRune), so most text is read fast: Latin, Vietnamese, Han, kana and
// Hangul. Every list of the jobs reads all their prompts.
func plainRune(r rune) bool {
	return r < 0x034F && r != 0x00AD || r >= 0x1E00 && r < 0x2000 || r >= 0x3165 && r < 0xD800
}

// hidesText reports text with a character its reader does not see: hiddenRune's
// and showsNothing's, and the joiners and variation
// selectors where no emoji or script needs them (two in a row, but for U+FE0F
// before a joiner, or a selector other than the text and emoji ones), since
// runs of them can spell out hidden words.
func hidesText(s string) bool {
	var last rune
	for _, r := range s {
		if plainRune(r) {
			last = r
			continue
		}
		joiner := r == '\u200c' || r == '\u200d'
		selector := r >= 0xFE00 && r <= 0xFE0F
		wasQuiet := last == 0x200C || last == 0x200D || last >= 0xFE00 && last <= 0xFE0F
		switch {
		case hiddenRune(r), showsNothing(r):
			return true
		case selector && r < 0xFE0E:
			return true
		case (joiner || selector) && wasQuiet && !(joiner && last == 0xFE0F):
			return true
		}
		last = r
	}
	return false
}

func (a *agentAPI) registerPRProposalRoutes(mux *http.ServeMux) {
	mux.HandleFunc(prProposalsRoute, a.handlePRProposals)
	mux.HandleFunc(prProposalsAskedRoute, a.handlePRProposals)
	mux.HandleFunc(prProposalsRoute+"/{id}", a.handlePRProposal)
}

// prProposalView is a proposal as the PWA shows it for the user to edit and
// save: its fields as the trigger's form takes them, defaults filled in.
type prProposalView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Workspace: the one open on the proposal's repository now, "" when
	// none is.
	Workspace    string          `json:"workspace"`
	RepoLabel    string          `json:"repoLabel"`
	Authors      []string        `json:"authors"`
	Reviewers    []string        `json:"reviewers,omitempty"`
	Base         string          `json:"base"`
	Drafts       bool            `json:"drafts"`
	Rereview     bool            `json:"rereview"`
	QuietMinutes int             `json:"quietMinutes"`
	MaxRounds    int             `json:"maxRounds"`
	Prompt       string          `json:"prompt"`
	Run          scheduleRunView `json:"run"`
	From         string          `json:"from,omitempty"`
	Pane         *prProposalPane `json:"pane,omitempty"`
	Created      time.Time       `json:"created"`
	Expires      time.Time       `json:"expires"`
}

// viewPRProposal is p as a client reads it; false for one this Termote no
// longer takes (kept by another version with other rules).
func viewPRProposal(p prTriggerProposal, repos []groupRepo) (prProposalView, bool) {
	c, err := checkPRTriggerInput(p.Input)
	if err != nil {
		return prProposalView{}, false
	}
	return prProposalView{ID: p.ID, Title: c.title, Workspace: openRepoGroup(repos, p.Repo), RepoLabel: p.RepoLabel, Authors: c.logins,
		Reviewers: c.reviewers, Base: c.base, Drafts: c.drafts, Rereview: c.rereview, QuietMinutes: c.quiet, MaxRounds: c.rounds, Prompt: c.prompt,
		Run: runViewInput(*c.run), From: p.From, Pane: p.Pane, Created: p.Created, Expires: p.Expires}, true
}

// prProposalViews is the proposals waiting, but for one whose trigger is
// among triggers (saved, its proposal not taken out yet); false when they
// cannot be read, which never keeps the triggers from being listed.
func (a *agentAPI) prProposalViews(triggers []prTrigger, repos []groupRepo) ([]prProposalView, bool) {
	if a.prProposals == nil {
		return nil, false
	}
	list, err := a.prProposals.list()
	if err != nil {
		return nil, false
	}
	out := make([]prProposalView, 0, len(list))
	for _, p := range list {
		if slices.ContainsFunc(triggers, func(t prTrigger) bool { return t.ID == p.ID }) {
			continue
		}
		if v, ok := viewPRProposal(p, repos); ok {
			out = append(out, v)
		}
	}
	return out, true
}

// proposalPane is pane id of this server as a proposal names it, nil when it
// is not there.
func (a *agentAPI) proposalPane(id string) *prProposalPane {
	if id == "" {
		return nil
	}
	snap, _ := a.activity.lastSnapshot()
	for _, p := range snapshotPanes(snap) {
		if p.pane.ID == id {
			return &prProposalPane{Ref: p.ref(), Workspace: p.group.ID}
		}
	}
	return nil
}

// handlePRProposals: POST from the CLI, this machine's or another Termote's.
func (a *agentAPI) handlePRProposals(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	local := isLocalSocket(r.Context())
	if !local && !originCLI(r) {
		jsonErrorCode(w, "cli_only", "only the Termote CLI can propose a trigger", http.StatusForbidden)
		return
	}
	var in struct {
		prTriggerInput
		// Pane: the pane the CLI runs in, on this server only.
		Pane string `json:"pane"`
	}
	if !decodeJobBodyOnly(w, r, &in) || !a.prTriggersReady(w) {
		return
	}
	if a.prProposals == nil {
		writeJobError(w, errSchedulesUnavailable)
		return
	}
	// Never on: the user turns it on by saving it.
	in.Enabled = nil
	t, _, err := a.draftPRTrigger(in.prTriggerInput, "")
	if err != nil {
		writeJobError(w, err)
		return
	}
	if hidesText(t.Prompt) {
		writeJobError(w, errPRProposalHidden)
		return
	}
	now := a.prProposals.now().UTC().Round(0)
	p := prTriggerProposal{ID: newTemplateID(), Input: in.prTriggerInput, Repo: t.Repo, RepoLabel: filepath.Base(t.Repo),
		From: proposalFrom(r), Created: now, Expires: now.Add(prProposalTTL)}
	if local {
		p.Pane = a.proposalPane(in.Pane)
	}
	// Looked at before anything is read: one proposed again, or one too
	// many, costs no gh call.
	waiting, err := a.waitingProposals()
	if err != nil {
		writeJobError(w, err)
		return
	}
	if _, ok := samePRProposal(waiting, p); !ok {
		if len(waiting) >= maxPRProposals {
			writeJobError(w, errTooManyPRProposals)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), prProposeMost)
		defer cancel()
		if err := a.ci.baseExists(ctx, t.Repo, t.Base, a.prLooks.spendProposal); err != nil {
			writeJobError(w, err)
			return
		}
	}
	p, again, err := a.prProposals.add(p)
	if err != nil {
		writeJobError(w, err)
		return
	}
	if !again {
		// Ids only: a prompt or a login says nothing the log needs.
		kv := []any{"proposal", p.ID, "kind", t.Run.Kind}
		if p.From != "" {
			kv = append(kv, "from", p.From)
		}
		auditf(prTriggerProposedKind, kv...)
		a.scheduleRun.alert(prTriggerProposedKind, "")
	}
	jsonOK(w, map[string]any{"id": p.ID, "expires": p.Expires})
}

// handlePRProposal: DELETE dismisses proposal {id}.
func (a *agentAPI) handlePRProposal(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodDelete) || !requireWriteRole(w, r) {
		return
	}
	if a.prProposals == nil {
		writeJobError(w, errSchedulesUnavailable)
		return
	}
	id := r.PathValue("id")
	if err := a.prProposals.remove(id); err != nil {
		writeJobError(w, err)
		return
	}
	by, via := auditWho(r)
	auditf("pr_trigger_proposal_dismissed", "proposal", id, "by", by, "via", via)
	jsonOK(w, map[string]any{"ok": true})
}

// proposalToSave is nil when proposal id can be saved as a trigger now.
func (a *agentAPI) proposalToSave(id string) error {
	if a.prProposals == nil {
		return errSchedulesUnavailable
	}
	_, err := a.prProposals.get(id)
	return err
}

// errPRReviewersUnsaid: a page from before reviewers never showed the user
// the ones the proposal names, so its save would drop them unseen. Its words
// are what such a page shows.
var errPRReviewersUnsaid = invalidPRTrigger("this draft names reviewers, which the page you are on does not know: update the Termote that opened it, then reload the page")

// proposalReviewersSaid is nil unless in leaves out, without saying so, the
// reviewers proposal id names.
func (a *agentAPI) proposalReviewersSaid(id string, in prTriggerInput) error {
	if p, err := a.prProposals.get(id); err == nil && in.Reviewers == nil && len(p.Input.Reviewers) > 0 {
		return errPRReviewersUnsaid
	}
	return nil
}

// proposalSaved takes out proposal id, whose trigger is made. One left (the
// file busy, logged) is hidden by its trigger's id, and taken out by the next
// proposal or with the trigger.
func (a *agentAPI) proposalSaved(id string) error {
	if id == "" || a.prProposals == nil {
		return nil
	}
	err := a.prProposals.remove(id)
	if err == nil || errors.Is(err, errProposalNotFound) {
		return nil
	}
	log.Printf("pr triggers: take out proposal %s: %v", id, err)
	return err
}

// waitingProposals is the proposals the user has not saved; one left behind
// by its save is taken out, and takes no place.
func (a *agentAPI) waitingProposals() ([]prTriggerProposal, error) {
	list, err := a.prProposals.list()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(p prTriggerProposal) bool {
		_, saved := a.schedules.trigger(p.ID)
		return saved && a.proposalSaved(p.ID) == nil
	}), nil
}

// baseExists is nil when base is a branch of the GitHub repository of the
// checkout dir: its remote-tracking branch is there, as last fetched, or,
// when it is not, GitHub says so (one read, spent first: spend).
func (p *ciPoller) baseExists(ctx context.Context, dir, base string, spend func() bool) error {
	remote, _, err := p.readIssueRemote(ctx, dir)
	if err != nil {
		return err
	}
	root, err := p.resolve(ctx, dir)
	if err != nil {
		return errNoRepo
	}
	if _, _, err := p.git.output(ctx, gitCall{root: root.Root, safeDir: root.SafeDir}, "show-ref", "--verify", "--quiet",
		prBaseRef(remote, base)); err == nil {
		return nil
	}
	if !spend() {
		return errCIBusy
	}
	gr, err := p.issueRepo(ctx, dir)
	if err != nil {
		return err
	}
	return p.gh.branchExists(ctx, gr, base)
}
