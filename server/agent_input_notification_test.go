package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// notificationDialog is a blocked agent showing screen, with the card's id.
func notificationDialog(t *testing.T, screen string) (*fakeWriter, *http.ServeMux, map[string]any) {
	t.Helper()
	f := newFakeWriter()
	f.session.Status = "blocked"
	f.screen = screen
	answering(f)
	mux := agentMux(f)
	p := getPrompt(t, mux, "0")
	if p == nil || p["promptId"] == nil {
		t.Fatalf("card = %v", p)
	}
	return f, mux, p
}

func answerVia(t *testing.T, mux http.Handler, id string, choice any) (int, map[string]any) {
	t.Helper()
	return postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": choice, "via": "notification"})
}

// A permission dialog answered from a notification: allow once or refuse,
// never an option that allows more, cancel or typed text. Each refusal
// keeps the id, so the same card still answers.
func TestNotificationAnswerPermission(t *testing.T) {
	shortConfirm(t)
	dialog := fixtureScreen(t, "2.1.286-permission-bash")
	for _, ok := range []int{1, 3} {
		f, mux, p := notificationDialog(t, dialog)
		id := p["promptId"].(string)
		for _, refused := range []struct {
			choice any
			code   string
		}{
			{2, "answer_always_refused"},
			{"cancel", "answer_not_allowed"},
			{map[string]any{"text": "go on"}, "answer_not_allowed"},
			{map[string]any{"step": 1}, "answer_not_allowed"},
		} {
			if code, body := answerVia(t, mux, id, refused.choice); code != http.StatusForbidden || body["code"] != refused.code {
				t.Errorf("%v = %d %v, want 403 %s", refused.choice, code, body, refused.code)
			}
		}
		if code, body := answerVia(t, mux, id, 7); code != http.StatusBadRequest || body["code"] != "invalid_choice" {
			t.Errorf("no such option = %d %v", code, body)
		}
		if len(f.keys) != 0 {
			t.Fatalf("refusals sent %v", f.keys)
		}
		if code, body := answerVia(t, mux, id, ok); code != http.StatusNoContent || len(f.keys) != 1 || f.keys[0][0] != strconv.Itoa(ok) {
			t.Errorf("option %d = %d %v keys %v", ok, code, body, f.keys)
		}
	}
}

// The audit line of an answer from a notification names the option by its
// number only: no title, command or label. The CLI's dialog_answer line
// (which names them) is not written for it.
func TestNotificationAnswerAudit(t *testing.T) {
	shortConfirm(t)
	logs := captureLog(t)
	_, mux, p := notificationDialog(t, fixtureScreen(t, "2.1.286-permission-bash"))
	if code, body := answerVia(t, mux, p["promptId"].(string), 1); code != http.StatusNoContent {
		t.Fatalf("answer = %d %v", code, body)
	}
	out := logs.String()
	if !strings.Contains(out, `audit: notification_answer pane="0" agent="claude" kind="permission" option="1" confirmed="true"`) ||
		!strings.Contains(out, `origin="notification"`) {
		t.Errorf("audit = %q", out)
	}
	for _, leak := range []string{"dialog_answer", "touch scratch-one.txt", p["title"].(string), `"Yes"`} {
		if strings.Contains(out, leak) {
			t.Errorf("log holds %q: %q", leak, out)
		}
	}
}

// Only "via": "notification" or none; never with a delegated answer.
func TestNotificationAnswerBadRequests(t *testing.T) {
	shortConfirm(t)
	f, mux, p := notificationDialog(t, fixtureScreen(t, "2.1.286-permission-bash"))
	id := p["promptId"].(string)
	if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 1, "via": "desktop"}); code != http.StatusBadRequest || body["code"] != "invalid_request" {
		t.Errorf("unknown via = %d %v", code, body)
	}
	if code, body := postFromSocket(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "delegated": true, "via": "notification"}); code != http.StatusBadRequest || body["code"] != "invalid_request" {
		t.Errorf("delegated = %d %v", code, body)
	}
	if len(f.keys) != 0 {
		t.Fatalf("keys %v", f.keys)
	}
	// Without via, the PWA still picks any option.
	if code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": id, "choice": 2}); code != http.StatusNoContent {
		t.Errorf("PWA always = %d %v", code, body)
	}
}

