package main

import (
	"net/http"
	"strings"
	"testing"
)

// overflowText is the message in the "2.1.353-draft-overflow-80x*" screens:
// one line of 700 characters, Vietnamese with inline code, pasted into
// Claude Code 2.1.353 in tmux 80 columns wide (capture-pane -p -e, paths
// sanitised) and captured with the window 30, 16 and 12 rows tall. At 16
// rows the box's top border is above the screen, at 12 its first rows too.
func overflowText() string {
	base := "Hãy kiểm tra lại commit `5a4ee83b` trong `server/agent_input.go`, sửa lỗi dán văn bản dài vào ô nhập của Claude Code, rồi chạy `go test ./...` và báo cáo kết quả chi tiết cho người dùng. "
	return string([]rune(strings.Repeat(base, 6))[:700])
}

func TestReadClaudeScreenOverflowBox(t *testing.T) {
	text := overflowText()
	tests := []struct {
		screen string
		whole  bool
		tail   string // the end of boxTail
	}{
		{"2.1.353-draft-overflow-80x16", true, "`go test ./."},
		{"2.1.353-draft-overflow-80x12", false, "`go test ./."},
	}
	for _, tt := range tests {
		sc := readScreen(t, tt.screen)
		// Nothing else reads it as a box: input stays unknown
		if sc.input != "" || sc.prompt != nil || sc.draft != "" {
			t.Errorf("%s: input %q draft %q prompt %v", tt.screen, sc.input, sc.draft, sc.prompt)
		}
		if sc.boxWhole != tt.whole || !strings.HasSuffix(sc.boxTail, tt.tail) {
			t.Errorf("%s: boxTail %q whole %v", tt.screen, sc.boxTail, sc.boxWhole)
		}
		if !overflowShows(sc, text) {
			t.Errorf("%s: overflowShows = false", tt.screen)
		}
		if overflowShows(sc, text+" more") || overflowShows(sc, "other text") {
			t.Errorf("%s: shows another text", tt.screen)
		}
	}
	if !strings.HasPrefix(readScreen(t, "2.1.353-draft-overflow-80x16").boxTail, "Hãy kiểm tra") {
		t.Error("the whole box does not start with the text")
	}
	if strings.HasPrefix(readScreen(t, "2.1.353-draft-overflow-80x12").boxTail, "Hãy kiểm tra lại commit `5a4ee83b` trong `server/agent_input.go`, sửa lỗi dán") {
		t.Error("the cut box starts with the text")
	}
	// The same box with room on the screen is read as a draft, as before
	sc := readScreen(t, "2.1.353-draft-overflow-80x30")
	if sc.input != inputDraft || !draftShows(sc.draft, text) || sc.boxTail != "" {
		t.Errorf("80x30: input %q boxTail %q", sc.input, sc.boxTail)
	}
}

func TestOverflowBoxNeedsBoxRows(t *testing.T) {
	rule := strings.Repeat("─", 40)
	tests := []struct {
		name, screen string
		tail         string
		whole        bool
	}{
		{"cut", "  end of a\n  long draft\n" + rule + "\n  sonnet · main\n", "end of a long draft", false},
		{"marker on top", "❯ start of a\n  long draft\n" + rule + "\n  sonnet · main\n", "start of a long draft", true},
		{"blank row inside", "  one\n\n  two\n" + rule + "\n  sonnet · main\n", "one two", false},
		// A row that is no continuation row: transcript, not a box
		{"transcript row", "● Answer.\n  more\n" + rule + "\n  sonnet · main\n", "", false},
		// A box whose top border shows is findInputBox's
		{"top border", "  more\n" + rule + "\n❯ text\n" + rule + "\n", "", false},
		{"rule only", rule + "\n  sonnet · main\n", "", false},
		{"no rule", "  one\n  two\n", "", false},
	}
	for _, tt := range tests {
		sc := readClaudeScreen(tt.screen)
		if sc.boxTail != tt.tail || sc.boxWhole != tt.whole {
			t.Errorf("%s: boxTail %q whole %v, want %q %v", tt.name, sc.boxTail, sc.boxWhole, tt.tail, tt.whole)
		}
	}
	if in, d := shownDraft(readClaudeScreen(tests[0].screen)); in != inputDraft || d != "…end of a long draft" {
		t.Errorf("shownDraft cut = %q %q", in, d)
	}
	if in, d := shownDraft(readClaudeScreen(tests[1].screen)); in != inputDraft || d != "start of a long draft" {
		t.Errorf("shownDraft whole = %q %q", in, d)
	}
	if in, d := shownDraft(readClaudeScreen(boxScreen("x"))); in != inputDraft || d != "x" {
		t.Errorf("shownDraft box = %q %q", in, d)
	}
}

