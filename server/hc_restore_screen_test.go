package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWithRestoreScreen(t *testing.T) {
	for _, c := range []struct {
		name, in string
		on       bool
		want     string
		err      error
	}{
		{"empty, on", "", true, "restore_screen = true\n", nil},
		{"empty, off", "", false, "", nil},
		{"none, off", "headless = \"80x24\"\n", false, "headless = \"80x24\"\n", nil},
		{"none, on", "headless = \"80x24\"\n[shell]\nprogram = \"zsh\"\n", true,
			"restore_screen = true\nheadless = \"80x24\"\n[shell]\nprogram = \"zsh\"\n", nil},
		{"bare key", "a = 1\nrestore_screen = false\n", true, "a = 1\nrestore_screen = true\n", nil},
		{"double-quoted key", "\"restore_screen\" = true\n", false, "\"restore_screen\" = false\n", nil},
		{"single-quoted key", "  'restore_screen'=false # mine\n", true, "  'restore_screen'=true # mine\n", nil},
		{"comment kept", "restore_screen = true   # keep the screen\n", false, "restore_screen = false   # keep the screen\n", nil},
		{"CRLF kept", "a = 1\r\nrestore_screen = false\r\n", true, "a = 1\r\nrestore_screen = true\r\n", nil},
		{"CRLF, added", "a = 1\r\n", true, "restore_screen = true\r\na = 1\r\n", nil},
		{"no final newline", "restore_screen = false", true, "restore_screen = true", nil},
		{"same value", "restore_screen = true\n", true, "restore_screen = true\n", nil},
		// A key of a table is another key: the top-level one is added.
		{"key after a table", "[x]\nrestore_screen = false\n", true, "restore_screen = true\n[x]\nrestore_screen = false\n", nil},
		{"key after a table, off", "[x]\nrestore_screen = true\n", false, "[x]\nrestore_screen = true\n", nil},
		{"inline table", "t = { restore_screen = false }\n", true, "restore_screen = true\nt = { restore_screen = false }\n", nil},
		// What it cannot place by its lines stays untouched.
		{"in a multi-line string", "s = \"\"\"\nrestore_screen = false\n\"\"\"\n", true, "", errHcConfigChanged},
		{"in a literal multi-line string", "s = '''\nrestore_screen = true\n'''\n", false, "", errHcConfigChanged},
		{"not a boolean", "restore_screen = 1\n", true, "", errHcConfigChanged},
		{"twice", "restore_screen = false\nrestore_screen = false\n", true, "", errHcConfigUnreadable},
		{"value on a later line", "restore_screen = [\n]\n", true, "", errHcConfigChanged},
		{"not TOML", "restore_screen = \n", true, "", errHcConfigUnreadable},
	} {
		got, err := withRestoreScreen(c.in, c.on)
		if !errors.Is(err, c.err) || (err == nil && got != c.want) {
			t.Errorf("%s: %q, %v; want %q, %v", c.name, got, err, c.want, c.err)
		}
	}
}

// restoreScreenEnv is an environment whose core reads the key: config and
// state homes of their own, the core's lock in its state directory.
func restoreScreenEnv(t *testing.T) (env []string, config string) {
	t.Helper()
	dir := t.TempDir()
	env = []string{"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"), "XDG_STATE_HOME=" + filepath.Join(dir, "state"), "HOME=" + dir}
	state := hcStateDir(env)
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "core.lock"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return env, hcConfigPath(env)
}

