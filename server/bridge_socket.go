package main

import (
	"context"
	"net"
	"net/http"
	"path"
	"runtime"
	"strconv"
	"strings"
)

// A native server opens a second socket beside the CLI's: the machine bridge,
// <stateDir>/run/<port>.bridge.sock (Windows: the pipe
// \\.\pipe\termote-<SID>-<port>-bridge), with the same permissions. Another
// Termote reaches it over SSH: the key it installed here may only run
// `termote bridge` (a forced command), which joins its stdin and stdout to
// this socket. A request arriving there signs in as authMachine, never as
// the CLI: it carries the role the other Termote sends (view when it sends
// none), and pairs, revokes or subscribes nothing here.

// bridgeGreeting starts the line `termote bridge` writes before any HTTP
// byte, followed by its version: the other end reads it to tell a bridge
// from a shell that answered instead (a key installed without the forced
// command).
const bridgeGreeting = "TERMOTE-BRIDGE 1 "

// bridgeRoleHeader carries the role of the request the other Termote
// forwards; bridgeOriginAuthHeader how that request signed in there (the
// audit log, and browserOrigin). The other Termote is trusted with its role
// already: one it calls a browser gains nothing it could not type itself.
//
// bridgeOriginByHeader names who asked there: "<instance id>/<who>", who
// being device:<id>, password or cli. It is what the other Termote says, and
// any process of this OS user can open the bridge and say the same: it is
// written down (auditBy), never decided on.
const (
	bridgeRoleHeader       = "X-Termote-Role"
	bridgeOriginAuthHeader = "X-Termote-Origin-Auth"
	bridgeOriginByHeader   = "X-Termote-Origin-By"
	// bridgeOpenAskHeader, on the user's yes to a waiting finish: a question
	// about that job is open on the Termote that forwards it, which the
	// machine's own ledger does not know.
	bridgeOpenAskHeader = "X-Termote-Open-Ask"
)

// bridgeOriginBy is the bridgeOriginByHeader of a request that signed in on
// server instance as a, forwarded with origin (originAuth); "" when there is
// nobody to name.
func bridgeOriginBy(instance string, a authInfo, origin string) string {
	if !instanceIDRe.MatchString(instance) {
		return ""
	}
	switch origin {
	case "password":
		return instance + "/password"
	case "device":
		return instance + "/device:" + a.DeviceID
	case "socket":
		return instance + "/cli"
	}
	return ""
}

// parseOriginBy is v, a bridgeOriginByHeader, when it is well formed and
// agrees with how a signed in there, else "": the audit log never names a
// person for a request that came from a CLI, nor for a view role.
func parseOriginBy(v string, a authInfo) string {
	instance, who, ok := strings.Cut(v, "/")
	if !ok || a.Role != roleFull || !instanceIDRe.MatchString(instance) {
		return ""
	}
	switch a.OriginAuth {
	case "password":
		ok = who == "password"
	case "device":
		id, dev := strings.CutPrefix(who, "device:")
		ok = dev && deviceIDRe.MatchString(id)
	case "socket":
		ok = who == "cli"
	default:
		ok = false
	}
	if !ok {
		return ""
	}
	return v
}

// bridgeSocketName is the name openLocalSocket and dialSocketOS take for the
// bridge of the server on port: <port>.bridge.sock in the socket dir, or the
// pipe termote-<SID>-<port>-bridge.
func bridgeSocketName(port string) string {
	if runtime.GOOS == "windows" {
		return port + "-bridge"
	}
	return port + ".bridge"
}

// dialBridgeServer connects to the bridge of the server on port and checks
// who holds its server end, as dialLocalServer does. Tests replace it.
var dialBridgeServer = func(dir string, port int) (net.Conn, error) {
	return dialSocketOS(dir, bridgeSocketName(strconv.Itoa(port)))
}

// bridgeKey marks the context of a connection accepted on the bridge socket.
// Only localSocketConnContext sets it, from the connection's type.
type bridgeKey struct{}

// isBridge reports whether the request arrived on the bridge socket.
func isBridge(ctx context.Context) bool {
	v, _ := ctx.Value(bridgeKey{}).(bool)
	return v
}

// bridgeConn is a connection accepted on the bridge socket.
type bridgeConn struct{ net.Conn }

// bridgeListener wraps the bridge socket's listener so its connections can
// be told apart from the CLI's and from TCP ones.
type bridgeListener struct{ net.Listener }

func (l bridgeListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &bridgeConn{c}, nil
}

