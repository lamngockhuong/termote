package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// gateRun is one `termote gate -- <cmd>`: it waits for the machine and for a
// slot, runs the command as if it had been typed, and ends with its status.
// Everything it says goes to stderr, so the command's output stays its own.
type gateRun struct {
	c     *cli
	set   gateResolved
	path  string
	argv  []string
	label string
	dir   string

	sampler gateSampler
	volumes func(context.Context) []gateVolume
	shared  func() (gateReading, bool) // a watcher's reading, when it is recent
	start   func(context.Context, gateSpec) (gateChild, error)
	writer  func(context.Context) string

	loadWaits  []time.Duration // how long to wait for the machine, the last repeated
	slotPoll   time.Duration
	slotSay    time.Duration // how often a wait for a slot is told again
	fresh      time.Duration // how old a measurement may be when the command starts
	pauseEvery time.Duration
	pauseCheck time.Duration

	signals *gateInterrupts
	tally   *gateTally  // for the history
	ticket  *gateTicket // nil when slots cannot be used
	marker  string      // TERMOTE_GATE_ENTRY of the command

	began      time.Time
	read       gateReading
	judged     gateResult
	readAt     time.Time
	loadWaited bool
	warned     bool // the disk is almost full, said once
}

// How often a waiting gate asks for a slot, and a running one looks whether to
// pause its command. Variables for tests.
var (
	gateSlotPoll   = time.Second
	gatePauseEvery = 30 * time.Second
	gatePauseCheck = 5 * time.Second
)

func (c *cli) newGateRun(set gateResolved, path string, argv []string, label, dir string) *gateRun {
	sampler := newGateSampler()
	return &gateRun{c: c, set: set, path: path, argv: argv, label: label, dir: dir,
		sampler: sampler,
		shared:  func() (gateReading, bool) { return c.gateDir().shared(c.version, sampler.scope, time.Now()) },
		volumes: func(ctx context.Context) []gateVolume {
			return gateVolumes(ctx, dir, c.home, os.TempDir(), set.cfg.Volumes)
		},
		start: startGateChild, writer: gateTopWriter,
		loadWaits: []time.Duration{15 * time.Second, 30 * time.Second, time.Minute},
		slotPoll:  gateSlotPoll, slotSay: time.Minute, fresh: 5 * time.Second,
		pauseEvery: gatePauseEvery, pauseCheck: gatePauseCheck,
		signals: newGateInterrupts(), tally: c.newGateTally(argv, sampler.scope)}
}

func (c *cli) gatef(format string, a ...any) {
	fmt.Fprintf(c.errOut, "[gate] "+format+"\n", a...)
}

// errGateInterrupted ends a wait a signal cut short.
var errGateInterrupted = errors.New("interrupted")

// run waits, runs the command and returns its status.
func (g *gateRun) run() (int, error) {
	g.began = time.Now()
	stop := g.signals.listen()
	defer stop()
	go g.tally.watch()
	defer g.remember() // once the slot is free
	over, err := g.admit()
	if g.ticket != nil {
		defer func() { g.ticket.close() }()
	}
	if errors.Is(err, errGateInterrupted) {
		return g.interrupted(gateNotBegun), nil
	}
	if err != nil {
		return gateExitNotRun, err
	}
	return g.command(over)
}

// blocked notes why the command does not start.
func (g *gateRun) blocked(why string) {
	g.tally.note(func(r *gateHistoryRow) { r.Outcome, r.Blocked = gateNotStarted, why })
}

func (g *gateRun) notRun(why string) error {
	return &exitError{code: gateExitNotRun, msg: fmt.Sprintf("The command did not run: %s (waited %s).", why, gateWait(g.began))}
}

const gateNotBegun = "Interrupted while waiting; the command did not run."

func (g *gateRun) interrupted(said string) int {
	g.tally.note(func(r *gateHistoryRow) { r.Outcome, r.Blocked = gateInterrupted, "" })
	n, _ := g.signals.first().(syscall.Signal)
	g.c.gatef("%s", said)
	return gateExitSignalBase + int(n)
}

