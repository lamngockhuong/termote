//go:build !windows

package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"
)

// finishCLI is the CLI against a scripted server: the orchestrator in Herdr
// pane w1:pO (its environment says so), job j1 in review that it started,
// with a worktree it made.
func finishCLI(t *testing.T) (*testCLI, *scripted, *jobView) {
	t.Helper()
	tc, s := scriptedCLI(t)
	claude := &AgentInfo{Name: "claude", Status: "idle"}
	s.set("GET /api/mux/snapshot", jsonAnswer(Snapshot{Backend: "herdr", Groups: []Group{{ID: "w1", Name: "w", Tabs: []Tab{
		{ID: "w1:t1", Name: "orch", Panes: []Pane{{ID: "w1:pO", Agent: claude}}},
		{ID: "w1:t2", Name: "work", Panes: []Pane{{ID: "w1:pA", Agent: claude}}},
	}}}}))
	maps.Copy(tc.env, map[string]string{"HERDR_WORKSPACE_ID": "w1", "HERDR_TAB_ID": "w1:t1", "HERDR_PANE_ID": "w1:pO"})
	j := &jobView{job: job{ID: "j1", Title: "Parser", State: "review", CreatedBy: "w1:pO",
		Updated:  time.Date(2026, 11, 24, 7, 0, 0, 0, time.UTC),
		Worktree: &jobTree{Branch: "feat", Dir: "/wt/feat", Made: true}}, Live: jobLive{PaneID: "w1:pA"}}
	s.set("GET /api/mux/jobs", func(w http.ResponseWriter, r *http.Request) {
		jsonAnswer(map[string]any{"jobs": []jobView{*j}})(w, r)
	})
	return tc, s, j
}

func finishRun(tc *testCLI, args ...string) error {
	tc.stdout.Reset()
	tc.stderr.Reset()
	return tc.dispatch("agents", append([]string{"job", "finish"}, args...))
}

