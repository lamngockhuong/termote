package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func boolp(v bool) *bool { return &v }

func TestAwakeSettingsDefaults(t *testing.T) {
	var s AwakeSettings
	if !s.Enabled() || s.Battery() {
		t.Fatalf("defaults: on while working, off on battery: %v %v", s.Enabled(), s.Battery())
	}
	s = AwakeSettings{WhileWorking: boolp(false), OnBattery: boolp(true)}
	if s.Enabled() || !s.Battery() {
		t.Fatal("chosen values not read")
	}
}

// Every combination of the four conditions: a hold only when all allow it,
// and the first condition that refuses names the reason.
func TestHoldAwakeTable(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, battery := range []bool{false, true} {
			for _, onBattery := range []bool{false, true} {
				for _, eligible := range []bool{false, true} {
					for _, read := range []bool{false, true} {
						for _, working := range []int{-1, 0, 1, 3} {
							in := awakeInput{
								settings:  AwakeSettings{WhileWorking: boolp(enabled), OnBattery: boolp(battery)},
								onBattery: onBattery, eligible: eligible, read: read, working: max(working, 0), pending: working < 0,
							}
							want := AwakeHolding
							switch {
							case !enabled:
								want = AwakeOff
							case onBattery && !battery:
								want = AwakeBattery
							case !eligible:
								want = AwakeUnsupported
							case !read:
								want = AwakeUnreachable
							case working < 0:
								want = AwakeHoldingPending
							case working == 0:
								want = AwakeNoAgents
							}
							hold, reason := holdAwake(in)
							name := fmt.Sprintf("%+v", in)
							if reason != want || hold != (want == AwakeHolding || want == AwakeHoldingPending) {
								t.Errorf("%s: %v %q, want %q", name, hold, reason, want)
							}
							if in.mayRead() != (enabled && (!onBattery || battery) && eligible) {
								t.Errorf("%s: mayRead %v", name, in.mayRead())
							}
						}
					}
				}
			}
		}
	}
}

// The two kinds of target today run their agents on this computer; a
// target on another computer must answer false.
func TestAwakeEligible(t *testing.T) {
	for _, tc := range []struct {
		t    Target
		want bool
	}{
		{NativeTarget(""), true},
		{WSLTarget("Ubuntu"), true},
		{Target{ID: "ssh:box", Label: "box"}, false},
		{Target{ID: "remote", Distro: "Ubuntu"}, false},
	} {
		if got := awakeEligible(tc.t); got != tc.want {
			t.Errorf("%+v: %v", tc.t, got)
		}
	}
}

func TestWorkingAgents(t *testing.T) {
	var snap snapshot
	if workingAgents(snap) != 0 {
		t.Fatal("empty")
	}
	if err := json.Unmarshal([]byte(`{"groups":[
 {"id":"$1","tabs":[{"id":"@1","panes":[{"id":"%1","agent":{"status":"working"}},{"id":"%2"},{"id":"%3","agent":{"status":"blocked"}}]},
  {"id":"@2","panes":[{"id":"%4","agent":{"status":"working"}},{"id":"%5","agent":{"status":"done"}},{"id":"%6","agent":{"status":"idle"}}]}]},
 {"id":"$2","tabs":[]},
 {"id":"$3","tabs":[{"id":"@3","panes":[{"id":"%7","agent":{"status":"working"}},{"id":"%8","agent":{}}]}]}
]}`), &snap); err != nil {
		t.Fatal(err)
	}
	if n := workingAgents(snap); n != 3 {
		t.Fatalf("%d working", n)
	}
}

// Go reads the target's own snapshot: every working agent, a hidden
// workspace's too.
func TestReadWorking(t *testing.T) {
	b := newFakeBackend(t, "serve")
	n, ok := readWorking(context.Background(), b, time.Time{})
	if !ok || n != 2 {
		t.Fatalf("%d %v", n, ok)
	}
	if n, ok := readWorking(context.Background(), newFakeBackend(t, "fail"), time.Time{}); ok || n != 0 {
		t.Fatalf("unreachable: %d %v", n, ok)
	}
}

type fakeBlocker struct {
	mu              sync.Mutex
	holds, releases int
	held            bool
	reason          string
	holdErr, relErr error
}

func (f *fakeBlocker) Hold(reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.holdErr != nil {
		return f.holdErr
	}
	f.holds++
	f.held, f.reason = true, reason
	return nil
}

