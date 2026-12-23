//go:build !windows

package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func shortSetupWaits(t *testing.T) {
	t.Helper()
	poll, most, progress, grace := agentsSetupPoll, agentsSetupPollMost, agentsSetupProgress, agentsSetupGrace
	agentsSetupPoll, agentsSetupPollMost, agentsSetupProgress, agentsSetupGrace = 5*time.Millisecond, 10*time.Millisecond, 20*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() {
		agentsSetupPoll, agentsSetupPollMost, agentsSetupProgress, agentsSetupGrace = poll, most, progress, grace
	})
}

// setupRunScript answers the run's state: running for the first reads,
// then end.
type setupRunScript struct {
	mu      sync.Mutex
	reads   int
	running int
	end     setupRunMeta
	// startedAfter: the agent start came after the run ended
	ended, startedAfterEnd bool
}

func (r *setupRunScript) serve(s *scripted, id string) {
	s.set("GET /api/mux/worktree-setup/runs/"+id, func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.reads++
		m := r.end
		if r.reads <= r.running {
			m = setupRunMeta{RunID: id, State: setupRunning}
		} else {
			r.ended = true
		}
		r.mu.Unlock()
		jsonAnswer(m)(w, req)
	})
}

func TestAgentsStartWorktreeWaitsForTheSetup(t *testing.T) {
	shortWorktreeWaits(t)
	shortSetupWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	dir := t.TempDir()
	ws.cwd, ws.dir = dir, dir
	os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), []byte("x"), 0o644)
	const id = "0123456789abcdef"
	run := &setupRunScript{running: 3, end: setupRunMeta{RunID: id, State: setupOK, Warnings: 1}}
	run.serve(s, id)
	s.set("POST /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		ws.make()
		answer(http.StatusOK, `{"ok":true,"id":"w2","setup":{"runId":"`+id+`","state":"running","hasCommands":true,"timeoutSec":600}}`)(w, r)
	})
	s.set("POST /api/mux/panes/%7/agent/start", func(w http.ResponseWriter, r *http.Request) {
		run.mu.Lock()
		run.startedAfterEnd = run.ended
		run.mu.Unlock()
		answer(http.StatusOK, `{"ok":true,"state":"starting","prompt":true}`)(w, r)
	})
	if err := tc.dispatch("agents", []string{"start", "--workspace", "repo", "--kind", "claude", "--worktree", "feat", "go"}); err != nil {
		t.Fatalf("%v (%s %s)", err, tc.stdout, tc.stderr)
	}
	if !run.startedAfterEnd {
		t.Error("the agent started before the setup ended")
	}
	out := tc.stdout.String() + tc.stderr.String()
	for _, want := range []string{"Running the worktree setup (run " + id + ")", "Worktree setup done (run " + id + ", 1 copied or linked item refused)"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q: %s", want, out)
		}
	}
	if strings.Contains(out, "no node_modules yet") {
		t.Errorf("the dependencies hint shows with setup commands: %s", out)
	}

	// A failed setup still starts the agent, and says where its log is.
	tc.stdout.Reset()
	tc.stderr.Reset()
	ws.mu.Lock()
	ws.made = false
	ws.mu.Unlock()
	run.mu.Lock()
	run.reads, run.running, run.end = 0, 1, setupRunMeta{RunID: id, State: setupFailed, Exit: 3}
	run.mu.Unlock()
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":false}`))
	if err := tc.dispatch("agents", []string{"start", "--workspace", "repo", "--kind", "claude", "--worktree", "feat", "go"}); err != nil {
		t.Fatalf("%v (%s %s)", err, tc.stdout, tc.stderr)
	}
	if out := tc.stderr.String(); !strings.Contains(out, "the worktree setup failed (exit 3); the agent starts anyway (log: Termote PWA > Worktrees, run "+id+")") {
		t.Errorf("failed setup: %s / %s", out, tc.stdout)
	}
}

func TestAgentsStartWorktreeSetupTimesOut(t *testing.T) {
	shortWorktreeWaits(t)
	shortSetupWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	const id = "0123456789abcdee"
	run := &setupRunScript{running: 1 << 30}
	run.serve(s, id)
	s.set("POST /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		ws.make()
		answer(http.StatusOK, `{"ok":true,"id":"w2","setup":{"runId":"`+id+`","state":"running","hasCommands":true,"timeoutSec":0}}`)(w, r)
	})
	agentsSetupGrace = -time.Duration(maxSetupTimeout)*time.Minute + 150*time.Millisecond
	if err := tc.dispatch("agents", []string{"start", "--workspace", "repo", "--kind", "claude", "--worktree", "feat", "go"}); err != nil {
		t.Fatalf("%v (%s %s)", err, tc.stdout, tc.stderr)
	}
	if out := tc.stderr.String(); !strings.Contains(out, "did not end in time; the agent starts anyway") || !strings.Contains(out, "still running the worktree setup") {
		t.Errorf("stderr: %s", out)
	}
	if countPosts(s, "/api/mux/panes/%7/agent/start") != 1 {
		t.Error("the agent did not start")
	}
}

