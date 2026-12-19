package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeLegacyFixture saves testdata/config/config-linux (a password saved
// encrypted, before hashes) with the secret it was encrypted with.
func writeLegacyFixture(t *testing.T, tc *testCLI) {
	t.Helper()
	if err := os.MkdirAll(tc.configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tc.configFile(), readFixture(t, "config-linux"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tc.secretFile(), []byte(fixtureKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyConfigReadsWithoutWriting(t *testing.T) {
	tc := newTestCLI(t, "linux")
	writeLegacyFixture(t, tc)
	before, _ := os.ReadFile(tc.configFile())
	cfg, err := tc.loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PasswordHash != "" || cfg.legacyPassword != "Linux-Pass-01" || cfg.PasswordUnreadable || !cfg.hasPassword() || !cfg.hasLegacyPassword() {
		t.Fatalf("legacy config read as %+v", *cfg)
	}
	after, _ := os.ReadFile(tc.configFile())
	if string(before) != string(after) || !fileExists(tc.secretFile()) {
		t.Fatal("reading the config changed it")
	}
}

func TestMigrateConfigHashesLegacyPassword(t *testing.T) {
	tc := newTestCLI(t, "linux")
	writeLegacyFixture(t, tc)
	if err := os.MkdirAll(tc.dataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	done, err := tc.migrateConfig()
	if err != nil || !done {
		t.Fatalf("migrate: done=%v err=%v", done, err)
	}
	data, _ := os.ReadFile(tc.configFile())
	if strings.Contains(string(data), "SAVED_PASS") || strings.Contains(string(data), "Linux-Pass-01") || !strings.Contains(string(data), keyPassHash+`="$argon2id$`) {
		t.Fatalf("config after migration:\n%s", data)
	}
	if fileExists(tc.secretFile()) {
		t.Fatal("the secret outlived the migration")
	}
	cfg, err := tc.loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword(cfg.PasswordHash, "Linux-Pass-01") || cfg.legacyPassword != "" || cfg.PasswordUnreadable {
		t.Fatalf("migrated config %+v does not verify the old password", *cfg)
	}
	// The other settings are kept.
	if !cfg.LAN || cfg.Port != 7700 || cfg.Tailscale != "box.tail1234.ts.net:8443" {
		t.Fatalf("settings lost: %+v", *cfg)
	}
	// A second run finds nothing to do.
	before, _ := os.ReadFile(tc.configFile())
	if done, err := tc.migrateConfig(); err != nil || !done {
		t.Fatalf("second migrate: done=%v err=%v", done, err)
	}
	after, _ := os.ReadFile(tc.configFile())
	if string(before) != string(after) {
		t.Fatal("a hashed config was saved again")
	}
}

func TestMigrateConfigWaitsForLifecycleLock(t *testing.T) {
	tc := newTestCLI(t, "linux")
	writeLegacyFixture(t, tc)
	if err := os.MkdirAll(tc.dataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockStateFile(filepath.Join(tc.dataDir(), updateLockName), 0)
	if err != nil {
		t.Fatal(err)
	}
	done, err := tc.migrateConfig()
	if err != nil || done {
		t.Fatalf("with the lock held: done=%v err=%v, want not done and no error", done, err)
	}
	if data, _ := os.ReadFile(tc.configFile()); !strings.Contains(string(data), keySavedPass) || !fileExists(tc.secretFile()) {
		t.Fatal("migrated while start, restart or update held the lock")
	}
	unlock()
	if done, err := tc.migrateConfig(); err != nil || !done {
		t.Fatalf("after unlock: done=%v err=%v", done, err)
	}
}

// A side whose password cannot be read keeps the config as it is: saving
// would drop that password; start --fresh sets a new one.
func TestMigrateConfigLeavesUnreadablePassword(t *testing.T) {
	tc := newTestCLI(t, "linux")
	writeLegacyFixture(t, tc)
	os.Remove(tc.secretFile())
	before, _ := os.ReadFile(tc.configFile())
	if done, err := tc.migrateConfig(); err != nil || !done {
		t.Fatalf("done=%v err=%v", done, err)
	}
	after, _ := os.ReadFile(tc.configFile())
	if string(before) != string(after) {
		t.Fatal("an unreadable password was dropped")
	}
}

// A save that fails leaves the config before hashes, and its secret, as
// they were: the server keeps running with them.
func TestMigrateConfigSaveFailureKeepsConfig(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a dir the owner cannot write")
	}
	tc := newTestCLI(t, "linux")
	writeLegacyFixture(t, tc)
	before, _ := os.ReadFile(tc.configFile())
	if err := os.Chmod(tc.configDir(), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(tc.configDir(), 0o700) })
	done, err := tc.migrateConfig()
	if err == nil || !done {
		t.Fatalf("done=%v err=%v, want done with the save's error", done, err)
	}
	after, _ := os.ReadFile(tc.configFile())
	if string(before) != string(after) || !fileExists(tc.secretFile()) {
		t.Fatal("a failed save changed the config or removed the secret")
	}
}

// A reader that read the config just before another process hashed it and
// removed the secret finds no key for the password it read: it reads the
// config again, and sees the hash, never an unreadable password.
func TestLoadConfigReadsAgainAfterConcurrentMigration(t *testing.T) {
	tc := newTestCLI(t, "linux")
	writeLegacyFixture(t, tc)
	migrated := false
	configReadHook = func() {
		if migrated {
			return
		}
		migrated = true
		// What another process does between this read and the secret's.
		other := newTestCLI(t, "linux")
		other.home = tc.home
		cfg, err := other.loadConfig()
		if err != nil {
			t.Error(err)
			return
		}
		if err := other.saveConfig(*cfg); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { configReadHook = nil })
	cfg, err := tc.loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !migrated || cfg.PasswordUnreadable || !verifyPassword(cfg.PasswordHash, "Linux-Pass-01") {
		t.Fatalf("migrated=%v cfg=%+v, want the hash read again", migrated, *cfg)
	}
}

// Windows: the DPAPI-encrypted passwords of a config saved before hashes
// are hashed, and EncryptedPass is never written again.
func TestMigrateWindowsConfigFromDPAPI(t *testing.T) {
	origP, origU := dpapiProtect, dpapiUnprotect
	t.Cleanup(func() { dpapiProtect, dpapiUnprotect = origP, origU })
	flip := func(b []byte) []byte {
		out := make([]byte, len(b))
		for i, c := range b {
			out[i] = c ^ 0x5a
		}
		return out
	}
	dpapiProtect = func(b []byte) ([]byte, error) { return flip(b), nil }
	dpapiUnprotect = func(b []byte) ([]byte, error) { return flip(b), nil }
	enc := func(p string) string { return base64.StdEncoding.EncodeToString(flip([]byte(p))) }

	tc := newTestCLI(t, "windows")
	legacy := map[string]any{"Lan": false, "NoAuth": false, "Port": 7690, "EncryptedPass": enc("Native-Pass-1"), "SavedAt": "2026-01-01T00:00:00Z",
		"Container": map[string]any{"Lan": false, "NoAuth": false, "Port": 7691, "EncryptedPass": enc("Container-Pass-1")}}
	data, _ := json.Marshal(legacy)
	if err := os.MkdirAll(tc.configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tc.configFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := tc.loadConfig()
	if err != nil || cfg.legacyPassword != "Native-Pass-1" || cfg.Container.legacyPassword != "Container-Pass-1" {
		t.Fatalf("legacy windows config: %+v %v", cfg, err)
	}
	if done, err := tc.migrateConfig(); err != nil || !done {
		t.Fatalf("done=%v err=%v", done, err)
	}
	saved, _ := os.ReadFile(tc.configFile())
	if strings.Contains(string(saved), "EncryptedPass") || !strings.Contains(string(saved), `"PassHash": "$argon2id$`) {
		t.Fatalf("windows config after migration:\n%s", saved)
	}
	cfg, err = tc.loadConfig()
	if err != nil || !verifyPassword(cfg.PasswordHash, "Native-Pass-1") || !verifyPassword(cfg.Container.PasswordHash, "Container-Pass-1") {
		t.Fatalf("migrated windows config: %+v %v", cfg, err)
	}
	// One that does not decrypt is unreadable, as before.
	dpapiUnprotect = func([]byte) ([]byte, error) { return nil, errors.New("another user") }
	legacy["PassHash"] = ""
	data, _ = json.Marshal(legacy)
	os.WriteFile(tc.configFile(), data, 0o600)
	if cfg, _ := tc.loadConfig(); !cfg.PasswordUnreadable || cfg.hasPassword() {
		t.Fatalf("undecryptable DPAPI password: %+v", cfg)
	}
}

// An edited hash (parameters beyond the limits) is unreadable, never used.
func TestSavedHashOutOfLimitsIsUnreadable(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if err := tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("pw")}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(tc.configFile())
	edited := strings.Replace(string(data), "m=19456", "m=4194304", 1)
	os.WriteFile(tc.configFile(), []byte(edited), 0o600)
	cfg, err := tc.loadConfig()
	if err != nil || cfg.PasswordHash != "" || !cfg.PasswordUnreadable {
		t.Fatalf("edited hash: %+v %v", cfg, err)
	}
}
