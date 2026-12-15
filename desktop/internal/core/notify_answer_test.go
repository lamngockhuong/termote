package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// cardOf reads a card as agent/prompt answers it.
func cardOf(t *testing.T, js string) *promptCard {
	t.Helper()
	var c promptCard
	if err := json.Unmarshal([]byte(js), &c); err != nil {
		t.Fatal(err)
	}
	return &c
}

const (
	permCard     = `{"promptId":"p1","kind":"permission","title":"Bash command","body":"touch scratch-one.txt","options":[{"index":1,"label":"Yes"},{"index":2,"label":"Yes, and don't ask again"},{"index":3,"label":"No, and tell Claude what to do differently"}]}`
	choiceCard   = `{"promptId":"p1","kind":"select","title":"Pick a color","options":[{"index":1,"label":"Red"},{"index":2,"label":"Chat about this"}],"freeText":{"index":3}}`
	opencodeCard = `{"promptId":"p1","kind":"permission","title":"Run a shell command","body":"ls","options":[{"index":1,"label":"Allow once"},{"index":2,"label":"Allow always"},{"index":3,"label":"Reject"}]}`
)

// The cases named as in the server's TestNotificationMayChoose
// (server/agent_input_notification_test.go) keep its outcome: an option the
// server refuses is never a button. The app also offers no "Allow once" on
// a body cut in the notification or for OpenCode, and no button for a
// question with more than three options.
func TestPlanAnswer(t *testing.T) {
	long := strings.Repeat("x", answerBodyMax+1)
	withSteps := func(js, steps string) string { return strings.Replace(js, `"kind"`, `"steps":`+steps+`,"kind"`, 1) }
	for _, tt := range []struct {
		name, card, agent string
		category          string
		indexes           []int
	}{
		{"yes once", permCard, "claude", categoryPermYesNo, []int{1, 3}},
		{"codex", permCard, "codex", categoryPermYesNo, []int{1, 3}},
		{"cut yes", strings.Replace(permCard, `"kind"`, `"cut":true,"kind"`, 1), "claude", categoryPermNo, []int{3}},
		{"body starts cut", strings.Replace(permCard, `touch`, `…touch`, 1), "claude", categoryPermNo, []int{3}},
		{"body cut in the notification", strings.Replace(permCard, `touch scratch-one.txt`, long, 1), "claude", categoryPermNo, []int{3}},
		{"opencode once", strings.Replace(permCard, `Yes"`, `Yes, once"`, 1), "opencode", categoryPermNo, []int{3}},
		{"opencode reject only", opencodeCard, "opencode", "", nil},
		{"yes not first", `{"promptId":"p1","kind":"permission","options":[{"index":1,"label":"No"},{"index":2,"label":"Yes"}]}`, "claude", categoryPermNo, []int{1}},
		{"two noes", `{"promptId":"p1","kind":"permission","options":[{"index":1,"label":"No, wait"},{"index":2,"label":"No"}]}`, "claude", categoryPermNo, []int{1}},
		{"always only", `{"promptId":"p1","kind":"permission","options":[{"index":1,"label":"Yes, and don't ask again"}]}`, "claude", "", nil},
		{"view only", strings.Replace(permCard, `"promptId":"p1",`, ``, 1), "claude", "", nil},
		{"choice", choiceCard, "claude", categoryChoice + "1", []int{1}},
		{"held for the hook", strings.Replace(choiceCard, `"kind"`, `"hook":true,"kind"`, 1), "claude", categoryChoice + "1", []int{1}},
		{"three", `{"promptId":"p1","kind":"select","options":[{"index":1,"label":"A"},{"index":2,"label":"B"},{"index":3,"label":"C"},{"index":4,"label":"Chat about this"}]}`, "claude", categoryChoice + "3", []int{1, 2, 3}},
		{"four", `{"promptId":"p1","kind":"select","options":[{"index":1,"label":"A"},{"index":2,"label":"B"},{"index":3,"label":"C"},{"index":4,"label":"D"}]}`, "claude", "", nil},
		{"only chat about this", `{"promptId":"p1","kind":"select","options":[{"index":1,"label":"Chat about this"}]}`, "claude", "", nil},
		{"cut choice", strings.Replace(choiceCard, `"kind"`, `"cut":true,"kind"`, 1), "claude", "", nil},
		{"one tab and submit", withSteps(choiceCard, `[{"label":"Color"},{"label":"Submit"}]`), "claude", categoryChoice + "1", []int{1}},
		{"question tab open", withSteps(choiceCard, `[{"label":"Color","current":true},{"label":"Submit"}]`), "claude", categoryChoice + "1", []int{1}},
		{"submit tab open", withSteps(choiceCard, `[{"label":"Color"},{"label":"Submit","current":true}]`), "claude", "", nil},
		{"two tabs open", withSteps(choiceCard, `[{"label":"Color","current":true},{"label":"Submit","current":true}]`), "claude", "", nil},
		{"wizard", withSteps(choiceCard, `[{"label":"Color"},{"label":"Size"},{"label":"Submit"}]`), "claude", "", nil},
		{"one tab", withSteps(choiceCard, `[{"label":"Color"}]`), "claude", "", nil},
		{"trust", `{"promptId":"p1","kind":"trust","options":[{"index":1,"label":"Yes, I trust this folder","grants":true}]}`, "claude", "", nil},
		{"grants", `{"promptId":"p1","kind":"select","options":[{"index":1,"label":"Trust","grants":true}]}`, "claude", "", nil},
		{"form", `{"promptId":"p1","kind":"form","fields":[{"key":"a"}]}`, "opencode", "", nil},
		{"fields", `{"promptId":"p1","kind":"select","fields":[{"key":"a"}],"options":[{"index":1,"label":"Red"}]}`, "claude", "", nil},
		{"multiselect", strings.Replace(choiceCard, `"select"`, `"multiselect"`, 1), "claude", "", nil},
		{"unsupported", `{"promptId":"p1","kind":"unsupported"}`, "claude", "", nil},
	} {
		got := planAnswer(cardOf(t, tt.card), tt.agent, "en")
		if got.category != tt.category || !slices.Equal(got.indexes, tt.indexes) {
			t.Errorf("%s: %q %v, want %q %v", tt.name, got.category, got.indexes, tt.category, tt.indexes)
		}
		if got.category != "" && len(categoryActions("en", got.category)) != len(got.indexes) {
			t.Errorf("%s: buttons and options differ", tt.name)
		}
	}
	if planAnswer(nil, "claude", "en").category != "" {
		t.Fatal("no card")
	}
	// What the body says: the title and the command, the choices by number,
	// the line for the free-text option.
	if got := planAnswer(cardOf(t, permCard), "claude", "en").body; got != "Bash command\ntouch scratch-one.txt" {
		t.Errorf("permission body %q", got)
	}
	if got := planAnswer(cardOf(t, choiceCard), "claude", "vi").body; got != "Pick a color\n1. Red\nMở pane để gõ câu trả lời khác" {
		t.Errorf("choice body %q", got)
	}
	if got := planAnswer(cardOf(t, strings.Replace(permCard, `touch scratch-one.txt`, long, 1)), "claude", "en").body; !strings.HasSuffix(got, "x…") ||
		len([]rune(got)) != len([]rune("Bash command\n"))+answerBodyMax {
		t.Errorf("cut body %q", got)
	}
}

