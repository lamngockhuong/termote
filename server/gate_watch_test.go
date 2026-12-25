package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// testWatch is a watcher of the tests in this process: quick, and the machine
// is not busy.
func testWatch(t *testing.T, d gateDir, kind string) *gateWatch {
	t.Helper()
	w := newGateWatch(d, kind, "1.2.3", testSampler(""))
	w.settings = func() (gateConfig, error) { return defaultLimits(t), nil }
	w.volumes = func(context.Context, gateConfig) volumeLooks { return volumeLooks{} }
	w.every, w.poll, w.leave = 5*time.Millisecond, 2*time.Millisecond, 200*time.Millisecond
	w.agents = func() (bool, error) { return false, nil }
	w.logf = t.Logf
	return w
}

var defaultLimits = func() func(*testing.T) gateConfig {
	var once sync.Once
	var cfg gateConfig
	return func(t *testing.T) gateConfig {
		once.Do(func() { cfg = defaultGateConfig(t) })
		return cfg
	}
}()

func dirNames(d gateDir) string {
	files, _ := os.ReadDir(string(d))
	var out []string
	for _, f := range files {
		out = append(out, f.Name())
	}
	return strings.Join(out, " ")
}

func TestGateSharedReading(t *testing.T) {
	d := testGateDir(t)
	now := time.Now()
	put := func(v any) {
		t.Helper()
		if err := d.writeJSON(d.snapshot(), v); err != nil {
			t.Fatal(err)
		}
	}
	good := gateSnapshot{V: gateSnapshotVersion, Version: "1", Reading: gateReading{At: now, Scope: "native", CPU: ptr(7.0)}}
	if _, ok := d.shared("1", "native", now); ok {
		t.Error("a reading without a file")
	}
	put(good)
	if r, ok := d.shared("1", "native", now.Add(14*time.Second)); !ok || *r.CPU != 7 {
		t.Errorf("shared = %+v, %v", r, ok)
	}
	for name, ok := range map[string]bool{"old": second(d.shared("1", "native", now.Add(15*time.Second))), "future": second(d.shared("1", "native", now.Add(-time.Second))),
		"version": second(d.shared("2", "native", now)), "scope": second(d.shared("1", "wsl", now))} {
		if ok {
			t.Errorf("%s: used", name)
		}
	}
	missing := good
	missing.Reading.Missing = map[string]string{loadCPU: gateMissFirst}
	if good.Reading.whole() != true || missing.Reading.whole() {
		t.Error("whole")
	}
	good.V++
	put(good)
	if second(d.shared("1", "native", now)) {
		t.Error("another format is read")
	}
	for _, bad := range []string{"", "{", `{"v":"x"}`, strings.Repeat(" ", gateMaxFile+1)} {
		if err := os.WriteFile(d.snapshot(), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if second(d.shared("1", "native", now)) {
			t.Errorf("%.10q is read", bad)
		}
	}
	if d.writeJSON(d.snapshot(), func() {}) == nil || gateDir(filepath.Join(string(d), "gone")).writeJSON(d.snapshot(), 1) == nil {
		t.Error("nothing was written, and no error")
	}
	if err := os.Mkdir(filepath.Join(string(d), "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(string(d), "sub", "x"), nil, 0o600)
	if d.writeJSON(filepath.Join(string(d), "sub"), 1) == nil || strings.Contains(dirNames(d), ".part") {
		t.Errorf("a folder was replaced, or a part left: %s", dirNames(d))
	}
}

func second[T any](_ T, ok bool) bool { return ok }

// Ten minutes without a gate: the server's watcher writes and measures nothing.
func TestGateServerIdle(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchServer)
	measured := 0
	system := w.sampler.system
	w.sampler.system = func(s string, p cpuTimes) (systemStats, cpuTimes, sysErrors) { measured++; return system(s, p) }
	before := dirNames(d)
	now := time.Now()
	for range 120 {
		now = now.Add(5 * time.Second)
		w.beat(t.Context(), now)
	}
	if after := dirNames(d); after != before || measured != 0 {
		t.Errorf("idle: files %q -> %q, %d measurements", before, after, measured)
	}
	os.RemoveAll(string(d))
	w.beat(t.Context(), now)
	if isDir(string(d)) {
		t.Error("the directory was made for nothing")
	}
}

func TestGateServerWatchesWhileUsed(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchServer)
	k := testTicket(t, d, "go build")
	now := time.Now()
	if w.beat(t.Context(), now) != w.sampler.between || w.lock == nil {
		t.Fatal("a gate waits and nothing is measured")
	}
	w.beat(t.Context(), now)
	o, held, ok := d.owner()
	if !held || !ok || o.Kind != watchServer || o.PID != os.Getpid() || o.Version != "1.2.3" || o.Notify {
		t.Errorf("owner = %+v, %v, %v", o, held, ok)
	}
	if !second(d.shared("1.2.3", "", time.Now())) {
		t.Error("no snapshot")
	}
	k.close()
	w.beat(t.Context(), now.Add(59*time.Second))
	if w.lock == nil {
		t.Error("let go at once after the last gate")
	}
	os.Remove(d.snapshot())
	w.beat(t.Context(), now.Add(61*time.Second))
	if _, held, _ := d.owner(); held || w.lock != nil || fileExists(d.snapshot()) || fileExists(d.watchOwner()) {
		t.Errorf("still watching a minute after the last gate: %s", dirNames(d))
	}
}

// However many ask, the machine is measured once for all, and nothing is
// written for them.
func TestGateAsk(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchServer)
	w.every = time.Hour
	var measured atomic.Int32
	system := w.sampler.system
	w.sampler.system = func(s string, p cpuTimes) (systemStats, cpuTimes, sysErrors) { measured.Add(1); return system(s, p) }
	var clock atomic.Int32
	w.now = func() time.Time { clock.Add(1); return time.Now() }
	defer startGateWatch(t.Context(), w)()
	gateUntil(t, "it is idle", func() bool { return clock.Load() >= 2 }) // it wakes for a client
	if n := measured.Load(); n != 0 {
		t.Errorf("%d measurements for nobody", n)
	}
	if _, ok := w.ask(); ok {
		t.Error("an answer before any measurement")
	}
	gateUntil(t, "there is an answer", func() bool { _, ok := w.ask(); return ok })
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() {
			if _, ok := w.ask(); !ok {
				t.Error("no answer")
			}
		})
	}
	all.Wait()
	if n := measured.Load(); n != 2 {
		t.Errorf("%d samples for 20 clients, want the 2 of one measurement", n)
	}
	if fileExists(d.snapshot()) || stateLockHeld(d.watchLock()) {
		t.Error("written for a client that only looks")
	}
	w.mu.Lock()
	old := *w.latest
	old.At = old.At.Add(-gateSnapshotFresh)
	w.latest, w.asked = &old, time.Time{}
	w.mu.Unlock()
	if _, ok := w.ask(); ok {
		t.Error("an old reading was given")
	}
	// Nobody runs it: a second wake-up waits for nobody.
	still := testWatch(t, d, watchServer)
	still.ask()
	still.asked = time.Time{}
	still.ask()
}

