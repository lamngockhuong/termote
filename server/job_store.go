package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// The job ledger (<stateDir>/jobs/jobs.json): the work an orchestrator agent
// handed to the agents in other panes, kept by the server so it outlives a
// compacted conversation, a new tab or a restart. termote agents writes it
// over the local socket; the PWA shows it in the overview's Plan section and
// lets a full client add, edit and remove jobs. "Job", not "task": tasks are
// the user's own commands (task_store.go).
//
// Lock order: a write holds jobs.lock, then the store's mu, and calls
// nothing outside the store; the routes read the activity tracker and the
// agent sessions before or after a store call, never inside one.

const (
	jobsFile = "jobs.json"
	jobsLock = "jobs.lock"
	// jobsFormat is the highest v this Termote reads and writes. A file
	// with a higher one was written by a newer Termote: it is read, never
	// written. It writes jobsFormatBase while it holds no review ask, and
	// jobsFormatReview with one: a Termote before reviews reads such a file
	// read only, so its write never drops a review's kind (which keeps an
	// answer to the user's browser) nor its files. A review whose files are
	// locked by their hashes is jobsFormatHashed: a Termote that keeps no
	// hashes reads it read only, so its write never drops them (an answer
	// would then be taken without the files checked). A job whose run is
	// checked is jobsFormatChecked, for the same reason: without the check,
	// its approval would name another run. A job that goes on from checked
	// ones, or was let through for them, is jobsFormatChained: without that,
	// it would start from another commit, or never.
	jobsFormat        = 5
	jobsFormatBase    = 1
	jobsFormatReview  = 2
	jobsFormatHashed  = 3
	jobsFormatChecked = 4
	jobsFormatChained = 5
	maxJobs           = 200
	// maxJobTitle is in runes, the others in bytes.
	maxJobTitle  = 200
	maxJobPrompt = 16 << 10
	maxJobNote   = 4 << 10
	maxJobEvents = 50
	// maxJobEventText bounds an event's text (a message's start, an answer's
	// label), in runes.
	maxJobEventText = 200
	// jobsDoneKeep: a finished job not changed in this long is dropped at
	// the next write.
	jobsDoneKeep = 30 * 24 * time.Hour
	// jobBody fits a job whose prompt and note JSON escape to six bytes each
	// at worst would not: 32 KB is the route's limit, the fields' own are
	// checked after.
	jobBody = 32 << 10
)

// maxJobsRead bounds the file as read, and so as written: a write that
// would make it larger is refused (errJobsFull), so the file is never one
// every later write fails to read. A variable so tests can shorten it.
var maxJobsRead int64 = 32 << 20

// jobsLockWait bounds the wait for another process's write; a variable so
// tests can shorten it.
var jobsLockWait = 2 * time.Second

var jobPartRe = regexp.MustCompile(`^\.jobs-[0-9a-f]{16}\.part$`)

// The states a job can be in. active: an agent works on it; review: done
// by the agent, for the user to look at; the last three are finished.
var jobStates = []string{"todo", "active", "review", "done", "failed", "abandoned"}

func jobFinished(state string) bool {
	return state == "done" || state == "failed" || state == "abandoned"
}

var (
	errJobsUnavailable = &codedError{"jobs_unavailable", "the job ledger is not available on this server", http.StatusServiceUnavailable}
	errJobsNewer       = &codedError{"newer_format", "the jobs were saved by a newer Termote: update it to change them", http.StatusConflict}
	errJobsBusy        = &codedError{"busy", "another process is changing the jobs: try again", http.StatusServiceUnavailable}
	errJobNotFound     = &codedError{"job_not_found", "no such job", http.StatusNotFound}
	errTooManyJobs     = &codedError{"too_many_jobs", fmt.Sprintf("up to %d jobs", maxJobs), http.StatusConflict}
	errJobsTooLarge    = &codedError{"too_large", "request body too large", http.StatusRequestEntityTooLarge}
	errJobUnfinished   = &codedError{"job_unfinished", "only a done, failed or abandoned job can be removed here", http.StatusConflict}
	errJobsFull        = &codedError{"jobs_full", "the jobs file is full: remove finished jobs first", http.StatusConflict}
)

