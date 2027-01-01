package main

import (
	"context"
	"errors"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Agents that go along with `termote backend switch`: which ones may, and
// ending one in the backend Termote left (cli_switch_agents.go runs the move,
// switch_agent_routes.go serves it). An agent is a process of its backend, so
// it is ended there and its conversation resumed in the pane made for it. Any
// doubt about one means that it stays.
//
// What ends each kind without harming its transcript or its terminal (run on
// macOS with Claude Code 2.1.358, OpenCode 2.7.0, Codex 0.161.0 and 0.180.0):
//
//   - Claude Code and OpenCode take SIGTERM as an exit of their own: they
//     write what they still had to, put the terminal back and leave. The
//     OpenCode service is another process and goes on.
//   - Codex leaves the terminal raw and in its other screen on any signal. One
//     Ctrl+D in its empty input box is its own way out.
//   - Windows has neither for another process: agents stay there.

// movingAgent is what recognises an agent: where it runs, its conversation,
// and its process. Never a command line, a prompt or an output.
type movingAgent struct {
	Kind    string `json:"kind"`
	Session string `json:"session"`
	// Folder is where the session resumes.
	Folder string `json:"folder,omitempty"`
	PID    int    `json:"pid"`
	Start  string `json:"start"`
	// Mark tells whether the conversation changed: its file's size and time,
	// or when OpenCode's service last updated it.
	Mark string `json:"mark,omitempty"`
	// Pane, Key and Group are where it runs, as the jobs name it.
	Pane  string `json:"pane"`
	Key   string `json:"key"`
	Group string `json:"group"`
}

// layoutAgent is an agent of the backend read, and why it has to stay there
// ("": it may go along).
type layoutAgent struct {
	movingAgent
	Stays string `json:"stays,omitempty"`
}

// Why an agent stays (layoutAgent.Stays). cli_switch_agents.go says each in
// words.
const (
	staysWindows      = "windows"       // no clean way to end one there
	staysKind         = "kind"          // not an agent whose session resumes
	staysNoSession    = "no_session"    // its session is not known
	staysNoProcess    = "no_process"    // its process is not known for sure
	staysStatus       = "status"        // its status is not known
	staysWorking      = "working"       //
	staysDialog       = "dialog"        // it waits for an answer
	staysBackground   = "background"    // it still has work in the background
	staysDraft        = "draft"         // its input box holds text
	staysUnread       = "unread"        // its screen could not be read
	staysHistory      = "not_found"     // the history does not find its session
	staysShared       = "shared"        // another process has its session open
	staysJob          = "job"           // a job of it starts, or its check runs
	staysSelf         = "self"          // it runs the switch
	staysSkipped      = "skipped"       // its pane was not made
	staysNew          = "not_shown"     // it could not move when the user was asked
	staysChanged      = "changed"       // not as it was when the move started
	staysGone         = "gone"          // it ended by itself
	staysNotEnded     = "not_ended"     // it was asked to end and did not
	staysTarget       = "target_busy"   // its new pane runs something else
	staysUnreachable  = "unreachable"   // the backend left does not answer
	staysNotAsked     = "not_asked"     // going on without the choice
	staysNoWorkspace  = "no_workspace"  // the workspace it came from is gone
	staysStartedThere = "started_there" // going back: it did not come along
)

// agentProcs is how an agent's process is found, checked and ended; tests
// replace it.
var agentProcs = struct {
	// under is the agent running under a pane's program now.
	under func(root int) (claudeProc, bool)
	// session is the session its process has open.
	session func(p claudeProc) (AgentSession, bool)
	start   func(pid int) (string, bool)
	front   func(pid int) bool
	// end asks exactly the process pid, started at start, to end.
	end func(pid int, start string) error
	// elsewhere: a live process other than not has s open.
	elsewhere func(s AgentSession, not int) bool
}{agentProcNow, sessionOfProc, procStartTime, procForeground, endProcess, sessionElsewhere}

// switchGOOS is the system agents are ended on; tests replace it.
var switchGOOS = runtime.GOOS

func agentProcNow(root int) (claudeProc, bool) {
	if root <= 0 || !agentProcSupported {
		return claudeProc{}, false
	}
	children, err := procChildrenFunc()
	if err != nil {
		return claudeProc{}, false
	}
	return walkForClaude(root, children)
}

// sessionElsewhere reports whether another live process than not has s open,
// in a pane of Termote or not: two on one conversation would break it.
func sessionElsewhere(s AgentSession, not int) bool {
	switch s.Agent {
	case "claude":
		if s.ClaudeDir == "" {
			return false
		}
		dir, err := os.ReadDir(s.ClaudeDir + "/sessions")
		if err != nil {
			return false
		}
		for _, e := range dir {
			pid, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".json"))
			if err != nil || pid == not {
				continue
			}
			if f, ok := readClaudeSessionFile(s.ClaudeDir, pid); ok && f.SessionID == s.ID && f.procStart() != "" && claudeProcAlive(pid, f.procStart()) {
				return true
			}
		}
	case "codex":
		for _, pid := range procAllPIDs() {
			if pid != not && procExeBase(pid) == codexExeName &&
				len(procOpenFilesFn(pid, func(name string) bool { return codexRolloutRe.MatchString(name) && strings.Contains(name, s.ID) })) > 0 {
				return true
			}
		}
	case "opencode":
		for _, pid := range procAllPIDs() {
			if pid != not && strings.HasPrefix(procExeBase(pid), "opencode") && slices.ContainsFunc(procArgs(pid), func(a string) bool {
				return a == s.ID || strings.HasSuffix(a, "="+s.ID)
			}) {
				return true
			}
		}
	}
	return false
}

