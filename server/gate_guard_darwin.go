package main

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// adoptOrphans does nothing: macOS hands every orphan to launchd. endTree
// stops the whole tree before it kills any of it, so no process loses its
// parent while it is looked for; one that lost it before is not found.
func adoptOrphans(bool) {}

func orphanParent() int { return 1 }

// taskpolicy runs a program with background CPU and disk priority.
const taskpolicy = "/usr/sbin/taskpolicy"

func startAtPriority(low bool, path string, argv []string) (int, error) {
	if low {
		argv = append([]string{"taskpolicy", "-b", path}, argv[1:]...)
		path = taskpolicy
	}
	return syscall.ForkExec(path, argv, &syscall.ProcAttr{Env: os.Environ(), Files: []uintptr{0, 1, 2}})
}

// Process states of sys/proc.h.
const (
	darwinStopped = 4
	darwinZombie  = 5
)

// listProcs lists every process. It runs no program: `ps` may take long on a
// machine as busy as this one can be.
func listProcs() []gateProc {
	list, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	out := make([]gateProc, 0, len(list))
	for _, k := range list {
		p := gateProc{pid: int(k.Proc.P_pid), ppid: int(k.Eproc.Ppid), state: 'R',
			start: uint64(k.Proc.P_starttime.Sec)*1e6 + uint64(k.Proc.P_starttime.Usec)}
		switch k.Proc.P_stat {
		case darwinStopped:
			p.state = 'T'
		case darwinZombie:
			p.state = 'Z'
		}
		out = append(out, p)
	}
	return out
}

func gateSelf(exe string) string { return exe }
