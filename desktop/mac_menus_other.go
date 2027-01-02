//go:build !darwin

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// showMenuBar shows the menu bar's changes (Linux without a tray host); on
// the main thread. A test replaces it.
var showMenuBar = func(m *application.Menu) { m.Update() }

// pasteAsPlainText is macOS's alone.
var pasteAsPlainText = func() {}
