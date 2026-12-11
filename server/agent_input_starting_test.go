package main

import (
	"net/http"
	"strings"
	"testing"
)

var startingCodex = AgentSession{Agent: "codex", Status: "unknown", Starting: true, Target: "%3", PID: 42, ProcStart: "7", DialogsReadOnly: true}

// startingCodexWriter is a pane whose Codex runs with no session yet, its
// composer empty: a paste shows in the composer, Enter submits it.
func startingCodexWriter(t *testing.T) *fakeWriter {
	t.Helper()
	f := newFakeWriter()
	f.found = false
	s := startingCodex
	f.starting = &s
	empty := codexCapture(t, "0.159.3-input-empty")
	draft := codexCapture(t, "0.159.3-input-draft")
	f.screen = empty
	f.onPaste = func(f *fakeWriter, text string) {
		f.setScreen(strings.Replace(draft, "draft text not sent", strings.ReplaceAll(text, "\n", " "), 1))
	}
	f.onKeys = func(f *fakeWriter, keys []string) {
		if keys[0] == "Enter" {
			f.setScreen(empty)
		}
	}
	return f
}

func postStartingMessage(t *testing.T, f *fakeWriter, body map[string]any) (int, map[string]any) {
	t.Helper()
	return postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", body)
}

// A Codex makes its session with its first message: that message goes to
// it while it starts, with no cursor, when its composer shows empty.
func TestMessageToStartingCodex(t *testing.T) {
	shortConfirm(t)
	f := startingCodexWriter(t)
	code, body := postStartingMessage(t, f, map[string]any{"text": "review the diff", "starting": true})
	if code != http.StatusNoContent {
		t.Fatalf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 1 || f.pasted[0] != "review the diff" {
		t.Errorf("pasted %q", f.pasted)
	}
	if len(f.keys) != 1 || f.keys[0][0] != "Enter" {
		t.Errorf("keys = %v", f.keys)
	}
}

// Nothing is typed into a starting Codex but its empty composer: a dialog
// (hooks to review, an update to take) would take the text as its answer, a
// draft is the user's.
func TestMessageToStartingCodexRefused(t *testing.T) {
	shortConfirm(t)
	for _, tc := range []struct {
		name   string
		setup  func(t *testing.T, f *fakeWriter)
		body   map[string]any
		status int
		code   string
	}{
		{"hooks dialog", func(t *testing.T, f *fakeWriter) { f.screen = codexCapture(t, "0.172.0-hooks-review") },
			nil, http.StatusConflict, "input_not_ready"},
		{"draft", func(t *testing.T, f *fakeWriter) { f.screen = codexCapture(t, "0.159.3-input-draft") },
			nil, http.StatusConflict, "input_has_draft"},
		{"claude starting", func(t *testing.T, f *fakeWriter) {
			s := *f.starting
			s.Agent = "claude"
			f.starting = &s
		}, nil, http.StatusConflict, "input_not_ready"},
		{"session made since", func(t *testing.T, f *fakeWriter) {
			f.session = AgentSession{Agent: "codex", ID: testSessionID, Status: "idle", Target: "%3", PID: 42, ProcStart: "7"}
			f.found = true
		}, nil, http.StatusConflict, "session_changed"},
		{"with a cursor", nil, map[string]any{"text": "hi", "starting": true, "cursor": cursorFor(testSessionID)},
			http.StatusBadRequest, "invalid_request"},
		{"replacing a draft", nil, map[string]any{"text": "hi", "starting": true, "replaceDraft": true},
			http.StatusBadRequest, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := startingCodexWriter(t)
			if tc.setup != nil {
				tc.setup(t, f)
			}
			body := tc.body
			if body == nil {
				body = map[string]any{"text": "hi", "starting": true}
			}
			code, out := postStartingMessage(t, f, body)
			if code != tc.status || out["code"] != tc.code {
				t.Errorf("POST = %d %v, want %d %s", code, out, tc.status, tc.code)
			}
			if len(f.pasted) != 0 || len(f.keys) != 0 {
				t.Errorf("typed: pasted %q, keys %v", f.pasted, f.keys)
			}
		})
	}
}

// Another process in the pane by the time the text shows: it is not
// submitted.
func TestMessageToStartingCodexProcessChanged(t *testing.T) {
	shortConfirm(t)
	f := startingCodexWriter(t)
	paste := f.onPaste
	f.onPaste = func(f *fakeWriter, text string) {
		paste(f, text)
		f.mu.Lock()
		s := *f.starting
		s.PID = 43
		f.starting = &s
		f.mu.Unlock()
	}
	code, out := postStartingMessage(t, f, map[string]any{"text": "hi", "starting": true})
	if code != http.StatusBadGateway || out["code"] != "delivered_not_submitted" {
		t.Errorf("POST = %d %v", code, out)
	}
	if len(f.keys) != 0 {
		t.Errorf("keys = %v", f.keys)
	}
}
