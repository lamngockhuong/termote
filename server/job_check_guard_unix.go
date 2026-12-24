//go:build linux || darwin

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// runGuardedCommand is runSetupCommand with the gate's guard (exe is the
// Termote binary) between the server and the command: when the server is
// killed outright, the guard ends every process of the command, and only then
// lets go of locks. Without a guard to start, the command runs all the same.
func runGuardedCommand(ctx context.Context, exe string, locks []*os.File, dir string, env []string, line string, lg io.Writer) (int, error) {
	shell, args, err := setupShell(line)
	var g *guardedChild
	if err == nil {
		g, err = startGuard(gateSpec{exe: exe, path: shell, argv: append([]string{shell}, args...), vars: env, locks: locks, dir: dir, out: lg})
	}
	var none errGateGuard
	if errors.As(err, &none) { // the command never ran
		fmt.Fprintf(lg, "[runs without a guard: %s]\n", plainText(err.Error()))
		return runSetupCommand(ctx, dir, env, line, lg)
	}
	if err != nil {
		return 0, err // it may have begun: not once more
	}
	group := guardGroup(g.cmd.Process.Pid)
	var end gateExit
	ends := func(within time.Duration) bool {
		select {
		case end = <-g.done():
			return true
		case <-time.After(within):
			return false
		}
	}
	select {
	case end = <-g.done():
	case <-ctx.Done():
		// The group is asked to end. What then still runs the guard ends, which
		// also finds what left the group: killed with the group it could not.
		if !group.ask() || !ends(setupKillWait) {
			g.leave()
			if !ends(setupKillWait) {
				group.kill(g.cmd)
				end = <-g.done()
			}
		}
	}
	// What it left running in the background ends with it.
	group.kill(g.cmd)
	if end.err != nil && ctx.Err() == nil {
		fmt.Fprintf(lg, "[%s]\n", plainText(end.err.Error()))
	}
	return end.code, nil
}

// checkGroup is the process group of a check's command, led by its guard, which
// takes no signal but SIGKILL itself and ends once the command has.
type checkGroup struct{ guard gateProc }

func guardGroup(pid int) checkGroup {
	p, _ := gateProcNow(pid)
	return checkGroup{gateProc{pid: pid, start: p.start}}
}

// same reports whether the group is still this one: no process gets the number
// of a group that still has any, so one that has it and is not the guard says
// the group is gone.
func (c checkGroup) same() bool {
	now, known := gateProcNow(c.guard.pid)
	return known && (now.pid == 0 || c.guard.start != 0 && now.same(c.guard))
}

// ask sends the group SIGTERM, false when it may be another by now.
func (c checkGroup) ask() bool {
	return c.same() && syscall.Kill(-c.guard.pid, syscall.SIGTERM) == nil
}

// kill ends the group as setupProc.kill does, false, nothing sent, when it may
// be another by now.
func (c checkGroup) kill(cmd *exec.Cmd) bool {
	if !c.same() {
		return false
	}
	setupProc{pgid: c.guard.pid}.kill(cmd)
	return true
}

// leave has the guard end the command as if this process were gone.
func (g *guardedChild) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.orders != nil {
		g.orders.Close()
	}
}
