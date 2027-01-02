package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAutostart is a registration held in memory.
type fakeAutostart struct {
	path, why  string
	entry      autostartEntry
	readErr    error
	writeErr   error
	removeErr  error
	unverif    bool
	writes     int
	removes    int
	writtenFor string
}

func (f *fakeAutostart) location() (string, string)    { return f.path, f.why }
func (f *fakeAutostart) read() (autostartEntry, error) { return f.entry, f.readErr }
func (f *fakeAutostart) write(p string) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.writes++
	f.writtenFor = p
	f.entry = autostartEntry{present: true, target: p}
	return nil
}
func (f *fakeAutostart) remove() error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removes++
	f.entry = autostartEntry{}
	return nil
}
func (f *fakeAutostart) unverified() bool          { return f.unverif }
func (f *fakeAutostart) oldPath(p string) string   { return p + ".old" }
func (f *fakeAutostart) samePath(a, b string) bool { return a == b }

func TestAutostartState(t *testing.T) {
	f := &fakeAutostart{path: "/app"}
	a := &Autostart{plat: f}
	for _, tc := range []struct {
		name  string
		set   func()
		state AutostartState
		on    bool
	}{
		{"off", func() {}, AutostartOff, false},
		{"on", func() { f.entry = autostartEntry{present: true, target: "/app"} }, AutostartOn, true},
		{"unverified", func() { f.unverif = true }, AutostartUnverified, true},
		{"disabled", func() { f.unverif, f.entry.disabled = false, true }, AutostartDisabledBySystem, false},
		{"policy on", func() { f.entry = autostartEntry{present: true, policy: true} }, AutostartManagedByPolicy, true},
		{"policy off", func() { f.entry = autostartEntry{policy: true} }, AutostartManagedByPolicy, false},
		{"unreadable", func() { f.readErr = errors.New("no") }, AutostartOff, false},
		{"unavailable", func() { f.readErr, f.why = nil, AutostartReasonDev }, AutostartUnavailable, false},
	} {
		tc.set()
		s := a.State()
		if s.State != tc.state || s.On() != tc.on {
			t.Errorf("%s: %+v", tc.name, s)
		}
	}
	if s := a.State(); s.Reason != AutostartReasonDev {
		t.Fatalf("reason: %+v", s)
	}
}

func TestAutostartSet(t *testing.T) {
	f := &fakeAutostart{path: "/app"}
	a := &Autostart{plat: f}
	if err := a.Set(true); err != nil || f.writes != 1 || f.writtenFor != "/app" {
		t.Fatalf("on: %v %+v", err, f)
	}
	// Already registered, by this copy or another: kept as it is.
	f.entry.target = "/other"
	if err := a.Set(true); err != nil || f.writes != 1 || f.entry.target != "/other" {
		t.Fatalf("on again: %v %+v", err, f)
	}
	if err := a.Set(false); err != nil || f.removes != 1 || f.entry.present {
		t.Fatalf("off: %v %+v", err, f)
	}
	// Off with nothing registered removes nothing.
	if err := a.Set(false); err != nil || f.removes != 1 {
		t.Fatalf("off again: %v %+v", err, f)
	}
	// Turned off in the OS's settings: never turned on again here, but off
	// removes it.
	f.entry = autostartEntry{present: true, target: "/app", disabled: true}
	if err := a.Set(true); !errors.Is(err, ErrAutostartRefused) || !f.entry.disabled {
		t.Fatalf("on after the OS turned it off: %v", err)
	}
	if err := a.Set(false); err != nil || f.entry.present {
		t.Fatalf("off after the OS turned it off: %v", err)
	}
	f.why = AutostartReasonTemp
	if err := a.Set(true); !errors.Is(err, ErrAutostartRefused) || f.entry.present {
		t.Fatalf("unavailable: %v", err)
	}
	f.why = ""
	f.readErr = errors.New("unreadable")
	if err := a.Set(true); err == nil {
		t.Fatal("on over an unreadable registration")
	}
	// Off when unreadable still tries to remove.
	if err := a.Set(false); err != nil || f.removes != 3 {
		t.Fatalf("off unreadable: %v %d", err, f.removes)
	}
	f.readErr = nil
	f.writeErr = errors.New("disk full")
	if err := a.Set(true); err == nil {
		t.Fatal("a failed write said nothing")
	}
	f.removeErr = errors.New("denied")
	f.entry = autostartEntry{present: true, target: "/app"}
	if err := a.Set(false); err == nil {
		t.Fatal("a failed removal said nothing")
	}
	f.writeErr, f.removeErr = nil, nil
	// The organization's policy: what it holds is no error, the other way
	// is refused, and nothing is written or removed.
	writes, removes := f.writes, f.removes
	f.entry = autostartEntry{present: true, target: "/app", policy: true}
	if err := a.Set(true); err != nil {
		t.Fatalf("on when the policy turned it on: %v", err)
	}
	if err := a.Set(false); !errors.Is(err, ErrAutostartRefused) {
		t.Fatalf("off against the policy: %v", err)
	}
	f.entry = autostartEntry{policy: true}
	if err := a.Set(false); err != nil {
		t.Fatalf("off when the policy turned it off: %v", err)
	}
	if err := a.Set(true); !errors.Is(err, ErrAutostartRefused) {
		t.Fatalf("on against the policy: %v", err)
	}
	if f.writes != writes || f.removes != removes {
		t.Fatalf("the policy's setting changed: %d %d", f.writes, f.removes)
	}
}

