package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The card of a question held for Claude Code's hook (claude_hook.go): built
// only from the request's JSON, never from the screen, and answered through
// the hook instead of keys. One question keeps the cards the screen reader
// gives (select, multiselect), so `termote agents answer <pane> <n>` works
// the same; several questions are one form.

// claudeHookTypeLabel is the typed row's label, as the terminal shows it.
const claudeHookTypeLabel = "Type something else"

var (
	errPromptAnsweredElsewhere = fail(http.StatusConflict, "prompt_answered_elsewhere",
		"this question was answered in the terminal")
	errClaudeHookExpired = fail(http.StatusConflict, "prompt_expired", "this dialog was already answered or has expired")
)

// claudeHookCard is the card of h.
func claudeHookCard(h *claudeHeld) AgentPrompt {
	if len(h.questions) == 1 {
		q := h.questions[0]
		p := AgentPrompt{Kind: "select", Title: q.Header, Body: q.Question, Hook: true, claudeHeld: h}
		if p.Title == "" {
			p.Title, p.Body = q.Question, ""
		}
		if q.MultiSelect {
			p.Kind = "multiselect"
		}
		for i, o := range q.Options {
			opt := PromptOption{Index: i + 1, Label: o.Label, Detail: o.Description, Preview: o.Preview}
			if q.MultiSelect {
				opt.Checked = h.checked[i]
			}
			p.Options = append(p.Options, opt)
		}
		p.FreeText = &PromptFreeText{Index: len(q.Options) + 1, Label: claudeHookTypeLabel}
		return p
	}
	var titles []string
	p := AgentPrompt{Kind: "form", Hook: true, claudeHeld: h}
	for i, q := range h.questions {
		f := PromptField{Key: fmt.Sprintf("q%d", i), Type: "string", Title: q.Header, Description: q.Question,
			Required: true, Custom: true, Notes: true}
		if f.Title == "" {
			f.Title, f.Description = q.Question, ""
		}
		titles = append(titles, f.Title)
		if q.MultiSelect {
			f.Type = "multiselect"
		}
		for _, o := range q.Options {
			f.Options = append(f.Options, FieldOption{Value: o.Label, Label: o.Label, Detail: o.Description, Preview: o.Preview})
		}
		p.Fields = append(p.Fields, f)
	}
	p.Title = strings.Join(titles, " · ")
	return p
}

// heldQuestion is the question held for pane as a card, without a promptId,
// and its signature; ok is false when there is none (see claudeHookPrompt).
func (a *agentAPI) heldQuestion(paneID string, s AgentSession) (p AgentPrompt, sig string, ok bool) {
	if a.claudeHook == nil || s.Agent != "claude" {
		return p, "", false
	}
	h := a.claudeHook.current(paneID, s.ID)
	if h == nil || !dialogStatus(s) {
		return p, "", false
	}
	a.claudeHook.mu.Lock()
	defer a.claudeHook.mu.Unlock()
	return claudeHookCard(h), h.state(), true
}

// claudeHookPrompt is the card of the question held for pane, nil when none
// is: the pane's session must still be the request's and its status say a
// dialog is open (dialogStatus). A view-only client gets it as viewCard
// makes it.
func (a *agentAPI) claudeHookPrompt(paneID string, s AgentSession, viewOnly bool) *AgentPrompt {
	p, sig, ok := a.heldQuestion(paneID, s)
	if !ok {
		return nil
	}
	if viewOnly {
		return viewCard(p)
	}
	if !a.input.answered(paneID, sig) {
		p.PromptID = a.input.issuePrompt(paneID, s, sig, p)
	}
	return &p
}

// claudeHookChoice is a client's answer to a held question's card.
type claudeHookChoice struct {
	cancel  bool
	toggle  int // a multiSelect option's index (1-based), ticked or not
	answers []claudeAnswer
}

var errInvalidChoice = fail(http.StatusBadRequest, "invalid_choice", "choice is not one of the options")

// claudeHookChoiceOf checks choice against p, a held question's card:
//
//   - "cancel": the card lets the question go; it is answered in the terminal;
//   - one question: an option's number, or {"text": "..."}; on a
//     multiSelect one a number ticks or unticks its option, "next" sends the
//     ticks and {"text": "..."} sends them with the text;
//   - a form: {"answer": {"q0": "<label or text>" | ["<label or text>", ...]},
//     "notes": {"q0": "..."}}, every question answered.
func claudeHookChoiceOf(p AgentPrompt, choice json.RawMessage) (claudeHookChoice, error) {
	h := p.claudeHeld
	var name string
	if json.Unmarshal(choice, &name) == nil && name == "cancel" {
		return claudeHookChoice{cancel: true}, nil
	}
	if p.Kind == "form" {
		return claudeHookFormChoice(h, choice)
	}
	q := h.questions[0]
	var n int
	if json.Unmarshal(choice, &n) == nil {
		if n < 1 || n > len(q.Options) {
			return claudeHookChoice{}, errInvalidChoice
		}
		if q.MultiSelect {
			return claudeHookChoice{toggle: n}, nil
		}
		return claudeHookChoice{answers: []claudeAnswer{{picked: []int{n - 1}}}}, nil
	}
	// The ticks the card showed: its promptId is that state's.
	ticked := func() []int {
		var out []int
		for i, o := range p.Options {
			if o.Checked {
				out = append(out, i)
			}
		}
		return out
	}
	if q.MultiSelect && name == "next" {
		picked := ticked()
		if len(picked) == 0 {
			return claudeHookChoice{}, fail(http.StatusBadRequest, "invalid_choice", "no option is ticked")
		}
		return claudeHookChoice{answers: []claudeAnswer{{picked: picked}}}, nil
	}
	var c struct {
		Text *string `json:"text"`
	}
	if json.Unmarshal(choice, &c) != nil || c.Text == nil {
		return claudeHookChoice{}, errInvalidChoice
	}
	if err := claudeHookTypedOK(*c.Text); err != nil {
		return claudeHookChoice{}, err
	}
	a := claudeAnswer{typed: *c.Text}
	if q.MultiSelect {
		a.picked = ticked()
	}
	return claudeHookChoice{answers: []claudeAnswer{a}}, nil
}

