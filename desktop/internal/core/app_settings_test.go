package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func appSettingsProxy(t *testing.T, goos string, tray bool) (*SettingsStore, *Proxy, func(method, body string, hdr map[string]string) (int, string, map[string]any)) {
	t.Helper()
	store := NewSettingsStore(t.TempDir())
	p, h := newTestProxy(t, nil)
	p.AppSettings = &AppSettingsAPI{Store: store, Tray: tray, goos: goos}
	call := func(method, body string, hdr map[string]string) (int, string, map[string]any) {
		w := do(h, method, AppSettingsPath, strings.NewReader(body), hdr)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: Cache-Control %q", method, body, w.Header().Get("Cache-Control"))
		}
		c, _ := out["code"].(string)
		return w.Code, c, out
	}
	return store, p, call
}

func TestAppSettingsGetDefaults(t *testing.T) {
	for _, tc := range []struct {
		goos      string
		tray      bool
		available bool
	}{
		{"darwin", false, true},
		{"windows", true, true},
		{"linux", true, true},
		{"linux", false, false},
	} {
		_, _, call := appSettingsProxy(t, tc.goos, tc.tray)
		status, _, out := call("GET", "", withToken())
		if status != 200 {
			t.Fatalf("%s: %d", tc.goos, status)
		}
		if out["closeToBackground"] != true || out["closeAvailable"] != tc.available || out["platform"] != tc.goos {
			t.Errorf("%s tray=%v: %v", tc.goos, tc.tray, out)
		}
		if out["zoom"] != float64(1) {
			t.Errorf("%s: zoom %v", tc.goos, out["zoom"])
		}
		// Without a registration, opening at login is unavailable.
		if out["launchAtLogin"] != false || out["launchAtLoginState"] != "unavailable" || out["startupSettings"] != false {
			t.Errorf("%s: launch at login %v", tc.goos, out)
		}
		if out["linkHandler"] != "unavailable" {
			t.Errorf("%s: links %v", tc.goos, out["linkHandler"])
		}
		if out["autoDownloadUpdates"] != true {
			t.Errorf("%s: autoDownloadUpdates %v", tc.goos, out["autoDownloadUpdates"])
		}
		if len(out) != 15 {
			t.Errorf("%s: answers more than its fields: %v", tc.goos, out)
		}
		awake, _ := out["awake"].(map[string]any)
		if awake["whileWorking"] != true || awake["onBattery"] != false || len(awake) != 2 {
			t.Errorf("%s: awake %v", tc.goos, out["awake"])
		}
		// Without a watcher, the state says it is not supported.
		state, _ := out["awakeState"].(map[string]any)
		if state["supported"] != false || state["holding"] != false || state["reason"] != AwakeUnsupported || len(state) != 5 {
			t.Errorf("%s: awakeState %v", tc.goos, out["awakeState"])
		}
	}
}

func TestAppSettingsPost(t *testing.T) {
	store, _, call := appSettingsProxy(t, "windows", true)
	status, _, out := call("POST", `{"closeToBackground":false}`, withToken("Content-Type", "application/json"))
	if status != 200 || out["closeToBackground"] != false {
		t.Fatalf("turn off: %d %v", status, out)
	}
	if store.App().KeepsRunning() {
		t.Fatal("not kept off")
	}
	// A field left out keeps the choice.
	status, _, out = call("POST", `{}`, withToken("Content-Type", "application/json"))
	if status != 200 || out["closeToBackground"] != false {
		t.Fatalf("empty body: %d %v", status, out)
	}
	if _, _, out := call("GET", "", withToken()); out["closeToBackground"] != false {
		t.Fatalf("GET after: %v", out)
	}
	status, _, _ = call("POST", `{"closeToBackground":true}`, withToken("Content-Type", "application/json; charset=utf-8"))
	if status != 200 || !store.App().KeepsRunning() {
		t.Fatalf("turn on: %d", status)
	}
}