// Repair points the registration at this copy only when the file it runs
// is gone or is self-update's .old: never one that runs another copy.
func TestAutostartRepair(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "self")
	other := filepath.Join(dir, "other")
	os.WriteFile(other, []byte("x"), 0o755)
	f := &fakeAutostart{path: self}
	a := &Autostart{plat: f}
	for _, tc := range []struct {
		name   string
		entry  autostartEntry
		repair bool
	}{
		{"none", autostartEntry{}, false},
		{"this copy", autostartEntry{present: true, target: self}, false},
		{"another copy still there", autostartEntry{present: true, target: other}, false},
		{"turned off in the OS", autostartEntry{present: true, target: filepath.Join(dir, "gone"), disabled: true}, false},
		{"gone", autostartEntry{present: true, target: filepath.Join(dir, "gone")}, true},
		{"unreadable command", autostartEntry{present: true}, true},
		{"self-update's old", autostartEntry{present: true, target: self + ".old"}, true},
		{"the policy's", autostartEntry{present: true, target: filepath.Join(dir, "gone"), policy: true}, false},
	} {
		f.entry, f.writes = tc.entry, 0
		if tc.name == "self-update's old" {
			os.WriteFile(self+".old", []byte("x"), 0o755)
		}
		got := a.Repair()
		if got != tc.repair || (f.writes == 1) != tc.repair {
			t.Errorf("%s: repaired %v (%d writes)", tc.name, got, f.writes)
		}
		if tc.repair && f.entry.target != self {
			t.Errorf("%s: now %q", tc.name, f.entry.target)
		}
	}
	f.entry = autostartEntry{present: true, target: filepath.Join(dir, "gone")}
	f.why = AutostartReasonDev
	if a.Repair() {
		t.Fatal("a copy that cannot be registered repaired")
	}
	f.why, f.readErr = "", errors.New("no")
	if a.Repair() {
		t.Fatal("repaired an unreadable registration")
	}
	f.readErr, f.writeErr = nil, errors.New("no")
	if a.Repair() {
		t.Fatal("a failed write reported as repaired")
	}
}

func TestAutostartLaunch(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		nonce string
		want  bool
	}{
		{nil, "", false},
		{[]string{"--autostart"}, "", true},
		{[]string{"x", "--autostart"}, "", true},
		{[]string{"--autostart=1"}, "", false},
		{[]string{"--autostart"}, "abc", false},
	} {
		if got := AutostartLaunch(tc.args, tc.nonce); got != tc.want {
			t.Errorf("%v %q: %v", tc.args, tc.nonce, got)
		}
	}
}