func TestHcRestoreScreenSetting(t *testing.T) {
	// Windows has no Unix mode bits to check.
	unixPerms := runtime.GOOS != "windows"
	env, path := restoreScreenEnv(t)
	s := newHcSimEnv(t, env, hcRestoreScreenMin)
	ctx := ctx5s(t)
	got := s.m.restoreScreen(ctx)
	if !got.Supported || !got.Readable || got.On || got.Path != homeTilde(path, s.m.home) {
		t.Fatalf("read %+v", got)
	}
	// Reading never makes the file.
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read made the file: %v", err)
	}
	// Off without the file: nothing to write.
	if wrote, err := s.m.setRestoreScreen(ctx, false); wrote || err != nil {
		t.Fatalf("off: %v %v", wrote, err)
	}
	if wrote, err := s.m.setRestoreScreen(ctx, true); !wrote || err != nil {
		t.Fatalf("on: %v %v", wrote, err)
	}
	b, _ := os.ReadFile(path)
	fi, _ := os.Stat(path)
	di, _ := os.Stat(filepath.Dir(path))
	if string(b) != "restore_screen = true\n" || (unixPerms && (fi.Mode().Perm() != 0o600 || di.Mode().Perm() != 0o700)) {
		t.Errorf("made %q %v %v", b, fi.Mode(), di.Mode())
	}
	if got := s.m.restoreScreen(ctx); !got.On {
		t.Errorf("read after on %+v", got)
	}
	if wrote, err := s.m.setRestoreScreen(ctx, true); wrote || err != nil {
		t.Errorf("on again: %v %v", wrote, err)
	}

	// A file of the user's: only the line changes, its mode stays.
	mine := "# mine\nheadless = \"80x24\"\nrestore_screen = true # yes\n\n[shell]\nprogram = \"zsh\"\n"
	os.WriteFile(path, []byte(mine), 0o640)
	os.Chmod(path, 0o640)
	if _, err := s.m.setRestoreScreen(ctx, false); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	fi, _ = os.Stat(path)
	if string(b) != strings.Replace(mine, "true # yes", "false # yes", 1) || (unixPerms && fi.Mode().Perm() != 0o640) {
		t.Errorf("changed %q %v", b, fi.Mode())
	}

	// A symlink stays one; its target changes.
	target := filepath.Join(t.TempDir(), "hc.toml")
	os.WriteFile(target, []byte("restore_screen = false\n"), 0o600)
	os.Remove(path)
	if err := os.Symlink(target, path); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		t.Logf("symlink part skipped: %v", err)
	} else {
		if _, err := s.m.setRestoreScreen(ctx, true); err != nil {
			t.Fatal(err)
		}
		if li, _ := os.Lstat(path); li.Mode()&os.ModeSymlink == 0 {
			t.Error("the symlink was replaced")
		}
		if b, _ := os.ReadFile(target); string(b) != "restore_screen = true\n" {
			t.Errorf("target %q", b)
		}
	}

	// Unreadable or not TOML: said so, left as it is.
	os.Remove(path)
	os.WriteFile(path, []byte("restore_screen = \n"), 0o600)
	if got := s.m.restoreScreen(ctx); got.Readable || got.On {
		t.Errorf("read a broken file %+v", got)
	}
	if _, err := s.m.setRestoreScreen(ctx, true); err != errHcConfigUnreadable {
		t.Errorf("set a broken file: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "restore_screen = \n" {
		t.Errorf("a broken file changed: %q", b)
	}
	os.Remove(path)
	os.Mkdir(path, 0o700)
	if _, err := s.m.setRestoreScreen(ctx, true); err != errHcConfigUnreadable {
		t.Errorf("set over a directory: %v", err)
	}
	os.Remove(path)
	os.WriteFile(path, bytes.Repeat([]byte("#"), hcConfigMax+1), 0o600)
	if _, err := s.m.setRestoreScreen(ctx, true); err != errHcConfigUnreadable {
		t.Errorf("set a file too large: %v", err)
	}
}

// Changed between the read and the rename: refused, the other change kept.
func TestHcRestoreScreenChangedMeanwhile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("restore_screen = false\n"), 0o600)
	before, fi, _, err := readHcConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, []byte("restore_screen = false\nheadless = \"1x1\"\n"), 0o600)
	ok, err := replaceIfUnchanged(path, before, fi, []byte("restore_screen = true\n"), 0o600, hcConfigMax)
	if ok || err != nil {
		t.Fatalf("replace over a change: %v %v", ok, err)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "headless") {
		t.Errorf("the other change lost: %q", b)
	}
}

