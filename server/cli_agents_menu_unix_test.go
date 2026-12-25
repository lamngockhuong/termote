//go:build !windows

package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A Claude Code menu over the input box leaves the agent's status idle or
// done; list, wait and send read it off the screen.
func TestAgentsMenuOverBox(t *testing.T) {
	shortWait(t)
	tc, f := agentsTest(t, lines(0, 1))
	port, _ := tc.agentsPort()
	record := func(pane, status string) {
		f.setStatus(pane, status)
		tc.dispatch("agents", []string{"list"})
	}
	record("%2", "idle")
	m, _ := tc.activityLatest(port)
	mark := strconv.FormatUint(m, 10)
	record("%2", "working")
	// The turn ends and Claude Code draws the menu over the user's draft.
	f.setScreen(fixtureScreen(t, "2.1.352-menu-above-box-draft"))
	time.Sleep(agentCacheTTL)
	record("%2", "done")

	tc.stdout.Reset()
	err := tc.dispatch("agents", []string{"wait", "%2@" + mark})
	if exitCode(err) != agentsExitDialog || !strings.Contains(tc.stdout.String(), "web/ui (%2) waits on a dialog; see it: termote agents answer %2\n") {
		t.Errorf("wait: %v\n%s", err, tc.stdout)
	}

	tc.stdout.Reset()
	tc.dispatch("agents", []string{"list", "--json"})
	var l agentsListing
	json.Unmarshal(tc.stdout.Bytes(), &l)
	if len(l.Agents) < 2 || l.Agents[1].Pane != "%2" || l.Agents[1].Status != "blocked" {
		t.Errorf("list --json: %s", tc.stdout)
	}

	// A wait from after the turn's end has nothing to wait for, and says
	// the pane waits on a dialog.
	m, _ = tc.activityLatest(port)
	tc.stdout.Reset()
	err = tc.dispatch("agents", []string{"wait", "%2@" + strconv.FormatUint(m, 10)})
	if exitCode(err) != agentsExitIdle || !strings.Contains(tc.stdout.String(), "web/ui (%2) waits on a dialog; see it: termote agents answer %2\n") {
		t.Errorf("wait after: %v\n%s", err, tc.stdout)
	}

	// answer shows it, with how to pick.
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"answer", "%2"}); err != nil {
		t.Fatal(err)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "Dialog (select): Teach auto mode about your environment?\n") ||
		!strings.Contains(out, "  3. Don't show again\n") || !strings.Contains(out, "Answer: termote agents answer %2 <number> | cancel\n") {
		t.Errorf("answer:\n%s", out)
	}

	// send names the menu, and pastes nothing.
	tc.stdout.Reset()
	err = tc.dispatch("agents", []string{"send", "%2", "push it"})
	if err == nil || !strings.Contains(err.Error(), `(agent_blocked); it waits on the dialog "Teach auto mode about your environment?": termote agents answer <pane>`) {
		t.Errorf("send: %v", err)
	}
	f.mu.Lock()
	pasted := len(f.pasted)
	f.mu.Unlock()
	if pasted != 0 {
		t.Errorf("pasted %d", pasted)
	}
}

// menuWait is a wait on the idle pane %2 whose changes since mark an agents
// list has recorded.
type menuWait struct {
	*testCLI
	f    *agentsFake
	mark uint64
}

func newMenuWait(t *testing.T) *menuWait {
	t.Helper()
	shortWait(t)
	tc, f := agentsTest(t, lines(0, 1))
	f.setStatus("%2", "idle")
	tc.dispatch("agents", []string{"list"})
	port, _ := tc.agentsPort()
	m, err := tc.activityLatest(port)
	if err != nil {
		t.Fatal(err)
	}
	return &menuWait{tc, f, m}
}

// blocked lists the agents until %2 is recorded blocked.
func (w *menuWait) blocked(t *testing.T) {
	t.Helper()
	port, _ := w.agentsPort()
	for deadline := time.Now().Add(2 * menuCheckKeep); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		s, err := w.agentsSnapshot(port)
		if p, ok := findAgentPane(s, "%2"); err == nil && ok && p.status() == "blocked" {
			return
		}
	}
	t.Fatal("%2 was never blocked")
}

