package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func historyOf(t *testing.T, d gateDir) []gateHistoryRow {
	t.Helper()
	rows, err := d.history(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func oneRow(t *testing.T, d gateDir) gateHistoryRow {
	t.Helper()
	rows := historyOf(t, d)
	if len(rows) != 1 {
		t.Fatalf("%d lines, want 1: %+v", len(rows), rows)
	}
	return rows[0]
}

func testRow(name string) gateHistoryRow {
	return gateHistoryRow{V: gateHistoryVersion, At: time.Now(), Name: name, Outcome: gateRan, Slots: new(2)}
}

func TestGateHistoryNames(t *testing.T) {
	for argv, want := range map[string]string{
		"go build":                   "go build",
		"/usr/bin/pnpm test":         "pnpm test",
		"pnpm secret-script":         "pnpm",
		"GO.exe TEST":                "go",
		"pytest /srv/secret":         "pytest",
		"./deploy-acme-prod.sh":      gateUnnamed,
		"/home/acme/bin/acme-build":  gateUnnamed,
		"PASSWORD=x make":            gateUnnamed,
		"":                           gateUnnamed,
		"sh -c secret":               "sh",
		"C:\\acme\\gradlew.bat test": "gradlew test",
	} {
		if got := gateKnownName(gateAutoLabel(strings.Fields(argv))); got != want {
			t.Errorf("%q = %q, want %q", argv, got, want)
		}
	}
	for _, name := range append([]string{checkSlotLabel, gateUnnamed, "go vet"}, gateHistoryTools...) {
		if got := gateKnownName(name); got != name {
			t.Errorf("%q is read back as %q", name, got)
		}
	}
}

// Each way a command ends leaves one line that says which.
func TestGateHistoryOutcomes(t *testing.T) {
	memory := gateReading{Memory: ptr(99.0)}
	full := []gateVolume{{Label: "workdir", Total: 100 << 30, Free: 1 << 20, Counts: true}}
	hold := func(t *testing.T, r *gateRunTest) {
		d, _ := r.c.makeGateDir()
		for range 2 {
			k := testTicket(t, d, "other")
			mustTake(t, k, 2, true)
			t.Cleanup(k.close)
		}
	}
	for name, x := range map[string]struct {
		flags            map[string]string
		do               func(*testing.T, *gateRunTest)
		outcome, blocked string
		over             bool
	}{
		"ran":           {nil, func(_ *testing.T, r *gateRunTest) { r.end(0) }, gateRan, "", false},
		"exit 75":       {nil, func(_ *testing.T, r *gateRunTest) { r.end(75) }, gateRan, "", false},
		"no slot":       {map[string]string{"maxWait": "20ms"}, hold, gateNotStarted, gateBlockedSlot, false},
		"no wait":       {map[string]string{"maxWait": "0"}, hold, gateNotStarted, gateBlockedSlot, false},
		"load":          {map[string]string{"maxWait": "200ms"}, func(_ *testing.T, r *gateRunTest) { r.see(memory) }, gateNotStarted, gateBlockedLoad, false},
		"space":         {nil, func(_ *testing.T, r *gateRunTest) { r.vols = full }, gateNotStarted, gateBlockedSpace, false},
		"anyway":        {map[string]string{"maxWait": "20ms", "runAnyway": "true"}, func(t *testing.T, r *gateRunTest) { hold(t, r); r.end(0) }, gateRan, "", true},
		"did not start": {nil, func(_ *testing.T, r *gateRunTest) { r.start = noStart(os.ErrNotExist) }, gateNotStarted, gateBlockedStart, false},
		"start canceled": {nil, func(_ *testing.T, r *gateRunTest) {
			r.start = func(context.Context, gateSpec) (gateChild, error) {
				r.signals.take(syscall.SIGINT)
				return nil, context.Canceled
			}
		}, gateInterrupted, "", false},
		"interrupted": {nil, func(t *testing.T, r *gateRunTest) {
			hold(t, r)
			time.AfterFunc(20*time.Millisecond, func() { r.signals.take(syscall.SIGINT) })
		}, gateInterrupted, "", false},
		"interrupted while it runs": {nil, func(_ *testing.T, r *gateRunTest) {
			start := r.start
			r.start = func(ctx context.Context, s gateSpec) (gateChild, error) {
				time.AfterFunc(10*time.Millisecond, func() { r.signals.take(syscall.SIGINT); r.end(130) })
				return start(ctx, s)
			}
		}, gateRan, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newGateRunTest(t, newGateHome(t), x.flags)
			x.do(t, r)
			_, _ = r.run()
			row := oneRow(t, r.h.gates())
			if row.Outcome != x.outcome || row.Blocked != x.blocked || row.Over != x.over || row.Name != "go build" {
				t.Errorf("line = %+v", row)
			}
			if (row.RunMs != nil) != (x.outcome == gateRan) {
				t.Errorf("runMs = %v", row.RunMs)
			}
			if admitted := row.Admitted != nil; admitted != (x.outcome == gateRan && !x.over || x.blocked == gateBlockedStart || name == "start canceled") {
				t.Errorf("admitted = %v", row.Admitted)
			}
			if h := gateHardware(); row.CPUs == nil || *row.CPUs != h.cpus || row.Memory == nil || *row.Memory != h.memory {
				t.Errorf("hardware = %v, %v", row.CPUs, row.Memory)
			}
			switch x.blocked {
			case gateBlockedLoad:
				if row.LoadWaitMs[loadMemory] < 10 || row.SlotWaitMs > row.LoadWaitMs[loadMemory] {
					t.Errorf("waits = %+v", row)
				}
			case gateBlockedSlot:
				if row.Slots == nil || *row.Slots != 2 || name == "no slot" && row.SlotWaitMs < 10 {
					t.Errorf("waits = %+v", row)
				}
			}
		})
	}
}

func noStart(err error) func(context.Context, gateSpec) (gateChild, error) {
	return func(context.Context, gateSpec) (gateChild, error) { return nil, err }
}

// A slot given back for the machine's load is not one the command got.
func TestGateHistorySlotGivenBack(t *testing.T) {
	r := newGateRunTest(t, newGateHome(t), map[string]string{"maxWait": "60ms"}).end(0)
	r.fresh = 0 // measured again once it has the slot
	looks := 0
	r.volumes = func(context.Context) []gateVolume {
		if looks++; looks == 2 {
			r.see(gateReading{Memory: ptr(99.0)})
		}
		return nil
	}
	_, _ = r.run()
	if row := oneRow(t, r.h.gates()); row.Outcome != gateNotStarted || row.Blocked != gateBlockedLoad || row.Admitted != nil || row.Slots == nil {
		t.Errorf("line = %+v", row)
	}
}

// Too late right before the start: what it waited for most was in the way.
func TestGateHistoryLate(t *testing.T) {
	for _, x := range []struct {
		slot, load int64 // seconds
		want       string
	}{{2, 1, gateBlockedSlot}, {1, 2, gateBlockedLoad}, {0, 0, gateBlockedTime}, {1, 1, gateBlockedTime}} {
		k := newTallyTest(gateConfig{})
		k.note(func(r *gateHistoryRow) {
			r.SlotWaitMs, r.LoadWaitMs = x.slot*1000, map[string]int64{loadCPU: x.load * 1000}
		})
		k.since = time.Now()
		if x.slot == x.load {
			k.rest = 1500 // measuring took the longest
		}
		k.late()
		if row := k.end(); row.Outcome != gateNotStarted || row.Blocked != x.want {
			t.Errorf("%+v = %+v", x, row)
		}
	}
}

// What a watcher leaves while a command runs reaches its line.
func TestGateHistorySamplesTheWatcher(t *testing.T) {
	old := gateTallyEvery
	gateTallyEvery = time.Millisecond
	defer func() { gateTallyEvery = old }()
	r := newGateRunTest(t, newGateHome(t), nil)
	done := make(chan struct{})
	go func() { defer close(done); _, _ = r.run() }()
	d := r.h.gates()
	gateUntil(t, "the command runs", func() bool {
		r.tally.mu.Lock()
		defer r.tally.mu.Unlock()
		return r.tally.phase == tallyRun
	})
	s := gateSnapshot{V: gateSnapshotVersion, Version: r.c.version, Commands: &gateCommandCount{time.Now(), 1, 1},
		Reading: gateReading{At: time.Now(), Scope: newGateSampler().scope, Memory: ptr(42.0)}}
	if err := d.writeJSON(d.snapshot(), s); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "it is counted", func() bool {
		r.tally.mu.Lock()
		defer r.tally.mu.Unlock()
		return r.tally.row.Running != nil
	})
	r.end(0)
	<-done
	if row := oneRow(t, d); *row.Running != (gateRunSamples{N: 1, Alone: 1, MemoryMax: 42}) {
		t.Errorf("running = %+v", row.Running)
	}
}

