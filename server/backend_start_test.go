package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// startRequest asks h to start its backend, as the CLI does.
func startRequest(t *testing.T, h http.Handler) {
	t.Helper()
	if rec := serve(h, onLocalSocket(apiRequest("POST", backendStartRoute, ""))); rec.Code != http.StatusOK {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
}

func muxHealth(t *testing.T, h http.Handler) (status string, starting bool) {
	t.Helper()
	var b struct {
		Status   string
		Starting bool
	}
	rec := serve(h, apiRequest("GET", "/api/mux/health", ""))
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("health: %v %s", err, rec.Body)
	}
	return b.Status, b.Starting
}

// Within the grace period after serve started, no page open: only the CLI's
// request starts Herdr, once however often it is asked, and health turns ok.
func TestBackendStartHerdr(t *testing.T) {
	up := make(chan struct{})
	starts := autostartTest(t, func(path string) (<-chan struct{}, error) {
		go func() {
			<-up
			listenFakeHerdr(t, path, "0.9.5")
		}()
		return make(chan struct{}), nil
	})
	herdrStartGrace = time.Hour
	m := newDeadHerdrMux(t)
	m.setAutostart(filepath.Join(t.TempDir(), "h.log"), true)
	h := newTestMux(t, m)
	if st, starting := muxHealth(t, h); st != "degraded" || !starting {
		t.Fatalf("stopped herdr: %s starting=%v", st, starting)
	}
	if starts.count() != 0 {
		t.Fatal("health started herdr")
	}
	for range 3 {
		startRequest(t, h)
	}
	waitUntil(t, "the start", func() bool { return starts.count() == 1 })
	if st, starting := muxHealth(t, h); st != "degraded" || !starting {
		t.Fatalf("starting herdr: %s starting=%v", st, starting)
	}
	close(up)
	waitUntil(t, "health ok", func() bool { st, _ := muxHealth(t, h); return st == "ok" })
	waitStarted(t, m)
	startRequest(t, h)
	if n := starts.count(); n != 1 {
		t.Fatalf("%d starts", n)
	}
}

// A start that failed is no longer on its way, and asking again keeps its
// backoff.
func TestBackendStartHerdrFails(t *testing.T) {
	starts := autostartTest(t, func(string) (<-chan struct{}, error) { return nil, errors.New("boom") })
	m := newDeadHerdrMux(t)
	h := newTestMux(t, m)
	startRequest(t, h)
	waitUntil(t, "the failure", func() bool { _, starting := muxHealth(t, h); return !starting })
	startRequest(t, h)
	waitStarted(t, m)
	if n := starts.count(); n != 1 {
		t.Fatalf("%d starts", n)
	}
	// The container's entrypoint starts Herdr, never serve.
	m = newDeadHerdrMux(t)
	m.setAutostart("", false)
	h = newTestMux(t, m)
	startRequest(t, h)
	waitStarted(t, m)
	if _, starting := muxHealth(t, h); starting || starts.count() != 1 {
		t.Fatalf("disabled: starting=%v, %d starts", starting, starts.count())
	}
}

func TestBackendStartHc(t *testing.T) {
	var running, fail atomic.Bool
	fail.Store(true)
	c, starts := fakeHcStarts(t, &running, &fail)
	c.starter.setGrace(time.Hour)
	m := &hcMux{client: c}
	if !m.serverStarting(errHcNotRunning) || !m.serverStarting(errHcStarting) || m.serverStarting(errHcRefused) {
		t.Fatal("what counts as starting")
	}
	m.startServer(context.Background())
	waitFor(t, func() bool { return starts.Load() == 1 && !c.starter.starting() })
	if m.serverStarting(errHcNotRunning) {
		t.Fatal("a failed start counts as one on its way")
	}
	m.startServer(context.Background())
	waitFor(t, func() bool { return !c.starter.starting() })
	if starts.Load() != 1 {
		t.Fatalf("%d starts during the backoff", starts.Load())
	}
	c.starter.mu.Lock()
	c.starter.nextTry = time.Time{}
	c.starter.mu.Unlock()
	fail.Store(false)
	m.startServer(context.Background())
	m.startServer(context.Background())
	waitFor(t, func() bool { conn, _ := c.current(); return conn != nil && !c.starter.starting() })
	if starts.Load() != 2 {
		t.Fatalf("%d starts", starts.Load())
	}
	c.close()
}

