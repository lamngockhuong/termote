package main

import (
	"context"
	"log"
	"net/http"
)

var errStartingNotCodex = fail(http.StatusConflict, "input_not_ready", "the agent is starting")

// startingSend types the first message of a Codex that has no session yet.
// Codex opens its rollout, so the server sees a session, only once it takes
// a first message, and where `agents start` cannot hand it a prompt (Windows,
// PowerShell) nothing else can give it one. The pane's agent is read fresh
// (sessionNowFor) and must be the same starting Codex, PID and start time,
// at the screen check, right before the paste and right before the Enter;
// a session made since is session_changed, for the client to send as usual.
// Only an empty composer takes the text, as one paste: a dialog (hooks to
// review, an update to take) would take it as its answer, a draft is the
// user's.
func (a *agentAPI) startingSend(ctx context.Context, wr agentWriter, paneID, text string) error {
	read := func() (AgentSession, error) {
		s, err := sessionNowFor(ctx, wr, paneID, true)
		switch {
		case err != nil:
			return AgentSession{}, err
		case !s.Starting:
			return AgentSession{}, errSessionChanged
		case s.Agent != "codex":
			return AgentSession{}, errStartingNotCodex
		case s.InMode:
			return AgentSession{}, fail(http.StatusConflict, "input_not_ready", "the pane is in copy mode")
		}
		return s, nil
	}
	s, err := read()
	if err != nil {
		return err
	}
	screenNow := func() (agentScreen, error) {
		screen, err := wr.Capture(ctx, s.Target)
		if err != nil {
			return agentScreen{}, err
		}
		return readAgentScreen(s.Agent, screen), nil
	}
	sc, err := screenNow()
	if err != nil {
		return err
	}
	switch {
	case sc.prompt != nil:
		return errDialogOpen
	case sc.input == inputDraft:
		f := fail(http.StatusConflict, "input_has_draft", "the input box already holds a draft")
		f.draft = draftPreview(sc.draft)
		return f
	case sc.input != inputEmpty || sc.working:
		return fail(http.StatusConflict, "input_not_ready", "the screen is not the input box")
	}
	same := func() bool {
		now, err := read()
		return err == nil && sameAgent(now, s)
	}
	// Read again right before the paste: an agent that exited since leaves a
	// shell, which runs each line of the text; a dialog that opened takes it.
	if !same() {
		return errSessionChanged
	}
	if sc, err = screenNow(); err != nil {
		return err
	}
	if sc.prompt != nil || sc.input != inputEmpty {
		return errDialogOpen
	}
	if err := wr.Paste(ctx, s.Target, text); err != nil {
		return err
	}
	wait := pasteConfirmWait(wr, s.Agent, text)
	most := wait
	if slowPaste(wr, s.Agent) {
		most = pasteGrowMost(text)
	}
	if !pollPaste(ctx, wr, s.Agent, s.Target, wait, most, func(sc agentScreen) bool {
		return sc.input == inputDraft && draftShows(sc.draft, text)
	}) {
		return fail(http.StatusConflict, "paste_not_confirmed", "the pasted text did not show in the input box")
	}
	if !same() {
		return fail(http.StatusBadGateway, "delivered_not_submitted", "the text is in the input box but was not submitted")
	}
	if err := wr.SendKeySequence(ctx, s.Target, []string{"Enter"}); err != nil {
		log.Printf("agent message: Enter: %v", err)
		return fail(http.StatusBadGateway, "delivered_not_submitted", "the text was pasted but not submitted")
	}
	if !pollScreen(ctx, wr, s.Agent, s.Target, func(sc agentScreen) bool { return sc.input != inputDraft }) {
		return fail(http.StatusBadGateway, "delivered_not_submitted", "the text was pasted but not submitted")
	}
	return nil
}