// readMoving reads the agent in pane of m as it is now: what recognises it
// (without the job's Key and Group), its session, and why it has to stay. m
// may be another backend than the one this server runs.
func (a *agentAPI) readMoving(ctx context.Context, m Mux, pane string) (movingAgent, AgentSession, string) {
	out := movingAgent{Pane: pane}
	wr, ok := m.(agentWriter)
	dirs, ok2 := m.(PaneDirer)
	if !ok || !ok2 || a.files == nil {
		return out, AgentSession{}, staysKind
	}
	s, found, err := agentIn(ctx, m, pane)
	var bad inputError
	switch {
	case errors.As(err, &bad):
		// No pane of m has such an id: asking again changes nothing.
		return out, s, staysNoProcess
	case err != nil:
		return out, s, staysStatus
	case !found:
		return out, s, staysNoSession
	}
	out.Kind = s.Agent
	switch {
	case !historyAgent(s.Agent):
		return out, s, staysKind
	case !historySessionID(s.Agent, s.ID):
		return out, s, staysNoSession
	}
	out.Session = s.ID
	root, err := a.files.roots.paneRootNow(ctx, dirs, pane)
	if err != nil {
		return out, s, staysHistory
	}
	hs, ok := a.findHistorySession(root.Root, s.Agent, s.ID)
	if !ok {
		return out, s, staysHistory
	}
	out.Folder = resumeDir(root.Root, hs)
	if switchGOOS == "windows" {
		return out, s, staysWindows
	}
	if s.PID <= 1 || s.ProcStart == "" || !agentProcs.front(s.PID) {
		return out, s, staysNoProcess
	}
	if start, ok := agentProcs.start(s.PID); !ok || start != s.ProcStart {
		return out, s, staysNoProcess
	}
	out.PID, out.Start = s.PID, s.ProcStart
	switch s.Status {
	case "idle", "done":
	case "working":
		return out, s, staysWorking
	case "blocked":
		return out, s, staysDialog
	default:
		return out, s, staysStatus
	}
	// Ctrl+D typed into tmux's copy mode would scroll it.
	if s.InMode {
		return out, s, staysUnread
	}
	target := s.Target
	if target == "" {
		target = pane
	}
	screen, err := wr.Capture(ctx, target)
	if err != nil {
		return out, s, staysUnread
	}
	if why := restingScreen(s.Agent, screen); why != "" {
		return out, s, why
	}
	if a.goesOn(ctx, s) {
		return out, s, staysBackground
	}
	if agentProcs.elsewhere(s, s.PID) {
		return out, s, staysShared
	}
	if out.Mark = conversationMark(ctx, hs); out.Mark == "" {
		return out, s, staysHistory
	}
	return out, s, ""
}

