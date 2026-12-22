package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		"a reply opening on a call": {
			"● useEffect(...) chạy hai lần vì StrictMode\n  bật trong dev.\n\n✻ Working… (1s)",
			"useEffect(...) chạy hai lần vì StrictMode\nbật trong dev.",
		},
		"a described command, no result yet": {"● Waiting 30 seconds using Python · 5s\n\n· Architecting… (9s)", ""},
		"a described command, in minutes":    {"● Chờ 50 giây · 2m 35s\n\n✻ Working… (1s)", ""},
		"a reply naming a time":              {"● Builds take 5s · tests 9s more\n\n✻ Working… (1s)", "Builds take 5s · tests 9s more"},
		"a call's head, its marker off": {
			"● Reading the test now.\n\n  Bash(sleep 25)\n\n✻ Working… (1s)",
			"",
		},
		"a described command, its marker off": {
			"● Reading the test now.\n\n  Chờ 50 giây bằng Python · 10s\n\n✻ Working… (1s)",
			"",
		},
		"a paragraph opening on a call": {
			"● One\n\n  Next(paragraph) goes on\n\n✻ Working… (1s)",
			"One\n\nNext(paragraph) goes on",
		},
		"the head scrolled off": {
			"  tail of a long reply\n  - an item\n    its wrapped row\n\n  last row\n\n✻ Working… (1s)",
			"…tail of a long reply\n- an item\n  its wrapped row\n\nlast row",
		},
		"the head scrolled off, blank rows on top": {"\n\n  tail\n\n✻ Working… (1s)", "…tail"},
		"only blank rows":                          {"\n\n\n✻ Working… (1s)", ""},
		"a tool's result, its call scrolled off":   {"      12 +  added\n      13    kept\n\n✻ Working… (1s)", ""},
		"a result under its call, scrolled off":    {"  text\n  ⎿  done\n\n✻ Working… (1s)", ""},
		"a call's head on top, scrolled":           {"  Bash(ls)\n      out\n\n✻ Working… (1s)", ""},
		"a result on top, a paragraph under": {
			"     --flag20 --end\n  more\n\n✻ Working… (1s)",
			"",
		},
	}
	for name, tc := range cases {
		if got := claudeWriting(screenRows(tc.screen)); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

// The label Claude Code draws after a progress update is not in its
// transcript text; the same words in a reply (a plain space) stay.
func TestClaudeWritingDropsTheUpdateLabel(t *testing.T) {
	for screen, want := range map[string]string{
		"● Checking the docs. ·\u00a0summary\n\n✶ Brewing… (9s)":       "Checking the docs.",
		"● Checking the\n  docs.\n  ·\u00a0summary\n\n✶ Brewing… (9s)": "Checking the\ndocs.",
		"● Two parts: detail · summary\n\n✶ Brewing… (9s)":             "Two parts: detail · summary",
	} {
		var above []screenLine
		for _, row := range strings.Split(screen, "\n") {
			above = append(above, screenLine{text: row})
		}
		if got := claudeWriting(above); got != want {
			t.Errorf("%q: writing = %q, want %q", screen, got, want)
		}
	}
}

func TestClaudeWritingKeepsTheEnd(t *testing.T) {
	long := "● " + strings.Repeat("é", claudeWritingMaxBytes) + "\n  the end.\n\n✻ Working… (1s)"
	got := claudeWriting(screenRows(long))
	if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "the end.") || len(got) > claudeWritingMaxBytes+len("…") {
		t.Errorf("clipped: %d bytes, %q…", len(got), got[:12])
	}
}

// The rows of a reply longer than the pane: its last ones, from "…".
func TestClaudeWritingKeepsTheLastRows(t *testing.T) {
	var b strings.Builder
	b.WriteString("● head\n")
	for i := range claudeWritingMaxRows + 5 {
		fmt.Fprintf(&b, "  row %d\n", i)
	}
	b.WriteString("\n✻ Working… (1s)")
	got := claudeWriting(screenRows(b.String()))
	want := "…row 5\n"
	if !strings.HasPrefix(got, want) || !strings.HasSuffix(got, fmt.Sprintf("row %d", claudeWritingMaxRows+4)) || strings.Count(got, "\n") != claudeWritingMaxRows-1 {
		t.Errorf("got %q", got)
	}
}

// The reader's message whose "❯" row scrolled off, drawn on a background
func TestClaudeWritingReaderMessageScrolledOff(t *testing.T) {
	above := []screenLine{{text: "  the rest of my message", hl: "xxxxxxxxxx"}, {}, {text: "✻ Working… (1s)"}}
	if got := claudeWriting(above); got != "" {
		t.Errorf("got %q", got)
	}
}

