package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// connectHarness replaces the link's check, the WSL probe and the main
// window's navigation: urls gets each URL the main window was sent to.
type connectHarness struct {
	*testDesktop
	mu   sync.Mutex
	urls []string
}

func newConnectHarness(t *testing.T, check func(context.Context, *core.Backend) (string, error)) *connectHarness {
	t.Helper()
	h := &connectHarness{testDesktop: newTestDesktop(t)}
	origCheck, origProbe, origURL, origHealth := linkCheck, probeWSL, setMainURL, readHealth
	t.Cleanup(func() { linkCheck, probeWSL, setMainURL, readHealth = origCheck, origProbe, origURL, origHealth })
	linkCheck = check
	readHealth = func(context.Context, *core.Backend) (serverHealth, bool) { return serverHealth{}, false }
	probeWSL = func(context.Context, string) error { return errors.New("no WSL in tests") }
	setMainURL = func(_ *desktop, url string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.urls = append(h.urls, url)
	}
	// Before the package's functions are put back: what the test started
	// has ended.
	t.Cleanup(h.bg.Wait)
	return h
}

func (h *connectHarness) sent() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.urls...)
}

// The target changed while the old one's check waited: its result neither
// writes the offline state nor sends the window anywhere.
func TestRefreshOfATargetLeftBehindChangesNothing(t *testing.T) {
	old := &core.Backend{Target: core.WSLTarget("Ubuntu")}
	release := make(chan struct{})
	h := newConnectHarness(t, func(_ context.Context, b *core.Backend) (string, error) {
		if b == old {
			<-release
		}
		return "", &core.LinkError{NotRunning: true, Message: "the Termote server is not running here"}
	})
	d := h.desktop
	d.backend = old
	b, seq := d.beginConnect()
	done := make(chan bool, 1)
	go func() { done <- d.refresh(b, seq) }()

	cur := &core.Backend{Target: core.NativeTarget("")}
	d.mu.Lock()
	d.backend, d.offline = cur, core.OfflineInfo{Target: cur.Target.Label}
	d.mu.Unlock()
	d.connect.Begin(cur.Target.ID, false)
	close(release)

	select {
	case reached := <-done:
		if reached {
			t.Fatal("reported reached")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not end")
	}
	if urls := h.sent(); len(urls) != 0 {
		t.Fatalf("navigated: %q", urls)
	}
	if info := d.offlineInfo(); info.Target != cur.Target.Label {
		t.Fatalf("offline state of the old target: %+v", info)
	}
	if c := d.connect.Snapshot(); c.TargetID != core.LocalTarget || c.Step() != core.ConnectWaiting {
		t.Fatalf("connection state of the old target: %+v", c)
	}
}

// A WSL target's probe marks WSL up before the link greets.
func TestCheckRecordsWSLBeforeTheLink(t *testing.T) {
	linked := make(chan struct{})
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) {
		<-linked
		return "2.50.0", nil
	})
	probed := make(chan struct{})
	probeWSL = func(_ context.Context, distro string) error {
		if distro != "Ubuntu" {
			return errors.New("distro")
		}
		close(probed)
		return nil
	}
	d := h.desktop
	d.backend = &core.Backend{Target: core.WSLTarget("Ubuntu")}
	b, seq := d.beginConnect()
	done := make(chan error, 1)
	go func() { done <- d.check(context.Background(), b, seq) }()
	<-probed
	deadline := time.Now().Add(5 * time.Second)
	for d.connect.Snapshot().Step() != core.ConnectWSL {
		if time.Now().After(deadline) {
			t.Fatalf("no WSL step: %+v", d.connect.Snapshot())
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(linked)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if c := d.connect.Snapshot(); c.Step() != core.ConnectLink || c.Version != "2.50.0" {
		t.Fatalf("%+v", c)
	}
	if !d.offlineInfo().Reached {
		t.Fatal("not reached")
	}
}

// The startup lines never carry the target's label or what the CLI wrote
// to stderr.
func TestCheckLogsNoLabelOrStderr(t *testing.T) {
	keepLog(t)
	var buf bytes.Buffer
	log.SetOutput(&buf)
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) {
		return "", &core.LinkError{NotRunning: true, Message: "STDERR-MARK the Termote server is not running here"}
	})
	d := h.desktop
	target := core.WSLTarget("LABEL-MARK")
	d.backend = &core.Backend{Target: target}
	d.connect = core.NewConnectState()
	b, seq := d.beginConnect()
	if err := d.check(context.Background(), b, seq); err == nil {
		t.Fatal("no error")
	}
	out := buf.String()
	if !strings.Contains(out, "startup: step=waiting") || !strings.Contains(out, "startup: step=failed") ||
		!strings.Contains(out, "fail=not_running") {
		t.Fatalf("lines %q", out)
	}
	if strings.Contains(out, "STDERR-MARK") || strings.Contains(out, "LABEL-MARK") {
		t.Fatalf("label or stderr in the log: %q", out)
	}
}

