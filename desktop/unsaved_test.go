package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// unsavedDesktop is a test desktop whose questions wait for an answer on
// answers, each told on asked first.
func unsavedDesktop(t *testing.T) (td *testDesktop, asked chan question, answers chan int) {
	t.Helper()
	td = newTestDesktop(t)
	asked, answers = make(chan question, 4), make(chan int, 4)
	old := showQuestion
	t.Cleanup(func() { showQuestion = old })
	showQuestion = func(_ *desktop, _ context.Context, q question) int {
		asked <- q
		return <-answers
	}
	return td, asked, answers
}

func nextQuestion(t *testing.T, asked chan question) question {
	t.Helper()
	select {
	case q := <-asked:
		return q
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was asked")
		return question{}
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

func TestQuitAsksWhileUnsaved(t *testing.T) {
	for name, quit := range map[string]func(*testDesktop){
		"menu":  func(td *testDesktop) { td.quit() },
		"Wails": func(td *testDesktop) { _ = td.shouldQuit() },
		"close": func(td *testDesktop) { td.windowClosing(1) },
	} {
		t.Run(name, func(t *testing.T) {
			td, asked, answers := unsavedDesktop(t)
			if err := td.setUnsaved(1, true); err != nil {
				t.Fatal(err)
			}
			quit(td)
			q := nextQuestion(t, asked)
			if q.title != "Quit without saving?" || q.buttons[0] != "Quit Anyway" || q.def != 1 || q.cancel != 1 {
				t.Fatalf("asked %+v", q)
			}
			// Asked once, however often the user quits meanwhile.
			quit(td)
			if td.shouldQuit() || td.quitting.Load() || td.quits.Load() != 0 || td.wins.mainWindow() == nil || len(asked) != 0 {
				t.Fatal("the quit went on before the answer")
			}
			answers <- 1
			eventually(t, "the question stayed open", func() bool { return !td.askingUnsaved.Load() })
			if td.quits.Load() != 0 || td.quitting.Load() {
				t.Fatal("quit after Cancel")
			}
			quit(td)
			nextQuestion(t, asked)
			answers <- 0
			eventually(t, "no quit after Yes", func() bool { return td.quits.Load() == 1 })
			// Wails asks again on the way out: not held a second time.
			if !td.shouldQuit() || td.windowClosing(1) || len(asked) != 0 {
				t.Fatal("the quit was held after Yes")
			}
		})
	}
}

func TestQuitDoesNotAsk(t *testing.T) {
	for name, setup := range map[string]func(*testDesktop){
		"saved":        func(td *testDesktop) { _ = td.setUnsaved(1, false) },
		"session ends": func(td *testDesktop) { td.sessionEnding.Store(true) },
		"offline page": func(td *testDesktop) { td.wins.setOffline(true) },
		"startup page": func(td *testDesktop) { td.wins.setStarting(true) },
		"new page":     func(td *testDesktop) { td.wins.dropUnsaved(1) },
	} {
		td, asked, _ := unsavedDesktop(t)
		_ = td.setUnsaved(1, true)
		setup(td)
		if !td.shouldQuit() || len(asked) != 0 {
			t.Errorf("%s: the quit was held", name)
		}
	}
	// An update's restart was asked about before.
	td, asked, _ := unsavedDesktop(t)
	_ = td.setUnsaved(1, true)
	td.backend = nil
	td.quitForUpdate()
	if td.quits.Load() != 1 || len(asked) != 0 {
		t.Error("the update's quit was held")
	}
}

// A main window that hides keeps its page: nothing is lost, nothing asked.
func TestHideDoesNotAsk(t *testing.T) {
	td, asked, _ := unsavedDesktop(t)
	td.background(t)
	_ = td.setUnsaved(1, true)
	if !td.windowClosing(1) || !td.wins.isMainHidden() || len(asked) != 0 {
		t.Fatal("hiding the main window asked")
	}
}

func TestCloseWindowAsksWhileUnsaved(t *testing.T) {
	td, asked, answers := unsavedDesktop(t)
	for range 2 {
		if err := td.openWindow("/", false); err != nil {
			t.Fatal(err)
		}
	}
	_ = td.setUnsaved(2, true)
	if td.windowClosing(3) {
		t.Fatal("a window without changes was held")
	}
	if !td.windowClosing(2) {
		t.Fatal("the window closed before the answer")
	}
	if q := nextQuestion(t, asked); q.title != "Close without saving?" {
		t.Fatalf("asked %+v", q)
	}
	answers <- 0
	eventually(t, "the window did not close", func() bool { return !td.wins.isSecondary(2) })
	if td.quits.Load() != 0 {
		t.Fatal("the app quit with the window")
	}
}

// Windows Go closes itself (another target, the offline page) ask nothing.
func TestCloseWindowsDoesNotAsk(t *testing.T) {
	td, asked, _ := unsavedDesktop(t)
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	_ = td.setUnsaved(2, true)
	td.closeWindows()
	if td.wins.isSecondary(2) || len(asked) != 0 {
		t.Fatal("the window was held")
	}
}

func TestRestartAsksWhileUnsaved(t *testing.T) {
	td, asked, answers := unsavedDesktop(t)
	if !td.allowRestart() || len(asked) != 0 {
		t.Fatal("asked without changes")
	}
	_ = td.setUnsaved(1, true)
	for press, want := range map[int]bool{0: true, 1: false, -1: false} {
		answers <- press
		if td.allowRestart() != want {
			t.Errorf("button %d: allowed is not %v", press, want)
		}
		if q := nextQuestion(t, asked); q.title != "Restart without saving?" {
			t.Errorf("asked %+v", q)
		}
	}
}

func TestSetUnsavedOfNoWindow(t *testing.T) {
	td := newTestDesktop(t)
	if err := td.setUnsaved(9, true); !errors.Is(err, core.ErrNotAWindow) {
		t.Fatalf("got %v", err)
	}
}

// shownBadge is the count keptHarness's badge shows.
var shownBadge atomic.Int64

// keptHarness is a main window (1) and two Go opened (2, 3) on a target
// that is not reached until up.
func keptHarness(t *testing.T) (h *connectHarness, two, three *fakeWindow, up *atomic.Bool) {
	t.Helper()
	up = new(atomic.Bool)
	h = newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		if up.Load() {
			return "2.54.0", nil
		}
		return "", &core.LinkError{NotRunning: true}
	})
	h.badge = core.NewBadge(func(n int) error { shownBadge.Store(int64(n)); return nil })
	h.backend = newReachableBackend(t, core.NativeTarget(""))
	h.wins.setMain(&fakeWindow{id: 1})
	two, three = &fakeWindow{id: 2}, &fakeWindow{id: 3}
	for _, w := range []*fakeWindow{two, three} {
		w.onClose = func() { h.wins.closed(w.id) }
		epoch, err := h.wins.reserve()
		if err != nil || !h.wins.add(epoch, w) {
			t.Fatal("not added", err)
		}
		h.wins.lastOpen = time.Time{}
	}
	return h, two, three, up
}

