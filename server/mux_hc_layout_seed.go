package main

import (
	"context"
	"encoding/json"
	"log"
	"time"
)

// Termote's own layout made once from herdr-app's (hc): the first time the
// layout source is found to be Termote and termote-layout was never seeded
// (the first read of termote-layout on a connection, or the route setting
// the source to Termote), and termote-layout holds no layout yet, it takes
// the order of herdr-app's spaces and tabs, how each tab is split and their
// names. herdr-app's document is only read. Whatever is found, termote-layout
// is then marked seeded, and is never made from herdr-app's again: a later
// event of herdr-app's document does not start it.
//
// A herdr-app tab becomes the tab of the labels most of its terminals carry
// (herdr.space, herdr.tab); its other terminals join their own tabs
// (reconcileHcLayout). A tab herdr-app made for a terminal without a
// herdr.tab, split there later, holds terminals of two tabs: it becomes two.
// Names go to the termote.group and termote.tab labels, only for a space or
// tab none of whose terminals has a Termote name yet, and only once the
// layout is written.

// hcSeedName is a name the made layout gives a space (tab "") or one of its
// tabs, to be written on their terminals' labels.
type hcSeedName struct {
	space, tab, name string
}

// key is the label the name goes to.
func (n hcSeedName) key() string {
	if n.tab == "" {
		return hcLabelGroupName
	}
	return hcLabelTabName
}

// match is whether t is one of the terminals the name is written on.
func (n hcSeedName) match(t *hcTerminal) bool {
	return t.Labels[hcLabelSpace] == n.space && (n.tab == "" || hcTabOf(t) == n.tab)
}

// seedHcLayout makes Termote's layout from herdr-app's document doc for the
// terminals terms (those the core lists): each space and tab in the
// document's order, each tab's tree from the document's, and the names to
// write once the layout is. It is not brought in line with the terminals.
func seedHcLayout(doc *hcDoc, terms map[string]*hcTerminal) (*hcLayout, []hcSeedName) {
	l := &hcLayout{Schema: hcLayoutSchema}
	usable := func(addr string) *hcTerminal {
		t := terms[addr]
		if t == nil || !hcShown(t) || t.State == "finished" {
			return nil
		}
		return t
	}
	size := func(addr string) (int, int) {
		if t := terms[addr]; t != nil {
			return t.Cols, t.Rows
		}
		return 0, 0
	}
	type key struct{ space, tab string }
	// held[k][n]: the terminals of tab k the document's tab n holds.
	held := map[key]map[int]int{}
	// The document's tabs, numbered in order, with the key each one takes.
	type docTab struct {
		space hcDocSpace
		tab   hcDocTab
		key   key
		ok    bool
	}
	var tabs []docTab
	for _, s := range doc.Spaces {
		for _, dt := range s.Tabs {
			n := len(tabs)
			plan := planHcTab(dt.Root, size)
			count := map[key]int{}
			var order []key
			for _, a := range plan.terminals {
				t := usable(a)
				if t == nil {
					continue
				}
				k := key{t.Labels[hcLabelSpace], hcTabOf(t)}
				if count[k] == 0 {
					order = append(order, k)
				}
				count[k]++
				if held[k] == nil {
					held[k] = map[int]int{}
				}
				held[k][n]++
			}
			dtab := docTab{space: s, tab: dt}
			for _, k := range order {
				if !dtab.ok || count[k] > count[dtab.key] {
					dtab.key, dtab.ok = k, true
				}
			}
			tabs = append(tabs, dtab)
		}
	}
	// total[k]: the terminals carrying k's labels, live or kept; spaces[g]
	// the same per space.
	total := map[key]int{}
	spaces := map[string]int{}
	named := map[key]bool{}
	for _, t := range terms {
		if !validHcAddress(t.Address) || t.State == "finished" || t.Labels[hcLabelSpace] == "" {
			continue
		}
		k := key{t.Labels[hcLabelSpace], hcTabOf(t)}
		total[k]++
		spaces[k.space]++
		if t.Labels[hcLabelTabName] != "" {
			named[k] = true
		}
		if t.Labels[hcLabelGroupName] != "" {
			named[key{space: k.space}] = true
		}
	}
	nameable := func(name string) bool {
		return name != "" && len(name) <= hcMaxLabelValue && validHcName(name)
	}

	// inSpace[g][s]: the terminals of space g the document's space s holds.
	inSpace := map[string]map[string]int{}
	for k, by := range held {
		for n, c := range by {
			if inSpace[k.space] == nil {
				inSpace[k.space] = map[string]int{}
			}
			inSpace[k.space][tabs[n].space.ID] += c
		}
	}

	var names []hcSeedName
	groupIdx := map[string]int{}
	for n, dt := range tabs {
		if !dt.ok {
			continue
		}
		k := dt.key
		root := hcSeedTree(dt.tab.Root, func(addr string) bool {
			t := usable(addr)
			return t != nil && t.Labels[hcLabelSpace] == k.space && hcTabOf(t) == k.tab
		}, size)
		if root == nil {
			continue
		}
		gi, ok := groupIdx[k.space]
		if !ok {
			gi = len(l.Groups)
			groupIdx[k.space] = gi
			l.Groups = append(l.Groups, hcLayoutGroup{ID: k.space})
		}
		g := &l.Groups[gi]
		dup := false
		for _, t := range g.Tabs {
			dup = dup || t.ID == k.tab
		}
		if dup {
			continue // its terminals join it on the right (reconcileHcLayout)
		}
		g.Tabs = append(g.Tabs, hcLayoutTab{ID: k.tab, Root: root})
		// The tab's name, when most of its terminals sit in this tab of the
		// document and none has a Termote name yet.
		if nameable(dt.tab.Name) && !named[k] && 2*held[k][n] > total[k] {
			names = append(names, hcSeedName{space: k.space, tab: k.tab, name: dt.tab.Name})
		}
	}
	// A space's name likewise: the one of the document's space that holds
	// most of its terminals.
	for _, s := range doc.Spaces {
		for g, by := range inSpace {
			if _, shown := groupIdx[g]; shown && nameable(s.Name) && !named[key{space: g}] && 2*by[s.ID] > spaces[g] {
				names = append(names, hcSeedName{space: g, name: s.Name})
			}
		}
	}
	return l, names
}

