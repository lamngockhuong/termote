package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// A job that goes on from the work of the jobs it waits on
// (jobRun.AfterCheck). Without it the dispatcher starts a job once every
// job of its after is done, whoever said so, from the run's own base. With
// it, a job it waits on counts once its check passed (in review already, or
// done), or once the user, in a browser that may give grants, set it done
// themselves (jobCleared): done said by a command, which any agent runs, is
// not enough. At most one of them may still be in review. The new worktree
// then starts at the commit that passed, chosen before the lease and kept in
// it, so nothing the job before does later moves it.
//
// A pass counts only while it is about the work as it is: once the agent of
// the job before goes on, or its worktree, while there, is not at that commit
// with nothing to commit, the jobs after it wait (job_chain_now.go).
//
// The approval of such a run names the jobs it waits on
// (jobRunApproval.After) beside the digest: a change to them ends it, with
// an event and one notification (tidyChains). Every start of such a run is by
// this rule and from that commit, the dispatcher's and start --job's alike,
// and start --job starts it as approved or not at all (cliRunStart); so is the
// ready list. The plain rule (jobWaits, jobStartBlock) stays for the other
// jobs; what a chained one waits for is told apart, in autoWaits.

// maxRunsApprove bounds the jobs approved in one request.
const maxRunsApprove = 20

var (
	errRunChainTemplate = runInvalid("run.afterCheck is for a job, not for a schedule or a pull request trigger")
	errRunChainAfter    = runInvalid("run.afterCheck needs a job it waits on")
	errChainNoCheck     = &codedError{"chain_no_check", "a job it waits on is not checked: turn its check on first", http.StatusConflict}
	errChainHead        = &codedError{"chain_head_unread",
		"the jobs waiting on it go on from its branch: its worktree has to be there, on that branch, with nothing left to commit", http.StatusConflict}
	errChainHeadUnknown = &codedError{"chain_head_unknown",
		"which repository its checked commit is in was not kept, and the jobs waiting on it do not tell: the user takes it off what they wait on, or turns their going on after a check off", http.StatusConflict}
	errChainUnmerged = &codedError{"chain_unmerged",
		"no one commit has the work of every job it waits on: the user merges their branches first", http.StatusConflict}
	errChainWorkChanged = &codedError{"chain_work_changed",
		"its work changed since its check passed: it waits for another check, or for the user to let the next jobs go on in the PWA", http.StatusConflict}
	errChainWorkUnread = &codedError{"chain_work_unread",
		"Termote cannot read its agent or its worktree now, so it cannot tell whether its check still counts", http.StatusConflict}
	errChainRepoUnknown = &codedError{"chain_repo_unknown",
		"which repository its checked commit is in was not kept, and the commit is not in this job's: the user takes it off what this job waits on, or turns its going on after a check off", http.StatusConflict}
	errRunsRefused = &codedError{"runs_refused", "no job was approved: at least one of them cannot be as it is now", http.StatusConflict}
)

// The codes of a chained start that stops at once, for the user to settle:
// starting again would end the same way.
const (
	chainBaseMissing  = "chain_base_missing"
	chainBranchExists = "chain_branch_exists"
	chainBaseOther    = "chain_base_other"
)

var chainStopText = map[string]string{
	chainBaseMissing:  "stopped: the commit it starts from is not in the repository",
	chainBranchExists: "stopped: its branch exists already",
	chainBaseOther:    "stopped: its worktree did not start at the commit chosen",
}

// chainStop is a chained start that ends with one of those codes.
type chainStop struct{ code string }

func (e *chainStop) Error() string { return chainStopText[e.code] }

// chainCode is err's code when it stops a chain, else fallback.
func chainCode(err error, fallback string) string {
	var s *chainStop
	if errors.As(err, &s) {
		return s.code
	}
	return fallback
}

const chainUnapprovedEvent = "approval ended: the job or the jobs it waits on changed"

// jobCleared: the user set the job done, though its check did not pass, for
// the jobs that wait on it to go on. Only the server writes it, and it goes
// once the job is no longer done.
type jobCleared struct {
	By string    `json:"by"`
	At time.Time `json:"at"`
	// Head: the commit its branch was at then, "" for a job without a
	// worktree.
	Head string `json:"head,omitempty"`
	// Repo: the repository Head is in, as its worktree said.
	Repo string `json:"repo,omitempty"`
}

