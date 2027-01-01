package main

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
)

// The Files, Chat and Tasks views of an hc pane. The core runs on this
// machine (hc connect never reaches another one: remote terminals are not
// shown), so the agent is found under the terminal's own process, as under a
// tmux pane's shell; what is typed goes through an attach, never argv.

// PaneDir is where the pane's foreground program works now, else the folder
// the terminal started in. The key is the terminal's address: an hc address
// is never reused.
func (m *hcMux) PaneDir(ctx context.Context, paneID string) (string, string, error) {
	t, err := m.requirePane(ctx, paneID)
	if err != nil {
		return "", "", err
	}
	dir := processCwd(hcLiveFolder(&t))
	if dir == "" {
		return "", "", errUnsupported
	}
	return dir, paneID, nil
}

func (m *hcMux) AgentSession(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return m.agentSession(ctx, paneID, false)
}

// AgentSessionNow looks the agent up again without a cache, for the checks
// right before a write.
func (m *hcMux) AgentSessionNow(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return m.agentSession(ctx, paneID, true)
}

// hcAgentFinders walk the processes under a terminal's program: the
// agent's session, and the agent starting before its session is known.
// opencodeTUI finds the OpenCode TUI without --session under a pid, and
// opencodeConfirm asks the service about a session (mux_hc_opencode.go).
var hcAgentFinders = struct {
	session, starting       func(key string, pid int) (AgentSession, bool)
	sessionNow, startingNow func(pid int) (AgentSession, bool)
	opencodeTUI             func(pid int) (claudeProc, bool)
	opencodeConfirm         func(id, dir string) (string, bool)
}{findClaudeSession, findStartingSession, findClaudeSessionNow, findStartingSessionNow, findOpencodeTUINow, confirmOpencode}

// agentSession finds Claude Code, Codex or OpenCode under the terminal's
// program. A terminal whose program is gone (lost, waiting for its new
// shell) has none. An OpenCode TUI without --session gets the session its
// reports chose (opencodeSession).
func (m *hcMux) agentSession(ctx context.Context, paneID string, fresh bool) (AgentSession, bool, error) {
	t, err := m.requirePane(ctx, paneID)
	if err != nil || t.Pid == nil || *t.Pid <= 0 {
		return AgentSession{}, false, err
	}
	var s AgentSession
	var ok bool
	if fresh {
		s, ok = hcAgentFinders.sessionNow(*t.Pid)
	} else {
		s, ok = hcAgentFinders.session(paneID, *t.Pid)
	}
	if ok && s.Agent == "opencode" && s.ID == "" {
		m.opencodeSession(t, &s)
	}
	s.Target = paneID
	return s, ok, nil
}

// agentRoot is the pid of the terminal's program, 0 while it has none.
func (m *hcMux) agentRoot(ctx context.Context, paneID string) (int, error) {
	t, err := m.requirePane(ctx, paneID)
	if err != nil {
		return 0, err
	}
	if t.Pid == nil {
		return 0, nil
	}
	return *t.Pid, nil
}

// StartingAgent reports the Claude Code or Codex starting under the
// terminal's program while no session of it is known (AgentSession finds
// none), as while it shows a trust dialog at start: the process walk is the
// signal, since Codex reports no 7501 status.
func (m *hcMux) StartingAgent(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return m.startingAgent(ctx, paneID, false)
}

// StartingAgentNow is StartingAgent with a fresh process walk.
func (m *hcMux) StartingAgentNow(ctx context.Context, paneID string) (AgentSession, bool, error) {
	return m.startingAgent(ctx, paneID, true)
}

func (m *hcMux) startingAgent(ctx context.Context, paneID string, fresh bool) (AgentSession, bool, error) {
	if _, ok, err := m.agentSession(ctx, paneID, fresh); err != nil || ok {
		return AgentSession{}, false, err
	}
	pid, err := m.agentRoot(ctx, paneID)
	if err != nil || pid <= 0 {
		return AgentSession{}, false, err
	}
	var s AgentSession
	var ok bool
	if fresh {
		s, ok = hcAgentFinders.startingNow(pid)
	} else {
		s, ok = hcAgentFinders.starting(paneID, pid)
	}
	if !ok || !s.Starting {
		return AgentSession{}, false, nil
	}
	s.Target = paneID
	return s, true, nil
}

