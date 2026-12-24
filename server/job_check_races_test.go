package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// atHeader has f run once, while a setup or a teardown is about to be started:
// after what ran in the worktree was stopped, before the run is recorded.
func atHeader(s *worktreeSetup, f func()) {
	at := time.Now()
	s.herdr = &herdrPluginProbe{at: at, now: func() time.Time {
		if g := f; g != nil {
			f = nil
			g()
		}
		return at
	}}
}

// Every read of a transcript is held up as the slot comes: the last look ends
// with its time, or with the check, and Automation can be turned off.
func TestJobCheckTranscriptsHeldUpAsItBegins(t *testing.T) {
	for _, ends := range []string{"in time", "stopped"} {
		t.Run(ends, func(t *testing.T) {
			ct := doneCheckTest(t, nil)
			was := checkBeginMost
			t.Cleanup(func() { checkBeginMost = was })
			checkBeginMost = time.Minute
			if ends == "in time" {
				checkBeginMost = 50 * time.Millisecond
			}
			looked := afterLook(t)
			free := gated(t, ct).holdSlots()
			run := ct.waits()
			for range cap(transcriptReads) {
				transcriptReads <- struct{}{}
			}
			held := true
			release := func() {
				for range cap(transcriptReads) {
					if held {
						<-transcriptReads
					}
				}
				held = false
			}
			defer release()
			free()
			<-looked
			if ends == "stopped" {
				ct.agent.setup.runs.stopRun(run)
			}
			ct.settle()
			if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
				t.Errorf("%+v, %d runs", j.Check, ct.ran())
			}
			if _, changed, err := ct.agent.dispatch.turnOff(); !changed || err != nil {
				t.Errorf("turned off %t, %v", changed, err)
			}
			release()
		})
	}
}

// The ledger is busy as the commands are about to begin, and the check is stopped
// meanwhile: the write comes late, and nothing runs on it.
func TestJobCheckStoppedBeforeALateWrite(t *testing.T) {
	ct := doneCheckTest(t, nil)
	was := checkLooked
	t.Cleanup(func() { checkLooked = was })
	looked := make(chan struct{})
	checkLooked = func() {
		ct.agent.jobs.writeMu.Lock()
		close(looked)
	}
	free := gated(t, ct).holdSlots()
	run := ct.waits()
	free()
	<-looked
	ct.agent.setup.runs.stopRun(run)
	ct.agent.jobs.writeMu.Unlock()
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
}

// deadDisk has every look at a folder under dir wait, once it is set to, until
// the test is over, as on a disk whose server is gone.
func deadDisk(t *testing.T, dir string) (dead *atomic.Bool, asked <-chan struct{}) {
	t.Helper()
	dead = new(atomic.Bool)
	ask, over := make(chan struct{}, 100), make(chan struct{})
	was := setupRealPath
	setupRealPath = func(p string) (string, error) {
		if dead.Load() && strings.HasPrefix(p, dir) {
			ask <- struct{}{}
			<-over
		}
		return was(p)
	}
	t.Cleanup(func() { dead.Store(false); close(over) })
	return dead, ask
}

// The disk of one worktree does not answer: the runs of the others go on, and so
// does the ledger, which the start of a check holds.
func TestSetupRunsBesideADeadDisk(t *testing.T) {
	runs, err := newWorktreeSetupRuns(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runs.stopAll)
	dir := t.TempDir()
	dead, asked := deadDisk(t, dir)
	dead.Store(true)
	go runs.latestRun(dir, "check")
	<-asked
	done := make(chan struct{})
	go func() { runs.isActive("x"); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Error("the runs of every worktree wait for one disk")
	}
}

// The approval taken back, or the agent another one, between the round and the
// start of its check: nothing waits for a slot, and nothing runs.
func TestJobCheckUnapprovedAsItStarts(t *testing.T) {
	ct := doneCheckTest(t, nil)
	unapproved, other := ct.job(), ct.job()
	unapproved.Run.Approval = nil
	other.Agent.Session = "another"
	for _, j := range []job{unapproved, other} {
		ct.agent.runCheck(t.Context(), j, newSetupRunID(), "x")
	}
	if j := ct.want("active", "", ""); j.checking() || ct.ran() != 0 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
}

// The disk goes as the slot comes: the check can still be stopped, and gives
// its slot back.
func TestJobCheckDiskGoneAsItBegins(t *testing.T) {
	ct := doneCheckTest(t, nil)
	h := gated(t, ct)
	dead, asked := deadDisk(t, ct.repo)
	free := h.holdSlots()
	run := ct.waits()
	dead.Store(true)
	free()
	<-asked
	ct.agent.setup.runs.stopRun(run)
	gateUntil(t, "the slot is free", h.slotsFree)
	dead.Store(false)
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
}

