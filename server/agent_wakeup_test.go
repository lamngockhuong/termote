package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// wakeupRow is a row of testdata/claude/wakeup, written by Claude Code
// 2.1.353, its text and ids replaced. set is of 01:00, for 01:41.
func wakeupRow(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata/claude/wakeup", name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var (
	wakeupMade = time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC)
	wakeupAt   = wakeupMade.Add(41 * time.Minute)
)

func scheduledRow(ts, result string) string {
	return `{"type":"user","timestamp":"` + ts + `","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1"}]},"toolUseResult":` + result + "}\n"
}

func TestWakeupRead(t *testing.T) {
	set, ts := wakeupRow(t, "set"), wakeupMade.Format(time.RFC3339Nano)
	for name, c := range map[string]struct {
		rows string
		want time.Time
	}{
		"none":                     {`{"type":"user","message":{"content":"go"}}` + "\n", time.Time{}},
		"set":                      {set, wakeupAt},
		"stopped":                  {set + wakeupRow(t, "stop"), time.Time{}},
		"set again after a stop":   {set + wakeupRow(t, "stop") + set, wakeupAt},
		"it ran":                   {set + wakeupRow(t, "fire"), time.Time{}},
		"the user went on":         {set + wakeupRow(t, "human"), time.Time{}},
		"a task's notice":          {set + wakeupRow(t, "notice"), wakeupAt},
		"a subagent's report":      {set + wakeupRow(t, "peer"), wakeupAt},
		"compacted":                {set + wakeupRow(t, "compact"), wakeupAt},
		"a later one":              {set + scheduledRow(ts, fmt.Sprintf(`{"scheduledFor":%d}`, wakeupMade.Add(time.Minute).UnixMilli())), wakeupMade.Add(time.Minute)},
		"at the bound":             {scheduledRow(ts, fmt.Sprintf(`{"scheduledFor":%d}`, wakeupMade.Add(wakeupMost).UnixMilli())), wakeupMade.Add(wakeupMost)},
		"too far":                  {set + scheduledRow(ts, fmt.Sprintf(`{"scheduledFor":%d}`, wakeupMade.Add(wakeupMost).UnixMilli()+1)), time.Time{}},
		"before its own row":       {scheduledRow(ts, fmt.Sprintf(`{"scheduledFor":%d}`, wakeupMade.UnixMilli()-1)), time.Time{}},
		"a text":                   {scheduledRow(ts, fmt.Sprintf(`{"scheduledFor":"%d"}`, wakeupAt.UnixMilli())), time.Time{}},
		"not whole":                {scheduledRow(ts, `{"scheduledFor":1797126060000.5}`), time.Time{}},
		"too large a number":       {scheduledRow(ts, `{"scheduledFor":99999999999999999999}`), time.Time{}},
		"no time on its row":       {scheduledRow("yesterday", fmt.Sprintf(`{"scheduledFor":%d}`, wakeupAt.UnixMilli())), time.Time{}},
		"a subagent's own":         {strings.Replace(set, `"isSidechain":false`, `"isSidechain":true`, 1), time.Time{}},
		"another tool's text":      {set + scheduledRow(ts, `"\"scheduledFor\" is a field"`), wakeupAt},
		"named elsewhere":          {set + scheduledRow(ts, `{"file":{"scheduledFor":1}}`), wakeupAt},
		"broken":                   {set + `{"toolUseResult":{"scheduledFor":1}` + "\n" + `{"type":"user",` + "\n", wakeupAt},
		"a tool's output":          {set + scheduledRow(ts, `{"stdout":"x"}`), wakeupAt},
		"a subagent's prompt":      {set + `{"type":"user","isSidechain":true,"message":{"content":"look"}}` + "\n", wakeupAt},
		"no origin, the user":      {set + `{"type":"user","message":{"content":"go"}}` + "\n", time.Time{}},
		"no origin, blocks":        {set + `{"type":"user","message":{"content":[{"type":"text","text":"go"}]}}` + "\n", time.Time{}},
		"no origin, a notice":      {set + `{"type":"user","message":{"content":"<task-notification>x"}}` + "\n", wakeupAt},
		"no origin, a result":      {set + `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t"}]}}` + "\n", wakeupAt},
		"a long prompt":            {set + `{"type":"user","message":{"content":"` + strings.Repeat("x", subagentLineHead) + `"}}` + "\n", time.Time{}},
		"a long output":            {set + `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + strings.Repeat("x", subagentLineHead) + `"}]}}` + "\n", wakeupAt},
		"a long answer":            {set + `{"type":"assistant","message":{"content":"` + strings.Repeat("x", subagentLineHead) + `"}}` + "\n", wakeupAt},
		"no fire id":               {set + `{"type":"user","isMeta":true,"scheduledFireId":null,"message":{"content":"x"}}` + "\n", wakeupAt},
		"set before the file ends": {set + `{"type":"user","message":{"content":"half`, wakeupAt},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeTranscript(t, dir, testSessionID, c.rows)
			got, bg := newSubagentStore(time.Now).waiting("k", claudeSession(dir))
			if bg || !got.Equal(c.want) {
				t.Errorf("%v %v, want %v", got, bg, c.want)
			}
		})
	}
}

// A wakeup is read on from where the last read ended, and forgotten with a
// transcript that is another one now.
func TestWakeupReadOnward(t *testing.T) {
	dir := t.TempDir()
	path := writeTranscript(t, dir, testSessionID, wakeupRow(t, "set"))
	st := newSubagentStore(time.Now)
	want := func(at time.Time, background bool) {
		t.Helper()
		if got, bg := st.waiting("k", claudeSession(dir)); bg != background || !got.Equal(at) {
			t.Fatalf("%v %v, want %v %v", got, bg, at, background)
		}
	}
	add := func(text string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	want(wakeupAt, false)
	add(scheduledRow("2026-12-13T01:00:01Z", `{"backgroundTaskId":"bsh1"}`))
	want(wakeupAt, true)
	add(wakeupRow(t, "fire"))
	want(time.Time{}, true)
	add(wakeupRow(t, "set"))
	want(wakeupAt, true)
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want(time.Time{}, false)
}
