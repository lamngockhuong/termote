package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func waitingFixture(t *testing.T, agent, file string) (full, view *overviewWaiting) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + agent + "/" + file + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	p := readAgentScreen(agent, string(b)).prompt
	if p == nil {
		t.Fatalf("%s: no dialog", file)
	}
	return waitingOf(*p, string(b)), waitingOf(*viewCard(*p), "")
}

// A dialog in a few words: the tool and its command or file, the question,
// or the folder. A view-only client's holds no command, file or folder.
func TestWaitingOfScreens(t *testing.T) {
	for _, tt := range []struct{ agent, file, kind, tool, text, viewText string }{
		{"claude", "screens/2.1.286-permission-bash", "permission", "Bash", "touch scratch-one.txt", ""},
		// The tip and the description over the command are not the command.
		{"claude", "delegate/2.1.330-delegate-bash", "permission", "Bash", "pnpm test --run", ""},
		{"claude", "screens/2.1.345-permission-powershell", "permission", "PowerShell", "touch scratch-one.txt", ""},
		{"claude", "screens/2.1.286-permission-write", "permission", "Write", "hello.txt", ""},
		{"claude", "delegate/2.1.330-delegate-edit", "permission", "Edit", "notes.txt", ""},
		// The header scrolled off: only the row that asks is known.
		{"claude", "screens/2.1.353-permission-create-scrolled", "permission", "", "Do you want to create review-notes.md?", ""},
		{"claude", "screens/2.1.339-ask-single", "question", "", "Which color?", "Color"},
		{"claude", "screens/2.1.339-ask-wizard", "question", "", "Which size do you want?", "Which size do you want?"},
		{"claude", "screens/2.1.352-menu-above-box-draft", "question", "", "Teach auto mode about your environment?", "Teach auto mode about your environment?"},
		{"claude", "screens/2.1.355-trust-folder", "trust", "", "/home/user/demo", ""},
		{"claude", "screens/collie-2.1.278-menu-model-picker--w82", "other", "", "Select model", ""},
		{"codex", "screens/0.159.3-approval-exec", "permission", "Shell", "touch c.txt", ""},
		{"codex", "screens/0.159.3-approval-patch", "permission", "Edit", "/home/user/proj/a.txt", ""},
	} {
		full, view := waitingFixture(t, tt.agent, tt.file)
		if want := (overviewWaiting{tt.kind, tt.tool, tt.text}); *full != want {
			t.Errorf("%s: full = %+v, want %+v", tt.file, *full, want)
		}
		if want := (overviewWaiting{tt.kind, tt.tool, tt.viewText}); *view != want {
			t.Errorf("%s: view-only = %+v, want %+v", tt.file, *view, want)
		}
	}
}

func TestWaitingOfCards(t *testing.T) {
	// A long command is cut, and says so.
	full, _ := waitingFixture(t, "claude", "delegate/2.1.330-delegate-bash-wrapped")
	if !strings.HasPrefix(full.Text, "pnpm test --run --flag01 ") || !strings.HasSuffix(full.Text, "…") || len([]rune(full.Text)) != waitingTextMax+1 {
		t.Errorf("long command = %q", full.Text)
	}
	for name, tt := range map[string]struct {
		p    AgentPrompt
		want overviewWaiting
	}{
		"opencode": {AgentPrompt{Kind: "permission", Title: "Allow shell?", Action: "shell", Body: "git push\norigin", opencodeID: "per_1"},
			overviewWaiting{"permission", "shell", "git push origin"}},
		"opencode cut": {AgentPrompt{Kind: "permission", Title: "Allow shell?", Action: "shell", Body: "git push", Cut: true, opencodeID: "per_1"},
			overviewWaiting{"permission", "shell", ""}},
		"unknown header": {AgentPrompt{Kind: "permission", Title: "Fetch", Body: "https://example.com"},
			overviewWaiting{"permission", "Fetch", ""}},
		"known header, cut": {AgentPrompt{Kind: "permission", Title: "Bash command", Cut: true},
			overviewWaiting{"permission", "Bash", ""}},
		"codex command off the screen": {AgentPrompt{Kind: "unsupported", Title: codexRunTitle},
			overviewWaiting{"permission", "Shell", ""}},
		// Only Codex's own dialogs are known by their titles.
		"opencode form titled as a codex approval": {AgentPrompt{Kind: "form", Title: codexRunTitle, opencodeID: "frm_1"},
			overviewWaiting{"question", "", codexRunTitle}},
		"opencode form not shown, titled as a codex approval": {AgentPrompt{Kind: "unsupported", Title: codexRunTitle, opencodeID: "frm_1"},
			overviewWaiting{"other", "", codexRunTitle}},
		"form without a title": {AgentPrompt{Kind: "form", Fields: []PromptField{{Title: "Region"}}},
			overviewWaiting{"question", "", "Region"}},
	} {
		if got := *waitingOf(tt.p, ""); got != tt.want {
			t.Errorf("%s = %+v, want %+v", name, got, tt.want)
		}
	}
}

// A question under a tab row that wraps is named from its first row on.
func TestWaitingOfWrappedQuestion(t *testing.T) {
	b, err := os.ReadFile("testdata/claude/screens/2.1.339-hc-ask-wizard-quoted.txt")
	if err != nil {
		t.Fatal(err)
	}
	p := readAgentScreen("claude", string(b)).prompt
	if p == nil || p.Body == "" {
		t.Fatalf("not a wrapped question: %+v", p)
	}
	full := waitingOf(*p, string(b))
	if want := waitingLine(p.Title + " " + p.Body); full.Kind != "question" || full.Text != want {
		t.Errorf("full = %+v, want %q", full, want)
	}
	if !strings.HasPrefix(full.Text, "`machine update`") {
		t.Errorf("the first row is missing: %q", full.Text)
	}
}

