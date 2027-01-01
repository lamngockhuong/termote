package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Making a move's workspaces in the backend Termote runs now
// (backendLayoutRoute). The record is saved before each request (Pending) and
// after each answer, so a run that stops anywhere goes on where it was:
// nothing is made twice, and nothing that Termote did not make is touched.

// recreateWait bounds one request of the recreation, past the server's own
// bound.
const recreateWait = 2*muxTimeout + 5*time.Second

type switchRun struct {
	c     *cli
	port  int
	rec   *switchRecord
	move  *switchMove
	res   *switchResult
	live  backendLayout
	split bool
}

// recreateMove makes what move holds and the backend does not have yet.
func (c *cli) recreateMove(port int, rec *switchRecord, move *switchMove, res *switchResult) error {
	r := &switchRun{c: c, port: port, rec: rec, move: move, res: res}
	if err := r.read(); err != nil {
		return err
	}
	r.split = r.live.CanSplit
	if err := r.settlePending(); err != nil {
		return err
	}
	r.forgetGone()
	for _, g := range move.Groups {
		if err := r.group(g); err != nil {
			return err
		}
	}
	move.Done = allSettled(move.Agents)
	return c.saveSwitchRecord(rec)
}

func (r *switchRun) read() error {
	l, err := r.c.fetchBackendLayout(r.port)
	if err != nil {
		return err
	}
	if l.Backend != r.move.To {
		return fmt.Errorf("Termote runs %s now", r.c.backendName(l.Backend))
	}
	r.live = l
	return nil
}

func (c *cli) fetchBackendLayout(port int) (backendLayout, error) {
	return c.fetchLayout(port, false)
}

// fetchLayout is fetchBackendLayout, with agents what the switch needs to take
// each along.
func (c *cli) fetchLayout(port int, agents bool) (backendLayout, error) {
	var l backendLayout
	if agents {
		err := c.agentsGetWithin(port, backendLayoutRoute+"?agents=1", &l, backendLayoutWait+switchAgentsWait+5*time.Second)
		return l, err
	}
	err := c.agentsGetWithin(port, backendLayoutRoute, &l, backendLayoutWait+5*time.Second)
	return l, err
}

func (r *switchRun) liveGroup(id string) *layoutGroup {
	for i := range r.live.Groups {
		if id != "" && r.live.Groups[i].ID == id {
			return &r.live.Groups[i]
		}
	}
	return nil
}

func (r *switchRun) liveTab(id string) *layoutTab {
	for gi := range r.live.Groups {
		for ti := range r.live.Groups[gi].Tabs {
			if t := &r.live.Groups[gi].Tabs[ti]; id != "" && t.ID == id {
				return t
			}
		}
	}
	return nil
}

// livePane is pane id and the tab it is in.
func (r *switchRun) livePane(id string) (*layoutPaneInfo, *layoutTab) {
	for gi := range r.live.Groups {
		for ti := range r.live.Groups[gi].Tabs {
			t := &r.live.Groups[gi].Tabs[ti]
			for pi := range t.Panes {
				if id != "" && t.Panes[pi].ID == id {
					return &t.Panes[pi], t
				}
			}
		}
	}
	return nil, nil
}

// forgetGone drops the targets that are no longer there, so they are made
// again, and what move.Gone holds of them.
func (r *switchRun) forgetGone() {
	for _, g := range r.move.Groups {
		if r.forgetIn(g) {
			r.res.Kept++
		}
	}
	r.move.Gone = slices.DeleteFunc(r.move.Gone, func(g *switchGroup) bool { return !r.forgetIn(g) })
}

