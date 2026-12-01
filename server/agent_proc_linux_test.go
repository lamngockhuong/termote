package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// startFakeClaude starts `sh -c 'sleep 30'`-style tree (sh → sleep) whose
// sleep has CLAUDE_CONFIG_DIR=dir, and returns the root (sh) and leaf pids.
func startFakeClaude(t *testing.T, env ...string) (root, leaf int) {
	t.Helper()
	return startFakeClaudeScript(t, "sleep 30 & wait", env...)
}

// startFakeClaudeScript is startFakeClaude running script, which must start
// exactly one child.
func startFakeClaudeScript(t *testing.T, script string, env ...string) (root, leaf int) {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = append(os.Environ(), env...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	children, err := procChildrenFunc()
	if err != nil {
		t.Fatal(err)
	}
	// The child shows up when it forks, still a copy of the shell: its argv
	// and environment are the parent's until its exec is done, so it is
	// returned only once its argv is its own. Under load that can take a
	// while. A process in the middle of its exec reads an empty argv, the
	// shell itself too right after Start (which returns as soon as the exec
	// closes its files, before the new argv is in place).
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rootArgs := procArgs(cmd.Process.Pid)
		if c := children(cmd.Process.Pid); len(c) == 1 && len(rootArgs) > 0 && rootArgs[0] != "" {
			if args := procArgs(c[0]); len(args) > 0 && args[0] != "" && !slices.Equal(args, rootArgs) {
				return cmd.Process.Pid, c[0]
			}
		}
		time.Sleep(10 * time.Millisecond)
		children, _ = procChildrenFunc()
	}
	t.Fatal("child did not appear or exec")
	return 0, 0
}

func TestFindClaudeSessionUnderPane(t *testing.T) {
	dir := t.TempDir()
	root, leaf := startFakeClaude(t, "CLAUDE_CONFIG_DIR="+dir)
	start, ok := procStartTime(leaf)
	if !ok {
		t.Fatal("no start time for the child")
	}
	domain := claudePIDDomain()
	if domain == "" {
		t.Skip("no machine-id")
	}

	cases := []struct {
		name, procStart, domain string
		want                    bool
	}{
		{"start time and namespace match", start, domain, true},
		{"start time differs (pid reused)", start + "1", domain, false},
		{"other pid namespace", start, domain + "x", false},
		{"no start time recorded", "", domain, false},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			writeSessionFile(t, dir, leaf, tc.procStart, tc.domain, "busy")
			s, ok := findClaudeSession(fmt.Sprintf("test-%d", i), root)
			if ok != tc.want {
				t.Fatalf("found = %v, want %v", ok, tc.want)
			}
			if ok && (s.ID != testSessionID || s.PID != leaf || s.ClaudeDir != dir || s.Status != "working" || s.ProcStart != start) {
				t.Errorf("session = %+v", s)
			}
		})
	}

	// The walk is cached, the session file is not: /clear shows at once.
	writeSessionFile(t, dir, leaf, start, domain, "idle")
	key := "test-cached"
	if _, ok := findClaudeSession(key, root); !ok {
		t.Fatal("not found")
	}
	writeSessionFile(t, dir, leaf, start, domain, "busy")
	if s, _ := findClaudeSession(key, root); s.Status != "working" {
		t.Errorf("status after change = %q", s.Status)
	}
	if !claudeProcAlive(leaf, start) || claudeProcAlive(leaf, start+"1") {
		t.Error("claudeProcAlive")
	}
}

func TestFindClaudeSessionReadsWindowFromArgv(t *testing.T) {
	domain := claudePIDDomain()
	if domain == "" {
		t.Skip("no machine-id")
	}
	for name, c := range map[string]struct {
		model string
		want  int64
	}{
		"1m":       {`--model 'opus[1m]'`, claudeWindowLarge},
		"200k":     {`--model=claude-sonnet-4-6`, claudeWindowDefault},
		"no model": {`--resume x`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			// The child is a shell whose argv carries the flags; "; :"
			// keeps it from exec'ing sleep in its place.
			root, leaf := startFakeClaudeScript(t, `sh -c 'sleep 30; :' claude `+c.model+` & wait`, "CLAUDE_CONFIG_DIR="+dir)
			start, _ := procStartTime(leaf)
			writeSessionFile(t, dir, leaf, start, domain, "busy")
			s, ok := findClaudeSession("argv-"+name, root)
			if !ok || s.PID != leaf || s.ClaudeWindow != c.want {
				t.Errorf("session = %+v, %v; want window %d", s, ok, c.want)
			}
		})
	}
}

