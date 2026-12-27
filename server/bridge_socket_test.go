package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// onBridge makes req look as if another Termote sent it over the machine
// bridge: the context mark localSocketConnContext sets, the socket's fixed
// Host, no credentials and none of a browser's headers.
func onBridge(req *http.Request) *http.Request {
	req.Host = localSocketHost
	for _, h := range []string{"Authorization", "Origin", "Sec-Fetch-Site", "Sec-Fetch-Mode", "Sec-Fetch-Dest"} {
		req.Header.Del(h)
	}
	return req.WithContext(context.WithValue(req.Context(), bridgeKey{}, true))
}

// withBridgeRole sets the role header the other Termote sends.
func withBridgeRole(req *http.Request, r string) *http.Request {
	req.Header.Set(bridgeRoleHeader, r)
	return req
}

// newBridgeServer is a server with devices, push, templates and sign-in on
// (or off with noAuth).
func newBridgeServer(t *testing.T, noAuth bool) http.Handler {
	t.Helper()
	cfg := testConfig(t)
	cfg.NoAuth = noAuth
	cfg.DevicesDir = filepath.Join(t.TempDir(), "devices")
	cfg.PushDir = filepath.Join(t.TempDir(), "push")
	cfg.TemplatesDir = filepath.Join(t.TempDir(), "templates")
	h, err := newServeHandler(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// Another Termote never pairs, revokes, signs in or out, makes a sign-in
// link or subscribes to Web Push here, whatever role it sends and whether
// this server signs in or not.
func TestBridgeForbidsPasswordOnlyRoutes(t *testing.T) {
	routes := []struct{ method, path string }{
		{"POST", "/api/mux/devices/pair"},
		{"GET", "/api/mux/devices"},
		{"DELETE", "/api/mux/devices/abc"},
		{"GET", "/api/mux/signins"},
		{"DELETE", "/api/mux/signins"},
		{"DELETE", "/api/mux/signins/abc"},
		{"GET", "/api/mux/push/key"},
		{"POST", "/api/mux/push/subscribe"},
		{"DELETE", "/api/mux/push/subscribe"},
		{"POST", "/api/mux/login-links"},
		{"POST", "/api/mux/logout"},
		{"POST", "/login"},
		{"GET", "/pair"},
		{"POST", "/login/link"},
		{"GET", "/api/mux/devices/../devices"},
		{"POST", "/api/mux/jobs/abc/grants"},
		{"DELETE", "/api/mux/jobs/abc/grants/g1"},
		{"POST", "/api/mux/jobs/abc/finish"},
		{"POST", "/api/mux/jobs/abc/finish/env"},
		{"DELETE", "/api/mux/jobs/abc/finish/env"},
		{"POST", "/api/mux/jobs/abc/finish/user"},
		{"GET", "/api/mux/settings/proposal"},
		{"GET", "/api/mux/alerts/webhook"},
	}
	for _, noAuth := range []bool{false, true} {
		h := newBridgeServer(t, noAuth)
		for _, rt := range routes {
			for _, r := range []string{"full", "view", ""} {
				req := onBridge(apiRequest(rt.method, rt.path, `{}`))
				if r != "" {
					withBridgeRole(req, r)
				}
				rec := serve(h, req)
				if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"machine_forbidden"`) {
					t.Errorf("noAuth=%v %s %s as %q over the bridge: %d %s", noAuth, rt.method, rt.path, r, rec.Code, rec.Body)
				}
			}
		}
	}
}

// The role comes from X-Termote-Role: view without it, an unknown value
// refused, and a view request cannot write; with --no-auth on this server
// too.
func TestBridgeRoleHeader(t *testing.T) {
	for _, noAuth := range []bool{false, true} {
		h := newBridgeServer(t, noAuth)
		write := func(r string) *http.Request {
			req := onBridge(apiRequest("POST", "/api/mux/templates", `{"name":"n`+r+`","text":"t"}`))
			if r != "" {
				withBridgeRole(req, r)
			}
			return req
		}
		if rec := serve(h, write("")); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "view_only") {
			t.Errorf("noAuth=%v write without a role: %d %s, want view_only", noAuth, rec.Code, rec.Body)
		}
		if rec := serve(h, write("view")); rec.Code != http.StatusForbidden {
			t.Errorf("noAuth=%v write as view: %d %s", noAuth, rec.Code, rec.Body)
		}
		if rec := serve(h, write("full")); rec.Code/100 != 2 {
			t.Errorf("noAuth=%v write as full: %d %s", noAuth, rec.Code, rec.Body)
		}
		if rec := serve(h, write("admin")); rec.Code != http.StatusBadRequest {
			t.Errorf("noAuth=%v unknown role: %d, want 400", noAuth, rec.Code)
		}
		if rec := serve(h, onBridge(apiRequest("GET", "/api/mux/snapshot", ""))); rec.Code != http.StatusOK {
			t.Errorf("noAuth=%v snapshot as view: %d %s", noAuth, rec.Code, rec.Body)
		}
	}
}

// Over TCP the role header means nothing: the password still signs the
// request in as full, and without credentials it is asked for them.
func TestBridgeRoleHeaderIgnoredOverTCP(t *testing.T) {
	h := newBridgeServer(t, false)
	req := withBridgeRole(apiRequest("POST", "/api/mux/templates", `{"name":"n","text":"t"}`), "view")
	if rec := serve(h, req); rec.Code/100 != 2 {
		t.Errorf("TCP write with a view header and the password: %d %s", rec.Code, rec.Body)
	}
	anon := withBridgeRole(apiRequest("GET", "/api/mux/snapshot", ""), "full")
	anon.Header.Del("Authorization")
	if rec := serve(h, anon); rec.Code != http.StatusUnauthorized {
		t.Errorf("TCP read with a full header, no credentials: %d, want 401", rec.Code)
	}
}

// The bridge is never the CLI: login-links, which only the CLI may make, is
// refused, and isCLI is false for authMachine.
func TestAuthMachineIsNotCLI(t *testing.T) {
	if isCLI(authInfo{Kind: authMachine, Role: roleFull}) {
		t.Error("authMachine counts as the CLI")
	}
}

// The socket's fixed Host passes hostGuard on the bridge, as on the local
// socket, and not over TCP.
func TestBridgeHostGuard(t *testing.T) {
	h := newBridgeServer(t, false)
	if rec := serve(h, onBridge(apiRequest("GET", "/api/mux/health", ""))); rec.Code != http.StatusOK {
		t.Errorf("health over the bridge: %d %s", rec.Code, rec.Body)
	}
	tcp := apiRequest("GET", "/api/mux/health", "")
	tcp.Host = localSocketHost
	if rec := serve(h, tcp); rec.Code != http.StatusForbidden {
		t.Errorf("TCP naming the socket's host: %d, want 403", rec.Code)
	}
}

// Audit lines name another Termote: ip=machine, by=machine, and how the
// request signed in there.
func TestBridgeAuditNames(t *testing.T) {
	req := onBridge(apiRequest("GET", "/", ""))
	if got := requestIP(req); got != "machine" {
		t.Errorf("requestIP over the bridge = %q", got)
	}
	a := authInfo{Kind: authMachine, Role: roleView, OriginAuth: "device"}
	if got := auditBy(a); got != "machine" {
		t.Errorf("auditBy(machine) = %q", got)
	}
	by, via := auditWho(req.WithContext(withAuth(req.Context(), a)))
	if by != "machine" || via != "machine:device" {
		t.Errorf("auditWho = %q %q", by, via)
	}
	a.OriginAuth = ""
	if _, via := auditWho(req.WithContext(withAuth(req.Context(), a))); via != "machine" {
		t.Errorf("auditWho without origin = %q", via)
	}
}

// Only the origin values the other Termote may send are kept.
func TestBridgeOriginAuthHeader(t *testing.T) {
	var got authInfo
	h := bridgeAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = authFrom(r.Context())
	}), http.NotFoundHandler())
	for v, want := range map[string]string{"password": "password", "device": "device", "none": "none", "basic": "basic", "socket": "socket", "cli": "", "": ""} {
		req := onBridge(apiRequest("GET", "/api/mux/snapshot", ""))
		req.Header.Set(bridgeOriginAuthHeader, v)
		serve(h, req)
		if got.Kind != authMachine || got.OriginAuth != want {
			t.Errorf("origin %q: %+v, want %q", v, got, want)
		}
	}
}

// Who asked on the other Termote is kept only when well formed, from a full
// role, and in agreement with how it signed in there; anything else is
// "machine" in the audit log, never an error.
func TestBridgeOriginByHeader(t *testing.T) {
	const inst, dev = "0123456789abcdef", "fedcba9876543210"
	var got authInfo
	h := bridgeAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = authFrom(r.Context())
	}), http.NotFoundHandler())
	for _, c := range []struct{ role, origin, by, want string }{
		{"full", "password", inst + "/password", "machine:" + inst + "/password"},
		{"full", "device", inst + "/device:" + dev, "machine:" + inst + "/device:" + dev},
		{"full", "socket", inst + "/cli", "machine:" + inst + "/cli"},
		// An older Termote names nobody
		{"full", "password", "", "machine"},
		// Not what the origin says
		{"full", "socket", inst + "/password", "machine"},
		{"full", "socket", inst + "/device:" + dev, "machine"},
		{"full", "password", inst + "/device:" + dev, "machine"},
		{"full", "device", inst + "/password", "machine"},
		{"full", "none", inst + "/password", "machine"},
		{"full", "basic", inst + "/password", "machine"},
		{"full", "", inst + "/password", "machine"},
		// A view role
		{"view", "device", inst + "/device:" + dev, "machine"},
		// Malformed
		{"full", "password", "password", "machine"},
		{"full", "password", "x/password", "machine"},
		{"full", "password", inst + "/password/x", "machine"},
		{"full", "password", inst + "/password\n", "machine"},
		{"full", "device", inst + "/device:", "machine"},
		{"full", "device", inst + "/" + dev, "machine"},
		{"full", "device", inst + "/device:" + dev + "0", "machine"},
	} {
		req := onBridge(apiRequest("GET", "/api/mux/snapshot", ""))
		req.Header.Set(bridgeRoleHeader, c.role)
		req.Header.Set(bridgeOriginAuthHeader, c.origin)
		req.Header.Set(bridgeOriginByHeader, c.by)
		if rec := serve(h, req); rec.Code != http.StatusOK || auditBy(got) != c.want {
			t.Errorf("%+v: %d, by %q", c, rec.Code, auditBy(got))
		}
	}
	// Named on the bridge only
	req := apiRequest("GET", "/api/mux/snapshot", "")
	req.Header.Set(bridgeOriginByHeader, inst+"/password")
	got = authInfo{}
	serve(bridgeAuth(http.NotFoundHandler(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got, _ = authFrom(r.Context()) })), req)
	if got.OriginBy != "" {
		t.Errorf("read off the bridge: %+v", got)
	}
}

func TestBridgeOriginBy(t *testing.T) {
	const inst = "0123456789abcdef"
	a := authInfo{Kind: authDevice, DeviceID: "fedcba9876543210"}
	for _, c := range []struct{ inst, origin, want string }{
		{inst, "password", inst + "/password"},
		{inst, "device", inst + "/device:fedcba9876543210"},
		{inst, "socket", inst + "/cli"},
		{inst, "none", ""},
		{inst, "basic", ""},
		{inst, "", ""},
		{"", "password", ""},
	} {
		if got := bridgeOriginBy(c.inst, a, c.origin); got != c.want {
			t.Errorf("%+v = %q", c, got)
		}
	}
}

// Only a connection the bridge's listener accepted is marked as the bridge,
// and never as the CLI's local socket.
func TestBridgeConnContext(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	ctx := localSocketConnContext(context.Background(), &bridgeConn{a})
	if !isBridge(ctx) || isLocalSocket(ctx) {
		t.Errorf("bridge conn: bridge %v, local %v", isBridge(ctx), isLocalSocket(ctx))
	}
	ctx = localSocketConnContext(context.Background(), &localSocketConn{a})
	if isBridge(ctx) {
		t.Error("a local socket connection was marked as the bridge")
	}
	if isBridge(localSocketConnContext(context.Background(), a)) {
		t.Error("a plain connection was marked as the bridge")
	}
}

type failListener struct{ net.Listener }

func (failListener) Accept() (net.Conn, error) { return nil, errors.New("accept failed") }

func TestBridgeListenerAccept(t *testing.T) {
	if _, err := (bridgeListener{failListener{}}).Accept(); err == nil {
		t.Error("an accept error was swallowed")
	}
}

func TestBridgeSocketName(t *testing.T) {
	want := "7680.bridge"
	if runtime.GOOS == "windows" {
		want = "7680-bridge"
	}
	if got := bridgeSocketName("7680"); got != want {
		t.Errorf("bridgeSocketName = %q, want %q", got, want)
	}
}

func TestMachineForbidden(t *testing.T) {
	cli := authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "socket"}
	for p, want := range map[string]bool{
		"/api/mux/devices":      true,
		"/api/mux/devicesx":     false,
		"/api/mux/push":         true,
		"/api/mux/debug/ui":     true,
		"/api/mux/debugx":       false,
		"/api/mux/pushed":       false,
		"/api/mux/signins/x":    true,
		"/api/mux/snapshot":     false,
		"/api/mux/stream-token": false,
		// Plan limits are a full client's through the bridge; a change
		// takes a signed-in browser there (planMayChange), and the report
		// answers 404 off the local socket.
		"/api/mux/plan-limits":            false,
		"/api/mux/plan-limits/consent":    false,
		"/api/mux/plan-limits/statusline": false,
		"/api/mux/plan-limits/refresh":    false,
		"/api/mux/plan-limits/report":     false,
		"/api/mux/usage":                  false,
		// The other Termote's CLI finishes a job, never gives a grant or
		// confirms a finish.
		"/api/mux/jobs/abc/grants":      true,
		"/api/mux/jobs/abc/grants/g1":   true,
		"/api/mux/jobs/abc/finish":      false,
		"/api/mux/jobs/abc/finish/env":  true,
		"/api/mux/jobs/abc/finish/user": true,
		"/api/mux/jobs/abc/finish/x":    true,
		"/api/mux/jobs/abc/finishx":     false,
		"/api/mux/jobs/abc/ci":          false,
		"/api/mux/jobs/abc/event":       false,
		// A run's approval and retry are a signed-in browser's; the
		// dispatcher's settings decide by method (canGrant for a change),
		// and turning it off here is the local socket's.
		"/api/mux/jobs/abc/run/approve": true,
		"/api/mux/jobs/abc/run/retry":   true,
		"/api/mux/jobs/runs/approve":    true,
		"/api/mux/jobs/abc/run":         true,
		"/api/mux/jobs/abc/runner":      false,
		"/api/mux/jobs/abc/run/x":       true,
		"/api/mux/jobs/abc/run/start":   true,
		"/api/mux/dispatch":             false,
		"/api/mux/dispatch/off":         true,
		"/api/mux/dispatch/x":           true,
		"/api/mux/dispatched":           false,
		// What keeps this computer awake is for its own desktop app.
		"/api/mux/pending-work": true,
		// So do the schedules, their proposals and the pull request triggers.
		"/api/mux/schedules":                      false,
		"/api/mux/schedules/abc":                  false,
		"/api/mux/schedules/abc/missed":           false,
		"/api/mux/schedule-preview":               false,
		"/api/mux/schedule-proposals":             false,
		"/api/mux/schedule-proposals/abc":         false,
		"/api/mux/pr-triggers":                    false,
		"/api/mux/pr-triggers/abc":                false,
		"/api/mux/pr-triggers/legacy":             false,
		"/api/mux/pr-triggers/abc/reviewers":      false,
		"/api/mux/pr-trigger-proposals/reviewers": false,
		"/api/mux/pr-triggers/default-base":       false,
		"/api/mux/pr-trigger-proposals":           false,
		"/api/mux/pr-trigger-proposals/abc":       false,
		"/api/mux/pr-trigger-authors":             false,
		"/api/mux/pr-trigger-matches":             false,
		"/api/mux/settings/proposal":              true,
		"/api/mux/alerts/webhook":                 true,
		// The worktree setup, an agent's proposal of one and the reads of a
		// review's files, the backend's update and the extra flags: their
		// handlers decide.
		"/api/mux/worktree-setup/proposal":       false,
		"/api/mux/worktree-setup/proposal/apply": false,
		"/api/mux/asks/Q1/files/content":         false,
		"/api/mux/asks/Q1/files/raw":             false,
		"/api/mux/mux-update":                    false,
		"/api/mux/gate":                          false,
		"/api/mux/gate/slots":                    false,
		"/api/mux/agent-start-flags":             false,
		"/api/mux/cli-start-mode":                false,
		"/api/mux/worktree-setup":                false,
		"/api/mux/worktree-setup/runs/x/log":     false,
	} {
		if got := machineForbidden(p, cli); got != want {
			t.Errorf("machineForbidden(%q) = %v", p, got)
		}
	}
}

// A finish passes only from the other Termote's CLI with a full role; the
// grants, a finish's confirm and a run's approval and retry only from a full
// browser signed in there. The dispatcher's settings are reached by all: its
// handler decides.
func TestMachineForbiddenJobRoutesByOrigin(t *testing.T) {
	for _, c := range []struct {
		role, origin        string
		finish, grants, env bool // reached
	}{
		{"full", "socket", true, false, false},
		{"view", "socket", false, false, false},
		{"full", "password", false, true, true},
		{"full", "device", false, true, true},
		{"view", "password", false, false, false},
		{"view", "device", false, false, false},
		{"full", "none", false, false, false},
		{"full", "basic", false, false, false},
		{"full", "", false, false, false},
	} {
		a := authInfo{Kind: authMachine, Role: role(c.role), OriginAuth: c.origin}
		for p, want := range map[string]bool{
			"/api/mux/jobs/abc/finish":      c.finish,
			"/api/mux/jobs/abc/grants":      c.grants,
			"/api/mux/jobs/abc/grants/g1":   c.grants,
			"/api/mux/jobs/abc/finish/env":  c.env,
			"/api/mux/jobs/abc/finish/user": c.env,
			"/api/mux/jobs/abc/run/approve": c.grants,
			"/api/mux/jobs/abc/run/retry":   c.grants,
			"/api/mux/jobs/runs/approve":    c.grants,
			"/api/mux/jobs/abc/run/x":       false,
			"/api/mux/jobs/abc/run/start":   false,
			"/api/mux/dispatch":             true,
			"/api/mux/dispatch/off":         false,
			"/api/mux/devices":              false,
			loginPath:                       false,
		} {
			if got := !machineForbidden(p, a); got != want {
				t.Errorf("%s %q: %s reached = %v", c.role, c.origin, p, got)
			}
		}
	}
}

// The check runs once the role and the origin are read, before any handler.
func TestBridgeAuthForbidsByOrigin(t *testing.T) {
	reached := false
	h := bridgeAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }), http.NotFoundHandler())
	for _, c := range []struct {
		role, origin    string
		finish, approve int
	}{
		{"full", "socket", http.StatusOK, http.StatusForbidden},
		{"view", "socket", http.StatusForbidden, http.StatusForbidden},
		{"full", "password", http.StatusForbidden, http.StatusOK},
		{"full", "device", http.StatusForbidden, http.StatusOK},
		{"view", "device", http.StatusForbidden, http.StatusForbidden},
		{"full", "none", http.StatusForbidden, http.StatusForbidden},
		{"full", "basic", http.StatusForbidden, http.StatusForbidden},
		{"full", "", http.StatusForbidden, http.StatusForbidden},
		{"", "socket", http.StatusForbidden, http.StatusForbidden},
	} {
		for path, want := range map[string]int{"finish": c.finish, "run/approve": c.approve, "run/retry": c.approve} {
			reached = false
			req := onBridge(apiRequest(http.MethodPost, "/api/mux/jobs/abc/"+path, "{}"))
			req.Header.Set(bridgeRoleHeader, c.role)
			req.Header.Set(bridgeOriginAuthHeader, c.origin)
			rec := serve(h, req)
			if got := map[bool]int{true: http.StatusOK, false: rec.Code}[reached]; got != want {
				t.Errorf("%q %q %s: %d %s", c.role, c.origin, path, rec.Code, rec.Body)
			}
		}
	}
}

// canGrant takes another Termote's full browser signed in there, never its
// view role, its CLI, Basic auth, a server without sign-in there or an
// older Termote naming no origin; the job ledger's grants and a finish's
// confirm take the same.
func TestCanGrantOverTheBridge(t *testing.T) {
	for _, c := range []struct {
		role, origin string
		want         bool
	}{
		{"full", "password", true},
		{"full", "device", true},
		{"view", "password", false},
		{"view", "device", false},
		{"full", "none", false},
		{"full", "basic", false},
		{"full", "socket", false},
		{"full", "", false},
	} {
		req := onBridge(apiRequest(http.MethodGet, "/api/mux/jobs", ""))
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authMachine, Role: role(c.role), OriginAuth: c.origin}))
		if got := canGrant(req); got != c.want {
			t.Errorf("canGrant(%s, %q) = %v", c.role, c.origin, got)
		}
	}
	for kind, want := range map[authKind]bool{authSession: true, authDevice: true, authBasic: false, authLocal: false} {
		req := apiRequest(http.MethodGet, "/api/mux/jobs", "")
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: kind, Role: roleFull}))
		if canGrant(req) != want {
			t.Errorf("kind %v: canGrant %v", kind, canGrant(req))
		}
	}
	if req := onLocalSocket(apiRequest(http.MethodGet, "/api/mux/jobs", "")); canGrant(req) {
		t.Error("the local socket may grant")
	}
}

// The grants and a finish's env confirm are refused by their handlers too,
// without machineForbidden, to any request of another Termote but a full
// browser signed in there, which the handlers take as one here.
func TestJobGrantsOverTheBridgeByHandler(t *testing.T) {
	jt := newJobsTest(t)
	id := jt.create(map[string]any{"title": "Parser"})["id"].(string)
	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/mux/jobs/" + id + "/grants"},
		{http.MethodDelete, "/api/mux/jobs/" + id + "/grants/g1"},
		{http.MethodPost, "/api/mux/jobs/" + id + "/finish/env"},
		{http.MethodPost, "/api/mux/jobs/" + id + "/finish/user"},
	}
	pwaOnly := func(code any) bool {
		return code == "grant_pwa_only" || code == "finish_env_pwa_only" || code == "finish_user_pwa_only"
	}
	for _, as := range []string{"bridge-full:socket", "bridge-full:basic", "bridge-full:none", "bridge-full:"} {
		for _, rt := range routes {
			code, out := jt.do(as, rt.method, rt.path, map[string]any{"kind": "edit", "minutes": 10})
			if code != http.StatusForbidden || !pwaOnly(out["code"]) {
				t.Errorf("%s %s from %s = %d %v", rt.method, rt.path, as, code, out)
			}
		}
	}
	for _, as := range []string{"bridge-full:password", "bridge-full:device"} {
		for _, rt := range routes {
			if _, out := jt.do(as, rt.method, rt.path, map[string]any{"kind": "edit", "minutes": 10}); pwaOnly(out["code"]) {
				t.Errorf("%s %s from %s refused: %v", rt.method, rt.path, as, out)
			}
		}
		if code, out := jt.do(as, http.MethodGet, "/api/mux/jobs", nil); code != http.StatusOK || out["canGrant"] != true {
			t.Errorf("list from %s = %d %v", as, code, out)
		}
	}
	if code, out := jt.do("bridge-full:socket", http.MethodGet, "/api/mux/jobs", nil); code != http.StatusOK || out["canGrant"] != false {
		t.Errorf("list from the CLI there = %d %v", code, out)
	}
}