// hcCaptureMax bounds what is read of a first paint.
const hcCaptureMax = 4 << 20

// hcPaintEnd marks the end of the screen in a first paint: the core adds
// whether the program wants win32 key events right after it (herdr-core
// viewers.rs paint_state), then the program's 7501 reports.
var hcPaintEnd = []byte("\x1b[?9001")

// Capture returns the pane's screen with its SGR attributes: the first paint
// a new observer gets, which the core makes from its own screen (Ghostty's
// VT formatter: rows with their SGR, between mode and cursor escapes the
// screen reader drops). An observer never types or resizes.
func (m *hcMux) Capture(ctx context.Context, target string) (string, error) {
	t, err := m.requirePane(ctx, target)
	if err != nil {
		return "", err
	}
	conn, err := m.conn(ctx)
	if err != nil {
		return "", err
	}
	size := hcSize(t)
	ch, err := attachHc(ctx, conn, hcAttachParams{Terminal: target, Cols: size.Cols, Rows: size.Rows, Observe: true})
	if err != nil {
		return "", hcError(err)
	}
	defer ch.close()
	var paint []byte
	for {
		f, err := ch.next(ctx)
		if err != nil {
			return "", hcError(err)
		}
		if f.kind != hcKindData {
			continue
		}
		paint = append(paint, f.payload...)
		if i := bytes.Index(paint, hcPaintEnd); i >= 0 {
			return hcScreenOf(paint[:i]), nil
		}
		if len(paint) > hcCaptureMax {
			return "", errors.New("hc capture: first paint too large")
		}
	}
}

// hcScreenOf is the screen part of a first paint: what follows the cursor
// home that starts the rows (after the soft reset, the clear and the tab
// stops).
func hcScreenOf(paint []byte) string {
	s := string(paint)
	if i := strings.LastIndex(s, "\x1b[2J"); i >= 0 {
		s = s[i+len("\x1b[2J"):]
		if j := strings.Index(s, "\x1b[H"); j >= 0 {
			s = s[j+len("\x1b[H"):]
		}
	}
	return s
}

// Paste types text as one bracketed paste, in one input.
func (m *hcMux) Paste(ctx context.Context, target, text string) error {
	if _, err := m.requirePane(ctx, target); err != nil {
		return err
	}
	return m.typeInput(ctx, target, []byte(pasteStart+text+pasteEnd))
}

// SendKeySequence types the keys' bytes in one input.
func (m *hcMux) SendKeySequence(ctx context.Context, target string, keys []string) error {
	if !validAgentKeys(keys) {
		return inputError("invalid keys")
	}
	if _, err := m.requirePane(ctx, target); err != nil {
		return err
	}
	var b []byte
	for _, k := range keys {
		b = append(b, agentKeys[k]...)
	}
	return m.typeInput(ctx, target, b)
}

// NewTaskTab opens a tab in groupID whose shell starts in dir, named name as
// NewTab names one (at once in Termote's own layout, else once herdr-app's
// document holds it), but never placed in herdr-app's document by Termote.
// A name that would be refused leaves the tab unnamed.
func (m *hcMux) NewTaskTab(ctx context.Context, groupID, name, dir string) (taskTab, error) {
	g, err := m.group(ctx, groupID)
	if err != nil {
		return taskTab{}, err
	}
	if !validHcName(name) {
		name = ""
	}
	return m.newNamedTab(ctx, g, name, dir, false)
}