// newReachableBackend is a backend of t whose HTTP requests fail at once
// (its link runs nothing): refresh reads no health from it.
func newReachableBackend(t *testing.T, tg core.Target) *core.Backend {
	t.Helper()
	link := core.NewLinkFunc(func() []string { return nil }, nil)
	return core.NewBackend(tg, link, core.OpenCookieStore(t.TempDir()+"/cookies"))
}

// startingHarness is a connectHarness whose refresh can run its reached
// branch: the version watch, the web mode's read and the menu stay out.
func newStartingHarness(t *testing.T, check func(context.Context, *core.Backend) (string, error)) *connectHarness {
	t.Helper()
	h := newConnectHarness(t, check)
	origDelay, origWeb := startingDelay, readWebMode
	t.Cleanup(func() { startingDelay, readWebMode = origDelay, origWeb })
	startingDelay = 40 * time.Millisecond
	readWebMode = func(*desktop, context.Context, *core.Backend, uint64) {}
	h.watch = core.NewVersionWatch(func(context.Context) (string, error) { return "", errors.New("no server") })
	t.Cleanup(h.bg.Wait)
	return h
}

// waitSent waits until the main window was sent to n URLs.
func (h *connectHarness) waitSent(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		urls := h.sent()
		if len(urls) >= n {
			return urls
		}
		if time.Now().After(deadline) {
			t.Fatalf("sent %q, waiting for %d", urls, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A connection quicker than the delay leaves the window on the PWA.
func TestFastConnectionNeverShowsTheStartupPage(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "2.50.0", nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.refreshShowing()
	deadline := time.Now().Add(5 * time.Second)
	for !h.connect.Snapshot().Over() {
		if time.Now().After(deadline) {
			t.Fatal("not over")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(3 * startingDelay)
	if urls := h.sent(); len(urls) != 0 || h.wins.isStarting() {
		t.Fatalf("sent %q", urls)
	}
}

// A slow connection shows the startup page once, then the PWA once, with
// no wait for the web mode's read.
func TestSlowConnectionShowsTheStartupPageThenThePWA(t *testing.T) {
	release := make(chan struct{})
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		<-release
		return "2.50.0", nil
	})
	webRead := make(chan struct{})
	readWebMode = func(*desktop, context.Context, *core.Backend, uint64) { <-webRead }
	defer close(webRead)
	h.backend = newReachableBackend(t, core.WSLTarget("Ubuntu"))
	h.refreshShowing()
	if urls := h.waitSent(t, 1); urls[0] != startingPath || !h.wins.isStarting() {
		t.Fatalf("sent %q", urls)
	}
	// Its title is the app's own, as on the offline page.
	if _, err := h.wins.setPageTitle(h.mainID(), "Late PWA title"); err != nil || h.wins.title(h.mainID()) != "Termote" {
		t.Fatalf("title %q", h.wins.title(h.mainID()))
	}
	close(release)
	if urls := h.waitSent(t, 2); len(urls) != 2 || urls[1] != "/" || h.wins.isStarting() {
		t.Fatalf("sent %q", urls)
	}
	if c := h.connect.Snapshot(); c.Step() != core.ConnectDone {
		t.Fatalf("%+v", c)
	}
}

// A refresh not started with the startup page's delay (after signing in,
// a version change) never sends the window anywhere once reached.
func TestRefreshWithoutTheStartupPageDoesNotNavigate(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "2.50.0", nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	if !h.refreshNow() {
		t.Fatal("not reached")
	}
	if urls := h.sent(); len(urls) != 0 {
		t.Fatalf("sent %q", urls)
	}
}

// A slow connection that fails goes from the startup page to the offline
// page.
func TestSlowConnectionThatFailsShowsTheOfflinePage(t *testing.T) {
	release := make(chan struct{})
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		<-release
		return "", &core.LinkError{NotRunning: true, Message: "the Termote server is not running here"}
	})
	h.badge = core.NewBadge(func(int) error { return nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.refreshShowing()
	h.waitSent(t, 1)
	close(release)
	if urls := h.waitSent(t, 2); urls[1] != "/desktop/offline" || h.wins.isStarting() || !h.wins.isOffline() {
		t.Fatalf("sent %q", urls)
	}
}

// A deep link that comes while the startup page shows is where the window
// ends; one sent before the delay ran cancels the startup page.
func TestDeepLinkAndTheStartupPage(t *testing.T) {
	release := make(chan struct{})
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		<-release
		return "2.50.0", nil
	})
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.refreshShowing()
	h.waitSent(t, 1)
	link := "/?machine=0123456789abcdef#/s/a/b/c"
	if !h.sendLink(link, h.backend.Target.ID, nil) {
		t.Fatal("not held while the startup page shows")
	}
	close(release)
	if urls := h.waitSent(t, 2); urls[1] != link {
		t.Fatalf("sent %q", urls)
	}

	h.bg.Wait()
	h2 := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		time.Sleep(4 * startingDelay)
		return "2.50.0", nil
	})
	h2.backend = newReachableBackend(t, core.NativeTarget(""))
	h2.refreshShowing()
	if h2.sendLink(link, h2.backend.Target.ID, nil) {
		t.Fatal("held before the startup page showed")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !h2.connect.Snapshot().Over() {
		if time.Now().After(deadline) {
			t.Fatal("not over")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if urls := h2.sent(); len(urls) != 0 {
		t.Fatalf("the startup page showed after the link: %q", urls)
	}
}

// The target changed while the startup page showed: the old target's
// result does not send the window on, and the new connection's delay runs.
func TestTargetChangeWhileTheStartupPageShows(t *testing.T) {
	release := make(chan struct{})
	old := newReachableBackend(t, core.WSLTarget("Ubuntu"))
	h := newStartingHarness(t, func(_ context.Context, b *core.Backend) (string, error) {
		if b == old {
			<-release
		}
		return "2.50.0", nil
	})
	h.backend = old
	h.refreshShowing()
	h.waitSent(t, 1)
	cur := newReachableBackend(t, core.NativeTarget(""))
	h.mu.Lock()
	h.desktop.mu.Lock()
	h.desktop.backend = cur
	h.desktop.mu.Unlock()
	h.mu.Unlock()
	h.sendMain("/", false)
	seq := h.connect.Begin(cur.Target.ID, false)
	close(release)
	time.Sleep(3 * startingDelay)
	if urls := h.sent(); len(urls) != 2 || urls[1] != "/" {
		t.Fatalf("sent %q", urls)
	}
	if !h.connect.Current(seq) || h.wins.isStarting() {
		t.Fatal("the old target's result counted")
	}
}

func TestTakeStartingOnce(t *testing.T) {
	s := newWindowSet()
	if s.takeStarting() {
		t.Fatal("taken while not set")
	}
	s.setStarting(true)
	if !s.isStarting() || !s.takeStarting() || s.takeStarting() || s.isStarting() {
		t.Fatal("taken more than once")
	}
}

// A deep link held by the startup page survives a failed connection: the
// offline page's retry that reaches the target goes there, once.
func TestHeldLinkGoesWithTheRetry(t *testing.T) {
	release := make(chan struct{})
	var up atomic.Bool
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		if up.Load() {
			return "2.50.0", nil
		}
		<-release
		return "", &core.LinkError{NotRunning: true}
	})
	h.badge = core.NewBadge(func(int) error { return nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.refreshShowing()
	h.waitSent(t, 1)
	link := "/?machine=0123456789abcdef#/s/a/b/c"
	h.sendLink(link, h.backend.Target.ID, nil)
	close(release)
	h.waitSent(t, 2)
	h.bg.Wait()
	up.Store(true)
	if got, err := h.retry(retryRequest(http.MethodGet, mainWindow)); err != nil || got != link || h.wins.isOffline() {
		t.Fatalf("retry %q %v", got, err)
	}
	if got, err := h.retry(retryRequest(http.MethodGet, mainWindow)); err != nil || got != "" {
		t.Fatalf("taken twice: %q %v", got, err)
	}
}

// mainWindow is the test desktop's main window, as WindowIDHeader names it.
const mainWindow = "1"

// retryRequest is a request for /desktop/retry from window ("": none).
func retryRequest(method, window string) *http.Request {
	r := httptest.NewRequest(method, "/desktop/retry", nil)
	if window != "" {
		r.Header.Set(core.WindowIDHeader, window)
	}
	return r
}

// takeHeld takes the deep link held for the current target.
func (h *connectHarness) takeHeld() string {
	h.navMu.Lock()
	defer h.navMu.Unlock()
	if b := h.current(); b != nil {
		return h.takeHeldLocked(b.Target.ID)
	}
	return ""
}

// waitOver waits until the current connection ended.
func (h *connectHarness) waitOver(t *testing.T) core.ConnectInfo {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if c := h.connect.Snapshot(); c.Over() {
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("not over: %+v", h.connect.Snapshot())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// The health's backend and status reach the startup page; a version that
// is no version is dropped, the link's own kept.
func TestRefreshRecordsTheHealth(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	readHealth = func(context.Context, *core.Backend) (serverHealth, bool) {
		return serverHealth{Version: "<b>9</b>", Backend: "herdr", Status: "ok"}, true
	}
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.refreshAsync()
	c := h.waitOver(t)
	h.bg.Wait()
	if c.Step() != core.ConnectDone || c.Backend != "herdr" || c.Health != "ok" || c.Version != "" || c.HealthAt.IsZero() {
		t.Fatalf("%+v", c)
	}
	if info, tg := h.connectInfo(); info.Seq != c.Seq || tg.ID != h.backend.Target.ID {
		t.Fatalf("connectInfo %+v %+v", info, tg)
	}
}

// No target: the connection fails at once, and the startup page reads no
// target.
func TestCheckWithoutATarget(t *testing.T) {
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	h.backend = nil
	b, seq := h.beginConnect()
	if b != nil || seq == 0 {
		t.Fatalf("%v %d", b, seq)
	}
	if err := h.check(context.Background(), b, seq); err == nil {
		t.Fatal("no error")
	}
	if c := h.connect.Snapshot(); c.Step() != core.ConnectFailed || c.Fail != core.FailOther {
		t.Fatalf("%+v", c)
	}
	if _, tg := h.connectInfo(); tg.ID != "" {
		t.Fatalf("target %+v", tg)
	}
}

// An error that is no LinkError still tells the offline page why.
func TestCheckKeepsAPlainErrorForTheOfflinePage(t *testing.T) {
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) { return "", errors.New("pipe broke") })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	b, seq := h.beginConnect()
	if err := h.check(context.Background(), b, seq); err == nil {
		t.Fatal("no error")
	}
	if o := h.offlineInfo(); o.Message != "pipe broke" || o.Reached || o.Missing {
		t.Fatalf("%+v", o)
	}
}

// Once the link greeted, only the health's read is left: the startup page
// does not show for it.
func TestStartupPageSkippedOnceTheLinkGreeted(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "2.50.0", nil })
	release := make(chan struct{})
	readHealth = func(context.Context, *core.Backend) (serverHealth, bool) {
		<-release
		return serverHealth{}, false
	}
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.refreshShowing()
	time.Sleep(3 * startingDelay)
	close(release)
	h.waitOver(t)
	h.bg.Wait()
	if urls := h.sent(); len(urls) != 0 || h.wins.isStarting() {
		t.Fatalf("sent %q", urls)
	}
}