func TestAgentsJobFinish(t *testing.T) {
	tc, s, j := finishCLI(t)
	done := *j
	done.State = "done"
	s.set("POST /api/mux/jobs/j1/finish", jsonAnswer(jobFinishReply{Job: done, Closed: true, WorktreeRemoved: true,
		Branch: "deleted", JobUpdated: true}))
	if err := finishRun(tc, "j1", "--close", "--remove-worktree"); err != nil {
		t.Fatalf("%v (%s)", err, tc.stderr)
	}
	want := "Finished job j1: tab closed; worktree /wt/feat removed (ignored files too); branch feat deleted; the job is done"
	if out := tc.stdout.String(); !strings.Contains(out, want) {
		t.Errorf("out: %s", out)
	}
	post := lastPost(s, "/api/mux/jobs/j1/finish")
	if !strings.Contains(post, `"by":"w1:pO"`) || !strings.Contains(post, `"close":true`) || !strings.Contains(post, `"removeWorktree":true`) ||
		!strings.Contains(post, `"updated":"2026-11-24T07:00:00Z"`) {
		t.Errorf("post: %s", post)
	}

	// The branch kept, with why; the ledger not updated, with what to run.
	for reason, why := range map[string]string{"no_merged_pr": "no merged pull request at its head is known",
		"ci_timeout": "Termote could not read its pull requests in time", "branch_moved": "it moved", "odd": "Termote did not delete it"} {
		s.set("POST /api/mux/jobs/j1/finish", jsonAnswer(jobFinishReply{Job: *j, Closed: true, WorktreeRemoved: true,
			Branch: "kept", BranchReason: reason}))
		if err := finishRun(tc, "j1", "--close", "--remove-worktree"); err != nil {
			t.Fatal(err)
		}
		if out := tc.stdout.String(); !strings.Contains(out, "branch feat kept ("+reason+": "+why) || !strings.Contains(out, "the job is review") {
			t.Errorf("%s: %s", reason, out)
		}
		if e := tc.stderr.String(); !strings.Contains(e, "termote agents job set j1 --state done") {
			t.Errorf("%s: no warning: %s", reason, e)
		}
	}

	// The last tab of a worktree the job did not make: what stays is named.
	s.set("POST /api/mux/jobs/j1/finish", jsonAnswer(jobFinishReply{Job: done, Closed: true, WorktreeLeft: true, JobUpdated: true}))
	if err := finishRun(tc, "j1", "--close"); err != nil ||
		!strings.Contains(tc.stdout.String(), "tab closed; worktree /wt/feat (branch feat) stays, as this job did not make it; the job is done") {
		t.Errorf("left: %v %s", err, tc.stdout)
	}

	// A tab closed already, --json: the answer only on stdout, without a
	// reviewer's login.
	done.CI = &jobCI{PRs: []jobPR{{Number: 12, State: prMerged, Reviews: []jobReview{{ID: "R1", State: reviewCommented, Author: "alice"}}}}}
	s.set("POST /api/mux/jobs/j1/finish", jsonAnswer(jobFinishReply{Job: done, AlreadyClosed: true, JobUpdated: true}))
	if err := finishRun(tc, "j1", "--close"); err != nil || !strings.Contains(tc.stdout.String(), "its tab was closed already; the job is done") {
		t.Errorf("already: %v %s", err, tc.stdout)
	}
	if err := finishRun(tc, "j1", "--close", "--json"); err != nil {
		t.Fatal(err)
	}
	var out jobFinishReply
	if err := json.Unmarshal(tc.stdout.Bytes(), &out); err != nil || !out.AlreadyClosed || out.Job.ID != "j1" || strings.Contains(tc.stdout.String(), "alice") {
		t.Errorf("json: %v %s", err, tc.stdout)
	}
	s.set("POST /api/mux/jobs/j1/finish", answer(http.StatusOK, `{"job":`))
	if err := finishRun(tc, "j1", "--close"); err == nil || !strings.Contains(err.Error(), "unexpected answer") {
		t.Errorf("bad answer: %v", err)
	}
}

