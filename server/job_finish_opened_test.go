package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// openedFinishTest is newFinishTest with a worktree the job did not make
// (git worktree add, opened by the start), with work in it that only it
// holds: a commit never pushed, a changed file and one git does not track.
func openedFinishTest(t *testing.T) *finishTest {
	t.Helper()
	ft := newFinishTest(t, true)
	ft.set(func(j *job) { j.Worktree.Made = false })
	for name, text := range map[string]string{".gitignore": "changed\n", "new.txt": "mine\n"} {
		if err := os.WriteFile(filepath.Join(ft.repo.wt, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return ft
}

// worktreeKept checks that nothing of the worktree went: its folder, its
// uncommitted files, its place in git's list and its branch.
func (ft *finishTest) worktreeKept() {
	ft.t.Helper()
	for name, text := range map[string]string{".gitignore": "changed\n", "new.txt": "mine\n"} {
		if b, err := os.ReadFile(filepath.Join(ft.repo.wt, name)); err != nil || string(b) != text {
			ft.t.Errorf("%s = %q, %v", name, b, err)
		}
	}
	if got := gitOut(ft.t, ft.repo.wt, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat" {
		ft.t.Errorf("worktree on %q", got)
	}
	if got := gitOut(ft.t, ft.repo.main, "rev-parse", "refs/heads/feat"); got != ft.head {
		ft.t.Errorf("branch at %s, want %s", got, ft.head)
	}
	if len(ft.wm.removed) > 0 {
		ft.t.Errorf("removed %v", ft.wm.removed)
	}
}

// A worktree the job did not make: --close alone closes its last tab, its
// workspace with it, and leaves the worktree as it was. A remove is refused
// still.
func TestJobFinishOpenedWorktreeLastTab(t *testing.T) {
	for name, herdr := range map[string]bool{"git worktrees": false, "Herdr": true} {
		t.Run(name, func(t *testing.T) {
			ft := openedFinishTest(t)
			if herdr {
				ft.agent.m = finishHerdr{ft.ff, ft.wm}
			}
			ft.refused("remove", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_worktree_not_made")
			ft.refused("remove alone", map[string]any{"removeWorktree": true}, http.StatusConflict, "finish_worktree_not_made")
			code, out := ft.finish(map[string]any{"close": true})
			if code != http.StatusOK || out["closed"] != true || out["worktreeRemoved"] != false || out["worktreeLeft"] != true || out["branch"] != "" {
				t.Fatalf("finish = %d %v", code, out)
			}
			if len(ft.ff.closed) != 1 || ft.ff.closed[0] != "w9:t1@k9" || groupIndex(ft.f.snap.Groups, "w9") >= 0 {
				t.Errorf("closed %v, groups %+v", ft.ff.closed, ft.f.snap.Groups)
			}
			ft.worktreeKept()
			if j := ft.job(); j.State != "done" || lastEvent(j).Text != "tab closed" {
				t.Errorf("job %+v", j)
			}
		})
	}
}

// Every other check of a finish holds for that close.
func TestJobFinishOpenedWorktreeKeepsChecks(t *testing.T) {
	only := map[string]any{"close": true}
	agent := func(ft *finishTest) *Pane { return &ft.f.snap.Groups[1].Tabs[0].Panes[0] }
	for _, c := range []struct {
		name  string
		setup func(ft *finishTest)
		code  string
	}{
		{"not mine", func(ft *finishTest) { ft.set(func(j *job) { j.CreatedBy, j.StartedBy = "pwa", "" }) }, "finish_not_mine"},
		{"active", func(ft *finishTest) { ft.set(func(j *job) { j.State = "active" }) }, "finish_job_active"},
		{"unread", func(ft *finishTest) { ft.appendTranscript(laterTurn) }, "finish_unread"},
		{"working", func(ft *finishTest) { agent(ft).Agent = &AgentInfo{Name: "claude", Status: "working"} }, "finish_agent_working"},
		{"busy tab", func(ft *finishTest) {
			tab := &ft.f.snap.Groups[1].Tabs[0]
			tab.Panes = append(tab.Panes, Pane{ID: "w9:sh"})
			ft.ff.busy["w9:sh"] = true
		}, "finish_tab_busy"},
		{"shell runs a program", func(ft *finishTest) {
			agent(ft).Agent = nil
			ft.ff.busy["w9:pa"] = true
		}, "finish_tab_busy"},
		{"self in the tab", func(ft *finishTest) {
			tab := &ft.f.snap.Groups[1].Tabs[0]
			tab.Panes = append(tab.Panes, ft.f.snap.Groups[0].Tabs[0].Panes[0])
			ft.f.snap.Groups[0].Tabs[0].Panes = nil
		}, "finish_self"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ft := openedFinishTest(t)
			ft.f.mu.Lock()
			c.setup(ft)
			ft.f.mu.Unlock()
			status := http.StatusConflict
			if c.code == "finish_not_mine" {
				status = http.StatusForbidden
			}
			ft.refused(c.name, only, status, c.code)
			ft.worktreeKept()
		})
	}
}

// Herdr asks to confirm the close: it is never confirmed for the user, and
// nothing changes.
func TestJobFinishOpenedWorktreeConfirm(t *testing.T) {
	ft := openedFinishTest(t)
	ft.ff.closeErr = errTabConfirmRequired
	if code, out := ft.finish(map[string]any{"close": true}); code != http.StatusConflict || out["code"] != "tab_confirm_required" {
		t.Errorf("finish = %d %v", code, out)
	}
	if j := ft.job(); j.State != "review" {
		t.Errorf("state %s", j.State)
	}
	ft.worktreeKept()
}

// A finish that removed the worktree the job made takes its mark: a finish
// again closes and removes nothing.
func TestJobFinishCloseAfterRemove(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	if code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true}); code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Fatalf("finish = %d %v", code, out)
	}
	if ft.job().Worktree.Made {
		t.Fatal("the job still says it made the worktree")
	}
	if code, out := ft.finish(map[string]any{"close": true}); code != http.StatusOK || out["alreadyClosed"] != true || out["closed"] != false || out["worktreeLeft"] != false {
		t.Errorf("again = %d %v", code, out)
	}
	if len(ft.ff.closed) > 0 || len(ft.wm.removed) != 1 {
		t.Errorf("closed %v, removed %v", ft.ff.closed, ft.wm.removed)
	}
}