// Automation turned off, and on again, while the worktree is read.
func TestJobCheckOffAndOnAsItBegins(t *testing.T) {
	ct := doneCheckTest(t, nil)
	h := gated(t, ct)
	d := ct.agent.dispatch
	was := checkLooked
	t.Cleanup(func() { checkLooked = was })
	checkLooked = func() {
		off, _, err := d.turnOff()
		if err != nil {
			t.Error(err)
		}
		on := off
		on.Enabled = true
		if err := d.setSettings(on, &off); err != nil {
			t.Error(err)
		}
	}
	free := h.holdSlots()
	ct.waits()
	free()
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 || !h.slotsFree() {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
	checkLooked = was
	ct.round()
	ct.want("review", checkPassed, "")
}

// A question asked during the last look, after the questions were read.
func TestJobCheckAskedAsItBegins(t *testing.T) {
	ct := doneCheckTest(t, nil)
	ask := func() { // straight into the ledger: the route looks the session up too
		if err := ct.agent.jobs.changeFile(func(f *jobFile) error {
			f.Asks = append(f.Asks, ask{ID: "Q1", Text: "Which?", Job: ct.id, State: askOpen, Created: ct.at, Updated: ct.at})
			return nil
		}); err != nil {
			t.Error(err)
		}
	}
	m := &askingMux{fakeWriter: ct.f, ask: ask}
	ct.agent.m = m
	was := checkLooked
	t.Cleanup(func() { checkLooked = was })
	checkLooked = func() { m.now.Store(true) }
	free := gated(t, ct).holdSlots()
	ct.waits()
	free()
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
	// The same without slots: asked since the round read the questions.
	ct = doneCheckTest(t, nil)
	ct.addAsk(map[string]any{"text": "Which?", "job": ct.id})
	ct.agent.runCheck(t.Context(), ct.job(), newSetupRunID(), ct.at.Format("2006-01-02T15:04:05.000Z"))
	if j := ct.job(); j.State != "active" || j.checking() || ct.ran() != 0 {
		t.Errorf("%s %+v, %d runs", j.State, j.Check, ct.ran())
	}
}

// askingMux asks a question at the first look at the panes once now is set.
type askingMux struct {
	*fakeWriter
	now atomic.Bool
	ask func()
}

func (m *askingMux) Snapshot(ctx context.Context) (Snapshot, error) {
	if m.now.CompareAndSwap(true, false) {
		m.ask()
	}
	return m.fakeWriter.Snapshot(ctx)
}

// A round starts a check between the end of the one that waited and the
// setup, or the teardown, that took its place: these go first.
func TestSetupKeepsChecksOut(t *testing.T) {
	h := newSetupHarness(t)
	h.put(worktreeSetupConfig{Setup: []string{"echo x"}, Teardown: []string{"echo down"}, Check: []string{"echo y"}}, "")
	waits := func(ctx context.Context, _ io.Writer, _ func() bool) setupSlot { <-ctx.Done(); return nil }
	check := func() (setupRunMeta, error) {
		return h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", h.setup.checkSum(h.repo), waits)
	}
	begin := func() {
		t.Helper()
		if _, err := check(); err != nil {
			t.Fatal(err)
		}
	}
	var beside error
	slip := func() { _, beside = check() }
	rerun := func() (int, map[string]any) {
		code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": h.wt, "branch": "feat/x"})
		return code, out
	}
	ended := func() {
		t.Helper()
		gateUntil(t, "the run's end", func() bool { _, on := h.setup.runs.running(h.wt); return !on })
	}
	begin()
	atHeader(h.setup, slip)
	if code, out := rerun(); code != http.StatusOK || beside != errSetupRunning {
		t.Fatalf("rerun = %d %v, the check beside it %v", code, out, beside)
	}
	ended()
	begin() // nothing is kept once it is over
	atHeader(h.setup, slip)
	repo, _, _ := h.setup.checkSetup(h.repo)
	if m, _ := h.setup.teardown(t.Context(), repo, h.wt, "feat/x", nil); m == nil || m.State != setupOK || beside != errSetupRunning {
		t.Fatalf("teardown %+v, the check beside it %v", m, beside)
	}
	// A rerun that fails half way keeps nothing either.
	begin()
	logs := filepath.Join(h.setup.runs.dir)
	atHeader(h.setup, func() {
		if err := os.RemoveAll(logs); err != nil {
			t.Error(err)
		}
	})
	if code, out := rerun(); code == http.StatusOK {
		t.Fatalf("a rerun without a log = %v", out)
	}
	if err := os.MkdirAll(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	begin()
	h.setup.stopSetup(h.wt)
}

// tornDown is a finish test whose waiting check a finish takes the place of,
// with a teardown that leaves the file it returns.
func tornDown(t *testing.T) (*finishTest, string) {
	t.Helper()
	ft := waitingFinish(t, true)
	ft.push()
	key, err := worktreeSetupKey(ft.repo.main)
	if err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(t.TempDir(), "ran")
	if _, err := ft.agent.setup.store.put(key, worktreeSetupConfig{Teardown: []string{shellLines("echo x > '"+ran+"'", "Set-Content '"+ran+"' x")}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	return ft, ran
}

// The job is changed between the end of its waiting check and the teardown.
func TestJobFinishChangedBeforeTheTeardown(t *testing.T) {
	all := map[string]any{"close": true, "removeWorktree": true}
	for what, change := range map[string]map[string]any{
		"state": {"state": "todo"},
		"agent": {"pane": "w1:self"},
	} {
		t.Run(what, func(t *testing.T) {
			ft, ran := tornDown(t)
			atHeader(ft.agent.setup, func() {
				body := map[string]any{"updated": ft.job().Updated}
				for k, v := range change {
					body[k] = v
				}
				if code, out := ft.do("full", http.MethodPatch, "/api/mux/jobs/"+ft.id, body); code != http.StatusOK {
					t.Errorf("change = %d %v", code, out)
				}
			})
			code, out := ft.finish(all)
			if code != http.StatusConflict || out["code"] != "job_conflict" {
				t.Errorf("finish = %d %v", code, out)
			}
			if fileExists(ran) || len(ft.ff.closed)+len(ft.wm.removed) > 0 {
				t.Errorf("teardown ran %t, closed %v, removed %v", fileExists(ran), ft.ff.closed, ft.wm.removed)
			}
			if j := ft.job(); j.checking() || what == "state" && j.State != "todo" || what == "agent" && j.State != "active" {
				t.Errorf("job %s, check %+v", j.State, j.Check)
			}
		})
	}
	// Gone altogether.
	ft, ran := tornDown(t)
	atHeader(ft.agent.setup, func() {
		if _, err := ft.agent.jobs.remove(ft.id, "", false); err != nil {
			t.Error(err)
		}
	})
	if code, _ := ft.finish(all); code != http.StatusNotFound || fileExists(ran) {
		t.Errorf("finish of a job removed meanwhile = %d, teardown ran %t", code, fileExists(ran))
	}
	// Another prompt for the same agent: still that finish's, and nothing
	// judges the job until it is over.
	ft, ran = tornDown(t)
	atHeader(ft.agent.setup, func() {
		body := map[string]any{"prompt": "other", "updated": ft.job().Updated}
		if code, out := ft.do("full", http.MethodPatch, "/api/mux/jobs/"+ft.id, body); code != http.StatusOK {
			t.Errorf("change = %d %v", code, out)
		}
		if j := ft.job(); !j.finishing() || !j.checking() {
			t.Errorf("no finish holds it: %+v", j.Check)
		}
	})
	if code, out := ft.finish(all); code != http.StatusOK || !fileExists(ran) {
		t.Errorf("finish = %d %v", code, out)
	}
	if j := ft.job(); j.State != "done" || j.checking() {
		t.Errorf("job %s, check %+v", j.State, j.Check)
	}
}

// A finish that fails before anything was taken apart has the turn judged again,
// also when it had the worktree's removal ahead: the job is the user's only
// once a teardown began, or a setup was stopped half way.
func TestJobFinishFailsBeforeTheTeardown(t *testing.T) {
	was, held := jobFinishLockWait, finishHeld
	jobFinishLockWait = 10 * time.Millisecond
	t.Cleanup(func() { jobFinishLockWait, finishHeld = was, held })
	for _, c := range []struct {
		name            string
		teardown, setup bool
		fail            error // of the remove, instead of the input being busy
		want            string
	}{
		{"nothing to run", false, false, nil, "active"},
		{"a teardown", true, false, nil, "review"},
		{"a setup stopped", false, true, nil, "review"},
		{"the remove", false, false, errUnsupported, "review"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var ft *finishTest
			if c.teardown {
				ft, _ = tornDown(t)
			} else {
				ft = waitingFinish(t, true)
				ft.push()
			}
			finishHeld = func() {}
			if c.setup {
				finishHeld = func() {
					waitUntil(t, "the check that waited ended", func() bool { _, ok := ft.agent.setup.runs.running(ft.repo.wt); return !ok })
					if _, err := ft.agent.setup.runs.start(setupRunSpec{Kind: "setup", Worktree: ft.repo.wt, Commands: []string{shellLines("sleep 60", "Start-Sleep 60")}, Timeout: time.Minute}); err != nil {
						t.Error(err)
					}
				}
			}
			if ft.wm.removeErr = c.fail; c.fail != nil {
				// Its workspace, and so its tab, stays open.
				groups := slices.Clone(ft.f.snap.Groups)
				ft.wm.onRemove = func() { ft.f.mu.Lock(); defer ft.f.mu.Unlock(); ft.f.snap.Groups = groups }
			} else {
				unlock, err := ft.agent.input.lockWithin(t.Context(), labSession.Target, time.Second)
				if err != nil {
					t.Fatal(err)
				}
				defer unlock()
			}
			code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true})
			if code == http.StatusOK || out["closed"] == true || len(ft.ff.closed) > 0 || len(ft.wm.removed) > 0 != (c.fail != nil) {
				t.Errorf("finish = %d %v, closed %v, removed %v", code, out, ft.ff.closed, ft.wm.removed)
			}
			if j := ft.job(); j.State != c.want || j.checking() || c.want == "active" && j.Check.TurnTS != "" {
				t.Errorf("job %s, check %+v", j.State, j.Check)
			}
		})
	}
}

// The job was taken from a finish, and has a check that waits again, whose place
// a second finish took: the first neither goes on on that one's hold nor ends it.
func TestJobFinishHoldOfAnother(t *testing.T) {
	ft := waitingFinish(t, false)
	first := ft.job()
	if _, err := ft.agent.finishUnchecked(first); err != nil {
		t.Fatal(err)
	}
	if _, err := ft.agent.finishStill(first, true); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"todo", "active"} {
		if code, out := ft.do("full", http.MethodPatch, "/api/mux/jobs/"+ft.id, map[string]any{"state": state, "updated": ft.job().Updated}); code != http.StatusOK {
			t.Fatalf("%s = %d %v", state, code, out)
		}
	}
	if j := ft.job(); j.finishing() || j.State != "active" {
		t.Fatalf("job %s, check %+v", j.State, j.Check)
	}
	ft.set(func(j *job) {
		at := first.Check.Waiting.Add(time.Second)
		j.Check = &jobCheck{State: checkRunning, RunID: "second", Waiting: &at, TurnTS: "y"}
	})
	second := ft.job()
	if _, err := ft.agent.finishUnchecked(second); err != nil {
		t.Fatal(err)
	}
	if _, err := ft.agent.finishStill(first, true); err == nil {
		t.Error("the first finish goes on")
	}
	ft.agent.finishLeft(first, true)
	if j := ft.job(); !j.finishing() || j.State != "active" {
		t.Errorf("the second lost its hold: job %s, check %+v", j.State, j.Check)
	}
	if _, err := ft.agent.finishStill(second, true); err != nil {
		t.Errorf("the second finish = %v", err)
	}
}

