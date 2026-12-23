//go:build !windows

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// scripted serves the local socket for a port with an answer per route
// ("GET /api/mux/snapshot"); a route without one answers 404 not found.
type scripted struct {
	mu     sync.Mutex
	routes map[string]http.HandlerFunc
	posts  []string // bodies of the POSTs, in order
}

func (s *scripted) set(route string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[route] = h
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}
}

func jsonAnswer(v any) http.HandlerFunc {
	b, _ := json.Marshal(v)
	return answer(http.StatusOK, string(b))
}

// hangUp reads the request and drops the connection unanswered.
func hangUp(w http.ResponseWriter, r *http.Request) {
	conn, _, _ := http.NewResponseController(w).Hijack()
	conn.Close()
}

// shortBody promises more than it sends, so reading the body fails.
func shortBody(w http.ResponseWriter, r *http.Request) {
	conn, buf, _ := http.NewResponseController(w).Hijack()
	buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\"x\"")
	buf.Flush()
	conn.Close()
}

var scriptedPort = 7400

func scriptedCLI(t *testing.T) (*testCLI, *scripted) {
	t.Helper()
	tc, dir := socketCLI(t)
	scriptedPort++
	port := scriptedPort
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("secret")})
	s := &scripted{routes: map[string]http.HandlerFunc{}}
	ln, cleanup, err := openLocalSocket(dir, strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var b strings.Builder
			bufio.NewReader(r.Body).WriteTo(&b)
			s.mu.Lock()
			s.posts = append(s.posts, r.URL.Path+" "+b.String())
			s.mu.Unlock()
		}
		s.mu.Lock()
		h := s.routes[r.Method+" "+r.URL.Path]
		s.mu.Unlock()
		if h == nil {
			h = answer(http.StatusNotFound, `{"error":"not found"}`)
		}
		h(w, r)
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close(); cleanup() })
	return tc, s
}

// oneAgent: pane %1 named api runs Claude Code, %2 a shell, in workspace w.
func oneAgent(status string) Snapshot {
	return Snapshot{Backend: "tmux", Caps: Caps{AgentStart: true}, Groups: []Group{{ID: "w", Name: "w", Tabs: []Tab{
		{ID: "w:0", Name: "api", Panes: []Pane{{ID: "%1", Agent: &AgentInfo{Name: "claude", Status: status}}}},
		{ID: "w:1", Name: "sh", Panes: []Pane{{ID: "%2"}}},
	}}}}
}

const okTranscript = `{"agent":"claude","cursor":"c1","entries":[]}`

func TestAgentsCallFailures(t *testing.T) {
	tc, s := scriptedCLI(t)
	port := scriptedPort
	if _, err := tc.agentsCall(port, http.MethodPost, "/x", map[string]any{"c": make(chan int)}, time.Second); err == nil {
		t.Error("a body that is not JSON was sent")
	}
	s.set("POST /x", hangUp)
	if _, err := tc.agentsCall(port, http.MethodPost, "/x", map[string]string{}, time.Second); err == nil || !strings.Contains(err.Error(), "may have been made") {
		t.Errorf("hang up: %v", err)
	}
	s.set("GET /y", shortBody)
	if _, err := tc.agentsCall(port, http.MethodGet, "/y", nil, time.Second); err == nil || !strings.Contains(err.Error(), "reading the server's answer") {
		t.Errorf("short body: %v", err)
	}
	s.set("GET /api/mux/snapshot", answer(http.StatusOK, "nope"))
	if err := tc.dispatch("agents", []string{"list"}); err == nil || !strings.Contains(err.Error(), "unexpected answer") {
		t.Errorf("bad JSON: %v", err)
	}
}

func TestAgentsListScripted(t *testing.T) {
	tc, s := scriptedCLI(t)
	snap := oneAgent("working")
	snap.Groups[0].Tabs[0].Panes[0].Name = "lead"
	s.set("GET /api/mux/snapshot", jsonAnswer(snap))
	pct := 42.0
	s.set("GET /api/mux/overview", jsonAnswer(overviewResponse{Panes: []overviewPane{{PaneID: "%1", Usage: &overviewUsage{ContextPercent: &pct}}}}))
	if err := tc.dispatch("agents", []string{"list", "--json"}); err != nil {
		t.Fatal(err)
	}
	var l agentsListing
	json.Unmarshal(tc.stdout.Bytes(), &l)
	if len(l.Agents) != 1 || l.Agents[0].Name != "lead" || l.Agents[0].ContextPercent == nil || *l.Agents[0].ContextPercent != 42 {
		t.Errorf("listing %+v", l)
	}
	// The overview failing leaves the list whole; no agent at all.
	s.set("GET /api/mux/overview", answer(http.StatusInternalServerError, `{"error":"internal error"}`))
	s.set("GET /api/mux/snapshot", jsonAnswer(Snapshot{Groups: []Group{{ID: "w", Name: "w"}}}))
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"list"}); err != nil || !strings.Contains(tc.stdout.String(), "No agent runs in any pane.") {
		t.Errorf("no agent: %v %s", err, tc.stdout)
	}
}

