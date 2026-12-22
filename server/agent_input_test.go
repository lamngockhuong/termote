package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// boxScreen draws Claude Code's input box holding draft.
func boxScreen(draft string) string {
	rule := strings.Repeat("─", 40)
	return "● Earlier answer.\n\n" + rule + "\n❯ " + draft + "\n" + rule + "\n  sonnet · main\n  ⏸ manual mode on\n"
}

// shellScreen is Claude Code's screen once its turn ended while a shell it
// started still runs in the background.
func shellScreen() string {
	rule := strings.Repeat("─", 40)
	return "● Started the tests in the background.\n\n✻ Cogitated for 5m 36s · done 12:26 AM · 1 shell still running\n\n" +
		rule + "\n❯ \n" + rule + "\n  sonnet · main\n"
}

// footerShellScreen is the same once the line that ends the turn is off the
// screen (Claude Code 2.1.330, its transcript scrolled up): only the mode row
// under the input box still names the shell.
func footerShellScreen() string {
	rule := strings.Repeat("─", 40)
	return "● Started the tests in the background.\n\n" +
		rule + "\n❯ \n" + rule + "\n  sonnet · main\n  ⏵⏵ auto mode on · 1 shell\n"
}

func fixtureScreen(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/claude/screens/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fakeWriter is a backend whose screen follows a script: Paste and keys
// call the hooks, which set the next screen.
type fakeWriter struct {
	fakeMux
	mu       sync.Mutex
	session  AgentSession
	found    bool
	sessions []AgentSession // successive AgentSessionNow answers; the last repeats
	screen   string
	screens  []string // captured first, one each, before screen
	pasted   []string
	keys     [][]string
	keyErr   error
	pasteErr error
	nowErr   error
	onPaste  func(f *fakeWriter, text string)
	onKeys   func(f *fakeWriter, keys []string)
	// starting: the agent starting in the pane, reported while no session
	// is found (startingAgentLocator)
	starting *AgentSession
}

func (f *fakeWriter) StartingAgent(context.Context, string) (AgentSession, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.starting == nil || f.found {
		return AgentSession{}, false, nil
	}
	return *f.starting, true, nil
}

func (f *fakeWriter) StartingAgentNow(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return f.StartingAgent(ctx, paneID)
}

func (f *fakeWriter) AgentSession(context.Context, string) (AgentSession, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.session, f.found, nil
}

func (f *fakeWriter) AgentSessionNow(context.Context, string) (AgentSession, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.nowErr != nil {
		return AgentSession{}, false, f.nowErr
	}
	if len(f.sessions) > 0 {
		s := f.sessions[0]
		if len(f.sessions) > 1 {
			f.sessions = f.sessions[1:]
		}
		return s, true, nil
	}
	return f.session, f.found, nil
}

// Snapshot is fakeMux's under the writer's lock: the asks deliverer reads
// the panes beside a route.
func (f *fakeWriter) Snapshot(ctx context.Context) (Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fakeMux.Snapshot(ctx)
}

func (f *fakeWriter) Capture(context.Context, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.screens) > 0 {
		s := f.screens[0]
		f.screens = f.screens[1:]
		return s, nil
	}
	return f.screen, nil
}

func (f *fakeWriter) Paste(_ context.Context, _ string, text string) error {
	f.mu.Lock()
	f.pasted = append(f.pasted, text)
	hook, err := f.onPaste, f.pasteErr
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if hook != nil {
		hook(f, text)
	}
	return nil
}

func (f *fakeWriter) SendKeySequence(_ context.Context, _ string, keys []string) error {
	// Every backend refuses a key outside agentKeys; so does the fake, so a
	// route sending a new key fails here first.
	if !validAgentKeys(keys) {
		return inputError("invalid keys")
	}
	f.mu.Lock()
	f.keys = append(f.keys, keys)
	hook, err := f.onKeys, f.keyErr
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if hook != nil {
		hook(f, keys)
	}
	return nil
}

func (f *fakeWriter) setScreen(s string) {
	f.mu.Lock()
	f.screen = s
	f.mu.Unlock()
}

// typing makes the box show what was pasted, and Enter submit it.
func typing(f *fakeWriter) {
	f.onPaste = func(f *fakeWriter, text string) { f.setScreen(boxScreen(strings.ReplaceAll(text, "\n", " "))) }
	f.onKeys = func(f *fakeWriter, keys []string) {
		if keys[0] == "Enter" {
			f.setScreen(boxScreen(""))
		}
	}
}

var labSession = AgentSession{Agent: "claude", ID: testSessionID, Status: "idle", Target: "%3", PID: 42, ProcStart: "7"}

func newFakeWriter() *fakeWriter {
	f := &fakeWriter{session: labSession, found: true, screen: boxScreen("")}
	typing(f)
	return f
}

func shortConfirm(t *testing.T) {
	orig, origPoll := agentConfirmWait, agentPollEvery
	agentConfirmWait, agentPollEvery = 150*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { agentConfirmWait, agentPollEvery = orig, origPoll })
}

func postJSON(t *testing.T, h http.Handler, path string, body any) (int, map[string]any) {
	t.Helper()
	var b []byte
	if s, ok := body.(string); ok {
		b = []byte(s)
	} else {
		b, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func agentMux(m Mux) *http.ServeMux {
	mux := http.NewServeMux()
	registerMuxRoutes(mux, m, newStreamTokenStore(), nil, nil)
	return mux
}

func cursorFor(session string) string {
	return encodeCursor(agentCursor{Session: session, Offset: 0})
}

func TestMessageSendsVerbatimAndSubmits(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	text := "line one $HOME `x` \"q\";\n- second\ntiếng Việt\x1b[201~\u0085\x07\r\nend\t."
	code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": text, "cursor": cursorFor(testSessionID)})
	if code != http.StatusNoContent {
		t.Fatalf("POST = %d %v", code, body)
	}
	want := "line one $HOME `x` \"q\";\n- second\ntiếng Việt[201~\nend\t."
	if len(f.pasted) != 1 || f.pasted[0] != want {
		t.Errorf("pasted %q, want %q", f.pasted, want)
	}
	if len(f.keys) != 1 || f.keys[0][0] != "Enter" {
		t.Errorf("keys = %v", f.keys)
	}
}

// A message sent while the agent redraws (the screen cleared after an
// answer, the box not back yet) goes once the empty box shows.
// A request waits for a pane's lock at most the time it is given, and only
// while its client is there; a free lock is taken however short that is.
func TestLockWithin(t *testing.T) {
	in := newAgentInput()
	unlock, err := in.lockWithin(context.Background(), "%3", 0)
	if err != nil {
		t.Fatalf("free lock: %v", err)
	}
	if _, err := in.lockWithin(context.Background(), "%3", 20*time.Millisecond); err != errInputBusy {
		t.Errorf("held lock = %v, want input_busy", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := in.lockWithin(ctx, "%3", time.Minute); err != errInputBusy {
		t.Errorf("client gone = %v, want input_busy", err)
	}
	// Released while another waits: that one takes it.
	got := make(chan error, 1)
	go func() {
		u, err := in.lockWithin(context.Background(), "%3", time.Second)
		if err == nil {
			u()
		}
		got <- err
	}()
	time.Sleep(20 * time.Millisecond)
	unlock()
	if err := <-got; err != nil {
		t.Errorf("after release = %v", err)
	}
	if u, err := in.lockWithin(context.Background(), "%3", 0); err != nil {
		t.Errorf("released lock = %v", err)
	} else {
		u()
	}
}

// A message, an answer or a start to a pane whose lock stays taken past what
// agentRequestMost leaves them is refused input_busy, with nothing typed:
// over a machine its hub would otherwise give up while the machine still
// typed it.
func TestWritesRefusedWhilePaneBusy(t *testing.T) {
	old := agentRequestMost
	agentRequestMost = 0
	t.Cleanup(func() { agentRequestMost = old })
	f := newFakeWriter()
	a := newAgentAPI(f)
	mux := http.NewServeMux()
	a.registerInputRoutes(mux)
	unlock := a.input.lock(labSession.Target)
	defer unlock()
	code, body := postJSON(t, mux, "/api/mux/panes/0/agent/message", map[string]string{"text": "hi", "cursor": cursorFor(testSessionID)})
	if code != http.StatusConflict || body["code"] != "input_busy" || len(f.pasted) != 0 || len(f.keys) != 0 {
		t.Errorf("message = %d %v, pasted %v keys %v", code, body, f.pasted, f.keys)
	}
	code, body = postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": "p", "choice": 1})
	if code != http.StatusConflict || body["code"] != "input_busy" || len(f.keys) != 0 {
		t.Errorf("answer = %d %v, keys %v", code, body, f.keys)
	}
	code, body = postJSON(t, mux, "/api/mux/panes/0/agent/submit-draft", map[string]string{"cursor": cursorFor(testSessionID), "draft": "x"})
	if code != http.StatusConflict || body["code"] != "input_busy" || len(f.keys) != 0 {
		t.Errorf("submit-draft = %d %v, keys %v", code, body, f.keys)
	}
}

func TestMessageWaitsForRedraw(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	f.screens = []string{"", ""}
	code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hello", "cursor": cursorFor(testSessionID)})
	if code != http.StatusNoContent {
		t.Fatalf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 1 || f.pasted[0] != "hello" || len(f.keys) != 1 {
		t.Errorf("pasted %q keys %v", f.pasted, f.keys)
	}
}

// A message sent while the agent works goes into its queue: pasted and
// submitted as when it is idle, answered 202 so the client says so.
func TestMessageQueuedWhileWorking(t *testing.T) {
	shortConfirm(t)
	working := labSession
	working.Status = "working"
	tests := []struct {
		name   string
		setup  func(f *fakeWriter)
		status int
	}{
		{"working from the start", func(f *fakeWriter) {
			f.session = working
			f.screen = fixtureScreen(t, "2.1.310-working")
		}, http.StatusAccepted},
		{"a message already queued", func(f *fakeWriter) {
			f.session = working
			f.screen = fixtureScreen(t, "2.1.310-working-queued")
		}, http.StatusAccepted},
		{"starts working before paste", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, working} }, http.StatusAccepted},
		{"starts working before enter", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, labSession, working} }, http.StatusAccepted},
		// Done before Enter: read now, not queued
		{"done before enter", func(f *fakeWriter) { f.sessions = []AgentSession{working, working, labSession} }, http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeWriter()
			tt.setup(f)
			code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hello", "cursor": cursorFor(testSessionID)})
			if code != tt.status {
				t.Fatalf("POST = %d %v, want %d", code, body, tt.status)
			}
			if len(f.pasted) != 1 || f.pasted[0] != "hello" || len(f.keys) != 1 || f.keys[0][0] != "Enter" {
				t.Errorf("pasted %q keys %v", f.pasted, f.keys)
			}
		})
	}
	// A draft the user typed in the box while it works is theirs.
	f := newFakeWriter()
	f.session = working
	f.screen = fixtureScreen(t, "2.1.310-working-draft")
	code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hello", "cursor": cursorFor(testSessionID)})
	if code != http.StatusConflict || body["code"] != "input_has_draft" || len(f.pasted) != 0 {
		t.Errorf("draft: POST = %d %v pasted %q", code, body, f.pasted)
	}
}

