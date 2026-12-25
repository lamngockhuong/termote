package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// Desktop notifications of `termote gate watch --notify`: when the machine
// becomes overloaded or a disk almost full, and when that is over. They hold
// fixed words and numbers only.

const (
	gateNotifyAgain = 5 * time.Minute
	gateNotifyWait  = 15 * time.Second
	gateNotifyTitle = "Termote"
)

type gateNotifier struct {
	send func(ctx context.Context, title, text string) error
	logf func(format string, a ...any)
	ctx  context.Context
	stop context.CancelFunc

	seen   gateVerdict  // the last verdict
	told   gateVerdict  // what the user was told last, "" once it was over
	why    []gateReason // what has to be over for that
	last   time.Time
	unseen time.Time // since when some of that is not measured, zero while it is
	order  sync.Mutex
	failed sync.Once
	sent   sync.WaitGroup
}

func newGateNotifier(logf func(string, ...any)) *gateNotifier {
	n := &gateNotifier{send: sendGateNotification, logf: logf}
	n.ctx, n.stop = context.WithCancel(context.Background())
	return n
}

// close ends what is still being sent, so the watcher's process ends with it.
func (n *gateNotifier) close() {
	n.stop()
	n.sent.Wait()
}

// update tells the user when it matters: a trouble seen twice in a row, at most
// one every gateNotifyAgain, and its end only when the trouble was told. known
// says whether the number a reason was about was measured this time: without it
// the trouble is not over, only out of sight.
func (n *gateNotifier) update(res gateResult, known func(gateReason) bool, now time.Time) {
	twice := n.seen == res.Verdict
	n.seen = res.Verdict
	unknown := func(x gateReason) bool { return !known(x) }
	switch res.Verdict {
	case gateHold, gateClean:
		// The trouble may have moved on since it was told.
		n.why, n.unseen = slices.DeleteFunc(n.why, known), time.Time{}
		for _, x := range res.Reasons {
			if x.Level == res.Verdict {
				n.why = append(n.why, x)
			}
		}
		if !twice || n.told == res.Verdict || !n.last.IsZero() && now.Sub(n.last) < gateNotifyAgain {
			return
		}
		n.told, n.last = res.Verdict, now
		text := "The machine is overloaded: %s. Heavy commands wait."
		if res.Verdict == gateClean {
			text = "A disk is almost full: %s."
		}
		n.tell(fmt.Sprintf(text, gateReasonText(res.worst())))
	case gateGo, gateThrottle:
		switch {
		case n.told == "":
		case !slices.ContainsFunc(n.why, unknown):
			n.told, n.why, n.unseen = "", nil, time.Time{}
			n.tell("The machine has room again.")
		case n.unseen.IsZero():
			n.unseen = now
		case now.Sub(n.unseen) >= gateNotifyAgain:
			n.told, n.why, n.unseen = "", nil, time.Time{} // out of sight for good, as a disk taken away
		}
	}
}

// worst is the first reason as grave as the verdict.
func (r gateResult) worst() gateReason {
	for _, x := range r.Reasons {
		if x.Level == r.Verdict {
			return x
		}
	}
	return gateReason{}
}

// tell sends without holding up the watcher, one after the other.
func (n *gateNotifier) tell(text string) {
	n.sent.Add(1)
	go func() {
		defer n.sent.Done()
		n.order.Lock()
		defer n.order.Unlock()
		if err := n.send(n.ctx, gateNotifyTitle, text); err != nil && n.ctx.Err() == nil {
			n.failed.Do(func() { n.logf("gate watcher: desktop notifications do not work: %v", err) })
		}
	}()
}

// gateNotifyCommand is a program that shows a notification.
type gateNotifyCommand struct {
	name string
	args []string
}

// gateNotifyCommands lists what to try, in order. powershell is Windows
// PowerShell's absolute path, "" without one.
func gateNotifyCommands(goos, powershell, title, text string) []gateNotifyCommand {
	var out []gateNotifyCommand
	switch goos {
	case "windows":
	case "darwin":
		out = append(out, gateNotifyCommand{"/usr/bin/osascript", []string{"-e", "display notification " + appleQuote(text) + " with title " + appleQuote(title)}})
	default:
		out = append(out, gateNotifyCommand{"notify-send", []string{"--app-name=" + title, "--", title, text}})
	}
	if powershell != "" {
		out = append(out, gateNotifyCommand{powershell, []string{"-NoProfile", "-NonInteractive", "-EncodedCommand", encodePowerShell(toastScript(title, text))}})
	}
	return out
}

func appleQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// toastScript shows a toast in the name of Windows PowerShell, which Windows
// already knows: a program without a Start menu entry may show none.
func toastScript(title, text string) string {
	return "$ErrorActionPreference = 'Stop'\n" +
		"$m = [Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]\n" +
		"$x = $m::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)\n" +
		"$t = $x.GetElementsByTagName('text')\n" +
		"[void]$t.Item(0).AppendChild($x.CreateTextNode(" + psQuote(title) + "))\n" +
		"[void]$t.Item(1).AppendChild($x.CreateTextNode(" + psQuote(text) + "))\n" +
		"$m::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe').Show([Windows.UI.Notifications.ToastNotification]::new($x))\n"
}

// gatePowerShell is Windows PowerShell on Windows and under WSL. A variable
// for tests.
var gatePowerShell = sync.OnceValue(func() string {
	if runtime.GOOS == "windows" {
		return setupShellPathOS()
	}
	return detectWSLWindows(systemScope()).powershell
})

func sendGateNotification(ctx context.Context, title, text string) error {
	// Under WSL it is looked for on a Windows drive.
	powershell, _ := gateTry(ctx, machineLooks, "powershell", func() (string, error) { return gatePowerShell(), nil })
	return runNotifyCommands(ctx, gateNotifyCommands(runtime.GOOS, powershell, title, text))
}

// runNotifyCommands runs them until one works.
func runNotifyCommands(ctx context.Context, list []gateNotifyCommand) error {
	last := errors.New("this system has no program for them")
	for _, x := range list {
		// PATH may name folders of a dead disk.
		path, err := gateTry(ctx, machineLooks, "program "+x.name, func() (string, error) { return exec.LookPath(x.name) })
		if err != nil {
			last = fmt.Errorf("%s: %w", baseName(x.name), err)
			continue
		}
		ctx, stop := context.WithTimeout(ctx, gateNotifyWait)
		cmd := exec.CommandContext(ctx, path, x.args...)
		cmd.SysProcAttr = setupSysProcAttr()
		if runtime.GOOS != "windows" {
			cmd.Dir = "/" // a Windows program cannot start in every Linux folder
		}
		cmd.WaitDelay = time.Second
		var said bytes.Buffer
		cmd.Stderr = &said
		err = cmd.Run()
		stop()
		if err == nil {
			return nil
		}
		last = fmt.Errorf("%s: %w %s", baseName(x.name), err, cutLabel(said.String()))
	}
	return last
}
