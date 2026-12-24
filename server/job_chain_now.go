package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
)

// Whether the pass a chained job goes on from still counts (job_chain.go).
// The ledger keeps a pass as the check left it, but the agent may be asked for
// more afterwards, and its branch may move without it. So each start of a
// chained job, the user's word that it may go on and the removal of a job
// waited on look again: at the agent, which must not have gone on since the
// message that was checked, and at the worktree the check ran in, which, while
// it is there, must be at the commit that passed with nothing left to commit.
// A worktree that is gone says nothing: the commit that passed stands.
//
// Anything else makes the jobs after it wait (chainWaitChanged,
// chainWaitUnread), for another check or for the user. chainRound looks at each
// round, Automation off too, so the PWA and the CLI say why, and gives a job
// whose agent went on back to the check.

// chainRefusal is a start refused for w.
func chainRefusal(w autoWait) error {
	var e codedError
	switch w.Reason {
	case chainWaitMerge:
		return errChainUnmerged
	case chainWaitChanged:
		e = *errChainWorkChanged
	case chainWaitUnread:
		e = *errChainWorkUnread
	case chainWaitRepo:
		e = *errChainRepoUnknown
	default:
		return errJobWaits
	}
	e.msg = "job " + w.Job + ": " + e.msg
	return &e
}

// chainNow is the commit a chained j starts from now, or what it still waits
// for: what the ledger says (autoWaits), each pass looked at again (workNow),
// then the one commit that holds it all (chainBase).
func (a *agentAPI) chainNow(ctx context.Context, snap Snapshot, f jobFile, j job) (chainHead, []autoWait, error) {
	waits, work := autoWaits(f.Jobs, j)
	if len(waits) > 0 {
		return chainHead{}, waits, nil
	}
	for _, p := range f.Jobs {
		if !slices.Contains(j.After, p.ID) {
			continue
		}
		sha, reason := a.workNow(ctx, snap, f.Asks, p, j)
		if reason != "" {
			waits = append(waits, autoWait{p.ID, reason})
			continue
		}
		if sha == "" {
			// In another repository, as only its worktree told.
			if work.review.job == p.ID {
				work.review = chainHead{}
			}
			its := func(h chainHead) bool { return h.job == p.ID }
			work.done, work.unsure = slices.DeleteFunc(work.done, its), slices.DeleteFunc(work.unsure, its)
		}
	}
	for _, h := range work.unsure {
		if work.review.sha != "" {
			waits = append(waits, autoWait{h.job, chainWaitDone})
			continue
		}
		work.review = h
	}
	if len(waits) > 0 {
		return chainHead{}, waits, nil
	}
	return a.chainBase(ctx, j, work)
}

// workNow is the commit a chained j starts from for the work of p, which met
// what j waits for (chainMet), or why it does not count now; "" for work in
// another repository.
func (a *agentAPI) workNow(ctx context.Context, snap Snapshot, asks []ask, p, j job) (sha, reason string) {
	if p.letThrough() {
		return chainFrom(p, j, p.Cleared.Head), ""
	}
	ctx, cancel := context.WithTimeout(ctx, checkGitTimeout)
	defer cancel()
	main, reason := a.passNow(ctx, snap, asks, p)
	if reason != "" {
		return "", reason
	}
	switch repo := cmp.Or(p.Check.Repo, main); {
	case repo == "":
		// A pass an older Termote kept without its repository, its worktree
		// gone: only the commit tells, never where p's workspace is now.
		repo, err := a.chainRepo(ctx, j)
		if err == nil {
			sha, err = commitAt(ctx, a.files.git, repo, p.Check.Head)
		}
		switch {
		case err != nil:
			log.Printf("job %s: the commit of %s: %v", j.ID, p.ID, err)
			return "", chainWaitUnread
		case sha == "":
			return "", chainWaitRepo
		}
		return sha, ""
	case !sameFolder(repo, j.Repo):
		return "", ""
	}
	return p.Check.Head, ""
}

