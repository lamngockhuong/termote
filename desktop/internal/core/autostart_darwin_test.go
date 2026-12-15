//go:build darwin

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func darwinAutostartHarness(t *testing.T) (*darwinAutostart, string, string) {
	t.Helper()
	home := t.TempDir()
	exe := filepath.Join(home, "Applications", "Termote.app", "Contents", "MacOS", "termote-desktop")
	return &darwinAutostart{
		version: "1.2.3",
		exe:     func() (string, error) { return exe, nil },
		home:    func() (string, error) { return home, nil },
		tmp:     func() string { return "/nonexistent-tmp" },
	}, exe, filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist")
}

func TestDarwinAutostartLocation(t *testing.T) {
	d, exe, _ := darwinAutostartHarness(t)
	if p, why := d.location(); p != exe || why != "" {
		t.Fatalf("%q %q", p, why)
	}
	for path, want := range map[string]string{
		"/Volumes/Termote/Termote.app/Contents/MacOS/termote-desktop":                            AutostartReasonDMG,
		"/private/var/folders/x/AppTranslocation/y/d/Termote.app/Contents/MacOS/termote-desktop": AutostartReasonTranslocated,
		"/usr/local/bin/termote-desktop":                                                         AutostartReasonTranslocated,
	} {
		d.exe = func() (string, error) { return path, nil }
		if _, why := d.location(); why != want {
			t.Errorf("%s: %q", path, why)
		}
	}
	d.exe = func() (string, error) { return exe, nil }
	d.tmp = func() string { return filepath.Dir(filepath.Dir(exe)) + "/../.." }
	if _, why := d.location(); why != AutostartReasonTemp {
		t.Fatalf("temp: %q", why)
	}
	d.version = DevVersion
	if _, why := d.location(); why != AutostartReasonDev {
		t.Fatalf("dev: %q", why)
	}
	d.version = "1.2.3"
	d.exe = func() (string, error) { return "", errors.New("no") }
	if _, why := d.location(); why != AutostartReasonTranslocated {
		t.Fatalf("no exe: %q", why)
	}
}

func TestDarwinAutostartAgent(t *testing.T) {
	d, exe, file := darwinAutostartHarness(t)
	a := &Autostart{plat: d}
	if s := a.State(); s.State != AutostartOff {
		t.Fatalf("before: %+v", s)
	}
	if err := a.Set(true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), "<string>"+exe+"</string>") {
		t.Fatalf("agent %v:\n%s", err, data)
	}
	// Login Items cannot be read: a registration is unverified.
	if s := a.State(); s.State != AutostartUnverified || !s.On() {
		t.Fatalf("on: %+v", s)
	}
	old := d.oldPath(exe)
	if old != filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(exe)))+".old", "Contents", "MacOS", "termote-desktop") {
		t.Fatalf("old: %s", old)
	}
	if d.oldPath("/x/y") != "/x/y.old" {
		t.Fatal("old of a path outside a bundle")
	}
	if err := d.write(old); err != nil {
		t.Fatal(err)
	}
	if !a.Repair() {
		t.Fatal("left self-update's .old")
	}
	if e, _ := d.read(); e.target != exe {
		t.Fatalf("repaired to %q", e.target)
	}
	if err := a.Set(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("not removed")
	}
	d.home = func() (string, error) { return "", errors.New("no") }
	if _, err := d.read(); err == nil || d.write(exe) == nil || d.remove() == nil {
		t.Fatal("worked without a home")
	}
	if OpenStartupSettings() == nil {
		t.Fatal("opened startup settings on macOS")
	}
}
