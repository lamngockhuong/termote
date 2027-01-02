package core

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// Links as the PWA makes them (formatDeepLink, formatOverviewLink and
// machineURL in pwa/src/utils): tmux ids percent-encoded, a file's "/" too.
func TestValidWindowLink(t *testing.T) {
	long := strings.Repeat("ổ-đường-dẫn-rất-dài/", 21)
	renamed := "/#/s/%241/%400/%251?view=changes&solo=1&file=" + encodeURIComponent(long+"mới.ts") +
		"&staged=1&orig=" + encodeURIComponent(long+"cũ.ts")
	if len(renamed) < 2500 || len(renamed) > maxWindowLink {
		t.Fatalf("renamed link is %d bytes", len(renamed))
	}
	for _, ok := range []string{
		"/",
		"/?machine=0123456789abcdef",
		"/#/s/%241/%400/%251",
		"/#/s/%241/%400/%251?solo=1",
		"/#/s/main/1/2?view=files&solo=1&file=src%2Fapp.tsx&place=notes",
		"/#/s/main/1/2?view=changes&solo=1&file=a%2Fb.go&staged=1&orig=a%2Fold.go",
		"/#/s/main/1?view=chat&solo=1",
		"/#/overview",
		"/#/overview?solo=1",
		"/?machine=0123456789abcdef#/s/%241/%400/%251?solo=1",
		"/#/s/t%C3%AAn/1/2?view=files&file=%E2%9C%93!~*'().md",
		renamed,
	} {
		if !ValidWindowLink(ok) {
			t.Errorf("refused %q", ok)
		}
	}
	for _, bad := range []string{
		"", "//evil.example/", "/\\evil", "http://wails.localhost/", "wails://localhost/", "javascript:alert(1)",
		"/?machine=XYZ", "/?machine=0123456789ABCDEF", "/?machine=0123456789abcdef&x=1", "/?x=1",
		"/login", "/desktop/offline", "/api/mux/health", "/%2e%2e/", "/#/s/a\"b", "/#javascript:alert(1)",
		"/#/login", "/#/s/a b", "/#/s/a\u2028b", "/#/s/a#b", "/#/s/a<b>", "/#/s/a`b", "/#/s/a\\b",
		"/#/overview\n", " /", "/#/s/" + strings.Repeat("a", maxWindowLink),
	} {
		if ValidWindowLink(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
	at := "/#/s/" + strings.Repeat("a", maxWindowLink-len("/#/s/"))
	if !ValidWindowLink(at) || ValidWindowLink(at+"a") {
		t.Error("the length limit is not maxWindowLink")
	}
}

func TestCleanTitle(t *testing.T) {
	for in, want := range map[string]string{
		"main · Termote":             "main · Termote",
		"● Tệp mới.ts — dự án 🚀":     "● Tệp mới.ts — dự án 🚀",
		"a\x00b":                     "ab",
		"\x1b[31mred":                "[31mred",
		"line\nbreak\tx":             "linebreakx",
		"a\u0085b":                   "ab",
		"a\u202eb\u2066c":            "abc",
		"a\u200bb\ufeffc\u00add":     "abcd",
		"a\u2800\u2800b":             "ab",
		"a\u3000\u3000b":             "a b",
		"a\u034fb\ufe0fc\U000e0100d": "abcd",
		"A\u2003\u2003\u2003B":       "A B",
		"  lead   and   trail  ":     "lead and trail",
		"\u2028\u2029x":              "x",
		"a\ue000b":                   "ab",
		"a\U000f0000b":               "ab",
		"a\u0378b":                   "ab",
		" \u2800\u200b\u3164\u115f ": "",
		"\u1160\uffa0\u180bx\u180d":  "x",
	} {
		if got := cleanTitle(in); got != want {
			t.Errorf("cleanTitle(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("ắ", 200)
	got := cleanTitle(long)
	if utf8.RuneCountInString(got) != maxTitle || !utf8.ValidString(got) {
		t.Errorf("200 characters gave %d", utf8.RuneCountInString(got))
	}
}

// windowProxy is a test proxy whose window routes record their calls.
type windowCalls struct {
	open    []string
	main    []string
	title   []string
	unsaved []bool
	err     error
}

func windowProxy(t *testing.T) (*Proxy, http.Handler, *windowCalls) {
	t.Helper()
	p, h := newTestProxy(t, nil)
	c := &windowCalls{}
	p.OpenWindow = func(link string, popup bool) error {
		c.open = append(c.open, link+map[bool]string{true: " popup", false: ""}[popup])
		return c.err
	}
	p.OpenInMain = func(sender uint, link string) error {
		c.main = append(c.main, link)
		if sender != 2 {
			return ErrNotAWindow
		}
		return c.err
	}
	p.SetTitle = func(sender uint, title string) error {
		if sender != 1 && sender != 2 {
			return ErrNotAWindow
		}
		c.title = append(c.title, title)
		return c.err
	}
	p.SetUnsaved = func(sender uint, unsaved bool) error {
		if sender != 1 && sender != 2 {
			return ErrNotAWindow
		}
		c.unsaved = append(c.unsaved, unsaved)
		return c.err
	}
	return p, h, c
}

func jsonHeaders(win string, extra ...string) map[string]string {
	h := withToken(append([]string{"Content-Type", "application/json", WindowIDHeader, win}, extra...)...)
	return h
}

// The checks every window route makes before anything opens. A test sets
// x-wails-window-id itself, standing in for the value Wails writes over the
// page's.
func TestWindowRoutesRefuse(t *testing.T) {
	for _, route := range []string{"/desktop/window", "/desktop/window/main", "/desktop/title", "/desktop/unsaved"} {
		_, h, c := windowProxy(t)
		body := `{"link":"/"}`
		if route == "/desktop/title" {
			body = `{"title":"x"}`
		}
		if route == "/desktop/unsaved" {
			body = `{"unsaved":true}`
		}
		limit := maxWindowBody
		if route == "/desktop/title" || route == "/desktop/unsaved" {
			limit = maxTitleBody
		}
		for name, tc := range map[string]struct {
			method, body string
			hdr          map[string]string
			status       int
			code         string
		}{
			"no token":       {"POST", body, map[string]string{"Content-Type": "application/json", WindowIDHeader: "2"}, 403, "desktop_refused"},
			"wrong token":    {"POST", body, map[string]string{TokenHeader: "nope", "Content-Type": "application/json", WindowIDHeader: "2"}, 403, "desktop_refused"},
			"other origin":   {"POST", body, jsonHeaders("2", "Origin", "https://evil.example"), 403, "desktop_refused"},
			"cross-site":     {"POST", body, jsonHeaders("2", "Sec-Fetch-Site", "cross-site"), 403, "desktop_refused"},
			"GET":            {"GET", "", jsonHeaders("2"), 405, "bad_request"},
			"text/plain":     {"POST", body, withToken("Content-Type", "text/plain", WindowIDHeader, "2"), 415, "unsupported"},
			"too large":      {"POST", `{"link":"` + strings.Repeat("a", limit) + `"}`, jsonHeaders("2"), 413, "too_large"},
			"unknown field":  {"POST", `{"link":"/","title":"x","x":1}`, jsonHeaders("2"), 400, "bad_request"},
			"two values":     {"POST", body + body, jsonHeaders("2"), 400, "bad_request"},
			"broken JSON":    {"POST", `{"link":`, jsonHeaders("2"), 400, "bad_request"},
			"charset is ok?": {"POST", body, withToken("Content-Type", "application/json; charset=utf-8", WindowIDHeader, "2", "X-Ok", "1"), 0, ""},
		} {
			w := do(h, tc.method, route, strings.NewReader(tc.body), tc.hdr)
			if tc.status == 0 {
				if w.Code >= 400 {
					t.Errorf("%s %s: %d %s", route, name, w.Code, w.Body)
				}
				continue
			}
			if w.Code != tc.status || code(t, w) != tc.code {
				t.Errorf("%s %s: %d %q, want %d %q", route, name, w.Code, code(t, w), tc.status, tc.code)
			}
			if tc.status == 405 && w.Header().Get("Allow") != "POST" {
				t.Errorf("%s: Allow %q", route, w.Header().Get("Allow"))
			}
		}
		if n := len(c.open) + len(c.main) + len(c.title) + len(c.unsaved); n != 1 {
			t.Errorf("%s: %d calls, want only the good one", route, n)
		}
	}
}

func TestWindowRoutesUnset(t *testing.T) {
	_, h := newTestProxy(t, nil)
	for _, route := range []string{"/desktop/window", "/desktop/window/main", "/desktop/title", "/desktop/unsaved"} {
		w := do(h, "POST", route, strings.NewReader(`{}`), jsonHeaders("1"))
		if w.Code != 404 || code(t, w) != "not_found" {
			t.Errorf("%s without a handler: %d %s", route, w.Code, w.Body)
		}
	}
}

func TestWindowOpen(t *testing.T) {
	_, h, c := windowProxy(t)
	// The main window (1) and a window the app opened (2) both open one.
	for _, win := range []string{"1", "2"} {
		w := do(h, "POST", "/desktop/window", strings.NewReader(`{"link":"/?machine=0123456789abcdef","popup":true}`), jsonHeaders(win))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("from %s: %d %s", win, w.Code, w.Body)
		}
	}
	if strings.Join(c.open, ",") != "/?machine=0123456789abcdef popup,/?machine=0123456789abcdef popup" {
		t.Fatalf("opened %q", c.open)
	}
	w := do(h, "POST", "/desktop/window", strings.NewReader(`{"link":"//evil.example/"}`), jsonHeaders("1"))
	if w.Code != 400 || code(t, w) != "bad_link" || len(c.open) != 2 {
		t.Fatalf("bad link: %d %s", w.Code, w.Body)
	}
	for err, want := range map[error]string{
		ErrTooManyWindows:   "429 too_many_windows",
		ErrTooFast:          "429 too_fast",
		ErrNotReady:         "409 not_ready",
		errors.New("other"): "500 window_failed",
	} {
		c.err = err
		w := do(h, "POST", "/desktop/window", strings.NewReader(`{"link":"/#/overview?solo=1"}`), jsonHeaders("1"))
		if got := strconv.Itoa(w.Code) + " " + code(t, w); got != want {
			t.Errorf("%v: %s, want %s", err, got, want)
		}
	}
}

func TestWindowMain(t *testing.T) {
	_, h, c := windowProxy(t)
	w := do(h, "POST", "/desktop/window/main", strings.NewReader(`{"link":"/#/s/a/b/c"}`), jsonHeaders("2"))
	if w.Code != 200 || strings.Join(c.main, ",") != "/#/s/a/b/c" {
		t.Fatalf("from a window the app opened: %d %s %q", w.Code, w.Body, c.main)
	}
	for _, win := range []string{"1", "7", "", "x", "0"} {
		w := do(h, "POST", "/desktop/window/main", strings.NewReader(`{"link":"/"}`), jsonHeaders(win))
		if w.Code != 403 || code(t, w) != "not_a_window" {
			t.Errorf("from %q: %d %s", win, w.Code, w.Body)
		}
	}
	w = do(h, "POST", "/desktop/window/main", strings.NewReader(`{"link":"/login"}`), jsonHeaders("2"))
	if w.Code != 400 || code(t, w) != "bad_link" {
		t.Errorf("bad link: %d %s", w.Code, w.Body)
	}
}

func TestWindowTitle(t *testing.T) {
	_, h, c := windowProxy(t)
	w := do(h, "POST", "/desktop/title", strings.NewReader(`{"title":"a\u202eb \u2800 · Termote"}`), jsonHeaders("1"))
	if w.Code != 204 || strings.Join(c.title, ",") != "ab · Termote" {
		t.Fatalf("%d %s %q", w.Code, w.Body, c.title)
	}
	w = do(h, "POST", "/desktop/title", strings.NewReader(`{"title":"x"}`), jsonHeaders("9"))
	if w.Code != 403 || code(t, w) != "not_a_window" {
		t.Errorf("unknown window: %d %s", w.Code, w.Body)
	}
	// 128 characters as \u escapes still fit.
	w = do(h, "POST", "/desktop/title", strings.NewReader(`{"title":"`+strings.Repeat(`Ạ`, maxTitle)+`"}`), jsonHeaders("2"))
	if w.Code != 204 {
		t.Errorf("128 escaped characters: %d %s", w.Code, w.Body)
	}
	w = do(h, "POST", "/desktop/title", strings.NewReader(`{"title":"`+strings.Repeat("x", 3<<10)+`"}`), jsonHeaders("2"))
	if w.Code != 413 {
		t.Errorf("3 KiB: %d", w.Code)
	}
}

// The save dialog opens on the window that asked (x-wails-window-id).
func TestSaveNamesTheWindow(t *testing.T) {
	p, h := newTestProxy(t, nil)
	var on []uint
	p.Save = func(sender uint, _ string) (string, error) { on = append(on, sender); return "", nil }
	for _, win := range []string{"3", ""} {
		hdr := withToken()
		if win != "" {
			hdr[WindowIDHeader] = win
		}
		if w := do(h, "POST", "/desktop/save?name=a.txt", strings.NewReader("x"), hdr); w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if len(on) != 2 || on[0] != 3 || on[1] != 0 {
		t.Fatalf("dialog on %v", on)
	}
}

func TestWindowUnsaved(t *testing.T) {
	_, h, c := windowProxy(t)
	for _, body := range []string{`{"unsaved":true}`, `{"unsaved":false}`} {
		if w := do(h, "POST", "/desktop/unsaved", strings.NewReader(body), jsonHeaders("2")); w.Code != 204 {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if len(c.unsaved) != 2 || !c.unsaved[0] || c.unsaved[1] {
		t.Fatalf("told %v", c.unsaved)
	}
	for _, win := range []string{"9", "0"} {
		if w := do(h, "POST", "/desktop/unsaved", strings.NewReader(`{"unsaved":true}`), jsonHeaders(win)); w.Code != 403 || code(t, w) != "not_a_window" {
			t.Errorf("window %s: %d %s", win, w.Code, w.Body)
		}
	}
}
