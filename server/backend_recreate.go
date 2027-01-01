package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// Making the workspaces of another backend in this one, one piece a request,
// for `termote backend switch` (cli_backend_switch.go): it keeps what was made
// after each, so a run cut short goes on without making anything twice.

// backendLayoutRoute reads the workspaces (GET, backendLayout) and makes a
// piece of one (POST, recreateRequest).
const backendLayoutRoute = "/api/mux/backend/layout"

// backendLayoutWait bounds one reading: it asks for every pane's folder.
const backendLayoutWait = 20 * time.Second

// recreateRequest makes a workspace (op "group": Name, Folder), a tab (op
// "tab": Group, Name, Folder) or a pane beside Pane (op "pane": Dir, Ratio,
// Pane's share, Folder), or names a tab and a pane (op "name": Tab with Name,
// Pane with PaneName; empty ones stay as they are).
type recreateRequest struct {
	// Backend must be this server's: ids of another are never used here.
	Backend  string   `json:"backend"`
	Op       string   `json:"op"`
	Group    string   `json:"group,omitempty"`
	Tab      string   `json:"tab,omitempty"`
	Pane     string   `json:"pane,omitempty"`
	Name     string   `json:"name,omitempty"`
	PaneName string   `json:"paneName,omitempty"`
	Folder   string   `json:"folder,omitempty"`
	Dir      SplitDir `json:"dir,omitempty"`
	Ratio    float64  `json:"ratio,omitempty"`
}

// recreateResult names what was made.
type recreateResult struct {
	Group string `json:"group,omitempty"`
	Tab   string `json:"tab,omitempty"`
	Pane  string `json:"pane,omitempty"`
	// Name is the name a new workspace got.
	Name string `json:"name,omitempty"`
	// Unnamed: a name could not be given.
	Unnamed bool `json:"unnamed,omitempty"`
}

var errBackendChanged = &codedError{"backend_changed", "Termote runs another backend now", http.StatusConflict}

// splitSizer is a backend that can give the two panes of a split just made
// their shares: a (left or above) gets ratio of them.
type splitSizer interface {
	sizeSplit(ctx context.Context, a, b string, dir SplitDir, ratio float64) error
}

// registerBackendLayoutRoute serves backendLayoutRoute to the CLI of the
// server's own OS user only: elsewhere the route does not exist.
func registerBackendLayoutRoute(mux *http.ServeMux, m Mux, deny []string, agent *agentAPI) {
	mux.HandleFunc(backendLayoutRoute, func(w http.ResponseWriter, r *http.Request) {
		if !isLocalSocket(r.Context()) {
			jsonError(w, "not found", http.StatusNotFound)
			return
		}
		if r.Method == http.MethodGet {
			agents := agent != nil && r.URL.Query().Get("agents") == "1"
			wait := backendLayoutWait
			if agents {
				wait += switchAgentsWait
			}
			ctx, cancel := context.WithTimeout(r.Context(), wait)
			defer cancel()
			l, snap, err := readBackendSnapshot(ctx, m, deny)
			if err != nil {
				muxError(w, m, "read the layout", err)
				return
			}
			if agents {
				agent.addAgents(ctx, &l, snap)
			}
			jsonOK(w, l)
			return
		}
		if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
			return
		}
		var body recreateRequest
		if !decodeJSON(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*muxTimeout)
		defer cancel()
		res, err := recreate(ctx, m, deny, body)
		if err != nil {
			muxError(w, m, "recreate a "+body.Op, err)
			return
		}
		if body.Op == "group" {
			auditf("backend_recreate", "backend", m.Name(), "group", res.Group, "peer_pid", localPeerPID(r.Context()))
		}
		jsonOK(w, res)
	})
}