func TestFindClaudeSessionReadsForkFromArgv(t *testing.T) {
	domain := claudePIDDomain()
	if domain == "" {
		t.Skip("no machine-id")
	}
	const parent = "00000000-2222-4333-8444-555555555555"
	dir := t.TempDir()
	root, leaf := startFakeClaudeScript(t, `sh -c 'sleep 30; :' claude --resume `+parent+` --fork-session & wait`, "CLAUDE_CONFIG_DIR="+dir)
	// The child shows the outer shell's argv until it execs.
	for deadline := time.Now().Add(2 * time.Second); !slices.Contains(procArgs(leaf), "--fork-session"); {
		if time.Now().After(deadline) {
			t.Fatalf("argv = %q", procArgs(leaf))
		}
		time.Sleep(10 * time.Millisecond)
	}
	start, _ := procStartTime(leaf)
	writeSessionFile(t, dir, leaf, start, domain, "idle")
	s, ok := findClaudeSession("argv-fork", root)
	if !ok || s.PID != leaf || s.ForkOf != parent {
		t.Errorf("session = %+v, %v; want ForkOf %s", s, ok, parent)
	}
}

func TestFindClaudeSessionDeadPID(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("true")
	cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+dir)
	cmd.Run()
	pid := cmd.Process.Pid
	writeSessionFile(t, dir, pid, "1", claudePIDDomain(), "busy")
	if _, ok := findClaudeSession("dead", pid); ok {
		t.Error("a dead pid's session file was accepted")
	}
	if _, ok := findClaudeSession("zero", 0); ok {
		t.Error("pid 0 accepted")
	}
}

func TestProcClaudeDirFallsBackToHome(t *testing.T) {
	root, leaf := startFakeClaude(t, "HOME=/home/someone", "CLAUDE_CONFIG_DIR=")
	_ = root
	if d, ok := procClaudeDir(leaf); !ok || d != "/home/someone/.claude" {
		t.Errorf("procClaudeDir = %q, %v", d, ok)
	}
	if _, ok := procClaudeDir(1 << 30); ok {
		t.Error("missing process accepted")
	}
}

// A fake /proc covers the stat parsing and the fallback without
// task/*/children.
func TestFakeProcRoot(t *testing.T) {
	root := t.TempDir()
	orig := procRoot
	procRoot = root
	t.Cleanup(func() { procRoot = orig })
	mk := func(pid int, stat string) {
		os.MkdirAll(filepath.Join(root, strconv.Itoa(pid)), 0o755)
		os.WriteFile(filepath.Join(root, strconv.Itoa(pid), "stat"), []byte(stat), 0o644)
	}
	os.MkdirAll(filepath.Join(root, "self", "task"), 0o755)
	// A command name with spaces and ')' must not shift the fields.
	mk(10, "10 (a) (b c)) S 1 10 10 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 555 0 0")
	mk(11, "11 (sh) S 10 10 10 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 777 0 0")
	mk(12, "12 (x) S 10 10 10 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 778 0 0")
	mk(13, "garbage")
	if s, ok := procStartTime(10); !ok || s != "555" {
		t.Errorf("procStartTime(10) = %q, %v", s, ok)
	}
	if _, ok := procStartTime(13); ok {
		t.Error("garbage stat accepted")
	}
	children, err := procChildrenFunc()
	if err != nil {
		t.Fatal(err)
	}
	if c := children(10); len(c) != 2 {
		t.Errorf("children(10) = %v", c)
	}
	os.RemoveAll(filepath.Join(root, "self"))
	if _, err := procChildrenFunc(); err == nil {
		t.Error("procChildrenFunc without /proc/self/task")
	}
}

func TestProcClaudeDirRejectsRelative(t *testing.T) {
	_, leaf := startFakeClaude(t, "CLAUDE_CONFIG_DIR=rel/claude")
	if d, ok := procClaudeDir(leaf); ok {
		t.Errorf("relative CLAUDE_CONFIG_DIR accepted: %q", d)
	}
	_, leaf = startFakeClaude(t, "HOME=relhome", "CLAUDE_CONFIG_DIR=")
	if d, ok := procClaudeDir(leaf); ok {
		t.Errorf("relative HOME accepted: %q", d)
	}
}

func TestProcForeground(t *testing.T) {
	// A child of the test runs in the test's process group, which is not a
	// terminal's foreground group here: its tpgid differs from its pgrp.
	_, leaf := startFakeClaude(t)
	f := procStatFields(leaf)
	if got, want := procForeground(leaf), f[2] == f[5]; got != want {
		t.Errorf("procForeground = %v, want %v (pgrp %s tpgid %s)", got, want, f[2], f[5])
	}
	syscall.Kill(leaf, syscall.SIGSTOP)
	defer syscall.Kill(leaf, syscall.SIGCONT)
	waitUntil(t, "stopped", func() bool { s := procStatFields(leaf); return len(s) > 0 && s[0] == "T" })
	if procForeground(leaf) {
		t.Error("a stopped process is foreground")
	}
	if procForeground(1 << 30) {
		t.Error("missing process is foreground")
	}
}

