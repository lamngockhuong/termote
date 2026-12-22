package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

var startTestIssue = jobIssue{Repo: "github.com/o/r", Number: 42, URL: "https://github.com/o/r/issues/42", State: "open"}

// withStartJob gives a a job ledger holding a job to do, with issue when
// not nil, and returns its id.
func withStartJob(t *testing.T, a *agentAPI, issue *jobIssue, state string) string {
	t.Helper()
	store, err := newJobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.jobs = store
	j, err := store.create(job{Title: "T", State: state, Workspace: "w", Issue: issue})
	if err != nil {
		t.Fatal(err)
	}
	return j.ID
}

func startPromptText(t *testing.T, dir string) string {
	t.Helper()
	files := startPromptFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("files = %q", files)
	}
	b, _ := os.ReadFile(files[0])
	return string(b)
}

// A POSIX shell takes the sentence about the job's issue first, before the
// client's prompt, once; the start's state says it was handed over.
func TestShellAgentStartIssueLine(t *testing.T) {
	line := issueLine(startTestIssue)
	for _, c := range []struct{ prompt, want string }{
		{"", line},
		{"fix it", line + "\n\nfix it"},
		{line + "\n\nfix it", line + "\n\nfix it"},
	} {
		dir := useStartPromptDir(t, "start-prompts")
		h, a, f := shellStartAPI(t)
		f.shell = "bash"
		id := withStartJob(t, a, &startTestIssue, "todo")
		body := `{"kind":"claude","job":"` + id + `"`
		if c.prompt != "" {
			body += `,"prompt":` + string(mustJSON(c.prompt))
		}
		status, code, out := postShellStartBody(t, h, body+"}")
		if status != http.StatusOK || out["issueDelivered"] != true || out["issueLine"] != line || out["prompt"] != (c.prompt != "") {
			t.Fatalf("%q: POST = %d %q %v", c.prompt, status, code, out)
		}
		if got := startPromptText(t, dir); got != c.want {
			t.Errorf("%q: prompt %q", c.prompt, got)
		}
		if status, st := getShellStart(t, h); status != http.StatusOK || st["issueDelivered"] != true || st["issueLine"] != line {
			t.Errorf("GET = %d %v", status, st)
		}
		if len(f.typedLines()) != 1 {
			t.Errorf("typed %q", f.typedLines())
		}
	}
}

// A shell that cannot take a prompt gets the start it gets today: pwsh
// without a prompt starts the agent, the sentence not handed over; with
// one, refused as before. On Windows nothing is tried.
func TestShellAgentStartIssueFallback(t *testing.T) {
	dir := useStartPromptDir(t, "start-prompts")
	h, a, f := shellStartAPI(t)
	f.shell = "pwsh"
	id := withStartJob(t, a, &startTestIssue, "todo")
	status, code, out := postShellStartBody(t, h, `{"kind":"claude","job":"`+id+`"}`)
	if status != http.StatusOK || out["issueDelivered"] != false || out["issueLine"] == nil {
		t.Fatalf("pwsh: POST = %d %q %v", status, code, out)
	}
	if typed := f.typedLines(); len(typed) != 1 || strings.Contains(typed[0], "cat") || len(f.interrupts) != 1 {
		t.Errorf("pwsh: typed %q, interrupts %q", typed, f.interrupts)
	}
	if files := startPromptFiles(t, dir); len(files) != 0 {
		t.Errorf("files %q", files)
	}
	if _, st := getShellStart(t, h); st["issueDelivered"] != false {
		t.Errorf("GET %v", st)
	}

	h, a, f = shellStartAPI(t)
	f.shell = "pwsh"
	id = withStartJob(t, a, &startTestIssue, "todo")
	if status, code, _ := postShellStartBody(t, h, `{"kind":"claude","prompt":"hi","job":"`+id+`"}`); status != http.StatusConflict || code != "prompt_unsupported_shell" {
		t.Errorf("pwsh with a prompt: %d %q", status, code)
	}

	h, a, f = shellStartAPI(t)
	startPromptGOOS = "windows" // shortStart puts it back
	f.shell = "bash.exe"
	id = withStartJob(t, a, &startTestIssue, "todo")
	status, code, out = postShellStartBody(t, h, `{"kind":"claude","job":"`+id+`"}`)
	if status != http.StatusOK || out["issueDelivered"] != false || len(f.typedLines()) != 1 || strings.Contains(f.typedLines()[0], "cat") {
		t.Errorf("windows: %d %q %v %q", status, code, out, f.typedLines())
	}
}

