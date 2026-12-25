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
	"time"
	"unicode/utf8"
)

// Schedules (<jobs dir>/schedules.json): jobs the server adds to the ledger
// on a cron expression, each from a template the user approved
// (runTemplate, rule schedule-v1). The dispatcher (job_dispatch.go) starts
// them like any approved job, checking each one against its schedule as it
// is then (derivedApproved): a schedule changed since leaves its waiting
// jobs unapproved. Only a signed-in browser (canGrant) creates, changes, approves a schedule or runs a missed one; an agent
// only proposes one (schedule_proposal.go). A schedule keeps its
// repository's main checkout, never a workspace id (tmux numbers them
// again), and each run takes a workspace open on that repository then.
//
// Lock order: a write holds schedules.lock, then the store's mu, and
// calls nothing outside the store; the job ledger is never called while
// schedules.lock is held, nor this store while jobs.lock is. A run is
// recorded as pendingFire (with the job's id) before the job is made, then
// as lastFire after, so a server that stops between the two makes that
// same job at its next start (createDerived returns the one it finds).

const (
	schedulesFile = "schedules.json"
	schedulesLock = "schedules.lock"
	// schedulesFormat is the highest v this Termote reads and writes; a
	// file with a higher one is read only. A file without a pull request
	// trigger nor the mark of the review kind's dropped is written as 1, so
	// a Termote before them still changes it; one without a trigger's
	// reviewers as 2, the same way.
	schedulesFormat = schedulesReviewersFormat
	maxSchedules    = 50
	// maxScheduleProposals agents' proposals wait, the oldest dropped.
	maxScheduleProposals = 10
	scheduleProposalTTL  = 7 * 24 * time.Hour
	// maxScheduleTitle leaves room in a job's title for the run's time.
	maxScheduleTitle = maxJobTitle - 20
	scheduleKeep     = 5
	maxScheduleKeep  = 50
	// scheduleRule is the rule that turns a schedule into a job: a run's
	// branch is the schedule's with -<yyyymmdd-hhmm> of its time, and its
	// title the schedule's with the date and time.
	scheduleRule        = "schedule-v1"
	scheduleSource      = "schedule"
	scheduleBranchTime  = "20060102-1504"
	scheduleTitleTime   = "2006-01-02 15:04"
	scheduleBody        = 32 << 10
	maxScheduleFileRead = 4 << 20
)

var schedulesLockWait = 2 * time.Second

var schedulePartRe = regexp.MustCompile(`^\.schedules-[0-9a-f]{16}\.part$`)

var (
	errSchedulesUnavailable = &codedError{"schedules_unavailable", "schedules are not available on this server", http.StatusServiceUnavailable}
	errSchedulesNewer       = &codedError{"newer_format", "the schedules were saved by a newer Termote: update it to change them", http.StatusConflict}
	errScheduleNotFound     = &codedError{"schedule_not_found", "no such schedule", http.StatusNotFound}
	errTooManySchedules     = &codedError{"too_many_schedules", fmt.Sprintf("up to %d schedules", maxSchedules), http.StatusConflict}
	errScheduleChanged      = &codedError{"schedule_changed", "the schedule changed since it was read: read it again", http.StatusConflict}
	errScheduleNoMissed     = &codedError{"schedule_no_missed", "the schedule has no missed run", http.StatusConflict}
	errScheduleRepoClosed   = &codedError{"schedule_repo_closed", "no workspace of the schedule's repository is open", http.StatusConflict}
	errScheduleOverlap      = &codedError{"schedule_overlap", "a run of this schedule is still to do or under way", http.StatusConflict}
	errScheduleNoRepo       = &codedError{"schedule_no_repo", "a schedule runs in a workspace of a git repository", http.StatusConflict}
	errProposalNotFound     = &codedError{"proposal_gone", "the proposal was applied, dismissed or expired", http.StatusConflict}
	errSchedulesUnreadable  = &codedError{"schedules_unreadable", "the schedules could not be read", http.StatusInternalServerError}
	errScheduleRunPending   = &codedError{"schedule_run_pending", "the missed run is being made: it cannot be skipped now", http.StatusConflict}
)

func invalidSchedule(msg string) *codedError {
	return &codedError{"schedule_invalid", msg, http.StatusBadRequest}
}

