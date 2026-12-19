package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const fixtureDir = "testdata/config"

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fixtureKey is the passphrase testdata/config/config-linux was encrypted
// with (openssl enc -aes-256-cbc -a -A -salt -pbkdf2 -pass pass:<key>). The
// fixtures are configs saved before hashes: read only to hash them.
const fixtureKey = "80ce0cef6a04814998f604d765718f771574fe79a17747d84f980331e820d0fb"

// encryptLegacyPassword encrypts plain as a config saved before hashes did
// (the openssl format decryptOpenSSL reads), to build such configs.
func encryptLegacyPassword(t *testing.T, plain, key string) string {
	t.Helper()
	salt := make([]byte, 8)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	k, iv, err := opensslKeyIV(key, salt)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		t.Fatal(err)
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	buf := append([]byte(plain), bytes.Repeat([]byte{byte(pad)}, pad)...)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(buf, buf)
	out := append(append([]byte(opensslMagic), salt...), buf...)
	return base64.StdEncoding.EncodeToString(out)
}

// legacyUnixConfig is cfg as a config saved before hashes held it: its
// settings as formatUnixConfig writes them, the native password (and the
// container's, when cfg has a container and cpass is set) encrypted with key
// and MACed, and no hash.
func legacyUnixConfig(t *testing.T, cfg savedConfig, pass, cpass, key string) []byte {
	t.Helper()
	cfg.PasswordHash = ""
	if cfg.Container != nil {
		cc := *cfg.Container
		cc.PasswordHash = ""
		cfg.Container = &cc
	}
	data, err := formatUnixConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, l := range strings.SplitAfter(string(data), "\n") {
		if !strings.HasPrefix(l, keyPassHash+"=") {
			b.WriteString(l)
		}
	}
	w := func(k, v string) { fmt.Fprintf(&b, "%s=\"%s\"\n", k, v) }
	if pass != "" {
		enc := encryptLegacyPassword(t, pass, key)
		w(keySavedPass, enc)
		w(keySavedPassMAC, passwordMAC(enc, key))
	}
	if cfg.Container != nil && cpass != "" {
		enc := encryptLegacyPassword(t, cpass, key)
		w(keyContainerSavedPass, enc)
		w(keyContainerSavedPassMAC, containerPasswordMAC(enc, key))
	}
	return []byte(b.String())
}

func TestParseLinuxConfig(t *testing.T) {
	cfg, err := parseUnixConfig(readFixture(t, "config-linux"), func() string { return fixtureKey })
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.LAN || cfg.NoAuth || cfg.Port != 7700 || cfg.Tailscale != "box.tail1234.ts.net:8443" ||
		cfg.legacyPassword != "Linux-Pass-01" || cfg.PasswordHash != "" || cfg.Mux != "" || cfg.PasswordUnreadable || cfg.Container != nil {
		t.Fatalf("got %+v", *cfg)
	}
	if !cfg.hasPassword() || !cfg.hasLegacyPassword() {
		t.Fatal("a password saved before hashes does not count as saved")
	}
	// A config saved before the username existed logs in as admin.
	if cfg.User != "" || cfg.authUser() != adminUser {
		t.Fatalf("user %q authUser %q, want none saved and admin", cfg.User, cfg.authUser())
	}
}

