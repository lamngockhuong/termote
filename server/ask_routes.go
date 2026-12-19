package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// /api/mux/asks: the agents' questions for the user (ask_store.go). Only
// termote agents, over the local socket, adds, closes or marks one reported;
// the asker is the pane named in the body, whose agent the server looks up
// itself (never a key or an identity from the request). A full client reads
// them and answers or dismisses one: the server records it first, then
// types a fixed English message into the input box of the agent that asked,
// checked under the pane's lock as sendCI checks a job's agent; what it
// could not type now the deliverer types later (ask_deliver.go). A review
// ask is answered or dismissed by the user only (canGrant): never the local
// socket, Basic auth or another Termote's CLI, so an agent never approves
// its own files. A view-only client sees how many wait and their ids, never
// their text.
//
// The machine proxy forwards the list, an answer and a dismissal only
// (machine_proxy.go): another Termote's browser answers or dismisses
// through its Machines, never its CLI.

var (
	errAskBusy        = &codedError{"ask_busy", "an answer to the question is being sent", http.StatusConflict}
	errAskNoAgent     = &codedError{"ask_no_agent", "the orchestrator that asked no longer runs in its pane", http.StatusConflict}
	errAskBrowserOnly = &codedError{"ask_browser_only", "another Termote answers a question from a browser only", http.StatusForbidden}
	errReviewUserOnly = &codedError{"review_ask_user_only", "only the user, in a signed-in browser, answers or dismisses a review", http.StatusForbidden}
)

// askReservations holds the ids of the asks a write is in flight for: an
// answer being sent, or a close. A second one is ask_busy.
type askReservations struct {
	mu  sync.Mutex
	ids map[string]bool
}

// take reserves id, or reports that it is taken; release frees it.
func (r *askReservations) take(id string) (release func(), ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ids[id] {
		return nil, false
	}
	if r.ids == nil {
		r.ids = map[string]bool{}
	}
	r.ids[id] = true
	return func() {
		r.mu.Lock()
		delete(r.ids, id)
		r.mu.Unlock()
	}, true
}

// askLive is whether the orchestrator that asked still runs in its pane.
type askLive struct {
	// Status: running, or gone (the pane runs no agent, or another one).
	Status string `json:"status"`
	PaneID string `json:"paneId,omitempty"`
	Ref    string `json:"ref,omitempty"`
}

// askView is an ask as a full client reads it: for an open one, whether its
// orchestrator still runs; the title of its job, if any.
type askView struct {
	ask
	Live     *askLive `json:"live,omitempty"`
	JobTitle string   `json:"jobTitle,omitempty"`
	// MachineLabel: the label of the machine its job is on.
	MachineLabel string `json:"machineLabel,omitempty"`
}

// askBrief is an open ask as a view-only client reads it: never its text,
// its choices, its answer or who asked.
type askBrief struct {
	ID      string    `json:"id"`
	State   string    `json:"state"`
	Job     string    `json:"job,omitempty"`
	Created time.Time `json:"created"`
}

type askInput struct {
	Pane    string   `json:"pane"`
	Text    string   `json:"text"`
	Choices []string `json:"choices"`
	Job     string   `json:"job"`
	// Machine: the id of the machine Job is on (termote agents ask add
	// --job <machine>::<id>).
	Machine string `json:"machine"`
	Answer  string `json:"answer"`
	// Review: the files of the job's worktree a review ask names.
	Review []string `json:"review"`
}

type askDismissInput struct {
	Updated string `json:"updated"`
}

type askAnswerInput struct {
	Updated string  `json:"updated"`
	Choice  *int    `json:"choice"`
	Text    *string `json:"text"`
}

func (a *agentAPI) registerAskRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/mux/asks", a.handleAsks)
	mux.HandleFunc("/api/mux/asks/{id}/close", a.handleAskClose)
	mux.HandleFunc("/api/mux/asks/{id}/reported", a.handleAskReported)
	mux.HandleFunc("/api/mux/asks/{id}/answer", a.handleAskAnswer)
	mux.HandleFunc("/api/mux/asks/{id}/dismiss", a.handleAskDismiss)
	a.registerAskFileRoutes(mux)
}

