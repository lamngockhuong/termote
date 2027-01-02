package main

import (
	"strings"
	"sync"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// The waiting agents of the target's server in the Termote menu
// (internal/core/waiting.go): in an icon's menu (the tray icon's, macOS's
// status icon's), a block right under Open Termote; in a menu bar (macOS,
// Linux without a tray host), a submenu of the Termote menu. A row opens its
// pane as a notification's click does; the count lines open the main window.
// The icon's tooltip adds the count, never a name.

// waitingMenu holds the items the list fills: made once, then relabelled
// and shown or hidden, so the menu keeps its shape.
type waitingMenu struct {
	// header: in an icon's menu (tray), the title line; in a menu bar, the
	// submenu's item.
	header *application.MenuItem
	rows   [core.WaitingMax]*application.MenuItem
	// count stands alone while no agent may be named; more and hidden count
	// the agents without a row; none tells that none waits.
	count, more, hidden, none *application.MenuItem
	tray                      bool
	// open opens a row's link (desktop.open); show the main window.
	open func(link string)
	show func()

	mu    sync.Mutex
	links [core.WaitingMax]string
	// total is the count shown, for the tooltip.
	total int
}

// link is row i's link, "" when it shows none.
func (m *waitingMenu) link(i int) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.links[i]
}

// click opens row i's pane, through ValidLink as a notification's click.
func (m *waitingMenu) click(i int) {
	if link := m.link(i); link != "" {
		m.open(link)
	}
}

// waitingView is what the items show for a list.
type waitingView struct {
	header       string
	headerHidden bool
	rows         []string
	links        []string
	count        string
	more         string
	hidden       string
	none         bool
}

// viewWaiting is what the items show for l, in lang, the names written as
// goos's menus show them. A tray's title line is hidden while it names
// nobody.
func viewWaiting(lang, goos string, l core.WaitingList, tray bool) waitingView {
	v := waitingView{header: core.NativeText(lang, "menu.waiting", l.Total), none: l.Total == 0}
	v.headerHidden = tray && (l.Total == 0 || !l.Named)
	for _, a := range l.Agents {
		v.rows = append(v.rows, core.MenuLabel(goos, core.WaitingLabel(lang, a)))
		v.links = append(v.links, a.Link)
	}
	if !l.Named && l.Total > 0 {
		v.count = waitingCount(lang, l.Total)
	}
	if l.More > 0 {
		v.more = core.NativeText(lang, "menu.waitingMore", l.More)
	}
	if l.Hidden > 0 {
		v.hidden = core.NativeText(lang, "menu.waitingHidden", l.Hidden)
	}
	return v
}

// waitingCount is "N agents waiting" in lang, "" for none.
func waitingCount(lang string, n int) string {
	switch {
	case n < 1:
		return ""
	case n == 1:
		return core.NativeText(lang, "menu.waitingTooltipOne")
	}
	return core.NativeText(lang, "menu.waitingTooltip", n)
}

// startWaiting makes the watcher of the current target and wires it to the
// feed and the page's word on the hidden workspaces.
func (d *desktop) startWaiting() {
	d.waiting = core.NewWaitingWatcher(d.proxy.Prefs, d.current)
	d.waiting.OnChange = func(l core.WaitingList) { go d.showWaiting(l) }
	d.proxy.Prefs.OnHidden = d.waiting.Rebuild
	d.feed.OnTargetEvent = d.waiting.OnFeedEvent
}

// forgetWaiting empties the list and names nobody until the page posts
// the hidden workspaces again: the target changed or cannot be reached.
func (d *desktop) forgetWaiting() {
	d.forgetHidden()
	d.resetWaiting()
}

// forgetHidden drops the page's word on its hidden workspaces.
func (d *desktop) forgetHidden() {
	if d.proxy != nil {
		d.proxy.Prefs.ForgetHidden()
	}
}

// resetWaiting drops the agents read as waiting.
func (d *desktop) resetWaiting() {
	if d.waiting != nil {
		d.waiting.Reset()
	}
}

