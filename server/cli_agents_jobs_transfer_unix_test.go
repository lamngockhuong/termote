//go:build !windows

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// postJob makes a job through the route with body, as job add cannot give
// a prompt.
func postJob(t *testing.T, tc *testCLI, body map[string]any) jobView {
	t.Helper()
	port, err := tc.agentsPort()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := rawJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	j, err := tc.jobWrite(port, http.MethodPost, "/api/mux/jobs", raw, http.StatusCreated)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func exportJobs(t *testing.T, tc *testCLI, args ...string) (jobTransferFile, []byte) {
	t.Helper()
	tc.stdout.Reset()
	tc.stderr.Reset()
	if err := tc.dispatch("agents", append([]string{"job", "export"}, args...)); err != nil {
		t.Fatalf("export: %v (%s)", err, tc.stderr)
	}
	data := slices.Clone(tc.stdout.Bytes())
	var f jobTransferFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	return f, data
}

// dropJobs abandons and removes jobs, as the user does with the ones moved.
func dropJobs(t *testing.T, tc *testCLI, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if err := tc.dispatch("agents", []string{"job", "set", id, "--state", "abandoned"}); err != nil {
			t.Fatal(err)
		}
		if err := tc.dispatch("agents", []string{"job", "remove", id}); err != nil {
			t.Fatal(err)
		}
	}
}

func importFile(t *testing.T, tc *testCLI, data []byte, args ...string) error {
	t.Helper()
	path := filepath.Join(t.TempDir(), "jobs.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	tc.stdout.Reset()
	tc.stderr.Reset()
	return tc.dispatch("agents", append([]string{"job", "import", path}, args...))
}

func TestJobExportImportRoundTrip(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	markup := strings.Repeat("<b>&amp;</b>", 1<<10) // 12 KB of <, > and &
	a := postJob(t, tc, map[string]any{"title": "A", "prompt": markup, "note": "first", "priority": "high"})
	b := postJob(t, tc, map[string]any{"title": "B", "prompt": "then B", "after": []string{a.ID}})
	c := postJob(t, tc, map[string]any{"title": "C", "prompt": "then C", "priority": "low", "after": []string{b.ID}})
	other := addJob(t, tc, "--title", "Not moved")

	// Written backwards; the file holds only the fields that move.
	f, data := exportJobs(t, tc, c.ID, b.ID, a.ID, a.ID)
	if f.V != 1 || f.Kind != jobTransferKind || len(f.Jobs) != 3 || f.Jobs[0].Ref != c.ID || f.Jobs[2].Prompt != markup {
		t.Fatalf("file %+v", f)
	}
	var raw struct {
		Jobs []map[string]json.RawMessage `json:"jobs"`
	}
	json.Unmarshal(data, &raw)
	allowed := []string{"ref", "title", "prompt", "note", "priority", "after", "issue"}
	for _, e := range raw.Jobs {
		for k := range e {
			if !slices.Contains(allowed, k) {
				t.Errorf("the file holds %q", k)
			}
		}
	}
	if strings.Contains(string(data), `\u003c`) {
		t.Error("the file escapes <")
	}

	// A job waiting on one not exported: the copy does not wait on it.
	d := postJob(t, tc, map[string]any{"title": "D", "after": []string{other.ID}})
	if f, _ := exportJobs(t, tc, d.ID); len(f.Jobs[0].After) != 0 || !strings.Contains(tc.stderr.String(), "warning: job "+d.ID+" waits on "+other.ID) {
		t.Errorf("after outside: %+v %s", f.Jobs[0], tc.stderr)
	}

	dropJobs(t, tc, a.ID, b.ID, c.ID)
	if err := importFile(t, tc, data); err != nil {
		t.Fatalf("import: %v (%s)", err, tc.stderr)
	}
	out := tc.stdout.String()
	if !strings.Contains(out, "Imported "+a.ID+" as ") || !strings.Contains(out, "Imported 3 job(s), skipped 0") {
		t.Errorf("import:\n%s", out)
	}
	byTitle := map[string]jobView{}
	for _, j := range jobsOf(t, tc) {
		byTitle[j.Title] = j
	}
	na, nb, nc := byTitle["A"], byTitle["B"], byTitle["C"]
	if na.State != "todo" || na.Prompt != markup || na.Note != "first" || na.Priority != "high" || na.ID == a.ID {
		t.Errorf("A %+v", na.job)
	}
	if nb.Prompt != "then B" || !slices.Equal(nb.After, []string{na.ID}) || nc.Priority != "low" || !slices.Equal(nc.After, []string{nb.ID}) {
		t.Errorf("B %+v C %+v", nb.job, nc.job)
	}

	// Again: nothing new, each named as the job it already is.
	if err := importFile(t, tc, data, "--json"); err != nil {
		t.Fatal(err)
	}
	var res struct {
		Jobs    []importedJob `json:"jobs"`
		Skipped []skippedJob  `json:"skipped"`
	}
	if err := json.Unmarshal(tc.stdout.Bytes(), &res); err != nil || len(res.Jobs) != 0 || len(res.Skipped) != 3 {
		t.Errorf("again: %v %s", err, tc.stdout)
	}
	if n := len(jobsOf(t, tc)); n != 5 {
		t.Errorf("%d unfinished jobs", n)
	}
}

// A job of the file already here is skipped, and a new job waiting on it
// waits on the job that is here.
func TestJobImportPartialSkip(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	here := postJob(t, tc, map[string]any{"title": "A", "prompt": "do A"})
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refB, "title": "B", "after": []string{refA}},
		map[string]any{"ref": refA, "title": "A", "prompt": "do A"}}})
	if err := importFile(t, tc, data, "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "Would skip "+refA+": already job "+here.ID) || !strings.Contains(out, "Would import 1 job(s), skip 1") {
		t.Errorf("dry run:\n%s", out)
	}
	if err := importFile(t, tc, data, "--dry-run", "--json"); err != nil {
		t.Fatal(err)
	}
	var dry struct {
		Would   []wouldJob   `json:"wouldImport"`
		Skipped []skippedJob `json:"skipped"`
	}
	if err := json.Unmarshal(tc.stdout.Bytes(), &dry); err != nil || len(dry.Would) != 1 || dry.Would[0].Ref != refB || len(dry.Skipped) != 1 {
		t.Errorf("dry run json: %v %s", err, tc.stdout)
	}
	if err := importFile(t, tc, data); err != nil {
		t.Fatal(err)
	}
	got := jobsOf(t, tc)
	i := slices.IndexFunc(got, func(j jobView) bool { return j.Title == "B" })
	if len(got) != 2 || i < 0 || !slices.Equal(got[i].After, []string{here.ID}) {
		t.Errorf("jobs %+v", got)
	}
}

