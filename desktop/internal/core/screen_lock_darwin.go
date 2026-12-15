//go:build darwin && cgo

package core

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>
#include <CoreFoundation/CoreFoundation.h>

// 1 locked, 0 not, -1 unknown: CGSSessionScreenIsLocked of the session's
// dictionary, present only while the screen is locked.
static int termote_screen_locked(void) {
	CFDictionaryRef d = CGSessionCopyCurrentDictionary();
	if (d == NULL) return -1;
	int locked = 0;
	CFTypeRef v = CFDictionaryGetValue(d, CFSTR("CGSSessionScreenIsLocked"));
	if (v != NULL && CFGetTypeID(v) == CFBooleanGetTypeID() && CFBooleanGetValue((CFBooleanRef)v)) locked = 1;
	else if (v != NULL && CFGetTypeID(v) == CFNumberGetTypeID()) {
		int n = 0;
		if (CFNumberGetValue((CFNumberRef)v, kCFNumberIntType, &n) && n != 0) locked = 1;
	}
	CFRelease(d);
	return locked;
}
*/
import "C"

func screenLocked() (locked, known bool) {
	switch C.termote_screen_locked() {
	case 1:
		return true, true
	case 0:
		return false, true
	}
	return false, false
}