func TestAgentsFlagErrors(t *testing.T) {
	tc, _ := scriptedCLI(t)
	for _, args := range [][]string{{"read", "%1", "--nope"}, {"wait", "%1", "--nope"}, {"answer", "%1", "--nope"}, {"start", "--nope"}} {
		if err := tc.dispatch("agents", args); exitCode(err) != 2 {
			t.Errorf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{{"install", "--nope"}, {"status", "--nope"}} {
		if err := tc.dispatch("skills", args); exitCode(err) != 2 {
			t.Errorf("skills %v: %v", args, err)
		}
	}
}

func TestAgentsReadScripted(t *testing.T) {
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	if err := tc.dispatch("agents", []string{"read", "%1"}); err == nil || !strings.Contains(err.Error(), "update it") {
		t.Errorf("no transcript route: %v", err)
	}
	s.set("GET /api/mux/panes/%1/agent/transcript", answer(http.StatusOK,
		`{"agent":"claude","entries":[{"role":"user","ts":"2026-11-22T09:00:00Z","parts":[{"kind":"text","text":"hi"}]}]}`))
	if err := tc.dispatch("agents", []string{"read", "api"}); err != nil || !strings.Contains(tc.stdout.String(), "## user (2026-11-22T09:00:00Z)") {
		t.Errorf("ts: %v %s", err, tc.stdout)
	}
}

func TestAgentsSendScripted(t *testing.T) {
	tc, s := scriptedCLI(t)
	tc.cli.in = bufio.NewReader(failingReader{r: strings.NewReader("")})
	if err := tc.dispatch("agents", []string{"send", "%1", "-"}); err == nil || !strings.Contains(err.Error(), "reading the message") {
		t.Errorf("read error: %v", err)
	}
	tc.cli.in = bufio.NewReader(strings.NewReader(strings.Repeat("x", agentMessageBody+10)))
	if err := tc.dispatch("agents", []string{"send", "%1", "-"}); err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("too long: %v", err)
	}
	if err := tc.dispatch("agents", []string{"send", "%1", "hi"}); err == nil || !strings.Contains(err.Error(), "update it") {
		t.Errorf("no snapshot: %v", err)
	}
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	if err := tc.dispatch("agents", []string{"send", "%1", "hi"}); err == nil {
		t.Error("send without a transcript route")
	}
	// session_changed once: read again and sent.
	s.set("GET /api/mux/panes/%1/agent/transcript", answer(http.StatusOK, okTranscript))
	n := 0
	s.set("POST /api/mux/panes/%1/agent/message", func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			answer(http.StatusConflict, `{"error":"the pane runs another session now","code":"session_changed"}`)(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := tc.dispatch("agents", []string{"send", "%1", "hi"}); err != nil || n != 2 {
		t.Errorf("session changed: %v after %d posts", err, n)
	}
	// No answer to the message: never sent again.
	s.set("POST /api/mux/panes/%1/agent/message", hangUp)
	if err := tc.dispatch("agents", []string{"send", "%1", "hi"}); err == nil || !strings.Contains(err.Error(), "may have been made") {
		t.Errorf("hang up: %v", err)
	}
	// Twice: refused.
	s.set("POST /api/mux/panes/%1/agent/message", answer(http.StatusConflict, `{"error":"the pane runs another session now","code":"session_changed"}`))
	if err := tc.dispatch("agents", []string{"send", "%1", "hi"}); err == nil || !strings.Contains(err.Error(), "(session_changed)") {
		t.Errorf("changed twice: %v", err)
	}
}

// A pane whose agent has no session yet (a Codex before its first message)
// gets the message as a starting one: no cursor, "starting" set. A session
// made meanwhile is read and the message sent with its cursor.
func TestAgentsSendStartingScripted(t *testing.T) {
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	noSession := answer(http.StatusNotFound, `{"error":"no agent session in this pane"}`)
	s.set("GET /api/mux/panes/%1/agent/transcript", noSession)
	const messagePath = "/api/mux/panes/%1/agent/message "
	// bodies: the messages posted since the last call
	bodies := func() []map[string]any {
		s.mu.Lock()
		defer s.mu.Unlock()
		var out []map[string]any
		for _, p := range s.posts {
			if b, ok := strings.CutPrefix(p, messagePath); ok {
				var m map[string]any
				json.Unmarshal([]byte(b), &m)
				out = append(out, m)
			}
		}
		s.posts = nil
		return out
	}
	s.set("POST /api/mux/panes/%1/agent/message", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if err := tc.dispatch("agents", []string{"send", "%1", "review the diff"}); err != nil || !strings.Contains(tc.stdout.String(), "Sent to") {
		t.Fatalf("starting send: %v %s", err, tc.stdout)
	}
	if b := bodies(); len(b) != 1 || b[0]["starting"] != true || b[0]["cursor"] != nil || b[0]["text"] != "review the diff" {
		t.Errorf("bodies = %v", b)
	}
	n := 0
	s.set("POST /api/mux/panes/%1/agent/message", func(w http.ResponseWriter, r *http.Request) {
		if n++; n == 1 {
			s.set("GET /api/mux/panes/%1/agent/transcript", answer(http.StatusOK, okTranscript))
			answer(http.StatusConflict, `{"error":"the pane runs another session now","code":"session_changed"}`)(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := tc.dispatch("agents", []string{"send", "%1", "hi"}); err != nil {
		t.Fatalf("session made meanwhile: %v", err)
	}
	if b := bodies(); len(b) != 2 || b[1]["starting"] != nil || b[1]["cursor"] == nil {
		t.Errorf("bodies = %v, the second with the transcript's cursor", b)
	}
	// Any other refusal of the read is not a starting agent: nothing sent.
	s.set("GET /api/mux/panes/%1/agent/transcript", answer(http.StatusNotFound, `{"error":"transcript not found"}`))
	if err := tc.dispatch("agents", []string{"send", "%1", "hi"}); err == nil {
		t.Error("sent without a transcript")
	}
	if b := bodies(); len(b) != 0 {
		t.Errorf("bodies = %v", b)
	}
}

// activityOf answers /api/mux/activity with latest and, after a mark, the
// events past it.
func activityOf(latest uint64, events ...activityEvent) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page := activityPage{Latest: latest, Events: []activityEvent{}}
		after, err := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		if err != nil {
			page.Reset = true
		}
		for _, e := range events {
			if page.Reset || e.Seq > after {
				page.Events = append(page.Events, e)
			}
		}
		jsonAnswer(page)(w, r)
	}
}

func TestAgentsWaitScripted(t *testing.T) {
	shortWait(t)
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("working")))
	// A server without the activity route.
	if err := tc.dispatch("agents", []string{"wait", "%1"}); err == nil || !strings.Contains(err.Error(), "update it") {
		t.Errorf("no activity: %v", err)
	}
	s.set("GET /api/mux/activity", activityOf(1))
	// The activity read keeps failing.
	s.set("GET /api/mux/activity", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("after") {
			answer(http.StatusInternalServerError, `{"error":"activity failed"}`)(w, r)
			return
		}
		activityOf(1)(w, r)
	})
	if err := tc.dispatch("agents", []string{"wait", "%1"}); err == nil || !strings.Contains(err.Error(), "activity failed") {
		t.Errorf("activity fails: %v", err)
	}
	s.set("GET /api/mux/activity", activityOf(1))
	// A pane named twice is waited on once; a pane without an agent is refused.
	if err := tc.dispatch("agents", []string{"wait", "%1", "%2"}); err == nil || !strings.Contains(err.Error(), "runs no agent") {
		t.Errorf("shell pane: %v", err)
	}
	s.set("GET /api/mux/activity", activityOf(3, activityEvent{Seq: 3, Key: "%1", PaneID: "%1", From: "working", To: "idle"}))
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"wait", "%1", "api", "--after", "2"}); err != nil ||
		strings.Count(tc.stdout.String(), "is done") != 1 || !strings.Contains(tc.stdout.String(), "next: no pane left to wait on") {
		t.Errorf("twice: %v %s", err, tc.stdout)
	}
	s.set("GET /api/mux/activity", activityOf(1))
	n := 0
	s.set("GET /api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			jsonAnswer(oneAgent("working"))(w, r)
			return
		}
		answer(http.StatusInternalServerError, `{"error":"internal error"}`)(w, r)
	})
	if err := tc.dispatch("agents", []string{"wait", "%1"}); err == nil || !strings.Contains(err.Error(), "internal error") {
		t.Errorf("snapshot fails: %v", err)
	}
	// The pane leaves the snapshot.
	n = 0
	s.set("GET /api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			jsonAnswer(oneAgent("working"))(w, r)
			return
		}
		jsonAnswer(Snapshot{})(w, r)
	})
	if err := tc.dispatch("agents", []string{"wait", "%1"}); exitCode(err) != agentsExitGone {
		t.Errorf("pane gone: %v", err)
	}
}

