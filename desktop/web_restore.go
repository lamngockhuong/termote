package main

import (
	"context"
	"log"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// Turning web access on from the menu when LAN, Tailscale, Cloudflare or a
// proxy header went off with it (core.RemoteMemory.WebOff): the user chooses
// between opening them again and this computer only. Settings has a switch for
// each, and does not ask.

// webRestorePlan is opening Termote as before, checked by the target's CLI:
// p is what would run, err why it cannot.
type webRestorePlan struct {
	p   core.StartPreview
	err error
}

// planWebRestore has t's CLI check turning web access on with r, from the
// options read just now (read). A Termote before --dry-run cannot check it,
// so it is refused.
func (d *desktop) planWebRestore(ctx context.Context, t core.Target, read webOffPlan, r core.RemoteAccess) webRestorePlan {
	if read.err != nil {
		return webRestorePlan{err: read.err}
	}
	if read.info.Mux == "" {
		// planWebOff read nothing: the Termote is too old to say.
		return webRestorePlan{err: core.ErrStartOptionsOld}
	}
	p, err := d.startOpts.PreviewFrom(ctx, t, read.info, r.Change())
	return webRestorePlan{p: p, err: err}
}

// webOnChoice is the user's answer to askWebRestore.
type webOnChoice int

const (
	webOnCancel webOnChoice = iota
	webOnHere
	webOnAsBefore
)

// askWebRestore asks whether web access goes on as before (p), for this
// computer only (next), or not at all. Cancel is the default, and "as
// before" never is, on a fallback of the platform either: when Windows'
// TaskDialog fails, Wails shows a Yes/No MessageBox whose Yes, the default,
// is the first button.
func (d *desktop) askWebRestore(p core.StartPreview, next core.StartOptionsInfo, s core.ServerStatus) webOnChoice {
	// The questions wait askWait, both together: the target is held no
	// longer.
	ctx, cancel := context.WithTimeout(context.Background(), askWait)
	defer cancel()
	q := question{title: d.tr("web.title")}
	if maxButtons() >= 3 {
		q.message = core.WebRestoreText(d.lang(), s, p, false)
		q.buttons = []string{d.tr("web.yes.here"), d.tr("web.yes.asBefore"), d.tr("cancel")}
		q.def, q.cancel = 2, 2
		switch showQuestion(d, ctx, q) {
		case 0:
			return webOnHere
		case 1:
			return webOnAsBefore
		}
		return webOnCancel
	}
	// Two buttons: the platform's own Yes and No show instead of the labels,
	// and only the label "No" makes Wails set No as the default.
	q.message = core.WebRestoreText(d.lang(), s, p, true)
	q.buttons = []string{d.tr("web.yes.asBefore"), "No"}
	q.def, q.cancel = 1, 1
	switch showQuestion(d, ctx, q) {
	case 0:
		return webOnAsBefore
	case 1:
		if d.ask(ctx, q.title, core.WebConfirmText(d.lang(), s, true, next), d.tr("web.yes.on")) {
			return webOnHere
		}
	}
	return webOnCancel
}

// webOnRemembered turns web access on when opening Termote as before is on
// offer (plan). When the target's CLI refuses that, before or after the
// question, the user sees why and may turn it on for this computer only. The
// caller holds the target.
func (d *desktop) webOnRemembered(hold *core.OpHold, toggle *core.WebToggle, plan webRestorePlan, next core.StartOptionsInfo, s core.ServerStatus) {
	refused := plan.err
	if refused == nil {
		choice := d.askWebRestore(plan.p, next, s)
		if choice == webOnCancel {
			d.refreshWeb(context.Background())
			return
		}
		hold.Keep()
		if choice == webOnHere {
			d.setWeb(toggle, true, s)
			return
		}
		if refused = d.restoreWeb(toggle, plan.p, s); refused == nil {
			return
		}
		// Offered again only while the server runs with web access off: a
		// server that did not come back has nothing to turn on.
		now, err := toggle.Status(context.Background())
		if err != nil || !now.Running || now.Web {
			d.webFailed(refused.Error())
			return
		}
	}
	if !d.ask(context.Background(), d.tr("web.title"), core.WebRestoreRefusedText(d.lang(), refused, s, next), d.tr("web.yes.here")) {
		d.refreshWeb(context.Background())
		return
	}
	hold.Keep()
	d.setWeb(toggle, true, s)
}

// restoreWeb runs p, the change that opens Termote as before, which the user
// agreed to. When the devices had to pair again, the app pairs itself again,
// as after a change in Settings.
func (d *desktop) restoreWeb(toggle *core.WebToggle, p core.StartPreview, s core.ServerStatus) error {
	t, ctx := toggle.Target, context.Background()
	d.pageProgress(progressWebRestarting)
	done, err := d.applyStart(ctx, t, p, func(core.StartPreview) bool { return true })
	d.pageProgress(progressNone)
	if done.Applied {
		d.servers.ClearOp(t)
		refreshTarget(d)
	}
	if done.DevicesSignedOut {
		// Not paired again: the window's sign-in page tells why.
		pairTarget(d, ctx, t)
	}
	d.refreshWeb(ctx)
	if err == nil {
		d.tellWebMoved(ctx, toggle, s)
	}
	return err
}

// applyStart applies p on t (core.StartOptions.Apply) and, once it succeeded,
// updates what is remembered of remote access there.
func (d *desktop) applyStart(ctx context.Context, t core.Target, p core.StartPreview, confirm func(core.StartPreview) bool) (core.StartApplied, error) {
	done, err := d.startOpts.Apply(ctx, t, p, confirm)
	if err == nil && done.Applied {
		if err := d.settings.KeepRemoteAccess(t, p); err != nil {
			log.Printf("remote access: cannot remember it: %v", core.ErrKind(err))
		}
	}
	return done, err
}