// autoWait is a job the dispatcher waits for before it starts another, and
// what for.
type autoWait struct {
	Job    string `json:"job"`
	Reason string `json:"reason"`
}

const (
	// chainWaitDone: to be done; chainWaitFailed: it failed or was abandoned.
	chainWaitDone   = "done"
	chainWaitFailed = "failed"
	// chainWaitCheck: its check to pass; chainWaitCheckFailed: it did not.
	chainWaitCheck       = "check"
	chainWaitCheckFailed = "check_failed"
	// chainWaitUser: the user to say, in the PWA, that the others may go on.
	chainWaitUser = "user"
	// chainWaitMerge: its branch to be merged, for no one commit has the work
	// of every job waited on.
	chainWaitMerge = "merge"
	// What only the agent, the worktree or git tell (job_chain_now.go), as
	// chainWaitMerge. chainWaitChanged: its work is not the one that passed any
	// more: another check, or the user to let the others go on from it as it
	// is; chainWaitUnread: whether it is cannot be read; chainWaitRepo: the
	// commit that passed was kept without its repository, and is not in the
	// waiting job's.
	chainWaitChanged = "changed"
	chainWaitUnread  = "unread"
	chainWaitRepo    = "repo"
)

// chainHead is a commit a job goes on from, and the job that made it ("" for
// one no longer in the ledger, or the run's own base).
type chainHead struct{ job, sha string }

// chainWork is what the jobs a chained job waits on made: the commit of the
// one still in review, and those of the ones done. unsure: others in review,
// while one of them passed without its repository being kept: only chainNow
// tells which are in the waiting job's, where one at most may be.
type chainWork struct {
	review chainHead
	done   []chainHead
	unsure []chainHead
}

// key names w, to tell whether it is still the same later.
func (w chainWork) key() string {
	var b strings.Builder
	for _, h := range slices.Concat([]chainHead{w.review}, w.done, w.unsure) {
		b.WriteString(h.job + "@" + h.sha + " ")
	}
	return b.String()
}

// chained: j goes on from the work of the jobs it waits on.
func (j job) chained() bool { return j.Run != nil && j.Run.AfterCheck && j.Run.Worktree != nil }

func (j job) checkPassed() bool {
	return j.Check != nil && j.Check.State == checkPassed && headSHARe.MatchString(j.Check.Head)
}

// letThrough: the user let the jobs waiting on p go on, from p.Cleared.Head
// ("" for a job without a worktree).
func (p job) letThrough() bool {
	return p.State == "done" && p.Cleared != nil && (p.Cleared.Head != "" || p.Worktree == nil)
}

// chainMet is the commit a chained job finds job p's work at, or why it
// still waits for p, by the ledger alone: whether a pass still counts,
// workNow tells. A job without a worktree has none.
func chainMet(p job) (sha, reason string) {
	switch p.State {
	case "review", "done":
		switch {
		case p.leasing():
			// Its agent is being resumed: it goes on.
			return "", chainWaitCheck
		case p.letThrough():
			// The user's word is newer than a pass it was given over.
			return p.Cleared.Head, ""
		case p.checkPassed():
			return p.Check.Head, ""
		case p.Check != nil && (p.Check.State == checkFailed || p.Check.State == checkStopped):
			return "", chainWaitCheckFailed
		}
		return "", chainWaitUser
	case "failed", "abandoned":
		return "", chainWaitFailed
	}
	if p.Run != nil && p.Run.Check {
		return "", chainWaitCheck
	}
	return "", chainWaitDone
}

// chainFrom is sha, the commit job p's work was found at, for a chained j to
// start from: none when p's work is in another repository, where only its end
// matters to j. The repository is the one kept with the commit, never p's own,
// which is read again from its workspace on any write, wherever that shows
// now. One that was not kept drops nothing: workNow finds out.
func chainFrom(p, j job, sha string) string {
	repo := ""
	if p.letThrough() {
		repo = p.Cleared.Repo
	} else if p.Check != nil {
		repo = p.Check.Repo
	}
	if repo != "" && !sameFolder(repo, j.Repo) {
		return ""
	}
	return sha
}

