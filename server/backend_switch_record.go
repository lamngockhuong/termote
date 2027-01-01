package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
)

// What termote backend switch keeps in <stateDir>/backend-switch.json (0600):
// for each pair of backends the last move, the ids of what was read and of
// what was made from it, with names, folders and splits, and the agents that
// went along: kind, session id, folder, process id and start time. Never a
// command line, an output, a prompt or a secret. A run cut short goes on from
// it, a second move finds in it what is still there.

const (
	backendSwitchFile = "backend-switch.json"
	backendSwitchLock = "backend-switch.lock"
	// maxSwitchMoves: every ordered pair of the four backends.
	maxSwitchMoves = 12
	// maxSwitchAgents bounds the agents of earlier moves kept in one.
	maxSwitchAgents = 200
)

type switchRecord struct {
	Version int           `json:"version"`
	Moves   []*switchMove `json:"moves"`
}

// switchMove is the last move of a user from From to To.
type switchMove struct {
	From string `json:"from"`
	To   string `json:"to"`
	// At is when it was last run (RFC 3339, UTC).
	At string `json:"at"`
	// Done: everything that could be made was. Until then a run goes on.
	Done bool `json:"done"`
	// Epoch is the run of From's server the ids were read in
	// (backendLayout.Epoch).
	Epoch  string         `json:"epoch,omitempty"`
	Groups []*switchGroup `json:"groups"`
	// Gone are workspaces made by an earlier move that From did not have at
	// this one, while they are in To: only to know them when they are back in
	// From. They are not made, nor counted.
	Gone []*switchGroup `json:"gone,omitempty"`
	// Pending is the piece being made: when its answer never came, the next
	// run looks for it before making it again.
	Pending *switchPending `json:"pending,omitempty"`
	// Agents are the ones that go along, and those an earlier move took that
	// are still in To. Back is the last way back, for those that returned.
	Agents []*switchAgent `json:"agents,omitempty"`
	Back   *switchBack    `json:"back,omitempty"`
	// BackedUp: the job ledger was copied before its first relink.
	BackedUp bool `json:"backedUp,omitempty"`
}

// switchBack is a way back from To to From that takes agents along.
type switchBack struct {
	At       string         `json:"at"`
	Done     bool           `json:"done"`
	BackedUp bool           `json:"backedUp,omitempty"`
	Agents   []*switchAgent `json:"agents"`
}