// A server that cannot be reached leaves a page with unsaved changes as it
// is; the offline page shows once they are gone.
func TestUnreachedKeepsUnsavedPage(t *testing.T) {
	for name, end := range map[string]func(*connectHarness){
		"discarded": func(h *connectHarness) { _ = h.setUnsaved(1, false) },
		"new page":  func(h *connectHarness) { h.pageReplaced(1) },
	} {
		t.Run(name, func(t *testing.T) {
			h, two, three, _ := keptHarness(t)
			_ = h.setUnsaved(1, true)
			_, _ = h.wins.setPageTitle(1, "work")
			if h.refreshNow() || h.wins.isOffline() || len(h.sent()) != 0 {
				t.Fatalf("offline %v, sent %q", h.wins.isOffline(), h.sent())
			}
			if two.closes.Load() != 1 || three.closes.Load() != 1 || h.wins.title(1) == h.wins.title(0) {
				t.Fatalf("closed %d %d, title %q", two.closes.Load(), three.closes.Load(), h.wins.title(1))
			}
			// Still asked about as the app quits.
			if !h.wins.anyUnsaved() {
				t.Fatal("the changes were forgotten")
			}
			end(h)
			h.bg.Wait()
			if urls := h.sent(); !h.wins.isOffline() || len(urls) != 1 || urls[0] != "/desktop/offline" {
				t.Fatalf("offline %v, sent %q", h.wins.isOffline(), urls)
			}
		})
	}
}

