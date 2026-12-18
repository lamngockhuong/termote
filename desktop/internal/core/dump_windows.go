package core

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// GetGuiResources' flags: the GDI and the USER objects a process holds.
const (
	grGDIObjects  = 0
	grUserObjects = 1
)

var procGetGuiResources = windows.NewLazySystemDLL("user32.dll").NewProc("GetGuiResources")

// guiObjectCounts is the process's GDI and USER object counts: a leak of
// either (10,000 each at most) stops menus and windows from opening.
func guiObjectCounts() string { return guiCountsOf(procGetGuiResources) }

// guiCountsOf reads the counts through proc; "" when it cannot be called.
func guiCountsOf(proc *windows.LazyProc) string {
	if proc.Find() != nil {
		return ""
	}
	self := uintptr(windows.CurrentProcess())
	gdi, _, _ := proc.Call(self, grGDIObjects)
	user, _, _ := proc.Call(self, grUserObjects)
	return fmt.Sprintf("gdi objects: %d\nuser objects: %d", gdi, user)
}