func TestAgentsAnswerScripted(t *testing.T) {
	tc, s := scriptedCLI(t)
	if err := tc.dispatch("agents", []string{"answer", "%1", "--text", "x"}); err == nil {
		t.Error("answered without a server")
	}
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("blocked")))
	if err := tc.dispatch("agents", []string{"answer", "%1"}); err == nil || !strings.Contains(err.Error(), "update it") {
		t.Errorf("no prompt route: %v", err)
	}
	multi := AgentPrompt{PromptID: "p1", Kind: "multiselect", Title: "Pick", Body: "Which?",
		Options:  []PromptOption{{Index: 1, Label: "Milk", Checked: true, Detail: "warm"}, {Index: 2, Label: "Sugar"}},
		FreeText: &PromptFreeText{Index: 3, Label: "Type something"}}
	s.set("GET /api/mux/panes/%1/agent/prompt", jsonAnswer(promptResponse{Prompt: &multi}))
	if err := tc.dispatch("agents", []string{"answer", "%1"}); err != nil {
		t.Fatal(err)
	}
	out := tc.stdout.String()
	for _, want := range []string{"Dialog (multiselect): Pick", "Which?", "1. Milk [x] - warm", "3. Type something (answer with --text)", "| next | --text <answer>"} {
		if !strings.Contains(out, want) {
			t.Errorf("dialog misses %q:\n%s", want, out)
		}
	}
	// The answers sent: text, cancel, next.
	s.set("POST /api/mux/panes/%1/agent/answer", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, args := range [][]string{{"--text", "oat milk"}, {"cancel"}, {"next"}} {
		if err := tc.dispatch("agents", append([]string{"answer", "%1"}, args...)); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	for i, want := range []string{`"choice":{"text":"oat milk"}`, `"choice":"cancel"`, `"choice":"next"`} {
		if i >= len(s.posts) || !strings.Contains(s.posts[i], want) || !strings.Contains(s.posts[i], `"promptId":"p1"`) {
			t.Errorf("post %d = %v, want %s", i, s.posts, want)
		}
	}
	// The dialog changed meanwhile: the new one is shown.
	changed, _ := json.Marshal(map[string]any{"error": "the screen changed", "code": "prompt_changed", "prompt": AgentPrompt{Kind: "permission", Title: "Edit file", PromptID: "p2", Options: []PromptOption{{Index: 1, Label: "Yes"}}}})
	s.set("POST /api/mux/panes/%1/agent/answer", answer(http.StatusConflict, string(changed)))
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"answer", "%1", "1"}); err == nil || !strings.Contains(tc.stdout.String(), "The dialog changed; it now reads:") || !strings.Contains(tc.stdout.String(), "Edit file") {
		t.Errorf("changed: %v %s", err, tc.stdout)
	}
	s.set("POST /api/mux/panes/%1/agent/answer", hangUp)
	if err := tc.dispatch("agents", []string{"answer", "%1", "1"}); err == nil || !strings.Contains(err.Error(), "may have been made") {
		t.Errorf("hang up: %v", err)
	}
	// A dialog Termote cannot answer.
	s.set("GET /api/mux/panes/%1/agent/prompt", jsonAnswer(promptResponse{Prompt: &AgentPrompt{Kind: "unsupported", Title: "Trust this folder?"}}))
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"answer", "%1", "1"}); err == nil || !strings.Contains(err.Error(), "ask the user to answer it in the terminal") ||
		!strings.Contains(tc.stdout.String(), "the user answers it in the terminal") {
		t.Errorf("unsupported: %v %s", err, tc.stdout)
	}
}

