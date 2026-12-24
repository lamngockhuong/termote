package main

import (
	"testing"

	"golang.org/x/sys/windows"
)

// gateGuardHoldsSlot: Windows frees the lock and ends the job when the gate's
// handles close, in no fixed order.
const gateGuardHoldsSlot = false

func testPauseTree(t *testing.T, pids []int) {
	t.Helper()
	for _, pid := range pids {
		p, err := windows.OpenProcess(windows.PROCESS_SUSPEND_RESUME, false, uint32(pid))
		if err != nil {
			t.Fatal(err)
		}
		if err := ntProcess(procNtSuspendProcess, p); err != nil {
			t.Fatal(err)
		}
		windows.CloseHandle(p)
	}
}

// testGuardHooks: Windows has no guard process.
func testGuardHooks() {}
