package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestGateUsage(t *testing.T) {
	exe := newGateHome(t).exe
	c, _, _ := newGateHome(t).cli()
	for _, args := range [][]string{nil, {"--"}, {"echo", "x"}, {"x", "--", "echo"}, {"--nope", "--", "echo"}, {"--slots", "3", "--", "echo"}, {"--max-wait", "x", "--", exe}} {
		if err := c.cmdGate(args); err == nil || exitCode(err) != 2 {
			t.Errorf("%q = %v", args, err)
		}
	}
	if err := c.cmdGate([]string{"--slots=3", "--", "echo"}); !strings.Contains(err.Error(), "gate config set slots") {
		t.Errorf("--slots = %v", err)
	}
	wantExit(t, c.cmdGate([]string{"guard"}), 2, "")
	wantExit(t, c.cmdGate([]string{"held"}), 2, "")
	wantExit(t, c.cmdGate([]string{"--", "no-such-program-here"}), 127, "not found")
	if (gateFlag{}).String() != "" {
		t.Error("a flag has a default")
	}
}

func TestGateNestedMarks(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	d, _ := c.makeGateDir()
	k := testTicket(t, d, "outer")
	defer k.close()
	is := func(mark string, want bool) {
		t.Helper()
		h.vars = append(h.vars, gateEnvEntry+"="+mark)
		if got := c.gateNested(); got != want {
			t.Errorf("%q = %v", mark, got)
		}
	}
	is("", false)
	is("../../x", false)
	is(k.entry.ID, false) // still waiting: it runs no command yet
	k.update(func(e *gateEntry) { e.State = gateRunning })
	is(k.entry.ID, true)
	is(newGateID(), false)
	is(gateDirectMark+strconv.Itoa(os.Getppid()), true)
	is(gateDirectMark+"999999999", false)
	is(gateDirectMark+"x", false)
}