func TestAgentsStartScripted(t *testing.T) {
	every := agentsStartEvery
	agentsStartEvery = 5 * time.Millisecond
	t.Cleanup(func() { agentsStartEvery = every })
	shortTabWait(t)
	tc, s := scriptedCLI(t)
	start := func(args ...string) error {
		tc.stdout.Reset()
		return tc.dispatch("agents", append([]string{"start", "--workspace", "w", "--kind", "claude"}, args...))
	}
	tc.cli.in = bufio.NewReader(failingReader{r: strings.NewReader("")})
	if err := start("-"); err == nil || !strings.Contains(err.Error(), "reading the message") {
		t.Errorf("stdin: %v", err)
	}
	if err := start(strings.Repeat("x", agentMaxText+1)); err == nil || !strings.Contains(err.Error(), "longer than 16 KB") {
		t.Errorf("long prompt: %v", err)
	}
	if err := start(); err == nil || !strings.Contains(err.Error(), "update it") {
		t.Errorf("no snapshot: %v", err)
	}
	snap := oneAgent("idle")
	snap.Caps.AgentStart = false
	s.set("GET /api/mux/snapshot", jsonAnswer(snap))
	if err := start(); err == nil || !strings.Contains(err.Error(), "backend of this server cannot start agents") {
		t.Errorf("no agent start: %v", err)
	}
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	if err := start(); err == nil || !strings.Contains(err.Error(), "update it") {
		t.Errorf("tabs refused: %v", err)
	}
	s.set("POST /api/mux/tabs", hangUp)
	if err := start(); err == nil || !strings.Contains(err.Error(), "may have been made") {
		t.Errorf("tabs hang up: %v", err)
	}
	s.set("POST /api/mux/tabs", answer(http.StatusOK, `{"ok":true}`))
	if err := start(); err == nil || !strings.Contains(err.Error(), "unexpected answer from the server to the new tab") {
		t.Errorf("no tab id: %v", err)
	}
	// The new tab: w:1 with pane %2. A snapshot failing right after it.
	s.set("POST /api/mux/tabs", answer(http.StatusOK, `{"ok":true,"id":"w:1"}`))
	n := 0
	s.set("GET /api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		n++
		if n%2 == 0 {
			answer(http.StatusInternalServerError, `{"error":"internal error"}`)(w, r)
			return
		}
		jsonAnswer(oneAgent("idle"))(w, r)
	})
	if err := start(); err == nil || !strings.Contains(err.Error(), "internal error") {
		t.Errorf("second snapshot: %v", err)
	}
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	s.set("POST /api/mux/tabs", answer(http.StatusOK, `{"ok":true,"id":"w:9"}`))
	if err := start(); err == nil || !strings.Contains(err.Error(), "the new tab w:9 is not in the snapshot") {
		t.Errorf("tab missing: %v", err)
	}
	s.set("POST /api/mux/tabs", answer(http.StatusOK, `{"ok":true,"id":"w:1"}`))
	if err := start(); err == nil || !strings.Contains(err.Error(), "update it") {
		t.Errorf("start refused: %v", err)
	}
	s.set("POST /api/mux/panes/%2/agent/start", hangUp)
	if err := start(); err == nil || !strings.Contains(err.Error(), "may have been made") {
		t.Errorf("start hang up: %v", err)
	}
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusOK, `{"ok":true,"state":"starting"}`))
	if err := start(); err == nil || !strings.Contains(err.Error(), "update it") {
		t.Errorf("start state refused: %v", err)
	}
	// Starting, then ready; no prompt.
	polls := 0
	s.set("GET /api/mux/panes/%2/agent/start", func(w http.ResponseWriter, r *http.Request) {
		polls++
		state := startStarting
		if polls > 2 {
			state = startReady
		}
		jsonAnswer(map[string]string{"kind": "claude", "state": state})(w, r)
	})
	if err := start(); err != nil || polls != 3 || !strings.Contains(tc.stdout.String(), "Started claude in pane %2 (w, in -)") {
		t.Errorf("ready: %v after %d polls %s", err, polls, tc.stdout)
	}
	// The tab was made just now: newTab, so its shell gets no C-c.
	// With a prompt: it goes in the start's body. A server older than the
	// command answers without prompt: true (it started the agent without
	// it); one that took it does.
	if err := start("go 'now'"); err == nil || !strings.Contains(err.Error(), "older than this command: claude runs in pane %2 without the prompt") {
		t.Errorf("older server: %v", err)
	}
	if last := s.posts[len(s.posts)-1]; !strings.Contains(last, `/agent/start {"kind":"claude","newTab":true,"prompt":"go 'now'"}`) {
		t.Errorf("start body: %s", last)
	}
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusOK, `{"ok":true,"state":"starting","prompt":true}`))
	if err := start("go"); err != nil || !strings.Contains(tc.stdout.String(), "Started claude in pane %2 (w, in -) with the prompt") {
		t.Errorf("with the prompt: %v %s", err, tc.stdout)
	}
	for _, p := range s.posts {
		if strings.Contains(p, "/agent/message") {
			t.Errorf("the prompt was sent as a message: %v", s.posts)
		}
	}
}

