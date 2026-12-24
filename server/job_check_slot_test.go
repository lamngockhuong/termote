package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// gated has the checks of ct take slots in a home of the test's own.
func gated(t *testing.T, ct *checkTest) *gateHome {
	t.Helper()
	h := quickGate(t)
	c, _, _ := h.cli()
	ct.agent.checkGate = &checkGate{c}
	return h
}

// quickGate is a gate home for checks run in this process, whose guards are
// this test binary.
func quickGate(t *testing.T) *gateHome {
	t.Helper()
	t.Setenv(helperEnv, "gate")
	was := gateSlotPoll
	gateSlotPoll = 5 * time.Millisecond
	t.Cleanup(func() { gateSlotPoll = was })
	return newGateHome(t)
}

// holdSlots takes both slots; free gives them back.
func (h *gateHome) holdSlots() (free func()) {
	h.t.Helper()
	c, _, _ := h.cli()
	d, err := c.makeGateDir()
	if err != nil {
		h.t.Fatal(err)
	}
	var held []*gateTicket
	for range 2 {
		k, err := d.newTicket(gateEntry{Version: gateEntryVersion, ID: newGateID(), Name: "make", State: gateWaitLoad}, new(sync.Mutex))
		if err != nil {
			h.t.Fatal(err)
		}
		if ok, err := k.take(2); !ok || err != nil {
			h.t.Fatalf("no slot: %v", err)
		}
		k.update(func(e *gateEntry) { e.State = gateRunning })
		held = append(held, k)
	}
	free = sync.OnceFunc(func() {
		for _, k := range held {
			k.close()
		}
	})
	h.t.Cleanup(free)
	return free
}

// waits runs rounds until the job's check waits for a slot, and names its run.
func (ct *checkTest) waits() string {
	ct.t.Helper()
	ct.round()
	return ct.waitsNow()
}

func (ct *checkTest) waitsNow() string {
	ct.t.Helper()
	ct.startRound()
	id := ""
	gateUntil(ct.t, "the wait for a slot", func() bool {
		j := ct.job()
		if !j.checkWaits() {
			return false
		}
		id = j.Check.RunID
		log, _ := os.ReadFile(filepath.Join(ct.dir, "setup", "logs", id+".log"))
		return strings.Contains(string(log), "waiting for a free slot")
	})
	return id
}

func doneCheckTest(t *testing.T, cfg func(*checkTest) worktreeSetupConfig) *checkTest {
	t.Helper()
	ct := newCheckTest(t, cfg)
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	return ct
}

// Two commands run by hand hold both slots, on a machine too busy for a
// third: the check waits, says so, and runs once one ends, whatever the load.
func TestJobCheckWaitsForASlot(t *testing.T) {
	ct := doneCheckTest(t, func(ct *checkTest) worktreeSetupConfig {
		return worktreeSetupConfig{Check: []string{shellLines("echo $TERMOTE_GATE_ENTRY > '"+ct.runs+"-entry'",
			"Set-Content '"+ct.runs+"-entry' $env:TERMOTE_GATE_ENTRY"), ct.passes()}}
	})
	h := gated(t, ct)
	work := t.TempDir()
	t.Cleanup(func() { gateGone(t, tickers(work)) }) // once both gates are killed
	for range 2 {
		cmd := h.gate(nil, "tree", work, "1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	}
	gateUntil(t, "both run", func() bool { return len(tickers(work)) == 2 })
	h.reading(gateReading{Memory: ptr(99.0)})
	ct.waits()
	j := ct.want("active", checkRunning, "")
	if j.Check.At != nil || ct.ran() != 0 {
		t.Errorf("it began: %+v", j.Check)
	}
	if got := checkLine(*j.Check); !strings.Contains(got, "waits for a free slot") {
		t.Errorf("the command line says %q", got)
	}
	if c, _ := ct.view("full")["check"].(map[string]any); c["state"] != "running" || c["waiting"] == nil {
		t.Errorf("a full client gets %v", c)
	}
	if ct.view("view")["check"] != nil {
		t.Error("a view-only client gets the check")
	}
	names := []string{}
	for _, e := range h.gates().entries(time.Now()) {
		names = append(names, e.State+" "+e.Name)
	}
	if !slices.Contains(names, gateWaitSlot+" "+checkSlotLabel) {
		t.Errorf("queue %q", names)
	}
	for _, pid := range tickers(work)[:1] {
		p, _ := os.FindProcess(pid)
		p.Kill()
	}
	ct.settle()
	j = ct.want("review", checkPassed, "")
	if j.Check.Waiting != nil || j.Check.At == nil || ct.ran() != 1 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
	b, _ := os.ReadFile(ct.runs + "-entry")
	if !regexp.MustCompile(`[0-9a-f]{16}`).Match(b) {
		t.Errorf("the commands run under %q", b)
	}
	if e := h.gates().entries(time.Now()); len(e) != 1 {
		t.Errorf("records left: %+v", e)
	}
}

type fakeSlot struct{ closed *bool }

func (fakeSlot) environ(env []string) []string { return env }
func (fakeSlot) run(ctx context.Context, dir string, env []string, line string, lg io.Writer) (int, error) {
	time.Sleep(10 * time.Second)
	return 0, ctx.Err()
}
func (s fakeSlot) close() { *s.closed = true }

// The time a check waits is not the commands': two minutes of it end no check
// that may run for one.
func TestSetupRunWaitIsNotItsTimeout(t *testing.T) {
	dir, wt := t.TempDir(), t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		runs, err := newWorktreeSetupRuns(filepath.Join(dir, "logs"))
		if err != nil {
			t.Fatal(err)
		}
		closed := false
		start := time.Now()
		m, err := runs.start(setupRunSpec{Kind: "check", Worktree: wt, Commands: []string{"x"}, Timeout: time.Minute,
			Wait: func(_ context.Context, _ io.Writer, begin func() bool) setupSlot {
				time.Sleep(2 * time.Minute)
				if !begin() {
					return nil
				}
				return fakeSlot{&closed}
			}})
		if err != nil {
			t.Fatal(err)
		}
		if got := runs.wait(t.Context(), m.RunID); got.State != setupOK || !closed || time.Since(start) != 130*time.Second {
			t.Errorf("%+v after %s, slot closed %t", got, time.Since(start), closed)
		}
	})
}

