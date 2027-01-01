package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// /api/mux/jobs: the job ledger (job_store.go). Every client reads it; a
// view-only one gets each job's title, state, pane and branch only, never
// its prompt, note, directory or history. A full client (and the CLI over
// the local socket) adds, edits and removes jobs; only the CLI writes their
// history (/event) or the worktree a start made, whose directory the server
// reads from its own worktree list, never from the request.
//
// What the ledger does not store is read for each request: whether the
// pane still runs the job's agent (job_identity.go), what it does, and
// whether a turn ended that the orchestrator has not read, from the
// transcript's last entry, so a turn that ended while nobody waited, or
// while the server was down, still counts.

// jobLive is what a job's agent does now.
type jobLive struct {
	// Status: working, blocked, background (only waits for background
	// work), idle, gone (the pane no longer runs the job's agent), unknown
	// (it could not be read), or empty for a job without an agent.
	Status string `json:"status,omitempty"`
	PaneID string `json:"paneId,omitempty"`
	Ref    string `json:"ref,omitempty"`
	// Unread: a turn ended that the orchestrator has not read.
	Unread bool `json:"unread,omitempty"`
	// Background: what a working agent only waits for (status
	// background), or what an idle Claude Code still runs in the
	// background once its turn ended ("1 shell").
	Background string `json:"background,omitempty"`
	// LastTS: the agent's newest entry (never a message of the user's),
	// which a read sends back (full clients only).
	LastTS string `json:"lastTs,omitempty"`
	// EntryTS: the agent's newest transcript entry, a subagent's writes
	// left out: what tells one dialog from the next for wait --job.
	EntryTS string `json:"entryTs,omitempty"`
	// Dir: the pane's folder now (full clients only); Branch: its git
	// branch as the overview last read it in the background (never a git
	// run in the request), empty until read.
	Dir    string `json:"dir,omitempty"`
	Branch string `json:"branch,omitempty"`
	// OutsideWorktree: the job has a worktree and its agent's pane is in
	// another folder now (the job was given a pane elsewhere): the job's
	// branch and folder are the pane's, not the worktree's.
	OutsideWorktree bool `json:"outsideWorktree,omitempty"`
	// screenUnread: the job's agent runs and is at rest or shows a menu,
	// but its screen could not be read to tell which (status unknown).
	screenUnread bool
	// branchHidden: a view-only client may not read the folder's branch
	// (a home dir, as the overview's changes)
	branchHidden bool
}

// atRest: its turn ended and nothing of it goes on, so its work can be judged.
func (l jobLive) atRest() bool { return l.Status == "idle" && l.Background == "" }

type jobView struct {
	job
	Live jobLive `json:"live"`
	// WaitsOn: the jobs of After not done yet; WaitsOnFailed, those of them
	// failed or abandoned. Ready: a job to do that waits on nothing.
	WaitsOn       []string `json:"waitsOn,omitempty"`
	WaitsOnFailed []string `json:"waitsOnFailed,omitempty"`
	Ready         bool     `json:"ready,omitempty"`
	// BlockedBy: why a job to do cannot start now (autoStartBlock), "" when
	// it can; OpenAsks, the ids of the open asks about it.
	BlockedBy string   `json:"blockedBy,omitempty"`
	OpenAsks  []string `json:"openAsks,omitempty"`
	// AutoWaits: what a start as approved waits for, by the job it waits on
	// (job_chain.go): unlike WaitsOn, a run with AfterCheck waits for a check.
	AutoWaits []autoWait `json:"autoWaits,omitempty"`
	// WorkspaceNow: the open group of the job's repository it is shown
	// under while its workspace is gone (job_repo.go).
	WorkspaceNow string `json:"workspaceNow,omitempty"`
	// CISummary: what the job's card shows of its pull requests.
	CISummary *jobCISummary `json:"ciSummary,omitempty"`
	// CIChecked: when its pull requests were last read or tried (kept in
	// memory, not in the ledger).
	CIChecked string `json:"ciChecked,omitempty"`
	// EnvConfirm: a finish refused over ignored .env files waits for the
	// user's confirm (in memory, job_finish_env.go).
	EnvConfirm *jobEnvConfirm `json:"envConfirm,omitempty"`
	// Cleanup: the tab and the worktree a job in review or finished left,
	// which the user may finish it with in the PWA (job_finish_user.go).
	Cleanup *jobCleanup `json:"cleanup,omitempty"`
	// IssueLine: the sentence an agent started for the job gets first
	// (issueLine), derived from Issue, never kept.
	IssueLine string `json:"issueLine,omitempty"`
	// RunView: whether the job's run is approved now, the digest an
	// approval names and what keeps Termote from starting it (job_run.go);
	// the prompt it sends is IssueLine, a blank line and Prompt.
	RunView *runView `json:"runView,omitempty"`
	// CheckPending: the server judges the turns of the job's agent now
	// (job_check.go): a turn that ended is not yet anybody else's to read.
	CheckPending bool `json:"checkPending,omitempty"`
	// Owners: the panes here that started and made the job (job_owner.go),
	// resolved from the snapshot; a view-only client never reads them.
	Owners []jobOwner `json:"owners,omitempty"`
	// Kept: the list left out the job's prompt and note, which the client
	// read before at this updated (keptThrough, listJobs).
	Kept bool `json:"kept,omitempty"`
}

// jobBrief is a job as a view-only client sees it: never the prompt, the
// note, a directory or the history.
type jobBrief struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	State   string    `json:"state"`
	Branch  string    `json:"branch,omitempty"`
	Live    jobLive   `json:"live"`
	Updated time.Time `json:"updated"`
	// Priority, After, WaitsOn, Workspace: ids and an enum, never text a
	// job's author wrote.
	Priority      string   `json:"priority,omitempty"`
	After         []string `json:"after,omitempty"`
	WaitsOn       []string `json:"waitsOn,omitempty"`
	WaitsOnFailed []string `json:"waitsOnFailed,omitempty"`
	BlockedBy     string   `json:"blockedBy,omitempty"`
	OpenAsks      []string `json:"openAsks,omitempty"`
	Workspace     string   `json:"workspace,omitempty"`
	WorkspaceNow  string   `json:"workspaceNow,omitempty"`
	// CISummary: the colour and numbers of the job's pull requests, never a check
	// name, a link or an error; none where the branch is hidden.
	CISummary *jobCISummary `json:"ciSummary,omitempty"`
	// Setup, Teardown: the states of the job's worktree setup and teardown
	// runs, never their output (only a full client reads the log).
	Setup    *setupRunRef `json:"setup,omitempty"`
	Teardown *setupRunRef `json:"teardown,omitempty"`
}

// jobWorktreeInput names the worktree a start made: the workspace it was
// made from and its branch. The server finds its directory.
type jobWorktreeInput struct {
	Source string `json:"source"`
	Branch string `json:"branch"`
	Base   string `json:"base"`
	// Made: the start sending it made the worktree (not one it opened
	// again), so job finish may remove it.
	Made bool `json:"made"`
}

