//go:build !windows

package main

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// restart with options of start saves them after start's checks and starts
// the registered service again without registering it (its PATH stays the
// one start gave it); the backend it runs is not looked up in this caller's
// PATH (herdr is not on it).
func TestRestartWithOptions(t *testing.T) {
	tc, _ := socketCLI(t)
	port, next := freePort(t), freePort(t)
	tc.saveConfig(savedConfig{Port: port, Password: "pw", Mux: "herdr", HerdrAllowNoAuth: true, AllowHosts: []string{"a.lan"}})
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
	if cfg.Port != next || cfg.Mux != "herdr" || !cfg.HerdrAllowNoAuth || cfg.Password != "pw" || cfg.User != "bob" || !slices.Equal(cfg.AllowHosts, []string{"b.lan"}) {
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
	if cfg.Password == "pw" || cfg.Password == "" || strings.Contains(tc.stdout.String(), cfg.Password) || !strings.Contains(tc.stdout.String(), "show-password") {
		t.Fatalf("--fresh: password %q, output:\n%s", cfg.Password, tc.stdout.String())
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
	for _, secret := range []string{"pw", cfg.Password, "bob", "b.lan"} {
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
	tc.saveConfig(savedConfig{Port: port, Password: "pw", Mux: "tmux"})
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
	tc.saveConfig(savedConfig{Port: freePort(t), Password: "pw", Mux: "tmux"})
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
