package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// watchCLI is a cli of h that can stop processes, as the real one.
func watchCLI(h *gateHome) *cli {
	c, _, _ := h.cli()
	c.version, c.pid = cliVersion, os.Getpid()
	c.procs = func() ([]procInfo, error) { return nil, nil }
	return c
}

func shortAskWait(t *testing.T, d time.Duration) {
	old := gateAskWait
	gateAskWait = d
	t.Cleanup(func() { gateAskWait = old })
}

// stopWatcher ends the watcher of h, if a test left one, and waits: it would
// write to the test's directory while that is removed.
func stopWatcher(t *testing.T, h *gateHome) {
	t.Helper()
	if o, _, ok := h.gates().owner(); ok && o.PID != os.Getpid() {
		testKill(o.PID)
		gateGone(t, []int{o.PID})
	}
}

func runTermote(t *testing.T, h *gateHome, args ...string) (string, error) {
	t.Helper()
	out, err := h.command(args...).CombinedOutput()
	return string(out), err
}

func TestGateWatchUsage(t *testing.T) {
	c := watchCLI(newGateHome(t))
	for _, args := range [][]string{{"x"}, {"--nope"}, {"--interval", "500ms"}, {"--interval", "11s"}, {"--idle-exit", "1s"}, {"--idle-exit", "25h"}, {"--stop", "--notify"}} {
		if err := c.cmdGate(append([]string{"watch"}, args...)); err == nil || exitCode(err) != 2 {
			t.Errorf("%q = %v", args, err)
		}
	}
	for _, args := range [][]string{{"x"}, {"--nope"}} {
		if err := c.cmdGate(append([]string{"status"}, args...)); err == nil || exitCode(err) != 2 {
			t.Errorf("status %q = %v", args, err)
		}
	}
	if err := c.cmdGate([]string{"watch", "--stop"}); err != nil || !strings.Contains(c.out.(*strings.Builder).String(), "No watcher runs") {
		t.Errorf("stop without one = %v, %s", err, c.out)
	}
}

// --detach comes back with a reading; a second watcher names the first; --stop
// ends it.
func TestGateProcessWatchDetach(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	defer stopWatcher(t, h)
	out, err := runTermote(t, h, "gate", "watch", "--detach", "--interval", "1s")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	d := h.gates()
	o, _, ok := d.owner()
	if !ok || o.Kind != watchStandalone || !second(d.shared(cliVersion, "", time.Now())) || !testAlive(o.PID) {
		t.Fatalf("after --detach: %+v, %v; %s", o, ok, out)
	}
	for _, args := range [][]string{{"gate", "watch"}, {"gate", "watch", "--detach", "--notify"}} {
		out, err := runTermote(t, h, args...)
		if err != nil || !strings.Contains(out, "already runs") || strings.Contains(out, "--stop") != (len(args) == 4) {
			t.Errorf("%q = %v, %s", args, err, out)
		}
	}
	if again, _, _ := d.owner(); again != o {
		t.Errorf("owner %+v became %+v", o, again)
	}
	var s gateReport
	js, err := h.command("gate", "status", "--json").Output()
	if err != nil || json.Unmarshal(js, &s) != nil || s.Measured != "watcher" || s.Watcher == nil || s.Watcher.PID != o.PID {
		t.Errorf("status = %v, %s", err, js)
	}
	if out, err := runTermote(t, h, "gate", "watch", "--stop"); err != nil || !strings.Contains(out, "Stopped") || testAlive(o.PID) {
		t.Errorf("stop = %v, %s", err, out)
	}
}

// Two started at once: one watches, the other names it.
func TestGateProcessWatchRace(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	defer stopWatcher(t, h)
	type end struct {
		out string
		err error
	}
	ends := make(chan end, 4)
	for range cap(ends) {
		go func() {
			out, err := runTermote(t, h, "gate", "watch", "--detach", "--interval", "1s")
			ends <- end{out, err}
		}()
	}
	began := 0
	for range cap(ends) {
		e := <-ends
		if e.err != nil {
			t.Errorf("%v: %s", e.err, e.out)
		}
		if strings.Contains(e.out, "in the background") {
			began++
		}
	}
	if o, _, ok := h.gates().owner(); began != 1 || !ok || !testAlive(o.PID) {
		t.Errorf("%d watchers began; owner %+v, %v", began, o, ok)
	}
}

