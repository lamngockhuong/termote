package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// The write half of the agent routes: send a message into the pane's input
// box, read the dialog the agent (Claude Code, Codex) has open, answer it.
// Every write follows
// one rule: write only on positive evidence. The pane must still run the
// session the client saw, and the screen must show exactly the state the
// write expects; anything else answers 409 and sends nothing.

const (
	// agentMessageBody caps a message request; agentMaxText caps its text in
	// UTF-8 bytes (16 KB of Vietnamese is about 5,500 characters).
	agentMessageBody = 64 * 1024
	agentMaxText     = 16 * 1024
	// agentMaxImages caps the uploads one message attaches.
	agentMaxImages = 5
	// agentMaxFreeText caps an answer typed into a question's free-text
	// option: it wraps under the option, and must fit on the screen to be
	// checked before Enter.
	agentMaxFreeText = 1024
	// agentAnswerBody bounds an answer's body: an OpenCode form's holds
	// every field, each up to agentMaxFreeText.
	agentAnswerBody = 64 * 1024
	// agentPromptTTL is how long a promptId can be used.
	agentPromptTTL  = 60 * time.Second
	agentMaxPrompts = 256
)

// agentConfirmWait bounds how long a write polls the screen for its effect
// (the pasted text showing, a dialog closing); agentImageWait for a pasted
// image path to become the agent's image token, which reads the file first
// (twice the slowest measured, a 10 MB PNG). Tests shorten both.
var (
	agentConfirmWait = 2 * time.Second
	agentImageWait   = 11 * time.Second
	agentPollEvery   = 100 * time.Millisecond
	// agentPasteWaitPerChar and agentPasteWaitMax scale the wait for a
	// message's text to show (pasteConfirmWait): Codex takes a paste at
	// about 4.5 ms a character on Windows (3000 characters: 9 s on psmux,
	// 13.8 s on herdr), and Claude Code on psmux shows its token 2.7 s
	// after a 10 000-character paste returns. Tests shorten them.
	agentPasteWaitPerChar = 6 * time.Millisecond
	agentPasteWaitMax     = 30 * time.Second
	// agentPasteGrowPerChar bounds how long a paste still showing in the
	// box may keep arriving past that wait (pasteGrowMost): Codex took
	// about 17 ms a character under load, and 16 KB needs about 100 s
	// even unloaded (#410).
	agentPasteGrowPerChar = 20 * time.Millisecond
)

// textConfirmWait is the scaled wait for text to show once pasted:
// agentConfirmWait plus agentPasteWaitPerChar a character, at most
// agentPasteWaitMax.
func textConfirmWait(text string) time.Duration {
	wait := agentConfirmWait + time.Duration(utf8.RuneCountInString(text))*agentPasteWaitPerChar
	return max(agentConfirmWait, min(wait, agentPasteWaitMax))
}

// pasteGrowMost is the longest a pasted text may take to show while the box
// keeps growing: agentConfirmWait plus agentPasteGrowPerChar a character,
// never less than textConfirmWait.
func pasteGrowMost(text string) time.Duration {
	most := agentConfirmWait + time.Duration(utf8.RuneCountInString(text))*agentPasteGrowPerChar
	return max(most, textConfirmWait(text))
}

// slowPaste: the agent takes a long paste slowly, Codex anywhere and any
// agent on psmux.
func slowPaste(wr agentWriter, agent string) bool {
	return agent == "codex" || isPsmux(wr)
}

// pasteConfirmWait is how long a message's pasted text may take to show in
// the agent's input box: scaled for a slow paste (slowPaste),
// agentConfirmWait for Claude Code elsewhere. The poll still returns as soon
// as the text shows.
func pasteConfirmWait(wr agentWriter, agent, text string) time.Duration {
	if slowPaste(wr, agent) {
		return textConfirmWait(text)
	}
	return agentConfirmWait
}

// isPsmux: the backend is psmux (Windows), not a real tmux or herdr.
func isPsmux(m any) bool {
	switch m.(type) {
	case tmuxMux, *tmuxMux:
		return tmuxIsPsmux
	}
	return false
}

// agentWriter is implemented by backends that can write to an agent's pane.
// target is AgentSession.Target, never client input.
type agentWriter interface {
	// AgentSessionNow is AgentSession without any cache, for the checks
	// right before a write.
	AgentSessionNow(ctx context.Context, paneID string) (AgentSession, bool, error)
	// Capture returns the visible screen with SGR escapes.
	Capture(ctx context.Context, target string) (string, error)
	// Paste types text as one bracketed paste, without a trailing Enter.
	Paste(ctx context.Context, target, text string) error
	// SendKeySequence sends keys (names from agentKeys) in order.
	SendKeySequence(ctx context.Context, target string, keys []string) error
}

// agentKeys are the only keys a route sends, with the bytes a raw-input
// backend (herdr) types for them.
var agentKeys = map[string]string{
	"Enter": "\r", "Tab": "\t", "Escape": "\x1b", "C-c": "\x03", "Left": "\x1b[D", "Right": "\x1b[C", "Up": "\x1b[A", "Down": "\x1b[B",
	"1": "1", "2": "2", "3": "3", "4": "4", "5": "5", "6": "6", "7": "7", "8": "8", "9": "9",
}

func validAgentKeys(keys []string) bool {
	for _, k := range keys {
		if _, ok := agentKeys[k]; !ok {
			return false
		}
	}
	return len(keys) > 0
}

// agentFailure is a refused write: an HTTP status, a stable code the PWA
// branches on, and a message safe to show.
type agentFailure struct {
	status int
	code   string
	msg    string
	prompt *AgentPrompt
	limit  int      // bytes, for text_too_long
	images []string // upload ids that resolve to no image, for invalid_request
	// reason: why a delegated answer was refused (delegation_out_of_scope)
	reason string
	// draft: the text the box already holds (input_has_draft), as the
	// screen shows it, cut to draftPreviewMax runes
	draft string
	// keySent: the key that answers the dialog was sent, but the dialog
	// did not close in time (answer_not_confirmed, held_same_dialog): the answer may still
	// take effect.
	keySent bool
}

func (f *agentFailure) Error() string { return f.msg }

func fail(status int, code, msg string) *agentFailure {
	return &agentFailure{status: status, code: code, msg: msg}
}

// draftPreviewMax bounds the draft an input_has_draft refusal shows, in runes
const draftPreviewMax = 200

// draftPreview is the box's draft as a refusal shows it: trimmed, and cut to
// draftPreviewMax runes with an ellipsis. The user typed it into a pane the
// client may already write to and read.
func draftPreview(draft string) string {
	d := []rune(strings.TrimSpace(draft))
	if len(d) <= draftPreviewMax {
		return string(d)
	}
	return strings.TrimSpace(string(d[:draftPreviewMax])) + "…"
}

var (
	errTextTooLong    = &agentFailure{status: http.StatusRequestEntityTooLarge, code: "text_too_long", msg: "text is longer than 16 KB", limit: agentMaxText}
	errFreeTooLong    = &agentFailure{status: http.StatusRequestEntityTooLarge, code: "text_too_long", msg: "text is longer than 1 KB", limit: agentMaxFreeText}
	errTargetChanged  = fail(http.StatusConflict, "target_changed", "the agent is no longer in this pane")
	errSessionChanged = fail(http.StatusConflict, "session_changed", "the pane runs another session now")
	// errQueued is no failure: the working agent took the message into its
	// queue, and the route answers 202
	errQueued       = errors.New("queued by the agent")
	errPartialPaste = fail(http.StatusConflict, "partial_paste", "the input box holds part of this message; clear it in the terminal")
	// errInputBusy: the pane's lock stayed taken (earlier messages to it
	// still being sent) past what the request may wait; nothing was typed
	errInputBusy = fail(http.StatusConflict, "input_busy", "an earlier message to this pane is still being sent; try again")
)

// agentRequestMost bounds a write to an agent's pane from the wait for the
// pane's lock to the end of the work under it: a request waits for the lock
// at most agentRequestMost less its own work's bound, then answers
// input_busy. It sits above the longest work (an agent message at its
// limits, about 7 minutes) and below machineResponseHeaderWait, so a hub
// never gives up on a machine still typing a queued message. A test checks
// both.
var agentRequestMost = 7*time.Minute + 30*time.Second

// promptRecord is a dialog a client was shown, bound to the pane, the
// session and the screen region it was read from.
type promptRecord struct {
	id      string
	pane    string
	session AgentSession
	sig     string
	prompt  AgentPrompt
	expires time.Time
}

type answeredMark struct {
	sig   string
	until time.Time
}

// agentInput holds the per-pane locks and the issued promptIds.
type agentInput struct {
	locksMu sync.Mutex
	locks   map[string]chan struct{} // a pane's lock: a slot of one

	promptsMu   sync.Mutex
	prompts     map[string]*promptRecord // id → record
	answeredSig map[string]answeredMark  // pane → dialog just answered
	captures    *ttlCache[string]
}

func newAgentInput() *agentInput {
	return &agentInput{
		locks:       map[string]chan struct{}{},
		prompts:     map[string]*promptRecord{},
		answeredSig: map[string]answeredMark{},
		captures:    newTTLCache[string](agentCacheTTL),
	}
}

// lock serialises every check → capture → write → confirm sequence on one
// pane, so two requests never interleave their keys.
func (in *agentInput) lock(pane string) func() {
	slot := in.slot(pane)
	slot <- struct{}{}
	return func() { <-slot }
}

// lockWithin is lock waiting at most wait, and only while ctx lives:
// errInputBusy otherwise. A handler calls holdForLock first.
func (in *agentInput) lockWithin(ctx context.Context, pane string, wait time.Duration) (func(), error) {
	slot := in.slot(pane)
	unlock := func() { <-slot }
	select {
	case slot <- struct{}{}: // free: taken even when wait is spent
		return unlock, nil
	default:
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case slot <- struct{}{}:
		return unlock, nil
	case <-timer.C:
	case <-ctx.Done():
	}
	return nil, errInputBusy
}

// holdForLock extends the read deadline of a request whose body is read to
// agentRequestMost, the wait for the pane's lock and the work under it:
// past requestReadTimeout net/http's background read would cancel the
// request's context, and a queued request would give up as busy.
// Fails only on a writer without a connection (tests).
func holdForLock(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(agentRequestMost + muxTimeout))
}

func (in *agentInput) slot(pane string) chan struct{} {
	in.locksMu.Lock()
	defer in.locksMu.Unlock()
	slot := in.locks[pane]
	if slot == nil {
		slot = make(chan struct{}, 1)
		in.locks[pane] = slot
	}
	return slot
}