type jobInput struct {
	Title     *string `json:"title"`
	Prompt    *string `json:"prompt"`
	Note      *string `json:"note"`
	State     *string `json:"state"`
	Pane      *string `json:"pane"`
	CreatedBy string  `json:"createdBy"`
	// StartedBy: the pane of the termote agents start that sends it, ""
	// when the start could not tell its pane (kept as "cli"); absent in
	// any other request. Taken from the local socket only, with or without
	// Pane (a start whose agent the server does not see yet sends none).
	StartedBy *string `json:"startedBy"`
	Priority  *string `json:"priority"`
	// After replaces the jobs the job waits on (the CLI computes the list
	// from the one it read, sending its updated).
	After *[]string `json:"after"`
	// Workspace: absent keeps it, "" clears it.
	Workspace *string           `json:"workspace"`
	Worktree  *jobWorktreeInput `json:"worktree"`
	// AddPRs, RemovePRs: pull requests attached and detached by number.
	AddPRs    []int `json:"addPrs"`
	RemovePRs []int `json:"removePrs"`
	// Issue: absent keeps it, null clears it, a number makes the job that
	// issue of its workspace's repository (job_issue.go).
	Issue json.RawMessage `json:"issue"`
	// Run: absent keeps the job's run configuration, null clears it, an
	// object proposes it (job_run.go); never its approval.
	Run     json.RawMessage `json:"run"`
	Updated string          `json:"updated"`
	// NoEvict, on a create: refuse it (too_many_jobs) rather than drop the
	// oldest finished job when the ledger is full; job import sends it.
	NoEvict bool `json:"noEvict"`
	// ChangedBy: on the local socket, the pane (activity key) of the
	// termote agents job set that changes the state, kept in the history.
	ChangedBy *string `json:"changedBy"`
}

// jobEventInput is one history line the CLI adds. read carries the
// cursor and the last entry time of what it read; reported, the dialog
// wait --job reported; diff, what diff --stat counted.
type jobEventInput struct {
	Kind   string   `json:"kind"`
	Text   string   `json:"text"`
	LastTS string   `json:"lastTs"`
	Cursor string   `json:"cursor"`
	Sig    string   `json:"sig"`
	Diff   *jobDiff `json:"diff"`
	// By: over the bridge, the origin key of the other Termote's CLI
	// sending it (originKeyRe), which made or started the job.
	By string `json:"by"`
}

// jobEventKinds the CLI may add; the others the server writes itself.
var jobEventKinds = map[string]bool{"sent": true, "read": true, "answered": true, "stopped": true, "diff": true,
	"reported": true, "started": true, "continued": true}

func (a *agentAPI) registerJobRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/mux/jobs", a.handleJobs)
	mux.HandleFunc("/api/mux/jobs/issues", a.handleJobIssues)
	mux.HandleFunc("/api/mux/jobs/{id}", a.handleJob)
	mux.HandleFunc("/api/mux/jobs/{id}/event", a.handleJobEvent)
	mux.HandleFunc("/api/mux/jobs/{id}/ci", a.handleJobCI)
	mux.HandleFunc("/api/mux/jobs/{id}/finish", a.handleJobFinish)
	mux.HandleFunc("/api/mux/jobs/{id}/finish/env", a.handleFinishEnv)
	mux.HandleFunc("/api/mux/jobs/{id}/finish/user", a.handleFinishUser)
	mux.HandleFunc("/api/mux/jobs/{id}/grants", a.handleGrants)
	mux.HandleFunc("/api/mux/jobs/{id}/grants/{gid}", a.handleGrants)
	mux.HandleFunc("/api/mux/jobs/{id}/run/{op}", a.handleJobRun)
	mux.HandleFunc("/api/mux/jobs/{id}/run/start", a.handleRunStart)
	mux.HandleFunc("/api/mux/jobs/runs/approve", a.handleRunsApprove)
	mux.HandleFunc("/api/mux/dispatch", a.handleDispatch)
	mux.HandleFunc(dispatchOffRoute, a.handleDispatchOff)
	mux.HandleFunc(remoteJobsRoute, a.handleRemoteJobs)
	a.registerAskRoutes(mux)
	a.registerScheduleRoutes(mux)
	a.registerPRTriggerRoutes(mux)
}

