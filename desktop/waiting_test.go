package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func newWaitingDesktop(t *testing.T, tray bool) (*desktop, *application.Menu) {
	t.Helper()
	origMain, origOS := onMainThread, currentOS
	t.Cleanup(func() { onMainThread, currentOS = origMain, origOS })
	onMainThread = func(fn func()) { fn() }
	currentOS = "linux"
	d := &desktop{proxy: core.NewProxy(core.NewToken(), "wails://localhost", nil), settings: core.NewSettingsStore(t.TempDir()), wins: newWindowSet()}
	d.feed = core.NewFeed(d.proxy, nil, nil)
	d.startWaiting()
	m := application.NewMenu()
	d.addWaitingMenu(m, &d.menuItems, tray)
	return d, m
}

func twoAgents() core.WaitingList {
	return core.WaitingList{Total: 5, Named: true, Hidden: 2, More: 1, Agents: []core.WaitingAgent{
		{Name: "re_viewer", Group: "proj", Tab: "main", Blocked: true, Link: "/#/s/%241/%401/%252"},
		{Group: "proj", Tab: "main", Link: "/#/s/%241/%401/%251"},
	}}
}

// What the items show: rows named as notifications are, with each OS's
// access key mark doubled; the counts; a tray's title only while it names.
func TestViewWaiting(t *testing.T) {
	v := viewWaiting("en", "linux", twoAgents(), true)
	if v.header != "Waiting Agents (5)" || v.headerHidden || v.none || v.count != "" || v.more != "1 more…" || v.hidden != "2 in hidden workspaces" {
		t.Fatalf("%+v", v)
	}
	if strings.Join(v.rows, "|") != "re__viewer · proj / main — needs you|Agent · proj / main — finished" || v.links[1] != "/#/s/%241/%401/%251" {
		t.Fatalf("%q %q", v.rows, v.links)
	}
	// Nobody named yet: the count alone; the menu bar's submenu keeps its
	// item.
	unnamed := core.WaitingList{Total: 1}
	if v := viewWaiting("vi", "windows", unnamed, true); !v.headerHidden || v.count != "1 agent đang chờ" || len(v.rows) != 0 {
		t.Fatalf("%+v", v)
	}
	if v := viewWaiting("en", "darwin", core.WaitingList{Total: 3}, false); v.headerHidden || v.header != "Waiting Agents (3)" || v.count != "3 agents waiting" {
		t.Fatalf("%+v", v)
	}
	if v := viewWaiting("en", "darwin", core.WaitingList{}, true); !v.none || !v.headerHidden || v.count != "" {
		t.Fatalf("%+v", v)
	}
	if waitingCount("en", 0) != "" {
		t.Fatal("count of none")
	}
}

// The tray's block: rows shown and hidden as the list changes; a click on
// a row opens its link, the count lines show the main window.
func TestShowWaitingTray(t *testing.T) {
	d, _ := newWaitingDesktop(t, true)
	m := d.waitingItems
	var opened []string
	shown := 0
	m.open = func(link string) { opened = append(opened, link) }
	m.show = func() { shown++ }
	if !m.header.Hidden() || m.header.Enabled() || m.none.Hidden() || m.none.Enabled() || !m.rows[0].Hidden() {
		t.Fatal("initial state")
	}
	d.showWaiting(twoAgents())
	if m.header.Hidden() || m.header.Label() != "Waiting Agents (5)" || m.none.Hidden() == false {
		t.Fatalf("header %q", m.header.Label())
	}
	if m.rows[0].Hidden() || m.rows[0].Label() != "re__viewer · proj / main — needs you" || m.rows[1].Hidden() || !m.rows[2].Hidden() {
		t.Fatalf("rows %q %q", m.rows[0].Label(), m.rows[1].Label())
	}
	if m.more.Hidden() || m.hidden.Hidden() || !m.count.Hidden() {
		t.Fatal("counts")
	}
	m.click(1)
	m.click(5)
	if len(opened) != 1 || opened[0] != "/#/s/%241/%401/%251" {
		t.Fatalf("%q", opened)
	}
	m.show()
	// Fewer agents: the rows left over hide and open nothing.
	d.showWaiting(core.WaitingList{Total: 1, Named: true, Agents: twoAgents().Agents[:1]})
	if !m.rows[1].Hidden() || !m.more.Hidden() || !m.hidden.Hidden() {
		t.Fatal("not hidden")
	}
	m.click(1)
	if len(opened) != 1 {
		t.Fatal("a hidden row opened")
	}
	// None waits.
	d.showWaiting(core.WaitingList{})
	if m.none.Hidden() || !m.header.Hidden() || !m.rows[0].Hidden() {
		t.Fatal("none")
	}
	if shown != 1 {
		t.Fatal(shown)
	}
}

