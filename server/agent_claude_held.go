package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// The dialog Claude Code (2.1.358) opens when another Claude Code session
// sent this one a message it does not deliver by itself: the sender, the
// message between two dashed rows and two options without numbers, to drop
// the message or to deliver it. The sender's name and the message are another
// agent's words, so the dialog is read from its edges in: the footer and the
// options at the bottom, then the rows at column 0, which Claude Code draws
// alone (it indents every row of text). Its status stays idle or done while
// the dialog shows.
//
// Delivering is the user's alone (mayDeliver), and the option to always
// deliver (a shortcut in the footer) is offered nowhere.

const (
	heldTitle = "Held message from another session"
	// heldFrom starts the paragraph that names the sender.
	heldFrom = "Another Claude session sent a message: from "
	// heldHeader is the row over the message.
	heldHeader = "Message body (this is what will be delivered):"
	// heldShortcut is the footer's hint no other dialog has.
	heldShortcut = " to always deliver ›"
	// heldAlways starts the titles of the dialogs that shortcut opens.
	heldAlways = "Always deliver "
	// heldFooterRows and heldLabelRows bound how many rows a narrow pane
	// wraps the footer and an option onto.
	heldFooterRows = 4
	heldLabelRows  = 6
)

// heldOptionLabels are the options, in the order drawn: 1 drops the message,
// 2 delivers it.
var heldOptionLabels = [...]string{"Deny — drop it and tell the sender it was declined", "Deliver this message to Claude"}

// heldReasons are why Claude Code holds a message, in its words: a paragraph
// that is none of them may be the sender's.
var heldReasons = []string{
	"The sending session's permission mode class doesn't match this session's, so it wasn't delivered automatically.",
	"This session's permission mode could not be determined.",
	"The sender did not attest its permission mode, and this session bypasses permission prompts.",
	`Your "crossSessionInbound" setting is "hold".`,
	`This repository's settings set "crossSessionInbound" to "hold" (your own "accept" cannot override a repo tightening).`,
	`A settings file has an unrecognized "crossSessionInbound" value (see the settings warning), so messages are held while it is present.`,
	"This session is not prompting for permissions.",
	`Your organization's managed settings set "crossSessionInbound" to "hold".`,
}

// heldCutMarks are what Claude Code writes in a message it does not show
// whole, without spaces (a narrow pane wraps them anywhere).
var heldCutMarks = []string{"charstotal", "fullbodywillbedelivered", "truncatedfordisplay", "notshowninpreview"}

// HeldMessage is what a held card says beside the message, its Body.
type HeldMessage struct {
	// From: the sender's address and the name it claims, plain text.
	From string `json:"from"`
	// Reason: why Claude Code held it, one of heldReasons, or empty.
	Reason string `json:"reason,omitempty"`
	// Truncated: Claude Code shows only a part of the message, and delivers
	// all of it.
	Truncated bool `json:"truncated,omitempty"`
	// Deliver: the client that reads the card may deliver the message.
	Deliver bool `json:"deliver,omitempty"`
}

// findHeldDialog reads that dialog. It goes before every other reading of the
// screen: a message can draw an input box or a dialog of its own. ok is false
// when the screen's last rows are not the dialog's; when they are but the
// rest is not read whole (its top above the screen), the card is one to
// answer in the terminal.
func findHeldDialog(lines []screenLine) (sc agentScreen, ok bool) {
	footer, own := heldFooter(lines)
	if footer < 0 {
		return agentScreen{}, false
	}
	options, pointer := heldOptions(lines[:footer])
	if options < 0 && !own {
		return agentScreen{}, false
	}
	p := &AgentPrompt{Kind: "unsupported", Title: heldTitle, Cut: true, heldMessage: true}
	top := -1
	if options >= 0 {
		for i := options - 1; i >= 0 && i >= footer-claudeMaxDialogRows; i-- {
			if isEdgeRule(lines[i]) {
				top = i
				break
			}
		}
	}
	if top >= 0 && pointer > 0 && readHeld(p, lines[top+1:options]) {
		p.Kind, p.arrowSelect, p.pointer = "held", true, pointer
		for i, l := range heldOptionLabels {
			p.Options = append(p.Options, PromptOption{Index: i + 1, Label: l, Grants: i == 1})
		}
	}
	return agentScreen{sig: dialogSig(lines[max(top, 0):]), prompt: p}, true
}

// heldFooter is the row the dialog footer at the bottom starts on, -1 when
// there is none, and whether it is this dialog's own (heldShortcut).
func heldFooter(lines []screenLine) (row int, own bool) {
	n := len(lines)
	joined := ""
	for k := 1; k <= heldFooterRows && k <= n; k++ {
		t := strings.TrimSpace(lines[n-k].text)
		if t == "" {
			break
		}
		joined = strings.TrimSpace(t + " " + joined)
		if strings.Contains(joined, heldShortcut) && isLowerFooter(joined) {
			return n - k, true
		}
	}
	switch {
	case n > 0 && isDialogFooter(lines[n-1].text):
		return n - 1, false
	case n > 1 && wrappedFooter(lines[n-2].text, lines[n-1].text):
		return n - 2, false
	}
	return -1, false
}

// heldOptions reads the two options as the last rows with text: the row the
// first one starts on, -1 when they are not there, and the option under the
// pointer, 0 when that is not known.
func heldOptions(lines []screenLine) (row, pointer int) {
	end := len(lines)
	for i := len(heldOptionLabels) - 1; i >= 0; i-- {
		for end > 0 && strings.TrimSpace(lines[end-1].text) == "" {
			end--
		}
		start, pointed := heldOption(lines[:end], heldOptionLabels[i])
		if start < 0 {
			return -1, 0
		}
		if pointed && pointer != 0 {
			return start, 0
		}
		if pointed {
			pointer = i + 1
		}
		end = start
	}
	return end, pointer
}

