package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shortPath is dir with its deepest folder that has an 8.3 name written by it,
// as %TEMP% often is.
func shortPath(t *testing.T, dir string) string {
	t.Helper()
	for p := dir; p != filepath.Dir(p); p = filepath.Dir(p) {
		if s := shortName(t, p); s != "" {
			return filepath.Join(filepath.Dir(p), s, strings.TrimPrefix(dir, p))
		}
	}
	t.Skip("this volume keeps no 8.3 names")
	return ""
}

func TestSameFolderWindows(t *testing.T) {
	dir, other := tempDirReal(t), tempDirReal(t)
	short := shortPath(t, dir)
	if !sameFolder(short, dir) || !sameFolder(dir, short) || sameFolder(short, other) {
		t.Errorf("by its 8.3 name %s", short)
	}
	j := filepath.Join(other, "j")
	mklinkJ(t, j, dir)
	if !sameFolder(j, dir) || sameFolder(j, other) {
		t.Error("through a junction")
	}
	// Never followed, so never the same.
	remote := filepath.Join(other, "remote")
	if err := os.Symlink(`\\termote-test.invalid\share`, remote); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if sameFolder(remote, dir) || sameFolder(dir, remote) {
		t.Error("a link to another computer")
	}
}

func TestChainWorktreeByShortName(t *testing.T) { checkedThrough(t, shortPath) }

// A worktree replaced by a link to another computer is not looked into.
func TestChainWorktreeRemoteLink(t *testing.T) {
	cr := passedRoutes(t)
	gitIn(t, cr.repo, "worktree", "remove", "--force", cr.wt)
	if err := os.Symlink(`\\termote-test.invalid\share`, cr.wt); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if _, err := cr.agent.ownTree(t.Context(), cr.wt, nil); err != errWorktreeChanged {
		t.Errorf("%v", err)
	}
	below := dispatchTree{Dir: filepath.Join(cr.wt, "x"), Branch: "feat/job"}
	if _, problem, err := cr.agent.checkTree(t.Context(), below, cr.repo, nil); err != nil || problem != checkWorktreeGone {
		t.Errorf("the check: %q %v", problem, err)
	}
	if !cr.agent.files.roots.remoteDir(cr.wt) || cr.agent.files.roots.remoteDir(cr.repo) || cr.agent.files.roots.remoteDir(cr.repo+"-gone") {
		t.Error("remoteDir")
	}
}
