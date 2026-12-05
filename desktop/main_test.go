package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWindowPermissions(t *testing.T) {
	p := windowPermissions()
	for _, k := range []application.PermissionType{
		application.PermissionMicrophone, application.PermissionCamera, application.PermissionGeolocation,
	} {
		if p[k] != application.PermissionDeny {
			t.Errorf("kind %d: %d, want denied", k, p[k])
		}
	}
	for _, k := range []application.PermissionType{application.PermissionClipboardRead, application.PermissionNotifications} {
		if p[k] != application.PermissionAllow {
			t.Errorf("kind %d: %d, want allowed", k, p[k])
		}
	}
}

// The menu is rebuilt on the main thread: refresh calls updateMenu from a
// goroutine, and Wails' Menu.Update touches GTK on the caller's.
func TestUpdateMenuOnMainThread(t *testing.T) {
	orig := onMainThread
	t.Cleanup(func() { onMainThread = orig })
	var calls int
	onMainThread = func(fn func()) {
		calls++
		// Not run: there is no application here, and what matters is that
		// the update goes through the main thread's dispatch.
	}
	d := &desktop{}
	d.updateMenu()
	if calls != 1 {
		t.Fatalf("updateMenu dispatched %d times to the main thread, want 1", calls)
	}
}

func TestJSString(t *testing.T) {
	in := "a\"</script>"
	got := jsString(in)
	var back string
	if strings.Contains(got, "</") || json.Unmarshal([]byte(got), &back) != nil || back != in {
		t.Fatal(got)
	}
}

func TestOSThreadRunsInOrderOnOneThread(t *testing.T) {
	th := newOSThread()
	var got []int
	for i := range 3 {
		if err := th.run(func() error { got = append(got, i); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprint(got) != "[0 1 2]" {
		t.Errorf("calls ran as %v", got)
	}
	want := errors.New("no toast")
	if err := th.run(func() error { return want }); err != want {
		t.Errorf("error %v, want %v", err, want)
	}
	if err := th.run(func() error { panic("boom") }); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("panic gave %v", err)
	}
	if err := th.run(func() error { return nil }); err != nil {
		t.Errorf("after a panic: %v", err)
	}
}

// The menu goes on a tray icon on Windows, on Linux only when a tray host
// runs, and never on macOS, whose menu bar is the system's.
func TestUseTray(t *testing.T) {
	for _, c := range []struct {
		goos string
		host bool
		want bool
	}{
		{"windows", false, true},
		{"linux", true, true},
		{"linux", false, false},
		{"darwin", true, false},
	} {
		asked := false
		got := useTray(c.goos, func() bool { asked = true; return c.host })
		if got != c.want {
			t.Errorf("%s, host %v: %v, want %v", c.goos, c.host, got, c.want)
		}
		if asked != (c.goos == "linux") {
			t.Errorf("%s: asked for a tray host %v", c.goos, asked)
		}
	}
}

// Reload and Quit leave Ctrl+R and Ctrl+Q to the terminal.
func TestShortcutsTakeShift(t *testing.T) {
	for _, k := range []string{reloadShortcut, quitShortcut} {
		if !strings.Contains(k, "Shift+") {
			t.Errorf("%s: want Shift, Ctrl+R and Ctrl+Q are the terminal's", k)
		}
	}
}

// Only a release build's stamp names a version; any other build is dev.
func TestVersionOf(t *testing.T) {
	for stamp, want := range map[string]string{
		"":                                    "dev",
		"termote-desktop-version=2.40.0":      "2.40.0",
		"termote-desktop-version=2.41.0-rc.1": "2.41.0-rc.1",
		"termote-desktop-version=":            "dev",
		"2.40.0":                              "dev",
	} {
		if got := versionOf(stamp); got != want {
			t.Errorf("versionOf(%q) = %q, want %q", stamp, got, want)
		}
	}
	if appVersion != "dev" {
		t.Fatalf("a test build is %q", appVersion)
	}
}