// admit returns once the command may start. over says it starts past the
// limit, as --run-anyway asked.
func (g *gateRun) admit() (over bool, err error) {
	if err := g.checkSpace(gateReading{}); err != nil {
		return false, err
	}
	g.tally.on(tallySlot)
	err = g.register()
	g.tally.on(tallyNone)
	if err == errGateAnyway {
		g.c.gatef("Running anyway after %s: another termote gate holds the queue.", gateWait(g.began))
		return true, nil
	} else if err != nil {
		return false, err
	}
	deadline := g.began.Add(g.set.cfg.MaxWait)
	timedOut := func(blocked, why string) (bool, error) {
		if g.set.cfg.RunAnyway {
			g.c.gatef("Running anyway after %s: %s.", gateWait(g.began), why)
			g.record(gateOver, "")
			if g.ticket != nil {
				g.ticket.giveBack()
				g.tally.note(func(r *gateHistoryRow) { r.Admitted = nil })
			}
			return true, nil
		}
		g.blocked(blocked)
		return false, g.notRun(why)
	}
	if g.set.cfg.MaxWait == 0 {
		// Asked not to wait: only a free slot counts.
		if ok, err := g.takeSlot(); err != nil || ok {
			return false, err
		}
		return timedOut(gateBlockedSlot, g.slotReason())
	}
	for try := 0; ; try++ {
		if err := g.measure(gateSnapshotFresh); err != nil {
			return false, err
		}
		if stuck := g.blockers(); len(stuck) > 0 {
			g.loadWaited = true
			g.tally.on(stuck[0].Kind)
			why := g.loadReason(stuck)
			if g.ticket != nil {
				g.ticket.giveBack()
				g.tally.note(func(r *gateHistoryRow) { r.Admitted = nil })
			}
			g.record(gateWaitLoad, stuck[0].Kind)
			left := time.Until(deadline)
			if left <= 0 {
				return timedOut(gateBlockedLoad, why)
			}
			wait := min(g.loadWaits[min(try, len(g.loadWaits)-1)], left)
			g.c.gatef("Waiting for %s: %s; looking again in %s.", gateAutoLabel(g.argv), why, gateSeconds(wait))
			if !g.signals.sleep(wait) {
				return false, errGateInterrupted
			}
			continue
		}
		g.tally.on(tallySlot)
		said, saidAt := "", time.Time{}
		for {
			ok, err := g.takeSlot()
			if err != nil {
				return false, err
			}
			if ok {
				break
			}
			why := g.slotReason()
			if time.Now().After(deadline) {
				return timedOut(gateBlockedSlot, why)
			}
			if why != said || time.Since(saidAt) >= g.slotSay {
				g.c.gatef("Waiting for %s: %s (%s so far).", gateAutoLabel(g.argv), why, gateWait(g.began))
				said, saidAt = why, time.Now()
			}
			if !g.signals.sleep(g.slotPoll) {
				return false, errGateInterrupted
			}
		}
		g.tally.on(tallyNone)
		if time.Since(g.readAt) <= g.fresh {
			return false, nil
		}
		// The numbers are from before the wait: look again, holding the slot.
		if err := g.measure(g.fresh); err != nil {
			return false, err
		}
		if len(g.blockers()) == 0 {
			return false, nil
		}
	}
}

// errGateAnyway ends the wait for the queue itself: run without a record.
var errGateAnyway = errors.New("run anyway")

