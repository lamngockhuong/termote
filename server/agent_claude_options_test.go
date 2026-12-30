package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// "2.1.358-permission-write-numbered" is Claude Code 2.1.358 in tmux 3.6
// (capture-pane -p -e, 60x44) asking to create a file whose text holds
// numbered rows: a row that wraps goes on without a line number, from the
// column of the file's text. "-scrolled" is the same dialog in 16 rows.

const (
	bashCommandRow  = "\x1b[39m touch scratch-one.txt"
	bashQuestionRow = "\x1b[39m Do you want to proceed?"
)

// optionsText is every option with its detail, and the option under the
// pointer.
func optionsText(p *AgentPrompt) string {
	var out []string
	for _, o := range p.Options {
		out = append(out, fmt.Sprintf("%d. %s (%s)", o.Index, o.Label, o.Detail))
	}
	return fmt.Sprintf("%s @%d", strings.Join(out, " | "), p.pointer)
}

// bodyShows reports a row the card does not show, "" when it shows all.
func bodyShows(p *AgentPrompt, rows []string) string {
	have := strings.Split(p.Body, "\n")
	at := 0
	for _, r := range rows {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		for at < len(have) && have[at] != r {
			at++
		}
		if at == len(have) {
			return r
		}
	}
	return ""
}

func replaceRow(t *testing.T, screen, old, repl string) string {
	t.Helper()
	if strings.Count(screen, old) != 1 {
		t.Fatalf("%q is in the fixture %d times", old, strings.Count(screen, old))
	}
	return strings.Replace(screen, old, repl, 1)
}

// A permission dialog's options are the block between its question and its
// footer, whatever its command or file holds, which the card shows whole.
func TestPermissionOptionsAreTheLastBlock(t *testing.T) {
	bash := fixtureText(t, "2.1.286-permission-bash")
	want := readClaudeScreen(bash).prompt
	for name, rows := range map[string][]string{
		"numbered, deeper":           {"     Which one?", "     1. Red", "     2. Blue"},
		"numbered, options' column":  {" Which one?", "   1. Red", "   2. Blue"},
		"numbered, less deep":        {" Which one?", " 1. Red", " 2. Blue"},
		"a pointer":                  {" Which one?", " ❯ 1. Red", "   2. Blue"},
		"a pointer, deeper":          {"     Which one?", "     ❯ 1. Red", "       2. Blue"},
		"a dashed rule":              {" Which one?", "   1. Red", " ╌╌╌╌╌╌╌╌╌╌╌╌", "   2. Blue"},
		"the same question":          {" Do you want to proceed?", " ❯ 1. Red", "   2. Blue", "   3. Green"},
		"the same question, no list": {" Do you want to proceed?", ""},
		"numbered on to the options": {"   0. Red"},
		"a tab row":                  {" ←  ☐ Size  ✔ Submit  →", "   1. Red"},
		"a preview's edge":           {"   1. Red   │ a", "   2. Blue  │ b"},
	} {
		for place, screen := range map[string]string{
			"in the command":     replaceRow(t, bash, bashCommandRow, bashCommandRow+"\n"+strings.Join(rows, "\n")),
			"above the question": replaceRow(t, bash, bashQuestionRow, strings.Join(rows, "\n")+"\n"+bashQuestionRow),
		} {
			t.Run(name+" "+place, func(t *testing.T) {
				p := readClaudeScreen(screen).prompt
				if p == nil || p.Kind != "permission" || p.Title != "Bash command" || p.Cut {
					t.Fatalf("prompt = %+v", p)
				}
				if got := optionsText(p); got != optionsText(want) {
					t.Errorf("options = %s, want %s", got, optionsText(want))
				}
				if r := bodyShows(p, append(append([]string{"touch scratch-one.txt"}, rows...), "Do you want to proceed?")); r != "" {
					t.Errorf("body lacks %q: %q", r, p.Body)
				}
			})
		}
	}
}

