package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

// dispatchFake is a shell-start backend whose NewTab opens tab t7 with the
// pane %0 in group g, in the group's folder.
type dispatchFake struct {
	*shellStartFake
	newTabs []string
	closed  []string
	keys    []string
	// shellOnly: the new tab's pane shows no agent
	shellOnly bool
	// onNewTab runs once the new tab is there
	onNewTab func()
	// newTabCwd: the folder the new tab's pane first shows, the one asked
	// for when empty
	newTabCwd string
	// newTabLooks: how many snapshots show the new tab's pane in newTabCwd
	// before it moves to the folder asked for; 0 keeps it there
	newTabLooks int
	// tabDirs: the folders NewTaskTab was asked to open a tab in
	tabDirs []string
	// tabNames: the names of the tabs it was asked to open
	tabNames []string
	// onSnapshot runs before each snapshot, which fails with its error
	onSnapshot func() error
}

// noTaskTabs is a dispatchFake whose backend opens no tab at a folder (as
// psmux): the field hides NewTaskTab, so it is no taskMux.
type noTaskTabs struct {
	*dispatchFake
	NewTaskTab struct{}
}

func (f *dispatchFake) CloseTab(_ context.Context, id, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed, f.keys = append(f.closed, id), append(f.keys, key)
	return nil
}

func (f *dispatchFake) NewTab(_ context.Context, group, name string) (string, error) {
	return f.openTab(group, f.dir)
}

// NewTaskTab opens the same tab, its shell in dir, and records dir.
func (f *dispatchFake) NewTaskTab(_ context.Context, group, name, dir string) (taskTab, error) {
	f.mu.Lock()
	f.tabDirs, f.tabNames = append(f.tabDirs, dir), append(f.tabNames, name)
	f.mu.Unlock()
	id, err := f.openTab(group, dir)
	return taskTab{TabID: id, PaneID: shellStartPane, Target: shellStartPane}, err
}

// openTab opens tab t7 in group g, its pane in dir (newTabCwd when set).
func (f *dispatchFake) openTab(group, dir string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.newTabs = append(f.newTabs, group)
	g := &f.snap.Groups[0]
	p := Pane{ID: shellStartPane, Process: &ProcessInfo{Name: "claude", Cwd: cmp.Or(f.newTabCwd, dir)}, Agent: &AgentInfo{Name: "claude", Status: "idle"}}
	if f.shellOnly {
		p.Process.Name, p.Agent = "zsh", nil
	}
	g.Tabs = append(g.Tabs, Tab{ID: "t7", Key: "g:t7", Panes: []Pane{p}})
	if f.onNewTab != nil {
		f.mu.Unlock()
		f.onNewTab()
		f.mu.Lock()
	}
	return "t7", nil
}

func (f *dispatchFake) AgentSession(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return f.AgentSessionNow(ctx, paneID)
}

