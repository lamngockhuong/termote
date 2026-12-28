//go:build !windows

package main

import (
	"slices"
	"strings"
	"testing"
)

func TestAgentsJobRunFlags(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	stubUnattended(t, true)
	j := addJob(t, tc, "--title", "A", "--kind", "claude", "--mode", "plan", "--worktree", "feat/a", "--base", "main")
	if j.Run == nil || j.Run.Kind != "claude" || j.Run.Mode != "plan" || j.Run.Worktree == nil || j.Run.Worktree.Branch != "feat/a" ||
		j.Run.Worktree.Base != "main" || j.Run.Setup != runSetupFull || j.Run.Approval != nil {
		t.Fatalf("run %+v", j.Run)
	}
	plain := addJob(t, tc, "--title", "B")
	for _, args := range [][]string{
		{"job", "add", "--title", "C", "--kind", "claude", "--pane", "web/api"},
		{"job", "add", "--title", "C", "--mode", "plan"},
		{"job", "add", "--title", "C", "--kind", "claude", "--base", "main"},
		{"job", "add", "--title", "C", "--kind", "claude", "--setup", "some"},
		{"job", "set", j.ID, "--no-run", "--kind", "claude"},
		{"job", "set", j.ID, "--kind", "claude", "--pane", "web/api"},
		{"job", "set", plain.ID, "--setup", "none"},
	} {
		if err := tc.dispatch("agents", args); err == nil {
			t.Errorf("%q: accepted", args)
		}
	}
	// set keeps what it does not name.
	if err := tc.dispatch("agents", []string{"job", "set", j.ID, "--setup", "none"}); err != nil {
		t.Fatalf("set: %v %s", err, tc.stderr)
	}
	got := jobsOf(t, tc)
	var run *jobRun
	for _, v := range got {
		if v.ID == j.ID {
			run = v.Run
		}
	}
	if run == nil || run.Kind != "claude" || run.Mode != "plan" || run.Setup != runSetupNone || run.Worktree.Branch != "feat/a" || run.Worktree.Base != "main" {
		t.Fatalf("after set %+v", run)
	}
	show := jobLine(t, tc, "job", "show", j.ID)
	if !strings.Contains(show, "Run: claude, mode plan, worktree feat/a from main, setup none (") {
		t.Errorf("show:\n%s", show)
	}
	// Another kind drops the mode of the one before.
	if err := tc.dispatch("agents", []string{"job", "set", j.ID, "--kind", "codex"}); err != nil {
		t.Fatalf("set kind: %v %s", err, tc.stderr)
	}
	if auto := jobsOf(t, tc, "--auto"); len(auto) != 1 || auto[0].ID != j.ID || auto[0].Run.Kind != "codex" || auto[0].Run.Mode != "" {
		t.Fatalf("--auto %+v", auto)
	}
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"jobs", "--auto"}); err != nil || !strings.Contains(tc.stdout.String(), "that Termote starts on its own") {
		t.Errorf("jobs --auto: %v %s", err, tc.stdout)
	}
	if err := tc.dispatch("agents", []string{"job", "set", j.ID, "--no-run"}); err != nil {
		t.Fatalf("no-run: %v %s", err, tc.stderr)
	}
	if auto := jobsOf(t, tc, "--auto"); len(auto) != 0 {
		t.Errorf("--auto after --no-run %+v", auto)
	}
}

func TestAgentsJobCheckFlag(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	stubUnattended(t, true)
	j := addJob(t, tc, "--title", "A", "--kind", "claude", "--worktree", "feat/a", "--check")
	if j.Run == nil || !j.Run.Check {
		t.Fatalf("run %+v", j.Run)
	}
	run := func(args ...string) *jobRun {
		t.Helper()
		if err := tc.dispatch("agents", append([]string{"job", "set", j.ID}, args...)); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		return jobsOf(t, tc)[0].Run
	}
	// Kept by a set that does not name it.
	if r := run("--setup", "none"); !r.Check {
		t.Error("the check went with another change")
	}
	if show := jobLine(t, tc, "job", "show", j.ID); !strings.Contains(show, "setup none, checked once done (") {
		t.Errorf("show:\n%s", show)
	}
	if r := run("--check=false"); r.Check || r.Worktree == nil {
		t.Errorf("off: %+v", r)
	}
	for _, args := range [][]string{
		{"job", "add", "--title", "C", "--kind", "claude", "--check"},
		{"job", "add", "--title", "C", "--kind", "claude", "--worktree", "x", "--check=maybe"},
		{"job", "set", j.ID, "--no-run", "--check"},
		{"job", "set", j.ID, "--no-run", "--after-check"},
		{"job", "add", "--title", "C", "--kind", "claude", "--after", j.ID, "--after-check"},
		{"job", "add", "--title", "C", "--kind", "claude", "--worktree", "x", "--after-check"},
		{"job", "add", "--title", "C", "--kind", "claude", "--worktree", "x", "--after", j.ID, "--after-check=maybe"},
	} {
		if err := tc.dispatch("agents", args); err == nil {
			t.Errorf("%q: accepted", args)
		}
	}
}

