//go:build linux || darwin

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A process the command left, in a group of its own, ends before the slot is
// free, however the command ends; one in a session of its own is a daemon on
// purpose and goes on.
func TestCheckLeavesTheGroup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("an orphan goes to launchd, where the guard does not find it")
	}
	h := quickGate(t)
	t.Setenv("GATE_TEST_KILL_WAIT", "1s")
	was := setupKillWait
	t.Cleanup(func() { setupKillWait = was })
	setupKillWait = time.Second
	for _, c := range []struct {
		how     string
		stopped bool
		alive   bool
	}{
		{"group", false, false},
		{"group", true, false},
		{"session", false, true},
	} {
		work := t.TempDir()
		ctx, cancel := context.WithCancel(t.Context())
		line := "'" + h.exe + "' do daemon '" + work + "' " + c.how
		if c.stopped {
			line += `; trap "" TERM; '` + h.exe + "' do tree '" + work + "' 1; true"
			go func() {
				for len(tickers(work)) < 2 && t.Context().Err() == nil {
					time.Sleep(5 * time.Millisecond)
				}
				cancel()
			}()
		}
		if _, _, err := runGuardedCommand(ctx, h.exe, nil, t.TempDir(), terminalEnv(), line, &bytes.Buffer{}); err != nil {
			t.Error(err)
		}
		cancel()
		pids := tickers(work)
		if want := map[bool]int{false: 1, true: 2}[c.stopped]; len(pids) != want || anyAlive(pids) != c.alive {
			t.Errorf("%s, stopped %t: of %v some run %t", c.how, c.stopped, pids, anyAlive(pids))
		}
		for _, p := range pids {
			testKill(p)
		}
		gateGone(t, pids)
	}
}

// The guard itself hangs: stopped, the command is ended all the same.
func TestCheckGuardHangs(t *testing.T) {
	h := quickGate(t)
	was := setupKillWait
	t.Cleanup(func() { setupKillWait = was })
	setupKillWait = 200 * time.Millisecond
	work := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		for len(tickers(work)) < 1 && t.Context().Err() == nil {
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
	}()
	line := `trap "" TERM; kill -STOP $PPID; '` + h.exe + "' do tree '" + work + "' 1; true"
	if _, _, err := runGuardedCommand(ctx, h.exe, nil, t.TempDir(), terminalEnv(), line, &bytes.Buffer{}); err != nil {
		t.Error(err)
	}
	pids := tickers(work)
	if len(pids) != 1 {
		t.Errorf("processes of the command = %v", pids)
	}
	gateGone(t, pids)
}

// The guard hangs before it told that the command began: the end of the check
// ends it, and everything the command started, all the same.
func TestCheckGuardStuckStarting(t *testing.T) {
	h := quickGate(t)
	for _, when := range []string{"untold", "told", "running"} {
		file, work := filepath.Join(t.TempDir(), "pid"), t.TempDir()
		ctx, cancel := context.WithCancel(t.Context())
		type result struct {
			code int
			err  error
		}
		ended := make(chan result, 1)
		var out bytes.Buffer
		go func() {
			code, _, err := runGuardedCommand(ctx, h.exe, nil, t.TempDir(), append(terminalEnv(), "GATE_TEST_GUARD_DIES=stuck-"+when+" "+file),
				"'"+h.exe+"' do tree '"+work+"' 1; true", &out)
			ended <- result{code, err}
		}()
		pids := stuckGuard(file, t.Context().Done())
		cancel()
		select {
		case r := <-ended:
			if !errors.Is(r.err, context.Canceled) {
				t.Errorf("%s: %d, %v, %q", when, r.code, r.err, out.String())
			}
			if pids = append(pids, tickers(work)...); anyAlive(pids) {
				t.Errorf("%s: left running: %v", when, pids)
			}
		case <-time.After(20 * time.Second):
			t.Errorf("%s: the check does not end", when)
		}
		for _, p := range pids {
			testKill(p)
		}
		gateGone(t, pids)
	}
}

