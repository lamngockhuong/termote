//go:build unix

package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSocketRequestAllowlist(t *testing.T) {
	for _, r := range []struct {
		method, path string
		ok           bool
	}{
		{"GET", "/api/mux/health", true},
		{"GET", "/api/mux/system", true},
		{"GET", "/api/mux/devices", true},
		{"POST", "/api/mux/devices/pair", true},
		{"DELETE", "/api/mux/devices/0123abcd", true},
		{"GET", "/api/mux/signins", true},
		{"DELETE", "/api/mux/signins", true},
		{"DELETE", "/api/mux/signins/s-1", true},
		{"POST", "/api/mux/login-links", true},
		{"POST", "/api/mux/health", false},
		{"DELETE", "/api/mux/devices/../agents", false},
		{"DELETE", "/api/mux/devices/a/b", false},
		{"GET", "/api/mux/health?x=1", false},
		{"POST", "/api/mux/agents/send", false},
		{"POST", "/api/mux/claude-hook", false},
		{"GET", "/api/mux/debug/profile", false},
		{"POST", "/api/mux/jobs/finish", false},
		{"get", "/api/mux/health", false},
	} {
		if got := socketRequestAllowed(r.method, r.path); got != r.ok {
			t.Errorf("%s %s: allowed=%v, want %v", r.method, r.path, got, r.ok)
		}
	}
}

func TestSocketRequestRunsOnlyInContainer(t *testing.T) {
	orig := envInContainer
	t.Cleanup(func() { envInContainer = orig })
	envInContainer = func() bool { return false }
	t.Setenv("TERMOTE_CONTAINER_CLI_SOCKET_DIR", shortTempDir(t))
	tc := newTestCLI(t, "linux")
	if code := tc.main([]string{"socket-request", "GET", "/api/mux/health"}); code == 0 || !strings.Contains(tc.stderr.String(), "never by hand") {
		t.Fatalf("outside a container: %d %s", code, tc.stderr.String())
	}
	envInContainer = func() bool { return true }
	tc.stderr.Reset()
	if code := tc.main([]string{"socket-request", "POST", "/api/mux/agents/send"}); code == 0 || !strings.Contains(tc.stderr.String(), "does not send") {
		t.Fatalf("a route off the list: %d %s", code, tc.stderr.String())
	}
}

// containerCLIServer serves h on the container's CLI socket in dir, as the
// container's server does (serveSockets), and returns the server.
func containerCLIServer(t *testing.T, dir string, h http.Handler) {
	t.Helper()
	srv := &http.Server{Handler: h, ConnContext: localSocketConnContext}
	socks, err := serveSockets(srv, serveConfig{ContainerCLISocketDir: dir}, "7680", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close(); socks.cleanup() })
}

// The whole way: socket-request in the container sends over its CLI socket,
// where the request signs in as the password did (authBasic, full), never as
// the native CLI (authLocal), and prints one JSON line.
func TestSocketRequestSignsInAsPasswordNotLocal(t *testing.T) {
	orig := envInContainer
	t.Cleanup(func() { envInContainer = orig })
	envInContainer = func() bool { return true }
	dir := shortTempDir(t)
	t.Setenv("TERMOTE_CONTAINER_CLI_SOCKET_DIR", dir)

	type seen struct {
		kind  authKind
		local bool
		body  string
	}
	got := make(chan seen, 1)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, _ := authFrom(r.Context())
		b, _ := io.ReadAll(r.Body)
		got <- seen{a.Kind, isLocalSocket(r.Context()), string(b)}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"code":"ABCDE-FGHIJ"}`))
	})
	containerCLIServer(t, dir, hostGuard(hostAllowlist{}, newBasicAuth("admin", hashVerifier(testHash("container-pass")), nil, nil, authOpts{}, inner)))
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != containerCLISocketName+".sock" {
		t.Fatalf("socket dir holds %v, want the CLI socket alone (no bridge, no desktop socket)", entries)
	}

	tc := newTestCLI(t, "linux")
	tc.in = bufio.NewReader(strings.NewReader(`{"role":"view"}`))
	if code := tc.main([]string{"socket-request", "POST", "/api/mux/devices/pair"}); code != 0 {
		t.Fatalf("socket-request: %d %s", code, tc.stderr.String())
	}
	s := <-got
	if s.kind != authBasic || s.local || s.body != `{"role":"view"}` {
		t.Fatalf("signed in as %v (local socket %v), body %q", s.kind, s.local, s.body)
	}
	var out socketRequestOutput
	if err := json.Unmarshal(tc.stdout.Bytes(), &out); err != nil || out.Status != http.StatusOK || string(out.Body) != `{"code":"ABCDE-FGHIJ"}` {
		t.Fatalf("output %q (%v)", tc.stdout.String(), err)
	}
	// A body beyond the limit is not sent.
	tc = newTestCLI(t, "linux")
	tc.in = bufio.NewReader(strings.NewReader(strings.Repeat("x", socketRequestBodyMax+1)))
	if code := tc.main([]string{"socket-request", "POST", "/api/mux/devices/pair"}); code == 0 {
		t.Fatal("an oversized body was sent")
	}
}

// With sign-in on, the container does not run without its CLI socket (the
// host's CLI sends no password), nor the native server without its own.
func TestRequiredCLISocketStopsServer(t *testing.T) {
	long := filepath.Join(shortTempDir(t), strings.Repeat("d", maxSocketPath))
	srv := &http.Server{}
	if _, err := serveSockets(srv, serveConfig{ContainerCLISocketDir: long}, "7680", nil); err == nil {
		t.Fatal("the container ran without its CLI socket")
	}
	_, err := serveSockets(srv, serveConfig{LocalSocketDir: long}, "7680", nil)
	if err == nil || !strings.Contains(err.Error(), "XDG_STATE_HOME") {
		t.Fatalf("native server without its CLI socket: %v, want an error naming XDG_STATE_HOME", err)
	}
	// Without sign-in the socket stays optional.
	socks, err := serveSockets(srv, serveConfig{LocalSocketDir: long, NoAuth: true}, "7680", nil)
	if err != nil {
		t.Fatalf("--no-auth: %v", err)
	}
	socks.cleanup()
}

// start checks the socket's path before anything stops.
func TestStartRefusesTooLongSocketPath(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.env["XDG_STATE_HOME"] = filepath.Join(shortTempDir(t), strings.Repeat("s", maxSocketPath))
	if code := tc.main([]string{"start", "--dry-run", "--mux", "tmux", "--port", strconv.Itoa(freePort(t))}); code == 0 || !strings.Contains(tc.stderr.String(), "XDG_STATE_HOME") {
		t.Fatalf("dry run: %d %s", code, tc.stderr.String())
	}
}
