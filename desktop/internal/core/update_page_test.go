package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProxyUpdateCheck(t *testing.T) {
	r := &checkRunner{out: `{"current":"2.39.0","latest":"2.40.0","install":"release","updateAvailable":true,"command":"termote update"}`}
	p, h := newTestProxy(t, nil)
	if w := do(h, http.MethodGet, "/desktop/update-check", nil, nil); w.Code != 403 {
		t.Fatalf("no token: %d", w.Code)
	}
	read := func(target string) ReleaseInfo {
		t.Helper()
		w := do(h, http.MethodGet, target, nil, withToken())
		var info ReleaseInfo
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &info) != nil {
			t.Fatalf("%s: %d %s", target, w.Code, w.Body)
		}
		return info
	}
	if got := read("/desktop/update-check"); !got.Failed {
		t.Fatalf("no backend: %+v", got)
	}
	b := newFakeBackend(t, "serve")
	p.SetBackend(b)
	if got := read("/desktop/update-check"); !got.Failed {
		t.Fatalf("no checker: %+v", got)
	}
	p.Releases, _ = newTestChecker(r)
	if got := read("/desktop/update-check"); !got.UpdateAvailable || got.Latest != "2.40.0" {
		t.Fatalf("%+v", got)
	}
	read("/desktop/update-check?force=1")
	if n := r.count(); n != 1 {
		t.Fatalf("a forced check within the gap ran: %d", n)
	}
	if w := do(h, http.MethodPost, "/desktop/update-check", nil, withToken()); w.Code != 405 {
		t.Fatalf("POST: %d", w.Code)
	}
}

func TestProxyUpdateStart(t *testing.T) {
	p, h := newTestProxy(t, nil)
	if w := do(h, http.MethodPost, "/desktop/update", nil, nil); w.Code != 403 {
		t.Fatalf("no token: %d", w.Code)
	}
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken("Origin", "https://evil.example")); w.Code != 403 {
		t.Fatalf("another origin: %d", w.Code)
	}
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken()); w.Code != 503 || code(t, w) != "update_unsupported" {
		t.Fatalf("none: %d", w.Code)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	var starts atomic.Int32
	ok := true
	p.StartUpdate = func() bool { starts.Add(1); return ok }
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken()); w.Code != 202 || w.Body.String() != "{\"started\":true}\n" ||
		w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	ok = false
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken()); w.Code != 409 || code(t, w) != "update_busy" {
		t.Fatalf("busy: %d", w.Code)
	}
	if w := do(h, http.MethodPut, "/desktop/update", nil, withToken()); w.Code != 405 {
		t.Fatalf("PUT: %d", w.Code)
	}
	if n := starts.Load(); n != 2 {
		t.Fatalf("%d starts", n)
	}
	// With the app's updater, it answers once the user did: Cancel leaves
	// the asking page where it was, Update sends it to the progress.
	u, _, clock, done := testUpdater(t, "2.40.0")
	p.Updates = u
	tg := p.backend().Target
	p.StartUpdate = func() bool {
		clock.add(updateGap)
		if !u.Begin(tg, "2.39.0") {
			return false
		}
		go func() { time.Sleep(20 * time.Millisecond); u.Cancel(tg) }()
		return true
	}
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken()); w.Code != 200 || w.Body.String() != "{\"started\":false}\n" {
		t.Fatalf("cancel: %d %s", w.Code, w.Body)
	}
	p.StartUpdate = func() bool {
		clock.add(updateGap)
		u.Begin(tg, "2.39.0")
		go func() { time.Sleep(20 * time.Millisecond); u.Start(tg, false) }()
		return true
	}
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken()); w.Code != 202 || w.Body.String() != "{\"started\":true}\n" {
		t.Fatalf("update: %d %s", w.Code, w.Body)
	}
	waitDone(t, done)
}

