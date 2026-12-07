package main

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
)

// Terminals of this machine without a herdr.space label: helpers a pane
// started (`hc run`, a parent shown) and programs of their own (Ovis, an ssh
// session, `hc run` from a shell outside). herdr-app shows none of them;
// Termote shows them as tabs of one pane each: a helper right after its
// parent's tab (after the helper tabs that tab already has), the rest in the
// group of other terminals. A full client views, types, closes and names
// them (termote.tab, termote.pane, in any layout mode: they are not
// herdr-app's); none is split, arranged or moved, and no herdr.* label is
// ever written on one.

const (
	// hcOtherGroup is the id of the group of other terminals. A real space
	// of that id is hidden (hcShown), so no label can take it.
	hcOtherGroup = "~other"
	// hcOtherName names it for a client that does not translate it.
	hcOtherName = "Other terminals"
	// hcAloneTab is the prefix of the id of the tab of an unlabelled
	// terminal: never a lone tab's (hcLoneTab) nor herdr-app's (no dash).
	hcAloneTab = "to-"
)

// hcLocal reports whether a terminal is a live one of this machine.
func hcLocal(t *hcTerminal) bool {
	return t.State == "live" && validHcAddress(t.Address)
}

// hcUnlabeled reports whether a terminal is a live one of this machine
// without a space: shown in a tab of its own.
func hcUnlabeled(t *hcTerminal) bool {
	return hcLocal(t) && t.Labels[hcLabelSpace] == ""
}

// hcParentOf is the terminal that started t, "" when none.
func hcParentOf(t *hcTerminal) string {
	if t.Parent == nil {
		return ""
	}
	return *t.Parent
}

// hcAloneTabOf is the tab of unlabelled terminal addr.
func hcAloneTabOf(addr string) string { return hcAloneTab + addr }

// hcAloneTabPane is the terminal of tab id, when it is an unlabelled one's.
func hcAloneTabPane(id string) (string, bool) {
	addr, ok := strings.CutPrefix(id, hcAloneTab)
	return addr, ok && validHcAddress(addr)
}

// hcAloneTabFor is the tab of one unlabelled terminal: named by its
// termote.tab label, else its title, else its address.
func hcAloneTabFor(t *hcTerminal) Tab {
	p := hcPane(t)
	p.Name = cleanPaneName(t.Labels[hcLabelPaneName])
	p.Active = true
	tab := Tab{ID: hcAloneTabOf(t.Address), Key: hcAloneTabOf(t.Address), Unlabeled: true, Panes: []Pane{p}}
	tab.Name = cleanPaneName(t.Labels[hcLabelTabName])
	if tab.Name == "" {
		tab.AutoNamed = true
		tab.Name = cmp.Or(p.Title, t.Address)
	}
	return tab
}

// addHcUnlabeled adds the unlabelled terminals to snap: a helper whose
// parent shows gets a tab right after its parent's, and after the tabs of
// that tab's helpers (as many generations as it takes); the rest go to the
// group of other terminals, a helper right after the terminal that started
// it. Oldest first, so the order holds from one snapshot to the next.
func addHcUnlabeled(snap *Snapshot, terminals map[string]*hcTerminal) {
	var waiting []*hcTerminal
	for _, t := range terminals {
		if hcUnlabeled(t) {
			waiting = append(waiting, t)
		}
	}
	if len(waiting) == 0 {
		return
	}
	slices.SortFunc(waiting, func(a, b *hcTerminal) int {
		return cmp.Or(cmp.Compare(a.CreatedMs, b.CreatedMs), cmp.Compare(len(a.Address), len(b.Address)), strings.Compare(a.Address, b.Address))
	})
	// Where each terminal shows (group index, tab id), and the tab each
	// helper tab was put under.
	type place struct {
		group int
		tab   string
	}
	at := map[string]place{}
	for gi, g := range snap.Groups {
		for _, tab := range g.Tabs {
			for _, p := range tab.Panes {
				at[p.ID] = place{gi, tab.ID}
			}
		}
	}
	under := map[string]string{}
	below := func(tab, ancestor string) bool {
		for up, ok := under[tab]; ok; up, ok = under[up] {
			if up == ancestor {
				return true
			}
		}
		return false
	}
	for moved := true; moved; {
		moved = false
		still := waiting[:0]
		for _, t := range waiting {
			home, ok := at[hcParentOf(t)]
			if !ok {
				still = append(still, t)
				continue
			}
			g := &snap.Groups[home.group]
			i := slices.IndexFunc(g.Tabs, func(x Tab) bool { return x.ID == home.tab }) + 1
			for i < len(g.Tabs) && below(g.Tabs[i].ID, home.tab) {
				i++
			}
			tab := hcAloneTabFor(t)
			g.Tabs = slices.Insert(g.Tabs, i, tab)
			under[tab.ID] = home.tab
			at[t.Address] = place{home.group, tab.ID}
			moved = true
		}
		waiting = still
	}
	if len(waiting) == 0 {
		return
	}
	// The rest: each after the terminal that started it, when that one is
	// among them too.
	left := map[string]bool{}
	for _, t := range waiting {
		left[t.Address] = true
	}
	helpers := map[string][]*hcTerminal{}
	for _, t := range waiting {
		if p := hcParentOf(t); p != t.Address && left[p] {
			helpers[p] = append(helpers[p], t)
		}
	}
	other := Group{ID: hcOtherGroup, Name: hcOtherName, Other: true}
	added := map[string]bool{}
	var add func(t *hcTerminal)
	add = func(t *hcTerminal) {
		if added[t.Address] {
			return
		}
		added[t.Address] = true
		other.Tabs = append(other.Tabs, hcAloneTabFor(t))
		for _, h := range helpers[t.Address] {
			add(h)
		}
	}
	for _, t := range waiting {
		if p := hcParentOf(t); p == t.Address || !left[p] {
			add(t)
		}
	}
	// What is left started one another in a ring.
	for _, t := range waiting {
		add(t)
	}
	other.Tabs[0].Active = true
	snap.Groups = append(snap.Groups, other)
}

