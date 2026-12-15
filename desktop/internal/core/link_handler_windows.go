//go:build windows

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// windowsLinkHandler is HKCU\Software\Classes\termote: its URL Protocol
// value, its icon and its shell\open\command, which runs the exe with the
// link. The setup install writes the same key (installer.nsi).
type windowsLinkHandler struct {
	exe      func() (string, error)
	tmp      func() string
	packaged func() bool
	// classKey is the scheme's key and setupKey the setup install's Apps &
	// features entry, both under HKEY_CURRENT_USER; tests use their own.
	classKey, setupKey string
}

// linkClassKey is the scheme's key.
const linkClassKey = `Software\Classes\` + DeepLinkScheme

func newLinkHandlerPlatform() linkHandlerPlatform {
	return &windowsLinkHandler{
		exe:      selfExePath,
		tmp:      os.TempDir,
		packaged: func() bool { return Packaged() },
		classKey: linkClassKey,
		setupKey: uninstallKey,
	}
}

// installed: the Store's package (its manifest declares the scheme), or
// the setup install, whose Apps & features entry names this exe's folder.
func (w *windowsLinkHandler) installed() bool {
	if w.packaged() {
		return true
	}
	exe, err := w.exe()
	if err != nil {
		return false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, w.setupKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	loc, _, err := k.GetStringValue("InstallLocation")
	return err == nil && loc != "" && strings.EqualFold(filepath.Clean(loc), filepath.Clean(filepath.Dir(exe)))
}

func (w *windowsLinkHandler) location() (string, string) {
	exe, err := w.exe()
	if err != nil || !filepath.IsAbs(exe) {
		return "", AutostartReasonExtracted
	}
	if underTemp(exe, w.tmp()) {
		return "", AutostartReasonTemp
	}
	return exe, ""
}

func (w *windowsLinkHandler) read() (linkHandlerEntry, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, w.classKey+`\shell\open\command`, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return linkHandlerEntry{}, nil
	}
	if err != nil {
		return linkHandlerEntry{}, err
	}
	defer k.Close()
	cmd, _, err := k.GetStringValue("")
	if errors.Is(err, registry.ErrNotExist) {
		return linkHandlerEntry{}, nil
	}
	if err != nil {
		return linkHandlerEntry{}, err
	}
	return linkHandlerEntry{present: true, target: runTarget(cmd)}, nil
}

func (w *windowsLinkHandler) write(path string) error {
	if !linkPathOK(path, filepath.IsAbs) {
		return errAutostartPath
	}
	for _, v := range []struct{ key, name, value string }{
		{w.classKey, "", "URL:Termote link"},
		{w.classKey, "URL Protocol", ""},
		{w.classKey + `\DefaultIcon`, "", path + ",0"},
		{w.classKey + `\shell\open\command`, "", linkCommand(path)},
	} {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, v.key, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = k.SetStringValue(v.name, v.value)
		k.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// remove deletes the scheme's key, its subkeys first (the registry deletes
// only a key without any).
func (w *windowsLinkHandler) remove() error {
	for _, sub := range []string{`\shell\open\command`, `\shell\open`, `\shell`, `\DefaultIcon`, ""} {
		if err := registry.DeleteKey(registry.CURRENT_USER, w.classKey+sub); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (w *windowsLinkHandler) samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
