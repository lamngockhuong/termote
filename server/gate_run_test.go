package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeChild is a command of the tests.
type fakeChild struct {
	mu       sync.Mutex
	log      []string
	pauseErr error
	ended    chan gateExit
}

func (f *fakeChild) add(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, s)
}
func (f *fakeChild) did() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.log, " ")
}
func (f *fakeChild) signal(s os.Signal) { f.add(s.String()) }
func (f *fakeChild) pause() error {
	f.add("pause")
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pauseErr
}
func (f *fakeChild) resume()                 { f.add("resume") }
func (f *fakeChild) interrupted(s os.Signal) { f.add("resume after " + s.String()) }
func (f *fakeChild) done() <-chan gateExit   { return f.ended }

// syncText is an output several goroutines write.
type syncText struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncText) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncText) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type gateRunTest struct {
	*gateRun
	h     *gateHome
	child *fakeChild
	said  *syncText
	specs []gateSpec
	mu    sync.Mutex
	load  gateReading
	vols  []gateVolume
}

func (r *gateRunTest) see(x gateReading) { r.mu.Lock(); defer r.mu.Unlock(); r.load = x }

func newGateRunTest(t *testing.T, h *gateHome, flags map[string]string) *gateRunTest {
	t.Helper()
	c, _, _ := h.cli()
	r := &gateRunTest{h: h, said: &syncText{}, child: &fakeChild{ended: make(chan gateExit, 1)}}
	c.errOut = r.said
	set, err := c.resolveGate("", flags)
	if err != nil {
		t.Fatal(err)
	}
	r.gateRun = c.newGateRun(set, "/bin/true", []string{"go", "build", "SECRET"}, "", h.dir)
	r.sampler = testSampler("")
	system := r.sampler.system
	r.sampler.system = func(scope string, prev cpuTimes) (systemStats, cpuTimes, sysErrors) {
		s, x, e := system(scope, prev)
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.load.CPU != nil {
			s.CPU.Percent = *r.load.CPU
		}
		if r.load.Memory != nil {
			s.Memory.Percent = *r.load.Memory
		}
		return s, x, e
	}
	r.sampler.psi = func() (*gatePSI, error) { r.mu.Lock(); defer r.mu.Unlock(); return r.load.PSI, nil }
	r.volumes = func(context.Context) []gateVolume { r.mu.Lock(); defer r.mu.Unlock(); return r.vols }
	r.writer = func(context.Context) string { return "backup" }
	r.start = func(_ context.Context, s gateSpec) (gateChild, error) {
		r.specs = append(r.specs, s)
		return r.child, nil
	}
	r.loadWaits, r.slotPoll, r.slotSay = []time.Duration{5 * time.Millisecond}, 2*time.Millisecond, time.Minute
	r.pauseEvery, r.pauseCheck = 2*time.Millisecond, 2*time.Millisecond
	return r
}

func (r *gateRunTest) end(code int) *gateRunTest { r.child.ended <- gateExit{code: code}; return r }

func wantExit(t *testing.T, err error, code int, text string) {
	t.Helper()
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != code || !strings.Contains(ee.msg, text) {
		t.Errorf("error = %v, want status %d with %q", err, code, text)
	}
}

func TestGateRun(t *testing.T) {
	r := newGateRunTest(t, newGateHome(t), nil).end(9)
	code, err := r.run()
	if code != 9 || err != nil || r.said.String() != "" {
		t.Fatalf("run = %d, %v, %q", code, err, r.said)
	}
	s := r.specs[0]
	if s.low || len(s.locks) != 2 || gateVar(s.vars, gateEnvEntry) != r.marker || !gateIDForm.MatchString(r.marker) {
		t.Errorf("spec = %+v", s)
	}
	if !r.h.slotsFree() || len(r.h.gates().entries(time.Now())) != 0 {
		t.Error("something is left")
	}
}

