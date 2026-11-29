package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const submitDraftPath = "/api/mux/panes/0/agent/submit-draft"

// "Send it": Enter goes to the box holding the draft the refusal showed, and
// the route answers once the box shows empty.
func TestSubmitDraftSendsEnter(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	f.screen = boxScreen("half typed")
	code, body := postJSON(t, agentMux(f), submitDraftPath, map[string]string{"cursor": cursorFor(testSessionID), "draft": "half typed"})
	if code != http.StatusNoContent {
		t.Fatalf("POST = %d %v, want 204", code, body)
	}
	if len(f.keys) != 1 || len(f.keys[0]) != 1 || f.keys[0][0] != "Enter" || len(f.pasted) != 0 {
		t.Errorf("keys %v pasted %q", f.keys, f.pasted)
	}
}

// Every refusal sends no key.
func TestSubmitDraftRefusals(t *testing.T) {
	shortConfirm(t)
	cur := cursorFor(testSessionID)
	blocked := labSession
	blocked.Status = "blocked"
	moved := labSession
	moved.PID = 43
	opencode := labSession
	opencode.Agent = "opencode"
	tests := []struct {
		name   string
		setup  func(*fakeWriter)
		body   any
		status int
		code   string
		keys   bool
	}{
		{"box changed", func(f *fakeWriter) { f.screen = boxScreen("something else") }, nil, 409, "draft_changed", false},
		{"box empty now", func(f *fakeWriter) { f.screen = boxScreen("") }, nil, 409, "draft_changed", false},
		{"dialog open", func(f *fakeWriter) { f.screen = fixtureScreen(t, "2.1.286-permission-bash") }, nil, 409, "input_not_ready", false},
		{"agent working", func(f *fakeWriter) { f.session.Status = "working" }, nil, 409, "input_not_ready", false},
		{"waiting on a dialog", func(f *fakeWriter) { f.session = blocked }, nil, 409, "input_not_ready", false},
		{"copy mode", func(f *fakeWriter) { f.session.InMode = true }, nil, 409, "input_not_ready", false},
		{"opencode", func(f *fakeWriter) { f.session = opencode }, nil, 409, "input_not_ready", false},
		{"session changed", nil, map[string]string{"cursor": cursorFor("99999999-2222-4333-8444-555555555555"), "draft": "half typed"}, 409, "session_changed", false},
		{"cursor from before a restart", nil, map[string]string{"cursor": "forged.cursor", "draft": "half typed"}, 409, "session_changed", false},
		{"no draft", nil, map[string]string{"cursor": cur}, 400, "invalid_request", false},
		{"no cursor", nil, map[string]string{"draft": "half typed"}, 400, "invalid_request", false},
		{"not JSON", nil, "{", 400, "invalid_request", false},
		{"too big", nil, map[string]string{"cursor": cur, "draft": strings.Repeat("a", agentSubmitDraftBody)}, 400, "invalid_request", false},
		{"pane gone", func(f *fakeWriter) { f.nowErr = inputError("unknown pane") }, nil, 409, "target_changed", false},
		{"pane changed before Enter", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, moved} }, nil, 409, "session_changed", false},
		{"agent asks before Enter", func(f *fakeWriter) { f.sessions = []AgentSession{labSession, blocked} }, nil, 409, "input_not_ready", false},
		{"Enter fails", func(f *fakeWriter) { f.keyErr = errors.New("tmux gone") }, nil, 502, "draft_not_submitted", true},
		{"Enter does not submit", func(f *fakeWriter) { f.onKeys = nil }, nil, 502, "draft_not_submitted", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeWriter()
			f.screen = boxScreen("half typed")
			if tt.setup != nil {
				tt.setup(f)
			}
			body := tt.body
			if body == nil {
				body = map[string]string{"cursor": cur, "draft": "half typed"}
			}
			code, out := postJSON(t, agentMux(f), submitDraftPath, body)
			if code != tt.status || out["code"] != tt.code {
				t.Fatalf("POST = %d %v, want %d %s", code, out, tt.status, tt.code)
			}
			if (len(f.keys) > 0) != tt.keys {
				t.Errorf("keys %v, want sent %v", f.keys, tt.keys)
			}
		})
	}
}