func TestNotifyText(t *testing.T) {
	if got := notifyText(" a\n\tb c​\x07  d ", 64); got != "a b c d" {
		t.Fatalf("%q", got)
	}
	if got := notifyText("abcdef", 4); got != "abc…" {
		t.Fatalf("%q", got)
	}
}

func TestAnswerCategories(t *testing.T) {
	for _, lang := range []string{"en", "vi"} {
		cats := AnswerCategories(lang)
		if len(cats) != 5 || cats[0].ID != categoryPermYesNo || cats[4].ID != "termote-choice-3" || len(cats[4].Actions) != 3 {
			t.Fatalf("%s: %+v", lang, cats)
		}
		for _, c := range cats {
			for i, a := range c.Actions {
				if a.ID != "answer-"+string(rune('0'+i)) || a.Title == "" {
					t.Errorf("%s %s: %+v", lang, c.ID, a)
				}
			}
		}
	}
	if AnswerCategories("vi")[0].Actions[0].Title != "Cho phép lần này" || categoryActions("en", "nope") != nil {
		t.Fatal("words")
	}
}

func TestFingerprint(t *testing.T) {
	a := cardOf(t, permCard)
	b := cardOf(t, strings.Replace(permCard, `"p1"`, `"p2"`, 1))
	if fingerprint(a) != fingerprint(b) {
		t.Fatal("the promptId changed the fingerprint")
	}
	for _, other := range []string{
		strings.Replace(permCard, "touch", "rm", 1),
		strings.Replace(permCard, `"Yes"`, `"Yes, once"`, 1),
		strings.Replace(permCard, `"index":3`, `"index":4`, 1),
		strings.Replace(permCard, `"kind"`, `"cut":true,"kind"`, 1),
		strings.Replace(permCard, "Bash command", "Edit file", 1),
		strings.Replace(permCard, `"kind"`, `"steps":[{"label":"A","current":true}],"kind"`, 1),
	} {
		if fingerprint(cardOf(t, other)) == fingerprint(a) {
			t.Errorf("same fingerprint for %s", other)
		}
	}
}

