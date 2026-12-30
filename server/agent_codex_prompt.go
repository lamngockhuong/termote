package main

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Reading a Codex screen: whether its composer is at the bottom and empty,
// and which approval dialog is open. Pure functions over a capture with SGR
// escapes, checked against screens recorded from Codex 0.159.3, 0.160.0 and
// 0.162.0 on tmux and herdr, 0.162.1 on psmux, 0.167.0 on herdr and 0.175.0
// on tmux (testdata/codex/screens). The composer is a "›" row at column 0
// with the model and shortcut hints under it; from 0.175.0 a rule of "─"
// runs above and under it, which the reader steps over. An approval
// dialog replaces the composer with its title, its fields, numbered options
// (the one under the pointer drawn in reverse video on tmux, on a background
// on herdr) and a footer as the last row. Another dialog (/model, its effort
// step, a rate-limit or new-model prompt) is drawn the same way with a footer
// of key hints ("enter select · esc back", "enter/esc confirm · ^c quit").
// Anything not recognised is "not ready", as for Claude Code.

const (
	// codexMaxFooterRows: the rows Codex draws under the composer (a blank
	// row or, from 0.175.0, a rule, the model and directory, the shortcut
	// hints).
	codexMaxFooterRows = 4
	// codexMaxBoxRows bounds a wrapped draft in the composer.
	codexMaxBoxRows = 100
	// codexMaxStatusRows: how far above the composer the working line is
	// looked for (it sits over a blank row and the usage warning).
	codexMaxStatusRows = 6
	// codexQueueHeader heads the messages Codex queued for after its turn,
	// as Codex 0.164.0 words it (0.164.0-queued-followup): renamed, the
	// working line over a long queue is missed and the rollout status decides
	codexQueueHeader = "• Queued follow-up inputs"
	// codexMaxDialogRows bounds how far up a dialog is searched for.
	codexMaxDialogRows = 80
)

// codexApprovalFooter ends both approval dialogs Codex 0.159.3 and 0.160.0
// draw.
const codexApprovalFooter = "Press enter to confirm or esc to cancel"

// codexApprovalTitles are the approval dialogs this code answers.
var codexApprovalTitles = map[string]bool{
	codexRunTitle: true,
	"Would you like to make the following edits?": true,
}

// codexLeftOutRe: the row Codex draws in place of the rows of a command it
// left out ("[… 29 lines] ctrl + a view all").
var codexLeftOutRe = regexp.MustCompile(`^\[… \d+ `)

const codexRunTitle = "Would you like to run the following command?"

var (
	// codexOptionRe: an option row, "› 1. Yes, proceed (y)" under the
	// pointer, "  2. …" otherwise.
	codexOptionRe = regexp.MustCompile(`^(?:› )?(\d+)\.\s+(.+)$`)
	// codexOptionKeyRe: the key Codex shows at the end of an option.
	codexOptionKeyRe = regexp.MustCompile(`^(.+?)\s+\([a-z]+\)$`)
	// codexKeyFooterRe: the key hints a dialog other than an approval ends
	// with, a key and what it does, separated by " · ": "enter select · esc
	// back", "enter default · s session · esc back" (/model, Codex 0.162.1),
	// "enter/esc confirm · ^c quit" (a new-model prompt, 0.167.0). The first
	// key is enter, esc, space or tab; the composer's own hint row ("tab to
	// queue message   100% context left") has no " · " between hints.
	codexKeyFooterRe = regexp.MustCompile(`^(?:enter|esc|space|tab)(?:/\S+)? [a-z]+(?:[ /][a-z]+)*(?: · \S+ [a-z]+(?:[ /][a-z]+)*)+$`)
	// codexWorkingRe: the working line, which may go on with background
	// terminals ("… esc to interrupt) · 1 background terminal running").
	codexWorkingRe = regexp.MustCompile(`^• .*\besc to interrupt\)`)
)

// agentScreenReaders are the agents whose screen is read; nothing is typed
// into another agent.
var agentScreenReaders = map[string]func(string) agentScreen{
	"claude": readClaudeScreen,
	"codex":  readCodexScreen,
}