// switchAgent is an agent that goes along: where and what it was when it was
// chosen, and how far its move is (State).
type switchAgent struct {
	movingAgent
	State string `json:"state"`
	// Why is why it stayed, or was not resumed (a code).
	Why string `json:"why,omitempty"`
	// Workspace is its workspace's name, Tab its tab there, Label how that tab
	// is called when it tells two agents apart (layoutLabels), Cwd the pane's
	// folder, Epoch the run of the backend these ids are of.
	Workspace string `json:"workspace,omitempty"`
	Tab       string `json:"tab,omitempty"`
	Label     string `json:"label,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
	Epoch     string `json:"epoch,omitempty"`
	// Home is where it was before it came along, for the way back.
	Home *switchAgent `json:"home,omitempty"`
	// Target is its new pane, New the agent that runs there.
	Target string       `json:"target,omitempty"`
	New    *movingAgent `json:"new,omitempty"`
}

// The states of a switchAgent, each saved before its step begins: a run cut
// short goes on from there.
const (
	agentChosen   = "chosen"
	agentEnding   = "ending"   // it is asked to end
	agentEnded    = "ended"    // its process is gone
	agentResuming = "resuming" // its resume line is typed
	agentResumed  = "resumed"  // it runs in Target; its jobs follow
	agentMoved    = "moved"
	agentStays    = "stays"
	agentFailed   = "failed" // ended, and not resumed
)

// settled: nothing of a's move is left to do.
func (a *switchAgent) settled() bool {
	return a.State == agentMoved || a.State == agentStays || a.State == agentFailed
}

// adrift: a was ended and does not run again yet, as far as is known.
func (a *switchAgent) adrift() bool {
	return a.State == agentEnding || a.State == agentEnded || a.State == agentResuming
}

func allSettled(list []*switchAgent) bool {
	return !slices.ContainsFunc(list, func(a *switchAgent) bool { return !a.settled() })
}

// valid: what would reach a request or a command line has the form it must
// have.
func (a *switchAgent) valid() bool {
	return a != nil && historySessionID(a.Kind, a.Session) && (a.Home == nil || a.Home.Home == nil && a.Home.valid()) &&
		(a.New == nil || a.New.Kind == a.Kind) && (a.New != nil || a.State != agentMoved && a.State != agentResumed)
}

// switchGroup is a workspace: ID in From, Target in To ("" until made).
type switchGroup struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Target string `json:"target,omitempty"`
	// TargetName is the name it got in To.
	TargetName string `json:"targetName,omitempty"`
	// Fresh: Target was made, and its first tab is not noted yet.
	Fresh bool         `json:"fresh,omitempty"`
	Tabs  []*switchTab `json:"tabs"`
	// Gone: as switchMove.Gone, for its tabs.
	Gone []*switchTab `json:"gone,omitempty"`
}

type switchTab struct {
	ID     string        `json:"id"`
	Key    string        `json:"key"`
	Name   string        `json:"name,omitempty"`
	Target string        `json:"target,omitempty"`
	Named  bool          `json:"named,omitempty"`
	Panes  []*switchPane `json:"panes"`
	Root   *layoutNode   `json:"root,omitempty"`
	// Gone: as switchMove.Gone, for its panes.
	Gone []*switchPane `json:"gone,omitempty"`
}

type switchPane struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Folder string `json:"folder,omitempty"`
	Target string `json:"target,omitempty"`
	// TargetTab is the pane's own tab, where To cannot split.
	TargetTab string `json:"targetTab,omitempty"`
	Named     bool   `json:"named,omitempty"`
	// Skipped is why it was not made (layoutPaneInfo.Problem).
	Skipped string `json:"skipped,omitempty"`
}

// switchPending is a request sent: what it makes, in which group or tab of
// To, and the ids there before it.
type switchPending struct {
	Op     string   `json:"op"`
	Parent string   `json:"parent,omitempty"`
	Folder string   `json:"folder,omitempty"`
	Before []string `json:"before"`
}

func (c *cli) switchRecordPath() string { return filepath.Join(c.stateDir(), backendSwitchFile) }

// loadSwitchRecord reads the record; none is an empty one. One that cannot be
// read stops the switch: a move without it could make everything again.
func (c *cli) loadSwitchRecord() (*switchRecord, error) {
	r := &switchRecord{Version: 1}
	b, err := readStateFile(c.switchRecordPath())
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err == nil {
		err = json.Unmarshal(b, r)
	}
	if err == nil && r.Version != 1 {
		err = fmt.Errorf("version %d is not one this Termote knows", r.Version)
	}
	if err == nil && !r.valid() {
		err = errors.New("it is damaged")
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read the record of the last move, %s (%v); move that file away to start afresh: the workspaces made before would then be made again", c.switchRecordPath(), err)
	}
	return r, nil
}

// valid: every pointer the switch follows is there, and each split names
// panes of its tab.
func (r *switchRecord) valid() bool {
	for _, m := range r.Moves {
		if m == nil || slices.ContainsFunc(m.Agents, func(a *switchAgent) bool { return !a.valid() }) ||
			m.Back != nil && slices.ContainsFunc(m.Back.Agents, func(a *switchAgent) bool { return !a.valid() }) {
			return false
		}
		for _, g := range slices.Concat(m.Groups, m.Gone) {
			if g == nil {
				return false
			}
			for _, t := range slices.Concat(g.Tabs, g.Gone) {
				if t == nil || len(t.Panes) == 0 || slices.Contains(t.Panes, nil) || slices.Contains(t.Gone, nil) || !t.Root.valid(len(t.Panes), 0) {
					return false
				}
			}
		}
	}
	return true
}

func (n *layoutNode) valid(panes, depth int) bool {
	if n == nil || depth > 256 {
		return false
	}
	if n.Split == "" {
		return n.Pane >= 0 && n.Pane < panes
	}
	return n.A.valid(panes, depth+1) && n.B.valid(panes, depth+1)
}

func (c *cli) saveSwitchRecord(r *switchRecord) error {
	if err := c.ensureStateDir(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeStateFile("backend switch", c.stateDir(), "backend-switch", c.switchRecordPath(), b, false)
}

// move is the last move from one backend to another, nil when there is none.
func (r *switchRecord) move(from, to string) *switchMove {
	for _, m := range r.Moves {
		if m.From == from && m.To == to {
			return m
		}
	}
	return nil
}

// put keeps m as the last move of its pair.
func (r *switchRecord) put(m *switchMove) {
	r.Moves = slices.DeleteFunc(r.Moves, func(o *switchMove) bool { return o.From == m.From && o.To == m.To })
	r.Moves = append(r.Moves, m)
	if n := len(r.Moves) - maxSwitchMoves; n > 0 {
		r.Moves = r.Moves[n:]
	}
}

// drop forgets m.
func (r *switchRecord) drop(m *switchMove) {
	r.Moves = slices.DeleteFunc(r.Moves, func(o *switchMove) bool { return o == m })
}

// newSwitchMove is the move of everything l holds to another backend. What
// last (the move before, or nil) made from the same workspaces, tabs and
// panes stays noted.
func newSwitchMove(l backendLayout, to string, last *switchMove) *switchMove {
	m := &switchMove{From: l.Backend, To: to, Epoch: l.Epoch, Groups: []*switchGroup{}}
	for _, g := range l.Groups {
		sg := &switchGroup{ID: g.ID, Name: g.Name}
		for _, t := range g.Tabs {
			st := &switchTab{ID: t.ID, Key: t.Key, Name: t.Name, Root: t.Root}
			for _, p := range t.Panes {
				st.Panes = append(st.Panes, &switchPane{ID: p.ID, Name: p.Name, Folder: p.Folder, Skipped: p.Problem})
			}
			sg.Tabs = append(sg.Tabs, st)
		}
		m.Groups = append(m.Groups, sg)
	}
	if last != nil {
		m.Pending = last.Pending
		for _, a := range last.Agents {
			if a.State == agentMoved && len(m.Agents) < maxSwitchAgents {
				m.Agents = append(m.Agents, a)
			}
		}
		m.takeTargets(last)
	}
	return m
}

// takeTargets notes on m what last made from the same things. An id names the
// same workspace only within one run of its backend: after that the name does
// (with the folder, of the first pane), so a tmux started again is not taken
// for another, nor another for it. What last made and m does not have goes to
// m.Gone; an entry of it is known by name and folder alone, its ids are of
// any earlier run.
func (m *switchMove) takeTargets(last *switchMove) {
	used := map[*switchGroup]bool{}
	sameRun := m.Epoch != "" && m.Epoch == last.Epoch
	pair := func(from []*switchGroup, same func(a, b *switchGroup) bool, ids bool) {
		for _, g := range m.Groups {
			if g.Target != "" {
				continue
			}
			for _, o := range from {
				if o.Target != "" && !used[o] && same(g, o) {
					used[o] = true
					g.take(o, ids)
					break
				}
			}
		}
	}
	alike := func(a, b *switchGroup) bool { return a.Name == b.Name && a.folder() == b.folder() }
	pair(last.Groups, func(a, b *switchGroup) bool {
		// herdr-core makes a new random id for each workspace.
		return a.ID == b.ID && (sameRun || m.From == "hc" || m.Epoch == last.Epoch && a.Name == b.Name)
	}, true)
	if !sameRun {
		pair(last.Groups, alike, false)
	}
	pair(last.Gone, alike, false)
	for _, o := range slices.Concat(last.Groups, last.Gone) {
		if o.Target != "" && !used[o] {
			m.Gone = append(m.Gone, o)
		}
	}
}

func (g *switchGroup) folder() string {
	if len(g.Tabs) == 0 {
		return ""
	}
	return g.Tabs[0].Panes[0].Folder
}

// take notes on g what was made from o, the same workspace before; ids: the
// tabs and panes have kept their ids. o stays as it is: a switch that fails
// puts its move back.
func (g *switchGroup) take(o *switchGroup, ids bool) {
	g.Target, g.TargetName = o.Target, o.TargetName
	used := map[*switchTab]bool{}
	pair := func(from []*switchTab, same func(a, b *switchTab) bool, ids bool) {
		for _, t := range g.Tabs {
			if t.Target != "" {
				continue
			}
			for _, ot := range from {
				if ot.Target != "" && !used[ot] && same(t, ot) {
					used[ot] = true
					t.take(ot, ids)
					break
				}
			}
		}
	}
	alike := func(a, b *switchTab) bool {
		return a.Name == b.Name && a.Panes[0].Folder == b.Panes[0].Folder
	}
	if ids {
		pair(o.Tabs, func(a, b *switchTab) bool { return a.Key == b.Key }, true)
	} else {
		pair(o.Tabs, alike, false)
	}
	pair(o.Gone, alike, false)
	for _, ot := range slices.Concat(o.Tabs, o.Gone) {
		if ot.Target != "" && !used[ot] {
			g.Gone = append(g.Gone, ot)
		}
	}
}

// take is switchGroup.take for a tab.
func (t *switchTab) take(o *switchTab, ids bool) {
	t.Target, t.Named = o.Target, o.Named
	used := map[*switchPane]bool{}
	pair := func(from []*switchPane, same func(i, j int, a, b *switchPane) bool) {
		for i, p := range t.Panes {
			if p.Target != "" {
				continue
			}
			for j, op := range from {
				if op.Target != "" && !used[op] && same(i, j, p, op) {
					used[op] = true
					p.Target, p.TargetTab, p.Named = op.Target, op.TargetTab, op.Named
					break
				}
			}
		}
	}
	pair(o.Panes, func(i, j int, a, b *switchPane) bool {
		return ids && a.ID == b.ID || !ids && i == j && a.Folder == b.Folder
	})
	pair(o.Gone, func(_, _ int, a, b *switchPane) bool { return a.Folder == b.Folder })
	for _, op := range slices.Concat(o.Panes, o.Gone) {
		if op.Target != "" && !used[op] {
			t.Gone = append(t.Gone, op)
		}
	}
}
