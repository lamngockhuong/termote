//go:build !windows

package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// releases is a local stand-in for both release servers. The carried
// scripts run as they are: a curl first in PATH sends their addresses here.
type releases struct {
	generation, protocol int
	hcVersion            string
	badSum, noSpace      bool
	// down: the servers do not answer the scripts (the check before them
	// did).
	down bool
	// hang: the archive starts and then stalls, until the client is gone.
	hang bool
	hits []string
	// gone: its client went away; over: the test ended.
	gone, over chan struct{}
}

const herdrProgram = "#!/bin/sh\necho 'herdr 0.9.5'\n"

func (r *releases) hcArchive() []byte {
	program := "#!/bin/sh\necho 'hc " + r.hcVersion + "'\n"
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	tw.WriteHeader(&tar.Header{Name: "herdr-core", Mode: 0o755, Size: int64(len(program))})
	tw.Write([]byte(program))
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

func (r *releases) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.hits = append(r.hits, req.URL.RequestURI())
	sum := func(b []byte) string {
		if r.badSum {
			b = append([]byte("x"), b...)
		}
		return fmt.Sprintf("%x", sha256.Sum256(b))
	}
	all := func(v any) map[string]any {
		m := map[string]any{}
		for _, os := range []string{"linux", "macos"} {
			for _, arch := range []string{"x86_64", "aarch64"} {
				m[os+"-"+arch] = v
			}
		}
		return m
	}
	var answer any
	switch req.URL.Path {
	case "/core/latest.json", "/core/" + r.hcVersion + "/manifest.json":
		answer = struct {
			Version    string         `json:"version"`
			Generation int            `json:"generation"`
			Targets    map[string]any `json:"targets"`
		}{r.hcVersion, r.generation, all(map[string]string{
			"url": "https://releases.herdr.dev/core/hc.tar.gz", "sha256": sum(r.hcArchive())})}
	case "/core/hc.tar.gz":
		if r.hang {
			w.Header().Set("Content-Length", "1000000")
			w.Write([]byte("part"))
			w.(http.Flusher).Flush()
			select {
			case <-req.Context().Done():
				close(r.gone)
			case <-r.over:
			}
			return
		}
		w.Write(r.hcArchive())
		return
	case "/latest.json":
		answer = struct {
			Version  string         `json:"version"`
			Protocol int            `json:"protocol"`
			Assets   map[string]any `json:"assets"`
			Sha256   map[string]any `json:"sha256"`
		}{"0.9.5", r.protocol, all("https://herdr.dev/herdr"), all(sum([]byte(herdrProgram)))}
	case "/herdr":
		io.WriteString(w, herdrProgram)
		return
	default:
		http.NotFound(w, req)
		return
	}
	b, _ := json.MarshalIndent(answer, "", "  ")
	w.Write(b)
}

// homeRunner finds nothing in PATH and runs what is really there, so the
// machine's own backends are never looked at.
type homeRunner struct{ *fakeRunner }

