package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// hookFixture is a recorded Claude Code 2.1.339 hook input, its session and
// transcript set to the test's.
func hookFixture(t *testing.T, name, session, transcript string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/claude/hooks/2.1.339-" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	v["session_id"], v["transcript_path"] = session, transcript
	out, _ := json.Marshal(v)
	return out
}

func toolInputOf(t *testing.T, event []byte) json.RawMessage {
	t.Helper()
	var ev claudeHookEvent
	if err := json.Unmarshal(event, &ev); err != nil {
		t.Fatal(err)
	}
	return ev.ToolInput
}

func TestClaudeQuestionsOf(t *testing.T) {
	multi := toolInputOf(t, hookFixture(t, "permission-request-multi", testSessionID, "/x"))
	qs, ok := claudeQuestionsOf(multi)
	if !ok || len(qs) != 1 || !qs[0].MultiSelect || len(qs[0].Options) != 3 || qs[0].Header != "Colors" {
		t.Fatalf("multi = %+v %v", qs, ok)
	}
	three := toolInputOf(t, hookFixture(t, "permission-request-three", testSessionID, "/x"))
	if qs, ok := claudeQuestionsOf(three); !ok || len(qs) != 3 || qs[1].MultiSelect {
		t.Fatalf("three = %+v %v", qs, ok)
	}
	opt := `{"label":"A"},{"label":"B"}`
	q := func(s string) string { return `{"question":"` + s + `","options":[` + opt + `]}` }
	for name, in := range map[string]string{
		"answered":       `{"questions":[` + q("x") + `],"answers":{"x":"A"}}`,
		"no questions":   `{"questions":[]}`,
		"five":           `{"questions":[` + strings.Join([]string{q("a"), q("b"), q("c"), q("d"), q("e")}, ",") + `]}`,
		"one option":     `{"questions":[{"question":"x","options":[{"label":"A"}]}]}`,
		"same label":     `{"questions":[{"question":"x","options":[{"label":"A"},{"label":"A"}]}]}`,
		"blank question": `{"questions":[` + q(" ") + `]}`,
		"same question":  `{"questions":[` + q("x") + `,` + q("x") + `]}`,
		"empty label":    `{"questions":[{"question":"x","options":[{"label":""},{"label":"B"}]}]}`,
		"not json":       `nope`,
	} {
		if _, ok := claudeQuestionsOf(json.RawMessage(in)); ok {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The answer is what Claude Code's terminal sends: labels in option order,
// then the typed text, joined by ", "; notes and previews in annotations.
func TestClaudeHookDecision(t *testing.T) {
	in := toolInputOf(t, hookFixture(t, "permission-request-three", testSessionID, "/x"))
	qs, _ := claudeQuestionsOf(in)
	qs[1].Options[1].Preview = "┌grid┐"
	h := &claudeHeld{input: in, questions: qs}
	out, err := claudeHookDecision(h, []claudeAnswer{{picked: []int{0, 1}}, {picked: []int{1}, note: "wide"}, {typed: "zed"}})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HookSpecificOutput struct {
			HookEventName string `json:"hookEventName"`
			Decision      struct {
				Behavior     string `json:"behavior"`
				UpdatedInput struct {
					Questions   []claudeQuestion             `json:"questions"`
					Answers     map[string]string            `json:"answers"`
					Annotations map[string]map[string]string `json:"annotations"`
				} `json:"updatedInput"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	o := got.HookSpecificOutput
	u := o.Decision.UpdatedInput
	if o.HookEventName != "PermissionRequest" || o.Decision.Behavior != "allow" || len(u.Questions) != 3 {
		t.Fatalf("out = %s", out)
	}
	want := map[string]string{"Which colors?": "Red, Blue", "Which layout?": "Grid", "Who are you?": "zed"}
	for k, v := range want {
		if u.Answers[k] != v {
			t.Errorf("answers[%q] = %q, want %q", k, u.Answers[k], v)
		}
	}
	if n := u.Annotations["Which layout?"]; n["notes"] != "wide" || n["preview"] != "┌grid┐" || len(u.Annotations) != 1 {
		t.Errorf("annotations = %v", u.Annotations)
	}
	if !strings.Contains(string(out), "┌grid┐") {
		t.Errorf("HTML-escaped or changed: %s", out)
	}
	if claudeAnswersKey(out) != canonicalJSON(json.RawMessage(`{"Which colors?":"Red, Blue","Which layout?":"Grid","Who are you?":"zed"}`)) {
		t.Errorf("answers key = %s", claudeAnswersKey(out))
	}
}

// claudeHookEnv is a server with one Claude pane "0" running testSessionID,
// blocked, and the hook installed in a Claude dir.
type claudeHookEnv struct {
	mux    *http.ServeMux
	api    *agentAPI
	f      *fakeWriter
	claude string
}

func newClaudeHookEnv(t *testing.T) *claudeHookEnv {
	t.Helper()
	shortConfirm(t)
	f := newFakeWriter()
	f.session.Status = "blocked"
	mux := http.NewServeMux()
	a := registerMuxRoutes(mux, f, newStreamTokenStore(), nil, nil)
	claude := canonicalDir(t.TempDir())
	inst := newClaudeHookInstaller(filepath.Join(t.TempDir(), "claude-hook"), "/opt/termote/bin/termote", "release")
	inst.claudeVersion = func() string { return "2.1.339" }
	inst.managed = nil
	if err := inst.install(claude); err != nil {
		t.Fatal(err)
	}
	a.claudeHookInst = inst
	a.registerClaudeHookRoutes(mux)
	a.activity.observe(1, Snapshot{Groups: []Group{{ID: "g", Tabs: []Tab{{ID: "t", Panes: []Pane{
		{ID: "0", Agent: &AgentInfo{Name: "claude", Status: "blocked"}}}}}}}})
	return &claudeHookEnv{mux: mux, api: a, f: f, claude: claude}
}

func (e *claudeHookEnv) transcript() string {
	return filepath.Join(e.claude, "projects", "-work", testSessionID+".jsonl")
}

func (e *claudeHookEnv) event(t *testing.T, name string) []byte {
	return hookFixture(t, name, testSessionID, e.transcript())
}

// hook posts an event over the local socket in the background; the channel
// gets its answer's body (or "" when the request was cancelled).
func (e *claudeHookEnv) hook(ctx context.Context, body []byte) <-chan string {
	got := make(chan string, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/mux/claude-hook", strings.NewReader(string(body)))
		req = onLocalSocket(req.WithContext(ctx))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.mux.ServeHTTP(rec, req)
		got <- rec.Body.String()
	}()
	return got
}

func (e *claudeHookEnv) prompt(t *testing.T) *AgentPrompt {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/mux/panes/0/agent/prompt", nil)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	var res struct {
		Prompt *AgentPrompt `json:"prompt"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
		t.Fatalf("prompt = %d %s", rec.Code, rec.Body)
	}
	return res.Prompt
}

// heldPrompt waits for the request to be held and gives its card.
func (e *claudeHookEnv) heldPrompt(t *testing.T) *AgentPrompt {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if e.api.claudeHook.current("0", testSessionID) != nil {
			return e.prompt(t)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the question was never held")
	return nil
}

func (e *claudeHookEnv) answer(t *testing.T, id string, choice any) (int, map[string]any) {
	t.Helper()
	return postJSON(t, e.mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": choice})
}

func waitBody(t *testing.T, got <-chan string) string {
	t.Helper()
	select {
	case b := <-got:
		return b
	case <-time.After(5 * time.Second):
		t.Fatal("the hook got no answer")
		return ""
	}
}

func TestClaudeHookRouteOnlyOnLocalSocket(t *testing.T) {
	e := newClaudeHookEnv(t)
	req := httptest.NewRequest(http.MethodPost, "/api/mux/claude-hook", strings.NewReader(string(e.event(t, "stop"))))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("over TCP = %d", rec.Code)
	}
}

// No decision at once: a dir the hook is not on for, a session no pane or
// two panes run, a request the card cannot take.
func TestClaudeHookNoDecision(t *testing.T) {
	e := newClaudeHookEnv(t)
	ctx := context.Background()
	other := hookFixture(t, "permission-request-multi", testSessionID, "/elsewhere/projects/x/"+testSessionID+".jsonl")
	if b := waitBody(t, e.hook(ctx, other)); b != "{}" {
		t.Errorf("another dir = %q", b)
	}
	stranger := hookFixture(t, "permission-request-multi", "99999999-2222-4333-8444-555555555555", e.transcript())
	if b := waitBody(t, e.hook(ctx, stranger)); b != "{}" {
		t.Errorf("unknown session = %q", b)
	}
	var v map[string]any
	json.Unmarshal(e.event(t, "permission-request-multi"), &v)
	v["tool_input"] = map[string]any{"questions": []any{}}
	bad, _ := json.Marshal(v)
	if b := waitBody(t, e.hook(ctx, bad)); b != "{}" {
		t.Errorf("no questions = %q", b)
	}
	e.api.activity.observe(2, Snapshot{Groups: []Group{{ID: "g", Tabs: []Tab{{ID: "t", Panes: []Pane{
		{ID: "0", Agent: &AgentInfo{Name: "claude", Status: "blocked"}},
		{ID: "1", Agent: &AgentInfo{Name: "claude", Status: "blocked"}}}}}}}})
	if b := waitBody(t, e.hook(ctx, e.event(t, "permission-request-multi"))); b != "{}" {
		t.Errorf("two panes = %q", b)
	}
}

// Several questions are one form; the answer reaches the hook as the
// terminal would send it.
func TestClaudeHookFormAnswer(t *testing.T) {
	e := newClaudeHookEnv(t)
	got := e.hook(context.Background(), e.event(t, "permission-request-three"))
	p := e.heldPrompt(t)
	if p == nil || p.Kind != "form" || len(p.Fields) != 3 || p.PromptID == "" {
		t.Fatalf("card = %+v", p)
	}
	if f := p.Fields[0]; f.Type != "multiselect" || !f.Custom || !f.Notes || f.Title != "Colors" || f.Options[0].Value != "Red" {
		t.Errorf("field = %+v", f)
	}
	if code, body := e.answer(t, p.PromptID, map[string]any{"answer": map[string]any{"q0": []string{"Red"}}}); code != http.StatusBadRequest {
		t.Errorf("one answer of three = %d %v", code, body)
	}
	choice := map[string]any{"answer": map[string]any{"q0": []string{"Blue", "Red"}, "q1": "List", "q2": "zed"},
		"notes": map[string]string{"q1": "a note"}}
	if code, body := e.answer(t, p.PromptID, choice); code != http.StatusNoContent {
		t.Fatalf("answer = %d %v", code, body)
	}
	out := waitBody(t, got)
	if !claudeHookDecisionOK([]byte(out)) {
		t.Fatalf("hook = %s", out)
	}
	if !strings.Contains(out, `"answers":{"Which colors?":"Red, Blue","Which layout?":"List","Who are you?":"zed"}`) ||
		!strings.Contains(out, `"annotations":{"Which layout?":{"notes":"a note"}}`) {
		t.Errorf("hook = %s", out)
	}
	if len(e.f.keys) != 0 || len(e.f.pasted) != 0 {
		t.Errorf("keys %v pasted %v", e.f.keys, e.f.pasted)
	}
	if p := e.prompt(t); p != nil {
		t.Errorf("card after = %+v", p)
	}
}

// One multiSelect question: a number ticks, the typed text sends the ticks
// with it.
func TestClaudeHookMultiSelect(t *testing.T) {
	e := newClaudeHookEnv(t)
	got := e.hook(context.Background(), e.event(t, "permission-request-multi"))
	p := e.heldPrompt(t)
	if p.Kind != "multiselect" || p.Title != "Colors" || p.Body != "Which colors?" || len(p.Options) != 3 ||
		p.FreeText == nil || p.FreeText.Index != 4 || p.Options[0].Detail != "Red" {
		t.Fatalf("card = %+v", p)
	}
	if code, _ := e.answer(t, p.PromptID, "next"); code != http.StatusBadRequest {
		t.Errorf("nothing ticked = %d", code)
	}
	other := e.prompt(t) // another client's card of the same ticks
	if code, body := e.answer(t, p.PromptID, 1); code != http.StatusNoContent {
		t.Fatalf("tick = %d %v", code, body)
	}
	if code, _ := e.answer(t, other.PromptID, "next"); code == http.StatusNoContent {
		t.Errorf("an id for the ticks before a tick was taken")
	}
	next := e.prompt(t)
	if next.PromptID == p.PromptID || !next.Options[0].Checked || next.Options[1].Checked {
		t.Fatalf("after the tick = %+v", next)
	}
	if code, _ := e.answer(t, next.PromptID, map[string]string{"text": "my\x1btext"}); code != http.StatusBadRequest {
		t.Errorf("control character = %d", code)
	}
	if code, body := e.answer(t, next.PromptID, map[string]string{"text": "my text"}); code != http.StatusNoContent {
		t.Fatalf("text = %d %v", code, body)
	}
	if out := waitBody(t, got); !strings.Contains(out, `"answers":{"Which colors?":"Red, my text"}`) {
		t.Errorf("hook = %s", out)
	}
}

// Answered in the terminal first: the PostToolUse releases the request, the
// card falls back to the screen, and a late answer is told so.
func TestClaudeHookAnsweredInTerminal(t *testing.T) {
	e := newClaudeHookEnv(t)
	got := e.hook(context.Background(), e.event(t, "permission-request-multi"))
	p := e.heldPrompt(t)
	if b := waitBody(t, e.hook(context.Background(), e.event(t, "post-tool-use-multi"))); b != "{}" {
		t.Fatalf("PostToolUse = %q", b)
	}
	if b := waitBody(t, got); b != "{}" {
		t.Errorf("released hook = %q", b)
	}
	if p := e.prompt(t); p != nil {
		t.Errorf("card = %+v", p)
	}
	if code, body := e.answer(t, p.PromptID, 1); code != http.StatusConflict || body["code"] != "prompt_answered_elsewhere" {
		t.Errorf("late answer = %d %v", code, body)
	}
}

// The hook killed (its connection closed), a Stop, or another session in
// the pane: the request goes.
func TestClaudeHookRelease(t *testing.T) {
	e := newClaudeHookEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	got := e.hook(ctx, e.event(t, "permission-request-multi"))
	e.heldPrompt(t)
	cancel()
	waitBody(t, got)
	if h := e.api.claudeHook.current("0", testSessionID); h != nil {
		t.Errorf("held after the hook went")
	}

	got = e.hook(context.Background(), e.event(t, "permission-request-multi"))
	e.heldPrompt(t)
	waitBody(t, e.hook(context.Background(), e.event(t, "stop")))
	if b := waitBody(t, got); b != "{}" {
		t.Errorf("after Stop = %q", b)
	}

	got = e.hook(context.Background(), e.event(t, "permission-request-multi"))
	e.heldPrompt(t)
	if h := e.api.claudeHook.current("0", "99999999-2222-4333-8444-555555555555"); h != nil {
		t.Errorf("held for another session")
	}
	if b := waitBody(t, got); b != "{}" {
		t.Errorf("after the session changed = %q", b)
	}
}

// Cancel lets the question go: the hook decides nothing, the terminal's
// dialog stays.
func TestClaudeHookCancel(t *testing.T) {
	e := newClaudeHookEnv(t)
	got := e.hook(context.Background(), e.event(t, "permission-request-three"))
	p := e.heldPrompt(t)
	if code, body := e.answer(t, p.PromptID, "cancel"); code != http.StatusNoContent {
		t.Fatalf("cancel = %d %v", code, body)
	}
	if b := waitBody(t, got); b != "{}" {
		t.Errorf("hook = %q", b)
	}
}

// Once the card lets the question go, the dialog Claude Code (2.1.341) draws
// in the terminal is the card, answered with keys one tab at a time; a
// delegated answer is refused before: a question is no permission dialog.
func TestClaudeHookCancelThenScreen(t *testing.T) {
	e := newClaudeHookEnv(t)
	b, err := os.ReadFile(filepath.Join("testdata", "claude", "screens", "2.1.341-ask-wizard.txt"))
	if err != nil {
		t.Fatal(err)
	}
	e.f.screen = string(b)
	got := e.hook(context.Background(), e.event(t, "permission-request-three"))
	p := e.heldPrompt(t)
	if p == nil || p.Kind != "form" {
		t.Fatalf("card = %+v", p)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/mux/panes/0/agent/answer",
		strings.NewReader(`{"promptId":"`+p.PromptID+`","delegated":true}`))
	req = onLocalSocket(req)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	var body map[string]any
	json.Unmarshal(rec.Body.Bytes(), &body)
	if code := rec.Code; code != http.StatusConflict || body["code"] != "delegation_out_of_scope" || body["reason"] != "unparsed" {
		t.Fatalf("delegated = %d %v", code, body)
	}
	if code, body := e.answer(t, p.PromptID, "cancel"); code != http.StatusNoContent {
		t.Fatalf("cancel = %d %v", code, body)
	}
	if b := waitBody(t, got); b != "{}" {
		t.Errorf("hook = %q", b)
	}
	p = e.prompt(t)
	if p == nil || p.Kind != "select" || p.Title != "Which size do you want?" || len(p.Steps) != 3 || p.PromptID == "" {
		t.Fatalf("screen card = %+v", p)
	}
}

// A view-only client sees what is asked, without a promptId or the options.
func TestClaudeHookViewOnly(t *testing.T) {
	e := newClaudeHookEnv(t)
	got := e.hook(context.Background(), e.event(t, "permission-request-three"))
	e.heldPrompt(t)
	req := httptest.NewRequest(http.MethodGet, "/api/mux/panes/0/agent/prompt", nil)
	req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	var res struct {
		Prompt *AgentPrompt `json:"prompt"`
	}
	json.Unmarshal(rec.Body.Bytes(), &res)
	if p := res.Prompt; p == nil || p.PromptID != "" || p.Kind != "form" || len(p.Fields) != 3 || len(p.Fields[0].Options) != 0 {
		t.Fatalf("view-only card = %s", rec.Body)
	}
	e.api.claudeHook.closeAll()
	waitBody(t, got)
}

// At most claudeHookPerPane requests are held for a pane.
func TestClaudeHookStoreBounds(t *testing.T) {
	s := newClaudeHookStore()
	in := json.RawMessage(`{"questions":[{"question":"x","options":[{"label":"A"},{"label":"B"}]}]}`)
	qs, _ := claudeQuestionsOf(in)
	for range claudeHookPerPane {
		if _, err := s.add("0", testSessionID, in, qs); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.add("0", testSessionID, in, qs); !errors.Is(err, errClaudeHookFull) {
		t.Errorf("one more = %v", err)
	}
	now := time.Now()
	s.now = func() time.Time { return now.Add(claudeHookMaxAge) }
	if h := s.current("0", testSessionID); h != nil {
		t.Errorf("held past its age")
	}
}

func readSettingsJSON(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, claudeSettingsFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestClaudeHookInstall(t *testing.T) {
	dir := t.TempDir()
	orig := "{\n  \"model\": \"opus\",\n  \"hooks\": {\n    \"Stop\": [{\"hooks\": [{\"type\": \"command\", \"command\": \"notify\"}]}]\n  },\n  \"env\": {\"A\": \"1\"}\n}\n"
	os.WriteFile(filepath.Join(dir, claudeSettingsFile), []byte(orig), 0o600)
	s := newClaudeHookInstaller(filepath.Join(t.TempDir(), "claude-hook"), "/opt/termote/bin/termote", "release")
	s.claudeVersion = func() string { return "2.1.339" }
	s.managed = nil
	s.goos = "linux"
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	got := readSettingsJSON(t, dir)
	var v struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Hooks["Stop"]) != 2 || !strings.Contains(string(v.Hooks["Stop"][0]), "notify") ||
		len(v.Hooks["PermissionRequest"]) != 1 || len(v.Hooks["PostToolUse"]) != 1 {
		t.Fatalf("hooks = %s", got)
	}
	want := `{"hooks":[{"args":["claude-hook"],"command":"/opt/termote/bin/termote","timeout":86400,"type":"command"}],"matcher":"^AskUserQuestion$"}`
	if canonicalJSON(v.Hooks["PermissionRequest"][0]) != want {
		t.Errorf("entry = %s", v.Hooks["PermissionRequest"][0])
	}
	if strings.Index(got, `"model"`) > strings.Index(got, `"hooks"`) || strings.Index(got, `"hooks"`) > strings.Index(got, `"env"`) {
		t.Errorf("keys reordered: %s", got)
	}
	// Again: nothing changes.
	if err := s.install(dir); err != nil || readSettingsJSON(t, dir) != got {
		t.Errorf("second install changed it: %v", err)
	}
	if !s.installedFor(filepath.Join(dir, "projects", "x", "s.jsonl")) || s.installedFor(filepath.Join(filepath.Dir(dir), "x.jsonl")) {
		t.Errorf("installedFor")
	}
	if o, err := s.uninstall(dir); err != nil || o != claudeHookRemoved {
		t.Fatalf("uninstall = %v %v", o, err)
	}
	var after, before any
	json.Unmarshal([]byte(readSettingsJSON(t, dir)), &after)
	json.Unmarshal([]byte(orig), &before)
	if canonicalJSON(compactJSON(after)) != canonicalJSON(compactJSON(before)) {
		t.Errorf("after uninstall = %s", readSettingsJSON(t, dir))
	}
	if len(s.installedDirs()) != 0 {
		t.Errorf("still listed")
	}
}

// On Windows the launcher is a .cmd, which exec form cannot spawn: the entry
// runs it through PowerShell, and the exec-form entry an older Termote added
// is replaced, not left beside it.
func TestClaudeHookInstallWindows(t *testing.T) {
	dir := t.TempDir()
	exe := `C:\Users\a b's\AppData\Local\termote\bin\termote.cmd`
	s := newClaudeHookInstaller(filepath.Join(t.TempDir(), "claude-hook"), exe, "release")
	s.goos = "windows"
	s.managed = nil
	old := compactJSON(map[string]any{"hooks": []any{map[string]any{"type": "command", "command": exe,
		"args": []string{claudeHookArg}, "timeout": 10}}})
	settings := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"notify"}]},` + string(old) + `]}}`
	os.WriteFile(filepath.Join(dir, claudeSettingsFile), []byte(settings), 0o600)
	if err := s.saveManifest(claudeHookManifest{Entries: []claudeHookDirEntry{{Dir: dir, HooksExisted: true,
		Added: []claudeHookAdded{{Event: "Stop", Entry: old}}}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	var v struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	got := readSettingsJSON(t, dir)
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatal(err)
	}
	want := canonicalJSON(json.RawMessage(`{"hooks":[{"command":"& 'C:\\Users\\a b''s\\AppData\\Local\\termote\\bin\\termote.cmd' claude-hook; exit $LASTEXITCODE","shell":"powershell","timeout":10,"type":"command"}]}`))
	if len(v.Hooks["Stop"]) != 2 || !strings.Contains(string(v.Hooks["Stop"][0]), "notify") || canonicalJSON(v.Hooks["Stop"][1]) != want {
		t.Fatalf("hooks = %s", got)
	}
	if err := s.install(dir); err != nil || readSettingsJSON(t, dir) != got {
		t.Errorf("second install changed it: %v", err)
	}
	if o, err := s.uninstall(dir); err != nil || o != claudeHookRemoved {
		t.Fatalf("uninstall = %v %v", o, err)
	}
	if got := readSettingsJSON(t, dir); strings.Contains(got, "termote") || !strings.Contains(got, "notify") {
		t.Errorf("after uninstall = %s", got)
	}
}

// No hooks key before: none after; an entry the user changed stays.
func TestClaudeHookUninstallKeepsUserChanges(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, claudeSettingsFile), []byte("{\"model\": \"opus\"}\n"), 0o600)
	s := newClaudeHookInstaller(filepath.Join(t.TempDir(), "claude-hook"), "/opt/termote/bin/termote", "release")
	s.claudeVersion = func() string { return "2.1.339" }
	s.managed = nil
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	if o, err := s.uninstall(dir); err != nil || o != claudeHookRemoved {
		t.Fatalf("uninstall = %v %v", o, err)
	}
	if got := readSettingsJSON(t, dir); strings.Contains(got, "hooks") {
		t.Errorf("hooks left: %s", got)
	}

	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	changed := strings.ReplaceAll(readSettingsJSON(t, dir), "86400", "600")
	changed = strings.ReplaceAll(changed, `"timeout": 10`, `"timeout": 11`)
	os.WriteFile(filepath.Join(dir, claudeSettingsFile), []byte(changed), 0o600)
	if o, err := s.uninstall(dir); err != nil || o != claudeHookChanged {
		t.Fatalf("uninstall changed = %v %v", o, err)
	}
	if readSettingsJSON(t, dir) != changed {
		t.Errorf("a changed file was written")
	}
}

func TestClaudeHookInstallRefusals(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range []string{"unknown", "container"} {
		s := newClaudeHookInstaller(filepath.Join(t.TempDir(), "claude-hook"), "/x/termote", kind)
		s.managed = nil
		if err := s.install(dir); err != errClaudeHookUnstable {
			t.Errorf("%s = %v", kind, err)
		}
	}
	// A checkout's server/termote-dev stays where its service runs it.
	s := newClaudeHookInstaller(filepath.Join(t.TempDir(), "claude-hook"), "/x/termote-dev", "checkout")
	s.managed = nil
	if err := s.install(dir); err != nil {
		t.Errorf("checkout = %v", err)
	}
	if got := s.installedDirs(); len(got) != 1 || got[0] != dir {
		t.Errorf("checkout installed in %v", got)
	}
	managed := filepath.Join(t.TempDir(), "managed-settings.json")
	os.WriteFile(managed, []byte(`{"allowManagedHooksOnly": true}`), 0o600)
	dir = t.TempDir()
	s = newClaudeHookInstaller(filepath.Join(t.TempDir(), "claude-hook"), "/x/termote", "release")
	s.claudeVersion = func() string { return "2.1.339" }
	s.managed = []string{managed}
	if err := s.install(dir); err != errClaudeHookManaged {
		t.Errorf("managed = %v", err)
	}
	os.WriteFile(filepath.Join(dir, claudeSettingsFile), []byte("{nope"), 0o600)
	s.managed = nil
	if err := s.install(dir); err != errClaudeHookUnreadable {
		t.Errorf("unreadable = %v", err)
	}
}

// Turning it on is a signed-in browser's; off any full client's.
func TestClaudeHookSettingsRoute(t *testing.T) {
	e := newClaudeHookEnv(t)
	e.api.planLimits = newPlanLimits(t.TempDir(), t.TempDir(), canonicalDir(t.TempDir()), t.TempDir())
	if code, body := postJSON(t, e.mux, "/api/mux/claude-hook/settings", map[string]any{"enabled": true}); code != http.StatusForbidden || body["code"] != "claude_hook_browser_only" {
		t.Errorf("on from the CLI = %d %v", code, body)
	}
	code, body := postJSON(t, e.mux, "/api/mux/claude-hook/settings", map[string]any{"enabled": false})
	if code != http.StatusOK {
		t.Fatalf("off = %d %v", code, body)
	}
	if len(e.api.claudeHookInst.installedDirs()) != 0 {
		t.Errorf("still installed")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/mux/claude-hook/state", nil)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	var v claudeHookView
	if json.Unmarshal(rec.Body.Bytes(), &v) != nil || !v.Available || v.Enabled || v.Full {
		t.Errorf("state = %s", rec.Body)
	}
	// Only an install whose executable may move is refused.
	for kind, want := range map[string]string{"release": "", "homebrew": "", "checkout": "", "unknown": "unstable_install", "container": "unstable_install"} {
		e.api.claudeHookInst.kind = kind
		rec := httptest.NewRecorder()
		e.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mux/claude-hook/state", nil))
		var v claudeHookView
		if json.Unmarshal(rec.Body.Bytes(), &v) != nil || v.Reason != want || v.Available != (want == "") {
			t.Errorf("%s: state = %s", kind, rec.Body)
		}
	}
}

// The command prints the server's decision, and nothing when there is no
// server or the answer is not a decision.
func TestClaudeHookCommand(t *testing.T) {
	tc := newTestCLI(t, runtime.GOOS)
	orig := dialLocalServer
	t.Cleanup(func() { dialLocalServer = orig })
	ev := hookFixture(t, "permission-request-multi", testSessionID, "/x")

	dialLocalServer = func(string, int) (net.Conn, error) { return nil, errors.New("no socket") }
	tc.in = bufio.NewReader(strings.NewReader(string(ev)))
	start := time.Now()
	if err := tc.cmdClaudeHook(nil); err != nil || tc.stdout.Len() != 0 || time.Since(start) > 300*time.Millisecond {
		t.Fatalf("no server = %v %q %v", err, tc.stdout.String(), time.Since(start))
	}

	answer := `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow","updatedInput":{}}}}`
	for _, tt := range []struct{ body, want string }{
		{answer, answer + "\n"},
		{`{}`, ""},
		{`{"hookSpecificOutput":{"hookEventName":"PreToolUse","decision":{"behavior":"allow"}}}`, ""},
		{`{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"deny"}}}`, ""},
	} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/mux/claude-hook" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(tt.body))
		})}
		go srv.Serve(ln)
		dialLocalServer = func(string, int) (net.Conn, error) { return net.Dial("tcp", ln.Addr().String()) }
		tc.stdout.Reset()
		tc.in = bufio.NewReader(strings.NewReader(string(ev)))
		if err := tc.cmdClaudeHook(nil); err != nil || tc.stdout.String() != tt.want {
			t.Errorf("%s: %v %q", tt.body, err, tc.stdout.String())
		}
		srv.Close()
	}
	if err := tc.cmdClaudeHook([]string{"x"}); err == nil {
		t.Errorf("an argument was taken")
	}
}

