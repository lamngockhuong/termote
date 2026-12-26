//go:build linux

package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// On Linux a notification with buttons goes through the app's own client
// of org.freedesktop.Notifications, not Wails': Wails would write its
// categories to a 0644 file and takes ActionInvoked from any sender, so any
// process of the user could fake a click with dbus-send. This one takes a
// signal only from the name's current owner (its unique name, read with
// GetNameOwner and followed through NameOwnerChanged: a new owner ends
// every token, Answers.Reset); signals from any other connection are
// dropped. Once a pane had a notification with buttons, every later one of
// that pane goes through it too, so replaces_id replaces it.

const (
	notifyDest  = "org.freedesktop.Notifications"
	notifyPath  = dbus.ObjectPath("/org/freedesktop/Notifications")
	notifyIface = "org.freedesktop.Notifications"
)

var errNoActions = errors.New("the notification daemon shows no buttons")

// sentNote is a notification the daemon shows: its id, link and token.
type sentNote struct{ id, link, token string }

// DBusNotifier shows notifications through the session bus.
type DBusNotifier struct {
	conn    *dbus.Conn
	appName string
	markup  bool
	// OnAction runs on a click: action "default" (the notification), else
	// a button's id, with the notification's link and token.
	OnAction func(link, token, action string)
	// OnOwnerChange runs when another process owns the daemon's name.
	OnOwnerChange func()

	mu     sync.Mutex
	owner  string
	match  []dbus.MatchOption
	ids    map[string]uint32
	shown  map[uint32]sentNote
	panes  map[string]bool
	closed bool
}

// NewDBusNotifier connects to the session bus; an error when no daemon
// answers or it shows no buttons (Wails' notifications are used then).
func NewDBusNotifier(appName string) (*DBusNotifier, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	n, err := newDBusNotifierOn(conn, appName)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return n, nil
}

func newDBusNotifierOn(conn *dbus.Conn, appName string) (*DBusNotifier, error) {
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	var caps []string
	if err := conn.Object(notifyDest, notifyPath).CallWithContext(ctx, notifyIface+".GetCapabilities", 0).Store(&caps); err != nil {
		return nil, err
	}
	if !slices.Contains(caps, "actions") {
		return nil, errNoActions
	}
	n := &DBusNotifier{conn: conn, appName: appName, markup: slices.Contains(caps, "body-markup"),
		ids: map[string]uint32{}, shown: map[uint32]sentNote{}, panes: map[string]bool{}}
	if err := conn.AddMatchSignal(dbus.WithMatchSender("org.freedesktop.DBus"), dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, notifyDest)); err != nil {
		return nil, err
	}
	var owner string
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, notifyDest).Store(&owner); err != nil {
		return nil, err
	}
	if err := n.follow(owner); err != nil {
		return nil, err
	}
	ch := make(chan *dbus.Signal, 16)
	conn.Signal(ch)
	go n.signals(ch)
	return n, nil
}

// follow takes the daemon's signals from owner alone.
func (n *DBusNotifier) follow(owner string) error {
	n.mu.Lock()
	old := n.match
	n.owner = owner
	n.match = nil
	if owner != "" {
		n.match = []dbus.MatchOption{dbus.WithMatchSender(owner), dbus.WithMatchObjectPath(notifyPath), dbus.WithMatchInterface(notifyIface)}
	}
	match := n.match
	n.mu.Unlock()
	if old != nil {
		_ = n.conn.RemoveMatchSignal(old...)
	}
	if match != nil {
		return n.conn.AddMatchSignal(match...)
	}
	return nil
}

// signals handles the daemon's signals until the connection closes.
func (n *DBusNotifier) signals(ch chan *dbus.Signal) {
	for sig := range ch {
		n.signal(sig)
	}
}

