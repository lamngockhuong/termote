//go:build darwin

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// darwinAutostart is a LaunchAgent in ~/Library/LaunchAgents that runs the
// bundle's executable at login (no launchctl: it takes effect at the next
// login). Login Items in System Settings may turn it off, which the app
// cannot read: a registration there is unverified.
type darwinAutostart struct {
	version string
	exe     func() (string, error)
	home    func() (string, error)
	tmp     func() string
}

func newAutostartPlatform(version string) autostartPlatform {
	return &darwinAutostart{
		version: version,
		exe:     selfExePath,
		home:    os.UserHomeDir,
		tmp:     os.TempDir,
	}
}

// selfExePath is this copy's exe, links resolved.
func selfExePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

func (d *darwinAutostart) location() (string, string) {
	if d.version == DevVersion {
		return "", AutostartReasonDev
	}
	exe, err := d.exe()
	if err != nil {
		return "", AutostartReasonTranslocated
	}
	app, ok := bundleOf(exe)
	switch {
	case !ok:
		return "", AutostartReasonTranslocated
	case strings.HasPrefix(app, "/Volumes/"):
		return "", AutostartReasonDMG
	case strings.Contains(app, "/AppTranslocation/"):
		return "", AutostartReasonTranslocated
	case underTemp(app, d.tmp()):
		return "", AutostartReasonTemp
	}
	return exe, ""
}

// file is the LaunchAgent's path; "" without a home.
func (d *darwinAutostart) file() string {
	home, err := d.home()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist")
}

func (d *darwinAutostart) read() (autostartEntry, error) {
	f := d.file()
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
	return parseLaunchAgent(data), nil
}

func (d *darwinAutostart) write(path string) error {
	f := d.file()
	if f == "" {
		return errors.New("no home directory")
	}
	data, err := launchAgentPlist(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return replaceFile(f, data, 0o644)
}

func (d *darwinAutostart) remove() error {
	f := d.file()
	if f == "" {
		return errors.New("no home directory")
	}
	return removeIfThere(f)
}

func (d *darwinAutostart) unverified() bool { return true }

// oldPath is the exe inside self-update's Termote.app.old.
func (d *darwinAutostart) oldPath(path string) string {
	app, ok := bundleOf(path)
	if !ok {
		return path + ".old"
	}
	rel, err := filepath.Rel(app, path)
	if err != nil {
		return path + ".old"
	}
	return filepath.Join(app+".old", rel)
}

func (d *darwinAutostart) samePath(a, b string) bool { return a == b }

// OpenStartupSettings: Windows only.
func OpenStartupSettings() error { return errors.ErrUnsupported }