func TestPermissionOptionsUnderANumberedFile(t *testing.T) {
	const options = "1. Yes () | 2. Yes, and switch to accept edits (auto-approve file (edits and common file commands) for this session (shift+tab)) | 3. No () @1"
	rows := []string{"2. Blue, as the sea", "3    1. Green", "4 ❯ 1. Yellow", "5 ╌╌╌╌╌╌╌╌╌╌╌╌╌╌", "6 ────────────────",
		"7 Do you want to create quiz.md?", "8   1. Orange"}

	p := readScreen(t, "2.1.358-permission-write-numbered").prompt
	if p == nil || p.Kind != "permission" || p.Title != "Create file" || p.Cut || optionsText(p) != options {
		t.Fatalf("prompt = %+v", p)
	}
	whole := append(append([]string{"quiz.md", "ay.", "2 Which color is warm?", "1. Red, as a fire"}, rows...), "Do you want to create quiz.md?")
	if r := bodyShows(p, whole); r != "" {
		t.Errorf("body lacks %q: %q", r, p.Body)
	}

	// Its start above the screen: the question is the title.
	p = readScreen(t, "2.1.358-permission-write-numbered-scrolled").prompt
	if p == nil || p.Kind != "permission" || p.Title != "Do you want to create quiz.md?" || !p.Cut || optionsText(p) != options {
		t.Fatalf("scrolled prompt = %+v", p)
	}
	if r := bodyShows(p, append([]string{"…"}, rows...)); r != "" {
		t.Errorf("scrolled body lacks %q: %q", r, p.Body)
	}
}

// Options that are not known for sure are none: the dialog is left to the
// terminal.
func TestPermissionOptionsNotKnownForSure(t *testing.T) {
	screen := func(rows ...string) string {
		return strings.Repeat("─", 40) + "\n Bash command\n echo hi\n" + strings.Join(rows, "\n") + "\n\n Esc to cancel · Tab to amend\n"
	}
	const question = " Do you want to proceed?"
	if p := readClaudeScreen(screen(question, " ❯ 1. Yes", "   2. No")).prompt; p == nil || p.Kind != "permission" {
		t.Fatalf("prompt = %+v", p)
	}
	for name, rows := range map[string][]string{
		"no pointer":                {question, "   1. Yes", "   2. No"},
		"two pointers":              {question, " ❯ 1. Yes", " ❯ 2. No"},
		"a pointer in a detail":     {question, " ❯ 1. Yes", "      ❯ to this folder", "   2. No"},
		"an option in a detail":     {question, "   1. Yes", "   2. Yes, for", "      ❯ 1. this folder", "   3. No"},
		"a number missing":          {question, " ❯ 1. Yes", "   3. No"},
		"a number twice":            {question, " ❯ 1. Yes", "   2. Yes, always", "   2. No"},
		"the first off the screen":  {question, " ❯ 2. Yes, always", "   3. No"},
		"a blank row inside":        {question, " ❯ 1. Yes", "", "   2. No"},
		"a rule inside":             {question, " ❯ 1. Yes", strings.Repeat("╌", 40), "   2. No"},
		"a row under them":          {question, " ❯ 1. Yes", "   2. No", " more"},
		"a rule under the question": {question, strings.Repeat("╌", 40), " ❯ 1. Yes", "   2. No"},
		"no question":               {" It will run.", " ❯ 1. Yes", "   2. No"},
		"a question as deep":        {"   Proceed?", " ❯ 1. Yes", "   2. No"},
	} {
		t.Run(name, func(t *testing.T) {
			sc := readClaudeScreen(screen(rows...))
			p := sc.prompt
			if p == nil || p.Kind != "unsupported" || len(p.Options) != 0 || sc.sig == "" {
				t.Fatalf("prompt = %+v", p)
			}
			// Without its edge it is no dialog at all.
			_, cut, _ := strings.Cut(screen(rows...), "\n")
			if p := readClaudeScreen(cut).prompt; p != nil {
				t.Errorf("without its edge = %+v", p)
			}
		})
	}
	// Notes are offered for a question with previews only.
	notes := strings.Replace(screen(question, " ❯ 1. Yes", "   2. No"), "Tab to amend", "n to add notes", 1)
	if p := readClaudeScreen(notes).prompt; p == nil || p.Kind != "unsupported" {
		t.Errorf("notes = %+v", p)
	}
	// A blank row between the question and the options is Claude Code's own.
	if p := readClaudeScreen(screen(question, "", " ❯ 1. Yes", "   2. No")).prompt; p == nil || p.Kind != "permission" {
		t.Errorf("blank row under the question = %+v", p)
	}
	// The pointer on another option, and a rule in an option's own text.
	p := readClaudeScreen(screen(question, "   1. Yes", "   2. Yes, for echo", "      ────────────", " ❯ 3. No")).prompt
	if p == nil || p.Kind != "permission" || optionsText(p) != "1. Yes () | 2. Yes, for echo (────────────) | 3. No () @3" {
		t.Errorf("a rule in a detail = %+v", p)
	}
}

