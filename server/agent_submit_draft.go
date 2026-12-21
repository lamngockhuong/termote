package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
)

// POST /api/mux/panes/{id}/agent/submit-draft submits the draft the user
// typed in the agent's input box, as Enter does in its terminal: the
// composer's "Send it" on an input_has_draft refusal. It goes only to the
// session the caller saw (its cursor), idle, with no dialog on the screen
// (Enter is a dialog's "confirm"), and only while the box still holds the
// draft the refusal showed (draftPreview of it equal to the body's draft): a
// box that changed since gets nothing, draft_changed. The CLI never submits
// the user's draft. It answers once the box shows empty or the agent works.

// agentSubmitDraftBody bounds the request: a cursor and a draft of at most
// draftPreviewMax runes.
const agentSubmitDraftBody = 4 << 10

var (
	errDraftChanged = fail(http.StatusConflict, "draft_changed", "the input box no longer holds that draft")
	errDraftFromCLI = fail(http.StatusForbidden, "draft_cli_refused", "the CLI never submits the user's draft")
	errDraftNotSent = fail(http.StatusBadGateway, "draft_not_submitted", "Enter was sent but the draft was not seen submitted")
	agentSubmitWork = muxTimeout + 2*agentConfirmWait
)

func (a *agentAPI) handleSubmitDraft(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	if cliRequest(r) {
		a.writeFailure(w, errDraftFromCLI)
		return
	}
	wr, ok := a.writer(w)
	if !ok {
		return
	}
	var body struct {
		Cursor string `json:"cursor"`
		Draft  string `json:"draft"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, agentSubmitDraftBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "invalid JSON body"))
		return
	}
	if body.Cursor == "" || body.Draft == "" {
		a.writeFailure(w, fail(http.StatusBadRequest, "invalid_request", "cursor and draft are required"))
		return
	}
	c, ok := decodeCursor(body.Cursor)
	if !ok {
		a.writeFailure(w, errSessionChanged)
		return
	}
	holdForLock(w)
	paneID := r.PathValue("id")
	unlock, err := a.lockPane(r.Context(), paneID, agentSubmitWork)
	if err != nil {
		a.writeFailure(w, err)
		return
	}
	defer unlock()
	// Once Enter goes, the request finishes even if the client goes away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), agentSubmitWork)
	defer cancel()
	if err := a.submitDraft(ctx, wr, paneID, c.Session, body.Draft); err != nil {
		a.writeFailure(w, err)
		return
	}
	a.follower.follow(paneID)
	w.WriteHeader(http.StatusNoContent)
}

// submitDraft sends Enter to the box of session in paneID, under the pane's
// lock, when it holds draft (as draftPreview shows it). Every refusal sends
// nothing.
func (a *agentAPI) submitDraft(ctx context.Context, wr agentWriter, paneID, session, draft string) error {
	s, err := sessionNow(ctx, wr, paneID)
	if err != nil {
		return err
	}
	if s.ID != session {
		return errSessionChanged
	}
	// OpenCode's messages go through its service: it has no box to hold one
	if s.Agent == "opencode" {
		return fail(http.StatusConflict, "input_not_ready", "this agent has no input box in the terminal")
	}
	if err := agentReady(s, false); err != nil {
		return err
	}
	screen, err := wr.Capture(ctx, s.Target)
	if err != nil {
		return err
	}
	sc := readAgentScreen(s.Agent, screen)
	input, shown := shownDraft(sc)
	switch {
	case sc.prompt != nil:
		return errDialogOpen
	case sc.working:
		return fail(http.StatusConflict, "input_not_ready", "the agent is working")
	case input != inputDraft || draftPreview(shown) != draft:
		return errDraftChanged
	}
	// The same agent still, right before the key: the capture took time.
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
	if err := wr.SendKeySequence(ctx, s.Target, []string{"Enter"}); err != nil {
		log.Printf("agent submit draft: %v", err)
		return errDraftNotSent
	}
	if !pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool { return sc.input == inputEmpty || sc.working }) {
		return errDraftNotSent
	}
	return nil
}
