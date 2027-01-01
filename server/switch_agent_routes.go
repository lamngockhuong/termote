package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"
)

// What `termote backend switch` asks for each agent it takes along, one step a
// request, so it can note each in its record: whether the agent's new pane is
// ready, ending the agent in the backend left, resuming its conversation in
// its new pane, and pointing its jobs and questions there.

const switchAgentRoute = "/api/mux/backend/agent"

const (
	// switchAgentsWait is added to the reading of the workspaces for the
	// agents in them: their screens, processes and conversations.
	switchAgentsWait = 40 * time.Second
	// switchLeftWait is how long the backend left may take to answer.
	switchLeftWait = 10 * time.Second
)

var (
	// switchConfirmWait is how long a resumed agent may take to run its
	// session, switchSettleWait how long a shell at its prompt may still be
	// starting it, switchSeenWait how long the backend may take to see it.
	switchConfirmWait = 45 * time.Second
	switchSettleWait  = agentStartSettle
	switchSeenWait    = 5 * time.Second
)

// switchAgentMost bounds one request.
func switchAgentMost() time.Duration {
	return switchLeftWait + switchStatusWait + switchEndWait + switchConfirmWait + switchSeenWait + 2*taskNewShellWait + 3*agentStartIdleWait + 6*muxTimeout
}

// switchAgentRequest is one step (Op) of the agent Agent, which goes from the
// backend From to Backend, this server's:
//
//   - "ready": Target waits at its shell's prompt; with Empty, nothing is
//     typed there.
//   - "check", "end": the agent may still go, and with end it is ended.
//     Target is its new pane ("" with check: not made yet).
//   - "tab": a new tab for it in Group.
//   - "resume": its session runs in Target.
//   - "backup": a copy of the job ledger, before the first relink.
//   - "relink": the jobs and questions of Agent are New's.
type switchAgentRequest struct {
	Backend string      `json:"backend"`
	From    string      `json:"from"`
	Op      string      `json:"op"`
	Agent   movingAgent `json:"agent"`
	Target  string      `json:"target,omitempty"`
	Group   string      `json:"group,omitempty"`
	Empty   bool        `json:"empty,omitempty"`
	New     movingAgent `json:"new,omitzero"`
}

// switchAgentAnswer: Stays is why a step was not done (a stays code), Failed
// why a resume did not work out (a code); New is the agent resumed.
type switchAgentAnswer struct {
	Stays  string       `json:"stays,omitempty"`
	Failed string       `json:"failed,omitempty"`
	Target string       `json:"target,omitempty"`
	New    *movingAgent `json:"new,omitempty"`
	Links  relinked     `json:"links,omitzero"`
	// Unseen: this backend does not tell the agent's session, so its jobs
	// cannot be followed yet.
	Unseen bool `json:"unseen,omitempty"`
}

// openLeftMux opens the backend a switch left, as this server would run it.
// Nothing starts it: an agent that is to be ended runs in it. Tests replace
// it.
var openLeftMux = func(ctx context.Context, cfg serveConfig, backend string) (Mux, error) {
	if !runningInContainer() {
		addBackendToPath(backend, hostBackendSearch())
	}
	cfg.MuxBackend = backend
	m, err := newMux(ctx, cfg)
	if h, ok := m.(*herdrMux); ok {
		h.setAutostart("", false)
	}
	return m, err
}

func logSwitchAgent(op string, q movingAgent, err error) {
	log.Printf("backend switch: %s the %s agent in %s: %v", op, q.Kind, q.Pane, err)
}

