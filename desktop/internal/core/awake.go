package core

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"
)

// Keeping the computer awake while agents work: while at least one agent of
// the target's own server works, the app holds the OS's "no idle sleep"
// (awake_<os>.go). The display may still turn off, and closing a laptop's
// lid still sleeps it. The count comes from Go's own read of the target's
// snapshot (?peek=1, never a machine's over /api/machines), every
// awakeInterval and at once when the feed tells an agent stopped, through
// readTargetSnapshot, which the waiting agents menu shares, so a page
// the webview slows down while hidden plays no part. Only the agents'
// statuses are read; no name is read or logged. Once no agent works, the hold
// goes on for a bounded while as long as the server says that work is about to
// go on by itself (awake_pending.go). Each hold, each change between the two
// and each release logs one line (awake: holding, with the count or the kind
// of work; awake: let go, with the reason), so the log tells when the app kept
// the computer awake.

// AwakeReason is what the OS's tools show for the hold (pmset -g
// assertions, powercfg /requests, systemd-inhibit --list): fixed, never
// translated.
const AwakeReason = "Termote: coding agents are working"

// Why the app holds the computer awake or not (awakeState.reason).
const (
	AwakeHolding = "holding"
	// AwakeHoldingPending: no agent works, but work is about to go on.
	AwakeHoldingPending = "holdingPending"
	AwakeOff            = "off"
	AwakeBattery        = "battery"
	AwakeNoAgents       = "noAgents"
	AwakeUnreachable    = "unreachable"
	AwakeUnsupported    = "unsupported"
	AwakeFailed         = "failed"
)

// The waits of the watcher: a read of the snapshot while one may hold, a
// read of the power source otherwise.
const (
	awakeInterval      = 15 * time.Second
	awakePowerInterval = 30 * time.Second
)

// AwakeSettings are the choices of Settings > Desktop app and the menu; a
// nil choice is the default.
type AwakeSettings struct {
	// WhileWorking: hold while agents work (default on).
	WhileWorking *bool `json:"whileWorking,omitempty"`
	// OnBattery: hold on battery too (default off).
	OnBattery *bool `json:"onBattery,omitempty"`
}

// Enabled reports the choice to hold while agents work, on by default.
func (a AwakeSettings) Enabled() bool { return a.WhileWorking == nil || *a.WhileWorking }

// Battery reports the choice to hold on battery too, off by default.
func (a AwakeSettings) Battery() bool { return a.OnBattery != nil && *a.OnBattery }

// AwakeState is what the watcher does now, for the settings route and the
// menu.
type AwakeState struct {
	// Supported: this OS has a way to hold (false once it refused for
	// want of one).
	Supported bool `json:"supported"`
	Holding   bool `json:"holding"`
	// Working is the count of the last read (0 when none was read).
	Working   int  `json:"working"`
	OnBattery bool `json:"onBattery"`
	// Reason is one of the Awake* constants.
	Reason string `json:"reason"`
}

// awakeInput is what the decision rests on.
type awakeInput struct {
	settings  AwakeSettings
	onBattery bool
	eligible  bool
	// read: the last read of the snapshot succeeded, with working agents.
	read    bool
	working int
	// pending: no agent works, and the pending work may still hold.
	pending bool
}

// mayRead reports whether the snapshot needs reading: the settings and the
// power source allow a hold, and the target is one a hold helps.
func (in awakeInput) mayRead() bool {
	return in.settings.Enabled() && (!in.onBattery || in.settings.Battery()) && in.eligible
}

// holdAwake decides: hold, or why not.
func holdAwake(in awakeInput) (hold bool, reason string) {
	switch {
	case !in.settings.Enabled():
		return false, AwakeOff
	case in.onBattery && !in.settings.Battery():
		return false, AwakeBattery
	case !in.eligible:
		return false, AwakeUnsupported
	case !in.read:
		return false, AwakeUnreachable
	case in.working < 1 && in.pending:
		return true, AwakeHoldingPending
	case in.working < 1:
		return false, AwakeNoAgents
	}
	return true, AwakeHolding
}

// awakeEligible reports whether holding this computer awake helps t's
// agents: they run here, on this computer or in one of its WSL distros. A
// target on another computer, should one come, answers false.
func awakeEligible(t Target) bool {
	return t.ID == LocalTarget || t.Distro != "" && t.ID == "wsl:"+t.Distro
}

// workingAgents counts snap's panes whose agent works, in every workspace,
// hidden ones too.
func workingAgents(snap snapshot) int {
	n := 0
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.Agent != nil && p.Agent.Status == "working" {
					n++
				}
			}
		}
	}
	return n
}