// What the CLI can tell itself is refused before anything is sent.
func TestAgentsJobFinishRefusedHere(t *testing.T) {
	tc, s, j := finishCLI(t)
	if err := finishRun(tc, "j1", "--close", "--nope"); exitCode(err) != 2 {
		t.Errorf("bad flag: %v", err)
	}
	if err := finishRun(tc, "--close"); exitCode(err) != 2 || !strings.Contains(err.Error(), "takes one job id") {
		t.Errorf("no id: %v", err)
	}
	if err := finishRun(tc, "j1"); exitCode(err) != 2 || !strings.Contains(err.Error(), "needs --close, --remove-worktree or both") {
		t.Errorf("no action: %v", err)
	}
	if err := finishRun(tc, "nope", "--close"); err == nil || !strings.Contains(err.Error(), "no job nope") {
		t.Errorf("no job: %v", err)
	}
	cases := []struct {
		name   string
		change func(j *jobView)
		args   []string
		want   string
	}{
		{"not mine", func(j *jobView) { j.CreatedBy = "pwa" }, []string{"--close"}, "was not made or started from this pane"},
		{"another Termote's", func(j *jobView) { j.CreatedBy, j.StartedBy = testOrigin, "w1:pX" }, []string{"--close"}, "was not made or started from this pane"},
		{"started elsewhere", func(j *jobView) { j.CreatedBy, j.StartedBy = "pwa", "w1:pA" }, []string{"--close"}, "was not made or started from this pane"},
		{"active", func(j *jobView) { j.State = "active" }, []string{"--close"}, "job j1 is active; after the user's yes: termote agents job set j1 --state review"},
		{"its check runs", func(j *jobView) { j.State, j.Check = "active", &jobCheck{State: checkRunning} }, []string{"--close"},
			"its check runs now: wait for it (termote agents wait --job j1), as moving the job to review stops it"},
		{"its check waits", func(j *jobView) { j.State, j.Check = "active", &jobCheck{State: checkRunning, Waiting: new(time.Time)} }, []string{"--close"},
			"after the user's yes: termote agents job set j1 --state review, which ends the wait of its check for a free slot"},
		{"no worktree", func(j *jobView) { j.Worktree = nil }, []string{"--remove-worktree"}, "has no worktree"},
		{"not made", func(j *jobView) { j.Worktree.Made = false }, []string{"--close", "--remove-worktree"}, "was not made by it"},
		{"not made, remove alone", func(j *jobView) { j.Worktree.Made = false }, []string{"--remove-worktree"}, "--close alone closes its tab and leaves the worktree"},
	}
	for _, c := range cases {
		saved := *j
		w := *j.Worktree
		saved.Worktree = &w
		c.change(j)
		if err := finishRun(tc, append([]string{"j1"}, c.args...)...); err == nil || exitCode(err) != 1 || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
		*j = saved
	}
	// Where Termote cannot tell its pane (psmux, herdr-core without a
	// matching HC_TERMINAL_ID and HC_TERMINAL_SOCKET).
	delete(tc.env, "HERDR_PANE_ID")
	if err := finishRun(tc, "j1", "--close"); err == nil || !strings.Contains(err.Error(), "finish the job in the PWA") {
		t.Errorf("self unknown: %v", err)
	}
	if n := countPosts(s, "/api/mux/jobs/j1/finish"); n != 0 {
		t.Errorf("sent: %v", s.posts)
	}
	// The ledger cannot be read.
	tc2, s2, _ := finishCLI(t)
	s2.set("GET /api/mux/jobs", answer(http.StatusServiceUnavailable, `{"error":"no","code":"jobs_unavailable"}`))
	if err := finishRun(tc2, "j1", "--close"); err == nil || !strings.Contains(err.Error(), "jobs_unavailable") {
		t.Errorf("ledger: %v", err)
	}
	s2.set("GET /api/mux/snapshot", answer(http.StatusInternalServerError, `{"error":"no"}`))
	if err := finishRun(tc2, "j1", "--close"); err == nil {
		t.Error("snapshot refused")
	}
}

