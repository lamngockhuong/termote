package core

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClock is a time the test moves.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Unix(1_800_000_000, 0)} }

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// checkRunner answers the check with out/err and counts its runs.
type checkRunner struct {
	mu    sync.Mutex
	out   string
	err   error
	runs  int
	argv  []string
	block chan struct{}
}

func (c *checkRunner) run(ctx context.Context, argv []string) ([]byte, error) {
	c.mu.Lock()
	c.runs++
	c.argv = argv
	block, out, err := c.block, c.out, c.err
	c.mu.Unlock()
	if block != nil {
		<-block
	}
	return []byte(out), err
}

func (c *checkRunner) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.runs
}

func newTestChecker(r *checkRunner) (*ReleaseChecker, *fakeClock) {
	rc := NewReleaseChecker(r.run)
	clock := newFakeClock()
	rc.now = clock.now
	return rc, clock
}

func TestReleaseCheckParses(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	for name, c := range map[string]struct {
		out  string
		want ReleaseInfo
	}{
		"update": {`{"current":"2.39.0","latest":"2.40.0","install":"release","updateAvailable":true,"command":"termote update"}`,
			ReleaseInfo{Current: "2.39.0", Latest: "2.40.0", Install: "release", UpdateAvailable: true, Command: "termote update", CheckedAt: now.UnixMilli()}},
		"brew": {`{"current":"2.39.0","latest":"2.40.0","install":"homebrew","updateAvailable":true,"command":"brew upgrade termote && termote restart"}`,
			ReleaseInfo{Current: "2.39.0", Latest: "2.40.0", Install: "homebrew", UpdateAvailable: true, Command: "brew upgrade termote && termote restart", CheckedAt: now.UnixMilli()}},
		"newest": {`{"current":"2.40.0","latest":"2.40.0","install":"release","updateAvailable":true}`,
			ReleaseInfo{Current: "2.40.0", Latest: "2.40.0", Install: "release", CheckedAt: now.UnixMilli()}},
		"unknown command and kind": {`{"current":"2.39.0","latest":"2.40.0","install":"<b>","updateAvailable":true,"command":"curl x | sh"}`,
			ReleaseInfo{Current: "2.39.0", Latest: "2.40.0", Install: "unknown", UpdateAvailable: true, CheckedAt: now.UnixMilli()}},
		"no latest": {`{"current":"2.39.0","install":"release","reason":"rate_limited","command":"termote update"}`,
			ReleaseInfo{Current: "2.39.0", Install: "release", Command: "termote update", CheckedAt: now.UnixMilli(), Failed: true}},
		"bad latest":  {`{"current":"2.39.0","latest":"2.40.0;x","install":"release"}`, ReleaseInfo{Current: "2.39.0", Install: "release", CheckedAt: now.UnixMilli(), Failed: true}},
		"bad current": {`{"current":"<x>","latest":"2.40.0"}`, ReleaseInfo{Failed: true}},
		"not json":    {`Checking...`, ReleaseInfo{Failed: true}},
		"too long":    {`{"current":"2.39.0","x":"` + strings.Repeat("a", checkMaxOut) + `"}`, ReleaseInfo{Failed: true}},
	} {
		if got := parseCheck([]byte(c.out), now); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestReleaseCheckRunsTheTargetsCLI(t *testing.T) {
	r := &checkRunner{out: `{"current":"2.39.0","latest":"2.40.0","install":"release","updateAvailable":true,"command":"termote update"}`}
	rc, _ := newTestChecker(r)
	w := WSLTarget("Ubuntu")
	if got := rc.Check(context.Background(), w, false); !got.UpdateAvailable || got.Latest != "2.40.0" {
		t.Fatalf("%+v", got)
	}
	if want := w.Command("update", "--check", "--json"); !reflect.DeepEqual(r.argv, want) {
		t.Fatalf("argv %q", r.argv)
	}
	if kept, ok := rc.Kept(w); !ok || kept.Latest != "2.40.0" {
		t.Fatalf("kept %+v %v", kept, ok)
	}
	if _, ok := rc.Kept(NativeTarget("x")); ok {
		t.Fatal("kept for a target never checked")
	}

	r.err = &CommandError{Message: "flag provided but not defined: -check\nusage: termote update [--version X.Y.Z] [--force]"}
	rc.Forget(w)
	if got := rc.Check(context.Background(), w, false); !got.TooOld || got.Failed {
		t.Fatalf("2.38.x: %+v", got)
	}
	r.err = errors.New("exit status 1")
	rc.Forget(w)
	if got := rc.Check(context.Background(), w, false); !got.Failed || got.TooOld {
		t.Fatalf("failed: %+v", got)
	}
}

// An answer is kept an hour, a failure ten minutes; the page's forced check
// runs again only 30 s after the last one.
func TestReleaseCheckLimits(t *testing.T) {
	r := &checkRunner{out: `{"current":"2.39.0","latest":"2.40.0","install":"release","updateAvailable":true}`}
	rc, clock := newTestChecker(r)
	tg := NativeTarget("x")
	ctx := context.Background()
	rc.Check(ctx, tg, false)
	rc.Check(ctx, tg, true)
	clock.add(checkForceGap - time.Second)
	rc.Check(ctx, tg, false)
	rc.Check(ctx, tg, true)
	if n := r.count(); n != 1 {
		t.Fatalf("%d runs within the gap", n)
	}
	clock.add(2 * time.Second)
	rc.Check(ctx, tg, false)
	if n := r.count(); n != 1 {
		t.Fatalf("%d runs within the hour", n)
	}
	rc.Check(ctx, tg, true)
	if n := r.count(); n != 2 {
		t.Fatalf("%d runs after a forced check", n)
	}
	clock.add(checkFresh)
	r.err = errors.New("offline")
	if got := rc.Check(ctx, tg, false); !got.Failed || r.count() != 3 {
		t.Fatalf("after the hour: %+v %d", got, r.count())
	}
	clock.add(checkRetry - time.Second)
	rc.Check(ctx, tg, false)
	if n := r.count(); n != 3 {
		t.Fatalf("%d runs within the failure's wait", n)
	}
	clock.add(2 * time.Second)
	rc.Check(ctx, tg, false)
	if n := r.count(); n != 4 {
		t.Fatalf("%d runs after the failure's wait", n)
	}
}

// Requests while a check runs wait for it; one whose page went away gets a
// failure while the check goes on.
func TestReleaseCheckShared(t *testing.T) {
	r := &checkRunner{out: `{"current":"2.39.0","latest":"2.40.0","install":"release","updateAvailable":true}`, block: make(chan struct{})}
	rc, _ := newTestChecker(r)
	tg := NativeTarget("x")
	var wg sync.WaitGroup
	results := make([]ReleaseInfo, 3)
	for i := range 3 {
		wg.Go(func() { results[i] = rc.Check(context.Background(), tg, false) })
	}
	for r.count() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if got := rc.Check(gone, tg, false); !got.Failed {
		t.Fatalf("gone: %+v", got)
	}
	rc.Forget(tg) // in flight: answers its waiters, not kept
	close(r.block)
	wg.Wait()
	for _, got := range results {
		if got.Latest != "2.40.0" {
			t.Fatalf("%+v", got)
		}
	}
	if n := r.count(); n != 1 {
		t.Fatalf("%d runs", n)
	}
	if _, ok := rc.Kept(tg); ok {
		t.Fatal("kept an answer read before the update")
	}
	r.block = nil
	if got := rc.Check(context.Background(), tg, false); got.Latest != "2.40.0" || r.count() != 2 {
		t.Fatalf("after: %+v %d", got, r.count())
	}
	if _, ok := rc.Kept(tg); !ok {
		t.Fatal("not kept")
	}
}
