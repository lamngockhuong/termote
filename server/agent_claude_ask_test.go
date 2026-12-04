package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// The rows below keep the shape Claude Code 2.1.336 writes (fields the
// parser does not read are left out); only the texts are made up.
const (
	askUseRow       = `{"type":"assistant","uuid":"a1","timestamp":"2026-12-04T10:00:00.000Z","message":{"model":"claude-opus-5-5","content":[{"type":"tool_use","id":"toolu_01ASK","name":"AskUserQuestion","input":{"questions":[{"question":"Which kind of question do you want?","header":"Kind","multiSelect":false,"options":[{"label":"Try the box","description":"Only see how the question box works"},{"label":"For an issue","description":"An open question to record in an issue"}]},{"question":"Which parts?","header":"Parts","multiSelect":true,"options":[{"label":"Server"},{"label":"PWA"}]}]},"caller":{"type":"direct"}}]},"version":"2.1.336"}` + "\n"
	askRejectedText = "The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file). STOP what you are doing and wait for the user to tell you how to proceed.\n\nNote: The user's next message may contain a correction or preference. Pay close attention — if they explain what went wrong or how they'd prefer you to work, consider saving that to memory for future sessions."
)

func askRejectedRow(extra string) string {
	content, _ := json.Marshal(askRejectedText)
	return `{"type":"user","uuid":"u1","parentUuid":"a1","timestamp":"2026-12-04T10:00:05.000Z","message":{"role":"user","content":[{"type":"tool_result","content":` + string(content) + `,"is_error":true,"tool_use_id":"toolu_01ASK"}]}` + extra + `,"version":"2.1.336"}` + "\n"
}

func foldOne(t *testing.T, rows string) TranscriptPart {
	t.Helper()
	entries, _ := claudeJournal{}.Parse(strings.NewReader(rows), 0)
	f := foldToolResults(entries)
	if len(f) != 1 || len(f[0].Parts) != 1 {
		t.Fatalf("folded = %+v", f)
	}
	return f[0].Parts[0]
}

func TestClaudeAskUserQuestionDetail(t *testing.T) {
	p := foldOne(t, askUseRow)
	if p.Tool != "AskUserQuestion" || p.Input != "Which kind of question do you want?" {
		t.Fatalf("tool %q input %q", p.Tool, p.Input)
	}
	want := &ToolDetail{Questions: []ToolQuestion{
		{Header: "Kind", Question: "Which kind of question do you want?", Options: []ToolOption{
			{Label: "Try the box", Description: "Only see how the question box works"},
			{Label: "For an issue", Description: "An open question to record in an issue"},
		}},
		{Header: "Parts", Question: "Which parts?", MultiSelect: true, Options: []ToolOption{{Label: "Server"}, {Label: "PWA"}}},
	}}
	if !reflect.DeepEqual(p.Detail, want) {
		t.Errorf("detail = %+v, want %+v", p.Detail, want)
	}
	// Only the header: it names the call
	in := map[string]any{"questions": []any{map[string]any{"header": "Kind"}}}
	if got := claudeToolInput("AskUserQuestion", in); got != "Kind" {
		t.Errorf("header input = %q", got)
	}
	if got := claudeToolInput("AskUserQuestion", map[string]any{"questions": "x"}); got != "" {
		t.Errorf("malformed input = %q", got)
	}
	if d := claudeToolDetail("AskUserQuestion", map[string]any{"questions": []any{"x", 1}}); d != nil {
		t.Errorf("malformed detail = %+v", d)
	}
}

func TestClaudeAskUserQuestionClamps(t *testing.T) {
	long := strings.Repeat("é", claudeMaxAskText)
	opts := make([]any, 12)
	for i := range opts {
		opts[i] = map[string]any{"label": "o", "description": long}
	}
	qs := make([]any, 12)
	for i := range qs {
		qs[i] = map[string]any{"question": long, "header": long, "options": opts}
	}
	d := claudeToolDetail("AskUserQuestion", map[string]any{"questions": qs})
	if d == nil || !d.Clipped || len(d.Questions) == 0 || len(d.Questions) > claudeMaxAskList {
		t.Fatalf("detail = %+v", d)
	}
	total := 0
	for _, q := range d.Questions {
		if len(q.Question) > claudeMaxAskText || len(q.Options) > claudeMaxAskList || !strings.HasPrefix(long, q.Question) {
			t.Fatalf("question len %d options %d", len(q.Question), len(q.Options))
		}
		total += len(q.Header) + len(q.Question)
		for _, o := range q.Options {
			total += len(o.Label) + len(o.Description)
		}
	}
	if total > claudeMaxAsk {
		t.Errorf("total %d over %d", total, claudeMaxAsk)
	}
	// Answers: capped in number and size, the question cut as the card's is
	answers := map[string]any{}
	for i := range 12 {
		answers[strings.Repeat("q", i+1)+long] = long
	}
	raw, _ := json.Marshal(map[string]any{"questions": []any{}, "answers": answers})
	got := claudeAskAnswers(raw)
	if len(got) != claudeMaxAskList {
		t.Fatalf("answers = %d", len(got))
	}
	for _, a := range got {
		if len(a.Question) > claudeMaxAskText || len(a.Answer) > claudeMaxAskText {
			t.Errorf("answer sizes %d %d", len(a.Question), len(a.Answer))
		}
	}
}