// A menu's options are read the same way.
func TestMenuOptionsAreTheLastBlock(t *testing.T) {
	screen := fixtureScreen(t, "2.1.352-menu-above-box-draft")
	want := readClaudeScreen(screen).prompt
	const row = "  Auto mode works"
	p := readClaudeScreen(replaceRow(t, screen, row, "       1. Red\n       2. Blue\n"+row)).prompt
	if p == nil || !p.menu || optionsText(p) != optionsText(want) || !strings.HasPrefix(p.Body, "1. Red\n2. Blue\n") {
		t.Errorf("prompt = %+v", p)
	}
}

// The countdown is the row above the dialog's own question: the same words
// over a question in the command are shown, and hide no real countdown.
func TestBlockCountdownAboveTheLastBlock(t *testing.T) {
	bash := fixtureText(t, "2.1.286-permission-bash")
	const words = "Claude Code will automatically block this request in 0:35, to avoid holding up an unattended session"
	command := []string{words, "", "Which one?", "1. Red"}
	in := replaceRow(t, bash, bashCommandRow, bashCommandRow+"\n "+strings.Join(command, "\n "))
	p := readClaudeScreen(in).prompt
	if p == nil || p.Kind != "permission" || p.AutoBlock {
		t.Fatalf("prompt = %+v", p)
	}
	if r := bodyShows(p, command); r != "" {
		t.Errorf("body lacks %q: %q", r, p.Body)
	}
	at := func(clock string) agentScreen {
		return readClaudeScreen(replaceRow(t, in, bashQuestionRow, " ⚠ "+strings.Replace(words, "0:35", clock, 1)+"\n\n"+bashQuestionRow))
	}
	a, b := at("0:20"), at("0:19")
	if a.prompt == nil || !a.prompt.AutoBlock || a.sig != b.sig || a.prompt.Body != p.Body {
		t.Errorf("%+v, then sig %q and %q", a.prompt, a.sig, b.sig)
	}
	// Under a footer a narrow pane wraps, or over "↑ N more lines".
	for _, footer := range []string{" Tab to amend · Esc to\n cancel", " ↑ 9 more lines\n Esc to cancel · Tab to amend"} {
		s := func(clock string) string {
			return strings.Repeat("─", 40) + "\n Bash command\n echo hi\n " + strings.Replace(words, "0:35", clock, 1) +
				"\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n" + footer + "\n"
		}
		a, b := readClaudeScreen(s("0:20")), readClaudeScreen(s("0:19"))
		if a.prompt == nil || !a.prompt.AutoBlock || a.sig != b.sig {
			t.Errorf("%q: %+v", footer, a.prompt)
		}
	}
}

// The Submit tab is left to the terminal when a row of its review reads as an
// option, at whatever column.
func TestSubmitTabNumberedReview(t *testing.T) {
	b, err := os.ReadFile("testdata/claude/screens/2.1.286-ask-wizard-submit.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, indent := range []string{"", "  ", "       "} {
		s := replaceRow(t, string(b), "Review your answers", "Review your answers\n"+indent+"1. Red")
		if sc := readClaudeScreen(s); sc.prompt != nil {
			t.Errorf("indent %d: %+v", len(indent), sc.prompt)
		}
	}
}

