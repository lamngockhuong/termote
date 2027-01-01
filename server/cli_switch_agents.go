package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Taking agents along with termote backend switch (--agents, or a yes of its
// own): each idle agent is ended in the backend left and its conversation
// resumed in the pane made for it, one at a time, once the new backend runs
// and has its workspaces. Until then none is touched. What each step did is in
// the record before the next begins; the server does the steps
// (switch_agent_routes.go).

// switchAgentResult is an agent in switch --json: State moves (--dry-run),
// moved, stays or failed (ended and not resumed), Reason why (a code), Command
// how to resume it by hand.
type switchAgentResult struct {
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
	// Tab tells it from others of the same name in the workspace, else "".
	Tab     string `json:"tab,omitempty"`
	State   string `json:"state"`
	Reason  string `json:"reason,omitempty"`
	Command string `json:"command,omitempty"`
}

const agentMoves = "moves"

// staysWords are the reasons in words, after the agent's name; %s is the
// backend it was to go to (whyStays).
var staysWords = map[string]string{
	staysWindows:      "an agent cannot be ended cleanly on Windows",
	staysKind:         "Termote cannot resume this agent's conversation",
	staysNoSession:    "its conversation is not known",
	staysNoProcess:    "its process is not known for sure",
	staysStatus:       "its status is not known",
	staysWorking:      "it works",
	staysDialog:       "it waits for an answer",
	staysBackground:   "it still has work in the background",
	staysDraft:        "its input box holds a draft",
	staysUnread:       "its input box could not be read",
	staysHistory:      "its conversation was not found",
	staysShared:       "its conversation is open in another process too",
	staysJob:          "Termote works on a job of it",
	staysSelf:         "it runs this command",
	staysSkipped:      "it has no pane to go to",
	staysNew:          "it could not come along when you were asked",
	staysChanged:      "it changed since it was chosen",
	staysGone:         "it ended by itself",
	staysNotEnded:     "it was asked to end and did not",
	staysTarget:       "its pane in %s runs something else",
	staysUnreachable:  "the backend it runs in does not answer",
	staysNotAsked:     "the move goes on without agents",
	staysNoWorkspace:  "its workspace is no longer in %s",
	staysStartedThere: "it did not come along from %s",

	resumeNotFound:   "its conversation was not found from its new pane",
	resumeElsewhere:  "its conversation is open in another process",
	resumeNoShell:    "no shell in its new pane took the command",
	resumeNotStarted: "it did not start again",
}

// whyStays is the reason code in words, for an agent that was to go to the
// backend called to.
func whyStays(code, to string) string {
	return strings.ReplaceAll(staysWords[code], "%s", to)
}

// runsIn names what runs in a workspace: "api: claude", and with a tab
// "api / tests: claude".
func runsIn(workspace, tab, name string) string {
	if tab != "" {
		workspace += " / " + tab
	}
	return plainText(workspace) + ": " + plainText(name)
}

// layoutLabels tell apart, by pane id, what has the same name in one
// workspace of l: by the tab, and by the pane within one.
func layoutLabels(l backendLayout) map[string]string {
	out := map[string]string{}
	for _, g := range l.Groups {
		type at struct{ tab, pane int }
		same := map[string][]at{}
		for ti, t := range g.Tabs {
			for pi, p := range t.Panes {
				if name := p.Agent + p.Program; name != "" {
					same[name] = append(same[name], at{ti, pi})
				}
			}
		}
		for _, list := range same {
			for _, a := range list {
				if len(list) < 2 {
					continue
				}
				number := "tab " + strconv.Itoa(a.tab+1)
				label := cmp.Or(g.Tabs[a.tab].Name, number)
				tabs, panes := false, false
				for _, o := range list {
					tabs = tabs || o.tab != a.tab && g.Tabs[o.tab].Name == g.Tabs[a.tab].Name
					panes = panes || o.tab == a.tab && o.pane != a.pane
				}
				if tabs && label != number {
					label += ", " + number
				}
				if panes {
					label += ", pane " + strconv.Itoa(a.pane+1)
				}
				out[g.Tabs[a.tab].Panes[a.pane].ID] = label
			}
		}
	}
	return out
}

// byHand is the line that resumes a in a shell, "" when its session is not
// known.
func (c *cli) byHand(a *switchAgent) string {
	if !historySessionID(a.Kind, a.Session) {
		return ""
	}
	kind := shellPOSIX
	if c.goos == "windows" {
		kind = shellPwsh
	}
	return resumeCommand(kind, a.Kind, a.Session, false, a.Folder, nil)
}

func (c *cli) agentResult(a *switchAgent, state string) switchAgentResult {
	r := switchAgentResult{Workspace: a.Workspace, Name: a.Kind, Tab: a.Label, State: state, Reason: a.Why}
	if state == agentStays || state == agentFailed {
		r.Command = c.byHand(a)
	}
	return r
}

// planAgents tells every agent of l apart: agentChosen, or agentStays with
// why. With back they return to where they were before came, the move that is
// undone (nil: there was none).
func (c *cli) planAgents(port int, l backendLayout, back bool, came *switchMove) []*switchAgent {
	if !l.AgentsRead {
		return nil
	}
	var out []*switchAgent
	self := ""
	if s, err := c.agentsSnapshot(port); err == nil {
		self = c.selfPaneIn(s)
	}
	parents, labels := gateParents(), layoutLabels(l)
	// This command's own pane as the backend tells it, even where selfPaneIn
	// is not sure: then the agent stays.
	own := []string{self, c.getenv("TMUX_PANE"), c.getenv("HERDR_PANE_ID"), c.getenv("HC_TERMINAL_ID")}
	if n, err := strconv.Atoi(c.getenv("ZELLIJ_PANE_ID")); err == nil {
		own = append(own, zellijPaneID(c.getenv("ZELLIJ_SESSION_NAME"), n))
	}
	for _, g := range l.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.Move == nil {
					continue
				}
				a := &switchAgent{movingAgent: p.Move.movingAgent, State: agentStays, Why: p.Move.Stays,
					Workspace: g.Name, Tab: t.ID, Label: labels[p.ID], Cwd: p.Folder, Epoch: l.Epoch}
				a.Kind = cmp.Or(a.Kind, p.Agent)
				out = append(out, a)
				if back {
					if a.Home = came.homeOf(a); a.Home == nil {
						// On Windows none ever comes along: that is why.
						if a.Why != staysWindows {
							a.Why = staysStartedThere
						}
						continue
					}
				}
				switch {
				case slices.Contains(own, p.ID) || a.PID > 1 && ancestorOf(a.PID, os.Getpid(), parents):
					a.Why = staysSelf
				case a.Why != "":
				case !back && p.Problem != "":
					a.Why = staysSkipped
				default:
					a.State = agentChosen
				}
			}
		}
	}
	return out
}