func TestParseConfigWrongSecretMarksPasswordUnreadable(t *testing.T) {
	cfg, err := parseUnixConfig(readFixture(t, "config-linux"), func() string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.legacyPassword != "" || cfg.PasswordHash != "" || !cfg.PasswordUnreadable || !cfg.passwordUnreadable() || cfg.hasPassword() {
		t.Fatalf("password %q unreadable=%v, want empty and unreadable", cfg.legacyPassword, cfg.PasswordUnreadable)
	}
}

// A password stored as plain base64 is not accepted as-is: it is marked
// unreadable, so start sets a new one.
func TestParsePlainBase64AndEmptyPassword(t *testing.T) {
	key := func() string { return "unused" }
	cfg, _ := parseUnixConfig(readFixture(t, "config-plain-base64"), key)
	if cfg.legacyPassword != "" || !cfg.PasswordUnreadable {
		t.Fatalf("plain base64 password = %q unreadable=%v, want empty and unreadable", cfg.legacyPassword, cfg.PasswordUnreadable)
	}
	cfg, _ = parseUnixConfig(readFixture(t, "config-empty-pass"), key)
	if cfg.legacyPassword != "" || cfg.PasswordHash != "" || cfg.PasswordUnreadable || cfg.NoAuth {
		t.Fatalf("empty-pass config = %+v", *cfg)
	}
}

func TestUnixConfigRoundTrip(t *testing.T) {
	in := savedConfig{LAN: true, Port: 7700, Tailscale: "a.ts.net", Mux: "herdr",
		AllowHosts: []string{"mybox.local", "proxy.lan"}, AllowLocalUsers: []string{"caddy", "www-data"}, HerdrAllowNoAuth: true, User: "bob.smith", PasswordHash: testHash(`p@ss w0rd$!`),
		Container: &containerConfig{LAN: true, Port: 7681, Tailscale: "c.ts.net:8443", AllowHosts: []string{"c.lan"}, Workspace: "/work", Mux: "herdr", HerdrAllowNoAuth: true, PasswordHash: testHash("c0ntainer pass")}}
	data, err := formatUnixConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	// No secret is needed to read hashes.
	noKey := func() string { return "" }
	out, err := parseUnixConfig(data, noKey)
	if err != nil {
		t.Fatal(err)
	}
	if out.LAN != in.LAN || out.Port != in.Port || out.Tailscale != in.Tailscale ||
		out.Mux != in.Mux || strings.Join(out.AllowHosts, ",") != "mybox.local,proxy.lan" ||
		!out.HerdrAllowNoAuth || out.PasswordHash != in.PasswordHash || out.legacyPassword != "" || out.PasswordUnreadable ||
		!verifyPassword(out.PasswordHash, `p@ss w0rd$!`) || out.User != "bob.smith" || out.authUser() != "bob.smith" ||
		strings.Join(out.AllowLocalUsers, ",") != "caddy,www-data" {
		t.Fatalf("round trip: got %+v, want %+v", *out, in)
	}
	// None allowed writes no key, so older configs stay byte for byte.
	if b, _ := formatUnixConfig(savedConfig{}); strings.Contains(string(b), "LOCAL_USERS") {
		t.Fatalf("empty local users written:\n%s", b)
	}
	if !strings.Contains(string(data), "\nTERMOTE_USER=\"bob.smith\"\n") {
		t.Fatalf("username not written:\n%s", data)
	}
	if cc := out.Container; cc == nil || !cc.LAN || cc.NoAuth || cc.Port != 7681 || cc.Tailscale != "c.ts.net:8443" ||
		strings.Join(cc.AllowHosts, ",") != "c.lan" || cc.Workspace != "/work" || cc.Mux != "herdr" || !cc.HerdrAllowNoAuth ||
		cc.PasswordHash != in.Container.PasswordHash || !verifyPassword(cc.PasswordHash, "c0ntainer pass") || cc.PasswordUnreadable {
		t.Fatalf("container round trip: %+v", out.Container)
	}
	// The hashes only: never a password, nor the keys saved before hashes.
	if !strings.Contains(string(data), "\nTERMOTE_PASS_HASH=\""+in.PasswordHash+"\"\n") ||
		!strings.Contains(string(data), "\nTERMOTE_CONTAINER_PASS_HASH=\""+in.Container.PasswordHash+"\"\n") {
		t.Fatalf("hashes not written:\n%s", data)
	}
	if strings.Contains(string(data), "SAVED_PASS") || strings.Contains(string(data), "c0ntainer") || strings.Contains(string(data), "p@ss") {
		t.Fatalf("a password or a key saved before hashes written:\n%s", data)
	}
	// A config saved before the container had a backend reads as none chosen.
	old := strings.NewReplacer("TERMOTE_CONTAINER_MUX=\"herdr\"\n", "", "TERMOTE_CONTAINER_HERDR_ALLOW_NO_AUTH=\"true\"\n", "").Replace(string(data))
	if old == string(data) {
		t.Fatalf("container backend keys not written:\n%s", data)
	}
	if prev, err := parseUnixConfig([]byte(old), noKey); err != nil || prev.Container == nil ||
		prev.Container.Mux != "" || prev.Container.HerdrAllowNoAuth || prev.Mux != "herdr" {
		t.Fatalf("config without the container backend: %+v, %v", prev, err)
	}
	// A config saved before the container had its own password reads as
	// none saved (not unreadable), the native one as it was.
	var lines []string
	for _, l := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(l, keyContainerPassHash) {
			lines = append(lines, l)
		}
	}
	if prev, err := parseUnixConfig([]byte(strings.Join(lines, "\n")), noKey); err != nil || prev.Container == nil ||
		prev.Container.hasPassword() || prev.Container.PasswordUnreadable || prev.PasswordHash != in.PasswordHash {
		t.Fatalf("config without the container password: %+v %+v, %v", prev, prev.Container, err)
	}
	// An edited hash, one verifyPassword would refuse, is unreadable: start
	// then sets a new password.
	edited := strings.Replace(string(data), in.PasswordHash, "$argon2id$v=19$m=1048576,t=2,p=1$x$y", 1)
	if prev, _ := parseUnixConfig([]byte(edited), noKey); prev.PasswordHash != "" || !prev.PasswordUnreadable || prev.Container.PasswordUnreadable {
		t.Fatalf("edited hash accepted: %+v", prev)
	}
	if !strings.HasPrefix(string(data), "# Termote config (written by termote start)\nTERMOTE_LAN=\"true\"\n") {
		t.Fatalf("unexpected layout:\n%s", data)
	}
}