// register makes this gate's record. A state directory that cannot be written
// or locked (an agent's sandbox, some network disks) leaves the number of
// commands unlimited, said once.
func (g *gateRun) register() error {
	dir, err := g.c.makeGateDir()
	for err == nil {
		now := time.Now()
		g.ticket, err = dir.newTicket(gateEntry{
			Version: gateEntryVersion, ID: newGateID(), Name: gateAutoLabel(g.argv), Label: g.label,
			Worktree: gateWorktree(g.dir), Agent: gateAgent(g.c.getenv), State: gateWaitLoad, PID: os.Getpid(), Created: now,
		}, &g.signals.critical)
		if !errors.Is(err, errGateBusy) {
			break
		}
		if late := now.After(g.began.Add(g.set.cfg.MaxWait)); late && g.set.cfg.RunAnyway {
			g.marker = gateDirectMark + strconv.Itoa(os.Getpid())
			return errGateAnyway
		} else if late {
			g.blocked(gateBlockedSlot)
			return &exitError{code: gateExitNotRun, msg: "The command did not run: another termote gate holds the queue."}
		}
		if err = nil; !g.signals.sleep(g.slotPoll) {
			return errGateInterrupted
		}
	}
	if err != nil {
		g.unlimited(err)
		return nil
	}
	g.marker = g.ticket.entry.ID
	go func(t *gateTicket) {
		for range time.Tick(gateBeat) {
			t.beat(time.Now())
		}
	}(g.ticket)
	return nil
}

// gateDirectMark starts the marker of a command run without a record; the
// gate's PID follows.
const gateDirectMark = "pid-"

func (g *gateRun) unlimited(err error) {
	var path *os.PathError
	if errors.As(err, &path) {
		err = path.Err
	}
	g.c.gatef("Cannot use %s (%v): the number of commands running at once is not limited.", g.c.gateDir(), err)
	if g.ticket != nil {
		g.ticket.close()
		g.ticket = nil
	}
	g.marker = gateDirectMark + strconv.Itoa(os.Getpid())
}

// record notes the state for the other gates and for display.
func (g *gateRun) record(state, reason string) {
	if g.ticket == nil {
		return
	}
	g.ticket.update(func(e *gateEntry) {
		e.State, e.Reason = state, reason
		e.NoSlot = e.NoSlot || state == gateOver
		if e.hasCommand() && e.Started.IsZero() {
			e.Started = time.Now()
		}
	})
}

// takeSlot tries once for a slot. Without a gate directory there is none to
// wait for. The limit is read again each time: every waiting gate follows the
// same number.
func (g *gateRun) takeSlot() (bool, error) {
	if g.signals.first() != nil {
		return false, errGateInterrupted
	}
	if g.ticket == nil {
		return true, nil
	}
	n := g.c.gateSlots(g.set.cfg.Slots)
	g.set.cfg.Slots = n
	g.tally.note(func(r *gateHistoryRow) { r.limit(n) })
	ok, err := g.ticket.take(n)
	if err != nil && !errors.Is(err, errGateBusy) {
		g.unlimited(err)
		// No limit holds here, whatever the settings say.
		g.tally.note(func(r *gateHistoryRow) { r.Slots, r.LimitChanged = nil, false })
		return true, nil
	}
	if ok {
		g.tally.note((*gateHistoryRow).admit)
	}
	return ok, nil
}

// gateSlots is the user's limit now, or last when the file cannot be read.
func (c *cli) gateSlots(last int) int {
	s, _ := gateSettingNamed("slots")
	user, err := c.readUserGate()
	if err != nil {
		return last
	}
	if _, ok := user[s.name]; !ok {
		return gateDefaultSlots()
	}
	if v, err := user.value(s); err == nil {
		return v.(int)
	}
	return last
}

// look is the machine's load now: a watcher's reading of at most maxAge when it
// shows a machine with room and lacks no number, else its own. A shared reading of
// a busy machine is not enough to wait for: it may show the command that has just
// ended. Nor is one from before this gate's last look used.
func (g *gateRun) look(ctx context.Context, maxAge time.Duration) (gateReading, error) {
	if r, ok := g.shared(); ok && time.Since(r.At) <= maxAge && !r.At.Before(g.read.At) && r.whole() {
		// The volumes say which disks count. Their free space is judged apart.
		busy := func(x gateReason) bool { return x.Kind != loadSpace }
		if !slices.ContainsFunc(judgeGate(r, g.volumes(ctx), g.set.cfg).Reasons, busy) {
			return r, nil
		}
	}
	return g.sampler.read(ctx)
}