// A failed image paste to a working agent: an empty box gets the real
// reason, and a box holding the paste is left as is (C-c would interrupt
// the agent) as partial_paste.
func TestMessageImageFailureWhileWorking(t *testing.T) {
	working := labSession
	working.Status = "working"
	type paster = func(*fakeWriter, string)
	for name, tt := range map[string]struct {
		onPaste func(agent paster) paster // from the agent's own
		code    string
	}{
		"box empty": {func(paster) paster { return func(*fakeWriter, string) {} }, "paste_not_confirmed"},
		// The first image shows, the second never does
		"box holds some": {func(agent paster) paster {
			return func(f *fakeWriter, text string) {
				if len(f.pasted) == 1 {
					agent(f, text)
				}
			}
		}, "partial_paste"},
	} {
		t.Run(name, func(t *testing.T) {
			shortImageWait(t)
			f := newFakeWriter()
			imageAgent(f, 0)
			f.session = working
			f.onPaste = tt.onPaste(f.onPaste)
			mux, ids, _ := imageMux(t, f, 2)
			code, body := postMessage(t, mux, "hello", ids)
			if code != http.StatusConflict || body["code"] != tt.code {
				t.Errorf("POST = %d %v, want 409 %s", code, body, tt.code)
			}
			if len(f.keys) != 0 {
				t.Errorf("keys = %v", f.keys)
			}
		})
	}
}

func TestMessageImagesQueuedWhileWorking(t *testing.T) {
	shortImageWait(t)
	working := labSession
	working.Status = "working"
	f := newFakeWriter()
	imageAgent(f, 0)
	f.session = working
	mux, ids, paths := imageMux(t, f, 1)
	code, body := postMessage(t, mux, "hello", ids)
	if code != http.StatusAccepted {
		t.Fatalf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 2 || f.pasted[0] != paths[0] || f.pasted[1] != " hello" || len(f.keys) != 1 || f.keys[0][0] != "Enter" {
		t.Errorf("pasted %q keys %v", f.pasted, f.keys)
	}
}

// What a redraw settles into is checked as before, and the session is read
// again after the wait: nothing is pasted unless the same agent still takes
// a message.
func TestMessageRedrawRefusals(t *testing.T) {
	shortConfirm(t)
	blocked := labSession
	blocked.Status = "blocked"
	moved := labSession
	moved.Target = "%9"
	dialog := fixtureScreen(t, "2.1.286-permission-bash")
	tests := []struct {
		name     string
		settled  string
		sessions []AgentSession
		code     string
		msg      string
	}{
		{"settles into a dialog", dialog, nil, "agent_blocked", "the agent waits for an answer to a dialog"},
		{"pane changed during the redraw", boxScreen(""), []AgentSession{labSession, moved}, "session_changed", "the pane runs another session now"},
		{"agent asks something during the redraw", boxScreen(""), []AgentSession{labSession, blocked}, "agent_blocked", "the agent waits for an answer to a dialog"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeWriter()
			f.screens = []string{"", ""}
			f.screen = tt.settled
			f.sessions = tt.sessions
			code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hello", "cursor": cursorFor(testSessionID)})
			if code != http.StatusConflict || body["code"] != tt.code || body["error"] != tt.msg {
				t.Errorf("POST = %d %v, want 409 %s %q", code, body, tt.code, tt.msg)
			}
			if len(f.pasted) != 0 || len(f.keys) != 0 {
				t.Errorf("pasted=%v keys=%v", f.pasted, f.keys)
			}
		})
	}
}

func TestMessageRefusals(t *testing.T) {
	shortConfirm(t)
	blocked := labSession
	blocked.Status = "blocked"
	moved := labSession
	moved.Target = "%9"
	tests := []struct {
		name   string
		setup  func(f *fakeWriter)
		cursor string
		status int
		code   string
		pasted bool
		enter  bool
	}{
		{"session changed", nil, cursorFor("99999999-2222-4333-8444-555555555555"), 409, "session_changed", false, false},
		{"cursor from before a restart", nil, "forged.cursor", 409, "session_changed", false, false},
		{"agent gone", func(f *fakeWriter) { f.found = false }, "", 409, "target_changed", false, false},
		{"waiting on a dialog", func(f *fakeWriter) { f.session = blocked }, "", 409, "agent_blocked", false, false},
		{"draft in the box", func(f *fakeWriter) { f.screen = boxScreen("half typed") }, "", 409, "input_has_draft", false, false},
		{"dialog open", func(f *fakeWriter) { f.screen = fixtureScreen(t, "2.1.286-permission-bash") }, "", 409, "agent_blocked", false, false},
		{"unknown screen", func(f *fakeWriter) { f.screen = "$ ls\nfile\n$ " }, "", 409, "input_not_ready", false, false},
		{"paste never shows", func(f *fakeWriter) { f.onPaste = nil }, "", 409, "paste_not_confirmed", true, false},
		// Read again right before the paste: an agent that exited since the
		// screen check leaves a shell, which runs each line of the text.
		{"pane changed before paste", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, moved} }, "", 409, "session_changed", false, false},
		{"agent asks something before paste", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, blocked} }, "", 409, "input_not_ready", false, false},
		{"pane changed before enter", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, labSession, moved} }, "", 502, "delivered_not_submitted", true, false},
		{"agent asks something before enter", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, labSession, blocked} }, "", 502, "delivered_not_submitted", true, false},
		{"copy mode", func(f *fakeWriter) { f.session.InMode = true }, "", 409, "input_not_ready", false, false},
		{"pane gone", func(f *fakeWriter) { f.nowErr = inputError("unknown pane") }, "", 409, "target_changed", false, false},
		{"enter fails", func(f *fakeWriter) { f.keyErr = errors.New("tmux gone") }, "", 502, "delivered_not_submitted", true, true},
		{"enter does not submit", func(f *fakeWriter) { f.onKeys = nil }, "", 502, "delivered_not_submitted", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeWriter()
			if tt.setup != nil {
				tt.setup(f)
			}
			cursor := tt.cursor
			if cursor == "" {
				cursor = cursorFor(testSessionID)
			}
			code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hello", "cursor": cursor})
			if code != tt.status || body["code"] != tt.code {
				t.Errorf("POST = %d %v, want %d %s", code, body, tt.status, tt.code)
			}
			if (len(f.pasted) > 0) != tt.pasted || (len(f.keys) > 0) != tt.enter {
				t.Errorf("pasted=%v keys=%v", f.pasted, f.keys)
			}
		})
	}
}

// Under a light theme Claude Code 2.1.355 draws its suggestion and a fresh
// session's example in grey, not faint: a message goes over either, as over
// an empty box, while text the user typed (the default colour) stays a draft.
func TestMessageOverLightThemeSuggestion(t *testing.T) {
	shortConfirm(t)
	for _, tt := range []struct {
		screen string
		status int
		code   string
	}{
		{"2.1.355-idle-suggestion-light", http.StatusNoContent, ""},
		{"2.1.355-idle-fresh-light", http.StatusNoContent, ""},
		{"2.1.355-idle-fresh-light-ansi", http.StatusNoContent, ""},
		{"2.1.355-draft-light", http.StatusConflict, "input_has_draft"},
	} {
		t.Run(tt.screen, func(t *testing.T) {
			f := newFakeWriter()
			f.screen = fixtureScreen(t, tt.screen)
			code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hello", "cursor": cursorFor(testSessionID)})
			if code != tt.status || (tt.code != "" && body["code"] != tt.code) {
				t.Fatalf("POST = %d %v, want %d %s", code, body, tt.status, tt.code)
			}
			if sent := len(f.pasted) == 1 && f.pasted[0] == "hello"; sent != (tt.code == "") {
				t.Errorf("pasted %q", f.pasted)
			}
		})
	}
}

// A command that quits the agent (/exit) leaves its last frame on the screen,
// the box still showing the command, until the shell draws its prompt: the
// agent gone from the pane after Enter is the message taken, not a refusal.
func TestMessageThatQuitsTheAgent(t *testing.T) {
	shortConfirm(t)
	for name, quit := range map[string]func(f *fakeWriter){
		"agent gone":         func(f *fakeWriter) { f.found = false },
		"pane gone":          func(f *fakeWriter) { f.nowErr = inputError("unknown pane") },
		"another agent runs": func(f *fakeWriter) { f.session.PID++ },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeWriter()
			// Enter leaves the screen as it was: the box still shows /exit
			f.onKeys = func(f *fakeWriter, _ []string) { quit(f) }
			code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "/exit", "cursor": cursorFor(testSessionID)})
			if code != http.StatusNoContent {
				t.Errorf("POST = %d %v, want 204", code, body)
			}
			if len(f.keys) != 1 {
				t.Errorf("keys=%v, want one Enter", f.keys)
			}
		})
	}
}

// A request that ends while the agent still runs proves nothing.
func TestAgentLeftEndsWithTheRequest(t *testing.T) {
	f := newFakeWriter()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if agentLeft(ctx, f, "0", f.session) {
		t.Error("agentLeft = true for an agent still in the pane")
	}
}

