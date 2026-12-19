package main

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

var gateNow = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

func gatePoint(cpu, mem *float64) sysPoint { return sysPoint{T: gateNow, CPU: cpu, Mem: mem} }

func pct(v float64) *float64 { return &v }

// The gate averages the last 12 samples, at least 6 of them read.
func TestGateAverage(t *testing.T) {
	cpu := func(p sysPoint) *float64 { return p.CPU }
	var pts []sysPoint
	for range 5 {
		pts = append(pts, gatePoint(pct(50), nil))
	}
	if got := average(pts, gateNow, cpu); got != nil {
		t.Errorf("5 points = %v", *got)
	}
	pts = append(pts, gatePoint(pct(80), nil))
	if got := average(pts, gateNow, cpu); got == nil || *got != 55 {
		t.Errorf("6 points = %v", got)
	}
	// Older points than the last 12 do not count; nulls are left out.
	pts = nil
	for range 20 {
		pts = append(pts, gatePoint(pct(100), nil))
	}
	for range 6 {
		pts = append(pts, gatePoint(nil, nil))
	}
	for range 6 {
		pts = append(pts, gatePoint(pct(10), nil))
	}
	if got := average(pts, gateNow, cpu); got == nil || *got != 10 {
		t.Errorf("last 12 = %v", got)
	}
	pts = pts[:0]
	for i := range 12 {
		if i%2 == 0 && i < 10 {
			pts = append(pts, gatePoint(pct(10), nil))
		} else {
			pts = append(pts, gatePoint(nil, nil))
		}
	}
	if got := average(pts, gateNow, cpu); got != nil {
		t.Errorf("5 read of the last 12 = %v", *got)
	}
	// Samples from before a suspension count no more: none of the last
	// minute, nothing known.
	pts = pts[:0]
	for range 12 {
		pts = append(pts, sysPoint{T: gateNow.Add(-10 * time.Minute), CPU: pct(5)})
	}
	if got := average(pts, gateNow, cpu); got != nil {
		t.Errorf("old samples = %v", *got)
	}
	pts = append(pts[:6], gatePoint(pct(90), nil), gatePoint(pct(90), nil))
	if got := average(pts, gateNow, cpu); got != nil {
		t.Errorf("2 recent samples = %v", *got)
	}
}

func TestGateOf(t *testing.T) {
	on := defaultDispatchSettings
	on.Enabled = true
	room := gateStatus{CPU: pct(20), Mem: pct(30)}
	for _, c := range []struct {
		name string
		s    dispatchSettings
		g    gateStatus
		u    planUse
		want string
	}{
		{"off", defaultDispatchSettings, room, planUse{}, gateOff},
		{"no cpu", on, gateStatus{Mem: pct(1)}, planUse{}, gateUnmeasured},
		{"no memory", on, gateStatus{CPU: pct(1)}, planUse{}, gateUnmeasured},
		{"cpu", on, gateStatus{CPU: pct(70), Mem: pct(1)}, planUse{}, gateCPU},
		{"memory", on, gateStatus{CPU: pct(69.9), Mem: pct(80)}, planUse{}, gateMemory},
		{"working", on, gateStatus{CPU: pct(1), Mem: pct(1), Working: 2}, planUse{}, gateWorking},
		{"plan", on, room, planUse{Known: true, Highest: 90}, gatePlan},
		{"plan stale", on, room, planUse{Known: true, Highest: 95, Stale: true}, gatePlan},
		{"plan room", on, room, planUse{Known: true, Highest: 89.9}, ""},
		{"no plan reading", on, room, planUse{}, ""},
	} {
		g := gateOf(c.s, c.g, c.u)
		if g.Reason != c.want || g.Open != (c.want == "") || g.Enabled != c.s.Enabled {
			t.Errorf("%s: %+v", c.name, g)
		}
		if g.PlanUnknown != !c.u.Known || (c.u.Known && (g.Plan == nil || *g.Plan != c.u.Highest || g.PlanStale != c.u.Stale)) {
			t.Errorf("%s: plan %+v", c.name, g)
		}
	}
}

