package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newOpenLocalFixture is a download fixture whose server runs on the host,
// so files/open-local answers the desktop socket.
func newOpenLocalFixture(t *testing.T) *downloadFixture {
	t.Helper()
	fx := newDownloadFixture(t)
	fx.f.desktopOpen = true
	return fx
}

// openLocalReq is a files/open-local request signed in as a, on the desktop
// socket when desktop is set.
func (fx *downloadFixture) openLocalReq(body any, a *authInfo, desktop bool) *http.Request {
	b, _ := json.Marshal(body)
	req := apiRequest("POST", "/api/mux/panes/0/files/open-local?"+url.Values{"root": {fx.root}}.Encode(), string(b))
	// The fixture has no Host allowlist: writeGuard checks Origin, not this
	req.Header.Del("Origin")
	ctx := req.Context()
	if a != nil {
		ctx = withAuth(ctx, *a)
	}
	if desktop {
		ctx = context.WithValue(ctx, desktopKey{}, true)
	}
	return req.WithContext(ctx)
}

func (fx *downloadFixture) openLocal(body any, a *authInfo) *http.Response {
	return serve(fx.mux, fx.openLocalReq(body, a, true)).Result()
}

// errorCode is the code of an error answer.
func errorCode(t *testing.T, res *http.Response) string {
	t.Helper()
	var body struct{ Code string }
	json.NewDecoder(res.Body).Decode(&body)
	return body.Code
}

func decodeOpenLocal(t *testing.T, res *http.Response) openLocalResponse {
	t.Helper()
	var out openLocalResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

var fullSession = &authInfo{Kind: authSession, Role: roleFull}

// The desktop app learns where a file or folder under the root is, and what
// it is, to open it; the server runs nothing.
func TestFilesOpenLocal(t *testing.T) {
	fx := newOpenLocalFixture(t)
	logs := captureLog(t)
	fx.write(t, "site/a b.md", "x")
	fx.write(t, ".env", "K=v")
	fx.write(t, "cfg/secret.md", "k")
	for _, c := range []struct {
		path, kind string
		reveal     bool
	}{
		{"site/a b.md", "file", false},
		{"site", "dir", false},
		{".", "dir", false},
		{"", "dir", false},
		// A sensitive name with reveal; a dotfile with no extension it shows asks to run
		{".env", "file", true},
	} {
		res := fx.openLocal(openLocalRequest{Path: c.path, Reveal: c.reveal, Run: c.reveal}, fullSession)
		if res.StatusCode != 200 {
			t.Fatalf("%q = %d %s", c.path, res.StatusCode, errorCode(t, res))
		}
		got := decodeOpenLocal(t, res)
		rel, _ := cleanRelPath(c.path)
		want := openLocalResponse{Path: filepath.ToSlash(rel), Abs: filepath.Join(fx.root, rel), Kind: c.kind}
		if got.Path != want.Path || got.Abs != want.Abs || got.Kind != want.Kind {
			t.Errorf("%q = %+v, want %+v", c.path, got, want)
		}
		if id, err := fileID(got.Abs, lstat(t, got.Abs)); err != nil || got.ID != id || !strings.Contains(id, ":") {
			t.Errorf("%q id = %q, want %q (%v)", c.path, got.ID, id, err)
		}
	}
	if n := strings.Count(logs.String(), "audit: open-local"); n != 5 {
		t.Errorf("audit lines = %d:\n%s", n, logs)
	}
	if !strings.Contains(logs.String(), `audit: open-local path=".env" run="true" by=`) {
		t.Errorf("no run in the audit line:\n%s", logs)
	}

	for name, c := range map[string]struct {
		path   string
		status int
		code   string
	}{
		"sensitive":   {".env", 403, "sensitive"},
		"denied":      {"cfg/secret.md", 403, "not_allowed"},
		"missing":     {"nope.md", 404, ""},
		"escape":      {"../x", 400, ""},
		"absolute":    {"/etc/passwd", 400, ""},
		"missing dir": {"nope/a.md", 404, ""},
		"nul":         {"a\x00.md", 400, ""},
	} {
		res := fx.openLocal(openLocalRequest{Path: c.path}, fullSession)
		if res.StatusCode != c.status {
			t.Errorf("%s = %d, want %d", name, res.StatusCode, c.status)
		}
		if c.code != "" {
			if got := errorCode(t, res); got != c.code {
				t.Errorf("%s code = %q, want %q", name, got, c.code)
			}
		}
	}

	// A view-only client, a GET and a request without root
	if res := fx.openLocal(openLocalRequest{Path: "site"}, &authInfo{Kind: authDevice, Role: roleView}); res.StatusCode != 403 || errorCode(t, res) != "view_only" {
		t.Errorf("view-only = %d", res.StatusCode)
	}
	if rec := serve(fx.mux, apiRequest("GET", "/api/mux/panes/0/files/open-local?root="+url.QueryEscape(fx.root), "")); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", rec.Code)
	}
	if rec := serve(fx.mux, apiRequest("POST", "/api/mux/panes/0/files/open-local", `{"path":"site"}`)); rec.Code != http.StatusBadRequest {
		t.Errorf("no root = %d", rec.Code)
	}

	// Every slot taken: 429
	for range cap(fx.f.rawSlots) {
		fx.f.rawSlots <- struct{}{}
	}
	if res := fx.openLocal(openLocalRequest{Path: "site"}, fullSession); res.StatusCode != 429 || errorCode(t, res) != "busy" {
		t.Errorf("busy = %d", res.StatusCode)
	}
	for range cap(fx.f.rawSlots) {
		<-fx.f.rawSlots
	}

	// Not on the desktop socket (the browser, TCP), over the machine bridge,
	// or a server under WSL or in a container: 501, nothing answered
	logs.Reset()
	notDesktop := fx.openLocalReq(openLocalRequest{Path: "site"}, fullSession, false)
	bridged := fx.openLocalReq(openLocalRequest{Path: "site"}, fullSession, true)
	bridged = bridged.WithContext(context.WithValue(bridged.Context(), bridgeKey{}, true))
	for name, req := range map[string]*http.Request{"TCP": notDesktop, "bridge": bridged} {
		if rec := serve(fx.mux, req); rec.Code != 501 || strings.Contains(rec.Body.String(), "abs") {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body)
		}
	}
	fx.f.desktopOpen = false
	if res := fx.openLocal(openLocalRequest{Path: "site"}, fullSession); res.StatusCode != 501 || errorCode(t, res) != "unavailable" {
		t.Errorf("not on the host = %d", res.StatusCode)
	}
	if strings.Contains(logs.String(), "audit: open-local") {
		t.Errorf("refused requests audited:\n%s", logs)
	}
}

