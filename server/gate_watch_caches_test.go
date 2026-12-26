package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGateCacheTeller(t *testing.T) {
	size := uint64(3 << 30)
	rows := []gateCacheRow{{Name: "npm", Size: &size}}
	asked := 0
	var said []string
	ready := make(chan struct{})
	c := &gateCacheTeller{
		measure: func(context.Context) []gateCacheRow { asked++; defer close(ready); return rows },
		say:     func(_ []gateCacheRow, text string) { said = append(said, text) },
	}
	now := time.Now()
	see := func(v gateVerdict, after time.Duration) {
		now = now.Add(after)
		c.update(t.Context(), gateResult{Verdict: v}, now)
	}
	see(gateClean, 0) // once may be chance
	see(gateHold, 0)  // no time to read a disk
	see(gateHold, 0)
	see(gateClean, 0)
	if c.came != nil {
		t.Fatal("measured too early")
	}
	see(gateClean, 0)
	<-ready
	gateUntil(t, "it is told", func() bool { see(gateClean, 0); return len(said) == 1 })
	see(gateClean, gateCachesAgain-time.Second)
	if c.came != nil || asked != 1 {
		t.Errorf("measured again too soon: %d", asked)
	}
	ready = make(chan struct{})
	see(gateClean, time.Second)
	<-ready
	if asked != 2 || said[0] != "Build caches take 3GB. See them: termote gate caches" {
		t.Errorf("asked %d, said %q", asked, said)
	}
}

func TestGateCachesText(t *testing.T) {
	size := uint64(1 << 30)
	for want, rows := range map[string][]gateCacheRow{
		"No cache of a known":  nil,
		"is not known":         {{Missing: gateMissSlow}},
		"take at least 1GB":    {{Size: &size}, {Missing: gateMissSlow}},
		"caches take at least": {{Size: &size, AtLeast: true}},
	} {
		if s := gateCachesText(rows); !strings.Contains(s, want) {
			t.Errorf("%q, want %q", s, want)
		}
	}
}

func TestGateWatchCaches(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir, "env GOMODCACHE": filepath.Join(x.dir, "none")})
	var sent []string
	n := newGateNotifier(t.Logf)
	n.send = func(_ context.Context, _, text string) error { sent = append(sent, text); return nil }
	for _, n := range []*gateNotifier{nil, n} {
		x.out.Reset()
		c := x.c.cacheTeller(n)
		rows := c.measure(t.Context())
		c.say(rows, gateCachesText(rows))
		x.wantText(x.out.String(), "Build caches take 1MB", "  go-build", "(go clean -cache)")
	}
	n.close()
	if len(sent) != 1 || strings.Contains(sent[0], dir) {
		t.Errorf("sent %q", sent)
	}
	x.noClean()
	// The watcher asks it at each reading, and says that it does.
	d, err := x.c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	w := testWatch(t, d, watchStandalone)
	w.caches = &gateCacheTeller{say: func([]gateCacheRow, string) {}, came: make(chan []gateCacheRow, 1)}
	w.caches.came <- nil
	if err := w.take(time.Now()); err != nil {
		t.Fatal(err)
	}
	defer w.release()
	w.publish(t.Context(), gateReading{}, nil, true, time.Now())
	if w.caches.came != nil {
		t.Error("the watcher did not ask")
	}
	o, _, ok := d.owner()
	if !ok || !o.Caches {
		t.Errorf("owner = %+v", o)
	}
	x.out.Reset()
	x.c.sayWatching(o, false, true)
	if s := x.out.String(); strings.Contains(s, "caches") {
		t.Errorf("said %q", s)
	}
	o.Caches = false
	x.c.sayWatching(o, false, true)
	x.wantText(x.out.String()+x.err.String(), "does not measure caches")
	wantExit(t, x.c.cmdGate([]string{"watch", "--detach", "--caches"}), 2, "needs --notify")
}

// With a command running a busy CPU does not hold the next one, but it still
// leaves no time to read the caches.
func TestGateWatchCachesNotWhileOverloaded(t *testing.T) {
	w := testWatch(t, testGateDir(t), watchStandalone)
	w.volumes = func(context.Context, gateConfig) volumeLooks {
		return volumeLooks{there: []gateVolume{{Label: "home", Total: 1 << 40, Free: 5 << 30, Counts: true}}}
	}
	asked := make(chan struct{}, 9)
	w.caches = &gateCacheTeller{say: func([]gateCacheRow, string) {},
		measure: func(context.Context) []gateCacheRow { asked <- struct{}{}; return nil }}
	var told []gateVerdict
	w.report = func(res gateResult, _ gateReading) { told = append(told, res.Verdict) }
	runs := []gateEntry{{State: gateRunning}}
	for range 3 {
		w.publish(t.Context(), gateReading{CPU: ptr(99.0)}, runs, true, time.Now())
	}
	if w.caches.came != nil {
		t.Error("measured while the CPU is overloaded")
	}
	if told[0] != gateClean {
		t.Errorf("reported %v", told)
	}
	for range 2 {
		w.publish(t.Context(), gateReading{CPU: ptr(9.0)}, runs, true, time.Now())
	}
	<-asked
}
