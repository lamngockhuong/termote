package main

import (
	"context"
	"net"
	"path/filepath"
	"testing"
)

// The TCP listener is guarded by what the config asks for, and the server
// follows the networks with LAN access only.
func TestLANNetworkGuardListener(t *testing.T) {
	for name, c := range map[string]struct{ lan, users bool }{
		"local only": {false, true}, "LAN": {true, true}, "LAN, no user check": {true, false}, "neither": {false, false},
	} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		cfg := testConfig(t)
		cfg.CheckLocalUsers, cfg.AllowLocalAddr = c.users, c.lan
		cfg.LANNetworksFile = filepath.Join(t.TempDir(), "lan-networks.json")
		got := guardListener(ln, &cfg)
		if _, gated := got.(*lanGatedListener); gated != c.lan || (cfg.LANMonitor != nil) != c.lan {
			t.Errorf("%s: listener %T, monitor %v", name, got, cfg.LANMonitor != nil)
		}
		got.Close()
	}
}

func TestLANNetworkRunServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t)
	f := homeLAN()
	cfg.LANMonitor = newLANMonitor(lanTestFile(t), f.system(), newMachineAddrs(), false)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runServer(ctx, cfg, &fakeMux{snap: oneTabSnapshot()}, cfg.LANMonitor.listener(ln)) }()
	lanWaitFor(t, func() bool { return cfg.LANMonitor.last().state == lanUnknown })
	if cfg.LANMonitor.onAddresses == nil {
		t.Error("the desktop app is not told of new addresses")
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestLANNetworksFileNativeOnly(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if cfg, err := tc.loadServeConfig(); err != nil || cfg.LANNetworksFile != "" {
		t.Errorf("from the environment: %q %v", cfg.LANNetworksFile, err)
	}
	tc.saveConfig(savedConfig{Port: 7700, PasswordHash: testHash("p"), LAN: true})
	if cfg, err := tc.loadServeConfig(); err != nil || cfg.LANNetworksFile != tc.lanNetworksFile() {
		t.Errorf("saved config: %q %v", cfg.LANNetworksFile, err)
	}
}
