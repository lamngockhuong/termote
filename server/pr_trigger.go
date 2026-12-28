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
// pull requests of its repository through ghRunner (one call, the budget
// shared with the jobs' pull requests). It decides under the schedules'
// lock, then adds the jobs to the ledger after it (the lock order of
// schedule_store.go). Only a pull request into the trigger's base, by an
// author it takes (GitHub's numeric id), not a draft unless it takes drafts,
// asked of one of its reviewers when it names some (at its first round or
// since: GitHub forgets one whose review is in), whose values the prompt's
// variables take (prRunValuesOK), is an event:
//
//   - one opened after the trigger was made makes round 1 (event opened);
//   - one whose head moved since its last round makes another round (event
//     head) once the head has not moved for quietMinutes, the round before
//     is over (its job in review or finished, or its agent at rest or gone)
//     and fewer than maxRounds ran; each round is a new job;
//   - one no longer open is forgotten: missing from a list cut at
//     prListMax, only when it is newer than the oldest listed (numbers
//     grow with creation, so it would be there if open), and the oldest
//     beyond prTrackedMost (prForgetClosed).
//
// Anything else records no round; it is logged once (prSkipped), and read
// again at the next poll (a new head with values that check makes the
// round then). A round's job id is recorded first, the job made after, then
// the round marked made: a server that stops between them makes that same
// job at its next round (createDerived finds it). A job waits for a
// workspace open on the trigger's repository, never another's. Each job
// made is audited (pr_trigger_job); the dispatcher starts it like any
// approved job (job_dispatch.go), and never one whose author the trigger no
// longer takes. A job waiting to start that is no longer approved (the
// trigger changed or turned off, the pull request closed) is ended
// (abandoned): its round is over, and the next head makes the next one.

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
	// legacyDone: the jobs of the review kind were ended once.
	legacyDone bool
	// skipped: what was logged already, so each skip is logged once.
	skipped map[string]bool
}

