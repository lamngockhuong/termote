package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSetupPortMatchesThePlugin(t *testing.T) {
	if got := setupPort("feature/checkout"); got != 13706 {
		t.Fatalf("setupPort(feature/checkout) = %d, want 13706", got)
	}
	if p := setupPort(""); p < 10000 || p > 19999 {
		t.Errorf("port out of range: %d", p)
	}
}

func TestSetupEnv(t *testing.T) {
	base := []string{"PATH=/bin", "TERMOTE_PASS=x", "termote_x=1", "GIT_DIR=/r/.git", "git_dir=x", "WORKTREE_PORT=1", "HOME=/h", "GITHUB_TOKEN=keep"}
	env := setupEnv(base, setupVars{Branch: "feat/a\\b", Path: "/wt/feat-a", RepoPath: "/src/repo"})
	joined := "\n" + strings.Join(env, "\n") + "\n"
	for _, gone := range []string{"TERMOTE_PASS=", "termote_x=", "GIT_DIR=", "git_dir=", "WORKTREE_PORT=1\n"} {
		if strings.Contains(joined, "\n"+gone) {
			t.Errorf("env keeps %s: %v", gone, env)
		}
	}
	for _, want := range []string{"PATH=/bin", "HOME=/h", "GITHUB_TOKEN=keep", "WORKTREE_BRANCH=feat/a\\b", "WORKTREE_PATH=/wt/feat-a",
		"WORKTREE_NAME=feat-a", "WORKTREE_SLUG=feat-a-b", "REPO_PATH=/src/repo", "REPO_NAME=repo", "WORKTREE_PORT=" + strconv.Itoa(setupPort("feat/a\\b"))} {
		if !strings.Contains(joined, "\n"+want+"\n") {
			t.Errorf("env lacks %s: %v", want, env)
		}
	}
	if setupEnvPath(env) != "/bin" || setupEnvPath(nil) != "" {
		t.Error("setupEnvPath")
	}
}

// shellLines are commands for the platform's shell: POSIX sh, or
// PowerShell.
func shellLines(unix, windows string) string {
	if runtime.GOOS == "windows" {
		return windows
	}
	return unix
}

func TestRunSetupCommandsEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TERMOTE_SECRET", "s")
	t.Setenv("GIT_DIR", "/nope")
	env := setupEnv(terminalEnv(), setupVars{Branch: "feature/checkout", Path: dir, RepoPath: "/src/repo"})
	var log bytes.Buffer
	state, exit := runSetupCommands(context.Background(), runSetupCommand, dir, env, []string{shellLines("env", "Get-ChildItem Env: | ForEach-Object { $_.Name + '=' + $_.Value }")}, &log)
	if state != setupOK || exit != 0 {
		t.Fatalf("state %s %d: %s", state, exit, log.String())
	}
	out := log.String()
	if strings.Contains(out, "TERMOTE_SECRET") || strings.Contains(out, "GIT_DIR") {
		t.Errorf("the command saw TERMOTE_* or GIT_*: %s", out)
	}
	for _, k := range []string{"WORKTREE_BRANCH=feature/checkout", "WORKTREE_PATH=", "WORKTREE_NAME=", "WORKTREE_SLUG=feature-checkout",
		"REPO_PATH=/src/repo", "REPO_NAME=repo", "WORKTREE_PORT=13706"} {
		if !strings.Contains(out, k) {
			t.Errorf("the command lacks %s", k)
		}
	}
}

func TestRunSetupCommandsStopsAtFirstFailure(t *testing.T) {
	dir := t.TempDir()
	var log bytes.Buffer
	state, exit := runSetupCommands(context.Background(), runSetupCommand, dir, terminalEnv(),
		[]string{shellLines("exit 3", "exit 3"), shellLines("touch x", "New-Item x")}, &log)
	if state != setupFailed || exit != 3 {
		t.Fatalf("state %s %d", state, exit)
	}
	if _, err := os.Stat(filepath.Join(dir, "x")); err == nil {
		t.Error("a command after the failed one ran")
	}
	if !strings.Contains(log.String(), "exited with 3") {
		t.Errorf("log = %s", log.String())
	}
	// stdin is empty: a command reading it ends.
	state, _ = runSetupCommands(context.Background(), runSetupCommand, dir, terminalEnv(), []string{shellLines("cat", "$input | Out-Null")}, &log)
	if state != setupOK {
		t.Errorf("reading stdin: %s", state)
	}
	if st, _ := runSetupCommands(context.Background(), runSetupCommand, filepath.Join(dir, "gone"), terminalEnv(), []string{"echo"}, &log); st != setupFailed {
		t.Errorf("a missing dir = %s", st)
	}
}

