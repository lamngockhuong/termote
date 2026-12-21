package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// claimPrimary makes this copy the one that runs in dir (core.Claim): false
// when it ends instead, once the running copy showed its window, or once
// the user was told that copy does not answer. A launch at login
// (core.ClaimQuiet) ends quietly when a copy runs; a launch with a link
// (linkQuery, its checked query) hands it to the running copy
// (core.ClaimLink).
func claimPrimary(lock *core.InstanceLock, nonce, dir string, atLogin bool, linkQuery string) bool {
	claim := lock.Claim
	switch {
	case atLogin:
		claim = lock.ClaimQuiet
	case linkQuery != "" && nonce == "":
		// The running copy opens the link (or, from before links, shows
		// its window).
		claim = func(string) core.ClaimResult { return lock.ClaimLink(linkQuery) }
	}
	switch claim(nonce) {
	case core.ClaimPrimary:
		return true
	case core.ClaimRunning:
		log.Printf("instance: Termote already runs here: this launch at login ends")
	case core.ClaimShown:
		log.Printf("instance: Termote already runs here: its window was shown")
		// A developer's build shares the config dir of the installed one:
		// said where they look.
		fmt.Fprintln(instanceNotice, "Termote is already running: its window was brought forward. Quit it first to run this copy.")
	case core.ClaimLate:
		log.Printf("instance: the old copy never let go of the lock")
	case core.ClaimNoAnswer:
		log.Printf("instance: another copy holds the lock but does not answer")
		showNoAnswer(core.SavedLocale(dir))
	}
	return false
}

// instanceNotice is where claimPrimary tells a developer the running copy
// was shown: stderr; a test keeps its own copy's notice off the run's
// output, where it would read as the user's running app having been shown.
var instanceNotice io.Writer = os.Stderr

// showNoAnswer tells the user another copy runs but does not answer, in an
// app with no window, which ends with the dialog.
var showNoAnswer = func(lang string) {
	app := application.New(application.Options{
		Name:  "Termote",
		Icon:  appIcon,
		Linux: application.LinuxOptions{ProgramName: "termote-desktop"},
	})
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		dlg := app.Dialog.Warning().
			SetTitle(core.NativeText(lang, "instance.title")).
			SetMessage(core.NativeText(lang, "instance.noAnswer"))
		ok := dlg.AddButton(core.NativeText(lang, "instance.ok"))
		ok.OnClick(app.Quit)
		dlg.SetDefaultButton(ok).SetCancelButton(ok)
		go dlg.Show()
	})
	if err := app.Run(); err != nil {
		log.Printf("instance: %v", core.ErrKind(err))
	}
}

// saveLocale keeps the page's language for the next start, whose dialogs
// and menu speak it before a page loads.
func (d *desktop) saveLocale() {
	if err := d.settings.SetLocale(d.proxy.Prefs.Locale()); err != nil {
		log.Printf("settings: cannot save the language: %v", core.ErrKind(err))
	}
}

// showAsked shows the main window another launch of the app asked for:
// false while the app quits, so that launch tries again and runs once this
// copy is gone. Before the app runs the show waits for it (a launch at
// login starts hidden); nothing while the first choice of target is asked
// (its dialog is open).
func (d *desktop) showAsked() bool {
	switch {
	case d.quitting.Load():
		return false
	case !d.started.Load():
		d.showPending.Store(true)
		// The app may have started in between: whichever takes the
		// pending show shows it.
		if d.started.Load() && d.showPending.Swap(false) {
			mainStep(d, stepShow)
		}
	case d.current() == nil:
		log.Printf("instance: another launch asked for the window while the target is being chosen")
	default:
		// As the shortcut shows it: on macOS, the app hidden too.
		mainStep(d, stepShow)
	}
	return true
}
