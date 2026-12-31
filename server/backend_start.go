package main

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Starting a stopped backend because the user asked for it: `termote start`
// and `termote restart` ask the server they just started to start its Herdr
// or herdr-core at once, over the CLI's local socket. Without that nothing
// starts it until a page is open, and the desktop app opens its page only
// once the start ended.
//
// It goes through the same starters as a page's snapshot (herdr_autostart.go,
// hc_autostart.go), so one start runs at a time and a failed one backs off;
// only their grace period after serve started is skipped: it leaves a login's
// other services time to start the backend, and nobody waits at a login.

// backendStartRoute starts the backend. It answers at once; /health tells how
// it goes.
const backendStartRoute = "/api/mux/backend/start"

// serverStarter is a backend whose own server Termote starts (Herdr,
// herdr-core).
type serverStarter interface {
	// startServer starts the backend's server in the background when it does
	// not run, without the grace period after serve started.
	startServer(ctx context.Context)
	// serverStarting reports that err, Health's failure, is a server on its
	// way: it is being started, or it is stopped and no start of it failed
	// yet, so the next page starts it.
	serverStarting(err error) bool
}

// registerBackendStartRoute serves backendStartRoute to the CLI of the
// server's own OS user only: elsewhere the route does not exist.
func registerBackendStartRoute(mux *http.ServeMux, m Mux) {
	mux.HandleFunc(backendStartRoute, func(w http.ResponseWriter, r *http.Request) {
		if !isLocalSocket(r.Context()) {
			jsonError(w, "not found", http.StatusNotFound)
			return
		}
		if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
			return
		}
		s, ok := m.(serverStarter)
		if !ok {
			jsonErrorCode(w, "unsupported", errUnsupported.Error(), http.StatusNotFound)
			return
		}
		auditf("backend_start", "backend", m.Name(), "peer_pid", localPeerPID(r.Context()))
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		s.startServer(ctx)
		jsonOK(w, map[string]any{"ok": true})
	})
}

func (m *hcMux) startServer(ctx context.Context) {
	m.client.starter.endGrace()
	// As a page's snapshot: it starts the core when none runs, and refuses
	// (audited) a socket another user serves. /health tells the rest.
	_, _ = m.client.get(ctx, true)
}

func (m *hcMux) serverStarting(err error) bool {
	if errors.Is(err, errHcStarting) {
		return true
	}
	return errors.Is(err, errHcNotRunning) && m.client.starter.untried()
}

// endGrace ends the grace period after serve started.
func (s *hcStarter) endGrace() {
	s.mu.Lock()
	s.grace = 0
	s.mu.Unlock()
}

// untried: the core may be started, and no start failed since it last ran.
func (s *hcStarter) untried() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.disabled && s.nextTry.IsZero()
}

func (m *herdrMux) startServer(ctx context.Context) {
	m.starter.endGrace()
	_, err := m.rpc.ping(ctx)
	m.starter.observe(err)
}

func (m *herdrMux) serverStarting(err error) bool {
	return m.starter.starting() || (herdrNotListening(err) && m.starter.untried())
}

// endGrace ends the grace period after serve started.
func (s *herdrStarter) endGrace() {
	s.mu.Lock()
	s.startedAt = time.Time{}
	s.mu.Unlock()
}

// untried: Herdr may be started, and no start failed since it last ran.
func (s *herdrStarter) untried() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.disabled && s.nextTry.IsZero()
}