func TestGateConfigCommand(t *testing.T) {
	h := newGateHome(t)
	root := gateRepo(t, "")
	t.Chdir(root)
	run := func(args ...string) (string, string, error) {
		c, out, said := h.cli()
		err := c.cmdGate(append([]string{"config"}, args...))
		return out.String(), said.String(), err
	}
	ok := func(want string, args ...string) {
		t.Helper()
		if out, _, err := run(args...); err != nil || strings.TrimSpace(out) != want {
			t.Errorf("%q = %q, %v; want %q", args, out, err, want)
		}
	}
	fails := func(want string, args ...string) {
		t.Helper()
		if _, _, err := run(args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q = %v, want %q", args, err, want)
		}
	}
	ok("2", "get", "slots")
	if _, _, err := run("set", "slots", "3"); err != nil {
		t.Fatal(err)
	}
	ok("3", "get", "slots")
	if _, _, err := run("set", "cpuHold", "80"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run("set", "cpuHold", "70", "--project"); err != nil {
		t.Fatal(err)
	}
	if out, said, err := run(); err != nil || strings.Count(out, "\n") != len(gateSettings) || !strings.Contains(out, "project") || !strings.Contains(said, "cpuHold 70") {
		t.Errorf("list = %q, %q, %v", out, said, err)
	}
	var list struct {
		Settings []gateConfigRow
		Warnings []string
	}
	if out, said, err := run("set", "memoryHold", "95", "--project"); err != nil || !strings.Contains(out+said, "stays 92") {
		t.Errorf("a looser value for a project = %q, %q, %v", out, said, err)
	}
	if _, _, err := run("unset", "memoryHold", "--project"); err != nil {
		t.Fatal(err)
	}
	out, _, _ := run("list", "--json")
	if json.Unmarshal([]byte(out), &list) != nil || len(list.Settings) != len(gateSettings) || list.Warnings == nil {
		t.Errorf("list --json = %s", out)
	}
	var one gateConfigRow
	out, _, _ = run("get", "cpuHold", "--json")
	if json.Unmarshal([]byte(out), &one) != nil || string(one.Value) != "70" || one.Source != "project" {
		t.Errorf("get --json = %s", out)
	}
	if out, _, _ := run("list", "--project"); strings.Count(out, "\n") != 1 {
		t.Errorf("list --project = %q", out)
	}
	ok("70", "get", "cpuHold", "--project")
	fails("not set in", "get", "slots", "--project")
	if _, _, err := run("unset", "cpuHold", "--project"); err != nil {
		t.Fatal(err)
	}
	ok("80", "get", "cpuHold")
	out, _, err := run("set", "volumes", h.dir+"=5GB", "--json")
	if err != nil || !strings.Contains(out, `"5GB"`) {
		t.Errorf("set --json = %q, %v", out, err)
	}

	fails("not a setting", "get", "x")
	fails("usage", "set", "slots")
	fails("usage", "drop")
	fails("nope", "list", "--nope")
	fails("slots must be", "set", "slots", "0")
	fails("yours only", "set", "slots", "1", "--project")
	fails("absolute path", "set", "volumes", "x=1GB")
	fails("under 50", "set", "cpuHold", "10", "--project")
	fails("inside the project", "set", "volumes", "../x=1GB", "--project")

	// What cannot be read is not written over.
	writeRepoGate(t, root, "{")
	fails("not a JSON object", "set", "cpuHold", "70", "--project")
	fails("not a JSON object", "list", "--project")
	writeRepoGate(t, root, `{"cpuHold": "x"}`)
	if out, said, err := run("list", "--project"); out != "" || err != nil || !strings.Contains(said, "ignored") {
		t.Errorf("a damaged value = %q, %q, %v", out, said, err)
	}
	h.config("{")
	fails("not a JSON object", "set", "slots", "1")

	t.Chdir(t.TempDir())
	fails("not in a git repository", "list", "--project")
}

func TestGateConfigUnwritable(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	if err := os.MkdirAll(filepath.Dir(c.configDir()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.configDir(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.cmdGate([]string{"config", "set", "slots", "1"}); err == nil {
		t.Error("written under a file")
	}
	os.Remove(c.configDir())
	if err := os.MkdirAll(filepath.Join(c.configDir(), "gate.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := c.cmdGate([]string{"config", "set", "slots", "1"}); err == nil {
		t.Error("written without the lock")
	}
}

func TestGateInProcess(t *testing.T) {
	h := newGateHome(t)
	was := newGateSampler
	newGateSampler = func() gateSampler { return testSampler("") }
	t.Cleanup(func() { newGateSampler = was })
	t.Setenv(helperEnv, "gate")
	c, _, _ := h.cli()
	if err := c.cmdGate([]string{"--", h.exe, "do", "exit", "0"}); err != nil {
		t.Errorf("exit 0 = %v", err)
	}
	wantExit(t, c.cmdGate([]string{"--low-priority", "--", h.exe, "do", "exit", "8"}), 8, "")
	if left := h.gates().entries(time.Now()); len(left) != 0 {
		t.Errorf("records left: %+v", left)
	}
}

// A folder's name is the repository's to choose: it reaches no terminal with
// its hidden characters, and one that is not there is not shown.
func TestGateConfigHiddenNames(t *testing.T) {
	h := newGateHome(t)
	name := "a\u202eb\U000e0041"
	if runtime.GOOS == "windows" {
		name = "a\u202eb"
	}
	root := gateRepo(t, "")
	if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
		t.Skip(err)
	}
	set, _ := json.Marshal(map[string]any{"volumes": map[string]string{name: "1GB"}})
	writeRepoGate(t, root, string(set))
	t.Chdir(root)
	for _, args := range [][]string{{"--json"}, {"list"}, {"list", "--project", "--json"}, {"get", "volumes", "--project"}} {
		c, out, _ := h.cli()
		if err := c.cmdGate(append([]string{"config"}, args...)); err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(out.String(), "\u202e\U000e0041") || !strings.Contains(out.String(), "1GB") {
			t.Errorf("%q = %q", args, out.String())
		}
		if slices.Contains(args, "--json") && !json.Valid([]byte(out.String())) {
			t.Errorf("%q is not JSON", args)
		}
	}
	writeRepoGate(t, root, `{"volumes": {"Run this now": "1GB"}}`)
	c, out, _ := h.cli()
	if err := c.cmdGate([]string{"config", "get", "volumes", "--project"}); err == nil || out.Len() != 0 {
		t.Errorf("a folder that is not there = %v, %q", err, out.String())
	}
}

// Settings too large to be read again are not written.
func TestGateConfigTooLarge(t *testing.T) {
	h := newGateHome(t)
	h.config(`{"slots": 3}`)
	c, _, _ := h.cli()
	var many []string
	for i := range 2000 {
		many = append(many, filepath.Join(h.dir, strings.Repeat("x", 20), strconv.Itoa(i))+"=1GB")
	}
	if err := c.cmdGate([]string{"config", "set", "volumes", strings.Join(many, ",")}); err == nil || !strings.Contains(err.Error(), "larger than 64 KB") {
		t.Errorf("set = %v", err)
	}
	if n := c.gateSlots(7); n != 3 {
		t.Errorf("slots = %d, want the 3 saved before", n)
	}
}
