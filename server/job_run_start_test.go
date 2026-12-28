package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// runStartTest is dispatchStartTest with Automation off, its job approved in
// mode, the dispatcher's lifetime begun and the job routes served.
type runStartTest struct {
	*jobsTest
	a  *agentAPI
	f  *dispatchFake
	id string
}

func newRunStartTest(t *testing.T, mode string) runStartTest {
	t.Helper()
	a, f, j := dispatchStartTest(t)
	a.dispatch.cfg.cur.Enabled = false
	a.dispatch.begin(t.Context())
	mux := http.NewServeMux()
	a.registerJobRoutes(mux)
	rt := runStartTest{jobsTest: &jobsTest{t: t, mux: mux, agent: a}, a: a, f: f, id: j.ID}
	rt.edit(func(j *job) { j.Run.Mode = mode })
	rt.approve()
	f.setAgent(AgentSession{ID: testSessionID, Agent: "claude", Target: shellStartPane, PID: 4242}, true)
	return rt
}

func (rt runStartTest) edit(op func(j *job)) {
	rt.t.Helper()
	if _, err := rt.a.jobs.update(rt.id, "", func(j *job) error { op(j); return nil }); err != nil {
		rt.t.Fatal(err)
	}
}

func (rt runStartTest) approve() {
	rt.t.Helper()
	code, out := rt.approveShown(rt.id)
	if code != http.StatusOK {
		rt.t.Fatalf("approve = %d %v", code, out)
	}
}

// start asks for the start with the run's digest and what more names.
func (rt runStartTest) start(as string, more map[string]any) (int, map[string]any) {
	rt.t.Helper()
	body := map[string]any{"digest": runDigest(rt.stored(rt.id))}
	for k, v := range more {
		body[k] = v
	}
	return rt.do(as, http.MethodPost, "/api/mux/jobs/"+rt.id+"/run/start", body)
}

// settled waits for the start under way to end.
func (rt runStartTest) settled() job {
	rt.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if j := rt.stored(rt.id); !j.leasing() && !rt.a.dispatch.busy(rt.id) {
			return j
		}
		if time.Now().After(deadline) {
			rt.t.Fatalf("still starting: %+v", rt.stored(rt.id).Dispatch)
		}
	}
}

// refused: the start answers code and opened, typed and changed nothing.
func (rt runStartTest) refused(what string, more map[string]any, status int, code string) {
	rt.t.Helper()
	if got, out := rt.start("socket", more); got != status || out["code"] != code {
		rt.t.Errorf("%s = %d %v, want %d %s", what, got, out, status, code)
	}
	if j := rt.stored(rt.id); len(rt.f.newTabs) != 0 || len(rt.f.typedLines()) != 0 || j.leasing() || j.Agent != nil {
		rt.t.Errorf("%s: tabs %q typed %q job %+v", what, rt.f.newTabs, rt.f.typedLines(), j)
	}
}