func TestMessageBadRequests(t *testing.T) {
	f := newFakeWriter()
	mux := agentMux(f)
	cur := cursorFor(testSessionID)
	big := strings.Repeat("tiếng việt ", 1900) // ~ 20 KB
	for name, tc := range map[string]struct {
		body   any
		status int
	}{
		"text over 16 KB":    {map[string]string{"text": big, "cursor": cur}, 413},
		"body over 64 KB":    {map[string]string{"text": strings.Repeat("x", 70*1024), "cursor": cur}, 413},
		"only control chars": {map[string]string{"text": "\x07\x1b ", "cursor": cur}, 400},
		"no cursor":          {map[string]string{"text": "hi"}, 400},
		"not json":           {"{", 400},
	} {
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/message", tc.body); code != tc.status {
			t.Errorf("%s: %d %v, want %d", name, code, body, tc.status)
		}
	}
	if len(f.pasted) != 0 {
		t.Errorf("pasted %v", f.pasted)
	}
	if _, body := postJSON(t, mux, "/api/mux/panes/0/agent/message", map[string]string{"text": big, "cursor": cur}); body["limit"] != float64(agentMaxText) || body["code"] != "text_too_long" {
		t.Errorf("413 body = %v", body)
	}
	// 16 KB exactly is accepted.
	shortConfirm(t)
	if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/message", map[string]string{"text": strings.Repeat("a", agentMaxText), "cursor": cur}); code != http.StatusNoContent {
		t.Errorf("16 KB = %d %v", code, body)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mux/panes/0/agent/message", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET message = %d", rec.Code)
	}
}

func TestAgentWriteRoutesNeedAWriter(t *testing.T) {
	mux := agentMux(&fakeLocator{s: labSession, found: true})
	for _, path := range []string{"message", "answer", "submit-draft"} {
		if code, _ := postJSON(t, mux, "/api/mux/panes/0/agent/"+path, map[string]string{}); code != http.StatusNotFound {
			t.Errorf("%s = %d", path, code)
		}
	}
	if code, _ := getJSON(t, mux, "/api/mux/panes/0/agent/prompt"); code != http.StatusNotFound {
		t.Errorf("prompt = %d", code)
	}
}

func getPrompt(t *testing.T, mux http.Handler, pane string) map[string]any {
	t.Helper()
	code, body := getJSON(t, mux, "/api/mux/panes/"+pane+"/agent/prompt")
	if code != http.StatusOK {
		t.Fatalf("GET prompt = %d %v", code, body)
	}
	p, _ := body["prompt"].(map[string]any)
	return p
}

func TestPromptRoute(t *testing.T) {
	f := newFakeWriter()
	f.screen = fixtureScreen(t, "2.1.286-permission-bash")
	mux := agentMux(f)
	p := getPrompt(t, mux, "0")
	if p == nil || p["kind"] != "permission" || p["promptId"] != nil {
		t.Fatalf("prompt while the session file says idle = %v, want no id", p)
	}
	f.mu.Lock()
	f.session.Status = "blocked"
	f.mu.Unlock()
	time.Sleep(agentCacheTTL)
	p = getPrompt(t, mux, "0")
	if p == nil || p["promptId"] == nil || len(p["options"].([]any)) != 3 {
		t.Fatalf("prompt = %v", p)
	}
	// Every poll of the same dialog gets the same id.
	time.Sleep(agentCacheTTL)
	if again := getPrompt(t, mux, "0"); again["promptId"] != p["promptId"] {
		t.Errorf("id changed: %v → %v", p["promptId"], again["promptId"])
	}
	f.setScreen(fixtureScreen(t, "2.1.286-ask-wizard-multi-cursor-free-text"))
	time.Sleep(agentCacheTTL)
	if u := getPrompt(t, mux, "0"); u["kind"] != "unsupported" || u["promptId"] != nil {
		t.Errorf("unsupported = %v", u)
	}
	f.setScreen(boxScreen(""))
	time.Sleep(agentCacheTTL)
	if n := getPrompt(t, mux, "0"); n != nil {
		t.Errorf("no dialog = %v", n)
	}
	f.found = false
	if code, _ := getJSON(t, mux, "/api/mux/panes/7/agent/prompt"); code != http.StatusNotFound {
		t.Errorf("no agent = %d", code)
	}
}

func TestPromptRouteSharesCapture(t *testing.T) {
	f := &countingWriter{fakeWriter: newFakeWriter()}
	mux := agentMux(f)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); getPrompt(t, mux, "0") }()
	}
	wg.Wait()
	if f.captures != 1 {
		t.Errorf("3 clients made %d captures, want 1", f.captures)
	}
}

type countingWriter struct {
	*fakeWriter
	cmu      sync.Mutex
	captures int
}

func (c *countingWriter) Capture(ctx context.Context, target string) (string, error) {
	c.cmu.Lock()
	c.captures++
	c.cmu.Unlock()
	time.Sleep(20 * time.Millisecond)
	return c.fakeWriter.Capture(ctx, target)
}

// answering closes the dialog on any key.
func answering(f *fakeWriter) {
	f.onKeys = func(f *fakeWriter, keys []string) { f.setScreen(boxScreen("")) }
}

func TestAnswer(t *testing.T) {
	shortConfirm(t)
	dialog := fixtureScreen(t, "2.1.286-permission-bash")
	setup := func() (*fakeWriter, *http.ServeMux, string) {
		f := newFakeWriter()
		f.session.Status = "blocked"
		f.screen = dialog
		answering(f)
		mux := agentMux(f)
		return f, mux, getPrompt(t, mux, "0")["promptId"].(string)
	}

	t.Run("option", func(t *testing.T) {
		f, mux, id := setup()
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 2}); code != http.StatusNoContent {
			t.Fatalf("answer = %d %v", code, body)
		}
		if len(f.keys) != 1 || f.keys[0][0] != "2" {
			t.Errorf("keys = %v", f.keys)
		}
		// The id is spent.
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != 409 || body["code"] != "prompt_expired" {
			t.Errorf("reuse = %d %v", code, body)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		f, mux, id := setup()
		if code, _ := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": "cancel"}); code != http.StatusNoContent || f.keys[0][0] != "Escape" {
			t.Errorf("cancel = %d %v", code, f.keys)
		}
	})
	t.Run("bad choice keeps the id", func(t *testing.T) {
		f, mux, id := setup()
		for _, c := range []any{7, "yes", -1, 1.5, nil} {
			if code, _ := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": c}); code != http.StatusBadRequest {
				t.Errorf("choice %v = %d", c, code)
			}
		}
		if len(f.keys) != 0 {
			t.Errorf("keys = %v", f.keys)
		}
		if code, _ := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != http.StatusNoContent {
			t.Errorf("valid choice after bad ones = %d", code)
		}
	})
	t.Run("other pane", func(t *testing.T) {
		f, mux, id := setup()
		if code, _ := postJSON(t, mux, "/api/mux/panes/1/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != 409 || len(f.keys) != 0 {
			t.Errorf("other pane = %d %v", code, f.keys)
		}
	})
	t.Run("screen changed", func(t *testing.T) {
		f, mux, id := setup()
		f.setScreen(strings.ReplaceAll(dialog, "touch scratch-one.txt", "rm -rf build"))
		code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1})
		if code != 409 || body["code"] != "prompt_changed" || len(f.keys) != 0 {
			t.Fatalf("changed = %d %v %v", code, body, f.keys)
		}
		// The reply carries the dialog now on screen, with a new id.
		p, _ := body["prompt"].(map[string]any)
		if p == nil || p["promptId"] == id || !strings.Contains(p["body"].(string), "rm -rf build") {
			t.Errorf("new prompt = %v", p)
		}
	})
	t.Run("dialog closed", func(t *testing.T) {
		f, mux, id := setup()
		f.setScreen(boxScreen(""))
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != 409 || body["prompt"] != nil || len(f.keys) != 0 {
			t.Errorf("closed = %d %v", code, body)
		}
	})
	t.Run("agent restarted", func(t *testing.T) {
		f, mux, id := setup()
		other := f.session
		other.ProcStart = "8"
		f.sessions = []AgentSession{other}
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != 409 || body["code"] != "target_changed" || len(f.keys) != 0 {
			t.Errorf("restarted = %d %v", code, body)
		}
	})
	t.Run("dialog stays open", func(t *testing.T) {
		f, mux, id := setup()
		f.onKeys = nil
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != 502 || body["code"] != "answer_not_confirmed" {
			t.Errorf("stuck = %d %v", code, body)
		}
	})
	t.Run("two devices", func(t *testing.T) {
		f, mux, id := setup()
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i := range codes {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes[i], _ = postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": i + 1})
			}()
		}
		wg.Wait()
		if len(f.keys) != 1 || !((codes[0] == 204 && codes[1] == 409) || (codes[0] == 409 && codes[1] == 204)) {
			t.Errorf("codes = %v keys = %v", codes, f.keys)
		}
	})
	t.Run("status no longer blocked", func(t *testing.T) {
		f, mux, id := setup()
		idle := f.session
		idle.Status = "idle"
		f.sessions = []AgentSession{idle}
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != 409 || body["code"] != "prompt_changed" || len(f.keys) != 0 {
			t.Errorf("idle = %d %v", code, body)
		}
	})
	t.Run("copy mode", func(t *testing.T) {
		f, mux, id := setup()
		inMode := f.session
		inMode.InMode = true
		f.sessions = []AgentSession{inMode}
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != 409 || body["code"] != "input_not_ready" || len(f.keys) != 0 {
			t.Errorf("copy mode = %d %v", code, body)
		}
	})
	t.Run("identical dialog right after an answer", func(t *testing.T) {
		// Claude closes the dialog and opens the same one again before a
		// second device that fetched in between can answer.
		f, mux, id := setup()
		f.onKeys = nil // the same dialog stays on screen
		postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1})
		time.Sleep(agentCacheTTL)
		if p := getPrompt(t, mux, "0"); p == nil || p["promptId"] != nil {
			t.Fatalf("right after an answer = %v, want the card without an id", p)
		}
		// Once the screen leaves the dialog, the next one gets an id.
		f.setScreen(boxScreen(""))
		time.Sleep(agentCacheTTL)
		getPrompt(t, mux, "0")
		f.setScreen(dialog)
		time.Sleep(agentCacheTTL)
		if p := getPrompt(t, mux, "0"); p == nil || p["promptId"] == nil || p["promptId"] == id {
			t.Errorf("next dialog = %v", p)
		}
	})
	t.Run("unsupported dialog", func(t *testing.T) {
		f := newFakeWriter()
		f.screen = fixtureScreen(t, "2.1.286-ask-wizard-multi-cursor-free-text")
		mux := agentMux(f)
		getPrompt(t, mux, "0")
		if code, _ := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": "", "choice": 1}); code != 409 || len(f.keys) != 0 {
			t.Errorf("unsupported = %d", code)
		}
	})
}

