//go:build !windows

package main

import (
	"os/exec"
	"syscall"
	"time"
)

func setupShellPathOS() string { return "/bin/sh" }

func setupShellArgs(line string) []string { return []string{"-c", line} }

// setupSysProcAttr starts a command in a process group of its own, so the
// whole tree it starts can be ended.
func setupSysProcAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// setupProc is a started command's process group.
type setupProc struct{ pgid int }

func attachSetupProc(cmd *exec.Cmd) (setupProc, error) {
	return setupProc{pgid: cmd.Process.Pid}, nil
}

// kill ends the group: SIGTERM, then SIGKILL to what is still there after
// setupKillWait. Nothing is sent to a group that is gone.
func (p setupProc) kill(cmd *exec.Cmd) {
	if p.pgid <= 0 || syscall.Kill(-p.pgid, 0) != nil {
		return
	}
	syscall.Kill(-p.pgid, syscall.SIGTERM)
	deadline := time.Now().Add(setupKillWait)
	for time.Now().Before(deadline) {
		if syscall.Kill(-p.pgid, 0) != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	syscall.Kill(-p.pgid, syscall.SIGKILL)
}

func (p setupProc) close() {}
