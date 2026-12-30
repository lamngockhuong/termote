package main

import (
	"errors"
	"slices"
	"strings"
)

// What a blocked agent waits for, in a few words for its overview card: the
// kind of dialog, the tool that asks and what it asks about. It is read off
// the same capture and the same requests as the dialog's card
// (handlePrompt), and is only a summary: nothing is answered from it.

// waitingTextMax runes of the command, file or question are sent.
const waitingTextMax = 200

// overviewWaiting is what a card says its agent waits for.
type overviewWaiting struct {
	Kind string `json:"kind"` // permission | question | trust | held | other
	// Tool: the tool a permission dialog names (Bash, Edit), or the dialog's
	// own header when Termote does not know the tool.
	Tool string `json:"tool,omitempty"`
	// Text: the command or file, the question, or the folder to trust, on
	// one line; empty when the dialog may not show the whole of it.
	Text string `json:"text,omitempty"`
}

// paneWaiting is what the dialog open in the pane waits for, for a full
// client and for a view-only one, whose summary is made from the card it may
// read (viewCard): the tool, never the command or the file. Both are nil when
// no dialog can be read. It issues no promptId and records nothing.
func (a *agentAPI) paneWaiting(paneID string) (full, view *overviewWaiting) {
	p, screen := a.openDialog(paneID)
	if p == nil {
		return nil, nil
	}
	return waitingOf(*p, screen), waitingOf(*viewCard(*p), "")
}

// openDialog is the dialog the prompt route would show for the pane, and the
// screen it was read off (empty when it came from elsewhere).
func (a *agentAPI) openDialog(paneID string) (*AgentPrompt, string) {
	wr, ok := a.m.(agentWriter)
	if !ok || a.loc == nil {
		return nil, ""
	}
	s, err := a.session(paneID)
	starting := false
	if errors.Is(err, errNoAgentSession) {
		if s, starting = a.startingSession(paneID); starting {
			err = nil
		}
	}
	if err != nil || !agentTakesInput(s.Agent) {
		return nil, ""
	}
	if s.Agent == "opencode" {
		// A read that fails is logged by the prompt route.
		read, _ := readOpencodePrompt(s)
		return read.prompt, ""
	}
	screen, err := a.captureScreen(wr, paneID, s)
	if err != nil {
		return nil, ""
	}
	p := readAgentScreen(s.Agent, screen).prompt
	if starting {
		if p != nil && p.Kind != "trust" {
			p = nil
		}
		return p, screen
	}
	// As handlePrompt: a question held for the hook goes before the screen's,
	// unless the screen shows a dialog that hides it.
	if !hidesHook(p) {
		if held, _, ok := a.heldQuestion(paneID, s); ok {
			return &held, ""
		}
		if a.claudeHook.justDecided(paneID) {
			return nil, ""
		}
	}
	return p, screen
}

// waitingOf sums up p, read off screen.
func waitingOf(p AgentPrompt, screen string) *overviewWaiting {
	w := &overviewWaiting{Kind: "other"}
	switch {
	case p.heldMessage:
		// The sender's name and the message are another agent's words: only
		// the card shows them.
		w.Kind = "held"
	case p.Kind == "permission", p.opencodeID == "" && codexApprovalTitles[p.Title]:
		w.Kind = "permission"
		w.Tool, w.Text = waitingTool(p, screen)
	case p.Kind == "trust":
		w.Kind = "trust"
		w.Text, _, _ = strings.Cut(p.Body, "\n")
	case p.Kind == "select", p.Kind == "multiselect", p.Kind == "form":
		w.Kind = "question"
		w.Text = p.Body
		// A menu's title is what it asks; a question's is a short header
		// over the question itself, when it has one.
		switch {
		case p.menu, strings.TrimSpace(w.Text) == "":
			w.Text = p.Title
		case p.titleAsks:
			w.Text = p.Title + " " + p.Body
		}
		if w.Text == "" && len(p.Fields) > 0 {
			w.Text = p.Fields[0].Title
		}
	default:
		w.Text = p.Title
	}
	w.Tool = waitingLine(w.Tool)
	w.Text = waitingLine(w.Text)
	return w
}

// waitingTool is the tool a permission dialog asks for and the command or
// file it names. The text is left out when the dialog does not show it the
// way it is known to, or may not show its start (Cut): part of a command
// would pass for the whole.
func waitingTool(p AgentPrompt, screen string) (tool, text string) {
	if p.opencodeID != "" {
		if p.Cut {
			return p.Action, ""
		}
		return p.Action, p.Body
	}
	if codexApprovalTitles[p.Title] {
		return codexWaiting(p)
	}
	if p.textTitle {
		// No header was read: the row that asks is all there is to say.
		return "", p.Title
	}
	h, known := delegateHeaders[p.Title]
	powershell := p.Title == "PowerShell command"
	switch {
	case powershell:
		tool = "PowerShell"
	case known:
		tool = h.tools[0]
	default:
		return p.Title, ""
	}
	if p.Cut {
		return tool, ""
	}
	if powershell || h.kind == "bash" {
		words, _ := dialogCommand(screen, p.Title)
		return tool, strings.Join(words, " ")
	}
	text, _ = dialogPath(screen, p.Title)
	return tool, text
}

// codexWaiting reads a Codex approval's body: the command after its "$ "
// row, or the first file under "Destination:".
func codexWaiting(p AgentPrompt) (tool, text string) {
	rows := strings.Split(p.Body, "\n")
	if p.Cut {
		rows = nil
	}
	if p.Title == codexRunTitle {
		for i, r := range rows {
			if cmd, ok := strings.CutPrefix(r, "$ "); ok {
				return "Shell", strings.Join(append([]string{cmd}, rows[i+1:]...), " ")
			}
		}
		return "Shell", ""
	}
	if i := slices.Index(rows, "Destination:"); i >= 0 && i+1 < len(rows) {
		text = rows[i+1]
	}
	return "Edit", text
}

// waitingLine is s on one line, cut to waitingTextMax runes with an ellipsis.
func waitingLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if cut := cutRunes(s, waitingTextMax); cut != s {
		return cut + "…"
	}
	return s
}
