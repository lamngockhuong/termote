package core

import (
	"sync"

	"github.com/godbus/dbus/v5"
)

// On Linux, Wails' dock service shows no badge: there the count goes to the
// launcher as a Unity LauncherEntry, a D-Bus signal that the docks of KDE
// Plasma, Ubuntu (Dash to Dock) and others show on the icon of the app whose
// .desktop file it names. A desktop without such a dock ignores it.

const (
	launcherEntryPath   = dbus.ObjectPath("/com/canonical/unity/launcherentry/termote")
	launcherEntrySignal = "com.canonical.Unity.LauncherEntry.Update"
)

// LinuxDesktopID is the app's .desktop file (desktop/build/linux).
const LinuxDesktopID = "termote-desktop.desktop"

// emitFunc sends a D-Bus signal (dbus.Conn.Emit).
type emitFunc func(path dbus.ObjectPath, name string, values ...any) error

// LauncherEntry shows a count on the app's launcher icon.
type LauncherEntry struct {
	appURI string

	mu   sync.Mutex
	emit emitFunc
}

// NewLauncherEntry returns the launcher entry of the .desktop file desktopID.
// The session bus is joined at the first count: a dock ties the entry to the
// connection, and clears it when the app's connection closes as it quits.
func NewLauncherEntry(desktopID string) *LauncherEntry {
	return &LauncherEntry{appURI: "application://" + desktopID}
}

// Set shows n on the icon; 0 hides the count.
func (l *LauncherEntry) Set(n int) error {
	emit, err := l.emitter()
	if err != nil {
		return err
	}
	return emit(launcherEntryPath, launcherEntrySignal, l.appURI, launcherProps(n))
}

func (l *LauncherEntry) emitter() (emitFunc, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.emit == nil {
		conn, err := dbus.SessionBus()
		if err != nil {
			return nil, err
		}
		l.emit = conn.Emit
	}
	return l.emit, nil
}

// launcherProps are the entry's properties for n.
func launcherProps(n int) map[string]dbus.Variant {
	if n < 0 {
		n = 0
	}
	return map[string]dbus.Variant{
		"count":         dbus.MakeVariant(int64(n)),
		"count-visible": dbus.MakeVariant(n > 0),
	}
}
