//go:build !windows

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func shortWorktreeWaits(t *testing.T) {
	t.Helper()
	busy, settle, pane, every, startEvery := agentsWorktreeBusyMost, agentsWorktreeSettle, agentsWorktreePaneWait, agentsWorktreeEvery, agentsStartEvery
	agentsWorktreeBusyMost, agentsWorktreeSettle, agentsWorktreePaneWait, agentsWorktreeEvery, agentsStartEvery =
		200*time.Millisecond, 60*time.Millisecond, 60*time.Millisecond, 5*time.Millisecond, time.Millisecond
	t.Cleanup(func() {
		agentsWorktreeBusyMost, agentsWorktreeSettle, agentsWorktreePaneWait, agentsWorktreeEvery, agentsStartEvery = busy, settle, pane, every, startEvery
	})
}

// worktreeScript serves a repo workspace w and, once the worktree of feat is
// made, its workspace w2 with pane %7 in /wt/feat. The returned func makes
// it (as a create the server finished would).
type worktreeScript struct {
	mu      sync.Mutex
	made    bool
	cwd     string // the new pane's directory
	dir     string // the worktree's directory in the list
	deletes int
	// agent: the new pane runs this task's agent (status, default idle);
	// agentOnStart: it does from the first start request on (one a run
	// before started).
	agent, agentOnStart bool
	status              string
}

func (ws *worktreeScript) make() {
	ws.mu.Lock()
	ws.made = true
	ws.mu.Unlock()
}

func newWorktreeScript(t *testing.T, s *scripted, caps Caps) *worktreeScript {
	t.Helper()
	ws := &worktreeScript{cwd: "/wt/feat", dir: "/wt/feat"}
	s.set("GET /api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		snap := Snapshot{Backend: "tmux", Caps: caps, Groups: []Group{{ID: "w", Name: "repo", Tabs: []Tab{
			{ID: "w:0", Name: "sh", Panes: []Pane{{ID: "%1", Process: &ProcessInfo{Cwd: "/src/repo"}}}}}}}}
		ws.mu.Lock()
		if ws.made {
			pane := Pane{ID: "%7", Process: &ProcessInfo{Cwd: ws.cwd}}
			if ws.agent {
				status := ws.status
				if status == "" {
					status = "idle"
				}
				pane.Agent = &AgentInfo{Name: "claude", Status: status}
			}
			snap.Groups = append(snap.Groups, Group{ID: "w2", Name: "repo-feat", Tabs: []Tab{
				{ID: "w2:0", Name: "sh", Panes: []Pane{pane}}}})
		}
		ws.mu.Unlock()
		jsonAnswer(snap)(w, r)
	})
	s.set("GET /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		l := worktreeListing{RepoName: "repo", Worktrees: []Worktree{{Path: "/src/repo", Branch: "main"}}, Branches: []string{"main", "old"}}
		ws.mu.Lock()
		if ws.made {
			l.Worktrees = append(l.Worktrees, Worktree{Path: ws.dir, Branch: "feat", Linked: true, Openable: true, GroupID: "w2"})
			l.Branches = append(l.Branches, "feat")
		}
		ws.mu.Unlock()
		jsonAnswer(l)(w, r)
	})
	s.set("DELETE /api/mux/tabs/w2:0", func(w http.ResponseWriter, r *http.Request) {
		ws.mu.Lock()
		ws.deletes++
		ws.mu.Unlock()
	})
	s.set("POST /api/mux/panes/%7/agent/start", func(w http.ResponseWriter, r *http.Request) {
		ws.mu.Lock()
		busy := ws.agentOnStart
		ws.agent = ws.agent || busy
		ws.mu.Unlock()
		if busy {
			answer(http.StatusConflict, `{"error":"the pane is running something other than its shell","code":"pane_busy"}`)(w, r)
			return
		}
		answer(http.StatusOK, `{"ok":true,"state":"starting","prompt":true}`)(w, r)
	})
	s.set("GET /api/mux/panes/%7/agent/start", jsonAnswer(map[string]string{"state": startReady}))
	return ws
}

var worktreeCaps = Caps{AgentStart: true, AgentStartCodex: true, Worktrees: true}

func countPosts(s *scripted, prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, p := range s.posts {
		if strings.HasPrefix(p, prefix) {
			n++
		}
	}
	return n
}

