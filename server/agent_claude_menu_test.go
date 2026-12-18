package main

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// "2.1.352-menu-above-box-draft" is written by hand with the rows of a
// Claude Code 2.1.352 pane read through hc (200 columns), cut to 120, and the
// colours of its screenshot: the onboarding menu "Teach auto mode about your
// environment?" drawn above the input box, whose draft Claude Code dims while
// the menu has the keys. "2.1.352-draft-statusline" is the same box once the
// menu is gone, its draft in the default colour.

// menuEdge is the menu's top edge in that fixture: a rule at column 0, the
// first of the screen.
func menuEdge(screen string) string {
	for _, row := range strings.Split(screen, "\n") {
		if strings.Contains(row, "────") {
			return row
		}
	}
	return ""
}

func TestReadClaudeScreenMenuAboveBox(t *testing.T) {
	sc := readScreen(t, "2.1.352-menu-above-box-draft")
	p := sc.prompt
	if p == nil {
		t.Fatalf("no dialog read: %+v", sc)
	}
	if p.Kind != "select" || !p.menu || !p.arrowSelect || p.pointer != 1 {
		t.Errorf("kind %q menu %v arrowSelect %v pointer %d", p.Kind, p.menu, p.arrowSelect, p.pointer)
	}
	if p.Title != "Teach auto mode about your environment?" || p.Body != "Auto mode works better when it knows your environment. Takes about a minute." {
		t.Errorf("title %q body %q", p.Title, p.Body)
	}
	if got := optionLabels(p); got != "1. Yes | 2. Not now | 3. Don't show again" {
		t.Errorf("options = %s", got)
	}
	if sc.sig == "" {
		t.Error("no signature")
	}
	// The dimmed text in the box is the user's draft, not a suggestion.
	if sc.input != inputDraft || sc.draft != "push và mở PR đi" || sc.suggestion != "" {
		t.Errorf("input %q draft %q suggestion %q", sc.input, sc.draft, sc.suggestion)
	}
}

func TestReadClaudeScreenMenuAboveEmptyBox(t *testing.T) {
	screen := fixtureScreen(t, "2.1.352-menu-above-box-draft")
	screen = strings.Replace(screen, "\x1b[2mpush và mở PR đi\x1b[22m", "", 1)
	sc := readClaudeScreen(screen)
	if sc.prompt == nil || sc.prompt.Kind != "select" || sc.input != inputEmpty {
		t.Errorf("prompt %+v input %q", sc.prompt, sc.input)
	}
}

// Rows that read as a menu are one only under a rule at column 0, which no
// reply, tool output or message of the transcript draws, and only when
// nothing but the menu's own indented rows is between that rule and the box.
func TestReadClaudeScreenMenuLookalike(t *testing.T) {
	screen := fixtureScreen(t, "2.1.352-menu-above-box-draft")
	edge := menuEdge(screen)
	for name, s := range map[string]string{
		"indented rule":   strings.Replace(screen, edge, "  "+edge, 1),
		"no rule":         strings.Replace(screen, edge+"\n", "", 1),
		"row at column 0": strings.Replace(screen, "  Auto mode works", "● Auto mode works", 1),
	} {
		sc := readClaudeScreen(s)
		if sc.prompt != nil {
			t.Errorf("%s: read a dialog %+v", name, sc.prompt)
		}
		if sc.input == inputNone {
			t.Errorf("%s: no box read", name)
		}
	}
}

// The box with a draft and Claude Code's statusline under it (folder and
// branch, model, then the mode row) holds a draft.
func TestReadClaudeScreenDraftOverStatusline(t *testing.T) {
	sc := readScreen(t, "2.1.352-draft-statusline")
	if sc.prompt != nil || sc.input != inputDraft || sc.draft != "push và mở PR đi" {
		t.Errorf("prompt %+v input %q draft %q", sc.prompt, sc.input, sc.draft)
	}
}

