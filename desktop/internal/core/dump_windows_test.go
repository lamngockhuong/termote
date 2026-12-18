package core

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// The counts are read from the process itself; a missing function gives none.
func TestGuiObjectCounts(t *testing.T) {
	if got := guiObjectCounts(); !strings.HasPrefix(got, "gdi objects: ") || !strings.Contains(got, "\nuser objects: ") {
		t.Fatalf("%q", got)
	}
	if got := guiCountsOf(windows.NewLazySystemDLL("user32.dll").NewProc("NoSuchProcTermote")); got != "" {
		t.Fatalf("%q", got)
	}
}