// lastPost is the last POST whose path and body start with prefix.
func lastPost(s *scripted, prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.posts) - 1; i >= 0; i-- {
		if strings.HasPrefix(s.posts[i], prefix) {
			return s.posts[i]
		}
	}
	return ""
}

func TestAgentsStartWorktree(t *testing.T) {
	shortWorktreeWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	start := func(args ...string) error {
		tc.stdout.Reset()
		return tc.dispatch("agents", append([]string{"start", "--workspace", "repo", "--kind", "claude"}, args...))
	}
	if err := start("--base", "main", "go"); exitCode(err) != 2 {
		t.Errorf("--base alone: %v", err)
	}
	// Busy once, then made.
	creates := 0
	s.set("POST /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		if creates++; creates == 1 {
			answer(http.StatusServiceUnavailable, `{"error":"busy","code":"busy"}`)(w, r)
			return
		}
		ws.make()
		answer(http.StatusOK, `{"ok":true,"id":"w2"}`)(w, r)
	})
	if err := start("--worktree", "feat", "--base", "main", "--name", "feat-agent", "fix it"); err != nil {
		t.Fatalf("%v (%s)", err, tc.stdout)
	}
	if strings.Contains(tc.stderr.String(), "--base") {
		t.Errorf("a base used is warned about: %s", tc.stderr)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "Started claude in pane %7 (workspace repo-feat, branch feat, in /wt/feat) with the prompt") {
		t.Errorf("out: %s", out)
	}
	s.mu.Lock()
	posts := strings.Join(s.posts, "\n")
	s.mu.Unlock()
	if !strings.Contains(posts, `/api/mux/worktrees {"base":"main","branch":"feat","groupId":"w","label":"feat-agent"}`) ||
		!strings.Contains(posts, `/api/mux/panes/%7/agent/start {"kind":"claude","newTab":true,"prompt":"fix it"}`) || strings.Contains(posts, "/api/mux/tabs") {
		t.Errorf("posts:\n%s", posts)
	}
	// The job says the start made its worktree (job finish may remove it).
	// It records the workspace it ran from; its pane is in the worktree's.
	if job := lastPost(s, "/api/mux/jobs "); !strings.Contains(job, `"worktree":{"base":"main","branch":"feat","made":true,"source":"w"}`) ||
		!strings.Contains(job, `"pane":"%7"`) || !strings.Contains(job, `"workspace":"w"`) {
		t.Errorf("job: %s", job)
	}
	// Run again: the worktree is there, so it is opened, not made again.
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":true}`))
	if err := start("--worktree", "feat", "again"); err != nil || countPosts(s, "/api/mux/worktrees ") != 2 || countPosts(s, "/api/mux/worktrees/open") != 1 {
		t.Errorf("again: %v %s", err, tc.stdout)
	}
	if job := lastPost(s, "/api/mux/jobs "); !strings.Contains(job, `"worktree":{"base":"","branch":"feat","source":"w"}`) {
		t.Errorf("job of a worktree opened again: %s", job)
	}
	// Its workspace was open already: the pane may hold the user's typing,
	// so the start clears it first (no newTab).
	last := lastPost(s, "/api/mux/panes/%7/agent/start")
	if !strings.Contains(last, `"newTab":false`) {
		t.Errorf("reused pane: %s", last)
	}
	// Opened again by this run (it was closed): a fresh shell.
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":false}`))
	if err := start("--worktree", "feat", "again"); err != nil {
		t.Fatal(err)
	}
	last = lastPost(s, "/api/mux/panes/%7/agent/start")
	if !strings.Contains(last, `"newTab":true`) {
		t.Errorf("reopened pane: %s", last)
	}
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true}`))
	if err := start("--worktree", "feat"); err == nil || !strings.Contains(err.Error(), "unexpected answer") ||
		!strings.Contains(err.Error(), "(branch feat, in /wt/feat stays)") {
		t.Errorf("no id: %v", err)
	}
	// The worktree is there and opening it is refused: it is named.
	s.set("POST /api/mux/worktrees/open", answer(http.StatusConflict, `{"error":"no","code":"open_failed"}`))
	if err := start("--worktree", "feat"); err == nil || !strings.Contains(err.Error(), "(open_failed)") ||
		!strings.Contains(err.Error(), "(branch feat, in /wt/feat stays)") {
		t.Errorf("open refused: %v", err)
	}
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":true}`))
	// Run again while the agent of the task still works in the pane:
	// nothing is started or sent.
	ws.mu.Lock()
	ws.agent, ws.status = true, "working"
	ws.mu.Unlock()
	before := countPosts(s, "/api/mux/panes/%7/agent/start")
	const stillRuns = "the agent of this task still runs in pane %7 (repo-feat/sh, claude); nothing was started: give it the task there: termote agents send %7 -"
	if err := start("--worktree", "feat", "again"); err == nil || !strings.Contains(err.Error(), stillRuns) ||
		!strings.Contains(err.Error(), "(workspace w2, branch feat, in /wt/feat stays)") || countPosts(s, "/api/mux/panes/%7/agent/start") != before ||
		countPosts(s, "/api/mux/panes/%7/agent/message") != 0 {
		t.Errorf("agent still works: %v", err)
	}
	// On a dialog: answered first.
	ws.mu.Lock()
	ws.status = "blocked"
	ws.mu.Unlock()
	if err := start("--worktree", "feat", "again"); err == nil || !strings.Contains(err.Error(), "waits on a dialog in pane %7; nothing was sent: termote agents answer %7") {
		t.Errorf("agent on a dialog: %v", err)
	}
	// Idle: it gets the prompt, as send gives it.
	ws.mu.Lock()
	ws.status = "idle"
	ws.mu.Unlock()
	s.set("GET /api/mux/panes/%7/agent/transcript", jsonAnswer(transcriptResponse{Cursor: "c7"}))
	s.set("POST /api/mux/panes/%7/agent/message", answer(http.StatusNoContent, ""))
	if err := start("--worktree", "feat", "again"); err != nil || !strings.Contains(tc.stdout.String(), "Continued in pane %7 (workspace repo-feat, branch feat): sent the prompt") ||
		countPosts(s, `/api/mux/panes/%7/agent/message {"cursor":"c7","text":"again"}`) != 1 || countPosts(s, "/api/mux/panes/%7/agent/start") != before {
		t.Errorf("idle agent: %v %s", err, tc.stdout)
	}
	// Idle without a prompt: nothing to give it.
	if err := start("--worktree", "feat"); err == nil || !strings.Contains(err.Error(), "runs idle in pane %7") {
		t.Errorf("idle, no prompt: %v", err)
	}
	ws.mu.Lock()
	ws.status = ""
	ws.mu.Unlock()
	// It starts between the snapshot read and the start: the refusal says
	// the same.
	ws.mu.Lock()
	ws.agent, ws.agentOnStart = false, true
	ws.mu.Unlock()
	if err := start("--worktree", "feat", "again"); err == nil || !strings.Contains(err.Error(), stillRuns) || strings.Contains(err.Error(), "pane_busy") ||
		!strings.Contains(err.Error(), "(workspace w2, branch feat, in /wt/feat stays)") {
		t.Errorf("agent started meanwhile: %v", err)
	}
	ws.mu.Lock()
	ws.agent, ws.agentOnStart = false, false
	ws.mu.Unlock()
	// A refused start keeps the worktree and names it; a program other
	// than an agent is named as such.
	s.set("POST /api/mux/panes/%7/agent/start", answer(http.StatusConflict, `{"error":"the pane runs something else","code":"pane_busy"}`))
	if err := start("--worktree", "feat"); err == nil || !strings.Contains(err.Error(), "(pane_busy); the pane runs a program, not its bare shell") ||
		!strings.Contains(err.Error(), "workspace w2, branch feat, in /wt/feat stays") || ws.deletes != 0 {
		t.Errorf("refused: %v, deletes %d", err, ws.deletes)
	}
	// The pane opened elsewhere: nothing started.
	ws.mu.Lock()
	ws.cwd = "/home/u"
	ws.mu.Unlock()
	if err := start("--worktree", "feat"); err == nil || !strings.Contains(err.Error(), "opened in /home/u, not in /wt/feat") || !strings.Contains(err.Error(), "stays") {
		t.Errorf("elsewhere: %v", err)
	}
	// No directory in time.
	ws.mu.Lock()
	ws.cwd = ""
	ws.mu.Unlock()
	if err := start("--worktree", "feat"); err == nil || !strings.Contains(err.Error(), "did not show its pane and directory in time") {
		t.Errorf("no dir: %v", err)
	}
}