// A start that never becomes final is given up at its deadline.
func TestFollowAgentStartTimeout(t *testing.T) {
	tc, s := scriptedCLI(t)
	every := agentsStartEvery
	agentsStartEvery = time.Millisecond
	t.Cleanup(func() { agentsStartEvery = every })
	s.set("GET /api/mux/panes/%2/agent/start", jsonAnswer(map[string]string{"state": startStarting}))
	done := make(chan string)
	go func() {
		st, _ := tc.followAgentStartWithin(scriptedPort, "%2", 50*time.Millisecond)
		done <- st
	}()
	select {
	case st := <-done:
		if st != startTimeout {
			t.Errorf("state %q", st)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("never gave up")
	}
	s.set("GET /api/mux/panes/%2/agent/start", answer(http.StatusNotFound, `{"error":"no agent was started in this pane","code":"no_start"}`))
	if _, err := tc.followAgentStartWithin(scriptedPort, "%2", time.Second); err == nil || !strings.Contains(err.Error(), "(no_start)") {
		t.Errorf("refused: %v", err)
	}
}

func TestSnapPaneAccessors(t *testing.T) {
	p := snapPane{tab: Tab{Name: "t"}, pane: Pane{ID: "%1", Name: "n"}}
	if p.label() != "n" || p.status() != "" || p.cwd() != "" {
		t.Errorf("%q %q %q", p.label(), p.status(), p.cwd())
	}
	if _, ok := findAgentPane(Snapshot{}, "%1"); ok {
		t.Error("found a pane in an empty snapshot")
	}
}

// startScript: workspace w with an agent in /src/w and a shell; a new tab
// w:1 opens with pane %2 in dir.
func startScript(t *testing.T, s *scripted, dir string) *[]string {
	t.Helper()
	before := oneAgent("idle")
	before.Groups[0].Tabs = before.Groups[0].Tabs[:1]
	before.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "claude", Cwd: "/src/w"}
	after := oneAgent("idle")
	after.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "claude", Cwd: "/src/w"}
	after.Groups[0].Tabs[1].Key = "@7"
	after.Groups[0].Tabs[1].Panes[0].Process = &ProcessInfo{Name: "bash", Cwd: dir}
	var mu sync.Mutex
	opened := false
	s.set("GET /api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		o := opened
		mu.Unlock()
		if o {
			jsonAnswer(after)(w, r)
		} else {
			jsonAnswer(before)(w, r)
		}
	})
	s.set("POST /api/mux/tabs", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		opened = true
		mu.Unlock()
		answer(http.StatusOK, `{"ok":true,"id":"w:1"}`)(w, r)
	})
	var closed []string
	s.set("DELETE /api/mux/tabs/w:1", func(w http.ResponseWriter, r *http.Request) {
		closed = append(closed, r.URL.RawQuery)
		answer(http.StatusOK, `{"ok":true}`)(w, r)
	})
	return &closed
}

// shortTabWait makes start's wait for a new tab's pane short.
func shortTabWait(t *testing.T) {
	t.Helper()
	wait, every := agentsTabPaneWait, agentsTabPaneEvery
	agentsTabPaneWait, agentsTabPaneEvery = 200*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { agentsTabPaneWait, agentsTabPaneEvery = wait, every })
}