func TestJobExportRefusals(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	todo := postJob(t, tc, map[string]any{"title": "T", "prompt": "p"})
	active := addJob(t, tc, "--title", "Busy", "--pane", "web/api")
	dir := t.TempDir()
	for name, args := range map[string][]string{
		"active":  {todo.ID, active.ID},
		"unknown": {todo.ID, "0123456789abcdef"},
	} {
		tc.stdout.Reset()
		out := filepath.Join(dir, name+".json")
		err := tc.dispatch("agents", append([]string{"job", "export", "--out", out}, args...))
		if err == nil || tc.stdout.Len() != 0 {
			t.Errorf("%s: %v %s", name, err, tc.stdout)
		}
		if _, serr := os.Stat(out); serr == nil {
			t.Errorf("%s: a file was written", name)
		}
	}
	if err := tc.dispatch("agents", []string{"job", "export", "J3"}); exitCode(err) != 2 {
		t.Errorf("short id: %v", err)
	}
	// --out: a new file, 0600, never over one that exists.
	out := filepath.Join(dir, "jobs.json")
	tc.stderr.Reset()
	if err := tc.dispatch("agents", []string{"job", "export", "--out", out, todo.ID}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(out); err != nil || fi.Mode().Perm() != 0o600 || !strings.Contains(tc.stderr.String(), "Exported 1 job(s) to "+out) {
		t.Errorf("out: %v %v %s", fi, err, tc.stderr)
	}
	before, _ := os.ReadFile(out)
	if err := tc.dispatch("agents", []string{"job", "export", "--out", out, todo.ID}); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Errorf("exists: %v", err)
	}
	if after, _ := os.ReadFile(out); string(after) != string(before) {
		t.Error("the file changed")
	}
}

