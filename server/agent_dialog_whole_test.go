package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func claudeCapture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "claude", "screens", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// Recorded from Claude Code 2.1.0 to 2.1.235 on tmux and Herdr, which count
// some characters narrower than the terminal draws them: the end of a long
// row goes on at column 0 of the next one. The card still starts at the
// dialog's own edge and shows every row under it.
func TestPermissionCardStartsAtTheDialogsEdge(t *testing.T) {
	for _, name := range []string{
		"2.1.0-permission-wide-command",
		"2.1.234-permission-wide-command",
		"2.1.234-herdr-permission-wide-command",
		"2.1.234-permission-wide-description",
	} {
		t.Run(name, func(t *testing.T) {
			p := readClaudeScreen(claudeCapture(t, name)).prompt
			if p == nil || p.Kind != "permission" || p.Title != "Bash command" || p.Cut || p.textTitle {
				t.Fatalf("%+v", p)
			}
			if !strings.Contains(p.Body, "touch done.txt") || !strings.Contains(p.Body, "report.txt का") {
				t.Errorf("body = %q", p.Body)
			}
		})
	}
	// Rows drawn behind "│ " (from 2.1.235) are no header: the card is cut.
	p := readClaudeScreen(claudeCapture(t, "2.1.235-permission-wide-description")).prompt
	if p == nil || p.Kind != "permission" || !p.Cut || !p.textTitle {
		t.Errorf("%+v", p)
	}
}

// With the dialog's top above the screen, the first rule shown is not known
// to be its edge: the card says it may be cut.
func TestPermissionCardIsCutWithoutTheDialogsEdge(t *testing.T) {
	tall := claudeCapture(t, "2.1.234-permission-wide-command-tall")
	_, fromRule, _ := strings.Cut(tall, "\n")
	for name, screen := range map[string]string{"row above": tall, "rule on the first row": fromRule} {
		sc := readClaudeScreen(screen)
		p := sc.prompt
		if p == nil || p.Kind != "permission" || !p.Cut || !p.textTitle {
			t.Errorf("%s: %+v", name, p)
			continue
		}
		if v := viewPrompt(sc); v.Title != "" || !v.Cut {
			t.Errorf("%s: view card %+v", name, v)
		}
	}
}

// The rows above such a rule are on the card down from the history's last
// row, and a card that cannot be read with them is still cut.
func TestPermissionCardHoldsEveryRowThatMayBeTheDialogs(t *testing.T) {
	rule := strings.Repeat("─", 40)
	dialog := []string{rule, "   Bash command", "   touch b.txt", "", " Do you want to proceed?", " ❯ 1. Yes", "   2. No", "", " Esc to cancel"}
	for _, tt := range []struct {
		name  string
		above []string
		body  string
	}{
		{"under a history row", []string{"● Bash", " Bash commandx", "   touch a.txt"}, "…\nBash commandx\ntouch a.txt\n"},
		{"under a row that reads as a question's", []string{"● Bash", " ☐ Size", "   touch a.txt"}, "touch b.txt\n"},
	} {
		p := readClaudeScreen(strings.Join(append(tt.above, dialog...), "\n")).prompt
		if p == nil || p.Kind != "permission" || !p.Cut || !p.textTitle || !strings.HasPrefix(p.Body, tt.body) {
			t.Errorf("%s: %+v", tt.name, p)
		}
	}
}

