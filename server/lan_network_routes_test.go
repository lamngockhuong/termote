package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// lanServer is a server whose monitor follows f.
func lanServer(t *testing.T, f *fakeLAN, noAuth bool) (http.Handler, *lanMonitor) {
	t.Helper()
	m := testMonitor(t, f, noAuth)
	cfg := testConfig(t)
	if noAuth {
		cfg.NoAuth, cfg.Pass = true, ""
	}
	cfg.LANMonitor = m
	h, err := newServeHandler(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	return h, m
}

func lanReq(h http.Handler, method, path string, body any, change ...func(*http.Request) *http.Request) *httptest.ResponseRecorder {
	b := ""
	if body != nil {
		j, _ := json.Marshal(body)
		b = string(j)
	}
	r := apiRequest(method, path, b)
	for _, c := range change {
		r = c(r)
	}
	return serve(h, r)
}

func fromAddr(ip string) func(*http.Request) *http.Request {
	return func(r *http.Request) *http.Request { r.RemoteAddr = net.JoinHostPort(ip, "40000"); return r }
}

func withHeader(k, v string) func(*http.Request) *http.Request {
	return func(r *http.Request) *http.Request { r.Header.Set(k, v); return r }
}

func lanCode(rec *httptest.ResponseRecorder) string {
	var e struct{ Code string }
	json.Unmarshal(rec.Body.Bytes(), &e)
	return e.Code
}

// snapshotLAN is lanNetwork in the snapshot and the machines list, which agree.
func snapshotLAN(t *testing.T, h http.Handler, change ...func(*http.Request) *http.Request) *LANNetworkRef {
	t.Helper()
	var refs [2]*LANNetworkRef
	for i, p := range []string{"/api/mux/snapshot", "/api/mux/machines"} {
		rec := lanReq(h, http.MethodGet, p, nil, change...)
		var out struct {
			LANNetwork *LANNetworkRef `json:"lanNetwork"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body)
		}
		refs[i] = out.LANNetwork
	}
	if (refs[0] == nil) != (refs[1] == nil) || refs[0] != nil && *refs[0] != *refs[1] {
		t.Errorf("snapshot %+v, machines %+v", refs[0], refs[1])
	}
	return refs[0]
}

func TestLANNetworkRoutes(t *testing.T) {
	buf := captureLockedLog(t)
	f := homeLAN()
	h, m := lanServer(t, f, false)
	var answers strings.Builder
	do := func(want int, method, path string, body any) lanNetworkView {
		t.Helper()
		rec := lanReq(h, method, path, body)
		answers.WriteString(rec.Body.String())
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		var v lanNetworkView
		json.Unmarshal(rec.Body.Bytes(), &v)
		return v
	}
	ref := snapshotLAN(t, h)
	if ref == nil || ref.Trust != "ok" || ref.NoAuth || ref.Blocking {
		t.Fatalf("snapshot: %+v", ref)
	}
	v := do(200, http.MethodGet, lanNetworkRoute, nil)
	if v.State != "unknown" || v.LANNetworkRef == nil || v.ID != ref.ID || len(v.Current) != 1 || v.Current[0].Trusted || v.Block {
		t.Errorf("get: %+v", v)
	}
	do(http.StatusConflict, http.MethodPost, lanNetworkRoute+"/trust", map[string]string{"id": "0"})
	v = do(200, http.MethodPost, lanNetworkRoute+"/block", map[string]bool{"enabled": true})
	if !v.Block || !v.Blocking || !snapshotLAN(t, h).Blocking || v.Served == nil || len(v.Served) != 0 {
		t.Errorf("block: %+v", v)
	}
	v = do(200, http.MethodPost, lanNetworkRoute+"/trust", map[string]string{"id": ref.ID})
	if v.State != "trusted" || v.LANNetworkRef != nil || len(v.Networks) != 1 || !v.Networks[0].InUse || v.Networks[0].Subnet != "192.0.2.0/24" || v.Networks[0].AddedAt.IsZero() || !slices.Equal(v.Served, []string{"192.0.2.0/24"}) {
		t.Errorf("trust: %+v", v)
	}
	if snapshotLAN(t, h) != nil {
		t.Error("the snapshot still warns")
	}
	v = do(200, http.MethodDelete, lanNetworkRoute+"/trusted/"+v.Networks[0].ID, nil)
	if v.State != "unknown" || len(v.Networks) != 0 {
		t.Errorf("forget: %+v", v)
	}
	do(http.StatusNotFound, http.MethodDelete, lanNetworkRoute+"/trusted/0123456789abcdef", nil)
	do(http.StatusNotFound, http.MethodDelete, lanNetworkRoute+"/trusted/home", nil)
	do(http.StatusBadRequest, http.MethodPost, lanNetworkRoute+"/block", map[string]string{})
	do(http.StatusMethodNotAllowed, http.MethodPost, lanNetworkRoute, map[string]string{})
	do(http.StatusMethodNotAllowed, http.MethodGet, lanNetworkRoute+"/trust", nil)
	do(http.StatusMethodNotAllowed, http.MethodGet, lanNetworkRoute+"/block", nil)
	do(http.StatusMethodNotAllowed, http.MethodGet, lanNetworkRoute+"/trusted/0123456789abcdef", nil)
	if rec := lanReq(h, http.MethodPost, lanNetworkRoute+"/trust", map[string]string{"id": strings.Repeat("a", 2*lanNetworkBody)}); rec.Code < 400 {
		t.Errorf("a body too large: %d", rec.Code)
	}
	f.set(func() { f.list = append(f.list, testLink(5, "enx02005e200002", "203.0.113.5/24", "")) })
	f.silent()
	m.reader.seen = map[lanLink]lanSeen{}
	m.mustRefresh(t)
	v = do(200, http.MethodGet, lanNetworkRoute, nil)
	if v.State != "unidentified" || v.Trust != "unidentified" || len(v.Unidentified) != 2 {
		t.Errorf("unidentified: %+v", v)
	}
	if rec := lanReq(h, http.MethodPost, lanNetworkRoute+"/trust", map[string]string{"id": v.ID}); lanCode(rec) != "network_unidentified" {
		t.Errorf("trust one not identified: %d %s", rec.Code, rec.Body)
	}
	if rec := lanReq(h, http.MethodPost, lanNetworkRoute+"/block", map[string]bool{"enabled": false}); rec.Code != 200 {
		t.Errorf("off again: %d", rec.Code)
	}
	// The MAC is in the file only.
	if b := string(mustRead(t, m.store.path)); strings.Contains(b, testMACHome) {
		t.Errorf("forgotten, but kept: %s", b)
	}
	logs := buf.String()
	for _, want := range []string{"audit: lan_network_trusted", "audit: lan_network_block enabled=\"true\"", "audit: lan_network_forgotten"} {
		if strings.Count(logs, want) != 1 {
			t.Errorf("want one %q:\n%s", want, logs)
		}
	}
	for _, mac := range []string{testMACHome, testMACOther} {
		for _, form := range []string{mac, strings.ToUpper(mac), strings.ReplaceAll(mac, ":", ""), strings.ReplaceAll(mac, ":", "-")} {
			if strings.Contains(answers.String(), form) || strings.Contains(logs, form) {
				t.Errorf("an answer or the log holds the MAC %s", form)
			}
		}
	}
}

func TestLANNetworkRoutesRefusals(t *testing.T) {
	h, m := lanServer(t, homeLAN(), false)
	api := &lanNetworkAPI{m: m}
	mux := http.NewServeMux()
	registerLANNetworkRoutes(mux, api)
	id := map[string]string{"id": m.ref(notHere).ID}
	asView := withHeader(viewDeviceHeader, "0123456789abcdef")
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, ""}, {http.MethodPost, "/trust"}, {http.MethodPost, "/block"}, {http.MethodDelete, "/trusted/0123456789abcdef"},
	} {
		if rec := lanReq(asRole(mux, false), c.method, lanNetworkRoute+c.path, id, asView); rec.Code != http.StatusForbidden || lanCode(rec) != "view_only" {
			t.Errorf("view-only %s %s: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
		if rec := lanReq(h, c.method, lanNetworkRoute+c.path, id, onBridge, func(r *http.Request) *http.Request { return withBridgeRole(r, "full") }); rec.Code != http.StatusForbidden {
			t.Errorf("over the bridge %s %s: %d", c.method, c.path, rec.Code)
		}
		if rec := lanReq(h, c.method, lanNetworkRoute+c.path, id, withHeader("Sec-Fetch-Site", "cross-site")); rec.Code != http.StatusForbidden {
			t.Errorf("cross-site %s %s: %d", c.method, c.path, rec.Code)
		}
	}
	if m.last().state != lanUnknown || m.last().saved.Block {
		t.Error("a refused request changed something")
	}
	if ref := snapshotLAN(t, h, onBridge, func(r *http.Request) *http.Request { return withBridgeRole(r, "full") }); ref != nil {
		t.Errorf("over the bridge: %+v", ref)
	}
	r := lanReqOf(http.MethodGet, asView)
	r = r.WithContext(withAuth(r.Context(), authInfo{Kind: authDevice, Role: roleView}))
	if api.ref(r) != nil {
		t.Error("a view-only device is told")
	}
	if machineRouteRe.MatchString(lanNetworkRoute) || machineRouteRe.MatchString(strings.TrimPrefix(lanNetworkRoute, "/api/mux/")) || machineRouteRe.MatchString(lanNetworkRoute+"/trust") {
		t.Error("the routes are forwarded to machines")
	}
}

func lanReqOf(method string, change ...func(*http.Request) *http.Request) *http.Request {
	r := apiRequest(method, lanNetworkRoute, "")
	for _, c := range change {
		r = c(r)
	}
	return r
}

// Without sign-in only this machine changes what is trusted: not a device of
// the network, nor one a proxy on this machine forwards.
func TestLANNetworkRoutesNoAuth(t *testing.T) {
	h, m := lanServer(t, homeLAN(), true)
	id := map[string]string{"id": m.ref(notHere).ID}
	for name, change := range map[string]func(*http.Request) *http.Request{
		"another machine": fromAddr(lanPhone),
		"through a proxy": func(r *http.Request) *http.Request {
			return withHeader("X-Forwarded-For", lanPhone)(fromAddr("127.0.0.1")(r))
		},
		"no address": func(r *http.Request) *http.Request { r.RemoteAddr = "?"; return r },
	} {
		if ref := snapshotLAN(t, h, change); ref == nil || ref.Trust != "local_only" || !ref.NoAuth {
			t.Errorf("%s: snapshot %+v", name, ref)
		}
		for _, c := range []struct{ method, path string }{{http.MethodPost, "/trust"}, {http.MethodPost, "/block"}, {http.MethodDelete, "/trusted/0123456789abcdef"}} {
			if rec := lanReq(h, c.method, lanNetworkRoute+c.path, id, change); rec.Code != http.StatusForbidden || lanCode(rec) != "network_local_only" {
				t.Errorf("%s: %s: %d %s", name, c.path, rec.Code, rec.Body)
			}
		}
	}
	for name, change := range map[string]func(*http.Request) *http.Request{
		"loopback": fromAddr("127.0.0.1"), "own address": fromAddr("192.0.2.10"), "local socket": onLocalSocket, "desktop app": onDesktop,
	} {
		if ref := snapshotLAN(t, h, change); ref == nil || ref.Trust != "ok" {
			t.Errorf("%s: snapshot %+v", name, ref)
		}
		if rec := lanReq(h, http.MethodPost, lanNetworkRoute+"/block", map[string]bool{"enabled": false}, change); rec.Code != http.StatusOK {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	bridged := onBridge(apiRequest(http.MethodGet, "/", ""))
	if (&lanNetworkAPI{m: m}).here(bridged) {
		t.Error("another Termote counts as this machine")
	}
}

func TestLANNetworkRoutesUnsupported(t *testing.T) {
	// LAN off, or the container: no monitor.
	h, err := newServeHandler(testConfig(t), &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	if snapshotLAN(t, h) != nil {
		t.Error("warned with LAN off")
	}
	f := homeLAN()
	f.supported = false
	nat, m := lanServer(t, f, false)
	if err := changeLANFile(m.store.path, func(l *lanFile) error { l.Block = true; return nil }); err != nil {
		t.Fatal(err)
	}
	for name, h := range map[string]http.Handler{"off": h, "networks not shown": nat} {
		for _, c := range []struct{ method, path string }{{http.MethodGet, ""}, {http.MethodPost, "/trust"}, {http.MethodPost, "/block"}} {
			rec := lanReq(h, c.method, lanNetworkRoute+c.path, map[string]any{"id": "x", "enabled": true})
			if rec.Code != http.StatusNotImplemented || lanCode(rec) != "unsupported" {
				t.Errorf("%s: %s %s: %d %s", name, c.method, c.path, rec.Code, rec.Body)
			}
		}
	}
	if rec := lanReq(nat, http.MethodGet, lanNetworkRoute, nil); !strings.Contains(rec.Body.String(), `"block":true`) {
		t.Errorf("blocking saved as on is not told: %s", rec.Body)
	}
	if rec := lanReq(nat, http.MethodPost, lanNetworkRoute+"/block", map[string]bool{"enabled": false}); rec.Code != 200 {
		t.Errorf("off: %d %s", rec.Code, rec.Body)
	}
}

func TestLANNetworkErrors(t *testing.T) {
	buf := captureLockedLog(t)
	rec := httptest.NewRecorder()
	lanNetworkError(rec, errors.New("disk full"))
	if rec.Code != 500 || lanCode(rec) != "network_save_failed" || strings.Contains(rec.Body.String(), "disk full") || !strings.Contains(buf.String(), "disk full") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	lanNetworkError(rec, fmt.Errorf("x: %w", errLANNetworksFull))
	if lanCode(rec) != "lan_networks_full" {
		t.Errorf("%s", rec.Body)
	}
}