// A caller that gives up while the command starts all the same gets it, to end
// as any other; one that gives up as the start is told leaves nothing of it.
func TestGuardGivenUpAsItStarts(t *testing.T) {
	h := quickGate(t)
	start := func(ctx context.Context) (*guardedChild, string) {
		t.Helper()
		work := t.TempDir()
		g, err := startGuard(ctx, gateSpec{exe: h.exe, path: h.exe, argv: []string{h.exe, "do", "tree", work, "2"}, vars: terminalEnv(),
			dir: t.TempDir(), out: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		gateUntil(t, "the command and its child", func() bool { return len(tickers(work)) == 2 })
		return g, work
	}
	over, cancel := context.WithCancel(t.Context())
	cancel()
	for _, ctx := range []context.Context{over, t.Context()} {
		g, work := start(ctx)
		pids := append(tickers(work), g.cmd.Process.Pid)
		started := make(chan error, 1)
		started <- nil
		g.giveUp(started)
		if anyAlive(pids) {
			t.Errorf("left running: %v", pids)
		}
		for _, p := range pids {
			testKill(p)
		}
		gateGone(t, pids)
	}
}

// A process nobody here may end keeps the slot, and the checks of its worktree
// waiting, until it ends by itself. The check ends without it.
func TestCheckKeepsTheSlotOfWhatCannotEnd(t *testing.T) {
	h := quickGate(t)
	t.Setenv("GATE_TEST_KILL_WAIT", "200ms")
	was := setupKillWait
	t.Cleanup(func() { setupKillWait = was })
	setupKillWait = 200 * time.Millisecond
	c, _, _ := h.cli()
	for _, stopped := range []bool{false, true} {
		work := t.TempDir()
		t.Setenv("GATE_TEST_ROOTED", work)
		s, err := (&checkGate{c}).wait(t.Context(), work, nil, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		s.begun()
		line := "'" + h.exe + "' do daemon '" + work + "' group"
		if runtime.GOOS != "linux" { // where one that left the group is not found
			line = `sh -c 'trap "" TERM; echo > "$0/tick-$$"; while :; do sleep 0.05; done' '` + work + `' &
while ! ls '` + work + `'/tick-* >/dev/null 2>&1; do sleep 0.02; done`
		}
		ctx, cancel := context.WithCancel(t.Context())
		if stopped {
			line += "; sleep 60"
			go func() {
				for len(tickers(work)) < 1 && t.Context().Err() == nil {
					time.Sleep(5 * time.Millisecond)
				}
				cancel()
			}()
		}
		logDir, id := t.TempDir(), newSetupRunID()
		lg, err := createSetupLog(logDir, id)
		if err != nil {
			t.Fatal(err)
		}
		logs := captureLogs(t)
		ended := make(chan int, 1)
		go func() {
			code, err := s.run(ctx, work, s.environ(terminalEnv()), line, lg)
			if err != nil {
				t.Error(err)
			}
			s.close()
			ended <- code
		}()
		select {
		case code := <-ended:
			lg.Close()
			said, _ := os.ReadFile(filepath.Join(logDir, id+".log"))
			if code != 0 && !stopped || !strings.Contains(string(said), "cannot be ended") || strings.Count(logs.String(), "cannot be ended") != 1 {
				t.Errorf("stopped %t: %d, %q, logs %q", stopped, code, said, logs)
			}
		case <-time.After(20 * time.Second):
			t.Errorf("stopped %t: the check does not end", stopped)
		}
		cancel()
		pids := tickers(work)
		if len(pids) != 1 || !testAlive(pids[0]) || h.slotsFree() {
			t.Errorf("stopped %t: left %v, alive %t, slots free %t", stopped, pids, anyAlive(pids), h.slotsFree())
		}
		next, err := (&checkGate{c}).wait(t.Context(), t.TempDir(), nil, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if running, _ := next.runsIn(setupRunKey(work)); !running {
			t.Errorf("stopped %t: the next check of the worktree would begin", stopped)
		}
		next.close()
		for _, p := range pids {
			testKill(p)
		}
		gateGone(t, pids)
		gateUntil(t, "the slot is free", h.slotsFree)
	}
}
