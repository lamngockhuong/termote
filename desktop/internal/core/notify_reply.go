package core

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// A done notification has a reply field on macOS and Windows, and a Reply
// button that opens the pane's Chat on Linux (whose notifications have no
// reply field). When Go shows it, it reads the session of the pane
// (agent/transcript?head=1: the agent, its session and a cursor into it)
// and keeps, in the same store as the answers' (notify_answer.go), a record
// under a random token: the target, the pane, the session and the cursor.
// The notification carries the link and the token only. A reply is cleaned
// as the server cleans a message (cleanText), and sent only with the latest
// token of its pane, unused, within replyTTL, on the same target, with the
// screen unlocked, never when it starts with "!": to agent/message, with
// the cursor read then and "via": "notification", so the server sends it to
// that session alone, never over a draft (server/agent_input.go). A reply
// that is not sent is kept in memory for its pane (HeldReplies) and handed
// to the page when that pane's Chat opens. What the reply says is never
// logged.

const (
	categoryReply     = "termote-reply"
	categoryReplyOpen = "termote-reply-open"
	// ReplyActionText is the reply field's action (Wails' TEXT_REPLY), and
	// ReplyActionOpen the Reply button's.
	ReplyActionText = "TEXT_REPLY"
	ReplyActionOpen = "reply-open"
	// replyTTL is how long a done notification's reply is sent.
	replyTTL = 30 * time.Minute
	// replyMaxText is agentMaxText of server/agent_input.go, in bytes.
	replyMaxText = 16 * 1024
	// replyTimeout is more than the server's longest wait for a message
	// (agentRequestMost: 7m30s), which a queued one may take.
	replyTimeout = 7*time.Minute + 45*time.Second
	// ChatLinkSuffix opens a pane's link in its Chat view (ValidLink takes
	// it after a pane's link).
	ChatLinkSuffix = "?view=chat"
)

// ReplyCategory is the done notification's category with a reply field
// (macOS, Windows), its words in one language.
type ReplyCategory struct {
	ID          string
	Placeholder string
	Button      string
}

// ReplyCategoryIn is the reply field's category in lang.
func ReplyCategoryIn(lang string) ReplyCategory {
	return ReplyCategory{ID: categoryReply, Placeholder: NativeText(lang, "notify.reply.placeholder"), Button: NativeText(lang, "notify.reply.send")}
}

// replyAgents are the agents that take a message (agentTakesInput of
// server/agent_input.go).
var replyAgents = map[string]bool{"claude": true, "codex": true, "opencode": true}

// AttachReply gives n, the done notification of machine's pane on target,
// its reply field (or its Reply button), when the pane's agent takes a
// message and its session can be read; else n as it was.
func (a *Answers) AttachReply(ctx context.Context, c AgentClient, target, machine, pane string, n Notification) Notification {
	if a == nil || c == nil || (a.Buttons != nil && !a.Buttons()) {
		return n
	}
	st := a.stamp(paneKey(machine, pane))
	ctx, cancel := context.WithTimeout(ctx, a.readBudget)
	defer cancel()
	head, ok := readHead(ctx, c, machine, pane)
	if !ok || head.Cursor == "" || !replyAgents[head.Agent] {
		return n
	}
	token := a.issue(&answerRecord{reply: true, target: target, machine: machine, pane: pane, session: head.SessionID,
		cursor: head.Cursor, expires: a.now().Add(replyTTL), id: n.ID, link: n.Link}, st)
	if token == "" {
		return n
	}
	n.Token = token
	if a.replyField {
		n.Category = categoryReply
	} else {
		n.Category = categoryReplyOpen
		n.Actions = []NotificationAction{{ID: ReplyActionOpen, Title: NativeText(a.lang(), "notify.reply.open")}}
	}
	return n
}

// cleanReply is the reply as the server would send it (cleanText of
// server/agent_input.go: CRLF and CR as LF, no control character but
// newline and tab), without the spaces and the format and invisible
// characters before its first character: one of those must not hide a "!"
// from the check.
func cleanReply(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, s)
	return strings.TrimLeftFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unsafeRune(r) || unicode.Is(unicode.Cf, r)
	})
}

// Reply takes the text typed in the reply field of the notification with
// token. It returns at once: the OS calls it on its own thread, and the
// reply is sent on another goroutine. A reply while too many are being
// sent is kept for its pane, not sent.
func (a *Answers) Reply(token, text string) {
	if a == nil {
		return
	}
	select {
	case a.clicks <- struct{}{}:
	default:
		a.mu.Lock()
		rec := a.lookup(token)
		a.mu.Unlock()
		if rec != nil {
			a.hold(rec, cleanReply(text))
		}
		return
	}
	go func() {
		defer func() { <-a.clicks }()
		ctx, cancel := context.WithTimeout(context.Background(), a.replyTimeout)
		defer cancel()
		a.reply(ctx, token, text)
	}()
}

// ReplyOpen takes a click on the Reply button of the notification with
// token (Linux): the pane opens in its Chat, its composer focused, with the
// latest token of the pane on the same target; else the notification's link
// as a click on it would.
func (a *Answers) ReplyOpen(token string) {
	if a == nil || a.Open == nil {
		return
	}
	_, target := a.client()
	a.mu.Lock()
	rec := a.lookup(token)
	var link string
	switch {
	case rec == nil:
		link = "/"
	case rec.reply && a.records[token] == rec && a.latest[paneKey(rec.machine, rec.pane)] == token &&
		a.now().Before(rec.expires) && target == rec.target:
		link = rec.link + ChatLinkSuffix
	default:
		link = rec.link
	}
	a.mu.Unlock()
	a.Open(link)
}

