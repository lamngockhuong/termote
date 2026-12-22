package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Background commands of a Claude Code session, listed with its subagents
// (/api/mux/panes/{id}/agent/subagents, Commands) as Claude Code's footer
// counts both. Read from the session's transcript, in the same scan as the
// subagents' ends (subagentSession.scan):
//
//   - a Bash call whose answer (the row's toolUseResult) carries a
//     backgroundTaskId started one: run_in_background, Ctrl+B, or a call
//     moved there once it ran past its timeout;
//   - a Monitor answers at once with its taskId and its timeoutMs, a Workflow
//     with taskType local_workflow, status async_launched and its taskId;
//   - one ends with the <task-notification> of its task id (the
//     queue-operation rows addEnd reads), or with the answer of the TaskStop
//     (task_id, task_type) or KillShell (shell_id) that stopped it, which no
//     notice follows.
//
// Its title is the call's description, else its command (one line), else
// the workflow's name; a view-only client gets none (viewSubagents). A
// command that started more than bgHeadMax before the transcript's tail
// first read is not known.

const (
	// bgCommandsMax commands are kept per session, the newest; bgCallsMax
	// calls wait for their answer.
	bgCommandsMax = 500
	bgCallsMax    = 512
	// bgCommandsListed running commands are sent, the newest;
	// bgEndedListed ended ones, the last to end.
	bgCommandsListed = 50
	bgEndedListed    = 10
	// bgHeadMax bytes before the tail first read are read once for the
	// commands started there (subagentSession.scan)
	bgHeadMax = 64 * 1024 * 1024
)

// bgCommand is a background command as sent. Kind: shell, monitor or
// workflow. An ended one has its Status (done, stopped or error, as a
// subagent's) and, when its end row has one, its EndTS.
type bgCommand struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	StartTS string `json:"startTs,omitempty"`
	Status  string `json:"status,omitempty"`
	EndTS   string `json:"endTs,omitempty"`
}

// bgCall is a Bash, Monitor or Workflow call not answered yet.
type bgCall struct{ title, kind string }

type bgCommands struct {
	calls map[string]bgCall
	// started: the commands by task id; order: their ids, oldest first
	started map[string]bgCommand
	order   []string
	// stopped: the commands a TaskStop or KillShell ended, at the time of
	// its answer ("" when the row has none)
	stopped map[string]string
}

var (
	bgToolKind = map[string]string{"Bash": "shell", "Monitor": "monitor", "Workflow": "workflow"}
	// bgTaskIDRe: a task id as Claude Code writes it (bfirjlys6), never a path
	bgTaskIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// bgCommandLine: a row that may start or stop a command, or name a call
// that may. Cheap byte checks before any decoding.
func bgCommandLine(line []byte) bool {
	if bytes.Contains(line, []byte(`"toolUseResult"`)) {
		for _, m := range []string{`"backgroundTaskId"`, `"timeoutMs"`, `"local_workflow"`, `"task_id"`, `"shell_id"`} {
			if bytes.Contains(line, []byte(m)) {
				return true
			}
		}
	}
	if !bytes.Contains(line, []byte(`"tool_use"`)) {
		return false
	}
	for name := range bgToolKind {
		if bytes.Contains(line, []byte(`"name":"`+name+`"`)) {
			return true
		}
	}
	return false
}

type bgRow struct {
	Type        string `json:"type"`
	Timestamp   string `json:"timestamp"`
	IsSidechain bool   `json:"isSidechain"`
	Message     *struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	ToolUseResult json.RawMessage `json:"toolUseResult"`
}

type bgBlock struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	ToolUseID string `json:"tool_use_id"`
	IsError   bool   `json:"is_error"`
	Input     struct {
		Description string `json:"description"`
		Command     string `json:"command"`
	} `json:"input"`
}

type bgResult struct {
	BackgroundTaskID string          `json:"backgroundTaskId"`
	TaskID           string          `json:"taskId"`
	TimeoutMs        json.RawMessage `json:"timeoutMs"`
	TaskType         string          `json:"taskType"`
	Status           string          `json:"status"`
	WorkflowName     string          `json:"workflowName"`
	// TaskStop's answer, KillShell's (older Claude Code)
	StopTaskID string `json:"task_id"`
	StopType   string `json:"task_type"`
	ShellID    string `json:"shell_id"`
}

