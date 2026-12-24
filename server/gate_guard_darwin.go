package main

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// becomeSubreaper does nothing: macOS hands every orphan to launchd. endTree
// stops the whole tree before it kills any of it, so no process loses its
// parent while it is looked for; one that lost it before is not found.
func becomeSubreaper() {}

// stopProcess stops this process.
func stopProcess() { _ = syscall.Kill(os.Getpid(), syscall.SIGSTOP) }

// taskpolicy runs a program with background CPU and disk priority.
const taskpolicy = "/usr/sbin/taskpolicy"

// commandLine is what runs the command.
func commandLine(low bool, path string, argv []string) (string, []string) {
	if low {
		return taskpolicy, append([]string{"taskpolicy", "-b", path}, argv[1:]...)
	}
	return path, argv
}

// startAtPriority starts a program; the priority is commandLine's here.
func startAtPriority(_ bool, path string, argv []string) (int, error) {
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
		out = append(out, gateProcOf(k))
	}
	return out
}

func gateProcOf(k unix.KinfoProc) gateProc {
	p := gateProc{pid: int(k.Proc.P_pid), ppid: int(k.Eproc.Ppid), state: 'R',
		start: uint64(k.Proc.P_starttime.Sec)*1e6 + uint64(k.Proc.P_starttime.Usec)}
	switch k.Proc.P_stat {
	case darwinStopped:
		p.state = 'T'
	case darwinZombie:
		p.state = 'Z'
	}
	return p
}

// lookProc is one process now, none (PID 0) when it has ended. known is false
// when that could not be found out.
func lookProc(pid int) (p gateProc, known bool) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err == nil {
		return gateProcOf(*k), true
	}
	return gateProc{}, err == unix.EIO // an answer without a process
}

func gateSelf(exe string) string { return exe }