// A one-question choice: an option by its number, never "Chat about this"
// or the free-text option.
func TestNotificationAnswerQuestion(t *testing.T) {
	shortConfirm(t)
	f, mux, p := notificationDialog(t, fixtureScreen(t, "2.1.286-ask-single"))
	id := p["promptId"].(string)
	for _, c := range []any{5, 4, map[string]any{"text": "Teal"}, "cancel"} {
		if code, body := answerVia(t, mux, id, c); code != http.StatusForbidden || body["code"] != "answer_not_allowed" {
			t.Errorf("%v = %d %v", c, code, body)
		}
	}
	if code, body := answerVia(t, mux, id, 2); code != http.StatusNoContent || len(f.keys) != 1 || f.keys[0][0] != "2" {
		t.Errorf("option 2 = %d %v keys %v", code, body, f.keys)
	}
}

// Dialogs a notification never answers: a folder's trust, a wizard, a
// multiSelect question.
func TestNotificationAnswerRefusedDialogs(t *testing.T) {
	shortConfirm(t)
	for _, name := range []string{"2.1.332-trust-folder", "2.1.339-ask-wizard", "2.1.339-ask-multi-single"} {
		t.Run(name, func(t *testing.T) {
			f, mux, p := notificationDialog(t, fixtureScreen(t, name))
			if code, body := answerVia(t, mux, p["promptId"].(string), 1); code != http.StatusForbidden || body["code"] != "answer_not_allowed" || len(f.keys) != 0 {
				t.Errorf("%s = %d %v keys %v", p["kind"], code, body, f.keys)
			}
		})
	}
}

// A dialog taller than the pane: the card is cut, so a notification only
// refuses it.
func TestNotificationAnswerCutDialog(t *testing.T) {
	shortConfirm(t)
	f, mux, p := notificationDialog(t, cutWriteScreen(38))
	if p["cut"] != true {
		t.Fatalf("card = %v", p)
	}
	id := p["promptId"].(string)
	if code, body := answerVia(t, mux, id, 1); code != http.StatusForbidden || body["code"] != "answer_not_allowed" || len(f.keys) != 0 {
		t.Errorf("Yes = %d %v keys %v", code, body, f.keys)
	}
	if code, body := answerVia(t, mux, id, 2); code != http.StatusNoContent || len(f.keys) != 1 || f.keys[0][0] != "2" {
		t.Errorf("No = %d %v keys %v", code, body, f.keys)
	}
}

// A question held for Claude Code's hook: an option by its number, checked
// before the hook's own reading of the choice, so a refusal keeps the id.
func TestNotificationAnswerHeldQuestion(t *testing.T) {
	e := newClaudeHookEnv(t)
	var v map[string]any
	if err := json.Unmarshal(e.event(t, "permission-request-multi"), &v); err != nil {
		t.Fatal(err)
	}
	q := v["tool_input"].(map[string]any)["questions"].([]any)[0].(map[string]any)
	q["multiSelect"] = false
	event, _ := json.Marshal(v)
	got := e.hook(context.Background(), event)
	p := e.heldPrompt(t)
	if p == nil || p.Kind != "select" || !p.Hook || p.PromptID == "" {
		t.Fatalf("card = %+v", p)
	}
	for _, c := range []any{map[string]any{"text": "Teal"}, p.FreeText.Index, "cancel"} {
		if code, body := answerVia(t, e.mux, p.PromptID, c); code != http.StatusForbidden || body["code"] != "answer_not_allowed" {
			t.Errorf("%v = %d %v", c, code, body)
		}
	}
	if code, body := answerVia(t, e.mux, p.PromptID, 2); code != http.StatusNoContent {
		t.Fatalf("option 2 = %d %v", code, body)
	}
	if out := waitBody(t, got); !strings.Contains(out, `"Which colors?":"Blue"`) {
		t.Errorf("hook = %s", out)
	}
}

