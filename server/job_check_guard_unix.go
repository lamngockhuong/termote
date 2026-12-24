//go:build linux || darwin

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// runGuardedCommand is runSetupCommand with the gate's guard (exe is the
// Termote binary) between the server and the command: when the server is
// killed outright, the guard ends every process of the command, and only then
// lets go of locks. Without a guard to start, the command runs all the same.
// kept: some of it does not end, whatever is done, and the guard stays with locks
// until it has.
func runGuardedCommand(ctx context.Context, exe string, locks []*os.File, dir string, env []string, line string, lg io.Writer) (code int, kept bool, err error) {
	shell, args, err := setupShell(line)
	var g *guardedChild
	if err == nil {
		g, err = startGuard(ctx, gateSpec{exe: exe, path: shell, argv: append([]string{shell}, args...), vars: env, locks: locks, dir: dir, out: lg})
	}
	var none errGateGuard
	if errors.As(err, &none) { // the command never ran
		fmt.Fprintf(lg, "[runs without a guard: %s]\n", plainText(err.Error()))
		code, err = runSetupCommand(ctx, dir, env, line, lg)
		return code, false, err
	}
	if err != nil {
		return 0, false, err // it may have begun, or was given up: not once more
	}
	group := g.group
	var end gateExit
	ends := func(within time.Duration) bool {
		select {
		case end = <-g.done():
			return true
		case end = <-g.kept:
			kept = true
			return true
		case <-time.After(within):
			return false
		}
	}
	select {
	case end = <-g.done():
	case end = <-g.kept:
		kept = true
	case <-ctx.Done():
		// The group is asked to end. What then still runs the guard ends, which
		// also finds what left the group: killed with the group it could not.
		if !group.ask() || !ends(setupKillWait) {
			g.leave()
			// It says within setupKillWait what it cannot end: silent, it hangs.
			if !ends(2 * setupKillWait) {
				g.end()
				end = <-g.done()
			}
		}
	}
	if kept {
		fmt.Fprintln(lg, "[a process of this command cannot be ended: its slot stays taken until that process ends]")
		log.Print("job check: a process of its command cannot be ended: the slot stays taken until that process ends")
		return end.code, true, nil
	}
	// What it left running in the background ends with it.
	group.kill(g.cmd)
	if end.err != nil && ctx.Err() == nil {
		fmt.Fprintf(lg, "[%s]\n", plainText(end.err.Error()))
	}
	return end.code, false, nil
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
