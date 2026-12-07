package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// layoutTerm is a live terminal of herdr's in space/tab with its names.
func layoutTerm(addr, space, tab string, created int64, names map[string]string) *hcTerminal {
	t := hcTerm(addr, space, tab, 80, 24, created)
	for k, v := range names {
		t.Labels[k] = v
	}
	return t
}

func layoutTerms(ts ...*hcTerminal) map[string]*hcTerminal {
	m := map[string]*hcTerminal{}
	for _, t := range ts {
		m[t.Address] = t
	}
	return m
}

func mustLayout(t *testing.T, raw string) *hcLayout {
	t.Helper()
	l, err := parseHcLayout(json.RawMessage(raw))
	if err != nil {
		t.Fatalf("parse %s: %v", raw, err)
	}
	return l
}

// layoutShape is a tree written compactly: t1, (t1|t2) for right, (t1/t2)
// for down.
func layoutShape(n *hcLayoutNode) string {
	if n == nil {
		return ""
	}
	if n.leaf() {
		return n.Pane
	}
	sep := "|"
	if n.Split == "down" {
		sep = "/"
	}
	return "(" + layoutShape(n.A) + sep + layoutShape(n.B) + ")"
}

func TestParseHcLayout(t *testing.T) {
	if l := mustLayout(t, `null`); l.Schema != hcLayoutSchema || len(l.Groups) != 0 {
		t.Errorf("null = %+v, want an empty layout", l)
	}
	l := mustLayout(t, `{"schema":1,"groups":[{"id":"sp1","tabs":[{"id":"tb1","zoomed":"t3","root":
		{"split":"right","ratio":0.5,"a":{"pane":"t1"},"b":{"split":"down","ratio":2,"a":{"pane":"t2"},"b":{"pane":"t3"}}}}]}]}`)
	root := l.Groups[0].Tabs[0].Root
	if layoutShape(root) != "(t1|(t2/t3))" || root.B.Ratio != hcMaxRatio || l.Groups[0].Tabs[0].Zoomed != "t3" {
		t.Errorf("parsed %s ratio %v", layoutShape(root), root.B.Ratio)
	}
	if r := mustLayout(t, `{"schema":1,"groups":[{"id":"s","tabs":[{"id":"t","root":{"split":"down","a":{"pane":"t1"},"b":{"pane":"t2"}}}]}]}`); r.Groups[0].Tabs[0].Root.Ratio != 0.5 {
		t.Errorf("a missing ratio is %v, want an even split", r.Groups[0].Tabs[0].Root.Ratio)
	}
	deep := `{"pane":"t1"}`
	for range hcDocMaxDepth + 1 {
		deep = `{"split":"right","a":` + deep + `,"b":{"pane":"t2"}}`
	}
	for _, bad := range []string{
		`{"schema":2,"groups":[]}`,
		`{"groups":[]}`,
		`[]`,
		`{"schema":1,"groups":[{"id":"","tabs":[]}]}`,
		`{"schema":1,"groups":[{"id":"sp\u001b","tabs":[]}]}`,
		`{"schema":1,"groups":[{"id":"s","tabs":[{"id":"t","root":{"pane":"m/t7"}}]}]}`,
		`{"schema":1,"groups":[{"id":"s","tabs":[{"id":"t","root":{"pane":"t1","a":{"pane":"t2"}}}]}]}`,
		`{"schema":1,"groups":[{"id":"s","tabs":[{"id":"t","root":{"split":"left","a":{"pane":"t1"},"b":{"pane":"t2"}}}]}]}`,
		`{"schema":1,"groups":[{"id":"s","tabs":[{"id":"t","root":{"split":"down","a":{"pane":"t1"}}}]}]}`,
		`{"schema":1,"groups":[{"id":"s","tabs":[{"id":"t","zoomed":"x","root":{"pane":"t1"}}]}]}`,
		`{"schema":1,"groups":[{"id":"s","tabs":[{"id":"t","root":` + deep + `}]}]}`,
	} {
		if _, err := parseHcLayout(json.RawMessage(bad)); !errors.Is(err, errHcLayoutSchema) {
			t.Errorf("%.80s: %v, want errHcLayoutSchema", bad, err)
		}
	}
}

