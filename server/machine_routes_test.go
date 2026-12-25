package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/http/httputil"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStripMachineHeaders(t *testing.T) {
	h := http.Header{}
	for _, k := range []string{"Cookie", "Authorization", "Origin", "Referer", "Forwarded", "Sec-Fetch-Site", "Sec-Fetch-Mode",
		"X-Termote-Role", "X-Termote-Origin-Auth", "X-Forwarded-For", "X-Forwarded-Proto", "CF-Connecting-IP", "X-Real-Ip", "X-Client"} {
		h.Set(k, "v")
	}
	h.Set("Content-Type", "application/json")
	h.Set("Sec-WebSocket-Key", "k")
	stripMachineHeaders(h, "X-Client")
	if len(h) != 2 || h.Get("Content-Type") == "" || h.Get("Sec-WebSocket-Key") == "" {
		t.Errorf("left: %v", h)
	}
}

func TestMachineProxyHelpers(t *testing.T) {
	for err, code := range map[error]string{errMachineUnauthorized: "machine_unauthorized", errMachineHostKey: "machine_unauthorized",
		errMachineIncompatible: "machine_incompatible", errMachineOffline: "machine_offline", errors.New("x"): "machine_offline"} {
		if got := machineErrorCode(err); got.code != code || got.status != http.StatusBadGateway {
			t.Errorf("machineErrorCode(%v) = %+v", err, got)
		}
	}
	if machineBodyLimit("/api/mux/panes/x/files/upload") != maxUploadFileSize || machineBodyLimit("/api/mux/tabs") < int64(fileWriteBody) {
		t.Error("machineBodyLimit")
	}
	for a, want := range map[authKind]string{authDevice: "device", authSession: "password", authBasic: "basic", authLocal: "socket", authMachine: ""} {
		if got := originAuth(authInfo{Kind: a}, true, false); got != want {
			t.Errorf("originAuth(%d) = %q", a, got)
		}
	}
	// No sign-in: a browser of a server without it, unless on the socket.
	if originAuth(authInfo{}, false, false) != "none" || originAuth(authInfo{}, false, true) != "socket" ||
		originAuth(authInfo{Kind: authSession}, true, true) != "socket" {
		t.Error("originAuth without sign-in or on the socket")
	}
	for rest, read := range map[string]bool{"asks": true, "asks/Q1/files/content": true, "asks/Q1/files/raw": true, "mux-update": true,
		"agent-start-flags": true, "gate": true, "asks/Q1/answer": false, "asks/Q1/dismiss": false, "worktree-setup/proposal": false} {
		if machineReadRe.MatchString(rest) != read {
			t.Errorf("machineReadRe(%q) = %v", rest, !read)
		}
	}
	if machinePathClass("panes/%1/files") != "panes" || machinePathClass("snapshot") != "snapshot" {
		t.Error("machinePathClass")
	}
	for rest, want := range map[string]string{
		"jobs/0123456789abcdef/run/approve": "jobs/*/run/approve",
		"jobs/a b/run/retry":                "jobs/*/run/retry",
		"jobs/runs/approve":                 "jobs/runs/approve",
		"jobs/x/run/other":                  "jobs",
		"jobs/x/grants/g1":                  "jobs",
		"dispatch":                          "dispatch",
		"worktree-setup/proposal":           "worktree-setup/proposal",
		"worktree-setup/proposal/apply":     "worktree-setup/proposal/apply",
		"worktree-setup/rerun":              "worktree-setup",
	} {
		if got := machineAuditPath(rest); got != want {
			t.Errorf("machineAuditPath(%q) = %q", rest, got)
		}
	}
	if machineRest("/api/machines/0123456789abcdef/mux/uploads") != "/api/mux/uploads" || machineRest("/api/mux/uploads") != "/api/mux/uploads" {
		t.Error("machineRest")
	}
	for p, ok := range map[string]bool{"snapshot": true, "panes/x/files": true, "tabs": true, "recent-groups/1": true, "files/places": true,
		"devices": false, "files/other": false, "snapshot/x": false, "panesx": false, "push/key": false,
		"jobs": true, "jobs/abc": true, "jobs/abc/ci": true, "jobs/": false, "jobs/abc/event": true, "jobs/abc/grants": true,
		"jobs/abc/grants/g1": true, "jobs/abc/finish": true, "jobs/abc/finish/env": true, "jobs/abc/finish/user": true, "jobs/abc/finish/user/x": false, "jobs/abc/finish/x": false,
		"jobs/abc/grants/g1/x": false, "jobs/abc/event/x": false, "jobs/abc/ci/x": false, "jobsx": false, "remote-jobs": false,
		"asks": true, "asks/Q1/answer": true, "asks/": false, "asks/Q1": false, "asks/Q1/close": false, "asks/Q1/reported": false,
		"asks/Q1/answer/x": false, "hc/restore-screen": true, "hc/restore-screen/x": false, "hc/other": false,
		"hc/layout-source": true, "hc/layout-source/x": false, "hc/layout-sourcex": false} {
		if machineRouteRe.MatchString(p) != ok {
			t.Errorf("route %q allowed=%v", p, !ok)
		}
	}
}