func (f *fakeBlocker) Release() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.releases++
	f.held = false
	return f.relErr
}

func (f *fakeBlocker) counts() (int, int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.holds, f.releases, f.held
}

type fakePower struct{ on, known atomic.Bool }

func (p *fakePower) OnBattery() (bool, bool) { return p.on.Load(), p.known.Load() }

type awakeRig struct {
	w        *AwakeWatcher
	blocker  *fakeBlocker
	power    *fakePower
	settings AwakeSettings
	backend  *Backend
	working  int
	readOK   bool
	reads    int
	changes  []AwakeState
	pending  pendingWork
	asked    int
	silent   bool   // the server gives no answer
	onAsk    func() // runs while it is asked
	now      time.Time
}

func newAwakeRig(t *testing.T) *awakeRig {
	t.Helper()
	r := &awakeRig{blocker: &fakeBlocker{}, power: &fakePower{}, readOK: true,
		backend: &Backend{Target: NativeTarget("")}, now: time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC)}
	r.w = newAwakeWatcher(r.blocker, r.power, func() AwakeSettings { return r.settings }, func() *Backend { return r.backend })
	r.w.count = func(ctx context.Context, b *Backend, _ time.Time) (int, bool) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("a read without a deadline")
		}
		r.reads++
		return r.working, r.readOK
	}
	r.w.pending = func(context.Context, *Backend) (pendingWork, bool) {
		r.asked++
		if r.onAsk != nil {
			r.onAsk()
		}
		return r.pending, !r.silent
	}
	r.w.now = func() time.Time { return r.now }
	r.w.OnChange = func(s AwakeState) { r.changes = append(r.changes, s) }
	return r
}

func (r *awakeRig) check(t *testing.T, reason string, holds, releases int) time.Duration {
	t.Helper()
	wait := r.w.check(context.Background())
	h, rel, held := r.blocker.counts()
	st := r.w.State()
	if st.Reason != reason || h != holds || rel != releases || held != (reason == AwakeHolding || reason == AwakeHoldingPending) || st.Holding != held {
		t.Fatalf("state %+v, %d holds, %d releases, held %v; want %q, %d, %d", st, h, rel, held, reason, holds, releases)
	}
	return wait
}

func TestAwakeWatcherHoldsAndLetsGo(t *testing.T) {
	r := newAwakeRig(t)
	if wait := r.check(t, AwakeNoAgents, 0, 0); wait != awakeInterval {
		t.Fatalf("wait %v", wait)
	}
	// Up from 0: one hold, with the fixed reason.
	r.working = 1
	r.check(t, AwakeHolding, 1, 0)
	if r.blocker.reason != AwakeReason {
		t.Fatalf("reason %q", r.blocker.reason)
	}
	// Between positive counts: no new hold.
	r.working = 3
	r.check(t, AwakeHolding, 1, 0)
	if st := r.w.State(); st.Working != 3 || !st.Supported {
		t.Fatalf("%+v", st)
	}
	r.check(t, AwakeHolding, 1, 0)
	// Down to 0: one release.
	r.working = 0
	r.check(t, AwakeNoAgents, 1, 1)
	r.check(t, AwakeNoAgents, 1, 1)
	// The state changes only when something changed: holding (1), holding
	// (3), no agents (the first no-agents is the state it starts with).
	if len(r.changes) != 3 {
		t.Fatalf("%d changes: %+v", len(r.changes), r.changes)
	}
}

func TestAwakeWatcherSettingsAndPower(t *testing.T) {
	r := newAwakeRig(t)
	r.working = 2
	r.check(t, AwakeHolding, 1, 0)
	// Turned off: let go, and nothing more is read until poked.
	r.settings.WhileWorking = boolp(false)
	reads := r.reads
	if wait := r.check(t, AwakeOff, 1, 1); wait != 0 {
		t.Fatalf("wait while off: %v", wait)
	}
	if r.reads != reads {
		t.Fatal("read while off")
	}
	r.settings.WhileWorking = nil
	r.check(t, AwakeHolding, 2, 1)
	// Unplugged: let go, read only the power source.
	r.power.on.Store(true)
	r.power.known.Store(true)
	reads = r.reads
	if wait := r.check(t, AwakeBattery, 2, 2); wait != awakePowerInterval {
		t.Fatalf("wait on battery: %v", wait)
	}
	if r.reads != reads {
		t.Fatal("read on battery")
	}
	if !r.w.State().OnBattery {
		t.Fatal("onBattery not told")
	}
	// Also on battery: hold again.
	r.settings.OnBattery = boolp(true)
	r.check(t, AwakeHolding, 3, 2)
	// Plugged in.
	r.settings.OnBattery = nil
	r.power.on.Store(false)
	r.check(t, AwakeHolding, 3, 2)
}

