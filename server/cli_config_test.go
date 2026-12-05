package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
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
// with (openssl enc -aes-256-cbc -a -A -salt -pbkdf2 -pass pass:<key>).
const fixtureKey = "80ce0cef6a04814998f604d765718f771574fe79a17747d84f980331e820d0fb"

func TestParseLinuxConfig(t *testing.T) {
	cfg, err := parseUnixConfig(readFixture(t, "config-linux"), func() string { return fixtureKey })
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.LAN || cfg.NoAuth || cfg.Port != 7700 || cfg.Tailscale != "box.tail1234.ts.net:8443" ||
		cfg.Password != "Linux-Pass-01" || cfg.Mux != "" || cfg.PasswordUnreadable || cfg.Container != nil {
		t.Fatalf("got %+v", *cfg)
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
	if cfg.Password != "" || !cfg.PasswordUnreadable {
		t.Fatalf("password %q unreadable=%v, want empty and unreadable", cfg.Password, cfg.PasswordUnreadable)
	}
}

// A password stored as plain base64 is not accepted as-is: it is marked
// unreadable, so start sets a new one.
func TestParsePlainBase64AndEmptyPassword(t *testing.T) {
	key := func() string { return "unused" }
	cfg, _ := parseUnixConfig(readFixture(t, "config-plain-base64"), key)
	if cfg.Password != "" || !cfg.PasswordUnreadable {
		t.Fatalf("plain base64 password = %q unreadable=%v, want empty and unreadable", cfg.Password, cfg.PasswordUnreadable)
	}
	cfg, _ = parseUnixConfig(readFixture(t, "config-empty-pass"), key)
	if cfg.Password != "" || cfg.PasswordUnreadable || cfg.NoAuth {
		t.Fatalf("empty-pass config = %+v", *cfg)
	}
}

func TestUnixConfigRoundTrip(t *testing.T) {
	key := strings.Repeat("ab", 32)
	in := savedConfig{LAN: true, Port: 7700, Tailscale: "a.ts.net", Mux: "herdr",
		AllowHosts: []string{"mybox.local", "proxy.lan"}, AllowLocalUsers: []string{"caddy", "www-data"}, HerdrAllowNoAuth: true, User: "bob.smith", Password: `p@ss w0rd$!`,
		Container: &containerConfig{LAN: true, Port: 7681, Tailscale: "c.ts.net:8443", AllowHosts: []string{"c.lan"}, Workspace: "/work", Mux: "herdr", HerdrAllowNoAuth: true, Password: "c0ntainer pass"}}
	data, err := formatUnixConfig(in, key)
	if err != nil {
		t.Fatal(err)
	}
	out, err := parseUnixConfig(data, func() string { return key })
	if err != nil {
		t.Fatal(err)
	}
	if out.LAN != in.LAN || out.Port != in.Port || out.Tailscale != in.Tailscale ||
		out.Mux != in.Mux || strings.Join(out.AllowHosts, ",") != "mybox.local,proxy.lan" ||
		!out.HerdrAllowNoAuth || out.Password != in.Password || out.User != "bob.smith" || out.authUser() != "bob.smith" ||
		strings.Join(out.AllowLocalUsers, ",") != "caddy,www-data" {
		t.Fatalf("round trip: got %+v, want %+v", *out, in)
	}
	// None allowed writes no key, so older configs stay byte for byte.
	if b, _ := formatUnixConfig(savedConfig{}, key); strings.Contains(string(b), "LOCAL_USERS") {
		t.Fatalf("empty local users written:\n%s", b)
	}
	if !strings.Contains(string(data), "\nTERMOTE_USER=\"bob.smith\"\n") {
		t.Fatalf("username not written:\n%s", data)
	}
	if cc := out.Container; cc == nil || !cc.LAN || cc.NoAuth || cc.Port != 7681 || cc.Tailscale != "c.ts.net:8443" ||
		strings.Join(cc.AllowHosts, ",") != "c.lan" || cc.Workspace != "/work" || cc.Mux != "herdr" || !cc.HerdrAllowNoAuth ||
		cc.Password != "c0ntainer pass" || cc.PasswordUnreadable {
		t.Fatalf("container round trip: %+v", out.Container)
	}
	if strings.Contains(string(data), "c0ntainer") || !strings.Contains(string(data), "\nTERMOTE_CONTAINER_SAVED_PASS_MAC=") {
		t.Fatalf("container password not written encrypted with its MAC:\n%s", data)
	}
	// Without the key the container's password is unreadable like the
	// native one.
	if nokey, _ := parseUnixConfig(data, func() string { return "" }); nokey.Container.Password != "" || !nokey.Container.PasswordUnreadable || !nokey.PasswordUnreadable {
		t.Fatalf("container password without the key: %+v", nokey.Container)
	}
	// A config saved before the container had a backend reads as none chosen.
	old := strings.NewReplacer("TERMOTE_CONTAINER_MUX=\"herdr\"\n", "", "TERMOTE_CONTAINER_HERDR_ALLOW_NO_AUTH=\"true\"\n", "").Replace(string(data))
	if old == string(data) {
		t.Fatalf("container backend keys not written:\n%s", data)
	}
	if prev, err := parseUnixConfig([]byte(old), func() string { return key }); err != nil || prev.Container == nil ||
		prev.Container.Mux != "" || prev.Container.HerdrAllowNoAuth || prev.Mux != "herdr" {
		t.Fatalf("config without the container backend: %+v, %v", prev, err)
	}
	// A config saved before the container had its own password reads as
	// none saved (not unreadable), the native one as it was.
	var lines []string
	for _, l := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(l, "TERMOTE_CONTAINER_SAVED_PASS") {
			lines = append(lines, l)
		}
	}
	if prev, err := parseUnixConfig([]byte(strings.Join(lines, "\n")), func() string { return key }); err != nil || prev.Container == nil ||
		prev.Container.Password != "" || prev.Container.PasswordUnreadable || prev.Password != in.Password {
		t.Fatalf("config without the container password: %+v %+v, %v", prev, prev.Container, err)
	}
	// The native password's value and MAC copied into the container's keys
	// do not verify: the MACs are labelled apart.
	swapped := strings.Replace(strings.Join(lines, "\n"), "TERMOTE_SAVED_PASS", "TERMOTE_CONTAINER_SAVED_PASS", 2)
	if prev, _ := parseUnixConfig([]byte(swapped), func() string { return key }); prev.Container.Password != "" || !prev.Container.PasswordUnreadable {
		t.Fatalf("native password accepted as the container's: %+v", prev.Container)
	}
	if !strings.HasPrefix(string(data), "# Termote config (written by termote start)\nTERMOTE_LAN=\"true\"\n") {
		t.Fatalf("unexpected layout:\n%s", data)
	}
	if strings.Contains(string(data), "p@ss") {
		t.Fatal("password written in plain text")
	}
}

