package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// onBeginLog runs fn on the first "startup:" line logged, which
// ConnectState.Begin writes while it numbers a connection.
type onBeginLog struct {
	once sync.Once
	fn   func()
}

func (w *onBeginLog) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "startup:") {
		w.once.Do(w.fn)
	}
	return len(p), nil
}

// A target change cannot come between reading the target and numbering
// its connection: the connection begun is the target's that is current.
func TestBeginConnectNumbersTheTargetItRead(t *testing.T) {
	keepLog(t)
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	a := newReachableBackend(t, core.NativeTarget(""))
	other := newReachableBackend(t, core.WSLTarget("Ubuntu"))
	h.backend = a
	var changed bool
	log.SetOutput(&onBeginLog{fn: func() {
		// What setTarget does, at the worst moment it could.
		if h.desktop.mu.TryLock() {
			h.backend = other
			h.desktop.mu.Unlock()
			changed = true
		}
	}})
	b, seq := h.beginConnect()
	if changed || b != h.current() || !h.connect.Current(seq) || h.connect.Snapshot().TargetID != b.Target.ID {
		t.Fatalf("connection %d of %q, target now %q", seq, b.Target.ID, h.current().Target.ID)
	}
}

// A retry left behind by a target change does not take the new target's
// deep link: once the new target is reached, the window goes there.
func TestStaleRetryLeavesTheNewTargetsLink(t *testing.T) {
	wait, release := releaser()
	entered := make(chan struct{}, 1)
	a := newReachableBackend(t, core.NativeTarget(""))
	h := newStartingHarness(t, func(_ context.Context, b *core.Backend) (string, error) {
		if b == a {
			entered <- struct{}{}
			<-wait
		}
		return "2.50.0", nil
	})
	h.backend = a
	type result struct {
		to  string
		err error
	}
	done := make(chan result, 1)
	var retried sync.WaitGroup
	retried.Add(1)
	go func() {
		defer retried.Done()
		to, err := h.retry(retryRequest(http.MethodGet, mainWindow))
		done <- result{to, err}
	}()
	// Before the package's functions are put back, when a check fails
	// first: the retry ends.
	t.Cleanup(func() {
		release()
		retried.Wait()
	})
	<-entered
	// The user switches to another target, whose startup page holds a link.
	other := newReachableBackend(t, core.WSLTarget("Ubuntu"))
	h.desktop.mu.Lock()
	h.backend = other
	h.desktop.mu.Unlock()
	h.beginConnect()
	h.wins.setStarting(true)
	link := "/?machine=0123456789abcdef#/s/a/b/c"
	if !h.sendLink(link, other.Target.ID, nil) {
		t.Fatal("not held")
	}
	release()
	if r := <-done; r.err == nil || r.to != "" {
		t.Fatalf("stale retry: %q %v", r.to, r.err)
	}
	if got := h.takeHeld(); got != link {
		t.Fatalf("held %q", got)
	}
}

// A deep link resolved for a target that is no longer the current one is
// neither held nor loaded.
func TestDeepLinkOfAnotherTargetIsDropped(t *testing.T) {
	keepLog(t)
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	h.backend = newReachableBackend(t, core.WSLTarget("Ubuntu"))
	h.wins.setStarting(true)
	link := "/?machine=0123456789abcdef#/s/a/b/c"
	if !h.sendLink(link, core.NativeTarget("").ID, nil) {
		t.Fatal("the window may go to another target's link")
	}
	if got := h.takeHeld(); got != "" {
		t.Fatalf("held %q", got)
	}
	h.navMu.Lock()
	got := h.takeHeldLocked(core.NativeTarget("").ID)
	h.navMu.Unlock()
	if got != "" || len(h.sent()) != 0 {
		t.Fatalf("held %q, sent %q", got, h.sent())
	}
}

// slowStartup is a startup page shown for a connection that waits for
// release, then reaches the target.
func slowStartup(t *testing.T) (*connectHarness, func()) {
	t.Helper()
	ch := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(ch) }) }
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		<-ch
		return "2.50.0", nil
	})
	// Before the harness waits for the refresh, when the test failed first.
	t.Cleanup(release)
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.refreshShowing()
	if urls := h.waitSent(t, 1); urls[0] != startingPath {
		t.Fatalf("sent %q", urls)
	}
	return h, release
}