func (w *menuWait) wait() (code int, out string) {
	w.stdout.Reset()
	err := w.dispatch("agents", []string{"wait", "%2@" + strconv.FormatUint(w.mark, 10), "--timeout", "10s"})
	return exitCode(err), w.stdout.String()
}

const menuWaitDialog = "web/ui (%2) waits on a dialog; see it: termote agents answer %2\n"

// A wait on a pane reads the screen before it reports a dialog: a menu the
// user has just closed in the terminal is none, also when a first read
// fails; one of the agent's own status is, even with no card on the screen or
// with no screen to read.
func TestAgentsWaitMenuClosed(t *testing.T) {
	for name, tc := range map[string]struct {
		own   bool
		fails int32
	}{
		"a menu closed":                {},
		"a menu closed, a read failed": {fails: 1},
		"a dialog with no card":        {own: true},
		"a dialog, no screen":          {own: true, fails: 1000},
	} {
		t.Run(name, func(t *testing.T) {
			w := newMenuWait(t)
			if tc.own {
				w.f.setStatus("%2", "blocked")
			} else {
				w.f.setScreen(fixtureScreen(t, "2.1.352-menu-above-box-draft"))
			}
			w.blocked(t)
			w.f.setScreen(fixtureScreen(t, "2.1.352-draft-statusline"))
			settle()
			w.f.captureFails.Store(tc.fails)
			if tc.fails == 1 {
				// The server keeps a failed capture for agentCacheTTL, which
				// the real pause between polls outlasts.
				agentsWaitEvery = agentCacheTTL
			}
			code, out := w.wait()
			if tc.own && (code != agentsExitDialog || !strings.Contains(out, menuWaitDialog)) {
				t.Errorf("wait: exit %d %s", code, out)
			}
			if !tc.own && (code != 0 || !strings.Contains(out, "web/ui (%2) is done") || strings.Contains(out, "dialog")) {
				t.Errorf("wait: exit %d %s", code, out)
			}
		})
	}
}

// A menu that opened on a pane at rest, which the server's kept check does
// not know yet, ends the wait as a dialog, not as nothing to wait for.
func TestAgentsWaitMenuOpened(t *testing.T) {
	w := newMenuWait(t)
	settle()
	w.f.setScreen(fixtureScreen(t, "2.1.352-menu-above-box-draft"))
	if code, out := w.wait(); code != agentsExitDialog || !strings.Contains(out, menuWaitDialog) {
		t.Errorf("wait: exit %d %s", code, out)
	}
}

// A screen that does not answer keeps a wait little longer than its timeout,
// and no pane is looked at past it.
func TestAgentsWaitReadsEndAtTheDeadline(t *testing.T) {
	w := newMenuWait(t)
	port, _ := w.agentsPort()
	s, err := w.agentsSnapshot(port)
	p, ok := findAgentPane(s, "%2")
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
	settle()
	w.f.captureHeld.Store(true)
	start := time.Now()
	if w.anyScreenDialog(port, s, []string{p.key()}, start.Add(300*time.Millisecond)) {
		t.Error("a dialog on a screen that was not read")
	}
	if _, closed, err := w.dialogClosed(port, s, map[string]waitEnd{p.key(): waitDialog}, start); closed || err == nil {
		t.Errorf("closed %v, error %v", closed, err)
	}
	if d := time.Since(start); d < 300*time.Millisecond || d > 2*time.Second {
		t.Errorf("the reads took %v", d)
	}
	start = time.Now()
	w.anyScreenDialog(port, s, []string{p.key()}, start)
	if d := time.Since(start); d > 10*time.Millisecond {
		t.Errorf("a screen was read past the deadline (%v)", d)
	}
}

