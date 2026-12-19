//go:build windows

package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDPAPIRoundTripMatchesConfigFormat(t *testing.T) {
	blob, err := protectCurrentUser([]byte("Win-Pass-04"))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := unprotectCurrentUser(blob)
	if err != nil || string(plain) != "Win-Pass-04" {
		t.Fatalf("unprotect = %q, %v", plain, err)
	}
	// A config saved before hashes, its password DPAPI encrypted for this
	// user, reads it; saved again it keeps only the hash.
	tc := newTestCLI(t, "windows")
	enc, err := protectCurrentUser([]byte("Real-DPAPI"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tc.configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"Port":7690,"EncryptedPass":"` + base64.StdEncoding.EncodeToString(enc) + `"}`
	if err := os.WriteFile(tc.configFile(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := tc.loadConfig()
	if err != nil || cfg.legacyPassword != "Real-DPAPI" || cfg.PasswordUnreadable {
		t.Fatalf("load = %+v, %v", cfg, err)
	}
	if err := tc.saveConfig(*cfg); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(tc.configFile())
	if strings.Contains(string(data), "EncryptedPass") {
		t.Fatalf("legacy password kept after a save:\n%s", data)
	}
	if cfg, err = tc.loadConfig(); err != nil || cfg.hasLegacyPassword() || !verifyPassword(cfg.PasswordHash, "Real-DPAPI") {
		t.Fatalf("after the save = %+v, %v", cfg, err)
	}
}

func TestListProcessesFindsSelf(t *testing.T) {
	procs, err := listProcesses()
	if err != nil {
		t.Fatal(err)
	}
	self, _ := os.Executable()
	for _, p := range procs {
		if p.PID == os.Getpid() {
			if !strings.EqualFold(filepath.Clean(p.Exe), filepath.Clean(self)) {
				t.Fatalf("self image %q, want %q", p.Exe, self)
			}
			return
		}
	}
	t.Fatal("own process not listed")
}
