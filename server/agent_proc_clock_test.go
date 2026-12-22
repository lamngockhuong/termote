package main

import (
	"io"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestBootClock(t *testing.T) {
	boot := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	var off time.Duration // how far the wall clock was set forward
	var up time.Duration
	ok := true
	c := &bootClock{read: func() (time.Time, time.Duration, bool) { return boot.Add(off + up), up, ok }}
	check := func(name string, start time.Duration, want time.Time) {
		t.Helper()
		if got := c.wall(start); !got.Equal(want) {
			t.Errorf("%s: wall(%v) = %v, want %v", name, start, got, want)
		}
	}

	ok = false
	check("clocks unreadable", time.Hour, time.Time{})
	ok = true
	up = time.Hour
	c.note()
	up = 2 * time.Hour
	check("older than the first read", 30*time.Minute, time.Time{})
	check("steady", 90*time.Minute, boot.Add(90*time.Minute))
	off = bootStepMin / 2
	check("a move too small to keep", 90*time.Minute, boot.Add(90*time.Minute))

	// Set forward 8 h (a host that slept): a process already running keeps
	// the start its own rows agree with, a later one gets the new clock.
	off, up = 8*time.Hour, 3*time.Hour
	check("before a forward step", 90*time.Minute, boot.Add(90*time.Minute))
	up = 5 * time.Hour
	check("after a forward step", 4*time.Hour, boot.Add(12*time.Hour))
	// Set back: rows written from now on are earlier than the start was.
	off = 7 * time.Hour
	check("before a backward step", 4*time.Hour, boot.Add(11*time.Hour))
	check("before both", 90*time.Minute, boot.Add(90*time.Minute))

	// What is kept is bounded; a process older than it is not dated.
	for range bootStepsMax {
		up += time.Hour
		off += time.Hour
		c.note()
	}
	if len(c.steps) != bootStepsMax {
		t.Errorf("%d steps kept", len(c.steps))
	}
	check("forgotten", 4*time.Hour, time.Time{})
	check("latest", up, boot.Add(off+up))
}

func TestStartTokenWall(t *testing.T) {
	want := time.Date(2026, 12, 2, 13, 7, 39, 0, time.UTC)
	if got := lstartWall("Wed Dec  2 13:07:39 2026"); !got.Equal(want) {
		t.Errorf("lstartWall = %v", got)
	}
	if got := filetimeWall("134250000000000001"); !got.Equal(time.Unix(1780526400, 100)) {
		t.Errorf("filetimeWall = %v", got.UTC())
	}
	for _, s := range []string{"", "x", "-1", "0"} {
		if got := lstartWall(s); !got.IsZero() {
			t.Errorf("lstartWall(%q) = %v", s, got)
		}
		if got := filetimeWall(s); !got.IsZero() {
			t.Errorf("filetimeWall(%q) = %v", s, got)
		}
	}
}

// A start read as wall time already: the clock set back since makes a later
// row look older than the process that wrote it, so the start goes back too.
func TestBootClockSince(t *testing.T) {
	base := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	var off, up time.Duration
	c := &bootClock{read: func() (time.Time, time.Duration, bool) { return base.Add(off + up), up, true }}
	check := func(name string, start, want time.Time) {
		t.Helper()
		if got := c.since(start); !got.Equal(want) {
			t.Errorf("%s: since(%v) = %v, want %v", name, start, got, want)
		}
	}
	start := base.Add(time.Hour)
	if got := (&bootClock{read: func() (time.Time, time.Duration, bool) { return time.Time{}, 0, false }}).since(start); !got.IsZero() {
		t.Errorf("clocks unreadable = %v", got)
	}
	check("steady", start, start)
	check("older than the first read", base.Add(-time.Second), time.Time{})
	check("unreadable token", time.Time{}, time.Time{})
	up, off = 2*time.Hour, 8*time.Hour // set forward, or the computer slept
	check("after a forward step", start, start)
	up, off = 3*time.Hour, 7*time.Hour
	check("after a backward step", start, start.Add(-time.Hour))
	up, off = 4*time.Hour, 5*time.Hour
	check("after another", start, start.Add(-3*time.Hour))
}

func TestMonoClock(t *testing.T) {
	c := monoClock()
	now := time.Now().Add(time.Second)
	if got := c.since(now); !got.Equal(now) {
		t.Errorf("since(now) = %v, want %v", got, now)
	}
	if n := len(c.steps); n != 1 {
		t.Errorf("%d steps on a steady clock", n)
	}
}

// procStartWall reads this system's own token in its own unit: a process
// started now is dated now, one older than the first read is not dated.
func TestProcStartWall(t *testing.T) {
	if os.Getenv("TERMOTE_TEST_START_CHILD") != "" {
		io.Copy(io.Discard, os.Stdin)
		return
	}
	if !codexProcSupported {
		t.Skip("no process start time here")
	}
	if got := procStartWall("x"); !got.IsZero() {
		t.Errorf("bad token = %v", got)
	}
	start, ok := procStartTime(os.Getpid())
	if !ok {
		t.Fatal("no start time")
	}
	if got := procStartWall(start); !got.IsZero() {
		t.Errorf("process older than the first read = %v", got)
	}

	if runtime.GOOS == "darwin" {
		time.Sleep(1100 * time.Millisecond) // the token is cut to the second
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^TestProcStartWall$")
	cmd.Env = append(os.Environ(), "TERMOTE_TEST_START_CHILD=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	after := time.Now()
	t.Cleanup(func() { stdin.Close(); cmd.Wait() })
	if start, ok = procStartTime(cmd.Process.Pid); !ok {
		t.Fatal("no start time of the child")
	}
	const slack = 1100 * time.Millisecond // a second cut, or bootStepMin, plus a tick
	if got := procStartWall(start); got.Before(before.Add(-slack)) || got.After(after.Add(slack)) {
		t.Errorf("procStartWall = %v, started between %v and %v", got, before, after)
	}
}
