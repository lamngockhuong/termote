package core

import (
	"sync"
	"time"
)

// Watchdog tells when the main (UI) thread stops running what is posted to
// it: every Every it posts a probe, at most one waiting; a probe that has not
// run Stall after it was posted calls OnStall once for that stall, and
// OnRecover once it ran, with the whole wait. It catches a main thread that
// is blocked; one that still runs its loop but misbehaves is not its to see.
//
// A gap between two ticks far longer than Every (the computer slept) starts
// the wait of a probe again instead of counting the sleep as a stall.
type Watchdog struct {
	// Post runs a function on the main thread, without waiting for it.
	Post  func(func())
	Every time.Duration
	Stall time.Duration
	Now   func() time.Time
	// OnStall and OnRecover are called with how long the probe waited,
	// off the main thread: OnStall on Run's goroutine, OnRecover on one of
	// its own.
	OnStall   func(wait time.Duration)
	OnRecover func(wait time.Duration)

	mu       sync.Mutex
	pending  bool
	postedAt time.Time
	lastTick time.Time
	stalled  bool
	stopped  bool
	stop     chan struct{}
	once     sync.Once
}

// watchdogSleepGap: a gap between two ticks past this many Every is a sleep.
const watchdogSleepGap = 3

// Run ticks every Every until Stop.
func (w *Watchdog) Run() {
	stop := w.stopChan()
	t := time.NewTicker(w.Every)
	defer t.Stop()
	w.tick()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			w.tick()
		}
	}
}

// Stop ends Run; no probe that runs later reports anything.
func (w *Watchdog) Stop() {
	w.mu.Lock()
	was := w.stopped
	w.stopped = true
	w.mu.Unlock()
	if !was {
		close(w.stopChan())
	}
}

func (w *Watchdog) stopChan() chan struct{} {
	w.once.Do(func() { w.stop = make(chan struct{}) })
	return w.stop
}

// tick posts a probe when none waits, or reports a stall of the one that
// waits.
func (w *Watchdog) tick() {
	now := w.Now()
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		return
	}
	slept := !w.lastTick.IsZero() && now.Sub(w.lastTick) > watchdogSleepGap*w.Every
	w.lastTick = now
	if w.pending {
		if slept && !w.stalled {
			// The probe waited through a sleep: its wait starts now.
			w.postedAt = now
		}
		wait := now.Sub(w.postedAt)
		report := !w.stalled && wait >= w.Stall
		w.stalled = w.stalled || report
		w.mu.Unlock()
		if report {
			w.OnStall(wait)
		}
		return
	}
	w.pending = true
	w.postedAt = now
	w.mu.Unlock()
	w.Post(w.answered)
}

// answered is the probe, run on the main thread.
func (w *Watchdog) answered() {
	now := w.Now()
	w.mu.Lock()
	w.pending = false
	recovered := w.stalled && !w.stopped
	w.stalled = false
	wait := now.Sub(w.postedAt)
	w.mu.Unlock()
	if recovered {
		// Its log line is written off the main thread.
		go w.OnRecover(wait)
	}
}