// slowCapture is a pane whose screen is not read before release is closed.
type slowCapture struct {
	*fakeWriter
	release chan struct{}
}

func (s slowCapture) Capture(ctx context.Context, target string) (string, error) {
	<-s.release
	return s.fakeWriter.Capture(ctx, target)
}

// A screen slow to read costs the card what it waits for, never the summary
// of the transcript.
func TestOverviewSlowDialog(t *testing.T) {
	defer func(d time.Duration) { overviewBudget = d }(overviewBudget)
	overviewBudget = 300 * time.Millisecond
	f := newFakeWriter()
	f.session.Status = "blocked"
	f.screen = fixtureScreen(t, "2.1.286-permission-bash")
	f.snap = agentPanes(1)
	f.snap.Groups[0].Tabs[0].Panes[0].Agent.Status = "blocked"
	slow := slowCapture{f, make(chan struct{})}
	defer close(slow.release)
	mux := http.NewServeMux()
	registerMuxRoutes(mux, slow, newStreamTokenStore(), nil, nil)
	serve(mux, httptest.NewRequest(http.MethodGet, "/api/mux/snapshot", nil))
	res := getOverview(t, mux, false)
	if len(res.Panes) != 1 || slices.Contains(res.Panes[0].Unavailable, "transcript") || res.Panes[0].Waiting != nil {
		t.Errorf("panes = %+v", res.Panes)
	}
}

// The overview names what a blocked pane waits for, to each role what it may
// read, and reads no screen for a pane that is not blocked.
func TestOverviewWaiting(t *testing.T) {
	f := newFakeWriter()
	f.session.Status = "blocked"
	f.screen = fixtureScreen(t, "2.1.286-permission-bash")
	f.snap = agentPanes(1)
	f.snap.Groups[0].Tabs[0].Panes[0].Agent.Status = "blocked"
	mux := http.NewServeMux()
	agent := registerMuxRoutes(mux, f, newStreamTokenStore(), nil, nil)
	agent.overview = newTTLCache[overviewRead](0)
	agent.sessions = newTTLCache[agentLookup](0)
	agent.input.captures = newTTLCache[string](0)
	snapshot := func() { serve(mux, httptest.NewRequest(http.MethodGet, "/api/mux/snapshot", nil)) }
	waiting := func(viewOnly bool) *overviewWaiting {
		t.Helper()
		res := getOverview(t, mux, viewOnly)
		if len(res.Panes) != 1 {
			t.Fatalf("panes = %+v", res.Panes)
		}
		return res.Panes[0].Waiting
	}
	snapshot()
	if w := waiting(false); w == nil || *w != (overviewWaiting{"permission", "Bash", "touch scratch-one.txt"}) {
		t.Errorf("full = %+v", w)
	}
	if w := waiting(true); w == nil || *w != (overviewWaiting{"permission", "Bash", ""}) {
		t.Errorf("view-only = %+v", w)
	}
	set := func(change func()) {
		f.mu.Lock()
		defer f.mu.Unlock()
		change()
	}
	// No dialog on the screen any more.
	set(func() { f.screen = boxScreen("") })
	if w := waiting(false); w != nil {
		t.Errorf("no dialog = %+v", w)
	}
	// An agent still starting: its trust dialog alone.
	set(func() {
		st := f.session
		f.starting, f.found = &st, false
		f.screen = fixtureScreen(t, "2.1.355-trust-folder")
	})
	if w := waiting(false); w == nil || *w != (overviewWaiting{"trust", "", "/home/user/demo"}) {
		t.Errorf("starting = %+v", w)
	}
	set(func() { f.screen = fixtureScreen(t, "2.1.286-permission-bash") })
	if w := waiting(false); w != nil {
		t.Errorf("starting, no trust dialog = %+v", w)
	}
	set(func() { f.starting, f.found = nil, true })
	f.snap.Groups[0].Tabs[0].Panes[0].Agent.Status = "done"
	set(func() { f.session.Status = "working" })
	snapshot()
	agent.input.captures = nil // a capture would panic
	if w := waiting(false); w != nil {
		t.Errorf("not blocked = %+v", w)
	}
}

// A question held for Claude Code's hook is the one the card names, and
// naming it neither issues a promptId nor counts as an answer.
func TestPaneWaitingHeldQuestion(t *testing.T) {
	e := newClaudeHookEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := e.hook(ctx, e.event(t, "permission-request-three"))
	p := e.heldPrompt(t)
	full, view := e.api.paneWaiting("0")
	if full == nil || full.Kind != "question" || full.Text != p.Title || view == nil || view.Text != p.Title {
		t.Errorf("held = %+v, view-only %+v, card title %q", full, view, p.Title)
	}
	if again := e.prompt(t); again == nil || again.PromptID != p.PromptID {
		t.Errorf("the card changed: %+v", again)
	}
	cancel()
	waitBody(t, got)
}

// OpenCode's dialog comes from its service, not the screen.
func TestPaneWaitingOpencode(t *testing.T) {
	oc, f := opencodePane(t, "sesFixP1", "blocked")
	oc.permissions["sesFixP1"] = testOpencodeFixture(t, "permission-list.json")
	a := registerMuxRoutes(http.NewServeMux(), f, newStreamTokenStore(), nil, nil)
	full, view := a.paneWaiting("0")
	if full == nil || full.Kind != "permission" || full.Tool != "shell" || full.Text == "" {
		t.Errorf("full = %+v", full)
	}
	if view == nil || *view != (overviewWaiting{"permission", "shell", ""}) {
		t.Errorf("view-only = %+v", view)
	}
}