// registerSwitchAgentRoute serves switchAgentRoute to the CLI of the server's
// own OS user only: elsewhere the route does not exist.
func registerSwitchAgentRoute(mux *http.ServeMux, a *agentAPI) {
	mux.HandleFunc(switchAgentRoute, func(w http.ResponseWriter, r *http.Request) {
		if !isLocalSocket(r.Context()) {
			jsonError(w, "not found", http.StatusNotFound)
			return
		}
		if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
			return
		}
		var q switchAgentRequest
		if !decodeJSON(w, r, &q) {
			return
		}
		holdForLock(w)
		// Not cut short by the command leaving: an agent being ended, or a
		// line being typed, is worse left half done.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), switchAgentMost())
		defer cancel()
		res, err := a.switchAgent(ctx, q)
		if err != nil {
			muxError(w, a.m, "switch agent "+q.Op, err)
			return
		}
		if q.Op != "ready" && q.Op != "check" {
			auditf("backend_switch_agent", "op", q.Op, "agent", q.Agent.Kind, "session", shortSessionID(q.Agent.Session),
				"from", q.Agent.Pane, "to", firstReason(res.Target, q.Target), "result", firstReason(firstReason(res.Stays, res.Failed), "ok"),
				"peer_pid", localPeerPID(r.Context()))
		}
		jsonOK(w, res)
	})
}

var errSwitchNotHeld = &codedError{"not_switching", "no termote backend switch runs", http.StatusConflict}

func (a *agentAPI) switchAgent(ctx context.Context, q switchAgentRequest) (switchAgentAnswer, error) {
	if q.Backend != a.m.Name() {
		return switchAgentAnswer{}, errBackendChanged
	}
	if q.Agent.PID <= 1 || q.Agent.Start == "" || !historySessionID(q.Agent.Kind, q.Agent.Session) ||
		q.From == q.Backend || keyBackend(q.Agent.Pane) != "" && keyBackend(q.Agent.Pane) != q.From {
		return switchAgentAnswer{}, inputError("not an agent of a switch")
	}
	// Only while the command holds the agents, this one among them.
	if h := a.switching(); h == nil || !h.covers(q.Agent.Pane) {
		return switchAgentAnswer{}, errSwitchNotHeld
	}
	// One step at a time: a command cut short leaves its last one running.
	a.switchMu.Lock()
	defer a.switchMu.Unlock()
	tm, ok := a.m.(taskMux)
	if !ok || !runsTasks(a.m) {
		return switchAgentAnswer{}, errUnsupported
	}
	switch q.Op {
	case "ready":
		return switchAgentAnswer{Stays: paneReady(ctx, tm, q.Target, q.Empty)}, nil
	case "check", "end":
		return a.endForSwitch(ctx, tm, q)
	case "tab":
		t, err := tm.NewTaskTab(ctx, q.Group, resumeTabName(historySession{Agent: q.Agent.Kind, ID: q.Agent.Session}), q.Agent.Folder)
		return switchAgentAnswer{Target: t.PaneID}, err
	case "resume":
		return a.resumeForSwitch(ctx, tm, q)
	case "backup":
		if a.jobs == nil {
			return switchAgentAnswer{}, nil
		}
		return switchAgentAnswer{}, a.jobs.backUp()
	case "relink":
		return a.relinkForSwitch(q)
	}
	return switchAgentAnswer{}, inputError("unknown op")
}

// paneReady is why pane cannot take a resume line, "" when it waits at its
// shell's prompt. A pane just made may not show its shell yet, or not at once
// where the backend looks for it, so it gets the time a new tab gets: what
// resumeForSwitch asks for before it types. Nothing is typed here.
func paneReady(ctx context.Context, tm taskMux, pane string, empty bool) string {
	var shell string
	for until := time.Now().Add(taskNewShellWait); ; {
		var err error
		if shell, err = waitNewTabShell(ctx, tm, pane); err == nil {
			break
		}
		if errors.Is(err, errStartPaneBusy) || !time.Now().Before(until) || taskSleep(ctx, agentStartIdlePoll) != nil {
			return staysTarget
		}
	}
	if resumeShellKind(shell) == "" {
		return staysTarget
	}
	if !empty {
		return ""
	}
	text, err := tm.ReadTaskText(ctx, pane, 20)
	if err != nil || !promptEmpty(text) {
		return staysTarget
	}
	return ""
}