// sleepBlocker holds the OS's "no idle sleep" (awake_<os>.go). Hold while
// held and Release while not do nothing.
type sleepBlocker interface {
	Hold(reason string) error
	Release() error
}

// errAwakeUnsupported: this system has no way to hold.
var errAwakeUnsupported = errors.New("this system offers no way to keep it awake")

// powerSource tells whether the computer runs on battery; known false when
// it cannot tell (counted as plugged in).
type powerSource interface {
	OnBattery() (onBattery, known bool)
}

// AwakeWatcher holds the computer awake while the target's agents work.
type AwakeWatcher struct {
	blocker  sleepBlocker
	power    powerSource
	settings func() AwakeSettings
	backend  func() *Backend
	// count reads the backend's working agents, through a read that started
	// at or after after; ok false when it cannot.
	count func(ctx context.Context, b *Backend, after time.Time) (int, bool)
	// pending asks the backend for work about to go on by itself; ok false
	// when it gives no answer.
	pending func(ctx context.Context, b *Backend) (p pendingWork, ok bool)
	now     func() time.Time
	// span is what the bounds of a pending hold count from; only check, which
	// never runs beside itself, touches it.
	span awakeSpan
	// OnChange runs, off the lock, each time the state changed.
	OnChange func(AwakeState)

	interval, powerInterval time.Duration
	wake                    chan struct{}
	// poked is when Poke last ran (zero once a check took it): the read
	// that follows starts after it.
	pokeMu sync.Mutex
	poked  time.Time

	// op is held around each call to the OS (a D-Bus call may take
	// seconds) and the fields it decides, so State never waits on one.
	op      sync.Mutex
	held    bool
	stopped bool
	// heldPending: the hold is for pending work, as last logged.
	heldPending bool
	// failed: the last hold failed, logged once until a hold succeeds.
	failed bool

	mu    sync.Mutex
	state AwakeState
}

// NewAwakeWatcher returns the watcher of the backend backend returns, with
// the settings settings returns, through this OS's way to hold.
func NewAwakeWatcher(settings func() AwakeSettings, backend func() *Backend) *AwakeWatcher {
	return newAwakeWatcher(newSleepBlocker(), newPowerSource(), settings, backend)
}

func newAwakeWatcher(blocker sleepBlocker, power powerSource, settings func() AwakeSettings, backend func() *Backend) *AwakeWatcher {
	w := &AwakeWatcher{blocker: blocker, power: power, settings: settings, backend: backend,
		count: readWorking, pending: readPending, now: wallNow, interval: awakeInterval, powerInterval: awakePowerInterval,
		wake: make(chan struct{}, 1)}
	w.state = AwakeState{Supported: blocker != nil, Reason: AwakeNoAgents}
	return w
}

// readWorking reads b's snapshot, through the reader the waiting agents
// menu shares, and counts its working agents.
func readWorking(ctx context.Context, b *Backend, after time.Time) (int, bool) {
	snap, ok := readTargetSnapshot(ctx, b, after)
	if !ok {
		return 0, false
	}
	return workingAgents(snap), true
}

// wallNow is the time without its monotonic reading (awakeSpan).
func wallNow() time.Time { return time.Now().Round(0) }

// State is what the watcher does now.
func (w *AwakeWatcher) State() AwakeState {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state
}

