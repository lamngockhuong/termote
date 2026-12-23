package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// POST /api/mux/panes/{id}/agent/interrupt ends the turn an agent is
// running, as Esc does in its terminal: Claude Code and Codex get one Escape,
// OpenCode is interrupted through its service, never with a key. Only the
// session the caller saw (its cursor) is interrupted, only while it works and
// shows no dialog: Escape is a dialog's "cancel", and the route never answers
// one. Claude Code gets it only while its screen shows the working line, or,
// with none (2.1.353 streaming a reply), while the reply over the input box
// grows between two captures: a turn whose answer is written and that waits
// on background agents is busy in its session file, and Escape stops nothing
// there. It answers once the
// key is sent; the caller follows the status.

// agentInterruptBody bounds the request: a cursor and nothing else.
const agentInterruptBody = 1 << 10

// agentInterruptGap is how long a pane takes no second interrupt: a second
// Escape soon after the first opens Claude Code's rewind and Codex's
// backtrack instead of interrupting anything.
var agentInterruptGap = 3 * time.Second

// agentStreamWait is how long apart the two captures that show a reply
// growing are taken, for a Claude Code turn with no working line.
var agentStreamWait = 800 * time.Millisecond

var (
	errAgentNotWorking = fail(http.StatusConflict, "agent_not_working", "the agent is not working")
	errAgentBlocked    = fail(http.StatusConflict, "agent_blocked", "the agent waits for an answer to a dialog")
	// errAgentNoTurn: Claude Code's session says busy, but its screen
	// shows no working line, only an answer written and a turn waiting on
	// background agents, which Esc does not stop.
	errAgentNoTurn       = fail(http.StatusConflict, "agent_no_turn", "no working line on its screen: it may only wait for background work, or this Claude Code version draws it differently; look at the pane")
	errInterruptPending  = fail(http.StatusConflict, "interrupt_pending", "the agent was just interrupted")
	agentInterruptWork   = muxTimeout + agentConfirmWait
	agentInterruptLastMu sync.Mutex
	// agentInterruptLast: when each pane (by its backend address) was last
	// interrupted.
	agentInterruptLast = map[string]time.Time{}
)

// interruptRecent records an interrupt of target now, or reports that one
// was made within agentInterruptGap.
func interruptRecent(target string, now time.Time) bool {
	agentInterruptLastMu.Lock()
	defer agentInterruptLastMu.Unlock()
	for t, at := range agentInterruptLast {
		if now.Sub(at) >= agentInterruptGap {
			delete(agentInterruptLast, t)
		}
	}
	if _, ok := agentInterruptLast[target]; ok {
		return true
	}
	agentInterruptLast[target] = now
	return false
}

// forgetInterrupt drops the record of an interrupt that was not made.
func forgetInterrupt(target string) {
	agentInterruptLastMu.Lock()
	defer agentInterruptLastMu.Unlock()
	delete(agentInterruptLast, target)
}