// fakeAgent is a target's server for the answers: the card and the
// session it answers, and the answers it was sent.
type fakeAgent struct {
	mu         sync.Mutex
	card       string // agent/prompt's "prompt", "null" for none
	cards      []string
	agent      string
	session    string
	status     int
	code       string
	posts      []map[string]any
	paths      []string
	reads      int
	hangPost   chan struct{}
	hangPrompt chan struct{}
	failGet    bool
	// cursor is the session's; replies answer the posts in turn before
	// status and code do.
	cursor  string
	replies []fakeReply
}

// fakeReply is a post's answer.
type fakeReply struct {
	status int
	code   string
}

func newFakeAgent() *fakeAgent {
	return &fakeAgent{card: permCard, agent: "claude", session: "s1", cursor: "c", status: http.StatusNoContent}
}

func (f *fakeAgent) GetJSONMax(ctx context.Context, path string, v any, max int64) (int, error) {
	f.mu.Lock()
	f.paths = append(f.paths, path)
	hang, fail := f.hangPrompt, f.failGet
	var body string
	switch {
	case strings.HasSuffix(path, "/agent/prompt"):
		f.reads++
		card := f.card
		if len(f.cards) > 0 {
			card, f.cards = f.cards[0], f.cards[1:]
		}
		body = `{"prompt":` + card + `}`
	case strings.HasSuffix(path, "/agent/transcript?head=1"):
		hang = nil
		body = `{"agent":"` + f.agent + `","sessionId":"` + f.session + `","cursor":"` + f.cursor + `"}`
	default:
		f.mu.Unlock()
		return http.StatusNotFound, nil
	}
	f.mu.Unlock()
	if fail {
		return 0, errors.New("unreachable")
	}
	if hang != nil {
		select {
		case <-hang:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	if int64(len(body)) > max {
		return http.StatusOK, errors.New("too long")
	}
	return http.StatusOK, json.Unmarshal([]byte(body), v)
}

func (f *fakeAgent) PostJSON(ctx context.Context, path string, body any) (int, string, error) {
	f.mu.Lock()
	b, _ := json.Marshal(body)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	f.posts = append(f.posts, m)
	f.paths = append(f.paths, path)
	hang := f.hangPost
	status, code := f.status, f.code
	if len(f.replies) > 0 {
		status, code, f.replies = f.replies[0].status, f.replies[0].code, f.replies[1:]
	}
	f.mu.Unlock()
	if hang != nil {
		select {
		case <-hang:
		case <-ctx.Done():
			return 0, "", ctx.Err()
		}
	}
	if status == 0 {
		return 0, "", errors.New("link down")
	}
	return status, code, nil
}

func (f *fakeAgent) set(fn func(*fakeAgent)) {
	f.mu.Lock()
	fn(f)
	f.mu.Unlock()
}

func (f *fakeAgent) sent() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.posts)
}

