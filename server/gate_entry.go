package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Every command `termote gate` runs, or keeps waiting, has a record of its own
// in the gate directory: entry-<id>.json, beside entry-<id>.lock. The lock says
// whether the record is alive, and is held by the gate and by the guard that
// ends its command's processes; the record is only words. The JSON file itself
// is never locked: each write renames a new file over it.

const (
	gateEntryVersion = 1
	// gateEnvEntry tells a command which record it runs under.
	gateEnvEntry = "TERMOTE_GATE_ENTRY"
	// gateBeat is how often a live gate touches its record, gateStale how old
	// the last touch is when the gate no longer runs (Ctrl-Z).
	gateBeat  = time.Second
	gateStale = 5 * time.Second
)

// States of a record.
const (
	gateWaitLoad = "waiting-load"
	gateWaitSlot = "waiting-slot"
	gateRunning  = "running"
	gatePaused   = "paused"
	gateOver     = "over" // running past the limit, as --run-anyway asked
)

// gateEntry is one record. Name is the label Termote made and is the only one
// shown to another command's caller; Label is what the user wrote. PID is for
// display only: nothing is decided by it.
type gateEntry struct {
	Version  int       `json:"v"`
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Label    string    `json:"label,omitempty"`
	Worktree string    `json:"worktree,omitempty"`
	Agent    string    `json:"agent,omitempty"`
	State    string    `json:"state"`
	Reason   string    `json:"reason,omitempty"`
	PID      int       `json:"pid"`
	Created  time.Time `json:"created"`
	// Queued is when it first asked for a slot: its place in the queue.
	Queued  time.Time `json:"queued,omitzero"`
	Started time.Time `json:"started,omitzero"`
	// NoSlot: it runs without a slot, past the limit, also while it is paused.
	NoSlot bool `json:"noSlot,omitempty"`
	// Cleaning: it holds every slot while a cache is cleaned (takeAll).
	Cleaning bool `json:"cleaning,omitempty"`
	// Stopped: its gate has not run for a while. Worked out when read.
	Stopped bool `json:"-"`
}

func (e gateEntry) hasCommand() bool {
	return e.State == gateRunning || e.State == gatePaused || e.State == gateOver
}

var gateEntryFile = regexp.MustCompile(`^entry-([0-9a-f]{16})\.(json|lock)$`)
var gateIDForm = regexp.MustCompile(`^[0-9a-f]{16}$`)

func newGateID() string {
	var b [8]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (d gateDir) entryJSON(id string) string { return filepath.Join(string(d), "entry-"+id+".json") }
func (d gateDir) entryLock(id string) string { return filepath.Join(string(d), "entry-"+id+".lock") }

// gateRename is a variable for tests.
var gateRename = renameEntry

// writeEntry saves a record without waiting for the disk: a record means
// nothing after a restart of the machine, and this runs under the lock every
// other gate wants.
func (d gateDir) writeEntry(e gateEntry) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	part := filepath.Join(string(d), ".entry-"+e.ID+".part")
	if err := os.WriteFile(part, b, 0o600); err != nil {
		return err
	}
	if err := gateRename(part, d.entryJSON(e.ID)); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

// readEntry reads a record a process still holds. ok is false for one that is
// gone, damaged or written by a newer Termote.
func (d gateDir) readEntry(id string, now time.Time) (gateEntry, bool) {
	var e gateEntry
	fi, err := os.Lstat(d.entryJSON(id))
	if err != nil {
		return e, false
	}
	b, err := readStateFile(d.entryJSON(id))
	if err != nil || json.Unmarshal(b, &e) != nil || e.Version != gateEntryVersion || e.ID != id || !stateLockHeld(d.entryLock(id)) {
		return gateEntry{}, false
	}
	age := now.Sub(fi.ModTime())
	e.Stopped = age > gateStale || age < -gateStale
	return e, true
}

// entries lists the live records that can be read.
func (d gateDir) entries(now time.Time) []gateEntry {
	out, _, _ := d.list(now)
	return out
}

// list is entries for a caller that has to tell an empty queue from one it
// could not read: unread counts the records it could not that are live, or may be, err is the
// directory's.
func (d gateDir) list(now time.Time) (out []gateEntry, unread int, err error) {
	files, err := os.ReadDir(string(d))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	for _, f := range files {
		if m := gateEntryFile.FindStringSubmatch(f.Name()); m != nil && m[2] == "json" {
			if e, ok := d.readEntry(m[1], now); ok {
				out = append(out, e)
			} else if held, err := probeStateLock(d.entryLock(m[1])); held || err != nil {
				unread++ // or not known to be over
			}
		}
	}
	return out, unread, err
}

// sweep removes the records nobody holds. The caller holds admit.lock, which a
// new record is made under, so none is taken between its making and its lock.
func (d gateDir) sweep() {
	files, _ := os.ReadDir(string(d))
	for _, f := range files {
		m := gateEntryFile.FindStringSubmatch(f.Name())
		if m == nil {
			continue
		}
		if held, err := probeStateLock(d.entryLock(m[1])); held || err != nil {
			continue
		}
		os.Remove(d.entryJSON(m[1]))
		os.Remove(d.entryLock(m[1]))
	}
}