// Automation turned off ends the wait, ten times over, and costs nothing.
func TestJobCheckWaitEndsWithAutomation(t *testing.T) {
	ct := doneCheckTest(t, nil)
	h := gated(t, ct)
	free := h.holdSlots()
	d := ct.agent.dispatch
	on := d.cfg.get()
	off := on
	off.Enabled = false
	ct.round()
	for n := range 10 {
		ct.waitsNow()
		if n%2 == 0 {
			if _, changed, err := d.turnOff(); !changed || err != nil {
				t.Fatal(changed, err)
			}
		} else if err := d.setSettings(off, &on); err != nil {
			t.Fatal(err)
		}
		ct.settle()
		if j := ct.want("active", "", ""); j.Check.Lost != 0 || j.Check.Waiting != nil || j.Check.PID != 0 {
			t.Fatalf("%+v", j.Check)
		}
		if err := d.setSettings(on, &off); err != nil {
			t.Fatal(err)
		}
	}
	// Off just as the check got its slot: it has one and may not begin.
	ct.waitsNow()
	d.acquire.Lock()
	free()
	gateUntil(t, "the check's slot", func() bool { return !h.slotsFree() })
	d.save(off)
	d.acquire.Unlock()
	ct.settle()
	ct.want("active", "", "")
	if ct.ran() != 0 || !h.slotsFree() {
		t.Errorf("%d runs, slots free %t", ct.ran(), h.slotsFree())
	}
	d.setSettings(on, &off)
	ct.round()
	if j := ct.want("review", checkPassed, ""); j.Check.Lost != 0 || ct.ran() != 1 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
}

// What changed while the check waited is judged again: the commands never run
// on the work the wait began with.
func TestJobCheckWorkChangesWhileItWaits(t *testing.T) {
	for name, c := range map[string]struct {
		change      func(*checkTest)
		state, code string // after the next round
		check       string
		ran         int
	}{
		"a commit":               {func(ct *checkTest) { ct.commit("b.txt") }, "review", "", checkPassed, 1},
		"a file not committed":   {func(ct *checkTest) { os.WriteFile(filepath.Join(ct.wt, "x"), nil, 0o600) }, "active", checkErrCommit, "", 0},
		"a message to the agent": {func(ct *checkTest) { ct.say("user", "also b") }, "active", "", "", 0},
		"other check commands":   {func(ct *checkTest) { ct.setCheck(worktreeSetupConfig{Check: []string{"echo other"}}) }, "review", checkUnapproved, checkStopped, 0},
		"the approval ended":     {func(ct *checkTest) { ct.edit(func(j *job) { j.Run.Approval = nil }) }, "review", checkUnapproved, checkStopped, 0},
		"a worktree git cannot read": {func(ct *checkTest) {
			index := strings.TrimSpace(gitOut(ct.t, ct.wt, "rev-parse", "--git-path", "index"))
			os.WriteFile(index, []byte("damaged"), 0o600)
		}, "active", "", "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			ct := doneCheckTest(t, nil)
			free := gated(t, ct).holdSlots()
			ct.waits()
			c.change(ct)
			free()
			ct.settle()
			if j := ct.want("active", "", ""); j.Check.Lost != 0 || j.Check.TurnTS != "" || j.Check.Waiting != nil || ct.ran() != 0 {
				t.Fatalf("%+v, %d runs", j.Check, ct.ran())
			}
			ct.round()
			j := ct.want(c.state, c.check, c.code)
			if head, _ := ct.agent.treeHead(t.Context(), ct.wt); ct.ran() != c.ran || c.ran > 0 && j.Check.Head != head {
				t.Errorf("%d runs at %s, HEAD %s", ct.ran(), j.Check.Head, head)
			}
		})
	}
}