// testAnswers are answers through f on target "t1", unlocked, with the
// notices they show.
func testAnswers(f *fakeAgent) (*Answers, *[]Notification, *[]string) {
	var mu sync.Mutex
	notices, removed := &[]Notification{}, &[]string{}
	target := "t1"
	a := newAnswers(func() (AgentClient, string) {
		mu.Lock()
		defer mu.Unlock()
		return f, target
	}, func() string { return "en" })
	a.retry, a.unknownUnlocked = time.Millisecond, false
	a.Locked = func() (bool, bool) { return false, true }
	a.Notify = func(n Notification) error { mu.Lock(); *notices = append(*notices, n); mu.Unlock(); return nil }
	a.Remove = func(id string) { mu.Lock(); *removed = append(*removed, id); mu.Unlock() }
	return a, notices, removed
}

// attach gives the blocked notification of pane %1 its buttons.
func attach(t *testing.T, a *Answers, f *fakeAgent) Notification {
	t.Helper()
	return a.Attach(context.Background(), f, "t1", "", "%1", Notification{ID: "%1", Title: "Agent needs you", Body: "Claude Code · proj", Link: "/#/s/a/b/c"})
}

func TestAnswersAttach(t *testing.T) {
	f := newFakeAgent()
	a, _, _ := testAnswers(f)
	n := attach(t, a, f)
	if n.Category != categoryPermYesNo || len(n.Token) != 32 || len(n.Actions) != 2 || n.Actions[1].Title != "Deny" ||
		n.Body != "Claude Code · proj\nBash command\ntouch scratch-one.txt" {
		t.Fatalf("%+v", n)
	}
	rec := a.records[n.Token]
	if rec == nil || rec.session != "s1" || !slices.Equal(rec.indexes, []int{1, 3}) || a.latest["/%1"] != n.Token || rec.target != "t1" {
		t.Fatalf("record %+v", rec)
	}
	if !slices.Contains(f.paths, "/api/mux/panes/%251/agent/prompt") || !slices.Contains(f.paths, "/api/mux/panes/%251/agent/transcript?head=1") {
		t.Fatalf("paths %v", f.paths)
	}
	// A machine's pane goes through its route.
	f.paths = nil
	if n := a.Attach(context.Background(), f, "t1", "0123456789abcdef", "%2", Notification{}); n.Category == "" ||
		f.paths[0] != "/api/machines/0123456789abcdef/mux/panes/%252/agent/prompt" {
		t.Fatalf("machine %+v %v", n, f.paths)
	}
	// No card yet: three reads, then the notification as it was.
	f.set(func(f *fakeAgent) { f.card, f.reads = "null", 0 })
	if n := attach(t, a, f); n.Category != "" || n.Token != "" || n.Body != "Claude Code · proj" || f.reads != 3 {
		t.Fatalf("no card %+v reads %d", n, f.reads)
	}
	// Drawn at the second read.
	f.set(func(f *fakeAgent) { f.cards = []string{"null", permCard} })
	if n := attach(t, a, f); n.Category == "" {
		t.Fatal("second read")
	}
	// No session, no buttons; a server that cannot be read neither.
	f.set(func(f *fakeAgent) { f.card, f.session = permCard, "" })
	if n := attach(t, a, f); n.Category != "" {
		t.Fatal("no session")
	}
	f.set(func(f *fakeAgent) { f.session, f.failGet = "s1", true })
	if n := attach(t, a, f); n.Category != "" {
		t.Fatal("unreachable")
	}
	f.set(func(f *fakeAgent) { f.failGet = false })
	// No buttons shown: nothing read.
	a.Buttons = func() bool { return false }
	f.paths = nil
	if n := attach(t, a, f); n.Category != "" || len(f.paths) != 0 {
		t.Fatal("buttons off")
	}
	a.Buttons = nil
	// The reads take at most readBudget, the server hanging.
	f.set(func(f *fakeAgent) { f.hangPrompt = make(chan struct{}) })
	a.readBudget = 50 * time.Millisecond
	start := time.Now()
	if n := attach(t, a, f); n.Category != "" || time.Since(start) > 2*time.Second {
		t.Fatal("hung read")
	}
	// Nil answers, no client.
	var none *Answers
	if n := none.Attach(context.Background(), f, "", "", "%1", Notification{ID: "x"}); n.ID != "x" {
		t.Fatal("nil answers")
	}
	none.Reset()
	none.Invalidate("", "%1")
	none.Click("x", "answer-0")
	if n := a.Attach(context.Background(), nil, "", "", "%1", Notification{ID: "x"}); n.Category != "" {
		t.Fatal("nil client")
	}
}

