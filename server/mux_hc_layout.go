package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
)

// Termote's own layout (hc), kept while the layout source setting says
// Termote (the default): the core's "termote-layout" document holds that
// setting ("source": absent for Termote, "herdr-app" to follow herdr-app's
// document instead), whether its layout was once made from herdr-app's
// ("seeded", mux_hc_layout_seed.go), the order of the spaces and of each
// space's tabs and each tab's split tree; the labels termote.group,
// termote.tab and termote.pane name them. herdr-app's own document "herdr-app"
// is then only read, never written, whatever it holds.
//
// The tree gives ratios only: a pane's rect is cut from a fixed nominal
// frame (hcFrameCols x hcFrameRows), never read back from the terminals'
// sizes, which the panes would then shrink in turn. The PWA's layout view
// sizes each terminal to the cell its rect gives on the screen of the
// desktop showing it (Caps.PaneArrange on hc).
//
// The document, in Termote's format (schema 1), written from Termote's own
// structs only:
//
//	{"schema": 1, "source": "herdr-app" or absent, "seeded": true or absent,
//	 "groups": [{"id": <herdr.space>, "tabs": [
//	  {"id": <herdr.tab>, "zoomed": <address or absent>,
//	   "root": {"pane": "t1"} | {"split": "right"|"down", "ratio": 0.1-0.9, "a": node, "b": node}}]}]}
//
// right puts a left of b, down a above b; ratio is a's share.

const (
	hcLayoutSchema = 1
	// The nominal frame a tab's rects are cut from, in cells.
	hcFrameCols = 200
	hcFrameRows = 50
	// A split's ratio stays within these, so neither side vanishes.
	hcMinRatio = 0.1
	hcMaxRatio = 0.9
)

// errHcLayoutSchema: a termote-layout of another schema, or not one Termote
// wrote; it is neither read nor written over.
var errHcLayoutSchema = errors.New("termote-layout of an unknown schema")

type hcLayout struct {
	Schema int `json:"schema"`
	// Source is the layout source setting: "" (or "termote") Termote's own,
	// hcSourceApp herdr-app's document; another word is not understood
	// (hcModeUnknown), and kept as read.
	Source string `json:"source,omitempty"`
	// Seeded: the layout was made from herdr-app's once, or found not to
	// need it; it is never made again.
	Seeded bool            `json:"seeded,omitempty"`
	Groups []hcLayoutGroup `json:"groups"`
}

// The layout source setting's words, as termote-layout and the route carry
// them.
const (
	hcSourceTermote = "termote"
	hcSourceApp     = "herdr-app"
)

// hcLayoutMode is who keeps the layout: Termote (its own), herdr-app (its
// document), or not known (termote-layout not read on this connection yet,
// of another schema, or naming a source Termote does not know), when no
// layout is written.
type hcLayoutMode int

const (
	hcModeUnknown hcLayoutMode = iota
	hcModeTermote
	hcModeApp
)

// hcModeOf is the mode the source of l, a termote-layout read, sets.
func hcModeOf(l *hcLayout) hcLayoutMode {
	if l == nil {
		return hcModeUnknown
	}
	switch l.Source {
	case "", hcSourceTermote:
		return hcModeTermote
	case hcSourceApp:
		return hcModeApp
	}
	return hcModeUnknown
}

type hcLayoutGroup struct {
	ID   string        `json:"id"`
	Tabs []hcLayoutTab `json:"tabs"`
}

type hcLayoutTab struct {
	ID     string        `json:"id"`
	Zoomed string        `json:"zoomed,omitempty"`
	Root   *hcLayoutNode `json:"root"`
}

// hcLayoutNode is a pane (Pane, a local terminal address) or a split of two
// nodes.
type hcLayoutNode struct {
	Pane  string        `json:"pane,omitempty"`
	Split string        `json:"split,omitempty"`
	Ratio float64       `json:"ratio,omitempty"`
	A     *hcLayoutNode `json:"a,omitempty"`
	B     *hcLayoutNode `json:"b,omitempty"`
}

func (n *hcLayoutNode) leaf() bool { return n.Split == "" }

