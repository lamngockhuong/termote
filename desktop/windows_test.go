package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// fakeWindow is a window as windowSet sees it.
type fakeWindow struct {
	id                         uint
	focused, visible, minimise atomic.Bool
	closes                     atomic.Int32
	onClose                    func()
}

func (w *fakeWindow) ID() uint          { return w.id }
func (w *fakeWindow) IsFocused() bool   { return w.focused.Load() }
func (w *fakeWindow) IsVisible() bool   { return w.visible.Load() }
func (w *fakeWindow) IsMinimised() bool { return w.minimise.Load() }
func (w *fakeWindow) Close() {
	w.closes.Add(1)
	if w.onClose != nil {
		w.onClose()
	}
}

// testDesktop is a desktop whose windows are fakes: newWindow opens a
// fakeWindow that closes as Wails would (its closing hook runs), titles are
// recorded, and main-thread calls run at once.
type testDesktop struct {
	*desktop
	mu      sync.Mutex
	opened  []application.WebviewWindowOptions
	windows map[uint]*fakeWindow
	titles  map[uint][]string
	nextID  atomic.Uint32
	main    *fakeWindow
	clock   atomic.Int64
	quits   atomic.Int32
}

func newTestDesktop(t *testing.T) *testDesktop {
	t.Helper()
	td := &testDesktop{windows: map[uint]*fakeWindow{}, titles: map[uint][]string{}}
	td.nextID.Store(1)
	d := &desktop{wins: newWindowSet(), proxy: core.NewProxy("tok", core.AppOrigin(), core.NewPolicies(fstest.MapFS{}, core.AppOrigin())),
		self: core.NewSelfUpdater(core.DevVersion), connect: core.NewConnectState()}
	td.desktop = d
	// Each reserve is a second after the last: the 250 ms pace never
	// refuses unless a test says so.
	d.wins.now = func() time.Time { return time.Unix(td.clock.Add(1), 0) }
	td.main = &fakeWindow{id: 1}
	td.main.onClose = func() { d.windowClosing(1) }
	td.windows[1] = td.main
	d.wins.setMain(td.main)
	d.backend = &core.Backend{}

	origNew, origTitle, origMain, origAsync := newWindow, setNativeTitle, onMainThread, onMainThreadAsync
	origOS, origNotice, origQuit := currentOS, sendNotice, appQuit
	onMainThreadAsync = func(fn func()) { fn() }
	t.Cleanup(func() {
		newWindow, setNativeTitle, onMainThread, onMainThreadAsync = origNew, origTitle, origMain, origAsync
		currentOS, sendNotice, appQuit = origOS, origNotice, origQuit
	})
	// Linux without a tray host unless a test says otherwise: closing the
	// main window quits, as it always did there.
	currentOS = "linux"
	sendNotice = func(*desktop, core.Notification) error { return errors.New("no notifications in tests") }
	appQuit = func(*desktop) { td.quits.Add(1) }
	newWindow = func(_ *desktop, opts application.WebviewWindowOptions) appWindow {
		w := &fakeWindow{id: uint(td.nextID.Add(1))}
		w.onClose = func() { d.windowClosing(w.id) }
		td.mu.Lock()
		td.opened = append(td.opened, opts)
		td.windows[w.id] = w
		td.mu.Unlock()
		return w
	}
	setNativeTitle = func(_ *desktop, id uint, title string) {
		td.mu.Lock()
		defer td.mu.Unlock()
		td.titles[id] = append(td.titles[id], title)
	}
	onMainThread = func(fn func()) { fn() }
	return td
}

func (td *testDesktop) lastTitle(id uint) string {
	td.mu.Lock()
	defer td.mu.Unlock()
	ts := td.titles[id]
	if len(ts) == 0 {
		return ""
	}
	return ts[len(ts)-1]
}

