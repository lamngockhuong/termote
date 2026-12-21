package main

import (
	"context"
	"errors"
	"log"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The pull request triggers' loop: every prTriggerTick it reads, for each
// trigger enabled and approved whose turn came (prPollInterval), the open
// pull requests of its repository through ghRunner (one call, the
// budget shared with the jobs' pull requests). It decides under the
// schedules' lock, then adds the jobs to the ledger after it (the lock
// order of schedule_store.go):
//
//   - a pull request opened after the trigger was made, by an author it
//     takes (GitHub's numeric id), not a draft unless it takes drafts, gets
//     a review job (round 1);
//   - one whose head moved since its last round gets another round once
//     the head has not moved for quietMinutes, the round before is over
//     (its job in review or finished, or its agent at rest or gone) and
//     fewer than maxRounds ran; each round is a new job, in a new worktree
//     at the new head;
//   - one no longer open is forgotten: missing from a list cut at
//     prListMax, only when it is newer than the oldest listed (numbers
//     grow with creation, so it would be there if open), and the oldest
//     beyond prTrackedMost (prForgetClosed).
//
// A round's job id is recorded first, the job made after, then the round
// marked made: a server that stops between them makes that same job at
// its next round (createDerived finds it). A job waits for a workspace
// open on the trigger's repository, never another's. Each job made is
// audited (pr_trigger_job); the dispatcher starts it like any approved
// job (job_dispatch.go), and never one whose author the trigger no longer
// takes.

var (
	prTriggerTick = 30 * time.Second
	prPollEvery   = 2 * time.Minute
)

const (
	// prPollShare: every trigger's reads in an hour together stay within
	// this many calls, half of ghHourBudget.
	prPollShare = ghHourBudget / 2
	// prNewMost new pull requests get a job per read, the rest at the next.
	prNewMost = 5
)

// prTriggerRunner is the loop's state in this process.
type prTriggerRunner struct {
	mu     sync.Mutex
	polled map[string]time.Time
	wakeCh chan struct{}
}

func newPRTriggerRunner() *prTriggerRunner {
	return &prTriggerRunner{polled: map[string]time.Time{}, wakeCh: make(chan struct{}, 1)}
}

// wake has the loop read trigger id at its next round (all when "").
func (r *prTriggerRunner) wake(id string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	if id == "" {
		clear(r.polled)
	} else {
		delete(r.polled, id)
	}
	r.mu.Unlock()
	select {
	case r.wakeCh <- struct{}{}:
	default:
	}
}

// due: trigger id's turn came at now; it is taken then.
func (r *prTriggerRunner) due(id string, now time.Time, every time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if last, ok := r.polled[id]; ok && now.Sub(last) < every {
		return false
	}
	r.polled[id] = now
	return true
}

// prPollInterval is how often each of n triggers reads its pull requests.
func prPollInterval(n int) time.Duration {
	return max(prPollEvery, time.Duration(n)*time.Hour/prPollShare)
}

func (a *agentAPI) runPRTriggers(ctx context.Context) {
	t := time.NewTicker(prTriggerTick)
	defer t.Stop()
	for {
		a.prTriggerRound(ctx, time.Now().Round(0))
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-a.prTriggers.wakeCh:
		}
	}
}

// prTriggerRound is one round at now.
func (a *agentAPI) prTriggerRound(ctx context.Context, now time.Time) {
	if a.schedules == nil || a.jobs == nil || !a.ci.available() {
		return
	}
	list, newer, err := a.schedules.triggers()
	if err != nil || newer || len(list) == 0 {
		return
	}
	a.endStalePRRounds(list)
	n := 0
	for _, t := range list {
		if t.Enabled {
			n++
		}
	}
	every := prPollInterval(n)
	// The triggers whose turn came, and those with a round recorded and
	// not made yet: the panes are read only when there is one.
	var due, waiting []string
	for _, t := range list {
		if !t.Enabled || !t.approved() {
			continue
		}
		if a.prTriggers.due(t.ID, now, every) {
			due = append(due, t.ID)
		}
		if slices.ContainsFunc(slices.Collect(maps.Values(t.PRs)), func(st *prTriggerPR) bool { return !st.Made }) {
			waiting = append(waiting, t.ID)
		}
	}
	if len(due) == 0 && len(waiting) == 0 {
		return
	}
	jobs, readOnly := a.jobs.jobs()
	if readOnly {
		return
	}
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return
	}
	repos := a.groupRepos(snap, true)
	for _, t := range list {
		if ctx.Err() != nil {
			return
		}
		if slices.Contains(due, t.ID) {
			a.pollPRTrigger(ctx, t, now, a.prRoundsOver(snap, jobs, t.ID))
		} else if !slices.Contains(waiting, t.ID) {
			continue
		}
		// The rounds recorded and not made yet, this read's among them.
		if cur, ok := a.schedules.trigger(t.ID); ok && cur.Enabled && cur.approved() {
			a.makePRJobs(cur, repos)
		}
	}
}

