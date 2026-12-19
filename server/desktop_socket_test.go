package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// onDesktop makes req look as if the desktop app sent it over the desktop
// socket: the context mark localSocketConnContext sets, the socket's fixed
// Host, and on a write the Origin and Sec-Fetch-Site a same-origin page
// sends, which the app's proxy sets. Credentials are left to the caller.
func onDesktop(req *http.Request) *http.Request {
	req.Host = desktopSocketHost
	req.Header.Del("Authorization")
	if req.Header.Get("Origin") != "" {
		req.Header.Set("Origin", "http://"+desktopSocketHost)
	}
	return req.WithContext(context.WithValue(req.Context(), desktopKey{}, true))
}

// newDesktopServer is a server with devices, jobs and push, sign-in on (or
// off with noAuth).
func newDesktopServer(t *testing.T, noAuth bool) http.Handler {
	t.Helper()
	cfg := testConfig(t)
	cfg.NoAuth = noAuth
	cfg.DevicesDir = filepath.Join(t.TempDir(), "devices")
	cfg.PushDir = filepath.Join(t.TempDir(), "push")
	cfg.JobsDir = filepath.Join(t.TempDir(), "jobs")
	h, hub, _, err := buildServer(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	return h
}

// pairOverDesktop redeems a code made with role r through the desktop
// socket, the way the app's pair page does, and returns the device cookie.
func pairOverDesktop(t *testing.T, h http.Handler, r string) *http.Cookie {
	t.Helper()
	code := makePairCode(t, h, `{"role":"`+r+`","name":"Desktop"}`)["code"].(string)
	rec := postPair(h, url.Values{"code": {code}}, func(req *http.Request) {
		*req = *onDesktop(req)
		req.Header.Set("Origin", "http://"+desktopSocketHost)
	})
	c := deviceCookieOf(rec)
	if rec.Code != http.StatusSeeOther || c == nil {
		t.Fatalf("pair over the desktop socket: %d %s", rec.Code, rec.Body)
	}
	return c
}

// jobsAs reads GET /api/mux/jobs and returns the status and canGrant.
func jobsAs(t *testing.T, h http.Handler, req *http.Request) (int, any) {
	t.Helper()
	rec := serve(h, req)
	if rec.Code != http.StatusOK {
		return rec.Code, nil
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return rec.Code, out["canGrant"]
}

// The desktop socket is a transport only: over TCP, the CLI's socket, the
// bridge and the desktop socket, with no credentials, a password session and
// a full device paired over the desktop socket, each request signs in as it
// would over TCP, except on the CLI's socket (always the CLI) and the bridge
// (another Termote). Only a signed-in browser or device can grant.
func TestDesktopSocketRouteTable(t *testing.T) {
	for _, noAuth := range []bool{false, true} {
		h := newDesktopServer(t, noAuth)
		var session, device *http.Cookie
		if !noAuth {
			session = signIn(t, h, "Mozilla/5.0")
			device = pairOverDesktop(t, h, "full")
		}
		transports := map[string]func(*http.Request) *http.Request{
			"tcp":     func(r *http.Request) *http.Request { return r },
			"cli":     onLocalSocket,
			"bridge":  func(r *http.Request) *http.Request { return withBridgeRole(onBridge(r), "full") },
			"desktop": onDesktop,
		}
		type row struct {
			code     int
			canGrant any
		}
		want := map[string]map[string]row{
			"tcp":     {"none": {401, nil}, "session": {200, true}, "device": {200, true}},
			"cli":     {"none": {200, false}, "session": {200, false}, "device": {200, false}},
			"bridge":  {"none": {200, false}, "session": {200, false}, "device": {200, false}},
			"desktop": {"none": {401, nil}, "session": {200, true}, "device": {200, true}},
		}
		if noAuth {
			for tr := range want {
				want[tr] = map[string]row{"none": {200, false}}
			}
		}
		for tr, on := range transports {
			for auth, w := range want[tr] {
				req := apiRequest("GET", "/api/mux/jobs", "")
				req.Header.Del("Authorization")
				switch auth {
				case "session":
					req.AddCookie(session)
				case "device":
					req.AddCookie(device)
				}
				code, grant := jobsAs(t, h, on(req))
				if code != w.code || grant != w.canGrant {
					t.Errorf("noAuth=%v %s %s: %d canGrant %v, want %d %v", noAuth, tr, auth, code, grant, w.code, w.canGrant)
				}
			}
		}
	}
}

// Over the desktop socket nothing signs in by connection: the auth basicAuth
// gives is the one TCP gets for the same credentials, never the CLI's
// authLocal; a device or a session is never the CLI.
func TestDesktopSocketAuthKinds(t *testing.T) {
	var got authInfo
	var signed bool
	capture := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, signed = authFrom(r.Context())
		if canGrant(r) != (got.Kind == authSession || got.Kind == authDevice) {
			t.Errorf("canGrant %v for %+v", canGrant(r), got)
		}
	})
	h := newBasicAuth("admin", hashVerifier(testHash("secret")), nil, nil, authOpts{}, capture)
	req := onDesktop(apiRequest("GET", "/api/mux/snapshot", ""))
	if rec := serve(h, req); rec.Code != http.StatusUnauthorized {
		t.Errorf("no credentials on the desktop socket: %d", rec.Code)
	}
	signed = false
	req = onDesktop(apiRequest("GET", "/api/mux/snapshot", ""))
	req.SetBasicAuth("admin", "secret")
	serve(h, req)
	if !signed || got.Kind != authBasic {
		t.Errorf("Basic auth on the desktop socket: %+v %v, want authBasic as over TCP", got, signed)
	}
}