// passNow is why the pass of p's check does not count now, "" when it does,
// and the repository its worktree is of, "" once that is gone.
func (a *agentAPI) passNow(ctx context.Context, snap Snapshot, asks []ask, p job) (main, reason string) {
	if askPending(asks, p.ID) {
		// The answer has its agent go on.
		return "", chainWaitCheck
	}
	if p.Agent != nil {
		switch moved, known := a.turnNow(snap, p, p.Check.TurnTS); {
		case !known:
			return "", chainWaitUnread
		case moved:
			return "", chainWaitChanged
		}
	}
	// Where its check ran, whatever the job says of its worktree since.
	dir, branch := "", ""
	if p.Dispatch != nil && p.Dispatch.Tree != nil {
		dir, branch = p.Dispatch.Tree.Dir, p.Dispatch.Tree.Branch
	} else if p.Worktree != nil {
		dir, branch = p.Worktree.Dir, p.Worktree.Branch
	}
	if dir == "" {
		return "", ""
	}
	repo, err := a.ownTree(ctx, dir, chainRepos(nil, p))
	if errors.Is(err, errWorktreeNotFound) {
		return "", ""
	}
	head := ""
	if err == nil {
		if repo.Branch != branch {
			return "", chainWaitChanged
		}
		head, err = a.cleanHead(ctx, repo, p.Check.Made)
	}
	switch {
	case errors.Is(err, errWorktreeDirty), errors.Is(err, errWorktreeChanged):
		return "", chainWaitChanged
	case err != nil:
		log.Printf("job %s: its worktree: %v", p.ID, err)
		return "", chainWaitUnread
	case head != p.Check.Head:
		return "", chainWaitChanged
	}
	return repo.Main, ""
}

// turnNow: j's agent is not at rest on its message of ts that says it is done
// any more: it works, wrote more, or somebody wrote to it. known is false when
// that cannot be read. One that is gone left its work as it is.
func (a *agentAPI) turnNow(snap Snapshot, j job, ts string) (moved, known bool) {
	live := a.jobLiveIn(snap, j)
	switch live.Status {
	case "gone":
		return false, true
	case "unknown":
		return false, false
	case "idle":
		sum, err := a.summarizePane(live.PaneID)
		return err == nil && (sum.mark != jobMarkDone || sum.markTS != ts), err == nil
	}
	return true, true
}

// ownTree is the worktree at dir, while it is a linked one of one of mains
// (any repository's when none is named): errWorktreeNotFound when none is there
// any more, errWorktreeChanged when git says something else of what is there,
// or cannot say what it is. Nothing is looked up through a link to another
// computer.
func (a *agentAPI) ownTree(ctx context.Context, dir string, mains []string) (gitRepoInfo, error) {
	if a.files == nil {
		return gitRepoInfo{}, errWorktreeUnsupported
	}
	if a.files.roots.remoteDir(dir) {
		return gitRepoInfo{}, errWorktreeChanged
	}
	switch _, err := os.Lstat(filepath.Join(dir, ".git")); {
	case errors.Is(err, os.ErrNotExist):
		return gitRepoInfo{}, errWorktreeNotFound
	case err != nil:
		return gitRepoInfo{}, err
	}
	repo, ok, err := repoInfo(ctx, a.files.roots, dir)
	if err != nil {
		return gitRepoInfo{}, err
	}
	if !ok || !repo.Linked || !sameFolder(repo.Top, dir) ||
		len(mains) > 0 && !slices.ContainsFunc(mains, func(m string) bool { return sameFolder(repo.Main, m) }) {
		return gitRepoInfo{}, errWorktreeChanged
	}
	return repo, nil
}