// The tree follows the terminals: gone panes leave (their sibling takes
// the place), a terminal labelled for a tab joins it on the right, a moved
// one leaves its old tab, tabs and spaces the document does not list follow
// those it does, oldest first; a zoom of a pane that is gone ends.
func TestReconcileHcLayout(t *testing.T) {
	terms := layoutTerms(
		layoutTerm("t1", "sp1", "tb1", 1, nil),
		layoutTerm("t2", "sp1", "tb2", 2, nil), // moved out of tb1
		layoutTerm("t3", "sp1", "tb1", 3, nil), // not in the tree yet
		layoutTerm("t4", "sp1", "tb1", 4, nil),
		layoutTerm("t9", "sp2", "tb9", 9, nil),
		layoutTerm("t5", "", "", 5, nil), // another app's
	)
	l := mustLayout(t, `{"schema":1,"groups":[
		{"id":"spGone","tabs":[{"id":"tbGone","root":{"pane":"t8"}}]},
		{"id":"sp1","tabs":[
			{"id":"tb1","zoomed":"t7","root":{"split":"right","ratio":0.3,"a":{"pane":"t1"},
				"b":{"split":"down","a":{"pane":"t2"},"b":{"split":"right","a":{"pane":"t7"},"b":{"pane":"t4"}}}}},
			{"id":"tbE","root":{"pane":"t7"}}]}]}`)
	before := layoutShape(l.Groups[1].Tabs[0].Root)
	r := reconcileHcLayout(l, terms, hcKeepShown)
	if layoutShape(l.Groups[1].Tabs[0].Root) != before {
		t.Fatal("the layout given was changed")
	}
	var got []string
	for _, g := range r.Groups {
		for _, tb := range g.Tabs {
			got = append(got, g.ID+"/"+tb.ID+"="+layoutShape(tb.Root)+"@"+tb.Zoomed)
		}
	}
	want := []string{"sp1/tb1=((t1|t4)|t3)@", "sp1/tb2=t2@", "sp2/tb9=t9@"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reconciled %v, want %v", got, want)
	}
	if ratio := r.Groups[0].Tabs[0].Root.A.Ratio; ratio != 0.3 {
		t.Errorf("kept split's ratio %v, want 0.3", ratio)
	}
	if ratio := r.Groups[0].Tabs[0].Root.Ratio; ratio != 2.0/3 {
		t.Errorf("a pane joins as wide as the others: ratio %v", ratio)
	}
	// A pane repeated stays where it comes first.
	dup := mustLayout(t, `{"schema":1,"groups":[{"id":"sp1","tabs":[{"id":"tb1","root":{"split":"right","a":{"pane":"t1"},"b":{"pane":"t1"}}}]}]}`)
	if s := layoutShape(reconcileHcLayout(dup, layoutTerms(layoutTerm("t1", "sp1", "tb1", 1, nil)), hcKeepShown).Groups[0].Tabs[0].Root); s != "t1" {
		t.Errorf("repeated pane: %s", s)
	}
	// Labels alone (no document): the label placement's order, side by side.
	r = reconcileHcLayout(nil, terms, hcKeepShown)
	if len(r.Groups) != 2 || layoutShape(r.Groups[0].Tabs[0].Root) != "((t1|t3)|t4)" || r.Groups[0].Tabs[1].ID != "tb2" {
		t.Errorf("from labels: %+v", r.Groups)
	}
	// A write keeps a pane whose terminal the core still lists though the
	// snapshot does not show it yet; a finished one leaves.
	waiting := layoutTerm("t7", "sp1", "tb1", 7, nil)
	waiting.State = "starting"
	done := layoutTerm("t4", "sp1", "tb1", 4, nil)
	done.State = "finished"
	listed := layoutTerms(layoutTerm("t1", "sp1", "tb1", 1, nil), waiting, done)
	l = mustLayout(t, `{"schema":1,"groups":[{"id":"sp1","tabs":[{"id":"tb1","root":{"split":"right","a":{"pane":"t1"},"b":{"split":"right","a":{"pane":"t7"},"b":{"pane":"t4"}}}}]}]}`)
	if s := layoutShape(reconcileHcLayout(l, listed, hcKeepListed).Groups[0].Tabs[0].Root); s != "(t1|t7)" {
		t.Errorf("for a write: %s", s)
	}
}

