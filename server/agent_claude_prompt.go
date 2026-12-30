package main

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

// Reading a Claude Code screen: whether its input box is at the bottom and
// empty, and which dialog is open. Everything here is a pure function over a
// capture with SGR escapes (tmux capture-pane -e, herdr pane.read ansi), checked
// against screens recorded from Claude Code 2.1.286 (testdata/claude/screens)
// and the shapes collie (MIT, github.com/AltanS/collie) documents for 2.1.278.
// Anything not recognised is "not ready": no route writes to a screen it
// cannot name.

// screenLine is one row: its text, the same text with faint (SGR 2)
// characters blanked, so a suggestion Claude paints faint in an empty box is
// told from a draft, and the same text with everything not drawn on a
// background colour blanked, so the tab AskUserQuestion has open is known,
// and the same text with everything not in reverse video blanked: Codex
// draws the option under its pointer in reverse video, and in some terminals
// its composer on a background, so only the former tells them apart; and
// the same text with everything drawn in a colour of its own blanked: Claude
// Code draws typed text in the default colour and a command's argument hint
// ("/compact <optional custom summarization instructions>") in grey.
// lit is the text with what Claude Code draws as dimmed blanked: faint
// characters, as solid blanks them, and those in the grey its light themes
// draw instead of faint (claudeDimFg), so a suggestion is told from a draft
// whatever the theme.
// leadFg and bodyFg are the colours (their SGR parameters, "" for the
// default) of the row's first character and of the first one after the
// space that follows its first word: Claude Code draws a message queued
// while it works in its "❯" marker's colour, a message sent in another one.
type screenLine struct {
	text   string
	solid  string
	hl     string
	rv     string
	plain  string
	lit    string
	leadFg string
	bodyFg string
}

// claudeDimFg are the foreground colours (their SGR parameters) Claude Code
// 2.1.355 draws dimmed text in under its light themes, where the dark ones
// draw it faint: 256-colour 240 (light, light-daltonized, whatever the
// terminal's colour depth) and bright black (light-ansi). Typed text is in
// the default colour, a command's name in a colour of its own.
var claudeDimFg = map[string]bool{"38;5;240": true, "90": true}

// sgrStyle is the part of the SGR state the screen reader keeps.
type sgrStyle struct {
	faint bool
	bg    bool   // a background colour (or reverse video) is set
	rev   bool   // reverse video is set
	fg    bool   // a foreground colour is set
	fgc   string // its SGR parameters ("38;5;246", "33")
}

// parseScreen splits a capture into rows, keeping only text, the faint
// attribute, whether a background is set and whether reverse video is.
// Escapes other than SGR are dropped.
func parseScreen(s string) []screenLine {
	var out []screenLine
	var st sgrStyle
	for _, row := range strings.Split(s, "\n") {
		row = strings.TrimSuffix(row, "\r")
		var text, solid, hl, rv, plain, lit strings.Builder
		// lead: 0 before the first character, 1 in the first word, 2 after
		// the space that ends it, 3 once the body's colour is read
		lead := 0
		var leadFg, bodyFg string
		for i := 0; i < len(row); {
			c := row[i]
			if c == 0x1b {
				i = skipEscape(row, i, &st)
				continue
			}
			r, size := utf8.DecodeRuneInString(row[i:])
			i += size
			if r < 0x20 || r == 0x7f {
				continue
			}
			text.WriteRune(r)
			switch {
			case lead == 0 && r != ' ':
				lead, leadFg = 1, st.fgc
			case lead == 1 && r == ' ':
				lead = 2
			case lead == 2 && r != ' ':
				lead, bodyFg = 3, st.fgc
			}
			if st.faint && r != ' ' {
				solid.WriteByte(' ')
			} else {
				solid.WriteRune(r)
			}
			if (st.faint || claudeDimFg[st.fgc]) && r != ' ' {
				lit.WriteByte(' ')
			} else {
				lit.WriteRune(r)
			}
			if st.bg {
				hl.WriteRune(r)
			} else {
				hl.WriteByte(' ')
			}
			if st.rev {
				rv.WriteRune(r)
			} else {
				rv.WriteByte(' ')
			}
			if st.fg && r != ' ' {
				plain.WriteByte(' ')
			} else {
				plain.WriteRune(r)
			}
		}
		out = append(out, screenLine{
			strings.TrimRight(text.String(), " "),
			strings.TrimRight(solid.String(), " "),
			strings.TrimRight(hl.String(), " "),
			strings.TrimRight(rv.String(), " "),
			strings.TrimRight(plain.String(), " "),
			strings.TrimRight(lit.String(), " "),
			leadFg,
			bodyFg,
		})
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1].text) == "" {
		out = out[:len(out)-1]
	}
	return out
}

// skipEscape consumes the escape at s[i], applying an SGR to st, and returns
// the index after it.
func skipEscape(s string, i int, st *sgrStyle) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch s[i+1] {
	case '[':
		j := i + 2
		for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
			j++
		}
		if j < len(s) && s[j] == 'm' {
			applySGR(s[i+2:j], st)
		}
		return min(j+1, len(s))
	case ']': // OSC, ended by BEL or ST
		for j := i + 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	}
	// An escape with intermediates (ESC ( B, a charset designation the hc
	// capture ends with) runs to its final byte; stopping after two bytes
	// would leave the "B" on the last row.
	j := i + 1
	for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
		j++
	}
	return min(j+1, len(s))
}

func applySGR(params string, st *sgrStyle) {
	ps := strings.Split(params, ";")
	for k := 0; k < len(ps); k++ {
		// "48:5:153" carries its arguments after colons, in the same field.
		head, sub, colon := strings.Cut(ps[k], ":")
		n, _ := strconv.Atoi(head) // "" is 0, a reset
		if colon && sub == "" {
			continue
		}
		switch {
		case n == 0:
			*st = sgrStyle{}
		case n == 22:
			st.faint = false
		case n == 2:
			st.faint = true
		case n == 7:
			st.bg, st.rev = true, true
		case n >= 40 && n <= 47, n >= 100 && n <= 107:
			st.bg = true
		case n == 27:
			st.bg, st.rev = false, false
		case n == 49:
			st.bg = false
		case n >= 30 && n <= 37, n >= 90 && n <= 97:
			st.fg, st.fgc = true, head
		case n == 39:
			st.fg, st.fgc = false, ""
		}
		if n == 38 || n == 48 || n == 58 { // extended colour: skip its arguments
			switch n {
			case 38:
				st.fg, st.fgc = true, ps[k]
			case 48:
				st.bg = true
			}
			if colon {
				continue
			}
			args := 0
			if k+1 < len(ps) && ps[k+1] == "5" {
				args = 2
			} else if k+1 < len(ps) && ps[k+1] == "2" {
				args = 4
			}
			if n == 38 {
				st.fgc = strings.Join(ps[k:min(k+args+1, len(ps))], ";")
			}
			k += args
		}
	}
}

// Input states of a Claude Code screen.
const (
	inputNone  = ""      // no input box at the bottom: a dialog or an unknown screen
	inputEmpty = "empty" // the box is there and holds nothing typed
	inputDraft = "draft" // the box holds text
)

type agentScreen struct {
	input  string
	draft  string // the box's text, rows joined by a space
	prompt *AgentPrompt
	sig    string // identity of the open dialog
	// working: Codex shows its working line over the composer, which then
	// takes a message for its queue (Tab), not one to read now
	working bool
	// activity: the working line read, nil when there is none
	activity *AgentActivity
	// suggestion: the next message Claude Code proposes, painted faint in
	// the empty box (in grey under a light theme, screenLine.lit; Tab takes
	// it there); "" when it shows none
	suggestion string
	// suggestionCut: Claude Code cut the suggestion to the box's one row
	// ("…" at the right edge): too narrow a pane shows only its start, and
	// the rest is on no screen nor in the transcript
	suggestionCut bool
	// boxTail: the text of a Claude Code input box taller than the screen,
	// its top border (and with it maybe its first rows) above the top row,
	// which no other field reads (input stays ""): the rows from the top
	// row down to the bottom border, joined by a space. boxWhole: its "❯"
	// row is the top row, so the whole text shows.
	boxTail  string
	boxWhole bool
	// queued: the messages waiting in the agent's queue, oldest first
	queued []string
	// workingAbove: the rows over the input box while a Claude Code turn
	// works, kept for the reply being written, which only a client that
	// asks for it reads (withWriting, agent_claude_writing.go)
	workingAbove []screenLine
	// lineless: the rows over the input box when no activity is read from
	// them nor from the mode row: Claude Code 2.1.353 draws no working line
	// under a reply it streams, so a pane its status says works may be
	// writing there (withWriting, agent_claude_writing.go)
	lineless []screenLine
}