func (a *agentAPI) handleJobs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if msg := crossSiteRejection(a.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		if a.jobs == nil {
			writeJobError(w, errJobsUnavailable)
			return
		}
		a.listJobs(w, r)
	case http.MethodPost:
		if !requireWriteRole(w, r) {
			return
		}
		var in jobInput
		if !decodeJobBody(w, r, &in) {
			return
		}
		if a.jobs == nil {
			writeJobError(w, errJobsUnavailable)
			return
		}
		j, err := a.newJob(r, in)
		if err != nil {
			writeJobError(w, err)
			return
		}
		create := a.jobs.create
		if in.NoEvict {
			create = a.jobs.createKeepingFinished
		}
		if j, err = create(j); err != nil {
			writeJobError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"job": a.viewJob(j)})
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *agentAPI) handleJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch && r.Method != http.MethodDelete {
		w.Header().Set("Allow", "PATCH, DELETE")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	var in jobInput
	if r.Method == http.MethodPatch && !decodeJobBody(w, r, &in) {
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
	socket := isLocalSocket(r.Context())
	if r.Method == http.MethodDelete {
		cli := socket || originCLI(r)
		updated := r.URL.Query().Get("updated")
		if updated == "" && !cli {
			writeJobError(w, invalidJob("updated is required"))
			return
		}
		// The CLI and an agent, on this machine or on the Termote that
		// reaches it, remove a finished job only; a browser, here or there,
		// any job it read.
		gone, err := a.jobs.removeVouched(id, updated, cli, a.vouchWork(r.Context(), id))
		if err != nil {
			writeJobError(w, err)
			return
		}
		if !socket && cli {
			auditf("machine_job", "job", id, "action", "remove", "via", cliAuditBy(r))
		}
		if gone.checking() {
			a.stopCheckRun(gone.Check.RunID)
		}
		// The grants of an unfinished job end with it.
		auth, _ := authFrom(r.Context())
		_, via := auditWho(r)
		now := a.jobs.now()
		for _, g := range gone.Grants {
			if !jobFinished(gone.State) && grantUnexpired(g, now) {
				auditf("grant_revoked", "grant", g.ID, "job", id, "reason", "job_removed", "by", auditBy(auth), "via", via)
			}
		}
		jsonOK(w, map[string]bool{"ok": true})
		return
	}
	// The CLI, here or of the Termote that reaches this machine, changes a
	// job as it is; a browser, as it read it.
	if in.Updated == "" && !socket && !originCLI(r) {
		writeJobError(w, invalidJob("updated is required"))
		return
	}
	order, err := validJobOrder(id, in)
	if err != nil {
		writeJobError(w, err)
		return
	}
	if err := checkOriginKeys(r, in); err != nil {
		writeJobError(w, err)
		return
	}
	// A job's issue changes only before it has an agent or a worktree, so
	// never in the request that gives it one.
	if len(in.Issue) > 0 && (in.Pane != nil || in.Worktree != nil) {
		writeJobError(w, errJobIssueBound)
		return
	}
	// Resolved before the store's lock: the pane's agent, the worktree and
	// the workspace named.
	var agent *jobAgent
	if in.Pane != nil {
		ag, err := a.jobAgentFor(*in.Pane)
		if err != nil {
			writeJobError(w, err)
			return
		}
		agent = &ag
	}
	tree, err := a.jobTreeFor(r, in.Worktree)
	if err != nil {
		writeJobError(w, err)
		return
	}
	ws, err := a.jobWorkspaceFor(in, agent, tree)
	if err != nil {
		writeJobError(w, err)
		return
	}
	issue, issueWS, clearIssue, err := a.jobIssueFor(r, id, in, ws)
	if err != nil {
		writeJobError(w, err)
		return
	}
	run, clearRun, err := parseRunInput(in.Run)
	if err != nil {
		writeJobError(w, err)
		return
	}
	if (run != nil || clearRun) && (in.Pane != nil || in.Worktree != nil) {
		writeJobError(w, errRunBound)
		return
	}
	cleared, settled, err := a.clearedFor(r, id, in)
	if err != nil {
		writeJobError(w, err)
		return
	}
	base := a.readMark(agent)
	snap, repos := a.jobAnchors()
	if in.State != nil && jobFinished(*in.State) && a.jobExists(id) {
		// Ending the job waits for a start's line being typed (its last
		// check passed), so it never lands between the check and the line.
		defer a.dispatch.typingLock(id)()
	}
	// The grants this change ends, by reason, logged once it is written.
	var ended map[string][]string
	stopCheck := ""
	j, err := a.jobs.updateWith(id, in.Updated, func(list []job, j *job) error {
		ended = map[string][]string{}
		before := j.Workspace
		orig := j.clone()
		defer func() { a.anchorJob(j, before, snap, repos) }()
		if otherTree(*j, tree) {
			// The check runs in the worktree the start made, no other.
			return errRunBound
		}
		// Termote starting its agent gives it one: no other is bound, and
		// nothing it starts from changes under it.
		if j.leasing() {
			// Ending the job is the user's way out of a start waiting on a
			// dialog: the lease goes, its tab and agent are left to them.
			if in.State == nil || !jobFinished(*in.State) || in.Pane != nil || run != nil || clearRun {
				return errJobDispatching
			}
			j.Dispatch.Lease = nil
		}
		if err := applyJobInput(j, in); err != nil {
			return err
		}
		if err := applyRunInput(j, run, clearRun); err != nil {
			return err
		}
		if err := checkRunPrompt(*j, in, run); err != nil {
			return err
		}
		if err := a.applyJobOrder(list, j, order); err != nil {
			return err
		}
		if run != nil && run.AfterCheck && len(j.After) == 0 && (orig.Run == nil || !orig.Run.AfterCheck) {
			// One that was so already may be changed in another part.
			return errRunChainAfter
		}
		if err := a.applyJobWorkspace(j, agent, ws); err != nil {
			return err
		}
		if err := a.applyJobIssue(j, orig, before, ws.set, issue, clearIssue, issueWS); err != nil {
			return err
		}
		if err := applyPRPins(a.jobs, j, in.AddPRs, in.RemovePRs); err != nil {
			return err
		}
		if in.Note != nil {
			a.jobs.addEvent(j, "note", "")
		}
		if in.State != nil {
			a.jobs.addEventBy(j, "state", *in.State, changedBy(r, in))
		}
		if agent != nil {
			ended["agent_changed"] = a.giveJob(j, *agent, base)
		}
		if by, ok := startedBy(r, in); ok {
			j.StartedBy = by
		}
		if tree != nil {
			// A start going on in the worktree it made keeps it the job's.
			if j.Worktree != nil && j.Worktree.Made && sameAllowPath(j.Worktree.Dir, tree.Dir) {
				tree.Made = true
			}
			j.Worktree = tree
		}
		if jobFinished(j.State) {
			ended["job_finished"] = revokeGrants(j, a.jobs.now())
		}
		stopCheck = j.dropCheck(orig, socket || originCLI(r))
		a.jobs.clear(j, cleared)
		return nil
	})
	if err != nil {
		writeJobError(w, err)
		return
	}
	a.stopCheckRun(stopCheck)
	if settled && a.dispatch != nil {
		a.dispatch.chains.settled(id)
	}
	auth, _ := authFrom(r.Context())
	_, via := auditWho(r)
	for _, reason := range []string{"agent_changed", "job_finished"} {
		for _, gid := range ended[reason] {
			auditf("grant_revoked", "grant", gid, "job", id, "reason", reason, "by", auditBy(auth), "via", via)
		}
	}
	jsonOK(w, map[string]any{"job": a.viewJob(j)})
}

// jobIssueFor reads the issue a PATCH of job id names, before the store's
// lock, from the workspace the job will have: the one the request names,
// else its own. issueWS is that workspace, checked again under the lock.
func (a *agentAPI) jobIssueFor(r *http.Request, id string, in jobInput, ws jobWorkspace) (issue *jobIssue, issueWS string, clear bool, err error) {
	n, set, clear, err := issueRequest(in.Issue)
	if err != nil || (!set && !clear) {
		return nil, "", false, err
	}
	if !set {
		return nil, "", true, nil
	}
	cur, ok := a.jobs.job(id)
	if !ok {
		return nil, "", false, errJobNotFound
	}
	if cur.Agent != nil || cur.Worktree != nil {
		return nil, "", false, errJobIssueBound
	}
	issueWS = cur.Workspace
	if ws.set {
		issueWS = ws.name
	}
	got, err := a.readJobIssue(r.Context(), issueWS, n)
	if err != nil {
		return nil, "", false, err
	}
	return &got, issueWS, false, nil
}

// giveJob makes ag the agent of j: every grant of j ends with the agent it
// was pinned to, and what the agent wrote before counts as read. It
// returns the ids of the grants it ended that had not expired.
func (a *agentAPI) giveJob(j *job, ag jobAgent, base readMark) []string {
	if j.Agent != nil && j.Agent.Key == ag.Key && j.Agent.PID == ag.PID && j.Agent.Start == ag.Start && j.Agent.Session == ag.Session {
		return nil
	}
	var ended []string
	if j.Agent != nil {
		ended = revokeGrants(j, a.jobs.now())
	}
	j.Agent = &ag
	j.ReadTS, j.ReadConv, j.Reported = base.ts, base.conv, ""
	a.jobs.addEvent(j, "agent", ag.Ref)
	return ended
}

// revokeGrants ends every grant of j not yet revoked, and returns the ids
// of those that had not expired, for the audit log.
func revokeGrants(j *job, now time.Time) []string {
	var ended []string
	for i := range j.Grants {
		if j.Grants[i].Revoked == "" {
			if grantUnexpired(j.Grants[i], now) {
				ended = append(ended, j.Grants[i].ID)
			}
			j.Grants[i].Revoked = now.UTC().Format(activityTimeFormat)
		}
	}
	return ended
}

// grantUnexpired: g, not revoked, has not reached its end at now.
func grantUnexpired(g grant, now time.Time) bool {
	exp, err := time.Parse(time.RFC3339Nano, g.Expires)
	return g.Revoked == "" && err == nil && now.Before(exp)
}

func (a *agentAPI) handleJobEvent(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	// The history is the orchestrator's: a browser never writes it. The
	// orchestrator of the Termote that reaches this machine writes it for
	// the jobs it made or started only.
	bridge := originCLI(r)
	if !isLocalSocket(r.Context()) && !bridge {
		jsonErrorCode(w, "socket_only", "only termote agents adds to a job's history", http.StatusForbidden)
		return
	}
	var in jobEventInput
	if !decodeJobBody(w, r, &in) {
		return
	}
	if bridge && !originKeyRe.MatchString(in.By) {
		writeJobError(w, invalidJob("by names no origin"))
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	if !jobEventKinds[in.Kind] {
		writeJobError(w, invalidJob("unknown event"))
		return
	}
	id := r.PathValue("id")
	if !validTemplateID(id) {
		writeJobError(w, errJobNotFound)
		return
	}
	conv := ""
	if in.Kind == "read" {
		c, ok := decodeCursor(in.Cursor)
		if !ok {
			writeJobError(w, invalidJob("read needs the cursor of what was read"))
			return
		}
		conv = c.Session
		// Kept on the job: a time, never text of any length.
		if _, err := time.Parse(time.RFC3339Nano, in.LastTS); in.LastTS != "" && (err != nil || len(in.LastTS) > 64) {
			writeJobError(w, invalidJob("lastTs is not a time"))
			return
		}
	}
	snap, repos := a.jobAnchors()
	j, err := a.jobs.update(id, "", func(j *job) error {
		if bridge && !j.ownedBy(in.By) {
			return errJobNotOrigin
		}
		a.anchorJob(j, j.Workspace, snap, repos)
		switch in.Kind {
		case "read":
			// Only ever forward: a read that saw less than one recorded
			// later changes nothing.
			if conv == j.ReadConv && !tsAfter(in.LastTS, j.ReadTS) {
				return nil
			}
			j.ReadConv, j.ReadTS = conv, in.LastTS
		case "reported":
			j.Reported = clipJobText(in.Sig, 128)
			return nil
		case "diff":
			if in.Diff != nil {
				d := *in.Diff
				d.Head = clipJobText(d.Head, 64)
				d.At = a.jobs.now().UTC().Format(activityTimeFormat)
				j.Diff = &d
			}
		}
		a.jobs.addEvent(j, in.Kind, in.Text)
		return nil
	})
	if err != nil {
		writeJobError(w, err)
		return
	}
	if bridge {
		auditf("machine_job", "job", id, "action", "event", "kind", in.Kind, "by", in.By, "via", cliAuditBy(r))
	}
	jsonOK(w, map[string]any{"job": a.viewJob(j)})
}

// tsAfter: a is a later time than b (RFC 3339; an empty b is before all).
func tsAfter(a, b string) bool {
	ta, err := time.Parse(time.RFC3339Nano, a)
	if err != nil {
		return false
	}
	tb, err := time.Parse(time.RFC3339Nano, b)
	return err != nil || ta.After(tb)
}

// newJob is a job as in asks for it. A browser's is the user's ("pwa"), and
// so is one another Termote's browser made over the bridge; another
// Termote's CLI or Basic auth there makes a "machine" one, or, from its
// orchestrator, one keyed with its origin key. Only the CLI, here or of the
// Termote that reaches this machine, names who made it, or a worktree.
func (a *agentAPI) newJob(r *http.Request, in jobInput) (job, error) {
	if err := checkOriginKeys(r, in); err != nil {
		return job{}, err
	}
	socket := isLocalSocket(r.Context())
	j := job{State: "todo", CreatedBy: "pwa"}
	if auth, ok := authFrom(r.Context()); ok && auth.Kind == authMachine && !browserOrigin(auth.OriginAuth) {
		j.CreatedBy = "machine"
	}
	if originCLI(r) && originKeyRe.MatchString(in.CreatedBy) {
		j.CreatedBy = in.CreatedBy
	}
	if socket {
		j.CreatedBy = "cli"
		// Never a schedule's or a trigger's: their jobs are told by who made
		// them.
		if by := clipJobText(in.CreatedBy, 128); by != "" && !strings.HasPrefix(by, scheduleSource+":") &&
			!strings.HasPrefix(by, prTriggerSource+":") {
			j.CreatedBy = by
		}
	}
	n, withIssue, _, err := issueRequest(in.Issue)
	if err != nil {
		return job{}, err
	}
	if in.Title == nil && !withIssue {
		return job{}, invalidJob("the title is empty")
	}
	if err := applyJobInput(&j, in); err != nil {
		return job{}, err
	}
	run, _, err := parseRunInput(in.Run)
	if err != nil {
		return job{}, err
	}
	order, err := validJobOrder("", in)
	if err != nil {
		return job{}, err
	}
	j.Priority = order.priority
	j.After = order.after
	var agent *jobAgent
	if in.Pane != nil {
		ag, err := a.jobAgentFor(*in.Pane)
		if err != nil {
			return job{}, err
		}
		agent = &ag
	}
	tree, err := a.jobTreeFor(r, in.Worktree)
	if err != nil {
		return job{}, err
	}
	ws, err := a.jobWorkspaceFor(in, agent, tree)
	if err != nil {
		return job{}, err
	}
	j.Workspace = ws.name
	j.StartedBy, _ = startedBy(r, in)
	if agent != nil {
		base := a.readMark(agent)
		j.Agent = agent
		j.ReadTS, j.ReadConv = base.ts, base.conv
		if in.State == nil {
			j.State = "active"
		}
		j.Workspace = ws.bound
	}
	j.Worktree = tree
	if withIssue {
		// Read before the job is written: an issue that cannot be read
		// makes no job.
		if j.Agent != nil || j.Worktree != nil {
			return job{}, errJobIssueBound
		}
		issue, err := a.readJobIssue(r.Context(), j.Workspace, n)
		if err != nil {
			return job{}, err
		}
		j.Issue = &issue
		if in.Title == nil {
			j.Title = issueJobTitle(issue)
		}
	}
	if run != nil {
		if err := applyRunInput(&j, run, false); err != nil {
			return job{}, err
		}
		if err := checkRunPrompt(j, in, run); err != nil {
			return job{}, err
		}
		if run.AfterCheck && len(j.After) == 0 {
			return job{}, errRunChainAfter
		}
	}
	snap, repos := a.jobAnchors()
	a.anchorJob(&j, "", snap, repos)
	return j, nil
}

// startedBy is the pane a start names for the job it starts or takes up,
// and whether the request is a start: only the CLI here sends the key (a
// browser's, or another Termote's over the bridge, is ignored), so a start
// taking up a job the PWA made lets that pane finish it at once, even
// before the server sees its agent (the start writes the job without its
// pane then). A start that could not tell its pane sends "", which clears
// the one before: the newest start holds the job. A request without the
// key (job set --pane, job add) keeps it. The orchestrator of the Termote
// that reaches this machine sends its origin key (originKeyRe), and
// nothing else of it is taken.
// changedBy is who a state change names for the history: the pane a CLI on
// the local socket says it runs in, never an origin key, checked as it is
// stored (clipJobText), so a hidden character cannot hide the prefix; ""
// otherwise.
func changedBy(r *http.Request, in jobInput) string {
	if !isLocalSocket(r.Context()) || in.ChangedBy == nil {
		return ""
	}
	if by := clipJobText(*in.ChangedBy, 128); !strings.HasPrefix(by, originKeyPrefix) {
		return by
	}
	return ""
}

// startedBy is who the start that sends in says it is, false for a request
// that is no start or may not name one. A start that could not tell its pane
// is kept as "cli" or "machine", as in createdBy: its pane may still be
// open, so the job is never taken for one whose panes are all closed.
func startedBy(r *http.Request, in jobInput) (string, bool) {
	switch {
	case in.StartedBy == nil:
		return "", false
	case isLocalSocket(r.Context()):
		return starterKey(*in.StartedBy), true
	case originCLI(r) && *in.StartedBy == "":
		return "machine", true
	case originCLI(r) && originKeyRe.MatchString(*in.StartedBy):
		return *in.StartedBy, true
	}
	return "", false
}

// starterKey is by as a start on this machine is kept, "cli" when it names
// no pane.
func starterKey(by string) string {
	if by = clipJobText(by, 128); by != "" {
		return by
	}
	return "cli"
}

// checkOriginKeys refuses, on the local socket, a createdBy or startedBy
// that looks like the origin key of another Termote: a pane here never
// holds one, so the jobs another Termote's orchestrator owns here stay apart
// from every pane's. Each is checked as it would be stored (clipJobText),
// so a leading space or hidden character cannot hide the prefix.
func checkOriginKeys(r *http.Request, in jobInput) error {
	if !isLocalSocket(r.Context()) {
		return nil
	}
	isOrigin := func(by string) bool { return strings.HasPrefix(clipJobText(by, 128), originKeyPrefix) }
	if isOrigin(in.CreatedBy) || (in.StartedBy != nil && isOrigin(*in.StartedBy)) {
		return invalidJob("a pane's key never starts with " + originKeyPrefix)
	}
	return nil
}

// jobOrder is a request's priority and after, checked as far as they can be
// without the other jobs.
type jobOrder struct {
	priority string
	after    []string
	setPrio  bool
	setAfter bool
}

func validJobOrder(id string, in jobInput) (jobOrder, error) {
	var o jobOrder
	if in.Priority != nil {
		p, err := validJobPriority(*in.Priority)
		if err != nil {
			return o, err
		}
		o.priority, o.setPrio = p, true
	}
	if in.After != nil {
		after, err := validJobAfter(id, *in.After)
		if err != nil {
			return o, err
		}
		o.after, o.setAfter = after, true
	}
	return o, nil
}

// applyJobOrder sets o on j, the after list checked against the jobs as the
// file holds them now, with an event for what changed.
func (a *agentAPI) applyJobOrder(list []job, j *job, o jobOrder) error {
	if o.setAfter {
		if err := checkAfter(list, j.ID, o.after); err != nil {
			return err
		}
		var diff []string
		for _, id := range o.after {
			if !slices.Contains(j.After, id) {
				diff = append(diff, "+"+id)
			}
		}
		for _, id := range j.After {
			if !slices.Contains(o.after, id) {
				diff = append(diff, "-"+id)
			}
		}
		j.After = o.after
		if len(diff) > 0 {
			a.jobs.addEvent(j, "after", strings.Join(diff, " "))
			if j.Run != nil && j.State == "todo" {
				// It waits on other work now: that of the jobs removed
				// since the last list goes with that list. Once started,
				// the list only notes the order, and its approval stands.
				j.Run.AfterHeads = nil
			}
		}
	}
	if o.setPrio && o.priority != j.Priority {
		j.Priority = o.priority
		a.jobs.addEvent(j, "priority", cmp.Or(o.priority, "normal"))
	}
	return nil
}

// jobWorkspace is the workspace a request names (name, set: it names one,
// "" included) and the one a job given a pane gets (bound): the pane's
// group, or for a worktree the server found, the workspace it was made from.
type jobWorkspace struct {
	name  string
	set   bool
	bound string
}

// jobWorkspaceFor checks the workspace in names: an open group, and with a
// pane, that group's. Nothing is written yet.
func (a *agentAPI) jobWorkspaceFor(in jobInput, agent *jobAgent, tree *jobTree) (jobWorkspace, error) {
	var ws jobWorkspace
	if in.Workspace != nil {
		ws.name, ws.set = clipJobText(*in.Workspace, 256), true
		if ws.name != "" && !a.groupOpen(ws.name) {
			return ws, errJobWorkspaceUnknown
		}
	}
	if agent != nil {
		ws.bound = agent.GroupID
		if tree != nil && in.Worktree != nil {
			ws.bound = in.Worktree.Source
		}
		if ws.set && ws.name != ws.bound {
			return ws, errJobWorkspaceBound
		}
	}
	return ws, nil
}

// applyJobWorkspace sets j's workspace: a job given its first agent gets
// the agent's (ws.bound); otherwise the one named, refused for a job that
// has an agent or a worktree unless it is the same.
func (a *agentAPI) applyJobWorkspace(j *job, agent *jobAgent, ws jobWorkspace) error {
	next := j.Workspace
	switch {
	case agent != nil:
		// A job made from an issue keeps the workspace whose repository
		// the issue is of.
		if j.Agent == nil && j.Issue == nil {
			next = ws.bound
		}
	case ws.set && ws.name != j.Workspace:
		if j.Agent != nil || j.Worktree != nil {
			return errJobWorkspaceBound
		}
		next = ws.name
	}
	if next != j.Workspace {
		j.Workspace = next
		a.jobs.addEvent(j, "workspace", next)
	}
	return nil
}

// groupOpen: id names a group of the tracker's last snapshot, else of a new
// one (a workspace just made may not be in the last yet).
func (a *agentAPI) groupOpen(id string) bool {
	snap, _ := a.activity.lastSnapshot()
	if groupIndex(snap.Groups, id) >= 0 {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
	defer cancel()
	snap, err := a.m.Snapshot(ctx)
	return err == nil && groupIndex(snap.Groups, id) >= 0
}

// applyJobInput sets the fields in names on j.
func applyJobInput(j *job, in jobInput) error {
	if in.Title != nil {
		t, err := validJobTitle(*in.Title)
		if err != nil {
			return err
		}
		j.Title = t
	}
	if in.Prompt != nil {
		p, err := validJobPrompt(*in.Prompt)
		if err != nil {
			return err
		}
		j.Prompt = p
	}
	if in.Note != nil {
		n, err := validJobNote(*in.Note)
		if err != nil {
			return err
		}
		j.Note = n
	}
	if in.State != nil {
		if err := validJobState(*in.State); err != nil {
			return err
		}
		j.State = *in.State
	}
	return nil
}

// jobAgentFor records the agent pane id runs now, refusing a pane without
// one. The agent lookup decides: an agent just started may not show in the
// snapshot yet. The pane comes from the tracker's last snapshot, else a new
// one.
func (a *agentAPI) jobAgentFor(paneID string) (jobAgent, error) {
	noAgent := &codedError{"job_no_agent", "the pane runs no agent", http.StatusConflict}
	s, err := a.session(paneID)
	if err != nil || s.Agent == "" {
		return jobAgent{}, noAgent
	}
	return a.jobAgentWith(paneID, s)
}

// jobAgentWith is jobAgentFor with s, the pane's session, read already.
func (a *agentAPI) jobAgentWith(paneID string, s AgentSession) (jobAgent, error) {
	noAgent := &codedError{"job_no_agent", "the pane runs no agent", http.StatusConflict}
	find := func(snap Snapshot) (snapPane, bool) {
		for _, sp := range snapshotPanes(snap) {
			if sp.pane.ID == paneID {
				return sp, true
			}
		}
		return snapPane{}, false
	}
	snap, _ := a.activity.lastSnapshot()
	p, ok := find(snap)
	if !ok {
		ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
		defer cancel()
		if snap, err := a.m.Snapshot(ctx); err == nil {
			p, ok = find(snap)
		}
	}
	if !ok {
		return jobAgent{}, noAgent
	}
	return jobAgentOf(p, s), nil
}

// readMark is where a job's reads start: what the agent wrote before it
// was given the job counts as read.
type readMark struct{ ts, conv string }

func (a *agentAPI) readMark(ag *jobAgent) readMark {
	if ag == nil {
		return readMark{}
	}
	sum, err := a.summarizePane(ag.PaneID)
	if err != nil {
		return readMark{conv: ag.Session}
	}
	conv := ag.Session
	if c, ok := decodeCursor(sum.cursor); ok {
		conv = c.Session
	}
	return readMark{ts: sum.agentTS, conv: conv}
}

// jobTreeFor finds the worktree in names in the server's own list of its
// workspace's worktrees: the CLI names it (here, or that of the Termote
// that reaches this machine), the directory is the server's. A browser's is
// ignored. A worktree at or above the home dir is refused.
func (a *agentAPI) jobTreeFor(r *http.Request, in *jobWorktreeInput) (*jobTree, error) {
	if in == nil || (!isLocalSocket(r.Context()) && !originCLI(r)) {
		return nil, nil
	}
	if a.wm == nil || !a.wm.ValidGroupID(in.Source) || !validBranchName(in.Branch) {
		return nil, invalidJob("no such worktree")
	}
	ctx, cancel := context.WithTimeout(r.Context(), worktreeCallTimeout)
	defer cancel()
	list, err := a.wm.ListWorktrees(ctx, in.Source)
	if err != nil {
		log.Printf("jobs: worktrees of %s: %v", in.Source, err)
		return nil, invalidJob("no such worktree")
	}
	for _, wt := range list.Worktrees {
		if wt.Branch != in.Branch || !wt.Linked {
			continue
		}
		if jobDirTooWide(wt.Path, a.home) {
			return nil, invalidJob("the worktree is at or above the home directory")
		}
		base := ""
		if validBranchName(in.Base) {
			base = in.Base
		}
		return &jobTree{Branch: in.Branch, Base: base, Dir: wt.Path, GroupID: wt.GroupID, Made: in.Made,
			Setup: a.setup.latestRef(wt.Path, "setup")}, nil
	}
	return nil, invalidJob("no such worktree")
}

// jobDirTooWide: dir is the home dir or holds it (or is not absolute),
// compared as written and once both are resolved through symbolic links (a
// pane's folder comes resolved, $HOME as written: /home -> /var/home). A
// home dir that cannot be found leaves nothing to compare with, and a dir
// or home dir that cannot be resolved, or only through a link to another
// computer's share (evalSymlinks, never followed), nothing sure: every dir
// is too wide then.
func jobDirTooWide(dir, home string) bool {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || filepath.Dir(dir) == dir { // a root: / or C:\
		return true
	}
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	if home == "" {
		return true
	}
	home = filepath.Clean(home)
	rd, err1 := evalSymlinks(dir)
	rh, err2 := evalSymlinks(home)
	if err1 != nil || err2 != nil {
		return true
	}
	return dirHolds(dir, home) || dirHolds(rd, rh) || filepath.Dir(rd) == rd
}

// dirHolds: home is dir or below it.
func dirHolds(dir, home string) bool {
	rel, err := filepath.Rel(dir, home)
	return err == nil && (rel == "." || !strings.HasPrefix(rel, ".."))
}

// jobFields are the job fields this server reads from a client beyond the
// first ones: a client hides the editors of those an older server lacks.
var jobFields = []string{"priority", "after", "workspace", "issue", "noEvict", "afterCheck"}

// listJobs answers the ledger: unfinished jobs, or every one with all=1,
// of one workspace with workspace=<id>, only those ready to start with
// ready=1, by priority (sortJobs).
func (a *agentAPI) listJobs(w http.ResponseWriter, r *http.Request) {
	list, readOnly := a.jobs.jobs()
	asks, _ := a.jobs.asksList()
	led := jobFile{Jobs: list, Asks: asks}
	sortJobs(list)
	q := r.URL.Query()
	all, ws, ready := q.Get("all") == "1", q.Get("workspace"), q.Get("ready") == "1"
	snap, _ := a.activity.lastSnapshot()
	viewOnly := isViewOnly(r)
	// A view-only read starts no repository lookup, as its snapshot does not.
	repos := a.groupRepos(snap, !viewOnly)
	now := make(map[string]string, len(list))
	for _, j := range list {
		now[j.ID] = workspaceNow(snap, repos, j)
	}
	// A server that does not follow pull requests (a container) shows none
	// it read before.
	ciOn := a.ci.available()
	// A client that read the full list before sends back its keptThrough:
	// the jobs not changed since come without their prompt and note, the
	// longest fields (the PWA polls the whole ledger every few seconds).
	// Both change only through updateWith, which moves updated
	// (jobStore.stamp), so a job at or before the mark holds the ones the
	// client read; the client still checks updated. Events stay: the
	// pull request poller adds them without moving updated (setJobCI). A
	// ledger a newer Termote wrote may keep its own rules: sent whole.
	keptThrough, keptErr := time.Parse(time.RFC3339Nano, q.Get("keptThrough"))
	keep := keptErr == nil && !readOnly
	var newest time.Time
	for _, j := range list {
		if j.Updated.After(newest) {
			newest = j.Updated
		}
	}
	var shown []job
	for _, j := range list {
		if (!all && jobFinished(j.State)) || (ws != "" && j.Workspace != ws && now[j.ID] != ws) || (ready && a.startBlock(led, j) != "") {
			continue
		}
		shown = append(shown, j)
	}
	lives := a.jobLives(snap, shown, true)
	var full []jobView
	var brief []jobBrief
	for i, j := range shown {
		live := lives[i]
		if viewOnly {
			b := jobBrief{ID: j.ID, Title: j.Title, State: j.State, Live: live, Updated: j.Updated,
				Priority: j.Priority, After: j.After, Workspace: j.Workspace, WorkspaceNow: now[j.ID]}
			b.WaitsOn, b.WaitsOnFailed = jobWaits(list, j)
			b.OpenAsks = jobOpenAsks(asks, j.ID)
			if j.State == "todo" {
				b.BlockedBy = a.startBlock(led, j)
			}
			b.Live.LastTS, b.Live.EntryTS, b.Live.Dir, b.Live.OutsideWorktree = "", "", "", false
			if live.branchHidden {
				b.Live.Branch = ""
			}
			b.Branch = b.Live.Branch
			if j.Worktree != nil && !live.OutsideWorktree {
				b.Branch = j.Worktree.Branch
			}
			if j.Worktree != nil {
				b.Setup = j.Worktree.Setup
			}
			b.Teardown = j.Teardown
			if !live.branchHidden && ciOn {
				b.CISummary = ciSummary(j.CI)
			}
			brief = append(brief, b)
			continue
		}
		v := a.jobViewOf(led, j, live)
		v.WorkspaceNow = now[j.ID]
		v.Owners = ownersIn(snap, j)
		v.Cleanup = a.cleanupOf(snap, list, j, live)
		full = append(full, v)
	}
	var out map[string]any
	if viewOnly {
		if brief == nil {
			brief = []jobBrief{}
		}
		out = map[string]any{"jobs": brief, "readOnly": true, "ciAvailable": ciOn, "jobFields": jobFields}
	} else {
		if full == nil {
			full = []jobView{}
		}
		out = map[string]any{"jobs": full, "readOnly": readOnly, "canGrant": canGrant(r),
			"ciAvailable": ciOn, "jobFields": jobFields, "remoteOwned": a.remoteOwnedIn(snap, a.jobs.remoteJobs())}
		if !readOnly && !newest.IsZero() {
			out["keptThrough"] = newest.UTC().Format(time.RFC3339Nano)
		}
	}
	// How long a finished job is kept and how many jobs fit: server
	// constants, no job's data, so a view-only client gets them too. A ledger
	// a newer Termote wrote is never written here, so nothing is dropped from
	// it and the PWA is told nothing.
	if !readOnly {
		out["finishedKeepSeconds"] = int64(jobsDoneKeep / time.Second)
		out["jobsMax"] = maxJobs
	}
	// A client that sends back the last list's listHash gets only that
	// nothing changed when the list it would get now is the same: the PWA
	// reads the whole ledger every few seconds and it rarely changes. The
	// hash covers everything this client would be sent (events and pull
	// requests too, which the poller changes without moving updated), the
	// prompt and note before keptThrough leaves them out (what the client
	// holds once it filled them in), and serverNow, the clock, never.
	serverNow := time.Now().UTC().Format(activityTimeFormat)
	hash, err := jobListHash(out)
	if err != nil {
		log.Printf("jobs: list hash: %v", err)
		hash = ""
	}
	if hash != "" && q.Get("listHash") == hash {
		jsonOK(w, map[string]any{"unchanged": true, "listHash": hash, "serverNow": serverNow})
		return
	}
	if keep {
		for i := range full {
			if !full[i].Updated.After(keptThrough) {
				full[i].Prompt, full[i].Note, full[i].Kept = "", "", true
			}
		}
	}
	out["serverNow"] = serverNow
	if hash != "" {
		out["listHash"] = hash
	}
	jsonOK(w, out)
}

// jobListHash names a jobs list's content: the first 128 bits of the
// SHA-256 of its JSON (map keys sorted, so the same list always names the
// same).
func jobListHash(out map[string]any) (string, error) {
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16]), nil
}

func (a *agentAPI) viewJob(j job) jobView {
	snap, _ := a.activity.lastSnapshot()
	list, _ := a.jobs.jobs()
	asks, _ := a.jobs.asksList()
	v := a.jobViewOf(jobFile{Jobs: list, Asks: asks}, j, a.jobLiveIn(snap, j))
	v.WorkspaceNow = workspaceNow(snap, a.groupRepos(snap, false), j)
	v.Owners = ownersIn(snap, j)
	v.Cleanup = a.cleanupOf(snap, list, j, v.Live)
	return v
}

// jobViewOf is j for a full client, what it waits on read from f.
func (a *agentAPI) jobViewOf(f jobFile, j job, live jobLive) jobView {
	v := jobView{job: j, Live: live}
	v.WaitsOn, v.WaitsOnFailed = jobWaits(f.Jobs, j)
	v.OpenAsks = jobOpenAsks(f.Asks, j.ID)
	if j.State == "todo" {
		v.BlockedBy = a.startBlock(f, j)
	}
	v.Ready = v.BlockedBy == "" && j.State == "todo"
	if a.ci.available() {
		v.CISummary = ciSummary(j.CI)
	}
	if t := a.ci.checkedAt(j.ID); !t.IsZero() {
		v.CIChecked = t.UTC().Format(activityTimeFormat)
	}
	v.EnvConfirm = a.finishEnv.view(j.ID)
	if j.Issue != nil {
		v.IssueLine = issueLine(*j.Issue)
	}
	v.RunView = a.runViewOf(j)
	a.chainView(f, j, &v)
	v.CheckPending = a.checkPendingNow(f, j, live)
	if v.Check != nil {
		// The server's own bookkeeping.
		v.Check = v.Check.clone()
		v.Check.Made, v.Check.PID, v.Check.ProcStart, v.Check.Repo = nil, 0, "", ""
	}
	return v
}

// jobLives is what each of list's agents does in snap, read side by side
// (overviewParallel at once): each read may wait on the backend for the
// pane's session and screen, and one after another they add up past a
// client's wait when the backend is slow. Without branch, as jobLiveRead.
func (a *agentAPI) jobLives(snap Snapshot, list []job, branch bool) []jobLive {
	lives := make([]jobLive, len(list))
	sem := make(chan struct{}, overviewParallel)
	var wg sync.WaitGroup
	for i := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			lives[i] = a.jobLiveRead(snap, list[i], branch)
		}()
	}
	wg.Wait()
	return lives
}

