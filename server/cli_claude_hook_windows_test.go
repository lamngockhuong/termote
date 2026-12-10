package main

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// startWaitingProcess starts a process that runs until killed.
func startWaitingProcess(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("ping", "-n", "120", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return cmd
}

func TestProcessWatchSeesTheProcessEnd(t *testing.T) {
	cmd := startWaitingProcess(t)
	// self: the process itself, created no later than the watched one
	self, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(self)
	w := openProcessWatch(cmd.Process.Pid, self)
	defer w.release()
	if !w.alive() {
		t.Fatal("a running process is not alive")
	}
	cmd.Process.Kill()
	cmd.Wait()
	if w.alive() {
		t.Fatal("an ended process is still alive")
	}
}

func TestProcessWatchRefusesAProcessNewerThanSelf(t *testing.T) {
	// The child was created after this test process: as a parent pid that
	// went to a new process would be
	cmd := startWaitingProcess(t)
	w := openProcessWatch(cmd.Process.Pid, windows.CurrentProcess())
	defer w.release()
	if w.alive() {
		t.Fatal("a process created after the hook was taken as its parent")
	}
}

func TestProcessWatchGoneWhenItCannotOpen(t *testing.T) {
	w := openProcessWatch(0, windows.CurrentProcess())
	defer w.release()
	if w.alive() {
		t.Fatal("pid 0 taken as alive")
	}
}

func TestOpenParentSeesTheRunningParent(t *testing.T) {
	w := openParent()
	defer w.release()
	if !w.alive() {
		t.Fatal("the test's own parent (go test) taken as gone")
	}
}