// In a menu bar, a submenu whose item counts; the language follows the
// page's.
func TestShowWaitingMenuBar(t *testing.T) {
	d, menu := newWaitingDesktop(t, false)
	m := d.waitingItems
	if m.header == nil || !m.header.IsSubmenu() || menu.FindByLabel("Waiting Agents (0)") != m.header {
		t.Fatal("no submenu")
	}
	d.versionItem = application.NewMenu().Add("")
	d.proxy.Prefs.OnLocale = d.relabelMenu
	r := httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"locale":"vi"}`))
	r.Header.Set(core.TokenHeader, d.proxy.Token())
	w := httptest.NewRecorder()
	d.proxy.Middleware(http.NotFoundHandler()).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("prefs: %d", w.Code)
	}
	if m.header.Label() != "Agent đang chờ (0)" || m.none.Label() != "Không có agent nào đang chờ" || m.header.Hidden() {
		t.Fatalf("%q %q", m.header.Label(), m.none.Label())
	}
	d.showWaiting(core.WaitingList{Total: 2})
	if m.count.Hidden() || m.count.Label() != "2 agent đang chờ" || m.header.Label() != "Agent đang chờ (2)" || !m.rows[0].Hidden() {
		t.Fatalf("%q", m.count.Label())
	}
	// Without the menu built, nothing to show.
	(&desktop{}).showWaiting(core.WaitingList{Total: 1})
}

// The page's post of the hidden workspaces rebuilds the list; a change of
// target or a page that ends forgets them; the feed's target events reach
// the watcher.
func TestStartWaiting(t *testing.T) {
	d, _ := newWaitingDesktop(t, true)
	if d.waiting == nil || d.proxy.Prefs.OnHidden == nil || d.feed.OnTargetEvent == nil {
		t.Fatal("not wired")
	}
	r := httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"hidden":[]}`))
	r.Header.Set(core.TokenHeader, d.proxy.Token())
	d.proxy.Middleware(http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), r)
	if !d.proxy.Prefs.HiddenKnown() {
		t.Fatal("not known")
	}
	td := &fakeWindow{id: 1}
	d.wins.setMain(td)
	d.pageEnded(2)
	if !d.proxy.Prefs.HiddenKnown() {
		t.Fatal("another window's page forgot them")
	}
	d.pageEnded(1)
	if d.proxy.Prefs.HiddenKnown() {
		t.Fatal("the main page's end kept them")
	}
	d.proxy.Middleware(http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), r)
	d.forgetWaiting()
	if d.proxy.Prefs.HiddenKnown() || d.waiting.List().Total != 0 {
		t.Fatal("not forgotten")
	}
	(&desktop{}).forgetWaiting()
	(&desktop{wins: newWindowSet()}).pageEnded(1)
}

// The tooltip adds the count of waiting agents to the hold's line, never a
// name.
func TestTooltip(t *testing.T) {
	if got := (&desktop{}).tooltip(); got != "Termote" {
		t.Fatal(got)
	}
	d, _ := newWaitingDesktop(t, true)
	d.showTooltip() // no tray icon here: nothing to set
	if got := d.tooltip(); got != "Termote" {
		t.Fatal(got)
	}
	d.feed = core.NewFeed(d.proxy, nil, nil)
	d.proxy.AppSettings = &core.AppSettingsAPI{Store: d.settings}
	d.startAwake()
	if got := d.tooltip(); got != "Termote" {
		t.Fatal(got)
	}
	d.showWaiting(core.WaitingList{Total: 2})
	if got := d.tooltip(); got != "Termote: 2 agents waiting" {
		t.Fatal(got)
	}
	if got := d.tooltipOf(d.awakeLabel(core.AwakeState{Holding: true, Working: 1}), 1); got != "Termote: Keeping this computer awake: 1 agent working · 1 agent waiting" {
		t.Fatal(got)
	}
}
