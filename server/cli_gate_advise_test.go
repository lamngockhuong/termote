package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// adviceHome is a home on adviceHardware whose history holds rows, dated back
// from the last noon, so that what is seconds apart is of one day.
func adviceHome(t *testing.T, rows []gateHistoryRow) *gateHome {
	t.Helper()
	old := gateHardware
	gateHardware = func() hardware { return adviceHardware }
	t.Cleanup(func() { gateHardware = old })
	h := newGateHome(t)
	c, _, _ := h.cli()
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	const day = 24 * time.Hour
	ahead := time.Now().Add(-day / 2).Truncate(day).Add(day / 2).Sub(adviceNow)
	var text []byte
	for _, r := range rows {
		r.At = r.At.Add(ahead)
		if r.Admitted != nil {
			r.Admitted = new(r.Admitted.Add(ahead))
		}
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		text = append(append(text, b...), '\n')
	}
	if err := os.WriteFile(d.historyFile(), text, 0o600); err != nil {
		t.Fatal(err)
	}
	return h
}

func adviseIn(h *gateHome, args ...string) (string, string, error) {
	c := watchCLI(h)
	err := c.cmdGate(append([]string{"advise"}, args...))
	return c.out.(*strings.Builder).String(), c.errOut.(*strings.Builder).String(), err
}

func TestGateAdviseCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	disk := func(i int, r *gateHistoryRow) {
		if i < 10 {
			r.LoadWaitMs = map[string]int64{loadDisk: 30000, loadPSIIO: 10000}
		}
	}
	for name, x := range map[string]struct {
		rows   []gateHistoryRow
		action string
		says   []string
	}{
		"raise": {advised(30, 3, firsts(10, waitedIdle), disk), gateRaise, []string{"Raise: try 3 slots instead of 2", "30 on 3 days", "10 (33%) for a slot, half of them up to 1m",
			"100% of 10 measured waits", "60% of the time for a slot, 40% of the time for the disk", "\nTo change it: termote gate config set slots 3\n"}},
		"lower":        {advised(30, 3, firsts(5, shortOfMemory)), gateLower, []string{"Lower: try 1 slot instead of 2", "other programs included", "short during 5 of 5 commands", "config set slots 1\n"}},
		"keep":         {advised(30, 3), gateKeep, []string{"Keep 2 slots", "do not call for a change", "up to 40% of memory"}},
		"not enough":   {nil, gateNotEnough, []string{"Not enough yet", "30 commands on 3 days", "0 on 0 days"}},
		"not measured": {advised(30, 3, func(_ int, r *gateHistoryRow) { r.Running = nil }), gateNotMeasured, []string{"Not measured", "termote gate watch", "this state directory", "checks of jobs"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := adviceHome(t, x.rows)
			h.config(`{"slots": 2, "maxWait": "20m"}`)
			c, _, _ := h.cli()
			before, _ := os.ReadFile(c.gateConfigFile())
			out, said, err := adviseIn(h)
			if err != nil || said != "" {
				t.Fatalf("%v, %q", err, said)
			}
			for _, want := range x.says {
				if !strings.Contains(out, want) {
					t.Errorf("no %q in\n%s", want, out)
				}
			}
			if x.action != gateRaise && x.action != gateLower && strings.Contains(out, "config set") {
				t.Errorf("a command without advice:\n%s", out)
			}
			out, _, err = adviseIn(h, "--json")
			var a gateAdvice
			if err != nil || json.Unmarshal([]byte(out), &a) != nil || a.Action != x.action || a.Slots != 2 || strings.Contains(out, "go build") {
				t.Errorf("--json = %s, %v", out, err)
			}
			if after, _ := os.ReadFile(c.gateConfigFile()); string(after) != string(before) {
				t.Errorf("the settings were changed: %s", after)
			}
		})
	}
}

// Neither a project nor the shell changes what is said of the machine.
func TestGateAdviseOwnSettingsOnly(t *testing.T) {
	h := adviceHome(t, advised(30, 3, firsts(10, waitedIdle)))
	h.config(`{"slots": 2}`)
	t.Chdir(gateRepo(t, `{"memoryThrottle": 50, "slots": 9}`))
	h.vars = append(h.vars, "TERMOTE_GATE_MEMORY_THROTTLE=50")
	out, said, err := adviseIn(h)
	if err != nil || said != "" || !strings.Contains(out, "try 3 slots") {
		t.Errorf("in a project = %q, %q, %v", out, said, err)
	}
	h.config(`{"slots": 2, "memoryThrottle": 50}`)
	if out, _, _ := adviseIn(h); !strings.Contains(out, "Keep 2") {
		t.Errorf("with the user's own threshold = %q", out)
	}
}

func TestGateAdviseFails(t *testing.T) {
	t.Chdir(t.TempDir())
	h := adviceHome(t, nil)
	fails := func(want string, code int, args ...string) {
		t.Helper()
		if out, _, err := adviseIn(h, args...); err == nil || exitCode(err) != code || !strings.Contains(err.Error(), want) || out != "" {
			t.Errorf("%q = %q, %v; want %q", args, out, err, want)
		}
	}
	fails("usage", 2, "now")
	fails("nope", 2, "--nope")
	fails("on that machine itself", 2, "--machine", "pi")
	fails("on that machine itself", 2, "--all-machines")

	h.config("{")
	fails("not a JSON object", 1)
	h.config("{}")

	// Settings that hang are no reason to judge by the defaults.
	hang := func(n int) {
		machineLooks.mu.Lock()
		defer machineLooks.mu.Unlock()
		machineLooks.stuck["the gate's own settings"] += n
	}
	hang(1)
	fails("your settings of the gate gave no answer in time", 1)
	hang(-1)

	d := h.gates()
	lock, err := tryStateLock(filepath.Join(string(d), "history.lock"))
	if err != nil {
		t.Fatal(err)
	}
	fails("try again", 1)
	closeGateLock(lock)
	if err := os.Remove(d.historyFile()); err != nil {
		t.Fatal(err)
	}
	if out, _, err := adviseIn(h); err != nil || !strings.Contains(out, "Not enough") {
		t.Errorf("without a history = %q, %v", out, err)
	}
	if err := os.Mkdir(d.historyFile(), 0o700); err != nil {
		t.Fatal(err)
	}
	fails("cannot be read", 1)
}

// Behind the -- it is a program like any other.
func TestGateAdviseIsAProgramToo(t *testing.T) {
	c, _, _ := newGateHome(t).cli()
	wantExit(t, c.cmdGate([]string{"--", "advise"}), 127, "not found")
}

func TestGateWaitShares(t *testing.T) {
	if s := gateWaitShares(nil); s != "" {
		t.Errorf("nothing = %q", s)
	}
	s := gateWaitShares(map[string]int64{tallySlot: 1, loadCPU: 900, loadSpace: 99, loadMemory: 0})
	if want := "90% of the time for the CPU, 10% of the time for another reason"; s != want {
		t.Errorf("shares = %q, want %q", s, want)
	}
}
