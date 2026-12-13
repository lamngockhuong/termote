//go:build linux

package core

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

// On Linux the hold is the desktop portal's Inhibit with its suspend flag
// (GNOME, KDE and others honour it for automatic suspend), released by
// closing its request; where no portal answers, logind's "idle" inhibitor
// in block mode, released by closing its file descriptor. Never logind's
// "sleep", which would block a suspend the user asks for. Both end with the
// process: its D-Bus connection and its descriptors close. Only these fixed
// names are called, and UPower's OnBattery is read.

const (
	portalDest     = "org.freedesktop.portal.Desktop"
	portalPath     = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	portalInhibit  = "org.freedesktop.portal.Inhibit.Inhibit"
	portalClose    = "org.freedesktop.portal.Request.Close"
	inhibitSuspend = uint32(4)
	logindDest     = "org.freedesktop.login1"
	logindPath     = dbus.ObjectPath("/org/freedesktop/login1")
	logindInhibit  = "org.freedesktop.login1.Manager.Inhibit"
	upowerDest     = "org.freedesktop.UPower"
	upowerPath     = dbus.ObjectPath("/org/freedesktop/UPower")
)

// busCallTimeout bounds one D-Bus call.
const busCallTimeout = 5 * time.Second

// busConn is the part of a D-Bus connection the hold uses (*dbus.Conn).
type busConn interface {
	Object(dest string, path dbus.ObjectPath) dbus.BusObject
	Close() error
}

func sessionBus() (busConn, error) { return dbus.ConnectSessionBus() }
func systemBus() (busConn, error)  { return dbus.ConnectSystemBus() }

// linuxBlocker holds through the portal, else logind.
type linuxBlocker struct {
	session, system func() (busConn, error)
	closeFD         func(int) error

	mu sync.Mutex
	// conn and request: the portal's hold; fd: logind's (-1 for none).
	conn    busConn
	request dbus.ObjectPath
	fd      int
}

func newSleepBlocker() sleepBlocker {
	return &linuxBlocker{session: sessionBus, system: systemBus, closeFD: syscall.Close, fd: -1}
}

func (l *linuxBlocker) Hold(reason string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn != nil || l.fd >= 0 {
		return nil
	}
	perr := l.holdPortal(reason)
	if perr == nil {
		return nil
	}
	lerr := l.holdLogind(reason)
	if lerr == nil {
		return nil
	}
	return fmt.Errorf("%w (portal: %v; logind: %v)", errAwakeUnsupported, perr, lerr)
}

// holdPortal asks the portal on a connection of its own, kept while held:
// the inhibition ends with it.
func (l *linuxBlocker) holdPortal(reason string) error {
	conn, err := l.session()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	var request dbus.ObjectPath
	err = conn.Object(portalDest, portalPath).CallWithContext(ctx, portalInhibit, 0,
		"", inhibitSuspend, map[string]dbus.Variant{"reason": dbus.MakeVariant(reason)}).Store(&request)
	if err == nil && !request.IsValid() {
		err = errors.New("no request")
	}
	if err != nil {
		_ = conn.Close()
		return err
	}
	l.conn, l.request = conn, request
	return nil
}

// holdLogind takes logind's idle inhibitor; its descriptor holds it, the
// connection closes at once.
func (l *linuxBlocker) holdLogind(reason string) error {
	conn, err := l.system()
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	var fd dbus.UnixFD
	if err := conn.Object(logindDest, logindPath).CallWithContext(ctx, logindInhibit, 0,
		"idle", "Termote", reason, "block").Store(&fd); err != nil {
		return err
	}
	if fd < 0 {
		return errors.New("no descriptor")
	}
	l.fd = int(fd)
	return nil
}

func (l *linuxBlocker) Release() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var errs []error
	if l.conn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
		// Closing the connection ends the inhibition too, should Close fail.
		errs = append(errs, l.conn.Object(portalDest, l.request).CallWithContext(ctx, portalClose, 0).Err)
		cancel()
		errs = append(errs, l.conn.Close())
		l.conn, l.request = nil, ""
	}
	if l.fd >= 0 {
		errs = append(errs, l.closeFD(l.fd))
		l.fd = -1
	}
	return errors.Join(errs...)
}

// upowerSource reads UPower's OnBattery on a system bus connection it
// keeps (opened again after an error); without UPower the computer counts
// as plugged in.
type upowerSource struct {
	system func() (busConn, error)

	mu   sync.Mutex
	conn busConn
}

func newPowerSource() powerSource { return &upowerSource{system: systemBus} }

func (u *upowerSource) OnBattery() (bool, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.conn == nil {
		conn, err := u.system()
		if err != nil {
			return false, false
		}
		u.conn = conn
	}
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	var v dbus.Variant
	err := u.conn.Object(upowerDest, upowerPath).CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0,
		upowerDest, "OnBattery").Store(&v)
	if err != nil {
		_ = u.conn.Close()
		u.conn = nil
		return false, false
	}
	on, ok := v.Value().(bool)
	return on && ok, ok
}
