package main

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// slotsServer is the route alone, of a machine whose default is 3 slots.
func slotsServer(t *testing.T, rows []gateHistoryRow) (http.Handler, *gateHome, *gateBoards) {
	t.Helper()
	h := adviceHome(t, rows)
	c, _, _ := h.cli()
	w := c.watcher(watchServer, testWatch(t, h.gates(), watchServer).sampler)
	w.volumes = func(context.Context, gateConfig) volumeLooks { return volumeLooks{} }
	boards := &gateBoards{watch: w}
	mux := http.NewServeMux()
	registerGateSlotsRoute(mux, c, boards, hostAllowlist{})
	return mux, h, boards
}

var slotsUser = &authInfo{Kind: authSession, Role: roleFull}

func slotsAsk(h http.Handler, as *authInfo, method, body string) (int, string) {
	req := apiRequest(method, "/api/mux/gate/slots", body)
	if as != nil {
		req = req.WithContext(withAuth(req.Context(), *as))
	}
	rec := serve(h, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func gateUserFile(t *testing.T, h *gateHome) string {
	t.Helper()
	c, _, _ := h.cli()
	b, err := os.ReadFile(c.gateConfigFile())
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(b)), "")
}

func TestGateSlotsReadAndChange(t *testing.T) {
	logs := captureLog(t)
	h, home, _ := slotsServer(t, nil)
	home.config(`{"maxWait": "20m", "unknown": 1}`)
	ask := func(method, body string, want gateSlotsAnswer) {
		t.Helper()
		code, text := slotsAsk(h, slotsUser, method, body)
		var a gateSlotsAnswer
		if err := json.Unmarshal([]byte(text), &a); code != http.StatusOK || err != nil {
			t.Fatalf("%s %s = %d %s", method, body, code, text)
		}
		if a.Advice == nil || a.Advice.Action != gateNotEnough || a.Advice.Slots != want.Slots {
			t.Errorf("%s %s: advice = %s", method, body, text)
		}
		if a.Advice = nil; a != want {
			t.Errorf("%s %s = %+v, want %+v", method, body, a, want)
		}
	}
	ask("GET", "", gateSlotsAnswer{Slots: 3, Default: 3, Max: 16, CanChange: true})
	ask("PUT", `{"slots": 5}`, gateSlotsAnswer{Slots: 5, Default: 3, Custom: true, Max: 16, CanChange: true})
	ask("GET", "", gateSlotsAnswer{Slots: 5, Default: 3, Custom: true, Max: 16, CanChange: true})
	if s := gateUserFile(t, home); s != `{"maxWait":"20m","slots":5,"unknown":1}` {
		t.Errorf("settings = %s", s)
	}
	ask("PUT", `{"slots": 3}`, gateSlotsAnswer{Slots: 3, Default: 3, Custom: true, Max: 16, CanChange: true})
	ask("PUT", `{"slots": null}`, gateSlotsAnswer{Slots: 3, Default: 3, Max: 16, CanChange: true})
	if s := gateUserFile(t, home); s != `{"maxWait":"20m","unknown":1}` {
		t.Errorf("settings = %s", s)
	}
	for _, want := range []string{`audit: gate_slots from="default" to="5" by="password" via="session"`, `from="5" to="3"`, `from="3" to="default"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("no %q in %s", want, logs)
		}
	}
	// A value nobody can use is replaced, and not put into the log.
	home.config(`{"slots": "acme"}`)
	ask("GET", "", gateSlotsAnswer{Slots: 3, Default: 3, Max: 16, CanChange: true})
	ask("PUT", `{"slots": 16}`, gateSlotsAnswer{Slots: 16, Default: 3, Custom: true, Max: 16, CanChange: true})
	if s := logs.String(); !strings.Contains(s, `from="invalid" to="16"`) || strings.Contains(s, "acme") {
		t.Errorf("log = %s", s)
	}
}

func TestGateSlotsBadBody(t *testing.T) {
	h, home, _ := slotsServer(t, nil)
	home.config(`{"slots": 4}`)
	for _, body := range []string{"", "{}", "null", "[]", "3", `"3"`, `{"slots": "3"}`, `{"slots": 2.5}`, `{"slots": 3.0}`, `{"slots": 3e0}`, `{"slots": 0}`,
		`{"slots": -1}`, `{"slots": 17}`, `{"slots": 99999999999999999999}`, `{"slots": true}`, `{"slots": [3]}`, `{"slots": {}}`, `{"Slots": 3}`,
		`{"slots": 3, "maxWait": "0"}`, `{"slots": false, "slots": 3}`, `{"slots": 3, "slots": null}`, `{"slots": 3, "slots": 3}`, `{"slots": 3} {}`, `{"slots": 3}]`, `{"slots": 3`, `{"slots": ` + strings.Repeat(" ", gateSlotsBody) + `3}`} {
		if code, text := slotsAsk(h, slotsUser, "PUT", body); code != http.StatusBadRequest || !strings.Contains(text, `"gate_slots_invalid"`) {
			t.Errorf("%.40q = %d %s", body, code, text)
		}
	}
	if s := gateUserFile(t, home); s != `{"slots":4}` {
		t.Errorf("settings = %s", s)
	}
}

func TestGateSlotsWho(t *testing.T) {
	h, home, _ := slotsServer(t, nil)
	bridge := func(r role, origin string) *authInfo {
		return &authInfo{Kind: authMachine, Role: r, OriginAuth: origin}
	}
	for name, x := range map[string]struct {
		as        *authInfo
		read, may bool
	}{
		"signed in":            {slotsUser, true, true},
		"full device":          {&authInfo{Kind: authDevice, Role: roleFull}, true, true},
		"view-only device":     {&authInfo{Kind: authDevice, Role: roleView}, false, false},
		"CLI":                  {&authInfo{Kind: authLocal, Role: roleFull}, true, false},
		"Basic auth":           {&authInfo{Kind: authBasic, Role: roleFull}, true, false},
		"no sign-in":           {nil, true, false},
		"browser there":        {bridge(roleFull, "password"), true, true},
		"device there":         {bridge(roleFull, "device"), true, true},
		"view-only there":      {bridge(roleView, "device"), false, false},
		"CLI there":            {bridge(roleFull, "socket"), true, false},
		"Basic auth there":     {bridge(roleFull, "basic"), true, false},
		"no sign-in there":     {bridge(roleFull, "none"), true, false},
		"an older one, unsaid": {bridge(roleFull, ""), true, false},
	} {
		home.config(`{"slots": 4}`)
		code, text := slotsAsk(h, x.as, "GET", "")
		if x.read && (code != http.StatusOK || strings.Contains(text, `"canChange":true`) != x.may) || !x.read && (code != http.StatusForbidden || !strings.Contains(text, "view_only")) {
			t.Errorf("%s: GET = %d %s", name, code, text)
		}
		code, text = slotsAsk(h, x.as, "PUT", `{"slots": 5}`)
		refusal := map[bool]string{true: "run_user_only", false: "view_only"}[x.read]
		if x.may != (code == http.StatusOK) || !x.may && (code != http.StatusForbidden || !strings.Contains(text, refusal)) {
			t.Errorf("%s: PUT = %d %s", name, code, text)
		}
		if want := map[bool]string{true: `{"slots":5}`, false: `{"slots":4}`}[x.may]; gateUserFile(t, home) != want {
			t.Errorf("%s: settings = %s", name, gateUserFile(t, home))
		}
		// Who may not is told so whatever the body holds.
		if code, _ := slotsAsk(h, x.as, "PUT", `x`); !x.may && code != http.StatusForbidden {
			t.Errorf("%s: PUT of nothing = %d", name, code)
		}
	}
	for _, method := range []string{"POST", "DELETE", "PATCH", "HEAD"} {
		if code, _ := slotsAsk(h, slotsUser, method, "{}"); code != http.StatusMethodNotAllowed {
			t.Errorf("%s = %d", method, code)
		}
	}
}

// The whole server: another site reaches neither, and without a sign-in to it
// nobody changes the number.
func TestGateSlotsServer(t *testing.T) {
	home := adviceHome(t, nil)
	c, _, _ := home.cli()
	server := func(change func(*serveConfig)) http.Handler {
		cfg := testConfig(t)
		cfg.GateWatch, cfg.DevicesDir = c.serverGateWatch, filepath.Join(t.TempDir(), "devices")
		change(&cfg)
		h, _, _, _, err := buildServerWith(cfg, &fakeMux{})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	h := server(func(*serveConfig) {})
	full, view := pairDevice(t, h, "full"), pairDevice(t, h, "view")
	const path = "/api/mux/gate/slots"
	if rec := serve(h, asDevice("PUT", path, `{"slots": 5}`, full)); rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("a device: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, asDevice("PUT", path, `{"slots": 6}`, view)); rec.Code != http.StatusForbidden {
		t.Errorf("a view-only device: %d", rec.Code)
	}
	if rec := serve(h, apiRequest("PUT", path, `{"slots": 6}`)); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "run_user_only") {
		t.Errorf("the password alone: %d %s", rec.Code, rec.Body)
	}
	for _, method := range []string{"GET", "PUT"} {
		cross := asDevice(method, path, `{"slots": 6}`, full)
		cross.Header.Set("Origin", "https://evil.example")
		cross.Header.Set("Sec-Fetch-Site", "cross-site")
		if rec := serve(h, cross); rec.Code != http.StatusForbidden {
			t.Errorf("%s from another site: %d", method, rec.Code)
		}
	}
	form := asDevice("PUT", path, `{"slots": 6}`, full)
	form.Header.Set("Content-Type", "text/plain")
	if rec := serve(h, form); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("not JSON: %d", rec.Code)
	}
	open := server(func(cfg *serveConfig) { cfg.NoAuth = true })
	if rec := serve(open, apiRequest("PUT", path, `{"slots": 6}`)); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "run_user_only") {
		t.Errorf("without sign-in: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(open, apiRequest("GET", path, "")); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"canChange":false`) {
		t.Errorf("without sign-in: %d %s", rec.Code, rec.Body)
	}
	if s := gateUserFile(t, home); s != `{"slots":5}` {
		t.Errorf("settings = %s", s)
	}
}