// Showing an item in its folder never opens it: no question to run it, but
// a sensitive name still needs reveal.
func TestFilesOpenLocalSelect(t *testing.T) {
	fx := newOpenLocalFixture(t)
	logs := captureLog(t)
	fx.write(t, "tool.cmd", "x")
	fx.write(t, ".env", "K=v")
	if res := fx.openLocal(openLocalRequest{Path: "tool.cmd"}, fullSession); res.StatusCode != 403 || errorCode(t, res) != "runs_program" {
		t.Errorf("open tool.cmd = %d", res.StatusCode)
	}
	res := fx.openLocal(openLocalRequest{Path: "tool.cmd", Select: true}, fullSession)
	if res.StatusCode != 200 || decodeOpenLocal(t, res).Kind != "file" {
		t.Errorf("select tool.cmd = %d", res.StatusCode)
	}
	if !strings.Contains(logs.String(), `audit: open-local path="tool.cmd" select="true" by=`) {
		t.Errorf("no select in the audit line:\n%s", logs)
	}
	if res := fx.openLocal(openLocalRequest{Path: ".env", Select: true}, fullSession); res.StatusCode != 403 || errorCode(t, res) != "sensitive" {
		t.Errorf("select .env = %d", res.StatusCode)
	}
	if res := fx.openLocal(openLocalRequest{Path: ".", Select: true}, fullSession); res.StatusCode != 200 {
		t.Errorf("select the root = %d %s", res.StatusCode, errorCode(t, res))
	}
}

// A root gone between its resolve and the check is an error.
func TestCheckOpenLocalRootGone(t *testing.T) {
	fx := newOpenLocalFixture(t)
	gone := filepath.Join(fx.root, "gone")
	for _, p := range []string{"a.md", "."} {
		if _, err := fx.f.checkOpenLocal(filesRoot{Root: gone}, openLocalRequest{Path: p}); err == nil {
			t.Errorf("%s: no error for a missing root", p)
		}
	}
	// A file where the root was
	fx.write(t, "file.md", "x")
	if _, err := fx.f.checkOpenLocal(filesRoot{Root: filepath.Join(fx.root, "file.md")}, openLocalRequest{Path: "."}); err != errCreateSymlink {
		t.Errorf("a file as the root: %v", err)
	}
}

