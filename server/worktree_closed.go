package main

import (
	"context"
	"log"
	"net/http"
)

// A linked worktree no workspace shows, removed from the worktree list
// (DELETE /api/mux/worktrees/{id} with closed: true, id a workspace of the
// repository). Neither Herdr nor gitWorktreeMux removes one that has no
// workspace, so git does, on every backend alike and with nothing opened
// first. The client's path and branch only pick an entry of the backend's
// own list: the path git gets is that list's.

// errWorktreeOccupied: a pane of a workspace that shows another folder works
// in the worktree. Its programs would be left running in a deleted folder,
// so the remove is refused, with force too.
var errWorktreeOccupied = &codedError{"worktree_occupied", "a terminal works in this worktree", http.StatusConflict}

// removable: a linked worktree on a branch that no workspace shows, which
// the list offers to remove. One on no branch, or whose folder is gone, is
// never listed to the user, so never removed from there.
func (w Worktree) removable() bool {
	return w.Openable && w.Linked && w.GroupID == "" && w.Path != ""
}

// confirmedClosed is confirmed for a worktree no workspace shows: the one
// list holds at path, still on branch. One opened since is errWorktreeChanged,
// as its remove would end terminals the client never named.
func confirmedClosed(list WorktreeList, path, branch string) error {
	for _, wt := range list.Worktrees {
		if wt.Path != path {
			continue
		}
		if err := confirmedWorktree(wt, path, branch); err != nil {
			return err
		}
		if !wt.removable() {
			return errWorktreeChanged
		}
		return nil
	}
	return errWorktreeChanged
}

// closedOnBranch is the worktree on branch in list that no workspace shows.
func closedOnBranch(list WorktreeList, branch string) (Worktree, error) {
	var found []Worktree
	for _, wt := range list.Worktrees {
		if wt.Branch == branch && wt.removable() {
			found = append(found, wt)
		}
	}
	switch len(found) {
	case 0:
		return Worktree{}, errWorktreeChanged
	case 1:
		return found[0], nil
	}
	return Worktree{}, errWorktreeAmbiguous
}

// paneFolderer is a backend whose snapshot may tell a pane's last known
// folder when reading it failed (tmux, tmuxProcKeep): paneFolders reads every
// pane's now, or fails.
type paneFolderer interface {
	paneFolders(ctx context.Context) ([]string, error)
}

// notOccupied refuses the worktree at path while a pane works in it. But
// for tmux, a folder the backend cannot tell for a pane is not counted.
func (a *worktreeAPI) notOccupied(ctx context.Context, path string) error {
	if m, ok := a.m.(paneFolderer); ok {
		dirs, err := m.paneFolders(ctx)
		if err != nil {
			return err
		}
		for _, dir := range dirs {
			if dirInTree(path, dir) {
				return errWorktreeOccupied
			}
		}
		return nil
	}
	snap, err := peekSnapshot(ctx, a.m)
	if err != nil {
		return err
	}
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.Process != nil && dirInTree(path, p.Process.Cwd) {
					return errWorktreeOccupied
				}
			}
			for _, p := range t.Processes {
				if dirInTree(path, p.Cwd) {
					return errWorktreeOccupied
				}
			}
		}
	}
	return nil
}

// removeClosed deletes the worktree at path, which confirmedClosed and
// notOccupied passed under the slot. Without force one with changes is left
// as it is.
func (a *worktreeAPI) removeClosed(ctx context.Context, path string, force bool) error {
	repo, ok, err := repoInfo(ctx, a.roots, path)
	switch {
	case err != nil:
		return err
	case !ok || !repo.Linked || !sameFolder(repo.Top, path):
		log.Printf("worktree remove: %s is not the linked worktree listed", path)
		return errWorktreeChanged
	}
	if !force {
		dirty, err := worktreeDirty(ctx, a.git, repo)
		if err != nil {
			return err
		}
		if dirty {
			return errWorktreeDirty
		}
	}
	return removeUnopenedWorktree(ctx, a.git, repo, repo.Top)
}
