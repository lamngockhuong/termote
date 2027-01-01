package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// backendTimeLimits bound a carried installer, download included.
// herdr-core's (6 MB at most) sets no limit of its own, so one that stalls
// would wait for ever; Herdr's (30 MB) ends a stalled download itself, and
// this is only behind it. Homebrew and winget have none: a stop halfway is
// theirs to clean up, and Homebrew may build for long.
var backendTimeLimits = map[string]time.Duration{"hc": 10 * time.Minute, "herdr": 30 * time.Minute}

var (
	errBackendTime    = errors.New("the installer took too long")
	errBackendStopped = errors.New("the install was stopped")
)

// backendRunner runs an installer: argv with stdin as its input and env as
// its whole environment, both outputs to out. With a limit, it and every
// process it started are ended once the limit is over (errBackendTime), or
// when this command is told to end (errBackendStopped). Tests replace it.
var backendRunner = runBackendProgram

func runBackendProgram(out io.Writer, stdin string, env, argv []string, limit time.Duration) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Env = env
	if limit <= 0 {
		return cmd.Run()
	}
	// A group of its own gets no Ctrl+C of the terminal: it is passed on.
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	told, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()
	cmd.SysProcAttr = setupSysProcAttr()
	// Something that left the group and holds the output is not waited for.
	cmd.WaitDelay = setupKillWait
	if err := cmd.Start(); err != nil {
		return err
	}
	// Without its job (Windows) only the installer itself can be ended.
	proc, _ := attachSetupProc(cmd)
	defer proc.close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	over := time.NewTimer(limit)
	defer over.Stop()
	var why error
	select {
	case err := <-done:
		if errors.Is(err, exec.ErrWaitDelay) {
			return nil // it ended well
		}
		return err
	case <-over.C:
		why = errBackendTime
	case <-told.Done():
		why = errBackendStopped
	}
	proc.kill(cmd)
	<-done
	return why
}

// backendLeftovers are the files a carried installer puts in place for mux
// that are not there yet: what a run that fails leaves of them is not a
// whole backend.
func (c *cli) backendLeftovers(mux string) []string {
	s := c.backendSearch()
	s.brewPrefixes = nil
	names := map[string][]string{"hc": {"herdr-core", "hc", "herdr-core.new", "herdr-core.staged"}, "herdr": {"herdr"}}[mux]
	var absent []string
	for _, dir := range s.dirs(mux) {
		for _, name := range names {
			if c.goos == "windows" {
				name += ".exe"
			}
			p := filepath.Join(dir, name)
			if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
				absent = append(absent, p)
			}
		}
	}
	return absent
}
