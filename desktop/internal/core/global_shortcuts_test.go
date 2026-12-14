package core

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAcceleratorFromChord(t *testing.T) {
	ok := []struct{ chord, goos, want string }{
		{"Mod+Shift+P", "linux", "CmdOrCtrl+Shift+P"},
		{"Mod+Shift+P", "darwin", "CmdOrCtrl+Shift+P"},
		{"Mod+Alt+Space", "windows", "CmdOrCtrl+OptionOrAlt+Space"},
		{"Ctrl+Alt+1", "darwin", "Ctrl+OptionOrAlt+1"},
		// Off macOS, Ctrl is Mod's key.
		{"Ctrl+Alt+1", "linux", "CmdOrCtrl+OptionOrAlt+1"},
		{"Meta+Shift+K", "windows", "Shift+Super+K"},
		{"Meta+Shift+K", "linux", "Shift+Super+K"},
		// On macOS, Meta is Cmd: Mod's key.
		{"Meta+Shift+K", "darwin", "CmdOrCtrl+Shift+K"},
		{"Alt+F5", "linux", "OptionOrAlt+F5"},
		{"Mod+F24", "windows", "CmdOrCtrl+F24"},
		{"Mod+Shift+ArrowUp", "linux", "CmdOrCtrl+Shift+Up"},
		{"Mod+ArrowDown", "linux", "CmdOrCtrl+Down"},
		{"Mod+ArrowLeft", "linux", "CmdOrCtrl+Left"},
		{"Mod+ArrowRight", "linux", "CmdOrCtrl+Right"},
		{"Mod+Comma", "linux", "CmdOrCtrl+,"},
		{"Mod+Period", "linux", "CmdOrCtrl+."},
		{"Mod+Slash", "linux", "CmdOrCtrl+/"},
		{"Mod+Semicolon", "linux", "CmdOrCtrl+;"},
		{"Mod+Quote", "linux", "CmdOrCtrl+'"},
		{"Mod+BracketLeft", "linux", "CmdOrCtrl+["},
		{"Mod+BracketRight", "linux", "CmdOrCtrl+]"},
		{"Mod+Backslash", "linux", "CmdOrCtrl+\\"},
		{"Mod+Alt+Minus", "linux", "CmdOrCtrl+OptionOrAlt+-"},
		{"Mod+Alt+Equal", "linux", "CmdOrCtrl+OptionOrAlt+="},
		{"Mod+Backquote", "linux", "CmdOrCtrl+`"},
		{"Mod+Ctrl+Alt+Shift+0", "darwin", "CmdOrCtrl+Ctrl+OptionOrAlt+Shift+0"},
		// The app's Reload with another modifier is not the app's.
		{"Mod+Alt+Shift+R", "linux", "CmdOrCtrl+OptionOrAlt+Shift+R"},
	}
	for _, c := range ok {
		got, err := AcceleratorFromChord(c.chord, c.goos)
		if err != nil || got != c.want {
			t.Errorf("%s on %s = %q, %v; want %q", c.chord, c.goos, got, err, c.want)
		}
	}
	bad := []struct{ chord, goos string }{
		{"", "linux"},
		{"P", "linux"},
		{"F5", "linux"},
		{"Shift+P", "linux"},
		{"Shift+F5", "windows"},
		{"Mod+Enter", "linux"},
		{"Mod+Tab", "linux"},
		{"Mod+Escape", "linux"},
		{"Mod+F0", "linux"},
		{"Mod+F01", "linux"},
		{"Mod+F25", "linux"},
		{"Mod+p", "linux"},
		{"Mod+Shift+", "linux"},
		{"Mod+Mod+P", "linux"},
		{"Hyper+P", "linux"},
		{"mod+P", "linux"},
		{"Mod++", "linux"},
		// The app's own Reload and Quit, whichever way written.
		{"Mod+Shift+R", "linux"},
		{"Mod+Shift+Q", "windows"},
		{"Ctrl+Shift+Q", "linux"},
		{"Meta+Shift+R", "darwin"},
		// The interface size and full screen.
		{"Mod+Equal", "linux"},
		{"Mod+Shift+Equal", "windows"},
		{"Mod+Minus", "windows"},
		{"Ctrl+Minus", "linux"},
		{"Mod+0", "darwin"},
		{"Mod+Ctrl+F", "darwin"},
		{"Mod+Shift+" + strings.Repeat("A", 60), "linux"},
	}
	for _, c := range bad {
		if got, err := AcceleratorFromChord(c.chord, c.goos); !errors.Is(err, ErrBadShortcut) {
			t.Errorf("%q on %s = %q, %v; want refused", c.chord, c.goos, got, err)
		}
	}
	// Ctrl+Cmd+F is full screen on macOS only; Ctrl+Minus is not the
	// app's on macOS (Cmd+- is).
	for chord, want := range map[string]string{"Mod+Ctrl+F": "CmdOrCtrl+F", "Ctrl+Minus": "Ctrl+-"} {
		goos := "linux"
		if chord == "Ctrl+Minus" {
			goos = "darwin"
		}
		if got, err := AcceleratorFromChord(chord, goos); err != nil || got != want {
			t.Errorf("%s on %s = %q, %v", chord, goos, got, err)
		}
	}
	// Mod with Ctrl off macOS is one key.
	if got, err := AcceleratorFromChord("Mod+Ctrl+Shift+P", "linux"); err != nil || got != "CmdOrCtrl+Shift+P" {
		t.Errorf("Mod+Ctrl off macOS = %q, %v", got, err)
	}
}

