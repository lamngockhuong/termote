package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows needs no guard process: the command runs in a Job Object that ends
// every process in it when its last handle closes, as it does when the gate is
// killed. The gate joins the job itself before it starts the command, so the
// command is in it from its first moment: one put there afterwards would stay
// behind when the gate is killed in between.

var (
	gateNtdll                = windows.NewLazySystemDLL("ntdll.dll")
	procIsProcessInJob       = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")
	procNtSuspendProcess     = gateNtdll.NewProc("NtSuspendProcess")
	procNtResumeProcess      = gateNtdll.NewProc("NtResumeProcess")
	procNtSetInformationProc = gateNtdll.NewProc("NtSetInformationProcess")
)

const (
	processIoPriority = 33
	ioPriorityLow     = 1
)

type jobChild struct {
	mu     sync.Mutex
	job    windows.Handle
	paused []windows.Handle // the processes a pause stopped, held open
	ended  chan gateExit
}

// gateCmd builds the process: a batch file goes through cmd.exe.
func gateCmd(s gateSpec) (*exec.Cmd, error) {
	cmd := &exec.Cmd{Path: s.path, Args: s.argv, Env: s.vars, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, SysProcAttr: &syscall.SysProcAttr{}}
	dir, err := os.Getwd()
	if err != nil {
		dir = `\\` // not known: no batch file is run in it
	}
	if err := throughCmd(cmd, dir); err != nil {
		return nil, err
	}
	return cmd, nil
}

// throughCmd has cmd, to be started in dir, run through cmd.exe when its
// program is a batch file.
func throughCmd(cmd *exec.Cmd, dir string) error {
	if !isBatchFile(cmd.Path) {
		return nil
	}
	if strings.HasPrefix(dir, `\\`) {
		// cmd.exe would run it in the Windows directory instead.
		return errors.New("cmd.exe cannot run a .cmd or .bat file from a network (UNC) directory")
	}
	line, err := batchLine(cmd.Path, cmd.Args[1:])
	if err != nil {
		return err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd.Path, cmd.SysProcAttr.CmdLine = filepath.Join(system, "cmd.exe"), line
	return nil
}

func startGateChild(_ context.Context, s gateSpec) (gateChild, error) {
	cmd, err := gateCmd(s)
	if err != nil {
		return nil, err
	}
	job, err := newKillOnCloseJob()
	if err != nil {
		return nil, err
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	// Suspended until its disk priority is set.
	cmd.SysProcAttr.CreationFlags = windows.CREATE_SUSPENDED
	if s.low {
		cmd.SysProcAttr.CreationFlags |= windows.BELOW_NORMAL_PRIORITY_CLASS
	}
	if err := cmd.Start(); err != nil {
		closeGateJob(job)
		return nil, err
	}
	if err := releaseProcess(uint32(cmd.Process.Pid), s.low); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		closeGateJob(job)
		return nil, err
	}
	c := &jobChild{job: job, ended: make(chan gateExit, 1)}
	go func() {
		_ = cmd.Wait()
		c.close()
		c.ended <- gateExit{code: cmd.ProcessState.ExitCode()}
	}()
	return c, nil
}

// closeGateJob closes the job without ending anything in it, the gate first of
// all.
func closeGateJob(job windows.Handle) {
	var free windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&free)), uint32(unsafe.Sizeof(free))); err != nil {
		return // closing it now would end this process
	}
	windows.CloseHandle(job)
}

// releaseProcess lets the suspended process pid run. The disk priority is a
// wish: without it the CPU priority still counts.
func releaseProcess(pid uint32, low bool) error {
	p, err := windows.OpenProcess(windows.PROCESS_SUSPEND_RESUME|windows.PROCESS_SET_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(p)
	if low {
		v := uint32(ioPriorityLow)
		_, _, _ = procNtSetInformationProc.Call(uintptr(p), processIoPriority, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
	}
	return ntProcess(procNtResumeProcess, p)
}

func ntProcess(proc *windows.LazyProc, p windows.Handle) error {
	if status, _, _ := proc.Call(uintptr(p)); int32(status) < 0 {
		return windows.NTStatus(uint32(status))
	}
	return nil
}

// close lets what the command left running go on, and closes the job.
func (c *jobChild) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resumeLocked()
	closeGateJob(c.job)
	c.job = 0
}

// signal only lets a paused command go on: the console gives Ctrl-C and its
// closing to every process on it, the command too.
func (c *jobChild) signal(os.Signal) { c.resume() }

func (c *jobChild) interrupted(os.Signal) { c.resume() }

// jobProcesses lists the PIDs in job.
func jobProcesses(job windows.Handle) ([]uint32, error) {
	var list struct {
		Assigned, Count uint32
		IDs             [4096]uintptr
	}
	err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil)
	if err != nil {
		return nil, err
	}
	out := make([]uint32, 0, list.Count)
	for _, id := range list.IDs[:list.Count] {
		out = append(out, uint32(id))
	}
	return out, nil
}