// homeOf is where a, running in the backend m went to, came from: the same
// process that was resumed there, or the same conversation in its pane.
func (m *switchMove) homeOf(a *switchAgent) *switchAgent {
	if m == nil {
		return nil
	}
	for _, o := range m.Agents {
		if o.State != agentMoved || o.New.Pane != a.Pane || o.Kind != a.Kind ||
			o.Session != a.Session && (o.New.PID != a.PID || o.New.Start != a.Start) {
			continue
		}
		home := *o
		home.Home, home.New, home.Target = nil, nil, ""
		home.State = agentStays
		return &home
	}
	return nil
}

// take adds list to m's agents, in place of what is known of the same
// conversations.
func (m *switchMove) take(list []*switchAgent) {
	m.Agents = slices.DeleteFunc(m.Agents, func(o *switchAgent) bool {
		return slices.ContainsFunc(list, func(a *switchAgent) bool { return a.Kind == o.Kind && a.Session == o.Session })
	})
	m.Agents = append(m.Agents, list...)
}

// chooseAgents reads the agents again, now that hold keeps them still, and
// returns those that come along: what the user was shown, and nothing else.
func (c *cli) chooseAgents(port int, from string, shown []*switchAgent, back bool, came *switchMove, hold *switchHold, res *switchResult) ([]*switchAgent, error) {
	l, err := c.fetchLayout(port, true)
	if err == nil && (l.Backend != from || !l.AgentsRead) {
		err = errors.New("the running Termote changed meanwhile")
	}
	if err != nil {
		return nil, fmt.Errorf("the agents of %s could not be read: %v", res.FromName, err)
	}
	now := c.planAgents(port, l, back, came)
	shownAgain(now, shown)
	chosen := chosenAgents(now)
	res.staying = slices.DeleteFunc(now, func(a *switchAgent) bool { return a.State == agentChosen })
	for _, a := range chosen {
		hold.Panes = append(hold.Panes, a.Pane)
	}
	// None: an empty list would hold every pane.
	if len(chosen) == 0 {
		hold.Panes = []string{""}
	}
	return chosen, c.saveHold(hold)
}