// autoWaits is what the dispatcher still waits for before it starts j, and,
// for a chained j, the work it starts from.
func autoWaits(list []job, j job) (waits []autoWait, work chainWork) {
	if !j.chained() {
		waiting, failed := jobWaits(list, j)
		for _, id := range waiting {
			reason := chainWaitDone
			if slices.Contains(failed, id) {
				reason = chainWaitFailed
			}
			waits = append(waits, autoWait{id, reason})
		}
		return waits, work
	}
	for _, sha := range j.Run.AfterHeads {
		work.done = append(work.done, chainHead{"", sha})
	}
	unsure := false
	for _, id := range j.After {
		i := slices.IndexFunc(list, func(o job) bool { return o.ID == id })
		if i < 0 {
			continue
		}
		sha, reason := chainMet(list[i])
		sha = chainFrom(list[i], j, sha)
		switch {
		case reason != "":
			waits = append(waits, autoWait{id, reason})
		case sha == "":
		case list[i].State != "review":
			work.done = append(work.done, chainHead{id, sha})
		default:
			// A commit in review is a pass's: chainMet.
			unsure = unsure || list[i].Check.Repo == ""
			if work.review.sha == "" {
				work.review = chainHead{id, sha}
			} else {
				work.unsure = append(work.unsure, chainHead{id, sha})
			}
		}
	}
	if !unsure {
		// Branches nobody merged yet: one start holds only one.
		for _, h := range work.unsure {
			waits = append(waits, autoWait{h.job, chainWaitDone})
		}
		work.unsure = nil
	}
	return waits, work
}

// autoStartBlock is jobStartBlock for a start as approved: a chained job waits
// by autoWaits, any other by the plain rule.
func autoStartBlock(f jobFile, j job) string {
	if !j.chained() {
		return jobStartBlock(f, j)
	}
	rest := j
	rest.After = nil
	if b := jobStartBlock(f, rest); b != "" {
		return b
	}
	if waits, _ := autoWaits(f.Jobs, j); len(waits) > 0 {
		return blockWaitsOn
	}
	return ""
}

// chainChecked: each job a chained j waits on that is not finished is
// checked, or nothing would ever let j start.
func chainChecked(list []job, j job) error {
	if !j.chained() {
		return nil
	}
	for _, p := range list {
		if slices.Contains(j.After, p.ID) && !jobFinished(p.State) && !p.checkPassed() && (p.Run == nil || !p.Run.Check) {
			return errChainNoCheck
		}
	}
	return nil
}