// A worktree that is there already, from a run before or git worktree add,
// is opened as it is: --base is said not to be used, on stderr only, and the
// agent starts all the same.
func TestAgentsStartWorktreeBaseNotUsed(t *testing.T) {
	shortWorktreeWaits(t)
	tc, s := scriptedCLI(t)
	newWorktreeScript(t, s, worktreeCaps).make()
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":false}`))
	start := func(args ...string) {
		t.Helper()
		tc.stdout.Reset()
		tc.stderr.Reset()
		if err := tc.dispatch("agents", append([]string{"start", "--workspace", "repo", "--kind", "claude", "--worktree", "feat"}, args...)); err != nil {
			t.Fatalf("%v (%s)", err, tc.stderr)
		}
		if out := tc.stdout.String(); !strings.Contains(out, "Started claude in pane %7") || strings.Contains(out, "--base") {
			t.Errorf("out: %s", out)
		}
	}
	start("--base", "main", "go")
	const want = "[WARN] --base main is not used: branch feat has a worktree already (/wt/feat), which is opened as it is\n"
	if got := tc.stderr.String(); !strings.HasPrefix(got, want) || strings.Count(got, "--base") != 1 {
		t.Errorf("stderr %q, want %q", got, want)
	}
	start("go")
	if got := tc.stderr.String(); strings.Contains(got, "--base") {
		t.Errorf("without --base: %q", got)
	}
	if n := countPosts(s, "/api/mux/worktrees "); n != 0 {
		t.Errorf("made %d worktrees", n)
	}
}