func TestUnderTemp(t *testing.T) {
	tmp := t.TempDir()
	for _, tc := range []struct {
		path string
		want bool
	}{
		{filepath.Join(tmp, "a", "app"), true},
		{tmp, false},
		{filepath.Join(filepath.Dir(tmp), "elsewhere"), false},
		{filepath.Join(tmp+"x", "app"), false},
	} {
		if got := underTemp(tc.path, tmp); got != tc.want {
			t.Errorf("%s: %v", tc.path, got)
		}
	}
	if underTemp(filepath.Join(tmp, "a"), "") {
		t.Fatal("no temp dir")
	}
	// A file that exists, reached through a link to the temp dir.
	os.WriteFile(filepath.Join(tmp, "f"), nil, 0o600)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(tmp, link); err == nil && !underTemp(filepath.Join(tmp, "f"), link) {
		t.Fatal("a temp dir behind a link")
	}
}

func TestRunValue(t *testing.T) {
	exe := `C:\Users\A B\Termote\termote-desktop.exe`
	cmd := runValue(exe)
	if cmd != `"C:\Users\A B\Termote\termote-desktop.exe" --autostart` {
		t.Fatal(cmd)
	}
	for in, want := range map[string]string{
		cmd:                      exe,
		`C:\x\t.exe --autostart`: `C:\x\t.exe`,
		`C:\x\t.exe`:             `C:\x\t.exe`,
		`"C:\unclosed`:           "",
		`  "C:\a b\t.exe"`:       `C:\a b\t.exe`,
	} {
		if got := runTarget(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestStartupApprovedOff(t *testing.T) {
	for _, tc := range []struct {
		v   []byte
		off bool
	}{
		{nil, false},
		{[]byte{}, false},
		{[]byte{0x02, 0, 0}, false},
		{[]byte{0x06, 0, 0}, false},
		{[]byte{0x03, 0, 0}, true},
		{[]byte{0x01}, true},
	} {
		if got := startupApprovedOff(tc.v); got != tc.off {
			t.Errorf("% x: %v", tc.v, got)
		}
	}
}

// The autostart file names the path in one quoted argument that a desktop
// reads back to the same path, whatever it holds.
func TestDesktopEntry(t *testing.T) {
	for _, p := range []string{
		"/home/a/Apps/Termote.AppImage",
		"/home/a/My Apps/Termote 1.AppImage",
		`/home/a/100% "fun"/$HOME/` + "`x`" + `/back\slash/Termote.AppImage`,
	} {
		data, err := desktopEntry(p)
		if err != nil {
			t.Fatal(err)
		}
		e := parseDesktopEntry(data)
		if !e.present || e.disabled || e.target != p {
			t.Errorf("%q: read back %+v\n%s", p, e, data)
		}
		s := string(data)
		for _, want := range []string{"[Desktop Entry]\n", "Type=Application\n", "Name=Termote\n", " --autostart\n", "X-GNOME-Autostart-enabled=true\n", "TryExec=" + strings.ReplaceAll(p, `\`, `\\`) + "\n"} {
			if !strings.Contains(s, want) {
				t.Errorf("%q: no %q in\n%s", p, want, s)
			}
		}
		if strings.Contains(s, "NoDisplay") || strings.Count(s, "\n") != 7+len(locales) {
			t.Errorf("%q: unexpected lines\n%s", p, s)
		}
	}
	exec := string(must(desktopEntry(`/a/%"$` + "`" + `\b`)))
	if !strings.Contains(exec, `Exec="/a/%%\\"\\$\\`+"`"+`\\\\b" --autostart`) {
		t.Fatalf("escapes: %s", exec)
	}
	for _, bad := range []string{"relative/app", "/a/new\nline", "/a/tab\tx"} {
		if _, err := desktopEntry(bad); err == nil {
			t.Errorf("%q: written", bad)
		}
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func TestParseDesktopEntry(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		want       autostartEntry
	}{
		{"hidden", "[Desktop Entry]\nExec=/a/b --autostart\nHidden=true\n", autostartEntry{present: true, target: "/a/b", disabled: true}},
		{"gnome off", "[Desktop Entry]\nExec=\"/a b/c\"\nX-GNOME-Autostart-enabled=false\n", autostartEntry{present: true, target: "/a b/c", disabled: true}},
		{"gnome on", "# x\n[Desktop Entry]\n Exec = /a/b\nX-GNOME-Autostart-enabled=true\nHidden=false\nbroken\n", autostartEntry{present: true, target: "/a/b"}},
		{"other group", "[Desktop Entry]\nExec=/a/b\n[Desktop Action x]\nExec=/c\nHidden=true\n", autostartEntry{present: true, target: "/a/b"}},
		{"escaped", "[Desktop Entry]\nExec=/a\\sb\n", autostartEntry{present: true, target: "/a"}},
		{"string escapes", "[Desktop Entry]\nExec=\"/a\\sb\\tc\\nd\\re\\\\\\\\f\"\n", autostartEntry{present: true, target: "/a b\tc\nd\re\\f"}},
		{"unclosed", "[Desktop Entry]\nExec=\"/a/b\n", autostartEntry{present: true}},
		{"trailing backslash", "[Desktop Entry]\nExec=/a\\", autostartEntry{present: true, target: "/a\\"}},
	} {
		if got := parseDesktopEntry([]byte(tc.data)); got != tc.want {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}

func TestLaunchAgentPlist(t *testing.T) {
	exe := `/Applications/Ter <mote> & "co".app/Contents/MacOS/termote-desktop`
	data, err := launchAgentPlist(exe)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"`,
		`<plist version="1.0">`,
		"<key>Label</key>", "<string>app.ohnice.termote.autostart</string>",
		"<key>RunAtLoad</key>", "<true></true>",
		"<string>--autostart</string>",
		"Ter &lt;mote&gt; &amp; &#34;co&#34;.app",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "KeepAlive") {
		t.Fatal("kept alive")
	}
	e := parseLaunchAgent(data)
	if !e.present || e.disabled || e.target != exe {
		t.Fatalf("read back %+v", e)
	}
	for _, bad := range []string{"relative", "/a/b\nc"} {
		if _, err := launchAgentPlist(bad); err == nil {
			t.Errorf("%q: written", bad)
		}
	}
}

func TestParseLaunchAgent(t *testing.T) {
	disabled := `<plist><dict><key>Disabled</key><true/><key>ProgramArguments</key><array><string>/x</string><string>/y</string></array></dict></plist>`
	if e := parseLaunchAgent([]byte(disabled)); !e.disabled || e.target != "/x" {
		t.Fatalf("disabled: %+v", e)
	}
	// A nested array or a Disabled deeper down is not the agent's.
	nested := `<plist><dict><key>Other</key><dict><key>ProgramArguments</key><array><string>/n</string></array><key>Disabled</key><true/></dict><key>ProgramArguments</key><array><string>/z</string></array></dict></plist>`
	if e := parseLaunchAgent([]byte(nested)); e.disabled || e.target != "/z" {
		t.Fatalf("nested: %+v", e)
	}
	if e := parseLaunchAgent([]byte("not xml <")); !e.present || e.target != "" {
		t.Fatalf("broken: %+v", e)
	}
}

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	target := filepath.Join(dir, "target")
	os.WriteFile(target, []byte("keep"), 0o600)
	if err := os.Symlink(target, p); err != nil {
		t.Skip("no symlinks:", err)
	}
	if err := replaceFile(p, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatal("written through the link")
	}
	if b, _ := os.ReadFile(p); string(b) != "new" {
		t.Fatal("not written")
	}
	if err := replaceFile(filepath.Join(dir, "missing", "f"), nil, 0o644); err == nil {
		t.Fatal("wrote in a missing dir")
	}
	if err := removeIfThere(p); err != nil {
		t.Fatal(err)
	}
	if err := removeIfThere(p); err != nil {
		t.Fatal("gone already:", err)
	}
}
