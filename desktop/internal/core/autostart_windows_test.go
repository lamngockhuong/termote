//go:build windows

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

// windowsAutostartHarness writes under a key of the test's own in
// HKEY_CURRENT_USER, never the user's Run key.
func windowsAutostartHarness(t *testing.T) (*windowsAutostart, string) {
	t.Helper()
	base := `Software\TermoteTest-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	t.Cleanup(func() {
		registry.DeleteKey(registry.CURRENT_USER, base+`\Approved`)
		registry.DeleteKey(registry.CURRENT_USER, base+`\Run`)
		registry.DeleteKey(registry.CURRENT_USER, base)
	})
	exe := filepath.Join(t.TempDir(), "Ter mote", "termote-desktop.exe")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("x"), 0o755)
	return &windowsAutostart{
		version:     "1.2.3",
		exe:         func() (string, error) { return exe, nil },
		tmp:         func() string { return `Z:\nonexistent-tmp` },
		packaged:    func() bool { return false },
		runKey:      base + `\Run`,
		approvedKey: base + `\Approved`,
	}, exe
}

func TestWindowsAutostartLocation(t *testing.T) {
	w, exe := windowsAutostartHarness(t)
	if p, why := w.location(); p != exe || why != "" {
		t.Fatalf("%q %q", p, why)
	}
	w.tmp = func() string { return filepath.Dir(filepath.Dir(filepath.Dir(exe))) }
	if _, why := w.location(); why != AutostartReasonTemp {
		t.Fatalf("temp: %q", why)
	}
	w.packaged = func() bool { return true }
	if _, why := w.location(); why != AutostartReasonStore {
		t.Fatalf("store: %q", why)
	}
	w.version = DevVersion
	if _, why := w.location(); why != AutostartReasonDev {
		t.Fatalf("dev: %q", why)
	}
	w.version, w.packaged = "1.2.3", func() bool { return false }
	w.exe = func() (string, error) { return "", errors.New("no") }
	if _, why := w.location(); why != AutostartReasonExtracted {
		t.Fatalf("no exe: %q", why)
	}
}

func TestWindowsAutostartRun(t *testing.T) {
	w, exe := windowsAutostartHarness(t)
	a := &Autostart{plat: w}
	if s := a.State(); s.State != AutostartOff {
		t.Fatalf("before: %+v", s)
	}
	// Removing what is not there is no error, key or value.
	if err := w.remove(); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(true); err != nil {
		t.Fatal(err)
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, w.runKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := k.GetStringValue(autostartValue)
	k.Close()
	if err != nil || v != `"`+exe+`" --autostart` {
		t.Fatalf("Run value %q %v", v, err)
	}
	if s := a.State(); s.State != AutostartOn {
		t.Fatalf("on: %+v", s)
	}
	// Task Manager turns it off, then on again.
	ak, _, err := registry.CreateKey(registry.CURRENT_USER, w.approvedKey, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	ak.SetBinaryValue(autostartValue, []byte{0x03, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	if s := a.State(); s.State != AutostartDisabledBySystem {
		t.Fatalf("disabled: %+v", s)
	}
	if err := a.Set(true); !errors.Is(err, ErrAutostartRefused) {
		t.Fatalf("on again: %v", err)
	}
	ak.SetBinaryValue(autostartValue, []byte{0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	ak.Close()
	if s := a.State(); s.State != AutostartOn {
		t.Fatalf("enabled again: %+v", s)
	}
	// Another case of the same path is the same file.
	if !w.samePath(exe, filepath.Join(filepath.Dir(exe), "TERMOTE-DESKTOP.EXE")) || w.oldPath(exe) != exe+".old" || w.unverified() {
		t.Fatal("helpers")
	}
	// The exe moved: the registration of the old path follows it.
	k, _, _ = registry.CreateKey(registry.CURRENT_USER, w.runKey, registry.SET_VALUE)
	k.SetStringValue(autostartValue, `"C:\gone\termote-desktop.exe" --autostart`)
	k.Close()
	if !a.Repair() {
		t.Fatal("not repaired")
	}
	if e, _ := w.read(); !w.samePath(e.target, exe) {
		t.Fatalf("repaired to %q", e.target)
	}
	if err := a.Set(false); err != nil {
		t.Fatal(err)
	}
	if e, _ := w.read(); e.present {
		t.Fatal("not removed")
	}
	if err := w.write(`C:\a"b.exe`); err == nil {
		t.Fatal("wrote a quote")
	}
}