// A config saved before hashes is read to hash its passwords: each side's
// password decrypts with the secret, a hash written next to one wins, and
// the native password's value and MAC copied into the container's keys do
// not verify.
func TestParseLegacyUnixConfig(t *testing.T) {
	key := strings.Repeat("ab", 32)
	in := savedConfig{Port: 7700, User: "bob", Container: &containerConfig{Port: 7681}}
	data := legacyUnixConfig(t, in, "native pass", "c0ntainer pass", key)
	cfg, err := parseUnixConfig(data, func() string { return key })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.legacyPassword != "native pass" || cfg.PasswordHash != "" || cfg.PasswordUnreadable ||
		cfg.Container.legacyPassword != "c0ntainer pass" || cfg.Container.PasswordHash != "" || cfg.Container.PasswordUnreadable {
		t.Fatalf("legacy config: %+v %+v", cfg, cfg.Container)
	}
	// Without the key both are unreadable.
	if nokey, _ := parseUnixConfig(data, func() string { return "" }); nokey.Container.legacyPassword != "" || !nokey.Container.PasswordUnreadable ||
		nokey.legacyPassword != "" || !nokey.PasswordUnreadable {
		t.Fatalf("legacy passwords without the key: %+v %+v", nokey, nokey.Container)
	}
	// A hash saved next to a legacy password wins; the legacy one is not even
	// decrypted.
	h := testHash("hashed pass")
	both := string(data) + keyPassHash + "=\"" + h + "\"\n"
	if cfg, _ := parseUnixConfig([]byte(both), func() string { return "" }); cfg.PasswordHash != h || cfg.legacyPassword != "" || cfg.PasswordUnreadable {
		t.Fatalf("hash beside a legacy password: %+v", cfg)
	}
	// The native password copied into the container's keys does not verify:
	// the MACs are labelled apart.
	var lines []string
	for _, l := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(l, keyContainerSavedPass) {
			lines = append(lines, l)
		}
	}
	swapped := strings.Replace(strings.Join(lines, "\n"), "TERMOTE_SAVED_PASS", "TERMOTE_CONTAINER_SAVED_PASS", 2)
	if prev, _ := parseUnixConfig([]byte(swapped), func() string { return key }); prev.Container.legacyPassword != "" || !prev.Container.PasswordUnreadable {
		t.Fatalf("native password accepted as the container's: %+v", prev.Container)
	}
}

