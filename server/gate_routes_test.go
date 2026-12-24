package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// keysOf lists every key of a decoded JSON value, as a.b, sorted.
func keysOf(v any) []string {
	set := map[string]bool{}
	var walk func(at string, v any)
	walk = func(at string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, v := range x {
				set[at+k] = true
				walk(at+k+".", v)
			}
		case []any:
			for _, v := range x {
				walk(at, v)
			}
		}
	}
	walk("", v)
	return slices.Sorted(maps.Keys(set))
}

// gateViewKeys are all the keys a view-only client may ever get.
var gateViewKeys = []string{"cpu", "disks", "disks.busy", "disks.latencyMs", "disks.readBps", "disks.writeBps", "measuring", "memory",
	"missing", "missing.cpu", "psi", "psi.cpu", "psi.io", "psi.memory", "reasons", "reasons.kind", "reasons.level", "running",
	"slots", "slots.limit", "slots.used", "unread", "verdict", "volumes", "volumes.counts", "volumes.free", "volumes.label", "volumes.total", "waiting"}

const gateSecret = "acme-merger"

// secretGate is a watcher whose reading, queue and settings all hold
// gateSecret in a path, a label or a folder's name.
func secretGate(t *testing.T) *gateWatch {
	t.Helper()
	d := testGateDir(t)
	w := testWatch(t, d, watchServer)
	w.home = filepath.FromSlash("/home/" + gateSecret + "-user")
	const gb = 1 << 30
	w.volumes = func(context.Context, gateConfig) volumeLooks {
		return volumeLooks{there: []gateVolume{{Label: "home", Total: 100 * gb, Free: 50 * gb, Counts: true, Path: w.home, Disks: []string{"sda"}},
			{Label: gateVolumeExtra, Total: 77 * gb, Free: gb / 2, Counts: true, Path: "/mnt/" + gateSecret}},
			missed: []missedVolume{{gateVolume{Label: gateVolumeExtra, Counts: true, Path: "/net/" + gateSecret}, gateMissSlow}}}
	}
	run, wait := testTicket(t, d, "go build"), testTicket(t, d, "pnpm test")
	mustTake(t, run, 2, true)
	run.update(func(e *gateEntry) {
		e.State, e.Started, e.Label, e.Worktree, e.Agent = gateRunning, time.Now().Add(-time.Minute), "see /srv/x/"+gateSecret, "/srv/"+gateSecret+"-tree", "claude"
	})
	wait.update(func(e *gateEntry) { e.State, e.Reason, e.Worktree = gateWaitLoad, loadDisk, w.home })
	t.Cleanup(func() { run.close(); wait.close() })
	w.latest = &gateReading{At: time.Now(), Memory: ptr(50.0), Missing: map[string]string{loadCPU: gateMissFailed},
		Disks: []gateDiskActivity{{Name: "sda", Busy: ptr(99.0), LatencyMs: ptr(3.0), ReadBps: 1, WriteBps: 2}, {Name: "sdb"}},
		PSI:   &gatePSI{CPU: ptr(1.0), Memory: ptr(2.0), IO: ptr(3.0)},
		IO:    []gateIOProc{{Name: "cargo", PID: 987654, WriteBps: 5, Worktree: "/srv/" + gateSecret + "-tree", Agent: "codex"}}}
	return w
}

func gateHandler(w *gateWatch) http.Handler {
	mux := http.NewServeMux()
	registerGateRoute(mux, w, hostAllowlist{})
	return mux
}

func gateGet(t *testing.T, h http.Handler, r role) (map[string]any, string) {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/mux/gate", nil)
	req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authDevice, Role: r}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the answer may be kept")
	}
	return m, rec.Body.String()
}