// switchStatusWait is how long an agent's status, or a session known before,
// may stay unknown: a server that just started reads a Codex rollout in the
// background first, and Herdr and OpenCode's service may need a moment too.
var switchStatusWait = 8 * time.Second

// readMovingBy is readMoving, asked again until the time until while what it
// misses may only not be read yet: the status, and the session too when known
// says that the agent had one.
func (a *agentAPI) readMovingBy(ctx context.Context, m Mux, pane string, known bool, until time.Time) (movingAgent, AgentSession, string) {
	for {
		out, s, stays := a.readMoving(ctx, m, pane)
		if stays != staysStatus && (!known || stays != staysNoSession) || !time.Now().Before(until) || taskSleep(ctx, 100*time.Millisecond) != nil {
			return out, s, stays
		}
	}
}

// agentIn is the agent in pane of m, with its process also where the backend
// names none (Claude Code on Herdr), and with its session read from that
// process where the backend does not know it (Herdr without its Claude Code
// integration).
func agentIn(ctx context.Context, m Mux, pane string) (AgentSession, bool, error) {
	wr, ok := m.(agentWriter)
	if !ok {
		return AgentSession{}, false, errAgentUnsupported
	}
	s, found, err := wr.AgentSessionNow(ctx, pane)
	if err != nil || found && s.ID != "" && s.PID != 0 {
		return s, found, err
	}
	tm, ok := m.(taskMux)
	if !ok {
		return s, found, nil
	}
	_, root, _, err := tm.IdleShell(ctx, pane)
	if err != nil {
		return s, found, nil
	}
	p, ok := agentProcs.under(root)
	if !ok || found && p.agent != s.Agent {
		return s, found, nil
	}
	own, known := agentProcs.session(p)
	switch {
	case found && s.ID != "":
		// OpenCode's process names a session only when it was started with one.
		if p.agent == "opencode" && p.opencodeSession == "" {
			break
		}
		if !known || own.ID != s.ID {
			return s, true, nil
		}
	case !known:
		return s, found, nil
	default:
		s, found = own, true
		s.Target = pane
	}
	s.PID, s.ProcStart = p.pid, p.procStart
	return s, found, nil
}

// goesOn: s, at rest, still goes on by itself: a background command, a
// wakeup it set, or an OpenCode subagent.
func (a *agentAPI) goesOn(ctx context.Context, s AgentSession) bool {
	switch s.Agent {
	case "claude":
		wakeup, background := a.subagentState.waiting(s.ID+"\x00"+s.ClaudeDir, s)
		return background || wakeup.Add(wakeupGrace).After(time.Now()) && !wakeup.IsZero()
	case "opencode":
		c, err := opencodeConnect()
		if err != nil {
			return true
		}
		runs, err := opencodeSubagentRuns(ctx, c, s.ID)
		return runs || err != nil
	}
	return false
}

// opencodeSubagentRuns: a subagent of session id, at any depth, works.
func opencodeSubagentRuns(ctx context.Context, c *opencodeClient, id string) (bool, error) {
	active, err := opencodeActiveNow(c)
	if err != nil {
		return false, err
	}
	for sid := range active {
		for seen := map[string]bool{}; sid != "" && !seen[sid]; {
			if sid == id {
				return true, nil
			}
			seen[sid] = true
			s, err := c.session(ctx, sid)
			if err != nil {
				return false, err
			}
			sid = s.ParentID
		}
	}
	return false, nil
}

