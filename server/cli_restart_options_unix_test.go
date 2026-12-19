//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// restart with options of start saves them after start's checks and starts
// the registered service again without registering it (its PATH stays the
// one start gave it); the backend it runs is not looked up in this caller's
// PATH (herdr is not on it).
func TestRestartWithOptions(t *testing.T) {
	tc, _ := socketCLI(t)
	port, next := freePort(t), freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "herdr", HerdrAllowNoAuth: true, AllowHosts: []string{"a.lan"}})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{noInstallService{svc, t}}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })

	args := []string{"restart", "--port=" + strconv.Itoa(next), "--allow-host=b.lan", "--remove-host=a.lan", "--user=bob"}
	if code := tc.main(args); code != 0 {
		t.Fatalf("code %d\n%s%s", code, tc.stdout.String(), tc.stderr.String())
	}
	cfg, _ := tc.loadConfig()
	if cfg.Port != next || cfg.Mux != "herdr" || !cfg.HerdrAllowNoAuth || !verifyPassword(cfg.PasswordHash, "pw") || cfg.User != "bob" || !slices.Equal(cfg.AllowHosts, []string{"b.lan"}) {
		t.Fatalf("saved %+v", cfg)
	}
	if !strings.Contains(tc.stdout.String(), "Termote restarted") || !strings.Contains(tc.stdout.String(), "127.0.0.1:"+strconv.Itoa(next)) {
		t.Errorf("output:\n%s", tc.stdout.String())
	}
	// --fresh sets a new password the same way, without printing it to a
	// caller that is not a terminal.
	tc.stdout.Reset()
	if code := tc.main([]string{"restart", "--fresh"}); code != 0 {
		t.Fatalf("--fresh: code %d\n%s%s", code, tc.stdout.String(), tc.stderr.String())
	}
	cfg, _ = tc.loadConfig()
	if !validPasswordHash(cfg.PasswordHash) || verifyPassword(cfg.PasswordHash, "pw") || strings.Contains(tc.stdout.String(), "TERMOTE CREDENTIALS") ||
		!strings.Contains(tc.stdout.String(), "not shown since this command does not run in a terminal") || strings.Contains(tc.stdout.String(), "show-password") {
		t.Fatalf("--fresh: hash %q, output:\n%s", cfg.PasswordHash, tc.stdout.String())
	}
	// Each restart left one audit line naming the options it changed, never
	// a value: not the username, the host or either password.
	logged, _ := os.ReadFile(tc.serverLog())
	for _, want := range []string{
		`audit: start_options command="restart" changed="port,user,allow-host,remove-host" devicesSignedOut="true" by="cli"`,
		`audit: start_options command="restart" changed="fresh" devicesSignedOut="true" by="cli"`,
	} {
		if !strings.Contains(string(logged), want) {
			t.Errorf("server log lacks %s:\n%s", want, logged)
		}
	}
	for _, secret := range []string{"pw", cfg.PasswordHash, "bob", "b.lan"} {
		if strings.Contains(string(logged), secret) {
			t.Errorf("server log holds %q", secret)
		}
	}
	if got := strings.Join(svc.calls, ","); got != "start web,stop,start web,stop,start web" {
		t.Errorf("service calls: %s", got)
	}
}

// restart refuses what start would refuse, before the server stops.
func TestRestartWithOptionsRefusals(t *testing.T) {
	tc, _ := socketCLI(t)
	port := freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "tmux"})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{noInstallService{svc, t}}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"restart", "--mux=zellij"}, "zellij not found"},
		{[]string{"restart", "--port=0", "--lan", "--web=false"}, "--lan=false"},
		{[]string{"restart", "--no-auth", "--cloudflare=t.example.com"}, "--cloudflare"},
		{[]string{"restart", "--user=a b"}, "invalid --user"},
		{[]string{"restart", "extra"}, "restart takes no arguments"},
	} {
		tc.stderr.Reset()
		if code := tc.main(c.args); code == 0 || !strings.Contains(tc.stderr.String(), c.want) {
			t.Errorf("%v: code %d stderr %q", c.args, code, tc.stderr.String())
		}
	}
	if cfg, _ := tc.loadConfig(); cfg.Port != port || cfg.Mux != "tmux" || cfg.LAN || cfg.NoAuth {
		t.Errorf("config changed by a refused restart: %+v", cfg)
	}
	if got := strings.Join(svc.calls, ","); got != "start web" {
		t.Errorf("service touched: %s", got)
	}
}