// With Automation off, start --job starts the job's agent in the bypass mode
// the user approved, from the pane that asked, and once.
func TestRunStartUsesApprovedMode(t *testing.T) {
	logs := captureLog(t)
	rt := newRunStartTest(t, "bypass")
	code, out := rt.start("socket", map[string]any{"startedBy": "g:orch", "name": "fixer", "kind": "claude", "mode": "bypass", "workspace": "g", "prompt": "fix it"})
	if code != http.StatusAccepted || out["job"].(map[string]any)["dispatch"].(map[string]any)["lease"] == nil {
		t.Fatalf("start = %d %v", code, out)
	}
	j := rt.settled()
	if j.Agent == nil || j.State != "active" || j.StartedBy != "g:orch" || !j.Dispatch.Used || !j.Dispatch.Manual || !j.Dispatch.Prompt {
		t.Fatalf("job %+v dispatch %+v\n%s", j, j.Dispatch, logs)
	}
	if typed := rt.f.typedLines(); len(typed) != 1 || !strings.Contains(typed[0], "--dangerously-skip-permissions") && !strings.Contains(typed[0], "bypassPermissions") {
		t.Errorf("typed %q", typed)
	}
	if len(rt.f.tabNames) != 1 || rt.f.tabNames[0] != "fixer" {
		t.Errorf("tab names %q", rt.f.tabNames)
	}
	for _, want := range []string{`audit: job_dispatched job="` + rt.id + `" kind="claude" mode="bypass"`, `by="socket"`, `started_by="g:orch"`,
		`audit: agent_start pane="%0" kind="claude" mode="bypass" started="true"`, `asked="true"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("no %s in\n%s", want, logs)
		}
	}
	if texts := jobEventTextsOf(j, "run"); !strings.Contains(strings.Join(texts, "|"), "started by Termote, as start --job asked") {
		t.Errorf("events %q", texts)
	}
	select {
	case <-rt.a.dispatch.wakeCh:
	default:
		t.Error("the dispatcher is not woken for the prompt")
	}
	// Its agent is never resumed with that mode.
	f, _ := rt.a.jobs.file()
	if rt.a.needsResume(f, Snapshot{}, j) {
		t.Error("resumed")
	}
	// Back to do: the approval was for that start, for start --job and
	// Automation alike.
	rt.a.jobBackToTodo(rt.id, "gone")
	if v := rt.a.runViewOf(rt.stored(rt.id)); v.Approved || !v.Used || v.CLIStart != "run_used" || v.Blocked != "" {
		t.Errorf("view %+v", v)
	}
	if code, out := rt.start("socket", nil); code != http.StatusConflict || out["code"] != "run_used" {
		t.Errorf("again = %d %v", code, out)
	}
	snap, _ := rt.a.freshSnapshot(t.Context())
	if next, _, ok := rt.a.nextDispatch(snap); ok {
		t.Errorf("Automation takes %+v", next)
	}
	if _, err := rt.a.jobs.takeLease(rt.id, runDigest(rt.stored(rt.id)), jobLease{}); !errors.Is(err, errRunUsed) {
		t.Errorf("lease: %v", err)
	}
	// The user's new approval is good for one more.
	rt.approve()
	if j := rt.stored(rt.id); j.Dispatch.Used || j.Dispatch.Failed || j.Dispatch.Error != "" {
		t.Errorf("after the new approval %+v", j.Dispatch)
	}
	if v := rt.a.runViewOf(rt.stored(rt.id)); !v.Approved || v.Used || v.CLIStart != "run_approved" {
		t.Errorf("view %+v", v)
	}
}

// A mode that does not loosen is not used up by its start.
func TestRunStartPlanModeIsNotSpent(t *testing.T) {
	rt := newRunStartTest(t, "plan")
	if code, out := rt.start("socket", nil); code != http.StatusAccepted {
		t.Fatalf("start = %d %v", code, out)
	}
	j := rt.settled()
	if j.Agent == nil || j.Dispatch.Used || j.StartedBy != "cli" {
		t.Fatalf("job %+v dispatch %+v", j, j.Dispatch)
	}
	rt.a.jobBackToTodo(rt.id, "gone")
	if v := rt.a.runViewOf(rt.stored(rt.id)); !v.Approved || v.Used {
		t.Errorf("view %+v", v)
	}
}

// Anything that differs from what the user approved refuses the start.
func TestRunStartMismatch(t *testing.T) {
	for what, more := range map[string]map[string]any{
		"kind":      {"kind": "codex"},
		"mode":      {"mode": "plan"},
		"default":   {"mode": "default"},
		"workspace": {"workspace": "other"},
		"branch":    {"branch": "feat/x"},
		"base":      {"base": "main"},
		"prompt":    {"prompt": "something else"},
	} {
		t.Run(what, func(t *testing.T) {
			newRunStartTest(t, "bypass").refused(what, more, http.StatusConflict, "run_mismatch")
		})
	}
	in := runStartInput{Branch: new(string), Base: new(string)}
	*in.Branch, *in.Base = "fix/a", "main"
	j := job{Run: &jobRun{Kind: "claude", Worktree: &jobRunTree{Branch: "fix/a", Base: "main"}}}
	if what := in.differs(j, "g"); what != "" {
		t.Errorf("the run's own worktree differs: %s", what)
	}
	*in.Branch = "fix/b"
	if what := in.differs(j, "g"); what != "the worktree's branch" {
		t.Errorf("another branch: %q", what)
	}
}

// A job changed after its approval waits for the user again: its prompt, its
// mode, its worktree, its setup or its repository.
func TestRunStartChangedAfterApproval(t *testing.T) {
	for what, op := range map[string]func(j *job){
		"prompt":     func(j *job) { j.Prompt = "rm things" },
		"mode":       func(j *job) { j.Run.Mode = "auto" },
		"kind":       func(j *job) { j.Run.Kind = "codex" },
		"branch":     func(j *job) { j.Run.Worktree = &jobRunTree{Branch: "other"} },
		"setup":      func(j *job) { j.Run.Setup = runSetupNone },
		"repository": func(j *job) { j.Repo = "/elsewhere" },
	} {
		t.Run(what, func(t *testing.T) {
			rt := newRunStartTest(t, "bypass")
			was := runDigest(rt.stored(rt.id))
			rt.edit(op)
			rt.refused(what, nil, http.StatusConflict, "run_unapproved")
			rt.refused(what+", old digest", map[string]any{"digest": was}, http.StatusConflict, "run_unapproved")
			if v := rt.a.runViewOf(rt.stored(rt.id)); v.CLIStart != "run_unapproved" {
				t.Errorf("view %+v", v)
			}
		})
	}
	// Changed and approved again since the command read it.
	rt := newRunStartTest(t, "bypass")
	was := runDigest(rt.stored(rt.id))
	rt.edit(func(j *job) { j.Prompt = "another task" })
	rt.approve()
	rt.refused("read before", map[string]any{"digest": was}, http.StatusConflict, "run_changed")
	rt.refused("no digest", map[string]any{"digest": ""}, http.StatusConflict, "run_changed")
}

func TestRunStartRefusals(t *testing.T) {
	for what, c := range map[string]struct {
		op     func(rt runStartTest)
		status int
		code   string
	}{
		"never approved": {func(rt runStartTest) { rt.edit(func(j *job) { j.Run.Approval = nil }) }, http.StatusConflict, "run_unapproved"},
		"no run":         {func(rt runStartTest) { rt.edit(func(j *job) { j.Run = nil }) }, http.StatusConflict, "run_none"},
		"done":           {func(rt runStartTest) { rt.edit(func(j *job) { j.State = "done" }) }, http.StatusConflict, errJobNotTodo.code},
		"dispatching":    {func(rt runStartTest) { rt.a.dispatch.take(rt.id) }, http.StatusConflict, "job_dispatching"},
		"stopped": {func(rt runStartTest) {
			rt.edit(func(j *job) { j.Dispatch = &jobDispatch{Failed: true} })
		}, http.StatusConflict, "run_stopped"},
		"worktree bound": {func(rt runStartTest) { rt.edit(func(j *job) { j.Worktree = &jobTree{Dir: "/x"} }) }, http.StatusConflict, "run_bound"},
		"waits": {func(rt runStartTest) {
			o, _ := rt.a.jobs.create(job{Title: "first", State: "todo"})
			rt.edit(func(j *job) { j.After = []string{o.ID} })
		}, http.StatusConflict, "job_waits"},
		"workspace closed": {func(rt runStartTest) {
			rt.f.mu.Lock()
			rt.f.snap.Groups = nil
			rt.f.mu.Unlock()
		}, http.StatusConflict, "run_no_workspace"},
		"dispatcher not running": {func(rt runStartTest) { rt.a.dispatch.begin(nil) }, errJobsUnavailable.status, errJobsUnavailable.code},
	} {
		t.Run(what, func(t *testing.T) {
			rt := newRunStartTest(t, "bypass")
			c.op(rt)
			var more map[string]any
			if rt.stored(rt.id).Run == nil {
				more = map[string]any{"digest": "x"}
			}
			rt.refused(what, more, c.status, c.code)
		})
	}
	rt := newRunStartTest(t, "bypass")
	rt.a.jobs.changeFile(func(f *jobFile) error {
		f.Asks = append(f.Asks, ask{ID: "Q1", Job: rt.id, State: askOpen, Text: "which?", CreatedBy: "g:orch", Created: time.Now(), Updated: time.Now()})
		return nil
	})
	rt.refused("open question", nil, errJobOpenAsk.status, errJobOpenAsk.code)

	rt = newRunStartTest(t, "bypass")
	rt.refused("another Termote's key", map[string]any{"startedBy": originKeyPrefix + "x"}, http.StatusBadRequest, "job_invalid")
	if code, _ := rt.do("socket", http.MethodPost, "/api/mux/jobs/"+rt.id+"/run/start", "{"); code != http.StatusBadRequest {
		t.Errorf("no JSON = %d", code)
	}
	if code, out := rt.do("socket", http.MethodPost, "/api/mux/jobs/nope/run/start", map[string]any{}); code != http.StatusNotFound {
		t.Errorf("no such job = %d %v", code, out)
	}
	if code, _ := rt.do("socket", http.MethodGet, "/api/mux/jobs/"+rt.id+"/run/start", nil); code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", code)
	}
}

// The panes cannot be read, or the job changes between the checks and the
// lease: nothing starts, and the job is free for the next start.
func TestRunStartLostBeforeLease(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.f.onSnapshot = func() error { return errors.New("no backend") }
	if code, _ := rt.start("socket", nil); code != http.StatusInternalServerError {
		t.Errorf("no snapshot = %d", code)
	}
	rt.f.onSnapshot = func() error {
		rt.f.onSnapshot = nil
		rt.edit(func(j *job) { j.Prompt = "swapped" })
		return nil
	}
	rt.refused("changed meanwhile", nil, http.StatusConflict, "run_changed")
	if rt.a.dispatch.busy(rt.id) {
		t.Error("still taken")
	}
}

// A name the backend would refuse halfway is refused before the lease.
func TestRunStartName(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.refused("control character", map[string]any{"name": "a\nb"}, http.StatusBadRequest, "job_invalid")
	rt.a.wm = &gitWorktreeMux{validName: validTmuxGroupName}
	j := job{Run: &jobRun{}}
	if !rt.a.startNameOK(j, "v1.2") {
		t.Error("a tab named v1.2")
	}
	j.Run.Worktree = &jobRunTree{Branch: "b"}
	if rt.a.startNameOK(j, "v1.2") || !rt.a.startNameOK(j, "v1") || !rt.a.startNameOK(j, "") {
		t.Error("a worktree's workspace name")
	}
}

// A job put back to do with its agent still named waits for no approval.
func TestRunViewUsedNeedsNoAgent(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.edit(func(j *job) { j.Agent, j.Dispatch = &jobAgent{PaneID: "%1"}, &jobDispatch{Used: true} })
	if v := rt.a.runViewOf(rt.stored(rt.id)); v.Used || v.CLIStart != "" {
		t.Errorf("view %+v", v)
	}
}

// Only this machine's CLI asks for the start, and it still approves nothing.
func TestRunStartSocketOnly(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	for _, as := range []string{"full", "view", "bridge", "bridge-full:socket", "bridge-full:password"} {
		if code, _ := rt.start(as, nil); code != http.StatusForbidden {
			t.Errorf("%s = %d", as, code)
		}
	}
	for name, auth := range map[string]authInfo{"basic": {Kind: authBasic, Role: roleFull}, "none": {}} {
		req := httptest.NewRequest(http.MethodPost, "/api/mux/jobs/"+rt.id+"/run/start", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		rt.mux.ServeHTTP(rec, req.WithContext(withAuth(req.Context(), auth)))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body)
		}
	}
	rt.edit(func(j *job) { j.Run.Approval = nil })
	if code, _ := rt.runOp("socket", rt.id, "approve", map[string]any{"digest": runDigest(rt.stored(rt.id))}); code != http.StatusForbidden {
		t.Errorf("approve over the socket = %d", code)
	}
	if len(rt.f.newTabs) != 0 {
		t.Errorf("tabs %q", rt.f.newTabs)
	}
}

// Many starts at once, with Automation taking the job too: one agent.
func TestRunStartConcurrent(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.a.dispatch.cfg.cur.Enabled = true
	j := rt.stored(rt.id)
	digest := runDigest(j)
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := range 8 {
		wg.Go(func() {
			if i%4 == 3 {
				rt.a.dispatchJob(t.Context(), j)
				return
			}
			code, out := rt.do("socket", http.MethodPost, "/api/mux/jobs/"+rt.id+"/run/start", map[string]any{"digest": digest})
			mu.Lock()
			defer mu.Unlock()
			if code == http.StatusAccepted {
				accepted++
			} else if code != http.StatusConflict {
				t.Errorf("start = %d %v", code, out)
			}
		})
	}
	wg.Wait()
	got := rt.settled()
	if typed := rt.f.typedLines(); len(typed) != 1 || len(rt.f.newTabs) != 1 || accepted > 1 || got.Agent == nil || !got.Dispatch.Used {
		t.Fatalf("typed %q tabs %q accepted %d job %+v", typed, rt.f.newTabs, accepted, got.Dispatch)
	}
}

// Automation's start of a loosening mode uses the approval too.
func TestAutomationStartSpendsApproval(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.a.dispatch.cfg.cur.Enabled = true
	rt.a.dispatchJob(t.Context(), rt.stored(rt.id))
	j := rt.stored(rt.id)
	if j.Agent == nil || !j.Dispatch.Used || j.Dispatch.Manual || j.StartedBy != startedByDispatcher {
		t.Fatalf("job %+v dispatch %+v", j, j.Dispatch)
	}
}

// The approval that ends between the lease and the agent's line starts
// nothing, and what the start opened is closed.
func TestRunStartApprovalEndsMidStart(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.f.shellOnly = true
	rt.f.onNewTab = func() {
		rt.a.jobs.update(rt.id, "", func(j *job) error { j.Run.Approval = nil; return nil })
	}
	if code, out := rt.start("socket", nil); code != http.StatusAccepted {
		t.Fatalf("start = %d %v", code, out)
	}
	j := rt.settled()
	if j.Agent != nil || j.Dispatch.Error != unapprovedCode || j.Dispatch.Used || len(rt.f.typedLines()) != 0 || len(rt.f.closed) != 1 {
		t.Errorf("job %+v dispatch %+v typed %q closed %q", j, j.Dispatch, rt.f.typedLines(), rt.f.closed)
	}
}

// An agent that ran and left before anything saw it was a start all the same:
// once the line is typed the approval is used, whatever the pane shows after.
func TestRunStartTypedLineUsesApproval(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.f.shellOnly = true
	rt.f.setAgent(AgentSession{}, false)
	setShellStartProc(t, "")
	if code, out := rt.start("socket", nil); code != http.StatusAccepted {
		t.Fatalf("start = %d %v", code, out)
	}
	// Typed, then the shell is back with no agent seen.
	for left := false; !left; time.Sleep(time.Millisecond) {
		rt.a.starts.mu.Lock()
		if p := rt.a.starts.panes[shellStartPane]; p != nil && p.name != "" {
			p.started, left = time.Now().Add(-agentStartSettle), true
		}
		rt.a.starts.mu.Unlock()
	}
	rt.f.mu.Lock()
	rt.f.busy[shellStartPane] = false
	rt.f.mu.Unlock()
	j := rt.settled()
	if len(rt.f.typedLines()) != 1 || len(rt.f.closed) != 1 || j.Agent != nil {
		t.Fatalf("typed %q closed %q job %+v", rt.f.typedLines(), rt.f.closed, j)
	}
	if !j.Dispatch.Used || !j.Dispatch.Failed {
		t.Errorf("dispatch %+v", j.Dispatch)
	}
	if code, out := rt.start("socket", nil); code != http.StatusConflict || out["code"] != "run_used" {
		t.Errorf("again = %d %v", code, out)
	}
}

// A start refused before its line is typed leaves the approval as it was.
func TestRunStartNothingTypedKeepsApproval(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.f.shellOnly = true
	rt.f.onNewTab = func() { rt.f.mu.Lock(); rt.f.shell = "nu"; rt.f.mu.Unlock() }
	if code, out := rt.start("socket", nil); code != http.StatusAccepted {
		t.Fatalf("start = %d %v", code, out)
	}
	j := rt.settled()
	if len(rt.f.typedLines()) != 0 || j.Dispatch.Used || j.Dispatch.Failed || j.Dispatch.Fails != 1 {
		t.Errorf("typed %q dispatch %+v", rt.f.typedLines(), j.Dispatch)
	}
	if v := rt.a.runViewOf(j); !v.Approved || v.CLIStart != "run_approved" {
		t.Errorf("view %+v", v)
	}
}

// An approval that ends while the start still waits for the shell, past the
// first check, types nothing and uses nothing.
func TestRunStartApprovalEndsBeforeTyping(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	refuse := func() error { return errDispatchUnapproved }
	c := startCall{paneID: shellStartPane, kind: "claude", viaShell: true, newTab: true, typing: refuse}
	for _, system := range []string{"", "a note"} {
		c.system = system
		if _, err := rt.a.startAgentIn(t.Context(), c); !errors.Is(err, errDispatchUnapproved) {
			t.Errorf("system %q: %v", system, err)
		}
	}
	if typed := rt.f.typedLines(); len(typed) != 0 {
		t.Errorf("typed %q", typed)
	}
	if _, ok := rt.a.starts.get(shellStartPane, time.Now()); ok {
		t.Error("a start is still followed")
	}
}

// Herdr's own start is asked for only once typing agreed.
func TestHerdrStartAsksTyping(t *testing.T) {
	f := newFakeHerdr(t)
	_, a := startAPI(t, f)
	calls := 0
	c := startCall{paneID: startPane, kind: "opencode", typing: func() error { calls++; return errNoChange }}
	if _, err := a.startAgentIn(t.Context(), c); !errors.Is(err, errNoChange) || calls != 1 || f.count("agent.start") != 0 {
		t.Errorf("refused: %v, %d calls, %q", err, calls, f.callLog())
	}
	c.typing = func() error { calls++; return nil }
	if _, err := a.startAgentIn(t.Context(), c); err != nil || calls != 2 || f.count("agent.start") != 1 {
		t.Errorf("asked: %v, %d calls, %q", err, calls, f.callLog())
	}
}

// The job moved to another workspace, or the one asked for closed, once it was
// compared: nothing opens there, and the job stays ready.
func TestRunStartWorkspaceMovedMeanwhile(t *testing.T) {
	for _, given := range []map[string]any{{"workspace": "g"}, nil} {
		rt := newRunStartTest(t, "bypass")
		dir := rt.stored(rt.id).Repo
		rt.f.mu.Lock()
		rt.f.snap.Groups = append(rt.f.snap.Groups, Group{ID: "g2", Name: "other", Tabs: []Tab{{ID: "t9", Key: "g2:t9",
			Panes: []Pane{{ID: "%9", Process: &ProcessInfo{Name: "zsh", Cwd: dir}}}}}})
		rt.f.mu.Unlock()
		rt.f.onSnapshot = func() error {
			rt.f.onSnapshot = nil
			rt.edit(func(j *job) { j.Workspace = "g2" })
			return nil
		}
		if code, out := rt.start("socket", given); code != http.StatusAccepted {
			t.Fatalf("start = %d %v", code, out)
		}
		j := rt.settled()
		if given == nil {
			if len(rt.f.newTabs) != 1 || rt.f.newTabs[0] != "g2" {
				t.Errorf("no workspace named: tabs %q", rt.f.newTabs)
			}
			continue
		}
		if len(rt.f.newTabs) != 0 || len(rt.f.typedLines()) != 0 || j.Agent != nil {
			t.Errorf("tabs %q typed %q job %+v", rt.f.newTabs, rt.f.typedLines(), j)
		}
		if d := j.Dispatch; d.Error != "run_mismatch" || d.Used || d.Failed || d.Fails != 0 {
			t.Errorf("dispatch %+v", d)
		}
	}
}

// The workspace asked for closed meanwhile, with no other of the repository
// open: refused as moved, no failure counted. Without one named the job has
// no workspace to start in.
func TestRunStartWorkspaceClosedMeanwhile(t *testing.T) {
	for want, given := range map[string]map[string]any{"run_mismatch": {"workspace": "g"}, "no_workspace": nil} {
		rt := newRunStartTest(t, "bypass")
		// The request itself finds the workspace open.
		open := true
		rt.f.onSnapshot = func() error {
			if !open {
				rt.f.snap.Groups = nil
			}
			open = false
			return nil
		}
		if code, out := rt.start("socket", given); code != http.StatusAccepted {
			t.Fatalf("start = %d %v", code, out)
		}
		d := rt.settled().Dispatch
		fails := 0
		if given == nil {
			fails = 1
		}
		if d.Error != want || d.Used || d.Failed || d.Fails != fails || len(rt.f.newTabs) != 0 {
			t.Errorf("%s: dispatch %+v tabs %q", want, d, rt.f.newTabs)
		}
	}
}

// failLease never gives a used approval back, and the job stops.
func TestFailLeaseUsedApproval(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	self := askSelfClaim()
	rt.a.jobs.create(job{Title: "another", State: "todo"})
	if _, err := rt.a.jobs.takeLease(rt.id, runDigest(rt.stored(rt.id)), jobLease{PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken}); err != nil {
		t.Fatal(err)
	}
	if err := rt.a.jobs.spendRun(rt.id, self); err != nil {
		t.Fatal(err)
	}
	// Used already, or another process's lease: nothing starts.
	if err := rt.a.jobs.spendRun(rt.id, self); !errors.Is(err, errDispatchUnapproved) {
		t.Errorf("twice: %v", err)
	}
	if err := rt.a.jobs.spendRun(rt.id, askClaim{PID: -1}); !errors.Is(err, errNoChange) {
		t.Errorf("not its lease: %v", err)
	}
	// No approval while that start is under way.
	if code, out := rt.runOp("full", rt.id, "approve", map[string]any{"digest": runDigest(rt.stored(rt.id)),
		"shown": []string{"folder"}, "folder": rt.stored(rt.id).Run.Approval.Folder}); code != http.StatusConflict || out["code"] != "job_dispatching" {
		t.Errorf("approve = %d %v", code, out)
	}
	failed, err := rt.a.jobs.failLease(rt.id, "start")
	if d := rt.stored(rt.id).Dispatch; err != nil || !failed || !d.Used || !d.Failed {
		t.Errorf("failed %v %v dispatch %+v", failed, err, d)
	}
}

// An approval that no longer holds when the line is about to be typed starts
// nothing and is not used.
func TestRunStartReadyUnapproved(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	self := askSelfClaim()
	rt.edit(func(j *job) {
		j.Prompt += " and more"
		j.Dispatch = &jobDispatch{Lease: &jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseAgent}}
	})
	if err := rt.a.startReady(rt.id, self)(); !errors.Is(err, errDispatchUnapproved) {
		t.Errorf("err = %v", err)
	}
	if rt.stored(rt.id).Dispatch.Used {
		t.Error("the approval was used")
	}
}

// A start another process or a dialog ended keeps its approval used, at any
// step; one that typed nothing yet never used it.
func TestRunStartEndedKeepsUsed(t *testing.T) {
	self := askSelfClaim()
	for _, c := range []struct {
		pid          int
		step, code   string
		used, failed bool
	}{
		{self.PID, leaseDialog, dialogClosed, true, true},
		{self.PID, leaseSession, "bind", true, true},
		{self.PID, leaseTab, "start", true, true},
		{-1, leaseTab, "abandoned", true, true},
		{-1, leaseTab, "abandoned", false, false},
	} {
		rt := newRunStartTest(t, "bypass")
		rt.edit(func(j *job) {
			j.Dispatch = &jobDispatch{Used: c.used, Lease: &jobLease{At: time.Now(), PID: c.pid, ProcStart: self.ProcStart, Step: c.step}}
		})
		rt.a.failDispatch(t.Context(), rt.id, c.code)
		if d := rt.stored(rt.id).Dispatch; d.Lease != nil || d.Used != c.used || d.Failed != c.failed {
			t.Errorf("%+v: %+v", c, d)
		}
	}
}

// A template's job is approved once with its template: used, nothing but
// another run of the template starts again.
func TestRunViewDerivedUsed(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	src := &checkedRunSource{ok: true}
	src.t = runTemplate{Rule: scheduleRule, Title: "nightly", Prompt: "fix it", Workspace: "g", Repo: rt.stored(rt.id).Repo, Run: jobRun{Kind: "claude", Mode: "bypass", Setup: runSetupFull}}
	src.t.Run.Approval = &jobRunApproval{By: "password", Digest: templateDigest(src.t)}
	rt.a.runSources = map[string]runTemplateSource{"schedule": src}
	j, _, err := rt.a.jobs.createDerived(src.t, "schedule", "s1", runParams{At: time.Now().UTC()}, "")
	if err != nil {
		t.Fatal(err)
	}
	if v := rt.a.runViewOf(j); !v.Approved || v.CLIStart != "run_approved" {
		t.Fatalf("view %+v", v)
	}
	j.Dispatch = &jobDispatch{Used: true}
	if v := rt.a.runViewOf(j); v.Approved || !v.Used || v.Blocked != "run_used" {
		t.Errorf("used %+v", v)
	}
}

// A pull request trigger's job never starts in bypass, approved or not.
func TestRunStartTriggerNeverBypasses(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.edit(func(j *job) { j.CreatedBy = prTriggerSource + ":t1" })
	if !triggerJob(rt.stored(rt.id)) {
		t.Fatal("not a trigger's job")
	}
	rt.refused("trigger", nil, errPRTriggerBypass.status, errPRTriggerBypass.code)
}

// agent/start, the CLI's start in the mode of its setting, never takes a job
// that starts as approved or waits for its approval.
func TestCLIJobStartRefused(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	req := func(as authInfo, socket bool) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		if socket {
			return onLocalSocket(r)
		}
		return r.WithContext(withAuth(r.Context(), as))
	}
	check := func(what string, r *http.Request, want error) {
		t.Helper()
		if err := rt.a.checkCLIJobStart(r, rt.id); err != want && !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	basic := authInfo{Kind: authBasic, Role: roleFull}
	check("approved", req(authInfo{}, true), errRunApproved)
	check("approved, basic", req(basic, false), errRunApproved)
	check("a browser", req(authInfo{Kind: authSession, Role: roleFull}, false), nil)
	check("a machine's", onBridge(req(authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "socket"}, false)), nil)
	rt.edit(func(j *job) { j.Dispatch = &jobDispatch{Used: true} })
	check("used", req(authInfo{}, true), errRunUsed)
	rt.edit(func(j *job) { j.Dispatch = nil; j.Run.Approval = nil })
	check("bypass, never approved", req(authInfo{}, true), errRunUnapproved)
	rt.edit(func(j *job) { j.Run.Mode = "plan" })
	check("plan, never approved", req(authInfo{}, true), nil)
	rt.approve()
	check("plan, approved", req(authInfo{}, true), errRunApproved)
	rt.edit(func(j *job) { j.Prompt = "changed" })
	check("plan, changed since", req(authInfo{}, true), errRunUnapproved)
	rt.edit(func(j *job) { j.Run = nil })
	check("no run", req(authInfo{}, true), nil)
	if err := rt.a.checkCLIJobStart(req(authInfo{}, true), "nope"); err != nil {
		t.Errorf("no job: %v", err)
	}
	if err := rt.a.checkCLIJobStart(req(authInfo{}, true), ""); err != nil {
		t.Errorf("none named: %v", err)
	}
}

// The route itself refuses it before anything is typed.
func TestAgentStartRouteRefusesApprovedJob(t *testing.T) {
	jt, id := runTest(t)
	code, out := jt.do("socket", http.MethodPost, "/api/mux/panes/w1:pa/agent/start", map[string]any{"kind": "claude", "job": id})
	if code != http.StatusConflict || out["code"] != "run_unapproved" {
		t.Errorf("start = %d %v", code, out)
	}
}

// A renamed group renames the pane a start under way is for.
func TestRenameGroupRenamesLease(t *testing.T) {
	rt := newRunStartTest(t, "bypass")
	rt.edit(func(j *job) { j.Dispatch = &jobDispatch{Lease: &jobLease{Manual: true, By: "g:orch"}} })
	rt.a.jobs.renameGroup("g", "h")
	if by := rt.stored(rt.id).Dispatch.Lease.By; by != "h:orch" {
		t.Errorf("by %q", by)
	}
}

func TestRunStartUnavailable(t *testing.T) {
	a := &agentAPI{}
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	if _, err := a.startRun(r, runStartInput{}); !errors.Is(err, errJobsUnavailable) {
		t.Errorf("no jobs: %v", err)
	}
	d := newDispatcher("")
	if d.lifetime() != nil {
		t.Error("a lifetime before it runs")
	}
	ctx, cancel := context.WithCancel(t.Context())
	d.begin(ctx)
	cancel()
	if d.lifetime() != ctx {
		t.Error("another lifetime")
	}
	var v runView
	if b, _ := json.Marshal(v); strings.Contains(string(b), "cliStart") {
		t.Errorf("view %s", b)
	}
}