// A config saved before hashes kept its password in the `openssl enc
// -aes-256-cbc -pbkdf2` format; one the openssl command line encrypted reads.
func TestOpenSSLEncryptedPasswordDecrypts(t *testing.T) {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl not installed")
	}
	key := fixtureKey
	cmd := exec.Command("openssl", "enc", "-aes-256-cbc", "-a", "-A", "-salt", "-pbkdf2", "-pass", "pass:"+key)
	cmd.Stdin = strings.NewReader("Round-Trip-99")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("openssl could not encrypt: %v", err)
	}
	enc := strings.TrimSpace(string(out))
	if p, err := decryptSavedPassword(enc, passwordMAC(enc, key), key); err != nil || p != "Round-Trip-99" {
		t.Fatalf("decrypted %q, %v", p, err)
	}
}

func TestDecryptRejectsTamperedCiphertextAndWrongKeys(t *testing.T) {
	enc := encryptLegacyPassword(t, "secret", "k")
	if p, err := decryptSavedPassword(enc, passwordMAC(enc, "k"), "k"); err != nil || p != "secret" {
		t.Fatalf("good password: %q %v", p, err)
	}
	raw, _ := base64.StdEncoding.DecodeString(enc)
	raw[len(raw)-1] ^= 0xff
	tampered := base64.StdEncoding.EncodeToString(raw)
	for name, args := range map[string][3]string{
		"tampered ciphertext": {tampered, passwordMAC(enc, "k"), "k"},
		"garbage":             {"not base64!", passwordMAC("not base64!", "k"), "k"},
		"wrong key":           {enc, passwordMAC(enc, "k"), "other"},
		"no key":              {enc, passwordMAC(enc, ""), ""},
		"no MAC":              {enc, "", "k"},
	} {
		if _, err := decryptSavedPassword(args[0], args[1], args[2]); err == nil {
			t.Errorf("%s decrypted", name)
		}
	}
	// Without the MAC a wrong key decrypted about 1 time in 200; with it,
	// never.
	for i := range 1000 {
		key := strconv.Itoa(i)
		if _, err := decryptSavedPassword(enc, passwordMAC(enc, "k"), key); err == nil && key != "k" {
			t.Fatalf("key %q accepted", key)
		}
	}
}

func TestFormatUnixConfigRejectsQuotes(t *testing.T) {
	if _, err := formatUnixConfig(savedConfig{Tailscale: `a"b`}); err == nil {
		t.Fatal("quote in value accepted")
	}
	if _, err := formatUnixConfig(savedConfig{User: "a\nTERMOTE_NO_AUTH=\"true"}); err == nil {
		t.Fatal("newline in the username accepted")
	}
}

// fakeDPAPI replaces DPAPI with "dpapi:" + data, as in the Windows fixture.
func fakeDPAPI(t *testing.T) {
	t.Helper()
	oldP, oldU := dpapiProtect, dpapiUnprotect
	dpapiProtect = func(b []byte) ([]byte, error) { return append([]byte("dpapi:"), b...), nil }
	dpapiUnprotect = func(b []byte) ([]byte, error) {
		if !bytes.HasPrefix(b, []byte("dpapi:")) {
			return nil, errors.New("not ours")
		}
		return b[len("dpapi:"):], nil
	}
	t.Cleanup(func() { dpapiProtect, dpapiUnprotect = oldP, oldU })
}

// fakeEncryptedPass is an EncryptedPass field as fakeDPAPI encrypts it.
func fakeEncryptedPass(p string) string {
	return base64.StdEncoding.EncodeToString([]byte("dpapi:" + p))
}