// End to end: `termote claude-hook` relays a recorded three-question request
// to the server's real handlers over a connection marked as the local
// socket's, the form card is answered, and the hook prints the decision.
func TestClaudeHookEndToEnd(t *testing.T) {
	e := newClaudeHookEnv(t)
	srv := httptest.NewUnstartedServer(e.mux)
	srv.Config.ConnContext = func(ctx context.Context, _ net.Conn) context.Context {
		return context.WithValue(ctx, localSocketKey{}, true)
	}
	srv.Start()
	t.Cleanup(srv.Close)
	orig := dialLocalServer
	t.Cleanup(func() { dialLocalServer = orig })
	dialLocalServer = func(string, int) (net.Conn, error) { return net.Dial("tcp", srv.Listener.Addr().String()) }

	tc := newTestCLI(t, runtime.GOOS)
	tc.in = bufio.NewReader(strings.NewReader(string(e.event(t, "permission-request-three"))))
	done := make(chan error, 1)
	go func() { done <- tc.cmdClaudeHook(nil) }()
	p := e.heldPrompt(t)
	choice := map[string]any{"answer": map[string]any{"q0": []string{"Red"}, "q1": "Grid", "q2": "Bob"}}
	if code, body := e.answer(t, p.PromptID, choice); code != http.StatusNoContent {
		t.Fatalf("answer = %d %v", code, body)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the hook did not end")
	}
	out := tc.stdout.String()
	if !claudeHookDecisionOK([]byte(out)) || !strings.HasSuffix(out, "\n") ||
		!strings.Contains(out, `"answers":{"Which colors?":"Red","Which layout?":"Grid","Who are you?":"Bob"}`) {
		t.Fatalf("hook printed %q", out)
	}
}