// The old-termote page's button starts only while the target is too old
// for the app (and from a signed release), only on GET, and sends the window
// on to the progress page, whose reload starts nothing, with a page that
// reloads there (no 3xx: the webviews do not follow one from the app's
// scheme); anything else goes back to the old-termote page while the target
// is too old.
func TestProxyUpdatePageStart(t *testing.T) {
	p, h := newTestProxy(t, nil)
	var starts atomic.Int32
	p.StartUpdate = func() bool { starts.Add(1); return true }
	info := OfflineInfo{Target: "This computer"}
	p.Offline = func() OfflineInfo { return info }
	see := func(method, target, where string) {
		t.Helper()
		w := do(h, method, target, nil, nil)
		if w.Code != 200 || w.Header().Get("Location") != "" || w.Header().Get("Content-Security-Policy") != pagePolicy ||
			!strings.Contains(w.Body.String(), `content="0;url=`+where+`"`) || !strings.Contains(w.Body.String(), `<a href="`+where+`">`) {
			t.Fatalf("%s %s: %d %v %s", method, target, w.Code, w.Header(), w.Body)
		}
	}
	see(http.MethodGet, "/desktop/update?start=1", "/")
	info = OfflineInfo{Target: "This computer", Old: true, Version: "1.9.0"}
	see(http.MethodGet, "/desktop/update?start=1", "/desktop/offline")
	info.Version = "2.37.0"
	see(http.MethodHead, "/desktop/update?start=1", "/desktop/offline")
	see(http.MethodGet, "/desktop/update?start=2", "/desktop/offline")
	if n := starts.Load(); n != 0 {
		t.Fatalf("%d starts", n)
	}
	see(http.MethodGet, "/desktop/update?start=1", "/desktop/update")
	if n := starts.Load(); n != 1 {
		t.Fatalf("%d starts", n)
	}
	// The page itself starts nothing, nor does a POST without the token.
	if w := do(h, http.MethodGet, "/desktop/update", nil, nil); w.Code != 200 || starts.Load() != 1 {
		t.Fatalf("page: %d", w.Code)
	}
	if w := do(h, http.MethodPost, "/desktop/update?start=1", nil, nil); w.Code != 403 || starts.Load() != 1 {
		t.Fatalf("POST: %d", w.Code)
	}
	// With a target and the app's updater: Cancel goes back to the
	// old-termote page, Update on to the progress.
	p.SetBackend(newFakeBackend(t, "serve"))
	u, _, clock, done := testUpdater(t, "2.40.0")
	p.Updates = u
	tg := p.backend().Target
	answer := func(say func(Target)) {
		p.StartUpdate = func() bool {
			clock.add(updateGap)
			u.Begin(tg, "2.37.0")
			go func() { time.Sleep(20 * time.Millisecond); say(tg) }()
			return true
		}
	}
	answer(u.Cancel)
	see(http.MethodGet, "/desktop/update?start=1", "/desktop/offline")
	// Updated another way while the dialog waited: Cancel goes on to
	// Termote, read after the answer.
	var updated atomic.Bool
	p.Offline = func() OfflineInfo {
		if updated.Load() {
			return OfflineInfo{Target: "This computer"}
		}
		return info
	}
	answer(func(tg Target) { updated.Store(true); u.Cancel(tg) })
	see(http.MethodGet, "/desktop/update?start=1", "/")
	updated.Store(false)
	answer(func(tg Target) { u.Start(tg, false) })
	see(http.MethodGet, "/desktop/update?start=1", "/desktop/update")
	waitDone(t, done)
	p.StartUpdate = func() bool { return false }
	see(http.MethodGet, "/desktop/update?start=1", "/desktop/update")
	p.StartUpdate = nil
	see(http.MethodGet, "/desktop/update?start=1", "/desktop/offline")
}

