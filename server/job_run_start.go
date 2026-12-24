package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
)

// termote agents start --job of a job whose run the user approved (POST
// /api/mux/jobs/{id}/run/start, the local socket only). The request names the
// job, never a mode: the start is the dispatcher's own (takeLease,
// dispatchSteps), so what runs is the approved run (repository, issue,
// prompt, kind, mode, worktree, setup), with Automation off too and without
// the gate. What the command names besides the job is only compared with the
// run: any difference refuses the start, none changes it.
//
// An approval of a mode that loosens the agent's permissions is good for one
// start, whoever makes it: spendRun marks it used under the ledger's lock,
// last thing before the agent's line is typed. A start that fails before that
// used nothing; after it an agent may have run, seen or not, so nothing gives
// the approval back: the user approves again for another one.

var (
	errRunUnapproved = &codedError{"run_unapproved", "the job's run waits for the user to approve it in the PWA", http.StatusConflict}
	errRunUsed       = &codedError{"run_used", "the approval of this job's run was good for one start, made already", http.StatusConflict}
	errRunStopped    = &codedError{"run_stopped", "Termote stopped starting this job after a failure: the user tries it again in the PWA", http.StatusConflict}
	// errRunApproved: agent/start was asked for a job that starts as its
	// approved run says, which only run/start does.
	errRunApproved    = &codedError{"run_approved", "this job starts as the user approved it, with termote agents start --job of this version", http.StatusConflict}
	errRunNoWorkspace = &codedError{"run_no_workspace", "no workspace of the job's repository is open", http.StatusConflict}
	errJobWaits       = &codedError{"job_waits", "the job waits on another job", http.StatusConflict}
)

// runMismatch refuses a start whose what is not the approved run's.
func runMismatch(what string) *codedError {
	return &codedError{"run_mismatch", "the start asked for differs from the run the user approved: " + what, http.StatusConflict}
}

// errRunMismatch is that refusal's code: also what a start ends with whose
// workspace is no longer the one asked for.
var errRunMismatch = runMismatch("").code

// runStartInput: digest is the run the command read (runView.Digest). A field
// left out is as approved; one given is compared.
type runStartInput struct {
	Digest    string  `json:"digest"`
	Kind      *string `json:"kind"`
	Mode      *string `json:"mode"`
	Workspace *string `json:"workspace"`
	Branch    *string `json:"branch"`
	Base      *string `json:"base"`
	Prompt    *string `json:"prompt"`
	// Name labels the tab or the worktree's workspace; StartedBy is the pane
	// that asks, as a job's startedBy.
	Name      string `json:"name"`
	StartedBy string `json:"startedBy"`
}

// differs names what in asks for that is not j's run in workspace group, ""
// for nothing.
func (in runStartInput) differs(j job, group string) string {
	tree := jobRunTree{}
	if j.Run.Worktree != nil {
		tree = *j.Run.Worktree
	}
	prompt := in.Prompt
	if prompt != nil {
		p := cleanJobText(*prompt, true)
		prompt = &p
	}
	for _, f := range []struct {
		name  string
		given *string
		want  string
	}{
		{"the agent's kind", in.Kind, j.Run.Kind},
		{"the mode", in.Mode, runModeName(j.Run.Mode)},
		{"the worktree's branch", in.Branch, tree.Branch},
		{"the worktree's base", in.Base, tree.Base},
		{"the prompt", prompt, j.Prompt},
		{"the workspace", in.Workspace, group},
	} {
		if f.given != nil && *f.given != f.want {
			return f.name
		}
	}
	return ""
}

// runSpent: the one start the approval of j's run was good for was made.
func runSpent(j job) bool {
	return j.Run != nil && j.Dispatch != nil && j.Dispatch.Used && modeLoosens(j.Run.Kind, j.Run.Mode)
}

// runGo is why j's run may not start now, as far as its approval goes: nil,
// errRunUsed or errRunUnapproved.
func (a *agentAPI) runGo(j job) error {
	switch {
	case !a.dispatchApproved(j):
		return errRunUnapproved
	case runSpent(j):
		return errRunUsed
	}
	return nil
}

// cliRunStart is how start --job starts j on this server: as its approved run
// says (errRunApproved), not at all (errRunUnapproved, errRunUsed), or, nil,
// as a job without a run: one never approved whose mode is not bypass, and
// not chained, for such a start knows no commit to go on from.
func (a *agentAPI) cliRunStart(j job) *codedError {
	// Without a dispatcher (a container) no run is approved.
	if j.Run == nil || a.dispatch == nil && !j.chained() {
		return nil
	}
	switch err := a.runGo(j); {
	case err == nil:
		return errRunApproved
	case errors.Is(err, errRunUsed):
		return errRunUsed
	case modeBypasses(j.Run.Kind, j.Run.Mode), j.chained(), j.Run.ApprovedFrom == nil && j.Run.Approval != nil:
		return errRunUnapproved
	}
	return nil
}

// checkCLIJobStart refuses agent/start from this machine's CLI for a job that
// starts as approved, or not at all: never in another mode without a word. A
// machine's start over the bridge is as it was, never in an approved mode,
// but it takes no chained job: only its own Termote starts that from the right
// commit.
func (a *agentAPI) checkCLIJobStart(r *http.Request, id string) error {
	if id == "" || a.jobs == nil || !cliRequest(r) {
		return nil
	}
	if j, ok := a.jobs.job(id); ok && (j.chained() || !isBridge(r.Context())) {
		if err := a.cliRunStart(j); err != nil {
			return err
		}
	}
	return nil
}

