package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var tmuxSocket = os.Getenv("TMUX_SOCKET")

// tmuxBin is the tmux executable; tests replace it with a script.
var tmuxBin = "tmux"
var tmuxSession = envOr("TMUX_SESSION", "main")

func init() {
	if !validTmuxSessionName(tmuxSession) {
		log.Fatalf("invalid TMUX_SESSION value: %q", tmuxSession)
	}
}

// validTmuxSessionName accepts a name for TMUX_SESSION. tmux turns ':' and
// '.' in a session name into '_', a leading '=' would make "=<name>" mean
// something else, and a leading '$' would read as a session id ($N), which
// other sessions' group ids are.
func validTmuxSessionName(name string) bool {
	return validTmuxName(name) && !strings.ContainsAny(name, ":.") &&
		!strings.HasPrefix(name, "=") && !strings.HasPrefix(name, "$")
}

// invalidTmuxChars matches control characters and null bytes that should be blocked
// tmux supports Unicode and spaces; Go's exec.Command is safe from shell injection
var invalidTmuxChars = regexp.MustCompile(`[\x00-\x1f\x7f]`)

// validateTmuxTarget checks if target is a safe tmux identifier
// Allows Unicode, spaces, and printable chars; blocks control chars and empty/too-long strings.
// tmux (and psmux) take an argument ending in ';' as the end of the command,
// so "0;" would turn the arguments after it into a second command.
func validateTmuxTarget(target string) bool {
	return target != "" && len(target) <= 64 && !invalidTmuxChars.MatchString(target) &&
		!strings.HasSuffix(target, ";")
}

// validTmuxName accepts a window name passed as a flag value or positional
// argument; a leading '-' would be parsed as a flag.
func validTmuxName(name string) bool {
	return validateTmuxTarget(name) && !strings.HasPrefix(name, "-")
}

// tmuxLiteral escapes a validated name or directory for tmux arguments that
// it expands as formats (new-window -n, rename-window, new-session -s and
// -c, rename-session): tmux would run a #() job and replace #{...}, so a '#'
// is doubled to keep the text as typed. A run of '#' right before '[' (a
// style) is the one thing tmux leaves as it is, so it is kept. psmux is left
// as it was: whether it expands formats is unchecked, so a new session's
// name and directory are refused there when they hold a '#'.
func tmuxLiteral(name string) string {
	if tmuxIsPsmux {
		return name
	}
	return tmuxHashRun.ReplaceAllStringFunc(name, func(run string) string {
		if strings.HasSuffix(run, "[") {
			return run
		}
		return run + run
	})
}

// tmuxHashRun matches a whole run of '#', with the '[' after it if any.
var tmuxHashRun = regexp.MustCompile(`#+\[?`)

// Tab and group ids. Every session on the tmux server is a group. The
// default session (TMUX_SESSION) keeps the ids it always had, so links and
// saved selections still work: its group id is its name and its tab ids are
// bare window indexes ("0"). Any other session is addressed by tmux's own
// session id, which a rename does not change and which any session name can
// have: group "$3", tabs "$3:1". A pane is known by tmux's own id (%N),
// except on psmux (see tmuxPaneRef).
//
// Every target built from them matches exactly: "$N" can only mean that
// session and "=name" turns off tmux's prefix and pattern matching, so an id
// never reaches a session whose name merely starts like it.
var (
	tmuxIndexRe     = regexp.MustCompile(`^[0-9]{1,9}$`)
	tmuxTabIDRe     = regexp.MustCompile(`^\$[0-9]{1,9}:[0-9]{1,9}$`)
	tmuxSessionIDRe = regexp.MustCompile(`^\$[0-9]{1,9}$`)
)

// tmuxWindow is a window a tab id names.
type tmuxWindow struct {
	// session is the exact target of its session: "=<TMUX_SESSION>" or "$N".
	session string
	// sessionID is "$N", empty for the default session (known by name).
	sessionID string
	index     string
}

// tmuxIsPsmux is set on Windows, where the tmux server is psmux. It differs
// from tmux in two things the targets here rely on: it has no "=" before a
// window index (it answers "can't find window: =0" with exit 0, and
// select-window and send-keys silently do nothing), and it numbers panes per
// session, so every session has a %1 and "-t %1" reaches the most recent one.
// A variable so that tests on Unix cover both.
var tmuxIsPsmux = runtime.GOOS == "windows"

// target is the window's exact tmux target. The '=' before the index makes
// tmux take it as an index only: without it, a missing index 9 would match
// a window named "9x". psmux never matches a window name, so it gets the
// bare index.
func (w tmuxWindow) target() string {
	if tmuxIsPsmux {
		return w.session + ":" + w.index
	}
	return w.session + ":=" + w.index
}

// agentTarget is the target the agent routes read and type into, from
// tmux's own reply: tmux's pane id, unique on the server, which stays on the
// pane even when the window is split. On psmux a pane id is not unique, so
// it is the window ("$N:i", whichever pane has focus). Built from the reply,
// never from the client's id, so one window always has one target (the
// pane lock's key): "1" and "$0:1" may name the same window.
func agentTarget(sessionID, index, paneID string) string {
	if tmuxIsPsmux {
		return sessionID + ":" + index
	}
	return paneID
}

// validAgentTarget accepts only what agentTarget returns: a pane id on tmux,
// "$N:i" on psmux.
func validAgentTarget(target string) bool {
	if tmuxIsPsmux {
		return tmuxTabIDRe.MatchString(target)
	}
	return tmuxPaneIDRe.MatchString(target)
}

// matches reports whether a reply's session id, session name and window
// index are this window's. tmux answers a target that no longer exists with
// another window (the current one) or nothing, so every reply is checked.
func (w tmuxWindow) matches(sessionID, sessionName, index string) bool {
	if index != w.index {
		return false
	}
	if w.sessionID == "" {
		return sessionName == tmuxSession
	}
	return sessionID == w.sessionID
}

// defaultSessionTarget is the exact target of TMUX_SESSION.
func defaultSessionTarget() string { return "=" + tmuxSession }

// parseTmuxID reads a tab (or pane) id: a bare window index in the default
// session, or "$N:index" in another one. A window name is not an id.
func parseTmuxID(id string) (tmuxWindow, bool) {
	if tmuxIndexRe.MatchString(id) {
		return tmuxWindow{session: defaultSessionTarget(), index: id}, true
	}
	if !tmuxTabIDRe.MatchString(id) {
		return tmuxWindow{}, false
	}
	sid, index, _ := strings.Cut(id, ":")
	return tmuxWindow{session: sid, sessionID: sid, index: index}, true
}

// tmuxPaneRef is what a pane id names: one pane by tmux's own id (%N), which
// a kill, swap or window move never gives to another pane, or a window by
// its tab id, meaning whichever pane is active in it (links, notifications
// and clients from before panes were listed).
type tmuxPaneRef struct {
	win tmuxWindow
	// paneID is "%N", empty for a tab id.
	paneID string
}

// parseTmuxPaneID reads a pane id: "%N", or a tab id (parseTmuxID). psmux
// numbers panes per session, so there a pane id is only ever a tab id.
func parseTmuxPaneID(id string) (tmuxPaneRef, bool) {
	if !tmuxIsPsmux && tmuxPaneIDRe.MatchString(id) {
		return tmuxPaneRef{paneID: id}, true
	}
	w, ok := parseTmuxID(id)
	return tmuxPaneRef{win: w}, ok
}

// target is the pane's exact tmux target.
func (r tmuxPaneRef) target() string {
	if r.paneID != "" {
		return r.paneID
	}
	return r.win.target()
}

// matches reports whether a reply's session id, session name, window index
// and pane id are this pane's: tmux answers a missing %N with nothing (exit
// 0), and a missing window with another one.
func (r tmuxPaneRef) matches(sessionID, sessionName, index, paneID string) bool {
	if r.paneID != "" {
		return paneID == r.paneID
	}
	return r.win.matches(sessionID, sessionName, index)
}

// parseTmuxGroupID reads a group id ("" is the default session) and returns
// the session's exact target.
func parseTmuxGroupID(id string) (string, bool) {
	switch {
	case id == "" || id == tmuxSession:
		return defaultSessionTarget(), true
	case tmuxSessionIDRe.MatchString(id):
		return id, true
	}
	return "", false
}

// formatTmuxID is the tab id of a window: bare in the default session.
func formatTmuxID(sessionID string, isDefault bool, index string) string {
	if isDefault {
		return index
	}
	return sessionID + ":" + index
}

// tmuxArgv returns the full tmux command line, with the socket flag if set.
func tmuxArgv(args ...string) []string {
	argv := []string{tmuxBin}
	if tmuxSocket != "" {
		argv = append(argv, "-S", tmuxSocket)
	}
	return append(argv, args...)
}

// tmuxCmd creates a tmux command with optional socket flag. On psmux it
// fails to start while a port psmux recorded is another user's (psmuxPorts).
func tmuxCmd(ctx context.Context, args ...string) *exec.Cmd {
	argv := tmuxArgv(args...)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if tmuxIsPsmux {
		if err := psmuxPorts.check(); err != nil {
			cmd.Err = err
		}
	}
	return cmd
}

// startTmuxTerminal is startTerminal for a tmux client, after psmux's ports
// are checked as tmuxCmd checks them.
func startTmuxTerminal(argv []string, size Size) (TermStream, error) {
	if tmuxIsPsmux {
		if err := psmuxPorts.check(); err != nil {
			return nil, err
		}
	}
	return startTerminal(argv, size)
}

// tmuxAttachArgv is the command a terminal stream runs for one session
// (its exact target). -E keeps the client's environment (the server's, less
// TERMOTE_*) out of the session's update-environment, which suits a session
// the user may also attach to, and marks the command as Termote's, so the
// reaper never mistakes a user's own "tmux attach -t x" for an orphan.
func tmuxAttachArgv(session string) []string {
	return tmuxArgv("attach", "-E", "-t", session)
}

// tmuxViewAttachArgv attaches a read-only client: from tmux 3.2, -r is
// read-only plus ignore-size, so the client neither types into the session
// nor changes its windows' size.
func tmuxViewAttachArgv(session string) []string {
	return tmuxArgv("attach", "-E", "-r", "-t", session)
}

// isTmuxAttachCmdline matches exactly the command line of a stream's
// tmuxAttachArgv or tmuxViewAttachArgv, for reapOrphanTerminals, plus the one
// releases before several sessions ran ("attach -t <TMUX_SESSION>"), which an
// update may have left behind. Nothing else matches, a prefix of any included.
func isTmuxAttachCmdline(cmdline string) bool {
	if cmdline == strings.Join(tmuxArgv("attach", "-t", tmuxSession), " ") {
		return true
	}
	for _, argv := range [][]string{tmuxAttachArgv(defaultSessionTarget()), tmuxViewAttachArgv(defaultSessionTarget())} {
		if cmdline == strings.Join(argv, " ") {
			return true
		}
	}
	for _, flags := range [][]string{{"-E"}, {"-E", "-r"}} {
		prefix := strings.Join(tmuxArgv(append(append([]string{"attach"}, flags...), "-t")...), " ") + " "
		if rest, ok := strings.CutPrefix(cmdline, prefix); ok && tmuxSessionIDRe.MatchString(rest) {
			return true
		}
	}
	return false
}

