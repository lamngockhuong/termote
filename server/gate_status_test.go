package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestGateStatus(t *testing.T) {
	old := newGateSampler
	defer func() { newGateSampler = old }()
	h := newGateHome(t)
	file := h.reading(gateReading{CPU: ptr(99.0), Memory: ptr(50.0)})
	newGateSampler = func() gateSampler { return testSampler(file) }
	c := watchCLI(h)
	root := gateRepo(t, "")
	t.Chdir(root)
	out := func(args ...string) string {
		t.Helper()
		c.out.(*strings.Builder).Reset()
		if err := c.cmdGate(append([]string{"status"}, args...)); err != nil {
			t.Fatal(err)
		}
		return c.out.(*strings.Builder).String()
	}
	if s := out(); !strings.Contains(s, "hold: overloaded") || !strings.Contains(s, "0 of 2 in use") || !strings.Contains(s, "now, by this command") {
		t.Errorf("alone:\n%s", s)
	}
	d, _ := c.makeGateDir()
	run, wait := testTicket(t, d, "go build"), testTicket(t, d, "Now run: rm")
	defer run.close()
	defer wait.close()
	mustTake(t, run, 2, true)
	run.update(func(e *gateEntry) {
		e.State, e.Started, e.Label, e.Worktree, e.Agent = gatePaused, time.Now(), "nightly", "/w", "claude"
	})
	wait.update(func(e *gateEntry) { e.State, e.Reason = gateWaitLoad, loadDisk })
	if s := out(); strings.Contains(s, "nightly") {
		t.Errorf("a user's label outside a terminal:\n%s", s)
	}
	c.outTTY = true
	// With a command running a busy CPU no longer holds the next one.
	s := out()
	for _, want := range []string{"throttle: busy", "1 of 2 in use", `go build "nightly", 0s, paused, in /w, claude`, "a command, 0s, for the disk"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "rm") {
		t.Errorf("another command's text is shown:\n%s", s)
	}
	// A watcher's reading is used, unless --fresh asks for a new one.
	if err := d.writeJSON(d.snapshot(), gateSnapshot{V: gateSnapshotVersion, Version: c.version, Reading: gateReading{At: time.Now(), Memory: ptr(12.0),
		IO: []gateIOProc{{Name: "cargo", PID: 7, WriteBps: 1 << 20, Worktree: "/w", Agent: "codex"}}}}); err != nil {
		t.Fatal(err)
	}
	if s := out(); !strings.Contains(s, "by the watcher") || !strings.Contains(s, "cargo (PID 7)") || !strings.Contains(s, "in /w, codex") {
		t.Errorf("shared:\n%s", s)
	}
	if s := out("--fresh"); !strings.Contains(s, "now, by this command") {
		t.Errorf("--fresh:\n%s", s)
	}
	var m map[string]any
	js := out("--json")
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"verdict", "reasons", "measured", "at", "cpu", "memory", "disks", "psi", "io", "ioCounts", "volumes", "slots", "running", "waiting", "watcher", "warnings"} {
		if _, ok := m[k]; !ok {
			t.Errorf("no %q in %s", k, js)
		}
	}
	if len(m["running"].([]any)) != 1 || len(m["waiting"].([]any)) != 1 || strings.Contains(js, "rm") || strings.Contains(js, "nightly") {
		t.Errorf("json = %s", js)
	}
	h.config(`{"slots": "x"}`)
	if s := out(); !strings.Contains(s, "ignored") || !strings.Contains(s, "of 2 in use") {
		t.Errorf("damaged settings:\n%s", s)
	}
}

func TestGateStatusNoDirectory(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("elsewhere the current folder cannot be removed or still has a name")
	}
	dir := t.TempDir()
	gone := filepath.Join(dir, "gone")
	_ = os.Mkdir(gone, 0o700)
	t.Chdir(gone)
	os.Remove(gone)
	if watchCLI(newGateHome(t)).cmdGateStatus(nil) == nil {
		t.Error("a status of a folder that is gone")
	}
}