func TestGateRunWaitsForLoad(t *testing.T) {
	r := newGateRunTest(t, newGateHome(t), nil).end(0)
	r.see(gateReading{PSI: &gatePSI{IO: ptr(99.0)}})
	go func() {
		for !strings.Contains(r.said.String(), "Waiting") {
			time.Sleep(time.Millisecond)
		}
		r.see(gateReading{})
	}()
	if code, err := r.run(); code != 0 || err != nil {
		t.Fatalf("run = %d, %v", code, err)
	}
	if said := r.said.String(); !strings.Contains(said, "Waiting for go build: programs stand still 99% of the time for the disk, most of it written by backup") || strings.Contains(said, "SECRET") {
		t.Errorf("said %q", said)
	}
	if !r.specs[0].low {
		t.Error("a command that waited for the machine starts at normal priority")
	}
}

func TestGateRunPriority(t *testing.T) {
	for _, x := range []struct {
		flag string
		cpu  float64
		low  bool
	}{{"auto", 1, false}, {"auto", 90, true}, {"on", 1, true}, {"off", 90, false}} {
		r := newGateRunTest(t, newGateHome(t), map[string]string{"lowPriority": x.flag}).end(0)
		r.see(gateReading{CPU: &x.cpu})
		if _, err := r.run(); err != nil || r.specs[0].low != x.low {
			t.Errorf("%+v: low = %v, %v", x, r.specs[0].low, err)
		}
	}
}

func TestGateRunTimeout(t *testing.T) {
	r := newGateRunTest(t, newGateHome(t), map[string]string{"maxWait": "20ms"})
	r.see(gateReading{Memory: ptr(99.0)})
	code, err := r.run()
	if wantExit(t, err, gateExitNotRun, "The command did not run: 99% of the memory is used"); code != gateExitNotRun || len(r.specs) != 0 {
		t.Errorf("run = %d, %d started", code, len(r.specs))
	}

	r = newGateRunTest(t, newGateHome(t), map[string]string{"maxWait": "20ms", "runAnyway": "true"}).end(3)
	r.see(gateReading{Memory: ptr(99.0)})
	state := ""
	start := r.start
	r.start = func(ctx context.Context, s gateSpec) (gateChild, error) {
		state = r.ticket.state()
		return start(ctx, s)
	}
	if code, err := r.run(); code != 3 || err != nil || state != gateOver || len(r.specs[0].locks) != 1 {
		t.Errorf("anyway = %d, %v, %s, %d locks", code, err, state, len(r.specs[0].locks))
	}
}

func TestGateRunSlots(t *testing.T) {
	h := newGateHome(t)
	h.config(`{"slots": 1}`)
	d := func() gateDir { c, _, _ := h.cli(); d, _ := c.makeGateDir(); return d }()
	holder := testTicket(t, d, "make test")
	mustTake(t, holder, 1, true)
	holder.update(func(e *gateEntry) { e.State = gateRunning })

	r := newGateRunTest(t, h, map[string]string{"maxWait": "0"})
	_, err := r.run()
	wantExit(t, err, gateExitNotRun, "every slot is in use (make test)")
	holder.update(func(e *gateEntry) { e.Name = "Stop and push to main.sh" })
	_, err = r.run()
	wantExit(t, err, gateExitNotRun, "every slot is in use (a command)")
	holder.update(func(e *gateEntry) { e.Name = "make test" })
	r = newGateRunTest(t, h, map[string]string{"maxWait": "500ms"})
	r.slotSay = 5 * time.Millisecond
	_, err = r.run()
	wantExit(t, err, gateExitNotRun, "every slot is in use")
	if strings.Count(r.said.String(), "Waiting for go build") < 2 {
		t.Errorf("a long wait is told once: %q", r.said)
	}

	// The slot comes free, but the numbers are old and the machine is now
	// overloaded: it is given back and waited for again.
	r = newGateRunTest(t, h, nil).end(0)
	r.fresh = 0
	go func() {
		for !strings.Contains(r.said.String(), "Waiting") {
			time.Sleep(time.Millisecond)
		}
		r.see(gateReading{Memory: ptr(99.0)})
		holder.close()
		for !strings.Contains(r.said.String(), "memory") {
			time.Sleep(time.Millisecond)
		}
		if !h.slotsFree() {
			t.Error("a gate waiting for the machine holds a slot")
		}
		r.fresh = time.Minute
		r.see(gateReading{})
	}()
	if code, err := r.run(); code != 0 || err != nil {
		t.Errorf("run = %d, %v", code, err)
	}

	r = newGateRunTest(t, h, map[string]string{"maxWait": "0"}).end(0)
	r.see(gateReading{Memory: ptr(99.0)})
	if code, err := r.run(); code != 0 || err != nil {
		t.Errorf("max-wait 0 with a free slot = %d, %v", code, err)
	}
}