func TestNotificationMayChoose(t *testing.T) {
	perm := AgentPrompt{Kind: "permission", Options: []PromptOption{{Index: 1, Label: "Yes"}, {Index: 2, Label: "Yes, and don't ask again"}, {Index: 3, Label: "No, and tell Claude what to do differently"}}}
	opencode := opencodePermissionCard(opencodePending{ID: "p", Action: "bash", Resources: []string{"ls"}})
	clamped := opencodePermissionCard(opencodePending{ID: "p", Action: "bash", Resources: []string{strings.Repeat("x", opencodeMaxCardText+1)}})
	choice := AgentPrompt{Kind: "select", Options: []PromptOption{{Index: 1, Label: "Red"}, {Index: 2, Label: "Chat about this"}}, FreeText: &PromptFreeText{Index: 3}}
	withSteps := func(p AgentPrompt, labels ...string) AgentPrompt {
		for _, l := range labels {
			p.Steps = append(p.Steps, PromptStep{Label: l})
		}
		return p
	}
	cut := perm
	cut.Cut = true
	for _, tt := range []struct {
		name   string
		p      AgentPrompt
		choice string
		want   *agentFailure
	}{
		{"yes once", perm, "1", nil},
		{"always", perm, "2", errAnswerAlwaysRefused},
		{"no", perm, "3", nil},
		{"cancel", perm, `"cancel"`, errAnswerNotAllowed},
		{"not an option", perm, "9", nil},
		{"cut yes", cut, "1", errAnswerNotAllowed},
		{"cut no", cut, "3", nil},
		{"opencode once", opencode, "1", nil},
		{"opencode always", opencode, "2", errAnswerAlwaysRefused},
		{"opencode clamped once", clamped, "1", errAnswerNotAllowed},
		{"opencode clamped no", clamped, "3", nil},
		{"choice", choice, "1", nil},
		{"chat about this", choice, "2", errAnswerNotAllowed},
		{"free text", choice, "3", errAnswerNotAllowed},
		{"one tab and submit", withSteps(choice, "Color", "Submit"), "1", nil},
		{"wizard", withSteps(choice, "Color", "Size", "Submit"), "1", errAnswerNotAllowed},
		{"one tab", withSteps(choice, "Color"), "1", errAnswerNotAllowed},
		{"submit tab open", AgentPrompt{Kind: "select", Options: choice.Options, Steps: []PromptStep{{Label: "Color", Answered: true}, {Label: "Submit", Current: true}}}, "1", errAnswerNotAllowed},
		{"question tab open", AgentPrompt{Kind: "select", Options: choice.Options, Steps: []PromptStep{{Label: "Color", Current: true}, {Label: "Submit"}}}, "1", nil},
		{"trust", AgentPrompt{Kind: "trust", Options: []PromptOption{{Index: 1, Label: "Yes, I trust this folder", Grants: true}}}, "1", errAnswerNotAllowed},
		{"grants", AgentPrompt{Kind: "select", Options: []PromptOption{{Index: 1, Label: "Trust", Grants: true}}}, "1", errAnswerTrustRefused},
		{"form", AgentPrompt{Kind: "form", Fields: []PromptField{{Key: "a"}}}, `{"answer":{}}`, errAnswerNotAllowed},
		{"fields", AgentPrompt{Kind: "select", Fields: []PromptField{{Key: "a"}}, Options: choice.Options}, "1", errAnswerNotAllowed},
		{"multiselect", AgentPrompt{Kind: "multiselect", Options: choice.Options}, "1", errAnswerNotAllowed},
		{"unsupported", AgentPrompt{Kind: "unsupported"}, "1", errAnswerNotAllowed},
	} {
		if got := notificationMayChoose(tt.p, json.RawMessage(tt.choice)); got != error(tt.want) && !(tt.want == nil && got == nil) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	if opencode.Cut || !clamped.Cut {
		t.Errorf("opencode cut = %v, clamped cut = %v", opencode.Cut, clamped.Cut)
	}
	if optionIndex(json.RawMessage("3")) != 3 || optionIndex(json.RawMessage(`"cancel"`)) != 0 {
		t.Error("optionIndex")
	}
}

// A reply from a notification: text alone, to the session its cursor
// names; never over a draft, never a shell escape, never with images.
func TestNotificationMessage(t *testing.T) {
	shortConfirm(t)
	cur := cursorFor(testSessionID)
	post := func(f *fakeWriter, body map[string]any) (int, map[string]any) {
		if _, ok := body["via"]; !ok {
			body["via"] = "notification"
		}
		return postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", body)
	}
	for _, tt := range []struct {
		name string
		body map[string]any
		code int
		err  string
	}{
		{"shell escape", map[string]any{"text": "  !rm -rf build", "cursor": cur}, http.StatusForbidden, "shell_refused"},
		{"shell escape after control characters", map[string]any{"text": "\x1b!id", "cursor": cur}, http.StatusForbidden, "shell_refused"},
		{"replace draft", map[string]any{"text": "go", "cursor": cur, "replaceDraft": true}, http.StatusBadRequest, "invalid_request"},
		{"starting", map[string]any{"text": "go", "starting": true}, http.StatusBadRequest, "invalid_request"},
		{"images", map[string]any{"text": "go", "cursor": cur, "images": []string{"x"}}, http.StatusBadRequest, "invalid_request"},
		{"image positions", map[string]any{"text": "go", "cursor": cur, "at": []int{0}}, http.StatusBadRequest, "invalid_request"},
		{"unknown via", map[string]any{"text": "go", "cursor": cur, "via": "x"}, http.StatusBadRequest, "invalid_request"},
	} {
		f := newFakeWriter()
		code, body := post(f, tt.body)
		if code != tt.code || body["code"] != tt.err || len(f.pasted) != 0 || len(f.keys) != 0 {
			t.Errorf("%s = %d %v pasted %v keys %v", tt.name, code, body, f.pasted, f.keys)
		}
	}

	f := newFakeWriter()
	f.screen = boxScreen("half typed")
	if code, body := post(f, map[string]any{"text": "go", "cursor": cur}); code != http.StatusConflict || body["code"] != "input_has_draft" || len(f.pasted) != 0 {
		t.Errorf("draft = %d %v", code, body)
	}
	// A draft that reads as the reply is still the user's: refused, never
	// submitted, as it would be for an earlier paste of the PWA's.
	f = newFakeWriter()
	f.screen = boxScreen("go")
	if code, body := post(f, map[string]any{"text": "go", "cursor": cur}); code != http.StatusConflict || body["code"] != "input_has_draft" || len(f.pasted) != 0 || len(f.keys) != 0 {
		t.Errorf("draft with the same text = %d %v pasted %v keys %v", code, body, f.pasted, f.keys)
	}
	f = newFakeWriter()
	f.screen = boxScreen("go")
	if code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]any{"text": "go", "cursor": cur}); code != http.StatusNoContent || len(f.pasted) != 0 || len(f.keys) != 1 {
		t.Errorf("PWA resend = %d %v pasted %v keys %v", code, body, f.pasted, f.keys)
	}
	f = newFakeWriter()
	if code, body := post(f, map[string]any{"text": "go", "cursor": cursorFor("another")}); code != http.StatusConflict || body["code"] != "session_changed" {
		t.Errorf("another session = %d %v", code, body)
	}

	logs := captureLog(t)
	f = newFakeWriter()
	if code, body := post(f, map[string]any{"text": "run the tests!", "cursor": cur}); code != http.StatusNoContent || len(f.pasted) != 1 {
		t.Fatalf("reply = %d %v pasted %v", code, body, f.pasted)
	}
	out := logs.String()
	if !strings.Contains(out, `audit: notification_message pane="0" chars="14" sent="true" queued="false"`) || !strings.Contains(out, `origin="notification"`) {
		t.Errorf("audit = %q", out)
	}
	if strings.Contains(out, "run the tests") || strings.Contains(out, "sha256") {
		t.Errorf("log holds the text: %q", out)
	}
}

