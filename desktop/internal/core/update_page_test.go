package core

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"regexp"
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
	var got []UpdateRequest
	ans, ok := UpdateAnswer{Started: true, Choice: ChoiceBoth, ServerStep: StepUpdater}, true
	p.StartUpdate = func(_ context.Context, req UpdateRequest) (UpdateAnswer, bool) {
		got = append(got, req)
		return ans, ok
	}
	// An older PWA's body is taken and ignored.
	w := do(h, http.MethodPost, "/desktop/update", strings.NewReader(`{"task":true}`), withToken())
	if w.Code != 202 || w.Body.String() != `{"started":true,"choice":"both","serverStep":"updater"}`+"\n" ||
		w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	ans = UpdateAnswer{Started: true}
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken()); w.Code != 202 || w.Body.String() != "{\"started\":true}\n" {
		t.Fatalf("no body: %d %s", w.Code, w.Body)
	}
	ans = UpdateAnswer{Choice: "both"}
	if w := do(h, http.MethodPost, "/desktop/update", strings.NewReader(`{"fallback":true}`), withToken()); w.Code != 200 || w.Body.String() != "{\"started\":false}\n" {
		t.Fatalf("cancel: %d %s", w.Code, w.Body)
	}
	ok = false
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken()); w.Code != 409 || code(t, w) != "update_busy" {
		t.Fatalf("busy: %d", w.Code)
	}
	// The app's new version waits ready: told apart from busy.
	ans = UpdateAnswer{Ready: true}
	if w := do(h, http.MethodPost, "/desktop/update", nil, withToken()); w.Code != 409 || code(t, w) != "update_ready" {
		t.Fatalf("ready: %d", w.Code)
	}
	for _, body := range []string{"{", strings.Repeat(" ", updateBodyMax+1)} {
		if w := do(h, http.MethodPost, "/desktop/update", strings.NewReader(body), withToken()); w.Code != 400 {
			t.Fatalf("body %.20q: %d", body, w.Code)
		}
	}
	if w := do(h, http.MethodPut, "/desktop/update", nil, withToken()); w.Code != 405 {
		t.Fatalf("PUT: %d", w.Code)
	}
	if len(got) != 5 {
		t.Fatalf("%+v", got)
	}
}

// startAnswer is a StartUpdate that answers started after yes, and counts.
func startAnswer(n *atomic.Int32, started, ok func() bool) func(context.Context, UpdateRequest) (UpdateAnswer, bool) {
	return func(context.Context, UpdateRequest) (UpdateAnswer, bool) {
		n.Add(1)
		if !ok() {
			return UpdateAnswer{}, false
		}
		return UpdateAnswer{Started: started()}, true
	}
}

func yes() bool { return true }
func no() bool  { return false }

// The old-termote page's button starts only while the target is too old
// for the app (and from a signed release), only on GET, and sends the window
// on to the progress page, whose reload starts nothing, with a page that
// reloads there (no 3xx: the webviews do not follow one from the app's
// scheme); anything else goes back to the old-termote page while the target
// is too old.
func TestProxyUpdatePageStart(t *testing.T) {
	p, h := newTestProxy(t, nil)
	var starts atomic.Int32
	p.StartUpdate = startAnswer(&starts, yes, yes)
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
	// Cancel goes back to the old-termote page, read after the answer:
	// updated another way meanwhile, on to Termote.
	p.StartUpdate = startAnswer(&starts, no, yes)
	see(http.MethodGet, "/desktop/update?start=1", "/desktop/offline")
	var updated atomic.Bool
	p.Offline = func() OfflineInfo {
		if updated.Load() {
			return OfflineInfo{Target: "This computer"}
		}
		return info
	}
	p.StartUpdate = startAnswer(&starts, func() bool { updated.Store(true); return false }, yes)
	see(http.MethodGet, "/desktop/update?start=1", "/")
	updated.Store(false)
	// Refused (one is asked or runs): that run's page.
	p.StartUpdate = startAnswer(&starts, yes, no)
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
	if body := updatePage("en", st, true); !strings.Contains(body, "was not updated") || !strings.Contains(body, `href="/desktop/update?start=1"`) ||
		!strings.Contains(body, "<pre>rolled back</pre>") {
		t.Fatalf("old: %s", body)
	}
	if body := updatePage("en", st, false); strings.Contains(body, "start=1") || !strings.Contains(body, "Back to Termote") {
		t.Fatalf("running server: %s", body)
	}
	st.Retry = false
	if body := updatePage("en", st, true); strings.Contains(body, "start=1") {
		t.Fatalf("refusal: %s", body)
	}
}

