package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The other tabs of the worktree's workspace, which a finish with
// --remove-worktree closes before the remove once the user confirmed them
// (closeTabs). Only a tab whose every pane is a shell waiting at an empty
// prompt is offered: a program, an agent, a pane Termote cannot read, or a
// command that may be typed at the prompt refuses the whole finish. The
// confirmed keys must be the tabs found now, under the locks too, so a tab
// opened or replaced after the user said yes is never closed with them.
// Keys come from the request only to be compared; what closes is the
// snapshot's tab, by its id and key.

const (
	// finishTabsMost bounds the tabs one finish closes, and closeTabs.
	finishTabsMost = 32
	// finishTabPanesMost bounds the panes of those tabs, each read twice
	// (IdleShell, ReadTaskText) per check.
	finishTabPanesMost = 64
	// finishTabKeyMost bounds one confirmed key.
	finishTabKeyMost = 128
	// finishTabReadLines is how much of a pane is read for its prompt.
	finishTabReadLines = 40
)

var (
	errFinishTabsOpen    = &codedError{"finish_tabs_open", "the worktree's workspace has other tabs, idle shells: run again with the ones the user agreed to close", http.StatusConflict}
	errFinishTabsChanged = &codedError{"finish_tabs_changed", "the worktree's workspace has other tabs than the ones confirmed", http.StatusConflict}
)

// finishTab is a tab a finish closes besides the job's: Key is what
// closeTabs names (the backend's tab key, its id when it has none), since
// tmux renumbers a tab's id and Zellij reuses one.
type finishTab struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
	// tabKey is the snapshot's key, for CloseTab.
	tabKey string
	// panes are the tab's panes, read again right before it closes.
	panes []string
}

// tabsRefusal names the tabs to confirm (finish_tabs_open) or the ones
// found instead of those confirmed (finish_tabs_changed).
type tabsRefusal struct {
	code *codedError
	tabs []finishTab
	// env: the ignored .env files the remove would lose as well, so the
	// PWA asks for both at once; nil when none.
	env *envRefusal
}

func (e *tabsRefusal) Error() string { return e.code.msg }

// confirmable: the PWA may confirm these tabs, with the env files when
// there are some.
func (e *tabsRefusal) confirmable() bool { return e.env == nil || e.env.confirmable() }

// tabKeys are the keys closeTabs names for tabs.
func tabKeys(tabs []finishTab) []string {
	keys := make([]string, len(tabs))
	for i, t := range tabs {
		keys[i] = t.Key
	}
	return keys
}

// tabBusy is a tab a finish would close that does more than wait.
type tabBusy struct {
	tab finishTab
	// reason: running (a program, an agent, a pane not read) or typed (a
	// command may be typed at its prompt).
	reason string
}

func (e *tabBusy) Error() string {
	name := cmp.Or(e.tab.Name, e.tab.ID)
	if e.reason == "typed" {
		return fmt.Sprintf("tab %q of the worktree's workspace may have a command typed at its prompt", name)
	}
	return fmt.Sprintf("tab %q of the worktree's workspace runs a program", name)
}

// finishTabsClosed carries the tabs a finish closed before err.
type finishTabsClosed struct {
	tabs []finishTab
	err  error
}

func (e *finishTabsClosed) Error() string { return e.err.Error() }
func (e *finishTabsClosed) Unwrap() error { return e.err }

// withTabsClosed adds to err the tabs closed before it, if any.
func withTabsClosed(tabs []finishTab, err error) error {
	if len(tabs) == 0 {
		return err
	}
	return &finishTabsClosed{tabs: tabs, err: err}
}

// validCloseTabs checks closeTabs: at most finishTabsMost keys, each one
// short, printable and given once.
func validCloseTabs(keys []string) bool {
	if len(keys) > finishTabsMost {
		return false
	}
	for i, k := range keys {
		if k == "" || len(k) > finishTabKeyMost || !utf8.ValidString(k) || plainText(k) != k || slices.Contains(keys[:i], k) {
			return false
		}
	}
	return true
}

// finishExtraTabs lists the tabs of p's workspace other than p's, each one
// checked to hold nothing but shells waiting at an empty prompt.
func (a *agentAPI) finishExtraTabs(ctx context.Context, p snapPane) ([]finishTab, error) {
	// Counted before any pane is read: each read is a backend call.
	panes := 0
	for _, t := range p.group.Tabs {
		if t.ID != p.tab.ID {
			panes += len(t.Panes)
		}
	}
	if len(p.group.Tabs) > finishTabsMost+1 || panes > finishTabPanesMost {
		return nil, errFinishWorktreeShared
	}
	tm, ok := a.m.(taskMux)
	var tabs []finishTab
	for _, t := range p.group.Tabs {
		if t.ID == p.tab.ID {
			continue
		}
		ft := finishTab{ID: t.ID, Key: cmp.Or(t.Key, t.ID), Name: plainText(t.Name), tabKey: t.Key}
		// More processes than panes: panes the snapshot does not carry.
		if !ok || len(t.Processes) > len(t.Panes) {
			return nil, &tabBusy{ft, "running"}
		}
		for _, q := range t.Panes {
			if q.Agent != nil {
				return nil, &tabBusy{ft, "running"}
			}
			if reason := shellWaits(ctx, tm, q.ID); reason != "" {
				return nil, &tabBusy{ft, reason}
			}
			ft.panes = append(ft.panes, q.ID)
		}
		tabs = append(tabs, ft)
	}
	return tabs, nil
}

