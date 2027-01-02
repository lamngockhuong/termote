//go:build linux

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// linuxAutostartHarness is a release AppImage (linuxHarness) whose user's
// config dir is a temporary one, outside a temporary folder of its own.
func linuxAutostartHarness(t *testing.T) (*linuxAutostart, map[string]string, string, string) {
	t.Helper()
	swap, env, appimage := linuxHarness(t)
	cfg := t.TempDir()
	env["XDG_CONFIG_HOME"] = cfg
	l := &linuxAutostart{
		swap:    swap,
		version: "1.2.3",
		getenv:  func(k string) string { return env[k] },
		home:    func() (string, error) { return "/nonexistent-home", nil },
		tmp:     func() string { return "/nonexistent-tmp" },
	}
	return l, env, appimage, filepath.Join(cfg, "autostart", desktopEntryName)
}

// appLocation finds the app as self-update does, without its writable check.
func TestLinuxAppLocation(t *testing.T) {
	l, env, appimage := linuxHarness(t)
	if p, err := l.appLocation(); err != nil || p != appimage {
		t.Fatalf("%s %v", p, err)
	}
	l.selfExe = func() (string, error) { return packagedExe, nil }
	if p, err := l.appLocation(); !errors.Is(err, errPackaged) || p != packagedExe {
		t.Fatalf("package: %s %v", p, err)
	}
	l, env, _ = linuxHarness(t)
	env["APPDIR"] = filepath.Join(filepath.Dir(appimage), "squashfs-root")
	if _, err := l.appLocation(); err == nil {
		t.Fatal("extracted: located")
	}
}

func TestLinuxAutostartLocation(t *testing.T) {
	l, env, appimage, _ := linuxAutostartHarness(t)
	if p, why := l.location(); p != appimage || why != "" {
		t.Fatalf("AppImage: %q %q", p, why)
	}
	// An AppImage in a read-only folder registers (self-update would not).
	os.Chmod(filepath.Dir(appimage), 0o555)
	t.Cleanup(func() { os.Chmod(filepath.Dir(appimage), 0o755) })
	if p, why := l.location(); p != appimage || why != "" {
		t.Fatalf("read-only folder: %q %q", p, why)
	}
	os.Chmod(filepath.Dir(appimage), 0o755)
	l.tmp = func() string { return filepath.Dir(filepath.Dir(appimage)) }
	if _, why := l.location(); why != AutostartReasonTemp {
		t.Fatalf("temp: %q", why)
	}
	l.tmp = func() string { return "/nonexistent-tmp" }
	l.version = DevVersion
	if _, why := l.location(); why != AutostartReasonDev {
		t.Fatalf("dev: %q", why)
	}
	l.version = "1.2.3"
	// Extracted (--appimage-extract-and-run), or the variables of another
	// AppImage inherited.
	env["APPDIR"] = filepath.Join(filepath.Dir(appimage), "squashfs-root")
	if _, why := l.location(); why != AutostartReasonExtracted {
		t.Fatalf("extracted: %q", why)
	}
	l.swap.selfExe = func() (string, error) { return packagedExe, nil }
	if p, why := l.location(); p != packagedExe || why != "" {
		t.Fatalf("package: %q %q", p, why)
	}
}