// tmuxMux drives every session on a tmux (or psmux on Windows) server. A
// session is a group, each window is a tab, and each pane of a window is a
// pane, known by tmux's own pane id (%N). A stream shows the whole window,
// and the pane that has focus there is the one shown as active. psmux
// numbers panes per session, so there a tab exposes only its active pane,
// whose id is the tab's.

type tmuxMux struct{}

func (tmuxMux) Name() string { return "tmux" }

func (tmuxMux) Caps() Caps {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// An agent is started by typing its line, as a task is (not on psmux).
	start, codex := canShellStart()
	return Caps{CopyMode: true, AgentChat: agentProcSupported, AgentStart: start && !tmuxIsPsmux, AgentStartCodex: codex && !tmuxIsPsmux, Files: true, Groups: true,
		RenameGroup: true, RenameTab: true, ReorderTabs: tmuxCanReorder(ctx), PaneText: !tmuxIsPsmux, PaneLayout: !tmuxIsPsmux, PaneArrange: !tmuxIsPsmux, RenamePane: tmuxCanNamePanes(ctx),
		// Worktrees through git (gitWorktreeMux).
		Worktrees: true}
}

// tmuxReorderMin is the first tmux whose move-window takes -b (insert
// before the target window).
var tmuxReorderMin = [2]int{3, 2}

// tmuxVersionRetry bounds how often a failed version read is tried again.
const tmuxVersionRetry = 30 * time.Second

// tmuxVersion caches the tmux server's version once read; a failure is
// remembered only for tmuxVersionRetry.
var tmuxVersion struct {
	sync.Mutex
	major, minor int
	ok           bool
	failedAt     time.Time
}

// resetTmuxVersion forgets the cached version (tests).
func resetTmuxVersion() {
	tmuxVersion.Lock()
	defer tmuxVersion.Unlock()
	tmuxVersion.ok, tmuxVersion.failedAt = false, time.Time{}
}

// tmuxCanReorder reports whether a window can be moved: never on psmux,
// whose move-window ignores -s, else the server's tmux (not the client's
// `tmux -V`, which can differ) from 3.2.
func tmuxCanReorder(ctx context.Context) bool { return tmuxServerFrom32(ctx) }

// tmuxServerFrom32 reports whether the server is tmux (never psmux) 3.2 or
// later.
func tmuxServerFrom32(ctx context.Context) bool { return tmuxServerAtLeast(ctx, tmuxReorderMin) }

// tmuxPaneNameMin is the first tmux with pane options (set-option -p), where
// a pane's name is kept.
var tmuxPaneNameMin = [2]int{3, 0}

// tmuxCanNamePanes reports whether a pane can be named: never on psmux.
func tmuxCanNamePanes(ctx context.Context) bool { return tmuxServerAtLeast(ctx, tmuxPaneNameMin) }

// tmuxServerAtLeast reports whether the server is tmux (never psmux) min or
// later, the server's version (not the client's `tmux -V`, which can
// differ). A version that cannot be read counts as older.
func tmuxServerAtLeast(ctx context.Context, min [2]int) bool {
	if tmuxIsPsmux {
		return false
	}
	tmuxVersion.Lock()
	defer tmuxVersion.Unlock()
	if !tmuxVersion.ok {
		if time.Since(tmuxVersion.failedAt) < tmuxVersionRetry {
			return false
		}
		out, err := tmuxCmd(ctx, "display-message", "-p", "#{version}").Output()
		major, minor, ok := parseTmuxVersion(strings.TrimSpace(string(out)))
		if err != nil || !ok {
			tmuxVersion.failedAt = time.Now()
			return false
		}
		tmuxVersion.major, tmuxVersion.minor, tmuxVersion.ok = major, minor, true
	}
	major, minor := tmuxVersion.major, tmuxVersion.minor
	return major > min[0] || major == min[0] && minor >= min[1]
}

// tmuxVersionRe reads a tmux version: "3.2a", "3.4", "next-3.6".
var tmuxVersionRe = regexp.MustCompile(`^(?:next-)?([0-9]{1,4})\.([0-9]{1,4})[a-z]?$`)

// parseTmuxVersion reads the major and minor number of a tmux version;
// "master" and anything else unknown are not ok.
func parseTmuxVersion(s string) (major, minor int, ok bool) {
	m := tmuxVersionRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	return major, minor, true
}

// tmuxListFormat is one window per line, every session's. window_id (@N) is
// the tab's key: a window keeps it when a move shifts its index.
// automatic-rename is 1 while tmux still names the window itself (new-window
// -n and rename-window turn it off); psmux prints "on" for every window.
const tmuxListFormat = "#{session_id}:#{window_index}:#{window_active}:#{pane_id}:#{pane_pid}:#{window_id}:#{automatic-rename}:#{session_name}:#{window_name}"

// listWindowsAttempts bounds retries of an empty list-windows reply.
const listWindowsAttempts = 5

// listWindows returns the raw list-windows output of every session. A live
// server always has at least one window, yet psmux intermittently prints nothing with exit 0
// (measured 8-12 of 40 calls); retry instead of reporting an empty session,
// which would make the PWA create a stray "shell" tab.
func listWindows(ctx context.Context) (string, error) {
	for i := 0; i < listWindowsAttempts; i++ {
		// The window name goes last: SplitN keeps any ':' inside it, and a
		// session name never holds one (tmux turns it into '_'). psmux
		// mangles some other separators (e.g. '|'), ':' works on both.
		// pane_id and pane_pid are the window's active pane.
		out, err := tmuxCmd(ctx, "list-windows", "-a", "-F", tmuxListFormat).Output()
		if err != nil {
			return "", err
		}
		if s := strings.TrimSpace(string(out)); s != "" {
			return s, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(30 * time.Millisecond):
		}
	}
	return "", errNoWindows
}

// errNoWindows: list-windows answered nothing each time. psmux does so when
// no session runs, and when it fails to read them (psmuxGuard.noSession tells
// the two apart).
var errNoWindows = errors.New("list-windows returned no windows")

// scrubTmuxSecrets removes secrets from a tmux server that is already
// running. A tmux server started from a shell that had TERMOTE_* exported
// keeps them, and restarting Termote keeps that server, so without this every
// new tab would inherit the password.
// Shells already open keep theirs. Errors (no server yet, psmux without
// set-environment -u) are fine: a server started now gets terminalEnv.
func scrubTmuxSecrets(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, muxTimeout)
	defer cancel()
	for _, k := range termoteEnvKeys {
		tmuxCmd(ctx, "set-environment", "-g", "-u", k).Run()
	}
}

// ensureSession starts TMUX_SESSION detached when it does not exist. The
// server is the only thing that attaches to it, so the first snapshot creates
// it. A concurrent
// creation makes new-session fail, which is fine: the session then exists.
func ensureSession(ctx context.Context) bool {
	if tmuxCmd(ctx, "has-session", "-t", defaultSessionTarget()).Run() == nil {
		return false
	}
	cmd := tmuxCmd(ctx, "new-session", "-d", "-s", tmuxSession)
	cmd.Env = terminalEnv()
	if err := cmd.Run(); err != nil {
		log.Printf("tmux new-session %q: %v", tmuxSession, err)
	}
	return true
}

func (tmuxMux) Snapshot(ctx context.Context) (Snapshot, error) {
	return tmuxSnapshot(ctx, true)
}

// peekSnapshot is Snapshot for the push watcher: it never creates the
// default session (nor, through it, a tmux server), so a user who closed it
// does not see it come back while no page is open.
func (tmuxMux) peekSnapshot(ctx context.Context) (Snapshot, error) {
	return tmuxSnapshot(ctx, false)
}

// tmuxSnapshot reads every session; create makes the default session first
// when it is missing. Without create, the sessions there are read as they
// are, and no server is an error.
func tmuxSnapshot(ctx context.Context, create bool) (Snapshot, error) {
	out, err := listWindows(ctx)
	if create && (err != nil || !hasDefaultSession(out)) && ensureSession(ctx) {
		out, err = listWindows(ctx)
	}
	if err != nil {
		return Snapshot{}, err
	}
	groups := parseTmuxWindows(out)
	// A live server always lists a window; none read means a tmux (psmux)
	// that does not know this format. An empty snapshot would make the PWA
	// create a tab on every poll.
	if len(groups) == 0 {
		return Snapshot{}, errors.New("list-windows: no window could be read")
	}
	applyTmuxPanes(groups, listTmuxPanes(ctx))
	var agentPanes []agentPane
	for gi, g := range groups {
		for ti, panes := range g.panes {
			for pi, p := range panes {
				agentPanes = append(agentPanes, agentPane{group: gi, tab: ti, pane: pi, paneID: p.id, panePID: p.pid})
			}
		}
	}
	for i, a := range lookupAgents(ctx, agentPanes) {
		if a != nil {
			ap := agentPanes[i]
			groups[ap.group].Tabs[ap.tab].Panes[ap.pane].Agent = a
		}
	}
	attachTmuxProcesses(groups, tmuxPaneProcesses(ctx))
	attachTmuxPaneNames(groups, listTmuxPaneNames(ctx))
	snap := Snapshot{Groups: make([]Group, len(groups))}
	for i, g := range groups {
		snap.Groups[i] = g.Group
	}
	snap.viewers = tmuxNativeViewers(ctx, snap.Groups, time.Now())
	return snap, nil
}

// tmuxGroup is a group with the tmux panes of each tab, for the agent
// lookup, and its session id and window indexes, for the process lookup.
type tmuxGroup struct {
	Group
	sessionID string
	windowIdx []string
	// panes holds each tab's panes, in the order of Tab.Panes.
	panes [][]tmuxPaneInfo
}

// tmuxPaneInfo is one pane of a window. index is its pane_index, -1 for the
// window's active pane as list-windows names it (psmux, or a window whose
// panes could not be listed).
type tmuxPaneInfo struct {
	index   int
	active  bool
	id, pid string
}

// tmuxListLine is one line of tmuxListFormat.
type tmuxListLine struct {
	sessionID, index, paneID, panePID, windowID, sessionName, windowName string
	active, autoNamed                                                    bool
}

// tmuxWindowIDRe is a tmux window id, a tab's key.
var tmuxWindowIDRe = regexp.MustCompile(`^@[0-9]{1,9}$`)

func parseTmuxListLine(line string) (tmuxListLine, bool) {
	parts := strings.SplitN(strings.TrimRight(line, "\r"), ":", 9)
	if len(parts) != 9 || !tmuxSessionIDRe.MatchString(parts[0]) || !tmuxIndexRe.MatchString(parts[1]) {
		return tmuxListLine{}, false
	}
	return tmuxListLine{sessionID: parts[0], index: parts[1], active: parts[2] == "1",
		paneID: parts[3], panePID: parts[4], windowID: parts[5], autoNamed: parts[6] == "1",
		sessionName: parts[7], windowName: parts[8]}, true
}

// hasDefaultSession reports whether list-windows output has a window of
// TMUX_SESSION, compared by exact name.
func hasDefaultSession(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		if l, ok := parseTmuxListLine(line); ok && l.sessionName == tmuxSession {
			return true
		}
	}
	return false
}