func inGateJob(p, job windows.Handle) bool {
	var in int32
	ok, _, _ := procIsProcessInJob.Call(uintptr(p), uintptr(job), uintptr(unsafe.Pointer(&in)))
	return ok != 0 && in != 0
}

// How often pause looks at the job, and how often in a row a process may
// refuse: one that is just ending does so for a moment.
const (
	jobLooks    = 100
	jobRefusals = 20
)

// pause suspends every process in the job, looking again until a look finds no
// new one. When one cannot be suspended the others go on, and it fails.
func (c *jobChild) pause() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job == 0 {
		return errors.New("the command has ended")
	}
	if len(c.paused) > 0 {
		return nil
	}
	seen := map[uint32]bool{uint32(os.Getpid()): true} // the gate itself goes on
	refused := 0
	for look := 0; ; look++ {
		pids, err := jobProcesses(c.job)
		if err != nil {
			c.resumeLocked()
			return err
		}
		fresh, refusal := false, false
		for _, pid := range pids {
			if seen[pid] {
				continue
			}
			fresh = true
			p, err := windows.OpenProcess(windows.PROCESS_SUSPEND_RESUME|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
			if err != nil {
				refusal = true
				continue
			}
			if !inGateJob(p, c.job) {
				windows.CloseHandle(p) // its PID already belongs to another
				continue
			}
			if err := ntProcess(procNtSuspendProcess, p); err != nil {
				windows.CloseHandle(p)
				refusal = true
				continue
			}
			seen[pid] = true
			c.paused = append(c.paused, p)
		}
		if !fresh {
			break
		}
		if refusal {
			refused++
			time.Sleep(10 * time.Millisecond)
		} else {
			refused = 0
		}
		if refused >= jobRefusals || look >= jobLooks {
			c.resumeLocked()
			return errors.New("one of its processes cannot be suspended")
		}
	}
	if len(c.paused) == 0 {
		return fmt.Errorf("no process could be suspended")
	}
	return nil
}

func (c *jobChild) resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resumeLocked()
}

func (c *jobChild) resumeLocked() {
	for _, p := range c.paused {
		_ = ntProcess(procNtResumeProcess, p)
		windows.CloseHandle(p)
	}
	c.paused = nil
}

func (c *jobChild) done() <-chan gateExit { return c.ended }

// runGateGuard and runGateHeld have nothing to do here.
func runGateGuard([]string) int { return 2 }
func runGateHeld([]string) int  { return 2 }

// gateStartOf tells pid's process apart from a later one with that number: 0
// when it has ended. known is false when that could not be found out.
func gateStartOf(pid int) (start uint64, known bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return 0, errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	if s, err := windows.WaitForSingleObject(h, 0); err == nil && s == windows.WAIT_OBJECT_0 {
		return 0, true // ended, and somebody still holds a handle to it
	}
	return gateStartOfHandle(h)
}

func gateStartOfHandle(h windows.Handle) (start uint64, known bool) {
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0, false
	}
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime), true
}

// endGateProcess ends the process known by its PID and start time, and waits
// for it. The open handle keeps the PID from passing to another meanwhile.
func endGateProcess(pid int, start uint64, wait time.Duration) error {
	if pid <= 0 || start == 0 {
		return errGateUncertain
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil // already gone
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	now, known := gateStartOfHandle(h)
	if !known {
		return errGateUncertain
	}
	if now != start {
		return nil // it has ended, and the PID is another's
	}
	// Refused for one that is just ending, too: the wait tells.
	refused := windows.TerminateProcess(h, 1)
	if s, err := windows.WaitForSingleObject(h, uint32(wait.Milliseconds())); err == nil && s == windows.WAIT_OBJECT_0 {
		return nil
	}
	return errors.Join(errors.New("it does not end"), refused)
}

// gateStillParent reports whether parent is the process that started child: one
// that began later only has the number of the one that did.
func gateStillParent(parent, child int) bool {
	a, _ := gateStartOf(parent)
	b, _ := gateStartOf(child)
	return a != 0 && b != 0 && a <= b
}

// gateParents is the parent of every process. Windows keeps the number of a
// parent that has ended.
func gateParents() map[int]int {
	out := map[int]int{}
	_ = toolhelpProcesses(func(pid, parent int) { out[pid] = parent })
	return out
}

// runNested runs the command in the outer gate's job and ends with its status.
func runNested(s gateSpec) error {
	cmd, err := gateCmd(s)
	if err != nil {
		return err
	}
	ignored := make(chan os.Signal, 1)
	signal.Notify(ignored, gateSignals()...)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Wait()
	return &exitError{code: cmd.ProcessState.ExitCode()}
}

func gateSelf(exe string) string { return exe }
