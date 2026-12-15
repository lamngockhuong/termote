package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeOpenAbs is the item the fake server answers for pane "ok": a path
// absolute on this OS, the same in the fake link's process.
var fakeOpenAbs = filepath.Join(os.TempDir(), "open me.txt")

// openCall is what the stubbed opener was given.
type openCall struct {
	item       openItem
	show, run  bool
	ctxBounded bool
}

// stubOpener records each open and answers err.
func stubOpener(err error) (*FileOpener, *[]openCall) {
	var calls []openCall
	o := &FileOpener{open: func(ctx context.Context, item openItem, show, run bool) error {
		_, bounded := ctx.Deadline()
		calls = append(calls, openCall{item, show, run, bounded})
		return err
	}}
	return o, &calls
}

func openBody(pane string, extra string) *strings.Reader {
	return strings.NewReader(`{"pane":"` + pane + `","root":"/r","path":"a b.txt"` + extra + `}`)
}

// The page's request goes to files/open-local on the server, the root and
// Place in the query, the rest in a same-origin JSON body; the opener gets
// the server's item, and the page 204.
func TestOpenFileOpensTheServersItem(t *testing.T) {
	b := newFakeBackend(t, "serve")
	p, h := newTestProxy(t, b)
	o, calls := stubOpener(nil)
	p.OpenFile = o
	w := do(h, http.MethodPost, OpenFilePath, openBody("ok", `,"place":"0123456789abcdef","reveal":true,"select":true`), withToken("Content-Type", "application/json"))
	if w.Code != http.StatusNoContent || len(*calls) != 1 {
		t.Fatalf("%d %s %v", w.Code, w.Body, *calls)
	}
	c := (*calls)[0]
	if c.item.Abs != fakeOpenAbs || c.item.Kind != "file" || c.item.ID != "1:2" || !c.show || c.run || !c.ctxBounded {
		t.Fatalf("call %+v", c)
	}
	for _, want := range []string{"POST application/json " + serverOrigin + " ", "place=0123456789abcdef", "root=%2Fr",
		`"path":"a b.txt"`, `"reveal":true`, `"run":false`, `"select":true`} {
		if !strings.Contains(c.item.Path, want) {
			t.Fatalf("the server saw %q, want %q", c.item.Path, want)
		}
	}
	if o.busy.Load() {
		t.Fatal("still busy")
	}
}

// The server's refusals reach the page as it gave them (status, a code, a
// moved root), a server that does not open here (under WSL) as
// use_windows, an answer that is not an item as open_failed.
func TestOpenFileServerRefusals(t *testing.T) {
	b := newFakeBackend(t, "serve")
	p, h := newTestProxy(t, b)
	o, calls := stubOpener(nil)
	p.OpenFile = o
	for _, c := range []struct {
		pane, code, root string
		status           int
	}{
		{"sensitive", "sensitive", "", http.StatusForbidden},
		{"moved", "root_changed", "/new/root", http.StatusConflict},
		{"wsl", "use_windows", "", http.StatusConflict},
		{"weird", "", "", http.StatusTeapot},
		{"redirect", "", "", http.StatusBadGateway},
		{"garbage", "open_failed", "", http.StatusBadGateway},
		{"relative", "open_failed", "", http.StatusBadGateway},
	} {
		w := do(h, http.MethodPost, OpenFilePath, openBody(c.pane, ""), withToken("Content-Type", "application/json"))
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != c.status || body["code"] != c.code || body["root"] != c.root || body["extra"] != "" {
			t.Fatalf("%s: %d %s", c.pane, w.Code, w.Body)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("opened %v", *calls)
	}
}

// The opener's refusals: a runnable item asks (403 runs_program with why),
// a changed item 409 changed, no opener 501, anything else open_failed
// without the OS's words.
func TestOpenFileOpenerErrors(t *testing.T) {
	b := newFakeBackend(t, "serve")
	for _, c := range []struct {
		err    error
		status int
		code   string
		why    string
	}{
		{&openRuns{Why: "metadata"}, http.StatusForbidden, "runs_program", "metadata"},
		{errOpenChanged, http.StatusConflict, "changed", ""},
		{errOpenUnsupported, http.StatusNotImplemented, "unavailable", ""},
		{errors.New("secret OS words /home/x"), http.StatusInternalServerError, "open_failed", ""},
	} {
		p, h := newTestProxy(t, b)
		p.OpenFile, _ = stubOpener(c.err)
		w := do(h, http.MethodPost, OpenFilePath, openBody("ok", `,"run":true`), withToken("Content-Type", "application/json"))
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != c.status || body["code"] != c.code || body["why"] != c.why || strings.Contains(w.Body.String(), "/home/x") {
			t.Fatalf("%v: %d %s", c.err, w.Code, w.Body)
		}
	}
}

// The route refuses what it does not take before reaching the server: no
// opener, a bad body, a pane or Place of other characters, no root or
// path, a line break, a path too long, no target, a target that is not this computer, a
// second open while one runs, the token or the origin missing.
func TestOpenFileRefusesBeforeTheServer(t *testing.T) {
	b := newFakeBackend(t, "serve")
	json := withToken("Content-Type", "application/json")
	p, h := newTestProxy(t, nil)
	if w := do(h, http.MethodPost, OpenFilePath, openBody("ok", ""), json); w.Code != http.StatusNotFound {
		t.Fatalf("no opener: %d", w.Code)
	}
	o, calls := stubOpener(nil)
	p.OpenFile = o
	for _, c := range []struct {
		body   string
		status int
	}{
		{`{"pane":"ok","root":"/r","path":"a","extra":1}`, http.StatusBadRequest},
		{`{"pane":"` + strings.Repeat("p", paneIDMax+1) + `","root":"/r","path":"a"}`, http.StatusBadRequest},
		{`{"pane":"","root":"/r","path":"a"}`, http.StatusBadRequest},
		{`{"pane":"ok","place":"../x","root":"/r","path":"a"}`, http.StatusBadRequest},
		{`{"pane":"ok","root":"","path":"a"}`, http.StatusBadRequest},
		{`{"pane":"ok","root":"/r","path":""}`, http.StatusBadRequest},
		{`{"pane":"ok","root":"/r","path":"a\nb"}`, http.StatusBadRequest},
		{`{"pane":"ok","root":"/r` + strings.Repeat("x", openPathMax) + `","path":"a"}`, http.StatusBadRequest},
		{`{"pane":"ok","root":"/r","path":"a"}`, http.StatusServiceUnavailable},
	} {
		if w := do(h, http.MethodPost, OpenFilePath, strings.NewReader(c.body), json); w.Code != c.status {
			t.Fatalf("%s: %d %s", c.body, w.Code, w.Body)
		}
	}
	if w := do(h, http.MethodGet, OpenFilePath, nil, withToken()); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", w.Code)
	}
	if w := do(h, http.MethodPost, OpenFilePath, openBody("ok", ""), nil); w.Code != http.StatusForbidden {
		t.Fatalf("no token: %d", w.Code)
	}
	if w := do(h, http.MethodPost, OpenFilePath, openBody("ok", ""), withToken("Content-Type", "application/json", "Origin", "https://evil.example")); w.Code != http.StatusForbidden {
		t.Fatalf("other origin: %d", w.Code)
	}
	wsl := NewBackend(Target{ID: "wsl:Ubuntu"}, b.Link, b.Cookies)
	p.SetBackend(wsl)
	if w := do(h, http.MethodPost, OpenFilePath, openBody("ok", ""), json); w.Code != http.StatusConflict || code(t, w) != "use_windows" {
		t.Fatalf("WSL target: %d %s", w.Code, w.Body)
	}
	p.SetBackend(b)
	o.busy.Store(true)
	if w := do(h, http.MethodPost, OpenFilePath, openBody("ok", ""), json); w.Code != http.StatusTooManyRequests || code(t, w) != "busy" {
		t.Fatalf("busy: %d", w.Code)
	}
	o.busy.Store(false)
	if len(*calls) != 0 {
		t.Fatalf("opened %v", *calls)
	}
}

