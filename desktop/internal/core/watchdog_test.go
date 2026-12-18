package core

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeMain is a main thread whose posted functions wait until run.
type fakeMain struct {
	mu     sync.Mutex
	queue  []func()
	posted int
}

func (m *fakeMain) post(fn func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queue = append(m.queue, fn)
	m.posted++
}

func (m *fakeMain) run() {
	m.mu.Lock()
	q := m.queue
	m.queue = nil
	m.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (m *fakeMain) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.posted
}

// testWatchdog has a fake clock and main thread; stalls and recoveries are
// sent on channels.
func testWatchdog() (*Watchdog, *fakeMain, *time.Time, chan time.Duration, chan time.Duration) {
	m := &fakeMain{}
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	stalls, recoveries := make(chan time.Duration, 8), make(chan time.Duration, 8)
	w := &Watchdog{
		Post: m.post, Every: 2 * time.Second, Stall: 10 * time.Second,
		Now:       func() time.Time { return now },
		OnStall:   func(d time.Duration) { stalls <- d },
		OnRecover: func(d time.Duration) { recoveries <- d },
	}
	return w, m, &now, stalls, recoveries
}

// ticks advances the clock by step n times, ticking after each.
func ticks(w *Watchdog, now *time.Time, step time.Duration, n int) {
	for range n {
		*now = now.Add(step)
		w.tick()
	}
}

func noReport(t *testing.T, c chan time.Duration, what string) {
	t.Helper()
	select {
	case d := <-c:
		t.Fatalf("%s: %s", what, d)
	case <-time.After(20 * time.Millisecond):
	}
}

func wantReport(t *testing.T, c chan time.Duration, want time.Duration, what string) {
	t.Helper()
	select {
	case d := <-c:
		if d != want {
			t.Fatalf("%s: %s, want %s", what, d, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("no %s", what)
	}
}

// A main thread that answers is never a stall: one probe per tick.
func TestWatchdogAnswered(t *testing.T) {
	w, m, now, stalls, recoveries := testWatchdog()
	w.tick()
	for range 10 {
		m.run()
		ticks(w, now, 2*time.Second, 1)
	}
	if m.count() != 11 {
		t.Fatalf("%d probes", m.count())
	}
	noReport(t, stalls, "stall")
	noReport(t, recoveries, "recovery")
}

// A probe that waits 10 s is one stall, however long it goes on, with one
// probe waiting; once it runs, one recovery with the whole wait.
func TestWatchdogStallAndRecovery(t *testing.T) {
	w, m, now, stalls, recoveries := testWatchdog()
	w.tick()
	ticks(w, now, 2*time.Second, 4)
	noReport(t, stalls, "stall before 10s")
	ticks(w, now, 2*time.Second, 1)
	wantReport(t, stalls, 10*time.Second, "stall")
	ticks(w, now, 2*time.Second, 5)
	noReport(t, stalls, "second stall")
	if m.count() != 1 {
		t.Fatalf("%d probes waiting", m.count())
	}
	*now = now.Add(time.Second)
	m.run()
	wantReport(t, recoveries, 21*time.Second, "recovery")
	// The next tick probes again, and a new stall is reported again.
	ticks(w, now, 2*time.Second, 1)
	if m.count() != 2 {
		t.Fatalf("%d probes", m.count())
	}
	ticks(w, now, 2*time.Second, 5)
	wantReport(t, stalls, 10*time.Second, "next stall")
}

// A gap between ticks (the computer slept) starts the probe's wait again.
func TestWatchdogSleepIsNoStall(t *testing.T) {
	w, m, now, stalls, recoveries := testWatchdog()
	w.tick()
	ticks(w, now, time.Hour, 1)
	noReport(t, stalls, "stall after a sleep")
	ticks(w, now, 2*time.Second, 4)
	noReport(t, stalls, "stall before 10s")
	ticks(w, now, 2*time.Second, 1)
	wantReport(t, stalls, 10*time.Second, "stall")
	// A sleep during a stall keeps it: one recovery.
	ticks(w, now, time.Hour, 1)
	noReport(t, stalls, "second stall")
	m.run()
	wantReport(t, recoveries, time.Hour+10*time.Second, "recovery")
}

// After Stop nothing is probed or reported; Stop twice is fine.
func TestWatchdogStop(t *testing.T) {
	w, m, now, stalls, recoveries := testWatchdog()
	w.tick()
	ticks(w, now, 2*time.Second, 5)
	wantReport(t, stalls, 10*time.Second, "stall")
	w.Stop()
	w.Stop()
	m.run()
	noReport(t, recoveries, "recovery after stop")
	ticks(w, now, 2*time.Second, 10)
	if m.count() != 1 {
		t.Fatalf("%d probes", m.count())
	}
	noReport(t, stalls, "stall after stop")
}

// Run ticks until Stop; one stopped before it ends at once.
func TestWatchdogRun(t *testing.T) {
	var probes atomic.Int32
	w := &Watchdog{
		Post: func(fn func()) { probes.Add(1); fn() }, Every: time.Millisecond, Stall: time.Hour, Now: time.Now,
		OnStall: func(time.Duration) { t.Error("stall") }, OnRecover: func(time.Duration) { t.Error("recovery") },
	}
	done := make(chan struct{})
	go func() { w.Run(); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for probes.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatal("no probes")
		}
		time.Sleep(time.Millisecond)
	}
	w.Stop()
	<-done
	stopped := &Watchdog{Post: func(func()) { t.Error("probed") }, Every: time.Millisecond, Now: time.Now}
	stopped.Stop()
	stopped.Run()
}
