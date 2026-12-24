package main

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

// checkedFinish is a finish test whose job is active, its check recorded and
// going on in the job's worktree: line, once it has one of h's slots.
func checkedFinish(t *testing.T, h *gateHome, worktree bool, line string) *finishTest {
	t.Helper()
	c, _, _ := h.cli()
	ft := newFinishTest(t, worktree)
	runs, err := newWorktreeSetupRuns(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runs.stopAll)
	store, err := newWorktreeSetupStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ft.agent.setup = &worktreeSetup{store: store, runs: runs}
	ft.agent.dispatch = newDispatcher(t.TempDir())
	dir := t.TempDir()
	if worktree {
		ft.push()
		dir = ft.repo.wt
	}
	m, err := runs.start(setupRunSpec{Kind: "check", Worktree: dir, Commands: []string{line}, Timeout: time.Minute,
		Wait: func(ctx context.Context, lg io.Writer, begin func() bool) setupSlot {
			s, err := (&checkGate{c}).wait(ctx, dir, nil, lg)
			if err != nil {
				return nil
			}
			if !begin() {
				s.close()
				return nil
			}
			return s
		}})
	if err != nil {
		t.Fatal(err)
	}
	ft.set(func(j *job) {
		at := time.Now()
		j.State, j.Run = "active", &jobRun{Kind: "claude", Check: true}
		j.Dispatch = &jobDispatch{AgentKey: j.Agent.Key, PromptAt: &at}
		j.Check = &jobCheck{State: checkRunning, RunID: m.RunID, Waiting: &at, TurnTS: "x"}
	})
	return ft
}

// state has the user move the job to state.
func (ft *finishTest) state(state string) {
	ft.t.Helper()
	body := map[string]any{"state": state, "updated": ft.job().Updated}
	if code, out := ft.do("full", http.MethodPatch, "/api/mux/jobs/"+ft.id, body); code != http.StatusOK {
		ft.t.Fatalf("%s = %d %v", state, code, out)
	}
}

// A job whose check waits is finished as every active one: moved to review
// first, which ends the wait. No command runs, and its place in the queue is
// free.
func TestJobFinishAfterAWait(t *testing.T) {
	for _, worktree := range []bool{false, true} {
		h := quickGate(t)
		ran := filepath.Join(t.TempDir(), "ran")
		free := h.holdSlots()
		ft := checkedFinish(t, h, worktree, shellLines("echo x > '"+ran+"'", "Set-Content '"+ran+"' x"))
		run := ft.job().Check.RunID
		ft.state("review")
		m := ft.agent.setup.runs.wait(t.Context(), run)
		if j := ft.job(); j.State != "review" || j.checking() || m.State != setupStopped {
			t.Errorf("job %s, check %+v, run %s", j.State, j.Check, m.State)
		}
		free()
		body := map[string]any{"close": true, "removeWorktree": worktree}
		if code, out := ft.finish(body); code != http.StatusOK || out["closed"] != true || out["worktreeRemoved"] != worktree {
			t.Errorf("finish = %d %v", code, out)
		}
		if !h.slotsFree() || fileExists(ran) || ft.job().State != "done" {
			t.Errorf("slots free %t, ran %t, job %s", h.slotsFree(), fileExists(ran), ft.job().State)
		}
	}
}

// A finish while the commands of the check, which the user's change just ended,
// have not ended yet: the worktree goes only after them.
func TestJobFinishBesideAnEndingCheck(t *testing.T) {
	h, work := quickGate(t), t.TempDir()
	stray := "'" + h.exe + "' do tree '" + work + "' 2"
	ft := checkedFinish(t, h, true, shellLines("trap '' TERM; "+stray, "& "+stray))
	gateUntil(t, "the commands", func() bool { return len(tickers(work)) == 2 })
	ft.set(func(j *job) { j.Check.Waiting = nil })
	ft.wm.onRemove = func() {
		if pids := tickers(work); anyAlive(pids) {
			t.Errorf("removed beside %v", pids)
		}
	}
	ft.state("done")
	if code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true}); code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Errorf("finish = %d %v", code, out)
	}
	if pids := tickers(work); anyAlive(pids) || !h.slotsFree() {
		t.Errorf("%v, slots free %t", pids, h.slotsFree())
	}
	gateGone(t, tickers(work))
}

