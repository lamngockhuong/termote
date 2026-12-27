//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#import <Cocoa/Cocoa.h>

static NSView *termote_status_button(NSView *view) {
	if ([view isKindOfClass:[NSStatusBarButton class]]) return view;
	for (NSView *sub in view.subviews) {
		NSView *found = termote_status_button(sub);
		if (found != nil) return found;
	}
	return nil;
}

// Sets the tooltip of the app's one status item; false while it has none. The
// item is Wails', which keeps it to itself, but its button is in one of the
// app's own windows.
static bool termote_set_status_tooltip(const char *text) {
	@autoreleasepool {
		for (NSWindow *window in [NSApp windows]) {
			NSView *button = termote_status_button(window.contentView);
			if (button != nil) {
				button.toolTip = [NSString stringWithUTF8String:text];
				return true;
			}
		}
		return false;
	}
}

static void termote_activate_app(void) {
	[NSApp activateIgnoringOtherApps:YES];
}
*/
import "C"

import (
	_ "embed"
	"unsafe"
)

// statusIcon is the owl as a template image: macOS colours it for the menu
// bar's look (assets/branding/termote/icons/menu-bar-icon.svg).
//
//go:embed build/darwin/menu-bar-icon.png
var statusIcon []byte

// setStatusTooltip sets the status icon's tooltip, reporting whether the icon
// exists yet; on the main thread. Wails sets none on macOS. A test replaces it.
var setStatusTooltip = func(text string) bool {
	c := C.CString(text)
	defer C.free(unsafe.Pointer(c))
	return bool(C.termote_set_status_tooltip(c))
}

// activateApp brings the app forward; on the main thread. A test replaces it.
var activateApp = func() { C.termote_activate_app() }
