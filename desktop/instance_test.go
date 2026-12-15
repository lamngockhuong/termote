package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// Another launch shows the main window once the app runs and a target is
// chosen; while the app quits it is refused (that launch runs instead).
func TestShowAsked(t *testing.T) {
	var steps []toggleStep
	orig := mainStep
	t.Cleanup(func() { mainStep = orig })
	mainStep = func(_ *desktop, s toggleStep) { steps = append(steps, s) }
	td := newTestDesktop(t)
	d := td.desktop
	if !d.showAsked() || len(steps) != 0 {
		t.Fatalf("before the start: %v", steps)
	}
	d.started.Store(true)
	d.mu.Lock()
	b := d.backend
	d.backend = nil
	d.mu.Unlock()
	if !d.showAsked() || len(steps) != 0 {
		t.Fatalf("while the target is chosen: %v", steps)
	}
	d.mu.Lock()
	d.backend = b
	d.mu.Unlock()
	if d.current() == nil {
		t.Fatal("the test desktop has no target")
	}
	if !d.showAsked() || len(steps) != 1 || steps[0] != stepShow {
		t.Fatalf("running: %v", steps)
	}
	d.quitting.Store(true)
	if d.showAsked() || len(steps) != 1 {
		t.Fatalf("quitting: %v", steps)
	}
}

// claimPrimary runs the first copy, ends a second one quietly once the first
// showed its window, and tells the user (in the saved language) when the
// first never answers.
func TestClaimPrimary(t *testing.T) {
	dir := t.TempDir()
	a, err := core.OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if !claimPrimary(a, "", dir, false, "") {
		t.Fatal("the first copy did not run")
	}
	var told atomic.Value
	orig := showNoAnswer
	t.Cleanup(func() { showNoAnswer = orig })
	showNoAnswer = func(lang string) { told.Store(lang) }
	if err := core.NewSettingsStore(dir).SetLocale("vi"); err != nil {
		t.Fatal(err)
	}
	b, err := core.OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if claimPrimary(b, "", dir, false, "") {
		t.Fatal("a second copy ran beside a silent one")
	}
	if told.Load() != "vi" {
		t.Fatalf("told in %v", told.Load())
	}
	var shown atomic.Int32
	if err := a.ServeShow(func() bool { shown.Add(1); return true }); err != nil {
		t.Fatal(err)
	}
	c, err := core.OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if claimPrimary(c, "", dir, false, "") || shown.Load() != 1 {
		t.Fatalf("second launch: shown %d", shown.Load())
	}
}

// The page's language is saved for the next start.
func TestSaveLocale(t *testing.T) {
	td := newTestDesktop(t)
	d := td.desktop
	d.dir = t.TempDir()
	d.settings = core.NewSettingsStore(d.dir)
	d.proxy.Prefs.Restore("vi")
	d.saveLocale()
	if core.SavedLocale(d.dir) != "vi" {
		t.Fatal("not saved")
	}
}

// A launch with a link hands it to the running copy and ends; at login a
// link is never read (the OS's launch at login carries none).
func TestClaimPrimaryLink(t *testing.T) {
	dir := t.TempDir()
	a, err := core.OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if !claimPrimary(a, "", dir, false, "") {
		t.Fatal("the first copy did not run")
	}
	got := make(chan core.DeepLink, 1)
	if err := a.ServeOpen(func() bool { return true }, func(l core.DeepLink, _ bool) bool { got <- l; return true }); err != nil {
		t.Fatal(err)
	}
	b, err := core.OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	link := core.DeepLink{Group: "g", Tab: "t", Pane: "p"}
	if claimPrimary(b, "", dir, false, link.Query()) {
		t.Fatal("a launch with a link ran beside the first copy")
	}
	select {
	case l := <-got:
		if l != link {
			t.Fatalf("%+v", l)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the link never reached the first copy")
	}
}
