package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// layoutSourceDo calls the route as a, a nil a for no client at all (a
// server run without sign-in).
func layoutSourceDo(t *testing.T, m Mux, a *authInfo, method, body string) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	registerHcLayoutSourceRoute(mux, m)
	r := httptest.NewRequest(method, "/api/mux/hc/layout-source", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if a != nil {
		r = r.WithContext(withAuth(r.Context(), *a))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	out := map[string]any{}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestHcLayoutSourceRoute(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	full := &authInfo{Kind: authSession, Role: roleFull}
	device := &authInfo{Kind: authDevice, Role: roleFull, DeviceID: "d1"}
	view := &authInfo{Kind: authDevice, Role: roleView, DeviceID: "d2"}
	socket := &authInfo{Kind: authLocal, Role: roleFull}
	bridge := &authInfo{Kind: authMachine, Role: roleFull}
	browserBridge := &authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "password"}

	if code, out := layoutSourceDo(t, s.m, full, http.MethodGet, ""); code != 200 || out["supported"] != true ||
		out["source"] != "termote" || out["readable"] != true || out["changeable"] != true {
		t.Fatalf("get = %d %v", code, out)
	}
	// A view-only client learns nothing; without sign-in, nothing changes it.
	if code, out := layoutSourceDo(t, s.m, view, http.MethodGet, ""); code != 200 || out["supported"] != false || out["source"] != nil {
		t.Errorf("get as view = %d %v", code, out)
	}
	if code, out := layoutSourceDo(t, s.m, nil, http.MethodGet, ""); code != 200 || out["supported"] != true || out["changeable"] != false {
		t.Errorf("get without sign-in = %d %v", code, out)
	}
	if code, out := layoutSourceDo(t, s.m, bridge, http.MethodGet, ""); code != 200 || out["changeable"] != false {
		t.Errorf("get over the bridge = %d %v", code, out)
	}
	if code, _ := layoutSourceDo(t, s.m, view, http.MethodPut, `{"source":"herdr-app"}`); code != http.StatusForbidden {
		t.Errorf("put as view = %d", code)
	}
	for name, a := range map[string]*authInfo{"socket": socket, "bridge": bridge, "no sign-in": nil} {
		if code, out := layoutSourceDo(t, s.m, a, http.MethodPut, `{"source":"herdr-app"}`); code != 403 || out["code"] != "hc_config_browser_only" {
			t.Errorf("put as %s = %d %v", name, code, out)
		}
	}
	for _, body := range []string{`{}`, `{"source":"zellij"}`, `{"source":1}`, strings.Repeat(" ", hcLayoutSourceBody+1) + `{"source":"termote"}`} {
		if code, _ := layoutSourceDo(t, s.m, full, http.MethodPut, body); code < 400 || code >= 500 {
			t.Errorf("put %.20q = %d", body, code)
		}
	}
	if d.setCount(string(hcOwnDoc)) != 0 {
		t.Fatal("written by a request that may not")
	}
	logs := captureLog(t)
	// The same source: nothing written, no audit.
	if code, out := layoutSourceDo(t, s.m, full, http.MethodPut, `{"source":"termote"}`); code != 200 || out["source"] != "termote" {
		t.Fatalf("put the same = %d %v", code, out)
	}
	if d.setCount(string(hcOwnDoc)) != 0 || strings.Contains(logs.String(), "audit:") {
		t.Fatalf("the same source written (%d) or audited", d.setCount(string(hcOwnDoc)))
	}
	if code, out := layoutSourceDo(t, s.m, device, http.MethodPut, `{"source":"herdr-app"}`); code != 200 || out["source"] != "herdr-app" {
		t.Fatalf("put as device = %d %v", code, out)
	}
	if raw, _ := d.get(string(hcOwnDoc)); !strings.Contains(string(raw), `"source":"herdr-app"`) || d.setCount(string(hcOwnDoc)) != 1 {
		t.Errorf("termote-layout %s, %d writes", raw, d.setCount(string(hcOwnDoc)))
	}
	if code, out := layoutSourceDo(t, s.m, browserBridge, http.MethodPut, `{"source":"termote"}`); code != 200 || out["source"] != "termote" {
		t.Fatalf("put over the bridge from a browser = %d %v", code, out)
	}
	if raw, _ := d.get(string(hcOwnDoc)); strings.Contains(string(raw), "source") {
		t.Errorf("Termote's source written as %s", raw)
	}
	if a := logs.String(); strings.Count(a, "audit: hc_layout_source") != 2 || !strings.Contains(a, `source="herdr-app"`) {
		t.Errorf("audit = %q", a)
	}
	if code, _ := layoutSourceDo(t, s.m, full, http.MethodPost, `{"source":"termote"}`); code != http.StatusMethodNotAllowed {
		t.Errorf("post = %d", code)
	}
}

// Another schema is neither read nor written over; a source Termote does
// not know is reported as none, and a PUT sets it again.
func TestHcLayoutSourceOddDocuments(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	full := &authInfo{Kind: authSession, Role: roleFull}
	d.put(string(hcOwnDoc), `{"schema":2}`)
	if code, out := layoutSourceDo(t, s.m, full, http.MethodGet, ""); code != 200 || out["readable"] != false || out["source"] != nil {
		t.Errorf("get another schema = %d %v", code, out)
	}
	if code, out := layoutSourceDo(t, s.m, full, http.MethodPut, `{"source":"termote"}`); code != 409 || out["code"] != "own_layout_unknown" {
		t.Errorf("put over another schema = %d %v", code, out)
	}
	if raw, _ := d.get(string(hcOwnDoc)); string(raw) != `{"schema":2}` {
		t.Errorf("written: %s", raw)
	}
	d.put(string(hcOwnDoc), `{"schema":1,"source":"<b>elsewhere</b>","seeded":true,"groups":[{"id":"sp1","tabs":[{"id":"tb1","root":{"pane":"t1"}}]}]}`)
	code, out := layoutSourceDo(t, s.m, full, http.MethodGet, "")
	if code != 200 || out["readable"] != true || out["source"] != nil {
		t.Errorf("get an unknown source = %d %v", code, out)
	}
	if code, out := layoutSourceDo(t, s.m, full, http.MethodPut, `{"source":"herdr-app"}`); code != 200 || out["source"] != "herdr-app" {
		t.Errorf("put over an unknown source = %d %v", code, out)
	}
	raw, _ := d.get(string(hcOwnDoc))
	if l := mustLayout(t, string(raw)); l.Source != hcSourceApp || !l.Seeded || len(l.Groups) != 1 {
		t.Errorf("layout not kept: %s", raw)
	}
}

// On another backend it is not offered.
func TestHcLayoutSourceOtherBackend(t *testing.T) {
	m := &fakeMux{}
	full := &authInfo{Kind: authSession, Role: roleFull}
	if code, out := layoutSourceDo(t, m, full, http.MethodGet, ""); code != 200 || out["supported"] != false {
		t.Errorf("get = %d %v", code, out)
	}
	if code, _ := layoutSourceDo(t, m, full, http.MethodPut, `{"source":"termote"}`); code != http.StatusNotImplemented {
		t.Errorf("put = %d", code)
	}
}

// Set while running: the caps, the snapshot and an open stream's layout key
// follow at once, without a restart; set back to Termote, the layout it
// left comes back, never made again from herdr-app's.
func TestHcLayoutSourceSwitchLive(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	ctx := ctx5s(t)
	if err := s.m.editOwnDoc(ctx, zoomFirst); err != nil {
		t.Fatal(err)
	}
	app := `{"spaces":[{"id":"sp1","name":"app","folder":"/w","tabs":[{"id":"tb1","name":"","root":{"id":"tb1","type":"row","children":[{"id":"p1","type":"block","content":{"terminal":"t1"}},{"id":"p2","type":"block","content":{"terminal":"t2"}}]}}]}]}`
	v := d.put(string(hcAppDoc), app)
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": v})
	waitFor(t, func() bool { return s.m.state.hasDoc() })
	st := &hcStream{m: s.m, pane: "t1"}
	key := st.layoutKey()
	if wrote, err := s.m.setLayoutSource(ctx, hcSourceApp); err != nil || !wrote {
		t.Fatalf("set: %v %v", wrote, err)
	}
	if c := s.m.Caps(); c.PaneArrange || c.RenamePane || !c.RenameTab {
		t.Errorf("caps with herdr-app %+v", c)
	}
	if st.layoutKey() == key {
		t.Error("layout key unchanged")
	}
	snap, _ := s.m.Snapshot(ctx)
	if snap.Groups[0].Name != "app" || snap.Groups[0].Tabs[0].Layout.Zoomed {
		t.Errorf("snapshot does not follow herdr-app: %+v", snap.Groups[0])
	}
	if wrote, err := s.m.setLayoutSource(ctx, hcSourceTermote); err != nil || !wrote {
		t.Fatalf("set back: %v %v", wrote, err)
	}
	snap, _ = s.m.Snapshot(ctx)
	if l := snap.Groups[0].Tabs[0].Layout; l == nil || l.ZoomedPaneID != "t1" || !s.m.Caps().PaneArrange {
		t.Errorf("own layout after switching back: %+v", l)
	}
	time.Sleep(50 * time.Millisecond)
	if n := d.setCount(string(hcOwnDoc)); n != 3 || d.setCount(string(hcAppDoc)) != 0 {
		t.Errorf("%d termote-layout writes, %d herdr-app writes", n, d.setCount(string(hcAppDoc)))
	}
}

// Set to Termote on a core whose termote-layout was never seeded: it is
// made from herdr-app's at once.
func TestHcLayoutSourceSeedsOnSwitch(t *testing.T) {
	s := newHcSim(t)
	s.m.docRetry = 20 * time.Millisecond
	d := s.withDocs(t)
	d.put(string(hcAppDoc), seedSimApp)
	d.put(string(hcOwnDoc), `{"schema":1,"source":"herdr-app","groups":[]}`)
	if wrote, err := s.m.setLayoutSource(ctx5s(t), hcSourceTermote); err != nil || !wrote {
		t.Fatalf("set: %v %v", wrote, err)
	}
	waitFor(t, func() bool {
		raw, _ := d.get(string(hcOwnDoc))
		return mustLayout(t, string(raw)).Seeded
	})
	raw, _ := d.get(string(hcOwnDoc))
	if l := mustLayout(t, string(raw)); seedShape(l) != "sp1[tb2:t4 tb1:(t1/t2)]" || l.Source != "" {
		t.Errorf("termote-layout %s", raw)
	}
}
