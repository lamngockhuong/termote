package main

import (
	"bytes"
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

const (
	gateNice = 10
	// ioprioIdle is IOPRIO_CLASS_IDLE: disk time only when nobody else asks.
	ioprioIdle       = 3 << 13
	ioprioWhoProcess = 1
)

// startAtPriority starts the command. Linux keeps both priorities by thread and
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

// gateProcs lists every process this one can see.
func gateProcs() []gateProc {
	dirs, _ := os.ReadDir("/proc")
	out := make([]gateProc, 0, len(dirs))
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", d.Name(), "stat"))
		if err != nil {
			continue
		}
		if p, ok := parseGateStat(pid, b); ok {
			out = append(out, p)
		}
	}
	return out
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