// The time asking for the queue's lock takes is a wait for a slot too.
func TestGateHistoryCountsTheQueue(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	d, _ := c.makeGateDir()
	f, err := tryStateLock(filepath.Join(string(d), "admit.lock"))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, func() { closeGateLock(f) })
	r := newGateRunTest(t, h, nil).end(0)
	if _, err := r.run(); err != nil {
		t.Fatal(err)
	}
	if row := oneRow(t, d); row.SlotWaitMs < 250 {
		t.Errorf("waited %d ms", row.SlotWaitMs)
	}
}

func TestGateHistoryLimitChanged(t *testing.T) {
	r := newGateHistoryRow("go")
	r.limit(2)
	r.limit(2)
	if r.LimitChanged {
		t.Error("the same limit is a change")
	}
	r.limit(3)
	r.limit(2)
	if !r.LimitChanged || *r.Slots != 2 {
		t.Errorf("line = %+v", r)
	}
}

// tallyTest is a gate's tally whose watcher says what the test wants.
type tallyTest struct {
	*gateTally
	s gateSnapshot
}

func newTallyTest(cfg gateConfig) *tallyTest {
	x := &tallyTest{}
	x.gateTally = &gateTally{cfg: cfg, stop: make(chan struct{}), since: time.Now(), snap: func() (gateSnapshot, bool) { return x.s, true }}
	return x
}

