//go:build linux

package core

import (
	"context"

	"github.com/godbus/dbus/v5"
)

// portalShortcutsIface is the desktop portal's interface for global
// shortcuts, which Wails uses under Wayland.
const portalShortcutsIface = "org.freedesktop.portal.GlobalShortcuts"

// GlobalShortcutsPortal reports whether the session's desktop portal offers
// GlobalShortcuts: it reads the interface's version, nothing else. GNOME
// before 48 and compositors without a portal backend have none.
func GlobalShortcutsPortal() bool { return portalHasShortcuts(sessionBus) }

func portalHasShortcuts(bus func() (busConn, error)) bool {
	conn, err := bus()
	if err != nil {
		return false
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	var v dbus.Variant
	err = conn.Object(portalDest, portalPath).CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, portalShortcutsIface, "version").Store(&v)
	if err != nil {
		return false
	}
	version, ok := v.Value().(uint32)
	return ok && version > 0
}