// wait --job (and so wait --mine, which reads the same jobs) reports a job
// whose Claude Code shows a menu over its box as waiting on a dialog: the
// server's own status says blocked, though Claude Code's says idle.
func TestAgentsWaitJobMenu(t *testing.T) {
	tc, f, _ := jobsCLI(t)
	j := addJob(t, tc, "--title", "Parser", "--pane", "web/api")
	tc.dispatch("agents", []string{"read", "%1"})
	f.setScreen(fixtureScreen(t, "2.1.352-menu-above-box-draft"))
	settle()
	if got := jobsOf(t, tc)[0].Live.Status; got != "blocked" {
		t.Errorf("job live status = %q, want blocked", got)
	}
	tc.stdout.Reset()
	err := tc.dispatch("agents", []string{"wait", "--job", j.ID, "--timeout", "2s"})
	if exitCode(err) != agentsExitDialog || !strings.Contains(tc.stdout.String(), "waits on a dialog; see it: termote agents answer %1") {
		t.Errorf("wait --job: exit %d %s", exitCode(err), tc.stdout)
	}
	// The user closes the menu in the terminal, not through Termote: no
	// dialog is reported again.
	f.setScreen(fixtureScreen(t, "2.1.352-draft-statusline"))
	settle()
	tc.stdout.Reset()
	err = tc.dispatch("agents", []string{"wait", "--job", j.ID, "--timeout", "2s"})
	if exitCode(err) != agentsExitIdle || strings.Contains(tc.stdout.String(), "waits on a dialog") {
		t.Errorf("wait --job, menu closed: exit %d %s", exitCode(err), tc.stdout)
	}
}

// A message Claude Code holds leaves its status done: list and wait say it
// waits, answer shows neither the message nor its sender, and never delivers.
func TestAgentsHeldMessage(t *testing.T) {
	shortConfirm(t)
	w := newMenuWait(t)
	w.f.setScreen(fixtureScreen(t, heldWide))
	time.Sleep(agentCacheTTL)
	w.f.setStatus("%2", "done")

	w.stdout.Reset()
	w.dispatch("agents", []string{"list", "--json"})
	var l agentsListing
	json.Unmarshal(w.stdout.Bytes(), &l)
	if len(l.Agents) < 2 || l.Agents[1].Pane != "%2" || l.Agents[1].Status != "blocked" {
		t.Errorf("list --json: %s", w.stdout)
	}
	w.stdout.Reset()
	err := w.dispatch("agents", []string{"wait", "%2@" + strconv.FormatUint(w.mark, 10)})
	if exitCode(err) != agentsExitDialog || !strings.Contains(w.stdout.String(), "waits on a dialog; see it: termote agents answer %2\n") {
		t.Errorf("wait: %v\n%s", err, w.stdout)
	}

	w.stdout.Reset()
	if err := w.dispatch("agents", []string{"answer", "%2"}); err != nil {
		t.Fatal(err)
	}
	out := w.stdout.String()
	for _, want := range []string{"Dialog (held): Held message from another session\n", "shown only to the user",
		"  1. Deny — drop it and tell the sender it was declined\n", "  2. Deliver this message to Claude (only the user chooses this, in the PWA or the terminal)\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("answer lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "PONG") || strings.Contains(out, "Demo") {
		t.Errorf("answer shows the message:\n%s", out)
	}
	if err := w.dispatch("agents", []string{"answer", "%2", "2"}); err == nil || !strings.Contains(err.Error(), "(answer_always_refused)") {
		t.Errorf("deliver: %v", err)
	}
	if err := w.dispatch("agents", []string{"answer", "%2", "--delegated"}); exitCode(err) != agentsExitNotDelegated {
		t.Errorf("delegated: %v", err)
	}
	w.f.mu.Lock()
	keys := len(w.f.keys)
	w.f.mu.Unlock()
	if keys != 0 {
		t.Errorf("keys sent: %d", keys)
	}

	// Refused, the same dialog shows again: a second message like it, or the
	// first not closed. The command says so, not that nothing happened.
	w.f.mu.Lock()
	w.f.onKeys = nil
	w.f.mu.Unlock()
	w.stdout.Reset()
	err = w.dispatch("agents", []string{"answer", "%2", "1"})
	if err == nil || !strings.Contains(err.Error(), "the answer was sent") || !strings.Contains(err.Error(), "a second message") ||
		!strings.Contains(err.Error(), "(held_same_dialog); read the dialog again before another answer: termote agents answer <pane>") {
		t.Errorf("deny: %v", err)
	}
	if out := w.stdout.String(); strings.Contains(out, "Answered") || strings.Contains(out, "PONG") {
		t.Errorf("deny:\n%s", out)
	}
}