// AgentPrompt is a dialog the PWA shows as a card.
type AgentPrompt struct {
	PromptID string         `json:"promptId,omitempty"`
	Kind     string         `json:"kind"` // permission | select | multiselect | form | trust | held | unsupported
	Title    string         `json:"title"`
	Body     string         `json:"body,omitempty"`
	Options  []PromptOption `json:"options,omitempty"`
	// Steps is the tab row of an AskUserQuestion with several questions.
	Steps []PromptStep `json:"steps,omitempty"`
	// FreeText is the question's "Type something" option, empty and ready
	// to take an answer typed on the client.
	FreeText *PromptFreeText `json:"freeText,omitempty"`
	// AutoBlock: Claude Code counts down to refusing the dialog by itself
	// when nobody answers it. The time is left out (it changes every second).
	AutoBlock bool `json:"autoBlock,omitempty"`
	// moveThenEnter: a question whose options have previews. A digit only
	// moves the pointer there; Enter picks the option under it.
	// Fields: an OpenCode form's, answered all at once (kind form).
	Fields []PromptField `json:"fields,omitempty"`
	// Action: an OpenCode permission's action (shell, edit...), so the
	// client words the title and options in its own language; Title and
	// the labels stay in English for a client that does not.
	Action string `json:"action,omitempty"`
	// Hook: a Claude Code question held for its hook, answered as data;
	// cancel leaves it to the terminal, which keeps its dialog.
	Hook bool `json:"hook,omitempty"`
	// Question: an OpenCode form its question tool opened (not a tool's or
	// an MCP server's), so the client may ask it one question at a time.
	// Only how the card shows: it is answered as any form is.
	Question bool `json:"question,omitempty"`
	// Cut: the card may not hold the dialog's start, or the whole command
	// or file it asks about: a dialog taller than the pane (findCutDialog),
	// one whose top edge may be a rule its own text draws, a Codex approval
	// with rows of its command left out, or an OpenCode body clamped to
	// opencodeMaxCardText. Only a refusal is chosen from a notification
	// (notificationMayChoose) or the CLI (cutChoice) for such a card.
	Cut bool `json:"cut,omitempty"`
	// Held: the sender of a message Claude Code holds, whose text is Body
	// (kind held, agent_claude_held.go).
	Held          *HeldMessage `json:"held,omitempty"`
	moveThenEnter bool
	// arrowSelect: a dialog whose options are picked by moving the pointer
	// with Up and Down to the option, then Enter (a startup trust dialog:
	// Claude Code numbers none of its options, and Codex picks some at once
	// on their digit and only moves to others).
	arrowSelect bool
	// menu: a Claude Code select menu that is neither a permission dialog
	// nor a question (2.1.352's "Teach auto mode about your environment?"):
	// numbered options under a pointer and a footer of the keys that move,
	// pick and cancel (isMenuFooter), its own status never saying so
	// (statusAllows). It is answered as arrowSelect; an option that stops it
	// from asking again (menuStopsAsking) is the user's alone.
	menu bool
	// heldMessage: a dialog about a message Claude Code holds, answerable
	// (kind held) or not (screenOnly).
	heldMessage bool
	pointer     int // the option the ❯ is on, 0 when none
	// submitRow: a single multiSelect question (2.1.339), sent from the
	// Submit row under its options: Right moves the pointer there, Enter
	// sends the ticks. onSubmitRow: the pointer is on that row.
	submitRow   bool
	onSubmitRow bool
	free        freeField
	// opencodeID: the OpenCode permission or form the card answers, and
	// which of the two it is.
	opencodeID   string
	opencodeForm bool
	// claudeHeld: the question held for Claude Code's hook the card
	// answers (agent_claude_hook_card.go), not the screen's dialog.
	claudeHeld *claudeHeld
	// textTitle: Title is a row of the dialog's text, not a header (a dialog
	// read without its title), so it can be part of the command or name the
	// file to write.
	textTitle bool
	// titleAsks: Title is the first row of the question itself, not a header
	// over it (a question under a tab row), so a wrapped one goes on in Body.
	titleAsks bool
}

// PromptFreeText is the option of a question that takes typed text.
type PromptFreeText struct {
	Index int    `json:"index"`
	Label string `json:"label"`
}

// freeField is the free-text option as the screen shows it, read even when
// the card is not answerable (the pointer on it), so each step of typing an
// answer can be checked.
type freeField struct {
	index   int    // the number Claude Code shows, 0 when the question has none
	value   string // the text it shows, rows joined, without the box
	empty   bool   // it shows the placeholder, not typed text
	checked bool   // multiSelect: its box is ticked
}

// PromptStep is one tab of that row: a question's header, or "Submit".
type PromptStep struct {
	Label    string `json:"label"`
	Answered bool   `json:"answered,omitempty"`
	Current  bool   `json:"current,omitempty"`
}

type PromptOption struct {
	Index  int    `json:"index"` // the number Claude Code shows, and the key sent
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	// Preview: what the option would look like, as Claude Code's question
	// gives it (hook cards only).
	Preview string `json:"preview,omitempty"`
	// Checked: a multiSelect option ticked ("[✔]"); its digit toggles it.
	Checked bool `json:"checked,omitempty"`
	// Grants: an option of a trust dialog that trusts what the agent will
	// run from then on (the folder, its hooks), or of a held message that
	// delivers it. The PWA asks again before it sends one that trusts; the
	// CLI never chooses one.
	Grants bool `json:"grants,omitempty"`
}

const (
	// claudeMaxStatusRows is how many rows the statusline may take under the
	// box (collie measures custom statuslines up to 8).
	claudeMaxStatusRows = 9
	// claudeMaxBoxRows bounds a wrapped draft inside the box.
	claudeMaxBoxRows = 100
	// claudeMaxDialogRows bounds how far up a dialog is searched for.
	claudeMaxDialogRows = 80
	// claudeMaxFooterWraps is how many more rows a narrow pane may wrap a
	// dialog's footer onto.
	claudeMaxFooterWraps = 4
)

// claudeInputPlaceholders are hints Claude Code paints in an empty box.
var claudeInputPlaceholders = map[string]bool{"Press up to edit queued messages": true}

// readClaudeScreen classifies a capture.
func readClaudeScreen(capture string) agentScreen {
	lines := parseScreen(capture)
	// Before the input box: a held message's own rows can draw one.
	if sc, ok := findHeldDialog(lines); ok {
		return sc
	}
	// A dialog's footer is the screen's last row and no input box is drawn
	// with one: a box above it is the dialog's text. The user's statusline
	// may name one of its hints among other words, which is no footer.
	if footer, dialog := dialogFooter(lines); !dialog || !isHintsRow(lines[footer:]) {
		if sc, ok := findInputBox(lines); ok {
			return sc
		}
	}
	sc := findDialog(lines)
	if sc.prompt == nil && sc.input == "" {
		sc.boxTail, sc.boxWhole = overflowBox(lines)
	}
	return sc
}

// overflowBox reads an input box drawn taller than the screen: a long draft
// wraps into more rows than the pane has, and the terminal scrolls the box's
// top border off, maybe its first rows too. Its bottom border is where
// findInputBox looks for it, and every row above it, up to the top row, is
// one of its continuation rows (indented, or blank), or its "❯" row as the
// top row. It returns that text and whether the "❯" row shows, or "".
func overflowBox(lines []screenLine) (string, bool) {
	n := agentsPanelTop(lines)
	for b := n - 1; b >= 1 && b >= n-1-claudeMaxStatusRows; b-- {
		if !isBareRule(lines[b].text) {
			continue
		}
		whole := strings.HasPrefix(strings.TrimSpace(lines[0].text), "❯")
		rows := lines[:b]
		if whole {
			rows = rows[1:]
		}
		inBox := true
		for _, l := range rows {
			if t := strings.TrimSpace(l.text); t != "" && (!strings.HasPrefix(l.text, " ") || isTopBorder(t)) {
				inBox = false
				break
			}
		}
		if !inBox {
			continue
		}
		if whole {
			sc := readInputBox(lines[:b])
			if sc.input != inputDraft {
				return "", false
			}
			return sc.draft, true
		}
		var text []string
		for _, l := range rows {
			if t := strings.TrimSpace(l.text); t != "" {
				text = append(text, t)
			}
		}
		return strings.Join(text, " "), false
	}
	return "", false
}

// shownDraft is the box's state with a box taller than the screen
// (overflowBox) counted as a draft, and the draft as far as it shows: "…"
// before it when its start is above the screen.
func shownDraft(sc agentScreen) (input, draft string) {
	if sc.input != "" || sc.boxTail == "" {
		return sc.input, sc.draft
	}
	if sc.boxWhole {
		return inputDraft, sc.boxTail
	}
	return inputDraft, "…" + sc.boxTail
}

// overflowShows reports whether a box taller than the screen (overflowBox)
// shows text pasted into an empty box: all of it when its "❯" row shows,
// otherwise as much of its end as the screen holds, whitespace aside.
func overflowShows(sc agentScreen, text string) bool {
	if sc.boxTail == "" {
		return false
	}
	if sc.boxWhole {
		return draftIsText(sc.boxTail, text)
	}
	strip := func(s string) string { return strings.Join(strings.Fields(s), "") }
	return strings.HasSuffix(strip(text), strip(sc.boxTail))
}

// isBareRule: a row of box-drawing '─' only (the input box's borders and a
// dialog's top edge).
func isBareRule(s string) bool {
	t := strings.TrimSpace(s)
	return utf8.RuneCountInString(t) >= 10 && strings.Trim(t, "─") == ""
}

// isEdgeRule: a dialog's top edge, a rule at column 0.
func isEdgeRule(l screenLine) bool {
	return atColumnZero(l) && isBareRule(l.text)
}

// isTopBorder also accepts the top border with a session label in it
// ("─── Read README.md ─").
func isTopBorder(s string) bool {
	t := strings.TrimSpace(s)
	return isBareRule(t) || (strings.HasPrefix(t, "───") && strings.HasSuffix(t, "─"))
}

// findInputBox looks for the input box at the bottom: a bottom border with at
// most claudeMaxStatusRows rows under it (above the background agents list,
// agentsPanelTop, when one is drawn), a "❯" (or shell mode "!") row with
// its wrapped continuation rows, and a top border. A typed "/" command opens
// a popup of commands under the box instead (findCommandPopup), which can be
// taller than that.
func findInputBox(lines []screenLine) (agentScreen, bool) {
	if b, selected, ok := findCommandPopup(lines); ok {
		sc, found := boxAbove(lines, b)
		if !found {
			return agentScreen{}, false
		}
		// Enter runs the command under the popup's pointer, not the text
		// in the box: the box takes a message only when they are the same.
		if sc.input != inputDraft || sc.draft != selected {
			return agentScreen{}, true
		}
		return sc, true
	}
	n := agentsPanelTop(lines)
	for b := n - 1; b >= 0 && b >= n-1-claudeMaxStatusRows; b-- {
		if !isBareRule(lines[b].text) {
			continue
		}
		if sc, ok := boxAbove(lines[:n], b); ok {
			return sc, true
		}
	}
	return agentScreen{}, false
}

