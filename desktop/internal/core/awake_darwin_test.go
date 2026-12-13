//go:build darwin && cgo

package core

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <stdlib.h>
#include <unistd.h>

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
	"testing"
	"unsafe"
)

func ownAssertions(t *testing.T) int {
	t.Helper()
	name := C.CString(AwakeReason)
	defer C.free(unsafe.Pointer(name))
	n := int(C.termote_own_assertions(name))
	if n < 0 {
		t.Fatal("cannot read the assertions")
	}
	return n
}

// A real assertion: listed for this process while held, gone once released.
func TestDarwinAssertionReal(t *testing.T) {
	b := newSleepBlocker()
	if n := ownAssertions(t); n != 0 {
		t.Fatalf("%d before", n)
	}
	if err := b.Hold(AwakeReason); err != nil {
		t.Fatal(err)
	}
	if err := b.Hold(AwakeReason); err != nil {
		t.Fatal(err)
	}
	if n := ownAssertions(t); n != 1 {
		t.Fatalf("%d while held", n)
	}
	if err := b.Release(); err != nil {
		t.Fatal(err)
	}
	if err := b.Release(); err != nil {
		t.Fatal(err)
	}
	if n := ownAssertions(t); n != 0 {
		t.Fatalf("%d after", n)
	}
	on, known := newPowerSource().OnBattery()
	t.Logf("power source: on battery %v, known %v", on, known)
}