func TestAnswerWizard(t *testing.T) {
	shortConfirm(t)
	// Each key moves Claude Code to the screen recorded after it.
	next := map[string]map[string]string{
		"2.1.286-ask-wizard":        {"1": "2.1.286-ask-wizard-tab2"},
		"2.1.286-ask-wizard-tab2":   {"2": "2.1.286-ask-wizard-submit"},
		"2.1.286-ask-wizard-submit": {"1": "2.1.286-ask-wizard-after-submit", "Escape": "2.1.286-ask-wizard-submit-esc"},
		"2.1.286-ask-single":        {"5": "2.1.286-ask-chat-after"},
		// The mixed wizard: Size, Extras (multiSelect), Drink, Submit.
		"2.1.286-ask-wizard-mixed":         {"Right": "2.1.286-ask-wizard-multi-open"},
		"2.1.286-ask-wizard-multi-open":    {"2": "2.1.286-ask-wizard-multi-toggled", "Left": "2.1.286-ask-wizard-mixed"},
		"2.1.286-ask-wizard-multi-toggled": {"Right": "2.1.286-ask-wizard-after-multi"},
		"2.1.286-ask-wizard-after-multi":   {"Right": "2.1.286-ask-wizard-submit-partial"},
		// Previews: a digit moves the pointer, Enter picks.
		"2.1.286-ask-preview":                  {"2": "2.1.286-ask-preview-pointer-2", "Enter": "2.1.286-ask-preview-after"},
		"2.1.286-ask-preview-pointer-2":        {"Enter": "2.1.286-ask-preview-after"},
		"2.1.286-ask-wizard-preview":           {"2": "2.1.286-ask-wizard-preview-pointer-2"},
		"2.1.286-ask-wizard-preview-pointer-2": {"Enter": "2.1.286-ask-wizard-preview-next"},
		// One multiSelect question (2.1.339): Right to its Submit row, Enter.
		"2.1.339-ask-multi-single":            {"2": "2.1.339-ask-multi-single-toggled"},
		"2.1.339-ask-multi-single-toggled":    {"Right": "2.1.339-ask-multi-single-submit-row"},
		"2.1.339-ask-multi-single-submit-row": {"Enter": "2.1.339-ask-multi-single-after"},
	}
	setup := func(first string) (*fakeWriter, *http.ServeMux, *string) {
		f := newFakeWriter()
		f.session.Status = "blocked"
		f.screen = fixtureScreen(t, first)
		on := first
		f.onKeys = func(f *fakeWriter, keys []string) {
			if to, ok := next[on][keys[0]]; ok {
				on = to
				f.setScreen(fixtureScreen(t, to))
			}
		}
		return f, agentMux(f), &on
	}
	answer := func(mux *http.ServeMux, id string, choice any) (int, map[string]any) {
		return postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": choice})
	}

	t.Run("to the end, one tab at a time", func(t *testing.T) {
		f, mux, on := setup("2.1.286-ask-wizard")
		seen := map[any]bool{}
		for _, step := range []struct {
			title  string
			choice int
		}{{"What size do you want?", 1}, {"Which drink do you prefer?", 2}, {"Review your answers", 1}} {
			time.Sleep(agentCacheTTL)
			p := getPrompt(t, mux, "0")
			if p == nil || p["kind"] != "select" || p["title"] != step.title || p["promptId"] == nil || p["steps"] == nil || seen[p["promptId"]] {
				t.Fatalf("on %s: prompt = %v", *on, p)
			}
			seen[p["promptId"]] = true
			if code, body := answer(mux, p["promptId"].(string), step.choice); code != http.StatusNoContent {
				t.Fatalf("on %s: answer = %d %v", *on, code, body)
			}
		}
		if *on != "2.1.286-ask-wizard-after-submit" || len(f.keys) != 3 {
			t.Errorf("ended on %s, keys %v", *on, f.keys)
		}
		time.Sleep(agentCacheTTL)
		if p := getPrompt(t, mux, "0"); p != nil {
			t.Errorf("after submit = %v", p)
		}
	})
	t.Run("another device moved the wizard on", func(t *testing.T) {
		f, mux, _ := setup("2.1.286-ask-wizard")
		id := getPrompt(t, mux, "0")["promptId"].(string)
		f.setScreen(fixtureScreen(t, "2.1.286-ask-wizard-tab2"))
		code, body := answer(mux, id, 1)
		p, _ := body["prompt"].(map[string]any)
		if code != 409 || body["code"] != "prompt_changed" || len(f.keys) != 0 || p == nil || p["title"] != "Which drink do you prefer?" {
			t.Errorf("moved on = %d %v keys %v", code, body, f.keys)
		}
	})
	t.Run("the user went back a tab in the terminal", func(t *testing.T) {
		f, mux, _ := setup("2.1.286-ask-wizard-tab2")
		id := getPrompt(t, mux, "0")["promptId"].(string)
		f.setScreen(fixtureScreen(t, "2.1.286-ask-wizard-back"))
		if code, body := answer(mux, id, 1); code != 409 || body["code"] != "prompt_changed" || len(f.keys) != 0 {
			t.Errorf("went back = %d %v keys %v", code, body, f.keys)
		}
	})
	t.Run("Esc on the Submit tab declines", func(t *testing.T) {
		_, mux, on := setup("2.1.286-ask-wizard-submit")
		id := getPrompt(t, mux, "0")["promptId"].(string)
		if code, body := answer(mux, id, "cancel"); code != http.StatusNoContent || *on != "2.1.286-ask-wizard-submit-esc" {
			t.Errorf("cancel = %d %v on %s", code, body, *on)
		}
	})
	idOf := func(mux *http.ServeMux) string {
		time.Sleep(agentCacheTTL)
		p := getPrompt(t, mux, "0")
		if p == nil || p["promptId"] == nil {
			t.Fatalf("no id: %v", p)
		}
		return p["promptId"].(string)
	}
	t.Run("multiSelect: toggle, then next", func(t *testing.T) {
		f, mux, on := setup("2.1.286-ask-wizard-multi-open")
		if p := getPrompt(t, mux, "0"); p["kind"] != "multiselect" {
			t.Fatalf("multiSelect tab = %v", p)
		}
		if code, body := answer(mux, idOf(mux), 2); code != http.StatusNoContent || *on != "2.1.286-ask-wizard-multi-toggled" {
			t.Fatalf("toggle = %d %v on %s", code, body, *on)
		}
		if code, body := answer(mux, idOf(mux), "next"); code != http.StatusNoContent || *on != "2.1.286-ask-wizard-after-multi" {
			t.Fatalf("next = %d %v on %s", code, body, *on)
		}
		if got := f.keys; len(got) != 2 || got[0][0] != "2" || got[1][0] != "Right" {
			t.Errorf("keys = %v", got)
		}
	})
	t.Run("one multiSelect question: toggle, then next through its Submit row", func(t *testing.T) {
		f, mux, on := setup("2.1.339-ask-multi-single")
		if code, body := answer(mux, idOf(mux), 2); code != http.StatusNoContent || *on != "2.1.339-ask-multi-single-toggled" {
			t.Fatalf("toggle = %d %v on %s", code, body, *on)
		}
		if code, body := answer(mux, idOf(mux), "next"); code != http.StatusNoContent || *on != "2.1.339-ask-multi-single-after" {
			t.Fatalf("next = %d %v on %s", code, body, *on)
		}
		if got := f.keys; len(got) != 3 || got[0][0] != "2" || got[1][0] != "Right" || got[2][0] != "Enter" {
			t.Errorf("keys = %v", got)
		}
		// The pointer already on the Submit row: Enter alone.
		f, mux, on = setup("2.1.339-ask-multi-single-submit-row")
		if code, body := answer(mux, idOf(mux), "next"); code != http.StatusNoContent || *on != "2.1.339-ask-multi-single-after" || len(f.keys) != 1 || f.keys[0][0] != "Enter" {
			t.Errorf("on the row = %d %v on %s keys %v", code, body, *on, f.keys)
		}
		// Right that does not reach the Submit row sends no Enter.
		f, mux, _ = setup("2.1.339-ask-multi-single-toggled")
		delete(next["2.1.339-ask-multi-single-toggled"], "Right")
		defer func() { next["2.1.339-ask-multi-single-toggled"]["Right"] = "2.1.339-ask-multi-single-submit-row" }()
		if code, body := answer(mux, idOf(mux), "next"); code != http.StatusBadGateway || body["code"] != "answer_not_confirmed" || len(f.keys) != 1 {
			t.Errorf("stuck = %d %v keys %v", code, body, f.keys)
		}
	})
	t.Run("previews: the digit, then Enter once the pointer is there", func(t *testing.T) {
		f, mux, on := setup("2.1.286-ask-preview")
		if code, body := answer(mux, idOf(mux), 2); code != http.StatusNoContent || *on != "2.1.286-ask-preview-after" {
			t.Fatalf("preview = %d %v on %s", code, body, *on)
		}
		if got := f.keys; len(got) != 2 || got[0][0] != "2" || got[1][0] != "Enter" {
			t.Errorf("keys = %v", got)
		}
		// The pointer already on the option: Enter alone.
		f2, mux2, on2 := setup("2.1.286-ask-preview")
		if code, body := answer(mux2, idOf(mux2), 1); code != http.StatusNoContent || *on2 != "2.1.286-ask-preview-after" || len(f2.keys) != 1 || f2.keys[0][0] != "Enter" {
			t.Errorf("pointer there = %d %v on %s keys %v", code, body, *on2, f2.keys)
		}
		// In a wizard, Enter moves on to the next tab.
		_, mux3, on3 := setup("2.1.286-ask-wizard-preview")
		if code, body := answer(mux3, idOf(mux3), 2); code != http.StatusNoContent || *on3 != "2.1.286-ask-wizard-preview-next" {
			t.Errorf("wizard preview = %d %v on %s", code, body, *on3)
		}
	})
	t.Run("previews: no Enter unless the pointer reached the option", func(t *testing.T) {
		// The pointer does not move.
		f, mux, _ := setup("2.1.286-ask-preview")
		f.onKeys = nil
		if code, body := answer(mux, idOf(mux), 2); code != 502 || body["code"] != "answer_not_confirmed" || len(f.keys) != 1 {
			t.Errorf("stuck = %d %v keys %v", code, body, f.keys)
		}
		// The digit lands on another question.
		f2, mux2, _ := setup("2.1.286-ask-preview")
		f2.onKeys = func(f *fakeWriter, keys []string) {
			f.setScreen(strings.Replace(fixtureScreen(t, "2.1.286-ask-preview-pointer-2"), "☐ Layout ", "☐ Colour ", 1))
		}
		if code, body := answer(mux2, idOf(mux2), 2); code != 409 || body["code"] != "prompt_changed" || len(f2.keys) != 1 {
			t.Errorf("other question = %d %v keys %v", code, body, f2.keys)
		}
		// The key cannot be sent.
		f3, mux3, _ := setup("2.1.286-ask-preview")
		f3.keyErr = errors.New("pane gone")
		if code, _ := answer(mux3, idOf(mux3), 2); code < 500 {
			t.Errorf("send error = %d", code)
		}
	})
	t.Run("next only on a multiSelect tab", func(t *testing.T) {
		f, mux, _ := setup("2.1.286-ask-wizard-mixed")
		if code, _ := answer(mux, idOf(mux), "next"); code != http.StatusBadRequest || len(f.keys) != 0 {
			t.Errorf("next on single-choice = %d keys %v", code, f.keys)
		}
	})
	t.Run("a step opens that tab, one arrow at a time", func(t *testing.T) {
		f, mux, on := setup("2.1.286-ask-wizard-mixed")
		// Size → Extras, then back.
		if code, body := answer(mux, idOf(mux), map[string]int{"step": 1}); code != http.StatusNoContent || *on != "2.1.286-ask-wizard-multi-open" {
			t.Fatalf("step 1 = %d %v on %s", code, body, *on)
		}
		if code, body := answer(mux, idOf(mux), map[string]int{"step": 0}); code != http.StatusNoContent || *on != "2.1.286-ask-wizard-mixed" {
			t.Fatalf("back to step 0 = %d %v on %s", code, body, *on)
		}
		if got := f.keys; len(got) != 2 || got[0][0] != "Right" || got[1][0] != "Left" {
			t.Errorf("keys = %v", got)
		}
	})
	t.Run("several steps, each one checked", func(t *testing.T) {
		// Extras (ticked) → Drink → Submit: Extras turns ☒ on the way, still the same wizard.
		f, mux, on := setup("2.1.286-ask-wizard-multi-toggled")
		if code, body := answer(mux, idOf(mux), map[string]int{"step": 3}); code != http.StatusNoContent || *on != "2.1.286-ask-wizard-submit-partial" || len(f.keys) != 2 {
			t.Errorf("to Submit = %d %v on %s keys %v", code, body, *on, f.keys)
		}
	})
	t.Run("a step that lands elsewhere stops", func(t *testing.T) {
		f, mux, _ := setup("2.1.286-ask-wizard-mixed")
		// Right opens another wizard's tab: no second key.
		f.onKeys = func(f *fakeWriter, keys []string) { f.setScreen(fixtureScreen(t, "2.1.286-ask-wizard-tab2")) }
		code, body := answer(mux, idOf(mux), map[string]int{"step": 2})
		p, _ := body["prompt"].(map[string]any)
		if code != 409 || body["code"] != "prompt_changed" || len(f.keys) != 1 || p == nil || p["title"] != "Which drink do you prefer?" {
			t.Errorf("elsewhere = %d %v keys %v", code, body, f.keys)
		}
		// A wizard with as many tabs, another one.
		f3, mux3, _ := setup("2.1.286-ask-wizard-mixed")
		f3.onKeys = func(f *fakeWriter, keys []string) {
			f.setScreen(strings.ReplaceAll(fixtureScreen(t, "2.1.286-ask-wizard-multi-open"), "Extras", "Extrax"))
		}
		if code, body := answer(mux3, idOf(mux3), map[string]int{"step": 2}); code != 409 || body["code"] != "prompt_changed" || len(f3.keys) != 1 {
			t.Errorf("other wizard = %d %v keys %v", code, body, f3.keys)
		}
		// The key cannot be sent.
		f4, mux4, _ := setup("2.1.286-ask-wizard-mixed")
		f4.keyErr = errors.New("pane gone")
		if code, _ := answer(mux4, idOf(mux4), map[string]int{"step": 1}); code < 500 {
			t.Errorf("send error = %d", code)
		}
		// The screen does not move at all.
		f2, mux2, _ := setup("2.1.286-ask-wizard-mixed")
		f2.onKeys = nil
		if code, body := answer(mux2, idOf(mux2), map[string]int{"step": 1}); code != 502 || body["code"] != "step_not_confirmed" || body["prompt"] == nil {
			t.Errorf("stuck = %d %v", code, body)
		}
		// A tab passed on the way with text being typed into it: no key on it.
		f5, mux5, _ := setup("2.1.286-ask-wizard-mixed")
		f5.onKeys = func(f *fakeWriter, keys []string) {
			f.setScreen(fixtureScreen(t, "2.1.286-ask-wizard-multi-cursor-free-text"))
		}
		if code, body := answer(mux5, idOf(mux5), map[string]int{"step": 2}); code != 409 || body["code"] != "prompt_changed" || len(f5.keys) != 1 {
			t.Errorf("passing a typing tab = %d %v keys %v", code, body, f5.keys)
		}
		// It can be the tab opened, though: the card shows it read-only.
		f6, mux6, _ := setup("2.1.286-ask-wizard-mixed")
		f6.onKeys = f5.onKeys
		if code, body := answer(mux6, idOf(mux6), map[string]int{"step": 1}); code != http.StatusNoContent || len(f6.keys) != 1 {
			t.Errorf("opening a typing tab = %d %v keys %v", code, body, f6.keys)
		}
	})
	t.Run("bad steps keep the id", func(t *testing.T) {
		f, mux, _ := setup("2.1.286-ask-wizard-mixed")
		id := idOf(mux)
		for _, c := range []any{map[string]int{"step": 0}, map[string]int{"step": 4}, map[string]int{"step": -1}, map[string]any{"step": "1"}, map[string]any{}} {
			if code, _ := answer(mux, id, c); code != http.StatusBadRequest {
				t.Errorf("choice %v = %d", c, code)
			}
		}
		if len(f.keys) != 0 {
			t.Errorf("keys = %v", f.keys)
		}
		// A single question has no steps.
		_, mux2, _ := setup("2.1.286-ask-single")
		if code, _ := answer(mux2, idOf(mux2), map[string]int{"step": 1}); code != http.StatusBadRequest {
			t.Errorf("step on a single question = %d", code)
		}
	})
	t.Run("chat about this", func(t *testing.T) {
		f, mux, on := setup("2.1.286-ask-single")
		id := getPrompt(t, mux, "0")["promptId"].(string)
		if code, body := answer(mux, id, 5); code != http.StatusNoContent || *on != "2.1.286-ask-chat-after" || f.keys[0][0] != "5" {
			t.Errorf("chat = %d %v on %s", code, body, *on)
		}
		// "Type something" is not an option the route sends.
		f2, mux2, _ := setup("2.1.286-ask-single")
		id2 := getPrompt(t, mux2, "0")["promptId"].(string)
		if code, _ := answer(mux2, id2, 4); code != http.StatusBadRequest || len(f2.keys) != 0 {
			t.Errorf("type something = %d keys %v", code, f2.keys)
		}
	})
}

