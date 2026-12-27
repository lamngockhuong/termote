//go:build !production && windows

package core

import "errors"

// checkDriveDir: Windows has WebView2's remote debugging instead
// (devtools_port_dev.go).
func checkDriveDir(string) error { return errors.New("the drive is for macOS and Linux") }
