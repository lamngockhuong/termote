package core

import (
	"errors"
	"log"
	"regexp"
	"sync"
	"time"
)

// A connection to the target, from the moment the app starts reaching it
// until it was reached or not, goes through steps the startup page shows:
// WSL up (a WSL target only), the link greeted (the server answers), the
// server's health read, done or failed. Each try has its own number: a
// step of a try that is no longer the current one (the target changed
// meanwhile) is dropped. The steps are recorded by the app's refresh, never
// from inside the Link, so the connections the event feed, auto-pairing or
// the proxy open never touch them.

// ConnectStep is one step of a connection to the target.
type ConnectStep string

const (
	ConnectWaiting ConnectStep = "waiting"
	ConnectWSL     ConnectStep = "wsl"
	ConnectLink    ConnectStep = "link"
	ConnectHealth  ConnectStep = "health"
	ConnectDone    ConnectStep = "done"
	ConnectFailed  ConnectStep = "failed"
)

// The kinds of failure a connection logs and the startup page tells.
const (
	FailMissing    = "missing"
	FailOld        = "old"
	FailNotRunning = "not_running"
	FailTimeout    = "timeout"
	FailOther      = "other"
)

// ConnectInfo is one connection's state, as Snapshot copies it. The zero
// value is a connection waiting to start, never a failed one.
type ConnectInfo struct {
	Seq      uint64
	TargetID string
	WSL      bool
	Started  time.Time
	// When each step was reached; zero while not.
	WSLAt, LinkAt, HealthAt, DoneAt, FailedAt time.Time
	// Version is the server's (checked against versionRe), Backend and
	// Health what its /api/mux/health said.
	Version, Backend, Health string
	// Fail is one of the Fail* kinds once it failed.
	Fail string
	// Waiting: the server is not running yet and the app tries again
	// for a while.
	Waiting bool
}

// Step is the step the connection reached last.
func (c ConnectInfo) Step() ConnectStep {
	switch {
	case !c.FailedAt.IsZero():
		return ConnectFailed
	case !c.DoneAt.IsZero():
		return ConnectDone
	case !c.HealthAt.IsZero():
		return ConnectHealth
	case !c.LinkAt.IsZero():
		return ConnectLink
	case !c.WSLAt.IsZero():
		return ConnectWSL
	}
	return ConnectWaiting
}

// Over reports a connection that is done or failed.
func (c ConnectInfo) Over() bool { return !c.DoneAt.IsZero() || !c.FailedAt.IsZero() }

// ConnectState keeps the current connection's state.
type ConnectState struct {
	mu   sync.Mutex
	info ConnectInfo
	seq  uint64
	// now and logf are replaced by tests.
	now  func() time.Time
	logf func(format string, args ...any)
}

// NewConnectState returns a state with no connection yet.
func NewConnectState() *ConnectState {
	return &ConnectState{now: time.Now, logf: log.Printf}
}

// Begin starts a new connection to the target targetID (wsl: through
// wsl.exe) and returns its number; every older one's steps are dropped
// from now on.
func (s *ConnectState) Begin(targetID string, wsl bool) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	s.info = ConnectInfo{Seq: s.seq, TargetID: targetID, WSL: wsl, Started: s.now()}
	s.logStep(ConnectWaiting, s.info.Started)
	return s.seq
}

// Current reports whether seq is the current connection.
func (s *ConnectState) Current(seq uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return seq != 0 && seq == s.seq
}

// update runs fn on the state of connection seq when it is the current one
// and not over yet, and logs step when fn reports it reached.
func (s *ConnectState) update(seq uint64, fn func(*ConnectInfo, time.Time) (ConnectStep, bool)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq == 0 || seq != s.seq || s.info.Over() {
		return
	}
	now := s.now()
	if step, ok := fn(&s.info, now); ok {
		s.logStep(step, now)
	}
}

