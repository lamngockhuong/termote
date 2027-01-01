package main

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// NewTaskTab opens a tab in groupID's session whose shell starts in dir,
// without focusing it. A session with no client gets errZellijNoClient.
func (m *zellijMux) NewTaskTab(ctx context.Context, groupID, name, dir string) (taskTab, error) {
	session, ok := parseZellijGroupID(groupID)
	if !ok {
		return taskTab{}, inputError("invalid group id")
	}
	if !validZellijTabName(name) {
		name = ""
	}
	id, n, err := m.newTab(ctx, session, name, dir)
	if err != nil {
		return taskTab{}, err
	}
	pane := zellijPaneID(session, n)
	return taskTab{TabID: zellijTabID(session, id), PaneID: pane, Target: pane}, nil
}

// IdleShell finds the pane's shell under the session's server
// (zellijPaneShell, as the Chat view does) and whether it is its terminal's
// foreground process. A shell that cannot be found is not idle.
func (m *zellijMux) IdleShell(ctx context.Context, target string) (string, int, bool, error) {
	session, n, ok := parseZellijPaneID(target)
	if !ok {
		return "", 0, false, inputError("invalid pane id")
	}
	p, err := zellijFindPane(ctx, session, n)
	if paneMissing(err) || err == nil && p.Exited {
		return "", 0, false, errTaskTargetGone
	}
	if err != nil {
		return "", 0, false, err
	}
	pid, ok := zellijPaneShell(ctx, session, n, true)
	if !ok {
		return "", 0, false, nil
	}
	return procExeBase(pid), pid, procForeground(pid), nil
}

// paneGone: the session's list does not hold the pane, or a listing of the
// sessions taken now does not hold its session. One whose program exited is
// still there, held open. A pane list that says the session does not run is
// no such answer: Zellij drops a command now and then (zellijQuery).
func (m *zellijMux) paneGone(ctx context.Context, target string) (bool, error) {
	session, n, ok := parseZellijPaneID(target)
	if !ok {
		return false, inputError("invalid pane id")
	}
	panes, err := zellijPanes(ctx, session)
	if errors.Is(err, errZellijNotListed) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(panes, func(p zellijPaneInfo) bool { return !p.IsPlugin && p.ID == n }), nil
}

func (m *zellijMux) Interrupt(ctx context.Context, target string) error {
	session, n, ok := parseZellijPaneID(target)
	if !ok {
		return inputError("invalid pane id")
	}
	return m.writeToPane(ctx, session, n, []byte(agentKeys["C-c"]))
}

// EndInput types one Ctrl+D (inputEnder).
func (m *zellijMux) EndInput(ctx context.Context, target string) error {
	session, n, ok := parseZellijPaneID(target)
	if !ok {
		return inputError("invalid pane id")
	}
	return m.writeToPane(ctx, session, n, []byte(ctrlD))
}

// TypeLine types line and a carriage return through a Termote client, as
// SendKeys does (never bracketed as a paste).
func (m *zellijMux) TypeLine(ctx context.Context, target, line string) error {
	session, n, ok := parseZellijPaneID(target)
	if !ok {
		return inputError("invalid pane id")
	}
	return m.writeToPane(ctx, session, n, []byte(line+"\r"))
}

func (m *zellijMux) ReadTaskText(ctx context.Context, target string, lines int) (string, error) {
	var b strings.Builder
	_, err := m.ReadText(ctx, target, lines, &b)
	return b.String(), err
}