func TestWindowOptions(t *testing.T) {
	for _, tray := range []bool{true, false} {
		d := &desktop{trayMode: tray}
		for _, popup := range []bool{false, true} {
			o := d.windowOptions("wails://localhost/#/overview", popup)
			if !maps.Equal(o.Permissions, windowPermissions()) {
				t.Errorf("tray %v popup %v: permissions %v", tray, popup, o.Permissions)
			}
			w, h := 1280, 820
			if popup {
				w, h = 1100, 800
			}
			if o.Width != w || o.Height != h || o.MinWidth != 480 || o.MinHeight != 360 || o.URL != "wails://localhost/#/overview" {
				t.Errorf("tray %v popup %v: %+v", tray, popup, o)
			}
			if tray != (o.KeyBindings[reloadShortcut] != nil && o.KeyBindings[quitShortcut] != nil) || tray == o.UseApplicationMenu {
				t.Errorf("tray %v: shortcuts %v, application menu %v", tray, o.KeyBindings, o.UseApplicationMenu)
			}
		}
	}
}

func TestOpenWindow(t *testing.T) {
	td := newTestDesktop(t)
	if err := td.openWindow("/?machine=0123456789abcdef#/s/a/b/c?solo=1", true); err != nil {
		t.Fatal(err)
	}
	o := td.opened[0]
	if o.URL != core.AppOrigin()+"/?machine=0123456789abcdef#/s/a/b/c?solo=1" || o.Width != 1100 || o.Name != "win-1" ||
		!maps.Equal(o.Permissions, windowPermissions()) || o.Title != "Termote" {
		t.Fatalf("opened %+v", o)
	}
	if !td.wins.isSecondary(2) || td.wins.isSecondary(1) {
		t.Fatal("the new window is not one Go opened, or the main one is")
	}
	for _, bad := range []string{"//evil.example/", "/login", ""} {
		if err := td.openWindow(bad, false); !errors.Is(err, core.ErrNotReady) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	td.backend = nil
	if err := td.openWindow("/", false); !errors.Is(err, core.ErrNotReady) {
		t.Errorf("without a target: %v", err)
	}
	if len(td.opened) != 1 {
		t.Fatalf("opened %d", len(td.opened))
	}
}

// The limit counts the windows being opened; the main one is not counted.
func TestOpenWindowLimit(t *testing.T) {
	td := newTestDesktop(t)
	var wg sync.WaitGroup
	var ok, tooMany atomic.Int32
	for range 20 {
		wg.Go(func() {
			switch err := td.openWindow("/", false); {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, core.ErrTooManyWindows):
				tooMany.Add(1)
			default:
				t.Errorf("unexpected %v", err)
			}
		})
	}
	wg.Wait()
	if ok.Load() != maxWindows || tooMany.Load() != 20-maxWindows || len(td.opened) != maxWindows {
		t.Fatalf("%d opened, %d refused, %d made", ok.Load(), tooMany.Load(), len(td.opened))
	}
	// One closes: one more may open.
	td.windows[2].Close()
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
}

func TestOpenWindowPace(t *testing.T) {
	td := newTestDesktop(t)
	now := time.Unix(100, 0)
	td.wins.now = func() time.Time { return now }
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(openEvery - time.Millisecond)
	if err := td.openWindow("/", false); !errors.Is(err, core.ErrTooFast) {
		t.Fatalf("a double click: %v", err)
	}
	now = now.Add(time.Millisecond)
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
}

// A window being opened when the target changes, or the main window closes,
// closes as soon as it is made.
func TestOpenWindowEpoch(t *testing.T) {
	td := newTestDesktop(t)
	orig := newWindow
	newWindow = func(d *desktop, opts application.WebviewWindowOptions) appWindow {
		d.closeWindows()
		return orig(d, opts)
	}
	if err := td.openWindow("/", false); !errors.Is(err, core.ErrNotReady) {
		t.Fatalf("epoch changed: %v", err)
	}
	if w := td.windows[2]; w == nil || w.closes.Load() != 1 || td.wins.isSecondary(2) {
		t.Fatal("the window made in another epoch stays")
	}
	newWindow = func(d *desktop, opts application.WebviewWindowOptions) appWindow {
		td.main.Close()
		return orig(d, opts)
	}
	if err := td.openWindow("/", false); !errors.Is(err, core.ErrNotReady) {
		t.Fatalf("main closed: %v", err)
	}
	if w := td.windows[3]; w == nil || w.closes.Load() != 1 {
		t.Fatal("the window made while the main one closed stays")
	}
	newWindow = orig
	if err := td.openWindow("/", false); !errors.Is(err, core.ErrNotReady) {
		t.Fatalf("after the main window closed: %v", err)
	}
	if err := td.setTitle(1, "x"); !errors.Is(err, core.ErrNotAWindow) {
		t.Fatalf("title of the closed main window: %v", err)
	}
}

