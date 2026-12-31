package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// apiVersion is bumped on every breaking change to /api/mux/*. The PWA compares
// it with its own build and reloads when they differ.
const apiVersion = 3

// serverInstall is how this server was installed (installKind), reported by
// health so the PWA can name the update command; serve sets it at start.
var serverInstall = "unknown"

// serverUpdateSteps is the command that updates this install in place, run
// by the termote update task (updateSteps); nil when it cannot.
var serverUpdateSteps [][]string

// muxTimeout bounds every backend call made on behalf of one HTTP request.
const muxTimeout = 5 * time.Second

// maxJSONBody caps request bodies on /api/mux/* to prevent memory exhaustion.
const maxJSONBody = 8 * 1024

// maxKeysLen caps a single send-keys payload.
const maxKeysLen = 4096

// maxScrollLines caps a single scroll request, in either direction.
const maxScrollLines = 10000

// Mux is a terminal multiplexer backend (tmux/psmux, herdr) exposed through
// the three-level model group → tab → pane.
type Mux interface {
	Name() string
	Caps() Caps
	Snapshot(ctx context.Context) (Snapshot, error)
	SelectTab(ctx context.Context, tabID string) error
	NewTab(ctx context.Context, groupID, name string) (tabID string, err error)
	// CloseTab and RenameTab act on tabID only while key (Tab.Key) still
	// names the tab there, else errTabChanged; an empty key skips the check.
	CloseTab(ctx context.Context, tabID, key string) error
	RenameTab(ctx context.Context, tabID, name, key string) error
	// MoveTab moves tabID to position index (0-based) among its group's tabs
	// and returns its id afterwards: a tmux id is a window index, which a
	// move changes.
	MoveTab(ctx context.Context, tabID string, index int) (newID string, err error)
	// MoveGroup moves groupID to position index (0-based) among the groups
	// that can move (a linked worktree cannot, it moves with its
	// repository's group).
	MoveGroup(ctx context.Context, groupID string, index int) error
	// NewGroup opens a group (a tmux session, a Herdr workspace) named name,
	// starting in cwd (absolute, already checked), and returns its id.
	NewGroup(ctx context.Context, name, cwd string) (groupID string, err error)
	// CloseGroup closes a group, ending everything running in it.
	CloseGroup(ctx context.Context, groupID string) error
	RenameGroup(ctx context.Context, groupID, name string) error
	// ClosePane closes one pane of a split tab, ending what runs in it.
	ClosePane(ctx context.Context, paneID string) error
	// RenamePane names paneID (validPaneName); "" clears its name.
	RenamePane(ctx context.Context, paneID, name string) error
	// SplitPane opens a pane beside (right) or under (down) paneID, in cwd
	// (absolute, already checked; empty: paneID's own), without moving the
	// focus, and returns its id.
	SplitPane(ctx context.Context, paneID string, dir SplitDir, cwd string) (newPaneID string, err error)
	// ZoomPane makes paneID fill its tab, or not.
	ZoomPane(ctx context.Context, paneID string, mode ZoomMode) error
	// SwapPane swaps paneID with the pane before or after it in its tab's
	// pane order.
	SwapPane(ctx context.Context, paneID string, dir SwapDir) error
	// ResizePane moves paneID's edge amount cells (1..maxResizeAmount) dir.
	ResizePane(ctx context.Context, paneID string, dir ResizeDir, amount int) error
	SendKeys(ctx context.Context, paneID, keys string) error
	// Scroll moves paneID's view lines rows back into its history (negative:
	// toward the live screen), clamped to what the pane holds.
	Scroll(ctx context.Context, paneID string, lines int) error
	// ReadText writes paneID's plain text to w: up to lines rows of history
	// and the screen, wrapped rows joined, no escape sequences. more: the
	// pane holds history past what was read.
	ReadText(ctx context.Context, paneID string, lines int, w io.Writer) (more bool, err error)
	// Attach opens a terminal on paneID. ctx bounds only the setup; the
	// stream lives until it is closed.
	Attach(ctx context.Context, paneID string, size Size) (TermStream, error)
	Health(ctx context.Context) error
}

