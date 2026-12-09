//go:build windows

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSelfSwapWindowsLocate(t *testing.T) {
	dir := t.TempDir()
	w := &windowsSwap{goarch: "amd64", sac: func() bool { return false }}
	exe := filepath.Join(dir, exeName)
	if cur, err := w.locate(exe); err != nil || cur != exe {
		t.Fatalf("%s %v", cur, err)
	}
	if cur, err := w.locate(filepath.Join(dir, "TERMOTE-DESKTOP.EXE")); err != nil || cur == "" {
		t.Fatalf("case: %v", err)
	}
	if _, err := w.locate(filepath.Join(dir, "termote-desktop (1).exe")); err == nil || !strings.Contains(err.Error(), "lose its data") {
		t.Fatalf("renamed: %v", err)
	}
	if _, err := w.locate(filepath.Join(dir, "missing", exeName)); err == nil || !strings.Contains(err.Error(), "cannot write") {
		t.Fatalf("not writable: %v", err)
	}
	w.sac = func() bool { return true }
	if _, err := w.locate(exe); err == nil || !strings.Contains(err.Error(), "Smart App Control") {
		t.Fatalf("SAC: %v", err)
	}
	_ = smartAppControlOn() // reads the registry without failing
}

func TestSelfSwapWindowsPrepare(t *testing.T) {
	dir := t.TempDir()
	w := &windowsSwap{goarch: "arm64"}
	pkg := filepath.Join(dir, "p.zip")
	writeZip(t, pkg, map[string]string{
		"termote-desktop-2.40.0-windows-arm64/termote-desktop.exe": "exe",
		"termote-desktop-2.40.0-windows-arm64/LICENSE":             "l",
	})
	tmp := t.TempDir()
	p, err := w.prepare(pkg, tmp, "", "2.40.0")
	if err != nil || p != filepath.Join(tmp, exeName) {
		t.Fatal(p, err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "LICENSE")); !os.IsNotExist(err) {
		t.Fatal("extracted LICENSE")
	}
	if _, err := w.prepare(pkg, t.TempDir(), "", "2.41.0"); err == nil {
		t.Fatal("another version's entry")
	}
}

// A file held open without sharing (a scanner) stops a rename until it is
// let go: tried again, it goes through.
func TestSelfSwapWindowsRenameRetry(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a.exe"), filepath.Join(dir, "b.exe")
	os.WriteFile(from, []byte("x"), 0o600)
	p, _ := windows.UTF16PtrFromString(from)
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- renameRetry(from, to, 20) }()
	windows.CloseHandle(h)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := renameRetry(filepath.Join(dir, "none"), to, 20); err == nil || inUse(err) {
		t.Fatal(err)
	}
}
