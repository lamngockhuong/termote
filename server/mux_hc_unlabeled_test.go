package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func withParent(t *hcTerminal, parent string) *hcTerminal {
	t.Parent = &parent
	return t
}

// tabIDs are the ids of a group's tabs, joined.
func tabIDs(g Group) string {
	ids := make([]string, len(g.Tabs))
	for i, t := range g.Tabs {
		ids[i] = t.ID
	}
	return strings.Join(ids, ",")
}

// Helpers follow their parent's tab, as many generations as it takes, after
// the helper tabs that tab already has; the rest go to the group of other
// terminals, each helper after the terminal that started it; another
// machine's terminals never show.
func TestHcUnlabeledPlacement(t *testing.T) {
	terms := map[string]*hcTerminal{
		"t1": hcTerm("t1", "sp1", "tb1", 80, 24, 1),
		"t2": hcTerm("t2", "sp1", "tb2", 80, 24, 2),
		// t1's helpers: t3 (older), then t4; t5 a helper of t3.
		"t3": withParent(hcTerm("t3", "", "", 80, 24, 3), "t1"),
		"t5": withParent(hcTerm("t5", "", "", 80, 24, 5), "t3"),
		"t4": withParent(hcTerm("t4", "", "", 80, 24, 4), "t1"),
		// Another program's terminal, and a helper of it.
		"t6": hcTerm("t6", "", "", 80, 24, 6),
		"t8": withParent(hcTerm("t8", "", "", 80, 24, 8), "t6"),
		// A helper whose parent is gone, one that names itself, a ring.
		"t9":  withParent(hcTerm("t9", "", "", 80, 24, 9), "t99"),
		"t10": withParent(hcTerm("t10", "", "", 80, 24, 10), "t10"),
		"t11": withParent(hcTerm("t11", "", "", 80, 24, 11), "t12"),
		"t12": withParent(hcTerm("t12", "", "", 80, 24, 12), "t11"),
		// Another machine's, and an ended one: never shown.
		"m/t7": hcTerm("m/t7", "", "", 80, 24, 7),
		"t13":  hcTerm("t13", "", "", 80, 24, 13),
		// A space no label may take: hidden.
		"t14": hcTerm("t14", hcOtherGroup, "tb9", 80, 24, 14),
	}
	terms["t13"].State = "finished"
	terms["t6"].Title = "ovis \x1b[31mserver"
	terms["t6"].Labels[hcLabelTabName] = "My server"
	terms["t6"].Labels[hcLabelPaneName] = "main"
	terms["t8"].Title = "watch"
	for _, own := range []bool{false, true} {
		in := hcBuildInput{terminals: terms, home: "/h"}
		if own {
			in.app = hcAppAbsent
		}
		var snap Snapshot
		for range 3 { // the same every time
			snap = buildHcSnapshot(in)
			if len(snap.Groups) != 2 {
				t.Fatalf("own %v: groups %+v", own, snap.Groups)
			}
			if got := tabIDs(snap.Groups[0]); got != "tb1,to-t3,to-t5,to-t4,tb2" {
				t.Fatalf("own %v: herdr's group %s", own, got)
			}
			other := snap.Groups[1]
			if other.ID != hcOtherGroup || !other.Other || other.Name != hcOtherName {
				t.Fatalf("other group %+v", other)
			}
			// t11 and t12 started one another: oldest first.
			if got := tabIDs(other); got != "to-t6,to-t8,to-t9,to-t10,to-t11,to-t12" {
				t.Fatalf("own %v: other terminals %s", own, got)
			}
		}
		other := snap.Groups[1]
		six, eight, nine := other.Tabs[0], other.Tabs[1], other.Tabs[2]
		if six.Name != "My server" || six.AutoNamed || !six.Unlabeled || !six.Active || len(six.Panes) != 1 ||
			six.Panes[0].Name != "main" || !six.Panes[0].Active || six.Panes[0].Title != cleanPaneName("ovis \x1b[31mserver") || six.Layout != nil {
			t.Errorf("t6's tab %+v", six)
		}
		if eight.Name != "watch" || !eight.AutoNamed || eight.Active || nine.Name != "t9" || !nine.AutoNamed {
			t.Errorf("tabs named after the title, then the address: %+v %+v", eight, nine)
		}
		for _, g := range snap.Groups {
			for _, tab := range g.Tabs {
				for _, p := range tab.Panes {
					if p.ID == "m/t7" || p.ID == "t13" || p.ID == "t14" {
						t.Errorf("%s shown", p.ID)
					}
				}
			}
		}
	}
	// Nothing without a space: no group of other terminals.
	snap := buildHcSnapshot(hcBuildInput{terminals: map[string]*hcTerminal{"t1": hcTerm("t1", "sp1", "tb1", 80, 24, 1)}})
	if len(snap.Groups) != 1 {
		t.Errorf("groups %+v", snap.Groups)
	}
}