// addCommandRow reads a complete row bgCommandLine picked.
func (ss *subagentSession) addCommandRow(line []byte) {
	var row bgRow
	if json.Unmarshal(line, &row) != nil || row.IsSidechain || row.Message == nil {
		return
	}
	var blocks []bgBlock
	if json.Unmarshal(row.Message.Content, &blocks) != nil {
		return
	}
	c := &ss.commands
	if row.Type == "assistant" {
		for _, b := range blocks {
			kind, ok := bgToolKind[b.Name]
			if b.Type != "tool_use" || !ok || b.ID == "" {
				continue
			}
			title := b.Input.Description
			if strings.TrimSpace(title) == "" {
				title, _, _ = strings.Cut(strings.TrimSpace(b.Input.Command), "\n")
			}
			if c.calls == nil || len(c.calls) >= bgCallsMax {
				c.calls = map[string]bgCall{}
			}
			c.calls[b.ID] = bgCall{title: cutRunes(collapseSpace(title), subagentDescMax), kind: kind}
		}
		return
	}
	if row.Type != "user" || len(row.ToolUseResult) == 0 {
		return
	}
	call := ""
	for _, b := range blocks {
		if b.Type == "tool_result" {
			if b.IsError {
				return
			}
			call = b.ToolUseID
			break
		}
	}
	var r bgResult
	if json.Unmarshal(row.ToolUseResult, &r) != nil {
		return
	}
	ts := normalizeTS(row.Timestamp)
	// A command stopped: no notice follows
	if stop := r.ShellID; stop != "" || r.StopType != "" && r.StopTaskID != "" {
		if stop == "" {
			stop = r.StopTaskID
		}
		if bgTaskIDRe.MatchString(stop) {
			if c.stopped == nil {
				c.stopped = map[string]string{}
			}
			c.stopped[stop] = ts
		}
		return
	}
	id, kind, title := r.BackgroundTaskID, "shell", ""
	switch {
	case r.TaskType == "local_workflow" && r.Status == "async_launched":
		id, kind, title = r.TaskID, "workflow", cutRunes(collapseSpace(r.WorkflowName), subagentDescMax)
	case len(r.TimeoutMs) > 0 && r.TaskID != "":
		id, kind = r.TaskID, "monitor"
	}
	if !bgTaskIDRe.MatchString(id) {
		return
	}
	if k, ok := c.calls[call]; ok {
		delete(c.calls, call)
		if title == "" {
			title = k.title
		}
		if kind != "workflow" {
			kind = k.kind
		}
	}
	c.add(bgCommand{ID: id, Title: title, Kind: kind, StartTS: ts})
}

func (c *bgCommands) add(cmd bgCommand) {
	if c.started == nil {
		c.started = map[string]bgCommand{}
	}
	if _, ok := c.started[cmd.ID]; !ok {
		c.order = append(c.order, cmd.ID)
	}
	c.started[cmd.ID] = cmd
	if n := len(c.order) - bgCommandsMax; n > 0 {
		for _, id := range c.order[:n] {
			delete(c.started, id)
			delete(c.stopped, id)
		}
		c.order = slices.Clone(c.order[n:])
	}
}

// running is the commands with no end read, at most bgCommandsListed, the
// newest, oldest first.
func (ss *subagentSession) runningCommands() []bgCommand {
	c := &ss.commands
	var out []bgCommand
	for i := len(c.order) - 1; i >= 0 && len(out) < bgCommandsListed; i-- {
		id := c.order[i]
		if _, ended := ss.ended(id); ended {
			continue
		}
		out = append(out, c.started[id])
	}
	slices.Reverse(out)
	return out
}

// ended is how command id ended: its notice's status, else a stop's.
func (ss *subagentSession) ended(id string) (subagentEnd, bool) {
	if e, ok := ss.ends[id]; ok {
		return subagentEnd{status: endStatus(e.status), ts: e.ts}, true
	}
	if ts, ok := ss.commands.stopped[id]; ok {
		return subagentEnd{status: "stopped", ts: ts}, true
	}
	return subagentEnd{}, false
}

// endedCommands is the commands an end was read for, at most bgEndedListed:
// the last to end first (one whose end has no time, after those).
func (ss *subagentSession) endedCommands() []bgCommand {
	c := &ss.commands
	var out []bgCommand
	for i := len(c.order) - 1; i >= 0; i-- {
		cmd := c.started[c.order[i]]
		if e, ok := ss.ended(cmd.ID); ok {
			cmd.Status, cmd.EndTS = e.status, e.ts
			out = append(out, cmd)
		}
	}
	// The times are RFC 3339 in one format: they sort as text
	slices.SortStableFunc(out, func(a, b bgCommand) int {
		return strings.Compare(b.EndTS, a.EndTS)
	})
	return out[:min(len(out), bgEndedListed)]
}
