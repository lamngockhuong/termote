package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// The dispatcher starts the jobs whose run the user approved, one at a
// time, on its own: no orchestrator and no client needs to be open. Every
// dispatchTick it reads the panes itself (freshSnapshot), settles the leases
// of starts that did not finish, sends the approved prompt to a job's agent
// once it is at rest, resumes a job's agent that is gone while an answer
// waits for it, and, while the gate is open (job_dispatch_gate.go), starts
// the first ready job (jobStartBlock, its run approved now, not failed),
// at most one per dispatchSpacing.
//
// A start is a lease (job.Dispatch.Lease) written under the ledger's lock
// before its first step and updated after each (worktree, setup, tab,
// agent): the process, the step, and what it made. It is cleared only in
// the write that gives the job its agent (bindDispatched, with the asks of
// the job's previous agent), or when the start fails, with what it made
// removed. A lease whose process died, or older than dispatchLeaseStale,
// is settled at the next round: an agent in its pane is taken as the job's,
// otherwise its tab and worktree are removed and the failure counted. After
// dispatchMaxFails the job is failed for the dispatcher (dispatch_failed,
// a push) until the user retries it. The CLI's start --job and binding a
// pane to the job are refused while a lease stands (job_dispatching).
//
// The agent starts without a prompt (any shell, Windows included); the
// prompt, checked as the CLI's (cleanText, agentMaxText, shellEscape), is
// typed once the agent is at rest. A trust or folder dialog at the start is
// never answered: the job waits there, blocked, for the user.

var (
	dispatchTick       = 15 * time.Second
	dispatchSpacing    = time.Minute
	dispatchLeaseStale = 5 * time.Minute
	// dispatchPaneWait bounds the wait for a new tab's or worktree's pane
	// and for an agent's session after its start.
	dispatchPaneWait  = 20 * time.Second
	dispatchPoll      = time.Second
	dispatchSetupMost = 30 * time.Minute
)

const (
	dispatchMaxFails = 3
	// dialogClosed: the agent's trust or folder dialog was closed (its pane
	// has no agent any more) while the start waited on it.
	dialogClosed = "dialog_closed"
	// worktreeLeft: a worktree the start made could not be removed (its
	// workspace unknown, or git refused): the job stops for the user.
	worktreeLeft = "worktree_left"
	// tabLeft: the tab the start opened cannot be told from another one
	// now (its pane id shows another folder, or was never recorded): left
	// open, and the job stops for the user rather than start again.
	tabLeft            = "tab_left"
	dispatchPromptMost = 5
)

// The steps of a lease.
const (
	leaseTaken    = "lease"
	leaseWorktree = "worktree"
	leaseSetup    = "setup"
	leaseTab      = "tab"
	leaseAgent    = "agent"
	// leaseDialog: the agent shows, its session not (a trust or folder
	// dialog); leaseBind: its session shows but the ledger's write failed.
	leaseDialog = "dialog"
	leaseBind   = "bind"
	// leaseSession: the agent shows, its session not yet, no dialog seen
	leaseSession = "session"
)

// dispatchManualHold is how long a start the route made for a job keeps
// the dispatcher off it: the CLI binds the agent once its session shows.
const dispatchManualHold = 2 * time.Minute

var errJobDispatching = &codedError{"job_dispatching", "Termote is starting this job's agent now", http.StatusConflict}

