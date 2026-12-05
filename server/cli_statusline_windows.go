//go:build windows

package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// rawStatuslineCmdLine gives cmd.exe the user's command as written: Go
// would escape its quotes with backslashes, which cmd.exe does not read.
func rawStatuslineCmdLine(cmd *exec.Cmd, name, command string) {
	if !strings.EqualFold(filepath.Base(name), "cmd.exe") {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + command + `"`}
}

// startStatuslineCmd starts cmd in a kill-on-close Job Object only the hook
// holds a handle to (not inheritable), so cmd and every process it starts
// die when end closes the handle or the hook ends, killed included. cmd
// starts suspended and runs only once it is in the job: nothing it starts
// can escape it. Without a job, cmd runs as before.
func startStatuslineCmd(cmd *exec.Cmd) (end func(), err error) {
	job, err := newKillOnCloseJob()
	if err != nil {
		return func() {}, cmd.Start()
	}
	end = func() { windows.CloseHandle(job) }
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := cmd.Start(); err != nil {
		end()
		return nil, err
	}
	pid := uint32(cmd.Process.Pid)
	if err := assignToJob(job, pid); err != nil {
		// Run it anyway, outside a job, as before.
		windows.CloseHandle(job)
		end = func() {}
	}
	if err := resumeProcess(pid); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		end()
		return nil, err
	}
	return end, nil
}

func assignToJob(job windows.Handle, pid uint32) error {
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	return windows.AssignProcessToJobObject(job, proc)
}

// resumeProcess resumes the threads of a process started suspended (only
// its main thread exists then).
func resumeProcess(pid uint32) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snap)
	te := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	resumed := false
	for err = windows.Thread32First(snap, &te); err == nil; err = windows.Thread32Next(snap, &te) {
		if te.OwnerProcessID != pid {
			continue
		}
		th, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, te.ThreadID)
		if err != nil {
			return err
		}
		_, err = windows.ResumeThread(th)
		windows.CloseHandle(th)
		if err != nil {
			return err
		}
		resumed = true
	}
	if !resumed {
		return errors.New("no thread to resume")
	}
	return nil
}