// A window Go opened stays too, alone, and closes once its changes are gone.
func TestUnreachedKeepsUnsavedWindow(t *testing.T) {
	h, two, three, _ := keptHarness(t)
	_ = h.setUnsaved(2, true)
	h.refreshNow()
	if !h.wins.isOffline() || two.closes.Load() != 0 || three.closes.Load() != 1 || !h.wins.isUnsaved(2) {
		t.Fatalf("offline %v, closed %d %d", h.wins.isOffline(), two.closes.Load(), three.closes.Load())
	}
	_ = h.setUnsaved(2, false)
	h.bg.Wait()
	if two.closes.Load() != 1 {
		t.Fatal("the window stayed open")
	}
}

// Once the target is back the kept page goes on by itself: no navigation,
// then or as its changes are saved.
func TestKeptPageGoesOnOnceReached(t *testing.T) {
	h, _, _, up := keptHarness(t)
	_ = h.setUnsaved(1, true)
	h.refreshNow()
	up.Store(true)
	h.backOnline()
	if !h.offlineInfo().Reached || h.wins.isKept() {
		t.Fatal("the target was not tried again")
	}
	_ = h.setUnsaved(1, false)
	h.bg.Wait()
	if len(h.sent()) != 0 || h.wins.isOffline() {
		t.Fatalf("sent %q", h.sent())
	}
}