// runs: the job's agent is known to run in its pane, whatever it does now.
func (l jobLive) runs() bool {
	return l.Status != "" && l.Status != "gone" && (l.Status != "unknown" || l.screenUnread)
}

// jobLiveIn is what j's agent does in snap, the tracker's last snapshot
// (no backend read but the agent lookup, which is cached).
func (a *agentAPI) jobLiveIn(snap Snapshot, j job) jobLive {
	return a.jobLiveRead(snap, j, true)
}

// jobLiveRead is jobLiveIn; without branch it leaves the branch out and
// queues no git read for it.
func (a *agentAPI) jobLiveRead(snap Snapshot, j job, branch bool) jobLive {
	if j.Agent == nil {
		return jobLive{}
	}
	live := jobLive{Status: "gone", PaneID: j.Agent.PaneID, Ref: j.Agent.Ref}
	if keptElsewhere(a.m, j.Agent.Key) {
		live.Status = "unknown"
		return live
	}
	p, ok := findJobPane(snap, j.Agent.Key)
	if !ok {
		return live
	}
	s, err := a.session(p.pane.ID)
	switch {
	case errors.Is(err, errNoAgentSession) || (err == nil && !j.Agent.matches(p, s)):
		return live
	case err != nil:
		live.Status = "unknown"
		return live
	}
	live.PaneID, live.Ref, live.Dir = p.pane.ID, p.ref(), p.cwd()
	live.OutsideWorktree = j.Worktree != nil && live.Dir != "" && !dirInTree(j.Worktree.Dir, live.Dir)
	if f := a.files; branch && f != nil && f.dirs != nil && a.m.Caps().Files {
		// Queues a read in the background when there is none yet, one git
		// status at a time, as the overview does.
		if c, ok := a.changes.lookup(f, p.key(), p.pane.ID); ok && c.status && !c.failed {
			live.Branch, live.branchHidden = c.branch, c.viewHidden
		}
	}
	switch st := p.status(); st {
	case "working", "blocked":
		live.Status = st
	default:
		live.Status = "idle"
	}
	if live.Status == "idle" || (live.Status == "blocked" && p.pane.Agent.screenMenu) {
		// The snapshot's word on a menu may be menuCheckKeep old: a wait
		// must not end on one that closed, nor miss one that opened.
		menu, ok := a.menuNow(p.pane.ID, s)
		switch {
		case menu:
			live.Status = "blocked"
		case ok:
			live.Status = "idle"
		case live.Status == "blocked":
			// Neither is known: no wait ends on it.
			live.Status, live.screenUnread = "unknown", true
			return live
		}
	}
	if live.Status == "working" && s.Agent == "claude" {
		if bg := a.paneBackground(p.pane.ID); bg != "" {
			live.Status, live.Background = "background", bg
		}
	}
	if live.Status == "idle" && s.Agent == "claude" {
		// Its turn ended while work it started still runs ("1 shell"):
		// that work ending starts its next turn, which wait --job waits for.
		live.Background = a.screenBackground(p.pane.ID, false)
	}
	if live.Status == "working" {
		return live
	}
	// Blocked: the last entry tells one dialog from the next for wait --job.
	sum, err := a.summarizePane(p.pane.ID)
	if err != nil {
		return live
	}
	conv := s.ID
	if c, ok := decodeCursor(sum.cursor); ok {
		conv = c.Session
	}
	live.LastTS, live.EntryTS = sum.agentTS, sum.entryTS
	// Only an agent at rest has a turn to read: one that only waits on
	// background work is reported once as such, its subagents' writes
	// moving agentTS meanwhile.
	live.Unread = live.Status == "idle" && sum.agentTS != "" && (conv != j.ReadConv || tsAfter(sum.agentTS, j.ReadTS))
	return live
}