// A worktree opened again whose setup still runs is waited for too; one
// without setup commands keeps the dependencies hint.
func TestAgentsStartWorktreeOpenedAgainWaits(t *testing.T) {
	shortWorktreeWaits(t)
	shortSetupWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	dir := t.TempDir()
	ws.cwd, ws.dir = dir, dir
	os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), []byte("x"), 0o644)
	ws.make()
	const id = "0123456789abcded"
	s.set("GET /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		jsonAnswer(worktreeListing{RepoName: "repo", Branches: []string{"main", "feat"}, Worktrees: []Worktree{{Path: "/src/repo", Branch: "main"},
			{Path: dir, Branch: "feat", Linked: true, Openable: true, GroupID: "w2", Setup: &setupRunRef{RunID: id, State: setupRunning}}}})(w, r)
	})
	run := &setupRunScript{running: 2, end: setupRunMeta{RunID: id, State: setupOK}}
	run.serve(s, id)
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":false}`))
	s.set("GET /api/mux/worktree-setup", jsonAnswer(worktreeSetupAnswer{RepoName: "repo", Entry: &worktreeSetupView{worktreeSetupConfig: worktreeSetupConfig{Copy: []string{"a"}}}}))
	if err := tc.dispatch("agents", []string{"start", "--workspace", "repo", "--kind", "claude", "--worktree", "feat", "go"}); err != nil {
		t.Fatalf("%v (%s %s)", err, tc.stdout, tc.stderr)
	}
	out := tc.stdout.String()
	if !strings.Contains(out, "Worktree setup done (run "+id+")") {
		t.Errorf("no wait: %s", out)
	}
	if !strings.Contains(out, "no node_modules yet") {
		t.Errorf("hint hidden without setup commands: %s", out)
	}
}

// setupSnapshot is two workspaces: w (the repo, pane %1 in /src/repo) and
// w2 (a worktree, pane %7 in /src/repo-wt/feat).
func setupSnapshot(caps Caps) Snapshot {
	return Snapshot{Backend: "herdr", Caps: caps, Groups: []Group{
		{ID: "w", Name: "repo", Tabs: []Tab{{ID: "w:t1", Panes: []Pane{{ID: "w:p1", Process: &ProcessInfo{Cwd: "/src/repo"}}}}}},
		{ID: "w2", Name: "feat", Tabs: []Tab{{ID: "w2:t1", Panes: []Pane{{ID: "w2:p1", Process: &ProcessInfo{Cwd: "/src/repo-wt/feat"}}}}}},
		{ID: "w3", Name: "other", Tabs: []Tab{{ID: "w3:t1", Panes: []Pane{{ID: "w3:p1", Process: &ProcessInfo{Cwd: "/src/repo"}}}}}},
	}}
}

func TestWorktreeSetupGroup(t *testing.T) {
	tc := newTestCLI(t, "linux")
	s := setupSnapshot(Caps{WorktreeSetup: true})
	if g, err := tc.worktreeSetupGroup(s, "w2"); err != nil || g.ID != "w2" {
		t.Errorf("--workspace = %v %v", g.ID, err)
	}
	if _, err := tc.worktreeSetupGroup(s, "nope"); err == nil {
		t.Error("an unknown --workspace was taken")
	}
	// This pane, by Herdr's variables.
	tc.env["HERDR_WORKSPACE_ID"], tc.env["HERDR_TAB_ID"], tc.env["HERDR_PANE_ID"] = "w2", "w2:t1", "w2:p1"
	if g, err := tc.worktreeSetupGroup(s, ""); err != nil || g.ID != "w2" {
		t.Errorf("self pane = %v %v", g.ID, err)
	}
	delete(tc.env, "HERDR_PANE_ID")
	// Else the folder: its nearest workspace folder.
	wd := t.TempDir()
	sub := filepath.Join(wd, "pkg", "a")
	os.MkdirAll(sub, 0o755)
	s.Groups[1].Tabs[0].Panes[0].Process.Cwd = wd
	t.Chdir(sub)
	if g, err := tc.worktreeSetupGroup(s, ""); err != nil || g.ID != "w2" {
		t.Errorf("by folder = %v %v", g.ID, err)
	}
	s.Groups[0].Tabs[0].Panes[0].Process.Cwd = filepath.Join(wd, "pkg")
	if g, err := tc.worktreeSetupGroup(s, ""); err != nil || g.ID != "w" {
		t.Errorf("nearest folder = %v %v", g.ID, err)
	}
	// Two workspaces on the same folder name the same repository.
	s.Groups[2].Tabs[0].Panes[0].Process.Cwd = filepath.Join(wd, "pkg")
	if g, err := tc.worktreeSetupGroup(s, ""); err != nil || g.ID != "w" {
		t.Errorf("same folder = %v %v", g.ID, err)
	}
	t.Chdir(t.TempDir())
	if _, err := tc.worktreeSetupGroup(s, ""); err == nil || !strings.Contains(err.Error(), "--workspace") {
		t.Errorf("no match = %v", err)
	}
}

