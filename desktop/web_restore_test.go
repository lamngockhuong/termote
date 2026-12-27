package main

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// webCLI is a target's Termote as the web access menu drives it: the
// options saved, restart with and without --dry-run, and status.
type webCLI struct {
	mu    sync.Mutex
	saved core.StartOptionsInfo
	// movedTo: web access comes on at this port, the saved one is in use.
	movedTo int
	// refuse: a dry run that opens Tailscale is refused with it;
	// refuseRun: only the change itself is.
	refuse, refuseRun string
	// old: a Termote before --dry-run.
	old bool
	// signsOut: opening Tailscale signs the devices out.
	signsOut bool
	down     bool
	// neverUp: the server stays down after a change.
	neverUp bool
	ran     []string
	// stdin is what each change got on its standard input.
	stdin []string
}

// runInput is run for a change with a password on its standard input.
func (f *webCLI) runInput(ctx context.Context, argv, env []string, stdin []byte) ([]byte, error) {
	f.mu.Lock()
	f.stdin = append(f.stdin, string(stdin))
	f.mu.Unlock()
	return f.run(ctx, argv, env)
}

func (f *webCLI) run(_ context.Context, argv, _ []string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fail := func(msg string) ([]byte, error) {
		return nil, &core.CommandError{Message: msg, Stderr: "[ERROR] " + msg + "\n"}
	}
	if slices.Contains(argv, "status") {
		b, _ := json.Marshal(map[string]any{"running": !f.down, "status": map[bool]string{false: "ok", true: "down"}[f.down],
			"port": f.saved.Port, "web": f.saved.Web, "lan": f.saved.LAN})
		return b, nil
	}
	args := argv[slices.Index(argv, "restart"):]
	dry := slices.Contains(args, "--dry-run")
	if dry && f.old {
		return fail("flag provided but not defined: -dry-run")
	}
	next, opens, fresh := f.saved, false, false
	for _, a := range args[1:] {
		name, v, _ := strings.Cut(a, "=")
		switch name {
		case "--web":
			next.Web = v != "false"
		case "--lan":
			next.LAN = v == "true"
		case "--tailscale":
			next.Tailscale, opens = v, true
		case "--no-tailscale":
			next.Tailscale = ""
		case "--cloudflare":
			next.Cloudflare = v
		case "--no-cloudflare":
			next.Cloudflare = ""
		case "--proxy-client-header":
			next.ProxyClientHeader = v
		case "--no-proxy-client-header":
			next.ProxyClientHeader = ""
		case "--port":
			next.Port, _ = strconv.Atoi(v)
		case "--mux":
			next.Mux = v
		case "--fresh":
			fresh = true
		}
	}
	if next.Web && !f.saved.Web && f.movedTo != 0 {
		next.PreviousPort, next.Port, next.PortMoved = f.saved.Port, f.movedTo, true
	}
	if !dry {
		f.ran = append(f.ran, strings.Join(args, " "))
	}
	if opens && f.refuse != "" {
		return fail(f.refuse)
	}
	if opens && !dry && f.refuseRun != "" {
		return fail(f.refuseRun)
	}
	if dry {
		next.DevicesWillSignOut = fresh || opens && f.signsOut
		return json.Marshal(next)
	}
	next.PortMoved, next.PreviousPort = false, 0
	f.saved, f.down = next, f.neverUp
	return nil, nil
}

// webDesktop is a desktop whose web access runs cli; each question is
// answered with the next of answers (Cancel once they ran out).
type webDesktop struct {
	*testDesktop
	cli      *webCLI
	asked    []question
	answers  []int
	messages []string
	refreshs int
	// phases are what the page was told runs.
	phases []string
}