func (a *agentAPI) handleAsks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if msg := crossSiteRejection(a.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		if a.jobs == nil {
			writeJobError(w, errJobsUnavailable)
			return
		}
		a.listAsks(w, r)
	case http.MethodPost:
		in, ok := a.askSocketWrite(w, r)
		if !ok {
			return
		}
		a.addAskRoute(w, r, in)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// askSocketWrite checks a write only termote agents makes: the write role,
// the local socket, the body, the ledger.
func (a *agentAPI) askSocketWrite(w http.ResponseWriter, r *http.Request) (askInput, bool) {
	var in askInput
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return in, false
	}
	if !isLocalSocket(r.Context()) {
		jsonErrorCode(w, "socket_only", "only termote agents adds, closes or reports a question", http.StatusForbidden)
		return in, false
	}
	if !decodeAskBody(w, r, &in) {
		return in, false
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return in, false
	}
	return in, true
}

// askOrchestrator is the agent pane runs now, the orchestrator writing, and
// gives its open asks that agent (repinAsks): after a /clear or a resume it
// still gets the PWA's answers.
func (a *agentAPI) askOrchestrator(pane string) (jobAgent, error) {
	ag, err := a.jobAgentFor(pane)
	if err != nil {
		return jobAgent{}, err
	}
	return ag, a.jobs.repinAsks(ag.Key, ag)
}

func (a *agentAPI) addAskRoute(w http.ResponseWriter, r *http.Request, in askInput) {
	review := in.Review != nil
	if review && strings.TrimSpace(in.Text) == "" {
		in.Text = "Review these files."
	}
	text, err := validAskText(in.Text)
	if err != nil {
		writeJobError(w, err)
		return
	}
	choices, err := validAskChoices(in.Choices)
	if err != nil {
		writeJobError(w, err)
		return
	}
	if in.Job != "" && !validTemplateID(in.Job) {
		writeJobError(w, invalidAsk("no unfinished job of this pane has that id"))
		return
	}
	if in.Machine != "" && (!machineIDRe.MatchString(in.Machine) || in.Job == "") {
		writeJobError(w, invalidAsk("a machine's job is named by the machine's id and the job's"))
		return
	}
	ag, err := a.askOrchestrator(in.Pane)
	if err != nil {
		writeJobError(w, err)
		return
	}
	q := ask{Text: text, Choices: choices, Job: in.Job, Machine: in.Machine, CreatedBy: ag.Key, Agent: ag}
	dir := ""
	if review {
		if len(choices) > 0 {
			writeJobError(w, invalidAsk("a review's choices are the server's: Approve or Request changes"))
			return
		}
		if in.Job == "" || in.Machine != "" {
			writeJobError(w, invalidAsk("a review is about a job of this server: name it"))
			return
		}
		files, hashes, d, err := a.checkReviewFiles(in.Job, in.Review)
		if err != nil {
			writeJobError(w, err)
			return
		}
		q.Kind, q.Files, q.Hashes, q.Choices, dir = askReview, files, hashes, slices.Clone(reviewChoices), d
	}
	q, err = a.jobs.addAsk(q, dir)
	if err != nil {
		writeJobError(w, err)
		return
	}
	// Who asked, never what: any process of the user's can reach the
	// socket and name the orchestrator's pane, as it can agents send there.
	auditf("ask_added", "ask", q.ID, "pane", ag.PaneID, "peer_pid", localPeerPID(r.Context()), "kind", askKindName(q.Kind), "files", strconv.Itoa(len(q.Files)))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{"ask": a.viewAsk(q)})
}

// askKindName is an ask's kind for the audit line.
func askKindName(kind string) string {
	if kind == "" {
		return "question"
	}
	return kind
}