// runStartRefusal is why start --job may not start j as approved, nil when it
// may.
func (a *agentAPI) runStartRefusal(f jobFile, j job) error {
	switch autoStartBlock(f, j) {
	case blockNotTodo, blockHasAgent:
		return errJobNotTodo
	case blockDispatching:
		return errJobDispatching
	case blockWaitsOn:
		return errJobWaits
	case blockOpenAsk:
		return errJobOpenAsk
	}
	if j.Run == nil {
		return errRunNone
	}
	if err := a.runGo(j); err != nil {
		return err
	}
	if j.Dispatch != nil && j.Dispatch.Failed {
		return errRunStopped
	}
	return a.checkRunStartable(j)
}

// handleRunStart answers 202 with the job once its lease is written; the
// start goes on beside the request, followed in the job.
func (a *agentAPI) handleRunStart(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	if !isLocalSocket(r.Context()) {
		jsonErrorCode(w, "socket_only", "only termote agents on this machine starts a job this way", http.StatusForbidden)
		return
	}
	var in runStartInput
	if !decodeJobBodyOnly(w, r, &in) {
		return
	}
	j, err := a.startRun(r, in)
	if err != nil {
		writeJobError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	writeJSON(w, map[string]any{"job": a.viewJob(j)})
}

func (a *agentAPI) startRun(r *http.Request, in runStartInput) (job, error) {
	if a.jobs == nil || a.dispatch == nil {
		return job{}, errJobsUnavailable
	}
	life := a.dispatch.lifetime()
	f, ok := a.jobs.file()
	if life == nil || !ok {
		return job{}, errJobsUnavailable
	}
	if err := checkOriginKeys(r, jobInput{StartedBy: &in.StartedBy}); err != nil {
		return job{}, err
	}
	i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == r.PathValue("id") })
	if i < 0 {
		return job{}, errJobNotFound
	}
	j := f.Jobs[i]
	if err := a.runStartRefusal(f, j); err != nil {
		return job{}, err
	}
	if !a.startNameOK(j, in.Name) {
		return job{}, invalidJob("the name (--name) is not valid for a tab or a workspace here")
	}
	digest := runDigest(j)
	if in.Digest != digest {
		return job{}, errRunChanged
	}
	snap, err := a.freshSnapshot(r.Context())
	if err != nil {
		return job{}, err
	}
	g, ok := a.dispatchGroup(snap, j)
	if !ok {
		return job{}, errRunNoWorkspace
	}
	if what := in.differs(j, g.ID); what != "" {
		return job{}, runMismatch(what)
	}
	self := askSelfClaim()
	l := jobLease{At: a.jobs.now().UTC(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken,
		Manual: true, By: clipJobText(in.StartedBy, 128), label: in.Name}
	if in.Workspace != nil {
		l.group = *in.Workspace
	}
	// The commit a chained job goes on from is chosen here, as the dispatcher
	// does: takeLease refuses it once it is for other work.
	if err := a.chainLease(r.Context(), j, &l); err != nil {
		return job{}, err
	}
	if !a.dispatch.take(j.ID) {
		return job{}, errJobDispatching
	}
	// Everything checked above is checked again under the ledger's lock, the
	// workspace once the lease is held (dispatchSteps), the approval before
	// the agent's line is typed too.
	leased, err := a.jobs.takeLease(j.ID, digest, l)
	if err != nil {
		a.dispatch.done(j.ID)
		return job{}, err
	}
	auditf("job_dispatched", append([]any{"job", j.ID, "kind", j.Run.Kind, "mode", runModeName(j.Run.Mode), "digest", digest,
		"by", cliAuditBy(r), "peer_pid", localPeerPID(r.Context()), "started_by", l.By}, l.auditBase()...)...)
	go func() {
		defer a.dispatch.wake() // its prompt is due
		defer a.dispatch.done(j.ID)
		a.runLease(life, leased, self)
	}()
	return leased, nil
}

// startNameOK: name can label what the start of j opens, checked before its
// lease as the worktree route does, never found out halfway.
func (a *agentAPI) startNameOK(j job, name string) bool {
	if name == "" {
		return true
	}
	if g, ok := a.wm.(*gitWorktreeMux); ok && j.Run.Worktree != nil && g.validName != nil && !g.validName(name) {
		return false
	}
	return validateTmuxTarget(name)
}

// lifetime is the context the dispatcher runs in, nil before it does.
func (d *dispatcher) lifetime() context.Context {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.life
}

func (d *dispatcher) begin(ctx context.Context) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.life = ctx
}

// spendRun uses the approval of job id's run, while its lease is self's: a
// mode that loosens starts once for each approval. errNoChange when the
// lease is gone, so nothing starts.
func (s *jobStore) spendRun(id string, self askClaim) error {
	j, ok := s.job(id)
	if ok && j.Run != nil && !modeLoosens(j.Run.Kind, j.Run.Mode) {
		return nil // nothing to use; its run cannot change under the lease
	}
	return s.changeFile(func(f *jobFile) error {
		i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == id })
		if i < 0 || !f.Jobs[i].leasing() || !f.Jobs[i].Dispatch.Lease.mine(self) {
			return errNoChange
		}
		d := f.Jobs[i].Dispatch
		if d.Used {
			return errDispatchUnapproved
		}
		d.Used = true
		return nil
	})
}

// startReady is leaseReady for a start about to type its line, which then
// uses the approval.
func (a *agentAPI) startReady(id string, self askClaim) func() error {
	ready := a.leaseReady(id, self)
	return func() error {
		if err := ready(); err != nil {
			return err
		}
		return a.jobs.spendRun(id, self)
	}
}

// startLabel names the tab or workspace a start opens, "" for none.
func (j job) startLabel() string {
	if j.leasing() {
		return j.Dispatch.Lease.label
	}
	return ""
}

// askedFor: the start j holds the lease of was asked for by start --job.
func (j job) askedFor() bool { return j.leasing() && j.Dispatch.Lease.Manual }
