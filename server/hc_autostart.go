package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	// errHcStarting answers a full client's snapshot while Termote starts
	// the core: the PWA keeps polling.
	errHcStarting = errors.New("hc core is starting")
	// errHcNotRunning: the core does not run, and this read may not start
	// it (peek, view-only, health, the push watcher).
	errHcNotRunning = errors.New("hc core is not running")
)

// hcDialWait bounds starting hc connect and its hello. Starting the core as
// well (autostart) waits for its socket, which takes longer.
var (
	hcDialWait  = 10 * time.Second
	hcStartWait = 30 * time.Second
	// hcDialBackoff is how long a failed dial answers for itself.
	hcDialBackoff = 2 * time.Second
)

// hcEnv is what Termote passes on of the user's hc environment: saved in
// the config by start, so the service talks to the core the user's shell
// does.
type hcEnv struct {
	Session string `json:"session,omitempty"`
	Socket  string `json:"socket,omitempty"`
}

// hcChildEnv is the environment of hc connect, and through it of a core it
// starts: the terminals' (no TERMOTE_*), without any HC_* (a pane's
// HC_TERMINAL_ID would make Termote that terminal's caller), plus the saved
// HC_SESSION and HC_SOCKET.
func hcChildEnv(saved hcEnv) []string {
	var env []string
	for _, kv := range terminalEnv() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(k), "HC_") {
			continue
		}
		env = append(env, kv)
	}
	if saved.Session != "" {
		env = append(env, "HC_SESSION="+saved.Session)
	}
	if saved.Socket != "" {
		env = append(env, "HC_SOCKET="+saved.Socket)
	}
	return env
}

// hcEnvValue is key's value in env, the last one winning; keys are matched
// without case on Windows, as the OS does.
func hcEnvValue(env []string, key string) string {
	val := ""
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == key || (runtime.GOOS == "windows" && strings.EqualFold(k, key)) {
			val = v
		}
	}
	return val
}

// hcStateDir is the core's state directory for env, as herdr-core's
// paths.rs finds it: $XDG_STATE_HOME (else the OS's default) /herdr-core/
// <HC_SESSION, trimmed, else "default">.
func hcStateDir(env []string) string {
	base := hcEnvValue(env, "XDG_STATE_HOME")
	if base == "" {
		base = hcDefaultStateHome(env)
	}
	return filepath.Join(base, "herdr-core", hcSession(env))
}

// hcSession is HC_SESSION, trimmed, else "default" (herdr-core paths.rs).
func hcSession(env []string) string {
	if session := strings.TrimSpace(hcEnvValue(env, "HC_SESSION")); session != "" {
		return session
	}
	return "default"
}

// hcCoreRunning reports whether a core answers for env, without starting
// one: HC_SOCKET when set, else the endpoint the core recorded in its
// core.lock (herdr-core server.rs writes it there; client.rs reads it back
// the same way), else the one hc dials: `socket` in herdr-core's config.toml
// (hcConfigSocket), else its default (hcDefaultEndpoint). On Windows a
// running core's lock keeps core.lock from being read. Dialing the socket or
// pipe starts nothing; hc connect would (client.rs connect_or_start).
//
// The socket or pipe counts only when this user (or root, on Linux and
// macOS) serves it, as Herdr's does (dialHerdr): one another OS user made
// first, the Windows pipe name every user shares or HC_SOCKET in a shared
// directory, would get every key typed in the PWA and answer with a screen of
// its own. It is returned as a *herdrPipeUserError, never as "not running",
// so Termote never starts hc connect for it.
var hcCoreRunning = hcCoreRunningDefault

// errHcGoneAfterConnect: no core answers the probe once hc connect said
// hello, so the endpoint hc connect reached is not one this user serves.
var errHcGoneAfterConnect = errors.New("no core answers once hc connect said hello")

// hcEndpoint is the socket or pipe hcCoreRunningDefault dials: HC_SOCKET,
// else core.lock, else config.toml's socket, else hc's default ("" when
// none).
func hcEndpoint(env []string) string {
	endpoint := hcEnvValue(env, "HC_SOCKET")
	if endpoint == "" {
		if b, err := os.ReadFile(filepath.Join(hcStateDir(env), "core.lock")); err == nil {
			endpoint = strings.TrimSpace(string(b))
		}
	}
	if endpoint == "" {
		endpoint = hcConfigSocket(env)
	}
	if endpoint == "" {
		endpoint = hcDefaultEndpoint(env)
	}
	return endpoint
}