// listAsks answers every ask to a full client, or only the open ones with
// ?state=open (the PWA shows nothing else, and polls), with delivery=1 also
// those answered or dismissed whose delivery is pending or given up on (the
// PWA shows how it goes); the open ones' ids to a view-only one. A pane named by termote agents (ask list) is the
// orchestrator's, whose asks get its agent now.
func (a *agentAPI) listAsks(w http.ResponseWriter, r *http.Request) {
	openOnly := false
	switch r.URL.Query().Get("state") {
	case "":
	case askOpen:
		openOnly = true
	default:
		writeJobError(w, invalidAsk("state can only be open"))
		return
	}
	if pane := r.URL.Query().Get("pane"); pane != "" && isLocalSocket(r.Context()) {
		// A list never fails for it: the asks are read as they are.
		if _, err := a.askOrchestrator(pane); err != nil {
			log.Printf("asks: repin for %s: %v", pane, err)
		}
	}
	list, readOnly := a.jobs.asksList()
	if isViewOnly(r) {
		brief := []askBrief{}
		for _, q := range list {
			if q.State == askOpen {
				brief = append(brief, askBrief{ID: q.ID, State: q.State, Job: q.Job, Created: q.Created})
			}
		}
		jsonOK(w, map[string]any{"asks": brief, "readOnly": true})
		return
	}
	withDelivery := r.URL.Query().Get("delivery") == "1"
	snap, _ := a.activity.lastSnapshot()
	jobs, _ := a.jobs.jobs()
	out := make([]askView, 0, len(list))
	for _, q := range list {
		if openOnly && q.State != askOpen && !(withDelivery && askOnItsWay(q, a.jobs.now())) {
			continue
		}
		out = append(out, a.askViewIn(snap, jobs, q))
	}
	// canReview: this client may answer a review (a signed-in browser,
	// here or another Termote's), so the PWA offers its buttons
	jsonOK(w, map[string]any{"asks": out, "readOnly": readOnly, "canReview": canGrant(r)})
}

func (a *agentAPI) viewAsk(q ask) askView {
	snap, _ := a.activity.lastSnapshot()
	jobs, _ := a.jobs.jobs()
	return a.askViewIn(snap, jobs, q)
}

func (a *agentAPI) askViewIn(snap Snapshot, jobs []job, q ask) askView {
	// Which process types it is the server's own business
	q.Delivering = nil
	v := askView{ask: q}
	if i := slices.IndexFunc(jobs, func(j job) bool { return j.ID == q.Job }); q.Job != "" && q.Machine == "" && i >= 0 {
		v.JobTitle = jobs[i].Title
	}
	if l := a.machines.link(q.Machine); q.Machine != "" && l != nil {
		v.MachineLabel = l.rec.Label
	}
	if q.State != askOpen {
		return v
	}
	v.Live = &askLive{Status: "gone", PaneID: q.Agent.PaneID, Ref: q.Agent.Ref}
	if p, ok := findJobPane(snap, q.Agent.Key); ok {
		if s, err := a.session(p.pane.ID); err == nil && q.Agent.matches(p, s) {
			v.Live = &askLive{Status: "running", PaneID: p.pane.ID, Ref: p.ref()}
		}
	}
	return v
}

