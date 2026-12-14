package core

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// fakeTimers is a clock and timers that move only when the test says.
type fakeTimers struct {
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	at        time.Time
	f         func()
	cancelled bool
	fired     bool
}

func newFakeGone() (*RendererGone, *fakeTimers) {
	ft := &fakeTimers{now: time.Unix(1_000_000, 0)}
	g := NewRendererGone()
	g.now = func() time.Time { return ft.now }
	g.after = func(d time.Duration, f func()) func() {
		t := &fakeTimer{at: ft.now.Add(d), f: f}
		ft.timers = append(ft.timers, t)
		return func() { t.cancelled = true }
	}
	return g, ft
}

// advance moves the clock and fires what is due (a cancelled timer whose
// cancel lost the race still fires: fire must drop it itself).
func (ft *fakeTimers) advance(d time.Duration, fireCancelled bool) {
	ft.now = ft.now.Add(d)
	for _, t := range ft.timers {
		if !t.fired && !t.at.After(ft.now) && (!t.cancelled || fireCancelled) {
			t.fired = true
			t.f()
		}
	}
}

func TestRendererGoneReloadsAtMostEvery30s(t *testing.T) {
	g, ft := newFakeGone()
	n := 0
	reload := func() { n++ }
	if a, w := g.Gone(1, GoneCrashed, reload); a != GoneReloaded || w != 0 || n != 1 {
		t.Fatalf("first end: %v %v %d", a, w, n)
	}
	ft.advance(10*time.Second, false)
	if a, w := g.Gone(1, GoneMemory, reload); a != GoneScheduled || w != 20*time.Second || n != 1 || !g.Waiting(1) {
		t.Fatalf("second end: %v %v %d", a, w, n)
	}
	// A third end while one waits schedules nothing more.
	if a, _ := g.Gone(1, GoneCrashed, reload); a != GoneIgnored || len(ft.timers) != 1 {
		t.Fatalf("third end: %v %d", a, len(ft.timers))
	}
	ft.advance(19*time.Second, false)
	if n != 1 {
		t.Fatal("reloaded too soon")
	}
	ft.advance(time.Second, false)
	if n != 2 || g.Waiting(1) {
		t.Fatalf("not reloaded at 30 s: %d", n)
	}
	// The next end waits 30 s from that reload, not from the first.
	ft.advance(5*time.Second, false)
	if a, w := g.Gone(1, GoneCrashed, reload); a != GoneScheduled || w != 25*time.Second {
		t.Fatalf("after the waited reload: %v %v", a, w)
	}
	// Another window has its own pace.
	if a, _ := g.Gone(2, GoneCrashed, func() {}); a != GoneReloaded {
		t.Fatalf("other window: %v", a)
	}
	// 30 s or more after: at once again.
	g2, ft2 := newFakeGone()
	g2.Gone(1, GoneCrashed, reload)
	ft2.advance(ReloadEvery, false)
	if a, _ := g2.Gone(1, GoneCrashed, reload); a != GoneReloaded {
		t.Fatalf("after 30 s: %v", a)
	}
	// A clock set back does not hold the reload for long.
	ft2.now = ft2.now.Add(-time.Hour)
	if a, _ := g2.Gone(1, GoneCrashed, reload); a != GoneReloaded {
		t.Fatalf("clock back: %v", a)
	}
}

func TestRendererGoneByAPIIsNoEnd(t *testing.T) {
	g, _ := newFakeGone()
	if a, _ := g.Gone(1, GoneByAPI, func() { t.Fatal("reloaded") }); a != GoneIgnored {
		t.Fatal(a)
	}
	if GoneCrashed.String() != "crashed" || GoneMemory.String() != "memory" || GoneByAPI.String() != "api" {
		t.Fatal("reason names")
	}
}

func TestRendererGoneUserReloadCancels(t *testing.T) {
	g, ft := newFakeGone()
	n := 0
	reload := func() { n++ }
	g.Gone(1, GoneCrashed, reload)
	g.Gone(1, GoneCrashed, reload)
	g.UserReload(1)
	g.UserReload(9) // no state: nothing
	if g.Waiting(1) || !ft.timers[0].cancelled {
		t.Fatal("still waiting")
	}
	// Even a timer whose cancel came too late reloads nothing.
	ft.advance(ReloadEvery, true)
	if n != 1 {
		t.Fatalf("reloaded after the user's reload: %d", n)
	}
	// 30 s after the last automatic reload, the next end reloads at once.
	g.Gone(1, GoneCrashed, reload)
	if n != 2 {
		t.Fatalf("after 30 s: %d", n)
	}
}

