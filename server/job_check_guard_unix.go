//go:build linux || darwin

package main

import (
	"context"
	"fmt"
	"io"
	"os"
)

// runGuardedCommand is runSetupCommand with the gate's guard (exe is the
// Termote binary) between the server and the command: when the server is
// killed outright, the guard ends every process of the command, and only then
// lets go of locks.
func runGuardedCommand(ctx context.Context, exe string, locks []*os.File, dir string, env []string, line string, lg io.Writer) (int, error) {
	shell, args, err := setupShell(line)
	var g *guardedChild
	if err == nil {
		g, err = startGuard(gateSpec{exe: exe, path: shell, argv: append([]string{shell}, args...), vars: env, locks: locks, dir: dir, out: lg})
	}
	if err != nil {
		fmt.Fprintf(lg, "[runs without a guard: %s]\n", plainText(err.Error()))
		return runSetupCommand(ctx, dir, env, line, lg)
	}
	// The guard leads the command's process group. It takes no signal itself,
	// and ends once the command has.
	p := setupProc{pgid: g.cmd.Process.Pid}
	var end gateExit
	select {
	case end = <-g.done():
	case <-ctx.Done():
		p.kill(g.cmd)
		end = <-g.done()
	}
	// What it left running in the background ends with it.
	p.kill(g.cmd)
	if end.err != nil && ctx.Err() == nil {
		fmt.Fprintf(lg, "[%s]\n", plainText(end.err.Error()))
	}
	return end.code, nil
}
