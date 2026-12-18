package main

import (
	"bytes"
	"errors"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// dumpCount is how many dumps dir holds.
func dumpCount(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "goroutines-") {
			n++
		}
	}
	return n
}

// keepLog restores the log package's output and flags after a test that
// sets them.
func keepLog(t *testing.T) {
	t.Helper()
	w, flags := log.Writer(), log.Flags()
	t.Cleanup(func() { log.SetOutput(w); log.SetFlags(flags) })
}

// A stall writes one dump, unless the app or the session ends.
func TestMainStalled(t *testing.T) {
	dir := t.TempDir()
	d := &desktop{dumper: core.NewDumper(dir, "1.2.3")}
	d.mainStalled(10 * time.Second)
	if n := dumpCount(t, dir); n != 1 {
		t.Fatalf("%d dumps", n)
	}
	d.sessionEnding.Store(true)
	d.mainStalled(10 * time.Second)
	d.sessionEnding.Store(false)
	d.quitting.Store(true)
	d.mainStalled(10 * time.Second)
	if n := dumpCount(t, dir); n != 1 {
		t.Fatalf("%d dumps while ending", n)
	}
	// Without a dumper only the line is logged.
	(&desktop{}).mainStalled(10 * time.Second)
	mainRecovered(12 * time.Second)
}

// fakeDumper answers every dump with err.
type fakeDumper struct {
	err     error
	reasons []string
}

func (f *fakeDumper) Write(reason string) (string, error) {
	f.reasons = append(f.reasons, reason)
	return "", f.err
}

// A stall whose dump finds another being written says so in the log.
func TestMainStalledBusy(t *testing.T) {
	keepLog(t)
	var buf bytes.Buffer
	log.SetOutput(&buf)
	f := &fakeDumper{err: core.ErrDumpBusy}
	(&desktop{dumper: f}).mainStalled(10 * time.Second)
	if len(f.reasons) != 1 || f.reasons[0] != core.DumpWatchdog || !strings.Contains(buf.String(), "another one is being written") {
		t.Fatalf("%q %q", f.reasons, buf.String())
	}
	buf.Reset()
	f.err = errors.New("disk full")
	(&desktop{dumper: f}).mainStalled(10 * time.Second)
	if strings.Contains(buf.String(), "another one") {
		t.Fatalf("%q", buf.String())
	}
}

// Wails' own quit and the shutdown's end stop the watchdog too.
func TestWatchdogStopsOnShouldQuitAndShutdown(t *testing.T) {
	td := newTestDesktop(t)
	orig := postMainThread
	t.Cleanup(func() { postMainThread = orig })
	postMainThread = func(func()) {}
	td.startWatchdog()
	if !td.shouldQuit() || !td.quitting.Load() || td.watchdog.Load() != nil {
		t.Fatal("still watching after ShouldQuit")
	}
	td.quitting.Store(false)
	td.startWatchdog()
	td.afterShutdown()
	if td.watchdog.Load() != nil {
		t.Fatal("still watching after the shutdown")
	}
}

// --dump without a config dir says so and ends 1.
func TestRunDumpNoConfigDir(t *testing.T) {
	keepLog(t)
	orig := configDir
	t.Cleanup(func() { configDir = orig })
	configDir = func() (string, error) { return "", errors.New("no home") }
	if got := runDump(); got != 1 {
		t.Fatalf("exit %d", got)
	}
}

// The watchdog starts with the app, once, and stops on every way out; never
// once the app quits.
func TestWatchdogStartStop(t *testing.T) {
	td := newTestDesktop(t)
	orig := postMainThread
	t.Cleanup(func() { postMainThread = orig })
	posted := make(chan func(), 16)
	postMainThread = func(fn func()) { posted <- fn }
	td.startWatchdog()
	first := td.watchdog.Load()
	if first == nil {
		t.Fatal("not started")
	}
	select {
	case fn := <-posted:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("no probe")
	}
	td.startWatchdog()
	if w := td.watchdog.Load(); w == nil || w == first {
		t.Fatal("not started again")
	}
	td.watchSessionEnd(0, wmQueryEndSession, 0, 0)
	if td.watchdog.Load() == nil {
		t.Fatal("stopped while the session may still go on")
	}
	td.watchSessionEnd(0, wmEndSession, 1, 0)
	if td.watchdog.Load() != nil {
		t.Fatal("still running as the session ends")
	}
	td.sessionEnding.Store(false)
	td.startWatchdog()
	td.quit()
	if td.watchdog.Load() != nil {
		t.Fatal("still running after quit")
	}
	td.startWatchdog()
	if td.watchdog.Load() != nil {
		t.Fatal("started while quitting")
	}
	td.stopWatchdog()
}

// --dump with no copy running says so and ends 1; it logs into the app's
// log, never to the terminal's stderr.
func TestRunDumpNoCopy(t *testing.T) {
	keepLog(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("APPDATA", home)
	if got := runDump(); got != 1 {
		t.Fatalf("exit %d", got)
	}
	dir, err := core.ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(core.LogsDir(dir) + string(os.PathSeparator) + core.AppLogName)
	if err != nil || !strings.Contains(string(b), "dump: no goroutine dump") {
		t.Fatalf("%q %v", b, err)
	}
}

func TestDumpConsole(t *testing.T) {
	if out, errOut := dumpConsole(); out == nil || errOut == nil {
		t.Fatal("no output")
	}
}
