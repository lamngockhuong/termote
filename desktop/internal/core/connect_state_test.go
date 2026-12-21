package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func newTestConnectState() (*ConnectState, *[]string) {
	s := NewConnectState()
	at := time.Unix(1000, 0)
	s.now = func() time.Time {
		at = at.Add(100 * time.Millisecond)
		return at
	}
	var lines []string
	s.logf = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	return s, &lines
}

func TestConnectStateZeroIsWaiting(t *testing.T) {
	s, _ := newTestConnectState()
	c := s.Snapshot()
	if c.Step() != ConnectWaiting || c.Over() || c.Fail != "" {
		t.Fatalf("%+v", c)
	}
	// Steps of no connection change nothing.
	s.Linked(0, "1.0.0")
	s.Finish(0, errors.New("x"))
	if c := s.Snapshot(); c.Step() != ConnectWaiting {
		t.Fatalf("%+v", c)
	}
}

func TestConnectStateSteps(t *testing.T) {
	s, lines := newTestConnectState()
	seq := s.Begin("wsl:Ubuntu", true)
	if !s.Current(seq) || s.Snapshot().Step() != ConnectWaiting {
		t.Fatalf("%+v", s.Snapshot())
	}
	s.WSLUp(seq)
	if c := s.Snapshot(); c.Step() != ConnectWSL {
		t.Fatalf("%+v", c)
	}
	s.Linked(seq, "2.50.0")
	s.Healthy(seq, "2.50.1", "tmux", "ok")
	c := s.Snapshot()
	if c.Step() != ConnectHealth || c.Version != "2.50.1" || c.Backend != "tmux" || c.Health != "ok" {
		t.Fatalf("%+v", c)
	}
	s.Finish(seq, nil)
	if c := s.Snapshot(); c.Step() != ConnectDone || !c.Over() {
		t.Fatalf("%+v", c)
	}
	// Once over, nothing changes it.
	s.Finish(seq, errors.New("late"))
	if c := s.Snapshot(); c.Step() != ConnectDone {
		t.Fatalf("%+v", c)
	}
	want := []string{"step=waiting", "step=wsl", "step=link", "step=health", "step=done"}
	if len(*lines) != len(want) {
		t.Fatalf("lines %q", *lines)
	}
	for i, w := range want {
		if l := (*lines)[i]; !strings.HasPrefix(l, "startup: "+w+" ") || !strings.Contains(l, "wsl=true") || !strings.Contains(l, " at=") {
			t.Fatalf("line %d %q", i, l)
		}
	}
	if !strings.Contains((*lines)[4], "ms=400 ") || !strings.Contains((*lines)[4], "version=2.50.1 backend=tmux") {
		t.Fatalf("done line %q", (*lines)[4])
	}
}

func TestConnectStateDropsAnOlderConnection(t *testing.T) {
	s, _ := newTestConnectState()
	old := s.Begin("wsl:Ubuntu", true)
	cur := s.Begin("local", false)
	if s.Current(old) || !s.Current(cur) {
		t.Fatal("current")
	}
	s.WSLUp(old)
	s.Linked(old, "1.0.0")
	s.Finish(old, &LinkError{NotRunning: true})
	c := s.Snapshot()
	if c.Seq != cur || c.TargetID != "local" || c.Step() != ConnectWaiting || c.Version != "" {
		t.Fatalf("%+v", c)
	}
	// A local target has no WSL step, even when the link greeted.
	s.WSLUp(cur)
	s.Linked(cur, "1.0.0")
	if c := s.Snapshot(); !c.WSLAt.IsZero() || c.Step() != ConnectLink {
		t.Fatalf("%+v", c)
	}
}

func TestConnectStateLinkedMeansWSLUp(t *testing.T) {
	s, _ := newTestConnectState()
	seq := s.Begin("wsl:Ubuntu", true)
	s.Linked(seq, "<script>")
	c := s.Snapshot()
	if c.WSLAt.IsZero() || c.Version != "" {
		t.Fatalf("%+v", c)
	}
	s.Healthy(seq, "", "<b>", "ok ok")
	if c := s.Snapshot(); c.Backend != "" || c.Health != "" {
		t.Fatalf("%+v", c)
	}
}

func TestFailKind(t *testing.T) {
	for want, err := range map[string]error{
		FailMissing:    &LinkError{Missing: true},
		FailOld:        &LinkError{Old: true, Version: "2.0.0"},
		FailNotRunning: fmt.Errorf("wrapped: %w", &LinkError{NotRunning: true}),
		FailTimeout:    &LinkError{Timeout: true},
		FailOther:      errors.New("no target"),
	} {
		if got := FailKind(err); got != want {
			t.Errorf("%v: %s, want %s", err, got, want)
		}
	}
	s, lines := newTestConnectState()
	seq := s.Begin("local", false)
	s.Finish(seq, &LinkError{NotRunning: true, Message: "secret stderr"})
	last := (*lines)[len(*lines)-1]
	if !strings.Contains(last, "step=failed") || !strings.Contains(last, "fail=not_running") || strings.Contains(last, "secret") {
		t.Fatalf("%q", last)
	}
}

func TestCleanVersion(t *testing.T) {
	for v, ok := range map[string]bool{
		"2.50.0": true, "2.50.0-rc.1": true, "10.0.12-dev": true,
		"": false, "2.50": false, "v2.50.0": false, "2.50.0 x": false, "<b>1.0.0</b>": false,
		"1.0.0-" + strings.Repeat("a", 64): false,
	} {
		if got := CleanVersion(v); (got != "") != ok {
			t.Errorf("%q: %q", v, got)
		}
	}
}

// A failed connection's step is failed; a second greeting changes nothing.
func TestConnectStateFailedAndLinkedOnce(t *testing.T) {
	s, _ := newTestConnectState()
	seq := s.Begin("local", false)
	s.Linked(seq, "2.50.0")
	first := s.Snapshot().LinkAt
	s.Linked(seq, "2.60.0")
	if c := s.Snapshot(); c.LinkAt != first || c.Version != "2.50.0" {
		t.Fatalf("%+v", c)
	}
	s.Finish(seq, errors.New("x"))
	if c := s.Snapshot(); c.Step() != ConnectFailed || !c.Over() || c.Fail != FailOther {
		t.Fatalf("%+v", c)
	}
}
