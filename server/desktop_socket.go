package main

import (
	"context"
	"net"
	"runtime"
	"strconv"
)

// A native server opens a third socket beside the CLI's and the machine
// bridge's: the desktop socket, <stateDir>/run/<port>.desktop.sock (Windows:
// the pipe \\.\pipe\termote-<SID>-<port>-desktop), with the same permissions.
// The desktop app reaches it through `termote desktop-link`, natively or
// through wsl.exe, so it needs no TCP port.
//
// It is a transport only: a request arriving there signs in exactly as one
// over TCP does (a password session, a paired device, or nothing with
// --no-auth), never as the CLI (authLocal) and never as another termote
// (authMachine). The app pairs once as a full device. Any process of the
// same OS user can open the socket, so signing it in by connection would let
// an agent approve its own grants, proposals and dialogs, which the server
// refuses to the CLI's socket on purpose (canGrant). The mark it puts on a
// connection serves the Host check, the audit log, the login rate limit and
// the event feed only.

// desktopSocketHost is the Host of every request the desktop app sends;
// hostGuard accepts it on the desktop socket only.
const desktopSocketHost = "termote.desktop"

// desktopGreeting starts the line `termote desktop-link` writes before
// anything else, followed by its version: the app reads it to tell the link
// from a shell or a wsl.exe error that answered instead.
const desktopGreeting = "TERMOTE-DESKTOP 1 "

// desktopSocketName is the name openLocalSocket and dialSocketOS take for the
// desktop socket of the server on port: <port>.desktop.sock in the socket
// dir, or the pipe termote-<SID>-<port>-desktop.
func desktopSocketName(port string) string {
	if runtime.GOOS == "windows" {
		return port + "-desktop"
	}
	return port + ".desktop"
}

// dialDesktopServer connects to the desktop socket of the server on port and
// checks who holds its server end, as dialLocalServer does. Tests replace it.
var dialDesktopServer = func(dir string, port int) (net.Conn, error) {
	return dialSocketOS(dir, desktopSocketName(strconv.Itoa(port)))
}

// desktopKey marks the context of a connection accepted on the desktop
// socket. Only localSocketConnContext sets it, from the connection's type.
type desktopKey struct{}

// isDesktopSocket reports whether the request arrived on the desktop socket.
func isDesktopSocket(ctx context.Context) bool {
	v, _ := ctx.Value(desktopKey{}).(bool)
	return v
}

// desktopConn is a connection accepted on the desktop socket.
type desktopConn struct{ net.Conn }

// desktopListener wraps the desktop socket's listener so its connections
// can be told apart from the CLI's, the bridge's and TCP ones.
type desktopListener struct{ net.Listener }

func (l desktopListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &desktopConn{c}, nil
}
