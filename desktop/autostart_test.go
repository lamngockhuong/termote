package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// At login the main window starts hidden where the app runs in the
// background, minimised where nothing would show it again, and as usual
// when a target is to be chosen.
func TestStartWindow(t *testing.T) {
	for _, tc := range []struct {
		atLogin, pick, close bool
		hidden, minimised    bool
	}{
		{false, false, true, false, false},
		{false, true, true, false, false},
		{true, false, true, true, false},
		{true, false, false, false, true},
		{true, true, true, false, false},
		{true, true, false, false, false},
	} {
		h, m := startWindow(tc.atLogin, tc.pick, tc.close)
		if h != tc.hidden || m != tc.minimised {
			t.Errorf("%+v: hidden %v minimised %v", tc, h, m)
		}
	}
}

// Only a launch at login on Linux waits for a tray host.
func TestTrayHost(t *testing.T) {
	var asked, waited time.Duration
	now := func() bool { asked = 1; return false }
	wait := func(d time.Duration) bool { waited = d; return true }
	for _, tc := range []struct {
		goos    string
		atLogin bool
		waits   bool
	}{
		{"linux", true, true},
		{"linux", false, false},
		{"windows", true, false},
		{"darwin", true, false},
	} {
		asked, waited = 0, 0
		got := trayHost(tc.goos, tc.atLogin, now, wait)()
		if tc.waits != (waited == trayHostWait) || tc.waits == (asked == 1) || got != tc.waits {
			t.Errorf("%+v: asked %v waited %v got %v", tc, asked, waited, got)
		}
	}
}

// The startup apps' list opens on Windows only: the zip's and setup's Run
// value and the Store's StartupTask are both turned on again there.
func TestStartupSettingsOpener(t *testing.T) {
	if startupSettingsOpener("windows") == nil {
		t.Fatal("none on Windows")
	}
	for _, goos := range []string{"linux", "darwin"} {
		if startupSettingsOpener(goos) != nil {
			t.Errorf("%s: offered", goos)
		}
	}
}

// A launch at login is the flag's, or the Store's StartupTask, read only
// when neither the flag nor an update's nonce decided.
func TestLaunchedAtLogin(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  []string
		nonce string
		task  bool
		want  bool
		reads bool
	}{
		{"flag", []string{core.AutostartFlag}, "", true, true, false},
		{"task", nil, "", true, true, true},
		{"neither", nil, "", false, false, true},
		{"update, flag", []string{core.AutostartFlag}, "n", true, false, false},
		{"update, task", nil, "n", true, false, false},
	} {
		read := false
		got := launchedAtLogin(tc.args, tc.nonce, func() bool { read = true; return tc.task })
		if got != tc.want || read != tc.reads {
			t.Errorf("%s: got %v, read %v", tc.name, got, read)
		}
	}
}

// A launch asking for the window before the app ran is kept, and taken
// once; while the app runs it shows at once.
func TestShowAskedBeforeStart(t *testing.T) {
	var steps atomic.Int32
	orig := mainStep
	t.Cleanup(func() { mainStep = orig })
	mainStep = func(_ *desktop, s toggleStep) {
		if s == stepShow {
			steps.Add(1)
		}
	}
	d := newTestDesktop(t).desktop
	if !d.showAsked() || steps.Load() != 0 || !d.showPending.Load() {
		t.Fatalf("before the start: %d %v", steps.Load(), d.showPending.Load())
	}
	// ApplicationStarted takes it.
	d.started.Store(true)
	if !d.showPending.Swap(false) {
		t.Fatal("pending show lost")
	}
	if !d.showAsked() || steps.Load() != 1 || d.showPending.Load() {
		t.Fatalf("running: %d", steps.Load())
	}
}

// A main window that is not on the offline page is left as it is.
func TestBackOnlineNotOffline(t *testing.T) {
	td := newTestDesktop(t)
	d := td.desktop
	if d.wins.isOffline() {
		t.Fatal("offline from the start")
	}
	d.backOnline()
	d.wins.setOffline(true)
	if !d.wins.isOffline() {
		t.Fatal("offline not kept")
	}
	// No autostart: nothing to repair.
	d.repairAutostart()
}

// A launch at login finding a copy running ends quietly: no window shown,
// no dialog.
func TestClaimPrimaryAtLogin(t *testing.T) {
	runningApp(t)
	captureNotice(t)
	dir := t.TempDir()
	a, err := core.OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if !claimPrimary(a, "", dir, true, "") {
		t.Fatal("the first copy at login did not run")
	}
	var shown atomic.Int32
	if err := a.ServeShow(func() bool { shown.Add(1); return true }); err != nil {
		t.Fatal(err)
	}
	orig := showNoAnswer
	t.Cleanup(func() { showNoAnswer = orig })
	showNoAnswer = func(string) { t.Error("a dialog at login") }
	b, err := core.OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if claimPrimary(b, "", dir, true, "") {
		t.Fatal("a second copy ran at login")
	}
	time.Sleep(50 * time.Millisecond)
	if shown.Load() != 0 {
		t.Fatal("the running copy's window was shown")
	}
}
