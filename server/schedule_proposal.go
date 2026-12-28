package main

import (
	"net/http"
	"path/filepath"
	"slices"
	"strings"
)

// An agent's proposal of a schedule (termote agents schedule propose),
// shaped on the worktree setup's: taken over the local socket, or from
// another Termote's CLI over the bridge (originCLI), never a browser, kept
// in schedules.json for scheduleProposalTTL (the newest
// maxScheduleProposals), never run. The PWA shows each one for the user to
// edit, approve and apply (POST /api/mux/schedules with its id, canGrant),
// or dismiss. Its fields are checked as a schedule's, so what the user is
// shown is a schedule this server could run; the workspace it names must
// be open on a git repository. A prompt with characters the form could not
// show (hidesText) is refused, since saving approves what the form shows. One proposed again while the first waits
// answers with that first one, so a request sent twice pushes no other
// proposal out.

// errScheduleProposalHidden: as errPRProposalHidden, for a schedule.
var errScheduleProposalHidden = &codedError{"schedule_proposal_hidden", errPRProposalHidden.msg, http.StatusBadRequest}

// proposalFrom names the Termote r's proposal comes from
// (scheduleProposal.From).
func proposalFrom(r *http.Request) string {
	if !originCLI(r) {
		return ""
	}
	a, _ := authFrom(r.Context())
	if instance, _, ok := strings.Cut(a.OriginBy, "/"); ok {
		return originKey(instance)
	}
	return "origin"
}

// proposed is in, checked as c, as the schedule it would make in repo: what
// two proposals are compared by.
func proposed(c checkedSchedule, repo string) schedule {
	return schedule{Title: c.title, Cron: c.cron, Timezone: c.timezone, Repo: repo, Prompt: c.prompt, Run: *c.run, Keep: c.keep}
}

// handleScheduleProposals: POST from the CLI, this machine's or another
// Termote's.
func (a *agentAPI) handleScheduleProposals(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !isLocalSocket(r.Context()) && !originCLI(r) {
		jsonErrorCode(w, "cli_only", "only the Termote CLI can propose a schedule", http.StatusForbidden)
		return
	}
	var in scheduleInput
	if !decodeJobBodyOnly(w, r, &in) {
		return
	}
	if a.schedules == nil {
		writeJobError(w, errSchedulesUnavailable)
		return
	}
	c, err := checkScheduleInput(in)
	if err != nil {
		writeJobError(w, err)
		return
	}
	if hidesText(c.prompt) {
		writeJobError(w, errScheduleProposalHidden)
		return
	}
	repo := a.workspaceMainRepo(in.Workspace)
	if repo == "" {
		writeJobError(w, errScheduleNoRepo)
		return
	}
	if !a.unattendedSupport(c.run.Kind).start {
		writeJobError(w, errRunUnsupported)
		return
	}
	// Kept as given, checked: the PWA's form starts from it.
	in.Enabled = nil
	now := a.schedules.now().UTC().Round(0)
	p := scheduleProposal{ID: newTemplateID(), Input: in, Repo: repo, RepoLabel: filepath.Base(repo),
		From: proposalFrom(r), Created: now, Expires: now.Add(scheduleProposalTTL)}
	again := false
	err = a.schedules.change(func(f *scheduleFile) error {
		for _, o := range f.Proposals {
			if o.Repo != repo || !now.Before(o.Expires) {
				continue
			}
			if oc, err := checkScheduleInput(o.Input); err == nil && sameSchedule(proposed(oc, repo), proposed(c, repo)) {
				p, again = o, true
				return errNoChange
			}
		}
		f.Proposals = append(f.Proposals, p)
		if n := len(f.Proposals) - maxScheduleProposals; n > 0 {
			f.Proposals = slices.Delete(f.Proposals, 0, n)
		}
		return nil
	})
	if again {
		jsonOK(w, map[string]any{"id": p.ID, "expires": p.Expires})
		return
	}
	if err != nil {
		writeJobError(w, err)
		return
	}
	// The id only: a prompt or a time says nothing the log needs.
	kv := []any{"proposal", p.ID, "kind", c.run.Kind}
	if p.From != "" {
		kv = append(kv, "from", p.From)
	}
	auditf("schedule_proposed", kv...)
	a.scheduleRun.alert(scheduleProposedKind, "")
	jsonOK(w, map[string]any{"id": p.ID, "expires": p.Expires})
}

// handleScheduleProposal: DELETE dismisses proposal {id}.
func (a *agentAPI) handleScheduleProposal(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodDelete) || !requireWriteRole(w, r) {
		return
	}
	if a.schedules == nil {
		writeJobError(w, errSchedulesUnavailable)
		return
	}
	id := r.PathValue("id")
	err := a.schedules.change(func(f *scheduleFile) error {
		i := slices.IndexFunc(f.Proposals, func(p scheduleProposal) bool { return p.ID == id })
		if i < 0 {
			return errProposalNotFound
		}
		f.Proposals = slices.Delete(f.Proposals, i, i+1)
		return nil
	})
	if err != nil {
		writeJobError(w, err)
		return
	}
	by, via := auditWho(r)
	auditf("schedule_proposal_dismissed", "proposal", id, "by", by, "via", via)
	jsonOK(w, map[string]any{"ok": true})
}