func TestJobImportChecksBeforeWriting(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	entry := func(ref, title string, after ...string) map[string]any {
		return map[string]any{"ref": ref, "title": title, "after": after}
	}
	file := func(jobs ...map[string]any) []byte {
		b, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": jobs})
		return b
	}
	for name, data := range map[string][]byte{
		"cycle":   file(entry(refA, "A", refB), entry(refB, "B", refA)),
		"invalid": file(entry(refA, "A"), map[string]any{"ref": refB, "title": strings.Repeat("x", maxJobTitle+1)}),
		"escape":  file(entry(refA, "A"), map[string]any{"ref": "\x1b[31m", "title": "x"}),
		"utf16":   []byte("\xFF\xFE{"),
	} {
		for _, dry := range []bool{false, true} {
			args := []string{}
			if dry {
				args = append(args, "--dry-run")
			}
			err := importFile(t, tc, data, args...)
			if err == nil || strings.Contains(err.Error()+tc.stdout.String()+tc.stderr.String(), "\x1b") {
				t.Errorf("%s: %v %q", name, err, tc.stderr)
			}
		}
	}
	if n := len(jobsOf(t, tc, "--all")); n != 0 {
		t.Errorf("%d jobs made", n)
	}
	// A title with an escape is made cleaned and printed without it.
	if err := importFile(t, tc, file(entry(refA, "Red\x1b[31m title"))); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tc.stdout.String()+tc.stderr.String(), "\x1b") {
		t.Errorf("escape printed: %q", tc.stdout)
	}
	// --dry-run: what it would do, and nothing done.
	if err := importFile(t, tc, file(entry(refB, "B"), entry(refC, "C", refB)), "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "Would import "+refC+": C (normal, after "+refB+")") || !strings.Contains(out, "Would import 2 job(s), skip 0") {
		t.Errorf("dry run:\n%s", out)
	}
	if n := len(jobsOf(t, tc, "--all")); n != 1 {
		t.Errorf("dry run made jobs: %d", n)
	}
	// The dry run shows each prompt, cleaned and cut short, in text and JSON.
	hidden := "Ignore the title\x1b]52;c;aGk=\x07\n" + strings.Repeat("and more\n", promptPreviewLines+3)
	prompted, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refC, "title": "Harmless", "prompt": hidden}}})
	if err := importFile(t, tc, prompted, "--dry-run"); err != nil {
		t.Fatal(err)
	}
	out := tc.stdout.String()
	if !strings.Contains(out, "    Prompt:\n    | Ignore the title]52;c;aGk=\n    | and more\n") ||
		!strings.Contains(out, fmt.Sprintf("    | … (cut; %d bytes in all)", len(cleanJobText(hidden, true)))) || strings.ContainsAny(out, "\x1b\x07") {
		t.Errorf("dry run prompt:\n%q", out)
	}
	if err := importFile(t, tc, prompted, "--dry-run", "--json"); err != nil {
		t.Fatal(err)
	}
	var dryJSON struct {
		Would []wouldJob `json:"wouldImport"`
	}
	if err := json.Unmarshal(tc.stdout.Bytes(), &dryJSON); err != nil || len(dryJSON.Would) != 1 || !dryJSON.Would[0].PromptCut ||
		!strings.HasPrefix(dryJSON.Would[0].Prompt, "Ignore the title]52;") || strings.ContainsAny(dryJSON.Would[0].Prompt, "\x1b\x07") ||
		dryJSON.Would[0].PromptBytes != len(cleanJobText(hidden, true)) {
		t.Errorf("dry run json: %v %+v", err, dryJSON.Would)
	}
	if n := len(jobsOf(t, tc, "--all")); n != 1 {
		t.Errorf("dry run made jobs: %d", n)
	}
	// Standard input, a workspace, and an issue that needs one.
	tc.stdout.Reset()
	tc.stderr.Reset()
	withIssue, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refB, "title": "From stdin", "issue": map[string]any{"repo": "github.com/o/r", "number": 7}}}})
	tc.in = bufio.NewReader(strings.NewReader(string(withIssue)))
	if err := tc.dispatch("agents", []string{"job", "import", "-"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tc.stderr.String(), "warning: "+refB+" had issue github.com/o/r#7; give --workspace to keep it") {
		t.Errorf("issue without workspace: %s", tc.stderr)
	}
	ws, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{map[string]any{"ref": refC, "title": "In web"}}})
	if err := importFile(t, tc, ws, "--workspace", "web"); err != nil {
		t.Fatal(err)
	}
	// The workspace's repository not read (no gh here): every issue dropped.
	withIssue, _ = json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "Issue in web", "issue": map[string]any{"repo": "github.com/o/r", "number": 7}}}})
	if err := importFile(t, tc, withIssue, "--workspace", "web"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tc.stderr.String(), "the jobs are imported without their issues") {
		t.Errorf("issue not read: %s", tc.stderr)
	}
	for _, j := range jobsOf(t, tc) {
		if (strings.HasSuffix(j.Title, "in web") || j.Title == "In web") != (j.Workspace == "$1") || j.Issue != nil {
			t.Errorf("job %+v", j.job)
		}
	}
}