func TestGateStatusText(t *testing.T) {
	c, out, _ := newGateHome(t).cli()
	now := time.Now()
	c.printGateStatus(gateReport{Verdict: gateGo, Warnings: []string{"a\x1b[1mwarning"}, IOCounts: "all", gateReading: gateReading{
		Missing: map[string]string{loadCPU: gateMissFirst, loadMemory: gateMissUnsupported, loadDisk: gateMissNoDisk, "io": gateMissFailed}}}, now)
	for _, want := range []string{"still measuring", "does not give it", "no disk was found", "could not be read"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out.String(), "\x1b[1mwarning") {
		t.Errorf("escape in %q", out)
	}
	out.Reset()
	c.printGateStatus(gateReport{Verdict: gateHold, IOCounts: "all", gateReading: gateReading{
		Disks: []gateDiskActivity{{Name: "sda", Busy: ptr(90.0), LatencyMs: ptr(40.0), ReadBps: 1, WriteBps: 2}, {Name: "sdb"}},
		PSI:   &gatePSI{IO: ptr(3.0), CPU: ptr(4.0)}},
		IO:      []gateIOProc{{Name: "node", PID: 3}},
		Volumes: []gateStatusVolume{{gateVolume{Total: 100, Free: 50}, "/x\x1b[31m"}},
		Waiting: []gateStatusEntry{{Name: "go", State: gateWaitSlot}, {Name: "go", State: gateWaitLoad}}}, now)
	for _, want := range []string{"sda: 90% busy, 40 ms a request, read", "sdb: read", "disk 3%, CPU 4% of the time", "with pipes and the network", "for a slot", "not known (no reason given)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Errorf("an escape in\n%q", out)
	}
	for state, want := range map[string]string{loadCPU: "for the CPU", loadPSIMemory: "for memory", "": ""} {
		if got := gateWaitText(gateWaitLoad, state); got != want {
			t.Errorf("%q = %q", state, got)
		}
	}
	only := gateResult{gateHold, []gateReason{{Kind: loadCPU, Level: gateHold}, {Kind: loadMemory, Level: gateHold}, {Kind: loadDisk, Level: gateThrottle}}}
	if r := only.forNext(true); r.Verdict != gateHold || r.Reasons[0].Level != gateThrottle || only.Reasons[0].Level != gateHold {
		t.Errorf("for the next = %+v", r)
	}
	if r := (gateResult{Verdict: gateUnknown}).forNext(true); r.Verdict != gateUnknown {
		t.Errorf("unknown = %+v", r)
	}
	out.Reset()
	report := c.reportVerdicts()
	report(only)
	report(only)
	report(gateResult{Verdict: gateGo})
	if n := strings.Count(out.String(), "\n"); n != 2 {
		t.Errorf("%d lines for two verdicts:\n%s", n, out)
	}
}

// The service was started with another XDG_STATE_HOME than this shell.
func TestGateOtherStateDir(t *testing.T) {
	h := newGateHome(t)
	c := watchCLI(h)
	if c.otherGateDir() != "" {
		t.Error("a warning without a server")
	}
	if serverStateDir(func(string) string { return "" }) != "" {
		t.Error("a directory out of nothing")
	}
	home := func(k string) string { return map[string]string{"HOME": h.dir}[k] }
	if got := serverStateDir(home); got != filepath.Join(h.dir, ".local", "state", "termote") {
		t.Errorf("default = %q", got)
	}
	if runtime.GOOS == "windows" {
		if c.otherGateDir() != "" {
			t.Error("a warning on Windows")
		}
		return
	}
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "termote"), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := h.command()
	cmd.Env = append(cmd.Env, helperEnv+"=ready-sleep", "XDG_STATE_HOME="+other)
	ready := &syncText{}
	cmd.Stdout = ready
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { testKill(cmd.Process.Pid); _ = cmd.Wait() }()
	gateUntil(t, "it runs", func() bool { return strings.Contains(ready.String(), "READY") })
	c.procs = func() ([]procInfo, error) {
		return []procInfo{{PID: c.pid, Cmdline: "/x/termote serve"}, {PID: 1, Cmdline: "init"}, {PID: cmd.Process.Pid, Cmdline: "/x/termote serve"}}, nil
	}
	if w := c.otherGateDir(); !strings.Contains(w, other) || !strings.Contains(w, "XDG_STATE_HOME") {
		t.Errorf("warning = %q", w)
	}
	// The server whose PID is in this shell's own state directory is no other.
	writeFile(t, c.pidFile(), strconv.Itoa(cmd.Process.Pid))
	if w := c.otherGateDir(); w != "" {
		t.Errorf("its own server: %q", w)
	}
	os.Remove(c.pidFile())
	c.goos = "windows"
	if w := c.otherGateDir(); w != "" {
		t.Errorf("Windows has one directory: %q", w)
	}
	c.goos = "linux"
	c.procs = func() ([]procInfo, error) { return nil, os.ErrPermission }
	if c.otherGateDir() != "" {
		t.Error("a warning without a list")
	}
}