// A full client closes and names a terminal without a space in any layout
// mode, with termote.* labels only; it is never split, moved, nor its group
// changed.
func TestHcUnlabeledOps(t *testing.T) {
	for _, mode := range []string{"own", "parsed", "foreign"} {
		s := newHcSim(t)
		switch mode {
		case "own":
			s.withDocs(t)
		case "parsed":
			s.withDoc(t)
		case "foreign":
			s.appForeign(t)
		}
		ctx := ctx5s(t)
		if err := s.m.RenameTab(ctx, "to-t5", "srv", ""); err != nil {
			t.Fatalf("%s: rename tab: %v", mode, err)
		}
		if err := s.m.RenamePane(ctx, "t3", "helper"); err != nil {
			t.Fatalf("%s: rename pane: %v", mode, err)
		}
		if got := fmt.Sprint(labelCalls(s)); got != "[t5:termote.tab=srv t3:termote.pane=helper]" {
			t.Errorf("%s: labels %s", mode, got)
		}
		waitFor(t, func() bool {
			snap, _ := s.m.Snapshot(ctx)
			other := snap.Groups[len(snap.Groups)-1]
			return other.Other && other.Tabs[0].Name == "srv"
		})
		if err := s.m.RenameTab(ctx, "to-t5", "a‮b", ""); err == nil {
			t.Errorf("%s: a bad name taken", mode)
		}
		if err := s.m.RenameTab(ctx, "to-t99", "x", ""); err != errTabChanged {
			t.Errorf("%s: rename of a terminal gone: %v", mode, err)
		}
		if _, err := s.m.SplitPane(ctx, "t5", SplitRight, ""); err != errPaneLayoutUnsupported {
			t.Errorf("%s: split: %v", mode, err)
		}
		if _, err := s.m.MoveTab(ctx, "to-t3", 0); err != errUnsupported {
			t.Errorf("%s: move: %v", mode, err)
		}
		if err := s.m.ClosePane(ctx, "t5"); err != errLastPane {
			t.Errorf("%s: close the only pane: %v", mode, err)
		}
		for name, err := range map[string]error{
			"new tab":     func() error { _, err := s.m.NewTab(ctx, hcOtherGroup, ""); return err }(),
			"task tab":    func() error { _, err := s.m.NewTaskTab(ctx, hcOtherGroup, "task", "/w"); return err }(),
			"close group": s.m.CloseGroup(ctx, hcOtherGroup),
			"rename":      s.m.RenameGroup(ctx, hcOtherGroup, "x"),
			"move":        s.m.MoveGroup(ctx, hcOtherGroup, 0),
		} {
			if err != errUnsupported {
				t.Errorf("%s: %s of the group of other terminals: %v", mode, name, err)
			}
		}
		for _, c := range s.core.callsOf("terminal.label") {
			if strings.Contains(string(c.Params), "herdr.") {
				t.Errorf("%s: a herdr label written %s", mode, c.Params)
			}
		}
		if len(s.runCalls()) != 0 {
			t.Errorf("%s: a terminal started", mode)
		}
	}
}