// Whether the agent of a job may be resumed is, after a finish that failed,
// what it was before it, or what the user made it meanwhile.
func TestJobFinishKeepsNoResume(t *testing.T) {
	held := func(t *testing.T) (*finishTest, job) {
		ft := waitingFinish(t, false)
		j := ft.job()
		if _, err := ft.agent.finishUnchecked(j); err != nil {
			t.Fatal(err)
		}
		return ft, j
	}
	want := func(ft *finishTest, what string, noResume bool) {
		t.Helper()
		if j := ft.job(); j.finishing() || j.Check == nil || j.Check.NoResume != noResume {
			t.Errorf("%s: %+v", what, j.Check)
		}
	}
	ft, before := held(t)
	ft.agent.finishLeft(before, false)
	want(ft, "failed", false)

	ft, before = held(t)
	ft.agent.checkedPanesClosed([]string{before.Agent.Key})
	ft.agent.finishLeft(before, false)
	want(ft, "its pane closed meanwhile", true)

	ft, before = held(t)
	ft.set(func(j *job) { was := j.clone(); j.State = "review"; j.dropCheck(was, true) })
	ft.agent.finishLeft(before, false)
	want(ft, "set to review by a command", false)

	ft, before = held(t)
	ft.set(func(j *job) { was := j.clone(); j.Prompt = "other"; j.dropCheck(was, true) })
	ft.agent.finishLeft(before, false)
	want(ft, "another prompt", false)

	ft, _ = held(t)
	ft.set(func(j *job) { j.Check.PID, j.Check.ProcStart = 1<<30, "gone" })
	ft.agent.settleLostChecks(t.Context())
	want(ft, "the server gone", false)
	if j := ft.job(); j.State != "review" {
		t.Errorf("job %s", j.State)
	}
}

