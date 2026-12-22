package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWindowPermissions(t *testing.T) {
	p := windowPermissions()
	for _, k := range []application.PermissionType{
		application.PermissionMicrophone, application.PermissionCamera, application.PermissionGeolocation,
	} {
		if p[k] != application.PermissionDeny {
			t.Errorf("kind %d: %d, want denied", k, p[k])
		}
	}
	for _, k := range []application.PermissionType{application.PermissionClipboardRead, application.PermissionNotifications} {
		if p[k] != application.PermissionAllow {
			t.Errorf("kind %d: %d, want allowed", k, p[k])
		}
	}
}

// The menu is rebuilt on the main thread: refresh calls updateMenu from a
// goroutine, and Wails' Menu.Update touches GTK on the caller's.
func TestWindowsOptionsStartWebView2WithTheAppHostUnresolvable(t *testing.T) {
	d := &desktop{dir: t.TempDir()}
	got := d.windowsOptions().AdditionalBrowserArgs
	want := core.WebView2BrowserArgs()
	if len(want) == 0 || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("AdditionalBrowserArgs = %q, want %q", got, want)
	}
}

func TestUpdateMenuOnMainThread(t *testing.T) {
	orig := onMainThread
	t.Cleanup(func() { onMainThread = orig })
	var calls int
	onMainThread = func(fn func()) {
		calls++
		// Not run: there is no application here, and what matters is that
		// the update goes through the main thread's dispatch.
	}
	d := &desktop{}
	d.updateMenu()
	if calls != 1 {
		t.Fatalf("updateMenu dispatched %d times to the main thread, want 1", calls)
	}
}

// The page's change of language (its POST to /desktop/prefs) relabels the
// menu's items on the main thread, the server's version kept, then shows
// the change.
func TestRelabelMenu(t *testing.T) {
	orig := onMainThread
	t.Cleanup(func() { onMainThread = orig })
	var calls int
	onMainThread = func(fn func()) {
		calls++
		fn()
	}
	token := core.NewToken()
	d := &desktop{proxy: core.NewProxy(token, "wails://localhost", nil), version: "2.40.0", wins: newWindowSet()}
	m := application.NewMenu()
	d.webItem = m.AddCheckbox("Web access", false)
	d.openWebItem = m.Add("Open in Browser")
	d.copyWebItem = m.Add("Copy Web Address")
	d.webShown = "http://192.168.1.5:7680"
	d.versionItem = m.Add("Server version unknown")
	d.reloadItem = m.Add("Reload")
	d.logsItem = m.Add("Open Logs Folder")
	d.proxy.Prefs.OnLocale = d.relabelMenu
	r := httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"locale":"vi"}`))
	r.Header.Set(core.TokenHeader, token)
	w := httptest.NewRecorder()
	d.proxy.Middleware(http.NotFoundHandler()).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("prefs: %d %s", w.Code, w.Body)
	}
	for item, want := range map[*application.MenuItem]string{
		d.webItem: "Truy cập web", d.versionItem: "Phiên bản server 2.40.0", d.reloadItem: "Tải lại",
		d.logsItem: "Mở thư mục log", d.openWebItem: "Mở trong trình duyệt",
		d.copyWebItem: "Sao chép http://192.168.1.5:7680",
	} {
		if item.Label() != want {
			t.Errorf("%q, want %q", item.Label(), want)
		}
	}
	// The labels, then the menu's update.
	if calls != 2 {
		t.Fatalf("%d dispatches to the main thread, want 2", calls)
	}
}

// Every part with dialogs or page messages follows the page's language.
func TestSpeakPageLanguage(t *testing.T) {
	token := core.NewToken()
	d := &desktop{proxy: core.NewProxy(token, "wails://localhost", nil), servers: core.NewServerControl(), phone: core.NewPhone(),
		machines: core.NewMachines(), logs: core.NewLogs(), installs: core.NewInstalls(), updater: core.NewUpdater(nil, nil),
		self: core.NewSelfUpdater("2.39.0"), installer: &core.SelfInstaller{}}
	d.speakPageLanguage()
	r := httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"locale":"vi"}`))
	r.Header.Set(core.TokenHeader, token)
	d.proxy.Middleware(http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), r)
	for name, lang := range map[string]func() string{
		"servers": d.servers.Lang, "phone": d.phone.Lang, "machines": d.machines.Lang, "logs": d.logs.Lang,
		"installs": d.installs.Lang, "updater": d.updater.Lang, "self": d.self.Lang, "installer": d.installer.Lang,
	} {
		if lang == nil || lang() != "vi" {
			t.Errorf("%s does not follow the page's language", name)
		}
	}
}

