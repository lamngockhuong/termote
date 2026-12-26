package main

import (
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestGateHardwareContainer(t *testing.T) {
	const gb = 1 << 30
	host := hardware{32, 64 * gb}
	v2 := map[string]string{"cpu.max": "max 100000", "cpuset.cpus.effective": "0-31", "memory.max": "max", "memory.current": "1"}
	with := func(base map[string]string, kv ...string) map[string]string {
		out := map[string]string{}
		for k, v := range base {
			out[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			out[kv[i]] = kv[i+1]
		}
		return out
	}
	v1 := map[string]string{"cpu/cpu.cfs_quota_us": "-1", "cpu/cpu.cfs_period_us": "100000", "cpuset/cpuset.cpus": "0-31",
		"memory/memory.limit_in_bytes": "9223372036854771712", "memory/memory.usage_in_bytes": "1"}
	for name, x := range map[string]struct {
		files map[string]string
		want  hardware
	}{
		"no limit":          {v2, host},
		"quota":             {with(v2, "cpu.max", "150000 100000"), hardware{2, 64 * gb}},
		"cpuset":            {with(v2, "cpuset.cpus.effective", "0,1"), hardware{2, 64 * gb}},
		"the least counts":  {with(v2, "cpu.max", "800000 100000", "cpuset.cpus.effective", "0-3,8"), hardware{5, 64 * gb}},
		"memory":            {with(v2, "memory.max", "8589934592"), hardware{32, 8 * gb}},
		"memory use unread": {map[string]string{"cpu.max": "max 100000", "memory.max": "8589934592"}, hardware{32, 8 * gb}},
		"damaged":           {with(v2, "cpu.max", "x", "cpuset.cpus.effective", "3-1"), host},
		"v1 no limit":       {v1, host},
		"v1":                {with(v1, "cpu/cpu.cfs_quota_us", "200000", "memory/memory.limit_in_bytes", "4294967296"), hardware{2, 4 * gb}},
		"v1 cpuset":         {with(v1, "cpuset/cpuset.cpus", "4-6"), hardware{3, 64 * gb}},
		"no files":          {nil, hardware{}},
		"cpuset alone":      {map[string]string{"cpuset.cpus.effective": "0-1"}, hardware{}},
		"no CPU limit file": {map[string]string{"cpuset.cpus.effective": "0-1", "memory.max": "max"}, hardware{2, 64 * gb}},
	} {
		root := t.TempDir()
		for f, s := range x.files {
			_ = os.MkdirAll(filepath.Dir(filepath.Join(root, f)), 0o700)
			if err := os.WriteFile(filepath.Join(root, f), []byte(s+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := containerHardware(root, host); got != x.want {
			t.Errorf("%s = %+v, want %+v", name, got, x.want)
		}
	}
	if got := containerHardware(t.TempDir(), hardware{}); got != (hardware{}) {
		t.Errorf("of an unknown machine = %+v", got)
	}
}

func TestGateHardwareProcStat(t *testing.T) {
	if n := countProcStatCPUs([]byte("cpu  1 2\ncpu0 1\ncpu1 1\ncpu10 1\ncpufreq 1\nintr 5\n")); n != 3 {
		t.Errorf("CPUs = %d", n)
	}
}

// Every process gives the same number, however few CPUs it may use itself.
func TestGateHardwareSame(t *testing.T) {
	if os.Getenv("GATE_TEST_HARDWARE") != "" {
		h := readHardware(scopeHost, "")
		if h.cpus < 1 || h.memory < 1<<28 {
			t.Errorf("hardware = %+v", h)
		}
		t.Logf("counted %d", h.cpus)
		return
	}
	h := readHardware(scopeHost, "")
	if h.cpus < runtime.NumCPU() || h.memory < 1<<28 {
		t.Fatalf("hardware = %+v with %d CPUs for this process", h, runtime.NumCPU())
	}
	taskset, err := exec.LookPath("taskset")
	if err != nil {
		t.Skip("no taskset")
	}
	cmd := exec.Command(taskset, "-c", "0", os.Args[0], "-test.run=^TestGateHardwareSame$", "-test.v")
	cmd.Env = append(os.Environ(), "GATE_TEST_HARDWARE=1", "GOMAXPROCS=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Skipf("taskset: %v", err) // CPU 0 may not be this process's
	}
	if want := "counted " + strconv.Itoa(h.cpus) + "\n"; !strings.Contains(string(out), want) {
		t.Errorf("on one CPU: %s, want %s", out, want)
	}
}

func TestGateDefaultSlots(t *testing.T) {
	const gb = 1 << 30
	for _, x := range []struct {
		h    hardware
		want int
	}{
		{hardware{4, 8 * gb}, 2},
		{hardware{12, 19 * gb}, 3},
		{hardware{16, 16 * gb}, 2},
		{hardware{32, 64 * gb}, 6},
		{hardware{1, gb / 2}, 2},
		{hardware{15, 64 * gb}, 3},
		{hardware{64, 24*gb - 1}, 3},
		{hardware{64, 24 * gb}, 4},
		{hardware{512, math.MaxUint64}, 6},
		{hardware{}, 2},
		{hardware{32, 0}, 2},
		{hardware{0, 64 * gb}, 2},
	} {
		if n := x.h.slots(); n != x.want {
			t.Errorf("%+v = %d, want %d", x.h, n, x.want)
		}
	}
}

// Every place that needs the number of a user who set none takes the same one.
func TestGateDefaultSlotsEverywhere(t *testing.T) {
	old := gateHardware
	gateHardware = func() hardware { return hardware{20, 64 << 30} }
	defer func() { gateHardware = old }()
	h := newGateHome(t)
	c, _, _ := h.cli()
	set, err := c.resolveGate("", nil)
	if err != nil || set.cfg.Slots != 5 || set.source["slots"] != "default" {
		t.Errorf("settings = %d from %s, %v", set.cfg.Slots, set.source["slots"], err)
	}
	if n := c.gateSlots(7); n != 5 {
		t.Errorf("a waiting gate = %d", n)
	}
	if n := gateDefaults().Slots; n != 5 {
		t.Errorf("without settings = %d", n)
	}
	s, err := (&checkGate{c}).wait(t.Context(), t.TempDir(), nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if n := s.hist.row.Slots; n == nil || *n != 5 {
		t.Errorf("a check = %v", n)
	}
	h.config(`{"slots": 2}`)
	if set, _ = c.resolveGate("", nil); set.cfg.Slots != 2 || c.gateSlots(7) != 2 {
		t.Errorf("set = %d, %d", set.cfg.Slots, c.gateSlots(7))
	}
}
