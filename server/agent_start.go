package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Starting an agent (POST /api/mux/panes/{id}/agent/start {kind}) in a pane
// that shows only its shell, and following that start (GET of the same
// path). Herdr types the agent's command line into the shell and answers at
// once; readiness is read afterwards from agent.get, so the POST never waits
// for the agent and the PWA polls the GET. tmux, Zellij and herdr-core have
// no agent.start: Termote types the line itself and reads readiness from the
// pane (shellStarter, agent_start_shell.go). A start with a prompt takes
// that path on Herdr too: Herdr would type the prompt into the shell itself,
// and its quoting is not safe for every shell it starts agents in (fish,
// PowerShell) nor takes a line break (agent_start_prompt.go).

// agentStartArgs are the kinds a client may start and the server's own
// arguments for each. A request adds no argument of its own: only the flags
// of a mode the server's table holds (agentModeFlags, checkAgentMode) and,
// for a start from a browser or the desktop app, the extra flags the desktop
// app saved, checked again at each start (agentStartFlagsStore.forStart).
// OpenCode gets a new session id
// of the server's (--session): the service makes that session at the first
// message, and the pane has a session to show from the start, whether or
// not Herdr's OpenCode integration reports it.
var agentStartArgs = map[string]func() []string{
	"claude":   func() []string { return nil },
	"codex":    func() []string { return []string{"--no-daemon"} },
	"opencode": func() []string { return []string{"--session", newOpencodeSessionID()} },
}

// agentStartKind: kind can be started on this server. Codex only where it
// has a Chat view (codexProcSupported), since its Chat view is what the
// start leads to.
func agentStartKind(kind string) bool { return kind != "codex" || codexProcSupported }

// agentStartTimeout is Herdr's startup deadline (timeout_ms); a start not
// ready agentStartGrace after it is reported as timed out.
const (
	// agentStartSettle: a pane that shows only its shell again this long
	// after the command was typed, with no agent seen, ran a command that
	// ended (not installed, failed at once). Herdr itself keeps the start
	// pending until its deadline.
	agentStartSettle  = 4 * time.Second
	agentStartTimeout = 30 * time.Second
	agentStartGrace   = 5 * time.Second
	// agentStartKeep is how long a finished start is still reported.
	agentStartKeep = 60 * time.Second
)

// The idle check waits for a shell still starting (agentStartIdleWait,
// polled every agentStartIdlePoll); after the C-c that clears the input
// line, the shell is checked again agentStartClearWait later, waiting the
// same way for the prompt it redraws (which can run git). Tests shorten
// them.
// Each backend call of a start gets agentStartCallTimeout.
var (
	agentStartIdleWait    = 1500 * time.Millisecond
	agentStartIdlePoll    = 250 * time.Millisecond
	agentStartClearWait   = 200 * time.Millisecond
	agentStartCallTimeout = muxTimeout
)

// The states of a start, as GET reports them.
const (
	startStarting = "starting"
	startReady    = "ready"
	startBlocked  = "blocked"
	startExited   = "exited"
	startTimeout  = "timeout"
)

var (
	errStartPaneBusy    = &codedError{code: "pane_busy", msg: "the pane is running something other than its shell", status: http.StatusConflict}
	errStartUnsupported = &codedError{code: "unsupported", msg: "this backend cannot start agents", status: http.StatusNotImplemented}
	errStartKind        = &codedError{code: "unsupported", msg: "this kind cannot be started on this server", status: http.StatusNotImplemented}
	errStartNotFound    = &codedError{code: "not_found", msg: "pane not found", status: http.StatusNotFound}
	// errStartUnknown: the start request timed out, so whether Herdr typed
	// the command is not known; the start is followed as if it had.
	errStartUnknown = &codedError{code: "start_unknown", msg: "the start did not answer in time", status: http.StatusGatewayTimeout}
	errStartFailed  = &codedError{code: "start_failed", msg: "could not start the agent", status: http.StatusInternalServerError}
	errStarting     = &codedError{code: "starting", msg: "an agent is already starting in this pane", status: http.StatusConflict}
	// errStartPending: a start in the pane ended (its command failed) but
	// Herdr holds it until its deadline and would refuse a new one.
	errStartPending = &codedError{code: "start_pending", msg: "Herdr still holds the last start in this pane", status: http.StatusConflict}
	errNoStart      = &codedError{code: "no_start", msg: "no agent was started in this pane", status: http.StatusNotFound}
	errJobNotTodo   = &codedError{code: "job_not_todo", msg: "the job was started already", status: http.StatusConflict}
	errJobOpenAsk   = &codedError{code: "job_open_ask", msg: "the job waits for the user to answer a question about it", status: http.StatusConflict}
)