// parseTmuxWindows groups list-windows output by session: the default
// session first, then the others in the order tmux lists them.
func parseTmuxWindows(out string) []tmuxGroup {
	var groups []tmuxGroup
	at := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		l, ok := parseTmuxListLine(line)
		if !ok {
			continue
		}
		isDefault := l.sessionName == tmuxSession
		i, seen := at[l.sessionID]
		if !seen {
			g := tmuxGroup{Group: Group{ID: l.sessionID, Name: cleanLabel(l.sessionName), Tabs: []Tab{}}, sessionID: l.sessionID}
			if isDefault {
				g.ID = tmuxSession
			}
			i = len(groups)
			at[l.sessionID] = i
			groups = append(groups, g)
		}
		id := formatTmuxID(l.sessionID, isDefault, l.index)
		// psmux keys a tab by its id: whether its window ids are unique on
		// the server is unchecked (its pane ids are not), and it offers no
		// move. A tmux that prints none does the same.
		key := id
		if !tmuxIsPsmux && tmuxWindowIDRe.MatchString(l.windowID) {
			key = l.windowID
		}
		// Until listTmuxPanes reads them, a tab has its active pane only.
		pid := id
		if !tmuxIsPsmux && tmuxPaneIDRe.MatchString(l.paneID) {
			pid = l.paneID
		}
		g := &groups[i]
		g.Tabs = append(g.Tabs, Tab{ID: id, Key: key, Name: cleanLabel(l.windowName), Active: l.active,
			AutoNamed: l.autoNamed && !tmuxIsPsmux, Panes: []Pane{{ID: pid, Active: true}}})
		g.panes = append(g.panes, []tmuxPaneInfo{{index: -1, active: true, id: l.paneID, pid: l.panePID}})
		g.windowIdx = append(g.windowIdx, l.index)
	}
	for i := range groups {
		if groups[i].ID == tmuxSession && i > 0 {
			d := groups[i]
			copy(groups[1:i+1], groups[:i])
			groups[0] = d
			break
		}
	}
	return groups
}

// tmuxPaneListFormat is every pane of every session, for the snapshot's
// panes: its window, its index, whether it is the active one, its id and
// its shell's pid. None of these can hold a ':'.
const tmuxPaneListFormat = "#{session_id}:#{window_index}:#{pane_index}:#{pane_active}:#{pane_id}:#{pane_pid}"

// tmuxPaneListLogEvery spaces out the log line of a failing pane list.
const tmuxPaneListLogEvery = time.Minute

var tmuxPaneListLogged struct {
	sync.Mutex
	at time.Time
}

// listTmuxPanes reads every pane of every window, each window's in pane
// order. It is read on every snapshot, never kept: a pane closed or split
// shows at once, and a pane that runs nothing (no command name) is listed
// too. nil on psmux, whose pane ids are not unique, and on a failure; a
// window it lacks keeps its active pane only (applyTmuxPanes).
func listTmuxPanes(ctx context.Context) map[tmuxWindowKey][]tmuxPaneInfo {
	if tmuxIsPsmux {
		return nil
	}
	out, err := tmuxCmd(ctx, "list-panes", "-a", "-F", tmuxPaneListFormat).Output()
	if err != nil {
		tmuxPaneListLogged.Lock()
		if time.Since(tmuxPaneListLogged.at) >= tmuxPaneListLogEvery {
			tmuxPaneListLogged.at = time.Now()
			log.Printf("tmux list-panes: %v", err)
		}
		tmuxPaneListLogged.Unlock()
		return nil
	}
	return parseTmuxPaneList(string(out))
}

// parseTmuxPaneList reads tmuxPaneListFormat output. A window with a line
// that cannot be read, or a pane index or id listed twice, is left out
// whole: a window missing a pane would hide it.
func parseTmuxPaneList(out string) map[tmuxWindowKey][]tmuxPaneInfo {
	windows := map[tmuxWindowKey][]tmuxPaneInfo{}
	broken := map[tmuxWindowKey]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		f := strings.Split(line, ":")
		if len(f) != 6 || !tmuxSessionIDRe.MatchString(f[0]) || !tmuxIndexRe.MatchString(f[1]) {
			continue
		}
		k := tmuxWindowKey{f[0], f[1]}
		if !tmuxIndexRe.MatchString(f[2]) || (f[3] != "0" && f[3] != "1") || !tmuxPaneIDRe.MatchString(f[4]) {
			broken[k] = true
			continue
		}
		n, _ := strconv.Atoi(f[2])
		for _, p := range windows[k] {
			if p.index == n || p.id == f[4] {
				broken[k] = true
			}
		}
		windows[k] = append(windows[k], tmuxPaneInfo{index: n, active: f[3] == "1", id: f[4], pid: f[5]})
	}
	for k := range broken {
		delete(windows, k)
	}
	for _, panes := range windows {
		sort.Slice(panes, func(i, j int) bool { return panes[i].index < panes[j].index })
	}
	return windows
}

// applyTmuxPanes gives each tab every pane listTmuxPanes read for its
// window; a tab whose window it lacks keeps its active pane.
func applyTmuxPanes(groups []tmuxGroup, windows map[tmuxWindowKey][]tmuxPaneInfo) {
	for gi := range groups {
		g := &groups[gi]
		for ti := range g.Tabs {
			listed := windows[tmuxWindowKey{g.sessionID, g.windowIdx[ti]}]
			if len(listed) == 0 {
				continue
			}
			panes := make([]Pane, len(listed))
			for i, p := range listed {
				panes[i] = Pane{ID: p.id, Active: p.active}
			}
			g.Tabs[ti].Panes = panes
			g.panes[ti] = listed
		}
	}
}

// tmuxPaneNameFormat is every pane's id, name (tmuxPaneNameOption) and
// title (the one its program sets, OSC 0/2), each after its length in bytes
// (#{n:}): any process on the server can set the option, and the program in
// the pane its title, to a value holding ':' or a newline, so the reply is
// read by those lengths, never split into lines.
const tmuxPaneNameFormat = "#{pane_id}:#{n:@termote-name}:#{@termote-name}#{n:pane_title}:#{pane_title}"

// tmuxPaneText is a pane's name and title, as tmuxPaneNameFormat reports
// them, each through cleanPaneName.
type tmuxPaneText struct{ name, title string }

// listTmuxPaneNames reads every pane's name and title, by %N. nil where
// panes cannot be named (tmuxCanNamePanes) and on a failure: the panes show
// without names and titles.
func listTmuxPaneNames(ctx context.Context) map[string]tmuxPaneText {
	if !tmuxCanNamePanes(ctx) {
		return nil
	}
	// -u: without a UTF-8 locale tmux prints each multibyte character as
	// '_' and a newline as '_', and the lengths no longer match.
	out, err := tmuxCmd(ctx, "-u", "list-panes", "-a", "-F", tmuxPaneNameFormat).Output()
	if err != nil {
		return nil
	}
	host, _ := os.Hostname()
	return parseTmuxPaneNames(out, host)
}

// parseTmuxPaneNames reads tmuxPaneNameFormat output into the name and title
// of the panes that have one. A title that is host, tmux's own until the
// program sets one, names nothing and is dropped. It stops at the first entry
// it cannot read, keeping those before it.
func parseTmuxPaneNames(out []byte, host string) map[string]tmuxPaneText {
	texts := map[string]tmuxPaneText{}
	for b := out; len(b) > 0; {
		id, rest, ok := bytes.Cut(b, []byte(":"))
		if !ok || !tmuxPaneIDRe.Match(id) {
			break
		}
		name, rest, ok := cutSized(rest)
		if !ok {
			break
		}
		title, rest, ok := cutSized(rest)
		if !ok {
			break
		}
		t := tmuxPaneText{name: cleanPaneName(name), title: cleanPaneName(title)}
		if t.title == host {
			t.title = ""
		}
		if t != (tmuxPaneText{}) {
			texts[string(id)] = t
		}
		b = bytes.TrimPrefix(rest, []byte("\r"))
		if len(b) > 0 {
			if b[0] != '\n' {
				break
			}
			b = b[1:]
		}
	}
	return texts
}

// cutSized reads "<n>:<n bytes>" off the front of b.
func cutSized(b []byte) (string, []byte, bool) {
	n, rest, ok := bytes.Cut(b, []byte(":"))
	size, err := strconv.Atoi(string(n))
	if !ok || err != nil || !tmuxIndexRe.Match(n) || size > len(rest) {
		return "", nil, false
	}
	return string(rest[:size]), rest[size:], true
}

// attachTmuxPaneNames gives each pane listed with a %N its name and title.
func attachTmuxPaneNames(groups []tmuxGroup, texts map[string]tmuxPaneText) {
	if len(texts) == 0 {
		return
	}
	for gi := range groups {
		for ti := range groups[gi].Tabs {
			panes := groups[gi].Tabs[ti].Panes
			for pi := range panes {
				t := texts[panes[pi].ID]
				panes[pi].Name, panes[pi].Title = t.name, t.title
			}
		}
	}
}

// tmuxLivePID is a pane's first process, 0 once the pane is dead (kept after
// its program ended): its pid may be another process's by then.
const tmuxLivePID = "#{?pane_dead,0,#{pane_pid}}"

// tmuxPaneFormat is every pane of every session: its window, its index,
// whether it is the window's active one and its pid, then the command and the
// directory,
// each after its length in bytes (#{n:}). A directory can hold a newline or
// a ':', so the output is read by those lengths, never split into lines.
const tmuxPaneFormat = "#{session_id}:#{window_index}:#{pane_index}:#{pane_active}:" + tmuxLivePID + ":" +
	"#{n:pane_current_command}:#{pane_current_command}#{n:pane_current_path}:#{pane_current_path}"

// tmuxWindowKey names a window across sessions: psmux numbers panes per
// session, so a pane id (%N) is not one.
type tmuxWindowKey struct{ sessionID, index string }

// tmuxPaneProc is one pane's process, as tmuxPaneFormat reports it.
type tmuxPaneProc struct {
	index  int
	active bool
	pid    int // tmuxLivePID; 0 on psmux
	proc   ProcessInfo
}

// psmuxPaneFields is tmuxPaneFormat for psmux, which expands #{n:} to
// nothing: one pane a line, its fields split by '|'. A local Windows file
// name and an image name never hold '|', a line break or a control
// character, but a path the pane announced (OSC 7 from a remote host, which
// psmux percent-decodes, %0A included) can hold any of them, so the path
// comes last and keeps every '|' after the fifth, and each line starts with
// a nonce of the call (psmuxPaneFormat): a line break in a path cannot start
// a line of its own.
const psmuxPaneFields = "#{session_id}|#{window_index}|#{pane_index}|#{pane_active}|" +
	"#{pane_current_command}|#{pane_current_path}"

// psmuxPaneFormat is psmuxPaneFields led by nonce, which psmux copies as
// it is (text outside #{} is literal). nonce is hex, so it holds no '#',
// '%' (which would make psmux run strftime over the line) or '|'.
func psmuxPaneFormat(nonce string) string { return nonce + "|" + psmuxPaneFields }

