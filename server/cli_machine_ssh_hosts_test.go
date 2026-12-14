package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func sshHostsJSON(t *testing.T, tc *testCLI) []string {
	t.Helper()
	tc.stdout.Reset()
	if err := tc.cmdMachine([]string{"ssh-hosts", "--json"}); err != nil {
		t.Fatalf("%v", err)
	}
	var res struct {
		Hosts []string `json:"hosts"`
	}
	if err := json.Unmarshal(tc.stdout.Bytes(), &res); err != nil || res.Hosts == nil {
		t.Fatalf("%v: %s", err, tc.stdout)
	}
	return res.Hosts
}

// The names only, in ssh's order, each once: patterns, negations, names the
// alias check refuses and machines already added are left out; Include
// follows ~, relative paths under ~/.ssh and globs.
func TestMachineSSHHosts(t *testing.T) {
	tc := newTestCLI(t, runtime.GOOS)
	if got := sshHostsJSON(t, tc); len(got) != 0 {
		t.Fatalf("no config: %v", got)
	}
	dir := filepath.Join(tc.home, ".ssh")
	writeFile(t, filepath.Join(dir, "config"), strings.Join([]string{
		"# comment",
		"Host pi box.local",
		"  HostName 192.168.1.2",
		"  User secret-user",
		"Host *.corp !bad dev? *",
		"host=Laughtale",
		"HOST = \"quoted\" -opt laughtale # same name, other case",
		"Match host x",
		"Include conf.d/*.conf ~/extra missing",
		"Host after",
	}, "\n"))
	writeFile(t, filepath.Join(dir, "conf.d", "b.conf"), "Host bee\n")
	writeFile(t, filepath.Join(dir, "conf.d", "a.conf"), "Host ay\nInclude loop\n")
	writeFile(t, filepath.Join(dir, "loop"), "Host looped\nInclude loop\n")
	writeFile(t, filepath.Join(tc.home, "extra"), "Host extra\n")
	want := []string{"pi", "box.local", "Laughtale", "quoted", "ay", "looped", "bee", "extra", "after"}
	if got := sshHostsJSON(t, tc); !reflect.DeepEqual(got, want) {
		t.Fatalf("hosts %v, want %v", got, want)
	}
	if err := saveMachines(tc.machinesFile(), []machineRecord{{ID: "0123456789abcdef", Label: "Pi", Alias: "PI", RemoteExe: "/opt/termote/termote", SocketDir: "/run/termote", AddedAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if got := sshHostsJSON(t, tc); !reflect.DeepEqual(got, want[1:]) {
		t.Errorf("after add: %v", got)
	}
	tc.stdout.Reset()
	if err := tc.cmdMachine([]string{"ssh-hosts"}); err != nil || !strings.Contains(tc.stdout.String(), "  box.local\n") || strings.Contains(tc.stdout.String(), "192.168") {
		t.Errorf("text: %v\n%s", err, tc.stdout)
	}
	if err := tc.cmdMachine([]string{"ssh-hosts", "extra"}); err == nil {
		t.Error("an argument was taken")
	}
}

func TestMachineSSHHostsBounded(t *testing.T) {
	tc := newTestCLI(t, runtime.GOOS)
	var b strings.Builder
	for i := range sshHostsMax + 10 {
		fmt.Fprintf(&b, "Host h%d\n", i)
	}
	writeFile(t, filepath.Join(tc.home, ".ssh", "config"), b.String())
	if got := sshHostsJSON(t, tc); len(got) != sshHostsMax || got[0] != "h0" {
		t.Errorf("%d hosts, first %v", len(got), got[:1])
	}
	tc.stdout.Reset()
	writeFile(t, filepath.Join(tc.home, ".ssh", "config"), "")
	if err := tc.cmdMachine([]string{"ssh-hosts"}); err != nil || !strings.Contains(tc.stdout.String(), "None") {
		t.Errorf("none: %v %s", err, tc.stdout)
	}
}

func TestSSHConfigLine(t *testing.T) {
	for _, c := range []struct {
		line, key string
		args      []string
	}{
		{"", "", nil},
		{"  # x", "", nil},
		{"Host", "host", nil},
		{"Host a\tb", "host", []string{"a", "b"}},
		{"Host=a", "host", []string{"a"}},
		{`Include "my dir/x" y`, "include", []string{"my dir/x", "y"}},
		{`Host "open`, "host", nil},
		{"Host a #c d", "host", []string{"a"}},
		{"Host a#b", "host", []string{"a#b"}},
		{`Include 'my dir/x' my\ dir/y "a'b" 'c"d'`, "include", []string{"my dir/x", "my dir/y", "a'b", `c"d`}},
		{`Include "q\"x" \\ a\b ""`, "include", []string{`q"x`, `\`, `a\b`}},
		{`Host 'open`, "host", nil},
	} {
		key, args := sshConfigLine(c.line)
		if key != c.key || !reflect.DeepEqual(args, c.args) {
			t.Errorf("%q: %q %q, want %q %q", c.line, key, args, c.key, c.args)
		}
	}
}

// An absolute Include, ~ alone, a bad glob and a directory read nothing
// else; a bad flag and an unreadable machines file are refused.
func TestMachineSSHHostsEdges(t *testing.T) {
	tc := newTestCLI(t, runtime.GOOS)
	abs := filepath.Join(t.TempDir(), "abs.conf")
	writeFile(t, abs, "Host absolute\n")
	writeFile(t, filepath.Join(tc.home, ".ssh", "config"), "Include \""+abs+"\" ~ [ conf.d\nHost last\n")
	writeFile(t, filepath.Join(tc.home, ".ssh", "conf.d", "x"), "Host inside\n")
	if got := sshHostsJSON(t, tc); !reflect.DeepEqual(got, []string{"absolute", "last"}) {
		t.Errorf("hosts %v", got)
	}
	// A file it cannot open gives none
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		locked := filepath.Join(tc.home, ".ssh", "locked")
		writeFile(t, locked, "Host locked\n")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(tc.home, ".ssh", "config"), "Include locked\nHost last\n")
		if got := sshHostsJSON(t, tc); !reflect.DeepEqual(got, []string{"last"}) {
			t.Errorf("locked: %v", got)
		}
	}
	if err := tc.cmdMachine([]string{"ssh-hosts", "--bogus"}); err == nil {
		t.Error("a bad flag was taken")
	}
	writeFile(t, tc.machinesFile(), "not json")
	if err := tc.cmdMachine([]string{"ssh-hosts", "--json"}); err == nil {
		t.Error("an unreadable machines file was ignored")
	}
}

// A file over the limit is read without its cut last line; Include
// patterns that match nothing still use up the budget.
func TestMachineSSHHostsLimits(t *testing.T) {
	tc := newTestCLI(t, runtime.GOOS)
	cfg := filepath.Join(tc.home, ".ssh", "config")
	pad := strings.Repeat("#", sshConfigFileMax-len("Host first\n")-len("Host pro")) + "\n"
	writeFile(t, cfg, "Host first\n"+pad[1:]+"Host production\n")
	if got := sshHostsJSON(t, tc); !reflect.DeepEqual(got, []string{"first"}) {
		t.Errorf("cut: %v", got)
	}
	var b strings.Builder
	for i := range sshIncludeGlobsMax {
		fmt.Fprintf(&b, "Include none%d\n", i)
	}
	b.WriteString("Include real\n")
	writeFile(t, cfg, b.String())
	writeFile(t, filepath.Join(tc.home, ".ssh", "real"), "Host real\n")
	if got := sshHostsJSON(t, tc); len(got) != 0 {
		t.Errorf("after the budget: %v", got)
	}
}