func TestRendererGoneForget(t *testing.T) {
	g, ft := newFakeGone()
	n := 0
	reload := func() { n++ }
	g.Gone(1, GoneCrashed, reload)
	g.Gone(1, GoneCrashed, reload)
	g.Forget(1)
	g.Forget(1)
	ft.advance(ReloadEvery, true)
	if n != 1 || g.Waiting(1) {
		t.Fatalf("a closed window reloaded: %d", n)
	}
	// Forgotten: its next end counts as a first one.
	if a, _ := g.Gone(1, GoneCrashed, reload); a != GoneReloaded {
		t.Fatal(a)
	}
}

func TestRendererGoneDied(t *testing.T) {
	g, ft := newFakeGone()
	for i := 1; i < MaxDeaths; i++ {
		if g.Died(1) {
			t.Fatalf("stopped at %d", i)
		}
		ft.advance(time.Minute, false)
	}
	if !g.Died(1) {
		t.Fatal("the 4th end in 5 minutes did not stop")
	}
	// The count starts again after a stop.
	if g.Died(1) {
		t.Fatal("stopped again at once")
	}
	// Ends older than 5 minutes no longer count.
	g2, ft2 := newFakeGone()
	for range 10 {
		if g2.Died(1) {
			t.Fatal("ends 2 minutes apart stopped")
		}
		ft2.advance(2*time.Minute, false)
	}
	// One counted at a later time than now (clock set back) is dropped.
	g3, ft3 := newFakeGone()
	g3.Died(1)
	g3.Died(1)
	g3.Died(1)
	ft3.now = ft3.now.Add(-time.Hour)
	if g3.Died(1) {
		t.Fatal("ends from the future counted")
	}
}

// The real timer runs a reload that waited.
func TestRendererGoneRealTimer(t *testing.T) {
	g := NewRendererGone()
	done := make(chan struct{})
	cancel := g.after(time.Millisecond, func() { close(done) })
	defer cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timer never fired")
	}
}

// The crashed page is the app's own: GET only, no script, the page's
// language, a link to the app's start.
func TestProxyCrashedPage(t *testing.T) {
	p, h := newTestProxy(t, nil)
	w := do(h, http.MethodGet, "/desktop/crashed", nil, nil)
	body := w.Body.String()
	if w.Code != 200 || w.Header().Get("Content-Security-Policy") != pagePolicy || !strings.Contains(body, "Termote stopped responding") ||
		!strings.Contains(body, `<a class="button" href="/">Reload</a>`) || strings.Contains(body, "<script") {
		t.Fatalf("%d %s", w.Code, body)
	}
	if w := do(h, http.MethodHead, "/desktop/crashed", nil, nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := do(h, http.MethodPost, "/desktop/crashed", nil, nil); w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD" {
		t.Fatal(w.Code)
	}
	p.Prefs.Restore("vi")
	if body := do(h, http.MethodGet, "/desktop/crashed", nil, nil).Body.String(); !strings.Contains(body, `<html lang="vi">`) ||
		!strings.Contains(body, "Termote ngừng phản hồi") || !strings.Contains(body, "Tải lại") {
		t.Fatal(body)
	}
}

// The offline page loaded again once the target was reached (WebView2's
// recovery loads the last URL Go set) goes on to the app's start, and uses
// up the keys of its buttons as any page of another state.
func TestProxyOfflinePageReachedGoesHome(t *testing.T) {
	p, h := newTestProxy(t, nil)
	info := OfflineInfo{Target: "This computer"}
	p.Offline = func() OfflineInfo { return info }
	p.StartServer = func(context.Context) bool { return true }
	if body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String(); !strings.Contains(body, "/desktop/server?start=1") {
		t.Fatal(body)
	}
	info.Reached = true
	w := do(h, http.MethodGet, "/desktop/offline", nil, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `content="0;url=/"`) || p.serverKey.Load() != nil || p.installKey.Load() != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := do(h, http.MethodPut, "/desktop/offline", nil, nil); w.Code != 405 {
		t.Fatal(w.Code)
	}
}