// waitNotStarting waits until the startup page's state was dropped.
func (h *connectHarness) waitNotStarting(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.wins.isStarting() {
		if time.Now().After(deadline) {
			t.Fatal("still on the startup page")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A page that replaces the startup page (a notification's pane, the crashed
// page, a link a window Go opened hands over) stays once the target is
// reached: the window is not sent on to "/".
func TestPagesThatReplaceTheStartupPageStay(t *testing.T) {
	for name, replace := range map[string]func(*connectHarness){
		"notification": func(h *connectHarness) { h.open("/#/s/a/b/c") },
		"crashed":      func(h *connectHarness) { crashMain(h.desktop) },
		"window": func(h *connectHarness) {
			if err := h.openWindow("/#/s/a", false); err != nil {
				t.Fatal(err)
			}
			if err := h.openInMain(2, "/#/s/a/b/c"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, release := slowStartup(t)
			replace(h)
			h.waitNotStarting(t)
			release()
			h.waitOver(t)
			h.bg.Wait()
			if urls := h.sent(); len(urls) != 1 {
				t.Fatalf("sent %q", urls)
			}
		})
	}
}

// Only a GET from the main window, whose answer loads the page, takes the
// deep link held: a HEAD, another window or none leave it.
func TestRetryTakesTheHeldLinkOnlyForTheMainWindowsGet(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "2.50.0", nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	link := "/?machine=0123456789abcdef#/s/a/b/c"
	h.wins.setStarting(true)
	h.sendLink(link, h.backend.Target.ID, nil)
	// The connection failed: the offline page shows, the link waits.
	h.wins.setStarting(false)
	for _, r := range []*http.Request{
		retryRequest(http.MethodHead, mainWindow),
		retryRequest(http.MethodGet, "7"),
		retryRequest(http.MethodGet, ""),
	} {
		if got, err := h.retry(r); err != nil || got != "" {
			t.Fatalf("%s from %q: %q %v", r.Method, r.Header.Get(core.WindowIDHeader), got, err)
		}
	}
	if got, err := h.retry(retryRequest(http.MethodGet, mainWindow)); err != nil || got != link {
		t.Fatalf("main window's GET: %q %v", got, err)
	}
	if urls := h.sent(); len(urls) != 0 {
		t.Fatalf("sent %q", urls)
	}
}

// A check left behind by a newer connection does not overwrite what the
// newer one found for the offline page.
func TestOlderCheckKeepsTheNewerOfflineWord(t *testing.T) {
	wait, release := releaser()
	entered := make(chan struct{}, 1)
	var calls atomic.Int32
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		if calls.Add(1) == 1 {
			entered <- struct{}{}
			<-wait
			return "", &core.LinkError{NotRunning: true}
		}
		return "2.50.0", nil
	})
	h.badge = core.NewBadge(func(int) error { return nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	// Before the harness waits for the blocked refresh, when a check fails first.
	t.Cleanup(release)
	h.refreshAsync()
	<-entered
	if !h.refreshNow() || !h.offlineInfo().Reached {
		t.Fatalf("newer: %+v", h.offlineInfo())
	}
	release()
	h.bg.Wait()
	if o := h.offlineInfo(); !o.Reached || o.Message != "" || h.wins.isOffline() || len(h.sent()) != 0 {
		t.Fatalf("%+v offline %v sent %q", o, h.wins.isOffline(), h.sent())
	}
}

// A connection that could not reach the target and that a newer one
// replaces while it shows the offline page does not leave the window
// offline after the newer one reached the target.
func TestFailureDoesNotOutliveANewerSuccess(t *testing.T) {
	var calls atomic.Int32
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		if calls.Add(1) == 1 {
			return "", &core.LinkError{NotRunning: true}
		}
		return "2.50.0", nil
	})
	h.badge = core.NewBadge(func(int) error { return nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	newer := make(chan struct{}, 1)
	readWebMode = func(*desktop, context.Context, *core.Backend, uint64) { newer <- struct{}{} }
	var once sync.Once
	// setWebLinks, among the failure's effects, is where the newer
	// connection begins and, unless the failure holds it off, ends.
	onMainThreadAsync = func(fn func()) {
		once.Do(func() {
			h.refreshAsync()
			select {
			case <-newer:
			case <-time.After(300 * time.Millisecond):
			}
		})
		fn()
	}
	h.refreshNow()
	h.bg.Wait()
	if h.wins.isOffline() || !h.offlineInfo().Reached {
		t.Fatalf("offline %v %+v, sent %q", h.wins.isOffline(), h.offlineInfo(), h.sent())
	}
}

// A connection that reached the target but that a newer one replaced while
// it read the health does not clear the newer one's offline page.
func TestOlderSuccessKeepsTheNewerOfflinePage(t *testing.T) {
	wait, release := releaser()
	entered := make(chan struct{}, 1)
	var calls atomic.Int32
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		if calls.Add(1) == 1 {
			return "2.50.0", nil
		}
		return "", &core.LinkError{NotRunning: true}
	})
	h.badge = core.NewBadge(func(int) error { return nil })
	var reads atomic.Int32
	readHealth = func(context.Context, *core.Backend) (serverHealth, bool) {
		if reads.Add(1) == 1 {
			entered <- struct{}{}
			<-wait
		}
		return serverHealth{}, false
	}
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	// Before the harness waits for the blocked refresh, when a check fails first.
	t.Cleanup(release)
	h.refreshAsync()
	<-entered
	if h.refreshNow() || !h.wins.isOffline() {
		t.Fatal("newer: not offline")
	}
	release()
	h.bg.Wait()
	if !h.wins.isOffline() || h.offlineInfo().Reached {
		t.Fatalf("offline %v %+v", h.wins.isOffline(), h.offlineInfo())
	}
}

// The event feed reached the target again: the window leaves the offline
// page for the deep link held, once.
func TestBackOnlineGoesToTheHeldLink(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "2.50.0", nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	link := "/?machine=0123456789abcdef#/s/a/b/c"
	h.wins.setStarting(true)
	h.sendLink(link, h.backend.Target.ID, nil)
	h.wins.setStarting(false)
	h.wins.setOffline(true)
	h.backOnline()
	h.backOnline()
	if urls := h.sent(); len(urls) != 1 || urls[0] != link || h.wins.isOffline() {
		t.Fatalf("sent %q", urls)
	}
}

// A deep link and a target change do not cross: the link goes in the same
// hold that checked its target, so the new target's start, sent under that
// hold too, comes after it and the link never shows on the new target.
func TestDeepLinkAndATargetChangeDoNotCross(t *testing.T) {
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	a := newReachableBackend(t, core.NativeTarget(""))
	h.backend = a
	link := "/?machine=0123456789abcdef#/s/a/b/c"
	switched := make(chan struct{})
	sent := h.sendLink(link, a.Target.ID, func() {
		// The user picks another target right as the link goes.
		go func() {
			h.desktop.mu.Lock()
			h.backend = newReachableBackend(t, core.WSLTarget("Ubuntu"))
			h.desktop.mu.Unlock()
			h.sendMain("/", false)
			close(switched)
		}()
		select {
		case <-switched:
		case <-time.After(300 * time.Millisecond):
		}
		setMainURL(h.desktop, link)
	})
	<-switched
	if urls := h.sent(); sent || len(urls) != 2 || urls[len(urls)-1] != "/" {
		t.Fatalf("held %v, sent %q", sent, urls)
	}
}

// A retry that is not the main window's GET (a HEAD, another window's)
// while the startup page still shows: the connection, as any that reached
// the target, sends the main window on itself, to the deep link held, and
// the retry's answer carries none. The link is delivered once, by Go.
func TestRetryNotFromTheMainWindowWhileTheStartupPageShows(t *testing.T) {
	for _, r := range []*http.Request{retryRequest(http.MethodHead, mainWindow), retryRequest(http.MethodGet, "7")} {
		h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "2.50.0", nil })
		h.backend = newReachableBackend(t, core.NativeTarget(""))
		link := "/?machine=0123456789abcdef#/s/a/b/c"
		h.wins.setStarting(true)
		h.sendLink(link, h.backend.Target.ID, nil)
		got, err := h.retry(r)
		if err != nil || got != "" {
			t.Fatalf("%s from %q: %q %v", r.Method, r.Header.Get(core.WindowIDHeader), got, err)
		}
		if urls := h.sent(); len(urls) != 1 || urls[0] != link || h.wins.isStarting() || h.takeHeld() != "" {
			t.Fatalf("%s: sent %q", r.Method, urls)
		}
		// The retry's web mode read ends before the next harness replaces
		// the package's functions.
		h.bg.Wait()
	}
}