var (
	// agentsPanelMainRe and agentsPanelAgentRe: the list of background
	// agents Claude Code (2.1.330, 2.1.333) draws under the statusline while
	// they run, the main session's row ("  ● main") and one row per agent
	// ("  ◯ general-purpose  Sleep 200 seconds · 28s · ↓ 71.7k tokens").
	agentsPanelMainRe  = regexp.MustCompile(`^  ● main\s*$`)
	agentsPanelAgentRe = regexp.MustCompile(`^  ◯ \S`)
)

// agentsPanelTop is the row where the background agents list at the bottom
// starts, the blank row above its "● main" row, or len(lines) without one.
// One agent per row makes it as tall as the agents are many, past the
// statusline's allowance: only a blank row, the main session's row and at
// least one agent row under it, nothing else, is one.
func agentsPanelTop(lines []screenLine) int {
	n := len(lines)
	end := n
	for end > 0 && strings.TrimSpace(lines[end-1].text) == "" {
		end--
	}
	i := end - 1
	for i >= 0 && agentsPanelAgentRe.MatchString(lines[i].text) {
		i--
	}
	if i == end-1 || i < 1 || !agentsPanelMainRe.MatchString(lines[i].text) ||
		strings.TrimSpace(lines[i-1].text) != "" {
		return n
	}
	return i - 1
}

var (
	// commandRowRe: a row of the "/" popup, the command under the pointer
	// ("  ❯ /exit   Exit the CLI", Claude Code 2.1.332) or another one
	// ("    /context   Show what fills the context").
	commandRowRe = regexp.MustCompile(`^  (❯ |  )(/\S+)(?:\s|$)`)
	// commandWrapRe: a description wrapped onto the next row, indented past
	// the command column.
	commandWrapRe = regexp.MustCompile(`^ {8,}\S`)
)

// findCommandPopup looks for the "/" popup at the bottom: rows of commands
// (commandRowRe) and their wrapped descriptions right under the box's bottom
// border, at most claudeMaxStatusRows other rows under them, and exactly one
// command under the pointer. It returns the border's row and that command.
// A popup that marks its pick by colour only (2.1.278) is not one: which
// command Enter runs cannot be read.
func findCommandPopup(lines []screenLine) (b int, selected string, ok bool) {
	n := len(lines)
	last := -1
	for i := n - 1; i >= 0 && i >= n-1-claudeMaxStatusRows; i-- {
		if commandRowRe.MatchString(lines[i].text) {
			last = i
			break
		}
	}
	if last < 0 {
		return 0, "", false
	}
	pointed := 0
	for i := last; i >= 0; i-- {
		t := lines[i].text
		if m := commandRowRe.FindStringSubmatch(t); m != nil {
			if m[1] == "❯ " {
				pointed++
				selected = m[2]
			}
			continue
		}
		if commandWrapRe.MatchString(t) {
			continue
		}
		if !isBareRule(t) || pointed != 1 {
			return 0, "", false
		}
		return i, selected, true
	}
	return 0, "", false
}

// boxAbove reads the box whose bottom border is row b: a "❯" (or "!") row
// right under a top border, with its wrapped continuation rows. Both borders
// and that row start at column 0: a dialog without a footer may show text that
// draws a box, but indented.
func boxAbove(lines []screenLine, b int) (agentScreen, bool) {
	if !isEdgeRule(lines[b]) {
		return agentScreen{}, false
	}
	for p := b - 1; p >= 0 && p >= b-claudeMaxBoxRows; p-- {
		head := strings.TrimSpace(lines[p].text)
		if isTopBorder(head) {
			break // no prompt row between two borders
		}
		marker := strings.HasPrefix(head, "❯") || strings.HasPrefix(head, "!")
		if !marker {
			if !strings.HasPrefix(lines[p].text, " ") && head != "" {
				break // not a continuation row
			}
			continue
		}
		if p == 0 || !isTopBorder(lines[p-1].text) || !atColumnZero(lines[p-1]) || !atColumnZero(lines[p]) {
			break
		}
		sc := readInputBox(lines[p:b])
		if sc.suggestion != "" {
			sc.suggestionCut = suggestionCut(lines[p].text, lines[b].text)
		}
		if menu, sig := menuAbove(lines[:p-1]); menu != nil {
			// The menu has the keys: Claude Code dims the box, so its text
			// reads faint as a suggestion would, but it is the user's draft.
			sc.prompt, sc.sig = menu, sig
			if sc.suggestion != "" {
				sc.input, sc.draft = inputDraft, sc.suggestion
				sc.suggestion, sc.suggestionCut = "", false
			}
			return sc, true
		}
		sc.activity = claudeActivity(lines[:p-1])
		sc.queued = claudeQueued(lines[:p-1])
		if sc.activity == nil {
			// No working line or end-of-turn line on the screen: the
			// mode row still names what the ended turn left running.
			if bg := claudeFooterWork(lines[b+1:]); bg != "" {
				sc.activity = &AgentActivity{Background: bg}
			} else {
				sc.lineless = lines[:p-1]
			}
		}
		if sc.activity != nil && sc.activity.Background == "" {
			// A turn still working: whatever is faint in the box is a
			// hint, a suggestion comes once the turn ends.
			sc.suggestion = ""
			sc.workingAbove = lines[:p-1]
		}
		return sc, true
	}
	return agentScreen{}, false
}

// suggestionCut: the suggestion's row ends in "…" at the box's right edge,
// where Claude Code cuts a suggestion wider than the pane (it never wraps
// one). The edge is the bottom border's width; a suggestion that merely ends
// in "…" stops short of it.
func suggestionCut(row, border string) bool {
	row = strings.TrimRight(row, " ")
	return strings.HasSuffix(row, "…") &&
		cellWidth(row) >= cellWidth(strings.TrimRight(border, " "))-1
}

// cellWidth is the columns s takes in a terminal: two for a wide (CJK,
// fullwidth) rune, none for a combining mark.
func cellWidth(s string) int {
	n := 0
	for _, r := range s {
		k := width.LookupRune(r).Kind()
		switch {
		case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r):
		case k == width.EastAsianWide || k == width.EastAsianFullwidth:
			n += 2
		default:
			n++
		}
	}
	return n
}

func readInputBox(rows []screenLine) agentScreen {
	head := strings.TrimSpace(rows[0].text)
	shell := strings.HasPrefix(head, "!")
	var text, solid, plain []string
	for i, r := range rows {
		t, s, pl := r.text, r.lit, r.plain
		if i == 0 {
			// The marker and the spaces before it, by runes: plain has a
			// blank byte where the text has a coloured rune.
			skip := utf8.RuneCountInString(t) - utf8.RuneCountInString(strings.TrimLeft(t, " ")) + 1
			pl = string([]rune(pl)[min(skip, utf8.RuneCountInString(pl)):])
			t = strings.TrimSpace(t)
			s = strings.TrimSpace(s)
			_, size := utf8.DecodeRuneInString(t)
			t, s = t[size:], s[min(size, len(s)):]
		}
		text = append(text, strings.TrimSpace(t))
		solid = append(solid, strings.TrimSpace(s))
		plain = append(plain, strings.TrimSpace(pl))
	}
	draft := strings.TrimSpace(strings.Join(nonEmpty(text), " "))
	if shell {
		// Shell mode's marker is the mode, not text: anything here is a draft.
		return agentScreen{input: inputDraft, draft: "!" + draft}
	}
	ghost := strings.TrimSpace(strings.Join(solid, "")) == ""
	if draft == "" || claudeInputPlaceholders[draft] {
		return agentScreen{input: inputEmpty}
	}
	if ghost {
		sc := agentScreen{input: inputEmpty}
		// A fresh session's example ("Try \"how do I log an error?\"") is
		// dimmed too, but it is a tip, not a message to send.
		if !claudeTryHintRe.MatchString(draft) {
			sc.suggestion = draft
		}
		return sc
	}
	// "/name " shows the command's argument hint after it, which is not
	// typed: the command is drawn in its colour and the hint in grey, so
	// nothing in the box is in the default colour of typed text.
	if strings.HasPrefix(draft, "/") && strings.Join(plain, "") == "" {
		draft = strings.Fields(draft)[0]
	}
	return agentScreen{input: inputDraft, draft: draft}
}

