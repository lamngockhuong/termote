//go:build linux

package core

import (
	"errors"
	"testing"

	"github.com/godbus/dbus/v5"
)

// The portal offers GlobalShortcuts when the interface has a version; only
// that property of the portal is read.
func TestPortalHasShortcuts(t *testing.T) {
	cases := []struct {
		name string
		call *dbus.Call
		want bool
	}{
		{"version 1", reply(dbus.MakeVariant(uint32(1))), true},
		{"no interface", failed(errors.New("org.freedesktop.DBus.Error.InvalidArgs")), false},
		{"version 0", reply(dbus.MakeVariant(uint32(0))), false},
		{"not a number", reply(dbus.MakeVariant("1")), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []any
			bus := &fakeBus{answer: func(_ string, _ dbus.ObjectPath, _ string, args []any) *dbus.Call {
				got = args
				return c.call
			}}
			if has := portalHasShortcuts(func() (busConn, error) { return bus, nil }); has != c.want {
				t.Fatalf("portalHasShortcuts = %v, want %v", has, c.want)
			}
			want := []string{"org.freedesktop.portal.Desktop /org/freedesktop/portal/desktop org.freedesktop.DBus.Properties.Get"}
			if log := bus.log(); len(log) != 1 || log[0] != want[0] {
				t.Fatalf("calls = %v", log)
			}
			if len(got) != 2 || got[0] != "org.freedesktop.portal.GlobalShortcuts" || got[1] != "version" {
				t.Fatalf("args = %v", got)
			}
			if bus.closed != 1 {
				t.Fatalf("closed %d times", bus.closed)
			}
		})
	}
}

// Without a session bus there is no portal.
func TestPortalHasShortcutsNoBus(t *testing.T) {
	if portalHasShortcuts(func() (busConn, error) { return nil, errors.New("no bus") }) {
		t.Fatal("a portal without a bus")
	}
}
