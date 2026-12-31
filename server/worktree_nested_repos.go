package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"time"
)

// The git repositories of their own that a remove of a worktree deletes with
// it (GET /api/mux/worktrees/{id}/nested-repos): a clone, a demo or another
// linked worktree (whose history stays where its own repository is) in a
// folder git ignores. git's status calls the worktree
// clean, so neither Termote's own check nor Herdr's holds the remove back; the
// Remove dialog names them before the user says yes. Names only, as git lists
// them (envRepo): nothing inside one is read. The client names the group, never
// a folder. A read that cannot be done is an error, never an empty list.

const (
	// nestedReposShown: the names an answer holds; total counts the others.
	nestedReposShown = 20
	// nestedReposPathspec matches no file git lists, so its answer is the
	// repositories alone, however large the ignored folders are. The leading
	// ** keeps git looking in every folder.
	nestedReposPathspec = ":(glob)**/.git"
)

// nestedReposTimeout bounds the whole read, the lookups before git's list
// and the waits for git included. The
// PWA waits longer (NESTED_REPOS_TIMEOUT_MS). Tests shorten it.
var nestedReposTimeout = 15 * time.Second

// nestedRepos is the answer: the first nestedReposShown folders, relative to
// the worktree, each with a slash at the end, and how many there are. Cut:
// git's list was cut short, or it could not read every folder, so there may
// be more than Total.
type nestedRepos struct {
	Repos []string `json:"repos"`
	Total int      `json:"total"`
	Cut   bool     `json:"cut"`
}

// newNestedRepos reads the NUL-separated names git listed.
func newNestedRepos(out []byte, truncated bool) nestedRepos {
	names, cut := envList(out, truncated)
	_, repos := splitEnvNames(names)
	slices.Sort(repos)
	return nestedRepos{Repos: append([]string{}, repos[:min(len(repos), nestedReposShown)]...), Total: len(repos), Cut: cut}
}

// listNestedRepos lists the repositories in the ignored folders of repo's
// work tree. Without backoff: a slow list must not fail the remove's own
// check of the worktree right after it.
func listNestedRepos(ctx context.Context, git *gitRunner, repo gitRepoInfo) (nestedRepos, error) {
	var warned bool
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, heavy: true, noBackoff: true, noFilters: true, limit: 1 << 20, warned: &warned}
	out, truncated, err := git.output(ctx, c, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--", nestedReposPathspec)
	if err != nil {
		return nestedRepos{}, err
	}
	found := newNestedRepos(out, truncated)
	found.Cut = found.Cut || warned
	return found, nil
}

// handleNestedRepos answers for the linked worktree group id shows, or, with
// ?closed=<branch>, for the one on that branch no workspace shows, on every
// backend alike: Herdr removes one with such a repository without a word too.
// A full client's same-site read: only one that may remove needs it, and it
// names folders.
func (a *worktreeAPI) handleNestedRepos(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	const op = "nested repositories"
	if !a.supported() {
		worktreeFailure(w, op, errWorktreeUnsupported)
		return
	}
	id := r.PathValue("id")
	if !a.wm.ValidGroupID(id) {
		worktreeFailure(w, op, errInvalidGroupID)
		return
	}
	closed := r.URL.Query().Get("closed")
	if closed != "" && !validBranchName(closed) {
		worktreeFailure(w, op, errWorktreeName)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), nestedReposTimeout)
	defer cancel()
	found, err := a.waitNestedRepos(ctx, id, closed)
	if err != nil {
		// Nothing was changed: out of time is busy, not unknown. A git
		// stopped by ctx says only that it was killed.
		if errors.Is(err, errGitTimeout) || ctx.Err() != nil {
			err = context.DeadlineExceeded
		}
		worktreeFailure(w, op, listFailure(err))
		return
	}
	jsonOK(w, found)
}

// waitNestedRepos is nestedRepos given up once ctx ends. The lookups it
// shares with other callers (rootResolver.resolve, gitRunner.repoOverrides)
// outlive ctx on purpose, so they are left to finish for those callers, each
// git bounded by its own timeout, rather than cut short.
func (a *worktreeAPI) waitNestedRepos(ctx context.Context, id, closed string) (nestedRepos, error) {
	type answer struct {
		found nestedRepos
		err   error
	}
	done := make(chan answer, 1)
	go func() {
		found, err := a.nestedRepos(ctx, id, closed)
		done <- answer{found, err}
	}()
	select {
	case r := <-done:
		return r.found, r.err
	case <-ctx.Done():
		return nestedRepos{}, ctx.Err()
	}
}

// nestedRepos reads them for the worktree id shows, or the closed one on
// branch closed of id's repository when that is not empty.
func (a *worktreeAPI) nestedRepos(ctx context.Context, id, closed string) (nestedRepos, error) {
	lctx, cancel := context.WithTimeout(ctx, worktreeCallTimeout)
	list, err := a.wm.ListWorktrees(lctx, id)
	cancel()
	if err != nil {
		return nestedRepos{}, err
	}
	var path string
	if closed != "" {
		wt, err := closedOnBranch(list, closed)
		if err != nil {
			return nestedRepos{}, err
		}
		path = wt.Path
	} else {
		i := slices.IndexFunc(list.Worktrees, func(wt Worktree) bool { return wt.shownBy(id) })
		if i < 0 || !list.Worktrees[i].Linked {
			return nestedRepos{}, errWorktreeNotLinked
		}
		path = list.Worktrees[i].Path
	}
	repo, ok, err := repoInfo(ctx, a.roots, path)
	switch {
	case err != nil:
		return nestedRepos{}, err
	case !ok || !repo.Linked || !sameFolder(repo.Top, path):
		log.Printf("worktree nested repositories: %s is not the linked worktree listed", path)
		return nestedRepos{}, errWorktreeChanged
	}
	return listNestedRepos(ctx, a.git, repo)
}
