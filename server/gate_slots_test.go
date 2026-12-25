package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func testTicket(t *testing.T, d gateDir, name string) *gateTicket {
	t.Helper()
	k, err := d.newTicket(gateEntry{Version: gateEntryVersion, ID: newGateID(), Name: name, State: gateWaitLoad, Created: time.Now()}, &sync.Mutex{})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func testGateDir(t *testing.T) gateDir {
	t.Helper()
	c, _, _ := newGateHome(t).cli()
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func mustTake(t *testing.T, k *gateTicket, limit int, want bool) {
	t.Helper()
	if got, err := k.take(limit); err != nil || got != want {
		t.Fatalf("%s takes one of %d = %v, %v; want %v", k.entry.Name, limit, got, err, want)
	}
}

func TestGateSlots(t *testing.T) {
	d := testGateDir(t)
	a, b, c, e := testTicket(t, d, "a"), testTicket(t, d, "b"), testTicket(t, d, "c"), testTicket(t, d, "e")
	mustTake(t, a, 2, true)
	mustTake(t, a, 2, true)
	mustTake(t, b, 2, true)
	mustTake(t, c, 2, false)
	mustTake(t, e, 2, false)
	a.update(func(x *gateEntry) { x.State = gateRunning })
	if o := c.others(); len(o) != 1 || o[0].Name != "a" {
		t.Errorf("others = %+v", o)
	}
	a.close()
	// c has waited longer: e is not let past it, whoever asks first.
	mustTake(t, e, 2, false)
	mustTake(t, c, 2, true)
	mustTake(t, e, 2, false)
	// Given back, it keeps its place once it asks again.
	c.giveBack()
	c.giveBack()
	c.update(func(x *gateEntry) { x.State = gateWaitSlot })
	mustTake(t, e, 2, false)
	mustTake(t, c, 2, true)
	// A waiting gate that has stopped is passed over.
	c.giveBack()
	c.update(func(x *gateEntry) { x.State = gateWaitSlot })
	c.beat(time.Now().Add(-time.Minute))
	mustTake(t, e, 2, true)
	b.close()
	c.close()
	e.close()
	if left := d.entries(time.Now()); len(left) != 0 {
		t.Errorf("records left: %+v", left)
	}
}

func TestGateSlotsLowered(t *testing.T) {
	d := testGateDir(t)
	var run []*gateTicket
	for range 4 {
		k := testTicket(t, d, "run")
		mustTake(t, k, 4, true)
		run = append(run, k)
	}
	next := testTicket(t, d, "next")
	for i, k := range run {
		mustTake(t, next, 2, false)
		k.close()
		if i == 2 {
			break
		}
	}
	mustTake(t, next, 2, true)
	run[3].close()
	next.close()
}

func TestGateTicketOrder(t *testing.T) {
	now := time.Now()
	k := &gateTicket{entry: gateEntry{ID: "b", Queued: now}}
	if !k.behind(gateEntry{ID: "c", Queued: now.Add(-1)}) || k.behind(gateEntry{ID: "a", Queued: now.Add(1)}) || !k.behind(gateEntry{ID: "a", Queued: now}) {
		t.Error("the queue is not by time, then by id")
	}
}

func TestGateAdmitBusy(t *testing.T) {
	d := testGateDir(t)
	k := testTicket(t, d, "k")
	defer k.close()
	f, err := tryStateLock(filepath.Join(string(d), "admit.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeGateLock(f)
	if ok, err := k.take(2); ok || !errors.Is(err, errGateBusy) {
		t.Errorf("take while another holds the queue = %v, %v", ok, err)
	}
	if _, err := d.newTicket(k.entry, &sync.Mutex{}); !errors.Is(err, errGateBusy) {
		t.Errorf("newTicket = %v", err)
	}
}

func TestGateSlotErrors(t *testing.T) {
	d := testGateDir(t)
	k := testTicket(t, d, "k")
	defer k.close()
	if err := os.Mkdir(d.slotLock(1), 0o700); err != nil {
		t.Fatal(err)
	}
	if ok, err := k.take(2); ok || err == nil || errors.Is(err, errGateBusy) {
		t.Errorf("a folder for a slot = %v, %v", ok, err)
	}
	os.Remove(d.slotLock(1))
	mustTake(t, k, 2, true)

	id := newGateID()
	if err := os.Mkdir(d.entryLock(id), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := d.admitted(&sync.Mutex{}, func() error { return errors.New("inner") }); err == nil || err.Error() != "inner" {
		t.Errorf("admitted = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(d.entryJSON(id), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	os.Remove(d.entryLock(id))
	if _, err := d.newTicket(gateEntry{ID: id}, &sync.Mutex{}); err == nil || fileExists(d.entryLock(id)) {
		t.Errorf("a ticket whose record cannot be written = %v", err)
	}
	gone := gateDir(filepath.Join(string(d), "gone"))
	if _, err := gone.newTicket(gateEntry{ID: id}, &sync.Mutex{}); err == nil {
		t.Error("a ticket in a missing folder")
	}
	if err := gone.writeEntry(gateEntry{ID: id}); err == nil {
		t.Error("a record in a missing folder")
	}
	// A record that cannot be put in place leaves nothing.
	id = newGateID()
	if err := os.MkdirAll(filepath.Join(d.entryJSON(id), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := d.writeEntry(gateEntry{ID: id}); err == nil {
		t.Error("a record over a folder")
	}
}

func TestGateEntries(t *testing.T) {
	d := testGateDir(t)
	k := testTicket(t, d, "live")
	defer k.close()
	write := func(id, text string) {
		if err := os.WriteFile(d.entryJSON(id), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dead, newer := newGateID(), newGateID()
	write(dead, `{"v":1,"id":"`+dead+`"}`)
	write(newer, `{"v":2,"id":"`+newer+`"}`)
	if err := os.WriteFile(filepath.Join(string(d), "notes.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err := tryStateLock(d.entryLock(newer))
	if err != nil {
		t.Fatal(err)
	}
	defer closeGateLock(lock)
	if got := d.entries(time.Now()); len(got) != 1 || got[0].Name != "live" || got[0].Stopped {
		t.Errorf("entries = %+v", got)
	}
	if got := d.entries(time.Now().Add(time.Minute)); len(got) != 1 || !got[0].Stopped {
		t.Errorf("a gate silent for a minute = %+v", got)
	}
	if _, ok := d.readEntry(newGateID(), time.Now()); ok {
		t.Error("a missing record was read")
	}
	d.sweep()
	if fileExists(d.entryJSON(dead)) || !fileExists(d.entryJSON(newer)) || !fileExists(d.entryJSON(k.entry.ID)) || !fileExists(filepath.Join(string(d), "notes.txt")) {
		t.Error("sweep removes the records nobody holds, and only those")
	}
}

func TestGateDirUnusable(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	if err := c.ensureStateDir(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(string(c.gateDir()), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.makeGateDir(); err == nil {
		t.Error("a file was taken for the folder")
	}
}

func TestTryStateLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	if stateLockHeld(path) {
		t.Error("a missing lock is held")
	}
	f, err := tryStateLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tryStateLock(path); !errors.Is(err, errStateLockTimeout) || !stateLockHeld(path) {
		t.Errorf("taken twice: %v", err)
	}
	closeGateLock(f)
	if stateLockHeld(path) {
		t.Error("still held after closing")
	}
	if _, err := tryStateLock(filepath.Join(path, "x")); err == nil {
		t.Error("a lock under a file")
	}
}

// A state that could not be saved is saved by the next heartbeat.
func TestGateSlotsRecordSavedLater(t *testing.T) {
	d := testGateDir(t)
	k := testTicket(t, d, "k")
	path := d.entryJSON(k.entry.ID)
	os.Remove(path)
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	k.update(func(e *gateEntry) { e.State = gateRunning })
	k.beat(time.Now())
	if len(d.entries(time.Now())) != 0 {
		t.Fatal("a record was read from a folder")
	}
	os.RemoveAll(path)
	k.beat(time.Now())
	if e := d.entries(time.Now()); len(e) != 1 || e[0].State != gateRunning {
		t.Errorf("entries = %+v", e)
	}
	k.close()
	k.unsaved = true
	k.beat(time.Now())
	if fileExists(path) {
		t.Error("a closed ticket wrote its record again")
	}
}

// A record whose lock cannot be looked at may be somebody's: it is counted, and
// not removed.
func TestGateUnknownLock(t *testing.T) {
	d := testGateDir(t)
	id := newGateID()
	if err := os.WriteFile(d.entryJSON(id), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d.entryLock(id), 0o700); err != nil {
		t.Fatal(err)
	}
	d.sweep()
	if list, unread, err := d.list(time.Now()); len(list) != 0 || unread != 1 || err != nil {
		t.Errorf("list = %+v, %d, %v", list, unread, err)
	}
	os.Remove(d.entryLock(id)) // nobody's now
	if _, unread, _ := d.list(time.Now()); unread != 0 {
		t.Error("a record without a lock is somebody's")
	}
}
