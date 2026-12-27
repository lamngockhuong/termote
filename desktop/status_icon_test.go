package main

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// newStatusDesktop is a desktop with macOS's two menus, two targets and no
// native window. The main thread is the caller's.
func newStatusDesktop(t *testing.T) *desktop {
	t.Helper()
	origMain, origAsync, origOS := onMainThread, onMainThreadAsync, currentOS
	origTip, origActivate, origStep := setStatusTooltip, activateApp, mainStep
	t.Cleanup(func() {
		onMainThread, onMainThreadAsync, currentOS = origMain, origAsync, origOS
		setStatusTooltip, activateApp, mainStep = origTip, origActivate, origStep
	})
	onMainThread = func(fn func()) { fn() }
	onMainThreadAsync = func(fn func()) { fn() }
	currentOS = "darwin"
	setStatusTooltip = func(string) bool { return true }
	activateApp = func() {}
	d := &desktop{
		dir: t.TempDir(), settings: core.NewSettingsStore(t.TempDir()), wins: newWindowSet(),
		proxy:   core.NewProxy(core.NewToken(), "wails://localhost", nil),
		targets: []core.Target{core.NativeTarget("termote"), core.WSLTarget("Ubuntu")},
	}
	d.proxy.AppSettings = &core.AppSettingsAPI{Store: d.settings}
	d.feed = core.NewFeed(d.proxy, nil, nil)
	d.answers = core.NewAnswers(d.proxy)
	d.watch = core.NewVersionWatch(nil)
	d.self = core.NewSelfUpdater("2.51.0")
	d.connect = core.NewConnectState()
	d.startAwake()
	d.startWaiting()
	d.addTermoteItems(application.NewMenu(), &d.menuItems, false)
	d.statusMenu()
	return d
}

// itemState is what a menu shows of item.
func itemState(item *application.MenuItem) string {
	if item == nil {
		return "none"
	}
	return fmt.Sprintf("%q checked=%v enabled=%v hidden=%v", item.Label(), item.Checked(), item.Enabled(), item.Hidden())
}

// states is what it's items show, by name: those a menu bar has too.
func (it *menuItems) states() map[string]string {
	m := map[string]string{
		"web": itemState(it.webItem), "version": itemState(it.versionItem), "open web": itemState(it.openWebItem),
		"copy web": itemState(it.copyWebItem), "target": itemState(it.targetMenu), "reload": itemState(it.reloadItem),
		"logs": itemState(it.logsItem), "awake status": itemState(it.awakeStatus), "awake": itemState(it.awakeItem),
		"battery": itemState(it.awakeBatteryItem),
		"count":   itemState(it.waitingItems.count), "more": itemState(it.waitingItems.more),
		"hidden": itemState(it.waitingItems.hidden), "none": itemState(it.waitingItems.none),
	}
	for id, item := range it.targetItems {
		m["target "+id] = itemState(item)
	}
	for i, item := range it.waitingItems.rows {
		m[fmt.Sprintf("row %d", i)] = itemState(item) + it.waitingItems.link(i)
	}
	return m
}

// checkSynced fails when the two menus show an item differently, and returns
// what the status icon's shows.
func checkSynced(t *testing.T, d *desktop, after string) map[string]string {
	t.Helper()
	bar, status := d.menuItems.states(), d.status.states()
	if len(bar) != len(status) {
		t.Fatalf("%s: %d items in the menu bar, %d on the status icon", after, len(bar), len(status))
	}
	for name, want := range bar {
		if status[name] != want {
			t.Errorf("%s: %s: menu bar %s, status icon %s", after, name, want, status[name])
		}
	}
	return status
}

// Only macOS has a status icon, and there it is no tray: closing, hiding and
// the View menu go on as with the Dock alone.
func TestStatusIconIsNoTray(t *testing.T) {
	for goos, want := range map[string]bool{"darwin": true, "windows": false, "linux": false} {
		if useStatusIcon(goos) != want {
			t.Errorf("%s: status icon %v, want %v", goos, !want, want)
		}
	}
	if useTray("darwin", func() bool { return true }) {
		t.Error("macOS has a tray")
	}
	if d := newStatusDesktop(t); d.trayMode || d.tray != nil {
		t.Error("the status icon turned tray mode on")
	}
	if len((&desktop{}).menus()) != 1 {
		t.Error("a second menu without a status icon")
	}
}

