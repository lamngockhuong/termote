package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// The menu bar shows the title of a submenu, not that of the item holding it,
// and Wails' SetLabel changes the item's only.
static void termote_sync_menu_titles(void) {
	for (NSMenuItem *item in [[NSApp mainMenu] itemArray]) {
		NSMenu *menu = item.submenu;
		if (menu != nil && ![menu.title isEqualToString:item.title]) menu.title = item.title;
	}
}

// Sent up the responder chain, as a native item's own action is.
static void termote_paste_as_plain_text(void) {
	[NSApp sendAction:@selector(pasteAsPlainText:) to:nil from:nil];
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// showMenuBar shows the menu bar's changes; on the main thread. Its items
// already changed in place, so only the titles in the bar are left. Never
// Menu.Update here: it makes every native item again, which takes Services
// away from macOS and drops the items macOS added to Edit (mac_menus.go). So
// an item added or removed after the start would not show: items are hidden
// and shown instead, as the waiting agents' are. A test replaces it.
var showMenuBar = func(*application.Menu) { C.termote_sync_menu_titles() }

// pasteAsPlainText pastes without the formatting, where the focus is; on the
// main thread. A test replaces it.
var pasteAsPlainText = func() { C.termote_paste_as_plain_text() }