func TestWorktreeSetupShowAndPropose(t *testing.T) {
	tc, s := scriptedCLI(t)
	snap := setupSnapshot(Caps{WorktreeSetup: true, Worktrees: true})
	s.set("GET /api/mux/snapshot", jsonAnswer(snap))
	var gotQuery string
	s.set("GET /api/mux/worktree-setup", func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		jsonAnswer(worktreeSetupAnswer{RepoName: "repo", ServerPath: "/usr/bin:/bin\x1b[2J", HerdrPlugin: &herdrPluginState{Enabled: true, RepoConfig: true},
			Entry: &worktreeSetupView{worktreeSetupConfig: worktreeSetupConfig{Copy: []string{".env.local"}, Setup: []string{"pnpm install"}, SetupTimeout: 10, TeardownTimeout: 5},
				Updated: "2026-11-29T09:00:00Z"}})(w, r)
	})
	if err := tc.dispatch("worktree-setup", []string{"show", "--workspace", "w2"}); err != nil {
		t.Fatalf("show: %v", err)
	}
	out := tc.stdout.String()
	for _, want := range []string{"Worktree setup of repo", "Copy:\n  .env.local", "Setup commands:\n  1. pnpm install", "Teardown commands: none",
		"Timeouts: setup 10 min, teardown 5 min", "PATH: /usr/bin:/bin[2J", "lamngockhuong.worktree-setup is on", "may run twice"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") || gotQuery != "groupId=w2" {
		t.Errorf("show printed an escape, or sent %q", gotQuery)
	}
	tc.stdout.Reset()
	if err := tc.dispatch("worktree-setup", []string{"show", "--workspace", "w2", "--json"}); err != nil {
		t.Fatal(err)
	}
	var js map[string]any
	if json.Unmarshal(tc.stdout.Bytes(), &js) != nil || js["repoName"] != "repo" {
		t.Errorf("--json = %s", tc.stdout)
	}

	// propose: checked here first, then sent with the group alone.
	tc.stdout.Reset()
	tc.stderr.Reset()
	err := tc.dispatch("worktree-setup", []string{"propose", "--workspace", "w2", `{"copy":["../x"],"setup":["a"]}`})
	if exitCode(err) != 1 || !strings.Contains(tc.stderr.String(), "copy[0]: goes outside the checkout") || countPosts(s, worktreeSetupProposalRoute) != 0 {
		t.Errorf("invalid propose: %v %s", err, tc.stderr)
	}
	if err := tc.dispatch("worktree-setup", []string{"propose", "--workspace", "w2", `{"commands":["x"]}`}); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Errorf("unknown field: %v", err)
	}
	s.set("POST "+worktreeSetupProposalRoute, answer(http.StatusOK, `{"id":"abcdefabcdefabcd","repoName":"repo","expiresAt":"2026-11-29T09:15:00Z"}`))
	tc.in = bufio.NewReader(strings.NewReader(`{"copy":[".env.local"],"setup":["pnpm install"]}`))
	if err := tc.dispatch("worktree-setup", []string{"propose", "--workspace", "w2", "-"}); err != nil {
		t.Fatalf("propose: %v %s", err, tc.stderr)
	}
	post := lastPost(s, worktreeSetupProposalRoute)
	if !strings.Contains(post, `"groupId":"w2"`) || strings.Contains(post, "/src/") || strings.Contains(post, `"dir"`) {
		t.Errorf("post: %s", post)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "Proposed a worktree setup for repo (id abcdefabcdefabcd)") || !strings.Contains(out, "replaces any earlier proposal") ||
		!strings.Contains(out, "apply it under Worktrees > Setup") {
		t.Errorf("propose out: %s", out)
	}
	s.set("POST "+worktreeSetupProposalRoute, answer(http.StatusBadRequest, `{"code":"invalid_worktree_setup","problems":[{"field":"setup","index":0,"reason":"bad"}]}`))
	tc.stderr.Reset()
	if err := tc.dispatch("worktree-setup", []string{"propose", "--workspace", "w2", `{"setup":["a"]}`}); exitCode(err) != 1 || !strings.Contains(tc.stderr.String(), "setup[0]: bad") {
		t.Errorf("server refusal: %v %s", err, tc.stderr)
	}
	s.set("POST "+worktreeSetupProposalRoute, answer(http.StatusForbidden, `{"code":"cli_only","error":"x"}`))
	if err := tc.dispatch("worktree-setup", []string{"propose", "--workspace", "w2", `{"setup":["a"]}`}); err == nil || !strings.Contains(err.Error(), "local socket") {
		t.Errorf("cli_only: %v", err)
	}
	// A server without the feature says so.
	s.set("GET /api/mux/snapshot", jsonAnswer(setupSnapshot(Caps{})))
	if err := tc.dispatch("worktree-setup", []string{"show", "--workspace", "w2"}); err == nil || !strings.Contains(err.Error(), "keeps no worktree setup") {
		t.Errorf("no caps: %v", err)
	}
	for _, args := range [][]string{{}, {"apply"}, {"show", "x"}, {"propose"}} {
		if err := tc.dispatch("worktree-setup", args); exitCode(err) != 2 {
			t.Errorf("usage %v: %v", args, err)
		}
	}
}