func nonEmpty(ss []string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

var (
	// claudeTryHintRe: the example a fresh session paints in its empty box.
	claudeTryHintRe = regexp.MustCompile(`^Try ".*"$`)
	optionRowRe     = regexp.MustCompile(`^(?:❯\s*)?(\d+)\.\s+(.+)$`)
	pastedTokenRe   = regexp.MustCompile(`^\[Pasted text #\d+(?: \+(\d+) lines?)?\]$`)
	// codexPastedTokenRe: what Codex 0.160.0 shows for a paste of more than
	// 1000 characters.
	codexPastedTokenRe = regexp.MustCompile(`^\[Pasted Content (\d+) chars\]$`)
	// imageTokenRe: what Claude Code 2.1.288 and Codex 0.160.0 show for an
	// image path pasted alone. Claude Code does not restart the number when
	// the box is cleared, so it is never checked.
	imageTokenRe = regexp.MustCompile(`\[Image #\d+\]`)
)

// moreLinesRe: the row Claude Code (2.1.353) draws under a dialog's options
// when it scrolled the dialog's text: "↑ 97 more lines".
var moreLinesRe = regexp.MustCompile(`^[↑↓] \d+ more lines?$`)

// findDialog recognises a dialog whose footer is the last row. A footer
// without "Esc to cancel" (in lower case from 2.1.341) is not a dialog this
// code knows, except the one vim mode draws on the free-text option
// (vimFooterRe) and the Submit tab of AskUserQuestion, which Claude Code
// (before 2.1.339) draws without a footer.
func findDialog(lines []screenLine) agentScreen {
	n := len(lines)
	if n == 0 {
		return agentScreen{}
	}
	footer, ok := dialogFooter(lines)
	if !ok {
		return findSubmitTab(lines)
	}
	// A dialog whose text Claude Code scrolled: the card does not hold that
	// text whole.
	end := aboveMoreLines(lines, footer)
	scrolled := end < footer
	foot := readFooter(lines[footer:])
	top, sure := dialogEdge(lines, footer, foot)
	if top < 0 {
		sc := findCutDialog(lines, end, foot)
		if sc.prompt != nil && scrolled {
			sc.prompt.Cut = true
		}
		return sc
	}
	if t := claudeTrustDialog(lines[top+1 : end]); t != nil {
		return agentScreen{sig: dialogSig(lines[top:]), prompt: t}
	}
	if t := claudeBypassDialog(lines[top+1 : end]); t != nil {
		return agentScreen{sig: dialogSig(lines[top:]), prompt: t}
	}
	p := parseDialog(lines[top+1:end], foot)
	if !sure && p.Kind == "permission" {
		// Every row that may be the dialog's is on the card.
		from := top + 1
		if !edgeAfterBlank(lines, top) {
			from = dialogStretch(lines, top)
		}
		if sc := cutDialog(lines[from:], end-from, foot); sc.prompt != nil {
			return sc
		}
		p.Cut, p.textTitle = true, true
	}
	if scrolled {
		p.Cut = true
	}
	// The edge may be a rule the dialog's text draws at column 0 (a command
	// or a file that wraps), and the row under it then a row of that text:
	// only a question's title or a known header is kept for a view-only card.
	// That text may then go on above the edge, off the card: it counts as
	// cut.
	if p.Kind != "select" && p.Kind != "multiselect" && !claudeDialogHeaders[p.Title] {
		p.textTitle = true
		p.Cut = true
	}
	return agentScreen{sig: dialogSig(lines[top:]), prompt: notAlwaysDeliver(p)}
}

// dialogFooter is the row the footer ending lines starts at. A narrow pane
// wraps it onto two rows ("… · Esc to" / "cancel"), or more: every row down
// from a blank one that starts with a hint (footerStartRe) is then the footer.
// Only the end of the hint may move to the last row: a row of its own below a
// whole footer is not part of the dialog.
func dialogFooter(lines []screenLine) (int, bool) {
	n := len(lines)
	footer := 0
	switch {
	case n > 0 && isDialogFooter(lines[n-1].text):
		footer = n - 1
	case n > 1 && wrappedFooter(lines[n-2].text, lines[n-1].text):
		footer = n - 2
	default:
		return 0, false
	}
	for i := footer - 1; i > 0 && i >= footer-claudeMaxFooterWraps; i-- {
		if strings.TrimSpace(lines[i-1].text) == "" && footerStartRe.MatchString(lines[i].text) {
			return i, true
		}
		if strings.TrimSpace(lines[i].text) == "" {
			break
		}
	}
	return footer, true
}

// footerStartRe: the hint a question's footer starts with.
var footerStartRe = regexp.MustCompile(`^\s*(?:[Ee]nter to select|↑/↓ to navigate|-- INSERT --)`)

// footerHintRe: one hint of a footer, a key and what it does, or vim's mode.
var footerHintRe = regexp.MustCompile(`^(?:-- [A-Z]+ --|\S.* to \S.*)$`)

// isHintsRow reports whether a footer's rows hold hints alone, one of them
// that a dialog's footer ends with (dialogFooterEnds).
func isHintsRow(rows []screenLine) bool {
	ends := false
	for _, h := range strings.Split(footerText(rows), " · ") {
		if !footerHintRe.MatchString(h) {
			return false
		}
		ends = ends || slices.Contains(dialogFooterEnds, h)
	}
	return ends
}

// footerText is a footer's rows as the one row they are in a wider pane.
func footerText(rows []screenLine) string {
	var hints []string
	for _, l := range rows {
		hints = append(hints, strings.TrimSpace(l.text))
	}
	return strings.Join(hints, " ")
}

// aboveMoreLines is the row a dialog's options end above: its footer, or the
// "↑ 97 more lines" Claude Code 2.1.353 draws right over the footer of a
// dialog whose text it scrolled, which is no option's text.
func aboveMoreLines(lines []screenLine, footer int) int {
	if footer > 0 && moreLinesRe.MatchString(strings.TrimSpace(lines[footer-1].text)) {
		return footer - 1
	}
	return footer
}

// footerHints is what a dialog's footer tells of the dialog over it. The
// footer is the last row of the screen, never text the dialog shows.
type footerHints struct {
	preview bool // notes: only a question whose options have previews has them
	menu    bool // a select menu's (isMenuFooter)
	ask     bool // the keys that move in a question, or pick or tick there
	amend   bool // "Tab to amend": a permission dialog's
}

func readFooter(rows []screenLine) footerHints {
	t := strings.ToLower(footerText(rows))
	f := footerHints{
		preview: strings.Contains(t, "n to add notes"),
		menu:    isMenuFooter(t),
		amend:   strings.Contains(t, "to amend"),
	}
	for _, h := range []string{"to select", "to navigate", "to toggle", "to switch"} {
		f.ask = f.ask || (!f.amend && strings.Contains(t, h))
	}
	return f
}

// menuAbove reads a select menu Claude Code draws right above its input box
// (2.1.352, an onboarding nudge), rows being the screen above the box's top
// border: its footer (isMenuFooter, a narrow pane may wrap it) the last row
// with text, its top edge the nearest rule at column 0 above it, every row in
// between indented, and those rows a menu as parseDialog reads one. A reply,
// a tool's output or a message of the transcript starts no row at column 0
// with a rule, so rows the model printed to look like a menu are not one.
// It returns the menu and its signature, or nil.
func menuAbove(rows []screenLine) (*AgentPrompt, string) {
	end := len(rows)
	for end > 0 && strings.TrimSpace(rows[end-1].text) == "" {
		end--
	}
	if end == 0 {
		return nil, ""
	}
	footer := end - 1
	if !isMenuFooter(rows[footer].text) {
		if end < 2 || !wrappedFooter(rows[end-2].text, rows[end-1].text) ||
			!isMenuFooter(strings.TrimSpace(rows[end-2].text)+" "+strings.TrimSpace(rows[end-1].text)) {
			return nil, ""
		}
		footer = end - 2
	}
	for i := footer - 1; i >= 0 && i >= footer-claudeMaxDialogRows; i-- {
		if isEdgeRule(rows[i]) {
			p := parseDialog(rows[i+1:footer], readFooter(rows[footer:end]))
			if !p.menu {
				return nil, ""
			}
			return notAlwaysDeliver(p), dialogSig(rows[i:end])
		}
		if atColumnZero(rows[i]) {
			return nil, ""
		}
	}
	return nil, ""
}

// menuHints are the hints of a select menu's footer, in lower case: moving
// the pointer, picking the option under it, cancelling.
var menuHints = map[string]bool{"↑/↓ to navigate": true, "enter to confirm": true, "enter to select": true, "esc to cancel": true}

// isMenuFooter: the footer of a select menu, "enter to confirm · esc to
// cancel" (Claude Code 2.1.352) or "Enter to select · ↑/↓ to navigate · Esc to
// cancel": only menuHints, one of them picking with Enter, "esc to cancel"
// last. A footer naming any other key (the model picker's "s to use this
// session only", vim mode's, notes on a preview) is not one.
func isMenuFooter(t string) bool {
	hints := strings.Split(strings.ToLower(strings.TrimSpace(t)), " · ")
	if len(hints) < 2 || hints[len(hints)-1] != "esc to cancel" {
		return false
	}
	pick := false
	for _, h := range hints {
		if !menuHints[h] {
			return false
		}
		pick = pick || strings.HasPrefix(h, "enter to ")
	}
	return pick
}

// menuStopsAsking: a menu's option that stops the menu from asking again
// ("Don't show again", "Never ask again", "Always skip"), as an "always
// allow" stops a permission dialog asking. Only the user picks one.
func menuStopsAsking(label string) bool {
	l := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(label), "’", "'"))
	if strings.Contains(l, "again") {
		return true
	}
	for _, p := range []string{"don't", "do not", "never", "always"} {
		if l == p || strings.HasPrefix(l, p+" ") {
			return true
		}
	}
	return false
}

// claudeTrustOptions are the options of the dialog Claude Code (2.1.286 and
// later) opens in a folder it was never trusted in, unnumbered, the second
// trusting the folder, or in a folder of a repository (2.1.341) the whole
// repository (2.1.355: "Yes, I trust this repository"); one of
// claudeTrustTitles heads it: "Accessing workspace:" up to 2.1.341, from
// 2.1.355 "Trust this folder?" or, in a folder of a repository other than
// its root, "Trust this repository?".
var claudeTrustOptions = [...][]string{{"No, exit"}, {"Yes, I trust this folder", "Yes, I trust this folder and its repository", "Yes, I trust this repository"}}

var claudeTrustTitles = []string{"Accessing workspace:", "Trust this folder?", "Trust this repository?"}

// claudeTrustDialog reads that dialog from the rows between its top edge and
// its footer: the title first, the two options last, in that order, one under
// the pointer. Nothing else is one: its options are picked with the arrows
// (no digit picks them), so the pointer must be known.
func claudeTrustDialog(region []screenLine) *AgentPrompt {
	var rows []int // the last two rows with text, bottom first
	for i := len(region) - 1; i >= 0 && len(rows) < 2; i-- {
		if strings.TrimSpace(region[i].text) != "" {
			rows = append(rows, i)
		}
	}
	if len(rows) < 2 {
		return nil
	}
	p := &AgentPrompt{Kind: "trust", arrowSelect: true}
	for k, i := range []int{rows[1], rows[0]} {
		t := strings.TrimSpace(region[i].text)
		label := strings.TrimSpace(strings.TrimPrefix(t, "❯"))
		if !slices.Contains(claudeTrustOptions[k], label) {
			return nil
		}
		if strings.HasPrefix(t, "❯") {
			p.pointer = k + 1
		}
		p.Options = append(p.Options, PromptOption{Index: k + 1, Label: label, Grants: k == 1})
	}
	var head []string
	for _, l := range region[:rows[1]] {
		if t := strings.TrimSpace(l.text); t != "" {
			head = append(head, t)
		}
	}
	if p.pointer == 0 || len(head) == 0 || !slices.Contains(claudeTrustTitles, head[0]) {
		return nil
	}
	p.Title = head[0]
	p.Body = strings.Join(head[1:], "\n")
	return p
}