// readAgentScreen classifies a capture with the reader of agent; an agent
// without one is never ready.
func readAgentScreen(agent, capture string) agentScreen {
	if read, ok := agentScreenReaders[agent]; ok {
		return read(capture)
	}
	return agentScreen{}
}

// readCodexScreen classifies a capture of the Codex TUI.
func readCodexScreen(capture string) agentScreen {
	lines := parseScreen(capture)
	if sc, ok := findCodexApproval(lines); ok {
		return sc
	}
	if sc, ok := findCodexTrustDialog(lines); ok {
		return sc
	}
	if sc, ok := findCodexComposer(lines); ok {
		return sc
	}
	return findCodexDialog(lines)
}

// atColumnZero: a row whose text starts at the left edge (a history cell, the
// composer, the option under the pointer), not an indented one.
func atColumnZero(l screenLine) bool {
	return l.text != "" && !strings.HasPrefix(l.text, " ")
}

// codexRule: a row that is only a horizontal rule, the one Codex 0.175.0
// draws above and under the composer (0.175.0-input-empty).
func codexRule(l screenLine) bool {
	t := strings.TrimSpace(l.text)
	return t != "" && strings.Trim(t, "─") == ""
}

// findCodexComposer looks for the composer at the bottom: a "›" row at column
// 0 not drawn in reverse video, its wrapped rows, then at most
// codexMaxFooterRows indented or blank rows. The option under a dialog's
// pointer is drawn in reverse video on tmux; the composer never is, though
// on herdr both get a background, so a dialog is also told by its shape
// (codexDialogAt).
func findCodexComposer(lines []screenLine) (agentScreen, bool) {
	n := len(lines)
	for p := n - 1; p >= 0 && p >= n-1-codexMaxFooterRows-codexMaxBoxRows; p-- {
		if !atColumnZero(lines[p]) || codexRule(lines[p]) {
			continue
		}
		if !strings.HasPrefix(lines[p].text, "›") || strings.TrimSpace(lines[p].rv) != "" {
			return agentScreen{}, false
		}
		// A dialog's selected row: herdr draws it in colours, not reverse
		// video, and it would read as a draft "2. GPT-…".
		if codexDialogAt(lines, p) {
			return agentScreen{}, false
		}
		end := p + 1
		for end < n && end-p <= codexMaxBoxRows && strings.HasPrefix(lines[end].text, "  ") {
			end++
		}
		if n-end > codexMaxFooterRows {
			return agentScreen{}, false
		}
		sc := readCodexComposer(lines[p:end])
		top := codexQueueTop(lines, p)
		sc.working, sc.activity = codexWorking(lines[max(0, top-codexMaxStatusRows):p])
		if top < p {
			sc.queued = codexQueued(lines[top+1 : p])
		}
		return sc, true
	}
	return agentScreen{}, false
}

// codexDialogAt: row p is a numbered option under the pointer ("› 2. …"), a
// footer of key hints ends the screen below it (on one row, or two in a
// narrow pane), and the rows between are indented: the options after it,
// numbered on from p's, the rows they wrap onto, blank rows. A draft that
// starts with "2. " has the composer's hint rows under it instead.
func codexDialogAt(lines []screenLine, p int) bool {
	m := codexOptionRe.FindStringSubmatch(lines[p].text)
	if m == nil || !strings.HasPrefix(lines[p].text, "›") {
		return false
	}
	footer := codexFooterRow(lines, codexKeyFooterRe.MatchString)
	if footer <= p {
		return false
	}
	next, _ := strconv.Atoi(m[1])
	for _, l := range lines[p+1 : footer] {
		if strings.TrimSpace(l.text) == "" {
			continue
		}
		if !atIndent(l) {
			return false
		}
		// An option row is indented two columns; its wrapped rows further.
		if o := codexOptionRe.FindStringSubmatch(l.text[2:]); o != nil {
			if n, _ := strconv.Atoi(o[1]); n != next+1 {
				return false
			}
			next++
		}
	}
	return true
}