// endStalePRRounds ends the review jobs of list's triggers that wait to
// start and are no longer approved: the trigger changed (its next poll
// makes the round again), the pull request closed, its author was taken
// off, or the trigger was turned off. A trigger removed keeps its jobs in
// the ledger, unapproved.
func (a *agentAPI) endStalePRRounds(list []prTrigger) {
	jobs, readOnly := a.jobs.jobs()
	if readOnly {
		return
	}
	for _, j := range jobs {
		id, ok := strings.CutPrefix(j.CreatedBy, prTriggerSource+":")
		if !ok || !prRoundUnstarted(j) || !slices.ContainsFunc(list, func(t prTrigger) bool { return t.ID == id }) ||
			derivedApproved(a.runSources, j) {
			continue
		}
		a.abandonPRRound(j, "the trigger changed, or the pull request closed, before its review started", prStaleCode)
	}
}

// prRoundsOver tells, for each job of trigger id in the ledger, whether
// its round is over: the job in review or finished, or its agent at rest
// (idle, nothing left in the background) or gone. A job not in the ledger (removed) is over too.
func (a *agentAPI) prRoundsOver(snap Snapshot, jobs []job, id string) func(string) bool {
	by := prTriggerSource + ":" + id
	over := map[string]bool{}
	for _, j := range jobs {
		if j.CreatedBy != by {
			continue
		}
		switch {
		case j.State == "review" || jobFinished(j.State):
			over[j.ID] = true
		case j.State == "active":
			over[j.ID] = !j.leasing() && prAgentAtRest(a.jobLiveIn(snap, j))
		default:
			over[j.ID] = false
		}
	}
	return func(jobID string) bool {
		o, ok := over[jobID]
		return !ok || o
	}
}

// prAgentAtRest: a round's agent is gone, or idle with nothing left in the
// background (Claude Code's shell still running once its turn ended starts
// its next turn).
func prAgentAtRest(live jobLive) bool {
	return live.Status == "gone" || live.Status == "idle" && live.Background == ""
}

// pollPRTrigger reads t's pull requests and records what they decide.
func (a *agentAPI) pollPRTrigger(ctx context.Context, t prTrigger, now time.Time, over func(string) bool) {
	gr, err := a.ci.issueRepo(ctx, t.Repo)
	var prs []ghRepoPR
	if err == nil {
		prs, err = a.ci.gh.listRepoPRs(ctx, gr)
	}
	if err != nil && ciErrorCode(err) == "" {
		// Skipped by the budget, or cut short: no failure of the trigger's.
		return
	}
	_, uerr := a.schedules.updateTrigger(t.ID, "", false, func(cur *prTrigger) error {
		if !cur.Enabled || !cur.approved() || cur.Repo != t.Repo {
			// Turned off, or changed to another checkout since the read
			return errNoChange
		}
		cur.LastPoll = now
		if err != nil {
			cur.Error = ciErrorCode(err)
			return nil
		}
		if cur.GHRepo != "" && cur.GHRepo != gr.String() {
			// The checkout's GitHub repository changed: its pull
			// requests are others, all new to the trigger from now.
			cur.PRs, cur.Since = nil, now
		}
		cur.Error, cur.GHRepo = "", gr.String()
		decidePRRounds(cur, prs, over, now)
		return nil
	})
	if uerr != nil && !errors.Is(uerr, errNoChange) {
		log.Printf("pr triggers: record a read of %s: %v", t.ID, uerr)
	}
}

// prTrackedMost pull requests at most are kept per trigger.
const prTrackedMost = 2 * prListMax

// prForgetClosed drops from tracked the pull requests prs, the open ones
// read now (the newest prListMax), shows closed. A full list leaves out
// open ones older than its oldest: only one newer than that is known
// closed; the rest is kept, its oldest dropped beyond prTrackedMost.
func prForgetClosed(tracked map[int]*prTriggerPR, prs []ghRepoPR) {
	listed := make(map[int]bool, len(prs))
	oldest := 0
	for _, p := range prs {
		listed[p.Number] = true
		if p.Number >= 1 && (oldest == 0 || p.Number < oldest) {
			oldest = p.Number
		}
	}
	full := len(prs) >= prListMax
	var beyond []int
	for n := range tracked {
		switch {
		case listed[n]:
		case !full || oldest > 0 && n > oldest:
			delete(tracked, n)
		default:
			beyond = append(beyond, n)
		}
	}
	if extra := len(tracked) - prTrackedMost; extra > 0 {
		slices.Sort(beyond)
		for _, n := range beyond[:min(extra, len(beyond))] {
			delete(tracked, n)
		}
	}
}