func newWebDesktop(t *testing.T, cli *webCLI, answers ...int) *webDesktop {
	td := newServerDesktop(t)
	// A WSL distro runs Linux on every OS running the test.
	td.backend = &core.Backend{Target: core.WSLTarget("Ubuntu")}
	td.settings = core.NewSettingsStore(t.TempDir())
	td.webItem = application.NewMenuItemCheckbox("Web access", false)
	td.openWebItem, td.copyWebItem = application.NewMenuItem(""), application.NewMenuItem("")
	run := func(ctx context.Context, argv []string) ([]byte, error) { return cli.run(ctx, argv, nil) }
	td.startOpts = &core.StartOptions{Run: run, RunEnv: cli.run, RunInput: cli.runInput, Wait: 20 * time.Millisecond, Poll: time.Millisecond, GOOS: "linux"}
	w := &webDesktop{testDesktop: td, cli: cli, answers: answers}
	origProgress := showPageProgress
	t.Cleanup(func() { showPageProgress = origProgress })
	showPageProgress = func(_ *desktop, phase string) { w.phases = append(w.phases, phase) }
	origShow, origMax, origToggle, origMsg, origRefresh, origRead, origMain := showQuestion, maxButtons, newWebToggle, showWebMessage, refreshTarget, readWebStatus, onMainThread
	t.Cleanup(func() {
		showQuestion, maxButtons, newWebToggle, showWebMessage, refreshTarget, readWebStatus, onMainThread = origShow, origMax, origToggle, origMsg, origRefresh, origRead, origMain
	})
	onMainThread = func(fn func()) { fn() }
	maxButtons = func() int { return 4 }
	newWebToggle = func(tg core.Target) *core.WebToggle {
		return &core.WebToggle{Target: tg, Run: run, Wait: 20 * time.Millisecond, Poll: time.Millisecond}
	}
	readWebStatus = func(ctx context.Context, b *core.Backend) (core.ServerStatus, error) {
		return newWebToggle(b.Target).Status(ctx)
	}
	showWebMessage = func(_ *desktop, _ bool, msg string) { w.messages = append(w.messages, msg) }
	refreshTarget = func(*desktop) { w.refreshs++ }
	showQuestion = func(_ *desktop, _ context.Context, q question) int {
		w.asked = append(w.asked, q)
		if len(w.answers) == 0 {
			return q.cancel
		}
		a := w.answers[0]
		w.answers = w.answers[1:]
		return a
	}
	return w
}

func (w *webDesktop) remembered() (core.RemoteAccess, bool) {
	return w.settings.RemoteAccess(w.current().Target)
}

var exposed = core.RemoteAccess{LAN: true, Tailscale: "box.ts.net"}

func webOffCLI() *webCLI {
	return &webCLI{saved: core.StartOptionsInfo{Port: 7680, Mux: "tmux", HasService: true, SupportsTrustNetwork: true}}
}

// remember has w remember exposed.
func (w *webDesktop) remember(t *testing.T) {
	t.Helper()
	if err := w.settings.KeepRemoteAccess(w.current().Target, exposed); err != nil {
		t.Fatal(err)
	}
}

// Turning web access off remembers what it cleared; turning it on offers it
// in one dialog whose default is Cancel, opens it again without trusting the
// network, and forgets it.
func TestToggleWebRemembersAndRestores(t *testing.T) {
	cli := webOffCLI()
	cli.saved.Web, cli.saved.LAN, cli.saved.Tailscale = true, true, "box.ts.net"
	w := newWebDesktop(t, cli, 0)
	w.toggleWeb()
	if r, ok := w.remembered(); !ok || r != exposed || cli.saved.Web || cli.saved.LAN || cli.saved.Tailscale != "" {
		t.Fatalf("off: %+v %v %+v", r, ok, cli.saved)
	}
	if !strings.Contains(w.asked[0].message, "The app remembers them") {
		t.Fatalf("off asked:\n%s", w.asked[0].message)
	}

	w.answers, w.phases = []int{1}, nil
	w.toggleWeb()
	if got := slices.Compact(w.phases); !slices.Equal(got, []string{progressWebChecking, progressNone, progressWebRestarting, progressNone}) {
		t.Fatalf("the page was told %q", got)
	}
	q := w.asked[1]
	if !slices.Equal(q.buttons, []string{"This computer only", "As before", "Cancel"}) || q.def != 2 || q.cancel != 2 ||
		!strings.Contains(q.message, "• Tailscale: box.ts.net") || !strings.Contains(q.message, "• LAN") {
		t.Fatalf("on asked %+v", q)
	}
	if !cli.saved.Web || !cli.saved.LAN || cli.saved.Tailscale != "box.ts.net" {
		t.Fatalf("not as before: %+v", cli.saved)
	}
	if got := cli.ran[len(cli.ran)-1]; got != "restart --web=true --lan=true --tailscale=box.ts.net" {
		t.Fatalf("ran %q", got)
	}
	if _, ok := w.remembered(); ok || len(w.asked) != 2 || len(w.messages) != 0 || w.refreshs != 2 {
		t.Fatalf("after: remembered %v, asked %d, messages %q, refreshed %d", ok, len(w.asked), w.messages, w.refreshs)
	}
	if busy := w.gate.Busy(w.current().Target.ID); busy != "" {
		t.Fatalf("still held by %s", busy)
	}
}