// WSLUp records that WSL answered, once.
func (s *ConnectState) WSLUp(seq uint64) {
	s.update(seq, func(c *ConnectInfo, now time.Time) (ConnectStep, bool) {
		if !c.WSL || !c.WSLAt.IsZero() {
			return "", false
		}
		c.WSLAt = now
		return ConnectWSL, true
	})
}

// Linked records the link's greeting with the server's version: WSL is up
// too when it was not seen yet.
func (s *ConnectState) Linked(seq uint64, version string) {
	s.update(seq, func(c *ConnectInfo, now time.Time) (ConnectStep, bool) {
		if !c.LinkAt.IsZero() {
			return "", false
		}
		if c.WSL && c.WSLAt.IsZero() {
			c.WSLAt = now
		}
		c.LinkAt, c.Waiting = now, false
		c.Version = CleanVersion(version)
		return ConnectLink, true
	})
}

// Healthy records what the server's health said: its version (when
// valid), its terminal backend and status.
func (s *ConnectState) Healthy(seq uint64, version, backend, status string) {
	s.update(seq, func(c *ConnectInfo, now time.Time) (ConnectStep, bool) {
		c.HealthAt = now
		if v := CleanVersion(version); v != "" {
			c.Version = v
		}
		c.Backend, c.Health = cleanWord(backend), cleanWord(status)
		return ConnectHealth, true
	})
}

// SetWaiting tells that the server is not running yet and the app tries
// again (true), or stopped trying (false).
func (s *ConnectState) SetWaiting(seq uint64, on bool) {
	s.update(seq, func(c *ConnectInfo, _ time.Time) (ConnectStep, bool) {
		c.Waiting = on
		return "", false
	})
}

// Finish ends connection seq: done when err is nil, else failed with err's
// kind.
func (s *ConnectState) Finish(seq uint64, err error) {
	s.update(seq, func(c *ConnectInfo, now time.Time) (ConnectStep, bool) {
		c.Waiting = false
		if err == nil {
			c.DoneAt = now
			return ConnectDone, true
		}
		c.FailedAt, c.Fail = now, FailKind(err)
		return ConnectFailed, true
	})
}

// Snapshot is a copy of the current connection's state.
func (s *ConnectState) Snapshot() ConnectInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info
}

// logStep writes the step's line: its name, the milliseconds since Begin,
// the wall clock (to line it up with the server's journal), whether it goes
// through WSL, the failure's kind and the checked version. Never the
// target's label, its distro, a message or a command line.
func (s *ConnectState) logStep(step ConnectStep, now time.Time) {
	c := s.info
	line := "startup: step=%s ms=%d at=%s wsl=%t"
	args := []any{step, now.Sub(c.Started).Milliseconds(), now.UTC().Format("15:04:05.000"), c.WSL}
	if c.Fail != "" {
		line += " fail=%s"
		args = append(args, c.Fail)
	}
	if c.Version != "" {
		line += " version=%s"
		args = append(args, c.Version)
	}
	if c.Backend != "" {
		line += " backend=%s"
		args = append(args, c.Backend)
	}
	s.logf(line, args...)
}

// FailKind is the kind of a connection's error: one of the Fail* names.
func FailKind(err error) string {
	var le *LinkError
	if errors.As(err, &le) {
		switch {
		case le.Missing:
			return FailMissing
		case le.Old:
			return FailOld
		case le.NotRunning:
			return FailNotRunning
		case le.Timeout:
			return FailTimeout
		}
	}
	return FailOther
}

// versionRe is a version a page or a log line may show: X.Y.Z with an
// optional pre-release.
var versionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?$`)

// CleanVersion is v when it is a version (at most 64 characters), else "".
func CleanVersion(v string) string {
	if len(v) > 64 || !versionRe.MatchString(v) {
		return ""
	}
	return v
}

// wordRe is a backend's or a status's name as the server writes it.
var wordRe = regexp.MustCompile(`^[0-9A-Za-z_-]{1,32}$`)

// cleanWord is w when it is a short plain name, else "".
func cleanWord(w string) string {
	if !wordRe.MatchString(w) {
		return ""
	}
	return w
}
