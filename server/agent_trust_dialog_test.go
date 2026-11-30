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