// A watcher left by an older Termote is replaced, and its reading not used.
func TestGateProcessWatchUpgrade(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	defer stopWatcher(t, h)
	old := *h
	old.vars = append(append([]string(nil), h.vars...), "GATE_TEST_VERSION=0.0.1")
	if out, err := runTermote(t, &old, "gate", "watch", "--detach", "--interval", "1s"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	was, _, _ := h.gates().owner()
	if out, err := runTermote(t, h, "gate", "status"); err != nil || !strings.Contains(out, "is of Termote 0.0.1") || !strings.Contains(out, "now, by this command") {
		t.Errorf("status = %v, %s", err, out)
	}
	if out, err := runTermote(t, h, "gate", "watch", "--detach", "--interval", "1s"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if o, _, ok := h.gates().owner(); !ok || o.Version != cliVersion || o.PID == was.PID || testAlive(was.PID) {
		t.Errorf("owner = %+v, was %+v", o, was)
	}
}

// In the foreground it ends with a signal, or at once when it cannot start.
func TestGateProcessWatchForeground(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	cmd := h.command("gate", "watch", "--interval", "1s", "--notify")
	cmd.Env = append(cmd.Env, "PATH="+t.TempDir())
	said := &syncText{}
	cmd.Stdout, cmd.Stderr = said, said
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "it watches", func() bool { o, _, ok := h.gates().owner(); return ok && o.Notify })
	if runtime.GOOS == "windows" {
		testKill(cmd.Process.Pid)
		_ = cmd.Wait()
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	if err := cmd.Wait(); err != nil || stateLockHeld(h.gates().watchLock()) || !strings.Contains(said.String(), "Watching this machine") {
		t.Errorf("ended = %v, %s", err, said)
	}
}

func startDeaf(t *testing.T, h *gateHome, version string) *exec.Cmd {
	t.Helper()
	c := watchCLI(h)
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	cmd := h.command("do", "deaf", string(d), version)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = cmd.Wait() }()
	t.Cleanup(func() { testKill(cmd.Process.Pid); gateGone(t, []int{cmd.Process.Pid}) })
	gateUntil(t, "it holds the lock", func() bool { _, _, ok := d.owner(); return ok })
	return cmd
}

// A watcher that does not answer is ended only while its PID is still its own.
func TestGateWatchDeaf(t *testing.T) {
	shortAskWait(t, 100*time.Millisecond)
	h := newGateHome(t)
	c := watchCLI(h)
	cmd := startDeaf(t, h, cliVersion)
	d := h.gates()
	o, _, _ := d.owner()

	other := o
	other.Start++
	if err := d.writeJSON(d.watchOwner(), other); err != nil {
		t.Fatal(err)
	}
	if err := c.stopGateWatch(); err == nil || !strings.Contains(err.Error(), "nothing was stopped") || !testAlive(cmd.Process.Pid) {
		t.Errorf("a PID that passed on: %v", err)
	}
	server := o
	server.Kind = watchServer
	// Ctrl-C ends the asking.
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := c.endGateWatch(ctx, d, server); !errors.Is(err, errGateInterrupted) {
		t.Errorf("interrupted = %v", err)
	}
	if err := c.endGateWatch(t.Context(), d, server); err == nil || !testAlive(cmd.Process.Pid) {
		t.Errorf("a server was ended: %v", err)
	}
	// Named as nobody's: nothing to stop with certainty.
	_ = os.WriteFile(d.watchOwner(), []byte("{"), 0o600)
	if err := c.stopGateWatch(); err == nil {
		t.Error("a watcher without a name was stopped")
	}
	if _, err := c.takeGateWatch(ctx, testWatch(t, d, watchStandalone)); !errors.Is(err, errGateInterrupted) {
		t.Errorf("interrupted = %v", err)
	}
	if _, err := c.takeGateWatch(t.Context(), testWatch(t, d, watchStandalone)); err == nil || !strings.Contains(err.Error(), "keeps the watcher's lock") {
		t.Errorf("take = %v", err)
	}
	_ = d.writeJSON(d.watchOwner(), server)
	w := testWatch(t, d, watchStandalone)
	if _, err := c.takeGateWatch(t.Context(), w); err == nil || !strings.Contains(err.Error(), "did not hand over") {
		t.Errorf("take from a server that does not answer = %v", err)
	}
	_ = d.writeJSON(d.watchOwner(), o)
	if err := c.stopGateWatch(); err != nil || testAlive(cmd.Process.Pid) {
		t.Errorf("stop = %v", err)
	}
	if fileExists(d.watchAsk()) {
		t.Error("a request is left")
	}
}

func TestGateDetachFails(t *testing.T) {
	h := newGateHome(t)
	c := watchCLI(h)
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	c.exe = filepath.Join(h.dir, "gone")
	if c.detachGateWatch(d, time.Second, 0, false, false) == nil {
		t.Error("a program that is not there began")
	}
	t.Setenv(helperEnv, "exit-stderr")
	c.exe = h.exe
	if err := c.detachGateWatch(d, time.Second, 0, false, false); err == nil || !strings.Contains(err.Error(), "ended at once") {
		t.Errorf("one that ends at once = %v", err)
	}
	t.Setenv(helperEnv, "sleep")
	old := gateFirstWait
	gateFirstWait = 50 * time.Millisecond
	defer func() { gateFirstWait = old }()
	if err := c.detachGateWatch(d, time.Second, 0, false, false); err == nil || !strings.Contains(err.Error(), "gave no reading") {
		t.Errorf("one that never measures = %v", err)
	}
	// The directory cannot be made.
	c.home = filepath.Join(h.dir, "file")
	_ = os.WriteFile(c.home, nil, 0o600)
	h.vars = append(h.vars, "XDG_STATE_HOME="+c.home, "LOCALAPPDATA="+c.home)
	if c.cmdGateWatch(nil) == nil {
		t.Error("watching without a directory")
	}
}

// In a terminal it prints each verdict; notifications that do not work are said
// once, and another watcher's request ends it.
func TestGateWatchInTerminal(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("osascript is there on every Mac: it would show a notification")
	}
	oldSampler, oldShell := newGateSampler, gatePowerShell
	defer func() { newGateSampler, gatePowerShell = oldSampler, oldShell }()
	h := newGateHome(t)
	h.config(`{"minFree": "1MB"}`) // this machine's own disk does not count
	file := h.reading(gateReading{Memory: ptr(99.0)})
	newGateSampler = func() gateSampler { return testSampler(file) }
	gatePowerShell = func() string { return "" }
	t.Setenv("PATH", t.TempDir())
	h.set("PATH", t.TempDir()) // no tool whose cache could be asked for
	c := watchCLI(h)
	said := &syncText{}
	c.out, c.outTTY = said, true
	ended := make(chan error, 1)
	go func() { ended <- c.cmdGateWatch([]string{"--notify", "--caches", "--interval", "1s"}) }()
	gateUntil(t, "it says so", func() bool { return strings.Contains(said.String(), "do not work") })
	h.reading(gateReading{})
	gateUntil(t, "the end is seen", func() bool { return strings.Contains(said.String(), "go: the machine is not busy") })
	o, _, _ := h.gates().owner()
	if err := h.gates().askToGo(o.ID); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; err != nil || strings.Count(said.String(), "do not work") != 1 || !strings.Contains(said.String(), "hold: overloaded") || !strings.Contains(said.String(), "The watcher ended") {
		t.Errorf("%v\n%s", err, said)
	}
}

