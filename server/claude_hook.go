package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Claude Code's questions through its PermissionRequest hook. Once the user
// turns it on in the PWA (claude_hook_install.go), Claude Code runs
// `termote claude-hook` (cli_claude_hook.go) for each AskUserQuestion, and
// for its PostToolUse and Stop; the command relays the event to the native
// server over the local socket (claude_hook_routes.go). The server holds a
// PermissionRequest of exactly one Claude pane's session here until it is
// answered from a card built from its JSON (agent_claude_hook_card.go), or
// released: the hook's connection closed (Esc, a timeout), a PostToolUse of
// the same questions (answered in the terminal), a Stop of the session, the
// pane's session changed, or claudeHookMaxAge. A release answers "no
// decision": the hook prints nothing, and Claude Code's own dialog, drawn
// in the terminal all along, stays as it is.

const (
	// claudeHookBody bounds an event the hook relays (its stdin).
	claudeHookBody = 64 << 10
	// claudeHookMaxAge is how long a request is held: the hook's timeout in
	// settings.json, after which Claude Code kills it.
	claudeHookMaxAge = 24 * time.Hour
	// claudeHookPerPane bounds the requests held for one pane.
	claudeHookPerPane = 8
	// claudeHookTombstone is how long an answer seen in a PostToolUse is
	// kept, so a card answered after it gets prompt_answered_elsewhere.
	claudeHookTombstone = 30 * time.Second
	// claudeHookTextMax bounds one question's, header's, label's or
	// description's text; claudeHookPreviewMax an option's preview.
	claudeHookTextMax    = 4 << 10
	claudeHookPreviewMax = 16 << 10
)

// claudeHookEvent is what the hook relays: Claude Code's hook input, of
// which the server reads these fields only.
type claudeHookEvent struct {
	SessionID      string          `json:"session_id"`
	TranscriptPath string          `json:"transcript_path"`
	HookEventName  string          `json:"hook_event_name"`
	ToolName       string          `json:"tool_name"`
	ToolInput      json.RawMessage `json:"tool_input"`
}

type claudeQuestionOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Preview     string `json:"preview,omitempty"`
}

type claudeQuestion struct {
	Question    string                 `json:"question"`
	Header      string                 `json:"header,omitempty"`
	Options     []claudeQuestionOption `json:"options"`
	MultiSelect bool                   `json:"multiSelect,omitempty"`
}

// claudeQuestionsOf reads and checks an AskUserQuestion's tool_input: 1-4
// questions, each with its words, unique among them, and 2-4 options with
// unique labels, every text within its bound. An input that already holds
// answers, or anything else, is refused (the hook then decides nothing).
func claudeQuestionsOf(input json.RawMessage) ([]claudeQuestion, bool) {
	var in struct {
		Questions []claudeQuestion `json:"questions"`
		Answers   json.RawMessage  `json:"answers"`
	}
	if json.Unmarshal(input, &in) != nil || len(in.Answers) > 0 && string(in.Answers) != "null" {
		return nil, false
	}
	if len(in.Questions) < 1 || len(in.Questions) > 4 {
		return nil, false
	}
	text := func(s string, most int, need bool) bool {
		return (!need || strings.TrimSpace(s) != "") && len(s) <= most && utf8.ValidString(s)
	}
	seen := map[string]bool{}
	for _, q := range in.Questions {
		if !text(q.Question, claudeHookTextMax, true) || !text(q.Header, claudeHookTextMax, false) || seen[q.Question] ||
			len(q.Options) < 2 || len(q.Options) > 4 {
			return nil, false
		}
		seen[q.Question] = true
		labels := map[string]bool{}
		for _, o := range q.Options {
			if !text(o.Label, claudeHookTextMax, true) || !text(o.Description, claudeHookTextMax, false) ||
				!text(o.Preview, claudeHookPreviewMax, false) || labels[o.Label] {
				return nil, false
			}
			labels[o.Label] = true
		}
	}
	return in.Questions, true
}

// claudeQuestionsKey is the questions as canonical JSON, to match a
// PostToolUse to the request it follows.
func claudeQuestionsKey(input json.RawMessage) string {
	var in struct {
		Questions any `json:"questions"`
	}
	if json.Unmarshal(input, &in) != nil || in.Questions == nil {
		return ""
	}
	b, _ := json.Marshal(in.Questions)
	return string(b)
}