func newPRTriggerRunner() *prTriggerRunner {
	return &prTriggerRunner{polled: map[string]time.Time{}, wakeCh: make(chan struct{}, 1), skipped: map[string]bool{}}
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

// prSkippedMost skips at most are remembered; past them the log starts over.
const prSkippedMost = 1000

// prSkipped logs once that trigger id records no round for pull request n
// (why names the reason, key what tells one skip from the next).
func (r *prTriggerRunner) prSkipped(id string, n int, why, key string) {
	if r == nil {
		return
	}
	k := id + "\x00" + strconv.Itoa(n) + "\x00" + why + "\x00" + key
	r.mu.Lock()
	seen := r.skipped[k]
	if !seen {
		if len(r.skipped) >= prSkippedMost {
			clear(r.skipped)
		}
		r.skipped[k] = true
	}
	r.mu.Unlock()
	if !seen {
		log.Printf("pr triggers: %s: no job for #%d: %s", id, n, why)
	}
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
	if a.schedules == nil || a.jobs == nil {
		return
	}
	a.endLegacyPRJobs()
	if !a.ci.available() {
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

// endStalePRRounds ends the jobs of list's triggers that wait to start and
// are no longer approved: the trigger changed or was turned off, the pull
// request closed or left the base, or its author was taken off. Their round
// is over; the next head makes the next one. One held by its pull request
// turned back to a draft waits instead (prRoundHeld). A trigger removed
// keeps its jobs in the ledger, unapproved.
func (a *agentAPI) endStalePRRounds(list []prTrigger) {
	jobs, readOnly := a.jobs.jobs()
	if readOnly {
		return
	}
	for _, j := range jobs {
		id, ok := strings.CutPrefix(j.CreatedBy, prTriggerSource+":")
		if !ok || !prRoundUnstarted(j) || !slices.ContainsFunc(list, func(t prTrigger) bool { return t.ID == id }) ||
			derivedApproved(a.runSources, j) || a.prRoundHeld(id, j) {
			continue
		}
		a.endUnstartedJob(j.ID, "the trigger changed, or the pull request closed, before the job started", prStaleCode, nil)
	}
}

// prRoundHeld: job j waits on a pull request turned back to a draft, which
// its trigger leaves out, and would be approved were the pull request
// ready (the trigger on and unchanged, the base, the author): kept, it is
// approved again and starts once the pull request is ready. So does one whose
// trigger was given other reviewers, until its pull requests are read again:
// the read tells whether one of those is asked. The trigger is read as it is
// now: the user may have saved it since the round began.
func (a *agentAPI) prRoundHeld(id string, j job) bool {
	t, ok := a.schedules.trigger(id)
	if !ok || j.Run == nil || j.Run.ApprovedFrom == nil {
		return false
	}
	st := t.PRs[j.Run.ApprovedFrom.Params.PR]
	if st == nil || st.Job != j.ID {
		return false
	}
	src, ok := a.runSources[prTriggerSource].(prTriggerTemplates)
	if !ok {
		return false
	}
	held := maps.Clone(a.runSources)
	held[prTriggerSource] = prTriggerTemplates{s: src.s, draftOK: true, reviewersOK: t.unreadReviewers()}
	return derivedApproved(held, j)
}

// endLegacyPRJobs ends, once, the jobs the review kind of trigger made that
// never started: this Termote no longer starts them (their run checked the
// pull request out). Those that started stay as they are.
func (a *agentAPI) endLegacyPRJobs() {
	if a.prTriggers == nil || a.prTriggers.legacyDone {
		return
	}
	jobs, readOnly := a.jobs.jobs()
	if readOnly {
		return
	}
	done := true
	for _, j := range jobs {
		if j.Run == nil || len(j.Run.LegacyPR) == 0 || !prRoundUnstarted(j) {
			continue
		}
		if !a.endUnstartedJob(j.ID, "made by a pull request trigger of the review kind, which this Termote no longer has: create the trigger again", prLegacyCode, nil) {
			done = false
		}
	}
	if !a.retireLegacyReviewAsks(jobs) {
		done = false
	}
	a.prTriggers.legacyDone = done
}

// legacyReviewFile is the draft a review job of the older kind wrote; the
// server posted it once the user approved its review ask.
const legacyReviewFile = "TERMOTE_REVIEW.md"

// retireLegacyReviewAsks closes, as dismissed by Termote, every open review
// ask of a job of the review kind whose approval posted its draft: this
// Termote no longer posts, so approving it would post nothing. The file
// stays in the worktree, for the user to post. False when one could not be
// written.
func (a *agentAPI) retireLegacyReviewAsks(jobs []job) bool {
	asks, readOnly := a.jobs.asksList()
	if readOnly {
		return false
	}
	ok := true
	for _, q := range asks {
		i := slices.IndexFunc(jobs, func(j job) bool { return j.ID == q.Job })
		if q.State != askOpen || q.Kind != askReview || q.Machine != "" || !slices.Contains(q.Files, legacyReviewFile) || i < 0 ||
			jobs[i].Run == nil || jobs[i].Run.LegacyPostReview != "draft" {
			continue
		}
		if _, err := a.jobs.retireAsk(q.ID); err != nil {
			if !errors.Is(err, errNoChange) {
				log.Printf("pr triggers: retire ask %s: %v", q.ID, err)
				ok = false
			}
			continue
		}
		auditf("ask_dismissed", "ask", q.ID, "by", "termote", "via", "server")
		_, err := a.jobs.update(q.Job, "", func(j *job) error {
			a.jobs.addEvent(j, "run", "review "+q.ID+" closed: this Termote no longer posts reviews, so its approval would post nothing; "+
				legacyReviewFile+" is left in the worktree")
			return nil
		})
		if err != nil && !errors.Is(err, errJobNotFound) {
			log.Printf("pr triggers: record ask %s closed on its job: %v", q.ID, err)
		}
	}
	return ok
}

// The codes a job ended before it started is audited with.
const (
	prStaleCode  = "pr_stale"
	prLegacyCode = "pr_legacy"
)

// endUnstartedJob marks job id abandoned, with why as its event, when it
// still has not started and is still what only (nil: any) says, read under the
// ledger's lock; false when the ledger could not be written.
func (a *agentAPI) endUnstartedJob(id, why, code string, only func(job) bool) bool {
	_, err := a.jobs.update(id, "", func(j *job) error {
		if !prRoundUnstarted(*j) || only != nil && !only(*j) {
			return errNoChange
		}
		j.State = "abandoned"
		a.jobs.addEvent(j, "run", why)
		return nil
	})
	if err != nil {
		if errors.Is(err, errNoChange) || errors.Is(err, errJobNotFound) {
			return true
		}
		log.Printf("jobs: end the job %s: %v", id, err)
		return false
	}
	auditf("job_dispatch_failed", "job", id, "code", code, "final", true)
	return true
}

// prRoundUnstarted: job j has not started and is not starting.
func prRoundUnstarted(j job) bool {
	return j.State == "todo" && j.Agent == nil && !j.leasing() && j.Worktree == nil
}

// prRoundState is where a round's job is.
type prRoundState int

const (
	// prRoundOver: the job in review or finished, or its agent at rest
	// (idle, nothing left in the background) or gone; a job not in the
	// ledger (removed) too.
	prRoundOver prRoundState = iota
	// prRoundWaiting: the job waits to start (prRoundUnstarted).
	prRoundWaiting
	// prRoundRunning: anything else, its agent working.
	prRoundRunning
)

// prRoundsOver tells, for each job of trigger id in the ledger, where its
// round is (prRoundState).
func (a *agentAPI) prRoundsOver(snap Snapshot, jobs []job, id string) func(string) prRoundState {
	by := prTriggerSource + ":" + id
	state := map[string]prRoundState{}
	for _, j := range jobs {
		if j.CreatedBy != by {
			continue
		}
		switch {
		case j.State == "review" || jobFinished(j.State):
			state[j.ID] = prRoundOver
		case prRoundUnstarted(j):
			state[j.ID] = prRoundWaiting
		case j.State == "active" && !j.leasing() && prAgentAtRest(a.jobLiveIn(snap, j)):
			state[j.ID] = prRoundOver
		default:
			state[j.ID] = prRoundRunning
		}
	}
	return func(jobID string) prRoundState {
		if s, ok := state[jobID]; ok {
			return s
		}
		return prRoundOver
	}
}

// prAgentAtRest: a round's agent is gone, or idle with nothing left in the
// background (Claude Code's shell still running once its turn ended starts
// its next turn).
func prAgentAtRest(live jobLive) bool {
	return live.Status == "gone" || live.Status == "idle" && live.Background == ""
}

// pollPRTrigger reads t's pull requests and records what they decide.
func (a *agentAPI) pollPRTrigger(ctx context.Context, t prTrigger, now time.Time, round func(string) prRoundState) {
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
		// Another trigger may hold the id by now: removed, and made again
		// from a form left open.
		if !cur.Enabled || !cur.approved() || cur.Repo != t.Repo || !cur.Created.Equal(t.Created) {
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
		decidePRRounds(cur, prs, round, now, a.prTriggers.prSkipped)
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
// now, recording the rounds due (not made yet). skipped hears of each pull
// request that would make a round but does not: another base, or values the
// variables do not take.
func decidePRRounds(t *prTrigger, prs []ghRepoPR, round func(string) prRoundState, now time.Time,
	skipped func(id string, n int, why, key string)) {
	host := ghHostOf(t.GHRepo)
	if t.PRs == nil {
		t.PRs = map[int]*prTriggerPR{}
	}
	prForgetClosed(t.PRs, prs)
	quiet := time.Duration(t.QuietMinutes) * time.Minute
	added := 0
	for _, pr := range prs {
		if pr.Number < 1 {
			continue
		}
		st := t.PRs[pr.Number]
		reviewers := everAsked(nil, pr.ReviewerIDs)
		if st != nil {
			// Once asked is enough: a reviewer whose review is in is no
			// longer on GitHub's list.
			st.Reviewers = everAsked(st.Reviewers, pr.ReviewerIDs)
			reviewers = st.Reviewers
		}
		asked := t.asksReview(host, reviewers)
		takes := t.takesPR(host, pr) && asked
		if st != nil {
			switch {
			case st.Stale:
			case !st.Made && pr.HeadSHA != st.Head:
				// Its job not made yet (no workspace open, or its record
				// not saved) and the head moved: never made at the old
				// head; the new one makes this round once quiet.
				st.Stale = true
			case st.Draft && !pr.Draft && !t.Drafts && pr.HeadSHA != st.Head && round(st.Job) == prRoundWaiting:
				// Ready again at another head than its waiting job's: that
				// job no longer starts (runParamsOK), and once it has
				// ended the head makes the next round.
				st.Stale = true
			case !asked && (!st.Made || round(st.Job) == prRoundWaiting):
				// The trigger was given other reviewers, none asked yet: its
				// job never starts, and once one is asked a new one is made.
				st.Stale = true
			}
			st.Draft, st.SeenBase = pr.Draft, pr.Base
			if st.SeenHead != pr.HeadSHA {
				st.SeenHead, st.SeenAt = pr.HeadSHA, now
			}
		}
		var next prTriggerPR
		switch {
		case !takes:
			continue
		case st == nil:
			if pr.Created.Before(t.Since) || added >= prNewMost {
				continue
			}
			next = prTriggerPR{Event: prEventOpened, Round: 1, SeenHead: pr.HeadSHA, SeenAt: now}
		case st.Stale:
			// Its round never ran: the next one is made whatever rereview
			// and maxRounds say, once that job ended and the head is quiet;
			// one whose job was never made is this round again.
			if now.Sub(st.SeenAt) < quiet || round(st.Job) != prRoundOver {
				continue
			}
			if !st.Made {
				next = prTriggerPR{Event: st.Event, Round: st.Round, SeenHead: pr.HeadSHA, SeenAt: st.SeenAt}
				break
			}
			if st.Round >= prRoundsMost {
				continue
			}
			next = prTriggerPR{Event: prEventHead, Round: st.Round + 1, SeenHead: pr.HeadSHA, SeenAt: st.SeenAt}
		case !st.Made || !t.Rereview || pr.HeadSHA == st.Head || st.Round >= t.MaxRounds || now.Sub(st.SeenAt) < quiet ||
			round(st.Job) != prRoundOver:
			continue
		default:
			next = prTriggerPR{Event: prEventHead, Round: st.Round + 1, SeenHead: pr.HeadSHA, SeenAt: st.SeenAt}
		}
		next.Head, next.Base, next.Author, next.Login, next.At, next.Draft = pr.HeadSHA, pr.Base, pr.UserID, pr.Login, now, pr.Draft
		next.SeenBase, next.Reviewers = pr.Base, reviewers
		next.Job = newTemplateID()
		switch {
		case pr.Base != t.Base:
			// Only the base's own events: a branch the template did not
			// name never makes a job.
			skipped(t.ID, pr.Number, "it goes into another base", pr.Base)
			continue
		case !prRunValuesOK(prRunParams(*t, pr.Number, next)):
			skipped(t.ID, pr.Number, "a value the prompt's variables do not take", pr.HeadSHA)
			continue
		}
		if st == nil {
			added++
		}
		t.PRs[pr.Number] = &next
	}
}

// prAskedMost reviewers of one pull request at most are kept.
const prAskedMost = 200

// everAsked is asked, the people asked to review a pull request so far, and
// those of now not in it.
func everAsked(asked, now []int64) []int64 {
	for _, id := range now {
		if id > 0 && len(asked) < prAskedMost && !slices.Contains(asked, id) {
			asked = append(asked, id)
		}
	}
	return asked
}

// prRunParams are the parameters of pull request n's latest round of t.
func prRunParams(t prTrigger, n int, st prTriggerPR) runParams {
	return runParams{At: st.At, Event: st.Event, GHRepo: t.GHRepo, PR: n, Head: st.Head, Base: st.Base, Author: st.Author,
		Login: st.Login, Round: st.Round, Job: st.Job}
}

// makePRJobs adds to the ledger the job of each round of t recorded and
// not made yet, in a workspace open on t's repository, its main checkout for
// a run without a worktree (none open: they wait), and marks it made.
func (a *agentAPI) makePRJobs(t prTrigger, repos []groupRepo) {
	ws := openRunGroup(repos, t.Repo, t.Run)
	if ws == "" || t.GHRepo == "" {
		return
	}
	nums := make([]int, 0, len(t.PRs))
	for n, st := range t.PRs {
		if !st.Made && !st.Stale {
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
		auditf("pr_trigger_job", "trigger", t.ID, "job", j.ID, "pr", strconv.Itoa(n), "event", st.Event, "head", st.Head[:12],
			"round", st.Round, "made", isNew)
		made = true
	}
	if made {
		a.dispatch.wake()
	}
}
