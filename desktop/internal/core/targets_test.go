package core

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"unicode/utf16"
)

func TestTargetCommand(t *testing.T) {
	w := WSLTarget("Ubuntu-24.04")
	if w.ID != "wsl:Ubuntu-24.04" || w.Label != "WSL: Ubuntu-24.04" {
		t.Fatalf("%+v", w)
	}
	want := []string{"wsl.exe", "-d", "Ubuntu-24.04", "--exec", "/bin/sh", "-lc", toolScript, "termote", "desktop-link"}
	if got := w.Command("desktop-link"); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	n := NativeTarget("/x/termote")
	if got := n.Command("status", "--json"); !reflect.DeepEqual(got, []string{"/x/termote", "status", "--json"}) {
		t.Fatalf("%q", got)
	}
	if got := NativeTarget("").Command("x"); len(got) != 2 || got[0] == "" {
		t.Fatalf("%q", got)
	}
}

// Tool runs only termote or brew (bare, or by a clean absolute path), and
// passes the name and the arguments as the shell's $0 and "$@".
func TestTargetTool(t *testing.T) {
	w := WSLTarget("Debian")
	want := []string{"wsl.exe", "-d", "Debian", "--exec", "/bin/sh", "-lc", toolScript,
		"/home/linuxbrew/.linuxbrew/bin/brew", "upgrade", "a b;c", "$(id)"}
	if got := w.Tool("/home/linuxbrew/.linuxbrew/bin/brew", "upgrade", "a b;c", "$(id)"); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	for _, name := range []string{"sh", "termote;id", "$(id)", "brew ", "../brew", "/opt/../bin/brew", "bin/brew", "/usr/bin/curl", "", "-brew"} {
		if got := w.Tool(name); got != nil {
			t.Errorf("%q: %q", name, got)
		}
		if got := NativeTarget("/x/termote").Tool(name); got != nil {
			t.Errorf("native %q: %q", name, got)
		}
	}
	n := NativeTarget("/x/termote")
	if got := n.Tool("/opt/homebrew/bin/brew", "upgrade", "termote"); !reflect.DeepEqual(got, []string{"/opt/homebrew/bin/brew", "upgrade", "termote"}) {
		t.Fatalf("%q", got)
	}
	if got := n.Tool("brew"); !reflect.DeepEqual(got, []string{"brew"}) {
		t.Fatalf("%q", got)
	}
}

// The script never parses what it runs: run by a real shell, ;, $() and
// spaces reach the command as they are.
func TestToolScriptKeepsArguments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /bin/sh")
	}
	out, err := exec.Command("/bin/sh", "-c", toolScript, "printf", `%s|`, "a b;c", "$(echo x)", "`id`").Output()
	if err != nil || string(out) != "a b;c|$(echo x)|`id`|" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestFindTermote(t *testing.T) {
	home := t.TempDir()
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	notFound := func(string) (string, error) { return "", errors.New("no") }
	if got := findTermote(func(string) (string, error) { return "/usr/bin/termote", nil }, env(nil), "linux"); got != "/usr/bin/termote" {
		t.Fatal(got)
	}
	// ~/.local/bin when not on PATH.
	bin := filepath.Join(home, ".local", "bin", "termote")
	_ = os.MkdirAll(filepath.Dir(bin), 0o700)
	_ = os.WriteFile(bin, nil, 0o700)
	if got := findTermote(notFound, env(map[string]string{"HOME": home}), "linux"); got != bin {
		t.Fatal(got)
	}
	// The installer's current version when its link did not run, under
	// XDG_DATA_HOME when set (absolute), else ~/.local/share.
	home2 := t.TempDir()
	cur := filepath.Join(home2, ".local", "share", "termote", "current", "bin", "termote")
	_ = os.MkdirAll(filepath.Dir(cur), 0o700)
	_ = os.WriteFile(cur, nil, 0o700)
	if got := findTermote(notFound, env(map[string]string{"HOME": home2, "XDG_DATA_HOME": "rel"}), "darwin"); got != cur {
		t.Fatal(got)
	}
	xdg := t.TempDir()
	xcur := filepath.Join(xdg, "termote", "current", "bin", "termote")
	_ = os.MkdirAll(filepath.Dir(xcur), 0o700)
	_ = os.WriteFile(xcur, nil, 0o700)
	if got := findTermote(notFound, env(map[string]string{"HOME": t.TempDir(), "XDG_DATA_HOME": xdg}), "linux"); got != xcur {
		t.Fatal(got)
	}
	if got := findTermote(notFound, env(map[string]string{"HOME": t.TempDir()}), "linux"); got != "termote" && got != "/usr/local/bin/termote" &&
		got != "/opt/homebrew/bin/termote" && got != "/home/linuxbrew/.linuxbrew/bin/termote" {
		t.Fatal(got)
	}
	// Windows: the .cmd on PATH is skipped for the install's current version.
	local := t.TempDir()
	root := filepath.Join(local, "termote")
	exe := filepath.Join(root, "versions", "2.37.0", "bin", "termote.exe")
	_ = os.MkdirAll(filepath.Dir(exe), 0o700)
	_ = os.WriteFile(exe, nil, 0o700)
	_ = os.WriteFile(filepath.Join(root, "current.txt"), []byte("2.37.0\r\n"), 0o600)
	cmd := func(string) (string, error) { return `C:\x\bin\termote.CMD`, nil }
	if got := findTermote(cmd, env(map[string]string{"LOCALAPPDATA": local}), "windows"); got != exe {
		t.Fatal(got)
	}
	for _, bad := range []string{"..", "../x", `a\b`, ""} {
		_ = os.WriteFile(filepath.Join(root, "current.txt"), []byte(bad), 0o600)
		if got := findTermote(cmd, env(map[string]string{"LOCALAPPDATA": local}), "windows"); got != "termote" {
			t.Fatalf("%q: %s", bad, got)
		}
	}
}

