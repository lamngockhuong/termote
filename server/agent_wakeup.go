package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"
)

// The wakeup a Claude Code session set itself (its ScheduleWakeup tool): the
// agent rests until then, and goes on by itself. Read from the session's
// transcript in the same scan as its background commands
// (subagentSession.scanRange), for GET /api/mux/pending-work:
//
//   - the call's answer (the row's toolUseResult) carries scheduledFor, in
//     milliseconds; a later one takes its place, and one that stops the
//     wakeups carries 0;
//   - it is over once a new turn starts from the user or from a wakeup (a row
//     with scheduledFireId). A task's notice or a subagent's report starts a
//     turn too, but leaves the wakeup set.
//
// Only a time from the row's own to wakeupMost after it counts, so a file
// that says anything else says nothing.

const (
	// wakeupMost is how far ahead a wakeup may be (Claude Code sets one at
	// most an hour ahead, on the minute); wakeupGrace is the time it has to
	// start its turn.
	wakeupMost  = 65 * time.Minute
	wakeupGrace = 5 * time.Minute
)

// wakeupUserRow is what tells whose turn a user row starts.
type wakeupUserRow struct {
	Type             string          `json:"type"`
	IsSidechain      bool            `json:"isSidechain"`
	IsMeta           bool            `json:"isMeta"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	ScheduledFireID  json.RawMessage `json:"scheduledFireId"`
	Origin           struct {
		Kind string `json:"kind"`
	} `json:"origin"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// addWakeupRow reads a complete row, or, not whole, the head of a long one.
func (ss *subagentSession) addWakeupRow(line []byte, whole bool) {
	if bytes.Contains(line, []byte(`"toolUseResult"`)) {
		if whole && bytes.Contains(line, []byte(`"scheduledFor"`)) {
			ss.setWakeup(line)
		}
		return
	}
	if ss.wakeup.IsZero() || !bytes.Contains(line, []byte(`"type":"user"`)) {
		return
	}
	if !whole {
		// Too long to decode: a tool's output, or else taken as the user's,
		// so in doubt nothing is waited for.
		if !bytes.Contains(line, []byte(`"type":"tool_result"`)) {
			ss.wakeup = time.Time{}
		}
		return
	}
	if wakeupOver(line) {
		ss.wakeup = time.Time{}
	}
}

func (ss *subagentSession) setWakeup(line []byte) {
	var row bgRow
	if json.Unmarshal(line, &row) != nil || row.IsSidechain || row.Type != "user" {
		return
	}
	var r struct {
		ScheduledFor json.RawMessage `json:"scheduledFor"`
	}
	if json.Unmarshal(row.ToolUseResult, &r) != nil || r.ScheduledFor == nil {
		return
	}
	ss.wakeup = time.Time{}
	made, err := time.Parse(time.RFC3339Nano, row.Timestamp)
	ms, nerr := strconv.ParseInt(string(r.ScheduledFor), 10, 64)
	if err != nil || nerr != nil {
		return
	}
	if at := time.UnixMilli(ms); !at.Before(made) && !at.After(made.Add(wakeupMost)) {
		ss.wakeup = at
	}
}

// wakeupOver: line starts a turn of the user's, or the one of a wakeup.
func wakeupOver(line []byte) bool {
	var row wakeupUserRow
	if json.Unmarshal(line, &row) != nil || row.Type != "user" || row.IsSidechain {
		return false
	}
	switch {
	case len(row.ScheduledFireID) > 0 && string(row.ScheduledFireID) != "null":
		return true
	case row.IsMeta || row.IsCompactSummary:
		return false
	case row.Origin.Kind != "":
		return row.Origin.Kind == "human"
	}
	// An older Claude Code names no origin.
	var text string
	if json.Unmarshal(row.Message.Content, &text) == nil {
		return !strings.HasPrefix(strings.TrimSpace(text), "<task-notification>")
	}
	return !bytes.Contains(row.Message.Content, []byte(`"type":"tool_result"`))
}

// waiting is what s goes on with by itself: the time of the wakeup it set
// (zero for none), and whether a background command of it still runs. A
// transcript that cannot be read says neither.
func (st *subagentStore) waiting(key string, s AgentSession) (wakeup time.Time, background bool) {
	_ = st.visit(key, s, func(ss *subagentSession, _ *os.Root) {
		wakeup, background = ss.wakeup, len(ss.runningCommands()) > 0
	})
	return wakeup, background
}