// Not offered by an older core, nor one whose lock is not where Termote's
// environment points (another config.toml would be read).
func TestHcRestoreScreenUnsupported(t *testing.T) {
	env, path := restoreScreenEnv(t)
	for name, s := range map[string]*hcSim{
		"older core": newHcSimEnv(t, env, "0.1.22"),
		"other lock": newHcSimEnv(t, []string{"XDG_CONFIG_HOME=" + filepath.Dir(filepath.Dir(path)), "XDG_STATE_HOME=" + t.TempDir()}, hcRestoreScreenMin),
	} {
		ctx := ctx5s(t)
		if got := s.m.restoreScreen(ctx); got.Supported || got.On {
			t.Errorf("%s: read %+v", name, got)
		}
		if _, err := s.m.setRestoreScreen(ctx, true); err != errHcConfigUnsupported {
			t.Errorf("%s: set: %v", name, err)
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file made: %v", err)
	}
}

// restoreScreenDo calls the route as a, a nil a for no client at all.
func restoreScreenDo(t *testing.T, m Mux, a *authInfo, method, body string) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	registerHcRestoreScreenRoute(mux, m)
	r := httptest.NewRequest(method, "/api/mux/hc/restore-screen", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if a != nil {
		r = r.WithContext(withAuth(r.Context(), *a))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	out := map[string]any{}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestHcRestoreScreenRoute(t *testing.T) {
	env, path := restoreScreenEnv(t)
	s := newHcSimEnv(t, env, hcRestoreScreenMin)
	full := &authInfo{Kind: authSession, Role: roleFull}
	device := &authInfo{Kind: authDevice, Role: roleFull, DeviceID: "d1"}
	view := &authInfo{Kind: authDevice, Role: roleView, DeviceID: "d2"}
	socket := &authInfo{Kind: authLocal, Role: roleFull}
	bridge := &authInfo{Kind: authMachine, Role: roleFull}
	browserBridge := &authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "password"}

	if code, out := restoreScreenDo(t, s.m, full, http.MethodGet, ""); code != 200 || out["supported"] != true || out["on"] != false {
		t.Fatalf("get = %d %v", code, out)
	}
	// A view-only client learns nothing, not even the path.
	if code, out := restoreScreenDo(t, s.m, view, http.MethodGet, ""); code != 200 || out["supported"] != false || out["path"] != nil {
		t.Errorf("get as view = %d %v", code, out)
	}
	if code, _ := restoreScreenDo(t, s.m, view, http.MethodPut, `{"on":true}`); code != http.StatusForbidden {
		t.Errorf("put as view = %d", code)
	}
	// Only a browser signed in (here, or where the bridge comes from).
	for name, a := range map[string]*authInfo{"socket": socket, "bridge": bridge} {
		if code, out := restoreScreenDo(t, s.m, a, http.MethodPut, `{"on":true}`); code != 403 || out["code"] != "hc_config_browser_only" {
			t.Errorf("put as %s = %d %v", name, code, out)
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("written by a client that may not: %v", err)
	}
	for _, body := range []string{`{}`, `{"on":"yes"}`, strings.Repeat(" ", hcRestoreScreenBody+1) + `{"on":true}`} {
		if code, _ := restoreScreenDo(t, s.m, full, http.MethodPut, body); code < 400 || code >= 500 {
			t.Errorf("put %.20q = %d", body, code)
		}
	}
	logs := captureLog(t)
	if code, out := restoreScreenDo(t, s.m, device, http.MethodPut, `{"on":true}`); code != 200 || out["on"] != true {
		t.Fatalf("put as device = %d %v", code, out)
	}
	if code, out := restoreScreenDo(t, s.m, browserBridge, http.MethodPut, `{"on":false}`); code != 200 || out["on"] != false {
		t.Fatalf("put over the bridge from a browser = %d %v", code, out)
	}
	if a := logs.String(); strings.Count(a, "audit: hc_restore_screen") != 2 {
		t.Errorf("audit = %q", a)
	}
	// A broken file: a code, never the parser's text.
	os.WriteFile(path, []byte("restore_screen = \n"), 0o600)
	if code, out := restoreScreenDo(t, s.m, full, http.MethodPut, `{"on":true}`); code != 409 || out["code"] != "hc_config_unreadable" {
		t.Errorf("put over a broken file = %d %v", code, out)
	}
	if code, _ := restoreScreenDo(t, s.m, full, http.MethodPost, `{"on":true}`); code != http.StatusMethodNotAllowed {
		t.Errorf("post = %d", code)
	}
}

// On another backend it is not offered.
func TestHcRestoreScreenOtherBackend(t *testing.T) {
	m := &fakeMux{}
	full := &authInfo{Kind: authSession, Role: roleFull}
	if code, out := restoreScreenDo(t, m, full, http.MethodGet, ""); code != 200 || out["supported"] != false {
		t.Errorf("get = %d %v", code, out)
	}
	if code, out := restoreScreenDo(t, m, full, http.MethodPut, `{"on":true}`); code != 409 || out["code"] != "hc_config_unsupported" {
		t.Errorf("put = %d %v", code, out)
	}
}

func TestHomeTilde(t *testing.T) {
	for path, want := range map[string]string{
		"/h/.config/herdr-core/config.toml": filepath.Join("~", ".config", "herdr-core", "config.toml"),
		"/hx/config.toml":                   "/hx/config.toml",
		"/etc/hc.toml":                      "/etc/hc.toml",
	} {
		if got := homeTilde(path, "/h"); got != want {
			t.Errorf("homeTilde(%q) = %q", path, got)
		}
	}
	if homeTilde("/h/x", "") != "/h/x" {
		t.Error("no home")
	}
}
