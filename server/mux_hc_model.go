package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The state of herdr-core as Termote keeps it: terminals from the events
// stream, herdr-app's layout document and Termote's own (mux_hc_layout.go),
// whose layout source setting says which one the snapshot follows, and the
// snapshot built from them. Every string from the core is untrusted: names and titles are
// cleaned, argv and pids never reach a snapshot.

// Limits on herdr-app's document: deeper or bigger is not a layout herdr-app
// writes, and is dropped for the label fallback.
const (
	hcDocMaxDepth = 32
	hcDocMaxNodes = 4096
)

// hcEvent is the params of an "event" notification (schema/README.md, Events).
type hcEvent struct {
	Seq      uint64          `json:"seq"`
	Type     string          `json:"type"`
	Terminal string          `json:"terminal"`
	Machine  *string         `json:"machine"`
	Data     json.RawMessage `json:"data"`
}

// hcMissed is the params of a "missed" notification: a fresh snapshot.
type hcMissed struct {
	Seq       uint64       `json:"seq"`
	Terminals []hcTerminal `json:"terminals"`
}

// hcDoc is herdr-app's layout document (herdr-app src/mirror.rs Document @f896da4).
type hcDoc struct {
	Spaces []hcDocSpace `json:"spaces"`
}

type hcDocSpace struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Folder string     `json:"folder"`
	Tabs   []hcDocTab `json:"tabs"`
}

type hcDocTab struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Root *hcNode `json:"root"`
}

// hcNode is a node of a tab's tree (herdr-app src/layout.rs Node): a block
// (terminal, mod, ...) or a row, column or stack of nodes, with blocks
// floating over it.
type hcNode struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"`
	Content  hcContent `json:"content"`
	Children []hcNode  `json:"children"`
	Active   *string   `json:"active"`
	Hidden   bool      `json:"hidden"`
	Floating []struct {
		ID      string    `json:"id"`
		Content hcContent `json:"content"`
	} `json:"floating"`
}

// hcContent is what a block shows; only a terminal matters here.
type hcContent struct {
	Terminal string `json:"terminal"`
}