func utf16le(s string, bom bool) []byte {
	var out []byte
	if bom {
		out = append(out, 0xff, 0xfe)
	}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

func TestParseWSLList(t *testing.T) {
	want := []string{"Ubuntu", "Debian-12"}
	text := "Ubuntu\r\ndocker-desktop\r\nDocker-Desktop-Data\r\n\r\nDebian-12\r\nbad name\r\n-x\r\n"
	for name, in := range map[string][]byte{
		"utf-16":     utf16le(text, false),
		"utf-16 bom": utf16le(text, true),
		"utf-8":      []byte(text),
		"utf-8 bom":  []byte("\ufeff" + text),
	} {
		if got := ParseWSLList(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := ParseWSLList(nil); got != nil {
		t.Fatal(got)
	}
	long := make([]byte, 65)
	for i := range long {
		long[i] = 'a'
	}
	if validDistro(string(long)) || !validDistro("a.b_c-1") {
		t.Fatal("validDistro")
	}
}

func TestSettings(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	if s := LoadSettings(dir); s.Target != "" {
		t.Fatal(s)
	}
	if err := SaveSettings(dir, Settings{Target: "wsl:Ubuntu"}); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(dir); s.Target != "wsl:Ubuntu" {
		t.Fatal(s)
	}
	if CookiePath(dir, NativeTarget("")) != filepath.Join(dir, "cookies-local.json") ||
		CookiePath(dir, WSLTarget("Ubuntu")) != filepath.Join(dir, "cookies-wsl-Ubuntu.json") {
		t.Fatal("CookiePath")
	}
	ts := []Target{NativeTarget(""), WSLTarget("Ubuntu")}
	if PickTarget(ts, "wsl:Ubuntu").Distro != "Ubuntu" || PickTarget(ts, "gone").ID != LocalTarget {
		t.Fatal("PickTarget")
	}
	if d, err := ConfigDir(); err != nil || filepath.Base(d) != "termote-desktop" {
		t.Fatal(d, err)
	}
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AppData", "")
	t.Setenv("LocalAppData", "")
	if _, err := ConfigDir(); err == nil {
		t.Fatal("no config dir")
	}
	dirOf := func(d string) func() (string, error) { return func() (string, error) { return d, nil } }
	if d, _ := configDir("windows", false, dirOf("roaming"), dirOf("local")); d != filepath.Join("local", "termote-desktop") {
		t.Fatal("windows:", d)
	}
	if d, _ := configDir("windows", true, dirOf("roaming"), dirOf("local")); d != filepath.Join("local", "termote-desktop-store") {
		t.Fatal("windows, packaged:", d)
	}
	if d, _ := configDir("linux", false, dirOf("config"), dirOf("cache")); d != filepath.Join("config", "termote-desktop") {
		t.Fatal("linux:", d)
	}
	if webviewDataDir(false, "cfg") != "" || webviewDataDir(true, "cfg") != filepath.Join("cfg", "webview2") {
		t.Fatal("webviewDataDir")
	}
	if got := ListTargets("/x"); len(got) == 0 || got[0].ID != LocalTarget {
		t.Fatal(got)
	}
}
