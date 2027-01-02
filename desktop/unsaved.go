package main

import (
	"context"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// Files edited in a window whose changes live in its page alone (a sensitive
// file's, one too large to keep): the page tells (POST /desktop/unsaved), and
// the app asks before a quit, an update's restart, a window's closing, its
// reload or another target loses them. Closing a web view runs no
// beforeunload; where one runs (a reload, a navigation), letPageGo ends the
// page's own question once the user answered the app's.

// holdQuit reports whether a quit must wait for the user's answer, and asks
// then: Yes quits. It never waits for the answer, so a quit asked on the main
// thread does not block it. Nothing is asked once the app quits for good, nor
// as the OS ends the session.
func (d *desktop) holdQuit() bool {
	if d.quitting.Load() || d.sessionEnding.Load() || d.discard.Load() || !d.wins.anyUnsaved() {
		return false
	}
	d.askUnsaved("quit", func() {
		d.discard.Store(true)
		d.quit()
	})
	return true
}

// holdClose is holdQuit for window id, which Go opened: Yes closes it.
func (d *desktop) holdClose(id uint) bool {
	w := d.wins.secondary(id)
	if w == nil || d.quitting.Load() || d.sessionEnding.Load() || !d.wins.isUnsaved(id) {
		return false
	}
	d.askUnsaved("close", func() {
		d.wins.dropUnsaved(id)
		w.Close()
	})
	return true
}

// allowRestart asks before an update's restart loses changes, and waits for
// the answer: false when the user keeps them, or is being asked already.
// Never called on the main thread.
func (d *desktop) allowRestart() bool { return d.allowLosing("restart") }

// allowLosing is allowRestart for what.
func (d *desktop) allowLosing(what string) bool {
	if !d.wins.anyUnsaved() {
		return true
	}
	if !d.askingUnsaved.CompareAndSwap(false, true) {
		return false
	}
	defer d.askingUnsaved.Store(false)
	return d.askLose(what)
}

// chooseTarget makes t the target unless it is already, asking before that
// loses changes. The menu checked t as it was clicked: the current target is
// checked again when the user keeps them. Never called on the main thread.
func (d *desktop) chooseTarget(t core.Target) {
	isCurrent := func() bool {
		b := d.current()
		return b != nil && b.Target.ID == t.ID
	}
	if isCurrent() {
		return
	}
	if !d.allowLosing("switch") {
		onMainThreadAsync(d.checkTarget)
		return
	}
	// A link may have switched to it while the question was open.
	if !isCurrent() {
		switchTarget(d, t)
	}
}

// holdReload is holdQuit for the reload of window id: Yes runs reload.
func (d *desktop) holdReload(id uint, reload func()) bool {
	if !d.wins.isUnsaved(id) {
		return false
	}
	d.askUnsaved("reload", func() {
		d.letGo(id)
		reload()
	})
	return true
}

// letGo forgets the changes of window id, whose page is about to be
// replaced with the user's yes.
func (d *desktop) letGo(id uint) {
	if d.wins.isUnsaved(id) {
		letPageGo(d, id)
		d.wins.dropUnsaved(id)
	}
}

// letGoScript tells the page that the user agreed to lose its changes
// (LEAVE_EVENT in pwa/src/utils/leave-guard.ts): it drops its beforeunload
// question, which WebView2 would ask a second time. Stopped from outside it
// would still run: a window's listeners run in the order they were added.
const letGoScript = "window.dispatchEvent(new Event('termote-desktop-leave'))"

// letPageGo runs letGoScript in window id; a test replaces it.
var letPageGo = func(d *desktop, id uint) {
	if w, ok := d.app.Window.GetByID(id); ok {
		w.ExecJS(letGoScript)
	}
}

// askUnsaved asks in the background and runs yes after Yes. One question at
// a time: what is asked meanwhile is held without another.
func (d *desktop) askUnsaved(what string, yes func()) {
	if !d.askingUnsaved.CompareAndSwap(false, true) {
		return
	}
	go func() {
		ok := d.askLose(what)
		d.askingUnsaved.Store(false)
		if ok {
			yes()
		}
	}()
}

// askLose asks whether what (quit, close, restart, reload, switch) may lose the changes.
func (d *desktop) askLose(what string) bool {
	return d.ask(context.Background(), d.tr("unsaved.title."+what), d.tr("unsaved.message"), d.tr("unsaved.yes."+what))
}

// setUnsaved takes what the page of window id tells. Once a window kept
// while the target was not reached has no changes left (saved, discarded),
// the target is tried again: the offline page shows when it still is not.
func (d *desktop) setUnsaved(id uint, unsaved bool) error {
	if err := d.wins.setUnsaved(id, unsaved); err != nil {
		return err
	}
	if !unsaved && d.wins.takeKept() {
		d.tryKeptAgain()
	}
	return nil
}

// pageReplaced forgets the changes of window id's last page, as a new one
// loads there; a kept window's target is then tried again, as in setUnsaved.
func (d *desktop) pageReplaced(id uint) {
	was := d.wins.isUnsaved(id)
	d.wins.dropUnsaved(id)
	if was && d.wins.takeKept() {
		d.tryKeptAgain()
	}
}

// tryKeptAgain tries the target again; the main window leaves the offline
// page too, where it is when only a window Go opened was kept.
func (d *desktop) tryKeptAgain() {
	b, seq := d.beginConnect()
	d.bg.Add(1)
	go func() {
		defer d.bg.Done()
		d.refreshLeaving(b, seq, leaveOfflinePage)
	}()
}

// leaveUnreached is what the windows do once the target was not reached: the
// main one goes to the offline page (main) and the ones Go opened close
// (others), except those whose page alone holds unsaved changes: they keep
// it, and go on by themselves once the target is back.
func (s *windowSet) leaveUnreached() (main bool, others []appWindow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A window being opened closes as it is made.
	s.epoch++
	s.kept = false
	if s.main != nil && s.unsavedLocked(s.main.ID()) {
		s.kept = true
	} else {
		main, s.mainOffline = true, true
		if s.main != nil {
			delete(s.pageTitles, s.main.ID())
		}
	}
	for id, w := range s.secondaries {
		if s.unsaved[id] {
			s.kept = true
		} else {
			others = append(others, w)
		}
	}
	return main, others
}

// takeKept reports whether windows were kept on an unreached target, and
// forgets it: true once, for the one that tries the target again.
func (s *windowSet) takeKept() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.kept
	s.kept = false
	return was
}

func (s *windowSet) isKept() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kept
}

// setUnsaved keeps whether the page of window id holds unsaved changes.
func (s *windowSet) setUnsaved(id uint, unsaved bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	isMain := s.main != nil && !s.mainClosed && s.main.ID() == id
	if _, ok := s.secondaries[id]; !ok && !isMain {
		return core.ErrNotAWindow
	}
	if unsaved {
		s.unsaved[id] = true
	} else {
		delete(s.unsaved, id)
	}
	return nil
}

// dropUnsaved forgets window id's changes: its page is gone, or may go.
func (s *windowSet) dropUnsaved(id uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.unsaved, id)
}

func (s *windowSet) isUnsaved(id uint) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unsavedLocked(id)
}

func (s *windowSet) anyUnsaved() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.unsaved {
		if s.unsavedLocked(id) {
			return true
		}
	}
	return false
}

// unsavedLocked: the offline and startup pages took the place of the page
// that told of changes, so the main window has none there.
func (s *windowSet) unsavedLocked(id uint) bool {
	if s.main != nil && s.main.ID() == id && (s.mainOffline || s.mainStarting) {
		return false
	}
	return s.unsaved[id]
}
