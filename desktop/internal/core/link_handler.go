package core

import (
	"errors"
	"strings"
	"sync"
)

// Which app opens termote:// links (deep_link.go). The setup install, the
// Microsoft Store's package, the .deb and .rpm and Termote.app declare the
// scheme when they are installed, and the app changes nothing of that. The
// Windows zip and the AppImage declare nothing: the user registers this copy
// from Settings > Desktop app, which writes one registration of a fixed
// name in the user's own profile, whose command is this copy's own path
// (found as self-update finds it) and the link as its one argument; nothing
// of it comes from the page:
//
//   - Windows: HKCU\Software\Classes\termote, the key the setup install
//     writes too;
//   - Linux: ~/.local/share/applications/termote-desktop-appimage.desktop
//     ($XDG_DATA_HOME), made the default handler with xdg-mime.
//
// The state is read from the OS each time. Removing deletes the
// registration only when it runs this copy: another copy's or app's stays.
// A build from source never registers (DevVersion).

// LinkHandlerState is who opens termote:// links now.
type LinkHandlerState string

const (
	// LinkHandlerThis: this copy, registered from its Settings.
	LinkHandlerThis LinkHandlerState = "this"
	// LinkHandlerOther: another copy or app.
	LinkHandlerOther LinkHandlerState = "other"
	// LinkHandlerNone: nothing.
	LinkHandlerNone LinkHandlerState = "none"
	// LinkHandlerInstalled: this copy's installer declared the scheme; the
	// app changes nothing.
	LinkHandlerInstalled LinkHandlerState = "installed"
	// LinkHandlerUnavailable: this copy cannot be registered (a build from
	// source, an extracted AppImage, a temporary folder).
	LinkHandlerUnavailable LinkHandlerState = "unavailable"
)

// ErrLinkHandlerRefused is a change the app does not make: this copy
// cannot be registered, or its installer did.
var ErrLinkHandlerRefused = errors.New("the termote:// links cannot be changed here")

// linkHandlerEntry is the registration as the OS holds it.
type linkHandlerEntry struct {
	// present: the registration of the fixed name exists.
	present bool
	// target is the path its command runs ("" when unreadable).
	target string
	// otherDefault: the OS names another app's entry as the links'
	// handler (Linux, xdg-mime), whatever the registration holds.
	otherDefault bool
}

// linkHandlerPlatform is one OS's registration.
type linkHandlerPlatform interface {
	// installed: the package declared the scheme when it was installed.
	installed() bool
	// location is the path to register for this copy, or why none.
	location() (path, reason string)
	read() (linkHandlerEntry, error)
	write(path string) error
	remove() error
	samePath(a, b string) bool
}

// LinkHandler reads and changes which app opens termote:// links.
type LinkHandler struct {
	mu      sync.Mutex
	version string
	plat    linkHandlerPlatform
}

// NewLinkHandler is the registration of this copy, whose version is version
// (DevVersion never registers).
func NewLinkHandler(version string) *LinkHandler {
	return &LinkHandler{version: version, plat: newLinkHandlerPlatform()}
}

// LinkHandlerStatus is the state with, when unavailable, its reason (an
// AutostartReason).
type LinkHandlerStatus struct {
	State  LinkHandlerState
	Reason string
}

// State reads who opens the links now.
func (h *LinkHandler) State() LinkHandlerStatus {
	h.mu.Lock()
	defer h.mu.Unlock()
	path, why := h.where()
	switch {
	case why == linkInstalled:
		return LinkHandlerStatus{State: LinkHandlerInstalled}
	case why != "":
		return LinkHandlerStatus{State: LinkHandlerUnavailable, Reason: why}
	}
	e, err := h.plat.read()
	switch {
	case err != nil:
		return LinkHandlerStatus{State: LinkHandlerNone}
	case e.present && !e.otherDefault && h.plat.samePath(e.target, path):
		return LinkHandlerStatus{State: LinkHandlerThis}
	case e.present || e.otherDefault:
		return LinkHandlerStatus{State: LinkHandlerOther}
	}
	return LinkHandlerStatus{State: LinkHandlerNone}
}

// linkInstalled is where's reason for a copy its installer registered.
const linkInstalled = "installed"

// where is the path to register, or why none.
func (h *LinkHandler) where() (string, string) {
	switch {
	case h.version == DevVersion:
		return "", AutostartReasonDev
	case h.plat.installed():
		return "", linkInstalled
	}
	return h.plat.location()
}

// Set registers this copy to open the links (on), or removes the
// registration when it runs this copy (off; another's stays). Refused for
// a copy that cannot be registered or whose installer did.
func (h *LinkHandler) Set(on bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	path, why := h.where()
	if why != "" {
		return ErrLinkHandlerRefused
	}
	if on {
		return h.plat.write(path)
	}
	e, err := h.plat.read()
	if err != nil {
		return err
	}
	if !e.present || !h.plat.samePath(e.target, path) {
		return nil
	}
	return h.plat.remove()
}

// linkCommand is the command a registration runs for exe (Windows): its
// path quoted, then the link quoted, as the setup install writes it.
func linkCommand(exe string) string { return `"` + exe + `" "%1"` }

// linkPathOK reports a path a registration may name: absolute, without a
// quote or a control character.
func linkPathOK(path string, abs func(string) bool) bool {
	return abs(path) && !hasControl(path) && !strings.Contains(path, `"`)
}
