package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// becomeSubreaper makes an orphan below this process its child, instead of
// init's, so the guard still finds it.
func becomeSubreaper() { _ = unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) }

// stopProcess stops this process. The signal goes to the calling thread, which
// so cannot go on before it has stopped: one for the process may be taken by
// another thread a moment later.
func stopProcess() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	_ = unix.Tgkill(os.Getpid(), unix.Gettid(), unix.SIGSTOP)
}

const (
	gateNice = 10
	// ioprioIdle is IOPRIO_CLASS_IDLE: disk time only when nobody else asks.
	ioprioIdle       = 3 << 13
	ioprioWhoProcess = 1
)

// commandLine is what runs the command.
func commandLine(_ bool, path string, argv []string) (string, []string) { return path, argv }

// startAtPriority starts a program. Linux keeps both priorities by thread and
// a new process takes its thread's, so a low one is set on a thread of its own,
// which ends with the goroutine.
func startAtPriority(low bool, path string, argv []string) (pid int, err error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if low {
			runtime.LockOSThread()
			tid := unix.Gettid()
			// The raw call answers 20 minus the nice value.
			if v, err := unix.Getpriority(unix.PRIO_PROCESS, tid); err == nil && 20-v < gateNice {
				_ = unix.Setpriority(unix.PRIO_PROCESS, tid, gateNice)
			}
			_, _, _ = unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(tid), ioprioIdle)
		}
		pid, err = syscall.ForkExec(path, argv, &syscall.ProcAttr{Env: os.Environ(), Files: []uintptr{0, 1, 2}})
	}()
	<-done
	return pid, err
}

// listProcs lists every process this one can see.
func listProcs() []gateProc {
	dirs, _ := os.ReadDir("/proc")
	out := make([]gateProc, 0, len(dirs))
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		if p, _ := lookProc(pid); p.pid != 0 {
			out = append(out, p)
		}
	}
	return out
}

// lookProc is one process now, none (PID 0) when it has ended. known is false
// when that could not be found out.
func lookProc(pid int) (p gateProc, known bool) {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return gateProc{}, true
	}
	return parseGateStat(pid, b)
}

// parseGateStat reads /proc/<pid>/stat: "pid (name) state ppid ...", the start
// time being field 22. The name may hold spaces and parentheses.
func parseGateStat(pid int, b []byte) (gateProc, bool) {
	f := bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:])
	if len(f) < 20 {
		return gateProc{}, false
	}
	ppid, err1 := strconv.Atoi(string(f[1]))
	start, err2 := strconv.ParseUint(string(f[19]), 10, 64)
	if err1 != nil || err2 != nil {
		return gateProc{}, false
	}
	p := gateProc{pid: pid, ppid: ppid, state: f[0][0], start: start}
	switch p.state {
	case 't':
		p.state = 'T'
	case 'X':
		p.state = 'Z'
	}
	return p, true
}

// gateSelf is this program, also after an update removed its file while the
// gate waited.
func gateSelf(exe string) string {
	if self := "/proc/self/exe"; fileExists(self) {
		return self
	}
	return exe
}