// errMachineForbidden refuses another Termote what only someone holding this
// machine's password, or its CLI, may do.
var errMachineForbidden = &codedError{code: "machine_forbidden", msg: "not available through another Termote", status: http.StatusForbidden}

// originCLIAuth: a bridge request of a full role that another Termote's CLI
// sent, over its local socket (termote agents --machine there): the
// orchestrator on that machine, which may do here what this machine's own
// CLI does with its jobs (their history, worktree, finish, removal once
// finished, an answer under a grant). A browser there never qualifies.
func originCLIAuth(a authInfo) bool {
	return a.Kind == authMachine && a.Role == roleFull && a.OriginAuth == "socket"
}

// originCLI: r arrived on the bridge from another Termote's CLI
// (originCLIAuth).
func originCLI(r *http.Request) bool {
	a, _ := authFrom(r.Context())
	return isBridge(r.Context()) && originCLIAuth(a)
}

// machineForbidden reports whether p (cleaned) is a route a bridge request
// signed in as a never reaches: signing in or out, pairing a device,
// sign-in links, the devices and sign-ins lists with their revokes, Web
// Push, alerts and settings proposals (a machine's are for its own browsers),
// for any role and origin. Of the job ledger: a finish only from the other
// Termote's CLI (originCLIAuth), its env confirm, the user's own finish, the
// grants and a run's
// approval and retry only from a browser signed in there with a full role
// (signedInBrowserOrigin): the user's own decisions, made in a browser, there
// as here. The dispatcher's settings, the schedules and pull request
// triggers, plan limits, the worktree setup and an agent's proposal of one
// are reached: a full client could type the same in a terminal here, and
// their changes take a signed-in browser there (canGrant, planMayChange), a
// schedule's or a trigger's proposal the CLI there (originCLI); proposing a worktree setup
// and turning the dispatcher off without a browser are the local socket's.
func machineForbidden(p string, a authInfo) bool {
	switch p {
	case loginPath, pairPath, loginLinkPath, logoutPath, loginLinksRoute:
		return true
	}
	// An agent's proposal of PWA settings is for this machine's own browsers
	// (the snapshot does not name it to another Termote); so is where this
	// machine's alerts go, the UI debug log of its devices, what keeps this
	// computer awake for its own desktop app, and the networks it trusts.
	for _, prefix := range []string{"/api/mux/devices", "/api/mux/signins", "/api/mux/push", "/api/mux/alerts", "/api/mux/settings", "/api/mux/debug", pendingWorkRoute, lanNetworkRoute} {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	if strings.HasPrefix(p, "/api/mux/dispatch/") {
		return true
	}
	rest, ok := strings.CutPrefix(p, "/api/mux/jobs/")
	if !ok {
		return false
	}
	_, tail, ok := strings.Cut(rest, "/")
	if !ok {
		return false
	}
	browser := a.Role == roleFull && signedInBrowserOrigin(a.OriginAuth)
	switch {
	case rest == "runs/approve":
		// Several runs approved at once: a run's approval all the same.
		return !browser
	case tail == "finish":
		return !originCLIAuth(a)
	case tail == "finish/env", tail == "finish/user", tail == "grants", strings.HasPrefix(tail, "grants/"), tail == "run/approve", tail == "run/retry":
		return !browser
	case strings.HasPrefix(tail, "finish/"), tail == "run" || strings.HasPrefix(tail, "run/"):
		return true
	}
	return false
}

// bridgeAuth signs in a request of the bridge socket as authMachine and
// serves it with inner, the routes without basicAuth: it sits outside
// basicAuth, so it applies when this server runs with --no-auth too. Any
// other request goes on to next. The role is X-Termote-Role (full or view),
// view when missing; the header means nothing on any other connection.
func bridgeAuth(inner, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isBridge(r.Context()) {
			next.ServeHTTP(w, r)
			return
		}
		a := authInfo{Kind: authMachine, Role: roleView}
		switch v := r.Header.Get(bridgeRoleHeader); v {
		case "", string(roleView):
		case string(roleFull):
			a.Role = roleFull
		default:
			jsonError(w, "invalid "+bridgeRoleHeader, http.StatusBadRequest)
			return
		}
		switch v := r.Header.Get(bridgeOriginAuthHeader); v {
		case "password", "device", "none", "basic", "socket":
			a.OriginAuth = v
		}
		a.OriginBy = parseOriginBy(r.Header.Get(bridgeOriginByHeader), a)
		if machineForbidden(path.Clean("/"+r.URL.Path), a) {
			jsonErrorCode(w, errMachineForbidden.code, errMachineForbidden.msg, errMachineForbidden.status)
			return
		}
		serveAs(inner, w, r, a)
	})
}
