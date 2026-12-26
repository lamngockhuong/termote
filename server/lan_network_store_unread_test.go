//go:build !windows

package main

import (
	"os"
	"testing"
	"time"
)

// A file that cannot be read for a moment changes nothing; one that stays so
// counts as blocking on, until it can be read again.
func TestLANNetworkFileUnread(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	m := testMonitor(t, homeLAN(), false)
	trustHere(t, m)
	path := m.store.path
	// Only the permissions change: same file, size and time.
	hide := func() {
		t.Helper()
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
	}
	hide()
	if s := m.status(); s.state != lanTrusted || s.saved.Block {
		t.Fatalf("a moment: %s %+v", s.state, s.saved)
	}
	// Readable again in between: the next time counts from its own start.
	m.store.unread = time.Now().Add(-lanFileGrace + time.Second)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if m.status(); !m.store.unread.IsZero() {
		t.Error("still counting")
	}
	hide()
	if s := m.status(); s.state != lanTrusted || time.Since(m.store.unread) > lanFileGrace/2 {
		t.Fatalf("a second moment: %s %+v", s.state, s.saved)
	}
	m.store.unread = time.Now().Add(-lanFileGrace)
	if s := m.status(); s.state != lanUnknown || !s.saved.Block || !s.saved.Corrupt {
		t.Fatalf("for long: %s %+v", s.state, s.saved)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if s := m.status(); s.state != lanTrusted || s.saved.Block || s.saved.Corrupt {
		t.Fatalf("readable again: %s %+v", s.state, s.saved)
	}

	// A change waits for it instead of replacing it.
	hide()
	time.AfterFunc(lanFileRetry*3/2, func() { os.Chmod(path, 0o600) })
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	if s := m.status(); !s.saved.Block || len(s.saved.Networks) != 1 || len(corruptCopies(t, path)) != 0 {
		t.Errorf("changed meanwhile: %+v", s.saved)
	}
	// One that stays unreadable is replaced, so it can be repaired.
	hide()
	if err := changeLANFile(path, func(f *lanFile) error { f.Block = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if s, err := readLANFile(path); err != nil || s.Block || len(corruptCopies(t, path)) != 1 {
		t.Errorf("repaired: %+v %v", s, err)
	}
}
