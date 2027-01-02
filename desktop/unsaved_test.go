package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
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