// readCodexComposer reads the composer's rows. Codex paints its placeholder
// faint, so a row with nothing solid holds no text.
func readCodexComposer(rows []screenLine) agentScreen {
	var text, solid []string
	for i, r := range rows {
		t, s := r.text, r.solid
		if i == 0 {
			_, size := utf8.DecodeRuneInString(t)
			t, s = t[size:], s[min(size, len(s)):]
		}
		text = append(text, strings.TrimSpace(t))
		solid = append(solid, strings.TrimSpace(s))
	}
	draft := strings.TrimSpace(strings.Join(nonEmpty(text), " "))
	if draft == "" || strings.Join(solid, "") == "" {
		return agentScreen{input: inputEmpty}
	}
	return agentScreen{input: inputDraft, draft: draft}
}

// codexQueueTop is the header row of the "Queued follow-up inputs" block
// right above the composer at row p (each queued message and the edit hint
// indented under it), or p without one: the working line is looked for above
// the block, which grows with every message queued.
func codexQueueTop(lines []screenLine, p int) int {
	for i := p - 1; i >= 0 && i >= p-codexMaxBoxRows; i-- {
		t := lines[i].text
		if strings.TrimSpace(t) == "" || strings.HasPrefix(t, " ") || codexRule(lines[i]) {
			continue
		}
		if strings.TrimSpace(t) == codexQueueHeader {
			return i
		}
		break
	}
	return p
}

// codexWorking: the rows above the composer show the working line
// ("• Working (2s • esc to interrupt)"); Codex works with the composer
// empty, so the composer alone does not say it waits for a message. The
// activity is that line read, nil when its shape is not the one parsed.
func codexWorking(rows []screenLine) (bool, *AgentActivity) {
	for _, l := range rows {
		if t := strings.TrimSpace(l.text); codexWorkingRe.MatchString(t) {
			return true, codexActivityOf(t)
		}
	}
	return false, nil
}

// codexFooter returns the first row of the approval footer when it ends the
// screen: the last row, or the last two of a narrow pane that wraps it.
func codexFooter(lines []screenLine) int {
	return codexFooterRow(lines, func(t string) bool { return t == codexApprovalFooter })
}

// codexFooterRow returns the first row of a footer `is` accepts when it ends
// the screen: the last row, or the last two of a narrow pane that wraps it.
func codexFooterRow(lines []screenLine, is func(string) bool) int {
	n := len(lines)
	if n == 0 {
		return -1
	}
	if is(strings.TrimSpace(lines[n-1].text)) {
		return n - 1
	}
	if n >= 2 && atIndent(lines[n-2]) &&
		is(strings.TrimSpace(lines[n-2].text)+" "+strings.TrimSpace(lines[n-1].text)) {
		return n - 2
	}
	return -1
}

func atIndent(l screenLine) bool { return strings.HasPrefix(l.text, "  ") }

// codexOptions reads the option rows right above row end (blank rows
// skipped): the topmost index of the block and its rows, each option with the
// rows it wraps onto. ok is false when no option block ends there.
func codexOptions(lines []screenLine, end int) (top int, opts [][]screenLine, ok bool) {
	i := end - 1
	for i >= 0 && strings.TrimSpace(lines[i].text) == "" {
		i--
	}
	last := i
	for i >= 0 && i > end-codexMaxDialogRows && strings.TrimSpace(lines[i].text) != "" {
		i--
	}
	top = i + 1
	if top > last {
		return 0, nil, false
	}
	for _, l := range lines[top : last+1] {
		if codexOptionRe.MatchString(strings.TrimSpace(l.text)) {
			opts = append(opts, []screenLine{l})
			continue
		}
		if len(opts) == 0 || !atIndent(l) {
			return 0, nil, false
		}
		opts[len(opts)-1] = append(opts[len(opts)-1], l)
	}
	return top, opts, len(opts) > 0
}

