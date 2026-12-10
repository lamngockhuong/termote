package core

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHTMLFrameURL(t *testing.T) {
	for raw, want := range map[string]bool{
		"/api/mux/panes/%251/files/html?path=a.html&root=%2Fr":              true,
		"/api/mux/panes/%251/files/html?path=a.html&scripts=1":              true,
		"/api/machines/0123456789abcdef/mux/panes/3/files/html?path=a.html": true,
		"/api/mux/panes/%251/files/html":                                    false,
		"/api/mux/panes/%251/files/html?path=a.html&check=1":                false,
		"/api/mux/panes/%251/files/html?check=0&path=a.html":                false,
		"https://evil/api/mux/panes/1/files/html?path=a.html":               false,
		"//evil/api/mux/panes/1/files/html?path=a.html":                     false,
		"/api/mux/panes/../desktop/files/html?path=a.html":                  false,
		"/api/mux/panes/%2e%2e/files/html?path=a.html":                      false,
		"/api/mux/panes/a%2Fb/files/html?path=a.html":                       false,
		"/api/mux/panes/a%5cb/files/html?path=a.html":                       false,
		"/api/mux/desktop/files/html?path=a.html":                           false,
		"/api/mux/panes/1/files/raw?path=a.html":                            false,
		"/api/mux/panes/1/files/html?path=a.html#x":                         false,
		"/api/mux/panes/1/files/html?path=a\\b.html":                        false,
		"/api/machines/0123/mux/panes/1/files/html?path=a.html":             false,
	} {
		if _, _, ok := htmlFrameURL(raw); ok != want {
			t.Errorf("%s = %v", raw, ok)
		}
	}
	if _, scripts, _ := htmlFrameURL("/api/mux/panes/1/files/html?path=a.html&scripts=1"); !scripts {
		t.Error("scripts=1 runs no script")
	}
	for _, v := range []string{"true", "01", ""} {
		if _, scripts, _ := htmlFrameURL("/api/mux/panes/1/files/html?path=a.html&scripts=" + v); scripts {
			t.Errorf("scripts=%q runs scripts", v)
		}
	}
}

// The policies are the server's: its test pins the same strings.
func TestHTMLFramePolicyIsServers(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "server", "files_html_test.go"))
	if err != nil {
		t.Skip("no server source:", err)
	}
	for _, want := range []string{
		`const tail = "` + htmlFrameTail + `"`,
		`htmlPreviewPolicy(false); got != "sandbox; default-src 'none'"+tail`,
		`htmlPreviewPolicy(true); got != "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'"+tail`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("the server's test no longer pins %s", want)
		}
	}
	if htmlFramePolicy(false) != "sandbox; default-src 'none'"+htmlFrameTail ||
		htmlFramePolicy(true) != "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'"+htmlFrameTail {
		t.Error("policies differ")
	}
}

func TestHTMLFrameKeys(t *testing.T) {
	now := time.Unix(1000, 0)
	k := &htmlFrameKeys{now: func() time.Time { return now }}
	a := k.add("/a", false)
	if len(a) != 43 {
		t.Errorf("key %q", a)
	}
	if u, _, ok := k.take(a); !ok || u != "/a" {
		t.Fatalf("take = %q %v", u, ok)
	}
	if _, _, ok := k.take(a); ok {
		t.Error("a key used twice")
	}
	b := k.add("/b", true)
	now = now.Add(htmlFrameKeyLife)
	if _, _, ok := k.take(b); ok {
		t.Error("an expired key")
	}
	first := k.add("/first", false)
	var last string
	for i := 0; i < htmlFrameMaxKeys; i++ {
		last = k.add("/n", false)
	}
	if _, _, ok := k.take(first); ok {
		t.Error("the 17th key kept the oldest")
	}
	if _, _, ok := k.take(last); !ok {
		t.Error("the newest key gone")
	}
	if _, _, ok := k.take(""); ok {
		t.Error("an empty key")
	}
}

