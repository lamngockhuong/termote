package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// hostileIDs are ids a machine could send to make a printed command run
// something here, or read as more than one argument.
var hostileIDs = []string{
	`x$(echo SF6 > "$TEMP/sf6-marker")`,
	"x`echo SF6 > sf6-marker`",
	"x$(touch sf6-marker)",
	"a;touch sf6-marker", "a|touch sf6-marker", "a&touch sf6-marker", "a&&touch sf6-marker",
	"a'b", `a"b`, "a'; touch sf6-marker; '", "a’; touch sf6-marker; ‘",
	"a\nb", "a\rb", "a b", "a\tb", "a\x00b", "a\x1b[2Jb",
	"＄(touch sf6-marker)", "a‮b", "a​b", "pé",
	"--timeout=1s", "-x", "@x", "$1", "$HOME", "%1;id", "a,b", "a#b", "~x", "*", "{a,b}", "!x", "a>b", "a<b",
	"w1:p2$(id)", "t7`id`", "%1 %2", "$1:2;id",
}

func TestValidRemotePaneID(t *testing.T) {
	z := "z" + base64.RawURLEncoding.EncodeToString([]byte("main session")) + ":p3"
	for _, good := range []string{"%1", "%1234", "3", "$1:3", "$12:0", "w1:p2", "wAb9:pC9", z, "t1", "t7b"} {
		if !validRemotePaneID(good) {
			t.Errorf("%q refused", good)
		}
	}
	for _, bad := range append([]string{"", "%", "$1", "$1:", "w1:p", "z:p1", "zA:p01", "t0", "T7", "w1:p2 ", strings.Repeat("9", 600)}, hostileIDs...) {
		if validRemotePaneID(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestShellArgPlainWords(t *testing.T) {
	for _, w := range []string{"%1@5", "Box::%1@6", "w1:p2@0", "0123456789abcdef", "Box::0123456789abcdef", "t7b@3", "zbWFpbg:p3@1"} {
		if got := shellArg(w); got != w {
			t.Errorf("shellArg(%q) = %q, want it as is", w, got)
		}
	}
	if got := shellArg("$1:2@5"); got != "'$1:2@5'" {
		t.Errorf("psmux id: %q", got)
	}
	if got := shellArg(""); got != "''" {
		t.Errorf("empty: %q", got)
	}
}

// Every hostile id comes out on one line, as one single-quoted word.
func TestShellArgQuotesHostile(t *testing.T) {
	for _, s := range hostileIDs {
		q := shellArg(s)
		if strings.ContainsAny(q, "\r\n\x00\x1b") || strings.ContainsRune(q, '‮') || strings.ContainsRune(q, '​') {
			t.Errorf("shellArg(%q) = %q keeps a control or hidden character", s, q)
		}
		if len(q) < 2 || q[0] != '\'' || q[len(q)-1] != '\'' {
			t.Errorf("shellArg(%q) = %q is not quoted", s, q)
		}
	}
}

// plainArgs are pane@seq and job references as printed: each reaches the
// command as itself.
var plainArgs = []string{"%1@5", "Box::%1@6", "w1:p2@0", "0123456789abcdef", "Box::0123456789abcdef", "t7b@3", "zbWFpbg:p3@1", "$1:2@5", "3@0"}

// Run as a real shell would: each id is one argument, a plain one reaches
// the command as itself, and a hostile one runs nothing, in POSIX sh and in
// PowerShell (where they are on this machine).
func TestShellArgInRealShells(t *testing.T) {
	shells := []struct {
		name string
		argv func(args string) []string
	}{
		{"sh", func(args string) []string {
			return []string{"-c", "set -- " + args + `; printf '%s\n' "$#"; for a; do printf '%s\n' "$a"; done`}
		}},
		{"pwsh", func(args string) []string {
			return []string{"-NoProfile", "-NonInteractive", "-Command",
				"function f { [Console]::Out.WriteLine($args.Count); foreach ($a in $args) { [Console]::Out.WriteLine($a) } }; f " + args}
		}},
	}
	all := append(append([]string{}, plainArgs...), hostileIDs...)
	ran := 0
	for _, sh := range shells {
		path, err := exec.LookPath(sh.name)
		if err != nil {
			continue
		}
		ran++
		dir := t.TempDir()
		args := shellArgs(all)
		cmd := exec.Command(path, sh.argv(args)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "TEMP="+dir, "HOME="+dir)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("%s: %v: %s", sh.name, err, out)
			continue
		}
		lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
		if lines[0] != strconv.Itoa(len(all)) {
			t.Errorf("%s read %s arguments, want %d: %s", sh.name, lines[0], len(all), args)
		}
		for i, want := range plainArgs {
			if i+1 >= len(lines) || lines[i+1] != want {
				t.Errorf("%s: argument %d is not %q: %q", sh.name, i, want, lines[min(i+1, len(lines)-1)])
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "sf6-marker")); err == nil {
			t.Errorf("%s ran a command from an id", sh.name)
		}
	}
	if ran == 0 {
		t.Skip("neither sh nor pwsh on PATH")
	}
}

// A machine's snapshot keeps only panes whose ids a backend makes; a job of
// a machine is kept only when every id it carries is one Termote makes.
func TestDropUnsafeRemote(t *testing.T) {
	claude := &AgentInfo{Name: "claude", Status: "idle"}
	s := Snapshot{Groups: []Group{{ID: "w", Tabs: []Tab{
		{ID: "0", Panes: []Pane{{ID: "%1", Agent: claude}}},
		{ID: "1", Panes: []Pane{{ID: hostileIDs[0], Agent: claude}, {ID: "%2"}}},
	}}}}
	if n := keepSafeRemotePanes(&s); n != 1 {
		t.Errorf("dropped %d panes", n)
	}
	var ids []string
	for _, p := range snapshotPanes(s) {
		ids = append(ids, p.pane.ID)
	}
	if strings.Join(ids, ",") != "%1,%2" {
		t.Errorf("kept %v", ids)
	}

	const ok, ok2 = "0123456789abcdef", "fedcba9876543210"
	mk := func(id string) jobView { var j jobView; j.ID = id; j.State = "active"; return j }
	good := mk(ok)
	good.After, good.Live.PaneID = []string{ok2}, "%1"
	badID := mk("x$(id)")
	badPane := mk(ok2)
	badPane.Live.PaneID = hostileIDs[0]
	badAfter := mk(ok2)
	badAfter.After = []string{"a;id"}
	badWaits := mk(ok2)
	badWaits.WaitsOn = []string{"a b"}
	badAuto := mk(ok2)
	badAuto.AutoWaits = []autoWait{{Job: ""}, {Job: "a;id"}}
	jobs := []jobView{good, badID, badPane, badAfter, badWaits, badAuto}
	kept, n := keepSafeRemoteJobs(jobs)
	if n != 5 || len(kept) != 1 || kept[0].ID != ok {
		t.Errorf("kept %d jobs, dropped %d", len(kept), n)
	}
}