// claudeBypassOptions are the options of the dialog Claude Code (2.1.346)
// opens when it starts in Bypass Permissions mode
// (--dangerously-skip-permissions, --permission-mode bypassPermissions) and
// the user never accepted that mode: unnumbered, picked with the arrows, as
// the folder's trust. claudeBypassTitle heads it; a narrow pane wraps it.
var claudeBypassOptions = [...]string{"No, exit", "Yes, I accept"}

const claudeBypassTitle = "WARNING: Claude Code running in Bypass Permissions mode"

// claudeBypassDialog reads that dialog as claudeTrustDialog reads the
// folder's: a trust card, whose accepting option grants (the agent then runs
// every tool unasked), so the CLI never picks it and the PWA asks again
// before it sends it. Termote never answers it by itself.
func claudeBypassDialog(region []screenLine) *AgentPrompt {
	var rows []int // the last two rows with text, bottom first
	for i := len(region) - 1; i >= 0 && len(rows) < 2; i-- {
		if strings.TrimSpace(region[i].text) != "" {
			rows = append(rows, i)
		}
	}
	if len(rows) < 2 {
		return nil
	}
	p := &AgentPrompt{Kind: "trust", arrowSelect: true}
	for k, i := range []int{rows[1], rows[0]} {
		t := strings.TrimSpace(region[i].text)
		label := strings.TrimSpace(strings.TrimPrefix(t, "❯"))
		if label != claudeBypassOptions[k] {
			return nil
		}
		if strings.HasPrefix(t, "❯") {
			p.pointer = k + 1
		}
		p.Options = append(p.Options, PromptOption{Index: k + 1, Label: label, Grants: k == 1})
	}
	// The title, on one row or wrapped onto the rows down to the first
	// blank one; the paragraphs under it are the body.
	var title []string
	i := 0
	for ; i < rows[1]; i++ {
		t := strings.TrimSpace(region[i].text)
		if t == "" && len(title) > 0 {
			break
		}
		if t != "" {
			title = append(title, t)
		}
	}
	if p.pointer == 0 || strings.Join(title, " ") != claudeBypassTitle {
		return nil
	}
	var body []string
	for _, l := range region[i:rows[1]] {
		if t := strings.TrimSpace(l.text); t != "" {
			body = append(body, t)
		}
	}
	p.Title = claudeBypassTitle
	p.Body = strings.Join(body, "\n")
	return p
}

// dialogEdge finds the top edge of the dialog whose footer is at row footer:
// a rule at column 0 whose next row is not an option (AskUserQuestion draws
// a rule between its options and "Chat about this", numbered, or not with
// previews); -1 without one. A rule in a command (a heredoc's separator) is
// indented, but Claude Code before 2.1.235 counts some characters narrower
// than the terminal draws them, and the end of such a row goes on at column
// 0 of the next. When the nearest rule is over a known header, the edge is
// then the topmost rule over one; over any other row, the nearest rule stays
// the edge and the card has no header, which marks it cut (findDialog). sure is false when the edge may be a rule of the dialog's
// own text: Claude Code leaves a blank row above the edge of a permission
// dialog, and draws nothing at column 0 between it and the footer. A
// question's or a menu's edge is the nearest rule.
func dialogEdge(lines []screenLine, footer int, foot footerHints) (top int, sure bool) {
	top = -1
	columnZero := false // a row of text at column 0 above the nearest rule
	for i := footer - 2; i >= 0 && i >= footer-claudeMaxDialogRows; i-- {
		if !isEdgeRule(lines[i]) {
			columnZero = columnZero || (top >= 0 && atColumnZero(lines[i]) && !isDashedRule(strings.TrimSpace(lines[i].text)))
			continue
		}
		next := strings.TrimSpace(lines[i+1].text)
		if optionRowRe.MatchString(next) || next == "Chat about this" {
			continue
		}
		switch {
		case top < 0:
			top, sure = i, edgeAfterBlank(lines, i)
			if foot.ask || foot.menu || !claudeDialogHeaders[next] {
				return top, true
			}
		case claudeDialogHeaders[next]:
			top, sure = i, !columnZero && edgeAfterBlank(lines, i)
		}
	}
	return top, sure
}

// edgeAfterBlank: the row above rule i is on the screen and blank.
func edgeAfterBlank(lines []screenLine, i int) bool {
	return i > 0 && strings.TrimSpace(lines[i-1].text) == ""
}

// dialogStretch is the first row that may be of the same dialog as rule i:
// the one under the nearest text at column 0 above it, rules left out, else
// the screen's first.
func dialogStretch(lines []screenLine, i int) int {
	for i--; i >= 0; i-- {
		if atColumnZero(lines[i]) && !isTopBorder(lines[i].text) && !isDashedRule(strings.TrimSpace(lines[i].text)) {
			return i + 1
		}
	}
	return 0
}

// claudeDialogHeaders are the headers Claude Code (2.1.329) puts under a
// permission dialog's top edge. A header not listed only leaves the
// view-only card without a title.
var claudeDialogHeaders = map[string]bool{
	"Bash command":       true,
	"PowerShell command": true,
	"Run command":        true,
	"Create file":        true,
	"Overwrite file":     true,
	"Write file":         true,
	"Edit file":          true,
	"Edit notebook":      true,
	"Fetch":              true,
	"Tool use":           true,
}

// findCutDialog reads a permission dialog taller than the pane: Claude Code
// draws a file to create or a long command whole, so its top edge and title
// are above the screen, and kept in no history either (Claude Code 2.1.319,
// Herdr 0.9.5). With no rule at column 0 anywhere above the footer, the
// screen's first row is inside the dialog. Only a permission dialog is
// taken this way, its question ("Do you want to create x?") as the title and
// the rows above it as the body after a "…" row, which says the card, like
// the terminal, does not show the dialog's start. One under a question's
// footer is a question whose header is above the screen.
func findCutDialog(lines []screenLine, footer int, foot footerHints) agentScreen {
	if foot.ask {
		return agentScreen{}
	}
	for _, l := range lines[:footer] {
		if isEdgeRule(l) {
			return agentScreen{} // a dialog taller than the search, or not one
		}
	}
	return cutDialog(lines, footer, foot)
}

// cutDialog reads the rows above footer as a permission dialog whose start
// is not known to be among them; no prompt when they are not one.
func cutDialog(lines []screenLine, footer int, foot footerHints) agentScreen {
	p := parseDialog(lines[:footer], foot)
	if p.Kind != "permission" {
		return agentScreen{}
	}
	head := append([]string{p.Title}, strings.Split(p.Body, "\n")...)
	p.Title = head[len(head)-1]
	p.Body = strings.Join(append([]string{"…"}, head[:len(head)-1]...), "\n")
	// The question names the file to create or edit: dialog text, not a header.
	p.textTitle = true
	p.Cut = true
	return agentScreen{sig: dialogSig(lines), prompt: p}
}

// vimFooterRe: the mode Claude Code's vim editor mode puts first in the
// footer while the pointer is on the free-text option, where Esc leaves
// insert mode instead of cancelling, so the footer has no "Esc to cancel":
// "-- INSERT -- · Enter to select · ↑/↓ to navigate · ctrl+g to edit in Vim",
// from 2.1.339 "-- INSERT -- · ↑/↓ to navigate · Enter to submit · ctrl+g to
// edit in Vim", on a multiSelect question without "Enter to submit".
var vimFooterRe = regexp.MustCompile(`^-- [A-Z]+ -- · (?:Enter to select|↑/↓ to navigate)\b`)

// lowerHintRe is one hint of a footer Claude Code 2.1.341 draws in lower
// case ("↑/↓ to navigate", "enter to select", "esc to cancel"); from 2.1.345 a
// key may be a chord ("ctrl+x r to report unwanted prompt"), from 2.1.353 of
// two modified keys pressed twice ("ctrl+x ctrl+k twice to stop background
// agents"); 2.1.358 ends one that opens another dialog in "›" ("ctrl+x a to
// always deliver ›").
var lowerHintRe = regexp.MustCompile(`^[^\sA-Z]+(?: (?:[^\sA-Z]|[a-z]+\+[^\sA-Z]+))*(?: twice)? to [a-z]+(?: [a-z]+)*(?: ›)?$`)

// isLowerFooter: a footer from Claude Code 2.1.341, in lower case: hints
// alone, joined by " · ", the last "esc to cancel" ("↑/↓ to navigate · ←/→
// to switch · enter to select · esc to cancel" on AskUserQuestion, "enter to
// confirm · esc to cancel" on the folder's trust). A narrow pane keeps only
// the last hints.
func isLowerFooter(t string) bool {
	hints := strings.Split(t, " · ")
	if hints[len(hints)-1] != "esc to cancel" {
		return false
	}
	for _, h := range hints {
		if !lowerHintRe.MatchString(h) {
			return false
		}
	}
	return true
}

// dialogFooterEnds are the hints a dialog footer ends with.
var dialogFooterEnds = []string{"Esc to cancel", "esc to cancel", "ctrl+g to edit in Vim"}

func isDialogFooter(t string) bool {
	t = strings.TrimSpace(t)
	return strings.Contains(t, "Esc to cancel") || isLowerFooter(t) ||
		(vimFooterRe.MatchString(t) && strings.HasSuffix(t, "ctrl+g to edit in Vim"))
}

// wrappedFooter reports a footer a narrow pane wrapped onto two rows: only
// the end of its last hint ("… · Esc to" / "cancel") may move to the last
// row, and the row above is not a whole footer on its own.
func wrappedFooter(prev, last string) bool {
	prev, last = strings.TrimSpace(prev), strings.TrimSpace(last)
	if last == "" || isDialogFooter(prev) {
		return false
	}
	joined := prev + " " + last
	for _, end := range dialogFooterEnds {
		if strings.HasSuffix(end, last) && strings.HasSuffix(joined, end) {
			return isDialogFooter(joined)
		}
	}
	return false
}