// The route refuses what every /desktop/* route refuses, and changes
// nothing on a body it refuses.
func TestAppSettingsRefuses(t *testing.T) {
	store, _, call := appSettingsProxy(t, "linux", true)
	if err := store.SetTarget("local"); err != nil {
		t.Fatal(err)
	}
	jsonHdr := func(extra ...string) map[string]string {
		return withToken(append([]string{"Content-Type", "application/json"}, extra...)...)
	}
	off := `{"closeToBackground":false}`
	for name, tc := range map[string]struct {
		method, body string
		hdr          map[string]string
		status       int
		code         string
	}{
		"no token":         {"POST", off, map[string]string{"Content-Type": "application/json"}, 403, "desktop_refused"},
		"wrong token":      {"POST", off, map[string]string{TokenHeader: "nope", "Content-Type": "application/json"}, 403, "desktop_refused"},
		"GET no token":     {"GET", "", nil, 403, "desktop_refused"},
		"other origin":     {"POST", off, jsonHdr("Origin", "https://evil.example"), 403, "desktop_refused"},
		"cross-site":       {"POST", off, jsonHdr("Sec-Fetch-Site", "cross-site"), 403, "desktop_refused"},
		"GET cross-site":   {"GET", "", withToken("Sec-Fetch-Site", "same-site"), 403, "desktop_refused"},
		"PUT":              {"PUT", off, jsonHdr(), 405, "bad_request"},
		"text/plain":       {"POST", off, withToken("Content-Type", "text/plain"), 415, "unsupported"},
		"no type":          {"POST", off, withToken(), 415, "unsupported"},
		"too large":        {"POST", `{"closeToBackground":false` + strings.Repeat(" ", maxAppSettingsBody) + `}`, jsonHdr(), 413, "too_large"},
		"unknown field":    {"POST", `{"closeToBackground":false,"closeHintShown":true}`, jsonHdr(), 400, "bad_settings"},
		"wrong type":       {"POST", `{"closeToBackground":"no"}`, jsonHdr(), 400, "bad_settings"},
		"null is kept":     {"POST", `{"closeToBackground":null}`, jsonHdr(), 200, ""},
		"two values":       {"POST", off + off, jsonHdr(), 400, "bad_settings"},
		"broken JSON":      {"POST", `{"closeToBackground":`, jsonHdr(), 400, "bad_settings"},
		"array":            {"POST", `[false]`, jsonHdr(), 400, "bad_settings"},
		"awake unknown":    {"POST", `{"awake":{"whileWorking":false,"reason":"x"}}`, jsonHdr(), 400, "bad_settings"},
		"awake state":      {"POST", `{"awakeState":{"holding":true}}`, jsonHdr(), 400, "bad_settings"},
		"awake string":     {"POST", `{"awake":{"onBattery":"yes"}}`, jsonHdr(), 400, "bad_settings"},
		"awake array":      {"POST", `{"awake":[true]}`, jsonHdr(), 400, "bad_settings"},
		"zoom not a level": {"POST", `{"zoom":1.05,"closeToBackground":false}`, jsonHdr(), 400, "bad_settings"},
		"zoom zero":        {"POST", `{"zoom":0}`, jsonHdr(), 400, "bad_settings"},
		"zoom too large":   {"POST", `{"zoom":5}`, jsonHdr(), 400, "bad_settings"},
		"zoom string":      {"POST", `{"zoom":"1.1"}`, jsonHdr(), 400, "bad_settings"},
	} {
		status, c, _ := call(tc.method, tc.body, tc.hdr)
		if status != tc.status || c != tc.code {
			t.Errorf("%s: %d %q, want %d %q", name, status, c, tc.status, tc.code)
		}
	}
	st := store.Load()
	if !st.App.KeepsRunning() || st.App.CloseHintShown || st.Target != "local" || st.App.Awake != (AwakeSettings{}) || st.App.Zoom != nil {
		t.Fatalf("a refused request changed the settings: %+v", st)
	}
}