func TestAgentsJobAfterCheckFlag(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	stubUnattended(t, true)
	a := addJob(t, tc, "--title", "A", "--kind", "claude", "--worktree", "feat/a", "--check")
	b := addJob(t, tc, "--title", "B", "--kind", "claude", "--worktree", "feat/b", "--after", a.ID, "--after-check")
	if b.Run == nil || !b.Run.AfterCheck {
		t.Fatalf("run %+v", b.Run)
	}
	if show := jobLine(t, tc, "job", "show", b.ID); !strings.Contains(show, "goes on from the jobs it waits on once their check passed") ||
		!strings.Contains(show, "Waits for job "+a.ID+" to pass its check") {
		t.Errorf("show:\n%s", show)
	}
	run := func(args ...string) *jobRun {
		t.Helper()
		if err := tc.dispatch("agents", append([]string{"job", "set", b.ID}, args...)); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		list := jobsOf(t, tc)
		return list[slices.IndexFunc(list, func(j jobView) bool { return j.ID == b.ID })].Run
	}
	if r := run("--check"); !r.AfterCheck || !r.Check {
		t.Errorf("kept: %+v", r)
	}
	if r := run("--no-check"); !r.AfterCheck || r.Check {
		t.Errorf("--no-check: %+v", r)
	}
	if r := run("--no-after-check"); r.AfterCheck {
		t.Errorf("--no-after-check: %+v", r)
	}
}

func TestPrintRunStartedFrom(t *testing.T) {
	var out strings.Builder
	printRun(&out, jobView{job: job{Run: chainRun(false), Dispatch: &jobDispatch{Tree: &dispatchTree{Base: shaA, From: jid(1)}}}})
	if want := "Started from " + shortSHA(shaA) + ", the work of job " + jid(1); !strings.Contains(out.String(), want) {
		t.Errorf("no %q in\n%s", want, out.String())
	}
}

