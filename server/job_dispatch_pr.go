package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// The dispatcher's step for a pull request trigger's review (job.Run.PR),
// in place of the run's worktree: it fetches the pull request into the
// repository's main checkout (prFetcher, https and gh's credential only),
// checks the commit fetched is the head the trigger saw, then, under the
// worktree slot, makes a detached worktree of it without the agents'
// config (addPRWorktree, no setup of any kind) and opens a workspace there. The
// lease records the worktree (PRTree) as soon as it is made, so a start
// that fails removes it, with the server's own git. A head that moved
// since the trigger saw it ends the job (abandoned): the trigger makes a
// new round once the pull request is quiet.

const (
	prMovedCode = "pr_moved"
	// prStaleCode: a review job ended before it started, no longer approved
	prStaleCode = "pr_stale"
)

var errPRRunInvalid = &codedError{"run_pr_invalid", "a pull request review runs detached, without setup or bypass", http.StatusConflict}

// checkPRRun is what a review job's run must hold to start: a pull request
// named as the server names one, no branch of its own, no setup, never
// bypass.
func checkPRRun(r *jobRun) error {
	if r.PR == nil {
		return nil
	}
	_, ok := parseRepoString(r.PR.Repo)
	if !ok || r.PR.Number < 1 || !ghHeadRe.MatchString(r.PR.Head) || r.Worktree != nil || r.Setup != runSetupNone ||
		modeBypasses(r.Kind, r.Mode) || r.ApprovedFrom == nil || r.ApprovedFrom.Source != prTriggerSource {
		return errPRRunInvalid
	}
	return nil
}

// prGroupName is the name of a review's workspace: none on herdr-core
// (it names a space after its folder).
func prGroupName(m Mux, n int, head, job string) string {
	if _, ok := m.(*hcMux); ok {
		return ""
	}
	// The job's id too: two triggers may review the same head, and tmux and
	// Zellij refuse a second workspace of the same name.
	return "pr-" + strconv.Itoa(n) + "-" + head[:7] + "-" + job
}

// dispatchPRWorktree fetches j's pull request, makes its worktree and opens
// a workspace there, returning it with its first pane. The fetch runs
// before the worktree slot is taken (it may take minutes; prFetcher runs
// one at a time itself).
func (a *agentAPI) dispatchPRWorktree(ctx context.Context, j job, self askClaim) (*jobTree, snapPane, error) {
	pr := j.Run.PR
	gr, ok := parseRepoString(pr.Repo)
	if !ok || a.prFetch == nil || a.files == nil {
		return nil, snapPane{}, errRunUnsupported
	}
	repo, ok, err := repoInfo(ctx, a.files.roots, j.Repo)
	switch {
	case err != nil:
		return nil, snapPane{}, err
	case !ok || repo.Linked || !sameAllowPath(repo.Top, j.Repo):
		return nil, snapPane{}, errNoRepo
	}
	// The ref goes whatever comes next (the worktree holds the commit once
	// made), so nothing of the author's stays in the repository's refs.
	defer removePRRef(context.WithoutCancel(ctx), a.files.git, repo, pr.Number)
	if err := a.prFetch.fetch(ctx, repo, gr, pr.Number, pr.Head); err != nil {
		return nil, snapPane{}, err
	}
	release, ok := a.worktreeSlot.take(ctx)
	if !ok {
		return nil, snapPane{}, errors.New("another worktree change is under way")
	}
	wctx, cancel := context.WithTimeout(ctx, worktreeTimeout)
	path, gid, err := a.makePRTree(wctx, j, repo, self)
	cancel()
	release()
	if err != nil {
		return nil, snapPane{}, err
	}
	p, err := a.awaitPane(ctx, func(sp snapPane) bool { return sp.group.ID == gid }, path)
	if err != nil {
		return nil, snapPane{}, err
	}
	a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.Pane = p.pane.ID })
	return &jobTree{Dir: path, GroupID: gid, Made: true}, p, nil
}