func TestRunSetupCommandsTimeoutKillsTheTree(t *testing.T) {
	old := setupKillWait
	setupKillWait = time.Second
	t.Cleanup(func() { setupKillWait = old })
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	cmd := shellLines(`sleep 300 & echo $! > child.pid; sleep 300`,
		`$p = Start-Process -PassThru -WindowStyle Hidden powershell.exe -ArgumentList '-NoProfile','-Command','Start-Sleep 300'; Set-Content child.pid $p.Id; Start-Sleep 300`)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var log bytes.Buffer
	start := time.Now()
	state, _ := runSetupCommands(ctx, runSetupCommand, dir, terminalEnv(), []string{cmd, "echo never"}, &log)
	if state != setupTimedOut {
		t.Fatalf("state %s: %s", state, log.String())
	}
	if time.Since(start) > 20*time.Second {
		t.Errorf("took %s", time.Since(start))
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("no child pid: %v (%s)", err, log.String())
	}
	pid := strings.TrimSpace(string(raw))
	deadline := time.Now().Add(6 * time.Second)
	for setupProcAlive(t, pid) {
		if time.Now().After(deadline) {
			t.Fatalf("child %s still runs after the timeout", pid)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if strings.Contains(log.String(), "never") && !strings.Contains(log.String(), "$ echo never") {
		t.Error("the next command ran")
	}
	// Canceled is stopped.
	sctx, scancel := context.WithCancel(context.Background())
	scancel()
	if st, _ := runSetupCommands(sctx, runSetupCommand, dir, terminalEnv(), []string{"echo"}, &log); st != setupStopped {
		t.Errorf("canceled = %s", st)
	}
}

func TestSetupLogKeepsHeadAndTail(t *testing.T) {
	dir := t.TempDir()
	l, err := createSetupLog(dir, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createSetupLog(dir, "0123456789abcdef"); err == nil {
		t.Error("a log was made twice")
	}
	l.Write([]byte("HEAD"))
	chunk := bytes.Repeat([]byte("m"), 64<<10)
	for range 48 { // 3 MiB
		l.Write(chunk)
	}
	l.Write([]byte("TAIL"))
	l.Close()
	l.Write([]byte("after close"))
	data, _ := os.ReadFile(filepath.Join(dir, "0123456789abcdef.log"))
	if len(data) > setupLogMost+100 || !bytes.HasPrefix(data, []byte("HEAD")) || !bytes.HasSuffix(data, []byte("TAIL")) || !bytes.Contains(data, []byte("bytes omitted")) {
		t.Fatalf("log of %d bytes, head %q tail %q", len(data), data[:8], data[len(data)-8:])
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(filepath.Join(dir, "0123456789abcdef.log"))
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", fi.Mode().Perm())
		}
	}
	// A short log is whole.
	s, _ := createSetupLog(dir, "aaaaaaaaaaaaaaaa")
	s.Write([]byte("short"))
	s.Close()
	if b, _ := os.ReadFile(filepath.Join(dir, "aaaaaaaaaaaaaaaa.log")); string(b) != "short" {
		t.Errorf("short log = %q", b)
	}
}

func TestPruneSetupLogs(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	id := func(i int) string {
		return strings.Repeat("0", 14) + string("0123456789abcdef"[i/16]) + string("0123456789abcdef"[i%16])
	}
	for i := range 60 {
		for _, ext := range []string{".log", ".json"} {
			p := filepath.Join(dir, id(i)+ext)
			os.WriteFile(p, []byte("x"), 0o600)
			at := now.Add(-time.Duration(60-i) * time.Minute)
			os.Chtimes(p, at, at)
		}
	}
	old := filepath.Join(dir, "ffffffffffffffff.log")
	os.WriteFile(old, []byte("x"), 0o600)
	os.Chtimes(old, now.Add(-8*24*time.Hour), now.Add(-8*24*time.Hour))
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600)
	pruneSetupLogs(dir, now, func(s string) bool { return s == id(0) })
	entries, _ := os.ReadDir(dir)
	logs := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".log") {
			logs++
		}
	}
	if logs != setupRunsKept+1 { // the 50 newest and the running one
		t.Errorf("%d logs kept", logs)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("a log older than 7 days was kept")
	}
	if _, err := os.Stat(filepath.Join(dir, id(0)+".log")); err != nil {
		t.Error("the running run's log was removed")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Error("another file was removed")
	}
}

