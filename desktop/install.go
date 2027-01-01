package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// installCheckWait bounds the check of the target after an install or a
// start that failed (the WSL VM may have to start).
const installCheckWait = time.Minute

// startInstallFromPage asks the user to install what c says on the current
// target (the offline page's button or one of its links): Termote with a
// terminal backend, or a backend alone; and installs it after yes, then
// starts Termote. The progress page follows it. False after no, while one
// is asked or runs, or while another operation holds the target.
func (d *desktop) startInstallFromPage(ctx context.Context, c core.OfflineChoice) bool {
	b := d.current()
	if b == nil {
		return false
	}
	t := b.Target
	message, begin := "", func() bool { return d.installs.Begin(t, c.Mux) }
	if c.Termote {
		message = core.InstallConfirmText(d.lang(), t, c.Mux)
	} else {
		// What the page offered is what the question tells of.
		s, ok := d.offlineInfo().Backends.Find(c.Mux)
		if !ok || !s.CanInstall() {
			return false
		}
		message = core.BackendConfirmText(d.lang(), t, s)
		begin = func() bool { return d.installs.BeginBackend(t, c.Mux) }
	}
	hold, err := d.gate.Hold(t.ID, core.OpInstall, askWait)
	if err != nil {
		return false
	}
	if !begin() {
		hold.Release()
		return false
	}
	title := d.tr("install.title")
	if !c.Termote {
		title = d.tr("install.title.backend")
	}
	if !d.ask(ctx, title, message, d.tr("install.yes")) {
		d.installs.Cancel(t)
		hold.Release()
		return false
	}
	hold.Keep()
	go func() {
		defer hold.Release()
		d.install(t, c)
	}()
	return true
}

// install does what the user said yes to: t's installer when c says so,
// the backend's when it is not there, then t's first start as the offline
// page's Start does (ServerControl): the link computes its command at each
// start, so it finds the new install. The caller holds t in the operation
// gate.
func (d *desktop) install(t core.Target, c core.OfflineChoice) {
	if c.Termote {
		if err := d.installs.Run(t); err != nil {
			log.Printf("install: %s", core.ErrKind(err))
			return
		}
	}
	mux, ok := d.installBackend(t, c)
	if !ok {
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

// installBackend installs the backend c names when it is not on t, and
// tells which one the start runs with: c's; without one named, the one a
// first start takes there, else core.DefaultBackend. The question named it:
// no other is ever installed. False once it failed, and the page tells why.
func (d *desktop) installBackend(t core.Target, c core.OfflineChoice) (mux string, ok bool) {
	ctx := context.Background()
	fail := func(err error) (string, bool) {
		// What the page offers next is read before it shows.
		d.recheck(t)
		d.installs.Finish(t, "", err)
		return "", false
	}
	mux = c.Mux
	if c.Termote {
		l := d.servers.Backends(ctx, t)
		if l == nil && mux != "" {
			// The user chose it: a first start runs with it or says why not
			// (DoStart leaves a saved backend alone), never with another.
			return mux, true
		}
		if l == nil {
			// Started before, or a Termote that cannot list its backends: the
			// user said yes to the start, and is asked only which backend when
			// the target runs more than one.
			if mux, ok = d.askStart(ctx, t, false); !ok {
				return fail(errors.New(d.tr("install.msg.startCancelled")))
			}
			return mux, true
		}
		if mux == "" {
			if mux = l.Pick; mux == "" {
				mux = core.DefaultBackend(t)
			}
		}
		b, _ := l.Find(mux)
		if b.Usable {
			d.installs.UseBackend(t, mux)
			return mux, true
		}
		if !b.CanInstall() {
			return fail(errors.New(d.tr("install.msg.noWay", core.BackendName(core.TargetGOOS(t), mux))))
		}
	}
	argv, env, err := d.servers.BackendInstallCommand(ctx, t, mux)
	if err != nil {
		return fail(err)
	}
	if err := d.installs.RunBackend(t, mux, argv, env); err != nil {
		log.Printf("install backend: %s", core.ErrKind(err))
		d.recheck(t)
		d.installs.FailBackend(t)
		return "", false
	}
	return mux, true
}

// recheck reaches t again after an install or a start that failed, when it
// is still the target the app shows: the offline page then tells, and
// offers, what is there now.
func (d *desktop) recheck(t core.Target) {
	if !d.isCurrent(t) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), installCheckWait)
	defer cancel()
	b, seq := d.beginConnect()
	if d.check(ctx, b, seq) == nil {
		d.connect.Finish(seq, nil)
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