// schedule is one schedule. Repo is written by the server only, from the
// workspace the user picked; it never reaches a client.
type schedule struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Cron     string `json:"cron"`
	Timezone string `json:"timezone"`
	Repo     string `json:"repo"`
	// RepoLabel: the repository's folder name, what the PWA shows.
	RepoLabel string `json:"repoLabel"`
	Prompt    string `json:"prompt"`
	// Run: the template's run; its approval names templateDigest.
	Run     jobRun `json:"run"`
	Keep    int    `json:"keep"`
	Enabled bool   `json:"enabled"`
	// Since: runs due after it count (made, turned on, its time changed),
	// so a schedule never owes runs from before.
	Since    time.Time `json:"since"`
	LastFire time.Time `json:"lastFire,omitempty"`
	// PendingFire: a run decided whose job may not be made yet.
	PendingFire *schedulePending `json:"pendingFire,omitempty"`
	// Missed: the runs that did not start, folded into the latest.
	Missed *scheduleMissed `json:"missed,omitempty"`
	// Skipped: runs skipped in a row while one before was to do or under
	// way; the first one is pushed.
	Skipped int       `json:"skipped,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

type schedulePending struct {
	At  time.Time `json:"at"`
	Job string    `json:"job"`
	// Missed: the user's Run now of the schedule's missed runs, which stay
	// recorded until its job is made.
	Missed bool `json:"missed,omitempty"`
}

// Why a run was missed.
const (
	missedLate       = "late"
	missedRepoClosed = "repo_closed"
	missedFailed     = "failed"
)

type scheduleMissed struct {
	At     time.Time `json:"at"`
	Count  int       `json:"count"`
	Reason string    `json:"reason"`
}

// scheduleProposal is an agent's schedule, for the user to edit, approve
// and apply in the PWA. Repo and RepoLabel come from the workspace it
// names, looked up by the server; Repo never reaches a client, and the
// form offers the workspace open on it now, not the id the agent gave
// (tmux may have given that id to another repository's workspace since).
type scheduleProposal struct {
	ID        string        `json:"id"`
	Input     scheduleInput `json:"input"`
	Repo      string        `json:"repo,omitempty"`
	RepoLabel string        `json:"repoLabel,omitempty"`
	// From: the Termote whose CLI proposed it over the bridge, its origin
	// key (originKey), or "origin" when that one did not name itself; ""
	// when this machine's own CLI did.
	From    string    `json:"from,omitempty"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
}

type scheduleFile struct {
	V         int                `json:"v"`
	Schedules []schedule         `json:"schedules"`
	Proposals []scheduleProposal `json:"proposals,omitempty"`
	// Triggers: the pull request triggers (pr_trigger_store.go).
	Triggers []prTrigger `json:"triggers,omitempty"`
	// LegacyTriggersDropped: triggers of the review kind were dropped when
	// read (dropLegacyTriggers); kept until the user dismisses the PWA's
	// banner, whatever else writes the file meanwhile.
	LegacyTriggersDropped bool `json:"legacyTriggersDropped,omitempty"`
}

func (s schedule) clone() schedule {
	if r := s.Run.clone(); r != nil {
		s.Run = *r
	}
	if s.PendingFire != nil {
		p := *s.PendingFire
		s.PendingFire = &p
	}
	if s.Missed != nil {
		m := *s.Missed
		s.Missed = &m
	}
	return s
}

// template is the run template s makes jobs from; the workspace is set per
// run.
func (s schedule) template() runTemplate {
	return runTemplate{Rule: scheduleRule, Title: s.Title, Prompt: s.Prompt, Repo: s.Repo, Run: *s.Run.clone()}
}

// sameSchedule: a and b hold the same content, whatever their id, times and
// state.
func sameSchedule(a, b schedule) bool {
	return templateDigest(a.template()) == templateDigest(b.template()) && a.Cron == b.Cron && a.Timezone == b.Timezone &&
		a.Keep == b.Keep && a.Enabled == b.Enabled
}

// approved: s's approval holds for it as it is.
func (s schedule) approved() bool {
	return s.Run.Approval != nil && s.Run.Approval.Digest == templateDigest(s.template())
}

// scheduleStore keeps schedules.json as jobStore keeps the ledger: a file
// that cannot be read is an error, never overwritten, and every write
// holds schedules.lock and reads the file again first.
type scheduleStore struct {
	dir     string
	now     func() time.Time
	writeMu sync.Mutex
	mu      sync.Mutex
	// legacyLogged: dropLegacyTriggers logged its line (under mu).
	legacyLogged bool
}

