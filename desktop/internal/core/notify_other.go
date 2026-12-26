//go:build !linux

package core

import "errors"

// DBusNotifier is Linux's (notify_linux.go): elsewhere Wails shows every
// notification, with the categories the app registers.
type DBusNotifier struct {
	OnAction      func(link, token, action string)
	OnOwnerChange func()
}

// NewDBusNotifier fails off Linux.
func NewDBusNotifier(string) (*DBusNotifier, error) {
	return nil, errors.New("no D-Bus notifications here")
}

// DaemonBody is body: only Linux's daemons may read markup in it.
func DaemonBody(body string) string { return body }

// Handles is false: no notification goes through it.
func (n *DBusNotifier) Handles(string) bool { return false }

// Send never runs off Linux.
func (n *DBusNotifier) Send(Notification) error { return errors.New("no D-Bus notifications here") }

// Remove does nothing off Linux.
func (n *DBusNotifier) Remove(string) {}

// Close does nothing off Linux.
func (n *DBusNotifier) Close() {}
