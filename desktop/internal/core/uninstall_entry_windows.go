//go:build windows

package core

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// uninstallKey is the Apps & features entry the installer writes
// (desktop/build/windows/installer.nsi), per user under HKCU.
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\TermoteDesktop`

// syncUninstallEntry: self-update replaces only the exe, so the installed
// copy writes its own version into the entry the installer made. A copy
// elsewhere (the portable zip) never touches it: the entry's
// InstallLocation must be this exe's folder. Errors are logged only.
func syncUninstallEntry(version string) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err == nil {
		err = syncEntry(uninstallKey, exe, version)
	}
	if err != nil {
		log.Printf("uninstall entry: %v", ErrKind(err))
	}
}

// syncEntry sets DisplayVersion of HKCU\keyPath to version when the key's
// InstallLocation is exe's folder (case-insensitive, cleaned) and the value
// differs. No key: nothing to do.
func syncEntry(keyPath, exe, version string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	loc, _, err := k.GetStringValue("InstallLocation")
	if err != nil || loc == "" || !strings.EqualFold(filepath.Clean(loc), filepath.Clean(filepath.Dir(exe))) {
		return nil
	}
	if cur, _, err := k.GetStringValue("DisplayVersion"); err == nil && cur == version {
		return nil
	}
	return k.SetStringValue("DisplayVersion", version)
}
