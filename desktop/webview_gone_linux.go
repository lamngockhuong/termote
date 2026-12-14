//go:build linux && cgo && !gtk3 && !android && !server && !purego

package main

/*
#cgo linux pkg-config: gtk4 webkitgtk-6.0
#include <webkit/webkit.h>

void *termote_watch_webview(void *window, unsigned int id);
void termote_reload_webview(void *view);
int termote_find_webview_check(void);
*/
import "C"

import (
	"unsafe"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// watchRenderer watches window w's page (webview_gone.go): its view is found
// and its signals connected on the main thread once the GTK window exists,
// at the first load's start (before its page could end; the runtime would
// never be ready if it ended then), the runtime's readiness checking again.
// Never undone when the main window only hides: a window hidden long is the
// one whose page the OS ends first.
func watchRenderer(d *desktop, w *application.WebviewWindow) {
	r := d.renderers
	if r == nil {
		return
	}
	attach := func(*application.WindowEvent) { r.onMain(func() { r.attach(w) }) }
	w.OnWindowEvent(events.Linux.WindowLoadStarted, attach)
	w.OnWindowEvent(events.Common.WindowRuntimeReady, attach)
}

// attach connects window w's view, once; on the main thread.
func (r *rendererWatch) attach(w *application.WebviewWindow) {
	id := w.ID()
	if r.watching(id) {
		return
	}
	window := w.NativeWindow()
	if window == nil {
		return
	}
	view := C.termote_watch_webview(window, C.uint(id))
	if view == nil {
		r.notFound(id)
		return
	}
	r.watch(id, view)
}

func init() {
	reloadNativeView = func(view unsafe.Pointer) { C.termote_reload_webview(view) }
}

// termoteWebProcessTerminated is the view's web-process-terminated, on the
// main thread: the policy runs off it.
//
//export termoteWebProcessTerminated
func termoteWebProcessTerminated(id C.uint, reason C.int) {
	if r := liveRenderers.Load(); r != nil {
		go r.ended(uint(id), goneReasonOf(int(reason)))
	}
}

// termoteWebviewGone is the view's destroy, and its finalization: it is
// never used again.
//
//export termoteWebviewGone
func termoteWebviewGone(id C.uint) {
	if r := liveRenderers.Load(); r != nil {
		r.forget(uint(id))
	}
}

// findWebviewCheck runs termote_find_webview_check (the test's; a _test.go
// file cannot use cgo).
func findWebviewCheck() int { return int(C.termote_find_webview_check()) }

func goneReasonOf(reason int) core.GoneReason {
	switch reason {
	case C.WEBKIT_WEB_PROCESS_EXCEEDED_MEMORY_LIMIT:
		return core.GoneMemory
	case C.WEBKIT_WEB_PROCESS_TERMINATED_BY_API:
		return core.GoneByAPI
	}
	return core.GoneCrashed
}