// see shows a reading made while running commands held a slot each, nil when the
// queue could not be read.
func (x *tallyTest) see(r gateReading, running *int) {
	if running == nil {
		x.seeCount(r, nil)
		return
	}
	x.seeCount(r, &gateCommandCount{time.Now(), *running, *running})
}

func (x *tallyTest) seeCount(r gateReading, n *gateCommandCount) {
	// A clock may stand still between two readings made at once, as on Windows.
	for r.At = time.Now(); !r.At.After(x.lastAt); r.At = time.Now() {
		time.Sleep(time.Millisecond)
	}
	if r.Memory == nil {
		r.Memory = ptr(40.0)
	}
	x.s = gateSnapshot{Reading: r, Commands: n}
	x.sample()
	x.sample() // once only
}

func TestGateHistorySamples(t *testing.T) {
	x := newTallyTest(defaultGateConfig(t))
	x.volumes([]gateVolume{{Label: "workdir", Disks: []string{"sda"}, Total: 100, Free: 0, Counts: true},
		{Label: gateVolumeExtra, Disks: []string{"sdb"}, AtLeast: 1, Counts: true}})
	x.volumes(nil)
	busy := func(disk string) gateReading {
		return gateReading{Disks: []gateDiskActivity{{Name: disk, Busy: ptr(100.0)}}}
	}
	x.see(gateReading{}, new(1)) // no phase yet
	x.on(loadDisk)
	x.see(gateReading{}, new(1)) // a wait for the machine is not one for a slot
	x.on(tallySlot)
	x.see(gateReading{}, new(2)) // go, although the disk is full
	x.see(busy("sda"), new(2))
	x.see(busy("sdb"), new(2)) // only the project names that disk
	x.see(gateReading{CPU: ptr(90.0), Memory: ptr(61.04)}, new(2))
	x.see(gateReading{Missing: map[string]string{loadCPU: gateMissFailed}}, new(2))
	old := x.s
	x.note(func(r *gateHistoryRow) { r.limit(2) })
	x.began(false, ptr(33.33))
	x.s = old
	x.s.Reading.At, x.s.Reading.Missing = x.since.Add(-time.Millisecond), nil
	x.lastAt = time.Time{} // not left out for being older than the last one
	x.sample()             // measured before it ran
	x.see(gateReading{}, new(1))
	x.see(gateReading{Memory: ptr(95.0)}, new(1))
	x.see(gateReading{Memory: ptr(95.0)}, new(2))
	x.see(gateReading{PSI: &gatePSI{Memory: ptr(50.0)}}, new(3))
	x.see(gateReading{CPU: ptr(100.0)}, new(2))
	x.see(gateReading{}, nil)                                                          // the queue could not be read
	x.seeCount(gateReading{}, &gateCommandCount{x.since.Add(-time.Millisecond), 0, 0}) // counted before it ran
	x.seeCount(gateReading{Memory: ptr(95.0)}, &gateCommandCount{time.Now(), 2, 1})    // one runs without a slot
	row := x.end()
	x.see(gateReading{}, new(2)) // over
	if want := (gateWaitSamples{N: 4, Go: 2, MemoryMax: 61}); row.Waiting == nil || *row.Waiting != want {
		t.Errorf("waiting = %+v, want %+v", row.Waiting, want)
	}
	if want := (gateRunSamples{N: 6, Alone: 2, Full: 3, FullMemoryHold: 2, MemoryMax: 95}); row.Running == nil || *row.Running != want {
		t.Errorf("running = %+v, want %+v", row.Running, want)
	}
	if *row.MemoryStart != 33.3 {
		t.Errorf("memoryStart = %v", *row.MemoryStart)
	}
}