func TestHcLayoutRects(t *testing.T) {
	l := mustLayout(t, `{"schema":1,"groups":[{"id":"s","tabs":[{"id":"t","zoomed":"t3","root":
		{"split":"right","ratio":0.5,"a":{"pane":"t1"},"b":{"split":"down","ratio":0.6,"a":{"pane":"t2"},"b":{"pane":"t3"}}}}]}]}`)
	got := hcLayoutTabLayout(l.Groups[0].Tabs[0])
	want := &TabLayout{Cols: hcFrameCols, Rows: hcFrameRows, Zoomed: true, ZoomedPaneID: "t3", Panes: []PaneLayout{
		{ID: "t1", X: 0, Y: 0, Cols: 100, Rows: 50},
		{ID: "t2", X: 100, Y: 0, Cols: 100, Rows: 30},
		{ID: "t3", X: 100, Y: 30, Cols: 100, Rows: 20},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("layout %+v, want %+v", got, want)
	}
	// However deep, the frame never splits below a cell: a side left
	// without one gets no rect.
	root := &hcLayoutNode{Pane: "t1"}
	for range 40 {
		root = &hcLayoutNode{Split: "right", Ratio: hcMaxRatio, A: root, B: &hcLayoutNode{Pane: "t2"}}
	}
	for _, r := range hcLayoutRects(root) {
		if r.Cols < 1 || r.Rows < 1 || r.X+r.Cols > hcFrameCols {
			t.Errorf("rect %+v outside the frame", r)
		}
	}
}

// A split needs two cells across the pane, and a resize that would leave a
// pane without a cell is refused: every pane keeps a place in the view.
func TestHcLayoutNoRoom(t *testing.T) {
	leaf := func(p string) *hcLayoutNode { return &hcLayoutNode{Pane: p} }
	// 50 rows: t1 45, then 5 rows for t4 above t2|t3 (1 row) and t5/t6
	// (2 rows, one each).
	low := &hcLayoutNode{Split: "down", Ratio: 0.5, A: leaf("t5"), B: leaf("t6")}
	mid := &hcLayoutNode{Split: "down", Ratio: 0.65, A: leaf("t4"), B: low}
	root := &hcLayoutNode{Split: "down", Ratio: hcMaxRatio, A: leaf("t1"), B: mid}
	l := &hcLayout{Groups: []hcLayoutGroup{{ID: "s", Tabs: []hcLayoutTab{{ID: "t", Root: root}}}}}
	r := hcLayoutRects(root)
	if r["t5"].Rows != 1 || r["t5"].Cols != hcFrameCols || !hcAllPlaced(root) {
		t.Fatalf("t5 %+v, want 1 row; placed %v", r["t5"], hcAllPlaced(root))
	}
	if hcRoomToSplit(l, "t5", SplitDown) {
		t.Error("a one-row pane split down")
	}
	if !hcRoomToSplit(l, "t5", SplitRight) || !hcRoomToSplit(l, "t1", SplitDown) {
		t.Error("room refused")
	}
	if !hcRoomToSplit(l, "t9", SplitDown) {
		t.Error("a pane the layout does not place refused")
	}
	// A step down for t4 (0.65 to 0.7) would leave t5/t6 one row: refused,
	// the ratio unchanged.
	if err := hcResizeLeaf(root, "t4", ResizeDown, 5); err != errNoRoom || mid.Ratio != 0.65 {
		t.Fatalf("resize hiding a pane: %v, ratio %v", err, mid.Ratio)
	}
	// With room, a resize goes through.
	if err := hcResizeLeaf(root, "t4", ResizeUp, 5); err != nil || mid.Ratio != 0.6 {
		t.Fatalf("resize with room: %v, ratio %v", err, mid.Ratio)
	}
}

func TestHcNameOf(t *testing.T) {
	terms := layoutTerms(
		layoutTerm("t1", "sp1", "tb1", 1, map[string]string{hcLabelGroupName: "old"}),
		layoutTerm("t2", "sp1", "tb1", 2, map[string]string{hcLabelGroupName: "web"}),
		layoutTerm("t3", "sp1", "tb2", 3, map[string]string{hcLabelGroupName: "web"}),
		layoutTerm("t4", "sp2", "tb3", 4, map[string]string{hcLabelGroupName: "x‮"}),
		layoutTerm("t5", "sp3", "tb4", 6, map[string]string{hcLabelGroupName: "b"}),
		layoutTerm("t6", "sp3", "tb4", 5, map[string]string{hcLabelGroupName: "a"}),
	)
	space := func(id string) func(*hcTerminal) bool {
		return func(t *hcTerminal) bool { return t.Labels[hcLabelSpace] == id }
	}
	for id, want := range map[string]string{"sp1": "web", "sp2": "x", "sp3": "a", "sp9": ""} {
		if got := hcNameOf(terms, hcLabelGroupName, space(id)); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

// With the layout source Termote, the snapshot follows termote-layout: its
// order, trees and zoom, named by the termote.* labels, whatever herdr-app's
// document holds.
func TestHcOwnSnapshot(t *testing.T) {
	terms := layoutTerms(
		layoutTerm("t1", "sp1", "tb1", 1, map[string]string{hcLabelGroupName: "web", hcLabelTabName: "api", hcLabelPaneName: " server "}),
		layoutTerm("t2", "sp1", "tb1", 2, map[string]string{hcLabelGroupName: "web", hcLabelTabName: "api"}),
		layoutTerm("t3", "sp1", "tb2", 3, map[string]string{hcLabelGroupName: "web"}),
		layoutTerm("t4", "sp2", "tb3", 4, nil),
	)
	own := mustLayout(t, `{"schema":1,"groups":[
		{"id":"sp2","tabs":[{"id":"tb3","root":{"pane":"t4"}}]},
		{"id":"sp1","tabs":[{"id":"tb2","root":{"pane":"t3"}},
			{"id":"tb1","zoomed":"t2","root":{"split":"down","ratio":0.25,"a":{"pane":"t2"},"b":{"pane":"t1"}}}]}]}`)
	in := hcBuildInput{terminals: terms, app: hcAppAbsent, own: own, ownFresh: true, home: "/home/u"}
	snap := buildHcSnapshot(in)
	if len(snap.Groups) != 2 || snap.Groups[0].ID != "sp2" || snap.Groups[1].Name != "web" || snap.Groups[0].Name != "w" {
		t.Fatalf("groups %+v", snap.Groups)
	}
	g := snap.Groups[1]
	if g.Tabs[0].ID != "tb2" || g.Tabs[0].Name != "1" || !g.Tabs[0].AutoNamed || g.Tabs[1].Name != "api" || g.Tabs[1].AutoNamed {
		t.Errorf("tabs %+v", g.Tabs)
	}
	tb := g.Tabs[1]
	if ids := paneIDs(tb); !reflect.DeepEqual(ids, []string{"t2", "t1"}) || tb.Panes[1].Name != "server" || tb.Panes[0].Name != "" || !tb.Panes[0].Active {
		t.Errorf("panes %+v", tb.Panes)
	}
	l := tb.Layout
	if l == nil || !l.Zoomed || l.ZoomedPaneID != "t2" || len(l.Panes) != 2 || l.Panes[0].Rows != 13 || l.Panes[1].Y != 13 {
		t.Errorf("layout %+v", l)
	}
	// herdr-app's document, whatever it is, changes nothing.
	appDoc := &hcDoc{Spaces: []hcDocSpace{{ID: "sp1", Name: "app", Tabs: []hcDocTab{{ID: "tb1", Name: "x"}}}}}
	for _, app := range []hcAppState{hcAppUnknown, hcAppForeign, hcAppParsed} {
		in.app, in.doc = app, appDoc
		if got := buildHcSnapshot(in); !reflect.DeepEqual(got, snap) {
			t.Errorf("%v: snapshot changed", app)
		}
	}
	in.app, in.doc = hcAppAbsent, nil
	// The layout source herdr-app, not known (not read on this connection,
	// a source Termote does not know) or a termote-layout Termote cannot
	// read: the termote.* labels are not used, and labels place the panes.
	odd := hcLayoutClone(own)
	odd.Source = "elsewhere"
	app := hcLayoutClone(own)
	app.Source = hcSourceApp
	for name, c := range map[string]struct {
		own        *hcLayout
		bad, fresh bool
	}{"herdr-app": {app, false, true}, "not read": {own, false, false}, "odd source": {odd, false, true}, "bad": {nil, true, true}} {
		in.own, in.ownBad, in.ownFresh = c.own, c.bad, c.fresh
		if in.ownLayout() {
			t.Errorf("%s: own layout", name)
		}
		snap := buildHcSnapshot(in)
		if snap.Groups[0].ID != "sp1" {
			t.Errorf("%s: groups %+v", name, snap.Groups)
		}
		for _, g := range snap.Groups {
			if g.Name == "web" {
				t.Errorf("%s: group named by a label", name)
			}
			for _, tb := range g.Tabs {
				if tb.Layout != nil || tb.Name == "api" {
					t.Errorf("%s: tab %+v from Termote's layout", name, tb)
				}
			}
		}
	}
	// Not known, herdr-app's document understood: it places the panes.
	in.own, in.ownBad, in.ownFresh, in.app, in.doc = odd, false, true, hcAppParsed, appDoc
	if snap := buildHcSnapshot(in); snap.Groups[0].Name != "app" {
		t.Errorf("odd source with herdr-app's document: %+v", snap.Groups)
	}
}

// The mode the layout source sets.
func TestHcModeOf(t *testing.T) {
	for raw, want := range map[string]hcLayoutMode{
		`null`:                              hcModeTermote,
		`{"schema":1,"groups":[]}`:          hcModeTermote,
		`{"schema":1,"source":"termote"}`:   hcModeTermote,
		`{"schema":1,"source":"herdr-app"}`: hcModeApp,
		`{"schema":1,"source":"Herdr-App"}`: hcModeUnknown,
		`{"schema":1,"source":"zellij"}`:    hcModeUnknown,
	} {
		l, err := parseHcLayout(json.RawMessage(raw))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got := hcModeOf(l); got != want {
			t.Errorf("%s: mode %v, want %v", raw, got, want)
		}
	}
	if hcModeOf(nil) != hcModeUnknown {
		t.Error("nil layout has a mode")
	}
	// A source of another type is not a schema-1 layout.
	if _, err := parseHcLayout(json.RawMessage(`{"schema":1,"source":1}`)); err == nil {
		t.Error("numeric source read")
	}
}

// source and seeded survive every change of the layout.
func TestHcLayoutKeepsSourceAndSeeded(t *testing.T) {
	terms := layoutTerms(layoutTerm("t1", "sp1", "tb1", 1, nil))
	l := mustLayout(t, `{"schema":1,"source":"odd","seeded":true,"groups":[{"id":"sp1","tabs":[{"id":"tb1","root":{"pane":"t1"}}]}]}`)
	for name, got := range map[string]*hcLayout{
		"reconcile": reconcileHcLayout(l, terms, hcKeepListed),
		"clone":     hcLayoutClone(l),
	} {
		if got.Source != "odd" || !got.Seeded {
			t.Errorf("%s: %+v", name, got)
		}
		raw, _ := json.Marshal(got)
		if back := mustLayout(t, string(raw)); back.Source != "odd" || !back.Seeded {
			t.Errorf("%s: round trip %s", name, raw)
		}
	}
	// Termote's own source is written as no field.
	raw, _ := json.Marshal(&hcLayout{Schema: 1})
	if strings.Contains(string(raw), "source") || strings.Contains(string(raw), "seeded") {
		t.Errorf("default written as %s", raw)
	}
}

// withDocs gives the sim's core documents of its own (both unwritten) and
// terminal.list, and returns them.
func (s *hcSim) withDocs(t *testing.T) *fakeHcDocs {
	t.Helper()
	d := newFakeHcDocs()
	s.mu.Lock()
	core := s.core
	s.mu.Unlock()
	d.install(core)
	core.handle("terminal.list", func(f *fakeHcCore, id uint64, _ json.RawMessage) {
		s.mu.Lock()
		var list []any
		for a := range s.terms {
			list = append(list, s.recLocked(a))
		}
		s.mu.Unlock()
		f.reply(id, map[string]any{"terminals": list, "hidden_finished": 0, "machines": []any{}})
	})
	return d
}

// zoomFirst zooms the first pane of the first tab of Termote's layout.
func zoomFirst(l *hcLayout, _ map[string]*hcTerminal) error {
	t := &l.Groups[0].Tabs[0]
	t.Zoomed = hcLayoutLeaves(t.Root)[0]
	return nil
}

// A core no client ever wrote a layout on: the first change creates
// termote-layout at version 0; herdr-app's document is never created.
func TestHcOwnLayoutFirstWrite(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	if !s.m.state.ownLayout() {
		t.Fatal("no own layout without herdr-app's document")
	}
	if err := s.m.editOwnDoc(ctx5s(t), zoomFirst); err != nil {
		t.Fatal(err)
	}
	var first struct{ Version uint64 }
	json.Unmarshal(s.core.callsOf("doc.set")[0].Params, &first)
	raw, ver := d.get(string(hcOwnDoc))
	if first.Version != 0 || ver != 1 || d.setCount(string(hcAppDoc)) != 0 {
		t.Fatalf("first write at %d, now %d; herdr-app writes %d", first.Version, ver, d.setCount(string(hcAppDoc)))
	}
	l := mustLayout(t, string(raw))
	if layoutShape(l.Groups[0].Tabs[0].Root) != "(t1|t2)" || l.Groups[0].Tabs[0].Zoomed != "t1" || l.Groups[0].Tabs[1].ID != "tb2" {
		t.Errorf("written %s", raw)
	}
	if strings.Contains(string(raw), "t5") || strings.Contains(string(raw), "t3") {
		t.Errorf("another app's terminal written: %s", raw)
	}
	// The state takes the write at once: the next snapshot shows the zoom.
	snap, _ := s.m.Snapshot(ctx5s(t))
	if l := snap.Groups[0].Tabs[0].Layout; l == nil || l.ZoomedPaneID != "t1" {
		t.Errorf("snapshot after the write: %+v", l)
	}
	// An edit that changes nothing writes nothing.
	n := d.setCount(string(hcOwnDoc))
	if err := s.m.editOwnDoc(ctx5s(t), func(*hcLayout, map[string]*hcTerminal) error { return errHcDocSame }); err != nil || d.setCount(string(hcOwnDoc)) != n {
		t.Errorf("no-op edit: %v, %d writes", err, d.setCount(string(hcOwnDoc))-n)
	}
}

// herdr-app writes its document: with the layout source Termote, the
// snapshot still follows Termote's layout, which is still written, and
// herdr-app's document is not.
func TestHcOwnLayoutIgnoresAppDoc(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	if err := s.m.editOwnDoc(ctx5s(t), zoomFirst); err != nil {
		t.Fatal(err)
	}
	v := d.put(string(hcAppDoc), `{"spaces":[{"id":"sp1","name":"app","folder":"/w","tabs":[{"id":"tb1","name":"","root":{"id":"b1","type":"block","content":{"terminal":"t1"}}}]}]}`)
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": v})
	waitFor(t, func() bool { return s.m.state.docVersion(hcAppDoc) == v })
	snap, _ := s.m.Snapshot(ctx5s(t))
	if snap.Groups[0].Name == "app" || !snap.Groups[0].Tabs[0].Layout.Zoomed || !s.m.Caps().PaneArrange {
		t.Errorf("snapshot follows herdr-app: %+v", snap.Groups[0])
	}
	if err := s.m.RenameTab(ctx5s(t), "tb1", "mine", "tb1"); err != nil {
		t.Errorf("rename: %v", err)
	}
	if err := s.m.editOwnDoc(ctx5s(t), func(l *hcLayout, _ map[string]*hcTerminal) error {
		l.Groups[0].Tabs[0].Zoomed = ""
		return nil
	}); err != nil {
		t.Errorf("own write with herdr-app's document: %v", err)
	}
	if _, ver := d.get(string(hcAppDoc)); ver != v || d.setCount(string(hcAppDoc)) != 0 {
		t.Errorf("herdr-app's document written: version %d, %d writes", ver, d.setCount(string(hcAppDoc)))
	}
}

// Another client sets the layout source to herdr-app between Termote's
// reads: the write reads termote-layout again and does not go through, even
// before its event arrives; the snapshot follows herdr-app's at once.
func TestHcOwnLayoutCheckedBeforeWrite(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	d.put(string(hcOwnDoc), hcSimAppSource) // no event
	if err := s.m.editOwnDoc(ctx5s(t), zoomFirst); !errors.Is(err, errHcSourceChanged) {
		t.Errorf("write over a new layout source: %v", err)
	}
	if d.setCount(string(hcOwnDoc)) != 0 || s.m.state.ownLayout() || s.m.state.mode() != hcModeApp {
		t.Errorf("own layout written (%d) or still kept", d.setCount(string(hcOwnDoc)))
	}
}

// The source changes between two tries of one write (a conflict): the
// second try reads it and writes nothing.
func TestHcOwnLayoutSourceChangesBetweenTries(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	d.beforeSet = func(name string) {
		if name == string(hcOwnDoc) {
			d.beforeSet = nil
			d.put(name, hcSimAppSource) // the write conflicts
		}
	}
	if err := s.m.editOwnDoc(ctx5s(t), zoomFirst); !errors.Is(err, errHcSourceChanged) {
		t.Errorf("write after the source changed: %v", err)
	}
	if raw, _ := d.get(string(hcOwnDoc)); string(raw) != hcSimAppSource {
		t.Errorf("termote-layout %s", raw)
	}
}

// termote-layout could not be read on this connection: no layout is
// followed or written until a later read gives the source.
func TestHcOwnLayoutWaitsForItsRead(t *testing.T) {
	s := newHcSim(t)
	s.m.docRetry = 20 * time.Millisecond
	d := s.withDocs(t)
	d.mu.Lock()
	d.getErr[string(hcOwnDoc)] = 2
	d.mu.Unlock()
	d.put(string(hcOwnDoc), `{"schema":1,"seeded":true,"groups":[]}`)
	s.missed()
	waitFor(t, func() bool { return !s.m.state.ownLayout() })
	waitFor(t, func() bool { return s.m.state.ownLayout() })
	d.mu.Lock()
	left := d.getErr[string(hcOwnDoc)]
	d.mu.Unlock()
	if left != 0 {
		t.Errorf("%d failed reads not tried again", left)
	}
}

// The mode is known only once termote-layout is read on the connection: a
// new connection forgets it, whatever was read on the one before.
func TestHcModeForgottenWithTheConnection(t *testing.T) {
	st := newHcState()
	if st.mode() != hcModeUnknown || st.modeError() != errHcNoLayout {
		t.Fatal("mode before any read")
	}
	if !st.setOwn(3, &hcLayout{Schema: 1}, false, true) || st.mode() != hcModeTermote {
		t.Fatal("first read")
	}
	if st.setOwn(4, &hcLayout{Schema: 1}, false, false) {
		t.Error("second read is a first one")
	}
	st.reset(1, nil)
	if st.mode() != hcModeUnknown {
		t.Error("mode kept over a fresh snapshot")
	}
	// An older version is taken while none was read on the connection.
	if !st.setOwn(2, &hcLayout{Schema: 1, Source: hcSourceApp}, false, false) || st.mode() != hcModeApp {
		t.Error("older read on a new connection dropped")
	}
	st.forgetConn()
	if st.mode() != hcModeUnknown {
		t.Error("mode kept without a connection")
	}
	st.setOwn(5, nil, true, true)
	if st.mode() != hcModeUnknown || st.modeError() != errHcOwnUnknown {
		t.Error("bad layout")
	}
}

// A termote-layout of another schema is neither followed nor written over.
func TestHcOwnLayoutForeignSchema(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	d.put(string(hcOwnDoc), `null`) // past the version the sim's core started at
	v := d.put(string(hcOwnDoc), `{"schema":2,"panes":"elsewhere"}`)
	s.emit("", "doc", map[string]any{"name": hcOwnDoc, "version": v})
	waitFor(t, func() bool { return !s.m.state.ownLayout() })
	if err := s.m.editOwnDoc(ctx5s(t), zoomFirst); !errors.Is(err, errHcOwnUnknown) || d.setCount(string(hcOwnDoc)) != 0 {
		t.Errorf("wrote over another schema: %v", err)
	}
	if raw, _ := d.get(string(hcOwnDoc)); string(raw) != `{"schema":2,"panes":"elsewhere"}` {
		t.Errorf("document changed: %s", raw)
	}
}

// Another client keeps writing termote-layout: three conflicts, then busy.
func TestHcOwnLayoutBusy(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	d.mu.Lock()
	d.conflicts[string(hcOwnDoc)] = hcDocWriteTries
	d.mu.Unlock()
	if err := s.m.editOwnDoc(ctx5s(t), zoomFirst); err != errHcDocBusy {
		t.Errorf("busy: %v", err)
	}
	d.mu.Lock()
	d.conflicts[string(hcOwnDoc)] = 1
	d.mu.Unlock()
	if err := s.m.editOwnDoc(ctx5s(t), zoomFirst); err != nil {
		t.Errorf("one conflict: %v", err)
	}
}

// appForeign sets the sim's layout source to herdr-app and gives its core a
// herdr-app document Termote does not understand: the terminals are placed
// by label, and nothing is written.
func (s *hcSim) appForeign(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	core := s.core
	s.mu.Unlock()
	core.handle("doc.get", func(f *fakeHcCore, id uint64, params json.RawMessage) {
		var p struct{ Name hcDocName }
		json.Unmarshal(params, &p)
		if p.Name == hcAppDoc {
			f.reply(id, map[string]any{"value": map[string]any{"spaces": "not herdr-app's"}, "version": 3})
			return
		}
		f.reply(id, map[string]any{"value": json.RawMessage(hcSimAppSource), "version": 2})
	})
	s.emit("", "doc", map[string]any{"name": hcOwnDoc, "version": 2})
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": 3})
	waitFor(t, func() bool {
		s.m.state.mu.Lock()
		defer s.m.state.mu.Unlock()
		return s.m.state.app == hcAppForeign && hcStateMode(s.m.state.own, s.m.state.ownBad, s.m.state.ownFresh) == hcModeApp
	})
}
