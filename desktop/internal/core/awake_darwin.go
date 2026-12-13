//go:build darwin && cgo

package core

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <IOKit/ps/IOPowerSources.h>
#include <stdlib.h>
#include <unistd.h>

static IOReturn termote_awake_hold(const char *reason, IOPMAssertionID *id) {
	CFStringRef r = CFStringCreateWithCString(NULL, reason, kCFStringEncodingUTF8);
	if (r == NULL) return kIOReturnNoMemory;
	IOReturn rc = IOPMAssertionCreateWithName(CFSTR("PreventUserIdleSystemSleep"), kIOPMAssertionLevelOn, r, id);
	CFRelease(r);
	return rc;
}

// 1 on battery (or a UPS), 0 on AC power, -1 unknown.
static int termote_on_battery(void) {
	CFTypeRef info = IOPSCopyPowerSourcesInfo();
	if (info == NULL) return -1;
	int on = -1;
	CFStringRef type = IOPSGetProvidingPowerSourceType(info);
	if (type != NULL) {
		if (CFEqual(type, CFSTR("AC Power"))) on = 0;
		else if (CFEqual(type, CFSTR("Battery Power")) || CFEqual(type, CFSTR("UPS Power"))) on = 1;
	}
	CFRelease(info);
	return on;
}

// The count of this process's assertions named name, -1 when they cannot
// be read.
static int termote_own_assertions(const char *name) {
	CFDictionaryRef all = NULL;
	if (IOPMCopyAssertionsByProcess(&all) != kIOReturnSuccess || all == NULL) return -1;
	int pid = getpid();
	CFNumberRef key = CFNumberCreate(NULL, kCFNumberIntType, &pid);
	CFArrayRef list = CFDictionaryGetValue(all, key);
	CFRelease(key);
	int n = 0;
	if (list != NULL) {
		CFStringRef want = CFStringCreateWithCString(NULL, name, kCFStringEncodingUTF8);
		for (CFIndex i = 0; i < CFArrayGetCount(list); i++) {
			CFDictionaryRef a = CFArrayGetValueAtIndex(list, i);
			CFStringRef got = CFDictionaryGetValue(a, CFSTR("AssertName"));
			if (got != NULL && CFEqual(got, want)) n++;
		}
		CFRelease(want);
	}
	CFRelease(all);
	return n;
}
*/
import "C"

import (
	"fmt"
	"sync"
	"unsafe"
)

// On macOS the hold is an IOKit assertion of type
// PreventUserIdleSystemSleep: the system does not sleep while idle, the
// display may still sleep, and closing the lid still sleeps the Mac. It
// belongs to the process and ends with it; pmset -g assertions shows it.

type darwinBlocker struct {
	mu   sync.Mutex
	id   C.IOPMAssertionID
	held bool
}

func newSleepBlocker() sleepBlocker { return &darwinBlocker{} }

func (d *darwinBlocker) Hold(reason string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.held {
		return nil
	}
	r := C.CString(reason)
	defer C.free(unsafe.Pointer(r))
	var id C.IOPMAssertionID
	if rc := C.termote_awake_hold(r, &id); rc != C.kIOReturnSuccess {
		return fmt.Errorf("IOPMAssertionCreateWithName: 0x%x", uint32(rc))
	}
	d.id, d.held = id, true
	return nil
}

func (d *darwinBlocker) Release() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.held {
		return nil
	}
	d.held = false
	if rc := C.IOPMAssertionRelease(d.id); rc != C.kIOReturnSuccess {
		return fmt.Errorf("IOPMAssertionRelease: 0x%x", uint32(rc))
	}
	return nil
}

type darwinPower struct{}

func newPowerSource() powerSource { return darwinPower{} }

func (darwinPower) OnBattery() (bool, bool) {
	switch C.termote_on_battery() {
	case 1:
		return true, true
	case 0:
		return false, true
	}
	return false, false
}

// ownAssertionCount is the count of this process's assertions named name,
// -1 when they cannot be read. The test checks a real hold with it: a test
// file cannot use cgo itself.
func ownAssertionCount(name string) int {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	return int(C.termote_own_assertions(n))
}
