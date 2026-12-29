package main

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"time"
)

// The schedules' loop: every scheduleTick it compares the wall clock with
// each schedule's next due time after its last run. A run due no more than
// scheduleGrace ago adds a job to the ledger (createDerived, approvedFrom
// the schedule) for the dispatcher to start; one found later than that (the
// machine slept, the server was off) adds none and is recorded as missed,
// folded with any missed before it, for the user to run or skip in the PWA.
// A run waits, within the grace, for a workspace open on the schedule's
// repository and is missed as repo_closed when none opened; it never runs
// in another repository. A run due while a job of the schedule is still to
// do or under way is skipped (review does not count): the first skip in a
// row is pushed, the others only audited.

var (
	scheduleTick  = 30 * time.Second
	scheduleGrace = 2 * time.Minute
)

// scheduleCountMost bounds the missed runs counted at once.
const scheduleCountMost = 1000

// scheduleRunner is the loop's state in this process.
type scheduleRunner struct {
	// fire orders the starts of runs: the loop's and the missed route's.
	fire sync.Mutex
	mu   sync.Mutex
	// lastRound: when the last round ran (wall clock); firstRound: when the
	// first one did, the repositories of the workspaces not all known yet
	// for a while after it.
	lastRound, firstRound time.Time
	// notify tells the user of a missed or skipped run (a push, the alert
	// webhook): the kind and the schedule's id only.
	notify func(kind, id string)
}

// Kinds of a schedule's alert.
const (
	scheduleMissedKind  = "schedule_missed"
	scheduleSkippedKind = "schedule_skipped"
	// scheduleProposedKind names no schedule: an agent proposed one.
	scheduleProposedKind = "schedule_proposed"
)

func (r *scheduleRunner) alert(kind, id string) {
	if r != nil && r.notify != nil {
		r.notify(kind, id)
	}
}

