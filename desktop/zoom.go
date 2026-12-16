package main

import (
	"log"
	"math"

	"github.com/lamngockhuong/termote/desktop/internal/core"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The interface size of the app's windows (internal/core/zoom.go): one level
// for every window, kept in settings.json and changed with the keys below,
// the View menu, or Settings > Desktop app. Full screen is a key of each
// window and is not kept.

// The keys of the interface size and of full screen. Where a window has no
// menu bar (Windows, Linux with a tray icon) they are its key bindings; with
// a menu bar (macOS, Linux without a tray host) they are the View menu's,
// and Zoom In's second key, Ctrl+Shift+= (it types "+"), stays a key binding
// off macOS. Wails needs its fork's key fixes for any of them to match on
// Windows and Linux (go.mod; wails_keys_test.go).
const (
	zoomInShortcut     = "CmdOrCtrl+="
	zoomInPlusShortcut = "CmdOrCtrl+plus"
	zoomOutShortcut    = "CmdOrCtrl+-"
	zoomResetShortcut  = "CmdOrCtrl+0"
	fullscreenShortcut = "F11"
	// macFullscreenShortcut is macOS's own key of full screen.
	macFullscreenShortcut = "Ctrl+Cmd+F"
)

// zoomWindow is what the interface size needs of a window (an
// *application.WebviewWindow in the app).
type zoomWindow interface {
	SetZoom(float64) application.Window
	GetZoom() float64
}

// zoomLevel is the level every window shows.
func (d *desktop) zoomLevel() float64 {
	if d.settings == nil {
		return 1
	}
	return d.settings.App().ZoomLevel()
}

// stepZoom moves the level one step (dir > 0 up, < 0 down, 0 back to 100%),
// keeps it and gives it to every window.
func (d *desktop) stepZoom(dir int) {
	if d.settings == nil {
		return
	}
	level, changed, err := d.settings.StepZoom(dir)
	if err != nil {
		log.Printf("cannot save the settings: %v", core.ErrKind(err))
		return
	}
	if changed {
		d.applyZoom(level)
	}
}

// applyZoom gives level to every open window (Settings > Desktop app reads
// it again on its own). A window opened meanwhile takes the level kept from
// its options.
func (d *desktop) applyZoom(level float64) {
	for _, w := range d.wins.all() {
		if z, ok := w.(zoomWindow); ok {
			z.SetZoom(level)
		}
	}
}

// syncZoom gives w the level kept when it shows another: macOS does not
// apply a new window's Zoom option, and a webview may reset its zoom when it
// navigates. Only on a difference, so a page that measured its terminal
// does not measure it again for nothing.
func (d *desktop) syncZoom(w zoomWindow) {
	level := d.zoomLevel()
	if math.Abs(w.GetZoom()-level) > 0.001 {
		w.SetZoom(level)
	}
}

// windowKeys are the key bindings of every window: where the menu lives on a
// tray icon, Reload, Quit, the interface size and full screen; with a menu
// bar its items have those keys, and off macOS Zoom In's second one stays
// here.
func (d *desktop) windowKeys() map[string]func(application.Window) {
	keys := map[string]func(application.Window){}
	if d.trayMode {
		keys[reloadShortcut] = func(w application.Window) { d.reloadWindow(w) }
		keys[quitShortcut] = func(application.Window) { d.quit() }
		keys[zoomInShortcut] = func(application.Window) { d.stepZoom(1) }
		keys[zoomOutShortcut] = func(application.Window) { d.stepZoom(-1) }
		keys[zoomResetShortcut] = func(application.Window) { d.stepZoom(0) }
		keys[fullscreenShortcut] = func(w application.Window) { w.ToggleFullscreen() }
	}
	if currentOS != "darwin" {
		keys[zoomInPlusShortcut] = func(application.Window) { d.stepZoom(1) }
	}
	return keys
}

// viewMenu adds the View menu to the menu bar: the interface size and full
// screen, on the keys of every window.
func (d *desktop) viewMenu(m *application.Menu) {
	v := m.AddSubmenu(d.tr("menu.view"))
	d.viewItem = m.FindByLabel(d.tr("menu.view"))
	d.zoomResetItem = v.Add(d.tr("menu.zoomReset")).SetAccelerator(zoomResetShortcut).OnClick(func(*application.Context) { go d.stepZoom(0) })
	d.zoomInItem = v.Add(d.tr("menu.zoomIn")).SetAccelerator(zoomInShortcut).OnClick(func(*application.Context) { go d.stepZoom(1) })
	d.zoomOutItem = v.Add(d.tr("menu.zoomOut")).SetAccelerator(zoomOutShortcut).OnClick(func(*application.Context) { go d.stepZoom(-1) })
	v.AddSeparator()
	key := fullscreenShortcut
	if currentOS == "darwin" {
		key = macFullscreenShortcut
	}
	d.fullscreenItem = v.Add(d.tr("menu.fullscreen")).SetAccelerator(key).OnClick(func(*application.Context) {
		if w := d.app.Window.Current(); w != nil {
			go w.ToggleFullscreen()
		}
	})
}