// sameJobs: a and b name the same jobs, in any order.
func sameJobs(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// approvedAfter: the approval of a chained j names the jobs it waits on now.
// Once its start is under way its base is chosen: they matter no more.
func approvedAfter(j job) bool {
	return !j.Run.AfterCheck || j.State != "todo" || j.leasing() || sameJobs(j.Run.Approval.After, j.After)
}

// waitsChained: j is a chained job still to start that waits on job id.
func (j job) waitsChained(id string) bool {
	return j.chained() && j.State == "todo" && slices.Contains(j.After, id)
}

// chainWaitedOn: a chained job still to start waits on job id.
func chainWaitedOn(list []job, id string) bool {
	return slices.ContainsFunc(list, func(j job) bool { return j.waitsChained(id) })
}

// forgetChained is called as the user removes job gone from list: a chained
// job that had what it waited for from it keeps its approval, and the
// commit, which the digest then names; for any other the list of jobs it
// waits on changes, which ends it. A pass is had only while vouch says that it
// counts for the job waiting, and from which commit (vouchWork).
func forgetChained(list []job, gone job, vouch func(gone, j job) (sha string, ok bool)) {
	met, reason := chainMet(gone)
	if reason != "" {
		return
	}
	for i := range list {
		j := &list[i]
		if !j.waitsChained(gone.ID) {
			continue
		}
		sha := chainFrom(gone, *j, met)
		if !gone.letThrough() {
			var ok bool
			if sha, ok = vouch(gone, *j); !ok {
				continue
			}
		}
		ap := j.Run.Approval
		held := ap != nil && ap.Digest == runDigest(*j)
		if sha != "" && !slices.Contains(j.Run.AfterHeads, sha) {
			j.Run.AfterHeads = append(j.Run.AfterHeads, sha)
		}
		if held {
			ap.Digest = runDigest(*j)
			ap.After = slices.DeleteFunc(ap.After, func(id string) bool { return id == gone.ID })
		}
	}
}

// chainPins are the ids of the jobs a chained job not finished waits on: the
// ledger never drops them on its own, or the wait would change unasked.
func chainPins(list []job) map[string]bool {
	pins := map[string]bool{}
	for _, j := range list {
		if j.chained() && !jobFinished(j.State) {
			for _, id := range j.After {
				pins[id] = true
			}
		}
	}
	return pins
}

// tidyChains is run on every write of the ledger, before as it was: a
// cleared job no longer done loses that, and a chained job to do whose
// approval does not hold any more loses the approval, with an event. It
// returns the ids of the latter.
func (s *jobStore) tidyChains(before []job, f *jobFile) (lost []string) {
	for i := range f.Jobs {
		j := &f.Jobs[i]
		if j.State != "done" {
			j.Cleared = nil
		}
		if j.State != "todo" || j.leasing() || runApproved(*j) {
			continue
		}
		b := slices.IndexFunc(before, func(o job) bool { return o.ID == j.ID })
		if b < 0 || !before[b].chained() || !runApproved(before[b]) {
			continue
		}
		if n := len(j.Events); n > 0 && j.Events[n-1].Text == checkUnapprovedEvent {
			// Ended, and told, by endCheckApprovals.
			continue
		}
		if j.Run != nil {
			j.Run.Approval = nil
		}
		s.addEvent(j, "run", chainUnapprovedEvent)
		lost = append(lost, j.ID)
	}
	return lost
}

// tellUnapproved tells the user of the approvals tidyChains ended, once the
// ledger is written and its locks are free.
func (s *jobStore) tellUnapproved(ids []string) {
	for _, id := range ids {
		auditf("job_run_unapproved", "job", id, "reason", "chain_changed")
		if f := s.onUnapproved.Load(); f != nil {
			(*f)(id)
		}
	}
}

// setOnUnapproved has f told of every chained job whose approval ended.
func (s *jobStore) setOnUnapproved(f func(id string)) { s.onUnapproved.Store(&f) }

// chainRepo is job j's repository, read at its main checkout.
func (a *agentAPI) chainRepo(ctx context.Context, j job) (gitRepoInfo, error) {
	if a.files == nil {
		return gitRepoInfo{}, errWorktreeUnsupported
	}
	repo, ok, err := repoInfo(ctx, a.files.roots, j.Repo)
	if err == nil && !ok {
		err = errWorktreeNotGit
	}
	return repo, err
}

// commitAt is the commit rev names in repo, "" when there is none.
func commitAt(ctx context.Context, git *gitRunner, repo gitRepoInfo, rev string) (string, error) {
	out, _, err := git.output(ctx, gitCall{root: repo.Top, safeDir: repo.SafeDir, limit: 4 << 10},
		"rev-parse", "--verify", "--quiet", rev+"^{commit}")
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return "", nil
	}
	return strings.TrimSpace(string(out)), err
}

