//go:build linux || darwin

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"runtime"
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
	t.Setenv("GATE_TEST_KILL_WAIT", "200ms")
	was := setupKillWait
	t.Cleanup(func() { setupKillWait = was })
	setupKillWait = 200 * time.Millisecond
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
		if _, err := runGuardedCommand(ctx, h.exe, nil, t.TempDir(), terminalEnv(), line, &bytes.Buffer{}); err != nil {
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
	if _, err := runGuardedCommand(ctx, h.exe, nil, t.TempDir(), terminalEnv(), line, &bytes.Buffer{}); err != nil {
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
			code, err := runGuardedCommand(ctx, h.exe, nil, t.TempDir(), append(terminalEnv(), "GATE_TEST_GUARD_DIES=stuck-"+when+" "+file),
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