// A view-only client gets numbers and fixed words, whatever a command, a
// folder or a setting is called; nobody gets a path or a PID.
func TestGateRouteRoles(t *testing.T) {
	h := gateHandler(secretGate(t))
	m, body := gateGet(t, h, roleView)
	if got := keysOf(m); !slices.Equal(got, gateViewKeys) {
		t.Errorf("keys for a view-only client:\n%v\nwant\n%v", got, gateViewKeys)
	}
	for _, no := range []string{gateSecret, "go build", "pnpm", "cargo", "claude", "codex", "sda", gateVolumeExtra, "~", "987654"} {
		if strings.Contains(body, no) {
			t.Errorf("a view-only client reads %q in %s", no, body)
		}
	}
	if m["verdict"] != "hold" || m["running"] != 1.0 || m["waiting"] != 1.0 || len(m["volumes"].([]any)) != 1 {
		t.Errorf("view = %s", body)
	}

	m, body = gateGet(t, h, roleFull)
	for _, no := range []string{"/srv", "/mnt", "/net", "/home", "987654", gateSecret + "-user", `"pid"`, "path"} {
		if strings.Contains(body, no) {
			t.Errorf("%q in %s", no, body)
		}
	}
	if s := m["commands"].([]any)[0].(map[string]any)["seconds"].(float64); s < 60 || s > 90 {
		t.Errorf("runs for %v s, want about 60", s)
	}
	body = regexp.MustCompile(`"seconds":\d+`).ReplaceAllString(body, `"seconds":N`)
	for _, want := range []string{`"name":"go build","label":"see ` + gateSecret + `","state":"running","seconds":N,"worktree":"` + gateSecret + `-tree","agent":"claude"`,
		`"name":"pnpm test","state":"waiting-load","reason":"disk","seconds":N,"worktree":"~"`, `"name":"cargo","readBps":0,"writeBps":5,"worktree":"` + gateSecret + `-tree","agent":"codex"`,
		`{"label":"extra","total":null,"free":null,"missing":"timed_out","counts":true}`, `"slots":{"limit":2,"used":1}`, `"missing":{"cpu":"failed"}`} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in %s", want, body)
		}
	}
	if m["measuring"] != false {
		t.Errorf("measuring in %s", body)
	}
}

