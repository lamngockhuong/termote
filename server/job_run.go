package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A job's run configuration (job.Run): how the dispatcher (job_dispatch.go)
// starts it on its own, with no orchestrator and no client open. The CLI and
// an agent propose it (job add|set --kind --mode --worktree --base --setup --check);
// only the user approves it, from a browser signed in here or on a Termote
// this one is a machine of (canGrant), and the approval names a digest of every
// field a start reads: the repository's main checkout (never a workspace id,
// which tmux numbers again), the issue, the prompt with the issue's sentence,
// the kind, the mode, the worktree and the setup. A change to any of them
// leaves the job unapproved. A job made by the server from an approved
// template (schedules, pull request triggers) carries approvedFrom instead:
// at each dispatch the job is derived again from the template as it is now
// (deriveJob) and must match, and the template's own approval must still
// hold. Neither approvedFrom nor an approval ever comes from a request.

// jobRun is a job's run configuration.
type jobRun struct {
	Kind string `json:"kind"`
	// Mode: a permission mode of the kind's (agent_start_mode.go); "" is
	// its default.
	Mode     string      `json:"mode,omitempty"`
	Worktree *jobRunTree `json:"worktree,omitempty"`
	// Setup: full runs the workspace's worktree setup in a worktree made
	// for the job, none skips it.
	Setup string `json:"setup,omitempty"`
	// Check: once the agent says it is done, Termote runs the
	// repository's check commands in the worktree and moves the job to
	// review with their result (job_check.go). Only with a worktree, and
	// never for a job a template makes.
	Check bool `json:"check,omitempty"`
	// AfterCheck: the job goes on from the work of the jobs it waits on
	// once their check passed, not once they are done (job_chain.go). Only
	// with a worktree, and never for a job a template makes. AfterHeads:
	// the commits of those the user removed since, written by the server
	// only.
	AfterCheck   bool            `json:"afterCheck,omitempty"`
	AfterHeads   []string        `json:"afterHeads,omitempty"`
	Approval     *jobRunApproval `json:"approval,omitempty"`
	ApprovedFrom *jobRunSource   `json:"approvedFrom,omitempty"`
	// LegacyPostReview and LegacyPR are only read: a pull request trigger
	// of the review kind (its run's postReview) and a review job it made
	// (the pull request checked out detached), which this Termote no longer
	// has. Such a trigger is dropped (dropLegacyTriggers), such a job not
	// started ended (endLegacyPRJobs).
	LegacyPostReview string          `json:"postReview,omitempty"`
	LegacyPR         json.RawMessage `json:"pr,omitempty"`
}

// jobRunTree is the worktree a run makes: a new branch from base, or the
// branch's own when it exists and no base is given.
type jobRunTree struct {
	Branch string `json:"branch"`
	Base   string `json:"base,omitempty"`
}

// jobRunApproval: who approved the run (as an audit line names a client),
// when, and the digest approved.
type jobRunApproval struct {
	By     string    `json:"by"`
	At     time.Time `json:"at"`
	Digest string    `json:"digest"`
	// CheckSum: the digest of the check commands the user saw, for a run
	// with Check: the approval ends once they are others (checkSumHolds).
	CheckSum string `json:"checkSum,omitempty"`
	// After: the jobs a run with AfterCheck waited on as it was approved:
	// the approval ends once they are others (approvedAfter).
	After []string `json:"after,omitempty"`
	// Folder: the folder the user saw, where a run without a worktree
	// starts (job_run_folder.go). One without it was given before
	// approvals named it, and starts nothing.
	Folder string `json:"folder,omitempty"`
}

// jobRunSource is the approved template a server-made job came from: the
// loop that made it (source), the template's id, the template's digest when
// the job was made, and the parameters of that one run.
type jobRunSource struct {
	Source string    `json:"source"`
	ID     string    `json:"id"`
	Digest string    `json:"digest"`
	Params runParams `json:"params"`
}