func (a *agentAPI) handleInterrupt(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	wr, ok := a.writer(w)
	if !ok {
		return
	}
	var body struct {
		Cursor string `json:"cursor"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, agentInterruptBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "invalid JSON body"))
		return
	}
	if body.Cursor == "" {
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "cursor is required"))
		return
	}
	// A cursor the server cannot verify was issued before a restart: the
	// client reloads the conversation, as for a changed session.
	c, ok := decodeCursor(body.Cursor)
	if !ok {
		a.writeFailure(w, errSessionChanged)
		return
	}
	holdForLock(w)
	paneID := r.PathValue("id")
	unlock, err := a.lockPane(r.Context(), paneID, agentInterruptWork)
	if err != nil {
		a.writeFailure(w, err)
		return
	}
	defer unlock()
	// Once a key goes, the request finishes even if the client goes away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), agentInterruptWork)
	defer cancel()
	if err := a.interrupt(ctx, wr, paneID, c.Session); err != nil {
		a.writeFailure(w, err)
		return
	}
	a.checkedPaneStopped(paneID)
	w.WriteHeader(http.StatusNoContent)
}

// interrupt ends the turn of session in paneID, under the pane's lock. Every
// refusal sends nothing.
func (a *agentAPI) interrupt(ctx context.Context, wr agentWriter, paneID, session string) error {
	s, err := sessionNow(ctx, wr, paneID)
	if err != nil {
		return err
	}
	if s.ID != session {
		return errSessionChanged
	}
	if s.Agent == "opencode" {
		return a.interruptOpencode(ctx, s)
	}
	if s.InMode {
		return fail(http.StatusConflict, "input_not_ready", "the pane is in copy mode")
	}
	if s.Status == "blocked" {
		return errAgentBlocked
	}
	screen, err := wr.Capture(ctx, s.Target)
	if err != nil {
		return err
	}
	sc := readAgentScreen(s.Agent, screen)
	switch {
	case sc.prompt != nil:
		return errAgentBlocked
	case !agentWorking(s, sc):
		return errAgentNotWorking
	case s.Agent == "claude" && sc.activity != nil && sc.activity.Background != "":
		// Escape goes only to a turn the screen shows running: with its
		// answer written and only background agents left, Claude Code
		// stays busy and Escape changes nothing.
		return errAgentNoTurn
	case s.Agent == "claude" && sc.activity == nil:
		// No working line: Claude Code 2.1.353 draws none under a reply it
		// streams, but an idle screen after a short turn looks the same.
		if err := claudeReplyGrowing(ctx, wr, s, sc); err != nil {
			return err
		}
	}
	// The same agent still, right before the key: the capture took time.
	now, err := sessionNow(ctx, wr, paneID)
	if err != nil {
		return err
	}
	if !sameAgent(now, s) {
		return errSessionChanged
	}
	if now.InMode {
		return fail(http.StatusConflict, "input_not_ready", "the pane is in copy mode")
	}
	if interruptRecent(s.Target, time.Now()) {
		return errInterruptPending
	}
	if err := wr.SendKeySequence(ctx, s.Target, []string{"Escape"}); err != nil {
		forgetInterrupt(s.Target)
		return err
	}
	return nil
}

// claudeReplyGrowing accepts a Claude Code turn whose screen shows no working
// line (sc, captured once) only while its status says it works and the reply
// right over the input box changes between that capture and a second one
// agentStreamWait later: 2.1.353 streams a reply with nothing under it, and
// an idle screen after a short turn, where no end line is drawn, shows the
// same reply standing still. A working line back on the second capture is
// enough as well. Anything else is errAgentNoTurn: the route never answers
// 204 for a turn that already ended.
func claudeReplyGrowing(ctx context.Context, wr agentWriter, s AgentSession, sc agentScreen) error {
	if s.Status != "working" || len(sc.lineless) == 0 {
		return errAgentNoTurn
	}
	first := claudeReplyLineless(aboveRecap(sc.lineless))
	if first == "" {
		return errAgentNoTurn
	}
	t := time.NewTimer(agentStreamWait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
	}
	screen, err := wr.Capture(ctx, s.Target)
	if err != nil {
		return err
	}
	again := readAgentScreen(s.Agent, screen)
	switch {
	case again.prompt != nil:
		return errAgentBlocked
	case again.activity != nil && again.activity.Background == "":
		return nil
	case again.activity != nil || len(again.lineless) == 0:
		return errAgentNoTurn
	}
	if next := claudeReplyLineless(aboveRecap(again.lineless)); next == "" || !replyGrew(first, next) {
		return errAgentNoTurn
	}
	return nil
}

// replyEndRunes is how much of a reply's end replyGrew compares.
const replyEndRunes = 64

// replyGrew says whether the reply next (the second capture) grew past
// first: streaming adds text at the end. Only the text counts, never its
// rows (replyText): a reply that only moved, rewrapped at another width (a
// resized pane), scrolled, or cut to a shorter tail under a taller input
// box, keeps its end, and a table redrawn with its cells wrapped otherwise
// keeps its characters.
func replyGrew(first, next string) bool {
	a, b := replyText(first), replyText(next)
	if len(b) > len(a) && slices.Equal(b[:len(a)], a) {
		return true // text added after all of first, whatever it repeats
	}
	if sameEnd(a, b) {
		return false
	}
	// A table at the end of both, redrawn at another width (a resized pane
	// is the only thing that lays a table out again): no character added,
	// its top rows maybe scrolled off, after text that ends the same. At
	// the same width the table did not move, so a changed end is a row
	// streamed.
	headA, tableA := splitTrailingTable(first)
	headB, tableB := splitTrailingTable(next)
	if tableA == "" || tableB == "" || tableWidth(tableA) == tableWidth(tableB) {
		return true
	}
	return !runesWithin(replyText(tableB), replyText(tableA)) || !sameEnd(replyText(headA), replyText(headB))
}

// sameEnd: a and b end with the same replyEndRunes runes, or the shorter
// of them: a tail cut shorter still ends the same.
func sameEnd(a, b []rune) bool {
	n := min(len(a), len(b), replyEndRunes)
	return slices.Equal(a[len(a)-n:], b[len(b)-n:])
}

// splitTrailingTable cuts s's last table off it: the rows at its end, blank
// ones past over, that draw a table's cells or borders.
func splitTrailingTable(s string) (head, table string) {
	rows := strings.Split(strings.TrimRight(s, " \n"), "\n")
	i := len(rows)
	for i > 0 && strings.ContainsAny(rows[i-1], "│┃┌┐└┘├┤┬┴┼─━") {
		i--
	}
	return strings.Join(rows[:i], "\n"), strings.Join(rows[i:], "\n")
}

// tableWidth is the width of a table's widest row.
func tableWidth(table string) int {
	w := 0
	for row := range strings.SplitSeq(table, "\n") {
		w = max(w, utf8.RuneCountInString(strings.TrimRight(row, " ")))
	}
	return w
}

// runesWithin says whether b holds no rune more times than a does.
func runesWithin(b, a []rune) bool {
	count := make(map[rune]int, len(a))
	for _, r := range a {
		count[r]++
	}
	for _, r := range b {
		if count[r]--; count[r] < 0 {
			return false
		}
	}
	return true
}

// replyText is s's runes without whitespace, box drawing (a table redrawn
// at another width) or the "…" that marks a cut head.
func replyText(s string) []rune {
	s = strings.TrimPrefix(s, "…")
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if unicode.IsSpace(r) || (r >= 0x2500 && r <= 0x257F) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// interruptOpencode interrupts s through OpenCode's own service, which says
// whether a turn ran.
func (a *agentAPI) interruptOpencode(ctx context.Context, s AgentSession) error {
	if s.Status == "blocked" {
		return errAgentBlocked
	}
	if !isOpencodeSessionID(s.ID) {
		return errAgentNotWorking
	}
	if interruptRecent(s.Target, time.Now()) {
		return errInterruptPending
	}
	c, err := opencodeConnect()
	if err != nil {
		forgetInterrupt(s.Target)
		return errOpencodeNoReply
	}
	ctx, cancel := context.WithTimeout(ctx, opencodeWriteTimeout)
	defer cancel()
	var res struct {
		Interrupted *bool `json:"interrupted"`
		Data        struct {
			Interrupted *bool `json:"interrupted"`
		} `json:"data"`
	}
	if err := c.write(ctx, http.MethodPost, "/api/session/"+s.ID+"/interrupt", nil, &res); err != nil {
		forgetInterrupt(s.Target)
		if !errors.Is(err, errOpencodeUnavailable) {
			log.Printf("opencode interrupt: %v", err)
		}
		return errOpencodeNoReply
	}
	done := res.Interrupted
	if done == nil {
		done = res.Data.Interrupted
	}
	if done != nil && !*done {
		forgetInterrupt(s.Target)
		return errAgentNotWorking
	}
	opencodeActive.forgetPrefix("")
	return nil
}