func TestAwakeWatcherTargets(t *testing.T) {
	r := newAwakeRig(t)
	r.working = 1
	r.check(t, AwakeHolding, 1, 0)
	// The server stops: a read that fails lets go.
	r.readOK = false
	r.check(t, AwakeUnreachable, 1, 1)
	if r.w.State().Working != 0 {
		t.Fatal("a failed read counts agents")
	}
	r.readOK = true
	r.check(t, AwakeHolding, 2, 1)
	// The target changes: Reset lets go at once and asks for a read.
	var changed []AwakeState
	r.w.OnChange = func(s AwakeState) { changed = append(changed, s) }
	r.w.Reset()
	if h, rel, held := r.blocker.counts(); h != 2 || rel != 2 || held {
		t.Fatalf("reset: %d %d %v", h, rel, held)
	}
	if len(changed) != 1 || changed[0].Reason != AwakeUnreachable || changed[0].Holding {
		t.Fatalf("reset told %+v", changed)
	}
	select {
	case <-r.w.wake:
	default:
		t.Fatal("reset did not poke")
	}
	// A reset while not holding changes nothing.
	r.w.Reset()
	if len(changed) != 1 {
		t.Fatal("told twice")
	}
	r.check(t, AwakeHolding, 3, 2)
	// No target yet.
	r.backend = nil
	reads := r.reads
	r.check(t, AwakeUnreachable, 3, 3)
	if r.reads != reads {
		t.Fatal("read without a target")
	}
	// A target on another computer.
	r.backend = &Backend{Target: Target{ID: "ssh:box"}}
	if wait := r.check(t, AwakeUnsupported, 3, 3); wait != awakePowerInterval {
		t.Fatalf("wait %v", wait)
	}
}

func TestAwakeWatcherHoldFails(t *testing.T) {
	r := newAwakeRig(t)
	r.working = 1
	r.blocker.holdErr = errors.New("refused")
	r.check(t, AwakeFailed, 0, 0)
	r.check(t, AwakeFailed, 0, 0)
	if !r.w.State().Supported {
		t.Fatal("a refusal is not a missing way")
	}
	// It tries again at the next check.
	r.blocker.holdErr = nil
	r.check(t, AwakeHolding, 1, 0)
	// A release that fails is logged; the hold counts as gone.
	r.blocker.relErr = errors.New("gone")
	r.working = 0
	r.check(t, AwakeNoAgents, 1, 1)
	// No way to hold on this system.
	r.blocker.relErr = nil
	r.blocker.holdErr = fmt.Errorf("portal: %w", errAwakeUnsupported)
	r.working = 1
	r.check(t, AwakeUnsupported, 1, 1)
	if r.w.State().Supported {
		t.Fatal("still supported")
	}
}

func TestAwakeWatcherNoBlocker(t *testing.T) {
	reads := 0
	w := newAwakeWatcher(nil, nil, func() AwakeSettings { return AwakeSettings{} }, func() *Backend { return &Backend{Target: NativeTarget("")} })
	w.pending = func(context.Context, *Backend) (pendingWork, bool) { return pendingWork{}, true }
	w.count = func(context.Context, *Backend, time.Time) (int, bool) { reads++; return 1, true }
	if st := w.State(); st.Supported {
		t.Fatalf("%+v", st)
	}
	if wait := w.check(context.Background()); wait != 0 {
		t.Fatalf("wait %v", wait)
	}
	if st := w.State(); st.Supported || st.Holding || st.Reason != AwakeUnsupported || reads != 0 {
		t.Fatalf("%+v, %d reads", st, reads)
	}
	// Turned off, it says so.
	w.settings = func() AwakeSettings { return AwakeSettings{WhileWorking: boolp(false)} }
	w.check(context.Background())
	if st := w.State(); st.Reason != AwakeOff {
		t.Fatalf("%+v", st)
	}
}

