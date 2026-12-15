package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A blocked notification may carry the agent's question and up to three
// buttons, answered from the notification itself: Go reads the dialog
// (agent/prompt) and the session (agent/transcript?head=1) when it shows
// the notification and keeps, in memory, a record under a random token:
// the target, the pane, the session, a fingerprint of the card and the
// option each button picks. The notification carries the link and the token
// only. A click is taken only with the latest token of its pane, unused,
// within answerTTL, on the same target and with the screen unlocked; Go
// reads the dialog and the session again, both must match, and answers
// with the dialog's promptId read then and the option from the record
// (never from what the OS hands back), with "via": "notification" so the
// server applies the same rules (server/agent_input.go,
// notificationMayChoose). Every event of a pane, the end of a read of the
// feed and a change of target end its tokens. What the dialog says is never logged.

// NotificationAction is a button of a notification: answer-<n> picks the
// record's nth option.
type NotificationAction struct {
	ID    string
	Title string
}

// AnswerCategory is a fixed kind of notification with buttons, registered
// with the OS once (and again when the language changes): it holds no word
// of any question, as Wails keeps categories on disk (Linux) or in the
// registry (Windows).
type AnswerCategory struct {
	ID      string
	Actions []NotificationAction
}

const (
	categoryPermYesNo = "termote-perm-yes-no"
	categoryPermNo    = "termote-perm-no"
	categoryChoice    = "termote-choice-" // + 1, 2 or 3
	// maxButtons is the most options a notification offers; a question with
	// more has none, so the right answer is never left out.
	maxButtons = 3
	// answerBodyMax is the most characters of the dialog's body shown.
	answerBodyMax = 240
	// answerTTL is how long a notification's buttons answer.
	answerTTL = 10 * time.Minute
	// answerRecordsMax bounds the records kept; the oldest goes first.
	answerRecordsMax = 256
	// headMax bounds the read of agent/transcript?head=1: a server without
	// head=1 answers the whole transcript, read only for its session.
	headMax = 1 << 20
)

// AnswerCategories are the categories of notifications with buttons, with
// their words in lang.
func AnswerCategories(lang string) []AnswerCategory {
	cats := []AnswerCategory{
		{ID: categoryPermYesNo, Actions: []NotificationAction{
			{ID: "answer-0", Title: NativeText(lang, "notify.action.allowOnce")},
			{ID: "answer-1", Title: NativeText(lang, "notify.action.deny")},
		}},
		{ID: categoryPermNo, Actions: []NotificationAction{{ID: "answer-0", Title: NativeText(lang, "notify.action.deny")}}},
	}
	for n := 1; n <= maxButtons; n++ {
		c := AnswerCategory{ID: categoryChoice + strconv.Itoa(n)}
		for i := range n {
			c.Actions = append(c.Actions, NotificationAction{ID: "answer-" + strconv.Itoa(i), Title: strconv.Itoa(i + 1)})
		}
		cats = append(cats, c)
	}
	return cats
}

// categoryActions are the buttons of category id in lang.
func categoryActions(lang, id string) []NotificationAction {
	for _, c := range AnswerCategories(lang) {
		if c.ID == id {
			return c.Actions
		}
	}
	return nil
}

