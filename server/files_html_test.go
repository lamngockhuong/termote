package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const testHTML = "<!doctype html><title>t</title><p id=ran>no</p><script>ran.textContent='yes'</script>\n"

func htmlGet(h http.Handler, q url.Values) *httptest.ResponseRecorder {
	return serve(h, apiRequest("GET", "/api/mux/panes/0/files/html?"+q.Encode(), ""))
}

func TestHTMLPreviewPolicy(t *testing.T) {
	const tail = "; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"
	if got := htmlPreviewPolicy(false); got != "sandbox; default-src 'none'"+tail {
		t.Errorf("no scripts = %s", got)
	}
	if got := htmlPreviewPolicy(true); got != "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'"+tail {
		t.Errorf("scripts = %s", got)
	}
	// The policy without scripts is svgPolicy's, with the bases, forms and
	// ancestors.
	if !strings.HasPrefix(htmlPreviewPolicy(false), svgPolicy+";") {
		t.Errorf("no scripts does not start with svgPolicy: %s", htmlPreviewPolicy(false))
	}
	for v, want := range map[string]bool{"1": true, "true": false, "01": false, "": false, "1 ": false} {
		if got := htmlPreviewScripts(url.Values{"scripts": {v}}); got != want {
			t.Errorf("scripts=%q = %v", v, got)
		}
	}
	if htmlPreviewScripts(url.Values{"Scripts": {"1"}}) {
		t.Error("Scripts=1 asks for scripts")
	}
}

// The storage shim goes after a BOM, whitespace, comments and the doctype,
// so a page keeps its standards mode, or else at the very start.
func TestWithStorageShim(t *testing.T) {
	const s = htmlStorageShim
	for in, want := range map[string]string{
		"<!doctype html><p>x":                      "<!doctype html>" + s + "<p>x",
		"<!DOCTYPE html>\n<html>":                  "<!DOCTYPE html>" + s + "\n<html>",
		"\ufeff <!-- a --> \n<!DocType html>\n<p>": "\ufeff <!-- a --> \n<!DocType html>" + s + "\n<p>",
		"<!-- a --><p>x":                           "<!-- a -->" + s + "<p>x",
		"<p>no doctype":                            s + "<p>no doctype",
		"\ufeff<p>":                                "\ufeff" + s + "<p>",
		"  <html>":                                 s + "  <html>",
		"<!-- never closed <p>":                    s + "<!-- never closed <p>",
		"<!doctype html":                           s + "<!doctype html",
		"":                                         s,
	} {
		if got := string(withStorageShim([]byte(in))); got != want {
			t.Errorf("withStorageShim(%q) = %q, want %q", in, got, want)
		}
	}
	// ASCII only, and never ends its own element early
	for _, r := range s {
		if r > 0x7e {
			t.Fatalf("shim has %q", r)
		}
	}
	if strings.Count(s, "</script") != 1 || !strings.HasSuffix(s, "</script>") {
		t.Errorf("shim = %s", s)
	}
	// The desktop app's frame takes maxViewSize and 4 KiB more
	// (htmlFrameMaxSize in desktop/internal/core/html_frame.go)
	if len(s) > 4<<10 {
		t.Errorf("shim is %d bytes", len(s))
	}
}

func TestIsHTMLPreviewPath(t *testing.T) {
	for p, want := range map[string]bool{
		"/api/mux/panes/0/files/html":                           true,
		"/api/mux/panes/%250/files/html":                        true,
		"/api/machines/0123456789abcdef/mux/panes/3/files/html": true,
		"/api/mux/panes/x/files/html/":                          false,
		"/api/mux/panes/x/files/htmlx":                          false,
		"//api/mux/panes/x/files/html":                          false,
		"/api/mux/panes/x/y/files/html":                         false,
		"/api/mux/panes//files/html":                            false,
		"/api/machines/0123456789ABCDEF/mux/panes/3/files/html": false,
		"/api/machines/0123/mux/panes/3/files/html":             false,
		"/api/mux/panes/x/files/raw":                            false,
		"/x/../api/mux/panes/x/files/html":                      false,
	} {
		if got := isHTMLPreviewPath(p); got != want {
			t.Errorf("%s = %v", p, got)
		}
	}
}

