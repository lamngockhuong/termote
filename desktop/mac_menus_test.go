package main

import (
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// menuRows are m's items in order, those of its submenus after each.
func menuRows(m *application.Menu) (items []*application.MenuItem) {
	for i := 0; m.ItemAt(i) != nil; i++ {
		item := m.ItemAt(i)
		items = append(items, item)
		if item.GetSubmenu() != nil {
			items = append(items, menuRows(item.GetSubmenu())...)
		}
	}
	return items
}

// wailsMacMenus are macOS's three menus as Wails makes them.
func wailsMacMenus() *application.Menu {
	return application.NewMenu().AddRole(application.AppMenu).AddRole(application.EditMenu).AddRole(application.WindowMenu)
}

// macOS's App, Edit and Window menus keep Wails' items, order, roles and
// shortcuts, in Wails' own words in English; every item takes the page's
// language, again when it changes. Wails' App menu needs an application, which
// a process has one of: the test runs in a process of its own.
func TestMacMenusSpeakPageLanguage(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	const child = "TERMOTE_TEST_MAC_MENUS"
	if os.Getenv(child) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMacMenusSpeakPageLanguage$")
		cmd.Env = append(os.Environ(), child+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	onMainThread = func(fn func()) { fn() }
	d := &desktop{proxy: core.NewProxy(core.NewToken(), "wails://localhost", nil), wins: newWindowSet()}
	d.app = application.New(application.Options{Name: "Termote"})
	m, plain := wailsMacMenus(), menuRows(wailsMacMenus())
	fixMacRoles(m)
	d.nameMacMenus(m)
	rows := menuRows(m)
	if len(rows) != len(plain) || len(d.macItems) != len(macRoles) {
		t.Fatalf("%d items, Wails %d; %d of %d roles found", len(rows), len(plain), len(d.macItems), len(macRoles))
	}
	named := map[*application.MenuItem]string{}
	for i, r := range macRoles {
		if d.macItems[i].item != m.FindByRole(r.role) {
			t.Errorf("%s is not the item of its role", r.key)
		}
		named[d.macItems[i].item] = r.key
	}
	check := func(lang string) {
		t.Helper()
		for i, item := range rows {
			if item.GetAccelerator() != plain[i].GetAccelerator() || item.IsSeparator() != plain[i].IsSeparator() || item.Enabled() != plain[i].Enabled() {
				t.Errorf("%s: %q differs from Wails' %q by more than its label", lang, item.Label(), plain[i].Label())
			}
			key := named[item]
			switch {
			case item.IsSeparator():
			case key == "":
				// The App menu itself, which macOS names after the app.
				if i != 0 || item.Label() != "Termote" {
					t.Errorf("%s: %q has no text of the app", lang, item.Label())
				}
			case item.Label() != core.NativeText(lang, key):
				t.Errorf("%s: %s says %q", lang, key, item.Label())
			case lang == "en" && item.Label() != plain[i].Label():
				t.Errorf("%s says %q, Wails %q", key, item.Label(), plain[i].Label())
			case lang == "vi" && item.Label() == plain[i].Label():
				t.Errorf("%s is English in Vietnamese: %q", key, item.Label())
			}
		}
	}
	check("en")
	d.proxy.Prefs.Restore("vi")
	d.relabelMenu()
	check("vi")
	d.proxy.Prefs.Restore("en")
	d.relabelMenu()
	check("en")

	// The roles without a native selector are gone: choosing them did nothing.
	for _, role := range []application.Role{application.UnHide, application.Front} {
		if item := m.FindByRole(role); item != nil {
			t.Errorf("%q has a role without an action", item.Label())
		}
	}
}

// Show All and Bring All to Front take the roles the linked Wails has a
// selector for; Paste and Match Style has none there, so the app's own click
// sends it. Once Wails gives it one, the click never runs and can go.
func TestWailsSelectorsOfMacRoles(t *testing.T) {
	src := linkedWails(t, "menuitem_selectors_darwin.go")
	for role, selector := range map[string]string{"ShowAll": "unhideAllApplications:", "BringAllToFront": "arrangeInFront:"} {
		if !regexp.MustCompile(`(?m)^\s*` + role + `:\s*"` + selector + `"`).MatchString(src) {
			t.Errorf("the linked Wails has no selector %s for the role %s: its menu item does nothing", selector, role)
		}
	}
	if regexp.MustCompile(`(?m)^\s*PasteAndMatchStyle:`).MatchString(src) {
		t.Error("the linked Wails has a selector for PasteAndMatchStyle: drop the click fixMacRoles gives it")
	}
}

// A change of the menu bar goes through showMenuBar, which on macOS never
// rebuilds the native menu: a rebuild takes Services from macOS and drops
// what macOS added to Edit.
func TestMenuBarChangesInPlaceOnMacOS(t *testing.T) {
	origMain, origShow := onMainThread, showMenuBar
	t.Cleanup(func() { onMainThread, showMenuBar = origMain, origShow })
	onMainThread = func(fn func()) { fn() }
	var shown []*application.Menu
	showMenuBar = func(m *application.Menu) { shown = append(shown, m) }
	d := &desktop{menuBar: application.NewMenu()}
	d.updateMenu()
	if len(shown) != 1 || shown[0] != d.menuBar {
		t.Fatalf("showMenuBar got %v, want the menu bar once", shown)
	}
	src, err := os.ReadFile("mac_menus_darwin.go")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`\.Update\(\)|\.Menu\.Set\(`).Match(src) {
		t.Error("macOS's menu bar is rebuilt: change its items in place")
	}
}
