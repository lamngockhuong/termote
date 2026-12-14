package main

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// When a port the user did not choose is in use, start, restart and
// container up move to another one and keep it: the default port, then the
// default plus 10000 to 40000, then one the OS assigns. A port the user gave
// with --port (now or before) is never moved: something may point at it.

// portStep is how far apart the fallback candidates are.
const portStep = 10000

// Package variables so tests can stand in for the network.
var (
	portFreeFunc = portFree
	osPortFunc   = osAssignedPort
)

// portCandidates are the ports tried in order before the OS picks one: def,
// then def+10000 to def+40000, without those above 65535.
func portCandidates(def int) []int {
	var ports []int
	for i := range 5 {
		if p := def + i*portStep; p <= 65535 {
			ports = append(ports, p)
		}
	}
	return ports
}

// osAssignedPort is a port the OS hands out for bind, released again.
func osAssignedPort(bind string) (int, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort(bind, "0"))
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// pickPort is the port to use instead of current, which is in use: the first
// free candidate of def other than current, else one the OS assigns. skip
// rules a port out (nil: none). Like every check of a free port, it only
// says the port was free now: the server binds it later.
func pickPort(bind string, current, def int, skip func(int) bool) (int, error) {
	ruled := func(p int) bool { return p == current || skip != nil && skip(p) }
	tried := []string{strconv.Itoa(current)}
	for _, p := range portCandidates(def) {
		if ruled(p) {
			continue
		}
		if portFreeFunc(bind, p) == nil {
			return p, nil
		}
		tried = append(tried, strconv.Itoa(p))
	}
	p, err := osPortFunc(bind)
	if err == nil && !ruled(p) {
		return p, nil
	}
	return 0, fmt.Errorf("ports %s are in use and no other port is free; stop what holds one or choose --port", strings.Join(tried, ", "))
}

// autoPortAllowed: a port may move when the user did not pin it and nothing
// outside Termote points at it. A Cloudflare Tunnel or a proxy on this
// machine is set up with the port, so moving it would break that.
func autoPortAllowed(pinned bool, p proxyFlags) bool {
	return !pinned && p.cloudflare == "" && p.proxyHeader == ""
}

// otherUserHolds refuses to move off port unless every listener seen on it
// is this user's (or root/SYSTEM's): links, bookmarks, the installed app and
// phones still open that port, and would reach another user's listener
// (cookies are not bound to a port). A listener nobody can see counts as
// another user's: unprivileged lsof on macOS shows only this user's. The
// user then decides: stop it, or choose --port.
func otherUserHolds(port int) error {
	switch listenerOwnerOf(port) {
	case listenerTrustedOwner:
		return nil
	case listenerOtherOwner:
		return fmt.Errorf("port %d is held by a process of another user; it is not moved to a free one, since links, bookmarks and the installed app still open that port and would reach it: stop that program, or choose --port", port)
	}
	return fmt.Errorf("port %d is in use, and which user holds it cannot be told; it is not moved to a free one, since links, bookmarks and the installed app still open that port: stop that program, or choose --port", port)
}

// portMoveNote is the line saying the port moved.
func portMoveNote(prev, port int) string {
	return fmt.Sprintf("Port %d is in use; using %d. Pin one with --port <port>", prev, port)
}

// portFlag is --port: a port number, which pins the port, or auto, which
// lets it move again.
type portFlag struct {
	port *int
	auto *bool
}

func (f portFlag) String() string {
	if f.port == nil {
		return ""
	}
	if f.auto != nil && *f.auto {
		return "auto"
	}
	return strconv.Itoa(*f.port)
}

func (f portFlag) Set(s string) error {
	if s == "auto" {
		*f.port, *f.auto = 0, true
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 65535 {
		return fmt.Errorf("invalid port %q (use a port number, or auto)", s)
	}
	*f.port, *f.auto = n, false
	return nil
}

// mergePort is the port and whether it is pinned, from --port (given: set)
// and the saved port. A number pins it; auto unpins it and keeps a saved
// port that was not pinned; without --port the saved choice stays. 0 stands
// for the default port.
func mergePort(port int, auto, set bool, savedPort int, savedPinned bool) (int, bool) {
	switch {
	case set && !auto:
		return port, true
	case auto:
		if savedPort != 0 && !savedPinned {
			return savedPort, false
		}
		return 0, false
	case savedPort != 0:
		return savedPort, savedPinned
	}
	return 0, false
}