// findSubmitTab recognises the Submit tab of a wizard, which has no footer:
// a rule, the tab row right under it with Submit the tab open, no other rule,
// and its options as the last rows. Anything else is not a dialog.
func findSubmitTab(lines []screenLine) agentScreen {
	n := len(lines)
	if !optionRowRe.MatchString(strings.TrimSpace(lines[n-1].text)) {
		return agentScreen{}
	}
	for i := n - 2; i >= 1 && i >= n-claudeMaxDialogRows; i-- {
		t := strings.TrimSpace(lines[i].text)
		if isBareRule(t) || isDashedRule(t) {
			return agentScreen{}
		}
		if !isQuestionTabs(t) {
			continue
		}
		if !isEdgeRule(lines[i-1]) {
			return agentScreen{}
		}
		// The options close the dialog: no row of another kind below them.
		first := n - 1
		for first > i+1 && optionRowRe.MatchString(strings.TrimSpace(lines[first-1].text)) {
			first--
		}
		for _, l := range lines[i+1 : first] {
			if optionRowRe.MatchString(strings.TrimSpace(l.text)) {
				return agentScreen{}
			}
		}
		p := parseQuestion(lines[i:], false)
		if p.Kind != "select" || !submitOpen(p.Steps) || p.Options[0].Label != "Submit answers" {
			return agentScreen{}
		}
		return agentScreen{sig: dialogSig(lines[i-1:]), prompt: p}
	}
	return agentScreen{}
}

