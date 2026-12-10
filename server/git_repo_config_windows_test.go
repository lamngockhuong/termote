package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A file a config key names relative to the work tree is opened from there,
// so a link at the top of the work tree leading to a share refuses the
// repository; no connection is made, the link itself is read.
func TestRepoConfigRefusedLinkFromWorkTree(t *testing.T) {
	dir := fakeRepo(t, gitDirFiles(".git/", "[diff]\n\torderFile = lnk/order\n"))
	if err := os.Symlink(`\\192.0.2.1\s`, filepath.Join(dir, "lnk")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if err := newTestRoots().repoConfigRefused(dir); err == nil {
		t.Error("diff.orderFile through a link to a share passed")
	}
}

// A core.worktree that config.worktree sets is where git opens the files
// the main config names: a link there to a share refuses the repository.
func TestRepoConfigRefusedLinkFromConfigWorktree(t *testing.T) {
	dir := fakeRepo(t, withFiles(gitDirFiles(".git/", "[diff]\n\torderFile = o\n"),
		".git/config.worktree", "[core]\n\tworktree = ../wt\n", "wt/", ""))
	if err := os.Symlink(`\\192.0.2.1\s\o`, filepath.Join(dir, "wt", "o")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if err := newTestRoots().repoConfigRefused(dir); err == nil {
		t.Error("diff.orderFile through a link in the work tree config.worktree names passed")
	}
}

// git reads core.worktree literally: ~/w is <git dir>\~\w, and a link at
// <git dir>\~ to a share refuses the repository.
func TestRepoConfigRefusedWorktreeLiteral(t *testing.T) {
	dir := fakeRepo(t, gitDirFiles(".git/", "[core]\n\tworktree = ~/w\n"))
	if err := os.Symlink(`\\192.0.2.1\s`, filepath.Join(dir, ".git", "~")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if err := newTestRoots().repoConfigRefused(dir); err == nil {
		t.Error("core.worktree under a link to a share passed")
	}
}

// gitEntryTarget refuses a gitfile in a directory on a drive that names a
// git dir on a share, before anything resolves it.
func TestGitEntryTargetRefusesShare(t *testing.T) {
	top := t.TempDir()
	if err := os.WriteFile(filepath.Join(top, ".git"), []byte("gitdir: //192.0.2.1/s/x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if target, ok := gitEntryTarget(top); ok {
		t.Errorf("gitEntryTarget = %q, want refused", target)
	}
}

// A worktrees folder in the git dir that is a link to a share refuses the
// repository before anything lists it: the link itself is read, no
// connection is made.
func TestRepoConfigRefusedWorktreesLink(t *testing.T) {
	dir := fakeRepo(t, gitDirFiles(".git/", ""))
	if err := os.Symlink(`\\192.0.2.1\s\worktrees`, filepath.Join(dir, ".git", "worktrees")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if err := newTestRoots().repoConfigRefused(dir); !errors.Is(err, errRemoteLink) {
		t.Errorf("worktrees link to a share: err = %v, want errRemoteLink", err)
	}
}

// An entry of the git directory that git opens by name and that is a link
// to a share refuses the repository: only the link itself is read, no
// connection is made. A link that stays on the drive passes.
func TestRepoConfigRefusedGitDirEntryLinks(t *testing.T) {
	for _, entry := range []string{"index", "refs", "packed-refs", `info\exclude`, `refs\heads`, `objects\pack\p.pack`, `objects\info\packs`,
		`refs\heads\main`, `refs\tags\v\1`, `logs\HEAD`, `logs\refs\heads\main`, `worktrees\w\index`} {
		dir := fakeRepo(t, withFiles(gitDirFiles(".git/", ""), ".git/info/", "", ".git/objects/pack/", "", ".git/objects/info/", "",
			".git/refs/heads/", "", ".git/refs/tags/v/", "", ".git/logs/refs/heads/", "", ".git/worktrees/w/", ""))
		at := filepath.Join(dir, ".git", entry)
		os.RemoveAll(at)
		if err := os.Symlink(`\\192.0.2.1\s\x`, at); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
		if err := newTestRoots().repoConfigRefused(dir); !errors.Is(err, errRemoteLink) {
			t.Errorf("%s link to a share: err = %v, want errRemoteLink", entry, err)
		}
	}
	dir := fakeRepo(t, withFiles(gitDirFiles(".git/", ""), "idx", ""))
	if err := os.Symlink(filepath.Join(dir, "idx"), filepath.Join(dir, ".git", "index")); err != nil {
		t.Fatal(err)
	}
	if err := newTestRoots().repoConfigRefused(dir); err != nil {
		t.Errorf("index link on the drive: %v", err)
	}
}

// A .git link to a local gitfile naming a share is read as git reads it.
func TestRepoConfigRefusedGitLinkToShareGitfile(t *testing.T) {
	dir := fakeRepo(t, map[string]string{"gitfile": `gitdir: \\192.0.2.1\s\r` + "\n"})
	if err := os.Symlink(filepath.Join(dir, "gitfile"), filepath.Join(dir, ".git")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if err := newTestRoots().repoConfigRefused(dir); !errors.Is(err, errRepoOffDrive) {
		t.Errorf("err = %v, want errRepoOffDrive", err)
	}
}

// A path a repository names relative to its git dir is checked as written
// too: a ".." after a link goes up from where the link leads, as git's
// realpath goes, so a link to a share there is found.
func TestRepoConfigRefusedDotDotAfterLink(t *testing.T) {
	dir := fakeRepo(t, withFiles(gitDirFiles(".git/", ""), ".git/sub/deep/", "", ".git/commondir", "a/../b\n"))
	g := filepath.Join(dir, ".git")
	if err := os.Symlink(filepath.Join(g, "sub", "deep"), filepath.Join(g, "a")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if err := os.Symlink(`\\192.0.2.1\s`, filepath.Join(g, "sub", "b")); err != nil {
		t.Fatal(err)
	}
	if err := newTestRoots().repoConfigRefused(dir); !errors.Is(err, errRemoteLink) {
		t.Errorf("err = %v, want errRemoteLink", err)
	}
}
