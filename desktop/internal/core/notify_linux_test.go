//go:build linux

package core

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// privateBus starts a bus of its own (never the user's session bus) and
// returns its address; skipped without dbus-daemon.
func privateBus(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("no dbus-daemon")
	}
	dir := t.TempDir()
	cfg := filepath.Join(dir, "bus.conf")
	if err := os.WriteFile(cfg, []byte(`<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig><type>session</type><listen>unix:dir=`+dir+`</listen><auth>EXTERNAL</auth>
<policy context="default"><allow send_destination="*" eavesdrop="true"/><allow eavesdrop="true"/><allow own="*"/></policy></busconfig>`), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("dbus-daemon", "--config-file="+cfg, "--print-address", "--nofork")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(addr)
}

func busConnect(t *testing.T, addr string) *dbus.Conn {
	t.Helper()
	c, err := dbus.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// fakeDaemon stands in for a notification daemon.
type fakeDaemon struct {
	conn  *dbus.Conn
	caps  []string
	mu    sync.Mutex
	next  uint32
	calls []daemonCall
	shut  []uint32
}

type daemonCall struct {
	replaces      uint32
	summary, body string
	actions       []string
}

func (d *fakeDaemon) GetCapabilities() ([]string, *dbus.Error) { return d.caps, nil }

func (d *fakeDaemon) Notify(app string, replaces uint32, icon, summary, body string, actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, daemonCall{replaces, summary, body, actions})
	if replaces != 0 {
		return replaces, nil
	}
	d.next++
	return d.next + 100*uint32(len(d.caps)), nil
}

func (d *fakeDaemon) CloseNotification(id uint32) *dbus.Error {
	d.mu.Lock()
	d.shut = append(d.shut, id)
	d.mu.Unlock()
	return nil
}

func (d *fakeDaemon) last() daemonCall {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls[len(d.calls)-1]
}

// startDaemon owns org.freedesktop.Notifications on the bus at addr.
func startDaemon(t *testing.T, addr string, caps ...string) *fakeDaemon {
	t.Helper()
	d := &fakeDaemon{conn: busConnect(t, addr), caps: caps}
	if err := d.conn.Export(d, notifyPath, notifyIface); err != nil {
		t.Fatal(err)
	}
	if r, err := d.conn.RequestName(notifyDest, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("name: %v %v", r, err)
	}
	return d
}

func (d *fakeDaemon) emit(t *testing.T, member string, id uint32, arg any) {
	t.Helper()
	if err := d.conn.Emit(notifyPath, notifyIface+"."+member, id, arg); err != nil {
		t.Fatal(err)
	}
}

