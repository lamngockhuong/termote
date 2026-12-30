package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// What termote agents job finish (job_finish.go) asks git of a job's
// worktree before it removes it: is the checkout clean, and is its work safe
// elsewhere (HEAD on the branch's push ref or on any other ref of its push
// remote, or the head of a merged pull request of the job); then the
// branch's deletion, matched to the SHA that was checked, and the removal
// of a worktree no workspace shows any more.
// Every call goes through gitRunner as argv; git's own text is logged, never
// answered.

// finishTree is a job's worktree as git reads it now.
type finishTree struct {
	repo gitRepoInfo
	// head is HEAD's full SHA.
	head  string
	dirty bool
	// links: the setup's symlinks still in place (heldSetupLinks), left out
	// of dirty and unlinked before the remove.
	links []string
	// pushRef is refs/remotes/<remote>/<branch>, "" when the branch has no
	// push remote or that ref does not exist here.
	pushRef string
	// onPush: HEAD is pushRef or an ancestor of it.
	onPush bool
	// onRemote: HEAD is on a ref of the push remote, pushRef or another
	// (refs/remotes/<remote>/*, its HEAD too): a branch with no commit of
	// its own, never pushed, is on the remote's default branch.
	onRemote bool
	// envFiles: the worktree holds an ignored file whose name starts with
	// .env, which a remove deletes and nothing makes again, and which is not
	// the same in the main checkout (job_finish_env.go), or a repository of
	// its own in an ignored folder (envRepo). envLost names them
	// (maxEnvNames at most); envCut: there are more, or git's list was cut
	// short.
	envFiles bool
	envLost  []string
	envCut   bool
	// unreadable: a folder of the worktree cannot be read, so git's list
	// says nothing of what it holds, and a remove would stop at it half way.
	unreadable bool
}

// headSHARe is a full object name, SHA-1 or SHA-256.
var headSHARe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// finishEnvPathspec lists the .env* files at any depth, so the ignored-file
// list stays short however large node_modules is. git also lists each
// repository of its own in an ignored folder, whatever it holds (envRepo).
const finishEnvPathspec = ":(glob)**/.env*"