func TestAnswersStore(t *testing.T) {
	f := newFakeAgent()
	a, _, _ := testAnswers(f)
	first := attach(t, a, f).Token
	second := attach(t, a, f).Token
	if first == second || a.records[first] != nil || a.latest["/%1"] != second {
		t.Fatal("a new notification ends the old token")
	}
	// An event of the pane ends its token, shown or not; another pane's
	// does not.
	a.Invalidate("", "%9")
	if a.records[second] == nil {
		t.Fatal("other pane")
	}
	a.Invalidate("", "%1")
	if a.records[second] != nil || a.latest["/%1"] != "" {
		t.Fatal("invalidate")
	}
	// A card read while an event came gets no buttons.
	st := a.stamp("/%1")
	a.Invalidate("", "%1")
	if a.issue(&answerRecord{pane: "%1"}, st) != "" {
		t.Fatal("issued after an event")
	}
	st = a.stamp("/%1")
	a.Reset()
	if a.issue(&answerRecord{pane: "%1"}, st) != "" {
		t.Fatal("issued after a reset")
	}
	// At most answerRecordsMax records, the oldest going first.
	var tokens []string
	for i := range answerRecordsMax + 2 {
		key := string(rune('A' + i%26))
		tok := a.issue(&answerRecord{pane: key + strings.Repeat("x", i/26)}, a.stamp("/"+key+strings.Repeat("x", i/26)))
		tokens = append(tokens, tok)
	}
	if len(a.records) != answerRecordsMax || a.records[tokens[0]] != nil || a.records[tokens[len(tokens)-1]] == nil {
		t.Fatalf("%d records", len(a.records))
	}
	a.Reset()
	if len(a.records) != 0 || len(a.latest) != 0 {
		t.Fatal("reset")
	}
}

// clickNow answers a click on button of token and waits for it.
func clickNow(a *Answers, token string, button int) string {
	return a.answer(context.Background(), token, button)
}

