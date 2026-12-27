//go:build production || !(darwin || (linux && cgo && !gtk3 && !android && !server && !purego))

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// driven: a release build has no drive, whatever the environment says
// (drive_dev.go); on Windows a development build has WebView2's remote
// debugging port instead.
func driven(_ *desktop, middleware application.Middleware) application.Middleware { return middleware }