// head=1 gives the session and a cursor to reply with, no entry; that
// cursor sends a message, and a read with it starts at the tail.
func TestTranscriptHead(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, testSessionID, lines(0, 2))
	loc := &fakeLocator{s: AgentSession{Agent: "claude", ID: testSessionID, ClaudeDir: dir, Status: "idle"}, found: true}
	mux := http.NewServeMux()
	registerMuxRoutes(mux, loc, newStreamTokenStore(), nil, nil)
	code, body := getJSON(t, mux, "/api/mux/panes/1/agent/transcript?head=1")
	if code != http.StatusOK || body["agent"] != "claude" || body["sessionId"] != testSessionID || body["cursor"] == "" {
		t.Fatalf("head = %d %v", code, body)
	}
	for _, k := range []string{"entries", "status", "reset", "before"} {
		if _, ok := body[k]; ok {
			t.Errorf("head has %q: %v", k, body)
		}
	}
	c, ok := decodeCursor(body["cursor"].(string))
	if !ok || c.Session != testSessionID {
		t.Errorf("cursor = %+v %v", c, ok)
	}
	time.Sleep(agentCacheTTL)
	code, full := getJSON(t, mux, "/api/mux/panes/1/agent/transcript?cursor="+url.QueryEscape(body["cursor"].(string)))
	if code != http.StatusOK || full["reset"] != true || len(full["entries"].([]any)) != 2 {
		t.Errorf("read with the head's cursor = %d %v", code, full)
	}
	// Any other value of head is the usual read.
	if code, other := getJSON(t, mux, "/api/mux/panes/1/agent/transcript?head=0"); code != http.StatusOK || other["entries"] == nil {
		t.Errorf("head=0 = %d %v", code, other)
	}

	f := newFakeWriter()
	if code, body := postJSON(t, agentMux(f), "/api/mux/panes/0/agent/message", map[string]any{"text": "go", "cursor": body["cursor"], "via": "notification"}); code != http.StatusNoContent {
		t.Errorf("reply with the head's cursor = %d %v", code, body)
	}

	none := &fakeLocator{found: false}
	mux = http.NewServeMux()
	registerMuxRoutes(mux, none, newStreamTokenStore(), nil, nil)
	if code, _ := getJSON(t, mux, "/api/mux/panes/1/agent/transcript?head=1"); code != http.StatusNotFound {
		t.Errorf("no agent = %d", code)
	}
}