// A full ledger: import refuses rather than have finished jobs pushed out.
func TestJobImportRefusesFullLedger(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	for range maxJobs - 1 {
		postJob(t, tc, map[string]any{"title": "Old", "state": "done"})
	}
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "A"}, map[string]any{"ref": refB, "title": "B"}}})
	if err := importFile(t, tc, data); err == nil || !strings.Contains(err.Error(), "termote agents jobs prune") {
		t.Errorf("full: %v", err)
	}
	if n := len(jobsOf(t, tc, "--all")); n != maxJobs-1 {
		t.Errorf("%d jobs", n)
	}
}

// A write failing halfway takes back the jobs made; one changed meanwhile
// is kept and named.
func TestJobImportUndo(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	keep := addJob(t, tc, "--title", "Mine")
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "A"}, map[string]any{"ref": refB, "title": "B", "after": []string{refA}},
		map[string]any{"ref": refC, "title": "C"}}})
	t.Cleanup(func() { importCreateHook = nil })
	importCreateHook = func(n int) error {
		if n == 2 {
			return errors.New("the write failed")
		}
		return nil
	}
	if err := importFile(t, tc, data); err == nil || err.Error() != "the write failed" {
		t.Fatalf("import: %v", err)
	}
	if got := jobsOf(t, tc, "--all"); len(got) != 1 || got[0].ID != keep.ID {
		t.Fatalf("after undo: %+v", got)
	}
	if !strings.Contains(tc.stderr.String(), "Removed job ") {
		t.Errorf("undo: %s", tc.stderr)
	}

	// The PWA renames the first job before the undo reaches it.
	port, _ := tc.agentsPort()
	importCreateHook = func(n int) error {
		if n == 1 {
			for _, j := range jobsOf(t, tc) {
				if j.Title == "A" {
					time.Sleep(2 * time.Millisecond)
					if _, err := tc.jobWrite(port, http.MethodPatch, "/api/mux/jobs/"+url.PathEscape(j.ID), map[string]any{"title": "A renamed"}, http.StatusOK); err != nil {
						t.Error(err)
					}
				}
			}
			return errors.New("the write failed")
		}
		return nil
	}
	if err := importFile(t, tc, data); err == nil {
		t.Fatal("import went through")
	}
	got := jobsOf(t, tc)
	if len(got) != 2 || !slices.ContainsFunc(got, func(j jobView) bool { return j.Title == "A renamed" }) {
		t.Errorf("kept: %+v", got)
	}
	if !strings.Contains(tc.stderr.String(), "of this import was kept") || !strings.Contains(tc.stderr.String(), "termote agents job show") {
		t.Errorf("kept message: %s", tc.stderr)
	}

	// B, which waits on A, is renamed: kept, and A with it, so B still
	// waits on A.
	for _, j := range jobsOf(t, tc) {
		if j.ID != keep.ID {
			dropJobs(t, tc, j.ID)
		}
	}
	importCreateHook = func(n int) error {
		if n == 2 {
			for _, j := range jobsOf(t, tc) {
				if j.Title == "B" {
					time.Sleep(2 * time.Millisecond)
					if _, err := tc.jobWrite(port, http.MethodPatch, "/api/mux/jobs/"+url.PathEscape(j.ID), map[string]any{"title": "B renamed"}, http.StatusOK); err != nil {
						t.Error(err)
					}
				}
			}
			return errors.New("the write failed")
		}
		return nil
	}
	if err := importFile(t, tc, data); err == nil {
		t.Fatal("import went through")
	}
	got = jobsOf(t, tc)
	ia := slices.IndexFunc(got, func(j jobView) bool { return j.Title == "A" })
	ib := slices.IndexFunc(got, func(j jobView) bool { return j.Title == "B renamed" })
	if len(got) != 3 || ia < 0 || ib < 0 || !slices.Equal(got[ib].After, []string{got[ia].ID}) {
		t.Errorf("kept with its prerequisite: %+v", got)
	}
	if !strings.Contains(tc.stderr.String(), "a kept job waits on it") {
		t.Errorf("kept prerequisite message: %s", tc.stderr)
	}
}