// canonicalJSON is raw re-encoded with its object keys sorted ("" when it
// is not JSON).
func canonicalJSON(raw json.RawMessage) string {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// claudeHeld is one PermissionRequest held for a pane.
type claudeHeld struct {
	id        string
	pane      string
	session   string
	input     json.RawMessage // tool_input, verbatim
	questions []claudeQuestion
	key       string // claudeQuestionsKey
	received  time.Time
	// reply gets the hook's output once: a decision, or nil for none.
	reply chan []byte
	// One multiSelect question: the options ticked, one choice at a time
	// as on the terminal.
	checked []bool
}

// state names what the card of h shows, for its promptId: a new tick is a
// new card.
func (h *claudeHeld) state() string {
	var b strings.Builder
	b.WriteString("claude-hook\x00")
	b.WriteString(h.id)
	for _, c := range h.checked {
		if c {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	return b.String()
}

// claudeTomb is an answer a PostToolUse reported for a request no longer
// held.
type claudeTomb struct {
	pane, session, key string
	answers            string // canonical JSON
	until              time.Time
}

// claudeWaiter waits for the PostToolUse of an answer the hook was given.
type claudeWaiter struct {
	session, key string
	answers      chan string
}

// claudeHookStore holds the requests of every pane.
type claudeHookStore struct {
	mu      sync.Mutex
	held    map[string][]*claudeHeld // pane → oldest first
	tombs   []claudeTomb
	waiters []*claudeWaiter
	// decided: until when a pane's question was just answered through the
	// hook, while Claude Code may still draw it.
	decided map[string]time.Time
	now     func() time.Time
}

func newClaudeHookStore() *claudeHookStore {
	return &claudeHookStore{held: map[string][]*claudeHeld{}, decided: map[string]time.Time{}, now: time.Now}
}

// justDecided reports whether pane's question was answered through the
// hook within agentAnsweredHold.
func (s *claudeHookStore) justDecided(pane string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.decided[pane]
	if ok && !s.now().Before(until) {
		delete(s.decided, pane)
		ok = false
	}
	return ok
}

var errClaudeHookFull = errors.New("too many questions held for the pane")

// add holds a request for pane.
func (s *claudeHookStore) add(pane, session string, input json.RawMessage, qs []claudeQuestion) (*claudeHeld, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.held[pane]) >= claudeHookPerPane {
		return nil, errClaudeHookFull
	}
	b := make([]byte, 16)
	rand.Read(b)
	h := &claudeHeld{id: hex.EncodeToString(b), pane: pane, session: session, input: input, questions: qs,
		key: claudeQuestionsKey(input), received: s.now(), reply: make(chan []byte, 1)}
	if len(qs) == 1 && qs[0].MultiSelect {
		h.checked = make([]bool, len(qs[0].Options))
	}
	s.held[pane] = append(s.held[pane], h)
	return h, nil
}

// removeLocked drops h and gives the hook out (nil: no decision); false
// when h was no longer held.
func (s *claudeHookStore) removeLocked(h *claudeHeld, out []byte) bool {
	list := s.held[h.pane]
	for i, x := range list {
		if x == h {
			s.held[h.pane] = append(list[:i:i], list[i+1:]...)
			if len(s.held[h.pane]) == 0 {
				delete(s.held, h.pane)
			}
			h.reply <- out
			return true
		}
	}
	return false
}

// release drops h with no decision.
func (s *claudeHookStore) release(h *claudeHeld) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(h, nil)
}

// current is the request a card of pane shows: the oldest one of session,
// held for less than claudeHookMaxAge. Requests of another session are
// released: the pane runs another one now.
func (s *claudeHookStore) current(pane, session string) *claudeHeld {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, h := range append([]*claudeHeld(nil), s.held[pane]...) {
		if h.session != session || now.Sub(h.received) >= claudeHookMaxAge {
			s.removeLocked(h, nil)
		}
	}
	if list := s.held[pane]; len(list) > 0 {
		return list[0]
	}
	return nil
}

// currentState is the state of pane's current request, "" when none is held.
func (s *claudeHookStore) currentState(pane, session string) string {
	h := s.current(pane, session)
	if h == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return h.state()
}

// byID is the request id of pane, if still held.
func (s *claudeHookStore) byID(pane, id string) *claudeHeld {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.held[pane] {
		if h.id == id {
			return h
		}
	}
	return nil
}

// update changes h's ticks under the store's lock; false when h is no
// longer held.
func (s *claudeHookStore) update(h *claudeHeld, change func(*claudeHeld)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.held[h.pane] {
		if x == h {
			change(h)
			return true
		}
	}
	return false
}

// decide gives h's hook its output and starts waiting for the PostToolUse
// that confirms it; false when h was released before.
func (s *claudeHookStore) decide(h *claudeHeld, out []byte) (*claudeWaiter, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := &claudeWaiter{session: h.session, key: h.key, answers: make(chan string, 1)}
	if !s.removeLocked(h, out) {
		return nil, false
	}
	s.decided[h.pane] = s.now().Add(agentAnsweredHold)
	s.waiters = append(s.waiters, w)
	return w, true
}

// stopWaiting forgets w.
func (s *claudeHookStore) stopWaiting(w *claudeWaiter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.waiters {
		if x == w {
			s.waiters = append(s.waiters[:i:i], s.waiters[i+1:]...)
			return
		}
	}
}

// tomb is the answer a PostToolUse reported for pane's request id after it
// was released ("" with false: none).
func (s *claudeHookStore) tomb(pane, session, key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, t := range s.tombs {
		if t.pane == pane && t.session == session && t.key == key && now.Before(t.until) {
			return t.answers, true
		}
	}
	return "", false
}

// postToolUse takes a PostToolUse of AskUserQuestion: the request of the
// same session and questions is released (answered in the terminal), its
// answers kept a while, and a waiter for them gets them.
func (s *claudeHookStore) postToolUse(session string, input json.RawMessage) {
	var in struct {
		Answers json.RawMessage `json:"answers"`
	}
	json.Unmarshal(input, &in)
	key, answers := claudeQuestionsKey(input), canonicalJSON(in.Answers)
	if key == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.tombs = slices.DeleteFunc(s.tombs, func(t claudeTomb) bool { return !now.Before(t.until) })
	for i, w := range s.waiters {
		if w.session == session && w.key == key {
			w.answers <- answers
			s.waiters = append(s.waiters[:i:i], s.waiters[i+1:]...)
			return
		}
	}
	for pane, list := range s.held {
		for _, h := range list {
			if h.session == session && h.key == key {
				s.tombs = append(s.tombs, claudeTomb{pane: pane, session: session, key: key, answers: answers,
					until: now.Add(claudeHookTombstone)})
				s.removeLocked(h, nil)
				return
			}
		}
	}
}

// stop releases every request of session (its turn ended).
func (s *claudeHookStore) stop(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, list := range s.held {
		for _, h := range append([]*claudeHeld(nil), list...) {
			if h.session == session {
				s.removeLocked(h, nil)
			}
		}
	}
}

// closeAll releases every request (the server shuts down).
func (s *claudeHookStore) closeAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, list := range s.held {
		for _, h := range append([]*claudeHeld(nil), list...) {
			s.removeLocked(h, nil)
		}
	}
}