func hcCoreRunningDefault(ctx context.Context, env []string) (bool, error) {
	endpoint := hcEndpoint(env)
	if endpoint == "" {
		return false, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := dialHerdr(cctx, endpoint)
	var pe *herdrPipeUserError
	if errors.As(err, &pe) {
		return false, err
	}
	if err != nil {
		return false, nil
	}
	conn.Close()
	return true, nil
}

// hcClient owns the server's one connection to the core.
type hcClient struct {
	bin string   // absolute path of hc, saved by start
	env []string // hc connect's environment (hcChildEnv)
	// connect starts hc connect (hcConnectStart; tests replace it).
	connect func(ctx context.Context, bin string, env []string) (*hcConn, error)
	// running is hcCoreRunning, read once (tests replace it).
	running func(ctx context.Context, env []string) (bool, error)

	mu   sync.Mutex
	conn *hcConn
	// endpoint: the socket or pipe the post-connect probe of conn dialed
	// (hcEndpoint); "" without conn.
	endpoint   string
	changed    chan struct{} // closed and replaced when conn changes
	dialing    chan struct{} // closed when the dial in progress ends
	dialErr    error
	dialFailed time.Time // when the last dial failed
	// dialBackoff is hcDialBackoff, read once.
	dialBackoff time.Duration
	// lastRefusal is the reason last audited for a refused socket.
	lastRefusal string

	starter hcStarter
}

func newHcClient(bin string, env []string) *hcClient {
	c := &hcClient{
		bin: bin, env: env, connect: hcConnectStart, running: hcCoreRunning,
		changed: make(chan struct{}), dialBackoff: hcDialBackoff,
	}
	c.starter = hcStarter{c: c, startedAt: time.Now(), grace: herdrStartGrace, stable: herdrStableAfter}
	return c
}

// current is the live connection (nil when none) and a channel closed when
// another one replaces it.
func (c *hcClient) current() (*hcConn, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil && !c.conn.alive() {
		c.conn, c.endpoint = nil, ""
	}
	return c.conn, c.changed
}

// liveEndpoint is the endpoint of the live connection, "" when none.
func (c *hcClient) liveEndpoint() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || !c.conn.alive() {
		return ""
	}
	return c.endpoint
}

func (c *hcClient) set(conn *hcConn) { c.setAt(conn, "") }

// setAt makes conn the live connection, reached at endpoint.
func (c *hcClient) setAt(conn *hcConn, endpoint string) {
	c.mu.Lock()
	c.conn, c.endpoint = conn, endpoint
	close(c.changed)
	c.changed = make(chan struct{})
	c.mu.Unlock()
}

// get returns the live connection, connecting when the core runs. When it
// does not, only mayStart (a full client's snapshot) starts it, in the
// background under the autostart policy, and answers errHcStarting.
func (c *hcClient) get(ctx context.Context, mayStart bool) (*hcConn, error) {
	if conn, _ := c.current(); conn != nil {
		c.starter.answered()
		return conn, nil
	}
	if c.starter.starting() {
		return nil, errHcStarting
	}
	running, err := c.running(ctx, c.env)
	if err != nil {
		c.refuse(err)
		return nil, errHcRefused
	}
	if !running {
		if !mayStart {
			return nil, errHcNotRunning
		}
		c.starter.kick()
		return nil, errHcStarting
	}
	return c.dial(ctx, hcDialWait)
}

