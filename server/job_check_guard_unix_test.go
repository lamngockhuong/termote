//go:build linux || darwin

package main

import (
	"bytes"
	"path/filepath"
	"strings"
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
	gateUntil(t, "nothing is left", func() bool { return !anyAlive(tickers(work)) })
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
