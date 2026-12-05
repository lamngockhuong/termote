package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A manifest is read with no cookie and no credential, within the size cap.
func TestMuxHTTPGet(t *testing.T) {
	var seen *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte(`{"version":"0.9.6","protocol":22}`))
		case "/short":
			// The body ends before its stated length.
			w.Header().Set("Content-Length", "100")
			w.Write([]byte("{"))
		case "/big":
			w.Write([]byte(strings.Repeat("x", muxLatestMaxBody+1)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	b, err := muxHTTPGet(context.Background(), srv.Client(), srv.URL+"/ok", "2.40.0")
	if err != nil || !strings.Contains(string(b), "0.9.6") {
		t.Fatalf("= %q %v", b, err)
	}
	if seen.Header.Get("Cookie") != "" || seen.Header.Get("Authorization") != "" || seen.Header.Get("User-Agent") != "termote/2.40.0" {
		t.Errorf("headers = %v", seen.Header)
	}
	if _, err := muxHTTPGet(context.Background(), srv.Client(), srv.URL+"/big", "x"); err == nil {
		t.Error("an answer past the cap was read")
	}
	if _, err := muxHTTPGet(context.Background(), srv.Client(), srv.URL+"/short", "x"); err == nil {
		t.Error("a cut answer was read")
	}
	if _, err := muxHTTPGet(context.Background(), srv.Client(), srv.URL+"/missing", "x"); err == nil {
		t.Error("a 404 was read")
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	if _, err := muxHTTPGet(context.Background(), srv.Client(), closed.URL, "x"); err == nil {
		t.Error("no server answered, and no error")
	}
	if _, err := muxHTTPGet(context.Background(), srv.Client(), "://bad", "x"); err == nil {
		t.Error("a bad URL was asked")
	}
	src := newMuxLatestSource("2.40.0")
	if src.brew == nil || src.now == nil || src.cache == nil {
		t.Error("newMuxLatestSource leaves a field empty")
	}
	if b, err := src.get(context.Background(), srv.URL+"/ok"); err != nil || seen.Header.Get("User-Agent") != "termote/2.40.0" || len(b) == 0 {
		t.Errorf("source get = %q %v", b, err)
	}
}

// A redirect stays on HTTPS, a few hops at most.
func TestMuxHTTPSRedirect(t *testing.T) {
	to := func(u string) *http.Request {
		r, _ := http.NewRequest("GET", u, nil)
		return r
	}
	if err := muxHTTPSRedirect(to("https://example.com/x"), nil); err != nil {
		t.Errorf("https = %v", err)
	}
	if muxHTTPSRedirect(to("http://example.com/x"), nil) == nil {
		t.Error("followed a redirect to http")
	}
	if muxHTTPSRedirect(to("https://example.com/x"), make([]*http.Request, 5)) == nil {
		t.Error("followed a sixth redirect")
	}
}

// A release's version is three numbers and a short pre-release part.
func TestMuxReleaseVersion(t *testing.T) {
	for v, want := range map[string]bool{
		"0.1.23": true, "0.45.0-rc.1": true, "1.2": false, "+1.2.3": false,
		"0.1.23-$(id)": false, "0.1.23-a b": false, "0.1.23-" + strings.Repeat("a", 33): false, "": false,
	} {
		if muxReleaseVersion(v) != want {
			t.Errorf("%q = %v", v, !want)
		}
	}
}

func TestParseBrewOutdated(t *testing.T) {
	for _, c := range []struct {
		in      string
		version string
		pinned  bool
		err     bool
	}{
		{`{"formulae":[{"name":"tmux","current_version":"3.6b"}]}`, "3.6b", false, false},
		{`{"formulae":[{"name":"herdr","current_version":"0.9.6_1","pinned":true}]}`, "0.9.6", true, false},
		{`{"formulae":[{"name":"other","current_version":"1.0"}]}`, "", false, false},
		{`{"formulae":[],"casks":[]}`, "", false, false},
		{`{"formulae":[{"name":"tmux","current_version":"$(id)"}]}`, "", false, true},
		{`not json`, "", false, true},
	} {
		formula := "tmux"
		if strings.Contains(c.in, "herdr") {
			formula = "herdr"
		}
		l, err := parseBrewOutdated([]byte(c.in), formula)
		if l.Version != c.version || l.Pinned != c.pinned || (err != nil) != c.err {
			t.Errorf("%s = %+v %v", c.in, l, err)
		}
	}
}

// A read is kept an hour, a failure ten minutes; fresh reads again.
func TestMuxLatestCache(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	n, fail := 0, false
	src := &muxLatestSource{now: func() time.Time { return now }, cache: map[string]muxLatestEntry{},
		get: func(context.Context, string) ([]byte, error) {
			n++
			if fail {
				return nil, errors.New("offline")
			}
			return []byte(`{"version":"0.1.23","generation":1}`), nil
		}}
	in := muxInstall{Kind: muxKindHcSelf}
	read := func(fresh bool) (muxLatest, error) { return src.latest(context.Background(), "hc", in, fresh) }
	if l, err := read(false); err != nil || l.Version != "0.1.23" || l.Generation != 1 || n != 1 {
		t.Fatalf("= %+v %v (%d reads)", l, err, n)
	}
	now = now.Add(59 * time.Minute)
	read(false)
	if n != 1 {
		t.Errorf("read again within the hour: %d", n)
	}
	read(true)
	if n != 2 {
		t.Errorf("fresh did not read: %d", n)
	}
	fail = true
	now = now.Add(time.Hour + time.Second)
	if _, err := read(false); err == nil || n != 3 {
		t.Fatalf("failure = %v (%d)", err, n)
	}
	now = now.Add(9 * time.Minute)
	if _, err := read(false); err == nil || n != 3 {
		t.Errorf("a failure was not kept: %v (%d)", err, n)
	}
	now = now.Add(2 * time.Minute)
	fail = false
	if l, err := read(false); err != nil || l.Version != "0.1.23" || n != 4 {
		t.Errorf("after ten minutes = %+v %v (%d)", l, err, n)
	}
	// A read the asking page gave up on still completes, and is kept.
	gone, cancelGone := context.WithCancel(context.Background())
	cancelGone()
	src.get = func(ctx context.Context, _ string) ([]byte, error) {
		n++
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return []byte(`{"version":"0.1.24","generation":1}`), nil
	}
	if l, err := src.latest(gone, "hc", in, true); err != nil || l.Version != "0.1.24" {
		t.Errorf("cancelled page = %+v %v", l, err)
	}
	// No source for a distro's package.
	if _, err := src.latest(context.Background(), "tmux", muxInstall{Kind: muxKindApt}, false); !errors.Is(err, errMuxNoSource) {
		t.Errorf("apt = %v", err)
	}
	if _, err := src.latest(context.Background(), "zellij", muxInstall{Kind: muxKindPacman}, false); !errors.Is(err, errMuxNoSource) {
		t.Errorf("a distro's Zellij = %v", err)
	}
}

// brew outdated exits 1 when something is outdated: its JSON is read;
// a failure without output is an error. A script stands for brew.
func TestMuxBrewOutdated(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Homebrew on Windows")
	}
	dir := t.TempDir()
	brew := filepath.Join(dir, "brew")
	script := "#!/bin/sh\n" +
		`[ "$HOMEBREW_NO_AUTO_UPDATE" = 1 ] || exit 9` + "\n" +
		`[ "$1 $2 $3 $4" = "outdated --json=v2 --formula tmux" ] || exit 8` + "\n" +
		`case "$MODE" in outdated) echo '{"formulae":[{"name":"tmux","current_version":"3.6b"}]}'; exit 1;; current) echo '{"formulae":[]}';; *) exit 2;; esac` + "\n"
	if err := os.WriteFile(brew, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MODE", "outdated")
	b, err := muxBrewOutdated(context.Background(), brew, "tmux")
	if l, perr := parseBrewOutdated(b, "tmux"); err != nil || perr != nil || l.Version != "3.6b" {
		t.Errorf("outdated = %q %v %v", b, err, perr)
	}
	t.Setenv("MODE", "current")
	if b, err := muxBrewOutdated(context.Background(), brew, "tmux"); err != nil || !strings.Contains(string(b), `"formulae":[]`) {
		t.Errorf("current = %q %v", b, err)
	}
	t.Setenv("MODE", "broken")
	if _, err := muxBrewOutdated(context.Background(), brew, "tmux"); err == nil {
		t.Error("a failure without output read as an answer")
	}
	// The source runs it with Homebrew's prefix.
	src := &muxLatestSource{brew: muxBrewOutdated, now: time.Now, cache: map[string]muxLatestEntry{}}
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(brew, filepath.Join(dir, "bin", "brew")); err != nil {
		t.Fatal(err)
	}
	if _, err := src.latest(context.Background(), "tmux", muxInstall{Kind: muxKindHomebrew, Prefix: dir, Package: "tmux"}, false); err == nil {
		t.Error("broken brew read")
	}
}

func TestCappedWriter(t *testing.T) {
	var b strings.Builder
	w := &cappedWriter{w: &b, n: 4}
	if n, err := w.Write([]byte("abc")); n != 3 || err != nil {
		t.Fatal(n, err)
	}
	if n, _ := w.Write([]byte("defg")); n != 4 || b.String() != "abcd" {
		t.Errorf("= %q", b.String())
	}
	w.Write([]byte("h"))
	if b.String() != "abcd" {
		t.Errorf("past the cap = %q", b.String())
	}
}