func (f *dispatchFake) Snapshot(context.Context) (Snapshot, error) {
	if f.onSnapshot != nil {
		if err := f.onSnapshot(); err != nil {
			return Snapshot{}, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.snap
	s.Groups = append([]Group(nil), s.Groups...)
	for gi := range s.Groups {
		g := &s.Groups[gi]
		g.Tabs = append([]Tab(nil), g.Tabs...)
		for ti := range g.Tabs {
			t := &g.Tabs[ti]
			t.Panes = append([]Pane(nil), t.Panes...)
			for pi := range t.Panes {
				if pr := t.Panes[pi].Process; pr != nil {
					c := *pr
					t.Panes[pi].Process = &c
				}
			}
		}
	}
	if f.newTabLooks > 0 && f.tabPane() != nil {
		if f.newTabLooks--; f.newTabLooks == 0 {
			f.tabPane().Process.Cwd = f.dir
		}
	}
	return s, nil
}

// tabPane is the new tab's pane in f.snap, nil before it opens.
func (f *dispatchFake) tabPane() *Pane {
	for ti, tb := range f.snap.Groups[0].Tabs {
		for pi, p := range tb.Panes {
			if tb.ID == "t7" && p.ID == shellStartPane {
				return &f.snap.Groups[0].Tabs[ti].Panes[pi]
			}
		}
	}
	return nil
}

func shortDispatch(t *testing.T) {
	t.Helper()
	wait, poll := dispatchPaneWait, dispatchPoll
	dispatchPaneWait, dispatchPoll = 2*time.Second, 10*time.Millisecond
	t.Cleanup(func() { dispatchPaneWait, dispatchPoll = wait, poll })
}

// A dispatched start opens a tab in the job's workspace, starts its agent
// there without the prompt, and gives the job that agent in the write that
// clears the lease.
// dispatchStartTest is an agent API over a dispatchFake whose group g is a
// repository, with an approved job to do there (mode plan).
func dispatchStartTest(t *testing.T) (*agentAPI, *dispatchFake, job) {
	t.Helper()
	shortStart(t)
	shortDispatch(t)
	setShellStartProc(t, "claude")
	stubUnattended(t, false)
	dir := t.TempDir()
	f := &dispatchFake{shellStartFake: &shellStartFake{taskFakeMux: newTaskFake(t, dir)}}
	f.snap.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "zsh", Cwd: dir}
	f.shell = "zsh"
	f.text[shellStartPane] = "% "
	mux := http.NewServeMux()
	a := registerMuxRoutes(mux, f, newStreamTokenStore(), nil, nil)
	a.sessions = newTTLCache[agentLookup](0)
	fr := &fakeRepos{repos: map[string]gitRepoInfo{dir: {Top: dir, Main: dir}}}
	a.nester = newTestNester(fr.lookup)
	store, err := newJobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.jobs = store
	a.dispatch = newDispatcher("")
	// Automation on: a lease is taken only then.
	a.dispatch.cfg.cur = dispatchSettings{Enabled: true, MaxWorking: 2, CPUPercent: 70, MemPercent: 80, PlanPercent: 90}
	ctx := context.Background()
	// The nester learns the group's repository.
	deadline := time.Now().Add(5 * time.Second)
	for {
		snap, _ := a.freshSnapshot(ctx)
		if len(a.groupRepos(snap, true)) == 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	j, _ := store.create(job{Title: "a", Prompt: "fix it", State: "todo", Workspace: "g", Repo: dir,
		Run: &jobRun{Kind: "claude", Mode: "plan", Setup: runSetupFull}})
	j, _ = store.update(j.ID, "", func(j *job) error {
		j.Run.Approval = &jobRunApproval{By: "password", Digest: runDigest(*j), Folder: dir}
		return nil
	})
	return a, f, j
}

func TestDispatchJobStartsAgent(t *testing.T) {
	logs := captureLog(t)
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	store := a.jobs
	f.setAgent(AgentSession{ID: testSessionID, Agent: "claude", Target: shellStartPane, PID: 4242}, true)
	snap, _ := a.freshSnapshot(ctx)
	next, resume, ok := a.nextDispatch(snap)
	if !ok || resume || next.ID != j.ID {
		t.Fatalf("next = %+v %v %v", next.ID, resume, ok)
	}
	a.dispatchJob(ctx, next)
	got, _ := store.job(j.ID)
	if got.leasing() || got.Agent == nil || got.Agent.PaneID != shellStartPane || got.State != "active" ||
		got.StartedBy != startedByDispatcher || got.Dispatch == nil || !got.Dispatch.Prompt || got.Dispatch.Fails != 0 {
		t.Fatalf("job %+v dispatch %+v\n%s", got, got.Dispatch, logs)
	}
	typed := f.typedLines()
	if len(typed) != 1 || !strings.HasPrefix(typed[0], shellStartPane+" claude") || !strings.Contains(typed[0], "plan") ||
		strings.Contains(typed[0], "fix it") || !strings.Contains(typed[0], "'--append-system-prompt' \"$(command cat -- ") {
		t.Errorf("typed %q", typed)
	}
	// The preamble went as the agent's system instructions: the prompt will
	// be typed alone.
	if got.Dispatch.Preamble != preambleSystem {
		t.Errorf("preamble %q", got.Dispatch.Preamble)
	}
	if len(f.newTabs) != 1 || f.newTabs[0] != "g" {
		t.Errorf("tabs %q", f.newTabs)
	}
	for _, want := range []string{`audit: job_dispatched job="` + j.ID + `" kind="claude" mode="plan"`,
		`audit: agent_start pane="%0" kind="claude" mode="plan" started="true" by="dispatcher" job="` + j.ID + `" preamble_system="true"`,
		`audit: job_bound job="` + j.ID + `" pane="%0" by="dispatcher"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("no %s in\n%s", want, logs)
		}
	}
}

// A shell that cannot read a file into one argument (pwsh) starts the agent
// without the preamble: it goes before the prompt then.
func TestDispatchJobPreambleFallsBack(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	f.shell = "pwsh"
	f.setAgent(AgentSession{ID: testSessionID, Agent: "claude", Target: shellStartPane, PID: 4242}, true)
	snap, _ := a.freshSnapshot(ctx)
	next, _, ok := a.nextDispatch(snap)
	if !ok {
		t.Fatal("nothing to dispatch")
	}
	a.dispatchJob(ctx, next)
	got, _ := a.jobs.job(j.ID)
	typed := f.typedLines()
	if got.Agent == nil || len(typed) != 1 || strings.Contains(typed[0], "--append-system-prompt") || got.Dispatch.Preamble != "" {
		t.Errorf("typed %q dispatch %+v", typed, got.Dispatch)
	}
}

// A start that fails closes the tab it opened and counts the failure; the
// job waits for the next round.
func TestDispatchJobStartFails(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	f.shellOnly = true
	f.busy[shellStartPane] = true
	logs := captureLog(t)
	a.dispatchJob(ctx, j)
	got, _ := a.jobs.job(j.ID)
	if got.leasing() || got.Agent != nil || got.State != "todo" || got.Dispatch == nil || got.Dispatch.Fails != 1 || got.Dispatch.Failed {
		t.Fatalf("job %+v dispatch %+v", got, got.Dispatch)
	}
	// Closed through its pane, by the tab's key: never an index alone.
	if len(f.closed) != 1 || f.closed[0] != "t7" || f.keys[0] != "g:t7" || len(f.typedLines()) != 0 {
		t.Errorf("closed %q %q typed %q", f.closed, f.keys, f.typedLines())
	}
	if !strings.Contains(logs.String(), `audit: job_dispatch_failed job="`+j.ID+`" code="start" final="false"`) {
		t.Errorf("audit:\n%s", logs)
	}
	// Taken by another start meanwhile: nothing is started.
	a.dispatch.take(j.ID)
	a.dispatchJob(ctx, j)
	a.dispatch.done(j.ID)
	if len(f.newTabs) != 1 {
		t.Errorf("tabs %q", f.newTabs)
	}
}

// A job whose approval ends while its start is under way (a trigger turned
// off during the fetch, the run changed) starts no agent: what the start
// made is undone, and the user is not told of a failure.
func TestDispatchJobApprovalEndsMidStart(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	f.shellOnly = true
	f.onNewTab = func() {
		a.jobs.update(j.ID, "", func(j *job) error { j.Run.Approval = nil; return nil })
	}
	told := 0
	a.dispatchFailed = func(string) { told++ }
	logs := captureLog(t)
	a.dispatchJob(ctx, j)
	got, _ := a.jobs.job(j.ID)
	if got.leasing() || got.Agent != nil || got.State != "todo" || got.Dispatch == nil || got.Dispatch.Error != unapprovedCode {
		t.Fatalf("job %+v dispatch %+v\n%s", got, got.Dispatch, logs)
	}
	if len(f.typedLines()) != 0 || len(f.closed) != 1 || f.closed[0] != "t7" {
		t.Errorf("typed %q closed %q", f.typedLines(), f.closed)
	}
	if told != 0 {
		t.Error("the user was told of a failure")
	}
	if !strings.Contains(logs.String(), `audit: job_dispatch_failed job="`+j.ID+`" code="unapproved"`) {
		t.Errorf("audit:\n%s", logs)
	}
}

// checkedRunSource keeps one template; ok is what its runParamsOK says.
type checkedRunSource struct {
	t  runTemplate
	ok bool
}

func (s *checkedRunSource) runTemplate(string) (runTemplate, bool) { return s.t, true }
func (s *checkedRunSource) runParamsOK(string, runParams) bool     { return s.ok }

// A derived job picked whose approval ended before its lease was taken
// (the lease checks only its run) opens nothing: for a review, fetches
// nothing.
func TestDispatchJobApprovalEndedBeforeLease(t *testing.T) {
	a, f, j := dispatchStartTest(t)
	tpl := runTemplate{Rule: scheduleRule, Title: "derived", Prompt: "fix it", Workspace: "g", Repo: j.Repo,
		Run: jobRun{Kind: "claude", Mode: "plan", Setup: runSetupFull}}
	tpl.Run.Approval = &jobRunApproval{By: "password", Digest: templateDigest(tpl)}
	src := &checkedRunSource{t: tpl, ok: true}
	a.runSources = map[string]runTemplateSource{"fake": src}
	d := deriveJob(tpl, runParams{})
	d.Run.ApprovedFrom = &jobRunSource{Source: "fake", ID: "s1", Digest: templateDigest(tpl)}
	a.jobs.update(j.ID, "", func(j *job) error { j.State = "done"; return nil })
	d, _ = a.jobs.create(d)
	if !a.dispatchApproved(d) {
		t.Fatal("not approved")
	}
	src.ok = false
	a.dispatchJob(context.Background(), d)
	got, _ := a.jobs.job(d.ID)
	if got.leasing() || len(f.newTabs) != 0 || got.Dispatch == nil || got.Dispatch.Error != unapprovedCode {
		t.Fatalf("tabs %q dispatch %+v", f.newTabs, got.Dispatch)
	}
}

// A resume checks the approval too: before anything, and under the pane's
// lock right before the line is typed (leaseReady, shared with a start).
func TestResumeApprovalEnded(t *testing.T) {
	a, f, j := dispatchStartTest(t)
	tpl := runTemplate{Rule: scheduleRule, Title: "derived", Prompt: "fix it", Workspace: "g", Repo: j.Repo,
		Run: jobRun{Kind: "claude", Mode: "plan", Setup: runSetupFull}}
	tpl.Run.Approval = &jobRunApproval{By: "password", Digest: templateDigest(tpl)}
	src := &checkedRunSource{t: tpl, ok: true}
	a.runSources = map[string]runTemplateSource{"fake": src}
	d := deriveJob(tpl, runParams{})
	d.Run.ApprovedFrom = &jobRunSource{Source: "fake", ID: "s1", Digest: templateDigest(tpl)}
	d.State, d.Agent = "active", &jobAgent{Kind: "claude", Session: "s"}
	d, _ = a.jobs.create(d)
	self := askSelfClaim()
	if _, err := a.jobs.takeLease(d.ID, runDigest(d), jobLease{At: time.Now().UTC(), PID: self.PID, ProcStart: self.ProcStart,
		Step: leaseTaken, Resume: true}); err != nil {
		t.Fatal(err)
	}
	ready := a.leaseReady(d.ID, self)
	if err := ready(); err != nil {
		t.Fatalf("approved: %v", err)
	}
	src.ok = false
	if err := ready(); !errors.Is(err, errDispatchUnapproved) {
		t.Errorf("ready: %v", err)
	}
	if code, err := a.resumeSteps(context.Background(), f, d, self); code != unapprovedCode || !errors.Is(err, errDispatchUnapproved) {
		t.Errorf("resume: %q %v", code, err)
	}
	if len(f.newTabs) != 0 {
		t.Errorf("tabs %q", f.newTabs)
	}
	// Another process's lease: ended, whatever the approval
	if err := a.leaseReady(d.ID, askClaim{PID: self.PID + 1})(); !errors.Is(err, errNoChange) {
		t.Errorf("not self's: %v", err)
	}
}

// What a failed start leaves: never a tab whose pane is gone (its index may
// be a tab the user opened since), never an agent that runs in its pane
// (the lease waits for it), and nothing at all when the server stops.
func TestDispatchFailKeeps(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	self := askSelfClaim()
	lease := func(l jobLease) {
		t.Helper()
		l.At, l.PID, l.ProcStart = time.Now(), self.PID, self.ProcStart
		leaseJob(t, a.jobs, j.ID, l)
	}
	// The pane is gone: the tab id is not closed.
	lease(jobLease{Step: leaseAgent, Tab: "t1", Pane: "%9"})
	a.failDispatch(ctx, j.ID, "start")
	if got, _ := a.jobs.job(j.ID); got.leasing() || got.Dispatch.Fails != 1 || len(f.closed) != 0 {
		t.Fatalf("pane gone: %+v closed %q", got.Dispatch, f.closed)
	}
	// An agent runs in its pane: the lease waits for it, nothing counted.
	f.NewTab(ctx, "g", "")
	// Another server's lease whose pane id now names a pane in another
	// folder (tmux numbers panes again once its server starts again): that
	// pane is not the lease's, never closed nor taken, and its own tab may
	// still be open: the job stops for the user, no failure counted.
	leaseJob(t, a.jobs, j.ID, jobLease{At: time.Now(), PID: 1 << 30, ProcStart: "gone", Step: leaseDialog, Tab: "t7",
		Pane: shellStartPane, Dir: t.TempDir()})
	snap, _ := a.freshSnapshot(ctx)
	list, _ := a.jobs.jobs()
	a.settleLeases(ctx, snap, list)
	if got, _ := a.jobs.job(j.ID); got.leasing() || got.Agent != nil || got.Dispatch.Fails != 1 || !got.Dispatch.Failed ||
		got.Dispatch.Error != tabLeft || len(f.closed) != 0 {
		t.Fatalf("reused pane id: %+v %+v closed %q", got.Agent, got.Dispatch, f.closed)
	}
	a.jobs.update(j.ID, "", func(j *job) error { j.Dispatch.Failed = false; return nil })
	lease(jobLease{Step: leaseAgent, Tab: "t7", Pane: shellStartPane, Dir: f.dir})
	a.failDispatch(ctx, j.ID, "start_timeout")
	got, _ := a.jobs.job(j.ID)
	if !got.leasing() || got.Dispatch.Lease.Step != leaseSession || got.Dispatch.Fails != 1 || len(f.closed) != 0 {
		t.Fatalf("agent there: %+v closed %q", got.Dispatch, f.closed)
	}
	// Its agent shows a dialog now: the lease waits on that dialog.
	setPaneAgentStatus(f, shellStartPane, "blocked")
	snap, _ = a.freshSnapshot(ctx)
	list, _ = a.jobs.jobs()
	a.settleLeases(ctx, snap, list)
	if got, _ := a.jobs.job(j.ID); !got.leasing() || got.Dispatch.Lease.Step != leaseDialog {
		t.Fatalf("dialog seen: %+v", got.Dispatch)
	}
	// The server stops: the lease stays for the next one.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	f.shellOnly = true
	a.failDispatch(cctx, j.ID, "start")
	if got, _ := a.jobs.job(j.ID); !got.leasing() || got.Dispatch.Fails != 1 {
		t.Fatalf("stopped: %+v", got.Dispatch)
	}
	// The user closed the dialog (its agent left the pane): the job stops
	// at once for the user's retry, with no failure counted and no push.
	var told []string
	a.dispatchFailed = func(id string) { told = append(told, id) }
	f.mu.Lock()
	for ti, tb := range f.snap.Groups[0].Tabs {
		for pi, p := range tb.Panes {
			if p.ID == shellStartPane {
				f.snap.Groups[0].Tabs[ti].Panes[pi].Agent = nil
				f.snap.Groups[0].Tabs[ti].Panes[pi].Process = &ProcessInfo{Name: "zsh", Cwd: f.dir}
			}
		}
	}
	f.mu.Unlock()
	snap, _ = a.freshSnapshot(ctx)
	list, _ = a.jobs.jobs()
	a.settleLeases(ctx, snap, list)
	got, _ = a.jobs.job(j.ID)
	if got.leasing() || !got.Dispatch.Failed || got.Dispatch.Fails != 1 || got.Dispatch.Error != dialogClosed || len(told) != 0 {
		t.Fatalf("dialog closed: %+v told %q", got.Dispatch, told)
	}
	if _, ok, _ := a.nextDispatch(snap); ok {
		t.Error("a job whose dialog was closed is started again")
	}
}

// The user ending the job while its start waits on a dialog drops the
// lease; a start whose lease is gone starts no agent.
func TestDispatchEndedByUser(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	if _, err := a.jobs.takeLease(j.ID, runDigest(j), jobLease{At: time.Now(), PID: 1 << 30, ProcStart: "x", Step: leaseTaken}); err != nil {
		t.Fatal(err)
	}
	code, err := a.dispatchSteps(ctx, j, askSelfClaim())
	if code != "ended" || err == nil || len(f.typedLines()) != 0 {
		t.Errorf("code %q err %v typed %q", code, err, f.typedLines())
	}
}

// A workspace whose panes are in different folders tells nothing of where
// the run would start: no tab is opened there.
func TestDispatchNeedsOneFolder(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	f.mu.Lock()
	g := &f.snap.Groups[0]
	g.Tabs = append(g.Tabs, Tab{ID: "t2", Key: "g:t2", Panes: []Pane{{ID: "%5", Process: &ProcessInfo{Name: "zsh", Cwd: t.TempDir()}}}})
	f.mu.Unlock()
	snap, _ := a.freshSnapshot(ctx)
	if _, _, err := a.startGroup(snap, j); err != errRunNoFolder {
		t.Errorf("err %v", err)
	}
	if _, _, ok := a.nextDispatch(snap); ok {
		t.Error("picked")
	}
	if code, err := a.dispatchSteps(ctx, j, askSelfClaim()); err != errRunNoFolder || code != errRunNoFolder.code || len(f.newTabs) != 0 {
		t.Errorf("%s %v tabs %q", code, err, f.newTabs)
	}
}

// tmux shows a new pane in its own server's folder for a moment before the
// shell's: the tab is waited for in the group's folder, not refused at the
// first look.
func TestDispatchTabWaitsForItsFolder(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	// The first two looks after the tab opens see the other folder.
	f.newTabCwd, f.newTabLooks = t.TempDir(), 2
	snap, _ := a.freshSnapshot(ctx)
	g, ok := a.dispatchGroup(snap, j)
	if !ok {
		t.Fatal("no group for the job")
	}
	p, err := a.dispatchTab(ctx, j, g, f.dir, askSelfClaim())
	if err != nil || p.pane.ID != shellStartPane {
		t.Fatalf("pane %q err %v", p.pane.ID, err)
	}
}

// The tab is opened in the folder given, not where the backend would
// open it (tmux and Zellij: this server's own folder).
func TestDispatchTabOpensInWorkspaceFolder(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	snap, _ := a.freshSnapshot(ctx)
	g, ok := a.dispatchGroup(snap, j)
	if !ok {
		t.Fatal("no group for the job")
	}
	if _, err := a.dispatchTab(ctx, j, g, f.dir, askSelfClaim()); err != nil {
		t.Fatal(err)
	}
	if len(f.tabDirs) != 1 || f.tabDirs[0] != f.dir {
		t.Errorf("tab dirs %q, want %q", f.tabDirs, f.dir)
	}
}

// A backend that opens no tab at a folder gets a plain new tab, still
// checked for the workspace's folder.
func TestDispatchTabWithoutTaskTabs(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	a.m = noTaskTabs{dispatchFake: f}
	if _, ok := a.m.(taskMux); ok {
		t.Fatal("noTaskTabs is a taskMux")
	}
	snap, _ := a.freshSnapshot(ctx)
	g, ok := a.dispatchGroup(snap, j)
	if !ok {
		t.Fatal("no group for the job")
	}
	p, err := a.dispatchTab(ctx, j, g, f.dir, askSelfClaim())
	if err != nil || p.pane.ID != shellStartPane || len(f.newTabs) != 1 || len(f.tabDirs) != 0 {
		t.Errorf("pane %q err %v tabs %q dirs %q", p.pane.ID, err, f.newTabs, f.tabDirs)
	}
}

// A new tab that stays in another folder is refused once the wait ends.
func TestDispatchTabInAnotherFolder(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	f.newTabCwd = t.TempDir()
	snap, _ := a.freshSnapshot(ctx)
	g, ok := a.dispatchGroup(snap, j)
	if !ok {
		t.Fatal("no group for the job")
	}
	start := time.Now()
	_, err := a.dispatchTab(ctx, j, g, f.dir, askSelfClaim())
	if err == nil || !strings.Contains(err.Error(), "another folder") {
		t.Fatalf("err %v", err)
	}
	if time.Since(start) < dispatchPaneWait {
		t.Errorf("refused after %v, before the wait (%v) ended", time.Since(start), dispatchPaneWait)
	}
}

// setPaneAgentStatus sets the status of the agent in pane id.
func setPaneAgentStatus(f *dispatchFake, id, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for ti, tb := range f.snap.Groups[0].Tabs {
		for pi, p := range tb.Panes {
			if p.ID == id && p.Agent != nil {
				ag := *p.Agent
				ag.Status = status
				f.snap.Groups[0].Tabs[ti].Panes[pi].Agent = &ag
			}
		}
	}
}

// A lease waiting only on its agent's session (no dialog seen) whose agent
// leaves is a failed start, never a closed dialog.
func TestDispatchSessionWaitNotDialog(t *testing.T) {
	ctx := context.Background()
	a, f, j := dispatchStartTest(t)
	self := askSelfClaim()
	f.NewTab(ctx, "g", "")
	leaseJob(t, a.jobs, j.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseBind,
		Tab: "t7", Pane: shellStartPane, Dir: f.dir})
	// A failed bind recorded stays one while its agent waits.
	a.holdLease(j.ID, false)
	if got, _ := a.jobs.job(j.ID); got.Dispatch.Lease.Step != leaseBind {
		t.Fatalf("bind kept: %+v", got.Dispatch.Lease)
	}
	leaseJob(t, a.jobs, j.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseSession,
		Tab: "t7", Pane: shellStartPane, Dir: f.dir})
	f.mu.Lock()
	for ti, tb := range f.snap.Groups[0].Tabs {
		for pi, p := range tb.Panes {
			if p.ID == shellStartPane {
				f.snap.Groups[0].Tabs[ti].Panes[pi].Agent = nil
				f.snap.Groups[0].Tabs[ti].Panes[pi].Process = &ProcessInfo{Name: "zsh", Cwd: f.dir}
			}
		}
	}
	f.mu.Unlock()
	snap, _ := a.freshSnapshot(ctx)
	list, _ := a.jobs.jobs()
	a.settleLeases(ctx, snap, list)
	got, _ := a.jobs.job(j.ID)
	if got.leasing() || got.Dispatch.Error != "abandoned" || got.Dispatch.Fails != 1 || got.Dispatch.Failed {
		t.Fatalf("%+v", got.Dispatch)
	}
}

// Ending a job waits for a start whose last check passed to type its line.
func TestEndingJobWaitsForTyping(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	j := approvedJob(t, jt.agent.jobs, "a", "")
	unlock := jt.agent.dispatch.typingLock(j.ID)
	done := make(chan int, 1)
	go func() {
		code, _ := jt.patch("socket", j.ID, map[string]any{"state": "abandoned"})
		done <- code
	}()
	select {
	case <-done:
		t.Fatal("ended while a line was being typed")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	if code := <-done; code != http.StatusOK {
		t.Errorf("PATCH = %d", code)
	}
	// Nothing kept once nobody holds it, nor for a job that is not there.
	if code, _ := jt.patch("socket", "0000000000000000", map[string]any{"state": "abandoned"}); code != http.StatusNotFound {
		t.Errorf("PATCH unknown = %d", code)
	}
	if n := jt.agent.dispatch.typingHeld(); n != 0 {
		t.Errorf("typing entries left: %d", n)
	}
}
