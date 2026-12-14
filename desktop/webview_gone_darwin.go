//go:build darwin

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// watchRenderer counts the ends of window w's page (webview_gone.go):
// WebKit's view has reloaded it already when the event comes.
func watchRenderer(d *desktop, w *application.WebviewWindow) {
	if d.renderers == nil {
		return
	}
	w.OnWindowEvent(events.Mac.WebViewWebContentProcessDidTerminate, func(*application.WindowEvent) { d.rendererDied(w.ID()) })
}