// The desktop socket's fixed Host passes hostGuard on that socket only: not
// over TCP (even when --allow-host names it), the CLI's socket or the
// bridge; and the CLI's fixed Host is refused on the desktop socket.
func TestDesktopHostGuard(t *testing.T) {
	h := newDesktopServer(t, true)
	if rec := serve(h, onDesktop(apiRequest("GET", "/api/mux/health", ""))); rec.Code != http.StatusOK {
		t.Errorf("health over the desktop socket: %d %s", rec.Code, rec.Body)
	}
	allowed := parseAllowedHosts(desktopSocketHost, false)
	tcp := apiRequest("GET", "/api/mux/health", "")
	for name, req := range map[string]*http.Request{
		"tcp":    tcp,
		"cli":    onLocalSocket(apiRequest("GET", "/api/mux/health", "")),
		"bridge": onBridge(apiRequest("GET", "/api/mux/health", "")),
	} {
		if allowed.allows(req, desktopSocketHost) {
			t.Errorf("%s allows the desktop Host", name)
		}
	}
	tcp.Host = desktopSocketHost
	if rec := serve(h, tcp); rec.Code != http.StatusForbidden {
		t.Errorf("TCP naming the desktop Host: %d, want 403", rec.Code)
	}
	cli := onDesktop(apiRequest("GET", "/api/mux/health", ""))
	cli.Host = localSocketHost
	if rec := serve(h, cli); rec.Code != http.StatusForbidden {
		t.Errorf("the desktop socket naming the CLI's Host: %d, want 403", rec.Code)
	}
	// A write the app's proxy sends passes writeGuard with the app's
	// origin; another origin is refused as over TCP.
	ok := onDesktop(apiRequest("POST", "/api/mux/tabs", `{"groupId":"g"}`))
	if rec := serve(h, ok); rec.Code == http.StatusForbidden {
		t.Errorf("a same-origin write over the desktop socket: %d %s", rec.Code, rec.Body)
	}
	bad := onDesktop(apiRequest("POST", "/api/mux/tabs", `{"groupId":"g"}`))
	bad.Header.Set("Origin", "http://evil.example")
	if rec := serve(h, bad); rec.Code != http.StatusForbidden {
		t.Errorf("a foreign origin over the desktop socket: %d", rec.Code)
	}
}

// Audit lines and the login rate limit name the desktop socket as one
// client of its own.
func TestDesktopRequestIP(t *testing.T) {
	req := onDesktop(apiRequest("GET", "/", ""))
	if got := requestIP(req); got != "desktop" {
		t.Errorf("requestIP over the desktop socket = %q", got)
	}
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	req.Header.Set("Tailscale-User-Login", "someone@example.com")
	for _, o := range []authOpts{{Tailnet: true, ProxyHeader: "X-Forwarded-For"}, {ProxyHeader: "X-Forwarded-For", ProxyAnySource: true}} {
		if got := rateKey(req, o); got != "desktop" {
			t.Errorf("rateKey over the desktop socket with %+v = %q", o, got)
		}
	}
}

// Failed logins on the desktop socket count against that socket, not
// against a TCP client: five failures block it, and TCP still signs in.
func TestDesktopLoginRateLimit(t *testing.T) {
	h := newDesktopServer(t, false)
	bad := url.Values{"username": {"admin"}, "password": {"wrong"}}
	onSocket := func(req *http.Request) {
		*req = *onDesktop(req)
		req.Header.Set("Origin", "http://"+desktopSocketHost)
	}
	for range authMaxFailures {
		postLogin(h, bad, onSocket)
	}
	good := url.Values{"username": {"admin"}, "password": {"secret"}}
	if rec := postLogin(h, good, onSocket); rec.Code != http.StatusTooManyRequests {
		t.Errorf("sign-in on a blocked desktop socket: %d", rec.Code)
	}
	rec := postLogin(h, good, func(r *http.Request) { r.Host = "localhost:7680"; r.RemoteAddr = "192.0.2.9:4444" })
	if rec.Code != http.StatusSeeOther {
		t.Errorf("TCP sign-in after the desktop socket was blocked: %d %s", rec.Code, rec.Body)
	}
}

// Only a connection the desktop socket's listener accepted is marked, and
// never as the CLI's socket or the bridge.
func TestDesktopConnContext(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	ctx := localSocketConnContext(context.Background(), &desktopConn{a})
	if !isDesktopSocket(ctx) || isLocalSocket(ctx) || isBridge(ctx) {
		t.Errorf("desktop conn: desktop %v, local %v, bridge %v", isDesktopSocket(ctx), isLocalSocket(ctx), isBridge(ctx))
	}
	for _, c := range []net.Conn{&localSocketConn{a}, &bridgeConn{a}, a} {
		if isDesktopSocket(localSocketConnContext(context.Background(), c)) {
			t.Errorf("%T was marked as the desktop socket", c)
		}
	}
}

func TestDesktopListenerAccept(t *testing.T) {
	if _, err := (desktopListener{failListener{}}).Accept(); err == nil {
		t.Error("an accept error was swallowed")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		if c, err := net.Dial("tcp", ln.Addr().String()); err == nil {
			c.Close()
		}
	}()
	c, err := (desktopListener{ln}).Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, ok := c.(*desktopConn); !ok {
		t.Errorf("accepted %T, want *desktopConn", c)
	}
}

func TestDesktopSocketName(t *testing.T) {
	want := "7680.desktop"
	if runtime.GOOS == "windows" {
		want = "7680-desktop"
	}
	if got := desktopSocketName("7680"); got != want {
		t.Errorf("desktopSocketName = %q, want %q", got, want)
	}
	if !strings.HasPrefix(desktopGreeting, "TERMOTE-DESKTOP 1 ") {
		t.Errorf("greeting %q", desktopGreeting)
	}
}
