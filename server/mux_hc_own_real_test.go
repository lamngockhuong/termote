//go:build !windows

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Real-core tests of Termote's own layout, the agents' facts, terminals
// without a space and restore_screen: like mux_hc_real_test.go, only with
// TERMOTE_TEST_HC=1, each on a core of its own in a temporary directory.

// hcRealShape is what a snapshot shows of the layout: groups, tabs, panes
// with their names and each tab's layout, nothing a shell changes.
func hcRealShape(s Snapshot) string {
	var b strings.Builder
	for _, g := range s.Groups {
		fmt.Fprintf(&b, "[%s %q other=%v", g.ID, g.Name, g.Other)
		for _, tb := range g.Tabs {
			fmt.Fprintf(&b, " {%s %q auto=%v", tb.ID, tb.Name, tb.AutoNamed)
			for _, p := range tb.Panes {
				fmt.Fprintf(&b, " %s:%q", p.ID, p.Name)
			}
			if l := tb.Layout; l != nil {
				fmt.Fprintf(&b, " zoom=%q", l.ZoomedPaneID)
				for _, p := range l.Panes {
					fmt.Fprintf(&b, " %s@%d,%d+%dx%d", p.ID, p.X, p.Y, p.Cols, p.Rows)
				}
			}
			b.WriteString("}")
		}
		b.WriteString("]")
	}
	return b.String()
}

// hcRealDoc is a document's value as the core holds it ("" when none).
func hcRealDoc(t *testing.T, r *hcRealRPC, name hcDocName) (string, uint64) {
	t.Helper()
	var got struct {
		Value   json.RawMessage `json:"value"`
		Version uint64          `json:"version"`
	}
	r.call("doc.get", map[string]any{"name": name}, &got)
	if string(got.Value) == "null" {
		return "", got.Version
	}
	return string(got.Value), got.Version
}

// hcRealLabels are a terminal's labels.
func hcRealLabels(t *testing.T, c *hcRealCore, addr string) map[string]string {
	t.Helper()
	var term struct {
		Labels map[string]string `json:"labels"`
	}
	if err := json.Unmarshal(c.hc("get", addr), &term); err != nil {
		t.Fatal(err)
	}
	return term.Labels
}

