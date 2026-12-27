package main

import (
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// macOS's status icon, at the right of the system's menu bar: the counterpart
// of the tray icon, with the same menu, but beside the app's menu bar and its
// Dock icon rather than instead of them. So it is no tray to the rest of the
// app (trayMode stays off): closing the window, the global shortcut, Settings
// and the View menu go on as without it.
//
// A Wails item has one native item, so the status icon's menu has items of its
// own (desktop.status), changed together with the menu bar's (desktop.menus).

// useStatusIcon reports whether goos gets the status icon.
func useStatusIcon(goos string) bool { return goos == "darwin" }

// addStatusIcon makes the status icon. Without a click handler, Wails opens
// the menu on a click of either button, as macOS does.
func (d *desktop) addStatusIcon() {
	d.app.SystemTray.New().SetTemplateIcon(statusIcon).SetMenu(d.statusMenu())
}

// statusMenu builds the status icon's menu.
func (d *desktop) statusMenu() *application.Menu {
	m := application.NewMenu()
	d.status = &menuItems{}
	d.addTermoteItems(m, d.status, true)
	return m
}

// showFromMenu shows the main window from an item of it's menu. The status
// icon's menu opens while the app is hidden (Cmd+H, the toggle shortcut) too:
// the app then shows first.
func (d *desktop) showFromMenu(it *menuItems) {
	if it == d.status {
		mainStep(d, stepShow)
		return
	}
	d.showWindow()
}

// statusWebClicked runs on a click of the status icon's Web access. Wails
// turned over the check of that item alone: it goes back, so both menus say
// what the server last answered until refreshWeb shows the change. The app
// comes forward for the question toggleWeb asks: a status icon's menu does not
// do that by itself.
func (d *desktop) statusWebClicked() {
	onMainThread(func() {
		d.status.webItem.SetChecked(d.webItem.Checked())
		activateApp()
	})
}

// showStatusTooltip gives the status icon the tray icon's tooltip, reporting
// whether the icon is there to take it.
func (d *desktop) showStatusTooltip() (shown bool) {
	text := d.tooltip()
	onMainThread(func() { shown = setStatusTooltip(text) })
	return shown
}

// The icon is made on the main thread soon after the app started, by Wails,
// which tells nobody.
const (
	statusTooltipTries = 20
	statusTooltipWait  = 250 * time.Millisecond
)

// startStatusTooltip gives the status icon its first tooltip, once it exists.
func (d *desktop) startStatusTooltip() {
	for range statusTooltipTries {
		if d.showStatusTooltip() {
			return
		}
		time.Sleep(statusTooltipWait)
	}
	log.Print("status icon: not found, so it has no tooltip")
}