func TestCloseMainClosesAll(t *testing.T) {
	td := newTestDesktop(t)
	for range 3 {
		if err := td.openWindow("/", false); err != nil {
			t.Fatal(err)
		}
	}
	td.main.Close()
	for id := uint(2); id <= 4; id++ {
		if td.windows[id].closes.Load() != 1 {
			t.Errorf("window %d still open", id)
		}
	}
	if len(td.wins.all()) != 0 || td.mainWebview() != nil {
		t.Fatal("windows left after the main one closed")
	}
	if err := td.openInMain(2, "/"); !errors.Is(err, core.ErrNotAWindow) {
		t.Fatalf("open in main after it closed: %v", err)
	}
}

func TestOpenInMain(t *testing.T) {
	td := newTestDesktop(t)
	if err := td.openWindow("/#/s/a/b/c?solo=1", false); err != nil {
		t.Fatal(err)
	}
	for _, sender := range []uint{1, 9, 0} {
		if err := td.openInMain(sender, "/#/s/a/b/c"); !errors.Is(err, core.ErrNotAWindow) {
			t.Errorf("from %d: %v", sender, err)
		}
	}
	if err := td.openInMain(2, "/login"); !errors.Is(err, core.ErrNotAWindow) {
		t.Errorf("bad link: %v", err)
	}
	if err := td.openInMain(2, "/#/s/a/b/c"); err != nil {
		t.Fatal(err)
	}
	if td.windows[2].closes.Load() != 1 || td.wins.isSecondary(2) {
		t.Fatal("the window that handed its link over is still open")
	}
}

func TestQuietAsksEachWindow(t *testing.T) {
	td := newTestDesktop(t)
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	w := td.windows[2]
	td.main.visible.Store(true)
	w.visible.Store(true)
	if td.quiet() {
		t.Fatal("quiet with no window focused")
	}
	w.focused.Store(true)
	if !td.quiet() {
		t.Fatal("not quiet with a window in front")
	}
	w.minimise.Store(true)
	if td.quiet() {
		t.Fatal("quiet with the focused window minimised")
	}
	w.minimise.Store(false)
	// Closing the focused window: no event left it focused.
	w.Close()
	if td.quiet() {
		t.Fatal("quiet after the focused window closed")
	}
	td.main.focused.Store(true)
	if !td.quiet() {
		t.Fatal("not quiet with the main window in front")
	}
}

// quiet asks the windows on the main thread without the set's lock, so it
// never waits on closeWindows or a window closing.
func TestQuietWhileClosing(t *testing.T) {
	td := newTestDesktop(t)
	var mainThread sync.Mutex
	onMainThread = func(fn func()) {
		mainThread.Lock()
		defer mainThread.Unlock()
		fn()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			_ = td.openWindow("/", false)
			td.closeWindows()
			td.quiet()
		}
	}()
	for range 200 {
		td.quiet()
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("quiet and closeWindows deadlocked")
	}
}

func TestComposeTitle(t *testing.T) {
	long := strings.Repeat("\u2800x", 150)
	for _, c := range []struct{ page, label, want string }{
		{"main · Termote", "", "main — Termote"},
		{"● Tệp.ts · Termote", "WSL: Ubuntu", "● Tệp.ts — Termote (WSL: Ubuntu)"},
		{"", "", "Termote"},
		{"Termote", "", "Termote"},
		{"● Termote", "", "● Termote"},
		{"● Termote", "WSL: Ubuntu", "● Termote — WSL: Ubuntu"},
		{"● main · Termote", "", "● main — Termote"},
		{"", "This computer", "Termote — This computer"},
		{"   ", "", "Termote"},
		{strings.Repeat("a", 300), "", strings.Repeat("a", maxPageTitle) + " — Termote"},
		{long, "", string([]rune(long)[:maxPageTitle]) + " — Termote"},
	} {
		if got := composeTitle("en", c.page, c.label); got != c.want {
			t.Errorf("composeTitle(%q, %q) = %q, want %q", c.page, c.label, got, c.want)
		}
	}
	// The parentheses follow the language.
	for lang, want := range map[string]string{"vi": "main — Termote (WSL: Ubuntu)", "zh-CN": "main — Termote（WSL: Ubuntu）"} {
		if got := composeTitle(lang, "main · Termote", "WSL: Ubuntu"); got != want {
			t.Errorf("composeTitle(%q) = %q, want %q", lang, got, want)
		}
	}
}