func TestAgentsStartWorktreeRefusals(t *testing.T) {
	shortWorktreeWaits(t)
	tc, s := scriptedCLI(t)
	start := func(kind, branch string) error {
		tc.stdout.Reset()
		return tc.dispatch("agents", []string{"start", "--workspace", "w", "--kind", kind, "--worktree", branch, "go"})
	}
	// Checked before anything is made.
	newWorktreeScript(t, s, Caps{AgentStart: true, Worktrees: true})
	if err := start("codex", "feat"); err == nil || !strings.Contains(err.Error(), "cannot start Codex") {
		t.Errorf("codex: %v", err)
	}
	newWorktreeScript(t, s, Caps{AgentStart: true, AgentStartCodex: true})
	if err := start("claude", "feat"); err == nil || !strings.Contains(err.Error(), "cannot make worktrees") {
		t.Errorf("no worktrees: %v", err)
	}
	newWorktreeScript(t, s, worktreeCaps)
	// A prompt on Windows, which the server refuses in any shell: refused
	// before the worktree or a tab is made for it.
	goos := startPromptGOOS
	startPromptGOOS = "windows"
	err := start("claude", "feat")
	startPromptGOOS = goos
	if err == nil || !strings.Contains(err.Error(), "at its start on Windows") {
		t.Errorf("prompt on Windows: %v", err)
	}
	// A prompt the agent would run as a shell command: refused before the
	// worktree or a tab is made for it, as the server would refuse it.
	for _, args := range [][]string{{"--worktree", "feat", " !touch x"}, {"!touch x"}} {
		err := tc.dispatch("agents", append([]string{"start", "--workspace", "w", "--kind", "claude"}, args...))
		if err == nil || !strings.Contains(err.Error(), `never starts with "!"`) {
			t.Errorf("! prompt %q: %v", args, err)
		}
	}
	for branch, want := range map[string]string{"old": "already exists; pick a new name", "main": "is the main worktree's",
		// git keeps a branch's name from being a folder of another's.
		"old/case": "branch old exists, so git cannot make old/case", "main/x/y": "branch main exists, so git cannot make main/x/y"} {
		if err := start("claude", branch); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", branch, err)
		}
	}
	if n := countPosts(s, "/api/mux/"); n != 0 {
		t.Errorf("made something: %v", s.posts)
	}
	// The server's refusals, worded.
	for code, want := range map[string]string{"linked_source": "from the main checkout's workspace", "invalid_name": "not a valid branch name",
		"open_failed": "open it from the PWA", "branch_exists": "pick a new branch name", "branch_clash": "(branch_clash)"} {
		s.set("POST /api/mux/worktrees", answer(http.StatusConflict, `{"error":"no","code":"`+code+`"}`))
		// Nothing was made, so nothing is said to stay.
		if err := start("claude", "feat"); err == nil || !strings.Contains(err.Error(), "("+code+")") || !strings.Contains(err.Error(), want) ||
			strings.Contains(err.Error(), "stay") {
			t.Errorf("%s: %v", code, err)
		}
	}
	// Busy past the wait.
	s.set("POST /api/mux/worktrees", answer(http.StatusServiceUnavailable, `{"error":"busy","code":"busy"}`))
	if err := start("claude", "feat"); err == nil || !strings.Contains(err.Error(), "(busy)") {
		t.Errorf("busy: %v", err)
	}
	// Did not answer in time, and never shows up: nothing made again.
	s.set("POST /api/mux/worktrees", answer(http.StatusGatewayTimeout, `{"error":"later","code":"unknown"}`))
	before := countPosts(s, "/api/mux/worktrees ")
	if err := start("claude", "feat"); err == nil || !strings.Contains(err.Error(), "did not show up") || countPosts(s, "/api/mux/worktrees ") != before+1 {
		t.Errorf("unknown: %v", err)
	}
}