func TestServeHTMLFrame(t *testing.T) {
	b := newFakeBackend(t, "serve")
	_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: "d"}})
	p, h := newTestProxy(t, b)
	keyFor := func(u string) string {
		t.Helper()
		w := do(h, http.MethodPost, HTMLFramePath, strings.NewReader(`{"url":"`+u+`"}`), withToken())
		if w.Code != 200 {
			t.Fatalf("key for %s: %d %s", u, w.Code, w.Body)
		}
		return strings.Split(w.Body.String(), `"`)[3]
	}

	// The key: token, origin, a files/html URL, a small body.
	for name, c := range map[string]struct {
		body string
		hdr  map[string]string
		code int
	}{
		"no token":     {`{"url":"/api/mux/panes/1/files/html?path=a.html"}`, nil, 403},
		"other origin": {`{"url":"/api/mux/panes/1/files/html?path=a.html"}`, withToken("Origin", "null"), 403},
		"https":        {`{"url":"https://evil/api/mux/panes/1/files/html?path=a.html"}`, withToken(), 400},
		"check":        {`{"url":"/api/mux/panes/1/files/html?path=a.html&check=1"}`, withToken(), 400},
		"climbs":       {`{"url":"/api/mux/panes/../../desktop/files/html?x=1"}`, withToken(), 400},
		"desktop":      {`{"url":"/api/mux/desktop/x/files/html?x=1"}`, withToken(), 400},
		"large":        {`{"url":"/api/mux/panes/1/files/html?path=` + strings.Repeat("a", htmlFrameMaxBody) + `"}`, withToken(), 400},
	} {
		if w := do(h, http.MethodPost, HTMLFramePath, strings.NewReader(c.body), c.hdr); w.Code != c.code {
			t.Errorf("%s = %d %s", name, w.Code, w.Body)
		}
	}

	for _, c := range []struct {
		url     string
		scripts bool
	}{
		{"/api/mux/panes/%251/files/html?path=a.html", false},
		{"/api/mux/panes/%251/files/html?path=a.html&scripts=1", true},
		{"/api/machines/0123456789abcdef/mux/panes/3/files/html?path=a.html&scripts=1", true},
	} {
		key := keyFor(c.url)
		// No token: the frame never holds it
		w := do(h, http.MethodGet, HTMLFramePath+"?key="+key, nil, nil)
		hd := w.Header()
		want := "<p>page:a.html:" + map[bool]string{true: "1", false: ""}[c.scripts] + ":termote_dev=d</p>"
		if w.Code != 200 || w.Body.String() != want || hd.Values("Content-Security-Policy")[0] != htmlFramePolicy(c.scripts) ||
			len(hd.Values("Content-Security-Policy")) != 1 || hd.Get("X-Frame-Options") != "SAMEORIGIN" ||
			hd.Get("Content-Type") != "text/html; charset=utf-8" || hd.Get("X-Content-Type-Options") != "nosniff" ||
			hd.Get("Referrer-Policy") != "no-referrer" || hd.Get("Cache-Control") != "no-store" || hd.Get("Set-Cookie") != "" {
			t.Errorf("%s: %d %v %q", c.url, w.Code, hd, w.Body)
		}
		// Once only
		if w := do(h, http.MethodGet, HTMLFramePath+"?key="+key, nil, nil); w.Code != 404 ||
			w.Header().Get("Content-Security-Policy") != pagePolicy || strings.Contains(w.Body.String(), "page:") {
			t.Errorf("second load: %d %v", w.Code, w.Header())
		}
	}
	// A refusal of the server: the app's page, without the server's words.
	w := do(h, http.MethodGet, HTMLFramePath+"?key="+keyFor("/api/mux/panes/1/files/html?path=missing.html"), nil, nil)
	if w.Code != 502 || strings.Contains(w.Body.String(), "secret") || w.Header().Get("Content-Security-Policy") != pagePolicy ||
		w.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("refused: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if w := do(h, http.MethodPut, HTMLFramePath, nil, withToken()); w.Code != 405 {
		t.Errorf("PUT = %d", w.Code)
	}
	// Without a backend
	key := keyFor("/api/mux/panes/1/files/html?path=a.html")
	p.SetBackend(nil)
	if w := do(h, http.MethodGet, HTMLFramePath+"?key="+key, nil, nil); w.Code != 502 {
		t.Errorf("no backend = %d", w.Code)
	}
	// The frame's origin is null: /api and /wails stay closed to it
	for _, path := range []string{"/api/mux/panes/1/files/html?path=a.html", "/wails/runtime", "/desktop/prefs"} {
		if w := do(h, http.MethodGet, path, nil, map[string]string{"Origin": "null"}); w.Code != 403 {
			t.Errorf("%s from the frame = %d", path, w.Code)
		}
	}
}