// Without herdr-app's document Termote keeps the layout itself: splits in
// both directions, resize, swap, zoom, names and order go to termote-layout
// (never herdr-app), and a new core and a new backend show the same.
func TestHcRealOwnLayout(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	r := c.rpc()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	g := newHcRealGroup(t, c, m)
	if !m.Caps().PaneArrange {
		t.Fatal("no pane arrangement in Termote's own layout")
	}
	first := g.Tabs[0].Panes[0].ID
	right, err := m.SplitPane(ctx, first, SplitRight, "")
	if err != nil {
		t.Fatalf("split right: %v", err)
	}
	down, err := m.SplitPane(ctx, right, SplitDown, "")
	if err != nil {
		t.Fatalf("split down: %v", err)
	}
	waitHc(t, "three panes laid out", func() bool {
		g, _ = hcRealGroup(hcRealSnapshot(t, m), g.ID)
		return len(g.Tabs[0].Panes) == 3 && g.Tabs[0].Layout != nil && len(g.Tabs[0].Layout.Panes) == 3
	})
	at := map[string]PaneLayout{}
	for _, p := range g.Tabs[0].Layout.Panes {
		at[p.ID] = p
	}
	if !(at[right].X > at[first].X && at[down].X == at[right].X && at[down].Y > at[right].Y) {
		t.Fatalf("layout %+v", g.Tabs[0].Layout)
	}
	if err := m.ResizePane(ctx, first, ResizeRight, 10); err != nil {
		t.Fatalf("resize: %v", err)
	}
	if err := m.SwapPane(ctx, down, SwapPrev); err != nil {
		t.Fatalf("swap: %v", err)
	}
	if err := m.ZoomPane(ctx, first, ZoomOn); err != nil {
		t.Fatalf("zoom: %v", err)
	}
	if err := m.RenamePane(ctx, right, "logs"); err != nil {
		t.Fatalf("rename pane: %v", err)
	}
	if err := m.RenameTab(ctx, g.Tabs[0].ID, "main", g.Tabs[0].ID); err != nil {
		t.Fatalf("rename tab: %v", err)
	}
	if err := m.RenameGroup(ctx, g.ID, "work"); err != nil {
		t.Fatalf("rename group: %v", err)
	}
	second, err := m.NewTab(ctx, g.ID, "")
	if err != nil {
		t.Fatalf("new tab: %v", err)
	}
	if _, err := m.MoveTab(ctx, second, 0); err != nil {
		t.Fatalf("move tab: %v", err)
	}
	other := newHcRealGroup(t, c, m)
	if err := m.MoveGroup(ctx, other.ID, 0); err != nil {
		t.Fatalf("move group: %v", err)
	}
	var shape string
	waitHc(t, "every change shown", func() bool {
		s := hcRealSnapshot(t, m)
		w, _ := hcRealGroup(s, g.ID)
		if len(s.Groups) != 2 || s.Groups[0].ID != other.ID || w.Name != "work" || len(w.Tabs) != 2 || w.Tabs[0].ID != second {
			return false
		}
		main := w.Tabs[1]
		ok := main.Name == "main" && main.Layout != nil && main.Layout.ZoomedPaneID == first && len(main.Panes) == 3
		for _, p := range main.Panes {
			ok = ok && (p.ID != right || p.Name == "logs")
		}
		shape = hcRealShape(s)
		return ok
	})
	if app, _ := hcRealDoc(t, r, hcAppDoc); app != "" {
		t.Errorf("herdr-app's document written: %s", app)
	}
	if own, _ := hcRealDoc(t, r, hcOwnDoc); !strings.Contains(own, `"zoomed":"`+first+`"`) || !strings.Contains(own, `"split":"down"`) {
		t.Errorf("termote-layout %s", own)
	}
	if l := hcRealLabels(t, c, right); l[hcLabelPaneName] != "logs" {
		t.Errorf("labels of the renamed pane %v", l)
	}

	// A new core (the kept terminals come back) and a new backend.
	c.server("restart")
	m2 := c.mux()
	waitHc(t, "the same layout after a restart", func() bool { return hcRealShape(hcRealSnapshot(t, m2)) == shape })
}