// cleanHead is the commit the worktree repo is at, errWorktreeDirty while it
// has something to commit; made are the files the check commands left.
func (a *agentAPI) cleanHead(ctx context.Context, repo gitRepoInfo, made []string) (string, error) {
	keep, done := a.keepUntracked(repo, made)
	defer done()
	dirty, err := worktreeDirtyBut(ctx, a.files.git, repo, keep)
	if err == nil && !dirty {
		dirty, err = hiddenChanges(ctx, a.files.git, repo)
	}
	if err != nil {
		return "", err
	}
	if dirty {
		return "", errWorktreeDirty
	}
	return repoHead(ctx, a.files.git, repo)
}

// clearedHead is the commit j's branch is at, read in its worktree, and the
// repository it is in: there, a linked one of those it may be of (chainRepos),
// on j's branch, with nothing to commit. For a job whose check passed and whose
// worktree is gone it is the commit that passed, errChainHeadUnknown when
// nothing tells its repository.
func (a *agentAPI) clearedHead(ctx context.Context, list []job, j job) (head, main string, err error) {
	ctx, cancel := context.WithTimeout(ctx, checkGitTimeout)
	defer cancel()
	repo, err := a.ownTree(ctx, j.Worktree.Dir, chainRepos(list, j))
	if errors.Is(err, errWorktreeNotFound) && j.checkPassed() {
		repo := cmp.Or(j.Check.Repo, a.waitingRepo(ctx, list, j))
		if repo == "" {
			return "", "", errChainHeadUnknown
		}
		return j.Check.Head, repo, nil
	}
	if err == nil && repo.Branch != j.Worktree.Branch {
		err = errWorktreeChanged
	}
	if err != nil {
		return "", "", err
	}
	var made []string
	if j.Check != nil {
		made = j.Check.Made
	}
	head, err = a.cleanHead(ctx, repo, made)
	return head, repo.Main, err
}

// waitingRepo is the repository of the chained jobs waiting on p when the
// commit that passed is in it, "" when it is not, or they are in several: what
// one of them would lose is not told then.
func (a *agentAPI) waitingRepo(ctx context.Context, list []job, p job) string {
	found := ""
	for _, j := range list {
		if !j.waitsChained(p.ID) {
			continue
		}
		sha := ""
		repo, err := a.chainRepo(ctx, j)
		if err == nil {
			sha, err = commitAt(ctx, a.files.git, repo, p.Check.Head)
		}
		if err != nil {
			log.Printf("job %s: the commit of %s: %v", j.ID, p.ID, err)
		}
		if sha == "" || found != "" && !sameFolder(found, j.Repo) {
			return ""
		}
		found = j.Repo
	}
	return found
}

// chainRepos are the repositories the worktree of p may be of: the one kept
// with its check, any (none named) for a pass kept without it, else p's own as
// its workspace shows it, or that of a job waiting on it.
func chainRepos(list []job, p job) []string {
	switch {
	case p.Check != nil && p.Check.Repo != "":
		return []string{p.Check.Repo}
	case p.checkPassed():
		return nil
	}
	repos := []string{p.Repo}
	for _, j := range list {
		if j.waitsChained(p.ID) {
			repos = append(repos, j.Repo)
		}
	}
	return slices.DeleteFunc(repos, func(r string) bool { return r == "" })
}

// passReason is why p's passed check does not count now for a job that waits on
// it, "" when it is known to count for every one.
func (a *agentAPI) passReason(ctx context.Context, p job) string {
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return chainWaitUnread
	}
	f, _ := a.jobs.file()
	for _, j := range f.Jobs {
		if !j.waitsChained(p.ID) {
			continue
		}
		_, reason := chainMet(p)
		if reason == "" {
			_, reason = a.workNow(ctx, snap, f.Asks, p, j)
		}
		if reason != "" {
			return reason
		}
	}
	return ""
}

