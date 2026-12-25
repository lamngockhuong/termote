package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Slots limit how many heavy commands run at once, over every process that
// shares a state directory. A slot is taken while its lock file is locked, and
// only then: no PID is ever checked, since a busy machine answers that late or
// wrongly. The lock is shared by the gate and its guard (gate_guard_unix.go), so
// killing the gate frees the slot only once the guard has ended every process
// of the command.
//
// This is an agreement between one user's own processes, not a security
// boundary: any of them could remove the files.

// gateDir is <state dir>/gate.
type gateDir string

func (c *cli) gateDir() gateDir { return gateDir(filepath.Join(c.stateDir(), "gate")) }

func (d gateDir) slotLock(n int) string {
	return filepath.Join(string(d), fmt.Sprintf("slot-%02d.lock", n))
}

const (
	gateAdmitWait  = 2 * time.Second
	gateAdmitRetry = 5 * time.Millisecond
)

// errGateBusy means admit.lock stayed taken: the caller tries again later.
var errGateBusy = errors.New("another gate holds the queue")

// gateTicket is one gate's record and, once admitted, its slot.
type gateTicket struct {
	dir   gateDir
	entry gateEntry
	lock  *os.File // entry-<id>.lock
	slot  *os.File // nil without a slot
	// critical is held while admit.lock is: a gate asked to stop (Ctrl-Z)
	// leaves it first, or it would stop every other gate too.
	critical *sync.Mutex
	// mu guards what follows between the run and the heartbeat.
	mu      sync.Mutex
	unsaved bool // the last write failed: the heartbeat tries again
	closed  bool
}

// makeGateDir creates the directory. Its error says the state dir cannot be
// written, as in an agent's sandbox.
func (c *cli) makeGateDir() (gateDir, error) {
	d := c.gateDir()
	if err := c.ensureStateDir(); err != nil {
		return d, err
	}
	if err := os.Mkdir(string(d), 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return d, err
	}
	if fi, err := os.Lstat(string(d)); err != nil || !fi.IsDir() {
		return d, errors.New("the gate directory is not a directory")
	}
	return d, nil
}

// admitted runs fn while holding admit.lock.
func (d gateDir) admitted(critical *sync.Mutex, fn func() error) error {
	deadline := time.Now().Add(gateAdmitWait)
	for {
		critical.Lock()
		f, err := tryStateLock(filepath.Join(string(d), "admit.lock"))
		if err == nil {
			err = fn()
			closeGateLock(f)
			critical.Unlock()
			return err
		}
		critical.Unlock()
		if !errors.Is(err, errStateLockTimeout) {
			return err
		}
		if time.Now().After(deadline) {
			return errGateBusy
		}
		time.Sleep(gateAdmitRetry)
	}
}