// commitWithin: commit sha is top or one before it. Both are in repo.
func commitWithin(ctx context.Context, git *gitRunner, repo gitRepoInfo, sha, top string) (bool, error) {
	_, _, err := git.output(ctx, gitCall{root: repo.Top, safeDir: repo.SafeDir, limit: 4 << 10}, "merge-base", "--is-ancestor", sha, top)
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

// chainBase is the commit a chained j starts from, given the work of the
// jobs it waits on: the one that holds all of it beyond the run's own base,
// or that base when it holds it already. The job still in review always
// counts. When no one commit holds it all, what the base has included, it is
// the user's to merge (waits). A commit that is not in the repository is returned as it is: the
// start says so and stops.
func (a *agentAPI) chainBase(ctx context.Context, j job, work chainWork) (head chainHead, waits []autoWait, err error) {
	ctx, cancel := context.WithTimeout(ctx, checkGitTimeout)
	defer cancel()
	repo, err := a.chainRepo(ctx, j)
	if err != nil {
		return chainHead{}, nil, err
	}
	git := a.files.git
	base, err := commitAt(ctx, git, repo, cmp.Or(j.Run.Worktree.Base, "HEAD"))
	if err != nil {
		return chainHead{}, nil, err
	}
	var open []chainHead
	if work.review.sha != "" {
		open = append(open, work.review)
	}
	open = append(open, work.done...)
	var rest []chainHead
	for _, h := range open {
		sha, err := commitAt(ctx, git, repo, h.sha)
		if err != nil || sha == "" {
			return h, nil, err
		}
		merged := false
		if base != "" && h != work.review {
			if merged, err = commitWithin(ctx, git, repo, h.sha, base); err != nil {
				return chainHead{}, nil, err
			}
		}
		if !merged {
			rest = append(rest, h)
		}
	}
	if len(rest) == 0 {
		return chainHead{"", base}, nil, nil
	}
	tops := rest
	if work.review.sha != "" {
		tops = rest[:1]
	}
	for _, top := range tops {
		holds := true
		for _, h := range open {
			in, err := commitWithin(ctx, git, repo, h.sha, top.sha)
			if err != nil {
				return chainHead{}, nil, err
			}
			holds = holds && in
		}
		if holds {
			return top, nil, nil
		}
	}
	for _, h := range rest {
		if h != work.review {
			waits = append(waits, autoWait{h.job, chainWaitMerge})
		}
	}
	if len(waits) == 0 {
		// The one in review lacks what the base has.
		waits = []autoWait{{work.review.job, chainWaitMerge}}
	}
	return chainHead{}, waits, nil
}

// chainWaiting is what this process found the chained jobs wait for beyond
// what the ledger says (chainRound): a merge, or work that changed since its
// check, which only git and the agents tell.
type chainWaiting struct {
	mu sync.Mutex
	by map[string][]autoWait
}

func (c *chainWaiting) set(id string, waits []autoWait) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.by == nil {
		c.by = map[string][]autoWait{}
	}
	if delete(c.by, id); len(waits) > 0 {
		c.by[id] = waits
	}
}

func (c *chainWaiting) get(id string) []autoWait {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.by[id])
}

// settled forgets what was found of job id: its pass counts now, or the user let
// the others go on.
func (c *chainWaiting) settled(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for j, waits := range c.by {
		c.by[j] = slices.DeleteFunc(slices.Clone(waits), func(w autoWait) bool { return w.Job == id })
	}
}

// chainReady: j is not chained, or the commit it starts from can be told
// now. nextDispatch asks it last, so a job waiting for a merge never keeps
// the ones after it from starting.
func (a *agentAPI) chainReady(snap Snapshot, f jobFile, j job) bool {
	if !j.chained() {
		return true
	}
	_, waits, err := a.chainNow(context.Background(), snap, f, j)
	if err != nil {
		log.Printf("dispatch %s: the commit it starts from: %v", j.ID, err)
		return false
	}
	a.dispatch.chains.set(j.ID, waits)
	return len(waits) == 0
}

// chainLease puts the commit a chained j starts from in its lease l, with
// the work it was chosen for: takeLease refuses l once that is other work.
func (a *agentAPI) chainLease(ctx context.Context, j job, l *jobLease) error {
	if !j.chained() {
		return nil
	}
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return err
	}
	f, _ := a.jobs.file()
	_, work := autoWaits(f.Jobs, j)
	head, waits, err := a.chainNow(ctx, snap, f, j)
	if err == nil && len(waits) > 0 {
		err = chainRefusal(waits[0])
	}
	l.Base, l.From, l.work = head.sha, head.job, work.key()
	return err
}

// auditBase is what the audit of a start says of the commit it starts from,
// nothing for a job not chained.
func (l jobLease) auditBase() []any {
	if l.Base == "" {
		return nil
	}
	return []any{"base", l.Base, "from", l.From}
}

// chainHolds: lease l was made for the work j starts from now.
func (l jobLease) chainHolds(f jobFile, j job) bool {
	if !j.chained() {
		return true
	}
	_, work := autoWaits(f.Jobs, j)
	return l.work == work.key()
}

