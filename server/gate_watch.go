package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"
)

// A watcher measures the machine every few seconds and leaves each reading in
// the gate directory, so waiting gates need not all measure for themselves.
// One runs at a time, the holder of watch.lock: the server while a gate runs
// or waits, or `termote gate watch`. watch.json says who holds the lock; as
// with slots only the lock counts. Another watcher asks the holder to go
// through watch-ask.json, which names the holder it means, so no request
// outlives its addressee.

// Kinds of a watcher.
const (
	watchServer     = "server"
	watchStandalone = "standalone"
)

const (
	gateSnapshotVersion = 1
	// gateSnapshotFresh is how old a shared reading may be.
	gateSnapshotFresh = 15 * time.Second
	// gateWatchEvery is the time between two measurements, gateWatchPoll how
	// often a holder looks whether it is asked to go.
	gateWatchEvery = 5 * time.Second
	gateWatchPoll  = time.Second
	// gateWatchLinger keeps the server measuring after the last gate, since
	// commands often follow each other.
	gateWatchLinger = time.Minute
	// gateAskFresh is how long the server measures for a client that asked.
	gateAskFresh = 15 * time.Second
	// gateWatchYield is how long the server leaves the lock to the watcher
	// that asked for it.
	gateWatchYield = 15 * time.Second
	// gateAgentEvery is how often an idle watcher looks for agents.
	gateAgentEvery = 30 * time.Second
	gateWatchStop  = 2 * time.Second
)

func (d gateDir) watchLock() string  { return filepath.Join(string(d), "watch.lock") }
func (d gateDir) watchOwner() string { return filepath.Join(string(d), "watch.json") }
func (d gateDir) watchAsk() string   { return filepath.Join(string(d), "watch-ask.json") }
func (d gateDir) snapshot() string   { return filepath.Join(string(d), "snapshot.json") }

// writeJSON puts v in place of file, which every reader sees whole.
func (d gateDir) writeJSON(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	part := filepath.Join(string(d), "."+filepath.Base(file)+"-"+newGateID()+".part")
	if err := os.WriteFile(part, b, 0o600); err != nil {
		os.Remove(part) // a full disk leaves an empty one
		return err
	}
	if err := gateRename(part, file); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

var gatePartFile = regexp.MustCompile(`^\.(watch|watch-ask|snapshot|notice-[0-9a-f]{32})\.json-[0-9a-f]+\.part$`)

// sweepParts removes what a watcher killed while it wrote has left.
func (d gateDir) sweepParts(now time.Time) {
	files, _ := os.ReadDir(string(d))
	for _, f := range files {
		if fi, err := f.Info(); err == nil && gatePartFile.MatchString(f.Name()) && now.Sub(fi.ModTime()) > time.Minute {
			os.Remove(filepath.Join(string(d), f.Name()))
		}
	}
}

// readGateJSON reads one of the directory's files into v.
func readGateJSON(file string, v any) bool {
	fi, err := os.Lstat(file)
	if err != nil || fi.Size() > gateMaxFile {
		return false
	}
	b, err := readStateFile(file)
	return err == nil && json.Unmarshal(b, v) == nil
}

// gateSnapshot is a reading as a watcher leaves it: numbers without a verdict,
// which every gate works out with its own settings and volumes.
type gateSnapshot struct {
	V       int         `json:"v"`
	Version string      `json:"version"`
	Reading gateReading `json:"reading"`
	// Commands is null when the queue could not be read.
	Commands *gateCommandCount `json:"commands,omitempty"`
}

// gateCommandCount is how many commands ran through the gate at At, a little
// before the reading was made, and how many of them held a slot.
type gateCommandCount struct {
	At      time.Time `json:"at"`
	Running int       `json:"running"`
	Slots   int       `json:"slots"`
}

// shared returns the watcher's last reading when it is recent and of this
// version of Termote and this machine.
func (d gateDir) shared(version, scope string, now time.Time) (gateReading, bool) {
	s, ok := d.snap(version, scope, now)
	return s.Reading, ok
}

// snap is shared with what else the watcher left.
func (d gateDir) snap(version, scope string, now time.Time) (gateSnapshot, bool) {
	var s gateSnapshot
	if !readGateJSON(d.snapshot(), &s) || s.V != gateSnapshotVersion || s.Version != version || s.Reading.Scope != scope {
		return gateSnapshot{}, false
	}
	age := now.Sub(s.Reading.At)
	return s, age >= 0 && age < gateSnapshotFresh
}

// gateOwner says who holds watch.lock. ID is new each time the lock is taken.
type gateOwner struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Version string `json:"version"`
	PID     int    `json:"pid"`
	// Start tells the process apart from a later one with its PID; 0 when it
	// is not known, and then the PID is never signalled.
	Start  uint64 `json:"start"`
	Notify bool   `json:"notify"`
	Caches bool   `json:"caches,omitempty"`
}

