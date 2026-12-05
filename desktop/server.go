package main

import (
	"context"
	"errors"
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
	if !d.askServer(ctx, t, core.ActionStart) {
		hold.Release()
		return false
	}
	hold.Keep()
	d.servers.Begin(t, core.ActionStart)
	go func() {
		defer hold.Release()
		_, err := d.servers.Do(context.Background(), t, core.ActionStart)
		d.afterServerAction(t, core.ActionStart, err)
	}()
	return true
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
	go d.refresh()
}

// askServer asks the user, in a native dialog, to take action on t; false
// after Cancel, after askWait without an answer, or when ctx ends first.
func (d *desktop) askServer(ctx context.Context, t core.Target, action string) bool {
	label := map[string]string{core.ActionStart: "Start", core.ActionStop: "Stop", core.ActionRestart: "Restart"}[action]
	return d.ask(ctx, label+" Termote", core.ServerConfirmText(t.Label, action), label)
}

// ask asks the user message in a native dialog whose button yes goes on;
// false after Cancel, after askWait without an answer, or when ctx ends
// first.
func (d *desktop) ask(ctx context.Context, title, message, yesLabel string) bool {
	answer := make(chan bool, 1)
	dlg := d.app.Dialog.Question().SetTitle(title).SetMessage(message)
	yes := dlg.AddButton(yesLabel)
	no := dlg.AddButton("Cancel")
	dlg.SetDefaultButton(no).SetCancelButton(no)
	yes.OnClick(func() { answer <- true })
	no.OnClick(func() { answer <- false })
	dlg.Show()
	timer := time.NewTimer(askWait)
	defer timer.Stop()
	select {
	case ok := <-answer:
		return ok
	case <-timer.C:
	case <-ctx.Done():
	}
	return false
}