// chainStart is what a chained start checks before it makes the worktree:
// the commit in its lease is in the repository and its branch is new, which
// the lease then records, so undoing the start may delete it.
func (a *agentAPI) chainStart(ctx context.Context, j job, self askClaim) (string, error) {
	cur, ok := a.jobs.job(j.ID)
	if !ok || !cur.leasing() {
		return "", errJobNotTodo
	}
	ctx, cancel := context.WithTimeout(ctx, checkGitTimeout)
	defer cancel()
	repo, err := a.chainRepo(ctx, j)
	if err != nil {
		return "", err
	}
	base := cur.Dispatch.Lease.Base
	sha := ""
	if headSHARe.MatchString(base) {
		if sha, err = commitAt(ctx, a.files.git, repo, base); err != nil {
			return "", err
		}
	}
	if sha == "" || sha != base {
		return "", &chainStop{chainBaseMissing}
	}
	exists, err := branchExistsIn(ctx, a.files.git, gitCall{root: repo.Top, safeDir: repo.SafeDir}, j.Run.Worktree.Branch)
	switch {
	case err != nil:
		return "", err
	case exists:
		return "", &chainStop{chainBranchExists}
	}
	return base, a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.BranchNew = true })
}

// chainStarted: the worktree a chained start made is at the commit it was
// made from (a backend may take a branch that was there, and leave the base).
func chainStarted(j job, base, start string) error {
	if j.chained() && start != base {
		return &chainStop{chainBaseOther}
	}
	return nil
}

// dropChainBranch deletes the branch a failed start of a chained j made, its
// worktree gone, while it is still at the commit it was made from: the next
// start makes it again. Nothing is committed on it then.
func (a *agentAPI) dropChainBranch(ctx context.Context, j job) {
	l := j.Dispatch.Lease
	if !l.BranchNew || !j.chained() || !headSHARe.MatchString(l.Base) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkGitTimeout)
	defer cancel()
	branch := j.Run.Worktree.Branch
	repo, err := a.chainRepo(ctx, j)
	if err == nil {
		var exists bool
		if exists, err = branchExistsIn(ctx, a.files.git, gitCall{root: repo.Top, safeDir: repo.SafeDir}, branch); err == nil && !exists {
			return
		}
	}
	if err != nil {
		log.Printf("dispatch %s: its branch is left: %v", j.ID, err)
		return
	}
	release, ok := a.worktreeSlot.take(ctx)
	if !ok {
		return
	}
	defer release()
	kept := deleteMergedBranch(ctx, a.files.git, repo, branch, l.Base)
	auditf("job_branch_dropped", "job", j.ID, "base", shortSHA(l.Base), "kept", kept)
}

// clearedFor is what a request that sets job id done records when the user
// made it, from a browser that may give grants, and a chained job waits on a
// job whose check did not pass, or passed on other work than there is now:
// that they let it through, and the commit of its branch, which has to be
// readable. nil for any other request. settled: the jobs waiting on it wait for
// nothing of it any more, let through or because its pass counts.
func (a *agentAPI) clearedFor(r *http.Request, id string, in jobInput) (c *jobCleared, settled bool, err error) {
	if in.State == nil || *in.State != "done" || !canGrant(r) {
		return nil, false, nil
	}
	list, _ := a.jobs.jobs()
	i := slices.IndexFunc(list, func(j job) bool { return j.ID == id })
	if i < 0 || list[i].Updated.Format(time.RFC3339Nano) != in.Updated {
		// The write refuses it.
		return nil, false, nil
	}
	j := list[i]
	if !chainWaitedOn(list, id) {
		return nil, false, nil
	}
	if !j.letThrough() && j.checkPassed() {
		switch a.passReason(r.Context(), j) {
		case "":
			return nil, true, nil
		case chainWaitRepo:
			// Done, but nothing tells where its commit is: the others wait on.
			return nil, false, nil
		}
	}
	c = &jobCleared{At: a.jobs.now().UTC(), Repo: j.Repo}
	c.By, _ = auditWho(r)
	if j.Worktree == nil {
		return c, true, nil
	}
	if c.Head, c.Repo, err = a.clearedHead(r.Context(), list, j); err != nil {
		log.Printf("job %s: the commit of its branch: %v", id, err)
		if !errors.Is(err, errChainHeadUnknown) {
			err = errChainHead
		}
		return nil, false, err
	}
	return c, true, nil
}