// A create the server could not wait for, or whose answer was lost, is
// followed in the list and goes on once the worktree shows.
func TestAgentsStartWorktreeSettles(t *testing.T) {
	shortWorktreeWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	s.set("POST /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		go func() { time.Sleep(15 * time.Millisecond); ws.make() }()
		answer(http.StatusGatewayTimeout, `{"error":"later","code":"unknown"}`)(w, r)
	})
	if err := tc.dispatch("agents", []string{"start", "--workspace", "w", "--kind", "claude", "--worktree", "feat", "go"}); err != nil {
		t.Fatalf("unknown: %v", err)
	}
	ws.mu.Lock()
	ws.made = false
	ws.mu.Unlock()
	s.set("POST /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		ws.make()
		hangUp(w, r)
	})
	if err := tc.dispatch("agents", []string{"start", "--workspace", "w", "--kind", "claude", "--worktree", "feat", "go"}); err != nil {
		t.Fatalf("hang up: %v", err)
	}
	if n := countPosts(s, "/api/mux/worktrees "); n != 2 {
		t.Errorf("creates %d", n)
	}
}

// Every failure once the worktree exists names what stays, though the
// workspace or the directory may not be known yet.
func TestAgentsStartWorktreeNamesWhatStays(t *testing.T) {
	shortWorktreeWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	start := func() error {
		ws.mu.Lock()
		ws.made = false
		ws.mu.Unlock()
		return tc.dispatch("agents", []string{"start", "--workspace", "w", "--kind", "claude", "--worktree", "feat", "go"})
	}
	const stays = "(branch feat and its worktree stay; see the PWA's worktrees)"

	// Made, but the answer cannot be read.
	s.set("POST /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		ws.make()
		answer(http.StatusOK, `{"ok":true}`)(w, r)
	})
	if err := start(); err == nil || !strings.Contains(err.Error(), "unexpected answer") || !strings.Contains(err.Error(), stays) {
		t.Errorf("unreadable answer: %v", err)
	}

	// Made, answered 200, yet not in the list read after it.
	s.set("POST /api/mux/worktrees", answer(http.StatusOK, `{"ok":true,"id":"w2"}`))
	if err := start(); err == nil || !strings.Contains(err.Error(), "not in the list after it was made") || !strings.Contains(err.Error(), stays) {
		t.Errorf("not listed: %v", err)
	}

	// Made, and the list read after it fails.
	lists := 0
	listed := func(w http.ResponseWriter, r *http.Request) {
		if lists++; lists > 1 {
			answer(http.StatusInternalServerError, `{"error":"no","code":"internal"}`)(w, r)
			return
		}
		jsonAnswer(worktreeListing{RepoName: "repo", Worktrees: []Worktree{{Path: "/src/repo", Branch: "main"}}, Branches: []string{"main"}})(w, r)
	}
	s.set("GET /api/mux/worktrees", listed)
	s.set("POST /api/mux/worktrees", answer(http.StatusOK, `{"ok":true,"id":"w2"}`))
	if err := start(); err == nil || !strings.Contains(err.Error(), stays) {
		t.Errorf("list after: %v", err)
	}

	// The answer to a create is cut short: nothing is known to be made.
	s.set("GET /api/mux/worktrees", listed)
	lists = 0
	s.set("POST /api/mux/worktrees", shortBody)
	if err := start(); err == nil || !strings.Contains(err.Error(), "reading the server's answer") || strings.Contains(err.Error(), "stay") {
		t.Errorf("create cut short: %v", err)
	}

	// A create that did not answer shows in the list with no workspace, and
	// opening it is refused.
	shown := false
	s.set("GET /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		l := worktreeListing{RepoName: "repo", Worktrees: []Worktree{{Path: "/src/repo", Branch: "main"}}, Branches: []string{"main"}}
		if shown {
			l.Worktrees = append(l.Worktrees, Worktree{Path: "/wt/feat", Branch: "feat", Linked: true, Openable: true})
			l.Branches = append(l.Branches, "feat")
		}
		jsonAnswer(l)(w, r)
	})
	s.set("POST /api/mux/worktrees", func(w http.ResponseWriter, r *http.Request) {
		shown = true
		answer(http.StatusGatewayTimeout, `{"error":"later","code":"unknown"}`)(w, r)
	})
	s.set("POST /api/mux/worktrees/open", answer(http.StatusConflict, `{"error":"no","code":"open_failed"}`))
	if err := start(); err == nil || !strings.Contains(err.Error(), "(open_failed)") || !strings.Contains(err.Error(), stays) {
		t.Errorf("settled, open refused: %v", err)
	}

	// Run again: the worktree is listed, and the answer to opening it is cut
	// short.
	s.set("POST /api/mux/worktrees/open", shortBody)
	if err := start(); err == nil || !strings.Contains(err.Error(), "reading the server's answer") ||
		!strings.Contains(err.Error(), "(branch feat, in /wt/feat stays)") {
		t.Errorf("open cut short: %v", err)
	}
}