// IdleShell names the terminal's shell, its process id and whether it is the
// foreground program (the core reports the foreground process group's
// leader). The pid is known busy or not, so a tab whose shell never came
// back idle is still the task's next one.
func (m *hcMux) IdleShell(ctx context.Context, target string) (string, int, bool, error) {
	t, err := m.requirePane(ctx, target)
	if paneMissing(err) {
		return "", 0, false, errTaskTargetGone
	}
	if err != nil {
		return "", 0, false, err
	}
	if t.Pid == nil || *t.Pid <= 0 {
		return "", 0, false, nil
	}
	pid := *t.Pid
	shell := procExeBase(pid)
	if shell == "" && t.Foreground != nil {
		shell = t.Foreground.Name
	}
	return shell, pid, t.Foreground != nil && t.Foreground.Pid == pid, nil
}

// paneGone: the core runs and has no terminal id. IdleShell also calls gone
// an id of another shape and a terminal herdr-core does not show, which may
// both be alive.
func (m *hcMux) paneGone(ctx context.Context, id string) (bool, error) {
	if !validHcAddress(id) {
		return false, inputError("invalid pane id")
	}
	if err := m.view(ctx, false); err != nil {
		return false, hcError(err)
	}
	_, ok := m.state.terminal(id)
	return !ok, nil
}

func (m *hcMux) Interrupt(ctx context.Context, target string) error {
	if _, err := m.requirePane(ctx, target); err != nil {
		return err
	}
	return m.typeInput(ctx, target, []byte(agentKeys["C-c"]))
}

// EndInput types one Ctrl+D (inputEnder).
func (m *hcMux) EndInput(ctx context.Context, target string) error {
	if _, err := m.requirePane(ctx, target); err != nil {
		return err
	}
	return m.typeInput(ctx, target, []byte(ctrlD))
}

// TypeLine types line and a carriage return as keystrokes.
func (m *hcMux) TypeLine(ctx context.Context, target, line string) error {
	if _, err := m.requirePane(ctx, target); err != nil {
		return err
	}
	return m.typeInput(ctx, target, []byte(line+"\r"))
}

func (m *hcMux) ReadTaskText(ctx context.Context, target string, lines int) (string, error) {
	var b strings.Builder
	_, err := m.ReadText(ctx, target, lines, &b)
	return b.String(), err
}

// The interfaces the routes look for.
var (
	_ Mux                  = (*hcMux)(nil)
	_ viewAttacher         = (*hcMux)(nil)
	_ PaneDirer            = (*hcMux)(nil)
	_ agentSessionLocator  = (*hcMux)(nil)
	_ startingAgentLocator = (*hcMux)(nil)
	_ agentWriter          = (*hcMux)(nil)
	_ taskMux              = (*hcMux)(nil)
	_ snapshotPeeker       = (*hcMux)(nil)
	_ sizeReporter         = (*hcStream)(nil)
	_ sizeDriver           = (*hcStream)(nil)
)

// startingAgents gives each pane whose terminal reports no 7501 status the
// agent starting under its program, as tmux's snapshot does: Codex reports
// none, so its trust dialog is otherwise neither listed nor answerable.
func (m *hcMux) startingAgents(ctx context.Context, snap *Snapshot, terms map[string]*hcTerminal) {
	var panes []agentPane
	var at []*Pane
	for gi := range snap.Groups {
		for ti := range snap.Groups[gi].Tabs {
			tab := &snap.Groups[gi].Tabs[ti]
			for pi := range tab.Panes {
				p := &tab.Panes[pi]
				t := terms[p.ID]
				if p.Agent != nil || t == nil || t.Pid == nil || *t.Pid <= 0 {
					continue
				}
				panes = append(panes, agentPane{paneID: p.ID, panePID: strconv.Itoa(*t.Pid)})
				at = append(at, p)
			}
		}
	}
	if len(panes) == 0 {
		return
	}
	found := lookupAgentsWith(ctx, panes, func(p agentPane) (AgentSession, bool) {
		pid, _ := strconv.Atoi(p.panePID)
		s, ok := hcAgentFinders.starting(p.paneID, pid)
		return s, ok && s.Starting
	})
	for i, a := range found {
		if a != nil {
			at[i].Agent = a
		}
	}
}