func TestPromptStoreBounds(t *testing.T) {
	in := newAgentInput()
	for i := 0; i < agentMaxPrompts+10; i++ {
		in.issuePrompt("p", labSession, strings.Repeat("s", i+1), AgentPrompt{})
	}
	if len(in.prompts) > agentMaxPrompts {
		t.Errorf("%d prompts kept", len(in.prompts))
	}
	id := in.issuePrompt("p", labSession, "x", AgentPrompt{})
	in.prompts[id].expires = time.Now().Add(-time.Second)
	if _, err := in.consumePrompt("p", id, func(*promptRecord) error { return nil }); err == nil {
		t.Error("expired id accepted")
	}
}

func TestCleanText(t *testing.T) {
	if got := cleanText("a\r\nb\rc\x00\x1b[201~\u009b1m ok\t"); got != "a\nb\nc[201~1m ok\t" {
		t.Errorf("cleanText = %q", got)
	}
}

func TestSameQuestion(t *testing.T) {
	q := AgentPrompt{Kind: "select", Title: "Layout", Options: []PromptOption{{Index: 1, Label: "Stacked"}, {Index: 2, Label: "Row"}}}
	same := q
	if !sameQuestion(&same, &q) {
		t.Error("same question")
	}
	for name, edit := range map[string]func(p *AgentPrompt){
		"kind":         func(p *AgentPrompt) { p.Kind = "permission" },
		"text":         func(p *AgentPrompt) { p.Body = "Another question?" },
		"option count": func(p *AgentPrompt) { p.Options = p.Options[:1] },
		"option label": func(p *AgentPrompt) {
			p.Options = []PromptOption{{Index: 1, Label: "Stacked"}, {Index: 2, Label: "Grid"}}
		},
		"option index": func(p *AgentPrompt) {
			p.Options = []PromptOption{{Index: 1, Label: "Stacked"}, {Index: 3, Label: "Row"}}
		},
	} {
		other := q
		edit(&other)
		if sameQuestion(&other, &q) {
			t.Errorf("%s changed, still the same question", name)
		}
	}
	if sameQuestion(nil, &q) {
		t.Error("no dialog is not the same question")
	}
}

// imageAgent makes the box behave like Claude Code's: a path pasted alone
// becomes "[Image #N]" (N keeps counting), anything else is typed as is,
// Enter submits and C-c clears. delay holds each image token back.
func imageAgent(f *fakeWriter, delay time.Duration) {
	var mu sync.Mutex
	draft, count := "", 0
	f.onPaste = func(f *fakeWriter, text string) {
		mu.Lock()
		defer mu.Unlock()
		// An image's path names a file; a "/command" does not
		if p := strings.Trim(text, `"`); filepath.IsAbs(p) && fileExists(p) { // C:\... on Windows
			count++
			if draft != "" {
				draft += " "
			}
			draft += "[Image #" + strconv.Itoa(count) + "]"
		} else {
			draft += strings.ReplaceAll(text, "\n", " ")
		}
		d := draft
		if delay > 0 {
			go func() { time.Sleep(delay); f.setScreen(boxScreen(d)) }()
			return
		}
		f.setScreen(boxScreen(d))
	}
	f.onKeys = func(f *fakeWriter, keys []string) {
		mu.Lock()
		defer mu.Unlock()
		if keys[0] == "Enter" || keys[0] == "C-c" {
			draft = ""
			f.setScreen(boxScreen(""))
		}
	}
}

func shortImageWait(t *testing.T) {
	shortConfirm(t)
	orig := agentImageWait
	agentImageWait = 150 * time.Millisecond
	t.Cleanup(func() { agentImageWait = orig })
}