// What the list and the snapshot say before and after the worktree is made.
func TestAgentsStartWorktreeListFailures(t *testing.T) {
	shortWorktreeWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	start := func() error {
		return tc.dispatch("agents", []string{"start", "--workspace", "w", "--kind", "claude", "--worktree", "feat", "go"})
	}
	// The first list fails: nothing is made, nothing is said to stay.
	s.set("GET /api/mux/worktrees", answer(http.StatusInternalServerError, `{"error":"no","code":"internal"}`))
	if err := start(); err == nil || !strings.Contains(err.Error(), "(internal)") || strings.Contains(err.Error(), "stay") || countPosts(s, "/api/mux/") != 0 {
		t.Errorf("first list: %v", err)
	}
	// A worktree the server cannot open is refused before anything is made.
	s.set("GET /api/mux/worktrees", jsonAnswer(worktreeListing{RepoName: "repo",
		Worktrees: []Worktree{{Path: "/src/repo", Branch: "main"}, {Path: "/wt/feat", Branch: "feat", Linked: true}}, Branches: []string{"main", "feat"}}))
	if err := start(); err == nil || !strings.Contains(err.Error(), "(/wt/feat) cannot be opened") || countPosts(s, "/api/mux/") != 0 {
		t.Errorf("not openable: %v", err)
	}
	// The snapshot fails while the new workspace is awaited: it is named.
	ws = newWorktreeScript(t, s, worktreeCaps)
	ws.make()
	opened := false
	snapshot := s.routes["GET /api/mux/snapshot"]
	s.set("GET /api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		if opened {
			answer(http.StatusInternalServerError, `{"error":"no","code":"internal"}`)(w, r)
			return
		}
		snapshot(w, r)
	})
	s.set("POST /api/mux/worktrees/open", func(w http.ResponseWriter, r *http.Request) {
		opened = true
		answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":true}`)(w, r)
	})
	if err := start(); err == nil || !strings.Contains(err.Error(), "workspace w2, branch feat, in /wt/feat stays") {
		t.Errorf("snapshot after: %v", err)
	}
}