// forgetIn does so for g and reports whether its workspace is there. Herdr can
// give a workspace's id again: its name, or a pane still in its folder, says
// it is the one that was made.
func (r *switchRun) forgetIn(g *switchGroup) bool {
	lg := r.liveGroup(g.Target)
	if lg != nil && r.move.To != "hc" && lg.Name != g.TargetName && !r.paneStays(g) {
		lg = nil
	}
	if lg == nil {
		g.Target, g.TargetName, g.Fresh = "", "", false
	}
	for _, t := range slices.Concat(g.Tabs, g.Gone) {
		if lg == nil || r.liveTab(t.Target) == nil {
			t.Target, t.Named = "", false
		}
		for _, p := range slices.Concat(t.Panes, t.Gone) {
			if lp, _ := r.livePane(p.Target); lg == nil || lp == nil {
				p.Target, p.TargetTab, p.Named = "", "", false
			}
		}
		t.Gone = slices.DeleteFunc(t.Gone, func(p *switchPane) bool { return p.Target == "" })
	}
	g.Gone = slices.DeleteFunc(g.Gone, func(t *switchTab) bool { return t.Target == "" })
	return lg != nil
}

func (r *switchRun) paneStays(g *switchGroup) bool {
	for _, t := range slices.Concat(g.Tabs, g.Gone) {
		for _, p := range slices.Concat(t.Panes, t.Gone) {
			if lp, _ := r.livePane(p.Target); lp != nil && lp.Folder != "" && sameFolder(lp.Folder, p.Folder) {
				return true
			}
		}
	}
	return false
}

// children are the ids pending.Op makes, under parent, that are there now.
func (r *switchRun) children(op, parent string) []string {
	ids := []string{}
	switch op {
	case "group":
		for _, g := range r.live.Groups {
			ids = append(ids, g.ID)
		}
	case "tab":
		if g := r.liveGroup(parent); g != nil {
			for _, t := range g.Tabs {
				ids = append(ids, t.ID)
			}
		}
	case "pane":
		if t := r.liveTab(parent); t != nil {
			for _, p := range t.Panes {
				ids = append(ids, p.ID)
			}
		}
	}
	return ids
}

// settlePending looks for what the last request of a run cut short made: a
// new one of its kind, in the folder asked for.
func (r *switchRun) settlePending() error {
	p := r.move.Pending
	if p == nil {
		return nil
	}
	r.move.Pending = nil
	for _, id := range r.children(p.Op, p.Parent) {
		if slices.Contains(p.Before, id) {
			continue
		}
		var tab *layoutTab
		switch p.Op {
		case "group":
			if g := r.liveGroup(id); len(g.Tabs) > 0 {
				tab = &g.Tabs[0]
			}
		case "tab":
			tab = r.liveTab(id)
		}
		pane := ""
		if p.Op == "pane" {
			pane = id
		} else if tab != nil {
			pane = tab.Panes[0].ID
		}
		lp, _ := r.livePane(pane)
		if lp == nil || p.Folder != "" && lp.Folder != "" && !sameFolder(lp.Folder, p.Folder) {
			continue
		}
		if r.adopt(p, id, tab, pane) {
			break
		}
	}
	return r.c.saveSwitchRecord(r.rec)
}

// adopt notes id as made for the first thing of the move without a target
// that p asked for.
func (r *switchRun) adopt(p *switchPending, id string, tab *layoutTab, pane string) bool {
	note := func(t *switchTab, sp *switchPane) {
		sp.Target = pane
		if tab != nil {
			if t.Target == "" {
				t.Target = tab.ID
			} else {
				sp.TargetTab = tab.ID
			}
		}
	}
	for _, g := range r.move.Groups {
		if p.Op == "group" && g.Target != "" || p.Op == "tab" && g.Target != p.Parent {
			continue
		}
		for _, t := range g.Tabs {
			if p.Op == "pane" && t.Target != p.Parent {
				continue
			}
			for _, sp := range t.Panes {
				if sp.Target != "" || sp.Skipped != "" || sp.Folder != p.Folder {
					continue
				}
				if p.Op == "group" {
					g.Target, g.TargetName = id, r.liveGroup(id).Name
				}
				note(t, sp)
				return true
			}
		}
	}
	return false
}

