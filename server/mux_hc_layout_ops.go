package main

import (
	"context"
	"errors"
	"log"
	"slices"
)

// The changes the PWA makes to Termote's own layout (hc, mux_hc_layout.go),
// while the layout source is Termote: the tree, zoom and order go to
// termote-layout (editOwnDoc), names to the termote.* labels.

// hcOwnNames are the names Termote's layout gives space and, when tab is
// not "", its tab, as the labels carry them now: a new terminal carries
// them too, so a new tab or pane does not rename what it joins.
func (m *hcMux) hcOwnNames(space, tab string) (group, tabName string) {
	terms := m.state.input().terminals
	inSpace := func(t *hcTerminal) bool { return t.Labels[hcLabelSpace] == space }
	group = hcNameOf(terms, hcLabelGroupName, inSpace)
	if tab != "" {
		tabName = hcNameOf(terms, hcLabelTabName, func(t *hcTerminal) bool { return inSpace(t) && hcTabOf(t) == tab })
	}
	return group, tabName
}

// checkSource reads termote-layout again: a layout is written only while
// its source is still want (sourceIs).
func (m *hcMux) checkSource(ctx context.Context, conn *hcConn, want hcLayoutMode) error {
	var cur hcDocValue
	if err := conn.call(ctx, hcDocGetParams{Name: hcOwnDoc}, &cur); err != nil {
		return hcError(err)
	}
	l, err := parseHcLayout(cur.Value)
	return m.sourceIs(cur.Version, l, err, want)
}

// sourceIs checks termote-layout, read at version as l (perr: not one
// Termote reads), sets the mode want. Otherwise the state takes it, so the
// snapshot follows the source read, and the write is refused:
// errHcSourceChanged, or errHcOwnUnknown when Termote cannot tell the mode.
func (m *hcMux) sourceIs(version uint64, l *hcLayout, perr error, want hcLayoutMode) error {
	mode := hcModeUnknown
	if perr == nil {
		mode = hcModeOf(l)
	}
	if mode == want {
		return nil
	}
	m.state.setOwn(version, l, perr != nil, false)
	m.bump()
	if mode == hcModeUnknown {
		return errHcOwnUnknown
	}
	return errHcSourceChanged
}

// labelOwnName writes Termote's name key=name on every terminal of this
// machine the core lists that match, live or not, once termote-layout's
// source is found still Termote. none is returned when no terminal matches; a
// failed write stops there and is returned.
func (m *hcMux) labelOwnName(ctx context.Context, key, name string, match func(t *hcTerminal) bool, none error) error {
	conn, err := m.conn(ctx)
	if err != nil {
		return err
	}
	var list struct {
		Terminals []hcTerminal `json:"terminals"`
	}
	if err := conn.call(ctx, hcListParams{}, &list); err != nil {
		return hcError(err)
	}
	if err := m.checkSource(ctx, conn, hcModeTermote); err != nil {
		return err
	}
	n := 0
	for i := range list.Terminals {
		t := &list.Terminals[i]
		if !validHcAddress(t.Address) || !match(t) {
			continue
		}
		n++
		if err := conn.call(ctx, hcLabelParams{Terminal: t.Address, NameKey: key, Name: name}, nil); err != nil {
			return hcError(err)
		}
	}
	if n == 0 {
		return none
	}
	return nil
}

// renameOwnTab names tab tabID of Termote's layout: termote.tab on each of
// its terminals.
func (m *hcMux) renameOwnTab(ctx context.Context, tabID, name string) error {
	space, ok := m.spaceOfTab(ctx, tabID)
	if !ok {
		return errUnknownTab
	}
	return m.labelOwnName(ctx, hcLabelTabName, name, func(t *hcTerminal) bool {
		return t.Labels[hcLabelSpace] == space && hcTabOf(t) == tabID
	}, errUnknownTab)
}

// renameOwnGroup names space groupID: termote.group on each of its
// terminals.
func (m *hcMux) renameOwnGroup(ctx context.Context, groupID, name string) error {
	return m.labelOwnName(ctx, hcLabelGroupName, name, func(t *hcTerminal) bool {
		return t.Labels[hcLabelSpace] == groupID
	}, errUnknownGroup)
}

// spaceOfTab is the space of tab tabID in the snapshot.
func (m *hcMux) spaceOfTab(ctx context.Context, tabID string) (string, bool) {
	snap, err := m.snapshot(ctx, false)
	if err != nil {
		return "", false
	}
	for _, g := range snap.Groups {
		if slices.ContainsFunc(g.Tabs, func(t Tab) bool { return t.ID == tabID }) {
			return g.ID, true
		}
	}
	return "", false
}

// editOwnTab changes the tab of Termote's layout whose tree holds pane:
// errUnknownPane when none does.
func (m *hcMux) editOwnTab(ctx context.Context, pane string, edit func(t *hcLayoutTab) error) error {
	return m.editOwnDoc(ctx, func(l *hcLayout, _ map[string]*hcTerminal) error {
		_, t := hcLayoutFind(l, pane)
		if t == nil {
			return errUnknownPane
		}
		return edit(t)
	})
}

