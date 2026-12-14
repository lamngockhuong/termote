//go:build linux && cgo && !gtk3 && !android && !server && !purego

package main

import (
	"runtime"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// The walk finds the web view where Wails puts it (window > box > view),
// and gives up past its depth.
func TestFindWebviewInGTK(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	switch findWebviewCheck() {
	case -1:
		t.Skip("no display for GTK")
	case 0:
		t.Fatal("the web view was not found where Wails puts it, or found past the walk's depth")
	}
}

func TestGoneReason(t *testing.T) {
	for in, want := range map[int]core.GoneReason{0: core.GoneCrashed, 1: core.GoneMemory, 2: core.GoneByAPI, 7: core.GoneCrashed} {
		if got := goneReasonOf(in); got != want {
			t.Errorf("%d: %v", in, got)
		}
	}
}
