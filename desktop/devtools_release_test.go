//go:build production

package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A release build (scripts/package-desktop.sh, -tags production) links the
// Wails code without DevTools: no window can be inspected, and the "Open
// Developer Tools" item does not exist. The same tag selects Wails' no-op
// enableDevTools on macOS and Linux and turns WebView2's DevTools off on
// Windows, for every window alike.
func TestReleaseBuildHasNoDevTools(t *testing.T) {
	if application.NewOpenDevToolsMenuItem() != nil {
		t.Fatal("a production build still links Wails' DevTools")
	}
}
