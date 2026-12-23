package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

const (
	refA = "0000000000000001"
	refB = "0000000000000002"
	refC = "0000000000000003"
)

func TestJobTransferCheckEntry(t *testing.T) {
	ok := jobTransferEntry{Ref: refA, Title: "  Fix\tthe parser ", Prompt: "do it\n", Priority: "normal", After: []string{refB, refB},
		Issue: &jobTransferIssue{Repo: "github.com/owner/repo", Number: 42}}
	got, err := checkTransferEntry(ok)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Fix the parser" || got.Prompt != "do it" || got.Priority != "" || len(got.After) != 1 {
		t.Errorf("cleaned %+v", got)
	}
	after := make([]string, maxJobAfter+1)
	for i := range after {
		after[i] = fmt.Sprintf("%016x", i+10)
	}
	for name, e := range map[string]jobTransferEntry{
		"ref escape":     {Ref: "\x1b]52;c;aGk=\x07", Title: "x"},
		"ref short":      {Ref: "abc", Title: "x"},
		"title empty":    {Ref: refA, Title: " "},
		"title long":     {Ref: refA, Title: strings.Repeat("é", maxJobTitle+1)},
		"prompt large":   {Ref: refA, Title: "x", Prompt: strings.Repeat("a", maxJobPrompt+1)},
		"note large":     {Ref: refA, Title: "x", Note: strings.Repeat("a", maxJobNote+1)},
		"after many":     {Ref: refA, Title: "x", After: after},
		"after bad":      {Ref: refA, Title: "x", After: []string{"J3"}},
		"after self":     {Ref: refA, Title: "x", After: []string{refA}},
		"priority":       {Ref: refA, Title: "x", Priority: "urgent"},
		"repo short":     {Ref: refA, Title: "x", Issue: &jobTransferIssue{Repo: "owner/repo", Number: 1}},
		"repo climbs":    {Ref: refA, Title: "x", Issue: &jobTransferIssue{Repo: "github.com/../repo", Number: 1}},
		"repo uncleaned": {Ref: refA, Title: "x", Issue: &jobTransferIssue{Repo: "GitHub.com/owner/repo", Number: 1}},
		"issue zero":     {Ref: refA, Title: "x", Issue: &jobTransferIssue{Repo: "github.com/owner/repo"}},
		"issue large":    {Ref: refA, Title: "x", Issue: &jobTransferIssue{Repo: "github.com/owner/repo", Number: issueNumberMax + 1}},
		"run kind":       {Ref: refA, Title: "x", Run: &jobTransferRun{Kind: "sh"}},
		"run alone":      {Ref: refA, Title: "x", Run: &jobTransferRun{Kind: "claude", Branch: "b", AfterCheck: true}},
		"body too large": {Ref: refA, Title: "x", Prompt: strings.Repeat(`"`, maxJobPrompt-1), Note: strings.Repeat(`\`, maxJobNote-1)},
	} {
		_, err := checkTransferEntry(e)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.ContainsAny(err.Error(), "\x1b\x07") {
			t.Errorf("%s: control characters in %q", name, err)
		}
	}
}

func TestJobTransferEncodeKeepsMarkup(t *testing.T) {
	prompt := strings.Repeat("<a href=\"x\">&</a>", 10)
	data, err := encodeJobTransfer(jobTransferFile{V: 1, Kind: jobTransferKind, Jobs: []jobTransferEntry{{Ref: refA, Title: "x", Prompt: prompt}}})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`\u003c`)) || !bytes.Contains(data, []byte("<a href")) {
		t.Errorf("escaped: %s", data)
	}
	f, err := readJobTransfer(bytes.NewReader(data))
	if err != nil || f.Jobs[0].Prompt != prompt {
		t.Errorf("round trip: %v %+v", err, f)
	}
	raw, err := rawJSON(map[string]any{"prompt": "<&>"})
	if err != nil || string(raw) != `{"prompt":"<&>"}` {
		t.Errorf("raw body %s %v", raw, err)
	}
}

func TestJobTransferRead(t *testing.T) {
	good := `{"v":1,"kind":"termote-jobs","jobs":[{"ref":"0000000000000001","title":"x"}]}`
	if _, err := readJobTransfer(strings.NewReader("\xEF\xBB\xBF" + good)); err != nil {
		t.Errorf("UTF-8 BOM: %v", err)
	}
	for name, c := range map[string]struct{ in, want string }{
		"utf16le":   {"\xFF\xFE{", "UTF-16"},
		"utf16be":   {"\xFE\xFF\x00{", "UTF-16"},
		"unknown":   {`{"v":1,"kind":"termote-jobs","jobs":[{"ref":"0000000000000001","title":"x","pane":"%1"}]}`, "newer one"},
		"newer":     {`{"v":3,"kind":"termote-jobs","jobs":[{"ref":"0000000000000001","title":"x"}]}`, "newer Termote"},
		"v zero":    {`{"kind":"termote-jobs","jobs":[{"ref":"0000000000000001","title":"x"}]}`, "not a format"},
		"kind":      {`{"v":1,"kind":"termote-tasks","jobs":[{"ref":"0000000000000001","title":"x"}]}`, "not a Termote jobs file"},
		"empty":     {`{"v":1,"kind":"termote-jobs","jobs":[]}`, "holds no jobs"},
		"broken":    {`{"v":1,`, "not a Termote jobs file"},
		"two":       {good + good, "more than one JSON value"},
		"too large": {good + strings.Repeat(" ", maxJobTransferBytes), "larger than"},
		"too many":  {`{"v":1,"kind":"termote-jobs","jobs":[` + strings.Repeat(`{"ref":"0000000000000001","title":"x"},`, maxJobs) + `{"ref":"0000000000000001","title":"x"}]}`, "more than a job ledger keeps"},
	} {
		_, err := readJobTransfer(strings.NewReader(c.in))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func fullListing(jobs ...jobView) jobsListing {
	return jobsListing{Jobs: jobs, JobFields: []string{"priority", "after", "workspace", "issue"}}
}

func transferFile(entries ...jobTransferEntry) jobTransferFile {
	return jobTransferFile{V: 1, Kind: jobTransferKind, Jobs: entries}
}

func TestPlanJobImport(t *testing.T) {
	// Written backwards: C waits on B, B on A.
	f := transferFile(
		jobTransferEntry{Ref: refC, Title: "C", After: []string{refB}},
		jobTransferEntry{Ref: refB, Title: "B", After: []string{refA}},
		jobTransferEntry{Ref: refA, Title: "A", Priority: "high"},
	)
	steps, err := planJobImport(f, fullListing(), "")
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, s := range steps {
		order = append(order, s.entry.Title)
	}
	if strings.Join(order, "") != "ABC" {
		t.Errorf("order %v", order)
	}
	// Already imported (unfinished, same title and prompt): skipped; a
	// finished one is not the same job.
	l := fullListing(jobView{job: job{ID: "aaaaaaaaaaaaaaaa", Title: "A", State: "todo"}}, jobView{job: job{ID: "bbbbbbbbbbbbbbbb", Title: "B", State: "abandoned"}})
	steps, err = planJobImport(f, l, "")
	if err != nil || steps[0].existing != "aaaaaaaaaaaaaaaa" || steps[1].existing != "" || steps[2].existing != "" {
		t.Errorf("duplicates %+v %v", steps, err)
	}

	// Into a workspace: only a job of that workspace is the same job.
	l = fullListing(jobView{job: job{ID: "aaaaaaaaaaaaaaaa", Title: "A", State: "todo", Workspace: "other"}},
		jobView{job: job{ID: "cccccccccccccccc", Title: "C", State: "todo", Workspace: "w"}})
	steps, err = planJobImport(f, l, "w")
	if err != nil || steps[0].existing != "" || steps[2].existing != "cccccccccccccccc" {
		t.Errorf("workspace %+v %v", steps, err)
	}
	// A job whose workspace was closed and opened again under a new id.
	l = fullListing(jobView{job: job{ID: "aaaaaaaaaaaaaaaa", Title: "A", State: "todo", Workspace: "old"}, WorkspaceNow: "w"})
	if steps, err = planJobImport(f, l, "w"); err != nil || steps[0].existing != "aaaaaaaaaaaaaaaa" {
		t.Errorf("workspace now %+v %v", steps, err)
	}

	many := make([]jobView, maxJobs-1)
	for i := range many {
		many[i] = jobView{job: job{ID: fmt.Sprintf("%016x", i+100), Title: "old", State: "done"}}
	}
	for name, c := range map[string]struct {
		f    jobTransferFile
		l    jobsListing
		ws   string
		want string
	}{
		"cycle": {transferFile(jobTransferEntry{Ref: refA, Title: "A", After: []string{refB}}, jobTransferEntry{Ref: refB, Title: "B", After: []string{refA}}),
			fullListing(), "", "wait on each other: " + refA + ", " + refB},
		"missing":  {transferFile(jobTransferEntry{Ref: refA, Title: "A", After: []string{refB}}), fullListing(), "", "which the file does not hold"},
		"twice":    {transferFile(jobTransferEntry{Ref: refA, Title: "A"}, jobTransferEntry{Ref: refA, Title: "B"}), fullListing(), "", "twice in the file"},
		"capacity": {transferFile(jobTransferEntry{Ref: refA, Title: "A"}, jobTransferEntry{Ref: refB, Title: "B"}), fullListing(many...), "", "pushing out finished ones"},
		"no after": {transferFile(jobTransferEntry{Ref: refA, Title: "A"}, jobTransferEntry{Ref: refB, Title: "B", After: []string{refA}}),
			jobsListing{JobFields: []string{"priority"}}, "", "does not read a job's after"},
		"no workspace": {transferFile(jobTransferEntry{Ref: refA, Title: "A"}), jobsListing{}, "w", "does not read a job's workspace"},
	} {
		if _, err := planJobImport(c.f, c.l, c.ws); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// One left: room for exactly one.
	if _, err := planJobImport(transferFile(jobTransferEntry{Ref: refA, Title: "A"}), fullListing(many...), ""); err != nil {
		t.Errorf("room for one: %v", err)
	}
	// A server without the fields is fine when the file does not use them.
	if _, err := planJobImport(transferFile(jobTransferEntry{Ref: refA, Title: "A"}), jobsListing{}, ""); err != nil {
		t.Errorf("plain: %v", err)
	}
}

func TestJobTransferEntryFields(t *testing.T) {
	j := jobView{job: job{ID: refA, Title: "T", Prompt: "P", Note: "N", Priority: "low", After: []string{refB, refC}, State: "todo",
		Workspace: "$1", CreatedBy: "cli", StartedBy: "x", Repo: "/home/u/src", ReadTS: "t",
		Issue: &jobIssue{Repo: "github.com/o/r", Number: 3, URL: "https://github.com/o/r/issues/3", State: "open", Title: "t"}}}
	e, dropped := toTransferEntry(j, map[string]bool{refA: true, refB: true})
	if len(dropped) != 1 || dropped[0] != refC || len(e.After) != 1 || e.After[0] != refB {
		t.Errorf("after %v dropped %v", e.After, dropped)
	}
	if e.Issue == nil || *e.Issue != (jobTransferIssue{Repo: "github.com/o/r", Number: 3}) {
		t.Errorf("issue %+v", e.Issue)
	}
}

func TestJobImportPromptPreview(t *testing.T) {
	if got, cut := promptPreview("Fix it\n\tthen \x1b[31mtest\u202e"); cut || got != "Fix it\nthen [31mtest" {
		t.Errorf("short: %q %v", got, cut)
	}
	if got, cut := promptPreview(""); cut || got != "" {
		t.Errorf("empty: %q %v", got, cut)
	}
	many := strings.Repeat("line\n", promptPreviewLines+5)
	if got, cut := promptPreview(many); !cut || strings.Count(got, "\n") != promptPreviewLines-1 {
		t.Errorf("many lines: %d %v", strings.Count(got, "\n"), cut)
	}
	long := strings.Repeat("é", promptPreviewRunes+10)
	if got, cut := promptPreview(long); !cut || utf8.RuneCountInString(got) != promptPreviewRunes {
		t.Errorf("long: %d %v", utf8.RuneCountInString(got), cut)
	}
	if _, cut := promptPreview(strings.Repeat("a", promptPreviewRunes)); cut {
		t.Error("exactly the limit is cut")
	}
	// Line breaks count: twelve lines of 50 runes and their eleven breaks
	// do not fit in 600.
	lines := strings.TrimSuffix(strings.Repeat(strings.Repeat("a", 50)+"\n", promptPreviewLines), "\n")
	if got, cut := promptPreview(lines); !cut || utf8.RuneCountInString(got) > promptPreviewRunes {
		t.Errorf("breaks: %d %v", utf8.RuneCountInString(got), cut)
	}
	fits := strings.TrimSuffix(strings.Repeat(strings.Repeat("a", 40)+"\n", promptPreviewLines), "\n")
	if got, cut := promptPreview(fits); cut || got != fits {
		t.Errorf("fits: %d %v", utf8.RuneCountInString(got), cut)
	}
}