func invalidJob(msg string) *codedError {
	return &codedError{"job_invalid", msg, http.StatusBadRequest}
}

// jobConflict is a write whose updated is not the job's any more: another
// device or the orchestrator changed it. It carries the job as it is.
type jobConflict struct {
	codedError
	job job
}

// job is one piece of work. Title is never taken from the prompt: a
// view-only client sees it. Agent names the agent working on it; Worktree,
// the git worktree made for it, is only ever written by the server.
type job struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Prompt    string `json:"prompt,omitempty"`
	Note      string `json:"note,omitempty"`
	State     string `json:"state"`
	CreatedBy string `json:"createdBy"`
	// StartedBy: the activity key of the pane whose termote agents start
	// started the job last (a job the PWA made, taken up with --job, too);
	// the CLI on this machine writes it only, at each start, with or without
	// the agent the server sees by then. "cli" (or
	// "machine", over the bridge) when the last start could not tell its
	// pane; empty for a job no start took, in a file written before it was
	// kept, and for such a start of an older Termote.
	StartedBy string `json:"startedBy,omitempty"`
	// Priority: high, low, or empty for normal (job_deps.go).
	Priority string `json:"priority,omitempty"`
	// After: the jobs this one waits on, in the order added.
	After []string `json:"after,omitempty"`
	// Workspace: a client sets it only while the job has no agent and no
	// worktree; after that only the server does.
	Workspace string `json:"workspace,omitempty"`
	// Repo: the main checkout of the workspace's repository, written by
	// the server only (job_repo.go).
	Repo string `json:"repo,omitempty"`
	// Issue: the GitHub issue the job was made from, read by the server
	// from the workspace's repository, never taken from a request
	// (job_issue.go). A client sets or clears it only while the job has no
	// agent and no worktree.
	Issue    *jobIssue `json:"issue,omitempty"`
	Agent    *jobAgent `json:"agent,omitempty"`
	Worktree *jobTree  `json:"worktree,omitempty"`
	// Teardown: the teardown run before Termote removed the job's
	// worktree, its state only, written by the server only.
	Teardown *setupRunRef `json:"teardown,omitempty"`
	// ReadTS, ReadConv: the last entry time and conversation of the turn
	// the orchestrator read last (termote agents read); a later entry, or
	// another conversation, is a turn it has not read.
	ReadTS   string `json:"readTs,omitempty"`
	ReadConv string `json:"readConv,omitempty"`
	// Reported: the dialog wait --job reported last, so a dialog the user
	// keeps open is reported once.
	Reported string   `json:"reported,omitempty"`
	Diff     *jobDiff `json:"diff,omitempty"`
	// CI: the job's pull requests and their checks (job_pr.go).
	CI *jobCI `json:"ci,omitempty"`
	// Run: how the dispatcher starts the job on its own once the user
	// approved it (job_run.go); Dispatch: its starts so far, and the lease
	// of the one under way (job_dispatch.go). The server writes Dispatch
	// only, and Run's approval only from a full client.
	Run      *jobRun      `json:"run,omitempty"`
	Dispatch *jobDispatch `json:"dispatch,omitempty"`
	// Check: how the check of a run with Check goes (job_check.go),
	// written by the server only.
	Check *jobCheck `json:"check,omitempty"`
	// Cleared: the user let the jobs waiting on it go on though its check
	// did not pass (job_chain.go), written by the server only.
	Cleared *jobCleared `json:"cleared,omitempty"`
	Grants  []grant     `json:"grants,omitempty"`
	Events  []jobEvent  `json:"events,omitempty"`
	Created time.Time   `json:"created"`
	Updated time.Time   `json:"updated"`
}

// jobAgent is the agent a job was given to, and what tells it from another
// agent that later runs at the same pane address: tmux reuses %N once its
// server restarts, so the address alone proves nothing. PID and Start are
// the agent process's (Start its start time, so a reused pid differs);
// where the backend finds no process (PID 0), the session id stands in.
type jobAgent struct {
	Key     string `json:"key"`
	PaneID  string `json:"paneId"`
	Kind    string `json:"kind"`
	GroupID string `json:"groupId,omitempty"`
	Ref     string `json:"ref,omitempty"`
	PID     int    `json:"pid,omitempty"`
	Start   string `json:"start,omitempty"`
	Session string `json:"session,omitempty"`
}

