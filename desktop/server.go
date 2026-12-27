package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// askWait bounds how long a question left unanswered holds its target in
// the operation gate: a dialog the platform never showed must not block the
// target until the app restarts.
const askWait = 10 * time.Minute

// errNoTarget: no target is chosen yet.
var errNoTarget = errors.New("no target")

// serverInfo is the current target's status for the page, with the kind of
// operation holding it.
func (d *desktop) serverInfo(ctx context.Context) (core.ServerInfo, error) {
	b := d.current()
	if b == nil {
		return core.ServerInfo{}, errNoTarget
	}
	st, err := d.servers.Status(ctx, b.Target)
	return core.ServerInfo{ServerStatus: st, Busy: d.gate.Busy(b.Target.ID)}, err
}

// serverOp is the current target's last server action, for the progress
// page.
func (d *desktop) serverOp() core.ServerOpStatus {
	b := d.current()
	if b == nil {
		return core.ServerOpStatus{}
	}
	return d.servers.Op(b.Target)
}

// serverAction runs action on the current target for the page: stop and
// restart after the user's yes in a native dialog (every device connected
// loses its terminals), start at once (Settings shows it only while the
// server does not answer). It answers once the action ended. Nothing it
// starts is cut short by the page going away: the CLI bounds its own waits.
func (d *desktop) serverAction(ctx context.Context, action string) (core.ServerAnswer, error) {
	b := d.current()
	if b == nil {
		return core.ServerAnswer{}, errNoTarget
	}
	t := b.Target
	hold, err := d.gate.Hold(t.ID, core.OpServer, askWait)
	if err != nil {
		return core.ServerAnswer{}, err
	}
	defer hold.Release()
	if action != core.ActionStart && !d.askServer(ctx, t, action) {
		return core.ServerAnswer{}, nil
	}
	hold.Keep()
	warning, err := d.servers.Do(context.WithoutCancel(ctx), t, action)
	d.afterServerAction(t, action, err)
	if err != nil {
		return core.ServerAnswer{}, err
	}
	return core.ServerAnswer{Started: true, Warning: warning}, nil
}

// startServerFromPage asks the user to start the current target's server
// (the offline page's button), and starts it after yes; the progress page
// follows it. False after no, or while another operation holds the target.
func (d *desktop) startServerFromPage(ctx context.Context) bool {
	b := d.current()
	if b == nil {
		return false
	}
	t := b.Target
	hold, err := d.gate.Hold(t.ID, core.OpServer, askWait)
	if err != nil {
		return false
	}
	mux, ok := d.askStart(ctx, t, true)
	if !ok {
		hold.Release()
		return false
	}
	hold.Keep()
	d.servers.Begin(t, core.ActionStart)
	go func() {
		defer hold.Release()
		_, err := d.servers.DoStart(context.Background(), t, mux)
		d.afterServerAction(t, core.ActionStart, err)
	}()
	return true
}

// askStart asks the user to start t, and with which backend on its first
// start when it runs more than one (ServerControl.MuxOffer): a native
// dialog with a button for each, the one start picks without --mux as the
// default, in place of the confirmation. With one backend, start runs
// with it; with none to offer (an older Termote, a dry run that failed),
// as before, without --mux. confirm asks the confirmation when there is
// no choice to make. False after Cancel. The caller holds t in the
// operation gate.
func (d *desktop) askStart(ctx context.Context, t core.Target, confirm bool) (mux string, ok bool) {
	offer := d.servers.MuxOffer(ctx, t)
	// A button for each backend, and Cancel.
	if len(offer.Choices) > 1 && len(offer.Choices)+1 <= maxButtons() {
		return d.askMux(ctx, t, offer)
	}
	switch len(offer.Choices) {
	case 0:
	case 1:
		mux = offer.Choices[0]
	default:
		// The platform cannot show them all with Cancel: start picks.
		mux = offer.Recommended
	}
	if confirm && !d.askServer(ctx, t, core.ActionStart) {
		return "", false
	}
	return mux, true
}