// runSchedules runs a round now (a run recorded but not made finishes
// first) and every scheduleTick until ctx ends.
func (a *agentAPI) runSchedules(ctx context.Context) {
	t := time.NewTicker(scheduleTick)
	defer t.Stop()
	for {
		a.scheduleRound(ctx, time.Now().Round(0))
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// scheduleRound is one round at now.
func (a *agentAPI) scheduleRound(ctx context.Context, now time.Time) {
	if a.schedules == nil || a.jobs == nil {
		return
	}
	list, _, newer, err := a.schedules.list()
	if err != nil || newer {
		return
	}
	if _, readOnly := a.jobs.jobs(); readOnly {
		return
	}
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return
	}
	repos := a.groupRepos(snap, true)
	a.scheduleRun.mu.Lock()
	last := a.scheduleRun.lastRound
	if a.scheduleRun.firstRound.IsZero() {
		a.scheduleRun.firstRound = now
	}
	// A run recorded before a restart waits for its repository's
	// workspace only while the repositories may not be known yet.
	warming := now.Sub(a.scheduleRun.firstRound) < scheduleGrace
	a.scheduleRun.mu.Unlock()
	for _, sc := range list {
		if ctx.Err() != nil {
			return
		}
		if sc.PendingFire != nil {
			a.completeFire(sc.ID, *sc.PendingFire, repos, warming)
			continue
		}
		if sc.Enabled && sc.approved() {
			a.scheduleDue(sc, now, last, repos)
		}
	}
	a.scheduleRun.mu.Lock()
	a.scheduleRun.lastRound = now
	a.scheduleRun.mu.Unlock()
}

// scheduleBase is the time after which sc's next run is due.
func scheduleBase(sc schedule) time.Time {
	if sc.LastFire.After(sc.Since) {
		return sc.LastFire
	}
	return sc.Since
}

// dueRuns is the latest run of sc due at or before now, the one before it
// (zero when none), and how many are due since its last one (at most
// scheduleCountMost); none when no run is.
func dueRuns(sc schedule, now time.Time) (latest, prev time.Time, count int, ok bool) {
	expr, err := parseCron(sc.Cron)
	if err != nil {
		return
	}
	loc, err := loadScheduleZone(sc.Timezone)
	if err != nil {
		return
	}
	for t := scheduleBase(sc); ; {
		next, ok := expr.next(t, loc)
		if !ok || next.After(now) {
			break
		}
		prev, latest, t = latest, next, next
		if count++; count < scheduleCountMost {
			continue
		}
		// Not counted any more: go on from the shortest span before now
		// that holds two runs (the latest and the one before it), rather
		// than through every run up to now.
		for _, back := range []time.Duration{time.Hour, 24 * time.Hour, 32 * 24 * time.Hour, 367 * 24 * time.Hour} {
			from := now.Add(-back)
			if !from.After(t) {
				break
			}
			if n1, ok := expr.next(from, loc); ok && !n1.After(now) {
				if n2, ok := expr.next(n1, loc); ok && !n2.After(now) {
					t = from
					break
				}
			}
		}
		for {
			nx, ok := expr.next(t, loc)
			if !ok || nx.After(now) {
				break
			}
			prev, latest, t = latest, nx, nx
		}
		break
	}
	return latest, prev, count, !latest.IsZero()
}

// openRepoGroup is the open workspace of repo: its main checkout's, else the
// first linked worktree's; "" when none is open.
func openRepoGroup(repos []groupRepo, repo string) string {
	first := ""
	for _, r := range repos {
		if r.repo != repo || repo == "" {
			continue
		}
		if !r.linked {
			return r.id
		}
		if first == "" {
			first = r.id
		}
	}
	return first
}

// openRepoGroups are all the open workspaces of repo, when more than one is:
// a client that saved an entry from another of them than openRepoGroup's
// tells by it that the entry is on that same repository.
func openRepoGroups(repos []groupRepo, repo string) []string {
	var ids []string
	for _, r := range repos {
		if repo != "" && r.repo == repo {
			ids = append(ids, r.id)
		}
	}
	if len(ids) < 2 {
		return nil
	}
	return ids
}

// scheduleJobs are the jobs of the ledger schedule id made: by who made
// them, which nothing changes, not by their run, which job set --no-run
// takes away.
func scheduleJobs(list []job, id string) []job {
	var out []job
	by := scheduleSource + ":" + id
	for _, j := range list {
		if j.CreatedBy == by {
			out = append(out, j)
		}
	}
	return out
}

// neverStarts: j, a job of sc, waits with a prompt no job starts with
// (promptBar), so it does not hold up sc's runs. While sc's own prompt is one
// as well, it does, to say why: the next job could not start either.
func (sc schedule) neverStarts(j job) bool {
	return prRoundUnstarted(j) && promptBar(j) != nil && templateBar(sc.Prompt, len(sc.Prompt), "") == nil
}

// scheduleBusy: a job of sc is to do or under way, and holds up its next run.
func scheduleBusy(list []job, sc schedule) bool {
	return slices.ContainsFunc(scheduleJobs(list, sc.ID), func(j job) bool {
		return (j.State == "todo" || j.State == "active") && !sc.neverStarts(j)
	})
}

// scheduleHeld says why a run of sc cannot be made now, nil when it can: the
// jobs that never start are ended first (endBarredJobs). errScheduleOverlap:
// a job of it is to do or under way; errJobsBusy: only one that never starts
// is left, which the ledger could not end, so another try may do.
func (a *agentAPI) scheduleHeld(sc schedule) error {
	list, _ := a.jobs.jobs()
	if slices.ContainsFunc(scheduleJobs(list, sc.ID), sc.neverStarts) {
		a.endBarredJobs(sc.ID)
		list, _ = a.jobs.jobs()
	}
	switch {
	case scheduleBusy(list, sc):
		return errScheduleOverlap
	case slices.ContainsFunc(scheduleJobs(list, sc.ID), sc.neverStarts):
		return errJobsBusy
	}
	return nil
}

// unchanged: the schedule's runs are as sc read them (no run recorded
// meanwhile, its time not changed).
func (sc schedule) unchanged(cur schedule) bool {
	return cur.LastFire.Equal(sc.LastFire) && cur.Since.Equal(sc.Since) && cur.PendingFire == nil && cur.Cron == sc.Cron &&
		cur.Timezone == sc.Timezone
}

// scheduleDue handles sc's due run, if any, at now; last is when the round
// before ran.
func (a *agentAPI) scheduleDue(sc schedule, now, last time.Time, repos []groupRepo) {
	latest, prev, count, ok := dueRuns(sc, now)
	if !ok {
		return
	}
	group := openRunGroup(repos, sc.Repo, sc.Run)
	if now.Sub(latest) > scheduleGrace {
		reason := missedLate
		// A round ran while the run was due: the server was up and found
		// no workspace of the repository all along.
		if group == "" && !last.IsZero() && !last.Before(latest) {
			reason = missedRepoClosed
		}
		// The ledger could not be changed all along (scheduleHeld).
		if jobs, _ := a.jobs.jobs(); group != "" && !last.IsZero() && !last.Before(latest) &&
			slices.ContainsFunc(scheduleJobs(jobs, sc.ID), sc.neverStarts) {
			reason = missedFailed
		}
		a.missRuns(sc, latest, count, reason)
		return
	}
	if group == "" {
		// Within the grace: a workspace may still open, or its repository
		// not be known yet (the server just started).
		return
	}
	a.scheduleRun.fire.Lock()
	defer a.scheduleRun.fire.Unlock()
	// Read under fire: a job the missed route made just now counts.
	switch a.scheduleHeld(sc) {
	case errScheduleOverlap:
		a.skipRun(sc, latest, prev, count)
		return
	case errJobsBusy:
		// The next round tries again, within the grace.
		return
	}
	p := schedulePending{At: latest, Job: newTemplateID()}
	_, err := a.schedules.update(sc.ID, "", func(cur *schedule) error {
		if !sc.unchanged(*cur) || !cur.Enabled || !cur.approved() {
			return errNoChange
		}
		cur.PendingFire = &p
		if count > 1 {
			cur.Missed = foldMissed(cur.Missed, prev, count-1, missedLate)
		}
		return nil
	})
	if err != nil {
		if !errors.Is(err, errNoChange) {
			log.Printf("schedules: record a run of %s: %v", sc.ID, err)
		}
		return
	}
	a.earlierMissed(sc.ID, prev, count)
	a.completeFireLocked(sc.ID, p, repos, false)
}

// earlierMissed tells of the runs before the one due (count in all, the
// last of them at prev), missed while the server was off or asleep.
func (a *agentAPI) earlierMissed(id string, prev time.Time, count int) {
	if count < 2 {
		return
	}
	auditf("schedule_missed", "schedule", id, "at", prev.UTC().Format(time.RFC3339), "count", count-1, "reason", missedLate)
	a.scheduleRun.alert(scheduleMissedKind, id)
}

// missRuns records count runs of sc up to latest as missed (reason) and
// tells the user, without the prompt.
func (a *agentAPI) missRuns(sc schedule, latest time.Time, count int, reason string) {
	_, err := a.schedules.update(sc.ID, "", func(cur *schedule) error {
		if !sc.unchanged(*cur) || !cur.Enabled || !cur.approved() {
			return errNoChange
		}
		cur.LastFire = latest
		cur.Missed = foldMissed(cur.Missed, latest, count, reason)
		return nil
	})
	if err != nil {
		if !errors.Is(err, errNoChange) {
			log.Printf("schedules: record a missed run of %s: %v", sc.ID, err)
		}
		return
	}
	auditf("schedule_missed", "schedule", sc.ID, "at", latest.UTC().Format(time.RFC3339), "count", count, "reason", reason)
	a.scheduleRun.alert(scheduleMissedKind, sc.ID)
}

func foldMissed(m *scheduleMissed, at time.Time, count int, reason string) *scheduleMissed {
	if m == nil {
		return &scheduleMissed{At: at, Count: count, Reason: reason}
	}
	n := min(m.Count+count, scheduleCountMost)
	if at.After(m.At) {
		return &scheduleMissed{At: at, Count: n, Reason: reason}
	}
	return &scheduleMissed{At: m.At, Count: n, Reason: m.Reason}
}

// skipRun records sc's run at latest as skipped: one before it is still to
// do or under way. The runs before it (count in all, the last at prev)
// were missed.
func (a *agentAPI) skipRun(sc schedule, latest, prev time.Time, count int) {
	first := false
	_, err := a.schedules.update(sc.ID, "", func(cur *schedule) error {
		if !sc.unchanged(*cur) || !cur.Enabled || !cur.approved() {
			return errNoChange
		}
		cur.LastFire = latest
		first = cur.Skipped == 0
		cur.Skipped++
		if count > 1 {
			cur.Missed = foldMissed(cur.Missed, prev, count-1, missedLate)
		}
		return nil
	})
	if err != nil {
		if !errors.Is(err, errNoChange) {
			log.Printf("schedules: record a skipped run of %s: %v", sc.ID, err)
		}
		return
	}
	a.earlierMissed(sc.ID, prev, count)
	auditf("schedule_skipped", "schedule", sc.ID, "at", latest.UTC().Format(time.RFC3339), "reason", "overlap")
	if first {
		a.scheduleRun.alert(scheduleSkippedKind, sc.ID)
	}
}

// completeFire makes the job of run p of schedule id and records it as the
// schedule's last run. With no workspace open on its repository, the run
// waits while wait (the repositories may not be known yet), else it is
// missed.
func (a *agentAPI) completeFire(id string, p schedulePending, repos []groupRepo, wait bool) (job, error) {
	a.scheduleRun.fire.Lock()
	defer a.scheduleRun.fire.Unlock()
	return a.completeFireLocked(id, p, repos, wait)
}

func (a *agentAPI) completeFireLocked(id string, p schedulePending, repos []groupRepo, wait bool) (job, error) {
	sc, ok := a.schedules.get(id)
	if !ok || sc.PendingFire == nil || sc.PendingFire.Job != p.Job {
		return job{}, errScheduleChanged
	}
	loc, err := loadScheduleZone(sc.Timezone)
	if err != nil {
		loc = time.UTC
	}
	at := p.At.In(loc)
	t := sc.template()
	// Never a workspace id recorded before: tmux may have given it to
	// another repository's workspace since.
	t.Workspace = openRunGroup(repos, sc.Repo, sc.Run)
	var (
		j      job
		made   bool
		failed error
		reason = missedFailed
	)
	// A job made before a restart, its run not recorded yet, is that run's
	// whether its repository is open or not.
	existing, had := a.jobs.job(p.Job)
	had = had && existing.CreatedBy == scheduleSource+":"+sc.ID
	switch {
	case had:
		j = existing
	case t.Workspace == "" && wait:
		return job{}, errScheduleRepoClosed
	case t.Workspace == "":
		failed, reason = errScheduleRepoClosed, missedRepoClosed
	default:
		j, made, err = a.jobs.createDerived(t, scheduleSource, sc.ID, runParams{At: at, Suffix: at.Format(scheduleBranchTime)}, p.Job)
		if errors.Is(err, errJobsBusy) {
			// The ledger is busy: the next round makes it.
			return job{}, err
		}
		if err != nil {
			failed = err
			log.Printf("schedules: make the job of %s: %v", id, err)
		}
	}
	_, uerr := a.schedules.update(id, "", func(cur *schedule) error {
		if cur.PendingFire == nil || cur.PendingFire.Job != p.Job {
			return errNoChange
		}
		cur.PendingFire = nil
		if p.At.After(cur.LastFire) {
			cur.LastFire = p.At
		}
		switch {
		case failed == nil:
			cur.Skipped = 0
			if p.Missed {
				cur.Missed = nil
			}
		case p.Missed:
			// The user's Run now: its missed runs stay as they were.
		default:
			cur.Missed = foldMissed(cur.Missed, p.At, 1, reason)
		}
		return nil
	})
	if uerr != nil && !errors.Is(uerr, errNoChange) {
		log.Printf("schedules: record the run of %s: %v", id, uerr)
	}
	if failed != nil {
		var ce *codedError
		code := "error"
		if errors.As(failed, &ce) {
			code = ce.code
		}
		if !p.Missed {
			auditf("schedule_missed", "schedule", id, "at", p.At.UTC().Format(time.RFC3339), "count", 1, "reason", reason, "code", code)
			a.scheduleRun.alert(scheduleMissedKind, id)
		}
		return job{}, failed
	}
	auditf("schedule_fired", "schedule", id, "job", j.ID, "at", p.At.UTC().Format(time.RFC3339), "made", made)
	a.dispatch.wake()
	return j, nil
}
