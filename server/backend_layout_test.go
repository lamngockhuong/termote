package main

import (
	"fmt"
	"strings"
	"testing"
)

// shape writes a split tree: "0", "(0|1)" side by side, "(0/1)" above, with
// the first's share in percent.
func shape(n *layoutNode) string {
	if n == nil {
		return "-"
	}
	if n.Split == "" {
		return fmt.Sprint(n.Pane)
	}
	sep := "|"
	if n.Split == SplitDown {
		sep = "/"
	}
	return fmt.Sprintf("(%s%s%d%s%s)", shape(n.A), sep, int(n.Ratio*100+0.5), sep, shape(n.B))
}

func TestCutTmuxLayout(t *testing.T) {
	for layout, want := range map[string]string{
		"b25d,80x24,0,0,7":                           "0",
		"b25d,201x50,0,0{60x50,0,0,1,140x50,61,0,2}": "(0|30|1)",
		"b25d,201x50,0,0{100x50,0,0,1,100x50,101,0[100x25,101,0,2,100x24,101,26,3]}": "(0|50|(1/51/2))",
		"b25d,200x50,0,0[200x10,0,0,1,200x10,0,11,2,200x28,0,22,3]":                  "(0/20/(1/26/2))",
	} {
		rects := parseTmuxLayout(layout)
		if got := shape(cutLayout(len(rects), rects)); got != want {
			t.Errorf("%s: %s, want %s", layout, got, want)
		}
	}
	for _, bad := range []string{"", "x", "b25d,80x24", "b25d,80x24,0,0{", "b25d,80x24,0,0{1x1,0,0,1", "b25d,80x24,0,0" + strings.Repeat("{80x24,0,0", 99)} {
		if r := parseTmuxLayout(bad); r != nil {
			t.Errorf("%q: %v", bad, r)
		}
	}
	// A pinwheel, which no line cuts, and panes without rects.
	pin := []PaneLayout{{X: 0, Y: 0, Cols: 20, Rows: 10}, {X: 20, Y: 0, Cols: 10, Rows: 20}, {X: 10, Y: 20, Cols: 20, Rows: 10}, {X: 0, Y: 10, Cols: 10, Rows: 20}, {X: 10, Y: 10, Cols: 10, Rows: 10}}
	if got := shape(cutLayout(5, pin)); got != "(0|20|(1|25|(2|33|(3|50|4))))" {
		t.Errorf("pinwheel: %s", got)
	}
	if got := shape(cutLayout(3, nil)); got != "(0|33|(1|50|2))" {
		t.Errorf("no rects: %s", got)
	}
}

func TestRecreateName(t *testing.T) {
	for in, want := range map[string]string{"api": "api", "--x": "x", "a;": "a", "a\nb\x1b": "ab", " #{pid} ": "#{pid}", ";": "", strings.Repeat("é", 40): strings.Repeat("é", 32)} {
		got := recreateName(in)
		if got != want || got != "" && !validateTmuxTarget(got) {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// Ids of two backends never read as the same backend's, and a key of another
// one is not taken for a pane that is gone.
func TestKeyBackend(t *testing.T) {
	gid := zellijGroupID("w1")
	for key, want := range map[string]string{
		"%7": "tmux", "$3:1": "tmux", "@4": "tmux", "2": "tmux",
		"w1:p3": "herdr", "w1a:t2": "herdr",
		zellijPaneID("w1", 3): "zellij", zellijTabID("w1", 2): "zellij", gid + "/terminal_3": "zellij",
		"t7": "hc", newHcID("tb"): "hc", "tb3": "hc",
		"": "", "pwa": "", "cli": "", "p1": "", "machine": "",
	} {
		if got := keyBackend(key); got != want {
			t.Errorf("%q: %q, want %q", key, got, want)
		}
		if got := keptElsewhere(&fakeMux{name: "hc"}, key); got != (want != "" && want != "hc") {
			t.Errorf("%q kept elsewhere: %v", key, got)
		}
	}
}
