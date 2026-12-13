package main

import (
	"runtime"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// The global shortcuts (internal/core/global_shortcuts.go): two fixed
// actions on keys the user picks in Settings > Desktop app, registered with
// the OS through Wails once the app runs. A callback takes no data: toggle
// shows or hides the main window, nextWaiting brings it forward and sends
// its page one fixed event, on which the page opens the next waiting agent
// among those it shows.

// nextWaitingEvent is the page event of the next-waiting shortcut.
const nextWaitingEvent = "termote-desktop-next-waiting"

// newShortcuts makes the shortcuts, once Wails' app exists; Start
// registers them. The session's mode is read first: on Wayland it asks the
// desktop portal.
func (d *desktop) newShortcuts() {
	d.shortcuts = core.NewGlobalShortcuts(d.settings, d.app.GlobalShortcut, core.CurrentShortcutMode(runtime.GOOS), runtime.GOOS,
		map[core.ShortcutAction]func(){
			core.ShortcutToggle:      d.toggleMain,
			core.ShortcutNextWaiting: d.nextWaiting,
		})
	d.proxy.AppSettings.Shortcuts = d.shortcuts
}

// startShortcuts registers the keys kept, after the app started (the OS
// answers at once then): a notice for each another app holds, every run.
func (d *desktop) startShortcuts() {
	kept := d.settings.App().Shortcuts
	for _, a := range d.shortcuts.Start() {
		chord := kept.Chord(a)
		n := core.Notification{
			ID:    "termote-shortcut-" + string(a),
			Title: d.tr("shortcut.failedTitle"),
			Body:  d.tr("shortcut.failedBody", core.FormatChord(chord, currentOS)),
			Link:  "/",
		}
		_ = sendNotice(d, n)
	}
}

// shortcutError is the app's error handler's part: the Wayland portal
// refusing the shortcuts, which it tells only there.
func (d *desktop) shortcutError(err error) {
	if d.shortcuts != nil && core.PortalRefusal(err) {
		d.shortcuts.Refused()
	}
}

// nextWaiting brings the main window forward and asks its page for the
// next waiting agent.
func (d *desktop) nextWaiting() {
	if d.wins.mainWindow() == nil {
		return
	}
	mainStep(d, stepShow)
	pageScript(d, nextWaitingScript(core.AppOrigin()))
}

// nextWaitingScript dispatches nextWaitingEvent, with no data, only on the
// app's own origin, as giveToken.
func nextWaitingScript(origin string) string {
	return "if(location.protocol+'//'+location.host===" + jsString(origin) + "){window.dispatchEvent(new Event(" +
		jsString(nextWaitingEvent) + "))}"
}

// pageScript runs script in the main window's page; a test replaces it.
var pageScript = func(d *desktop, script string) {
	if w := d.mainWebview(); w != nil {
		w.ExecJS(script)
	}
}
