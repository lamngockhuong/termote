package main

import (
	"log"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Keeping the computer awake while agents work (internal/core/awake.go):
// the watcher, its two choices in the Termote menu, a status line there
// while it holds, and the tray icon's tooltip. The page's Settings and the
// menu change the same two choices in settings.json.

// startAwake makes the watcher of the current target and wires it to the
// feed, the settings route and, on Windows, the power events.
func (d *desktop) startAwake() {
	d.awake = core.NewAwakeWatcher(func() core.AwakeSettings { return d.settings.App().Awake }, d.current)
	d.awake.OnChange = func(st core.AwakeState) { go d.showAwake(st) }
	d.proxy.AppSettings.Awake = d.awake.State
	d.proxy.AppSettings.OnAwake = d.awakeChosen
	d.feed.OnEvent = d.awake.OnFeedEvent
}

// watchPower reads again when Windows tells the power source changed or it
// woke up (macOS and Linux read the power source on a timer).
func (d *desktop) watchPower() {
	for _, e := range []events.ApplicationEventType{events.Windows.APMPowerStatusChange, events.Windows.APMResumeAutomatic} {
		d.app.Event.OnApplicationEvent(e, func(*application.ApplicationEvent) { d.awake.Poke() })
	}
}

// awakeChosen runs once a choice changed (the page or the menu): the
// watcher reads again, and the menu shows the choices.
func (d *desktop) awakeChosen() {
	d.awake.Poke()
	d.showAwake(d.awake.State())
}

// awakeMenu adds the status line (shown only while holding) and the two
// checkboxes to the Termote menu t, kept in it.
func (d *desktop) awakeMenu(t *application.Menu, it *menuItems) {
	a := d.settings.App().Awake
	it.awakeStatus = t.Add("").SetEnabled(false).SetHidden(true)
	it.awakeItem = t.AddCheckbox(d.tr("menu.awake"), a.Enabled()).OnClick(func(*application.Context) { go d.toggleAwake(false) })
	it.awakeBatteryItem = t.AddCheckbox(d.tr("menu.awakeBattery"), a.Battery()).SetEnabled(a.Enabled()).
		OnClick(func(*application.Context) { go d.toggleAwake(true) })
}

// toggleAwake turns one choice over, from what is kept (the menu's own
// check may already have flipped).
func (d *desktop) toggleAwake(battery bool) {
	a := d.settings.App().Awake
	var err error
	if battery {
		on := !a.Battery()
		err = d.settings.SetAwake(nil, &on)
	} else {
		on := !a.Enabled()
		err = d.settings.SetAwake(&on, nil)
	}
	if err != nil {
		log.Printf("awake: cannot save the choice: %v", core.ErrKind(err))
	}
	d.awakeChosen()
}

// awakeLabel is the status line of st: "" while not holding.
func (d *desktop) awakeLabel(st core.AwakeState) string {
	switch {
	case !st.Holding:
		return ""
	case st.Reason == core.AwakeHoldingPending:
		return d.tr("menu.awakePending")
	case st.Working == 1:
		return d.tr("menu.awakeHoldingOne")
	}
	return d.tr("menu.awakeHolding", st.Working)
}

// showAwake shows st and the kept choices in the menu and the tray icon's
// tooltip (with the waiting agents' count, showTooltip).
func (d *desktop) showAwake(st core.AwakeState) {
	if d.awakeItem == nil {
		return
	}
	a := d.settings.App().Awake
	label := d.awakeLabel(st)
	onMainThread(func() {
		for _, it := range d.menus() {
			it.awakeStatus.SetLabel(label)
			it.awakeStatus.SetHidden(label == "")
			it.awakeItem.SetChecked(a.Enabled())
			it.awakeBatteryItem.SetChecked(a.Battery())
			it.awakeBatteryItem.SetEnabled(a.Enabled())
		}
	})
	d.updateMenu()
	d.showTooltip()
}
