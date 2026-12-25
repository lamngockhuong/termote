package main

import (
	"cmp"
	"context"
	"net/http"
	"time"
)

// Work that goes on by itself while no agent works (GET
// /api/mux/pending-work): what the desktop app asks before it lets this
// computer sleep, so the gap between two jobs, or the wait for a wakeup an
// agent set, does not put it to sleep. The server only says what is about to
// run; the app decides whether, and how long at most, it holds. Reasons:
//
//   - job: Automation is on and nextDispatch, the dispatcher's own choice,
//     finds a job to start or resume, or a start is under way. The gate (CPU,
//     memory, plan limits) is not looked at: it may open any minute.
//   - check: the check of a job runs, or its agent's turn ended and the
//     server has yet to judge it (its next message to the agent included);
//   - wakeup: a Claude Code session set a wakeup (agent_wakeup.go);
//   - background: a Claude Code session still has a background command.
//
// Nothing that waits for the user counts: an open ask, a dialog, a run not
// approved, a start that failed too often. The panes are read as
// snapshot?peek=1 reads them, and the answer names no pane, workspace or job.

const pendingWorkRoute = "/api/mux/pending-work"

const (
	pendingJob        = "job"
	pendingCheck      = "check"
	pendingWakeup     = "wakeup"
	pendingBackground = "background"
)

const (
	// pendingCheckMost bounds what a running check counts for.
	pendingCheckMost = time.Hour
	// pendingPromptGrace: how long an agent whose prompt was just typed may
	// still show at rest.
	pendingPromptGrace = 30 * time.Second
)

// pendingWork is the answer. Until is the latest time known of a check that
// runs or a wakeup, nil when neither is there. Reason is one without a time
// of its own when there is one, else the one Until is of.
type pendingWork struct {
	Pending bool       `json:"pending"`
	Reason  string     `json:"reason,omitempty"`
	Until   *time.Time `json:"until,omitempty"`
}

// pendingFound gathers the reasons found at now: open is the first without a
// time of its own, timed the one that lasts longest, until.
type pendingFound struct {
	now         time.Time
	open, timed string
	until       time.Time
}

func (p *pendingFound) add(reason string) { p.open = cmp.Or(p.open, reason) }

func (p *pendingFound) addUntil(reason string, until time.Time) {
	if until.After(p.now) && until.After(p.until) {
		p.timed, p.until = reason, until
	}
}

func (p *pendingFound) work() pendingWork {
	w := pendingWork{Reason: cmp.Or(p.open, p.timed)}
	w.Pending = w.Reason != ""
	if p.timed != "" {
		until := p.until.UTC()
		w.Until = &until
	}
	return w
}

// pendingWork is what goes on by itself at now, with the panes as snap shows
// them.
func (a *agentAPI) pendingWork(snap Snapshot, now time.Time) pendingWork {
	p := &pendingFound{now: now}
	a.pendingJobs(p, snap)
	a.pendingSessions(p, snap)
	return p.work()
}

// pendingJobs adds what the ledger's jobs go on with. A check that runs ends
// on its own with Automation off too; nothing else goes on then.
func (a *agentAPI) pendingJobs(p *pendingFound, snap Snapshot) {
	if a.jobs == nil || a.dispatch == nil {
		return
	}
	f, ok := a.jobs.file()
	if !ok {
		return
	}
	on, judged := a.dispatch.cfg.get().Enabled, false
	for _, j := range f.Jobs {
		if checkWatched(j) && j.checking() {
			p.addUntil(pendingCheck, a.checkEnds(j))
			continue
		}
		if !on {
			continue
		}
		if a.jobStarting(snap, j, p.now) {
			p.add(pendingJob)
		}
		judged = judged || a.checkToJudge(f, snap, j)
	}
	if on && p.open == "" {
		if _, _, ok := a.nextDispatch(snap); ok {
			p.add(pendingJob)
		}
	}
	if judged {
		p.add(pendingCheck)
	}
}

// checkEnds is when the check of j that runs has to be over: its time limit,
// and a while for its end to be read. One that waits for a slot of termote gate
// has not started: until the longest wait is over.
func (a *agentAPI) checkEnds(j job) time.Time {
	if j.checkWaits() {
		return timeOf(j.Check.Waiting).Add(checkSlotWait)
	}
	limit := pendingCheckMost
	if _, e, ok := a.setup.checkSetup(j.Repo); ok {
		limit = min(limit, e.checkTimeout()+checkGitTimeout)
	}
	return timeOf(j.Check.At).Add(limit)
}

// jobStarting: Termote starts j's agent now, has yet to type its prompt, or
// typed it a moment ago. nextDispatch passes over such a job, and no agent
// works yet. One that waits for the user on a trust or folder dialog does not
// count.
func (a *agentAPI) jobStarting(snap Snapshot, j job, now time.Time) bool {
	switch {
	case jobFinished(j.State) || j.Dispatch != nil && j.Dispatch.Failed:
		return false
	case j.leasing():
		return j.Dispatch.Lease.Step != leaseDialog
	case j.State == "todo":
		// Picked, its lease not written yet.
		return a.dispatch.busy(j.ID) && a.dispatchApproved(j)
	}
	d := j.Dispatch
	return j.State == "active" && j.Agent != nil && d != nil &&
		(d.Prompt || now.Before(timeOf(d.PromptAt).Add(pendingPromptGrace))) &&
		a.jobLiveRead(snap, j, false).Status == "idle"
}

// checkToJudge: the turn of j's agent is over, or the agent gone, and the
// server has yet to judge it: it runs the check, types a message or resumes
// the agent, without the user.
func (a *agentAPI) checkToJudge(f jobFile, snap Snapshot, j job) bool {
	if !a.checkPending(f, j) {
		return false
	}
	switch live := a.jobLiveRead(snap, j, false); live.Status {
	case "idle", "gone":
		return a.checkPendingNow(f, j, live)
	}
	return false
}

// pendingSessions adds what the Claude Code sessions in snap's panes go on
// with. One whose dialog waits for the user goes on with nothing.
func (a *agentAPI) pendingSessions(p *pendingFound, snap Snapshot) {
	var panes []snapPane
	var ids []string
	for _, sp := range snapshotPanes(snap) {
		if sp.pane.Agent != nil && sp.status() != "blocked" {
			panes, ids = append(panes, sp), append(ids, sp.pane.ID)
		}
	}
	share := a.sharedSessions(ids)
	for _, sp := range panes {
		share(sp.pane.ID)
		// The session of a process that runs: one that ended has none.
		s, err := a.session(sp.pane.ID)
		if err != nil || s.Agent != "claude" {
			continue
		}
		wakeup, background := a.subagentState.waiting(s.ID+"\x00"+s.ClaudeDir, s)
		if !wakeup.IsZero() {
			p.addUntil(pendingWakeup, wakeup.Add(wakeupGrace))
		}
		if background {
			p.add(pendingBackground)
		}
	}
}

func (a *agentAPI) handlePendingWork(w http.ResponseWriter, r *http.Request) {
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
	w.Header().Set("Cache-Control", "no-store")
	// Shared by who asks at once, and not bound to one of them: a chained
	// job's git may outlast the app's wait.
	res, err := a.pending.do("", func() (pendingWork, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), muxTimeout)
		defer cancel()
		snap, err := a.freshSnapshot(ctx)
		if err != nil {
			return pendingWork{}, err
		}
		return a.pendingWork(snap, time.Now()), nil
	})
	if err != nil {
		muxError(w, a.m, "pending work", err)
		return
	}
	jsonOK(w, res)
}