// An answer for the agent that is gone waits while a finish holds the job: the
// agent is not resumed in the worktree it takes apart, nor the job held while
// its agent is being resumed.
func TestJobFinishKeepsItsAgentGone(t *testing.T) {
	ft := waitingFinish(t, false)
	ft.set(func(j *job) {
		j.Agent.Session, j.Worktree = "11111111-1111-4111-8111-111111111111", &jobTree{Branch: "b", Dir: "/src/app-wt"}
	})
	before := ft.job()
	asks := []ask{{ID: "Q1", Job: ft.id, State: askAnswered, AnsweredBy: "pwa", Delivery: deliveryPending}}
	lease := jobLease{Resume: true, Step: leaseTaken}
	if !ft.agent.needsResume(jobFile{Asks: asks}, Snapshot{}, before) {
		t.Fatal("not resumed without a finish")
	}
	if _, err := ft.agent.finishUnchecked(before); err != nil {
		t.Fatal(err)
	}
	if ft.agent.needsResume(jobFile{Asks: asks}, Snapshot{}, ft.job()) {
		t.Error("resumed during the finish")
	}
	ft.set(func(j *job) { j.Run.ApprovedFrom = &jobRunSource{} })
	if _, err := ft.agent.jobs.takeLease(ft.id, runDigest(ft.job()), lease); err != errJobNotTodo {
		t.Errorf("a lease during the finish = %v", err)
	}
	// The other way round.
	ft = waitingFinish(t, false)
	before = ft.job()
	ft.set(func(j *job) { j.Dispatch.Lease = &lease })
	if _, err := ft.agent.finishUnchecked(before); err != errJobDispatching {
		t.Errorf("a finish during the resume = %v", err)
	}
}

