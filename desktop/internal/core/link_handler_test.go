package core

import (
	"errors"
	"testing"
)

// fakeLinkHandler is a registration held in memory.
type fakeLinkHandler struct {
	inst         bool
	path, reason string
	entry        linkHandlerEntry
	readErr      error
	writes       []string
	removes      int
	writeErr     error
}

func (f *fakeLinkHandler) installed() bool                 { return f.inst }
func (f *fakeLinkHandler) location() (string, string)      { return f.path, f.reason }
func (f *fakeLinkHandler) read() (linkHandlerEntry, error) { return f.entry, f.readErr }
func (f *fakeLinkHandler) write(p string) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.writes = append(f.writes, p)
	f.entry = linkHandlerEntry{present: true, target: p}
	return nil
}
func (f *fakeLinkHandler) remove() error {
	f.removes++
	f.entry = linkHandlerEntry{}
	return nil
}
func (f *fakeLinkHandler) samePath(a, b string) bool { return a == b }

func TestLinkHandlerState(t *testing.T) {
	f := &fakeLinkHandler{path: "/apps/Termote.AppImage"}
	h := &LinkHandler{version: "1.2.3", plat: f}
	state := func() LinkHandlerStatus { t.Helper(); return h.State() }
	if s := state(); s.State != LinkHandlerNone {
		t.Fatalf("none: %+v", s)
	}
	f.entry = linkHandlerEntry{present: true, target: "/apps/Termote.AppImage"}
	if s := state(); s.State != LinkHandlerThis {
		t.Fatalf("this: %+v", s)
	}
	// The entry is ours, but the desktop names another app's.
	f.entry.otherDefault = true
	if s := state(); s.State != LinkHandlerOther {
		t.Fatalf("other default: %+v", s)
	}
	f.entry = linkHandlerEntry{otherDefault: true}
	if s := state(); s.State != LinkHandlerOther {
		t.Fatalf("other app: %+v", s)
	}
	f.entry = linkHandlerEntry{present: true, target: "/old/Termote.AppImage"}
	if s := state(); s.State != LinkHandlerOther {
		t.Fatalf("other copy: %+v", s)
	}
	f.readErr = errors.New("unreadable")
	if s := state(); s.State != LinkHandlerNone {
		t.Fatalf("unreadable: %+v", s)
	}
	f.readErr = nil
	f.path, f.reason = "", AutostartReasonTemp
	if s := state(); s.State != LinkHandlerUnavailable || s.Reason != AutostartReasonTemp {
		t.Fatalf("temp: %+v", s)
	}
	f.inst = true
	if s := state(); s.State != LinkHandlerInstalled {
		t.Fatalf("installed: %+v", s)
	}
	// A build from source never registers, installed or not.
	h.version = DevVersion
	if s := state(); s.State != LinkHandlerUnavailable || s.Reason != AutostartReasonDev {
		t.Fatalf("dev: %+v", s)
	}
}

func TestLinkHandlerSet(t *testing.T) {
	f := &fakeLinkHandler{path: "/apps/Termote.AppImage"}
	h := &LinkHandler{version: "1.2.3", plat: f}
	if err := h.Set(true); err != nil || len(f.writes) != 1 || h.State().State != LinkHandlerThis {
		t.Fatalf("%v %v", err, f.writes)
	}
	if err := h.Set(false); err != nil || f.removes != 1 || h.State().State != LinkHandlerNone {
		t.Fatalf("%v %d", err, f.removes)
	}
	// Another copy's registration stays; none is nothing to remove.
	f.entry = linkHandlerEntry{present: true, target: "/old/Termote.AppImage"}
	if err := h.Set(false); err != nil || f.removes != 1 {
		t.Fatalf("another's: %v %d", err, f.removes)
	}
	f.entry = linkHandlerEntry{}
	if err := h.Set(false); err != nil || f.removes != 1 {
		t.Fatalf("none: %v %d", err, f.removes)
	}
	f.readErr = errors.New("unreadable")
	if err := h.Set(false); err == nil || f.removes != 1 {
		t.Fatalf("unreadable: %v", err)
	}
	f.readErr = nil
	// Refused: installed, unavailable, a build from source.
	for _, set := range []func(){
		func() { f.inst = true },
		func() { f.inst, f.path, f.reason = false, "", AutostartReasonExtracted },
		func() { f.path, f.reason, h.version = "/apps/Termote.AppImage", "", DevVersion },
	} {
		set()
		for _, on := range []bool{true, false} {
			if err := h.Set(on); !errors.Is(err, ErrLinkHandlerRefused) {
				t.Errorf("on %v: %v", on, err)
			}
		}
	}
	if len(f.writes) != 1 || f.removes != 1 {
		t.Fatalf("changed while refused: %v %d", f.writes, f.removes)
	}
}

func TestLinkCommand(t *testing.T) {
	if got := linkCommand(`C:\Ter mote\termote-desktop.exe`); got != `"C:\Ter mote\termote-desktop.exe" "%1"` {
		t.Fatal(got)
	}
	if runTarget(linkCommand(`C:\a b\t.exe`)) != `C:\a b\t.exe` {
		t.Fatal("the command does not read back")
	}
	for _, bad := range []string{"rel/path", "/a\"b", "/a\nb", "/a\u202eb"} {
		if linkPathOK(bad, unixAbs) {
			t.Errorf("%q taken", bad)
		}
	}
	if !linkPathOK("/a b/Termote.AppImage", unixAbs) {
		t.Fatal("a plain path refused")
	}
}

func TestNewLinkHandler(t *testing.T) {
	if s := NewLinkHandler(DevVersion).State(); s.State != LinkHandlerUnavailable || s.Reason != AutostartReasonDev {
		t.Fatalf("%+v", s)
	}
}