// makePRTree is dispatchPRWorktree's part under the slot: the worktree at
// the commit fetched, and its workspace.
func (a *agentAPI) makePRTree(ctx context.Context, j job, repo gitRepoInfo, self askClaim) (path, gid string, err error) {
	pr := j.Run.PR
	// The ref could have moved since the fetch (another round's): the
	// worktree is made at the head checked, which the fetch brought in.
	if path, err = prWorktreePath(a.home, repo.Name, pr.Number, pr.Head, j.ID, a.files.deny); err != nil {
		return "", "", err
	}
	defer a.files.roots.repoChecks.forgetFunc(func(string) bool { return true })
	// Recorded before git makes it: a stop in between leaves a lease whose
	// undo removes what git made (nothing there is done).
	a.jobs.stepLease(j.ID, self, func(l *jobLease) {
		l.Step, l.Tree, l.TreeMade, l.PRTree, l.Dir = leaseWorktree, path, true, true, path
	})
	if err := addPRWorktree(ctx, a.files.git, repo, path, pr.Head); err != nil {
		return "", "", err
	}
	cwd, err := resolveGroupCwd(ctx, path, a.files.deny)
	if err == nil {
		gid, err = a.m.NewGroup(ctx, prGroupName(a.m, pr.Number, pr.Head, j.ID), cwd)
	}
	if err != nil {
		log.Printf("dispatch %s: open a workspace in %s: %v", j.ID, path, err)
		return "", "", errWorktreeOpenFailed
	}
	a.jobs.stepLease(j.ID, self, func(l *jobLease) { l.TreeGroup = gid })
	auditf("pr_worktree_made", "job", j.ID, "pr", strconv.Itoa(pr.Number), "head", pr.Head[:12], "group", gid)
	return path, gid, nil
}

// undoPRTree closes the workspace a review's lease opened and removes its
// worktree with the server's own git (never through the backend: its
// worktree list may not hold a detached checkout it did not make).
func (a *agentAPI) undoPRTree(ctx context.Context, snap Snapshot, l jobLease) int {
	if a.files == nil {
		return undoLeft
	}
	if g, ok := leaseGroup(snap, l); ok && l.TreeGroup != "" {
		if err := a.m.CloseGroup(ctx, g.ID); err != nil {
			log.Printf("dispatch: close workspace %s: %v", g.ID, err)
			return undoUnknown
		}
	}
	if err := removePRTree(ctx, a.files, a.home, l.Tree); err != nil {
		log.Printf("dispatch: remove the review worktree %s: %v", l.Tree, err)
		return undoLeft
	}
	return undoDone
}

// removePRTree removes the review worktree at dir, a linked worktree under
// the pull request worktrees' folder, once nothing holds a file of it open
// (removeFreedWorktree: on Windows git would delete part of it and stop);
// one already gone is done.
func removePRTree(ctx context.Context, files *filesAPI, home, dir string) error {
	if !inPRWorktrees(home, dir) {
		return errWorktreeNotLinked
	}
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	repo, ok, err := repoInfo(ctx, files.roots, dir)
	switch {
	case err != nil:
		return err
	case !ok || !repo.Linked || !sameAllowPath(repo.Top, dir):
		return errWorktreeNotLinked
	}
	return removeFreedWorktree(ctx, files.git, repo, dir)
}

