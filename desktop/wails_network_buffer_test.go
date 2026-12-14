package main

import (
	"strings"
	"testing"
)

// On Windows, Wails' request cancellation enables the CDP Network domain on
// the page and on every worker it attaches to. With the default buffers the
// WebView2 renderer keeps a copy of every response body, up to about 200 MB
// per page, that garbage collection never releases (wailsapp/wails#6688).
// go.mod replaces Wails v3.1.0 with a copy that sends both limits at 0 until a
// release has the fix; this reads the Wails source the build links, so it
// fails if the replace goes away before that, or a new version enables the
// domain with the defaults again.
func TestWailsKeepsNoResponseBodies(t *testing.T) {
	requireStillV310(t, "the Network.enable fix (wailsapp/wails#6688)")
	text := linkedWails(t, "request_cancellation_windows.go")
	if strings.Contains(text, `"Network.enable", params: struct{}{}`) ||
		!strings.Contains(text, `"maxTotalBufferSize": 0`) || !strings.Contains(text, `"maxResourceBufferSize": 0`) {
		t.Error("the linked Wails enables the Network domain with its default buffers: keep the replace in go.mod " +
			"(wailsapp/wails#6688) or check how this version calls Network.enable, then update this test")
	}
}