// A Claude Code that has written no session file yet (its trust dialog at
// start) is found only as starting, by its argv[0], in the foreground, and
// never once its own session file is there.
func TestFindStartingClaude(t *testing.T) {
	root, leaf, dir := startClaudeArgv0(t)
	start, _ := procStartTime(leaf)
	foreground := true
	orig := startingForeground
	startingForeground = func(int) bool { return foreground }
	t.Cleanup(func() { startingForeground = orig })

	if _, ok := findClaudeSession("starting-1", root); ok {
		t.Fatal("a session without a session file")
	}
	s, ok := findStartingSession("starting-2", root)
	if !ok || !s.Starting || s.Agent != "claude" || s.ID != "" || s.PID != leaf || s.ProcStart != start || s.ClaudeDir != dir {
		t.Fatalf("starting = %+v %v", s, ok)
	}
	if s, ok := findAgentOrStarting("starting-3", root); !ok || !s.Starting {
		t.Errorf("agent or starting = %+v %v", s, ok)
	}
	if s, ok := findStartingSessionNow(root); !ok || s.PID != leaf {
		t.Errorf("now = %+v %v", s, ok)
	}
	if _, ok := findClaudeSessionNow(root); ok {
		t.Error("now: a session without a session file")
	}
	// In the background (`claude -p &`, `claude mcp serve`): no dialog of it.
	foreground = false
	if s, ok := findStartingSession("starting-bg", root); ok {
		t.Errorf("background = %+v", s)
	}
	if _, ok := findStartingSessionNow(root); ok {
		t.Error("now: starting while in the background")
	}
	foreground = true

	// Its own session file written: no longer starting, even through the walk
	// cached while it was, and no session from that unproven walk either; a
	// fresh walk proves it.
	writeSessionFile(t, dir, leaf, start, claudePIDDomain(), "idle")
	if _, ok := findStartingSession("starting-2", root); ok {
		t.Error("still starting with its session file")
	}
	if s, ok := findAgentOrStarting("starting-3", root); ok {
		t.Errorf("a session from the starting walk = %+v", s)
	}
	if claudePIDDomain() != "" {
		if s, ok := findAgentOrStarting("starting-5", root); !ok || s.Starting || s.ID != testSessionID {
			t.Errorf("after the session file = %+v %v", s, ok)
		}
	}
	// A session file that is not its own (another start time) proves
	// nothing, and does not make it starting either.
	writeSessionFile(t, dir, leaf, start+"1", claudePIDDomain(), "idle")
	if _, ok := findStartingSession("starting-4", root); ok {
		t.Error("starting beside a session file that is not its own")
	}
}

// A proven agent anywhere under the pane wins over a starting Claude Code
// met first.
func TestFindStartingLosesToProven(t *testing.T) {
	orig := startingForeground
	startingForeground = func(int) bool { return true }
	t.Cleanup(func() { startingForeground = orig })
	root, starting, dir := startClaudeArgv0(t)
	// A proven Claude Code under the starting one (a wrapper that forks).
	child := exec.Command("sleep", "30")
	child.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+dir)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { child.Process.Kill(); child.Wait() })
	start, _ := procStartTime(child.Process.Pid)
	writeSessionFile(t, dir, child.Process.Pid, start, claudePIDDomain(), "idle")
	if claudePIDDomain() == "" {
		t.Skip("no machine-id")
	}
	tree := func(pid int) []int {
		switch pid {
		case root:
			return []int{starting}
		case starting:
			return []int{child.Process.Pid}
		}
		return nil
	}
	p, ok := walkForClaude(root, tree)
	if !ok || p.starting || p.pid != child.Process.Pid {
		t.Errorf("walk = %+v %v, want the proven %d", p, ok, child.Process.Pid)
	}
}

// startClaudeArgv0 starts `bash -c` with a child whose argv[0] is claude and
// whose CLAUDE_CONFIG_DIR is a new dir: the root, the child and the dir.
func startClaudeArgv0(t *testing.T) (root, leaf int, dir string) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash for exec -a")
	}
	dir = t.TempDir()
	cmd := exec.Command("bash", "-c", "(exec -a claude sleep 30) & wait")
	cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	root = cmd.Process.Pid
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline) && leaf == 0; time.Sleep(10 * time.Millisecond) {
		children, _ := procChildrenFunc()
		if c := children(root); len(c) == 1 && len(procArgs(c[0])) > 0 && procArgs(c[0])[0] == "claude" {
			leaf = c[0]
		}
	}
	if leaf == 0 {
		t.Fatal("claude child did not appear")
	}
	return root, leaf, dir
}

// Any other program is never a starting Claude Code.
func TestFindStartingNotClaude(t *testing.T) {
	orig := startingForeground
	startingForeground = func(int) bool { return true }
	t.Cleanup(func() { startingForeground = orig })
	root, _ := startFakeClaude(t, "CLAUDE_CONFIG_DIR="+t.TempDir())
	if s, ok := findStartingSession("not-claude", root); ok {
		t.Errorf("starting = %+v", s)
	}
}