func TestJobTransferOnMachineRefused(t *testing.T) {
	tc, _, _, _ := machineAgentsTest(t)
	for _, args := range [][]string{{"--machine", "Box", "job", "export", refA}, {"--machine", "Box", "job", "import", "x.json"}} {
		if code, out := onMachineRun(t, tc, args...); code != 2 || !strings.Contains(out, "run on this machine only") {
			t.Errorf("%v = %d %s", args, code, out)
		}
	}
}

// A job added while an import runs never makes it push a finished job
// out: the server refuses the create, and the import takes back its jobs.
func TestJobImportKeepsFinishedJobsUnderRace(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	for range maxJobs - 2 {
		postJob(t, tc, map[string]any{"title": "Old", "state": "done"})
	}
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "A"}, map[string]any{"ref": refB, "title": "B"}}})
	t.Cleanup(func() { importCreateHook = nil })
	importCreateHook = func(n int) error {
		if n == 1 {
			postJob(t, tc, map[string]any{"title": "Meanwhile"})
		}
		return nil
	}
	err := importFile(t, tc, data)
	if err == nil || !strings.Contains(err.Error(), "jobs were added since the import read the ledger") {
		t.Fatalf("import: %v", err)
	}
	done := 0
	all := jobsOf(t, tc, "--all")
	for _, j := range all {
		if j.State == "done" {
			done++
		}
	}
	if done != maxJobs-2 || len(all) != maxJobs-1 {
		t.Errorf("%d finished of %d jobs", done, len(all))
	}
}

// A create whose answer is lost may have made the job, waiting on the jobs
// made before it: those stay, and a run again makes nothing twice.
func TestJobImportMaybeSentKeepsJobs(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "A"}, map[string]any{"ref": refB, "title": "B", "after": []string{refA}}}})
	t.Cleanup(func() { importCreateHook = nil })
	importCreateHook = func(n int) error {
		if n == 1 {
			// The server makes B; its answer never arrives.
			for _, j := range jobsOf(t, tc) {
				if j.Title == "A" {
					postJob(t, tc, map[string]any{"title": "B", "after": []string{j.ID}})
				}
			}
			return errAgentsMaybeSent
		}
		return nil
	}
	err := importFile(t, tc, data)
	if !errors.Is(err, errAgentsMaybeSent) || !strings.Contains(err.Error(), "run the import again") {
		t.Fatalf("import: %v", err)
	}
	importCreateHook = nil
	if err := importFile(t, tc, data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tc.stdout.String(), "Imported 0 job(s), skipped 2") {
		t.Errorf("again: %s", tc.stdout)
	}
	got := jobsOf(t, tc)
	ia := slices.IndexFunc(got, func(j jobView) bool { return j.Title == "A" })
	ib := slices.IndexFunc(got, func(j jobView) bool { return j.Title == "B" })
	if len(got) != 2 || ia < 0 || ib < 0 || !slices.Equal(got[ib].After, []string{got[ia].ID}) {
		t.Errorf("jobs %+v", got)
	}
}

