//go:build !windows

package main

import (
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
		{jobView{job: job{Run: &jobRun{Kind: "claude", Approval: &jobRunApproval{}}}, RunView: &runView{}}, "(changed since its approval;"},
		{jobView{job: job{Run: run, Dispatch: &jobDispatch{Lease: &jobLease{Step: leaseTab}}}}, "Termote is starting its agent (tab)"},
		{jobView{job: job{Run: run, Dispatch: &jobDispatch{Failed: true, Fails: 3, Error: "start"}}}, "after 3 failures (start)"},
		{jobView{job: job{Run: run, Dispatch: &jobDispatch{Prompt: true}}}, "Its prompt is sent once"},
	} {
		b.Reset()
		printRun(&b, c.v)
		if !strings.Contains(b.String(), c.want) {
			t.Errorf("%q, want %q", b.String(), c.want)
		}
	}
}
