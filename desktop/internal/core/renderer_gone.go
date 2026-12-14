package core

import (
	"sync"
	"time"
)

// RendererGone decides what a window does when the process of its page
// ends (a crash, out of memory, the OS killing it), so the window never
// stays blank and never reloads in a fast loop:
//
//   - Gone (Linux, where Wails does nothing): the page reloads at once,
//     and at most once every ReloadEvery per window; when it ends again
//     sooner, one reload waits for the rest of that time, never more than
//     one. An end the app asked for (GoneByAPI) is none.
//   - Died (macOS, where WebKit reloads the page itself, with no limit):
//     it reports the end that makes MaxDeaths within DeathWindow, after
//     which the app stops the loop.
//   - UserReload: a reload the user asked for cancels the one waiting.
//   - Forget: the window's view is gone, nothing waits for it any more.
type RendererGone struct {
	mu      sync.Mutex
	windows map[uint]*goneState
	// now and after are the clock and the timer; a test replaces them.
	// after runs f once d has passed, and returns what cancels it.
	now   func() time.Time
	after func(d time.Duration, f func()) (cancel func())
}

const (
	// ReloadEvery is the least time between two reloads of one window.
	ReloadEvery = 30 * time.Second
	// MaxDeaths ends of a page within DeathWindow stop its reloading
	// (macOS).
	MaxDeaths   = 4
	DeathWindow = 5 * time.Minute
)

// GoneReason is why a page's process ended.
type GoneReason int

const (
	GoneCrashed GoneReason = iota
	GoneMemory
	// GoneByAPI: the app or the webview ended it (a window closing).
	GoneByAPI
)

func (r GoneReason) String() string {
	switch r {
	case GoneCrashed:
		return "crashed"
	case GoneMemory:
		return "memory"
	}
	return "api"
}

type goneState struct {
	// last is when the page last reloaded on its own (zero: never).
	last time.Time
	// cancel cancels the reload waiting (nil: none); gen tells a timer
	// that fires late that it was cancelled.
	cancel func()
	gen    uint64
	// deaths are the ends Died counted, within DeathWindow.
	deaths []time.Time
}

// NewRendererGone makes the policy, on the real clock.
func NewRendererGone() *RendererGone {
	return &RendererGone{
		windows: map[uint]*goneState{},
		now:     time.Now,
		after: func(d time.Duration, f func()) func() {
			t := time.AfterFunc(d, f)
			return func() { t.Stop() }
		},
	}
}

func (g *RendererGone) state(id uint) *goneState {
	s := g.windows[id]
	if s == nil {
		s = &goneState{}
		g.windows[id] = s
	}
	return s
}

// GoneAction is what Gone did.
type GoneAction int

const (
	// GoneIgnored: not an end to reload after, or a reload already waits.
	GoneIgnored GoneAction = iota
	// GoneReloaded: reload ran at once.
	GoneReloaded
	// GoneScheduled: reload runs after the wait Gone returned.
	GoneScheduled
)

// Gone tells that the page of window id ended for reason: reload runs now
// or once ReloadEvery since the last one passed (the wait returned), or not
// at all. reload runs outside the lock, on the caller's goroutine or the
// timer's.
func (g *RendererGone) Gone(id uint, reason GoneReason, reload func()) (GoneAction, time.Duration) {
	if reason == GoneByAPI {
		return GoneIgnored, 0
	}
	g.mu.Lock()
	s := g.state(id)
	if s.cancel != nil {
		g.mu.Unlock()
		return GoneIgnored, 0
	}
	now := g.now()
	if s.last.IsZero() || now.Sub(s.last) >= ReloadEvery || now.Before(s.last) {
		s.last = now
		g.mu.Unlock()
		reload()
		return GoneReloaded, 0
	}
	wait := ReloadEvery - now.Sub(s.last)
	s.gen++
	gen := s.gen
	s.cancel = g.after(wait, func() { g.fire(id, gen, reload) })
	g.mu.Unlock()
	return GoneScheduled, wait
}

// fire runs the reload that waited, unless it was cancelled meanwhile.
func (g *RendererGone) fire(id uint, gen uint64, reload func()) {
	g.mu.Lock()
	s := g.windows[id]
	if s == nil || s.gen != gen || s.cancel == nil {
		g.mu.Unlock()
		return
	}
	s.cancel = nil
	s.last = g.now()
	g.mu.Unlock()
	reload()
}

// UserReload tells that the user reloaded window id: a reload waiting is
// dropped.
func (g *RendererGone) UserReload(id uint) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if s := g.windows[id]; s != nil {
		s.stop()
	}
}

func (s *goneState) stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.gen++
	}
}

// Forget drops window id: its view is gone.
func (g *RendererGone) Forget(id uint) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if s := g.windows[id]; s != nil {
		s.stop()
		delete(g.windows, id)
	}
}

// Waiting reports whether a reload waits for window id.
func (g *RendererGone) Waiting(id uint) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.windows[id]
	return s != nil && s.cancel != nil
}

// Died counts an end of window id's page that the webview reloaded itself
// (macOS), and reports whether it makes MaxDeaths within DeathWindow: the
// app stops the loop then, and the count starts again, so a reload the user
// asks for afterwards gets its own tries.
func (g *RendererGone) Died(id uint) (stop bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.state(id)
	now := g.now()
	kept := s.deaths[:0]
	for _, t := range s.deaths {
		if now.Sub(t) < DeathWindow && !now.Before(t) {
			kept = append(kept, t)
		}
	}
	s.deaths = append(kept, now)
	if len(s.deaths) >= MaxDeaths {
		s.deaths = nil
		return true
	}
	return false
}