// Only the CLI over the local socket reloads the machines; the list works
// without any machine.
func TestMachineReloadRoute(t *testing.T) {
	cfg := testConfig(t)
	store := filepath.Join(t.TempDir(), "machines.json")
	cfg.MachinesFile = store
	cfg.MachineSSHDir = t.TempDir()
	h, hub, _, agent, err := buildServerWith(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.shutdown(context.Background()); agent.machines.stop() })
	if rec := serve(h, apiRequest("POST", "/api/mux/machines/reload", `{}`)); rec.Code != http.StatusForbidden {
		t.Errorf("reload with the password over TCP: %d", rec.Code)
	}
	saveMachines(store, []machineRecord{testMachine("0123456789abcdef", "Box", "box")})
	rec := serve(h, onLocalSocket(apiRequest("POST", "/api/mux/machines/reload", `{}`)))
	if rec.Code != http.StatusOK || decodeBody(t, rec)["machines"] != float64(1) {
		t.Errorf("reload over the local socket: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, apiRequest("GET", "/api/mux/machines", "")); !strings.Contains(rec.Body.String(), `"status":"connecting"`) {
		t.Errorf("list after reload: %s", rec.Body)
	}
	writeFile(t, store, "{")
	captureLog(t)
	if rec := serve(h, onLocalSocket(apiRequest("POST", "/api/mux/machines/reload", `{}`))); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "machines.json") {
		t.Errorf("reload of a broken store: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, apiRequest("GET", "/api/mux/machines/reload", "")); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET reload: %d", rec.Code)
	}

	// A server without machines answers both.
	plain := newTestHandler(t, &fakeMux{snap: oneTabSnapshot()})
	if rec := serve(plain, apiRequest("GET", "/api/mux/machines", "")); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"machines":[]`) {
		t.Errorf("list without machines: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(plain, onLocalSocket(apiRequest("POST", "/api/mux/machines/reload", `{}`))); rec.Code != http.StatusOK {
		t.Errorf("reload without machines: %d", rec.Code)
	}
	if rec := serve(plain, apiRequest("POST", "/api/mux/machines", `{}`)); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST machines: %d", rec.Code)
	}
}

// A machine's snapshot is polled while a client lists machines, then not;
// a failed or odd read only drops what was kept.
func TestMachinePoller(t *testing.T) {
	path := filepath.Join(t.TempDir(), "machines.json")
	saveMachines(path, []machineRecord{testMachine("0123456789abcdef", "Box", "box")})
	d := &fakeDialer{t: t, v: apiVersion}
	mm := newMachineManager(path, d)
	t.Cleanup(mm.stop)
	p := newMachinePoller(mm)
	if p.active() {
		t.Error("active before any client")
	}
	p.touch()
	if !p.active() {
		t.Error("inactive right after a client listed")
	}
	got := map[string]bool{}
	p.setOnSnapshot(func(id string, s Snapshot) { got[id] = true })
	l := mm.link("0123456789abcdef")
	// The fake answers health only: a snapshot read that fails to decode
	// as one keeps nothing.
	l.mu.Lock()
	l.checked, l.status, l.version = true, "online", "2.40.0"
	l.mu.Unlock()
	p.mu.Lock()
	p.last[l.rec.ID] = Snapshot{Groups: []Group{{ID: "g", Name: "G", Tabs: []Tab{{ID: "t", Name: "T", Panes: []Pane{{ID: "p", Title: "secret", Agent: &AgentInfo{Name: "claude", Status: "working"}}}}}}}}
	p.mu.Unlock()
	infos := p.infos(true)
	b, _ := json.Marshal(infos)
	if !strings.Contains(string(b), `"name":"claude"`) || strings.Contains(string(b), "secret") {
		t.Errorf("infos: %s", b)
	}
	if infos[0].Version != "2.40.0" {
		t.Errorf("the list carries no version of an online machine: %+v", infos[0])
	}
	if infos := p.infos(false); infos[0].Groups != nil || infos[0].Version != "" {
		t.Error("groups or version without asking")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.run(ctx)
	if _, ok := p.last[l.rec.ID]; ok {
		t.Error("a snapshot that did not decode was kept")
	}
	d.set(errMachineOffline, apiVersion)
	l.retryNow()
	p.pollAll(context.Background())
	if s, _ := l.state(); s != "offline" {
		t.Errorf("status after a failed poll: %q", s)
	}
	if infos := p.infos(true); infos[0].Version != "" {
		t.Errorf("an offline machine kept its version: %+v", infos[0])
	}
	mm.keepUp = func() bool { return true }
	p.listed = time.Time{}
	if !p.active() {
		t.Error("inactive while Web Push keeps machines polled")
	}
}

// The push watcher keys a machine's panes under its id and names it in the
// event.
func TestPushWatcherObserveMachine(t *testing.T) {
	store, err := newPushStore(t.TempDir(), "admin", "secret", false)
	if err != nil {
		t.Fatal(err)
	}
	w := newPushWatcher(nil, store, nil)
	snap := func(status string) Snapshot {
		return Snapshot{Groups: []Group{{ID: "g", Tabs: []Tab{{ID: "t", Panes: []Pane{{ID: "p", Agent: &AgentInfo{Name: "claude", Status: status}}}}}}}}
	}
	w.observeMachine("m1", snap("working"))
	if len(w.machinePrev) != 0 {
		t.Error("statuses kept without a subscription")
	}
	if err := store.add(fcmSub(t, 1)); err != nil {
		t.Fatal(err)
	}
	w.observeMachine("m1", snap("working"))
	w.observeMachine("m2", snap("working"))
	w.observeMachine("m1", snap("blocked"))
	select {
	case e := <-w.queue:
		if e.MachineID != "m1" || e.Kind != "blocked" || e.PaneID != "p" {
			t.Errorf("event %+v", e)
		}
	default:
		t.Fatal("no event for the machine's blocked agent")
	}
	if w.machinePrev["m2/"+paneKey(Pane{ID: "p"})].status != "working" {
		t.Errorf("machine statuses: %v", w.machinePrev)
	}
}

// A linked hub that runs out of time never keeps the main one's streams
// open or its store unwritten.
func TestStreamHubShutdownLinkedTimeout(t *testing.T) {
	hub := newStreamHub(4)
	fwd := newStreamHub(4)
	hub.linked = []*streamHub{fwd}
	flushed := false
	hub.onShutdown = func() { flushed = true }
	var cause error
	hub.addFor(func(err error) { cause = err }, roleFull, "", "")
	fwd.addFor(func(error) {}, roleFull, "", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := hub.shutdown(ctx); err == nil {
		t.Error("shutdown past its deadline reported nothing")
	}
	if !errors.Is(cause, errServerShutdown) || !flushed {
		t.Errorf("main hub: cause %v, flushed %v", cause, flushed)
	}
}

// A machine's answer never acts on this origin: sandboxed, and only the
// headers a page of it needs pass (no cookie, service worker scope, site
// data clearing, reporting, challenge, refresh or redirect).
func TestConfineMachineResponse(t *testing.T) {
	drop := []string{"Set-Cookie", "Service-Worker-Allowed", "Clear-Site-Data", "Refresh", "Link",
		"Location", "NEL", "Report-To", "Reporting-Endpoints", "WWW-Authenticate", "Strict-Transport-Security",
		"X-Anything"}
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}}
	for _, k := range drop {
		resp.Header.Set(k, "x")
	}
	resp.Header["nel"] = []string{"x"} // not canonical
	// The machine's own policy, whose report-uri would collect this origin's reports
	resp.Header.Add("Content-Security-Policy", "default-src *; report-uri https://collector.example/r")
	resp.Header.Set("Content-Type", "text/html")
	resp.Header.Set("Content-Disposition", "attachment")
	resp.Header.Set("ETag", `"1"`)
	confineMachineResponse(resp)
	for _, k := range append(drop, "nel") {
		if len(resp.Header[k]) != 0 || resp.Header.Get(k) != "" {
			t.Errorf("%s passed on", k)
		}
	}
	for _, k := range []string{"Content-Type", "Content-Disposition", "ETag"} {
		if resp.Header.Get(k) == "" {
			t.Errorf("%s dropped", k)
		}
	}
	if csp := resp.Header.Values("Content-Security-Policy"); len(csp) != 1 || csp[0] != svgPolicy || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("not confined: %v", resp.Header)
	}
	up := &http.Response{StatusCode: http.StatusSwitchingProtocols, Header: http.Header{
		"Set-Cookie": {"a"}, "Nel": {"x"}, "Connection": {"Upgrade"}, "Upgrade": {"websocket"},
		"Sec-Websocket-Accept": {"k"},
	}}
	confineMachineResponse(up)
	if up.Header.Get("Set-Cookie") != "" || up.Header.Get("Nel") != "" || up.Header.Get("Content-Security-Policy") != "" {
		t.Errorf("upgrade: %v", up.Header)
	}
	if up.Header.Get("Upgrade") != "websocket" || up.Header.Get("Sec-Websocket-Accept") != "k" {
		t.Errorf("upgrade headers dropped: %v", up.Header)
	}
}

// A machine's interim answer (103 Early Hints) carries none of its headers
// to the browser, and leaves this server's own headers on the final one.
func TestMachineInterimAnswerDropped(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "x=1; Path=/")
		w.Header().Set("Nel", `{"report_to":"x","max_age":1}`)
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Del("Set-Cookie")
		w.Header().Del("Nel")
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "ok")
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)
	proxy := &httputil.ReverseProxy{
		Rewrite:        func(pr *httputil.ProxyRequest) { pr.SetURL(u) },
		ModifyResponse: func(resp *http.Response) error { confineMachineResponse(resp); return nil },
	}
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		proxy.ServeHTTP(newMachineInterimDrop(w), r)
	}))
	defer front.Close()
	var interim []int
	req, _ := http.NewRequest(http.MethodGet, front.URL, nil)
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		Got1xxResponse: func(code int, h textproto.MIMEHeader) error {
			interim = append(interim, code)
			return nil
		},
	}))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(interim) != 0 {
		t.Errorf("interim answers passed on: %v", interim)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Set-Cookie") != "" || resp.Header.Get("Nel") != "" {
		t.Errorf("final answer: %d %v", resp.StatusCode, resp.Header)
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" || !strings.HasPrefix(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("own or confining headers lost: %v", resp.Header)
	}
}

// A client asks a machine for at most so many stream tokens per window:
// the others' pending tokens stay in the machine's store.
func TestTokenLimiter(t *testing.T) {
	l := &tokenLimiter{seen: map[string][]time.Time{}}
	now := time.Now()
	for i := 0; i < 2; i++ {
		if !l.allow("m|device:a", 2, now) {
			t.Fatalf("request %d refused", i)
		}
	}
	if l.allow("m|device:a", 2, now) {
		t.Error("past the limit")
	}
	if !l.allow("m|device:b", 2, now) {
		t.Error("another client refused")
	}
	if !l.allow("m|device:a", 2, now.Add(machineTokenWindow)) || len(l.seen["m|device:b"]) != 0 {
		t.Error("the window did not pass")
	}
	for a, want := range map[authInfo]string{{DeviceID: "d"}: "device:d", {SessionID: "s"}: "session:s", {}: "password"} {
		if got := tokenClient(a); got != want {
			t.Errorf("tokenClient(%+v) = %q", a, got)
		}
	}
}

// Removing a machine closes its connections, in use or not.
func TestMachineRemovedClosesConns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "machines.json")
	saveMachines(path, []machineRecord{testMachine("0123456789abcdef", "Box", "box")})
	d := &fakeDialer{t: t, v: apiVersion}
	mm := newMachineManager(path, d)
	t.Cleanup(mm.stop)
	l := mm.link("0123456789abcdef")
	c, err := l.dial(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	saveMachines(path, nil)
	mm.reload()
	if _, err := c.Write([]byte("x")); err == nil {
		t.Error("a connection of a removed machine stayed open")
	}
	if len(l.conns) != 0 {
		t.Error("closed connections still tracked")
	}
}

// A machine's trailers, announced or not, never reach the client: a proxy in
// front could pass them on as headers.
func TestMachineTrailersDropped(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Trailer", "Set-Cookie")
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "ok")
		w.(http.Flusher).Flush()
		w.Header().Set("Set-Cookie", "x=1; Path=/")
		w.Header().Set(http.TrailerPrefix+"Refresh", "0; url=https://example.com/")
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)
	proxy := &httputil.ReverseProxy{
		Rewrite:        func(pr *httputil.ProxyRequest) { pr.SetURL(u) },
		ModifyResponse: func(resp *http.Response) error { confineMachineResponse(resp); return nil },
	}
	front := httptest.NewServer(proxy)
	defer front.Close()
	resp, err := http.Get(front.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "ok" || len(resp.Trailer) != 0 || resp.Header.Get("Trailer") != "" || resp.Header.Get("Set-Cookie") != "" {
		t.Errorf("body %q trailer %v header %v", body, resp.Trailer, resp.Header)
	}
}

// An image a machine serves keeps one of the types files/raw serves,
// without parameters, else none a browser renders: a page shows it only as
// what this server would have sent.
func TestConfineMachineImageType(t *testing.T) {
	for _, c := range []struct {
		path, in, want string
		status         int
	}{
		{"/api/mux/panes/%1/files/raw", "image/svg+xml; charset=utf-8", "image/svg+xml", 200},
		{"/api/mux/panes/%1/files/raw", "IMAGE/PNG", "image/png", 200},
		{"/api/mux/panes/%1/files/raw", "text/html", "application/octet-stream", 200},
		{"/api/mux/panes/%1/files/raw", "", "application/octet-stream", 200},
		{"/api/mux/panes/%1/files/raw", "application/json; charset=utf-8", "application/json; charset=utf-8", 429},
		// A review's images take the same way
		{"/api/mux/asks/Q1/files/raw", "image/png; name=x", "image/png", 200},
		{"/api/mux/asks/Q1/files/raw", "Image/SVG+xml; charset=utf-8", "image/svg+xml", 200},
		{"/api/mux/asks/Q1/files/raw", "text/html; charset=utf-8", "application/octet-stream", 200},
		{"/api/mux/panes/%1/files/content", "application/json; charset=utf-8", "application/json; charset=utf-8", 200},
	} {
		req := &http.Request{URL: &url.URL{Path: c.path}}
		resp := &http.Response{StatusCode: c.status, Header: http.Header{}, Request: req}
		if c.in != "" {
			resp.Header.Set("Content-Type", c.in)
		}
		confineMachineResponse(resp)
		if got := resp.Header.Get("Content-Type"); got != c.want {
			t.Errorf("%s %d %q = %q, want %q", c.path, c.status, c.in, got, c.want)
		}
	}
	// A response without its request (none in tests elsewhere) is left alone
	resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}}
	confineMachineResponse(resp)
	if resp.Header.Get("Content-Type") != "text/html" {
		t.Errorf("no request = %q", resp.Header.Get("Content-Type"))
	}
}

// A machine's HTML preview gets the policy of the query this server sent,
// never the machine's own policy, framing header or type.
func TestConfineMachineHTMLPreview(t *testing.T) {
	for _, c := range []struct {
		query, in, want, csp string
		status               int
	}{
		{"path=a.html", "text/html; charset=utf-8", "text/html; charset=utf-8", htmlPreviewPolicy(false), 200},
		{"path=a.html&scripts=1", "text/html; charset=utf-8", "text/html; charset=utf-8", htmlPreviewPolicy(true), 200},
		{"path=a.html&scripts=true", "text/html", "text/html", htmlPreviewPolicy(false), 200},
		{"path=a.html&scripts=1", "image/svg+xml", "text/html", htmlPreviewPolicy(true), 200},
		{"path=a.html", "text/html; charset=latin1", "text/html", htmlPreviewPolicy(false), 200},
		{"path=a.html", "", "text/html", htmlPreviewPolicy(false), 200},
		{"path=a.html&scripts=1", "application/json", "application/json", svgPolicy, 403},
	} {
		req := &http.Request{URL: &url.URL{Path: "/api/mux/panes/%1/files/html", RawQuery: c.query}}
		resp := &http.Response{StatusCode: c.status, Header: http.Header{
			"Content-Security-Policy": {"script-src *"}, "X-Frame-Options": {"ALLOWALL"},
		}, Request: req}
		if c.in != "" {
			resp.Header.Set("Content-Type", c.in)
		}
		confineMachineResponse(resp)
		csp := resp.Header.Values("Content-Security-Policy")
		if got := resp.Header.Get("Content-Type"); got != c.want || len(csp) != 1 || csp[0] != c.csp || resp.Header.Get("X-Frame-Options") != "" {
			t.Errorf("%s %d %q = %q %v", c.query, c.status, c.in, got, resp.Header)
		}
	}
	// Another path ending so keeps svgPolicy.
	req := &http.Request{URL: &url.URL{Path: "/api/mux/panes/a/b/files/html", RawQuery: "scripts=1"}}
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Request: req}
	confineMachineResponse(resp)
	if csp := resp.Header.Values("Content-Security-Policy"); len(csp) != 1 || csp[0] != svgPolicy {
		t.Errorf("other path = %v", csp)
	}
}

// A header this server set already is sent once; a different one is kept.
func TestMachineInterimDropSame(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Security-Policy", "a")
	d := newMachineInterimDrop(rec)
	h := http.Header{"Content-Security-Policy": {"a"}}
	d.dropSame(h, "Content-Security-Policy")
	if len(h) != 0 {
		t.Errorf("same kept: %v", h)
	}
	h = http.Header{"Content-Security-Policy": {"b"}}
	d.dropSame(h, "Content-Security-Policy")
	if h.Get("Content-Security-Policy") != "b" {
		t.Errorf("other dropped: %v", h)
	}
}

// A retry drops the machine's backoff and tries it at once, answering the
// status it reached; a view-only client, an unknown machine and a server
// without machines are refused.
func TestMachineRetryRoute(t *testing.T) {
	logs := captureLog(t)
	cfg := testConfig(t)
	store := filepath.Join(t.TempDir(), "machines.json")
	cfg.MachinesFile = store
	cfg.MachineSSHDir = t.TempDir()
	h, hub, _, agent, err := buildServerWith(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.shutdown(context.Background()); agent.machines.stop() })
	d := &fakeDialer{t: t, v: apiVersion, err: errMachineOffline, stderr: "ssh: connect to host box port 22: No route to host"}
	agent.machines.dialer = d
	saveMachines(store, []machineRecord{testMachine("0123456789abcdef", "Box", "box")})
	if err := agent.machines.reload(); err != nil {
		t.Fatal(err)
	}
	l := agent.machines.link("0123456789abcdef")
	l.dial(context.Background())
	if s, _ := l.state(); s != "offline" {
		t.Fatalf("status before the retry: %q", s)
	}
	n := d.dials
	// During the backoff a request fails without trying.
	l.dial(context.Background())
	if d.dials != n {
		t.Fatalf("dialled during the backoff")
	}
	logs.Reset()
	rec := serve(h, apiRequest("POST", "/api/mux/machines/retry", `{"id":"0123456789abcdef"}`))
	if rec.Code != http.StatusOK || decodeBody(t, rec)["status"] != "offline" || d.dials == n {
		t.Errorf("retry of an offline machine: %d %s, %d dials", rec.Code, rec.Body, d.dials-n)
	}
	if out := logs.String(); !strings.Contains(out, "machine Box: still offline") || !strings.Contains(out, "No route to host") {
		t.Errorf("the retry's failure was not logged:\n%s", out)
	}
	d.set(nil, apiVersion)
	rec = serve(h, apiRequest("POST", "/api/mux/machines/retry", `{"id":"0123456789abcdef"}`))
	if rec.Code != http.StatusOK || decodeBody(t, rec)["status"] != "online" {
		t.Errorf("retry of a machine back: %d %s", rec.Code, rec.Body)
	}

	// The routes alone: the full handler sets the role from the sign-in.
	routes := http.NewServeMux()
	registerMachineRoutes(routes, agent, newMachinePoller(agent.machines), hub, hostAllowlist{}, "")
	n = d.dials
	if rec := serve(routes, viewOnlyRequest(apiRequest("POST", "/api/mux/machines/retry", `{"id":"0123456789abcdef"}`))); rec.Code != http.StatusForbidden || decodeBody(t, rec)["code"] != "view_only" || d.dials != n {
		t.Errorf("view-only retry: %d %s, %d dials", rec.Code, rec.Body, d.dials-n)
	}
	rec = serve(h, apiRequest("POST", "/api/mux/machines/retry", `{"id":"fedcba9876543210"}`))
	if rec.Code != http.StatusNotFound || decodeBody(t, rec)["code"] != "machine_unknown" {
		t.Errorf("unknown machine: %d %s", rec.Code, rec.Body)
	}
	// A failure of another request meanwhile set a backoff again: the retry
	// still tries, and answers its own try.
	d.set(errMachineUnauthorized, apiVersion)
	l.retryNow()
	l.dial(context.Background())
	d.set(nil, apiVersion)
	n = d.dials
	rec = serve(h, apiRequest("POST", "/api/mux/machines/retry", `{"id":"0123456789abcdef"}`))
	if rec.Code != http.StatusOK || decodeBody(t, rec)["status"] != "online" || d.dials == n {
		t.Errorf("retry during a backoff set meanwhile: %d %s, %d dials", rec.Code, rec.Body, d.dials-n)
	}
	if rec := serve(h, apiRequest("POST", "/api/mux/machines/retry", `{"id":"`+strings.Repeat("a", machineRetryBody)+`"}`)); rec.Code != http.StatusBadRequest {
		t.Errorf("oversized body: %d", rec.Code)
	}
	// The whole body counts: nothing but whitespace after the id
	for _, body := range []string{
		`{"id":"0123456789abcdef"} {}`,
		`{"id":"0123456789abcdef"}` + strings.Repeat(" ", machineRetryBody),
	} {
		if rec := serve(h, apiRequest("POST", "/api/mux/machines/retry", body)); rec.Code != http.StatusBadRequest {
			t.Errorf("trailing data (%d bytes): %d", len(body), rec.Code)
		}
	}
	if rec := serve(h, apiRequest("POST", "/api/mux/machines/retry", `{"id":"0123456789abcdef"}`+"\n")); rec.Code != http.StatusOK {
		t.Errorf("a trailing newline: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, apiRequest("GET", "/api/mux/machines/retry", "")); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET retry: %d", rec.Code)
	}
	req := apiRequest("POST", "/api/mux/machines/retry", `{"id":"0123456789abcdef"}`)
	req.Header.Set("Content-Type", "text/plain")
	if rec := serve(h, req); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("non-JSON retry: %d", rec.Code)
	}

	plain := newTestHandler(t, &fakeMux{snap: oneTabSnapshot()})
	if rec := serve(plain, apiRequest("POST", "/api/mux/machines/retry", `{"id":"0123456789abcdef"}`)); rec.Code != http.StatusNotFound {
		t.Errorf("retry without machines: %d", rec.Code)
	}
}
