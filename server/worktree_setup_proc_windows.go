//go:build windows

package main

import (
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// setupShellPathOS is Windows PowerShell in the system dir, found through
// the system, not PATH or %SystemRoot%.
func setupShellPathOS() string {
	dir, err := windows.GetSystemDirectory()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe")
}

func setupShellArgs(line string) []string {
	return []string{"-NoProfile", "-NonInteractive", "-Command", line}
}

// setupSysProcAttr: no console window (the service has none).
func setupSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// setupProc is the kill-on-close Job Object a command runs in. The command
// runs for a moment before it joins, as the observer's does.
type setupProc struct{ job windows.Handle }

func attachSetupProc(cmd *exec.Cmd) (setupProc, error) {
	job, err := newKillOnCloseJob()
	if err != nil {
		return setupProc{}, err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		windows.CloseHandle(job)
		return setupProc{}, err
	}
	defer windows.CloseHandle(proc)
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		windows.CloseHandle(job)
		return setupProc{}, err
	}
	return setupProc{job: job}, nil
}

// kill ends every process in the job (or the command alone without one).
func (p setupProc) kill(cmd *exec.Cmd) {
	if p.job != 0 {
		windows.TerminateJobObject(p.job, 1)
		return
	}
	if cmd.ProcessState == nil {
		cmd.Process.Kill()
	}
}

func (p setupProc) close() {
	if p.job != 0 {
		windows.CloseHandle(p.job)
	}
}