// The offline page stays: the startup page never replaces it.
func TestStartupPageSkippedOnTheOfflinePage(t *testing.T) {
	release := make(chan struct{})
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		<-release
		return "2.50.0", nil
	})
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.wins.setOffline(true)
	h.refreshShowing()
	time.Sleep(3 * startingDelay)
	close(release)
	h.waitOver(t)
	h.bg.Wait()
	for _, u := range h.sent() {
		if u == startingPath {
			t.Fatalf("sent %q", h.sent())
		}
	}
}

// A connection that is no longer the current one moves no window from the
// startup page.
func TestOldConnectionsEndMovesNoWindow(t *testing.T) {
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	b, old := h.beginConnect()
	h.wins.setStarting(true)
	h.beginConnect()
	if _, ok := h.connectionEnded(context.Background(), b, old, leaveStartingPage); ok {
		t.Fatal("an old connection's end counted")
	}
	if urls := h.sent(); len(urls) != 0 || !h.wins.isStarting() {
		t.Fatalf("sent %q", urls)
	}
}

// sendMain loads a held deep link instead of "/" when asked, and drops it
// otherwise.
func TestSendMainWithAHeldLink(t *testing.T) {
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	link := "/?machine=0123456789abcdef#/s/a/b/c"
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.wins.setStarting(true)
	if !h.sendLink(link, h.backend.Target.ID, nil) {
		t.Fatal("not held")
	}
	h.sendMain("/", true)
	h.wins.setStarting(true)
	h.sendLink(link, h.backend.Target.ID, nil)
	h.sendMain("/", false)
	if urls := h.sent(); len(urls) != 2 || urls[0] != link || urls[1] != "/" || h.wins.isStarting() || h.takeHeld() != "" {
		t.Fatalf("sent %q", urls)
	}
}

// A health version that is a version replaces the link's, in the menu too.
func TestRefreshTakesTheHealthsVersion(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	readHealth = func(context.Context, *core.Backend) (serverHealth, bool) {
		return serverHealth{Version: "2.51.0", Backend: "tmux", Status: "ok"}, true
	}
	origMain := onMainThread
	t.Cleanup(func() { onMainThread = origMain })
	onMainThread = func(fn func()) { fn() }
	h.versionItem = application.NewMenuItem("")
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	if !h.refreshNow() {
		t.Fatal("not reached")
	}
	if c := h.connect.Snapshot(); c.Version != "2.51.0" || h.version != "2.51.0" || !strings.Contains(h.versionItem.Label(), "2.51.0") {
		t.Fatalf("%+v %q %q", c, h.version, h.versionItem.Label())
	}
}

// A backend on its way reaches the startup page as starting, not as an error.
func TestHealthWord(t *testing.T) {
	for want, h := range map[string]serverHealth{
		"ok":                {Status: "ok"},
		"degraded":          {Status: "degraded"},
		core.HealthStarting: {Status: "degraded", Starting: true},
	} {
		if got := h.word(); got != want {
			t.Errorf("%+v = %q, want %q", h, got, want)
		}
	}
}
