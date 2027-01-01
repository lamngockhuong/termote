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
// what was made from it, with names, folders and splits. Never a command
// line, an output or a secret. A run cut short goes on from it, a second move
// finds in it what is still there.

const (
	backendSwitchFile = "backend-switch.json"
	backendSwitchLock = "backend-switch.lock"
	// maxSwitchMoves: every ordered pair of the four backends.
	maxSwitchMoves = 12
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
	// Pending is the piece being made: when its answer never came, the next
	// run looks for it before making it again.
	Pending *switchPending `json:"pending,omitempty"`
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
}

type switchTab struct {
	ID     string        `json:"id"`
	Key    string        `json:"key"`
	Name   string        `json:"name,omitempty"`
	Target string        `json:"target,omitempty"`
	Named  bool          `json:"named,omitempty"`
	Panes  []*switchPane `json:"panes"`
	Root   *layoutNode   `json:"root,omitempty"`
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
		if m == nil {
			return false
		}
		for _, g := range m.Groups {
			if g == nil {
				return false
			}
			for _, t := range g.Tabs {
				if t == nil || len(t.Panes) == 0 || slices.Contains(t.Panes, nil) || !t.Root.valid(len(t.Panes), 0) {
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
		m.takeTargets(last)
	}
	return m
}

// takeTargets notes on m what last made from the same things. An id names the
// same workspace only within one run of its backend: after that the name does
// (with the folder, of the first pane), so a tmux started again is not taken
// for another, nor another for it.
func (m *switchMove) takeTargets(last *switchMove) {
	used := map[*switchGroup]bool{}
	sameRun := m.Epoch != "" && m.Epoch == last.Epoch
	pair := func(same func(a, b *switchGroup) bool, ids bool) {
		for _, g := range m.Groups {
			if g.Target != "" {
				continue
			}
			for _, o := range last.Groups {
				if o.Target != "" && !used[o] && same(g, o) {
					used[o] = true
					g.take(o, ids)
					break
				}
			}
		}
	}
	pair(func(a, b *switchGroup) bool {
		// herdr-core makes a new random id for each workspace.
		return a.ID == b.ID && (sameRun || m.From == "hc" || m.Epoch == last.Epoch && a.Name == b.Name)
	}, true)
	if !sameRun {
		pair(func(a, b *switchGroup) bool { return a.Name == b.Name && a.folder() == b.folder() }, false)
	}
}

func (g *switchGroup) folder() string {
	if len(g.Tabs) == 0 {
		return ""
	}
	return g.Tabs[0].Panes[0].Folder
}

// take notes on g what was made from o, the same workspace before; ids: the
// tabs and panes have kept their ids.
func (g *switchGroup) take(o *switchGroup, ids bool) {
	g.Target, g.TargetName = o.Target, o.TargetName
	used := map[*switchTab]bool{}
	for _, t := range g.Tabs {
		for _, ot := range o.Tabs {
			if used[ot] || ot.Target == "" {
				continue
			}
			if ids && t.Key != ot.Key || !ids && (t.Name != ot.Name || t.Panes[0].Folder != ot.Panes[0].Folder) {
				continue
			}
			used[ot] = true
			t.Target, t.Named = ot.Target, ot.Named
			for i, p := range t.Panes {
				for j, op := range ot.Panes {
					if ids && p.ID == op.ID || !ids && i == j && p.Folder == op.Folder {
						p.Target, p.TargetTab, p.Named = op.Target, op.TargetTab, op.Named
					}
				}
			}
			break
		}
	}
}