// askMux asks which of offer's backends t's first start runs with; false
// after Cancel, after askWait without an answer, or when ctx ends first.
func (d *desktop) askMux(ctx context.Context, t core.Target, offer core.MuxOffer) (string, bool) {
	goos := core.TargetGOOS(t)
	q := question{title: d.tr("server.title.start"), message: core.MuxChoiceText(d.lang(), t.Label, goos, offer.Choices)}
	for i, m := range offer.Choices {
		q.buttons = append(q.buttons, core.MuxLabel(goos, m))
		if m == offer.Recommended {
			q.def = i
		}
	}
	q.cancel = len(q.buttons)
	q.buttons = append(q.buttons, d.tr("cancel"))
	i := showQuestion(d, ctx, q)
	if i < 0 || i >= len(offer.Choices) {
		return "", false
	}
	return offer.Choices[i], true
}

// afterServerAction shows what the action left, unless the user moved to
// another target meanwhile: after a stop the offline page (which offers
// Start), after a start or restart the menu's version and web mode. After
// a failure the window stays where it is (the progress page tells why).
func (d *desktop) afterServerAction(t core.Target, action string, err error) {
	if err != nil {
		return
	}
	if b := d.current(); b == nil || b.Target.ID != t.ID {
		return
	}
	if action == core.ActionStop {
		d.servers.ClearOp(t)
	}
	d.refreshAsync()
}

// askServer asks the user, in a native dialog, to take action on t; false
// after Cancel, after askWait without an answer, or when ctx ends first.
func (d *desktop) askServer(ctx context.Context, t core.Target, action string) bool {
	return d.ask(ctx, d.tr("server.title."+action), core.ServerConfirmText(d.lang(), t.Label, action), d.tr("server.yes."+action))
}

// lang is the language the page chose for the native dialogs and menu.
func (d *desktop) lang() string {
	if d.proxy == nil {
		return "en"
	}
	return d.proxy.Prefs.Locale()
}

// tr is the native text key in the page's language (core.NativeText).
func (d *desktop) tr(key string, a ...any) string {
	return core.NativeText(d.lang(), key, a...)
}

// ask asks the user message in a native dialog whose button yes goes on;
// false after Cancel, after askWait without an answer, or when ctx ends
// first. Cancel is the default button.
func (d *desktop) ask(ctx context.Context, title, message, yesLabel string) bool {
	return d.askDefault(ctx, title, message, yesLabel, false)
}

// askDefault is ask with yes as the default button when defaultYes.
func (d *desktop) askDefault(ctx context.Context, title, message, yesLabel string, defaultYes bool) bool {
	q := question{title: title, message: message, buttons: []string{yesLabel, d.tr("cancel")}, def: 1, cancel: 1}
	if defaultYes {
		q.def = 0
	}
	return showQuestion(d, ctx, q) == 0
}

// question is a native dialog: its buttons in order, the default one and
// the one closing the dialog presses (indexes in buttons).
type question struct {
	title, message string
	buttons        []string
	def, cancel    int
}

// showQuestion shows q and answers the index of the button pressed: -1
// after askWait without an answer, or when ctx ends first. Tests replace
// it.
var showQuestion = func(d *desktop, ctx context.Context, q question) int {
	answer := make(chan int, 1)
	dlg := d.app.Dialog.Question().SetTitle(q.title).SetMessage(q.message)
	for i, label := range q.buttons {
		b := dlg.AddButton(label)
		b.OnClick(func() { answer <- i })
		if i == q.def {
			dlg.SetDefaultButton(b)
		}
		if i == q.cancel {
			dlg.SetCancelButton(b)
		}
	}
	dlg.Show()
	timer := time.NewTimer(askWait)
	defer timer.Stop()
	select {
	case i := <-answer:
		return i
	case <-timer.C:
	case <-ctx.Done():
	}
	return -1
}

// readStartOptions reads the current target's start options for the page.
func (d *desktop) readStartOptions(ctx context.Context) (core.StartOptionsState, error) {
	b := d.current()
	if b == nil {
		return core.StartOptionsState{}, errNoTarget
	}
	info, err := d.startOpts.Read(ctx, b.Target)
	return core.StartOptionsState{Options: info, GOOS: d.startOpts.TargetGOOS(b.Target), Busy: d.gate.Busy(b.Target.ID)}, err
}

// previewStartOptions checks a change with the current target's CLI.
func (d *desktop) previewStartOptions(ctx context.Context, c core.StartChange) (core.StartPreview, error) {
	b := d.current()
	if b == nil {
		return core.StartPreview{}, errNoTarget
	}
	return d.startOpts.Preview(ctx, b.Target, c)
}