// Turning the hook on needs a Claude Code known to run its exec form.
func TestClaudeHookCheckClaude(t *testing.T) {
	s := newClaudeHookInstaller(t.TempDir(), "/x/termote", "release")
	for v, ok := range map[string]bool{"": false, "2.1.329": false, "2.1.330": true, "2.1.339": true, "2.2.0": true, "3.0.0": true} {
		s.claudeVersion = func() string { return v }
		if got := s.checkClaude() == nil; got != ok {
			t.Errorf("%q: ok = %v", v, got)
		}
	}
	for out, want := range map[string]string{"2.1.339 (Claude Code)\n": "2.1.339", "  2.1.330\n": "2.1.330", "claude 2.1.330": "", "": ""} {
		got := ""
		if m := claudeVersionRe.FindStringSubmatch(out); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%q = %q, want %q", out, got, want)
		}
	}
}

// Only the events that change are written again; the rest stay verbatim.
func TestClaudeHookHooksValueKeepsOthers(t *testing.T) {
	ms, arrays, err := eventArrays(json.RawMessage(`{"PreToolUse": [ {"hooks": [ ]} ], "Stop": []}`))
	if err != nil {
		t.Fatal(err)
	}
	arrays["PermissionRequest"] = []json.RawMessage{json.RawMessage(`{"a":1}`)}
	got := string(hooksValue(ms, arrays, []string{"PermissionRequest"}))
	if want := `{"PreToolUse":[ {"hooks": [ ]} ],"Stop":[],"PermissionRequest":[{"a":1}]}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Another program called termote with the same argument is not this
// install's hook: Termote's own entry is added beside it.
func TestClaudeHookInstallBesideAnotherTermote(t *testing.T) {
	dir := t.TempDir()
	other := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"/elsewhere/termote-old","args":["claude-hook"]}]}]}}`
	os.WriteFile(filepath.Join(dir, claudeSettingsFile), []byte(other), 0o600)
	s := newClaudeHookInstaller(filepath.Join(t.TempDir(), "claude-hook"), "/opt/termote/bin/termote", "release")
	s.managed = nil
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	var v struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	json.Unmarshal([]byte(readSettingsJSON(t, dir)), &v)
	if len(v.Hooks["Stop"]) != 2 {
		t.Errorf("Stop = %s", v.Hooks["Stop"])
	}
}