func TestAgentsJobFinishRefusedByServer(t *testing.T) {
	tc, s, _ := finishCLI(t)
	for code, hint := range map[string]string{
		"finish_unread":              "termote agents read w1:pA",
		"finish_agent_working":       "termote agents wait --job j1",
		"worktree_not_pushed":        "termote agents job ci j1 --refresh (never push a merged branch again",
		"dirty":                      "never discard them",
		"finish_worktree_env":        "the user saves or deletes those files, then run this again; never read, copy or delete them yourself",
		"finish_worktree_unreadable": "never change its permissions or delete it yourself",
		"finish_worktree_shared":     "another workspace works in the worktree",
		"finish_tab_busy":            "another pane of the job's tab runs a program",
		"finish_needs_remove":        "termote agents job finish j1 --close --remove-worktree",
		"finish_worktree_not_made":   "close its tab alone: termote agents job finish j1 --close",
		"tab_confirm_required":       "the user finishes it in the PWA",
		"finish_git_timeout":         "wait half a minute, then run the same command once more",
		"input_busy":                 "",
	} {
		s.set("POST /api/mux/jobs/j1/finish", answer(http.StatusConflict, `{"error":"refused","code":"`+code+`"}`))
		err := finishRun(tc, "j1", "--close", "--remove-worktree")
		if err == nil || exitCode(err) != 1 || !strings.Contains(err.Error(), "("+code+")") || !strings.Contains(err.Error(), hint) {
			t.Errorf("%s: %v", code, err)
		}
	}
	// .env files the user may confirm in the PWA: named, and where.
	s.set("POST /api/mux/jobs/j1/finish", answer(http.StatusConflict,
		`{"error":"the worktree holds 1 .env files (.env.local)","code":"finish_worktree_env","files":[".env.local"],"confirmable":true}`))
	if err := finishRun(tc, "j1", "--close", "--remove-worktree"); err == nil || !strings.Contains(err.Error(), "(.env.local)") ||
		!strings.Contains(err.Error(), "they confirm the removal of those files in the PWA") ||
		!strings.Contains(err.Error(), "never read, copy or delete them yourself") {
		t.Errorf("confirmable env: %v", err)
	}
	// A repository of its own in an ignored folder is not called a file.
	for files, those := range map[string]string{
		`["plans/demo/"]`:              "the removal of those repositories in the PWA",
		`[".env.local","plans/demo/"]`: "the removal of those files and repositories in the PWA",
	} {
		s.set("POST /api/mux/jobs/j1/finish", answer(http.StatusConflict,
			`{"error":"refused","code":"finish_worktree_env","files":`+files+`,"confirmable":true}`))
		if err := finishRun(tc, "j1", "--close", "--remove-worktree"); err == nil || !strings.Contains(err.Error(), those) {
			t.Errorf("%s: %v", files, err)
		}
	}
	s.set("POST /api/mux/jobs/j1/finish", answer(http.StatusConflict, `{"error":"in use","code":"in_use","closed":true}`))
	if err := finishRun(tc, "j1", "--close", "--remove-worktree"); err == nil ||
		!strings.Contains(err.Error(), "the tab is closed: run the same command again to remove the worktree") {
		t.Errorf("partial: %v", err)
	}
	// No answer: never sent again, and where to look.
	before := countPosts(s, "/api/mux/jobs/j1/finish")
	s.set("POST /api/mux/jobs/j1/finish", hangUp)
	if err := finishRun(tc, "j1", "--close"); err == nil || !strings.Contains(err.Error(), "may have been made") ||
		!strings.Contains(err.Error(), "termote agents jobs --all") {
		t.Errorf("no answer: %v", err)
	}
	if n := countPosts(s, "/api/mux/jobs/j1/finish"); n != before+1 {
		t.Errorf("sent %d times", n-before)
	}
}

func TestAgentsJobFinishNotRunning(t *testing.T) {
	tc, _ := socketCLI(t)
	tc.saveConfig(savedConfig{Port: 7997, PasswordHash: testHash("secret")})
	if err := finishRun(tc, "j1", "--close"); err == nil || !strings.Contains(err.Error(), "did not answer on port 7997") {
		t.Errorf("err = %v", err)
	}
}

// --close-tabs: the keys, comma-separated or repeated, go as closeTabs; the
// tabs closed are named.
func TestAgentsJobFinishCloseTabs(t *testing.T) {
	tc, s, j := finishCLI(t)
	done := *j
	done.State = "done"
	s.set("POST /api/mux/jobs/j1/finish", jsonAnswer(jobFinishReply{Job: done, Closed: true, WorktreeRemoved: true,
		Branch: "deleted", JobUpdated: true, TabsClosed: []finishTab{{ID: "w2:t2", Key: "w2:t2", Name: "2"}, {ID: "w2:t3", Key: "@7"}}}))
	if err := finishRun(tc, "j1", "--close", "--remove-worktree", "--close-tabs", "w2:t2, ,@7", "--close-tabs", "w2:t4"); err != nil {
		t.Fatalf("%v (%s)", err, tc.stderr)
	}
	if post := lastPost(s, "/api/mux/jobs/j1/finish"); !strings.Contains(post, `"closeTabs":["w2:t2","@7","w2:t4"]`) {
		t.Errorf("post: %s", post)
	}
	want := `Finished job j1: tab "2" (key w2:t2), tab "w2:t3" (key @7) closed; tab closed; worktree /wt/feat removed`
	if out := tc.stdout.String(); !strings.Contains(out, want) {
		t.Errorf("out: %s", out)
	}
	// Without the flag, no closeTabs at all.
	if err := finishRun(tc, "j1", "--close", "--remove-worktree"); err != nil {
		t.Fatal(err)
	}
	if post := lastPost(s, "/api/mux/jobs/j1/finish"); strings.Contains(post, "closeTabs") {
		t.Errorf("post: %s", post)
	}

	// Refused before anything is sent.
	before := countPosts(s, "/api/mux/jobs/j1/finish")
	many := make([]string, finishTabsMost+1)
	for i := range many {
		many[i] = fmt.Sprintf("@%d", i)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--remove-worktree", "--close-tabs", "@1"}, "--close-tabs goes with --close --remove-worktree"},
		{[]string{"--close", "--close-tabs", "@1"}, "--close-tabs goes with --close --remove-worktree"},
		{[]string{"--close", "--remove-worktree", "--close-tabs", " , "}, "the keys a refusal named"},
		{[]string{"--close", "--remove-worktree", "--close-tabs", "@1,@1"}, "each once"},
		{[]string{"--close", "--remove-worktree", "--close-tabs", strings.Join(many, ",")}, "at most 32"},
	} {
		if err := finishRun(tc, append([]string{"j1"}, c.args...)...); exitCode(err) != 2 || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v", c.args, err)
		}
	}
	if n := countPosts(s, "/api/mux/jobs/j1/finish"); n != before {
		t.Errorf("sent %d", n-before)
	}
}