// Only the CLI's local socket reaches the route: TCP, the desktop socket, the
// machine bridge and the container's CLI get a 404 like any unknown route.
func TestBackendStartRouteLocalSocketOnly(t *testing.T) {
	starts := autostartTest(t, func(string) (<-chan struct{}, error) { return nil, errors.New("boom") })
	m := newDeadHerdrMux(t)
	h := newTestMux(t, m)
	if rec := serve(h, apiRequest("POST", backendStartRoute, "")); rec.Code != http.StatusNotFound {
		t.Errorf("over TCP: %d", rec.Code)
	}
	if rec := serve(h, onLocalSocket(apiRequest("GET", backendStartRoute, ""))); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", rec.Code)
	}
	if rec := serve(newTestMux(t, &fakeMux{}), onLocalSocket(apiRequest("POST", backendStartRoute, ""))); rec.Code != http.StatusNotFound {
		t.Errorf("a backend without a server of its own: %d", rec.Code)
	}
	waitStarted(t, m)
	if starts.count() != 0 {
		t.Fatal("started")
	}
}

// start and restart ask a server whose backend is stopped to start it, and
// wait while it is on its way; update's wait asks nothing.
func TestWaitStartedStartsTheBackend(t *testing.T) {
	oldGrace, oldWait := degradedGrace, backendStartWait
	degradedGrace, backendStartWait = 300*time.Millisecond, 3*time.Second
	t.Cleanup(func() { degradedGrace, backendStartWait = oldGrace, oldWait })
	for _, c := range []struct {
		name    string
		backend string
		route   bool   // the server has the route
		then    string // ok, fails, hangs
		posts   int32
		out     string
	}{
		{"hc", "hc", true, "ok", 1, "Starting herdr-core..."},
		{"herdr", "herdr", true, "ok", 1, "Starting herdr..."},
		{"fails", "hc", true, "fails", 1, "herdr-core could not be started"},
		{"never answers", "herdr", true, "hangs", 1, "herdr could not be started"},
		{"older server", "hc", false, "fails", 1, "Termote starts it when you open the page"},
		{"zellij", "zellij", true, "fails", 0, "its zellij backend does not answer yet"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var posts atomic.Int32
			var asked atomic.Int64
			port := listenLocal(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == backendStartRoute {
					posts.Add(1)
					if !c.route || r.Method != http.MethodPost {
						w.WriteHeader(http.StatusNotFound)
						return
					}
					asked.Store(time.Now().UnixNano())
					w.Write([]byte(`{"ok":true}`))
					return
				}
				at := asked.Load()
				starting := at != 0 && (c.then == "hangs" || time.Since(time.Unix(0, at)) < 700*time.Millisecond)
				status := "degraded"
				if at != 0 && !starting && c.then == "ok" {
					status = "ok"
				}
				json.NewEncoder(w).Encode(map[string]any{"status": status, "backend": c.backend, "version": "1.0.0", "starting": starting})
			}))
			tc := newTestCLI(t, "linux")
			if err := tc.waitStarted(port, "1.0.0", 2*time.Second, nil); err != nil {
				t.Fatalf("the server runs: %v", err)
			}
			out := tc.stdout.String() + tc.stderr.String()
			if posts.Load() != c.posts || !strings.Contains(out, c.out) {
				t.Fatalf("%d requests, printed %q", posts.Load(), out)
			}
			if warned := strings.Contains(out, "The server runs, but"); warned == (c.then == "ok") {
				t.Fatalf("warning: %q", out)
			}
		})
	}
	var posts atomic.Int32
	port := listenLocal(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		}
		w.Write([]byte(`{"status":"degraded","backend":"hc","version":"1.0.0"}`))
	}))
	if err := newTestCLI(t, "linux").waitForServer(port, "1.0.0", 2*time.Second, nil); err != nil || posts.Load() != 0 {
		t.Fatalf("update's wait: %v, %d requests", err, posts.Load())
	}
}

// A server that goes silent after it took the request did not start: start and
// restart say so instead of only warning about its backend.
func TestWaitStartedServerGoesSilent(t *testing.T) {
	oldWait := backendStartWait
	backendStartWait = time.Second
	t.Cleanup(func() { backendStartWait = oldWait })
	var asked atomic.Bool
	port := listenLocal(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == backendStartRoute {
			asked.Store(true)
			w.Write([]byte(`{"ok":true}`))
			return
		}
		if asked.Load() {
			panic(http.ErrAbortHandler)
		}
		w.Write([]byte(`{"status":"degraded","backend":"hc","version":"1.0.0","starting":true}`))
	}))
	tc := newTestCLI(t, "linux")
	err := tc.waitStarted(port, "1.0.0", 2*time.Second, nil)
	if err == nil || !strings.Contains(err.Error(), "stopped answering") {
		t.Fatalf("err = %v", err)
	}
	if out := tc.stdout.String() + tc.stderr.String(); !asked.Load() || strings.Contains(out, "The server runs, but") {
		t.Fatalf("asked %v, printed %q", asked.Load(), out)
	}
}

// newTestMux is the whole server for m, as serve builds it.
func newTestMux(t *testing.T, m Mux) http.Handler {
	t.Helper()
	h, err := newServeHandler(testConfig(t), m)
	if err != nil {
		t.Fatal(err)
	}
	return h
}
