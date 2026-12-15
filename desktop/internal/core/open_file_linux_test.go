//go:build linux

package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

// openerRig points the Linux opener at bus (nil: no session bus) and at
// fallback openers in dirs.
func openerRig(t *testing.T, bus *fakeBus, dirs ...string) {
	t.Helper()
	savedBus, savedDirs := openerBus, openerDirs
	openerBus = func() (busConn, error) {
		if bus == nil {
			return nil, errors.New("no session bus")
		}
		return bus, nil
	}
	openerDirs = dirs
	t.Cleanup(func() { openerBus, openerDirs = savedBus, savedDirs })
}

// fakeTools is a directory with gio and xdg-open, as the fallbacks look
// for them.
func fakeTools(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		writeFile(t, filepath.Join(dir, n), "#!/bin/sh\n", 0o755)
	}
	return dir
}

var errNoPortal = dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}

// The portal opens the file through a descriptor of the item itself, and
// shows an item with OpenDirectory; nothing else runs.
func TestLinuxOpenThroughPortal(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	writeFile(t, file, "plain text", 0o644)
	var got []any
	bus := &fakeBus{answer: func(dest string, path dbus.ObjectPath, method string, args []any) *dbus.Call {
		got = args
		return reply(dbus.ObjectPath("/org/freedesktop/portal/desktop/request/1"))
	}}
	openerRig(t, bus)
	runs := recordOpeners(t, nil)
	if err := systemOpen(context.Background(), itemOf(t, file), false, false); err != nil {
		t.Fatal(err)
	}
	if err := systemOpen(context.Background(), itemOf(t, dir), true, false); err != nil {
		t.Fatal(err)
	}
	want := []string{
		portalDest + " " + string(portalPath) + " " + portalOpenURI + ".OpenFile",
		portalDest + " " + string(portalPath) + " " + portalOpenURI + ".OpenDirectory",
	}
	if log := bus.log(); !slices.Equal(log, want) || len(*runs) != 0 {
		t.Fatalf("%v %v", log, *runs)
	}
	if len(got) != 3 || got[0] != "" {
		t.Fatalf("args %v", got)
	}
	if _, ok := got[1].(dbus.UnixFD); !ok {
		t.Fatalf("no descriptor: %T", got[1])
	}
	if bus.closed != 2 {
		t.Fatalf("closed %d", bus.closed)
	}
}

// A file that is a program, a script or a launcher by its content asks
// first, whatever its name; once the user confirmed (run), or to show it,
// it goes to the portal. A folder is never read.
func TestLinuxOpenAsksForRunnableContent(t *testing.T) {
	dir := t.TempDir()
	bus := &fakeBus{answer: func(string, dbus.ObjectPath, string, []any) *dbus.Call { return reply(dbus.ObjectPath("/r")) }}
	openerRig(t, bus)
	recordOpeners(t, nil)
	for name, data := range map[string]string{
		"a.txt": "\x7fELF\x02\x01", "b.png": "#!/bin/sh\nrm -rf ~\n", "c.md": "# note\n[Desktop Entry]\nExec=x\n",
	} {
		file := filepath.Join(dir, name)
		writeFile(t, file, data, 0o644)
		var runs *openRuns
		if err := systemOpen(context.Background(), itemOf(t, file), false, false); !errors.As(err, &runs) || runs.Why != "content" {
			t.Fatalf("%s: %v", name, err)
		}
		if err := systemOpen(context.Background(), itemOf(t, file), false, true); err != nil {
			t.Fatalf("%s with run: %v", name, err)
		}
		if err := systemOpen(context.Background(), itemOf(t, file), true, false); err != nil {
			t.Fatalf("%s shown: %v", name, err)
		}
	}
	if len(bus.log()) != 6 {
		t.Fatalf("calls %v", bus.log())
	}
	empty := filepath.Join(dir, "empty.txt")
	writeFile(t, empty, "", 0o644)
	if err := systemOpen(context.Background(), itemOf(t, empty), false, false); err != nil {
		t.Fatal(err)
	}
}

