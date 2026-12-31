package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// closedFixture is a linked worktree on branch feat/x that no group shows.
func closedFixture(t *testing.T) (x *gitWorktreeFixture, wt string) {
	t.Helper()
	x = newGitWorktreeFixture(t, true)
	wt = filepath.Join(tempDirReal(t), "wt")
	gitIn(t, x.repo, "worktree", "add", "-q", "-b", "feat/x", wt)
	return x, wt
}

func closedBody(path, branch string, force bool) string {
	return fmt.Sprintf(`{"force":%v,"path":%q,"branch":%q,"closed":true}`, force, path, branch)
}

const removeFromMain = "/api/mux/worktrees/$main"

// The list says which worktrees a remove with closed takes; the remove opens
// and closes no group and keeps the branch.
func TestRemoveClosedWorktree(t *testing.T) {
	x, wt := closedFixture(t)
	_, _, body := x.do(t, "GET", "/api/mux/worktrees?groupId=$main", "")
	var removable []string
	for _, w := range body["worktrees"].([]any) {
		if w := w.(map[string]any); w["removable"] == true {
			removable = append(removable, w["branch"].(string))
		}
	}
	if !slices.Equal(removable, []string{"feat/x"}) {
		t.Fatalf("removable = %q in %v", removable, body)
	}
	if status, code, _ := x.do(t, "DELETE", removeFromMain, closedBody(wt, "feat/x", false)); status != 200 {
		t.Fatalf("remove = %d %s", status, code)
	}
	if exists(wt) {
		t.Error("checkout left")
	}
	if calls := x.f.took(); len(calls) != 0 {
		t.Errorf("groups changed: %q", calls)
	}
	gitIn(t, x.repo, "rev-parse", "--verify", "refs/heads/feat/x")
}

