package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A startup trust dialog is answered from the screen alone, with the arrows
// then Enter, and the CLI never picks the option that trusts.
func TestAnswerTrustDialog(t *testing.T) {
	shortConfirm(t)
	// Each key moves the agent to the screen recorded after it.
	next := map[string]map[string]string{
		"claude:2.1.332-trust-folder":           {"Down": "claude:2.1.332-trust-folder-pointer-2", "Enter": "box"},
		"claude:2.1.332-trust-folder-pointer-2": {"Up": "claude:2.1.332-trust-folder", "Enter": "box"},
		"claude:2.1.355-trust-folder":           {"Down": "claude:2.1.355-trust-folder-pointer-2", "Enter": "box"},
		"claude:2.1.355-trust-folder-pointer-2": {"Up": "claude:2.1.355-trust-folder", "Enter": "box"},
		"claude:2.1.355-trust-repository":       {"Enter": "box"},
		"codex:0.172.0-hooks-review":            {"Down": "codex:0.172.0-hooks-review-pointer-2", "Enter": "codex:0.159.3-input-empty"},
		"codex:0.172.0-hooks-review-pointer-2":  {"Up": "codex:0.172.0-hooks-review", "Enter": "codex:0.159.3-input-empty"},
	}
	screen := func(name string) string {
		agent, file, _ := strings.Cut(name, ":")
		switch agent {
		case "codex":
			return codexCapture(t, file)
		case "claude":
			return fixtureScreen(t, file)
		}
		return boxScreen("")
	}
	// The status says nothing of a dialog: Claude Code idle (no session
	// file yet says otherwise), Codex on tmux never reporting one.
	setup := func(first string) (*fakeWriter, *http.ServeMux, *string) {
		f := newFakeWriter()
		if strings.HasPrefix(first, "codex:") {
			f.session.Agent, f.session.DialogsReadOnly = "codex", true
		}
		f.screen = screen(first)
		on := first
		f.onKeys = func(f *fakeWriter, keys []string) {
			if to, ok := next[on][keys[0]]; ok {
				on = to
				f.setScreen(screen(to))
			}
		}
		return f, agentMux(f), &on
	}
	promptOf := func(mux *http.ServeMux) map[string]any {
		time.Sleep(agentCacheTTL)
		p := getPrompt(t, mux, "0")
		if p == nil || p["kind"] != "trust" || p["promptId"] == nil {
			t.Fatalf("prompt = %v", p)
		}
		return p
	}
	answer := func(mux *http.ServeMux, id string, choice any) (int, map[string]any) {
		return postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": choice})
	}
	keysOf := func(f *fakeWriter) string {
		f.mu.Lock()
		defer f.mu.Unlock()
		var out []string
		for _, k := range f.keys {
			out = append(out, strings.Join(k, "+"))
		}
		return strings.Join(out, " ")
	}

	for _, tt := range []struct {
		first  string
		choice int
		keys   string
		end    string
	}{
		{"claude:2.1.332-trust-folder", 2, "Down Enter", "box"},
		{"claude:2.1.332-trust-folder", 1, "Enter", "box"},
		{"claude:2.1.332-trust-folder-pointer-2", 1, "Up Enter", "box"},
		// 2.1.355's "Trust this folder?" and "Trust this repository?".
		{"claude:2.1.355-trust-folder", 2, "Down Enter", "box"},
		{"claude:2.1.355-trust-folder-pointer-2", 1, "Up Enter", "box"},
		{"claude:2.1.355-trust-repository", 1, "Enter", "box"},
		{"codex:0.172.0-hooks-review", 2, "Down Enter", "codex:0.159.3-input-empty"},
		{"codex:0.172.0-hooks-review-pointer-2", 1, "Up Enter", "codex:0.159.3-input-empty"},
	} {
		t.Run(tt.first, func(t *testing.T) {
			f, mux, on := setup(tt.first)
			p := promptOf(mux)
			opts := p["options"].([]any)
			grants := opts[1].(map[string]any)["grants"]
			if grants != true || opts[0].(map[string]any)["grants"] != nil {
				t.Errorf("grants = %v", opts)
			}
			if code, body := answer(mux, p["promptId"].(string), tt.choice); code != http.StatusNoContent {
				t.Fatalf("answer = %d %v", code, body)
			}
			if got := keysOf(f); got != tt.keys || *on != tt.end {
				t.Errorf("keys %q on %s, want %q on %s", got, *on, tt.keys, tt.end)
			}
		})
	}

	t.Run("the pointer did not move", func(t *testing.T) {
		f, mux, _ := setup("claude:2.1.332-trust-folder")
		f.onKeys = nil
		p := promptOf(mux)
		code, body := answer(mux, p["promptId"].(string), 2)
		if code != http.StatusBadGateway || body["code"] != "answer_not_confirmed" || keysOf(f) != "Down" {
			t.Errorf("stuck = %d %v keys %q", code, body, keysOf(f))
		}
	})

	t.Run("the CLI never trusts", func(t *testing.T) {
		for _, first := range []string{"claude:2.1.332-trust-folder", "codex:0.172.0-hooks-review"} {
			f, mux, on := setup(first)
			p := promptOf(mux)
			b, _ := json.Marshal(map[string]any{"promptId": p["promptId"], "choice": 2})
			req := httptestRequest(http.MethodPost, "/api/mux/panes/0/agent/answer", b)
			req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authBasic, Role: roleFull}))
			if rec := serve(mux, req); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "answer_always_refused") || keysOf(f) != "" {
				t.Errorf("%s: trust from the CLI = %d %s keys %q", first, rec.Code, rec.Body, keysOf(f))
			}
			// It may still refuse, or continue without trusting.
			b, _ = json.Marshal(map[string]any{"promptId": p["promptId"], "choice": 1})
			req = httptestRequest(http.MethodPost, "/api/mux/panes/0/agent/answer", b)
			req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authBasic, Role: roleFull}))
			if rec := serve(mux, req); rec.Code != http.StatusNoContent || *on == first {
				t.Errorf("%s: option 1 from the CLI = %d %s", first, rec.Code, rec.Body)
			}
		}
	})

	t.Run("view-only role", func(t *testing.T) {
		_, mux, _ := setup("claude:2.1.332-trust-folder")
		p := promptOf(mux)
		b, _ := json.Marshal(map[string]any{"promptId": p["promptId"], "choice": 2})
		req := httptestRequest(http.MethodPost, "/api/mux/panes/0/agent/answer", b)
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authDevice, Role: roleView}))
		if rec := serve(mux, req); rec.Code != http.StatusForbidden {
			t.Errorf("view role = %d %s", rec.Code, rec.Body)
		}
	})
}

