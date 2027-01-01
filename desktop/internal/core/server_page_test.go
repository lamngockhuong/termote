package core

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func TestProxyServerStatus(t *testing.T) {
	p, h := newTestProxy(t, nil)
	if w := do(h, http.MethodGet, "/desktop/server-status", nil, withToken()); w.Code != 503 || code(t, w) != "server_unsupported" {
		t.Fatalf("no backend: %d %s", w.Code, w.Body)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	if w := do(h, http.MethodGet, "/desktop/server-status", nil, withToken()); w.Code != 503 {
		t.Fatalf("no hook: %d", w.Code)
	}
	var fail error
	p.ServerInfo = func(context.Context) (ServerInfo, error) {
		if fail != nil {
			return ServerInfo{}, fail
		}
		return ServerInfo{ServerStatus: ServerStatus{Running: true, Status: "ok", Version: "2.40.0", Supervisor: "systemd"}, Busy: OpWeb}, nil
	}
	for _, hdr := range []map[string]string{nil, {TokenHeader: "nope"}, withToken("Origin", "https://evil.example")} {
		if w := do(h, http.MethodGet, "/desktop/server-status", nil, hdr); w.Code != 403 {
			t.Fatalf("%v: %d", hdr, w.Code)
		}
	}
	if w := do(h, http.MethodPost, "/desktop/server-status", nil, withToken()); w.Code != 405 {
		t.Fatalf("POST: %d", w.Code)
	}
	w := do(h, http.MethodGet, "/desktop/server-status", nil, withToken())
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"busy":"web"`) || !strings.Contains(w.Body.String(), `"version":"2.40.0"`) {
		t.Fatalf("ok: %d %s", w.Code, w.Body)
	}
	fail = errors.New("exec: \"termote\": not found\nmore")
	if w := do(h, http.MethodGet, "/desktop/server-status", nil, withToken()); w.Code != 502 || code(t, w) != "server_failed" || strings.Contains(w.Body.String(), "more") {
		t.Fatalf("failed: %d %s", w.Code, w.Body)
	}
}

func TestProxyServerAction(t *testing.T) {
	p, h := newTestProxy(t, nil)
	body := func(s string) *strings.Reader { return strings.NewReader(s) }
	if w := do(h, http.MethodPost, "/desktop/server", body(`{"action":"stop"}`), withToken()); w.Code != 503 {
		t.Fatalf("no backend: %d", w.Code)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	var got []string
	answer := func(action string) (ServerAnswer, error) { return ServerAnswer{Started: true}, nil }
	p.ServerAction = func(_ context.Context, action string) (ServerAnswer, error) {
		got = append(got, action)
		return answer(action)
	}
	for _, hdr := range []map[string]string{nil, withToken("Origin", "https://evil.example"), withToken("Sec-Fetch-Site", "cross-site")} {
		if w := do(h, http.MethodPost, "/desktop/server", body(`{"action":"stop"}`), hdr); w.Code != 403 {
			t.Fatalf("%v: %d", hdr, w.Code)
		}
	}
	if w := do(h, http.MethodPut, "/desktop/server", body(`{"action":"stop"}`), withToken()); w.Code != 405 {
		t.Fatalf("PUT: %d", w.Code)
	}
	for _, b := range []string{"", "nope", `{"action":"stop"}` + strings.Repeat(" ", serverBodyMax)} {
		if w := do(h, http.MethodPost, "/desktop/server", body(b), withToken()); w.Code != 400 || code(t, w) != "bad_request" {
			t.Fatalf("body %.20q: %d %s", b, w.Code, w.Body)
		}
	}
	for _, a := range []string{"uninstall", "", "START", "start --lan"} {
		if w := do(h, http.MethodPost, "/desktop/server", body(`{"action":"`+a+`"}`), withToken()); w.Code != 400 || code(t, w) != "bad_action" {
			t.Fatalf("action %q: %d %s", a, w.Code, w.Body)
		}
	}
	if len(got) != 0 {
		t.Fatalf("ran on a refusal: %v", got)
	}
	if w := do(h, http.MethodPost, "/desktop/server", body(`{"action":"restart"}`), withToken()); w.Code != 200 || !strings.Contains(w.Body.String(), `"started":true`) {
		t.Fatalf("ok: %d %s", w.Code, w.Body)
	}
	answer = func(string) (ServerAnswer, error) { return ServerAnswer{}, nil }
	if w := do(h, http.MethodPost, "/desktop/server", body(`{"action":"stop"}`), withToken()); w.Code != 200 || !strings.Contains(w.Body.String(), `"started":false`) {
		t.Fatalf("cancelled: %d %s", w.Code, w.Body)
	}
	answer = func(string) (ServerAnswer, error) { return ServerAnswer{}, &ErrBusy{Op: OpUpdate} }
	if w := do(h, http.MethodPost, "/desktop/server", body(`{"action":"start"}`), withToken()); w.Code != 409 || code(t, w) != "busy" {
		t.Fatalf("busy: %d %s", w.Code, w.Body)
	}
	answer = func(string) (ServerAnswer, error) {
		return ServerAnswer{}, &CommandError{Message: "an update is running; wait for it to finish, then try again\nsecond"}
	}
	w := do(h, http.MethodPost, "/desktop/server", body(`{"action":"start"}`), withToken())
	if w.Code != 502 || code(t, w) != "server_failed" || !strings.Contains(w.Body.String(), "an update is running") || strings.Contains(w.Body.String(), "second") {
		t.Fatalf("failed: %d %s", w.Code, w.Body)
	}
	if strings.Join(got, ",") != "restart,stop,start,start" {
		t.Fatalf("actions %v", got)
	}
}

func TestFirstLine(t *testing.T) {
	if got := firstLine("  one\ntwo"); got != "one" {
		t.Fatalf("%q", got)
	}
	if got := firstLine(strings.Repeat("é", serverMessageMax+5)); len([]rune(got)) != serverMessageMax+1 || !strings.HasSuffix(got, "…") {
		t.Fatalf("long: %d", len([]rune(got)))
	}
}

var serverKeyRe = regexp.MustCompile(`href="/desktop/server\?start=1&amp;key=([0-9a-f]{32})"`)

// The offline page's Start is a link with a one-time key, taken only while
// the page tells Termote is not running; it only asks the app, which asks
// the user.
func TestProxyServerStartFromOfflinePage(t *testing.T) {
	p, h := newTestProxy(t, nil)
	info := OfflineInfo{Target: "WSL: Ubuntu"}
	p.Offline = func() OfflineInfo { return info }
	if body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String(); strings.Contains(body, "/desktop/server") {
		t.Fatalf("no hook: %s", body)
	}
	var asks atomic.Int32
	take := true
	p.StartServer = func(context.Context, OfflineChoice) bool { asks.Add(1); return take }
	page := func() string {
		t.Helper()
		body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String()
		m := serverKeyRe.FindStringSubmatch(body)
		if m == nil || !strings.Contains(body, "termote start --web=false") {
			t.Fatalf("button: %s", body)
		}
		return m[1]
	}
	goes := func(q, where string) {
		t.Helper()
		w := do(h, http.MethodGet, "/desktop/server?"+q, nil, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `content="0;url=`+where+`"`) {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body)
		}
	}
	stale := page()
	key := page()
	if key == stale {
		t.Fatal("the key is not new")
	}
	for _, q := range []string{"start=1", "start=1&key=" + stale, "start=1&key=" + strings.Repeat("0", 32), "start=1&key=" + key[:31], "key=" + key} {
		goes(q, "/desktop/offline")
	}
	if asks.Load() != 0 {
		t.Fatalf("%d asks without the key", asks.Load())
	}
	// HEAD and POST never ask.
	if w := do(h, http.MethodHead, "/desktop/server?start=1&key="+key, nil, nil); w.Code != 200 || asks.Load() != 0 {
		t.Fatalf("HEAD: %d %d", w.Code, asks.Load())
	}
	key = page()
	goes("start=1&key="+key, "/desktop/server")
	goes("start=1&key="+key, "/desktop/offline") // used up
	if asks.Load() != 1 {
		t.Fatalf("%d asks", asks.Load())
	}
	key = page()
	goes("start=1&key="+key, "/desktop/offline") // within retryEvery
	p.lastServerStart.Store(0)
	key = page()
	take = false
	goes("start=1&key="+key, "/desktop/offline") // the user said no
	if asks.Load() != 2 {
		t.Fatalf("%d asks", asks.Load())
	}
	// Any other state of the offline page: no button, and a key from
	// before is refused.
	for _, other := range []OfflineInfo{
		{Target: "WSL: Ubuntu", Missing: true},
		{Target: "WSL: Ubuntu", Old: true, Version: "2.37.0"},
		{Target: "WSL: Ubuntu", Reached: true},
		{},
	} {
		p.lastServerStart.Store(0)
		info = OfflineInfo{Target: "WSL: Ubuntu"}
		key = page()
		info = other
		if body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String(); strings.Contains(body, "/desktop/server") {
			t.Fatalf("%+v: button %s", other, body)
		}
		goes("start=1&key="+key, "/desktop/offline")
		info = OfflineInfo{Target: "WSL: Ubuntu"}
		goes("start=1&key="+key, "/desktop/offline") // the page above cleared it
	}
	if asks.Load() != 2 {
		t.Fatalf("%d asks in another state", asks.Load())
	}
}

func TestProxyServerProgressPage(t *testing.T) {
	p, h := newTestProxy(t, nil)
	get := func() string {
		w := do(h, http.MethodGet, "/desktop/server", nil, nil)
		if w.Header().Get("Content-Security-Policy") != pagePolicy {
			t.Fatalf("headers %v", w.Header())
		}
		return w.Body.String()
	}
	if body := get(); !strings.Contains(body, `content="0;url=/desktop/offline"`) {
		t.Fatalf("no hook: %s", body)
	}
	op := ServerOpStatus{}
	p.ServerOp = func() ServerOpStatus { return op }
	if body := get(); !strings.Contains(body, `content="0;url=/desktop/offline"`) {
		t.Fatalf("idle: %s", body)
	}
	for _, c := range []struct {
		op   ServerOpStatus
		want []string
		not  string
	}{
		{ServerOpStatus{State: OpRunning, Action: ActionStart, Target: "<T>"}, []string{"Starting Termote on &lt;T&gt;", `content="1;url=/desktop/server"`}, ""},
		{ServerOpStatus{State: OpRunning, Action: ActionRestart, Target: "T"}, []string{"Restarting Termote on T"}, ""},
		{ServerOpStatus{State: OpDone, Action: ActionStart, Target: "T"}, []string{"is running", `content="1;url=/desktop/retry"`}, ""},
		{ServerOpStatus{State: OpDone, Action: ActionStart, Target: "T", Warning: "the <PATH>"}, []string{"the &lt;PATH&gt;", `href="/desktop/retry"`}, "http-equiv"},
		{ServerOpStatus{State: OpDone, Action: ActionStop, Target: "T"}, []string{"was stopped"}, "http-equiv"},
		{ServerOpStatus{State: OpFailed, Action: ActionStart, Target: "T", Message: "<b>no tmux</b>"}, []string{"did not start", "&lt;b&gt;no tmux&lt;/b&gt;", `href="/desktop/offline"`}, "http-equiv"},
	} {
		op = c.op
		body := get()
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("%+v: no %q in %s", c.op, w, body)
			}
		}
		if c.not != "" && strings.Contains(body, c.not) {
			t.Errorf("%+v: %q in %s", c.op, c.not, body)
		}
	}
}