// A disk that does not answer does not hold up the server's end.
func TestGateWatchStopWaitsNoLonger(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchStandalone)
	stuck, inside := make(chan struct{}), make(chan struct{}, 1)
	w.settings = func() (gateConfig, error) { inside <- struct{}{}; <-stuck; return gateConfig{}, nil }
	stop := startGateWatch(t.Context(), w)
	<-inside
	began := time.Now()
	stop()
	if took := time.Since(began); took < gateWatchStop || took > 10*gateWatchStop {
		t.Errorf("stop took %v", took)
	}
	close(stuck)
	gateUntil(t, "the lock is free", func() bool { return !stateLockHeld(d.watchLock()) })
}

// The whole server watches while a gate is there and lets go when it ends.
func TestGateRunServerWatches(t *testing.T) {
	c := watchCLI(newGateHome(t))
	d, _ := c.makeGateDir()
	k := testTicket(t, d, "go build")
	defer k.close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ended := make(chan error, 1)
	cfg := serveConfig{PWADir: t.TempDir(), NoAuth: true, GateWatch: c.serverGateWatch}
	go func() { ended <- runServer(ctx, cfg, &fakeMux{}, ln) }()
	gateUntil(t, "the server owns the watching", func() bool { o, _, ok := d.owner(); return ok && o.Kind == watchServer })
	stop()
	if err := <-ended; err != nil || stateLockHeld(d.watchLock()) {
		t.Errorf("server = %v", err)
	}
}