// owner is the watcher that runs, ok false without one. held without ok is a
// watcher that has not said yet who it is.
func (d gateDir) owner() (o gateOwner, held, ok bool) {
	if !stateLockHeld(d.watchLock()) {
		return gateOwner{}, false, false
	}
	ok = readGateJSON(d.watchOwner(), &o) && gateIDForm.MatchString(o.ID)
	return o, true, ok
}

type gateRequest struct {
	To string `json:"to"`
}

// askToGo asks the watcher with this ID to let go of the lock.
func (d gateDir) askToGo(id string) error { return d.writeJSON(d.watchAsk(), gateRequest{To: id}) }

// gateWatch is a watcher of either kind.
type gateWatch struct {
	dir      gateDir
	kind     string
	version  string
	sampler  gateSampler
	settings func() (gateConfig, error)
	own      *cli                                          // whose settings gate/slots shows and changes; nil has no such route
	volumes  func(context.Context, gateConfig) volumeLooks // of the user's settings
	home     string                                        // for board: never told by its name
	now      func() time.Time
	every    time.Duration
	poll     time.Duration
	leave    time.Duration // how long the lock is left to a watcher that asked
	// idleExit ends a standalone watcher after so long without a gate or an
	// agent; 0 never.
	idleExit time.Duration
	agents   func() (bool, error)
	notify   *gateNotifier    // nil: no notifications
	caches   *gateCacheTeller // nil: the caches are not measured
	// report is told each verdict and its reading; nil when nobody reads it.
	report func(gateResult, gateReading)
	logf   func(format string, a ...any)

	// Of the goroutine that runs it.
	lock     *os.File
	id       string
	prev     *gateSample
	lastGate time.Time
	lastBusy time.Time // a gate or an agent was there
	lastLook time.Time // for agents
	yield    time.Time
	notices  gateNotices
	failed   map[string]bool

	wake   chan struct{}
	mu     sync.Mutex
	asked  time.Time
	since  time.Time // the first question of those without a long gap
	latest *gateReading
}

func newGateWatch(dir gateDir, kind, version string, sampler gateSampler) *gateWatch {
	return &gateWatch{dir: dir, kind: kind, version: version, sampler: sampler,
		now: time.Now, every: gateWatchEvery, poll: gateWatchPoll, leave: gateWatchYield, agents: gateAnyAgent,
		logf: log.Printf, notices: gateNotices{}, failed: map[string]bool{}, wake: make(chan struct{}, 1)}
}

// watcher is a watcher with the user's settings, read again at each verdict.
// The project of no directory is asked.
func (c *cli) watcher(kind string, sampler gateSampler) *gateWatch {
	w := newGateWatch(c.gateDir(), kind, c.version, sampler.withIO())
	w.settings = func() (gateConfig, error) {
		set, _ := c.resolveGate("", nil)
		return set.cfg, set.userErr
	}
	w.home, w.own = c.home, c
	w.volumes = func(ctx context.Context, cfg gateConfig) volumeLooks {
		return lookAtVolumes(ctx, "", c.home, os.TempDir(), cfg.Volumes)
	}
	return w
}

// serverGateWatch is the server's watcher. CPU and memory come from the
// sampler that already reads them.
func (c *cli) serverGateWatch(system *systemSampler) *gateWatch {
	s := newGateSampler()
	s.scope, s.system = system.scope, system.last
	return c.watcher(watchServer, s)
}

