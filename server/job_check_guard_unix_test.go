//go:build linux || darwin

package main

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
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
		code, err := runGuardedCommand(t.Context(), exe, nil, t.TempDir(), terminalEnv(), line, &out)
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
		deadline := time.Now().Add(20 * time.Second)
		for len(tickers(work)) < 1 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		pids := tickers(work)
		for _, p := range gateProcs() {
			if len(pids) == 1 && p.pid == pids[0] {
				testKill(guardOf(p.ppid))
			}
		}
	}()
	code, out := run(h.exe, "'"+h.exe+"' do tree '"+work+"' 1; true")
	if code == 0 || !strings.Contains(out, "[") {
		t.Errorf("without its guard = %d %q", code, out)
	}
	gateGone(t, tickers(work))
}

// guardOf is the parent of the shell pid.
func guardOf(pid int) int {
	for _, p := range gateProcs() {
		if p.pid == pid {
			return p.ppid
		}
	}
	return pid
}

// The guard killed as the command begins: it ends, and is not run once more.
func TestRunGuardedCommandNotTwice(t *testing.T) {
	h := quickGate(t)
	for when, code := range map[string]int{"running": 0, "unheld": 0} {
		file, work := filepath.Join(t.TempDir(), "pid"), t.TempDir()
		env := append(terminalEnv(), "GATE_TEST_GUARD_DIES="+when+" "+file)
		var out bytes.Buffer
		line := "echo $$ >> '" + filepath.Join(work, "ran") + "'; '" + h.exe + "' do tree '" + work + "' 1"
		if when == "unheld" {
			line = "echo $$ >> '" + filepath.Join(work, "ran") + "'"
		}
		got, err := runGuardedCommand(t.Context(), h.exe, nil, t.TempDir(), env, line, &out)
		if (err != nil) != (when == "running") || got != code {
			t.Errorf("%s: %d, %v", when, got, err)
		}
		if n := len(fileLines(filepath.Join(work, "ran"))); n != 1 {
			t.Errorf("%s: it ran %d times, %q", when, n, out.String())
		}
		if anyAlive(tickers(work)) {
			t.Errorf("%s: the command runs on", when)
		}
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
	if _, err := runGuardedCommand(ctx, h.exe, nil, t.TempDir(), terminalEnv(), "'"+h.exe+"' do tree '"+work+"' 2", &bytes.Buffer{}); err != nil {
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
		alive := anyAlive(pids)
		free := h.slotsFree()
		if free && alive {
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
