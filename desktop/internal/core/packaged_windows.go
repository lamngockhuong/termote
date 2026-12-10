//go:build windows

package core

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// appmodelErrorNoPackage is GetCurrentPackageFullName's answer for a
// process without package identity.
const appmodelErrorNoPackage = 15700

var procGetCurrentPackageFullName = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackageFullName")

func packageIdentity() bool { return hasPackageIdentity(procGetCurrentPackageFullName) }

// hasPackageIdentity is true only when proc names this process's package:
// false for no package, a missing proc or any other error.
func hasPackageIdentity(proc *windows.LazyProc) bool {
	if proc.Find() != nil {
		return false
	}
	var n uint32
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&n)), 0)
	if r == appmodelErrorNoPackage || r != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || n == 0 || n > 1024 {
		return false
	}
	buf := make([]uint16, n)
	r, _, _ = proc.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
	return r == 0 && windows.UTF16ToString(buf) != ""
}