// The saved password is the `openssl enc -aes-256-cbc -pbkdf2` format, so the
// openssl command line can decrypt it.
func TestGoEncryptedPasswordDecryptsWithOpenSSL(t *testing.T) {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl not installed")
	}
	key := fixtureKey
	enc, err := encryptOpenSSL("Round-Trip-99", key)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("openssl", "enc", "-aes-256-cbc", "-a", "-A", "-d", "-salt", "-pbkdf2", "-pass", "pass:"+key)
	cmd.Stdin = strings.NewReader(enc + "\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("openssl could not decrypt %q: %v", enc, err)
	}
	if string(out) != "Round-Trip-99" {
		t.Fatalf("openssl decrypted %q", out)
	}
}

func TestDecryptRejectsTamperedCiphertextAndWrongKeys(t *testing.T) {
	enc, _ := encryptOpenSSL("secret", "k")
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
	if _, err := formatUnixConfig(savedConfig{Tailscale: `a"b`}, "k"); err == nil {
		t.Fatal("quote in value accepted")
	}
	if _, err := formatUnixConfig(savedConfig{User: "a\nTERMOTE_NO_AUTH=\"true"}, "k"); err == nil {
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

func TestParseWindowsConfig(t *testing.T) {
	fakeDPAPI(t)
	cfg, err := parseWindowsConfig(readFixture(t, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.LAN || cfg.Port != 7690 || cfg.Tailscale != "win.tail1234.ts.net" || cfg.Password != "Win-Pass-04" {
		t.Fatalf("got %+v", *cfg)
	}
}

func TestWindowsConfigRoundTrip(t *testing.T) {
	fakeDPAPI(t)
	in := savedConfig{Port: 7690, Mux: "tmux", AllowHosts: []string{"pc.lan"}, AllowLocalUsers: []string{`PC\proxy`}, User: "bob", Password: "pw", Container: &containerConfig{Port: 7680, NoAuth: true, Mux: "herdr", HerdrAllowNoAuth: true, Password: "cpw"}}
	data, err := formatWindowsConfig(in, time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	out, err := parseWindowsConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if out.Container == nil || out.Container.Port != 7680 || !out.Container.NoAuth || out.Password != "pw" || out.Mux != "tmux" || strings.Join(out.AllowHosts, ",") != "pc.lan" ||
		out.Container.Mux != "herdr" || !out.Container.HerdrAllowNoAuth || out.User != "bob" || strings.Join(out.AllowLocalUsers, ",") != `PC\proxy` ||
		out.Container.Password != "cpw" || out.Container.PasswordUnreadable {
		t.Fatalf("round trip got %+v %+v", *out, out.Container)
	}
	if strings.Contains(string(data), `"cpw"`) || strings.Count(string(data), `"EncryptedPass"`) != 2 {
		t.Fatalf("container password not in its own encrypted field:\n%s", data)
	}
	// A config saved before the container had a backend reads as none chosen.
	prev, err := parseWindowsConfig([]byte(`{"Port":7690,"Mux":"herdr","Container":{"Lan":false,"NoAuth":false,"Port":7680}}`))
	if err != nil || prev.Container == nil || prev.Container.Mux != "" || prev.Container.HerdrAllowNoAuth || prev.authUser() != adminUser {
		t.Fatalf("config without the container backend: %+v, %v", prev, err)
	}
	// ...and, saved before it had its own password, as none saved.
	if prev.Container.Password != "" || prev.Container.PasswordUnreadable {
		t.Fatalf("config without the container password: %+v", prev.Container)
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
	if err != nil || cfg.Container == nil || !cfg.Container.PasswordUnreadable || cfg.Container.Password != "" || cfg.PasswordUnreadable {
		t.Fatalf("container password from another user: %+v %v", cfg, err)
	}
}

func TestSaveAndLoadConfigFile(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if cfg, err := tc.loadConfig(); cfg != nil || err != nil {
		t.Fatalf("missing config: %v %v", cfg, err)
	}
	if err := tc.saveConfig(savedConfig{Port: 7680, Mux: "tmux", Password: "pw1"}); err != nil {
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
	if err != nil || cfg.Password != "pw1" {
		t.Fatalf("load: %+v %v", cfg, err)
	}
	// The key lives in its own owner-only file; without it the password is
	// unreadable, and the next save creates a new key.
	st, err = os.Stat(tc.secretFile())
	if err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) || len(tc.readSecret()) != 64 {
		t.Fatalf("secret file: %v %v", st, err)
	}
	os.Remove(tc.secretFile())
	cfg, _ = tc.loadConfig()
	if cfg.Password != "" || !cfg.PasswordUnreadable {
		t.Fatalf("password readable without the secret: %+v", cfg)
	}
	if err := tc.saveConfig(savedConfig{Password: "pw2"}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ = tc.loadConfig(); cfg.Password != "pw2" {
		t.Fatalf("after a new secret: %+v", cfg)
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

func TestShowPassword(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if code := tc.main([]string{"show-password"}); code != 1 {
		t.Fatalf("no config: code %d", code)
	}
	tc.saveConfig(savedConfig{Password: "Shown-01"})
	tc.stdout.Reset()
	if code := tc.main([]string{"show-password"}); code != 0 || !strings.Contains(tc.stdout.String(), "Username: admin\nNative password: Shown-01\n") ||
		strings.Contains(tc.stdout.String(), "Container") {
		t.Fatalf("code %d out %q", code, tc.stdout.String())
	}
	tc.saveConfig(savedConfig{User: "bob", Password: "Shown-01"})
	tc.stdout.Reset()
	if code := tc.main([]string{"show-password"}); code != 0 || !strings.Contains(tc.stdout.String(), "Username: bob\nNative password: Shown-01") {
		t.Fatalf("saved user: code %d out %q", code, tc.stdout.String())
	}
	// Both, each labelled.
	tc.saveConfig(savedConfig{Port: 7690, Password: "Shown-01", Container: &containerConfig{Port: 7680, Password: "Shown-02"}})
	tc.stdout.Reset()
	if code := tc.main([]string{"show-password"}); code != 0 || !strings.Contains(tc.stdout.String(), "Username: admin\nNative password: Shown-01\nContainer password: Shown-02\n") {
		t.Fatalf("both: code %d out %q", code, tc.stdout.String())
	}
	// A config only container up saved names no native server.
	tc.saveConfig(savedConfig{Container: &containerConfig{Port: 7680, Password: "Shown-02"}})
	tc.stdout.Reset()
	if code := tc.main([]string{"show-password"}); code != 0 || !strings.Contains(tc.stdout.String(), "Username: admin\nContainer password: Shown-02\n") ||
		strings.Contains(tc.stdout.String(), "Native") {
		t.Fatalf("container only: code %d out %q", code, tc.stdout.String())
	}
	// A container saved before it had its own password says how to set one.
	tc.saveConfig(savedConfig{Port: 7690, Password: "Shown-01", Container: &containerConfig{Port: 7680}})
	tc.stdout.Reset()
	if code := tc.main([]string{"show-password"}); code != 0 || !strings.Contains(tc.stdout.String(), "Native password: Shown-01\n") ||
		!strings.Contains(tc.stdout.String(), "container up --fresh") {
		t.Fatalf("old container: code %d out %q", code, tc.stdout.String())
	}
	tc.saveConfig(savedConfig{NoAuth: true})
	tc.stdout.Reset()
	if code := tc.main([]string{"show-password"}); code != 0 || !strings.Contains(tc.stdout.String(), "disabled") {
		t.Fatalf("no-auth: code %d out %q", code, tc.stdout.String())
	}
}

func TestShowPasswordJSON(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if code := tc.main([]string{"show-password", "--json"}); code != 1 {
		t.Fatalf("no config: code %d", code)
	}
	read := func(args ...string) showPasswordJSON {
		t.Helper()
		tc.stdout.Reset()
		if code := tc.main(append([]string{"show-password"}, args...)); code != 0 {
			t.Fatalf("%v: code %d", args, code)
		}
		var got showPasswordJSON
		if err := json.Unmarshal(tc.stdout.Bytes(), &got); err != nil {
			t.Fatalf("%v: %v in %q", args, err, tc.stdout.String())
		}
		return got
	}
	tc.saveConfig(savedConfig{User: "bob", Port: 7690, Password: "Shown-01", Container: &containerConfig{Port: 7680, Password: "Shown-02"}})
	if got := read("--json"); got != (showPasswordJSON{User: "bob", Native: "Shown-01", Container: "Shown-02"}) {
		t.Fatalf("both: %+v", got)
	}
	tc.saveConfig(savedConfig{NoAuth: true, Password: "Shown-01", Container: &containerConfig{Port: 7680, NoAuth: true, Password: "x"}})
	if got := read("--json"); got != (showPasswordJSON{User: "admin"}) {
		t.Fatalf("no-auth: %+v", got)
	}
	tc.saveConfig(savedConfig{Password: "Shown-01"})
	if got := read("--json=true"); got.Native != "Shown-01" || got.Container != "" {
		t.Fatalf("native only: %+v", got)
	}
	for _, bad := range [][]string{{"--json", "extra"}, {"--nope"}} {
		if code := tc.main(append([]string{"show-password"}, bad...)); code == 0 {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestConfigAllowPathsRoundTrip(t *testing.T) {
	key := strings.Repeat("ab", 32)
	in := savedConfig{Port: 7680, AllowPaths: []string{"/home/a/my notes", "/home/a/x,y"},
		Container: &containerConfig{Port: 7681, AllowPaths: []string{"/home/a/docs"}}}
	data, err := formatUnixConfig(in, key)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\nTERMOTE_ALLOWED_PATHS=\"/home/a/my notes:/home/a/x,y\"\n") ||
		!strings.Contains(string(data), "\nTERMOTE_CONTAINER_ALLOWED_PATHS=\"/home/a/docs\"\n") {
		t.Fatalf("paths not written:\n%s", data)
	}
	out, err := parseUnixConfig(data, func() string { return key })
	if err != nil || strings.Join(out.AllowPaths, "|") != "/home/a/my notes|/home/a/x,y" ||
		out.Container == nil || strings.Join(out.Container.AllowPaths, "|") != "/home/a/docs" {
		t.Fatalf("unix round trip: %+v %v", out, err)
	}
	// None allowed writes no key, so older configs stay byte for byte.
	if b, _ := formatUnixConfig(savedConfig{Container: &containerConfig{}}, key); strings.Contains(string(b), "ALLOWED_PATHS") {
		t.Fatalf("empty paths written:\n%s", b)
	}
	for _, bad := range []savedConfig{
		{AllowPaths: []string{"/a:b"}},
		{Container: &containerConfig{AllowPaths: []string{"/a:b"}}},
		{AllowPaths: []string{"/a\"b"}},
	} {
		if _, err := formatUnixConfig(bad, key); err == nil {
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
	key := strings.Repeat("ab", 32)
	in := savedConfig{Port: 7680, ClaudeConfigDir: "/home/u/work-claude", CodexHome: "/home/u/codex"}
	data, err := formatUnixConfig(in, key)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := parseUnixConfig(data, func() string { return key })
	if out.ClaudeConfigDir != in.ClaudeConfigDir || out.CodexHome != in.CodexHome {
		t.Fatalf("unix = %+v", out)
	}
	if b, _ := formatUnixConfig(savedConfig{}, key); strings.Contains(string(b), "CLAUDE_CONFIG_DIR") || strings.Contains(string(b), "CODEX_HOME") {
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