func TestAnswersClick(t *testing.T) {
	f := newFakeAgent()
	a, notices, removed := testAnswers(f)
	n := attach(t, a, f)
	// Deny: the option of the record, the promptId read again, via
	// notification; the notification goes away.
	f.set(func(f *fakeAgent) { f.card = strings.Replace(permCard, `"p1"`, `"p2"`, 1) })
	if out := clickNow(a, n.Token, 1); out != "" {
		t.Fatalf("deny: %q", out)
	}
	sent := f.sent()
	if len(sent) != 1 || sent[0]["promptId"] != "p2" || sent[0]["choice"] != float64(3) || sent[0]["via"] != "notification" ||
		f.paths[len(f.paths)-1] != "/api/mux/panes/%251/agent/answer" || len(*removed) != 1 || (*removed)[0] != "%1" || len(*notices) != 0 {
		t.Fatalf("sent %v removed %v notices %v", sent, *removed, *notices)
	}
	// Used once.
	if out := clickNow(a, n.Token, 1); out != "stale" {
		t.Fatalf("used: %q", out)
	}
	notice := (*notices)[0]
	if notice.ID != "%1" || notice.Link != "/#/s/a/b/c" || notice.Body != "This notification is out of date; open the pane to answer" || notice.Category != "" {
		t.Fatalf("notice %+v", notice)
	}
	// Unknown token: a notice of its own, to the app's start.
	if out := clickNow(a, "nope", 0); out != "stale" || (*notices)[1].ID != "termote-answer" || (*notices)[1].Link != "/" {
		t.Fatalf("unknown: %q %+v", out, *notices)
	}
	f.set(func(f *fakeAgent) { f.posts = nil })
	for _, tt := range []struct {
		name string
		prep func(f *fakeAgent, a *Answers)
		want string
		sent bool
	}{
		{"changed card", func(f *fakeAgent, _ *Answers) { f.card = strings.Replace(permCard, "touch", "rm", 1) }, "changed", false},
		{"no card", func(f *fakeAgent, _ *Answers) { f.card = "null" }, "changed", false},
		{"view only card", func(f *fakeAgent, _ *Answers) { f.card = strings.Replace(permCard, `"promptId":"p1",`, ``, 1) }, "changed", false},
		{"other session", func(f *fakeAgent, _ *Answers) { f.session = "s2" }, "changed", false},
		{"other target", func(f *fakeAgent, a *Answers) { a.client = func() (AgentClient, string) { return f, "t2" } }, "stale", false},
		{"no target", func(_ *fakeAgent, a *Answers) { a.client = func() (AgentClient, string) { return nil, "" } }, "stale", false},
		{"expired", func(_ *fakeAgent, a *Answers) { a.now = func() time.Time { return time.Now().Add(answerTTL) } }, "stale", false},
		{"locked", func(_ *fakeAgent, a *Answers) { a.Locked = func() (bool, bool) { return true, true } }, "locked", false},
		{"lock unknown", func(_ *fakeAgent, a *Answers) { a.Locked = func() (bool, bool) { return false, false } }, "locked", false},
		{"no lock reader", func(_ *fakeAgent, a *Answers) { a.Locked = nil }, "locked", false},
		{"prompt changed", func(f *fakeAgent, _ *Answers) { f.status, f.code = 409, "prompt_changed" }, "changed", true},
		{"prompt expired", func(f *fakeAgent, _ *Answers) { f.status, f.code = 409, "prompt_expired" }, "changed", true},
		{"target changed", func(f *fakeAgent, _ *Answers) { f.status, f.code = 409, "target_changed" }, "changed", true},
		{"session changed", func(f *fakeAgent, _ *Answers) { f.status, f.code = 409, "session_changed" }, "changed", true},
		{"view only", func(f *fakeAgent, _ *Answers) { f.status, f.code = 403, "view_only" }, "viewOnly", true},
		{"always refused", func(f *fakeAgent, _ *Answers) { f.status, f.code = 403, "answer_always_refused" }, "refused", true},
		{"not allowed", func(f *fakeAgent, _ *Answers) { f.status, f.code = 403, "answer_not_allowed" }, "refused", true},
		{"not confirmed", func(f *fakeAgent, _ *Answers) { f.status, f.code = 502, "answer_not_confirmed" }, "notConfirmed", true},
		{"other error", func(f *fakeAgent, _ *Answers) { f.status, f.code = 500, "" }, "failed", true},
		{"link down", func(f *fakeAgent, _ *Answers) { f.status = 0 }, "failed", true},
	} {
		f := newFakeAgent()
		a, notices, removed := testAnswers(f)
		n := attach(t, a, f)
		f.mu.Lock()
		tt.prep(f, a)
		f.mu.Unlock()
		out := clickNow(a, n.Token, 0)
		if out != tt.want || (len(f.sent()) == 1) != tt.sent || len(*removed) != 0 {
			t.Errorf("%s: %q sent %v removed %v, want %q", tt.name, out, f.sent(), *removed, tt.want)
			continue
		}
		if len(*notices) != 1 || (*notices)[0].Body != NativeText("en", "notify.answer."+tt.want) || (*notices)[0].ID != "%1" {
			t.Errorf("%s: notices %+v", tt.name, *notices)
		}
	}
	// A button the notification does not have.
	f2 := newFakeAgent()
	a2, _, _ := testAnswers(f2)
	f2.set(func(f *fakeAgent) { f.card = strings.Replace(permCard, `"Yes"`, `"Yes, and don't ask again"`, 1) })
	if out := clickNow(a2, attach(t, a2, f2).Token, 1); out != "stale" || len(f2.sent()) != 0 {
		t.Fatalf("no second button: %q", out)
	}
	// Not the latest token of its pane.
	old := attach(t, a2, f2).Token
	attach(t, a2, f2)
	if out := clickNow(a2, old, 0); out != "stale" {
		t.Fatalf("old token: %q", out)
	}
	// Linux: a lock state that cannot be read counts as unlocked.
	a2.unknownUnlocked = true
	a2.Locked = func() (bool, bool) { return false, false }
	f2.set(func(f *fakeAgent) { f.card = permCard })
	if out := clickNow(a2, attach(t, a2, f2).Token, 0); out != "" {
		t.Fatalf("linux unknown lock: %q", out)
	}
}