func TestProxyAppOldPage(t *testing.T) {
	p, h := newTestProxy(t, nil)
	w := do(h, http.MethodGet, "/desktop/app-old", nil, nil)
	if w.Code != 200 || w.Header().Get("Content-Security-Policy") != pagePolicy || !strings.Contains(w.Body.String(), "older than Termote on This computer") ||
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
	// A packaged copy: the Store updates it, no releases link, no button.
	p.AppInfo = func() AppUpdateInfo { return AppUpdateInfo{Version: "2.39.0", Store: true} }
	p.StartAppUpdate = func(context.Context) bool { return true }
	if body := do(h, http.MethodGet, "/desktop/app-old", nil, nil).Body.String(); !strings.Contains(body, "The Microsoft Store updates this app") ||
		strings.Contains(body, releasesURL) || strings.Contains(body, "start=app") {
		t.Fatal(body)
	}
}

// The app-old page offers the app's own update when it can, and its link
// starts only what StartAppUpdate takes (it reads the server itself), on GET,
// at most once per retryEvery; refused or cancelled, back to Termote.
func TestProxyAppOldStart(t *testing.T) {
	p, h := newTestProxy(t, nil)
	p.SetBackend(newFakeBackend(t, "serve"))
	if body := do(h, http.MethodGet, "/desktop/app-old", nil, nil).Body.String(); strings.Contains(body, "start=app") {
		t.Fatalf("no self update: %s", body)
	}
	can := AppUpdateInfo{Version: "2.39.0", CanUpdate: true}
	p.AppInfo = func() AppUpdateInfo { return can }
	var starts atomic.Int32
	take := true
	p.StartAppUpdate = func(context.Context) bool { starts.Add(1); return take }
	keyRe := regexp.MustCompile(`href="/desktop/app-old\?start=app&amp;key=([0-9a-f]{32})"`)
	page := func() string {
		t.Helper()
		body := do(h, http.MethodGet, "/desktop/app-old", nil, nil).Body.String()
		m := keyRe.FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("button: %s", body)
		}
		return m[1]
	}
	stale := page()
	key := page()
	if key == stale {
		t.Fatal("the key is not new")
	}
	if body := do(h, http.MethodGet, "/desktop/app-old?termote=older", nil, nil).Body.String(); strings.Contains(body, "start=app") {
		t.Fatalf("termote older: %s", body)
	}
	can.CanUpdate = false
	if body := do(h, http.MethodGet, "/desktop/app-old", nil, nil).Body.String(); strings.Contains(body, "start=app") {
		t.Fatalf("cannot: %s", body)
	}
	can.CanUpdate = true
	key = page()
	goes := func(method, where string) {
		t.Helper()
		w := do(h, method, "/desktop/app-old?start=app&key="+key, nil, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `content="0;url=`+where+`"`) {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body)
		}
	}
	// No key, an old one, another: never asked.
	for _, q := range []string{"", "&key=" + stale, "&key=" + strings.Repeat("0", 32), "&key=" + key[:31]} {
		if w := do(h, http.MethodGet, "/desktop/app-old?start=app"+q, nil, nil); !strings.Contains(w.Body.String(), `content="0;url=/"`) {
			t.Fatalf("%q: %s", q, w.Body)
		}
	}
	if n := starts.Load(); n != 0 {
		t.Fatalf("%d starts without the key", n)
	}
	goes(http.MethodHead, "/")
	goes(http.MethodGet, "/desktop/update")
	goes(http.MethodGet, "/") // used up
	if n := starts.Load(); n != 1 {
		t.Fatalf("%d starts", n)
	}
	key = page()
	goes(http.MethodGet, "/") // within retryEvery: not asked
	p.lastRetry.Store(0)
	key = page()
	take = false
	goes(http.MethodGet, "/")
	if n := starts.Load(); n != 2 {
		t.Fatalf("%d starts", n)
	}
}

