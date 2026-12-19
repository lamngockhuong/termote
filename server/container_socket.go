package main

import (
	"context"
	"net"
)

// The container's server opens one socket of its own for the host's CLI,
// which reaches it with `<runtime> exec <container> termote socket-request`
// (cli_container_request.go) and sends no password. It is the CLI socket
// only: no machine bridge, no desktop socket, and none of what a native
// server's socket dir turns on (claude-hook, plan limits, sign-in links'
// files). A request on it is signed in as one with the password over TCP
// was before (authBasic, full role), never as authLocal: every route only
// the native CLI may use refuses it, as it refused the password. Code
// running in the container can open it, as it could read the password the
// container's environment held before.

const (
	// containerCLISocketName is the socket's name in its dir: cli.sock.
	containerCLISocketName = "cli"
	// containerCLISocketDir is the dir container up names with
	// TERMOTE_CONTAINER_CLI_SOCKET_DIR: in the container's own /tmp, never
	// in the state volume, which outlives the container.
	containerCLISocketDir = "/tmp/termote-cli"
)

// containerCLIKey marks the context of a connection accepted on the
// container's CLI socket; only localSocketConnContext sets it.
type containerCLIKey struct{}

// isContainerCLI reports whether the request arrived on the container's CLI
// socket.
func isContainerCLI(ctx context.Context) bool {
	v, _ := ctx.Value(containerCLIKey{}).(bool)
	return v
}

// containerCLIConn is a connection accepted on the container's CLI socket.
type containerCLIConn struct{ net.Conn }

// containerCLIListener wraps the container's CLI socket's listener so its
// connections can be told apart.
type containerCLIListener struct{ net.Listener }

func (l containerCLIListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &containerCLIConn{c}, nil
}

// containerCLISocketSpec is the container's one socket: required with
// sign-in on, since the host's CLI sends no password over TCP.
func containerCLISocketSpec(cfg serveConfig) localSocketSpec {
	return localSocketSpec{containerCLISocketName, "container's socket for the CLI", "no command of the host's CLI reaches the container", !cfg.NoAuth,
		func(l net.Listener) net.Listener { return containerCLIListener{l} }}
}