// findCodexApproval recognises an approval dialog whose footer is the last
// row. Its title is the nearest known title above the options with no row at
// column 0 between them. The card is read only, so it never shows less than
// the dialog asks, when another title is in the same stretch (text in the
// command, or a history cell right above), when the dialog's top may be off
// the screen (codexDialogTopShown), or when the body is too long to show
// whole.
func findCodexApproval(lines []screenLine) (agentScreen, bool) {
	footer := codexFooter(lines)
	if footer < 0 {
		return agentScreen{}, false
	}
	optTop, opts, ok := codexOptions(lines, footer)
	if !ok {
		return agentScreen{}, false
	}
	title := -1
	for i := optTop - 1; i >= 0 && i >= footer-codexMaxDialogRows; i-- {
		if atColumnZero(lines[i]) {
			break
		}
		if codexApprovalTitles[strings.TrimSpace(lines[i].text)] {
			title = i
			break
		}
	}
	if title < 0 {
		return findCodexDialog(lines), true
	}
	sc := agentScreen{sig: codexSig(lines[title:])}
	p := &AgentPrompt{Kind: "unsupported", Title: strings.TrimSpace(lines[title].text)}
	sc.prompt = p
	if !codexDialogTopShown(lines, title) {
		return sc, true
	}
	var body []string
	for _, l := range lines[title+1 : optTop] {
		if t := strings.TrimSpace(l.text); t != "" {
			body = append(body, t)
		}
	}
	// Kept whole, never cut: the card shows the whole command it answers.
	p.Body = strings.Join(body, "\n")
	options, ok := codexPromptOptions(opts)
	if !ok {
		return sc, true
	}
	p.Kind = "permission"
	p.Options = options
	p.pointer = codexPointer(opts)
	p.Cut = slices.ContainsFunc(body, codexLeftOutRe.MatchString)
	return sc, true
}

// codexMaxTopRows bounds the blank rows above a dialog's title at the
// screen's top: Codex draws one or two.
const codexMaxTopRows = 3

// codexDialogTopShown: the title found is the dialog's own. No row above it
// is another approval title (one quoted in an earlier history cell aside,
// codexQuoted), and the rows up to the history cell the dialog follows, a
// row at column 0, are any; if the screen's top comes first they are a few
// blank ones. Rows of text reaching the top may be the rest of a command
// whose real title is not shown, the "title" found being a line of that
// command. Codex before 0.148.0 leaves characters of its last drawing in
// column 0 and between words when the pane shrinks: those start no cell
// (codexLeftover), and a title with them in its blanks is still one
// (codexTitleRow).
func codexDialogTopShown(lines []screenLine, title int) bool {
	cell, blank := false, true
	for i := title - 1; i >= 0; i-- {
		switch {
		case codexTitleRow(lines, i):
			if !cell || !codexQuoted(lines, i) {
				return false
			}
		case atColumnZero(lines[i]):
			cell = cell || !codexLeftover(lines[i])
		case strings.TrimSpace(lines[i].text) != "":
			blank = false
		}
	}
	return cell || (blank && title <= codexMaxTopRows)
}

// codexLeftover: a row at column 0 that starts no history cell: the
// composer's pointer alone, or one starting with a box's border ("─ Worked for 2m ───" is the line between
// turns).
func codexLeftover(l screenLine) bool {
	t := strings.TrimSpace(l.text)
	first, _ := utf8.DecodeRuneInString(t)
	return t == "›" || (strings.ContainsRune("│╭╰╮╯─", first) && !strings.HasPrefix(t, "─ "))
}

// codexTitleRow: an approval title starts at row i: whole, or wrapped onto the
// next rows in a narrow pane, whatever its blanks hold (codexTitleAt).
func codexTitleRow(lines []screenLine, i int) bool {
	joined := ""
	for _, l := range lines[i:min(i+codexMaxTitleRows, len(lines))] {
		if strings.TrimSpace(l.text) == "" {
			break
		}
		joined = strings.TrimSpace(joined + " " + strings.TrimSpace(l.text))
		if codexApprovalTitles[joined] {
			return true
		}
	}
	for title := range codexApprovalTitles {
		if codexTitleAt(lines[i:min(i+codexMaxTitleRows, len(lines))], []rune(title), 0) {
			return true
		}
	}
	return false
}

// codexMaxTitleRows bounds the rows a title wraps onto.
const codexMaxTitleRows = 4