// A cancelled or failed web off remembers nothing; one that clears nothing
// keeps what is remembered.
func TestToggleWebOffKeeps(t *testing.T) {
	for name, c := range map[string]struct {
		answer  int
		neverUp bool
	}{"cancelled": {answer: 1}, "failed": {neverUp: true}} {
		cli := webOffCLI()
		cli.saved.Web, cli.saved.LAN, cli.neverUp = true, true, c.neverUp
		w := newWebDesktop(t, cli, c.answer)
		w.toggleWeb()
		if r, ok := w.remembered(); ok {
			t.Errorf("%s: %+v", name, r)
		}
	}
	cli := webOffCLI()
	cli.saved.Web = true
	w := newWebDesktop(t, cli, 0)
	w.remember(t)
	w.toggleWeb()
	if r, ok := w.remembered(); !ok || r != exposed || cli.saved.Web {
		t.Fatalf("plain off: %+v %v %+v", r, ok, cli.saved)
	}
}

// Nothing remembered: the question it always was.
func TestToggleWebOnNothingRemembered(t *testing.T) {
	w := newWebDesktop(t, webOffCLI(), 0)
	w.toggleWeb()
	if len(w.asked) != 1 || !slices.Equal(w.asked[0].buttons, []string{"Turn on", "Cancel"}) || w.asked[0].def != 1 ||
		!strings.HasPrefix(w.asked[0].message, "Turn web access on?\n") {
		t.Fatalf("asked %+v", w.asked)
	}
	if !slices.Equal(w.cli.ran, []string{"restart --web"}) {
		t.Fatalf("ran %q", w.cli.ran)
	}
}

// This computer only opens nothing else, and Cancel (or no answer) runs
// nothing; both keep what is remembered.
func TestToggleWebOnNotAsBefore(t *testing.T) {
	for _, c := range []struct {
		name    string
		answers []int
		max     int
		ran     []string
		asked   int
	}{
		{"here", []int{0}, 4, []string{"restart --web"}, 1},
		{"cancel", []int{2}, 4, nil, 1},
		{"no answer", []int{-1}, 4, nil, 1},
		{"two buttons, here", []int{1, 0}, 2, []string{"restart --web"}, 2},
		{"two buttons, cancel", []int{1, 1}, 2, nil, 2},
		{"two buttons, no answer", []int{-1}, 2, nil, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWebDesktop(t, webOffCLI(), c.answers...)
			maxButtons = func() int { return c.max }
			w.remember(t)
			w.toggleWeb()
			if !slices.Equal(w.cli.ran, c.ran) || len(w.asked) != c.asked || w.cli.saved.LAN || w.cli.saved.Tailscale != "" {
				t.Fatalf("ran %q, asked %d, %+v", w.cli.ran, len(w.asked), w.cli.saved)
			}
			if r, ok := w.remembered(); !ok || r != exposed {
				t.Fatalf("forgotten: %+v %v", r, ok)
			}
		})
	}
}

// With two buttons the first question is a yes or no about opening again:
// the label "No" is what makes No the default of a MessageBox.
func TestToggleWebTwoButtonsAsBefore(t *testing.T) {
	w := newWebDesktop(t, webOffCLI(), 0)
	maxButtons = func() int { return 2 }
	w.remember(t)
	w.toggleWeb()
	q := w.asked[0]
	if len(w.asked) != 1 || len(q.buttons) != 2 || q.buttons[1] != "No" || q.def != 1 || !strings.Contains(q.message, "Yes opens them again") {
		t.Fatalf("asked %+v", w.asked)
	}
	if !w.cli.saved.LAN || !w.cli.saved.Web {
		t.Fatalf("%+v", w.cli.saved)
	}
}