// errHcEnded: the terminal read again has ended or is gone, before the
// client heard of it.
var errHcEnded = errors.New("hc terminal ended")

// unlabeledTerminal reads tab id's terminal again: an unlabelled tab's
// terminal must still be live here and without a space, started by the same
// terminal as when the client saw it (errTabChanged; errHcEnded when it
// ended meanwhile).
func (m *hcMux) unlabeledTerminal(ctx context.Context, conn *hcConn, addr string) (hcTerminal, error) {
	shown, ok := m.state.terminal(addr)
	if !ok || !hcUnlabeled(&shown) {
		return hcTerminal{}, errTabChanged
	}
	var t hcTerminal
	if err := conn.call(ctx, hcGetParams{addr}, &t); err != nil {
		if hcErrorKind(err) == "not_found" {
			return hcTerminal{}, errHcEnded
		}
		return hcTerminal{}, hcError(err)
	}
	if t.State != "live" {
		return hcTerminal{}, errHcEnded
	}
	if !hcUnlabeled(&t) || hcParentOf(&t) != hcParentOf(&shown) {
		return hcTerminal{}, errTabChanged
	}
	return t, nil
}

// closeUnlabeled ends the terminal of an unlabelled tab and the helpers it
// started; one already gone (ended with its parent) is closed.
func (m *hcMux) closeUnlabeled(ctx context.Context, addr string) error {
	conn, err := m.conn(ctx)
	if err != nil {
		return err
	}
	if t, ok := m.state.terminal(addr); !ok || t.State != "live" {
		return nil // ended meanwhile, with the terminal that started it
	}
	if _, err := m.unlabeledTerminal(ctx, conn, addr); err != nil {
		if t, ok := m.state.terminal(addr); err == errHcEnded || !ok || t.State != "live" {
			return nil
		}
		return err
	}
	for _, child := range m.children(addr) {
		if err := conn.call(ctx, hcKillParams{child}, nil); err != nil && hcErrorKind(err) != "not_found" {
			return hcError(err)
		}
	}
	if err := conn.call(ctx, hcKillParams{addr}, nil); err != nil && hcErrorKind(err) != "not_found" {
		return hcError(err)
	}
	return nil
}

// nameUnlabeled writes Termote's name key=name (termote.tab or
// termote.pane; "" removes it) on an unlabelled terminal, read again first.
func (m *hcMux) nameUnlabeled(ctx context.Context, addr, key, name string) error {
	conn, err := m.conn(ctx)
	if err != nil {
		return err
	}
	if _, err := m.unlabeledTerminal(ctx, conn, addr); err != nil {
		if err == errHcEnded {
			return errTabChanged
		}
		return err
	}
	if err := conn.call(ctx, hcLabelParams{Terminal: addr, NameKey: key, Name: name}, nil); err != nil {
		return hcError(err)
	}
	return nil
}