// A body for Wails, which sends it as it is: escaped once, only when the
// daemon that owns the name now reads markup, one without buttons too; as it
// is when no daemon or no bus answers.
func TestDaemonBody(t *testing.T) {
	const body, escaped = "Fix <b> & co", "Fix &lt;b&gt; &amp; co"
	addr := privateBus(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)
	check := func(what, want string) {
		t.Helper()
		if got := DaemonBody(body); got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	check("no daemon", body)
	plain := startDaemon(t, addr, "actions", "body")
	check("no markup", body)
	if _, err := plain.conn.ReleaseName(notifyDest); err != nil {
		t.Fatal(err)
	}
	marked := startDaemon(t, addr, "body", "body-markup")
	check("markup, no buttons", escaped)
	// Nothing to escape: the daemon is not asked.
	marked.conn.Close()
	if got := DaemonBody("plain text"); got != "plain text" {
		t.Errorf("plain: %q", got)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/bus")
	check("no bus", body)
}

type clickSeen struct{ link, token, action string }

func TestDBusNotifier(t *testing.T) {
	addr := privateBus(t)
	daemon := startDaemon(t, addr, "actions", "body", "body-markup")
	if _, err := newDBusNotifierOn(busConnect(t, addr), "Termote"); err != nil {
		t.Fatal(err)
	}
	n, err := newDBusNotifierOn(busConnect(t, addr), "Termote")
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	clicks := make(chan clickSeen, 8)
	owners := make(chan struct{}, 4)
	n.OnAction = func(link, token, action string) { clicks <- clickSeen{link, token, action} }
	n.OnOwnerChange = func() { owners <- struct{}{} }
	note := Notification{ID: "%1", Title: "Agent needs you", Body: "touch <a> & b", Link: "/#/s/a/b/c", Token: "tok1",
		Category: categoryPermYesNo, Actions: categoryActions("en", categoryPermYesNo)}
	if n.Handles("%1") {
		t.Fatal("handles before a send")
	}
	if err := n.Send(note); err != nil {
		t.Fatal(err)
	}
	first := daemon.last()
	if first.replaces != 0 || first.body != "touch &lt;a&gt; &amp; b" ||
		!slices.Equal(first.actions, []string{"default", "", "answer-0", "Allow once", "answer-1", "Deny"}) || !n.Handles("%1") {
		t.Fatalf("%+v", first)
	}
	idOf := func() uint32 {
		n.mu.Lock()
		defer n.mu.Unlock()
		return n.ids["%1"]
	}
	id := idOf()
	expect := func(want *clickSeen) {
		t.Helper()
		select {
		case c := <-clicks:
			if want == nil || c != *want {
				t.Fatalf("click %+v, want %+v", c, want)
			}
		case <-time.After(300 * time.Millisecond):
			if want != nil {
				t.Fatalf("no click, want %+v", want)
			}
		}
	}
	// Another process of the user fakes a click: dropped.
	fake := busConnect(t, addr)
	if err := fake.Emit(notifyPath, notifyIface+".ActionInvoked", id, "answer-0"); err != nil {
		t.Fatal(err)
	}
	expect(nil)
	// The daemon's click.
	daemon.emit(t, "ActionInvoked", id, "answer-1")
	expect(&clickSeen{"/#/s/a/b/c", "tok1", "answer-1"})
	// Taken once: a second signal for that id is nothing.
	daemon.emit(t, "ActionInvoked", id, "answer-1")
	expect(nil)
	// The pane's next notification, after the click took it away, is a
	// new one; the one after that replaces it, without buttons now.
	if err := n.Send(note); err != nil {
		t.Fatal(err)
	}
	if c := daemon.last(); c.replaces != 0 {
		t.Fatalf("%+v", c)
	}
	id = idOf()
	if err := n.Send(Notification{ID: "%1", Title: "Agent needs you", Body: "x", Link: "/"}); err != nil {
		t.Fatal(err)
	}
	if c := daemon.last(); c.replaces != id || !slices.Equal(c.actions, []string{"default", ""}) {
		t.Fatalf("%+v", c)
	}
	daemon.emit(t, "ActionInvoked", id, "default")
	expect(&clickSeen{"/", "", "default"})
	// Closed by the daemon: a later signal for it is nothing.
	if err := n.Send(note); err != nil {
		t.Fatal(err)
	}
	id = idOf()
	daemon.emit(t, "NotificationClosed", id, uint32(2))
	daemon.emit(t, "ActionInvoked", id, "answer-0")
	expect(nil)
	// Removed by the app.
	if err := n.Send(note); err != nil {
		t.Fatal(err)
	}
	n.Remove("%1")
	n.Remove("%9")
	daemon.mu.Lock()
	shut := slices.Clone(daemon.shut)
	daemon.mu.Unlock()
	if !slices.Equal(shut, []uint32{idOf()}) {
		t.Fatalf("closed %v", shut)
	}

	// Another process takes the daemon's name: every token ends, and only
	// the new owner's signals count.
	if _, err := daemon.conn.ReleaseName(notifyDest); err != nil {
		t.Fatal(err)
	}
	next := startDaemon(t, addr, "actions")
	select {
	case <-owners:
	case <-time.After(5 * time.Second):
		t.Fatal("no owner change")
	}
	// The name freed first, then taken: two changes, the last one counts.
	time.Sleep(100 * time.Millisecond)
	if err := n.Send(note); err != nil {
		t.Fatal(err)
	}
	if c := next.last(); c.replaces != 0 {
		t.Fatalf("replaced an old daemon's id: %+v", c)
	}
	id = idOf()
	daemon.emit(t, "ActionInvoked", id, "answer-0")
	expect(nil)
	next.emit(t, "ActionInvoked", id, "answer-0")
	expect(&clickSeen{"/#/s/a/b/c", "tok1", "answer-0"})
	// A done notification's Reply button: from the daemon alone.
	done := Notification{ID: "%1", Title: "Agent finished", Body: "x", Link: "/#/s/a/b/c", Token: "tok2", Category: categoryReplyOpen,
		Actions: []NotificationAction{{ID: ReplyActionOpen, Title: "Reply"}}}
	if err := n.Send(done); err != nil {
		t.Fatal(err)
	}
	if c := next.last(); !slices.Equal(c.actions, []string{"default", "", ReplyActionOpen, "Reply"}) {
		t.Fatalf("%+v", c)
	}
	id = idOf()
	if err := fake.Emit(notifyPath, notifyIface+".ActionInvoked", id, ReplyActionOpen); err != nil {
		t.Fatal(err)
	}
	expect(nil)
	next.emit(t, "ActionInvoked", id, ReplyActionOpen)
	expect(&clickSeen{"/#/s/a/b/c", "tok2", ReplyActionOpen})
	n.signal(nil)
	n.Close()
	n.Close()
}

func TestDBusNotifierWithoutActions(t *testing.T) {
	addr := privateBus(t)
	startDaemon(t, addr, "body")
	if _, err := newDBusNotifierOn(busConnect(t, addr), "Termote"); err != errNoActions {
		t.Fatal(err)
	}
	// No daemon at all.
	if _, err := newDBusNotifierOn(busConnect(t, privateBus(t)), "Termote"); err == nil {
		t.Fatal("no daemon")
	}
	var none *DBusNotifier
	if none.Handles("x") {
		t.Fatal("nil handles")
	}
}

// fakeLogin1 stands in for logind: session "c1" is locked, "c2" is not,
// "c3" answers a LockedHint that is no bool, a pid's session is c2.
type fakeLogin1 struct{}

func (fakeLogin1) GetSession(id string) (dbus.ObjectPath, *dbus.Error) {
	if id == "nope" {
		return "", dbus.MakeFailedError(os.ErrNotExist)
	}
	return dbus.ObjectPath("/org/freedesktop/login1/session/" + id), nil
}

func (fakeLogin1) GetSessionByPID(uint32) (dbus.ObjectPath, *dbus.Error) {
	return "/org/freedesktop/login1/session/c2", nil
}

type fakeSessionProps struct{ value any }

func (p fakeSessionProps) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	if iface != "org.freedesktop.login1.Session" || name != "LockedHint" {
		return dbus.Variant{}, dbus.MakeFailedError(os.ErrNotExist)
	}
	return dbus.MakeVariant(p.value), nil
}

func TestLockedHint(t *testing.T) {
	addr := privateBus(t)
	srv := busConnect(t, addr)
	if err := srv.Export(fakeLogin1{}, logindPath, "org.freedesktop.login1.Manager"); err != nil {
		t.Fatal(err)
	}
	for id, v := range map[string]any{"c1": true, "c2": false, "c3": "yes"} {
		if err := srv.Export(fakeSessionProps{v}, dbus.ObjectPath("/org/freedesktop/login1/session/"+id), "org.freedesktop.DBus.Properties"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := srv.RequestName(logindDest, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	c := busConnect(t, addr)
	for _, tt := range []struct {
		id            string
		locked, known bool
	}{
		{"c1", true, true},
		{"c2", false, true},
		{"", false, true},
		{"c3", false, false},
		{"c4", false, false},
		{"nope", false, false},
	} {
		if locked, known := lockedHint(c, tt.id, 1); locked != tt.locked || known != tt.known {
			t.Errorf("%q: %v %v", tt.id, locked, known)
		}
	}
	// This machine's own: whatever it is, it answers.
	ScreenLocked()
}