// A refusal, before the question or of the change itself, is shown with this
// computer only on offer, and what is remembered stays.
func TestToggleWebRestoreRefused(t *testing.T) {
	for name, c := range map[string]struct {
		set     func(*webCLI)
		answers []int
		why     string
	}{
		"dry run": {func(f *webCLI) { f.refuse = "tailscale is not logged in" }, []int{0}, "tailscale is not logged in"},
		"change":  {func(f *webCLI) { f.refuseRun = "tailscale serve failed" }, []int{1, 0}, "tailscale serve failed"},
		"old":     {func(f *webCLI) { f.old = true }, []int{0}, core.ErrStartOptionsOld.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			cli := webOffCLI()
			c.set(cli)
			w := newWebDesktop(t, cli, c.answers...)
			w.remember(t)
			w.toggleWeb()
			q := w.asked[len(w.asked)-1]
			if len(w.asked) != len(c.answers) || !strings.Contains(q.message, c.why) || q.buttons[0] != "This computer only" || q.def != 1 {
				t.Fatalf("asked %+v", w.asked)
			}
			if !cli.saved.Web || cli.saved.LAN || cli.saved.Tailscale != "" || cli.ran[len(cli.ran)-1] != "restart --web" {
				t.Fatalf("%q %+v", cli.ran, cli.saved)
			}
			if _, ok := w.remembered(); !ok {
				t.Fatal("forgotten")
			}
		})
	}
}

// A server that did not come back is told as an error: there is nothing to
// turn on.
func TestToggleWebRestoreServerDown(t *testing.T) {
	cli := webOffCLI()
	cli.neverUp = true
	w := newWebDesktop(t, cli, 1)
	w.remember(t)
	w.toggleWeb()
	if len(w.asked) != 1 || len(w.messages) != 1 || !strings.Contains(w.messages[0], "did not come back") {
		t.Fatalf("asked %d, messages %q", len(w.asked), w.messages)
	}
	if _, ok := w.remembered(); !ok {
		t.Fatal("forgotten")
	}
}

// A port that moved is named before and after; devices signed out have the
// app pair again.
func TestToggleWebRestoreMovedAndSignedOut(t *testing.T) {
	cli := webOffCLI()
	cli.movedTo, cli.signsOut = 17680, true
	w := newWebDesktop(t, cli, 1)
	w.remember(t)
	paired, origPair := 0, pairTarget
	t.Cleanup(func() { pairTarget = origPair })
	pairTarget = func(_ *desktop, _ context.Context, tg core.Target) (bool, string) {
		if tg.ID == w.current().Target.ID {
			paired++
		}
		return true, ""
	}
	w.toggleWeb()
	if msg := w.asked[0].message; !strings.Contains(msg, "port 17680 instead") || !strings.Contains(msg, "has to pair again") {
		t.Fatalf("asked:\n%s", msg)
	}
	if len(w.messages) != 1 || !strings.Contains(w.messages[0], "17680") {
		t.Fatalf("messages %q", w.messages)
	}
	if paired != 1 {
		t.Fatalf("paired %d times", paired)
	}
}

// settingsDesktop is a webDesktop whose pairings are counted.
func settingsDesktop(t *testing.T, cli *webCLI, answers ...int) (*webDesktop, *int) {
	w := newWebDesktop(t, cli, answers...)
	paired, orig := 0, pairTarget
	t.Cleanup(func() { pairTarget = orig })
	pairTarget = func(*desktop, context.Context, core.Target) (bool, string) { paired++; return true, "" }
	return w, &paired
}

// portAndPassword is a change in Settings that turns web access on and moves
// more than that.
func portAndPassword() core.StartChange {
	return core.StartChange{Web: new(true), Port: new(7700), Password: new("correct horse")}
}

// Turning web access off in Settings remembers what the same change cleared,
// as the CLI named it; one that fails, is cancelled or clears nothing leaves
// what is remembered.
func TestSettingsWebOffRemembers(t *testing.T) {
	old := core.RemoteAccess{Cloudflare: "old.example.com"}
	off := core.StartChange{Web: new(false), LAN: new(false), Tailscale: new("")}
	for name, c := range map[string]struct {
		change  core.StartChange
		exposed bool
		neverUp bool
		answer  int
		want    core.RemoteAccess
	}{
		"cleared":        {off, true, false, 0, exposed},
		"cancelled":      {off, true, false, 1, old},
		"failed":         {off, true, true, 0, old},
		"clears nothing": {core.StartChange{Web: new(false)}, false, false, 0, old},
		"web stays on":   {core.StartChange{LAN: new(false), Tailscale: new("")}, true, false, 0, old},
	} {
		t.Run(name, func(t *testing.T) {
			cli := webOffCLI()
			cli.saved.Web, cli.neverUp = true, c.neverUp
			if c.exposed {
				cli.saved.LAN, cli.saved.Tailscale = exposed.LAN, exposed.Tailscale
			}
			w, _ := settingsDesktop(t, cli, c.answer)
			if err := w.settings.KeepRemoteAccess(w.current().Target, old); err != nil {
				t.Fatal(err)
			}
			if _, err := w.applyStartOptions(context.Background(), c.change); (err != nil) != c.neverUp {
				t.Fatal(err)
			}
			if r, ok := w.remembered(); !ok || r != c.want {
				t.Fatalf("remembered %+v %v", r, ok)
			}
		})
	}
}