// menuShape is m's items in order, submenus indented.
func menuShape(m *application.Menu, indent string) []string {
	var out []string
	for i := 0; m.ItemAt(i) != nil; i++ {
		item := m.ItemAt(i)
		if item.IsSeparator() {
			out = append(out, indent+"---")
			continue
		}
		out = append(out, fmt.Sprintf("%s%s check=%v radio=%v", indent, itemState(item), item.IsCheckbox(), item.IsRadio()))
		if item.IsSubmenu() {
			out = append(out, menuShape(item.GetSubmenu(), indent+"  ")...)
		}
	}
	return out
}

// The status icon's menu has the Windows tray menu's items, in its order.
// Quit names macOS's own key: Cmd+Shift+Q would log the user out.
func TestStatusMenuHasTheTrayItems(t *testing.T) {
	d := newStatusDesktop(t)
	status := menuShape(d.statusMenu(), "")
	if key := d.status.quitItem.GetAccelerator(); !strings.HasSuffix(key, "+Q") || strings.Contains(key, "Shift") {
		t.Errorf("Quit's key on macOS: %q", key)
	}
	if d.menuItems.quitItem != nil || d.menuItems.showItem != nil {
		t.Error("the menu bar's Termote menu got Quit or Open Termote")
	}
	currentOS = "windows"
	tray, items := application.NewMenu(), &menuItems{}
	d.addTermoteItems(tray, items, true)
	want := menuShape(tray, "")
	if strings.Join(status, "\n") != strings.Join(want, "\n") {
		t.Errorf("status icon:\n%s\ntray:\n%s", strings.Join(status, "\n"), strings.Join(want, "\n"))
	}
	if key := items.quitItem.GetAccelerator(); !strings.Contains(key, "Shift") {
		t.Errorf("Quit's key on Windows: %q", key)
	}
	for _, label := range []string{"Open Termote", "Web Access", "Reload", "Quit Termote"} {
		if !strings.Contains(strings.ToLower(strings.Join(status, "\n")), strings.ToLower(label)) {
			t.Errorf("no %s in\n%s", label, strings.Join(status, "\n"))
		}
	}
}

// Every change of an item reaches both menus: the web mode and its addresses,
// the version, the target, keeping awake, the waiting agents, the language.
func TestBothMenusStaySynced(t *testing.T) {
	d := newStatusDesktop(t)
	checkSynced(t, d, "start")

	d.setTarget(d.targets[1], false)
	got := checkSynced(t, d, "target")
	if !strings.Contains(got["target wsl:Ubuntu"], "checked=true") || !strings.Contains(got["target "+d.targets[0].ID], "checked=false") {
		t.Errorf("target: %v", got)
	}

	origStatus := readWebStatus
	t.Cleanup(func() { readWebStatus = origStatus })
	web := core.ServerStatus{Running: true, Status: "ok", Web: true, URLs: core.ServerURLs{Local: "http://127.0.0.1:7680"}}
	readWebStatus = func(context.Context, *core.Backend) (core.ServerStatus, error) { return web, nil }
	d.refreshWeb(context.Background())
	got = checkSynced(t, d, "web on")
	if !strings.Contains(got["web"], "checked=true enabled=true") || !strings.Contains(got["copy web"], "http://127.0.0.1:7680") ||
		!strings.Contains(got["open web"], "enabled=true") {
		t.Errorf("web on: %v", got)
	}
	web = core.ServerStatus{Running: true, Status: "ok"}
	d.refreshWeb(context.Background())
	if got = checkSynced(t, d, "web off"); !strings.Contains(got["web"], "checked=false enabled=true") || !strings.Contains(got["open web"], "enabled=false") {
		t.Errorf("web off: %v", got)
	}

	d.version = "2.51.0"
	setVersionLabel(d, d.version)
	if got = checkSynced(t, d, "version"); !strings.Contains(got["version"], "2.51.0") {
		t.Errorf("version: %s", got["version"])
	}

	d.toggleAwake(true)
	if got = checkSynced(t, d, "battery"); !strings.Contains(got["battery"], "checked=true") {
		t.Errorf("battery: %s", got["battery"])
	}
	d.toggleAwake(false)
	if got = checkSynced(t, d, "awake off"); !strings.Contains(got["awake"], "checked=false") || !strings.Contains(got["battery"], "enabled=false") {
		t.Errorf("awake off: %v", got)
	}
	d.showAwake(core.AwakeState{Supported: true, Holding: true, Working: 2, Reason: core.AwakeHolding})
	if got = checkSynced(t, d, "holding"); !strings.Contains(got["awake status"], "2 agents working") || !strings.Contains(got["awake status"], "hidden=false") {
		t.Errorf("holding: %s", got["awake status"])
	}

	d.showWaiting(twoAgents())
	if got = checkSynced(t, d, "waiting"); !strings.Contains(got["row 0"], "re_viewer") || !strings.Contains(got["row 1"], "/#/s/") {
		t.Errorf("waiting: %v", got)
	}
	// The status icon's block has a title, the menu bar's a submenu.
	if h := d.status.waitingItems.header; h.IsSubmenu() || h.Hidden() || h.Label() != d.waitingItems.header.Label() {
		t.Errorf("title: %s", itemState(h))
	}

	d.proxy.Prefs.Restore("vi")
	d.relabelMenu()
	got = checkSynced(t, d, "language")
	if !strings.Contains(got["reload"], "Tải lại") || !strings.Contains(got["version"], "Phiên bản server 2.51.0") {
		t.Errorf("language: %v", got)
	}
	if d.status.showItem.Label() != "Mở Termote" || d.status.quitItem.Label() != "Thoát Termote" {
		t.Errorf("language: %q %q", d.status.showItem.Label(), d.status.quitItem.Label())
	}
}