func TestDispatchConfig(t *testing.T) {
	dir := t.TempDir()
	c := loadDispatchConfig(dir)
	if got := c.get(); got != defaultDispatchSettings || got.Enabled {
		t.Fatalf("defaults %+v", got)
	}
	for _, bad := range []dispatchSettings{
		{MaxWorking: 0, CPUPercent: 70, MemPercent: 80, PlanPercent: 90},
		{MaxWorking: 9, CPUPercent: 70, MemPercent: 80, PlanPercent: 90},
		{MaxWorking: 2, CPUPercent: 9, MemPercent: 80, PlanPercent: 90},
		{MaxWorking: 2, CPUPercent: 70, MemPercent: 101, PlanPercent: 90},
		{MaxWorking: 2, CPUPercent: 70, MemPercent: 80, PlanPercent: 0},
	} {
		if err := c.set(bad); err != errDispatchSettings {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	want := dispatchSettings{Enabled: true, MaxWorking: 3, CPUPercent: 60, MemPercent: 70, PlanPercent: 80}
	if err := c.set(want); err != nil {
		t.Fatal(err)
	}
	if got := loadDispatchConfig(dir).get(); got != want {
		t.Errorf("read back %+v", got)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(filepath.Join(dir, dispatchSettingsFile)); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("mode %v %v", fi, err)
		}
	}
	// A file that does not hold valid settings is the defaults.
	os.WriteFile(filepath.Join(dir, dispatchSettingsFile), []byte(`{"enabled":true,"maxWorking":50}`), 0o600)
	if got := loadDispatchConfig(dir).get(); got != defaultDispatchSettings {
		t.Errorf("invalid file %+v", got)
	}
	if err := loadDispatchConfig("").set(want); err != errJobsUnavailable {
		t.Errorf("no dir: %v", err)
	}
	var none *dispatchConfig
	if none.get() != (dispatchSettings{}) {
		t.Error("nil config")
	}
}

func TestUnattendedSupport(t *testing.T) {
	if got := unattendedSupport(nil, "claude"); got.start || got.resume {
		t.Errorf("no backend %+v", got)
	}
	// A backend that cannot type into an agent starts nothing.
	if got := unattendedSupport(&fakeMux{}, "claude"); got.start {
		t.Errorf("fake mux %+v", got)
	}
	f := &shellStartFake{taskFakeMux: newTaskFake(t, t.TempDir())}
	for _, kind := range []string{"bash", ""} {
		if got := unattendedSupport(f, kind); got.start || got.resume {
			t.Errorf("%q: %+v", kind, got)
		}
	}
	got := unattendedSupport(f, "claude")
	if got.start != (agentProcSupported && f.Caps().AgentStart) {
		t.Errorf("claude %+v", got)
	}
	if got.resume && !got.start {
		t.Errorf("resume without start %+v", got)
	}
}

// stubUnattended makes every kind startable (and resumable when resume).
func stubUnattended(t *testing.T, resume bool) {
	t.Helper()
	prev := unattendedFor
	unattendedFor = func(Mux, string) unattended { return unattended{start: true, resume: resume} }
	t.Cleanup(func() { unattendedFor = prev })
}

func TestDispatchRoute(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	if code, out := jt.do("view", http.MethodGet, "/api/mux/dispatch", nil); code != http.StatusForbidden {
		t.Errorf("view GET = %d %v", code, out)
	}
	code, out := jt.do("full", http.MethodGet, "/api/mux/dispatch", nil)
	if code != http.StatusOK || out["settings"].(map[string]any)["enabled"] != false || out["gate"].(map[string]any)["reason"] != gateOff || out["canGrant"] != true {
		t.Fatalf("GET = %d %v", code, out)
	}
	on := map[string]any{"enabled": true, "maxWorking": 1, "cpuPercent": 50, "memPercent": 60, "planPercent": 70}
	for _, as := range []string{"socket", "bridge", "view"} {
		if code, out := jt.do(as, http.MethodPut, "/api/mux/dispatch", on); code != http.StatusForbidden {
			t.Errorf("%s PUT = %d %v", as, code, out)
		}
	}
	if jt.agent.dispatch.cfg.get().Enabled {
		t.Fatal("changed by a refused PUT")
	}
	if code, out := jt.do("full", http.MethodPut, "/api/mux/dispatch", map[string]any{"enabled": true}); code != http.StatusBadRequest || out["code"] != "dispatch_invalid" {
		t.Errorf("invalid PUT = %d %v", code, out)
	}
	if code, out := jt.do("full", http.MethodPut, "/api/mux/dispatch", `{"enabled":true,"x":1}`); code != http.StatusBadRequest {
		t.Errorf("unknown field = %d %v", code, out)
	}
	// One JSON value only: a second after it saves nothing.
	two := `{"enabled":true,"maxWorking":1,"cpuPercent":70,"memPercent":80,"planPercent":90} {"enabled":false}`
	if code, out := jt.do("full", http.MethodPut, "/api/mux/dispatch", two); code != http.StatusBadRequest || jt.agent.dispatch.cfg.get().Enabled {
		t.Errorf("two values = %d %v", code, out)
	}
	code, out = jt.do("full", http.MethodPut, "/api/mux/dispatch", on)
	if code != http.StatusOK || out["settings"].(map[string]any)["maxWorking"] != float64(1) {
		t.Fatalf("PUT = %d %v", code, out)
	}
	if g := out["gate"].(map[string]any); g["enabled"] != true || g["reason"] != gateUnmeasured || g["planUnknown"] != true {
		t.Errorf("gate %v", g)
	}
	select {
	case <-jt.agent.dispatch.wakeCh:
	default:
		t.Error("the dispatcher was not woken")
	}
	if code, _ := jt.do("full", http.MethodDelete, "/api/mux/dispatch", nil); code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE = %d", code)
	}
	jt.agent.dispatch = nil
	if code, out := jt.do("full", http.MethodGet, "/api/mux/dispatch", nil); code != http.StatusServiceUnavailable && out["code"] != "jobs_unavailable" {
		t.Errorf("no dispatcher = %d %v", code, out)
	}
}

// A Codex whose rollout has not grown for 10 minutes waits on the user.
func TestCodexQuiet(t *testing.T) {
	jt := newJobsTest(t)
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	os.WriteFile(path, []byte("{}\n"), 0o600)
	jt.f.mu.Lock()
	jt.f.session.Agent, jt.f.session.Rollout = "codex", path
	jt.f.mu.Unlock()
	if jt.agent.codexQuiet("w1:pa") {
		t.Error("a fresh rollout is quiet")
	}
	old := time.Now().Add(-codexQuietFor - time.Minute)
	os.Chtimes(path, old, old)
	if !jt.agent.codexQuiet("w1:pa") {
		t.Error("an old rollout is not quiet")
	}
	os.Remove(path)
	if jt.agent.codexQuiet("w1:pa") {
		t.Error("a missing rollout is quiet")
	}
}