// Not the last tab, or a worktree gone from the disk: nothing is said to
// stay.
func TestJobFinishOpenedWorktreeNotLeft(t *testing.T) {
	for name, change := range map[string]func(ft *finishTest){
		"another tab": func(ft *finishTest) {
			g := &ft.f.snap.Groups[1]
			g.Tabs = append(g.Tabs, Tab{ID: "w9:t2", Key: "k92", Panes: []Pane{{ID: "w9:sh"}}})
		},
		"folder gone": func(ft *finishTest) { ft.ff.onClose = func() { os.RemoveAll(ft.repo.wt) } },
	} {
		t.Run(name, func(t *testing.T) {
			ft := openedFinishTest(t)
			ft.f.mu.Lock()
			change(ft)
			ft.f.mu.Unlock()
			if code, out := ft.finish(map[string]any{"close": true}); code != http.StatusOK || out["closed"] != true || out["worktreeLeft"] != false {
				t.Errorf("finish = %d %v", code, out)
			}
		})
	}
}

// Job A made the worktree, job B opened it again: B closes its last tab and
// leaves it, uncommitted files included, and A still removes it, with every
// check a remove has.
func TestJobFinishWorktreeOfAnotherJob(t *testing.T) {
	for name, herdr := range map[string]bool{"git worktrees": false, "Herdr": true} {
		t.Run(name, func(t *testing.T) {
			ft := newFinishTest(t, true)
			if herdr {
				ft.agent.m = finishHerdr{ft.ff, ft.wm}
			}
			a := ft.id
			// A's agent ran in a workspace of the worktree closed since.
			ft.set(func(j *job) {
				agent, tree := *j.Agent, *j.Worktree
				agent.Key, agent.GroupID, tree.GroupID = "w8:pa", "w8", "w8"
				j.Agent, j.Worktree = &agent, &tree
			})
			b := ft.create(map[string]any{"title": "Follow-up", "pane": "w9:pa", "createdBy": "w1:self",
				"worktree": map[string]any{"source": "w1", "branch": "feat"}})["id"].(string)
			ft.id = b
			ft.set(func(j *job) { j.State = "review" })
			if ft.job().Worktree.Made {
				t.Fatal("B says it made the worktree")
			}
			ft.push()
			draft := filepath.Join(ft.repo.wt, "new.txt")
			if err := os.WriteFile(draft, []byte("mine"), 0o600); err != nil {
				t.Fatal(err)
			}
			both := map[string]any{"close": true, "removeWorktree": true}

			// While B's workspace is open, A cannot remove it under B.
			ft.id = a
			ft.refused("A before B", both, http.StatusConflict, "finish_worktree_shared")
			ft.id = b
			if code, out := ft.finish(map[string]any{"close": true}); code != http.StatusOK || out["closed"] != true || out["worktreeLeft"] != true {
				t.Fatalf("B = %d %v", code, out)
			}
			if got, err := os.ReadFile(draft); err != nil || string(got) != "mine" || len(ft.wm.removed) > 0 {
				t.Fatalf("after B: %q %v, removed %v", got, err, ft.wm.removed)
			}

			ft.id = a
			if code, out := ft.finish(both); code != http.StatusConflict || out["code"] != "dirty" {
				t.Errorf("A with an uncommitted file = %d %v", code, out)
			}
			if err := os.Remove(draft); err != nil {
				t.Fatal(err)
			}
			code, out := ft.finish(both)
			if code != http.StatusOK || out["alreadyClosed"] != true || out["worktreeRemoved"] != true || out["worktreeLeft"] != false {
				t.Fatalf("A = %d %v", code, out)
			}
			if _, err := os.Stat(ft.repo.wt); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("worktree still there: %v", err)
			}
			if j := ft.job(); j.State != "done" || j.Worktree.Made {
				t.Errorf("job A %+v", j)
			}
		})
	}
}