// parseHcLayout reads termote-layout. A document never written, or deleted
// (null), is an empty layout. One of another schema, past the limits of
// herdr-app's (depth, nodes, size) or not shaped as Termote writes it is
// errHcLayoutSchema. A source Termote does not know is not: the layout is
// read, and hcModeOf says the mode is not known.
func parseHcLayout(raw json.RawMessage) (*hcLayout, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return &hcLayout{Schema: hcLayoutSchema}, nil
	}
	if len(raw) > hcDocMaxValue {
		return nil, errHcLayoutSchema
	}
	var l hcLayout
	if err := json.Unmarshal(raw, &l); err != nil || l.Schema != hcLayoutSchema {
		return nil, errHcLayoutSchema
	}
	nodes := 0
	var walk func(n *hcLayoutNode, depth int) error
	walk = func(n *hcLayoutNode, depth int) error {
		nodes++
		if depth > hcDocMaxDepth || nodes > hcDocMaxNodes {
			return errHcLayoutSchema
		}
		if n.leaf() {
			if !validHcAddress(n.Pane) || n.A != nil || n.B != nil {
				return errHcLayoutSchema
			}
			return nil
		}
		if (n.Split != "right" && n.Split != "down") || n.Pane != "" || n.A == nil || n.B == nil {
			return errHcLayoutSchema
		}
		n.Ratio = hcClampRatio(n.Ratio)
		if err := walk(n.A, depth+1); err != nil {
			return err
		}
		return walk(n.B, depth+1)
	}
	for gi := range l.Groups {
		g := &l.Groups[gi]
		if !validHcLabelValue(g.ID) {
			return nil, errHcLayoutSchema
		}
		for ti := range g.Tabs {
			t := &g.Tabs[ti]
			if !validHcLabelValue(t.ID) || (t.Zoomed != "" && !validHcAddress(t.Zoomed)) {
				return nil, errHcLayoutSchema
			}
			if t.Root != nil {
				if err := walk(t.Root, 0); err != nil {
					return nil, err
				}
			}
		}
	}
	return &l, nil
}

// hcClampRatio keeps a ratio within hcMinRatio..hcMaxRatio; one missing
// (0) or not a number is an even split.
func hcClampRatio(r float64) float64 {
	if r == 0 || math.IsNaN(r) {
		return 0.5
	}
	return min(max(r, hcMinRatio), hcMaxRatio)
}

// hcLayoutLeaves are a tree's panes, left to right and top to bottom.
func hcLayoutLeaves(n *hcLayoutNode) []string {
	var out []string
	var walk func(n *hcLayoutNode)
	walk = func(n *hcLayoutNode) {
		if n == nil {
			return
		}
		if n.leaf() {
			out = append(out, n.Pane)
			return
		}
		walk(n.A)
		walk(n.B)
	}
	walk(n)
	return out
}

// hcLayoutClone is a deep copy of l.
func hcLayoutClone(l *hcLayout) *hcLayout {
	if l == nil {
		return nil
	}
	var clone func(n *hcLayoutNode) *hcLayoutNode
	clone = func(n *hcLayoutNode) *hcLayoutNode {
		if n == nil {
			return nil
		}
		c := *n
		c.A, c.B = clone(n.A), clone(n.B)
		return &c
	}
	out := &hcLayout{Schema: l.Schema, Source: l.Source, Seeded: l.Seeded, Groups: make([]hcLayoutGroup, len(l.Groups))}
	for gi, g := range l.Groups {
		out.Groups[gi] = hcLayoutGroup{ID: g.ID, Tabs: make([]hcLayoutTab, len(g.Tabs))}
		for ti, t := range g.Tabs {
			out.Groups[gi].Tabs[ti] = hcLayoutTab{ID: t.ID, Zoomed: t.Zoomed, Root: clone(t.Root)}
		}
	}
	return out
}

// hcLayoutKeep says whether the pane t of the tab tab in space space stays
// in the tree.
type hcLayoutKeep func(t *hcTerminal, space, tab string) bool

// hcKeepShown keeps a pane of a terminal the snapshot shows, still labelled
// for its place: what a snapshot is built from.
func hcKeepShown(t *hcTerminal, space, tab string) bool {
	return hcShown(t) && t.Labels[hcLabelSpace] == space && hcTabOf(t) == tab
}

// hcKeepListed keeps a pane of a terminal the core still lists, live or not
// (a kept terminal waiting for its new shell keeps its place), still
// labelled for its place: what a write is made from, with the list read
// after the document, which holds every terminal its writer knew.
func hcKeepListed(t *hcTerminal, space, tab string) bool {
	return t.State != "finished" && validHcAddress(t.Address) && t.Labels[hcLabelSpace] == space && hcTabOf(t) == tab
}

