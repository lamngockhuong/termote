package main

import (
	"fmt"
	"runtime"
)

// osThread runs functions one at a time on one OS thread of its own, never
// the main one.
//
// Windows toasts need it: go-toast calls RoInitialize(RO_INIT_MULTITHREADED)
// on the thread of the first toast, which fails on the main thread (WebView2
// made it a single-threaded apartment) and is never tried again, after which
// the next toast dereferences a null WinRT factory and the process dies.
// A thread no one else initializes takes the multithreaded apartment, and
// keeping every toast on it keeps the apartment alive.
type osThread struct {
	calls chan func()
}

func newOSThread() *osThread {
	t := &osThread{calls: make(chan func())}
	go t.loop()
	return t
}

func (t *osThread) loop() {
	// Never unlocked: the thread keeps the apartment its first call set up.
	runtime.LockOSThread()
	for f := range t.calls {
		f()
	}
}

// run runs fn on the thread and returns its error, or a panic of fn as one.
func (t *osThread) run(fn func() error) error {
	done := make(chan error, 1)
	t.calls <- func() {
		defer func() {
			if v := recover(); v != nil {
				done <- fmt.Errorf("panic: %v", v)
			}
		}()
		done <- fn()
	}
	return <-done
}
