package main

import (
	"bytes"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// syncBuffer is a buffer the log package and the trace's goroutine write
// at once.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// captureLog sends the log package's lines, scrubbed as the app's, to a
// buffer for the test.
func captureLog(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	orig, flags := log.Writer(), log.Flags()
	log.SetOutput(core.LogOutput(nil, buf))
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(orig); log.SetFlags(flags) })
	return buf
}

// The setting and the run's own way turn debug mode on: Wails' level goes
// to Debug and the trace runs; a change is logged, the start is not (the
// log's first line names it).
func TestDebugModeFollowsTheSetting(t *testing.T) {
	buf := captureLog(t)
	d := &desktop{settings: core.NewSettingsStore(t.TempDir())}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop); d.trace.Close() })
	d.startDebug("", stop)
	if d.trace.On() || d.wailsLevel.Level() != slog.LevelInfo {
		t.Fatalf("off: %v %v", d.trace.On(), d.wailsLevel.Level())
	}
	if err := d.settings.SetDebug(true, time.Now()); err != nil {
		t.Fatal(err)
	}
	d.applyDebug()
	if !d.trace.On() || d.wailsLevel.Level() != slog.LevelDebug {
		t.Fatal("the setting did not turn it on")
	}
	d.applyDebug()
	if err := d.settings.SetDebug(false, time.Now()); err != nil {
		t.Fatal(err)
	}
	d.applyDebug()
	if d.trace.On() || d.wailsLevel.Level() != slog.LevelInfo {
		t.Fatal("not off")
	}
	if got := buf.String(); strings.Count(got, "debug: on") != 1 || strings.Count(got, "debug: off") != 1 {
		t.Fatalf("%s", got)
	}
	// The run's own way holds whatever the setting.
	run := &desktop{settings: core.NewSettingsStore(t.TempDir())}
	runStop := make(chan struct{})
	t.Cleanup(func() { close(runStop); run.trace.Close() })
	run.startDebug(core.DebugFlagOn, runStop)
	run.applyDebug()
	if !run.trace.On() {
		t.Fatal("--debug did not turn it on")
	}
}

// A setting past its age is turned off at start, with one line.
func TestDebugSettingExpiresAtStart(t *testing.T) {
	buf := captureLog(t)
	d := &desktop{settings: core.NewSettingsStore(t.TempDir())}
	if err := d.settings.SetDebug(true, time.Now().Add(-core.DebugMaxAge)); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop); d.trace.Close() })
	d.startDebug("", stop)
	if d.trace.On() || d.settings.App().Debug || !strings.Contains(buf.String(), "debug: the setting turned itself off after 24h0m0s") {
		t.Fatalf("%v %s", d.settings.App(), buf.String())
	}
	if d.expireDebug(time.Now()) {
		t.Fatal("expired twice")
	}
	// A setting it cannot turn off is logged, and still read as off.
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return
	}
	dir := t.TempDir()
	bad := &desktop{settings: core.NewSettingsStore(dir)}
	if err := bad.settings.SetDebug(true, time.Now().Add(-core.DebugMaxAge)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if bad.expireDebug(time.Now()) || !strings.Contains(buf.String(), "debug: cannot turn the setting off") {
		t.Fatalf("%s", buf.String())
	}
	if core.DebugSource("", bad.settings.App(), time.Now()) != core.DebugOff {
		t.Fatal("an expired setting read as on")
	}
}

// With debug mode on, the trace holds ids, kinds and durations: a menu
// rebuild and the tray's click are traced, and Wails' lines of a window
// title, the clipboard and a request keep none of their payload.
func TestDebugTraceKeepsNoPayload(t *testing.T) {
	const marker = "MARKER-workspace-9c1e"
	buf := captureLog(t)
	orig := onMainThread
	t.Cleanup(func() { onMainThread = orig })
	onMainThread = func(fn func()) {}
	d := &desktop{settings: core.NewSettingsStore(t.TempDir())}
	stop := make(chan struct{})
	d.startDebug(core.DebugEnvOn, stop)
	d.updateMenu()
	d.debugf("tray: left click")
	wails := core.NewWailsLogger(&d.wailsLevel, func(line string) { log.Print(line) })
	wails.Debug("tray: menu opened", "title", marker)
	wails.Debug("Runtime call:", "method", "Clipboard.SetText", "args", `{"text":"`+marker+`"}`)
	wails.Debug("Window.SetTitle", "title", marker)
	wails.Info("Asset Request:", "path", "/assets/a.js?q="+marker)
	close(stop)
	d.trace.Close()
	got := buf.String()
	if strings.Contains(got, marker) {
		t.Fatalf("a payload reached the log:\n%s", got)
	}
	for _, want := range []string{"debug: menu: rebuilt, waited ", "debug: tray: left click", `msg="tray: menu opened" title=<dropped>`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

// The tray keeps Wails' default right-click handler, which opens the menu:
// setting OnRightClick would replace it.
func TestTrayKeepsDefaultRightClick(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(".OnRightClick(")) {
			t.Fatalf("%s sets the tray's right-click handler", f)
		}
	}
	b, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(".OnClick(d.trayClicked)")) {
		t.Fatal("the tray's left click is not traced")
	}
}

