package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// termote agents job export / import: jobs to do carried to another
// machine in a file the user moves themselves. The file holds only what
// means the same on any machine: title, prompt, note, priority, the jobs
// of the same file each waits on, the GitHub issue (host/owner/repo),
// and, for a job that is checked or goes on from checked ones, the run
// proposed for it (never its approval nor a check's result: the user
// approves it again there). Never a local path, a pane, a workspace, a
// worktree's folder, an owner or a history. Import checks every entry with the ledger's own rules before
// its first write, and makes the jobs through the routes job add uses.

const (
	jobTransferKind = "termote-jobs"
	// jobTransferFormat is the file's v: adding any field to the file
	// raises it, so an older Termote refuses the file instead of dropping
	// the field. A file without a run is written as jobTransferPlain.
	jobTransferFormat = 2
	jobTransferPlain  = 1
	// maxJobTransferBytes bounds the file: the ledger full of jobs at their
	// largest, every byte escaped at worst once (the file escapes only ",
	// \ and control characters, which the ledger does not keep), with room
	// for the keys.
	maxJobTransferBytes = maxJobs*(maxJobPrompt+maxJobNote+4*maxJobTitle)*2 + 64<<10
)

// jobTransferBodyRoom is what a job's request holds besides its title,
// prompt and note, at most: 20 ids, createdBy, a workspace, a run and the keys.
const jobTransferBodyRoom = 2 << 10

const (
	jobExportUsage = "usage: termote agents job export <id>... [--out <file>]"
	jobImportUsage = "usage: termote agents job import <file | -> [--workspace <id | name>] [--dry-run] [--json]"
)

// importCreateHook, when set by a test, runs before the n-th job (from 0)
// of an import is made; an error stands for that write failing.
var importCreateHook func(n int) error

type jobTransferFile struct {
	V        int                `json:"v"`
	Kind     string             `json:"kind"`
	Exported string             `json:"exported,omitempty"`
	Jobs     []jobTransferEntry `json:"jobs"`
}

// jobTransferEntry is one job of the file. Ref is its id where it was
// exported: it ties after within the file and names the entry in messages,
// and is never sent to a server.
type jobTransferEntry struct {
	Ref      string            `json:"ref"`
	Title    string            `json:"title"`
	Prompt   string            `json:"prompt,omitempty"`
	Note     string            `json:"note,omitempty"`
	Priority string            `json:"priority,omitempty"`
	After    []string          `json:"after,omitempty"`
	Issue    *jobTransferIssue `json:"issue,omitempty"`
	Run      *jobTransferRun   `json:"run,omitempty"`
}