// Finish and clean up in the PWA for a job in a worktree it did not make,
// or one from before Termote kept track: only the tab is offered, and its
// last one closes with the worktree left as it was.
func TestJobFinishUserOpenedWorktree(t *testing.T) {
	ft := openedFinishTest(t)
	c := ft.cleanup("full")
	if tab, _ := c["tab"].(map[string]any); tab["key"] != "k9" || c["worktree"] != nil {
		t.Errorf("cleanup %v", c)
	}
	body := map[string]any{"close": true, "agent": true, "readTs": shownTS}
	if code, out := ft.finishUser("full", body); code != http.StatusOK || out["closed"] != true || out["worktreeRemoved"] != false {
		t.Fatalf("finish = %d %v", code, out)
	}
	ft.worktreeKept()
	// One the job made is offered with it, and its tab never closes alone.
	ft = newFinishTest(t, true)
	if c := ft.cleanup("full"); c["worktree"] != true {
		t.Errorf("cleanup of a worktree it made %v", c)
	}
	ft.userRefused("close alone", body, http.StatusBadRequest, "finish_needs_remove")
}

// Job A made the worktree and job B opened it: the user closes B's tab in
// the PWA, A finished or not, with the worktree left as it was, and A's own
// finish still removes it.
func TestJobFinishUserWorktreeOfAnotherJob(t *testing.T) {
	for _, state := range []string{"done", "active"} {
		t.Run(state, func(t *testing.T) {
			ft := openedFinishTest(t)
			tree := *ft.job().Worktree
			tree.Made = true
			made, err := ft.agent.jobs.create(job{Title: "First", State: state, CreatedBy: "w1:self", Worktree: &tree})
			if err != nil {
				t.Fatal(err)
			}
			c := ft.cleanup("full")
			if tab, _ := c["tab"].(map[string]any); tab["key"] != "k9" || c["worktree"] != nil || c["worktreeLeft"] != true {
				t.Fatalf("cleanup %v", c)
			}
			only := map[string]any{"close": true, "agent": true, "readTs": shownTS}
			both := map[string]any{"close": true, "removeWorktree": true, "agent": true, "readTs": shownTS}
			ft.userRefused("remove", both, http.StatusConflict, "finish_other_job")
			// One that made it too never has its tab closed alone.
			ft.set(func(j *job) { j.Worktree.Made = true })
			if c := ft.cleanup("full"); c != nil {
				t.Errorf("offered with two makers: %v", c)
			}
			ft.userRefused("two makers", only, http.StatusConflict, "finish_other_job")
			ft.set(func(j *job) { j.Worktree.Made = false })

			if code, out := ft.finishUser("full", only); code != http.StatusOK || out["closed"] != true || out["worktreeLeft"] != true || out["worktreeRemoved"] != false {
				t.Fatalf("B = %d %v", code, out)
			}
			ft.worktreeKept()
			if j := ft.job(); j.State != "done" {
				t.Errorf("job B %s", j.State)
			}
			// Nothing of B's is left to offer: the worktree is not its own.
			if c := ft.cleanup("full"); c != nil {
				t.Errorf("offered again: %v", c)
			}

			ft.id = made.ID
			ft.set(func(j *job) { j.State = "review" })
			gitOut(t, ft.repo.wt, "checkout", "--", ".gitignore")
			if err := os.Remove(filepath.Join(ft.repo.wt, "new.txt")); err != nil {
				t.Fatal(err)
			}
			ft.push()
			if c := ft.cleanup("full"); c["worktree"] != true {
				t.Errorf("A's cleanup %v", c)
			}
			if code, out := ft.finishUser("full", map[string]any{"removeWorktree": true}); code != http.StatusOK || out["worktreeRemoved"] != true {
				t.Fatalf("A = %d %v", code, out)
			}
			if _, err := os.Stat(ft.repo.wt); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("worktree still there: %v", err)
			}
		})
	}
}

// A second task given to B's agent holds its tab, whoever made the worktree;
// a worktree gone from the disk is not said to stay.
func TestJobFinishUserOpenedWorktreeSameAgent(t *testing.T) {
	ft := openedFinishTest(t)
	o, err := ft.agent.jobs.create(job{Title: "Next", State: "active", CreatedBy: "w1:self", Agent: ft.job().Agent})
	if err != nil {
		t.Fatal(err)
	}
	if c := ft.cleanup("full"); c != nil {
		t.Errorf("offered: %v", c)
	}
	ft.userRefused("same agent", map[string]any{"close": true, "agent": true, "readTs": shownTS}, http.StatusConflict, "finish_other_job")
	ft.worktreeKept()
	if _, err := ft.agent.jobs.update(o.ID, "", func(j *job) error { j.State = "done"; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(ft.repo.wt); err != nil {
		t.Fatal(err)
	}
	if c := ft.cleanup("full"); c["tab"] == nil || c["worktreeLeft"] != nil {
		t.Errorf("cleanup without the folder %v", c)
	}
}