// imageMux serves the agent routes with an upload store holding n images.
func imageMux(t *testing.T, f *fakeWriter, n int) (*http.ServeMux, []string, []string) {
	t.Helper()
	store := newTestUploadStore(t)
	var ids, paths []string
	for range n {
		u, err := store.save(bytes.NewReader(testImage(t, "image/png")), "image/png")
		if err != nil {
			t.Fatal(err)
		}
		ids, paths = append(ids, u.ID), append(paths, u.Path)
	}
	mux := http.NewServeMux()
	registerMuxRoutes(mux, f, newStreamTokenStore(), store, nil)
	return mux, ids, paths
}

func postMessage(t *testing.T, mux http.Handler, text string, ids []string) (int, map[string]any) {
	t.Helper()
	return postJSON(t, mux, "/api/mux/panes/0/agent/message", map[string]any{"text": text, "cursor": cursorFor(testSessionID), "images": ids})
}

func TestMessageWithImages(t *testing.T) {
	shortImageWait(t)
	f := newFakeWriter()
	imageAgent(f, 0)
	mux, ids, paths := imageMux(t, f, 2)
	if code, body := postMessage(t, mux, "what is this?", ids); code != http.StatusNoContent {
		t.Fatalf("POST = %d %v", code, body)
	}
	want := []string{paths[0], paths[1], " what is this?"}
	if strings.Join(f.pasted, "|") != strings.Join(want, "|") {
		t.Errorf("pasted %q, want %q", f.pasted, want)
	}
	if len(f.keys) != 1 || f.keys[0][0] != "Enter" {
		t.Errorf("keys = %v", f.keys)
	}
}

func TestMessageImagesOnly(t *testing.T) {
	shortImageWait(t)
	f := newFakeWriter()
	imageAgent(f, 0)
	mux, ids, paths := imageMux(t, f, 1)
	if code, body := postMessage(t, mux, " \n", ids); code != http.StatusNoContent {
		t.Fatalf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 1 || f.pasted[0] != paths[0] || len(f.keys) != 1 {
		t.Errorf("pasted %q keys %v", f.pasted, f.keys)
	}
}

// Five images, each token showing just inside the wait, still submit: the
// request's budget grows with the number of images.
func TestMessageFiveSlowImages(t *testing.T) {
	shortImageWait(t)
	f := newFakeWriter()
	imageAgent(f, 100*time.Millisecond)
	mux, ids, _ := imageMux(t, f, agentMaxImages)
	if code, body := postMessage(t, mux, "all of them", ids); code != http.StatusNoContent {
		t.Fatalf("POST = %d %v", code, body)
	}
	if len(f.pasted) != agentMaxImages+1 {
		t.Errorf("pasted %q", f.pasted)
	}
}

func TestMessageImageRequests(t *testing.T) {
	f := newFakeWriter()
	mux, ids, _ := imageMux(t, f, 1)
	missing := strings.Repeat("ab", 16)
	code, body := postMessage(t, mux, "hi", []string{ids[0], missing, "../../etc/passwd"})
	if code != http.StatusBadRequest || body["code"] != "invalid_request" {
		t.Errorf("bad ids = %d %v", code, body)
	}
	if bad, _ := body["images"].([]any); len(bad) != 2 || bad[0] != missing || bad[1] != "../../etc/passwd" {
		t.Errorf("bad ids returned = %v", body["images"])
	}
	six := []string{ids[0], ids[0], ids[0], ids[0], ids[0], ids[0]}
	if code, body := postMessage(t, mux, "hi", six); code != http.StatusBadRequest || body["code"] != "invalid_request" {
		t.Errorf("six images = %d %v", code, body)
	}
	// A server without an upload store never drops the images silently.
	if code, body := postMessage(t, agentMux(f), "hi", ids); code != http.StatusServiceUnavailable || body["code"] != "uploads_unavailable" {
		t.Errorf("no store = %d %v", code, body)
	}
	if len(f.pasted) != 0 {
		t.Errorf("pasted %q", f.pasted)
	}
}

func TestMessageImageFailures(t *testing.T) {
	blocked := labSession
	blocked.Status = "blocked"
	moved := labSession
	moved.Target = "%9"
	tests := []struct {
		name   string
		setup  func(f *fakeWriter)
		status int
		code   string
		clear  bool // C-c sent
		enter  bool
	}{
		{"first image never shows", func(f *fakeWriter) { f.onPaste = nil }, 409, "paste_not_confirmed", false, false},
		{"second image never shows: our token cleared", func(f *fakeWriter) {
			agent := f.onPaste
			f.onPaste = func(f *fakeWriter, text string) {
				if len(f.pasted) == 1 {
					agent(f, text)
				}
			}
		}, 409, "paste_not_confirmed", true, false},
		{"agent leaves the path as text", func(f *fakeWriter) {
			f.onPaste = func(f *fakeWriter, text string) { f.setScreen(boxScreen(text)) }
		}, 409, "partial_paste", false, false},
		{"someone typed meanwhile", func(f *fakeWriter) {
			agent := f.onPaste
			f.onPaste = func(f *fakeWriter, text string) {
				if len(f.pasted) == 1 {
					agent(f, text)
					return
				}
				f.setScreen(boxScreen("[Image #1] mine"))
			}
		}, 409, "partial_paste", false, false},
		{"text never shows: images cleared", func(f *fakeWriter) {
			agent := f.onPaste
			f.onPaste = func(f *fakeWriter, text string) {
				if !strings.HasPrefix(text, " ") {
					agent(f, text)
				}
			}
		}, 409, "paste_not_confirmed", true, false},
		{"session changes between images", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, moved} }, 409, "partial_paste", false, false},
		{"agent asks something between images", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, blocked} }, 409, "partial_paste", false, false},
		{"paste fails", func(f *fakeWriter) { f.pasteErr = errors.New("tmux gone") }, 502, "paste_not_confirmed", false, false},
		{"C-c does not clear", func(f *fakeWriter) {
			agent := f.onPaste
			f.onPaste = func(f *fakeWriter, text string) {
				if len(f.pasted) == 1 {
					agent(f, text)
				}
			}
			f.onKeys = nil
		}, 409, "partial_paste", true, false},
		{"C-c fails", func(f *fakeWriter) {
			agent := f.onPaste
			f.onPaste = func(f *fakeWriter, text string) {
				if len(f.pasted) == 1 {
					agent(f, text)
				}
			}
			f.keyErr = errors.New("tmux gone")
		}, 409, "partial_paste", true, false},
		{"enter does not submit", func(f *fakeWriter) {
			f.onKeys = func(*fakeWriter, []string) {}
		}, 502, "delivered_not_submitted", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shortImageWait(t)
			f := newFakeWriter()
			imageAgent(f, 0)
			tt.setup(f)
			mux, ids, _ := imageMux(t, f, 2)
			code, body := postMessage(t, mux, "hello", ids)
			if code != tt.status || body["code"] != tt.code {
				t.Errorf("POST = %d %v, want %d %s", code, body, tt.status, tt.code)
			}
			var clear, enter bool
			for _, k := range f.keys {
				clear = clear || k[0] == "C-c"
				enter = enter || k[0] == "Enter"
			}
			if clear != tt.clear || enter != tt.enter {
				t.Errorf("keys = %v", f.keys)
			}
		})
	}
}

// The screen changes behind abandon's back: nothing is cleared.
func TestAbandonChecksBeforeClearing(t *testing.T) {
	shortImageWait(t)
	a := newAgentAPI(nil)
	failure := fail(http.StatusConflict, "paste_not_confirmed", "x")
	f := newFakeWriter()
	f.nowErr = errors.New("gone")
	if err := a.abandon(context.Background(), f, "0", labSession, [][]string{{"", ""}}, failure); err != errPartialPaste {
		t.Errorf("session read fails = %v", err)
	}
	c := &captureErrWriter{fakeWriter: newFakeWriter()}
	if err := a.abandon(context.Background(), c, "0", labSession, [][]string{{"", ""}}, failure); err != errPartialPaste {
		t.Errorf("capture fails = %v", err)
	}
	f = newFakeWriter()
	f.screen = fixtureScreen(t, "2.1.286-permission-bash")
	if err := a.abandon(context.Background(), f, "0", labSession, [][]string{{"", ""}}, failure); err != errPartialPaste || len(f.keys) != 0 {
		t.Errorf("dialog open = %v keys %v", err, f.keys)
	}
}

type captureErrWriter struct{ *fakeWriter }

func (captureErrWriter) Capture(context.Context, string) (string, error) {
	return "", errors.New("capture failed")
}

// textPasteFails fails the paste of the text after the images.
type textPasteFails struct{ *fakeWriter }

func (w textPasteFails) Paste(ctx context.Context, target, text string) error {
	if strings.HasPrefix(text, " ") {
		return errors.New("tmux gone")
	}
	return w.fakeWriter.Paste(ctx, target, text)
}

func TestMessageTextPasteFailsAfterImages(t *testing.T) {
	shortImageWait(t)
	f := newFakeWriter()
	imageAgent(f, 0)
	_, _, paths := imageMux(t, f, 1)
	err := newAgentAPI(nil).sendMessage(context.Background(), textPasteFails{f}, "0", testSessionID, []string{"", "hello"}, paths, draftKeep)
	var af *agentFailure
	if !errors.As(err, &af) || af.code != "paste_not_confirmed" || len(f.keys) != 1 || f.keys[0][0] != "C-c" {
		t.Errorf("err = %v keys = %v", err, f.keys)
	}
}

func postMessageAt(t *testing.T, mux http.Handler, text string, ids []string, at []int) (int, map[string]any) {
	t.Helper()
	return postJSON(t, mux, "/api/mux/panes/0/agent/message", map[string]any{"text": text, "cursor": cursorFor(testSessionID), "images": ids, "at": at})
}

// A slash command keeps its images where they were put, in its arguments:
// Claude Code runs the command with them.
func TestMessageImagesInCommand(t *testing.T) {
	shortImageWait(t)
	f := newFakeWriter()
	imageAgent(f, 0)
	mux, ids, paths := imageMux(t, f, 1)
	text := "/fix look at  please"
	if code, body := postMessageAt(t, mux, text, ids, []int{len("/fix look at ")}); code != http.StatusNoContent {
		t.Fatalf("POST = %d %v pasted %q keys %v", code, body, f.pasted, f.keys)
	}
	want := []string{"/fix look at ", paths[0], " please"}
	if strings.Join(f.pasted, "|") != strings.Join(want, "|") {
		t.Errorf("pasted %q, want %q", f.pasted, want)
	}
}