// A server that cannot be reached is 502 desktop_unreachable.
func TestOpenFileUnreachable(t *testing.T) {
	dead := NewBackend(NativeTarget(""), NewLink([]string{filepath.Join(t.TempDir(), "no-termote")}, nil), OpenCookieStore(filepath.Join(t.TempDir(), "c")))
	t.Cleanup(dead.Close)
	p, h := newTestProxy(t, dead)
	p.OpenFile, _ = stubOpener(nil)
	if w := do(h, http.MethodPost, OpenFilePath, openBody("ok", ""), withToken("Content-Type", "application/json")); w.Code != http.StatusBadGateway || code(t, w) != "desktop_unreachable" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// An item the opener takes: an absolute path without NUL or a line break,
// a known kind, an id of two decimal numbers.
func TestOpenItemValid(t *testing.T) {
	ok := openItem{Abs: fakeOpenAbs, Kind: "dir", ID: "12:34"}
	if !ok.valid() {
		t.Fatal("valid item refused")
	}
	for _, bad := range []openItem{
		{Abs: "", Kind: "file", ID: "1:2"},
		{Abs: "rel/a", Kind: "file", ID: "1:2"},
		{Abs: fakeOpenAbs + "\n", Kind: "file", ID: "1:2"},
		{Abs: fakeOpenAbs + "\xff", Kind: "file", ID: "1:2"},
		{Abs: fakeOpenAbs + strings.Repeat("x", openPathMax), Kind: "file", ID: "1:2"},
		{Abs: fakeOpenAbs, Kind: "link", ID: "1:2"},
		{Abs: fakeOpenAbs, Kind: "file", ID: "1"},
		{Abs: fakeOpenAbs, Kind: "file", ID: "-1:2"},
	} {
		if bad.valid() {
			t.Fatalf("%+v taken", bad)
		}
	}
	if NewFileOpener().open == nil {
		t.Fatal("no system opener")
	}
}

// startOpener answers an opener's exit status when asked, ignores it
// otherwise, and does not wait past openerTimeout for one that stays.
func TestStartOpener(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix tools")
	}
	if err := startOpener(exec.Command("/bin/sh", "-c", "exit 3"), true); err == nil {
		t.Fatal("exit status 3 taken")
	}
	if err := startOpener(exec.Command("/bin/sh", "-c", "exit 3"), false); err != nil {
		t.Fatal(err)
	}
	if err := startOpener(exec.Command(filepath.Join(t.TempDir(), "none")), false); err == nil {
		t.Fatal("a missing opener started")
	}
	start := time.Now()
	saved := openerTimeout
	openerTimeout = 50 * time.Millisecond
	defer func() { openerTimeout = saved }()
	if err := startOpener(exec.Command("/bin/sh", "-c", "sleep 2"), true); err != nil || time.Since(start) > time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
}