// startGateWatch runs w until ctx ends or the returned stop is called. stop
// waits for the lock to be free, but not for a disk that does not answer.
func startGateWatch(ctx context.Context, w *gateWatch) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); _ = w.runOrLeave(ctx) }()
	return func() { cancel(); <-done }
}

// runOrLeave is run, left behind when it hangs on a disk as ctx ends.
func (w *gateWatch) runOrLeave(ctx context.Context) error {
	ended := make(chan error, 1)
	go func() { ended <- w.run(ctx) }()
	select {
	case err := <-ended:
		return err
	case <-ctx.Done():
	}
	select {
	case err := <-ended:
		return err
	case <-time.After(gateWatchStop):
		return ctx.Err()
	}
}

// ask is a client's question for the machine's load: the last reading, false
// while there is none yet. The server goes on measuring for a while after the
// last question, and however many ask, once for all of them.
func (w *gateWatch) ask() (gateReading, bool) {
	now := w.now()
	w.mu.Lock()
	fresh := now.Sub(w.asked) < gateAskFresh
	w.asked = now
	if !fresh {
		w.since = now
	}
	r := w.latest
	w.mu.Unlock()
	if !fresh {
		select {
		case w.wake <- struct{}{}:
		default:
		}
	}
	if r == nil || now.Sub(r.At) >= gateSnapshotFresh {
		return gateReading{}, false
	}
	return *r, true
}

// overdue reports whether clients have asked for so long that a reading should
// have come: a disk may hold the measuring up.
func (w *gateWatch) overdue(now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return now.Sub(w.since) >= gateAskFresh
}

func (w *gateWatch) wanted(now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return now.Sub(w.asked) < gateAskFresh
}

// Why a watcher ended.
var (
	errWatchAsked = errors.New("another watcher took over, or it was stopped")
	errWatchIdle  = errors.New("no agent and no command of the gate for a while")
)

// run watches until ctx ends, or for a standalone watcher until it is asked to
// go or has nothing to watch.
func (w *gateWatch) run(ctx context.Context) error {
	defer w.release()
	next := w.now()
	w.lastBusy = next
	for {
		now := w.now()
		if w.askedToGo() {
			w.release()
			w.yield = now.Add(w.leave)
			if w.kind == watchStandalone {
				return errWatchAsked
			}
		}
		if !now.Before(next) {
			next = now.Add(w.beat(ctx, now))
			if w.idle(ctx, now) {
				return errWatchIdle
			}
		}
		wait := next.Sub(now)
		if w.lock != nil {
			wait = min(wait, w.poll)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-w.wake:
			if w.prev == nil { // else the next measurement is near
				next = w.now()
			}
		case <-time.After(wait):
		}
	}
}

// beat measures when somebody needs it and returns when to come back. An idle
// server only lists the gate directory: it writes nothing and reads no
// counters.
func (w *gateWatch) beat(ctx context.Context, now time.Time) time.Duration {
	gates, unread, err := w.dir.list(now)
	w.note("queue", err)
	if len(gates) > 0 || unread > 0 {
		w.lastGate, w.lastBusy = now, now
	}
	if err != nil {
		w.lastBusy = now // not known to be idle
	}
	if w.kind == watchStandalone || now.Sub(w.lastGate) < gateWatchLinger {
		err := w.take(now)
		if errors.Is(err, errStateLockTimeout) {
			err = nil // another one measures
		}
		w.note("lock", err)
	} else {
		w.release()
	}
	if w.lock == nil && !w.wanted(now) {
		w.prev = nil
		return w.every
	}
	if w.prev == nil {
		first := w.sampler.sample(ctx)
		w.prev = &first
		return min(w.sampler.between, w.every)
	}
	r, cur := w.sampler.since(ctx, *w.prev)
	if ctx.Err() != nil {
		return w.every // cut short, so not a reading
	}
	w.prev = &cur
	w.mu.Lock()
	w.latest = &r
	w.mu.Unlock()
	if w.lock != nil {
		w.publish(ctx, r, gates, err == nil && unread == 0, now)
	}
	return w.every
}

