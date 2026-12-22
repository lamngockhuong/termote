package main

import (
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What Claude Code is writing, read off the same screen capture as its
// working line (agent_activity_line.go): the reply block it is drawing over
// that line, so the Chat view can show it before the transcript gets the
// block (a block is written there only once it is complete). Only the
// terminal is read: nothing is asked of Claude Code or of any service.
//
// A reply is a row at column 0 that starts with "● " (or "⏺ " on some
// systems), its wrapped and later rows indented under it. A tool call draws
// the same marker over its name ("● Bash(ls)", "● Read 2 files (ctrl+o to
// expand)", a described command "● Waiting 30 seconds · 5s") with "⎿" rows
// under it, and so does a background agent's notice ("Agent "…" finished"):
// neither is ever taken for a reply. The marker of a running call blinks, so
// a capture can find its head two columns in, after a blank row or at the
// top ("  Bash(sleep 25)"): that ends the block too. Messages queued while
// the turn works sit between the block and the working line, read as
// claudeQueued reads them; when the reader's message just sent sits among
// them (drawn alike but for its text's colour), the block over it is the
// last turn's and nothing is read.
//
// A reply longer than the pane has its head scrolled off: its rows are read
// from the top of the capture, the text starting with "…", only when the top
// row is a paragraph's, two columns in, and no row is on a background (the
// reader's message) or under a "⎿" (a tool's result, drawn from column 5:
// "      1 abc", "     --flag20" in testdata/claude/screens).
//
// Claude Code 2.1.353 draws its working line only until the reply starts
// streaming, then none until the line that ends the turn
// (testdata/claude/screens/2.1.353-streaming-reply*): with no line on the
// screen and the pane's status working, the block right over the input box
// is read by the same rules.

// claudeWritingMax bounds the text kept, its end: what is being written.
const (
	claudeWritingMaxBytes = 4000
	claudeWritingMaxRows  = 80
)

var (
	// claudeToolHeadRe: a tool call's head, its name then its arguments in
	// parentheses, closed on the row ("Bash(ls)", "mcp__x__y(…)",
	// "Write(/tmp/claude-1000/-home-lamngockhuo…/cr5.txt)"); a reply that
	// opens on a call ("useEffect(…) runs twice under StrictMode") goes on
	claudeToolHeadRe = regexp.MustCompile(`^[A-Za-z][\w.:-]*\(.*\)$`)
	// claudeCommandHeadRe: a described command, its description then how
	// long it has run ("Waiting 30 seconds using Python · 5s", "… · 2m 35s"),
	// the "⎿" row under it maybe not drawn yet
	claudeCommandHeadRe = regexp.MustCompile(` · \d+[hms](?: \d+[hms])*$`)
	// claudeToolSummaryRe: a folded group of calls ("Read 2 files (ctrl+o to
	// expand)", "Searched for 3 patterns, read 1 file (ctrl+o to expand)")
	claudeToolSummaryRe = regexp.MustCompile(`\(ctrl\+[a-z] to (?:expand|see)`)
	// claudeAgentNoticeRe: what Claude Code says of background agents with
	// the same marker, never a reply, its words after the name as recorded
	// in testdata/claude/screens ("Agent "Run the tests" finished · 27s",
	// "Agent "…" is waiting on its own background work", "5 background
	// agents launched (↓ to manage)"); a reply naming an agent stays
	claudeAgentNoticeRe = regexp.MustCompile(`^Agent "[^"]*" (?:finished|is waiting on its own background work)(?: · |$)|^\d+ background agents? launched\b`)
	// claudeUpdateLabelRe: the label drawn after a progress update, a
	// no-break space in it, which its transcript text does not have
	claudeUpdateLabelRe = regexp.MustCompile(`\s*·\x{00a0}summary$`)
)

// withWriting sets the reply being written on a screen read, for a client
// that asked for it (agent/prompt?writing=1: the PWA's Chat view with
// Settings → Chat → Show the reply being written on). Any other read
// leaves it out, and nothing of it is read.
//
// working: the pane's agent status says its turn works. Claude Code 2.1.353
// draws no working line under a reply it streams (only the line that ends
// the turn once it is over), so with no line on the screen the block right
// over the input box is read the same way while the status says so; the
// activity then carries only the text, no label of its own.
func withWriting(r *http.Request, sc agentScreen, working bool) agentScreen {
	if r.URL.Query().Get("writing") != "1" {
		return sc
	}
	switch {
	case sc.activity != nil && sc.activity.Background == "" && len(sc.workingAbove) > 0:
		a := *sc.activity
		a.Writing = claudeWriting(aboveRecap(sc.workingAbove))
		sc.activity = &a
	case sc.activity == nil && working && len(sc.lineless) > 0:
		if w := claudeWritingLineless(aboveRecap(sc.lineless)); w != "" {
			sc.activity = &AgentActivity{Writing: w}
		}
	}
	return sc
}

// claudeWriting reads the reply block right over the working line, in the
// rows above the input box. Empty when the nearest block is not a reply: a
// tool call, the reader's own message, or no working line.
func claudeWriting(above []screenLine) string {
	i := len(above) - 1
	// The working line: the first row at column 0 from the bottom (the
	// effort row and todo items under it are indented)
	for ; i >= 0; i-- {
		if atColumnZero(above[i]) {
			break
		}
	}
	if i < 0 || !claudeActivityRe.MatchString(strings.TrimRight(above[i].text, " ")) {
		return ""
	}
	return writingOver(above, i)
}

// claudeWritingLineless reads the reply block right over the input box, for
// a screen with no working line (a turn streaming its reply, Claude Code
// 2.1.353). Empty when the nearest block is not a reply: the line that ended
// the turn, a tool call, the reader's own message, or nothing.
func claudeWritingLineless(above []screenLine) string {
	return writingOver(above, len(above))
}

// writingOver reads the reply block over row end of the rows above the
// input box (the working line's, or their end when there is none): the
// messages queued under it passed over, the block up to the row at column 0
// that heads it, or its tail with the head scrolled off.
func writingOver(above []screenLine, end int) string {
	text := claudeUpdateLabelRe.ReplaceAllString(writingTextOver(above, end), "")
	return clipWritingStart(text, claudeWritingMaxBytes)
}

// claudeReplyLineless is claudeWritingLineless without its byte cap: the
// interrupt route compares two captures of a reply, and a cap that slides
// with every byte streamed would hide where the reply ends.
func claudeReplyLineless(above []screenLine) string {
	return writingTextOver(above, len(above))
}

// writingTextOver is writingOver's text before the byte cap.
func writingTextOver(above []screenLine, end int) string {
	// The messages queued under the block: read over
	if h := queueHintOver(above, end); h >= 0 {
		if out, top := claudeQueueOver(above, h); len(out) > 0 {
			if sentAmong(above[top:h]) {
				return "" // the reader's message just sent: the block over it is older
			}
			end = top
		}
	}
	// The block over it: indented rows up to the row at column 0 that heads it
	i := end - 1
	for ; i >= 0; i-- {
		if atColumnZero(above[i]) {
			break
		}
	}
	var rows []string
	cut := i < 0
	if cut {
		if !replyTail(above[:end]) {
			return ""
		}
	} else {
		head, ok := cutReplyMarker(strings.TrimRight(above[i].text, " "))
		if !ok || toolHead(head) {
			return ""
		}
		rows = []string{stripControl(head)}
	}
	for j := i + 1; j < end; j++ {
		row := stripControl(strings.TrimRight(above[j].text, " "))
		if strings.HasPrefix(strings.TrimSpace(row), "⎿") {
			return "" // a tool's result under its call
		}
		if (j == 0 || strings.TrimSpace(above[j-1].text) == "") && atColumnTwo(row) && toolHead(strings.TrimSpace(row)) {
			return "" // a call's head, its marker blinking off
		}
		rows = append(rows, strings.TrimPrefix(strings.TrimPrefix(row, " "), " "))
	}
	for len(rows) > 0 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	for len(rows) > 0 && strings.TrimSpace(rows[0]) == "" {
		rows = rows[1:] // blank rows at the top of the capture
	}
	if len(rows) > claudeWritingMaxRows {
		rows = rows[len(rows)-claudeWritingMaxRows:]
		cut = true
	}
	text := strings.Join(rows, "\n")
	if cut {
		text = "…" + text
	}
	return text
}

// toolHead: a block's head (its marker cut) that is a tool call's, a folded
// group of calls or a background agent's notice, never a reply.
func toolHead(head string) bool {
	return claudeToolHeadRe.MatchString(head) || claudeCommandHeadRe.MatchString(head) ||
		claudeToolSummaryRe.MatchString(head) || claudeAgentNoticeRe.MatchString(head)
}

// queueHintOver returns the row of the queue's hint right over row end,
// blank rows between, or -1.
func queueHintOver(above []screenLine, end int) int {
	for j := end - 1; j >= 0; j-- {
		t := strings.TrimSpace(above[j].text)
		if t == "" {
			continue
		}
		if claudeQueueHintRe.MatchString(t) {
			return j
		}
		break
	}
	return -1
}

// sentAmong: a "❯" row whose text is drawn in another colour than its
// marker, a message sent with nothing written under it yet, which Claude
// Code draws on the same background as the queue; a queued message is drawn
// in its marker's colour (every "❯" row with a background in
// testdata/claude/screens, dark and light themes).
func sentAmong(rows []screenLine) bool {
	for _, l := range rows {
		if strings.HasPrefix(l.text, "❯") && l.leadFg != l.bodyFg {
			return true
		}
	}
	return false
}

// atColumnTwo: a row whose text starts two columns in, where a reply's
// paragraphs are drawn (a tool's result starts at column 5).
func atColumnTwo(row string) bool {
	return len(row) > 2 && row[:2] == "  " && row[2] != ' '
}

// replyTail: the rows under a head scrolled off the top read as a reply's:
// the top one a paragraph's, none on a background (the reader's message).
// A row under a "⎿" is refused as it is read.
func replyTail(rows []screenLine) bool {
	top := true
	for _, l := range rows {
		if strings.TrimSpace(l.text) == "" {
			continue
		}
		if strings.TrimSpace(l.hl) != "" || top && !atColumnTwo(l.text) {
			return false
		}
		top = false
	}
	return !top
}

// stripControl drops control characters from a row (its newlines are the
// rows' own joins).
func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// cutReplyMarker returns the row after its reply marker.
func cutReplyMarker(row string) (string, bool) {
	for _, m := range []string{"● ", "⏺ "} {
		if rest, ok := strings.CutPrefix(row, m); ok {
			rest = strings.TrimSpace(rest)
			return rest, rest != ""
		}
	}
	return "", false
}

// clipWritingStart keeps the last max bytes of s, from a whole character.
func clipWritingStart(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[len(s)-max:]
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return "…" + s
}
