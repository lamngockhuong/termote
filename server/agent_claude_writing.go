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
// expand)") with "⎿" rows under it, and so does a background agent's notice
// ("Agent "…" finished"): neither is ever taken for a reply.

// claudeWritingMax bounds the text kept, its end: what is being written.
const (
	claudeWritingMaxBytes = 4000
	claudeWritingMaxRows  = 80
)

var (
	// claudeToolHeadRe: a tool call's head, its name then "(" ("Bash(ls)",
	// "mcp__x__y(…)", "Update(file)")
	claudeToolHeadRe = regexp.MustCompile(`^[A-Za-z][\w.:-]*\(`)
	// claudeToolSummaryRe: a folded group of calls ("Read 2 files (ctrl+o to
	// expand)", "Searched for 3 patterns, read 1 file (ctrl+o to expand)")
	claudeToolSummaryRe = regexp.MustCompile(`\(ctrl\+[a-z] to (?:expand|see)`)
	// claudeAgentNoticeRe: what Claude Code says of background agents with
	// the same marker, never a reply, its words after the name as recorded
	// in testdata/claude/screens ("Agent "Run the tests" finished · 27s",
	// "Agent "…" is waiting on its own background work", "5 background
	// agents launched (↓ to manage)"); a reply naming an agent stays
	claudeAgentNoticeRe = regexp.MustCompile(`^Agent "[^"]*" (?:finished|is waiting on its own background work)(?: · |$)|^\d+ background agents? launched\b`)
)

// withWriting sets the reply being written on a screen read, for a client
// that asked for it (agent/prompt?writing=1: the PWA's Chat view with
// Settings → Chat → Show the reply being written on). Any other read
// leaves it out, and nothing of it is read.
func withWriting(r *http.Request, sc agentScreen) agentScreen {
	if r.URL.Query().Get("writing") != "1" || sc.activity == nil || sc.activity.Background != "" || len(sc.workingAbove) == 0 {
		return sc
	}
	a := *sc.activity
	a.Writing = claudeWriting(aboveRecap(sc.workingAbove))
	sc.activity = &a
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
	end := i
	// The block over it: indented rows up to the row at column 0 that heads it
	for i--; i >= 0; i-- {
		if atColumnZero(above[i]) {
			break
		}
	}
	if i < 0 {
		return ""
	}
	head, ok := cutReplyMarker(strings.TrimRight(above[i].text, " "))
	if !ok || claudeToolHeadRe.MatchString(head) || claudeToolSummaryRe.MatchString(head) || claudeAgentNoticeRe.MatchString(head) {
		return ""
	}
	rows := []string{stripControl(head)}
	for _, l := range above[i+1 : end] {
		row := stripControl(strings.TrimRight(l.text, " "))
		if strings.HasPrefix(strings.TrimSpace(row), "⎿") {
			return "" // a tool's result under its call
		}
		rows = append(rows, strings.TrimPrefix(strings.TrimPrefix(row, " "), " "))
	}
	for len(rows) > 0 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	if len(rows) > claudeWritingMaxRows {
		rows = rows[len(rows)-claudeWritingMaxRows:]
	}
	return clipWritingStart(strings.Join(rows, "\n"), claudeWritingMaxBytes)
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