// The recorded screens: the poem in "2.1.312-working-hooks-stop-tokens" is
// longer than the pane, its head scrolled off; no other shows a reply over
// its working line.
func TestClaudeWritingRecorded(t *testing.T) {
	files, err := os.ReadDir(filepath.Join("testdata", "claude", "screens"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(f.Name(), ".txt")
		sc := readScreen(t, name)
		got := claudeWriting(aboveRecap(sc.workingAbove))
		if name == "2.1.312-working-hooks-stop-tokens" {
			if !strings.HasPrefix(got, "…lá vàng rơi xuống, chẳng ai nghe tiếng.\n") || !strings.HasSuffix(got, "\nvà mùa thu trong tim thôi đã chín vàng.") {
				t.Errorf("%s: writing = %q", name, got)
			}
		} else if got != "" {
			t.Errorf("%s: writing = %q, want none", name, got)
		}
	}
}

// replaceRows swaps the row of a recorded screen holding from, and the n-1
// rows under it, for rows.
func replaceRows(t *testing.T, screen, from string, n int, rows ...string) string {
	t.Helper()
	lines := strings.Split(screen, "\n")
	for i, l := range lines {
		if strings.Contains(l, from) {
			return strings.Join(append(append(append([]string{}, lines[:i]...), rows...), lines[i+n:]...), "\n")
		}
	}
	t.Fatalf("no row with %q", from)
	return ""
}

// Messages queued while the turn works sit between the reply and the working
// line: the reply over them is read; the reader's own message is not one.
func TestClaudeWritingOverTheQueue(t *testing.T) {
	const reply = "\x1b[49m● Đang chờ lệnh chạy xong,"
	cases := []struct {
		name, screen, want string
	}{
		{
			// Two queued messages, one of several rows, the hint "⎿  Queued · …"
			"two queued",
			replaceRows(t, fixtureScreen(t, "2.1.332-working-queued-two"), "Chờ 50 giây bằng Python", 3, reply, "  rồi trả lời."),
			"Đang chờ lệnh chạy xong,\nrồi trả lời.",
		},
		{
			// The hint alone ("ctrl+x ctrl+s to send now", 2.1.310)
			"one queued",
			replaceRows(t, fixtureScreen(t, "2.1.310-working-queued"), "Bash", 2, reply),
			"Đang chờ lệnh chạy xong,",
		},
		{
			// A message cut to its first row and "… +2 lines"
			"collapsed",
			reply + "\n\n" + fixtureScreen(t, "2.1.332-working-queued-collapsed"),
			"Đang chờ lệnh chạy xong,",
		},
		{
			// The reader's message right over the queue
			"the reader's message",
			replaceRows(t, fixtureScreen(t, "2.1.332-working-queued-two"), "Chờ 50 giây bằng Python", 4),
			"",
		},
		{
			"the reader's message just sent",
			// The reader's message just sent, nothing written under it, a
			// message queued after it: the reply over them is the last turn's
			replaceRows(t, fixtureScreen(t, "2.1.332-working-queued-two"), "Chờ 50 giây bằng Python", 4,
				reply, "", "\x1b[38;5;246m\x1b[48;5;237m❯ \x1b[38;5;231mA, sent just now\x1b[39m", "\x1b[49m"),
			"",
		},
		{
			// A tool's call over the queue, as recorded
			"a call",
			fixtureScreen(t, "2.1.332-working-queued-two"),
			"",
		},
	}
	for _, tc := range cases {
		sc := readClaudeScreen(tc.screen)
		if len(sc.queued) == 0 {
			t.Fatalf("%s: no queue read", tc.name)
		}
		if got := claudeWriting(aboveRecap(sc.workingAbove)); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	// A hint with no message over it is no queue: its "⎿" row ends the read
	above := screenRows("● Done\n\n  ⎿  Queued · ctrl+x ctrl+s to send now\n\n✻ Working… (1s)")
	if got := claudeWriting(above); got != "" {
		t.Errorf("a hint alone: got %q", got)
	}
}

// Every "❯" row on a background in the recorded screens: a queued message's
// text in its marker's colour, a sent one's in another, in both themes.
func TestMessageColoursRecorded(t *testing.T) {
	files, err := os.ReadDir(filepath.Join("testdata", "claude", "screens"))
	if err != nil {
		t.Fatal(err)
	}
	queued, sent := 0, 0
	for _, f := range files {
		lines := parseScreen(fixtureScreen(t, strings.TrimSuffix(f.Name(), ".txt")))
		top, h := len(lines), len(lines)
		for i := len(lines) - 1; i >= 0; i-- {
			if claudeQueueHintRe.MatchString(strings.TrimSpace(lines[i].text)) {
				_, top = claudeQueueOver(lines, i)
				h = i
				break
			}
		}
		for i, l := range lines {
			if !strings.HasPrefix(l.text, "❯ ") || strings.TrimSpace(l.hl) == "" || len(strings.TrimSpace(l.text)) < 3 {
				continue
			}
			inQueue := i >= top && i < h
			if inQueue {
				queued++
			} else {
				sent++
			}
			if sentAmong([]screenLine{l}) == inQueue {
				t.Errorf("%s row %d %q: lead %q, body %q", f.Name(), i, l.text, l.leadFg, l.bodyFg)
			}
		}
	}
	if queued < 4 || sent < 200 {
		t.Errorf("read %d queued and %d sent messages", queued, sent)
	}
}

// The colour of a row's first character and of the one after its first word
func TestScreenLineColours(t *testing.T) {
	for _, tc := range []struct{ row, lead, body string }{
		{"\x1b[33m❯ \x1b[38;2;1;2;3mtext", "33", "38;2;1;2;3"},
		{"\x1b[38;5;246m❯ text\x1b[39m more", "38;5;246", "38;5;246"},
		{"\x1b[38:5:246m❯ \x1b[39mtext", "38:5:246", ""},
		{"  \x1b[31mone", "31", ""},
	} {
		l := parseScreen(tc.row)[0]
		if l.leadFg != tc.lead || l.bodyFg != tc.body {
			t.Errorf("%q: lead %q, body %q", tc.row, l.leadFg, l.bodyFg)
		}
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

// Claude Code 2.1.353 draws no working line under a reply it streams: the
// block right over the input box is read instead, refused as claudeWriting
// refuses it.
func TestClaudeWritingLineless(t *testing.T) {
	cases := map[string]struct{ screen, want string }{
		"a reply being written": {
			"❯ Fix the test\n\n● I'll read the failing test first, then the\n  helper it calls.\n\n",
			"I'll read the failing test first, then the\nhelper it calls.",
		},
		"the head scrolled off":        {"  tail of a long reply\n\n  last row\n\n", "…tail of a long reply\n\nlast row"},
		"the line that ended the turn": {"● The answer\n\n✻ Sautéed for 4s · done 4:34 AM", ""},
		"the reader's message":         {"● Done before\n\n❯ Now do this\n", ""},
		"a tool call":                  {"● Bash(go test ./...)\n  ⎿  Running…\n", ""},
		"a tool call, no result":       {"● Read(server/main.go)\n", ""},
		"a tool's result, scrolled":    {"  text\n  ⎿  done\n", ""},
		"only blank rows":              {"\n\n\n", ""},
		"nothing":                      {"", ""},
	}
	for name, tc := range cases {
		if got := claudeWritingLineless(screenRows(tc.screen)); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

// The recorded 2.1.353 screens of a reply streaming with no working line
// under it, its head on the screen and scrolled off; once the turn is over,
// the line that ends it is no reply.
func TestClaudeWritingLinelessRecorded(t *testing.T) {
	cases := []struct{ name, start, end string }{
		{"2.1.353-streaming-reply", "Lịch sử của trình soạn thảo văn bản\n\nTrình soạn thảo văn bản gắn bó", "\ncả chồng thẻ."},
		{"2.1.353-streaming-reply-scrolled", "…Đầu thập niên 1960, tại MIT, Dan Murphy", "TextEdit trên Mac cũng theo tinh thần tương tự. Sự phân tách này làm"},
		{"2.1.353-done-reply", "", ""},
	}
	for _, tc := range cases {
		sc := readScreen(t, tc.name)
		if sc.activity != nil || len(sc.workingAbove) != 0 {
			t.Errorf("%s: activity %+v", tc.name, sc.activity)
		}
		got := claudeWritingLineless(aboveRecap(sc.lineless))
		if tc.start == "" && got != "" || !strings.HasPrefix(got, tc.start) || !strings.Contains(got, tc.end) {
			t.Errorf("%s: writing = %q", tc.name, got)
		}
	}
}

// The prompt route reads a reply with no working line under it only while
// the pane's status says its turn works, the activity then without a label.
func TestPromptRouteWritingLineless(t *testing.T) {
	read := func(status, q string) map[string]any {
		t.Helper()
		f := newFakeWriter()
		f.session.Status = status
		f.screen = fixtureScreen(t, "2.1.353-streaming-reply")
		rec := httptest.NewRecorder()
		agentMux(f).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mux/panes/0/agent/prompt"+q, nil))
		var body map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
			t.Fatalf("GET prompt = %d %s", rec.Code, rec.Body)
		}
		a, _ := body["activity"].(map[string]any)
		return a
	}
	if a := read("idle", "?writing=1"); a != nil {
		t.Errorf("idle: activity = %v", a)
	}
	if a := read("working", ""); a != nil {
		t.Errorf("working, without asking: activity = %v", a)
	}
	a := read("working", "?writing=1")
	if w, _ := a["writing"].(string); !strings.HasPrefix(w, "Lịch sử của trình soạn thảo văn bản\n") || a["label"] != "" {
		t.Errorf("working: activity = %v", a)
	}
}