// A new tmux window shows the tmux server's folder for a moment before its
// shell's: start waits for the workspace's folder instead of refusing at the
// first look.
func TestAgentsStartWaitsForNewTabFolder(t *testing.T) {
	every := agentsStartEvery
	agentsStartEvery = time.Millisecond
	t.Cleanup(func() { agentsStartEvery = every })
	shortTabWait(t)
	tc, s := scriptedCLI(t)
	closed := startScript(t, s, "/src/w")
	before := oneAgent("idle")
	before.Groups[0].Tabs = before.Groups[0].Tabs[:1]
	before.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "claude", Cwd: "/src/w"}
	early := oneAgent("idle")
	early.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "claude", Cwd: "/src/w"}
	early.Groups[0].Tabs[1].Key = "@7"
	early.Groups[0].Tabs[1].Panes[0].Process = &ProcessInfo{Name: "bash", Cwd: "/srv/tmux-server"}
	late := oneAgent("idle")
	late.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "claude", Cwd: "/src/w"}
	late.Groups[0].Tabs[1].Key = "@7"
	late.Groups[0].Tabs[1].Panes[0].Process = &ProcessInfo{Name: "bash", Cwd: "/src/w"}
	var mu sync.Mutex
	opened, reads := false, 0
	s.set("GET /api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case !opened:
			jsonAnswer(before)(w, r)
		case reads < 3:
			reads++
			jsonAnswer(early)(w, r)
		default:
			jsonAnswer(late)(w, r)
		}
	})
	s.set("POST /api/mux/tabs", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		opened = true
		mu.Unlock()
		answer(http.StatusOK, `{"ok":true,"id":"w:1"}`)(w, r)
	})
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusOK, `{"ok":true}`))
	s.set("GET /api/mux/panes/%2/agent/start", jsonAnswer(map[string]string{"state": startBlocked}))
	err := tc.dispatch("agents", []string{"start", "--workspace", "w", "--kind", "claude"})
	if exitCode(err) != agentsExitDialog || strings.Contains(fmt.Sprint(err), "opens in") || len(*closed) != 0 {
		t.Fatalf("start: %v %s, closed %v", err, tc.stdout, *closed)
	}
	if !slices.ContainsFunc(s.posts, func(p string) bool { return strings.Contains(p, "/agent/start") }) {
		t.Errorf("not started: %v", s.posts)
	}
}

func TestAgentsStartChecks(t *testing.T) {
	every := agentsStartEvery
	agentsStartEvery = time.Millisecond
	t.Cleanup(func() { agentsStartEvery = every })
	shortTabWait(t)
	tc, s := scriptedCLI(t)
	start := func(args ...string) error {
		tc.stdout.Reset()
		return tc.dispatch("agents", append([]string{"start", "--workspace", "w"}, args...))
	}
	// The new tab opens elsewhere than the workspace's panes: closed, nothing started.
	closed := startScript(t, s, "/home/u")
	if err := start("--kind", "claude"); err == nil || !strings.Contains(err.Error(), "opens in /home/u, not in /src/w") || len(*closed) != 1 || (*closed)[0] != "key=%407" {
		t.Errorf("other dir: %v, closed %v", err, *closed)
	}
	for _, p := range s.posts {
		if strings.Contains(p, "/agent/start") {
			t.Errorf("started anyway: %v", s.posts)
		}
	}
	// In the workspace's dir: a refused start closes the tab.
	closed = startScript(t, s, "/src/w")
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusConflict, `{"error":"the pane is running something other than its shell","code":"pane_busy"}`))
	if err := start("--kind", "claude"); err == nil || !strings.Contains(err.Error(), "(pane_busy)") || len(*closed) != 1 {
		t.Errorf("refused: %v, closed %v", err, *closed)
	}
	// start_unknown is followed: blocked on a dialog, the tab stays.
	closed = startScript(t, s, "/src/w")
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusGatewayTimeout, `{"error":"the start did not answer in time","code":"start_unknown"}`))
	s.set("GET /api/mux/panes/%2/agent/start", jsonAnswer(map[string]string{"state": startBlocked}))
	if err := start("--kind", "claude"); exitCode(err) != agentsExitDialog || !strings.Contains(tc.stdout.String(), "in /src/w); it waits on a dialog") || len(*closed) != 0 {
		t.Errorf("blocked: %v %s, closed %v", err, tc.stdout, *closed)
	}
	// Its command ended: the tab is closed.
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusOK, `{"ok":true}`))
	s.set("GET /api/mux/panes/%2/agent/start", jsonAnswer(map[string]string{"state": startExited}))
	if err := start("--kind", "claude"); err == nil || !strings.Contains(err.Error(), "is it installed?") || len(*closed) != 1 {
		t.Errorf("exited: %v, closed %v", err, *closed)
	}
	// Timed out: the tab stays, the agent may still come.
	s.set("GET /api/mux/panes/%2/agent/start", jsonAnswer(map[string]string{"state": startTimeout}))
	if err := start("--kind", "claude"); err == nil || !strings.Contains(err.Error(), "(timeout)") || len(*closed) != 1 {
		t.Errorf("timeout: %v, closed %v", err, *closed)
	}
}

