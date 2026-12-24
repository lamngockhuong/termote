//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// breakGit has a's git fail each command whose arguments match pattern (a
// shell pattern), as a broken repository would.
func breakGit(t *testing.T, a *agentAPI, pattern string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "git")
	script := "#!/bin/sh\ncase \"$*\" in\n" + pattern + ") exit 3 ;;\nesac\nexec git \"$@\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	was := a.files.git.bin
	a.files.git.bin = bin
	t.Cleanup(func() { a.files.git.bin = was })
}

// A git that fails is no answer: nothing starts from a commit it did not
// name, no branch is deleted, and a dirty worktree is never taken as clean.
func TestChainGitFails(t *testing.T) {
	cr := newChainRoutes(t)
	sha := commitOn(t, cr.repo, "a", "main")
	apart := commitOn(t, cr.repo, "b", "main")
	j := cr.stored(cr.next)
	work := chainWork{done: []chainHead{{"A", sha}, {"B", apart}}}
	for name, pattern := range map[string]string{"the base": "*HEAD^*", "a commit": "*" + sha + "^*", "in the base": "*--is-ancestor*"} {
		t.Run(name, func(t *testing.T) {
			breakGit(t, cr.agent, pattern)
			if _, waits, err := cr.agent.chainBase(t.Context(), j, work); err == nil || len(waits) != 0 {
				t.Errorf("waits %v, %v", waits, err)
			}
		})
	}
	t.Run("in each other", func(t *testing.T) {
		breakGit(t, cr.agent, "*--is-ancestor*"+sha+"*"+apart+"*")
		if _, _, err := cr.agent.chainBase(t.Context(), j, work); err == nil {
			t.Error("no error")
		}
	})
	for name, pattern := range map[string]string{"status": "*status*", "hidden changes": "*ls-files*"} {
		t.Run(name, func(t *testing.T) {
			breakGit(t, cr.agent, pattern)
			if head, _, err := cr.agent.clearedHead(t.Context(), nil, cr.job()); err == nil {
				t.Errorf("read %s", head)
			}
		})
	}
	t.Run("its worktree", func(t *testing.T) {
		breakGit(t, cr.agent, "*rev-parse*")
		cr.agent.files.roots = newRootResolver(cr.agent.files.git)
		if _, err := cr.agent.ownTree(t.Context(), cr.wt, nil); err == nil || errors.Is(err, errWorktreeNotFound) {
			t.Errorf("%v", err)
		}
	})
	self := askSelfClaim()
	leaseJob(t, cr.agent.jobs, cr.next, jobLease{PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken, Base: sha, BranchNew: true})
	j = cr.stored(cr.next)
	for name, pattern := range map[string]string{"start's commit": "*" + sha + "^*", "start's branch": "*show-ref*"} {
		t.Run(name, func(t *testing.T) {
			breakGit(t, cr.agent, pattern)
			var stop *chainStop
			if _, err := cr.agent.chainStart(t.Context(), j, self); err == nil || errors.As(err, &stop) {
				t.Errorf("%v", err)
			}
		})
	}
	gitIn(t, cr.repo, "branch", "feat/next", sha)
	t.Run("the branch, slot taken", func(t *testing.T) {
		cr.agent.worktreeSlot = newWorktreeSlot()
		cr.agent.worktreeSlot <- struct{}{}
		was := worktreeLockWait
		worktreeLockWait = 10 * time.Millisecond
		defer func() { worktreeLockWait = was }()
		if cr.agent.dropChainBranch(t.Context(), j); headOf(t, cr.repo, "feat/next") != sha {
			t.Error("the branch moved")
		}
	})
}

// A folder that cannot be looked into is not known to be gone, nor to be
// something else.
func TestChainWorktreeLocked(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every folder")
	}
	cr := passedRoutes(t)
	dir := filepath.Dir(cr.wt)
	os.Chmod(dir, 0)
	defer os.Chmod(dir, 0o700)
	cr.agent.files.roots = newRootResolver(cr.agent.files.git)
	cr.wantWait("locked", chainWaitUnread)
}
