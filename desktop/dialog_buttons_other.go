//go:build !windows

package main

import (
	"math"
	"runtime"
)

// maxButtons is how many buttons a question dialog shows: Wails keeps the
// first 4 of an NSAlert on macOS (dialogs_darwin.go), GTK shows every one.
// Tests replace it.
var maxButtons = func() int {
	if runtime.GOOS == "darwin" {
		return 4
	}
	return math.MaxInt
}