// runParams are what tells one run of a template from another: when it is
// due, and a suffix for its branch (a schedule's date).
type runParams struct {
	At     time.Time `json:"at"`
	Suffix string    `json:"suffix,omitempty"`
	// A pull request trigger's run (pr_trigger_vars.go): the event that
	// made it (opened, head), the repository (host/owner/name), the number,
	// its head, its base branch, its author's id and login, and the round
	// (1 for the first). Each value is checked before the round is
	// recorded (prRunValuesOK).
	Event  string `json:"event,omitempty"`
	GHRepo string `json:"ghRepo,omitempty"`
	PR     int    `json:"pr,omitempty"`
	Head   string `json:"head,omitempty"`
	Base   string `json:"base,omitempty"`
	Author int64  `json:"author,omitempty"`
	Login  string `json:"login,omitempty"`
	Round  int    `json:"round,omitempty"`
	// Job: the id the round's job is made with, whose first characters its
	// branch ends with.
	Job string `json:"job,omitempty"`
}

// runTemplate is a job a schedule or a trigger makes, approved once: the
// rule that turns it into a job (its name and version, so a server that
// derives jobs differently never takes an old approval), and the job's
// fields.
type runTemplate struct {
	Rule      string
	Title     string
	Prompt    string
	Workspace string
	Repo      string
	Issue     *jobIssue
	Run       jobRun
}

// runTemplateSource is a loop that keeps approved templates (phase by
// phase: schedules, pull request triggers).
type runTemplateSource interface {
	runTemplate(id string) (runTemplate, bool)
}

// runParamsChecker is a source that also checks a run's parameters
// against its template as it is now (a pull request's author still in
// the trigger's allowlist).
type runParamsChecker interface {
	runParamsOK(id string, p runParams) bool
}

const (
	runSetupFull = "full"
	runSetupNone = "none"
)

var (
	errRunInvalid     = &codedError{"run_invalid", "invalid run configuration", http.StatusBadRequest}
	errRunUnsupported = &codedError{"run_unsupported", "this server cannot start that agent on its own", http.StatusConflict}
	errRunChanged     = &codedError{"run_changed", "the job's run changed since it was read: read it again", http.StatusConflict}
	errRunNone        = &codedError{"run_none", "the job has no run configuration", http.StatusConflict}
	errRunNoRepo      = &codedError{"run_no_repo", "a job runs on its own only in a workspace of a git repository", http.StatusConflict}
	errRunBound       = &codedError{"run_bound", "the run of a job is set only while it waits for its first agent", http.StatusConflict}
	errRunUserOnly    = &codedError{"run_user_only", "only you approve a run, from a browser signed in with the password or as a paired device", http.StatusForbidden}
	errRunRemote      = &codedError{"run_remote", "another Termote's orchestrator made or started this job: it starts it", http.StatusConflict}
	errRunPrompt      = &codedError{"run_prompt", "a job that runs on its own needs a prompt the CLI could send: not empty, never a shell command", http.StatusBadRequest}
	// errRunPromptHidden: the user approves the prompt as it is shown, so one
	// with characters its reader would not see (hidesText) is no run's.
	errRunPromptHidden = &codedError{"run_prompt_hidden", errPRProposalHidden.msg, http.StatusBadRequest}
)

// checkRunPrompt refuses a change of j, as in made it, that gives its run a
// prompt with characters its reader would not see: the one sent, before the
// ledger drops any of them (cleanJobText), and the one kept. A change of
// another part keeps a job from before as it is.
func checkRunPrompt(j job, in jobInput, run *jobRun) error {
	if j.Run == nil || in.Prompt == nil && run == nil {
		return nil
	}
	if in.Prompt != nil && hidesText(*in.Prompt) || hidesText(j.Prompt) {
		return errRunPromptHidden
	}
	return nil
}

func runInvalid(msg string) *codedError {
	return &codedError{"run_invalid", msg, http.StatusBadRequest}
}