func TestDialogEdge(t *testing.T) {
	rule := strings.Repeat("─", 40)
	dialog := []string{rule, " Bash command", "", "   touch a.txt"}
	inner := []string{rule, "   Bash command", "   touch b.txt"}
	for _, tt := range []struct {
		name string
		rows [][]string
		top  int
		sure bool
	}{
		{"one edge", [][]string{{"● Bash", ""}, dialog}, 2, true},
		{"no edge", [][]string{{"● Bash", "", " Bash command"}}, -1, false},
		{"rule in the text", [][]string{{"● Bash", ""}, dialog, inner}, 2, true},
		{"rule after a blank row in the text", [][]string{{"● Bash", ""}, dialog, {""}, inner}, 2, true},
		{"dashed rules between", [][]string{{""}, dialog, {strings.Repeat("╌", 40)}, inner}, 1, true},
		{"text at column 0 between", [][]string{{"● Bash", ""}, dialog, {"xyz"}, inner}, 2, false},
		{"edge of no known dialog above that text", [][]string{{"", rule, " Notes", "xyz", ""}, dialog}, 5, true},
		{"text right above the only rule", [][]string{{"   touch a.txt"}, inner}, 1, false},
		{"rule on the first row", [][]string{inner}, 0, false},
	} {
		var rows []string
		for _, r := range tt.rows {
			rows = append(rows, r...)
		}
		rows = append(rows, " Esc to cancel")
		if top, sure := dialogEdge(parseScreen(strings.Join(rows, "\n")), len(rows)-1, footerHints{}); top != tt.top || sure != tt.sure {
			t.Errorf("%s: %d %v, want %d %v", tt.name, top, sure, tt.top, tt.sure)
		}
	}
	// A question's footer: the nearest rule is its edge, as drawn by Claude
	// Code 2.1.286 right under the message above it.
	rows := parseScreen(strings.Join(append(append([]string{""}, dialog...), rule, " ☐ Size", " Which size?", " Esc to cancel"), "\n"))
	if top, sure := dialogEdge(rows, len(rows)-1, footerHints{ask: true}); top != 5 || !sure {
		t.Errorf("question: %d %v", top, sure)
	}
}

// Recorded from Codex 0.147.0 on Herdr 0.9.5. Shrinking the pane leaves
// characters of the last drawing in its first column and between words. A
// screen with more than one approval title is read only.
func TestCodexApprovalWithTwoTitlesIsReadOnly(t *testing.T) {
	for _, name := range []string{
		"0.147.0-herdr-approval-blank-rows",
		"0.147.0-herdr-approval-resized",
		"0.147.0-herdr-approval-resized-small",
	} {
		p := readCodexScreen(codexCapture(t, name)).prompt
		if p == nil || p.Kind != "unsupported" || p.Body != "" || len(p.Options) != 0 {
			t.Errorf("%s: %+v", name, p)
		}
	}
}