// "Check again" reads the server again, at most once per retryEvery, and
// goes back to the progress page; it takes no other query.
func TestProxyUpdatePageRecheck(t *testing.T) {
	p, h := newTestProxy(t, nil)
	var n atomic.Int32
	p.RecheckUpdate = func() { n.Add(1) }
	for range 2 {
		w := do(h, http.MethodGet, "/desktop/update?check=1", nil, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `content="0;url=/desktop/update"`) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if n.Load() != 1 {
		t.Fatalf("%d rechecks", n.Load())
	}
	p.lastRetry.Store(0)
	do(h, http.MethodGet, "/desktop/update?check=1&x=1", nil, nil)
	do(h, http.MethodHead, "/desktop/update?check=1", nil, nil)
	if n.Load() != 1 {
		t.Fatalf("%d rechecks", n.Load())
	}
}

// The check carries the app's part, computed at each answer.
func TestProxyUpdateCheckApp(t *testing.T) {
	p, h := newTestProxy(t, nil)
	calls := 0
	p.AppInfo = func() AppUpdateInfo { calls++; return AppUpdateInfo{Version: "2.39.0", Reason: "dev"} }
	for range 2 {
		w := do(h, http.MethodGet, "/desktop/update-check", nil, withToken())
		var got struct {
			Failed bool          `json:"failed"`
			App    AppUpdateInfo `json:"app"`
		}
		// updateTo is always sent: its absence names an older app.
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || !got.Failed || got.App.Version != "2.39.0" || got.App.CanUpdate || got.App.Reason != "dev" ||
			!strings.Contains(w.Body.String(), `"updateTo":""`) {
			t.Fatalf("%s", w.Body)
		}
	}
	if calls != 2 {
		t.Fatalf("%d", calls)
	}
	// A packaged copy says so; an unpackaged one sends no store field.
	if strings.Contains(do(h, http.MethodGet, "/desktop/update-check", nil, withToken()).Body.String(), `"store"`) {
		t.Fatal("store sent for an unpackaged copy")
	}
	p.AppInfo = func() AppUpdateInfo { return AppUpdateInfo{Version: "2.39.0", Store: true} }
	if body := do(h, http.MethodGet, "/desktop/update-check", nil, withToken()).Body.String(); !strings.Contains(body, `"store":true`) {
		t.Fatal(body)
	}
}

// The combined update's page: each state, escaped, reloading while it goes
// on, the Updater's lines on its way, "Check again" after the wait ran out.
func TestSelfUpdatePage(t *testing.T) {
	server := UpdateStatus{Lines: []string{"<b>Updating v2.39.0</b>"}}
	cases := []struct {
		st     SelfStatus
		want   []string
		reload bool
	}{
		{SelfStatus{State: SelfConfirming}, []string{"Answer the app"}, true},
		{SelfStatus{State: SelfServer, Target: "WSL: <x>", App: "2.39.0", Step: StepUpdater}, []string{"WSL: &lt;x&gt;"}, true},
		{SelfStatus{State: SelfServer, Target: "x", App: "2.39.0", Step: StepUpdater}, []string{"&lt;b&gt;Updating v2.39.0"}, true},
		{SelfStatus{State: SelfApp, App: "2.39.0", To: "2.40.0", Doing: "Downloading"}, []string{"from v2.39.0 to v2.40.0", "Downloading…"}, true},
		{SelfStatus{State: SelfApp, App: "2.39.0", To: "2.40.0", Doing: "Downloading", Done: 57, Total: 100}, []string{"Downloading… 57%"}, true},
		{SelfStatus{State: SelfCancelling}, []string{"Cancelling"}, true},
		{SelfStatus{State: SelfReady, To: "2.40.0"}, []string{"v2.40.0 is ready", "installs when you quit"}, false},
		{SelfStatus{State: SelfRestarting, To: "2.40.0"}, []string{"restarts as v2.40.0"}, true},
		{SelfStatus{State: SelfDone, Message: "a <done>"}, []string{"a &lt;done&gt;", `href="/"`}, false},
		{SelfStatus{State: SelfFailed, Message: "m", Recheck: true}, []string{"did not complete", `href="/desktop/update?check=1"`, "Back to Termote"}, false},
	}
	for _, c := range cases {
		body := selfUpdatePage("en", c.st, server, "")
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: no %q in %s", c.st.State, w, body)
			}
		}
		if strings.Contains(body, `http-equiv="refresh"`) != c.reload || strings.Contains(body, "<b>") {
			t.Errorf("%s: %s", c.st.State, body)
		}
	}
	// The server's download, while its Termote tells it
	server.Done, server.Total = 42, 100
	st := SelfStatus{State: SelfServer, Target: "x", App: "2.39.0", Step: StepUpdater}
	if body := selfUpdatePage("vi", st, server, ""); !strings.Contains(body, "<p>Đang tải… 42%</p>") {
		t.Fatal(body)
	}
	if body := selfUpdatePage("en", SelfStatus{State: SelfFailed, Message: "m"}, server, ""); strings.Contains(body, "check=1") {
		t.Fatal(body)
	}
	// Served instead of the Updater's page while the app's update shows.
	p, h := newTestProxy(t, nil)
	p.Self = NewSelfUpdater("2.39.0")
	if body := do(h, http.MethodGet, "/desktop/update", nil, nil).Body.String(); !strings.Contains(body, "No update is running") {
		t.Fatal(body)
	}
	p.Self.Begin(tgA, "2.39.0", "")
	if body := do(h, http.MethodGet, "/desktop/update", nil, nil).Body.String(); !strings.Contains(body, "Update Termote and the app?") {
		t.Fatal(body)
	}
}

