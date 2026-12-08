package main

import (
	"math"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// maxButtons is how many buttons a question dialog shows: every one with a
// TaskDialog (comctl32 v6, which the app's manifest asks for); without one
// Wails falls back to a MessageBox, two at most. Tests replace it.
var maxButtons = func() int {
	if w32.TaskDialogAvailable() {
		return math.MaxInt
	}
	return 2
}