// herdr-app's document showing up while Termote keeps its own: the snapshot
// follows herdr-app, pane arrangement stops, and a rename goes to herdr-app's
// document without touching termote-layout.
func TestHcRealOwnLayoutYieldsToApp(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	r := c.rpc()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	g := newHcRealGroup(t, c, m)
	if _, err := m.SplitPane(ctx, g.Tabs[0].Panes[0].ID, SplitRight, ""); err != nil {
		t.Fatal(err)
	}
	waitHc(t, "the split", func() bool {
		g, _ = hcRealGroup(hcRealSnapshot(t, m), g.ID)
		return len(g.Tabs[0].Panes) == 2
	})
	_, ownVersion := hcRealDoc(t, r, hcOwnDoc)
	hcRealAppDoc(t, c, m, g)
	if err := m.ZoomPane(ctx, g.Tabs[0].Panes[0].ID, ZoomOn); err == nil {
		t.Error("zoom taken while herdr-app keeps the layout")
	}
	if err := m.RenameGroup(ctx, g.ID, "from-termote"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if app, _ := hcRealDoc(t, r, hcAppDoc); !strings.Contains(app, `"from-termote"`) {
		t.Errorf("herdr-app's document %s", app)
	}
	if _, v := hcRealDoc(t, r, hcOwnDoc); v != ownVersion {
		t.Errorf("termote-layout written after herdr-app came: version %d, was %d", v, ownVersion)
	}
}

// A fresh core: the first split makes termote-layout, never herdr-app's
// document.
func TestHcRealOwnLayoutFirstWrite(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	r := c.rpc()
	hcRealSnapshot(t, m)
	if own, _ := hcRealDoc(t, r, hcOwnDoc); own != "" {
		t.Fatalf("termote-layout before any change: %s", own)
	}
	g := newHcRealGroup(t, c, m)
	if _, err := m.SplitPane(ctx5s(t), g.Tabs[0].Panes[0].ID, SplitDown, ""); err != nil {
		t.Fatal(err)
	}
	if own, _ := hcRealDoc(t, r, hcOwnDoc); !strings.Contains(own, `"split":"down"`) {
		t.Errorf("termote-layout %s", own)
	}
	if app, _ := hcRealDoc(t, r, hcAppDoc); app != "" {
		t.Errorf("herdr-app's document made: %s", app)
	}
}

// A terminal with only herdr.space (a lone tab): the first split gives it a
// herdr.tab and puts the new pane in the same tab.
func TestHcRealLoneTabSplit(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	r := c.rpc()
	space := "sp0123456789abcdef0123456789abcd0a"
	var a struct {
		Address string `json:"address"`
	}
	r.call("terminal.run", map[string]any{"keep": true, "labels": map[string]string{hcLabelSpace: space}, "cwd": c.dir}, &a)
	waitHc(t, "the lone tab", func() bool { _, ok := hcRealGroup(hcRealSnapshot(t, m), space); return ok })
	added, err := m.SplitPane(ctx5s(t), a.Address, SplitRight, "")
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	waitHc(t, "both panes in one tab", func() bool {
		g, ok := hcRealGroup(hcRealSnapshot(t, m), space)
		return ok && len(g.Tabs) == 1 && len(g.Tabs[0].Panes) == 2
	})
	tab := hcRealLabels(t, c, a.Address)[hcLabelTab]
	if tab == "" || hcRealLabels(t, c, added)[hcLabelTab] != tab {
		t.Errorf("tabs %q and %q", tab, hcRealLabels(t, c, added)[hcLabelTab])
	}
}

// A blocked agent's report (OSC 7501, its msg in base64) shows its kind,
// reason (cleaned) and progress to a full client; a view-only one gets
// only the status.
func TestHcRealAgentFacts(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	g := newHcRealGroup(t, c, m)
	pane := g.Tabs[0].Panes[0].ID
	msg := base64.StdEncoding.EncodeToString([]byte("  Allow bash: rm -rf build?\u202e  "))
	// The report lasts while the program that made it runs; an interactive
	// shell's next prompt clears it.
	report := fmt.Sprintf(`bash -c "printf '\033]7501;state=blocked:app=codex:kind=permission:progress=60:msg=%s\033\\\\'; sleep 60"`, msg)
	if err := m.SendKeys(ctx5s(t), pane, report+"\r"); err != nil {
		t.Fatal(err)
	}
	var agent *AgentInfo
	waitHc(t, "the blocked report", func() bool {
		g, _ := hcRealGroup(hcRealSnapshot(t, m), g.ID)
		agent = g.Tabs[0].Panes[0].Agent
		return agent != nil && agent.Status == "blocked"
	})
	if agent.Kind != "permission" || agent.Message != "Allow bash: rm -rf build?" || agent.Progress == nil || *agent.Progress != 60 {
		t.Errorf("agent %+v", agent)
	}
	view := withoutMeta(hcRealSnapshot(t, m))
	vg, _ := hcRealGroup(view, g.ID)
	if a := vg.Tabs[0].Panes[0].Agent; a == nil || a.Status != "blocked" || a.Message != "" {
		t.Errorf("view-only agent %+v", a)
	}
}

// Terminals without a space: a helper started from a pane shows in a tab
// right after its parent's, another program's under Other terminals; a
// reserved space never joins that group. The helper's tab is named with
// termote.* labels in both layout modes, and closing the parent's group
// ends it too.
func TestHcRealUnlabeledTerminals(t *testing.T) {
	for _, app := range []bool{false, true} {
		t.Run(fmt.Sprintf("app=%v", app), func(t *testing.T) { hcRealUnlabeled(t, app) })
	}
}

func hcRealUnlabeled(t *testing.T, app bool) {
	c := newHcRealCore(t)
	m := c.mux()
	r := c.rpc()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	g := newHcRealGroup(t, c, m)
	if app {
		hcRealAppDoc(t, c, m, g)
	}
	parent := g.Tabs[0].Panes[0].ID
	// hc names the parent from the pane's HC_TERMINAL_ID.
	if err := m.SendKeys(ctx, parent, c.bin+" run --bg -- sleep 300\r"); err != nil {
		t.Fatal(err)
	}
	var outside struct {
		Address string `json:"address"`
	}
	r.call("terminal.run", map[string]any{"keep": true, "labels": map[string]string{}, "cwd": c.dir}, &outside)
	var reserved struct {
		Address string `json:"address"`
	}
	r.call("terminal.run", map[string]any{"keep": true, "labels": map[string]string{hcLabelSpace: hcOtherGroup, hcLabelTab: "tb1"}, "cwd": c.dir}, &reserved)

	var helperTab string
	waitHc(t, "the helper's tab and Other terminals", func() bool {
		s := hcRealSnapshot(t, m)
		w, _ := hcRealGroup(s, g.ID)
		o, ok := hcRealGroup(s, hcOtherGroup)
		if len(w.Tabs) != 2 || !w.Tabs[1].Unlabeled || !ok || !o.Other || len(o.Tabs) != 1 || o.Tabs[0].ID != hcAloneTabOf(outside.Address) {
			return false
		}
		helperTab = w.Tabs[1].ID
		return true
	})
	helper, _ := hcAloneTabPane(helperTab)
	if err := m.RenameTab(ctx, helperTab, "watcher", ""); err != nil {
		t.Fatalf("rename the helper's tab: %v", err)
	}
	l := hcRealLabels(t, c, helper)
	if l[hcLabelTabName] != "watcher" || l[hcLabelSpace] != "" || l[hcLabelTab] != "" {
		t.Errorf("helper labels %v", l)
	}
	if _, err := m.SplitPane(ctx, helper, SplitRight, ""); err == nil {
		t.Error("a helper split")
	}
	if err := m.CloseGroup(ctx, g.ID); err != nil {
		t.Fatalf("close the parent's group: %v", err)
	}
	waitHc(t, "the group and its helper gone", func() bool {
		s := hcRealSnapshot(t, m)
		_, ok := hcRealGroup(s, g.ID)
		for _, gr := range s.Groups {
			for _, tb := range gr.Tabs {
				if tb.ID == helperTab {
					return false
				}
			}
		}
		return !ok
	})
	if err := m.CloseTab(ctx, hcAloneTabOf(outside.Address), ""); err != nil {
		t.Fatalf("close another program's tab: %v", err)
	}
	waitHc(t, "Other terminals empty", func() bool { _, ok := hcRealGroup(hcRealSnapshot(t, m), hcOtherGroup); return !ok })
}

// restore_screen on a real core: turned on through the backend, the core's
// own CLI still reads the config, then turned off.
func TestHcRealRestoreScreen(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	hcRealSnapshot(t, m)
	ctx := ctx5s(t)
	got := m.restoreScreen(ctx)
	conn, err := m.conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if compareVersions(conn.hello.Version, hcRestoreScreenMin) < 0 {
		if got.Supported {
			t.Fatalf("offered on hc %s", conn.hello.Version)
		}
		t.Skipf("hc %s does not read restore_screen", conn.hello.Version)
	}
	if !got.Supported || got.On {
		t.Fatalf("read %+v", got)
	}
	path := hcConfigPath(c.env)
	if wrote, err := m.setRestoreScreen(ctx, true); !wrote || err != nil {
		t.Fatalf("on: %v %v", wrote, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "restore_screen = true\n" {
		t.Errorf("config %q", b)
	}
	c.hc("ls") // the CLI reads the same config.toml
	c.server("restart")
	m2 := c.mux()
	hcRealSnapshot(t, m2)
	if got := m2.restoreScreen(ctx5s(t)); !got.On {
		t.Errorf("after a restart %+v", got)
	}
	if _, err := m2.setRestoreScreen(ctx5s(t), false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "restore_screen = false\n" {
		t.Errorf("config %q", b)
	}
	if fi, _ := os.Stat(filepath.Dir(path)); fi.Mode().Perm() != 0o700 {
		t.Errorf("folder mode %v", fi.Mode())
	}
}
