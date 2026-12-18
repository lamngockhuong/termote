package core

import (
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// servePrimaryDump makes l the primary, whose shows run onShow and whose
// dumps answer onDump.
func servePrimaryDump(t *testing.T, l *InstanceLock, onShow func() bool, onDump func() (string, error)) {
	t.Helper()
	if got := l.Claim(""); got != ClaimPrimary {
		t.Fatalf("first copy: %v", got)
	}
	if onDump != nil {
		l.SetDump(onDump)
	}
	if err := l.ServeShow(onShow); err != nil {
		t.Fatal(err)
	}
}

const testDumpName = "goroutines-20261218-093000.123.txt"

// A show stuck on a hung main thread holds no dump up: the dump is answered
// while the show and the launches after it are not.
func TestPrimaryDumpWhileShowBlocks(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	var shows atomic.Int32
	servePrimaryDump(t, openLock(t, dir), func() bool {
		shows.Add(1)
		<-release
		return true
	}, func() (string, error) { return testDumpName, nil })
	stuck := make(chan ClaimResult, 1)
	go func() { stuck <- openLock(t, dir).Claim("") }()
	deadline := time.Now().Add(2 * time.Second)
	for shows.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the show never ran")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// A dump that waited for the show's turn would be dropped unanswered.
	name, err := SendDump(dir)
	if err != nil || name != testDumpName {
		t.Fatalf("%q %v", name, err)
	}
	// The launch whose show hung, and one after it, find no answer.
	if got := <-stuck; got != ClaimNoAnswer {
		t.Fatalf("stuck launch: %v", got)
	}
	if got := openLock(t, dir).Claim(""); got != ClaimNoAnswer {
		t.Fatalf("next launch: %v", got)
	}
	if shows.Load() != 1 {
		t.Fatalf("%d shows", shows.Load())
	}
}

// The primary's answers reach the sender as they are; a name that is not a
// dump's is refused.
func TestPrimaryDumpAnswers(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	var answer atomic.Value
	servePrimaryDump(t, openLock(t, dir), func() bool { return true }, func() (string, error) {
		a := answer.Load().([2]any)
		err, _ := a[1].(error)
		return a[0].(string), err
	})
	for _, c := range []struct {
		name string
		err  error
		want error
	}{
		{testDumpName, nil, nil},
		{"", ErrDumpBusy, ErrDumpBusy},
		{"", ErrDumpTooFast, ErrDumpTooFast},
		{"", errors.New("disk full"), errDumpFailed},
		{"../desktop.log", nil, errDumpFailed},
	} {
		answer.Store([2]any{c.name, c.err})
		name, err := SendDump(dir)
		if !errors.Is(err, c.want) || (c.want == nil && name != c.name) {
			t.Errorf("%q %v: got %q %v", c.name, c.err, name, err)
		}
	}
}

// A copy from before dumps closes the line without a word; one that takes
// too long is no answer; none running is not running.
func TestPrimaryDumpOldSlowNone(t *testing.T) {
	shortClaimWaits(t)
	if _, err := SendDump(t.TempDir()); !errors.Is(err, errNoPrimary) {
		t.Fatalf("none: %v", err)
	}
	old := t.TempDir()
	servePrimaryDump(t, openLock(t, old), func() bool { return true }, nil)
	if _, err := SendDump(old); !errors.Is(err, errDumpOld) {
		t.Fatalf("old: %v", err)
	}
	orig := instanceDumpWait
	t.Cleanup(func() { instanceDumpWait = orig })
	instanceDumpWait = 200 * time.Millisecond
	slow := t.TempDir()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	servePrimaryDump(t, openLock(t, slow), func() bool { return true }, func() (string, error) {
		<-release
		return testDumpName, nil
	})
	if _, err := SendDump(slow); !errors.Is(err, errDumpNoAnswer) {
		t.Fatalf("slow: %v", err)
	}
}

// More connections at once than instanceMaxConns: the next is answered busy
// at once, not left to its deadline, and a dump asked then says so.
func TestPrimaryTooManyConnections(t *testing.T) {
	shortClaimWaits(t)
	instanceIOWait = 3 * time.Second
	dir := t.TempDir()
	l := openLock(t, dir)
	servePrimaryDump(t, l, func() bool { return true }, func() (string, error) { return testDumpName, nil })
	var held []net.Conn
	t.Cleanup(func() {
		for _, c := range held {
			c.Close()
		}
	})
	for range instanceMaxConns {
		c, err := dialInstance(dir)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
	}
	// Each one held has been taken.
	deadline := time.Now().Add(2 * time.Second)
	for len(l.srv.conns) < instanceMaxConns {
		if time.Now().After(deadline) {
			t.Fatalf("%d taken", len(l.srv.conns))
		}
		time.Sleep(5 * time.Millisecond)
	}
	c, err := dialInstance(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(time.Second))
	// Silent: answered once its time to send a line ran out.
	if b, err := io.ReadAll(c); err != nil || string(b) != instanceBusy+"\n" {
		t.Fatalf("not answered busy at once: %q %v", b, err)
	}
	if _, err := SendDump(dir); !errors.Is(err, ErrDumpBusy) {
		t.Fatalf("dump: %v", err)
	}
}