func TestGateWatchIdleExit(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchStandalone)
	w.idleExit = 30 * time.Minute
	looks, agent, unknown := 0, true, error(nil)
	w.agents = func() (bool, error) { looks++; return agent, unknown }
	now := time.Now()
	w.lastBusy = now
	pass := func(d time.Duration) bool {
		for end := now.Add(d); now.Before(end); {
			now = now.Add(5 * time.Second)
			if w.idle(t.Context(), now) {
				return true
			}
		}
		return false
	}
	if pass(2 * time.Hour) {
		t.Error("ended beside an agent")
	}
	if looks > 2*3600/30+1 {
		t.Errorf("looked %d times for agents in two hours", looks)
	}
	agent, unknown = false, errors.New("no list")
	if pass(2 * time.Hour) {
		t.Error("ended without knowing whether an agent runs")
	}
	unknown = nil
	if pass(29*time.Minute) || !pass(2*time.Minute) {
		t.Error("did not end after half an hour without anybody")
	}
	w.idleExit = 0
	if w.idle(t.Context(), now.Add(100*time.Hour)) {
		t.Error("0 is not never")
	}
	w.idleExit, w.lastBusy = 20*time.Millisecond, time.Time{}
	if err := w.run(t.Context()); !errors.Is(err, errWatchIdle) || stateLockHeld(d.watchLock()) {
		t.Errorf("run = %v", err)
	}
}

// The server and a watcher of one's own take turns: at any moment one writes,
// and it is the one named as the owner.
func TestGateWatchTurns(t *testing.T) {
	h := newGateHome(t)
	c := watchCLI(h)
	d, _ := c.makeGateDir()
	k := testTicket(t, d, "go build")
	defer k.close()
	var writing atomic.Int32
	alone := func(w *gateWatch) {
		w.report = func(gateResult, gateReading) {
			if writing.Add(1) != 1 {
				t.Error("two watchers write at once")
			}
			if o, _, ok := d.owner(); !ok || o.ID != w.id {
				t.Errorf("%s writes while %+v owns", w.kind, o)
			}
			time.Sleep(time.Millisecond)
			writing.Add(-1)
		}
	}
	server := testWatch(t, d, watchServer)
	var passes atomic.Int32 // of the server, one for each look at the lock
	server.now = func() time.Time { passes.Add(1); return time.Now() }
	alone(server)
	stop := startGateWatch(t.Context(), server)
	defer stop()
	owns := func(kind string) func() bool {
		return func() bool { o, _, ok := d.owner(); return ok && o.Kind == kind && fileExists(d.snapshot()) }
	}
	for range 3 {
		gateUntil(t, "the server watches", owns(watchServer))
		// --stop leaves the server alone.
		if err := c.stopGateWatch(); err != nil || !owns(watchServer)() {
			t.Fatalf("stop beside the server = %v", err)
		}
		own := testWatch(t, d, watchStandalone)
		alone(own)
		if other, err := c.takeGateWatch(t.Context(), own); other != nil || err != nil {
			t.Fatalf("handover = %+v, %v", other, err)
		}
		ended := make(chan error, 1)
		go func() { ended <- own.run(context.Background()) }()
		gateUntil(t, "the other one watches", owns(watchStandalone))
		// The server's leave ends, and it looks at the lock again.
		before, leave := passes.Load(), time.Now().Add(server.leave)
		gateUntil(t, "the server looks again", func() bool {
			if time.Now().Before(leave) {
				before = passes.Load()
			}
			return passes.Load() > before+4
		})
		if !owns(watchStandalone)() {
			t.Error("the server took the lock back")
		}
		o, _, _ := d.owner()
		if err := d.askToGo(o.ID); err != nil {
			t.Fatal(err)
		}
		if err := <-ended; !errors.Is(err, errWatchAsked) {
			t.Errorf("ended = %v", err)
		}
	}
	if fileExists(d.watchAsk()) {
		t.Error("a request is left")
	}
	stop()
	if stateLockHeld(d.watchLock()) || fileExists(d.watchOwner()) {
		t.Error("the stopped server still owns")
	}
}

// The server asks a watcher of another version to go, and leaves one of its
// own version alone.
func TestGateServerReplacesOldWatcher(t *testing.T) {
	d := testGateDir(t)
	k := testTicket(t, d, "go build")
	defer k.close()
	server := testWatch(t, d, watchServer)
	own := testWatch(t, d, watchStandalone)
	for _, version := range []string{"1.2.3", "1.3.0"} { // its own, and newer
		own.version = version
		if err := own.take(time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := server.take(time.Now()); err == nil || own.askedToGo() {
			t.Errorf("%s: take = %v, or it was asked to go", version, err)
		}
		own.release()
	}
	own.version = "1.0.0"
	if err := own.take(time.Now()); err != nil {
		t.Fatal(err)
	}
	if server.take(time.Now()) == nil || !own.askedToGo() || own.askedToGo() {
		t.Error("an old watcher is not asked to go once")
	}
	own.release()
	own.release()
	if err := server.take(time.Now()); err != nil || server.take(time.Now()) != nil {
		t.Errorf("take = %v", err)
	}
	server.release()
}

func TestGateWatchFailuresSaidOnce(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchStandalone)
	var said []string
	w.logf = func(f string, a ...any) { said = append(said, fmt.Sprintf(f, a...)) }
	bad := errors.New("no space")
	w.note("snapshot", bad)
	w.note("snapshot", bad)
	w.note("snapshot", nil)
	w.note("snapshot", bad)
	if len(said) != 2 || !strings.Contains(said[0], "snapshot: no space") {
		t.Errorf("said %q", said)
	}
}