// The page changes the two choices of keeping the computer awake; the
// watcher hears of it and the state it reports comes back.
func TestAppSettingsAwake(t *testing.T) {
	store, p, call := appSettingsProxy(t, "linux", true)
	pokes := 0
	p.AppSettings.OnAwake = func() { pokes++ }
	p.AppSettings.Awake = func() AwakeState {
		return AwakeState{Supported: true, Holding: true, Working: 2, Reason: AwakeHolding}
	}
	jsonHdr := withToken("Content-Type", "application/json")
	status, _, out := call("POST", `{"awake":{"onBattery":true}}`, jsonHdr)
	awake, _ := out["awake"].(map[string]any)
	if status != 200 || awake["whileWorking"] != true || awake["onBattery"] != true || pokes != 1 {
		t.Fatalf("on battery: %d %v, %d pokes", status, out, pokes)
	}
	state, _ := out["awakeState"].(map[string]any)
	if state["holding"] != true || state["working"] != float64(2) || state["reason"] != AwakeHolding {
		t.Fatalf("state %v", state)
	}
	status, _, out = call("POST", `{"awake":{"whileWorking":false}}`, jsonHdr)
	awake, _ = out["awake"].(map[string]any)
	if status != 200 || awake["whileWorking"] != false || awake["onBattery"] != true || pokes != 2 {
		t.Fatalf("off: %d %v", status, out)
	}
	if a := store.App().Awake; a.Enabled() || !a.Battery() || !store.App().KeepsRunning() {
		t.Fatalf("kept %+v", a)
	}
	// Nothing to change: the watcher is not poked.
	for _, body := range []string{`{"awake":{}}`, `{"awake":null}`, `{"closeToBackground":false}`} {
		if status, _, _ := call("POST", body, jsonHdr); status != 200 || pokes != 2 {
			t.Fatalf("%s: %d, %d pokes", body, status, pokes)
		}
	}
	// Both at once, without a watcher.
	p.AppSettings.OnAwake = nil
	if status, _, _ := call("POST", `{"awake":{"whileWorking":true,"onBattery":false}}`, jsonHdr); status != 200 {
		t.Fatal(status)
	}
	if a := store.App().Awake; !a.Enabled() || a.Battery() || a.WhileWorking == nil || a.OnBattery == nil {
		t.Fatalf("kept %+v", a)
	}
}

// The page sets the interface size: kept, told to the windows, and the
// other choices stay.
func TestAppSettingsZoom(t *testing.T) {
	store, p, call := appSettingsProxy(t, "windows", true)
	var told []float64
	p.AppSettings.OnZoom = func(f float64) { told = append(told, f) }
	jsonHdr := withToken("Content-Type", "application/json")
	if err := store.SetCloseToBackground(false); err != nil {
		t.Fatal(err)
	}
	status, _, out := call("POST", `{"zoom":1.25}`, jsonHdr)
	if status != 200 || out["zoom"] != 1.25 || out["closeToBackground"] != false {
		t.Fatalf("1.25: %d %v", status, out)
	}
	if got := store.App().ZoomLevel(); got != 1.25 || len(told) != 1 || told[0] != 1.25 {
		t.Fatalf("kept %v, told %v", got, told)
	}
	// Another field alone keeps the size; 100% is kept as none.
	if _, _, out := call("POST", `{"closeToBackground":true}`, jsonHdr); out["zoom"] != 1.25 || len(told) != 1 {
		t.Fatalf("kept size: %v, told %v", out, told)
	}
	p.AppSettings.OnZoom = nil
	if status, _, out := call("POST", `{"zoom":1}`, jsonHdr); status != 200 || out["zoom"] != float64(1) {
		t.Fatalf("100%%: %d %v", status, out)
	}
	if store.App().Zoom != nil {
		t.Fatalf("100%% kept as %v", *store.App().Zoom)
	}
}