// The job a start names: it waits for its first agent; one without an
// issue starts as any start does; the sentence counts in the prompt's room.
func TestShellAgentStartJobChecks(t *testing.T) {
	h, a, f := shellStartAPI(t)
	f.shell = "bash"
	active := withStartJob(t, a, &startTestIssue, "active")
	for _, c := range []struct {
		job, code string
		status    int
	}{
		{active, "job_not_todo", http.StatusConflict},
		{"0000000000000000", "job_not_found", http.StatusNotFound},
		{"../x", "job_not_found", http.StatusNotFound},
	} {
		if status, code, _ := postShellStartBody(t, h, `{"kind":"claude","job":"`+c.job+`"}`); status != c.status || code != c.code {
			t.Errorf("%s: %d %q", c.job, status, code)
		}
	}
	long := strings.Repeat("a", agentMaxText-10)
	todo, _ := a.jobs.create(job{Title: "T", State: "todo", Workspace: "w", Issue: &startTestIssue})
	if status, code, _ := postShellStartBody(t, h, `{"kind":"claude","prompt":"`+long+`","job":"`+todo.ID+`"}`); status != http.StatusRequestEntityTooLarge {
		t.Errorf("long %d %q", status, code)
	}
	plain, _ := a.jobs.create(job{Title: "P", State: "todo", Workspace: "w"})
	status, code, out := postShellStartBody(t, h, `{"kind":"claude","job":"`+plain.ID+`"}`)
	if _, has := out["issueLine"]; status != http.StatusOK || has || out["prompt"] != false {
		t.Errorf("no issue: %d %q %v", status, code, out)
	}
	if len(f.typedLines()) != 1 || strings.Contains(f.typedLines()[0], "cat") {
		t.Errorf("typed %q", f.typedLines())
	}
	a.jobs = nil
	if status, code, _ := postShellStartBody(t, h, `{"kind":"claude","job":"`+plain.ID+`"}`); status != http.StatusServiceUnavailable || code != "jobs_unavailable" {
		t.Errorf("no ledger %d %q", status, code)
	}
}

// On Herdr a start without a prompt goes through the shell for the
// sentence when the shell takes it, else through agent.start as today
// (OpenCode's default, which adds no flag: Claude Code's always takes the
// shell).
func TestAgentStartIssueOnHerdr(t *testing.T) {
	for _, c := range []struct {
		shell     string
		delivered bool
	}{{"bash", true}, {"pwsh", false}} {
		t.Run(c.shell, func(t *testing.T) {
			dir := useStartPromptDir(t, "start-prompts")
			f := newFakeHerdr(t)
			f.mu.Lock()
			f.procs = map[string]any{startPane: fakeProcessInfo(startPane, 100, 100, fakeProc(100, c.shell, c.shell))}
			f.mu.Unlock()
			h, a := startAPI(t, f)
			setShellStartProc(t, "")
			id := withStartJob(t, a, &startTestIssue, "todo")
			status, code, out := postStart(t, h, `{"kind":"opencode","job":"`+id+`"}`)
			if status != http.StatusOK || out["issueDelivered"] != c.delivered {
				t.Fatalf("POST = %d %q %v", status, code, out)
			}
			calls := startCalls(f)
			if slices.Contains(calls, "agent.start") == c.delivered {
				t.Errorf("calls %q", calls)
			}
			if c.delivered && startPromptText(t, dir) != issueLine(startTestIssue) {
				t.Errorf("prompt %q", startPromptText(t, dir))
			}
			if _, st := getStart(t, h); st["issueDelivered"] != c.delivered || st["issueLine"] != issueLine(startTestIssue) {
				t.Errorf("GET %v", st)
			}
		})
	}
}

// One start owns a job: a start the dispatcher holds refuses the route's,
// and the route's keeps the dispatcher off it until its agent is bound.
func TestShellAgentStartHoldsJob(t *testing.T) {
	h, a, f := shellStartAPI(t)
	f.shell = "bash"
	a.dispatch = newDispatcher("")
	id := withStartJob(t, a, nil, "todo")
	a.dispatch.take(id)
	if status, code, _ := postShellStartBody(t, h, `{"kind":"claude","job":"`+id+`"}`); status != http.StatusConflict || code != "job_dispatching" {
		t.Errorf("while dispatching: %d %q", status, code)
	}
	if len(f.typedLines()) != 0 {
		t.Errorf("typed %q", f.typedLines())
	}
	a.dispatch.done(id)
	if status, code, _ := postShellStartBody(t, h, `{"kind":"claude","job":"`+id+`"}`); status != http.StatusOK {
		t.Fatalf("start: %d %q", status, code)
	}
	if !a.dispatch.busy(id) || a.dispatch.take(id) {
		t.Error("the dispatcher may take a job the route just started")
	}
}

// A start whose job was ended meanwhile types nothing: checked again under
// the pane's lock, right before the line.
func TestStartAgentInReadyRefuses(t *testing.T) {
	_, a, f := shellStartAPI(t)
	f.shell = "bash"
	ended := errJobNotTodo
	_, err := a.startAgentIn(context.Background(), startCall{paneID: shellStartPane, kind: "claude", viaShell: true,
		ready: func() error { return ended }})
	if !errors.Is(err, ended) || len(f.typedLines()) != 0 {
		t.Errorf("err %v typed %q", err, f.typedLines())
	}
}
