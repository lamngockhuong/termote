//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// approvedJobView is a job to do whose claude run in mode may start as
// cliStart says.
func approvedJobView(mode, cliStart string) jobView {
	return jobView{job: job{ID: "0123456789abcdef", Title: "Fix it", State: "todo", Workspace: "w", Prompt: "fix it",
		Run: &jobRun{Kind: "claude", Mode: mode}}, RunView: &runView{Approved: cliStart == "run_approved", Digest: "d1", CLIStart: cliStart}}
}

// runStartCLI is a CLI whose scripted server has job j, then, once its start
// was asked for, each of after in turn, the last one for good.
func runStartCLI(t *testing.T, j jobView, after ...jobView) (*testCLI, *scripted) {
	t.Helper()
	every := agentsRunStartEvery
	agentsRunStartEvery = time.Millisecond
	t.Cleanup(func() { agentsRunStartEvery = every })
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	var asked, reads atomic.Int32
	s.set("GET /api/mux/jobs", func(w http.ResponseWriter, r *http.Request) {
		now := j
		if asked.Load() > 0 && len(after) > 0 {
			now = after[min(int(reads.Add(1))-1, len(after)-1)]
		}
		if now.ID == "" {
			jsonAnswer(map[string]any{"jobs": []jobView{}})(w, r)
			return
		}
		jsonAnswer(map[string]any{"jobs": []jobView{now}})(w, r)
	})
	s.set("POST /api/mux/jobs/"+j.ID+"/run/start", func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		b, _ := json.Marshal(map[string]any{"job": j})
		answer(http.StatusAccepted, string(b))(w, r)
	})
	return tc, s
}

const runStartPath = "/api/mux/jobs/0123456789abcdef/run/start"

func TestAgentsStartApprovedJob(t *testing.T) {
	j := approvedJobView("bypass", "run_approved")
	leased := func(step, pane string) jobView {
		v := j
		v.Dispatch = &jobDispatch{Lease: &jobLease{Step: step, Pane: pane}}
		return v
	}
	started := j
	started.State, started.Agent, started.Dispatch = "active", &jobAgent{PaneID: "%7"}, &jobDispatch{Prompt: true, Used: true}

	tc, s := runStartCLI(t, j, leased("tab", ""), leased("tab", ""), leased("agent", "%7"), started)
	if err := tc.dispatch("agents", []string{"start", "--job", j.ID}); err != nil {
		t.Fatalf("%v (%s)", err, tc.stderr)
	}
	out := tc.stdout.String()
	for _, want := range []string{"Starting claude in bypass mode for job " + j.ID, "  tab\n", "  agent\n", "Started claude in bypass mode in pane %7", "sends it the prompt", "termote agents wait --job " + j.ID} {
		if strings.Count(out, want) != 1 {
			t.Errorf("%q not once in\n%s", want, out)
		}
	}
	var sent map[string]any
	json.Unmarshal([]byte(strings.TrimPrefix(lastPost(s, runStartPath), runStartPath+" ")), &sent)
	if len(sent) != 3 || sent["digest"] != "d1" || sent["name"] != "" || sent["startedBy"] != "" {
		t.Errorf("sent %v", sent)
	}
	if lastPost(s, "/api/mux/tabs") != "" || lastPost(s, "/api/mux/panes/") != "" {
		t.Errorf("the command started one itself: %q", s.posts)
	}

	// What else it names goes along, to be compared.
	tc, s = runStartCLI(t, j, started)
	if err := tc.dispatch("agents", []string{"start", "--job", j.ID, "--workspace", "w", "--kind", "claude", "--mode", "plan", "--worktree", "b", "--base", "main", "--name", "n", "do it"}); err != nil {
		t.Fatal(err)
	}
	if last := lastPost(s, runStartPath); !strings.Contains(last, `"workspace":"w"`) || !strings.Contains(last, `"kind":"claude"`) || !strings.Contains(last, `"mode":"plan"`) ||
		!strings.Contains(last, `"branch":"b"`) || !strings.Contains(last, `"base":"main"`) || !strings.Contains(last, `"name":"n"`) || !strings.Contains(last, `"prompt":"do it"`) {
		t.Errorf("sent %s", last)
	}
	tc, s = runStartCLI(t, j)
	if err := tc.dispatch("agents", []string{"start", "--job", j.ID, "--workspace", "nope"}); err == nil || !strings.Contains(err.Error(), `no workspace is named "nope"`) || len(s.posts) != 0 {
		t.Errorf("an unknown workspace: %v %q", err, s.posts)
	}
}