// claudeHookFormChoice reads a form's answer: each value an option's label
// or typed text (one at most per question), a note within the typed text's
// bounds.
func claudeHookFormChoice(h *claudeHeld, choice json.RawMessage) (claudeHookChoice, error) {
	var c struct {
		Answer map[string]json.RawMessage `json:"answer"`
		Notes  map[string]string          `json:"notes"`
	}
	if json.Unmarshal(choice, &c) != nil || c.Answer == nil || len(c.Answer) > len(h.questions) || len(c.Notes) > len(h.questions) {
		return claudeHookChoice{}, errInvalidChoice
	}
	out := claudeHookChoice{answers: make([]claudeAnswer, len(h.questions))}
	for i, q := range h.questions {
		key := fmt.Sprintf("q%d", i)
		raw, ok := c.Answer[key]
		if !ok {
			return claudeHookChoice{}, fail(http.StatusBadRequest, "invalid_choice", "a question has no answer")
		}
		var values []string
		if q.MultiSelect {
			if json.Unmarshal(raw, &values) != nil || len(values) == 0 || len(values) > len(q.Options)+1 {
				return claudeHookChoice{}, errInvalidChoice
			}
		} else {
			var v string
			if json.Unmarshal(raw, &v) != nil {
				return claudeHookChoice{}, errInvalidChoice
			}
			values = []string{v}
		}
		a := &out.answers[i]
		for _, v := range values {
			if n := slices.IndexFunc(q.Options, func(o claudeQuestionOption) bool { return o.Label == v }); n >= 0 {
				if !slices.Contains(a.picked, n) {
					a.picked = append(a.picked, n)
				}
				continue
			}
			if a.typed != "" {
				return claudeHookChoice{}, errInvalidChoice
			}
			if err := claudeHookTypedOK(v); err != nil {
				return claudeHookChoice{}, err
			}
			a.typed = v
		}
		slices.Sort(a.picked)
		if note, ok := c.Notes[key]; ok && note != "" {
			if err := claudeHookTypedOK(note); err != nil {
				return claudeHookChoice{}, err
			}
			a.note = note
		}
	}
	for k := range c.Notes {
		if _, ok := c.Answer[k]; !ok {
			return claudeHookChoice{}, errInvalidChoice
		}
	}
	return out, nil
}

// answerClaudeHeld answers rec, a held question's card, with c: through the
// hook, once the pane still runs the request's session. A request released
// before is answered elsewhere (a PostToolUse reported its answers) or
// gone; the PostToolUse that follows an answer confirms it was ours.
func (a *agentAPI) answerClaudeHeld(ctx context.Context, wr agentWriter, paneID string, rec *promptRecord, c claudeHookChoice) error {
	h := rec.prompt.claudeHeld
	gone := func() error {
		if _, ok := a.claudeHook.tomb(paneID, h.session, h.key); ok {
			return errPromptAnsweredElsewhere
		}
		return errClaudeHookExpired
	}
	if a.claudeHook.byID(paneID, h.id) == nil {
		return gone()
	}
	s, err := sessionNow(ctx, wr, paneID)
	if err != nil {
		return err
	}
	if s.Agent != "claude" || s.ID != h.session {
		a.claudeHook.release(h)
		return errTargetChanged
	}
	switch {
	case c.cancel:
		a.claudeHook.release(h)
		a.input.markAnswered(paneID, rec.sig)
		return nil
	case c.toggle > 0:
		if !a.claudeHook.update(h, func(h *claudeHeld) { h.checked[c.toggle-1] = !h.checked[c.toggle-1] }) {
			return gone()
		}
		// Another client's id for the ticks before reads them wrong.
		a.input.dropPrompts(paneID, rec.sig)
		return nil
	}
	out, err := claudeHookDecision(h, c.answers)
	if err != nil {
		return err
	}
	w, ok := a.claudeHook.decide(h, out)
	if !ok {
		return gone()
	}
	a.input.markAnswered(paneID, rec.sig)
	defer a.claudeHook.stopWaiting(w)
	t := time.NewTimer(agentConfirmWait)
	defer t.Stop()
	select {
	case answers := <-w.answers:
		if answers != claudeAnswersKey(out) {
			return errPromptAnsweredElsewhere
		}
	case <-t.C:
		// Given to the hook; Claude Code reports it at its own pace.
	case <-ctx.Done():
	}
	return nil
}