// The tabs a refusal names, and the command to run again with the user's yes.
func TestAgentsJobFinishTabsRefused(t *testing.T) {
	tc, s, _ := finishCLI(t)
	refuse := func(body string) string {
		t.Helper()
		s.set("POST /api/mux/jobs/j1/finish", answer(http.StatusConflict, body))
		err := finishRun(tc, "j1", "--close", "--remove-worktree")
		if err == nil || exitCode(err) != 1 {
			t.Fatalf("%s: %v", body, err)
		}
		return err.Error()
	}
	open := refuse(`{"error":"other tabs","code":"finish_tabs_open","tabs":[{"id":"w1:t3","key":"w1:t3","name":"2"},{"id":"w1:t4","key":"@7","name":""}]}`)
	for _, want := range []string{"(finish_tabs_open)", `tab "2" (key w1:t3), tab "w1:t4" (key @7)`,
		"ask the user whether to close them (termote agents ask add --job j1), never decide it yourself",
		"only with their yes: termote agents job finish j1 --close --remove-worktree --close-tabs w1:t3,@7"} {
		if !strings.Contains(open, want) {
			t.Errorf("open: no %q in %s", want, open)
		}
	}
	// A key a shell would read otherwise is quoted; one with a comma or
	// a hidden character cannot be named, so the user closes the tabs.
	if e := refuse(`{"code":"finish_tabs_open","tabs":[{"id":"a","key":"a b'c","name":"x"}]}`); !strings.Contains(e, `--close-tabs 'a b'\''c'`) {
		t.Errorf("quoted: %s", e)
	}
	for key, want := range map[string]string{"=ls": "'=ls'", "%1": "'%1'", "z-_A9/terminal_3": "z-_A9/terminal_3"} {
		if e := refuse(`{"code":"finish_tabs_open","tabs":[{"id":"a","key":"` + key + `","name":"x"}]}`); !strings.Contains(e, "--close-tabs "+want) {
			t.Errorf("key %q: %s", key, e)
		}
	}
	for _, key := range []string{"a,b", "", "a\u200bb"} {
		e := refuse(`{"code":"finish_tabs_open","tabs":[{"id":"a","key":"` + key + `","name":"x"}]}`)
		if strings.Contains(e, "--close-tabs") || !strings.Contains(e, "the user closes them, then run this again") {
			t.Errorf("key %q: %s", key, e)
		}
	}
	if e := refuse(`{"code":"finish_tabs_open"}`); !strings.Contains(e, "the user closes the other tabs of the worktree's workspace") {
		t.Errorf("no tabs: %s", e)
	}
	changed := refuse(`{"error":"changed","code":"finish_tabs_changed","tabs":[{"id":"w1:t3","key":"w1:t3","name":"2"}]}`)
	for _, want := range []string{"(finish_tabs_changed)", `the tabs changed since the user agreed, so nothing was closed; now: tab "2" (key w1:t3); ask the user again`,
		"only with their yes: termote agents job finish j1 --close --remove-worktree --close-tabs w1:t3"} {
		if !strings.Contains(changed, want) {
			t.Errorf("changed: no %q in %s", want, changed)
		}
	}
	// A tab that does more than wait, named by the server.
	tab := `"tab":{"id":"w1:t3","key":"w1:t3","name":"2"}`
	if e := refuse(`{"error":"tab \"2\" runs a program","code":"finish_tab_busy",` + tab + `,"reason":"running"}`); !strings.Contains(e, `tab "2" runs a program`) ||
		!strings.Contains(e, "ask the user to finish or close that tab") {
		t.Errorf("running: %s", e)
	}
	if e := refuse(`{"error":"typed","code":"finish_tab_busy",` + tab + `,"reason":"typed"}`); !strings.Contains(e, "ask the user to clear or close that tab") {
		t.Errorf("typed: %s", e)
	}
	// Tabs closed before a failure are named.
	if e := refuse(`{"error":"busy","code":"finish_tab_busy",` + tab + `,"reason":"running","tabsClosed":[{"id":"w1:t4","key":"@7","name":"logs"}]}`); !strings.Contains(e, `closed already: tab "logs" (key @7)`) {
		t.Errorf("tabs closed: %s", e)
	}
}