func (r *jobRun) clone() *jobRun {
	if r == nil {
		return nil
	}
	c := *r
	if r.Worktree != nil {
		w := *r.Worktree
		c.Worktree = &w
	}
	if r.Approval != nil {
		a := *r.Approval
		a.After = slices.Clone(a.After)
		c.Approval = &a
	}
	if r.ApprovedFrom != nil {
		s := *r.ApprovedFrom
		c.ApprovedFrom = &s
	}
	c.AfterHeads = slices.Clone(r.AfterHeads)
	c.LegacyPR = bytes.Clone(r.LegacyPR)
	return &c
}

// jobRunInput is a proposal: kind, mode, worktree, setup, check and afterCheck. approval and
// approvedFrom are named only to be refused.
type jobRunInput struct {
	Kind         string          `json:"kind"`
	Mode         string          `json:"mode"`
	Branch       string          `json:"branch"`
	Base         string          `json:"base"`
	Setup        string          `json:"setup"`
	Check        bool            `json:"check"`
	AfterCheck   bool            `json:"afterCheck"`
	Approval     json.RawMessage `json:"approval"`
	ApprovedFrom json.RawMessage `json:"approvedFrom"`
}

// parseRunInput reads a request's run: null clears it (clear), absent
// leaves it (nil, false), anything else is checked and returned without an
// approval.
func parseRunInput(raw json.RawMessage) (run *jobRun, clear bool, err error) {
	if len(raw) == 0 {
		return nil, false, nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, true, nil
	}
	var in jobRunInput
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil {
		return nil, false, runInvalid("run is an object: kind, mode, branch, base, setup, check, afterCheck")
	}
	if len(in.Approval) > 0 || len(in.ApprovedFrom) > 0 {
		return nil, false, runInvalid("only the user approves a run, in the PWA")
	}
	if _, ok := agentStartArgs[in.Kind]; !ok {
		return nil, false, runInvalid("run.kind is claude, codex or opencode")
	}
	_, mode, err := agentModeArgs(in.Kind, in.Mode)
	if err != nil {
		return nil, false, runInvalid("run.mode is not a mode of that kind")
	}
	if mode == "default" {
		mode = ""
	}
	r := &jobRun{Kind: in.Kind, Mode: mode, Setup: runSetupFull}
	switch in.Setup {
	case "", runSetupFull:
	case runSetupNone:
		r.Setup = runSetupNone
	default:
		return nil, false, runInvalid("run.setup is full or none")
	}
	switch {
	case in.Branch == "" && in.Base != "":
		return nil, false, runInvalid("run.base needs run.branch")
	case in.Branch != "" && (!validBranchName(in.Branch) || !validBase(in.Base)):
		return nil, false, runInvalid("run.branch or run.base is not a valid branch name")
	case in.Branch != "":
		r.Worktree = &jobRunTree{Branch: in.Branch, Base: in.Base}
	}
	if r.Check = in.Check; r.Check && r.Worktree == nil {
		return nil, false, runInvalid("run.check needs run.branch: the check runs in the job's own worktree")
	}
	if r.AfterCheck = in.AfterCheck; r.AfterCheck && r.Worktree == nil {
		return nil, false, runInvalid("run.afterCheck needs run.branch: the job goes on in a worktree of its own")
	}
	return r, false, nil
}

// applyRunInput sets or clears j's run, as a proposal: only while it waits
// for its first agent. A run set again drops any approval.
func applyRunInput(j *job, run *jobRun, clear bool) error {
	if run == nil && !clear {
		return nil
	}
	if j.State != "todo" || j.Agent != nil || j.Worktree != nil {
		return errRunBound
	}
	if clear {
		j.Run = nil
		return nil
	}
	if j.Run != nil && j.Run.ApprovedFrom != nil {
		// A server-made job's run is its template's.
		return errRunBound
	}
	if j.Run != nil && run.AfterCheck {
		run.AfterHeads = j.Run.AfterHeads
	}
	j.Run = run
	return nil
}

