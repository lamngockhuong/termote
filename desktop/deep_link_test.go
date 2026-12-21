package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// linkHarness is a test desktop that runs, on target local with a WSL
// distro beside it, whose page loads and dialogs are recorded.
type linkHarness struct {
	d *desktop
	// opened gets each link the page was sent to (assigned or loaded).
	opened chan string
	// asked gets each dialog's question; answer is pressed for it.
	asked  chan question
	answer chan int
	// switched gets each target switched to.
	switched chan string
	steps    chan toggleStep
}

func newLinkHarness(t *testing.T) *linkHarness {
	t.Helper()
	td := newTestDesktop(t)
	d := td.desktop
	local, ubuntu := core.NativeTarget(""), core.WSLTarget("Ubuntu")
	d.targets = []core.Target{local, ubuntu}
	d.backend = &core.Backend{Target: local}
	d.started.Store(true)
	h := &linkHarness{d: d, opened: make(chan string, 8), asked: make(chan question, 8), answer: make(chan int, 8),
		switched: make(chan string, 8), steps: make(chan toggleStep, 8)}
	origOpen, origNav, origQ, origSwitch, origStep := openLinkInPage, navigateMain, showQuestion, switchTarget, mainStep
	t.Cleanup(func() {
		openLinkInPage, navigateMain, showQuestion, switchTarget, mainStep = origOpen, origNav, origQ, origSwitch, origStep
	})
	openLinkInPage = func(_ *desktop, _, link string) { h.opened <- "assign " + link }
	navigateMain = func(_ *desktop, _, link string) { h.opened <- "load " + link }
	showQuestion = func(_ *desktop, _ context.Context, q question) int {
		h.asked <- q
		return <-h.answer
	}
	switchTarget = func(d *desktop, t core.Target) {
		d.mu.Lock()
		d.backend = &core.Backend{Target: t}
		d.mu.Unlock()
		h.switched <- t.ID
	}
	mainStep = func(_ *desktop, s toggleStep) { h.steps <- s }
	return h
}

func recv[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatalf("no %s", what)
	}
	var zero T
	return zero
}

