package main

import (
	"log"
	"log/slog"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// Debug mode (core/debug.go): Wails' tray lines down to Debug and the app's
// own trace of the tray, its windows and the main thread. debugLaunch is how
// this run turned it on by itself (core.DebugLaunch), which holds for the
// run; otherwise the setting decides, until it turns itself off.

// debugExpireEvery is how often the setting's age is checked when no
// expiry is due sooner (the file may change under the app).
const debugExpireEvery = time.Hour

// startDebug starts the trace and applies debug mode as launch and the
// setting say, after turning off a setting past its age; then turns it off
// when its age is reached, until stop closes.
func (d *desktop) startDebug(launch string, stop <-chan struct{}) {
	d.debugLaunch = launch
	d.debugWake = make(chan struct{}, 1)
	d.trace = core.NewDebugTrace(func(line string) { log.Print(line) })
	d.checkDebug(time.Now())
	go func() {
		for {
			t := time.NewTimer(debugWait(d.settings.App(), time.Now()))
			select {
			case <-stop:
				t.Stop()
				return
			case <-d.debugWake:
				t.Stop()
			case now := <-t.C:
				d.checkDebug(now)
			}
		}
	}()
}

// debugWait is how long until the setting's age is checked again: when it
// ends, at most debugExpireEvery.
func debugWait(a core.AppSettings, now time.Time) time.Duration {
	wait := debugExpireEvery
	if end := a.DebugEnds(); !end.IsZero() {
		wait = min(wait, max(end.Sub(now), time.Second))
	}
	return wait
}

// checkDebug turns the setting off past its age and applies debug mode,
// whether or not the file could be written: a setting past its age is read
// as off anyway.
func (d *desktop) checkDebug(now time.Time) {
	// A timer's time is when it fired: a check that waited since must not
	// take a later choice as being ahead of the clock.
	now = laterNow(now)
	d.expireDebug(now)
	d.applyDebugAt(now)
}

// expireDebug turns the setting off past its age: true when it did.
func (d *desktop) expireDebug(now time.Time) bool {
	expired, err := d.settings.ExpireDebug(now)
	if err != nil {
		log.Printf("debug: cannot turn the setting off: %s", core.ErrKind(err))
	}
	if expired {
		log.Printf("debug: the setting turned itself off after %s", core.DebugMaxAge)
	}
	return expired
}

// applyDebug turns debug mode on or off as launch and the setting say now
// (the page's switch, the setting's age), reading and applying under one
// lock so a change read earlier never wins over a later one; the expiry's
// timer is set again.
func (d *desktop) applyDebug() { d.applyDebugAt(time.Now()) }

// laterNow is now, or the clock when it is later.
func laterNow(now time.Time) time.Time {
	if c := time.Now(); c.After(now) {
		return c
	}
	return now
}

// applyDebugAt is applyDebug at now (the clock when that is later).
func (d *desktop) applyDebugAt(now time.Time) {
	d.debugMu.Lock()
	defer d.debugMu.Unlock()
	now = laterNow(now)
	d.setDebugLocked(core.DebugSource(d.debugLaunch, d.settings.App(), now) != core.DebugOff)
	select {
	case d.debugWake <- struct{}{}:
	default:
	}
}

// setDebugLocked turns debug mode on or off at once, logging a change (the
// log's first line said how it started). debugMu is held.
func (d *desktop) setDebugLocked(on bool) {
	if d.debugApplied && d.debugOn == on {
		return
	}
	changed := d.debugApplied
	d.debugApplied, d.debugOn = true, on
	if on {
		d.wailsLevel.Set(slog.LevelDebug)
	} else {
		d.wailsLevel.Set(slog.LevelInfo)
	}
	d.trace.Set(on)
	if changed {
		if on {
			log.Print("debug: on")
		} else {
			log.Print("debug: off")
		}
	}
}

// debugf queues one trace line while debug mode is on: ids, kinds, counts
// and durations only. It never waits, so it may run on the main thread.
func (d *desktop) debugf(format string, args ...any) { d.trace.Printf(format, args...) }

// trayClicked is the tray icon's left click: it shows the main window. The
// right click stays Wails' own handler, which opens the menu.
func (d *desktop) trayClicked() {
	d.debugf("tray: left click")
	d.showWindow()
}