// askAgents asks whether the n agents that can come along do, a question of
// its own: a yes to the move is not one to this.
func (c *cli) askAgents(o *switchOptions, n int) error {
	if o.agents || o.yes || n == 0 || !c.interactive {
		return nil
	}
	o.agents = c.confirm("Take " + oneOrMany(n, "idle agent", "idle agents") + " along too? Each is ended and its conversation goes on in the new terminal")
	return nil
}

// printAdrift names the agents a move cut short ended already.
func (c *cli) printAdrift(res *switchResult, list []*switchAgent) {
	for _, a := range list {
		if a.State != agentChosen {
			fmt.Fprintf(c.out, "Goes on in any case, since its move had begun: %s\n", runsIn(a.Workspace, a.Label, a.Kind))
		}
	}
}

func chosenAgents(list []*switchAgent) []*switchAgent {
	return slices.DeleteFunc(slices.Clone(list), func(a *switchAgent) bool { return a.State != agentChosen })
}

// shownAgain keeps of now only what the user was shown as coming along.
func shownAgain(now, shown []*switchAgent) {
	for _, a := range chosenAgents(now) {
		if !slices.ContainsFunc(shown, func(o *switchAgent) bool {
			return o.State == agentChosen && o.Pane == a.Pane && o.Session == a.Session && o.PID == a.PID && o.Start == a.Start
		}) {
			a.State, a.Why = agentStays, staysNew
		}
	}
}

func (c *cli) setAgents(res *switchResult, list []*switchAgent) {
	res.Agents = nil
	for _, a := range list {
		state := a.State
		if state == agentChosen {
			state = agentMoves
		} else if !a.settled() {
			state = agentFailed
		}
		res.Agents = append(res.Agents, c.agentResult(a, state))
	}
}

// printAgents tells which agents would come along, and with taking why the
// others stay.
func (c *cli) printAgents(res *switchResult, list []*switchAgent, taking bool) {
	line := func(format string, a ...any) { fmt.Fprintf(c.out, format+"\n", a...) }
	names := func(state string) {
		for _, a := range list {
			if a.State != state {
				continue
			}
			s := "  " + runsIn(a.Workspace, a.Label, a.Kind)
			if a.Why != "" {
				s += " (" + whyStays(a.Why, res.Name) + ")"
			}
			fmt.Fprintln(c.out, s)
		}
	}
	n := len(chosenAgents(list))
	if !taking {
		if n > 0 {
			line("%s with --agents: ended in %s, with the conversation going on in %s:", oneOrMany(n, "idle agent can come along", "idle agents can come along"), res.FromName, res.Name)
			names(agentChosen)
		}
		return
	}
	if n == 0 {
		line("No agent can come along.")
	} else {
		line("%s: once %s runs, each is ended in %s and its conversation goes on in %s:", oneOrMany(n, "agent comes along", "agents come along"), res.Name, res.FromName, res.Name)
		names(agentChosen)
		line("They start again in their default permission mode, which may not be the one they ran in.")
	}
	if len(list) > n {
		line("Agents that stay in %s:", res.FromName)
		names(agentStays)
	}
}

// takeHold keeps jobs, checks, answers and messages away from the agents that
// move, until the func it returns is called or this process ends.
func (c *cli) takeHold() (*switchHold, func(), error) {
	start, ok := procStartTime(os.Getpid())
	if !ok {
		return nil, nil, errors.New("this process cannot be told from another one")
	}
	h := &switchHold{PID: os.Getpid(), Start: start}
	if err := c.saveHold(h); err != nil {
		return nil, nil, err
	}
	return h, func() { _ = os.Remove(filepath.Join(c.stateDir(), switchHoldFile)) }, nil
}