// Two connections that both reached the target: the older one's version
// never replaces the newer one's in the menu.
func TestOlderVersionDoesNotReplaceANewerOneInTheMenu(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	var reads atomic.Int32
	readHealth = func(context.Context, *core.Backend) (serverHealth, bool) {
		if reads.Add(1) == 1 {
			return serverHealth{Version: "2.50.0"}, true
		}
		return serverHealth{Version: "2.60.0"}, true
	}
	var mu sync.Mutex
	var labels []string
	newer := make(chan struct{}, 1)
	var first atomic.Bool
	orig := setVersionLabel
	t.Cleanup(func() { setVersionLabel = orig })
	setVersionLabel = func(_ *desktop, v string) {
		if first.CompareAndSwap(false, true) {
			// The newer connection begins and, unless this one holds it
			// off, ends before this label shows.
			h.refreshAsync()
			select {
			case <-newer:
			case <-time.After(300 * time.Millisecond):
			}
		} else {
			defer func() { newer <- struct{}{} }()
		}
		mu.Lock()
		labels = append(labels, v)
		mu.Unlock()
	}
	h.refreshNow()
	h.bg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if len(labels) != 2 || labels[1] != "2.60.0" || h.version != "2.60.0" {
		t.Fatalf("labels %q, version %q", labels, h.version)
	}
}