// pageEnded tells that window id's page ended or reloads: the main window's
// page posts the hidden workspaces again once it loaded.
func (d *desktop) pageEnded(id uint) {
	if d.proxy != nil && d.wins.isMain(id) {
		d.proxy.Prefs.ForgetHidden()
	}
}

// addWaitingMenu adds the waiting agents' items to the Termote menu t, kept
// in it: at its top level with tray (an icon's menu), else as a submenu.
func (d *desktop) addWaitingMenu(t *application.Menu, it *menuItems, tray bool) {
	m := &waitingMenu{tray: tray, open: d.open, show: func() { d.showFromMenu(it) }}
	label := d.tr("menu.waiting", 0)
	in := t
	if tray {
		m.header = t.Add(label).SetEnabled(false).SetHidden(true)
	} else {
		in = t.AddSubmenu(label)
		m.header = t.FindByLabel(label)
	}
	for i := range m.rows {
		m.rows[i] = in.Add("").SetHidden(true).OnClick(func(*application.Context) { m.click(i) })
	}
	show := func(*application.Context) { m.show() }
	m.count = in.Add("").SetHidden(true).OnClick(show)
	m.more = in.Add("").SetHidden(true).OnClick(show)
	m.hidden = in.Add("").SetHidden(true).OnClick(show)
	m.none = in.Add(d.tr("menu.waitingNone")).SetEnabled(false)
	it.waitingItems = m
}

// showWaiting shows l in every Termote menu and the icon's tooltip.
func (d *desktop) showWaiting(l core.WaitingList) {
	if d.waitingItems == nil {
		return
	}
	for _, it := range d.menus() {
		it.waitingItems.fill(d.lang(), l)
	}
	d.updateMenu()
	d.showTooltip()
}

// fill shows l, in lang, on m's items.
func (m *waitingMenu) fill(lang string, l core.WaitingList) {
	v := viewWaiting(lang, currentOS, l, m.tray)
	m.mu.Lock()
	m.total = l.Total
	for i := range m.links {
		m.links[i] = ""
		if i < len(v.links) {
			m.links[i] = v.links[i]
		}
	}
	m.mu.Unlock()
	none := core.NativeText(lang, "menu.waitingNone")
	onMainThread(func() {
		if m.header != nil {
			m.header.SetLabel(v.header)
			m.header.SetHidden(v.headerHidden)
		}
		for i, item := range m.rows {
			label := ""
			if i < len(v.rows) {
				label = v.rows[i]
			}
			item.SetLabel(label)
			item.SetHidden(label == "")
		}
		for _, x := range []struct {
			item  *application.MenuItem
			label string
		}{{m.count, v.count}, {m.more, v.more}, {m.hidden, v.hidden}} {
			x.item.SetLabel(x.label)
			x.item.SetHidden(x.label == "")
		}
		m.none.SetLabel(none)
		m.none.SetHidden(!v.none)
	})
}

// showTooltip sets the tooltip of the tray icon, or of macOS's status icon.
func (d *desktop) showTooltip() {
	if d.tray != nil {
		d.tray.SetTooltip(d.tooltip())
	}
	if d.status != nil {
		d.showStatusTooltip()
	}
}

// tooltip is the icon's tooltip, from the hold's state and the count
// of waiting agents shown.
func (d *desktop) tooltip() string {
	awake, total := "", 0
	if d.awake != nil {
		awake = d.awakeLabel(d.awake.State())
	}
	if m := d.waitingItems; m != nil {
		m.mu.Lock()
		total = m.total
		m.mu.Unlock()
	}
	return d.tooltipOf(awake, total)
}

// tooltipOf is the tooltip with the hold's status line awake ("" while not
// holding) and waiting agents waiting: never a name.
func (d *desktop) tooltipOf(awake string, waiting int) string {
	var parts []string
	for _, s := range []string{awake, waitingCount(d.lang(), waiting)} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return "Termote"
	}
	return d.tr("tray.tooltipAwake", strings.Join(parts, " · "))
}
