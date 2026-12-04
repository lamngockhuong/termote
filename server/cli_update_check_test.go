package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readCheck runs `update --check --json` and reads its one object.
func readCheck(t *testing.T, tc *testCLI) updateCheck {
	t.Helper()
	tc.stdout.Reset()
	tc.stderr.Reset()
	if code := tc.main([]string{"update", "--check", "--json"}); code != 0 {
		t.Fatalf("code %d\n%s%s", code, tc.stdout.String(), tc.stderr.String())
	}
	out := tc.stdout.String()
	if strings.Count(out, "\n") != 1 {
		t.Fatalf("not one line: %q", out)
	}
	var ans updateCheck
	if err := json.Unmarshal([]byte(out), &ans); err != nil {
		t.Fatalf("%v: %q", err, out)
	}
	return ans
}

// The check names the newest release and the command, and changes nothing:
// no download, no switch, no restart.
func TestUpdateCheckChangesNothing(t *testing.T) {
	tc, _, svc := setupUpdate(t)
	got := readCheck(t, tc)
	want := updateCheck{Current: "1.0.0", Latest: "1.0.1", Install: "release", UpdateAvailable: true, Command: updateCommandRelease}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if tc.currentVersion() != "1.0.0" || fileExists(tc.versionBinary("1.0.1")) || len(svc.calls) != 0 {
		t.Fatalf("the check changed the install: current %q, calls %v", tc.currentVersion(), svc.calls)
	}

	tc.stdout.Reset()
	if code := tc.main([]string{"update", "--check"}); code != 0 ||
		tc.stdout.String() != "v1.0.1 is available (this install runs v1.0.0); update with: termote update\n" {
		t.Fatalf("text: %d %q", code, tc.stdout.String())
	}
}