// Caps describes behaviour that differs between backends.
type Caps struct {
	// ClientSideSelect: switching tab only changes which pane the client
	// streams; the backend is not told (herdr).
	ClientSideSelect bool `json:"clientSideSelect"`
	// CopyMode: the backend has tmux copy mode.
	CopyMode bool `json:"copyMode"`
	// Scroll: the stream only carries screen renders, so history is scrolled
	// by the backend through /api/mux/panes/{id}/scroll (herdr).
	Scroll bool `json:"scroll"`
	// AltScroll: the stream carries the program's own bytes, so a program
	// on the alternate screen that asked for mouse reports keeps its history
	// itself; the client sends its scrolls to /api/mux/panes/{id}/scroll,
	// which types them as wheel reports (herdr-core).
	AltScroll bool `json:"altScroll"`
	// PaneText: a pane's history and screen can be read as plain text
	// (/api/mux/panes/{id}/text).
	PaneText bool `json:"paneText"`
	// DriveSize: the client can take over the pane size while it shows the
	// pane (the stream's drive message, herdr's control mode).
	DriveSize bool `json:"driveSize"`
	// AgentChat: the backend can tell which agent session a pane runs, so
	// the agent routes (/api/mux/panes/{id}/agent/*) work.
	AgentChat bool `json:"agentChat"`
	// Files: the backend reports a pane's working directory, so the files
	// routes (/api/mux/panes/{id}/files/*) work.
	Files bool `json:"files"`
	// Uploads: the server has a usable upload dir (/api/mux/uploads). Set
	// by the snapshot route, not by the backend.
	Uploads bool `json:"uploads"`
	// WSLMounts and WSLShare: how a path Windows names reaches this server
	// under WSL ("/mnt/", `\\wsl.localhost\Ubuntu`), so the desktop app types
	// the path of a file dropped on it as the pane sees it. Empty elsewhere,
	// to a view-only client and over the machine bridge. Set by the snapshot
	// route.
	WSLMounts string `json:"wslMounts,omitempty"`
	WSLShare  string `json:"wslShare,omitempty"`
	// Trash: the server has a usable trash (files/delete, files/restore).
	// Set by the snapshot route, not by the backend.
	Trash bool `json:"trash"`
	// Places: Files offers folders besides the pane's (files/places), to
	// a full client only.
	Places bool `json:"places"`
	// Auth: sign-in is on, so the PWA offers Log out. Set by the snapshot
	// route, from the request basicAuth let through.
	Auth bool `json:"auth"`
	// AgentStart: an agent can be started in a pane that shows only its
	// shell (/api/mux/panes/{id}/agent/start): Herdr 0.8.2 or later.
	AgentStart bool `json:"agentStart"`
	// AgentStartCodex: Codex can be started too (AgentStart, and Codex has
	// a Chat view on this OS, codexProcSupported).
	AgentStartCodex bool `json:"agentStartCodex"`
	// AgentStartModes: a start and a resume take a permission mode and the
	// desktop app's extra flags (agent_start_mode.go): AgentStart, through
	// Termote's own shell starter. Set by the snapshot route; an older
	// server, or machine, ignores a mode and lacks it.
	AgentStartModes bool `json:"agentStartModes"`
	// AgentStartLoosen: this client may pick a mode that loosens the
	// agent's permissions (canGrant); without it the server refuses one
	// (mode_refused), so the PWA offers only the modes that ask.
	AgentStartLoosen bool `json:"agentStartLoosen"`
	// Groups: groups can be created and closed, and renamed where
	// RenameGroup says so (/api/mux/groups).
	Groups bool `json:"groups"`
	// RenameGroup: a group can be renamed (tmux, Herdr, Zellij; hc once
	// herdr-app has written its layout). It takes a name at creation too,
	// except on hc: herdr-app names a new space after its folder.
	RenameGroup bool `json:"renameGroup"`
	// RenameTab: a tab can be renamed (PATCH /api/mux/tabs/{id}): tmux,
	// Herdr, Zellij; hc once herdr-app has written its layout document,
	// which holds the tab names (none before: tabs placed by labels).
	RenameTab bool `json:"renameTab"`
	// Push: the server can send Web Push (/api/mux/push/*). Set by the
	// snapshot route, not by the backend.
	Push bool `json:"push"`
	// AlertWebhook: the server can send the alerts to an outside
	// destination (/api/mux/alerts/webhook). Set by the snapshot route for
	// a client that may change it.
	AlertWebhook bool `json:"alertWebhook,omitempty"`
	// ClientDebug: this server takes a device's UI debug entries
	// (/api/mux/debug/ui, native servers only). Set by the snapshot route
	// for a client that may send them.
	ClientDebug bool `json:"clientDebug,omitempty"`
	// Worktrees: git worktree workspaces can be listed, created, opened and
	// removed (/api/mux/worktrees): Herdr 0.9.2 or later.
	Worktrees bool `json:"worktrees"`
	// ReorderTabs: a tab can be moved within its group
	// (/api/mux/tabs/{id}/move): Herdr 0.8.0 or later, not on Windows; tmux
	// 3.2 or later (the server's version), not psmux; Zellij; hc once
	// herdr-app has written its layout.
	ReorderTabs bool `json:"reorderTabs"`
	// PaneLayout: a pane can be split, zoomed, swapped and resized
	// (/api/mux/panes/{id}/split, zoom, swap, resize): tmux, Herdr 0.9.3 or
	// later and not on Windows, Zellij 0.45.1 or later. Never on psmux.
	PaneLayout bool `json:"paneLayout"`
	// PaneArrange: a pane can be zoomed, swapped and resized too (split and
	// close are PaneLayout's alone): with PaneLayout on tmux, Herdr and
	// Zellij; on hc only while Termote keeps its own layout (herdr-app has
	// none), never while herdr-app arranges the panes. Never to a view-only
	// client. A server without it offers what PaneLayout says.
	PaneArrange bool `json:"paneArrange"`
	// PaneStream: the stream shows one pane, not its tab's layout (Herdr),
	// so zooming, swapping and resizing change only the desktop: the PWA
	// offers split and close alone there.
	PaneStream bool `json:"paneStream,omitempty"`
	// RenamePane: a pane can be named (PATCH /api/mux/panes/{id}): tmux 3.0
	// or later (not psmux), Herdr 0.9.3 or later, Zellij 0.45.1 or later.
	// Never to a view-only client.
	RenamePane bool `json:"renamePane"`
	// ReorderGroups: a group can be moved (/api/mux/groups/{id}/move):
	// Herdr 0.8.0 or later, not on Windows; hc once herdr-app has written its
	// layout. tmux has no session order.
	ReorderGroups bool `json:"reorderGroups"`
	// Role: what the signed-in client may do, "full" or "view" (it changes
	// nothing on the server); empty without sign-in. Set by the snapshot
	// route, from the request basicAuth let through.
	Role string `json:"role,omitempty"`
	// Devices: devices can be paired, listed and revoked
	// (/api/mux/devices*): sign-in is on and the device store is usable.
	// Set by the snapshot route.
	Devices bool `json:"devices"`
	// Signins: password sessions can be listed and revoked
	// (/api/mux/signins*): sign-in is on. Set by the snapshot route.
	Signins bool `json:"signins"`
	// Templates: the prompt templates can be read and, by a full client,
	// changed (/api/mux/templates*). Set by the snapshot route.
	Templates bool `json:"templates"`
	// RecentGroups: the groups created last, with their directories, can be
	// read and removed (/api/mux/recent-groups*) by a full client: the
	// server's state dir keeps them and groups can be created. Set by the
	// snapshot route.
	RecentGroups bool `json:"recentGroups"`
	// Tasks: a pane's package.json scripts, Makefile targets and the user's
	// tasks can be listed and run (/api/mux/panes/{id}/tasks*): the files
	// routes work. Set by the snapshot route.
	Tasks bool `json:"tasks"`
	// UserTasks: the user's tasks can be read and changed by a full client
	// (/api/mux/tasks*). Set by the snapshot route.
	UserTasks bool `json:"userTasks"`
	// MuxUpdate: a full client reads how the terminal backend is updated
	// (GET /api/mux/mux-update) and, with Tasks, runs its update in a new
	// tab. Set by the snapshot route.
	MuxUpdate bool `json:"muxUpdate,omitempty"`
	// ViewStream: a view-only client can stream a pane here (the backend
	// attaches a client that changes nothing: Herdr, tmux 3.2 or later).
	// Set by the snapshot route for that role only: the stream refuses it
	// with a 501 a browser's WebSocket cannot read.
	ViewStream bool `json:"viewStream,omitempty"`
	// Machines: this server reaches other machines (GET /api/mux/machines).
	Machines bool `json:"machines,omitempty"`
	// SettingsProposals: an agent's proposal of PWA settings can be read
	// (GET /api/mux/settings/proposal); never through the machine bridge.
	// Set by the snapshot route.
	SettingsProposals bool `json:"settingsProposals"`
	// HTMLPreview: an .html file in Files can be previewed in a sandboxed
	// frame (GET files/html). Set by the snapshot route.
	HTMLPreview bool `json:"htmlPreview,omitempty"`
	// WorktreeSetup: a full client reads and, from a browser that may give
	// a grant, changes each repository's worktree setup
	// (/api/mux/worktree-setup*). Set by the snapshot route.
	WorktreeSetup bool `json:"worktreeSetup,omitempty"`
	// BridgeRuns: this machine takes Automation's settings and a run's
	// approval from another Termote's signed-in browser (canGrant). Set by
	// the snapshot route for the machine bridge only: a machine without it
	// runs an older Termote, whose bridge refuses them.
	BridgeRuns bool `json:"bridgeRuns,omitempty"`
	// BridgeSchedules: the same for its schedules, their proposals and its
	// pull request triggers.
	BridgeSchedules bool `json:"bridgeSchedules,omitempty"`
}