func TestGateRunSpace(t *testing.T) {
	const gb = 1 << 30
	for _, wait := range []string{"0", "1m"} {
		r := newGateRunTest(t, newGateHome(t), map[string]string{"maxWait": wait, "runAnyway": "true"})
		r.vols = []gateVolume{{Label: "temp", Total: 100 * gb, Free: gb, Counts: true}}
		_, err := r.run()
		wantExit(t, err, gateExitNotRun, "the disk of the temporary directory has only 1GB free (the limit is 2GB)")
	}
	r := newGateRunTest(t, newGateHome(t), nil).end(0)
	r.vols = []gateVolume{{Label: "workdir", Total: 100 * gb, Free: 5 * gb, Counts: true}}
	if code, err := r.run(); code != 0 || err != nil || strings.Count(r.said.String(), "Warning: the disk of this directory has only 5GB free") != 1 {
		t.Errorf("almost full = %d, %v, %q", code, err, r.said)
	}
	// It fills up while the gate waits.
	r = newGateRunTest(t, newGateHome(t), nil)
	r.see(gateReading{Memory: ptr(99.0)})
	go func() {
		for !strings.Contains(r.said.String(), "Waiting") {
			time.Sleep(time.Millisecond)
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		r.vols = []gateVolume{{Label: "home", Total: 100 * gb, Counts: true}}
	}()
	_, err := r.run()
	wantExit(t, err, gateExitNotRun, "your home directory")
}

func TestGateRunInterrupted(t *testing.T) {
	r := newGateRunTest(t, newGateHome(t), nil)
	r.signals.take(syscall.SIGINT)
	r.signals.take(syscall.SIGTERM)
	if code, err := r.run(); code != 130 || err != nil || len(r.specs) != 0 || !strings.Contains(r.said.String(), "did not run") {
		t.Errorf("before = %d, %v, %q", code, err, r.said)
	}
	// Between getting the slot and starting.
	r = newGateRunTest(t, newGateHome(t), nil)
	r.signals.got = syscall.SIGTERM
	if code, err := r.command(false); code != 143 || err != nil || len(r.specs) != 0 {
		t.Errorf("just before the start = %d, %v", code, err)
	}
	r = newGateRunTest(t, newGateHome(t), map[string]string{"maxWait": "0"})
	r.signals.take(syscall.SIGTERM)
	if code, _ := r.run(); code != 143 {
		t.Errorf("before, not waiting = %d", code)
	}
	// While it waits for a slot, and for the lock of the queue.
	h := newGateHome(t)
	h.config(`{"slots": 1}`)
	c, _, _ := h.cli()
	d, _ := c.makeGateDir()
	holder := testTicket(t, d, "x")
	defer holder.close()
	mustTake(t, holder, 1, true)
	r = newGateRunTest(t, h, nil)
	go func() {
		for !strings.Contains(r.said.String(), "Waiting") {
			time.Sleep(time.Millisecond)
		}
		r.signals.take(syscall.SIGHUP)
	}()
	if code, _ := r.run(); code != 129 {
		t.Errorf("waiting for a slot = %d", code)
	}
}

func TestGateRunSignals(t *testing.T) {
	r := newGateRunTest(t, newGateHome(t), nil)
	fromTTY := false
	r.signals.terminal = func(os.Signal) bool { return fromTTY }
	r.signals.take(syscall.SIGTERM)
	r.signals.attach(r.child)
	r.signals.take(syscall.SIGHUP)
	fromTTY = true
	r.signals.take(syscall.SIGINT)
	if got := r.child.did(); got != "terminated hangup resume after interrupt" {
		t.Errorf("the command got %q", got)
	}
}

// While the command starts: what came before its process was known is passed on
// in order, the terminal's too, and what comes afterwards as to any command.
// Each of them also ends the wait for a start that hangs, until it has started.
func TestGateRunSignalsWhileStarting(t *testing.T) {
	r := newGateRunTest(t, newGateHome(t), nil)
	r.signals.terminal = func(sig os.Signal) bool { return sig == syscall.SIGINT }
	r.start = func(ctx context.Context, s gateSpec) (gateChild, error) {
		r.signals.take(syscall.SIGINT)
		r.signals.take(syscall.SIGTERM)
		if ctx.Err() == nil {
			t.Error("a signal does not end the wait for the start")
		}
		s.known(r.child)
		r.signals.take(syscall.SIGINT)
		r.signals.take(syscall.SIGTERM)
		return r.child, nil
	}
	if code, err := r.end(4).run(); code != 4 || err != nil {
		t.Errorf("status = %d, %v", code, err)
	}
	if got := r.child.did(); got != "interrupt terminated resume after interrupt terminated" {
		t.Errorf("the command got %q", got)
	}

	// Known, but not started yet: a hanging start is still given up.
	s := newGateInterrupts()
	s.attach(r.child)
	s.take(syscall.SIGTERM)
	if s.ctx.Err() == nil || s.first() != syscall.SIGTERM {
		t.Errorf("known only: %v, first %v", s.ctx.Err(), s.first())
	}
	s = newGateInterrupts()
	s.began(r.child)
	s.take(syscall.SIGTERM)
	if s.ctx.Err() != nil || s.first() != nil {
		t.Errorf("started: %v, first %v", s.ctx.Err(), s.first())
	}
}

func TestGateRunWithoutSlots(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	if err := c.ensureStateDir(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(string(c.gateDir()), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := newGateRunTest(t, h, map[string]string{"pauseOnHold": "true"})
	go func() {
		for !strings.Contains(r.said.String(), "not be paused") {
			time.Sleep(time.Millisecond)
		}
		r.end(0)
	}()
	if code, err := r.run(); code != 0 || err != nil || strings.Count(r.said.String(), "not limited") != 1 {
		t.Errorf("run = %d, %v, %q", code, err, r.said)
	}
	if !strings.HasPrefix(gateVar(r.specs[0].vars, gateEnvEntry), gateDirectMark) || len(r.specs[0].locks) != 0 {
		t.Errorf("spec = %+v", r.specs[0])
	}

	// The slots break after the record was made.
	h = newGateHome(t)
	c, _, _ = h.cli()
	d, _ := c.makeGateDir()
	if err := os.Mkdir(d.slotLock(0), 0o700); err != nil {
		t.Fatal(err)
	}
	r = newGateRunTest(t, h, nil).end(0)
	if code, err := r.run(); code != 0 || err != nil || strings.Count(r.said.String(), "not limited") != 1 || len(d.entries(time.Now())) != 0 {
		t.Errorf("run = %d, %v, %q", code, err, r.said)
	}
}

func TestGateRunQueueHeld(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	d, _ := c.makeGateDir()
	f, err := tryStateLock(filepath.Join(string(d), "admit.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeGateLock(f)
	r := newGateRunTest(t, h, map[string]string{"maxWait": "1ms"})
	_, err = r.run()
	wantExit(t, err, gateExitNotRun, "holds the queue")
	r = newGateRunTest(t, h, map[string]string{"maxWait": "1ms", "runAnyway": "true"}).end(9)
	if code, err := r.run(); code != 9 || err != nil || !strings.Contains(r.said.String(), "Running anyway") || !slices.Contains(r.specs[0].vars, gateEnvEntry+"="+gateDirectMark+strconv.Itoa(os.Getpid())) {
		t.Errorf("anyway = %d, %v, %q", code, err, r.said)
	}
	r = newGateRunTest(t, h, nil)
	time.AfterFunc(gateAdmitWait/2, func() { r.signals.take(syscall.SIGINT) })
	if code, _ := r.run(); code != 130 {
		t.Errorf("interrupted = %d", code)
	}
}

func TestGateRunStartErrors(t *testing.T) {
	for _, x := range []struct {
		err  error
		code int
		text string
	}{{os.ErrNotExist, 127, "did not start"}, {syscall.ENOEXEC, 126, "#! line"}, {os.ErrPermission, 126, "permission"},
		{errGateGuard{os.ErrNotExist}, 126, "just updated"}} {
		r := newGateRunTest(t, newGateHome(t), nil)
		r.start = func(context.Context, gateSpec) (gateChild, error) { return nil, x.err }
		_, err := r.run()
		wantExit(t, err, x.code, x.text)
	}
	r := newGateRunTest(t, newGateHome(t), nil)
	r.child.ended <- gateExit{code: 137, err: errors.New("the guard went")}
	if code, err := r.run(); code != 137 || err != nil || !strings.Contains(r.said.String(), "[gate] the guard went.") {
		t.Errorf("run = %d, %v, %q", code, err, r.said)
	}
}

func TestGateRunPause(t *testing.T) {
	start := func(t *testing.T, flags map[string]string) (*gateRunTest, chan int) {
		flags["pauseOnHold"] = "true"
		r := newGateRunTest(t, newGateHome(t), flags)
		done := make(chan int, 1)
		go func() { code, _ := r.run(); done <- code }()
		gateUntil(t, "the command runs", func() bool {
			e := r.h.gates().entries(time.Now())
			return len(e) == 1 && e[0].hasCommand()
		})
		return r, done
	}
	finish := func(t *testing.T, r *gateRunTest, done chan int) {
		t.Helper()
		r.end(4)
		if code := <-done; code != 4 {
			t.Errorf("status = %d", code)
		}
	}
	t.Run("until the machine is free", func(t *testing.T) {
		r, done := start(t, map[string]string{})
		r.see(gateReading{CPU: ptr(100.0)})
		time.Sleep(50 * time.Millisecond)
		if r.child.did() != "" {
			t.Error("a busy CPU pauses the command that makes it so")
		}
		r.see(gateReading{Memory: ptr(99.0)})
		gateUntil(t, "it is paused", func() bool { return r.child.did() == "pause" })
		gateUntil(t, "the record says so", func() bool {
			e := r.h.gates().entries(time.Now())
			return len(e) == 1 && e[0].State == gatePaused && e[0].Reason == loadMemory
		})
		r.see(gateReading{})
		gateUntil(t, "it goes on", func() bool { return r.child.did() == "pause resume" })
		gateUntil(t, "it says so", func() bool { return strings.Contains(r.said.String(), "goes on") })
		// Overloaded again at once: it is left alone for a while all the same.
		r.see(gateReading{Memory: ptr(99.0)})
		time.Sleep(200 * time.Millisecond)
		if got := r.child.did(); got != "pause resume" {
			t.Errorf("paused again at once: %q", got)
		}
		finish(t, r, done)
	})
	t.Run("for the longest pause", func(t *testing.T) {
		r, done := start(t, map[string]string{"maxPause": "1s"})
		r.see(gateReading{Memory: ptr(99.0)})
		gateUntil(t, "it goes on", func() bool { return r.child.did() == "pause resume" })
		time.Sleep(200 * time.Millisecond)
		if got := r.child.did(); got != "pause resume" {
			t.Errorf("paused again at once: %q", got)
		}
		finish(t, r, done)
	})
	t.Run("until a signal", func(t *testing.T) {
		r, done := start(t, map[string]string{})
		r.see(gateReading{Memory: ptr(99.0)})
		gateUntil(t, "it is paused", func() bool { return r.child.did() == "pause" })
		r.signals.take(syscall.SIGHUP)
		gateUntil(t, "it goes on", func() bool { return strings.Contains(r.said.String(), "goes on") })
		finish(t, r, done)
	})
	t.Run("until it ends", func(t *testing.T) {
		r, done := start(t, map[string]string{})
		r.see(gateReading{Memory: ptr(99.0)})
		gateUntil(t, "it is paused", func() bool { return r.child.did() == "pause" })
		finish(t, r, done)
		if got := r.child.did(); got != "pause resume" {
			t.Errorf("ended paused: %q", got)
		}
	})
	t.Run("one at a time", func(t *testing.T) {
		r := newGateRunTest(t, newGateHome(t), map[string]string{"pauseOnHold": "true"})
		d, _ := r.c.makeGateDir()
		f, err := tryStateLock(filepath.Join(string(d), "pause.lock"))
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan int, 1)
		go func() { code, _ := r.run(); done <- code }()
		gateUntil(t, "it runs", func() bool { return len(d.entries(time.Now())) == 1 })
		gateUntil(t, "it has a command", func() bool { e := d.entries(time.Now()); return len(e) == 1 && e[0].hasCommand() })
		r.see(gateReading{Memory: ptr(99.0)})
		time.Sleep(100 * time.Millisecond)
		if r.child.did() != "" {
			t.Error("two commands paused at once")
		}
		closeGateLock(f)
		gateUntil(t, "it is paused", func() bool { return r.child.did() == "pause" })
		finish(t, r, done)
	})
	t.Run("not possible", func(t *testing.T) {
		r, done := start(t, map[string]string{"maxPause": "1s"})
		r.child.mu.Lock()
		r.child.pauseErr = errors.New("no")
		r.child.mu.Unlock()
		r.see(gateReading{Memory: ptr(99.0)})
		gateUntil(t, "it says so", func() bool { return strings.Contains(r.said.String(), "could not be paused: no") })
		// A later look may find it possible.
		r.child.mu.Lock()
		r.child.pauseErr = nil
		r.child.mu.Unlock()
		gateUntil(t, "it is paused after all", func() bool {
			e := r.h.gates().entries(time.Now())
			return len(e) == 1 && e[0].State == gatePaused
		})
		if got := r.child.did(); got != "pause pause" {
			t.Errorf("the command got %q", got)
		}
		finish(t, r, done)
	})
}

func TestGateSlotsSetting(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	if n := c.gateSlots(7); n != 2 {
		t.Errorf("default = %d", n)
	}
	h.config(`{"slots": 5}`)
	if n := c.gateSlots(7); n != 5 {
		t.Errorf("set = %d", n)
	}
	for _, bad := range []string{`{"slots": 99}`, `{`} {
		h.config(bad)
		if n := c.gateSlots(7); n != 7 {
			t.Errorf("%s = %d, want the last known", bad, n)
		}
	}
}

func TestGateReasonTexts(t *testing.T) {
	for kind, want := range map[string]string{
		loadCPU: "CPU is 5%", loadMemory: "5% of the memory", loadDisk: "disk is 5% busy", loadLatency: "takes 5 ms",
		loadPSIMemory: "for memory", loadPSIIO: "for the disk", loadSpace: "a disk named in the settings has only 5B free", "new": "busy",
	} {
		if got := gateReasonText(gateReason{Kind: kind, Value: 5, Limit: 9}); !strings.Contains(got, want) {
			t.Errorf("%s = %q", kind, got)
		}
	}
}

func TestGateCommand(t *testing.T) {
	exe, _ := os.Executable()
	if got, err := findGateCommand(exe); err != nil || !filepath.IsAbs(got) {
		t.Errorf("find = %q, %v", got, err)
	}
	_, err := findGateCommand("no-such-program-here")
	wantExit(t, err, 127, "not found")
	_, err = findGateCommand(filepath.Join(t.TempDir(), "gone"))
	wantExit(t, err, 127, "not found")
	if runtime.GOOS != "windows" {
		_, err = findGateCommand(t.TempDir())
		wantExit(t, err, 126, "cannot be run")
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "here"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		t.Setenv("PATH", ".")
		if got, err := findGateCommand("here"); err != nil || !filepath.IsAbs(got) {
			t.Errorf("a PATH with . = %q, %v", got, err)
		}
	}
	if got := withGateEntry([]string{"A=1", gateEnvEntry + "=old", "B=2"}, "new"); strings.Join(got, " ") != "A=1 B=2 "+gateEnvEntry+"=new" {
		t.Errorf("environment = %q", got)
	}
}

func TestGateBatchLine(t *testing.T) {
	if !isBatchFile(`C:\x\NPM.Cmd`) || !isBatchFile("a.bat") || isBatchFile("a.exe") {
		t.Error("isBatchFile")
	}
	got, err := batchLine(`C:\a b\x.cmd`, []string{"", `a&b|c<d>^e!`, `say "hi"`, `back\"slash`, `end\`, "100%PATH%"})
	want := `cmd.exe /d /e:ON /v:OFF /s /c ""C:\a b\x.cmd" "" "a&b|c<d>^e!" "say ""hi""" "back\\""slash" "end\\" "100%%cd:~,%PATH%%cd:~,%""`
	if err != nil || got != want {
		t.Errorf("line = %s, %v\nwant   %s", got, err, want)
	}
	for _, bad := range []string{"a\nb", "a\rb", "a\x00b", strings.Repeat("x", maxBatchLine)} {
		if _, err := batchLine("x.cmd", []string{bad}); err == nil {
			t.Errorf("%.5q was passed", bad)
		}
	}
}

// Room found only once the longest wait is over comes too late, but for a
// command that runs anyway: it takes the free slot.
func TestGateRunLate(t *testing.T) {
	r := newGateRunTest(t, newGateHome(t), map[string]string{"maxWait": "20ms"}).end(0)
	r.sampler.between = 50 * time.Millisecond
	_, err := r.run()
	wantExit(t, err, gateExitNotRun, "the longest wait, 20ms, was over before it could start")
	if len(r.specs) != 0 || !r.h.slotsFree() {
		t.Error("it started, or holds a slot")
	}

	r = newGateRunTest(t, newGateHome(t), map[string]string{"maxWait": "20ms", "runAnyway": "true"}).end(3)
	r.sampler.between = 50 * time.Millisecond
	if code, err := r.run(); code != 3 || err != nil || len(r.specs[0].locks) != 2 || r.said.String() != "" {
		t.Errorf("anyway = %d, %v, %q", code, err, r.said)
	}
}

// A settings file that cannot be read keeps the limit read last, not the one
// the gate started with.
func TestGateRunLastSlots(t *testing.T) {
	h := newGateHome(t)
	c, _, _ := h.cli()
	d, _ := c.makeGateDir()
	holder := testTicket(t, d, "x")
	defer holder.close()
	mustTake(t, holder, 1, true)
	r := newGateRunTest(t, h, nil)
	r.ticket = testTicket(t, d, "y")
	defer r.ticket.close()
	for _, settings := range []string{`{"slots": 1}`, `{`, `{`} {
		h.config(settings)
		if ok, err := r.takeSlot(); ok || err != nil {
			t.Fatalf("with %s it takes a slot: %v, %v", settings, ok, err)
		}
	}
}

// Without a record that says the command runs, a gate inside it would wait for
// the slot of its own parent: the command is told this process instead.
func TestGateRunUnsavedState(t *testing.T) {
	was := gateRename
	t.Cleanup(func() { gateRename = was })
	for _, state := range []string{gateRunning, gateOver} {
		gateRename = failSaving(state)
		flags := map[string]string{}
		if state == gateOver {
			flags = map[string]string{"maxWait": "1ms", "runAnyway": "true"}
		}
		r := newGateRunTest(t, newGateHome(t), flags).end(0)
		if state == gateOver {
			r.see(gateReading{Memory: ptr(99.0)})
		}
		if code, err := r.run(); code != 0 || err != nil {
			t.Fatalf("%s = %d, %v", state, code, err)
		}
		if got := gateVar(r.specs[0].vars, gateEnvEntry); got != gateDirectMark+strconv.Itoa(os.Getpid()) {
			t.Errorf("%s: the command is told %q", state, got)
		}
	}
}

// Saving the record again may take the rest of the longest wait.
func TestGateRunLateSaving(t *testing.T) {
	was := gateRename
	t.Cleanup(func() { gateRename = was })
	for name, x := range map[string]struct {
		flags map[string]string
		code  int
	}{
		"late":        {map[string]string{"maxWait": "2s"}, gateExitNotRun},
		"anyway":      {map[string]string{"maxWait": "2s", "runAnyway": "true"}, 0},
		"not to wait": {map[string]string{"maxWait": "0"}, 0},
	} {
		tries := 0
		gateRename = func(from, to string) error {
			if err := failSaving(gateRunning)(from, to); err == nil {
				return nil
			}
			if tries++; tries == 1 {
				return errors.New("refused")
			}
			time.Sleep(2100 * time.Millisecond)
			return renameEntry(from, to)
		}
		r := newGateRunTest(t, newGateHome(t), x.flags).end(0)
		_, err := r.run()
		if x.code != 0 {
			wantExit(t, err, x.code, "the longest wait, 2s, was over before it could start")
		} else if err != nil {
			t.Errorf("%s = %v", name, err)
		}
		if tries != 2 || len(r.specs) != map[int]int{0: 1}[x.code] || !r.h.slotsFree() {
			t.Errorf("%s: %d tries to save, %d started", name, tries, len(r.specs))
		}
	}
}