// tabWaitsNow reads t's panes again right before it closes: the checks
// before ran seconds earlier (git, the agent's transcript, other tabs).
func (a *agentAPI) tabWaitsNow(ctx context.Context, t finishTab) error {
	tm, ok := a.m.(taskMux)
	if !ok {
		return &tabBusy{t, "running"}
	}
	for _, id := range t.panes {
		if reason := shellWaits(ctx, tm, id); reason != "" {
			return &tabBusy{t, reason}
		}
	}
	return nil
}

// shellWaits reads pane id: "" when it is gone or its shell waits at an
// empty prompt, else why not.
func shellWaits(ctx context.Context, tm taskMux, id string) string {
	tctx, cancel := context.WithTimeout(ctx, muxTimeout)
	defer cancel()
	_, _, idle, err := tm.IdleShell(tctx, id)
	if errors.Is(err, errTaskTargetGone) {
		return ""
	}
	if err != nil || !idle {
		return "running"
	}
	text, err := tm.ReadTaskText(tctx, id, finishTabReadLines)
	if err != nil || !promptEmpty(text) {
		return "typed"
	}
	return ""
}

// finishTabsRefusal: the tabs found must be the ones confirmed, exactly.
// None found needs no confirm (a finish run again after it closed them).
func finishTabsRefusal(tabs []finishTab, confirmed []string) *tabsRefusal {
	switch {
	case len(tabs) == 0, sameEnvNames(tabKeys(tabs), confirmed):
		return nil
	case len(confirmed) == 0:
		return &tabsRefusal{code: errFinishTabsOpen, tabs: tabs}
	}
	return &tabsRefusal{code: errFinishTabsChanged, tabs: tabs}
}

// promptMarks end a shell prompt: sh, bash and zsh ($ % #), fish (>), the
// themes' ❯ ➜ λ » ›, and the ─ of a two-line prompt's input line (see
// boxCorners).
const promptMarks = "$%#>❯➜λ»›─"

// boxCorners start the input line of a two-line prompt drawn with box
// characters, Powerlevel10k's "╰─" among them. A ─ ends a prompt only on such
// a line, so a rule of ─ printed by a program never reads as one.
const boxCorners = "╰└├"

// contPromptRe is what precedes the '>' of a continuation prompt: bash's
// "> ", zsh's "dquote> ", "cmdsubst quote> ", "heredoc> ".
var contPromptRe = regexp.MustCompile(`^[a-z ]*$`)

// promptEmpty reports whether text, a pane's last lines, ends at a shell
// prompt with nothing typed after it. The line read is the last one that is
// not blank; a shell's prompt is not known, so only a line that ends with a
// prompt mark (after it, at most a right prompt three spaces away) and has
// no mark followed by more text before it reads as empty. A continuation
// prompt, a prompt of another shape and a screen with no line are not: a
// finish that cannot tell keeps the tab.
func promptEmpty(text string) bool {
	line := ""
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0 && line == ""; i-- {
		line = strings.TrimRight(plainText(lines[i]), "  ")
		if strings.TrimSpace(line) == "" {
			line = ""
		}
	}
	if line == "" {
		return false
	}
	// A right prompt (zsh's RPROMPT) stands apart from the left one.
	if i := strings.Index(line, "   "); i > 0 {
		if left := strings.TrimRight(line[:i], "  "); endsWithMark(left) {
			line = left
		}
	}
	if !endsWithMark(line) {
		return false
	}
	r, size := utf8.DecodeLastRuneInString(line)
	before := line[:len(line)-size]
	if r == '>' && contPromptRe.MatchString(before) {
		return false
	}
	// "user@host:~$ echo a >": the prompt ended at "$ ", the rest was typed.
	for i, c := range before {
		rest := before[i+utf8.RuneLen(c):]
		if strings.ContainsRune(promptMarks, c) && strings.HasPrefix(rest, " ") && strings.TrimSpace(rest) != "" {
			return false
		}
	}
	return true
}

func endsWithMark(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	if r == '─' {
		first, _ := utf8.DecodeRuneInString(s)
		return strings.ContainsRune(boxCorners, first)
	}
	return s != "" && strings.ContainsRune(promptMarks, r)
}