// A file Termote cannot read is not written over, and what is wrong with it
// is not told.
func TestGateSlotsDamagedFile(t *testing.T) {
	h, home, _ := slotsServer(t, nil)
	home.config(`{"slots": "acme`)
	for _, method := range []string{"GET", "PUT"} {
		code, text := slotsAsk(h, slotsUser, method, `{"slots": 5}`)
		if code != http.StatusConflict || !strings.Contains(text, `"gate_settings_unreadable"`) || strings.Contains(text, gateConfigName) || strings.Contains(text, "JSON") {
			t.Errorf("%s = %d %s", method, code, text)
		}
	}
	if s := gateUserFile(t, home); s != `{"slots":"acme` {
		t.Errorf("settings = %s", s)
	}
}

// Why the system refused to read the file is in the log alone.
func TestGateSlotsUnreadableFile(t *testing.T) {
	logs := captureLog(t)
	h, home, _ := slotsServer(t, nil)
	c, _, _ := home.cli()
	if err := os.MkdirAll(c.gateConfigFile(), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "PUT"} {
		code, text := slotsAsk(h, slotsUser, method, `{"slots": 5}`)
		if code != http.StatusConflict || strings.Contains(text, gateConfigName) {
			t.Errorf("%s = %d %s", method, code, text)
		}
	}
	if s := logs.String(); strings.Count(s, "gate slots: the settings: ") != 2 || strings.Contains(s, "cannot be read") {
		t.Errorf("log = %s", s)
	}
}

