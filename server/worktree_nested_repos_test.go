package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// nestedReposFixture is a linked worktree of a real repository on branch
// feat/x, shown by $wt, on Termote's own git backend.
func nestedReposFixture(t *testing.T) (x *gitWorktreeFixture, wt string) {
	t.Helper()
	x = newGitWorktreeFixture(t, true)
	wt = filepath.Join(tempDirReal(t), "wt")
	gitIn(t, x.repo, "worktree", "add", "-q", "-b", "feat/x", wt)
	x.f.add("$wt", wt)
	return x, wt
}

const nestedReposRoute = "/api/mux/worktrees/$wt/nested-repos"

// The repositories in ignored folders are named, a commit or none, a linked
// worktree of another branch included, and nothing inside one is; a remove
// that follows still deletes the lot.
func TestNestedReposNamed(t *testing.T) {
	x, wt := nestedReposFixture(t)
	writeEnv(t, x.repo, ".git/info/exclude", "plans/\n")
	writeEnv(t, wt, "plans/notes.txt", "x")
	status, code, body := x.do(t, "GET", nestedReposRoute, "")
	if status != 200 || fmt.Sprint(body) != "map[cut:false repos:[] total:0]" {
		t.Fatalf("none = %d %s %v", status, code, body)
	}

	nestedRepo(t, x.repo, wt, "plans/run/demo", true)
	nestedRepo(t, x.repo, wt, "plans/run/demo/inner", true)
	nestedRepo(t, x.repo, wt, "plans/empty", false)
	gitIn(t, x.repo, "worktree", "add", "-q", "-b", "side", filepath.Join(wt, "plans", "side"))
	status, code, body = x.do(t, "GET", nestedReposRoute, "")
	if status != 200 || fmt.Sprint(body["repos"]) != "[plans/empty/ plans/run/demo/ plans/side/]" || body["total"] != 3.0 || body["cut"] != false {
		t.Fatalf("named = %d %s %v", status, code, body)
	}

	// git calls the worktree clean: only the names above warn of them.
	del := fmt.Sprintf(`{"force":false,"path":%q,"branch":"feat/x"}`, wt)
	if status, code, _ := x.do(t, "DELETE", "/api/mux/worktrees/$wt", del); status != 200 {
		t.Fatalf("remove = %d %s", status, code)
	}
	if _, err := os.Stat(wt); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("checkout left: %v", err)
	}
}

// Herdr's worktrees are read the same way, from the folder it lists.
func TestNestedReposOnABackendWithItsOwnWorktrees(t *testing.T) {
	x, wt := nestedReposFixture(t)
	nestedRepo(t, x.repo, wt, "plans/demo", true)
	f := newWorktreeFake(x.repo)
	f.list.Worktrees[1].Path = wt
	h := newTestHandler(t, f)
	get := func(id string) (int, string) {
		rec := serve(h, apiRequest("GET", "/api/mux/worktrees/"+id+"/nested-repos", ""))
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	if status, body := get("w13"); status != 200 || body != `{"repos":["plans/demo/"],"total":1,"cut":false}` {
		t.Errorf("named = %d %s", status, body)
	}
	for id, want := range map[string]string{"wR": "not_linked", "w99": "not_linked", "bad%20id": errInvalidGroupID.code} {
		if status, body := get(id); status == 200 || !strings.Contains(body, `"code":"`+want+`"`) {
			t.Errorf("%s = %d %s, want %s", id, status, body, want)
		}
	}
	// A listed folder that is no linked worktree any more is an answer of
	// its own, never an empty list.
	for _, path := range []string{x.outer, x.repo, filepath.Join(wt, "gone")} {
		f.list.Worktrees[1].Path = path
		if status, body := get("w13"); status != 409 || !strings.Contains(body, `"code":"changed"`) {
			t.Errorf("%s = %d %s", path, status, body)
		}
	}
}

func TestNestedReposGuards(t *testing.T) {
	f := newWorktreeFake("/repo")
	h := newTestHandler(t, f)
	const route = "/api/mux/worktrees/w13/nested-repos"
	if rec := serve(h, apiRequest("POST", route, "{}")); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
	for name, mod := range map[string]func(*http.Request){
		"cross-site":     func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"none":           func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "none") },
		"foreign origin": func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
	} {
		req := apiRequest("GET", route, "")
		mod(req)
		if rec := serve(h, req); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if calls := f.recorded(); len(calls) != 0 {
		t.Errorf("backend called: %q", calls)
	}
	f.caps = false
	if rec := serve(h, apiRequest("GET", route, "")); rec.Code != 501 || codeOf(t, rec) != "unsupported" {
		t.Errorf("unsupported: %d %s", rec.Code, rec.Body)
	}
}