func TestAgentsWaitToleratesHiccups(t *testing.T) {
	shortWait(t)
	tc, s := scriptedCLI(t)
	var mu sync.Mutex
	n := 0
	s.set("GET /api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		k := n
		mu.Unlock()
		switch {
		case k == 1:
			jsonAnswer(oneAgent("working"))(w, r)
		case k <= 4:
			answer(http.StatusInternalServerError, `{"error":"internal error"}`)(w, r)
		default:
			jsonAnswer(oneAgent("done"))(w, r)
		}
	})
	// The turn's end is recorded once a snapshot read shows it.
	s.set("GET /api/mux/activity", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		k := n
		mu.Unlock()
		if k <= 4 {
			activityOf(1)(w, r)
			return
		}
		activityOf(2, activityEvent{Seq: 2, Key: "%1", PaneID: "%1", From: "working", To: "done"})(w, r)
	})
	if err := tc.dispatch("agents", []string{"wait", "%1"}); err != nil || !strings.Contains(tc.stdout.String(), "is done") {
		t.Errorf("hiccups: %v %s", err, tc.stdout)
	}
}

func TestAgentsStopScripted(t *testing.T) {
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("working")))
	for _, args := range [][]string{{"stop", "%1"}, {"stop", "--cursor", "c1"}, {"stop", "%1", "%2", "--cursor", "c1"}} {
		if err := tc.dispatch("agents", args); exitCode(err) != 2 {
			t.Errorf("%v: %v", args, err)
		}
	}
	if err := tc.dispatch("agents", []string{"stop", "%2", "--cursor", "c1"}); err == nil || !strings.Contains(err.Error(), "runs no agent") {
		t.Errorf("shell pane: %v", err)
	}
	every, wait := agentsStopEvery, agentsStopWait
	agentsStopEvery, agentsStopWait = 10*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { agentsStopEvery, agentsStopWait = every, wait })
	s.set("POST /api/mux/panes/%1/agent/interrupt", func(w http.ResponseWriter, r *http.Request) {
		// The turn ends as the key arrives.
		s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
		w.WriteHeader(http.StatusNoContent)
	})
	if err := tc.dispatch("agents", []string{"stop", "api", "--cursor", "c1"}); err != nil {
		t.Fatal(err)
	}
	if len(s.posts) != 1 || s.posts[0] != `/api/mux/panes/%1/agent/interrupt {"cursor":"c1"}` {
		t.Errorf("posts %v", s.posts)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "Stopped the turn of w/api (%1)\n") || !strings.Contains(out, "input_has_draft") {
		t.Errorf("out: %s", out)
	}
	// Still working once Esc went: said so, with its own exit status; only
	// background work left: stopped, and said what still runs.
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("working")))
	s.set("POST /api/mux/panes/%1/agent/interrupt", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	s.set("GET /api/mux/panes/%1/agent/prompt", jsonAnswer(promptResponse{Activity: &AgentActivity{Label: "Pondering"}}))
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"stop", "%1", "--cursor", "c1"}); exitCode(err) != agentsExitStillWorking ||
		!strings.Contains(tc.stdout.String(), "Esc was sent, but w/api (%1) still works; look at it: termote agents read %1") {
		t.Errorf("still working: exit %d: %s", exitCode(err), tc.stdout)
	}
	s.set("GET /api/mux/panes/%1/agent/prompt", jsonAnswer(promptResponse{Activity: &AgentActivity{Label: "Waiting", Background: "1 background agent"}}))
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"stop", "%1", "--cursor", "c1"}); err != nil ||
		!strings.Contains(tc.stdout.String(), "Stopped the turn of w/api (%1); it still waits for background work (1 background agent)") {
		t.Errorf("background left: %v: %s", err, tc.stdout)
	}
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("working")))
	for code, hint := range map[string]string{"agent_not_working": "nothing to stop", "agent_blocked": "agents answer", "interrupt_pending": "just stopped",
		"session_changed": "termote agents list"} {
		s.posts = nil
		s.set("POST /api/mux/panes/%1/agent/interrupt", answer(http.StatusConflict, `{"error":"no","code":"`+code+`"}`))
		if err := tc.dispatch("agents", []string{"stop", "%1", "--cursor", "c1"}); err == nil || !strings.Contains(err.Error(), "("+code+")") || !strings.Contains(err.Error(), hint) {
			t.Errorf("%s: %v", code, err)
		}
		// Never sent again, a changed session least of all.
		if len(s.posts) != 1 {
			t.Errorf("%s: %d posts", code, len(s.posts))
		}
	}
	s.set("POST /api/mux/panes/%1/agent/interrupt", hangUp)
	if err := tc.dispatch("agents", []string{"stop", "%1", "--cursor", "c1"}); err == nil || !strings.Contains(err.Error(), "may have been made") {
		t.Errorf("hang up: %v", err)
	}
}

func TestAgentsAnswerTooLarge(t *testing.T) {
	tc, s := scriptedCLI(t)
	max := agentsReadMax
	t.Cleanup(func() { agentsReadMax = max })
	agentsReadMax = 64
	s.set("GET /api/mux/snapshot", answer(http.StatusOK, strings.Repeat(" ", 100)+"{}"))
	if err := tc.dispatch("agents", []string{"list"}); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("too large: %v", err)
	}
}