// An agent still starting (no session yet) shows only its trust dialog,
// answered as any other; nothing else is read or sent to it.
func TestAnswerTrustDialogStarting(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	f.found = false
	f.starting = &AgentSession{Agent: "claude", Status: "unknown", Starting: true, Target: "%3", PID: 42, ProcStart: "7"}
	f.screen = fixtureScreen(t, "2.1.332-trust-folder")
	f.onKeys = func(f *fakeWriter, keys []string) {
		switch keys[0] {
		case "Down":
			f.setScreen(fixtureScreen(t, "2.1.332-trust-folder-pointer-2"))
		case "Enter":
			f.setScreen(boxScreen(""))
		}
	}
	mux := agentMux(f)
	time.Sleep(agentCacheTTL)
	p := getPrompt(t, mux, "0")
	if p == nil || p["kind"] != "trust" || p["promptId"] == nil {
		t.Fatalf("prompt = %v", p)
	}
	// Nothing but the card: the transcript and a message still need a session.
	if code, _ := getJSON(t, mux, "/api/mux/panes/0/agent/transcript"); code != http.StatusNotFound {
		t.Errorf("transcript = %d", code)
	}
	if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/message", map[string]any{"text": "hi", "cursor": cursorFor(testSessionID)}); code != http.StatusConflict || len(f.pasted) != 0 || len(f.keys) != 0 {
		t.Errorf("message = %d %v", code, body)
	}
	code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": p["promptId"], "choice": 2})
	if code != http.StatusNoContent {
		t.Fatalf("answer = %d %v", code, body)
	}
	f.mu.Lock()
	keys := f.keys
	f.mu.Unlock()
	if len(keys) != 2 || keys[0][0] != "Down" || keys[1][0] != "Enter" {
		t.Errorf("keys = %v", keys)
	}
	// Any other screen of a starting agent is no dialog.
	f.setScreen(fixtureScreen(t, "2.1.286-permission-bash"))
	time.Sleep(agentCacheTTL)
	if p := getPrompt(t, mux, "0"); p != nil {
		t.Errorf("a starting agent's other dialog = %v", p)
	}
}

