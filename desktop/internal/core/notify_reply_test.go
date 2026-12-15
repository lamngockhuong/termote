package core

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// The cases named as the server's cleanText ones keep its outcome; the
// app also drops what comes before the first character, so nothing hides a
// "!" from the check.
func TestCleanReply(t *testing.T) {
	for _, tt := range []struct{ name, in, want string }{
		{"crlf", "a\r\nb\rc", "a\nb\nc"},
		{"control", "a\x1b[2Jb\x07\u0085c\x7f", "a[2Jbc"},
		{"newline and tab kept", "a\n\tb", "a\n\tb"},
		{"spaces before", "  \n\thello", "hello"},
		{"invisible before a bang", "\u200b\u2066 \ufeff!rm -rf x", "!rm -rf x"},
		{"format before a bang", "\u00ad\u061c!ls", "!ls"},
		{"control before a bang", "\x1b!ls", "!ls"},
		{"bang inside", "say !hi", "say !hi"},
		{"only invisible", "\u200b \u2060", ""},
	} {
		if got := cleanReply(tt.in); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// testReplies are the answers of testAnswers with a store of the replies
// kept, a reply field (macOS, Windows).
func testReplies(f *fakeAgent) (*Answers, *[]Notification, *[]string, *HeldReplies) {
	a, notices, removed := testAnswers(f)
	a.replyField = true
	a.Held = NewHeldReplies()
	return a, notices, removed, a.Held
}

// attachDone gives the done notification of pane %1 its reply field.
func attachDone(t *testing.T, a *Answers, f *fakeAgent) Notification {
	t.Helper()
	return a.AttachReply(context.Background(), f, "t1", "", "%1", Notification{ID: "%1", Title: "Agent finished", Body: "Claude Code · proj", Link: "/#/s/a/b/c"})
}

// heldText is what a keeps for pane %1 of t1.
func heldText(h *HeldReplies) string {
	text, _, _ := h.get("t1", "", "%1")
	return text
}

func TestAnswersAttachReply(t *testing.T) {
	f := newFakeAgent()
	a, _, _, _ := testReplies(f)
	n := attachDone(t, a, f)
	if n.Category != categoryReply || len(n.Token) != 32 || len(n.Actions) != 0 || n.Body != "Claude Code · proj" || n.Link != "/#/s/a/b/c" {
		t.Fatalf("%+v", n)
	}
	rec := a.records[n.Token]
	if rec == nil || !rec.reply || rec.session != "s1" || rec.cursor != "c" || rec.target != "t1" || a.latest["/%1"] != n.Token ||
		time.Until(rec.expires) < replyTTL-time.Minute {
		t.Fatalf("record %+v", rec)
	}
	if len(f.paths) != 1 || f.paths[0] != "/api/mux/panes/%251/agent/transcript?head=1" {
		t.Fatalf("paths %v", f.paths)
	}
	// Linux: a Reply button, in the page's language.
	a.replyField = false
	a.lang = func() string { return "vi" }
	if n := attachDone(t, a, f); n.Category != categoryReplyOpen || len(n.Actions) != 1 || n.Actions[0].ID != ReplyActionOpen || n.Actions[0].Title != "Trả lời" {
		t.Fatalf("linux %+v", n)
	}
	for _, tt := range []struct {
		name string
		prep func(f *fakeAgent, a *Answers)
	}{
		{"agent that takes no message", func(f *fakeAgent, _ *Answers) { f.agent = "aider" }},
		{"no cursor", func(f *fakeAgent, _ *Answers) { f.cursor = "" }},
		{"no session", func(f *fakeAgent, _ *Answers) { f.session = "" }},
		{"unreachable", func(f *fakeAgent, _ *Answers) { f.failGet = true }},
		{"no buttons", func(_ *fakeAgent, a *Answers) { a.Buttons = func() bool { return false } }},
	} {
		f := newFakeAgent()
		a, _, _, _ := testReplies(f)
		tt.prep(f, a)
		if n := attachDone(t, a, f); n.Category != "" || n.Token != "" {
			t.Errorf("%s: %+v", tt.name, n)
		}
	}
	for _, agent := range []string{"codex", "opencode"} {
		f := newFakeAgent()
		f.agent = agent
		a, _, _, _ := testReplies(f)
		if n := attachDone(t, a, f); n.Category != categoryReply {
			t.Errorf("%s: %+v", agent, n)
		}
	}
	// An event of the pane while its session was read: nothing issued.
	f2 := newFakeAgent()
	a2, _, _, _ := testReplies(f2)
	hang := make(chan struct{})
	f2.set(func(f *fakeAgent) { f.hangPrompt = hang })
	var none *Answers
	if n := none.AttachReply(context.Background(), f2, "t1", "", "%1", Notification{ID: "x"}); n.ID != "x" {
		t.Fatal("nil answers")
	}
	if n := a2.AttachReply(context.Background(), nil, "t1", "", "%1", Notification{ID: "x"}); n.Token != "" {
		t.Fatal("nil client")
	}
	st := a2.stamp("/%1")
	a2.Invalidate("", "%1")
	if a2.issue(&answerRecord{reply: true, pane: "%1"}, st) != "" {
		t.Fatal("issued after an event")
	}
	close(hang)
}

// sendReply sends text through token and waits for it.
func sendReply(a *Answers, token, text string) string {
	return a.reply(context.Background(), token, text)
}

func TestAnswersReply(t *testing.T) {
	f := newFakeAgent()
	a, notices, removed, held := testReplies(f)
	n := attachDone(t, a, f)
	f.set(func(f *fakeAgent) { f.status = http.StatusAccepted })
	if out := sendReply(a, n.Token, "\u200b hello\r\nthere\x07"); out != "" {
		t.Fatalf("sent: %q", out)
	}
	sent := f.sent()
	if len(sent) != 1 || sent[0]["text"] != "hello\nthere" || sent[0]["cursor"] != "c" || sent[0]["via"] != "notification" || len(sent[0]) != 3 ||
		f.paths[len(f.paths)-1] != "/api/mux/panes/%251/agent/message" || len(*removed) != 1 || (*removed)[0] != "%1" || len(*notices) != 0 || heldText(held) != "" {
		t.Fatalf("sent %v removed %v notices %v", sent, *removed, *notices)
	}
	// Used once: kept, and said so.
	if out := sendReply(a, n.Token, "again"); out != "stale" || heldText(held) != "again" {
		t.Fatalf("used: %q", out)
	}
	notice := (*notices)[0]
	if notice.ID != "%1" || notice.Link != "/#/s/a/b/c?view=chat" || !ValidLink(notice.Link) || notice.Title != "Agent finished" ||
		notice.Body != NativeText("en", "notify.reply.stale") || notice.Category != "" {
		t.Fatalf("notice %+v", notice)
	}
	// Nothing to send: nothing at all.
	if out := sendReply(a, n.Token, " \u200b\n"); out != "empty" || len(*notices) != 1 {
		t.Fatalf("empty: %q", out)
	}
	// A token no record names: nothing kept, the notice says so.
	if out := sendReply(a, "nope", "lost words"); out != "lost" || (*notices)[1].ID != "termote-reply" || (*notices)[1].Link != "/" ||
		(*notices)[1].Body != NativeText("en", "notify.reply.lost") {
		t.Fatalf("unknown: %q %+v", out, *notices)
	}
	// A blocked notification's token is not a reply's.
	ans := attach(t, a, f)
	if out := sendReply(a, ans.Token, "hi"); out != "lost" {
		t.Fatalf("answer token: %q", out)
	}
	for _, tt := range []struct {
		name    string
		text    string
		prep    func(f *fakeAgent, a *Answers)
		want    string
		posts   int
		notice  string
		notHeld bool
	}{
		{"too long", strings.Repeat("x", replyMaxText+1), nil, "tooLong", 0, "notify.reply.tooLong", false},
		{"shell", "\u200b  !rm -rf x", nil, "shell", 0, "notify.reply.shell", false},
		{"locked", "hi", func(_ *fakeAgent, a *Answers) { a.Locked = func() (bool, bool) { return true, true } }, "locked", 0, "notify.reply.locked", false},
		{"lock unknown", "hi", func(_ *fakeAgent, a *Answers) { a.Locked = func() (bool, bool) { return false, false } }, "locked", 0, "notify.reply.locked", false},
		{"other target", "hi", func(f *fakeAgent, a *Answers) { a.client = func() (AgentClient, string) { return f, "t2" } }, "stale", 0, "notify.reply.stale", false},
		{"no target", "hi", func(_ *fakeAgent, a *Answers) { a.client = func() (AgentClient, string) { return nil, "" } }, "stale", 0, "notify.reply.stale", false},
		{"expired", "hi", func(_ *fakeAgent, a *Answers) { a.now = func() time.Time { return time.Now().Add(replyTTL) } }, "stale", 0, "notify.reply.stale", false},
		{"event of the pane", "hi", func(_ *fakeAgent, a *Answers) { a.Invalidate("", "%1") }, "stale", 0, "notify.reply.stale", false},
		{"feed read again", "hi", func(_ *fakeAgent, a *Answers) { a.Reset() }, "stale", 0, "notify.reply.stale", false},
		{"busy", "hi", func(_ *fakeAgent, a *Answers) { a.busy["/%1"] = true }, "busy", 0, "notify.reply.notReady", false},
		{"draft", "hi", func(f *fakeAgent, _ *Answers) { f.status, f.code = 409, "input_has_draft" }, "draft", 1, "notify.reply.draft", false},
		{"not ready", "hi", func(f *fakeAgent, _ *Answers) { f.status, f.code = 409, "input_not_ready" }, "notReady", 1, "notify.reply.notReady", false},
		{"input busy", "hi", func(f *fakeAgent, _ *Answers) { f.status, f.code = 409, "input_busy" }, "notReady", 1, "notify.reply.notReady", false},
		{"target changed", "hi", func(f *fakeAgent, _ *Answers) { f.status, f.code = 409, "target_changed" }, "sessionChanged", 1, "notify.reply.sessionChanged", false},
		{"view only", "hi", func(f *fakeAgent, _ *Answers) { f.status, f.code = 403, "view_only" }, "viewOnly", 1, "notify.answer.viewOnly", true},
		{"server too long", "hi", func(f *fakeAgent, _ *Answers) { f.status, f.code = 413, "text_too_long" }, "tooLong", 1, "notify.reply.tooLong", false},
		{"server shell", "hi", func(f *fakeAgent, _ *Answers) { f.status, f.code = 403, "shell_refused" }, "shell", 1, "notify.reply.shell", false},
		{"other error", "hi", func(f *fakeAgent, _ *Answers) { f.status, f.code = 500, "" }, "failed", 1, "notify.reply.failed", false},
		{"link down", "hi", func(f *fakeAgent, _ *Answers) { f.status = 0 }, "failed", 1, "notify.reply.failed", false},
		// The server restarted: the same session takes the message
		// with a new cursor, once.
		{"restarted", "hi", func(f *fakeAgent, _ *Answers) {
			f.replies, f.cursor = []fakeReply{{409, "session_changed"}}, "c2"
		}, "", 2, "", true},
		{"restarted twice", "hi", func(f *fakeAgent, _ *Answers) {
			f.replies, f.status, f.code = []fakeReply{{409, "session_changed"}}, 409, "session_changed"
		}, "sessionChanged", 2, "notify.reply.sessionChanged", false},
		{"other session", "hi", func(f *fakeAgent, _ *Answers) {
			f.replies, f.session = []fakeReply{{409, "session_changed"}}, "s2"
		}, "sessionChanged", 1, "notify.reply.sessionChanged", false},
		{"session unreadable", "hi", func(f *fakeAgent, _ *Answers) {
			f.replies, f.failGet = []fakeReply{{409, "session_changed"}}, true
		}, "sessionChanged", 1, "notify.reply.sessionChanged", false},
	} {
		f := newFakeAgent()
		a, notices, removed, held := testReplies(f)
		n := attachDone(t, a, f)
		if tt.prep != nil {
			f.mu.Lock()
			tt.prep(f, a)
			f.mu.Unlock()
		}
		out := sendReply(a, n.Token, tt.text)
		if out != tt.want || len(f.sent()) != tt.posts {
			t.Errorf("%s: %q posts %v, want %q", tt.name, out, f.sent(), tt.want)
			continue
		}
		if tt.notice == "" {
			if len(*notices) != 0 || len(*removed) != 1 || heldText(held) != "" {
				t.Errorf("%s: notices %v removed %v held %q", tt.name, *notices, *removed, heldText(held))
			}
			continue
		}
		if len(*notices) != 1 || (*notices)[0].Body != NativeText("en", tt.notice) || (*notices)[0].Link != "/#/s/a/b/c?view=chat" || len(*removed) != 0 {
			t.Errorf("%s: notices %+v removed %v", tt.name, *notices, *removed)
		}
		if want := cleanReply(tt.text); (heldText(held) == want) == tt.notHeld {
			t.Errorf("%s: held %q", tt.name, heldText(held))
		}
	}
	// The retry sent the new cursor.
	f3 := newFakeAgent()
	a3, _, _, _ := testReplies(f3)
	n3 := attachDone(t, a3, f3)
	f3.set(func(f *fakeAgent) { f.replies, f.cursor = []fakeReply{{409, "session_changed"}}, "c2" })
	sendReply(a3, n3.Token, "hi")
	if s := f3.sent(); s[0]["cursor"] != "c" || s[1]["cursor"] != "c2" {
		t.Fatalf("cursors %v", s)
	}
	// Linux: a lock state that cannot be read counts as unlocked.
	a3.unknownUnlocked = true
	a3.Locked = func() (bool, bool) { return false, false }
	if out := sendReply(a3, attachDone(t, a3, f3).Token, "hi"); out != "" {
		t.Fatalf("linux unknown lock: %q", out)
	}
	// No store: nothing kept, still said.
	a3.Held = nil
	if out := sendReply(a3, "nope", "hi"); out != "lost" {
		t.Fatal(out)
	}
	a3.hold(&answerRecord{pane: "%1"}, "hi")
}

// Reply returns at once, the server hanging on the message; a reply while
// too many are being sent is kept, not sent.
func TestAnswersReplyReturnsAtOnce(t *testing.T) {
	f := newFakeAgent()
	a, _, _, held := testReplies(f)
	hang := make(chan struct{})
	f.set(func(f *fakeAgent) { f.hangPost = hang })
	n := attachDone(t, a, f)
	start := time.Now()
	a.Reply(n.Token, "hello")
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("Reply took %v", d)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(f.sent()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no message sent")
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(hang)
	for range cap(a.clicks) {
		a.clicks <- struct{}{}
	}
	m := attachDone(t, a, f)
	a.Reply(m.Token, "kept")
	a.Reply("nope", "nowhere")
	if heldText(held) != "kept" || len(f.sent()) != 1 {
		t.Fatalf("held %q sent %v", heldText(held), f.sent())
	}
	var none *Answers
	none.Reply("x", "y")
	none.ReplyOpen("x")
}

func TestAnswersReplyOpen(t *testing.T) {
	f := newFakeAgent()
	a, _, _, _ := testReplies(f)
	var mu sync.Mutex
	var opened []string
	a.Open = func(link string) { mu.Lock(); opened = append(opened, link); mu.Unlock() }
	n := attachDone(t, a, f)
	a.ReplyOpen(n.Token)
	// The same token twice opens twice; nothing is sent.
	a.ReplyOpen(n.Token)
	newer := attachDone(t, a, f)
	a.ReplyOpen(n.Token)
	a.ReplyOpen("nope")
	a.client = func() (AgentClient, string) { return f, "t2" }
	a.ReplyOpen(newer.Token)
	a.client = func() (AgentClient, string) { return f, "t1" }
	a.now = func() time.Time { return time.Now().Add(replyTTL) }
	a.ReplyOpen(newer.Token)
	a.now = time.Now
	a.ReplyOpen(attach(t, a, f).Token)
	want := []string{"/#/s/a/b/c?view=chat", "/#/s/a/b/c?view=chat", "/#/s/a/b/c", "/", "/#/s/a/b/c", "/#/s/a/b/c", "/#/s/a/b/c"}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(opened, " ") != strings.Join(want, " ") || len(f.sent()) != 0 {
		t.Fatalf("opened %v sent %v", opened, f.sent())
	}
	for _, l := range opened {
		if !ValidLink(l) {
			t.Errorf("%q", l)
		}
	}
	a.Open = nil
	a.ReplyOpen(newer.Token)
}

// A reply to a token ended by an event is kept for its pane; the retired
// tokens are bounded.
func TestAnswersRetired(t *testing.T) {
	f := newFakeAgent()
	a, _, _, held := testReplies(f)
	n := attachDone(t, a, f)
	attachDone(t, a, f)
	if out := sendReply(a, n.Token, "older"); out != "stale" || heldText(held) != "older" {
		t.Fatalf("%q %q", out, heldText(held))
	}
	// A blocked notification's record is not kept once ended.
	ans := attach(t, a, f)
	a.Invalidate("", "%1")
	if a.retired[ans.Token] != nil {
		t.Fatal("an answer record retired")
	}
	for i := range answerRecordsMax + 3 {
		pane := "%" + strings.Repeat("1", i+2)
		a.issue(&answerRecord{reply: true, pane: pane}, a.stamp("/"+pane))
		a.Invalidate("", pane)
	}
	if len(a.retired) != answerRecordsMax || len(a.retiredOrder) != answerRecordsMax {
		t.Fatalf("%d retired", len(a.retired))
	}
}

// The log names the outcome only: never the reply, the token or the
// cursor.
func TestAnswersReplyLogNoContent(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(discard{}) })
	f := newFakeAgent()
	a, _, _, _ := testReplies(f)
	a.Notify = func(Notification) error { return context.Canceled }
	n := attachDone(t, a, f)
	sendReply(a, n.Token, "secret words")
	sendReply(a, n.Token, "secret again")
	m := attachDone(t, a, f)
	f.set(func(f *fakeAgent) { f.status, f.code = 409, "input_has_draft" })
	sendReply(a, m.Token, "secret draft")
	out := buf.String()
	if !strings.Contains(out, "notify reply: sent") || !strings.Contains(out, "notify reply: stale") || !strings.Contains(out, "notify reply: draft") ||
		!strings.Contains(out, "notify reply: notice not shown") {
		t.Fatalf("log %q", out)
	}
	for _, leak := range []string{"secret", n.Token, m.Token, `"c"`, "s1"} {
		if strings.Contains(out, leak) {
			t.Errorf("log holds %q: %q", leak, out)
		}
	}
}

func TestReplyCategory(t *testing.T) {
	en, vi := ReplyCategoryIn("en"), ReplyCategoryIn("vi")
	if en.ID != categoryReply || en.Placeholder != "Message the agent" || en.Button != "Send" || vi.Button != "Gửi" || vi.Placeholder != "Nhắn cho agent" {
		t.Fatalf("%+v %+v", en, vi)
	}
	if !ValidLink("/#/s/a/b/c"+ChatLinkSuffix) || !ValidLink("/?machine=0123456789abcdef#/s/%241/%401/%251?view=chat") {
		t.Fatal("chat links")
	}
	for _, bad := range []string{"/#/s/a/b/c?view=files", "/#/s/a/b/c?view=chat&x=1", "/#/s/a/b?view=chat", "/?view=chat", "/#/overview?plan=1?view=chat"} {
		if ValidLink(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
	if validPaneID("") || validPaneID(strings.Repeat("a", paneIDMax+1)) || !validPaneID("%1") || !validPaneID("w1:p2") {
		t.Fatal("validPaneID")
	}
}

// A done notification gets its reply field on its worker, and a reply goes
// through the link to the server's agent/message; a draft in the agent's
// box keeps it.
func TestFeedReplyField(t *testing.T) {
	f, b := newTestFeed(t, "serve")
	a := newAnswers(func() (AgentClient, string) { return b, b.Target.ID }, func() string { return "en" })
	a.unknownUnlocked, a.replyField, a.Held = true, true, NewHeldReplies()
	removed := make(chan string, 1)
	a.Remove = func(id string) { removed <- id }
	notices := make(chan Notification, 1)
	a.Notify = func(n Notification) error { notices <- n; return nil }
	f.Answers = a
	shown := make(chan Notification, 8)
	f.notify = func(n Notification) error { shown <- n; return nil }
	f.handle(context.Background(), b, feedEvent{Kind: "done", GroupID: "$1", TabID: "@1", PaneID: "%1"})
	var n Notification
	select {
	case n = <-shown:
	case <-time.After(10 * time.Second):
		t.Fatal("no notification")
	}
	if n.Category != categoryReply || n.Token == "" || n.Title != "Agent finished" {
		t.Fatalf("%+v", n)
	}
	a.Reply(n.Token, "hello")
	select {
	case id := <-removed:
		if id != "%1" {
			t.Fatal(id)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("not sent")
	}
	n2 := a.AttachReply(context.Background(), b, b.Target.ID, "", "%1", Notification{ID: "%1", Link: "/#/s/%241/%401/%251"})
	if out := a.reply(context.Background(), n2.Token, "draft"); out != "draft" || (<-notices).Link != "/#/s/%241/%401/%251?view=chat" {
		t.Fatalf("draft: %q", out)
	}
	if text, _, _ := a.Held.get(b.Target.ID, "", "%1"); text != "draft" {
		t.Fatalf("held %q", text)
	}
	// A hidden workspace's pane gets no reply field.
	f.proxy.Prefs.mu.Lock()
	f.proxy.Prefs.hidden = map[string]bool{hiddenKey("", "proj"): true}
	f.proxy.Prefs.mu.Unlock()
	f.handle(context.Background(), b, feedEvent{Kind: "done", GroupID: "$1", TabID: "@1", PaneID: "%1"})
	select {
	case n = <-shown:
		if n.Category != "" || n.Token != "" {
			t.Fatalf("hidden: %+v", n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no notification")
	}
}