// dirInTree: dir is the worktree at tree or a folder inside it, as written
// or through symlinks, each side resolved as deep as it exists (a hooks
// folder a write would create, under a worktree reached through /var).
// Names are compared as underDir does, without case on macOS and Windows:
// EvalSymlinks keeps the caller's case on macOS, while the file system
// still finds tools/hooks under Tools/hooks. A match refuses an edit or a
// finish, or widens what a finish closes; through OutsideWorktree it also
// shows the worktree's branch and folder for the pane and makes the
// worktree the folder of a new grant, which then checks each file and
// tool path against that folder by its exact name.
func dirInTree(tree, dir string) bool {
	if tree == "" || dir == "" {
		return false
	}
	if underDir(tree, dir) {
		return true
	}
	rt, ok1 := resolveExisting(tree)
	rd, ok2 := resolveExisting(dir)
	return ok1 && ok2 && underDir(rt, rd)
}

// decodeJobBody reads a JSON body of at most jobBody bytes into v.
func decodeJobBody(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeJobBodyAs(w, r, v, false)
}

// decodeJobBodyOnly is decodeJobBody for a body that must be one JSON
// value with nothing after it but whitespace: the limit covers it whole.
func decodeJobBodyOnly(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeJobBodyAs(w, r, v, true)
}

