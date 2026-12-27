//go:build !production

package main

/*
#cgo CFLAGS: -mmacosx-version-min=11.0 -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdint.h>
#include <stdlib.h>

int termote_drive_eval(void *window, uint64_t id, const char *body);
char *termote_drive_webkit(void);
*/
import "C"

import (
	"errors"
	"unsafe"
)

// webviewEval runs body in window's page, on the main thread; its answer goes
// to termoteDriveAnswer. False when window has no web view.
func webviewEval(window unsafe.Pointer, id uint64, body string) bool {
	s := C.CString(body)
	defer C.free(unsafe.Pointer(s))
	return C.termote_drive_eval(window, C.uint64_t(id), s) != 0
}

func webkitVersion() string {
	s := C.termote_drive_webkit()
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}

//export termoteDriveAnswer
func termoteDriveAnswer(id C.uint64_t, value, problem *C.char) {
	if problem != nil {
		driveDone(uint64(id), "", errors.New(C.GoString(problem)))
		return
	}
	driveDone(uint64(id), C.GoString(value), nil)
}