// issuePrompt returns the promptId for a dialog, reusing one not yet used
// for the same pane, session and region, so every client polling one dialog
// holds the same id and only the first answer is sent.
func (in *agentInput) issuePrompt(pane string, s AgentSession, sig string, p AgentPrompt) string {
	in.promptsMu.Lock()
	defer in.promptsMu.Unlock()
	now := time.Now()
	for id, r := range in.prompts {
		if now.After(r.expires) {
			delete(in.prompts, id)
			continue
		}
		if r.pane == pane && r.sig == sig && sameAgent(r.session, s) {
			// The latest read: the signature leaves out the pointer, which
			// decides whether a multiSelect tab offers FreeText.
			r.prompt = p
			r.expires = now.Add(agentPromptTTL)
			return id
		}
	}
	if len(in.prompts) >= agentMaxPrompts {
		for id := range in.prompts {
			delete(in.prompts, id) // any one: an evicted id just answers 409
			break
		}
	}
	b := make([]byte, 16)
	rand.Read(b)
	id := hex.EncodeToString(b)
	in.prompts[id] = &promptRecord{id: id, pane: pane, session: s, sig: sig, prompt: p, expires: now.Add(agentPromptTTL)}
	return id
}

// agentAnsweredHold is how long a dialog just answered gets no new id while
// it stays on screen (Claude Code takes ~100–300 ms to close it).
const agentAnsweredHold = 3 * time.Second

// markAnswered records that pane's dialog sig was answered, and drops every
// other id for it.
func (in *agentInput) markAnswered(pane, sig string) {
	in.promptsMu.Lock()
	defer in.promptsMu.Unlock()
	in.answeredSig[pane] = answeredMark{sig, time.Now().Add(agentAnsweredHold)}
	in.dropPromptsLocked(pane, sig)
}

// dropPrompts drops every id issued for pane's dialog sig.
func (in *agentInput) dropPrompts(pane, sig string) {
	in.promptsMu.Lock()
	defer in.promptsMu.Unlock()
	in.dropPromptsLocked(pane, sig)
}

func (in *agentInput) dropPromptsLocked(pane, sig string) {
	for id, r := range in.prompts {
		if r.pane == pane && r.sig == sig {
			delete(in.prompts, id)
		}
	}
}

// answered reports whether sig is pane's dialog just answered; any other
// screen clears the mark.
func (in *agentInput) answered(pane, sig string) bool {
	in.promptsMu.Lock()
	defer in.promptsMu.Unlock()
	m, ok := in.answeredSig[pane]
	if !ok {
		return false
	}
	if m.sig != sig || time.Now().After(m.until) {
		delete(in.answeredSig, pane)
		return false
	}
	return true
}

// consumePrompt removes and returns a live promptId of pane, unless accept
// rejects it (a bad choice leaves the id usable).
func (in *agentInput) consumePrompt(pane, id string, accept func(*promptRecord) error) (*promptRecord, error) {
	in.promptsMu.Lock()
	defer in.promptsMu.Unlock()
	r, ok := in.prompts[id]
	if !ok || r.pane != pane || time.Now().After(r.expires) {
		return nil, fail(http.StatusConflict, "prompt_expired", "this dialog was already answered or has expired")
	}
	if err := accept(r); err != nil {
		return nil, err
	}
	delete(in.prompts, id)
	return r, nil
}

// promptIs reports whether id is the live promptId of pane for the dialog
// whose signature is sig, shown by the same agent as s.
func (in *agentInput) promptIs(pane, id, sig string, s AgentSession) bool {
	in.promptsMu.Lock()
	defer in.promptsMu.Unlock()
	r, ok := in.prompts[id]
	return ok && r.pane == pane && time.Now().Before(r.expires) && r.sig == sig && sameAgent(r.session, s)
}

// promptHeldQuestion reports whether id is a live promptId of pane for a
// question held for Claude Code's hook.
func (in *agentInput) promptHeldQuestion(pane, id string) bool {
	in.promptsMu.Lock()
	defer in.promptsMu.Unlock()
	r, ok := in.prompts[id]
	return ok && r.pane == pane && time.Now().Before(r.expires) && r.prompt.claudeHeld != nil
}

// restorePrompt makes a consumed promptId usable again: an answer the agent
// refused without taking it (an OpenCode form it found invalid), so the
// card keeps its id and what the user typed.
// A poll during the refused write may have issued another id for the same
// dialog already: that one stays, so clients never hold two.
func (in *agentInput) restorePrompt(r *promptRecord) {
	in.promptsMu.Lock()
	defer in.promptsMu.Unlock()
	now := time.Now()
	for _, o := range in.prompts {
		if o.pane == r.pane && o.sig == r.sig && sameAgent(o.session, r.session) && now.Before(o.expires) {
			return
		}
	}
	r.expires = now.Add(agentPromptTTL)
	in.prompts[r.id] = r
}

// sameAgent: the same process (where known) running the same session in the
// same pane address, and for Codex writing the same rollout.
func sameAgent(a, b AgentSession) bool {
	return a.Agent == b.Agent && a.ID == b.ID && a.Target == b.Target && a.PID == b.PID && a.ProcStart == b.ProcStart &&
		a.Rollout == b.Rollout && a.RolloutID == b.RolloutID
}

func (a *agentAPI) registerInputRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/mux/panes/{id}/agent/message", a.handleMessage)
	mux.HandleFunc("/api/mux/panes/{id}/agent/interrupt", a.handleInterrupt)
	mux.HandleFunc("/api/mux/panes/{id}/agent/submit-draft", a.handleSubmitDraft)
	mux.HandleFunc("/api/mux/panes/{id}/agent/prompt", a.handlePrompt)
	mux.HandleFunc("/api/mux/panes/{id}/agent/answer", a.handleAnswer)
	mux.HandleFunc("/api/mux/panes/{id}/agent/start", a.handleStart)
}

func (a *agentAPI) writer(w http.ResponseWriter) (agentWriter, bool) {
	wr, ok := a.m.(agentWriter)
	if !ok || a.loc == nil {
		jsonError(w, errAgentUnsupported.Error(), http.StatusNotFound)
	}
	return wr, ok && a.loc != nil
}

// lockPane takes the write lock of the pane paneID resolves to, keyed by the
// backend address, so the locks map only holds panes that exist and two ids
// of one pane share a lock. work bounds what the request does once it holds
// the lock: the wait for it is what agentRequestMost leaves.
func (a *agentAPI) lockPane(ctx context.Context, paneID string, work time.Duration) (func(), error) {
	return a.lockPaneFor(ctx, paneID, work, false)
}

// lockPaneFor is lockPane that, with starting, also locks the pane of an
// agent still starting (the answer route: its trust dialog is answered under
// the same lock, and answer re-reads the pane with sessionNowFor).
func (a *agentAPI) lockPaneFor(ctx context.Context, paneID string, work time.Duration, starting bool) (func(), error) {
	s, err := a.session(paneID)
	if starting && errors.Is(err, errNoAgentSession) {
		if st, ok := a.startingSession(paneID); ok {
			s, err = st, nil
		}
	}
	if err != nil {
		if paneMissing(err) || errors.Is(err, errAgentUnsupported) {
			return nil, errTargetChanged
		}
		return nil, err
	}
	if !agentTakesInput(s.Agent) {
		return nil, errAgentUnsupported
	}
	// By the pane alone: two agents in turn on one pane share its lock.
	unlock, err := a.input.lockWithin(ctx, s.Target, agentRequestMost-work)
	if err == nil && a.switching().covers(paneID) {
		unlock()
		return nil, errAgentsMoving
	}
	return unlock, err
}

// startingSession is the agent starting in the pane while it has no session
// (startingAgentLocator), for a trust dialog only.
func (a *agentAPI) startingSession(paneID string) (AgentSession, bool) {
	sl, ok := a.loc.(startingAgentLocator)
	if !ok {
		return AgentSession{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
	defer cancel()
	s, ok, err := sl.StartingAgent(ctx, paneID)
	return s, ok && err == nil && agentTakesInput(s.Agent)
}

// sessionNow re-reads the pane's session, bypassing every cache.
func sessionNow(ctx context.Context, wr agentWriter, paneID string) (AgentSession, error) {
	return sessionNowFor(ctx, wr, paneID, false)
}

// sessionNowFor is sessionNow that, with starting, also takes an agent still
// starting (a trust dialog's answer), read as fresh.
func sessionNowFor(ctx context.Context, wr agentWriter, paneID string, starting bool) (AgentSession, error) {
	s, ok, err := wr.AgentSessionNow(ctx, paneID)
	if sl, can := wr.(startingAgentLocator); starting && can && err == nil && !ok {
		s, ok, err = sl.StartingAgentNow(ctx, paneID)
	}
	if paneMissing(err) {
		return AgentSession{}, errTargetChanged // the window or pane is gone
	}
	if err != nil {
		return AgentSession{}, err
	}
	if !ok {
		return AgentSession{}, errTargetChanged
	}
	if !agentTakesInput(s.Agent) {
		return AgentSession{}, errAgentUnsupported // another agent took the pane
	}
	return s, nil
}

// agentTakesInput: a message can be sent to agent and its dialogs answered,
// through its screen (Claude Code, Codex) or its service's API (OpenCode).
func agentTakesInput(agent string) bool {
	return agentScreenReaders[agent] != nil || agent == "opencode"
}

// cleanText drops control characters other than newline and tab: C0, DEL and
// C1 (U+0080–U+009F) included, so the text cannot end the bracketed paste
// early or carry a terminal command.
func cleanText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, s)
}