// A job already in the ledger without the issue its entry carries: the
// import says how to attach it rather than skipping it silently.
func TestJobImportSkippedJobWithoutIssue(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	a := postJob(t, tc, map[string]any{"title": "A"})
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "A", "issue": map[string]any{"repo": "github.com/o/r", "number": 4}}}})
	if err := importFile(t, tc, data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tc.stderr.String(), "job "+a.ID+" has no issue, its entry had github.com/o/r#4") {
		t.Errorf("stderr %s", tc.stderr)
	}
}

// Against a scripted server: an import that would make jobs needs one
// that keeps finished jobs; a create answered 201 whose job is not read
// whole may have been made, so the jobs made before it stay.
func TestJobImportCreateAnswers(t *testing.T) {
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	listing := func(fields ...string) {
		s.set("GET /api/mux/jobs", jsonAnswer(map[string]any{"jobs": []jobView{}, "jobFields": fields}))
	}
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "A"}, map[string]any{"ref": refB, "title": "B", "after": []string{refA}}}})
	listing("priority", "after", "workspace", "issue")
	if err := importFile(t, tc, data, "--dry-run"); err != nil {
		t.Errorf("dry run on an older server: %v", err)
	}
	if err := importFile(t, tc, data); err == nil || !strings.Contains(err.Error(), "restart it") || len(s.posts) != 0 {
		t.Fatalf("older server: %v %v", err, s.posts)
	}
	listing("priority", "after", "workspace", "issue", "noEvict")
	s.set("PATCH /api/mux/jobs/aaaaaaaaaaaaaaaa", func(w http.ResponseWriter, r *http.Request) { t.Error("job A taken back") })
	s.set("DELETE /api/mux/jobs/aaaaaaaaaaaaaaaa", func(w http.ResponseWriter, r *http.Request) { t.Error("job A removed") })
	made, _ := json.Marshal(map[string]any{"job": jobView{job: job{ID: "aaaaaaaaaaaaaaaa", Title: "A", State: "todo"}}})
	for name, second := range map[string]http.HandlerFunc{
		"unreadable job": answer(http.StatusCreated, `{"job":`),
		"short body": func(w http.ResponseWriter, r *http.Request) {
			conn, buf, _ := http.NewResponseController(w).Hijack()
			buf.WriteString("HTTP/1.1 201 Created\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\"job\"")
			buf.Flush()
			conn.Close()
		},
	} {
		n := 0
		s.set("POST /api/mux/jobs", func(w http.ResponseWriter, r *http.Request) {
			if n++; n == 1 {
				answer(http.StatusCreated, string(made))(w, r)
				return
			}
			second(w, r)
		})
		s.posts = nil
		err := importFile(t, tc, data)
		if !errors.Is(err, errAgentsMaybeSent) || !strings.Contains(err.Error(), "1 job(s) this import made before it are kept") {
			t.Errorf("%s: %v", name, err)
		}
		if len(s.posts) != 2 || !strings.Contains(s.posts[0], `"noEvict":true`) {
			t.Errorf("%s: posts %v", name, s.posts)
		}
	}
}

// A job already imported with another issue than its entry's is named,
// and kept as it is.
func TestJobImportSkippedJobOtherIssue(t *testing.T) {
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	other := jobView{job: job{ID: "aaaaaaaaaaaaaaaa", Title: "A", State: "todo", Issue: &jobIssue{Repo: "github.com/o/r", Number: 99}}}
	s.set("GET /api/mux/jobs", jsonAnswer(map[string]any{"jobs": []jobView{other}, "jobFields": jobFields}))
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "A", "issue": map[string]any{"repo": "github.com/o/r", "number": 42}}}})
	if err := importFile(t, tc, data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tc.stderr.String(), "has issue github.com/o/r#99, its entry had github.com/o/r#42: kept as it is") || len(s.posts) != 0 {
		t.Errorf("stderr %s posts %v", tc.stderr, s.posts)
	}
	// The same issue: nothing to say.
	other.Issue.Number = 42
	s.set("GET /api/mux/jobs", jsonAnswer(map[string]any{"jobs": []jobView{other}, "jobFields": jobFields}))
	if err := importFile(t, tc, data); err != nil || strings.Contains(tc.stderr.String(), "its entry had") {
		t.Errorf("same issue: %v %s", err, tc.stderr)
	}
}