// The copy of settings.json goes with the last of Termote's changes: the
// hook's uninstall keeps it while the status line's manifest lists the dir.
func TestClaudeHookUninstallBackup(t *testing.T) {
	state := t.TempDir()
	dir := t.TempDir()
	settings := filepath.Join(dir, claudeSettingsFile)
	os.WriteFile(settings, []byte("{\"model\": \"opus\"}\n"), 0o600)
	s := newClaudeHookInstaller(filepath.Join(state, "claude-hook"), "/opt/termote/bin/termote", "release")
	s.managed = nil
	plan := filepath.Join(state, "plan-limits")
	os.MkdirAll(plan, 0o700)
	listed, _ := json.Marshal(statuslineManifest{Entries: []statuslineEntry{{Dir: dir}}})
	os.WriteFile(filepath.Join(plan, statuslineManifestFile), listed, 0o600)
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(settings + statuslineBackupSuffix); err != nil {
		t.Fatalf("no backup: %v", err)
	}
	if o, err := s.uninstall(dir); err != nil || o != claudeHookRemoved {
		t.Fatalf("uninstall = %v %v", o, err)
	}
	if _, err := os.Stat(settings + statuslineBackupSuffix); err != nil {
		t.Errorf("backup gone while the status line still lists the dir: %v", err)
	}
	os.Remove(filepath.Join(plan, statuslineManifestFile))
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	if o, err := s.uninstall(dir); err != nil || o != claudeHookRemoved {
		t.Fatalf("uninstall = %v %v", o, err)
	}
	if _, err := os.Stat(settings + statuslineBackupSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("backup kept: %v", err)
	}
}