// newPsmuxNonce returns 16 random hex digits; on the unlikely failure of the
// system's random source, the time, which the pane cannot know either when it
// printed its path.
func newPsmuxNonce() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

// tmuxPaneEntry is one pane of a list-panes reply, its fields unchecked
// beyond what reading them needed. w is set once its window was read.
type tmuxPaneEntry struct {
	w                      tmuxWindowKey
	idx, active, cmd, path string
	pid                    int
}

// tmuxPaneReader reads the entry at the start of b, returning what follows
// it; ok is false when the entry cannot be read.
type tmuxPaneReader func(b []byte) (e tmuxPaneEntry, rest []byte, ok bool)

// readTmuxPaneSized reads one tmuxPaneFormat entry.
func readTmuxPaneSized(b []byte) (e tmuxPaneEntry, rest []byte, ok bool) {
	field := func(b []byte) (string, []byte, bool) {
		i := bytes.IndexByte(b, ':')
		if i < 0 || i > 16 {
			return "", nil, false
		}
		return string(b[:i]), b[i+1:], true
	}
	sized := func(b []byte) (string, []byte, bool) {
		n, rest, ok := field(b)
		size, err := strconv.Atoi(n)
		if !ok || err != nil || size < 0 || size > len(rest) || !tmuxIndexRe.MatchString(n) {
			return "", nil, false
		}
		return string(rest[:size]), rest[size:], true
	}
	var sid, win string
	if sid, b, ok = field(b); !ok || !tmuxSessionIDRe.MatchString(sid) {
		return e, nil, false
	}
	if win, b, ok = field(b); !ok || !tmuxIndexRe.MatchString(win) {
		return e, nil, false
	}
	e.w = tmuxWindowKey{sid, win}
	if e.idx, b, ok = field(b); !ok {
		return e, nil, false
	}
	if e.active, b, ok = field(b); !ok {
		return e, nil, false
	}
	var pid string
	if pid, b, ok = field(b); !ok || !tmuxIndexRe.MatchString(pid) {
		return e, nil, false
	}
	e.pid, _ = strconv.Atoi(pid)
	if e.cmd, b, ok = sized(b); !ok {
		return e, nil, false
	}
	if e.path, b, ok = sized(b); !ok {
		return e, nil, false
	}
	b = bytes.TrimPrefix(b, []byte("\r"))
	if len(b) > 0 {
		if b[0] != '\n' {
			return e, nil, false
		}
		b = b[1:]
	}
	return e, b, true
}

// readPsmuxPaneLine returns the reader of psmuxPaneFormat(nonce) lines. A
// line starts with nonce and runs to the next line break followed by nonce,
// or to the end of the reply, so a line break in a path cannot start a pane
// of its own: it stays in that path, and a path holding a control character
// is dropped (the pane keeps its process). A line not led by nonce, of fewer
// than 6 fields, or with a control character before its path cannot be read.
func readPsmuxPaneLine(nonce string) tmuxPaneReader {
	lead := []byte(nonce + "|")
	next := append([]byte("\n"), lead...)
	return func(b []byte) (e tmuxPaneEntry, rest []byte, ok bool) {
		if !bytes.HasPrefix(b, lead) {
			return e, nil, false
		}
		line := b[len(lead):]
		if i := bytes.Index(line, next); i >= 0 {
			line, rest = line[:i], line[i+1:]
		} else {
			line = bytes.TrimSuffix(line, []byte("\n"))
		}
		line = bytes.TrimSuffix(line, []byte("\r"))
		f := strings.SplitN(string(line), "|", 6)
		if len(f) != 6 || !tmuxSessionIDRe.MatchString(f[0]) || !tmuxIndexRe.MatchString(f[1]) {
			return e, nil, false
		}
		e.w = tmuxWindowKey{f[0], f[1]}
		if slices.ContainsFunc(f[:5], hasControl) {
			return e, nil, false
		}
		e.idx, e.active, e.cmd, e.path = f[2], f[3], f[4], f[5]
		if hasControl(e.path) {
			e.path = ""
		}
		return e, rest, true
	}
}

// hasControl reports whether s holds a C0 control character or DEL.
func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(c rune) bool { return c < 0x20 || c == 0x7f })
}

// parseTmuxPanes reads tmuxPaneFormat output into each window's panes, in
// pane order (see collectTmuxPanes).
func parseTmuxPanes(out []byte) map[tmuxWindowKey][]tmuxPaneProc {
	return collectTmuxPanes(out, readTmuxPaneSized)
}

// parsePsmuxPanes reads psmuxPaneFormat(nonce) output, as parseTmuxPanes
// does.
func parsePsmuxPanes(out []byte, nonce string) map[tmuxWindowKey][]tmuxPaneProc {
	return collectTmuxPanes(out, readPsmuxPaneLine(nonce))
}

// collectTmuxPanes reads every entry with read into each window's panes, in
// pane order. It stops at the first entry it cannot read (a psmux that does
// not expand #{n:}, a length that does not match), keeping the windows
// before it but not the one it was in, which would be missing panes; a pane
// listed twice is dropped altogether.
func collectTmuxPanes(out []byte, read tmuxPaneReader) map[tmuxWindowKey][]tmuxPaneProc {
	type paneKey struct {
		w     tmuxWindowKey
		index int
	}
	seen := map[paneKey]int{}
	var order []paneKey
	procs := map[paneKey]tmuxPaneProc{}
	// broken is the window of the entry that could not be read: the one it
	// names, else (its window unreadable) the last one read, to be safe.
	var broken *tmuxWindowKey
	complete := false
	for b := out; ; {
		if len(b) == 0 {
			complete = true
			break
		}
		e, rest, ok := read(b)
		if e.w.sessionID != "" {
			broken = &e.w
		}
		if !ok || !tmuxIndexRe.MatchString(e.idx) || (e.active != "0" && e.active != "1") {
			break
		}
		b = rest
		n, _ := strconv.Atoi(e.idx)
		k := paneKey{e.w, n}
		if seen[k]++; seen[k] == 1 {
			order = append(order, k)
		}
		if name := processName(e.cmd); name != "" {
			procs[k] = tmuxPaneProc{index: n, active: e.active == "1", pid: e.pid, proc: ProcessInfo{Name: name, Cwd: processCwd(e.path)}}
		}
	}
	windows := map[tmuxWindowKey][]tmuxPaneProc{}
	for _, k := range order {
		if p, ok := procs[k]; ok && seen[k] == 1 {
			windows[k.w] = append(windows[k.w], p)
		}
	}
	if broken != nil && !complete {
		delete(windows, *broken)
	}
	for _, panes := range windows {
		sort.Slice(panes, func(i, j int) bool { return panes[i].index < panes[j].index })
	}
	return windows
}

const (
	// tmuxProcKeep is how long a window's last processes stand in for a
	// reply that lacks them (psmux sometimes prints nothing with exit 0).
	tmuxProcKeep = 10 * time.Second
	// tmuxProcLogEvery spaces out the log line of a failing list-panes.
	tmuxProcLogEvery = time.Minute
)

// tmuxProcs is the last processes read per window, and when.
var tmuxProcs struct {
	sync.Mutex
	windows map[tmuxWindowKey]tmuxProcWindow
	logged  time.Time
}

type tmuxProcWindow struct {
	panes []tmuxPaneProc
	at    time.Time
}

// tmuxPaneListing is the list-panes command of this server and the parser of
// its reply: psmux expands #{n:} to nothing, so it gets psmuxPaneFormat with
// a nonce of this call.
func tmuxPaneListing() ([]string, func([]byte) map[tmuxWindowKey][]tmuxPaneProc) {
	if tmuxIsPsmux {
		// psmux (Windows) is not known to take -u.
		nonce := newPsmuxNonce()
		return []string{"list-panes", "-a", "-F", psmuxPaneFormat(nonce)},
			func(out []byte) map[tmuxWindowKey][]tmuxPaneProc { return parsePsmuxPanes(out, nonce) }
	}
	// Without a UTF-8 locale (a service, env -i) tmux prints each multibyte
	// character as '_', and the lengths no longer match; -u makes it send
	// UTF-8 whatever the locale.
	return []string{"-u", "list-panes", "-a", "-F", tmuxPaneFormat}, parseTmuxPanes
}

// tmuxPaneProcesses lists every pane's process. A window missing from the
// reply keeps what was read for it in the last tmuxProcKeep, so names do not
// blink between polls; a failure never fails the snapshot.
func tmuxPaneProcesses(ctx context.Context) map[tmuxWindowKey][]tmuxPaneProc {
	args, parse := tmuxPaneListing()
	out, err := tmuxCmd(ctx, args...).Output()
	var got map[tmuxWindowKey][]tmuxPaneProc
	if err == nil {
		got = parse(out)
		fillTmuxFolders(got)
	}
	now := time.Now()
	tmuxProcs.Lock()
	defer tmuxProcs.Unlock()
	if err != nil && now.Sub(tmuxProcs.logged) >= tmuxProcLogEvery {
		tmuxProcs.logged = now
		log.Printf("tmux list-panes: %v", err)
	}
	if tmuxProcs.windows == nil {
		tmuxProcs.windows = map[tmuxWindowKey]tmuxProcWindow{}
	}
	for k, w := range tmuxProcs.windows {
		if now.Sub(w.at) >= tmuxProcKeep {
			delete(tmuxProcs.windows, k)
		}
	}
	for k, panes := range got {
		tmuxProcs.windows[k] = tmuxProcWindow{panes: panes, at: now}
	}
	all := make(map[tmuxWindowKey][]tmuxPaneProc, len(tmuxProcs.windows))
	for k, w := range tmuxProcs.windows {
		all[k] = w.panes
	}
	return all
}

// fillTmuxFolders gives each pane tmux told no folder for the one its
// foreground job works in, where that can be told (foregroundFolders).
func fillTmuxFolders(windows map[tmuxWindowKey][]tmuxPaneProc) {
	var pids []int
	for _, panes := range windows {
		for _, p := range panes {
			if p.proc.Cwd == "" && p.pid > 0 {
				pids = append(pids, p.pid)
			}
		}
	}
	if len(pids) == 0 {
		return
	}
	dirs := foregroundFolders(pids)
	for _, panes := range windows {
		for i, p := range panes {
			if p.proc.Cwd == "" {
				panes[i].proc.Cwd = processCwd(dirs[p.pid])
			}
		}
	}
}

// tmuxForegroundFolder is foregroundFolders for the pane id (%N) alone, ""
// when it tells none.
func tmuxForegroundFolder(ctx context.Context, id string) string {
	if tmuxIsPsmux {
		return ""
	}
	out, err := tmuxCmd(ctx, "display-message", "-p", "-t", id, "#{pane_id}:"+tmuxLivePID).Output()
	got, pid, _ := strings.Cut(strings.TrimSpace(string(out)), ":")
	if err != nil || got != id || !positivePID(pid) {
		return ""
	}
	n, _ := strconv.Atoi(pid)
	return foregroundFolders([]int{n})[n]
}

// tmuxFolderFormat is tmuxPaneFormat with whether the pane is dead (kept
// after its program ended) in place of active, and no command.
const tmuxFolderFormat = "#{session_id}:#{window_index}:#{pane_index}:#{pane_dead}:" + tmuxLivePID + ":" +
	"0:#{n:pane_current_path}:#{pane_current_path}"