func TestGateRouteGuards(t *testing.T) {
	cfg := testConfig(t)
	cfg.GateWatch = func(*systemSampler) *gateWatch { return secretGate(t) }
	h, _, _, _, err := buildServerWith(cfg, &fakeMux{})
	if err != nil {
		t.Fatal(err)
	}
	if rec := serve(h, apiRequest("GET", "/api/mux/gate?path=/etc", "")); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"commands"`) {
		t.Errorf("GET: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, apiRequest("POST", "/api/mux/gate", "{}")); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
	cross := apiRequest("GET", "/api/mux/gate", "")
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(h, cross); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site: %d", rec.Code)
	}
	out := apiRequest("GET", "/api/mux/gate", "")
	out.Header.Del("Authorization")
	if rec := serve(h, out); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", rec.Code)
	}
}

// Without any gate the load is there all the same: at once what the server
// knows, the rest a moment later, and one measurement for every client.
func TestGateRouteMeasuresOnce(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchServer)
	w.every = time.Hour
	var samples atomic.Int32
	disks := w.sampler.disks
	w.sampler.disks = func() (gateDiskTable, error) { samples.Add(1); return disks() }
	w.sampler.system = func(string, cpuTimes) (systemStats, cpuTimes, sysErrors) {
		return systemStats{CPU: &cpuStats{Percent: 12}}, cpuTimes{}, nil
	}
	defer startGateWatch(t.Context(), w)()
	h := gateHandler(w)
	m, body := gateGet(t, h, roleFull)
	if m["cpu"] != 12.0 || m["measuring"] != true || m["verdict"] != "unknown" || m["programs"] != nil || m["running"] != 0.0 {
		t.Errorf("first answer: %s", body)
	}
	for _, kind := range []string{"memory", "disk", "psi", "io"} {
		if m["missing"].(map[string]any)[kind] != gateMissFirst {
			t.Errorf("%s: %s", kind, body)
		}
	}
	gateUntil(t, "a measurement", func() bool { _, ok := w.ask(); return ok })
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() { gateGet(t, h, roleFull) })
	}
	all.Wait()
	if n := samples.Load(); n != 2 {
		t.Errorf("%d samples for 20 clients, want the 2 of one measurement", n)
	}
	gateUntil(t, "an answer with everything", func() bool {
		m, _ := gateGet(t, h, roleFull)
		return m["measuring"] == false && m["programs"] != nil
	})
	if fileExists(d.snapshot()) {
		t.Error("written for a client that only looks")
	}
}

// Before its own first measurement the server gives another watcher's.
func TestGateBoardShared(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchServer)
	if err := d.writeJSON(d.snapshot(), gateSnapshot{V: gateSnapshotVersion, Version: w.version, Reading: gateReading{At: time.Now(), Scope: w.sampler.scope, Memory: ptr(33.0)}}); err != nil {
		t.Fatal(err)
	}
	if b := w.board(t.Context()); b.Measuring || b.Memory == nil || *b.Memory != 33 {
		t.Errorf("board = %+v", b)
	}
	w.sampler.scope = "other"
	w.sampler.system = func(string, cpuTimes) (systemStats, cpuTimes, sysErrors) {
		return systemStats{Memory: &memStats{Percent: 99}}, cpuTimes{}, nil
	}
	if b := w.board(t.Context()); !b.Measuring || b.Verdict != gateHold || b.Missing[loadCPU] != gateMissFirst {
		t.Errorf("the first look at a full machine = %+v", b)
	}
}

// One look waits for a disk that does not answer, not one for each request.
func TestGateBoardsStuckVolume(t *testing.T) {
	w := testWatch(t, testGateDir(t), watchServer)
	stuck := make(chan struct{})
	var looks atomic.Int32
	w.volumes = func(context.Context, gateConfig) volumeLooks { looks.Add(1); <-stuck; return volumeLooks{} }
	h := gateHandler(w)
	ask := func(ctx context.Context) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/mux/gate", nil).WithContext(ctx))
		return rec.Body.Len()
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if n := ask(gone); n != 0 {
		t.Errorf("answered %d bytes to a client that left", n)
	}
	gateUntil(t, "the look waits for the disk", func() bool { return looks.Load() == 1 })
	for range 3 {
		if n := ask(gone); n != 0 {
			t.Errorf("answered %d bytes", n)
		}
	}
	if n := looks.Load(); n != 1 {
		t.Errorf("%d looks", n)
	}
	close(stuck)
	gateGet(t, h, roleFull)
}

// stuckLooks are looks where the named ones still hang from before.
func stuckLooks(names ...string) *gateLooks {
	l := newGateLooks(gateLookMost)
	for _, n := range names {
		l.stuck[n] = 1
	}
	return l
}

// What gives no answer is told as not known, never as nothing, and keeps the
// rest from nobody.
func TestGateBoardNotKnown(t *testing.T) {
	w := secretGate(t)
	w.sampler.looks = stuckLooks("queue", "your settings")
	w.settings = func() (gateConfig, error) { t.Error("asked again"); return gateConfig{}, nil }
	b := w.board(t.Context())
	if b.Running != nil || b.Waiting != nil || b.Slots.Used != nil || len(b.Commands) != 0 || b.Slots.Limit != gateDefaults().Slots || b.Memory == nil {
		t.Errorf("board = %+v", b)
	}
	if want := map[string]string{loadCPU: gateMissFailed, "queue": gateMissSlow, "slots": gateMissSlow, "settings": gateMissSlow}; !maps.Equal(b.Missing, want) {
		t.Errorf("missing = %v, want %v", b.Missing, want)
	}
	if len(w.latest.Missing) != 1 {
		t.Errorf("the reading everybody shares was changed: %v", w.latest.Missing)
	}
	if _, body := gateGet(t, gateHandler(w), roleView); !strings.Contains(body, `"used":null`) || !strings.Contains(body, `"running":null,"waiting":null`) {
		t.Errorf("view = %s", body)
	}

	// A folder that gives no answer may be the home directory.
	w = secretGate(t)
	w.sampler.looks = stuckLooks("folder /srv/" + gateSecret + "-tree")
	if b := w.board(t.Context()); b.Commands[0].Worktree != "" || b.Commands[1].Worktree != "~" || b.Programs[0].Worktree != "" {
		t.Errorf("a folder on a dead disk = %+v %+v", b.Commands, b.Programs)
	}
	w.sampler.looks = stuckLooks("folder " + w.home)
	if b := w.board(t.Context()); b.Commands[0].Worktree != "" || b.Commands[1].Worktree != "~" {
		t.Errorf("a home directory on a dead disk = %+v", b.Commands)
	}
}

// Settings that cannot be read are told as that, in a fixed word: neither
// where they are nor what is wrong with them.
func TestGateBoardDamagedSettings(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	w := c.watcher(watchServer, testWatch(t, testGateDir(t), watchServer).sampler)
	w.volumes = func(context.Context, gateConfig) volumeLooks { return volumeLooks{} }
	h.config(`{"slots": 3}`)
	if b := w.board(t.Context()); b.Slots.Limit != 3 || b.Missing["settings"] != "" {
		t.Errorf("good settings: %+v", b)
	}
	h.config(`{"slots": "` + gateSecret)
	for _, r := range []role{roleFull, roleView} {
		m, body := gateGet(t, gateHandler(w), r)
		if m["missing"].(map[string]any)["settings"] != gateMissFailed || m["slots"].(map[string]any)["limit"] != float64(gateDefaults().Slots) {
			t.Errorf("%s: %s", r, body)
		}
		for _, no := range []string{gateSecret, gateConfigName, filepath.Base(h.dir), "ignored"} {
			if strings.Contains(body, no) {
				t.Errorf("%s reads %q in %s", r, no, body)
			}
		}
	}
}

// A disk that begins to hang takes nothing from what is read elsewhere.
func TestGateBoardHangs(t *testing.T) {
	w := secretGate(t)
	w.sampler.looks = newGateLooks(gateLookMost)
	hang := make(chan struct{})
	defer close(hang)
	w.settings = func() (gateConfig, error) { <-hang; return gateConfig{}, nil }
	volumes := w.volumes
	w.volumes = func(ctx context.Context, cfg gateConfig) volumeLooks {
		if ctx.Err() != nil {
			t.Error("no time left for the volumes")
		}
		return volumes(ctx, cfg)
	}
	ctx, cancel := context.WithTimeout(t.Context(), gateBoardMost)
	defer cancel()
	b := w.board(ctx)
	if b.Missing["settings"] != gateMissSlow || b.Running == nil || b.Slots.Used == nil || b.Commands[0].Worktree != gateSecret+"-tree" || b.Volumes[0].Free == nil {
		t.Errorf("board = %+v", b)
	}
}

// A measurement that never comes is not told as going on for ever.
func TestGateBoardOverdue(t *testing.T) {
	w := testWatch(t, testGateDir(t), watchServer)
	now := time.Now()
	w.now = func() time.Time { return now }
	w.sampler.system = func(string, cpuTimes) (systemStats, cpuTimes, sysErrors) {
		return systemStats{}, cpuTimes{}, sysErrors{sysCPU: errors.New("x")}
	}
	if b := w.board(t.Context()); !b.Measuring || b.Missing[loadDisk] != gateMissFirst || b.Missing[loadCPU] != gateMissFailed || b.Missing[loadMemory] != gateMissFirst {
		t.Errorf("at first: %+v", b)
	}
	for range 4 {
		now = now.Add(5 * time.Second)
		w.ask()
	}
	if b := w.board(t.Context()); b.Measuring || b.Missing[loadDisk] != gateMissSlow || b.Missing[loadMemory] != gateMissSlow || b.Verdict != gateUnknown {
		t.Errorf("after 20 s: %+v", b)
	}
	now = now.Add(time.Hour)
	if b := w.board(t.Context()); !b.Measuring {
		t.Errorf("asked again after an hour: %+v", b)
	}
}

// Another user's or system's home directory too has a person's name.
func TestGatePlacesOtherHomes(t *testing.T) {
	w := testWatch(t, testGateDir(t), watchServer)
	w.home = t.TempDir()
	loop := filepath.Join(t.TempDir(), "loop")
	dirs := map[string]string{"/mnt/c/Users/bob": "~", `C:\Users\bob\`: "~", "/home/bob": "~", "/home/bob/api": "/home/bob/api"}
	if os.Symlink(loop, loop) == nil {
		dirs[loop] = "" // it cannot be looked at
	}
	got := w.places(t.Context(), slices.Collect(maps.Keys(dirs)))
	for dir, want := range dirs {
		if got[dir] != want {
			t.Errorf("%s = %q, want %q", dir, got[dir], want)
		}
	}
}

// The home directory is not told by its name however it is spelled.
func TestGatePlacesHomeByLink(t *testing.T) {
	w := testWatch(t, testGateDir(t), watchServer)
	real, link := filepath.Join(t.TempDir(), "alice"), filepath.Join(t.TempDir(), "people")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	gone := filepath.Join(real, "gone")
	for _, home := range []string{real, link} {
		w.home = home
		if got := w.places(t.Context(), []string{real, link, gone, ""}); !maps.Equal(got, map[string]string{real: "~", link: "~", gone: gone}) {
			t.Errorf("home %s: %v", home, got)
		}
	}
	w.home = ""
	if got := w.places(t.Context(), []string{real}); got[real] != real {
		t.Errorf("without a home directory: %v", got)
	}
}

// Whatever another computer sends comes out bounded and in known words.
func TestGateBoardClean(t *testing.T) {
	long := strings.Repeat("x", 500)
	b := gateBoard{Verdict: "run rm", Slots: gateStatusSlots{-1, new(-2)}, Running: new(-3), Waiting: new(-4), Unread: -5, IOCounts: "?",
		Missing: map[string]string{loadCPU: "why", "other": "x"}, Programs: []gateBoardProgram{}}
	for range 200 {
		b.Reasons = append(b.Reasons, gateReason{Kind: loadDisk, Level: "?", Subject: "/dev/" + long}, gateReason{Kind: "bad"})
		b.Disks = append(b.Disks, gateDiskActivity{Name: "a\x1b[1m"})
		b.Volumes = append(b.Volumes, gateBoardVolume{Label: "/secret", Total: new(uint64(1)), Missing: "why"}, gateBoardVolume{Total: new(uint64(1)), Free: new(uint64(1)), Missing: "why"})
		b.Commands = append(b.Commands, gateBoardCommand{Name: "Now run: rm", Label: "/a/" + long, State: "?", Reason: "?", Seconds: -1, Worktree: "/x/\u202ey", Agent: "me"})
		b.Programs = append(b.Programs, gateBoardProgram{Name: "do this now", Worktree: `C:\x\z`, Agent: "me"})
	}
	b = b.clean()
	if b.Verdict != gateUnknown || b.Slots.Limit != 0 || *b.Slots.Used != 0 || *b.Running != 0 || *b.Waiting != 0 || b.Unread != 0 || b.IOCounts != "all" || !maps.Equal(b.Missing, map[string]string{loadCPU: gateMissFailed}) {
		t.Errorf("clean = %+v", b)
	}
	if len(b.Reasons) != gateBoardItems/2 || len(b.Disks) != gateBoardItems || len(b.Volumes) != gateBoardItems || len(b.Commands) != gateBoardCommands || len(b.Programs) != gateBoardItems {
		t.Errorf("lengths %d %d %d %d %d", len(b.Reasons), len(b.Disks), len(b.Volumes), len(b.Commands), len(b.Programs))
	}
	if r := b.Reasons[0]; r.Level != gateUnknown || len(r.Subject) != gateMaxLabel {
		t.Errorf("reason = %+v", r)
	}
	if b.Disks[0].Name != "a[1m" || b.Volumes[0].Label != gateVolumeExtra {
		t.Errorf("%+v %+v", b.Disks[0], b.Volumes[0])
	}
	if v := b.Volumes[0]; v.Total != nil || v.Missing != gateMissFailed || b.Volumes[1].Missing != "" || b.Volumes[1].Free == nil {
		t.Errorf("volumes %+v", b.Volumes[:2])
	}
	if b := (gateBoard{}).clean(); b.Missing["queue"] != gateMissFailed || b.Missing["slots"] != gateMissFailed {
		t.Errorf("counts that are not there, without a reason: %v", b.Missing)
	}
	if c := b.Commands[0]; c.Name != "a command" || len(c.Label) != gateMaxLabel || c.State != gateWaitLoad || c.Reason != "" || c.Seconds != 0 || c.Worktree != "y" || c.Agent != "" {
		t.Errorf("command = %+v", c)
	}
	if p := b.Programs[0]; p.Name != "a program" || p.Worktree != "z" || p.Agent != "" {
		t.Errorf("program = %+v", p)
	}
}

// The slots are counted truly, also past the limit; only a cleaning, which
// holds them all, is told as the limit.
func TestGateBoardSlots(t *testing.T) {
	d := testGateDir(t)
	w := testWatch(t, d, watchServer)
	used := func() int { t.Helper(); return *w.board(t.Context()).Slots.Used }
	free, err := d.takeAll("cache cleanup", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if n := used(); n != 2 {
		t.Errorf("%d of 2 slots while a cache is cleaned", n)
	}
	free()
	if n := used(); n != 0 {
		t.Errorf("%d slots of an idle gate", n)
	}
	for _, name := range []string{"a", "b", "c"} {
		k := testTicket(t, d, name)
		t.Cleanup(k.close)
		mustTake(t, k, 3, true)
	}
	if n := used(); n != 3 {
		t.Errorf("%d slots where another shell's limit let 3 in", n)
	}
	// A live record nobody can read.
	k := testTicket(t, d, "x")
	t.Cleanup(k.close)
	if err := os.WriteFile(d.entryJSON(k.entry.ID), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b := w.board(t.Context()); b.Unread != 1 || *b.Waiting+*b.Running != 3 {
		t.Errorf("board = %+v", b)
	}
	// The queue itself: a name no system takes. A folder below a file does not
	// exist on Windows, which is an empty queue.
	w.dir = gateDir("x\x00")
	if b := w.board(t.Context()); b.Running != nil || b.Missing["queue"] == "" {
		t.Errorf("a queue that cannot be read = %+v", b)
	}
}

// What was sent to a machine that then went silent may have reached it.
func TestMachineReplyWords(t *testing.T) {
	err := machineReplyErrorOf("id", "Box\x1b[31m", agentsReply{status: http.StatusBadGateway, body: []byte(`{"code":"machine_maybe_sent"}`)})
	if !errors.Is(err, errAgentsMaybeSent) || !strings.Contains(err.Error(), "machine Box") || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("%q", err)
	}
	// A disabled one is told with the command that enables it.
	err = machineReplyErrorOf("id", "Box", agentsReply{status: http.StatusBadGateway, body: []byte(`{"code":"machine_disabled"}`)})
	if err == nil || !strings.Contains(err.Error(), "termote machine enable id") {
		t.Errorf("%v", err)
	}
}

func TestGateRefusesMachine(t *testing.T) {
	c, _, _ := newGateHome(t).cli()
	for _, args := range [][]string{{"--machine", "pi", "--", "make"}, {"config", "list", "--machine=pi"}, {"watch", "-machine", "pi"}, {"caches", "clean", "--all-machines"}} {
		err := c.cmdGate(args)
		if ee := (*exitError)(nil); !errors.As(err, &ee) || ee.code != 2 || !strings.Contains(err.Error(), "only termote gate status takes --") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if err := refuseGateMachine([]string{"--label", "machine", "--", "deploy", "--machine", "x"}); err != nil {
		t.Errorf("the command's own flag: %v", err)
	}
	// What follows a flag that takes a text is that text.
	for _, args := range [][]string{{"--label", "--machine", "--", "make"}, {"-label", "--all-machines"}, {"--label=x", "--max-wait", "--machine"}, {"--max-pause", "--machine"},
		{"--min-free", "--machine"}, {"--slots", "--machine"}, {"watch", "--interval", "--machine"}, {"watch", "--idle-exit", "--machine"}} {
		if err := refuseGateMachine(args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{{"--label", "x", "--machine", "pi"}, {"--label=x", "--machine", "pi"}, {"--run-anyway", "--all-machines"}, {"--label", "--machine", "--machine"}} {
		if refuseGateMachine(args) == nil {
			t.Errorf("%v goes to this machine", args)
		}
	}
	for _, args := range [][]string{{"--machine", ""}, {"--machine", "a", "--all-machines"}, {"--machine", "a", "--fresh"}, {"--all-machines", "--caches"}} {
		if err := c.cmdGateStatus(args); err == nil || !strings.Contains(err.Error(), "only --json goes with either") {
			t.Errorf("status %v: %v", args, err)
		}
	}
}
