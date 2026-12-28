package main

import (
	"context"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// The web addresses the menu and the page offer follow the target's computer
// from one network to another: its server says on the event feed that its
// addresses changed, and the app then reads them once. Nothing is read at an
// interval here, as each read runs the target's CLI.

// webAddressTries is how often addresses that changed are read until the
// target answers.
const webAddressTries = 3

// webAddressRetry is the wait between two of them; a test shortens it.
var webAddressRetry = 5 * time.Second

// startWebAddresses has the feed tell of new addresses.
func (d *desktop) startWebAddresses() { d.feed.OnAddresses = d.webAddressesChanged }

// webAddressesChanged reads the target's web addresses again, off the
// caller's goroutine and one read at a time: the changes told meanwhile share
// the one after it.
func (d *desktop) webAddressesChanged() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.webReading {
		d.webAgain = true
		return
	}
	d.webReading = true
	d.bg.Add(1)
	go func() {
		defer d.bg.Done()
		for {
			d.rereadWebAddresses()
			d.mu.Lock()
			if !d.webAgain {
				d.webReading = false
				d.mu.Unlock()
				return
			}
			d.webAgain = false
			d.mu.Unlock()
		}
	}()
}

// rereadWebAddresses reads the current connection's web mode and addresses.
// While they cannot be read none is offered: the ones before may be gone.
func (d *desktop) rereadWebAddresses() {
	for try := range webAddressTries {
		if try > 0 {
			time.Sleep(webAddressRetry)
		}
		b, c := d.connection()
		// A connection under way reads them once it is over, and one that
		// failed offers none.
		if b == nil || c.DoneAt.IsZero() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		err := d.refreshWebFor(ctx, b, c.Seq)
		cancel()
		if err == nil {
			return
		}
	}
}

// connection is the current target and its connection, taken together as
// beginConnect begins one.
func (d *desktop) connection() (*core.Backend, core.ConnectInfo) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.backend, d.connect.Snapshot()
}