// The job is changed while the finish reads its pull requests: no teardown runs.
func TestJobFinishChangedBeforeTheTeardown(t *testing.T) {
	was := jobFinishRefresh
	t.Cleanup(func() { jobFinishRefresh = was })
	for what, code := range map[string]int{"sent back": http.StatusConflict, "removed": http.StatusNotFound} {
		ran := filepath.Join(t.TempDir(), "ran")
		ft := newFinishTest(t, true)
		ft.push()
		setup := testSetup(t)
		key, err := worktreeSetupKey(ft.repo.main)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := setup.store.put(key, worktreeSetupConfig{Teardown: []string{shellLines("echo x > '"+ran+"'", "Set-Content '"+ran+"' x")}}, time.Time{}); err != nil {
			t.Fatal(err)
		}
		ft.agent.setup, ft.agent.ci = setup, &ciPoller{}
		jobFinishRefresh = func(*ciPoller, context.Context, string) (job, error) {
			j := ft.job()
			if what == "removed" {
				if _, err := ft.agent.jobs.remove(ft.id, "", false); err != nil {
					t.Error(err)
				}
			} else {
				ft.state("active")
			}
			return j, nil
		}
		if got, out := ft.finish(map[string]any{"close": true, "removeWorktree": true}); got != code || fileExists(ran) || len(ft.ff.closed)+len(ft.wm.removed) > 0 {
			t.Errorf("%s: finish = %d %v, teardown ran %t, closed %v, removed %v", what, got, out, fileExists(ran), ft.ff.closed, ft.wm.removed)
		}
	}
}

// The job is changed after the finish read it, as its teardown is about to
// start: none of the teardown commands runs.
func TestJobFinishChangedAsTheTeardownStarts(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	ft := newFinishTest(t, true)
	ft.push()
	setup := testSetup(t)
	key, err := worktreeSetupKey(ft.repo.main)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := setup.store.put(key, worktreeSetupConfig{Teardown: []string{shellLines("echo x > '"+ran+"'", "Set-Content '"+ran+"' x")}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	ft.agent.setup = setup
	atHeader(setup, func() { ft.state("active") })
	if got, out := ft.finish(map[string]any{"close": true, "removeWorktree": true}); got != http.StatusConflict || out["code"] != "job_conflict" || fileExists(ran) || len(ft.ff.closed)+len(ft.wm.removed) > 0 {
		t.Errorf("finish = %d %v, teardown ran %t, closed %v, removed %v", got, out, fileExists(ran), ft.ff.closed, ft.wm.removed)
	}
}

// The job is changed while its teardown runs: nothing is closed or removed.
func TestJobFinishChangedByTheTeardown(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	setup := testSetup(t)
	key, err := worktreeSetupKey(ft.repo.main)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := setup.store.put(key, worktreeSetupConfig{Teardown: []string{"exit 0"}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	ft.agent.setup = setup
	setup.runs.onChange = func(m setupRunMeta) {
		if m.Kind == "teardown" && m.State == setupRunning {
			ft.state("active")
		}
	}
	if got, out := ft.finish(map[string]any{"close": true, "removeWorktree": true}); got != http.StatusConflict || out["code"] != "job_conflict" || len(ft.ff.closed)+len(ft.wm.removed) > 0 {
		t.Errorf("finish = %d %v, closed %v, removed %v", got, out, ft.ff.closed, ft.wm.removed)
	}
}

// job finish refuses an active job, whatever its check does.
func TestJobFinishActiveWithItsCheck(t *testing.T) {
	h := quickGate(t)
	free := h.holdSlots()
	ft := checkedFinish(t, h, true, shellLines("sleep 60", "Start-Sleep 60"))
	all := map[string]any{"close": true, "removeWorktree": true}
	ft.refused("its check waits", all, http.StatusConflict, errFinishJobActive.code)
	if j := ft.job(); !j.checkWaits() {
		t.Errorf("%+v", j.Check)
	}
	free()
	ft.set(func(j *job) { j.Check.Waiting = nil })
	ft.refused("its check runs", all, http.StatusConflict, errFinishJobActive.code)
}

// A run is stopped under the lock its commands begin under: a check that waited
// cannot begin in between.
func TestStopKindUnderTheLock(t *testing.T) {
	setup, wt := testSetup(t), t.TempDir()
	m, err := setup.runs.start(setupRunSpec{Kind: "check", Worktree: wt, Commands: []string{"exit 0"}, Timeout: time.Minute,
		Wait: func(ctx context.Context, _ io.Writer, _ func() bool) setupSlot { <-ctx.Done(); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	s, free := setup.runs, false
	s.mu.Lock()
	r := s.activeLocked(setupRunKey(wt))
	cancel := r.cancel
	r.cancel = func() {
		if s.mu.TryLock() {
			free = true
			s.mu.Unlock()
		}
		r.cancel = cancel
		cancel()
	}
	s.mu.Unlock()
	setup.stopSetup(wt)
	if got, _ := s.get(m.RunID); got.State != setupStopped || free {
		t.Errorf("run %s, the lock free %t", got.State, free)
	}
}
