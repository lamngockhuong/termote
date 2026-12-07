package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

// ownTree is the tree termote-layout holds for tab now, and its zoom.
func ownTree(t *testing.T, d *fakeHcDocs, tab string) (string, string) {
	t.Helper()
	raw, _ := d.get(string(hcOwnDoc))
	l := mustLayout(t, string(raw))
	for _, g := range l.Groups {
		for _, tb := range g.Tabs {
			if tb.ID == tab {
				return layoutShape(tb.Root), tb.Zoomed
			}
		}
	}
	return "", ""
}

// labelCalls are the labels terminal.label was asked to write, as
// "t1:key=value", in order.
func labelCalls(s *hcSim) []string {
	var out []string
	for _, c := range s.core.callsOf("terminal.label") {
		var p struct {
			Terminal string
			Labels   map[string]string
		}
		json.Unmarshal(c.Params, &p)
		for k, v := range p.Labels {
			out = append(out, p.Terminal+":"+k+"="+v)
		}
	}
	return out
}

// Termote's own layout: split right and down, zoom, swap and resize change
// termote-layout; herdr-app's document is never written.
func TestHcOwnArrange(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	ctx := ctx5s(t)
	added, err := s.m.SplitPane(ctx, "t2", SplitDown, "")
	if err != nil {
		t.Fatal(err)
	}
	if tree, _ := ownTree(t, d, "tb1"); tree != fmt.Sprintf("(t1|(t2/%s))", added) {
		t.Fatalf("after split: %s", tree)
	}
	if err := s.m.ZoomPane(ctx, added, ZoomToggle); err != nil {
		t.Fatal(err)
	}
	if _, z := ownTree(t, d, "tb1"); z != added {
		t.Fatalf("zoomed %q", z)
	}
	n := d.setCount(string(hcOwnDoc))
	if err := s.m.ZoomPane(ctx, added, ZoomOn); err != nil || d.setCount(string(hcOwnDoc)) != n {
		t.Errorf("zoom on a zoomed pane: %v, %d writes", err, d.setCount(string(hcOwnDoc))-n)
	}
	if err := s.m.SwapPane(ctx, added, SwapPrev); err != nil {
		t.Fatal(err)
	}
	if tree, z := ownTree(t, d, "tb1"); tree != fmt.Sprintf("(t1|(%s/t2))", added) || z != "" {
		t.Fatalf("after swap: %s zoom %q", tree, z)
	}
	if err := s.m.SwapPane(ctx, "t2", SwapNext); err != errNoNeighbor {
		t.Errorf("swap past the end: %v", err)
	}
	// Resize: 10 cells are two steps of 0.05 on the nearest split of that axis.
	if err := s.m.ResizePane(ctx, "t2", ResizeUp, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.m.ResizePane(ctx, "t1", ResizeRight, 50); err != nil {
		t.Fatal(err)
	}
	raw, _ := d.get(string(hcOwnDoc))
	root := mustLayout(t, string(raw)).Groups[0].Tabs[0].Root
	if root.Ratio != 0.75 || root.B.Ratio != 0.4 {
		t.Errorf("ratios %v %v, want 0.75 and 0.4", root.Ratio, root.B.Ratio)
	}
	if err := s.m.ResizePane(ctx, "t1", ResizeUp, 5); err != errNoNeighbor {
		t.Errorf("resize without a split on that axis: %v", err)
	}
	// At its limit a resize writes nothing.
	n = d.setCount(string(hcOwnDoc))
	for range 5 {
		s.m.ResizePane(ctx, "t1", ResizeRight, 50)
	}
	if d.setCount(string(hcOwnDoc)) != n+1 {
		t.Errorf("%d writes past the limit, want 1", d.setCount(string(hcOwnDoc))-n)
	}
	// The snapshot shows the tree, in its leaf order.
	snap, _ := s.m.Snapshot(ctx)
	if ids := paneIDs(snap.Groups[0].Tabs[0]); fmt.Sprint(ids) != fmt.Sprintf("[t1 %s t2]", added) || len(snap.Groups[0].Tabs[0].Layout.Panes) != 3 {
		t.Errorf("snapshot panes %v", ids)
	}
	// Closing a pane ends its tab's zoom.
	s.m.ZoomPane(ctx, "t1", ZoomOn)
	if err := s.m.ClosePane(ctx, "t2"); err != nil {
		t.Fatal(err)
	}
	if _, z := ownTree(t, d, "tb1"); z != "" {
		t.Errorf("zoom after a close: %q", z)
	}
	if d.setCount(string(hcAppDoc)) != 0 {
		t.Errorf("herdr-app's document written %d times", d.setCount(string(hcAppDoc)))
	}
}

// While herdr-app arranges the panes (its document parsed, or not
// understood), zoom, swap, resize and pane names are not offered, and
// Termote's layout is never written.
func TestHcArrangeRefusedWithApp(t *testing.T) {
	for _, mode := range []string{"parsed", "foreign"} {
		s := newHcSim(t)
		if mode == "parsed" {
			s.withDoc(t)
		} else {
			s.appForeign(t)
		}
		ctx := ctx5s(t)
		if err := s.m.ZoomPane(ctx, "t1", ZoomOn); err != errPaneLayoutUnsupported {
			t.Errorf("%s zoom: %v", mode, err)
		}
		if err := s.m.SwapPane(ctx, "t1", SwapNext); err != errPaneLayoutUnsupported {
			t.Errorf("%s swap: %v", mode, err)
		}
		if err := s.m.ResizePane(ctx, "t1", ResizeRight, 5); err != errPaneLayoutUnsupported {
			t.Errorf("%s resize: %v", mode, err)
		}
		if err := s.m.RenamePane(ctx, "t1", "x"); err != errUnsupported {
			t.Errorf("%s rename pane: %v", mode, err)
		}
		if c := s.m.Caps(); c.PaneArrange || c.RenamePane || !c.PaneLayout {
			t.Errorf("%s caps %+v", mode, c)
		}
		for _, c := range s.core.callsOf("doc.set") {
			var p struct{ Name string }
			json.Unmarshal(c.Params, &p)
			if p.Name == string(hcOwnDoc) {
				t.Errorf("%s: termote-layout written", mode)
			}
		}
		if len(labelCalls(s)) != 0 {
			t.Errorf("%s: labels written %v", mode, labelCalls(s))
		}
	}
}

// Names in Termote's layout are labels on every terminal they name; a
// failed write is returned; herdr-app's document appearing stops them.
func TestHcOwnRenames(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	ctx := ctx5s(t)
	if err := s.m.RenamePane(ctx, "t1", "server"); err != nil {
		t.Fatal(err)
	}
	if err := s.m.RenameTab(ctx, "tb1", "api", "tb1"); err != nil {
		t.Fatal(err)
	}
	if err := s.m.RenameGroup(ctx, "sp1", "web"); err != nil {
		t.Fatal(err)
	}
	want := "[t1:termote.pane=server t1:termote.tab=api t2:termote.tab=api t1:termote.group=web t2:termote.group=web t4:termote.group=web]"
	got := labelCalls(s)
	if len(got) != 6 || fmt.Sprint(got[:1]) != "[t1:termote.pane=server]" {
		t.Fatalf("labels %v, want %s (any order within a name)", got, want)
	}
	for _, w := range []string{"t2:termote.tab=api", "t4:termote.group=web"} {
		found := false
		for _, g := range got {
			found = found || g == w
		}
		if !found {
			t.Errorf("no %s in %v", w, got)
		}
	}
	waitFor(t, func() bool {
		snap, _ := s.m.Snapshot(ctx)
		g := snap.Groups[0]
		return g.Name == "web" && g.Tabs[0].Name == "api" && g.Tabs[0].Panes[0].Name == "server"
	})
	if err := s.m.RenamePane(ctx, "t1", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.m.RenamePane(ctx, "t1", "a;"); err != errInvalidPaneName {
		t.Errorf("bad pane name: %v", err)
	}
	if err := s.m.RenameTab(ctx, "tbNope", "x", ""); err != errUnknownTab {
		t.Errorf("unknown tab: %v", err)
	}
	s.mu.Lock()
	s.labelErr = "unavailable"
	s.mu.Unlock()
	if err := s.m.RenameGroup(ctx, "sp1", "x"); err == nil {
		t.Error("a failed label write was not returned")
	}
	s.mu.Lock()
	s.labelErr = ""
	s.mu.Unlock()
	// herdr-app writes its document: names still go to the labels.
	d.put(string(hcAppDoc), `{"spaces":[]}`)
	if err := s.m.RenameGroup(ctx, "sp1", "z"); err != nil {
		t.Errorf("rename with herdr-app's document: %v", err)
	}
	// Another client sets the layout source to herdr-app (no event yet): no
	// name is written.
	n := len(labelCalls(s))
	d.put(string(hcOwnDoc), hcSimAppSource)
	if err := s.m.RenameGroup(ctx, "sp1", "y"); !errors.Is(err, errHcSourceChanged) || len(labelCalls(s)) != n {
		t.Errorf("rename after the source changed: %v, %d labels", err, len(labelCalls(s))-n)
	}
	if s.m.state.mode() != hcModeApp {
		t.Errorf("mode %v after the refused rename", s.m.state.mode())
	}
}

func TestHcOwnMove(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	ctx := ctx5s(t)
	if _, err := s.m.NewGroup(ctx, "two", "/v"); err != nil {
		t.Fatal(err)
	}
	if id, err := s.m.MoveTab(ctx, "tb2", 0); err != nil || id != "tb2" {
		t.Fatalf("move tab: %q %v", id, err)
	}
	snap, _ := s.m.Snapshot(ctx)
	if snap.Groups[0].Tabs[0].ID != "tb2" {
		t.Errorf("tabs %+v", snap.Groups[0].Tabs)
	}
	second := snap.Groups[1].ID
	if err := s.m.MoveGroup(ctx, second, 0); err != nil {
		t.Fatal(err)
	}
	snap, _ = s.m.Snapshot(ctx)
	if snap.Groups[0].ID != second || snap.Groups[0].Name != "two" {
		t.Errorf("groups %+v", snap.Groups)
	}
	n := d.setCount(string(hcOwnDoc))
	if err := s.m.MoveGroup(ctx, second, 0); err != nil || d.setCount(string(hcOwnDoc)) != n {
		t.Errorf("a move to its own place: %v, %d writes", err, d.setCount(string(hcOwnDoc))-n)
	}
}

// New tabs and panes carry the names they join; a named tab is named at
// once, without waiting for herdr-app.
func TestHcOwnNewTerminalsNamed(t *testing.T) {
	s := newHcSim(t)
	s.withDocs(t)
	ctx := ctx5s(t)
	if err := s.m.RenameGroup(ctx, "sp1", "web"); err != nil {
		t.Fatal(err)
	}
	if err := s.m.RenameTab(ctx, "tb1", "api", ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		snap, _ := s.m.Snapshot(ctx)
		return snap.Groups[0].Name == "web" && snap.Groups[0].Tabs[0].Name == "api"
	})
	tab, err := s.m.NewTab(ctx, "sp1", "logs")
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.m.NewTaskTab(ctx, "sp1", "task:build", "/w")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.m.SplitPane(ctx, "t1", SplitRight, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.m.NewGroup(ctx, "docs", "/d"); err != nil {
		t.Fatal(err)
	}
	runs := s.runCalls()
	label := func(i int, k string) any { return runs[i]["labels"].(map[string]any)[k] }
	if label(0, hcLabelGroupName) != "web" || label(0, hcLabelTabName) != "logs" || label(0, hcLabelTab) != tab {
		t.Errorf("new tab %v", runs[0])
	}
	if label(1, hcLabelTabName) != "task:build" || label(1, hcLabelTab) != tt.TabID {
		t.Errorf("task tab %v", runs[1])
	}
	if label(2, hcLabelGroupName) != "web" || label(2, hcLabelTabName) != "api" {
		t.Errorf("split %v", runs[2])
	}
	if label(3, hcLabelGroupName) != "docs" || label(3, hcLabelTabName) != nil {
		t.Errorf("new group %v", runs[3])
	}
	snap, _ := s.m.Snapshot(ctx)
	if g := snap.Groups[0]; g.Tabs[len(g.Tabs)-2].Name != "logs" {
		t.Errorf("tabs %+v", g.Tabs)
	}
}

// Splitting a pane too small to halve is refused before any shell starts.
func TestHcOwnSplitNoRoom(t *testing.T) {
	s := newHcSim(t)
	s.withDocs(t)
	ctx := ctx5s(t)
	pane := "t2"
	for range 10 {
		added, err := s.m.SplitPane(ctx, pane, SplitDown, "")
		if errors.Is(err, errNoRoom) {
			runs := len(s.core.callsOf("terminal.run"))
			if _, err := s.m.SplitPane(ctx, pane, SplitDown, ""); !errors.Is(err, errNoRoom) {
				t.Fatalf("again: %v", err)
			}
			if n := len(s.core.callsOf("terminal.run")); n != runs {
				t.Fatalf("%d shells started for a refused split", n-runs)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		pane = added
	}
	t.Fatal("ten splits down, never out of room")
}

// A lone tab (a space but no herdr.tab) gets a herdr.tab of its own on its
// first split, keeping its place among the space's tabs.
func TestHcOwnLoneTabSplit(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	ctx := ctx5s(t)
	s.mu.Lock()
	s.terms["t5"]["labels"] = map[string]string{hcLabelSpace: "sp1"}
	rec := s.recLocked("t5")
	s.mu.Unlock()
	s.emit("t5", "labels", map[string]any{"labels": rec["labels"]})
	waitFor(t, func() bool { tm, _ := s.m.state.terminal("t5"); return tm.Labels[hcLabelSpace] == "sp1" })
	// The lone tab first, then the others: its place to keep.
	if _, err := s.m.MoveTab(ctx, "tb-t5", 0); err != nil {
		t.Fatal(err)
	}
	added, err := s.m.SplitPane(ctx, "t5", SplitRight, "")
	if err != nil {
		t.Fatal(err)
	}
	got := labelCalls(s)
	if len(got) != 1 || !hcIDRe.MatchString(got[0][len("t5:herdr.tab="):]) {
		t.Fatalf("labels %v", got)
	}
	tab := got[0][len("t5:herdr.tab="):]
	if l := s.runCalls()[0]["labels"].(map[string]any); l[hcLabelTab] != tab {
		t.Errorf("split runs in %v, want the tab %s", l, tab)
	}
	if tree, _ := ownTree(t, d, tab); tree != "(t5|"+added+")" {
		t.Errorf("tree %q", tree)
	}
	waitFor(t, func() bool {
		snap, _ := s.m.Snapshot(ctx)
		return snap.Groups[0].Tabs[0].ID == tab && len(snap.Groups[0].Tabs[0].Panes) == 2
	})
}