// Without the portal (no bus, no service, no OpenDirectory) the file opens
// with gio, else xdg-open, from the fixed directories only; an item is
// shown with the file manager's ShowItems, else its folder opens.
func TestLinuxOpenFallbacks(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "my notes #1.txt")
	writeFile(t, file, "text", 0o644)
	item := itemOf(t, file)

	openerRig(t, nil, filepath.Join(dir, "none"), fakeTools(t, "gio", "xdg-open"))
	runs := recordOpeners(t, nil)
	if err := systemOpen(context.Background(), item, false, false); err != nil {
		t.Fatal(err)
	}
	if got := (*runs)[0]; got[0] != "/" || !strings.HasSuffix(got[1], "/gio") || got[2] != "open" || got[3] != file || len(got) != 4 {
		t.Fatalf("gio: %v", got)
	}

	xdg := fakeTools(t, "xdg-open")
	if err := os.Mkdir(filepath.Join(xdg, "gio"), 0o755); err != nil {
		t.Fatal(err)
	}
	openerRig(t, &fakeBus{answer: func(string, dbus.ObjectPath, string, []any) *dbus.Call { return failed(errNoPortal) }}, xdg)
	if err := systemOpen(context.Background(), item, false, false); err != nil {
		t.Fatal(err)
	}
	if got := (*runs)[1]; !strings.HasSuffix(got[1], "/xdg-open") || got[2] != file || len(got) != 3 {
		t.Fatalf("xdg-open: %v", got)
	}

	var shown []any
	bus := &fakeBus{answer: func(dest string, path dbus.ObjectPath, method string, args []any) *dbus.Call {
		if method == fileManagerShowIt {
			shown = args
			return reply()
		}
		return failed(dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownMethod"})
	}}
	openerRig(t, bus, xdg)
	if err := systemOpen(context.Background(), item, true, false); err != nil {
		t.Fatal(err)
	}
	if uris, _ := shown[0].([]string); len(uris) != 1 || uris[0] != "file://"+strings.ReplaceAll(strings.ReplaceAll(file, " ", "%20"), "#", "%23") || shown[1] != "" {
		t.Fatalf("ShowItems %v", shown)
	}
	if len(*runs) != 2 {
		t.Fatalf("ran %v", *runs)
	}

	openerRig(t, &fakeBus{answer: func(string, dbus.ObjectPath, string, []any) *dbus.Call { return failed(errNoPortal) }}, xdg)
	if err := systemOpen(context.Background(), item, true, false); err != nil {
		t.Fatal(err)
	}
	if got := (*runs)[2]; got[2] != dir {
		t.Fatalf("folder: %v", got)
	}
	openerRig(t, nil, xdg)
	if err := systemOpen(context.Background(), item, true, false); err != nil || (*runs)[3][2] != dir {
		t.Fatalf("no bus, shown: %v %v", err, *runs)
	}

	openerRig(t, nil, filepath.Join(dir, "none"))
	if err := systemOpen(context.Background(), item, false, false); !errors.Is(err, errOpenUnsupported) {
		t.Fatalf("no opener: %v", err)
	}
}

// A portal that refused is the answer: nothing opens past it, nor after a
// timeout, which may have opened it.
func TestLinuxOpenPortalRefusal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.txt")
	writeFile(t, file, "text", 0o644)
	for _, err := range []error{
		dbus.Error{Name: "org.freedesktop.portal.Error.NotAllowed"},
		context.DeadlineExceeded,
	} {
		openerRig(t, &fakeBus{answer: func(string, dbus.ObjectPath, string, []any) *dbus.Call { return failed(err) }}, fakeTools(t, "gio"))
		runs := recordOpeners(t, nil)
		if got := systemOpen(context.Background(), itemOf(t, file), false, false); got == nil || len(*runs) != 0 {
			t.Fatalf("%v: %v %v", err, got, *runs)
		}
	}
}

// A path swapped for another item after the descriptor was checked, before
// a fallback opens it by its path, is not opened.
func TestLinuxOpenFallbackRechecks(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	writeFile(t, file, "text", 0o644)
	item := itemOf(t, file)
	bus := &fakeBus{answer: func(string, dbus.ObjectPath, string, []any) *dbus.Call {
		other := filepath.Join(dir, "b.txt")
		writeFile(t, other, "other", 0o644)
		if err := os.Rename(other, file); err != nil {
			t.Error(err)
		}
		return failed(errNoPortal)
	}}
	openerRig(t, bus, fakeTools(t, "gio"))
	runs := recordOpeners(t, nil)
	if err := systemOpen(context.Background(), item, false, false); err != errOpenChanged || len(*runs) != 0 {
		t.Fatalf("%v %v", err, *runs)
	}
	if err := systemOpen(context.Background(), item, false, false); err != errOpenChanged {
		t.Fatalf("gone item: %v", err)
	}
}

// portalMissing: no bus, no service or method; not a refusal or a timeout.
func TestPortalMissing(t *testing.T) {
	for _, err := range []error{
		errors.Join(errNoBus, errors.New("x")),
		errNoPortal,
		dbus.Error{Name: "org.freedesktop.DBus.Error.NameHasNoOwner"},
		dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownObject"},
		dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownInterface"},
	} {
		if !portalMissing(err) {
			t.Fatalf("%v not missing", err)
		}
	}
	for _, err := range []error{nil, context.DeadlineExceeded, dbus.Error{Name: "org.freedesktop.DBus.Error.AccessDenied"}} {
		if portalMissing(err) {
			t.Fatalf("%v missing", err)
		}
	}
}