// A command alone before the images shows its argument hint in grey after
// it ("/ak-fix [issue] --auto"), which the box does not hold: the paste
// still shows, and the images follow.
func TestMessageImagesAfterCommandHint(t *testing.T) {
	shortImageWait(t)
	f := newFakeWriter()
	imageAgent(f, 0)
	paste := f.onPaste
	f.onPaste = func(f *fakeWriter, text string) {
		paste(f, text)
		if text == "/ak-fix " {
			f.setScreen(boxScreen("\x1b[38;5;153m/ak-fix\x1b[39m \x1b[38;5;246m[issue] --auto|--review [--ultra]\x1b[39m"))
		}
	}
	mux, ids, paths := imageMux(t, f, 2)
	text := "/ak-fix  what is this?"
	if code, body := postMessageAt(t, mux, text, ids, []int{len("/ak-fix "), len("/ak-fix ")}); code != http.StatusNoContent {
		t.Fatalf("POST = %d %v pasted %q keys %v", code, body, f.pasted, f.keys)
	}
	want := []string{"/ak-fix ", paths[0], paths[1], " what is this?"}
	if strings.Join(f.pasted, "|") != strings.Join(want, "|") {
		t.Errorf("pasted %q, want %q", f.pasted, want)
	}
}

// Images go where the user put them: the text around each is pasted in
// turn, as is.
func TestMessageImagesBetweenText(t *testing.T) {
	shortImageWait(t)
	f := newFakeWriter()
	imageAgent(f, 0)
	mux, ids, paths := imageMux(t, f, 2)
	text := "ảnh số 1 , ảnh số 2 "
	at := []int{len("ảnh số 1 "), len(text)}
	if code, body := postMessageAt(t, mux, text, ids, at); code != http.StatusNoContent {
		t.Fatalf("POST = %d %v", code, body)
	}
	want := []string{"ảnh số 1 ", paths[0], ", ảnh số 2 ", paths[1]}
	if strings.Join(f.pasted, "|") != strings.Join(want, "|") {
		t.Errorf("pasted %q, want %q", f.pasted, want)
	}
	if len(f.keys) != 1 || f.keys[0][0] != "Enter" {
		t.Errorf("keys = %v", f.keys)
	}
}

func TestMessageImagePositionsRefused(t *testing.T) {
	f := newFakeWriter()
	imageAgent(f, 0)
	mux, ids, _ := imageMux(t, f, 2)
	for name, at := range map[string][]int{
		"one for two images": {0},
		"out of order":       {3, 1},
		"past the end":       {0, 99},
		"negative":           {-1, 0},
		"inside a character": {1, 2}, // "é" is two bytes
	} {
		code, body := postMessageAt(t, mux, "é et le reste", ids, at)
		if code != http.StatusBadRequest || body["code"] != "invalid_request" {
			t.Errorf("%s: POST = %d %v", name, code, body)
		}
	}
	if len(f.pasted) != 0 {
		t.Errorf("pasted %q", f.pasted)
	}
}

func TestMessageParts(t *testing.T) {
	tests := []struct {
		text string
		at   []int
		n    int
		want []string
		ok   bool
	}{
		{"hi", nil, 0, []string{"hi"}, true},
		{"hi", nil, 2, []string{"", "", "hi"}, true},
		{"ab\r\ncd", []int{2}, 1, []string{"ab", "\ncd"}, true},
		{"a\x00b", []int{3}, 1, []string{"ab", ""}, true},
		{"abc", []int{0, 3}, 2, []string{"", "abc", ""}, true},
		// A command keeps its images in its arguments; a shell escape
		// goes after them, as text
		{" /model x", []int{7}, 1, []string{" /model", " x"}, true},
		{"/cmd a", nil, 1, []string{"", "/cmd a"}, true},
		{"!ls ", []int{4}, 1, []string{"", "!ls "}, true},
		{" !ls a", []int{5, 6}, 2, []string{"", "", " !ls a"}, true},
		{"/model", nil, 0, []string{"/model"}, true},
		{"ab\r\ncd", []int{3}, 1, nil, false},
		{"abc", []int{1}, 2, nil, false},
		{"abc", []int{4}, 1, nil, false},
	}
	for _, tt := range tests {
		got, ok := messageParts(tt.text, tt.at, tt.n)
		if ok != tt.ok || strings.Join(got, "|") != strings.Join(tt.want, "|") || len(got) != len(tt.want) {
			t.Errorf("messageParts(%q, %v, %d) = %q %v", tt.text, tt.at, tt.n, got, ok)
		}
	}
}

// The second image never shows after the text before it: the box holds only
// what this request pasted, so it is cleared.
func TestMessageImagesBetweenTextCleared(t *testing.T) {
	shortImageWait(t)
	f := newFakeWriter()
	imageAgent(f, 0)
	agent := f.onPaste
	f.onPaste = func(f *fakeWriter, text string) {
		if len(f.pasted) < 4 {
			agent(f, text)
		}
	}
	mux, ids, _ := imageMux(t, f, 2)
	code, body := postMessageAt(t, mux, "one two", ids, []int{3, 7})
	if code != http.StatusConflict || body["code"] != "paste_not_confirmed" {
		t.Errorf("POST = %d %v", code, body)
	}
	if len(f.keys) != 1 || f.keys[0][0] != "C-c" {
		t.Errorf("keys = %v", f.keys)
	}
}

// Text before the first image is read again like text alone: an agent that
// opened a dialog meanwhile gets nothing.
func TestMessageRechecksBeforeLeadingText(t *testing.T) {
	shortImageWait(t)
	blocked := labSession
	blocked.Status = "blocked"
	f := newFakeWriter()
	imageAgent(f, 0)
	f.sessions = []AgentSession{labSession, blocked}
	mux, ids, _ := imageMux(t, f, 1)
	code, body := postMessageAt(t, mux, "look", ids, []int{4})
	if code != http.StatusConflict || body["code"] != "input_not_ready" {
		t.Errorf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 0 {
		t.Errorf("pasted %q", f.pasted)
	}
}

// The agent asks something after the last image: the text is not pasted.
func TestMessageRechecksBeforeText(t *testing.T) {
	shortImageWait(t)
	blocked := labSession
	blocked.Status = "blocked"
	f := newFakeWriter()
	imageAgent(f, 0)
	f.sessions = []AgentSession{labSession, blocked}
	mux, ids, paths := imageMux(t, f, 1)
	code, body := postMessage(t, mux, "hello", ids)
	if code != http.StatusConflict || body["code"] != "partial_paste" {
		t.Errorf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 1 || f.pasted[0] != paths[0] || len(f.keys) != 0 {
		t.Errorf("pasted %q keys %v", f.pasted, f.keys)
	}
}

// With images, the session read after a redraw is the only check before the
// first paste: an agent that opened a dialog meanwhile gets nothing.
func TestMessageImagesRecheckAfterRedraw(t *testing.T) {
	shortImageWait(t)
	blocked := labSession
	blocked.Status = "blocked"
	f := newFakeWriter()
	imageAgent(f, 0)
	f.screens = []string{"", ""}
	f.sessions = []AgentSession{labSession, blocked}
	mux, ids, _ := imageMux(t, f, 1)
	code, body := postMessage(t, mux, "hello", ids)
	if code != http.StatusConflict || body["code"] != "agent_blocked" {
		t.Errorf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 0 || len(f.keys) != 0 {
		t.Errorf("pasted %q keys %v", f.pasted, f.keys)
	}
}

// A message with images may take longer than requestReadTimeout; the
// answer still arrives over a real connection (the work runs on a context
// the request's cancellation does not reach, and the deadline grows).
func TestMessageWithImagesOutlastsReadDeadline(t *testing.T) {
	shortImageWait(t)
	orig := requestReadTimeout
	requestReadTimeout = 150 * time.Millisecond
	t.Cleanup(func() { requestReadTimeout = orig })
	f := newFakeWriter()
	imageAgent(f, 100*time.Millisecond)
	mux, ids, _ := imageMux(t, f, 3)
	srv := httptest.NewServer(readDeadline(mux))
	defer srv.Close()
	b, _ := json.Marshal(map[string]any{"text": "hi", "cursor": cursorFor(testSessionID), "images": ids})
	res, err := http.Post(srv.URL+"/api/mux/panes/0/agent/message", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Errorf("POST = %d", res.StatusCode)
	}
}

// A message whose paste showed only after the send gave up stays in the box;
// sending it again submits it as it is, pasted once. Any other draft, a
// long-paste token that only counts lines, or a message with images is
// still the user's.
func TestMessageResendOwnDraft(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	late := make(chan struct{})
	f.onPaste = func(f *fakeWriter, text string) {
		go func() {
			time.Sleep(3 * agentConfirmWait)
			f.setScreen(boxScreen(text))
			close(late)
		}()
	}
	mux := agentMux(f)
	msg := map[string]string{"text": "hello there", "cursor": cursorFor(testSessionID)}
	if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/message", msg); code != http.StatusConflict || body["code"] != "paste_not_confirmed" {
		t.Fatalf("first POST = %d %v, want paste_not_confirmed", code, body)
	}
	<-late
	typing(f)
	if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/message", msg); code != http.StatusNoContent {
		t.Fatalf("resend POST = %d %v, want 204", code, body)
	}
	if len(f.pasted) != 1 || len(f.keys) != 1 || f.keys[0][0] != "Enter" {
		t.Errorf("pasted %q keys %v, want one paste and Enter", f.pasted, f.keys)
	}

	refused := []struct {
		name  string
		draft string
		body  map[string]any
	}{
		{"another draft", "hello", map[string]any{"text": "hello there"}},
		{"a long-paste token", "[Pasted text #1 +1 lines]", map[string]any{"text": "a\nb"}},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeWriter()
			f.screen = boxScreen(tt.draft)
			tt.body["cursor"] = cursorFor(testSessionID)
			code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", tt.body)
			if code != http.StatusConflict || body["code"] != "input_has_draft" || len(f.pasted) != 0 || len(f.keys) != 0 {
				t.Errorf("POST = %d %v pasted %q keys %v, want input_has_draft", code, body, f.pasted, f.keys)
			}
		})
	}
	t.Run("with an image", func(t *testing.T) {
		f := newFakeWriter()
		f.screen = boxScreen("hello")
		mux, ids, _ := imageMux(t, f, 1)
		code, body := postMessage(t, mux, "hello", ids)
		if code != http.StatusConflict || body["code"] != "input_has_draft" || len(f.pasted) != 0 || len(f.keys) != 0 {
			t.Errorf("POST = %d %v pasted %q keys %v, want input_has_draft", code, body, f.pasted, f.keys)
		}
	})
}

