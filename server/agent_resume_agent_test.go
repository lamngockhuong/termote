package main

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

// resumeAgentMux is a resumeMux whose pane "0" runs Claude Code (or Codex)
// at its prompt: what is pasted shows in its box, Enter submits it.
type resumeAgentMux struct {
	*resumeMux
	amu     sync.Mutex
	agent   AgentSession
	running bool
	screen  string
	pasted  []string
	keys    []string
	nowErr  error
	// workOnPaste: the agent starts a turn once the command is pasted
	workOnPaste bool
}

func (m *resumeAgentMux) AgentSessionNow(context.Context, string) (AgentSession, bool, error) {
	m.amu.Lock()
	defer m.amu.Unlock()
	return m.agent, m.running, m.nowErr
}

func (m *resumeAgentMux) AgentSession(ctx context.Context, pane string) (AgentSession, bool, error) {
	return m.AgentSessionNow(ctx, pane)
}

func (m *resumeAgentMux) Capture(context.Context, string) (string, error) {
	m.amu.Lock()
	defer m.amu.Unlock()
	return m.screen, nil
}

func (m *resumeAgentMux) Paste(_ context.Context, _ string, text string) error {
	m.amu.Lock()
	defer m.amu.Unlock()
	m.pasted = append(m.pasted, text)
	m.screen = m.box(text)
	if m.workOnPaste {
		m.agent.Status = "working"
	}
	return nil
}

func (m *resumeAgentMux) SendKeySequence(_ context.Context, _ string, keys []string) error {
	m.amu.Lock()
	defer m.amu.Unlock()
	m.keys = append(m.keys, keys...)
	if slices.Equal(keys, []string{"Enter"}) {
		m.screen = m.box("")
	}
	return nil
}

// box is the screen of the pane's agent with draft in its input box.
func (m *resumeAgentMux) box(draft string) string {
	if m.agent.Agent == "codex" {
		return codexBox(draft)
	}
	return boxScreen(draft)
}

func newResumeAgentFixture(t *testing.T) (*resumeFixture, *resumeAgentMux) {
	t.Helper()
	shortConfirm(t)
	fx := newResumeFixture(t)
	m := &resumeAgentMux{
		resumeMux: fx.m,
		agent:     AgentSession{Agent: "claude", ID: testSessionID, Status: "idle", Target: "0"},
		running:   true,
		screen:    boxScreen(""),
	}
	fx.h = historyServer(t, fx.historyFixture, m)
	return fx, m
}

func TestResumeHereInClaude(t *testing.T) {
	fx, m := newResumeAgentFixture(t)
	code, body := fx.resume(t, map[string]any{"agent": "claude", "session": histID1, "where": "here"})
	if code != 200 || body["tabId"] != "0" || body["paneId"] != "0" {
		t.Fatalf("here = %d %v", code, body)
	}
	// Claude Code's own /resume, never a shell line or a cleared prompt
	if want := []string{"/resume " + histID1}; !slices.Equal(m.pasted, want) {
		t.Errorf("pasted %q, want %q", m.pasted, want)
	}
	if !slices.Equal(m.keys, []string{"Enter"}) {
		t.Errorf("keys %q", m.keys)
	}
	if len(fx.m.typedLines()) != 0 || len(fx.m.interrupts) != 0 {
		t.Errorf("typed %q, interrupts %v", fx.m.typedLines(), fx.m.interrupts)
	}
}

func TestResumeHereInClaudeRefuses(t *testing.T) {
	fx, m := newResumeAgentFixture(t)
	claude := map[string]any{"agent": "claude", "session": histID1, "where": "here"}
	cases := []struct {
		name string
		req  map[string]any
		set  func()
		code int
		want string
	}{
		// Codex's session: Claude Code cannot open it
		{"other kind", map[string]any{"agent": "codex", "session": histID2, "where": "here"}, func() {}, 409, "resume_agent_kind"},
		{"codex in the pane", claude, func() { m.agent.Agent = "codex" }, 409, "resume_agent_kind"},
		{"working", claude, func() { m.agent.Status = "working" }, 409, "input_not_ready"},
		{"dialog", claude, func() { m.agent.Status = "blocked" }, 409, "input_not_ready"},
		{"draft", claude, func() { m.screen = boxScreen("my draft") }, 409, "input_has_draft"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m.amu.Lock()
			m.agent = AgentSession{Agent: "claude", ID: testSessionID, Status: "idle", Target: "0"}
			m.screen = boxScreen("")
			c.set()
			m.amu.Unlock()
			if code, body := fx.resume(t, c.req); code != c.code || body["code"] != c.want {
				t.Errorf("= %d %v, want %d %s", code, body, c.code, c.want)
			}
		})
	}
	if len(m.keys) != 0 || len(fx.m.typedLines()) != 0 {
		t.Errorf("keys %q, typed %q", m.keys, fx.m.typedLines())
	}
}

