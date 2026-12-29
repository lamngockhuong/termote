//go:build !windows

package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// lockedFolder makes plans/locked, in a folder git ignores, with a repository
// inside, and takes every permission from it.
func lockedFolder(t *testing.T, r finishRepo) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root opens any folder")
	}
	nestedRepo(t, r.main, r.wt, "plans/locked/demo", true)
	dir := filepath.Join(r.wt, "plans", "locked")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	return dir
}

// Neither the CLI's finish nor the user's own closes or removes anything over
// a folder git cannot open, and there is nothing the user could confirm.
func TestJobFinishUnreadableFolder(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	lockedFolder(t, ft.repo)
	both := map[string]any{"close": true, "removeWorktree": true}
	ft.refused("CLI", both, http.StatusConflict, "finish_worktree_unreadable")
	ft.userRefused("user", map[string]any{"close": true, "removeWorktree": true, "agent": true, "readTs": "2099-01-01T00:00:00Z"},
		http.StatusConflict, "finish_worktree_unreadable")
	_, out := ft.finish(both)
	msg, _ := out["error"].(string)
	if !strings.Contains(msg, "could not read every folder") || strings.Contains(msg, "Permission denied") ||
		strings.Contains(msg, "too many") || out["confirmable"] != nil || out["files"] != nil || out["closed"] != nil {
		t.Errorf("answer: %v", out)
	}
	if c := ft.envConfirmOf(); c != nil {
		t.Errorf("waits for a yes: %v", c)
	}
	if _, err := os.Stat(ft.repo.wt); err != nil {
		t.Errorf("worktree: %v", err)
	}
}

// A finish that waited for the user's yes to a repository waits no more once
// a folder cannot be read: their yes closes and removes nothing.
func TestJobFinishUnreadableAfterAsk(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	nestedRepo(t, ft.repo.main, ft.repo.wt, "plans/demo", true)
	ft.refused("repository", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_worktree_env")
	if ft.envConfirmOf() == nil {
		t.Fatal("nothing waits")
	}
	lockedFolder(t, ft.repo)
	code, out := ft.confirmEnv("full", "plans/demo/")
	if code != http.StatusConflict || out["code"] != "finish_worktree_unreadable" || len(ft.ff.closed) > 0 || len(ft.wm.removed) > 0 {
		t.Errorf("confirm = %d %v, closed %v", code, out, ft.ff.closed)
	}
	if c := ft.envConfirmOf(); c != nil {
		t.Errorf("still waits: %v", c)
	}
}

// It comes before the other tabs, which the user could confirm, and after
// what the agent has to do.
func TestFinishTreeRefusalUnreadable(t *testing.T) {
	plan := finishPlan{tree: finishTree{onPush: true, unreadable: true}, tabs: []finishTab{{ID: "w9:t2", Key: "k2", Name: "2"}}}
	in := jobFinishInput{RemoveWorktree: true}
	if err := finishTreeRefusal(plan, nil, in); err != errFinishWorktreeUnreadable {
		t.Errorf("with other tabs: %v", err)
	}
	plan.tree.dirty = true
	if err := finishTreeRefusal(plan, nil, in); err != errWorktreeDirty {
		t.Errorf("dirty: %v", err)
	}
}

// git skips a folder it cannot open with a warning and exits 0, and its
// status calls the worktree clean.
func TestFinishTreeUnreadableFolder(t *testing.T) {
	r := newFinishRepo(t)
	dir := lockedFolder(t, r)
	if f := r.mustRead(t); f.dirty || !f.unreadable || f.envFiles {
		t.Errorf("locked: %+v", f)
	}
	os.Chmod(dir, 0o700)
	if f := r.mustRead(t); f.unreadable || len(f.envLost) != 1 {
		t.Errorf("readable again: %+v", f)
	}
}

// A warning about something else, here the user's own ignore file, does not
// hold a finish back.
func TestFinishTreeOtherGitWarning(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens any file")
	}
	r := newFinishRepo(t)
	conf := t.TempDir()
	if err := os.Mkdir(filepath.Join(conf, "git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, "git", "ignore"), []byte("x\n"), 0); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", conf)
	logs := captureLog(t)
	if f := r.mustRead(t); f.unreadable || f.envFiles {
		t.Errorf("read: %+v", f)
	}
	if !strings.Contains(logs.String(), "unable to access") {
		t.Errorf("git did not warn:\n%s", logs)
	}
}

// git's list stopped by the limit it shares with the walk is git's timeout,
// though gitRunner's own is far away; a request that ended is not.
func TestFinishTreeListOutOfTime(t *testing.T) {
	r := newFinishRepo(t)
	t.Setenv("FINISH_GIT_SLOW", "--ignored")
	git := slowGit(t, 5*time.Second, time.Minute, time.Minute)
	read := func(ctx context.Context) error {
		_, err := readFinishTree(ctx, git, newTestRoots(), r.home, r.tree(), nil)
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := read(ctx); err == nil || errors.Is(err, errGitTimeout) {
		t.Errorf("request ended: %v", err)
	}
	defer func(d time.Duration) { finishWalkTimeout = d }(finishWalkTimeout)
	finishWalkTimeout = 100 * time.Millisecond
	if err := read(context.Background()); !errors.Is(err, errGitTimeout) {
		t.Errorf("shared limit: %v", err)
	}
}

// Out of time to look for a folder is git's timeout, not a folder nor none.
func TestUnreadableFolderOutOfTime(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	if found, err := unreadableFolder(ctx, t.TempDir()); found || !errors.Is(err, errGitTimeout) {
		t.Errorf("out of time: %v %v", found, err)
	}
}

// A folder gone meanwhile is not one that cannot be read.
func TestUnreadableFolderGone(t *testing.T) {
	if found, err := unreadableFolder(context.Background(), filepath.Join(t.TempDir(), "gone")); found || err != nil {
		t.Errorf("gone: %v %v", found, err)
	}
}
