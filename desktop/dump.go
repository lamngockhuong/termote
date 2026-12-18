package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// runDump is termote-desktop --dump: the copy running with this config dir
// writes a goroutine dump, whose path this launch prints. It starts no app
// and takes no lock; it logs one line in desktop.log (appended, as a copy
// that is not the primary does) and prints nothing else. Its exit code is
// 0 once the dump was written, else 1.
func runDump() int {
	out, errOut := dumpConsole()
	dir, err := configDir()
	if err != nil {
		fmt.Fprintln(errOut, "No config dir: no goroutine dump was written.")
		return 1
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	var appLog *core.AppLog
	if l, err := core.OpenAppLog(dir); err == nil {
		appLog = l
	}
	// Into the log only: the terminal gets the path or why there is none.
	log.SetOutput(core.LogOutput(appLog, io.Discard))
	return core.DumpCommand(dir, out, errOut)
}

// dumpWriter writes a goroutine dump (core.Dumper).
type dumpWriter interface {
	Write(reason string) (string, error)
}

// configDir is the app's config dir (core.ConfigDir); a test replaces it.
var configDir = core.ConfigDir

// The main thread's watchdog: a probe every watchdogEvery, a stall once one
// waited watchdogStall.
const (
	watchdogEvery = 2 * time.Second
	watchdogStall = 10 * time.Second
)

// postMainThread runs fn on the main thread without waiting; a test
// replaces it.
var postMainThread = application.InvokeAsync

// startWatchdog watches the main thread from the start of the app on, the
// target's picker included; never once the app quits.
func (d *desktop) startWatchdog() {
	if d.quitting.Load() {
		return
	}
	w := &core.Watchdog{
		Post: postMainThread, Every: watchdogEvery, Stall: watchdogStall, Now: time.Now,
		OnStall:   d.mainStalled,
		OnRecover: mainRecovered,
	}
	if old := d.watchdog.Swap(w); old != nil {
		old.Stop()
	}
	go w.Run()
}

// stopWatchdog stops the watchdog: the app quits, and a main thread busy
// closing its windows is no stall.
func (d *desktop) stopWatchdog() {
	if w := d.watchdog.Swap(nil); w != nil {
		w.Stop()
	}
}

// mainStalled logs a main thread that did not answer for wait and writes
// one goroutine dump for it, unless the app or the session ends.
func (d *desktop) mainStalled(wait time.Duration) {
	if d.quitting.Load() || d.sessionEnding.Load() {
		return
	}
	log.Printf("main thread: no answer for %s", wait.Round(time.Second))
	if d.dumper == nil {
		return
	}
	if _, err := d.dumper.Write(core.DumpWatchdog); errors.Is(err, core.ErrDumpBusy) {
		// The dump being written shows the same moment.
		log.Printf("main thread: no dump of its own: another one is being written")
	}
}

// mainRecovered logs a main thread that answered again after wait.
func mainRecovered(wait time.Duration) {
	log.Printf("main thread: answered again after %s", wait.Round(time.Second))
}