func newScheduleStore(dir string) (*scheduleStore, error) {
	if dir == "" {
		return nil, errors.New("no jobs state dir")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := checkPrivateDir(dir); err != nil {
		return nil, err
	}
	removeStatePartsLocked(dir, schedulesLock, schedulesLockWait, schedulePartRe)
	s := &scheduleStore{dir: dir, now: time.Now}
	if _, _, err := s.read(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *scheduleStore) path() string { return filepath.Join(s.dir, schedulesFile) }

// read is the file as it is now, and whether a newer Termote wrote it.
func (s *scheduleStore) read() (scheduleFile, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readLocked()
}

func (s *scheduleStore) readLocked() (scheduleFile, bool, error) {
	fi, err := os.Lstat(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return scheduleFile{V: schedulesFormat}, false, nil
	}
	if err != nil {
		return scheduleFile{}, false, fmt.Errorf("read %s: %w", schedulesFile, err)
	}
	if fi.Size() > maxScheduleFileRead {
		return scheduleFile{}, false, fmt.Errorf("%s is larger than %d bytes", schedulesFile, maxScheduleFileRead)
	}
	data, err := readStateFile(s.path())
	if err != nil {
		return scheduleFile{}, false, fmt.Errorf("read %s: %w", schedulesFile, err)
	}
	var f scheduleFile
	if err := json.Unmarshal(data, &f); err != nil {
		return scheduleFile{}, false, fmt.Errorf("%s is corrupt: %w", schedulesFile, err)
	}
	if f.V < 1 {
		return scheduleFile{}, false, fmt.Errorf("%s is corrupt: no format version", schedulesFile)
	}
	if f.V > schedulesFormat {
		return f, true, nil
	}
	s.dropLegacyTriggers(&f)
	return f, false, nil
}

// dropLegacyTriggers takes out of f the triggers of the review kind (made
// before triggers became sources of events; never released), marking f so
// the PWA asks the user to make them again. Read on every read, written
// with the next write: the file itself is never rewritten only for it.
func (s *scheduleStore) dropLegacyTriggers(f *scheduleFile) {
	n := len(f.Triggers)
	f.Triggers = slices.DeleteFunc(f.Triggers, legacyTrigger)
	if len(f.Triggers) == n {
		return
	}
	f.LegacyTriggersDropped = true
	if !s.legacyLogged {
		s.legacyLogged = true
		log.Printf("pr triggers: %d trigger(s) of the review kind dropped: make them again in the PWA (Plan, Review pull request)", n-len(f.Triggers))
	}
}

// list is every schedule (oldest first) and the proposals not expired;
// errSchedulesUnreadable (logged) when the file cannot be read, never an
// empty list. A file not made yet is none.
func (s *scheduleStore) list() ([]schedule, []scheduleProposal, bool, error) {
	f, newer, err := s.read()
	if err != nil {
		log.Printf("schedules: %v", err)
		return nil, nil, false, errSchedulesUnreadable
	}
	now := s.now()
	props := slices.DeleteFunc(f.Proposals, func(p scheduleProposal) bool { return !now.Before(p.Expires) })
	return f.Schedules, props, newer, nil
}

// get is schedule id; none when it is not there or the file cannot be read
// (the dispatcher's approval lookup then fails closed).
func (s *scheduleStore) get(id string) (schedule, bool) {
	list, _, _, _ := s.list()
	i := slices.IndexFunc(list, func(x schedule) bool { return x.ID == id })
	if i < 0 {
		return schedule{}, false
	}
	return list[i].clone(), true
}

// runTemplate is schedule id's template, its approval in Run: the
// dispatcher's runTemplateSource.
func (s *scheduleStore) runTemplate(id string) (runTemplate, bool) {
	sc, ok := s.get(id)
	if !ok {
		return runTemplate{}, false
	}
	return sc.template(), true
}

// change runs op on the file as it is now, under schedules.lock, drops the
// expired proposals and writes the result. On any failure nothing changes.
func (s *scheduleStore) change(op func(f *scheduleFile) error) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	unlock, err := lockStateFile(filepath.Join(s.dir, schedulesLock), schedulesLockWait)
	if errors.Is(err, errStateLockTimeout) {
		return errJobsBusy
	}
	if err != nil {
		return fmt.Errorf("lock %s: %w", schedulesFile, err)
	}
	defer unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	f, newer, err := s.readLocked()
	if err != nil {
		return err
	}
	if newer {
		return errSchedulesNewer
	}
	if err := op(&f); err != nil {
		return err
	}
	now := s.now()
	f.Proposals = slices.DeleteFunc(f.Proposals, func(p scheduleProposal) bool { return !now.Before(p.Expires) })
	f.V = 1
	if len(f.Triggers) > 0 || f.LegacyTriggersDropped {
		f.V = schedulesTriggersFormat
	}
	if slices.ContainsFunc(f.Triggers, func(t prTrigger) bool { return len(t.Reviewers) > 0 }) {
		f.V = schedulesReviewersFormat
	}
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if len(data) > maxScheduleFileRead {
		return errJobsFull
	}
	if err := writeStateFile("schedules", s.dir, "schedules", s.path(), data, false); err != nil {
		return fmt.Errorf("write %s: %w", schedulesFile, err)
	}
	return nil
}

// update runs op on schedule id, refusing a stale updated (when given),
// and stamps it.
func (s *scheduleStore) update(id, updated string, op func(*schedule) error) (schedule, error) {
	var out schedule
	err := s.change(func(f *scheduleFile) error {
		i := slices.IndexFunc(f.Schedules, func(x schedule) bool { return x.ID == id })
		if i < 0 {
			return errScheduleNotFound
		}
		sc := &f.Schedules[i]
		if updated != "" && updated != sc.Updated.Format(time.RFC3339Nano) {
			return errScheduleChanged
		}
		if err := op(sc); err != nil {
			return err
		}
		sc.Updated = s.stamp(sc.Updated)
		out = sc.clone()
		return nil
	})
	return out, err
}

func (s *scheduleStore) stamp(prev time.Time) time.Time {
	t := s.now().UTC().Round(0)
	if !t.After(prev) {
		t = prev.Add(time.Nanosecond)
	}
	return t
}

// scheduleInput is what a client or an agent gives for a schedule. Repo
// is never one of them: the server reads it from the workspace.
type scheduleInput struct {
	Title     string          `json:"title"`
	Cron      string          `json:"cron"`
	Timezone  string          `json:"timezone"`
	Workspace string          `json:"workspace"`
	Prompt    string          `json:"prompt"`
	Run       json.RawMessage `json:"run"`
	Keep      int             `json:"keep,omitempty"`
	Enabled   *bool           `json:"enabled,omitempty"`
	// offPrompt: the prompt as saved, for a change that leaves the schedule
	// off (promptOverRoom); never from a client.
	offPrompt string
}

// checkedSchedule is an input once checked: the fields a schedule keeps.
type checkedSchedule struct {
	title, cron, timezone, prompt string
	run                           *jobRun
	keep                          int
}

// checkScheduleInput checks in's fields, not its workspace.
func checkScheduleInput(in scheduleInput) (checkedSchedule, error) {
	var c checkedSchedule
	title, err := validJobTitle(in.Title)
	if err != nil {
		return c, invalidSchedule("the title is empty or too long")
	}
	if utf8.RuneCountInString(title) > maxScheduleTitle {
		return c, invalidSchedule(fmt.Sprintf("the title is longer than %d characters", maxScheduleTitle))
	}
	expr, err := parseCron(in.Cron)
	if err != nil {
		return c, invalidSchedule(err.Error())
	}
	if _, err := loadScheduleZone(in.Timezone); err != nil {
		return c, invalidSchedule(err.Error())
	}
	if _, ok := expr.next(time.Now(), time.UTC); !ok {
		return c, invalidSchedule("the cron expression is never due")
	}
	p := in.Prompt
	if strings.TrimSpace(p) == "" || cleanText(p) != p || shellEscape([]string{p}) {
		return c, errRunPrompt
	}
	if promptOverRoom(p, len(p), in.offPrompt) {
		return c, errPromptTooLong
	}
	run, _, err := parseRunInput(in.Run)
	if err != nil {
		return c, err
	}
	if run == nil {
		return c, invalidSchedule("a schedule needs a run: the agent it starts")
	}
	if run.Check {
		return c, errRunCheckTemplate
	}
	if run.AfterCheck {
		return c, errRunChainTemplate
	}
	if run.Worktree != nil && !validBranchName(run.Worktree.Branch+"-"+scheduleBranchTime) {
		return c, invalidSchedule("the branch is too long once a run's time is added")
	}
	keep := in.Keep
	switch {
	case keep == 0:
		keep = scheduleKeep
	case keep < 1 || keep > maxScheduleKeep:
		return c, invalidSchedule(fmt.Sprintf("keep is 1 to %d", maxScheduleKeep))
	}
	return checkedSchedule{title: title, cron: strings.Join(strings.Fields(in.Cron), " "), timezone: in.Timezone, prompt: p, run: run, keep: keep}, nil
}
