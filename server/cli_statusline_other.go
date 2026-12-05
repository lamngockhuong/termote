//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// rawStatuslineCmdLine: only Windows has a command line to keep raw.
func rawStatuslineCmdLine(*exec.Cmd, string, string) {}

// statuslineGuardScript waits for end of file on fd 3, then kills its own
// process group.
const statuslineGuardScript = "read x <&3; kill -s KILL 0"

// startStatuslineCmd starts cmd so that it and what it starts die with the
// hook, even when the hook is killed with SIGKILL (macOS has no Pdeathsig,
// and Pdeathsig would not reach grandchildren). A guard shell leads a new
// process group and blocks reading a pipe whose only write end is the
// hook's (close-on-exec, so no child holds it); cmd runs in the guard's
// group. However the hook ends (end, exit, a signal, a kill of its own
// group), the kernel closes the write end, the guard reads end of file and
// kills the group: cmd, its children and itself. end closes the write end
// and waits for the guard. Without the guard, cmd runs in the hook's group
// as before.
func startStatuslineCmd(cmd *exec.Cmd) (end func(), err error) {
	r, w, err := os.Pipe()
	if err != nil {
		return func() {}, cmd.Start()
	}
	guard := exec.Command("/bin/sh", "-c", statuslineGuardScript)
	guard.ExtraFiles = []*os.File{r}
	guard.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = guard.Start()
	r.Close()
	if err != nil {
		w.Close()
		return func() {}, cmd.Start()
	}
	end = func() {
		w.Close()
		guard.Wait()
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: guard.Process.Pid}
	if err := cmd.Start(); err != nil {
		end()
		return nil, err
	}
	return end, nil
}