// take becomes the watcher when no other is. The server asks a standalone one
// of an older version to go: its readings are of no use to this version's
// gates, however Termote was updated. A newer one was started after an update
// this server has not followed yet.
func (w *gateWatch) take(now time.Time) error {
	if w.lock != nil || now.Before(w.yield) {
		return nil
	}
	f, err := tryStateLock(w.dir.watchLock())
	if err != nil {
		if o, _, ok := w.dir.owner(); ok && w.kind == watchServer && o.Kind == watchStandalone && compareVersions(o.Version, w.version) < 0 {
			w.note("ask", w.dir.askToGo(o.ID))
		}
		return err
	}
	w.lock, w.id = f, newGateID()
	os.Remove(w.dir.watchOwner()) // of one that was killed
	w.dir.sweepParts(now)
	start, _ := gateStartOf(os.Getpid())
	if err := w.dir.writeJSON(w.dir.watchOwner(), gateOwner{ID: w.id, Kind: w.kind, Version: w.version, PID: os.Getpid(), Start: start, Notify: w.notify != nil, Caches: w.caches != nil}); err != nil {
		w.release() // a watcher without a name could not be asked to go
		return err
	}
	return nil
}

func (w *gateWatch) release() {
	if w.lock == nil {
		return
	}
	os.Remove(w.dir.watchOwner())
	unlockFile(w.lock) // a child between fork and exec may hold it too
	w.lock.Close()
	w.lock = nil
}

func (w *gateWatch) askedToGo() bool {
	var a gateRequest
	if w.lock == nil || !readGateJSON(w.dir.watchAsk(), &a) || a.To != w.id {
		return false
	}
	os.Remove(w.dir.watchAsk())
	return true
}

// idle reports whether a standalone watcher has had nothing to watch for long
// enough. Agents are looked for now and then: that reads every process. Not
// knowing whether one runs is no reason to end.
func (w *gateWatch) idle(ctx context.Context, now time.Time) bool {
	if w.kind != watchStandalone || w.idleExit <= 0 {
		return false
	}
	if now.Sub(w.lastBusy) >= min(gateAgentEvery, w.idleExit) && now.Sub(w.lastLook) >= min(gateAgentEvery, w.idleExit) {
		w.lastLook = now
		if some, err := gateTry(ctx, machineLooks, "agents", w.agents); some || err != nil {
			w.lastBusy = now
		}
	}
	return now.Sub(w.lastBusy) >= w.idleExit
}

// publish shares a reading, and what follows from it. all: gates is every
// command of the queue, as it was at now.
func (w *gateWatch) publish(ctx context.Context, r gateReading, gates []gateEntry, all bool, now time.Time) {
	s := gateSnapshot{V: gateSnapshotVersion, Version: w.version, Reading: r}
	if all {
		s.Commands = &gateCommandCount{At: now}
		for _, e := range gates {
			if e.hasCommand() {
				s.Commands.Running++
				if !e.NoSlot {
					s.Commands.Slots++
				}
			}
		}
	}
	w.note("snapshot", w.dir.writeJSON(w.dir.snapshot(), s))
	cfg, _ := w.settings() // the defaults count where they cannot be read
	vols := w.volumes(ctx, cfg)
	machine := judgeGate(r, vols.there, cfg)
	res := machine.forNext(slices.ContainsFunc(gates, gateEntry.hasCommand))
	w.note("notice", w.notices.update(ctx, w.dir, res, r, now))
	if w.notify != nil {
		w.notify.update(res, func(x gateReason) bool { return r.has(x, vols) }, now)
	}
	if w.report != nil {
		w.report(res, r)
	}
	if w.caches != nil {
		w.caches.update(ctx, machine, now) // reading them adds to the load whatever runs
	}
}

// note logs a failure once, until it works again.
func (w *gateWatch) note(what string, err error) {
	if err != nil && !w.failed[what] {
		w.logf("gate watcher: %s: %v", what, err)
	}
	w.failed[what] = err != nil
}
