package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// waitCase puts the workspaces of c open and checks what job id waits for.
type waitCase struct {
	name   string
	groups []Group
	want   any
}

func (jt *jobsTest) checkWaits(id string, cases []waitCase) {
	jt.t.Helper()
	for _, c := range cases {
		jt.setGroups(c.groups...)
		jt.snapshot()
		// The nester reads a folder in the background: until it has, nothing
		// is said to be closed or elsewhere.
		deadline := time.Now().Add(5 * time.Second)
		snap, _ := jt.agent.activity.lastSnapshot()
		for jt.agent.groupRepos(snap, true); !jt.agent.foldersRead(snap.Groups); {
			if time.Now().After(deadline) {
				jt.t.Fatal("the nester did not read the folders")
			}
			time.Sleep(5 * time.Millisecond)
		}
		v := jt.runViewIn(id)
		if v["waits"] != c.want {
			jt.t.Errorf("%s: waits %v, want %v (%v)", c.name, v["waits"], c.want, v)
		}
		// What is said is what the dispatcher does.
		if _, _, ok := jt.agent.nextDispatch(snap); ok != (c.want == nil) {
			jt.t.Errorf("%s: picked %v", c.name, ok)
		}
	}
}

// twoFolders is workspace id with a pane in each of two folders of /src/app.
func twoFolders(id string) Group {
	g := repoGroup(id, "/src/app")
	g.Tabs = append(g.Tabs, Tab{ID: id + ":t2", Panes: []Pane{{ID: id + ":p2", Process: &ProcessInfo{Name: "zsh", Cwd: "/src/app/docs"}}}})
	return g
}

// An approved job that no round picks says what it waits for: its workspace
// closed or elsewhere, no one folder, or another than the one approved.
func TestRunWaits(t *testing.T) {
	jt := newRepoTest(t)
	stubUnattended(t, true)
	jt.agent.dispatch = newDispatcher(jt.dir)
	id := jt.create(map[string]any{"title": "A", "prompt": "go", "workspace": "w1", "run": map[string]any{"kind": "claude"}})["id"].(string)
	if v := jt.runViewIn(id); v["waits"] != nil {
		t.Errorf("not approved yet: %v", v)
	}
	if code, out := jt.approveShown(id); code != http.StatusOK {
		t.Fatalf("approve = %d %v", code, out)
	}
	jt.checkWaits(id, []waitCase{
		{"as approved", []Group{repoGroup("w1", "/src/app")}, nil},
		{"different folders", []Group{twoFolders("w1")}, "run_no_folder"},
		{"another folder", []Group{repoGroup("w1", "/src/app-wt")}, "folder_moved"},
		{"closed", []Group{repoGroup("w2", "/src/web")}, "run_no_workspace"},
		{"nothing open", nil, "run_no_workspace"},
		{"closed, another in the folder", []Group{repoGroup("w4", "/src/app")}, nil},
		{"left the repository", []Group{repoGroup("w1", "/home"), repoGroup("w4", "/src/app")}, "workspace_elsewhere"},
		{"back", []Group{repoGroup("w1", "/src/app")}, nil},
	})
	// Ended, nothing waits.
	jt.setGroups()
	jt.snapshot()
	jt.patch("socket", id, map[string]any{"state": "abandoned"})
	if v := jt.runViewIn(id); v["waits"] != nil {
		t.Errorf("ended: %v", v)
	}
}