// jobTree is the worktree made for a job, as the server's own list named it.
type jobTree struct {
	Branch  string `json:"branch"`
	Base    string `json:"base,omitempty"`
	Dir     string `json:"dir"`
	GroupID string `json:"groupId,omitempty"`
	// Made: the start that recorded it made the worktree (not one opened
	// again that the user had), so job finish may remove it; false again
	// once a finish removed it. Only the server writes it, from a request
	// over the local socket.
	Made bool `json:"made,omitempty"`
	// Setup: the newest setup run in the worktree, its state only (never
	// output), written by the server only.
	Setup *setupRunRef `json:"setup,omitempty"`
}

// jobDiff is what the last termote agents diff --stat of the job's pane
// counted.
type jobDiff struct {
	Commits int    `json:"commits"`
	Files   int    `json:"files"`
	Head    string `json:"head,omitempty"`
	At      string `json:"at"`
}

// jobEvent is one line of a job's history: kind is created, started,
// continued, sent, read, answered, stopped, diff, state, agent, note,
// grant, revoked, delegated, pr (attached or detached), ci (a check failed,
// every pull request merged), ci_sent, ci_failed_send, finished,
// finish_partial, priority, after (+id or -id), workspace or deps (a job it
// waited on left the ledger).
type jobEvent struct {
	At   string `json:"at"`
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
	// By: the pane (its activity key) or the other Termote (its origin
	// key) that changed the job's state, when one said so.
	By string `json:"by,omitempty"`
}

// jobFile is the ledger as saved. Asks (ask_store.go) share the file and
// its lock, so a write that drops them for finished jobs reads both at once.
// A version before them reads the file and drops the asks when it writes.
type jobFile struct {
	V      int   `json:"v"`
	Jobs   []job `json:"jobs"`
	Asks   []ask `json:"asks,omitempty"`
	AskSeq int   `json:"askSeq,omitempty"`
	// Remote: the jobs this server's orchestrators own on its machines
	// (remote_jobs.go).
	Remote []remoteJob `json:"remote,omitempty"`
}

// jobStore keeps the ledger as taskStore keeps the tasks: a file that
// cannot be read is an error, never overwritten, and every write holds
// jobs.lock and reads the file again first.
type jobStore struct {
	dir string
	now func() time.Time

	// onReview, when set, is told the id of a job that moved to review,
	// after the write (the push watcher).
	onReview atomic.Pointer[func(id string)]
	// onUnapproved, when set, is told the id of a chained job whose
	// approval a write ended (tidyChains), after the write.
	onUnapproved atomic.Pointer[func(id string)]

	writeMu sync.Mutex
	mu      sync.Mutex
	list    []job
	asks    []ask
	askSeq  int
	remote  []remoteJob
	// readOnly: the file is a newer version's
	readOnly bool
	// deliverySince: when this ledger was first opened by a Termote that
	// records an answer's delivery (askDeliveryMark).
	deliverySince time.Time
	modTime       time.Time
	size          int64
	badTime       time.Time
	badSize       int64
}