// promptCard is the part of the server's card (AgentPrompt in
// server/agent_claude_prompt.go) the rules and the fingerprint read.
type promptCard struct {
	PromptID string `json:"promptId"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Options  []struct {
		Index  int    `json:"index"`
		Label  string `json:"label"`
		Grants bool   `json:"grants"`
	} `json:"options"`
	Steps []struct {
		Label   string `json:"label"`
		Current bool   `json:"current"`
	} `json:"steps"`
	FreeText *struct {
		Index int `json:"index"`
	} `json:"freeText"`
	Fields []json.RawMessage `json:"fields"`
	Hook   bool              `json:"hook"`
	Cut    bool              `json:"cut"`
}

// transcriptHeadInfo is agent/transcript?head=1's answer (transcriptHead in
// server/agent.go); a server without head=1 answers the same fields with
// the transcript.
type transcriptHeadInfo struct {
	Agent     string `json:"agent"`
	SessionID string `json:"sessionId"`
	Cursor    string `json:"cursor"`
}

// answerPlan is what a notification of a card offers: its category, the
// option each button picks, and the lines added to its body. A plan
// without a category offers nothing.
type answerPlan struct {
	category string
	indexes  []int
	body     string
}

// yesOnceRe is cliYesRe of server/agent_input.go: the first option of a
// permission dialog that plainly allows this once. Keep the two the same
// (TestPlanAnswer shares its cases' names with the server's
// TestNotificationMayChoose).
var yesOnceRe = regexp.MustCompile(`^Yes(, (proceed|once))?( \([a-z]\))?$`)

// noLabel is noLabel of server/agent_input.go: an option that refuses.
func noLabel(label string) bool {
	return label == "No" || strings.HasPrefix(label, "No,") || strings.HasPrefix(label, "No ")
}

// oneQuestion is oneQuestion of server/agent_input.go: no tab row, or only
// the question's own tab and Submit with the question's open.
func oneQuestion(c *promptCard) bool {
	switch len(c.Steps) {
	case 0:
		return true
	case 2:
		cur := -1
		for i, s := range c.Steps {
			if s.Current {
				if cur >= 0 {
					return false
				}
				cur = i
			}
		}
		return c.Steps[1].Label == "Submit" && cur != 1
	}
	return false
}

// planAnswer is what a notification may offer for card c of agent, its
// words in lang: the rules of notificationMayChoose (server/agent_input.go),
// and also no "Allow once" when the body is cut in the notification, no
// more than maxButtons options, no choice on a cut card. Change both
// together.
func planAnswer(c *promptCard, agent, lang string) answerPlan {
	if c == nil || c.PromptID == "" || (c.Kind != "permission" && c.Kind != "select") || len(c.Fields) > 0 || !oneQuestion(c) {
		return answerPlan{}
	}
	title := notifyText(c.Title, nameMax)
	body := notifyText(c.Body, answerBodyMax)
	// The card may not hold the whole command: the server says so (cut), a
	// server without cut leaves a cut dialog's body starting with "…", and
	// OpenCode's body is clamped; or the notification shows only its start.
	cut := c.Cut || strings.HasPrefix(strings.TrimSpace(c.Body), "…") || agent == "opencode" ||
		len([]rune(strings.Join(strings.Fields(c.Body), " "))) > answerBodyMax
	free := -1
	if c.FreeText != nil {
		free = c.FreeText.Index
	}
	var lines []string
	for _, s := range []string{title, body} {
		if s != "" {
			lines = append(lines, s)
		}
	}
	switch c.Kind {
	case "permission":
		yes, no := -1, -1
		for i, o := range c.Options {
			label := strings.TrimSpace(o.Label)
			switch {
			case o.Grants || o.Index == free || label == "Chat about this":
			case noLabel(label):
				if no < 0 {
					no = o.Index
				}
			case i == 0 && yesOnceRe.MatchString(label) && !cut:
				yes = o.Index
			}
		}
		switch {
		case no < 0:
			return answerPlan{}
		case yes >= 0:
			return answerPlan{category: categoryPermYesNo, indexes: []int{yes, no}, body: strings.Join(lines, "\n")}
		}
		return answerPlan{category: categoryPermNo, indexes: []int{no}, body: strings.Join(lines, "\n")}
	default: // select
		if c.Cut {
			return answerPlan{}
		}
		var indexes []int
		for _, o := range c.Options {
			label := strings.TrimSpace(o.Label)
			if o.Grants || o.Index == free || label == "Chat about this" {
				continue
			}
			indexes = append(indexes, o.Index)
			lines = append(lines, strconv.Itoa(len(indexes))+". "+notifyText(label, nameMax))
		}
		if len(indexes) == 0 || len(indexes) > maxButtons {
			return answerPlan{}
		}
		if c.FreeText != nil {
			lines = append(lines, NativeText(lang, "notify.answer.typeInPane"))
		}
		return answerPlan{category: categoryChoice + strconv.Itoa(len(indexes)), indexes: indexes, body: strings.Join(lines, "\n")}
	}
}

// notifyText is s without control, format and invisible characters, its
// spaces and lines joined into one space, at most max characters (the last
// one "…" when cut).
func notifyText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t' || r == 0x2028 || r == 0x2029:
			return ' '
		case unsafeRune(r):
			return -1
		}
		return r
	}, s)
	runes := []rune(strings.Join(strings.Fields(s), " "))
	if len(runes) > max {
		runes = append(runes[:max-1], '…')
	}
	return string(runes)
}

// fingerprint identifies what card c asks: the same dialog read again has
// the same one; its promptId, which a new read may change, is left out.
func fingerprint(c *promptCard) string {
	type option struct {
		Index int    `json:"index"`
		Label string `json:"label"`
	}
	type step struct {
		Label   string `json:"label"`
		Current bool   `json:"current"`
	}
	v := struct {
		Kind    string   `json:"kind"`
		Title   string   `json:"title"`
		Body    string   `json:"body"`
		Cut     bool     `json:"cut"`
		Options []option `json:"options"`
		Steps   []step   `json:"steps"`
	}{Kind: c.Kind, Title: c.Title, Body: c.Body, Cut: c.Cut}
	for _, o := range c.Options {
		v.Options = append(v.Options, option{o.Index, o.Label})
	}
	for _, s := range c.Steps {
		v.Steps = append(v.Steps, step{s.Label, s.Current})
	}
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// AgentClient is how Go reaches the target's server: the Backend.
type AgentClient interface {
	GetJSONMax(ctx context.Context, path string, v any, max int64) (int, error)
	PostJSON(ctx context.Context, path string, body any) (int, string, error)
}

// answerRecord is what a notification's buttons answer, or what a done
// notification's reply is sent to (reply, notify_reply.go).
type answerRecord struct {
	target, machine, pane string
	session, fingerprint  string
	indexes               []int
	expires               time.Time
	used                  bool
	// id and link: the notification's, for the notice of a click.
	id, link string
	// reply: a done notification's; cursor is the session's, read when
	// it was shown.
	reply  bool
	cursor string
}

// Answers keeps the records of the notifications with buttons and answers
// their clicks.
type Answers struct {
	// client is the current target's server and its id; nil when there is
	// none.
	client func() (AgentClient, string)
	lang   func() string
	// Notify shows the notice of a click that was not answered.
	Notify func(Notification) error
	// Remove takes an answered notification away, where the OS can (not on
	// Windows).
	Remove func(id string)
	// Locked reports the screen locked; known is false when it cannot tell
	// (ScreenLocked).
	Locked func() (locked, known bool)
	// Buttons reports that notifications can show buttons now: the
	// categories are registered, or the Linux daemon has actions.
	Buttons func() bool
	// Held keeps a reply that was not sent until the page takes it
	// (held_reply.go); nil keeps none.
	Held *HeldReplies
	// Open brings the main window forward on link (a done notification's
	// Reply button on Linux).
	Open func(link string)

	mu      sync.Mutex
	records map[string]*answerRecord
	latest  map[string]string
	order   []string
	// retired are the reply records ended before their reply came: a reply
	// to one is not sent, but kept for its pane (retiredOrder, oldest
	// first, bounds them).
	retired      map[string]*answerRecord
	retiredOrder []string
	// gen counts each pane's events and epoch the resets, so a card read
	// while one came is not given buttons.
	gen   map[string]uint64
	epoch uint64
	busy  map[string]bool
	// clicks bounds the clicks handled at once; one more is dropped.
	clicks chan struct{}

	now          func() time.Time
	retry        time.Duration
	readBudget   time.Duration
	clickTimeout time.Duration
	replyTimeout time.Duration
	// replyField: a done notification has a reply field (macOS, Windows);
	// else a Reply button that opens the pane (Linux).
	replyField bool
	// unknownUnlocked: a lock state that cannot be read counts as unlocked
	// (Linux, whose lock screen shows no buttons).
	unknownUnlocked bool
}

// NewAnswers returns the answers of p's backend, in the page's language.
func NewAnswers(p *Proxy) *Answers {
	a := newAnswers(func() (AgentClient, string) {
		b := p.backend()
		if b == nil {
			return nil, ""
		}
		return b, b.Target.ID
	}, p.Prefs.Locale)
	return a
}

func newAnswers(client func() (AgentClient, string), lang func() string) *Answers {
	return &Answers{
		client: client, lang: lang,
		records: map[string]*answerRecord{}, latest: map[string]string{}, gen: map[string]uint64{},
		retired: map[string]*answerRecord{},
		busy:    map[string]bool{}, clicks: make(chan struct{}, 8),
		now: time.Now, retry: 400 * time.Millisecond, readBudget: 3 * time.Second,
		// More than the server's own wait for an answer
		// (12*agentConfirmWait + muxTimeout).
		clickTimeout: 35 * time.Second,
		// More than the server's longest wait for a message
		// (agentRequestMost): a queued one may wait long.
		replyTimeout:    replyTimeout,
		replyField:      runtime.GOOS != "linux",
		unknownUnlocked: runtime.GOOS == "linux",
	}
}

// paneKey names machine's pane.
func paneKey(machine, pane string) string { return machine + "/" + pane }

// Reset ends every token: the feed was read again (events may be lost) or
// the target changed.
func (a *Answers) Reset() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range a.order {
		a.retire(t)
	}
	a.records, a.latest, a.order = map[string]*answerRecord{}, map[string]string{}, nil
	a.epoch++
}

// retire ends token's record; a reply record is kept among the retired, so
// a reply to it is kept for its pane. a.mu is held.
func (a *Answers) retire(token string) {
	rec := a.records[token]
	delete(a.records, token)
	if rec == nil || !rec.reply {
		return
	}
	a.retiredOrder = slices.DeleteFunc(a.retiredOrder, func(t string) bool { _, ok := a.retired[t]; return !ok || t == token })
	for len(a.retiredOrder) >= answerRecordsMax {
		delete(a.retired, a.retiredOrder[0])
		a.retiredOrder = a.retiredOrder[1:]
	}
	a.retired[token] = rec
	a.retiredOrder = append(a.retiredOrder, token)
}

// Invalidate ends the token of machine's pane: an event came for it, shown
// or not.
func (a *Answers) Invalidate(machine, pane string) {
	if a == nil {
		return
	}
	key := paneKey(machine, pane)
	a.mu.Lock()
	defer a.mu.Unlock()
	if t, ok := a.latest[key]; ok {
		a.retire(t)
		delete(a.latest, key)
	}
	a.gen[key]++
}

// stamp is the state a card read starts from: issue takes the record only
// when no event and no reset came since.
func (a *Answers) stamp(key string) [2]uint64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return [2]uint64{a.epoch, a.gen[key]}
}

// issue keeps rec under a new token, the latest of its pane, unless the
// pane changed since st; "" then.
func (a *Answers) issue(rec *answerRecord, st [2]uint64) string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return ""
	}
	token := hex.EncodeToString(raw[:])
	key := paneKey(rec.machine, rec.pane)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.epoch != st[0] || a.gen[key] != st[1] {
		return ""
	}
	if old, ok := a.latest[key]; ok {
		a.retire(old)
	}
	a.order = slices.DeleteFunc(a.order, func(t string) bool { _, ok := a.records[t]; return !ok })
	for len(a.order) >= answerRecordsMax {
		a.retire(a.order[0])
		a.order = a.order[1:]
	}
	a.records[token] = rec
	a.latest[key] = token
	a.order = append(a.order, token)
	return token
}

// panePath is the API path of what of machine's pane.
func panePath(machine, pane, what string) string {
	return muxBase(machine) + "/panes/" + url.PathEscape(pane) + "/agent/" + what
}

// readCard reads the dialog of machine's pane, trying again while there is
// none (a blocked event comes from the agent's state; the dialog may not be
// drawn yet), tries times at most.
func (a *Answers) readCard(ctx context.Context, c AgentClient, machine, pane string, tries int) *promptCard {
	for i := range tries {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(a.retry):
			}
		}
		var res struct {
			Prompt *promptCard `json:"prompt"`
		}
		code, err := c.GetJSONMax(ctx, panePath(machine, pane, "prompt"), &res, 1<<20)
		if err != nil || code != http.StatusOK {
			return nil
		}
		if res.Prompt != nil {
			return res.Prompt
		}
	}
	return nil
}

// readHead reads the agent and session of machine's pane.
func readHead(ctx context.Context, c AgentClient, machine, pane string) (transcriptHeadInfo, bool) {
	var h transcriptHeadInfo
	code, err := c.GetJSONMax(ctx, panePath(machine, pane, "transcript")+"?head=1", &h, headMax)
	return h, err == nil && code == http.StatusOK && h.SessionID != ""
}

// Attach gives n, the blocked notification of machine's pane on target,
// the dialog's question and its buttons, when the dialog has some a
// notification may offer; else n as it was.
func (a *Answers) Attach(ctx context.Context, c AgentClient, target, machine, pane string, n Notification) Notification {
	if a == nil || c == nil || (a.Buttons != nil && !a.Buttons()) {
		return n
	}
	key := paneKey(machine, pane)
	st := a.stamp(key)
	ctx, cancel := context.WithTimeout(ctx, a.readBudget)
	defer cancel()
	card := a.readCard(ctx, c, machine, pane, 3)
	if card == nil || card.PromptID == "" {
		return n
	}
	head, ok := readHead(ctx, c, machine, pane)
	if !ok {
		return n
	}
	lang := a.lang()
	plan := planAnswer(card, head.Agent, lang)
	if plan.category == "" {
		return n
	}
	token := a.issue(&answerRecord{target: target, machine: machine, pane: pane, session: head.SessionID,
		fingerprint: fingerprint(card), indexes: plan.indexes, expires: a.now().Add(answerTTL), id: n.ID, link: n.Link}, st)
	if token == "" {
		return n
	}
	if n.Body != "" {
		n.Body += "\n"
	}
	n.Body += plan.body
	n.Category, n.Token, n.Actions = plan.category, token, categoryActions(lang, plan.category)
	return n
}

// Click takes a click on button action of the notification with token. It
// returns at once: the OS calls it on its own thread (the main one on
// macOS, the toast's COM thread on Windows), and the answer is read and
// sent on another goroutine. A click while clicks are being handled is
// dropped.
func (a *Answers) Click(token, action string) {
	if a == nil {
		return
	}
	n, ok := strings.CutPrefix(action, "answer-")
	button, err := strconv.Atoi(n)
	if !ok || err != nil || button < 0 || button >= maxButtons {
		return
	}
	select {
	case a.clicks <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-a.clicks }()
		ctx, cancel := context.WithTimeout(context.Background(), a.clickTimeout)
		defer cancel()
		a.answer(ctx, token, button)
	}()
}

// answerOutcome is what a click came to: "" answered, else the key of its
// notice (notify.answer.<outcome>), or "busy" (dropped without a word).
func (a *Answers) answer(ctx context.Context, token string, button int) string {
	out, rec := a.answerWith(ctx, token, button)
	log.Printf("notify answer: %s", logOutcome(out))
	switch {
	case out == "" && rec != nil:
		if a.Remove != nil {
			a.Remove(rec.id)
		}
	case out != "" && out != "busy" && a.Notify != nil:
		lang := a.lang()
		text := texts[lang]
		if text == nil {
			text = texts["en"]
		}
		note := Notification{ID: "termote-answer", Title: text["blocked"], Body: NativeText(lang, "notify.answer."+out), Link: "/"}
		if rec != nil {
			note.ID, note.Link = rec.id, rec.link
		}
		if err := a.Notify(note); err != nil {
			log.Printf("notify answer: notice not shown")
		}
	}
	return out
}

// logOutcome is what the log says of an outcome: never the question, the
// option, the token or the promptId.
func logOutcome(out string) string {
	if out == "" {
		return "answered"
	}
	return out
}

// answerWith answers the click; the outcome and the record it was for (nil
// when the token names none).
func (a *Answers) answerWith(ctx context.Context, token string, button int) (string, *answerRecord) {
	a.mu.Lock()
	rec := a.records[token]
	var copied answerRecord
	if rec != nil {
		copied = *rec
	}
	a.mu.Unlock()
	if rec == nil {
		return "stale", nil
	}
	if locked, known := a.locked(); locked || (!known && !a.unknownUnlocked) {
		return "locked", &copied
	}
	c, target := a.client()
	key := paneKey(copied.machine, copied.pane)
	a.mu.Lock()
	switch {
	case a.records[token] != rec || rec.used || a.latest[key] != token || !a.now().Before(rec.expires) ||
		c == nil || target != rec.target || rec.reply || button >= len(rec.indexes):
		a.mu.Unlock()
		return "stale", &copied
	case a.busy[key]:
		a.mu.Unlock()
		return "busy", &copied
	}
	rec.used = true
	a.busy[key] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.busy, key)
		a.mu.Unlock()
	}()
	card := a.readCard(ctx, c, copied.machine, copied.pane, 1)
	head, ok := readHead(ctx, c, copied.machine, copied.pane)
	if card == nil || card.PromptID == "" || !ok || head.SessionID != copied.session || fingerprint(card) != copied.fingerprint {
		return "changed", &copied
	}
	status, code, err := c.PostJSON(ctx, panePath(copied.machine, copied.pane, "answer"),
		map[string]any{"promptId": card.PromptID, "choice": copied.indexes[button], "via": "notification"})
	switch {
	case err != nil:
		return "failed", &copied
	case status == http.StatusNoContent || status == http.StatusOK:
		return "", &copied
	case code == "prompt_changed" || code == "prompt_expired" || code == "target_changed" || code == "session_changed":
		return "changed", &copied
	case code == "view_only":
		return "viewOnly", &copied
	case code == "answer_always_refused" || code == "answer_not_allowed":
		return "refused", &copied
	case code == "answer_not_confirmed":
		return "notConfirmed", &copied
	}
	return "failed", &copied
}

// locked is a.Locked, unknown when unset.
func (a *Answers) locked() (bool, bool) {
	if a.Locked == nil {
		return false, false
	}
	return a.Locked()
}