func TestSetTitle(t *testing.T) {
	td := newTestDesktop(t)
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	if err := td.setTitle(7, "x"); !errors.Is(err, core.ErrNotAWindow) {
		t.Fatalf("unknown window: %v", err)
	}
	for _, id := range []uint{1, 2} {
		if err := td.setTitle(id, "tab · Termote"); err != nil {
			t.Fatal(err)
		}
		if err := td.setTitle(id, "tab · Termote"); err != nil {
			t.Fatal(err)
		}
		if got := td.titles[id]; len(got) != 1 || got[0] != "tab — Termote" {
			t.Fatalf("window %d titles %q", id, got)
		}
	}
	// The offline page: the main window's fallback title, which a late
	// title of the page before it does not replace.
	td.wins.setOffline(true)
	td.closeWindows()
	if td.lastTitle(1) != "Termote" {
		t.Fatalf("offline title %q", td.lastTitle(1))
	}
	td.wins.setLabel("WSL: Debian")
	if err := td.setTitle(1, "late · Termote"); err != nil {
		t.Fatal(err)
	}
	if got := td.lastTitle(1); got != "Termote" {
		t.Fatalf("a late title replaced the offline one: %q", got)
	}
	// Go sends the main window back to the PWA, whose title then shows.
	td.wins.setOffline(false)
	if err := td.setTitle(1, "new · Termote"); err != nil {
		t.Fatal(err)
	}
	if td.lastTitle(1) != "new — Termote (WSL: Debian)" {
		t.Fatalf("title %q", td.lastTitle(1))
	}
	// bumpEpoch forgets the main window's title, so the same title is
	// shown again.
	td.closeWindows()
	if td.lastTitle(1) != "Termote — WSL: Debian" {
		t.Fatalf("after closeWindows %q", td.lastTitle(1))
	}
	if err := td.setTitle(1, "new · Termote"); err != nil || td.lastTitle(1) != "new — Termote (WSL: Debian)" {
		t.Fatalf("same title again: %v %q", err, td.lastTitle(1))
	}
}

// The windows of the old target close before the proxy reaches the new one.
func TestUseBackendClosesWindowsFirst(t *testing.T) {
	td := newTestDesktop(t)
	td.watch = core.NewVersionWatch(nil)
	for range 2 {
		if err := td.openWindow("/", false); err != nil {
			t.Fatal(err)
		}
	}
	var seen []*core.Backend
	var opened []error
	for _, id := range []uint{2, 3} {
		w := td.windows[id]
		w.onClose = func() {
			seen = append(seen, td.current())
			// A page asking for a window while the target changes.
			opened = append(opened, td.openWindow("/", false))
			td.windowClosing(w.id)
		}
	}
	oldBackend, next := td.current(), &core.Backend{}
	if got := td.useBackend(next, true); got != oldBackend {
		t.Fatal("useBackend did not return the old backend")
	}
	if len(seen) != 2 || seen[0] != oldBackend || seen[1] != oldBackend {
		t.Fatalf("windows closed with backend %v, want the old one", seen)
	}
	if td.current() != next || len(td.wins.all()) != 1 {
		t.Fatal("the target did not change, or windows are left")
	}
	for _, err := range opened {
		if !errors.Is(err, core.ErrNotReady) {
			t.Fatalf("a window opened while the target changed: %v", err)
		}
	}
	// Until the main window was sent to the next target.
	if err := td.openWindow("/", false); !errors.Is(err, core.ErrNotReady) {
		t.Fatalf("before endSwitch: %v", err)
	}
	td.wins.endSwitch()
	if err := td.openWindow("/", false); err != nil {
		t.Fatalf("after endSwitch: %v", err)
	}
}