// afterLook closes once a check that has its slot has read all of the worktree.
func afterLook(t *testing.T) <-chan struct{} {
	t.Helper()
	looked := make(chan struct{})
	was, once := checkLooked, sync.OnceFunc(func() { close(looked) })
	checkLooked = once
	t.Cleanup(func() { checkLooked = was })
	return looked
}

// A commit made after the worktree was read, before the commands begin.
func TestJobCheckCommitAsItBegins(t *testing.T) {
	ct := doneCheckTest(t, nil)
	h := gated(t, ct)
	free := h.holdSlots()
	looked := afterLook(t)
	ct.waits()
	d := ct.agent.dispatch
	d.acquire.Lock()
	free()
	<-looked
	if h.slotsFree() {
		t.Error("it looks at the work without a slot")
	}
	ct.commit("late.txt")
	d.acquire.Unlock()
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
}

// A check stopped in the last moment, its slot taken, runs nothing.
func TestJobCheckStoppedAsItBegins(t *testing.T) {
	ct := doneCheckTest(t, nil)
	h := gated(t, ct)
	free := h.holdSlots()
	looked := afterLook(t)
	ct.waits()
	d := ct.agent.dispatch
	d.acquire.Lock()
	free()
	<-looked
	if h.slotsFree() {
		t.Error("it looks at the work without a slot")
	}
	runs := ct.agent.setup.runs
	runs.mu.Lock()
	runs.activeLocked(setupRunKey(ct.wt)).cancel()
	runs.mu.Unlock()
	d.acquire.Unlock()
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
	// The step itself: the job is another's by then, or the wait was ended.
	ct.edit(func(j *job) { j.Check.State, j.Check.RunID = checkRunning, "other" })
	j := ct.job()
	at := ct.at
	j.Check.Waiting = &at
	j.Check.TurnTS = ct.at.Format("2006-01-02T15:04:05.000Z")
	if err := ct.agent.beginCheck(t.Context(), j, nil, func() bool { return true }); err != errCheckUnwaited {
		t.Errorf("a check that does not wait begins: %v", err)
	}
	s := &worktreeSetupRuns{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if s.begin(ctx, &setupRun{waiting: true}) {
		t.Error("a stopped run began")
	}
}

// A pane that cannot be read as the slot comes: judged again, and the history
// names no change of the work.
func TestJobCheckPaneUnreadableAsItBegins(t *testing.T) {
	for name, set := range map[string]func(*checkTest) (undo func()){
		"snapshot": func(ct *checkTest) func() {
			set := func(err error) { ct.f.mu.Lock(); ct.f.err = err; ct.f.mu.Unlock() }
			set(errors.New("no answer"))
			return func() { set(nil) }
		},
		"session": func(ct *checkTest) func() {
			fails := &ct.agent.loc.(*failingLocator).fails
			fails.Store(true)
			return func() { fails.Store(false) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			ct := doneCheckTest(t, nil)
			ct.agent.loc = &failingLocator{agentSessionLocator: ct.agent.loc}
			free := gated(t, ct).holdSlots()
			ct.waits()
			undo := set(ct)
			free()
			ct.settle()
			undo()
			j := ct.want("active", "", "")
			if ct.ran() != 0 || j.Check.Lost != 0 || slices.ContainsFunc(j.Events, func(e jobEvent) bool { return strings.Contains(e.Text, "changed while") }) {
				t.Errorf("%d runs, %+v, %+v", ct.ran(), j.Check, j.Events)
			}
		})
	}
}

// failingLocator knows no session while fails is set.
type failingLocator struct {
	agentSessionLocator
	fails atomic.Bool
}

func (l *failingLocator) AgentSession(ctx context.Context, pane string) (AgentSession, bool, error) {
	if l.fails.Load() {
		return AgentSession{}, false, errors.New("no answer")
	}
	return l.agentSessionLocator.AgentSession(ctx, pane)
}

// Every way the agent's turn cannot be read is told from one that moved.
func TestTurnUnreadable(t *testing.T) {
	ct := doneCheckTest(t, nil)
	mark := ct.at.Format("2006-01-02T15:04:05.000Z")
	read := func(what string, moved, fails bool) {
		t.Helper()
		if got, err := ct.agent.turnRead(t.Context(), ct.job(), mark); got != moved || (err != nil) != fails {
			t.Errorf("%s: moved %v, %v", what, got, err)
		}
	}
	read("at rest", false, false)
	ct.f.mu.Lock()
	ct.f.err = errors.New("no answer")
	ct.f.mu.Unlock()
	read("no snapshot", false, true)
	ct.f.mu.Lock()
	ct.f.err = nil
	ct.f.mu.Unlock()
	ct.f.mu.Lock()
	panes := ct.f.snap.Groups
	ct.f.snap.Groups = nil
	ct.f.mu.Unlock()
	read("gone", false, false)
	ct.f.mu.Lock()
	ct.f.snap.Groups = panes
	ct.f.mu.Unlock()
	setStatus := func(s string) {
		ct.f.mu.Lock()
		defer ct.f.mu.Unlock()
		for _, g := range ct.f.snap.Groups {
			for _, tab := range g.Tabs {
				for _, p := range tab.Panes {
					if p.Agent != nil {
						p.Agent.Status = s
					}
				}
			}
		}
	}
	setStatus("working")
	read("at work", true, false)
	setStatus("idle")
	if err := os.Remove(ct.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(ct.path, 0o700); err != nil {
		t.Fatal(err)
	}
	read("no transcript", false, true)
}

func TestJobCheckNoRoom(t *testing.T) {
	ct := doneCheckTest(t, nil)
	gated(t, ct).holdSlots()
	was := checkSlotWait
	checkSlotWait = 0
	t.Cleanup(func() { checkSlotWait = was })
	ct.rounds(2)
	if j := ct.want("review", checkStopped, checkNoRoom); j.Check.Lost != 0 || j.Check.Rounds != 0 || j.Check.Waiting != nil {
		t.Errorf("%+v", j.Check)
	}
	if ct.ran() != 0 || len(ct.sentTexts()) != 0 || !slices.Equal(ct.reviews, []string{ct.id}) {
		t.Errorf("%d runs, sent %q, reviews %v", ct.ran(), ct.sentTexts(), ct.reviews)
	}
}

// The server stopped while a check waited: the next one judges the turn again.
func TestJobCheckWaitAcrossARestart(t *testing.T) {
	ct := doneCheckTest(t, nil)
	gated(t, ct)
	ct.edit(func(j *job) {
		c, at := j.check(), ct.at
		c.State, c.RunID, c.PID, c.ProcStart, c.Waiting = checkRunning, newSetupRunID(), 1<<30, "gone", &at
		c.TurnTS = ct.at.Format("2006-01-02T15:04:05.000Z")
	})
	ct.serve(t)
	ct.round()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || j.Check.Waiting != nil {
		t.Fatalf("%+v", j.Check)
	}
	ct.round()
	ct.want("review", checkPassed, "")
}

// A setup the user runs again in the worktree goes first, then the check.
func TestJobCheckBesideASetup(t *testing.T) {
	ct := doneCheckTest(t, nil)
	gated(t, ct)
	_, err := ct.agent.setup.runs.start(setupRunSpec{Kind: "setup", Worktree: ct.wt,
		Commands: []string{shellLines("sleep 30", "Start-Sleep 30")}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	ct.agent.runCheck(t.Context(), ct.job(), newSetupRunID(), "x")
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || j.Check.Waiting != nil {
		t.Errorf("%+v", j.Check)
	}
	ct.agent.setup.stopSetup(ct.wt)
	ct.rounds(2)
	ct.want("review", checkPassed, "")
}

// Where slots cannot be used the check runs all the same.
func TestJobCheckWithoutSlots(t *testing.T) {
	ct := doneCheckTest(t, nil)
	h := gated(t, ct)
	os.MkdirAll(filepath.Dir(string(h.gates())), 0o700)
	if err := os.WriteFile(string(h.gates()), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	logs := captureLogs(t)
	ct.rounds(2)
	ct.want("review", checkPassed, "")
	if !strings.Contains(logs.String(), "is not limited") {
		t.Errorf("logs %q", logs)
	}
}

func TestCheckSlot(t *testing.T) {
	h := quickGate(t)
	c, _, _ := h.cli()
	g, wt := &checkGate{c}, t.TempDir()
	// The check of a killed server still ends in this worktree.
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	old, err := d.newTicket(gateEntry{Version: gateEntryVersion, ID: newGateID(), Name: checkSlotLabel, Worktree: setupRunKey(wt), State: gateRunning}, new(sync.Mutex))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := g.wait(ctx, wt, nil, io.Discard); err != errCheckUnwaited {
		t.Fatalf("beside the check before it: %v", err)
	}
	other, err := g.wait(t.Context(), t.TempDir(), nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	old.close()
	s, err := g.wait(t.Context(), wt, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s.begun()
	// Its record is kept alive.
	past := time.Now().Add(-time.Hour)
	os.Chtimes(d.entryJSON(s.marker), past, past)
	gateUntil(t, "a beat", func() bool {
		e, ok := d.readEntry(s.marker, time.Now())
		return ok && !e.Stopped && e.State == gateRunning
	})
	// A damaged settings file keeps the number of slots there was.
	h.config("{")
	ctx, cancel = context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := g.wait(ctx, t.TempDir(), nil, io.Discard); err != errCheckUnwaited {
		t.Errorf("a third = %v", err)
	}
	other.close()
	s.close()
	s.close()
	if !h.slotsFree() || len(d.entries(time.Now())) != 0 {
		t.Error("something is left")
	}
}

// A server killed outright: the commands of its check end, then the slot is
// free, and the next check in the worktree starts only then.
func TestCheckSlotServerKilled(t *testing.T) {
	h := quickGate(t)
	wt := t.TempDir()
	server := h.command("do", "check", wt)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the commands run", func() bool { return len(tickers(wt)) == 3 })
	pids := tickers(wt)
	if h.slotsFree() {
		t.Error("the check holds no slot")
	}
	server.Process.Kill()
	server.Wait()
	c, _, _ := h.cli()
	s, err := (&checkGate{c}).wait(t.Context(), wt, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if gateGuardHoldsSlot && anyAlive(pids) {
		t.Error("the next check began beside the commands of the last")
	}
	s.close()
	gateGone(t, pids)
	if !h.slotsFree() {
		t.Error("a slot is still taken")
	}
}

func TestCheckSlotCommands(t *testing.T) {
	h := quickGate(t)
	c, _, _ := h.cli()
	s, err := (&checkGate{c}).wait(t.Context(), t.TempDir(), nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	dir := t.TempDir()
	run := func(ctx context.Context, line string) (int, string) {
		t.Helper()
		var out bytes.Buffer
		code, err := s.run(ctx, dir, s.environ(terminalEnv()), line, &out)
		if err != nil {
			t.Fatal(err)
		}
		return code, out.String()
	}
	if code, out := run(t.Context(), shellLines("echo here > made; echo said; echo wrong >&2; exit 3", "Set-Content made here; echo said; [Console]::Error.WriteLine('wrong'); exit 3")); code != 3 || !strings.Contains(out, "said") || !strings.Contains(out, "wrong") {
		t.Errorf("%d %q", code, out)
	}
	if !fileExists(filepath.Join(dir, "made")) {
		t.Error("not run in the worktree")
	}
	// What it leaves in the background ends with it.
	work := t.TempDir()
	tree := "'" + h.exe + "' do daemon '" + work + "'"
	if code, out := run(t.Context(), shellLines(tree, "& "+tree+"; Start-Sleep 1")); code != 0 {
		t.Errorf("%d %q", code, out)
	}
	pids := tickers(work)
	if len(pids) != 1 {
		t.Fatalf("left in the background: %v", pids)
	}
	gateGone(t, pids)
	// Stopped with everything it started.
	work = t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		for len(tickers(work)) < 2 {
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
	}()
	tree = "'" + h.exe + "' do tree '" + work + "' 2"
	run(ctx, shellLines(tree, "& "+tree))
	if pids := tickers(work); len(pids) != 2 || anyAlive(pids) {
		t.Errorf("the stop left one of %v", pids)
	}
}

// A setup run again takes the place of a check that waits, never of one whose
// commands run.
func TestSetupRerunEndsAWait(t *testing.T) {
	h := newSetupHarness(t)
	h.put(worktreeSetupConfig{Setup: []string{"echo x"}, Check: []string{shellLines("sleep 60", "Start-Sleep 60")}}, "")
	begins := make(chan struct{})
	closed := false
	wait := func(ctx context.Context, _ io.Writer, begin func() bool) setupSlot {
		select {
		case <-begins:
		case <-ctx.Done():
		}
		if !begin() {
			return nil
		}
		return realSlot{fakeSlot{&closed}}
	}
	check := func() setupRunMeta {
		t.Helper()
		m, err := h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", h.setup.checkSum(h.repo), wait)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	rerun := func() (int, map[string]any) {
		code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": h.wt, "branch": "feat/x"})
		return code, out
	}
	m := check()
	code, out := rerun()
	if got, _ := h.setup.runs.get(m.RunID); code != http.StatusOK || got.State != setupStopped {
		t.Fatalf("rerun = %d %v, check %+v", code, out, got)
	}
	h.setup.runs.stopWaiting(h.wt) // a setup is none that waits
	gateUntil(t, "the setup's end", func() bool { _, on := h.setup.runs.running(h.wt); return !on })
	m = check()
	close(begins)
	gateUntil(t, "the commands", func() bool {
		b, _ := os.ReadFile(filepath.Join(h.setup.runs.dir, m.RunID+".log"))
		return strings.Contains(string(b), "$ ")
	})
	if code, out := rerun(); code != http.StatusConflict || out["code"] != "setup_running" {
		t.Errorf("rerun beside the commands = %d %v", code, out)
	}
	h.setup.stopSetup(h.wt)
	if !closed {
		t.Error("the slot was kept")
	}
}

type realSlot struct{ fakeSlot }

func (realSlot) run(ctx context.Context, dir string, env []string, line string, lg io.Writer) (int, error) {
	return runSetupCommand(ctx, dir, env, line, lg)
}

// waitingFinish is a finish test whose job is active, its check waiting for a
// slot.
func waitingFinish(t *testing.T, worktree bool) *finishTest {
	t.Helper()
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
		dir = ft.repo.wt
	}
	m, err := runs.start(setupRunSpec{Kind: "check", Worktree: dir, Commands: []string{"exit 0"}, Timeout: time.Minute,
		Wait: func(ctx context.Context, _ io.Writer, _ func() bool) setupSlot { <-ctx.Done(); return nil }})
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

// job finish takes the place of a check that waits.
func TestJobFinishWhileTheCheckWaits(t *testing.T) {
	for _, worktree := range []bool{false, true} {
		ft := waitingFinish(t, worktree)
		body := map[string]any{"close": true}
		if worktree {
			ft.push()
			body["removeWorktree"] = true
		}
		run := ft.job().Check.RunID
		var reviews []string
		ft.agent.jobs.setOnReview(func(id string) { reviews = append(reviews, id) })
		code, out := ft.finish(body)
		if code != http.StatusOK || out["closed"] != true || out["worktreeRemoved"] != worktree {
			t.Fatalf("finish = %d %v", code, out)
		}
		m := ft.agent.setup.runs.wait(t.Context(), run)
		if j := ft.job(); j.State != "done" || j.checking() || j.Check.Waiting != nil || m.State != setupStopped || len(reviews) != 0 {
			t.Errorf("job %s, check %+v, run %s, told of a review %v", j.State, j.Check, m.State, reviews)
		}
	}
}

func TestJobFinishWaitingRefused(t *testing.T) {
	again := func(ft *finishTest, what string) {
		t.Helper()
		if j := ft.job(); j.State != "active" || j.checking() || j.Check.TurnTS != "" {
			t.Errorf("%s: job %s, check %+v", what, j.State, j.Check)
		}
	}
	// Refused before it does anything: the check waits on.
	ft := waitingFinish(t, false)
	ft.f.mu.Lock()
	ft.f.snap.Groups[0].Tabs[1].Panes[0].Agent.Status = "working"
	ft.f.mu.Unlock()
	ft.refused("a working agent", map[string]any{"close": true}, http.StatusConflict, errFinishAgentWorking.code)
	ft.f.mu.Lock()
	ft.f.snap.Groups[0].Tabs[1].Panes[0].Agent.Status = "idle"
	ft.f.mu.Unlock()
	readTS := ft.job().ReadTS
	ft.set(func(j *job) { j.ReadTS = "2026-01-01T00:00:00.000Z" })
	ft.refused("a turn not read", map[string]any{"close": true}, http.StatusConflict, errFinishUnread.code)
	if !ft.job().checkWaits() {
		t.Fatalf("%+v", ft.job().Check)
	}
	// Failed once the wait was ended, nothing closed: judged again.
	ft.set(func(j *job) { j.ReadTS = readTS })
	was := jobFinishLockWait
	jobFinishLockWait = 10 * time.Millisecond
	t.Cleanup(func() { jobFinishLockWait = was })
	unlock, err := ft.agent.input.lockWithin(t.Context(), labSession.Target, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	code, out := ft.finish(map[string]any{"close": true})
	unlock()
	if code != http.StatusConflict {
		t.Errorf("finish = %d %v", code, out)
	}
	again(ft, "the input busy")
	ft = waitingFinish(t, false)
	ft.ff.closeErr = errTabChanged
	if code, out := ft.finish(map[string]any{"close": true}); code != http.StatusConflict {
		t.Fatalf("finish = %d %v", code, out)
	}
	again(ft, "the close failed")
	// Its worktree was being taken apart: the user's.
	ft = waitingFinish(t, true)
	ft.push()
	ft.wm.removeErr = errUnsupported
	if code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true}); code == http.StatusOK {
		t.Fatalf("finish = %d %v", code, out)
	}
	if j := ft.job(); j.State != "review" || j.checking() {
		t.Errorf("job %s, check %+v", j.State, j.Check)
	}
	// No finish holds it any more: left alone.
	ft = waitingFinish(t, false)
	j := ft.job()
	if _, err := ft.agent.finishUnchecked(j); err != nil {
		t.Fatal(err)
	}
	ft.set(func(j *job) { j.Check = &jobCheck{TurnTS: "x"} })
	ft.agent.finishLeft(j, true)
	if j := ft.job(); j.State != "active" || j.Check.TurnTS != "x" {
		t.Errorf("job %s, check %+v", j.State, j.Check)
	}
	ft.refused("an active job", map[string]any{"close": true}, http.StatusConflict, errFinishJobActive.code)
	ft = waitingFinish(t, false)
	before := ft.job()
	if _, err := ft.agent.finishUnchecked(before); err != nil {
		t.Fatal(err)
	}
	if _, err := ft.agent.finishUnchecked(before); err != errJobChecking {
		t.Errorf("a second finish = %v", err)
	}
	ft.refused("a finish going on", map[string]any{"close": true}, http.StatusConflict, errJobChecking.code)
	// The commands began since the job was read.
	ft = waitingFinish(t, false)
	before = ft.job()
	ft.set(func(j *job) { j.Check.Waiting = nil })
	if _, err := ft.agent.finishUnchecked(before); err != errJobChecking {
		t.Errorf("finish of a check that began = %v", err)
	}
	ft.refused("a running check", map[string]any{"close": true}, http.StatusConflict, errFinishJobActive.code)
}

// The commands of the check begin while the finish reads the pull requests.
func TestJobFinishAsTheCheckBegins(t *testing.T) {
	ft := waitingFinish(t, true)
	ft.push()
	was := jobFinishRefresh
	t.Cleanup(func() { jobFinishRefresh = was })
	jobFinishRefresh = func(*ciPoller, context.Context, string) (job, error) {
		ft.set(func(j *job) { j.Check.Waiting = nil })
		return ft.job(), nil
	}
	ft.agent.ci = &ciPoller{}
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true})
	if j := ft.job(); code != http.StatusConflict || out["code"] != errJobChecking.code || j.State != "active" || !j.checking() {
		t.Errorf("finish = %d %v, job %s", code, out, j.State)
	}
	if len(ft.ff.closed)+len(ft.wm.removed) > 0 {
		t.Error("something was closed")
	}
}

// The ledger cannot be written: said in the log, the job left as it is.
func TestJobFinishLeftUnsaved(t *testing.T) {
	ft := waitingFinish(t, false)
	ft.set(func(j *job) { j.Check.RunID = "" })
	logs := captureLogs(t)
	jobsFile := filepath.Join(ft.dir, "jobs.json")
	if err := os.Remove(jobsFile); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(jobsFile, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	ft.agent.finishLeft(ft.job(), true)
	if !strings.Contains(logs.String(), "job finish: "+ft.id) {
		t.Errorf("logs %q", logs)
	}
}

// No record can be written: the check runs without a slot.
func TestCheckSlotUnwritable(t *testing.T) {
	h := quickGate(t)
	c, _, _ := h.cli()
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	// A directory in the place of the lock every record is made under.
	if err := os.MkdirAll(filepath.Join(string(d), "admit.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	logs := captureLogs(t)
	var lg bytes.Buffer
	s, err := (&checkGate{c}).wait(t.Context(), t.TempDir(), nil, &lg)
	if err != nil || s.ticket != nil || !strings.Contains(logs.String(), "is not limited") {
		t.Fatalf("%v, logs %q", err, logs)
	}
	if !strings.Contains(lg.String(), "without a slot") || strings.Contains(lg.String(), string(d)) {
		t.Errorf("the check's log %q", lg.String())
	}
	s.begun()
	if env := s.environ(nil); !slices.Equal(env, []string{gateEnvEntry + "=" + gateDirectMark + strconv.Itoa(os.Getpid())}) {
		t.Errorf("environment %q", env)
	}
}

// The running server gives its checks slots.
func TestServeChecksTakeSlots(t *testing.T) {
	c, _, _ := newGateHome(t).cli()
	g := &checkGate{c}
	_, _, _, agent, err := buildServerWith(serveConfig{PWADir: t.TempDir(), NoAuth: true, JobsDir: t.TempDir(), CheckGate: g}, &fakeMux{})
	if err != nil {
		t.Fatal(err)
	}
	if agent.dispatch != nil && agent.checkGate != g {
		t.Error("the checks take no slot")
	}
}

// The check of a killed server is found however its worktree is spelled, and
// when its record could not be saved as running; one that cannot be read may be
// it for a while.
func TestCheckSlotBesideTheLast(t *testing.T) {
	was := checkUnsureMost
	t.Cleanup(func() { checkUnsureMost = was })
	h := quickGate(t)
	c, _, _ := h.cli()
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	g, wt, now := &checkGate{c}, t.TempDir(), time.Now()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(wt, link); err != nil {
		t.Logf("no link here: %v", err)
		link = wt
	}
	kept := func(dir string) bool {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		s, err := g.wait(ctx, dir, nil, io.Discard)
		if err == nil {
			s.close()
			return false
		}
		if err != errCheckUnwaited {
			t.Fatal(err)
		}
		return true
	}
	for name, c := range map[string]struct {
		change func(*gateEntry)
		kept   bool
	}{
		"running":              {func(e *gateEntry) { e.State = gateRunning }, true},
		"with a slot, unsaved": {func(e *gateEntry) { e.State, e.Queued = gateWaitLoad, now }, true},
		"without a slot":       {func(e *gateEntry) { e.State, e.Queued = gateWaitSlot, now.Add(time.Hour) }, false},
		"another worktree":     {func(e *gateEntry) { e.State, e.Worktree = gateRunning, wt+"-b" }, false},
		"another command":      {func(e *gateEntry) { e.State, e.Name = gateRunning, "make" }, false},
	} {
		e := gateEntry{Version: gateEntryVersion, ID: newGateID(), Name: checkSlotLabel, Worktree: setupRunKey(wt)}
		c.change(&e)
		k, err := d.newTicket(e, new(sync.Mutex))
		if err != nil {
			t.Fatal(err)
		}
		if got := kept(link); got != c.kept {
			t.Errorf("%s: kept waiting %t", name, got)
		}
		k.close()
	}
	k, err := d.newTicket(gateEntry{Version: gateEntryVersion + 1, ID: newGateID()}, new(sync.Mutex))
	if err != nil {
		t.Fatal(err)
	}
	defer k.close()
	if !kept(wt) {
		t.Error("a record that cannot be read is taken for nobody's")
	}
	checkUnsureMost = 50 * time.Millisecond
	s, err := g.wait(t.Context(), wt, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s.close()
}

// The disk of the worktree does not answer: the check waits as asked, no longer.
func TestCheckSlotSlowDisk(t *testing.T) {
	h := quickGate(t)
	h.holdSlots()
	c, _, _ := h.cli()
	wt := t.TempDir()
	was := machineLooks
	t.Cleanup(func() { machineLooks = was })
	machineLooks = newGateLooks(time.Minute)
	machineLooks.stuck["worktree "+wt] = 1
	off := make(chan struct{})
	close(off)
	if _, err := (&checkGate{c}).wait(t.Context(), wt, off, io.Discard); err != errCheckUnwaited {
		t.Errorf("wait = %v", err)
	}
}

// The record of a check that runs cannot be saved: a gate inside its commands
// still finds the check, and does not wait for a slot.
func TestCheckSlotNestedUnsaved(t *testing.T) {
	t.Cleanup(func() { gateRename = renameEntry })
	h := quickGate(t)
	h.config(`{"slots": 1}`)
	c, _, _ := h.cli()
	for _, saved := range []bool{true, false} {
		if !saved {
			gateRename = failSaving(gateRunning)
		}
		s, err := (&checkGate{c}).wait(t.Context(), t.TempDir(), nil, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		s.begun()
		if direct := strings.HasPrefix(s.marker, gateDirectMark); direct == saved {
			t.Errorf("saved %t: marker %q", saved, s.marker)
		}
		inner := "'" + h.exe + "' gate --max-wait 0 -- '" + h.exe + "' do exit 7"
		var out bytes.Buffer
		code, err := s.run(t.Context(), t.TempDir(), s.environ(h.vars), shellLines(inner, "& "+inner+"; exit $LASTEXITCODE"), &out)
		if code != 7 || err != nil {
			t.Errorf("saved %t: %d, %v, %q", saved, code, err, out.String())
		}
		s.close()
	}
}

// While a finish takes the place of a waiting check, nothing judges the job or
// resumes its agent, gone by then; a server that stops meanwhile leaves the job
// to the user.
func TestJobFinishKeepsTheRoundsOff(t *testing.T) {
	for _, ends := range []string{"stops", "changed"} {
		ct := doneCheckTest(t, nil)
		gated(t, ct).holdSlots()
		ct.waits()
		ck := &ct.agent.dispatch.checks
		over, other := ck.finishes(ct.id), ck.finishes(ct.id)
		if _, err := ct.agent.finishUnchecked(ct.job()); err != nil {
			t.Fatal(err)
		}
		other() // refused, the first goes on
		ct.settle()
		ct.f.mu.Lock()
		ct.f.snap.Groups = nil
		ct.f.mu.Unlock()
		ct.rounds(checkGoneRounds + 2)
		if j := ct.want("active", "", ""); !j.finishing() || ck.isLost(ct.id) || ct.agent.checkResumes(j) {
			t.Fatalf("%+v, lost %t", j.Check, ck.isLost(ct.id))
		}
		if ends == "changed" {
			done := ct.job()
			before := done.clone()
			done.State = "done"
			if run := done.dropCheck(before, true); run != "" || done.Check.State != "" {
				t.Errorf("set done meanwhile: %+v", done.Check)
			}
			continue
		}
		over()
		ct.round()
		if j := ct.want("review", "", ""); j.Check.PID != 0 || j.Check.Waiting != nil || ct.ran() != 0 || !slices.Equal(ct.reviews, []string{ct.id}) {
			t.Errorf("%+v, %d runs, reviews %v", j.Check, ct.ran(), ct.reviews)
		}
	}
}

// A question asked while the check waited is the user's turn: nothing runs
// before its answer.
func TestJobCheckAskedWhileItWaits(t *testing.T) {
	ct := doneCheckTest(t, nil)
	free := gated(t, ct).holdSlots()
	ct.waits()
	ct.addAsk(map[string]any{"text": "Which?", "job": ct.id})
	free()
	ct.settle()
	ct.round()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
}