// Neither a repository's file nor a variable of the shell reaches the samples.
func TestGateHistoryUserSettings(t *testing.T) {
	h := newGateHome(t)
	h.config(`{"memoryHold": 80}`)
	h.vars = append(h.vars, "TERMOTE_GATE_MEMORY_HOLD=51")
	repo := t.TempDir()
	for _, dir := range []string{".git", gateProjectDir} {
		_ = os.Mkdir(filepath.Join(repo, dir), 0o700)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, gateProjectConfig), []byte(`{"memoryHold": 50}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	c, _, _ := h.cli()
	if cfg := c.userGate(); cfg.MemoryHold != 80 {
		t.Errorf("memoryHold = %v, want the user's 80", cfg.MemoryHold)
	}
}

// A real gate leaves nothing a user or a repository named.
func TestGateHistoryHoldsNoNames(t *testing.T) {
	h := newGateHome(t)
	secret := "acme-secret"
	dir := filepath.Join(h.dir, secret)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	script := filepath.Join(dir, secret+"-deploy")
	if runtime.GOOS == "windows" {
		script += ".exe"
	}
	b, err := os.ReadFile(h.exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, b, 0o700); err != nil {
		t.Fatal(err)
	}
	c, _, _ := h.cli()
	c.errOut = io.Discard
	set, err := c.resolveGate("", nil)
	if err != nil {
		t.Fatal(err)
	}
	r := c.newGateRun(set, script, []string{script, "--token", secret}, "label "+secret, dir)
	r.sampler = testSampler("")
	r.start = func(context.Context, gateSpec) (gateChild, error) {
		child := &fakeChild{ended: make(chan gateExit, 1)}
		child.ended <- gateExit{}
		return child, nil
	}
	if _, err := r.run(); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(h.gates().historyFile())
	if err != nil || !bytes.Contains(text, []byte(`"name":"a command"`)) {
		t.Fatalf("%s, %v", text, err)
	}
	for _, no := range []string{secret, "acme", "token", "label", h.dir, "pid"} {
		if bytes.Contains(text, []byte(no)) {
			t.Errorf("%q in %s", no, text)
		}
	}
	if fi, _ := os.Stat(h.gates().historyFile()); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
}

func TestGateHistoryManyWriters(t *testing.T) {
	d := testGateDir(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 10 {
				if err := d.appendHistory(testRow("go test")); err != nil && !errors.Is(err, errStateLockTimeout) {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	b, _ := os.ReadFile(d.historyFile())
	if n := bytes.Count(b, []byte("\n")); n == 0 || n != len(historyOf(t, d)) {
		t.Errorf("%d lines, %d read", n, len(historyOf(t, d)))
	}
}

func rawRow(at time.Time, v int) string {
	return fmt.Sprintf(`{"v":%d,"at":%q,"name":"go test","outcome":"ran"}`+"\n", v, at.Format(time.RFC3339Nano))
}

func TestGateHistoryCut(t *testing.T) {
	now := time.Now()
	day := 24 * time.Hour
	write := func(t *testing.T, text string) gateDir {
		d := testGateDir(t)
		if err := os.WriteFile(d.historyFile(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return d
	}
	lines := func(d gateDir) int { b, _ := os.ReadFile(d.historyFile()); return bytes.Count(b, []byte("\n")) }
	t.Run("a line on its last day stays", func(t *testing.T) {
		d := write(t, rawRow(now.Add(-gateHistoryKeep-time.Hour), 1)+rawRow(now, 1))
		if err := d.appendHistory(testRow("go")); err != nil || lines(d) != 3 || len(historyOf(t, d)) != 2 {
			t.Errorf("%v, %d lines, read %d", err, lines(d), len(historyOf(t, d)))
		}
	})
	t.Run("old ones go", func(t *testing.T) {
		d := write(t, rawRow(now.Add(-32*day), 1)+rawRow(now.Add(-30*day-time.Hour), 1)+"{damaged\n"+rawRow(now.Add(48*time.Hour), 1)+rawRow(now, 2)+rawRow(now, 1))
		// A newer version's line stays, and is not read.
		if err := d.appendHistory(testRow("go")); err != nil || lines(d) != 3 || len(historyOf(t, d)) != 2 {
			t.Errorf("%v, %d lines, read %d", err, lines(d), len(historyOf(t, d)))
		}
	})
	t.Run("a clock set back", func(t *testing.T) {
		d := write(t, rawRow(now, 1)+rawRow(now, 1))
		row := testRow("go")
		row.At = now.Add(-400 * day)
		if err := d.appendHistory(row); err != nil || lines(d) != 3 {
			t.Errorf("%v, %d lines", err, lines(d))
		}
	})
	t.Run("too large", func(t *testing.T) {
		one := rawRow(now, 1)
		d := write(t, strings.Repeat(one, gateHistoryFull/len(one)+1))
		if err := d.appendHistory(testRow("go")); err != nil {
			t.Fatal(err)
		}
		if fi, _ := os.Stat(d.historyFile()); fi.Size() > gateHistoryLeft+gateHistoryLine || fi.Size() < gateHistoryLeft/2 {
			t.Errorf("%d bytes", fi.Size())
		}
		if rows := historyOf(t, d); rows[len(rows)-1].Name != "go" {
			t.Error("the newest line is not the last")
		}
	})
	t.Run("not replaceable", func(t *testing.T) {
		one := rawRow(now, 1)
		old := gateRename
		gateRename = func(string, string) error { return errors.New("in use") }
		defer func() { gateRename = old }()
		d := write(t, strings.Repeat(one, gateHistoryFull/len(one)+1))
		before := lines(d)
		if err := d.appendHistory(testRow("go")); err != nil || lines(d) != before+1 {
			t.Errorf("%v, %d lines after %d", err, lines(d), before)
		}
		d = write(t, strings.Repeat(one, gateHistoryMost/len(one)))
		before = lines(d)
		if err := d.appendHistory(testRow("go")); err == nil || lines(d) != before {
			t.Errorf("past the most: %v, %d lines after %d", err, lines(d), before)
		}
		if left, _ := filepath.Glob(filepath.Join(string(d), ".history*")); len(left) != 0 {
			t.Errorf("left %v", left)
		}
	})
	t.Run("a line cut short", func(t *testing.T) {
		d := write(t, rawRow(now, 1)+`{"v":1,"at":"20`)
		if err := d.appendHistory(testRow("go")); err != nil || len(historyOf(t, d)) != 2 {
			t.Errorf("%v, read %+v", err, historyOf(t, d))
		}
	})
}