func TestGateServerWatcherReadsTheSampler(t *testing.T) {
	c := watchCLI(newGateHome(t))
	s := newSystemSampler("native", func(string, cpuTimes) (systemStats, cpuTimes, sysErrors) {
		return systemStats{CPU: &cpuStats{Percent: 41}}, cpuTimes{}, sysErrors{sysMemory: errors.New("no")}
	})
	w := c.serverGateWatch(s)
	if cfg, err := w.settings(); w.kind != watchServer || w.version != c.version || err != nil || cfg.Slots != 2 || len(w.volumes(t.Context(), gateConfig{}).there) == 0 {
		t.Errorf("watcher = %+v", w)
	}
	first := w.sampler.sample(t.Context())
	if r, _ := w.sampler.since(t.Context(), first); r.CPU != nil || r.Missing[loadCPU] != gateMissFirst || r.Missing[loadMemory] != gateMissFirst {
		t.Errorf("before the first sample: %+v", r)
	}
	s.tick()
	s.now = func() time.Time { return time.Now().Add(systemStale + time.Second) }
	if r, _ := w.sampler.since(t.Context(), first); r.CPU != nil || r.Missing[loadCPU] != gateMissSlow || r.Missing[loadMemory] != gateMissSlow {
		t.Errorf("a sampler that hangs: %+v", r)
	}
	s.now = time.Now
	if r, _ := w.sampler.since(t.Context(), first); *r.CPU != 41 || r.Scope != "native" || r.Missing[loadMemory] != gateMissFailed {
		t.Errorf("reading = %+v", r)
	}
	// The whole server makes it, and only when it is given one.
	cfg := webhookConfigFor(t)
	made := 0
	cfg.GateWatch = func(s *systemSampler) *gateWatch { made++; return c.serverGateWatch(s) }
	if _, _, _, err := buildServer(cfg, &fakeMux{}); err != nil || made != 1 {
		t.Errorf("%d watchers, %v", made, err)
	}
}