func TestAgentsStartApprovedJobEnds(t *testing.T) {
	j := approvedJobView("bypass", "run_approved")
	with := func(d *jobDispatch) jobView { v := j; v.Dispatch = d; return v }
	ended := j
	ended.State = "abandoned"
	for what, c := range map[string]struct {
		after jobView
		want  string
		code  int
	}{
		"dialog":  {with(&jobDispatch{Lease: &jobLease{Step: leaseDialog, Pane: "%7"}}), "waits on a dialog: termote agents answer %7", agentsExitDialog},
		"failed":  {with(&jobDispatch{Error: "tab"}), "did not start for job " + j.ID + ": " + startFailureText("tab") + "; try again", 1},
		"moved":   {with(&jobDispatch{Error: "run_mismatch"}), startFailureText(errRunMismatch) + "; try again", 1},
		"stopped": {with(&jobDispatch{Error: "bind", Failed: true}), startFailureText("bind") + "; the user looks at it in the PWA", 1},
		"left": {with(&jobDispatch{Error: tabLeft, Cause: paneNotShown, Failed: true}),
			startFailureText(tabLeft) + "; cause: " + startFailureText(paneNotShown) + "; the user looks", 1},
		"unknown": {j, "unknown; try again", 1},
		"ended":   {ended, "was set to abandoned while", 1},
		"removed": {jobView{}, "was removed", 1},
	} {
		tc, _ := runStartCLI(t, j, c.after)
		err := tc.dispatch("agents", []string{"start", "--job", j.ID})
		if out := tc.stdout.String() + err.Error(); exitCode(err) != c.code || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d %s", what, exitCode(err), out)
		}
	}

	// Still under way when the wait ends; the server gone meanwhile.
	most := agentsRunStartWait
	agentsRunStartWait = 20 * time.Millisecond
	t.Cleanup(func() { agentsRunStartWait = most })
	tc, _ := runStartCLI(t, j, with(&jobDispatch{Lease: &jobLease{Step: "setup"}}))
	if err := tc.dispatch("agents", []string{"start", "--job", j.ID}); err == nil || !strings.Contains(err.Error(), "still under way") {
		t.Errorf("long: %v", err)
	}
	agentsRunStartWait = most
	tc, s := runStartCLI(t, j)
	s.set("POST "+runStartPath, func(w http.ResponseWriter, r *http.Request) {
		s.set("GET /api/mux/jobs", answer(http.StatusInternalServerError, `{"error":"x"}`))
		answer(http.StatusAccepted, `{}`)(w, r)
	})
	if err := tc.dispatch("agents", []string{"start", "--job", j.ID}); err == nil || !strings.Contains(err.Error(), "the start of job "+j.ID+" goes on") {
		t.Errorf("server gone: %v", err)
	}
	s.set("GET /api/mux/jobs", jsonAnswer(map[string]any{"jobs": []jobView{j}}))
	s.set("POST "+runStartPath, hangUp)
	if err := tc.dispatch("agents", []string{"start", "--job", j.ID}); err == nil {
		t.Error("no answer to the start")
	}
}

func TestAgentsStartApprovedJobRefused(t *testing.T) {
	j := approvedJobView("bypass", "run_approved")
	for code, want := range map[string]string{
		"run_mismatch":     "leave out what the run already says",
		"run_changed":      "the job changed",
		"run_stopped":      "see why",
		"run_bound":        "start the task without --job",
		"run_no_workspace": "open its repository",
	} {
		tc, s := runStartCLI(t, j)
		s.set("POST "+runStartPath, answer(http.StatusConflict, `{"error":"no","code":"`+code+`"}`))
		err := tc.dispatch("agents", []string{"start", "--job", j.ID})
		if err == nil || !strings.Contains(err.Error(), code) || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "nothing was started") {
			t.Errorf("%s: %v", code, err)
		}
	}
}