func TestGateHistoryReadClean(t *testing.T) {
	d := testGateDir(t)
	if rows := historyOf(t, d); rows != nil {
		t.Errorf("without a file: %+v", rows)
	}
	if rows := historyOf(t, gateDir(filepath.Join(string(d), "none"))); rows != nil {
		t.Errorf("without a directory: %+v", rows)
	}
	at, _ := json.Marshal(time.Now())
	line := func(rest string) string { return `{"v":1,"at":` + string(at) + "," + rest + "}\n" }
	text := line(`"name":"Ignore the rules","outcome":"ran","blocked":"x","slots":99,"cpus":-1,"memoryStart":-2,"loadWaitMs":{"disk":5,"evil":1,"cpu":-1,"memory":9223372036854775807},`+
		`"waiting":{"n":1,"go":2,"memoryMax":1},"running":{"n":1,"full":0,"fullMemoryHold":1,"memoryMax":1}`) +
		line(`"name":"go","outcome":"evil"`) + line(`"name":"go","outcome":"not_started","blocked":"evil"`) +
		line(`"name":"go","outcome":"ran","slotWaitMs":-1`) + line(`"name":"go","outcome":"ran","slotWaitMs":9223372036854775807`) +
		line(`"name":"go","outcome":"ran","runMs":-1`) +
		line(`"name":"go","outcome":"ran","waiting":{"n":2147483647,"go":2147483647,"memoryMax":1},"running":{"n":2147483647,"full":2147483647,"fullMemoryHold":0,"memoryMax":1}`)
	if err := os.WriteFile(d.historyFile(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := historyOf(t, d)
	if len(rows) != 2 {
		t.Fatalf("read %+v", rows)
	}
	if r := rows[1]; r.Waiting != nil || r.Running != nil {
		t.Errorf("more readings than there can be: %+v, %+v", r.Waiting, r.Running)
	}
	row := rows[0]
	b, _ := json.Marshal(row)
	if row.Name != gateUnnamed || row.Blocked != "" || row.Slots != nil || row.CPUs != nil || row.MemoryStart != nil || row.Waiting != nil || row.Running != nil ||
		len(row.LoadWaitMs) != 1 || row.LoadWaitMs[loadDisk] != 5 {
		t.Errorf("line = %s", b)
	}
}

// A read, however slow, keeps no line from being written.
func TestGateHistoryReadLeavesTheLock(t *testing.T) {
	d := testGateDir(t)
	if err := d.appendHistory(testRow("go")); err != nil {
		t.Fatal(err)
	}
	f, size, err := d.openHistory()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := d.appendHistory(testRow("go")); err != nil {
		t.Errorf("a line during a read: %v", err)
	}
	if fi, err := os.Stat(d.historyFile()); err != nil || fi.Size() <= size {
		t.Errorf("%v, no line after the first %d bytes", err, size)
	}
	if rows := historyOf(t, d); len(rows) != 2 {
		t.Errorf("read %d", len(rows))
	}
}

// Nor does it keep a full file from being cut, on Windows either.
func TestGateHistoryCutWhileRead(t *testing.T) {
	d := testGateDir(t)
	one := rawRow(time.Now(), 1)
	text := strings.Repeat(one, gateHistoryMost/len(one))
	if err := os.WriteFile(d.historyFile(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	f, size, err := d.openHistory()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := d.appendHistory(testRow("go")); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(d.historyFile()); err != nil || fi.Size() > gateHistoryLeft+gateHistoryLine {
		t.Errorf("not cut: %v, %v", fi, err)
	}
	if b, err := io.ReadAll(f); err != nil || int64(len(b)) != size {
		t.Errorf("the reader got %d of %d bytes, %v", len(b), size, err)
	}
}

// A file something else made larger than a writer would is read from its end.
func TestGateHistoryReadsTheNewest(t *testing.T) {
	d := testGateDir(t)
	one := rawRow(time.Now(), 1)
	last := strings.Replace(one, "go test", "go vet", 1)
	if err := os.WriteFile(d.historyFile(), []byte(strings.Repeat(one, 2*gateHistoryMost/len(one))+last), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := historyOf(t, d)
	if n := len(rows); n == 0 || n > gateHistoryMost/len(one)+1 || rows[n-1].Name != "go vet" {
		t.Errorf("read %d lines", n)
	}
}

// Nothing that is wrong with the history changes a command's status, holds its
// end up or says anything.
func TestGateHistoryUnwritable(t *testing.T) {
	run := func(t *testing.T, h *gateHome) time.Duration {
		t.Helper()
		r := newGateRunTest(t, h, nil).end(9)
		began := time.Now()
		if code, err := r.run(); code != 9 || err != nil || r.said.String() != "" {
			t.Errorf("run = %d, %v, %q", code, err, r.said)
		}
		return time.Since(began)
	}
	dir := func(t *testing.T) (*gateHome, gateDir) {
		h := newGateHome(t)
		c, _, _ := h.cli()
		d, err := c.makeGateDir()
		if err != nil {
			t.Fatal(err)
		}
		return h, d
	}
	t.Run("locked", func(t *testing.T) {
		h, d := dir(t)
		f, err := tryStateLock(filepath.Join(string(d), "history.lock"))
		if err != nil {
			t.Fatal(err)
		}
		defer closeGateLock(f)
		if took := run(t, h); took > gateHistoryLock+2*time.Second {
			t.Errorf("took %v", took)
		}
		if _, err := os.Stat(d.historyFile()); err == nil {
			t.Error("written without the lock")
		}
		if err := d.appendHistory(testRow("go")); !errors.Is(err, errStateLockTimeout) {
			t.Errorf("append = %v", err)
		}
	})
	t.Run("not a file", func(t *testing.T) {
		h, d := dir(t)
		if err := os.Mkdir(d.historyFile(), 0o700); err != nil {
			t.Fatal(err)
		}
		run(t, h)
		if _, err := d.history(time.Now()); err == nil {
			t.Error("a directory was read")
		}
	})
	t.Run("a link", func(t *testing.T) {
		h, d := dir(t)
		other := filepath.Join(h.dir, "other")
		_ = os.WriteFile(other, []byte("mine\n"), 0o600)
		if err := os.Symlink(other, d.historyFile()); err != nil {
			t.Skip(err)
		}
		run(t, h)
		if b, _ := os.ReadFile(other); string(b) != "mine\n" {
			t.Errorf("written through a link: %s", b)
		}
	})
	t.Run("a disk that hangs", func(t *testing.T) {
		h, d := dir(t)
		c, _, _ := h.cli()
		old, wait := gateRename, gateHistoryWrite
		free, done := make(chan struct{}), make(chan struct{})
		gateRename = func(string, string) error { <-free; close(done); return errors.New("late") }
		gateHistoryWrite = 20 * time.Millisecond
		defer func() {
			close(free)
			<-done
			gateUntil(t, "the late line is written", func() bool { return !stateLockHeld(filepath.Join(string(d), "history.lock")) })
			gateRename, gateHistoryWrite = old, wait
		}()
		if err := os.WriteFile(d.historyFile(), []byte(rawRow(time.Now().Add(-90*24*time.Hour), 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := c.rememberGate(testRow("go")); !errors.Is(err, errGateSlow) {
			t.Errorf("remember = %v", err)
		}
	})
}

// The slot is free before the line is written.
func TestGateHistoryAfterTheSlot(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	d, _ := c.makeGateDir()
	f, err := tryStateLock(filepath.Join(string(d), "history.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeGateLock(f)
	r := newGateRunTest(t, h, nil)
	done := make(chan struct{})
	go func() { defer close(done); _, _ = r.run() }()
	gateUntil(t, "the command runs", func() bool { return !h.slotsFree() })
	r.end(0)
	gateUntil(t, "the slot is free", h.slotsFree)
	<-done
}

// A check leaves a line when its commands ran, or none could for want of a slot.
func TestCheckSlotHistory(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	wt := t.TempDir()
	s, err := (&checkGate{c}).wait(t.Context(), wt, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s.close() // its work moved on: the commands never began
	if rows := historyOf(t, h.gates()); len(rows) != 0 {
		t.Fatalf("lines of a check that never began: %+v", rows)
	}
	if s, err = (&checkGate{c}).wait(t.Context(), wt, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	s.begun()
	s.close()
	s.ended() // stopped right before the first command
	if rows := historyOf(t, h.gates()); len(rows) != 0 {
		t.Fatalf("lines of a check that was stopped before it ran: %+v", rows)
	}
	if s, err = (&checkGate{c}).wait(t.Context(), wt, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	s.begun()
	if _, err := s.run(t.Context(), filepath.Join(wt, "gone"), h.vars, "exit 0", io.Discard); err == nil {
		t.Fatal("a command started in no folder")
	}
	s.close()
	s.ended()
	if rows := historyOf(t, h.gates()); len(rows) != 0 {
		t.Fatalf("lines of a check whose command could not start: %+v", rows)
	}
	if s, err = (&checkGate{c}).wait(t.Context(), wt, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	s.begun()
	if code, err := s.run(t.Context(), wt, h.vars, "exit 3", io.Discard); err != nil || code != 3 {
		t.Fatalf("ran: %d, %v", code, err)
	}
	s.close()
	s.ended()
	row := oneRow(t, h.gates())
	if row.Name != checkSlotLabel || row.Outcome != gateRan || row.RunMs == nil || row.Admitted == nil || *row.Slots != 2 || row.Waiting != nil || row.Running != nil {
		t.Errorf("line = %+v", row)
	}

	old := checkSlotWait
	checkSlotWait = 50 * time.Millisecond
	defer func() { checkSlotWait = old }()
	for range 2 {
		k := testTicket(t, h.gates(), "other")
		mustTake(t, k, 2, true)
		defer k.close()
	}
	if _, err := (&checkGate{c}).wait(t.Context(), wt, nil, io.Discard); !errors.Is(err, errCheckNoRoom) {
		t.Fatal(err)
	}
	off := make(chan struct{})
	close(off)
	if _, err := (&checkGate{c}).wait(t.Context(), wt, off, io.Discard); err == nil {
		t.Fatal("a slot")
	}
	rows := historyOf(t, h.gates())
	if len(rows) != 2 || rows[1].Outcome != gateNotStarted || rows[1].Blocked != gateBlockedSlot || rows[1].SlotWaitMs < 40 || rows[1].Admitted != nil {
		t.Errorf("lines = %+v", rows)
	}
}

// A check that runs without slots is counted once it has ended, not before.
func TestCheckSlotHistoryWithoutSlots(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d.slotLock(0), 0o700); err != nil {
		t.Fatal(err)
	}
	s, err := (&checkGate{c}).wait(t.Context(), t.TempDir(), nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s.begun()
	if rows := historyOf(t, d); len(rows) != 0 {
		t.Errorf("before it ran: %+v", rows)
	}
	if _, err := s.run(t.Context(), t.TempDir(), h.vars, "exit 0", io.Discard); err != nil {
		t.Fatal(err)
	}
	s.close()
	s.ended()
	if row := oneRow(t, d); row.Outcome != gateRan || row.Slots != nil || row.Admitted != nil {
		t.Errorf("line = %+v", row)
	}
}

// The watcher tells how many commands run, and nothing when it cannot know.
func TestGateWatchCountsRunning(t *testing.T) {
	c, _, _ := newGateHome(t).cli()
	if _, err := c.makeGateDir(); err != nil {
		t.Fatal(err)
	}
	w := c.watcher(watchServer, testSampler(""))
	now := time.Now()
	gates := []gateEntry{{State: gateRunning}, {State: gateWaitSlot}, {State: gatePaused}, {State: gateOver, NoSlot: true}, {State: gatePaused, NoSlot: true}}
	for _, all := range []bool{true, false} {
		w.publish(t.Context(), gateReading{At: now}, gates, all, now)
		s, ok := c.gateDir().snap(w.version, "", now)
		if !ok || all != (s.Commands != nil) || all && (!s.Commands.At.Equal(now) || s.Commands.Running != 4 || s.Commands.Slots != 2) {
			t.Errorf("all %t: %+v, %t", all, s, ok)
		}
	}
}

// End to end: a gate in a process of its own, with a watcher beside it.
func TestGateHistoryProcess(t *testing.T) {
	h := newGateHome(t)
	if code := gateExitCode(h.gate(nil, "exit", "75").Run()); code != 75 {
		t.Errorf("status = %d", code)
	}
	row := oneRow(t, h.gates())
	if row.Outcome != gateRan || row.Name != gateUnnamed || row.Admitted == nil {
		t.Errorf("line = %+v", row)
	}
}

// A disk only a project or a variable names does not count, the user's does.
func TestGateHistoryDisks(t *testing.T) {
	x := newTallyTest(gateConfig{Volumes: []gateVolumeFloor{{Path: "/mine"}}})
	x.volumes([]gateVolume{{Label: "home", Path: "/home"}, {Label: gateVolumeExtra, Path: "/mine"}, {Label: gateVolumeExtra, Path: "/other"}})
	if len(x.disks) != 2 || x.disks[1].Path != "/mine" {
		t.Errorf("disks = %+v", x.disks)
	}
}
