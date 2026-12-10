//go:build windows

package core

import (
	"testing"

	"golang.org/x/sys/windows"
)

// A test process has no package identity; a missing proc or DLL is no
// package either.
func TestPackagedWindowsUnpackaged(t *testing.T) {
	if packageIdentity() {
		t.Fatal("the test process reported a package")
	}
	if hasPackageIdentity(windows.NewLazySystemDLL("kernel32.dll").NewProc("NoSuchProcTermote")) {
		t.Fatal("a missing proc reported a package")
	}
	if hasPackageIdentity(windows.NewLazySystemDLL("no-such-termote.dll").NewProc("GetCurrentPackageFullName")) {
		t.Fatal("a missing DLL reported a package")
	}
}