// readFinishTree reads the worktree t names: refused unless it is a linked
// worktree, not the home dir nor one holding it, still on t's branch.
// linksOf, nil for none, is the symlink list of the setup of the
// repository whose main checkout is main.
func readFinishTree(ctx context.Context, git *gitRunner, rr *rootResolver, home string, t jobTree, linksOf func(main string) []string) (finishTree, error) {
	// A folder gone is that, before jobDirTooWide, which refuses a folder
	// it cannot resolve.
	if _, err := os.Lstat(t.Dir); errors.Is(err, os.ErrNotExist) {
		return finishTree{}, errWorktreeNotFound
	}
	if jobDirTooWide(t.Dir, home) {
		return finishTree{}, errWorktreeNotLinked
	}
	repo, ok, err := repoInfo(ctx, rr, t.Dir)
	switch {
	case err != nil:
		return finishTree{}, err
	case !ok || !repo.Linked:
		return finishTree{}, errWorktreeNotLinked
	case !sameAllowPath(repo.Top, t.Dir) || repo.Branch != t.Branch:
		return finishTree{}, errWorktreeChanged
	}
	f := finishTree{repo: repo}
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, limit: 4 << 10}
	out, _, err := git.output(ctx, c, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return finishTree{}, fmt.Errorf("rev-parse HEAD in %s: %w", repo.Top, err)
	}
	if f.head = strings.TrimSpace(string(out)); !headSHARe.MatchString(f.head) {
		return finishTree{}, fmt.Errorf("rev-parse HEAD in %s: %q is no object name", repo.Top, f.head)
	}
	if linksOf != nil && repo.Main != "" {
		f.links = heldSetupLinks(repo.Main, repo.Top, linksOf(repo.Main))
	}
	if f.dirty, err = worktreeDirtyExcept(ctx, git, repo, f.links); err != nil {
		return finishTree{}, err
	}
	run := func(args ...string) string {
		out, truncated, err := git.output(ctx, gitCall{root: repo.Top, safeDir: repo.SafeDir, limit: 64 << 10}, args...)
		// Half a list of remotes would give a ref to the wrong one.
		if err != nil || truncated {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	remotes := strings.Fields(run("remote"))
	remote := pushRemoteName(run, remotes, t.Branch)
	if remote != "" {
		ref := "refs/remotes/" + remote + "/" + t.Branch
		if f.pushRef, err = refIfExists(ctx, git, c, ref); err != nil {
			return finishTree{}, err
		}
	}
	if f.pushRef != "" {
		_, _, err := git.output(ctx, c, "merge-base", "--is-ancestor", f.head, f.pushRef)
		var ee *exec.ExitError
		switch {
		case err == nil:
			f.onPush = true
		case errors.As(err, &ee) && ee.ExitCode() == 1:
		default:
			return finishTree{}, fmt.Errorf("merge-base in %s: %w", repo.Top, err)
		}
	}
	if f.onRemote = f.onPush; !f.onRemote && remote != "" {
		if f.onRemote, err = onRemoteRef(ctx, git, gitCall{root: repo.Top, safeDir: repo.SafeDir, limit: 64 << 10}, f.head, remote, remotes); err != nil {
			return finishTree{}, fmt.Errorf("for-each-ref in %s: %w", repo.Top, err)
		}
	}
	var warned bool
	env := gitCall{root: repo.Top, safeDir: repo.SafeDir, heavy: true, noFilters: true, limit: 4 << 20, warned: &warned}
	walk, cancel := context.WithTimeout(ctx, finishWalkTimeout)
	defer cancel()
	out, truncated, err := git.output(walk, env, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--", finishEnvPathspec)
	if err != nil && walk.Err() != nil && ctx.Err() == nil {
		// Stopped by the limit it shares with the walk, which gitRunner
		// takes for a request that ended.
		err = errGitTimeout
	}
	if err != nil {
		return finishTree{}, fmt.Errorf("ls-files in %s: %w", repo.Top, err)
	}
	names, cut := envList(out, truncated)
	f.envLost, f.envCut = envLost(repo.Top, repo.Main, names), cut
	if len(f.envLost) > maxEnvNames {
		f.envLost, f.envCut = f.envLost[:maxEnvNames], true
	}
	f.envFiles = f.envCut || len(f.envLost) > 0
	if warned {
		f.unreadable, err = unreadableFolder(walk, repo.Top)
	}
	return f, err
}

// finishWalkTimeout bounds git's list of ignored files, its waits for a slot
// included, and unreadableFolder after it together, so the walk adds nothing to finishTreeReads. A variable
// so tests can shorten it.
var finishWalkTimeout = gitWriteTimeout

// unreadableFolder reports whether a folder in top cannot be read. git skips
// one with a warning and exits 0, but warns of harmless things too (the
// user's own ignore file it may not read), so a warning alone does not say.
// Folder names only, no symlink followed; one gone meanwhile does not count.
// Out of time is errGitTimeout.
func unreadableFolder(ctx context.Context, top string) (found bool, err error) {
	err = filepath.WalkDir(top, func(_ string, _ fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return fmt.Errorf("folders of %s: %w", top, errGitTimeout)
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found, err
}

// refIfExists is ref when it exists in c's repository, "" when it does not.
func refIfExists(ctx context.Context, git *gitRunner, c gitCall, ref string) (string, error) {
	_, _, err := git.output(ctx, c, "show-ref", "--verify", "--quiet", ref)
	var ee *exec.ExitError
	switch {
	case err == nil:
		return ref, nil
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		return "", nil
	}
	return "", fmt.Errorf("show-ref %s: %w", ref, err)
}

// onRemoteRef reports whether head is on a ref of remote here, read
// locally (Termote never fetches). A ref of another remote whose name starts
// with remote's and a slash (origin/fork) is that remote's, not remote's.
// The last ref of a list cut short is not whole and is not looked at.
func onRemoteRef(ctx context.Context, git *gitRunner, c gitCall, head, remote string, remotes []string) (bool, error) {
	out, truncated, err := git.output(ctx, c, "for-each-ref", "--contains", head, "--format=%(refname)", "refs/remotes/"+remote)
	if err != nil {
		return false, err
	}
	if truncated {
		out = out[:bytes.LastIndexByte(out, '\n')+1]
	}
	for ref := range strings.Lines(string(out)) {
		if remoteOfRef(strings.TrimSpace(ref), remotes) == remote {
			return true, nil
		}
	}
	return false, nil
}

// remoteOfRef is the remote of remotes whose refs/remotes/<name>/ is the
// longest prefix of ref, "" when none is.
func remoteOfRef(ref string, remotes []string) string {
	owner := ""
	for _, r := range remotes {
		if strings.HasPrefix(ref, "refs/remotes/"+r+"/") && len(r) > len(owner) {
			owner = r
		}
	}
	return owner
}

// mergedPRAt is the first merged pull request of ci, the job's own (not
// foreign), whose head is head.
func mergedPRAt(ci *jobCI, head string) (jobPR, bool) {
	if ci == nil || head == "" {
		return jobPR{}, false
	}
	for _, pr := range ci.PRs {
		if pr.State == prMerged && !pr.Foreign && pr.Head != "" && strings.HasPrefix(head, strings.ToLower(pr.Head)) {
			return pr, true
		}
	}
	return jobPR{}, false
}

// safe: nothing is lost with the checkout. It is clean, and its HEAD is on
// the pushed branch or another ref of its push remote (a branch with no
// commit of its own sits on the default branch), or is the head of a merged
// pull request of the job (the remote branch is often deleted once merged,
// and a fetch --prune drops its ref here).
func (f finishTree) safe(ci *jobCI) bool {
	if f.dirty {
		return false
	}
	if f.onPush || f.onRemote {
		return true
	}
	_, merged := mergedPRAt(ci, f.head)
	return merged
}

// Why a job's branch was kept after its worktree went.
const (
	branchCheckedOut   = "branch_checked_out"
	branchMoved        = "branch_moved"
	branchDeleteFailed = "branch_delete_failed"
)

// deleteMergedBranch deletes the local branch once its worktree is removed,
// only while it still points at sha (update-ref compares it): kept names why
// it stays, "" when it went. It runs where repo.gitDir says, the checkout
// that ran it gone.
func deleteMergedBranch(ctx context.Context, git *gitRunner, repo gitRepoInfo, branch, sha string) (kept string) {
	shared := repo
	shared.Top = repo.gitDir()
	entries, err := listWorktrees(ctx, git, shared)
	if err != nil {
		log.Printf("job finish: worktrees of %s: %v", shared.Top, err)
		return branchDeleteFailed
	}
	if slices.ContainsFunc(entries, func(e worktreeEntry) bool { return e.Branch == branch }) {
		return branchCheckedOut
	}
	c := gitCall{root: repo.gitDir(), safeDir: repo.SafeDir, limit: 4 << 10}
	ref := "refs/heads/" + branch
	w := c
	w.write = true
	if _, _, err := git.output(ctx, w, "update-ref", "-d", ref, sha); err != nil {
		log.Printf("job finish: delete %s in %s: %v", ref, repo.gitDir(), err)
		out, _, rerr := git.output(ctx, c, "rev-parse", "--verify", "--quiet", ref)
		if now := strings.TrimSpace(string(out)); rerr == nil && now != sha {
			return branchMoved
		}
		return branchDeleteFailed
	}
	return ""
}

// removeUnopenedWorktree removes the linked worktree at path that no
// workspace shows any more (a finish whose remove failed after its
// workspace closed): git's own list has to name it, linked and unlocked.
// No workspace is opened again.
func removeUnopenedWorktree(ctx context.Context, git *gitRunner, repo gitRepoInfo, path string) error {
	entries, err := listWorktrees(ctx, git, repo)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(entries, func(e worktreeEntry) bool { return sameAllowPath(e.Path, path) })
	switch {
	case i < 0 || !entries[i].Linked:
		return errWorktreeChanged
	case entries[i].Locked:
		return fmt.Errorf("worktree %s is locked", entries[i].Path)
	}
	return removeFreedWorktree(ctx, git, repo, entries[i].Path)
}