// A Claude Code session of another directory than the agent's: its
// /resume would not find it.
func TestResumeHereInClaudeOtherDir(t *testing.T) {
	fx, m := newResumeAgentFixture(t)
	writeClaudeSession(t, fx.claude, fx.sub, histID3, claudeRows(fx.sub, "main", "sub prompt"), time.Now())
	if code, body := fx.resume(t, map[string]any{"agent": "claude", "session": histID3, "where": "here"}); code != 409 || body["code"] != "resume_agent_dir" {
		t.Errorf("other dir = %d %v", code, body)
	}
	if len(m.pasted) != 0 {
		t.Errorf("pasted %q", m.pasted)
	}
}

// No agent in the pane: its shell takes the resume line as before.
func TestResumeHereNoAgentUsesShell(t *testing.T) {
	fx, m := newResumeAgentFixture(t)
	m.running = false
	if code, body := fx.resume(t, map[string]any{"agent": "claude", "session": histID1, "where": "here"}); code != 200 {
		t.Fatalf("here = %d %v", code, body)
	}
	if want := []string{"0 claude --resume " + histID1 + " '--permission-mode' 'manual'"}; !slices.Equal(fx.m.typedLines(), want) {
		t.Errorf("typed %q, want %q", fx.m.typedLines(), want)
	}
}

func TestResumeHereInClaudeEdges(t *testing.T) {
	fx, m := newResumeAgentFixture(t)
	req := map[string]any{"agent": "claude", "session": histID1, "where": "here"}
	// The pane cannot be read, or is gone
	m.nowErr = errors.New("down")
	if code, _ := fx.resume(t, req); code != 500 {
		t.Errorf("read error = %d", code)
	}
	m.nowErr = errUnknownPane
	if code, body := fx.resume(t, req); code != 404 || body["code"] != "unknown_pane" {
		t.Errorf("gone = %d %v", code, body)
	}
	m.nowErr = nil
	// Claude Code's /resume forks nothing
	fork := map[string]any{"agent": "claude", "session": histID1, "where": "here", "fork": true}
	if code, body := fx.resume(t, fork); code != 409 || body["code"] != "resume_agent_kind" {
		t.Errorf("fork = %d %v", code, body)
	}
	if len(m.pasted) != 0 {
		t.Fatalf("pasted %q", m.pasted)
	}
	// A turn started once the check passed: the command waits in its queue
	m.workOnPaste = true
	if code, body := fx.resume(t, req); code != 200 {
		t.Errorf("queued = %d %v", code, body)
	}
	if want := []string{"/resume " + histID1}; !slices.Equal(m.pasted, want) {
		t.Errorf("pasted %q, want %q", m.pasted, want)
	}
}

// Another request holds the pane's input: nothing is pasted.
func TestResumeHereInClaudeLocked(t *testing.T) {
	fx, m := newResumeAgentFixture(t)
	old := agentRequestMost
	agentRequestMost = 0
	t.Cleanup(func() { agentRequestMost = old })
	cfg := testConfig(t)
	cfg.NoAuth, cfg.Pass, cfg.TasksDir = true, "", t.TempDir()
	h, hub, _, agent, err := buildServerWith(cfg, m)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	fx.h = asRole(h, true)
	unlock := agent.input.lock("0")
	code, body := fx.resume(t, map[string]any{"agent": "claude", "session": histID1, "where": "here"})
	unlock()
	if code != 409 || body["code"] != "input_busy" || len(m.pasted) != 0 {
		t.Errorf("locked = %d %v, pasted %q", code, body, m.pasted)
	}
}

