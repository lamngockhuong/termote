package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pendingText(w pendingWork) string {
	s := fmt.Sprintf("%v %s", w.Pending, w.Reason)
	if w.Until != nil {
		s += " " + w.Until.Format(time.RFC3339)
	}
	return s
}

// wantPending fails unless a finds want at now: "false " or "true job",
// with the time it lasts when it has one.
func wantPending(t *testing.T, a *agentAPI, now time.Time, want string) {
	t.Helper()
	snap, err := a.freshSnapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := pendingText(a.pendingWork(snap, now)); got != want {
		t.Errorf("pending %q, want %q", got, want)
	}
}

func TestPendingFound(t *testing.T) {
	now := time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC)
	at := func(min int) time.Time { return now.Add(time.Duration(min) * time.Minute) }
	for name, c := range map[string]struct {
		add  func(p *pendingFound)
		want string
	}{
		"nothing":            {func(*pendingFound) {}, "false "},
		"over":               {func(p *pendingFound) { p.addUntil(pendingWakeup, now) }, "false "},
		"the later of two":   {func(p *pendingFound) { p.addUntil(pendingCheck, at(20)); p.addUntil(pendingWakeup, at(5)) }, "true check 2026-12-13T01:20:00Z"},
		"the later, second":  {func(p *pendingFound) { p.addUntil(pendingCheck, at(5)); p.addUntil(pendingWakeup, at(20)) }, "true wakeup 2026-12-13T01:20:00Z"},
		"the first open one": {func(p *pendingFound) { p.add(pendingJob); p.add(pendingBackground) }, "true job"},
		"open, and a time":   {func(p *pendingFound) { p.addUntil(pendingWakeup, at(20)); p.add(pendingBackground) }, "true background 2026-12-13T01:20:00Z"},
	} {
		p := &pendingFound{now: now}
		c.add(p)
		if got := pendingText(p.work()); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// What the dispatcher would start is pending, and only that: each way a job
// waits for the user, or for nothing, is not.
func TestPendingWorkJobs(t *testing.T) {
	now := time.Now()
	self := askSelfClaim()
	lease := func(step string) *jobDispatch {
		return &jobDispatch{Lease: &jobLease{At: now, PID: self.PID, ProcStart: self.ProcStart, Step: step}}
	}
	for name, c := range map[string]struct {
		op   func(t *testing.T, jt *jobsTest, j job)
		want string
	}{
		"approved": {func(*testing.T, *jobsTest, job) {}, "true job"},
		"not approved": {func(t *testing.T, jt *jobsTest, j job) {
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.Run.Approval = nil })
		}, "false "},
		"no run": {func(t *testing.T, jt *jobsTest, j job) {
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.Run = nil })
		}, "false "},
		"changed since": {func(t *testing.T, jt *jobsTest, j job) {
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.Prompt = "other" })
		}, "false "},
		"waits on another": {func(t *testing.T, jt *jobsTest, j job) {
			o, err := jt.agent.jobs.create(job{Title: "first", State: "active", Workspace: "w1"})
			if err != nil {
				t.Fatal(err)
			}
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.After = []string{o.ID}; approveNow(j) })
		}, "false "},
		"an open question": {func(t *testing.T, jt *jobsTest, j job) {
			if err := jt.agent.jobs.changeFile(func(f *jobFile) error {
				f.Asks = append(f.Asks, ask{ID: "Q1", Text: "Which?", Job: j.ID, State: askOpen, Updated: now})
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}, "false "},
		"failed to start": {func(t *testing.T, jt *jobsTest, j job) {
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.Dispatch = &jobDispatch{Failed: true} })
		}, "false "},
		"its workspace closed": {func(t *testing.T, jt *jobsTest, _ job) {
			jt.setGroups(repoGroup("w9", "/src/web"))
		}, "false "},
		"Automation off": {func(_ *testing.T, jt *jobsTest, _ job) { jt.agent.dispatch.cfg.cur.Enabled = false }, "false "},
		"no dispatcher":  {func(_ *testing.T, jt *jobsTest, _ job) { jt.agent.dispatch = nil }, "false "},
		"finished": {func(t *testing.T, jt *jobsTest, j job) {
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.State = "done"; j.Dispatch = lease(leaseSetup) })
		}, "false "},
		// No agent works while a start is under way, and nextDispatch has
		// nothing to start.
		"picked": {func(_ *testing.T, jt *jobsTest, j job) { jt.agent.dispatch.take(j.ID) }, "true job"},
		"being set up": {func(t *testing.T, jt *jobsTest, j job) {
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.Dispatch = lease(leaseSetup) })
		}, "true job"},
		"a dialog at its start": {func(t *testing.T, jt *jobsTest, j job) {
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.Dispatch = lease(leaseDialog) })
		}, "false "},
		"its prompt to be typed": {func(t *testing.T, jt *jobsTest, j job) { withPrompt(t, jt, j) }, "true job"},
		"its prompt just typed": {func(t *testing.T, jt *jobsTest, j job) {
			withPrompt(t, jt, j)
			at := now.Add(-pendingPromptGrace + time.Second)
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.Dispatch.Prompt, j.Dispatch.PromptAt = false, &at })
		}, "true job"},
		"at rest since its prompt": {func(t *testing.T, jt *jobsTest, j job) {
			withPrompt(t, jt, j)
			at := now.Add(-pendingPromptGrace)
			set(t, jt.agent.jobs, j.ID, func(j *job) { j.Dispatch.Prompt, j.Dispatch.PromptAt = false, &at })
		}, "false "},
		"a dialog before its prompt": {func(t *testing.T, jt *jobsTest, j job) {
			withPrompt(t, jt, j)
			setPaneStatus(jt.f, "blocked")
		}, "false "},
	} {
		t.Run(name, func(t *testing.T) {
			jt := newRepoTest(t)
			stubUnattended(t, true)
			jt.agent.dispatch = newDispatcher(jt.dir)
			jt.agent.dispatch.cfg.cur.Enabled = true
			j := approvedJob(t, jt.agent.jobs, "a", "")
			c.op(t, jt, j)
			wantPending(t, jt.agent, now, c.want)
		})
	}
}