// heldOption finds label as the last rows, wrapped or not: the row it starts
// on, or -1, and whether the pointer is before it.
func heldOption(lines []screenLine, label string) (row int, pointed bool) {
	want, got := withoutSpaces(label), ""
	for k := 1; k <= heldLabelRows && k <= len(lines); k++ {
		l := lines[len(lines)-k]
		if atColumnZero(l) || l.text == "" {
			break
		}
		got = withoutSpaces(l.text) + got
		if got == want || got == "❯"+want {
			return len(lines) - k, got != want
		}
	}
	return -1, false
}

func withoutSpaces(s string) string { return strings.Join(strings.Fields(s), "") }

// readHeld fills p from the rows between the dialog's top edge and its
// options, and reports whether they are the dialog's: its title, the
// sender's paragraphs, heldHeader, and the message between the only two rows
// that start at column 0, both dashed.
func readHeld(p *AgentPrompt, rows []screenLine) bool {
	var edges []int
	for i, l := range rows {
		if !atColumnZero(l) {
			continue
		}
		if !isDashedRule(l.text) {
			return false
		}
		edges = append(edges, i)
	}
	if len(edges) != 2 {
		return false
	}
	head := heldParagraphs(rows[:edges[0]])
	n := len(head)
	if n < 3 || head[0] != heldTitle || head[n-1] != heldHeader {
		return false
	}
	held := &HeldMessage{Deliver: true}
	from := head[1 : n-1]
	if last := len(from) - 1; last > 0 && slices.Contains(heldReasons, from[last]) {
		held.Reason, from = from[last], from[:last]
	}
	held.From = strings.TrimPrefix(strings.Join(from, "\n"), heldFrom)
	p.Body = heldBodyText(rows[edges[0]+1 : edges[1]])
	for _, mark := range heldCutMarks {
		held.Truncated = held.Truncated || strings.Contains(withoutSpaces(p.Body), mark)
	}
	p.Cut, p.Held = held.Truncated, held
	return true
}

// heldParagraphs joins the rows of each paragraph, blank rows apart.
func heldParagraphs(rows []screenLine) []string {
	var out []string
	open := false
	for _, l := range rows {
		t := strings.TrimSpace(l.text)
		switch {
		case t == "":
			open = false
		case open:
			out[len(out)-1] += " " + t
		default:
			out, open = append(out, t), true
		}
	}
	return out
}

// heldBodyText is the message as shown, without the bar Claude Code draws at
// the start of every row of one it cuts.
func heldBodyText(rows []screenLine) string {
	var text []string
	barred := true
	for _, l := range rows {
		t := strings.TrimSpace(l.text)
		text = append(text, t)
		barred = barred && (t == "" || strings.HasPrefix(t, "│"))
	}
	if barred {
		for i, t := range text {
			text[i] = strings.TrimSpace(strings.TrimPrefix(t, "│"))
		}
	}
	body := strings.Join(text, "\n")
	if withoutSpaces(body) == "" {
		return ""
	}
	return strings.Trim(body, "\n")
}

// notAlwaysDeliver leaves a dialog that turns on delivering every held
// message (heldAlways) to the terminal, whatever its options look like.
func notAlwaysDeliver(p *AgentPrompt) *AgentPrompt {
	if !strings.HasPrefix(p.Title, heldAlways) {
		return p
	}
	return &AgentPrompt{Kind: "unsupported", Title: p.Title, Body: p.Body, heldMessage: true}
}

// screenOnly: a dialog Claude Code's status does not report, so only the
// screen says the agent waits: a menu, or a held message.
func (p *AgentPrompt) screenOnly() bool { return p != nil && (p.menu || p.heldMessage) }

// mayDeliver: r may deliver a held message: a browser signed in as the user
// (canGrant), never the CLI, Basic auth or a server without sign-in, which
// cannot tell the user from an agent that would deliver its own message.
func mayDeliver(r *http.Request) bool { return canGrant(r) }

// heldFor is card p as r may read it. The CLI, which an agent runs, gets no
// word of the message or its sender: reading it there would deliver it.
func heldFor(r *http.Request, p *AgentPrompt) *AgentPrompt {
	if p == nil || p.Held == nil {
		return p
	}
	out := *p
	if cliRequest(r) {
		out.Body, out.Held = "", nil
		return &out
	}
	held := *p.Held
	held.Deliver = held.Deliver && mayDeliver(r)
	out.Held = &held
	return &out
}

// heldFailure is err with the dialog it names, the one on the screen now, as
// r may read it (heldFor).
func heldFailure(r *http.Request, err error) error {
	var f *agentFailure
	if !errors.As(err, &f) || f.prompt == nil {
		return err
	}
	out := *f
	out.prompt = heldFor(r, f.prompt)
	return &out
}

// errAnswerDeliverRefused: a client other than the user's browser chose to
// deliver a held message.
var errAnswerDeliverRefused = fail(http.StatusForbidden, "answer_always_refused",
	"only the user delivers a held message, in the PWA signed in or in the terminal")

// errHeldSameDialog: a held message was answered and the same dialog still
// shows. The same message sent twice opens a second dialog that reads the
// same at once, and Claude Code writes nothing when one is refused, so that
// is not told from the first one still open.
func errHeldSameDialog() *agentFailure {
	return fail(http.StatusBadGateway, "held_same_dialog",
		"the answer was sent; an identical dialog shows now: a second message, or the first one not closed yet")
}

// deliversChoice: choice names the option of p that delivers its message.
func deliversChoice(p AgentPrompt, choice json.RawMessage) bool {
	return p.Kind == "held" && grantsChoice(p, choice)
}