// measure looks at the machine and at the free space.
func (g *gateRun) measure(maxAge time.Duration) error {
	r, err := g.look(g.signals.ctx, maxAge)
	if err != nil {
		return errGateInterrupted
	}
	g.read, g.readAt = r, r.At
	return g.checkSpace(r)
}

// checkSpace judges r with the volumes as they are now: under the hard floor
// nothing starts, and waiting would not help; above it a full disk is said once.
func (g *gateRun) checkSpace(r gateReading) error {
	vols := g.volumes(g.signals.ctx)
	g.tally.volumes(vols)
	g.judged = judgeGate(r, vols, g.set.cfg)
	if full := g.judged.space(true); len(full) > 0 {
		g.blocked(gateBlockedSpace)
		return &exitError{code: gateExitNotRun, msg: fmt.Sprintf("The command did not run: %s. Free some space first (termote gate caches shows what build caches take).", gateReasonText(full[0]))}
	}
	if low := g.judged.space(false); len(low) > 0 && !g.warned {
		g.warned = true
		g.c.gatef("Warning: %s. What build caches take: termote gate caches.", gateReasonText(low[0]))
	}
	return nil
}

func (g *gateRun) blockers() []gateReason {
	return g.judged.blockers(g.ticket != nil && len(g.ticket.others()) > 0)
}

// lowPriority: auto lowers a command that starts on a loaded machine.
func (g *gateRun) lowPriority() bool {
	switch g.set.cfg.LowPriority {
	case "on":
		return true
	case "off":
		return false
	}
	return g.loadWaited || slices.ContainsFunc(g.judged.Reasons, func(r gateReason) bool { return r.Kind != loadSpace })
}

// command runs the command and waits for it.
func (g *gateRun) command(over bool) (int, error) {
	if g.signals.first() != nil {
		return g.interrupted(gateNotBegun), nil
	}
	if !over {
		g.record(gateRunning, "")
	}
	if g.ticket != nil && !g.ticket.saved() {
		// A gate inside the command would not see it run, and wait for the
		// slot of its own parent: it looks for this process instead.
		g.marker = gateDirectMark + strconv.Itoa(os.Getpid())
	}
	spec := gateSpec{exe: gateSelf(g.c.exe), path: g.path, argv: g.argv, vars: withGateEntry(os.Environ(), g.marker), low: g.lowPriority(), known: g.signals.attach}
	if g.ticket != nil {
		spec.locks = append(spec.locks, g.ticket.lock)
		if g.ticket.slot != nil {
			spec.locks = append(spec.locks, g.ticket.slot)
		}
	}
	// Last, as measuring, the slot and the record may each have taken long.
	if c := g.set.cfg; !over && !c.RunAnyway && c.MaxWait > 0 && time.Since(g.began) > c.MaxWait {
		g.tally.late()
		return gateExitNotRun, g.notRun(fmt.Sprintf("the longest wait, %s, was over before it could start", formatGateValue(c.MaxWait)))
	}
	child, err := g.start(g.signals.ctx, spec)
	if errors.Is(err, context.Canceled) {
		return g.interrupted("Interrupted: the command did not start in time and was ended."), nil
	}
	if err != nil {
		g.blocked(gateBlockedStart)
		return gateStartError(g.argv[0], err)
	}
	g.tally.began(over, g.read.Memory)
	g.signals.began(child)
	if g.set.cfg.PauseOnHold {
		ctx, stop := context.WithCancel(context.Background())
		ended := make(chan struct{})
		go func() { defer close(ended); g.pauseLoop(ctx, child) }()
		defer func() { stop(); <-ended }()
	}
	end := <-child.done()
	if end.err != nil {
		g.c.gatef("%v.", end.err)
	}
	return end.code, nil
}

