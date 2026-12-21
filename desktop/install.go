package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// installCheckWait bounds the check of the target after its install (the
// WSL VM may have to start).
const installCheckWait = time.Minute

// startInstallFromPage asks the user to install Termote on the current
// target (the offline page's button), and installs it after yes; the
// progress page follows it. False after no, while one is asked or runs, or
// while another operation holds the target.
func (d *desktop) startInstallFromPage(ctx context.Context) bool {
	b := d.current()
	if b == nil {
		return false
	}
	t := b.Target
	hold, err := d.gate.Hold(t.ID, core.OpInstall, askWait)
	if err != nil {
		return false
	}
	if !d.installs.Begin(t) {
		hold.Release()
		return false
	}
	if !d.ask(ctx, d.tr("install.title"), core.InstallConfirmText(d.lang(), t), d.tr("install.yes")) {
		d.installs.Cancel(t)
		hold.Release()
		return false
	}
	hold.Keep()
	go func() {
		defer hold.Release()
		d.install(t)
	}()
	return true
}

// install runs t's installer, then its first start as the offline page's
// Start does (ServerControl): the link computes its command at each start,
// so it finds the new install. The caller holds t in the operation gate.
func (d *desktop) install(t core.Target) {
	if err := d.installs.Run(t); err != nil {
		log.Printf("install: %s", core.ErrKind(err))
		return
	}
	// Reach the target again: the offline state is no longer "not
	// installed", so a start that fails leaves the offline page's Start.
	if d.isCurrent(t) {
		ctx, cancel := context.WithTimeout(context.Background(), installCheckWait)
		b, seq := d.beginConnect()
		if d.check(ctx, b, seq) == nil {
			d.connect.Finish(seq, nil)
		}
		cancel()
	}
	// The user said yes to the install, start included: they are asked
	// only which backend, when the target runs more than one.
	mux, ok := d.askStart(context.Background(), t, false)
	if !ok {
		// The offline page offers Start again.
		d.installs.Finish(t, "", errors.New(d.tr("install.msg.startCancelled")))
		return
	}
	warning, err := d.servers.DoStart(context.Background(), t, mux)
	// The install's page tells how the start went.
	d.servers.ClearOp(t)
	d.installs.Finish(t, warning, err)
	if err == nil && d.isCurrent(t) {
		d.refreshAsync()
	}
}

// installStatus is the current target's last install, for the progress
// page.
func (d *desktop) installStatus() core.InstallStatus {
	b := d.current()
	if b == nil {
		return core.InstallStatus{}
	}
	return d.installs.Status(b.Target)
}

// isCurrent reports t as the target the app shows.
func (d *desktop) isCurrent(t core.Target) bool {
	b := d.current()
	return b != nil && b.Target.ID == t.ID
}