// ask sends q, kept as pending from before it goes until its answer is noted
// by made.
func (r *switchRun) ask(q recreateRequest, parent string, made func(recreateResult)) error {
	q.Backend = r.move.To
	if q.Op != "name" {
		if err := r.read(); err != nil {
			return err
		}
		r.move.Pending = &switchPending{Op: q.Op, Parent: parent, Folder: q.Folder, Before: r.children(q.Op, parent)}
		if err := r.c.saveSwitchRecord(r.rec); err != nil {
			return err
		}
	}
	rep, err := r.c.agentsCall(r.port, http.MethodPost, backendLayoutRoute, q, recreateWait)
	if err != nil {
		return err
	}
	if rep.status != http.StatusOK {
		// Refused: nothing was made. A failure may hide something: it stays
		// pending.
		if f := rep.failure(); rep.status < 500 || rep.status == http.StatusNotImplemented {
			r.move.Pending = nil
			if err := r.c.saveSwitchRecord(r.rec); err != nil {
				return err
			}
			return &recreateRefusal{status: rep.status, code: f.Code, err: agentsRefusal(rep)}
		}
		return agentsRefusal(rep)
	}
	var res recreateResult
	if err := json.Unmarshal(rep.body, &res); err != nil {
		return fmt.Errorf("unexpected answer from the server: %v", err)
	}
	made(res)
	r.move.Pending = nil
	return r.c.saveSwitchRecord(r.rec)
}

// recreateRefusal is a piece the server did not make.
type recreateRefusal struct {
	status int
	code   string
	err    error
}

func (e *recreateRefusal) Error() string { return e.err.Error() }

// folderCode is why err's folder takes no shell, "" for any other error.
func folderCode(err error) string {
	var e *recreateRefusal
	if errors.As(err, &e) {
		switch e.code {
		case errCwdNotFound.code, errCwdNotDirectory.code, errCwdNotAllowed.code, errInvalidCwd.code:
			return e.code
		}
	}
	return ""
}

// first is the first pane of n, left to right and top to bottom, that is not
// skipped.
func (t *switchTab) first(n *layoutNode) *switchPane {
	if n == nil {
		return nil
	}
	if n.Split == "" {
		if p := t.Panes[n.Pane]; p.Skipped == "" {
			return p
		}
		return nil
	}
	if p := t.first(n.A); p != nil {
		return p
	}
	return t.first(n.B)
}

// group makes g, its tabs and their panes.
func (r *switchRun) group(g *switchGroup) error {
	made := g.Target != ""
	for _, t := range g.Tabs {
		for {
			p := t.first(t.Root)
			if p == nil {
				break // no folder of this tab is left
			}
			err := r.tab(g, t, p)
			if code := folderCode(err); code != "" {
				p.Skipped = code
				continue
			}
			if err != nil {
				return err
			}
			break
		}
		if t.first(t.Root) == nil {
			continue
		}
		if err := r.panes(g, t, t.Root); err != nil {
			return err
		}
		if err := r.names(t); err != nil {
			return err
		}
	}
	if !made && g.Target != "" {
		r.res.Groups++
	}
	return nil
}

// tab makes sure p, the first pane of t, is there, with its tab and its
// workspace.
func (r *switchRun) tab(g *switchGroup, t *switchTab, p *switchPane) error {
	if p.Target != "" {
		return nil
	}
	// The tab is there without its first pane: that one goes beside another.
	if t.Target != "" {
		for _, o := range t.Panes {
			if o.Target != "" && o.TargetTab == "" {
				return r.pane(g, t, o, p, SplitRight, 0)
			}
		}
		return r.ownTab(g, t, p)
	}
	if g.Target == "" {
		if err := r.ask(recreateRequest{Op: "group", Name: g.Name, Folder: p.Folder}, "", func(res recreateResult) {
			g.Target, g.TargetName = res.Group, res.Name
			t.Target, p.Target = res.Tab, res.Pane
			g.Fresh = res.Pane == ""
			r.res.Tabs, r.res.Panes = r.res.Tabs+1, r.res.Panes+1
		}); err != nil || !g.Fresh {
			return err
		}
	}
	if g.Fresh {
		return r.firstTab(g, t, p)
	}
	return r.ask(recreateRequest{Op: "tab", Group: g.Target, Name: t.Name, Folder: p.Folder}, g.Target, func(res recreateResult) {
		t.Target, p.Target = res.Tab, res.Pane
		r.res.Tabs, r.res.Panes = r.res.Tabs+1, r.res.Panes+1
	})
}