// A tool's permission dialog on the screen is never hidden by a held
// question's card, and a question just answered through the hook is no card
// while Claude Code still draws it.
func TestClaudeHookScreenDialogs(t *testing.T) {
	e := newClaudeHookEnv(t)
	e.api.input.captures = newTTLCache[string](0) // each card reads the screen set
	got := e.hook(context.Background(), e.event(t, "permission-request-multi"))
	if p := e.heldPrompt(t); p == nil || !p.Hook {
		t.Fatalf("card = %+v", p)
	}
	screen := func(name string) {
		b, err := os.ReadFile("testdata/claude/screens/" + name)
		if err != nil {
			t.Fatal(err)
		}
		e.f.mu.Lock()
		e.f.screen = string(b)
		e.f.mu.Unlock()
	}
	screen("2.1.286-permission-bash.txt")
	if p := e.prompt(t); p == nil || p.Hook || p.Kind != "permission" {
		t.Fatalf("over a permission dialog = %+v", p)
	}
	screen("2.1.286-ask-multi.txt")
	p := e.prompt(t)
	if p == nil || !p.Hook {
		t.Fatalf("over the question = %+v", p)
	}
	if code, body := e.answer(t, p.PromptID, 2); code != http.StatusNoContent {
		t.Fatalf("tick = %d %v", code, body)
	}
	if code, body := e.answer(t, e.prompt(t).PromptID, "next"); code != http.StatusNoContent {
		t.Fatalf("next = %d %v", code, body)
	}
	if out := waitBody(t, got); !strings.Contains(out, `"Which colors?":"Blue"`) {
		t.Errorf("hook = %s", out)
	}
	if p := e.prompt(t); p != nil {
		t.Errorf("the screen's question after the hook's answer = %+v", p)
	}
}