// A window being opened counts as open until add takes it back.
func TestWaitClosedCountsPending(t *testing.T) {
	s := newWindowSet()
	s.setMain(&fakeWindow{id: 1})
	epoch, err := s.reserve()
	if err != nil {
		t.Fatal(err)
	}
	if s.waitClosed(30 * time.Millisecond) {
		t.Fatal("waitClosed did not wait for the window being opened")
	}
	s.bumpEpoch()
	if s.add(epoch, &fakeWindow{id: 2}) {
		t.Fatal("a window of the last epoch was kept")
	}
	if !s.waitClosed(30 * time.Millisecond) {
		t.Fatal("waitClosed still waits")
	}
}

// mainLinkData is the JSON data mainLinkScript passes its page.
func mainLinkData(t *testing.T, script string) map[string]string {
	t.Helper()
	const head = "(function(d){"
	i := strings.LastIndex(script, "})(")
	if !strings.HasPrefix(script, head) || i < 0 || !strings.HasSuffix(script, ")") {
		t.Fatalf("script shape: %s", script)
	}
	var data map[string]string
	if err := json.Unmarshal([]byte(script[i+3:len(script)-1]), &data); err != nil {
		t.Fatalf("data is not JSON: %v: %s", err, script)
	}
	return data
}

func TestMainLinkScriptData(t *testing.T) {
	const origin = "wails://localhost"
	for _, tc := range []struct{ link, base, hash string }{
		{"/", "/", ""},
		{"/?machine=0123456789abcdef", "/?machine=0123456789abcdef", ""},
		{"/#/s/a/b/c", "/", "#/s/a/b/c"},
		{"/?machine=0123456789abcdef#/overview", "/?machine=0123456789abcdef", "#/overview"},
		{"/#/s/a'b/(c)?x=1&y=%23#", "/", "#/s/a'b/(c)?x=1&y=%23#"},
		{"/#/s/*~!.-_", "/", "#/s/*~!.-_"},
	} {
		script := mainLinkScript(origin, tc.link)
		d := mainLinkData(t, script)
		if d["origin"] != origin || d["base"] != tc.base || d["hash"] != tc.hash || d["url"] != origin+tc.link {
			t.Errorf("%q: %v", tc.link, d)
		}
		// The code around the data is the same for every link: nothing of
		// the link is code.
		code := strings.Replace(script, script[strings.LastIndex(script, "})(")+3:len(script)-1], "", 1)
		if code != strings.Replace(mainLinkScript(origin, "/"), `{"origin":"wails://localhost","base":"/","hash":"","url":"wails://localhost/"}`, "", 1) {
			t.Errorf("%q: code changed: %s", tc.link, code)
		}
	}
	// What the grammar never lets through is still data.
	odd := "/#/s/\"</script> ');alert(1)//"
	if d := mainLinkData(t, mainLinkScript(origin, odd)); d["hash"] != "#/s/\"</script> ');alert(1)//" {
		t.Errorf("odd link: %v", d)
	}
	if s := mainLinkScript(origin, odd); strings.Contains(s, "</") || strings.Contains(s, " ") {
		t.Errorf("unescaped: %s", s)
	}
}

