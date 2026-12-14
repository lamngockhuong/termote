package main

import (
	"strings"
	"sync"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// zoomFakeWindow is a window that keeps the zoom it was given.
type zoomFakeWindow struct {
	fakeWindow
	mu   sync.Mutex
	zoom float64
	sets int
}

func (w *zoomFakeWindow) SetZoom(f float64) application.Window {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.zoom = f
	w.sets++
	return nil
}

func (w *zoomFakeWindow) GetZoom() float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.zoom
}

func zoomDesktop(t *testing.T) (*desktop, *zoomFakeWindow, *zoomFakeWindow) {
	t.Helper()
	d := &desktop{wins: newWindowSet(), settings: core.NewSettingsStore(t.TempDir())}
	main, other := &zoomFakeWindow{fakeWindow: fakeWindow{id: 1}, zoom: 1}, &zoomFakeWindow{fakeWindow: fakeWindow{id: 2}, zoom: 1}
	d.wins.setMain(main)
	epoch, err := d.wins.reserve()
	if err != nil || !d.wins.add(epoch, other) {
		t.Fatalf("second window: %v", err)
	}
	return d, main, other
}

// A key changes the level of every window at once and keeps it; at an end
// nothing changes.
func TestStepZoom(t *testing.T) {
	d, main, other := zoomDesktop(t)
	d.stepZoom(1)
	d.stepZoom(1)
	for _, w := range []*zoomFakeWindow{main, other} {
		if w.GetZoom() != 1.25 || w.sets != 2 {
			t.Fatalf("window %d: zoom %v, %d sets", w.id, w.zoom, w.sets)
		}
	}
	if d.zoomLevel() != 1.25 {
		t.Fatalf("kept %v", d.zoomLevel())
	}
	d.stepZoom(0)
	if main.GetZoom() != 1 || d.settings.App().Zoom != nil {
		t.Fatalf("reset: %v", main.GetZoom())
	}
	d.stepZoom(0)
	if main.sets != 3 {
		t.Fatalf("a reset at 100%% set the zoom again: %d", main.sets)
	}
}

// Without settings nothing is kept nor changed; a store that cannot save
// changes no window.
func TestStepZoomNoStore(t *testing.T) {
	d := &desktop{wins: newWindowSet()}
	d.stepZoom(1)
	if d.zoomLevel() != 1 {
		t.Fatal(d.zoomLevel())
	}
	d, main, _ := zoomDesktop(t)
	d.settings = core.NewSettingsStore(strings.Repeat("x", 300) + "\x00")
	d.stepZoom(1)
	if main.sets != 0 {
		t.Fatalf("a level not kept was applied: %v", main.zoom)
	}
}

// A window that shows another level than the one kept takes it; one that
// shows it already is left alone.
func TestSyncZoom(t *testing.T) {
	d, main, _ := zoomDesktop(t)
	if err := d.settings.SetZoom(1.5); err != nil {
		t.Fatal(err)
	}
	d.syncZoom(main)
	d.syncZoom(main)
	if main.GetZoom() != 1.5 || main.sets != 1 {
		t.Fatalf("zoom %v, %d sets", main.zoom, main.sets)
	}
	// WebView2 may read back a level a little off.
	main.zoom = 1.5000001
	d.syncZoom(main)
	if main.sets != 1 {
		t.Fatal("set again for a rounding")
	}
}

// Every window takes the level kept from its options; with a tray its keys
// are Reload, Quit, the size and full screen, with a menu bar only Zoom In's
// second key off macOS.
func TestWindowKeys(t *testing.T) {
	orig := currentOS
	t.Cleanup(func() { currentOS = orig })
	for _, tc := range []struct {
		goos string
		tray bool
		want []string
	}{
		{"windows", true, []string{reloadShortcut, quitShortcut, zoomInShortcut, zoomInPlusShortcut, zoomOutShortcut, zoomResetShortcut, fullscreenShortcut}},
		{"linux", true, []string{reloadShortcut, quitShortcut, zoomInShortcut, zoomInPlusShortcut, zoomOutShortcut, zoomResetShortcut, fullscreenShortcut}},
		{"linux", false, []string{zoomInPlusShortcut}},
		{"darwin", false, nil},
	} {
		currentOS = tc.goos
		d := &desktop{trayMode: tc.tray, settings: core.NewSettingsStore(t.TempDir()), wins: newWindowSet()}
		if err := d.settings.SetZoom(0.8); err != nil {
			t.Fatal(err)
		}
		o := d.windowOptions("/", false)
		if o.Zoom != 0.8 {
			t.Errorf("%s: zoom option %v", tc.goos, o.Zoom)
		}
		if len(o.KeyBindings) != len(tc.want) {
			t.Errorf("%s tray %v: keys %v, want %v", tc.goos, tc.tray, o.KeyBindings, tc.want)
		}
		for _, k := range tc.want {
			if o.KeyBindings[k] == nil {
				t.Errorf("%s tray %v: no %s", tc.goos, tc.tray, k)
			}
		}
		// The size keys step the level kept.
		if f := o.KeyBindings[zoomInPlusShortcut]; f != nil {
			f(nil)
			if d.zoomLevel() != 0.9 {
				t.Errorf("%s: Zoom In made %v", tc.goos, d.zoomLevel())
			}
		}
		if tc.tray {
			o.KeyBindings[zoomOutShortcut](nil)
			o.KeyBindings[zoomOutShortcut](nil)
			o.KeyBindings[zoomInShortcut](nil)
			if d.zoomLevel() != 0.8 {
				t.Errorf("%s: down, down, up made %v", tc.goos, d.zoomLevel())
			}
			o.KeyBindings[zoomResetShortcut](nil)
			if d.zoomLevel() != 1 {
				t.Errorf("%s: reset made %v", tc.goos, d.zoomLevel())
			}
		}
	}
}

// The View menu has the size and full screen on the windows' keys, macOS's
// own key of full screen there, and takes the page's language.
func TestViewMenu(t *testing.T) {
	orig, origMain := currentOS, onMainThread
	t.Cleanup(func() { currentOS, onMainThread = orig, origMain })
	onMainThread = func(fn func()) { fn() }
	for goos, full := range map[string]string{"linux": "F11", "darwin": "Ctrl+Cmd+F"} {
		currentOS = goos
		token := core.NewToken()
		d := &desktop{proxy: core.NewProxy(token, "wails://localhost", nil), wins: newWindowSet()}
		m := application.NewMenu()
		d.viewMenu(m)
		for item, want := range map[*application.MenuItem][2]string{
			d.viewItem:       {"View", ""},
			d.zoomResetItem:  {"Actual Size", zoomResetShortcut},
			d.zoomInItem:     {"Zoom In", zoomInShortcut},
			d.zoomOutItem:    {"Zoom Out", zoomOutShortcut},
			d.fullscreenItem: {"Toggle Full Screen", full},
		} {
			if item == nil || item.Label() != want[0] {
				t.Fatalf("%s: item %v, want %q", goos, item, want[0])
			}
			if (want[1] != "") != (item.GetAccelerator() != "") {
				t.Errorf("%s: %s has the key %q", goos, want[0], item.GetAccelerator())
			}
		}
		d.proxy.Prefs.Restore("vi")
		d.relabelMenu()
		if d.viewItem.Label() != "Xem" || d.zoomInItem.Label() != "Phóng to" || d.fullscreenItem.Label() != "Bật/tắt toàn màn hình" {
			t.Errorf("%s: not relabelled: %q %q", goos, d.viewItem.Label(), d.zoomInItem.Label())
		}
	}
}