// Turning it on in Settings asks once, with Cancel the default, and keeps the
// rest of the change (the port, the password) with either answer.
func TestSettingsWebOnOffers(t *testing.T) {
	for _, c := range []struct {
		name     string
		answers  []int
		max      int
		asBefore bool
		asked    int
	}{
		{"here", []int{0}, 4, false, 1},
		{"as before", []int{1}, 4, true, 1},
		{"two buttons, as before", []int{0}, 2, true, 1},
		{"two buttons, here", []int{1, 0}, 2, false, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			cli := webOffCLI()
			w, paired := settingsDesktop(t, cli, c.answers...)
			maxButtons = func() int { return c.max }
			w.remember(t)
			ans, err := w.applyStartOptions(context.Background(), portAndPassword())
			if err != nil || !ans.Applied || !ans.DevicesSignedOut || !ans.Paired || *paired != 1 {
				t.Fatalf("%+v %v, paired %d", ans, err, *paired)
			}
			if len(w.asked) != c.asked {
				t.Fatalf("asked %+v", w.asked)
			}
			for i, q := range w.asked {
				if q.def != q.cancel || q.def != len(q.buttons)-1 {
					t.Errorf("question %d: default %d, cancel %d of %q", i, q.def, q.cancel, q.buttons)
				}
				for _, want := range []string{"has to pair again", "The password you typed"} {
					if !strings.Contains(q.message, want) {
						t.Errorf("question %d lacks %q:\n%s", i, want, q.message)
					}
				}
			}
			for _, want := range []string{"https://box.ts.net", "at this computer's address, port 7700"} {
				if !strings.Contains(w.asked[0].message, want) {
					t.Errorf("lacks %q:\n%s", want, w.asked[0].message)
				}
			}
			got := core.RemoteAccessOf(cli.saved)
			_, kept := w.remembered()
			if !cli.saved.Web || cli.saved.Port != 7700 || (got == exposed) != c.asBefore || kept == c.asBefore {
				t.Fatalf("saved %+v, remembered %v", cli.saved, kept)
			}
			if !slices.Equal(cli.stdin, []string{"correct horse\n"}) || len(cli.ran) != 1 ||
				!strings.Contains(cli.ran[0], "--fresh --password-stdin") || strings.Contains(cli.ran[0], "trust-network") {
				t.Fatalf("ran %q with %q", cli.ran, cli.stdin)
			}
			if busy := w.gate.Busy(w.current().Target.ID); busy != "" {
				t.Fatalf("still held by %s", busy)
			}
		})
	}
}

// Cancel, or no answer, runs nothing and keeps what is remembered.
func TestSettingsWebOnCancelled(t *testing.T) {
	for _, answer := range []int{2, -1} {
		w, _ := settingsDesktop(t, webOffCLI(), answer)
		w.remember(t)
		ans, err := w.applyStartOptions(context.Background(), portAndPassword())
		if _, ok := w.remembered(); err != nil || ans.Applied || len(w.cli.ran) != 0 || !ok || w.refreshs != 0 {
			t.Fatalf("%d: %+v %v, ran %q, remembered %v", answer, ans, err, w.cli.ran, ok)
		}
	}
}

// A refusal of as before, at the dry run or at the change, says why and
// offers the user's change for this computer only, whole.
func TestSettingsWebOnRefused(t *testing.T) {
	for name, c := range map[string]struct {
		set     func(*webCLI)
		answers []int
		why     string
		ran     int
		applied bool
		fails   bool
	}{
		"dry run":            {func(f *webCLI) { f.refuse = "not logged in" }, []int{0}, "not logged in", 1, true, false},
		"dry run, cancelled": {func(f *webCLI) { f.refuse = "not logged in" }, []int{1}, "not logged in", 0, false, false},
		"change":             {func(f *webCLI) { f.refuseRun = "serve failed" }, []int{1, 0}, "serve failed", 2, true, false},
		"change, cancelled":  {func(f *webCLI) { f.refuseRun = "serve failed" }, []int{1, 1}, "serve failed", 1, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			cli := webOffCLI()
			c.set(cli)
			w, _ := settingsDesktop(t, cli, c.answers...)
			w.remember(t)
			ans, err := w.applyStartOptions(context.Background(), portAndPassword())
			if (err != nil) != c.fails || ans.Applied != c.applied || len(cli.ran) != c.ran {
				t.Fatalf("%+v %v, ran %q", ans, err, cli.ran)
			}
			q := w.asked[len(w.asked)-1]
			if len(w.asked) != len(c.answers) || !strings.Contains(q.message, c.why) || !strings.Contains(q.message, "The password you typed") ||
				q.buttons[0] != "This computer only" || q.def != 1 {
				t.Fatalf("asked %+v", w.asked)
			}
			on := c.applied && !c.fails
			if cli.saved.Web != on || (cli.saved.Port == 7700) != on || core.RemoteAccessOf(cli.saved) != (core.RemoteAccess{}) {
				t.Fatalf("saved %+v", cli.saved)
			}
			if r, ok := w.remembered(); !ok || r != exposed {
				t.Fatalf("remembered %+v %v", r, ok)
			}
		})
	}
}