// jobDispatch is what the dispatcher keeps of a job.
type jobDispatch struct {
	Lease *jobLease `json:"lease,omitempty"`
	// Fails: starts that failed in a row; Failed: dispatch_failed, none
	// more until the user retries; Error: the last failure's code.
	Fails  int    `json:"fails,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	Error  string `json:"error,omitempty"`
	// Cause: with Error worktree_left or tab_left, the code of what failed
	// before that was left.
	Cause string `json:"cause,omitempty"`
	// Prompt: the approved prompt still to send to the agent it started;
	// PromptTries: sends that failed.
	Prompt      bool `json:"prompt,omitempty"`
	PromptTries int  `json:"promptTries,omitempty"`
	// Preamble: how the unattended preamble (job_preamble.go) reached the
	// agent: system once its start handed it over, then as the prompt was
	// typed (system, prefix or skipped_slash); "" before either.
	Preamble string `json:"preamble,omitempty"`
	// AgentKey: the activity key of the agent the dispatcher bound to the
	// job last. Only that agent is ever resumed: one bound by anyone else
	// (start --job, job set --pane) never runs with the approved mode.
	AgentKey string `json:"agentKey,omitempty"`
	// PromptAt: when the prompt was typed (as recorded), nil before.
	PromptAt *time.Time `json:"promptAt,omitempty"`
	// Tree: the worktree the start made for a run with Check, as it was
	// then: what the check runs in, whatever the job's worktree says now.
	Tree *dispatchTree `json:"tree,omitempty"`
	// Used: the agent's line of a start in a mode that loosens was typed, so
	// its approval is good for no other start (runSpent); cleared by a new
	// approval only.
	Used bool `json:"used,omitempty"`
	// Manual: start --job asked for the start that gave the job its agent:
	// that agent is never resumed with the approved mode.
	Manual bool `json:"manual,omitempty"`
}

// dispatchTree is a worktree the dispatcher made: its folder, its branch,
// the commit it started at and the base it was made from.
type dispatchTree struct {
	Dir    string `json:"dir"`
	Branch string `json:"branch"`
	Start  string `json:"start"`
	Base   string `json:"base,omitempty"`
	// From: the job whose work Base is, for a run with AfterCheck.
	From string `json:"from,omitempty"`
}

// jobLease is a start under way.
type jobLease struct {
	At        time.Time `json:"at"`
	PID       int       `json:"pid"`
	ProcStart string    `json:"procStart,omitempty"`
	Step      string    `json:"step"`
	// Resume: the start resumes the job's agent's session.
	Resume bool `json:"resume,omitempty"`
	// Lost: that resume is the one a checked job gets when its agent is
	// gone before it was done (job_check.go).
	Lost bool `json:"lost,omitempty"`
	// Manual: start --job asked for the start (job_run_start.go), from the
	// pane By ("" when not known); label names what it opens and group is the
	// workspace it named, "" for none (neither kept).
	Manual bool   `json:"manual,omitempty"`
	By     string `json:"by,omitempty"`
	label  string
	group  string
	// System: the start handed the agent the preamble as its system
	// instructions.
	System bool `json:"system,omitempty"`
	// Tree, TreeGroup: the worktree the start made (TreeMade) or opened.
	Tree      string `json:"tree,omitempty"`
	TreeGroup string `json:"treeGroup,omitempty"`
	TreeMade  bool   `json:"treeMade,omitempty"`
	// Branch, Base, Start: that worktree's branch, the base it was made
	// from and, for a run with Check, the commit it started at.
	Branch string `json:"branch,omitempty"`
	Base   string `json:"base,omitempty"`
	Start  string `json:"start,omitempty"`
	// From, BranchNew, work: for a run with AfterCheck, the job whose
	// commit Base is, that the branch is this start's own, and what Base was
	// chosen from (job_chain.go); Base is then set with the lease.
	From      string `json:"from,omitempty"`
	BranchNew bool   `json:"branchNew,omitempty"`
	work      string
	// Tab, Pane: the tab it opened and its pane; Dir: the folder that pane
	// opened in. A pane or workspace id alone names nothing for sure later:
	// tmux numbers them again from 0 once its server starts again.
	Tab  string `json:"tab,omitempty"`
	Pane string `json:"pane,omitempty"`
	Dir  string `json:"dir,omitempty"`
	// AgentPID, AgentStart: the process of the agent the start launched,
	// once seen. A lease bound later (after a restart) binds only that one:
	// another in its pane never gets the approved prompt nor mode.
	AgentPID   int    `json:"agentPid,omitempty"`
	AgentStart string `json:"agentStart,omitempty"`
	// Code: why the start failed, while what it made is still to be undone.
	Code string `json:"code,omitempty"`
}

// vouches: ag is the agent l launched. Without a process recorded, only
// this process's own lease vouches for the agent in its pane (it typed the
// start there itself).
func (l jobLease) vouches(ag jobAgent, self askClaim) bool {
	if l.AgentPID != 0 {
		return ag.PID == l.AgentPID && ag.Start == l.AgentStart
	}
	return l.mine(self)
}

// leasePane is lease l's pane in snap, only while it is in the folder the
// lease opened it in (a pane of this process's lease that reports no folder
// passes: its id was just read).
func leasePane(snap Snapshot, l jobLease, self askClaim) (snapPane, bool) {
	if l.Pane == "" {
		return snapPane{}, false
	}
	p, ok := findAgentPane(snap, l.Pane)
	if !ok {
		return snapPane{}, false
	}
	cwd := p.cwd()
	switch {
	case l.Dir == "":
		return p, cwd == "" && l.mine(self)
	case cwd == "":
		return p, l.mine(self)
	default:
		return p, sameDirPath(cwd, l.Dir) || pathWithin(l.Dir, cwd)
	}
}

// leaseGroup is the workspace the lease's worktree opened as, only while it
// still shows that worktree's folder.
func leaseGroup(snap Snapshot, l jobLease) (Group, bool) {
	i := groupIndex(snap.Groups, l.TreeGroup)
	if i < 0 || l.Tree == "" {
		return Group{}, false
	}
	g := snap.Groups[i]
	if dir := groupCwd(g); dir == "" || !sameDirPath(dir, l.Tree) {
		return Group{}, false
	}
	return g, true
}

// jobTree is the job's worktree as l made it, nil for a start without one.
// run stands in for a lease an older Termote wrote.
func (l jobLease) jobTree(run *jobRun) *jobTree {
	if l.Tree == "" {
		return nil
	}
	t := &jobTree{Branch: l.Branch, Base: l.Base, Dir: l.Tree, GroupID: l.TreeGroup, Made: l.TreeMade}
	if t.Branch == "" && run != nil && run.Worktree != nil {
		t.Branch, t.Base = run.Worktree.Branch, run.Worktree.Base
	}
	return t
}

func (d *jobDispatch) clone() *jobDispatch {
	if d == nil {
		return nil
	}
	c := *d
	if d.PromptAt != nil {
		t := *d.PromptAt
		c.PromptAt = &t
	}
	if d.Tree != nil {
		t := *d.Tree
		c.Tree = &t
	}
	if d.Lease != nil {
		l := *d.Lease
		c.Lease = &l
	}
	return &c
}

// leasing: a start of j's agent is under way.
func (j job) leasing() bool { return j.Dispatch != nil && j.Dispatch.Lease != nil }

// abandoned: the lease's process is gone, or it is older than
// dispatchLeaseStale.
func (l *jobLease) abandoned(now time.Time, self askClaim) bool {
	if now.Sub(l.At) > dispatchLeaseStale {
		return true
	}
	if l.mine(self) {
		return false
	}
	start, ok := procStartTime(l.PID)
	return !ok || l.ProcStart == "" || start != l.ProcStart
}

func (l *jobLease) mine(self askClaim) bool {
	return l.PID == self.PID && l.ProcStart == self.ProcStart
}

// dispatcher is the dispatcher's state in this process.
type dispatcher struct {
	cfg    *dispatchConfig
	wakeCh chan struct{}

	mu       sync.Mutex
	inflight map[string]bool
	// held: jobs a start of the route made, kept off until then
	held map[string]time.Time
	// sent: jobs whose prompt was typed while the ledger could not record
	// it (the agent's key): recorded again, never typed twice
	sent map[string]string
	last time.Time
	// life: the context runDispatcher runs in, for the starts start --job
	// asks for
	life context.Context

	// acquire orders a lease taken against Automation turned off: once
	// set returns, no new lease is taken.
	acquire sync.Mutex
	// off closes, under acquire, each time Automation is turned off, and
	// another takes its place.
	off chan struct{}
	// typing: per job, held from a start's last check of the job until its
	// line is typed, and by a change that ends the job, so a job ended
	// after that check waits for the line rather than slip between them.
	typingMu sync.Mutex
	typing   map[string]*typingEntry

	checks jobChecks
	chains chainWaiting
}

// typingEntry is one job's typing lock and how many hold or wait for it:
// the entry goes once none does, so the map holds only jobs in use.
type typingEntry struct {
	mu   sync.Mutex
	refs int
}

// typingLock takes job id's typing lock; nil-safe.
func (d *dispatcher) typingLock(id string) func() {
	if d == nil {
		return func() {}
	}
	d.typingMu.Lock()
	if d.typing == nil {
		d.typing = map[string]*typingEntry{}
	}
	e := d.typing[id]
	if e == nil {
		e = &typingEntry{}
		d.typing[id] = e
	}
	e.refs++
	d.typingMu.Unlock()
	e.mu.Lock()
	return func() {
		e.mu.Unlock()
		d.typingMu.Lock()
		if e.refs--; e.refs == 0 {
			delete(d.typing, id)
		}
		d.typingMu.Unlock()
	}
}

// typingHeld is how many jobs have a typing entry (tests).
func (d *dispatcher) typingHeld() int {
	d.typingMu.Lock()
	defer d.typingMu.Unlock()
	return len(d.typing)
}

func newDispatcher(dir string) *dispatcher {
	return &dispatcher{cfg: loadDispatchConfig(dir), wakeCh: make(chan struct{}, 1), inflight: map[string]bool{},
		held: map[string]time.Time{}, sent: map[string]string{}, off: make(chan struct{})}
}

// setSettings saves s, ordered with the leases taken (acquire). With was,
// only while the settings are still those: else errDispatchChanged. Without
// was, nobody knows what the page showed, so it never turns Automation on.
func (d *dispatcher) setSettings(s dispatchSettings, was *dispatchSettings) error {
	d.acquire.Lock()
	defer d.acquire.Unlock()
	cur := d.cfg.get()
	if was != nil && *was != cur || was == nil && s.valid() && s.Enabled && !cur.Enabled {
		return errDispatchChanged
	}
	return d.save(s)
}

// save writes s, under acquire; off, a check that waits for its slot ends.
func (d *dispatcher) save(s dispatchSettings) error {
	err := d.cfg.set(s)
	if err == nil && !s.Enabled {
		close(d.off)
		d.off = make(chan struct{})
	}
	return err
}

// turnOff turns Automation off and keeps the thresholds, ordered as
// setSettings; changed is false when it was off already.
func (d *dispatcher) turnOff() (s dispatchSettings, changed bool, err error) {
	d.acquire.Lock()
	defer d.acquire.Unlock()
	s = d.cfg.get()
	if !s.Enabled {
		return s, false, nil
	}
	s.Enabled = false
	return s, true, d.save(s)
}

// whileOn runs take (a lease's write) only while Automation is on.
func (d *dispatcher) whileOn(take func() error) error {
	d.acquire.Lock()
	defer d.acquire.Unlock()
	if !d.cfg.get().Enabled {
		return errNoChange
	}
	return take()
}

// hold keeps the dispatcher off job id for d (a start the route made).
func (d *dispatcher) hold(id string, dur time.Duration) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.held[id] = time.Now().Add(dur)
}

// wake runs a round soon (the settings changed, a run was approved).
func (d *dispatcher) wake() {
	if d == nil {
		return
	}
	select {
	case d.wakeCh <- struct{}{}:
	default:
	}
}

func (d *dispatcher) take(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.inflight[id] || time.Now().Before(d.held[id]) {
		return false
	}
	delete(d.held, id)
	d.inflight[id] = true
	return true
}

func (d *dispatcher) done(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.inflight, id)
}

func (d *dispatcher) busy(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inflight[id] || time.Now().Before(d.held[id])
}

// runDispatcher runs a round every dispatchTick, and when woken, until ctx
// ends.
func (a *agentAPI) runDispatcher(ctx context.Context) {
	a.dispatch.begin(ctx)
	t := time.NewTicker(dispatchTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-a.dispatch.wakeCh:
		}
		a.dispatchRound(ctx)
	}
}

// dispatchRound is one round: leases, prompts, resumes, then one start.
func (a *agentAPI) dispatchRound(ctx context.Context) {
	// Agents move to another backend: no start, prompt or check until then.
	if a.switching() != nil {
		return
	}
	list, readOnly := a.jobs.jobs()
	if readOnly {
		return
	}
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return
	}
	a.settleLeases(ctx, snap, list)
	a.sendDispatchPrompts(ctx, snap)
	a.endCheckApprovals()
	a.settleLostChecks(ctx)
	a.chainRound(ctx, snap)
	s := a.dispatch.cfg.get()
	if !s.Enabled {
		return
	}
	a.checkRound(ctx, snap, s)
	a.dispatch.mu.Lock()
	spaced := time.Since(a.dispatch.last) >= dispatchSpacing
	a.dispatch.mu.Unlock()
	if !spaced {
		return
	}
	list, _ = a.jobs.jobs()
	if !a.gate(s, snap, list).Open {
		return
	}
	j, resume, ok := a.nextDispatch(snap)
	if !ok {
		return
	}
	a.dispatch.mu.Lock()
	a.dispatch.last = time.Now()
	a.dispatch.mu.Unlock()
	// The start runs beside the rounds (a setup may take many minutes):
	// prompts, leases and resumes go on meanwhile. take keeps one start per
	// job; the gate counts a start under way as working.
	if resume {
		go a.resumeJob(ctx, j)
		return
	}
	go a.dispatchJob(ctx, j)
}

// dispatchApproved: j's run is approved as j is now, in the folder it would
// start in.
func (a *agentAPI) dispatchApproved(j job) bool {
	if j.Run == nil {
		return false
	}
	if j.Run.ApprovedFrom != nil {
		return derivedApproved(a.runSources, j)
	}
	return runApproved(j) && a.checkSumHolds(j) && !a.folderMoved(j)
}

// nextDispatch is the job to start or resume next: a job whose agent is
// gone while an answer waits to be typed for it (resume), else the first
// ready job in the ledger's order whose run is approved and startable.
func (a *agentAPI) nextDispatch(snap Snapshot) (job, bool, bool) {
	f, ok := a.jobs.file()
	if !ok {
		return job{}, false, false
	}
	list := slices.Clone(f.Jobs)
	sortJobs(list)
	for _, j := range list {
		if j.Dispatch != nil && j.Dispatch.Failed || !a.dispatchApproved(j) {
			continue
		}
		if a.needsResume(f, snap, j) {
			return j, true, true
		}
	}
	for _, j := range list {
		if j.Dispatch != nil && j.Dispatch.Failed || autoStartBlock(f, j) != "" || a.runGo(j) != nil || a.dispatch.busy(j.ID) {
			continue
		}
		if a.checkRunStartable(j) != nil {
			continue
		}
		if _, _, err := a.startGroup(snap, j); err != nil || !a.chainReady(snap, f, j) {
			continue
		}
		return j, false, true
	}
	return job{}, false, false
}

// needsResume: j's agent, gone from its pane, has an answer still to be
// typed for it, and j can be resumed here.
func (a *agentAPI) needsResume(f jobFile, snap Snapshot, j job) bool {
	if j.Agent == nil || jobFinished(j.State) || j.leasing() || j.Agent.Session == "" || resumeRoot(j) == "" {
		return false
	}
	if j.Dispatch == nil || j.Dispatch.Manual || j.Dispatch.AgentKey == "" || j.Dispatch.AgentKey != j.Agent.Key || j.Agent.Kind != j.Run.Kind {
		return false
	}
	if !askPending(f.Asks, j.ID) && !a.checkResumes(j) {
		return false
	}
	return a.jobLiveIn(snap, j).Status == "gone"
}

// askPending: an answer about job id waits to be typed into its agent.
func askPending(asks []ask, id string) bool {
	return slices.ContainsFunc(asks, func(q ask) bool {
		return q.Job == id && q.Machine == "" && q.undelivered() && q.Delivery == deliveryPending
	})
}

// dispatchGroup is the open workspace j starts in: its own while it shows
// j's repository, else the one workspaceNow finds for it; one in the main
// checkout for a job that works there. Which folder it is in is startGroup's.
func (a *agentAPI) dispatchGroup(snap Snapshot, j job) (Group, bool) {
	repos := a.groupRepos(snap, true)
	id := j.Workspace
	if groupIndex(snap.Groups, id) < 0 {
		id = workspaceNow(snap, repos, j)
	}
	if j.inCheckout() {
		id = checkoutGroup(repos, j)
	}
	i := groupIndex(snap.Groups, id)
	if i < 0 {
		return Group{}, false
	}
	for _, r := range repos {
		if r.id == id && r.repo == j.Repo && j.Repo != "" {
			return snap.Groups[i], true
		}
	}
	return Group{}, false
}

// file is the ledger as held now: the jobs and the asks.
func (s *jobStore) file() (jobFile, bool) {
	list, readOnly := s.jobs()
	asks, _ := s.asksList()
	return jobFile{Jobs: list, Asks: asks}, !readOnly
}

// takeLease writes a lease for j under the ledger's lock, only while it is
// still ready (resume: still its agent's) and approved as the caller read
// it (digest).
func (s *jobStore) takeLease(id, digest string, l jobLease) (job, error) {
	var out job
	err := s.changeFile(func(f *jobFile) error {
		i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == id })
		if i < 0 {
			return errJobNotFound
		}
		j := &f.Jobs[i]
		switch {
		case j.Dispatch != nil && (j.Dispatch.Failed || j.Dispatch.Lease != nil):
			return errJobDispatching
		case runDigest(*j) != digest || j.Run == nil || j.Run.ApprovedFrom == nil && !runApproved(*j):
			return errRunChanged
		case !l.Resume && runSpent(*j):
			return errRunUsed
		case !l.Resume && autoStartBlock(*f, *j) != "":
			return errJobNotTodo
		case !l.Resume && !l.chainHolds(*f, *j):
			return errRunChanged
		case l.Resume && (j.Agent == nil || jobFinished(j.State)):
			return errJobNotTodo
		}
		if j.Dispatch == nil {
			j.Dispatch = &jobDispatch{}
		}
		j.Dispatch.Lease = &l
		if l.Lost {
			// Spent with the lease: a server that dies in the middle of
			// it never gives the agent a second one.
			j.check().Resumes++
		}
		j.Updated = s.stamp(j.Updated)
		out = j.clone()
		return nil
	})
	return out, err
}

// stepLease records the next step of this process's lease of job id.
func (s *jobStore) stepLease(id string, self askClaim, op func(l *jobLease)) error {
	return s.changeFile(func(f *jobFile) error {
		i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == id })
		if i < 0 || !f.Jobs[i].leasing() || !f.Jobs[i].Dispatch.Lease.mine(self) {
			return errNoChange
		}
		l := f.Jobs[i].Dispatch.Lease
		op(l)
		l.At = s.now().UTC()
		return nil
	})
}

// failLease ends job id's lease as failed with code: the failure counted,
// the job failed for the dispatcher at dispatchMaxFails. A dialog the user
// closed (dialogClosed) is no failure: the user said no, so the job stops
// at once, its count kept, until the user tries again. A start that used its
// approval (spendRun) may have run an agent, seen or not: the approval stays
// used and the job stops, for the user to approve it again. One refused for
// its workspace (errRunMismatch) opened nothing and counts for nothing. It
// returns whether the job stopped for good. cause: what failed before code
// (jobDispatch.Cause), when there is more to tell than code.
func (s *jobStore) failLease(id, code string, cause ...string) (bool, error) {
	failed := false
	err := s.changeFile(func(f *jobFile) error {
		i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == id })
		if i < 0 || !f.Jobs[i].leasing() {
			return errNoChange
		}
		j := &f.Jobs[i]
		d := j.Dispatch
		spent := !d.Lease.Resume && runSpent(*j)
		d.Lease, d.Error, d.Cause = nil, code, strings.Join(cause, "")
		switch code {
		case errRunMismatch:
			s.addEvent(j, "run", "not started: the job is no longer in the workspace asked for")
			j.Updated = s.stamp(j.Updated)
			return nil
		case dialogClosed:
			d.Failed, failed = true, true
			s.addEvent(j, "run", "stopped: the agent's dialog was closed")
			j.Updated = s.stamp(j.Updated)
			return nil
		case worktreeLeft:
			d.Failed, failed = true, true
			s.addEvent(j, "run", "stopped: the worktree it made is left for you")
			j.Updated = s.stamp(j.Updated)
			return nil
		case tabLeft:
			d.Failed, failed = true, true
			s.addEvent(j, "run", "stopped: the tab it opened may still be open")
			j.Updated = s.stamp(j.Updated)
			return nil
		case chainBaseMissing, chainBranchExists, chainBaseOther:
			d.Failed, failed = true, true
			s.addEvent(j, "run", chainStopText[code])
			j.Updated = s.stamp(j.Updated)
			return nil
		}
		d.Fails++
		if d.Fails >= dispatchMaxFails {
			d.Failed, failed = true, true
			s.addEvent(j, "run", "dispatch failed: "+code)
		} else if spent {
			d.Failed, failed = true, true
			s.addEvent(j, "run", "stopped: "+code+", and the approval was for one start")
		} else {
			s.addEvent(j, "run", "start failed: "+code)
		}
		j.Updated = s.stamp(j.Updated)
		return nil
	})
	return failed, err
}

// bindDispatched gives job id the agent ag the dispatcher started (or
// resumed) in a pane it opened, in the write that clears the lease: the
// asks of the job's previous agent go to ag (rebindJobAgentWith), the job
// is active, started by the dispatcher, with tree as its worktree, and a
// new start has its prompt still to send.
func (s *jobStore) bindDispatched(id string, ag jobAgent, tree *jobTree, resume bool) (int, error) {
	return s.rebindJobAgentWith(id, ag, func(j *job) error {
		if !j.leasing() {
			return errJobNotTodo
		}
		j.State, j.StartedBy = "active", startedByDispatcher
		if tree != nil {
			j.Worktree = tree
		}
		d := j.Dispatch
		system := d.Lease != nil && d.Lease.System
		manual, by := d.Lease.Manual, d.Lease.By
		if l := d.Lease; l.Start != "" {
			d.Tree = &dispatchTree{Dir: l.Tree, Branch: l.Branch, Start: l.Start, Base: l.Base, From: l.From}
		}
		if j.checkPassed() {
			// Its agent goes on: what passed is not its work any more.
			j.Check.again(s.now())
			s.addEvent(j, "check", checkAgainEvent)
		}
		if d.Lease.Lost {
			j.check().goOn(s.now())
		}
		d.Lease, d.Fails, d.Error = nil, 0, ""
		d.Prompt, d.PromptTries = !resume, 0
		if !resume {
			d.PromptAt = nil
			d.Preamble = ""
			if system {
				d.Preamble = preambleSystem
			}
		}
		d.AgentKey = ag.Key
		kind := "started"
		if resume {
			kind = "resumed"
		}
		kind += " by Termote"
		if !resume {
			d.Manual = manual
			if manual {
				j.StartedBy = by
				kind += ", as start --job asked"
			}
		}
		s.addEvent(j, "run", kind)
		return nil
	})
}

// startedByDispatcher is job.StartedBy for a job the dispatcher started.
const startedByDispatcher = "dispatcher"

// unapprovedCode: a start ended because the job's approval ended meanwhile.
const unapprovedCode = "unapproved"

var errDispatchUnapproved = errors.New("the job's run is no longer approved")

// stillApproved: job id is in the ledger and its run still approved, as
// the dispatcher read it when it took the job.
func (a *agentAPI) stillApproved(id string) error {
	if cur, ok := a.jobs.job(id); !ok || !a.dispatchApproved(cur) {
		return errDispatchUnapproved
	}
	return nil
}

// leaseReady is what a start or a resume checks under the pane's lock,
// right before the agent's line is typed: job id ended (its lease no longer
// self's, errNoChange) or no longer approved (errDispatchUnapproved) starts
// no agent.
func (a *agentAPI) leaseReady(id string, self askClaim) func() error {
	return func() error {
		if err := a.jobs.stepLease(id, self, func(*jobLease) {}); err != nil {
			return err
		}
		return a.stillApproved(id)
	}
}

// dispatchJob starts j's agent as its run says: lease, worktree (and its
// setup), tab, agent, then binds it. Any failure undoes what it made.
func (a *agentAPI) dispatchJob(ctx context.Context, j job) {
	if !a.dispatch.take(j.ID) {
		return
	}
	defer a.dispatch.done(j.ID)
	self := askSelfClaim()
	digest := runDigest(j)
	l := jobLease{At: a.jobs.now().UTC(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken}
	if err := a.chainLease(ctx, j, &l); err != nil {
		log.Printf("dispatch %s: the commit it starts from: %v", j.ID, err)
		return
	}
	if err := a.dispatch.whileOn(func() error { _, err := a.jobs.takeLease(j.ID, digest, l); return err }); err != nil {
		if !errors.Is(err, errNoChange) {
			log.Printf("dispatch %s: lease: %v", j.ID, err)
		}
		return
	}
	auditf("job_dispatched", append([]any{"job", j.ID, "kind", j.Run.Kind, "mode", runModeName(j.Run.Mode), "digest", digest}, l.auditBase()...)...)
	a.runLease(ctx, j, self)
}

// runLease runs the start of j, whose lease is self's.
func (a *agentAPI) runLease(ctx context.Context, j job, self askClaim) {
	code, err := a.dispatchSteps(ctx, j, self)
	if err == nil {
		return
	}
	log.Printf("dispatch %s: %v", j.ID, err)
	a.failDispatch(ctx, j.ID, code)
}

func runModeName(m string) string {
	if m == "" {
		return "default"
	}
	return m
}

// dispatchSteps runs the start's steps; code names a failure.
func (a *agentAPI) dispatchSteps(ctx context.Context, j job, self askClaim) (string, error) {
	// The job was picked before its lease was taken: an approval that ended
	// in between fetches, opens and starts nothing.
	if err := a.stillApproved(j.ID); err != nil {
		return unapprovedCode, err
	}
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return "snapshot", err
	}
	// As the job is under its lease: since it was picked it may have moved to
	// another workspace, or been approved for another folder.
	if cur, ok := a.jobs.job(j.ID); ok {
		j.Workspace, j.Run = cur.Workspace, cur.Run
	}
	g, dir, err := a.startGroup(snap, j)
	ok := !errors.Is(err, errRunNoWorkspace)
	// start --job compared the workspace it names before the lease: the job
	// may have moved since, or that workspace closed.
	if j.leasing() && j.Dispatch.Lease.group != "" && (!ok || j.Dispatch.Lease.group != g.ID) {
		return errRunMismatch, errors.New("the job is no longer in the workspace asked for")
	}
	if !ok {
		return "no_workspace", errors.New("the job's workspace is not open")
	}
	if errors.Is(err, errRunUnapproved) {
		return unapprovedCode, err
	}
	if err != nil {
		return codeOr(err, "tab"), err
	}
	var tree *jobTree
	var p snapPane
	if j.Run.Worktree != nil {
		base := j.Run.Worktree.Base
		if triggerJob(j) {
			// From the base as the repository's GitHub remote has it now:
			// a failed fetch is a failed start, as a failed worktree is.
			if base, err = a.fetchTriggerBase(ctx, j); err != nil {
				return codeOr(err, errBaseFetchFailed.code), err
			}
		}
		if j.chained() {
			if base, err = a.chainStart(ctx, j, self); err != nil {
				return chainCode(err, "worktree"), err
			}
		}
		tree, p, err = a.dispatchWorktree(ctx, j, g, base, self)
		if err != nil {
			return chainCode(err, startCode(err, "worktree")), err
		}
	} else {
		if p, err = a.dispatchTab(ctx, j, g, dir, self); err != nil {
			return startCode(err, "tab"), err
		}
	}
	// The user may have ended the job meanwhile (its lease gone): no agent
	// starts then; what was made is left to them.
	if err := a.jobs.stepLease(j.ID, self, func(*jobLease) {}); err != nil {
		return "ended", errors.New("the job's start was ended")
	}
	// Its approval may have ended meanwhile (a trigger or schedule turned
	// off, changed or removed while the base was fetched): no agent
	// starts, and what the lease made is undone.
	if err := a.stillApproved(j.ID); err != nil {
		return unapprovedCode, err
	}
	argsOf := agentStartArgs[j.Run.Kind]
	modeArgs, mode, err := agentModeArgs(j.Run.Kind, j.Run.Mode)
	if err != nil {
		return "mode", err
	}
	// The preamble goes as the agent's system instructions where its kind
	// takes them; otherwise, or where the shell cannot, before its prompt.
	system := ""
	if _, ok := agentSystemFlag[j.Run.Kind]; ok {
		system = jobPreamble(j)
	}
	// Checked again under the pane's lock, and right before the line is
	// typed, where the approval is used too.
	ready, typing := a.leaseReady(j.ID, self), a.startReady(j.ID, self)
	res, err := a.startAgentIn(ctx, startCall{paneID: p.pane.ID, kind: j.Run.Kind, mode: mode, args: append(argsOf(), modeArgs...),
		system: system, viaShell: len(modeArgs) > 0, newTab: true, ready: ready, job: j.ID, typing: typing})
	if errors.Is(err, errNoChange) {
		return "ended", errors.New("the job's start was ended")
	}
	if errors.Is(err, errDispatchUnapproved) {
		return unapprovedCode, err
	}
	started := err == nil || errors.Is(err, errStartUnknown)
	auditf("agent_start", "pane", p.pane.ID, "kind", j.Run.Kind, "mode", mode, "started", started, "by", startedByDispatcher, "job", j.ID,
		"preamble_system", res.system, "asked", j.askedFor())
	if !started {
		return "start", err
	}
	a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.Step, l.System = leaseAgent, res.system })
	switch state := a.awaitStart(ctx, p.pane.ID); state {
	case startReady, startBlocked:
		// Bound now when its session shows; otherwise (a trust or folder
		// dialog, the user's to answer, never answered here) the lease
		// waits for it (settleLeases).
		if bound, err := a.bindLeasePane(j.ID, p.pane.ID, tree, false); !bound {
			step := leaseSession
			switch {
			case err != nil:
				step = leaseBind
			case state == startBlocked:
				step = leaseDialog
			}
			a.recordLeaseAgent(j.ID, self, p.pane.ID, step)
		}
		return "", nil
	default:
		return "start_" + state, errors.New("the agent did not start: " + state)
	}
}

// awaitStart follows the start in paneID until it is final.
func (a *agentAPI) awaitStart(ctx context.Context, paneID string) string {
	until := time.Now().Add(agentStartTimeout + agentStartGrace + 5*time.Second)
	for {
		p, ok := a.starts.get(paneID, time.Now())
		if !ok {
			return startExited
		}
		state := p.state
		if p.ended.IsZero() {
			fctx, cancel := context.WithTimeout(ctx, muxTimeout)
			state = a.followStart(fctx, paneID, p)
			cancel()
		}
		if startFinal(state) {
			return state
		}
		if time.Now().After(until) || ctx.Err() != nil {
			return startTimeout
		}
		sleepCtx(ctx, dispatchPoll)
	}
}

// bindLeasePane gives job id the agent in paneID, waiting a little for its
// session; false when it has none (yet), with the ledger's error when its
// write failed.
func (a *agentAPI) bindLeasePane(id, paneID string, tree *jobTree, resume bool) (bool, error) {
	until := time.Now().Add(dispatchPaneWait)
	for {
		a.sessions.forgetIf(paneID, func(agentLookup) bool { return true })
		if ag, err := a.jobAgentFor(paneID); err == nil {
			moved, err := a.jobs.bindDispatched(id, ag, tree, resume)
			if err != nil {
				log.Printf("dispatch %s: bind: %v", id, err)
				return false, err
			}
			auditf("job_bound", "job", id, "pane", paneID, "by", startedByDispatcher, "resume", resume, "asks", moved)
			return true, nil
		}
		if time.Now().After(until) {
			return false, nil
		}
		time.Sleep(dispatchPoll)
	}
}

// recordLeaseAgent records the agent the lease's start launched in paneID,
// when its process shows, and what the lease waits on: its session written
// (bindFailed, the ledger's write failed) or a dialog.
func (a *agentAPI) recordLeaseAgent(id string, self askClaim, paneID, step string) {
	s, err := a.session(paneID)
	a.jobs.stepLease(id, self, func(l *jobLease) {
		l.Step = step
		if err == nil && s.PID != 0 && l.AgentPID == 0 {
			l.AgentPID, l.AgentStart = s.PID, s.ProcStart
		}
	})
}

// dispatchTab opens a tab of g for j in dir, the folder its run is approved
// for (startGroup), and returns its pane there.
func (a *agentAPI) dispatchTab(ctx context.Context, j job, g Group, dir string, self askClaim) (snapPane, error) {
	tctx, cancel := context.WithTimeout(ctx, muxTimeout)
	tabID, err := a.newTabIn(tctx, g.ID, dir, j.startLabel())
	cancel()
	if err != nil {
		return snapPane{}, failedAs(tabOpenFailed, err)
	}
	a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.Step, l.Tab, l.Dir = leaseTab, tabID, dir })
	p, err := a.awaitPane(ctx, func(sp snapPane) bool { return sp.group.ID == g.ID && sp.tab.ID == tabID }, dir)
	if err != nil {
		return snapPane{}, err
	}
	a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.Pane = p.pane.ID })
	return p, nil
}

// newTabIn opens a tab of group groupID, named name when not empty, whose
// shell starts in dir, without
// focusing it, on a backend that opens one at a folder (taskMux): a plain
// new tab opens where the backend likes, on Zellij the folder of this server
// (the client asking), on tmux the session's start folder, not always the
// one its panes share now. psmux gets the plain new tab; awaitPane then
// tells whether it opened in dir.
func (a *agentAPI) newTabIn(ctx context.Context, groupID, dir, name string) (string, error) {
	if tm, ok := a.m.(taskMux); ok && runsTasks(a.m) {
		tab, err := tm.NewTaskTab(ctx, groupID, name, dir)
		return tab.TabID, err
	}
	return a.m.NewTab(ctx, groupID, name)
}

// awaitPane waits for the first pane match finds, in dir when dir is set.
// A pane seen in another folder is waited for too: tmux shows a new pane in
// its server's folder until the shell's own shows, so only a pane still
// elsewhere at the last look when the wait ends opened in another folder.
// The first look elsewhere is logged, for a wait that then runs out.
func (a *agentAPI) awaitPane(ctx context.Context, match func(snapPane) bool, dir string) (snapPane, error) {
	until := time.Now().Add(dispatchPaneWait)
	elsewhere, logged := false, false
	for {
		if snap, err := a.freshSnapshot(ctx); err == nil {
			elsewhere = false
			for _, sp := range snapshotPanes(snap) {
				if !match(sp) {
					continue
				}
				switch cwd := sp.cwd(); {
				case cwd == "" || dir == "":
					if dir == "" {
						return sp, nil
					}
				case sameDirPath(cwd, dir):
					return sp, nil
				default:
					elsewhere = true
					if !logged {
						logged = true
						log.Printf("dispatch: new pane %s shows another folder, waiting for its own", sp.pane.ID)
					}
				}
				break
			}
		}
		if time.Now().After(until) || ctx.Err() != nil {
			if elsewhere {
				return snapPane{}, failedAs(paneOtherFolder, errors.New("the new pane opened in another folder"))
			}
			return snapPane{}, failedAs(paneNotShown, errors.New("the new pane did not show in time"))
		}
		sleepCtx(ctx, dispatchPoll)
	}
}

// inJobRepo refuses (errWorktreeChanged) when the backend would make group
// id's worktree in another repository than repo, the job's. The two are read
// from different folders: repo from the pane's program, the backend's from
// its shell or what it kept (herdrMux.callWorktree). repo may be any of the
// repository's checkouts: a bare one has no main checkout.
func (a *agentAPI) inJobRepo(ctx context.Context, id, repo string) error {
	if repo == "" {
		return nil
	}
	r, err := repoFor(ctx, a.wm, id)
	if err != nil {
		return err
	}
	if sameFolder(r.Main, repo) || slices.ContainsFunc(r.List.Worktrees, func(w Worktree) bool {
		return w.Path != "" && sameFolder(w.Path, repo)
	}) {
		return nil
	}
	return failedAs("no_workspace", errWorktreeChanged)
}

// dispatchWorktree makes the worktree j's run names, from base (the run's,
// or a trigger's fetched base), runs its setup when the run says full, and
// returns it with its first pane. A job with a worktree already is never
// dispatched (checkRunStartable): an approval covers the run's worktree,
// not one bound to the job later.
func (a *agentAPI) dispatchWorktree(ctx context.Context, j job, g Group, base string, self askClaim) (*jobTree, snapPane, error) {
	if a.wm == nil || !a.m.Caps().Worktrees {
		return nil, snapPane{}, errWorktreeUnsupported
	}
	branch := j.Run.Worktree.Branch
	if !validBranchName(branch) || !validBase(base) {
		return nil, snapPane{}, errWorktreeName
	}
	release, ok := a.worktreeSlot.take(ctx)
	if !ok {
		return nil, snapPane{}, errors.New("another worktree change is under way")
	}
	wctx, cancel := context.WithTimeout(ctx, worktreeTimeout)
	if err := a.inJobRepo(wctx, g.ID, j.Repo); err != nil {
		cancel()
		release()
		return nil, snapPane{}, err
	}
	id, err := a.wm.CreateWorktree(wctx, g.ID, branch, base, j.startLabel())
	// A checkout made whose workspace did not open is this start's all the
	// same: opened again here, or left for the user (never made twice).
	made := err == nil || errors.Is(err, errWorktreeOpenFailed)
	if errors.Is(err, errWorktreeOpenFailed) {
		id, _, err = a.wm.OpenWorktree(wctx, g.ID, branch)
	}
	var wt Worktree
	var repo setupRepo
	if made {
		var rerr error
		if repo, rerr = repoFor(wctx, a.wm, g.ID); rerr == nil {
			var found bool
			if wt, found = linkedWorktree(repo.List, branch); !found {
				rerr = errors.New("the new worktree is not listed")
			}
		}
		if err == nil {
			err = rerr
		}
	}
	start := ""
	if made && err == nil && (j.Run.Check || j.chained()) {
		// What the agent is to add its commits to: without it nothing
		// would tell work done from none, so the start fails.
		if start, err = a.treeHead(wctx, wt.Path); err == nil {
			err = chainStarted(j, base, start)
		}
	}
	cancel()
	var tree *jobTree
	if made {
		l := jobLease{Tree: wt.Path, TreeGroup: id, TreeMade: true, Branch: branch, Base: base, Start: start}
		tree = l.jobTree(j.Run)
		a.jobs.stepLease(j.ID, self, func(cur *jobLease) {
			cur.Step, cur.Dir = leaseWorktree, wt.Path
			cur.Tree, cur.TreeGroup, cur.TreeMade, cur.Branch, cur.Base, cur.Start = l.Tree, l.TreeGroup, true, branch, base, start
		})
	}
	if err == nil && jobDirTooWide(wt.Path, a.home) {
		err = errors.New("the worktree is at or above the home directory")
	}
	if triggerJob(j) {
		// Also when its workspace did not open, or git made the branch and
		// failed its checkout: what is left goes to the user then, and a
		// plain push from it must not reach the base.
		if uerr := a.untrackTriggerBranch(ctx, j, branch); err == nil {
			err = uerr
		}
	}
	var setupRuns bool
	if err == nil && j.Run.Setup != runSetupNone && a.setup != nil {
		// Its copies and links are made before startSetup returns, under
		// the slot, as the worktree routes do.
		if m, serr := a.setup.startSetup(ctx, repo, wt.Path, branch); serr != nil {
			log.Printf("dispatch %s: setup: %v", j.ID, serr)
		} else {
			setupRuns = m != nil && m.HasCommands
		}
	}
	release()
	if err != nil {
		return nil, snapPane{}, err
	}
	if setupRuns {
		a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.Step = leaseSetup })
		a.awaitSetup(ctx, j.ID, self, wt.Path)
	}
	p, err := a.awaitPane(ctx, func(sp snapPane) bool { return sp.group.ID == id }, wt.Path)
	if err != nil {
		return nil, snapPane{}, err
	}
	a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.Pane = p.pane.ID })
	tree.Setup = a.setup.latestRef(wt.Path, "setup")
	return tree, p, nil
}

// awaitSetup waits for the setup run in dir to end, renewing the lease.
func (a *agentAPI) awaitSetup(ctx context.Context, id string, self askClaim, dir string) {
	until := time.Now().Add(dispatchSetupMost)
	for time.Now().Before(until) && ctx.Err() == nil {
		ref := a.setup.latestRef(dir, "setup")
		if ref == nil || ref.State != setupRunning {
			return
		}
		a.jobs.stepLease(id, self, func(*jobLease) {})
		sleepCtx(ctx, 5*dispatchPoll)
	}
}

// failDispatch undoes this process's start of job id and counts it. A start
// cut short by the server stopping (ctx done) keeps its lease, settled by
// the next server; one whose pane runs an agent now (a slow start, a
// dialog) keeps it too, waiting for the agent (settleLeases), so no agent
// is left behind unbound and started again.
func (a *agentAPI) failDispatch(ctx context.Context, id, code string) {
	if ctx.Err() != nil {
		return
	}
	j, ok := a.jobs.job(id)
	if !ok || !j.leasing() {
		return
	}
	if triggerJob(j) && j.Run != nil && j.Run.Worktree != nil {
		// A start cut short between making the branch and untracking it
		// (the server stopped): whatever is left never tracks the base.
		// A failure is logged; the branch is the job's own.
		_ = a.untrackTriggerBranch(ctx, j, j.Run.Worktree.Branch)
	}
	lost, cause := j.Dispatch.Lease.Lost, ""
	if code == leaseAbandoned {
		code = cmp.Or(j.Dispatch.Lease.Code, code)
	}
	switch a.undoLease(ctx, *j.Dispatch.Lease) {
	case undoAgent:
		a.holdLease(id, false)
		return
	case undoUnknown:
		a.jobs.keepLeaseCode(id, code)
		return
	case undoDone:
		a.dropChainBranch(ctx, j)
	case undoLeft:
		code, cause = worktreeLeft, code
	case undoTabLeft:
		code, cause = tabLeft, code
	}
	failed, err := a.jobs.failLease(id, code, cause)
	if err != nil && !errors.Is(err, errNoChange) {
		log.Printf("dispatch %s: record the failure: %v", id, err)
		return
	}
	auditf("job_dispatch_failed", "job", id, "code", code, "final", failed)
	if lost {
		// A checked job's agent is resumed once: it could not be.
		if code != unapprovedCode {
			code = checkAgentGone
		}
		a.stopCheck(id, code)
		return
	}
	// The user closed the dialog themselves, or ended the job's approval:
	// nothing to tell them.
	if failed && code != dialogClosed && code != unapprovedCode && a.dispatchFailed != nil {
		a.dispatchFailed(id)
	}
}

// holdLease makes job id's lease this process's, waiting on the agent in
// its pane (leaseDialog).
// dialog: the pane's agent shows a dialog now (blocked); otherwise a
// dialog or a failed bind recorded is kept, and anything else waits on
// its session (leaseSession), never read as a closed dialog.
func (a *agentAPI) holdLease(id string, dialog bool) {
	self := askSelfClaim()
	a.jobs.changeFile(func(f *jobFile) error {
		i := slices.IndexFunc(f.Jobs, func(o job) bool { return o.ID == id })
		if i < 0 || !f.Jobs[i].leasing() {
			return errNoChange
		}
		l := f.Jobs[i].Dispatch.Lease
		switch {
		case dialog:
			l.Step = leaseDialog
		case l.Step != leaseDialog && l.Step != leaseBind:
			l.Step = leaseSession
		}
		l.PID, l.ProcStart, l.At = self.PID, self.ProcStart, a.jobs.now().UTC()
		return nil
	})
}

// What undoLease did.
const (
	undoDone    = iota // what the lease made is removed (or there was none)
	undoAgent          // an agent runs in its pane: left as it is
	undoUnknown        // the panes could not be read, or a tab not closed: kept for the next round
	undoLeft           // a worktree it made could not be removed: left for the user
	undoTabLeft        // its tab cannot be told from another now: left open for the user
)

// undoLease closes the tab a lease opened and removes the worktree it made,
// unless an agent runs there now. A tab is closed only through its pane,
// found in a fresh snapshot, by the tab's key: a tmux tab id is a window
// index, which a tab the user opened since may hold. A tab whose pane is
// gone is left (its pane went with it).
func (a *agentAPI) undoLease(ctx context.Context, l jobLease) int {
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return undoUnknown
	}
	var tab Tab
	if p, ok := leasePane(snap, l, askSelfClaim()); ok {
		if p.pane.Agent != nil {
			return undoAgent
		}
		if l.Tab != "" {
			tab = p.tab
		}
	} else if l.Tab != "" {
		// Its pane gone, its tab went with it; a pane id that shows another
		// folder, or none recorded, leaves the tab possibly open: the job
		// stops rather than start again beside it.
		if _, found := findAgentPane(snap, l.Pane); found || l.Pane == "" {
			log.Printf("dispatch: tab %s left: its pane cannot be told", l.Tab)
			return undoTabLeft
		}
	}
	uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), worktreeTimeout)
	defer cancel()
	if tab.ID != "" {
		if err := a.m.CloseTab(uctx, tab.ID, tab.Key); err != nil {
			// Kept: the lease still names the tab for the next round.
			log.Printf("dispatch: close tab %s: %v", tab.ID, err)
			return undoUnknown
		}
	}
	if !l.TreeMade || a.wm == nil {
		return undoDone
	}
	// Only the workspace that still shows the worktree's folder: its id may
	// be another one's once the backend started again.
	g, ok := leaseGroup(snap, l)
	if !ok || l.TreeGroup == "" {
		log.Printf("dispatch: worktree %s left: its workspace is not known", l.Tree)
		return undoLeft
	}
	release, ok := a.worktreeSlot.take(uctx)
	if !ok {
		return undoUnknown
	}
	defer release()
	// Never forced: a worktree git refuses to remove (changes in it) is
	// left for the user, and the job stops.
	if err := a.wm.RemoveWorktree(uctx, g.ID, false); err != nil {
		log.Printf("dispatch: remove worktree %s: %v", g.ID, err)
		return undoLeft
	}
	return undoDone
}

// settleLeases settles each lease no start of this process is running: one
// waiting on a dialog of this process, or one whose process is gone or
// that is stale. An agent with a session in its pane is the job's; one
// still starting there waits (taken over by this process); otherwise the
// lease fails, what it made removed.
func (a *agentAPI) settleLeases(ctx context.Context, snap Snapshot, list []job) {
	self, now := askSelfClaim(), a.jobs.now()
	for _, j := range list {
		if !j.leasing() || a.dispatch.busy(j.ID) {
			continue
		}
		l := *j.Dispatch.Lease
		waiting := l.mine(self) && (l.Step == leaseDialog || l.Step == leaseBind || l.Step == leaseSession)
		if !waiting && !l.abandoned(now, self) {
			continue
		}
		if keptElsewhere(a.m, l.Pane) || keptElsewhere(a.m, l.Tab) {
			// Its tab and worktree stay, and it is not started again: an agent
			// may work there.
			a.leaveLease(j.ID, tabLeft)
			continue
		}
		if p, ok := leasePane(snap, l, self); ok && p.pane.Agent != nil {
			ag, err := a.jobAgentFor(l.Pane)
			switch {
			case err == nil && l.vouches(ag, self):
				a.bindLeaseAgent(j.ID, l, ag)
			case err != nil && (l.mine(self) || l.AgentPID != 0):
				// Still starting (a dialog): this process waits for it, and
				// binds it only once it is the agent recorded.
				a.holdLease(j.ID, p.pane.Agent.Status == "blocked")
			default:
				// An agent the lease cannot vouch for (the user's, in a pane
				// whose id came back): left as it is, never the job's.
				a.leaveLease(j.ID, "abandoned")
			}
			continue
		}
		if !a.dispatch.take(j.ID) {
			continue
		}
		// Only this process saw the dialog's agent leave its pane; a lease
		// another server left (a restart, a reboot) failed on its own.
		code := leaseAbandoned
		if waiting && l.Step == leaseDialog {
			code = dialogClosed
		}
		a.failDispatch(ctx, j.ID, code)
		a.dispatch.done(j.ID)
	}
}

// leaveLease ends job id's lease without touching its pane (an agent the
// lease cannot vouch for runs there): a failed start.
func (a *agentAPI) leaveLease(id, code string) {
	j, _ := a.jobs.job(id)
	failed, err := a.jobs.failLease(id, code)
	if err != nil {
		return
	}
	auditf("job_dispatch_failed", "job", id, "code", code, "final", failed, "left", true)
	if j.leasing() && j.Dispatch.Lease.Lost {
		a.stopCheck(id, checkAgentGone)
		return
	}
	if failed && a.dispatchFailed != nil {
		a.dispatchFailed(id)
	}
}

// bindLeaseAgent binds ag, the agent lease l launched, to job id.
func (a *agentAPI) bindLeaseAgent(id string, l jobLease, ag jobAgent) bool {
	var tree *jobTree
	if j, ok := a.jobs.job(id); ok {
		tree = l.jobTree(j.Run)
	}
	moved, err := a.jobs.bindDispatched(id, ag, tree, l.Resume)
	if err != nil {
		return false
	}
	auditf("job_bound", "job", id, "pane", l.Pane, "by", startedByDispatcher, "resume", l.Resume, "asks", moved, "recovered", true)
	return true
}

// promptUnsure is the code of a try whose text reached the input box, its
// submit not confirmed.
const promptUnsure = "delivered_not_submitted"

// sendDispatchPrompts types the approved prompt into each job's agent the
// dispatcher started, once it is at rest, its run still approved.
func (a *agentAPI) sendDispatchPrompts(ctx context.Context, snap Snapshot) {
	list, _ := a.jobs.jobs()
	for _, j := range list {
		if j.Dispatch == nil || !j.Dispatch.Prompt || j.Agent == nil || j.State != "active" || ctx.Err() != nil {
			continue
		}
		if a.promptSent(j) {
			// Typed already, its record failed: recorded, never typed again.
			a.promptDone(j.ID, true, "", "")
			continue
		}
		if a.jobLiveIn(snap, j).Status == "gone" {
			// Its agent left before the prompt: nothing to type it into,
			// and it no longer counts as working.
			a.promptDone(j.ID, false, "agent_gone", "")
			continue
		}
		a.sendDispatchPrompt(ctx, snap, j)
	}
}

func (a *agentAPI) sendDispatchPrompt(ctx context.Context, snap Snapshot, j job) {
	p, ok := findJobPane(snap, j.Agent.Key)
	if !ok {
		return
	}
	s, err := a.session(p.pane.ID)
	if err != nil || !j.Agent.matches(p, s) || !a.askerAtRest(p, s) {
		return
	}
	if j.Dispatch.PromptTries >= dispatchPromptMost {
		a.promptDone(j.ID, false, j.Dispatch.Error, "")
		return
	}
	// The checks of an approval are the user's part's (runPrompt): the
	// preamble is the server's own text, put in front of it only when the
	// agent did not get it at its start and the prompt is no command.
	user := runPrompt(j)
	if hidesText(user) {
		// Approved before such a prompt was refused (checkRunStartable).
		a.promptDone(j.ID, false, errRunPromptHidden.code, "")
		return
	}
	if !a.dispatchApproved(j) || cleanText(user) != user || shellEscape([]string{user}) {
		// Changed since its approval: never sent.
		a.promptDone(j.ID, false, "prompt_not_approved", "")
		return
	}
	text, via := preambleTyped(jobPreamble(j), user, j.Dispatch.Preamble == preambleSystem)
	if len(text) > agentMaxText {
		// Approved before the room for the preamble was kept (runPromptMax).
		a.promptDone(j.ID, false, errPromptTooLong.code, "")
		return
	}
	wr, ok := a.m.(agentWriter)
	if !ok {
		return
	}
	budget := messageBudget(0, pasteGrowMost(text))
	unlock, err := a.lockPane(ctx, p.pane.ID, budget)
	if err != nil {
		return
	}
	defer unlock()
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
	defer cancel()
	now, err := sessionNow(sctx, wr, p.pane.ID)
	if err != nil || !j.Agent.matches(p, now) || !a.askerAtRest(p, now) {
		return
	}
	parts, _ := messageParts(text, nil, 0)
	err = a.sendMessage(sctx, wr, p.pane.ID, now.ID, parts, nil, draftKeepAtRest)
	if errors.Is(err, errAgentWorking) {
		return
	}
	sum := sha256.Sum256([]byte(text))
	if err != nil && !errors.Is(err, errQueued) {
		auditf("job_prompt_failed", "job", j.ID, "pane", p.pane.ID, "code", deliveryErrorCode(err))
		a.promptDone(j.ID, false, deliveryErrorCode(err), "")
		return
	}
	a.follower.follow(p.pane.ID)
	a.dispatch.mu.Lock()
	a.dispatch.sent[j.ID] = j.Agent.Key
	a.dispatch.mu.Unlock()
	auditf("job_prompt_sent", "job", j.ID, "pane", p.pane.ID, "prompt_sha256", hex.EncodeToString(sum[:]), "chars", len(text),
		"preamble_v", unattendedPreambleV, "preamble", via, "by", startedByDispatcher)
	a.promptDone(j.ID, true, "", via)
}

// promptSent: j's prompt was typed into its agent by this process, its
// record not written yet.
func (a *agentAPI) promptSent(j job) bool {
	a.dispatch.mu.Lock()
	defer a.dispatch.mu.Unlock()
	key, ok := a.dispatch.sent[j.ID]
	return ok && key == j.Agent.Key
}

// promptDone records a send of job id's prompt: sent (via: how the
// preamble went, "" when not known), refused for good (code, with sent
// false and no try left), or a failed try. A sent one whose record fails
// stays in sent, recorded at the next round.
func (a *agentAPI) promptDone(id string, sent bool, code, via string) {
	// refused: the prompt is never sent. The job is no longer under way, which
	// would hold up its schedule: the user is told, and its agent stays. One
	// ended or moved to review since it was read keeps its state, and nobody
	// is told. A checked job is the check round's to end, which records why
	// (checkJob).
	refused := func(j *job, why string) {
		j.Dispatch.Prompt, j.Dispatch.Error = false, code
		a.jobs.addEvent(j, "run", "prompt not sent: "+why)
		if j.State == "active" && !checkWatched(*j) {
			j.State = "review"
			a.jobs.addEvent(j, "state", "review")
		}
	}
	_, err := a.jobs.update(id, "", func(j *job) error {
		d := j.Dispatch
		if d == nil || !d.Prompt {
			return errNoChange
		}
		switch {
		case sent:
			at := a.jobs.now().UTC()
			d.Prompt, d.PromptTries, d.Error, d.PromptAt = false, 0, "", &at
			if via != "" {
				d.Preamble = via
			}
			a.jobs.addEvent(j, "sent", "prompt sent by Termote")
		case code == "prompt_not_approved":
			refused(j, "the run changed since its approval")
		case code == errPromptTooLong.code:
			refused(j, "too long with Termote's preamble in front of it")
		case code == errRunPromptHidden.code:
			refused(j, "it has characters its reader would not see")
		case code == "agent_gone":
			refused(j, "its agent left before it")
		default:
			// Settled: the last try was made before, its agent at rest since.
			settled := d.PromptTries >= dispatchPromptMost
			if !settled {
				d.PromptTries++
				d.Error = code
			}
			// The agent may have taken a prompt whose submit was not seen,
			// and work on it: the job stays under way until it is at rest.
			if settled || d.PromptTries >= dispatchPromptMost && code != promptUnsure {
				refused(j, code)
			}
		}
		return nil
	})
	if sent && (err == nil || errors.Is(err, errNoChange) || errors.Is(err, errJobNotFound)) {
		a.dispatch.mu.Lock()
		delete(a.dispatch.sent, id)
		a.dispatch.mu.Unlock()
	}
}

// resumeJob resumes the session of j's agent, gone while an answer waits
// for it, in a new tab of its worktree's workspace with the approved mode;
// where that cannot be done here, the job goes back to todo with a note.
func (a *agentAPI) resumeJob(ctx context.Context, j job) {
	if !a.dispatch.take(j.ID) {
		return
	}
	defer a.dispatch.done(j.ID)
	if _, live := a.liveSessions(ctx)[j.Agent.Kind+"\x00"+j.Agent.Session]; live && j.Run.Check {
		// The user resumed it by hand: never two agents on one session.
		a.stopCheck(j.ID, checkSessionLive)
		return
	}
	tm, canTask := a.m.(taskMux)
	if !a.unattendedSupport(j.Run.Kind).resume || !canTask {
		if j.Run.Check {
			a.stopCheck(j.ID, checkAgentGone)
			return
		}
		a.jobBackToTodo(j.ID, resumeUnsupported)
		return
	}
	self := askSelfClaim()
	l := jobLease{At: a.jobs.now().UTC(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken, Resume: true, Lost: a.checkResumes(j)}
	if err := a.dispatch.whileOn(func() error { _, err := a.jobs.takeLease(j.ID, runDigest(j), l); return err }); err != nil {
		return
	}
	code, err := a.resumeSteps(ctx, tm, j, self)
	if err == nil {
		auditf("job_resumed", "job", j.ID, "kind", j.Run.Kind, "mode", runModeName(j.Run.Mode), "session", shortSessionID(j.Agent.Session))
		return
	}
	log.Printf("dispatch %s: resume: %v", j.ID, err)
	a.failDispatch(ctx, j.ID, code)
}

func (a *agentAPI) resumeSteps(ctx context.Context, tm taskMux, j job, self askClaim) (string, error) {
	// Picked before its lease was taken, which checks only the run: an
	// approval ended meanwhile resumes nothing.
	if err := a.stillApproved(j.ID); err != nil {
		return unapprovedCode, err
	}
	root := resumeRoot(j)
	hs, ok := a.findHistorySession(root, j.Agent.Kind, j.Agent.Session)
	if !ok {
		return "session_not_found", errSessionNotFound
	}
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return "snapshot", err
	}
	gid := ""
	if j.Worktree != nil {
		gid = j.Worktree.GroupID
	}
	if groupIndex(snap.Groups, gid) < 0 {
		g, ok := a.dispatchGroup(snap, j)
		if !ok {
			return "no_workspace", errors.New("the job's workspace is not open")
		}
		gid = g.ID
	}
	modeArgs, _, err := agentModeArgs(j.Run.Kind, j.Run.Mode)
	if err != nil {
		return "mode", err
	}
	dir := resumeFolder(j, hs)
	if !validTaskDir(dir) {
		return "dir", errTaskInvalidRoot
	}
	rctx, cancel := context.WithTimeout(ctx, taskNewShellWait+3*agentStartIdleWait+3*muxTimeout)
	// Checked again under the pane's lock, right before the line is typed.
	ready := a.leaseReady(j.ID, self)
	unlockTyping := a.dispatch.typingLock(j.ID)
	tab, err := a.resumeInTab(rctx, tm, gid, hs, false, dir, modeArgs, ready)
	unlockTyping()
	cancel()
	if tab.TabID != "" {
		// Recorded even when typing failed: the line may have gone in part,
		// and only the lease lets the failure find (and close) its tab.
		a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.Step, l.Tab, l.Pane, l.Dir = leaseAgent, tab.TabID, tab.PaneID, dir })
	}
	if errors.Is(err, errNoChange) {
		return "ended", errors.New("the job's resume was ended")
	}
	if errors.Is(err, errDispatchUnapproved) {
		return unapprovedCode, err
	}
	if err != nil {
		return "resume", err
	}
	auditf("agent-resume", "agent", hs.Agent, "session", shortSessionID(hs.ID), "where", "tab", "fork", false,
		"mode", runModeName(j.Run.Mode), "extra_flags", 0, "by", startedByDispatcher, "via", "dispatcher")
	until := time.Now().Add(agentStartTimeout + agentStartGrace)
	for time.Now().Before(until) && ctx.Err() == nil {
		if bound, _ := a.bindLeasePane(j.ID, tab.PaneID, nil, true); bound {
			return "", nil
		}
		// A refused bind returns at once: never a busy loop.
		sleepCtx(ctx, dispatchPoll)
	}
	return "bind", errors.New("the resumed agent's session was not found")
}

// jobBackToTodo moves job id back to todo, its agent gone, with why: what
// a gone agent's job does where it cannot be resumed here.
func (a *agentAPI) jobBackToTodo(id, code string) {
	_, err := a.jobs.update(id, "", func(j *job) error {
		if j.Agent == nil || jobFinished(j.State) {
			return errNoChange
		}
		j.State, j.Agent = "todo", nil
		if j.Dispatch == nil {
			j.Dispatch = &jobDispatch{}
		}
		j.Dispatch.Error = code
		a.jobs.addEvent(j, "run", "back to todo: its agent is gone and cannot be resumed here")
		return nil
	})
	if err == nil {
		auditf("job_back_to_todo", "job", id, "code", code)
	}
}

// resumeRoot is the folder j's agent ran in: its worktree, else the folder
// its run was approved for, "" when neither is known.
func resumeRoot(j job) string {
	if j.Worktree != nil {
		return j.Worktree.Dir
	}
	return j.approvedFolder()
}

// resumeFolder is where session hs of j's agent resumes: a run without a
// worktree only in the folder approved, never one below it that the session
// was in, which may be another worktree.
func resumeFolder(j job, hs historySession) string {
	root := resumeRoot(j)
	if j.Worktree == nil {
		return root
	}
	return resumeDir(root, hs)
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