// paneFolders reads the folder of every pane now, past what
// tmuxPaneProcesses keeps, in one reply: between two, a pane may end. A reply
// that failed, cannot be read to its end or does not tell the folder of a
// live pane (nor does foregroundFolders) is an error; a dead one has none. psmux may not know a pane's
// folder, which is left out there: Windows deletes no folder a process works
// in.
func (tmuxMux) paneFolders(ctx context.Context) ([]string, error) {
	args, read := []string{"-u", "list-panes", "-a", "-F", tmuxFolderFormat}, tmuxPaneReader(readTmuxPaneSized)
	if tmuxIsPsmux {
		nonce := newPsmuxNonce()
		args, read = []string{"list-panes", "-a", "-F", psmuxPaneFormat(nonce)}, readPsmuxPaneLine(nonce)
	}
	out, err := tmuxCmd(ctx, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("tmux list-panes: %w", err)
	}
	type unknown struct {
		at, pid int
		w       tmuxWindowKey
	}
	var dirs []string
	var ask []unknown
	for b := out; len(b) > 0; {
		e, rest, ok := read(b)
		if !ok {
			return nil, fmt.Errorf("tmux list-panes: unreadable after %d panes", len(dirs))
		}
		dir := processCwd(e.path)
		if dir == "" && !tmuxIsPsmux && e.active != "1" {
			ask = append(ask, unknown{at: len(dirs), pid: e.pid, w: e.w})
		}
		dirs, b = append(dirs, dir), rest
	}
	if len(ask) > 0 {
		pids := make([]int, len(ask))
		for i, u := range ask {
			pids[i] = u.pid
		}
		told := foregroundFolders(pids)
		for _, u := range ask {
			if dirs[u.at] = processCwd(told[u.pid]); dirs[u.at] == "" {
				return nil, fmt.Errorf("tmux list-panes: no folder for a live pane of %s:%s", u.w.sessionID, u.w.index)
			}
		}
	}
	if len(dirs) == 0 {
		return nil, errors.New("tmux list-panes: no pane")
	}
	return dirs, nil
}

// attachTmuxProcesses gives each pane its process, matched by pane index
// (a tab with its active pane only: the active one's), and the tab every
// pane's, in pane order.
func attachTmuxProcesses(groups []tmuxGroup, windows map[tmuxWindowKey][]tmuxPaneProc) {
	for gi := range groups {
		g := &groups[gi]
		for ti := range g.Tabs {
			procs := windows[tmuxWindowKey{g.sessionID, g.windowIdx[ti]}]
			if len(procs) == 0 {
				continue
			}
			tab := &g.Tabs[ti]
			tab.Processes = make([]ProcessInfo, len(procs))
			for i, p := range procs {
				tab.Processes[i] = p.proc
				for pi, info := range g.panes[ti] {
					if info.index == p.index || info.index < 0 && p.active {
						proc := p.proc
						proc.Name = agentProcessName(proc.Name, tab.Panes[pi].Agent)
						tab.Panes[pi].Process = &proc
						tab.Processes[i] = proc
					}
				}
			}
		}
	}
}

// SelectTab switches its session's current window, so every client attached
// to that session follows. A pane id (%N) also gives that pane the focus in
// its window: the focus is tmux's, shared with every client.
func (tmuxMux) SelectTab(ctx context.Context, tabID string) error {
	ref, ok := parseTmuxPaneID(tabID)
	if !ok {
		return inputError("invalid tab id")
	}
	if ref.paneID != "" {
		if err := tmuxPaneRun(ctx, "select-window", "-t", ref.paneID); err != nil {
			return err
		}
		return tmuxPaneRun(ctx, "select-pane", "-t", ref.paneID)
	}
	w := ref.win
	// psmux answers select-window on a missing window with exit 0, so Attach
	// would show the session's current window instead: ask for it first.
	if tmuxIsPsmux {
		out, err := tmuxCmd(ctx, "display-message", "-p", "-t", w.target(),
			"#{session_id}:#{window_index}:#{session_name}").Output()
		parts := strings.SplitN(strings.TrimRight(string(out), "\r\n"), ":", 3)
		if err != nil || len(parts) != 3 || !w.matches(parts[0], parts[2], parts[1]) {
			return inputError("unknown tab")
		}
	}
	return tmuxCmd(ctx, "select-window", "-t", w.target()).Run()
}

// NewTab opens a window in a group: the default session when groupID is
// empty.
func (tmuxMux) NewTab(ctx context.Context, groupID, name string) (string, error) {
	session, ok := parseTmuxGroupID(groupID)
	if !ok {
		return "", inputError("unknown group")
	}
	isDefault := session == defaultSessionTarget()
	// The ':' makes the target a session: without it tmux first looks for a
	// window of that name in the current session.
	args := []string{"new-window", "-t", session + ":"}
	// Without -c, tmux starts a window asked for by a client that is not
	// attached (Termote) in that client's own folder; an attached client's
	// opens in the session's start folder, which tmux expands here. psmux is
	// left as it was: nothing tells how its new-window takes the folder.
	if !tmuxIsPsmux {
		args = append(args, "-c", "#{session_path}")
	}
	args = append(args, "-P", "-F", "#{session_id}:#{window_index}:#{session_name}")
	if name != "" {
		if !validTmuxName(name) {
			return "", inputError("invalid tab name")
		}
		args = append(args, "-n", tmuxLiteral(name))
	}
	out, err := tmuxCmd(ctx, args...).Output()
	// A client may create a tab before anything asked for a snapshot (a
	// script right after install): create the session and retry, as Snapshot
	// does. Only on failure, since every psmux call costs ~100ms.
	if err != nil && isDefault && ensureSession(ctx) {
		out, err = tmuxCmd(ctx, args...).Output()
	}
	if err != nil {
		if !isDefault && tmuxMissing(err) {
			return "", inputError("unknown group")
		}
		return "", err
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), ":", 3)
	if len(parts) != 3 || !tmuxIndexRe.MatchString(parts[1]) || (!isDefault && parts[0] != session) {
		return "", fmt.Errorf("new-window printed %q", out)
	}
	// "$N" may name the default session too; its tabs keep bare ids.
	return formatTmuxID(parts[0], parts[2] == tmuxSession, parts[1]), nil
}

// tmuxMissing reports whether a tmux command failed because its target
// session or window does not exist.
func tmuxMissing(err error) bool {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return false
	}
	msg := string(ee.Stderr)
	return strings.Contains(msg, "can't find session") || strings.Contains(msg, "can't find window")
}

// CloseTab kills a window. With a key, only the window that key names, and
// only while it still has the index the id names (see keyedTarget).
func (tmuxMux) CloseTab(ctx context.Context, tabID, key string) error {
	w, ok := parseTmuxID(tabID)
	if !ok {
		return inputError("invalid tab id")
	}
	target, err := keyedTarget(ctx, w, tabID, key)
	if err != nil {
		return err
	}
	return tmuxCmd(ctx, "kill-window", "-t", target).Run()
}

func (tmuxMux) RenameTab(ctx context.Context, tabID, name, key string) error {
	w, ok := parseTmuxID(tabID)
	if !ok {
		return inputError("invalid tab id")
	}
	if name == "" {
		return inputError("name is required")
	}
	if !validTmuxName(name) {
		return inputError("invalid tab name")
	}
	target, err := keyedTarget(ctx, w, tabID, key)
	if err != nil {
		return err
	}
	return tmuxCmd(ctx, "rename-window", "-t", target, tmuxLiteral(name)).Run()
}

// keyedTarget is the target of a close or rename. Without a key it is the
// window at the id's index, as before keys. With one (a window id, @N) the
// window must still sit at that index, else errTabChanged (a move or
// renumber-windows shifted it, and the id now names another window); the
// command then targets @N, so a shift right after the check still reaches
// the window confirmed. psmux without window ids keys a tab by its id.
func keyedTarget(ctx context.Context, w tmuxWindow, tabID, key string) (string, error) {
	switch {
	case key == "":
		return w.target(), nil
	case key == tabID && tmuxIsPsmux:
		return w.target(), nil
	case !tmuxWindowIDRe.MatchString(key):
		return "", errInvalidTabID
	}
	wins, err := tmuxSessionWindows(ctx, w.session)
	if err != nil {
		return "", err
	}
	for _, win := range wins {
		if win.index == w.index {
			if win.id != key {
				return "", errTabChanged
			}
			if tmuxIsPsmux {
				return w.target(), nil
			}
			return key, nil
		}
	}
	return "", errTabChanged
}

// tmuxSessionWindow is one window of list-windows on one session.
type tmuxSessionWindow struct {
	index, id, sessionID, sessionName string
	active                            bool
}

// tmuxSessionWindows lists one session's windows in index order (tmux's
// own). A missing session is errUnknownTab.
func tmuxSessionWindows(ctx context.Context, session string) ([]tmuxSessionWindow, error) {
	out, err := tmuxCmd(ctx, "list-windows", "-t", session, "-F",
		"#{window_index}:#{window_active}:#{window_id}:#{session_id}:#{session_name}").Output()
	if err != nil {
		if tmuxMissing(err) {
			return nil, errUnknownTab
		}
		return nil, err
	}
	var wins []tmuxSessionWindow
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		p := strings.SplitN(strings.TrimRight(line, "\r"), ":", 5)
		if len(p) != 5 || !tmuxIndexRe.MatchString(p[0]) {
			continue
		}
		wins = append(wins, tmuxSessionWindow{index: p[0], active: p[1] == "1", id: p[2], sessionID: p[3], sessionName: p[4]})
	}
	return wins, nil
}

// MoveTab moves a window to position index among its session's windows
// with one move-window: -b before the window now at index when moving up,
// -a after it when moving down. tmux shifts only the run of windows from
// there to the first free index, so the window's index, and those of the
// run, change; it is found again by its window id. -d keeps the current
// window current when another one moves; the current one moves without it,
// which keeps it current.
func (tmuxMux) MoveTab(ctx context.Context, tabID string, index int) (string, error) {
	if !tmuxCanReorder(ctx) {
		return "", errUnsupported
	}
	w, ok := parseTmuxID(tabID)
	if !ok {
		return "", errInvalidTabID
	}
	wins, err := tmuxSessionWindows(ctx, w.session)
	if err != nil {
		return "", err
	}
	src := slices.IndexFunc(wins, func(x tmuxSessionWindow) bool { return x.index == w.index })
	switch {
	case src < 0 || !w.matches(wins[src].sessionID, wins[src].sessionName, w.index):
		return "", errUnknownTab
	case index >= len(wins):
		return "", errInvalidIndex
	case index == src:
		return tabID, nil
	}
	dst := tmuxWindow{session: w.session, sessionID: w.sessionID, index: wins[index].index}
	key := wins[src].id
	args := []string{"move-window"}
	if !wins[src].active {
		args = append(args, "-d")
	}
	if index < src {
		args = append(args, "-b")
	} else {
		args = append(args, "-a")
	}
	args = append(args, "-s", w.target(), "-t", dst.target())
	if _, err := tmuxCmd(ctx, args...).Output(); err != nil {
		var ee *exec.ExitError
		switch {
		case tmuxMissing(err):
			return "", errInvalidIndex
		case errors.As(err, &ee) && (strings.Contains(string(ee.Stderr), "unknown flag") ||
			strings.Contains(string(ee.Stderr), "usage:")):
			return "", errUnsupported
		}
		return "", err
	}
	after, err := tmuxSessionWindows(ctx, w.session)
	if err != nil {
		return "", err
	}
	for _, x := range after {
		if x.id == key {
			moved := tmuxWindow{session: w.session, sessionID: w.sessionID, index: x.index}
			if !moved.matches(x.sessionID, x.sessionName, x.index) {
				break
			}
			return formatTmuxID(x.sessionID, x.sessionName == tmuxSession, x.index), nil
		}
	}
	return "", fmt.Errorf("move-window: window %s not found after the move", key)
}