// A permission dialog is never read as a question, whatever its file holds
// under a rule at column 0, where Claude Code 2.1.358 draws none of a file's or
// a command's text: its footer says which it is. Which rows its text starts at
// is then not known, so the card counts as cut.
func TestPermissionIsNeverAQuestion(t *testing.T) {
	write := fixtureText(t, "2.1.286-permission-write")
	want := optionsText(readClaudeScreen(write).prompt)
	const row = "  1 hello"
	plain := func(s string) string {
		var out []string
		for _, l := range parseScreen(s) {
			out = append(out, l.text)
		}
		return strings.Join(out, "\n")
	}
	list := []string{"    Which one?", "    1. Red", "    2. Blue"}
	for name, first := range map[string]string{
		"a header":               "    ☐ Save",
		"a header with Ask":      "    Ask · Save",
		"tabs with Ask":          "    Ask  Save   Submit",
		"a tab row":              "    ←  ☐ Save  ✔ Submit  →",
		"the start of a tab row": "    ←",
	} {
		for _, rule := range []string{strings.Repeat("─", 100), strings.Repeat("─", 12)} {
			rows := append([]string{"  1 x", rule, first}, list...)
			for _, footer := range []string{" Esc to cancel · Tab to amend", " tab to amend · ctrl+x r to report unwanted prompt · esc to cancel"} {
				screen := replaceRow(t, plain(write), row, strings.Join(rows, "\n"))
				screen = replaceRow(t, screen, " Esc to cancel · Tab to amend", footer)
				p := readClaudeScreen(screen).prompt
				if p == nil || p.Kind != "permission" || !p.Cut || !p.textTitle || len(p.Steps) != 0 || p.FreeText != nil || optionsText(p) != want {
					t.Errorf("%s: %+v", name, p)
					continue
				}
				if p.Title != strings.TrimSpace(first) || bodyShows(p, list) != "" {
					t.Errorf("%s: title %q body %q", name, p.Title, p.Body)
				}
				// Neither the CLI nor a notification allows more than this once.
				if cliMayChoose(*p, []byte("2")) || notificationMayChoose(*p, []byte("1")) == nil || notificationMayChoose(*p, []byte("2")) == nil {
					t.Errorf("%s: an option that allows is taken", name)
				}
			}
			// A footer of neither kind: which dialog it is is not known.
			screen := replaceRow(t, replaceRow(t, plain(write), row, strings.Join(rows, "\n")), " · Tab to amend", "")
			if p := readClaudeScreen(screen).prompt; p == nil || p.Kind != "unsupported" || len(p.Options) != 0 {
				t.Errorf("%s, a bare footer: %+v", name, p)
			}
		}
	}
	// Its start above the screen, the first row on it such a row.
	_, cut, _ := strings.Cut(plain(write), strings.Repeat("╌", 100))
	cut = "    ☐ Save\n" + cut
	if p := readClaudeScreen(cut).prompt; p == nil || p.Kind != "permission" || optionsText(p) != want {
		t.Errorf("cut = %+v", p)
	}
}

// A question's options are the block under it, a numbered list in the
// question is its text.
func TestQuestionOptionsAreTheLastBlock(t *testing.T) {
	for _, tt := range []struct{ screen, above string }{
		{"2.1.286-ask-single", "Which color theme do you prefer?"},
		{"2.1.286-ask-multi", "Which toppings do you want?"},
		{"2.1.286-ask-preview", "Which button layout suits a phone prompt card?"},
		{"2.1.286-ask-wizard", "What size do you want?"},
		{"2.1.339-ask-single", "Which color?"},
		{"2.1.339-ask-multi-single-submit-row", "Which pets?"},
		{"2.1.339-ask-wizard-multi-tab", "Which toppings?"},
		{"collie-claude--wizard-multiselect-q1", "Which toppings would you like on your pizza?"},
	} {
		screen := fixtureText(t, tt.screen)
		want := readClaudeScreen(screen).prompt
		// The question's row, under the dialog's edge.
		i := strings.LastIndex(screen, tt.above)
		if i < 0 || want == nil {
			t.Fatalf("%s: no %q", tt.screen, tt.above)
		}
		for _, list := range [][]string{
			{"1. Dawn", "2. Dusk"}, {"  1. Dawn", "  2. Dusk"}, {"      1. Dawn", "      2. Dusk"},
			{"  ❯ 1. Dawn", "    2. Dusk"}, {"  1. [ ] Dawn", "  2. [✔] Dusk"}, {"  1. Dawn   │ x"},
		} {
			p := readClaudeScreen(screen[:i] + "From this list:\n" + strings.Join(list, "\n") + "\n  " + screen[i:]).prompt
			if p == nil || p.Kind != want.Kind || optionsText(p) != optionsText(want) || p.free != want.free || p.moveThenEnter != want.moveThenEnter || p.onSubmitRow != want.onSubmitRow {
				t.Errorf("%s, %q: %+v", tt.screen, list, p)
				continue
			}
			all := &AgentPrompt{Body: p.Title + "\n" + p.Body}
			if !want.moveThenEnter && bodyShows(all, append(append([]string{}, list...), tt.above)) != "" {
				t.Errorf("%s, %q: body %q", tt.screen, list, p.Body)
			}
		}
	}
}