// newTicket registers e, waiting. errGateBusy is tried again by the caller;
// any other error means this directory cannot hold slots.
func (d gateDir) newTicket(e gateEntry, critical *sync.Mutex) (*gateTicket, error) {
	t := &gateTicket{dir: d, entry: e, critical: critical}
	err := d.admitted(critical, func() error {
		d.sweep()
		f, err := tryStateLock(d.entryLock(e.ID))
		if err != nil {
			return err
		}
		if err := d.writeEntry(e); err != nil {
			closeGateLock(f)
			os.Remove(d.entryLock(e.ID))
			return err
		}
		t.lock = f
		return nil
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// update changes the record and saves it, or leaves that to the next
// heartbeat: an old state on disk could keep other gates waiting behind it.
func (t *gateTicket) update(change func(*gateEntry)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	before := t.entry
	change(&t.entry)
	if t.entry != before {
		t.unsaved = t.dir.writeEntry(t.entry) != nil
	}
}

// saved tries once more to save a record whose last write failed, and reports
// whether the one on disk is right.
func (t *gateTicket) saved() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.unsaved {
		t.unsaved = t.dir.writeEntry(t.entry) != nil
	}
	return !t.unsaved
}

// beat says this gate still runs.
func (t *gateTicket) beat(now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	if t.unsaved {
		t.unsaved = t.dir.writeEntry(t.entry) != nil
	}
	_ = os.Chtimes(t.dir.entryJSON(t.entry.ID), now, now)
}

// take asks for one of limit slots; false when none is free or somebody else
// is first. Every slot file counts, also past limit, so lowering the limit
// while more commands run lets no new one in. The longest waiting comes first,
// except that a gate stopped by Ctrl-Z is passed over until it runs again.
func (t *gateTicket) take(limit int) (bool, error) {
	if t.slot != nil {
		return true, nil
	}
	now := time.Now()
	t.update(func(e *gateEntry) {
		e.State = gateWaitSlot
		if e.Queued.IsZero() {
			e.Queued = now
		}
	})
	err := t.dir.admitted(t.critical, func() error {
		held := 0
		var free *os.File
		drop := func() {
			if free != nil {
				closeGateLock(free)
				free = nil
			}
		}
		for n := range gateMaxSlots {
			f, err := tryStateLock(t.dir.slotLock(n))
			switch {
			case errors.Is(err, errStateLockTimeout):
				held++
			case err != nil:
				drop()
				return err
			case free == nil:
				free = f
			default:
				closeGateLock(f)
			}
			if held >= limit {
				break
			}
		}
		// The records are read only when a slot is free: every waiting
		// gate asks again and again, and all of them want this lock.
		if held >= limit || free != nil && t.ahead(limit-held) {
			drop()
		}
		if t.slot = free; free != nil {
			// No longer in the queue: the slot counts it from here on.
			t.update(func(e *gateEntry) { e.State = gateWaitLoad })
		}
		return nil
	})
	return t.slot != nil, err
}

// ahead reports whether at least n gates wait for a slot and come first.
func (t *gateTicket) ahead(n int) bool {
	files, _ := os.ReadDir(string(t.dir))
	now := time.Now()
	for _, f := range files {
		m := gateEntryFile.FindStringSubmatch(f.Name())
		if m == nil || m[2] != "json" || m[1] == t.entry.ID {
			continue
		}
		if e, ok := t.dir.readEntry(m[1], now); ok && e.State == gateWaitSlot && !e.Stopped && t.behind(e) {
			if n--; n == 0 {
				return true
			}
		}
	}
	return false
}

// errGateInUse means a command runs through the gate, or is about to;
// errGateUnsure that nobody can tell.
var (
	errGateInUse  = errors.New("a command is running through termote gate")
	errGateUnsure = errors.New("cannot tell whether a command is running through termote gate")
)

// takeAll holds every slot, so no command gets one until free is called;
// errGateInUse when one is taken, errGateUnsure when the queue cannot be read. Until then the queue shows name as running. A
// gate told to run anyway still does once its wait is over.
func (d gateDir) takeAll(name, worktree, agent string) (free func(), err error) {
	now := time.Now()
	t, err := d.newTicket(gateEntry{Version: gateEntryVersion, ID: newGateID(), Name: name, Worktree: worktree, Agent: agent,
		State: gateWaitLoad, PID: os.Getpid(), Created: now, Cleaning: true}, new(sync.Mutex))
	if err != nil {
		return nil, err
	}
	var held []*os.File
	free = func() {
		for _, f := range held {
			closeGateLock(f)
		}
		t.close()
	}
	err = d.admitted(t.critical, func() error {
		list, unread, err := d.list(now)
		if slices.ContainsFunc(list, gateEntry.hasCommand) { // one without a slot too
			return errGateInUse
		}
		if err != nil || unread > 0 {
			return errGateUnsure
		}
		for n := range gateMaxSlots {
			f, err := tryStateLock(d.slotLock(n))
			if errors.Is(err, errStateLockTimeout) {
				return errGateInUse
			}
			if err != nil {
				return err
			}
			held = append(held, f)
		}
		t.update(func(e *gateEntry) { e.State, e.Started = gateRunning, now })
		return nil
	})
	if err != nil {
		free()
		return nil, err
	}
	return free, nil
}

func (t *gateTicket) behind(e gateEntry) bool {
	if e.Queued.Equal(t.entry.Queued) {
		return e.ID < t.entry.ID
	}
	return e.Queued.Before(t.entry.Queued)
}

// giveBack frees the slot and keeps the place in the queue.
func (t *gateTicket) giveBack() {
	if t.slot != nil {
		closeGateLock(t.slot)
		t.slot = nil
	}
}

// close removes the record and frees everything. Only close the files: the
// guard shares them, and an explicit unlock would free its hold too.
func (t *gateTicket) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	os.Remove(t.dir.entryJSON(t.entry.ID))
	closeGateLock(t.lock)
	os.Remove(t.dir.entryLock(t.entry.ID))
	t.giveBack()
}

// leave closes the files of this process alone: the record shows the command for
// as long as the guard holds them, and is swept once it does not.
func (t *gateTicket) leave() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	closeGateLock(t.lock)
	t.giveBack()
}

// others lists the other commands running through the gate.
func (t *gateTicket) others() []gateEntry {
	var out []gateEntry
	for _, e := range t.dir.entries(time.Now()) {
		if e.ID != t.entry.ID && e.hasCommand() {
			out = append(out, e)
		}
	}
	return out
}
