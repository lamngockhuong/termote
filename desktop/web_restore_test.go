package main

import (
	"context"
	"encoding/json"
	"slices"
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
	next, opens := f.saved, false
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
		next.DevicesWillSignOut = opens && f.signsOut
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
	td.startOpts = &core.StartOptions{Run: run, RunEnv: cli.run, Wait: 20 * time.Millisecond, Poll: time.Millisecond, GOOS: "linux"}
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

// remembered is what was on when web access went off, names the last names.
func (w *webDesktop) remembered() (core.RemoteAccess, bool) {
	return w.settings.WebOffAccess(w.current().Target)
}

func (w *webDesktop) names() core.RemoteNames { return w.settings.LastNames(w.current().Target) }

var exposed = core.RemoteAccess{LAN: true, RemoteNames: core.RemoteNames{Tailscale: "box.ts.net"}}

func webOffCLI() *webCLI {
	return &webCLI{saved: core.StartOptionsInfo{Port: 7680, Mux: "tmux", HasService: true, SupportsTrustNetwork: true}}
}

// remember has web access gone off with exposed on.
func (w *webDesktop) remember(t *testing.T) {
	t.Helper()
	was := core.StartPreview{Current: core.StartOptionsInfo{Web: true, LAN: exposed.LAN, Tailscale: exposed.Tailscale}}
	if err := w.settings.KeepRemoteAccess(w.current().Target, was); err != nil {
		t.Fatal(err)
	}
}

// Turning web access off remembers what it cleared; turning it on offers it
// in one dialog whose default is Cancel, opens it again without trusting the
// network, and forgets that it was on, not its name.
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
	if _, ok := w.remembered(); ok || w.names() != exposed.RemoteNames || len(w.asked) != 2 || len(w.messages) != 0 || w.refreshs != 2 {
		t.Fatalf("after: remembered %v, asked %d, messages %q, refreshed %d", ok, len(w.asked), w.messages, w.refreshs)
	}
	if busy := w.gate.Busy(w.current().Target.ID); busy != "" {
		t.Fatalf("still held by %s", busy)
	}
}

// A cancelled or failed web off remembers nothing; one with nothing else on
// leaves nothing to offer, and keeps the names.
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
	if r, ok := w.remembered(); ok || w.names() != exposed.RemoteNames || cli.saved.Web {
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

// This computer only opens nothing else and keeps the names; Cancel (or no
// answer) runs nothing and forgets nothing.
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
			if r, ok := w.remembered(); ok != (c.ran == nil) || w.names() != exposed.RemoteNames {
				t.Fatalf("remembered %+v %v, names %+v", r, ok, w.names())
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
// computer only on offer, and the names stay.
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
			if w.names() != exposed.RemoteNames {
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

// Settings applies exactly what its switches say after the usual question,
// with something remembered too: nothing opens that the change does not name.
func TestSettingsWebOnAsksTheUsual(t *testing.T) {
	for name, c := range map[string]struct {
		change core.StartChange
		ran    string
		want   core.RemoteAccess
	}{
		"web alone": {core.StartChange{Web: new(true)}, "restart --web=true", core.RemoteAccess{}},
		"one name": {core.StartChange{Web: new(true), Tailscale: new("box.ts.net")}, "restart --web=true --tailscale=box.ts.net",
			core.RemoteAccess{RemoteNames: exposed.RemoteNames}},
		"lan": {core.StartChange{Web: new(true), LAN: new(true)}, "restart --web=true --lan=true --trust-network", core.RemoteAccess{LAN: true}},
	} {
		t.Run(name, func(t *testing.T) {
			cli := webOffCLI()
			w := newWebDesktop(t, cli, 0)
			w.remember(t)
			ans, err := w.applyStartOptions(context.Background(), c.change)
			if err != nil || !ans.Applied || !slices.Equal(cli.ran, []string{c.ran}) || core.RemoteAccessOf(cli.saved) != c.want {
				t.Fatalf("%+v %v, ran %q, saved %+v", ans, err, cli.ran, cli.saved)
			}
			if len(w.asked) != 1 || !slices.Equal(w.asked[0].buttons, []string{"Apply", "Cancel"}) ||
				strings.Contains(w.asked[0].message, "box.ts.net") != (c.want.Tailscale != "") {
				t.Fatalf("asked %+v", w.asked)
			}
			// On now, whatever was on before is not what goes off next.
			if r, ok := w.remembered(); ok || w.names() != exposed.RemoteNames {
				t.Fatalf("remembered %+v, names %+v", r, w.names())
			}
		})
	}
}

// The page reads the last names once web access is off, and one switch turned
// off alone leaves its name; a change that fails or is cancelled leaves
// nothing.
func TestSettingsRemembersNames(t *testing.T) {
	for name, c := range map[string]struct {
		change  core.StartChange
		neverUp bool
		answer  int
		names   core.RemoteNames
		webOff  bool
	}{
		"web off":    {core.StartChange{Web: new(false), LAN: new(false), Tailscale: new("")}, false, 0, exposed.RemoteNames, true},
		"one switch": {core.StartChange{Tailscale: new("")}, false, 0, exposed.RemoteNames, false},
		"cancelled":  {core.StartChange{Tailscale: new("")}, false, 1, core.RemoteNames{}, false},
		"failed":     {core.StartChange{Tailscale: new("")}, true, 0, core.RemoteNames{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			cli := webOffCLI()
			cli.saved.Web, cli.saved.LAN, cli.saved.Tailscale, cli.neverUp = true, true, "box.ts.net", c.neverUp
			w := newWebDesktop(t, cli, c.answer)
			if _, err := w.applyStartOptions(context.Background(), c.change); (err != nil) != c.neverUp {
				t.Fatal(err)
			}
			st, err := w.readStartOptions(context.Background())
			if err != nil || st.LastNames != c.names {
				t.Fatalf("the page reads %+v %v", st.LastNames, err)
			}
			if _, ok := w.remembered(); ok != c.webOff {
				t.Fatalf("on at web off: %v", ok)
			}
		})
	}
}

// As before opens what was on when web access went off, from Settings too,
// and not a name used earlier.
func TestToggleWebAsBeforeNotEarlierNames(t *testing.T) {
	cli := webOffCLI()
	cli.saved.Web, cli.saved.LAN, cli.saved.Tailscale = true, true, "box.ts.net"
	w := newWebDesktop(t, cli, 0, 0, 1)
	if _, err := w.applyStartOptions(context.Background(), core.StartChange{Tailscale: new("")}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.applyStartOptions(context.Background(), core.StartChange{Web: new(false), LAN: new(false)}); err != nil {
		t.Fatal(err)
	}
	w.toggleWeb()
	if msg := w.asked[2].message; !strings.Contains(msg, "• LAN") || strings.Contains(msg, "Tailscale") {
		t.Fatalf("asked:\n%s", msg)
	}
	if got := cli.ran[len(cli.ran)-1]; got != "restart --web=true --lan=true" || w.names() != exposed.RemoteNames {
		t.Fatalf("ran %q, names %+v", got, w.names())
	}
	// Everything off, then web access: nothing to offer, the plain question.
	w.answers = []int{0, 0, 0}
	if _, err := w.applyStartOptions(context.Background(), core.StartChange{LAN: new(false)}); err != nil {
		t.Fatal(err)
	}
	w.toggleWeb()
	w.toggleWeb()
	if q := w.asked[len(w.asked)-1]; !slices.Equal(q.buttons, []string{"Turn on", "Cancel"}) || !cli.saved.Web {
		t.Fatalf("asked %+v", q)
	}
}