// jobTransferRun is the run proposed for a job, as job add sends it. Only a
// run with check or afterCheck is in the file.
type jobTransferRun struct {
	Kind       string `json:"kind"`
	Mode       string `json:"mode,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Base       string `json:"base,omitempty"`
	Setup      string `json:"setup,omitempty"`
	Check      bool   `json:"check,omitempty"`
	AfterCheck bool   `json:"afterCheck,omitempty"`
}

type jobTransferIssue struct {
	// Repo is host/owner/repo, as the ledger keeps it.
	Repo   string `json:"repo"`
	Number int    `json:"number"`
}

// checkTransferEntry checks e with the ledger's own rules and returns it
// as the ledger would keep it (text cleaned, after without duplicates).
func checkTransferEntry(e jobTransferEntry) (jobTransferEntry, error) {
	if !validTemplateID(e.Ref) {
		return e, fmt.Errorf("a job's ref %q is not a job id (16 hex digits)", plainText(e.Ref))
	}
	fail := func(err error) (jobTransferEntry, error) {
		return e, fmt.Errorf("job %s of the file: %v", e.Ref, err)
	}
	var err error
	if e.Title, err = validJobTitle(e.Title); err != nil {
		return fail(err)
	}
	raw := e.Prompt
	if e.Prompt, err = validJobPrompt(raw); err != nil {
		return fail(err)
	}
	if e.Run != nil && (hidesText(raw) || hidesText(e.Prompt)) {
		// As the server refuses it (checkRunPrompt), before any job is made.
		return fail(errRunPromptHidden)
	}
	if e.Note, err = validJobNote(e.Note); err != nil {
		return fail(err)
	}
	if e.Priority != "" {
		if e.Priority, err = validJobPriority(e.Priority); err != nil {
			return fail(errors.New("the priority is high, normal or low"))
		}
	}
	for _, a := range e.After {
		if !validTemplateID(a) {
			return fail(fmt.Errorf("it waits on %q, which is not a job id", plainText(a)))
		}
	}
	if e.After, err = validJobAfter(e.Ref, e.After); err != nil {
		return fail(err)
	}
	// The request that makes the job, with room for the fields import adds
	// (after's ids, createdBy, workspace), fits the route's body limit.
	if body, err := rawJSON(map[string]string{"title": e.Title, "prompt": e.Prompt, "note": e.Note}); err != nil || len(body)+jobTransferBodyRoom > jobBody {
		return fail(errors.New("its prompt and note, once written as a request, are larger than the server takes in one: shorten them"))
	}
	if i := e.Issue; i != nil {
		r, ok := parseRepoString(i.Repo)
		if !ok || r.String() != i.Repo {
			return fail(fmt.Errorf("its issue's repository %q is not host/owner/repo", plainText(i.Repo)))
		}
		if i.Number < 1 || i.Number > issueNumberMax {
			return fail(errors.New("its issue number is out of range"))
		}
	}
	if e.Run != nil {
		raw, err := rawJSON(e.Run)
		if err == nil {
			_, _, err = parseRunInput(raw)
		}
		if err != nil {
			return fail(err)
		}
		if e.Run.AfterCheck && len(e.After) == 0 {
			return fail(errRunChainAfter)
		}
	}
	return e, nil
}

// encodeJobTransfer is f as the file holds it: <, > and & as they are, so
// a prompt keeps its size.
func encodeJobTransfer(f jobTransferFile) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(f); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// rawJSON is v as a request body, without HTML escaping: agentsCallOn
// sends a json.RawMessage as it is.
func rawJSON(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return json.RawMessage(bytes.TrimRight(b.Bytes(), "\n")), nil
}

// toTransferEntry is job j as the file holds it, its after kept to the
// jobs of set; dropped lists the others.
func toTransferEntry(j jobView, set map[string]bool) (e jobTransferEntry, dropped []string) {
	e = jobTransferEntry{Ref: j.ID, Title: j.Title, Prompt: j.Prompt, Note: j.Note, Priority: j.Priority}
	for _, a := range j.After {
		if set[a] {
			e.After = append(e.After, a)
		} else {
			dropped = append(dropped, a)
		}
	}
	if j.Issue != nil {
		e.Issue = &jobTransferIssue{Repo: j.Issue.Repo, Number: j.Issue.Number}
	}
	if r := j.Run; r != nil && r.Worktree != nil && (r.Check || r.AfterCheck) {
		// Without a job of the file to wait on, there is none to go on from.
		e.Run = &jobTransferRun{Kind: r.Kind, Mode: r.Mode, Branch: r.Worktree.Branch, Base: r.Worktree.Base, Setup: r.Setup,
			Check: r.Check, AfterCheck: r.AfterCheck && len(e.After) > 0}
	}
	return e, dropped
}

// transferWarn prints a warning on stderr, keeping stdout for the file or
// the JSON.
func (c *cli) transferWarn(format string, a ...any) string {
	msg := fmt.Sprintf(format, a...)
	fmt.Fprintf(c.errOut, "%s %s\n", c.paint(ansiYellow, "warning:"), msg)
	return msg
}

func (c *cli) agentsJobExport(args []string) error {
	var out string
	fs := c.newFlagSet("agents job export")
	fs.StringVar(&out, "out", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) == 0 {
		return usageError("job export takes one or more job ids\n%s", jobExportUsage)
	}
	var ids []string
	for _, id := range pos {
		if !validTemplateID(id) {
			return usageError("%q is not a job id (16 hex digits; see: termote agents jobs)\n%s", plainText(id), jobExportUsage)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if out != "" {
		if _, err := os.Lstat(out); err == nil {
			return fmt.Errorf("%s exists already: name a new file", plainText(out))
		}
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	l, err := c.jobsListingGet(port, true)
	if err != nil {
		return err
	}
	if l.ReadOnly {
		return errors.New("the server lists the jobs without their prompts (saved by a newer Termote): update Termote on this machine (termote update)")
	}
	set := make(map[string]bool, len(ids))
	jobs := make([]jobView, 0, len(ids))
	for _, id := range ids {
		j, ok := findJob(l.Jobs, id)
		if !ok {
			return fmt.Errorf("no job %s; see: termote agents jobs --all", plainText(id))
		}
		if j.State != "todo" {
			return fmt.Errorf("job %s is %s; only a job to do (todo) is exported", plainText(j.ID), plainText(j.State))
		}
		set[id] = true
		jobs = append(jobs, j)
	}
	f := jobTransferFile{V: jobTransferPlain, Kind: jobTransferKind, Exported: time.Now().UTC().Format(time.RFC3339)}
	for _, j := range jobs {
		e, dropped := toTransferEntry(j, set)
		if _, err := checkTransferEntry(e); err != nil {
			return err
		}
		if e.Run != nil {
			f.V = jobTransferFormat
		}
		for _, d := range dropped {
			c.transferWarn("job %s waits on %s, which is not exported: the copy does not wait on it", plainText(j.ID), plainText(d))
		}
		f.Jobs = append(f.Jobs, e)
	}
	data, err := encodeJobTransfer(f)
	if err != nil {
		return err
	}
	if len(data) > maxJobTransferBytes {
		return fmt.Errorf("the file would be larger than %d bytes", maxJobTransferBytes)
	}
	if out == "" {
		_, err := c.out.Write(data)
		return err
	}
	// O_EXCL: never over a file that exists, nor through a link. 0600 holds
	// on POSIX; on Windows the file takes its folder's ACL.
	fh, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s exists already: name a new file", plainText(out))
		}
		return fmt.Errorf("creating %s: %v", plainText(out), err)
	}
	_, err = fh.Write(data)
	if cerr := fh.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(out)
		return fmt.Errorf("writing %s: %v", plainText(out), err)
	}
	fmt.Fprintf(c.errOut, "Exported %d job(s) to %s\n", len(f.Jobs), plainText(out))
	return nil
}

// readJobTransfer reads a jobs file from r, refusing one too large, in
// UTF-16, with a field this Termote does not know, of another kind or of a
// newer format.
func readJobTransfer(r io.Reader) (jobTransferFile, error) {
	var f jobTransferFile
	b, err := io.ReadAll(io.LimitReader(r, maxJobTransferBytes+1))
	if err != nil {
		return f, fmt.Errorf("reading the file: %v", err)
	}
	if len(b) > maxJobTransferBytes {
		return f, fmt.Errorf("the file is larger than %d bytes, more than a full job ledger", maxJobTransferBytes)
	}
	if bytes.HasPrefix(b, []byte{0xFF, 0xFE}) || bytes.HasPrefix(b, []byte{0xFE, 0xFF}) {
		return f, errors.New("the file is UTF-16 (PowerShell >): write it with --out, or save it as UTF-8")
	}
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		if strings.Contains(err.Error(), "unknown field") {
			return f, errors.New("the file has fields this Termote does not know: it may be from a newer one (termote update)")
		}
		return f, fmt.Errorf("the file is not a Termote jobs file: %s", plainText(err.Error()))
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return f, errors.New("the file is not a Termote jobs file: it holds more than one JSON value")
	}
	switch {
	case f.Kind != jobTransferKind:
		return f, fmt.Errorf("the file is not a Termote jobs file (kind %q, not %q)", plainText(f.Kind), jobTransferKind)
	case f.V > jobTransferFormat:
		return f, errors.New("the file was written by a newer Termote: update Termote on this machine (termote update)")
	case f.V < 1:
		return f, errors.New("the file is not a Termote jobs file: its v is not a format")
	case len(f.Jobs) == 0:
		return f, usageError("the file holds no jobs")
	case len(f.Jobs) > maxJobs:
		return f, fmt.Errorf("the file holds %d jobs, more than a job ledger keeps (%d)", len(f.Jobs), maxJobs)
	}
	return f, nil
}

// jobImportStep is one entry of the file, in the order import makes them:
// existing names the unfinished job it already is (made by an earlier
// import), which is skipped.
type jobImportStep struct {
	entry    jobTransferEntry
	existing string
	// existingIssue is the issue of the job already in the ledger.
	existingIssue *jobIssue
}

// planJobImport checks every entry of f against the ledger as listed (every
// job, l from ?all=1): the order that makes each job after those it waits
// on, the jobs it already is, the room left and the fields the server
// reads. It writes nothing.
func planJobImport(f jobTransferFile, l jobsListing, workspace string) ([]jobImportStep, error) {
	byRef := make(map[string]jobTransferEntry, len(f.Jobs))
	var refs []string
	for _, e := range f.Jobs {
		e, err := checkTransferEntry(e)
		if err != nil {
			return nil, err
		}
		if _, dup := byRef[e.Ref]; dup {
			return nil, fmt.Errorf("job %s is twice in the file", e.Ref)
		}
		byRef[e.Ref] = e
		refs = append(refs, e.Ref)
	}
	for _, ref := range refs {
		for _, a := range byRef[ref].After {
			if _, ok := byRef[a]; !ok {
				return nil, fmt.Errorf("job %s of the file waits on %s, which the file does not hold", ref, a)
			}
		}
	}
	// In the file's order, each job once those it waits on are placed.
	placed := map[string]bool{}
	var order []string
	for len(order) < len(refs) {
		progress := false
		for _, ref := range refs {
			if placed[ref] || slices.ContainsFunc(byRef[ref].After, func(a string) bool { return !placed[a] }) {
				continue
			}
			placed[ref] = true
			order = append(order, ref)
			progress = true
		}
		if !progress {
			var left []string
			for _, ref := range refs {
				if !placed[ref] {
					left = append(left, ref)
				}
			}
			return nil, fmt.Errorf("the jobs of the file wait on each other: %s", strings.Join(left, ", "))
		}
	}
	// A job already in the ledger, unfinished, with the same title and
	// prompt (in the workspace imported to, when one is given) is the same
	// job: a run stopped halfway is run again safely.
	used := map[string]bool{}
	steps := make([]jobImportStep, 0, len(order))
	create := 0
	needs := map[string]bool{}
	for _, ref := range order {
		e := byRef[ref]
		st := jobImportStep{entry: e}
		for _, j := range l.Jobs {
			if !jobFinished(j.State) && !used[j.ID] && j.Title == e.Title && j.Prompt == e.Prompt &&
				(workspace == "" || j.Workspace == workspace || j.WorkspaceNow == workspace) {
				st.existing = j.ID
				st.existingIssue = j.Issue
				used[j.ID] = true
				break
			}
		}
		if st.existing == "" {
			create++
			if e.Priority != "" {
				needs["priority"] = true
			}
			if len(e.After) > 0 {
				needs["after"] = true
			}
			if e.Run != nil && e.Run.AfterCheck {
				needs["afterCheck"] = true
			}
		}
		steps = append(steps, st)
	}
	if len(l.Jobs)+create > maxJobs {
		return nil, fmt.Errorf("importing %d jobs would take the ledger past the %d jobs it keeps (it has %d), pushing out finished ones: remove finished jobs first (termote agents jobs prune)",
			create, maxJobs, len(l.Jobs))
	}
	if workspace != "" && create > 0 {
		needs["workspace"] = true
	}
	for _, field := range []string{"priority", "after", "workspace", "afterCheck"} {
		if needs[field] && !slices.Contains(l.JobFields, field) {
			return nil, fmt.Errorf("the server does not read a job's %s yet: update Termote on this machine (termote update) and restart it", field)
		}
	}
	return steps, nil
}

// workspaceIssueRepo is the repository (host/owner/repo) whose issues the
// jobs of workspace ws take, read through the PWA's issue route with
// issue n.
func (c *cli) workspaceIssueRepo(port int, ws string, n int) (string, error) {
	q := url.Values{"workspace": {ws}, "q": {strconv.Itoa(n)}}
	var out struct {
		Repo string `json:"repo"`
	}
	if err := c.agentsGet(port, "/api/mux/jobs/issues?"+q.Encode(), &out); err != nil {
		return "", err
	}
	if _, ok := parseRepoString(out.Repo); !ok {
		return "", errors.New("unexpected answer from the server")
	}
	return out.Repo, nil
}

type importedJob struct {
	Ref   string `json:"ref"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

// wouldJob is a job a dry run would make, its prompt shown cut short so the
// user sees what an agent would be given before importing it.
type wouldJob struct {
	Ref    string `json:"ref"`
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	// PromptBytes: the whole prompt's size; PromptCut: Prompt is its start.
	PromptBytes int  `json:"promptBytes"`
	PromptCut   bool `json:"promptCut,omitempty"`
}

// issueRepoTries is how many of the file's issues an import reads at most
// to learn the repository of --workspace.
const issueRepoTries = 3

// The start of a prompt a dry run shows: this many lines, this many runes.
const (
	promptPreviewLines = 12
	promptPreviewRunes = 600
)

// promptPreview is the start of prompt p, each line without control or
// hidden characters, and whether it was cut.
func promptPreview(p string) (string, bool) {
	lines := strings.Split(p, "\n")
	cut := len(lines) > promptPreviewLines
	if cut {
		lines = lines[:promptPreviewLines]
	}
	left := promptPreviewRunes
	var out []string
	for i, l := range lines {
		l = plainText(l)
		// The line break before a line counts toward the limit too.
		if i > 0 {
			if left == 0 {
				cut = true
				break
			}
			left--
		}
		if n := utf8.RuneCountInString(l); n > left {
			out = append(out, cutRunes(l, left))
			cut = true
			break
		} else {
			left -= n
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n"), cut
}

type skippedJob struct {
	Ref string `json:"ref"`
	ID  string `json:"id"`
}

func (c *cli) agentsJobImport(args []string) error {
	var ws string
	dryRun, asJSON := false, false
	fs := c.newFlagSet("agents job import")
	fs.StringVar(&ws, "workspace", "", "")
	fs.BoolVar(&dryRun, "dry-run", false, "")
	fs.BoolVar(&asJSON, "json", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError("job import takes one file, or - for standard input\n%s", jobImportUsage)
	}
	var src io.Reader = c.in
	if pos[0] != "-" {
		fh, err := os.Open(pos[0])
		if err != nil {
			return fmt.Errorf("opening %s: %v", plainText(pos[0]), errors.Unwrap(err))
		}
		defer fh.Close()
		src = fh
	}
	f, err := readJobTransfer(src)
	if err != nil {
		return err
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	s, err := c.agentsSnapshot(port)
	if err != nil {
		return err
	}
	var group Group
	if ws != "" {
		if group, err = resolveGroup(s, ws); err != nil {
			return err
		}
	}
	l, err := c.jobsListingGet(port, true)
	if err != nil {
		return err
	}
	if l.ReadOnly {
		return errors.New("the jobs were saved by a newer Termote: update Termote on this machine (termote update)")
	}
	wsID := ""
	if ws != "" {
		wsID = group.ID
	}
	steps, err := planJobImport(f, l, wsID)
	if err != nil {
		return err
	}
	warnings := []string{}
	warn := func(format string, a ...any) { warnings = append(warnings, c.transferWarn(format, a...)) }
	var skipped []skippedJob
	ids := map[string]string{}
	withIssue := []int{}
	for i, st := range steps {
		e := st.entry
		if st.existing != "" {
			skipped = append(skipped, skippedJob{Ref: e.Ref, ID: st.existing})
			ids[e.Ref] = st.existing
			warn("%s is already job %s", e.Ref, plainText(st.existing))
			// Told, never changed: the job may be one the user made, and
			// job set --issue reads the number in the job's own workspace.
			if old := st.existingIssue; e.Issue != nil && old == nil {
				warn("job %s has no issue, its entry had %s#%d: attach it yourself if it belongs there (termote agents job set, in a workspace of that repository, while no agent or worktree is bound to the job)",
					plainText(st.existing), plainText(e.Issue.Repo), e.Issue.Number)
			} else if e.Issue != nil && (!strings.EqualFold(old.Repo, e.Issue.Repo) || old.Number != e.Issue.Number) {
				warn("job %s has issue %s#%d, its entry had %s#%d: kept as it is",
					plainText(st.existing), plainText(old.Repo), old.Number, plainText(e.Issue.Repo), e.Issue.Number)
			}
			continue
		}
		if e.Issue != nil {
			if ws == "" {
				warn("%s had issue %s#%d; give --workspace to keep it", e.Ref, plainText(e.Issue.Repo), e.Issue.Number)
				steps[i].entry.Issue = nil
			} else {
				withIssue = append(withIssue, i)
			}
		}
	}
	if len(withIssue) > 0 {
		// The route reads the repository through one issue: one closed,
		// missing or slow issue must not drop the others, so a few are tried.
		var repo string
		var err error
		tried := map[int]bool{}
		for _, i := range withIssue {
			n := steps[i].entry.Issue.Number
			if tried[n] {
				continue
			}
			if len(tried) == issueRepoTries {
				break
			}
			tried[n] = true
			if repo, err = c.workspaceIssueRepo(port, group.ID, n); err == nil {
				break
			}
		}
		if err != nil {
			warn("the repository of workspace %s was not read (%v): the jobs are imported without their issues", workspaceText(s, group.ID), err)
		}
		kept := 0
		for _, i := range withIssue {
			e := steps[i].entry
			switch {
			case err != nil:
				steps[i].entry.Issue = nil
			case !strings.EqualFold(e.Issue.Repo, repo):
				warn("%s had issue %s#%d, of another repository than workspace %s's (%s): imported without it",
					e.Ref, plainText(e.Issue.Repo), e.Issue.Number, workspaceText(s, group.ID), plainText(repo))
				steps[i].entry.Issue = nil
			default:
				kept++
			}
		}
		if kept > 0 && !slices.Contains(l.JobFields, "issue") {
			return errors.New("the server does not make jobs from issues yet: update Termote on this machine (termote update) and restart it")
		}
		if kept > 0 && dryRun {
			warn("a dry run does not read each issue: one that is closed or missing is reported by the import")
		}
	}
	if dryRun {
		return c.importDryRun(steps, skipped, warnings, asJSON)
	}
	creates := slices.ContainsFunc(steps, func(st jobImportStep) bool { return st.existing == "" })
	if creates && !slices.Contains(l.JobFields, "noEvict") {
		return errors.New("the running server could push finished jobs out for this import: update Termote on this machine (termote update) and restart it")
	}
	by := c.selfKey(s)
	var made []jobView
	var imported []importedJob
	progress := c.out
	if asJSON {
		progress = c.errOut
	}
	for _, st := range steps {
		if st.existing != "" {
			continue
		}
		e := st.entry
		body := map[string]any{"title": e.Title}
		if e.Prompt != "" {
			body["prompt"] = e.Prompt
		}
		if e.Note != "" {
			body["note"] = e.Note
		}
		if e.Priority != "" {
			body["priority"] = e.Priority
		}
		if len(e.After) > 0 {
			after := make([]string, len(e.After))
			for i, a := range e.After {
				after[i] = ids[a]
			}
			body["after"] = after
		}
		if e.Run != nil {
			body["run"] = e.Run
		}
		if by != "" {
			body["createdBy"] = by
		}
		if ws != "" {
			body["workspace"] = group.ID
		}
		// Checked by the server under its lock: a job added since the
		// listing never makes this create drop a finished job.
		body["noEvict"] = true
		j, err := c.importCreate(port, len(made), body)
		if errors.Is(err, errAgentsMaybeSent) {
			// The job may exist, waiting on the jobs made before it: they
			// stay, and a run again skips each job already made.
			return fmt.Errorf("%w; job %s may have been made, and the %d job(s) this import made before it are kept: run the import again, which skips every job already made that is still unfinished",
				err, e.Ref, len(made))
		}
		if err != nil {
			c.undoImport(port, made)
			if strings.Contains(err.Error(), "too_many_jobs") {
				return fmt.Errorf("%v: jobs were added since the import read the ledger; remove finished jobs first (termote agents jobs prune)", err)
			}
			return err
		}
		c.recordRemoteJob(j.ID)
		ids[e.Ref] = j.ID
		fmt.Fprintf(progress, "Imported %s as %s: %s (%s)\n", e.Ref, plainText(j.ID), plainText(j.Title), jobOrderText(j))
		if e.Issue != nil {
			patch := map[string]any{"issue": e.Issue.Number, "updated": j.Updated.Format(time.RFC3339Nano)}
			v, err := c.jobWriteWithin(port, http.MethodPatch, "/api/mux/jobs/"+url.PathEscape(j.ID), patch, http.StatusOK, agentsWriteTimeout)
			switch {
			case errors.Is(err, errAgentsMaybeSent) || errors.Is(err, errAgentsAnswerLost):
				warn("job %s was imported; whether issue %s#%d was attached is not known (%v): see termote agents job show %s",
					plainText(j.ID), plainText(e.Issue.Repo), e.Issue.Number, err, shellArg(j.ID))
			case err != nil:
				warn("job %s was imported without issue %s#%d: %v", plainText(j.ID), plainText(e.Issue.Repo), e.Issue.Number, err)
			default:
				j = v
			}
		}
		made = append(made, j)
		imported = append(imported, importedJob{Ref: e.Ref, ID: j.ID, Title: j.Title})
	}
	if asJSON {
		if imported == nil {
			imported = []importedJob{}
		}
		if skipped == nil {
			skipped = []skippedJob{}
		}
		return c.agentsJSON(map[string]any{"jobs": imported, "skipped": skipped, "warnings": warnings})
	}
	c.infof("Imported %d job(s), skipped %d", len(imported), len(skipped))
	return nil
}

// importCreate makes one job of an import, its body sent as written: a
// prompt full of <, > and & escaped by json.Marshal could pass the route's
// body limit.
func (c *cli) importCreate(port, n int, body map[string]any) (jobView, error) {
	if importCreateHook != nil {
		if err := importCreateHook(n); err != nil {
			return jobView{}, err
		}
	}
	raw, err := rawJSON(body)
	if err != nil {
		return jobView{}, err
	}
	r, err := c.agentsCall(port, http.MethodPost, "/api/mux/jobs", raw, agentsReadTimeout)
	if errors.Is(err, errAgentsAnswerLost) {
		return jobView{}, fmt.Errorf("%w (%v)", errAgentsMaybeSent, err)
	}
	if err != nil {
		return jobView{}, err
	}
	if r.status != http.StatusCreated {
		return jobView{}, agentsRefusal(r)
	}
	// Created, but the job it answers is unreadable: it was made.
	j, err := c.jobReply(r)
	if err != nil {
		return jobView{}, fmt.Errorf("%w (%v)", errAgentsMaybeSent, err)
	}
	c.noteRemoteJobs([]jobView{j}, false, time.Time{})
	return j, nil
}

// undoImport takes back the jobs an import made, newest first, each as it
// last read it: one changed meanwhile (the PWA, an orchestrator) is kept
// and named, and so are the jobs of this import it waits on, since removing
// one drops it from the kept job's after.
func (c *cli) undoImport(port int, made []jobView) {
	keep := map[string]bool{}
	keepAfter := func(j jobView) {
		for _, a := range j.After {
			keep[a] = true
		}
	}
	unknown := func(err error) bool { return errors.Is(err, errAgentsMaybeSent) || errors.Is(err, errAgentsAnswerLost) }
	for i := len(made) - 1; i >= 0; i-- {
		j := made[i]
		if keep[j.ID] {
			keepAfter(j)
			c.transferWarn("job %s (%s) of this import was kept: a kept job waits on it. See: termote agents job show %s",
				plainText(j.ID), plainText(j.Title), shellArg(j.ID))
			continue
		}
		body := map[string]any{"state": "abandoned", "updated": j.Updated.Format(time.RFC3339Nano)}
		v, err := c.jobWrite(port, http.MethodPatch, "/api/mux/jobs/"+url.PathEscape(j.ID), body, http.StatusOK)
		if err != nil {
			keepAfter(j)
			if unknown(err) {
				c.transferWarn("job %s (%s) of this import may or may not be abandoned (%v); the jobs of this import it waits on are kept. Check it: termote agents job show %s",
					plainText(j.ID), plainText(j.Title), err, shellArg(j.ID))
			} else {
				c.transferWarn("job %s (%s) of this import was kept, changed since it was made: %v; the jobs of this import it waits on are kept too. See: termote agents job show %s",
					plainText(j.ID), plainText(j.Title), err, shellArg(j.ID))
			}
			continue
		}
		if _, err := c.jobDelete(port, v); err != nil {
			if unknown(err) {
				c.transferWarn("job %s (%s) of this import is abandoned and may or may not be removed (%v); check it: termote agents job show %s",
					plainText(j.ID), plainText(j.Title), err, shellArg(j.ID))
			} else {
				c.transferWarn("job %s (%s) of this import is abandoned but was not removed: %v; remove it: termote agents job remove %s",
					plainText(j.ID), plainText(j.Title), err, shellArg(j.ID))
			}
			continue
		}
		fmt.Fprintf(c.errOut, "Removed job %s again: %s\n", plainText(j.ID), plainText(j.Title))
	}
}

// importDryRun prints what an import would do, in the order it would.
func (c *cli) importDryRun(steps []jobImportStep, skipped []skippedJob, warnings []string, asJSON bool) error {
	if asJSON {
		would := []wouldJob{}
		for _, st := range steps {
			if st.existing == "" {
				prompt, cut := promptPreview(st.entry.Prompt)
				would = append(would, wouldJob{Ref: st.entry.Ref, Title: plainText(st.entry.Title), Prompt: prompt,
					PromptBytes: len(st.entry.Prompt), PromptCut: cut})
			}
		}
		if skipped == nil {
			skipped = []skippedJob{}
		}
		return c.agentsJSON(map[string]any{"wouldImport": would, "skipped": skipped, "warnings": warnings})
	}
	n := 0
	for _, st := range steps {
		e := st.entry
		if st.existing != "" {
			fmt.Fprintf(c.out, "Would skip %s: already job %s\n", e.Ref, plainText(st.existing))
			continue
		}
		n++
		parts := []string{priorityText(e.Priority)}
		if len(e.After) > 0 {
			parts = append(parts, "after "+strings.Join(e.After, " "))
		}
		if e.Issue != nil {
			parts = append(parts, "issue "+plainText(e.Issue.Repo)+"#"+strconv.Itoa(e.Issue.Number))
		}
		fmt.Fprintf(c.out, "Would import %s: %s (%s)\n", e.Ref, plainText(e.Title), strings.Join(parts, ", "))
		prompt, cut := promptPreview(e.Prompt)
		switch {
		case e.Prompt == "":
			fmt.Fprintln(c.out, "    (no prompt)")
		default:
			fmt.Fprintln(c.out, "    Prompt:")
			for _, l := range strings.Split(prompt, "\n") {
				fmt.Fprintf(c.out, "    | %s\n", l)
			}
			if cut {
				fmt.Fprintf(c.out, "    | … (cut; %d bytes in all)\n", len(e.Prompt))
			}
		}
	}
	fmt.Fprintf(c.out, "Would import %d job(s), skip %d\n", n, len(skipped))
	return nil
}
