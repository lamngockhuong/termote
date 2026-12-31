package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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

// git skips a folder it cannot open and still exits 0: what it did list is
// named, and the answer says there may be more, never git's own words.
func TestNestedReposUnreadableFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("every folder can be read")
	}
	x, wt := nestedReposFixture(t)
	nestedRepo(t, x.repo, wt, "plans/locked/demo", true)
	locked := filepath.Join(wt, "plans", "locked")
	get := func() string {
		t.Helper()
		rec := serve(x.h, apiRequest("GET", nestedReposRoute, ""))
		if rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return strings.TrimSpace(rec.Body.String())
	}
	if got := get(); got != `{"repos":["plans/locked/demo/"],"total":1,"cut":false}` {
		t.Errorf("readable: %s", got)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o700) })
	if got := get(); got != `{"repos":[],"total":0,"cut":true}` {
		t.Errorf("unreadable: %s", got)
	}
	nestedRepo(t, x.repo, wt, "plans/open", false)
	if got := get(); got != `{"repos":["plans/open/"],"total":1,"cut":true}` {
		t.Errorf("one unreadable: %s", got)
	}
}

// The bound holds over the lookups shared with other callers, which go on
// for them after this caller gave up.
func TestNestedReposTimeoutLeavesSharedLookups(t *testing.T) {
	x, wt := nestedReposFixture(t)
	f := newWorktreeFake(x.repo)
	f.list.Worktrees[1].Path = wt
	rr := newTestRoots()
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	rr.git.checkRoot = func(string) error {
		once.Do(func() { close(entered) })
		<-release
		return nil
	}
	a := &worktreeAPI{m: f, wm: f, git: rr.git, roots: rr}
	ctx, cancel := context.WithCancel(context.Background())
	gaveUp := make(chan error, 1)
	go func() {
		_, err := a.waitNestedRepos(ctx, "w13", "")
		gaveUp <- err
	}()
	<-entered
	cancel()
	select {
	case err := <-gaveUp:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("gave up with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting for the shared lookup")
	}
	// Another caller of the same lookup gets its answer.
	other := make(chan error, 1)
	go func() {
		root, err := rr.resolve(context.Background(), wt)
		if err == nil && !root.IsRepo {
			err = errors.New("no repository")
		}
		other <- err
	}()
	close(release)
	if err := <-other; err != nil {
		t.Errorf("the other caller: %v", err)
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