// A click on the status icon's Web access flips its own check in Wails: it
// goes back to the menu bar's, and the app comes forward for the question.
func TestStatusWebClicked(t *testing.T) {
	d := newStatusDesktop(t)
	activated := 0
	activateApp = func() { activated++ }
	d.status.webItem.SetChecked(true)
	d.statusWebClicked()
	checkSynced(t, d, "web click")
	if d.status.webItem.Checked() || activated != 1 {
		t.Fatalf("checked %v, activated %d", d.status.webItem.Checked(), activated)
	}
}

// Open Termote and the waiting counts show the app too, which may be hidden.
func TestStatusMenuShowsTheHiddenApp(t *testing.T) {
	d := newStatusDesktop(t)
	var steps []toggleStep
	mainStep = func(_ *desktop, s toggleStep) { steps = append(steps, s) }
	d.showFromMenu(d.status)
	d.status.waitingItems.show()
	if len(steps) != 2 || steps[0] != stepShow || steps[1] != stepShow {
		t.Fatalf("%v", steps)
	}
	// The other menus keep showing the window alone (none here).
	d.showFromMenu(&d.menuItems)
	if len(steps) != 2 {
		t.Fatalf("%v", steps)
	}
}

// The status icon's tooltip is the tray icon's; the first one waits for the
// icon.
func TestStatusTooltip(t *testing.T) {
	d := newStatusDesktop(t)
	var tips []string
	setStatusTooltip = func(s string) bool {
		tips = append(tips, s)
		return len(tips) > 1
	}
	d.startStatusTooltip()
	if len(tips) != 2 || tips[1] != "Termote" {
		t.Fatalf("%q", tips)
	}
	d.showWaiting(core.WaitingList{Total: 2})
	if got := tips[len(tips)-1]; got != "Termote: 2 agents waiting" || got != d.tooltip() {
		t.Fatalf("%q", got)
	}
}

// A click opens the menu: the icon has no click handler of its own, and the
// linked Wails then shows the menu natively.
func TestStatusIconClickOpensTheMenu(t *testing.T) {
	b, err := os.ReadFile("status_icon.go")
	if err != nil {
		t.Fatal(err)
	}
	add := funcBody(t, string(b), "func (d *desktop) addStatusIcon(")
	if strings.Contains(add, ".OnClick(") || !strings.Contains(add, ".SetTemplateIcon(statusIcon)") || !strings.Contains(add, ".SetMenu(") {
		t.Errorf("the status icon is made another way: %s", add)
	}
	click := funcBody(t, linkedWails(t, "systemtray_darwin_shared.go"), "func systrayPreClick(")
	if !strings.Contains(click, "systemTray.parent.clickHandler == nil") || !strings.Contains(click, "return 1") {
		t.Error("the linked Wails no longer opens the menu on a click without a handler")
	}
}

// The icon is a template: black with an alpha, twice the menu bar's 22 points,
// some of it see-through and some of it not.
func TestStatusIconIsATemplate(t *testing.T) {
	b, err := os.ReadFile("build/darwin/menu-bar-icon.png")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if s := img.Bounds().Size(); s.X != 44 || s.Y != 44 {
		t.Fatalf("%v", s)
	}
	clear, solid := 0, 0
	for y := range 44 {
		for x := range 44 {
			r, g, b, a := img.At(x, y).RGBA()
			if r|g|b != 0 {
				t.Fatalf("a colour at %d,%d", x, y)
			}
			switch a {
			case 0:
				clear++
			case 0xffff:
				solid++
			}
		}
	}
	if clear < 400 || solid < 400 {
		t.Fatalf("%d clear, %d solid pixels", clear, solid)
	}
}