// A run with a worktree of its own waits for a workspace of its repository
// alone, whatever folder that is in. Not approved, or its approval used, it
// waits for the user, and with something wrong in the job itself for that.
func TestRunWaitsOwnWorktree(t *testing.T) {
	jt, id := runTest(t)
	jt.setGroups()
	jt.snapshot()
	if v := jt.runViewIn(id); v["waits"] != nil {
		t.Errorf("not approved: %v", v)
	}
	jt.setGroups(repoGroup("w1", "/src/app"))
	warmRepos(t, jt, 1)
	if code, out := jt.approveShown(id); code != http.StatusOK {
		t.Fatalf("approve = %d %v", code, out)
	}
	jt.checkWaits(id, []waitCase{
		{"closed", nil, "run_no_workspace"},
		{"left the repository", []Group{repoGroup("w1", "/src/web")}, "workspace_elsewhere"},
		{"different folders", []Group{twoFolders("w1")}, nil},
		{"in a linked worktree", []Group{repoGroup("w1", "/src/app-wt")}, nil},
	})
	jt.setGroups()
	jt.snapshot()
	for name, change := range map[string]func(*job){
		"used":  func(j *job) { j.Dispatch = &jobDispatch{Used: true} },
		"bound": func(j *job) { j.Worktree = &jobTree{Dir: "/src/app-x"} },
	} {
		j := jt.stored(id)
		change(&j)
		if v := jt.agent.runViewOf(j); v.Waits != "" {
			t.Errorf("%s: waits %q", name, v.Waits)
		}
	}
}

// The job of a schedule without a branch works in the main checkout: with
// only a linked worktree of it open, that is what it waits for.
func TestRunWaitsCheckout(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(map[string]any{"run": map[string]any{"kind": "claude"}})["id"].(string)
	s.round(utcAt(3, 0, 10))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("jobs %+v", jobs)
	}
	s.checkWaits(jobs[0].ID, []waitCase{
		{"checkout open", []Group{repoGroup("w1", "/src/app")}, nil},
		{"only a linked worktree", []Group{repoGroup("w1", "/src/app-wt")}, "checkout_closed"},
		{"nothing open", nil, "run_no_workspace"},
	})
}

// A lookup that failed tells nothing of its folder: a workspace there is not
// said to have left the repository, while one read before still is known. A
// folder of another workspace matters only once the job's own is closed.
func TestRunWaitsFailedLookup(t *testing.T) {
	jt, id := runTest(t)
	if code, out := jt.approveShown(id); code != http.StatusOK {
		t.Fatalf("approve = %d %v", code, out)
	}
	j := jt.stored(id)
	fr := &fakeRepos{err: errors.New("git timed out")}
	n := newTestNester(fr.lookup)
	jt.agent.nester = n
	jt.setGroups(repoGroup("w1", "/src/app"), repoGroup("w2", "/src/web"))
	jt.snapshot()
	n.resolve("/src/app", n.gen)
	n.resolve("/src/web", n.gen)
	if v := jt.agent.runViewOf(j); v.Waits != "" {
		t.Errorf("failed lookups: waits %q", v.Waits)
	}
	fr.err = nil
	n.resolve("/src/app", n.gen)
	if v := jt.agent.runViewOf(j); v.Waits != waitElsewhere {
		t.Errorf("read, no repository: waits %q", v.Waits)
	}
	fr.err = errors.New("git timed out")
	n.resolve("/src/app", n.gen)
	if v := jt.agent.runViewOf(j); v.Waits != waitElsewhere {
		t.Errorf("failed after it was read: waits %q", v.Waits)
	}
}

// What is not known yet is not said: no snapshot, or a folder not read.
func TestRunWaitsNotKnownYet(t *testing.T) {
	jt, id := runTest(t)
	if code, out := jt.approveShown(id); code != http.StatusOK {
		t.Fatalf("approve = %d %v", code, out)
	}
	j := jt.stored(id)
	jt.agent.nester = newTestNester(func(ctx context.Context, _ string) (gitRepoInfo, bool, error) {
		<-t.Context().Done()
		return gitRepoInfo{}, false, t.Context().Err()
	})
	if v := jt.agent.runViewOf(j); !v.Approved || v.Waits != "" {
		t.Errorf("a folder not read: %+v", v)
	}
	jt.agent.nester = nil
	if v := jt.agent.runViewOf(j); v.Waits != "" {
		t.Errorf("no nester: %+v", v)
	}
	jt.agent.activity = newActivityTracker(time.Now, true, false)
	if v := jt.agent.runViewOf(j); v.Waits != "" {
		t.Errorf("no snapshot: %+v", v)
	}
}