// abandonPRRound ends review job j before it started (its pull request's
// head moved since the trigger saw it, or the trigger changed): the
// trigger records first that the round is to be made again, so a stop in
// between leaves the job unapproved (no longer the round's) rather than the
// pull request without a review.
func (a *agentAPI) abandonPRRound(j job, why, code string) {
	if now, ok := a.jobs.job(j.ID); !ok || !prRoundUnstarted(now) {
		return
	}
	if !a.redoPRRound(j) {
		return
	}
	_, err := a.jobs.update(j.ID, "", func(j *job) error {
		if !prRoundUnstarted(*j) {
			return errNoChange
		}
		j.State = "abandoned"
		a.jobs.addEvent(j, "run", why)
		return nil
	})
	if err != nil {
		if !errors.Is(err, errNoChange) {
			log.Printf("pr triggers: end the job %s: %v", j.ID, err)
		}
		return
	}
	auditf("job_dispatch_failed", "job", j.ID, "code", code, "final", true)
	// Only its own trigger reads again sooner: the others keep their turn.
	if f := j.Run.ApprovedFrom; f != nil && f.Source == prTriggerSource && a.prTriggers != nil {
		a.prTriggers.wake(f.ID)
	}
}

// prRoundUnstarted: review job j has not started and is not starting.
// redoPRRound marks review job j's round on its trigger to be made again,
// before j is ended: a stop in between leaves j no longer approved
// (runParamsOK), so a round of the trigger ends it, and the round is made
// again whatever rereview says. False when it could not be recorded.
func (a *agentAPI) redoPRRound(j job) bool {
	f := j.Run.ApprovedFrom
	if f == nil || f.Source != prTriggerSource || a.schedules == nil {
		return true
	}
	_, err := a.schedules.updateTrigger(f.ID, "", false, func(t *prTrigger) error {
		st := t.PRs[f.Params.PR]
		if st == nil || st.Job != j.ID {
			return errNoChange
		}
		// Its job may be ended before the trigger marked it made: made
		// now, so that mark never lands on an ended job without a redo.
		st.Made, st.Redo = true, true
		return nil
	})
	if err != nil && !errors.Is(err, errNoChange) && !errors.Is(err, errPRTriggerNotFound) {
		log.Printf("pr triggers: redo the round of %s: %v", j.ID, err)
		return false
	}
	return true
}

func prRoundUnstarted(j job) bool {
	return j.State == "todo" && j.Agent == nil && !j.leasing() && j.Worktree == nil
}

// prTreeJob: j's worktree is a pull request review's, made by the
// dispatcher (job_dispatch_pr.go).
func (a *agentAPI) prTreeJob(j job) bool {
	return j.Run != nil && j.Run.PR != nil && j.Worktree != nil && j.Worktree.Made && j.Worktree.Branch == "" &&
		inPRWorktrees(a.home, j.Worktree.Dir)
}

// inPRWorktrees: dir is a folder under the review worktrees' own.
func inPRWorktrees(home, dir string) bool {
	base := prWorktreeBase(home)
	return home != "" && dir != base && dirInTree(base, dir)
}

// readPRFinishTree reads a review's worktree before a finish removes it:
// safe only while it holds the pull request's head, unchanged, with no
// file but the review's own draft added.
func readPRFinishTree(ctx context.Context, files *filesAPI, home string, j job) (finishTree, error) {
	f, err := readFinishTree(ctx, files.git, files.roots, home, *j.Worktree, nil)
	if err != nil {
		return finishTree{}, err
	}
	// The draft, and what the agent wrote among the paths the checkout left
	// out (Claude Code's .claude/settings.local.json, say), untracked: the
	// worktree is the review's own, nothing of them is the author's.
	if f.dirty, err = worktreeDirtyBut(ctx, files.git, f.repo, func(p string) bool {
		return p == prReviewFile || prLeftOutPath(strings.TrimSuffix(p, "/"))
	}); err != nil {
		return finishTree{}, err
	}
	f.onRemote = f.head == j.Run.PR.Head
	return f, nil
}

// removePRTreeOf closes group (when one shows the worktree) and removes
// the review worktree at dir.
func (a *agentAPI) removePRTreeOf(ctx context.Context, group, dir string) error {
	if group != "" {
		if err := a.m.CloseGroup(ctx, group); err != nil {
			return err
		}
	}
	return removePRTree(ctx, a.files, a.home, dir)
}
