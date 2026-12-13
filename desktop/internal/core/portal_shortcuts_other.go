//go:build !linux

package core

// GlobalShortcutsPortal is Linux's alone: elsewhere the app grabs its keys
// itself (ShortcutModeFor never asks).
func GlobalShortcutsPortal() bool { return false }