// hcSeedTree is the tree of Termote's layout made from the document's node
// n, for the terminals keep keeps: a row splits right, a column down, each
// in halves of its children (so a row of many stays shallow), at the share
// of cells the kept terminals of each half have now; a stack is its shown
// child; hidden and floating blocks, and blocks of no terminal, are left out
// (their terminals join on the right).
func hcSeedTree(n *hcNode, keep func(addr string) bool, size func(addr string) (int, int)) *hcLayoutNode {
	node, _, _ := hcSeedNode(n, keep, size)
	return node
}

func hcSeedNode(n *hcNode, keep func(string) bool, size func(string) (int, int)) (*hcLayoutNode, int, int) {
	if n == nil || n.Hidden {
		return nil, 0, 0
	}
	switch n.Type {
	case "block":
		if a := n.Content.Terminal; a != "" && keep(a) {
			w, h := size(a)
			return &hcLayoutNode{Pane: a}, max(w, 0), max(h, 0)
		}
		return nil, 0, 0
	case "stack":
		return hcSeedNode(hcActiveChild(n), keep, size)
	case "row", "column":
	default:
		return nil, 0, 0
	}
	type part struct {
		node *hcLayoutNode
		w, h int
	}
	var parts []part
	for i := range n.Children {
		if c, w, h := hcSeedNode(&n.Children[i], keep, size); c != nil {
			parts = append(parts, part{c, w, h})
		}
	}
	split := "right"
	if n.Type == "column" {
		split = "down"
	}
	var build func(ps []part) part
	build = func(ps []part) part {
		if len(ps) == 1 {
			return ps[0]
		}
		a, b := build(ps[:len(ps)/2]), build(ps[len(ps)/2:])
		ca, cb := a.w, b.w
		out := part{w: a.w + b.w, h: max(a.h, b.h)}
		if split == "down" {
			ca, cb = a.h, b.h
			out.w, out.h = max(a.w, b.w), a.h+b.h
		}
		ratio := 0.5
		if ca > 0 && cb > 0 {
			ratio = float64(ca) / float64(ca+cb)
		}
		out.node = &hcLayoutNode{Split: split, Ratio: hcClampRatio(ratio), A: a.node, B: b.node}
		return out
	}
	if len(parts) == 0 {
		return nil, 0, 0
	}
	p := build(parts)
	return p.node, p.w, p.h
}

// seedOwnLayout makes termote-layout from herdr-app's document once
// (seedOnce), in the background: one run at a time, one asked for meanwhile
// runs after it, and a failed one is tried again, waiting longer each time,
// while the connection lives.
func (m *hcMux) seedOwnLayout(ctx context.Context, conn *hcConn) {
	m.docMu.Lock()
	r := &m.seed
	if r.running {
		r.again = true
		m.docMu.Unlock()
		return
	}
	r.running = true
	m.docMu.Unlock()
	go func() {
		for {
			cctx, cancel := context.WithTimeout(ctx, muxTimeout)
			err := m.seedOnce(cctx, conn)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Printf("hc: making termote-layout from herdr-app's layout: %v", err)
			}
			pause := m.docRetry
			m.docMu.Lock()
			if err != nil && conn.alive() {
				r.fails++
				pause = min(m.docRetry<<min(r.fails, 8), hcDocRetryMax)
				r.again = true
			} else {
				r.fails = 0
			}
			if !r.again || ctx.Err() != nil || !conn.alive() {
				r.running, r.again = false, false
				m.docMu.Unlock()
				return
			}
			r.again = false
			m.docMu.Unlock()
			select {
			case <-time.After(pause):
			case <-ctx.Done():
			}
		}
	}()
}

