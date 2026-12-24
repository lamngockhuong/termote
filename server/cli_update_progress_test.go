package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// everyProgress reports each percentage, however fast the download.
func everyProgress(t *testing.T) {
	t.Helper()
	old := updateProgressGap
	updateProgressGap = 0
	t.Cleanup(func() { updateProgressGap = old })
}

// Not a terminal and not asked: update prints what it always did. That is
// what an app from before the progress lines gets, and any pipe or agent.
func TestUpdateProgressOnlyWhenAsked(t *testing.T) {
	everyProgress(t)
	for _, v := range []string{"", "0", "true"} {
		tc, _, _ := setupUpdate(t)
		tc.env[updateProgressEnv] = v
		if code := tc.main([]string{"update"}); code != 0 {
			t.Fatalf("code %d\n%s", code, tc.stderr.String())
		}
		out := tc.stdout.String()
		if strings.Contains(out, "termote-progress") || strings.ContainsAny(out, "%\r") {
			t.Fatalf("%q: %q", v, out)
		}
	}
}

// Asked for, the lines tell the bytes, end before the next step and change
// nothing else of the output or of the update.
func TestUpdateProgressLines(t *testing.T) {
	everyProgress(t)
	tc, gh, _ := setupUpdate(t)
	tc.env[updateProgressEnv] = "1"
	if code := tc.main([]string{"update"}); code != 0 || tc.currentVersion() != "1.0.1" {
		t.Fatalf("code %d\n%s", code, tc.stderr.String())
	}
	out := tc.stdout.String()
	n := strconv.Itoa(len(gh.assets["v1.0.1/"+tc.releaseAsset("1.0.1")]))
	first := strings.Index(out, updateProgressPrefix+"download 0 "+n+"\n")
	last := strings.Index(out, updateProgressPrefix+"download "+n+" "+n+"\n"+updateProgressPrefix+"end\n")
	verified := strings.Index(out, "predates signed releases")
	if first < 0 || last < first || verified < last {
		t.Fatalf("%d %d %d\n%s", first, last, verified, out)
	}
	if strings.Contains(out, "\r") {
		t.Fatalf("a terminal's line: %q", out)
	}
}

// On a terminal the percentage is one line redrawn in place, even where the
// environment asks for the lines.
func TestUpdateProgressTerminal(t *testing.T) {
	everyProgress(t)
	tc, _, _ := setupUpdate(t)
	tc.outTTY = true
	tc.env[updateProgressEnv] = "1"
	if code := tc.main([]string{"update"}); code != 0 {
		t.Fatalf("code %d\n%s", code, tc.stderr.String())
	}
	out := tc.stdout.String()
	if !regexp.MustCompile(`\.\.\.\n\r\[INFO\]   0%(\r\[INFO\] [ 0-9]{3}%)*\r\[INFO\] 100%\n\[`).MatchString(out) ||
		strings.Contains(out, "termote-progress") {
		t.Fatalf("%q", out)
	}
}

// A size not told, or over the cap, shows no percentage; a download that
// breaks off ends its progress and fails as before.
func TestDownloadProgressSizes(t *testing.T) {
	everyProgress(t)
	var handle http.HandlerFunc
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handle(w, r) }))
	defer srv.Close()
	get := func() (string, error) {
		tc := newTestCLI(t, "linux")
		tc.http = srv.Client()
		tc.env[updateProgressEnv] = "1"
		_, err := tc.download(srv.URL, filepath.Join(t.TempDir(), "a"))
		return tc.stdout.String(), err
	}
	handle = func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush() // chunked: no Content-Length
		io.WriteString(w, "abc")
	}
	if out, err := get(); err != nil || out != "" {
		t.Fatalf("no size: %q %v", out, err)
	}
	handle = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "10")
		io.WriteString(w, "abcde")
	}
	if out, err := get(); err == nil || !strings.HasPrefix(out, updateProgressPrefix+"download 0 10\n") || !strings.HasSuffix(out, updateProgressPrefix+"end\n") {
		t.Fatalf("broken off: %q %v", out, err)
	}
	old := maxDownloadBytes
	maxDownloadBytes = 4
	defer func() { maxDownloadBytes = old }()
	handle = func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "abcde") }
	if out, err := get(); !errors.Is(err, errTooLarge) || out != "" {
		t.Fatalf("over the cap: %q %v", out, err)
	}
}

// One report per percentage, updateProgressGap apart, but the last at once.
func TestDownloadProgressThrottled(t *testing.T) {
	old := updateProgressGap
	updateProgressGap = time.Hour
	t.Cleanup(func() { updateProgressGap = old })
	var got []int64
	p := &downloadProgress{total: 1000, percent: -1, show: func(_, _, percent int64) { got = append(got, percent) }}
	p.report()
	write := func(n int) {
		if m, err := p.Write(make([]byte, n)); m != n || err != nil {
			t.Fatal(m, err)
		}
	}
	write(5) // the same percentage
	write(300)
	p.at = time.Now().Add(-2 * time.Hour)
	write(100)
	write(594)
	write(1)
	if len(got) != 3 || got[0] != 0 || got[1] != 40 || got[2] != 100 {
		t.Fatalf("%v", got)
	}
}

// The desktop app reads the lines with the same two constants.
func TestUpdateProgressMatchesDesktop(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "desktop", "internal", "core", "update_progress.go"))
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]string{"updateProgressEnv": updateProgressEnv, "updateProgressPrefix": updateProgressPrefix} {
		if !regexp.MustCompile(name + `\s+= ` + regexp.QuoteMeta(strconv.Quote(v)) + `\r?\n`).Match(b) {
			t.Errorf("the desktop app's %s is not %q", name, v)
		}
	}
}

// The server update restarts never gets the variable from a detached start,
// which copies the environment, and a pane never does.
func TestUpdateProgressEnvNotInherited(t *testing.T) {
	t.Setenv(updateProgressEnv, "1")
	left := func(env []string) bool {
		for _, kv := range env {
			if strings.HasPrefix(kv, updateProgressEnv+"=") {
				return true
			}
		}
		return false
	}
	if env := environ(nil); !left(env) || left(withoutTermoteEnv(env)) || left(terminalEnv()) {
		t.Fatal("reached a detached server or a pane")
	}
}