// allStates is what every Termote menu shows, with an icon menu's own items.
func (d *desktop) allStates() string {
	var out []string
	for _, it := range d.menus() {
		items := it.states()
		for i, item := range it.waitingItems.rows {
			// Without its link, which is no part of the native item.
			items[fmt.Sprintf("row %d", i)] = itemState(item)
		}
		out = append(out, fmt.Sprint(items), itemState(it.showItem), itemState(it.quitItem), itemState(it.waitingItems.header))
	}
	return strings.Join(out, "\n")
}

// changesOnMainThread runs op on a goroutine of its own, as the watchers and
// connections do, with the test as the main thread, and fails when an item
// changed outside what op handed to that thread. What op does not wait for
// runs before the next thing it waits for, or at its end.
func changesOnMainThread(t *testing.T, d *desktop, name string, op func()) (waited int) {
	t.Helper()
	type job struct {
		fn   func()
		done chan struct{}
	}
	jobs, ended := make(chan job), make(chan struct{})
	var mu sync.Mutex
	var async []func()
	onMainThreadAsync = func(fn func()) { mu.Lock(); async = append(async, fn); mu.Unlock() }
	onMainThread = func(fn func()) { j := job{fn, make(chan struct{})}; jobs <- j; <-j.done }
	before := d.allStates()
	start := before
	// op waits meanwhile, or ended: reading the items races with nothing.
	check := func() {
		t.Helper()
		if now := d.allStates(); now != before {
			t.Errorf("%s changed an item off the main thread:\n%s\nwas\n%s", name, now, before)
		}
	}
	runAsync := func() {
		mu.Lock()
		fns := async
		async = nil
		mu.Unlock()
		for _, fn := range fns {
			fn()
		}
	}
	go func() { defer close(ended); op() }()
	for running := true; running; {
		select {
		case j := <-jobs:
			check()
			runAsync()
			waited++
			// Called on the main thread, onMainThread runs at once.
			hand := onMainThread
			onMainThread = func(fn func()) { fn() }
			j.fn()
			onMainThread = hand
			before = d.allStates()
			close(j.done)
		case <-ended:
			check()
			runAsync()
			running = false
		}
	}
	if d.allStates() == start {
		t.Errorf("%s changed no item", name)
	}
	return waited
}

// A menu's native items are freed and made again on the main thread
// (Menu.Update), so an item changed on another one can crash the app: every
// change is made on the main thread, with and without a status icon.
func TestMenuItemsChangeOnTheMainThread(t *testing.T) {
	origStatus := readWebStatus
	t.Cleanup(func() { readWebStatus = origStatus })
	readWebStatus = func(context.Context, *core.Backend) (core.ServerStatus, error) {
		return core.ServerStatus{Running: true, Status: "ok", Web: true, URLs: core.ServerURLs{Local: "http://127.0.0.1:7680"}}, nil
	}
	for _, icon := range []bool{true, false} {
		d := newStatusDesktop(t)
		if !icon {
			d.status = nil
		}
		// At start the main loop does not run yet: a wait for it would
		// never end.
		if n := changesOnMainThread(t, d, "the target", func() { d.setTarget(d.targets[1], false) }); n != 0 {
			t.Errorf("setTarget waited %d times for the main thread before the app runs", n)
		}
		if !d.targetItems["wsl:Ubuntu"].Checked() {
			t.Error("the target is not checked")
		}
		changesOnMainThread(t, d, "the web mode", func() { d.refreshWeb(context.Background()) })
		changesOnMainThread(t, d, "the version", func() { setVersionLabel(d, "2.51.0") })
		changesOnMainThread(t, d, "keeping awake", func() {
			d.showAwake(core.AwakeState{Supported: true, Holding: true, Working: 2, Reason: core.AwakeHolding})
		})
		changesOnMainThread(t, d, "a choice of keeping awake", func() { d.toggleAwake(true) })
		changesOnMainThread(t, d, "the waiting agents", func() { d.showWaiting(twoAgents()) })
		changesOnMainThread(t, d, "the language", func() { d.proxy.Prefs.Restore("vi"); d.relabelMenu() })
		if icon {
			d.status.webItem.SetChecked(false)
			changesOnMainThread(t, d, "a click on web access", d.statusWebClicked)
		}
	}
}