// A long line pasted into a pane too short for the box it wraps into: the
// screen shows the box without its top border, or only its last rows. The
// paste is confirmed from what shows, and submitted.
func TestMessageConfirmsOverflowingBox(t *testing.T) {
	for _, name := range []string{"2.1.353-draft-overflow-80x16", "2.1.353-draft-overflow-80x12"} {
		t.Run(name, func(t *testing.T) {
			shortConfirm(t)
			f := newFakeWriter()
			overflow := fixtureScreen(t, name)
			f.onPaste = func(f *fakeWriter, _ string) { f.setScreen(overflow) }
			code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": overflowText(), "cursor": cursorFor(testSessionID)})
			if code != http.StatusNoContent {
				t.Fatalf("POST = %d %v", code, body)
			}
			if len(f.pasted) != 1 || len(f.keys) != 1 || f.keys[0][0] != "Enter" {
				t.Errorf("pasted %d keys %v", len(f.pasted), f.keys)
			}
		})
	}
}

// The box still taller than the screen after Enter still holds the text:
// not submitted.
func TestMessageOverflowingBoxNotSubmitted(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	overflow := fixtureScreen(t, "2.1.353-draft-overflow-80x12")
	f.onPaste = func(f *fakeWriter, _ string) { f.setScreen(overflow) }
	f.onKeys = nil
	code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": overflowText(), "cursor": cursorFor(testSessionID)})
	if code != http.StatusBadGateway || body["code"] != "delivered_not_submitted" {
		t.Errorf("POST = %d %v", code, body)
	}
}

// A box taller than the screen holds a draft: a send says so, with what of
// it shows, rather than input_not_ready; the same text, whole on the screen,
// is submitted as it is; replaceDraft clears it first.
func TestMessageOverflowingDraft(t *testing.T) {
	shortConfirm(t)
	t.Run("refused", func(t *testing.T) {
		f := newFakeWriter()
		f.screen = fixtureScreen(t, "2.1.353-draft-overflow-80x12")
		code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hello", "cursor": cursorFor(testSessionID)})
		draft, _ := body["draft"].(string)
		if code != http.StatusConflict || body["code"] != "input_has_draft" || !strings.HasPrefix(draft, "…") || len(f.pasted) != 0 {
			t.Errorf("POST = %d %v, pasted %v", code, body, f.pasted)
		}
	})
	t.Run("cut resend refused", func(t *testing.T) {
		// Its start is above the screen: not known to be this text
		f := newFakeWriter()
		f.screen = fixtureScreen(t, "2.1.353-draft-overflow-80x12")
		code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": overflowText(), "cursor": cursorFor(testSessionID)})
		if code != http.StatusConflict || body["code"] != "input_has_draft" || len(f.pasted) != 0 || len(f.keys) != 0 {
			t.Errorf("POST = %d %v, pasted %d keys %v", code, body, len(f.pasted), f.keys)
		}
	})
	t.Run("resend", func(t *testing.T) {
		f := newFakeWriter()
		f.screen = fixtureScreen(t, "2.1.353-draft-overflow-80x16")
		code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": overflowText(), "cursor": cursorFor(testSessionID)})
		if code != http.StatusNoContent || len(f.pasted) != 0 || len(f.keys) != 1 || f.keys[0][0] != "Enter" {
			t.Errorf("POST = %d %v, pasted %d keys %v", code, body, len(f.pasted), f.keys)
		}
	})
	t.Run("replace", func(t *testing.T) {
		f := newFakeWriter()
		f.screen = fixtureScreen(t, "2.1.353-draft-overflow-80x12")
		f.onKeys = func(f *fakeWriter, keys []string) {
			if keys[0] == "C-c" || keys[0] == "Enter" {
				f.setScreen(boxScreen(""))
			}
		}
		code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]any{"text": "hello", "cursor": cursorFor(testSessionID), "replaceDraft": true})
		if code != http.StatusNoContent || len(f.keys) != 2 || f.keys[0][0] != "C-c" || len(f.pasted) != 1 {
			t.Errorf("POST = %d %v, pasted %v keys %v", code, body, f.pasted, f.keys)
		}
	})
}

// The PWA's "Send it" on that refusal submits the draft it was shown.
func TestSubmitOverflowingDraft(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	f.screen = fixtureScreen(t, "2.1.353-draft-overflow-80x12")
	a := newAgentAPI(f)
	_, shown := shownDraft(readClaudeScreen(f.screen))
	if err := a.submitDraft(t.Context(), f, "0", testSessionID, draftPreview(shown)); err != nil {
		t.Fatalf("submitDraft = %v", err)
	}
	if len(f.keys) != 1 || f.keys[0][0] != "Enter" {
		t.Errorf("keys = %v", f.keys)
	}
	f.keys = nil
	f.screen = fixtureScreen(t, "2.1.353-draft-overflow-80x12")
	if err := a.submitDraft(t.Context(), f, "0", testSessionID, "other"); err != errDraftChanged {
		t.Errorf("another draft = %v", err)
	}
}