// gateStartError tells why a program that was found did not start.
func gateStartError(name string, err error) (int, error) {
	code := gateExitCannotRun
	var guard errGateGuard
	switch {
	case errors.As(err, &guard):
		return code, &exitError{code: code, msg: "The command did not run: " + guard.Error() + "."}
	case errors.Is(err, os.ErrNotExist):
		code = gateExitNotFound // gone since, or its #! names a missing program
	case errors.Is(err, syscall.ENOEXEC):
		err = errors.New("not a program this system runs (a script needs a #! line)")
	}
	return code, &exitError{code: code, msg: fmt.Sprintf("%s did not start: %v", plainText(name), err)}
}

// pauseLoop stops the command while the machine is overloaded by more than CPU,
// twice in a row, and lets it go on when that is over or after the longest
// pause; then not again for as long. One command at a time over the whole
// machine is paused, or two would take turns stopping for each other.
func (g *gateRun) pauseLoop(ctx context.Context, child gateChild) {
	if g.ticket == nil {
		g.c.gatef("The command will not be paused: that needs %s.", g.c.gateDir())
		return
	}
	stuck := func() []gateReason {
		r, err := g.look(ctx, gateSnapshotFresh)
		if err != nil {
			return nil
		}
		return judgeGate(r, g.volumes(ctx), g.set.cfg).blockers(true)
	}
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	held, notBefore := 0, time.Time{}
	for wait(g.pauseEvery) {
		why := stuck()
		if len(why) == 0 || time.Now().Before(notBefore) {
			held = 0
			continue
		}
		if held++; held < 2 {
			continue
		}
		lock, err := tryStateLock(filepath.Join(string(g.ticket.dir), "pause.lock"))
		if err != nil {
			continue
		}
		select { // of a signal from before this pause
		case <-g.signals.woken:
		default:
		}
		if err := child.pause(); err != nil {
			closeGateLock(lock)
			g.c.gatef("The command could not be paused: %v.", err)
			held, notBefore = 0, time.Now().Add(g.set.cfg.MaxPause)
			continue
		}
		before := g.ticket.state()
		g.record(gatePaused, why[0].Kind)
		g.c.gatef("Paused the command: %s; for at most %s.", gateReasonText(why[0]), formatGateValue(g.set.cfg.MaxPause))
		since := time.Now()
		for {
			select {
			case <-ctx.Done():
			case <-g.signals.woken:
			case <-time.After(min(g.pauseCheck, max(time.Until(since.Add(g.set.cfg.MaxPause)), 0))):
				if time.Since(since) < g.set.cfg.MaxPause && len(stuck()) > 0 {
					continue
				}
			}
			break
		}
		child.resume()
		closeGateLock(lock)
		g.record(before, "")
		held, notBefore = 0, time.Now().Add(g.set.cfg.MaxPause)
		if ctx.Err() == nil {
			g.c.gatef("The command goes on after %s.", gateWait(since))
		}
	}
}

func (t *gateTicket) state() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.entry.State
}

// gateInterrupts takes the signals of a gate. Before the command runs they end
// the wait; afterwards they go to the command. While it starts they do both: a
// start that hangs is given up.
type gateInterrupts struct {
	ctx      context.Context
	cancel   context.CancelFunc
	terminal func(os.Signal) bool
	// critical is held with admit.lock: a stop waits for it.
	critical sync.Mutex
	woken    chan struct{} // a signal let a paused command go on

	mu      sync.Mutex
	early   []os.Signal // taken before the command was known
	started bool
	got     os.Signal // the first one before the command had started
	child   gateChild
}

func newGateInterrupts() *gateInterrupts {
	s := &gateInterrupts{terminal: fromTerminal, woken: make(chan struct{}, 1)}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	return s
}

// notIgnored leaves out the signals the caller ignores, as nohup does: they
// stay ignored for the command too.
func notIgnored(list []os.Signal) []os.Signal {
	return slices.DeleteFunc(slices.Clone(list), signal.Ignored)
}

func (s *gateInterrupts) listen() (stop func()) {
	ch := make(chan os.Signal, 16)
	stops := gateStopSignals()
	if sigs := notIgnored(append(gateSignals(), stops...)); len(sigs) > 0 {
		signal.Notify(ch, sigs...)
	}
	go func() {
		for sig := range ch {
			if slices.Contains(stops, sig) {
				s.critical.Lock()
				stopSelf()
				s.critical.Unlock()
				continue
			}
			s.take(sig)
		}
	}()
	return func() { signal.Stop(ch); close(ch) }
}