// vouchWork looks at the work of job id for each chained job that waits on it,
// before the user or a command removes it: what it returns tells forgetChained,
// under the ledger's lock, the commit each goes on from. A job that changed
// meanwhile, or whose work does not count, is vouched for to none, and so is one
// waiting on it that is in another repository by then.
func (a *agentAPI) vouchWork(ctx context.Context, id string) func(gone, j job) (string, bool) {
	none := func(job, job) (string, bool) { return "", false }
	f, _ := a.jobs.file()
	i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == id })
	if i < 0 || !f.Jobs[i].checkPassed() || !chainWaitedOn(f.Jobs, id) {
		return none
	}
	p := f.Jobs[i]
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return none
	}
	type head struct{ sha, repo string }
	heads := map[string]head{}
	for _, j := range f.Jobs {
		if j.waitsChained(id) {
			if sha, reason := a.workNow(ctx, snap, f.Asks, p, j); reason == "" {
				heads[j.ID] = head{sha, j.Repo}
			}
		}
	}
	return func(gone, j job) (string, bool) {
		h, ok := heads[j.ID]
		return h.sha, ok && h.repo == j.Repo && gone.Updated.Equal(p.Updated)
	}
}

// chainRound finds what each chained job to do waits for beyond the ledger, for
// the PWA and the CLI to show, and, while Automation is on, gives a job in
// review they wait on, whose agent went on after its check passed, back to the
// check.
func (a *agentAPI) chainRound(ctx context.Context, snap Snapshot) {
	f, ok := a.jobs.file()
	if !ok {
		return
	}
	if a.dispatch.cfg.get().Enabled {
		again := false
		for _, p := range f.Jobs {
			if p.State == "review" && p.checkPassed() && p.Agent != nil && !p.leasing() && chainWaitedOn(f.Jobs, p.ID) {
				if moved, _ := a.turnNow(snap, p, p.Check.TurnTS); moved {
					again = a.checkAgain(p) || again
				}
			}
		}
		if again {
			f, _ = a.jobs.file()
		}
	}
	for _, j := range f.Jobs {
		if !j.chained() || j.State != "todo" || j.leasing() {
			continue
		}
		_, waits, err := a.chainNow(ctx, snap, f, j)
		if err != nil {
			log.Printf("job %s: the commit it starts from: %v", j.ID, err)
			continue
		}
		a.dispatch.chains.set(j.ID, waits)
	}
}

// chainFound is what chainRound found j, whose waits the ledger tells none of,
// to wait for.
func (a *agentAPI) chainFound(j job) []autoWait {
	if a.dispatch == nil || !j.chained() || j.State != "todo" {
		return nil
	}
	return slices.DeleteFunc(a.dispatch.chains.get(j.ID), func(w autoWait) bool { return w.Job != "" && !slices.Contains(j.After, w.Job) })
}

// startBlock is autoStartBlock with what chainRound found.
func (a *agentAPI) startBlock(f jobFile, j job) string {
	if b := autoStartBlock(f, j); b != "" || len(a.chainFound(j)) == 0 {
		return b
	}
	return blockWaitsOn
}

// checkAgain takes back the pass of p, in review, whose agent went on since:
// the job is active again, for the check to judge its next turn. Only a job
// the check would judge then: any other stays, for the user.
func (a *agentAPI) checkAgain(p job) bool {
	approved := a.dispatchApproved(p)
	_, err := a.jobs.update(p.ID, "", func(j *job) error {
		if !approved || j.State != "review" || !j.checkPassed() || j.Check.TurnTS != p.Check.TurnTS || runDigest(*j) != runDigest(p) {
			return errNoChange
		}
		j.State = "active"
		if !checkWatched(*j) {
			return errNoChange
		}
		j.Check.again(a.jobs.now())
		a.jobs.addEvent(j, "check", checkAgainEvent)
		a.jobs.addEvent(j, "state", "active")
		return nil
	})
	if err != nil {
		return false
	}
	auditf("job_check_again", "job", p.ID, "head", shortSHA(p.Check.Head))
	return true
}
