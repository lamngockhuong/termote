package main

import "github.com/wailsapp/wails/v3/pkg/application"

// macOS's App, Edit and Window menus are Wails' (Menu.AddRole), with English
// labels. An item does what its role says: the native selector, the shortcut
// and, for Services and Window, the menu macOS fills come from the role, never
// from the label. So the labels are changed, and the three items Wails gives
// no native selector get what macOS does for them (fixMacRoles). The App menu
// has no label of its own here: macOS shows the app's name.
//
// The native menu bar is built once and then changed in place, never rebuilt
// (showMenuBar): NSApp keeps the first Services menu it is given and ignores
// any later one, and the items macOS adds to Edit (AutoFill, Start Dictation,
// Emoji & Symbols) go into the menu that is there at the start only.

// macItem is an item of those menus and the key of its text.
type macItem struct {
	item *application.MenuItem
	key  string
}

// macRoles are the roles of the items in those menus with the keys of their
// texts; a test fails when Wails adds one that is not here.
var macRoles = []struct {
	role application.Role
	key  string
}{
	{application.About, "mac.about"},
	{application.ServicesMenu, "mac.services"},
	{application.Hide, "mac.hide"},
	{application.HideOthers, "mac.hideOthers"},
	{application.ShowAll, "mac.showAll"},
	{application.Quit, "menu.quit"},

	{application.EditMenu, "mac.edit"},
	{application.Undo, "mac.undo"},
	{application.Redo, "mac.redo"},
	{application.Cut, "mac.cut"},
	{application.Copy, "mac.copy"},
	{application.Paste, "mac.paste"},
	{application.PasteAndMatchStyle, "mac.pasteMatch"},
	{application.Delete, "mac.delete"},
	{application.SelectAll, "mac.selectAll"},
	{application.SpeechMenu, "mac.speech"},
	{application.StartSpeaking, "mac.startSpeaking"},
	{application.StopSpeaking, "mac.stopSpeaking"},

	{application.WindowMenu, "mac.window"},
	{application.Minimise, "mac.minimize"},
	{application.Zoom, "mac.zoom"},
	{application.BringAllToFront, "mac.front"},
}

// fixMacRoles gives Show All, Bring All to Front and Paste and Match Style in
// m an action: Wails' menus use roles without a native selector for them, so
// choosing one did nothing. For the first two Wails has another role with the
// selector; for the third it has none, so the app sends it. Before the native
// items are made, which read the role then.
func fixMacRoles(m *application.Menu) {
	for _, r := range []struct{ from, to application.Role }{
		{application.UnHide, application.ShowAll},
		{application.Front, application.BringAllToFront},
	} {
		if item := m.FindByRole(r.from); item != nil {
			item.SetRole(r.to)
		}
	}
	if item := m.FindByRole(application.PasteAndMatchStyle); item != nil {
		item.OnClick(func(*application.Context) { onMainThread(pasteAsPlainText) })
	}
}

// nameMacMenus gives the items of those menus in m the words of the page's
// language, and keeps them for relabelMenu.
func (d *desktop) nameMacMenus(m *application.Menu) {
	d.macItems = nil
	for _, r := range macRoles {
		if item := m.FindByRole(r.role); item != nil {
			item.SetLabel(d.tr(r.key))
			d.macItems = append(d.macItems, macItem{item, r.key})
		}
	}
}