// handleAskClose: the orchestrator records that the user answered the ask
// somewhere else. One answered already is ask_closed, with its answer.
func (a *agentAPI) handleAskClose(w http.ResponseWriter, r *http.Request) {
	in, ok := a.askSocketWrite(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validAskID(id) {
		writeJobError(w, errAskNotFound)
		return
	}
	answer, err := validAskAnswer(in.Answer)
	if err != nil {
		writeJobError(w, err)
		return
	}
	ag, err := a.askOrchestrator(in.Pane)
	if err != nil {
		writeJobError(w, err)
		return
	}
	// Not while an answer from the PWA is on its way
	release, ok := a.asking.take(id)
	if !ok {
		writeJobError(w, errAskBusy)
		return
	}
	defer release()
	q, err := a.jobs.closeAsk(id, ag.Key, answer)
	if err != nil {
		writeJobError(w, err)
		return
	}
	auditf("ask_closed", "ask", q.ID, "pane", ag.PaneID, "peer_pid", localPeerPID(r.Context()))
	jsonOK(w, map[string]any{"ask": a.viewAsk(q)})
}

// handleAskReported: wait --mine told the orchestrator of the PWA's answer.
func (a *agentAPI) handleAskReported(w http.ResponseWriter, r *http.Request) {
	in, ok := a.askSocketWrite(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validAskID(id) {
		writeJobError(w, errAskNotFound)
		return
	}
	ag, err := a.jobAgentFor(in.Pane)
	if err != nil {
		writeJobError(w, err)
		return
	}
	if err := a.jobs.markAskReported(id, ag.Key); err != nil {
		writeJobError(w, err)
		return
	}
	jsonOK(w, map[string]bool{"ok": true})
}

// handleAskAnswer: the user answers an ask in the PWA, with one of its
// choices or text; a review with its choice and an optional note (text).
// The answer is recorded first, then typed into the asker's input box; a
// refused send (a draft in the box, a dialog, the agent gone) leaves it
// pending for the deliverer.
func (a *agentAPI) handleAskAnswer(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	if !askFromBrowser(w, r) {
		return
	}
	var in askAnswerInput
	if !decodeAskBody(w, r, &in) {
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	id := r.PathValue("id")
	if !validAskID(id) {
		writeJobError(w, errAskNotFound)
		return
	}
	release, ok := a.asking.take(id)
	if !ok {
		writeJobError(w, errAskBusy)
		return
	}
	defer release()
	q, ok := a.jobs.askByID(id)
	switch {
	case !ok:
		writeJobError(w, errAskNotFound)
		return
	case q.Kind == askReview && !canGrant(r):
		writeJobError(w, errReviewUserOnly)
		return
	case q.State != askOpen:
		writeJobError(w, askClosed(q))
		return
	case q.Updated.Format(time.RFC3339Nano) != in.Updated:
		writeJobError(w, askConflict(q))
		return
	}
	choice, answer, note := 0, "", ""
	if q.Kind == askReview {
		// A review: its choice, and the note the user may add
		if in.Choice == nil {
			writeJobError(w, invalidAsk("answer a review with Approve or Request changes"))
			return
		}
		// The answer is about the files as they were asked: one changed
		// since was never what the user read in the ask.
		if changed := a.changedReviewFiles(q); len(changed) > 0 {
			auditf("ask_review_changed", "ask", id, "files", strconv.Itoa(len(changed)))
			writeJobError(w, newReviewFilesChanged(changed))
			return
		}
		if in.Text != nil {
			var err error
			if note, err = validAskAnswer(*in.Text); err != nil {
				writeJobError(w, err)
				return
			}
		}
	} else if (in.Choice == nil) == (in.Text == nil) {
		writeJobError(w, invalidAsk("answer with a choice or with text"))
		return
	}
	if in.Choice != nil {
		if choice = *in.Choice; choice < 1 || choice > len(q.Choices) {
			writeJobError(w, invalidAsk("no such choice"))
			return
		}
		answer = q.Choices[choice-1]
	} else {
		var err error
		if answer, err = validAskAnswer(*in.Text); err != nil {
			writeJobError(w, err)
			return
		}
		if answer == "" {
			writeJobError(w, invalidAsk("the answer is empty"))
			return
		}
	}
	// A pull request trigger's draft, approved: the server posts it first,
	// and records the answer only once it is posted, so a failure leaves
	// the question open to approve again.
	posted := ""
	if q.Kind == askReview && choice == 1 {
		if posted = a.postDraftReview(r.Context(), r, q); posted != "" && posted != reviewPosted {
			writeJobError(w, newReviewNotPosted(posted))
			return
		}
	}
	saved, err := a.jobs.answerAsk(id, in.Updated, answer, choice, note, askVia(r))
	if err != nil {
		if posted != "" {
			log.Printf("ask %s: the review was posted, its answer not recorded: %v", id, err)
		}
		writeJobError(w, err)
		return
	}
	by, via := askWho(r)
	// Never the answer's text
	auditf("ask_answered", "ask", id, "by", by, "via", via)
	var extra map[string]any
	if posted != "" {
		extra = map[string]any{"reviewPost": posted}
	}
	a.answerDeliveredWith(w, r, saved, extra)
}

// answerDelivered tries to deliver the answer or dismissal just recorded
// and answers the client: recorded, and whether it reached the agent now
// (queued: into its queue) or waits for the deliverer.
func (a *agentAPI) answerDelivered(w http.ResponseWriter, r *http.Request, saved ask) {
	a.answerDeliveredWith(w, r, saved, nil)
}

// answerDeliveredWith is answerDelivered, extra's fields added to the
// answer.
func (a *agentAPI) answerDeliveredWith(w http.ResponseWriter, r *http.Request, saved ask, extra map[string]any) {
	holdForLock(w)
	d := a.deliverAsk(r.Context(), saved.ID, false)
	if d.ask.ID == "" {
		d.ask = saved
	}
	out := map[string]any{"ask": a.viewAsk(d.ask), "recorded": true, "delivered": d.delivered, "queued": d.queued}
	for k, v := range extra {
		out[k] = v
	}
	jsonOK(w, out)
}

// askVia is where an answer or a dismissal came from, for the message the
// asker gets: cli for the local socket and Basic auth, pwa otherwise (a
// browser here, or another Termote's, askFromBrowser).
func askVia(r *http.Request) string {
	if isLocalSocket(r.Context()) {
		return "cli"
	}
	if a, ok := authFrom(r.Context()); ok && isCLI(a) {
		return "cli"
	}
	return "pwa"
}

// askFromBrowser refuses an answer or a dismissal over the bridge from
// anything but a browser of the other Termote. Both are the user's: never
// its CLI or an older Termote that names no origin, as a permission
// dialog's choices are held (cliMayChoose).
func askFromBrowser(w http.ResponseWriter, r *http.Request) bool {
	if auth, ok := authFrom(r.Context()); ok && auth.Kind == authMachine && !browserOrigin(auth.OriginAuth) {
		writeJobError(w, errAskBrowserOnly)
		return false
	}
	return true
}

// askWho is who answered or dismissed an ask, for the audit line: the
// local socket when no auth came with the request.
func askWho(r *http.Request) (by, via string) {
	if _, ok := authFrom(r.Context()); ok {
		return auditWho(r)
	}
	return "socket", "none"
}

// handleAskDismiss: the user chooses in the PWA not to answer an open ask,
// whether its asker still runs or not. It is recorded, then the asker is
// told as for an answer; wait --mine tells the orchestrator once (reported).
func (a *agentAPI) handleAskDismiss(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) || !askFromBrowser(w, r) {
		return
	}
	var in askDismissInput
	if !decodeAskBody(w, r, &in) {
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	id := r.PathValue("id")
	if !validAskID(id) {
		writeJobError(w, errAskNotFound)
		return
	}
	// Not while an answer or a close of it is in flight
	release, ok := a.asking.take(id)
	if !ok {
		writeJobError(w, errAskBusy)
		return
	}
	defer release()
	if q, ok := a.jobs.askByID(id); ok && q.Kind == askReview && !canGrant(r) {
		writeJobError(w, errReviewUserOnly)
		return
	}
	saved, err := a.jobs.dismissAsk(id, in.Updated, askVia(r))
	if err != nil {
		writeJobError(w, err)
		return
	}
	by, via := askWho(r)
	// Never the question's text
	auditf("ask_dismissed", "ask", id, "by", by, "via", via)
	a.answerDelivered(w, r, saved)
}

// askPane is the pane of the snapshot whose activity key is the one q was
// asked from, running an agent.
func (a *agentAPI) askPane(ctx context.Context, q ask) (snapPane, error) {
	snap, err := peekSnapshot(ctx, a.m)
	if err != nil {
		return snapPane{}, err
	}
	p, ok := findJobPane(snap, q.Agent.Key)
	if !ok {
		return snapPane{}, errAskNoAgent
	}
	return p, nil
}

// askAgentErr is ask_no_agent for a pane that runs no agent taking
// messages any more (or for no error: another agent runs there), err
// otherwise.
func askAgentErr(err error) error {
	if err == nil || errors.Is(err, errTargetChanged) || errors.Is(err, errAgentUnsupported) {
		return errAskNoAgent
	}
	return err
}

// decodeAskBody reads a JSON body of at most askBody bytes into v.
func decodeAskBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, askBody)
	dec := json.NewDecoder(r.Body)
	err := dec.Decode(v)
	if err == nil {
		// One JSON value, nothing after it but whitespace; an oversize
		// rest keeps its own error
		switch rest := dec.Decode(&struct{}{}); {
		case rest == nil:
			err = errors.New("more than one JSON value")
		case rest != io.EOF:
			err = rest
		}
	}
	if err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			writeJobError(w, errJobsTooLarge)
		} else {
			jsonError(w, "invalid JSON body", http.StatusBadRequest)
		}
		return false
	}
	return true
}

// askListedUndelivered is how long the PWA still lists an answer the
// server gave up typing in: long enough to be seen, never for the 30 days
// the ask itself is kept.
const askListedUndelivered = 24 * time.Hour

// askOnItsWay: q, answered or dismissed from a route, is listed with the
// open asks (delivery=1): while it waits to be typed in, and an answer
// given up on for a day after (a dismissal the agent never got needs
// nothing of the user).
func askOnItsWay(q ask, now time.Time) bool {
	if !q.undelivered() {
		return false
	}
	if q.Delivery == deliveryPending {
		return true
	}
	return q.State == askAnswered && now.Sub(q.Updated) < askListedUndelivered
}