// reconcileHcLayout is l brought in line with the terminals: a pane whose
// terminal keep drops leaves the tree (its sibling takes its place), and a
// pane repeated stays only where it comes first; a terminal the snapshot
// shows that no tree holds joins its tab on the right, in a tab or space
// after those of the document (oldest first, as the label placement orders
// them); a tab or space left without a pane is dropped, and a zoom of a pane
// that is gone ends. The source and seeded fields are kept. l is not changed
// (nil is an empty layout).
func reconcileHcLayout(l *hcLayout, terms map[string]*hcTerminal, keep hcLayoutKeep) *hcLayout {
	out := &hcLayout{Schema: hcLayoutSchema}
	if l != nil {
		out.Source, out.Seeded = l.Source, l.Seeded
	}
	placed := map[string]bool{}
	groupIdx := map[string]int{}
	var prune func(n *hcLayoutNode, space, tab string) *hcLayoutNode
	prune = func(n *hcLayoutNode, space, tab string) *hcLayoutNode {
		if n == nil {
			return nil
		}
		if n.leaf() {
			t := terms[n.Pane]
			if t == nil || placed[n.Pane] || !keep(t, space, tab) {
				return nil
			}
			placed[n.Pane] = true
			return &hcLayoutNode{Pane: n.Pane}
		}
		a, b := prune(n.A, space, tab), prune(n.B, space, tab)
		switch {
		case a == nil:
			return b
		case b == nil:
			return a
		}
		return &hcLayoutNode{Split: n.Split, Ratio: hcClampRatio(n.Ratio), A: a, B: b}
	}
	if l != nil {
		for _, g := range l.Groups {
			gi, ok := groupIdx[g.ID]
			if !ok {
				gi = len(out.Groups)
				groupIdx[g.ID] = gi
				out.Groups = append(out.Groups, hcLayoutGroup{ID: g.ID})
			}
			for _, t := range g.Tabs {
				if slices.ContainsFunc(out.Groups[gi].Tabs, func(o hcLayoutTab) bool { return o.ID == t.ID }) {
					continue
				}
				out.Groups[gi].Tabs = append(out.Groups[gi].Tabs, hcLayoutTab{ID: t.ID, Zoomed: t.Zoomed, Root: prune(t.Root, g.ID, t.ID)})
			}
		}
	}
	var rest []*hcTerminal
	for addr, t := range terms {
		if !placed[addr] && hcShown(t) {
			rest = append(rest, t)
		}
	}
	slices.SortFunc(rest, hcOlder)
	for _, t := range rest {
		space, tab := t.Labels[hcLabelSpace], hcTabOf(t)
		gi, ok := groupIdx[space]
		if !ok {
			gi = len(out.Groups)
			groupIdx[space] = gi
			out.Groups = append(out.Groups, hcLayoutGroup{ID: space})
		}
		g := &out.Groups[gi]
		ti := slices.IndexFunc(g.Tabs, func(o hcLayoutTab) bool { return o.ID == tab })
		if ti < 0 {
			ti = len(g.Tabs)
			g.Tabs = append(g.Tabs, hcLayoutTab{ID: tab})
		}
		g.Tabs[ti].Root = hcAppendRight(g.Tabs[ti].Root, t.Address)
		placed[t.Address] = true
	}
	groups := out.Groups[:0]
	for _, g := range out.Groups {
		tabs := g.Tabs[:0]
		for _, t := range g.Tabs {
			if t.Root == nil {
				continue
			}
			if t.Zoomed != "" && !slices.Contains(hcLayoutLeaves(t.Root), t.Zoomed) {
				t.Zoomed = ""
			}
			tabs = append(tabs, t)
		}
		if len(tabs) > 0 {
			g.Tabs = tabs
			groups = append(groups, g)
		}
	}
	out.Groups = groups
	return out
}

// hcOlder orders terminals oldest first, as the label placement does.
func hcOlder(a, b *hcTerminal) int {
	return cmp.Or(cmp.Compare(a.CreatedMs, b.CreatedMs), cmp.Compare(len(a.Address), len(b.Address)), strings.Compare(a.Address, b.Address))
}

// hcAppendRight puts pane right of the whole tree, as wide as one of its
// panes on average.
func hcAppendRight(root *hcLayoutNode, pane string) *hcLayoutNode {
	leaf := &hcLayoutNode{Pane: pane}
	if root == nil {
		return leaf
	}
	n := float64(len(hcLayoutLeaves(root)))
	return &hcLayoutNode{Split: "right", Ratio: hcClampRatio(n / (n + 1)), A: root, B: leaf}
}

