//go:build production

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/lamngockhuong/termote/desktop/internal/core"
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

// A release build never opens remote debugging, even with the variable a
// development build reads.
func TestReleaseBuildIgnoresDevtoolsPort(t *testing.T) {
	t.Setenv(core.DevtoolsPortEnv, "9333")
	for _, arg := range core.WebView2BrowserArgs() {
		if strings.HasPrefix(arg, "--remote-debugging") {
			t.Fatalf("a production build passes %q", arg)
		}
	}
}

// A release build has no drive (drive_dev.go): with the variable a
// development build reads, no socket opens and the middleware is the app's.
func TestReleaseBuildHasNoDrive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.sock")
	t.Setenv("TERMOTE_DESKTOP_DRIVE_SOCKET", path)
	called := false
	driven(&desktop{}, func(next http.Handler) http.Handler { called = true; return next })(nil)
	if !called {
		t.Fatal("the app's middleware was not used")
	}
	if _, err := os.Lstat(path); err == nil {
		t.Fatal("a production build opened the drive's socket")
	}
}
