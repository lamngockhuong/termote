package main

import (
	"regexp"
	"strings"
)

// The messages an agent holds in its queue while it works, read off its
// screen: a message queued is in no transcript until the agent takes it, so
// the screen is the only place that shows it waiting, whoever sent it (the
// chat composer, `termote agents send`, the terminal).

// claudeQueueHintRe is the row under Claude Code's last queued message:
// "⎿  Queued · ctrl+x ctrl+s to send now" (2.1.332; "ctrl+enter" with
// another key binding), "ctrl+x ctrl+s to send now" alone (2.1.310).
var claudeQueueHintRe = regexp.MustCompile(`^(?:⎿\s+)?(?:Queued · )?[\w+ -]+ to send now$`)

// claudeQueueMoreRe is the row Claude Code shows under the first row of a
// message of several lines when the pane has no room for them all ("… +2
// lines"), drawn off the background.
var claudeQueueMoreRe = regexp.MustCompile(`^… \+\d+ lines?$`)

// claudeQueued reads the queued messages above the working line: blocks of a
// "❯" row and its indented rows, drawn on a background, blank rows between
// them, the hint row under the last. The row above the first block is not on
// a background (the turn's output). A message sent with nothing written
// under it yet sits there too, as its text is drawn the same way; the
// client leaves out a queued message the transcript already has. Rows are
// joined by a space, as a draft's are: a wrapped row and a line the user
// broke look the same on the screen. A message cut short ends in "…".
func claudeQueued(lines []screenLine) []string {
	h := -1
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-claudeMaxDialogRows; i-- {
		if claudeQueueHintRe.MatchString(strings.TrimSpace(lines[i].text)) {
			h = i
			break
		}
	}
	if h < 0 {
		return nil
	}
	out, _ := claudeQueueOver(lines, h)
	return out
}

// claudeQueueOver reads the queued messages over the hint row h, and the
// first row of the topmost one (h when there is none).
func claudeQueueOver(lines []screenLine, h int) (out []string, top int) {
	top = h
	var rows []string
scan:
	for i := h - 1; i >= 0; i-- {
		l := lines[i]
		t := strings.TrimSpace(l.text)
		switch {
		case t == "":
			continue
		case strings.HasPrefix(l.text, " ") && claudeQueueMoreRe.MatchString(t):
			// The rest of the message, cut: kept as "…" at its end
			rows = append([]string{"…"}, rows...)
		case strings.TrimSpace(l.hl) == "":
			break scan // not on a background: the queue starts below
		case strings.HasPrefix(l.text, "❯"):
			rows = append([]string{strings.TrimSpace(strings.TrimPrefix(t, "❯"))}, rows...)
			out = append([]string{strings.Join(rows, " ")}, out...)
			rows, top = nil, i
		case strings.HasPrefix(l.text, " "):
			rows = append([]string{t}, rows...)
		default:
			break scan
		}
	}
	return out, top
}

// codexQueued reads the rows under Codex's "Queued follow-up inputs" header:
// each message on a "↳" row, its wrapped rows indented under it, faint; Codex
// shows three rows of each at most and a "…" row for the rest, kept at the
// end of its text. The key hint under them ("shift+← edit last queued
// message") is not faint, which ends the list.
func codexQueued(rows []screenLine) []string {
	var out []string
	for _, l := range rows {
		t := strings.TrimSpace(l.text)
		if t == "" {
			continue
		}
		if strings.TrimSpace(l.solid) != "" || !strings.HasPrefix(l.text, " ") {
			break
		}
		if rest, ok := strings.CutPrefix(t, "↳"); ok {
			out = append(out, strings.TrimSpace(rest))
		} else if len(out) > 0 {
			out[len(out)-1] += " " + t
		}
	}
	return out
}
