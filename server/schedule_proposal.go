package main

import (
	"net/http"
	"path/filepath"
	"slices"
)

// An agent's proposal of a schedule (termote agents schedule propose),
// shaped on the worktree setup's: taken over the local socket only, kept
// in schedules.json for scheduleProposalTTL (the newest
// maxScheduleProposals), never run. The PWA shows each one for the user to
// edit, approve and apply (POST /api/mux/schedules with its id, canGrant),
// or dismiss. Its fields are checked as a schedule's, so what the user is
// shown is a schedule this server could run; the workspace it names must
// be open on a git repository.

// handleScheduleProposals: POST from the CLI over the local socket only.
func (a *agentAPI) handleScheduleProposals(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !isLocalSocket(r.Context()) {
		jsonErrorCode(w, "cli_only", "only the Termote CLI on this machine can propose a schedule", http.StatusForbidden)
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
	p := scheduleProposal{ID: newTemplateID(), Input: in, Repo: repo, RepoLabel: filepath.Base(repo), Created: now,
		Expires: now.Add(scheduleProposalTTL)}
	err = a.schedules.change(func(f *scheduleFile) error {
		f.Proposals = append(f.Proposals, p)
		if n := len(f.Proposals) - maxScheduleProposals; n > 0 {
			f.Proposals = slices.Delete(f.Proposals, 0, n)
		}
		return nil
	})
	if err != nil {
		writeJobError(w, err)
		return
	}
	// The id only: a prompt or a time says nothing the log needs.
	auditf("schedule_proposed", "proposal", p.ID, "kind", c.run.Kind)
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
