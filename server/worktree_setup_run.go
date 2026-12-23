package main

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Running a block of setup or teardown commands in a worktree: one after
// the other, each through the platform's shell (setupShell), in the
// worktree, with an empty stdin and the server's environment without
// TERMOTE_* and GIT_* but with the worktree's variables. The first that
// fails ends the block; the block has one timeout, past which, or when
// stopped, each command's whole process tree is killed (setupProc). What
// they print goes to the run's log only.

// setupKillWait is how long a command's processes get between SIGTERM and
// SIGKILL; a variable so tests can shorten it.
var setupKillWait = 5 * time.Second

// Run states. running is the only one not final; interrupted is a run the
// server stopped before it ended (it was restarted).
const (
	setupRunning     = "running"
	setupOK          = "ok"
	setupFailed      = "failed"
	setupTimedOut    = "timeout"
	setupStopped     = "stopped"
	setupInterrupted = "interrupted"
)

// setupVars are the variables a command gets about its worktree.
type setupVars struct {
	Branch   string
	Path     string
	RepoPath string
}

// setupPort is 10000 plus the branch's 32-bit FNV-1a hash mod 10000: the
// herdr-worktree-setup plugin's WORKTREE_PORT, so a port does not change
// when a user moves from the plugin to Termote.
func setupPort(branch string) int {
	h := fnv.New32a()
	h.Write([]byte(branch))
	return 10000 + int(h.Sum32()%10000)
}

// setupEnv is base without TERMOTE_* and GIT_* variables (in any case) or
// the worktree's own names, with the worktree's variables added. Nothing
// in it turns a check off.
func setupEnv(base []string, v setupVars) []string {
	add := map[string]string{
		"WORKTREE_BRANCH": v.Branch,
		"WORKTREE_PATH":   v.Path,
		"WORKTREE_NAME":   filepath.Base(v.Path),
		"WORKTREE_SLUG":   strings.NewReplacer("/", "-", `\`, "-").Replace(v.Branch),
		"REPO_PATH":       v.RepoPath,
		"REPO_NAME":       filepath.Base(v.RepoPath),
		"WORKTREE_PORT":   strconv.Itoa(setupPort(v.Branch)),
	}
	out := make([]string, 0, len(base)+len(add))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if isTermoteEnv(kv) || len(k) >= 4 && strings.EqualFold(k[:4], "GIT_") {
			continue
		}
		if _, own := add[strings.ToUpper(k)]; own {
			continue
		}
		out = append(out, kv)
	}
	for _, k := range []string{"WORKTREE_BRANCH", "WORKTREE_PATH", "WORKTREE_NAME", "WORKTREE_SLUG", "REPO_PATH", "REPO_NAME", "WORKTREE_PORT"} {
		out = append(out, k+"="+add[k])
	}
	return out
}

// setupEnvPath is PATH as env has it, for the log and the form: a service
// started at login often has a narrow one, and a command not found there
// is the first thing to check.
func setupEnvPath(env []string) string {
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, "PATH") {
			return v
		}
	}
	return ""
}

// setupRunner runs one command line, as runSetupCommand does.
type setupRunner func(ctx context.Context, dir string, env []string, line string, log io.Writer) (int, error)

// runSetupCommands has run run cmds in dir, each to its end, stopping at the first
// that fails, until ctx ends. state is ok, failed (exit is the command's
// code), timeout (ctx's deadline passed) or stopped (ctx canceled).
func runSetupCommands(ctx context.Context, run setupRunner, dir string, env, cmds []string, log io.Writer) (state string, exit int) {
	for i, c := range cmds {
		if err := ctx.Err(); err != nil {
			return ctxState(err), 0
		}
		fmt.Fprintf(log, "\n$ %s\n", c)
		code, err := run(ctx, dir, env, c, log)
		switch {
		case ctx.Err() != nil:
			fmt.Fprintf(log, "[command %d of %d %s]\n", i+1, len(cmds), map[string]string{setupTimedOut: "timed out", setupStopped: "stopped"}[ctxState(ctx.Err())])
			return ctxState(ctx.Err()), 0
		case err != nil:
			fmt.Fprintf(log, "[command %d of %d could not start: %s]\n", i+1, len(cmds), plainText(err.Error()))
			return setupFailed, -1
		case code != 0:
			fmt.Fprintf(log, "[command %d of %d exited with %d]\n", i+1, len(cmds), code)
			return setupFailed, code
		}
	}
	return setupOK, 0
}

func ctxState(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return setupTimedOut
	}
	return setupStopped
}

// runSetupCommand runs one command line; code is its exit code, err a
// command that could not start. Once it ends, or ctx does, every process
// it started is ended too.
func runSetupCommand(ctx context.Context, dir string, env []string, line string, log io.Writer) (int, error) {
	shell, args, err := setupShell(line)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(shell, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = nil // os.DevNull
	cmd.Stdout = log
	cmd.Stderr = log
	// A process left behind with the output pipe open would hold Wait.
	cmd.WaitDelay = time.Second
	cmd.SysProcAttr = setupSysProcAttr()
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	p, err := attachSetupProc(cmd)
	if err != nil {
		// The command runs without the group: ended alone below.
		fmt.Fprintf(log, "[its processes are not grouped: %s]\n", plainText(err.Error()))
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var werr error
	select {
	case werr = <-done:
	case <-ctx.Done():
		p.kill(cmd)
		werr = <-done
	}
	// What it left running in the background ends with it.
	p.kill(cmd)
	p.close()
	if werr == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if errors.As(werr, &ee) {
		if c := ee.ExitCode(); c >= 0 {
			return c, nil
		}
		return -1, nil
	}
	if errors.Is(werr, exec.ErrWaitDelay) {
		return cmd.ProcessState.ExitCode(), nil
	}
	return -1, nil
}

// setupShellPath is the shell commands run in: /bin/sh, or Windows
// PowerShell by its absolute path in the system dir (never a powershell.exe
// found in the worktree or on PATH).
func setupShellPath() string {
	return setupShellPathOS()
}

// setupShell is the program and arguments that run line.
func setupShell(line string) (string, []string, error) {
	sh := setupShellPath()
	if sh == "" {
		return "", nil, errors.New("no shell")
	}
	if _, err := os.Stat(sh); err != nil {
		return "", nil, fmt.Errorf("%s not found", sh)
	}
	return sh, setupShellArgs(line), nil
}
