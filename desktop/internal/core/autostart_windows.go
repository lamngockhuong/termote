//go:build windows

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// windowsAutostart is the value Termote of the user's Run key. Task Manager
// and Settings > Apps > Startup turn it off in StartupApproved\Run, which
// the app reads and never writes.
type windowsAutostart struct {
	version  string
	exe      func() (string, error)
	tmp      func() string
	packaged func() bool
	// runKey and approvedKey are under HKEY_CURRENT_USER; tests use their own.
	runKey, approvedKey string
}

const (
	autostartRunKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartApprovedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	// autostartValue is the name of both values.
	autostartValue = "Termote"
)

func newAutostartPlatform(version string) autostartPlatform {
	if Packaged() {
		// The Store's copy: its package's StartupTask, never the Run key.
		return newStoreAutostart(version)
	}
	return &windowsAutostart{
		version:     version,
		exe:         selfExePath,
		tmp:         os.TempDir,
		packaged:    func() bool { return Packaged() },
		runKey:      autostartRunKey,
		approvedKey: autostartApprovedKey,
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

func (w *windowsAutostart) location() (string, string) {
	switch {
	case w.version == DevVersion:
		return "", AutostartReasonDev
	case w.packaged():
		// The Store's copy opens at login through its package's StartupTask
		// (storeAutostart); its Run value would sit in the package's own
		// registry, which Windows does not read at login.
		return "", AutostartReasonStore
	}
	exe, err := w.exe()
	if err != nil || !filepath.IsAbs(exe) {
		return "", AutostartReasonExtracted
	}
	if underTemp(exe, w.tmp()) {
		// Run from inside a zip Explorer shows, or a download not moved.
		return "", AutostartReasonTemp
	}
	return exe, ""
}

func (w *windowsAutostart) read() (autostartEntry, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, w.runKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return autostartEntry{}, nil
	}
	if err != nil {
		return autostartEntry{}, err
	}
	defer k.Close()
	cmd, _, err := k.GetStringValue(autostartValue)
	if errors.Is(err, registry.ErrNotExist) {
		return autostartEntry{}, nil
	}
	if err != nil {
		return autostartEntry{}, err
	}
	e := autostartEntry{present: true, target: runTarget(cmd)}
	if a, err := registry.OpenKey(registry.CURRENT_USER, w.approvedKey, registry.QUERY_VALUE); err == nil {
		v, _, err := a.GetBinaryValue(autostartValue)
		a.Close()
		e.disabled = err == nil && startupApprovedOff(v)
	}
	return e, nil
}

func (w *windowsAutostart) write(path string) error {
	if hasControl(path) || strings.Contains(path, `"`) || !filepath.IsAbs(path) {
		return errAutostartPath
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, w.runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(autostartValue, runValue(path))
}

func (w *windowsAutostart) remove() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, w.runKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(autostartValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func (w *windowsAutostart) unverified() bool { return false }

func (w *windowsAutostart) oldPath(path string) string { return path + ".old" }

func (w *windowsAutostart) samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// startupSettingsURI is Settings > Apps > Startup.
const startupSettingsURI = "ms-settings:startupapps"

// OpenStartupSettings opens Windows' list of startup apps, where the user
// turns Termote on again once it was turned off there. The URI is fixed.
func OpenStartupSettings() error {
	verb, _ := windows.UTF16PtrFromString("open")
	uri, _ := windows.UTF16PtrFromString(startupSettingsURI)
	return windows.ShellExecute(0, verb, uri, nil, nil, windows.SW_SHOWNORMAL)
}