// A starting agent's card is answered only by the same process: another one
// in its place (or the agent having its session by then) is refused.
func TestAnswerTrustDialogStartingChanged(t *testing.T) {
	shortConfirm(t)
	setup := func() (*fakeWriter, *http.ServeMux, string) {
		f := newFakeWriter()
		f.found = false
		f.starting = &AgentSession{Agent: "claude", Status: "unknown", Starting: true, Target: "%3", PID: 42, ProcStart: "7"}
		f.screen = fixtureScreen(t, "2.1.332-trust-folder")
		f.onKeys = func(f *fakeWriter, keys []string) { f.setScreen(boxScreen("")) }
		mux := agentMux(f)
		time.Sleep(agentCacheTTL)
		p := getPrompt(t, mux, "0")
		if p == nil || p["promptId"] == nil {
			t.Fatalf("prompt = %v", p)
		}
		return f, mux, p["promptId"].(string)
	}
	t.Run("another process", func(t *testing.T) {
		f, mux, id := setup()
		f.mu.Lock()
		f.starting = &AgentSession{Agent: "claude", Status: "unknown", Starting: true, Target: "%3", PID: 43, ProcStart: "8"}
		f.mu.Unlock()
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != http.StatusConflict || len(f.keys) != 0 {
			t.Errorf("answer = %d %v keys %v", code, body, f.keys)
		}
	})
	t.Run("its session known", func(t *testing.T) {
		f, mux, id := setup()
		f.mu.Lock()
		f.found = true // labSession: same pid, now with its id
		f.mu.Unlock()
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1}); code != http.StatusConflict || len(f.keys) != 0 {
			t.Errorf("answer = %d %v keys %v", code, body, f.keys)
		}
	})
	t.Run("cancel sends Escape", func(t *testing.T) {
		f, mux, id := setup()
		if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": "cancel"}); code != http.StatusNoContent || len(f.keys) != 1 || f.keys[0][0] != "Escape" {
			t.Errorf("cancel = %d %v keys %v", code, body, f.keys)
		}
	})
}

// A view-only client sees a starting agent's card without its options or id;
// a failed capture is an error, not a card.
func TestStartingPromptViewAndCapture(t *testing.T) {
	f := newFakeWriter()
	f.found = false
	f.starting = &AgentSession{Agent: "claude", Status: "unknown", Starting: true, Target: "%3", PID: 42, ProcStart: "7"}
	f.screen = fixtureScreen(t, "2.1.332-trust-folder")
	mux := agentMux(f)
	req := httptestRequest(http.MethodGet, "/api/mux/panes/0/agent/prompt", nil)
	req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authDevice, Role: roleView}))
	rec := serve(mux, req)
	var out struct{ Prompt map[string]any }
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != http.StatusOK || out.Prompt == nil || out.Prompt["kind"] != "trust" || out.Prompt["promptId"] != nil || out.Prompt["options"] != nil {
		t.Errorf("view-only = %d %s", rec.Code, rec.Body)
	}
	c := &captureErrWriter{fakeWriter: newFakeWriter()}
	c.found = false
	c.starting = f.starting
	if code, _ := getJSON(t, agentMux(c), "/api/mux/panes/0/agent/prompt"); code < 400 {
		t.Errorf("capture fails = %d", code)
	}
}

// The CLI may still cancel a trust dialog (Escape: it trusts nothing).
func TestCLICancelsTrustDialog(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	f.found = false
	f.starting = &AgentSession{Agent: "codex", Status: "unknown", Starting: true, Target: "%3", PID: 42, ProcStart: "7", DialogsReadOnly: true}
	f.screen = codexCapture(t, "0.172.0-hooks-review")
	f.onKeys = func(f *fakeWriter, keys []string) { f.setScreen(codexCapture(t, "0.159.3-input-empty")) }
	mux := agentMux(f)
	time.Sleep(agentCacheTTL)
	p := getPrompt(t, mux, "0")
	b, _ := json.Marshal(map[string]any{"promptId": p["promptId"], "choice": "cancel"})
	req := httptestRequest(http.MethodPost, "/api/mux/panes/0/agent/answer", b)
	req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authBasic, Role: roleFull}))
	if rec := serve(mux, req); rec.Code != http.StatusNoContent || len(f.keys) != 1 || f.keys[0][0] != "Escape" {
		t.Errorf("cancel from the CLI = %d %s keys %v", rec.Code, rec.Body, f.keys)
	}
}
