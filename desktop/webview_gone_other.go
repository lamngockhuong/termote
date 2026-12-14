//go:build !darwin && !(linux && cgo && !gtk3 && !android && !server && !purego)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// watchRenderer adds nothing on Windows (webview_gone.go): Wails reloads the
// last URL Go set when the page's process ends.
func watchRenderer(*desktop, *application.WebviewWindow) {}