// lookup is token's record, current or retired; nil when it names none.
// a.mu is held.
func (a *Answers) lookup(token string) *answerRecord {
	if rec := a.records[token]; rec != nil {
		return rec
	}
	return a.retired[token]
}

// hold keeps text for rec's pane.
func (a *Answers) hold(rec *answerRecord, text string) {
	if a.Held != nil && strings.TrimSpace(text) != "" {
		a.Held.Hold(rec.target, rec.machine, rec.pane, text)
	}
}

// replyNotices are the notices of the outcomes of a reply; an outcome
// without one ("", "empty") shows none.
var replyNotices = map[string]string{
	"tooLong":        "notify.reply.tooLong",
	"locked":         "notify.reply.locked",
	"stale":          "notify.reply.stale",
	"lost":           "notify.reply.lost",
	"shell":          "notify.reply.shell",
	"busy":           "notify.reply.notReady",
	"sessionChanged": "notify.reply.sessionChanged",
	"draft":          "notify.reply.draft",
	"notReady":       "notify.reply.notReady",
	"viewOnly":       "notify.answer.viewOnly",
	"failed":         "notify.reply.failed",
}

// reply sends the reply and tells what came of it: "" sent, "empty" (no
// text) nothing, else the outcome, whose reply is kept for its pane (but
// for "lost", whose pane is not known, and "viewOnly", which this device
// cannot send).
func (a *Answers) reply(ctx context.Context, token, text string) string {
	out, rec, clean := a.replyWith(ctx, token, text)
	log.Printf("notify reply: %s", replyLogOutcome(out))
	if rec != nil && out != "" && out != "empty" && out != "viewOnly" {
		a.hold(rec, clean)
	}
	switch {
	case out == "" && rec != nil:
		if a.Remove != nil {
			a.Remove(rec.id)
		}
	case replyNotices[out] != "" && a.Notify != nil:
		lang := a.lang()
		text := texts[lang]
		if text == nil {
			text = texts["en"]
		}
		note := Notification{ID: "termote-reply", Title: text["done"], Body: NativeText(lang, replyNotices[out]), Link: "/"}
		if rec != nil {
			// Its link opens the pane's Chat, where the page puts the
			// kept reply in the composer.
			note.ID, note.Link = rec.id, rec.link+ChatLinkSuffix
		}
		if err := a.Notify(note); err != nil {
			log.Printf("notify reply: notice not shown")
		}
	}
	return out
}

// replyLogOutcome is what the log says of a reply's outcome: never its
// text, the token or the cursor.
func replyLogOutcome(out string) string {
	if out == "" {
		return "sent"
	}
	return out
}

// replyWith sends the reply; the outcome, the record it was for (a copy;
// nil when the token names none) and the reply cleaned.
func (a *Answers) replyWith(ctx context.Context, token, text string) (string, *answerRecord, string) {
	clean := cleanReply(text)
	if strings.TrimSpace(clean) == "" {
		return "empty", nil, ""
	}
	a.mu.Lock()
	rec := a.lookup(token)
	var copied answerRecord
	if rec != nil {
		copied = *rec
	}
	a.mu.Unlock()
	if rec == nil || !rec.reply {
		return "lost", nil, clean
	}
	if len(clean) > replyMaxText {
		return "tooLong", &copied, clean
	}
	if locked, known := a.locked(); locked || (!known && !a.unknownUnlocked) {
		return "locked", &copied, clean
	}
	c, target := a.client()
	key := paneKey(copied.machine, copied.pane)
	a.mu.Lock()
	switch {
	case a.records[token] != rec || rec.used || a.latest[key] != token || !a.now().Before(rec.expires) ||
		c == nil || target != rec.target:
		a.mu.Unlock()
		return "stale", &copied, clean
	case a.busy[key]:
		a.mu.Unlock()
		return "busy", &copied, clean
	}
	rec.used = true
	a.busy[key] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.busy, key)
		a.mu.Unlock()
	}()
	// shellEscape of server/agent_input.go: the agent would run the rest
	// as a shell command.
	if strings.HasPrefix(clean, "!") {
		return "shell", &copied, clean
	}
	send := func(cursor string) (int, string, error) {
		// Text alone: never replaceDraft, an image or starting.
		return c.PostJSON(ctx, panePath(copied.machine, copied.pane, "message"),
			map[string]any{"text": clean, "cursor": cursor, "via": "notification"})
	}
	status, code, err := send(copied.cursor)
	if err == nil && code == "session_changed" {
		// A server that restarted cannot check the cursor it gave: the same
		// session read again gets the message once more, another does not.
		head, ok := readHead(ctx, c, copied.machine, copied.pane)
		if !ok || head.SessionID != copied.session || head.Cursor == "" {
			return "sessionChanged", &copied, clean
		}
		status, code, err = send(head.Cursor)
	}
	switch {
	case err != nil:
		return "failed", &copied, clean
	case status == http.StatusNoContent || status == http.StatusAccepted:
		return "", &copied, clean
	case code == "session_changed" || code == "target_changed":
		return "sessionChanged", &copied, clean
	case code == "input_has_draft":
		return "draft", &copied, clean
	case code == "input_not_ready" || code == "input_busy":
		return "notReady", &copied, clean
	case code == "view_only":
		return "viewOnly", &copied, clean
	case code == "text_too_long":
		return "tooLong", &copied, clean
	case code == "shell_refused":
		return "shell", &copied, clean
	}
	return "failed", &copied, clean
}