func recreate(ctx context.Context, m Mux, deny []string, q recreateRequest) (recreateResult, error) {
	if q.Backend != m.Name() {
		return recreateResult{}, errBackendChanged
	}
	// The backends a user moves to; the one left is never changed.
	tabs, ok := m.(taskMux)
	if !ok || q.Backend != "hc" && q.Backend != "herdr" {
		return recreateResult{}, errUnsupported
	}
	switch q.Op {
	case "group", "tab", "pane":
	case "name":
		return recreateResult{Unnamed: !nameRecreated(ctx, m, q)}, nil
	default:
		return recreateResult{}, inputError("unknown op")
	}
	cwd, err := resolveGroupCwd(ctx, q.Folder, deny)
	if err != nil {
		return recreateResult{}, err
	}
	switch q.Op {
	case "group":
		name := recreateName(q.Name)
		if name == "" {
			name = recreateName(filepath.Base(cwd))
		}
		if name == "" {
			name = "workspace"
		}
		id, err := m.NewGroup(ctx, name, cwd)
		if err != nil {
			return recreateResult{}, err
		}
		res := recreateResult{Group: id, Name: name}
		// It exists now whatever follows: the next reading tells its tab.
		if snap, err := peekSnapshot(ctx, m); err == nil {
			for _, g := range snap.Groups {
				if g.ID == id && len(g.Tabs) > 0 && len(g.Tabs[0].Panes) > 0 {
					res.Name, res.Tab, res.Pane = g.Name, g.Tabs[0].ID, g.Tabs[0].Panes[0].ID
				}
			}
		}
		return res, nil
	case "tab":
		t, err := tabs.NewTaskTab(ctx, q.Group, recreateName(q.Name), cwd)
		return recreateResult{Tab: t.TabID, Pane: t.PaneID}, err
	}
	dir, err := parseSplitDir(string(q.Dir))
	if err != nil {
		return recreateResult{}, err
	}
	id, err := m.SplitPane(ctx, q.Pane, dir, cwd)
	if id == "" {
		return recreateResult{}, err
	}
	// A pane that runs is there, even when its place could not be written.
	if err != nil {
		log.Printf("%s: placing a recreated pane: %v", m.Name(), err)
	} else if s, ok := m.(splitSizer); ok && q.Ratio > 0 && q.Ratio < 1 {
		if err := s.sizeSplit(ctx, q.Pane, id, dir, q.Ratio); err != nil {
			log.Printf("%s: sizing a recreated pane: %v", m.Name(), err)
		}
	}
	return recreateResult{Pane: id}, nil
}

// nameRecreated gives the tab and the pane of q their names, and reports
// whether each one asked for was given.
func nameRecreated(ctx context.Context, m Mux, q recreateRequest) bool {
	ok := true
	if name := recreateName(q.Name); name != "" && q.Tab != "" {
		if err := m.RenameTab(ctx, q.Tab, name, ""); err != nil {
			log.Printf("%s: naming a recreated tab: %v", m.Name(), err)
			ok = false
		}
	}
	if name := recreateName(q.PaneName); name != "" && q.Pane != "" {
		err := errUnsupported
		if m.Caps().RenamePane && validPaneName(name) {
			err = m.RenamePane(ctx, q.Pane, name)
		}
		if err != nil && !errors.Is(err, errUnsupported) {
			log.Printf("%s: naming a recreated pane: %v", m.Name(), err)
		}
		ok = ok && err == nil
	}
	return ok
}

// recreateName is name as every backend takes one (validateTmuxTarget): cut
// to 64 bytes, without control and format characters, nor the ';' that ends a
// tmux command; "" when nothing is left.
func recreateName(name string) string {
	return strings.TrimRight(strings.TrimLeft(strings.TrimSpace(capBytes(stripUnsafeRunes(name), 64)), "-"), "; ")
}

// sizeSplit sets the share in Termote's own layout; herdr-app arranges its
// panes itself.
func (m *hcMux) sizeSplit(ctx context.Context, a, b string, dir SplitDir, ratio float64) error {
	if !m.state.ownLayout() {
		return nil
	}
	return m.editOwnTab(ctx, a, func(t *hcLayoutTab) error {
		var set func(n *hcLayoutNode) bool
		set = func(n *hcLayoutNode) bool {
			if n == nil || n.leaf() {
				return false
			}
			if n.Split == string(dir) && n.A.leaf() && n.B.leaf() && n.A.Pane == a && n.B.Pane == b {
				n.Ratio = hcClampRatio(ratio)
				return true
			}
			return set(n.A) || set(n.B)
		}
		if !set(t.Root) {
			return errHcDocSame
		}
		return nil
	})
}

// sizeSplit moves the edge between the two from the middle, where
// pane.split puts it, by growing one of them: pane.resize takes a share of the
// split.
func (m *herdrMux) sizeSplit(ctx context.Context, a, b string, dir SplitDir, ratio float64) error {
	pane, way, share := a, ResizeRight, ratio-0.5
	if dir == SplitDown {
		way = ResizeDown
	}
	if share < 0 {
		pane, way, share = b, ResizeLeft, -share
		if dir == SplitDown {
			way = ResizeUp
		}
	}
	if share < 0.02 {
		return nil
	}
	err := m.rpc.call(ctx, "pane.resize", map[string]any{"pane_id": pane, "direction": string(way), "amount": min(share, 0.4)}, nil)
	m.invalidate()
	return herdrLayoutError(err)
}