// firstTabWait is how long the tab a workspace starts with may take to show.
var firstTabWait = 5 * time.Second

// firstTab notes the tab the new workspace g came with, as t with its first
// pane p.
func (r *switchRun) firstTab(g *switchGroup, t *switchTab, p *switchPane) error {
	for deadline := time.Now().Add(firstTabWait); ; time.Sleep(200 * time.Millisecond) {
		if err := r.read(); err != nil {
			return err
		}
		if lg := r.liveGroup(g.Target); lg != nil {
			t.Target, p.Target, g.Fresh = lg.Tabs[0].ID, lg.Tabs[0].Panes[0].ID, false
			return r.c.saveSwitchRecord(r.rec)
		}
		if time.Now().After(deadline) {
			return errors.New("a new workspace does not show yet")
		}
	}
}

// panes makes the panes of n in t whose first pane is there: each split by
// its first pane beside that of the other side, then what is inside each.
func (r *switchRun) panes(g *switchGroup, t *switchTab, n *layoutNode) error {
	if n.Split == "" {
		return nil
	}
	a := t.first(n.A)
	for {
		b := t.first(n.B)
		if a == nil || b == nil || b.Target != "" {
			break
		}
		err := r.pane(g, t, a, b, n.Split, n.Ratio)
		if code := folderCode(err); code != "" {
			b.Skipped = code
			continue
		}
		if err != nil {
			return err
		}
	}
	for _, side := range []*layoutNode{n.A, n.B} {
		if t.first(side) == nil {
			continue
		}
		if err := r.panes(g, t, side); err != nil {
			return err
		}
	}
	return nil
}

// pane makes b beside a, or in a tab of its own where a pane cannot be split
// or has no room.
func (r *switchRun) pane(g *switchGroup, t *switchTab, a, b *switchPane, dir SplitDir, ratio float64) error {
	if !r.split || a.TargetTab != "" {
		return r.ownTab(g, t, b)
	}
	err := r.ask(recreateRequest{Op: "pane", Pane: a.Target, Dir: dir, Ratio: ratio, Folder: b.Folder}, t.Target, func(res recreateResult) {
		b.Target = res.Pane
		r.res.Panes++
	})
	var no *recreateRefusal
	if errors.As(err, &no) && (no.code == errNoRoom.code || no.code == errPaneLayoutUnsupported.code || no.status == http.StatusNotImplemented) {
		return r.ownTab(g, t, b)
	}
	return err
}

// ownTab makes p as a tab of its own in g.
func (r *switchRun) ownTab(g *switchGroup, t *switchTab, p *switchPane) error {
	name := p.Name
	if name == "" {
		name = t.Name
	}
	return r.ask(recreateRequest{Op: "tab", Group: g.Target, Name: name, Folder: p.Folder}, g.Target, func(res recreateResult) {
		p.Target, p.TargetTab = res.Pane, res.Tab
		r.res.Panes, r.res.AsTabs = r.res.Panes+1, r.res.AsTabs+1
	})
}

// names gives t and its panes their names, once each: one the user changed
// since stays.
func (r *switchRun) names(t *switchTab) error {
	for i, p := range t.Panes {
		q := recreateRequest{Op: "name"}
		if i == 0 && t.Target != "" && !t.Named && t.Name != "" {
			q.Tab, q.Name = t.Target, t.Name
		}
		if p.Target != "" && !p.Named && p.Name != "" {
			q.Pane, q.PaneName = p.Target, p.Name
		}
		if q.Tab != "" || q.Pane != "" {
			if err := r.ask(q, "", func(res recreateResult) {
				if res.Unnamed {
					r.res.Unnamed++
				}
			}); err != nil {
				return err
			}
		}
		if i == 0 && t.Target != "" {
			t.Named = true
		}
		if p.Target != "" {
			p.Named = true
		}
	}
	return nil
}
