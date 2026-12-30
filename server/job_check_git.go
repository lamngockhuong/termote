package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// What the check of a job reads of its worktree (job_check.go), through the
// files routes' gitRunner: no hook, filter or fsmonitor of the repository
// runs.

// treeHead is the commit the worktree at dir is at.
func (a *agentAPI) treeHead(ctx context.Context, dir string) (string, error) {
	if a.files == nil {
		return "", errWorktreeUnsupported
	}
	repo, ok, err := repoInfo(ctx, a.files.roots, dir)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errWorktreeNotFound
	}
	return repoHead(ctx, a.files.git, repo)
}

func repoHead(ctx context.Context, git *gitRunner, repo gitRepoInfo) (string, error) {
	out, _, err := git.output(ctx, gitCall{root: repo.Top, safeDir: repo.SafeDir, limit: 4 << 10}, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("rev-parse HEAD: %w", err)
	}
	head := strings.TrimSpace(string(out))
	if !headSHARe.MatchString(head) {
		return "", errors.New("rev-parse HEAD: no object name")
	}
	return head, nil
}

// checkTree reads the worktree t before a check: its commit, or problem, why
// the work in it cannot be checked (checkErrCommit is the agent's to mend).
// main is the job's repository: a worktree of a clone of it is not its own.
func (a *agentAPI) checkTree(ctx context.Context, t dispatchTree, main string, made []string) (head, problem string, err error) {
	ctx, cancel := context.WithTimeout(ctx, checkGitTimeout)
	defer cancel()
	if a.files.roots.remoteDir(t.Dir) {
		return "", checkWorktreeGone, nil
	}
	if _, err := os.Lstat(t.Dir); errors.Is(err, os.ErrNotExist) {
		return "", checkWorktreeGone, nil
	}
	repo, ok, err := repoInfo(ctx, a.files.roots, t.Dir)
	switch {
	case err != nil:
		return "", "", err
	case !ok || !repo.Linked || !sameFolder(repo.Top, t.Dir) || !sameFolder(repo.Main, main):
		return "", checkWorktreeGone, nil
	case repo.Branch != t.Branch:
		return "", checkBranchChanged, nil
	}
	git := a.files.git
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, heavy: true, noFilters: true, limit: worktreeIndexLimit}
	index, truncated, err := git.output(ctx, c, "ls-files", "--stage", "-z")
	if err != nil {
		return "", "", err
	}
	// A cut list may name a submodule in the rest.
	if truncated || fileExists(filepath.Join(repo.GitDir, "modules")) || hasGitlink(index) {
		return "", checkSubmodules, nil
	}
	if head, err = repoHead(ctx, git, repo); err != nil {
		return "", "", err
	}
	if head == t.Start {
		return head, checkErrCommit, nil
	}
	_, _, err = git.output(ctx, gitCall{root: repo.Top, safeDir: repo.SafeDir, limit: 4 << 10}, "merge-base", "--is-ancestor", t.Start, head)
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		return head, checkBranchChanged, nil
	case err != nil:
		return "", "", err
	}
	keep, done := a.keepUntracked(repo, made)
	defer done()
	dirty, err := worktreeDirtyBut(ctx, git, repo, keep)
	if err != nil {
		return "", "", err
	}
	if !dirty {
		dirty, err = hiddenChanges(ctx, git, repo)
	}
	if err != nil {
		return "", "", err
	}
	if dirty {
		return head, checkErrCommit, nil
	}
	return head, "", nil
}

// hiddenChanges: the index says not to look at a tracked file git has in the
// worktree (update-index --skip-worktree or --assume-unchanged), so status
// would say nothing of a change to it. A sparse checkout's files, which are
// not there, hide nothing.
func hiddenChanges(ctx context.Context, git *gitRunner, repo gitRepoInfo) (bool, error) {
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, heavy: true, noFilters: true, limit: worktreeIndexLimit}
	out, truncated, err := git.output(ctx, c, "ls-files", "-v", "-z")
	if err != nil || truncated {
		return truncated, err
	}
	for e := range strings.SplitSeq(string(out), "\x00") {
		if len(e) < 3 {
			continue
		}
		if e[0] >= 'a' && e[0] <= 'z' {
			return true, nil
		}
		if e[0] == 'S' {
			if _, err := os.Lstat(filepath.Join(repo.Top, filepath.FromSlash(e[2:]))); err == nil {
				return true, nil
			}
		}
	}
	return false, nil
}

// trackedChanged: a tracked file is not as the commit has it.
func trackedChanged(ctx context.Context, git *gitRunner, repo gitRepoInfo) (bool, error) {
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, heavy: true, noFilters: true, limit: 4 << 10}
	out, _, err := git.output(ctx, c, append(windowsCheckoutEOL(ctx, git, c),
		"status", "--porcelain", "-z", "--untracked-files=no", "--ignore-submodules=all")...)
	if err != nil || len(out) > 0 {
		return len(out) > 0, err
	}
	return hiddenChanges(ctx, git, repo)
}

// keepUntracked tells the untracked paths of a worktree that are not the
// agent's: the links and the unchanged copies its setup made, and what
// earlier runs of the check left (made). done closes what it reads through.
func (a *agentAPI) keepUntracked(repo gitRepoInfo, made []string) (keep func(string) bool, done func()) {
	links := heldSetupLinks(repo.Main, repo.Top, a.setup.symlinks(repo.Main))
	copies := a.setup.copies(repo.Main)
	wt, werr := os.OpenRoot(repo.Top)
	main, merr := os.OpenRoot(repo.Main)
	done = func() {
		if werr == nil {
			wt.Close()
		}
		if merr == nil {
			main.Close()
		}
	}
	return func(p string) bool {
		if slices.Contains(links, p) || slices.ContainsFunc(made, func(m string) bool {
			return p == m || strings.HasSuffix(m, "/") && strings.HasPrefix(p, m)
		}) {
			return true
		}
		return werr == nil && merr == nil && slices.Contains(copies, p) && envSameAsMain(wt, main, p)
	}, done
}

// treeAfterCheck is the worktree's commit and branch after a run, and the
// untracked paths there are now that were not the agent's before it: the
// tree was clean but for those, so the commands made the new ones. changed:
// a tracked file is not as the commit has it.
func (a *agentAPI) treeAfterCheck(ctx context.Context, t dispatchTree, main string, made []string) (head, branch string, all []string, changed bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, checkGitTimeout)
	defer cancel()
	repo, ok, err := repoInfo(ctx, a.files.roots, t.Dir)
	if err != nil {
		return "", "", nil, false, err
	}
	if !ok || !sameFolder(repo.Main, main) {
		return "", "", nil, false, errWorktreeNotFound
	}
	if head, err = repoHead(ctx, a.files.git, repo); err != nil {
		return "", "", nil, false, err
	}
	if changed, err = trackedChanged(ctx, a.files.git, repo); err != nil {
		return "", "", nil, false, err
	}
	all = slices.Clone(made)
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, heavy: true, noFilters: true, limit: 64 << 10}
	out, truncated, err := a.files.git.output(ctx, c, "ls-files", "-z", "--others", "--exclude-standard", "--directory", "--no-empty-directory")
	if err != nil || truncated {
		// Not read: the next round may ask the agent about them.
		return head, repo.Branch, all, changed, nil
	}
	keep, done := a.keepUntracked(repo, made)
	defer done()
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" && len(all) < maxCheckMade && !keep(p) {
			all = append(all, p)
		}
	}
	return head, repo.Branch, all, changed, nil
}