// Without a registered service, restart with options refuses as restart
// does: start registers it.
func TestRestartWithOptionsNotSetUp(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.saveConfig(savedConfig{Port: freePort(t), PasswordHash: testHash("pw"), Mux: "tmux"})
	tc.testSupervisors = []supervisor{&stoppedService{}}
	if code := tc.main([]string{"restart", "--lan"}); code != 1 || !strings.Contains(tc.stderr.String(), "not set up yet") {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	if cfg, _ := tc.loadConfig(); cfg.LAN {
		t.Fatal("saved without a service")
	}
}

// stoppedService is a supervisor with nothing registered.
type stoppedService struct{ modeService }

func (stoppedService) Installed() bool { return false }

// restart under launchd, as the desktop app runs it: bootout returns while
// launchd still has the job (serve closed its port and is cleaning up), so
// a kickstart then fails with exit 37 and left the service unloaded. Both
// restart paths wait for the job to go and load it again.
func TestRestartUnderLaunchdWhileBootingOut(t *testing.T) {
	tc, _ := socketCLI(t)
	tc.runner.paths["launchctl"] = true
	port, next := freePort(t), freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "herdr", HerdrAllowNoAuth: true})
	l := &launchdSupervisor{c: tc.cli}
	// The registered binary exists: restart refuses one that is gone.
	if err := os.MkdirAll(filepath.Dir(tc.exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tc.exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := l.Install(tc.exe, tc.serviceEnv()); err != nil {
		t.Fatal(err)
	}
	tc.testSupervisors = []supervisor{l}
	poll := launchdUnloadPoll
	launchdUnloadPoll = 5 * time.Millisecond
	t.Cleanup(func() { launchdUnloadPoll = poll })
	svc := &modeService{c: tc.cli}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	for _, args := range [][]string{{"restart"}, {"restart", "--port=" + strconv.Itoa(next)}} {
		launchdJob(tc, l, true, 5, svc.Start, svc.Stop)
		tc.runner.calls = nil
		if code := tc.main(args); code != 0 {
			t.Fatalf("%v: code %d\n%s%s\ncalls %v", args, code, tc.stdout.String(), tc.stderr.String(), tc.runner.calls)
		}
		if tc.runner.called("launchctl kickstart") || !tc.runner.called("launchctl bootstrap") || !l.loaded() {
			t.Fatalf("%v: calls %v", args, tc.runner.calls)
		}
	}
	if cfg, _ := tc.loadConfig(); cfg.Port != next {
		t.Fatalf("saved port %d", cfg.Port)
	}
}

// restart, with or without options of start (and so start, which reports the
// same way), warns while the saved container still runs with the native
// server's password, never naming it.
func TestRestartWarnsSharedContainerPassword(t *testing.T) {
	for _, args := range [][]string{{"restart"}, {"restart", "--allow-host=b.lan"}} {
		tc, _ := socketCLI(t)
		port := freePort(t)
		tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("native-secret-7f3a"), Mux: "herdr", HerdrAllowNoAuth: true, Container: &containerConfig{Port: freePort(t)}})
		svc := &modeService{c: tc.cli}
		tc.testSupervisors = []supervisor{noInstallService{svc, t}}
		if err := svc.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { svc.Stop() })
		if code := tc.main(args); code != 0 {
			t.Fatalf("%v: code %d\n%s%s", args, code, tc.stdout.String(), tc.stderr.String())
		}
		out := tc.stdout.String() + tc.stderr.String()
		if !strings.Contains(out, "then change the native server's with 'termote start --fresh'") || strings.Contains(out, "native-secret-7f3a") {
			t.Errorf("%v: output:\n%s", args, out)
		}
	}
}