// restingScreen is why the agent whose screen this is may not be ended, ""
// when it shows its empty input box and nothing that goes on.
func restingScreen(agent, screen string) string {
	if agent == "opencode" {
		return opencodeScreen(screen)
	}
	sc := readAgentScreen(agent, screen)
	switch {
	case sc.prompt != nil:
		return staysDialog
	case sc.working:
		return staysWorking
	case sc.activity != nil && sc.activity.Background != "":
		return staysBackground
	case len(sc.queued) > 0:
		return staysDraft
	}
	switch input, _ := shownDraft(sc); input {
	case inputEmpty:
		return ""
	case inputDraft:
		return staysDraft
	}
	return staysUnread
}

// opencodeScreen is restingScreen for OpenCode (2.7.0), whose input box is
// the block of rows behind a "┃" that a "╹▀▀▀" row closes, the last one
// naming the agent and its model. A sidebar is right of the box's width.
func opencodeScreen(screen string) string {
	lines := parseScreen(screen)
	end, left, width := -1, 0, 0
	for i := len(lines) - 1; i >= 0 && end < 0; i-- {
		r := []rune(lines[i].text)
		at := slices.Index(r, '╹')
		if at < 0 {
			continue
		}
		w := 0
		for at+1+w < len(r) && r[at+1+w] == '▀' {
			w++
		}
		if w >= 10 {
			end, left, width = i, at, w
		}
	}
	row := func(i int) (string, bool) {
		r := []rune(lines[i].text)
		if len(r) <= left || r[left] != '┃' {
			return "", false
		}
		return strings.TrimSpace(string(r[left+1 : min(left+1+width, len(r))])), true
	}
	if end < 2 {
		return staysUnread
	}
	if model, ok := row(end - 1); !ok || model == "" {
		return staysUnread
	}
	rows := 0
	for i := end - 2; i >= 0; i-- {
		text, ok := row(i)
		if !ok {
			break
		}
		if rows++; text != "" {
			return staysDraft
		}
	}
	if rows == 0 {
		return staysUnread
	}
	return ""
}

// conversationMark tells one state of hs's conversation from the next; ""
// when it cannot be read.
func conversationMark(ctx context.Context, hs historySession) string {
	if hs.Agent == "opencode" {
		c, err := opencodeConnect()
		if err != nil {
			return ""
		}
		s, err := c.session(ctx, hs.ID)
		if err != nil {
			return ""
		}
		return strconv.FormatInt(s.Time.Updated, 10)
	}
	fi, err := os.Stat(hs.path)
	if err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	return strconv.FormatInt(fi.Size(), 10) + ":" + strconv.FormatInt(fi.ModTime().UnixNano(), 10)
}

// addAgents fills the agents of l, read from snap, with what the switch needs
// to take them along.
func (a *agentAPI) addAgents(ctx context.Context, l *backendLayout, snap Snapshot) {
	l.AgentsRead = true
	panes := map[string]snapPane{}
	for _, p := range snapshotPanes(snap) {
		panes[p.pane.ID] = p
	}
	seen := map[string]*layoutAgent{}
	// The first look at each starts what is read in the background, so one
	// wait is enough for them all.
	type look struct {
		moving movingAgent
		stays  string
	}
	looks := map[string]look{}
	for _, g := range l.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.Agent != "" {
					m, _, stays := a.readMoving(ctx, a.m, p.readAs())
					looks[p.readAs()] = look{m, stays}
				}
			}
		}
	}
	until := time.Now().Add(switchStatusWait)
	for id, k := range looks {
		if k.stays == staysStatus {
			k.moving, _, k.stays = a.readMovingBy(ctx, a.m, id, false, until)
			looks[id] = k
		}
	}
	for gi := range l.Groups {
		for ti := range l.Groups[gi].Tabs {
			for pi := range l.Groups[gi].Tabs[ti].Panes {
				lp := &l.Groups[gi].Tabs[ti].Panes[pi]
				if lp.Agent == "" {
					continue
				}
				m, stays := looks[lp.readAs()].moving, looks[lp.readAs()].stays
				la := &layoutAgent{movingAgent: m, Stays: stays}
				lp.Move = la
				p, ok := panes[lp.readAs()]
				if !ok {
					la.Stays = firstReason(stays, staysNoSession)
					continue
				}
				la.Key, la.Group = p.key(), p.group.ID
				if la.Stays == "" && a.jobBusyWith(la.movingAgent) {
					la.Stays = staysJob
				}
				if m.Session == "" {
					continue
				}
				id := m.Kind + "\x00" + m.Session
				if o := seen[id]; o != nil {
					la.Stays, o.Stays = staysShared, staysShared
				}
				seen[id] = la
			}
		}
	}
}