// What was confirmed is all that goes: never the main checkout, a folder
// git does not list, another branch, or one opened since.
func TestRemoveClosedWorktreeRefusals(t *testing.T) {
	x, wt := closedFixture(t)
	refused := func(name, body string, want string) {
		t.Helper()
		if status, code, _ := x.do(t, "DELETE", removeFromMain, body); status != 409 || code != want {
			t.Errorf("%s = %d %s, want %s", name, status, code, want)
		}
		if !exists(wt) || !exists(x.repo) || !exists(x.outer) {
			t.Fatalf("%s: a folder was deleted", name)
		}
	}
	refused("main checkout", closedBody(x.repo, "main", true), "not_linked")
	refused("outside git", closedBody(x.outer, "feat/x", true), "changed")
	refused("other branch", closedBody(wt, "feat/y", true), "changed")
	// Without closed, the group named shows the main checkout.
	refused("not said closed", fmt.Sprintf(`{"force":true,"path":%q,"branch":"feat/x"}`, wt), "not_linked")

	writeEnv(t, wt, "new.txt", "mine")
	refused("dirty", closedBody(wt, "feat/x", false), "dirty")

	x.f.add("$wt", wt)
	refused("opened since", closedBody(wt, "feat/x", true), "changed")
	if err := x.f.CloseGroup(t.Context(), "$wt"); err != nil {
		t.Fatal(err)
	}

	// A second pane of the main checkout's group works in a folder of it:
	// no group shows the worktree, and force does not help.
	sub := filepath.Join(wt, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	x.f.mu.Lock()
	tab := &x.f.groups[0].Tabs[0]
	before := *tab
	tab.Panes = append(slices.Clone(tab.Panes), groupIn("$2", sub).Tabs[0].Panes...)
	x.f.mu.Unlock()
	refused("a pane in it", closedBody(wt, "feat/x", true), "worktree_occupied")
	x.f.mu.Lock()
	x.f.groups[0].Tabs[0] = before
	x.f.groups[0].Tabs[0].Processes = []ProcessInfo{{Name: "zsh", Cwd: x.repo}, {Name: "zsh", Cwd: wt}}
	x.f.mu.Unlock()
	refused("a process in it", closedBody(wt, "feat/x", true), "worktree_occupied")
	x.f.mu.Lock()
	x.f.groups[0].Tabs[0] = before
	x.f.mu.Unlock()

	gitIn(t, x.repo, "worktree", "lock", wt)
	if status, _, _ := x.do(t, "DELETE", removeFromMain, closedBody(wt, "feat/x", true)); status != 500 || !exists(wt) {
		t.Errorf("locked = %d", status)
	}
	gitIn(t, x.repo, "worktree", "unlock", wt)

	if status, code, _ := x.do(t, "DELETE", removeFromMain, closedBody(wt, "feat/x", true)); status != 200 || exists(wt) {
		t.Errorf("forced = %d %s", status, code)
	}
}

// The repositories in its ignored folders are named by its branch.
func TestNestedReposOfClosedWorktree(t *testing.T) {
	x, wt := closedFixture(t)
	nestedRepo(t, x.repo, wt, "plans/demo", true)
	const route = "/api/mux/worktrees/$main/nested-repos"
	if status, code, body := x.do(t, "GET", route+"?closed=feat/x", ""); status != 200 || fmt.Sprint(body["repos"]) != "[plans/demo/]" {
		t.Errorf("named = %d %s %v", status, code, body)
	}
	for query, want := range map[string]string{"": "not_linked", "?closed=main": "changed", "?closed=nope": "changed", "?closed=-x": "invalid_name"} {
		if status, code, _ := x.do(t, "GET", route+query, ""); status == 200 || code != want {
			t.Errorf("%q = %d %s, want %s", query, status, code, want)
		}
	}
	same := Worktree{Path: "/a", Branch: "b", Linked: true, Openable: true}
	other := same
	other.Path = "/c"
	if _, err := closedOnBranch(WorktreeList{Worktrees: []Worktree{same, other}}, "b"); err != errWorktreeAmbiguous {
		t.Errorf("two on one branch: %v", err)
	}
}

// Its teardown runs first, but not under a pane still working there; and a
// view-only client is never told a worktree can be removed.
func TestRemoveClosedWorktreeTeardown(t *testing.T) {
	h := newSetupHarness(t)
	closed := filepath.Join(tempDirReal(t), "closed")
	gitIn(t, h.repo, "worktree", "add", "-q", "-b", "feat/closed", closed)
	h.f.list.Worktrees = append(h.f.list.Worktrees, Worktree{Path: closed, Branch: "feat/closed", Linked: true, Openable: true})
	h.put(worktreeSetupConfig{Teardown: []string{"exit 7"}}, "")

	if _, _, rec := h.do("full", "GET", "/api/mux/worktrees?groupId=wR", nil); !strings.Contains(rec.Body.String(), `"removable":true`) {
		t.Errorf("full list = %s", rec.Body)
	}
	if _, _, rec := h.do("view", "GET", "/api/mux/worktrees?groupId=wR", nil); strings.Contains(rec.Body.String(), "removable") {
		t.Errorf("view-only list = %s", rec.Body)
	}
	body := map[string]any{"force": false, "path": closed, "branch": "feat/closed", "closed": true}
	if code, _, _ := h.do("view", "DELETE", "/api/mux/worktrees/wR", body); code != 403 {
		t.Errorf("view-only remove = %d", code)
	}
	h.f.fakeMux.snap = Snapshot{Groups: []Group{groupIn("wR", closed)}}
	if code, out, _ := h.do("full", "DELETE", "/api/mux/worktrees/wR", body); code != 409 || out["code"] != "worktree_occupied" {
		t.Errorf("occupied = %d %v", code, out)
	}
	if ref := h.setup.latestRef(closed, "teardown"); ref != nil {
		t.Errorf("a teardown ran under the pane: %+v", ref)
	}
	h.f.fakeMux.snap = Snapshot{}
	code, out, _ := h.do("full", "DELETE", "/api/mux/worktrees/wR", body)
	td, _ := out["teardown"].(map[string]any)
	if code != 200 || td == nil || td["exit"] != float64(7) || exists(closed) {
		t.Errorf("remove = %d %v", code, out)
	}
	for _, c := range h.f.recorded() {
		if c != "list wR" {
			t.Errorf("the backend was asked to %q", c)
		}
	}
}

// tmux: the folders are read now; a read that fails or misses a pane removes
// nothing, whatever the snapshot kept from before.
func TestNotOccupiedTmux(t *testing.T) {
	tree := t.TempDir()
	in := tmuxPaneLine("$0", "0", "1", "0", "sh", tree)
	out := tmuxPaneLine("$0", "0", "0", "1", "sh", "/")
	lost := tmuxPaneLine("$0", "0", "1", "0", "sh", "")
	for name, c := range map[string]struct {
		panes, ids fakeTmuxReply
		occupied   bool
		fails      bool
	}{
		"elsewhere":      {panes: fakeTmuxReply{out: out}, ids: fakeTmuxReply{out: "%0:0\n"}},
		"in it":          {panes: fakeTmuxReply{out: out + in}, ids: fakeTmuxReply{out: "%0:0\n%1:0\n"}, occupied: true},
		"a pane missing": {panes: fakeTmuxReply{out: out}, ids: fakeTmuxReply{out: "%0:0\n%1:0\n"}, fails: true},
		"no pane":        {fails: true},
		"unknown folder": {panes: fakeTmuxReply{out: out + lost}, ids: fakeTmuxReply{out: "%0:0\n%1:0\n"}, fails: true},
		"a dead pane":    {panes: fakeTmuxReply{out: out + lost}, ids: fakeTmuxReply{out: "%0:0\n%1:1\n"}},
		"read fails":     {panes: fakeTmuxReply{stderr: "boom", code: 1}, ids: fakeTmuxReply{out: "%0:0\n"}, fails: true},
		"count fails":    {panes: fakeTmuxReply{out: out}, ids: fakeTmuxReply{stderr: "boom", code: 1}, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			useFakeTmuxScript(t, map[string]fakeTmuxReply{"-u list-panes": c.panes, "list-panes -a": c.ids})
			err := (&worktreeAPI{m: tmuxMux{}}).notOccupied(context.Background(), tree)
			if got := errors.Is(err, errWorktreeOccupied); got != c.occupied || (err != nil) != (c.occupied || c.fails) {
				t.Errorf("err = %v", err)
			}
		})
	}
}
