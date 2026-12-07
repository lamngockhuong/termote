//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

// Real-core tests of the layout source (hc_layout_source.go): Termote's own
// layout by default with herdr-app's document left over, termote-layout made
// from herdr-app's once, the source switched while running, and herdr-app's
// mode placing a new tab. Like mux_hc_real_test.go, only with
// TERMOTE_TEST_HC=1, each on a core of its own in a temporary directory.

// hcRealRun starts a kept terminal labelled for space and tab.
func hcRealRun(c *hcRealCore, r *hcRealRPC, space, tab string) string {
	var a struct {
		Address string `json:"address"`
	}
	r.call("terminal.run", map[string]any{"keep": true, "labels": map[string]string{hcLabelSpace: space, hcLabelTab: tab}, "cwd": c.dir}, &a)
	return a.Address
}

// hcRealSetDoc writes a document over the version the core holds and
// returns the new version.
func hcRealSetDoc(r *hcRealRPC, name hcDocName, value any) uint64 {
	var cur, set struct {
		Version uint64 `json:"version"`
	}
	r.call("doc.get", map[string]any{"name": name}, &cur)
	r.call("doc.set", map[string]any{"name": name, "version": cur.Version, "value": value}, &set)
	return set.Version
}

// hcRealOwnLayout is termote-layout as the core holds it, nil when none.
func hcRealOwnLayout(t *testing.T, r *hcRealRPC) (*hcLayout, uint64) {
	t.Helper()
	raw, v := hcRealDoc(t, r, hcOwnDoc)
	if raw == "" {
		return nil, v
	}
	return mustLayout(t, raw), v
}

// hcRealTabOf is the tab of group g holding pane.
func hcRealTabOf(g Group, pane string) (Tab, bool) {
	for _, tb := range g.Tabs {
		for _, p := range tb.Panes {
			if p.ID == pane {
				return tb, true
			}
		}
	}
	return Tab{}, false
}

// hcRealNewTabPane is the pane of a tab made by NewTab, once the snapshot
// shows it.
func hcRealNewTabPane(t *testing.T, m *hcMux, group, tab string) string {
	t.Helper()
	var pane string
	waitHc(t, "the new tab", func() bool {
		g, _ := hcRealGroup(hcRealSnapshot(t, m), group)
		for _, tb := range g.Tabs {
			if tb.ID == tab && len(tb.Panes) == 1 {
				pane = tb.Panes[0].ID
				return true
			}
		}
		return false
	})
	return pane
}