// dialogSig identifies a dialog by its rows from the top edge down, without
// the pointer, so moving the pointer is the same dialog. The open tab is part
// of it: two tabs can read the same.
func dialogSig(rows []screenLine) string {
	rows, _ = withoutBlockCountdown(rows)
	h := sha256.New()
	for _, l := range rows {
		h.Write([]byte(strings.TrimRight(strings.ReplaceAll(l.text, "❯", " "), " ")))
		h.Write([]byte{'\n'})
		if t := strings.TrimSpace(l.text); isQuestionTabs(t) || isAskTabs(t) {
			h.Write([]byte(l.hl))
			h.Write([]byte{'\n'})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// blockCountdownRe is the row Claude Code (2.1.321) draws above the question
// of a dialog it refuses by itself when nobody answers in time (auto mode): the
// time as "0:35", or "about 35 seconds" / "about 2 minutes". A narrow pane
// wraps it, so the rows are matched joined.
var blockCountdownRe = regexp.MustCompile(`^(?:⚠\x{FE0F}?\s*)?Claude Code will automatically block this request in (?:\d+:\d{2}|about \d+ (?:second|minute)s?), to avoid holding up an unattended session$`)

// withoutBlockCountdown returns rows without Claude Code's countdown to
// refusing the dialog. Its time changes every second: left in, each poll would
// read another dialog, so the promptId a client holds is refused as changed
// before it can be answered and the card is drawn anew (its scroll back at the
// top). Only the countdown right above the dialog's own question is dropped
// (one blank row or more between them, the question up to three rows, right
// above the option block), never a row of the command that reads the same,
// which the card must show. rows may end with the dialog's footer. found
// reports a countdown dropped.
func withoutBlockCountdown(rows []screenLine) (kept []screenLine, found bool) {
	end := len(rows)
	if footer, ok := dialogFooter(rows); ok {
		end = aboveMoreLines(rows, footer)
	}
	start, _, _, ok := optionBlock(rows[:end])
	if !ok || !asksAbove(rows, start) {
		return rows, false
	}
	blank := func(i int) bool { return strings.TrimSpace(rows[i].text) == "" }
	q := start
	for q > 0 && !blank(q-1) && !isDashedRule(strings.TrimSpace(rows[q-1].text)) {
		q--
	}
	last := q - 1
	for last >= 0 && blank(last) {
		last--
	}
	if q == start || start-q > 3 || last < 0 {
		return rows, false
	}
	joined := ""
	for i := last; i >= 0 && i > last-4; i-- {
		joined = strings.TrimSpace(strings.TrimSpace(rows[i].text) + " " + joined)
		if blockCountdownRe.MatchString(joined) {
			return append(append([]screenLine(nil), rows[:i]...), rows[last+1:]...), true
		}
	}
	return rows, false
}

// optionAt is the option a row reads as: its number and label, the column the
// number starts at, and whether the ❯ is on it.
func optionAt(l screenLine) (o PromptOption, col int, pointer, ok bool) {
	t := strings.TrimSpace(l.text)
	m := optionRowRe.FindStringSubmatch(t)
	if m == nil {
		return o, 0, false, false
	}
	o.Index, _ = strconv.Atoi(m[1])
	o.Label = strings.TrimSpace(m[2])
	return o, optionColumn(l.text), strings.HasPrefix(t, "❯"), true
}

// optionBlock reads the options that end a permission dialog or a menu, region
// being its rows above the footer: the rows from option 1 down to the last row
// with text, each an option numbered in order at the column of the one under
// the pointer, or a row of an option's detail, deeper than that, with no blank
// row between them and one ❯ in all. What the dialog asks about (a command, a
// file) can hold rows that read the same, at any column, but only above the
// question, so they are never in that block. start is the row of option 1,
// pointer the number under the ❯; ok is false when the rows are not such a
// block, and which options the dialog has is then not known.
func optionBlock(region []screenLine) (start int, opts []PromptOption, pointer int, ok bool) {
	end := len(region)
	for end > 0 && strings.TrimSpace(region[end-1].text) == "" {
		end--
	}
	col := -1
	for i := end - 1; i >= 0 && col < 0; i-- {
		if _, c, pointed, _ := optionAt(region[i]); pointed {
			col = c
		}
	}
	if col < 0 {
		return 0, nil, 0, false
	}
	pointers := 0
	var detail []string // the rows under the option above, the last first
	for i := end - 1; i >= 0; i-- {
		t := strings.TrimSpace(region[i].text)
		if strings.HasPrefix(t, "❯") {
			pointers++
		}
		o, c, pointed, isOption := optionAt(region[i])
		if !isOption || c != col {
			if t == "" || optionColumn(region[i].text) <= col {
				return 0, nil, 0, false
			}
			detail = append(detail, t)
			continue
		}
		slices.Reverse(detail)
		o.Detail = strings.Join(detail, " ")
		detail = nil
		opts = append(opts, o)
		if pointed {
			pointer = o.Index
		}
		if o.Index == 1 {
			start = i
			break
		}
	}
	slices.Reverse(opts)
	for i, o := range opts {
		if o.Index != i+1 {
			return 0, nil, 0, false
		}
	}
	return start, opts, pointer, len(opts) > 0 && pointers == 1
}

// asksAbove reports whether a question ends right above the option block that
// starts at row start, blank rows aside: a row less deep than the options that
// ends in "?".
func asksAbove(rows []screenLine, start int) bool {
	q := start - 1
	for q >= 0 && strings.TrimSpace(rows[q].text) == "" {
		q--
	}
	return q >= 0 && strings.HasSuffix(rows[q].text, "?") && optionColumn(rows[q].text) < optionColumn(rows[start].text)
}

// isQuestionDialog: the first row of a dialog is AskUserQuestion's: a
// question's header ("☐ Size", "Ask · Size") or its tab row, or the start of
// one a narrow pane wrapped. Only that row tells: what a permission dialog
// asks about can hold one that reads the same.
func isQuestionDialog(region []screenLine) bool {
	for _, l := range region {
		if t := strings.TrimSpace(l.text); t != "" && !isDashedRule(t) {
			return t == "←" || isQuestionTabs(t) || isAskTabs(t) || strings.HasPrefix(t, askOnePrefix) || strings.HasPrefix(t, "☐")
		}
	}
	return false
}

// parseDialog reads a dialog from its rows between the top edge and the
// footer. A question has both a question's first row and a question's footer:
// the top edge may be a rule that a permission dialog's own text draws, and
// the row under it then says nothing of the dialog, but its footer does. With
// a first row and a footer that do not agree, and no "Tab to amend" that
// settles it, the dialog is unsupported.
func parseDialog(region []screenLine, foot footerHints) *AgentPrompt {
	asks := isQuestionDialog(region)
	if asks && foot.ask {
		return parseQuestion(region, foot.preview)
	}
	unsure := foot.preview || (asks && !foot.amend) || (foot.ask && !foot.menu)
	return parsePermission(region, unsure, foot.menu)
}

// parsePermission reads a permission dialog or a menu: its options are the
// block that ends it (optionBlock), and every row above that block is its
// title and body, those that read as options, a pointer or a tab row too.
// Without such a block, or with one that no question or menu footer explains,
// it is unsupported, as is any dialog that is not known to be one (unsure).
func parsePermission(region []screenLine, unsure, menu bool) *AgentPrompt {
	region, autoBlock := withoutBlockCountdown(region)
	p := &AgentPrompt{Kind: "unsupported", AutoBlock: autoBlock}
	start, opts, pointer, ok := optionBlock(region)
	ok = ok && !unsure && len(opts) <= 9
	headEnd := start
	if !ok {
		// Nothing is answered from this card: it shows the rows down to the
		// last one that reads as option 1, all of them without one.
		headEnd = len(region)
		for i, l := range region {
			if o, _, _, isOption := optionAt(l); isOption && o.Index == 1 {
				headEnd = i
			}
		}
	}
	var head []string
	for _, l := range region[:headEnd] {
		// The dialog's own ╌ rules are drawn from column 0, what they frame
		// is not.
		if t := strings.TrimSpace(l.text); t != "" && !(isDashedRule(t) && atColumnZero(l)) {
			head = append(head, t)
		}
	}
	// The body and option details are kept whole, never cut: the card must
	// show all a dialog asks before it is answered. The dialog search bounds
	// them (claudeMaxDialogRows).
	if len(head) > 0 {
		p.Title = head[0]
		p.Body = strings.Join(head[1:], "\n")
	}
	if !ok {
		return p
	}
	p.pointer = pointer
	switch {
	case len(head) > 1 && asksAbove(region, start):
		// A permission dialog asks "Do you want to …?" right above its
		// options; a picker (/model) states what it does instead.
		p.Kind = "permission"
	case menu && len(head) > 0:
		// Any other menu with a footer of the keys that pick (isMenuFooter):
		// picked with the arrows, the pointer seen on each row, and Enter,
		// whatever its digits do.
		p.Kind, p.menu, p.arrowSelect = "select", true, true
	default:
		return p
	}
	// Only the last option is drawn over a row of the one above it, and only
	// when that one wraps; the row it lost is marked as cut.
	if n := len(opts); p.Kind == "permission" && n > 1 && opts[n-2].Detail != "" {
		if label := refusalLabel(opts[n-1].Label); label != opts[n-1].Label {
			opts[n-1].Label = label
			opts[n-2].Detail += " …"
		}
	}
	p.Options = opts
	return p
}

// questionBlock is optionBlock for a question, whose options end otherwise:
// "Chat about this", numbered or not, comes last, under a rule of its own, and
// a "Next" or "Submit" row under the options, either of which the ❯ may be on;
// typed text and previews may hold blank rows. The options' numbers stand two
// columns right of the ❯, which is the least deep one: typed text is deeper.
// An option's detail is at that column or deeper. A numbered list in the
// question is above option 1, so never in the block.
// start is the row of option 1, col the column of the numbers.
func questionBlock(region []screenLine, preview bool) (start, col int, ok bool) {
	indent := func(l screenLine) int {
		return utf8.RuneCountInString(l.text) - utf8.RuneCountInString(strings.TrimLeft(l.text, " "))
	}
	gutter := -1
	for _, l := range region {
		if n := indent(l); strings.HasPrefix(strings.TrimSpace(l.text), "❯") && (gutter < 0 || n < gutter) {
			gutter = n
		}
	}
	if gutter < 0 {
		return 0, 0, false
	}
	col = gutter + 2
	pointers, rows := 0, 0
	chat, ruled := false, false // the last row is "Chat about this", its rule passed
	for i := len(region) - 1; i >= 0; i-- {
		t := strings.TrimSpace(region[i].text)
		if preview {
			t = beforePreview(t)
		}
		if t == "" {
			continue
		}
		if isEdgeRule(region[i]) {
			if !chat || ruled || rows != 1 {
				return 0, 0, false
			}
			ruled = true
			continue
		}
		rows++
		if strings.HasPrefix(t, "❯") && indent(region[i]) == gutter {
			pointers++
		}
		o, c, _, isOption := optionAt(region[i])
		isOption = isOption && c == col
		if rows == 1 && (strings.TrimSpace(strings.TrimPrefix(t, "❯")) == "Chat about this" || (isOption && o.Label == "Chat about this")) {
			chat = true
			continue
		}
		switch {
		case isOption && o.Index == 1:
			return i, col, pointers == 1
		case !isOption && optionColumn(region[i].text) < col && !isMultiEndRow(t):
			return 0, 0, false
		}
	}
	return 0, 0, false
}

// parseQuestion reads a dialog of AskUserQuestion. Its options are those of
// questionBlock; what is above them is the question. Without that block it is
// unsupported.
func parseQuestion(region []screenLine, preview bool) *AgentPrompt {
	type opt struct {
		PromptOption
		row     int
		pointer bool // the ❯ is on this row
		faint   bool // the label is drawn faint (a placeholder)
		rows    []string
	}
	var opts []opt
	var steps []PromptStep
	first, col, known := questionBlock(region, preview)
	if !known {
		first = len(region)
	}
	wizard := false
	// Options with previews: each option row carries the preview of the
	// option under the pointer on its right. Only the left part is the
	// option; rows of the preview alone, and the "Notes" row, are not.
	ruled := false // a rule came after the options
	boxed := false // an option row with a preview beside it
	// From 2.1.339 the dialog's first row is "Ask" and the tabs
	// ("Ask  Size ✔   Drink   Submit"), or "Ask · Size" for one question.
	askRow, askOne := -1, false
	for i, l := range region {
		if t := strings.TrimSpace(l.text); t != "" {
			if isAskTabs(t) {
				askRow, wizard = i, true
			} else if strings.HasPrefix(t, askOnePrefix) {
				askRow, askOne = i, true
			}
			break
		}
	}
	for i, l := range region {
		t := strings.TrimSpace(l.text)
		if i >= first && previewSplitRe.MatchString(t) && optionRowRe.MatchString(t) {
			boxed = true
		}
		if preview {
			t = beforePreview(t)
		}
		if i == askRow && wizard {
			steps = askSteps(l)
		}
		if isQuestionTabs(t) {
			wizard = true
			if strings.HasPrefix(t, "←") && strings.HasSuffix(t, "→") {
				steps = questionSteps(l)
			}
		}
		// A row of an option's detail sits deeper than the options, so one
		// wrapped to start with a number ("403. …") is not an option.
		m := optionRowRe.FindStringSubmatch(t)
		if m != nil && (i < first || optionColumn(l.text) != col) {
			m = nil
		}
		if m != nil {
			idx, _ := strconv.Atoi(m[1])
			label := strings.TrimSpace(m[2])
			faint := !strings.Contains(l.solid, label)
			opts = append(opts, opt{PromptOption{Index: idx, Label: label}, i, strings.HasPrefix(t, "❯"), faint, nil})
			continue
		}
		if len(opts) > 0 && isBareRule(t) {
			ruled = true
		}
		// An unnumbered row below the rule ("Chat about this" of a question
		// with previews) belongs to no option.
		if len(opts) > 0 && !ruled && t != "" && !isBareRule(t) && !isDashedRule(t) {
			o := &opts[len(opts)-1]
			o.Detail = strings.TrimSpace(o.Detail + " " + t)
			o.rows = append(o.rows, t)
		}
	}
	// The head of the dialog: rows above the first option (all rows when
	// the options are not known).
	var head []string
	for i, l := range region[:first] {
		t := strings.TrimSpace(l.text)
		// The tab row of AskUserQuestion is navigation, not the question:
		// the card's title is the question under it.
		if t != "" && !isDashedRule(t) && !isQuestionTabs(t) && !(i == askRow && wizard) {
			if wizard || askOne {
				t = withoutQuoteBar(l, t)
			}
			if i == askRow {
				t = strings.TrimSpace(strings.TrimPrefix(t, askOnePrefix))
			}
			head = append(head, t)
		}
	}
	p := &AgentPrompt{Kind: "unsupported", Steps: steps}
	// The body and option details are kept whole, never cut: the card must
	// show all a dialog asks before it is answered. The dialog search bounds
	// them (claudeMaxDialogRows).
	if len(head) > 0 {
		p.Title = strings.TrimSpace(strings.TrimPrefix(head[0], "☐"))
		p.Body = strings.Join(head[1:], "\n")
		p.titleAsks = wizard
	}
	for _, o := range opts {
		if o.pointer {
			p.pointer = o.Index
		}
	}
	// multiSelect: every option but "Chat about this" has a box.
	multi, ticks, endRow := false, 0, false
	for _, o := range opts {
		if _, ok := cutCheckbox(o.Label); ok {
			ticks++
		}
	}
	if ticks > 0 && (ticks == len(opts) || (ticks == len(opts)-1 && opts[len(opts)-1].Label == "Chat about this")) {
		multi = true
	}
	// The free-text option of a question is the last one above "Chat about
	// this": its label is "Type something" until text is typed into it, then
	// the text. With the pointer on it a digit is typed into that text, so
	// the question needs the terminal. The Submit tab has none.
	free := -1
	if !preview && !submitOpen(steps) && len(opts) > 0 {
		free = len(opts) - 1
		if opts[free].Label == "Chat about this" {
			free--
		}
		if free >= 0 {
			o := &opts[free]
			// A multiSelect question draws its "Next" (or, alone, "Submit")
			// row under that option.
			if multi && len(o.rows) > 0 && isMultiEndRow(o.rows[len(o.rows)-1]) {
				endRow = true
				p.onSubmitRow = strings.HasPrefix(o.rows[len(o.rows)-1], "❯")
				o.rows = o.rows[:len(o.rows)-1]
				o.Detail = strings.Join(o.rows, " ")
			}
			label, checked := o.Label, false
			if multi {
				label, checked = checkbox(label)
			}
			// The placeholder is drawn faint under the pointer, so text typed
			// to read the same is not taken for it.
			empty := freeTextPlaceholders[label] && (!o.pointer || o.faint)
			p.free = freeField{index: o.Index, value: strings.Join(append([]string{label}, o.rows...), " "), empty: empty, checked: checked}
		}
		if free >= 0 && opts[free].pointer {
			return p
		}
	}
	// A preview the footer does not announce: a digit might only move the
	// pointer, so the question is left to the terminal.
	if boxed && !preview {
		return p
	}
	// A wizard is answered one tab at a time, so the whole tab row must be
	// read and the tab open known: a digit answers that tab only, or on a
	// multiSelect tab toggles one option. A single multiSelect question had
	// "✔ Submit" as its second tab; from 2.1.339 it has no tab row but a
	// Submit row of its own (submitRow), which must be on screen.
	p.submitRow = multi && askOne && endRow
	if (wizard && !wholeTabs(steps)) || (multi && !wizard && !p.submitRow) || len(opts) == 0 {
		return p
	}
	// Numbering must read 1, 2, ... so a numbered list in the body is not
	// mistaken for the options.
	for i, o := range opts {
		if o.Index != i+1 {
			return p
		}
	}
	var keep []PromptOption
	for i, o := range opts {
		// Empty, the free-text option is answered with FreeText. Holding
		// text, it is an option of a multiSelect tab like the others (its
		// digit toggles it); on a single-choice question its digit only
		// moves the pointer into the text, so it is not one to send.
		if i == free && (p.free.empty || !multi) {
			continue
		}
		if multi {
			o.Label, o.Checked = checkbox(o.Label)
		}
		keep = append(keep, o.PromptOption)
	}
	if len(keep) == 0 || len(keep) > 9 {
		return p
	}
	p.moveThenEnter = preview && !multi
	p.Kind = "select"
	if multi {
		p.Kind = "multiselect"
	}
	p.Options = keep
	// A multiSelect tab is typed into by moving the pointer down to the
	// option one row at a time (a digit there only toggles it), so the
	// pointer must be on an option above it.
	if free >= 0 && p.free.empty && (!multi || (p.pointer >= 1 && p.pointer < p.free.index)) {
		label, _ := checkbox(opts[free].Label)
		p.FreeText = &PromptFreeText{Index: p.free.index, Label: label}
	}
	return p
}

// refusalLabel is the label of a permission dialog's option without what
// Claude Code left of a row it drew it over. Claude Code 2.1.288 can lay out
// a wrapped option (a long path cut mid-word) one row shorter than it draws
// it, then draws the next option on that last row without clearing its end:
// "3. No" over "      project" reads "3. Nooject", on tmux and Herdr alike.
// The last option of a permission dialog refuses with "No" or "No, and …",
// so anything else after "No" there is from that row.
func refusalLabel(label string) string {
	if rest, ok := strings.CutPrefix(label, "No"); ok && rest != "" && !strings.HasPrefix(rest, ",") {
		return "No"
	}
	return label
}

// optionColumn is the column an option row's number starts at: after the
// indent and the pointer.
func optionColumn(row string) int {
	rest := strings.TrimLeft(row, " ")
	col := utf8.RuneCountInString(row) - utf8.RuneCountInString(rest)
	if after, ok := strings.CutPrefix(rest, "❯"); ok {
		trimmed := strings.TrimLeft(after, " ")
		col += 1 + utf8.RuneCountInString(after) - utf8.RuneCountInString(trimmed)
	}
	return col
}

// withoutQuoteBar is a question row without the faint "│" Claude Code draws
// at the start of each row of an AskUserQuestion question (2.1.337). A
// permission dialog draws one before its command too, kept there.
func withoutQuoteBar(l screenLine, t string) string {
	rest, ok := strings.CutPrefix(t, "│")
	if !ok {
		return t
	}
	if col := utf8.RuneCountInString(l.text) - utf8.RuneCountInString(strings.TrimLeft(l.text, " ")); col < utf8.RuneCountInString(l.solid) && []rune(l.solid)[col] != ' ' {
		return t // drawn solid: part of the text
	}
	return strings.TrimSpace(rest)
}

// isMultiEndRow: the unnumbered row a multiSelect question draws under its
// free-text option, which Enter on leaves the question.
func isMultiEndRow(t string) bool {
	t = strings.TrimSpace(strings.TrimPrefix(t, "❯"))
	return t == "Next" || t == "Submit"
}

// previewSplitRe: where the preview box starts on a row of options with
// previews (two spaces or more, then the box's left edge).
var previewSplitRe = regexp.MustCompile(`\s{2,}[┌│└├╭╰]`)

// beforePreview is a row of a question with previews without the preview:
// the option part of an option row, nothing for a row of the preview alone
// or for the "Notes" row. Cut at the box, not at a column, since a wide
// character takes two columns but one rune.
func beforePreview(t string) string {
	if strings.HasPrefix(t, "Notes:") || strings.ContainsAny(firstRune(t), "┌│└├╭╰") {
		return ""
	}
	if m := previewSplitRe.FindStringIndex(t); m != nil {
		return strings.TrimSpace(t[:m[0]])
	}
	return t
}

func firstRune(s string) string {
	_, n := utf8.DecodeRuneInString(s)
	return s[:n]
}

// checkbox splits a multiSelect label ("[✔] Milk") into its text and
// whether it is ticked.
func checkbox(label string) (string, bool) {
	if box, ok := cutCheckbox(label); ok {
		return strings.TrimSpace(label[len(box):]), box != "[ ]"
	}
	return label, false
}

// cutCheckbox returns the box a label starts with.
func cutCheckbox(label string) (string, bool) {
	for _, box := range []string{"[ ]", "[✔]", "[x]"} {
		if strings.HasPrefix(label, box) {
			return box, true
		}
	}
	return "", false
}

// isQuestionTabs: the tab row AskUserQuestion draws above its question
// ("←  ☐ Size  ☐ Drink  ✔ Submit  →"), or a part of it a narrow pane cut or
// wrapped, so such a row is never read as the question.
func isQuestionTabs(t string) bool {
	return (strings.HasPrefix(t, "←") || strings.HasSuffix(t, "→")) &&
		(strings.Contains(t, "Submit") || strings.ContainsAny(t, "☐☒"))
}

// askOnePrefix starts the first row of a dialog with one question (2.1.339):
// "Ask · " and the question's header.
const askOnePrefix = "Ask · "

// freeTextPlaceholders: the label of a question's free-text option while
// nothing is typed into it ("Type something else" from 2.1.339).
var freeTextPlaceholders = map[string]bool{"Type something": true, "Type something.": true, "Type something else": true}

// isAskTabs: the tab row of AskUserQuestion from 2.1.339, "Ask" then the
// tabs, each two spaces or more from the next ("Ask  Size ✔   Drink   Submit").
// Only the first row of a dialog is read as one.
func isAskTabs(t string) bool {
	return strings.HasPrefix(t, "Ask  ")
}

// askSteps reads that row: the tabs are the runs of text two spaces or more
// apart after "Ask", an answered one ends in " ✔", and the one open is drawn
// in reverse video. A row a narrow pane cut does not end in Submit, so it is
// not read whole (wholeTabs).
func askSteps(l screenLine) []PromptStep {
	text := []rune(l.text)
	hl := []rune(l.hl)
	var steps []PromptStep
	seen := false // "Ask" was passed
	for i := 0; i < len(text); {
		if text[i] == ' ' {
			i++
			continue
		}
		start, end := i, i
		for end < len(text) && !(text[end] == ' ' && (end+1 >= len(text) || text[end+1] == ' ')) {
			end++
		}
		i = end
		if !seen {
			seen = true
			continue
		}
		label, answered := strings.CutSuffix(string(text[start:end]), " ✔")
		step := PromptStep{Label: strings.TrimSpace(label), Answered: answered}
		for k := start; k < end && k < len(hl); k++ {
			if hl[k] != ' ' {
				step.Current = true
				break
			}
		}
		steps = append(steps, step)
	}
	return steps
}

// questionSteps reads the tab row: each tab starts at its mark (☐ open, ☒
// answered, ✔ Submit), and the tab drawn on a background is the one open.
func questionSteps(l screenLine) []PromptStep {
	text := []rune(l.text)
	hl := []rune(l.hl)
	var steps []PromptStep
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		label := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(string(text[start+1:end])), "→"))
		step := PromptStep{Label: label, Answered: text[start] == '☒'}
		for k := start; k < end && k < len(hl); k++ {
			if hl[k] != ' ' {
				step.Current = true
				break
			}
		}
		if label != "" {
			steps = append(steps, step)
		}
	}
	for i, r := range text {
		if r == '☐' || r == '☒' || r == '✔' {
			flush(i)
			start = i
		}
	}
	flush(len(text))
	return steps
}