// The expiry's timer wakes when the setting ends, at most every hour, never
// at once for one already past.
func TestDebugWait(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		a    core.AppSettings
		want time.Duration
	}{
		{core.AppSettings{}, debugExpireEvery},
		{core.AppSettings{Debug: true, DebugSince: now.Add(-core.DebugMaxAge + 10*time.Minute).Unix()}, 10 * time.Minute},
		{core.AppSettings{Debug: true, DebugSince: now.Unix()}, debugExpireEvery},
		{core.AppSettings{Debug: true, DebugSince: now.Add(-2 * core.DebugMaxAge).Unix()}, time.Second},
	} {
		if got := debugWait(tc.a, now); got != tc.want {
			t.Errorf("%+v: %v, want %v", tc.a, got, tc.want)
		}
	}
}

// A setting past its age turns debug mode off while the app runs, even when
// the file cannot be written.
func TestDebugExpiresWhileRunningUnwritable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a read-only folder needs a Unix user")
	}
	captureLog(t)
	dir := t.TempDir()
	d := &desktop{settings: core.NewSettingsStore(dir)}
	if err := d.settings.SetDebug(true, time.Now().Add(-core.DebugMaxAge+time.Hour)); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop); d.trace.Close() })
	d.startDebug("", stop)
	if !d.trace.On() {
		t.Fatal("not on")
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	d.checkDebug(time.Now().Add(2 * time.Hour))
	if d.trace.On() || d.wailsLevel.Level() != slog.LevelInfo {
		t.Fatal("still on past its age")
	}
	// Not saved, it is not tried again every second: the next check is an
	// hour away, and the clock back in its day leaves it off.
	if w := debugWait(d.settings.App(), time.Now()); w != debugExpireEvery {
		t.Fatalf("next check in %s", w)
	}
	d.checkDebug(time.Now())
	if d.trace.On() {
		t.Fatal("on again with the clock back")
	}
}

// A check whose time is behind the clock (a timer that fired, then waited)
// never takes a choice made since as being ahead of the clock.
func TestDebugCheckWithAStaleTime(t *testing.T) {
	captureLog(t)
	d := &desktop{settings: core.NewSettingsStore(t.TempDir())}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop); d.trace.Close() })
	d.startDebug("", stop)
	stale := time.Now().Add(-10 * time.Minute)
	if err := d.settings.SetDebug(true, time.Now()); err != nil {
		t.Fatal(err)
	}
	d.checkDebug(stale)
	if !d.trace.On() || !d.settings.App().Debug {
		t.Fatal("a new choice turned off by a stale check")
	}
	if got := laterNow(stale); got.Before(time.Now().Add(-time.Second)) {
		t.Fatalf("%s", got)
	}
	future := time.Now().Add(time.Hour)
	if !laterNow(future).Equal(future) {
		t.Fatal("a later time not kept")
	}
}

// A window's closing is traced by a hook registered before the one that
// may cancel it (Wails calls no listener of a cancelled event), and its
// kind is fixed when it is created.
func TestWindowClosingTracedBeforeCancel(t *testing.T) {
	b, err := os.ReadFile("windows.go")
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout may end its lines with CRLF.
	src := strings.ReplaceAll(string(b), "\r\n", "\n")
	trace := strings.Index(src, "d.traceWindow(ww, kind)")
	cancel := strings.Index(src, "ww.RegisterHook(events.Common.WindowClosing")
	if trace < 0 || cancel < 0 || trace > cancel {
		t.Fatal("the trace is not set before the closing hook")
	}
	start := strings.Index(src, "func (d *desktop) traceWindow(")
	if start < 0 {
		t.Fatal("no traceWindow")
	}
	fn := src[start:]
	end := strings.Index(fn, "\n}\n")
	if end < 0 {
		t.Fatal("traceWindow has no end")
	}
	fn = fn[:end]
	if !strings.Contains(fn, "w.RegisterHook(events.Common.WindowClosing") || strings.Contains(fn, `{events.Common.WindowClosing, "closing"}`) {
		t.Fatal("closing is not traced by a hook")
	}
}
