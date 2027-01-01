package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
)

// What `termote backend switch` reads of the backend Termote leaves: its
// workspaces, tabs and panes with their names, folders and splits
// (backend_recreate.go makes them in the other one). Nothing here changes the
// backend, and no command line or output is read.

// layoutNode is a pane (Pane, its place in the tab's panes) or a split of two
// nodes: right puts A left of B, down A above B, and Ratio is A's share.
type layoutNode struct {
	Pane  int         `json:"pane"`
	Split SplitDir    `json:"split,omitempty"`
	Ratio float64     `json:"ratio,omitempty"`
	A     *layoutNode `json:"a,omitempty"`
	B     *layoutNode `json:"b,omitempty"`
}

// layoutPaneInfo is one pane. Agent, Status and Program tell the user what
// goes on running; they are never stored.
type layoutPaneInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Folder string `json:"folder,omitempty"`
	// Problem is why no shell could start in Folder (resolveGroupCwd's
	// codes); "" when one can, or when the folder is not known.
	Problem string `json:"problem,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Status  string `json:"status,omitempty"`
	Program string `json:"program,omitempty"`
	// Move is the agent as a switch that takes it along needs it, only when
	// asked for (backendLayout.AgentsRead).
	Move *layoutAgent `json:"move,omitempty"`
	// agentPane is the id the agent is read by, when that is not ID: psmux's
	// agents are read by their tab, whose active pane they run in.
	agentPane string
}

// readAs is the id the backend and the snapshot know p's agent by.
func (p layoutPaneInfo) readAs() string { return cmp.Or(p.agentPane, p.ID) }

type layoutTab struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	// Name is "" when nobody named the tab.
	Name  string           `json:"name,omitempty"`
	Panes []layoutPaneInfo `json:"panes"`
	Root  *layoutNode      `json:"root,omitempty"`
}

type layoutGroup struct {
	ID   string      `json:"id"`
	Name string      `json:"name"`
	Tabs []layoutTab `json:"tabs"`
}

// backendLayout is GET backendLayoutRoute.
type backendLayout struct {
	Backend string `json:"backend"`
	// CanSplit: a pane can be split here (Caps.PaneLayout).
	CanSplit bool `json:"canSplit"`
	// Epoch names this run of the backend's server when its ids start again
	// with it (tmux); "" when not known.
	Epoch string `json:"epoch,omitempty"`
	// Left are the tabs that belong to no workspace (herdr-core's terminals
	// of other programs): they are not recreated.
	Left int `json:"left,omitempty"`
	// AgentsRead: each pane's agent is told in Move (?agents=1). An older
	// server never says so.
	AgentsRead bool          `json:"agentsRead,omitempty"`
	Groups     []layoutGroup `json:"groups"`
}

// readBackendLayout reads m's workspaces as they are now. deny are the folders
// no shell starts in (registerGroupRoutes).
func readBackendLayout(ctx context.Context, m Mux, deny []string) (backendLayout, error) {
	l, _, err := readBackendSnapshot(ctx, m, deny)
	return l, err
}

// readBackendSnapshot is readBackendLayout with the snapshot it read.
func readBackendSnapshot(ctx context.Context, m Mux, deny []string) (backendLayout, Snapshot, error) {
	l := backendLayout{Backend: m.Name(), CanSplit: m.Caps().PaneLayout, Groups: []layoutGroup{}}
	snap, err := peekSnapshot(ctx, m)
	if err != nil {
		// A tmux without a session runs no server: it has no workspace.
		if l.Backend == "tmux" && (tmuxNoServer(err) || isPsmux(m) && errors.Is(err, errNoWindows) && psmuxPorts.noSession()) {
			return l, snap, nil
		}
		return l, snap, err
	}
	var rects map[string][]PaneLayout
	switch b := m.(type) {
	case tmuxMux:
		rects, l.Epoch = tmuxLayouts(ctx)
	case *zellijMux:
		rects = b.layouts(ctx, snap)
	}
	for _, g := range snap.Groups {
		if g.Other {
			l.Left += len(g.Tabs)
			continue
		}
		lg := layoutGroup{ID: g.ID, Name: g.Name, Tabs: []layoutTab{}}
		for _, t := range g.Tabs {
			if t.Unlabeled {
				l.Left++
				continue
			}
			lt := layoutTab{ID: t.ID, Key: t.Key, Panes: layoutPanes(ctx, m, t, deny)}
			if !t.AutoNamed {
				lt.Name = t.Name
			}
			if len(lt.Panes) == 0 {
				continue
			}
			lt.Root = cutLayout(tabRects(lt, t, rects[t.ID]))
			lg.Tabs = append(lg.Tabs, lt)
		}
		if len(lg.Tabs) > 0 {
			l.Groups = append(l.Groups, lg)
		}
	}
	return l, snap, nil
}

// layoutPanes are t's panes, in order.
func layoutPanes(ctx context.Context, m Mux, t Tab, deny []string) []layoutPaneInfo {
	var out []layoutPaneInfo
	// psmux: the snapshot carries a tab's active pane only, and the process
	// of each one.
	if isPsmux(m) && len(t.Processes) > 0 {
		for i, p := range t.Processes {
			out = append(out, layoutPaneInfo{ID: t.ID + "." + strconv.Itoa(i), Folder: p.Cwd, Program: runningProgram(p.Name)})
		}
		for _, p := range t.Panes {
			if p.Agent == nil {
				continue
			}
			at := 0
			if p.Process != nil {
				at = max(slices.Index(t.Processes, *p.Process), 0)
			}
			out[at].Agent, out[at].Status, out[at].Program = p.Agent.Name, p.Agent.Status, ""
			out[at].agentPane = p.ID
		}
	} else {
		pd, _ := m.(PaneDirer)
		for _, p := range t.Panes {
			i := layoutPaneInfo{ID: p.ID, Name: p.Name}
			if p.Process != nil {
				i.Folder, i.Program = p.Process.Cwd, runningProgram(p.Process.Name)
			}
			// Zellij's comes with this snapshot; the others keep theirs a
			// while.
			if _, now := m.(*zellijMux); pd != nil && (!now || i.Folder == "") {
				if dir, _, err := pd.PaneDir(ctx, p.ID); err == nil && dir != "" {
					i.Folder = dir
				}
			}
			if p.Agent != nil {
				i.Agent, i.Status, i.Program = p.Agent.Name, p.Agent.Status, ""
			}
			out = append(out, i)
		}
	}
	for i := range out {
		if out[i].Folder == "" {
			continue
		}
		_, err := resolveGroupCwd(ctx, out[i].Folder, deny)
		var ce *codedError
		if errors.As(err, &ce) {
			out[i].Problem = ce.code
		} else if err != nil {
			out[i].Problem = errCwdNotAllowed.code
		}
	}
	return out
}

// runningProgram is name when it is a program worth telling the user of, "" for
// a shell.
func runningProgram(name string) string {
	n := strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(name), ".exe"), "-")
	switch n {
	case "powershell", "cmd", "nu", "csh", "tcsh", "elvish", "xonsh", "login", "tmux", "conhost":
		return ""
	}
	if resumeShellKind(name) != "" {
		return ""
	}
	return name
}

// tabRects are where lt's panes sit, in their order; nil when that is not
// known for every one. read are the rects the backend told apart from the
// snapshot, else t's own layout is used.
func tabRects(lt layoutTab, t Tab, read []PaneLayout) (int, []PaneLayout) {
	n := len(lt.Panes)
	if read == nil && t.Layout != nil {
		read = t.Layout.Panes
	}
	if len(read) != n {
		return n, nil
	}
	out := make([]PaneLayout, n)
	for i, p := range lt.Panes {
		at := slices.IndexFunc(read, func(r PaneLayout) bool { return r.ID == p.ID })
		if at < 0 {
			return n, nil
		}
		out[i] = read[at]
	}
	return n, out
}

// cutLayout is the split tree of n panes whose rects are given: a set of
// panes is cut where a line crosses none of them, side by side first. Panes no
// such line parts (floating ones), or without rects, sit side by side in even
// shares.
func cutLayout(n int, rects []PaneLayout) *layoutNode {
	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	if n == 0 {
		return nil
	}
	return cutPanes(all, rects)
}

func cutPanes(set []int, rects []PaneLayout) *layoutNode {
	if len(set) == 1 {
		return &layoutNode{Pane: set[0]}
	}
	span := func(i int, dir SplitDir) (from, to int) {
		r := rects[i]
		if dir == SplitRight {
			return r.X, r.X + r.Cols
		}
		return r.Y, r.Y + r.Rows
	}
	if rects != nil {
		for _, dir := range []SplitDir{SplitRight, SplitDown} {
			sorted := slices.Clone(set)
			slices.SortStableFunc(sorted, func(a, b int) int {
				x, _ := span(a, dir)
				y, _ := span(b, dir)
				return x - y
			})
			start, end := span(sorted[0], dir)
			for i := 1; i < len(sorted); i++ {
				from, _ := span(sorted[i], dir)
				if from > start && from >= end {
					last := end
					for _, p := range sorted[i:] {
						_, to := span(p, dir)
						last = max(last, to)
					}
					ratio := float64(end-start) / float64(max(end-start+last-from, 1))
					return &layoutNode{Split: dir, Ratio: ratio, A: cutPanes(sorted[:i], rects), B: cutPanes(sorted[i:], rects)}
				}
				_, to := span(sorted[i], dir)
				end = max(end, to)
			}
		}
	}
	return &layoutNode{Split: SplitRight, Ratio: 1 / float64(len(set)), A: cutPanes(set[:1], nil), B: cutPanes(set[1:], nil)}
}

// tmuxLayouts are the rects of every window's panes by tab id, and the run of
// the tmux server. A zoomed window tells its split, not the zoom.
func tmuxLayouts(ctx context.Context) (map[string][]PaneLayout, string) {
	format := "#{session_id}|#{window_index}|#{pane_index}|#{pane_id}|#{window_layout}|#{session_name}"
	if tmuxIsPsmux {
		format = "#{session_id}|#{window_index}|#{pane_index}|#{pane_left},#{pane_top},#{pane_width},#{pane_height}||#{session_name}"
	}
	out, err := tmuxCmd(ctx, "list-panes", "-a", "-F", format).Output()
	if err != nil {
		log.Printf("tmux list-panes for the layout: %v", err)
		return nil, ""
	}
	rects := map[string][]PaneLayout{}
	for line := range strings.SplitSeq(string(out), "\n") {
		f := strings.SplitN(strings.TrimRight(line, "\r"), "|", 6)
		if len(f) != 6 || !tmuxSessionIDRe.MatchString(f[0]) || !tmuxIndexRe.MatchString(f[1]) {
			continue
		}
		tab := formatTmuxID(f[0], f[5] == tmuxSession, f[1])
		if tmuxIsPsmux {
			// In the order the panes are listed, as the snapshot's processes.
			if r, ok := parseRect(f[3]); ok {
				r.ID = tab + "." + strconv.Itoa(len(rects[tab]))
				rects[tab] = append(rects[tab], r)
			}
			continue
		}
		if rects[tab] == nil {
			rects[tab] = parseTmuxLayout(f[4])
		}
	}
	if tmuxIsPsmux {
		return rects, ""
	}
	epoch, err := tmuxCmd(ctx, "display-message", "-p", "#{pid}:#{start_time}").Output()
	if err != nil {
		return rects, ""
	}
	return rects, strings.TrimSpace(string(epoch))
}

// parseRect reads "left,top,width,height".
func parseRect(s string) (PaneLayout, bool) {
	f := strings.Split(s, ",")
	var n [4]int
	if len(f) != 4 {
		return PaneLayout{}, false
	}
	for i := range f {
		v, err := strconv.Atoi(f[i])
		if err != nil || v < 0 {
			return PaneLayout{}, false
		}
		n[i] = v
	}
	return PaneLayout{X: n[0], Y: n[1], Cols: n[2], Rows: n[3]}, n[2] > 0 && n[3] > 0
}

// parseTmuxLayout reads the panes of a #{window_layout}:
// "<checksum>,<cell>", a cell being "<w>x<h>,<x>,<y>" and then ",<pane>" or
// its cells in {} or []. nil for one it cannot read.
func parseTmuxLayout(s string) []PaneLayout {
	_, s, ok := strings.Cut(s, ",")
	if !ok {
		return nil
	}
	var out []PaneLayout
	number := func() (int, bool) {
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		n, err := strconv.Atoi(s[:i])
		s = s[i:]
		return n, err == nil
	}
	eat := func(c byte) bool {
		if s == "" || s[0] != c {
			return false
		}
		s = s[1:]
		return true
	}
	var cell func(depth int) bool
	cell = func(depth int) bool {
		var n [4]int
		for i, sep := range []byte{'x', ',', ',', 0} {
			v, ok := number()
			if !ok || sep != 0 && !eat(sep) {
				return false
			}
			n[i] = v
		}
		if eat(',') {
			id, ok := number()
			out = append(out, PaneLayout{ID: "%" + strconv.Itoa(id), X: n[2], Y: n[3], Cols: n[0], Rows: n[1]})
			return ok
		}
		end := byte('}')
		if !eat('{') {
			if end = ']'; !eat('[') {
				return false
			}
		}
		if depth > 64 {
			return false
		}
		for {
			if !cell(depth + 1) {
				return false
			}
			if eat(end) {
				return true
			}
			if !eat(',') {
				return false
			}
		}
	}
	if !cell(0) {
		return nil
	}
	return out
}

// layouts are the rects of every tab's panes of snap, by tab id.
func (m *zellijMux) layouts(ctx context.Context, snap Snapshot) map[string][]PaneLayout {
	rects := map[string][]PaneLayout{}
	for _, g := range snap.Groups {
		session, ok := parseZellijGroupID(g.ID)
		if !ok {
			continue
		}
		panes, err := zellijPanes(ctx, session)
		if err != nil {
			log.Printf("zellij list-panes for the layout: %v", err)
			continue
		}
		for _, p := range panes {
			// A floating or full-screen pane covers the others: no split
			// tells where it is.
			if p.IsPlugin || p.IsFloating || p.IsFullscreen {
				continue
			}
			tab := zellijTabID(session, p.TabID)
			rects[tab] = append(rects[tab], PaneLayout{ID: zellijPaneID(session, p.ID), X: p.X, Y: p.Y, Cols: p.Columns, Rows: p.Rows})
		}
	}
	return rects
}
