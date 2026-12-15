package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

func TestToggleStepFor(t *testing.T) {
	for _, c := range []struct {
		visible, focused, minimised bool
		goos                        string
		tray                        bool
		want                        toggleStep
	}{
		{false, false, false, "windows", true, stepShow},
		{true, false, false, "windows", true, stepShow},
		{true, true, true, "windows", true, stepShow},
		{true, true, false, "windows", true, stepHide},
		{true, true, false, "linux", true, stepHide},
		{true, true, false, "linux", false, stepMinimise},
		{true, true, false, "darwin", false, stepHideApp},
		{false, true, false, "darwin", false, stepShow},
	} {
		if got := toggleStepFor(c.visible, c.focused, c.minimised, c.goos, c.tray); got != c.want {
			t.Errorf("%+v = %d", c, got)
		}
	}
}

// shortcutRig records what the shortcuts do to the main window and its
// page.
type shortcutRig struct {
	mu      sync.Mutex
	steps   []toggleStep
	scripts []string
}

func newShortcutRig(t *testing.T) *shortcutRig {
	t.Helper()
	r := &shortcutRig{}
	origStep, origScript := mainStep, pageScript
	t.Cleanup(func() { mainStep, pageScript = origStep, origScript })
	mainStep = func(_ *desktop, s toggleStep) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.steps = append(r.steps, s)
	}
	pageScript = func(_ *desktop, s string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.scripts = append(r.scripts, s)
	}
	return r
}

// Toggle shows a main window not in front, and hides one in front: the
// window set then knows it hidden, as when it closed into the background.
func TestToggleMain(t *testing.T) {
	td := newTestDesktop(t)
	td.trayMode = true
	currentOS = "windows"
	r := newShortcutRig(t)
	td.main.visible.Store(true)
	td.toggleMain()
	if len(r.steps) != 1 || r.steps[0] != stepShow || td.wins.isMainHidden() {
		t.Fatalf("not focused: %v", r.steps)
	}
	td.main.focused.Store(true)
	td.toggleMain()
	if len(r.steps) != 2 || r.steps[1] != stepHide || !td.wins.isMainHidden() {
		t.Fatalf("in front: %v", r.steps)
	}
	// macOS hides the app; the window itself is not marked hidden.
	td.wins.shown()
	currentOS = "darwin"
	td.toggleMain()
	if r.steps[2] != stepHideApp || td.wins.isMainHidden() {
		t.Fatalf("macOS: %v", r.steps)
	}
	// Once the main window closed for good, nothing.
	td.wins.closeMain()
	td.toggleMain()
	td.nextWaiting()
	if len(r.steps) != 3 || len(r.scripts) != 0 {
		t.Fatalf("closed: %v %v", r.steps, r.scripts)
	}
}

// Next waiting brings the main window forward and sends its page the
// fixed event, with no data.
func TestNextWaiting(t *testing.T) {
	td := newTestDesktop(t)
	r := newShortcutRig(t)
	td.nextWaiting()
	if len(r.steps) != 1 || r.steps[0] != stepShow {
		t.Fatalf("steps %v", r.steps)
	}
	if len(r.scripts) != 1 || r.scripts[0] != nextWaitingScript(core.AppOrigin()) {
		t.Fatalf("scripts %v", r.scripts)
	}
}

// The event reaches only a page of the app's own origin, as the held
// reply's.
func TestNextWaitingScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is not on PATH, and CI is set")
		}
		t.Skip("node is not on PATH")
	}
	pageEventReachesOwnOrigin(t, node, nextWaitingScript("wails://localhost"), nextWaitingEvent)
	pageEventReachesOwnOrigin(t, node, heldReplyScript("wails://localhost"), heldReplyEvent)
}

// pageEventReachesOwnOrigin runs script in node for a page of the app's
// origin and one of another: only the first gets event, with no data.
func pageEventReachesOwnOrigin(t *testing.T, node, script, event string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("const out=[];class Event{constructor(t){this.type=t}}\n")
	for _, host := range []string{"localhost", "evil"} {
		fmt.Fprintf(&b, "{const location={protocol:'wails:',host:%s};const window={dispatchEvent(e){out.push([e.type,Object.keys(e).length])}};"+
			"let n=out.length;%s;if(out.length===n)out.push(null)}\n", jsString(host), script)
	}
	b.WriteString("console.log(JSON.stringify(out))\n")
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(b.String())
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	if want := `[["` + event + `",1],null]`; strings.TrimSpace(string(got)) != want {
		t.Fatalf("node said %s, want %s", got, want)
	}
}

// stubRegistrar refuses the keys in taken.
type stubRegistrar struct{ taken map[string]bool }

func (r stubRegistrar) Register(accel string, _ func()) error {
	if r.taken[accel] {
		return errors.New("already registered")
	}
	return nil
}

func (stubRegistrar) Unregister(string) error { return nil }

// A key kept that another app holds at start gets a notice naming it,
// in the page's language.
func TestStartShortcutsNotice(t *testing.T) {
	td := newTestDesktop(t)
	td.settings = core.NewSettingsStore(t.TempDir())
	if err := td.settings.SetShortcut(core.ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	if err := td.settings.SetShortcut(core.ShortcutNextWaiting, "Mod+Alt+N"); err != nil {
		t.Fatal(err)
	}
	td.shortcuts = core.NewGlobalShortcuts(td.settings, stubRegistrar{taken: map[string]bool{"CmdOrCtrl+OptionOrAlt+N": true}},
		core.ShortcutsDirect, "linux", map[core.ShortcutAction]func(){core.ShortcutToggle: func() {}, core.ShortcutNextWaiting: func() {}})
	var sent []core.Notification
	sendNotice = func(_ *desktop, n core.Notification) error {
		sent = append(sent, n)
		return nil
	}
	td.startShortcuts()
	if len(sent) != 1 {
		t.Fatalf("sent %v", sent)
	}
	n := sent[0]
	if n.ID != "termote-shortcut-nextWaiting" || n.Title != td.tr("shortcut.failedTitle") || n.Link != "/" ||
		!strings.HasPrefix(n.Body, "Ctrl+Alt+N ") {
		t.Fatalf("notice %+v", n)
	}
	if st := td.shortcuts.State(); st.Toggle != core.ShortcutActive || st.NextWaiting != core.ShortcutTaken {
		t.Fatalf("state %+v", st)
	}
}

// The portal's refusal, told to the error handler, marks the keys asked
// for as refused; other errors do not.
func TestShortcutError(t *testing.T) {
	td := newTestDesktop(t)
	td.shortcutError(errors.New("global shortcuts: x")) // none yet
	td.settings = core.NewSettingsStore(t.TempDir())
	if err := td.settings.SetShortcut(core.ShortcutToggle, "Mod+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	td.shortcuts = core.NewGlobalShortcuts(td.settings, stubRegistrar{}, core.ShortcutsPortal, "linux",
		map[core.ShortcutAction]func(){core.ShortcutToggle: func() {}, core.ShortcutNextWaiting: func() {}})
	td.shortcuts.Start()
	td.shortcutError(errors.New("window: x"))
	if td.shortcuts.State().Toggle != core.ShortcutRequested {
		t.Fatalf("%+v", td.shortcuts.State())
	}
	td.shortcutError(errors.New("global shortcuts: portal did not grant shortcuts (response 1); they will not fire"))
	if td.shortcuts.State().Toggle != core.ShortcutRefused {
		t.Fatalf("%+v", td.shortcuts.State())
	}
}