// A watcher's reading of a machine with room is enough; one of a busy machine
// may show the command that has just ended, so the gate looks for itself.
func TestGateRunSharedReading(t *testing.T) {
	for _, x := range []struct {
		name        string
		shared, own gateReading
		age         time.Duration
		runs        bool
	}{
		{"a number that was not read is not low", gateReading{CPU: ptr(1.0), Missing: map[string]string{loadMemory: gateMissSlow}}, gateReading{Memory: ptr(99.0)}, 0, false},
		{"what this system never gives is no reason", gateReading{Memory: ptr(10.0), Missing: map[string]string{"psi": gateMissUnsupported}}, gateReading{Memory: ptr(99.0)}, 0, true},
		{"a busy disk", gateReading{Memory: ptr(1.0), Disks: []gateDiskActivity{{Name: "sda", Busy: ptr(100.0)}}}, gateReading{}, 0, true},
		{"room is believed", gateReading{Memory: ptr(10.0)}, gateReading{Memory: ptr(99.0)}, 0, true},
		{"not for long after the queue", gateReading{Memory: ptr(10.0)}, gateReading{Memory: ptr(99.0)}, 6 * time.Second, false},
		{"load is not", gateReading{CPU: ptr(99.0)}, gateReading{}, 0, true},
		{"nor what would only lower the priority", gateReading{CPU: ptr(90.0)}, gateReading{}, 0, true},
		{"load that is there", gateReading{Memory: ptr(99.0)}, gateReading{Memory: ptr(98.0)}, 0, false},
	} {
		wait := "20ms"
		if x.runs {
			wait = "5m" // as long as a busy machine needs
		}
		r := newGateRunTest(t, newGateHome(t), map[string]string{"maxWait": wait}).end(0)
		r.see(x.own)
		r.vols = []gateVolume{{Label: "home", Total: 100, Free: 90, Counts: true, Disks: []string{"sda"}}}
		r.loadWaits = []time.Duration{time.Minute} // nothing that has to run may wait
		x.shared.At = time.Now().Add(-x.age)
		r.shared = func() (gateReading, bool) { return x.shared, true }
		began := time.Now()
		_, err := r.run()
		if took := time.Since(began); took > 30*time.Second {
			t.Errorf("%s: took %v: it went back to the older reading", x.name, took)
		}
		if ran := err == nil && len(r.specs) == 1; ran != x.runs || ran && (r.specs[0].low || r.said.String() != "") {
			t.Errorf("%s: ran %v, %v, %s", x.name, ran, err, r.said)
		}
	}
	r := newGateRunTest(t, newGateHome(t), nil)
	d, _ := r.c.makeGateDir()
	if err := d.writeJSON(d.snapshot(), gateSnapshot{V: gateSnapshotVersion, Version: r.c.version, Reading: gateReading{At: time.Now(), Scope: newGateSampler().scope}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.shared(); !ok {
		t.Error("a new gate does not read the watcher's file")
	}
}

func TestGatePartsSwept(t *testing.T) {
	d := testGateDir(t)
	old := time.Now().Add(-2 * time.Minute)
	for name, age := range map[string]time.Time{".snapshot.json-0011223344556677.part": old, ".watch.json-0011223344556677.part": time.Now(), ".other.part": old} {
		p := filepath.Join(string(d), name)
		writeFile(t, p, "")
		_ = os.Chtimes(p, age, age)
	}
	w := testWatch(t, d, watchStandalone)
	if err := w.take(time.Now()); err != nil {
		t.Fatal(err)
	}
	w.release()
	if s := dirNames(d); strings.Contains(s, ".snapshot") || !strings.Contains(s, ".watch.json-") || !strings.Contains(s, ".other.part") {
		t.Errorf("left: %s", s)
	}
}

// A watcher that cannot say who it is could not be asked to go, so it is none;
// what one that was killed wrote down is not taken for it.
func TestGateWatchNeedsAName(t *testing.T) {
	d := testGateDir(t)
	if err := d.writeJSON(d.watchOwner(), gateOwner{ID: newGateID(), Kind: watchStandalone, PID: 1, Start: 1}); err != nil {
		t.Fatal(err)
	}
	old := gateRename
	defer func() { gateRename = old }()
	gateRename = func(from, to string) error {
		if filepath.Base(to) == "watch.json" {
			return errors.New("no space")
		}
		return old(from, to)
	}
	w := testWatch(t, d, watchServer)
	var said []string
	w.logf = func(f string, a ...any) { said = append(said, fmt.Sprintf(f, a...)) }
	k := testTicket(t, d, "go build")
	defer k.close()
	for range 3 {
		w.beat(t.Context(), time.Now())
	}
	if w.lock != nil || stateLockHeld(d.watchLock()) || fileExists(d.watchOwner()) || fileExists(d.snapshot()) {
		t.Errorf("a watcher without a name: %s", dirNames(d))
	}
	if len(said) != 1 || !strings.Contains(said[0], "no space") {
		t.Errorf("said %q", said)
	}
	gateRename = old
	w.beat(t.Context(), time.Now())
	defer w.release()
	if o, _, ok := d.owner(); !ok || o.Start == 0 || o.PID != os.Getpid() {
		t.Errorf("owner = %+v, %v", o, ok)
	}
}

// A queue that cannot be read is not an empty one: a watcher does not end for
// it. A reading cut short is none.
func TestGateWatchUnreadable(t *testing.T) {
	d := testGateDir(t)
	k := testTicket(t, d, "go build")
	defer k.close()
	if err := os.WriteFile(d.entryJSON(k.entry.ID), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := testWatch(t, d, watchStandalone)
	now := time.Now()
	w.beat(t.Context(), now)
	if !w.lastBusy.Equal(now) {
		t.Error("a record that cannot be read is nobody's")
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	w.beat(ctx, now)
	if w.latest != nil || fileExists(d.snapshot()) {
		t.Error("a reading that was cut short is shared")
	}
	w.release()
	file := filepath.Join(t.TempDir(), "file")
	writeFile(t, file, "")
	bad := testWatch(t, gateDir(file), watchStandalone)
	bad.beat(t.Context(), now)
	// Windows says there is no such path, so an empty queue.
	unread := runtime.GOOS == "windows" || bad.lastBusy.Equal(now) && bad.failed["queue"]
	if !unread || !bad.failed["lock"] {
		t.Errorf("a directory that cannot be read: %v", bad.failed)
	}
}