// Each way the release list fails is a reason, never GitHub's own words, and
// still exit 0 with the answer.
func TestUpdateCheckReasons(t *testing.T) {
	tc, gh, _ := setupUpdate(t)

	gh.tags = []string{"v0.1.0", "v1.0.0-rc.2"}
	if got := readCheck(t, tc); got.Reason != "no_release" || got.Latest != "" || got.UpdateAvailable {
		t.Errorf("no release: %+v", got)
	}

	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"message":"API rate limit exceeded for 203.0.113.9"}`))
	}))
	t.Cleanup(limited.Close)
	tc.apiBase = limited.URL
	got := readCheck(t, tc)
	if got.Reason != "rate_limited" || strings.Contains(tc.stdout.String(), "203.0.113.9") {
		t.Errorf("rate limit: %+v %q", got, tc.stdout.String())
	}
	tc.stdout.Reset()
	if code := tc.main([]string{"update", "--check"}); code != 0 ||
		tc.stdout.String() != "Could not check for updates (rate limited); this install runs v1.0.0.\n" {
		t.Errorf("text: %d %q", code, tc.stdout.String())
	}

	tc.apiBase = "http://127.0.0.1:1"
	if got := readCheck(t, tc); got.Reason != "unreachable" || got.Command != updateCommandRelease {
		t.Errorf("unreachable: %+v", got)
	}
}

// The unpinned rules of update: never to an older release (a pre-release
// install goes back to the newest stable), never from a signed one to an
// unsigned one.
func TestUnpinnedRefusal(t *testing.T) {
	for _, c := range []struct{ current, latest, want string }{
		{"1.0.0", "1.0.1", ""},
		{"1.0.1", "1.0.1", ""},
		{"1.0.2", "1.0.1", "older_than_current"},
		{"1.1.0-rc.1", "1.0.9", ""},
		{"1.10.0", "1.9.0", "unsigned"},
		{"1.9.0", "1.8.0", "older_than_current"},
	} {
		if got, err := unpinnedRefusal(c.current, c.latest); got != c.want || (got == "") != (err == nil) {
			t.Errorf("%s -> %s: %q %v, want %q", c.current, c.latest, got, err, c.want)
		}
	}
}

func TestUpdateCheckOlderAndNewest(t *testing.T) {
	tc, gh, _ := setupUpdate(t)
	writeFile(t, tc.versionBinary("1.0.5"), "ELF 1.0.5")
	if err := tc.setPointer("current", "1.0.5"); err != nil {
		t.Fatal(err)
	}
	if got := readCheck(t, tc); got.Reason != "older_than_current" || got.UpdateAvailable || got.Current != "1.0.5" {
		t.Errorf("older: %+v", got)
	}
	tc.stdout.Reset()
	if tc.main([]string{"update", "--check"}); !strings.Contains(tc.stdout.String(), "(older than current)") {
		t.Errorf("text: %q", tc.stdout.String())
	}

	gh.tags = []string{"v1.0.5"}
	if got := readCheck(t, tc); got.Reason != "" || got.UpdateAvailable || got.Latest != "1.0.5" {
		t.Errorf("newest: %+v", got)
	}
	tc.stdout.Reset()
	if tc.main([]string{"update", "--check"}); tc.stdout.String() != "This install runs v1.0.5, the newest release is v1.0.5.\n" {
		t.Errorf("text: %q", tc.stdout.String())
	}
}

// A Homebrew install and a checkout are reported, not refused: brew's line
// for the one, no command for the other.
func TestUpdateCheckOtherInstalls(t *testing.T) {
	gh := &fakeReleases{tags: []string{"v9.9.9", "v10.0.0"}, assets: map[string][]byte{}}
	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)

	tc, _ := homebrewCLI(t)
	tc.version = "9.9.9"
	tc.http, tc.apiBase = srv.Client(), srv.URL
	want := updateCheck{Current: "9.9.9", Latest: "10.0.0", Install: "homebrew", UpdateAvailable: true, Command: updateCommandHomebrew}
	if got := readCheck(t, tc); got != want {
		t.Errorf("homebrew: %+v", got)
	}

	co := newTestCLI(t, "linux")
	co.http, co.apiBase = srv.Client(), srv.URL
	writeFile(t, filepath.Join(co.projectDir, "pwa", "package.json"), "{}")
	if got := readCheck(t, co); got.Install != "checkout" || got.Command != "" || !got.UpdateAvailable {
		t.Errorf("checkout: %+v", got)
	}
	co.stdout.Reset()
	if co.main([]string{"update", "--check"}); co.stdout.String() != "v10.0.0 is available (this install runs v1.0.0); this checkout install does not update itself.\n" {
		t.Errorf("text: %q", co.stdout.String())
	}
	// A dev build's version compares to nothing.
	co.version = "dev"
	if got := readCheck(t, co); got.UpdateAvailable || got.Latest != "10.0.0" || got.Reason != "" {
		t.Errorf("dev build: %+v", got)
	}
}

func TestUpdateCheckUsage(t *testing.T) {
	tc := newTestCLI(t, "linux")
	for _, args := range [][]string{
		{"update", "--json"},
		{"update", "--check", "--force"},
		{"update", "--check", "--version", "1.0.0"},
		{"update", "--check", "extra"},
	} {
		tc.stderr.Reset()
		if code := tc.main(args); code != 2 || !strings.Contains(tc.stderr.String(), "update --check [--json]") {
			t.Errorf("%v: code %d %q", args, code, tc.stderr.String())
		}
	}
}

// A second update refuses while one holds the lock, before anything else;
// the lock goes with the update that took it.
func TestUpdateLock(t *testing.T) {
	tc, _, svc := setupUpdate(t)
	unlock, err := lockStateFile(filepath.Join(tc.dataDir(), updateLockName), 0)
	if err != nil {
		t.Fatal(err)
	}
	if code := tc.main([]string{"update"}); code != 1 || !strings.Contains(tc.stderr.String(), "an update is already running") {
		t.Fatalf("held: %d %q", code, tc.stderr.String())
	}
	if len(svc.calls) != 0 || tc.currentVersion() != "1.0.0" {
		t.Fatalf("changed under a held lock: %v", svc.calls)
	}
	// The check takes no lock.
	if got := readCheck(t, tc); !got.UpdateAvailable {
		t.Fatalf("check under the lock: %+v", got)
	}
	unlock()
	tc.stderr.Reset()
	if code := tc.main([]string{"update"}); code != 0 {
		t.Fatalf("after unlock: %d %s", code, tc.stderr.String())
	}
	if tc.currentVersion() != "1.0.1" {
		t.Fatalf("current = %q", tc.currentVersion())
	}
	// Released by the update: a new one takes it again.
	again, err := lockStateFile(filepath.Join(tc.dataDir(), updateLockName), 0)
	if err != nil {
		t.Fatalf("lock kept after update: %v", err)
	}
	again()
}

// The lock is a regular file in a dir update can make: anything else refuses.
func TestUpdateLockRefusals(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if err := os.MkdirAll(filepath.Join(tc.dataDir(), updateLockName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := tc.lockUpdate(); err == nil || !strings.Contains(err.Error(), "cannot take the update lock") {
		t.Errorf("a dir as the lock: %v", err)
	}
	blocked := newTestCLI(t, "linux")
	writeFile(t, filepath.Dir(blocked.dataDir()), "a file where the data dir's parent goes")
	if _, err := blocked.lockUpdate(); err == nil {
		t.Error("no data dir: locked")
	}
}