// A shell pane beside an agent in its tab does not make the tab's name
// ambiguous.
func TestResolvePrefersAgents(t *testing.T) {
	s := Snapshot{Groups: []Group{{ID: "w", Name: "w", Tabs: []Tab{{ID: "w:0", Name: "api", Panes: []Pane{
		{ID: "%1", Agent: &AgentInfo{Name: "claude"}}, {ID: "%2"}}}}}}}
	if p, err := resolvePane(s, "api"); err != nil || p.pane.ID != "%1" {
		t.Errorf("api: %v %v", p.pane.ID, err)
	}
	s.Groups[0].Tabs[0].Panes[0].Agent = nil
	if _, err := resolvePane(s, "api"); err == nil || !strings.Contains(err.Error(), "2 panes") {
		t.Errorf("no agent: %v", err)
	}
}

// --mode: a mode the kind lacks or one that loosens is refused before a tab
// is made; a server without the modes is refused; the body names the mode,
// and an answer that does not is reported.
func TestAgentsStartMode(t *testing.T) {
	every := agentsStartEvery
	agentsStartEvery = 5 * time.Millisecond
	t.Cleanup(func() { agentsStartEvery = every })
	tc, s := scriptedCLI(t)
	start := func(kind string, args ...string) error {
		tc.stdout.Reset()
		return tc.dispatch("agents", append([]string{"start", "--workspace", "w", "--kind", kind}, args...))
	}
	if err := start("claude", "--mode", "bypass"); err == nil || !strings.Contains(err.Error(), "only the user picks a mode that loosens") {
		t.Errorf("bypass: %v", err)
	}
	if err := start("codex", "--mode", "workspace-write"); err == nil || !strings.Contains(err.Error(), "only the user picks") {
		t.Errorf("workspace-write: %v", err)
	}
	if err := start("codex", "--mode", "plan"); err == nil || !strings.Contains(err.Error(), "--mode for codex is one of: default, read-only") {
		t.Errorf("codex plan: %v", err)
	}
	if len(s.posts) != 0 {
		t.Errorf("posts %v", s.posts)
	}
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	if err := start("claude", "--mode", "plan"); err == nil || !strings.Contains(err.Error(), "cannot start an agent in a mode") {
		t.Errorf("no modes: %v", err)
	}
	snap := oneAgent("idle")
	snap.Caps.AgentStartModes = true
	s.set("GET /api/mux/snapshot", jsonAnswer(snap))
	s.set("POST /api/mux/tabs", answer(http.StatusOK, `{"ok":true,"id":"w:1"}`))
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusOK, `{"ok":true,"state":"starting"}`))
	s.set("GET /api/mux/panes/%2/agent/start", jsonAnswer(map[string]string{"kind": "claude", "state": startReady}))
	if err := start("claude", "--mode", "plan"); err == nil || !strings.Contains(err.Error(), "did not start claude in pane %2 in plan mode") {
		t.Errorf("older server: %v", err)
	}
	if last := s.posts[len(s.posts)-1]; !strings.Contains(last, `/agent/start {"kind":"claude","mode":"plan","newTab":true}`) {
		t.Errorf("start body: %s", last)
	}
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusOK, `{"ok":true,"state":"starting","mode":"plan"}`))
	if err := start("claude", "--mode", "plan"); err != nil {
		t.Errorf("plan: %v", err)
	}
	if err := start("claude"); err != nil {
		t.Errorf("default: %v", err)
	}
	// The job's own post comes after the start's
	lastStart := func() string {
		for _, p := range slices.Backward(s.posts) {
			if strings.Contains(p, "/agent/start ") {
				return p
			}
		}
		return ""
	}
	if last := lastStart(); last == "" || strings.Contains(last, `"mode"`) {
		t.Errorf("body without --mode: %q", last)
	}
	// --mode default is sent: left out, the server takes the user's setting
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusOK, `{"ok":true,"state":"starting","mode":"default"}`))
	if err := start("claude", "--mode", "default"); err != nil {
		t.Errorf("explicit default: %v", err)
	}
	if last := lastStart(); !strings.Contains(last, `"mode":"default"`) {
		t.Errorf("explicit default body: %s", last)
	}
	// The setting's mode is named when it loosens
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusOK, `{"ok":true,"state":"starting","mode":"auto"}`))
	if err := start("claude"); err != nil || !strings.Contains(tc.stdout.String(), "Started claude in auto mode in pane %2") {
		t.Errorf("auto from the setting: %v %q", err, tc.stdout.String())
	}
	// A start the server could not confirm says no mode: its state does
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusBadGateway, `{"error":"x","code":"start_unknown"}`))
	s.set("GET /api/mux/panes/%2/agent/start", jsonAnswer(map[string]string{"kind": "claude", "state": startReady, "mode": "auto"}))
	if err := start("claude"); err != nil || !strings.Contains(tc.stdout.String(), "Started claude in auto mode in pane %2") {
		t.Errorf("auto after start_unknown: %v %q", err, tc.stdout.String())
	}
	s.set("GET /api/mux/panes/%2/agent/start", jsonAnswer(map[string]string{"kind": "claude", "state": startReady}))
	// Another start under way is not followed as this mode's; in the
	// default mode it still is
	s.set("POST /api/mux/panes/%2/agent/start", answer(http.StatusConflict, `{"error":"x","code":"starting"}`))
	if err := start("claude", "--mode", "plan"); err == nil || !strings.Contains(err.Error(), "not in plan mode as asked") {
		t.Errorf("another start: %v", err)
	}
	if err := start("claude"); err != nil {
		t.Errorf("another start, default: %v", err)
	}
}