// The check is shown, checked and sent as the other commands; one not named
// is not sent, so the server keeps the one there.
func TestWorktreeSetupCheckShowAndPropose(t *testing.T) {
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(setupSnapshot(Caps{WorktreeSetup: true, Worktrees: true})))
	s.set("GET /api/mux/worktree-setup", jsonAnswer(worktreeSetupAnswer{RepoName: "repo", Entry: &worktreeSetupView{
		worktreeSetupConfig: worktreeSetupConfig{Check: []string{"pnpm test"}, SetupTimeout: 10, TeardownTimeout: 5, CheckTimeout: 25}}}))
	run := func(args ...string) (string, error) {
		tc.stdout.Reset()
		tc.stderr.Reset()
		err := tc.dispatch("worktree-setup", append(args[:1:1], append([]string{"--workspace", "w2"}, args[1:]...)...))
		return tc.stdout.String() + tc.stderr.String(), err
	}
	out, err := run("show")
	if err != nil || !strings.Contains(out, "Check commands:\n  1. pnpm test") || !strings.Contains(out, "check 25 min") {
		t.Errorf("show: %v\n%s", err, out)
	}
	s.set("POST "+worktreeSetupProposalRoute, answer(http.StatusOK, `{"id":"abcdefabcdefabcd","repoName":"repo","expiresAt":"2026-11-29T09:15:00Z"}`))
	if out, err := run("propose", `{"check":["a\nb"],"checkTimeout":61}`); exitCode(err) != 1 || !strings.Contains(out, "check[0]: ") || !strings.Contains(out, "checkTimeout") ||
		countPosts(s, worktreeSetupProposalRoute) != 0 {
		t.Errorf("invalid: %v %s", err, out)
	}
	if out, err := run("propose", `{"check":["pnpm test"],"checkTimeout":30}`); err != nil {
		t.Fatalf("propose: %v %s", err, out)
	}
	if post := lastPost(s, worktreeSetupProposalRoute); !strings.Contains(post, `"check":["pnpm test"]`) || !strings.Contains(post, `"checkTimeout":30`) {
		t.Errorf("post: %s", post)
	}
	if out, err := run("propose", `{"setup":["make"]}`); err != nil {
		t.Fatalf("propose: %v %s", err, out)
	}
	if post := lastPost(s, worktreeSetupProposalRoute); !strings.Contains(post, `"check":null`) {
		t.Errorf("a check not named: %s", post)
	}
}

func TestTeardownWait(t *testing.T) {
	tc, s := scriptedCLI(t)
	port, err := tc.agentsPort()
	if err != nil {
		t.Fatal(err)
	}
	j := jobView{job: job{Worktree: &jobTree{Branch: "feat", GroupID: "w2"}}}
	if got := tc.teardownWait(port, j); got != 0 {
		t.Errorf("unreadable = %s", got)
	}
	var asked string
	s.set("GET /api/mux/worktree-setup", func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query().Get("groupId")
		jsonAnswer(worktreeSetupAnswer{Entry: &worktreeSetupView{worktreeSetupConfig: worktreeSetupConfig{Teardown: []string{"x"}, TeardownTimeout: 7}}})(w, r)
	})
	if got := tc.teardownWait(port, j); got != 7*time.Minute+setupKillWait+setupStopWait || asked != "w2" {
		t.Errorf("teardown wait = %s (asked %q)", got, asked)
	}
	if got := tc.teardownWait(port, jobView{job: job{Workspace: "w", Worktree: &jobTree{}}}); got == 0 || asked != "w" {
		t.Errorf("by workspace = %s (asked %q)", got, asked)
	}
	if tc.teardownWait(port, jobView{}) != 0 {
		t.Error("a job without a worktree waits")
	}
}