// parseHcDoc reads herdr-app's document. A value of another shape, or past
// the limits, is an error: the snapshot then places terminals by label.
func parseHcDoc(raw json.RawMessage) (*hcDoc, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var d hcDoc
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	nodes := 0
	var walk func(n *hcNode, depth int) error
	walk = func(n *hcNode, depth int) error {
		nodes += 1 + len(n.Floating)
		if depth > hcDocMaxDepth || nodes > hcDocMaxNodes {
			return errors.New("herdr-app document too deep or too big")
		}
		for i := range n.Children {
			if err := walk(&n.Children[i], depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	for _, s := range d.Spaces {
		if s.ID == "" {
			return nil, errors.New("herdr-app document: space without id")
		}
		for _, t := range s.Tabs {
			if t.ID == "" {
				return nil, errors.New("herdr-app document: tab without id")
			}
			if t.Root != nil {
				if err := walk(t.Root, 0); err != nil {
					return nil, err
				}
			}
		}
	}
	return &d, nil
}

// hcTabPlan is one tab's terminals in the document's tree order and the rect
// of each one shown, in cells.
type hcTabPlan struct {
	terminals []string
	rects     map[string]PaneLayout
	cols      int
	rows      int
}

// planHcTab walks a tab's tree. Every terminal in it is a pane of the tab,
// floating, hidden or behind a stack's active child included; only the tiled
// ones the desktop shows get a rect. herdr-app sizes each terminal to its
// block (weight or px), so a block's cells are its terminal's own size: rows
// add up widths, columns heights, and a stack is its active child.
func planHcTab(root *hcNode, size func(addr string) (int, int)) hcTabPlan {
	p := hcTabPlan{rects: map[string]PaneLayout{}}
	if root == nil {
		return p
	}
	seen := map[string]bool{}
	add := func(t string) {
		if t != "" && !seen[t] {
			seen[t] = true
			p.terminals = append(p.terminals, t)
		}
	}
	var collect func(n *hcNode)
	collect = func(n *hcNode) {
		if n.Type == "block" {
			add(n.Content.Terminal)
		}
		for _, c := range n.Children {
			collect(&c)
		}
		for _, f := range n.Floating {
			add(f.Content.Terminal)
		}
	}
	collect(root)

	// measure returns a node's cells as shown; place then lays it out.
	var measure func(n *hcNode) (int, int)
	visible := func(n *hcNode) []*hcNode {
		var out []*hcNode
		switch n.Type {
		case "stack":
			if c := hcActiveChild(n); c != nil {
				out = append(out, c)
			}
		case "row", "column":
			for i := range n.Children {
				if !n.Children[i].Hidden {
					out = append(out, &n.Children[i])
				}
			}
		}
		return out
	}
	measure = func(n *hcNode) (int, int) {
		if n.Hidden {
			return 0, 0
		}
		if n.Type == "block" {
			if n.Content.Terminal == "" {
				return 0, 0
			}
			return size(n.Content.Terminal)
		}
		w, h := 0, 0
		for _, c := range visible(n) {
			cw, ch := measure(c)
			if n.Type == "column" {
				w, h = max(w, cw), h+ch
			} else if n.Type == "row" {
				w, h = w+cw, max(h, ch)
			} else {
				w, h = cw, ch
			}
		}
		return w, h
	}
	var place func(n *hcNode, x, y, w, h int)
	place = func(n *hcNode, x, y, w, h int) {
		if n.Type == "block" {
			if t := n.Content.Terminal; t != "" && w > 0 && h > 0 {
				p.rects[t] = PaneLayout{ID: t, X: x, Y: y, Cols: w, Rows: h}
			}
			return
		}
		for _, c := range visible(n) {
			cw, ch := measure(c)
			switch n.Type {
			case "row":
				place(c, x, y, cw, h)
				x += cw
			case "column":
				place(c, x, y, w, ch)
				y += ch
			default:
				place(c, x, y, w, h)
			}
		}
	}
	p.cols, p.rows = measure(root)
	place(root, 0, 0, p.cols, p.rows)
	return p
}

// hcActiveChild is a stack's shown child: its active one when visible, else
// the first visible (herdr-app layout.rs active_child).
func hcActiveChild(n *hcNode) *hcNode {
	var first *hcNode
	for i := range n.Children {
		c := &n.Children[i]
		if c.Hidden {
			continue
		}
		if n.Active != nil && c.ID == *n.Active {
			return c
		}
		if first == nil {
			first = c
		}
	}
	return first
}

// hcAgentNames maps an agent's OSC 7501 app to the name Herdr ships for it
// (herdr-app defaults/programs.json: each agent's key and its "match"
// aliases; src/programs.rs agent_name). Claude Code reports claude-code.
var hcAgentNames = map[string]string{
	"claude": "claude", "claude-code": "claude", "codex": "codex", "pi": "pi", "opencode": "opencode",
	"cursor": "cursor", "cursor-agent": "cursor", "copilot": "copilot", "github-copilot": "copilot",
	"amp": "amp", "gemini": "gemini", "grok": "grok", "grok-build": "grok",
}

// hcAgentName is a reported app as a name Termote shows: one Herdr ships,
// else "other" ("unknown" when it named none), never the program's own words.
func hcAgentName(app string) string {
	app = strings.ToLower(strings.TrimSpace(app))
	if app == "" {
		return "unknown"
	}
	if n, ok := hcAgentNames[app]; ok {
		return n
	}
	return "other"
}

// hcAgentStatuses are the 7501 words Termote shows as they are.
var hcAgentStatuses = map[string]bool{"idle": true, "working": true, "blocked": true, "done": true}

// hcAgent is a terminal's agent as the snapshot shows it, nil when its
// program never reported a status. idle and done follow herdr.seen, shared
// by every Herdr client (herdr-app docs/labels.md): done while a turn ended
// since a person last looked, idle once one has. Without the label the
// program's own word stays.
func hcAgent(t *hcTerminal) *AgentInfo {
	if t.Status == nil {
		return nil
	}
	status := t.Status.State
	if !hcAgentStatuses[status] {
		status = "unknown"
	}
	if status == "idle" || status == "done" {
		if seen, ok := hcSeen(t); ok {
			status = "idle"
			if t.Turn > seen {
				status = "done"
			}
		}
	}
	a := &AgentInfo{Name: hcAgentName(t.Status.App), Status: status}
	if status == "blocked" {
		if k := strings.TrimSpace(t.Status.Kind); k != "" {
			a.Kind = "other"
			if hcAgentKinds[k] {
				a.Kind = k
			}
		}
		a.Message = cleanAgentMessage(t.Status.Msg)
	}
	if status == "working" || status == "blocked" {
		a.Progress = hcProgress(t.Status.Progress)
	}
	return a
}

// hcAgentKinds are the kinds of wait herdr-core names (schema Status.kind);
// another word shows as "other", never as the program wrote it.
var hcAgentKinds = map[string]bool{"permission": true, "question": true, "auth": true}

// maxAgentMessageRunes caps the reason a blocked agent gives, in runes.
const maxAgentMessageRunes = 200

// cleanAgentMessage is the reason a blocked agent gave, fit to show: any
// program in the terminal can print it, so it is stripped of control and
// format characters (a line break, a bidi control), trimmed and capped.
func cleanAgentMessage(msg string) string {
	msg = strings.TrimSpace(stripUnsafeRunes(msg))
	if r := []rune(msg); len(r) > maxAgentMessageRunes {
		msg = strings.TrimSpace(string(r[:maxAgentMessageRunes])) + "…"
	}
	return msg
}

// hcProgress is a reported progress: a whole number 0-100, else none.
func hcProgress(raw json.RawMessage) *int {
	n, err := strconv.Atoi(string(raw))
	if err != nil || n < 0 || n > 100 {
		return nil
	}
	return &n
}

// hcSeen is a terminal's herdr.seen label; a missing or unreadable one is
// not 0 (labels.md).
func hcSeen(t *hcTerminal) (uint64, bool) {
	v, ok := t.Labels[hcLabelSeen]
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(v, 10, 64)
	return n, err == nil
}

// hcShown reports whether a terminal is one of herdr's on this machine:
// live, addressed by a local id, with a herdr.space label (never the id of
// the group of other terminals, which no space may take). Terminals of
// other apps (no label) are shown apart (mux_hc_unlabeled.go).
func hcShown(t *hcTerminal) bool {
	space := t.Labels[hcLabelSpace]
	return hcLocal(t) && space != "" && space != hcOtherGroup
}

// hcLoneTab is the prefix of the id of a tab made for a terminal with a
// space but no herdr.tab label (herdr-app gives it a tab of its own, under
// an id of its own making, window.rs adopt); herdr-app's ids never have a
// dash.
const hcLoneTab = "tb-"

// hcTabOf is the id of the tab a terminal is placed in by its labels.
func hcTabOf(t *hcTerminal) string {
	if tab := t.Labels[hcLabelTab]; tab != "" {
		return tab
	}
	return hcLoneTab + t.Address
}

// hcTabLabel is the herdr.tab label the terminals of tab id carry: none for
// a lone tab.
func hcTabLabel(id string) string {
	if strings.HasPrefix(id, hcLoneTab) {
		return ""
	}
	return id
}

// hcFolderName names a folder the way herdr-app names a space after one
// (model.rs folder_name): ~ for home, else its last part.
func hcFolderName(path, home string) string {
	full := path
	path = strings.TrimRight(path, `/\`)
	home = strings.TrimRight(home, `/\`)
	same := path == home
	if runtime.GOOS == "windows" {
		same = strings.EqualFold(path, home)
	}
	if full == "" || same {
		return "~"
	}
	if path == "" {
		return full[:1]
	}
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

// hcLiveFolder is where a terminal works now: its foreground's folder, else
// the one it started in.
func hcLiveFolder(t *hcTerminal) string {
	if t.Foreground != nil && t.Foreground.Cwd != "" {
		return t.Foreground.Cwd
	}
	return t.Cwd
}

// hcAppState is what Termote knows of herdr-app's document on this
// connection: not read yet, or its last read failed (unknown); never
// written, or deleted (absent); read and understood (parsed); there but not
// understood (foreign). It matters only while the layout source is
// herdr-app (or not known): Termote's own layout never reads it but once,
// to be made from it (mux_hc_layout_seed.go).
type hcAppState int

const (
	hcAppUnknown hcAppState = iota
	hcAppAbsent
	hcAppParsed
	hcAppForeign
)

// hcBuildInput is everything a snapshot is built from.
type hcBuildInput struct {
	terminals map[string]*hcTerminal
	app       hcAppState
	doc       *hcDoc // herdr-app's, when parsed
	// own is termote-layout as read (nil until read), ownBad: it is not one
	// Termote can read (another schema), so it is neither used nor written.
	// ownFresh: it was read (or written) on the current connection, so its
	// source says the mode.
	own      *hcLayout
	ownBad   bool
	ownFresh bool
	home     string
	// top is a folder's git checkout (a worktree's own), "" when not known
	// (yet) or not in one.
	top func(dir string) string
}

// buildHcSnapshot builds the snapshot of the layout source: Termote's own
// layout, or the one herdr-app would show (its document's spaces, tabs and
// pane order for the terminals it holds, then terminals it does not hold yet
// placed by their herdr.space and herdr.tab labels). While the mode is not
// known, herdr-app's document (when understood) or the labels place the
// terminals, for viewing only.
func buildHcSnapshot(in hcBuildInput) Snapshot {
	var snap Snapshot
	if in.ownLayout() {
		snap = buildHcOwnSnapshot(in)
	} else {
		snap = buildHcAppSnapshot(in)
	}
	addHcUnlabeled(&snap, in.terminals)
	return snap
}

// buildHcAppSnapshot builds the snapshot of herdr-app's layout: its
// document's spaces and tabs, then the terminals by label.
func buildHcAppSnapshot(in hcBuildInput) Snapshot {
	type tabAcc struct {
		tab  Tab
		plan *hcTabPlan
	}
	type groupAcc struct {
		id, name, folder string
		tabs             []*tabAcc
		tabIdx           map[string]*tabAcc
	}
	var groups []*groupAcc
	groupIdx := map[string]*groupAcc{}
	placed := map[string]bool{}
	size := func(addr string) (int, int) {
		if t := in.terminals[addr]; t != nil {
			return t.Cols, t.Rows
		}
		return 0, 0
	}
	pane := hcPane
	group := func(id, name, folder string) *groupAcc {
		if g := groupIdx[id]; g != nil {
			return g
		}
		g := &groupAcc{id: id, name: name, folder: folder, tabIdx: map[string]*tabAcc{}}
		groups = append(groups, g)
		groupIdx[id] = g
		return g
	}

	if in.doc != nil {
		for _, s := range in.doc.Spaces {
			g := group(s.ID, s.Name, s.Folder)
			for _, dt := range s.Tabs {
				if g.tabIdx[dt.ID] != nil {
					continue
				}
				plan := planHcTab(dt.Root, size)
				acc := &tabAcc{tab: Tab{ID: dt.ID, Key: dt.ID, Name: dt.Name}, plan: &plan}
				for _, addr := range plan.terminals {
					t := in.terminals[addr]
					if t == nil || !hcShown(t) || placed[addr] {
						continue
					}
					placed[addr] = true
					acc.tab.Panes = append(acc.tab.Panes, pane(t))
				}
				g.tabs = append(g.tabs, acc)
				g.tabIdx[dt.ID] = acc
			}
		}
	}

	// The rest by label, oldest first so a new tab lands last.
	var rest []*hcTerminal
	for addr, t := range in.terminals {
		if !placed[addr] && hcShown(t) {
			rest = append(rest, t)
		}
	}
	slices.SortFunc(rest, func(a, b *hcTerminal) int {
		return cmp.Or(cmp.Compare(a.CreatedMs, b.CreatedMs), cmp.Compare(len(a.Address), len(b.Address)), strings.Compare(a.Address, b.Address))
	})
	for _, t := range rest {
		g := group(t.Labels[hcLabelSpace], "", "")
		tabID := hcTabOf(t)
		acc := g.tabIdx[tabID]
		if acc == nil {
			acc = &tabAcc{tab: Tab{ID: tabID, Key: tabID}}
			g.tabs = append(g.tabs, acc)
			g.tabIdx[tabID] = acc
		}
		acc.tab.Panes = append(acc.tab.Panes, pane(t))
	}

	snap := Snapshot{Groups: []Group{}}
	for _, g := range groups {
		out := Group{ID: g.id, Tabs: []Tab{}}
		var first *hcTerminal
		for _, acc := range g.tabs {
			if len(acc.tab.Panes) == 0 {
				continue // herdr-app closes a tab whose terminals ended
			}
			if first == nil {
				first = in.terminals[acc.tab.Panes[0].ID]
			}
			t := acc.tab
			t.Name = cleanPaneName(t.Name)
			if t.Name == "" {
				// herdr-app shows the number of a tab nobody named.
				t.Name = strconv.Itoa(len(out.Tabs) + 1)
				t.AutoNamed = true
			}
			t.Panes[0].Active = true
			t.Active = len(out.Tabs) == 0
			if acc.plan != nil && acc.plan.cols > 0 && acc.plan.rows > 0 {
				l := &TabLayout{Cols: acc.plan.cols, Rows: acc.plan.rows, Panes: []PaneLayout{}}
				for _, p := range t.Panes {
					if r, ok := acc.plan.rects[p.ID]; ok {
						l.Panes = append(l.Panes, r)
					}
				}
				t.Layout = l
			}
			out.Tabs = append(out.Tabs, t)
		}
		if len(out.Tabs) == 0 {
			continue
		}
		out.Name = cleanPaneName(g.name)
		if out.Name == "" {
			out.Name = hcSpaceName(first, g.folder, in)
		}
		snap.Groups = append(snap.Groups, out)
	}
	return snap
}

// hcSpaceName names a space that has no name the way herdr-app does
// (model.rs space_name): after its first terminal's git checkout, else
// that terminal's folder, else the space's folder.
func hcSpaceName(first *hcTerminal, folder string, in hcBuildInput) string {
	dir := ""
	if first != nil {
		live := hcLiveFolder(first)
		if in.top != nil && live != "" {
			dir = in.top(live)
		}
		if dir == "" {
			dir = live
		}
	}
	if dir == "" {
		dir = folder
	}
	return cleanPaneName(hcFolderName(dir, in.home))
}

// mode is who keeps the layout: termote-layout's source, once read on this
// connection and understood.
func (in hcBuildInput) mode() hcLayoutMode { return hcStateMode(in.own, in.ownBad, in.ownFresh) }

// hcStateMode is the mode of termote-layout as kept.
func hcStateMode(own *hcLayout, bad, fresh bool) hcLayoutMode {
	if !fresh || bad {
		return hcModeUnknown
	}
	return hcModeOf(own)
}

// ownLayout: the layout source is Termote, so the snapshot follows
// Termote's own layout.
func (in hcBuildInput) ownLayout() bool { return in.mode() == hcModeTermote }

// buildHcOwnSnapshot builds the snapshot of Termote's own layout: the
// document's spaces, tabs and trees brought in line with the terminals
// (reconcileHcLayout), named by the termote.* labels.
func buildHcOwnSnapshot(in hcBuildInput) Snapshot {
	l := reconcileHcLayout(in.own, in.terminals, hcKeepShown)
	snap := Snapshot{Groups: []Group{}}
	for _, g := range l.Groups {
		out := Group{ID: g.ID, Tabs: []Tab{}}
		inSpace := func(t *hcTerminal) bool { return t.Labels[hcLabelSpace] == g.ID }
		for _, lt := range g.Tabs {
			tab := Tab{ID: lt.ID, Key: lt.ID, Active: len(out.Tabs) == 0, Layout: hcLayoutTabLayout(lt)}
			tab.Name = hcNameOf(in.terminals, hcLabelTabName, func(t *hcTerminal) bool { return inSpace(t) && hcTabOf(t) == lt.ID })
			if tab.Name == "" {
				tab.Name = strconv.Itoa(len(out.Tabs) + 1)
				tab.AutoNamed = true
			}
			for _, a := range hcLayoutLeaves(lt.Root) {
				t := in.terminals[a]
				p := hcPane(t)
				p.Name = cleanPaneName(t.Labels[hcLabelPaneName])
				tab.Panes = append(tab.Panes, p)
			}
			tab.Panes[0].Active = true
			out.Tabs = append(out.Tabs, tab)
		}
		out.Name = hcNameOf(in.terminals, hcLabelGroupName, inSpace)
		if out.Name == "" {
			out.Name = hcSpaceName(in.terminals[out.Tabs[0].Panes[0].ID], "", in)
		}
		snap.Groups = append(snap.Groups, out)
	}
	return snap
}

// hcPane is a terminal as a pane of the snapshot. The core reads what runs
// in a new terminal a moment after it starts: until then the pane carries
// the folder it started in, with no name. A finished one works in none.
func hcPane(t *hcTerminal) Pane {
	p := Pane{ID: t.Address, key: t.Address, Title: cleanPaneName(t.Title), Agent: hcAgent(t)}
	if t.State == "finished" {
		return p
	}
	name, cwd := "", processCwd(hcLiveFolder(t))
	if t.Foreground != nil {
		name = processName(t.Foreground.Name)
	}
	if name != "" || cwd != "" {
		p.Process = &ProcessInfo{Name: name, Cwd: cwd}
	}
	return p
}

// hcState is the core's state as the events stream told it.
type hcState struct {
	mu        sync.Mutex
	seq       uint64
	terminals map[string]*hcTerminal
	// herdr-app's document: what is known of it, as read at docVer.
	app    hcAppState
	doc    *hcDoc
	docVer uint64
	docBad uint64 // the last version that failed to parse, logged once
	// termote-layout as read at ownVer (nil until read); ownBad: of another
	// schema. ownBadVer: the last such version, logged once. ownFresh: read
	// or written on the current connection (hcBuildInput.ownFresh).
	own       *hcLayout
	ownVer    uint64
	ownBad    bool
	ownBadVer uint64
	ownFresh  bool

	// herdr.seen (mux_hc_seen.go), per terminal: the full clients looking at
	// it, when the last one left, and the turn Termote last wrote.
	viewers map[string]int
	left    map[string]time.Time
	wrote   map[string]uint64
	rejoin  time.Duration // hcSeenRejoin

	// opencode: each terminal's OpenCode sessions (mux_hc_opencode.go).
	opencode map[string]*hcOpencode
}

func newHcState() *hcState {
	return &hcState{
		terminals: map[string]*hcTerminal{},
		viewers:   map[string]int{}, left: map[string]time.Time{}, wrote: map[string]uint64{},
		rejoin: hcSeenRejoin, opencode: map[string]*hcOpencode{},
	}
}

// reset takes a fresh snapshot (subscribe, missed, reconnect).
func (s *hcState) reset(seq uint64, terminals []hcTerminal) {
	m := make(map[string]*hcTerminal, len(terminals))
	for i := range terminals {
		t := terminals[i]
		m[t.Address] = &t
	}
	s.mu.Lock()
	s.seq, s.terminals = seq, m
	// Events may have been missed: both documents are read again before
	// either one is followed or written.
	s.app = hcAppUnknown
	s.ownFresh = false
	// Terminals gone while Termote was away: their address may come back
	// for another terminal at a lower turn.
	for a := range s.wrote {
		if m[a] == nil {
			delete(s.wrote, a)
		}
	}
	s.mu.Unlock()
}

// addRun adds the record a run reply gave, so its tab shows before the
// created event arrives. A record the events already hold for the address
// is kept: it is as new as the reply or newer (the stream on its own
// connection can bring created and foreground first), and the reply's,
// from when the terminal started, has no foreground yet: put back, it would
// hide the pane's folder until its foreground changed again.
func (s *hcState) addRun(t hcTerminal) {
	s.mu.Lock()
	if s.terminals[t.Address] == nil {
		s.terminals[t.Address] = &t
	}
	s.mu.Unlock()
}

// apply applies one event, skipping those a snapshot already holds. It
// reports a doc event for one of Termote's two documents on this machine, to
// read it again.
func (s *hcState) apply(ev hcEvent) (doc hcDocName, docVersion uint64, isDoc bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ev.Seq <= s.seq {
		return "", 0, false
	}
	s.seq = ev.Seq
	if ev.Type == "doc" {
		var d struct {
			Name    hcDocName `json:"name"`
			Version uint64    `json:"version"`
		}
		if ev.Machine == nil && json.Unmarshal(ev.Data, &d) == nil && checkHcDocName(d.Name) == nil {
			return d.Name, d.Version, true
		}
		return "", 0, false
	}
	if ev.Type == "created" || ev.Type == "restarted" {
		var t hcTerminal
		if json.Unmarshal(ev.Data, &t) == nil && t.Address != "" {
			s.terminals[t.Address] = &t
		}
		return "", 0, false
	}
	if ev.Type == "removed" {
		delete(s.terminals, ev.Terminal)
		delete(s.wrote, ev.Terminal)
		return "", 0, false
	}
	t := s.terminals[ev.Terminal]
	if t == nil {
		if ev.Type == "labels" {
			var d struct {
				Record *hcTerminal `json:"record"`
			}
			if json.Unmarshal(ev.Data, &d) == nil && d.Record != nil && d.Record.Address != "" {
				s.terminals[d.Record.Address] = d.Record
			}
		}
		return "", 0, false
	}
	c := *t // records are replaced, never changed in place: build reads them unlocked
	switch ev.Type {
	case "lost", "finished":
		var d struct {
			Reason *string `json:"reason"`
		}
		json.Unmarshal(ev.Data, &d)
		// The program is gone: its pid may be another process's soon.
		c.Reason, c.Foreground, c.Pid = d.Reason, nil, nil
		if ev.Type == "finished" {
			c.State = "finished"
		}
	case "keep":
		var d struct{ Keep bool }
		json.Unmarshal(ev.Data, &d)
		c.Keep = d.Keep
	case "status":
		var d struct {
			Status  *hcStatus         `json:"status"`
			Records hcOpencodeRecords `json:"records"`
		}
		json.Unmarshal(ev.Data, &d)
		c.Status, c.Records = d.Status, d.Records
	case "turn":
		var d struct{ Turn uint64 }
		json.Unmarshal(ev.Data, &d)
		c.Turn = d.Turn
	case "title":
		var d struct{ Title string }
		json.Unmarshal(ev.Data, &d)
		c.Title = d.Title
	case "labels":
		var d struct {
			Labels map[string]string `json:"labels"`
		}
		json.Unmarshal(ev.Data, &d)
		if d.Labels != nil {
			c.Labels = d.Labels
		}
	case "size":
		var d struct{ Cols, Rows int }
		json.Unmarshal(ev.Data, &d)
		c.Cols, c.Rows = d.Cols, d.Rows
	case "foreground":
		var fg *hcForeground
		json.Unmarshal(ev.Data, &fg)
		c.Foreground = fg
	default:
		return "", 0, false
	}
	s.terminals[ev.Terminal] = &c
	return "", 0, false
}

// setApp keeps herdr-app's document read at version, as app (doc when
// parsed); an older read than the one kept is dropped, except the first
// read on a connection (fresh) or one while unknown: a core whose state was
// wiped, or whose document file broke, starts its versions again.
func (s *hcState) setApp(version uint64, app hcAppState, doc *hcDoc, fresh bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if version < s.docVer && !fresh && s.app != hcAppUnknown {
		return
	}
	if app != hcAppParsed {
		doc = nil
	}
	s.app, s.doc, s.docVer = app, doc, version
}

// forgetApp: herdr-app's document could not be read, so its layout is not
// written until it is.
func (s *hcState) forgetApp() {
	s.mu.Lock()
	s.app = hcAppUnknown
	s.mu.Unlock()
}

// forgetConn: the connection is gone, so neither document is followed or
// written until read again on the next one.
func (s *hcState) forgetConn() {
	s.mu.Lock()
	s.app, s.ownFresh = hcAppUnknown, false
	s.mu.Unlock()
}

// setOwn keeps termote-layout read (or written) at version: l, or bad when
// it is not one Termote reads. The same versions rule as setApp, and any
// version is taken while none was read on this connection. It reports
// whether this is the first one kept on the connection.
func (s *hcState) setOwn(version uint64, l *hcLayout, bad, fresh bool) (first bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if version < s.ownVer && !fresh && s.own != nil && s.ownFresh {
		return false
	}
	first = !s.ownFresh
	s.own, s.ownBad, s.ownVer, s.ownFresh = l, bad, version, true
	return first
}

// docVersion is the version of the document name kept.
func (s *hcState) docVersion(name hcDocName) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == hcOwnDoc {
		return s.ownVer
	}
	return s.docVer
}

// mode is who keeps the layout now (hcBuildInput.mode).
func (s *hcState) mode() hcLayoutMode {
	if s == nil {
		return hcModeUnknown
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return hcStateMode(s.own, s.ownBad, s.ownFresh)
}

// ownLayout: Termote keeps its own layout now (hcBuildInput.ownLayout).
func (s *hcState) ownLayout() bool { return s.mode() == hcModeTermote }

// modeError is modeError of the state, or why the core cannot be reached
// when that is why termote-layout was not read.
func (m *hcMux) modeError(ctx context.Context) error {
	err := m.state.modeError()
	if err == errHcNoLayout {
		if _, cerr := m.conn(ctx); cerr != nil {
			return cerr
		}
	}
	return err
}

// modeError is why no layout is written while the mode is not known:
// termote-layout is not one Termote understands (errHcOwnUnknown), or is not
// read yet (errHcNoLayout).
func (s *hcState) modeError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ownFresh && (s.ownBad || hcModeOf(s.own) == hcModeUnknown) {
		return errHcOwnUnknown
	}
	return errHcNoLayout
}

// input is what a snapshot is built from now; the records are shared, not
// copied, as apply replaces them rather than changing them (and so is the
// layout, which is replaced whole).
func (s *hcState) input() hcBuildInput {
	s.mu.Lock()
	defer s.mu.Unlock()
	terms := make(map[string]*hcTerminal, len(s.terminals))
	for k, v := range s.terminals {
		terms[k] = v
	}
	return hcBuildInput{terminals: terms, app: s.app, doc: s.doc, own: s.own, ownBad: s.ownBad, ownFresh: s.ownFresh}
}

// terminal is a copy of one record.
func (s *hcState) terminal(addr string) (hcTerminal, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.terminals[addr]
	if t == nil {
		return hcTerminal{}, false
	}
	return *t, true
}
