package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	gateWatchLog = "watch.log"
	// gateIdleExit ends a watcher nobody needs any more.
	gateIdleExit = 30 * time.Minute
)

// How long a watcher has to answer a request to go, and a new one to give its
// first reading. Variables for tests.
var (
	gateAskWait   = 10 * time.Second
	gateFirstWait = 30 * time.Second
)

// errGateUncertain means nobody knows any more whose PID it is.
var errGateUncertain = errors.New("it is not certain which process has that PID")

// cmdGateWatch runs, starts or stops the watcher of this user.
func (c *cli) cmdGateWatch(args []string) error {
	fs := c.newFlagSet("gate watch")
	every := fs.Duration("interval", gateWatchEvery, "time between two measurements")
	idle := fs.Duration("idle-exit", gateIdleExit, "end after so long without an agent or a gate; 0 never")
	detach := fs.Bool("detach", false, "run in the background")
	stop := fs.Bool("stop", false, "stop the watcher")
	notify := fs.Bool("notify", false, "desktop notifications")
	caches := fs.Bool("caches", false, "when a disk is almost full, tell what build caches take")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) > 0 || *stop && fs.NFlag() > 1 {
		return usageError("%s", gateUsage)
	}
	// A reading older than gateSnapshotFresh is not used.
	if *every < time.Second || *every > 10*time.Second {
		return usageError("--interval must be from 1s to 10s")
	}
	if *idle != 0 && (*idle < time.Minute || *idle > 24*time.Hour) {
		return usageError("--idle-exit must be from 1m to 24h, or 0 for never")
	}
	if *caches && *detach && !*notify {
		return usageError("--caches in the background needs --notify: nobody would see it")
	}
	if *stop {
		return c.stopGateWatch()
	}
	dir, err := c.makeGateDir()
	if err != nil {
		return fmt.Errorf("cannot use %s: %w", c.gateDir(), err)
	}
	if *detach {
		return c.detachGateWatch(dir, *every, *idle, *notify, *caches)
	}
	w := c.watcher(watchStandalone, newGateSampler())
	w.every, w.idleExit = *every, *idle
	w.logf = func(format string, a ...any) { c.warnf(format, a...) }
	if *notify {
		w.notify = newGateNotifier(w.logf)
		defer w.notify.close()
	}
	if *caches {
		w.caches = c.cacheTeller(w.notify)
	}
	if c.outTTY {
		w.report = c.reportVerdicts()
	}
	ctx, done := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer done()
	other, err := c.takeGateWatch(ctx, w)
	if err != nil {
		return err
	}
	if other != nil {
		c.sayWatching(*other, *notify, *caches)
		return nil
	}
	c.infof("Watching this machine every %s (PID %d)", formatGateValue(*every), os.Getpid())
	if err := w.runOrLeave(ctx); !errors.Is(err, context.Canceled) {
		c.infof("The watcher ended: %v", err)
	}
	return nil
}

// reportVerdicts prints each change of the verdict, or of what it is made
// without.
func (c *cli) reportVerdicts() func(gateResult, gateReading) {
	last := ""
	return func(res gateResult, r gateReading) {
		var without []string
		for _, x := range []struct{ kind, name string }{{loadCPU, "the CPU"}, {loadMemory, "memory"}, {loadDisk, "the disk"}} {
			if code := r.Missing[x.kind]; code == gateMissFailed || code == gateMissSlow {
				without = append(without, x.name)
			}
		}
		line := gateVerdictLine(res)
		if len(without) > 0 {
			line += "; not measured: " + strings.Join(without, ", ")
		}
		if now := string(res.Verdict) + strings.Join(without, ","); now != last {
			last = now
			fmt.Fprintf(c.out, "%s  %s\n", time.Now().Format(time.TimeOnly), line)
		}
	}
}

// sayWatching tells about the watcher that runs already.
func (c *cli) sayWatching(o gateOwner, notify, caches bool) {
	c.infof("A watcher already runs (PID %d)", o.PID)
	if notify && !o.Notify {
		c.warnf("It shows no notifications. Stop it first: termote gate watch --stop")
	}
	if caches && !o.Caches {
		c.warnf("It does not measure caches. Stop it first: termote gate watch --stop")
	}
}

// takeGateWatch makes w the watcher. The server hands over; a standalone one of
// another version is replaced, and one of this version is returned instead.
func (c *cli) takeGateWatch(ctx context.Context, w *gateWatch) (*gateOwner, error) {
	for deadline := time.Now().Add(2 * gateAskWait); ; time.Sleep(20 * time.Millisecond) {
		err := w.take(time.Now())
		if err == nil {
			return nil, nil
		}
		if !errors.Is(err, errStateLockTimeout) {
			return nil, fmt.Errorf("cannot use %s: %w", w.dir, err)
		}
		if o, _, ok := w.dir.owner(); ok {
			if o.Kind == watchStandalone && o.Version == w.version {
				return &o, nil
			}
			if err := c.endGateWatch(ctx, w.dir, o); err != nil {
				return nil, err
			}
		}
		if ctx.Err() != nil {
			return nil, errGateInterrupted
		}
		if time.Now().After(deadline) {
			return nil, errors.New("another process keeps the watcher's lock; try again")
		}
	}
}