// TestMainLinkScriptDecision runs the script against a stand-in location:
// the hash changes only when the page shows the link's path and query, else
// the page loads the link, and a page of another origin is left alone.
func TestMainLinkScriptDecision(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		// CI must run it: a skip there would go unseen.
		if os.Getenv("CI") != "" {
			t.Fatal("node is not on PATH, and CI is set")
		}
		t.Skip("node is not on PATH")
	}
	const origin = "wails://localhost"
	cases := []struct {
		name, protocol, host, path, search, hash, link, want string
	}{
		{"other pane", "wails:", "localhost", "/", "", "#/s/a", "/#/s/b", "hash #/s/b"},
		{"no hash yet", "wails:", "localhost", "/", "", "", "/#/s/b", "hash #/s/b"},
		{"same hash", "wails:", "localhost", "/", "", "#/s/b", "/#/s/b", "hash #/s/b"},
		{"overview", "wails:", "localhost", "/", "", "#/s/a", "/#/overview", "hash #/overview"},
		{"same machine", "wails:", "localhost", "/", "?machine=0123456789abcdef", "#/s/a", "/?machine=0123456789abcdef#/s/b", "hash #/s/b"},
		{"odd fragment", "wails:", "localhost", "/", "", "#/s/a", "/#/s/a'b/(c)?x=1&y=%23#", "hash #/s/a'b/(c)?x=1&y=%23#"},
		{"other machine", "wails:", "localhost", "/", "", "#/s/a", "/?machine=0123456789abcdef#/s/a", "assign wails://localhost/?machine=0123456789abcdef#/s/a"},
		{"back to this server", "wails:", "localhost", "/", "?machine=0123456789abcdef", "#/s/a", "/#/s/a", "assign wails://localhost/#/s/a"},
		{"extra query", "wails:", "localhost", "/", "?x=1", "#/s/a", "/#/s/b", "assign wails://localhost/#/s/b"},
		{"offline page", "wails:", "localhost", "/desktop/offline", "", "", "/#/s/b", "assign wails://localhost/#/s/b"},
		{"no fragment", "wails:", "localhost", "/", "", "#/s/a", "/", "assign wails://localhost/"},
		{"other host", "wails:", "evil", "/", "", "#/s/a", "/#/s/b", "none"},
		{"other scheme", "https:", "localhost", "/", "", "#/s/a", "/#/s/b", "none"},
	}
	var b strings.Builder
	b.WriteString("const out=[];\n")
	for _, tc := range cases {
		loc, _ := json.Marshal(map[string]string{"protocol": tc.protocol, "host": tc.host, "pathname": tc.path, "search": tc.search, "hash": tc.hash})
		fmt.Fprintf(&b, "{const l=Object.assign(%s,{assign(u){this.did='assign '+u}});let did='none';"+
			"Object.defineProperty(l,'did',{set(v){did=v}});"+
			"Object.defineProperty(l,'hash',{get(){return %s},set(v){did='hash '+v}});"+
			"(function(location){%s})(l);out.push(did)}\n", loc, jsString(tc.hash), mainLinkScript(origin, tc.link))
	}
	b.WriteString("console.log(JSON.stringify(out))\n")
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(b.String())
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var results []string
	if err := json.Unmarshal(got, &results); err != nil || len(results) != len(cases) {
		t.Fatalf("node said %s (%v)", got, err)
	}
	for i, tc := range cases {
		if results[i] != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, results[i], tc.want)
		}
	}
}

