package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// dryRun runs args and decodes the JSON answer.
func dryRun(t *testing.T, tc *testCLI, args ...string) dryRunResult {
	t.Helper()
	tc.stdout.Reset()
	tc.stderr.Reset()
	if code := tc.main(args); code != 0 {
		t.Fatalf("%v: code %d\n%s%s", args, code, tc.stdout.String(), tc.stderr.String())
	}
	var r dryRunResult
	if err := json.Unmarshal(tc.stdout.Bytes(), &r); err != nil {
		t.Fatalf("%v: not one JSON object: %v\n%s", args, err, tc.stdout.String())
	}
	return r
}

// start --dry-run --json reads what would run without a saved config, and
// writes nothing: no config, no secret, no service.
func TestStartDryRunWithoutConfig(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.procs = func() ([]procInfo, error) { t.Fatal("services touched"); return nil, nil }
	port := freePort(t)
	r := dryRun(t, tc, "start", "--dry-run", "--json", "--port", strconv.Itoa(port))
	if r.Command != "start" || r.HasSavedConfig || r.HasService || r.Mux != "tmux" || r.Port != port || !r.Web || r.User != "admin" ||
		r.DevicesWillSignOut || r.AllowHosts == nil || r.AllowPaths == nil || r.AllowLocalUsers == nil || r.Warnings == nil {
		t.Fatalf("dry run: %+v", r)
	}
	if fileExists(tc.configFile()) || fileExists(tc.secretFile()) || fileExists(tc.configDir()) {
		t.Fatal("dry run wrote the config")
	}
	if !slices.Equal(r.AvailableMuxes, []string{"tmux"}) {
		t.Fatalf("availableMuxes: %q", r.AvailableMuxes)
	}
	// The backend detection's note went aside, not into the answer.
	if strings.Contains(tc.stdout.String(), "Backend: tmux") {
		t.Fatalf("notes in the answer: %s", tc.stdout.String())
	}
}

// With a saved config and a running service, the dry run merges the given
// options, says whether the devices sign out, and never prints the password;
// the config stays byte for byte and the service is not touched.
func TestStartDryRunSavedConfig(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	port := freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("secret-pw-123"), Mux: "tmux", AllowHosts: []string{"a.lan"}, Cloudflare: "t.example.com", ProxyClientHeader: "CF-Connecting-IP"})
	before := mustRead(t, tc.configFile())
	svc := &fakeService{c: tc.cli, port: port}
	tc.testSupervisors = []supervisor{svc}

	r := dryRun(t, tc, "start", "--dry-run", "--json")
	if !r.HasSavedConfig || !r.HasService || r.Port != port || r.DevicesWillSignOut || r.Cloudflare != "t.example.com" ||
		r.ProxyClientHeader != "CF-Connecting-IP" || !slices.Equal(r.AllowHosts, []string{"a.lan"}) || len(r.Warnings) != 0 {
		t.Fatalf("saved: %+v", r)
	}
	for _, c := range []struct {
		args    []string
		signOut bool
	}{
		{[]string{"--user", "bob"}, true},
		{[]string{"--fresh"}, true},
		{[]string{"--user", "admin"}, false},
		{[]string{"--lan", "--allow-host", "b.lan", "--remove-host", "a.lan"}, false},
		// Without auth, nothing signs in: nothing to sign out.
		{[]string{"--user", "bob", "--no-auth", "--no-cloudflare"}, false},
	} {
		r := dryRun(t, tc, append([]string{"start", "--dry-run", "--json"}, c.args...)...)
		if r.DevicesWillSignOut != c.signOut {
			t.Errorf("%v: devicesWillSignOut %v", c.args, r.DevicesWillSignOut)
		}
		if strings.Contains(tc.stdout.String(), "secret-pw-123") || strings.Contains(strings.ToLower(tc.stdout.String()), "password") {
			t.Errorf("%v: the answer names the password: %s", c.args, tc.stdout.String())
		}
	}
	if r := dryRun(t, tc, "start", "--dry-run", "--json", "--lan", "--allow-host", "b.lan", "--remove-host", "a.lan"); !r.LAN || !slices.Equal(r.AllowHosts, []string{"b.lan"}) {
		t.Errorf("merged: %+v", r)
	}
	if !bytes.Equal(before, mustRead(t, tc.configFile())) {
		t.Fatal("the dry run changed the config")
	}
	if _, err := os.Stat(tc.serverLog()); !os.IsNotExist(err) {
		t.Fatalf("the dry run wrote the server log (an audit line): %v", err)
	}
	if len(svc.calls) != 0 {
		t.Fatalf("the dry run touched the service: %v", svc.calls)
	}
}