// A read that fails or runs out of time says so.
func TestNestedReposUnread(t *testing.T) {
	x, wt := nestedReposFixture(t)
	repo := mustRepoInfo(t, newTestRoots(), wt)

	slow := newTestRoots().git
	slow.timeout = time.Nanosecond
	if _, err := listNestedRepos(context.Background(), slow, repo); !errors.Is(err, errGitTimeout) {
		t.Errorf("slow git: %v", err)
	}
	// The remove's own check of the worktree still runs after it.
	if slow.backingOff(repo.Top) {
		t.Error("the worktree is backed off")
	}

	f := newWorktreeFake(x.repo)
	f.list.Worktrees[1].Path = wt
	a := &worktreeAPI{m: f, wm: f, git: slow, roots: newTestRoots()}
	h := http.NewServeMux()
	h.HandleFunc("/api/mux/worktrees/{id}/nested-repos", a.handleNestedRepos)
	get := func() (int, string) {
		rec := serve(h, apiRequest("GET", "/api/mux/worktrees/w13/nested-repos", ""))
		return rec.Code, codeOf(t, rec)
	}
	if status, code := get(); status != 503 || code != "busy" {
		t.Errorf("git timed out = %d %s", status, code)
	}
	a.git = newTestRoots().git
	a.git.bin = "termote-no-such-git"
	if status, code := get(); status != 500 || code != "worktree_failed" {
		t.Errorf("no git = %d %s", status, code)
	}
	a.roots = newTestRoots()
	a.roots.git.timeout = time.Nanosecond
	if status, code := get(); status != 503 || code != "busy" {
		t.Errorf("the worktree could not be looked up = %d %s", status, code)
	}
	f.err = errWorktreeNotGit
	if status, code := get(); status != 409 || code != "not_git" {
		t.Errorf("list refused = %d %s", status, code)
	}
	f.err = nil
	old := nestedReposTimeout
	nestedReposTimeout = 0
	t.Cleanup(func() { nestedReposTimeout = old })
	a.roots, a.git = newTestRoots(), newTestRoots().git
	if status, code := get(); status != 503 || code != "busy" {
		t.Errorf("out of time = %d %s", status, code)
	}
}

func TestNewNestedRepos(t *testing.T) {
	var many strings.Builder
	for i := range nestedReposShown + 5 {
		fmt.Fprintf(&many, "ig/%02d/\x00", i)
	}
	got := newNestedRepos([]byte(many.String()), false)
	if len(got.Repos) != nestedReposShown || got.Repos[0] != "ig/00/" || got.Total != nestedReposShown+5 || got.Cut {
		t.Errorf("many: %+v", got)
	}
	// A cut list drops its partial name and says so; a file is no repository.
	got = newNestedRepos([]byte("b/\x00a/\x00file\x00c/par"), true)
	if fmt.Sprint(got.Repos) != "[a/ b/]" || got.Total != 2 || !got.Cut {
		t.Errorf("cut: %+v", got)
	}
	if got = newNestedRepos(nil, false); got.Repos == nil || got.Total != 0 || got.Cut {
		t.Errorf("none: %+v", got)
	}
}
