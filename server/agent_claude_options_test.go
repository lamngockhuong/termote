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
