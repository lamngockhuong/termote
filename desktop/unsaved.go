package main

import (
	"context"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// Files edited in a window whose changes live in its page alone (a sensitive
// file's, one too large to keep): the page tells (POST /desktop/unsaved), and
// the app asks before a quit, an update's restart or a window's closing loses
// them. The web view asks nothing itself: closing it runs no beforeunload.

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
func (d *desktop) allowRestart() bool {
	if !d.wins.anyUnsaved() {
		return true
	}
	if !d.askingUnsaved.CompareAndSwap(false, true) {
		return false
	}
	defer d.askingUnsaved.Store(false)
	return d.askLose("restart")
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

// askLose asks whether what (quit, close, restart) may lose the changes.
func (d *desktop) askLose(what string) bool {
	return d.ask(context.Background(), d.tr("unsaved.title."+what), d.tr("unsaved.message"), d.tr("unsaved.yes."+what))
}

// setUnsaved takes what the page of window id tells.
func (d *desktop) setUnsaved(id uint, unsaved bool) error { return d.wins.setUnsaved(id, unsaved) }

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