// snapshotPeeker is a backend whose Snapshot has side effects (tmux makes
// the default session); peekSnapshot reads without them.
type snapshotPeeker interface {
	peekSnapshot(ctx context.Context) (Snapshot, error)
}

// startingSnapshotter is a backend whose server a full client's snapshot
// starts when it does not run (Herdr, herdr-core), under the autostart
// policy; every other read leaves it stopped.
type startingSnapshotter interface {
	startingSnapshot(ctx context.Context) (Snapshot, error)
}

// peekSnapshot reads m's panes without changing anything: the push watcher
// runs with no page open.
func peekSnapshot(ctx context.Context, m Mux) (Snapshot, error) {
	if p, ok := m.(snapshotPeeker); ok {
		return p.peekSnapshot(ctx)
	}
	return m.Snapshot(ctx)
}

// selfEndpointer is a backend whose panes can tell their own core's
// endpoint (herdr-core): the snapshot reports it to the local socket.
type selfEndpointer interface{ selfEndpoint() string }

type Snapshot struct {
	APIVersion int     `json:"apiVersion"`
	Backend    string  `json:"backend"`
	Caps       Caps    `json:"caps"`
	Groups     []Group `json:"groups"`
	// ServerNow is the server's time when it answered (RFC 3339, UTC): the
	// client measures its own clock's offset with it, for each Since.
	ServerNow string `json:"serverNow,omitempty"`
	// InstanceID names this server (kept in its state dir): the PWA keeps
	// open tabs and drafts on the device under it.
	InstanceID string `json:"instanceId,omitempty"`
	// Machines are the machines this server reaches, with their status.
	Machines []MachineInfo `json:"machines,omitempty"`
	// LanNetwork: --lan is on in a network the user has not trusted. For a
	// full client of this server only, never over the machine bridge.
	LanNetwork *LANNetworkRef `json:"lanNetwork,omitempty"`
	// AlertWebhookOn: this server sends its agents' alerts to an outside
	// destination itself, so another Termote polling it as a machine sends
	// none of them to its own (observeMachine). A boolean only, for a full
	// client or the machine bridge.
	AlertWebhookOn bool `json:"alertWebhookOn,omitempty"`
	// SettingsProposal: an agent proposed PWA settings, which each device
	// reads and applies itself. Never through the machine bridge: a
	// machine's proposal is for that machine's own browsers.
	SettingsProposal *settingsProposalRef `json:"settingsProposal,omitempty"`
	// WorktreeSetupProposal: an agent proposed a repository's worktree
	// setup, which a full client reads, another Termote's over the machine
	// bridge too; never a view-only device's (it holds commands).
	WorktreeSetupProposal *settingsProposalRef `json:"worktreeSetupProposal,omitempty"`
	// HcEndpoint: herdr-core's socket the live connection reached
	// (hcMux.selfEndpoint), for the CLI to tell its own pane by
	// HC_TERMINAL_SOCKET. Only over the local socket; never over TCP, the
	// machine bridge or the desktop socket.
	HcEndpoint string `json:"hcEndpoint,omitempty"`
	// viewers: the panes (by paneKey) a terminal client of the backend's own
	// shows, a user active there lately (tmux, Zellij list-clients); the
	// activity tracker counts them as seen. Never sent.
	viewers map[string]bool
}

