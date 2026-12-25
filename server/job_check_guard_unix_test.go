//go:build linux || darwin

package main

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRunGuardedCommand(t *testing.T) {
	h := quickGate(t)
	run := func(exe, line string) (int, string) {
		t.Helper()
		var out bytes.Buffer
		code, _, err := runGuardedCommand(t.Context(), exe, nil, t.TempDir(), terminalEnv(), line, &out)
		if err != nil {
			t.Fatal(err)
		}
		return code, out.String()
	}
	// The binary went away (an update): no guard, the command all the same.
	if code, out := run(filepath.Join(t.TempDir(), "gone"), "echo ran; exit 4"); code != 4 || !strings.Contains(out, "ran\n") || !strings.Contains(out, "runs without a guard") {
		t.Errorf("without a guard = %d %q", code, out)
	}
	if code, _ := run(h.exe, "kill -TERM $$"); code != 143 {
		t.Errorf("ended by a signal = %d", code)
	}
	// The guard killed on its own: a failure, and nothing is left running.
	work := t.TempDir()
	go func() {
		// Until both are listed: one list may come without them.
		for ; t.Context().Err() == nil; time.Sleep(5 * time.Millisecond) {
			if pids := tickers(work); len(pids) == 1 {
				if guard := parentOf(parentOf(pids[0])); guard > 1 {
					testKill(guard)
					return
				}
			}
		}
	}()
	code, out := run(h.exe, "'"+h.exe+"' do tree '"+work+"' 1; true")
	if code == 0 || !strings.Contains(out, "[") {
		t.Errorf("without its guard = %d %q", code, out)
	}
	gateGone(t, tickers(work))
}

// A command that leaves nothing behind has nothing to wait for: macOS lists the
// kernel as PID 0, which to getpgid is whoever asks, and so would never leave
// the guard's group.
func TestRunGuardedCommandWaitsForNobody(t *testing.T) {
	h := quickGate(t)
	const wait = 20 * time.Second
	t.Setenv("GATE_TEST_KILL_WAIT", wait.String())
	for _, kernel := range []string{"", "listed"} {
		t.Setenv("GATE_TEST_KERNEL", kernel)
		began := time.Now()
		code, _, err := runGuardedCommand(t.Context(), h.exe, nil, t.TempDir(), terminalEnv(), "exit 3", &bytes.Buffer{})
		if took := time.Since(began); code != 3 || err != nil || took >= wait {
			t.Errorf("kernel %q: %d, %v after %s", kernel, code, err, took)
		}
	}
}

// parentOf is the parent of pid, 0 when it is not listed.
func parentOf(pid int) int {
	for _, p := range gateProcs() {
		if p.pid == pid {
			return p.ppid
		}
	}
	return 0
}

// The guard killed as the command begins: it ends, and is not run once more.
func TestRunGuardedCommandNotTwice(t *testing.T) {
	h := quickGate(t)
	for when, code := range map[string]int{"running": 0, "unheld": 0} {
		file, work := filepath.Join(t.TempDir(), "pid"), t.TempDir()
		// The shell writes its line before it starts anything, and the guard dies
		// only once it has; "true" keeps the shell from becoming its last command.
		env := append(terminalEnv(), "GATE_TEST_GUARD_DIES="+when+" "+file)
		var out bytes.Buffer
		line := "echo $$ >> '" + filepath.Join(work, "ran") + "'; '" + h.exe + "' do tree '" + work + "' 1; true"
		if when == "unheld" {
			line = "echo $$ >> '" + filepath.Join(work, "ran") + "'"
		}
		got, _, err := runGuardedCommand(t.Context(), h.exe, nil, t.TempDir(), env, line, &out)
		if (err != nil) != (when == "running") || got != code {
			t.Errorf("%s: %d, %v", when, got, err)
		}
		if n := len(fileLines(filepath.Join(work, "ran"))); n != 1 {
			t.Errorf("%s: it ran %d times, %q", when, n, out.String())
		}
		// The command may be ended before it has written anything itself.
		pids := tickers(work)
		for _, s := range fileLines(file) {
			pid, _ := strconv.Atoi(s)
			pids = append(pids, pid)
		}
		if when == "running" && len(pids) < 2 {
			t.Errorf("processes of the command = %v", pids)
		}
		gateGone(t, pids)
	}
}