// Poke makes the watcher read again now: an agent stopped, the feed
// connected again, the settings or the power source changed, the computer
// woke up.
func (w *AwakeWatcher) Poke() {
	w.pokeMu.Lock()
	w.poked = time.Now()
	w.pokeMu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// OnFeedEvent pokes the watcher for an event of the feed that ends an
// agent's work.
func (w *AwakeWatcher) OnFeedEvent(kind string) {
	if kind == "done" || kind == "blocked" {
		w.Poke()
	}
}

// Reset lets go at once (the target changed, or cannot be reached: the
// last read no longer tells), then reads again.
func (w *AwakeWatcher) Reset() {
	w.op.Lock()
	changed := w.letGo(AwakeUnreachable)
	var st AwakeState
	if changed {
		w.mu.Lock()
		w.state.Holding, w.state.Working, w.state.Reason = false, 0, AwakeUnreachable
		st = w.state
		w.mu.Unlock()
	}
	w.op.Unlock()
	if changed {
		w.changed(st)
	}
	w.Poke()
}

// Stop lets go for good: the app quits.
func (w *AwakeWatcher) Stop() {
	w.op.Lock()
	w.stopped = true
	w.letGo(awakeQuit)
	w.op.Unlock()
}

// awakeQuit is the reason logged when the app quits (Stop); the others are
// the Awake* reasons.
const awakeQuit = "quit"

// letGo releases a hold, under w.op, and logs why (a release the OS
// refused logs only the failure); it reports whether one was released.
func (w *AwakeWatcher) letGo(reason string) bool {
	if !w.held {
		return false
	}
	if err := w.blocker.Release(); err != nil {
		log.Printf("awake: release (%s): %v", reason, ErrKind(err))
	} else {
		log.Printf("awake: let go (%s)", reason)
	}
	w.held = false
	return true
}

func (w *AwakeWatcher) changed(st AwakeState) {
	if w.OnChange != nil {
		w.OnChange(st)
	}
}

// Run checks until ctx ends, then lets go.
func (w *AwakeWatcher) Run(ctx context.Context) {
	defer w.Stop()
	for {
		wait := w.check(ctx)
		var timer *time.Timer
		var tick <-chan time.Time
		if wait > 0 {
			timer = time.NewTimer(wait)
			tick = timer.C
		}
		select {
		case <-ctx.Done():
		case <-w.wake:
		case <-tick:
		}
		if timer != nil {
			timer.Stop()
		}
		if ctx.Err() != nil {
			return
		}
	}
}

// pendingNow is what work about to go on says of the hold now that working
// agents work. The server is asked only when none does and the bound allows.
func (w *AwakeWatcher) pendingNow(ctx context.Context, b *Backend, working int) pendingHold {
	now := w.now()
	w.span = w.span.of(b.Target.ID, now)
	if working > 0 {
		w.span.worked, w.span.last, w.span.missed = now, pendingWork{}, false
		return pendingHold{}
	}
	return w.span.ask(now, func() (pendingWork, bool) { return w.pending(ctx, b) })
}

// logHolding logs what the hold is for: counts and fixed names only.
func logHolding(in awakeInput, kind string) {
	if in.pending {
		log.Printf("awake: holding (pending %s, on battery %v)", kind, in.onBattery)
		return
	}
	log.Printf("awake: holding (%d working, on battery %v)", in.working, in.onBattery)
}

// check reads what the decision needs, holds or lets go, and returns the
// wait before the next check (0: until poked).
func (w *AwakeWatcher) check(ctx context.Context) time.Duration {
	in := awakeInput{settings: w.settings()}
	if w.power != nil {
		in.onBattery, _ = w.power.OnBattery()
	}
	// No target yet counts as one that cannot be read.
	b := w.backend()
	in.eligible = b == nil || awakeEligible(b.Target)
	if w.blocker != nil && b != nil && in.mayRead() {
		w.pokeMu.Lock()
		after := w.poked
		w.poked = time.Time{}
		w.pokeMu.Unlock()
		rctx, cancel := context.WithTimeout(ctx, snapshotTimeout)
		in.working, in.read = w.count(rctx, b, after)
		cancel()
	}
	var pend pendingHold
	if in.read {
		pend = w.pendingNow(ctx, b, in.working)
	}

	w.op.Lock()
	if w.stopped {
		w.op.Unlock()
		return 0
	}
	// Only now is the hold known: a change of target may have let go while
	// the server was asked.
	in.pending = pend.may && (w.held || !pend.onlyHeld)
	hold, reason := holdAwake(in)
	if w.blocker == nil && in.settings.Enabled() {
		hold, reason = false, AwakeUnsupported
	}
	supported := w.blocker != nil
	switch {
	case hold && !w.held:
		err := w.blocker.Hold(AwakeReason)
		switch {
		case err == nil:
			w.held, w.failed, w.heldPending = true, false, in.pending
			logHolding(in, pend.kind)
		case errors.Is(err, errAwakeUnsupported):
			hold, reason, supported = false, AwakeUnsupported, false
		default:
			if !w.failed {
				log.Printf("awake: hold: %v", ErrKind(err))
			}
			w.failed = true
			hold, reason = false, AwakeFailed
		}
	case hold && w.heldPending != in.pending:
		w.heldPending = in.pending
		logHolding(in, pend.kind)
	case !hold && pend.end != "" && reason == AwakeNoAgents:
		w.letGo(pend.end)
	case !hold:
		w.letGo(reason)
	}
	if !in.read {
		in.working = 0
	}
	st := AwakeState{Supported: supported, Holding: hold, Working: in.working, OnBattery: in.onBattery, Reason: reason}
	w.mu.Lock()
	changed := st != w.state
	w.state = st
	w.mu.Unlock()
	w.op.Unlock()
	if changed {
		w.changed(st)
	}

	switch {
	case !in.settings.Enabled() || w.blocker == nil:
		return 0
	case in.mayRead() && supported:
		return w.interval
	}
	// Waiting for the power source to change (or a target that may come).
	return w.powerInterval
}