func TestAppSettingsZoomSaveFails(t *testing.T) {
	store, p, call := appSettingsProxy(t, "linux", true)
	told := 0
	p.AppSettings.OnZoom = func(float64) { told++ }
	store.dir = filepath.Join(t.TempDir(), "missing", "dir")
	if err := os.WriteFile(filepath.Dir(store.dir), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	status, c, _ := call("POST", `{"zoom":1.1}`, withToken("Content-Type", "application/json"))
	if status != 500 || c != "save_failed" || told != 0 {
		t.Fatalf("%d %q, told %d", status, c, told)
	}
}

// The keys step the size one level at a time, at the ends it stays, and an
// odd number in the file steps from the nearest level.
func TestAppSettingsStepZoom(t *testing.T) {
	dir := t.TempDir()
	s := NewSettingsStore(dir)
	if err := s.SetTarget("local"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		dir     int
		level   float64
		changed bool
	}{{1, 1.1, true}, {1, 1.25, true}, {-1, 1.1, true}, {0, 1, true}, {0, 1, false}, {-1, 0.9, true}} {
		level, changed, err := s.StepZoom(tc.dir)
		if err != nil || level != tc.level || changed != tc.changed {
			t.Fatalf("step %d: %v %v %v, want %v %v", tc.dir, level, changed, err, tc.level, tc.changed)
		}
	}
	if err := s.SetZoom(2); err != nil {
		t.Fatal(err)
	}
	if level, changed, _ := s.StepZoom(1); level != 2 || changed {
		t.Fatalf("at the top: %v %v", level, changed)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"target":"local","app":{"zoom":1.3}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.App().ZoomLevel(); got != 1.25 {
		t.Fatalf("odd level read as %v", got)
	}
	if level, _, _ := s.StepZoom(1); level != 1.5 || s.Load().Target != "local" {
		t.Fatalf("from an odd level: %v %+v", level, s.Load())
	}
	s.dir = filepath.Join(dir, "missing")
	if err := os.WriteFile(s.dir, []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.dir = filepath.Join(s.dir, "dir")
	if _, _, err := s.StepZoom(1); err == nil {
		t.Fatal("saved under a file")
	}
}

// A store that cannot save answers save_failed for the awake choices too.
func TestAppSettingsAwakeSaveFails(t *testing.T) {
	store, p, call := appSettingsProxy(t, "linux", true)
	pokes := 0
	p.AppSettings.OnAwake = func() { pokes++ }
	store.dir = filepath.Join(t.TempDir(), "missing", "dir")
	if err := os.WriteFile(filepath.Dir(store.dir), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	status, c, _ := call("POST", `{"awake":{"whileWorking":false}}`, withToken("Content-Type", "application/json"))
	if status != 500 || c != "save_failed" || pokes != 0 {
		t.Fatalf("%d %q, %d pokes", status, c, pokes)
	}
}

func TestAppSettingsUnset(t *testing.T) {
	_, h := newTestProxy(t, nil)
	w := do(h, "GET", AppSettingsPath, nil, withToken())
	if w.Code != 404 || code(t, w) != "not_found" {
		t.Fatalf("without an API: %d %s", w.Code, w.Body)
	}
}

func TestAppSettingsStore(t *testing.T) {
	dir := t.TempDir()
	s := NewSettingsStore(dir)
	if !s.App().KeepsRunning() || s.App().CloseHintShown {
		t.Fatal("defaults")
	}
	if err := s.SetTarget("wsl:x"); err != nil {
		t.Fatal(err)
	}
	first, err := s.MarkCloseHintShown()
	if err != nil || !first {
		t.Fatalf("first mark: %v %v", first, err)
	}
	if first, _ := s.MarkCloseHintShown(); first {
		t.Fatal("marked twice as first")
	}
	if err := s.SetCloseToBackground(false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAwake(boolp(false), nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAwake(nil, boolp(true)); err != nil {
		t.Fatal(err)
	}
	// The other settings stay; the file stays private.
	st := LoadSettings(dir)
	if st.Target != "wsl:x" || st.App.KeepsRunning() || !st.App.CloseHintShown || st.App.Awake.Enabled() || !st.App.Awake.Battery() {
		t.Fatalf("kept %+v", st)
	}
	if fi, err := os.Stat(filepath.Join(dir, "settings.json")); err != nil || (fi.Mode().Perm()&0o077 != 0 && runtime.GOOS != "windows") {
		t.Fatalf("settings.json: %v %v", fi, err)
	}
}

// A settings.json of a version before the app's settings reads as the
// defaults, and keeps its other fields.
func TestAppSettingsOldFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"target":"local","signedIn":["local"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewSettingsStore(dir)
	if !s.App().KeepsRunning() {
		t.Fatal("old file: not the default")
	}
	if err := s.SetCloseToBackground(false); err != nil {
		t.Fatal(err)
	}
	if st := s.Load(); st.Target != "local" || len(st.SignedIn) != 1 {
		t.Fatalf("lost %+v", st)
	}
}

func TestCloseAvailable(t *testing.T) {
	for _, tc := range []struct {
		goos string
		tray bool
		want bool
	}{{"darwin", false, true}, {"windows", true, true}, {"linux", true, true}, {"linux", false, false}, {"windows", false, false}} {
		if got := CloseAvailable(tc.goos, tc.tray); got != tc.want {
			t.Errorf("%s tray=%v: %v", tc.goos, tc.tray, got)
		}
	}
}

// The page turns opening at login on and off; Go reads its state from the
// registration each time, refuses what cannot be turned on, and a
// registration that fails changes nothing else of the body.
func TestAppSettingsLaunchAtLogin(t *testing.T) {
	store, p, call := appSettingsProxy(t, "windows", true)
	f := &fakeAutostart{path: `C:\app\termote-desktop.exe`}
	p.AppSettings.Autostart = &Autostart{plat: f}
	jsonHdr := withToken("Content-Type", "application/json")
	if _, _, out := call("GET", "", withToken()); out["launchAtLogin"] != false || out["launchAtLoginState"] != "off" || out["launchAtLoginReason"] != nil {
		t.Fatalf("default: %v", out)
	}
	status, _, out := call("POST", `{"launchAtLogin":true}`, jsonHdr)
	if status != 200 || out["launchAtLogin"] != true || out["launchAtLoginState"] != "on" || f.writes != 1 {
		t.Fatalf("on: %d %v", status, out)
	}
	// Turned off in Task Manager: read, and not turned on again.
	f.entry.disabled = true
	if _, _, out := call("GET", "", withToken()); out["launchAtLogin"] != false || out["launchAtLoginState"] != "disabledBySystem" {
		t.Fatalf("disabled: %v", out)
	}
	if status, code, _ := call("POST", `{"launchAtLogin":true,"closeToBackground":false}`, jsonHdr); status != 400 || code != "bad_settings" {
		t.Fatalf("on when disabled: %d %s", status, code)
	}
	if !store.App().KeepsRunning() || !f.entry.disabled {
		t.Fatal("a refused registration changed something")
	}
	status, _, out = call("POST", `{"launchAtLogin":false}`, jsonHdr)
	if status != 200 || out["launchAtLoginState"] != "off" || f.entry.present {
		t.Fatalf("off: %d %v", status, out)
	}
	// A write that fails: 500, nothing else changed.
	f.writeErr = errors.New("denied")
	if status, code, _ := call("POST", `{"launchAtLogin":true,"zoom":1.25}`, jsonHdr); status != 500 || code != "save_failed" {
		t.Fatalf("failed write: %d %s", status, code)
	}
	if store.App().Zoom != nil {
		t.Fatal("a failed registration changed the zoom")
	}
	// A change the OS did not finish in time (the Store's StartupTask) may
	// still have happened: the answer is the state read again, 200, and
	// nothing else of the body changes.
	f.writeErr = errAutostartTimeout
	status, _, out = call("POST", `{"launchAtLogin":true,"zoom":1.25}`, jsonHdr)
	if status != 200 || out["launchAtLoginState"] != "off" || store.App().Zoom != nil {
		t.Fatalf("timeout: %d %v", status, out)
	}
	f.writeErr = nil
	// The organization's policy: shown, the switch in its position, and
	// changed neither way.
	f.entry = autostartEntry{present: true, policy: true}
	if _, _, out := call("GET", "", withToken()); out["launchAtLogin"] != true || out["launchAtLoginState"] != "managedByPolicy" {
		t.Fatalf("policy on: %v", out)
	}
	if status, code, _ := call("POST", `{"launchAtLogin":false}`, jsonHdr); status != 400 || code != "bad_settings" || !f.entry.present {
		t.Fatalf("off against the policy: %d %s", status, code)
	}
	f.entry = autostartEntry{policy: true}
	if _, _, out := call("GET", "", withToken()); out["launchAtLogin"] != false || out["launchAtLoginState"] != "managedByPolicy" {
		t.Fatalf("policy off: %v", out)
	}
	if status, code, _ := call("POST", `{"launchAtLogin":true}`, jsonHdr); status != 400 || code != "bad_settings" || f.entry.present {
		t.Fatalf("on against the policy: %d %s", status, code)
	}
	f.entry = autostartEntry{}
	// A copy that cannot be registered says why.
	f.why = AutostartReasonTemp
	if _, _, out := call("GET", "", withToken()); out["launchAtLoginState"] != "unavailable" || out["launchAtLoginReason"] != "temp" {
		t.Fatalf("unavailable: %v", out)
	}
	if status, code, _ := call("POST", `{"launchAtLogin":true}`, jsonHdr); status != 400 || code != "bad_settings" {
		t.Fatalf("on when unavailable: %d %s", status, code)
	}
	for name, body := range map[string]string{
		"string":  `{"launchAtLogin":"yes"}`,
		"state":   `{"launchAtLoginState":"on"}`,
		"reason":  `{"launchAtLoginReason":"dev"}`,
		"setting": `{"startupSettings":true}`,
	} {
		if status, code, _ := call("POST", body, jsonHdr); status != 400 || code != "bad_settings" {
			t.Errorf("%s: %d %s", name, status, code)
		}
	}
	// No registration at all: refused.
	p.AppSettings.Autostart = nil
	if status, code, _ := call("POST", `{"launchAtLogin":false}`, jsonHdr); status != 400 || code != "bad_settings" {
		t.Fatalf("unsupported: %d %s", status, code)
	}
}

// openStartupSettings opens the OS's list once, only when the app can, and
// only true is taken.
func TestAppSettingsOpenStartupSettings(t *testing.T) {
	_, p, call := appSettingsProxy(t, "windows", true)
	jsonHdr := withToken("Content-Type", "application/json")
	if status, code, _ := call("POST", `{"openStartupSettings":true}`, jsonHdr); status != 400 || code != "bad_settings" {
		t.Fatalf("without a way: %d %s", status, code)
	}
	opened := 0
	var fail error
	p.AppSettings.OpenStartup = func() error { opened++; return fail }
	if _, _, out := call("GET", "", withToken()); out["startupSettings"] != true {
		t.Fatalf("not offered: %v", out)
	}
	if status, code, _ := call("POST", `{"openStartupSettings":false}`, jsonHdr); status != 400 || code != "bad_settings" || opened != 0 {
		t.Fatalf("false: %d %s %d", status, code, opened)
	}
	if status, _, _ := call("POST", `{"openStartupSettings":true}`, jsonHdr); status != 200 || opened != 1 {
		t.Fatalf("true: %d %d", status, opened)
	}
	// A failure is logged only.
	fail = errors.New("no shell")
	if status, _, _ := call("POST", `{"openStartupSettings":true}`, jsonHdr); status != 200 || opened != 2 {
		t.Fatalf("failed: %d %d", status, opened)
	}
}

func TestAppSettingsLinkHandler(t *testing.T) {
	store, p, call := appSettingsProxy(t, "linux", true)
	jsonHdr := withToken("Content-Type", "application/json")
	// Not supported: refused, nothing else changed.
	if status, code, _ := call("POST", `{"linkHandler":true,"closeToBackground":false}`, jsonHdr); status != 400 || code != "bad_settings" {
		t.Fatalf("unsupported: %d %s", status, code)
	}
	f := &fakeLinkHandler{path: "/apps/Termote.AppImage"}
	p.AppSettings.Links = &LinkHandler{version: "1.2.3", plat: f}
	if _, _, out := call("GET", "", withToken()); out["linkHandler"] != "none" {
		t.Fatalf("default: %v", out)
	}
	if status, _, out := call("POST", `{"linkHandler":true}`, jsonHdr); status != 200 || out["linkHandler"] != "this" || len(f.writes) != 1 {
		t.Fatalf("on: %d %v", status, out)
	}
	if status, _, out := call("POST", `{"linkHandler":false}`, jsonHdr); status != 200 || out["linkHandler"] != "none" || f.removes != 1 {
		t.Fatalf("off: %d %v", status, out)
	}
	// The installer's: refused, nothing else changed.
	f.inst = true
	if status, code, _ := call("POST", `{"linkHandler":true,"closeToBackground":false}`, jsonHdr); status != 400 || code != "bad_settings" {
		t.Fatalf("installed: %d %s", status, code)
	}
	f.inst = false
	f.writeErr = errors.New("denied")
	if status, code, _ := call("POST", `{"linkHandler":true,"closeToBackground":false}`, jsonHdr); status != 500 || code != "save_failed" {
		t.Fatalf("failed write: %d %s", status, code)
	}
	if !store.App().KeepsRunning() {
		t.Fatal("a refused change changed something else")
	}
}

// Downloading updates on its own: on by default, the page turns it off and
// on; the skipped version is Go's own, never set or shown by the page.
func TestAppSettingsAutoDownloadUpdates(t *testing.T) {
	store, p, call := appSettingsProxy(t, "linux", true)
	var told []bool
	p.AppSettings.OnAutoDownload = func(on bool) { told = append(told, on) }
	jsonHdr := withToken("Content-Type", "application/json")
	if !store.App().AutoDownloads() {
		t.Fatal("off by default")
	}
	status, _, out := call("POST", `{"autoDownloadUpdates":false}`, jsonHdr)
	if status != 200 || out["autoDownloadUpdates"] != false || store.App().AutoDownloads() || len(told) != 1 || told[0] {
		t.Fatalf("off: %d %v %v", status, out, told)
	}
	// Another field alone keeps it, and tells nothing.
	if _, _, out := call("POST", `{"closeToBackground":false}`, jsonHdr); out["autoDownloadUpdates"] != false || len(told) != 1 {
		t.Fatalf("kept: %v %v", out, told)
	}
	p.AppSettings.OnAutoDownload = nil
	if status, _, out := call("POST", `{"autoDownloadUpdates":true}`, jsonHdr); status != 200 || out["autoDownloadUpdates"] != true || !store.App().AutoDownloads() {
		t.Fatalf("on: %d %v", status, out)
	}
	// The page cannot set the skipped version, nor read it.
	if status, c, _ := call("POST", `{"skippedUpdate":"9.9.9"}`, jsonHdr); status != 400 || c != "bad_settings" {
		t.Fatalf("skippedUpdate taken: %d %q", status, c)
	}
	if err := store.SetSkippedUpdate("2.40.0"); err != nil {
		t.Fatal(err)
	}
	if store.App().SkippedUpdate != "2.40.0" {
		t.Fatal("not kept")
	}
	if _, _, out := call("GET", "", withToken()); out["skippedUpdate"] != nil || len(out) != 15 {
		t.Fatalf("shown: %v", out)
	}
	if status, c, _ := call("POST", `{"autoDownloadUpdates":"no"}`, jsonHdr); status != 400 || c != "bad_settings" {
		t.Fatalf("a string: %d %q", status, c)
	}
}

func TestAppSettingsAutoDownloadSaveFails(t *testing.T) {
	store, p, call := appSettingsProxy(t, "linux", true)
	told := 0
	p.AppSettings.OnAutoDownload = func(bool) { told++ }
	store.dir = filepath.Join(t.TempDir(), "missing", "dir")
	if err := os.WriteFile(filepath.Dir(store.dir), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	status, c, _ := call("POST", `{"autoDownloadUpdates":false}`, withToken("Content-Type", "application/json"))
	if status != 500 || c != "save_failed" || told != 0 {
		t.Fatalf("%d %q, told %d", status, c, told)
	}
}

// The page turns the debug setting on and off; the answer is the setting as
// kept, off past its age, and the time it was turned on is Go's own.
func TestAppSettingsDebug(t *testing.T) {
	store, p, call := appSettingsProxy(t, "linux", true)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	p.AppSettings.now = func() time.Time { return now }
	var told []bool
	p.AppSettings.OnDebug = func(on bool) { told = append(told, on) }
	if _, _, out := call("GET", "", withToken()); out["debug"] != false || out["debugRun"] != nil {
		t.Fatalf("default: %v", out)
	}
	p.AppSettings.DebugRun = DebugFlagOn
	if _, _, out := call("GET", "", withToken()); out["debugRun"] != "flag" {
		t.Fatalf("debugRun: %v", out["debugRun"])
	}
	p.AppSettings.DebugRun = ""
	status, _, out := call("POST", `{"debug":true}`, withToken("Content-Type", "application/json"))
	if status != 200 || out["debug"] != true || store.App().DebugSince != now.Unix() || len(told) != 1 || !told[0] {
		t.Fatalf("on: %d %v %+v %v", status, out, store.App(), told)
	}
	if status, c, _ := call("POST", `{"debugSince":1}`, withToken("Content-Type", "application/json")); status != 400 || c != "bad_settings" {
		t.Fatalf("debugSince: %d %q", status, c)
	}
	now = now.Add(DebugMaxAge)
	if _, _, out := call("GET", "", withToken()); out["debug"] != false {
		t.Fatalf("past its age: %v", out["debug"])
	}
	status, _, out = call("POST", `{"debug":false}`, withToken("Content-Type", "application/json"))
	if status != 200 || out["debug"] != false || store.App().Debug || len(told) != 2 || told[1] {
		t.Fatalf("off: %d %v %v", status, out, told)
	}
	store.dir = filepath.Join(t.TempDir(), "missing", "dir")
	if err := os.WriteFile(filepath.Dir(store.dir), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if status, c, _ := call("POST", `{"debug":true}`, withToken("Content-Type", "application/json")); status != 500 || c != "save_failed" || len(told) != 2 {
		t.Fatalf("save fails: %d %q %v", status, c, told)
	}
}