// dial starts hc connect once for every caller waiting meanwhile.
func (c *hcClient) dial(ctx context.Context, wait time.Duration) (*hcConn, error) {
	c.mu.Lock()
	if c.conn != nil && c.conn.alive() {
		conn := c.conn
		c.mu.Unlock()
		return conn, nil
	}
	ch := c.dialing
	// A dial that just failed is not tried again at once: every poll and
	// every stream waiting would start another hc connect.
	if ch == nil && c.dialErr != nil && time.Since(c.dialFailed) < c.dialBackoff {
		err := c.dialErr
		c.mu.Unlock()
		return nil, err
	}
	if ch == nil {
		ch = make(chan struct{})
		c.dialing = ch
		go func() {
			dctx, cancel := context.WithTimeout(context.Background(), wait)
			conn, err := c.connect(dctx, c.bin, c.env)
			cancel()
			var endpoint string
			if err == nil {
				// hc connect dials the endpoint itself, after the probe
				// that let it run: a socket another user made meanwhile
				// is caught here, before anything is sent through it. So
				// is one that answered hc connect and then stopped
				// listening: the core hc connect reached must still
				// answer here, or it was not this user's. The endpoint
				// kept with the connection is resolved from the same env
				// and core.lock just before that probe.
				endpoint = hcEndpoint(c.env)
				running, rerr := c.running(context.Background(), c.env)
				if rerr == nil && !running {
					rerr = errHcGoneAfterConnect
				}
				if rerr != nil {
					conn.close()
					c.refuse(rerr)
					conn, err = nil, errHcRefused
				}
			}
			if err == nil {
				c.setAt(conn, endpoint)
			}
			c.mu.Lock()
			c.dialErr = err
			if err != nil {
				c.dialFailed = time.Now()
			}
			c.dialing = nil
			c.mu.Unlock()
			close(ch)
		}()
	}
	c.mu.Unlock()
	select {
	case <-ch:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil && c.conn.alive() {
		return c.conn, nil
	}
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	return nil, errHcLost
}

// refuse audits a socket or pipe served by another user, once per reason.
func (c *hcClient) refuse(err error) {
	reason := err.Error()
	var pe *herdrPipeUserError
	if errors.As(err, &pe) {
		reason = pe.Err.Error()
	}
	c.mu.Lock()
	repeated := reason == c.lastRefusal
	c.lastRefusal = reason
	c.mu.Unlock()
	if !repeated {
		auditf("hc socket refused", "reason", reason)
	}
}

// close ends the connection (serve stops).
func (c *hcClient) close() {
	if conn, _ := c.current(); conn != nil {
		conn.close()
	}
}

// hcStarter starts the core the way Termote starts Herdr (herdr_autostart.go):
// only for a full client's snapshot, never within herdrStartGrace of serve
// starting, one start at a time, backing off after a failure, and a core
// that dies within herdrStableAfter counts as a failure.
type hcStarter struct {
	c        *hcClient
	disabled bool

	running atomic.Bool

	mu        sync.Mutex
	grace     time.Duration // herdrStartGrace, read once
	stable    time.Duration // herdrStableAfter, read once
	startedAt time.Time
	nextTry   time.Time
	delay     time.Duration
	lastStart time.Time
}

func (s *hcStarter) starting() bool { return s.running.Load() }

// kick starts the core in the background unless a start runs, the grace
// period after serve started has not passed, or a failure's backoff has not.
func (s *hcStarter) kick() {
	if s.disabled || !s.due(time.Now()) || !s.running.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.running.Store(false)
		s.run()
	}()
}

func (s *hcStarter) due(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return now.Sub(s.startedAt) >= s.grace && !now.Before(s.nextTry)
}

func (s *hcStarter) failed(format string, args ...any) {
	s.mu.Lock()
	s.delay = min(max(s.delay*2, herdrStartBackoffMin), herdrStartBackoffMax)
	s.nextTry = time.Now().Add(s.delay)
	delay := s.delay
	s.mu.Unlock()
	log.Printf("hc autostart: "+format+" (next try in %s)", append(args, delay)...)
}

// answered resets the backoff once a core Termote started has stayed up.
func (s *hcStarter) answered() {
	s.mu.Lock()
	if time.Since(s.lastStart) >= s.stable {
		s.delay, s.nextTry = 0, time.Time{}
	}
	s.mu.Unlock()
}

// run connects through hc connect, which starts the core when nothing
// answers (herdr-core client.rs connect_or_start).
func (s *hcStarter) run() {
	log.Printf("hc autostart: starting the core through %s connect", s.c.bin)
	conn, err := s.c.dial(context.Background(), hcStartWait)
	if err != nil {
		s.failed("cannot start the core: %v", err)
		return
	}
	started := time.Now()
	s.mu.Lock()
	s.lastStart = started
	s.mu.Unlock()
	log.Printf("hc autostart: core %s answers", conn.hello.Version)
	go func() {
		<-conn.Done()
		if d := time.Since(started); d < s.stable {
			s.failed("the core went away %s after it answered", d.Round(time.Second))
		}
	}()
}
