//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// networkCLI is a CLI and a real server on its local socket following f.
func networkCLI(t *testing.T, f *fakeLAN, noAuth bool) (*testCLI, *lanMonitor) {
	t.Helper()
	tc, dir := socketCLI(t)
	m := testMonitor(t, f, noAuth)
	m.store.path = tc.lanNetworksFile()
	cfg := testConfig(t)
	if noAuth {
		cfg.NoAuth, cfg.Pass = true, ""
	}
	cfg.LANMonitor = m
	port, _ := startSettingsServer(t, dir, cfg)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("secret"), NoAuth: noAuth, LAN: true})
	return tc, m
}

// run runs termote network args and returns what it printed.
func (tc *testCLI) network(t *testing.T, code int, args ...string) string {
	t.Helper()
	tc.stdout.Reset()
	tc.stderr.Reset()
	if got := tc.main(append([]string{"network"}, args...)); got != code {
		t.Fatalf("network %v: code %d\n%s%s", args, got, tc.stdout, tc.stderr)
	}
	return tc.stdout.String() + tc.stderr.String()
}

func wantText(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in:\n%s", w, got)
		}
	}
	if strings.Contains(got, testMACHome) || strings.Contains(got, testMACOther) {
		t.Errorf("a MAC in:\n%s", got)
	}
}

// The whole command, with sign-in and without: a machine without a screen is
// opened again over SSH.
func TestNetworkCommand(t *testing.T) {
	for _, noAuth := range []bool{false, true} {
		f := homeLAN()
		tc, m := networkCLI(t, f, noAuth)
		wantText(t, tc.network(t, 0), "not trusted", "192.0.2.0/24 (not trusted)", "Blocking: off", "Trusted networks: none", "termote network trust")
		wantText(t, tc.network(t, 0, "block", "on"), "Blocking is on", "no other machine is served now")
		// The id shown stands for that network only: not for one the machine
		// moved to since.
		id := m.ref(notHere).ID
		wantText(t, tc.network(t, 0), "Trust it with: termote network trust "+id)
		f.strange()
		m.mustRefresh(t)
		wantText(t, tc.network(t, 1, "trust", id), "changed meanwhile")
		if n := len(m.status().saved.Networks); n != 0 {
			t.Fatalf("%d networks trusted", n)
		}
		f.home()
		m.mustRefresh(t)
		const served = "Only machines in 192.0.2.0/24 can connect over the LAN"
		wantText(t, tc.network(t, 0, "trust", id), "Trusted: 192.0.2.0/24", served)
		wantText(t, tc.network(t, 0, "trust"), "trusted already", served)
		wantText(t, tc.network(t, 0, "status"), "on a trusted network", "in use", "Blocking: on", served)
		var v lanNetworkView
		if err := json.Unmarshal([]byte(tc.network(t, 0, "status", "--json")), &v); err != nil || v.State != "trusted" || !v.Block || len(v.Networks) != 1 {
			t.Fatalf("json: %+v %v", v, err)
		}
		wantText(t, tc.network(t, 0, "block", "on"), "Blocking is on", served)
		wantText(t, tc.network(t, 0, "block", "off"), "Blocking is off")
		// Other subnets are served then: nothing is said of this one.
		for _, args := range [][]string{{"status"}, {"trust"}} {
			if got := tc.network(t, 0, args...); strings.Contains(got, "Only machines in") {
				t.Errorf("network %v with blocking off:\n%s", args, got)
			}
		}
		wantText(t, tc.network(t, 0, "forget", v.Networks[0].ID), "Forgotten")
		wantText(t, tc.network(t, 1, "forget", v.Networks[0].ID), "no trusted network has this id")

		tc.stdout.Reset()
		tc.cmdStatus(nil)
		wantText(t, tc.stdout.String(), "Network: on a network that is not trusted; other machines can connect")
		m.setBlock(true)
		tc.stdout.Reset()
		tc.cmdStatus(nil)
		wantText(t, tc.stdout.String(), "other machines are refused")

		f.set(func() {
			f.list = append(f.list, testLink(4, "vpn0", "203.0.113.5/32", ""))
			f.noTable = true
			f.macs["eth0"] = ""
		})
		m.reader.mu.Lock()
		m.reader.seen = map[lanLink]lanSeen{}
		m.reader.mu.Unlock()
		m.mustRefresh(t)
		wantText(t, tc.network(t, 0), "cannot be identified", "203.0.113.5/32 (not identified, on vpn0)")
		wantText(t, tc.network(t, 1, "trust"), "cannot be identified")
		f.set(func() { f.list = nil })
		m.mustRefresh(t)
		m.mustRefresh(t)
		wantText(t, tc.network(t, 1, "trust"), "on no network")

		// A damaged file is named with what repairs it, and repaired.
		if err := os.WriteFile(tc.lanNetworksFile(), []byte("broken"), 0o600); err != nil {
			t.Fatal(err)
		}
		repair := []string{tc.lanNetworksFile(), "termote network block off", "blocking counts as on"}
		wantText(t, tc.network(t, 0), repair...)
		tc.stdout.Reset()
		tc.stderr.Reset()
		tc.cmdStatus(nil)
		wantText(t, tc.stdout.String()+tc.stderr.String(), repair...)
		tc.network(t, 0, "block", "off")
		if s, err := readLANFile(tc.lanNetworksFile()); err != nil || s.Block || len(corruptCopies(t, tc.lanNetworksFile())) != 1 {
			t.Errorf("repaired: %+v %v", s, err)
		}
	}
}