// runPrompt is the prompt the dispatcher sends: the issue's sentence first.
func runPrompt(j job) string {
	if j.Issue == nil {
		return j.Prompt
	}
	return withIssueLine(issueLine(*j.Issue), j.Prompt)
}

// runDigest is the digest of every field of j a dispatched start reads; ""
// without a run.
func runDigest(j job) string {
	if j.Run == nil {
		return ""
	}
	issue := ""
	if j.Issue != nil {
		issue = j.Issue.Repo + "#" + strconv.Itoa(j.Issue.Number)
	}
	tree := jobRunTree{}
	if j.Run.Worktree != nil {
		tree = *j.Run.Worktree
	}
	// postReview is always empty now: kept so the digests approved before
	// it went stay the same.
	b, _ := json.Marshal(struct {
		V          int        `json:"v"`
		Repo       string     `json:"repo"`
		Issue      string     `json:"issue"`
		Prompt     string     `json:"prompt"`
		Kind       string     `json:"kind"`
		Mode       string     `json:"mode"`
		Tree       jobRunTree `json:"tree"`
		Setup      string     `json:"setup"`
		PostReview string     `json:"postReview"`
		// Left out when off, so a digest approved before it stays the same.
		Check      bool     `json:"check,omitempty"`
		AfterCheck bool     `json:"afterCheck,omitempty"`
		AfterHeads []string `json:"afterHeads,omitempty"`
		// InPlace: a run without a worktree, approved for one folder: an
		// approval from before that names none, so its digest is another.
		InPlace bool `json:"inPlace,omitempty"`
	}{1, j.Repo, issue, runPrompt(j), j.Run.Kind, j.Run.Mode, tree, j.Run.Setup, "", j.Run.Check, j.Run.AfterCheck, j.Run.AfterHeads, j.inPlace()})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// templateDigest is the digest a template's approval names: its rule and
// the fields of every job it makes. Not the workspace: a template is kept
// by its repository's main checkout (in runDigest), and each run takes the
// workspace open on that repository then (tmux numbers its ids again): in the
// main checkout for a run without a worktree, which works there.
func templateDigest(t runTemplate) string {
	j := deriveJob(t, runParams{})
	sum := sha256.Sum256([]byte(t.Rule + "\x00" + t.Title + "\x00" + runDigest(j)))
	return hex.EncodeToString(sum[:])
}

// deriveJob is the job template t makes for one run (p): a pure function,
// computed again at each dispatch of that job and compared with it.
func deriveJob(t runTemplate, p runParams) job {
	run := t.Run.clone()
	if run == nil {
		run = &jobRun{}
	}
	run.Approval, run.ApprovedFrom, run.LegacyPostReview, run.LegacyPR = nil, nil, "", nil
	if run.Worktree != nil && p.Suffix != "" {
		run.Worktree.Branch += "-" + p.Suffix
	}
	title, prompt := t.Title, t.Prompt
	switch t.Rule {
	case scheduleRule:
		if !p.At.IsZero() {
			// The run's time as the schedule's zone reads it (p.At keeps
			// its offset through the ledger's JSON).
			title += " " + p.At.Format(scheduleTitleTime)
		}
	case prEventRule:
		// No event (templateDigest's call): the template as saved.
		if p.PR > 0 {
			title, prompt = prJobTitle(t.Title, p), fillPRPrompt(t.Prompt, p)
			if run.Worktree != nil {
				run.Worktree.Branch += prBranchSuffix(p)
			}
		}
	}
	j := job{Title: title, Prompt: prompt, State: "todo", Workspace: t.Workspace, Repo: t.Repo, Run: run}
	if t.Issue != nil {
		i := *t.Issue
		j.Issue = &i
	}
	return j
}

// runApproved: j's run is approved as it is now. A server-made job is
// checked against its template (derivedApproved) by the dispatcher, and a
// run with Check against the check commands as they are now (checkSumHolds).
// A run without a worktree is approved for one folder; whether it would start
// there is folderMoved's and startGroup's.
func runApproved(j job) bool {
	return j.Run != nil && j.Run.ApprovedFrom == nil && j.Run.Approval != nil && j.Run.Approval.Digest == runDigest(j) && approvedAfter(j) &&
		(!j.inPlace() || j.Run.Approval.Folder != "")
}

// derivedApproved: server-made job j matches the job its template, as
// approved now, makes for its run.
func derivedApproved(sources map[string]runTemplateSource, j job) bool {
	if j.Run == nil || j.Run.ApprovedFrom == nil {
		return false
	}
	from := j.Run.ApprovedFrom
	src := sources[from.Source]
	if src == nil {
		return false
	}
	t, ok := src.runTemplate(from.ID)
	if !ok || t.Run.Approval == nil {
		return false
	}
	if c, ok := src.(runParamsChecker); ok && !c.runParamsOK(from.ID, from.Params) {
		return false
	}
	digest := templateDigest(t)
	if t.Run.Approval.Digest != digest || from.Digest != digest {
		return false
	}
	want := deriveJob(t, from.Params)
	want.Run.ApprovedFrom = from
	// The workspace is not compared: runDigest holds the repository, and
	// the dispatcher starts the job only in a workspace showing it, and one
	// without a worktree only in its main checkout (startGroup).
	return want.Title == j.Title && runDigest(want) == runDigest(j)
}

// createDerived adds the job template t of source makes for run p, with its
// approvedFrom: only the server's own loops call it. With jobID, the job
// gets that id, and a job of the ledger with it, or one made already for
// the same run of the same template, is returned instead (made is false):
// a loop that recorded the id before the call makes it again safely after
// a restart.
func (s *jobStore) createDerived(t runTemplate, source, id string, p runParams, jobID string) (j job, made bool, err error) {
	if t.Run.Approval == nil || t.Run.Approval.Digest != templateDigest(t) {
		return job{}, false, errRunNone
	}
	j = deriveJob(t, p)
	j.ID = jobID
	j.CreatedBy = source + ":" + id
	j.Run.ApprovedFrom = &jobRunSource{Source: source, ID: id, Digest: t.Run.Approval.Digest, Params: p}
	return s.addOnce(j, func(o job) bool {
		if jobID != "" && o.ID == jobID {
			return true
		}
		f := o.Run
		return f != nil && f.ApprovedFrom != nil && f.ApprovedFrom.Source == source && f.ApprovedFrom.ID == id &&
			f.ApprovedFrom.Params.At.Equal(p.At) && f.ApprovedFrom.Params.Suffix == p.Suffix &&
			f.ApprovedFrom.Params.PR == p.PR && f.ApprovedFrom.Params.Head == p.Head && f.ApprovedFrom.Params.Round == p.Round
	})
}

// checkRunStartable is what an approval checks of j as it is, beyond the
// digest: a repository, a prompt the CLI could send, and a backend that can
// start the kind.
func (a *agentAPI) checkRunStartable(j job) error {
	if j.Run == nil {
		return errRunNone
	}
	if j.Repo == "" || j.Workspace == "" {
		return errRunNoRepo
	}
	if j.State == "todo" && j.Agent == nil && j.Worktree != nil {
		// A worktree bound to the job after its approval (or kept when its
		// agent was gone): the approval covers the run's own worktree only.
		return errRunBound
	}
	if strings.HasPrefix(j.CreatedBy, originKeyPrefix) || strings.HasPrefix(j.StartedBy, originKeyPrefix) {
		return errRunRemote
	}
	if triggerJob(j) && modeBypasses(j.Run.Kind, j.Run.Mode) {
		// Never from a trigger's save (checkPRTriggerInput): checked again
		// at every start.
		return errPRTriggerBypass
	}
	if j.Run.Check && a.setup.checkSum(j.Repo) == "" {
		return errCheckMissing
	}
	p := runPrompt(j)
	if strings.TrimSpace(p) == "" || cleanText(p) != p || shellEscape([]string{p}) {
		return errRunPrompt
	}
	if bar := promptBar(j); bar != nil {
		return bar
	}
	if !a.unattendedSupport(j.Run.Kind).start {
		return errRunUnsupported
	}
	return nil
}

// handleJobRun serves POST /api/mux/jobs/{id}/run/approve {updated,
// digest} and /run/retry {updated}: the user's own say, from a signed-in
// browser, here or on another Termote that forwards it (canGrant). The
// approval of a run with Check names the check commands too: shown lists
// "check" and checkSum is the digest of those the page showed, so a client
// that does not know them (another Termote's older page) approves none; so
// does one of a run with AfterCheck, with "afterCheck" and the jobs it waits
// on, and of a run without a worktree, with "folder" and the folder it starts
// in (runApproval, job_chain.go).
func (a *agentAPI) handleJobRun(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	if !canGrant(r) {
		writeJobError(w, errRunUserOnly)
		return
	}
	var in runApproval
	if !decodeJobBodyOnly(w, r, &in) {
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	id := r.PathValue("id")
	if !validTemplateID(id) {
		writeJobError(w, errJobNotFound)
		return
	}
	if in.Updated == "" {
		writeJobError(w, invalidJob("updated is required"))
		return
	}
	op := r.PathValue("op")
	if op != "approve" && op != "retry" {
		writeJobError(w, errJobNotFound)
		return
	}
	by, via := auditWho(r)
	var cur job
	if op == "approve" {
		var ok bool
		if cur, ok = a.jobs.job(id); !ok {
			writeJobError(w, errJobNotFound)
			return
		}
		if err := a.approvable(cur, in); err != nil {
			writeJobError(w, err)
			return
		}
	}
	j, err := a.jobs.updateWith(id, in.Updated, func(list []job, j *job) error {
		if j.Run == nil {
			return errRunNone
		}
		switch op {
		case "approve":
			return a.jobs.approveRun(list, j, cur, in, by)
		case "retry":
			if j.Dispatch == nil || !j.Dispatch.Failed {
				return errNoChange
			}
			j.Dispatch.Failed, j.Dispatch.Fails, j.Dispatch.Error = false, 0, ""
			a.jobs.addEvent(j, "run", "retry")
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errNoChange) {
			j, _ = a.jobs.job(id)
			jsonOK(w, map[string]any{"job": a.viewJob(j)})
			return
		}
		writeJobError(w, err)
		return
	}
	auditf("job_run_"+op, "job", id, "digest", runDigest(j), "mode", cmp.Or(j.Run.Mode, "default"), "kind", j.Run.Kind, "by", by, "via", via)
	a.dispatch.wake()
	jsonOK(w, map[string]any{"job": a.viewJob(j)})
}

// runView is a job's run as a client reads it: whether its approval holds
// now, the digest an approval would name, and what keeps the dispatcher
// from it.
type runView struct {
	Approved bool   `json:"approved"`
	Digest   string `json:"digest,omitempty"`
	// Used: it was approved for one start, made already (runSpent), and the
	// job is to do again: the user approves it again.
	Used bool `json:"used,omitempty"`
	// Changed: its approval ended since, for a change (approvalEnded).
	Changed bool `json:"changed,omitempty"`
	// CLIStart: how start --job on this server takes the job (cliRunStart),
	// for a job to do: a code, or "" for a start as without a run.
	CLIStart string `json:"cliStart,omitempty"`
	// Unsupported: this server cannot start the kind on its own.
	Unsupported bool `json:"unsupported,omitempty"`
	// Blocked: the code of what keeps the run from an approval or a start
	// as the job is now (checkRunStartable), "" when nothing does.
	Blocked string `json:"blocked,omitempty"`
	// NoResume: an answer to an agent of this kind that is gone moves the
	// job back to todo instead of resuming it.
	NoResume bool `json:"noResume,omitempty"`
	// Loosens: the mode loosens the agent's permissions (bypass among
	// them): the approval card warns that a worktree is no boundary.
	Loosens bool `json:"loosens,omitempty"`
	// Folder: where a run still to do without a worktree would start now,
	// which its approval names; "" when it cannot be told.
	// ApprovedFolder: the one its approval names, when that is another.
	Folder         string `json:"folder,omitempty"`
	ApprovedFolder string `json:"approvedFolder,omitempty"`
	// Waits: the code of what an approved run waits for before Termote may
	// start it, its workspace or its folder (startWait); "" when nothing.
	Waits string `json:"waits,omitempty"`
	// Preamble: the text of Termote's own the dispatcher gives the agent
	// besides the prompt, outside the approval (job_preamble.go), its
	// version, and how it goes: as the start handed it or the prompt was
	// typed once known, else as it would go here.
	Preamble    string `json:"preamble"`
	PreambleV   int    `json:"preambleV"`
	PreambleVia string `json:"preambleVia"`
	// CheckCommands, CheckTimeout, CheckSum: the repository's check
	// commands now: what the approval of a run with Check names. Given
	// for a run still to do in a worktree of its own too, which may turn
	// Check on; absent when the repository has none.
	CheckCommands []string `json:"checkCommands,omitempty"`
	CheckTimeout  int      `json:"checkTimeout,omitempty"`
	CheckSum      string   `json:"checkSum,omitempty"`
}

func (a *agentAPI) runViewOf(j job) *runView {
	if j.Run == nil {
		return nil
	}
	sup := a.unattendedSupport(j.Run.Kind)
	v := &runView{Digest: runDigest(j), Unsupported: !sup.start, NoResume: !sup.resume,
		Loosens:  j.Run.Mode != "" && modeLoosens(j.Run.Kind, j.Run.Mode),
		Preamble: jobPreamble(j), PreambleV: unattendedPreambleV, PreambleVia: expectedPreambleVia(j.Run.Kind, runPrompt(j))}
	if j.Dispatch != nil && j.Dispatch.Preamble != "" {
		v.PreambleVia = j.Dispatch.Preamble
	}
	var ce *codedError
	if err := a.checkRunStartable(j); errors.As(err, &ce) {
		v.Blocked = ce.code
	}
	if j.Run.Check || j.State == "todo" && j.Run.Worktree != nil && j.Run.ApprovedFrom == nil {
		if _, e, ok := a.setup.checkSetup(j.Repo); ok {
			v.CheckCommands, v.CheckSum = slices.Clone(e.Check), e.checkSum()
			v.CheckTimeout = int(e.checkTimeout() / time.Minute)
		}
	}
	todo := j.State == "todo" && j.Agent == nil
	if todo && j.inPlace() && !j.leasing() {
		snap, _ := a.activity.lastSnapshot()
		if v.Folder = a.runFolder(snap, j); v.Folder == "" && v.Blocked == "" {
			v.Blocked = errRunNoFolder.code
		}
	}
	moved := a.folderMoved(j)
	if moved {
		v.ApprovedFolder = j.approvedFolder()
	}
	v.Used = todo && !j.leasing() && runSpent(j)
	v.Approved = a.dispatchApproved(j) && !v.Used
	if v.Used && j.Run.ApprovedFrom != nil && v.Blocked == "" {
		// A template's job is approved with its template, once.
		v.Blocked = errRunUsed.code
	}
	if todo {
		v.Changed = approvalEnded(j) || moved && !v.Used
		if ce := a.cliRunStart(j); ce != nil {
			v.CLIStart = ce.code
		}
		if !j.leasing() {
			v.Waits = a.startWait(j, v)
		}
	}
	return v
}