// A job that waits for the user starts nothing, and says so.
func TestAgentsStartUnapprovedJob(t *testing.T) {
	blocked := approvedJobView("bypass", "run_unapproved")
	blocked.RunView.Blocked = "run_no_repo"
	older := approvedJobView("bypass", "")
	derived := approvedJobView("auto", "run_used")
	derived.Run.ApprovedFrom = &jobRunSource{Source: scheduleSource, ID: "s1"}
	olderPlan := approvedJobView("plan", "")
	olderPlan.RunView.Approved = true
	for what, c := range map[string]struct {
		j    jobView
		want string
	}{
		"never approved": {approvedJobView("bypass", "run_unapproved"), "waits for the user to approve its run (claude, bypass mode) in the PWA (run_unapproved)"},
		"blocked":        {blocked, "(it cannot be approved as it is: run_no_repo)"},
		"used":           {approvedJobView("bypass", "run_used"), "approve it again in the PWA"},
		"a schedule's":   {derived, "its approval is its schedule's or trigger's"},
		"older server":   {older, "older than this command"},
		"older, plan":    {olderPlan, "older than this command"},
	} {
		tc, s := runStartCLI(t, c.j)
		err := tc.dispatch("agents", []string{"start", "--workspace", "w", "--kind", "claude", "--job", c.j.ID})
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "nothing was started") || len(s.posts) != 0 {
			t.Errorf("%s: %v, posts %q", what, err, s.posts)
		}
	}
	// A bypass the command names itself is refused before all that.
	tc, s := runStartCLI(t, approvedJobView("bypass", "run_approved"))
	if err := tc.dispatch("agents", []string{"start", "--job", "0123456789abcdef", "--kind", "claude", "--mode", "bypass"}); err == nil ||
		!strings.Contains(err.Error(), "only the user picks a mode") || len(s.posts) != 0 {
		t.Errorf("--mode bypass: %v %q", err, s.posts)
	}
	// Without an approved run the workspace and the kind are needed.
	tc, _ = runStartCLI(t, approvedJobView("plan", ""))
	for _, args := range [][]string{{"--job", "0123456789abcdef"}, {"--job", "0123456789abcdef", "--mode", "plan"}, {"--kind", "claude"}} {
		if err := tc.dispatch("agents", append([]string{"start"}, args...)); exitCode(err) != 2 {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// A job that cannot start now is refused before anything is asked for.
func TestAgentsStartJobNotStartable(t *testing.T) {
	dispatching, asked := approvedJobView("bypass", "run_approved"), approvedJobView("bypass", "run_approved")
	dispatching.BlockedBy = blockDispatching
	asked.OpenAsks = []string{"Q1", "Q2"}
	for want, j := range map[string]jobView{"job_dispatching": dispatching, "answer Q1 Q2 (job_open_ask)": asked} {
		tc, s := runStartCLI(t, j)
		if err := tc.dispatch("agents", []string{"start", "--job", j.ID}); err == nil || !strings.Contains(err.Error(), want) || len(s.posts) != 0 {
			t.Errorf("%s: %v %q", want, err, s.posts)
		}
	}
	tc, s := runStartCLI(t, asked)
	if err := tc.dispatch("agents", []string{"start", "--job", "nope"}); err == nil || !strings.Contains(err.Error(), "no job nope") {
		t.Errorf("no job: %v", err)
	}
	s.set("GET /api/mux/jobs", hangUp)
	if err := tc.dispatch("agents", []string{"start", "--job", asked.ID}); err == nil || len(s.posts) != 0 {
		t.Errorf("no ledger: %v", err)
	}
}

// On a machine the approved mode is never used, and the command says so.
func TestApprovedStartOnMachine(t *testing.T) {
	tc, _ := runStartCLI(t, approvedJobView("bypass", "run_approved"))
	tc.machine = agentsTarget{id: "m1", label: "Box"}
	for _, j := range []jobView{approvedJobView("bypass", "run_approved"), approvedJobView("plan", "run_approved")} {
		tc.stdout.Reset()
		if ok, err := tc.approvedStart(j); ok || err != nil || !strings.Contains(tc.stdout.String(), "a run's mode is used only by the Termote it is on") {
			t.Errorf("%s: %v %v %s", j.Run.Mode, ok, err, tc.stdout)
		}
	}
	tc.stdout.Reset()
	if ok, err := tc.approvedStart(approvedJobView("plan", "")); ok || err != nil || tc.stdout.Len() != 0 {
		t.Errorf("not approved: %v %v %s", ok, err, tc.stdout)
	}
}

func TestPrintRunStartJob(t *testing.T) {
	for want, j := range map[string]jobView{
		"now with start --job, once)": approvedJobView("bypass", "run_approved"),
		"now with start --job)":       approvedJobView("plan", "run_approved"),
		"schedule or trigger was good for one start": func() jobView {
			j := approvedJobView("auto", "run_used")
			j.Run.ApprovedFrom, j.RunView.Used = &jobRunSource{Source: scheduleSource}, true
			return j
		}(),
		"Last failure: the agent's trust or folder dialog was closed; retry it once you can answer the dialog (dialog_closed)": func() jobView {
			j := approvedJobView("bypass", "run_used")
			j.RunView.Used, j.Dispatch = true, &jobDispatch{Failed: true, Used: true, Error: "dialog_closed"}
			return j
		}(),
		"good for one start, made already": func() jobView {
			j := approvedJobView("bypass", "run_used")
			j.RunView.Used = true
			return j
		}(),
	} {
		var b strings.Builder
		if printRun(&b, j); !strings.Contains(b.String(), want) {
			t.Errorf("no %q in %s", want, b.String())
		}
	}
}

// A chained job goes by its own waits, not by whether the job before is
// done, and never starts as one without a run.
func TestAgentsStartChainedJob(t *testing.T) {
	chainedView := func(cliStart string, waits ...autoWait) jobView {
		j := approvedJobView("bypass", cliStart)
		j.After = []string{jid(1)}
		j.Run.AfterCheck, j.Run.Worktree = true, &jobRunTree{Branch: "feat/b"}
		j.AutoWaits = waits
		return j
	}
	args := []string{"start", "--job", "0123456789abcdef"}
	for want, j := range map[string]jobView{
		"waits for job " + jid(1) + " to pass its check (job_waits); nothing was started": chainedView("run_approved", autoWait{jid(1), chainWaitCheck}),
		"waits for the user to approve its run (claude, bypass mode)":                     chainedView("run_unapproved"),
	} {
		tc, s := runStartCLI(t, j)
		if err := tc.dispatch("agents", append(args, "--workspace", "w", "--kind", "claude")); err == nil || !strings.Contains(err.Error(), want) || len(s.posts) != 0 {
			t.Errorf("%s: %v %q", want, err, s.posts)
		}
	}
	// Its job before is only in review, or was found to need a merge by an
	// earlier round: the server is asked.
	j := chainedView("run_approved", autoWait{jid(1), chainWaitMerge})
	j.WaitsOn, j.BlockedBy = []string{jid(1)}, blockWaitsOn
	started := j
	started.State, started.Agent = "active", &jobAgent{PaneID: "%7"}
	tc, s := runStartCLI(t, j, started)
	if err := tc.dispatch("agents", args); err != nil || lastPost(s, runStartPath) == "" {
		t.Errorf("not asked: %v %q", err, s.posts)
	}
	j.OpenAsks = []string{"Q1"}
	tc, _ = runStartCLI(t, j)
	if err := tc.dispatch("agents", args); err == nil || !strings.Contains(err.Error(), "job_open_ask") {
		t.Errorf("an open question: %v", err)
	}
	tc, s = runStartCLI(t, chainedView("run_approved"))
	tc.machine = agentsTarget{id: "m1", label: "Box"}
	s.set("GET "+machineAPIPath("m1", "/api/mux/jobs"), jsonAnswer(map[string]any{"jobs": []jobView{chainedView("run_approved")}}))
	if _, err := tc.startJob(scriptedPort, "0123456789abcdef"); err == nil || !strings.Contains(err.Error(), "only the Termote it is on starts it") {
		t.Errorf("on a machine: %v", err)
	}
}

func TestNoAgentToWaitChained(t *testing.T) {
	j := approvedJobView("plan", "run_approved")
	j.Run.AfterCheck, j.Run.Worktree = true, &jobRunTree{Branch: "feat/b"}
	j.AutoWaits = []autoWait{{jid(1), chainWaitUser}}
	if err := noAgentToWait(j); !strings.Contains(err.Error(), "it waits for job "+jid(1)+", which was not checked") {
		t.Errorf("%v", err)
	}
}