// seedOnce makes termote-layout from herdr-app's document while its source
// is Termote and it was never seeded: from herdr-app's when termote-layout
// holds no layout and herdr-app's parses, else as it was read; either way
// marked seeded. The names follow once it is written. A termote-layout of
// another schema is left alone.
func (m *hcMux) seedOnce(ctx context.Context, conn *hcConn) error {
	var names []hcSeedName
	made := false
	err := m.writeDoc(ctx, hcOwnDoc, func(ctx context.Context, conn *hcConn, cur hcDocValue) (json.RawMessage, func(uint64), error) {
		names, made = nil, false
		l, err := parseHcLayout(cur.Value)
		if err != nil || hcModeOf(l) != hcModeTermote || l.Seeded {
			return nil, nil, errHcDocSame // nothing to do: another source, or done
		}
		next := hcLayoutClone(l)
		next.Seeded = true
		if len(l.Groups) == 0 {
			seeded, n, err := m.seedFromApp(ctx, conn, l)
			if err != nil {
				return nil, nil, err
			}
			if seeded != nil {
				next, names, made = seeded, n, true
			}
		}
		value, err := json.Marshal(next)
		if err != nil {
			return nil, nil, err
		}
		return value, func(version uint64) { m.state.setOwn(version, next, false, false) }, nil
	})
	if err != nil || !made {
		return err
	}
	log.Printf("hc: termote-layout made from herdr-app's layout")
	m.labelSeedNames(ctx, conn, names)
	return nil
}

// seedFromApp reads herdr-app's document and the terminals, and makes the
// layout from them: nil when herdr-app's document is not there or not
// understood, or the layout it makes is not one Termote reads (logged), so
// the layout is kept as read. A failed read is an error: the run is tried
// again.
func (m *hcMux) seedFromApp(ctx context.Context, conn *hcConn, l *hcLayout) (*hcLayout, []hcSeedName, error) {
	var app hcDocValue
	if err := conn.call(ctx, hcDocGetParams{Name: hcAppDoc}, &app); err != nil {
		return nil, nil, hcError(err)
	}
	doc, err := parseHcDoc(app.Value)
	if err != nil || doc == nil || app.Version == 0 {
		return nil, nil, nil
	}
	var list struct {
		Terminals []hcTerminal `json:"terminals"`
	}
	if err := conn.call(ctx, hcListParams{}, &list); err != nil {
		return nil, nil, hcError(err)
	}
	terms := make(map[string]*hcTerminal, len(list.Terminals))
	for i := range list.Terminals {
		if t := &list.Terminals[i]; validHcAddress(t.Address) {
			terms[t.Address] = t
		}
	}
	seed, names := seedHcLayout(doc, terms)
	seed.Source = l.Source
	seed = reconcileHcLayout(seed, terms, hcKeepListed)
	seed.Seeded = true
	raw, err := json.Marshal(seed)
	if err == nil {
		_, err = parseHcLayout(raw)
	}
	if err != nil {
		log.Printf("hc: the layout made from herdr-app's is not one Termote reads; keeping its own: %v", err)
		return nil, nil, nil
	}
	return seed, names, nil
}

// labelSeedNames writes the names of a made layout on their terminals, as
// the state holds them now: a space or tab one of whose terminals has a
// Termote name already keeps it; a terminal gone meanwhile is skipped. A
// failure is logged only.
func (m *hcMux) labelSeedNames(ctx context.Context, conn *hcConn, names []hcSeedName) {
	terms := m.state.input().terminals
	for _, n := range names {
		var on []string
		named := false
		for a, t := range terms {
			if !validHcAddress(a) || t.State == "finished" || !n.match(t) {
				continue
			}
			named = named || t.Labels[n.key()] != ""
			on = append(on, a)
		}
		if named {
			continue
		}
		for _, a := range on {
			err := conn.call(ctx, hcLabelParams{Terminal: a, NameKey: n.key(), Name: n.name}, nil)
			if err != nil && hcErrorKind(err) != "not_found" {
				log.Printf("hc: naming %s after herdr-app's layout: %v", a, hcError(err))
			}
		}
	}
}