func (r homeRunner) Output(_ string, _ []string, name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

// newInstallCLI is a cli whose installs run for real, in a home of its own.
func newInstallCLI(t *testing.T, r *releases) *testCLI {
	t.Helper()
	curl, err := exec.LookPath("curl")
	if err != nil {
		t.Skip("needs curl")
	}
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	hc, herdr := muxHcManifestURL, muxHerdrManifestURL
	t.Cleanup(func() { muxHcManifestURL, muxHerdrManifestURL = hc, herdr })
	muxHcManifestURL, muxHerdrManifestURL = srv.URL+"/core/latest.json", srv.URL+"/latest.json"

	to, full := srv.URL, ""
	if r.down {
		to = "http://127.0.0.1:1"
	}
	if r.noSpace {
		full = `case "$*" in *hc.tar.gz*|*/herdr\ *) echo 'curl: (23) Failure writing output to destination' >&2; exit 23;; esac`
	}
	bin := t.TempDir()
	// --retry and its value are left out: a server that is down is not
	// waited for.
	script := `#!/bin/sh
n=$#
while [ $n -gt 0 ]; do
  a=$1; shift; n=$((n-1))
  case $a in
    https://releases.herdr.dev/*) a=` + to + `/${a#https://releases.herdr.dev/} ;;
    https://herdr.dev/*) a=` + to + `/${a#https://herdr.dev/} ;;
    https://*) echo "refused $a" >&2; exit 9 ;;
    --retry) shift; n=$((n-1)); continue ;;
  esac
  set -- "$@" "$a"
done
` + full + `
exec ` + curl + ` --noproxy '*' "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin:/usr/sbin:/sbin")
	t.Setenv("TMPDIR", t.TempDir())
	// Neither may reach the script.
	t.Setenv("HERDR_INSTALL_DIR", filepath.Join(bin, "elsewhere"))
	t.Setenv("HERDR_RELEASES_URL", "http://127.0.0.1:1")

	tc := newTestCLI(t, "linux")
	tc.backendHost = &backendHost{}
	tc.run = homeRunner{tc.runner}
	return tc
}

func TestBackendInstallRunsTheCarriedScript(t *testing.T) {
	for mux, want := range map[string]string{"hc": "0.1.23", "herdr": "0.9.5"} {
		t.Run(mux, func(t *testing.T) {
			r := &releases{generation: hcGeneration, protocol: herdrProtocol, hcVersion: "0.1.23"}
			tc := newInstallCLI(t, r)
			if err := tc.dispatch("backend", []string{"install", mux, "--yes", "--json"}); err != nil {
				t.Fatalf("%v\n%s", err, tc.stderr.String())
			}
			var res backendResult
			if err := json.Unmarshal(tc.stdout.Bytes(), &res); err != nil || !res.OK || res.Already || res.Version != want {
				t.Fatalf("result %v: %s", err, tc.stdout.String())
			}
			if mux == "hc" && !slices.Contains(r.hits, "/core/0.1.23/manifest.json") {
				t.Errorf("the checked version was not pinned: %q", r.hits)
			}
			if err := tc.preflight(mux); err != nil {
				t.Errorf("start does not take it: %v", err)
			}
			if log := string(mustRead(t, tc.serverLog())); !strings.Contains(log, `audit: backend_install backend="`+mux+`" version="`+want+`"`) {
				t.Errorf("audit: %q", log)
			}
			// Again: nothing is fetched.
			r.hits = nil
			tc.stdout.Reset()
			if err := tc.dispatch("backend", []string{"install", mux, "--json"}); err != nil || !strings.Contains(tc.stdout.String(), `"already": true`) || len(r.hits) != 0 {
				t.Errorf("again: %v %s %q", err, tc.stdout.String(), r.hits)
			}
			if cfg, err := tc.loadConfig(); cfg != nil || err != nil {
				t.Errorf("an install saved options: %+v %v", cfg, err)
			}
		})
	}
}

func TestBackendInstallFails(t *testing.T) {
	with := func(f func(*releases)) *releases {
		r := &releases{generation: hcGeneration, protocol: herdrProtocol, hcVersion: "0.1.23"}
		f(r)
		return r
	}
	cases := []struct {
		name string
		mux  string
		r    *releases
		code int
		say  string
		// asked: the script asked for the archive.
		asked bool
	}{
		{"hc, damaged", "hc", with(func(r *releases) { r.badSum = true }), backendDownload, "checksum mismatch", true},
		{"herdr, damaged", "herdr", with(func(r *releases) { r.badSum = true }), backendDownload, "checksum did not match", true},
		{"hc, another generation", "hc", with(func(r *releases) { r.generation++ }), backendIncompatible, "termote update", false},
		{"herdr, another protocol", "herdr", with(func(r *releases) { r.protocol++ }), backendIncompatible, "termote update", false},
		{"hc, below the minimum", "hc", with(func(r *releases) { r.hcVersion = "0.1.2" }), backendIncompatible, "older", false},
		{"hc, no network", "hc", with(func(r *releases) { r.down = true }), backendDownload, "cannot reach", false},
		{"herdr, no network", "herdr", with(func(r *releases) { r.down = true }), backendDownload, "can't reach", false},
		{"hc, no space", "hc", with(func(r *releases) { r.noSpace = true }), backendFailed, "not installed", false},
		{"herdr, no space", "herdr", with(func(r *releases) { r.noSpace = true }), backendFailed, "not installed", false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			tc := newInstallCLI(t, tt.r)
			err := tc.dispatch("backend", []string{"install", tt.mux, "--yes"})
			if exitCode(err) != tt.code || !strings.Contains(err.Error(), tt.say) {
				t.Fatalf("status %d: %v\n%s", exitCode(err), err, tc.stdout.String())
			}
			asked := slices.ContainsFunc(tt.r.hits, func(h string) bool {
				return h == "/herdr" || strings.HasPrefix(h, "/core/hc.tar.gz")
			})
			if asked != tt.asked {
				t.Errorf("asked for %q", tt.r.hits)
			}
			if err := tc.preflight(tt.mux); err == nil {
				t.Error("start takes what is left")
			}
		})
	}
	// The release's own description cannot be read.
	tc := newInstallCLI(t, with(func(*releases) {}))
	muxHcManifestURL = "http://127.0.0.1:1/core/latest.json"
	if err := tc.dispatch("backend", []string{"install", "hc", "--yes"}); exitCode(err) != backendDownload {
		t.Errorf("no manifest: %v", err)
	}
}

// An installer that does not end is ended with all it started, and leaves
// nothing start would take; the next try works.
func TestBackendInstallThatHangs(t *testing.T) {
	orig := backendTimeLimits
	t.Cleanup(func() { backendTimeLimits = orig })
	for _, at := range []string{"the download", "putting it in place"} {
		t.Run(at, func(t *testing.T) {
			backendTimeLimits = map[string]time.Duration{"hc": 3 * time.Second}
			r := &releases{generation: hcGeneration, protocol: herdrProtocol, hcVersion: "0.1.23", gone: make(chan struct{}), over: make(chan struct{})}
			tc := newInstallCLI(t, r)
			t.Cleanup(func() { close(r.over) })
			bin, _, _ := strings.Cut(os.Getenv("PATH"), ":")
			ln, pid := filepath.Join(bin, "ln"), filepath.Join(bin, "pid")
			if at == "the download" {
				r.hang = true
			} else if err := os.WriteFile(ln, []byte("#!/bin/sh\nsleep 40 &\necho $! > '"+pid+"'\nwait\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- tc.dispatch("backend", []string{"install", "hc", "--yes", "--json"}) }()
			select {
			case err := <-done:
				if exitCode(err) != backendDownload || !strings.Contains(tc.stdout.String(), `"code": "download"`) {
					t.Fatalf("%v %s", err, tc.stdout.String())
				}
			case <-time.After(20 * time.Second):
				t.Fatal("it still runs")
			}
			if r.hang {
				select {
				case <-r.gone:
				case <-time.After(5 * time.Second):
					t.Error("curl still runs")
				}
			} else if p := strings.TrimSpace(string(mustRead(t, pid))); setupProcAlive(t, p) {
				t.Error("what the installer started still runs")
			}
			if left, _ := os.ReadDir(filepath.Join(tc.home, ".local", "bin")); len(left) != 0 {
				t.Errorf("left %v", left)
			}
			if left, _ := os.ReadDir(os.Getenv("TMPDIR")); len(left) != 0 {
				t.Errorf("left %v in the temporary folder", left)
			}
			if b := tc.backendState("hc"); b.Installed || b.Usable {
				t.Errorf("start takes what is left: %+v", b)
			}
			r.hang = false
			os.Remove(ln)
			backendTimeLimits = orig
			tc.stdout.Reset()
			if err := tc.dispatch("backend", []string{"install", "hc", "--yes"}); err != nil {
				t.Fatalf("again: %v", err)
			}
		})
	}
}

// The question names what a yes does; anything else installs nothing.
func TestBackendInstallAsks(t *testing.T) {
	tc := newInstallCLI(t, &releases{generation: hcGeneration, protocol: herdrProtocol, hcVersion: "0.1.23"})
	tc.interactive = true
	tc.in = bufio.NewReader(strings.NewReader("\n"))
	err := tc.dispatch("backend", []string{"install", "hc"})
	if exitCode(err) != backendRefused || fileExists(filepath.Join(tc.home, ".local", "bin", "herdr-core")) {
		t.Fatalf("Enter: %v", err)
	}
	for _, want := range []string{"0.1.23", "https://releases.herdr.dev", "SHA-256", "early version", "not signed", "linger", "[y/N]"} {
		if !strings.Contains(tc.stdout.String(), want) {
			t.Errorf("the question lacks %q: %s", want, tc.stdout.String())
		}
	}
	tc.in = bufio.NewReader(strings.NewReader("y\n"))
	if err := tc.dispatch("backend", []string{"install", "hc"}); err != nil {
		t.Fatalf("yes: %v", err)
	}
	if !strings.Contains(tc.stdout.String(), "termote start --mux hc") {
		t.Errorf("no next step: %s", tc.stdout.String())
	}
}
