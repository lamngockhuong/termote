//go:build !windows

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// failingGit is a git that runs the real one, except that a command whose
// arguments hold the word in $FINISH_GIT_FAIL exits 2, and one holding the
// word in $FINISH_GIT_JUNK prints junk.
func failingGit(t *testing.T) *gitRunner {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	script := filepath.Join(t.TempDir(), "git")
	body := "#!/bin/sh\nfor a in \"$@\"; do\n" +
		"  [ -n \"$FINISH_GIT_FAIL\" ] && [ \"$a\" = \"$FINISH_GIT_FAIL\" ] && exit 2\n" +
		"  [ -n \"$FINISH_GIT_JUNK\" ] && [ \"$a\" = \"$FINISH_GIT_JUNK\" ] && { echo junk; exit 0; }\n" +
		"done\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	g := newGitRunner()
	g.bin = script
	return g
}

func TestFinishTreeGitErrors(t *testing.T) {
	r := newFinishRepo(t)
	gitIn(t, r.wt, "push", "-q", "-u", "origin", "feat")
	git := failingGit(t)
	ctx := context.Background()
	for _, c := range []struct{ env, word string }{
		{"FINISH_GIT_FAIL", "rev-parse"},
		{"FINISH_GIT_JUNK", "rev-parse"},
		{"FINISH_GIT_FAIL", "--stage"},
		{"FINISH_GIT_FAIL", "show-ref"},
		{"FINISH_GIT_FAIL", "merge-base"},
		{"FINISH_GIT_FAIL", "--ignored"},
	} {
		t.Run(c.env+"="+c.word, func(t *testing.T) {
			t.Setenv(c.env, c.word)
			if f, err := readFinishTree(ctx, git, newTestRoots(), r.home, r.tree(), nil); err == nil {
				t.Errorf("read: %+v", f)
			}
		})
	}
	// The repository's own resolve running out of time is an error too.
	slow := newGitRunner()
	slow.timeout = 1
	if f, err := readFinishTree(ctx, git, newRootResolver(slow), r.home, r.tree(), nil); err == nil {
		t.Errorf("resolve: %+v", f)
	}
}