func TestQuestionOptionsNotKnownForSure(t *testing.T) {
	rule := strings.Repeat("─", 40)
	screen := func(rows ...string) string {
		return rule + "\n ☐ Size\n\nWhich size?\n\n" + strings.Join(rows, "\n") + "\n\nEnter to select · ↑/↓ to navigate · Esc to cancel\n"
	}
	for name, rows := range map[string][]string{
		"numbered":            {"❯ 1. Small", "  2. Large", "  3. Type something."},
		"a chat row":          {"❯ 1. Small", "  2. Large", "  3. Type something.", rule, "  4. Chat about this"},
		"the pointer on chat": {"  1. Small", "  2. Large", "  3. Type something.", rule, "❯ 4. Chat about this"},
		"a typed pointer":     {"❯ 1. Small", "  2. Large", "  3. Mine", "     ❯ 1. too", "", "     and this"},
	} {
		if p := readClaudeScreen(screen(rows...)).prompt; p == nil || p.Kind != "select" || !strings.HasPrefix(optionsText(p), "1. Small () | 2. Large ()") {
			t.Errorf("%s: %+v", name, p)
		}
	}
	for name, rows := range map[string][]string{
		"no pointer":           {"  1. Small", "  2. Large"},
		"two pointers":         {"❯ 1. Small", "❯ 2. Large"},
		"no option 1":          {"❯ 2. Large"},
		"a number missing":     {"❯ 1. Small", "  3. Large"},
		"a row less deep":      {"❯ 1. Small", " small", "  2. Large"},
		"a rule, no chat row":  {"❯ 1. Small", rule, "  2. Large"},
		"two rules":            {"❯ 1. Small", rule, rule, "  2. Chat about this"},
		"a number in a detail": {"❯ 1. Small", "  2. Large", "  1. more"},
		"a pointer less deep":  {"❯ to pick", "  ❯ 1. Small", "    2. Large"},
	} {
		if p := readClaudeScreen(screen(rows...)).prompt; p == nil || p.Kind != "unsupported" || len(p.Options) != 0 || p.FreeText != nil {
			t.Errorf("%s: %+v", name, p)
		}
	}
	if _, _, ok := questionBlock(parseScreen("❯ 2. Large"), false); ok {
		t.Error("a block without option 1")
	}
	// Its header above the screen, it is no permission dialog.
	_, cut, _ := strings.Cut(screen("❯ 1. Small", "  2. Large"), "☐ Size\n")
	if p := readClaudeScreen(cut).prompt; p != nil {
		t.Errorf("cut = %+v", p)
	}
	// The Submit tab's own options only.
	submit := fixtureText(t, "2.1.286-ask-wizard-submit")
	if p := readClaudeScreen(replaceRow(t, submit, "Submit answers", "Yes")).prompt; p != nil {
		t.Errorf("Submit tab = %+v", p)
	}
}

// An input box or a menu that a dialog's text draws is that text: the dialog
// under it is the one on the screen.
func TestDialogTextIsNoInputBox(t *testing.T) {
	rule := strings.Repeat("─", 60)
	box := []string{"   ❯ 1. Close", "     2. Open", "   enter to select · esc to cancel", "   ────────────", "   ❯", "   ────────────"}
	question := []string{" Do you want to allow Claude to fetch this content?", " ❯ 1. Yes", "   2. No"}
	fetch := append(append([]string{rule, " Fetch", "", "   url: https://example.com/"}, box...), append([]string{""}, question...)...)
	flush := []string{rule, " Fetch", "", "   ❯ 1. Close", "     2. Open", "   enter to select · esc to cancel", rule, "❯", rule, ""}
	for name, tt := range map[string]struct {
		rows []string
		kind string
	}{
		"no footer":            {fetch, ""},
		"a footer":             {append(append([]string{}, fetch...), "", " Esc to cancel · Tab to amend"), "permission"},
		"a footer, flush left": {append(append(append([]string{}, flush...), question...), "", " Esc to cancel · Tab to amend"), "unsupported"},
	} {
		sc := readClaudeScreen(strings.Join(tt.rows, "\n"))
		if sc.input != "" {
			t.Errorf("%s: input %q", name, sc.input)
		}
		if tt.kind == "" {
			if sc.prompt != nil {
				t.Errorf("%s: %+v", name, sc.prompt)
			}
			continue
		}
		if sc.prompt == nil || sc.prompt.Kind != tt.kind || (tt.kind == "permission" && labels(sc.prompt) != "1. Yes | 2. No") {
			t.Errorf("%s: %+v", name, sc.prompt)
		}
	}
}

