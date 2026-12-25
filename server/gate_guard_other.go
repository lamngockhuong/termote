//go:build !linux && !darwin && !windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Without a list of processes there is no guard: the command runs directly,
// and killing the gate leaves it running.
type plainChild struct {
	cmd   *exec.Cmd
	ended chan gateExit
}

func startGateChild(_ context.Context, s gateSpec) (gateChild, error) {
	cmd := &exec.Cmd{Path: s.path, Args: s.argv, Env: s.vars, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &plainChild{cmd: cmd, ended: make(chan gateExit, 1)}
	go func() {
		_ = cmd.Wait()
		code := cmd.ProcessState.ExitCode()
		if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = gateExitSignalBase + int(ws.Signal())
		}
		c.ended <- gateExit{code: code}
	}()
	return c, nil
}

func (c *plainChild) signal(s os.Signal)    { _ = c.cmd.Process.Signal(s) }
func (c *plainChild) pause() error          { return errors.New("not supported on this system") }
func (c *plainChild) resume()               {}
func (c *plainChild) interrupted(os.Signal) {}
func (c *plainChild) done() <-chan gateExit { return c.ended }

func runGateGuard([]string) int     { return 2 }
func runGateHeld([]string) int      { return 2 }
func gateParents() map[int]int      { return nil }
func gateStillParent(int, int) bool { return true }

func gateStartOf(int) (uint64, bool)                  { return 0, false }
func endGateProcess(int, uint64, time.Duration) error { return errGateUncertain }

func runNested(s gateSpec) error { return syscall.Exec(s.path, s.argv, s.vars) }

func gateSelf(exe string) string { return exe }

func stopProcess() { _ = syscall.Kill(os.Getpid(), syscall.SIGSTOP) }

func gateOrphaned() bool { return false }