func newTestRuns(t *testing.T) *worktreeSetupRuns {
	t.Helper()
	r, err := newWorktreeSetupRuns(filepath.Join(t.TempDir(), "logs"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.stopAll)
	return r
}

// waitChange waits for the onChange of a run's end.
func waitChange(t *testing.T, ch <-chan setupRunMeta) setupRunMeta {
	t.Helper()
	select {
	case m := <-ch:
		return m
	case <-time.After(30 * time.Second):
		t.Fatal("no run ended")
	}
	return setupRunMeta{}
}

func TestWorktreeSetupRuns(t *testing.T) {
	runs := newTestRuns(t)
	wt := t.TempDir()
	ended := make(chan setupRunMeta, 8)
	runs.setOnChange(func(m setupRunMeta) {
		if m.State != setupRunning {
			ended <- m
		}
	})
	m, err := runs.start(setupRunSpec{Kind: "setup", Worktree: wt, Branch: "feat/x", Main: "/src/repo",
		Commands: []string{shellLines("sleep 30", "Start-Sleep 30")}, Timeout: time.Minute, Header: []string{"note: hello"},
		Prepare: func(w io.Writer) int { io.WriteString(w, "copy .env: refused (x)\n"); return 1 }})
	if err != nil || m.State != setupRunning || m.Warnings != 1 || !m.HasCommands || m.TimeoutSec != 60 || !setupRunIDRe.MatchString(m.RunID) {
		t.Fatalf("start = %+v %v", m, err)
	}
	if _, err := runs.start(setupRunSpec{Kind: "setup", Worktree: wt}); !errors.Is(err, errSetupRunning) {
		t.Fatalf("second start = %v", err)
	}
	if r, ok := runs.running(wt); !ok || r.RunID != m.RunID {
		t.Fatalf("running = %+v %v", r, ok)
	}
	if !runs.isActive(m.RunID) {
		t.Error("not active")
	}
	runs.stop(wt)
	got := waitChange(t, ended)
	if got.State != setupStopped || got.Ended == nil {
		t.Fatalf("stopped run = %+v", got)
	}
	if l, ok := runs.latestRun(wt, "setup"); !ok || l.RunID != m.RunID || l.State != setupStopped {
		t.Errorf("latest = %+v %v", l, ok)
	}
	if _, ok := runs.latestRun(wt, "teardown"); ok {
		t.Error("a teardown is recorded")
	}
	f, err := runs.openLog(m.RunID)
	if err != nil {
		t.Fatal(err)
	}
	logText, _ := io.ReadAll(f)
	f.Close()
	for _, want := range []string{"branch: feat/x", "PATH: ", "note: hello", "copy .env: refused", "[stopped]"} {
		if !strings.Contains(string(logText), want) {
			t.Errorf("log lacks %q: %s", want, logText)
		}
	}
	if _, err := runs.openLog("../../etc/passwd"); err == nil {
		t.Error("a path opened as a run")
	}
	if _, ok := runs.get("nope"); ok {
		t.Error("get of a bad id")
	}
	// Without commands, a run ends at once; wait returns its end.
	m2, err := runs.start(setupRunSpec{Kind: "teardown", Worktree: wt, Branch: "feat/x"})
	if err != nil {
		t.Fatal(err)
	}
	if done := runs.wait(context.Background(), m2.RunID); done.State != setupOK {
		t.Errorf("empty run = %+v", done)
	}
	waitChange(t, ended)
	m3, err := runs.start(setupRunSpec{Kind: "setup", Worktree: wt, Branch: "feat/x", Commands: []string{"exit 4"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if done := runs.wait(context.Background(), m3.RunID); done.State != setupFailed || done.Exit != 4 {
		t.Errorf("failed run = %+v", done)
	}
	waitChange(t, ended)

	// A server restarted while a run went on: it shows interrupted.
	meta := setupRunMeta{RunID: "abcdefabcdefabcd", Kind: "setup", Worktree: wt, State: setupRunning, Started: time.Now().UTC()}
	runs.writeMeta(meta)
	again, err := newWorktreeSetupRuns(runs.dir)
	if err != nil {
		t.Fatal(err)
	}
	if g, ok := again.get(meta.RunID); !ok || g.State != setupInterrupted || g.Ended == nil {
		t.Errorf("after restart = %+v %v", g, ok)
	}
	if g, ok := again.get(m3.RunID); !ok || g.State != setupFailed {
		t.Errorf("finished run after restart = %+v %v", g, ok)
	}
	// stopAll ends what runs and refuses new runs.
	if _, err := again.start(setupRunSpec{Kind: "setup", Worktree: wt, Commands: []string{shellLines("sleep 30", "Start-Sleep 30")}, Timeout: time.Minute}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	again.stopAll()
	if time.Since(start) > 15*time.Second {
		t.Errorf("stopAll took %s", time.Since(start))
	}
	if _, ok := again.running(wt); ok {
		t.Error("a run survived stopAll")
	}
	if _, err := again.start(setupRunSpec{Kind: "setup", Worktree: wt}); err == nil {
		t.Error("a run started after stopAll")
	}
}

// Stopping a run of another kind while that run ends by itself reads the
// run's kind with no data race against its end being recorded (go test
// -race). The end is awaited through onChange, which takes no lock of the
// stopping side, so nothing else orders the two.
func TestWorktreeSetupStopKindWhileEnding(t *testing.T) {
	runs := newTestRuns(t)
	wt := t.TempDir()
	ended := make(chan setupRunMeta, 1)
	runs.setOnChange(func(m setupRunMeta) {
		if m.State != setupRunning {
			ended <- m
		}
	})
	for range 20 {
		if _, err := runs.start(setupRunSpec{Kind: "setup", Worktree: wt, Branch: "feat/x",
			Commands: []string{shellLines("exit 0", "exit 0")}, Timeout: time.Minute}); err != nil {
			t.Fatal(err)
		}
		runs.stopKind(wt, "teardown")
		if done := waitChange(t, ended); done.State != setupOK {
			t.Fatalf("run = %+v", done)
		}
	}
}

// A stopped run still going after setupStopWait is logged by its id, and
// stopping returns without waiting longer. The run's end is held at its
// clock read until the stop has given up.
func TestWorktreeSetupStopWaitLogged(t *testing.T) {
	runs := newTestRuns(t)
	wt := t.TempDir()
	ended := make(chan setupRunMeta, 1)
	runs.setOnChange(func(m setupRunMeta) {
		if m.State != setupRunning {
			ended <- m
		}
	})
	var hold atomic.Bool
	release := make(chan struct{})
	runs.now = func() time.Time {
		if hold.Load() {
			<-release
		}
		return time.Now()
	}
	prev := setupStopWait
	setupStopWait = time.Millisecond
	t.Cleanup(func() { setupStopWait = prev })
	logs := captureLogs(t)
	m, err := runs.start(setupRunSpec{Kind: "setup", Worktree: wt, Branch: "feat/x",
		Commands: []string{shellLines("sleep 30", "Start-Sleep 30")}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	hold.Store(true)
	runs.stopKind(wt, "setup")
	close(release)
	if !strings.Contains(logs.String(), "run "+m.RunID+" still going") {
		t.Errorf("logs = %q", logs)
	}
	if got := waitChange(t, ended); got.State != setupStopped {
		t.Errorf("stopped run = %+v", got)
	}
}