// agentStarter is a backend that can start an agent in an idle pane.
type agentStarter interface {
	// requirePane validates the pane id and checks the pane exists.
	requirePane(ctx context.Context, id string) (Size, error)
	// StartAgent clears the pane's input line and asks the backend to start
	// kind with args, and prompt as its first message when not empty, under
	// an alias it picks, which it returns. A newTab pane (the client just
	// made its tab) is not cleared: its shell may still run its rc files,
	// which the C-c would cut short; its prompt is waited for instead
	// (waitTaskShell with settle). ctx bounds the whole start; each backend
	// call gets its own agentStartCallTimeout.
	StartAgent(ctx context.Context, paneID, kind string, args []string, prompt string, newTab bool) (name string, err error)
	// AgentStartState reads how the start of the agent named name, made
	// elapsed ago in paneID, is going: one of the start states, never
	// startTimeout (the caller decides).
	AgentStartState(ctx context.Context, paneID, name, kind string, elapsed time.Duration) (string, error)
}

// Both starters, checked when built: one found by a type assertion would
// otherwise just stop being used.
var (
	_ agentStarter = (*herdrMux)(nil)
	_ agentStarter = shellStarter{}
)

// agentStartName is a fresh alias for a started agent, within Herdr's
// grammar [a-z][a-z0-9_-]{0,31}.
func agentStartName(kind string) string {
	b := make([]byte, 4)
	rand.Read(b)
	return "termote-" + kind + "-" + hex.EncodeToString(b)
}

// pendingStart is a start this server made in one pane.
type pendingStart struct {
	kind, name string
	// mode: the mode it was started in, which the setting may have picked;
	// "" for a caller that does not say.
	mode    string
	started time.Time
	ended   time.Time // zero while the start is followed
	state   string
	// shell: the server typed the line itself (shellStarter), on a backend
	// that also has an agentStarter of its own (Herdr, for a prompt).
	shell bool
	// issueLine: the start is a job's with an issue (issueLine);
	// issueDelivered: the line typed handed the agent that sentence first.
	issueLine      string
	issueDelivered bool
}

// agentStarts holds each pane's latest start.
type agentStarts struct {
	mu    sync.Mutex
	panes map[string]*pendingStart
}

func newAgentStarts() *agentStarts {
	return &agentStarts{panes: map[string]*pendingStart{}}
}

// get returns a copy of the pane's start, after dropping every start that
// ended more than agentStartKeep ago.
func (s *agentStarts) get(pane string, now time.Time) (pendingStart, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.panes {
		if !p.ended.IsZero() && now.Sub(p.ended) > agentStartKeep {
			delete(s.panes, id)
		}
	}
	p, ok := s.panes[pane]
	if !ok {
		return pendingStart{}, false
	}
	return *p, true
}

func (s *agentStarts) put(pane string, p pendingStart) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panes[pane] = &p
}

func (s *agentStarts) drop(pane string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.panes, pane)
}

// end records a final state, unless another start replaced name meanwhile.
func (s *agentStarts) end(pane, name, state string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.panes[pane]; p != nil && p.name == name && p.ended.IsZero() {
		p.state, p.ended = state, now
	}
}

// startFinal: the start is over, the PWA stops following it.
func startFinal(state string) bool {
	return state != startStarting
}

// starterOf is the backend as an agentStarter: its own (Herdr's
// agent.start), else, or for shell, its shellStarter.
func (a *agentAPI) starterOf(shell bool) (agentStarter, bool) {
	if st, ok := a.m.(agentStarter); ok && !shell {
		return st, true
	}
	return shellStarterOf(a.m)
}

