package core

import (
	"errors"
	"sync"
	"time"
)

// The operation gate keeps the app's operations on one target's server
// apart: turning web access on or off, the update of its Termote (the app's
// Updater, and the update of the app that goes with it), starting,
// stopping or restarting it, changing its start options, adding or
// removing a machine, emptying its logs, installing its skill. Most restart
// or replace the server, so two at once would undo each other (a restart
// under an update's rollback); the others run its CLI against files the
// server, an update or another of them changes too. One
// kind of operation holds a target at a time: a second kind is refused with
// ErrBusy (the page reads it as {"code":"busy"}). Holds of the same kind
// may overlap, because each kind keeps its own one-at-a-time rule (the
// Updater's Begin, SelfUpdater's Begin), and the update of the app runs the
// Updater under its own hold. The CLI keeps the same rule across processes:
// start, stop and restart refuse while `termote update` holds update.lock.

// The kinds of operation.
const (
	OpWeb    = "web"
	OpUpdate = "update"
	OpServer = "server"
	// OpInstall: installing Termote on the target, then its first start.
	OpInstall = "install"
	// OpOptions: changing the target's start options (a restart).
	OpOptions = "options"
	// OpMachines: adding or removing one of the target's machines.
	OpMachines = "machines"
	// OpLogs: emptying the target's logs.
	OpLogs = "logs"
	// OpSkills: installing or removing the target's skill.
	OpSkills = "skills"
	// OpBackend: moving the target to another terminal backend (an install,
	// a restart).
	OpBackend = "backend"
)

// ErrBusy is an operation refused because another kind holds the target.
type ErrBusy struct {
	// Op is the kind that holds it.
	Op string
}

func (e *ErrBusy) Error() string {
	return "another change of this Termote is in progress (" + e.Op + "); wait for it to finish"
}

// IsBusy reports an ErrBusy.
func IsBusy(err error) bool {
	var b *ErrBusy
	return errors.As(err, &b)
}

// OpGate holds the targets' operations.
type OpGate struct {
	mu    sync.Mutex
	holds map[string][]*OpHold
	now   func() time.Time
}

// NewOpGate returns an empty gate.
func NewOpGate() *OpGate {
	return &OpGate{holds: map[string][]*OpHold{}, now: time.Now}
}

// OpHold is one operation's hold on a target.
type OpHold struct {
	g        *OpGate
	target   string
	op       string
	until    time.Time // zero: no deadline
	alive    func() bool
	released bool
}

// Hold takes target for op. ttl bounds a hold that waits on the user (a
// dialog the platform never showed must not keep the target until the app
// restarts); 0 holds until Release. It fails with ErrBusy while another kind
// holds target.
func (g *OpGate) Hold(target, op string, ttl time.Duration) (*OpHold, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if other := g.busyLocked(target, op); other != "" {
		return nil, &ErrBusy{Op: other}
	}
	h := &OpHold{g: g, target: target, op: op}
	if ttl > 0 {
		h.until = g.now().Add(ttl)
	}
	g.holds[target] = append(g.holds[target], h)
	return h, nil
}

// Busy is the kind that holds target now, "" for none.
func (g *OpGate) Busy(target string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.busyLocked(target, "")
}

// busyLocked drops the holds that ended and names a live one of another
// kind than op ("" counts every kind); g.mu held.
func (g *OpGate) busyLocked(target, op string) string {
	now := g.now()
	kept := g.holds[target][:0]
	other := ""
	for _, h := range g.holds[target] {
		if h.released || !h.until.IsZero() && !now.Before(h.until) || h.alive != nil && !h.alive() {
			h.released = true
			continue
		}
		kept = append(kept, h)
		if other == "" && h.op != op {
			other = h.op
		}
	}
	if len(kept) == 0 {
		delete(g.holds, target)
	} else {
		g.holds[target] = kept
	}
	return other
}

// Keep drops the hold's deadline: the user said yes and the operation runs
// until Release.
func (h *OpHold) Keep() {
	if h == nil {
		return
	}
	h.g.mu.Lock()
	defer h.g.mu.Unlock()
	h.until = time.Time{}
}

// While ties the hold to alive: it ends once alive reports false (an
// operation whose own state says when it ended, such as the Updater's run).
// alive runs with the gate's lock held, so it must never call the gate.
func (h *OpHold) While(alive func() bool) {
	if h == nil {
		return
	}
	h.g.mu.Lock()
	defer h.g.mu.Unlock()
	h.until, h.alive = time.Time{}, alive
}

// Release ends the hold; a second call does nothing.
func (h *OpHold) Release() {
	if h == nil {
		return
	}
	h.g.mu.Lock()
	defer h.g.mu.Unlock()
	h.released = true
	h.g.busyLocked(h.target, "")
}