// claudeAnswer is one question's answer: the labels picked (in option
// order) and the text typed, and the note the user added.
type claudeAnswer struct {
	picked []int
	typed  string
	note   string
}

// claudeHookTypedOK checks typed text: not blank, at most
// agentMaxFreeText bytes, no control character but a newline.
func claudeHookTypedOK(s string) error {
	switch {
	case strings.TrimSpace(s) == "":
		return fail(http.StatusBadRequest, "invalid_text", "text is empty")
	case len(s) > agentMaxFreeText:
		return errFreeTooLong
	case strings.IndexFunc(s, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) >= 0:
		return fail(http.StatusBadRequest, "invalid_text", "text has a control character")
	}
	return nil
}

// claudeHookDecision is the hook's output answering h with answers, one
// per question: Claude Code's AskUserQuestion input with answers keyed by
// each question's words, as its terminal dialog sends them (a multiSelect
// question: the labels ticked, in option order, then the typed text,
// joined by ", "), and annotations for a note or a picked option's
// preview.
func claudeHookDecision(h *claudeHeld, answers []claudeAnswer) ([]byte, error) {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(h.input, &input); err != nil {
		return nil, err
	}
	ans := map[string]string{}
	notes := map[string]map[string]string{}
	for i, q := range h.questions {
		a := answers[i]
		var parts []string
		preview := ""
		for _, n := range a.picked {
			parts = append(parts, q.Options[n].Label)
			if preview == "" {
				preview = q.Options[n].Preview
			}
		}
		if a.typed != "" {
			parts = append(parts, a.typed)
		}
		ans[q.Question] = strings.Join(parts, ", ")
		note := map[string]string{}
		if a.note != "" {
			note["notes"] = a.note
		}
		if preview != "" {
			note["preview"] = preview
		}
		if len(note) > 0 {
			notes[q.Question] = note
		}
	}
	enc := func(v any) json.RawMessage {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		e.Encode(v)
		return bytes.TrimRight(b.Bytes(), "\n")
	}
	input["answers"] = enc(ans)
	if len(notes) > 0 {
		input["annotations"] = enc(notes)
	} else {
		delete(input, "annotations")
	}
	out := map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PermissionRequest",
		"decision":      map[string]any{"behavior": "allow", "updatedInput": input},
	}}
	return enc(out), nil
}

// claudeAnswersKey is answers as a PostToolUse reports them (canonical
// JSON), to tell ours from the terminal's.
func claudeAnswersKey(decision []byte) string {
	var out struct {
		HookSpecificOutput struct {
			Decision struct {
				UpdatedInput struct {
					Answers json.RawMessage `json:"answers"`
				} `json:"updatedInput"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal(decision, &out) != nil {
		return ""
	}
	return canonicalJSON(out.HookSpecificOutput.Decision.UpdatedInput.Answers)
}