func none[T any](t *testing.T, ch <-chan T, what string) {
	t.Helper()
	select {
	case v := <-ch:
		t.Fatalf("%s: %v", what, v)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestLinkBox(t *testing.T) {
	now := time.Unix(1000, 0)
	b := &linkBox{now: func() time.Time { return now }}
	if _, _, ok := b.take(); ok {
		t.Fatal("an empty box gave a link")
	}
	a, c := core.DeepLink{Group: "g", Tab: "a"}, core.DeepLink{Group: "g", Tab: "c"}
	b.put(a)
	b.put(c)
	l, seq, ok := b.take()
	if !ok || l != c {
		t.Fatalf("the newest did not win: %+v", l)
	}
	if _, _, ok := b.take(); ok {
		t.Fatal("taken twice")
	}
	// While a dialog asks, a newer link waits, and the answer is dropped.
	b.ask()
	b.put(a)
	if _, _, ok := b.take(); ok {
		t.Fatal("taken while a dialog asks")
	}
	if !b.done(seq) {
		t.Fatal("the newer link was not seen")
	}
	if l, seq2, ok := b.take(); !ok || l != a || b.done(seq2) {
		t.Fatalf("%+v %v", l, ok)
	}
	// Past linkHold: dropped.
	b.put(a)
	now = now.Add(linkHold + time.Second)
	if _, _, ok := b.take(); ok {
		t.Fatal("a link past its hold opened")
	}
	if (&linkBox{}).clock().IsZero() {
		t.Fatal("no clock")
	}
}

// A link to the target open goes to the page at once; the window comes
// forward when the launch asked.
func TestReceiveLinkSameTarget(t *testing.T) {
	h := newLinkHarness(t)
	l := core.DeepLink{Group: "$1", Tab: "@1", Pane: "%2", View: "chat", Target: "local"}
	if !h.d.receiveLink(l, true) {
		t.Fatal("refused")
	}
	if s := recv(t, h.steps, "show"); s != stepShow {
		t.Fatal(s)
	}
	if got := recv(t, h.opened, "the page"); got != "assign /#/s/%241/%401/%252?view=chat&local=1" {
		t.Fatal(got)
	}
	// Within the instance channel's gap: the window is not brought forward.
	h.d.receiveLink(core.DeepLink{Group: "g", Tab: "t"}, false)
	if got := recv(t, h.opened, "the page"); got != "assign /#/s/g/t?local=1" {
		t.Fatal(got)
	}
	none(t, h.steps, "shown again")
	none(t, h.asked, "asked")
}

// Before the app runs, and while the first target is chosen, the link
// waits; the start (or the choice) opens it, by loading the page.
func TestReceiveLinkWaits(t *testing.T) {
	h := newLinkHarness(t)
	h.d.started.Store(false)
	l := core.DeepLink{Group: "g", Tab: "t"}
	h.d.receiveLink(l, false)
	none(t, h.opened, "opened before the start")
	h.d.started.Store(true)
	h.d.mu.Lock()
	b := h.d.backend
	h.d.backend = nil
	h.d.mu.Unlock()
	h.d.deliverLink(false)
	none(t, h.opened, "opened before the target was chosen")
	h.d.mu.Lock()
	h.d.backend = b
	h.d.mu.Unlock()
	h.d.deliverLink(true)
	if got := recv(t, h.opened, "the page"); got != "load /#/s/g/t?local=1" {
		t.Fatal(got)
	}
	// While the app quits, a launch is told to try again.
	h.d.quitting.Store(true)
	if h.d.receiveLink(l, true) {
		t.Fatal("taken while quitting")
	}
}

// A link to another target asks first: Switch changes the target, then
// loads the link; Cancel opens nothing.
func TestReceiveLinkOtherTarget(t *testing.T) {
	h := newLinkHarness(t)
	l := core.DeepLink{Group: "g", Tab: "t", Target: "wsl:Ubuntu"}
	h.d.receiveLink(l, false)
	q := recv(t, h.asked, "the question")
	if q.title != "Open a pane of another target?" || !strings.Contains(q.message, "WSL: Ubuntu") ||
		q.buttons[0] != "Switch" || q.def != 1 || q.cancel != 1 {
		t.Fatalf("%+v", q)
	}
	h.answer <- 1
	none(t, h.switched, "switched after Cancel")
	none(t, h.opened, "opened after Cancel")
	h.d.receiveLink(l, false)
	recv(t, h.asked, "the question again")
	h.answer <- 0
	if id := recv(t, h.switched, "the switch"); id != "wsl:Ubuntu" {
		t.Fatal(id)
	}
	if got := recv(t, h.opened, "the page"); got != "load /#/s/g/t?local=1" {
		t.Fatal(got)
	}
	// A target the app does not have: dropped, nothing asked.
	h.d.receiveLink(core.DeepLink{Group: "g", Tab: "t", Target: "wsl:Fedora"}, false)
	none(t, h.asked, "asked for an unknown target")
	none(t, h.opened, "opened for an unknown target")
}

// A link that comes while the dialog is open is taken at once (the channel
// never waits on the dialog), and the dialog's answer is then dropped: the
// newer link has its own turn.
func TestReceiveLinkDuringDialog(t *testing.T) {
	h := newLinkHarness(t)
	h.d.receiveLink(core.DeepLink{Group: "g", Tab: "old", Target: "wsl:Ubuntu"}, false)
	recv(t, h.asked, "the question")
	done := make(chan bool)
	go func() { done <- h.d.receiveLink(core.DeepLink{Group: "g", Tab: "new", Target: "local"}, false) }()
	if !recv(t, done, "the newer link taken") {
		t.Fatal("refused")
	}
	none(t, h.opened, "opened while the dialog is open")
	// Switch for the old link: dropped; the newer one is this target's.
	h.answer <- 0
	if got := recv(t, h.opened, "the newer link"); got != "assign /#/s/g/new?local=1" {
		t.Fatal(got)
	}
	none(t, h.switched, "switched for a link outdated")
}

func TestLinkScript(t *testing.T) {
	got := linkScript("wails://localhost", "/#/s/g/t?local=1")
	if got != `if(location.protocol+'//'+location.host==="wails://localhost"&&location.pathname==='/'){location.assign("/#/s/g/t?local=1")}` {
		t.Fatal(got)
	}
}

func TestStartLink(t *testing.T) {
	if l, ok := startLink([]string{"termote://open?group=g&tab=t&view=files"}); !ok || l != (core.DeepLink{Group: "g", Tab: "t", View: "files"}) {
		t.Fatalf("%+v %v", l, ok)
	}
	for _, args := range [][]string{nil, {"--autostart"}, {"termote://open?group=g"}, {"termote://open?group=g&tab=t", "x"}} {
		if _, ok := startLink(args); ok {
			t.Errorf("%q read", args)
		}
	}
}

func TestOwnDistro(t *testing.T) {
	env := func(string) string { return "Ubuntu" }
	if ownDistro("linux", env) != "Ubuntu" || ownDistro("windows", env) != "" {
		t.Fatal("own distro")
	}
}

// A macOS link while the app quits for its update goes to the new copy.
func TestLinkEvent(t *testing.T) {
	h := newLinkHarness(t)
	h.d.linkEvent("termote://open?group=g&tab=t")
	if got := recv(t, h.opened, "the page"); got != "assign /#/s/g/t?local=1" {
		t.Fatal(got)
	}
	h.d.linkEvent("termote://open?group=g")
	none(t, h.opened, "a bad link opened")
	h.d.quitting.Store(true)
	h.d.linkEvent("termote://open?group=g&tab=t")
	none(t, h.opened, "opened while quitting")
}