// The machine of the report (WSL): herdr-app ran there once and left its
// document (a space "termote", a tab "toi", the pane it adopted), and no
// termote-layout. Termote keeps the layout: it is made from that document
// with its names, a new tab is named at once, renamed, moved and split, and
// herdr-app's document is never written.
func TestHcRealLeftoverAppDocDefault(t *testing.T) {
	c := newHcRealCore(t)
	r := c.rpc()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	space, tab := "sp0123456789abcdef0123456789abcd11", "tb0123456789abcdef0123456789abcd11"
	t1r := hcRealRun(c, r, space, tab)
	appVersion := hcRealSetDoc(r, hcAppDoc, map[string]any{"spaces": []any{map[string]any{
		"id": space, "name": "termote", "folder": c.dir,
		"tabs": []any{map[string]any{"id": tab, "name": "toi", "root": map[string]any{
			"id": tab, "type": "row", "children": []any{
				map[string]any{"id": "adopt:p:" + t1r, "type": "block", "content": map[string]any{"terminal": t1r}, "size": map[string]any{"weight": 1}},
			},
		}}},
	}}})

	m := c.mux()
	waitHc(t, "termote-layout made with herdr-app's names", func() bool {
		g, ok := hcRealGroup(hcRealSnapshot(t, m), space)
		l, _ := hcRealOwnLayout(t, r)
		return ok && g.Name == "termote" && len(g.Tabs) == 1 && g.Tabs[0].Name == "toi" && l != nil && l.Seeded && len(l.Groups) == 1
	})
	if l := hcRealLabels(t, c, t1r); l[hcLabelGroupName] != "termote" || l[hcLabelTabName] != "toi" {
		t.Errorf("labels %v", l)
	}
	if c := m.Caps(); !c.PaneArrange || !c.RenameTab || !c.ReorderTabs {
		t.Fatalf("caps %+v", c)
	}
	added, err := m.NewTab(ctx, space, "fresh")
	if err != nil {
		t.Fatalf("new tab: %v", err)
	}
	pane := hcRealNewTabPane(t, m, space, added)
	waitHc(t, "the new tab named", func() bool {
		g, _ := hcRealGroup(hcRealSnapshot(t, m), space)
		tb, ok := hcRealTabOf(g, pane)
		return ok && tb.Name == "fresh"
	})
	if err := m.RenameTab(ctx, added, "renamed", ""); err != nil {
		t.Fatalf("rename the new tab: %v", err)
	}
	if _, err := m.MoveTab(ctx, added, 0); err != nil {
		t.Fatalf("move the new tab: %v", err)
	}
	below, err := m.SplitPane(ctx, pane, SplitDown, "")
	if err != nil {
		t.Fatalf("split down: %v", err)
	}
	waitHc(t, "every change shown", func() bool {
		g, _ := hcRealGroup(hcRealSnapshot(t, m), space)
		return len(g.Tabs) == 2 && g.Tabs[0].ID == added && g.Tabs[0].Name == "renamed" && len(g.Tabs[0].Panes) == 2 &&
			g.Tabs[0].Panes[1].ID == below && g.Tabs[1].Name == "toi"
	})
	if _, v := hcRealDoc(t, r, hcAppDoc); v != appVersion {
		t.Errorf("herdr-app's document written: version %d, was %d", v, appVersion)
	}
}

