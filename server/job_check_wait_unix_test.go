//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// heldCheckTest is a checked job whose agent said it is done, over a server
// whose follower reads every few milliseconds.
func heldCheckTest(t *testing.T, cfg func(*checkTest) worktreeSetupConfig) *checkTest {
	t.Helper()
	ct := newCheckTest(t, cfg)
	ct.agent.follower.every = 5 * time.Millisecond
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.snapshot()
	return ct
}

func (ct *checkTest) automation(on bool) {
	ct.t.Helper()
	s := ct.agent.dispatch.cfg.get()
	s.Enabled = on
	if err := ct.agent.dispatch.cfg.set(s); err != nil {
		ct.t.Fatal(err)
	}
}

// A held request is let go by everything that changes whether the server
// still judges the job's turns, in the ledger or out of it.
func TestActivityHoldCheckPending(t *testing.T) {
	ask := func(ct *checkTest) { ct.addAsk(map[string]any{"text": "Which?", "job": ct.id}) }
	for name, c := range map[string]struct {
		before, change func(*checkTest)
		pending        bool // after the change
	}{
		"Automation turned off": {change: func(ct *checkTest) { ct.automation(false) }},
		"Automation turned on": {before: func(ct *checkTest) { ct.automation(false) },
			change: func(ct *checkTest) { ct.automation(true) }, pending: true},
		"a question asked": {change: ask},
		"the question closed": {before: ask, pending: true, change: func(ct *checkTest) {
			id := ct.asks("full")[0]["id"].(string)
			if code, out := ct.do("socket", http.MethodPost, "/api/mux/asks/"+id+"/close", map[string]any{"pane": "w1:pa", "answer": "that"}); code != http.StatusOK {
				ct.t.Fatalf("close = %d %v", code, out)
			}
		}},
		"the approval taken back": {change: func(ct *checkTest) { ct.edit(func(j *job) { j.Run.Approval = nil }) }},
		"other check commands":    {change: func(ct *checkTest) { ct.setCheck(worktreeSetupConfig{Check: []string{"make other"}}) }},
		"the check starts":        {pending: true, change: func(ct *checkTest) { ct.edit(func(j *job) { j.check().State = checkRunning }) }},
		"the check's result": {change: func(ct *checkTest) {
			ct.edit(func(j *job) { j.State, j.check().State = "review", checkPassed })
		}},
	} {
		t.Run(name, func(t *testing.T) {
			ct := heldCheckTest(t, nil)
			if c.before != nil {
				c.before(ct)
			}
			q := url.Values{"jobs": {"1"}, "job": {ct.id}, "ms": {"20000"}}
			q.Set("mark", holdMarkOf(t, holdRequest(ct.agent, q)))
			got := make(chan *httptest.ResponseRecorder, 1)
			go func() { got <- holdRequest(ct.agent, q) }()
			waitHolds(t, ct.agent, 1)
			select {
			case rec := <-got:
				t.Fatalf("answered with nothing changed: %d %s", rec.Code, rec.Body)
			case <-time.After(100 * time.Millisecond):
			}
			c.change(ct)
			select {
			case rec := <-got:
				if holdMarkOf(t, rec) == q.Get("mark") {
					t.Error("the mark did not change")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("still held after the change")
			}
			if v := ct.view("full"); (v["checkPending"] == true) != c.pending {
				t.Errorf("checkPending %v, want %t", v["checkPending"], c.pending)
			}
		})
	}
}

// A wait on a job whose turn the server judges goes on until the check
// passed or failed for good, then ends long before the held pause would.
func TestWaitHeldUntilTheCheckEnds(t *testing.T) {
	// judged ends the run there is and has the turn judged, with rounds
	// messages sent before.
	judged := func(rounds int) func(*checkTest) {
		return func(ct *checkTest) {
			ct.edit(func(j *job) { j.Check = &jobCheck{Rounds: rounds} })
			ct.rounds(2)
		}
	}
	failing := func(*checkTest) worktreeSetupConfig { return worktreeSetupConfig{Check: []string{"exit 1"}} }
	for name, c := range map[string]struct {
		cfg  func(*checkTest) worktreeSetupConfig
		mine bool
		end  func(ct *checkTest)
		text string
	}{
		"passed":       {end: judged(0), text: "Its check passed"},
		"passed, mine": {mine: true, end: judged(0), text: "Its check passed"},
		"failed":       {cfg: failing, text: "Its check failed (check_failed)", end: judged(checkRoundsMost)},
		// Nothing of it is in the ledger.
		"Automation turned off": {end: func(ct *checkTest) { ct.automation(false) }, text: "ended a turn"},
	} {
		t.Run(name, func(t *testing.T) {
			ct := heldCheckTest(t, c.cfg)
			tc, s, _, self := mineCLI(t)
			most := agentsHoldMost
			agentsHoldMost = time.Minute
			t.Cleanup(func() { agentsHoldMost = most })
			for _, route := range []string{"GET /api/mux/jobs", "GET /api/mux/asks", "GET " + activityHoldRoute, "POST /api/mux/jobs/" + ct.id + "/event"} {
				s.set(route, func(w http.ResponseWriter, r *http.Request) { ct.mux.ServeHTTP(w, onLocalSocket(r)) })
			}
			args := []string{"wait", "--job", ct.id, "--timeout", "50s"}
			if c.mine {
				args = []string{"wait", "--mine", "--timeout", "50s"}
				ct.edit(func(j *job) { j.CreatedBy = self })
			}
			// The turn ended and the check runs: past the grace, still waiting.
			ct.edit(func(j *job) { j.check().State = checkRunning })
			ended := make(chan error, 1)
			go func() { ended <- tc.dispatch("agents", args) }()
			select {
			case err := <-ended:
				t.Fatalf("ended while the server judges the turn: %v %s%s", err, tc.stdout, tc.stderr)
			case <-time.After(5 * agentsWaitGrace):
			}
			waitHolds(t, ct.agent, 1)
			c.end(ct)
			select {
			case err := <-ended:
				if err != nil || !strings.Contains(tc.stdout.String(), c.text) {
					t.Errorf("%v: %s%s", err, tc.stdout, tc.stderr)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("still waits after the check")
			}
		})
	}
}