// Closing the tab of a terminal without a space ends it and its helpers,
// after reading it again: still without a space, started by the same one.
func TestHcUnlabeledClose(t *testing.T) {
	s := newHcSim(t)
	ctx := ctx5s(t)
	// t6, a helper of t5.
	s.mu.Lock()
	s.terms["t6"] = map[string]any{"address": "t6", "labels": map[string]string{}, "state": "live", "cols": 80, "rows": 24,
		"cwd": "/w", "parent": "t5", "created_ms": 60}
	rec := s.recLocked("t6")
	s.mu.Unlock()
	s.emit("t6", "created", rec)
	waitFor(t, func() bool { _, ok := s.m.state.terminal("t6"); return ok })

	// Given a space meanwhile (the event not seen yet): left alone.
	s.mu.Lock()
	s.terms["t3"]["labels"] = map[string]string{hcLabelSpace: "sp1"}
	s.mu.Unlock()
	if err := s.m.CloseTab(ctx, "to-t3", ""); err != errTabChanged {
		t.Errorf("close of a terminal given a space: %v", err)
	}
	// Started by another one than the client saw: left alone.
	s.mu.Lock()
	s.terms["t3"]["labels"] = map[string]string{}
	s.terms["t3"]["parent"] = "t2"
	s.mu.Unlock()
	if err := s.m.CloseTab(ctx, "to-t3", ""); err != errTabChanged {
		t.Errorf("close of a terminal of another parent: %v", err)
	}
	if got := s.killed(); len(got) != 0 {
		t.Fatalf("killed %v", got)
	}

	if err := s.m.CloseTab(ctx, "to-t5", "to-t5"); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(s.killed()); got != "[t6 t5]" {
		t.Errorf("killed %s, want the helper first", got)
	}
	// t6 ended with t5: closing its tab too (the client saw both) is done.
	waitFor(t, func() bool { tm, _ := s.m.state.terminal("t6"); return tm.State == "finished" })
	if err := s.m.CloseTab(ctx, "to-t6", ""); err != nil {
		t.Errorf("close of a terminal already ended: %v", err)
	}
	if err := s.m.CloseTab(ctx, "to-t99", ""); err != nil {
		t.Errorf("close of a terminal never seen: %v", err)
	}
	s.killErr["t3"] = "unavailable"
	s.mu.Lock()
	s.terms["t3"]["parent"] = "t1"
	s.mu.Unlock()
	if err := s.m.CloseTab(ctx, "to-t3", ""); err == nil || errors.Is(err, errTabChanged) {
		t.Errorf("a failed kill: %v", err)
	}
}

// The group of other terminals is no workspace: a job, a worktree or a
// task never names it.
func TestHcOtherGroupIsNoWorkspace(t *testing.T) {
	snap := Snapshot{Groups: []Group{{ID: "sp1"}, {ID: hcOtherGroup, Other: true}}}
	if groupIndex(snap.Groups, hcOtherGroup) != -1 || groupIndex(snap.Groups, "sp1") != 0 {
		t.Error("groupIndex")
	}
	s := newHcSim(t)
	a := &agentAPI{m: s.m, activity: newActivityTracker(time.Now, false, false)}
	if a.groupOpen(hcOtherGroup) {
		t.Error("a job may name the group of other terminals")
	}
	if !a.groupOpen("sp1") {
		t.Error("sp1 not open")
	}
	g := &gitWorktreeMux{m: s.m}
	if _, _, err := g.source(ctx5s(t), hcOtherGroup); err != errUnknownGroup {
		t.Errorf("a worktree of the group of other terminals: %v", err)
	}
}

// A terminal without a space shows to a view-only client too, which only
// observes it.
func TestHcUnlabeledViewOnly(t *testing.T) {
	s := newHcSim(t)
	ts, err := s.m.AttachView(ctx5s(t), "t5", Size{})
	if err != nil {
		t.Fatal(err)
	}
	defer ts.Close()
	hcNextSize(t, hcSizes(t, ts))
	if a := s.lastAttach(t, 1); !a.Observe {
		t.Errorf("attach %+v", a)
	}
	ts.Write([]byte("x"))
	var params struct{ Terminal string }
	for _, c := range s.core.callsOf("terminal.label") {
		json.Unmarshal(c.Params, &params)
		t.Errorf("a label written on %s", params.Terminal)
	}
}

// Closing a group closes its helpers' tabs too, after its own: a helper
// has no space to check, and one that ended with its parent is closed.
func TestHcCloseGroupWithHelper(t *testing.T) {
	s := newHcSim(t)
	ctx := ctx5s(t)
	snap, _ := s.m.Snapshot(ctx)
	if got := tabIDs(snap.Groups[0]); got != "tb1,to-t3,tb2" {
		t.Fatalf("tabs %s", got)
	}
	if err := s.m.CloseGroup(ctx, "sp1"); err != nil {
		t.Fatal(err)
	}
	// t3 ends with t1, which takes its helpers first; its tab is then
	// already closed. t5, another program's, never.
	if got := strings.Join(s.killed(), " "); got != "t3 t1 t2 t4" {
		t.Errorf("killed %s", got)
	}
}