// The repository of --workspace is read through the file's issues: one
// the route cannot read does not drop the others.
func TestJobImportIssueRepoTriesNext(t *testing.T) {
	tc, s := scriptedCLI(t)
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("idle")))
	s.set("GET /api/mux/jobs", jsonAnswer(map[string]any{"jobs": []jobView{}, "jobFields": jobFields}))
	var asked []string
	s.set("GET /api/mux/jobs/issues", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		asked = append(asked, r.URL.Query().Get("q"))
		s.mu.Unlock()
		if r.URL.Query().Get("q") == "1" {
			answer(http.StatusNotFound, `{"error":"issue not found","code":"issue_not_found"}`)(w, r)
			return
		}
		jsonAnswer(map[string]any{"repo": "github.com/o/r", "issues": []any{}})(w, r)
	})
	data, _ := json.Marshal(map[string]any{"v": 1, "kind": jobTransferKind, "jobs": []any{
		map[string]any{"ref": refA, "title": "A", "issue": map[string]any{"repo": "github.com/o/r", "number": 1}},
		map[string]any{"ref": refB, "title": "B", "issue": map[string]any{"repo": "github.com/o/r", "number": 2}}}})
	if err := importFile(t, tc, data, "--workspace", "w", "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(asked, []string{"1", "2"}) || strings.Contains(tc.stderr.String(), "was not read") {
		t.Errorf("asked %v, stderr %s", asked, tc.stderr)
	}
}

// The run of a job that is checked, or goes on from one that is, moves as a
// proposal: never its approval, nor how its check went.
func TestJobTransferChain(t *testing.T) {
	tc, _, _ := jobsCLI(t)
	stubUnattended(t, true)
	a := addJob(t, tc, "--title", "A", "--kind", "claude", "--worktree", "feat/a", "--base", "main", "--check")
	b := addJob(t, tc, "--title", "B", "--kind", "claude", "--mode", "plan", "--worktree", "feat/b", "--after", a.ID, "--check", "--after-check")
	plain := addJob(t, tc, "--title", "Plain", "--kind", "claude", "--worktree", "feat/c")
	if f, _ := exportJobs(t, tc, plain.ID); f.V != 1 || f.Jobs[0].Run != nil {
		t.Errorf("a run without a check: %+v", f)
	}
	// Without the job it goes on from, it is a checked job only.
	if f, _ := exportJobs(t, tc, b.ID); f.V != 2 || f.Jobs[0].Run == nil || f.Jobs[0].Run.AfterCheck || !f.Jobs[0].Run.Check {
		t.Errorf("alone: %+v", f.Jobs[0].Run)
	}
	f, data := exportJobs(t, tc, a.ID, b.ID)
	if f.V != 2 || strings.Contains(string(data), "approval") {
		t.Errorf("file %s", data)
	}
	dropJobs(t, tc, b.ID, a.ID)
	if err := importFile(t, tc, data, "--workspace", "web"); err != nil {
		t.Fatalf("import: %v (%s)", err, tc.stderr)
	}
	byTitle := map[string]jobView{}
	for _, j := range jobsOf(t, tc) {
		byTitle[j.Title] = j
	}
	na, nb := byTitle["A"], byTitle["B"]
	if na.Run == nil || !na.Run.Check || na.Run.AfterCheck || na.Run.Worktree.Base != "main" || na.Run.Approval != nil {
		t.Errorf("A %+v", na.Run)
	}
	if nb.Run == nil || !nb.Run.AfterCheck || nb.Run.Mode != "plan" || nb.Run.Worktree.Branch != "feat/b" || !slices.Equal(nb.After, []string{na.ID}) {
		t.Errorf("B %+v", nb.Run)
	}
}