// Group is a tmux session or a herdr workspace.
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Tabs []Tab  `json:"tabs"`
	// Worktree: the group belongs to a repository's worktree group, as the
	// repository's own checkout or as a linked worktree (Herdr's, or by git
	// for tmux, Zellij and herdr-core: git_worktree_nest.go).
	Worktree *GroupWorktree `json:"worktree,omitempty"`
	// Meta: the metadata tokens Herdr plugins and tools reported for the
	// workspace (cleanMeta); never sent to a view-only client.
	Meta []MetaToken `json:"meta,omitempty"`
	// Other: herdr-core's group of the terminals of other programs on this
	// machine (no herdr.space label). It takes no new tab, rename or move,
	// and is never closed as a whole: the PWA closes the tabs it showed.
	Other bool `json:"other,omitempty"`
}

// GroupWorktree is a group's place in a repository's worktree group. Branch is the
// checked out branch when known (read in the background, so it can lag).
// Parent is, for a linked worktree, the group of its repository's own
// checkout when that is open; the snapshot lists the worktree right after it.
type GroupWorktree struct {
	Linked bool   `json:"linked"`
	Branch string `json:"branch,omitempty"`
	Parent string `json:"parent,omitempty"`
}

type Tab struct {
	ID string `json:"id"`
	// Key names the same tab for as long as the backend runs, when its id
	// changes: tmux's window id (@N; a tab id is a window index, which a
	// move or renumber-windows shifts), Herdr the tab id.
	Key  string `json:"key"`
	Name string `json:"name"`
	// AutoNamed: nobody named the tab, its backend still names it itself, as
	// that backend's own state says: tmux's automatic-rename (never psmux,
	// which reports it on for every window), a Herdr label that is empty or
	// the tab's number, an empty herdr-core name, Zellij's "Tab #<n>". The
	// PWA may then show a pane's agent title instead, for display only.
	AutoNamed bool `json:"autoNamed,omitempty"`
	// Unlabeled: herdr-core's tab of one terminal without a herdr.space
	// label (a helper a pane started, or another program's): it can be
	// named and closed, never split, arranged or moved.
	Unlabeled bool   `json:"unlabeled,omitempty"`
	Active    bool   `json:"active"`
	Panes     []Pane `json:"panes"`
	// Processes: every pane of the tab that reports one, in pane order, when
	// the backend lists panes the snapshot does not carry (tmux: only the
	// active pane is a Pane).
	Processes []ProcessInfo `json:"processes,omitempty"`
	// Layout places the tab's panes as the desktop shows them (Herdr only).
	Layout *TabLayout `json:"layout,omitempty"`
}