// newResumeCodexFixture: pane "0" runs Codex idle at its prompt, in the
// root, where a Codex session (histID3) ran too.
func newResumeCodexFixture(t *testing.T) (*resumeFixture, *resumeAgentMux) {
	t.Helper()
	fx, m := newResumeAgentFixture(t)
	writeHistoryRollout(t, fx.codex, histID3, fx.root, "root codex prompt", time.Now())
	m.agent = AgentSession{Agent: "codex", ID: testCodexID, Status: "idle", Target: "0"}
	m.screen = codexBox("")
	return fx, m
}

func TestResumeHereInCodex(t *testing.T) {
	fx, m := newResumeCodexFixture(t)
	code, body := fx.resume(t, map[string]any{"agent": "codex", "session": histID3, "where": "here"})
	if code != 200 || body["tabId"] != "0" || body["paneId"] != "0" {
		t.Fatalf("here = %d %v", code, body)
	}
	// Codex's own /resume <id>, never codex resume typed into a shell
	if want := []string{"/resume " + histID3}; !slices.Equal(m.pasted, want) {
		t.Errorf("pasted %q, want %q", m.pasted, want)
	}
	if !slices.Equal(m.keys, []string{"Enter"}) {
		t.Errorf("keys %q", m.keys)
	}
	if len(fx.m.typedLines()) != 0 || len(fx.m.interrupts) != 0 {
		t.Errorf("typed %q, interrupts %v", fx.m.typedLines(), fx.m.interrupts)
	}
}

func TestResumeHereInCodexRefuses(t *testing.T) {
	fx, m := newResumeCodexFixture(t)
	codex := map[string]any{"agent": "codex", "session": histID3, "where": "here"}
	cases := []struct {
		name string
		req  map[string]any
		set  func()
		code int
		want string
	}{
		// Claude Code's session: Codex cannot open it
		{"other kind", map[string]any{"agent": "claude", "session": histID1, "where": "here"}, func() {}, 409, "resume_agent_kind"},
		// Codex's /resume forks nothing (its /fork opens a picker)
		{"fork", map[string]any{"agent": "codex", "session": histID3, "where": "here", "fork": true}, func() {}, 409, "resume_agent_kind"},
		// A session of the "sub" dir: not the dir Codex runs in
		{"other dir", map[string]any{"agent": "codex", "session": histID2, "where": "here"}, func() {}, 409, "resume_agent_dir"},
		// Codex takes no command while it works
		{"working", codex, func() { m.agent.Status = "working" }, 409, "input_not_ready"},
		{"dialog", codex, func() { m.agent.Status = "blocked" }, 409, "input_not_ready"},
		{"draft", codex, func() { m.screen = codexBox("my draft") }, 409, "input_has_draft"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m.amu.Lock()
			m.agent = AgentSession{Agent: "codex", ID: testCodexID, Status: "idle", Target: "0"}
			m.screen = codexBox("")
			c.set()
			m.amu.Unlock()
			if code, body := fx.resume(t, c.req); code != c.code || body["code"] != c.want {
				t.Errorf("= %d %v, want %d %s", code, body, c.code, c.want)
			}
		})
	}
	if len(m.pasted) != 0 || len(m.keys) != 0 || len(fx.m.typedLines()) != 0 {
		t.Errorf("pasted %q, keys %q, typed %q", m.pasted, m.keys, fx.m.typedLines())
	}
}

// A turn started once the check passed: Codex would queue the command with
// Tab and switch the conversation when the turn ends, so it stays in the
// box unsubmitted.
func TestResumeHereInCodexStartedWorking(t *testing.T) {
	fx, m := newResumeCodexFixture(t)
	m.workOnPaste = true
	code, body := fx.resume(t, map[string]any{"agent": "codex", "session": histID3, "where": "here"})
	if code != 502 || body["code"] != "delivered_not_submitted" {
		t.Errorf("= %d %v", code, body)
	}
	if want := []string{"/resume " + histID3}; !slices.Equal(m.pasted, want) {
		t.Errorf("pasted %q, want %q", m.pasted, want)
	}
	if len(m.keys) != 0 {
		t.Errorf("keys %q", m.keys)
	}
}

// /resume sent to the agent running in the pane keeps that agent's mode:
// the answer says the mode was not applied.
func TestResumeHereInClaudeModeNotApplied(t *testing.T) {
	fx, _ := newResumeAgentFixture(t)
	code, body := fx.resume(t, map[string]any{"agent": "claude", "session": histID1, "where": "here", "mode": "plan"})
	if code != 200 || body["modeApplied"] != false {
		t.Fatalf("here = %d %v", code, body)
	}
}
