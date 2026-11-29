package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The queued messages read off every recorded screen: none but on the
// screens that show a queue. "2.1.332-working-queued-two" was recorded from
// Claude Code 2.1.332 and "0.172.0-queued-two" from Codex 0.172.0 in tmux
// (capture-pane -p -e, 100 columns, paths sanitised): a short message and a
// pasted one of three lines that wraps. "2.1.332-working-queued-collapsed"
// is the same Claude Code at 59 columns, where it cuts the pasted one.
func TestQueuedRecorded(t *testing.T) {
	long := "second queued message, a long one that wraps past the edge of the pane because it keeps going"
	want := map[string][]string{
		"claude/2.1.310-working-queued": {"second message while working"},
		"claude/2.1.332-working-queued-two": {
			"first queued message",
			long + " and going on with a second line - and a bullet",
		},
		// A narrow pane: the pasted message's first row and "… +2 lines"
		"claude/2.1.332-working-queued-collapsed": {"queued for claude one", "queued two, with …"},
		"codex/0.164.0-queued-followup":           {"Run the shell command: sleep 25. Then reply with just: done"},
		// Codex shows three rows of a message, then "…"
		"codex/0.172.0-queued-two": {"first queued message", long + " and going on with a second line …"},
	}
	seen := 0
	for _, agent := range []string{"claude", "codex"} {
		dir := filepath.Join("testdata", agent, "screens")
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			name := agent + "/" + strings.TrimSuffix(f.Name(), ".txt")
			b, err := os.ReadFile(filepath.Join(dir, f.Name()))
			if err != nil {
				t.Fatal(err)
			}
			got := readAgentScreen(agent, string(b)).queued
			if w, ok := want[name]; ok {
				seen++
				if !reflect.DeepEqual(got, w) {
					t.Errorf("%s: queued = %q, want %q", name, got, w)
				}
			} else if got != nil {
				t.Errorf("%s: queued = %q, want none", name, got)
			}
		}
	}
	if seen != len(want) {
		t.Errorf("read %d of the %d screens with a queue", seen, len(want))
	}
}

// A message sent with nothing under it yet sits right above the queue, on
// the same background: it is read as queued too (the client leaves out one
// the transcript has). The turn's output above it ends the list.
func TestClaudeQueuedStopsAtOutput(t *testing.T) {
	bg, end := "\x1b[48;5;237m", "\x1b[49m"
	screen := strings.Join([]string{
		"● Bash(ls)",
		"  ⎿  a.txt",
		bg + "❯ sent just now",
		"",
		"❯ queued one",
		"  wrapped",
		end + "  ⎿  Queued · ctrl+enter to send now",
	}, "\n")
	got := claudeQueued(parseScreen(screen))
	want := []string{"sent just now", "queued one wrapped"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("queued = %q, want %q", got, want)
	}
	// An indented row without a background is output, not a message
	screen = strings.Join([]string{
		"❯ earlier",
		"  output row",
		bg + "❯ queued",
		end + "  ⎿  Queued · ctrl+enter to send now",
	}, "\n")
	if got := claudeQueued(parseScreen(screen)); !reflect.DeepEqual(got, []string{"queued"}) {
		t.Errorf("queued = %q, want [queued]", got)
	}
	// A row at column 0 on the background that is no message ends it too
	screen = strings.Join([]string{
		bg + "something else",
		"❯ queued",
		end + "  ⎿  Queued · ctrl+enter to send now",
	}, "\n")
	if got := claudeQueued(parseScreen(screen)); !reflect.DeepEqual(got, []string{"queued"}) {
		t.Errorf("queued = %q, want [queued]", got)
	}
}

// Rows under Codex's header that are not under a "↳" row are skipped, and
// a row at column 0 ends the list.
func TestCodexQueuedEdges(t *testing.T) {
	faint, end := "\x1b[2m", "\x1b[0m"
	rows := parseScreen(strings.Join([]string{
		faint + "    stray" + end,
		faint + "  ↳ one" + end,
		"",
		"next",
		faint + "  ↳ two" + end,
	}, "\n"))
	if got := codexQueued(rows); !reflect.DeepEqual(got, []string{"one"}) {
		t.Errorf("queued = %q, want [one]", got)
	}
}

// The prompt route sends the queue with the screen read, to a view-only
// client too, and leaves the field out without one.
func TestPromptRouteQueued(t *testing.T) {
	f := newFakeWriter()
	f.screen = fixtureScreen(t, "2.1.310-working-queued")
	mux := agentMux(f)
	read := func(r *http.Request) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		var body map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
			t.Fatalf("GET prompt = %d %s", rec.Code, rec.Body)
		}
		return body
	}
	get := func() *http.Request {
		return httptest.NewRequest(http.MethodGet, "/api/mux/panes/0/agent/prompt", nil)
	}
	want := []any{"second message while working"}
	if b := read(get()); !reflect.DeepEqual(b["queued"], want) {
		t.Errorf("body = %v", b)
	}
	r := get()
	r = r.WithContext(withAuth(r.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
	if b := read(r); !reflect.DeepEqual(b["queued"], want) {
		t.Errorf("view-only body = %v", b)
	}
	f.setScreen(boxScreen(""))
	time.Sleep(agentCacheTTL)
	if b := read(get()); func() bool { _, ok := b["queued"]; return ok }() {
		t.Errorf("idle body = %v, want no queue", b)
	}
}