func newJobStore(dir string) (*jobStore, error) {
	if dir == "" {
		return nil, errors.New("no jobs state dir")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	if err := checkPrivateDir(dir); err != nil {
		return nil, err
	}
	s := &jobStore{dir: dir, now: time.Now}
	removeStatePartsLocked(dir, jobsLock, jobsLockWait, jobPartRe)
	s.deliverySince = loadAskDeliverySince(dir, s.now())
	s.mu.Lock()
	if err := s.reloadLocked(); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.mu.Unlock()
	s.revokeRefusedGrants()
	return s, nil
}

// revokeRefusedGrants revokes, once as the ledger opens, every bash grant
// still in force that the rules refuse (grantRulesRefuse: one made under
// older rules), so the PWA shows it ended rather than in force: grantInForce
// already lets it answer nothing. Nothing is written when there is none;
// a failed write is logged, and grantInForce still holds.
func (s *jobStore) revokeRefusedGrants() {
	refused := func(g grant, now time.Time) bool {
		return grantUnexpired(g, now) && grantRulesRefuse(g)
	}
	now := s.now()
	list, readOnly := s.jobs()
	if readOnly || !slices.ContainsFunc(list, func(j job) bool {
		return slices.ContainsFunc(j.Grants, func(g grant) bool { return refused(g, now) })
	}) {
		return
	}
	type revoked struct{ job, grant string }
	var done []revoked
	err := s.change(func(list []job) ([]job, error) {
		done = nil
		for i := range list {
			j := &list[i]
			changed := false
			for k := range j.Grants {
				if refused(j.Grants[k], now) {
					j.Grants[k].Revoked = now.UTC().Format(activityTimeFormat)
					s.addEvent(j, "revoked", grantText(j.Grants[k]))
					done = append(done, revoked{j.ID, j.Grants[k].ID})
					changed = true
				}
			}
			if changed {
				j.Updated = s.stamp(j.Updated)
			}
		}
		return list, nil
	})
	if err != nil {
		log.Printf("jobs: revoke grants the rules refuse: %v", err)
		return
	}
	for _, r := range done {
		auditf("grant_revoked", "grant", r.grant, "job", r.job, "reason", "rules_changed", "by", "server")
	}
}

func (s *jobStore) path() string { return filepath.Join(s.dir, jobsFile) }

func (s *jobStore) readLocked() (jobFile, os.FileInfo, error) {
	fi, err := os.Lstat(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return jobFile{V: jobsFormat}, nil, nil
	}
	if err != nil {
		return jobFile{}, nil, fmt.Errorf("read %s: %w", jobsFile, err)
	}
	if fi.Size() > maxJobsRead {
		return jobFile{}, nil, fmt.Errorf("%s is larger than %d bytes", jobsFile, maxJobsRead)
	}
	data, err := readStateFile(s.path())
	if err != nil {
		return jobFile{}, nil, fmt.Errorf("read %s: %w", jobsFile, err)
	}
	var f jobFile
	if err := json.Unmarshal(data, &f); err != nil {
		return jobFile{}, nil, fmt.Errorf("%s is corrupt: %w", jobsFile, err)
	}
	if f.V < 1 {
		return jobFile{}, nil, fmt.Errorf("%s is corrupt: no format version", jobsFile)
	}
	return f, fi, nil
}

func (s *jobStore) reloadLocked() error {
	f, fi, err := s.readLocked()
	if err != nil {
		return err
	}
	s.list = f.Jobs
	recoverDeliveries(f.Asks, s.deliverySince)
	s.asks, s.askSeq, s.remote = f.Asks, f.AskSeq, f.Remote
	s.readOnly = f.V > jobsFormat
	s.modTime, s.size = time.Time{}, 0
	if fi != nil {
		s.modTime, s.size = fi.ModTime(), fi.Size()
	}
	return nil
}

func (s *jobStore) maybeReloadLocked() {
	fi, err := os.Lstat(s.path())
	switch {
	case errors.Is(err, os.ErrNotExist):
		if s.size == 0 && s.modTime.IsZero() {
			return
		}
	case err != nil:
		return
	case fi.ModTime().Equal(s.modTime) && fi.Size() == s.size,
		fi.ModTime().Equal(s.badTime) && fi.Size() == s.badSize:
		return
	}
	if err := s.reloadLocked(); err != nil {
		log.Printf("jobs: %v", err)
		if fi != nil {
			s.badTime, s.badSize = fi.ModTime(), fi.Size()
		}
	}
}

// jobs returns a copy of every job, newest first, and whether a newer
// version's file makes them read-only.
func (s *jobStore) jobs() ([]job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maybeReloadLocked()
	out := make([]job, len(s.list))
	for i, j := range s.list {
		out[i] = j.clone()
	}
	slices.SortStableFunc(out, func(a, b job) int { return b.Created.Compare(a.Created) })
	return out, s.readOnly
}

// jobsNamed returns copies of the jobs of ids there are and of the questions
// about them, and what names the ledger's content as a whole (its jobs and
// its questions): the file's time and size, which every write changes.
func (s *jobStore) jobsNamed(ids []string) (f jobFile, mark string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maybeReloadLocked()
	for _, j := range s.list {
		if slices.Contains(ids, j.ID) {
			f.Jobs = append(f.Jobs, j.clone())
		}
	}
	f.Asks = cloneAsks(slices.DeleteFunc(slices.Clone(s.asks), func(q ask) bool { return !slices.Contains(ids, q.Job) }))
	return f, fmt.Sprintf("%d/%d", s.modTime.UnixNano(), s.size)
}

// job returns the job with id, as the file holds it now.
func (s *jobStore) job(id string) (job, bool) {
	list, _ := s.jobs()
	i := slices.IndexFunc(list, func(j job) bool { return j.ID == id })
	if i < 0 {
		return job{}, false
	}
	return list[i], true
}

// clone copies j deep enough that a change to the copy never reaches j.
func (j job) clone() job {
	if j.Agent != nil {
		a := *j.Agent
		j.Agent = &a
	}
	if j.Worktree != nil {
		w := *j.Worktree
		j.Worktree = &w
	}
	if j.Diff != nil {
		d := *j.Diff
		j.Diff = &d
	}
	if j.Issue != nil {
		i := *j.Issue
		j.Issue = &i
	}
	j.CI = j.CI.clone()
	j.Run = j.Run.clone()
	j.Dispatch = j.Dispatch.clone()
	j.Check = j.Check.clone()
	if j.Cleared != nil {
		c := *j.Cleared
		j.Cleared = &c
	}
	j.After = slices.Clone(j.After)
	j.Events = slices.Clone(j.Events)
	j.Grants = slices.Clone(j.Grants)
	for i := range j.Grants {
		j.Grants[i].Uses = slices.Clone(j.Grants[i].Uses)
		j.Grants[i].Bots = slices.Clone(j.Grants[i].Bots)
	}
	return j
}

// change runs op on the jobs as the file holds them now, under jobs.lock,
// drops the finished jobs past jobsDoneKeep and writes the result. On any
// failure nothing changes.
func (s *jobStore) change(op func([]job) ([]job, error)) error {
	return s.changeFile(func(f *jobFile) error {
		next, err := op(f.Jobs)
		if err != nil {
			return err
		}
		f.Jobs = next
		return nil
	})
}

// changeFile is change for an op that reads or changes the asks too. After
// op, the finished jobs past jobsDoneKeep are dropped, then the asks they
// leave with nothing to wait for (pruneAsks).
func (s *jobStore) changeFile(op func(f *jobFile) error) error {
	// Told last, once both locks are free.
	var unapproved []string
	defer func() { s.tellUnapproved(unapproved) }()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	unlock, err := lockStateFile(filepath.Join(s.dir, jobsLock), jobsLockWait)
	if errors.Is(err, errStateLockTimeout) {
		log.Printf("jobs: %s still locked after %s", jobsLock, jobsLockWait)
		return errJobsBusy
	}
	if err != nil {
		return fmt.Errorf("lock %s: %w", jobsFile, err)
	}
	defer unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadLocked(); err != nil {
		return err
	}
	if s.readOnly {
		return errJobsNewer
	}
	f := jobFile{V: jobsFormat, Jobs: make([]job, len(s.list)), Asks: cloneAsks(s.asks), AskSeq: s.askSeq, Remote: slices.Clone(s.remote)}
	for i, j := range s.list {
		f.Jobs[i] = j.clone()
	}
	if err := op(&f); err != nil {
		return err
	}
	cutoff := s.now().Add(-jobsDoneKeep)
	pins := chainPins(f.Jobs)
	f.Jobs = slices.DeleteFunc(f.Jobs, func(j job) bool { return jobFinished(j.State) && j.Updated.Before(cutoff) && !pins[j.ID] })
	s.pruneAfter(&f)
	lost := s.tidyChains(s.list, &f)
	pruneAsks(&f, cutoff)
	f.V = jobsFormatBase
	if slices.ContainsFunc(f.Asks, func(q ask) bool { return q.Kind == askReview }) {
		f.V = jobsFormatReview
	}
	if slices.ContainsFunc(f.Asks, func(q ask) bool { return q.Kind == askReview && len(q.Hashes) > 0 }) {
		f.V = jobsFormatHashed
	}
	if slices.ContainsFunc(f.Jobs, func(j job) bool { return j.Check != nil || j.Run != nil && j.Run.Check }) {
		f.V = jobsFormatChecked
	}
	if slices.ContainsFunc(f.Jobs, func(j job) bool { return j.Cleared != nil || j.Run != nil && j.Run.AfterCheck }) {
		f.V = jobsFormatChained
	}
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if int64(len(data)) > maxJobsRead {
		log.Printf("jobs: a write of %d bytes refused, over %d", len(data), maxJobsRead)
		return errJobsFull
	}
	if err := writeStateFile("jobs", s.dir, "jobs", s.path(), data, false); err != nil {
		return fmt.Errorf("write %s: %w", jobsFile, err)
	}
	s.list, s.asks, s.askSeq, s.remote = f.Jobs, f.Asks, f.AskSeq, f.Remote
	s.modTime, s.size = time.Time{}, 0
	if fi, err := os.Lstat(s.path()); err == nil {
		s.modTime, s.size = fi.ModTime(), fi.Size()
	}
	unapproved = lost
	return nil
}

// stamp is a write's time, after prev, so updated changes with every write.
func (s *jobStore) stamp(prev time.Time) time.Time {
	t := s.now().UTC().Round(0)
	if !t.After(prev) {
		t = prev.Add(time.Nanosecond)
	}
	return t
}

// addEvent appends an event to j, keeping the newest maxJobEvents.
func (s *jobStore) addEvent(j *job, kind, text string) {
	s.addEventBy(j, kind, text, "")
}

// addEventBy is addEvent naming who made the change (jobEvent.By).
func (s *jobStore) addEventBy(j *job, kind, text, by string) {
	j.Events = append(j.Events, jobEvent{At: s.now().UTC().Format(activityTimeFormat), Kind: kind, Text: clipJobText(text, maxJobEventText),
		By: clipJobText(by, 128)})
	if n := len(j.Events) - maxJobEvents; n > 0 {
		j.Events = slices.Delete(j.Events, 0, n)
	}
}

// create adds j (its ID, times and first event set here); at maxJobs the
// oldest finished job makes room.
func (s *jobStore) create(j job) (job, error) { return s.add(j, false) }

// createKeepingFinished is create refusing (errTooManyJobs) rather than
// dropping a finished job, checked under the lock with the write: job
// import's guarantee holds against a job added meanwhile.
func (s *jobStore) createKeepingFinished(j job) (job, error) { return s.add(j, true) }

func (s *jobStore) add(j job, keepFinished bool) (job, error) {
	j.ID = ""
	j, _, err := s.addIf(j, keepFinished, nil)
	return j, err
}

// addOnce is create for a job the server makes (j.ID set, or "" for a new
// one), unless a job of the ledger is the same (same): then that job is
// returned, and made is false.
func (s *jobStore) addOnce(j job, same func(job) bool) (job, bool, error) {
	return s.addIf(j, false, same)
}

func (s *jobStore) addIf(j job, keepFinished bool, same func(job) bool) (job, bool, error) {
	made := true
	err := s.change(func(list []job) ([]job, error) {
		if same != nil {
			if i := slices.IndexFunc(list, same); i >= 0 {
				made = false
				j = list[i].clone()
				return nil, errNoChange
			}
		}
		if err := checkAfter(list, "", j.After); err != nil {
			return nil, err
		}
		if len(list) >= maxJobs {
			// Finished jobs make room, oldest first.
			if i := oldestFinished(append(slices.Clone(list), j)); i >= 0 && i < len(list) && !keepFinished {
				list = slices.Delete(list, i, i+1)
			} else {
				return nil, errTooManyJobs
			}
		}
		if j.ID == "" {
			j.ID = newTemplateID()
		}
		j.Created = s.stamp(time.Time{})
		j.Updated = j.Created
		s.addEvent(&j, "created", "")
		list = append(list, j)
		// A job it waits on dropped for room leaves its after now, so the
		// job returned is the one written.
		s.pruneAfterJobs(list)
		j = list[len(list)-1].clone()
		return list, nil
	})
	if !made {
		return j, false, nil
	}
	if err == nil && j.State == "review" {
		if f := s.onReview.Load(); f != nil {
			(*f)(j.ID)
		}
	}
	return j, err == nil, err
}

func oldestFinished(list []job) int {
	at, pins := -1, chainPins(list)
	for i, j := range list {
		if jobFinished(j.State) && !pins[j.ID] && (at < 0 || j.Updated.Before(list[at].Updated)) {
			at = i
		}
	}
	return at
}

// update runs op on the job with id, refusing a stale updated (when one is
// given) with the job as it is, and stamps it.
func (s *jobStore) update(id, updated string, op func(*job) error) (job, error) {
	return s.updateWith(id, updated, func(_ []job, j *job) error { return op(j) })
}

// updateWith is update for an op that reads the other jobs too (the list
// as the file holds it now, j among them).
func (s *jobStore) updateWith(id, updated string, op func(list []job, j *job) error) (job, error) {
	return s.updateIn(id, updated, func(f *jobFile, j *job) error { return op(f.Jobs, j) })
}

// updateIn is updateWith for an op that reads the questions too: one asked
// before the write is seen.
func (s *jobStore) updateIn(id, updated string, op func(f *jobFile, j *job) error) (job, error) {
	var saved job
	var before string
	err := s.changeFile(func(f *jobFile) error {
		list := f.Jobs
		i := slices.IndexFunc(list, func(j job) bool { return j.ID == id })
		if i < 0 {
			return errJobNotFound
		}
		if updated != "" && list[i].Updated.Format(time.RFC3339Nano) != updated {
			return &jobConflict{codedError{"job_conflict", "the job was changed elsewhere", http.StatusConflict}, list[i]}
		}
		before = list[i].State
		if err := op(f, &list[i]); err != nil {
			return err
		}
		list[i].Updated = s.stamp(list[i].Updated)
		saved = list[i].clone()
		return nil
	})
	if err == nil && before != "review" && saved.State == "review" {
		if f := s.onReview.Load(); f != nil {
			(*f)(saved.ID)
		}
	}
	return saved, err
}

// setOnReview has f told of every job that moves to review.
func (s *jobStore) setOnReview(f func(id string)) { s.onReview.Store(&f) }

// remove deletes job id and returns it as it was; finishedOnly refuses one
// that is not finished, checked under the lock that deletes it. No chained job
// goes on from a pass of it: removeVouched has them.
func (s *jobStore) remove(id, updated string, finishedOnly bool) (job, error) {
	return s.removeVouched(id, updated, finishedOnly, func(job, job) (string, bool) { return "", false })
}

// removeVouched is remove, vouch telling which chained jobs go on from the
// passed work of the one removed (forgetChained).
func (s *jobStore) removeVouched(id, updated string, finishedOnly bool, vouch func(gone, j job) (string, bool)) (job, error) {
	var gone job
	err := s.change(func(list []job) ([]job, error) {
		i := slices.IndexFunc(list, func(j job) bool { return j.ID == id })
		if i < 0 {
			return nil, errJobNotFound
		}
		if updated != "" && list[i].Updated.Format(time.RFC3339Nano) != updated {
			return nil, &jobConflict{codedError{"job_conflict", "the job was changed elsewhere", http.StatusConflict}, list[i]}
		}
		if finishedOnly && !jobFinished(list[i].State) {
			return nil, errJobUnfinished
		}
		if list[i].leasing() {
			// Termote is starting its agent: what it makes is the lease's
			// to undo, never left behind unrecorded.
			return nil, errJobDispatching
		}
		gone = list[i].clone()
		forgetChained(list, gone, vouch)
		return slices.Delete(list, i, i+1), nil
	})
	return gone, err
}

// ownedBy: the pane with the activity key key made the job or started it
// last, so it may finish it, wait on it with --mine and ask about it.
func (j job) ownedBy(key string) bool {
	return key != "" && (j.CreatedBy == key || j.StartedBy == key)
}

// serverMade: one of the server's own loops (a schedule, a pull request
// trigger) made j for an approved template, and no pane started it since:
// no pane owns it. Its run names the template it came from, which no client
// can set (applyRunInput), and its creator is that template.
func (j job) serverMade() bool {
	return j.templateMade() && (j.StartedBy == "" || j.StartedBy == startedByDispatcher)
}

// templateMade: a schedule or a pull request trigger made j, whoever started
// it since.
func (j job) templateMade() bool {
	if j.Run == nil || j.Run.ApprovedFrom == nil {
		return false
	}
	from := j.Run.ApprovedFrom
	return (from.Source == scheduleSource || from.Source == prTriggerSource) && j.CreatedBy == from.Source+":"+from.ID
}

// renameGroup follows a Zellij group renamed from from to to, as the
// activity tracker does: every id the jobs and the asks keep that starts
// with the group's moves with it, the orchestrator's key too (CreatedBy,
// StartedBy, and the owner of its jobs on the machines),
// so jobs --mine and the asks still find their pane.
func (s *jobStore) renameGroup(from, to string) {
	err := s.changeFile(func(f *jobFile) error {
		list := f.Jobs
		for i := range f.Remote {
			f.Remote[i].Owner = renamedGroupID(f.Remote[i].Owner, from, to)
		}
		for i := range f.Asks {
			q := &f.Asks[i]
			q.CreatedBy = renamedGroupID(q.CreatedBy, from, to)
			q.Agent.Key = renamedGroupID(q.Agent.Key, from, to)
			q.Agent.PaneID = renamedGroupID(q.Agent.PaneID, from, to)
			q.Agent.GroupID = renamedGroupID(q.Agent.GroupID, from, to)
		}
		for i := range list {
			j := &list[i]
			j.CreatedBy = renamedGroupID(j.CreatedBy, from, to)
			j.StartedBy = renamedGroupID(j.StartedBy, from, to)
			j.Workspace = renamedGroupID(j.Workspace, from, to)
			if j.Dispatch != nil {
				j.Dispatch.AgentKey = renamedGroupID(j.Dispatch.AgentKey, from, to)
				if l := j.Dispatch.Lease; l != nil {
					l.By = renamedGroupID(l.By, from, to)
				}
			}
			if j.Agent != nil {
				j.Agent.Key = renamedGroupID(j.Agent.Key, from, to)
				j.Agent.PaneID = renamedGroupID(j.Agent.PaneID, from, to)
				j.Agent.GroupID = renamedGroupID(j.Agent.GroupID, from, to)
			}
			if j.Worktree != nil {
				j.Worktree.GroupID = renamedGroupID(j.Worktree.GroupID, from, to)
			}
			for g := range j.Grants {
				a := &j.Grants[g].Agent
				a.Key = renamedGroupID(a.Key, from, to)
				a.PaneID = renamedGroupID(a.PaneID, from, to)
				a.GroupID = renamedGroupID(a.GroupID, from, to)
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("jobs: rename %s: %v", from, err)
	}
}

// cleanJobText is s with control and hidden characters removed (a tab or
// a line break is kept where multi says so), trimmed.
func cleanJobText(s string, multi bool) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if multi && (r == '\n' || r == '\t') {
			return r
		}
		if unicode.IsControl(r) || hiddenRune(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// clipJobText is s on one line, at most n runes.
func clipJobText(s string, n int) string {
	return cutRunes(strings.Join(strings.Fields(cleanJobText(s, true)), " "), n)
}

// validJobTitle cleans a title: one line, 1 to maxJobTitle runes.
func validJobTitle(t string) (string, error) {
	t = cleanJobText(strings.Join(strings.Fields(t), " "), false)
	switch n := utf8.RuneCountInString(t); {
	case n == 0:
		return "", invalidJob("the title is empty")
	case n > maxJobTitle:
		return "", invalidJob(fmt.Sprintf("the title is longer than %d characters", maxJobTitle))
	}
	return t, nil
}

func validJobNote(n string) (string, error) {
	n = cleanJobText(n, true)
	if len(n) > maxJobNote {
		return "", invalidJob(fmt.Sprintf("the note is larger than %d bytes", maxJobNote))
	}
	return n, nil
}

func validJobPrompt(p string) (string, error) {
	p = cleanJobText(p, true)
	if len(p) > maxJobPrompt {
		return "", invalidJob(fmt.Sprintf("the prompt is larger than %d bytes", maxJobPrompt))
	}
	return p, nil
}

func validJobState(st string) error {
	if !slices.Contains(jobStates, st) {
		return invalidJob("unknown state")
	}
	return nil
}
