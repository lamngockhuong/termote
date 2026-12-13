//go:build linux

package core

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

// fakeBus stands in for a D-Bus connection: each call is recorded, and
// answer gives its reply.
type fakeBus struct {
	mu     sync.Mutex
	calls  []string
	closed int
	answer func(dest string, path dbus.ObjectPath, method string, args []any) *dbus.Call
}

func (b *fakeBus) Object(dest string, path dbus.ObjectPath) dbus.BusObject {
	return &fakeObject{bus: b, dest: dest, path: path}
}

func (b *fakeBus) Close() error {
	b.mu.Lock()
	b.closed++
	b.mu.Unlock()
	return nil
}

func (b *fakeBus) log() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.calls...)
}

type fakeObject struct {
	dbus.BusObject
	bus  *fakeBus
	dest string
	path dbus.ObjectPath
}

func (o *fakeObject) CallWithContext(_ context.Context, method string, _ dbus.Flags, args ...any) *dbus.Call {
	o.bus.mu.Lock()
	o.bus.calls = append(o.bus.calls, o.dest+" "+string(o.path)+" "+method)
	o.bus.mu.Unlock()
	return o.bus.answer(o.dest, o.path, method, args)
}

func reply(body ...any) *dbus.Call { return &dbus.Call{Body: body} }
func failed(err error) *dbus.Call  { return &dbus.Call{Err: err} }

func linuxRig(session, system *fakeBus) (*linuxBlocker, *[]int) {
	var closedFDs []int
	l := &linuxBlocker{fd: -1, closeFD: func(fd int) error { closedFDs = append(closedFDs, fd); return nil }}
	l.session = func() (busConn, error) {
		if session == nil {
			return nil, errors.New("no session bus")
		}
		return session, nil
	}
	l.system = func() (busConn, error) {
		if system == nil {
			return nil, errors.New("no system bus")
		}
		return system, nil
	}
	return l, &closedFDs
}