// TabLayout is where each pane of a tab sits, in character cells from the
// top left of the tab's area. Zoomed: the desktop shows only ZoomedPaneID,
// over the whole area. Panes are in the order of Tab.Panes.
type TabLayout struct {
	Cols         int          `json:"cols"`
	Rows         int          `json:"rows"`
	Zoomed       bool         `json:"zoomed"`
	ZoomedPaneID string       `json:"zoomedPaneId,omitempty"`
	Panes        []PaneLayout `json:"panes"`
}

// PaneLayout is one pane's rect in a TabLayout.
type PaneLayout struct {
	ID   string `json:"id"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

type Pane struct {
	ID     string `json:"id"`
	Active bool   `json:"active"`
	Title  string `json:"title,omitempty"`
	// Name is the name the user gave the pane (RenamePane), cleanPaneName.
	Name    string       `json:"name,omitempty"`
	Agent   *AgentInfo   `json:"agent,omitempty"`
	Process *ProcessInfo `json:"process,omitempty"`
	// Meta: the metadata tokens Herdr plugins and tools reported for the
	// pane (cleanMeta); never sent to a view-only client.
	Meta []MetaToken `json:"meta,omitempty"`
	// key names the same pane while its id shifts (tmux %N), for the push
	// watcher; never sent. Empty means the id.
	key string
}

// paneKey is what names p across snapshots: its key, else its id.
func paneKey(p Pane) string {
	if p.key != "" {
		return p.key
	}
	return p.ID
}

// findSnapshotPane finds pane id in s. With tabIDs (tmux, whose tabs are
// selected on the server), a tab's own id names the tab's active pane too,
// as links, push notifications and clients from before panes were listed
// name it.
func findSnapshotPane(s Snapshot, id string, tabIDs bool) (Group, Tab, Pane, bool) {
	for _, g := range s.Groups {
		for _, t := range g.Tabs {
			if tabIDs && t.ID == id && len(t.Panes) > 0 {
				i := max(slices.IndexFunc(t.Panes, func(p Pane) bool { return p.Active }), 0)
				return g, t, t.Panes[i], true
			}
			for _, p := range t.Panes {
				if p.ID == id {
					return g, t, p, true
				}
			}
		}
	}
	return Group{}, Tab{}, Pane{}, false
}

// ProcessInfo is a pane's foreground process: the first word of the name the
// OS reports, never its arguments or environment (processName).
type ProcessInfo struct {
	Name string `json:"name"`
	Cwd  string `json:"cwd,omitempty"`
}

// AgentInfo is filled by backends that detect coding agents (herdr, and tmux
// for Claude Code).
type AgentInfo struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	// Since is when the agent's status began (RFC 3339, UTC), set by the
	// activity tracker; SinceFirstSeen: it is when the server first saw the
	// agent, which was already in that status.
	Since          string `json:"since,omitempty"`
	SinceFirstSeen bool   `json:"sinceFirstSeen,omitempty"`
	// Kind is what a blocked agent waits for (permission, question, auth or
	// other) and Message the reason it gave, in its own words: cleaned, and
	// left out for a view-only client (withoutMeta). Progress is its 0-100
	// progress while working or blocked. herdr-core only.
	Kind     string `json:"kind,omitempty"`
	Message  string `json:"message,omitempty"`
	Progress *int   `json:"progress,omitempty"`
	// screenMenu: Blocked only because the screen shows a Claude Code menu
	// its status does not report (agentAPI.menuBlocked); never sent.
	screenMenu bool
	// sessionID: the agent's session, where the snapshot's own lookup found
	// it (lookupAgentsWith); never sent.
	sessionID string
}

// inputError is a client mistake; its message is safe to return verbatim.
type inputError string

func (e inputError) Error() string { return string(e) }

// codedError is a failure the client is told about with an HTTP status and a
// machine-readable code (uploads, files/raw, groups). Its message is safe to
// return verbatim.
type codedError struct {
	code   string
	msg    string
	status int
}

func (e *codedError) Error() string { return e.msg }

// errUnsupported is returned by a backend for an operation it does not offer.
var errUnsupported = errors.New("operation not supported by this backend")

// errLastPane refuses to close a tab's last pane: that is closing the tab.
var errLastPane = &codedError{"last_pane", "a tab's last pane is closed by closing the tab", http.StatusConflict}

// registerMuxRoutes mounts /api/mux/* for the given backend. Patterns carry no
// method so a wrong method gets a JSON 405 instead of falling through to the
// /api/ JSON 404 handler.
// uploads is nil when the server has no usable upload dir, push when it
// cannot send Web Push.
func registerMuxRoutes(mux *http.ServeMux, m Mux, tokens *tokenStore, uploads *uploadStore, push *pushStore) *agentAPI {
	// Set below, before any request: the snapshot reads the files routes'
	// trash through it once registerCommandsRoute has wired them.
	var agent *agentAPI
	mux.HandleFunc("/api/mux/health", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodGet) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		status, starting := "ok", false
		if err := m.Health(ctx); err != nil {
			log.Printf("%s health: %v", m.Name(), err)
			status = "degraded"
			if s, ok := m.(serverStarter); ok {
				starting = s.serverStarting(err)
			}
		}
		// version and pid let the CLI tell this server from an older one
		// still holding the port (start, restart, update); the PWA compares
		// version with its own build and names the update for install.
		h := map[string]any{"status": status, "apiVersion": apiVersion, "backend": m.Name(),
			"version": cliVersion, "pid": os.Getpid(), "install": serverInstall}
		// Degraded, but the backend's own server is on its way (Herdr,
		// herdr-core): start waits for it, the desktop app says so.
		if starting {
			h["starting"] = true
		}
		// The id a machine's audit log names this server by (termote status);
		// the snapshot gives it to the same clients.
		if agent.instanceID != "" {
			h["instanceId"] = agent.instanceID
		}
		// With sign-in on, whether pairing works: `container status` says
		// so when the state volume is not usable.
		if authenticated(r.Context()) {
			h["devices"] = agent.devices
		}
		jsonOK(w, h)
	})

	mux.HandleFunc("/api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodGet) {
			return
		}
		// A read, but it names what runs in every pane: like the other pane
		// reads, another site's page gets nothing (writeGuard lets GETs by).
		if msg := crossSiteRejection(agent.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		gen := agent.activity.begin()
		// peek=1 (the service worker naming a push) creates nothing: no
		// page is open, so a closed default session stays closed.
		read := m.Snapshot
		switch {
		case r.URL.Query().Get("peek") == "1":
			read = func(ctx context.Context) (Snapshot, error) { return peekSnapshot(ctx, m) }
		case isViewOnly(r):
			// A view-only client makes nothing either (tmux's default
			// session), nor starts herdr.
			read = func(ctx context.Context) (Snapshot, error) { return viewSnapshot(ctx, m) }
		default:
			// A full client opening the page starts herdr (or herdr-core)
			// when it is not running, like tmux makes its default session.
			if h, ok := m.(startingSnapshotter); ok {
				read = h.startingSnapshot
			}
		}
		snap, err := read(ctx)
		if err != nil {
			muxError(w, m, "snapshot", err)
			return
		}
		// tmux, Zellij and herdr-core nest linked worktrees by git (Herdr's
		// snapshot nests them already); only a full client's read starts a
		// lookup.
		if gitWorktreeBackend(m) {
			snap = agent.nester.nest(snap, r.URL.Query().Get("peek") != "1" && !isViewOnly(r))
		}
		// Whichever read ran (a view-only device's service worker peeks
		// too), such a device gets no metadata.
		snap = observeFor(isViewOnly(r), agent.activity, gen, snap)
		snap.APIVersion = apiVersion
		snap.Backend = m.Name()
		snap.Caps = m.Caps()
		snap.Caps.Uploads = uploads != nil
		_, shellStarts := shellStarterOf(m)
		snap.Caps.AgentStartModes = snap.Caps.AgentStart && shellStarts
		snap.Caps.AgentStartLoosen = snap.Caps.AgentStartModes && canGrant(r)
		snap.Caps.Trash = agent.files != nil && agent.files.trash != nil
		snap.Caps.WSLMounts, snap.Caps.WSLShare = agent.files.dropPaths(r)
		snap.Caps.Places = agent.files != nil && len(agent.files.places) > 0 && snap.Caps.Files && !isViewOnly(r)
		snap.Caps.RenamePane = snap.Caps.RenamePane && !isViewOnly(r)
		snap.Caps.PaneArrange = snap.Caps.PaneArrange && !isViewOnly(r)
		snap.Caps.Auth = authenticated(r.Context())
		if snap.Caps.Auth {
			snap.Caps.Role = string(requestRole(r.Context()))
		}
		if isViewOnly(r) {
			va, ok := m.(viewAttacher)
			snap.Caps.ViewStream = ok && va.CanView(ctx)
		}
		snap.Caps.Push = push != nil
		snap.Caps.AlertWebhook = agent.webhook != nil && !isViewOnly(r)
		// The bridge refuses the route (machineForbidden): another Termote
		// is not offered it
		snap.Caps.ClientDebug = agent.clientDebug && !isViewOnly(r) && !isBridge(r.Context())
		// The machine poll reads as a view client over the bridge.
		snap.AlertWebhookOn = agent.webhook.active() && (!isViewOnly(r) || isBridge(r.Context()))
		snap.Caps.Devices = agent.devices
		snap.Caps.Signins = agent.signins
		snap.Caps.Templates = agent.templates
		snap.Caps.RecentGroups = agent.recentGroups && snap.Caps.Groups && !isViewOnly(r)
		snap.Caps.Tasks = agent.tasks && snap.Caps.Files
		snap.Caps.UserTasks = agent.userTasks
		snap.Caps.MuxUpdate = agent.muxUpdate && !isViewOnly(r)
		snap.InstanceID = agent.instanceID
		snap.LanNetwork = agent.lan.ref(r)
		if agent.machinePoll != nil {
			snap.Machines = agent.machinePoll.infos(false)
			snap.Caps.Machines = len(snap.Machines) > 0
		}
		if agent.settings != nil && !isBridge(r.Context()) {
			snap.Caps.SettingsProposals = true
			snap.SettingsProposal = agent.settings.ref()
		}
		snap.Caps.HTMLPreview = snap.Caps.Files
		snap.Caps.WorktreeSetup = agent.setup != nil && agent.wm != nil && snap.Caps.Worktrees && !isViewOnly(r)
		if snap.Caps.WorktreeSetup {
			snap.WorktreeSetupProposal = agent.setupProposals.ref()
		}
		snap.Caps.BridgeRuns = isBridge(r.Context())
		snap.Caps.BridgeSchedules = isBridge(r.Context())
		if se, ok := m.(selfEndpointer); ok && isLocalSocket(r.Context()) {
			snap.HcEndpoint = se.selfEndpoint()
		}
		if snap.Groups == nil {
			snap.Groups = []Group{}
		}
		jsonOK(w, snap)
	})

	mux.HandleFunc("/api/mux/tabs", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
			return
		}
		var body struct {
			GroupID string `json:"groupId"`
			Name    string `json:"name"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		id, err := m.NewTab(ctx, body.GroupID, body.Name)
		if err != nil {
			muxError(w, m, "new tab", err)
			return
		}
		jsonOK(w, map[string]any{"ok": true, "id": id})
	})

	mux.HandleFunc("/api/mux/tabs/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !requireWriteRole(w, r) {
			return
		}
		id := r.PathValue("id")
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		switch r.Method {
		case http.MethodPatch:
			var body struct {
				Name string `json:"name"`
				Key  string `json:"key"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if err := m.RenameTab(ctx, id, body.Name, body.Key); err != nil {
				muxError(w, m, "rename tab", err)
				return
			}
		case http.MethodDelete:
			key := r.URL.Query().Get("key")
			checked := agent.checkedPanes(func(p snapPane) bool { return p.tab.ID == id && (key == "" || p.tab.Key == key) })
			if err := m.CloseTab(ctx, id, key); err != nil {
				muxError(w, m, "close tab", err)
				return
			}
			agent.checkedPanesClosed(checked)
		default:
			w.Header().Set("Allow", "PATCH, DELETE")
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		jsonOK(w, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/mux/tabs/{id}/select", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		if err := m.SelectTab(ctx, r.PathValue("id")); err != nil {
			muxError(w, m, "select tab", err)
			return
		}
		jsonOK(w, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/mux/panes/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !requireWriteRole(w, r) {
			return
		}
		id := r.PathValue("id")
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		switch r.Method {
		case http.MethodPatch:
			var body struct {
				Name string `json:"name"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if !validPaneName(body.Name) {
				muxError(w, m, "rename pane", errInvalidPaneName)
				return
			}
			if err := m.RenamePane(ctx, id, body.Name); err != nil {
				muxError(w, m, "rename pane", err)
				return
			}
		case http.MethodDelete:
			checked := agent.checkedPanes(func(p snapPane) bool { return p.pane.ID == id })
			if err := m.ClosePane(ctx, id); err != nil {
				muxError(w, m, "close pane", err)
				return
			}
			agent.checkedPanesClosed(checked)
		default:
			w.Header().Set("Allow", "PATCH, DELETE")
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		jsonOK(w, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/mux/panes/{id}/keys", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
			return
		}
		var body struct {
			Keys string `json:"keys"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if len(body.Keys) > maxKeysLen {
			jsonError(w, "keys too long", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		if err := m.SendKeys(ctx, r.PathValue("id"), body.Keys); err != nil {
			muxError(w, m, "send keys", err)
			return
		}
		jsonOK(w, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/mux/panes/{id}/scroll", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
			return
		}
		var body struct {
			Lines int `json:"lines"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Lines < -maxScrollLines || body.Lines > maxScrollLines {
			jsonError(w, "lines out of range", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		if err := m.Scroll(ctx, r.PathValue("id"), body.Lines); err != nil {
			muxError(w, m, "scroll", err)
			return
		}
		jsonOK(w, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/mux/uploads", handleUpload(uploads))

	agent = registerAgentRoutes(mux, m, uploads)

	// The status changes the snapshots showed since the server started:
	// ids, keys, agent names and statuses, which the snapshot gives a
	// view-only client too.
	mux.HandleFunc("/api/mux/activity", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodGet) {
			return
		}
		if msg := crossSiteRejection(agent.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		var after uint64
		q := r.URL.Query().Get("after")
		if q != "" {
			n, err := strconv.ParseUint(q, 10, 64)
			if err != nil {
				jsonErrorCode(w, "invalid_after", "after must be a non-negative integer", http.StatusBadRequest)
				return
			}
			after = n
		}
		jsonOK(w, agent.activity.eventsAfter(after, q != ""))
	})

	mux.HandleFunc(activityHoldRoute, agent.handleActivityHold)

	mux.HandleFunc("/api/mux/panes/{id}/text", handlePaneText(m, agent))

	// Only reachable via fetch/XHR from the PWA, not by direct navigation.
	mux.HandleFunc("/api/mux/stream-token", handleTerminalToken(tokens))
	return agent
}

// decodeJSON reads a size-limited JSON body into v, writing a 400 on failure.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeJSONMax(w, r, v, maxJSONBody)
}

// decodeJSONMax is decodeJSON with a body of up to limit bytes: the whole
// body, one JSON value and nothing after it but whitespace.
func decodeJSONMax(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		jsonError(w, "invalid JSON body", http.StatusBadRequest)
		return false
	}
	return true
}

// muxError maps a backend error to a response. Input errors are returned to the
// client; everything else is logged server-side and answered generically.
func muxError(w http.ResponseWriter, m Mux, op string, err error) {
	var ie inputError
	var ce *codedError
	switch {
	case errors.As(err, &ce):
		jsonErrorCode(w, ce.code, ce.msg, ce.status)
	case errors.As(err, &ie):
		jsonError(w, ie.Error(), http.StatusBadRequest)
	case errors.Is(err, errUnsupported):
		jsonError(w, errUnsupported.Error(), http.StatusNotImplemented)
	default:
		log.Printf("%s %s error: %v", m.Name(), op, err)
		jsonError(w, "mux command failed", http.StatusInternalServerError)
	}
}

// requireMethod returns true if method matches, otherwise writes 405 error
func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		w.Header().Set("Allow", method)
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	return true
}

func jsonOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

// jsonOKGzip is jsonOK, gzipped when the client takes gzip: a file's text
// shrinks five to twenty times, which a phone on a VPN feels. Only for an
// answer with no session token in it (see the files/content entry of
// docs/security-invariants/files-read.md).
func jsonOKGzip(w http.ResponseWriter, r *http.Request, data any) {
	w.Header().Add("Vary", "Accept-Encoding")
	if !acceptsGzip(r.Header.Get("Accept-Encoding")) {
		jsonOK(w, data)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Encoding", "gzip")
	gz := gzip.NewWriter(w)
	json.NewEncoder(gz).Encode(data)
	gz.Close()
}

// acceptsGzip reports whether an Accept-Encoding value takes gzip: its own
// q when named (q=0 refuses it, whatever * says), else that of *.
func acceptsGzip(header string) bool {
	gzipQ, starQ := -1.0, -1.0
	for part := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "gzip" && name != "*" {
			continue
		}
		q := 1.0
		for p := range strings.SplitSeq(params, ";") {
			k, v, ok := strings.Cut(p, "=")
			if !ok || strings.TrimSpace(k) != "q" {
				continue
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				f = 0 // a q that cannot be read takes nothing
			}
			q = f
		}
		if name == "gzip" {
			gzipQ = q
		} else {
			starQ = q
		}
	}
	if gzipQ >= 0 {
		return gzipQ > 0
	}
	return starQ > 0
}

func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