// MoveGroup is not offered: tmux has no session order.
func (tmuxMux) MoveGroup(context.Context, string, int) error { return errUnsupported }

// validTmuxGroupName accepts the name of a new session: a valid name with
// none of the characters tmux reads in a target (":", ".", a pattern's "*?["),
// not starting with "=" (an exact-name target), and no "\", which tmux stores
// escaped ("\\"), so the session would not get the name asked for. Sessions
// that exist are addressed by id, so this binds only names Termote gives.
func validTmuxGroupName(name string) bool {
	return validTmuxName(name) && !strings.ContainsAny(name, ":.*?[\\") &&
		!strings.HasPrefix(name, "=") && !(tmuxIsPsmux && strings.Contains(name, "#"))
}

// tmuxSessionInfo is one line of list-sessions.
type tmuxSessionInfo struct{ id, name string }

// listTmuxSessions lists every session by id and exact name.
func listTmuxSessions(ctx context.Context) ([]tmuxSessionInfo, error) {
	out, err := tmuxCmd(ctx, "list-sessions", "-F", "#{session_id}:#{session_name}").Output()
	if err != nil {
		return nil, err
	}
	var list []tmuxSessionInfo
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		id, name, ok := strings.Cut(strings.TrimRight(line, "\r"), ":")
		if ok && tmuxSessionIDRe.MatchString(id) {
			list = append(list, tmuxSessionInfo{id, name})
		}
	}
	return list, nil
}

// findTmuxGroup returns the session a group id names, compared exactly: by
// name for the default session, by id for any other; and every session.
func findTmuxGroup(ctx context.Context, groupID string) (tmuxSessionInfo, []tmuxSessionInfo, error) {
	if groupID == "" {
		return tmuxSessionInfo{}, nil, errInvalidGroupID
	}
	if _, ok := parseTmuxGroupID(groupID); !ok {
		return tmuxSessionInfo{}, nil, errInvalidGroupID
	}
	list, err := listTmuxSessions(ctx)
	if err != nil {
		return tmuxSessionInfo{}, nil, err
	}
	for _, s := range list {
		if groupID == tmuxSession && s.name == tmuxSession || s.id == groupID {
			return s, list, nil
		}
	}
	return tmuxSessionInfo{}, nil, errUnknownGroup
}

// tmuxRun runs a group command, telling a missing session (gone between the
// check and the command) and a taken name from other failures.
func tmuxRun(ctx context.Context, args ...string) error {
	_, err := tmuxCmd(ctx, args...).Output()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return nil
	case tmuxMissing(err):
		return errUnknownGroup
	case errors.As(err, &ee) && strings.Contains(string(ee.Stderr), "duplicate session"):
		return errGroupExists
	}
	return err
}

// NewGroup starts a detached session named name in cwd and returns its id.
// Both go through tmuxLiteral, and the session's name and start directory are
// read back: a tmux that expanded either anyway loses the session again.
func (tmuxMux) NewGroup(ctx context.Context, name, cwd string) (string, error) {
	if !validTmuxGroupName(name) {
		return "", errInvalidGroupName
	}
	if tmuxIsPsmux && strings.Contains(cwd, "#") {
		return "", errInvalidCwd
	}
	list, err := listTmuxSessions(ctx)
	if err != nil && !tmuxNoServer(err) {
		return "", err
	}
	for _, s := range list {
		if s.name == name {
			return "", errGroupExists
		}
	}
	args := []string{"new-session", "-d", "-s", tmuxLiteral(name), "-P", "-F", "#{session_id}"}
	if cwd != "" {
		args = append(args, "-c", tmuxLiteral(cwd))
	}
	cmd := tmuxCmd(ctx, args...)
	cmd.Env = terminalEnv()
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) && strings.Contains(string(ee.Stderr), "duplicate session") {
		return "", errGroupExists
	}
	if err != nil {
		return "", err
	}
	sid := strings.TrimSpace(string(out))
	if !tmuxSessionIDRe.MatchString(sid) {
		return "", fmt.Errorf("new-session printed %q", out)
	}
	got, err := tmuxCmd(ctx, "display-message", "-p", "-t", sid, "#{session_id}:#{session_path}").Output()
	gotID, gotPath, _ := strings.Cut(strings.TrimRight(string(got), "\r\n"), ":")
	gotName := ""
	if list, lerr := listTmuxSessions(ctx); lerr == nil {
		for _, s := range list {
			if s.id == sid {
				gotName = s.name
			}
		}
	}
	if err != nil || gotID != sid || gotName != name || cwd != "" && gotPath != cwd {
		tmuxCmd(context.WithoutCancel(ctx), "kill-session", "-t", sid).Run()
		return "", fmt.Errorf("new session %s came out as %q in %q, want %q in %q", sid, gotName, gotPath, name, cwd)
	}
	return sid, nil
}

// tmuxNoServer reports whether a command failed because no tmux server is
// running yet (the first session starts it).
func tmuxNoServer(err error) bool {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return false
	}
	msg := string(ee.Stderr)
	return strings.Contains(msg, "no server running") || strings.Contains(msg, "error connecting to")
}

// CloseGroup ends a session and everything running in it. The default one
// may be closed too: the next snapshot starts it again, empty.
func (tmuxMux) CloseGroup(ctx context.Context, groupID string) error {
	s, _, err := findTmuxGroup(ctx, groupID)
	if err != nil {
		return err
	}
	return tmuxRun(ctx, "kill-session", "-t", s.id)
}

// RenameGroup renames a session other than the default one: renaming that
// would make the next snapshot start a new, empty one under its name.
func (tmuxMux) RenameGroup(ctx context.Context, groupID, name string) error {
	s, list, err := findTmuxGroup(ctx, groupID)
	if err != nil {
		return err
	}
	if s.name == tmuxSession {
		return errDefaultSession
	}
	if !validTmuxGroupName(name) {
		return errInvalidGroupName
	}
	if s.name == name {
		return nil
	}
	for _, o := range list {
		if o.name == name {
			return errGroupExists
		}
	}
	return tmuxRun(ctx, "rename-session", "-t", s.id, tmuxLiteral(name))
}

// tmuxPaneRun runs a command on one pane (%N), a missing pane being a client
// mistake.
func tmuxPaneRun(ctx context.Context, args ...string) error {
	_, err := tmuxPaneOutput(ctx, args...)
	return err
}

// tmuxPaneOutput is tmuxPaneRun with the command's output.
func tmuxPaneOutput(ctx context.Context, args ...string) (string, error) {
	out, err := tmuxCmd(ctx, args...).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch stderr := string(ee.Stderr); {
		case strings.Contains(stderr, "can't find pane"), strings.Contains(stderr, "no such pane"):
			return "", errUnknownPane
		case strings.Contains(stderr, "no space for new pane"):
			return "", errNoRoom
		}
	}
	return string(out), err
}

// tmuxPaneInfoFormat is what resolveTmuxPane reads of a pane: the session
// name goes last, though tmux turns a ':' in it into '_'.
const tmuxPaneInfoFormat = "#{session_id}:#{window_index}:#{pane_id}:#{window_panes}:" +
	"#{window_zoomed_flag}:#{pane_active}:#{session_name}"

// tmuxResolvedPane is a pane as tmux reports it now.
type tmuxResolvedPane struct {
	sessionID, index, paneID string
	// panes is how many panes its window has.
	panes int
	// zoomed: its window is zoomed (on its active pane); active: it is
	// its window's active pane.
	zoomed, active bool
}

// resolveTmuxPane reads the pane ref names, checked against tmux's reply.
func resolveTmuxPane(ctx context.Context, ref tmuxPaneRef) (tmuxResolvedPane, error) {
	out, err := tmuxCmd(ctx, "display-message", "-p", "-t", ref.target(), tmuxPaneInfoFormat).Output()
	f := strings.SplitN(strings.TrimRight(string(out), "\r\n"), ":", 7)
	if err != nil || len(f) != 7 || !ref.matches(f[0], f[6], f[1], f[2]) || !tmuxPaneIDRe.MatchString(f[2]) {
		return tmuxResolvedPane{}, errUnknownPane
	}
	n, _ := strconv.Atoi(f[3])
	return tmuxResolvedPane{sessionID: f[0], index: f[1], paneID: f[2], panes: n, zoomed: f[4] == "1", active: f[5] == "1"}, nil
}

// ClosePane kills one pane, never its window's last: that closes the tab,
// which CloseTab does. A tab id closes the window's active pane. Not on
// psmux, whose pane ids are not unique.
func (tmuxMux) ClosePane(ctx context.Context, paneID string) error {
	if tmuxIsPsmux {
		return errUnsupported
	}
	ref, ok := parseTmuxPaneID(paneID)
	if !ok {
		return inputError("invalid pane id")
	}
	p, err := resolveTmuxPane(ctx, ref)
	if err != nil {
		return err
	}
	if p.panes < 2 {
		return errLastPane
	}
	return tmuxPaneRun(ctx, "kill-pane", "-t", p.paneID)
}

// tmuxPaneNameOption is the pane option a pane's name is kept in: a pane's
// title (select-pane -T) is overwritten by what runs in it (OSC 2).
const tmuxPaneNameOption = "@termote-name"

// RenamePane keeps the name in the pane's tmuxPaneNameOption, or unsets it.
// Without -F, set-option stores the value verbatim (no format expansion),
// so the name does not go through tmuxLiteral, which would double its '#'.
// A tab id names the window's active pane. Not on psmux, nor before tmux
// 3.0 (no pane options).
func (tmuxMux) RenamePane(ctx context.Context, paneID, name string) error {
	if !tmuxCanNamePanes(ctx) {
		return errUnsupported
	}
	ref, ok := parseTmuxPaneID(paneID)
	if !ok {
		return inputError("invalid pane id")
	}
	p, err := resolveTmuxPane(ctx, ref)
	if err != nil {
		return err
	}
	if name == "" {
		return tmuxPaneRun(ctx, "set-option", "-p", "-u", "-t", p.paneID, tmuxPaneNameOption)
	}
	return tmuxPaneRun(ctx, "set-option", "-p", "-t", p.paneID, tmuxPaneNameOption, name)
}