// A server that did not come back leaves nothing to offer: the page gets the
// error.
func TestSettingsWebOnServerDown(t *testing.T) {
	cli := webOffCLI()
	cli.neverUp = true
	w, _ := settingsDesktop(t, cli, 1)
	w.remember(t)
	ans, err := w.applyStartOptions(context.Background(), portAndPassword())
	if _, ok := w.remembered(); err == nil || !ans.Applied || len(w.asked) != 1 || !ok {
		t.Fatalf("%+v %v, asked %d, remembered %v", ans, err, len(w.asked), ok)
	}
}

// A change that sets one of the values itself gets the usual dialog, trusts
// the network for a LAN the user turns on, and drops what was remembered once
// it runs; so does one with web access on already.
func TestSettingsWebOnUsersChoice(t *testing.T) {
	for name, c := range map[string]struct {
		change core.StartChange
		webOn  bool
		answer int
		kept   bool
		flag   string
	}{
		"lan":       {core.StartChange{Web: new(true), LAN: new(true)}, false, 0, false, "--trust-network"},
		"header":    {core.StartChange{Web: new(true), ProxyClientHeader: new("X-Real-IP")}, false, 0, false, "--proxy-client-header=X-Real-IP"},
		"cancelled": {core.StartChange{Web: new(true), LAN: new(true)}, false, 1, true, ""},
		"on before": {core.StartChange{LAN: new(true)}, true, 0, false, "--trust-network"},
		"port only": {core.StartChange{Port: new(7700)}, true, 0, true, "--port=7700"},
	} {
		t.Run(name, func(t *testing.T) {
			cli := webOffCLI()
			cli.saved.Web = c.webOn
			w, _ := settingsDesktop(t, cli, c.answer)
			w.remember(t)
			if _, err := w.applyStartOptions(context.Background(), c.change); err != nil {
				t.Fatal(err)
			}
			if len(w.asked) != 1 || !slices.Equal(w.asked[0].buttons, []string{"Apply", "Cancel"}) || strings.Contains(w.asked[0].message, "As before") {
				t.Fatalf("asked %+v", w.asked)
			}
			if _, ok := w.remembered(); ok != c.kept || !strings.Contains(strings.Join(cli.ran, "|"), c.flag) || cli.saved.Tailscale != "" {
				t.Fatalf("remembered %v, ran %q", ok, cli.ran)
			}
		})
	}
}

// What one place remembers, the other offers.
func TestWebRememberedAcrossMenuAndSettings(t *testing.T) {
	cli := webOffCLI()
	cli.saved.Web, cli.saved.LAN, cli.saved.Tailscale = true, true, "box.ts.net"
	w, _ := settingsDesktop(t, cli, 0, 1)
	off := core.StartChange{Web: new(false), LAN: new(false), Tailscale: new("")}
	if _, err := w.applyStartOptions(context.Background(), off); err != nil {
		t.Fatal(err)
	}
	w.toggleWeb()
	if _, ok := w.remembered(); ok || core.RemoteAccessOf(cli.saved) != exposed || len(w.asked) != 2 {
		t.Fatalf("menu: %+v, remembered %v", cli.saved, ok)
	}
	w.answers = []int{0, 1}
	w.toggleWeb()
	if _, err := w.applyStartOptions(context.Background(), core.StartChange{Web: new(true)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.remembered(); ok || core.RemoteAccessOf(cli.saved) != exposed || len(w.asked) != 4 {
		t.Fatalf("settings: %+v, remembered %v", cli.saved, ok)
	}
}
