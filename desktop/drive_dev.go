//go:build !production && (darwin || (linux && cgo && !gtk3 && !android && !server && !purego))

package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"unsafe"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// driven opens the drive (core.Drive) when TERMOTE_DESKTOP_DRIVE_SOCKET names
// a socket, and returns middleware with the page's requests counted;
// middleware itself otherwise. Only a development build has it (drive_off.go).
func driven(d *desktop, middleware application.Middleware) application.Middleware {
	path := core.DriveSocket()
	if path == "" {
		return middleware
	}
	l, err := core.ListenDrive(path)
	if err != nil {
		log.Fatalf("drive: %v", err)
	}
	requests := &core.DriveRequests{}
	drive := &core.Drive{
		Eval: d.driveEval,
		Minimise: func() bool {
			w := d.mainWebview()
			if w == nil {
				return false
			}
			w.Minimise()
			return true
		},
		WebKit:   webkitVersion,
		Requests: requests,
	}
	log.Printf("drive: this window takes commands from outside (%s)", core.DriveSocketEnv)
	go drive.Serve(l)
	return func(next http.Handler) http.Handler { return requests.Middleware(middleware(next)) }
}

type driveResult struct {
	value string
	err   error
}

// driveCalls are the evaluations WebKit has not answered yet, by number.
var driveCalls = struct {
	sync.Mutex
	last uint64
	wait map[uint64]chan driveResult
}{wait: map[uint64]chan driveResult{}}

// driveEval runs body in the main window's page (webviewEval).
func (d *desktop) driveEval(ctx context.Context, body string) (string, error) {
	w := d.mainWebview()
	if w == nil || !d.started.Load() {
		return "", errors.New("no window yet")
	}
	done := make(chan driveResult, 1)
	driveCalls.Lock()
	driveCalls.last++
	id := driveCalls.last
	driveCalls.wait[id] = done
	driveCalls.Unlock()
	application.InvokeAsync(func() {
		var window unsafe.Pointer
		if window = w.NativeWindow(); window == nil || !webviewEval(window, id, body) {
			driveDone(id, "", errors.New("no web view"))
		}
	})
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		driveDone(id, "", ctx.Err())
		return "", ctx.Err()
	}
}

// driveDone hands over the answer of call id, once.
func driveDone(id uint64, value string, err error) {
	driveCalls.Lock()
	done := driveCalls.wait[id]
	delete(driveCalls.wait, id)
	driveCalls.Unlock()
	if done != nil {
		done <- driveResult{value, err}
	}
}