func TestJSString(t *testing.T) {
	in := "a\"</script>"
	got := jsString(in)
	var back string
	if strings.Contains(got, "</") || json.Unmarshal([]byte(got), &back) != nil || back != in {
		t.Fatal(got)
	}
}

func TestOSThreadRunsInOrderOnOneThread(t *testing.T) {
	th := newOSThread()
	var got []int
	for i := range 3 {
		if err := th.run(func() error { got = append(got, i); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprint(got) != "[0 1 2]" {
		t.Errorf("calls ran as %v", got)
	}
	want := errors.New("no toast")
	if err := th.run(func() error { return want }); err != want {
		t.Errorf("error %v, want %v", err, want)
	}
	if err := th.run(func() error { panic("boom") }); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("panic gave %v", err)
	}
	if err := th.run(func() error { return nil }); err != nil {
		t.Errorf("after a panic: %v", err)
	}
}

// The menu goes on a tray icon on Windows, on Linux only when a tray host
// runs, and never on macOS, whose menu bar is the system's.
func TestUseTray(t *testing.T) {
	for _, c := range []struct {
		goos string
		host bool
		want bool
	}{
		{"windows", false, true},
		{"linux", true, true},
		{"linux", false, false},
		{"darwin", true, false},
	} {
		asked := false
		got := useTray(c.goos, func() bool { asked = true; return c.host })
		if got != c.want {
			t.Errorf("%s, host %v: %v, want %v", c.goos, c.host, got, c.want)
		}
		if asked != (c.goos == "linux") {
			t.Errorf("%s: asked for a tray host %v", c.goos, asked)
		}
	}
}

// Reload and Quit leave Ctrl+R and Ctrl+Q to the terminal.
func TestShortcutsTakeShift(t *testing.T) {
	for _, k := range []string{reloadShortcut, quitShortcut} {
		if !strings.Contains(k, "Shift+") {
			t.Errorf("%s: want Shift, Ctrl+R and Ctrl+Q are the terminal's", k)
		}
	}
}

// Only a release build's stamp names a version; any other build is dev.
func TestVersionOf(t *testing.T) {
	for stamp, want := range map[string]string{
		"":                                    "dev",
		"termote-desktop-version=2.40.0":      "2.40.0",
		"termote-desktop-version=2.41.0-rc.1": "2.41.0-rc.1",
		"termote-desktop-version=":            "dev",
		"2.40.0":                              "dev",
	} {
		if got := versionOf(stamp); got != want {
			t.Errorf("versionOf(%q) = %q, want %q", stamp, got, want)
		}
	}
	if appVersion != "dev" {
		t.Fatalf("a test build is %q", appVersion)
	}
}

// The copy item names the address it copies, in the page's language, and
// its plain name without one.
func TestCopyWebLabel(t *testing.T) {
	d := &desktop{proxy: core.NewProxy(core.NewToken(), "wails://localhost", nil)}
	if got := d.copyWebLabel(""); got != "Copy Web Address" {
		t.Errorf("no address: %q", got)
	}
	if got := d.copyWebLabel("https://box.tail.ts.net"); got != "Copy https://box.tail.ts.net" {
		t.Errorf("address: %q", got)
	}
}

// The web links follow the current backend: a new target starts without
// the previous one's, a read for a replaced backend changes nothing, and
// the copy item's label names what it copies, the address published last.
func TestSetWebLinks(t *testing.T) {
	origMain, origAsync := onMainThread, onMainThreadAsync
	t.Cleanup(func() { onMainThread, onMainThreadAsync = origMain, origAsync })
	var queued []func()
	onMainThread = func(fn func()) { fn() }
	onMainThreadAsync = func(fn func()) { queued = append(queued, fn) }
	run := func() {
		for _, fn := range queued {
			fn()
		}
		queued = nil
	}
	// What each window's page was told, in order.
	origScript := windowScript
	t.Cleanup(func() { windowScript = origScript })
	told := map[uint][]string{}
	windowScript = func(w appWindow, script string) { told[w.ID()] = append(told[w.ID()], script) }
	type given struct {
		address string
		order   uint64
	}
	pageGets := func(id uint, gives ...given) {
		t.Helper()
		want := []string{}
		for _, g := range gives {
			want = append(want, webAddressScript(core.AppOrigin(), g.address, g.order))
		}
		if !slices.Equal(told[id], want) {
			t.Fatalf("window %d was told %q, want %q", id, told[id], want)
		}
		delete(told, id)
	}
	a, b := &core.Backend{}, &core.Backend{}
	d := &desktop{proxy: core.NewProxy(core.NewToken(), "wails://localhost", nil), backend: a, wins: newWindowSet()}
	d.wins.setMain(&fakeWindow{id: 1})
	if epoch, err := d.wins.reserve(); err != nil || !d.wins.add(epoch, &fakeWindow{id: 2}) {
		t.Fatal("the second window was refused")
	}
	m := application.NewMenu()
	d.openWebItem = m.Add("Open in Browser").SetEnabled(false)
	d.copyWebItem = m.Add("Copy Web Address").SetEnabled(false)

	if !d.setWebLinks(a, "http://127.0.0.1:7680", "http://192.168.1.5:7680") {
		t.Fatal("the current backend's links were refused")
	}
	// Published, then shown when the main thread runs it: both calls'
	// updates show the last address.
	d.setWebLinks(a, "http://127.0.0.1:7680", "https://box.tail.ts.net")
	run()
	if d.webShown != "https://box.tail.ts.net" || d.copyWebItem.Label() != "Copy https://box.tail.ts.net" ||
		!d.copyWebItem.Enabled() || !d.openWebItem.Enabled() {
		t.Fatalf("shown %q, label %q", d.webShown, d.copyWebItem.Label())
	}
	// Every window's page ends on the address the label names, and a page
	// that loads later gets it.
	for _, id := range []uint{1, 2} {
		pageGets(id, given{"https://box.tail.ts.net", 1}, given{"https://box.tail.ts.net", 2})
	}
	d.giveWebAddress(&fakeWindow{id: 3})
	run()
	pageGets(3, given{"https://box.tail.ts.net", 2})

	// Another target: its links start empty, and a late read for the old
	// one is dropped.
	d.mu.Lock()
	d.backend = b
	d.mu.Unlock()
	d.setWebLinks(b, "", "")
	if d.setWebLinks(a, "http://127.0.0.1:7680", "http://192.168.1.5:7680") {
		t.Fatal("a replaced backend's links were published")
	}
	run()
	if open, copyLink := d.webLinks(); open != "" || copyLink != "" || d.webShown != "" {
		t.Fatalf("links %q, %q, shown %q after the target changed", open, copyLink, d.webShown)
	}
	if d.copyWebItem.Label() != "Copy Web Address" || d.copyWebItem.Enabled() || d.openWebItem.Enabled() {
		t.Fatalf("items still offer the old target: %q", d.copyWebItem.Label())
	}
	pageGets(1, given{"", 3})
	pageGets(2, given{"", 3})
}

// The address reaches only the app's own page, as data, and one that Wails
// runs late never replaces a newer one.
func TestWebAddressScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is not on PATH, and CI is set")
		}
		t.Skip("node is not on PATH")
	}
	const address = `https://box/"</script>');alert(1)//`
	const newer = "https://newer.example"
	script := webAddressScript("wails://localhost", address, 2)
	if strings.Contains(script, "</") {
		t.Errorf("unescaped: %s", script)
	}
	var b strings.Builder
	b.WriteString("const out=[];class Event{constructor(t){this.type=t}}\n")
	for _, host := range []string{"localhost", "evil"} {
		fmt.Fprintf(&b, "{const location={protocol:'wails:',host:%s};let ev=null;const window={dispatchEvent(e){ev=e.type}};"+
			"%s;out.push([ev,window.__termoteDesktopWebAddress??null]);%s;%s;"+
			"out.push([ev,window.__termoteDesktopWebAddress??null])}\n", jsString(host), script,
			webAddressScript("wails://localhost", newer, 3), script)
	}
	b.WriteString("console.log(JSON.stringify(out))\n")
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(b.String())
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var results [][]any
	if err := json.Unmarshal(got, &results); err != nil || len(results) != 4 {
		t.Fatalf("node said %s (%v)", got, err)
	}
	if results[0][0] != webAddressEvent || results[0][1] != address {
		t.Errorf("app origin: %v", results[0])
	}
	if results[1][1] != newer {
		t.Errorf("a late script replaced the newer address: %v", results[1])
	}
	for _, r := range results[2:] {
		if r[0] != nil || r[1] != nil {
			t.Errorf("other origin: %v", r)
		}
	}
}