// replaceDraft clears the user's draft with C-c, only from an idle agent
// whose box then shows empty, and sends the message in its place.
func TestMessageReplaceDraft(t *testing.T) {
	shortConfirm(t)
	working := labSession
	working.Status = "working"
	tests := []struct {
		name   string
		setup  func(f *fakeWriter)
		status int
		code   string
		keys   []string
	}{
		{"idle", func(f *fakeWriter) {}, http.StatusNoContent, "", []string{"C-c", "Enter"}},
		{"cleared already", func(f *fakeWriter) { f.screens = []string{boxScreen("half typed")}; f.screen = boxScreen("") }, http.StatusNoContent, "", []string{"Enter"}},
		{"working", func(f *fakeWriter) { f.session = working; f.screen = fixtureScreen(t, "2.1.310-working-draft") }, http.StatusConflict, "input_not_ready", nil},
		{"C-c leaves it", func(f *fakeWriter) {
			next := f.onKeys
			f.onKeys = func(f *fakeWriter, keys []string) {
				if keys[0] != "C-c" {
					next(f, keys)
				}
			}
		}, http.StatusConflict, "input_has_draft", []string{"C-c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeWriter()
			f.screen = boxScreen("half typed")
			enter := f.onKeys
			f.onKeys = func(f *fakeWriter, keys []string) {
				if keys[0] == "C-c" {
					f.setScreen(boxScreen(""))
				}
				enter(f, keys)
			}
			tt.setup(f)
			code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]any{"text": "hello", "cursor": cursorFor(testSessionID), "replaceDraft": true})
			if code != tt.status || (tt.code != "" && body["code"] != tt.code) {
				t.Fatalf("POST = %d %v, want %d %s", code, body, tt.status, tt.code)
			}
			var keys []string
			for _, k := range f.keys {
				keys = append(keys, k[0])
			}
			if strings.Join(keys, ",") != strings.Join(tt.keys, ",") {
				t.Errorf("keys = %v, want %v", keys, tt.keys)
			}
			if wantPaste := tt.status == http.StatusNoContent; wantPaste != (len(f.pasted) == 1) {
				t.Errorf("pasted %q", f.pasted)
			}
		})
	}
}

// clearDraft sends no C-c unless the same agent is idle and its box still
// holds a draft, and fails when the key does.
func TestClearDraftRefusals(t *testing.T) {
	shortConfirm(t)
	a := newAgentAPI(nil)
	other := labSession
	other.PID = 43
	shell := labSession
	shell.Agent = "bash"
	tests := []struct {
		name  string
		setup func(f *fakeWriter) agentWriter
		code  string
	}{
		{"another agent", func(f *fakeWriter) agentWriter { f.session = shell; return f }, ""},
		{"another process", func(f *fakeWriter) agentWriter { f.session = other; return f }, "session_changed"},
		{"capture fails", func(f *fakeWriter) agentWriter { return captureErrWriter{f} }, ""},
		{"a dialog", func(f *fakeWriter) agentWriter { f.screen = fixtureScreen(t, "2.1.286-permission-bash"); return f }, "input_not_ready"},
		{"codex working line", func(f *fakeWriter) agentWriter {
			f.session = codexSession
			f.screen = codexRows("• Working (3s • esc to interrupt)", "", "› half typed", "", codexModelRow)
			return f
		}, "input_not_ready"},
		{"key fails", func(f *fakeWriter) agentWriter { f.keyErr = errors.New("send-keys failed"); return f }, "input_has_draft"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeWriter()
			f.screen = boxScreen("half typed")
			wr := tt.setup(f)
			s := labSession
			if f.session.Agent == "codex" {
				s = codexSession
			}
			err := a.clearDraft(context.Background(), wr, "0", s)
			var af *agentFailure
			if err == nil || (tt.code != "" && (!errors.As(err, &af) || af.code != tt.code)) {
				t.Errorf("clearDraft = %v, want %q", err, tt.code)
			}
			if tt.name != "key fails" && len(f.keys) != 0 {
				t.Errorf("keys = %v", f.keys)
			}
		})
	}
}

// A permission dialog that opens after the screen was read and before the
// paste gets nothing: the screen is read again right before each paste, so
// text such as "2" never lands in the dialog as its answer.
func TestMessageRechecksDialogBeforePaste(t *testing.T) {
	shortConfirm(t)
	dialog := fixtureScreen(t, "2.1.286-permission-bash")
	t.Run("text", func(t *testing.T) {
		f := newFakeWriter()
		f.screens = []string{boxScreen("")}
		f.screen = dialog
		code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "2", "cursor": cursorFor(testSessionID)})
		if code != http.StatusConflict || body["code"] != "agent_blocked" {
			t.Errorf("POST = %d %v", code, body)
		}
		if len(f.pasted) != 0 || len(f.keys) != 0 {
			t.Errorf("pasted %q keys %v", f.pasted, f.keys)
		}
	})
	t.Run("text after an image", func(t *testing.T) {
		shortImageWait(t)
		f := newFakeWriter()
		imageAgent(f, 0)
		mux, ids, paths := imageMux(t, f, 1)
		hook := f.onPaste
		f.onPaste = func(f *fakeWriter, text string) {
			hook(f, text)
			// The image shows, then a dialog opens.
			f.screens = []string{f.screen}
			f.screen = dialog
		}
		code, body := postMessage(t, mux, "2", ids)
		if code != http.StatusConflict || body["code"] != "partial_paste" {
			t.Errorf("POST = %d %v", code, body)
		}
		if len(f.pasted) != 1 || f.pasted[0] != paths[0] || len(f.keys) != 0 {
			t.Errorf("pasted %q keys %v", f.pasted, f.keys)
		}
	})
}

// postFromSocket is postJSON as the CLI sends it, over the local socket.
func postFromSocket(t *testing.T, h http.Handler, path string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := onLocalSocket(httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(b))))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// A message from the CLI that the agent would run as a shell command ("!"
// first in its first text, after any blank, whatever images come before it)
// is refused before anything is typed; text with a "!" elsewhere is sent.
// The PWA's user may still send one.
func TestMessageFromCLIRefusesShellEscape(t *testing.T) {
	shortConfirm(t)
	cur := cursorFor(testSessionID)
	for _, text := range []string{"!touch /tmp/x", "  \n!id", "\t!ls"} {
		f := newFakeWriter()
		code, body := postFromSocket(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": text, "cursor": cur})
		if code != http.StatusForbidden || body["code"] != "shell_refused" {
			t.Errorf("%q from the CLI = %d %v, want 403 shell_refused", text, code, body)
		}
		if len(f.pasted) != 0 || len(f.keys) != 0 {
			t.Errorf("%q from the CLI typed %v %v", text, f.pasted, f.keys)
		}
	}
	f := newFakeWriter()
	if code, body := postFromSocket(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "fix it!", "cursor": cur}); code != http.StatusNoContent {
		t.Errorf("text with a later ! from the CLI = %d %v", code, body)
	}
	f = newFakeWriter()
	if code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "!ls", "cursor": cur}); code != http.StatusNoContent || len(f.pasted) != 1 {
		t.Errorf("! from the PWA = %d %v, pasted %v", code, body, f.pasted)
	}
	for _, parts := range [][]string{{" !x"}, {"", "!x"}, {"", " \n", "\t!x"}, {"", "", "!x"}} {
		if !shellEscape(parts) {
			t.Errorf("shellEscape(%q) = false", parts)
		}
	}
	for _, parts := range [][]string{{"x !y"}, {"x ", "!y"}, {"", "x", "!y"}, {"", ""}, nil} {
		if shellEscape(parts) {
			t.Errorf("shellEscape(%q) = true", parts)
		}
	}
}

// An input_has_draft refusal shows the draft the box holds, so the user can
// tell what is in the terminal without switching to it.
func TestMessageDraftRefusalShowsDraft(t *testing.T) {
	f := newFakeWriter()
	f.screen = boxScreen("half typed")
	code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hello", "cursor": cursorFor(testSessionID)})
	if code != http.StatusConflict || body["code"] != "input_has_draft" || body["draft"] != "half typed" || len(f.pasted) != 0 {
		t.Errorf("POST = %d %v pasted %q", code, body, f.pasted)
	}
}

func TestDraftPreview(t *testing.T) {
	long := strings.Repeat("ạ", draftPreviewMax+5)
	for _, tt := range []struct{ in, want string }{
		{"  half typed  ", "half typed"},
		{strings.Repeat("ạ", draftPreviewMax), strings.Repeat("ạ", draftPreviewMax)},
		{long, strings.Repeat("ạ", draftPreviewMax) + "…"},
		{strings.Repeat("a", draftPreviewMax-1) + " b", strings.Repeat("a", draftPreviewMax-1) + "…"},
	} {
		if got := draftPreview(tt.in); got != tt.want {
			t.Errorf("draftPreview(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// An image before the text does not let a "!" through from the CLI: the
// first text is checked whatever comes before it, with the image put at the
// start by the client or by the server (no offsets), and nothing is typed.
// The PWA's user may still send one after an image.
func TestMessageFromCLIImageBeforeShellEscape(t *testing.T) {
	shortImageWait(t)
	for _, at := range [][]int{nil, {0}} {
		f := newFakeWriter()
		imageAgent(f, 0)
		mux, ids, _ := imageMux(t, f, 1)
		code, body := postFromSocket(t, mux, "/api/mux/panes/0/agent/message",
			map[string]any{"text": " !touch /tmp/x", "cursor": cursorFor(testSessionID), "images": ids, "at": at})
		if code != http.StatusForbidden || body["code"] != "shell_refused" {
			t.Errorf("image at %v then ! from the CLI = %d %v, want 403 shell_refused", at, code, body)
		}
		if len(f.pasted) != 0 || len(f.keys) != 0 {
			t.Errorf("image at %v then ! from the CLI typed %q %v", at, f.pasted, f.keys)
		}
	}
	f := newFakeWriter()
	imageAgent(f, 0)
	mux, ids, _ := imageMux(t, f, 1)
	if code, body := postMessageAt(t, mux, "!ls", ids, []int{0}); code != http.StatusNoContent {
		t.Errorf("image then ! from the PWA = %d %v pasted %q", code, body, f.pasted)
	}
}
