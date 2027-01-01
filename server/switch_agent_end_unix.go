//go:build !windows

package main

import (
	"os"
	"syscall"
)

// endProcess sends SIGTERM to the process pid that started at start, and to
// no other: never its group. The handle is taken first (a pidfd on Linux), so
// an id used again after the check gets nothing there.
func endProcess(pid int, start string) error {
	if pid <= 1 || pid == os.Getpid() {
		return os.ErrInvalid
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	defer p.Release()
	if now, ok := procStartTime(pid); !ok || now != start {
		return os.ErrProcessDone
	}
	return p.Signal(syscall.SIGTERM)
}