func TestGateSlotsSystemError(t *testing.T) {
	logs := captureLog(t)
	h, home, _ := slotsServer(t, nil)
	c, _, _ := home.cli()
	if err := os.MkdirAll(filepath.Join(c.configDir(), "gate.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	code, text := slotsAsk(h, slotsUser, "PUT", `{"slots": 5}`)
	if code != http.StatusInternalServerError || strings.Contains(text, "gate.lock") || !strings.Contains(logs.String(), "gate slots: ") {
		t.Errorf("PUT = %d %s, log %s", code, text, logs)
	}
}

func TestGateSlotsAdvice(t *testing.T) {
	h, home, _ := slotsServer(t, advised(30, 3, firsts(10, waitedIdle)))
	home.config(`{"slots": 2}`)
	if code, text := slotsAsk(h, slotsUser, "GET", ""); code != http.StatusOK || !strings.Contains(text, `"advice":{"action":"raise","slots":2,"suggested":3,`) || strings.Contains(text, "go build") {
		t.Errorf("GET = %d %s", code, text)
	}
	// What cannot be read costs the advice only.
	file := home.gates().historyFile()
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o700); err != nil {
		t.Fatal(err)
	}
	if code, text := slotsAsk(h, slotsUser, "GET", ""); code != http.StatusOK || !strings.Contains(text, `"slots":2,`) || !strings.Contains(text, `"advice":null`) {
		t.Errorf("without a history = %d %s", code, text)
	}
}

// Settings on a disk that gives no answer end the wait, not the server.
func TestGateSlotsStuckSettings(t *testing.T) {
	h, _, boards := slotsServer(t, nil)
	boards.watch.sampler.looks = stuckLooks("the gate's own settings")
	if code, text := slotsAsk(h, slotsUser, "GET", ""); code != http.StatusInternalServerError || strings.Contains(text, "in time") {
		t.Errorf("GET = %d %s", code, text)
	}
	// A change that was made is not told as a failure.
	for body, want := range map[string]string{
		`{"slots": 5}`:    `{"slots":5,"default":3,"custom":true,"max":16,"canChange":true,"advice":null}`,
		`{"slots": null}`: `{"slots":3,"default":3,"custom":false,"max":16,"canChange":true,"advice":null}`,
	} {
		if code, text := slotsAsk(h, slotsUser, "PUT", body); code != http.StatusOK || text != want {
			t.Errorf("PUT %s = %d %s", body, code, text)
		}
	}
}

// Two writers of the file lose nothing of each other.
func TestGateSlotsWritersTogether(t *testing.T) {
	h, home, _ := slotsServer(t, nil)
	keys := []string{"cpuHold", "memoryHold", "diskHold", "latencyHold"}
	var all sync.WaitGroup
	for _, key := range keys {
		all.Go(func() {
			c, _, _ := home.cli()
			if err := c.cmdGate([]string{"config", "set", key, "80"}); err != nil {
				t.Error(err)
			}
		})
		all.Go(func() {
			if code, text := slotsAsk(h, slotsUser, "PUT", `{"slots": 7}`); code != http.StatusOK {
				t.Errorf("PUT = %d %s", code, text)
			}
		})
	}
	all.Wait()
	var got map[string]int
	if err := json.Unmarshal([]byte(gateUserFile(t, home)), &got); err != nil {
		t.Fatal(err)
	}
	if want := append(slices.Clone(keys), "slots"); !slices.Equal(slices.Sorted(maps.Keys(got)), slices.Sorted(slices.Values(want))) || got["slots"] != 7 {
		t.Errorf("settings = %v", got)
	}
}

// A look at the queue that began before a change answers who waited for it
// already; whoever asks after the change reads the new number.
func TestGateBoardsAfterChange(t *testing.T) {
	h, home, boards := slotsServer(t, nil)
	home.config(`{"slots": 2}`)
	began, goOn := make(chan struct{}, 1), make(chan struct{})
	settings, first := boards.watch.settings, true
	var mu sync.Mutex
	boards.watch.settings = func() (gateConfig, error) {
		cfg, err := settings()
		mu.Lock()
		held := first
		first = false
		mu.Unlock()
		if held {
			began <- struct{}{}
			<-goOn
		}
		return cfg, err
	}
	old := make(chan gateBoard, 1)
	go func() { b, _ := boards.get(context.Background()); old <- b }()
	<-began
	if code, text := slotsAsk(h, slotsUser, "PUT", `{"slots": 5}`); code != http.StatusOK {
		t.Fatalf("PUT = %d %s", code, text)
	}
	if b, ok := boards.get(t.Context()); !ok || b.Slots.Limit != 5 {
		t.Errorf("while the old look goes on = %+v", b.Slots)
	}
	close(goOn)
	if b := <-old; b.Slots.Limit != 2 {
		t.Errorf("the old look = %+v", b.Slots)
	}
	if b, ok := boards.get(t.Context()); !ok || b.Slots.Limit != 5 {
		t.Errorf("after the old look = %+v", b.Slots)
	}
	if code, _ := slotsAsk(h, slotsUser, "PUT", `{"slots": 6}`); code != http.StatusOK {
		t.Fatal(code)
	}
	if b, ok := boards.get(t.Context()); !ok || b.Slots.Limit != 6 {
		t.Errorf("right after an answer = %+v", b.Slots)
	}
}

// Through the proxy a question gives up soon, and a change that got no answer
// says that it may have been made.
func TestMachineProxyGateSlots(t *testing.T) {
	oldGate, oldHeader := machineGateWait, machineResponseHeaderWait
	machineGateWait, machineResponseHeaderWait = 100*time.Millisecond, 700*time.Millisecond
	t.Cleanup(func() { machineGateWait, machineResponseHeaderWait = oldGate, oldHeader })
	path := filepath.Join(t.TempDir(), "machines.json")
	id := "0123456789abcdef"
	saveMachines(path, []machineRecord{testMachine(id, "Box", "box")})
	mm := newMachineManager(path, &muteDialer{fakeDialer{t: t}})
	t.Cleanup(mm.stop)
	mux := http.NewServeMux()
	hub := newStreamHub(4)
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	registerMachineProxy(mux, &agentAPI{machines: mm}, hub, hostAllowlist{}, "")
	for _, x := range []struct {
		method, code string
		least, most  time.Duration
	}{{"GET", "machine_offline", 0, 600 * time.Millisecond}, {"PUT", "machine_maybe_sent", 600 * time.Millisecond, 10 * time.Second}} {
		req := httptest.NewRequest(x.method, "/api/machines/"+id+"/mux/gate/slots", strings.NewReader(`{"slots": 3}`))
		req.Host = "localhost:7680"
		start := time.Now()
		rec := serve(mux, onLocalSocket(req))
		if took := time.Since(start); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), x.code) || took < x.least || took > x.most {
			t.Errorf("%s = %d %s after %v", x.method, rec.Code, rec.Body, took)
		}
	}
	for rest, ok := range map[string]bool{"gate": true, "gate/slots": true, "gate/slots/x": false, "gate/": false, "gate/other": false} {
		if machineRouteRe.MatchString(rest) != ok {
			t.Errorf("route %q allowed = %v", rest, !ok)
		}
	}
	if machineReadRe.MatchString("gate/slots") || machineAuditPath("gate/slots") != "gate/slots" {
		t.Error("a change of the slots is not told as one")
	}
}