func (a *agentAPI) endForSwitch(ctx context.Context, tm taskMux, q switchAgentRequest) (switchAgentAnswer, error) {
	if !processRuns(q.Agent) {
		return switchAgentAnswer{Stays: staysGone}, nil
	}
	if q.Op == "end" && q.Target == "" {
		return switchAgentAnswer{}, inputError("no pane to go to")
	}
	if q.Target != "" {
		if stays := paneReady(ctx, tm, q.Target, false); stays != "" {
			return switchAgentAnswer{Stays: stays}, nil
		}
	}
	lctx, cancel := context.WithCancel(ctx)
	defer cancel()
	left, err := a.openLeftNow(lctx, q.From)
	if err != nil {
		logSwitchAgent("reach", q.Agent, err)
		return switchAgentAnswer{Stays: staysUnreachable}, nil
	}
	return switchAgentAnswer{Stays: a.endMoving(ctx, left, q.Agent, q.Op == "check")}, nil
}

// openLeftNow opens the backend left and waits until it answers.
func (a *agentAPI) openLeftNow(ctx context.Context, backend string) (Mux, error) {
	if a.openLeft == nil || backendCommand(backend) == "" {
		return nil, errUnsupported
	}
	m, err := a.openLeft(ctx, backend)
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(switchLeftWait); ; {
		if _, err = peekSnapshot(ctx, m); err == nil || time.Now().After(deadline) {
			return m, err
		}
		if err := taskSleep(ctx, 100*time.Millisecond); err != nil {
			return nil, err
		}
	}
}

// Why a resume did not work out (switchAgentAnswer.Failed).
const (
	resumeNotFound   = "session_not_found"
	resumeElsewhere  = "session_live"
	resumeNoShell    = "no_shell"
	resumeNotStarted = "not_started"
)

// resumeForSwitch resumes q's session in its new pane and waits until a new
// process there runs it. Asked again after it worked, it types nothing.
func (a *agentAPI) resumeForSwitch(ctx context.Context, tm taskMux, q switchAgentRequest) (switchAgentAnswer, error) {
	failed := func(code string) (switchAgentAnswer, error) { return switchAgentAnswer{Failed: code}, nil }
	if processRuns(q.Agent) {
		return failed(resumeElsewhere)
	}
	if now, ok := a.resumedIn(ctx, q); ok {
		return switchAgentAnswer{Target: q.Target, New: now}, nil
	}
	if a.files == nil {
		return switchAgentAnswer{}, errUnsupported
	}
	root, err := a.files.paneRootNow(ctx, q.Target)
	if err != nil {
		return failed(resumeNoShell)
	}
	s, ok := a.findHistorySession(root.Root, q.Agent.Kind, q.Agent.Session)
	if !ok {
		return failed(resumeNotFound)
	}
	// Another process may have taken the session since its agent ended.
	if agentProcs.elsewhere(a.historyAgentSession(s), 0) {
		return failed(resumeElsewhere)
	}
	// The default of agentModeFlags, which makes Claude Code ask: how the
	// agent was started is not known, and nothing here may loosen what it
	// does unasked.
	mode, _, err := agentModeArgs(s.Agent, "")
	if err != nil {
		return switchAgentAnswer{}, err
	}
	if _, err := waitNewTabShell(ctx, tm, q.Target); err != nil {
		return failed(resumeNoShell)
	}
	if err := a.resumeHere(ctx, tm, q.Target, root.Dir, s, false, resumeDir(root.Root, s), mode); err != nil {
		logSwitchAgent("resume", q.Agent, err)
		return failed(resumeNoShell)
	}
	for start := time.Now(); ; {
		if now, ok := a.resumedIn(ctx, q); ok {
			return switchAgentAnswer{Target: q.Target, New: now}, nil
		}
		if time.Since(start) > switchConfirmWait || ctx.Err() != nil {
			return failed(resumeNotStarted)
		}
		// Back at its prompt: the agent did not start, or left at once.
		if _, _, idle, err := tm.IdleShell(ctx, q.Target); err == nil && idle && time.Since(start) > switchSettleWait {
			return failed(resumeNotStarted)
		}
		_ = taskSleep(ctx, 250*time.Millisecond)
	}
}