func TestCodexDialogTopShown(t *testing.T) {
	const title = "  Would you like to run the following command?"
	blank := func(n int) []string { return make([]string, n) }
	for _, tt := range []struct {
		name  string
		above []string
		want  bool
	}{
		{"nothing", nil, true},
		{"the blank rows of a dialog at the top", blank(3), true},
		{"more blank rows than that", blank(4), false},
		{"history", []string{"• Running touch a.txt", ""}, true},
		{"history far above", append([]string{"› go"}, blank(20)...), true},
		{"indented text up to the top", []string{"  touch a.txt", ""}, false},
		{"a mark alone in the first column", []string{"  touch a.txt", "›", "│", ""}, false},
		{"another title", []string{title, "", "• Running touch a.txt", ""}, false},
		{"another title, redrawn over", []string{"│ Would you like to make─the following edits?", "•x", ""}, false},
		{"another title, wrapped", []string{"• Running touch a.txt", "", "  Would you like to run the following", "  command?", "", "  $ touch a.txt"}, false},
		{"another title, wrapped twice", []string{"• Running touch a.txt", "", "  Would you like to run", "  the following", "  command?", "", "  $ touch a.txt"}, false},
		{"a reply that asks in other words", []string{"• Done.", "", "  Would you like to run the tests?", ""}, true},
		{"another title under leftovers of a cell", []string{"• Running touch a.txt", "", title, "›", ""}, false},
		{"a title quoted in an earlier cell", []string{"• Earlier reply:", title, "", "• Running touch a.txt", ""}, true},
		{"a separator between turns", []string{"  touch a.txt", "─ Worked for 1m 2s ─────", ""}, true},
	} {
		rows := parseScreen(strings.Join(append(append([]string{}, tt.above...), title), "\n"))
		if got := codexDialogTopShown(rows, len(rows)-1); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// A question of an earlier reply that only begins like an approval title does
// not make the dialog under it read only; one that may be a title does.
func TestCodexApprovalUnderAnEarlierQuestion(t *testing.T) {
	const cell = "\x1b[1m\x1b[38;2;128;128;128m•\x1b[0m \x1b[1mRunning"
	screen := codexCapture(t, "0.159.3-approval-exec")
	if strings.Count(screen, cell) != 1 {
		t.Fatal("no single running cell in the screen")
	}
	want := readCodexScreen(screen).prompt
	for _, tt := range []struct {
		kind string
		rows []string
	}{
		{"permission", []string{"  Would you like to run the following tests?"}},
		{"permission", []string{"  Would you like to make the following changes?"}},
		{"unsupported", []string{"  Would you like to run the following command?"}},
		{"unsupported", []string{"  Would you like to run the following", "  command?"}},
		// Its first row may be the title's with a word left over after it.
		{"unsupported", []string{"  Would you like to run the following tests", "  command?"}},
		{"unsupported", []string{"│ Would─you│like to run the following command? │"}},
	} {
		above := strings.Join(append(append([]string{"• Earlier reply:", ""}, tt.rows...), "", ""), "\n")
		p := readCodexScreen(strings.Replace(screen, cell, above+cell, 1)).prompt
		if p == nil || p.Kind != tt.kind {
			t.Errorf("%q: %+v, want %s", tt.rows, p, tt.kind)
		} else if tt.kind == "permission" && (p.Body != want.Body || p.Cut || len(p.Options) != len(want.Options)) {
			t.Errorf("%q: %+v, want %+v", tt.rows, p, want)
		}
	}
}

// Codex leaves characters of its last drawing only where the new one is
// blank, so every letter of a title drawn over is in its place.
func TestCodexTitleRow(t *testing.T) {
	for _, tt := range []struct {
		rows []string
		want bool
	}{
		{[]string{"  Would you like to run the following command?"}, true},
		{[]string{"╰─Would you like to make─the following edits?"}, true},
		{[]string{"│ Wouldxyouxlikextoxrunxthexfollowingxcommand?xtests?"}, true},
		{[]string{"中Would you like to run the following command?"}, true},
		{[]string{"│ Would you \u0301like to run the─\u0301following command?"}, true},
		{[]string{"│ Would you like to run the following", "›─command?"}, true},
		{[]string{"│ Would─you like to run     │", "  the│following        x", "╰─command?"}, true},
		// The first rows of a title whose rest is not shown.
		{[]string{"│ Would you like to run─the following"}, true},
		{[]string{"  Would you like to run the following com", "mand?"}, true},
		{[]string{"  Would you like to run the following comma"}, true},
		{[]string{"  Would you like to run"}, false},
		{[]string{"  Would you like to run the following tests?"}, false},
		{[]string{"  Would you like to run the following", "  tests?"}, true},
		{[]string{"  Would you like to run the following commands?"}, false},
		{[]string{"  Would you like to run the following tests", "", "  command?"}, false},
		{[]string{"  Would"}, false},
		{[]string{" "}, false},
	} {
		if got := codexTitleRow(parseScreen(strings.Join(tt.rows, "\n")), 0); got != tt.want {
			t.Errorf("%q: %v, want %v", tt.rows, got, tt.want)
		}
	}
}

// Codex says how many rows of a long command it left out: the card shows
// that row and is marked cut, in the wording of each version recorded.
func TestCodexApprovalWithRowsLeftOutIsCut(t *testing.T) {
	for _, name := range []string{"0.130.0-approval-lines-left-out", "0.155.1-approval-lines-left-out"} {
		sc := readCodexScreen(codexCapture(t, name))
		p := sc.prompt
		if p == nil || p.Kind != "permission" || !p.Cut || !strings.Contains(p.Body, "lines] ctrl + a view all") || len(p.Options) != 2 {
			t.Fatalf("%s: %+v", name, p)
		}
		if v := viewPrompt(sc); !v.Cut {
			t.Errorf("%s: view card %+v", name, v)
		}
		if tool, text := waitingTool(*p, ""); tool != "Shell" || text != "" {
			t.Errorf("%s: waits for %q %q", name, tool, text)
		}
	}
	whole := readCodexScreen(codexCapture(t, "0.177.4-approval-exec")).prompt
	if whole == nil || whole.Kind != "permission" || whole.Cut || len(whole.Options) != 3 {
		t.Fatalf("whole: %+v", whole)
	}
	if tool, text := waitingTool(*whole, ""); tool != "Shell" || text != "touch report.txt; touch done.txt" {
		t.Errorf("whole: waits for %q %q", tool, text)
	}
	edits := AgentPrompt{Kind: "permission", Title: "Would you like to make the following edits?", Body: "Destination:\n/home/user/a.txt"}
	if tool, text := waitingTool(edits, ""); tool != "Edit" || text != "/home/user/a.txt" {
		t.Errorf("edits: %q %q", tool, text)
	}
	edits.Cut = true
	if tool, text := waitingTool(edits, ""); tool != "Edit" || text != "" {
		t.Errorf("edits cut: %q %q", tool, text)
	}
	for row, want := range map[string]bool{
		"[… 52 lines] ctrl + a view all": true,
		"[… 1 line] ctrl+a view all":     true,
		"[… 54 lines] ^a view all":       true,
		"$ echo [ 52 lines ]":            false,
	} {
		if codexLeftOutRe.MatchString(row) != want {
			t.Errorf("%q: %v", row, !want)
		}
	}
}

// A card marked cut takes only a refusal from the CLI and from a
// notification, whichever agent it is of; the user's browser is not held.
func TestCutPermissionTakesOnlyARefusalOutsideThePWA(t *testing.T) {
	for _, tt := range []struct{ agent, screen string }{
		{"claude", claudeCapture(t, "2.1.234-permission-wide-command-tall")},
		{"claude", claudeCapture(t, "2.1.358-permission-write-numbered-scrolled")},
		{"codex", codexCapture(t, "0.155.1-approval-lines-left-out")},
	} {
		p := readAgentScreen(tt.agent, tt.screen).prompt
		if p == nil || !p.Cut || p.Kind != "permission" {
			t.Fatalf("%s: %+v", tt.agent, p)
		}
		last := json.RawMessage(itoa10(len(p.Options)))
		if !cutChoice(*p, json.RawMessage("1")) || cutChoice(*p, last) || cutChoice(*p, json.RawMessage(`"cancel"`)) {
			t.Errorf("%s: CLI", tt.agent)
		}
		if notificationMayChoose(*p, json.RawMessage("1")) != error(errAnswerNotAllowed) || notificationMayChoose(*p, last) != nil {
			t.Errorf("%s: notification", tt.agent)
		}
		whole := *p
		whole.Cut = false
		if cutChoice(whole, json.RawMessage("1")) {
			t.Errorf("%s: whole card held", tt.agent)
		}
	}
}

// Every refusal an agent's dialog offers goes through on a card marked cut,
// from the CLI and from a notification, and cancel from the CLI.
func TestRefusalGoesThroughOnACutCard(t *testing.T) {
	cards := map[string]AgentPrompt{
		"opencode": opencodePermissionCard(opencodePending{Action: "bash", Resources: []string{strings.Repeat("x", 2*opencodeMaxCardText)}}),
	}
	if !cards["opencode"].Cut {
		t.Fatal("a clamped OpenCode card is not cut")
	}
	for _, agent := range []string{"claude", "codex"} {
		files, err := filepath.Glob(filepath.Join("testdata", agent, "screens", "*.txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if p := readAgentScreen(agent, string(b)).prompt; p != nil && p.Kind == "permission" {
				p.Cut = true
				cards[agent+"/"+filepath.Base(f)] = *p
			}
		}
	}
	labels := map[string]bool{}
	for name, p := range cards {
		refusals := 0
		for _, o := range p.Options {
			choice := json.RawMessage(itoa10(o.Index))
			if strings.HasPrefix(o.Label, "Yes") {
				if !cutChoice(p, choice) || notificationMayChoose(p, choice) == nil {
					t.Errorf("%s: %q goes through", name, o.Label)
				}
				continue
			}
			if o.Label == "Type here to tell Claude what to do differently" {
				continue // Claude Code 2.1.0: a text field, no answer by its number
			}
			refusals++
			labels[o.Label] = true
			if cutChoice(p, choice) || !cliMayChoose(p, choice) || notificationMayChoose(p, choice) != nil {
				t.Errorf("%s: the refusal %q is held back", name, o.Label)
			}
		}
		if refusals > 1 || cutChoice(p, json.RawMessage(`"cancel"`)) || !cliMayChoose(p, json.RawMessage(`"cancel"`)) {
			t.Errorf("%s: %d refusals, or cancel is held back: %+v", name, refusals, p.Options)
		}
	}
	for _, l := range []string{"No", "No, and tell Codex what to do differently"} {
		if !labels[l] {
			t.Errorf("no recorded card offers %q", l)
		}
	}
	// A held message is always marked cut, and keeps its own rule.
	held := AgentPrompt{Kind: "held", Cut: true, Options: []PromptOption{{Index: 1, Label: heldOptionLabels[0]}, {Index: 2, Label: heldOptionLabels[1], Grants: true}}}
	if cutChoice(held, json.RawMessage("1")) || !deliversChoice(held, json.RawMessage("2")) {
		t.Error("held message")
	}
}

func TestCutPermissionAnswerRoute(t *testing.T) {
	const path = "/api/mux/panes/w1:pa/agent/answer"
	screen := claudeCapture(t, "2.1.234-permission-wide-command-tall")
	for _, tt := range []struct {
		name   string
		status int
		code   string
		send   func(dt *delegateTest) (int, map[string]any)
	}{
		{"CLI, yes", http.StatusForbidden, "answer_dialog_cut", func(dt *delegateTest) (int, map[string]any) {
			return dt.do("socket", http.MethodPost, path, map[string]any{"promptId": dt.promptID(), "choice": 1})
		}},
		{"another Termote's CLI, yes", http.StatusForbidden, "answer_dialog_cut", func(dt *delegateTest) (int, map[string]any) {
			return dt.doMachine(map[string]any{"promptId": dt.promptID(), "choice": 1}, "socket")
		}},
		{"notification, yes", http.StatusForbidden, "answer_not_allowed", func(dt *delegateTest) (int, map[string]any) {
			return dt.do("full", http.MethodPost, path, map[string]any{"promptId": dt.promptID(), "choice": 1, "via": "notification"})
		}},
		{"under a grant", http.StatusConflict, "delegation_out_of_scope", (*delegateTest).answer},
		{"CLI, no", http.StatusNoContent, "", func(dt *delegateTest) (int, map[string]any) {
			return dt.do("socket", http.MethodPost, path, map[string]any{"promptId": dt.promptID(), "choice": 3})
		}},
		{"browser, yes", http.StatusNoContent, "", func(dt *delegateTest) (int, map[string]any) {
			return dt.do("full", http.MethodPost, path, map[string]any{"promptId": dt.promptID(), "choice": 1})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dt := newDelegateTest(t, screen, "")
			status, out := tt.send(dt)
			if code, _ := out["code"].(string); status != tt.status || code != tt.code || (tt.code != "") != (len(dt.keys()) == 0) {
				t.Errorf("%d %v keys %v", status, out, dt.keys())
			}
		})
	}
}