// codexTitleAt: title from its rune `from` on is drawn on rows, each at the
// dialog's indent. Codex draws every letter and leaves characters of its last
// drawing only in blank cells, so the letters are all in place and what is in
// the blanks says nothing; a row with another letter among them is other
// text. A first row that ends within the title, two thirds of it shown, is a
// title too: the rest may be cut off.
func codexTitleAt(rows []screenLine, title []rune, from int) bool {
	if len(rows) == 0 {
		return false
	}
	cells := codexCells(rows[0].text)
	cells = cells[min(2, len(cells)):]
	n := from
	for n < len(title) && (title[n] == ' ' || (n-from < len(cells) && cells[n-from] == title[n])) {
		n++
	}
	if n == len(title) {
		return true
	}
	if from == 0 && n*3 >= len(title)*2 && strings.TrimSpace(string(cells[min(n, len(cells)):])) == "" {
		return true
	}
	for k := from + 1; k <= n; k++ {
		if title[k-1] == ' ' && codexTitleAt(rows[1:], title, k) {
			return true
		}
	}
	return false
}

// codexCells is the character in each column of a row: a wide one is followed
// by a blank, a combining mark takes none.
func codexCells(s string) []rune {
	var out []rune
	for _, r := range s {
		switch cellWidth(string(r)) {
		case 1:
			out = append(out, r)
		case 2:
			out = append(out, r, ' ')
		}
	}
	return out
}

// codexQuoted: the title at row i is text of a history cell: the rows right
// above it lead, with no blank one between, to the cell's first ("• …").
func codexQuoted(lines []screenLine, i int) bool {
	for i--; i >= 0 && strings.TrimSpace(lines[i].text) != ""; i-- {
		if atColumnZero(lines[i]) {
			return !codexLeftover(lines[i])
		}
	}
	return false
}

// codexPromptOptions reads numbered options 1, 2, ... each ending in the key
// Codex shows for it ("(y)", "(esc)"), which is left off the label. The
// option is picked by its number, as Codex also takes.
func codexPromptOptions(opts [][]screenLine) ([]PromptOption, bool) {
	if len(opts) > 9 {
		return nil, false
	}
	var out []PromptOption
	for i, rows := range opts {
		var parts []string
		for _, r := range rows {
			parts = append(parts, strings.TrimSpace(r.text))
		}
		m := codexOptionRe.FindStringSubmatch(strings.Join(parts, " "))
		idx, _ := strconv.Atoi(m[1])
		k := codexOptionKeyRe.FindStringSubmatch(m[2])
		if idx != i+1 || k == nil {
			return nil, false
		}
		out = append(out, PromptOption{Index: idx, Label: k[1]})
	}
	return out, true
}

// codexPointer is the number of the option drawn under the pointer, 0 when
// none is.
func codexPointer(opts [][]screenLine) int {
	for i, rows := range opts {
		if strings.HasPrefix(rows[0].text, "›") {
			return i + 1
		}
	}
	return 0
}

// codexTrustForm is a dialog Codex (0.172.0) opens at start that a trust
// card answers: its title, the footer ending it, its options in order, and
// the one (index from 1) that trusts.
type codexTrustForm struct {
	title, footer string
	options       []string
	grants        int
}

// codexTrustForms: the hooks review when a hook is new or changed (its
// second option trusts every hook listed), and the folder access of a folder
// never trusted (its first option trusts the folder, or the repository's
// root).
var codexTrustForms = []codexTrustForm{
	{"Hooks need review", "enter confirm · esc skip",
		[]string{"Review hooks", "Trust all and continue", "Continue without trusting (hooks won't run)"}, 2},
	{"Folder access", "enter continue · esc back",
		[]string{"Trust and continue", "Back to Agent Command Center"}, 1},
}

// findCodexTrustDialog recognises one of codexTrustForms: its footer the
// last row with text, right above it its options in order with one under
// the pointer, and its title first in the rows above them. A digit picks
// some options at once but only moves to others, so they are picked with
// the arrows.
func findCodexTrustDialog(lines []screenLine) (agentScreen, bool) {
	for _, f := range codexTrustForms {
		if sc, ok := findCodexTrustForm(lines, f); ok {
			return sc, true
		}
	}
	return agentScreen{}, false
}