// menuStopsAsking: an option of a menu that stops it from asking again.
func TestMenuStopsAsking(t *testing.T) {
	for label, want := range map[string]bool{
		"Don't show again": true, "Don’t ask again": true, "Never show this again": true,
		"Do not remind me": true, "Always skip": true,
		"Yes": false, "Not now": false, "No": false, "Skip for now": false,
	} {
		if got := menuStopsAsking(label); got != want {
			t.Errorf("menuStopsAsking(%q) = %v", label, got)
		}
	}
}

func optionLabels(p *AgentPrompt) string {
	var out []string
	for _, o := range p.Options {
		out = append(out, strconv.Itoa(o.Index)+". "+o.Label)
	}
	return strings.Join(out, " | ")
}

// menuPointerAt is the menu fixture with the pointer on option n.
func menuPointerAt(screen string, n int) string {
	rows := strings.Split(screen, "\n")
	for i, r := range rows {
		l := parseScreen(r)
		if len(l) == 0 {
			continue
		}
		m := optionRowRe.FindStringSubmatch(strings.TrimSpace(l[0].text))
		if m == nil {
			continue
		}
		if m[1] == strconv.Itoa(n) {
			rows[i] = "  ❯ " + m[1] + ". " + m[2]
		} else {
			rows[i] = "    " + m[1] + ". " + m[2]
		}
	}
	return strings.Join(rows, "\n")
}

// menuWriter is a pane whose Claude Code shows the menu over its draft, its
// status idle as Claude Code's own status leaves it: Down and Up move the
// pointer, Enter closes the menu onto the box with the draft.
func menuWriter(t *testing.T) (*fakeWriter, *int) {
	menu := fixtureScreen(t, "2.1.352-menu-above-box-draft")
	f := newFakeWriter()
	f.screen = menu
	at := 1
	f.onKeys = func(f *fakeWriter, keys []string) {
		switch keys[0] {
		case "Down":
			at++
			f.setScreen(menuPointerAt(menu, at))
		case "Up":
			at--
			f.setScreen(menuPointerAt(menu, at))
		case "Enter":
			f.setScreen(fixtureScreen(t, "2.1.352-draft-statusline"))
		}
	}
	return f, &at
}

func TestMenuPromptAnswerable(t *testing.T) {
	shortConfirm(t)
	f, at := menuWriter(t)
	mux := agentMux(f)
	p := getPrompt(t, mux, "0")
	if p == nil || p["kind"] != "select" || p["promptId"] == nil || p["title"] != "Teach auto mode about your environment?" {
		t.Fatalf("prompt = %v", p)
	}
	if opts, _ := p["options"].([]any); len(opts) != 3 {
		t.Fatalf("options = %v", p["options"])
	}
	// The user's pick from the PWA: the arrows, each move seen, then Enter.
	code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": p["promptId"], "choice": 2})
	if code != http.StatusNoContent {
		t.Fatalf("answer = %d %v", code, body)
	}
	if got := keysText(f); got != "Down Enter" || *at != 2 {
		t.Errorf("keys %q, pointer at %d", got, *at)
	}
}

// A menu's status stays idle: one whose Claude Code works is not answered.
func TestMenuPromptNeedsRestStatus(t *testing.T) {
	f, _ := menuWriter(t)
	f.session.Status = "working"
	if p := getPrompt(t, agentMux(f), "0"); p == nil || p["promptId"] != nil {
		t.Errorf("prompt while working = %v", p)
	}
}