// The CLI never submits the user's draft, and a GET is no submit.
func TestSubmitDraftOnlyFromBrowser(t *testing.T) {
	f := newFakeWriter()
	f.screen = boxScreen("half typed")
	code, out := postFromSocket(t, agentMux(f), submitDraftPath, map[string]string{"cursor": cursorFor(testSessionID), "draft": "half typed"})
	if code != http.StatusForbidden || out["code"] != "draft_cli_refused" || len(f.keys) != 0 {
		t.Errorf("from the CLI = %d %v keys %v", code, out, f.keys)
	}
	rec := httptest.NewRecorder()
	agentMux(f).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, submitDraftPath, nil))
	if rec.Code != http.StatusMethodNotAllowed || len(f.keys) != 0 {
		t.Errorf("GET = %d keys %v", rec.Code, f.keys)
	}
	// A view-only device is refused before anything is read.
	req := viewOnlyRequest(httptest.NewRequest(http.MethodPost, submitDraftPath, strings.NewReader(`{"cursor":"`+cursorFor(testSessionID)+`","draft":"half typed"}`)))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	agentMux(f).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "view_only") || len(f.keys) != 0 {
		t.Errorf("view-only = %d %s", rec.Code, rec.Body)
	}
}

// Codex shows its working line on the screen: a box under it takes no Enter,
// and a Codex that starts working on the draft at once has submitted it.
func TestSubmitDraftCodex(t *testing.T) {
	shortConfirm(t)
	body := map[string]string{"cursor": cursorFor(codexSession.ID), "draft": "half typed"}
	working := codexRows("• Working (3s • esc to interrupt)", "", "› half typed", "", codexModelRow)
	f := newCodexWriter()
	f.screen = working
	if code, out := postJSON(t, agentMux(f), submitDraftPath, body); code != http.StatusConflict || out["code"] != "input_not_ready" || len(f.keys) != 0 {
		t.Errorf("working line: POST = %d %v keys %v", code, out, f.keys)
	}
	f = newCodexWriter()
	f.screen = codexBox("half typed")
	f.onKeys = func(f *fakeWriter, _ []string) { f.setScreen(working) }
	if code, out := postJSON(t, agentMux(f), submitDraftPath, body); code != http.StatusNoContent {
		t.Errorf("working after Enter: POST = %d %v", code, out)
	}
	// A screen that cannot be read takes no key
	f = newCodexWriter()
	if code, _ := postJSON(t, agentMux(captureErrWriter{f}), submitDraftPath, body); code < 400 || len(f.keys) != 0 {
		t.Errorf("capture fails: POST = %d keys %v", code, f.keys)
	}
}

// nowFailsAfter answers AgentSessionNow n times, then fails: the pane gone
// between the screen read and the key.
type nowFailsAfter struct {
	*fakeWriter
	n int
}

func (w *nowFailsAfter) AgentSessionNow(ctx context.Context, pane string) (AgentSession, bool, error) {
	if w.n == 0 {
		return AgentSession{}, false, inputError("unknown pane")
	}
	w.n--
	return w.fakeWriter.AgentSessionNow(ctx, pane)
}

func TestSubmitDraftPaneGoneBeforeEnter(t *testing.T) {
	f := newFakeWriter()
	f.screen = boxScreen("half typed")
	code, out := postJSON(t, agentMux(&nowFailsAfter{f, 1}), submitDraftPath, map[string]string{"cursor": cursorFor(testSessionID), "draft": "half typed"})
	if code != http.StatusConflict || out["code"] != "target_changed" || len(f.keys) != 0 {
		t.Errorf("POST = %d %v keys %v", code, out, f.keys)
	}
}