func firstReason(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// jobBusyWith: Termote itself is at work on a job of m: it starts or resumes
// it, has its prompt still to type, runs its check, or types it an answer.
func (a *agentAPI) jobBusyWith(m movingAgent) bool {
	if a.jobs == nil {
		return false
	}
	f, ok := a.jobs.file()
	if !ok {
		return true
	}
	for _, j := range f.Jobs {
		if j.Agent == nil || !m.is(*j.Agent) {
			continue
		}
		if j.leasing() || j.checking() || j.Dispatch != nil && j.Dispatch.Prompt || a.dispatch != nil && a.dispatch.busy(j.ID) {
			return true
		}
	}
	return slices.ContainsFunc(f.Asks, func(q ask) bool {
		return m.is(q.Agent) && q.Delivering != nil && !q.Delivering.abandoned(a.jobs.now(), askClaim{})
	})
}

// is reports whether ag records the agent m: its pane and kind, and its
// process, or its session where the backend named no process.
func (m movingAgent) is(ag jobAgent) bool {
	if m.Key == "" || ag.Key != m.Key || ag.Kind != m.Kind {
		return false
	}
	if ag.PID != 0 {
		return ag.PID == m.PID && ag.Start != "" && ag.Start == m.Start
	}
	return ag.Session != "" && ag.Session == m.Session
}

// ctrlD is the end of input.
const ctrlD = "\x04"

// inputEnder types the one Ctrl+D that ends a Codex whose input box is empty.
type inputEnder interface {
	EndInput(ctx context.Context, target string) error
}

// switchEndWait is how long an agent may take to end.
var switchEndWait = 20 * time.Second

// endMoving ends q's agent in left, the backend Termote left, when it is
// still the one q names and its conversation has not changed. It returns why
// the agent stays, "" once its process is gone. With dry nothing is ended.
func (a *agentAPI) endMoving(ctx context.Context, left Mux, q movingAgent, dry bool) string {
	now, s, stays := a.readMovingBy(ctx, left, q.Pane, true, time.Now().Add(switchStatusWait))
	switch {
	case now.Kind != q.Kind || now.Session != q.Session || now.PID != 0 && (now.PID != q.PID || now.Start != q.Start):
		return staysChanged
	case stays != "":
		return stays
	case now.Mark != q.Mark:
		return staysChanged
	case a.jobBusyWith(q):
		return staysJob
	case dry:
		return ""
	}
	var err error
	if q.Kind == "codex" {
		e, ok := left.(inputEnder)
		if !ok {
			return staysNotEnded
		}
		// Right before the key: it would end a shell instead.
		if start, ok := agentProcs.start(q.PID); !ok || start != q.Start || !agentProcs.front(q.PID) {
			return staysChanged
		}
		target := s.Target
		if target == "" {
			target = q.Pane
		}
		err = e.EndInput(ctx, target)
	} else {
		err = agentProcs.end(q.PID, q.Start)
	}
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		logSwitchAgent("end", q, err)
		return staysNotEnded
	}
	for deadline := time.Now().Add(switchEndWait); ; time.Sleep(50 * time.Millisecond) {
		if !processRuns(q) {
			return ""
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return staysNotEnded
		}
	}
}

// processRuns: q's very process is there.
func processRuns(q movingAgent) bool {
	start, ok := agentProcs.start(q.PID)
	return ok && start == q.Start
}