// Click returns at once, the server hanging on the answer; a second click
// on the pane while the first runs is dropped without a word.
func TestAnswersClickReturnsAtOnce(t *testing.T) {
	f := newFakeAgent()
	a, notices, _ := testAnswers(f)
	hang := make(chan struct{})
	f.set(func(f *fakeAgent) { f.hangPost = hang })
	n := attach(t, a, f)
	start := time.Now()
	a.Click(n.Token, "answer-0")
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("Click took %v", d)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(f.sent()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no answer sent")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// The same pane, a newer token, while the first answer runs.
	second := attach(t, a, f).Token
	if out := clickNow(a, second, 0); out != "busy" || len(*notices) != 0 {
		t.Fatalf("second click: %q %v", out, *notices)
	}
	close(hang)
	// Not a button, a bad number: nothing at all.
	for _, action := range []string{"default", "answer-3", "answer--1", "answer-x", "reply"} {
		a.Click(second, action)
	}
	// Too many clicks at once: dropped.
	for range cap(a.clicks) {
		a.clicks <- struct{}{}
	}
	a.Click(second, "answer-0")
	time.Sleep(20 * time.Millisecond)
	if len(f.sent()) != 1 {
		t.Fatalf("sent %v", f.sent())
	}
}

// The log names the outcome only: never the dialog, the option, the token
// or the promptId.
func TestAnswersLogNoContent(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(discard{}) })
	f := newFakeAgent()
	a, _, _ := testAnswers(f)
	n := attach(t, a, f)
	clickNow(a, n.Token, 0)
	clickNow(a, n.Token, 0)
	m := attach(t, a, f)
	f.set(func(f *fakeAgent) { f.status, f.code = 403, "answer_always_refused" })
	clickNow(a, m.Token, 1)
	out := buf.String()
	if !strings.Contains(out, "notify answer: answered") || !strings.Contains(out, "notify answer: stale") || !strings.Contains(out, "notify answer: refused") {
		t.Fatalf("log %q", out)
	}
	for _, leak := range []string{"touch", "Bash", "scratch", "Yes", "No,", "p1", n.Token, m.Token, "s1"} {
		if strings.Contains(out, leak) {
			t.Errorf("log holds %q: %q", leak, out)
		}
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