func (c *cli) saveHold(h *switchHold) error {
	h.At = time.Now()
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return writeStateFile("backend switch", c.stateDir(), "backend-switch", filepath.Join(c.stateDir(), switchHoldFile), b, false)
}

// agentsMove takes list from one backend to the one Termote runs now.
type agentsMove struct {
	c        *cli
	port     int
	from, to string
	rec      *switchRecord
	hold     *switchHold
	list     []*switchAgent
	backedUp *bool
	// place finds or makes the new pane of an agent, "" with why there is
	// none.
	place func(a *switchAgent) (pane, why string, err error)
	links relinked
}

func (m *agentsMove) save() error { return m.c.saveSwitchRecord(m.rec) }

// run moves every agent not settled yet. It returns an error when it could
// not go on; the same command does then.
func (m *agentsMove) run() error {
	// Not between the end of an agent and its resume.
	held := make(chan os.Signal, 4)
	signal.Notify(held, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(held)
	for _, a := range m.list {
		if a.settled() {
			continue
		}
		select {
		case <-held:
			return errors.New("interrupted")
		default:
		}
		if err := m.one(a); err != nil {
			return err
		}
	}
	return nil
}

func (m *agentsMove) step(op string, a *switchAgent, fill func(q *switchAgentRequest)) (switchAgentAnswer, error) {
	q := switchAgentRequest{Backend: m.to, From: m.from, Op: op, Agent: a.movingAgent, Target: a.Target}
	if fill != nil {
		fill(&q)
	}
	rep, err := m.c.agentsCall(m.port, http.MethodPost, switchAgentRoute, q, switchAgentMost()+5*time.Second)
	if err != nil {
		return switchAgentAnswer{}, err
	}
	if rep.status != http.StatusOK {
		return switchAgentAnswer{}, agentsRefusal(rep)
	}
	return decodeSwitchAnswer(rep.body)
}

// one takes a through the steps left of its move.
func (m *agentsMove) one(a *switchAgent) error {
	to := func(state, why string) error {
		a.State, a.Why = state, why
		return m.save()
	}
	for !a.settled() {
		var err error
		switch a.State {
		case agentChosen:
			if a.Target == "" {
				var why string
				if a.Target, why, err = m.place(a); err != nil {
					return err
				}
				if why != "" {
					err = to(agentStays, why)
					break
				}
				if err := m.save(); err != nil {
					return err
				}
			}
			if !slices.Contains(m.hold.Panes, a.Target) {
				m.hold.Panes = append(m.hold.Panes, a.Target)
				if err := m.c.saveHold(m.hold); err != nil {
					return err
				}
			}
			// Gone by now: somebody else ended it, and it is not resumed.
			ans, e := m.step("check", a, nil)
			if e != nil {
				return e
			}
			if ans.Stays != "" {
				err = to(agentStays, ans.Stays)
				break
			}
			err = to(agentEnding, "")
		case agentEnding:
			ans, e := m.step("end", a, nil)
			if e != nil {
				return e
			}
			if ans.Stays != "" && ans.Stays != staysGone {
				err = to(agentStays, ans.Stays)
				break
			}
			err = to(agentEnded, "")
		case agentEnded:
			err = to(agentResuming, "")
		case agentResuming:
			ans, e := m.step("resume", a, nil)
			if e != nil {
				return e
			}
			if ans.New == nil {
				err = to(agentFailed, cmp.Or(ans.Failed, resumeNotStarted))
				break
			}
			a.New = ans.New
			err = to(agentResumed, "")
		case agentResumed:
			if !*m.backedUp {
				if _, err := m.step("backup", a, nil); err != nil {
					return err
				}
				*m.backedUp = true
				if err := m.save(); err != nil {
					return err
				}
			}
			ans, e := m.step("relink", a, func(q *switchAgentRequest) { q.New = *a.New })
			if e != nil {
				return e
			}
			if ans.New == nil {
				err = to(agentFailed, cmp.Or(ans.Failed, resumeNotStarted))
				break
			}
			m.links.add(ans.Links)
			if ans.Unseen {
				how := ""
				if m.to == "herdr" {
					how = ": install Herdr's integration for it"
				}
				m.c.warnf("%s: %s does not say which conversation it runs, so Termote cannot follow its jobs there yet%s", runsIn(a.Workspace, a.Label, a.Kind), m.c.backendName(m.to), how)
			}
			err = to(agentMoved, "")
		default:
			return fmt.Errorf("the record names a step %q this Termote does not know", a.State)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// moveAgents takes move's agents to the panes made for them.
func (c *cli) moveAgents(port int, rec *switchRecord, move *switchMove, hold *switchHold, res *switchResult) error {
	list := slices.DeleteFunc(slices.Clone(move.Agents), func(a *switchAgent) bool { return a.settled() })
	m := &agentsMove{c: c, port: port, from: move.From, to: move.To, rec: rec, hold: hold, list: list, backedUp: &move.BackedUp,
		place: func(a *switchAgent) (string, string, error) {
			if p := move.paneOf(a.Pane); p != nil && p.Target != "" {
				return p.Target, "", nil
			}
			return "", staysSkipped, nil
		}}
	err := m.run()
	c.setAgents(res, append(list, res.staying...))
	res.Links = m.links
	if err != nil {
		return err
	}
	move.Done = true
	return c.saveSwitchRecord(rec)
}

func (m *switchMove) paneOf(id string) *switchPane {
	for _, g := range m.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.ID == id {
					return p
				}
			}
		}
	}
	return nil
}

// returnAgents takes came's agents back to where they were: their pane when it
// still waits there at an empty prompt, else a new tab of the same workspace.
func (c *cli) returnAgents(port int, rec *switchRecord, came *switchMove, hold *switchHold, res *switchResult) error {
	l, err := c.fetchBackendLayout(port)
	if err == nil && l.Backend != came.From {
		err = fmt.Errorf("Termote runs %s now", c.backendName(l.Backend))
	}
	if err != nil {
		return err
	}
	list := slices.DeleteFunc(slices.Clone(came.Back.Agents), func(a *switchAgent) bool { return a.settled() })
	m := &agentsMove{c: c, port: port, from: came.To, to: came.From, rec: rec, hold: hold, list: list, backedUp: &came.Back.BackedUp}
	m.place = func(a *switchAgent) (string, string, error) {
		pane, group := a.Home.stillAt(l)
		if group == "" {
			return "", staysNoWorkspace, nil
		}
		if pane != "" && !slices.ContainsFunc(m.list, func(o *switchAgent) bool { return o != a && o.Target == pane }) {
			ans, err := m.step("ready", a, func(q *switchAgentRequest) { q.Target, q.Empty = pane, true })
			if err != nil || ans.Stays == "" {
				return pane, "", err
			}
		}
		// Before a tab is made for nothing.
		ans, err := m.step("check", a, nil)
		if err != nil || ans.Stays != "" {
			return "", ans.Stays, err
		}
		ans, err = m.step("tab", a, func(q *switchAgentRequest) { q.Group = group })
		return ans.Target, "", err
	}
	err = m.run()
	c.setAgents(res, append(list, res.staying...))
	res.Links = m.links
	if err != nil {
		return err
	}
	came.Back.Done = true
	// What went back is no longer there to go back again.
	for _, a := range list {
		if a.State != agentStays {
			came.Agents = slices.DeleteFunc(came.Agents, func(o *switchAgent) bool { return o.New != nil && o.New.Pane == a.Pane })
		}
	}
	return c.saveSwitchRecord(rec)
}

// stillAt is a's pane in l ("" when it is not the same one any more, or runs
// something) and its workspace there. An id counts within one run of its
// backend only; after that the workspace's name does, when one has it.
func (a *switchAgent) stillAt(l backendLayout) (pane, group string) {
	byName := ""
	for _, g := range l.Groups {
		if g.ID == a.Group && a.Epoch == l.Epoch && (a.Epoch != "" || g.Name == a.Workspace) {
			for _, t := range g.Tabs {
				for _, p := range t.Panes {
					if p.ID == a.Pane && p.Agent == "" && p.Program == "" && sameFolder(p.Folder, a.Cwd) {
						pane = p.ID
					}
				}
			}
			return pane, g.ID
		}
		if g.Name == a.Workspace {
			if byName != "" {
				byName = "\x00"
				continue
			}
			byName = g.ID
		}
	}
	if byName == "\x00" {
		byName = ""
	}
	return "", byName
}

// sayAgents tells what became of the agents that were to come along.
func (c *cli) sayAgents(res *switchResult) {
	moved := 0
	for _, a := range res.Agents {
		if a.State == agentMoved {
			moved++
		}
	}
	if moved > 0 {
		c.infof("%s in %s now, in the default permission mode, which may not be the one used before", oneOrMany(moved, "agent goes on", "agents go on"), res.Name)
	}
	for _, a := range res.Agents {
		who := runsIn(a.Workspace, a.Tab, a.Name)
		switch a.State {
		case agentFailed:
			c.warnf("%s was ended in %s and does not run in %s (%s). Resume it with: %s", who, res.FromName, res.Name, whyStays(a.Reason, res.Name), a.Command)
		case agentStays:
			c.infof("%s stays in %s: %s", who, res.FromName, whyStays(a.Reason, res.Name))
			if a.Command != "" && a.Reason != staysGone {
				c.infof("  To take it along by hand, end it there, then: %s", a.Command)
			} else if a.Command != "" {
				c.infof("  To resume it: %s", a.Command)
			}
		}
	}
	l := res.Links
	if l.Jobs+l.Owned+l.Asks > 0 {
		c.infof("Follow their agents: %s, %s", plural(max(l.Jobs, l.Owned), "job"), plural(l.Asks, "question"))
	}
	if l.Grants > 0 {
		c.warnf("%s ended: what you allowed was for the agent as it ran before", plural(l.Grants, "grant"))
	}
	if l.Runs > 0 {
		c.warnf("Termote no longer checks or resumes the agents of %s it had started: look at them yourself", plural(l.Runs, "job"))
	}
}

// warnAdrift names the agents an earlier move ended and did not resume.
func (c *cli) warnAdrift(m *switchMove) {
	if m == nil {
		return
	}
	list := m.Agents
	if m.Back != nil {
		list = slices.Concat(list, m.Back.Agents)
	}
	for _, a := range list {
		if a.adrift() {
			c.warnf("An earlier move was cut short at %s. If it does not run, resume it with: %s", runsIn(a.Workspace, a.Label, a.Kind), c.byHand(a))
		}
	}
}

// waitSwitch waits while termote backend switch takes agents along, at most
// until deadline. held: it did; not ok: another part ended the wait.
func (c *cli) waitSwitch(deadline time.Time) (held, ok bool) {
	if c.machine.id != "" {
		return false, true
	}
	for readSwitchHold(c.stateDir()) != nil && time.Now().Before(deadline) {
		held = true
		if !c.waitPause() {
			return held, false
		}
	}
	return held, true
}

// followSwitch gives w the panes its agents have in s, the backend Termote
// uses now, and returns their keys.
func (c *cli) followSwitch(s Snapshot, w *waitPanes) []string {
	rec, err := c.loadSwitchRecord()
	if err != nil {
		return w.keys
	}
	moved := map[string]*movingAgent{}
	for _, m := range rec.Moves {
		list := m.Agents
		if m.From == s.Backend && m.Back != nil {
			list = m.Back.Agents
		} else if m.To != s.Backend {
			continue
		}
		for _, a := range list {
			if a.State == agentMoved {
				moved[a.Key] = a.New
			}
		}
	}
	var keys []string
	for _, key := range w.keys {
		if n := moved[key]; n != nil {
			if p, ok := findPaneByKey(s, n.Key); ok {
				ref, id := w.name(s, key)
				fmt.Fprintf(c.out, "%s (%s) goes on in %s (%s)\n", ref, id, plainText(p.ref()), plainText(p.pane.ID))
				key = n.Key
				w.seen[key] = p
			}
		}
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	w.keys = keys
	return keys
}