func TestSelfConfirmText(t *testing.T) {
	if got := SelfConfirmText("en", "This computer", "2.39.0", "2.39.0", SelfOptions{Both: true}); !strings.HasPrefix(got, "Update Termote on This computer from v2.39.0 to the newest release, then this app (v2.39.0)") ||
		!strings.Contains(got, "reconnect") || !strings.Contains(got, "settings and sign-ins stay") ||
		!strings.Contains(got, "downloads it in the background and asks you to restart when it is ready, or installs it when you quit") {
		t.Fatal(got)
	}
	if got := SelfConfirmText("vi", "x", "2.39.0", "2.39.0", SelfOptions{Both: true}); !strings.Contains(got, "tải xong sẽ hỏi bạn khởi động lại, hoặc tự cài khi bạn thoát") {
		t.Fatal(got)
	}
	if got := SelfConfirmText("en", "x", "2.39.0", "2.40.0", SelfOptions{AppOnly: true, AppTo: "2.40.0"}); !strings.HasPrefix(got, "Update this app from v2.39.0 to v2.40.0, the version of Termote on x?") ||
		strings.Contains(got, "stays on") {
		t.Fatal(got)
	}
	// The app alone past its server: the server stays on its version.
	ahead := SelfOptions{AppOnly: true, AppTo: "2.41.0", AppAhead: true}
	if got := SelfConfirmText("en", "x", "2.39.0", "2.40.0", ahead); !strings.HasPrefix(got, "Update this app from v2.39.0 to v2.41.0, the newest release?") ||
		!strings.Contains(got, "Termote on x stays on its current version: some new features may work only once it is updated, and if it becomes too old for the app, the app shows how to update it.") {
		t.Fatal(got)
	}
	if got := SelfConfirmText("vi", "x", "2.39.0", "2.40.0", ahead); !strings.HasPrefix(got, "Cập nhật ứng dụng này từ v2.39.0 lên v2.41.0 (bản phát hành mới nhất)?") ||
		!strings.Contains(got, "Termote trên x vẫn ở phiên bản hiện tại") {
		t.Fatal(got)
	}
	// Both, and the app alone past the server.
	ahead.Both = true
	if got := SelfConfirmText("en", "x", "2.39.0", "2.40.0", ahead); !strings.HasPrefix(got, "Update Termote on x from v2.40.0 to the newest release") ||
		!strings.Contains(got, "Choose “App only” to update only this app, to v2.41.0; Termote on x then stays on its current version") ||
		strings.Contains(got, "too old for the app") {
		t.Fatal(got)
	}
	if got := SelfConfirmText("vi", "x", "2.39.0", "2.40.0", ahead); !strings.Contains(got, "Chọn “Chỉ ứng dụng” để chỉ cập nhật ứng dụng này lên v2.41.0; khi đó Termote trên x vẫn ở phiên bản hiện tại") {
		t.Fatal(got)
	}
}