// decidePRRounds updates t's pull requests from prs, the open ones read
// now, recording the rounds due (not made yet).
func decidePRRounds(t *prTrigger, prs []ghRepoPR, over func(string) bool, now time.Time) {
	host := ghHostOf(t.GHRepo)
	if t.PRs == nil {
		t.PRs = map[int]*prTriggerPR{}
	}
	prForgetClosed(t.PRs, prs)
	quiet := time.Duration(t.QuietMinutes) * time.Minute
	added := 0
	for _, pr := range prs {
		if pr.Number < 1 || !ghHeadRe.MatchString(pr.HeadSHA) {
			continue
		}
		takes := t.takes(host, pr.UserID) && (t.Drafts || !pr.Draft)
		st := t.PRs[pr.Number]
		if st == nil {
			if !takes || pr.Created.Before(t.Since) || added >= prNewMost {
				continue
			}
			added++
			t.PRs[pr.Number] = &prTriggerPR{Job: newTemplateID(), Head: pr.HeadSHA, Round: 1, Author: pr.UserID, At: now,
				SeenHead: pr.HeadSHA, SeenAt: now, Draft: pr.Draft}
			continue
		}
		st.Draft = pr.Draft
		if st.SeenHead != pr.HeadSHA {
			st.SeenHead, st.SeenAt = pr.HeadSHA, now
		}
		if st.Made && st.Redo {
			// The same round again, at the head now once it is quiet
			if takes && now.Sub(st.SeenAt) >= quiet {
				st.Job, st.Head, st.Author, st.At, st.Made, st.Redo = newTemplateID(), pr.HeadSHA, pr.UserID, now, false, false
			}
			continue
		}
		if !st.Made || !t.Rereview || !takes || pr.HeadSHA == st.Head || st.Round >= t.MaxRounds ||
			now.Sub(st.SeenAt) < quiet || !over(st.Job) {
			continue
		}
		*st = prTriggerPR{Job: newTemplateID(), Head: pr.HeadSHA, PrevHead: st.Head, Round: st.Round + 1, Author: pr.UserID,
			At: now, SeenHead: pr.HeadSHA, SeenAt: st.SeenAt, Draft: pr.Draft}
	}
}

// prRunParams are the parameters of pull request n's latest round of t.
func prRunParams(t prTrigger, n int, st prTriggerPR) runParams {
	return runParams{At: st.At, GHRepo: t.GHRepo, PR: n, Head: st.Head, Author: st.Author, Round: st.Round, PrevHead: st.PrevHead,
		Job: st.Job}
}

// makePRJobs adds to the ledger the job of each round of t recorded and
// not made yet, in a workspace open on t's repository (none open: they
// wait), and marks it made.
func (a *agentAPI) makePRJobs(t prTrigger, repos []groupRepo) {
	ws := openRepoGroup(repos, t.Repo)
	if ws == "" || t.GHRepo == "" {
		return
	}
	nums := make([]int, 0, len(t.PRs))
	for n, st := range t.PRs {
		if !st.Made {
			nums = append(nums, n)
		}
	}
	slices.Sort(nums)
	made := false
	for _, n := range nums {
		st := *t.PRs[n]
		tpl := t.template()
		tpl.Workspace = ws
		j, isNew, err := a.jobs.createDerived(tpl, prTriggerSource, t.ID, prRunParams(t, n, st), st.Job)
		if err != nil {
			if !errors.Is(err, errJobsBusy) {
				log.Printf("pr triggers: make the job of #%d of %s: %v", n, t.ID, err)
			}
			return
		}
		// The round is made only once its job follows the pull request: a
		// pin not saved is tried again at the next pass, on the same job
		// (its id is the round's).
		if j.CI == nil || !slices.Contains(j.CI.Pins, n) {
			if _, _, err := a.jobs.setJobCI(j.ID, func(j *job) bool { return applyPRPins(a.jobs, j, []int{n}, nil) == nil }); err != nil {
				log.Printf("pr triggers: pin #%d to the job of %s: %v", n, t.ID, err)
				return
			}
		}
		_, err = a.schedules.updateTrigger(t.ID, "", false, func(cur *prTrigger) error {
			e := cur.PRs[n]
			if e == nil || e.Job != st.Job || e.Made {
				return errNoChange
			}
			e.Made = true
			return nil
		})
		if err != nil && !errors.Is(err, errNoChange) {
			log.Printf("pr triggers: record the job of #%d of %s: %v", n, t.ID, err)
			return
		}
		auditf("pr_trigger_job", "trigger", t.ID, "job", j.ID, "pr", strconv.Itoa(n), "head", st.Head[:12],
			"round", st.Round, "made", isNew)
		made = true
	}
	if made {
		a.dispatch.wake()
	}
}