// clear records c on j, now done.
func (s *jobStore) clear(j *job, c *jobCleared) {
	if c == nil {
		return
	}
	j.Cleared = c
	text := "the jobs waiting on it go on from their own base: it has no worktree"
	if c.Head != "" {
		text = "the jobs waiting on it go on from " + shortSHA(c.Head)
	}
	s.addEvent(j, "check", text)
}

// runApproval is what a client names to approve one job's run: the job as it
// read it, the digest of the run, the jobs it waits on for a chained run, the
// check commands for a checked one, and in shown which of those two parts
// ("check", "afterCheck") the page showed: one that does not know a part
// approves no run with it.
type runApproval struct {
	ID       string   `json:"id"`
	Updated  string   `json:"updated"`
	Digest   string   `json:"digest"`
	After    []string `json:"after"`
	Shown    []string `json:"shown"`
	CheckSum string   `json:"checkSum"`
	// Folder: where the page said a run without a worktree starts; only
	// compared with the workspace's own.
	Folder string `json:"folder"`
}

// approvable is what an approval checks of cur, the job as the ledger holds
// it, before the write.
func (a *agentAPI) approvable(cur job, in runApproval) error {
	if err := a.checkRunStartable(cur); err != nil {
		return err
	}
	folder := ""
	if cur.inPlace() {
		snap, _ := a.activity.lastSnapshot()
		if folder = a.runFolder(snap, cur); folder == "" {
			return errRunNoFolder
		}
	}
	switch {
	case cur.Run.Check && (!slices.Contains(in.Shown, "check") || in.CheckSum == ""),
		cur.Run.AfterCheck && !slices.Contains(in.Shown, "afterCheck"),
		cur.inPlace() && !slices.Contains(in.Shown, "folder"):
		return errClientTooOld
	case cur.Run.Check && in.CheckSum != a.setup.checkSum(cur.Repo),
		cur.Run.AfterCheck && !sameJobs(in.After, cur.After):
		return errRunChanged
	case cur.inPlace() && in.Folder != folder:
		return errRunChanged
	}
	return nil
}

// approveRun approves j's run, under the ledger's lock, for by: only while it
// is the one approvable checked (cur) and the client named (in).
func (s *jobStore) approveRun(list []job, j *job, cur job, in runApproval, by string) error {
	switch {
	case j.Run == nil:
		return errRunNone
	case j.State != "todo" || j.Agent != nil || j.Run.ApprovedFrom != nil:
		return errRunBound
	case j.leasing() && runSpent(*j):
		return errJobDispatching
	case j.leasing() && j.inPlace() && j.approvedFolder() != in.Folder:
		// It starts now in the folder approved before: an approval for
		// another one would be of an agent that works elsewhere.
		return errJobDispatching
	}
	digest := runDigest(*j)
	if in.Digest != digest || digest != runDigest(cur) || j.Run.AfterCheck && !sameJobs(in.After, j.After) {
		return errRunChanged
	}
	if err := chainChecked(list, *j); err != nil {
		return err
	}
	j.Run.Approval = &jobRunApproval{By: by, At: s.now().UTC(), Digest: digest}
	if j.Run.Check {
		j.Run.Approval.CheckSum = in.CheckSum
	}
	if j.Run.AfterCheck {
		j.Run.Approval.After = slices.Clone(j.After)
	}
	if j.inPlace() {
		j.Run.Approval.Folder = in.Folder
	}
	if d := j.Dispatch; d != nil && d.Used {
		// The one start of the approval before is over: this one is good for
		// another.
		d.Used, d.Failed, d.Fails, d.Error = false, false, 0, ""
	}
	s.addEvent(j, "run", "approved")
	return nil
}

// runRefusal is a job of a request that approves several, and why it cannot
// be approved.
type runRefusal struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