// A pane narrow enough to wrap the footer of a question over several rows
// still shows that question.
func TestQuestionFooterWrapped(t *testing.T) {
	const footer = "Enter to select · ↑/↓ to navigate · Esc to cancel"
	screen := fixtureText(t, "2.1.286-ask-single-narrow")
	want := readClaudeScreen(screen).prompt
	i := strings.LastIndex(screen, "Enter to select")
	if want == nil || want.Kind != "select" || i < 0 {
		t.Fatalf("fixture = %+v", want)
	}
	for _, wrapped := range []string{
		footer,
		"Enter to select · ↑/↓ to navigate ·\nEsc to cancel",
		"Enter to select · ↑/↓ to navigate\n· Esc to cancel",
		"Enter to select · ↑/↓ to\nnavigate · Esc to cancel",
		"Enter to select ·\n↑/↓ to navigate ·\nEsc to cancel",
		"Enter to select ·\n↑/↓ to navigate · Esc to\ncancel",
	} {
		p := readClaudeScreen(screen[:i] + wrapped).prompt
		if p == nil || p.Kind != "select" || optionsText(p) != optionsText(want) || p.free != want.free {
			t.Errorf("%q: %+v", wrapped, p)
		}
	}
	// Rows that are no hints stay above the footer.
	lines := parseScreen("x\n\nsome text\nEsc to cancel · Tab to amend")
	if f, ok := dialogFooter(lines); !ok || f != 3 {
		t.Errorf("footer = %d %v", f, ok)
	}
}

// The countdown's words in a command, right above the rule that ends it, are
// the command's.
func TestBlockCountdownInACommand(t *testing.T) {
	const words = " Claude Code will automatically block this request in 0:35, to avoid holding up an unattended session"
	rows := []string{strings.Repeat("─", 60), " Bash command", "", words, "", " echo b", strings.Repeat("╌", 60), " Do you want to proceed?", " ❯ 1. Yes", "   2. No", "", " Esc to cancel · Tab to amend"}
	p := readClaudeScreen(strings.Join(rows, "\n")).prompt
	if p == nil || p.Kind != "permission" || p.AutoBlock || !strings.Contains(p.Body, strings.TrimSpace(words)) {
		t.Errorf("got %+v", p)
	}
}

// A dialog without a question's first row over a footer with a question's
// keys is neither for sure.
func TestDialogFooterOfAQuestionOnly(t *testing.T) {
	for footer, kind := range map[string]string{
		"-- INSERT -- · Enter to select · ctrl+g to edit in Vim": "unsupported",
		"↑/↓ to navigate · Space to toggle · Esc to cancel":      "unsupported",
		"Esc to cancel · Tab to amend":                           "permission",
	} {
		screen := strings.Repeat("─", 60) + "\n Bash command\n echo a\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n\n " + footer
		if p := readClaudeScreen(screen).prompt; p == nil || p.Kind != kind {
			t.Errorf("%q: %+v", footer, p)
		}
	}
}

// The user's own statusline may name a footer's hint: the input box over it is
// still read.
func TestStatusLineIsNoDialogFooter(t *testing.T) {
	rule := strings.Repeat("─", 60)
	for _, status := range []string{"ctx 41% · Esc to cancel", "Press Esc to cancel a turn", "main · Esc to\n  cancel"} {
		sc := readClaudeScreen("● Done.\n\n" + rule + "\n❯ fix the tests\n" + rule + "\n  " + status)
		if sc.prompt != nil || sc.input != inputDraft || sc.draft != "fix the tests" {
			t.Errorf("%q: input %q draft %q prompt %+v", status, sc.input, sc.draft, sc.prompt)
		}
	}
}