// readWithLinks reads the worktree with items as its setup's symlink list.
func (r finishRepo) readWithLinks(t *testing.T, items ...string) finishTree {
	t.Helper()
	rr := newTestRoots()
	f, err := readFinishTree(context.Background(), rr.git, rr, r.home, r.tree(), func(string) []string { return items })
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A symlink the setup made to the main checkout's folder, whose name the
// repository ignores as a folder only (deps/): git lists it as untracked,
// yet the finish neither counts it as dirty nor loses anything by
// unlinking it before the remove.
func TestFinishTreeSetupLinkNotDirty(t *testing.T) {
	r := newFinishRepo(t)
	if err := os.WriteFile(filepath.Join(r.main, ".gitignore"), []byte(".env*\ndeps/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, r.main, "commit", "-q", "-am", "ignore deps")
	gitIn(t, r.wt, "merge", "-q", "main")
	if err := os.MkdirAll(filepath.Join(r.main, "deps", "pkg"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.main, "deps", "pkg", "index.js"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if res := linkSetupItems(r.main, r.wt, []string{"deps"}, &b); len(res) != 1 || res[0].State != "linked" {
		t.Fatalf("link: %+v", res)
	}
	if st := gitOut(t, r.wt, "status", "--porcelain"); st != "?? deps" {
		t.Fatalf("git status = %q, want the link untracked", st)
	}

	// Without the setup's list, or with another item, the link is dirt.
	if f := r.mustRead(t); !f.dirty {
		t.Errorf("no setup list: %+v", f)
	}
	if f := r.readWithLinks(t, "other"); !f.dirty || len(f.links) != 0 {
		t.Errorf("another item: %+v", f)
	}
	f := r.readWithLinks(t, "deps", "other")
	if f.dirty || !slices.Equal(f.links, []string{"deps"}) {
		t.Fatalf("setup link: %+v", f)
	}

	// Any other change is dirty still.
	if err := os.WriteFile(filepath.Join(r.wt, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if f := r.readWithLinks(t, "deps"); !f.dirty {
		t.Errorf("new file beside the link: %+v", f)
	}
	os.Remove(filepath.Join(r.wt, "new.txt"))

	unlinkSetupLinks(r.main, r.wt, f.links)
	if _, err := os.Lstat(filepath.Join(r.wt, "deps")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("link still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.main, "deps", "pkg", "index.js")); err != nil {
		t.Fatalf("the main checkout's folder went with the link: %v", err)
	}
	if f := r.mustRead(t); f.dirty {
		t.Errorf("after the unlink: %+v", f)
	}
}

// A link at the setup's name that leads anywhere but the main checkout's
// own item is the worktree's, so it is dirty and stays.
func TestFinishTreeForeignLinkDirty(t *testing.T) {
	r := newFinishRepo(t)
	for _, d := range []string{filepath.Join(r.main, "deps"), filepath.Join(r.home, "elsewhere")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(r.home, "elsewhere"), filepath.Join(r.wt, "deps")); err != nil {
		t.Fatal(err)
	}
	f := r.readWithLinks(t, "deps")
	if !f.dirty || len(f.links) != 0 {
		t.Fatalf("foreign link: %+v", f)
	}
	unlinkSetupLinks(r.main, r.wt, []string{"deps"})
	if _, err := os.Lstat(filepath.Join(r.wt, "deps")); err != nil {
		t.Errorf("foreign link removed: %v", err)
	}

	// A real folder at the name is the worktree's own too.
	os.Remove(filepath.Join(r.wt, "deps"))
	if err := os.MkdirAll(filepath.Join(r.wt, "deps"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.wt, "deps", "a"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if f := r.readWithLinks(t, "deps"); !f.dirty || len(f.links) != 0 {
		t.Errorf("real folder: %+v", f)
	}
}

// The finish of a worktree whose setup linked an ignored folder: the link
// is gone before the backend's remove runs (Herdr's own check would
// refuse it as dirty), and the main checkout's folder stays.
func TestJobFinishAfterSetupLink(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	setup := testSetup(t)
	ft.agent.setup = setup
	key, _ := worktreeSetupKey(ft.repo.main)
	if _, err := setup.store.put(key, worktreeSetupConfig{Symlink: []string{"deps"}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(ft.repo.main, "deps", "a.js")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rs := linkSetupItems(ft.repo.main, ft.repo.wt, []string{"deps"}, io.Discard); rs[0].State != "linked" {
		t.Fatalf("link = %+v", rs[0])
	}
	if st := gitOut(t, ft.repo.wt, "status", "--porcelain"); st != "?? deps" {
		t.Fatalf("git status = %q", st)
	}
	var atRemove string
	ft.wm.onRemove = func() { atRemove = gitOut(t, ft.repo.wt, "status", "--porcelain") }
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true})
	if code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Fatalf("finish = %d %v", code, out)
	}
	if atRemove != "" {
		t.Errorf("status at the remove = %q, want clean", atRemove)
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("the main checkout's folder: %v", err)
	}
}

// The PWA's remove without force, on the git backend: a link the setup
// made is no dirt, and goes (its target stays); beside any other change it
// stays, and the remove is refused as dirty.
func TestRemoveWorktreeDropsSetupLinks(t *testing.T) {
	repo := worktreeRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, "deps", "pkg"), 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(repo, "deps", "pkg", "index.js")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(tempDirReal(t), "worktrees")
	f := &gitWorktreeFake{fakeMux: &fakeMux{}}
	f.add("$main", repo)
	rr := newTestRoots()
	gm := &gitWorktreeMux{m: f, git: rr.git, roots: rr, nest: newGitNester(rr), base: base, validName: nameCheck(true)}
	setup := testSetup(t)
	key, _ := worktreeSetupKey(repo)
	if _, err := setup.store.put(key, worktreeSetupConfig{Symlink: []string{"deps"}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	h := http.NewServeMux()
	registerWorktreeRoutes(h, f, gm, rr, hostAllowlist{}, newWorktreeSlot(), setup)
	create := func(branch string) (string, string) {
		rec := serve(h, apiRequest("POST", "/api/mux/worktrees", `{"groupId":"$main","branch":"`+branch+`"}`))
		body := decodeBody(t, rec)
		if rec.Code != 200 {
			t.Fatalf("create %s = %d %v", branch, rec.Code, body)
		}
		run, _ := body["setup"].(map[string]any)
		if run == nil {
			t.Fatalf("create %s: no setup run %v", branch, body)
		}
		setup.runs.wait(context.Background(), run["runId"].(string))
		path := filepath.Join(base, filepath.Base(repo), branch)
		if fi, err := os.Lstat(filepath.Join(path, "deps")); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
			t.Fatalf("create %s: no link (%v)", branch, err)
		}
		return body["id"].(string), path
	}
	remove := func(id, path, branch string) (int, map[string]any) {
		rec := serve(h, apiRequest("DELETE", "/api/mux/worktrees/"+id, `{"force":false,"path":"`+path+`","branch":"`+branch+`"}`))
		return rec.Code, decodeBody(t, rec)
	}

	id, path := create("one")
	if code, body := remove(id, path, "one"); code != 200 {
		t.Fatalf("remove with the link only = %d %v", code, body)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("worktree still there: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("the main checkout's folder: %v", err)
	}

	id, path = create("two")
	if err := os.WriteFile(filepath.Join(path, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, body := remove(id, path, "two"); code != http.StatusConflict || body["code"] != "dirty" {
		t.Fatalf("remove with another change = %d %v", code, body)
	}
	if fi, err := os.Lstat(filepath.Join(path, "deps")); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("the link went with a refused remove: %v", err)
	}
}
