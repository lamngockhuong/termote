package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// addressHarness is a desktop connected to a server with LAN access on, whose
// status answers what lan and err say.
type addressHarness struct {
	*connectHarness
	mu    sync.Mutex
	lan   []string
	err   error
	reads int
	// onRead, when set, runs in each read once it took its answer.
	onRead func(read int)
	// page is the last script the main window's page was given.
	page string
}

const localWeb = "http://127.0.0.1:7680"

func newAddressHarness(t *testing.T, lan ...string) *addressHarness {
	t.Helper()
	a := &addressHarness{lan: lan}
	a.connectHarness = newStartingHarness(t, func(context.Context, *core.Backend) (string, error) { return "2.52.0", nil })
	a.backend = newReachableBackend(t, core.NativeTarget(""))
	a.webItem, a.openWebItem, a.copyWebItem = application.NewMenuItem(""), application.NewMenuItem(""), application.NewMenuItem("")
	origMain, origAsync, origStatus, origScript, origRetry := onMainThread, onMainThreadAsync, readWebStatus, windowScript, webAddressRetry
	t.Cleanup(func() {
		// The reads started end before the package's functions are put back.
		a.bg.Wait()
		onMainThread, onMainThreadAsync, readWebStatus, windowScript, webAddressRetry = origMain, origAsync, origStatus, origScript, origRetry
	})
	webAddressRetry = time.Millisecond
	var main sync.Mutex
	onMainThread = func(fn func()) { main.Lock(); defer main.Unlock(); fn() }
	onMainThreadAsync = onMainThread
	windowScript = func(_ appWindow, script string) { a.set(func() { a.page = script }) }
	readWebMode = func(d *desktop, ctx context.Context, b *core.Backend, seq uint64) { d.refreshWebFor(ctx, b, seq) }
	readWebStatus = func(context.Context, *core.Backend) (core.ServerStatus, error) {
		a.mu.Lock()
		a.reads++
		read, lan, err, on := a.reads, a.lan, a.err, a.onRead
		a.mu.Unlock()
		if on != nil {
			on(read)
		}
		return core.ServerStatus{Running: true, Status: "ok", Web: true, LAN: true, URLs: core.ServerURLs{Local: localWeb, LAN: lan}}, err
	}
	return a
}

func (a *addressHarness) set(change func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	change()
}

func (a *addressHarness) readCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.reads
}

// offers checks the address the copy item and the page name, "" for none.
func (a *addressHarness) offers(t *testing.T, what, want string) {
	t.Helper()
	a.bg.Wait()
	a.mu.Lock()
	page := a.page
	a.mu.Unlock()
	if _, link := a.webLinks(); link != want || a.webShown != want || a.copyWebItem.Enabled() != (want != "") ||
		!strings.Contains(a.copyWebItem.Label(), want) || !strings.Contains(page, "__termoteDesktopWebAddress="+jsString(want)+";") {
		t.Errorf("%s: offers %q, label %q, page %s; want %q", what, link, a.copyWebItem.Label(), page, want)
	}
}

// The server says its computer's addresses changed: the menu and the page
// name the new one, with no new connection, and never one that is gone.
func TestWebAddressFollowsTheNetwork(t *testing.T) {
	a := newAddressHarness(t, "http://192.0.2.10:7680")
	a.refreshNow()
	a.offers(t, "wired", "http://192.0.2.10:7680")
	seq := a.connect.Snapshot().Seq
	a.set(func() { a.lan = []string{"http://198.51.100.7:7680"} })
	a.webAddressesChanged()
	a.offers(t, "Wi-Fi", "http://198.51.100.7:7680")
	a.set(func() { a.lan = nil })
	a.webAddressesChanged()
	a.offers(t, "no network", localWeb)
	if n := a.readCount(); n != 3 || a.connect.Snapshot().Seq != seq {
		t.Errorf("%d reads, connection %d, want 3 and %d", n, a.connect.Snapshot().Seq, seq)
	}
}

// A read that fails offers nothing meanwhile, is tried again, and not for
// ever.
func TestWebAddressReadFails(t *testing.T) {
	a := newAddressHarness(t, "http://192.0.2.10:7680")
	a.refreshNow()
	a.set(func() {
		a.lan, a.err = []string{"http://198.51.100.7:7680"}, errors.New("no answer")
		a.onRead = func(read int) {
			if read == 3 {
				if _, link := a.webLinks(); link != "" {
					t.Errorf("offers %q after a read that failed", link)
				}
				a.set(func() { a.err = nil })
			}
		}
	})
	a.webAddressesChanged()
	a.offers(t, "answered again", "http://198.51.100.7:7680")
	a.set(func() { a.err, a.onRead, a.reads = errors.New("no answer"), nil, 0 })
	a.webAddressesChanged()
	a.offers(t, "never answered", "")
	if n := a.readCount(); n != webAddressTries {
		t.Errorf("%d reads", n)
	}
}