func (s *gateInterrupts) take(sig os.Signal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		if s.got == nil {
			s.got = sig
		}
		s.cancel()
	}
	if s.child == nil {
		s.early = append(s.early, sig)
		return
	}
	s.forward(sig)
}

func (s *gateInterrupts) forward(sig os.Signal) {
	if s.terminal(sig) {
		// The command has it already, once it runs.
		s.child.interrupted(sig)
	} else {
		s.child.signal(sig)
	}
	select {
	case s.woken <- struct{}{}:
	default:
	}
}

// attach hands the signals to the command, whose process is still held. The ones
// taken before are passed on, from the terminal too: a held process that got one
// itself has ended of it and never runs the command, and one that did not was
// made after it. So the command gets it once, either way.
func (s *gateInterrupts) attach(c gateChild) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attachLocked(c)
}

func (s *gateInterrupts) attachLocked(c gateChild) {
	s.child = c
	for _, sig := range s.early {
		c.signal(sig)
	}
	s.early = nil
}

// began: the command runs. Where nothing holds it (Windows) it is known only
// now.
func (s *gateInterrupts) began(c gateChild) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started = true
	if s.child == nil {
		s.attachLocked(c)
	}
}

func (s *gateInterrupts) first() os.Signal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.got
}

// sleep waits for d, false when a signal came.
func (s *gateInterrupts) sleep(d time.Duration) bool {
	select {
	case <-s.ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Text for stderr.

func gateWait(since time.Time) string { return gateSeconds(time.Since(since)) }

func gateSeconds(d time.Duration) string {
	return formatGateValue(max(d, 0).Round(time.Second))
}

func gateReasonText(r gateReason) string {
	switch r.Kind {
	case loadCPU:
		return fmt.Sprintf("the CPU is %.0f%% busy", r.Value)
	case loadMemory:
		return fmt.Sprintf("%.0f%% of the memory is used", r.Value)
	case loadDisk:
		return fmt.Sprintf("the disk is %.0f%% busy", r.Value)
	case loadLatency:
		return fmt.Sprintf("the disk takes %.0f ms for a request", r.Value)
	case loadPSIMemory:
		return fmt.Sprintf("programs stand still %.0f%% of the time for memory", r.Value)
	case loadPSIIO:
		return fmt.Sprintf("programs stand still %.0f%% of the time for the disk", r.Value)
	case loadSpace:
		where := map[string]string{"workdir": "the disk of this directory", "home": "the disk of your home directory", "temp": "the disk of the temporary directory"}[r.Subject]
		if where == "" {
			where = "a disk named in the settings"
		}
		return fmt.Sprintf("%s has only %s free (the limit is %s)", where, gateSize(r.Value), gateSize(r.Limit))
	}
	return "the machine is busy"
}

// loadReason describes what holds the command back; for a busy disk with the
// program writing most.
func (g *gateRun) loadReason(stuck []gateReason) string {
	text := gateReasonText(stuck[0])
	switch stuck[0].Kind {
	case loadDisk, loadLatency, loadPSIIO:
		if name := g.writer(g.signals.ctx); name != "" {
			text += ", most of it written by " + name
		}
	}
	return text
}

// gateToldName is a name fit to show to another command's caller: one short
// word, not a sentence a repository made a file name of.
var gateToldName = regexp.MustCompile(`^[\p{L}\p{N}._+-]{1,40}$`)

// slotReason names the commands holding the slots by the labels Termote made:
// what their owners wrote could be a line meant for the agent reading this.
func (g *gateRun) slotReason() string {
	var names []string
	if g.ticket != nil {
		for _, e := range g.ticket.others() {
			names = append(names, gateToldLabel(e.Name))
		}
	}
	text := "every slot is in use"
	if len(names) > 0 {
		text += " (" + strings.Join(names, ", ") + ")"
	}
	return text
}