func (a *agentAPI) handleMessage(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	wr, ok := a.writer(w)
	if !ok {
		return
	}
	var body struct {
		Text   string   `json:"text"`
		Cursor string   `json:"cursor"`
		Images []string `json:"images"`
		// At: where each image goes, a byte offset into Text, in order.
		// Without it the images go before the text.
		At []int `json:"at"`
		// ReplaceDraft: the user chose to clear a draft typed in the
		// terminal's box (refused input_has_draft before) for this message.
		ReplaceDraft bool `json:"replaceDraft"`
		// Starting: the first message of a Codex that has no session yet
		// (startingSend), sent without a cursor.
		Starting bool `json:"starting"`
		// Via: viaNotification for a reply typed in a system notification
		// (the desktop app). It only narrows what is sent: text alone,
		// never over a draft, never a shell escape.
		Via string `json:"via"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, agentMessageBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			a.writeFailure(w, errTextTooLong)
			return
		}
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "invalid JSON body"))
		return
	}
	notification, ok := viaOf(body.Via)
	if !ok {
		a.writeFailure(w, errInvalidVia)
		return
	}
	// A reply from a notification goes to the session the notification was
	// for, as text alone, and never in place of what the user typed in the
	// terminal.
	if notification && (body.ReplaceDraft || body.Starting || len(body.Images) > 0 || len(body.At) > 0) {
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "a reply from a notification is text alone, sent with a cursor, never over a draft"))
		return
	}
	parts, ok := messageParts(body.Text, body.At, len(body.Images))
	if !ok {
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "invalid image positions"))
		return
	}
	cli := cliRequest(r)
	// A "!" at the start of the message's first text, whatever images come
	// before it, can make the agent run the rest as a shell command, past
	// every permission dialog and grant. The CLI (an orchestrator agent,
	// maybe steered by what it read) never sends one, nor does a reply typed
	// in a notification; the PWA's user still can.
	if cli && shellEscape(parts) {
		a.writeFailure(w, errShellFromCLI)
		return
	}
	if notification && shellEscape(parts) {
		a.writeFailure(w, errShellFromNotification)
		return
	}
	text := strings.Join(parts, "")
	if len(text) > agentMaxText {
		a.writeFailure(w, errTextTooLong)
		return
	}
	if strings.TrimSpace(text) == "" && len(body.Images) == 0 {
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "text is empty"))
		return
	}
	paths, err := a.imagePaths(body.Images)
	if err != nil {
		a.writeFailure(w, err)
		return
	}
	var c agentCursor
	switch {
	case body.Starting:
		if body.Cursor != "" || len(paths) > 0 || body.ReplaceDraft {
			a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "a first message to a starting agent is text alone, without a cursor"))
			return
		}
	case body.Cursor == "":
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "cursor is required"))
		return
	default:
		// A cursor the server cannot verify was issued before a restart: the
		// client reloads the conversation, as for a changed session.
		if c, ok = decodeCursor(body.Cursor); !ok {
			a.writeFailure(w, errSessionChanged)
			return
		}
	}
	// The text's longest wait for any agent: an upper bound of what
	// sendMessage waits for it.
	var textWait time.Duration
	for _, p := range parts {
		if strings.TrimSpace(p) != "" || len(parts) == 1 {
			textWait += pasteGrowMost(p)
		}
	}
	budget := messageBudget(len(paths), textWait)
	if body.ReplaceDraft {
		// clearDraft's checks and its wait for the box to empty
		budget += agentConfirmWait + muxTimeout
	}
	// The body is read: the read deadline has to outlast the wait for
	// the pane's lock and the pastes, which may pass requestReadTimeout.
	holdForLock(w)
	paneID := r.PathValue("id")
	unlock, err := a.lockPaneFor(r.Context(), paneID, budget, body.Starting)
	if err != nil {
		a.writeFailure(w, err)
		return
	}
	defer unlock()
	// Once text is pasted, the Enter must follow even if the client goes
	// away, or the text stays stranded in the input box.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), budget)
	defer cancel()
	if body.Starting {
		err = a.startingSend(ctx, wr, paneID, text)
	} else {
		drafts := draftKeep
		switch {
		case body.ReplaceDraft:
			drafts = draftReplace
		case notification:
			drafts = draftNever
		}
		err = a.sendMessage(ctx, wr, paneID, c.Session, parts, paths, drafts)
	}
	if cli {
		// Every message the CLI sends, as every answer: its hash and size,
		// never its text, and who sent it.
		sum := sha256.Sum256([]byte(text))
		auditf("agent_message", "pane", paneID, "text_sha256", hex.EncodeToString(sum[:]), "chars", len(text),
			"images", len(paths), "starting", body.Starting, "sent", err == nil || errors.Is(err, errQueued), "by", cliAuditBy(r), "peer_pid", localPeerPID(r.Context()))
	}
	if notification {
		// Every reply from a notification: its size, never its text nor a
		// hash of it.
		auditf("notification_message", "pane", paneID, "chars", len(text), "sent", err == nil || errors.Is(err, errQueued),
			"queued", errors.Is(err, errQueued), "by", cliAuditBy(r), "origin", viaNotification)
	}
	switch {
	case errors.Is(err, errQueued):
		// The agent took the message into its queue, to read when ready
		a.follower.follow(paneID)
		w.WriteHeader(http.StatusAccepted)
	case err != nil:
		a.writeFailure(w, err)
	default:
		a.follower.follow(paneID)
		w.WriteHeader(http.StatusNoContent)
	}
}

// messageParts splits a message's text at the offsets its n images go to:
// parts[i] goes before image i, the last part after the last image. Without
// offsets every image goes first, as for text that starts with "!": after an
// image token it is meant as text, not a shell escape (the CLI never sends
// such text at all, shellEscape). A "/" command keeps its
// images where they are, in its arguments, as the agent takes them. Each
// part is cleaned (cleanText). ok is false for offsets that are not one per
// image, in order, on a character boundary of text.
func messageParts(text string, at []int, n int) (parts []string, ok bool) {
	if len(at) == 0 {
		at = make([]int, n)
	}
	if len(at) != n {
		return nil, false
	}
	prev := 0
	for _, i := range at {
		// Never inside a character, nor between the two bytes of a CRLF
		if i < prev || i > len(text) || (i < len(text) && (!utf8.RuneStart(text[i]) || (i > 0 && text[i-1] == '\r' && text[i] == '\n'))) {
			return nil, false
		}
		parts = append(parts, cleanText(text[prev:i]))
		prev = i
	}
	parts = append(parts, cleanText(text[prev:]))
	if n > 0 && strings.HasPrefix(strings.TrimSpace(parts[0]), "!") {
		return append(make([]string, n), strings.Join(parts, "")), true
	}
	return parts, true
}

// messageBudget is how long a message with n images may take: a redraw to
// settle, each paste and the Enter wait for the screen, and the backend
// calls around them. textWait is the wait for its text to show
// (pasteGrowMost), summed over the parts pasted on their own.
func messageBudget(n int, textWait time.Duration) time.Duration {
	// One agentConfirmWait more than the waits for the screen: agentLeft
	if n == 0 {
		return 4*agentConfirmWait + max(agentConfirmWait, textWait) + muxTimeout
	}
	step := max(agentConfirmWait, agentImageWait)
	return time.Duration(n+2)*step + agentConfirmWait + max(step, textWait) + muxTimeout
}

// imagePaths resolves a message's upload ids to their files. A client never
// names a path: an id that is not a finished upload of this server is
// refused, and the bad ids are returned so the composer can mark them.
func (a *agentAPI) imagePaths(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > agentMaxImages {
		return nil, fail(http.StatusBadRequest, "invalid_request", "too many images")
	}
	if a.uploads == nil {
		return nil, fail(http.StatusServiceUnavailable, "uploads_unavailable", "uploads are not available on this server")
	}
	var paths, bad []string
	for _, id := range ids {
		p, ok := a.uploads.lookup(id)
		if !ok {
			bad = append(bad, id)
			continue
		}
		paths = append(paths, p)
	}
	if len(bad) > 0 {
		return nil, &agentFailure{status: http.StatusBadRequest, code: "invalid_request", msg: "an image is no longer on the server", images: bad}
	}
	return paths, nil
}

// draftPolicy is what sendMessage does with a draft in the input box.
type draftPolicy int

const (
	// draftKeep refuses a draft (input_has_draft); a box holding this very
	// message as text is an earlier send's paste, submitted as it is.
	draftKeep draftPolicy = iota
	// draftReplace clears the draft first (the user's replaceDraft).
	draftReplace
	// draftNever refuses every draft, the same text too: a reply from a
	// notification never submits what the box holds, which may be the
	// user's own typing.
	draftNever
	// draftKeepAtRest is draftKeep for a send that waits for the agent's
	// rest (an answer the asks deliverer types): an agent found working
	// before the paste is errAgentWorking, nothing pasted. One that starts a
	// turn after the paste still takes it into its queue: text left in the
	// box would be worse.
	draftKeepAtRest
)

// errAgentWorking: a draftKeepAtRest send found the agent working.
var errAgentWorking = errors.New("the agent is working")

// sendMessage pastes a message into an empty input box of session and
// submits it: parts[i] before the image at paths[i], the last part after the
// last image (one part more than paths). drafts says what is done with a
// draft the box holds (draftPolicy).
func (a *agentAPI) sendMessage(ctx context.Context, wr agentWriter, paneID, session string, parts, paths []string, drafts draftPolicy) error {
	text := parts[len(parts)-1]
	s, err := sessionNow(ctx, wr, paneID)
	if err != nil {
		return err
	}
	if s.ID != session {
		return errSessionChanged
	}
	if s.Agent == "opencode" {
		return a.sendOpencode(ctx, s, parts, paths)
	}
	// One waiting on a dialog is not sent, and is told which dialog it
	// waits on, whether its status says so or only its screen does (a
	// Claude Code menu over its box, its status idle).
	if s.Status == "blocked" {
		return a.blockedOn(ctx, wr, s)
	}
	// A message sent while the agent works goes into its own queue, which
	// it reads when it is ready.
	if err := agentReady(s, true); err != nil {
		return err
	}
	screen, err := wr.Capture(ctx, s.Target)
	if err != nil {
		return err
	}
	sc := readAgentScreen(s.Agent, screen)
	// Neither the box nor a dialog: the agent may be redrawing (an answer
	// returns as soon as its dialog leaves the screen, before the box is
	// back). Wait for the screen to settle, then read the session again.
	if sc.input == inputNone && sc.prompt == nil {
		pollScreen(ctx, wr, s.Agent, s.Target, func(now agentScreen) bool {
			sc = now
			return now.input != inputNone || now.prompt != nil
		})
		now, err := sessionNow(ctx, wr, paneID)
		if err != nil {
			return err
		}
		if !sameAgent(now, s) {
			return errSessionChanged
		}
		if now.Status == "blocked" {
			return errBlockedOn(sc.prompt)
		}
		if err := agentReady(now, true); err != nil {
			return err
		}
	}
	if sc.prompt != nil {
		return errBlockedOn(sc.prompt)
	}
	// A command is a "/" before any image; one after an image is text
	if agentWorking(s, sc) && !agentQueueing[s.Agent].commands && strings.HasPrefix(strings.TrimSpace(parts[0]), "/") {
		return fail(http.StatusConflict, "input_not_ready", "the agent is working; send a command once it is done")
	}
	// resend: the box already holds this very message, as text, not a
	// token: an earlier send whose paste showed only after it gave up
	// (paste_not_confirmed), sent again. It is submitted as it is rather
	// than refused as the user's draft or pasted twice.
	resend := false
	// Waiting for rest: a working agent is busy, whatever its box holds
	if drafts == draftKeepAtRest && agentWorking(s, sc) {
		return errAgentWorking
	}
	// A draft taller than the screen (overflowBox) is a draft too
	input, draft := shownDraft(sc)
	switch input {
	case inputEmpty:
	case inputDraft:
		switch {
		case drafts != draftNever && len(paths) == 0 && (draftIsText(sc.draft, text) || sc.boxWhole && overflowShows(sc, text)):
			resend = true
		case drafts == draftReplace:
			if err := a.clearDraft(ctx, wr, paneID, s); err != nil {
				return err
			}
		default:
			f := fail(http.StatusConflict, "input_has_draft", "the input box already holds a draft")
			f.draft = draftPreview(draft)
			return f
		}
	default:
		return fail(http.StatusConflict, "input_not_ready", "the screen is not the input box")
	}
	// The same agent, still taking a message, before every paste that
	// follows an image.
	stillReady := func() bool {
		now, err := sessionNow(ctx, wr, paneID)
		return err == nil && sameAgent(now, s) && agentReady(now, true) == nil
	}
	// noDialog reads the screen again right before each paste, under the
	// pane's lock: a dialog that opened since the last read would take the
	// pasted text as its answer (a digit picks an option of a permission
	// dialog, past the options the CLI may choose).
	noDialog := func() error {
		screen, err := wr.Capture(ctx, s.Target)
		if err != nil {
			return err
		}
		now := readAgentScreen(s.Agent, screen)
		if now.prompt != nil {
			return errBlockedOn(now.prompt)
		}
		// A send that waits for rest pastes its one part only into an
		// agent still at rest (draftKeepAtRest takes no image)
		if drafts == draftKeepAtRest && now.working {
			return errAgentWorking
		}
		return nil
	}
	// box: what the box shows once the pastes so far land, its text before
	// each image token and after the last; tried: every such state, the
	// ones abandon may clear.
	box := []string{""}
	var tried [][]string
	pastes := 0
	// pasteText pastes a part of the text and waits for the box to show it.
	pasteText := func(part string) error {
		if pastes > 0 && !stillReady() {
			return a.abandon(ctx, wr, paneID, s, tried, errPartialPaste)
		}
		if err := noDialog(); err != nil {
			if pastes == 0 {
				return err
			}
			return a.abandon(ctx, wr, paneID, s, tried, err)
		}
		next := append(slices.Clone(box[:len(box)-1]), part)
		tried = append(tried, next)
		if err := wr.Paste(ctx, s.Target, part); err != nil {
			return a.abandon(ctx, wr, paneID, s, tried, err)
		}
		wait := pasteConfirmWait(wr, s.Agent, part)
		most := wait
		if slowPaste(wr, s.Agent) {
			most = pasteGrowMost(part)
		}
		if !pollPaste(ctx, wr, s.Agent, s.Target, wait, most, func(sc agentScreen) bool {
			return sc.input == inputDraft && draftShowsParts(sc.draft, next)
		}) {
			return a.abandon(ctx, wr, paneID, s, tried, fail(http.StatusConflict, "paste_not_confirmed", "the pasted text did not show in the input box"))
		}
		box = next
		pastes++
		return nil
	}
	// Text pasted first is read again right before it goes: an agent that
	// exited since the screen check leaves a shell, which runs each line of
	// it.
	if strings.TrimSpace(parts[0]) != "" {
		now, err := sessionNow(ctx, wr, paneID)
		if err != nil {
			return err
		}
		if !sameAgent(now, s) {
			return errSessionChanged
		}
		if drafts == draftKeepAtRest && now.Status == "working" {
			return errAgentWorking
		}
		if err := agentReady(now, true); err != nil {
			return err
		}
	}
	// An image path becomes the agent's token only when pasted alone, so
	// each goes in its own paste, confirmed before the next.
	for i, p := range paths {
		if part := parts[i]; strings.TrimSpace(part) != "" {
			if err := pasteText(part); err != nil {
				return err
			}
		}
		if pastes > 0 && !stillReady() {
			return a.abandon(ctx, wr, paneID, s, tried, errPartialPaste)
		}
		if err := noDialog(); err != nil {
			if pastes == 0 {
				return err
			}
			return a.abandon(ctx, wr, paneID, s, tried, err)
		}
		next := append(slices.Clone(box), "")
		tried = append(tried, next)
		if err := wr.Paste(ctx, s.Target, pasteablePath(p)); err != nil {
			return a.abandon(ctx, wr, paneID, s, tried, err)
		}
		shown := pollScreenFor(ctx, wr, s.Agent, s.Target, agentImageWait, func(sc agentScreen) bool {
			return sc.input == inputDraft && draftShowsParts(sc.draft, next)
		})
		if !shown {
			return a.abandon(ctx, wr, paneID, s, tried, fail(http.StatusConflict, "paste_not_confirmed", "the image did not show in the input box"))
		}
		box = next
		pastes++
	}
	n := len(paths)
	pasted := text
	if n > 0 {
		pasted = ""
		if strings.TrimSpace(text) != "" {
			pasted = text
			// Text after images alone: Claude Code adds no space after
			// an image token. Text between them carries its own.
			if !slices.ContainsFunc(parts[:n], func(p string) bool { return strings.TrimSpace(p) != "" }) && !unicode.IsSpace([]rune(text)[0]) {
				pasted = " " + text
			}
		}
	}
	final := append(slices.Clone(box[:len(box)-1]), pasted)
	if pasted != "" && !resend {
		if n > 0 && !stillReady() {
			return a.abandon(ctx, wr, paneID, s, tried, errPartialPaste)
		}
		if err := noDialog(); err != nil {
			if n > 0 {
				return a.abandon(ctx, wr, paneID, s, tried, err)
			}
			return err
		}
		tried = append(tried, final)
		if err := wr.Paste(ctx, s.Target, pasted); err != nil {
			if n > 0 {
				return a.abandon(ctx, wr, paneID, s, tried, err)
			}
			return err
		}
	}
	// shown: the screen that confirmed the paste, read right before the key
	var shown agentScreen
	shows := func(sc agentScreen) bool {
		shown = sc
		if n == 0 {
			// A long text can wrap into a box taller than the pane, whose
			// top the screen no longer shows
			return sc.input == inputDraft && draftShows(sc.draft, text) || overflowShows(sc, text)
		}
		return sc.input == inputDraft && draftShowsParts(sc.draft, final)
	}
	wait := pasteConfirmWait(wr, s.Agent, pasted)
	most := wait
	if slowPaste(wr, s.Agent) {
		most = pasteGrowMost(pasted)
	}
	if !pollPaste(ctx, wr, s.Agent, s.Target, wait, most, shows) {
		notShown := fail(http.StatusConflict, "paste_not_confirmed", "the pasted text did not show in the input box")
		if n > 0 {
			return a.abandon(ctx, wr, paneID, s, tried, notShown)
		}
		return notShown
	}
	// The same process and session, still taking a message, right before
	// the key that submits; otherwise the text stays in the box for the
	// user to see.
	now, err := sessionNow(ctx, wr, paneID)
	if err != nil || !sameAgent(now, s) || agentReady(now, true) != nil {
		return fail(http.StatusBadGateway, "delivered_not_submitted", "the text is in the input box but was not submitted")
	}
	key, queued := "Enter", agentWorking(now, shown)
	if queued {
		// A turn started since the first check: a command for an agent that
		// takes none while it works stays in the box, for the user to see
		if !agentQueueing[s.Agent].commands && strings.HasPrefix(strings.TrimSpace(parts[0]), "/") {
			return fail(http.StatusBadGateway, "delivered_not_submitted", "the agent started working; the command is in the input box but was not submitted")
		}
		key = agentQueueing[s.Agent].key
	}
	if err := wr.SendKeySequence(ctx, s.Target, []string{key}); err != nil {
		log.Printf("agent message: %s: %v", key, err)
		return fail(http.StatusBadGateway, "delivered_not_submitted", "the text was pasted but not submitted")
	}
	// Submitted (or queued): the box holds no draft. A different draft is no
	// submit: Enter can take a completion instead (Codex's `@` mention popup
	// turns "@a" into a file or plugin name and keeps the text in the
	// composer).
	if !pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool { return sc.input != inputDraft && sc.boxTail == "" }) &&
		!agentLeft(ctx, wr, paneID, s) {
		return fail(http.StatusBadGateway, "delivered_not_submitted", "the text was pasted but not submitted")
	}
	if queued {
		return errQueued
	}
	return nil
}

// agentLeft reports whether the agent s is no longer the pane's, within
// agentConfirmWait: a command that quits it (/exit) leaves its last frame,
// the box still showing the command, until the shell draws its prompt, and
// Herdr reports the agent until its process ends. Gone, its pane gone or
// another agent there, Enter was taken. A read that fails otherwise proves
// nothing.
func agentLeft(ctx context.Context, wr agentWriter, paneID string, s AgentSession) bool {
	deadline := time.Now().Add(agentConfirmWait)
	for {
		now, err := sessionNow(ctx, wr, paneID)
		if errors.Is(err, errTargetChanged) || errors.Is(err, errAgentUnsupported) || (err == nil && !sameAgent(now, s)) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		// A fresh process walk or pane.get each time: less often than the
		// screen is read
		case <-time.After(5 * agentPollEvery):
		}
	}
}

// agentQueueing is how each agent takes a message while it works, into a
// queue it reads when ready: Claude Code queues what Enter submits. Codex's
// Enter steers the turn it runs and Tab queues; Tab also takes the "/"
// popup's pick, so a command waits until Codex is idle.
var agentQueueing = map[string]struct {
	key      string
	commands bool
}{
	"claude": {"Enter", true},
	"codex":  {"Tab", false},
}

// agentWorking: the agent works, by its status or by the screen (Codex's
// working line: its rollout lags the screen).
func agentWorking(s AgentSession, sc agentScreen) bool {
	return s.Status == "working" || sc.working
}

// abandon ends a message with images that failed after its first paste. The
// box is cleared (C-c, sent once: on an empty box it arms the agent's exit)
// only when the same agent still runs and the box holds nothing but what this
// request pasted, one of the states tried (draftShowsParts); then failure is
// returned as is. Anything else is left for the user, as partial_paste.
func (a *agentAPI) abandon(ctx context.Context, wr agentWriter, paneID string, s AgentSession, tried [][]string, failure error) error {
	var f *agentFailure
	if !errors.As(failure, &f) {
		log.Printf("agent message: paste: %v", failure)
		failure = fail(http.StatusBadGateway, "paste_not_confirmed", "the message could not be pasted")
	}
	now, err := sessionNow(ctx, wr, paneID)
	if err != nil || !sameAgent(now, s) || agentReady(now, true) != nil {
		return errPartialPaste
	}
	screen, err := wr.Capture(ctx, s.Target)
	if err != nil {
		return errPartialPaste
	}
	sc := readAgentScreen(s.Agent, screen)
	if sc.input == inputEmpty {
		return failure
	}
	// C-c to a working agent would interrupt it: its box is left as is.
	if sc.input != inputDraft || !ownDraft(sc.draft, tried) || agentReady(now, false) != nil {
		return errPartialPaste
	}
	if err := wr.SendKeySequence(ctx, s.Target, []string{"C-c"}); err != nil {
		return errPartialPaste
	}
	if !pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool { return sc.input == inputEmpty }) {
		return errPartialPaste
	}
	return failure
}

// clearDraft empties a box holding a draft the user chose to replace: C-c,
// which clears a box with text in it, sent only when the same agent is idle
// (it would interrupt a working one) and the box still holds a draft (on an
// empty box it arms the agent's exit). The box must then show empty.
func (a *agentAPI) clearDraft(ctx context.Context, wr agentWriter, paneID string, s AgentSession) error {
	now, err := sessionNow(ctx, wr, paneID)
	if err != nil {
		return err
	}
	if !sameAgent(now, s) {
		return errSessionChanged
	}
	if err := agentReady(now, false); err != nil {
		return err
	}
	screen, err := wr.Capture(ctx, s.Target)
	if err != nil {
		return err
	}
	switch sc := readAgentScreen(s.Agent, screen); {
	case sc.input == inputEmpty:
		return nil
	case sc.input != inputDraft && sc.boxTail == "":
		return fail(http.StatusConflict, "input_not_ready", "the screen is not the input box")
	case sc.working:
		return fail(http.StatusConflict, "input_not_ready", "the agent is working")
	}
	if err := wr.SendKeySequence(ctx, s.Target, []string{"C-c"}); err != nil {
		log.Printf("agent message: clear draft: %v", err)
		return fail(http.StatusConflict, "input_has_draft", "the draft could not be cleared")
	}
	if !pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool { return sc.input == inputEmpty }) {
		return fail(http.StatusConflict, "input_has_draft", "the draft could not be cleared")
	}
	return nil
}

// ownDraft: the box holds one of the states a request tried to paste, as
// far as it got. A path the agent left as text is not ours to recognise, so
// it is not cleared.
func ownDraft(draft string, tried [][]string) bool {
	for _, parts := range tried {
		if draftShowsParts(draft, parts) {
			return true
		}
	}
	return false
}

// agentReady: the agent waits for a message (or, with queue, takes one into
// its queue while it works) and the pane passes keys to it. One waiting on
// a dialog does not: the text would go into the dialog. A C-c that clears
// the box needs it idle: it would interrupt a working one.
func agentReady(s AgentSession, queue bool) error {
	if s.InMode {
		return fail(http.StatusConflict, "input_not_ready", "the pane is in copy mode")
	}
	if s.Status != "idle" && s.Status != "done" && (!queue || s.Status != "working") {
		return fail(http.StatusConflict, "input_not_ready", "the agent is "+agentStatusWord(s.Status))
	}
	return nil
}

func agentStatusWord(s string) string {
	switch s {
	case "working":
		return "working"
	case "blocked":
		return "waiting for an answer"
	}
	return "not ready"
}

// pollScreen captures until ok holds or agentConfirmWait passes.
func pollScreen(ctx context.Context, wr agentWriter, agent, target string, ok func(agentScreen) bool) bool {
	return pollScreenFor(ctx, wr, agent, target, agentConfirmWait, ok)
}

// pollScreenFor captures until ok holds or wait passes.
func pollScreenFor(ctx context.Context, wr agentWriter, agent, target string, wait time.Duration, ok func(agentScreen) bool) bool {
	return pollPaste(ctx, wr, agent, target, wait, wait, ok)
}

// pollPaste captures until ok holds or wait passes, and past wait for as
// long as the box's draft changed within agentConfirmWait, at most until
// most: a paste still arriving is waited for, a stalled one is not.
func pollPaste(ctx context.Context, wr agentWriter, agent, target string, wait, most time.Duration, ok func(agentScreen) bool) bool {
	start := time.Now()
	deadline, last := start.Add(wait), ""
	for {
		if screen, err := wr.Capture(ctx, target); err == nil {
			sc := readAgentScreen(agent, screen)
			if ok(sc) {
				return true
			}
			if sc.draft != last {
				last = sc.draft
				grown := time.Now().Add(agentConfirmWait)
				if limit := start.Add(most); grown.After(limit) {
					grown = limit
				}
				if grown.After(deadline) {
					deadline = grown
				}
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(agentPollEvery):
		}
	}
}

type promptResponse struct {
	Prompt *AgentPrompt `json:"prompt"`
	// Activity: the agent's working line, null when it shows none
	Activity *AgentActivity `json:"activity"`
	// Suggestion: the message Claude Code proposes in its empty input box
	Suggestion string `json:"suggestion,omitempty"`
	// SuggestionCut: Suggestion is only the start Claude Code could fit in a
	// narrow pane, to show but not to take as the message
	SuggestionCut bool `json:"suggestionCut,omitempty"`
	// Queued: the messages the agent holds in its queue, oldest first
	Queued []string `json:"queued,omitempty"`
}

func (a *agentAPI) handlePrompt(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	// A read, but a cross-site page has no reason to start one (with
	// --no-auth it would make the server read the transcript for nothing).
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !requireAgentRead(w, r) {
		return
	}
	wr, ok := a.writer(w)
	if !ok {
		return
	}
	paneID := r.PathValue("id")
	s, err := a.session(paneID)
	if errors.Is(err, errNoAgentSession) {
		if st, ok := a.startingSession(paneID); ok {
			a.startingPrompt(w, r, paneID, wr, st)
			return
		}
	}
	if err == nil && !agentTakesInput(s.Agent) {
		err = errAgentUnsupported
	}
	if err != nil {
		a.agentError(w, "agent session", err)
		return
	}
	if s.Agent == "opencode" {
		read, err := readOpencodePrompt(s)
		if err != nil {
			log.Printf("opencode prompt: %v", err)
		}
		jsonOK(w, promptResponse{Prompt: a.opencodePromptOf(paneID, s, read, isViewOnly(r)), Activity: read.activity})
		return
	}
	screen, err := a.input.captures.do(paneID+"\x00"+s.Target, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
		defer cancel()
		return wr.Capture(ctx, s.Target)
	})
	if err != nil {
		a.agentError(w, "capture", err)
		return
	}
	sc := withWriting(r, readAgentScreen(s.Agent, screen), s.Agent == "claude" && s.Status == "working")
	// A snapshot read after this one goes by this screen, not by an older check.
	a.menus.correct(paneID, sc.prompt.screenOnly())
	// A question held for Claude Code's hook: its card comes from the
	// request's JSON, unless the screen shows another dialog (a tool's
	// permission, the folder's trust, a held message) the card would hide. A question just
	// answered through the hook is no card while Claude Code still draws it.
	if !hidesHook(sc.prompt) {
		if p := a.claudeHookPrompt(paneID, s, isViewOnly(r)); p != nil {
			jsonOK(w, promptResponse{Prompt: p, Activity: sc.activity, Suggestion: sc.suggestion, SuggestionCut: sc.suggestionCut, Queued: sc.queued})
			return
		}
		if sc.prompt != nil && a.claudeHook.justDecided(paneID) {
			sc.prompt = nil
		}
	}
	if isViewOnly(r) {
		jsonOK(w, promptResponse{Prompt: viewPrompt(sc), Activity: sc.activity, Suggestion: sc.suggestion, SuggestionCut: sc.suggestionCut, Queued: sc.queued})
		return
	}
	jsonOK(w, promptResponse{Prompt: heldFor(r, a.promptOf(paneID, s, sc)), Activity: sc.activity, Suggestion: sc.suggestion, SuggestionCut: sc.suggestionCut, Queued: sc.queued})
}

// startingPrompt answers the prompt route for an agent still starting: only
// a trust dialog on its screen is a card; anything else is no dialog, and no
// activity, suggestion or queue is read for it.
func (a *agentAPI) startingPrompt(w http.ResponseWriter, r *http.Request, paneID string, wr agentWriter, s AgentSession) {
	screen, err := a.input.captures.do(paneID+"\x00"+s.Target, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
		defer cancel()
		return wr.Capture(ctx, s.Target)
	})
	if err != nil {
		a.agentError(w, "capture", err)
		return
	}
	sc := readAgentScreen(s.Agent, screen)
	if sc.prompt == nil || sc.prompt.Kind != "trust" {
		a.input.answered(paneID, "")
		jsonOK(w, promptResponse{})
		return
	}
	if isViewOnly(r) {
		jsonOK(w, promptResponse{Prompt: viewPrompt(sc)})
		return
	}
	jsonOK(w, promptResponse{Prompt: a.promptOf(paneID, s, sc)})
}

// errShellFromCLI refuses a message from the CLI that the agent would run as
// a shell command.
var errShellFromCLI = fail(http.StatusForbidden, "shell_refused", "a message sent from the CLI never starts with \"!\": the agent would run it as a shell command")

// cliRequest: r comes from the CLI rather than a browser: over the local
// socket, with Basic auth (the CLI's sign-in over TCP; a browser has a
// session by then), or from another Termote forwarding its own CLI's
// request over the bridge.
func cliRequest(r *http.Request) bool {
	auth, _ := authFrom(r.Context())
	return isLocalSocket(r.Context()) || auth.Kind == authBasic || (auth.Kind == authMachine && !browserOrigin(auth.OriginAuth))
}

// cliAuditBy names who sent a CLI request in an audit line: the socket
// (its peer pid goes beside it), else how it signed in; another Termote
// with how the request signed in there (machine:socket, its CLI).
func cliAuditBy(r *http.Request) string {
	if isLocalSocket(r.Context()) {
		return "socket"
	}
	auth, _ := authFrom(r.Context())
	if auth.Kind == authMachine && auth.OriginAuth != "" {
		return "machine:" + auth.OriginAuth
	}
	return auditBy(auth)
}

// shellEscape: the first text of parts that is not blank starts with "!",
// after any blank: Claude Code, Codex and OpenCode each run such a line as a
// shell command. Images that come before it do not count: an agent may drop
// their placeholders from the line before it looks for the "!".
func shellEscape(parts []string) bool {
	for _, p := range parts {
		if t := strings.TrimLeftFunc(p, unicode.IsSpace); t != "" {
			return strings.HasPrefix(t, "!")
		}
	}
	return false
}

// hidesHook: the screen's dialog goes before a question held for Claude
// Code's hook, which cannot be that dialog.
func hidesHook(p *AgentPrompt) bool {
	return p != nil && (p.Kind == "permission" || p.Kind == "trust" || p.heldMessage)
}

// viewPrompt is the card a view-only client gets for a screen's dialog.
func viewPrompt(sc agentScreen) *AgentPrompt {
	if sc.prompt == nil {
		return nil
	}
	return viewCard(*sc.prompt)
}

// viewCard is p as a view-only client gets it: no promptId, nothing recorded
// about it, and none of the text that can hold the tool's input (the command,
// the file and its new content): no body, no options (their labels and details
// can name a command, and the view-only client shows none), a form's fields by
// title only, no title read off the dialog's text rather than its header, and
// a row of question tabs only on a question: in any other dialog that row can
// be a wrapped row of the command or the file. The client reads that input
// nowhere else, and the card is read for any pane, not only those its stream
// can show. It still sees that the agent waits and on what kind of question.
func viewCard(p AgentPrompt) *AgentPrompt {
	p.PromptID = ""
	p.Body = ""
	p.Held = nil
	p.Options = nil
	p.FreeText = nil
	if p.textTitle {
		p.Title = ""
	}
	if p.Kind != "select" && p.Kind != "multiselect" {
		p.Steps = nil
	}
	if len(p.Fields) > 0 {
		fields := make([]PromptField, len(p.Fields))
		for i, f := range p.Fields {
			fields[i] = PromptField{Key: f.Key, Type: f.Type, Title: f.Title}
		}
		p.Fields = fields
	}
	return &p
}

// promptOf turns a screen's dialog into the card the client gets.
func (a *agentAPI) promptOf(paneID string, s AgentSession, sc agentScreen) *AgentPrompt {
	if sc.prompt == nil {
		a.input.answered(paneID, "") // the screen left the dialog
		return nil
	}
	p := *sc.prompt
	if s.DialogsReadOnly && p.Kind != "trust" {
		// Never answerable here: the card says to answer in the terminal
		// instead of waiting for a status that never comes.
		p.Kind, p.Options = "unsupported", nil
	}
	if p.Kind != "unsupported" && statusAllows(s, &p) && !a.input.answered(paneID, sc.sig) {
		p.PromptID = a.input.issuePrompt(paneID, s, sc.sig, p)
	}
	return &p
}

func (a *agentAPI) handleAnswer(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	wr, ok := a.writer(w)
	if !ok {
		return
	}
	var body struct {
		PromptID string          `json:"promptId"`
		Choice   json.RawMessage `json:"choice"`
		// Delegated: answer under a grant the user gave (agent_delegate.go);
		// the server picks the option. The CLI's alone: this machine's, or
		// that of the Termote that reaches it (originCLI).
		Delegated bool `json:"delegated"`
		// Via: viaNotification for an answer picked in a system
		// notification (the desktop app). It only narrows what may be
		// chosen (notificationMayChoose).
		Via string `json:"via"`
	}
	// An OpenCode form's answer holds every field at once.
	if !decodeJSONMax(w, r, &body, agentAnswerBody) {
		return
	}
	socket := isLocalSocket(r.Context())
	cli := cliRequest(r)
	if body.Delegated && ((!socket && !originCLI(r)) || (len(body.Choice) > 0 && string(body.Choice) != "null")) {
		jsonErrorCode(w, "invalid_request", "only termote agents answers under a grant, and names no option", http.StatusBadRequest)
		return
	}
	notification, ok := viaOf(body.Via)
	if !ok {
		a.writeFailure(w, errInvalidVia)
		return
	}
	if notification && body.Delegated {
		jsonErrorCode(w, "invalid_request", "an answer from a notification is never one under a grant", http.StatusBadRequest)
		return
	}
	paneID := r.PathValue("id")
	// A typed answer takes up to one poll per key; once text is typed, the
	// key that submits it must follow even if the client goes away.
	work := 12*agentConfirmWait + muxTimeout
	holdForLock(w)
	unlock, err := a.lockPaneFor(r.Context(), paneID, work, true)
	if err != nil {
		a.writeFailure(w, err)
		return
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), work)
	defer cancel()
	choice := body.Choice
	var d delegation
	if body.Delegated {
		if d, err = a.delegatedAnswer(ctx, wr, paneID, body.PromptID); err != nil {
			a.writeFailure(w, heldFailure(r, err))
			return
		}
		choice = json.RawMessage(strconv.Itoa(d.yes))
	}
	var rec *promptRecord
	err = a.answer(ctx, wr, paneID, body.PromptID, choice, answerer{cli: cli, notification: notification, deliver: mayDeliver(r)}, &rec)
	// Refused or not: a key may have changed the screen, and a refusal says
	// the dialog kept is not the one there.
	a.screenAnswered(paneID)
	// Once the key is sent the answer may take effect even when the dialog
	// was not seen to close: the use and the audit line are written then
	// too, with whether it closed.
	var f *agentFailure
	if err == nil || (errors.As(err, &f) && f.keySent) {
		confirmed := err == nil
		via := cliAuditBy(r)
		peer := localPeerPID(r.Context())
		if body.Delegated {
			a.recordDelegation(paneID, d, confirmed, via, peer)
		}
		// Every answer to a trust dialog or a held message is logged,
		// whoever sent it.
		if rec != nil && ((cli && rec.prompt.Kind == "permission") || rec.prompt.Kind == "trust" || rec.prompt.Kind == "held") {
			auditf("dialog_answer", "pane", paneID, "agent", rec.session.Agent, "dialog", rec.prompt.Title,
				"option", optionLabel(rec.prompt, choice), "delegated", body.Delegated, "grant", d.grantID,
				"confirmed", confirmed, "by", via, "peer_pid", peer)
		}
		// Every answer from a notification: the option by its number,
		// never the dialog's title or the option's label.
		if rec != nil && notification {
			auditf("notification_answer", "pane", paneID, "agent", rec.session.Agent, "kind", rec.prompt.Kind,
				"option", optionIndex(choice), "confirmed", confirmed, "by", via, "origin", viaNotification)
		}
	}
	if err != nil {
		a.writeFailure(w, heldFailure(r, err))
		return
	}
	// The screen moved on from the dialog answered: whatever shows blocked
	// next (the next question, a new dialog) is a new dialog for a wait.
	a.activity.leftDialog(paneID, rec != nil && staysInDialog(rec.prompt, choice))
	w.WriteHeader(http.StatusNoContent)
}

// browserOrigin: a request another Termote forwards came from a browser
// there (signed in with the password or a paired device, or with no sign-in
// at all), not from its CLI; an older Termote names no CLI origin, so it
// counts as one.
func browserOrigin(origin string) bool {
	return origin == "password" || origin == "device" || origin == "none"
}

// signedInBrowserOrigin: a request another Termote forwards came from a
// browser signed in there with the password or a paired device; never its
// CLI, Basic auth, a server without sign-in or an older Termote that names
// no origin.
func signedInBrowserOrigin(origin string) bool {
	return origin == "password" || origin == "device"
}

// errDialogOpen: a dialog is on the screen where a message would go.
var errDialogOpen = fail(http.StatusConflict, "input_not_ready", "a dialog is open")

// errBlockedOn refuses a message to an agent that waits on dialog p: 409
// agent_blocked with the dialog as a view-only client gets it (viewCard: its
// kind and title, no option and no id), so the caller can name it; nil p
// (the screen did not show it) leaves the dialog out.
func errBlockedOn(p *AgentPrompt) error {
	f := fail(http.StatusConflict, "agent_blocked", "the agent waits for an answer to a dialog")
	if p != nil {
		f.prompt = viewCard(*p)
	}
	return f
}

// blockedOn is errBlockedOn for an agent whose status says it waits on a
// dialog, read off its screen.
func (a *agentAPI) blockedOn(ctx context.Context, wr agentWriter, s AgentSession) error {
	screen, err := wr.Capture(ctx, s.Target)
	if err != nil {
		return errBlockedOn(nil)
	}
	return errBlockedOn(readAgentScreen(s.Agent, screen).prompt)
}

// errAnswerAlwaysRefused: the CLI, or another Termote's CLI, chose an option
// of a permission dialog or a menu that would stop it from asking again.
var errAnswerAlwaysRefused = fail(http.StatusForbidden, "answer_always_refused",
	"an option that stops a dialog from asking again is never chosen from the command line; ask the user")

// errAnswerDialogCut: the CLI, or another Termote's CLI, chose an option
// other than a refusal on a card that may not hold all its dialog asks.
var errAnswerDialogCut = fail(http.StatusForbidden, "answer_dialog_cut",
	"the dialog is not shown whole, so only a refusal is chosen from the command line; ask the user to read and answer it in the terminal")

// errAnswerTrustRefused: the CLI, or another Termote's CLI, chose an option
// of a trust dialog that trusts the folder or the hooks.
var errAnswerTrustRefused = fail(http.StatusForbidden, "answer_always_refused",
	"an option that trusts a folder or hooks is never chosen from the command line; ask the user")

// grantsChoice: choice names an option of p that grants trust.
func grantsChoice(p AgentPrompt, choice json.RawMessage) bool {
	var n int
	if json.Unmarshal(choice, &n) != nil {
		return false
	}
	for _, o := range p.Options {
		if o.Index == n {
			return o.Grants
		}
	}
	return false
}

// statusAllows: a trust dialog opens as the agent starts, before its status
// can say so (Claude Code has written no session file yet, and Codex on tmux
// never reports a dialog), so its shape on the screen alone makes it
// answerable: the footer is the last row, so no composer is under it. A
// Claude Code menu (AgentPrompt.menu) leaves its status idle or done, so its
// shape decides too: a rule at column 0 over it, which nothing the model
// prints draws, and its own rows down to the box or the last row. A held
// message leaves its status so too, and has no composer under it. Every
// other dialog also needs the status (dialogStatus).
func statusAllows(s AgentSession, p *AgentPrompt) bool {
	return p.Kind == "trust" || p.Kind == "held" || dialogStatus(s) || (p.menu && claudeAtRest(s))
}

// claudeAtRest: Claude Code's status says its turn is over (idle or done).
func claudeAtRest(s AgentSession) bool {
	return s.Agent == "claude" && (s.Status == "idle" || s.Status == "done")
}

// menuStopsChoice: choice names an option of menu p that stops it asking
// again (menuStopsAsking).
func menuStopsChoice(p AgentPrompt, choice json.RawMessage) bool {
	if !p.menu {
		return false
	}
	var n int
	if json.Unmarshal(choice, &n) != nil {
		return false
	}
	for _, o := range p.Options {
		if o.Index == n {
			return menuStopsAsking(o.Label)
		}
	}
	return false
}

// cliYesRe: the first option of a permission dialog that allows this once
// (Claude Code "Yes", Codex "Yes, proceed (y)", OpenCode "Yes, once").
var cliYesRe = regexp.MustCompile(`^Yes(, (proceed|once))?( \([a-z]\))?$`)

// cliMayChoose reports whether the CLI may answer permission dialog p with
// choice: cancel, an option that refuses ("No", "No, and tell …"), or the
// first option when it plainly allows this once. Every other option is one
// that allows more (always, for the project, a mode for the session), or
// one not known for sure.
func cliMayChoose(p AgentPrompt, choice json.RawMessage) bool {
	var name string
	if json.Unmarshal(choice, &name) == nil {
		return name == "cancel"
	}
	var n int
	if json.Unmarshal(choice, &n) != nil {
		return false
	}
	for i, o := range p.Options {
		if o.Index != n {
			continue
		}
		label := strings.TrimSpace(o.Label)
		return noLabel(label) || (i == 0 && cliYesRe.MatchString(label))
	}
	return false
}

// cutChoice: choice picks an option of p, a permission card cut (Cut), that
// is not a refusal: whoever answers from the command line has not seen all it
// allows. A held message, always marked cut, has its own rule (deliversChoice).
func cutChoice(p AgentPrompt, choice json.RawMessage) bool {
	var n int
	if p.Kind != "permission" || !p.Cut || json.Unmarshal(choice, &n) != nil {
		return false
	}
	return slices.ContainsFunc(p.Options, func(o PromptOption) bool {
		return o.Index == n && !noLabel(strings.TrimSpace(o.Label))
	})
}

// noLabel: an option that refuses ("No", "No, and tell …").
func noLabel(label string) bool {
	return label == "No" || strings.HasPrefix(label, "No,") || strings.HasPrefix(label, "No ")
}

// viaNotification is the "via" of an answer or a message from a system
// notification (the desktop app). The field only narrows what the request
// may do, so it is taken on every transport without a check of who sent it:
// a client that leaves it out has no more than the PWA has.
const viaNotification = "notification"

var errInvalidVia = fail(http.StatusBadRequest, "invalid_request", `via is "notification" or left out`)

// errAnswerNotAllowed: an answer from a notification other than a single
// option of a permission dialog or a one-question choice.
var errAnswerNotAllowed = fail(http.StatusForbidden, "answer_not_allowed",
	"this answer is never sent from a notification; answer in the pane")

// errShellFromNotification refuses a reply from a notification that the
// agent would run as a shell command.
var errShellFromNotification = fail(http.StatusForbidden, "shell_refused",
	"a reply from a notification never starts with \"!\": the agent would run it as a shell command")

// viaOf reads a request's "via": notification reports viaNotification, ok
// is false for any other value than that or none.
func viaOf(via string) (notification, ok bool) {
	return via == viaNotification, via == "" || via == viaNotification
}

// oneQuestion: a tab row, if any, holds only the question's own tab and
// Submit, with the question's open, so a digit answers that question. The
// Submit tab open sends answers picked in the terminal, which a
// notification does not show.
func oneQuestion(steps []PromptStep) bool {
	return len(steps) == 0 || (len(steps) == 2 && steps[1].Label == "Submit" && !submitOpen(steps))
}

// notificationMayChoose reports why choice is not one a system notification
// may send for p, nil when it is: one option by its number, of a permission
// dialog or a question with one tab, and of those only what the CLI may
// choose (cliMayChoose, grantsChoice, menuStopsChoice). Never a trust dialog, a form, a
// multiSelect, a wizard or its Submit tab, cancel, a tab, typed text, the free-text option or
// "Chat about this"; on a card cut (Cut) only a refusal, as the user has not
// seen all it allows.
func notificationMayChoose(p AgentPrompt, choice json.RawMessage) error {
	if (p.Kind != "permission" && p.Kind != "select") || len(p.Fields) > 0 || !oneQuestion(p.Steps) {
		return errAnswerNotAllowed
	}
	var n int
	if json.Unmarshal(choice, &n) != nil {
		return errAnswerNotAllowed
	}
	if p.FreeText != nil && p.FreeText.Index == n {
		return errAnswerNotAllowed
	}
	i := slices.IndexFunc(p.Options, func(o PromptOption) bool { return o.Index == n })
	if i < 0 {
		return nil // not an option: refused as invalid_choice where it is read
	}
	label := strings.TrimSpace(p.Options[i].Label)
	switch {
	case label == "Chat about this":
		return errAnswerNotAllowed
	case p.Kind == "permission" && !cliMayChoose(p, choice), menuStopsChoice(p, choice):
		return errAnswerAlwaysRefused
	case p.Options[i].Grants:
		return errAnswerTrustRefused
	case p.Cut && !noLabel(label):
		return errAnswerNotAllowed
	}
	return nil
}

// optionIndex is the number of the option choice names, for the audit log
// (0 when it names none).
func optionIndex(choice json.RawMessage) int {
	var n int
	json.Unmarshal(choice, &n)
	return n
}

// optionLabel is the label of the option choice names, for the audit log.
func optionLabel(p AgentPrompt, choice json.RawMessage) string {
	var n int
	if json.Unmarshal(choice, &n) == nil {
		for _, o := range p.Options {
			if o.Index == n {
				return o.Label
			}
		}
	}
	return string(choice)
}

// answerer is what is known of who sent an answer. cli: the CLI or another
// Termote (cliMayChoose). notification: it was picked in a system
// notification (notificationMayChoose); kept apart from cli, whose audit line
// names the dialog and the option. deliver: it may deliver a held message
// (mayDeliver).
type answerer struct{ cli, notification, deliver bool }

// answer answers the dialog promptID names with choice; out, when not nil,
// gets the dialog's record once it is taken.
func (a *agentAPI) answer(ctx context.Context, wr agentWriter, paneID, promptID string, choice json.RawMessage, by answerer, out **promptRecord) error {
	var key, text, decision string
	var answer map[string]any
	var held claudeHookChoice
	step := -1
	typed := false
	rec, err := a.input.consumePrompt(paneID, promptID, func(r *promptRecord) error {
		// Checked first, for a question held for Claude Code's hook too, so
		// a refused answer leaves the id to answer with.
		if by.notification {
			if err := notificationMayChoose(r.prompt, choice); err != nil {
				return err
			}
		}
		if r.prompt.claudeHeld != nil {
			var err error
			held, err = claudeHookChoiceOf(r.prompt, choice)
			return err
		}
		// The CLI (and another Termote over the bridge) never picks an
		// option that stops a permission dialog from asking again.
		if by.cli && r.prompt.Kind == "permission" && !cliMayChoose(r.prompt, choice) {
			return errAnswerAlwaysRefused
		}
		// Nor any but a refusal while the dialog is not shown whole.
		if by.cli && cutChoice(r.prompt, choice) {
			return errAnswerDialogCut
		}
		// Nor one that stops a menu from asking again ("Don't show again").
		if by.cli && menuStopsChoice(r.prompt, choice) {
			return errAnswerAlwaysRefused
		}
		// Only the user's browser delivers a held message.
		if !by.deliver && deliversChoice(r.prompt, choice) {
			return errAnswerDeliverRefused
		}
		// Nor one that trusts a folder or its hooks.
		if by.cli && grantsChoice(r.prompt, choice) {
			return errAnswerTrustRefused
		}
		if r.session.Agent == "opencode" {
			var err error
			decision, answer, err = opencodeChoice(r.prompt, choice)
			return err
		}
		key = choiceKey(r.prompt, choice)
		if key == "" {
			step = choiceStep(r.prompt, choice)
		}
		if key == "" && step < 0 {
			var err error
			if text, typed, err = choiceText(r.prompt, choice); typed || err != nil {
				return err
			}
			return fail(http.StatusBadRequest, "invalid_choice", "choice is not one of the options")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if out != nil {
		*out = rec
	}
	if rec.prompt.claudeHeld != nil {
		return a.answerClaudeHeld(ctx, wr, paneID, rec, held)
	}
	s, err := sessionNowFor(ctx, wr, paneID, rec.prompt.Kind == "trust")
	if err != nil {
		return err
	}
	if !sameAgent(s, rec.session) {
		return errTargetChanged
	}
	if s.Agent == "opencode" {
		return a.answerOpencode(ctx, paneID, s, rec, decision, answer)
	}
	if s.InMode {
		return fail(http.StatusConflict, "input_not_ready", "the pane is in copy mode")
	}
	screen, err := wr.Capture(ctx, s.Target)
	if err != nil {
		return err
	}
	sc := readAgentScreen(s.Agent, screen)
	// A typed answer also needs the free-text option ready now: the
	// signature leaves out the pointer, which a multiSelect tab moves from.
	if sc.prompt == nil || sc.sig != rec.sig || sc.prompt.Kind == "unsupported" || !statusAllows(s, sc.prompt) || (typed && sc.prompt.FreeText == nil) {
		f := fail(http.StatusConflict, "prompt_changed", "the screen changed; check the dialog again")
		f.prompt = a.promptOf(paneID, s, sc)
		return f
	}
	// From here the dialog counts as answered: no new id is issued for it
	// until the screen moves on, so a second device cannot answer the
	// dialog that follows in its place.
	a.input.markAnswered(paneID, rec.sig)
	if step >= 0 {
		return a.moveToStep(ctx, wr, paneID, s, rec, step)
	}
	if typed {
		return a.typeAnswer(ctx, wr, paneID, s, rec, sc, text)
	}
	closeFrom := rec.sig
	if n, err := strconv.Atoi(key); err == nil && rec.prompt.arrowSelect {
		// A trust dialog: Up or Down one row at a time, each seen on the
		// screen, then Enter on the option.
		for at := sc.prompt.pointer; at != n; {
			arrow := "Down"
			if n < at {
				arrow, at = "Up", at-1
			} else {
				at++
			}
			moved, err := a.movePointer(ctx, wr, paneID, s, rec, arrow, func(p *AgentPrompt) bool { return p.pointer == at })
			if err != nil {
				return err
			}
			closeFrom = moved
		}
		key = "Enter"
	} else if n, err := strconv.Atoi(key); err == nil && rec.prompt.moveThenEnter {
		// A question with previews: the digit moves the pointer, then Enter
		// picks the option, once the screen shows the pointer on it.
		if sc.prompt.pointer != n {
			moved, err := a.movePointer(ctx, wr, paneID, s, rec, key, func(p *AgentPrompt) bool { return p.pointer == n })
			if err != nil {
				return err
			}
			closeFrom = moved
		}
		key = "Enter"
	} else if key == "Right" && rec.prompt.submitRow {
		// A single multiSelect question: Right moves the pointer to its
		// Submit row, then Enter sends the ticks.
		if !sc.prompt.onSubmitRow {
			moved, err := a.movePointer(ctx, wr, paneID, s, rec, key, func(p *AgentPrompt) bool { return p.onSubmitRow })
			if err != nil {
				return err
			}
			closeFrom = moved
		}
		key = "Enter"
	}
	if err := wr.SendKeySequence(ctx, s.Target, []string{key}); err != nil {
		return err
	}
	closed := pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool { return sc.sig != closeFrom })
	if !closed {
		f := fail(http.StatusBadGateway, "answer_not_confirmed", "the key was sent but the dialog is still open")
		if rec.prompt.Kind == "held" {
			f = errHeldSameDialog()
		}
		f.keySent = true
		return f
	}
	return nil
}

// movePointer sends a key that moves the pointer (an option's digit on a
// question with previews, an arrow on a trust dialog, Right to the Submit row
// of a single multiSelect question) and waits for the pointer to be where on
// says, on the same question. It
// returns the signature of that screen. Enter follows without another
// read: a pointer moved in the terminal within that poll interval would get
// the Enter, a window as small as the one between any check and its key.
func (a *agentAPI) movePointer(ctx context.Context, wr agentWriter, paneID string, s AgentSession, rec *promptRecord, key string, on func(*AgentPrompt) bool) (string, error) {
	if err := wr.SendKeySequence(ctx, s.Target, []string{key}); err != nil {
		return "", err
	}
	var next agentScreen
	moved := pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool {
		next = sc
		return sc.prompt != nil && on(sc.prompt)
	})
	if !moved || !sameQuestion(next.prompt, &rec.prompt) {
		f := fail(http.StatusConflict, "prompt_changed", "the screen changed; check the dialog again")
		if !moved && next.prompt != nil && sameQuestion(next.prompt, &rec.prompt) {
			f = fail(http.StatusBadGateway, "answer_not_confirmed", "the pointer did not move to that option")
		}
		f.prompt = a.promptOf(paneID, s, next)
		return "", f
	}
	a.input.markAnswered(paneID, next.sig)
	return next.sig, nil
}

// sameQuestion: the same question, by its title, text, tabs and options.
func sameQuestion(a, b *AgentPrompt) bool {
	if a == nil || a.Kind != b.Kind || a.Title != b.Title || a.Body != b.Body || !sameTabs(a.Steps, b.Steps) || len(a.Options) != len(b.Options) {
		return false
	}
	for i := range a.Options {
		if a.Options[i].Index != b.Options[i].Index || a.Options[i].Label != b.Options[i].Label {
			return false
		}
	}
	return true
}

// moveToStep opens another tab of a wizard one arrow at a time. After each
// key the screen must show the same wizard (its tabs by label: one that asks
// the very same questions again in between is not told apart) with the next
// tab open, and a tab the arrow passes must be one this code reads (not one
// with text being typed); anything else stops before the next key and
// answers with the dialog on screen. The pane's lock is held throughout.
func (a *agentAPI) moveToStep(ctx context.Context, wr agentWriter, paneID string, s AgentSession, rec *promptRecord, target int) error {
	cur := currentStep(rec.prompt.Steps)
	key, dir := "Right", 1
	if target < cur {
		key, dir = "Left", -1
	}
	prev := rec.sig
	for cur != target {
		if err := wr.SendKeySequence(ctx, s.Target, []string{key}); err != nil {
			return err
		}
		var next agentScreen
		moved := pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool {
			next = sc
			return sc.sig != prev
		})
		if !moved {
			f := fail(http.StatusBadGateway, "step_not_confirmed", "the tab did not change")
			f.prompt = a.promptOf(paneID, s, next)
			return f
		}
		cur += dir
		passing := cur != target && next.prompt != nil && next.prompt.Kind == "unsupported"
		if next.prompt == nil || passing || !sameTabs(next.prompt.Steps, rec.prompt.Steps) || currentStep(next.prompt.Steps) != cur {
			f := fail(http.StatusConflict, "prompt_changed", "the screen changed; check the dialog again")
			f.prompt = a.promptOf(paneID, s, next)
			return f
		}
		if cur != target {
			a.input.markAnswered(paneID, next.sig)
		}
		prev = next.sig
	}
	return nil
}

// sameTabs: the same wizard, its tabs read by label (moving across a
// multiSelect tab can mark it answered).
func sameTabs(a, b []PromptStep) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Label != b[i].Label {
			return false
		}
	}
	return true
}

// dialogStatus: the agent's own status must say a dialog is open; the screen
// alone is not enough. Claude Code: where its status is known from its
// session file (tmux, PID set), it must say blocked. Codex: herdr reports it
// blocked; on tmux its rollout records no approval request, so it never is
// (DialogsReadOnly).
func dialogStatus(s AgentSession) bool {
	switch s.Agent {
	case "claude":
		return s.PID == 0 || s.Status == "blocked"
	case "codex":
		return s.Status == "blocked"
	}
	return false
}

// choiceKey is the key for a choice: an option's number, "cancel" for
// Escape, or "next" for Right on a multiSelect tab (it leaves the tab with
// the options ticked). Anything else is "".
func choiceKey(p AgentPrompt, choice json.RawMessage) string {
	var name string
	if json.Unmarshal(choice, &name) == nil {
		switch {
		case name == "cancel":
			return "Escape"
		case name == "next" && p.Kind == "multiselect":
			return "Right"
		}
		return ""
	}
	var n int
	if json.Unmarshal(choice, &n) != nil {
		return ""
	}
	for _, o := range p.Options {
		if o.Index == n {
			return strconv.Itoa(n)
		}
	}
	return ""
}

// staysInDialog reports a choice that leaves p's dialog open: a tick of a
// multi-choice question or the text typed into it, any answer but the last
// tab's of a wizard, or a held question left to the terminal, which shows it.
// "Chat about this" closes the dialog from any tab. What the pane is blocked on
// next is then the same dialog.
func staysInDialog(p AgentPrompt, choice json.RawMessage) bool {
	if p.claudeHeld != nil {
		c, err := claudeHookChoiceOf(p, choice)
		return err == nil && (c.cancel || c.toggle > 0)
	}
	key := choiceKey(p, choice)
	n, err := strconv.Atoi(key)
	if key == "Escape" || err == nil && optionLabel(p, choice) == "Chat about this" {
		return false
	}
	if len(p.Steps) >= 2 && currentStep(p.Steps) != len(p.Steps)-1 && (p.Kind == "multiselect" || !oneQuestion(p.Steps)) {
		return true
	}
	_, typed, _ := choiceText(p, choice)
	return p.Kind == "multiselect" && (n > 0 || typed)
}

// choiceStep is the tab a choice {"step": n} opens: another tab of the
// wizard on screen. Anything else is -1.
func choiceStep(p AgentPrompt, choice json.RawMessage) int {
	var c struct {
		Step *int `json:"step"`
	}
	if json.Unmarshal(choice, &c) != nil || c.Step == nil || !wholeTabs(p.Steps) {
		return -1
	}
	if n := *c.Step; n >= 0 && n < len(p.Steps) && n != currentStep(p.Steps) {
		return n
	}
	return -1
}

// choiceText is the text of a choice {"text": "..."}: typed reports a
// choice of that shape, err why it is refused. The text is refused whole,
// never cut or cleaned: a control character (a newline included) or more
// than agentMaxFreeText bytes is not sent at all.
func choiceText(p AgentPrompt, choice json.RawMessage) (text string, typed bool, err error) {
	var c struct {
		Text *string `json:"text"`
	}
	if json.Unmarshal(choice, &c) != nil || c.Text == nil {
		return "", false, nil
	}
	text = *c.Text
	switch {
	case p.FreeText == nil:
		return "", true, fail(http.StatusBadRequest, "invalid_choice", "this question takes no typed answer")
	case len(text) > agentMaxFreeText:
		return "", true, errFreeTooLong
	case strings.TrimSpace(text) == "":
		return "", true, fail(http.StatusBadRequest, "invalid_text", "text is empty")
	case strings.IndexFunc(text, unicode.IsControl) >= 0:
		return "", true, fail(http.StatusBadRequest, "invalid_text", "text has a control character")
	}
	return text, true, nil
}

// typeAnswer answers a question with text typed into its free-text option,
// one key at a time, each followed by a read of the screen:
//
//  1. the pointer onto the option: its digit on a single-choice question,
//     Down a row at a time on a multiSelect tab (a digit there toggles it);
//  2. the text, pasted once the option shows its placeholder under the
//     pointer;
//  3. once the option shows the text: Enter on a single-choice question,
//     which picks it; Up on a multiSelect tab, which leaves the text ticked
//     and the tab answerable again.
//
// Escape is never sent: inside the option it leaves the whole dialog. Any
// read that does not show the step's effect on the same question stops
// before the next key and answers with the dialog on screen.
func (a *agentAPI) typeAnswer(ctx context.Context, wr agentWriter, paneID string, s AgentSession, rec *promptRecord, sc agentScreen, text string) error {
	want := rec.prompt.free
	multi := rec.prompt.Kind == "multiselect"
	var next agentScreen
	// step sends key and waits for ok on the same question. A screen
	// reached on the way (hold) gets no promptId while it shows.
	step := func(key string, ok func(*AgentPrompt) bool, missed string, hold bool) error {
		if err := wr.SendKeySequence(ctx, s.Target, []string{key}); err != nil {
			return err
		}
		done := pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool {
			next = sc
			return sameFreeQuestion(sc.prompt, &rec.prompt) && ok(sc.prompt)
		})
		if done {
			if hold {
				a.input.markAnswered(paneID, next.sig)
			}
			return nil
		}
		f := fail(http.StatusConflict, "prompt_changed", "the screen changed; check the dialog again")
		if sameFreeQuestion(next.prompt, &rec.prompt) {
			f = fail(http.StatusBadGateway, "answer_not_confirmed", missed)
		}
		f.prompt = a.promptOf(paneID, s, next)
		return f
	}
	inField := func(p *AgentPrompt) bool { return p.pointer == want.index && p.free.empty }
	if multi {
		for row := sc.prompt.pointer + 1; row <= want.index; row++ {
			at := row
			if err := step("Down", func(p *AgentPrompt) bool {
				return p.pointer == at && (at < want.index || inField(p))
			}, "the pointer did not move to the free-text option", true); err != nil {
				return err
			}
		}
	} else if err := step(strconv.Itoa(want.index), inField, "the pointer did not move to the free-text option", true); err != nil {
		return err
	}
	// The same process and session, still on the dialog, right before the
	// text; the same again before the key that submits it.
	still := func() bool {
		now, err := sessionNow(ctx, wr, paneID)
		return err == nil && sameAgent(now, s) && !now.InMode && dialogStatus(now)
	}
	if !still() {
		return errTargetChanged
	}
	if err := wr.Paste(ctx, s.Target, text); err != nil {
		return err
	}
	// The text itself, rows joined, spaces aside: not a token standing for
	// a paste, which would be the text submitted.
	strip := func(s string) string { return strings.Join(strings.Fields(s), "") }
	shows := func(p *AgentPrompt) bool {
		return !p.free.empty && strip(p.free.value) == strip(text) && (!multi || p.free.checked)
	}
	shown := pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool {
		next = sc
		return sameFreeQuestion(sc.prompt, &rec.prompt) && sc.prompt.pointer == want.index && shows(sc.prompt)
	})
	if !shown {
		f := fail(http.StatusBadGateway, "text_not_confirmed", "the text did not show in the free-text option; check it in the terminal")
		f.prompt = a.promptOf(paneID, s, next)
		return f
	}
	a.input.markAnswered(paneID, next.sig)
	if !still() {
		return fail(http.StatusBadGateway, "text_not_confirmed", "the text is in the free-text option but was not submitted")
	}
	if multi {
		// Up leaves the option, onto the tab the card answers again.
		return step("Up", func(p *AgentPrompt) bool { return p.pointer == want.index-1 && shows(p) },
			"the text is ticked but the pointer is still in it", false)
	}
	typedSig := next.sig
	if err := wr.SendKeySequence(ctx, s.Target, []string{"Enter"}); err != nil {
		return err
	}
	if !pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool { return sc.sig != typedSig }) {
		f := fail(http.StatusBadGateway, "answer_not_confirmed", "Enter was sent but the dialog is still open")
		f.keySent = true
		return f
	}
	return nil
}

// sameFreeQuestion: the question a typed answer was meant for, by its title,
// text, tabs and free-text option. The options themselves are not compared:
// with the pointer on the free-text option the card has none.
func sameFreeQuestion(a, b *AgentPrompt) bool {
	return a != nil && a.Title == b.Title && a.Body == b.Body && sameTabs(a.Steps, b.Steps) && a.free.index == b.free.index
}

// writeFailure answers a refused write; other errors go through muxError.
func (a *agentAPI) writeFailure(w http.ResponseWriter, err error) {
	var f *agentFailure
	if !errors.As(err, &f) {
		a.agentError(w, "agent write", err)
		return
	}
	body := map[string]any{"error": f.msg, "code": f.code}
	if f.prompt != nil || f.code == "prompt_changed" {
		body["prompt"] = f.prompt
	}
	if f.limit > 0 {
		body["limit"] = f.limit
	}
	if len(f.images) > 0 {
		body["images"] = f.images
	}
	if f.reason != "" {
		body["reason"] = f.reason
	}
	if f.draft != "" {
		body["draft"] = f.draft
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(f.status)
	json.NewEncoder(w).Encode(body)
}
