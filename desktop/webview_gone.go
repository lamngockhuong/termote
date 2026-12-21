package main

import (
	"log"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// What a window does when the process of its page ends (a crash, out of
// memory, the OS killing it): core.RendererGone decides, this runs it.
//
//   - Linux (webview_gone_linux.go): Wails watches nothing, the window would
//     stay blank. The app finds the window's WebKitWebView, listens for
//     web-process-terminated and reloads that same view (its URL and the
//     pane in its hash kept), at most once every 30 s.
//   - macOS (webview_gone_darwin.go): WebKit's view reloads itself, with no
//     limit; the app counts, and the 4th end in 5 minutes sends the main
//     window to the app's crashed page and closes a window Go opened.
//   - Windows: Wails reloads the last URL Go set; the app adds nothing (the
//     offline page that URL may be goes on to "/" once the target is
//     reached, proxy.go).
//
// No URL is ever taken from the page or the server, nor logged.

// rendererWatch is the windows whose page's end the app watches (Linux): the
// view of each, set and cleared on the main thread only.
type rendererWatch struct {
	gone *core.RendererGone
	mu   sync.Mutex
	// views are the WebKitWebViews watched, by window ID; a view leaves
	// when it is destroyed or finalized, so none is used once freed.
	views map[uint]unsafe.Pointer
	// onMain runs f on the main thread, reloadView reloads a view there; a
	// test replaces them.
	onMain     func(f func())
	reloadView func(view unsafe.Pointer)
	// warned: a window's view was not found once, which was logged.
	warned atomic.Bool
	// onEnded, when set, runs with the window whose page ended, before
	// it reloads (the menu names no waiting agent until the page posts the
	// hidden workspaces again).
	onEnded func(id uint)
}

// liveRenderers is the watch the native callbacks report to (they carry
// only a window ID).
var liveRenderers atomic.Pointer[rendererWatch]

// reloadNativeView reloads a view watched, nil where none is
// (webview_gone_linux.go sets it).
var reloadNativeView func(view unsafe.Pointer)

func newRendererWatch() *rendererWatch {
	return &rendererWatch{gone: core.NewRendererGone(), views: map[uint]unsafe.Pointer{}, onMain: application.InvokeAsync, reloadView: reloadNativeView}
}

// watching reports whether window id's view is watched.
func (r *rendererWatch) watching(id uint) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.views[id] != nil
}

// watch keeps view as window id's.
func (r *rendererWatch) watch(id uint, view unsafe.Pointer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.views[id] = view
}

// notFound logs, once, that a window's view could not be found: the window
// runs as before, without reloading itself.
func (r *rendererWatch) notFound(id uint) {
	if r.warned.CompareAndSwap(false, true) {
		log.Printf("webview: window %d: no web view found, it will not reload when its page stops", id)
	}
}

// ended tells that the page of window id ended for reason.
func (r *rendererWatch) ended(id uint, reason core.GoneReason) {
	if r.onEnded != nil {
		r.onEnded(id)
	}
	action, wait := r.gone.Gone(id, reason, func() { r.reload(id) })
	switch action {
	case core.GoneReloaded:
		log.Printf("webview: window %d: its page stopped (%s), reloading", id, reason)
	case core.GoneScheduled:
		log.Printf("webview: window %d: its page stopped (%s), reloading in %s", id, reason, wait.Round(time.Second))
	}
}

// reload reloads window id's view on the main thread, if it is still
// there.
func (r *rendererWatch) reload(id uint) {
	r.onMain(func() {
		r.mu.Lock()
		view := r.views[id]
		r.mu.Unlock()
		if view != nil && r.reloadView != nil {
			r.reloadView(view)
		}
	})
}

// forget drops window id: its view is gone, or its window closed.
func (r *rendererWatch) forget(id uint) {
	if r == nil {
		return
	}
	r.mu.Lock()
	delete(r.views, id)
	r.mu.Unlock()
	r.gone.Forget(id)
}

// userReload tells that the user reloaded window id: a reload waiting is
// dropped.
func (r *rendererWatch) userReload(id uint) {
	if r == nil || id == 0 {
		return
	}
	r.gone.UserReload(id)
}

// rendererDied counts an end of window id's page that the webview reloaded
// itself (macOS): the 4th in 5 minutes sends the main window to the crashed
// page and closes a window Go opened.
func (d *desktop) rendererDied(id uint) {
	// WebKit reloaded the page: it posts the hidden workspaces again.
	d.pageEnded(id)
	if d.renderers == nil || !d.renderers.gone.Died(id) {
		return
	}
	log.Printf("webview: window %d: its page stopped %d times within %s, not reloading it again", id, core.MaxDeaths, core.DeathWindow)
	if d.wins.isMain(id) {
		crashMain(d)
		return
	}
	if w := d.wins.secondary(id); w != nil {
		w.Close()
	}
}

// crashedPage is the app's page that says the window's page kept stopping.
const crashedPage = "/desktop/crashed"

// crashMain sends the main window to the crashed page, which replaces the
// startup page (replaceMain); a test replaces it.
var crashMain = func(d *desktop) {
	d.replaceMain(func() {
		if w := d.mainWebview(); w != nil {
			w.SetURL(crashedPage)
		}
	})
}
