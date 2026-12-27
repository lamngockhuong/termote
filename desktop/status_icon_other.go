//go:build !darwin

package main

// Only macOS has a status icon (useStatusIcon).
var (
	statusIcon       []byte
	setStatusTooltip = func(string) bool { return false }
	activateApp      = func() {}
)