// A connection's web mode read that ends after a newer connection failed
// does not put the target's web addresses back in the menu.
func TestOlderWebReadDoesNotOutliveANewerFailure(t *testing.T) {
	var calls atomic.Int32
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		if calls.Add(1) == 1 {
			return "2.50.0", nil
		}
		return "", &core.LinkError{NotRunning: true}
	})
	h.badge = core.NewBadge(func(int) error { return nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.webItem = application.NewMenuItem("")
	origMain := onMainThread
	t.Cleanup(func() { onMainThread = origMain })
	onMainThread = func(fn func()) { fn() }
	readWebMode = func(d *desktop, ctx context.Context, b *core.Backend, seq uint64) { d.refreshWebFor(ctx, b, seq) }
	wait, release := releaser()
	// Before the harness waits for the blocked refresh, when a check fails first.
	t.Cleanup(release)
	entered := make(chan struct{}, 1)
	var webReads atomic.Int32
	origStatus := readWebStatus
	t.Cleanup(func() { readWebStatus = origStatus })
	readWebStatus = func(context.Context, *core.Backend) (core.ServerStatus, error) {
		if webReads.Add(1) == 1 {
			entered <- struct{}{}
			<-wait
		}
		return core.ServerStatus{Running: true, Status: "ok", Web: true, URLs: core.ServerURLs{Local: "http://127.0.0.1:7680"}}, nil
	}
	h.refreshAsync()
	<-entered
	if h.refreshNow() || !h.wins.isOffline() {
		t.Fatal("newer: not offline")
	}
	release()
	h.bg.Wait()
	if open, copyLink := h.webLinks(); open != "" || copyLink != "" || h.webItem.Checked() {
		t.Fatalf("web links %q %q checked %v", open, copyLink, h.webItem.Checked())
	}
}

// releaser is a channel a test's stand-in blocks on and the function that
// closes it, which may run more than once: the test's own release and its
// cleanup.
func releaser() (chan struct{}, func()) {
	ch := make(chan struct{})
	var once sync.Once
	return ch, func() { once.Do(func() { close(ch) }) }
}

// A target change while a connection that reached the old target waits for
// the menu to show its version: the version watch stays the new target's,
// so the old target's version is never compared with the new one's.
func TestVersionWatchStaysTheNewTargets(t *testing.T) {
	h := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "", nil })
	h.watch = core.NewVersionWatch(func(context.Context) (string, error) { return "", errors.New("no server") })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	readHealth = func(context.Context, *core.Backend) (serverHealth, bool) {
		return serverHealth{Version: "2.50.0"}, true
	}
	orig := setVersionLabel
	t.Cleanup(func() { setVersionLabel = orig })
	setVersionLabel = func(*desktop, string) {
		// The menu waits for the main thread; the user picks another
		// target meanwhile.
		h.useBackend(newReachableBackend(t, core.WSLTarget("Ubuntu")), false)
	}
	h.refreshNow()
	if v := h.watch.Known(); v != "" {
		t.Fatalf("the new target's watch knows %q", v)
	}
}