func TestFilesHTMLWorktree(t *testing.T) {
	fx := newFilesFixture(t)
	logs := captureLog(t)
	files := map[string]string{
		"site/index.html": testHTML,
		"site/OLD.HTM":    "<p>old</p>",
		"site/latin.html": "<p>caf\xe9</p>",
	}
	for p, b := range files {
		writeFile(t, filepath.Join(fx.root, filepath.FromSlash(p)), b)
	}
	for p, b := range files {
		for _, scripts := range []bool{false, true} {
			q := url.Values{"path": {p}, "root": {fx.root}}
			if scripts {
				q.Set("scripts", "1")
			}
			rec := htmlGet(fx.h, q)
			h := rec.Header()
			// Scripts get the storage shim; a page in another encoding none
			want := b
			if scripts && p != "site/latin.html" {
				want = string(withStorageShim([]byte(b)))
			}
			if rec.Code != 200 || rec.Body.String() != want || h.Get("Content-Length") != strconv.Itoa(len(want)) {
				t.Errorf("%s = %d (%d bytes)", p, rec.Code, rec.Body.Len())
				continue
			}
			ct := "text/html; charset=utf-8"
			if p == "site/latin.html" {
				ct = "text/html"
			}
			// Exactly one policy, the preview's, and no X-Frame-Options:
			// frame-ancestors 'self' lets the app frame it.
			csp := h.Values("Content-Security-Policy")
			if len(csp) != 1 || csp[0] != htmlPreviewPolicy(scripts) || h.Get("X-Frame-Options") != "" ||
				h.Get("Content-Type") != ct || h.Get("Content-Disposition") != "" ||
				h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" ||
				h.Get("Referrer-Policy") != "no-referrer" {
				t.Errorf("%s scripts=%v headers = %v", p, scripts, h)
			}
			checkIsolationHeaders(t, p, h)
		}
	}
	if n := strings.Count(logs.String(), "audit: html"); n != 6 {
		t.Errorf("audit lines = %d:\n%s", n, logs)
	}
	if !strings.Contains(logs.String(), `audit: html path="site/index.html" size="`+strconv.Itoa(len(testHTML))+`" scripts="true"`) {
		t.Errorf("audit line:\n%s", logs)
	}

	// check=1: the same checks, the size, no audit and no bytes.
	logs.Reset()
	rec := htmlGet(fx.h, url.Values{"path": {"site/index.html"}, "check": {"1"}})
	body := decodeBody(t, rec)
	if rec.Code != 200 || body["path"] != "site/index.html" || body["root"] != fx.root || body["size"] != float64(len(testHTML)) ||
		rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(logs.String(), "audit:") {
		t.Errorf("check = %d %v\n%s", rec.Code, body, logs)
	}

	writeFile(t, filepath.Join(fx.root, "lfs.html"), lfsPointer)
	writeFile(t, filepath.Join(fx.root, "secrets.html"), testHTML)
	os.MkdirAll(filepath.Join(fx.root, "dir.html"), 0o755)
	writeFile(t, filepath.Join(fx.root, ".ssh", "id.html"), testHTML)
	big, err := os.Create(filepath.Join(fx.root, "big.html"))
	if err != nil {
		t.Fatal(err)
	}
	big.Truncate(maxViewSize + 1) // sparse: refused by its size, never read
	big.Close()

	for name, c := range map[string]struct {
		q    url.Values
		code int
		key  string
	}{
		"text":               {url.Values{"path": {"a.txt"}}, 415, "not_html"},
		"svg":                {url.Values{"path": {"x.svg"}}, 415, "not_html"},
		"directory":          {url.Values{"path": {"dir.html"}}, 415, "not_html"},
		"lfs pointer":        {url.Values{"path": {"lfs.html"}}, 415, "lfs_pointer"},
		"lfs pointer check":  {url.Values{"path": {"lfs.html"}, "check": {"1"}}, 415, "lfs_pointer"},
		"too large":          {url.Values{"path": {"big.html"}}, 413, "too_large"},
		"too large check":    {url.Values{"path": {"big.html"}, "check": {"1"}}, 413, "too_large"},
		"git dir":            {url.Values{"path": {".git/x.html"}}, 403, ""},
		"deny dir":           {url.Values{"path": {"cfg/x.html"}, "reveal": {"1"}}, 403, ""},
		"ssh dir":            {url.Values{"path": {".ssh/id.html"}}, 403, "sensitive"},
		"sensitive":          {url.Values{"path": {"secrets.html"}}, 403, "sensitive"},
		"sensitive check":    {url.Values{"path": {"secrets.html"}, "check": {"1"}}, 403, "sensitive"},
		"sensitive revealed": {url.Values{"path": {"secrets.html"}, "reveal": {"1"}}, 200, ""},
		"sensitive missing":  {url.Values{"path": {"secrets.htm"}}, 404, ""},
		"missing":            {url.Values{"path": {"nope.html"}}, 404, ""},
		"climbs":             {url.Values{"path": {"../outside/x.html"}}, 400, ""},
		"side":               {url.Values{"path": {"site/index.html"}, "side": {"new"}}, 400, ""},
		"root changed":       {url.Values{"path": {"site/index.html"}, "root": {"/elsewhere"}}, 409, ""},
	} {
		rec := htmlGet(fx.h, c.q)
		code, key := rawCode(t, rec)
		if code != c.code || key != c.key {
			t.Errorf("%s = %d %q, want %d %q", name, code, key, c.code, c.key)
		}
		// A refusal carries the preview's policy too, alone.
		if csp := rec.Header().Values("Content-Security-Policy"); len(csp) != 1 || csp[0] != htmlPreviewPolicy(false) {
			t.Errorf("%s policy = %v", name, csp)
		}
	}

	// 413 carries the size, so the client can say how large the file is.
	body = decodeBody(t, htmlGet(fx.h, url.Values{"path": {"big.html"}}))
	if body["size"] != float64(maxViewSize+1) || body["error"] != errHTMLTooLarge.msg {
		t.Errorf("too large body = %v", body)
	}

	if runtime.GOOS != "windows" {
		writeFile(t, filepath.Join(fx.outside, "x.html"), testHTML)
		os.Symlink("../outside/x.html", filepath.Join(fx.root, "out.html"))
		if code, _ := rawCode(t, htmlGet(fx.h, url.Values{"path": {"out.html"}})); code != 400 {
			t.Errorf("symlink out of the root = %d", code)
		}
	}
	if _, err := exec.LookPath("mkfifo"); err == nil && runtime.GOOS != "windows" {
		exec.Command("mkfifo", filepath.Join(fx.root, "pipe.html")).Run()
		done := make(chan int, 1)
		go func() { done <- htmlGet(fx.h, url.Values{"path": {"pipe.html"}}).Code }()
		select {
		case code := <-done:
			if code != 415 {
				t.Errorf("fifo = %d", code)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("html of a FIFO hung")
		}
	}
}

func TestFilesHTMLGuards(t *testing.T) {
	fx := newFilesFixture(t)
	writeFile(t, filepath.Join(fx.root, "a.html"), testHTML)
	path := "/api/mux/panes/0/files/html?path=a.html"
	if rec := serve(fx.h, apiRequest("POST", path, "{}")); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}
	req := apiRequest("GET", path, "")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(fx.h, req); rec.Code != http.StatusForbidden || rec.Body.String() == testHTML {
		t.Errorf("cross-site = %d", rec.Code)
	}
	req = apiRequest("GET", path, "")
	req.Header.Set("Origin", "https://evil.example")
	if rec := serve(fx.h, req); rec.Code != http.StatusForbidden || rec.Body.String() == testHTML {
		t.Errorf("foreign Origin = %d", rec.Code)
	}
	// Another spelling of the route gets the app's policy, never framed.
	for _, p := range []string{"/api/mux/panes/0/files/html/?path=a.html", "/api/mux/panes/0/files/htmlx?path=a.html"} {
		rec := serve(fx.h, apiRequest("GET", p, ""))
		if hd := rec.Header(); hd.Get("X-Frame-Options") != "DENY" || !strings.Contains(hd.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
			rec.Body.String() == testHTML {
			t.Errorf("%s (%d): %v", p, rec.Code, hd)
		}
	}
}

// Every slot taken: 429 busy, check=1 too; check=1 never holds one.
func TestFilesHTMLBusy(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.html"), testHTML)
	mux := http.NewServeMux()
	f := registerFilesRoutes(mux, &filesFakeMux{dir: dir, files: true}, hostAllowlist{}, nil)
	for i := 0; i < rawMaxRunning; i++ {
		f.rawSlots <- struct{}{}
	}
	for _, q := range []url.Values{{"path": {"a.html"}}, {"path": {"a.html"}, "check": {"1"}}} {
		if code, key := rawCode(t, htmlGet(mux, q)); code != 429 || key != "busy" {
			t.Errorf("busy %v = %d %q", q, code, key)
		}
	}
	<-f.rawSlots
	for _, q := range []url.Values{{"path": {"a.html"}}, {"path": {"a.html"}, "check": {"1"}}} {
		if rec := htmlGet(mux, q); rec.Code != 200 {
			t.Errorf("free slot %v = %d", q, rec.Code)
		}
	}
	if len(f.rawSlots) != rawMaxRunning-1 {
		t.Errorf("slots held = %d, want %d", len(f.rawSlots), rawMaxRunning-1)
	}
}

// A view-only client never takes the last raw slot, nor is told by check=1
// that it could.
func TestFilesHTMLViewLeavesLastSlot(t *testing.T) {
	fx := newEncFixture(t)
	writeFile(t, filepath.Join(fx.root, "a.html"), testHTML)
	viewReadable(t, fx.root)
	fillSlotsButOne(t, fx.f.rawSlots)
	for _, check := range []string{"", "1"} {
		q := url.Values{"path": {"a.html"}, "check": {check}}
		req := asView(apiRequest("GET", "/api/mux/panes/0/files/html?"+q.Encode(), ""))
		if code, key := rawCode(t, serve(fx.mux, req)); code != 429 || key != "busy" {
			t.Errorf("view-only check=%q = %d %q", check, code, key)
		}
		if rec := htmlGet(fx.mux, q); rec.Code != 200 {
			t.Errorf("full check=%q = %d", check, rec.Code)
		}
	}
	if len(fx.f.rawSlots) != cap(fx.f.rawSlots)-1 {
		t.Errorf("slots held = %d", len(fx.f.rawSlots))
	}
}

// A view-only client previews a tracked HTML file, audited; an ignored one
// stays hidden, and reveal=1 is refused.
func TestViewOnlyFilesHTML(t *testing.T) {
	repo, _ := viewOnlyRepo(t)
	writeFile(t, filepath.Join(repo, "page.html"), testHTML)
	writeFile(t, filepath.Join(repo, "gen", "out.html"), testHTML)
	gitAdd(t, repo)
	_, h := viewFilesFixture(t, repo)
	logs := captureLog(t)
	const base = "/api/mux/panes/0/files/html?path="
	if rec := serve(h, viewRequest("GET", base+"page.html&scripts=1", "")); rec.Code != http.StatusOK || rec.Body.String() != string(withStorageShim([]byte(testHTML))) {
		t.Errorf("view page.html = %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(logs.String(), `audit: html path="page.html"`) {
		t.Errorf("view audit:\n%s", logs)
	}
	if code, key := rawCode(t, serve(h, viewRequest("GET", base+"page.html&reveal=1", ""))); code != 403 || key != "view_only" {
		t.Errorf("view reveal = %d %q", code, key)
	}
	if rec := serve(h, viewRequest("GET", base+"gen/out.html", "")); rec.Code != http.StatusNotFound {
		t.Errorf("view ignored = %d", rec.Code)
	}
	if rec := serve(h, fullRequest(base+"gen/out.html")); rec.Code != http.StatusOK {
		t.Errorf("full ignored = %d", rec.Code)
	}
}

// The snapshot says previews are served where Files is.
func TestSnapshotHTMLPreviewCap(t *testing.T) {
	for _, files := range []bool{true, false} {
		h, _, _, err := buildServer(testConfig(t), &fakeMux{snap: oneTabSnapshot(), caps: &Caps{Files: files}})
		if err != nil {
			t.Fatal(err)
		}
		if snap := readSettingsSnapshot(t, h, apiRequest("GET", "/api/mux/snapshot", "")); snap.Caps.HTMLPreview != files {
			t.Errorf("files=%v: htmlPreview = %v", files, snap.Caps.HTMLPreview)
		}
	}
}

// A Place leaves the pane segment unresolved: one holding an escaped slash
// would match the route but not the policy's path, so it is refused rather
// than sent under the app's policy.
func TestFilesHTMLPlaceEscapedSegment(t *testing.T) {
	fx := newPlaceFixture(t, nil)
	writeFile(t, filepath.Join(fx.place, "x.html"), testHTML)
	q := fx.q("path", "x.html", "root", fx.place)
	for id, want := range map[string]int{"0": 200, "a%2Fb": 404, "a%2F": 404, "%2F": 404} {
		rec := serve(fx.h, apiRequest("GET", "/api/mux/panes/"+id+"/files/html?"+q.Encode(), ""))
		if rec.Code != want {
			t.Errorf("%s = %d, want %d", id, rec.Code, want)
		}
		if want != 200 && rec.Body.String() == testHTML {
			t.Errorf("%s sent the file under %v", id, rec.Header().Values("Content-Security-Policy"))
		}
		if want == 200 && rec.Header().Get("Content-Security-Policy") != htmlPreviewPolicy(false) {
			t.Errorf("%s policy %v", id, rec.Header().Values("Content-Security-Policy"))
		}
	}
}

// The PWA's frame names the root by the opaque id the check gave, never by
// its path, which the page shown could read from its own address.
func TestFilesHTMLRootID(t *testing.T) {
	fx := newFilesFixture(t)
	writeFile(t, filepath.Join(fx.root, "a.html"), testHTML)
	check := func(h http.Handler) string {
		t.Helper()
		rec := htmlGet(h, url.Values{"path": {"a.html"}, "root": {fx.root}, "check": {"1"}})
		id, _ := decodeBody(t, rec)["rootId"].(string)
		if rec.Code != 200 || id == "" {
			t.Fatalf("check = %d %s", rec.Code, rec.Body)
		}
		return id
	}
	id := check(fx.h)
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`).MatchString(id) || check(fx.h) != id {
		t.Errorf("root id = %q, then %q", id, check(fx.h))
	}
	if rec := htmlGet(fx.h, url.Values{"path": {"a.html"}, "rootId": {id}}); rec.Code != 200 || rec.Body.String() != testHTML {
		t.Errorf("the check's id = %d %q", rec.Code, rec.Body)
	}
	// Another root, or an id of another server: 409 as for another path,
	// before the file is read, in a check too.
	other := rootIDs{key: []byte("another server")}
	for _, bad := range []string{newRootIDs().of(fx.root), other.of(fx.root), "x", fx.root} {
		for _, q := range []url.Values{{}, {"check": {"1"}}} {
			q.Set("path", "a.html")
			q.Set("rootId", bad)
			rec := htmlGet(fx.h, q)
			if body := decodeBody(t, rec); rec.Code != 409 || body["root"] != fx.root {
				t.Errorf("rootId=%q %v = %d %v", bad, q, rec.Code, body)
			}
		}
	}
	// Two roots of one server never share an id, nor does one tell its path
	ids := newRootIDs()
	if ids.of("/a") == ids.of("/b") || ids.of("/a") != ids.of("/a") {
		t.Error("ids do not tell the roots apart")
	}
}