// The tree says when files/open-local works: the desktop app on the host,
// signed in with write access.
func TestFilesTreeLocalOpen(t *testing.T) {
	fx := newOpenLocalFixture(t)
	fx.write(t, "a.md", "x")
	get := func(a authInfo, desktop, bridged bool) map[string]any {
		req := apiRequest("GET", "/api/mux/panes/0/files/tree?"+url.Values{"root": {fx.root}}.Encode(), "")
		ctx := withAuth(req.Context(), a)
		if desktop {
			ctx = context.WithValue(ctx, desktopKey{}, true)
		}
		if bridged {
			ctx = context.WithValue(ctx, bridgeKey{}, true)
		}
		rec := serve(fx.mux, req.WithContext(ctx))
		if rec.Code != 200 {
			t.Fatalf("tree = %d %s", rec.Code, rec.Body)
		}
		return decodeBody(t, rec)
	}
	full := authInfo{Kind: authSession, Role: roleFull}
	if b := get(full, true, false); b["localOpen"] != true {
		t.Errorf("desktop app = %v", b["localOpen"])
	}
	for name, b := range map[string]map[string]any{
		"TCP":    get(full, false, false),
		"bridge": get(full, true, true),
	} {
		if _, ok := b["localOpen"]; ok {
			t.Errorf("%s: localOpen = %v", name, b["localOpen"])
		}
	}
	// A view-only client never opens a file
	viewer := fx.openLocalReq(nil, &authInfo{Kind: authDevice, Role: roleView}, true)
	if fx.f.localOpenFor(viewer, true) {
		t.Error("view-only: localOpen set")
	}
	fx.f.desktopOpen = false
	if _, ok := get(full, true, false)["localOpen"]; ok {
		t.Error("not on the host: localOpen set")
	}
}

func TestOpenMayRun(t *testing.T) {
	const (
		file = fs.FileMode(0o644)
		exe  = fs.FileMode(0o755)
		dir  = fs.ModeDir | 0o755
	)
	for _, c := range []struct {
		goos, name string
		mode       fs.FileMode
		want       bool
	}{
		// Windows: as files/open-windows
		{"windows", "a.txt", file, false},
		{"windows", "a.cmd", file, true},
		{"windows", "Makefile", file, false},
		{"windows", "a.txt", exe, false},
		{"windows", "x.app", dir, false},
		{"windows", "x.{20D04FE0-3AEA-1069-A2D8-08002B30309D}", dir, true},
		// macOS and Linux
		{"darwin", "a.txt", file, false},
		{"darwin", "a.PDF", file, false},
		{"darwin", "build", file, true},
		{"darwin", "Makefile", file, true},
		{"darwin", ".bashrc", file, true},
		{"darwin", "a.txt", exe, true},
		{"darwin", "a.txt", fs.FileMode(0o641), true},
		{"darwin", "a.command", file, true},
		{"darwin", "a.webloc", file, true},
		{"darwin", "a.t\u00e9xt", file, true},
		{"darwin", "a.html", file, true},
		{"darwin", "x.app", dir, true},
		{"darwin", "x.bundle", dir, true},
		{"darwin", "src", dir, false},
		{"linux", "a.md", file, false},
		{"linux", "run", file, true},
		{"linux", "a.desktop", file, true},
		{"linux", "a.md", exe, true},
		{"linux", "x.app", dir, false},
		{"linux", "src", dir, false},
	} {
		if got := openMayRun(c.goos, c.name, c.mode); got != c.want {
			t.Errorf("openMayRun(%s, %q, %v) = %v, want %v", c.goos, c.name, c.mode, got, c.want)
		}
	}
}

func TestWindowsRootReadsAsIs(t *testing.T) {
	for root, want := range map[string]bool{
		`C:\`:                       true,
		`C:\Users\u\a b\repo`:       true,
		`d:\x`:                      true,
		`C:\Users\LAMNGO~1.KHU\x`:   true,
		`\\host\share`:              true,
		`\\host\share\a b`:          true,
		`C:`:                        false,
		`C:x`:                       false,
		`1:\x`:                      false,
		`C:\a,b`:                    false,
		`C:\a.\b`:                   false,
		`C:\a \b`:                   false,
		`C:\a:s`:                    false,
		`C:\a/b`:                    false,
		`C:\a\\b`:                   false,
		`C:\a\..\b`:                 false,
		`C:\a\.\b`:                  false,
		`\\?\C:\x`:                  false,
		`\\.\C:\x`:                  false,
		`\\host`:                    false,
		`\\host\`:                   false,
		`\\\share`:                  false,
		`/home/u`:                   false,
		``:                          false,
		"C:\\a\x01b":                false,
		`\\wsl.localhost\Ubuntu\x"`: false,
	} {
		if got := windowsRootReadsAsIs(root); got != want {
			t.Errorf("windowsRootReadsAsIs(%q) = %v, want %v", root, got, want)
		}
	}
}

func lstat(t *testing.T, p string) fs.FileInfo {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi
}