func TestGateWatchDamagedDirectory(t *testing.T) {
	c := watchCLI(newGateHome(t))
	d, _ := c.makeGateDir()
	if err := os.Mkdir(d.watchLock(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := c.cmdGateWatch(nil); err == nil || !strings.Contains(err.Error(), "cannot use") {
		t.Errorf("a folder for the lock = %v", err)
	}
	// Not known to be free, so nothing is said to be gone, and nothing removed.
	if err := c.stopGateWatch(); err == nil || !strings.Contains(err.Error(), "cannot tell") {
		t.Errorf("stop = %v", err)
	}
	if left := c.removeGate(); left != nil || !isDir(string(d)) {
		t.Errorf("removed without knowing: %v", left)
	}
	os.Remove(d.watchLock())
	w := testWatch(t, d, watchStandalone)
	if err := w.take(time.Now()); err != nil {
		t.Fatal(err)
	}
	defer w.release()
	writeFile(t, filepath.Join(d.watchAsk(), "x"), "")
	if c.stopGateWatch() == nil {
		t.Error("a request that cannot be written, and no error")
	}
}

func TestGateUninstallKeepsWhatItCannotRemove(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder this user may not change")
	}
	c := watchCLI(newGateHome(t))
	d, _ := c.makeGateDir()
	sub := filepath.Join(string(d), "sub")
	writeFile(t, filepath.Join(sub, "x"), "")
	_ = os.Chmod(sub, 0o500)
	defer os.Chmod(sub, 0o700)
	if left := c.removeGate(); len(left) != 1 || left[0] != string(d) {
		t.Errorf("left = %v", left)
	}
}

func TestGateUninstall(t *testing.T) {
	shortAskWait(t, 100*time.Millisecond)
	h := newGateHome(t)
	c := watchCLI(h)
	if left := c.removeGate(); left != nil || c.out.(*strings.Builder).Len() != 0 {
		t.Errorf("without a gate: %v, %s", left, c.out)
	}
	cmd := startDeaf(t, h, "0.0.1")
	k := testTicket(t, h.gates(), "go build")
	if left := c.removeGate(); left != nil || testAlive(cmd.Process.Pid) || !isDir(string(h.gates())) || !strings.Contains(c.out.(*strings.Builder).String(), "1 command still") {
		t.Errorf("while a command waits: %v, %s", left, c.out)
	}
	k.close()
	if left := c.removeGate(); left != nil || isDir(string(h.gates())) {
		t.Errorf("left %v", left)
	}
	// The server is not stopped by it.
	d, _ := c.makeGateDir()
	w := testWatch(t, d, watchServer)
	if err := w.take(time.Now()); err != nil {
		t.Fatal(err)
	}
	c.removeGate()
	if w.askedToGo() || !isDir(string(d)) {
		t.Error("the server was asked to go, or lost its directory")
	}
	w.release()
	// One that cannot be stopped is said.
	d, _ = c.makeGateDir()
	w = testWatch(t, d, watchStandalone)
	if err := w.take(time.Now()); err != nil {
		t.Fatal(err)
	}
	c.removeGate()
	if !isDir(string(d)) || !strings.Contains(c.out.(*strings.Builder).String(), "Could not stop") {
		t.Errorf("said %s", c.out)
	}
	w.release()
}

func TestUninstallRemovesGate(t *testing.T) {
	tc := installedCLI(t, "linux")
	writeFile(t, filepath.Join(string(tc.gateDir()), "slot-00.lock"), "")
	if code := tc.main([]string{"uninstall"}); code != 0 || isDir(string(tc.gateDir())) {
		t.Fatalf("%d, %s", code, tc.stderr.String())
	}
}

// Only the process that began at that time is ended, and never on a guess.
func TestGateEndProcess(t *testing.T) {
	h := newGateHome(t)
	work := t.TempDir()
	cmd := h.command("do", "tree", work, "1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	go func() { _ = cmd.Wait() }()
	t.Cleanup(func() { testKill(pid); gateGone(t, []int{pid}) })
	start, known := gateStartOf(pid)
	if !known || start == 0 {
		t.Fatalf("start = %d, %v", start, known)
	}
	for _, x := range []struct {
		pid   int
		start uint64
		want  error
	}{{pid, 0, errGateUncertain}, {0, start, errGateUncertain}, {-1, start, errGateUncertain}, {pid, start + 1, nil}, {1 << 30, start, nil}} {
		if err := endGateProcess(x.pid, x.start, time.Second); !errors.Is(err, x.want) || !testAlive(pid) {
			t.Fatalf("%d %d = %v, alive %v", x.pid, x.start, err, testAlive(pid))
		}
	}
	if err := endGateProcess(pid, start, 20*time.Second); err != nil || testAlive(pid) {
		t.Errorf("ended = %v", err)
	}
}