// The old-termote page offers the app's update from 1.10.0 on.
func TestOfflinePageUpdateButton(t *testing.T) {
	old := OfflineInfo{Target: "This computer", Old: true, Version: "2.37.0"}
	if body := offlinePage("en", old, true); !strings.Contains(body, `href="/desktop/update?start=1"`) {
		t.Fatalf("button: %s", body)
	}
	if body := offlinePage("en", old, false); strings.Contains(body, "start=1") {
		t.Fatalf("no updater: %s", body)
	}
	old.Version = "1.9.0"
	if body := offlinePage("en", old, true); strings.Contains(body, "start=1") {
		t.Fatalf("unsigned: %s", body)
	}
}

func TestUpdateConfirmText(t *testing.T) {
	if got := UpdateConfirmText("en", "WSL: Ubuntu", "2.37.0", false, false); !strings.HasPrefix(got, "Update Termote on WSL: Ubuntu from v2.37.0 to the newest release?") ||
		!strings.Contains(got, "desktop app may need an update") {
		t.Fatal(got)
	}
	if got := UpdateConfirmText("en", "This computer", "", true, false); !strings.HasPrefix(got, "Update Termote on This computer to the newest release with Homebrew") {
		t.Fatal(got)
	}
	if got := UpdateConfirmText("en", "This computer", "2.37.0", false, true); !strings.HasPrefix(got, "Update Termote on This computer from v2.37.0") ||
		!strings.Contains(got, "The Microsoft Store updates this app") {
		t.Fatal(got)
	}
	if got := UpdateConfirmText("en", "This computer", "", false, false); strings.Contains(got, "Microsoft Store") {
		t.Fatal(got)
	}
	if got := BrewConfirmText("en", "This computer"); !strings.Contains(got, "installed with Homebrew") {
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

// stagedHarness is a SelfUpdater whose app's part stages at once (or waits
// for gate), with a fake staged copy.
func stagedSelf(t *testing.T, gate chan struct{}) (*SelfUpdater, *fakeStaged) {
	t.Helper()
	staged := &fakeStaged{}
	s := NewSelfUpdater("2.39.0")
	s.Stage = func(ctx context.Context, v string, step func(string), progress func(done, total int64)) (StagedApp, error) {
		progress(57, 100)
		if gate != nil {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return staged, nil
	}
	return s, staged
}

// waitState waits for s to reach state.
func waitState(t *testing.T, s *SelfUpdater, state SelfState) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for s.Status().State != state {
		if time.Now().After(deadline) {
			t.Fatalf("%+v, not %s", s.Status(), state)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// The bar's routes: the status in each state, restart and cancel, the
// token and the origin required.
func TestProxyUpdateStatusRoutes(t *testing.T) {
	p, h := newTestProxy(t, newFakeBackend(t, "serve"))
	for _, path := range []string{"/desktop/update-status", "/desktop/update-restart", "/desktop/update-cancel"} {
		method := http.MethodPost
		if path == "/desktop/update-status" {
			method = http.MethodGet
		}
		if w := do(h, method, path, nil, nil); w.Code != 403 {
			t.Fatalf("%s no token: %d", path, w.Code)
		}
		if w := do(h, method, path, nil, withToken("Origin", "https://evil.example")); w.Code != 403 {
			t.Fatalf("%s another origin: %d", path, w.Code)
		}
	}
	status := func() UpdateStatusAnswer {
		t.Helper()
		w := do(h, http.MethodGet, "/desktop/update-status", nil, withToken())
		var a UpdateStatusAnswer
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &a) != nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return a
	}
	post := func(path, body string) int {
		t.Helper()
		var rd *strings.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		if rd == nil {
			return do(h, http.MethodPost, path, nil, withToken()).Code
		}
		return do(h, http.MethodPost, path, rd, withToken()).Code
	}
	if a := status(); a.State != "idle" {
		t.Fatalf("%+v", a)
	}
	if do(h, http.MethodPost, "/desktop/update-status", nil, withToken()).Code != 405 ||
		do(h, http.MethodGet, "/desktop/update-restart", nil, withToken()).Code != 405 ||
		post("/desktop/update-cancel", "{") != 400 || post("/desktop/update-cancel", strings.Repeat(" ", updateBodyMax+1)) != 400 {
		t.Fatal("method or body taken")
	}
	if post("/desktop/update-restart", "") != 409 {
		t.Fatal("restart with nothing ready")
	}
	// The app's download, then ready, then a restart.
	gate := make(chan struct{})
	s, staged := stagedSelf(t, gate)
	p.Self = s
	restarted := make(chan struct{}, 1)
	s.OnRestart = func(*Handoff) { restarted <- struct{}{} }
	s.Begin(tgA, "2.40.0", "")
	if a := status(); a.State != "confirming" {
		t.Fatalf("%+v", a)
	}
	s.Answer(ChoiceApp, "")
	deadline := time.Now().Add(5 * time.Second)
	for status().Done != 57 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if a := status(); a.State != "app" || a.To != "2.40.0" || a.Done != 57 || a.Total != 100 {
		t.Fatalf("%+v", a)
	}
	if post("/desktop/update-restart", "{}") != 409 {
		t.Fatal("restart while downloading")
	}
	close(gate)
	waitState(t, s, SelfReady)
	if a := status(); a.State != "ready" || a.Done != 0 {
		t.Fatalf("%+v", a)
	}
	// Hidden: reads as idle, still ready.
	if post("/desktop/update-cancel", "") != 204 || status().State != "idle" || s.Status().State != SelfReady {
		t.Fatalf("%+v", s.Status())
	}
	s.Reveal()
	// Another copy refuses the restart: 409 update_failed, still ready, the
	// reason in the status and on the details page.
	staged.mu.Lock()
	staged.commitErr = ErrOtherCopies
	staged.mu.Unlock()
	if post("/desktop/update-restart", "{}") != 409 {
		t.Fatal("refused restart answered")
	}
	why := NativeText("en", "self.msg.restartOthers")
	if st := status(); st.State != "ready" || st.Message != why {
		t.Fatalf("%+v", st)
	}
	if body := do(h, http.MethodGet, "/desktop/update", nil, nil).Body.String(); !strings.Contains(body, html.EscapeString(why)) {
		t.Fatal(body)
	}
	staged.mu.Lock()
	staged.commitErr = nil
	staged.mu.Unlock()
	if post("/desktop/update-restart", "{}") != 204 {
		t.Fatal("restart refused")
	}
	<-restarted
	if c, _, _ := staged.counts(); c != 2 || status().State != "restarting" || post("/desktop/update-cancel", "") != 409 {
		t.Fatalf("%d %+v", c, status())
	}
	// A download cancelled.
	p2, h2 := newTestProxy(t, newFakeBackend(t, "serve"))
	s2, _ := stagedSelf(t, make(chan struct{}))
	p2.Self = s2
	s2.Begin(tgA, "2.40.0", "")
	s2.Answer(ChoiceApp, "")
	if w := do(h2, http.MethodPost, "/desktop/update-cancel", nil, withToken()); w.Code != 204 {
		t.Fatalf("cancel: %d", w.Code)
	}
	waitState(t, s2, SelfIdle)
}

// The server's download shows its bytes, in the app's own update and in a run
// of the Updater alone, and none once it ended; its lines stay out of the
// details page.
func TestProxyUpdateStatusServerDownload(t *testing.T) {
	b := newFakeBackend(t, "serve")
	p, h := newTestProxy(t, b)
	out, finish := make(chan io.Writer, 1), make(chan struct{})
	u := NewUpdater(func(_ []string, w io.Writer) (func() error, error) {
		out <- w
		return func() error { <-finish; return nil }, nil
	}, func(context.Context, []string) ([]byte, error) { return nil, nil })
	p.Updates = u
	status := func() string {
		t.Helper()
		return strings.TrimSpace(do(h, http.MethodGet, "/desktop/update-status", nil, withToken()).Body.String())
	}
	page := func() string { return do(h, http.MethodGet, "/desktop/update", nil, nil).Body.String() }
	u.Begin(b.Target, "2.39.0")
	u.Start(b.Target, false)
	w := <-out
	io.WriteString(w, "Updating v2.39.0\n")
	if got := status(); got != `{"state":"server","details":true}` || strings.Contains(page(), "%</p>") {
		t.Fatalf("no progress told: %s %s", got, page())
	}
	io.WriteString(w, updateProgressPrefix+"download 57 100\n")
	if got := status(); got != `{"state":"server","done":57,"total":100,"details":true}` {
		t.Fatal(got)
	}
	if body := page(); !strings.Contains(body, "<p>Downloading… 57%</p>") || strings.Contains(body, "termote-progress") {
		t.Fatal(body)
	}
	// The app's own update, its server's part under way
	s, _ := stagedSelf(t, nil)
	p.Self = s
	s.Begin(b.Target, "2.39.0", "2.40.0")
	s.Answer(ChoiceBoth, StepUpdater)
	if got := status(); got != `{"state":"server","done":57,"total":100,"details":true}` || !strings.Contains(page(), "Downloading… 57%") {
		t.Fatal(got)
	}
	io.WriteString(w, updateProgressPrefix+"end\n")
	if got := status(); got != `{"state":"server","details":true}` || strings.Contains(page(), "%</p>") {
		t.Fatal(got)
	}
	close(finish)
	for deadline := time.Now().Add(5 * time.Second); u.Busy(b.Target) && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
}

// The server's part shows as one state, and only its end can be cleared;
// a server-only run of the Updater shows too.
func TestProxyUpdateStatusServer(t *testing.T) {
	b := newFakeBackend(t, "serve")
	p, h := newTestProxy(t, b)
	s, _ := stagedSelf(t, nil)
	p.Self = s
	var spawned atomic.Int32
	finish := make(chan struct{})
	u := NewUpdater(func(argv []string, out io.Writer) (func() error, error) {
		spawned.Add(1)
		out.Write([]byte("Updating v2.39.0\n"))
		return func() error { <-finish; return errors.New("failed") }, nil
	}, func(context.Context, []string) ([]byte, error) { return nil, nil })
	p.Updates = u
	status := func() UpdateStatusAnswer {
		t.Helper()
		var a UpdateStatusAnswer
		json.Unmarshal(do(h, http.MethodGet, "/desktop/update-status", nil, withToken()).Body.Bytes(), &a)
		return a
	}
	cancel := func() int { return do(h, http.MethodPost, "/desktop/update-cancel", nil, withToken()).Code }
	// Both: the server's part through the Updater.
	s.Begin(b.Target, "2.39.0", "2.40.0")
	s.Answer(ChoiceBoth, StepUpdater)
	u.Begin(b.Target, "2.39.0")
	u.Start(b.Target, false)
	deadline := time.Now().Add(5 * time.Second)
	for !status().Details && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if a := status(); a.State != "server" || !a.Details || cancel() != 409 {
		t.Fatalf("%+v", a)
	}
	close(finish)
	s.Settled(b.Target.ID, "", false)
	for u.Busy(b.Target) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if a := status(); a.State != "failed" || a.Message == "" || !a.Details {
		t.Fatalf("%+v", a)
	}
	// Cleared: the app's and the Updater's run go.
	if cancel() != 204 || status().State != "idle" || u.Status(b.Target).State != UpdateIdle {
		t.Fatalf("%+v", status())
	}
	// A server-only run that ended shows, and clears.
	finish2 := make(chan struct{})
	u.Spawn = func(argv []string, out io.Writer) (func() error, error) {
		return func() error { <-finish2; return nil }, nil
	}
	u.lastBegin = time.Time{}
	u.Begin(b.Target, "2.39.0")
	if a := status(); a.State != "confirming" {
		t.Fatalf("%+v", a)
	}
	u.Start(b.Target, false)
	if a := status(); a.State != "server" || cancel() != 409 {
		t.Fatalf("%+v", a)
	}
	close(finish2)
	for u.Busy(b.Target) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if a := status(); a.State != "done" || a.Message == "" {
		t.Fatalf("%+v", a)
	}
	if cancel() != 204 || status().State != "idle" {
		t.Fatal("not cleared")
	}
}

// While the app's own update runs or waits, the app-old page sends the
// window to the update's page; the ready page's restart key works once.
func TestProxyUpdateReadyPages(t *testing.T) {
	p, h := newTestProxy(t, nil)
	s, staged := stagedSelf(t, nil)
	p.Self = s
	restarts := 0
	s.OnRestart = func(*Handoff) { restarts++ }
	if body := do(h, http.MethodGet, "/desktop/app-old", nil, nil).Body.String(); strings.Contains(body, `url=/desktop/update"`) {
		t.Fatal(body)
	}
	s.Begin(tgA, "2.40.0", "")
	s.Answer(ChoiceApp, "")
	waitState(t, s, SelfReady)
	for _, target := range []string{"/desktop/app-old", "/desktop/app-old?termote=older"} {
		if body := do(h, http.MethodGet, target, nil, nil).Body.String(); !strings.Contains(body, `url=/desktop/update"`) {
			t.Fatalf("%s: %s", target, body)
		}
	}
	keyRe := regexp.MustCompile(`href="/desktop/update\?restart=1&amp;key=([0-9a-f]{32})"`)
	body := do(h, http.MethodGet, "/desktop/update", nil, nil).Body.String()
	m := keyRe.FindStringSubmatch(body)
	if m == nil || !strings.Contains(body, "Restart now") {
		t.Fatal(body)
	}
	// A wrong key, or none: nothing.
	do(h, http.MethodGet, "/desktop/update?restart=1&key="+strings.Repeat("0", 32), nil, nil)
	do(h, http.MethodGet, "/desktop/update?restart=1", nil, nil)
	if restarts != 0 || s.Status().State != SelfReady {
		t.Fatal("restarted without the key")
	}
	// The key is the ready run's: the page shows it again.
	if m2 := keyRe.FindStringSubmatch(do(h, http.MethodGet, "/desktop/update", nil, nil).Body.String()); m2 == nil || m2[1] != m[1] {
		t.Fatal("another key")
	}
	if w := do(h, http.MethodGet, "/desktop/update?restart=1&key="+m[1], nil, nil); !strings.Contains(w.Body.String(), `url=/desktop/update"`) {
		t.Fatal(w.Body)
	}
	if restarts != 1 || s.Status().State != SelfRestarting {
		t.Fatalf("%d %+v", restarts, s.Status())
	}
	if c, _, _ := staged.counts(); c != 1 {
		t.Fatal("not committed")
	}
	// Used once.
	do(h, http.MethodGet, "/desktop/update?restart=1&key="+m[1], nil, nil)
	if c, _, _ := staged.counts(); c != 1 {
		t.Fatal("committed twice")
	}
}

// Updater.Clear drops only a run that ended.
func TestUpdaterClear(t *testing.T) {
	finish := make(chan struct{})
	u := NewUpdater(func([]string, io.Writer) (func() error, error) {
		return func() error { <-finish; return nil }, nil
	}, func(context.Context, []string) ([]byte, error) { return nil, nil })
	u.Begin(tgA, "2.39.0")
	u.Clear(tgA)
	if u.Status(tgA).State != UpdateConfirming {
		t.Fatal("cleared a confirming run")
	}
	u.Start(tgA, false)
	u.Clear(tgA)
	if u.Status(tgA).State != UpdateRunning {
		t.Fatal("cleared a running one")
	}
	close(finish)
	deadline := time.Now().Add(5 * time.Second)
	for u.Busy(tgA) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	u.Clear(tgA)
	if u.Status(tgA).State != UpdateIdle {
		t.Fatal("not cleared")
	}
}

// Each check the page asks for is told once, before the page is answered (it
// reads the app's update right after), with its result; a failed one too.
func TestProxyUpdateCheckOnChecked(t *testing.T) {
	r := &checkRunner{out: `{"current":"2.39.0","latest":"2.40.0","install":"release","updateAvailable":true,"command":"termote update"}`}
	p, h := newTestProxy(t, nil)
	told := make(chan ReleaseInfo, 4)
	p.OnChecked = func(info ReleaseInfo) { told <- info }
	next := func() ReleaseInfo {
		t.Helper()
		select {
		case info := <-told:
			return info
		default:
			t.Fatal("not told before the answer")
		}
		return ReleaseInfo{}
	}
	do(h, http.MethodGet, "/desktop/update-check", nil, withToken())
	if got := next(); !got.Failed {
		t.Fatalf("no backend: %+v", got)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	p.Releases, _ = newTestChecker(r)
	do(h, http.MethodGet, "/desktop/update-check", nil, withToken())
	if got := next(); got.Failed || got.Latest != "2.40.0" {
		t.Fatalf("%+v", got)
	}
	select {
	case info := <-told:
		t.Fatalf("told twice: %+v", info)
	case <-time.After(20 * time.Millisecond):
	}
	// A refused request tells nothing.
	do(h, http.MethodPost, "/desktop/update-check", nil, withToken())
	select {
	case info := <-told:
		t.Fatalf("a POST told %+v", info)
	case <-time.After(20 * time.Millisecond):
	}
}