// applyStartOptions changes the current target's start options for the
// page: the CLI checks the change first, then the user agrees to what it
// does in a native dialog (Cancel is the default when it lets more people
// in or signs the devices out). A change that turns web access on while the
// app remembers what turning it off cleared, and sets none of it, asks about
// opening that again in the same dialog (web_restore.go). When the devices had to pair again, the app
// pairs itself again, as a press of "Pair automatically" would. It answers
// once it ended; nothing it starts is cut short by the page going away.
func (d *desktop) applyStartOptions(ctx context.Context, c core.StartChange) (core.StartOptionsAnswer, error) {
	b := d.current()
	if b == nil {
		return core.StartOptionsAnswer{}, errNoTarget
	}
	t := b.Target
	hold, err := d.gate.Hold(t.ID, core.OpOptions, askWait)
	if err != nil {
		return core.StartOptionsAnswer{}, err
	}
	defer hold.Release()
	p, err := d.startOpts.Preview(ctx, t, c)
	if err != nil {
		return core.StartOptionsAnswer{}, err
	}
	// What opening as before did before it gave way to c alone.
	var earlier core.StartApplied
	agreed := false
	if r, ok := d.settings.RemoteAccess(t); ok && p.WebOnAlone() {
		choice, done, err := d.settingsWebOnRemembered(ctx, hold, t, c, p, r)
		if choice != webOnHere {
			return d.startOptionsApplied(ctx, t, done), err
		}
		earlier, agreed = done, true
	}
	done, err := d.applyStart(ctx, t, p, func(p core.StartPreview) bool {
		if agreed {
			return true
		}
		q := core.StartConfirmText(d.lang(), t.Label, p)
		if !d.askDefault(ctx, d.tr("options.title"), q.Message, d.tr("options.yes"), !q.Risky) {
			return false
		}
		hold.Keep()
		return true
	})
	done.DevicesSignedOut = done.DevicesSignedOut || earlier.DevicesSignedOut
	return d.startOptionsApplied(ctx, t, done), err
}

// startOptionsApplied is the page's answer after a change of t's start
// options ended with done: the app connects again, and pairs itself again
// when the devices signed out.
func (d *desktop) startOptionsApplied(ctx context.Context, t core.Target, done core.StartApplied) core.StartOptionsAnswer {
	ans := core.StartOptionsAnswer{StartApplied: done}
	if done.Applied {
		d.servers.ClearOp(t)
		refreshTarget(d)
	}
	if done.DevicesSignedOut {
		ans.Paired, ans.PairError = pairTarget(d, context.WithoutCancel(ctx), t)
	}
	return ans
}

// pairAgain pairs the app with t again after its devices signed out, unless
// the user moved to another target meanwhile.
func (d *desktop) pairAgain(ctx context.Context, t core.Target) (bool, string) {
	b := d.current()
	if b == nil || b.Target.ID != t.ID || d.proxy.AutoPair == nil {
		return false, ""
	}
	ok, code := core.PairAgain(ctx, d.proxy.AutoPair, b)
	if !ok {
		return false, code
	}
	if err := d.settings.MarkSignedIn(t); err != nil {
		log.Printf("cannot keep that the app signed in: %v", core.ErrKind(err))
	}
	d.proxy.OnSignedIn()
	return true, ""
}

// phoneAddresses lists where a phone reaches the current target's Termote.
func (d *desktop) phoneAddresses(ctx context.Context) (core.PhoneAddresses, error) {
	b := d.current()
	if b == nil {
		return core.PhoneAddresses{}, errNoTarget
	}
	return d.phone.Addresses(ctx, b.Target)
}

// phonePair makes a pairing code for a phone, once the app's own session
// is a full device and the user said yes in a native dialog (Cancel is the
// default for a full device's code).
func (d *desktop) phonePair(ctx context.Context, r core.PhonePairRequest) (core.PhonePairAnswer, error) {
	b := d.current()
	if b == nil {
		return core.PhonePairAnswer{}, errNoTarget
	}
	full := func(ctx context.Context) error { return core.SessionFull(ctx, b) }
	return d.phone.Pair(ctx, b.Target, full, r, func(q core.PhoneConfirm) bool {
		return d.askDefault(ctx, d.tr("phone.title"), q.Message, d.tr("phone.yes"), !q.Risky)
	})
}
