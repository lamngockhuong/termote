package main

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestNetworkUsage(t *testing.T) {
	tc := newTestCLI(t, "linux")
	for _, args := range [][]string{{"trust", "x"}, {"forget"}, {"forget", "home"}, {"block"}, {"block", "yes"}, {"status", "x"}, {"trust", "--json"}, {"nope"}, {"--nope"}} {
		if code := tc.main(append([]string{"network"}, args...)); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
	}
}

// Which command lines trust the network: --lan typed in a terminal, or
// --trust-network, and nothing a program passes.
func TestTrustNetworkNow(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.lanSys = homeLAN().system
	tc.trustNetworkNow("start")
	s, err := readLANFile(tc.lanNetworksFile())
	if err != nil || !s.trusts(testHome) || s.Block {
		t.Fatalf("%+v %v", s, err)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "trusted for LAN access (192.0.2.0/24)") || strings.Contains(out, testMACHome) {
		t.Errorf("output: %s", out)
	}
	logged := string(mustRead(t, tc.serverLog()))
	if !strings.Contains(logged, `audit: lan_network_trusted network="`+s.Networks[0].ID+`" command="start"`) || strings.Contains(logged, testMACHome) {
		t.Errorf("log: %s", logged)
	}
	if strings.Contains(tc.stdout.String(), "Only machines in") {
		t.Errorf("blocking is off: %s", tc.stdout)
	}
	// Trusted already: said again, not recorded again. With blocking on, so
	// is which machines can connect.
	if err := changeLANFile(tc.lanNetworksFile(), func(f *lanFile) error { f.Block = true; return nil }); err != nil {
		t.Fatal(err)
	}
	tc.trustNetworkNow("start")
	if out := tc.stdout.String(); !strings.Contains(out, "Only machines in 192.0.2.0/24 can connect over the LAN") {
		t.Errorf("blocking is on: %s", out)
	}
	if again := string(mustRead(t, tc.serverLog())); again != logged {
		t.Errorf("log: %s", again)
	}

	// Another network beside it, not identified, is said too.
	other := newTestCLI(t, "linux")
	both := homeLAN()
	both.list = append(both.list, testLink(3, "wlan0", "203.0.113.5/24", "203.0.113.1"))
	other.lanSys = both.system
	other.trustNetworkNow("start")
	if !strings.Contains(other.stdout.String(), "trusted for LAN access") || !strings.Contains(other.stderr.String()+other.stdout.String(), "on another network too") {
		t.Errorf("two networks: %s%s", other.stdout, other.stderr)
	}

	// What cannot be done only warns, or says nothing.
	for name, c := range map[string]struct {
		change func(*testCLI, *fakeLAN)
		warn   string
	}{
		"unsupported":  {func(_ *testCLI, f *fakeLAN) { f.supported = false }, ""},
		"offline":      {func(_ *testCLI, f *fakeLAN) { f.list = nil }, ""},
		"unidentified": {func(_ *testCLI, f *fakeLAN) { f.list[0].Gateway = testLink(1, "", "192.0.2.3/24", "").Gateway }, "could not be identified"},
		"unwritable":   {func(tc *testCLI, _ *fakeLAN) { writeFile(t, tc.configDir(), "a file") }, "Could not trust"},
	} {
		tc := newTestCLI(t, "linux")
		f := homeLAN()
		tc.lanSys = f.system
		c.change(tc, f)
		tc.trustNetworkNow("start")
		if got := tc.stderr.String() + tc.stdout.String(); (c.warn == "") != (got == "") || !strings.Contains(got, c.warn) {
			t.Errorf("%s: %q", name, got)
		}
		if fileExists(tc.lanNetworksFile()) {
			t.Errorf("%s: a file was written", name)
		}
	}
	if (&cli{}).lanSystem().links == nil {
		t.Error("no system by default")
	}
}

func TestTrustNetworkFlag(t *testing.T) {
	tc := newTestCLI(t, "linux")
	o, _, err := tc.parseStartArgs([]string{"--trust-network"})
	if err != nil || !o.trustNetwork {
		t.Fatalf("%+v %v", o, err)
	}
	base := startOptions{user: adminUser, mux: "tmux", trustNetwork: true}
	if err := tc.validateStart(&base); err == nil || !strings.Contains(err.Error(), "goes with --lan") {
		t.Errorf("without --lan: %v", err)
	}
	base.lan = true
	if err := tc.validateStart(&base); err != nil {
		t.Errorf("with --lan: %v", err)
	}
	if _, _, err := tc.parseContainerArgs([]string{"--trust-network"}); err == nil {
		t.Error("container up takes --trust-network")
	}
	tc.runner.paths["tmux"] = true
	tc.lanSys = func() lanSystem { t.Error("a dry run read the network"); return homeLAN().system() }
	tc.outTTY = true
	if r := dryRun(t, tc, "start", "--dry-run", "--json", "--lan", "--trust-network", "--port", strconv.Itoa(freePort(t))); !r.SupportsTrustNetwork || !r.LAN {
		t.Errorf("dry run: %+v", r)
	}
	if fileExists(tc.lanNetworksFile()) {
		t.Error("a dry run trusted the network")
	}
}

func TestLANGuardDowngrade(t *testing.T) {
	tc := newTestCLI(t, "linux")
	lan := &savedConfig{LAN: true}
	if err := tc.lanGuardDowngrade(lan, "2.51.0"); err != nil {
		t.Errorf("without blocking: %v", err)
	}
	if err := changeLANFile(tc.lanNetworksFile(), func(f *lanFile) error { f.Block = true; return nil }); err != nil {
		t.Fatal(err)
	}
	err := tc.lanGuardDowngrade(lan, "2.51.0")
	if err == nil || !strings.Contains(err.Error(), "termote network block off") || !strings.Contains(err.Error(), "termote restart --lan=false") {
		t.Errorf("with blocking: %v", err)
	}
	for _, c := range []struct {
		saved  *savedConfig
		target string
	}{{lan, firstLANGuardVersion}, {lan, "3.0.0"}, {&savedConfig{}, "1.0.0"}, {nil, "1.0.0"}} {
		if err := tc.lanGuardDowngrade(c.saved, c.target); err != nil {
			t.Errorf("%+v -> %s: %v", c.saved, c.target, err)
		}
	}
	// A damaged file counts as blocking on.
	if err := os.WriteFile(tc.lanNetworksFile(), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if tc.lanGuardDowngrade(lan, "2.51.0") == nil {
		t.Error("a damaged file let an older version in")
	}
}