// The portal holds with its suspend flag and the fixed reason; release
// closes its request and the connection.
func TestLinuxBlockerPortal(t *testing.T) {
	var gotArgs []any
	session := &fakeBus{answer: func(dest string, path dbus.ObjectPath, method string, args []any) *dbus.Call {
		if method == portalInhibit {
			gotArgs = args
			return reply(dbus.ObjectPath("/org/freedesktop/portal/desktop/request/1_1/t"))
		}
		return reply()
	}}
	system := &fakeBus{answer: func(string, dbus.ObjectPath, string, []any) *dbus.Call { return failed(errors.New("unused")) }}
	l, fds := linuxRig(session, system)
	if err := l.Hold(AwakeReason); err != nil {
		t.Fatal(err)
	}
	if len(gotArgs) != 3 || gotArgs[0] != "" || gotArgs[1] != inhibitSuspend {
		t.Fatalf("args %v", gotArgs)
	}
	if opts, _ := gotArgs[2].(map[string]dbus.Variant); opts["reason"].Value() != AwakeReason || len(opts) != 1 {
		t.Fatalf("options %v", gotArgs[2])
	}
	// Held: a second hold asks nothing.
	if err := l.Hold(AwakeReason); err != nil || len(session.log()) != 1 {
		t.Fatalf("held twice: %v %v", err, session.log())
	}
	if session.closed != 0 || len(system.log()) != 0 {
		t.Fatal("the hold's connection closed, or logind asked")
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	log := session.log()
	if want := portalDest + " /org/freedesktop/portal/desktop/request/1_1/t " + portalClose; log[1] != want || session.closed != 1 {
		t.Fatalf("release: %v, closed %d", log, session.closed)
	}
	if err := l.Release(); err != nil || len(session.log()) != 2 || len(*fds) != 0 {
		t.Fatal("released twice")
	}
	// Every name called is one of the fixed ones.
	for _, c := range log {
		if !strings.HasPrefix(c, portalDest+" /org/freedesktop/portal/desktop") {
			t.Fatalf("call %q", c)
		}
	}
}

// Without a portal, logind's idle inhibitor in block mode; its descriptor
// holds it and closes on release.
func TestLinuxBlockerLogind(t *testing.T) {
	session := &fakeBus{answer: func(string, dbus.ObjectPath, string, []any) *dbus.Call {
		return failed(dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"})
	}}
	var gotArgs []any
	system := &fakeBus{answer: func(dest string, path dbus.ObjectPath, method string, args []any) *dbus.Call {
		gotArgs = args
		return reply(dbus.UnixFD(42))
	}}
	l, fds := linuxRig(session, system)
	if err := l.Hold(AwakeReason); err != nil {
		t.Fatal(err)
	}
	if session.closed != 1 {
		t.Fatal("the portal's connection was kept")
	}
	if log := system.log(); len(log) != 1 || log[0] != logindDest+" "+string(logindPath)+" "+logindInhibit {
		t.Fatalf("calls %v", log)
	}
	if len(gotArgs) != 4 || gotArgs[0] != "idle" || gotArgs[1] != "Termote" || gotArgs[2] != AwakeReason || gotArgs[3] != "block" {
		t.Fatalf("args %v", gotArgs)
	}
	if system.closed != 1 || l.fd != 42 {
		t.Fatalf("system bus closed %d, fd %d", system.closed, l.fd)
	}
	if err := l.Release(); err != nil || len(*fds) != 1 || (*fds)[0] != 42 || l.fd != -1 {
		t.Fatalf("release: %v %v", err, *fds)
	}
	// A portal request that is no path falls back too.
	session.answer = func(string, dbus.ObjectPath, string, []any) *dbus.Call { return reply(dbus.ObjectPath("")) }
	if err := l.Hold(AwakeReason); err != nil || l.fd != 42 {
		t.Fatalf("bad request: %v", err)
	}
	// So does logind's answer without a descriptor, to unsupported.
	_ = l.Release()
	system.answer = func(string, dbus.ObjectPath, string, []any) *dbus.Call { return reply(dbus.UnixFD(-1)) }
	if err := l.Hold(AwakeReason); !errors.Is(err, errAwakeUnsupported) {
		t.Fatalf("no descriptor: %v", err)
	}
}

// Neither: not supported (WSLg has no logind session).
func TestLinuxBlockerUnsupported(t *testing.T) {
	l, _ := linuxRig(nil, nil)
	err := l.Hold(AwakeReason)
	if !errors.Is(err, errAwakeUnsupported) || !strings.Contains(err.Error(), "no session bus") || !strings.Contains(err.Error(), "no system bus") {
		t.Fatalf("%v", err)
	}
	if l.conn != nil || l.fd != -1 {
		t.Fatal("something held")
	}
	refusing := &fakeBus{answer: func(string, dbus.ObjectPath, string, []any) *dbus.Call { return failed(errors.New("denied")) }}
	l, _ = linuxRig(refusing, refusing)
	if err := l.Hold(AwakeReason); !errors.Is(err, errAwakeUnsupported) || refusing.closed != 2 {
		t.Fatalf("%v, closed %d", err, refusing.closed)
	}
	if newSleepBlocker() == nil {
		t.Fatal("no blocker on Linux")
	}
}

func TestUPowerSource(t *testing.T) {
	value := dbus.MakeVariant(true)
	var callErr error
	opens := 0
	bus := &fakeBus{answer: func(dest string, path dbus.ObjectPath, method string, args []any) *dbus.Call {
		if dest != upowerDest || path != upowerPath || method != "org.freedesktop.DBus.Properties.Get" || len(args) != 2 || args[0] != upowerDest || args[1] != "OnBattery" {
			t.Errorf("call %s %s %s %v", dest, path, method, args)
		}
		if callErr != nil {
			return failed(callErr)
		}
		return reply(value)
	}}
	u := &upowerSource{system: func() (busConn, error) { opens++; return bus, nil }}
	if on, known := u.OnBattery(); !on || !known {
		t.Fatal("on battery")
	}
	value = dbus.MakeVariant(false)
	if on, known := u.OnBattery(); on || !known || opens != 1 {
		t.Fatalf("plugged in: %v %v, %d opens", on, known, opens)
	}
	value = dbus.MakeVariant("yes")
	if on, known := u.OnBattery(); on || known {
		t.Fatal("a value of another type is known")
	}
	// UPower missing: unknown, and the connection opens again next time.
	callErr = errors.New("ServiceUnknown")
	if on, known := u.OnBattery(); on || known || bus.closed != 1 {
		t.Fatal("no UPower")
	}
	callErr = nil
	value = dbus.MakeVariant(true)
	if on, _ := u.OnBattery(); !on || opens != 2 {
		t.Fatalf("again: %d opens", opens)
	}
	none := &upowerSource{system: func() (busConn, error) { return nil, errors.New("no bus") }}
	if on, known := none.OnBattery(); on || known {
		t.Fatal("no bus")
	}
	if _, ok := newPowerSource().(*upowerSource); !ok {
		t.Fatal("power source")
	}
}