// wholeTabs: a tab row read whole, from "←" to "→" (a row cut or wrapped by
// a narrow pane is not), with at least one question, Submit last, and one
// tab open.
func wholeTabs(steps []PromptStep) bool {
	return len(steps) >= 2 && steps[len(steps)-1].Label == "Submit" && currentStep(steps) >= 0
}

// currentStep is the index of the one tab open, or -1 when it is not known.
func currentStep(steps []PromptStep) int {
	cur := -1
	for i, s := range steps {
		if s.Current {
			if cur >= 0 {
				return -1
			}
			cur = i
		}
	}
	return cur
}

// submitOpen: the tab open is the last one, Submit.
func submitOpen(steps []PromptStep) bool {
	c := currentStep(steps)
	return c >= 0 && c == len(steps)-1 && steps[c].Label == "Submit"
}

// isDashedRule: the ╌ rows around a command or a diff in a permission dialog.
func isDashedRule(s string) bool {
	t := strings.TrimSpace(s)
	return t != "" && strings.Trim(t, "╌") == ""
}

// draftShows reports whether the box shows text after it was pasted into an
// empty box: the text itself, or the token the agent shows for a long paste:
// Claude Code's "[Pasted text #3 +28 lines]" (28 is the number of newlines),
// Codex's "[Pasted Content 1200 chars]" (characters, newlines included).
func draftShows(draft, text string) bool {
	if m := codexPastedTokenRe.FindStringSubmatch(draft); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n == utf8.RuneCountInString(text)
	}
	if m := pastedTokenRe.FindStringSubmatch(draft); m != nil {
		nl := strings.Count(text, "\n")
		if m[1] == "" {
			return nl == 0
		}
		n, _ := strconv.Atoi(m[1])
		return n == nl
	}
	strip := func(s string) string { return strings.Join(strings.Fields(s), "") }
	return draft != "" && strip(draft) == strip(text)
}

// draftIsText reports whether the box shows text itself: draftShows without
// the long-paste tokens, which carry a count and not the text, so another
// paste of the same size reads the same.
func draftIsText(draft, text string) bool {
	if pastedTokenRe.MatchString(draft) || codexPastedTokenRe.MatchString(draft) {
		return false
	}
	return draftShows(draft, text)
}

// draftShowsParts reports whether the box shows a message pasted around
// image tokens: parts[0], a token, parts[1] and so on, each part as
// draftShows reads it (nothing for a blank part). A token is not counted
// twice: text that holds "[Image #N]" itself still matches. Whitespace
// around the tokens is the agent's own.
func draftShowsParts(draft string, parts []string) bool {
	rest := strings.TrimSpace(draft)
	if len(parts) == 1 {
		return partShows(rest, parts[0])
	}
	for _, loc := range imageTokenRe.FindAllStringIndex(rest, -1) {
		if partShows(strings.TrimSpace(rest[:loc[0]]), parts[0]) && draftShowsParts(rest[loc[1]:], parts[1:]) {
			return true
		}
	}
	return false
}

// partShows: seg, trimmed, shows part of a message.
func partShows(seg, part string) bool {
	if strings.TrimSpace(part) == "" {
		return seg == ""
	}
	return draftShows(seg, part)
}