// A kept page posts its badge count and hidden workspaces only when they
// change, so both stay; the offline page has neither.
func TestUnreachedKeepsWhatTheKeptPageTold(t *testing.T) {
	for _, kept := range []bool{true, false} {
		h, _, _, _ := keptHarness(t)
		r := httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"hidden":[]}`))
		r.Header.Set(core.TokenHeader, h.proxy.Token())
		h.proxy.Middleware(http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), r)
		_ = h.badge.Set(3)
		_ = h.setUnsaved(1, kept)
		h.bg.Wait()
		h.refreshNow()
		want := int64(0)
		if kept {
			want = 3
			// The count is cleared in the background.
			time.Sleep(50 * time.Millisecond)
		}
		for i := 0; i < 200 && shownBadge.Load() != want; i++ {
			time.Sleep(5 * time.Millisecond)
		}
		if shownBadge.Load() != want || h.proxy.Prefs.HiddenKnown() != kept {
			t.Fatalf("kept %v: badge %d, hidden known %v", kept, shownBadge.Load(), h.proxy.Prefs.HiddenKnown())
		}
	}
}

// The main window leaves the offline page when the changes of the window
// kept beside it are gone and the target is back.
func TestOfflineMainLeavesAsKeptWindowIsDone(t *testing.T) {
	h, _, _, up := keptHarness(t)
	_ = h.setUnsaved(2, true)
	h.refreshNow()
	up.Store(true)
	_ = h.setUnsaved(2, false)
	h.bg.Wait()
	if urls := h.sent(); len(urls) != 2 || urls[1] != "/" || h.wins.isOffline() {
		t.Fatalf("sent %q, offline %v", urls, h.wins.isOffline())
	}
}

// reloadable is a window reloadWindow takes.
type reloadable struct {
	application.Window
	id uint
}

func (w reloadable) ID() uint { return w.id }

// stubLeaving records the page let go and the reloads, in order.
func stubLeaving(t *testing.T) chan string {
	t.Helper()
	did := make(chan string, 8)
	origGo, origMain, origPage := letPageGo, reloadMain, reloadPage
	t.Cleanup(func() { letPageGo, reloadMain, reloadPage = origGo, origMain, origPage })
	letPageGo = func(_ *desktop, id uint) { did <- fmt.Sprint("let go ", id) }
	reloadMain = func(*desktop) { did <- "main" }
	reloadPage = func(w application.Window) { did <- fmt.Sprint("window ", w.ID()) }
	return did
}

func TestReloadAsksWhileUnsaved(t *testing.T) {
	for id, want := range map[uint]string{1: "main", 2: "window 2"} {
		td, asked, answers := unsavedDesktop(t)
		did := stubLeaving(t)
		if err := td.openWindow("/", false); err != nil {
			t.Fatal(err)
		}
		// The other window's changes stay: nothing is asked.
		_ = td.setUnsaved(3-id, true)
		td.reloadWindow(reloadable{id: id})
		if got := recv(t, did, "reload"); got != want || len(asked) != 0 {
			t.Fatalf("window %d: %q, asked %d", id, got, len(asked))
		}
		_ = td.setUnsaved(id, true)
		td.reloadWindow(reloadable{id: id})
		if q := nextQuestion(t, asked); q.title != "Reload without saving?" || q.buttons[0] != "Reload Anyway" || q.def != 1 {
			t.Fatalf("asked %+v", q)
		}
		answers <- 1
		eventually(t, "the question stayed open", func() bool { return !td.askingUnsaved.Load() })
		none(t, did, "reloaded after Cancel")
		if !td.wins.isUnsaved(id) {
			t.Fatal("the changes were forgotten after Cancel")
		}
		td.reloadWindow(reloadable{id: id})
		nextQuestion(t, asked)
		answers <- 0
		if a, b := recv(t, did, "page let go"), recv(t, did, "reload"); a != fmt.Sprint("let go ", id) || b != want {
			t.Fatalf("did %q, %q", a, b)
		}
		if td.wins.isUnsaved(id) || !td.wins.isUnsaved(3-id) {
			t.Fatal("the wrong window's changes were forgotten")
		}
	}
}

func TestChooseTargetAsksWhileUnsaved(t *testing.T) {
	h := newLinkHarness(t)
	ubuntu := h.d.targets[1]
	// The one open already: nothing to do.
	_ = h.d.setUnsaved(1, true)
	h.d.chooseTarget(h.d.targets[0])
	none(t, h.switched, "switched")
	h.answer <- 1
	h.d.chooseTarget(ubuntu)
	if q := recv(t, h.asked, "question"); q.title != "Switch without saving?" || q.buttons[0] != "Switch Anyway" {
		t.Fatalf("asked %+v", q)
	}
	none(t, h.switched, "switched after Cancel")
	h.answer <- 0
	h.d.chooseTarget(ubuntu)
	recv(t, h.asked, "question")
	if got := recv(t, h.switched, "switch"); got != ubuntu.ID {
		t.Fatalf("switched to %q", got)
	}
	_ = h.d.setUnsaved(1, false)
	h.d.chooseTarget(h.d.targets[0])
	recv(t, h.switched, "switch")
	none(t, h.asked, "asked without changes")
}

// A link to another target asks once, and says that the changes are lost;
// changes made while it asked are asked about on their own.
func TestLinkToOtherTargetTellsOfUnsaved(t *testing.T) {
	link := core.DeepLink{Target: "wsl:Ubuntu", Group: "work", Tab: "1", Pane: "%4"}
	const lost = "They will be lost."
	h := newLinkHarness(t)
	_ = h.d.setUnsaved(1, true)
	h.d.receiveLink(link, false)
	if q := recv(t, h.asked, "question"); !strings.Contains(q.message, lost) {
		t.Fatalf("asked %+v", q)
	}
	h.answer <- 0
	recv(t, h.switched, "switch")
	recv(t, h.opened, "navigation")
	none(t, h.asked, "asked twice")

	h = newLinkHarness(t)
	h.d.receiveLink(link, false)
	if q := recv(t, h.asked, "question"); strings.Contains(q.message, lost) {
		t.Fatalf("asked %+v", q)
	}
	_ = h.d.setUnsaved(1, true)
	h.answer <- 0
	if q := recv(t, h.asked, "second question"); q.title != "Switch without saving?" {
		t.Fatalf("asked %+v", q)
	}
	// A newer link that comes now has its own turn, and the old answer is
	// dropped.
	h.d.receiveLink(core.DeepLink{Group: "new", Tab: "1"}, false)
	none(t, h.opened, "opened during the question")
	h.answer <- 0
	if got := recv(t, h.opened, "the newer link"); !strings.HasPrefix(got, "assign /#/s/new/1") {
		t.Fatal(got)
	}
	none(t, h.switched, "switched for the older link")

	h = newLinkHarness(t)
	h.d.receiveLink(link, false)
	recv(t, h.asked, "question")
	_ = h.d.setUnsaved(1, true)
	h.answer <- 0
	recv(t, h.asked, "second question")
	h.answer <- 1
	none(t, h.switched, "switched after Cancel")
	none(t, h.opened, "opened after Cancel")
}