func findCodexTrustForm(lines []screenLine, f codexTrustForm) (agentScreen, bool) {
	n := len(lines)
	for n > 0 && strings.TrimSpace(lines[n-1].text) == "" {
		n--
	}
	lines = lines[:n]
	footer := codexFooterRow(lines, func(t string) bool { return t == f.footer })
	if footer < 0 {
		return agentScreen{}, false
	}
	optTop, opts, ok := codexOptions(lines, footer)
	if !ok || len(opts) != len(f.options) {
		return agentScreen{}, false
	}
	p := &AgentPrompt{Kind: "trust", arrowSelect: true, pointer: codexPointer(opts)}
	for i, rows := range opts {
		var parts []string
		for _, r := range rows {
			parts = append(parts, strings.TrimSpace(r.text))
		}
		m := codexOptionRe.FindStringSubmatch(strings.Join(parts, " "))
		if m == nil || m[1] != strconv.Itoa(i+1) || m[2] != f.options[i] {
			return agentScreen{}, false
		}
		p.Options = append(p.Options, PromptOption{Index: i + 1, Label: m[2], Grants: i+1 == f.grants})
	}
	head := optTop - 1
	for head >= 0 && strings.TrimSpace(lines[head].text) == "" {
		head--
	}
	// The dialog's rows are indented, its paragraphs apart by blank rows:
	// its title is the first row with text of that stretch.
	start := head + 1
	for start > 0 && start > head-codexMaxDialogRows && !atColumnZero(lines[start-1]) {
		start--
	}
	for start <= head && strings.TrimSpace(lines[start].text) == "" {
		start++
	}
	if p.pointer == 0 || start > head || strings.TrimSpace(lines[start].text) != f.title {
		return agentScreen{}, false
	}
	var body []string
	for _, l := range lines[start+1 : head+1] {
		if t := strings.TrimSpace(l.text); t != "" {
			body = append(body, t)
		}
	}
	p.Title = f.title
	p.Body = strings.Join(body, "\n")
	return agentScreen{sig: codexSig(lines[start:]), prompt: p}, true
}

// findCodexDialog recognises a dialog this code does not answer: an option
// under the pointer (in reverse video, or above a footer of key hints,
// codexDialogAt) near the bottom with no composer under it. The card shows
// the rows right above its options and is read only.
func findCodexDialog(lines []screenLine) agentScreen {
	n := len(lines)
	for i := n - 1; i >= 0 && i >= n-codexMaxDialogRows; i-- {
		l := lines[i]
		if !atColumnZero(l) {
			continue
		}
		if !codexOptionRe.MatchString(l.text) || !strings.HasPrefix(l.text, "›") ||
			(strings.TrimSpace(l.rv) == "" && !codexDialogAt(lines, i)) {
			return agentScreen{}
		}
		top, _, ok := codexOptions(lines, i+1)
		if !ok {
			return agentScreen{}
		}
		head := top - 1
		for head >= 0 && strings.TrimSpace(lines[head].text) == "" {
			head--
		}
		start := head + 1
		for start > 0 && start > head-codexMaxDialogRows && strings.TrimSpace(lines[start-1].text) != "" && !atColumnZero(lines[start-1]) {
			start--
		}
		p := &AgentPrompt{Kind: "unsupported", textTitle: true}
		var rows []string
		for _, l := range lines[start : head+1] {
			rows = append(rows, strings.TrimSpace(l.text))
		}
		if len(rows) > 0 {
			p.Title = rows[0]
			p.Body = strings.Join(rows[1:], "\n")
		}
		return agentScreen{sig: codexSig(lines[start:]), prompt: p}
	}
	return agentScreen{}
}

// codexSig identifies a dialog by its rows from the title down, without the
// pointer, so moving the pointer is the same dialog.
func codexSig(rows []screenLine) string {
	h := sha256.New()
	for _, l := range rows {
		t := l.text
		if strings.HasPrefix(t, "›") {
			t = " " + strings.TrimPrefix(t, "›")
		}
		h.Write([]byte(strings.TrimRight(t, " ")))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}
