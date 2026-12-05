package main

import (
	"errors"
	"maps"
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
}

func newTestDesktop(t *testing.T) *testDesktop {
	t.Helper()
	td := &testDesktop{windows: map[uint]*fakeWindow{}, titles: map[uint][]string{}}
	td.nextID.Store(1)
	d := &desktop{wins: newWindowSet(), proxy: core.NewProxy("tok", core.AppOrigin(), core.NewPolicies(fstest.MapFS{}, core.AppOrigin())),
		self: core.NewSelfUpdater(core.DevVersion)}
	td.desktop = d
	// Each reserve is a second after the last: the 250 ms pace never
	// refuses unless a test says so.
	d.wins.now = func() time.Time { return time.Unix(td.clock.Add(1), 0) }
	td.main = &fakeWindow{id: 1}
	td.main.onClose = func() { d.windowClosing(1) }
	td.windows[1] = td.main
	d.wins.setMain(td.main)
	d.backend = &core.Backend{}

	origNew, origTitle, origMain := newWindow, setNativeTitle, onMainThread
	t.Cleanup(func() { newWindow, setNativeTitle, onMainThread = origNew, origTitle, origMain })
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
		if got := composeTitle(c.page, c.label); got != c.want {
			t.Errorf("composeTitle(%q, %q) = %q, want %q", c.page, c.label, got, c.want)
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