func TestNetworkCommandUnsupported(t *testing.T) {
	f := homeLAN()
	f.supported = false
	tc, m := networkCLI(t, f, false)
	wantText(t, tc.network(t, 0), "does not follow the network", "WSL 2")
	if err := changeLANFile(m.store.path, func(l *lanFile) error { l.Block = true; return nil }); err != nil {
		t.Fatal(err)
	}
	wantText(t, tc.network(t, 0), "no effect yet")
	wantText(t, tc.network(t, 0, "--json"), `"state": "unsupported"`, `"block": true`)
	wantText(t, tc.network(t, 1, "block", "on"), "WSL 2")
	if err := os.WriteFile(tc.lanNetworksFile(), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantText(t, tc.network(t, 0), "no effect yet", "cannot be used")
	tc.stderr.Reset()
	tc.stdout.Reset()
	tc.cmdStatus(nil)
	wantText(t, tc.stdout.String()+tc.stderr.String(), "no effect yet", "cannot be used")
	saved, _ := tc.loadConfig()
	saved.LAN = false
	tc.saveConfig(*saved)
	wantText(t, tc.network(t, 1, "trust"), "LAN access is off")
}

func TestNetworkCommandAnswers(t *testing.T) {
	tc, dir := socketCLI(t)
	port := freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("p"), LAN: true})
	wantText(t, tc.network(t, 1), "did not answer on its local socket")
	for i, c := range []struct {
		status int
		body   string
		args   []string
		want   string
	}{
		{404, `{"error":"not found"}`, nil, "termote update"},
		{200, `nope`, nil, "unexpected answer"},
		{500, `{"error":"broken","code":"network_save_failed"}`, []string{"block", "on"}, "HTTP 500"},
		{409, `{"code":"network_changed"}`, []string{"block", "on"}, "changed meanwhile"},
		{409, `{"code":"network_unidentified"}`, []string{"block", "on"}, "cannot be identified"},
		{200, `{"state":"checking"}`, []string{"trust"}, "still looking"},
		{200, `{"state":"checking"}`, nil, "being checked"},
		{200, `{"state":"unknown"}`, []string{"trust"}, "unexpected answer"},
	} {
		p := port + 1 + i
		tc.saveConfig(savedConfig{Port: p, PasswordHash: testHash("p"), LAN: true})
		serveSettingsAnswer(t, dir, p, c.status, c.body)
		code := 1
		if c.want == "being checked" {
			code = 0
		}
		wantText(t, tc.network(t, code, c.args...), c.want)
	}
	if _, err := tc.networkCall(port+100, http.MethodGet, "", nil, time.Second); err == nil {
		t.Error("answered with no server")
	}
	tc.stdout.Reset()
	tc.networkStatusLines(port + 100)
	if tc.stdout.Len() != 0 {
		t.Errorf("status without an answer: %s", tc.stdout)
	}
}

// Restarts that trust the network and those that do not, the desktop app's
// restore of the options it saved among them.
func TestRestartTrustsNetwork(t *testing.T) {
	restore := []string{"--web=true", "--lan=true", "--no-auth=false", "--mux=herdr", "--allow-herdr-no-auth=false", "--allow-hc-no-auth=false",
		"--user=admin", "--no-tailscale", "--no-cloudflare", "--no-proxy-client-header"}
	for name, c := range map[string]struct {
		in, out bool // stdin, stdout is a terminal
		args    []string
		want    bool
	}{
		"typed":                     {true, true, []string{"--lan"}, true},
		"typed, off":                {true, true, []string{"--lan=false"}, false},
		"a program":                 {false, false, []string{"--lan"}, false},
		"a script in a terminal":    {false, true, []string{"--lan"}, false},
		"its output read":           {true, false, []string{"--lan"}, false},
		"the desktop app restoring": {false, false, restore, false},
		"a program that says so":    {false, false, []string{"--lan", "--trust-network"}, true},
		"saved LAN, other option":   {true, true, []string{"--user=admin"}, false},
		"saved LAN, trusted":        {false, false, []string{"--trust-network"}, true},
	} {
		tc, _ := socketCLI(t)
		tc.lanSys = homeLAN().system
		tc.interactive, tc.outTTY = c.in, c.out
		port := freePort(t)
		tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "herdr", LAN: true})
		svc := &modeService{c: tc.cli}
		tc.testSupervisors = []supervisor{noInstallService{svc, t}}
		if err := svc.Start(); err != nil {
			t.Fatal(err)
		}
		if code := tc.main(append([]string{"restart", "--port=" + strconv.Itoa(port)}, c.args...)); code != 0 {
			t.Errorf("%s: code %d\n%s%s", name, code, tc.stdout, tc.stderr)
		}
		svc.Stop()
		if s, err := readLANFile(tc.lanNetworksFile()); err != nil || s.trusts(testHome) != c.want {
			t.Errorf("%s: trusted = %v, %v", name, s.trusts(testHome), err)
		}
	}
}