// withPrompt gives j the agent in w1:pa, its prompt not typed yet.
func withPrompt(t *testing.T, jt *jobsTest, j job) {
	t.Helper()
	ag, err := jt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	set(t, jt.agent.jobs, j.ID, func(j *job) {
		j.State, j.Agent, j.Dispatch = "active", &ag, &jobDispatch{AgentKey: ag.Key, Prompt: true}
	})
}

// A ledger this server only reads tells nothing.
func TestPendingWorkReadOnlyLedger(t *testing.T) {
	jt := newJobsTest(t)
	if err := os.WriteFile(filepath.Join(jt.dir, "jobs.json"), []byte(`{"v":9999,"jobs":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := newJobStore(jt.dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, readOnly := store.jobs(); !readOnly {
		t.Fatal("not read only")
	}
	jt.agent.jobs, jt.agent.dispatch = store, newDispatcher(jt.dir)
	wantPending(t, jt.agent, time.Now(), "false ")
}

// A chained job is pending as soon as the dispatcher would start it: not
// before the job it goes on from passed, nor when that work changed since.
func TestPendingWorkChain(t *testing.T) {
	cs := newChainStarts(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	cs.start(a)
	set(t, cs.a.jobs, a, func(j *job) { j.Dispatch.Prompt, j.Dispatch.PromptAt = false, nil })
	now := time.Now()
	wantPending(t, cs.a, now, "false ")
	cs.passes(a, "review")
	if n := cs.next(); n != b {
		t.Fatalf("next %q", n)
	}
	wantPending(t, cs.a, now, "true job")
	gitIn(t, got(t, cs.a.jobs, a).Worktree.Dir, "commit", "-q", "--allow-empty", "-m", "more")
	wantPending(t, cs.a, now, "false ")
}

// newPendingCheckTest is newCheckTest a while after the prompt was typed.
func newPendingCheckTest(t *testing.T) *checkTest {
	t.Helper()
	ct := newCheckTest(t, nil)
	ct.edit(func(j *job) {
		at := j.Dispatch.PromptAt.Add(-pendingPromptGrace)
		j.Dispatch.PromptAt = &at
	})
	return ct
}

// From the end of the agent's turn to the end of its check the job is
// pending at every step, so nothing between them lets the computer sleep.
func TestPendingWorkCheck(t *testing.T) {
	ct := newPendingCheckTest(t)
	wantPending(t, ct.agent, ct.at, "true check")
	ct.commit("a.txt")
	ct.say("assistant", "Done.\nTERMOTE-JOB: done")
	wantPending(t, ct.agent, ct.at, "true check")
	// It waits for a slot of termote gate: until the longest wait is over.
	ct.edit(func(j *job) { at := ct.at; j.Check = &jobCheck{State: checkRunning, RunID: "r", Waiting: &at} })
	wantPending(t, ct.agent, ct.at.Add(time.Minute), "true check "+ct.at.Add(checkSlotWait).Format(time.RFC3339))
	wantPending(t, ct.agent, ct.at.Add(checkSlotWait), "false ")
	// It runs: until its time limit, Automation turned off meanwhile too.
	running := func(limit time.Duration) string {
		return "true check " + ct.at.Add(limit).Format(time.RFC3339)
	}
	ct.edit(func(j *job) { at := ct.at; j.Check = &jobCheck{State: checkRunning, At: &at} })
	wantPending(t, ct.agent, ct.at, running(21*time.Minute))
	ct.agent.dispatch.cfg.cur.Enabled = false
	wantPending(t, ct.agent, ct.at, running(21*time.Minute))
	wantPending(t, ct.agent, ct.at.Add(21*time.Minute), "false ")
	ct.setCheck(worktreeSetupConfig{Check: []string{ct.passes()}, CheckTimeout: maxCheckTimeout})
	wantPending(t, ct.agent, ct.at, running(time.Hour))
	ct.agent.setup = nil
	wantPending(t, ct.agent, ct.at, running(time.Hour))
}

func TestPendingWorkCheckTurn(t *testing.T) {
	for name, c := range map[string]struct {
		op   func(ct *checkTest)
		want string
	}{
		"a message to send": {func(ct *checkTest) {
			next := ct.at.Add(30 * time.Minute)
			ct.edit(func(j *job) {
				j.Check = &jobCheck{TurnTS: "2027-01-01T00:00:00Z", Nudge: &checkNudge{Kind: nudgeMark, State: nudgePending, At: ct.at, Next: &next}}
			})
		}, "true check"},
		"its agent gone": {func(ct *checkTest) {
			ct.f.mu.Lock()
			defer ct.f.mu.Unlock()
			ct.f.snap.Groups[0].Tabs[0].Panes[0].Agent = nil
			ct.f.found = false
		}, "true check"},
		"judged, and given back": {func(ct *checkTest) {
			ct.edit(func(j *job) { j.Check = &jobCheck{TurnTS: "2027-01-01T00:00:00Z"} })
		}, "false "},
		"in review":      {func(ct *checkTest) { ct.edit(func(j *job) { j.State = "review" }) }, "false "},
		"on a dialog":    {func(ct *checkTest) { setPaneStatus(ct.f, "blocked") }, "false "},
		"a question":     {func(ct *checkTest) { ct.addAsk(map[string]any{"text": "Which?", "job": ct.id}) }, "false "},
		"Automation off": {func(ct *checkTest) { ct.agent.dispatch.cfg.cur.Enabled = false }, "false "},
	} {
		t.Run(name, func(t *testing.T) {
			ct := newPendingCheckTest(t)
			c.op(ct)
			wantPending(t, ct.agent, ct.at, c.want)
		})
	}
}

func TestPendingWorkSessions(t *testing.T) {
	background := scheduledRow("2026-12-13T01:00:01Z", `{"backgroundTaskId":"bsh1"}`)
	at := wakeupMade.Add(time.Minute)
	for name, c := range map[string]struct {
		rows string
		op   func(jt *jobsTest)
		now  time.Time
		want string
	}{
		"at rest":              {"", nil, at, "false "},
		"a wakeup":             {wakeupRow(t, "set"), nil, at, "true wakeup 2026-12-13T01:46:00Z"},
		"it is late":           {wakeupRow(t, "set"), nil, wakeupAt.Add(wakeupGrace - time.Second), "true wakeup 2026-12-13T01:46:00Z"},
		"it never came":        {wakeupRow(t, "set"), nil, wakeupAt.Add(wakeupGrace), "false "},
		"a background command": {background, nil, at, "true background"},
		"both":                 {wakeupRow(t, "set") + background, nil, at, "true background 2026-12-13T01:46:00Z"},
		"waits on a dialog":    {wakeupRow(t, "set") + background, func(jt *jobsTest) { setPaneStatus(jt.f, "blocked") }, at, "false "},
		"the session ended": {wakeupRow(t, "set") + background, func(jt *jobsTest) {
			jt.f.mu.Lock()
			defer jt.f.mu.Unlock()
			jt.f.found = false
		}, at, "false "},
		"another agent": {wakeupRow(t, "set") + background, func(jt *jobsTest) {
			jt.f.mu.Lock()
			defer jt.f.mu.Unlock()
			jt.f.session.Agent = "codex"
		}, at, "false "},
		"a pane without an agent": {wakeupRow(t, "set"), func(jt *jobsTest) {
			jt.f.mu.Lock()
			defer jt.f.mu.Unlock()
			jt.f.snap.Groups[0].Tabs[0].Panes[0].Agent = nil
		}, at, "false "},
		"its folder cannot be read": {wakeupRow(t, "set"), func(jt *jobsTest) {
			jt.f.mu.Lock()
			defer jt.f.mu.Unlock()
			jt.f.session.ClaudeDir = filepath.Join(jt.dir, "none")
		}, at, "false "},
	} {
		t.Run(name, func(t *testing.T) {
			jt := newJobsTest(t)
			if err := os.WriteFile(jt.path, []byte(jobsTranscript+c.rows), 0o600); err != nil {
				t.Fatal(err)
			}
			if c.op != nil {
				c.op(jt)
			}
			wantPending(t, jt.agent, c.now, c.want)
		})
	}
}

func TestPendingWorkRoute(t *testing.T) {
	jt := newRepoTest(t)
	stubUnattended(t, true)
	jt.agent.dispatch = newDispatcher(jt.dir)
	jt.agent.dispatch.cfg.cur.Enabled = true
	j := approvedJob(t, jt.agent.jobs, "secret-title", "")
	for _, as := range []string{"socket", "full"} {
		if code, out := jt.do(as, http.MethodGet, pendingWorkRoute, nil); code != http.StatusOK || out["pending"] != true || out["reason"] != pendingJob || len(out) != 2 {
			t.Errorf("%s = %d %v", as, code, out)
		}
	}
	if code, out := jt.do("view", http.MethodGet, pendingWorkRoute, nil); code != http.StatusForbidden || out["code"] != "view_only" {
		t.Errorf("view = %d %v", code, out)
	}
	if code, _ := jt.do("full", http.MethodPost, pendingWorkRoute, map[string]any{}); code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", code)
	}
	cross := httptest.NewRequest(http.MethodGet, pendingWorkRoute, nil)
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(jt.mux, cross); rec.Code != http.StatusForbidden {
		t.Errorf("another site = %d", rec.Code)
	}
	rec := serve(jt.mux, httptest.NewRequest(http.MethodGet, pendingWorkRoute, nil))
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control %q", rec.Header().Get("Cache-Control"))
	}
	// Three fields, none of them a name.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	for k := range fields {
		if k != "pending" && k != "reason" && k != "until" {
			t.Errorf("field %q", k)
		}
	}
	for _, name := range []string{"secret-title", j.ID, "w1", "src", testSessionID} {
		if strings.Contains(rec.Body.String(), name) {
			t.Errorf("the answer names %q: %s", name, rec.Body)
		}
	}
}

// brokenMux cannot read its panes.
type brokenMux struct{ *fakeWriter }

func (brokenMux) Snapshot(context.Context) (Snapshot, error) {
	return Snapshot{}, errors.New("secret detail")
}

func TestPendingWorkUnreadable(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.m = brokenMux{jt.f}
	code, out := jt.do("full", http.MethodGet, pendingWorkRoute, nil)
	if code != http.StatusInternalServerError || strings.Contains(fmt.Sprint(out), "secret") {
		t.Errorf("= %d %v", code, out)
	}
}

// The bridge refuses the route, and a machine's is never asked for one.
func TestPendingWorkOnThisMachineOnly(t *testing.T) {
	if machineRouteRe.MatchString(strings.TrimPrefix(pendingWorkRoute, "/api/mux/")) {
		t.Error("forwarded to a machine")
	}
	for _, origin := range []string{"password", "socket"} {
		if !machineForbidden(pendingWorkRoute, authInfo{Kind: authMachine, Role: roleFull, OriginAuth: origin}) {
			t.Errorf("answered over the bridge for %s", origin)
		}
	}
}