// A refusal exits as start would, with an [ERROR] line and nothing on
// stdout.
func TestStartDryRunRefusals(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"start", "--dry-run", "--json", "--port", "70000"}, 2, "invalid port"},
		{[]string{"start", "--dry-run", "--json", "--no-auth", "--cloudflare", "t.example.com"}, 2, "--cloudflare"},
		{[]string{"start", "--dry-run", "--json", "--mux", "zellij"}, 1, "zellij not found"},
		{[]string{"start", "--json"}, 2, "--json goes with --dry-run"},
		{[]string{"restart", "--dry-run", "--json"}, 1, "not set up yet"},
	} {
		tc := newTestCLI(t, "linux")
		tc.runner.paths["tmux"] = true
		if code := tc.main(c.args); code != c.code || !strings.Contains(tc.stderr.String(), "[ERROR]") || !strings.Contains(tc.stderr.String(), c.want) {
			t.Errorf("%v: code %d stderr %q", c.args, code, tc.stderr.String())
		}
		if tc.stdout.Len() != 0 {
			t.Errorf("%v: stdout %q", c.args, tc.stdout.String())
		}
	}
}

// restart --dry-run checks as restart would: the backend it already runs is
// not looked up in this caller's PATH, a new one is.
func TestRestartDryRun(t *testing.T) {
	tc := newTestCLI(t, "linux")
	port := freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "herdr"})
	tc.testSupervisors = []supervisor{&fakeService{c: tc.cli, port: port}}
	r := dryRun(t, tc, "restart", "--dry-run", "--json", "--port", "7799")
	// herdr is not in this caller's PATH: the list says so, the saved
	// backend is kept all the same.
	if r.Command != "restart" || r.Mux != "herdr" || r.Port != 7799 || !r.HasService || r.AvailableMuxes == nil || len(r.AvailableMuxes) != 0 {
		t.Fatalf("restart dry run: %+v", r)
	}
	tc.runner.paths["tmux"] = true
	if r := dryRun(t, tc, "restart", "--dry-run", "--json"); !slices.Equal(r.AvailableMuxes, []string{"tmux"}) {
		t.Fatalf("restart availableMuxes: %q", r.AvailableMuxes)
	}
	if code := tc.main([]string{"restart", "--dry-run", "--json", "--mux", "zellij"}); code != 1 || !strings.Contains(tc.stderr.String(), "zellij not found") {
		t.Fatalf("new backend not checked: code %d %q", code, tc.stderr.String())
	}
}

// Without --json, the dry run says it in words.
func TestStartDryRunText(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.saveConfig(savedConfig{Port: freePort(t), PasswordHash: testHash("pw"), Mux: "tmux"})
	if code := tc.main([]string{"start", "--dry-run", "--user", "bob"}); code != 0 {
		t.Fatalf("code %d %s", code, tc.stderr.String())
	}
	out := tc.stdout.String()
	if !strings.Contains(out, "nothing was changed") || !strings.Contains(out, "User: bob") || !strings.Contains(out, "pair again") ||
		!strings.Contains(out, "Backends available: tmux\n") {
		t.Fatalf("text: %s", out)
	}
}

// The dry run checks Tailscale but publishes nothing.
func TestStartDryRunTailscale(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.runner.paths["tailscale"] = true
	tc.runner.outputs["tailscale serve status --json"] = "{}"
	port := strconv.Itoa(freePort(t))
	r := dryRun(t, tc, "start", "--dry-run", "--json", "--port", port, "--tailscale", "box.ts.net")
	if r.Tailscale != "box.ts.net" {
		t.Fatalf("tailscale: %+v", r)
	}
	for _, call := range tc.runner.calls {
		if strings.HasPrefix(call, "tailscale serve --bg") {
			t.Fatalf("published by a dry run: %v", tc.runner.calls)
		}
	}
	delete(tc.runner.paths, "tailscale")
	if code := tc.main([]string{"start", "--dry-run", "--json", "--port", port, "--tailscale", "box.ts.net"}); code != 1 || !strings.Contains(tc.stderr.String(), "tailscale not found") {
		t.Fatalf("missing tailscale: code %d %q", code, tc.stderr.String())
	}
}

func TestWarnLines(t *testing.T) {
	got := warnLines("[INFO] a\n\x1b[33m[WARN]\x1b[0m Saved password cannot be decrypted\n[WARN] \nother\n")
	if !slices.Equal(got, []string{"Saved password cannot be decrypted"}) {
		t.Fatalf("warnLines: %q", got)
	}
	if got := warnLines(""); got == nil || len(got) != 0 {
		t.Fatalf("empty: %#v", got)
	}
}