// resumedIn is the agent in q's new pane when it is a new process that runs
// q's session.
func (a *agentAPI) resumedIn(ctx context.Context, q switchAgentRequest) (*movingAgent, bool) {
	s, ok, err := agentIn(ctx, a.m, q.Target)
	if err != nil || !ok || s.Agent != q.Agent.Kind || s.ID != q.Agent.Session {
		return nil, false
	}
	now := movingAgent{Kind: s.Agent, Session: s.ID, Folder: q.Agent.Folder, PID: s.PID, Start: s.ProcStart, Pane: q.Target}
	if now.PID == 0 || now.Start == "" || now.PID == q.Agent.PID && now.Start == q.Agent.Start || !processRuns(now) {
		return nil, false
	}
	snap, err := peekSnapshot(ctx, a.m)
	if err != nil {
		return nil, false
	}
	for _, p := range snapshotPanes(snap) {
		if p.pane.ID == q.Target {
			now.Key, now.Group = p.key(), p.group.ID
			return &now, true
		}
	}
	return nil, false
}

// relinkForSwitch points the jobs and questions of q.Agent at q.New, once
// that is still the agent that runs its session.
func (a *agentAPI) relinkForSwitch(q switchAgentRequest) (switchAgentAnswer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*muxTimeout)
	defer cancel()
	q.Target = q.New.Pane
	now, ok := a.resumedIn(ctx, q)
	if !ok || now.PID != q.New.PID || now.Start != q.New.Start || now.Key != q.New.Key {
		return switchAgentAnswer{Failed: resumeNotStarted}, nil
	}
	if a.jobs == nil || q.Agent.Key == "" {
		return switchAgentAnswer{New: now}, nil
	}
	a.sessions.forgetFunc(func(k string) bool { return k == now.Pane })
	// Recorded as the backend tells it, which is what the job is compared with
	// later. Read anew, since the walk of processes a snapshot uses may be from
	// before the agent ran, and for a moment, which Herdr needs to see it.
	var s AgentSession
	wr, ok := a.m.(agentWriter)
	for until := time.Now().Add(switchSeenWait); ok; {
		if s, _, _ = wr.AgentSessionNow(ctx, now.Pane); s.ID != "" || time.Now().After(until) || ctx.Err() != nil {
			break
		}
		_ = taskSleep(ctx, 200*time.Millisecond)
	}
	// Unseen: the backend does not tell the session, so that alone is recorded.
	ag := jobAgent{Key: now.Key, PaneID: now.Pane, Kind: now.Kind, GroupID: now.Group, Session: now.Session}
	unseen := s.ID == ""
	if !unseen {
		var err error
		if ag, err = a.jobAgentWith(now.Pane, s); err != nil || ag.Key != now.Key || ag.Session != now.Session || ag.Kind != now.Kind {
			return switchAgentAnswer{Failed: resumeNotStarted}, nil
		}
	}
	links, err := a.jobs.relink(q.Agent, ag)
	if err != nil {
		return switchAgentAnswer{}, err
	}
	return switchAgentAnswer{New: now, Links: links, Unseen: unseen && links != (relinked{})}, nil
}

// decodeSwitchAnswer reads a step's answer.
func decodeSwitchAnswer(b []byte) (switchAgentAnswer, error) {
	var res switchAgentAnswer
	if json.Unmarshal(b, &res) != nil {
		return res, errors.New("unexpected answer from the server")
	}
	return res, nil
}