func TestParseWindowsConfig(t *testing.T) {
	fakeDPAPI(t)
	cfg, err := parseWindowsConfig(readFixture(t, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.LAN || cfg.Port != 7690 || cfg.Tailscale != "win.tail1234.ts.net" || cfg.legacyPassword != "Win-Pass-04" ||
		cfg.PasswordHash != "" || cfg.PasswordUnreadable {
		t.Fatalf("got %+v", *cfg)
	}
}

func TestWindowsConfigRoundTrip(t *testing.T) {
	fakeDPAPI(t)
	in := savedConfig{Port: 7690, Mux: "tmux", AllowHosts: []string{"pc.lan"}, AllowLocalUsers: []string{`PC\proxy`}, User: "bob", PasswordHash: testHash("pw"), Container: &containerConfig{Port: 7680, NoAuth: true, Mux: "herdr", HerdrAllowNoAuth: true, PasswordHash: testHash("cpw")}}
	data, err := formatWindowsConfig(in, time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	out, err := parseWindowsConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if out.Container == nil || out.Container.Port != 7680 || !out.Container.NoAuth || out.PasswordHash != in.PasswordHash || !verifyPassword(out.PasswordHash, "pw") ||
		out.Mux != "tmux" || strings.Join(out.AllowHosts, ",") != "pc.lan" ||
		out.Container.Mux != "herdr" || !out.Container.HerdrAllowNoAuth || out.User != "bob" || strings.Join(out.AllowLocalUsers, ",") != `PC\proxy` ||
		out.Container.PasswordHash != in.Container.PasswordHash || !verifyPassword(out.Container.PasswordHash, "cpw") || out.Container.PasswordUnreadable {
		t.Fatalf("round trip got %+v %+v", *out, out.Container)
	}
	// Each side's hash in its own field; nothing is DPAPI encrypted.
	if strings.Count(string(data), `"PassHash"`) != 2 || strings.Contains(string(data), `"EncryptedPass"`) || strings.Contains(string(data), "dpapi") {
		t.Fatalf("passwords not saved as their hashes only:\n%s", data)
	}
	// A config saved before the container had a backend reads as none chosen.
	prev, err := parseWindowsConfig([]byte(`{"Port":7690,"Mux":"herdr","Container":{"Lan":false,"NoAuth":false,"Port":7680}}`))
	if err != nil || prev.Container == nil || prev.Container.Mux != "" || prev.Container.HerdrAllowNoAuth || prev.authUser() != adminUser {
		t.Fatalf("config without the container backend: %+v, %v", prev, err)
	}
	// ...and, saved before it had its own password, as none saved.
	if prev.Container.hasPassword() || prev.Container.PasswordUnreadable {
		t.Fatalf("config without the container password: %+v", prev.Container)
	}
	// A config saved before hashes: both sides' passwords decrypt, to be
	// hashed; a hash beside one wins.
	legacy, err := parseWindowsConfig([]byte(`{"Port":7690,"EncryptedPass":"` + fakeEncryptedPass("pw") + `","Container":{"Port":7680,"EncryptedPass":"` + fakeEncryptedPass("cpw") + `"}}`))
	if err != nil || legacy.legacyPassword != "pw" || legacy.PasswordHash != "" || legacy.Container.legacyPassword != "cpw" || legacy.passwordUnreadable() {
		t.Fatalf("legacy config: %+v %+v %v", legacy, legacy.Container, err)
	}
	both, err := parseWindowsConfig([]byte(`{"Port":7690,"PassHash":"` + in.PasswordHash + `","EncryptedPass":"` + fakeEncryptedPass("old") + `"}`))
	if err != nil || both.PasswordHash != in.PasswordHash || both.legacyPassword != "" {
		t.Fatalf("hash beside a legacy password: %+v %v", both, err)
	}
}

func TestWindowsConfigUnreadablePassword(t *testing.T) {
	fakeDPAPI(t)
	cfg, err := parseWindowsConfig([]byte(`{"Mode":"native","EncryptedPass":"` + base64.StdEncoding.EncodeToString([]byte("other-user")) + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.PasswordUnreadable {
		t.Fatal("password from another user not flagged")
	}
	other := base64.StdEncoding.EncodeToString([]byte("other-user"))
	cfg, err = parseWindowsConfig([]byte(`{"Port":7690,"Container":{"Port":7680,"EncryptedPass":"` + other + `"}}`))
	if err != nil || cfg.Container == nil || !cfg.Container.PasswordUnreadable || cfg.Container.legacyPassword != "" || cfg.PasswordUnreadable {
		t.Fatalf("container password from another user: %+v %v", cfg, err)
	}
	// An edited hash is unreadable too.
	cfg, err = parseWindowsConfig([]byte(`{"Port":7690,"PassHash":"not a hash"}`))
	if err != nil || !cfg.PasswordUnreadable || cfg.PasswordHash != "" {
		t.Fatalf("edited hash: %+v %v", cfg, err)
	}
}

func TestSaveAndLoadConfigFile(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if cfg, err := tc.loadConfig(); cfg != nil || err != nil {
		t.Fatalf("missing config: %v %v", cfg, err)
	}
	if err := tc.saveConfig(savedConfig{Port: 7680, Mux: "tmux", PasswordHash: testHash("pw1")}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(tc.configFile())
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("config mode %v, want 0600", st.Mode().Perm())
	}
	cfg, err := tc.loadConfig()
	if err != nil || !verifyPassword(cfg.PasswordHash, "pw1") || cfg.PasswordUnreadable {
		t.Fatalf("load: %+v %v", cfg, err)
	}
	// A hash needs no key: no secret file is made.
	if _, err := os.Stat(tc.secretFile()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("secret file made for a hash: %v", err)
	}
}

// writeLegacyConfig saves cfg as a config saved before hashes held it, with
// the secret its passwords were encrypted with.
func writeLegacyConfig(t *testing.T, tc *testCLI, cfg savedConfig, pass, cpass string) {
	t.Helper()
	key := strings.Repeat("cd", 32)
	if err := os.MkdirAll(tc.configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tc.secretFile(), []byte(key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tc.configFile(), legacyUnixConfig(t, cfg, pass, cpass, key), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A config saved before hashes reads its passwords; once saved again it
// holds their hashes only, and the secret that encrypted them is gone.
func TestSaveConfigHashesLegacyPasswords(t *testing.T) {
	tc := newTestCLI(t, "linux")
	writeLegacyConfig(t, tc, savedConfig{Port: 7680, User: "bob", Container: &containerConfig{Port: 7681}}, "Legacy-01", "Legacy-02")
	cfg, err := tc.loadConfig()
	if err != nil || cfg.legacyPassword != "Legacy-01" || cfg.Container.legacyPassword != "Legacy-02" || cfg.passwordUnreadable() {
		t.Fatalf("legacy load: %+v %v", cfg, err)
	}
	if err := tc.saveConfig(*cfg); err != nil {
		t.Fatal(err)
	}
	// The caller's config is not changed: its legacy passwords stay.
	if cfg.Container.legacyPassword != "Legacy-02" {
		t.Fatal("saveConfig changed the caller's container")
	}
	data, err := os.ReadFile(tc.configFile())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SAVED_PASS") || strings.Contains(string(data), "Legacy-0") {
		t.Fatalf("legacy password kept after a save:\n%s", data)
	}
	if _, err := os.Stat(tc.secretFile()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("secret file kept after a save: %v", err)
	}
	cfg, err = tc.loadConfig()
	if err != nil || cfg.hasLegacyPassword() || cfg.passwordUnreadable() || cfg.User != "bob" ||
		!verifyPassword(cfg.PasswordHash, "Legacy-01") || !verifyPassword(cfg.Container.PasswordHash, "Legacy-02") {
		t.Fatalf("after the save: %+v %+v %v", cfg, cfg.Container, err)
	}

	// Without the secret a legacy password is unreadable.
	tc = newTestCLI(t, "linux")
	writeLegacyConfig(t, tc, savedConfig{Port: 7680}, "Legacy-01", "")
	os.Remove(tc.secretFile())
	if cfg, _ = tc.loadConfig(); cfg.legacyPassword != "" || !cfg.PasswordUnreadable {
		t.Fatalf("password readable without the secret: %+v", cfg)
	}
}

// On Windows a config saved before hashes is DPAPI encrypted; saved again it
// holds the hashes only.
func TestSaveWindowsConfigHashesLegacyPasswords(t *testing.T) {
	fakeDPAPI(t)
	tc := newTestCLI(t, "windows")
	if err := os.MkdirAll(tc.configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"Port":7690,"EncryptedPass":"` + fakeEncryptedPass("Win-01") + `","Container":{"Port":7680,"EncryptedPass":"` + fakeEncryptedPass("Win-02") + `"}}`
	if err := os.WriteFile(tc.configFile(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := tc.loadConfig()
	if err != nil || cfg.legacyPassword != "Win-01" || cfg.Container.legacyPassword != "Win-02" {
		t.Fatalf("legacy load: %+v %v", cfg, err)
	}
	if err := tc.saveConfig(*cfg); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(tc.configFile())
	if strings.Contains(string(data), "EncryptedPass") || strings.Contains(string(data), "dpapi") {
		t.Fatalf("legacy password kept after a save:\n%s", data)
	}
	cfg, err = tc.loadConfig()
	if err != nil || cfg.hasLegacyPassword() || !verifyPassword(cfg.PasswordHash, "Win-01") || !verifyPassword(cfg.Container.PasswordHash, "Win-02") {
		t.Fatalf("after the save: %+v %v", cfg, err)
	}
}

func TestValidateHostName(t *testing.T) {
	for _, ok := range []string{"mybox.local", "192.168.1.5", "fe80::1", "a"} {
		if err := validateHostName(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"*", "", "a,b", "a b", `a"b`, "-x", "x/y"} {
		if err := validateHostName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidateUserName(t *testing.T) {
	for _, ok := range []string{"admin", "bob", "Bob.Smith", "ops_1", "me@box", "a", "9-lives", strings.Repeat("u", 64)} {
		if err := validateUserName(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "a:b", ":", "a b", `a"b`, "a\nb", ".bob", "-bob", "lâm", "a/b", strings.Repeat("u", 65)} {
		if err := validateUserName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestAuthUser(t *testing.T) {
	var none *savedConfig
	if got := none.authUser(); got != adminUser {
		t.Errorf("nil config: %q", got)
	}
	if got := (&savedConfig{}).authUser(); got != adminUser {
		t.Errorf("no saved user: %q", got)
	}
	if got := (&savedConfig{User: "bob"}).authUser(); got != "bob" {
		t.Errorf("saved user: %q", got)
	}
}

func TestGeneratePassword(t *testing.T) {
	p, err := generatePassword()
	if err != nil || len(p) != 12 || strings.Trim(p, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789") != "" {
		t.Fatalf("password %q, %v", p, err)
	}
}

// Termote keeps only the password's hash, so show-password cannot show it:
// it says what replaced it and fails, with --json too, whatever is saved.
func TestShowPasswordGone(t *testing.T) {
	tc := newTestCLI(t, "linux")
	for _, saved := range []*savedConfig{
		nil,
		{PasswordHash: testHash("Shown-01")},
		{User: "bob", Port: 7690, PasswordHash: testHash("Shown-01"), Container: &containerConfig{Port: 7680, PasswordHash: testHash("Shown-02")}},
		{NoAuth: true},
	} {
		if saved != nil {
			if err := tc.saveConfig(*saved); err != nil {
				t.Fatal(err)
			}
		}
		for _, args := range [][]string{{"show-password"}, {"show-password", "--json"}} {
			tc.stdout.Reset()
			tc.stderr.Reset()
			if code := tc.main(args); code != 1 || tc.stdout.Len() != 0 ||
				!strings.Contains(tc.stderr.String(), errShowPasswordGone.Error()) || strings.Contains(tc.stderr.String(), "Shown-0") {
				t.Fatalf("%v with %+v: code %d out %q err %q", args, saved, code, tc.stdout.String(), tc.stderr.String())
			}
		}
	}
	// It names the commands that set a new password.
	for _, want := range []string{"termote restart --fresh", "termote restart --password-stdin", "termote container up --fresh"} {
		if !strings.Contains(errShowPasswordGone.Error(), want) {
			t.Errorf("message does not name %q", want)
		}
	}
}

func TestConfigAllowPathsRoundTrip(t *testing.T) {
	in := savedConfig{Port: 7680, AllowPaths: []string{"/home/a/my notes", "/home/a/x,y"},
		Container: &containerConfig{Port: 7681, AllowPaths: []string{"/home/a/docs"}}}
	data, err := formatUnixConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\nTERMOTE_ALLOWED_PATHS=\"/home/a/my notes:/home/a/x,y\"\n") ||
		!strings.Contains(string(data), "\nTERMOTE_CONTAINER_ALLOWED_PATHS=\"/home/a/docs\"\n") {
		t.Fatalf("paths not written:\n%s", data)
	}
	out, err := parseUnixConfig(data, func() string { return "" })
	if err != nil || strings.Join(out.AllowPaths, "|") != "/home/a/my notes|/home/a/x,y" ||
		out.Container == nil || strings.Join(out.Container.AllowPaths, "|") != "/home/a/docs" {
		t.Fatalf("unix round trip: %+v %v", out, err)
	}
	// None allowed writes no key, so older configs stay byte for byte.
	if b, _ := formatUnixConfig(savedConfig{Container: &containerConfig{}}); strings.Contains(string(b), "ALLOWED_PATHS") {
		t.Fatalf("empty paths written:\n%s", b)
	}
	for _, bad := range []savedConfig{
		{AllowPaths: []string{"/a:b"}},
		{Container: &containerConfig{AllowPaths: []string{"/a:b"}}},
		{AllowPaths: []string{"/a\"b"}},
	} {
		if _, err := formatUnixConfig(bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}

	fakeDPAPI(t)
	win := savedConfig{Port: 7690, AllowPaths: []string{`C:\x`, `\\server\share\x`},
		Container: &containerConfig{Port: 7680, AllowPaths: []string{`D:\notes`}}}
	data, err = formatWindowsConfig(win, time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	wout, err := parseWindowsConfig(data)
	if err != nil || strings.Join(wout.AllowPaths, "|") != `C:\x|\\server\share\x` ||
		wout.Container == nil || strings.Join(wout.Container.AllowPaths, "|") != `D:\notes` {
		t.Fatalf("windows round trip: %+v %v\n%s", wout, err, data)
	}
	if b, _ := formatWindowsConfig(savedConfig{}, time.Now()); strings.Contains(string(b), "AllowPath") {
		t.Fatalf("empty paths written:\n%s", b)
	}
}

func TestServeConfigFromSavedAllowPaths(t *testing.T) {
	cfg := serveConfigFromSaved(savedConfig{AllowPaths: []string{"/n"}}, 7680)
	if len(cfg.Places) != 1 || cfg.Places[0].Path != "/n" || cfg.Places[0].ID != placeID("/n") || cfg.Places[0].Name != "n" {
		t.Fatalf("AllowPaths not passed to serve: %+v", cfg.Places)
	}
}

// start saves the shell's CLAUDE_CONFIG_DIR and CODEX_HOME, for plan
// limits' default directories; none saved writes no key.
func TestConfigAgentDirs(t *testing.T) {
	in := savedConfig{Port: 7680, ClaudeConfigDir: "/home/u/work-claude", CodexHome: "/home/u/codex"}
	data, err := formatUnixConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := parseUnixConfig(data, func() string { return "" })
	if out.ClaudeConfigDir != in.ClaudeConfigDir || out.CodexHome != in.CodexHome {
		t.Fatalf("unix = %+v", out)
	}
	if b, _ := formatUnixConfig(savedConfig{}); strings.Contains(string(b), "CLAUDE_CONFIG_DIR") || strings.Contains(string(b), "CODEX_HOME") {
		t.Fatalf("empty dirs written:\n%s", b)
	}
	fakeDPAPI(t)
	wdata, err := formatWindowsConfig(in, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	wout, _ := parseWindowsConfig(wdata)
	if wout.ClaudeConfigDir != in.ClaudeConfigDir || wout.CodexHome != in.CodexHome {
		t.Fatalf("windows = %+v", wout)
	}
	tc := newTestCLI(t, "linux")
	cc := filepath.Join(t.TempDir(), "cc")
	tc.env["CLAUDE_CONFIG_DIR"] = cc + string(filepath.Separator)
	tc.env["CODEX_HOME"] = "relative"
	if got := tc.shellAgentDir("CLAUDE_CONFIG_DIR"); got != cc {
		t.Fatalf("CLAUDE_CONFIG_DIR = %q", got)
	}
	tc.env["CLAUDE_CONFIG_DIR"] = cc + `"q`
	if tc.shellAgentDir("CLAUDE_CONFIG_DIR") != "" || tc.shellAgentDir("CODEX_HOME") != "" {
		t.Fatal("an unsavable or relative dir was kept")
	}
}

// A start from a shell without the variable keeps the saved directory.
func TestStartKeepsSavedAgentDirs(t *testing.T) {
	saved := &savedConfig{ClaudeConfigDir: "/saved/claude", CodexHome: "/saved/codex"}
	if savedAgentDir(saved, true) != "/saved/claude" || savedAgentDir(saved, false) != "/saved/codex" || savedAgentDir(nil, true) != "" {
		t.Fatal("saved dirs not kept")
	}
}