// A job the PWA made that this pane started (agents start --job) is
// finished here.
func TestAgentsJobFinishStartedHere(t *testing.T) {
	tc, s, j := finishCLI(t)
	j.CreatedBy, j.StartedBy = "pwa", "w1:pO"
	done := *j
	done.State = "done"
	s.set("POST /api/mux/jobs/j1/finish", jsonAnswer(jobFinishReply{Job: done, Closed: true, JobUpdated: true}))
	if err := finishRun(tc, "j1", "--close"); err != nil || !strings.Contains(lastPost(s, "/api/mux/jobs/j1/finish"), `"by":"w1:pO"`) {
		t.Errorf("started here: %v (%s)", err, tc.stderr)
	}
}

// A job whose own panes are closed, and one a schedule or a trigger made,
// are the server's to judge: the CLI sends the finish.
func TestAgentsJobFinishUnowned(t *testing.T) {
	for name, change := range map[string]func(j *jobView){
		"orphan": func(j *jobView) { j.CreatedBy = "w1:pX" },
		"server made": func(j *jobView) {
			j.CreatedBy, j.StartedBy = "schedule:0123456789abcdef", startedByDispatcher
			j.Run = &jobRun{Kind: "claude", ApprovedFrom: &jobRunSource{Source: scheduleSource, ID: "0123456789abcdef"}}
		},
	} {
		tc, s, j := finishCLI(t)
		change(j)
		done := *j
		done.State = "done"
		s.set("POST /api/mux/jobs/j1/finish", jsonAnswer(jobFinishReply{Job: done, Closed: true, JobUpdated: true}))
		if err := finishRun(tc, "j1", "--close"); err != nil || !strings.Contains(lastPost(s, "/api/mux/jobs/j1/finish"), `"by":"w1:pO"`) {
			t.Errorf("%s: %v %s", name, err, tc.stderr)
		}
		s.set("POST /api/mux/jobs/j1/finish", answer(http.StatusForbidden, `{"error":"no","code":"finish_not_mine"}`))
		if err := finishRun(tc, "j1", "--close"); err == nil || !strings.Contains(err.Error(), "Finish and clean up") {
			t.Errorf("%s refused: %v", name, err)
		}
	}
}