func TestAwakeWatcherFeedEvents(t *testing.T) {
	r := newAwakeRig(t)
	for _, kind := range []string{"settings", "job_review", "worktree-setup"} {
		r.w.OnFeedEvent(kind)
		select {
		case <-r.w.wake:
			t.Fatalf("%s poked", kind)
		default:
		}
	}
	for _, kind := range []string{"done", "blocked"} {
		r.w.OnFeedEvent(kind)
		r.w.OnFeedEvent(kind)
		select {
		case <-r.w.wake:
		default:
			t.Fatalf("%s did not poke", kind)
		}
	}
}

// Run checks at once and on each poke, and lets go when it ends; once
// stopped, nothing holds again.
func TestAwakeWatcherRun(t *testing.T) {
	blocker := &fakeBlocker{}
	var working atomic.Int32
	var reads atomic.Int32
	w := newAwakeWatcher(blocker, &fakePower{}, func() AwakeSettings { return AwakeSettings{} }, func() *Backend { return &Backend{Target: NativeTarget("")} })
	w.pending = func(context.Context, *Backend) (pendingWork, bool) { return pendingWork{}, true }
	w.count = func(context.Context, *Backend, time.Time) (int, bool) { reads.Add(1); return int(working.Load()), true }
	w.interval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	waitUntil := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("waiting for %s", what)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitUntil("the first read", func() bool { return reads.Load() >= 1 })
	working.Store(1)
	w.Poke()
	waitUntil("the hold", func() bool { _, _, held := blocker.counts(); return held })
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not end")
	}
	if _, rel, held := blocker.counts(); held || rel != 1 {
		t.Fatalf("not let go at the end: %d %v", rel, held)
	}
	if wait := w.check(context.Background()); wait != 0 {
		t.Fatalf("checks after Stop: %v", wait)
	}
	if h, _, held := blocker.counts(); held || h != 1 {
		t.Fatal("held again after Stop")
	}
	// A short interval reads again by itself.
	w2 := newAwakeWatcher(&fakeBlocker{}, nil, func() AwakeSettings { return AwakeSettings{} }, func() *Backend { return &Backend{Target: NativeTarget("")} })
	w2.pending = func(context.Context, *Backend) (pendingWork, bool) { return pendingWork{}, true }
	var reads2 atomic.Int32
	w2.count = func(context.Context, *Backend, time.Time) (int, bool) { reads2.Add(1); return 0, true }
	w2.interval = time.Millisecond
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	go w2.Run(ctx2)
	waitUntil("reads on the interval", func() bool { return reads2.Load() >= 3 })
}

// NewAwakeWatcher uses this OS's way to hold, which the state tells.
func TestNewAwakeWatcher(t *testing.T) {
	w := NewAwakeWatcher(func() AwakeSettings { return AwakeSettings{} }, func() *Backend { return nil })
	if w.State().Supported != (newSleepBlocker() != nil) {
		t.Fatalf("%+v", w.State())
	}
}

// Each hold and each release logs one line, with the count or the reason
// and nothing else; a check that changes nothing logs nothing.
func TestAwakeWatcherLogsHoldAndRelease(t *testing.T) {
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prev) })
	r := newAwakeRig(t)
	r.check(t, AwakeNoAgents, 0, 0)
	r.working = 2
	r.check(t, AwakeHolding, 1, 0)
	r.working = 3
	r.check(t, AwakeHolding, 1, 0)
	r.power.on.Store(true)
	r.power.known.Store(true)
	r.check(t, AwakeBattery, 1, 1)
	r.check(t, AwakeBattery, 1, 1)
	r.settings.OnBattery = boolp(true)
	r.check(t, AwakeHolding, 2, 1)
	r.w.Reset()
	r.w.Reset()
	r.check(t, AwakeHolding, 3, 2)
	// A release the OS refuses logs the failure, not a release.
	r.blocker.relErr = errors.New("refused")
	r.working = 0
	r.check(t, AwakeNoAgents, 3, 3)
	r.blocker.relErr = nil
	r.working = 1
	r.check(t, AwakeHolding, 4, 3)
	r.w.Stop()
	r.w.Stop()
	var got []string
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		_, msg, _ := strings.Cut(line, "awake: ")
		got = append(got, msg)
	}
	want := []string{
		"holding (2 working, on battery false)",
		"let go (battery)",
		"holding (3 working, on battery true)",
		"let go (unreachable)",
		"holding (3 working, on battery true)",
		"release (noAgents): " + ErrKind(errors.New("refused")),
		"holding (1 working, on battery true)",
		"let go (quit)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("logged:\n%s\nwant:\n%s", logs.String(), strings.Join(want, "\n"))
	}
}
