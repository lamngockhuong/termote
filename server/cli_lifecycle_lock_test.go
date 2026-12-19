package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// start, stop and restart refuse while an update holds its lock, before
// they touch the service or the config; the lock goes with each of them.
func TestLifecycleRefusesDuringUpdate(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.saveConfig(savedConfig{Port: freePort(t), PasswordHash: testHash("p"), Mux: "tmux"})
	svc := &fakeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	if err := os.MkdirAll(tc.dataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockStateFile(filepath.Join(tc.dataDir(), updateLockName), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"start", "--web=false"}, {"stop"}, {"restart"}, {"restart", "--web=false"}} {
		tc.stderr.Reset()
		if code := tc.main(args); code != 1 || !strings.Contains(tc.stderr.String(), "an update is running") {
			t.Errorf("%v: code %d stderr %q", args, code, tc.stderr.String())
		}
	}
	if len(svc.calls) != 0 {
		t.Fatalf("service touched under the update lock: %v", svc.calls)
	}
	if cfg, _ := tc.loadConfig(); cfg.NoWeb {
		t.Fatal("config changed under the update lock")
	}
	unlock()

	// Released: stop takes the lock and gives it back.
	tc.stderr.Reset()
	if code := tc.main([]string{"stop"}); code != 0 {
		t.Fatalf("stop after unlock: %d %s", code, tc.stderr.String())
	}
	again, err := lockStateFile(filepath.Join(tc.dataDir(), updateLockName), 0)
	if err != nil {
		t.Fatalf("lock kept after stop: %v", err)
	}
	again()
}

// container up reads the config, pulls or builds, then saves it: it holds the
// lock for all of it, so serve's migration or a start in between cannot have
// its password hash written over.
func TestContainerUpRefusesDuringUpdate(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["docker"] = true
	if err := os.MkdirAll(tc.dataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockStateFile(filepath.Join(tc.dataDir(), updateLockName), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if code := tc.main([]string{"container", "up"}); code != 1 || !strings.Contains(tc.stderr.String(), "an update is running") {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	if tc.runner.called("docker") || fileExists(tc.configFile()) {
		t.Fatal("container up ran or saved under the update lock")
	}
}

// Without an install root (a checkout, Homebrew) no update can run: the
// lifecycle commands make nothing there.
func TestLifecycleLockWithoutInstallRoot(t *testing.T) {
	tc := newTestCLI(t, "linux")
	unlock, err := tc.holdLifecycleLock()
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if _, err := os.Stat(tc.dataDir()); !os.IsNotExist(err) {
		t.Fatalf("data dir made: %v", err)
	}
	// A lock that cannot be taken (a dir in its place) is an error, not a
	// silent pass.
	if err := os.MkdirAll(filepath.Join(tc.dataDir(), updateLockName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := tc.holdLifecycleLock(); err == nil || !strings.Contains(err.Error(), "cannot take the update lock") {
		t.Fatalf("a dir as the lock: %v", err)
	}
}

// --no-probe never asks Cloudflare; without it the probe runs. configured
// tells whether start saved options.
func TestStatusJSONNoProbe(t *testing.T) {
	n := stubCloudflareProbe(t, accessResult{State: accessOn})
	tc := newTestCLI(t, "linux")
	tc.main([]string{"status", "--json"})
	var r statusReport
	if err := json.Unmarshal(tc.stdout.Bytes(), &r); err != nil || r.Configured {
		t.Fatalf("no config: %+v %v", r, err)
	}
	tc.saveConfig(savedConfig{Port: freePort(t), Cloudflare: "t.example.com", PasswordHash: testHash("p")})
	tc.stdout.Reset()
	tc.main([]string{"status", "--json", "--no-probe"})
	r = statusReport{}
	if err := json.Unmarshal(tc.stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 0 || r.CloudflareAccess != "" || r.Cloudflare != "t.example.com" || !r.Configured {
		t.Fatalf("--no-probe: probes %d, report %+v", n.Load(), r)
	}
	tc.stdout.Reset()
	tc.main([]string{"status", "--json"})
	r = statusReport{}
	json.Unmarshal(tc.stdout.Bytes(), &r)
	if n.Load() != 1 || r.CloudflareAccess != string(accessOn) {
		t.Fatalf("probe: %d, report %+v", n.Load(), r)
	}
	// The text report too.
	tc.stdout.Reset()
	tc.main([]string{"status", "--no-probe"})
	if n.Load() != 1 || !strings.Contains(tc.stdout.String(), "Cloudflare: https://t.example.com") || strings.Contains(tc.stdout.String(), "Access:") {
		t.Fatalf("text --no-probe: probes %d\n%s", n.Load(), tc.stdout.String())
	}
}