// The titles name this computer in the page's language, and take the new
// words as soon as the page changes language; a WSL distro's name stays.
func TestTitleLanguage(t *testing.T) {
	td := newTestDesktop(t)
	td.wins.lang = td.lang
	td.proxy.Prefs.OnLocale = td.relabelMenu
	td.wins.setLabel(core.NativeTarget("").Label)
	if err := td.setTitle(1, "Termote"); err != nil {
		t.Fatal(err)
	}
	if got := td.lastTitle(1); got != "Termote — This computer" {
		t.Fatalf("title %q", got)
	}
	r := httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"locale":"vi"}`))
	r.Header.Set(core.TokenHeader, "tok")
	w := httptest.NewRecorder()
	td.proxy.Middleware(http.NotFoundHandler()).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("prefs: %d", w.Code)
	}
	if got := td.lastTitle(1); got != "Termote — Máy này" {
		t.Fatalf("title after the change %q", got)
	}
	td.wins.setLabel(core.WSLTarget("Debian").Label)
	td.applyTitle(1)
	if got := td.lastTitle(1); got != "Termote — WSL: Debian" {
		t.Fatalf("title %q", got)
	}
}

// TestFileDropScript runs the script against a stand-in window: the page of
// the app's origin gets the paths and the target as they were, odd
// characters included; a page of another origin gets nothing.
func TestFileDropScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is not on PATH, and CI is set")
		}
		t.Skip("node is not on PATH")
	}
	const origin = "wails://localhost"
	paths := []string{`C:\Users\a b\x.pdf`, "/tmp/\"</script>');alert(1)//.txt"}
	script := fileDropScript(origin, paths, "terminal")
	if strings.Contains(script, "</") {
		t.Errorf("unescaped: %s", script)
	}
	var b strings.Builder
	b.WriteString("const out=[];class CustomEvent{constructor(t,o){this.type=t;this.detail=o.detail}}\n")
	for _, host := range []string{"localhost", "evil"} {
		fmt.Fprintf(&b, "{const location={protocol:'wails:',host:%s};const window={dispatchEvent(e){out.push([e.type,e.detail])}};"+
			"let n=out.length;%s;if(out.length===n)out.push(null)}\n", jsString(host), script)
	}
	b.WriteString("console.log(JSON.stringify(out))\n")
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(b.String())
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var results []json.RawMessage
	if err := json.Unmarshal(got, &results); err != nil || len(results) != 2 {
		t.Fatalf("node said %s (%v)", got, err)
	}
	want, _ := json.Marshal([]any{fileDropEvent, map[string]any{"paths": paths, "target": "terminal"}})
	var a, w any
	_ = json.Unmarshal(results[0], &a)
	_ = json.Unmarshal(want, &w)
	if fmt.Sprint(a) != fmt.Sprint(w) {
		t.Errorf("app origin: %s, want %s", results[0], want)
	}
	if string(results[1]) != "null" {
		t.Errorf("other origin: %s", results[1])
	}
}

// background makes td keep running when its main window closes: a tray
// icon, its settings in a folder of their own.
func (td *testDesktop) background(t *testing.T) {
	t.Helper()
	td.trayMode = true
	td.settings = core.NewSettingsStore(t.TempDir())
}

func TestCloseMainHides(t *testing.T) {
	td := newTestDesktop(t)
	td.background(t)
	for range 2 {
		if err := td.openWindow("/", false); err != nil {
			t.Fatal(err)
		}
	}
	epoch := td.wins.epoch
	if !td.windowClosing(1) {
		t.Fatal("closing the main window was not cancelled")
	}
	for id := uint(2); id <= 3; id++ {
		if td.windows[id].closes.Load() != 0 || !td.wins.isSecondary(id) {
			t.Errorf("window %d closed with the hidden main window", id)
		}
	}
	if td.wins.epoch != epoch || td.wins.mainWindow() == nil || !td.wins.isMainHidden() || td.quits.Load() != 0 {
		t.Fatal("the hidden main window was taken as closed")
	}
	// It is still the main window: a page in it sets its title, Go opens
	// windows for it, and shown again it is no longer hidden.
	if err := td.setTitle(1, "x"); err != nil {
		t.Fatal(err)
	}
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	td.wins.shown()
	if td.wins.isMainHidden() {
		t.Fatal("still hidden once shown")
	}
}

// Closing the last window Go opened while the main one is hidden quits
// nothing.
func TestCloseSecondaryWhileHidden(t *testing.T) {
	td := newTestDesktop(t)
	td.background(t)
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	td.windowClosing(1)
	if td.windowClosing(2) {
		t.Fatal("closing a window Go opened was cancelled")
	}
	if td.wins.isSecondary(2) || td.wins.mainWindow() == nil || td.quits.Load() != 0 {
		t.Fatal("closing the last window Go opened took the hidden main window along")
	}
}

// Where the app cannot keep running, or must not, closing the main window
// closes every window as before.
func TestCloseMainQuits(t *testing.T) {
	for name, setup := range map[string]func(*testDesktop, *testing.T){
		"setting off": func(td *testDesktop, t *testing.T) {
			td.background(t)
			if err := td.settings.SetCloseToBackground(false); err != nil {
				t.Fatal(err)
			}
		},
		"no tray host": func(td *testDesktop, t *testing.T) { td.settings = core.NewSettingsStore(t.TempDir()) },
		"quitting":     func(td *testDesktop, t *testing.T) { td.background(t); td.quitting.Store(true) },
		"session ends": func(td *testDesktop, t *testing.T) { td.background(t); td.sessionEnding.Store(true) },
		"quit, hidden": func(td *testDesktop, t *testing.T) { td.background(t); td.windowClosing(1); td.quitting.Store(true) },
		"tray, windows": func(td *testDesktop, t *testing.T) {
			currentOS = "windows"
			td.trayMode = true
			td.quitting.Store(true)
		},
	} {
		td := newTestDesktop(t)
		if err := td.openWindow("/", false); err != nil {
			t.Fatal(err)
		}
		setup(td, t)
		if td.windowClosing(1) {
			t.Errorf("%s: closing the main window was cancelled", name)
		}
		if td.windows[2].closes.Load() != 1 || td.wins.mainWindow() != nil || td.wins.isMainHidden() {
			t.Errorf("%s: windows left after the main one closed", name)
		}
		// Off macOS, Wails quits once the last window closed.
		if td.quits.Load() != 0 {
			t.Errorf("%s: quit asked off macOS", name)
		}
	}
}

func TestCloseMainMac(t *testing.T) {
	td := newTestDesktop(t)
	currentOS = "darwin"
	td.settings = core.NewSettingsStore(t.TempDir())
	// The Dock shows the app again: no tray needed.
	if !td.windowClosing(1) {
		t.Fatal("not hidden on macOS")
	}
	td.wins.shown()
	if err := td.settings.SetCloseToBackground(false); err != nil {
		t.Fatal(err)
	}
	if td.windowClosing(1) {
		t.Fatal("hidden with the setting off")
	}
	// macOS keeps an app without windows: the app quits itself.
	deadline := time.Now().Add(5 * time.Second)
	for td.quits.Load() != 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if td.quits.Load() != 1 || !td.quitting.Load() {
		t.Fatalf("quit %d times", td.quits.Load())
	}
}

// The quit of Wails closes the main window: a quit already going on asks
// none again.
func TestCloseMainMacWhileQuitting(t *testing.T) {
	td := newTestDesktop(t)
	currentOS = "darwin"
	td.quitting.Store(true)
	if td.windowClosing(1) {
		t.Fatal("hidden while quitting")
	}
	time.Sleep(50 * time.Millisecond)
	if td.quits.Load() != 0 {
		t.Fatal("quit asked again")
	}
}

func TestQuitSetsQuitting(t *testing.T) {
	td := newTestDesktop(t)
	td.background(t)
	td.quit()
	if !td.quitting.Load() || td.quits.Load() != 1 || td.keepRunning() {
		t.Fatal("quit left the app keeping its window")
	}
}

// The notice that the app still runs goes out once ever, kept as sent only
// once it was.
func TestCloseHint(t *testing.T) {
	td := newTestDesktop(t)
	td.background(t)
	var sent []core.Notification
	fail := true
	sendNotice = func(_ *desktop, n core.Notification) error {
		if fail {
			return errors.New("no daemon")
		}
		sent = append(sent, n)
		return nil
	}
	td.closeHint()
	if td.settings.App().CloseHintShown {
		t.Fatal("kept as sent after it failed")
	}
	fail = false
	td.closeHint()
	td.closeHint()
	if len(sent) != 1 || !td.settings.App().CloseHintShown {
		t.Fatalf("sent %d", len(sent))
	}
	if n := sent[0]; n.ID != closeHintID || n.Link != "/" || !strings.Contains(n.Body, "tray") || n.Title == "" {
		t.Fatalf("notice %+v", n)
	}
	// macOS names the Dock.
	td2 := newTestDesktop(t)
	td2.background(t)
	currentOS = "darwin"
	sendNotice = func(_ *desktop, n core.Notification) error { sent = append(sent, n); return nil }
	td2.closeHint()
	if len(sent) != 2 || !strings.Contains(sent[1].Body, "Dock") {
		t.Fatalf("macOS notice %+v", sent)
	}
}

// A hiding asked in full screen waits for its end, and is dropped when the
// window is shown again meanwhile.
func TestHideWait(t *testing.T) {
	s := newWindowSet()
	s.setMain(&fakeWindow{id: 1})
	s.waitToHide()
	if s.takeHideWait() {
		t.Fatal("waits without a hiding")
	}
	s.hideMain()
	s.waitToHide()
	s.shown()
	if s.takeHideWait() {
		t.Fatal("hid a window shown again")
	}
	s.hideMain()
	s.waitToHide()
	if !s.takeHideWait() || s.takeHideWait() {
		t.Fatal("not once")
	}
	if !s.isMainHidden() {
		t.Fatal("no longer hidden")
	}
	s.closeMain()
	if s.isMainHidden() {
		t.Fatal("a closed window is hidden")
	}
}