// The number of a guard that has ended may be another process's: that one gets
// no signal. While it cannot be told, the guard itself ends the command.
func TestCheckGroupSame(t *testing.T) {
	h := quickGate(t)
	c := exec.Command("sleep", "60")
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = c.Wait(); close(done) }()
	defer func() { gateProcNow = lookProc }()
	group := guardGroup(c.Process.Pid)
	later := group
	later.guard.start++
	if later.kill(nil) || (checkGroup{gateProc{pid: c.Process.Pid}}).kill(nil) {
		t.Error("another process was taken for the guard")
	}
	gateProcNow = func(int) (gateProc, bool) { return gateProc{}, false }
	if group.kill(nil) {
		t.Error("a process nobody could look up was taken for the guard")
	}
	if !testAlive(c.Process.Pid) {
		t.Fatal("it got a signal")
	}
	work := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		for len(tickers(work)) < 2 && t.Context().Err() == nil {
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
	}()
	if _, _, err := runGuardedCommand(ctx, h.exe, nil, t.TempDir(), terminalEnv(), "'"+h.exe+"' do tree '"+work+"' 2", &bytes.Buffer{}); err != nil {
		t.Error(err)
	}
	if pids := tickers(work); len(pids) != 2 || anyAlive(pids) {
		t.Errorf("left running: %v", pids)
	}
	gateProcNow = lookProc
	if !group.kill(nil) {
		t.Error("the guard's own group was left alone")
	}
	<-done
}

// What the command left behind, and does not end when asked, ends before the
// slot is free, also when the server is killed in between.
func TestCheckSlotServerKilledAtTheEnd(t *testing.T) {
	h := quickGate(t)
	wt := t.TempDir()
	left := `sh -c 'trap "" TERM; echo > "$0/tick-$$"; while :; do sleep 0.05; done' '` + wt + `' &
while ! ls '` + wt + `'/tick-* >/dev/null 2>&1; do sleep 0.02; done; echo > '` + wt + `/ended'`
	server := h.command("do", "check", wt, left)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the command ended", func() bool { return fileExists(filepath.Join(wt, "ended")) })
	pids := tickers(wt)
	defer func() {
		for _, p := range pids {
			testKill(p)
		}
	}()
	if len(pids) != 1 || !testAlive(pids[0]) || h.slotsFree() {
		t.Fatalf("left %v, slots free %t", pids, h.slotsFree())
	}
	_ = server.Process.Kill()
	_ = server.Wait()
	gateUntil(t, "the slot is free", func() bool {
		free := h.slotsFree() // first: both may change in between
		if free && anyAlive(pids) {
			t.Fatal("the slot is free beside what the command left")
		}
		return free
	})
}

// The end of a check's own group: a list that never can be read, and nobody left.
func TestEndOwnGroup(t *testing.T) {
	defer func(was time.Duration) { gateProcs, setupKillWait = listProcs, was }(setupKillWait)
	setupKillWait = 100 * time.Millisecond
	gateProcs = func() []gateProc { return nil }
	began := time.Now()
	endOwnGroup(0)
	if time.Since(began) < setupKillWait {
		t.Error("it did not look again")
	}
	gateProcs = func() []gateProc { return []gateProc{{pid: 1 << 30, start: 1}} }
	endOwnGroup(time.Minute)
	if time.Since(began) > 30*time.Second {
		t.Error("it waited for nobody")
	}
}

// A process that takes no signal for a while is ended once it does.
func TestEndTreeOfWhatTakesNoSignal(t *testing.T) {
	defer func(was time.Duration) { gateKill, setupKillWait = syscall.Kill, was }(setupKillWait)
	setupKillWait = 50 * time.Millisecond
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p, _ := gateProcNow(cmd.Process.Pid)
	began := time.Now()
	gateKill = func(pid int, sig syscall.Signal) error {
		if time.Since(began) < 4*setupKillWait {
			return syscall.EPERM
		}
		return syscall.Kill(pid, sig)
	}
	endTree(p)
	if err := cmd.Wait(); err == nil {
		t.Error("it ended by itself")
	}
}