func TestAutoWaitText(t *testing.T) {
	id := strings.Repeat("a", 16)
	for want, aw := range map[string]autoWait{
		"job " + id + " to be done":        {id, chainWaitDone},
		"job " + id + " to pass its check": {id, chainWaitCheck},
		"job " + id + ", whose check did not pass: the user lets it go on in the PWA": {id, chainWaitCheckFailed},
		"job " + id + ", which was not checked: the user lets it go on in the PWA":    {id, chainWaitUser},
		"job " + id + ", which failed or was abandoned":                               {id, chainWaitFailed},
		"the branch of a job removed since to be merged":                              {"", chainWaitMerge},
	} {
		if got := autoWaitText(aw); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// A turn the server still judges ends no wait, whatever its agent shows,
// but a dialog does, and so does the job's end.
func TestWaitOnACheckedJob(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	v := func(state, live string, pending bool) []jobView {
		return []jobView{{job: job{ID: "a", State: state, Agent: &jobAgent{Kind: "claude", PaneID: "%1"}, Run: &jobRun{Kind: "claude", Check: true}},
			Live: jobLive{Status: live, Unread: live == "idle", PaneID: "%1"}, CheckPending: pending}}
	}
	for _, c := range []struct {
		state, live string
		pending     bool
		want        jobEnd
	}{
		{"active", "idle", true, jobEndNone},
		{"active", "gone", true, jobEndNone},
		{"active", "blocked", true, jobEndDialog},
		{"active", "idle", false, jobEndDone},
		{"review", "idle", false, jobEndDone},
		{"done", "idle", false, jobEndFinished},
	} {
		list := v(c.state, c.live, c.pending)
		ends, _, _, _ := tc.jobEnds(0, list, []string{"a"}, false)
		if ends["a"] != c.want {
			t.Errorf("%s, %s, pending %t: %v, want %v", c.state, c.live, c.pending, ends["a"], c.want)
		}
	}
	list := v("active", "idle", true)
	list[0].Live.Unread = false
	if jobsAllIdle(list, []string{"a"}) {
		t.Error("nothing to wait for while the server checks")
	}
}

func TestCheckLine(t *testing.T) {
	head := strings.Repeat("ab", 20)
	for want, c := range map[string]jobCheck{
		"running at abababababab":        {State: checkRunning, Head: head},
		"passed at abababababab":         {State: checkPassed, Head: head},
		"failed (check_failed)":          {State: checkFailed, Error: checkErrFailed},
		"stopped (agent_gone)":           {State: checkStopped, Error: checkAgentGone},
		"waits for the agent to be done": {},
		"did not pass (not_committed); 2 of 3 messages sent to the agent": {Error: checkErrCommit, Rounds: 2},
	} {
		if got := checkLine(c); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestPrintRun(t *testing.T) {
	var b strings.Builder
	printRun(&b, jobView{})
	if b.Len() != 0 {
		t.Errorf("no run: %q", b.String())
	}
	run := &jobRun{Kind: "claude"}
	for _, c := range []struct {
		v    jobView
		want string
	}{
		{jobView{job: job{Run: run}}, "Run: claude, mode default (waits for the user's approval in the PWA)\n"},
		{jobView{job: job{Run: run}, RunView: &runView{Unsupported: true}}, "(this server cannot start it on its own)"},
		{jobView{job: job{Run: run}, RunView: &runView{Approved: true}}, "(approved; Termote starts it"},
		{jobView{job: job{State: "todo", Run: run}, RunView: &runView{Approved: true, Blocked: "prompt_too_long"}}, "(cannot start as it is (prompt_too_long))"},
		{jobView{job: job{State: "todo", Run: run}, RunView: &runView{Approved: true, Waits: "run_no_workspace"}},
			"(approved, but cannot start yet: " + startWaitText("run_no_workspace") + ")"},
		{jobView{job: job{State: "todo", Run: run}, RunView: &runView{Blocked: "run_no_folder", Waits: "checkout_closed"}},
			"(cannot start yet: " + startWaitText("checkout_closed") + ")"},
		{jobView{job: job{State: "active", Run: run}, RunView: &runView{Approved: true, Blocked: "run_bound"}}, "(approved; Termote starts it"},
		{jobView{job: job{Run: &jobRun{Kind: "claude", Approval: &jobRunApproval{}}}, RunView: &runView{}}, "(changed since its approval;"},
		{jobView{job: job{State: "todo", Run: run}, RunView: &runView{Folder: "/src/app"}}, "mode default, in /src/app (waits for"},
		{jobView{job: job{State: "todo", Run: &jobRun{Kind: "claude", Approval: &jobRunApproval{}}}, RunView: &runView{Folder: "/src/b", ApprovedFolder: "/src/a", Waits: waitMoved}},
			"in /src/b (approved for /src/a, another folder; waits"},
		// Never two folders that read the same, nor an escape sequence
		{jobView{job: job{State: "todo", Run: &jobRun{Kind: "claude", Approval: &jobRunApproval{}}}, RunView: &runView{Folder: "/src/a\u202epp", ApprovedFolder: "/src/a\x1bpp\u3164"}},
			"in /src/a⟨U+202E⟩pp (approved for /src/a⟨U+001B⟩pp⟨U+3164⟩, another folder; waits"},
		{jobView{job: job{Run: run, Dispatch: &jobDispatch{Lease: &jobLease{Step: leaseTab}}}}, "Termote is starting its agent (tab)"},
		{jobView{job: job{Run: run, Dispatch: &jobDispatch{Failed: true, Fails: 3, Error: "start"}}}, "after 3 failures; the user retries it in the PWA\n  Last failure: " + startFailureText("start")},
		{jobView{job: job{Run: run, Dispatch: &jobDispatch{Prompt: true}}}, "Its prompt is sent once"},
		{jobView{job: job{Run: run, Dispatch: &jobDispatch{Tree: &dispatchTree{Base: strings.Repeat("ab", 20), From: "x"}}}},
			"Started from abababababab, the work of job x"},
	} {
		b.Reset()
		printRun(&b, c.v)
		if !strings.Contains(b.String(), c.want) {
			t.Errorf("%q, want %q", b.String(), c.want)
		}
	}
}
