package main

import (
	"context"
	"log"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// Turning web access on when turning it off cleared LAN, Tailscale,
// Cloudflare or a proxy header (core.RemoteAccess): the user chooses between
// opening them again and this computer only, from the menu (toggleWeb) and in
// Settings (applyStartOptions) alike.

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

// webOnQuestion is how the menu or Settings asks about web access coming on
// while something is remembered.
type webOnQuestion struct {
	title string
	// text is the question about opening Termote as before; yesNo: with two
	// buttons, a yes or no.
	text func(yesNo bool) string
	// here is the question about this computer only, hereYes its button, and
	// refused that question after opening as before was refused with err.
	here, hereYes string
	refused       func(err error) string
	// progress is what the page shows while opening as before runs
	// (pageProgress); Settings shows its own.
	progress string
}

// askWebRestore asks q: whether web access goes on as before, for this
// computer only, or not at all. Cancel is the default, and "as before" never
// is, on a fallback of the platform either: when Windows' TaskDialog fails,
// Wails shows a Yes/No MessageBox whose Yes, the default, is the first button.
func (d *desktop) askWebRestore(ctx context.Context, q webOnQuestion) webOnChoice {
	if maxButtons() >= 3 {
		switch showQuestion(d, ctx, question{
			title: q.title, message: q.text(false),
			buttons: []string{d.tr("web.yes.here"), d.tr("web.yes.asBefore"), d.tr("cancel")},
			def:     2, cancel: 2,
		}) {
		case 0:
			return webOnHere
		case 1:
			return webOnAsBefore
		}
		return webOnCancel
	}
	// Both questions together wait askWait: the target is held no longer.
	ctx, cancel := context.WithTimeout(ctx, askWait)
	defer cancel()
	// Two buttons: the platform's own Yes and No show instead of the labels,
	// and only the label "No" makes Wails set No as the default.
	switch showQuestion(d, ctx, question{
		title: q.title, message: q.text(true),
		buttons: []string{d.tr("web.yes.asBefore"), "No"},
		def:     1, cancel: 1,
	}) {
	case 0:
		return webOnAsBefore
	case 1:
		if d.ask(ctx, q.title, q.here, q.hereYes) {
			return webOnHere
		}
	}
	return webOnCancel
}

// webOnRemembered asks q, and opens Termote as before (plan) when the user
// chooses that. When the target's CLI refuses it, before or after the
// question, the user sees why and may turn web access on for this computer
// only. webOnHere leaves that to the caller. done and err are how opening as
// before ended, when it ran: err is nil when the user went on with this
// computer only, or cancelled before anything ran. ctx bounds the questions.
// The caller holds t.
func (d *desktop) webOnRemembered(ctx context.Context, hold *core.OpHold, t core.Target, plan webRestorePlan, q webOnQuestion) (choice webOnChoice, done core.StartApplied, err error) {
	refused := plan.err
	if refused == nil {
		if choice = d.askWebRestore(ctx, q); choice == webOnCancel {
			return choice, done, nil
		}
		hold.Keep()
		if choice == webOnHere {
			return choice, done, nil
		}
		// From here on something ran: the user hears how it ended even when
		// the page that asked is gone.
		ctx = context.WithoutCancel(ctx)
		d.pageProgress(q.progress)
		done, refused = d.applyStart(ctx, t, plan.p, func(core.StartPreview) bool { return true })
		d.pageProgress(progressNone)
		if refused == nil {
			return webOnAsBefore, done, nil
		}
		// This computer only is on offer while the server runs with web
		// access off: one that did not come back has nothing to turn on.
		if now, err := newWebToggle(t).Status(ctx); err != nil || !now.Running || now.Web {
			return webOnAsBefore, done, refused
		}
	}
	if d.ask(ctx, q.title, q.refused(refused), d.tr("web.yes.here")) {
		hold.Keep()
		return webOnHere, done, nil
	}
	if !done.Applied {
		refused = nil
	}
	return webOnCancel, done, refused
}

// applyStart applies p on t (core.StartOptions.Apply) and, once it succeeded,
// updates what is remembered of web access there.
func (d *desktop) applyStart(ctx context.Context, t core.Target, p core.StartPreview, confirm func(core.StartPreview) bool) (core.StartApplied, error) {
	done, err := d.startOpts.Apply(ctx, t, p, confirm)
	if err == nil && done.Applied {
		if err := d.settings.KeepWebChange(t, p); err != nil {
			log.Printf("web access: cannot keep what was turned off or on: %v", core.ErrKind(err))
		}
	}
	return done, err
}

// menuWebOnRemembered turns web access on from the menu when opening Termote
// as before is on offer (plan); next is what turning it on alone would run
// with, s the status before. The caller holds the target.
func (d *desktop) menuWebOnRemembered(hold *core.OpHold, toggle *core.WebToggle, plan webRestorePlan, next core.StartOptionsInfo, s core.ServerStatus) {
	// The questions wait askWait, not the checks' timeout.
	t, ctx := toggle.Target, context.Background()
	choice, done, err := d.webOnRemembered(ctx, hold, t, plan, webOnQuestion{
		title:    d.tr("web.title"),
		text:     func(yesNo bool) string { return core.WebRestoreText(d.lang(), s, plan.p, yesNo) },
		here:     core.WebConfirmText(d.lang(), s, true, next),
		hereYes:  d.tr("web.yes.on"),
		refused:  func(err error) string { return core.WebRestoreRefusedText(d.lang(), err, s, next) },
		progress: progressWebRestarting,
	})
	if choice == webOnHere {
		d.setWeb(toggle, true, s)
	}
	if done.Applied {
		d.servers.ClearOp(t)
		refreshTarget(d)
	}
	if done.DevicesSignedOut {
		// Not paired again: the window's sign-in page tells why.
		pairTarget(d, ctx, t)
	}
	switch {
	case choice == webOnHere:
	case choice == webOnAsBefore && err != nil:
		d.webFailed(err.Error())
	default:
		d.refreshWeb(ctx)
		if choice == webOnAsBefore {
			d.tellWebMoved(ctx, toggle, s)
		}
	}
}

// settingsWebOnRemembered is webOnRemembered for c, a change in Settings that
// p previewed: r, what is remembered, is opened with the rest of c, and one
// dialog says what c does and what opening as before adds.
func (d *desktop) settingsWebOnRemembered(ctx context.Context, hold *core.OpHold, t core.Target, c core.StartChange, p core.StartPreview, r core.RemoteAccess) (webOnChoice, core.StartApplied, error) {
	before, err := d.startOpts.PreviewFrom(ctx, t, p.Current, r.AddTo(c))
	return d.webOnRemembered(ctx, hold, t, webRestorePlan{p: before, err: err}, webOnQuestion{
		title:   d.tr("options.title"),
		text:    func(yesNo bool) string { return core.StartRestoreText(d.lang(), t.Label, p, before, yesNo) },
		here:    core.StartConfirmText(d.lang(), t.Label, p).Message,
		hereYes: d.tr("options.yes"),
		refused: func(err error) string { return core.StartRestoreRefusedText(d.lang(), t.Label, err, p) },
	})
}
