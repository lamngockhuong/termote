//go:build !windows

package core

// guiObjectCounts: only Windows counts a process's GUI objects.
func guiObjectCounts() string { return "" }
