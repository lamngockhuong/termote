//go:build !windows

package core

// syncUninstallEntry: only the Windows installer writes an uninstall entry.
func syncUninstallEntry(string) {}