func TestProxyUpdatePage(t *testing.T) {
	p, h := newTestProxy(t, nil)
	page := func() string {
		t.Helper()
		w := do(h, http.MethodGet, "/desktop/update", nil, nil)
		if w.Code != 200 || w.Header().Get("Content-Security-Policy") != pagePolicy || w.Header().Get("Cache-Control") != "no-store" ||
			strings.Contains(w.Body.String(), "<script") {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
		return w.Body.String()
	}
	if body := page(); !strings.Contains(body, "No update is running") {
		t.Fatalf("no backend: %s", body)
	}
	b := newFakeBackend(t, "serve")
	b.Target.Label = "WSL: <x>"
	p.SetBackend(b)
	u, sp, clock, done := testUpdater(t, "2.40.0")
	p.Updates = u
	if body := page(); !strings.Contains(body, "No update is running") {
		t.Fatalf("idle: %s", body)
	}
	u.Begin(b.Target, "2.37.0")
	if body := page(); !strings.Contains(body, "Update Termote on WSL: &lt;x&gt;?") || !strings.Contains(body, `content="1;url=/desktop/update"`) {
		t.Fatalf("confirming: %s", body)
	}
	release := make(chan struct{})
	sp.hold["termote update"] = release
	sp.out["termote update"] = "<b>Updating v2.37.0</b>\n"
	u.Start(b.Target, false)
	for !strings.Contains(page(), "Updating v2.37.0") {
		time.Sleep(time.Millisecond)
	}
	body := page()
	if !strings.Contains(body, "Updating Termote on WSL: &lt;x&gt;") || !strings.Contains(body, "&lt;b&gt;Updating v2.37.0&lt;/b&gt;") ||
		!strings.Contains(body, `http-equiv="refresh"`) || strings.Contains(body, "taking long") {
		t.Fatalf("running: %s", body)
	}
	clock.add(updateSlow)
	if body := page(); !strings.Contains(body, "taking long") {
		t.Fatalf("slow: %s", body)
	}
	close(release)
	waitDone(t, done)
	if body := page(); !strings.Contains(body, "now runs v2.40.0") || strings.Contains(body, `http-equiv="refresh"`) || !strings.Contains(body, `href="/"`) {
		t.Fatalf("done: %s", body)
	}
}

func TestUpdatePageFailed(t *testing.T) {
	st := UpdateStatus{State: UpdateFailed, Target: "This computer", Message: "The update did not complete. Termote said:", Lines: []string{"rolled back"}, Retry: true}
	if body := updatePage(st, true); !strings.Contains(body, "was not updated") || !strings.Contains(body, `href="/desktop/update?start=1"`) ||
		!strings.Contains(body, "<pre>rolled back</pre>") {
		t.Fatalf("old: %s", body)
	}
	if body := updatePage(st, false); strings.Contains(body, "start=1") || !strings.Contains(body, "Back to Termote") {
		t.Fatalf("running server: %s", body)
	}
	st.Retry = false
	if body := updatePage(st, true); strings.Contains(body, "start=1") {
		t.Fatalf("refusal: %s", body)
	}
}

func TestProxyAppOldPage(t *testing.T) {
	p, h := newTestProxy(t, nil)
	w := do(h, http.MethodGet, "/desktop/app-old", nil, nil)
	if w.Code != 200 || w.Header().Get("Content-Security-Policy") != pagePolicy || !strings.Contains(w.Body.String(), "older than Termote on this computer") ||
		!strings.Contains(w.Body.String(), releasesURL) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	b := newFakeBackend(t, "serve")
	b.Target.Label = "WSL: <x>"
	p.SetBackend(b)
	if body := do(h, http.MethodGet, "/desktop/app-old", nil, nil).Body.String(); !strings.Contains(body, "WSL: &lt;x&gt;") {
		t.Fatal(body)
	}
	// The server's API is the older one: Termote needs the update
	if body := do(h, http.MethodGet, "/desktop/app-old?termote=older", nil, nil).Body.String(); !strings.Contains(body, "Termote on WSL: &lt;x&gt; is older than this app") ||
		!strings.Contains(body, "<code>termote update</code>") || strings.Contains(body, releasesURL) {
		t.Fatal(body)
	}
	if w := do(h, http.MethodPost, "/desktop/app-old", nil, nil); w.Code != 405 {
		t.Fatalf("POST: %d", w.Code)
	}
}

// The old-termote page offers the app's update from 1.10.0 on.
func TestOfflinePageUpdateButton(t *testing.T) {
	old := OfflineInfo{Target: "This computer", Old: true, Version: "2.37.0"}
	if body := offlinePage(old, true); !strings.Contains(body, `href="/desktop/update?start=1"`) {
		t.Fatalf("button: %s", body)
	}
	if body := offlinePage(old, false); strings.Contains(body, "start=1") {
		t.Fatalf("no updater: %s", body)
	}
	old.Version = "1.9.0"
	if body := offlinePage(old, true); strings.Contains(body, "start=1") {
		t.Fatalf("unsigned: %s", body)
	}
}

func TestUpdateConfirmText(t *testing.T) {
	if got := UpdateConfirmText("WSL: Ubuntu", "2.37.0", false); !strings.HasPrefix(got, "Update Termote on WSL: Ubuntu from v2.37.0 to the newest release?") ||
		!strings.Contains(got, "desktop app may need an update") {
		t.Fatal(got)
	}
	if got := UpdateConfirmText("This computer", "", true); !strings.HasPrefix(got, "Update Termote on This computer to the newest release with Homebrew") {
		t.Fatal(got)
	}
	if got := BrewConfirmText("This computer"); !strings.Contains(got, "installed with Homebrew") {
		t.Fatal(got)
	}
}

// Only a new version read twice, versionHold apart, is a change: an update
// that rolls back (A, B, A) is none.
func TestVersionWatch(t *testing.T) {
	var reads []string
	var errAt int
	w := NewVersionWatch(func(context.Context) (string, error) {
		if len(reads) == 0 {
			return "", errors.New("no more")
		}
		v := reads[0]
		reads = reads[1:]
		errAt--
		if errAt == 0 {
			return "", errors.New("unreachable")
		}
		return v, nil
	})
	w.hold = time.Millisecond
	ctx := context.Background()
	if _, ok := w.Changed(ctx); ok {
		t.Fatal("no known version")
	}
	w.Set("2.39.0")
	reads = []string{"2.39.0"}
	if _, ok := w.Changed(ctx); ok {
		t.Fatal("same version")
	}
	reads = []string{"2.40.0", "2.39.0"}
	if _, ok := w.Changed(ctx); ok {
		t.Fatal("rolled back")
	}
	reads, errAt = []string{"2.40.0", "2.40.0"}, 2
	if _, ok := w.Changed(ctx); ok {
		t.Fatal("second read failed")
	}
	reads, errAt = []string{"2.40.0", "2.40.0"}, 0
	if v, ok := w.Changed(ctx); !ok || v != "2.40.0" {
		t.Fatalf("held: %q %v", v, ok)
	}
	reads = []string{"2.40.0"}
	if _, ok := w.Changed(ctx); ok {
		t.Fatal("kept as known")
	}
	// Cancelled during the hold.
	w.hold = time.Hour
	reads = []string{"2.41.0"}
	cctx, cancel := context.WithCancel(ctx)
	go func() { time.Sleep(10 * time.Millisecond); cancel() }()
	if _, ok := w.Changed(cctx); ok {
		t.Fatal("cancelled")
	}
}

// One read at a time, and a Set during the hold wins.
func TestVersionWatchBusyAndSet(t *testing.T) {
	gate := make(chan struct{})
	var w *VersionWatch
	n := 0
	w = NewVersionWatch(func(context.Context) (string, error) {
		n++
		if n == 1 {
			<-gate
		}
		return "2.40.0", nil
	})
	w.hold = 20 * time.Millisecond
	w.Set("2.39.0")
	res := make(chan bool)
	go func() { _, ok := w.Changed(context.Background()); res <- ok }()
	for !w.busy.Load() {
		time.Sleep(time.Millisecond)
	}
	if _, ok := w.Changed(context.Background()); ok {
		t.Fatal("two at a time")
	}
	close(gate)
	time.Sleep(5 * time.Millisecond)
	w.Set("")
	if <-res {
		t.Fatal("a Set during the hold was overwritten")
	}
}