func decodeJobBodyAs(w http.ResponseWriter, r *http.Request, v any, only bool) bool {
	r.Body = http.MaxBytesReader(w, r.Body, jobBody)
	dec := json.NewDecoder(r.Body)
	err := dec.Decode(v)
	if err == nil && only {
		if rest := dec.Decode(&struct{}{}); rest != io.EOF {
			err = rest
			if err == nil {
				err = errors.New("more than one JSON value")
			}
		}
	}
	if err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			writeJobError(w, errJobsTooLarge)
		} else {
			jsonError(w, "invalid JSON body", http.StatusBadRequest)
		}
		return false
	}
	return true
}

// writeJobError answers a codedError with its code, a conflict with the
// job (or ask) as it is now, and anything else with a generic 500, logged.
func writeJobError(w http.ResponseWriter, err error) {
	var (
		conflict *jobConflict
		askErr   *askError
		changed  *reviewFilesChanged
		ce       *codedError
	)
	body := map[string]any{}
	var status int
	switch {
	case errors.As(err, &conflict):
		body["code"], body["error"], status = conflict.code, conflict.msg, conflict.status
		body["job"] = conflict.job
	case errors.As(err, &askErr):
		body["code"], body["error"], status = askErr.code, askErr.msg, askErr.status
		body["ask"] = askErr.ask
	case errors.As(err, &changed):
		body["code"], body["error"], status = changed.code, changed.msg, changed.status
		body["files"] = changed.files
	case errors.As(err, &ce):
		body["code"], body["error"], status = ce.code, ce.msg, ce.status
	default:
		log.Printf("jobs: %v", err)
		jsonError(w, "could not save the jobs", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

// jobExists: the ledger holds job id.
func (a *agentAPI) jobExists(id string) bool {
	_, ok := a.jobs.job(id)
	return ok
}