// layoutPane reads the pane a layout action names. Not on psmux, whose pane
// ids are not unique.
func layoutPane(ctx context.Context, paneID string) (tmuxResolvedPane, error) {
	if tmuxIsPsmux {
		return tmuxResolvedPane{}, errPaneLayoutUnsupported
	}
	ref, ok := parseTmuxPaneID(paneID)
	if !ok {
		return tmuxResolvedPane{}, inputError("invalid pane id")
	}
	return resolveTmuxPane(ctx, ref)
}

// SplitPane opens a pane beside or under paneID with split-window -d, which
// leaves the focus where it is, and returns its %N. Without cwd it starts in
// paneID's directory (#{pane_current_path}, which tmux expands); a cwd goes
// through tmuxLiteral, so tmux expands nothing in it, and so does the folder
// of the pane's foreground job where tmux may tell none (macOS): it would
// open the pane in Termote's own.
func (tmuxMux) SplitPane(ctx context.Context, paneID string, dir SplitDir, cwd string) (string, error) {
	p, err := layoutPane(ctx, paneID)
	if err != nil {
		return "", err
	}
	flag := "-h"
	if dir == SplitDown {
		flag = "-v"
	}
	start := "#{pane_current_path}"
	if cwd == "" && runtime.GOOS == "darwin" {
		cwd = tmuxForegroundFolder(ctx, p.paneID)
	}
	if cwd != "" {
		start = tmuxLiteral(cwd)
	}
	out, err := tmuxPaneOutput(ctx, "split-window", "-d", flag, "-t", p.paneID, "-c", start, "-P", "-F", "#{pane_id}")
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(out)
	if !tmuxPaneIDRe.MatchString(id) {
		return "", fmt.Errorf("split-window printed %q", out)
	}
	return id, nil
}

// ZoomPane zooms paneID with resize-pane -Z, which flips the window's zoom.
// A pane counts as zoomed when its window is zoomed and it is the active
// pane (the one shown). Zooming another pane of a zoomed window unzooms it
// first; zooming makes the pane active, for every client.
func (tmuxMux) ZoomPane(ctx context.Context, paneID string, mode ZoomMode) error {
	p, err := layoutPane(ctx, paneID)
	if err != nil {
		return err
	}
	zoomed := p.zoomed && p.active
	want := mode == ZoomOn || mode == ZoomToggle && !zoomed
	if want == zoomed {
		return nil
	}
	if p.zoomed {
		if err := tmuxPaneRun(ctx, "resize-pane", "-Z", "-t", p.paneID); err != nil || zoomed {
			return err
		}
	}
	return tmuxPaneRun(ctx, "resize-pane", "-Z", "-t", p.paneID)
}

// SwapPane swaps paneID with the pane before or after it in pane order.
// tmux's own -U/-D wrap around and move the focus, so the neighbour is found
// here, swap-pane -d swaps the two, and the pane that had the focus gets it
// back.
func (tmuxMux) SwapPane(ctx context.Context, paneID string, dir SwapDir) error {
	p, err := layoutPane(ctx, paneID)
	if err != nil {
		return err
	}
	out, err := tmuxPaneOutput(ctx, "list-panes", "-t", p.paneID, "-F", "#{pane_id}:#{pane_active}")
	if err != nil {
		return err
	}
	var ids []string
	active := ""
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		id, flag, _ := strings.Cut(strings.TrimRight(line, "\r"), ":")
		if !tmuxPaneIDRe.MatchString(id) {
			return fmt.Errorf("list-panes printed %q", out)
		}
		ids = append(ids, id)
		if flag == "1" {
			active = id
		}
	}
	target, err := swapNeighbor(ids, p.paneID, dir)
	if err != nil {
		return err
	}
	if err := tmuxPaneRun(ctx, "swap-pane", "-d", "-s", p.paneID, "-t", target); err != nil {
		return err
	}
	if active == "" {
		return nil
	}
	return tmuxPaneRun(ctx, "select-pane", "-t", active)
}

// ResizePane moves paneID's edge amount cells with resize-pane.
func (tmuxMux) ResizePane(ctx context.Context, paneID string, dir ResizeDir, amount int) error {
	p, err := layoutPane(ctx, paneID)
	if err != nil {
		return err
	}
	flag := map[ResizeDir]string{ResizeLeft: "-L", ResizeRight: "-R", ResizeUp: "-U", ResizeDown: "-D"}[dir]
	return tmuxPaneRun(ctx, "resize-pane", "-t", p.paneID, flag, strconv.Itoa(amount))
}

// Scroll is not offered: tmux history is scrolled in copy mode.
func (tmuxMux) Scroll(context.Context, string, int) error { return errUnsupported }

// ReadText captures the window's active pane: -J joins wrapped rows, -S
// starts lines rows into the history; without -e no escape sequence is
// written. The target is exact ("=" before the index), so a missing window
// fails instead of capturing another. Not on psmux: it never matches a
// window exactly, and its capture-pane flags are unchecked. more compares
// the pane's history rows with lines: -S counts rows, not joined lines.
func (tmuxMux) ReadText(ctx context.Context, paneID string, lines int, w io.Writer) (bool, error) {
	if tmuxIsPsmux {
		return false, errUnsupported
	}
	win, ok := parseTmuxPaneID(paneID)
	if !ok {
		return false, inputError("invalid pane id")
	}
	out, err := tmuxCmd(ctx, "display-message", "-p", "-t", win.target(), "#{history_size}").Output()
	if err != nil {
		if tmuxMissing(err) {
			return false, errUnknownPane
		}
		return false, fmt.Errorf("history size: %w", err)
	}
	history, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	cmd := tmuxCmd(ctx, "capture-pane", "-p", "-J", "-S", "-"+strconv.Itoa(lines), "-t", win.target())
	cmd.Stdout = w
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), "can't find") {
			return false, errUnknownPane
		}
		return false, fmt.Errorf("capture-pane: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return history > lines, nil
}

// ReadCursor reads the cursor's cell and the visible screen in one tmux
// call (display-message, then capture-pane, chained with ";" as argv), so
// tmux answers both from the same moment. No -e, no -J: the rows as the
// screen shows them. pane_in_mode: a pane in copy mode (or another mode)
// takes keys as that mode's commands, not the shell's. Not on psmux.
func (tmuxMux) ReadCursor(ctx context.Context, paneID string) (paneCursor, error) {
	if tmuxIsPsmux {
		return paneCursor{}, errUnsupported
	}
	p, ok := parseTmuxPaneID(paneID)
	if !ok {
		return paneCursor{}, inputError("invalid pane id")
	}
	cmd := tmuxCmd(ctx, "display-message", "-p", "-t", p.target(), "#{cursor_x} #{cursor_y} #{pane_in_mode}", ";", "capture-pane", "-p", "-t", p.target())
	out := &tailBuffer{max: maxCursorScreen}
	cmd.Stdout = out
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), "can't find") {
			return paneCursor{}, errUnknownPane
		}
		return paneCursor{}, fmt.Errorf("cursor: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if out.dropped || len(out.buf) > maxCursorScreen {
		return paneCursor{}, errors.New("cursor: screen too large")
	}
	head, screen, _ := strings.Cut(string(out.buf), "\n")
	var c paneCursor
	// A pane gone answers nothing: no cursor
	var mode int
	if n, err := fmt.Sscanf(head, "%d %d %d", &c.Col, &c.Row, &mode); n != 3 || err != nil {
		return paneCursor{}, fmt.Errorf("cursor: %q", head)
	}
	c.inMode = mode != 0
	c.rows = strings.Split(strings.TrimSuffix(screen, "\n"), "\n")
	return c, nil
}

// SendKeys passes keys as one tmux send-keys argument, so key names such as
// "Enter" or "C-c" are interpreted by tmux.
func (tmuxMux) SendKeys(ctx context.Context, paneID, keys string) error {
	w, ok := parseTmuxPaneID(paneID)
	if !ok {
		return inputError("invalid pane id")
	}
	if strings.HasPrefix(keys, "-") {
		return inputError("keys must not start with '-'")
	}
	return tmuxPaneRun(ctx, "send-keys", "-t", w.target(), keys)
}

// Attach makes paneID's window its session's current one (and a pane id the
// pane with focus), then attaches a new tmux client to that session. Every
// client of a session shares its current window and the window follows the
// most recently active client's size.
func (m tmuxMux) Attach(ctx context.Context, paneID string, size Size) (TermStream, error) {
	if err := m.SelectTab(ctx, paneID); err != nil {
		return nil, err
	}
	session, err := tmuxPaneSession(ctx, paneID)
	if err != nil {
		return nil, err
	}
	return startTmuxTerminal(tmuxAttachArgv(session), size)
}

// tmuxPaneSession is the exact target of the session paneID is in: a pane
// id (%N) names none, so tmux is asked.
func tmuxPaneSession(ctx context.Context, paneID string) (string, error) {
	ref, ok := parseTmuxPaneID(paneID)
	if !ok {
		return "", inputError("invalid tab id")
	}
	if ref.paneID == "" {
		return ref.win.session, nil
	}
	p, err := resolveTmuxPane(ctx, ref)
	if err != nil {
		return "", err
	}
	return p.sessionID, nil
}

// CanView: a read-only client needs tmux 3.2 (before it, -r keeps resizing
// the window to the client); psmux's -r is unchecked.
func (tmuxMux) CanView(ctx context.Context) bool { return tmuxServerFrom32(ctx) }

// AttachView attaches a read-only client to paneID's session, without
// selecting paneID: the client sees the session's current window, which the
// stream checked paneID to be.
func (tmuxMux) AttachView(ctx context.Context, paneID string, size Size) (TermStream, error) {
	session, err := tmuxPaneSession(ctx, paneID)
	if err != nil {
		return nil, err
	}
	return startTmuxTerminal(tmuxViewAttachArgv(session), size)
}

// agentLookupWait bounds how long a snapshot waits for agent lookups, which
// read files in each agent's config dir (possibly a network mount).
const agentLookupWait = 300 * time.Millisecond

type agentPane struct {
	group, tab, pane int
	paneID, panePID  string
}

// lastAgents is each pane's agent as the newest finished lookup found it
// (seq: the order lookups started in, so an older one finishing late never
// replaces a newer one's result).
var lastAgents = struct {
	sync.Mutex
	next, seq uint64
	panes     map[string]AgentInfo
}{panes: map[string]AgentInfo{}}

// tmuxAgentFind finds the agent under a pane's process, for the snapshot and
// right now; tests replace it.
var tmuxAgentFind = struct {
	listed func(paneID string, pid int) (AgentSession, bool)
	now    func(pid int) (AgentSession, bool)
}{findAgentOrStarting, findClaudeSessionNow}

// lookupAgents finds the agent of each pane. A snapshot that would wait past
// agentLookupWait is answered with the agents the last finished lookup
// found, never with none: a pane without an agent forgets its status (push,
// notifications). The lookup keeps running and fills the caches for the
// next one.
func lookupAgents(ctx context.Context, panes []agentPane) []*AgentInfo {
	// An agent still starting is reported too: the Chat is offered while it
	// shows a trust dialog.
	return lookupAgentsWith(ctx, panes, func(p agentPane) (AgentSession, bool) {
		return tmuxPaneAgentWith(p.paneID, p.panePID, tmuxAgentFind.listed)
	})
}