// A new worktree has no node_modules: start reminds the caller to install
// the dependencies its lockfile names, since its git hooks are skipped.
func TestAgentsStartWorktreeDepsHint(t *testing.T) {
	shortWorktreeWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	dir := t.TempDir()
	ws.cwd, ws.dir = dir, dir
	ws.make()
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":false}`))
	start := func() string {
		t.Helper()
		tc.stdout.Reset()
		if err := tc.dispatch("agents", []string{"start", "--workspace", "repo", "--kind", "claude", "--worktree", "feat", "go"}); err != nil {
			t.Fatalf("%v (%s)", err, tc.stdout)
		}
		return tc.stdout.String()
	}
	const hint = "The worktree has no node_modules yet"
	if out := start(); strings.Contains(out, hint) {
		t.Errorf("no lockfile: %s", out)
	}
	writeFile(t, filepath.Join(dir, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\n")
	if out := start(); !strings.Contains(out, hint+", so its git hooks and scripts are skipped: install its dependencies there first (pnpm install in "+dir+")") {
		t.Errorf("pnpm: %s", out)
	}
	os.Mkdir(filepath.Join(dir, "node_modules"), 0o755)
	if out := start(); strings.Contains(out, hint) {
		t.Errorf("installed: %s", out)
	}
	// A start that waits on a dialog says it too.
	os.Remove(filepath.Join(dir, "node_modules"))
	s.set("GET /api/mux/panes/%7/agent/start", jsonAnswer(map[string]string{"state": startBlocked}))
	tc.stdout.Reset()
	err := tc.dispatch("agents", []string{"start", "--workspace", "repo", "--kind", "claude", "--worktree", "feat", "go"})
	if exitCode(err) != agentsExitDialog || !strings.Contains(tc.stdout.String(), hint) {
		t.Errorf("dialog: %v %s", err, tc.stdout)
	}
}

func TestWorktreeDepsHint(t *testing.T) {
	if worktreeDepsHint("") != "" {
		t.Error("no directory")
	}
	for _, l := range worktreeLockfiles {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, l.file), "x")
		if got := worktreeDepsHint(dir); !strings.Contains(got, "("+l.install+" in "+dir+")") {
			t.Errorf("%s: %q", l.file, got)
		}
	}
	// A lockfile that is a directory is not one.
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "yarn.lock"), 0o755)
	if got := worktreeDepsHint(dir); got != "" {
		t.Errorf("directory: %q", got)
	}
}

func TestClashingBranch(t *testing.T) {
	list := []string{"main", "test", "feat/a", "feature"}
	for branch, want := range map[string]string{"test/x": "test", "feat": "feat/a", "feat/a/b": "feat/a", "feat/b": "", "test-x": "", "featur": "", "feature/x": "feature"} {
		if got := clashingBranch(list, branch); got != want {
			t.Errorf("%s: %q, want %q", branch, got, want)
		}
	}
}

// A start run again for a job made from an issue, whose worktree's agent
// runs idle: it gets the sentence about the issue first, then the prompt,
// in one message; without a prompt, the sentence alone.
func TestAgentsStartWorktreeIssue(t *testing.T) {
	shortWorktreeWaits(t)
	tc, s := scriptedCLI(t)
	ws := newWorktreeScript(t, s, worktreeCaps)
	ws.make()
	ws.agent = true
	iss := jobIssue{Repo: "github.com/o/r", Number: 42, URL: "https://github.com/o/r/issues/42", State: "open"}
	line := issueLine(iss)
	todo := jobView{job: job{ID: "j1", Title: "Issue o/r#42", State: "todo", Workspace: "w", Issue: &iss}, IssueLine: line}
	s.set("GET /api/mux/jobs", jsonAnswer(map[string]any{"jobs": []jobView{todo}, "jobFields": jobFields}))
	s.set("POST /api/mux/worktrees/open", answer(http.StatusOK, `{"ok":true,"id":"w2","alreadyOpen":true}`))
	s.set("GET /api/mux/panes/%7/agent/transcript", jsonAnswer(transcriptResponse{Cursor: "c7"}))
	s.set("POST /api/mux/panes/%7/agent/message", answer(http.StatusNoContent, ""))
	s.set("PATCH /api/mux/jobs/j1", jsonAnswer(map[string]any{"job": todo}))
	for _, c := range []struct{ prompt, text string }{{"again", line + "\n\nagain"}, {"", line}} {
		args := []string{"start", "--workspace", "repo", "--kind", "claude", "--job", "j1", "--worktree", "feat"}
		if c.prompt != "" {
			args = append(args, c.prompt)
		}
		tc.stdout.Reset()
		if err := tc.dispatch("agents", args); err != nil {
			t.Fatalf("%q: %v (%s)", c.prompt, err, tc.stdout)
		}
		msg := `/api/mux/panes/%7/agent/message {"cursor":"c7","text":` + string(mustJSON(c.text)) + `}`
		if countPosts(s, msg) != 1 || !strings.Contains(tc.stdout.String(), "Continued job j1 in pane %7") {
			t.Errorf("%q: %v %s", c.prompt, s.posts, tc.stdout)
		}
	}
}
