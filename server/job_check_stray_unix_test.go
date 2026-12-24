//go:build linux || darwin

package main

import (
	"bytes"
	"context"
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
