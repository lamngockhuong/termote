package core

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

const testToken = "tok"

// testFiles is a built PWA: index.html with its theme script, a sandbox page.
var testFiles = fstest.MapFS{
	"index.html":                         {Data: []byte("<html><script>theme()</script></html>")},
	"assets/app.js":                      {Data: []byte("app")},
	"assets/mermaid-sandbox-abc123.html": {Data: []byte("<script>draw()</script>")},
}

// newTestProxy is a proxy whose files handler answers "file:<path>".
func newTestProxy(t *testing.T, b *Backend) (*Proxy, http.Handler) {
	t.Helper()
	p := NewProxy(testToken, "wails://localhost", NewPolicies(testFiles, "wails://localhost"))
	if b != nil {
		p.SetBackend(b)
	}
	files := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "file:"+r.URL.Path)
	})
	return p, p.Middleware(files)
}

func do(h http.Handler, method, target string, body io.Reader, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, body)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func withToken(extra ...string) map[string]string {
	h := map[string]string{TokenHeader: testToken}
	for i := 0; i+1 < len(extra); i += 2 {
		h[extra[i]] = extra[i+1]
	}
	return h
}

func code(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return body["code"]
}

func TestNewTokenAndOrigin(t *testing.T) {
	a, b := NewToken(), NewToken()
	if len(a) != 64 || a == b {
		t.Fatalf("tokens %q %q", a, b)
	}
	if appOrigin("windows") != "http://wails.localhost" || appOrigin("linux") != "wails://localhost" || AppOrigin() == "" {
		t.Fatal("origins")
	}
	p := NewProxy("t", "o", NewPolicies(testFiles, "o"))
	if p.Token() != "t" {
		t.Fatal("Token")
	}
}

func TestProxyAPIForwardsWithTheAppsCookies(t *testing.T) {
	b := newFakeBackend(t, "serve")
	_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: "dev1"}})
	_, h := newTestProxy(t, b)
	w := do(h, http.MethodPost, "/api/echo?q=1", strings.NewReader("body"), withToken(
		"Cookie", "page=1", "Origin", "wails://localhost", "Referer", "wails://localhost/x", "Sec-Fetch-Site", "same-origin"))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d %s", w.Code, w.Body)
	}
	var got map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	want := map[string]string{
		"method": "POST", "path": "/api/echo", "query": "q=1", "host": serverHost, "cookie": "termote_dev=dev1",
		"origin": serverOrigin, "site": "same-origin", "token": "", "referer": "", "body": "body",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q", k, got[k], v)
		}
	}
	// A GET without Origin goes without one.
	w = do(h, http.MethodGet, "/api/echo", nil, withToken())
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got["origin"] != "" || got["cookie"] != "termote_dev=dev1" {
		t.Fatalf("GET: %v", got)
	}
}

func TestProxyAPIKeepsCookiesFromThePage(t *testing.T) {
	b := newFakeBackend(t, "serve")
	_, h := newTestProxy(t, b)
	w := do(h, http.MethodGet, "/api/setcookie?name=termote_session&value=s9", nil, withToken())
	if w.Code != http.StatusNoContent || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("status %d, Set-Cookie %q", w.Code, w.Header().Get("Set-Cookie"))
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control %q", w.Header().Get("Cache-Control"))
	}
	if got := b.Cookies.Header(); got != "termote_session=s9" {
		t.Fatalf("kept %q", got)
	}
	w = do(h, http.MethodGet, "/api/setcookie?name=termote_session&maxage=-1", nil, withToken())
	if got := b.Cookies.Header(); got != "" {
		t.Fatalf("after delete %q", got)
	}
	// The server's own Cache-Control stays; an absolute Location becomes relative.
	if w = do(h, http.MethodGet, "/api/cached", nil, withToken()); w.Header().Get("Cache-Control") != "max-age=60" {
		t.Fatalf("cached: %q", w.Header().Get("Cache-Control"))
	}
	if w = do(h, http.MethodGet, "/api/redirect", nil, withToken()); w.Header().Get("Location") != "/elsewhere?x=1" {
		t.Fatalf("Location %q", w.Header().Get("Location"))
	}
}

