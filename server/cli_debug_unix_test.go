//go:build !windows

package main

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// `termote debug profile` writes the running server's profile, over the local
// socket, to a file only the user can read.
func TestDebugProfileCLI(t *testing.T) {
	tc, dir := socketCLI(t)
	cfg := testConfig(t)
	port, _ := startSettingsServer(t, dir, cfg)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash(cfg.Pass)})
	out := filepath.Join(t.TempDir(), "cpu.pprof")
	if err := tc.dispatch("debug", []string{"profile", "cpu", "--seconds", "1", "--out", out}); err != nil {
		t.Fatalf("%v (%s)", err, tc.stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil || !bytes.HasPrefix(b, gzipMagic) {
		t.Fatalf("profile: %v %q", err, b[:min(len(b), 20)])
	}
	if fi, _ := os.Stat(out); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	if !strings.Contains(tc.stdout.String(), "go tool pprof -top "+out) {
		t.Errorf("stdout %s", tc.stdout)
	}
	// Never writes over a file already there.
	if err := tc.dispatch("debug", []string{"profile", "heap", "--out", out}); err == nil || !strings.Contains(err.Error(), "writing the profile") {
		t.Errorf("over an existing file: %v", err)
	}
}

// A CPU profile longer than the request read timeout runs for all the seconds
// asked for, not until the read deadline cancels the request.
func TestDebugProfileCLIOutlastsReadTimeout(t *testing.T) {
	old := requestReadTimeout
	requestReadTimeout = 300 * time.Millisecond
	t.Cleanup(func() { requestReadTimeout = old })
	tc, dir := socketCLI(t)
	cfg := testConfig(t)
	port, _ := startSettingsServer(t, dir, cfg)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash(cfg.Pass)})
	out := filepath.Join(t.TempDir(), "cpu.pprof")
	start := time.Now()
	if err := tc.dispatch("debug", []string{"profile", "cpu", "--seconds", "2", "--out", out}); err != nil {
		t.Fatalf("%v (%s)", err, tc.stderr)
	}
	if took := time.Since(start); took < 2*time.Second {
		t.Fatalf("the profile ended after %v", took)
	}
	if b, err := os.ReadFile(out); err != nil || !bytes.HasPrefix(b, gzipMagic) {
		t.Fatalf("profile: %v", err)
	}
}

func TestDebugProfileCLIUsage(t *testing.T) {
	tc, _ := socketCLI(t)
	for _, args := range [][]string{{}, {"profile"}, {"profile", "trace"}, {"profile", "cpu", "--seconds", "0"}, {"heap"}} {
		if err := tc.dispatch("debug", args); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
	tc.saveConfig(savedConfig{Port: 7999, PasswordHash: testHash("secret")})
	out := filepath.Join(t.TempDir(), "heap.pprof")
	if err := tc.dispatch("debug", []string{"profile", "heap", "--out", out}); err == nil || !strings.Contains(err.Error(), "not running on port 7999") {
		t.Errorf("no server: %v", err)
	}
	if _, err := os.Lstat(out); err == nil {
		t.Error("the file made for a profile that never came is left behind")
	}
}

// A name already taken is refused before the server is asked: a CPU profile
// of minutes is not taken only to be thrown away.
func TestDebugProfileCLIRefusesTakenNameFirst(t *testing.T) {
	tc, _ := socketCLI(t)
	tc.saveConfig(savedConfig{Port: 7999, PasswordHash: testHash("secret")})
	out := filepath.Join(t.TempDir(), "cpu.pprof")
	os.WriteFile(out, []byte("mine"), 0o600)
	err := tc.dispatch("debug", []string{"profile", "cpu", "--seconds", "300", "--out", out})
	if err == nil || !strings.Contains(err.Error(), "writing the profile") {
		t.Fatalf("err = %v, want the taken name refused before asking (no server runs)", err)
	}
	if b, _ := os.ReadFile(out); string(b) != "mine" {
		t.Errorf("the file already there was changed: %q", b)
	}
}

// A failed profile removes only the file the CLI made: a file put in its
// place meanwhile stays.
func TestDebugProfileCLIRemovesOnlyItsOwnFile(t *testing.T) {
	tc, dir := socketCLI(t)
	out := filepath.Join(t.TempDir(), "heap.pprof")
	// The server answers once the file has been made: it swaps the name for
	// another file, then fails the request.
	ln, cleanup, err := openLocalSocket(dir, "7998")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		os.Remove(out)
		os.WriteFile(out, []byte("theirs"), 0o600)
		w.WriteHeader(http.StatusInternalServerError)
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close(); cleanup() })
	tc.saveConfig(savedConfig{Port: 7998, PasswordHash: testHash("secret")})
	if err := tc.dispatch("debug", []string{"profile", "heap", "--out", out}); err == nil {
		t.Fatal("no error for HTTP 500")
	}
	if b, _ := os.ReadFile(out); string(b) != "theirs" {
		t.Errorf("the file put in its place was removed or changed: %q", b)
	}
}