// hcLayoutRects cuts the nominal frame along the tree: each pane's rect, in
// cells. A side the depth leaves no cell gets none.
func hcLayoutRects(root *hcLayoutNode) map[string]PaneLayout {
	rects := map[string]PaneLayout{}
	var place func(n *hcLayoutNode, x, y, w, h int)
	place = func(n *hcLayoutNode, x, y, w, h int) {
		if n == nil || w < 1 || h < 1 {
			return
		}
		if n.leaf() {
			rects[n.Pane] = PaneLayout{ID: n.Pane, X: x, Y: y, Cols: w, Rows: h}
			return
		}
		if n.Split == "right" {
			wa := min(max(int(math.Round(float64(w)*n.Ratio)), 1), w-1)
			place(n.A, x, y, wa, h)
			place(n.B, x+wa, y, w-wa, h)
			return
		}
		ha := min(max(int(math.Round(float64(h)*n.Ratio)), 1), h-1)
		place(n.A, x, y, w, ha)
		place(n.B, x, y+ha, w, h-ha)
	}
	place(root, 0, 0, hcFrameCols, hcFrameRows)
	return rects
}

// hcAllPlaced says whether every pane of the tree gets a rect on the
// nominal frame (hcLayoutRects).
func hcAllPlaced(root *hcLayoutNode) bool {
	return len(hcLayoutRects(root)) == len(hcLayoutLeaves(root))
}

// hcRoomToSplit says whether pane's rect in l has the two cells a split in
// dir needs, so both halves get one; true for a pane l does not place (a
// lone tab's: its tree starts with the split).
func hcRoomToSplit(l *hcLayout, pane string, dir SplitDir) bool {
	_, t := hcLayoutFind(l, pane)
	if t == nil {
		return true
	}
	r, ok := hcLayoutRects(t.Root)[pane]
	if !ok {
		return true
	}
	if dir == SplitDown {
		return r.Rows >= 2
	}
	return r.Cols >= 2
}

// hcLayoutTabLayout is a tab's TabLayout on the nominal frame, its panes in
// leaf order.
func hcLayoutTabLayout(t hcLayoutTab) *TabLayout {
	rects := hcLayoutRects(t.Root)
	l := &TabLayout{Cols: hcFrameCols, Rows: hcFrameRows, Panes: []PaneLayout{}}
	for _, a := range hcLayoutLeaves(t.Root) {
		if r, ok := rects[a]; ok {
			l.Panes = append(l.Panes, r)
		}
	}
	if t.Zoomed != "" {
		l.Zoomed, l.ZoomedPaneID = true, t.Zoomed
	}
	return l
}

// hcNameOf is the name the terminals that match carry under key: the one
// most of them carry, the oldest terminal's on a tie, cleaned. Every local
// terminal counts, live or not (a name is written on each of them).
func hcNameOf(terms map[string]*hcTerminal, key string, match func(t *hcTerminal) bool) string {
	count := map[string]int{}
	oldest := map[string]*hcTerminal{}
	for _, t := range terms {
		if !validHcAddress(t.Address) || !match(t) {
			continue
		}
		v := cleanPaneName(t.Labels[key])
		if v == "" {
			continue
		}
		count[v]++
		if o := oldest[v]; o == nil || hcOlder(t, o) < 0 {
			oldest[v] = t
		}
	}
	best := ""
	for v, n := range count {
		if best == "" || n > count[best] || (n == count[best] && hcOlder(oldest[v], oldest[best]) < 0) {
			best = v
		}
	}
	return best
}

// hcLayoutFind is the space and tab of l whose tree holds pane.
func hcLayoutFind(l *hcLayout, pane string) (*hcLayoutGroup, *hcLayoutTab) {
	for gi := range l.Groups {
		g := &l.Groups[gi]
		for ti := range g.Tabs {
			if slices.Contains(hcLayoutLeaves(g.Tabs[ti].Root), pane) {
				return g, &g.Tabs[ti]
			}
		}
	}
	return nil, nil
}

// hcLayoutLeaf is the leaf of pane in the tree, nil when none.
func hcLayoutLeaf(n *hcLayoutNode, pane string) *hcLayoutNode {
	if n == nil {
		return nil
	}
	if n.leaf() {
		if n.Pane == pane {
			return n
		}
		return nil
	}
	if l := hcLayoutLeaf(n.A, pane); l != nil {
		return l
	}
	return hcLayoutLeaf(n.B, pane)
}