func TestProxyAPIRefusals(t *testing.T) {
	b := newFakeBackend(t, "serve")
	_, h := newTestProxy(t, b)
	for _, tc := range []struct {
		name   string
		path   string
		hdr    map[string]string
		status int
		code   string
	}{
		{"no token", "/api/echo", nil, 403, "desktop_refused"},
		{"wrong token", "/api/echo", map[string]string{TokenHeader: "tok2"}, 403, "desktop_refused"},
		{"other origin", "/api/echo", withToken("Origin", "null"), 403, "desktop_refused"},
		{"cross-site", "/api/echo", withToken("Sec-Fetch-Site", "cross-site"), 403, "desktop_refused"},
		{"feed", "/api/mux/desktop/events", withToken(), 404, "not_found"},
		{"feed root", "/api/mux/desktop", withToken(), 404, "not_found"},
		{"upgrade", "/api/mux/stream", withToken("Upgrade", "websocket"), 501, "unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := do(h, http.MethodGet, tc.path, nil, tc.hdr)
			if w.Code != tc.status || code(t, w) != tc.code {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestProxyAPIWithoutBackend(t *testing.T) {
	_, h := newTestProxy(t, nil)
	w := do(h, http.MethodGet, "/api/echo", nil, withToken("Cookie", "a=b"))
	if w.Code != http.StatusBadGateway || code(t, w) != "desktop_unreachable" {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

func TestProxyWailsRoutes(t *testing.T) {
	_, h := newTestProxy(t, nil)
	call := `{"object":1,"method":1}`
	if w := do(h, http.MethodPost, "/wails/runtime", strings.NewReader(call), nil); w.Body.String() != "file:/wails/runtime" {
		t.Fatalf("runtime: %s", w.Body)
	}
	if w := do(h, http.MethodPost, "/wails/runtime", strings.NewReader(call), map[string]string{"Origin": "wails://localhost"}); w.Code != 200 {
		t.Fatalf("own origin: %d", w.Code)
	}
	if w := do(h, http.MethodPost, "/wails/stream/x", nil, map[string]string{"Origin": "null"}); w.Code != 403 {
		t.Fatalf("null origin: %d", w.Code)
	}
}

func TestProxyFiles(t *testing.T) {
	_, h := newTestProxy(t, nil)
	w := do(h, http.MethodGet, "/assets/app.js", nil, nil)
	if w.Body.String() != "file:/assets/app.js" || w.Header().Get("X-Frame-Options") != "DENY" ||
		!strings.Contains(w.Header().Get("Content-Security-Policy"), "connect-src 'self'") {
		t.Fatalf("file: %s %v", w.Body, w.Header())
	}
	for _, route := range []string{"/login", "/pair", "/s/x"} {
		if w := do(h, http.MethodGet, route+"?next=/", nil, nil); w.Body.String() != "file:/" {
			t.Fatalf("%s served %s", route, w.Body)
		}
	}
	if w := do(h, http.MethodPost, "/login", nil, nil); w.Body.String() != "file:/login" {
		t.Fatalf("POST /login served %s", w.Body)
	}
	w = do(h, http.MethodGet, "/assets/mermaid-sandbox-abc123.html", nil, nil)
	if w.Header().Get("X-Frame-Options") != "SAMEORIGIN" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox allow-scripts") {
		t.Fatalf("sandbox headers %v", w.Header())
	}
	for _, p := range []string{"/", "", "/dir/", "/a.b"} {
		if isPageRoute(p) {
			t.Errorf("isPageRoute(%q)", p)
		}
	}
}

func TestProxyOwnRoutes(t *testing.T) {
	p, h := newTestProxy(t, nil)
	if w := do(h, http.MethodPost, "/desktop/prefs", strings.NewReader(`{}`), nil); w.Code != 403 {
		t.Fatalf("no token: %d", w.Code)
	}
	if w := do(h, http.MethodPost, "/desktop/nope", nil, withToken()); w.Code != 404 {
		t.Fatalf("unknown: %d", w.Code)
	}
	w := do(h, http.MethodPost, "/desktop/prefs", strings.NewReader(`{"locale":"vi"}`), withToken())
	if w.Code != http.StatusNoContent || p.Prefs.Locale() != "vi" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("prefs: %d %s", w.Code, p.Prefs.Locale())
	}
	if w := do(h, http.MethodPost, "/desktop/badge", strings.NewReader(`{"count":1}`), withToken()); w.Code != 404 {
		t.Fatalf("badge without a way to show it: %d", w.Code)
	}
	var shown []int
	p.Badge = NewBadge(func(n int) error {
		shown = append(shown, n)
		return nil
	})
	if w := do(h, http.MethodPost, "/desktop/badge", strings.NewReader(`{"count":1}`), nil); w.Code != 403 || shown != nil {
		t.Fatalf("badge without token: %d %v", w.Code, shown)
	}
	if w := do(h, http.MethodPost, "/desktop/badge", strings.NewReader(`{"count":1}`), withToken("Origin", "https://evil.example")); w.Code != 403 || shown != nil {
		t.Fatalf("badge from another origin: %d %v", w.Code, shown)
	}
	w = do(h, http.MethodPost, "/desktop/badge", strings.NewReader(`{"count":3}`), withToken())
	if w.Code != http.StatusNoContent || len(shown) != 1 || shown[0] != 3 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("badge: %d %v", w.Code, shown)
	}
}

// The page shows the installer of the OS Termote runs on: PowerShell's on
// Windows itself, the shell's inside a WSL distro reached from there.
func TestOfflinePageInstallCommand(t *testing.T) {
	const sh, ps = "curl -fsSL https://termote.ohnice.app/install.sh | sh\n", "irm https://termote.ohnice.app/install.ps1 | iex\n"
	for _, c := range []struct {
		name, local string
		target      Target
		want, not   string
	}{
		{"Windows", "windows", NativeTarget(""), ps, "install.sh"},
		{"WSL", "windows", WSLTarget("Ubuntu"), sh, "install.ps1"},
		{"Linux", "linux", NativeTarget(""), sh, "install.ps1"},
		{"macOS", "darwin", NativeTarget(""), sh, "install.ps1"},
	} {
		info := OfflineInfo{Target: c.target.Label, GOOS: targetGOOS(c.target, c.local)}
		missing, old := info, info
		missing.Missing = true
		old.Old, old.Version = true, "1.9.0"
		for state, page := range map[string]string{
			"missing\ntermote start --web=false": offlinePage("en", missing, false),
			"old\ntermote restart":               offlinePage("en", old, false),
		} {
			_, next, _ := strings.Cut(state, "\n")
			if !strings.Contains(page, "<pre>"+c.want+next+"</pre>") || strings.Contains(page, c.not) {
				t.Errorf("%s, %s: %s", c.name, state, page)
			}
		}
	}
}

func TestProxyOfflinePages(t *testing.T) {
	p, h := newTestProxy(t, nil)
	p.Offline = func() OfflineInfo {
		return OfflineInfo{Target: "WSL: <Ubuntu>", Message: "no <b>server</b>"}
	}
	w := do(h, http.MethodGet, "/desktop/offline", nil, nil)
	body := w.Body.String()
	if w.Code != 200 || w.Header().Get("Content-Security-Policy") != pagePolicy ||
		!strings.Contains(body, "WSL: &lt;Ubuntu&gt;") || !strings.Contains(body, "no &lt;b&gt;server&lt;/b&gt;") ||
		!strings.Contains(body, "termote start --web=false") || strings.Contains(body, "install.sh") {
		t.Fatalf("offline: %d %s", w.Code, body)
	}
	p.Offline = func() OfflineInfo { return OfflineInfo{Target: "This computer", Missing: true} }
	if body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String(); !strings.Contains(body, "not installed") ||
		!strings.Contains(body, "install.sh") || strings.Contains(body, "Termote said") {
		t.Fatalf("missing: %s", body)
	}
	p.Offline = func() OfflineInfo { return OfflineInfo{Target: "This computer", Old: true, Version: "2.37.0"} }
	if body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String(); !strings.Contains(body, "(v2.37.0) is older than 2.38.0") ||
		!strings.Contains(body, "<pre>termote update</pre>") || !strings.Contains(body, "brew upgrade termote &amp;&amp; termote restart") ||
		strings.Contains(body, "install.sh") || strings.Contains(body, "not running") {
		t.Fatalf("old: %s", body)
	}
	// Before 1.10.0, its own update checks no signature: the installer.
	p.Offline = func() OfflineInfo { return OfflineInfo{Target: "This computer", Old: true, Version: "1.9.0"} }
	if body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String(); !strings.Contains(body, "install.sh") ||
		strings.Contains(body, "termote update") {
		t.Fatalf("old before 1.10.0: %s", body)
	}
	if w := do(h, http.MethodPost, "/desktop/offline", nil, nil); w.Code != 405 {
		t.Fatalf("POST: %d", w.Code)
	}
	p.Retry = func(*http.Request) (string, error) { return "", errors.New("still down") }
	if w := do(h, http.MethodGet, "/desktop/retry", nil, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Try again") {
		t.Fatalf("retry failed: %d", w.Code)
	}
	// Right after a start, the page is answered without starting again.
	p.Retry = func(*http.Request) (string, error) { t.Fatal("retried too soon"); return "", nil }
	if w := do(h, http.MethodGet, "/desktop/retry", nil, nil); w.Code != 200 {
		t.Fatalf("retry too soon: %d", w.Code)
	}
	p.lastRetry.Store(0)
	p.Retry = func(*http.Request) (string, error) { return "", nil }
	// Reached: on to Termote with a page that reloads there, not a 3xx.
	if w := do(h, http.MethodGet, "/desktop/retry", nil, nil); w.Code != 200 || w.Header().Get("Location") != "" ||
		!strings.Contains(w.Body.String(), `content="0;url=/"`) {
		t.Fatalf("retry ok: %d %v %s", w.Code, w.Header(), w.Body)
	}
	// A deep link held for the startup page goes with it; anything but a
	// link of the app's never does.
	for held, want := range map[string]string{
		"/?machine=0123456789abcdef#/s/a/b/c": `url=/?machine=0123456789abcdef#/s/a/b/c"`,
		"https://example.com/":                `content="0;url=/"`,
	} {
		p.Retry = func(*http.Request) (string, error) { return held, nil }
		p.lastRetry.Store(0)
		if w := do(h, http.MethodGet, "/desktop/retry", nil, nil); !strings.Contains(w.Body.String(), want) {
			t.Fatalf("held %q: %s", held, w.Body)
		}
	}
	p.Offline = nil
	if w := do(h, http.MethodGet, "/desktop/offline", nil, nil); !strings.Contains(w.Body.String(), "not running") {
		t.Fatalf("no info: %s", w.Body)
	}
}

func TestProxyCookieStoreThatCannotWrite(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/file"
	_ = os.WriteFile(file, nil, 0o600)
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("serve"))
	b := NewBackend(NativeTarget(""), link, OpenCookieStore(file+"/sub/cookies.json"))
	defer b.Close()
	_, h := newTestProxy(t, b)
	// The answer still goes to the page, without its Set-Cookie.
	w := do(h, http.MethodGet, "/api/setcookie?name=termote_session&value=s9", nil, withToken())
	if w.Code != http.StatusNoContent || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
}