func (n *DBusNotifier) signal(sig *dbus.Signal) {
	if sig == nil {
		return
	}
	switch sig.Name {
	case "org.freedesktop.DBus.NameOwnerChanged":
		if sig.Sender != "org.freedesktop.DBus" || len(sig.Body) < 3 {
			return
		}
		name, _ := sig.Body[0].(string)
		owner, _ := sig.Body[2].(string)
		if name != notifyDest {
			return
		}
		n.mu.Lock()
		same := owner == n.owner
		if !same {
			// The ids of the old daemon mean nothing to the new one.
			n.ids, n.shown = map[string]uint32{}, map[uint32]sentNote{}
		}
		n.mu.Unlock()
		if same {
			return
		}
		_ = n.follow(owner)
		if n.OnOwnerChange != nil {
			n.OnOwnerChange()
		}
	case notifyIface + ".ActionInvoked", notifyIface + ".NotificationClosed":
		n.mu.Lock()
		from := n.owner != "" && sig.Sender == n.owner && sig.Path == notifyPath
		var note sentNote
		var ok bool
		if from && len(sig.Body) >= 2 {
			if id, isID := sig.Body[0].(uint32); isID {
				note, ok = n.shown[id]
				if ok {
					delete(n.shown, id)
					if n.ids[note.id] == id {
						delete(n.ids, note.id)
					}
				}
			}
		}
		n.mu.Unlock()
		if !ok || sig.Name != notifyIface+".ActionInvoked" {
			return
		}
		action, _ := sig.Body[1].(string)
		if n.OnAction != nil {
			n.OnAction(note.link, note.token, action)
		}
	}
}

// Handles reports that notification id goes through this notifier: it has
// buttons, or an earlier one of its pane had.
func (n *DBusNotifier) Handles(id string) bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.panes[id]
}

// Send shows note, in place of the one shown with its id.
func (n *DBusNotifier) Send(note Notification) error {
	actions := []string{"default", ""}
	for _, a := range note.Actions {
		actions = append(actions, a.ID, a.Title)
	}
	body := note.Body
	if n.markup {
		body = markupEscape(body)
	}
	n.mu.Lock()
	n.panes[note.ID] = true
	replaces := n.ids[note.ID]
	n.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	var id uint32
	err := n.conn.Object(notifyDest, notifyPath).CallWithContext(ctx, notifyIface+".Notify", 0,
		n.appName, replaces, "", note.Title, body, actions, map[string]dbus.Variant{}, int32(-1)).Store(&id)
	if err != nil {
		return err
	}
	n.mu.Lock()
	if replaces != 0 && replaces != id {
		delete(n.shown, replaces)
	}
	n.ids[note.ID] = id
	n.shown[id] = sentNote{id: note.ID, link: note.Link, token: note.Token}
	n.mu.Unlock()
	return nil
}

// Remove closes the notification shown with id.
func (n *DBusNotifier) Remove(id string) {
	n.mu.Lock()
	daemonID, ok := n.ids[id]
	n.mu.Unlock()
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	_ = n.conn.Object(notifyDest, notifyPath).CallWithContext(ctx, notifyIface+".CloseNotification", 0, daemonID).Err
}

// Close ends the connection.
func (n *DBusNotifier) Close() {
	n.mu.Lock()
	closed := n.closed
	n.closed = true
	n.mu.Unlock()
	if !closed {
		n.conn.Close()
	}
}

// DaemonBody is body for a notification Wails sends, which hands it to the
// daemon as it is: escaped when the daemon reads markup in it. The daemon is
// asked each time there is something to escape: another may own the name by
// now, and one without buttons has no DBusNotifier. Never for Send, which
// escapes on its own. One that does not answer gets body as it is.
func DaemonBody(body string) string {
	escaped := markupEscape(body)
	if escaped == body {
		return body
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return body
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), busCallTimeout)
	defer cancel()
	var caps []string
	if err := conn.Object(notifyDest, notifyPath).CallWithContext(ctx, notifyIface+".GetCapabilities", 0).Store(&caps); err != nil ||
		!slices.Contains(caps, "body-markup") {
		return body
	}
	return escaped
}

// markupEscape escapes what a daemon with body-markup would read as markup.
func markupEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