// herdr-app's document showing up while Termote keeps the layout (seeded
// already): the snapshot keeps following termote-layout, pane arrangement
// and names stay Termote's, nothing is made again, and herdr-app's document
// is never written.
func TestHcRealLeftoverAppDocIgnored(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	r := c.rpc()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	g := newHcRealGroup(t, c, m)
	first := g.Tabs[0].Panes[0].ID
	if _, err := m.SplitPane(ctx, first, SplitRight, ""); err != nil {
		t.Fatal(err)
	}
	waitHc(t, "the split", func() bool {
		g, _ = hcRealGroup(hcRealSnapshot(t, m), g.ID)
		return len(g.Tabs[0].Panes) == 2
	})
	ownRaw, ownVersion := hcRealDoc(t, r, hcOwnDoc)
	if !mustLayout(t, ownRaw).Seeded {
		t.Fatalf("termote-layout not seeded: %s", ownRaw)
	}
	appVersion := hcRealAppDoc(t, c, m, g)
	if _, v := hcRealDoc(t, r, hcOwnDoc); v != ownVersion {
		t.Errorf("termote-layout written when herdr-app's document came: version %d, was %d", v, ownVersion)
	}
	if !m.Caps().PaneArrange || m.state.mode() != hcModeTermote {
		t.Fatalf("Termote's layout given up: caps %+v", m.Caps())
	}
	if err := m.ZoomPane(ctx, first, ZoomOn); err != nil {
		t.Fatalf("zoom: %v", err)
	}
	if err := m.RenameGroup(ctx, g.ID, "from-termote"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	waitHc(t, "the zoom and the name", func() bool {
		g, _ = hcRealGroup(hcRealSnapshot(t, m), g.ID)
		return g.Name == "from-termote" && g.Tabs[0].Layout != nil && g.Tabs[0].Layout.ZoomedPaneID == first
	})
	if app, v := hcRealDoc(t, r, hcAppDoc); v != appVersion || strings.Contains(app, "from-termote") {
		t.Errorf("herdr-app's document written: version %d (was %d) %s", v, appVersion, app)
	}
	if own, _ := hcRealDoc(t, r, hcOwnDoc); !strings.Contains(own, `"zoomed":"`+first+`"`) {
		t.Errorf("termote-layout %s", own)
	}
}

// termote-layout made from herdr-app's document at the first read: the
// split's ratio from the panes' measured sizes, the tabs' order and the
// names; a new connection does not make it again. Emptied by hand, it is
// made again on the next connection, and a space Termote already named
// keeps its name.
func TestHcRealLayoutSourceSeed(t *testing.T) {
	c := newHcRealCore(t)
	r := c.rpc()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	space := "sp0123456789abcdef0123456789abcd21"
	t1, t2 := "tb0123456789abcdef0123456789abcd21", "tb0123456789abcdef0123456789abcd22"
	a, b, d := hcRealRun(c, r, space, t1), hcRealRun(c, r, space, t1), hcRealRun(c, r, space, t2)

	// The panes' sizes, as herdr-app would leave them: driven by a backend
	// of its own (a size lasts while its stream is open), whose
	// termote-layout is then taken away.
	sizer := c.mux()
	hcRealSnapshot(t, sizer)
	for addr, cols := range map[string]int{a: 150, b: 50} {
		s, err := sizer.Attach(ctx, addr, Size{Cols: cols, Rows: 30})
		if err != nil {
			t.Fatalf("attach %s: %v", addr, err)
		}
		readHcStream(s)
		s.(*hcStream).Drive(true)
		waitHc(t, "the driven size", func() bool {
			var term hcTerminal
			json.Unmarshal(c.hc("get", addr), &term)
			return term.Cols == cols
		})
		defer s.Close()
	}
	waitHc(t, "termote-layout of the sizer", func() bool { l, _ := hcRealOwnLayout(t, r); return l != nil && l.Seeded })
	hcRealSetDoc(r, hcOwnDoc, nil)

	block := func(id, term string) map[string]any {
		return map[string]any{"id": id, "type": "block", "content": map[string]any{"terminal": term}, "size": map[string]any{"weight": 1}}
	}
	app := func(name string) map[string]any {
		return map[string]any{"spaces": []any{map[string]any{"id": space, "name": name, "folder": c.dir, "tabs": []any{
			map[string]any{"id": t2, "name": "second", "root": block("p3", d)},
			map[string]any{"id": t1, "name": "first", "root": map[string]any{"id": "r1", "type": "row", "children": []any{block("p1", a), block("p2", b)}}},
		}}}}
	}
	hcRealSetDoc(r, hcAppDoc, app("seeded-space"))

	m := c.mux()
	var l *hcLayout
	var ownVersion uint64
	waitHc(t, "termote-layout made", func() bool {
		hcRealSnapshot(t, m)
		l, ownVersion = hcRealOwnLayout(t, r)
		return l != nil && l.Seeded && len(l.Groups) == 1
	})
	if got := seedShape(l); got != "sp0123456789abcdef0123456789abcd21[tb0123456789abcdef0123456789abcd22:"+d+" tb0123456789abcdef0123456789abcd21:("+a+"|"+b+")]" {
		t.Fatalf("termote-layout %s", got)
	}
	if ratio := l.Groups[0].Tabs[1].Root.Ratio; math.Abs(ratio-0.75) > 0.02 {
		t.Errorf("ratio %v, want about 0.75", ratio)
	}
	waitHc(t, "the names on the snapshot", func() bool {
		g, ok := hcRealGroup(hcRealSnapshot(t, m), space)
		return ok && g.Name == "seeded-space" && len(g.Tabs) == 2 && g.Tabs[0].Name == "second" && g.Tabs[1].Name == "first"
	})

	// A new connection: nothing made again.
	again := c.mux()
	hcRealSnapshot(t, again)
	time.Sleep(time.Second)
	if _, v := hcRealDoc(t, r, hcOwnDoc); v != ownVersion {
		t.Errorf("termote-layout written again: version %d, was %d", v, ownVersion)
	}

	// Emptied by hand, and herdr-app's space renamed: made again on the
	// next connection, the name Termote gave the space kept.
	hcRealSetDoc(r, hcOwnDoc, map[string]any{"schema": 1, "groups": []any{}})
	hcRealSetDoc(r, hcAppDoc, app("renamed-in-herdr-app"))
	third := c.mux()
	waitHc(t, "termote-layout made again", func() bool {
		hcRealSnapshot(t, third)
		l, _ := hcRealOwnLayout(t, r)
		return l != nil && l.Seeded && len(l.Groups) == 1
	})
	waitHc(t, "the name kept", func() bool {
		g, ok := hcRealGroup(hcRealSnapshot(t, third), space)
		return ok && len(g.Tabs) == 2 && g.Tabs[0].ID == t2
	})
	if g, _ := hcRealGroup(hcRealSnapshot(t, third), space); g.Name != "seeded-space" {
		t.Errorf("space name %q", g.Name)
	}
}

// The source switched while running: the caps, the snapshot and an open
// stream's layout key follow at once, and another backend on the core
// follows through the document's event; switched back, Termote's layout
// comes back as it was, never made again.
func TestHcRealLayoutSourceSwitchLive(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	r := c.rpc()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	g := newHcRealGroup(t, c, m)
	first := g.Tabs[0].Panes[0].ID
	if _, err := m.SplitPane(ctx, first, SplitRight, ""); err != nil {
		t.Fatal(err)
	}
	if err := m.ZoomPane(ctx, first, ZoomOn); err != nil {
		t.Fatal(err)
	}
	waitHc(t, "the zoom", func() bool {
		g, _ = hcRealGroup(hcRealSnapshot(t, m), g.ID)
		return len(g.Tabs[0].Panes) == 2 && g.Tabs[0].Layout != nil && g.Tabs[0].Layout.ZoomedPaneID == first
	})
	hcRealAppDoc(t, c, m, g)
	other := c.mux()
	waitHc(t, "the other backend in Termote's mode", func() bool { hcRealSnapshot(t, other); return other.Caps().PaneArrange })
	s, err := m.Attach(ctx, first, Size{Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	readHcStream(s)
	st := s.(*hcStream)
	key := st.layoutKey()
	_, ownVersion := hcRealDoc(t, r, hcOwnDoc)

	if wrote, err := m.setLayoutSource(ctx, hcSourceApp); err != nil || !wrote {
		t.Fatalf("set herdr-app: %v %v", wrote, err)
	}
	if c := m.Caps(); c.PaneArrange || !c.RenameTab {
		t.Errorf("caps with herdr-app %+v", c)
	}
	if st.layoutKey() == key {
		t.Error("the stream's layout key unchanged")
	}
	if g, _ := hcRealGroup(hcRealSnapshot(t, m), g.ID); g.Tabs[0].Layout == nil || g.Tabs[0].Layout.Zoomed {
		t.Errorf("snapshot does not follow herdr-app's document: %+v", g.Tabs[0].Layout)
	}
	waitHc(t, "the other backend in herdr-app's mode", func() bool { return !other.Caps().PaneArrange })

	if wrote, err := m.setLayoutSource(ctx, hcSourceTermote); err != nil || !wrote {
		t.Fatalf("set Termote: %v %v", wrote, err)
	}
	if g, _ := hcRealGroup(hcRealSnapshot(t, m), g.ID); g.Tabs[0].Layout == nil || g.Tabs[0].Layout.ZoomedPaneID != first {
		t.Errorf("Termote's layout not back: %+v", g.Tabs[0].Layout)
	}
	waitHc(t, "the other backend back in Termote's mode", func() bool { return other.Caps().PaneArrange })
	time.Sleep(500 * time.Millisecond)
	if _, v := hcRealDoc(t, r, hcOwnDoc); v != ownVersion+2 {
		t.Errorf("termote-layout version %d, want %d (two switches only)", v, ownVersion+2)
	}
}

// herdr-app's mode without herdr-app running: a new tab nobody adopts is
// placed in its space in herdr-app's document after the wait, named, in
// the shape herdr-app writes, and the core keeps it; written meanwhile, or
// for a space not in the document, it is not placed.
func TestHcRealAppModeNewTab(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	m.nameWait = time.Second
	r := c.rpc()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	g := newHcRealGroup(t, c, m)
	outside := newHcRealGroup(t, c, m)
	hcRealAppMode(t, m)
	hcRealAppDoc(t, c, m, g)

	added, err := m.NewTab(ctx, g.ID, "placed")
	if err != nil {
		t.Fatalf("new tab: %v", err)
	}
	pane := hcRealNewTabPane(t, m, g.ID, added)
	waitHc(t, "the tab placed and named", func() bool {
		g, _ := hcRealGroup(hcRealSnapshot(t, m), g.ID)
		tb, ok := hcRealTabOf(g, pane)
		return ok && tb.ID == added && tb.Name == "placed" && m.state.docHasTab(added)
	})
	raw, appVersion := hcRealDoc(t, r, hcAppDoc)
	doc, err := parseHcDoc(json.RawMessage(raw))
	if err != nil {
		t.Fatalf("herdr-app's document %s: %v", raw, err)
	}
	if !strings.Contains(raw, `"adopt:p:`+pane+`"`) || !strings.Contains(raw, `"terminal":"`+pane+`"`) || len(doc.Spaces) != 1 {
		t.Errorf("herdr-app's document %s", raw)
	}
	if _, err := m.MoveTab(ctx, added, 0); err != nil {
		t.Fatalf("move the placed tab: %v", err)
	}
	waitHc(t, "the placed tab first", func() bool {
		g, _ := hcRealGroup(hcRealSnapshot(t, m), g.ID)
		return len(g.Tabs) == 2 && g.Tabs[0].ID == added
	})

	// herdr-app's document written meanwhile: the tab is left to it.
	_, appVersion = hcRealDoc(t, r, hcAppDoc)
	late, err := m.NewTab(ctx, g.ID, "late")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	cur, _ := hcRealDoc(t, r, hcAppDoc)
	var value any
	json.Unmarshal([]byte(cur), &value)
	written := hcRealSetDoc(r, hcAppDoc, value)
	if written <= appVersion {
		t.Fatalf("version %d after %d", written, appVersion)
	}
	// A space herdr-app's document does not hold: nothing to place it in.
	stray, err := m.NewTab(ctx, outside.ID, "stray")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(m.nameWait + 2*time.Second)
	raw, v := hcRealDoc(t, r, hcAppDoc)
	if v != written || strings.Contains(raw, late) || strings.Contains(raw, stray) || strings.Contains(raw, outside.ID) {
		t.Errorf("placed though it may not: version %d (was %d) %s", v, written, raw)
	}
}

// herdr-app's mode without its document: the snapshot follows the labels,
// no names (nowhere to keep them), and termote-layout holds only the
// source and its seeded mark.
func TestHcRealAppModeNoAppDoc(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	m.nameWait = 500 * time.Millisecond
	r := c.rpc()
	ctx := ctx5s(t)
	g := newHcRealGroup(t, c, m)
	hcRealAppMode(t, m)
	if c := m.Caps(); c.RenameTab || c.RenameGroup || c.ReorderTabs || c.PaneArrange {
		t.Errorf("caps without herdr-app's document %+v", c)
	}
	added, err := m.NewTab(ctx, g.ID, "unnamed")
	if err != nil {
		t.Fatal(err)
	}
	hcRealNewTabPane(t, m, g.ID, added)
	time.Sleep(m.nameWait + time.Second)
	if app, _ := hcRealDoc(t, r, hcAppDoc); app != "" {
		t.Errorf("herdr-app's document made: %s", app)
	}
	l, _ := hcRealOwnLayout(t, r)
	if l == nil || l.Source != hcSourceApp || !l.Seeded || len(l.Groups) != 0 {
		raw, _ := hcRealDoc(t, r, hcOwnDoc)
		t.Errorf("termote-layout %s", raw)
	}
}
