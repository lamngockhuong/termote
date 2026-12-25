//go:build !windows

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// testAlive reports whether pid runs; one that only waits to be collected does
// not.
func testAlive(pid int) bool {
	for _, p := range gateProcs() {
		if p.pid == pid {
			return p.state != 'Z'
		}
	}
	return false
}

func testKill(pid int) { _ = syscall.Kill(pid, syscall.SIGKILL) }

// testHasChild reports whether a process started by pid, which has ended, is
// still there. Unix gives it another parent; the guard's own tests cover it.
func testHasChild(int) bool { return false }

// testPriority is only asked for on Windows.
func testPriority() string { return "" }

// shutProcess is only asked for on Windows.
func shutProcess() error { return nil }

// leaveGroup gives this process a group of its own, or a session, and has it
// ignore SIGTERM.
func leaveGroup(session bool) {
	signal.Ignore(syscall.SIGTERM)
	leave := func() error { return syscall.Setpgid(0, 0) }
	if session {
		leave = func() error { _, err := syscall.Setsid(); return err }
	}
	if leave() != nil {
		os.Exit(9)
	}
}
