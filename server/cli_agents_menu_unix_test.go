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

// A wait on a pane reads the screen before it reports a dialog: a menu the
// user has just closed in the terminal is none, while one of the agent's own
// status is, even with no card on the screen.
func TestAgentsWaitMenuClosed(t *testing.T) {
	for name, own := range map[string]bool{"a menu closed": false, "a dialog with no card": true} {
		t.Run(name, func(t *testing.T) {
			shortWait(t)
			tc, f := agentsTest(t, lines(0, 1))
			port, _ := tc.agentsPort()
			f.setStatus("%2", "idle")
			tc.dispatch("agents", []string{"list"})
			m, _ := tc.activityLatest(port)
			if own {
				f.setStatus("%2", "blocked")
			} else {
				f.setScreen(fixtureScreen(t, "2.1.352-menu-above-box-draft"))
				settle()
			}
			// The menu once open is kept for longer than the test takes.
			for deadline := time.Now().Add(2 * menuCheckKeep); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
				tc.dispatch("agents", []string{"list"})
				if now, _ := tc.activityLatest(port); now > m {
					break
				}
			}
			f.setScreen(fixtureScreen(t, "2.1.352-draft-statusline"))
			settle()
			tc.stdout.Reset()
			err := tc.dispatch("agents", []string{"wait", "%2@" + strconv.FormatUint(m, 10), "--timeout", "2s"})
			if dialog := exitCode(err) == agentsExitDialog; dialog != own {
				t.Errorf("wait: exit %d %s", exitCode(err), tc.stdout)
			}
		})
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