func TestClaudeAskUserQuestionAnswers(t *testing.T) {
	// As 2.1.336 writes an answered call: the answers in the record, the
	// model's text naming them again
	res := `{"type":"user","uuid":"u1","parentUuid":"a1","message":{"role":"user","content":[{"type":"tool_result","content":"Your questions have been answered: \"Which kind of question do you want?\"=\"For an issue\", \"Which parts?\"=\"Server, PWA\". You can now continue with these answers in mind.","tool_use_id":"toolu_01ASK"}]},"toolUseResult":{"questions":[{"question":"Which kind of question do you want?"}],"answers":{"Which parts?":"Server, PWA","Which kind of question do you want?":"For an issue","Empty":""},"annotations":{}},"version":"2.1.336"}` + "\n"
	p := foldOne(t, askUseRow+res)
	want := []ToolAnswer{
		{Question: "Which kind of question do you want?", Answer: "For an issue"},
		{Question: "Which parts?", Answer: "Server, PWA"},
	}
	if !reflect.DeepEqual(p.Answers, want) || p.IsError || p.Declined {
		t.Errorf("answers = %+v error=%v declined=%v", p.Answers, p.IsError, p.Declined)
	}
	// Another record, or none, has no answers
	for _, raw := range []string{``, `"x"`, `{"answers":{"a":"b"}}`, `{"questions":[],"answers":{"a":1}}`} {
		if got := claudeAskAnswers(json.RawMessage(raw)); got != nil {
			t.Errorf("%s: answers = %+v", raw, got)
		}
	}
}

func TestClaudeDeclinedToolResult(t *testing.T) {
	cases := []struct {
		name, rows string
		declined   bool
	}{
		{"denial kind and record", askUseRow + askRejectedRow(`,"toolDenialKind":"user-rejected","toolUseResult":"User rejected tool use"`), true},
		{"record only", askUseRow + askRejectedRow(`,"toolUseResult":"User rejected tool use"`), true},
		// Rows written before those fields: the fixed start of the result
		{"text only", askUseRow + askRejectedRow(``), true},
	}
	for _, c := range cases {
		p := foldOne(t, c.rows)
		if p.Declined != c.declined || p.IsError || p.Result != askRejectedText {
			t.Errorf("%s: declined=%v error=%v result=%q", c.name, p.Declined, p.IsError, p.Result)
		}
		if p.Detail == nil || len(p.Detail.Questions) != 2 {
			t.Errorf("%s: detail = %+v", c.name, p.Detail)
		}
	}
	// Any tool: a Bash call declined in its permission dialog
	bash := `{"type":"assistant","uuid":"a1","message":{"content":[{"type":"tool_use","id":"toolu_01ASK","name":"Bash","input":{"command":"rm -rf build"}}]}}` + "\n"
	if p := foldOne(t, bash+askRejectedRow(`,"toolDenialKind":"user-rejected","toolUseResult":"User rejected tool use"`)); !p.Declined || p.IsError {
		t.Errorf("bash: declined=%v error=%v", p.Declined, p.IsError)
	}
	// A refusal by a rule, a hook or auto mode stays an error, even with
	// the user's text in it
	for _, kind := range []string{"permission-rule", "automode-blocked", "interrupted"} {
		p := foldOne(t, askUseRow+askRejectedRow(`,"toolDenialKind":"`+kind+`","toolUseResult":"Error: refused"`))
		if p.Declined || !p.IsError {
			t.Errorf("%s: declined=%v error=%v", kind, p.Declined, p.IsError)
		}
	}
	failed := `{"type":"user","uuid":"u1","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_01ASK","is_error":true,"content":"Exit code 1"}]},"toolUseResult":"Error: Exit code 1"}` + "\n"
	if p := foldOne(t, bash+failed); p.Declined || !p.IsError {
		t.Errorf("failed: declined=%v error=%v", p.Declined, p.IsError)
	}
	// A row of several results: the row's fields name none of them, the
	// text still tells
	two := `{"type":"user","uuid":"u1","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"Exit code 1"},{"type":"tool_result","tool_use_id":"t2","is_error":true,"content":` + string(mustJSON(askRejectedText)) + `}]},"toolDenialKind":"user-rejected","toolUseResult":"User rejected tool use"}` + "\n"
	entries, _ := claudeJournal{}.Parse(strings.NewReader(two), 0)
	if len(entries) != 1 || len(entries[0].Parts) != 2 {
		t.Fatalf("two = %+v", entries)
	}
	if a, b := entries[0].Parts[0], entries[0].Parts[1]; a.Declined || !a.IsError || !b.Declined || b.IsError {
		t.Errorf("two: %+v %+v", a, b)
	}
	// A successful result whose text starts the same way is not declined
	ok := `{"type":"user","uuid":"u1","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_01ASK","content":` + string(mustJSON(askRejectedText)) + `}]}}` + "\n"
	if p := foldOne(t, bash+ok); p.Declined || p.IsError {
		t.Errorf("ok: declined=%v error=%v", p.Declined, p.IsError)
	}
}