// Changes told while a read runs share one more read, which shows the last.
func TestWebAddressChangesShareARead(t *testing.T) {
	a := newAddressHarness(t, "http://192.0.2.10:7680")
	a.refreshNow()
	wait, release := releaser()
	t.Cleanup(release)
	entered := make(chan struct{}, 1)
	a.set(func() {
		a.reads = 0
		a.onRead = func(read int) {
			if read == 1 {
				entered <- struct{}{}
				<-wait
			}
		}
	})
	a.webAddressesChanged()
	<-entered
	a.set(func() { a.lan = []string{"http://198.51.100.7:7680"} })
	for range 5 {
		a.webAddressesChanged()
	}
	release()
	a.offers(t, "last", "http://198.51.100.7:7680")
	if n := a.readCount(); n != 2 {
		t.Errorf("%d reads, want 2", n)
	}
}

// Nothing is read for a target that is not connected: a connection under way
// reads the addresses itself, one that failed offers none.
func TestWebAddressReadNeedsAConnection(t *testing.T) {
	a := newAddressHarness(t, "http://192.0.2.10:7680")
	check := func(what string) {
		t.Helper()
		a.webAddressesChanged()
		a.bg.Wait()
		if n := a.readCount(); n != 0 {
			t.Errorf("%s: %d reads", what, n)
		}
	}
	check("before one")
	_, seq := a.beginConnect()
	check("under way")
	a.connect.Finish(seq, errors.New("not running"))
	check("failed")
	a.mu.Lock()
	a.backend = nil
	a.mu.Unlock()
	check("no target")
}

// The connection's own read, begun on the old network, ends after the one the
// change asked for: the new address stays.
func TestOlderWebReadKeepsTheNewAddress(t *testing.T) {
	a := newAddressHarness(t, "http://192.0.2.10:7680")
	wait, release := releaser()
	t.Cleanup(release)
	entered := make(chan struct{}, 1)
	a.onRead = func(read int) {
		if read == 1 {
			entered <- struct{}{}
			<-wait
		}
	}
	a.refreshAsync()
	<-entered
	a.set(func() { a.lan = []string{"http://198.51.100.7:7680"} })
	a.webAddressesChanged()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, link := a.webLinks(); link == "http://198.51.100.7:7680" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the change was not read")
		}
		time.Sleep(5 * time.Millisecond)
	}
	release()
	a.offers(t, "after the older read", "http://198.51.100.7:7680")
}

// The feed's event for new addresses is wired, and a change told while the
// feed was not read is caught up with once it is.
func TestWebAddressFromTheFeed(t *testing.T) {
	a := newAddressHarness(t, "http://192.0.2.10:7680")
	a.feed = core.NewFeed(a.proxy, nil, nil)
	a.awake = core.NewAwakeWatcher(func() core.AwakeSettings { return core.AwakeSettings{} }, a.current)
	a.waiting = core.NewWaitingWatcher(a.proxy.Prefs, a.current)
	a.startWebAddresses()
	a.refreshNow()
	a.set(func() { a.lan = []string{"http://198.51.100.7:7680"} })
	a.feed.OnAddresses()
	a.offers(t, "told", "http://198.51.100.7:7680")
	a.set(func() { a.lan = []string{"http://203.0.113.9:7680"} })
	a.feedConnected()
	a.offers(t, "missed", "http://203.0.113.9:7680")
}

// A newer read that failed took the address away: the older one, whatever it
// found, does not bring it back, but the addresses are read again.
func TestWebAddressReadAgainAfterANewerFailed(t *testing.T) {
	for name, older := range map[string]error{"the older failed too": errors.New("no answer"), "the older was answered": nil} {
		t.Run(name, func(t *testing.T) {
			a := newAddressHarness(t, "http://192.0.2.10:7680")
			a.refreshNow()
			wait, release := releaser()
			t.Cleanup(release)
			entered := make(chan struct{}, 1)
			a.set(func() {
				a.reads, a.err = 0, older
				a.onRead = func(read int) {
					if read == 1 {
						entered <- struct{}{}
						<-wait
					}
				}
			})
			a.webAddressesChanged()
			<-entered
			a.set(func() { a.err = errors.New("no answer") })
			a.refreshWeb(context.Background())
			if _, link := a.webLinks(); link != "" {
				t.Errorf("offers %q after a read that failed", link)
			}
			a.set(func() { a.lan, a.err = []string{"http://198.51.100.7:7680"}, nil })
			release()
			a.offers(t, "read again", "http://198.51.100.7:7680")
			if n := a.readCount(); n != 3 {
				t.Errorf("%d reads, want 3", n)
			}
		})
	}
}