// hcRemoveLeaf is the tree without pane (its sibling takes its place).
func hcRemoveLeaf(n *hcLayoutNode, pane string) *hcLayoutNode {
	if n == nil || (n.leaf() && n.Pane == pane) {
		return nil
	}
	if n.leaf() {
		return n
	}
	a, b := hcRemoveLeaf(n.A, pane), hcRemoveLeaf(n.B, pane)
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	n.A, n.B = a, b
	return n
}

// hcSplitLeaf makes pane's leaf a split of pane and added, added right of
// or under it, half each. false when the tree has no pane.
func hcSplitLeaf(root *hcLayoutNode, pane, added string, dir SplitDir) bool {
	leaf := hcLayoutLeaf(root, pane)
	if leaf == nil {
		return false
	}
	split := "right"
	if dir == SplitDown {
		split = "down"
	}
	*leaf = hcLayoutNode{Split: split, Ratio: 0.5, A: &hcLayoutNode{Pane: pane}, B: &hcLayoutNode{Pane: added}}
	return true
}

// hcSwapLeaf swaps pane with the pane before or after it in leaf order
// (left to right, top to bottom; no wrapping): errNoNeighbor past either
// end.
func hcSwapLeaf(root *hcLayoutNode, pane string, dir SwapDir) error {
	other, err := swapNeighbor(hcLayoutLeaves(root), pane, dir)
	if err != nil {
		return err
	}
	a, b := hcLayoutLeaf(root, pane), hcLayoutLeaf(root, other)
	a.Pane, b.Pane = b.Pane, a.Pane
	return nil
}

// hcResizeSteps is how far one resize moves a split: a step of 0.05 for
// each hcResizeCells cells asked, at most hcResizeMaxSteps.
const (
	hcResizeStep     = 0.05
	hcResizeCells    = 5
	hcResizeMaxSteps = 5
)

// hcResizeLeaf moves the split nearest pane along dir's axis (left and
// right move a side-by-side split, up and down a stacked one) by amount
// cells' worth of steps, within hcMinRatio..hcMaxRatio: errNoNeighbor when no
// split of pane runs along that axis, errHcDocSame when it is at its limit.
func hcResizeLeaf(root *hcLayoutNode, pane string, dir ResizeDir, amount int) error {
	axis, sign := "right", 1.0
	switch dir {
	case ResizeLeft:
		sign = -1
	case ResizeUp:
		axis, sign = "down", -1
	case ResizeDown:
		axis = "down"
	}
	var nearest *hcLayoutNode
	var walk func(n *hcLayoutNode) bool
	walk = func(n *hcLayoutNode) bool {
		if n == nil {
			return false
		}
		if n.leaf() {
			return n.Pane == pane
		}
		if walk(n.A) || walk(n.B) {
			if nearest == nil && n.Split == axis {
				nearest = n
			}
			return true
		}
		return false
	}
	walk(root)
	if nearest == nil {
		return errNoNeighbor
	}
	steps := min(max((amount+hcResizeCells-1)/hcResizeCells, 1), hcResizeMaxSteps)
	next := min(max(math.Round((nearest.Ratio+sign*hcResizeStep*float64(steps))*100)/100, hcMinRatio), hcMaxRatio)
	if next == nearest.Ratio {
		return errHcDocSame
	}
	prev := nearest.Ratio
	nearest.Ratio = next
	if !hcAllPlaced(root) {
		// A pane on the shrinking side would get no cell
		nearest.Ratio = prev
		return errNoRoom
	}
	return nil
}

// hcMoveAmong is ids with id moved to index among those shown (the others
// keep their places), errHcDocSame when it does not move; unknown when id is
// not shown.
func hcMoveAmong(ids, shown []string, id string, index int, unknown error) ([]string, error) {
	var among []string
	for _, v := range ids {
		if slices.Contains(shown, v) {
			among = append(among, v)
		}
	}
	src := slices.Index(among, id)
	if src < 0 {
		return nil, unknown
	}
	dst := min(index, len(among)-1)
	if dst == src {
		return nil, errHcDocSame
	}
	order := hcMoved(among, src, dst)
	out := slices.Clone(ids)
	next := 0
	for i, v := range ids {
		if slices.Contains(among, v) {
			out[i] = order[next]
			next++
		}
	}
	return out, nil
}
