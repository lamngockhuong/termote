package core

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Debug mode: Wails' tray lines down to Debug, and the app's own trace of
// the tray, its windows and the main thread (ids, kinds and durations, never
// a payload). It is on while the setting is (it turns itself off after
// DebugMaxAge), or for one run with DebugEnv=1 or the --debug argument.

// DebugEnv turns debug mode on for one run when it is "1". It is removed
// from the environment once read, so the app's children never inherit it.
const DebugEnv = "TERMOTE_DESKTOP_DEBUG"

// debugFlag turns debug mode on for one run.
const debugFlag = "--debug"

// DebugMaxAge is how long the setting stays on: the app turns it off past
// this, so a debug mode nobody remembers does not stay on.
const DebugMaxAge = 24 * time.Hour

// The ways debug mode is on, as the log's first line names them.
const (
	DebugOff     = "off"
	DebugEnvOn   = "env"
	DebugFlagOn  = "flag"
	DebugSetting = "setting"
)

// DebugLaunch is how this run turned debug mode on by itself: DebugEnvOn,
// DebugFlagOn, or "" for neither. It reads (and removes) DebugEnv, and
// takes --debug only when no argument is a termote:// link: a link is never
// read among other arguments, and neither is the flag beside one.
func DebugLaunch(args []string) string {
	if v, ok := os.LookupEnv(DebugEnv); ok {
		os.Unsetenv(DebugEnv)
		if v == "1" {
			return DebugEnvOn
		}
	}
	if debugArg(args) {
		return DebugFlagOn
	}
	return ""
}

// debugArg reports whether args hold --debug and no termote:// link.
func debugArg(args []string) bool {
	if hasLinkArg(args) {
		return false
	}
	for _, a := range args {
		if a == debugFlag {
			return true
		}
	}
	return false
}

// DebugSource is how debug mode is on: launch's way first (it holds for
// the run whatever the setting), then the setting while not expired at now,
// else DebugOff.
func DebugSource(launch string, a AppSettings, now time.Time) string {
	switch {
	case launch != "":
		return launch
	case a.DebugOn(now):
		return DebugSetting
	}
	return DebugOff
}

// debugTraceQueue bounds the lines waiting to be written.
const debugTraceQueue = 256

// DebugTrace writes the debug trace's lines while it is on, from a
// goroutine of its own: Printf never waits for the file (a rotation, a slow
// disk), so a trace point on the main thread costs a format and a channel
// send. A full queue drops the line and counts it; the next line written
// says how many were dropped.
type DebugTrace struct {
	on      atomic.Bool
	dropped atomic.Int64
	out     func(string)
	mu      sync.RWMutex
	closed  bool
	q       chan string
	done    chan struct{}
}

// NewDebugTrace starts a trace that hands its lines to out, off.
func NewDebugTrace(out func(string)) *DebugTrace {
	t := &DebugTrace{out: out, q: make(chan string, debugTraceQueue), done: make(chan struct{})}
	go t.write()
	return t
}

// Set turns the trace on or off.
func (t *DebugTrace) Set(on bool) {
	if t != nil {
		t.on.Store(on)
	}
}

// On reports whether the trace is on.
func (t *DebugTrace) On() bool { return t != nil && t.on.Load() }

// Printf queues one line while the trace is on. Only ids, kinds, counts
// and durations go in it, never a title, a URL, a path or text.
func (t *DebugTrace) Printf(format string, args ...any) {
	if !t.On() {
		return
	}
	line := "debug: " + fmt.Sprintf(format, args...)
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.closed {
		return
	}
	select {
	case t.q <- line:
	default:
		t.dropped.Add(1)
	}
}

func (t *DebugTrace) write() {
	defer close(t.done)
	for line := range t.q {
		if n := t.dropped.Swap(0); n > 0 {
			t.out("debug: " + strconv.FormatInt(n, 10) + " trace lines dropped")
		}
		t.out(line)
	}
}

// Close writes the lines queued and stops the trace.
func (t *DebugTrace) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	close(t.q)
	t.mu.Unlock()
	<-t.done
}
