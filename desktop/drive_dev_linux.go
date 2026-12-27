//go:build !production && cgo && !gtk3 && !android && !server && !purego

package main

/*
#cgo linux pkg-config: gtk4 webkitgtk-6.0
#include <stdint.h>
#include <stdlib.h>
#include <webkit/webkit.h>

int termote_drive_eval(void *window, uint64_t id, const char *body);
*/
import "C"

import (
	"errors"
	"fmt"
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
	return fmt.Sprintf("%d.%d.%d", C.webkit_get_major_version(), C.webkit_get_minor_version(), C.webkit_get_micro_version())
}

//export termoteDriveAnswer
func termoteDriveAnswer(id C.uint64_t, value, problem *C.char) {
	if problem != nil {
		driveDone(uint64(id), "", errors.New(C.GoString(problem)))
		return
	}
	driveDone(uint64(id), C.GoString(value), nil)
}
