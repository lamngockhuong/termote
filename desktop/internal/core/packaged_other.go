//go:build !windows

package core

// Only Windows has MSIX packages.
func packageIdentity() bool { return false }