// starter returns the backend as an agentStarter (starterOf) when it can
// start agents now, else answers 501.
func (a *agentAPI) starter(w http.ResponseWriter, shell bool) (agentStarter, bool) {
	st, ok := a.starterOf(shell)
	if !ok || !a.m.Caps().AgentStart {
		jsonErrorCode(w, errStartUnsupported.code, errStartUnsupported.msg, errStartUnsupported.status)
		return nil, false
	}
	return st, true
}

func (a *agentAPI) handleStart(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		a.startAgent(w, r)
	case http.MethodGet:
		a.startState(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *agentAPI) startAgent(w http.ResponseWriter, r *http.Request) {
	if !requireWriteRole(w, r) {
		return
	}
	// Only kind, the prompt and newTab are read: arguments and the alias
	// are the server's, and the prompt is never typed
	// (agent_start_prompt.go). newTab: the client made the pane's tab just
	// before (termote agents start), so there is nothing to clear and the
	// C-c is left out; it lets a client skip only that C-c, and one that
	// can start an agent can type into the pane anyway.
	// job: the job the agent starts for (termote agents start --job); a
	// job made from an issue has the server's sentence about it put first
	// (issueLine), never one of the client's.
	// mode: a permission mode of the kind's (agent_start_mode.go), turned
	// into flags by the server; absent from the CLI, the user's setting
	// (cliStartModeStore). noExtraFlags: start without the extra
	// flags the desktop app saved (a retry after one made the agent exit);
	// it only takes arguments away.
	var body struct {
		Kind         string `json:"kind"`
		Prompt       string `json:"prompt"`
		NewTab       bool   `json:"newTab"`
		Job          string `json:"job"`
		Mode         string `json:"mode"`
		NoExtraFlags bool   `json:"noExtraFlags"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, agentMessageBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			jsonError(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		jsonErrorCode(w, "invalid_request", "invalid JSON body", http.StatusBadRequest)
		return
	}
	argsOf, ok := agentStartArgs[body.Kind]
	if !ok {
		jsonErrorCode(w, "invalid_kind", "kind must be claude, codex or opencode", http.StatusBadRequest)
		return
	}
	cli := cliRequest(r)
	var modeArgs []string
	var mode string
	var err error
	if cli && body.Mode == "" {
		// A CLI start that names no mode takes the user's setting, which may
		// loosen: the user picked it, not the caller, so no canGrant here.
		modeArgs, mode, err = agentModeArgs(body.Kind, a.cliStartMode.forStart(body.Kind))
	} else {
		modeArgs, mode, err = checkAgentMode(r, body.Kind, body.Mode)
	}
	if err != nil {
		a.startError(w, err)
		return
	}
	// The prompt is cleaned and bounded as a message's text is; absent
	// (`termote agents start` without one) means none; the PWA's start
	// composer sends the first message here.
	prompt := cleanText(body.Prompt)
	switch {
	case len(prompt) > agentMaxText:
		jsonErrorCode(w, errTextTooLong.code, errTextTooLong.msg, errTextTooLong.status)
		return
	case body.Prompt != "" && strings.TrimSpace(prompt) == "":
		jsonErrorCode(w, "invalid_request", "prompt is empty", http.StatusBadRequest)
		return
	}
	// The prompt is the agent's first message: from the CLI it never starts
	// with "!", as a message it sends never does (handleMessage). The PWA's
	// user still may.
	if cli && shellEscape([]string{prompt}) {
		a.writeFailure(w, errShellFromCLI)
		return
	}
	// The extra flags are the desktop app's user's, for a start they make
	// from a browser or the app; the CLI's starts never take them.
	var extra []string
	if !cli && !body.NoExtraFlags {
		extra = a.startFlags.forStart(body.Kind)
	}
	// The server's arguments, the mode's flags, the extra flags; the
	// prompt's words come after them all (agentStartLine).
	args := append(append(argsOf(), modeArgs...), extra...)
	line, err := a.startIssueLine(body.Job)
	if err == nil {
		// A job whose run is approved, or waits to be, never starts here in
		// the mode of the CLI's starts instead (job_run_start.go).
		err = a.checkCLIJobStart(r, body.Job)
	}
	if err != nil {
		a.startError(w, err)
		return
	}
	if line != "" && len(withIssueLine(line, prompt)) > agentMaxText {
		jsonErrorCode(w, errTextTooLong.code, errTextTooLong.msg, errTextTooLong.status)
		return
	}
	// A mode's or an extra flag goes through Termote's own quoting for the
	// pane's shell, never Herdr's (not safe for fish and PowerShell), as a
	// prompt does.
	viaShell := prompt != "" || len(modeArgs) > 0 || len(extra) > 0
	if _, ok := a.starter(w, viaShell); !ok {
		return
	}
	if !agentStartKind(body.Kind) {
		jsonErrorCode(w, errStartKind.code, errStartKind.msg, errStartKind.status)
		return
	}
	paneID := r.PathValue("id")
	var ready func() error
	if body.Job != "" && a.dispatch != nil {
		// One start owns a job: the dispatcher's lease, or this start, kept
		// until its agent is bound (the CLI binds it once its session
		// shows), checked again right before the line is typed.
		if !a.dispatch.take(body.Job) {
			a.startError(w, errJobDispatching)
			return
		}
		defer a.dispatch.done(body.Job)
		ready = func() error {
			_, err := a.startIssueLine(body.Job)
			return cmp.Or(err, a.checkCLIJobStart(r, body.Job))
		}
	}
	res, err := a.startAgentIn(r.Context(), startCall{paneID: paneID, kind: body.Kind, mode: mode, args: args, prompt: prompt,
		line: line, viaShell: viaShell, newTab: body.NewTab, hold: func() { holdForLock(w) }, ready: ready, job: body.Job})
	if body.Job != "" && (err == nil || errors.Is(err, errStartUnknown)) {
		a.dispatch.hold(body.Job, dispatchManualHold)
	}
	delivered := res.delivered
	started := err == nil || errors.Is(err, errStartUnknown)
	if cli {
		// Every start the CLI asks for, as every message it sends: the
		// prompt's hash and size, never its text, and who asked.
		sum := sha256.Sum256([]byte(prompt))
		auditf("agent_start", "pane", paneID, "kind", body.Kind, "prompt_sha256", hex.EncodeToString(sum[:]), "chars", len(prompt),
			"started", started, "by", cliAuditBy(r), "peer_pid", localPeerPID(r.Context()), "mode", mode)
	} else if mode != "default" || len(extra) > 0 {
		// Every other start with a mode other than default or extra flags:
		// the mode, how many flags and their hash, never a token.
		by, via := auditWho(r)
		auditf("agent_start", "pane", paneID, "kind", body.Kind, "mode", mode, "extra_flags", len(extra),
			"extra_sha256", startFlagsSum(extra), "started", started, "by", by, "via", via)
	}
	if err != nil {
		var f *agentFailure
		if errors.As(err, &f) {
			a.writeFailure(w, err)
			return
		}
		a.startError(w, err)
		return
	}
	// prompt tells a client that the prompt was taken (an older server
	// starts the agent without it), mode the mode it started in (an older
	// server, or machine, starts in the agent's default and says none),
	// extraFlags how many extra flags it added.
	out := map[string]any{"ok": true, "state": startStarting, "prompt": prompt != "", "mode": mode, "extraFlags": len(extra)}
	if line != "" {
		out["issueLine"], out["issueDelivered"] = line, delivered
	}
	jsonOK(w, out)
}

// startCall is one start in a pane, its arguments checked by the caller:
// the route (from a client) or the dispatcher (from an approved run).
type startCall struct {
	paneID, kind string
	// mode: the name of the mode args hold the flags of, kept with the start
	// for its followers.
	mode string
	// args: the server's arguments for the kind, the mode's flags and any
	// extra flags, in that order.
	args []string
	// prompt: the first message, cleaned and bounded; line: the sentence
	// about the job's issue, put first when the shell can take a prompt;
	// system: text the agent takes as its system instructions (the
	// dispatcher's preamble), where the kind and the shell can take it.
	prompt, line, system string
	// viaShell: type the line through Termote's own quoting (a prompt, a
	// mode or extra flags).
	viaShell, newTab bool
	// hold runs before the wait for the pane's lock (the route keeps its
	// client's connection alive); nil for none.
	hold func()
	// ready runs under the pane's lock before the start looks at the shell: an
	// error starts nothing and is returned (the job the start is for was
	// ended or taken meanwhile); nil for none. job: the job it is for, whose
	// typing lock is held from ready until the line is typed.
	ready func() error
	job   string
	// typing runs last, right before the line is typed (or the backend asked
	// to start the agent): once it returned nil the agent may have run,
	// whatever the start answers. An error starts nothing and is returned;
	// nil for none.
	typing func() error
}

// startResult: the alias the backend started the agent under, whether the
// line typed handed it the issue's sentence first, and whether it handed it
// the system instructions.
type startResult struct {
	name      string
	delivered bool
	system    bool
}

// startAgentIn starts c.kind in c.paneID under the pane's lock and records
// the start for its followers (GET .../agent/start, the dispatcher). A
// start that may have typed its line (errStartUnknown) is followed too.
func (a *agentAPI) startAgentIn(parent context.Context, c startCall) (startResult, error) {
	st, ok := a.starterOf(c.viaShell)
	if !ok || !a.m.Caps().AgentStart {
		return startResult{}, errStartUnsupported
	}
	// The sentence goes in a prompt, which only the line typed by the
	// server can hand over, and never on Windows (startShellOK): tried there
	// first, and a shell that refuses a prompt gets the start it would have
	// had without the sentence.
	// The system instructions likewise: tried first, and a shell or a kind
	// that cannot take them gets the start without them.
	withLine, tryLine := shellStarter{}, false
	if (c.line != "" || c.system != "") && startPromptGOOS != "windows" {
		withLine, tryLine = shellStarterOf(a.m)
	}
	paneID := c.paneID
	// The pane is resolved before its lock, so the locks map only ever
	// holds panes that exist.
	rctx, cancel := context.WithTimeout(parent, muxTimeout)
	_, err := st.requirePane(rctx, paneID)
	cancel()
	if err != nil {
		return startResult{}, err
	}
	// The pane's lock is the one message and answer take (Herdr's
	// AgentSession.Target is the pane id).
	work := 2*agentStartIdleWait + agentStartClearWait + 4*agentStartCallTimeout
	if c.newTab {
		work += taskNewShellWait // the wait for a new shell's prompt
	}
	if tryLine {
		// the start without the sentence after a refusal
		work += work
	}
	if c.hold != nil {
		c.hold()
	}
	unlock, err := a.input.lockWithin(parent, paneID, agentRequestMost-work)
	if err != nil {
		return startResult{}, err
	}
	defer unlock()
	// Once the line is cleared the start must go on even if the client
	// leaves, or the pane is left with nothing typed for no reason.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), work)
	defer cancel()
	if p, ok := a.starts.get(paneID, time.Now()); ok && p.ended.IsZero() {
		if !startFinal(a.followStart(ctx, paneID, p)) {
			return startResult{}, errStarting
		}
	}
	if c.ready != nil {
		unlockTyping := a.dispatch.typingLock(c.job)
		defer unlockTyping()
		if err := c.ready(); err != nil {
			return startResult{}, err
		}
	}
	// The pane's last start, ended: a refused start puts it back, so a
	// client that has not read its final state yet still can.
	prev, hadPrev := a.starts.get(paneID, time.Now())
	// Recorded before Herdr is asked, so a GET while the POST runs (which
	// can take seconds) reports it starting rather than no_start.
	a.starts.put(paneID, pendingStart{kind: c.kind, mode: c.mode, started: time.Now(), state: startStarting, shell: c.viaShell || tryLine, issueLine: c.line})
	shell, delivered, system := c.viaShell, false, false
	var name string
	if tryLine {
		withLine.typing = c.typing
		name, err = withLine.startWith(ctx, paneID, c.kind, c.args, withIssueLine(c.line, c.prompt), c.system, c.newTab)
		// A shell that cannot take a prompt refuses before anything is typed
		// but the C-c that clears the line.
		if refused := errors.Is(err, errStartPromptShell) || errors.Is(err, errTaskShell); !refused {
			typed := err == nil || errors.Is(err, errStartUnknown)
			shell, delivered, system = true, typed && c.line != "", typed && c.system != ""
		} else {
			tryLine = false
		}
	}
	if !tryLine {
		err = nil
		if sh, ok := st.(shellStarter); ok {
			sh.typing = c.typing
			st = sh
		} else if c.typing != nil {
			err = c.typing()
		}
		if err == nil {
			name, err = st.StartAgent(ctx, paneID, c.kind, c.args, c.prompt, c.newTab)
		}
	}
	switch {
	case err == nil || errors.Is(err, errStartUnknown):
		a.starts.put(paneID, pendingStart{kind: c.kind, mode: c.mode, name: name, started: time.Now(), state: startStarting, shell: shell,
			issueLine: c.line, issueDelivered: delivered})
	case hadPrev:
		a.starts.put(paneID, prev)
	default:
		a.starts.drop(paneID)
	}
	if err == nil {
		a.follower.follow(paneID)
	}
	return startResult{name: name, delivered: delivered, system: system}, err
}

// startIssueLine checks the job a start names: it exists, waits for its
// first agent (todo) and on no open ask of the user's. The sentence about its issue, "" for a job without
// one or a start that names none.
func (a *agentAPI) startIssueLine(id string) (string, error) {
	if id == "" {
		return "", nil
	}
	if a.jobs == nil {
		return "", errJobsUnavailable
	}
	if !validTemplateID(id) {
		return "", errJobNotFound
	}
	j, ok := a.jobs.job(id)
	if !ok {
		return "", errJobNotFound
	}
	asks, _ := a.jobs.asksList()
	switch jobStartBlock(jobFile{Jobs: []job{j}, Asks: asks}, j) {
	case blockNotTodo, blockHasAgent:
		return "", errJobNotTodo
	case blockDispatching:
		return "", errJobDispatching
	case blockOpenAsk:
		// What it waits on is the user's answer; another job it waits on
		// is the CLI's to refuse (start --job), the PWA's to show.
		return "", errJobOpenAsk
	}
	if j.Issue == nil {
		return "", nil
	}
	return issueLine(*j.Issue), nil
}

// startState answers GET: the state of this server's latest start in the
// pane.
func (a *agentAPI) startState(w http.ResponseWriter, r *http.Request) {
	// A read, but a cross-site page has no reason to make the server ask.
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	// Following a start changes state (it is recorded, and Herdr lets an
	// expired one go when it is read); a view-only client never starts one.
	if !requireWriteRole(w, r) {
		return
	}
	if _, ok := a.starter(w, false); !ok {
		return
	}
	paneID := r.PathValue("id")
	p, ok := a.starts.get(paneID, time.Now())
	if !ok {
		a.startError(w, errNoStart)
		return
	}
	state := p.state
	if p.ended.IsZero() {
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		state = a.followStart(ctx, paneID, p)
	}
	out := map[string]any{"kind": p.kind, "state": state}
	if p.mode != "" {
		out["mode"] = p.mode
	}
	if p.issueLine != "" {
		out["issueLine"], out["issueDelivered"] = p.issueLine, p.issueDelivered
	}
	jsonOK(w, out)
}

// followStart reads a followed start's state, through the starter that
// made it, records it when final and returns it. A failed read keeps it
// starting until its deadline.
func (a *agentAPI) followStart(ctx context.Context, paneID string, p pendingStart) string {
	if p.name == "" {
		return startStarting // the POST has not reached Herdr yet
	}
	var state string
	st, ok := a.starterOf(p.shell)
	var err error = errStartUnsupported
	if ok {
		state, err = st.AgentStartState(ctx, paneID, p.name, p.kind, time.Since(p.started))
	}
	if err != nil {
		log.Printf("agent start state %s: %v", p.name, err)
		state = startStarting
	}
	now := time.Now()
	if state == startStarting && now.Sub(p.started) > agentStartTimeout+agentStartGrace {
		state = startTimeout
	}
	if startFinal(state) {
		a.starts.end(paneID, p.name, state, now)
	}
	return state
}

// startError answers a refused or failed start; anything not coded is
// logged and answered as start_failed.
func (a *agentAPI) startError(w http.ResponseWriter, err error) {
	var ce *codedError
	var ie inputError
	switch {
	case errors.Is(err, errUnknownPane), errors.As(err, &ie):
		ce = errStartNotFound // a bad or unknown pane id, or the pane vanished
	case errors.As(err, &ce):
	case errors.Is(err, errUnsupported):
		ce = errStartUnsupported
	default:
		log.Printf("%s agent start: %v", a.m.Name(), err)
		ce = errStartFailed
	}
	jsonErrorCode(w, ce.code, ce.msg, ce.status)
}
