//go:build linux

package core

import (
	"errors"
	"os"
	"path/filepath"
)

// linuxAutostart is the autostart file of the user's session
// (~/.config/autostart, or $XDG_CONFIG_HOME/autostart). It runs the
// AppImage file itself, or the .deb/.rpm's /usr/bin/termote-desktop.
type linuxAutostart struct {
	swap    *linuxSwap
	version string
	getenv  func(string) string
	home    func() (string, error)
	tmp     func() string
}

func newAutostartPlatform(version string) autostartPlatform {
	return &linuxAutostart{
		swap:    newSwapPlatform().(*linuxSwap),
		version: version,
		getenv:  os.Getenv,
		home:    os.UserHomeDir,
		tmp:     os.TempDir,
	}
}

func (l *linuxAutostart) location() (string, string) {
	if l.version == DevVersion {
		return "", AutostartReasonDev
	}
	path, err := l.swap.appLocation()
	switch {
	case errors.Is(err, errPackaged):
		return packagedExe, ""
	case err != nil:
		// Not the AppImage as its runtime mounts it: its extracted files,
		// or variables inherited from another AppImage.
		return "", AutostartReasonExtracted
	case underTemp(path, l.tmp()):
		return "", AutostartReasonTemp
	}
	return path, ""
}

// file is the autostart file's path; "" without a home.
func (l *linuxAutostart) file() string {
	if x := l.getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "autostart", desktopEntryName)
	}
	home, err := l.home()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, ".config", "autostart", desktopEntryName)
}

func (l *linuxAutostart) read() (autostartEntry, error) {
	f := l.file()
	if f == "" {
		return autostartEntry{}, errors.New("no home directory")
	}
	data, err := os.ReadFile(f)
	if errors.Is(err, os.ErrNotExist) {
		return autostartEntry{}, nil
	}
	if err != nil {
		return autostartEntry{}, err
	}
	return parseDesktopEntry(data), nil
}

func (l *linuxAutostart) write(path string) error {
	f := l.file()
	if f == "" {
		return errors.New("no home directory")
	}
	data, err := desktopEntry(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	return replaceFile(f, data, 0o644)
}

func (l *linuxAutostart) remove() error {
	f := l.file()
	if f == "" {
		return errors.New("no home directory")
	}
	return removeIfThere(f)
}

func (l *linuxAutostart) unverified() bool { return false }

func (l *linuxAutostart) oldPath(path string) string { return path + ".old" }

func (l *linuxAutostart) samePath(a, b string) bool { return a == b }

// OpenStartupSettings: Windows only.
func OpenStartupSettings() error { return errors.ErrUnsupported }