func TestFormatChord(t *testing.T) {
	for _, c := range []struct{ chord, goos, want string }{
		{"Mod+Shift+P", "linux", "Ctrl+Shift+P"},
		{"Mod+Shift+P", "darwin", "⇧⌘P"},
		{"Ctrl+Alt+Shift+ArrowUp", "darwin", "⌃⌥⇧↑"},
		{"Meta+Alt+Comma", "windows", "Win+Alt+,"},
		{"Mod+Space", "windows", "Ctrl+Space"},
	} {
		if got := FormatChord(c.chord, c.goos); got != c.want {
			t.Errorf("%s on %s = %q, want %q", c.chord, c.goos, got, c.want)
		}
	}
}

func TestShortcutModeFor(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	yes := func() bool { return true }
	no := func() bool { return false }
	asked := false
	never := func() bool { asked = true; return true }
	for _, c := range []struct {
		goos   string
		env    map[string]string
		portal func() bool
		want   ShortcutMode
	}{
		{"windows", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, never, ShortcutsDirect},
		{"darwin", nil, never, ShortcutsDirect},
		{"linux", map[string]string{"XDG_SESSION_TYPE": "x11", "WAYLAND_DISPLAY": "wayland-0"}, never, ShortcutsDirect},
		{"linux", map[string]string{"DISPLAY": ":0"}, never, ShortcutsDirect},
		{"linux", map[string]string{"XDG_SESSION_TYPE": "Wayland"}, yes, ShortcutsPortal},
		{"linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, yes, ShortcutsPortal},
		{"linux", map[string]string{"XDG_SESSION_TYPE": "wayland"}, no, ShortcutsUnsupported},
	} {
		if got := ShortcutModeFor(c.goos, env(c.env), c.portal); got != c.want {
			t.Errorf("%s %v = %s, want %s", c.goos, c.env, got, c.want)
		}
	}
	if asked {
		t.Error("the portal was asked off Wayland")
	}
	if CurrentShortcutMode("windows") != ShortcutsDirect {
		t.Error("CurrentShortcutMode off Linux")
	}
}

// Wails 3.1.0's Wayland backend starts each refusal with "global
// shortcuts:" (global_shortcut_linux_portal.go). Check this text again on
// a Wails upgrade (docs/release-guide.md).
func TestPortalRefusal(t *testing.T) {
	for _, msg := range []string{
		"global shortcuts: cannot connect to session bus: no bus",
		"global shortcuts: portal session failed: refused",
		"global shortcuts: BindShortcuts failed: x",
		"global shortcuts: portal did not grant shortcuts (response 1); they will not fire",
	} {
		if !PortalRefusal(errors.New(msg)) {
			t.Errorf("%q not a refusal", msg)
		}
	}
	for _, err := range []error{nil, errors.New("failed to register global shortcut \"Ctrl+P\": x"), errors.New("window: x")} {
		if PortalRefusal(err) {
			t.Errorf("%v is a refusal", err)
		}
	}
}

// fakeRegistrar stands in for Wails' manager: taken keys are refused, and
// every call is recorded.
type fakeRegistrar struct {
	taken map[string]bool
	bound map[string]func()
	calls []string
	// unregErr fails every Unregister.
	unregErr error
}

func newFakeRegistrar(taken ...string) *fakeRegistrar {
	r := &fakeRegistrar{taken: map[string]bool{}, bound: map[string]func(){}}
	for _, k := range taken {
		r.taken[k] = true
	}
	return r
}

func (r *fakeRegistrar) Register(accel string, fn func()) error {
	r.calls = append(r.calls, "+"+accel)
	if r.taken[accel] || r.bound[accel] != nil {
		return errors.New("already registered")
	}
	r.bound[accel] = fn
	return nil
}

func (r *fakeRegistrar) Unregister(accel string) error {
	r.calls = append(r.calls, "-"+accel)
	delete(r.bound, accel)
	return r.unregErr
}

func (r *fakeRegistrar) keys() []string {
	var ks []string
	for k := range r.bound {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

func shortcutsRig(t *testing.T, mode ShortcutMode, reg *fakeRegistrar) (*GlobalShortcuts, *SettingsStore, map[ShortcutAction]int) {
	t.Helper()
	store := NewSettingsStore(t.TempDir())
	fired := map[ShortcutAction]int{}
	g := NewGlobalShortcuts(store, reg, mode, "linux", map[ShortcutAction]func(){
		ShortcutToggle:      func() { fired[ShortcutToggle]++ },
		ShortcutNextWaiting: func() { fired[ShortcutNextWaiting]++ },
	})
	return g, store, fired
}

// Nothing is registered without a key; a key kept is registered at start,
// and fires its action.
func TestGlobalShortcutsStart(t *testing.T) {
	reg := newFakeRegistrar()
	g, store, fired := shortcutsRig(t, ShortcutsDirect, reg)
	if st := g.State(); st.Toggle != ShortcutNone || st.NextWaiting != ShortcutNone {
		t.Fatalf("before start: %+v", st)
	}
	if taken := g.Start(); len(taken) != 0 || len(reg.calls) != 0 {
		t.Fatalf("no key: %v %v", taken, reg.calls)
	}

	reg = newFakeRegistrar("CmdOrCtrl+OptionOrAlt+N")
	g, store, fired = shortcutsRig(t, ShortcutsDirect, reg)
	if err := store.SetShortcut(ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetShortcut(ShortcutNextWaiting, "Mod+Alt+N"); err != nil {
		t.Fatal(err)
	}
	taken := g.Start()
	if !slices.Equal(taken, []ShortcutAction{ShortcutNextWaiting}) {
		t.Fatalf("taken = %v", taken)
	}
	if st := g.State(); st.Toggle != ShortcutActive || st.NextWaiting != ShortcutTaken {
		t.Fatalf("state %+v", st)
	}
	reg.bound["CmdOrCtrl+Shift+Space"]()
	if fired[ShortcutToggle] != 1 || fired[ShortcutNextWaiting] != 0 {
		t.Fatalf("fired %v", fired)
	}
	// Once only.
	if again := g.Start(); again != nil || len(reg.calls) != 2 {
		t.Fatalf("second start: %v %v", again, reg.calls)
	}
}

// A kept key the app does not take (settings.json edited) is skipped.
func TestGlobalShortcutsStartBadKept(t *testing.T) {
	reg := newFakeRegistrar()
	g, store, _ := shortcutsRig(t, ShortcutsDirect, reg)
	if err := store.SetShortcut(ShortcutToggle, "P"); err != nil {
		t.Fatal(err)
	}
	if taken := g.Start(); taken != nil || len(reg.calls) != 0 {
		t.Fatalf("%v %v", taken, reg.calls)
	}
	if st := g.State(); st.Toggle != ShortcutNone {
		t.Fatalf("state %+v", st)
	}
}

// Changing a key registers the new one first, then lets the old go; a key
// taken leaves the old one registered and kept.
func TestGlobalShortcutsSet(t *testing.T) {
	reg := newFakeRegistrar("CmdOrCtrl+Shift+T")
	g, store, _ := shortcutsRig(t, ShortcutsDirect, reg)
	g.Start()
	if err := g.Set(ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	if err := g.Set(ShortcutToggle, "Mod+Shift+K"); err != nil {
		t.Fatal(err)
	}
	want := []string{"+CmdOrCtrl+Shift+Space", "+CmdOrCtrl+Shift+K", "-CmdOrCtrl+Shift+Space"}
	if !slices.Equal(reg.calls, want) {
		t.Fatalf("calls %v", reg.calls)
	}
	// Taken: the old key stays, registered and kept.
	if err := g.Set(ShortcutToggle, "Mod+Shift+T"); !errors.Is(err, ErrShortcutTaken) {
		t.Fatalf("taken: %v", err)
	}
	if store.App().Shortcuts.Toggle != "Mod+Shift+K" || !slices.Equal(reg.keys(), []string{"CmdOrCtrl+Shift+K"}) {
		t.Fatalf("after taken: %+v %v", store.App().Shortcuts, reg.keys())
	}
	if g.State().Toggle != ShortcutActive {
		t.Fatalf("state %+v", g.State())
	}
	// The same key again changes nothing with the OS.
	n := len(reg.calls)
	if err := g.Set(ShortcutToggle, "Mod+Shift+K"); err != nil || len(reg.calls) != n {
		t.Fatalf("same key: %v %v", err, reg.calls)
	}
	// Removed: unregistered and kept as none.
	if err := g.Set(ShortcutToggle, ""); err != nil {
		t.Fatal(err)
	}
	if store.App().Shortcuts.Toggle != "" || len(reg.keys()) != 0 || g.State().Toggle != ShortcutNone {
		t.Fatalf("removed: %+v %v %+v", store.App().Shortcuts, reg.keys(), g.State())
	}
	// Removing a key with none changes nothing with the OS.
	n = len(reg.calls)
	if err := g.Set(ShortcutToggle, ""); err != nil || len(reg.calls) != n {
		t.Fatalf("remove none: %v %v", err, reg.calls)
	}
}

// The two actions never share a key; a key the app does not take, or an
// unknown action, is refused without a call.
func TestGlobalShortcutsSetRefused(t *testing.T) {
	reg := newFakeRegistrar()
	g, store, _ := shortcutsRig(t, ShortcutsDirect, reg)
	g.Start()
	if err := g.Set(ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	n := len(reg.calls)
	for _, c := range []struct {
		action ShortcutAction
		chord  string
	}{
		{ShortcutNextWaiting, "Mod+Shift+Space"},
		{ShortcutNextWaiting, "Shift+N"},
		{ShortcutNextWaiting, "Mod+Shift+Q"},
		{"quit", "Mod+Shift+N"},
	} {
		if err := g.Set(c.action, c.chord); !errors.Is(err, ErrBadShortcut) {
			t.Errorf("%s %s: %v", c.action, c.chord, err)
		}
	}
	if len(reg.calls) != n || store.App().Shortcuts.NextWaiting != "" {
		t.Fatalf("calls %v, kept %+v", reg.calls, store.App().Shortcuts)
	}
}

// A key taken at start is tried again when chosen again, and a key kept
// but not registered can be removed.
func TestGlobalShortcutsRetryTaken(t *testing.T) {
	reg := newFakeRegistrar("CmdOrCtrl+Shift+Space")
	g, store, _ := shortcutsRig(t, ShortcutsDirect, reg)
	if err := store.SetShortcut(ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	g.Start()
	delete(reg.taken, "CmdOrCtrl+Shift+Space")
	if err := g.Set(ShortcutToggle, "Mod+Shift+Space"); err != nil || g.State().Toggle != ShortcutActive {
		t.Fatalf("retry: %v %+v", err, g.State())
	}

	reg = newFakeRegistrar("CmdOrCtrl+Shift+Space")
	g, store, _ = shortcutsRig(t, ShortcutsDirect, reg)
	if err := store.SetShortcut(ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	g.Start()
	n := len(reg.calls)
	if err := g.Set(ShortcutToggle, ""); err != nil || len(reg.calls) != n || g.State().Toggle != ShortcutNone {
		t.Fatalf("remove taken: %v %v %+v", err, reg.calls, g.State())
	}
}

// Before start a key is only kept; Start registers it.
func TestGlobalShortcutsSetBeforeStart(t *testing.T) {
	reg := newFakeRegistrar()
	g, store, _ := shortcutsRig(t, ShortcutsDirect, reg)
	if err := g.Set(ShortcutNextWaiting, "Mod+Alt+N"); err != nil || len(reg.calls) != 0 {
		t.Fatalf("%v %v", err, reg.calls)
	}
	if store.App().Shortcuts.NextWaiting != "Mod+Alt+N" || g.State().NextWaiting != ShortcutNone {
		t.Fatalf("%+v %+v", store.App().Shortcuts, g.State())
	}
	g.Start()
	if g.State().NextWaiting != ShortcutActive {
		t.Fatalf("%+v", g.State())
	}
}

// Under Wayland's portal a key is requested, and refused when the portal
// says so; without the portal nothing is registered.
func TestGlobalShortcutsPortal(t *testing.T) {
	reg := newFakeRegistrar()
	g, store, _ := shortcutsRig(t, ShortcutsPortal, reg)
	if err := store.SetShortcut(ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	g.Start()
	if g.Mode() != ShortcutsPortal || g.State().Toggle != ShortcutRequested {
		t.Fatalf("%s %+v", g.Mode(), g.State())
	}
	g.Refused()
	if st := g.State(); st.Toggle != ShortcutRefused || st.NextWaiting != ShortcutNone {
		t.Fatalf("%+v", st)
	}
	// A new key is asked for again.
	if err := g.Set(ShortcutToggle, "Mod+Shift+K"); err != nil || g.State().Toggle != ShortcutRequested {
		t.Fatalf("%v %+v", err, g.State())
	}

	reg = newFakeRegistrar()
	g, store, _ = shortcutsRig(t, ShortcutsUnsupported, reg)
	if err := store.SetShortcut(ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	if taken := g.Start(); taken != nil {
		t.Fatal(taken)
	}
	if err := g.Set(ShortcutNextWaiting, "Mod+Alt+N"); err != nil || len(reg.calls) != 0 {
		t.Fatalf("%v %v", err, reg.calls)
	}
	if st := g.State(); st.Toggle != ShortcutUnsupported || st.NextWaiting != ShortcutUnsupported {
		t.Fatalf("%+v", st)
	}
}

// A key that cannot be kept is let go again, and the old one stays.
func TestGlobalShortcutsSaveFails(t *testing.T) {
	reg := newFakeRegistrar()
	reg.unregErr = errors.New("gone")
	g, store, _ := shortcutsRig(t, ShortcutsDirect, reg)
	g.Start()
	if err := g.Set(ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	breakStore(t, store)
	if err := g.Set(ShortcutToggle, "Mod+Shift+K"); err == nil || errors.Is(err, ErrShortcutTaken) || errors.Is(err, ErrBadShortcut) {
		t.Fatalf("save fails: %v", err)
	}
	if !slices.Equal(reg.keys(), []string{"CmdOrCtrl+Shift+Space"}) || g.bound[ShortcutToggle] != "CmdOrCtrl+Shift+Space" {
		t.Fatalf("%v %v", reg.keys(), g.bound)
	}
	// Removing fails the same way: the key stays registered.
	if err := g.Set(ShortcutToggle, ""); err == nil {
		t.Fatal("remove saved")
	}
	if !slices.Equal(reg.keys(), []string{"CmdOrCtrl+Shift+Space"}) {
		t.Fatalf("%v", reg.keys())
	}
}

// breakStore makes every later save of store fail.
func breakStore(t *testing.T, store *SettingsStore) {
	t.Helper()
	store.dir = filepath.Join(t.TempDir(), "missing", "dir")
	if err := os.WriteFile(filepath.Dir(store.dir), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The route: the keys and their state, a key changed, refused or taken.
func TestAppSettingsShortcuts(t *testing.T) {
	store, p, call := appSettingsProxy(t, "linux", true)
	hdr := withToken("Content-Type", "application/json")
	// Without shortcuts, they are not supported.
	_, _, out := call("GET", "", withToken())
	if out["shortcutMode"] != "unsupported" {
		t.Fatalf("no API: %v", out)
	}
	st, _ := out["shortcutState"].(map[string]any)
	if st["toggle"] != "unsupported" || st["nextWaiting"] != "unsupported" {
		t.Fatalf("no API: %v", out)
	}
	if status, c, _ := call("POST", `{"shortcuts":{"toggle":"Mod+Shift+Space"}}`, hdr); status != 400 || c != "bad_shortcut" {
		t.Fatalf("no API: %d %s", status, c)
	}

	reg := newFakeRegistrar("CmdOrCtrl+Shift+T")
	p.AppSettings.Shortcuts = NewGlobalShortcuts(store, reg, ShortcutsDirect, "linux", map[ShortcutAction]func(){
		ShortcutToggle: func() {}, ShortcutNextWaiting: func() {},
	})
	p.AppSettings.Shortcuts.Start()
	status, _, out := call("POST", `{"shortcuts":{"toggle":"Mod+Shift+Space","nextWaiting":"Mod+Alt+N"}}`, hdr)
	keys, _ := out["shortcuts"].(map[string]any)
	st, _ = out["shortcutState"].(map[string]any)
	if status != 200 || keys["toggle"] != "Mod+Shift+Space" || keys["nextWaiting"] != "Mod+Alt+N" ||
		st["toggle"] != "active" || st["nextWaiting"] != "active" || out["shortcutMode"] != "direct" {
		t.Fatalf("set: %d %v", status, out)
	}
	if status, c, _ := call("POST", `{"shortcuts":{"toggle":"Mod+Shift+T"}}`, hdr); status != 409 || c != "shortcut_taken" {
		t.Fatalf("taken: %d %s", status, c)
	}
	// A key refused changes nothing else of the body.
	if status, c, _ := call("POST", `{"closeToBackground":false,"shortcuts":{"toggle":"Shift+T"}}`, hdr); status != 400 || c != "bad_shortcut" {
		t.Fatalf("bad: %d %s", status, c)
	}
	if !store.App().KeepsRunning() {
		t.Fatal("the rest of a refused body was kept")
	}
	if status, c, _ := call("POST", `{"shortcuts":{"toggle":7}}`, hdr); status != 400 || c != "bad_settings" {
		t.Fatalf("not a string: %d %s", status, c)
	}
	if status, c, _ := call("POST", `{"shortcuts":{"quit":"Mod+Shift+K"}}`, hdr); status != 400 || c != "bad_settings" {
		t.Fatalf("unknown action: %d %s", status, c)
	}
	// null keeps the keys, as a field left out.
	if status, _, out := call("POST", `{"shortcuts":{"toggle":null}}`, hdr); status != 200 || out["shortcuts"].(map[string]any)["toggle"] != "Mod+Shift+Space" {
		t.Fatalf("null: %d %v", status, out)
	}
	status, _, out = call("POST", `{"shortcuts":{"toggle":""}}`, hdr)
	keys, _ = out["shortcuts"].(map[string]any)
	st, _ = out["shortcutState"].(map[string]any)
	if status != 200 || keys["toggle"] != nil || st["toggle"] != "none" || keys["nextWaiting"] != "Mod+Alt+N" {
		t.Fatalf("removed: %d %v", status, out)
	}
	breakStore(t, store)
	if status, c, _ := call("POST", `{"shortcuts":{"toggle":"Mod+Shift+K"}}`, hdr); status != 500 || c != "save_failed" {
		t.Fatalf("save fails: %d %s", status, c)
	}
}