// lookupAgentsWith is lookupAgents with the backend's lookup of one pane
// (tmux: its %N and shell pid; Zellij: its shell found through the server).
func lookupAgentsWith(ctx context.Context, panes []agentPane, find func(agentPane) (AgentSession, bool)) []*AgentInfo {
	lastAgents.Lock()
	lastAgents.next++
	seq := lastAgents.next
	lastAgents.Unlock()
	done := make(chan []*AgentInfo, 1)
	go func() {
		out := make([]*AgentInfo, len(panes))
		found := map[string]AgentInfo{}
		for i, p := range panes {
			if s, ok := find(p); ok {
				out[i] = &AgentInfo{Name: s.Agent, Status: s.Status, sessionID: s.ID}
				found[p.paneID] = *out[i]
			}
		}
		lastAgents.Lock()
		if seq > lastAgents.seq {
			lastAgents.seq, lastAgents.panes = seq, found
		}
		lastAgents.Unlock()
		done <- out
	}()
	select {
	case out := <-done:
		return out
	case <-ctx.Done():
	case <-time.After(agentLookupWait):
	}
	log.Printf("snapshot: agent lookup took longer than %s, skipped", agentLookupWait)
	out := make([]*AgentInfo, len(panes))
	lastAgents.Lock()
	defer lastAgents.Unlock()
	for i, p := range panes {
		if a, ok := lastAgents.panes[p.paneID]; ok {
			out[i] = &a
		}
	}
	return out
}

// tmuxPaneIDRe matches tmux's own pane id, which never starts with '-'.
var tmuxPaneIDRe = regexp.MustCompile(`^%[0-9]+$`)

// tmuxPaneAgent finds the Claude Code session under a pane's process.
func tmuxPaneAgent(paneID, panePID string) (AgentSession, bool) {
	return tmuxPaneAgentWith(paneID, panePID, findClaudeSession)
}

func tmuxPaneAgentWith(paneID, panePID string, find func(string, int) (AgentSession, bool)) (AgentSession, bool) {
	pid, err := strconv.Atoi(panePID)
	if !tmuxPaneIDRe.MatchString(paneID) || err != nil {
		return AgentSession{}, false
	}
	s, ok := find(paneID, pid)
	s.Target = paneID
	return s, ok
}

// AgentSession reports the agent session of a window's active pane. It asks
// tmux for that one pane instead of listing every window. tmux answers a
// target that does not exist with the current window (or nothing) instead of
// an error, so the session and window index in the reply must be the ones
// asked for.
func (tmuxMux) AgentSession(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return tmuxAgentSession(ctx, paneID, findClaudeSession)
}

// AgentSessionNow is AgentSession with a fresh process walk: the window's
// active pane, its process tree and the session file as they are now, plus
// whether the pane is in copy mode.
func (tmuxMux) AgentSessionNow(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return tmuxAgentSession(ctx, paneID, func(_ string, pid int) (AgentSession, bool) { return tmuxAgentFind.now(pid) })
}

// StartingAgent reports the agent starting in a window's active pane, its
// process found while its session is not known yet (findStartingSession).
func (tmuxMux) StartingAgent(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return tmuxAgentSession(ctx, paneID, findStartingSession)
}

// StartingAgentNow is StartingAgent with a fresh process walk.
func (tmuxMux) StartingAgentNow(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return tmuxAgentSession(ctx, paneID, func(_ string, pid int) (AgentSession, bool) { return findStartingSessionNow(pid) })
}

func tmuxAgentSession(ctx context.Context, paneID string, find func(string, int) (AgentSession, bool)) (AgentSession, bool, error) {
	w, ok := parseTmuxPaneID(paneID)
	if !ok {
		return AgentSession{}, false, inputError("invalid pane id")
	}
	out, err := tmuxCmd(ctx, "display-message", "-p", "-t", w.target(),
		"#{session_id}:#{window_index}:#{pane_in_mode}:#{pane_id}:#{pane_pid}:#{session_name}").Output()
	parts := strings.SplitN(strings.TrimRight(string(out), "\r\n"), ":", 6)
	if err != nil || len(parts) != 6 || !w.matches(parts[0], parts[5], parts[1], parts[3]) {
		return AgentSession{}, false, errUnknownPane
	}
	s, ok := tmuxPaneAgentWith(parts[3], parts[4], find)
	s.InMode = parts[2] == "1"
	if ok {
		s.Target = agentTarget(parts[0], parts[1], s.Target)
	}
	return s, ok, nil
}

// PaneDir reports the working directory of a window's active pane. As in
// tmuxAgentSession, the session and window index in the reply must be the
// ones asked for: tmux would otherwise answer with another window. The path
// goes last so a ':' in it is kept; a session name has none (tmux turns it
// into '_', psmux refuses it). The path is the foreground process's working
// directory, verbatim (psmux too: pwsh 7 and cmd.exe keep it in step,
// Windows PowerShell 5.1 does not), or the foreground job's when tmux tells
// none (foregroundFolders). The key it returns keys the root's state, so it
// must be unique on the server. A restarted tmux numbers its
// panes from %0 again, so there the key is the pane id with the server's
// pid: a new pane never starts from the root an old one with its id had.
// psmux numbers panes per session (two sessions both have %1) and does not
// hand out session ids in order, so there it is the session id and the pane
// id with the pane's pid, which a session id reused within rootStateIdle
// does not share.
func (tmuxMux) PaneDir(ctx context.Context, paneID string) (string, string, error) {
	w, ok := parseTmuxPaneID(paneID)
	if !ok {
		return "", "", inputError("invalid pane id")
	}
	out, err := tmuxCmd(ctx, "display-message", "-p", "-t", w.target(),
		"#{session_id}:#{window_index}:#{pane_id}:#{pid}:#{pane_pid}:#{session_name}:#{pane_current_path}").Output()
	parts := strings.SplitN(strings.TrimRight(string(out), "\r\n"), ":", 7)
	if err != nil || len(parts) != 7 || !w.matches(parts[0], parts[5], parts[1], parts[2]) ||
		!tmuxPaneIDRe.MatchString(parts[2]) || !positivePID(parts[3]) || !positivePID(parts[4]) {
		return "", "", errUnknownPane
	}
	if parts[6] == "" {
		parts[6] = tmuxForegroundFolder(ctx, parts[2])
	}
	if parts[6] == "" || strings.HasPrefix(parts[6], "#{") {
		return "", "", errUnsupported
	}
	if tmuxIsPsmux {
		return parts[6], parts[0] + ":" + parts[2] + "@" + parts[4], nil
	}
	return parts[6], parts[2] + "@" + parts[3], nil
}

// dirFromPaneOutput: psmux 3.4 fills pane_current_path from OSC 7 / OSC 9;9
// while ssh.exe or wsl.exe runs in the pane; tmux reads the process.
func (tmuxMux) dirFromPaneOutput() bool { return tmuxIsPsmux }

var _ paneOutputDirer = tmuxMux{}

// positivePID reports whether s is a process id tmux printed.
func positivePID(s string) bool {
	pid, err := strconv.Atoi(s)
	return err == nil && pid > 0
}

// Capture returns the pane's visible screen with its SGR attributes.
func (tmuxMux) Capture(ctx context.Context, target string) (string, error) {
	if !validAgentTarget(target) {
		return "", inputError("invalid pane")
	}
	out, err := tmuxCmd(ctx, "capture-pane", "-p", "-e", "-t", target).Output()
	return string(out), err
}

// Paste loads text into a buffer of its own name and pastes it bracketed
// (-p), deleting the buffer (-d): the user's own buffers, and a concurrent
// paste, are never touched. psmux types the paste instead (psmuxPaste).
func (tmuxMux) Paste(ctx context.Context, target, text string) error {
	if !validAgentTarget(target) {
		return inputError("invalid pane")
	}
	if tmuxIsPsmux {
		return psmuxPaste(ctx, target, text)
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	name := "termote-" + hex.EncodeToString(b)
	load := tmuxCmd(ctx, "load-buffer", "-b", name, "-")
	load.Stdin = strings.NewReader(text)
	if err := load.Run(); err != nil {
		return err
	}
	if err := tmuxCmd(ctx, "paste-buffer", "-b", name, "-p", "-d", "-t", target).Run(); err != nil {
		tmuxCmd(context.Background(), "delete-buffer", "-b", name).Run()
		return err
	}
	return nil
}

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
	// psmuxPasteChunk is the most bytes one send-keys -H call carries.
	psmuxPasteChunk = 4096
)

// psmuxPasteChunks is text as a bracketed paste, line feeds sent as carriage
// returns (as tmux's paste-buffer without -r sends them), cut into pieces of
// at most limit bytes, each cut at the start of a UTF-8 rune.
func psmuxPasteChunks(text string, limit int) []string {
	s := pasteStart + strings.ReplaceAll(text, "\n", "\r") + pasteEnd
	var chunks []string
	for len(s) > 0 {
		n := min(limit, len(s))
		if n < len(s) {
			// The end marker goes whole in the last piece: a piece failing
			// halfway through it would leave the program in paste mode.
			if end := len(s) - len(pasteEnd); n > end && end > 0 {
				n = end
			}
			cut := n
			for k := 0; k < utf8.UTFMax-1 && cut > 0 && !utf8.RuneStart(s[cut]); k++ {
				cut--
			}
			if cut > 0 && utf8.RuneStart(s[cut]) {
				n = cut // else not UTF-8 there: cut at limit, the bytes go as they are
			}
		}
		chunks = append(chunks, s[:n])
		s = s[n:]
	}
	return chunks
}

// psmuxHexArgs is send-keys -H for the exact target with each byte of s.
func psmuxHexArgs(target, s string) []string {
	args := make([]string, 0, 4+len(s))
	args = append(args, "send-keys", "-H", "-t", target)
	for i := 0; i < len(s); i++ {
		args = append(args, hex.EncodeToString([]byte{s[i]}))
	}
	return args
}

// psmuxPaste types the paste into the target as raw bytes: psmux 3.3.8's
// paste-buffer -b answers "no buffer", and send-keys -l turns a line break
// into the two characters "\n". No client or buffer is touched. If a piece
// fails once the start marker may have gone out (a later piece, or the
// first one cut short by the context), the end marker is still sent, so the
// program does not stay in paste mode; a first piece refused outright (a
// missing window) sends nothing more.
func psmuxPaste(ctx context.Context, target, text string) error {
	for i, chunk := range psmuxPasteChunks(text, psmuxPasteChunk) {
		if err := tmuxCmd(ctx, psmuxHexArgs(target, chunk)...).Run(); err != nil {
			if i > 0 || ctx.Err() != nil {
				end, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				tmuxCmd(end, psmuxHexArgs(target, pasteEnd)...).Run()
				cancel()
			}
			return err
		}
	}
	return nil
}

// SendKeySequence passes each key as its own send-keys argument.
func (tmuxMux) SendKeySequence(ctx context.Context, target string, keys []string) error {
	if !validAgentTarget(target) || !validAgentKeys(keys) {
		return inputError("invalid keys")
	}
	return tmuxCmd(ctx, append([]string{"send-keys", "-t", target}, keys...)...).Run()
}

// Health reports ok without touching tmux: the PWA creates the
// first window itself when the session is empty.
func (tmuxMux) Health(context.Context) error { return nil }