// splitOwn starts a shell in pane t's tab and splits t's pane for it, right
// of it or under it, ending a zoom; errNoRoom, before any shell, when the
// pane is too small to halve. A lone tab (a space but no herdr.tab)
// first gets a herdr.tab of its own (adoptLoneTab), so the new terminal can
// name it. When the shell runs but the layout cannot be written, the new
// pane still shows, right of the tab's (the layout is brought in line with
// the terminals), and the error is returned: the shell is not closed.
func (m *hcMux) splitOwn(ctx context.Context, t hcTerminal, dir SplitDir, cwd string) (string, error) {
	if !hcRoomToSplit(m.state.input().own, t.Address, dir) {
		return "", errNoRoom
	}
	space, tab := t.Labels[hcLabelSpace], t.Labels[hcLabelTab]
	group, tabName := m.hcOwnNames(space, hcTabOf(&t))
	if tab == "" {
		var err error
		if tab, err = m.adoptLoneTab(ctx, t.Address); err != nil {
			return "", err
		}
	}
	added, err := m.runNamed(ctx, hcRunParams{Space: space, Tab: tab, Cwd: cwd, GroupName: group, TabName: tabName})
	if err != nil {
		return "", err
	}
	err = m.editOwnTab(ctx, t.Address, func(lt *hcLayoutTab) error {
		lt.Root = hcRemoveLeaf(lt.Root, added)
		hcSplitLeaf(lt.Root, t.Address, added, dir)
		lt.Zoomed = ""
		return nil
	})
	if errors.Is(err, errUnknownPane) {
		err = nil // the pane is gone: the new one stays where it joined
	}
	return added, err
}

// adoptLoneTab gives the terminal of a lone tab a herdr.tab of its own (a
// fresh id), after reading it again: only while it still has a space and
// no herdr.tab. The layout names the tab by that id first, so the tab keeps
// its place among its space's tabs.
func (m *hcMux) adoptLoneTab(ctx context.Context, addr string) (string, error) {
	conn, err := m.conn(ctx)
	if err != nil {
		return "", err
	}
	var t hcTerminal
	if err := conn.call(ctx, hcGetParams{addr}, &t); err != nil {
		return "", hcError(err)
	}
	if t.Labels[hcLabelSpace] == "" || t.Labels[hcLabelTab] != "" {
		return "", errTabChanged
	}
	tab := newHcID("tb")
	err = m.editOwnTab(ctx, addr, func(lt *hcLayoutTab) error {
		if lt.ID != hcLoneTab+addr {
			return errTabChanged
		}
		lt.ID = tab
		return nil
	})
	if err != nil {
		return "", err
	}
	if err := conn.call(ctx, hcLabelParams{Terminal: addr, Tab: tab}, nil); err != nil {
		return "", hcError(err)
	}
	return tab, nil
}

// moveOwnTab moves a tab among its space's tabs in Termote's layout.
func (m *hcMux) moveOwnTab(ctx context.Context, tabID string, shown []string, index int) error {
	return m.editOwnDoc(ctx, func(l *hcLayout, _ map[string]*hcTerminal) error {
		for gi := range l.Groups {
			g := &l.Groups[gi]
			ids := make([]string, len(g.Tabs))
			for i, t := range g.Tabs {
				ids[i] = t.ID
			}
			if !slices.Contains(ids, tabID) {
				continue
			}
			order, err := hcMoveAmong(ids, shown, tabID, index, errUnknownTab)
			if err != nil {
				return err
			}
			tabs := make([]hcLayoutTab, len(order))
			for i, id := range order {
				tabs[i] = g.Tabs[slices.Index(ids, id)]
			}
			g.Tabs = tabs
			return nil
		}
		return errUnknownTab
	})
}

// moveOwnGroup moves a space among the spaces of Termote's layout.
func (m *hcMux) moveOwnGroup(ctx context.Context, groupID string, shown []string, index int) error {
	return m.editOwnDoc(ctx, func(l *hcLayout, _ map[string]*hcTerminal) error {
		ids := make([]string, len(l.Groups))
		for i, g := range l.Groups {
			ids[i] = g.ID
		}
		order, err := hcMoveAmong(ids, shown, groupID, index, errUnknownGroup)
		if err != nil {
			return err
		}
		groups := make([]hcLayoutGroup, len(order))
		for i, id := range order {
			groups[i] = l.Groups[slices.Index(ids, id)]
		}
		l.Groups = groups
		return nil
	})
}

// unzoomOwn ends the zoom of the tab whose tree holds pane, after one of
// its panes closed, as herdr does; a failure is logged only.
func (m *hcMux) unzoomOwn(ctx context.Context, others []string) {
	err := m.editOwnDoc(ctx, func(l *hcLayout, _ map[string]*hcTerminal) error {
		for _, p := range others {
			if _, t := hcLayoutFind(l, p); t != nil {
				if t.Zoomed == "" {
					return errHcDocSame
				}
				t.Zoomed = ""
				return nil
			}
		}
		return errHcDocSame
	})
	if err != nil && !errors.Is(err, errHcSourceChanged) {
		log.Printf("hc: ending the zoom after a pane closed: %v", err)
	}
}