// "Don't show again" stops the menu asking: the CLI never picks it, nor a
// notification; "Not now" it may.
func TestMenuStopsAskingRefused(t *testing.T) {
	shortConfirm(t)
	f, _ := menuWriter(t)
	mux := agentMux(f)
	id := getPrompt(t, mux, "0")["promptId"]
	code, body := postFromSocket(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 3})
	if code != http.StatusForbidden || body["code"] != "answer_always_refused" || keysText(f) != "" {
		t.Errorf("CLI choice 3 = %d %v keys %q", code, body, keysText(f))
	}
	code, body = postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 3, "via": "notification"})
	if code != http.StatusForbidden || body["code"] != "answer_always_refused" || keysText(f) != "" {
		t.Errorf("notification choice 3 = %d %v keys %q", code, body, keysText(f))
	}
	code, body = postFromSocket(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 2})
	if code != http.StatusNoContent || keysText(f) != "Down Enter" {
		t.Errorf("CLI choice 2 = %d %v keys %q", code, body, keysText(f))
	}
}

// A grant never answers a menu: answer --delegated is out of scope there.
func TestMenuNeverDelegated(t *testing.T) {
	dt := newDelegateTest(t, fixtureScreen(t, "2.1.352-menu-above-box-draft"), bashUse("pnpm test --run"))
	dt.grant("bash", "pnpm test --run", 30)
	code, out := dt.answer()
	if code != http.StatusConflict || out["code"] != "delegation_out_of_scope" || len(dt.keys()) != 0 {
		t.Errorf("delegated = %d %v keys %v", code, out, dt.keys())
	}
}

// A message to an agent whose menu is open is refused agent_blocked, naming
// the menu, before anything is pasted, whatever its box holds.
func TestMessageRefusedOnMenu(t *testing.T) {
	shortConfirm(t)
	for name, screen := range map[string]string{
		"draft": fixtureScreen(t, "2.1.352-menu-above-box-draft"),
		"empty": strings.Replace(fixtureScreen(t, "2.1.352-menu-above-box-draft"), "\x1b[2mpush và mở PR đi\x1b[22m", "", 1),
	} {
		f := newFakeWriter()
		f.screen = screen
		code, body := postFromSocket(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "review again", "cursor": cursorFor(testSessionID)})
		p, _ := body["prompt"].(map[string]any)
		if code != http.StatusConflict || body["code"] != "agent_blocked" || p == nil || p["title"] != "Teach auto mode about your environment?" {
			t.Errorf("%s: POST = %d %v", name, code, body)
		}
		if p != nil && (p["promptId"] != nil || p["options"] != nil) {
			t.Errorf("%s: the refusal carries the card's id or options: %v", name, p)
		}
		if len(f.pasted) != 0 || len(f.keys) != 0 {
			t.Errorf("%s: pasted %q keys %v", name, f.pasted, f.keys)
		}
	}
}

// An agent whose own status says it waits on a dialog is refused the same
// way, with the dialog its screen shows.
func TestMessageRefusedWhenBlocked(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	f.session.Status = "blocked"
	f.screen = fixtureScreen(t, "2.1.286-permission-bash")
	code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "hi", "cursor": cursorFor(testSessionID)})
	p, _ := body["prompt"].(map[string]any)
	if code != http.StatusConflict || body["code"] != "agent_blocked" || p == nil || p["kind"] != "permission" {
		t.Errorf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 0 || len(f.keys) != 0 {
		t.Errorf("pasted %q keys %v", f.pasted, f.keys)
	}
}

// Once the menu is gone, the draft left in the box over the statusline is
// refused input_has_draft with its text, never pasted over.
func TestMessageRefusedOnDraftOverStatusline(t *testing.T) {
	shortConfirm(t)
	f := newFakeWriter()
	f.screen = fixtureScreen(t, "2.1.352-draft-statusline")
	code, body := postFromSocket(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]string{"text": "review again", "cursor": cursorFor(testSessionID)})
	if code != http.StatusConflict || body["code"] != "input_has_draft" || body["draft"] != "push và mở PR đi" {
		t.Errorf("POST = %d %v", code, body)
	}
	if len(f.pasted) != 0 || len(f.keys) != 0 {
		t.Errorf("pasted %q keys %v", f.pasted, f.keys)
	}
}

func keysText(f *fakeWriter) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, k := range f.keys {
		out = append(out, strings.Join(k, "+"))
	}
	return strings.Join(out, " ")
}