// The reads of transcripts are held up: a finish waits for one only so long.
func TestJobFinishTranscriptsHeldUp(t *testing.T) {
	ft := waitingFinish(t, false)
	plan, err := ft.agent.finishCheck(t.Context(), ft.job(), jobFinishInput{Close: true})
	if err != nil {
		t.Fatal(err)
	}
	for range cap(transcriptReads) {
		transcriptReads <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- ft.agent.finishAgentAtRest(ctx, ft.job(), plan) }()
	select {
	case err = <-done:
	case <-time.After(20 * time.Second):
		err = nil
	}
	for range cap(transcriptReads) {
		<-transcriptReads
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("at rest = %v", err)
	}
}

// An older Termote does not know that a finish takes a check's place: what it
// reads is a turn judged already and an agent nobody resumes, so it leaves the
// job to the user.
func TestJobFinishReadByAnOlderVersion(t *testing.T) {
	ct := doneCheckTest(t, nil)
	gated(t, ct).holdSlots()
	ct.waits()
	if _, err := ct.agent.finishUnchecked(ct.job()); err != nil {
		t.Fatal(err)
	}
	ct.settle()
	if c, _ := ct.view("full")["check"].(map[string]any); c["state"] != checkRunning || c["waiting"] == nil || c["noResume"] != nil {
		t.Errorf("a client gets %v", c)
	}
	// Its server is gone, and so is the field the older one does not know.
	ct.edit(func(j *job) { j.Check.Waiting, j.Check.PID, j.Check.ProcStart = nil, 1<<30, "gone" })
	ct.serve(t)
	ct.at = ct.at.Add(2 * time.Hour)
	ct.rounds(4)
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 || len(ct.sentTexts()) != 0 {
		t.Errorf("%+v, %d runs, sent %q", j.Check, ct.ran(), ct.sentTexts())
	}
	ct.f.mu.Lock()
	ct.f.snap.Groups = nil
	ct.f.mu.Unlock()
	ct.rounds(checkGoneRounds)
	ct.want("review", checkStopped, checkAgentGone)
	if !slices.Equal(ct.reviews, []string{ct.id}) {
		t.Errorf("reviews %v", ct.reviews)
	}
}