// handleRunsApprove serves POST /api/mux/jobs/runs/approve {jobs}: the runs
// of up to maxRunsApprove jobs approved in one write, all or none, under the
// rules of a single approval (handleJobRun). A refusal names each job that
// cannot be approved, with its code.
func (a *agentAPI) handleRunsApprove(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	if !canGrant(r) {
		writeJobError(w, errRunUserOnly)
		return
	}
	var in struct {
		Jobs []runApproval `json:"jobs"`
	}
	if !decodeJobBodyOnly(w, r, &in) {
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	if len(in.Jobs) == 0 || len(in.Jobs) > maxRunsApprove {
		writeJobError(w, invalidJob("jobs names 1 to 20 jobs"))
		return
	}
	seen := map[string]bool{}
	for _, one := range in.Jobs {
		if !validTemplateID(one.ID) || one.Updated == "" || seen[one.ID] {
			writeJobError(w, invalidJob("each of jobs needs its own id and updated"))
			return
		}
		seen[one.ID] = true
	}
	var refused []runRefusal
	refuse := func(id string, err error) {
		refused = append(refused, runRefusal{id, codeOr(err, "job_invalid")})
	}
	list, _ := a.jobs.jobs()
	read := map[string]job{}
	for _, one := range in.Jobs {
		i := slices.IndexFunc(list, func(j job) bool { return j.ID == one.ID })
		if i < 0 {
			refuse(one.ID, errJobNotFound)
			continue
		}
		read[one.ID] = list[i]
		if err := a.approvable(list[i], one); err != nil {
			refuse(one.ID, err)
		}
	}
	by, via := auditWho(r)
	var done []job
	if len(refused) == 0 {
		err := a.jobs.changeFile(func(f *jobFile) error {
			for _, one := range in.Jobs {
				i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == one.ID })
				if i < 0 || f.Jobs[i].Updated.Format(time.RFC3339Nano) != one.Updated {
					refuse(one.ID, errRunChanged)
					continue
				}
				j := &f.Jobs[i]
				if err := a.jobs.approveRun(f.Jobs, j, read[one.ID], one, by); err != nil {
					refuse(one.ID, err)
					continue
				}
				j.Updated = a.jobs.stamp(j.Updated)
				done = append(done, j.clone())
			}
			if len(refused) > 0 {
				return errRunsRefused
			}
			return nil
		})
		if err != nil && len(refused) == 0 {
			writeJobError(w, err)
			return
		}
	}
	if len(refused) > 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(errRunsRefused.status)
		json.NewEncoder(w).Encode(map[string]any{"code": errRunsRefused.code, "error": errRunsRefused.msg, "jobs": refused})
		return
	}
	views := make([]jobView, 0, len(done))
	for _, j := range done {
		auditf("job_run_approve", "job", j.ID, "digest", runDigest(j), "mode", runModeName(j.Run.Mode), "kind", j.Run.Kind, "by", by, "via", via,
			"batch", len(done))
		views = append(views, a.viewJob(j))
	}
	a.dispatch.wake()
	jsonOK(w, map[string]any{"jobs": views})
}

// approvalEnded: the server ended the approval of j's run, for a change to it
// or to what it waits on, and the user approved none since.
func approvalEnded(j job) bool {
	if j.Run == nil || j.Run.Approval != nil {
		return false
	}
	for _, e := range slices.Backward(j.Events) {
		switch {
		case e.Kind != "run":
		case e.Text == "approved":
			return false
		case e.Text == chainUnapprovedEvent, e.Text == checkUnapprovedEvent:
			return true
		}
	}
	return false
}

// chainView adds to v, the view of j, what the dispatcher waits for and what
// keeps a chained run from its approval.
func (a *agentAPI) chainView(f jobFile, j job, v *jobView) {
	if j.State != "todo" || j.Run == nil {
		return
	}
	if v.AutoWaits, _ = autoWaits(f.Jobs, j); len(v.AutoWaits) == 0 {
		v.AutoWaits = a.chainFound(j)
	}
	if err := chainChecked(f.Jobs, j); err != nil && v.RunView != nil && v.RunView.Blocked == "" {
		v.RunView.Blocked = errChainNoCheck.code
	}
}