// endGateWatch asks the watcher o to go and waits until it has. One that does
// not answer is ended when it is a standalone watcher and its PID still
// belongs to the process that wrote it down; the server never is.
func (c *cli) endGateWatch(ctx context.Context, d gateDir, o gateOwner) error {
	gone := func() bool {
		held, err := probeStateLock(d.watchLock())
		now, _, ok := d.owner()
		return err == nil && !held || ok && now.ID != o.ID
	}
	defer os.Remove(d.watchAsk())
	asked := time.Time{}
	for deadline := time.Now().Add(gateAskWait); !gone(); time.Sleep(20 * time.Millisecond) {
		if ctx.Err() != nil {
			return errGateInterrupted
		}
		if time.Now().After(deadline) {
			if o.Kind != watchStandalone {
				return errors.New("the Termote server did not hand over the watching; try again")
			}
			if start, _ := gateStartOf(o.PID); start == 0 || start != o.Start || o.PID == c.pid {
				return fmt.Errorf("the watcher (PID %d) does not answer, and that PID is no longer certain to be its own; nothing was stopped", o.PID)
			}
			if err := endGateProcess(o.PID, o.Start, 5*time.Second); err != nil {
				return fmt.Errorf("the watcher (PID %d) does not answer and could not be ended: %w", o.PID, err)
			}
			return nil
		}
		// Again now and then: somebody else may have asked for another one.
		if time.Since(asked) >= time.Second {
			if err := d.askToGo(o.ID); err != nil {
				return err
			}
			asked = time.Now()
		}
	}
	if o.Kind != watchStandalone {
		return nil
	}
	// Windows deletes no program that still runs.
	for deadline := time.Now().Add(gateWatchStop); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if start, known := gateStartOf(o.PID); known && start != o.Start {
			break
		}
	}
	return nil
}

// stopGateWatch ends the standalone watcher. The server's watching is part of
// the server: it is only named.
func (c *cli) stopGateWatch() error {
	d := c.gateDir()
	held, err := probeStateLock(d.watchLock())
	o, _, ok := d.owner()
	switch {
	case err != nil:
		return fmt.Errorf("cannot tell whether a watcher runs: %w", err)
	case !held:
		c.infof("No watcher runs")
		return nil
	case !ok:
		return errors.New("a watcher is just starting or ending; try again")
	case o.Kind != watchStandalone:
		c.infof("The Termote server watches the machine while commands use the gate; there is no other watcher to stop")
		return nil
	}
	if err := c.endGateWatch(context.Background(), d, o); err != nil {
		return err
	}
	c.infof("Stopped the watcher (PID %d)", o.PID)
	return nil
}

// detachGateWatch starts a watcher that outlives this command and returns once
// it has given its first reading.
func (c *cli) detachGateWatch(d gateDir, every, idle time.Duration, notify, caches bool) error {
	running := func() (gateOwner, bool) {
		o, _, ok := d.owner()
		return o, ok && o.Kind == watchStandalone && o.Version == c.version
	}
	if o, ok := running(); ok {
		c.sayWatching(o, notify, caches)
		return nil
	}
	args := []string{"gate", "watch", "--interval", every.String(), "--idle-exit", idle.String(), "--notify=" + strconv.FormatBool(notify), "--caches=" + strconv.FormatBool(caches)}
	logFile := filepath.Join(string(d), gateWatchLog)
	os.Remove(logFile) // what the last one said
	began := time.Now()
	pid, exited, err := startDetached(c.exe, args, c.home, withGateEntry(os.Environ(), ""), logFile)
	if err != nil {
		return err
	}
	start, _ := gateStartOf(pid)
	for deadline := began.Add(gateFirstWait); ; time.Sleep(20 * time.Millisecond) {
		var s gateSnapshot
		if o, ok := running(); ok && o.PID == pid && readGateJSON(d.snapshot(), &s) && !s.Reading.At.Before(began) {
			c.infof("Watching this machine every %s in the background (PID %d); stop it with: termote gate watch --stop", formatGateValue(every), pid)
			return nil
		}
		select {
		case <-exited:
			if o, ok := running(); ok { // another one was faster
				c.sayWatching(o, notify, caches)
				return nil
			}
			return fmt.Errorf("the watcher ended at once: %s", plainText(tailFile(logFile, 3)))
		default:
		}
		if time.Now().After(deadline) {
			if err := endGateProcess(pid, start, 5*time.Second); err != nil {
				return fmt.Errorf("the watcher (PID %d) gave no reading and could not be stopped: %w", pid, err)
			}
			return errors.New("the watcher gave no reading; it was stopped")
		}
	}
}

// removeGate stops the standalone watcher (on Windows its program could not be
// deleted while it runs) and removes the gate directory; one that is still in
// use, or may be, is kept. It returns what could not be removed yet.
func (c *cli) removeGate() []string {
	d := c.gateDir()
	if _, err := os.Lstat(string(d)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if o, _, ok := d.owner(); ok && o.Kind == watchStandalone {
		if err := c.endGateWatch(context.Background(), d, o); err != nil {
			c.warnf("Could not stop the gate's watcher: %v", err)
		} else {
			c.infof("Stopped the gate's watcher (PID %d)", o.PID)
		}
	}
	list, unread, err := d.list(time.Now())
	held, lockErr := probeStateLock(d.watchLock())
	switch n := len(list) + unread; {
	case err != nil || lockErr != nil:
		c.warnf("Kept %s: cannot tell whether termote gate still uses it: %v", d, errors.Join(err, lockErr))
		return nil
	case n > 0:
		c.warnf("Kept %s: %s still running or waiting in termote gate", d, plural(n, "command"))
		return nil
	case held:
		c.warnf("Kept %s: a watcher of termote gate still uses it", d)
		return nil
	}
	if err := os.RemoveAll(string(d)); err != nil {
		return []string{string(d)}
	}
	c.infof("Removed the gate's queue in %s", d)
	return nil
}
