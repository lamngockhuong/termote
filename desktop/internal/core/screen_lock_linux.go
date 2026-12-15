//go:build linux

package core

import (
	"context"
	"os"

	"github.com/godbus/dbus/v5"
)

// screenLocked reads logind's LockedHint of this session: the one
// XDG_SESSION_ID names, else the session of this process. Unknown without
// logind (WSLg, a container): Linux's lock screens show no buttons, so an
// unknown state counts as unlocked there (Answers.unknownUnlocked).
func screenLocked() (locked, known bool) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return false, false
	}
	defer conn.Close()
	return lockedHint(conn, os.Getenv("XDG_SESSION_ID"), os.Getpid())
}

// lockedHint asks login1 on conn for the session id names, else pid's.
func lockedHint(conn busConn, id string, pid int) (locked, known bool) {
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	manager := conn.Object(logindDest, logindPath)
	var session dbus.ObjectPath
	var err error
	if id != "" {
		err = manager.CallWithContext(ctx, "org.freedesktop.login1.Manager.GetSession", 0, id).Store(&session)
	} else {
		err = manager.CallWithContext(ctx, "org.freedesktop.login1.Manager.GetSessionByPID", 0, uint32(pid)).Store(&session)
	}
	if err != nil || !session.IsValid() {
		return false, false
	}
	var v dbus.Variant
	err = conn.Object(logindDest, session).CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0,
		"org.freedesktop.login1.Session", "LockedHint").Store(&v)
	if err != nil {
		return false, false
	}
	b, ok := v.Value().(bool)
	return b, ok
}