func TestLinuxAutostartFile(t *testing.T) {
	l, env, appimage, file := linuxAutostartHarness(t)
	a := &Autostart{plat: l}
	if s := a.State(); s.State != AutostartOff {
		t.Fatalf("before: %+v", s)
	}
	if err := a.Set(true); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(file)
	if err != nil || st.Mode().Perm() != 0o644 {
		t.Fatalf("file: %v %v", st, err)
	}
	if s := a.State(); s.State != AutostartOn {
		t.Fatalf("on: %+v", s)
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), `Exec="`+appimage+`" --autostart`) {
		t.Fatalf("content:\n%s", data)
	}
	// The desktop's tool turns it off: read, never turned on again.
	os.WriteFile(file, append(data, []byte("Hidden=true\n")...), 0o644)
	if s := a.State(); s.State != AutostartDisabledBySystem {
		t.Fatalf("hidden: %+v", s)
	}
	if err := a.Set(true); !errors.Is(err, ErrAutostartRefused) {
		t.Fatalf("on again: %v", err)
	}
	if err := a.Set(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("not removed")
	}
	// Without XDG_CONFIG_HOME: ~/.config.
	home := t.TempDir()
	delete(env, "XDG_CONFIG_HOME")
	env["XDG_CONFIG_HOME"] = "relative/ignored"
	l.home = func() (string, error) { return home, nil }
	if err := a.Set(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "autostart", desktopEntryName)); err != nil {
		t.Fatal(err)
	}
	// No home: nothing read or written.
	l.home = func() (string, error) { return "", errors.New("no home") }
	if s := a.State(); s.State != AutostartOff {
		t.Fatalf("no home: %+v", s)
	}
	if err := a.Set(true); err == nil {
		t.Fatal("written without a home")
	}
	if err := l.remove(); err == nil {
		t.Fatal("removed without a home")
	}
	if err := l.write(appimage); err == nil {
		t.Fatal("wrote without a home")
	}
	// An unreadable file (a directory in its place).
	l.home = func() (string, error) { return home, nil }
	f := filepath.Join(home, ".config", "autostart", desktopEntryName)
	os.Remove(f)
	os.Mkdir(f, 0o700)
	if _, err := l.read(); err == nil {
		t.Fatal("read a directory")
	}
	// A path no file may name.
	if err := l.write("/a\nb"); err == nil {
		t.Fatal("wrote a newline")
	}
	// A config dir that cannot be made.
	env["XDG_CONFIG_HOME"] = filepath.Join(appimage, "not-a-dir")
	if err := l.write(appimage); err == nil {
		t.Fatal("wrote under a file")
	}
	if l.unverified() || l.oldPath("/a") != "/a.old" || !l.samePath("/a", "/a") || l.samePath("/a", "/A") {
		t.Fatal("helpers")
	}
	if OpenStartupSettings() == nil {
		t.Fatal("opened startup settings on Linux")
	}
}

// An AppImage moved: the registration of the old path, now gone, follows
// the copy that runs; another copy's that still exists stays.
func TestLinuxAutostartRepair(t *testing.T) {
	l, _, appimage, file := linuxAutostartHarness(t)
	a := &Autostart{plat: l}
	other := filepath.Join(t.TempDir(), "Other.AppImage")
	os.WriteFile(other, []byte("x"), 0o755)
	if err := l.write(other); err != nil {
		t.Fatal(err)
	}
	if a.Repair() {
		t.Fatal("took another copy's registration")
	}
	os.Remove(other)
	if !a.Repair() {
		t.Fatal("left a registration of a file gone")
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), `"`+appimage+`"`) {
		t.Fatalf("repaired:\n%s", data)
	}
	_ = newAutostartPlatform("1.0.0").(*linuxAutostart)
	if NewAutostart(DevVersion).State().State != AutostartUnavailable {
		t.Fatal("a build from source is offered")
	}
}

// A file an older version wrote, its comment in English only, is still this
// app's: on, left as it is while the file it runs is there, written again once
// that file is gone, and removed.
func TestLinuxAutostartOldFile(t *testing.T) {
	l, _, appimage, file := linuxAutostartHarness(t)
	a := &Autostart{plat: l}
	old := func(path string) string {
		return "[Desktop Entry]\nType=Application\nName=Termote\nComment=Open Termote hidden when you log in\n" +
			"Exec=\"" + path + "\" --autostart\nTryExec=" + path + "\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
	}
	put := func(data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(old(appimage))
	if s := a.State(); s.State != AutostartOn {
		t.Fatalf("state: %+v", s)
	}
	if a.Repair() || a.Set(true) != nil {
		t.Fatal("a registration that works was changed or refused")
	}
	if data, _ := os.ReadFile(file); string(data) != old(appimage) {
		t.Fatalf("written again:\n%s", data)
	}
	if err := a.Set(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("not removed")
	}
	put(old(filepath.Join(filepath.Dir(appimage), "Gone.AppImage")))
	if !a.Repair() {
		t.Fatal("left a registration of a file gone")
	}
	want := must(desktopEntry(appimage))
	if data, _ := os.ReadFile(file); string(data) != string(want) {
		t.Fatalf("repaired:\n%s", data)
	}
}
