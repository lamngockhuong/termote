package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func screenRows(s string) []screenLine {
	var out []screenLine
	for _, row := range strings.Split(s, "\n") {
		out = append(out, screenLine{text: row})
	}
	return out
}

func TestClaudeWriting(t *testing.T) {
	cases := map[string]struct{ screen, want string }{
		"a reply being written": {
			"❯ Fix the test\n\n● I'll read the failing test first, then the\n  helper it calls.\n\n  Two things stand out:\n  - the mock\n\n✻ Pondering… (5s · ↓ 120 tokens)\n",
			"I'll read the failing test first, then the\nhelper it calls.\n\nTwo things stand out:\n- the mock",
		},
		"the older marker": {
			"⏺ Looking at it now\n\n· Working… (2s)",
			"Looking at it now",
		},
		"with the effort row and a todo under the line": {
			"● Almost done\n\n✶ Brewing… (9s · thinking)\n  ⎿  ☐ Write the docs\n                                   ◐ medium",
			"Almost done",
		},
		"a tool call":            {"● Bash(go test ./...)\n  ⎿  Running…\n\n✻ Working… (3s)", ""},
		"a tool call, no result": {"● Read(server/main.go)\n\n✻ Working… (3s)", ""},
		"folded calls":           {"● Read 2 files (ctrl+o to expand)\n\n✻ Working… (3s)", ""},
		"a described command":    {"● Waiting 30 seconds · 5s\n  ⎿  $ sleep 30 (5s)\n\n· Architecting… (9s)", ""},
		"the reader's message":   {"● Done before\n\n❯ Now do this\n\n✻ Working… (1s)", ""},
		"no working line":        {"● The answer\n\n✻ Sautéed for 4s · done 4:34 AM", ""},
		"nothing":                {"", ""},
		"an agent finished":      {"● Agent \"Sleep 200 seconds, reply done\" finished · 27s\n\n✻ Recombobulating… (1s)", ""},
		"an agent waiting":       {"● Agent \"Run sleep 150\" is waiting on its own background work · 5s\n\n✻ Working… (1s)", ""},
		"agents launched": {
			"● 5 background agents launched (↓ to manage)\n   ├ Background sleep 240, reply done\n   └ Background sleep 240, reply done\n\n✻ Working… (1s)",
			"",
		},
		"one agent launched":          {"● 1 background agent launched (↓ to manage)\n   └ Run the tests\n\n✻ Working… (1s)", ""},
		"an agent finished, no time":  {"● Agent \"x\" finished\n\n✻ Working… (1s)", ""},
		"a reply naming an agent":     {"● Agent \"reviewer\" checks the tests.\n\n✻ Working… (1s)", "Agent \"reviewer\" checks the tests."},
		"a reply on a finished agent": {"● Agent \"reviewer\" finished the review: two fixes.\n\n✻ Working… (1s)", "Agent \"reviewer\" finished the review: two fixes."},
		"a reply about agents":        {"● 2 background agents still run.\n\n✻ Working… (1s)", "2 background agents still run."},
		"control characters":          {"● a\x07b\x1b\n  c\n\n✻ Working… (1s)", "ab\nc"},
	}
	for name, tc := range cases {
		if got := claudeWriting(screenRows(tc.screen)); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestClaudeWritingKeepsTheEnd(t *testing.T) {
	long := "● " + strings.Repeat("é", claudeWritingMaxBytes) + "\n  the end\n\n✻ Working… (1s)"
	got := claudeWriting(screenRows(long))
	if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "the end") || len(got) > claudeWritingMaxBytes+len("…") {
		t.Errorf("clipped: %d bytes, %q…", len(got), got[:12])
	}
}

// The prompt route reads the reply being written only for a client that
// asks for it (?writing=1, the PWA with its setting on).
func TestPromptRouteWriting(t *testing.T) {
	rows := strings.Split(fixtureScreen(t, "2.1.312-working-thinking"), "\n")
	for i, row := range rows {
		if strings.Contains(row, "Incubating") {
			rows = append(rows[:i], append([]string{"● Looking at it now", ""}, rows[i:]...)...)
			break
		}
	}
	f := newFakeWriter()
	f.screen = strings.Join(rows, "\n")
	mux := agentMux(f)
	read := func(q string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mux/panes/0/agent/prompt"+q, nil))
		var body map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
			t.Fatalf("GET prompt = %d %s", rec.Code, rec.Body)
		}
		a, _ := body["activity"].(map[string]any)
		if a == nil {
			t.Fatalf("no activity in %v", body)
		}
		return a
	}
	if a := read(""); a["writing"] != nil {
		t.Errorf("writing without asking = %v", a["writing"])
	}
	if a := read("?writing=1"); a["writing"] != "Looking at it now" {
		t.Errorf("writing = %v", a["writing"])
	}
	// The read without it, after one with it (the capture is shared): still none
	if a := read(""); a["writing"] != nil {
		t.Errorf("writing after asking = %v", a["writing"])
	}
}
