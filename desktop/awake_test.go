package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func newAwakeDesktop(t *testing.T) *desktop {
	t.Helper()
	orig := onMainThread
	t.Cleanup(func() { onMainThread = orig })
	onMainThread = func(fn func()) { fn() }
	token := core.NewToken()
	d := &desktop{proxy: core.NewProxy(token, "wails://localhost", nil), settings: core.NewSettingsStore(t.TempDir()), wins: newWindowSet()}
	d.proxy.AppSettings = &core.AppSettingsAPI{Store: d.settings}
	d.feed = core.NewFeed(d.proxy, nil, nil)
	d.startAwake()
	d.awakeMenu(application.NewMenu(), &d.menuItems)
	return d
}

// The watcher reads the settings' choices and answers the route; the feed's
// events reach it.
func TestStartAwake(t *testing.T) {
	d := newAwakeDesktop(t)
	if d.awake == nil || d.proxy.AppSettings.Awake == nil || d.proxy.AppSettings.OnAwake == nil || d.feed.OnEvent == nil {
		t.Fatal("not wired")
	}
	if st := d.proxy.AppSettings.Awake(); st.Holding {
		t.Fatalf("%+v", st)
	}
}

// The menu shows the kept choices; a click turns one over and keeps it;
// the battery choice is locked while the first is off.
func TestAwakeMenuToggles(t *testing.T) {
	d := newAwakeDesktop(t)
	if !d.awakeItem.Checked() || d.awakeBatteryItem.Checked() || !d.awakeBatteryItem.Enabled() {
		t.Fatal("defaults")
	}
	if !d.awakeStatus.Hidden() || d.awakeStatus.Enabled() {
		t.Fatal("status line shown while not holding")
	}
	d.toggleAwake(false)
	if a := d.settings.App().Awake; a.Enabled() {
		t.Fatal("not kept off")
	}
	d.showAwake(d.awake.State())
	if d.awakeItem.Checked() || d.awakeBatteryItem.Enabled() {
		t.Fatal("menu not following")
	}
	d.toggleAwake(false)
	d.toggleAwake(true)
	d.showAwake(d.awake.State())
	if a := d.settings.App().Awake; !a.Enabled() || !a.Battery() {
		t.Fatalf("kept %+v", a)
	}
	if !d.awakeItem.Checked() || !d.awakeBatteryItem.Checked() || !d.awakeBatteryItem.Enabled() {
		t.Fatal("menu not following")
	}
	d.toggleAwake(true)
	if d.settings.App().Awake.Battery() {
		t.Fatal("battery not turned off")
	}
}

// The status line counts the working agents in the page's language, and is
// hidden while not holding.
func TestShowAwake(t *testing.T) {
	d := newAwakeDesktop(t)
	d.showAwake(core.AwakeState{Supported: true, Holding: true, Working: 1, Reason: core.AwakeHolding})
	if d.awakeStatus.Hidden() || d.awakeStatus.Label() != "Keeping this computer awake: 1 agent working" {
		t.Fatalf("%q", d.awakeStatus.Label())
	}
	d.showAwake(core.AwakeState{Supported: true, Holding: true, Working: 3, Reason: core.AwakeHolding})
	if d.awakeStatus.Label() != "Keeping this computer awake: 3 agents working" {
		t.Fatalf("%q", d.awakeStatus.Label())
	}
	d.showAwake(core.AwakeState{Supported: true, Holding: true, Reason: core.AwakeHoldingPending})
	if d.awakeStatus.Hidden() || d.awakeStatus.Label() != "Keeping this computer awake: more work is about to run" {
		t.Fatalf("%q", d.awakeStatus.Label())
	}
	d.showAwake(core.AwakeState{Supported: true, Reason: core.AwakeNoAgents})
	if !d.awakeStatus.Hidden() {
		t.Fatal("shown while not holding")
	}
	// Without the menu built, nothing to show.
	(&desktop{}).showAwake(core.AwakeState{Holding: true})
}

// A change of language relabels the two choices.
func TestAwakeMenuRelabel(t *testing.T) {
	d := newAwakeDesktop(t)
	d.versionItem = application.NewMenu().Add("")
	d.proxy.Prefs.OnLocale = d.relabelMenu
	r := httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"locale":"vi"}`))
	r.Header.Set(core.TokenHeader, d.proxy.Token())
	w := httptest.NewRecorder()
	d.proxy.Middleware(http.NotFoundHandler()).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("prefs: %d %s", w.Code, w.Body)
	}
	if d.awakeItem.Label() != "Không cho máy ngủ khi agent đang làm việc" || d.awakeBatteryItem.Label() != "Cả khi dùng pin" {
		t.Fatalf("%q %q", d.awakeItem.Label(), d.awakeBatteryItem.Label())
	}
	if d.awakeLabel(core.AwakeState{Holding: true, Working: 2}) != "Đang giữ máy không ngủ: 2 agent đang làm việc" {
		t.Fatal(d.awakeLabel(core.AwakeState{Holding: true, Working: 2}))
	}
	if got := d.awakeLabel(core.AwakeState{Holding: true, Reason: core.AwakeHoldingPending}); got != "Đang giữ máy không ngủ: còn việc sắp chạy tiếp" {
		t.Fatal(got)
	}
}

// quit lets go before the app quits.
func TestQuitStopsAwake(t *testing.T) {
	td := newTestDesktop(t)
	td.settings = core.NewSettingsStore(t.TempDir())
	td.proxy.AppSettings = &core.AppSettingsAPI{Store: td.settings}
	td.feed = core.NewFeed(td.proxy, nil, nil)
	td.startAwake()
	td.quit()
	if td.quits.Load() != 1 {
		t.Fatal("not quit")
	}
}
