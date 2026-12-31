package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// runViewIn is the run of job id as the list answers it.
func (jt *jobsTest) runViewIn(id string) map[string]any {
	jt.t.Helper()
	for _, j := range jt.list() {
		if j["id"] == id {
			return j["runView"].(map[string]any)
		}
	}
	jt.t.Fatalf("no job %s", id)
	return nil
}

// approveShown approves job id's run as its card shows it, the folder it
// starts in among that.
func (jt *jobsTest) approveShown(id string) (int, map[string]any) {
	jt.t.Helper()
	v := jt.runViewIn(id)
	body := map[string]any{"digest": v["digest"]}
	if v["folder"] != nil {
		body["shown"], body["folder"] = []string{"folder"}, v["folder"]
	}
	return jt.runOp("full", id, "approve", body)
}

// A run without a worktree of its own is approved for the folder it starts
// in: a job moved to another one, a linked worktree of the same repository
// included, waits for another approval; another workspace on the same folder
// keeps it.
func TestRunFolderApproval(t *testing.T) {
	jt := newRepoTest(t)
	stubUnattended(t, true)
	jt.agent.dispatch = newDispatcher(jt.dir)
	jt.setGroups(repoGroup("w1", "/src/app"), repoGroup("w3", "/src/app-wt"), repoGroup("w4", "/src/app"), repoGroup("w5", "/src/app/docs"))
	jt.agent.nester = newTestNester((&fakeRepos{repos: map[string]gitRepoInfo{
		"/src/app":      {Top: "/src/app", Main: "/src/app"},
		"/src/app/docs": {Top: "/src/app", Main: "/src/app"},
		"/src/app-wt":   {Top: "/src/app-wt", Main: "/src/app", Linked: true},
	}}).lookup)
	warmRepos(t, jt, 4)
	id := jt.create(map[string]any{"title": "A", "prompt": "go", "workspace": "w1", "run": map[string]any{"kind": "claude"}})["id"].(string)
	if v := jt.runViewIn(id); v["folder"] != "/src/app" || v["approved"] != false {
		t.Errorf("before = %v", v)
	}
	// A page that does not show the folder approves nothing, nor does one
	// that showed another.
	digest := runDigest(jt.stored(id))
	if code, out := jt.runOp("full", id, "approve", map[string]any{"digest": digest}); code != http.StatusConflict || out["code"] != "client_too_old" {
		t.Errorf("folder not shown = %d %v", code, out)
	}
	if code, out := jt.runOp("full", id, "approve", map[string]any{"digest": digest, "shown": []string{"folder"}, "folder": "/src/app-wt"}); code != http.StatusConflict || out["code"] != "run_changed" {
		t.Errorf("another folder shown = %d %v", code, out)
	}
	if code, out := jt.approveShown(id); code != http.StatusOK {
		t.Fatalf("approve = %d %v", code, out)
	}
	for _, c := range []struct {
		ws, folder string
		approved   bool
	}{{"w4", "/src/app", true}, {"w3", "/src/app-wt", false}, {"w5", "/src/app/docs", false}, {"w1", "/src/app", true}} {
		if code, out := jt.patch("socket", id, map[string]any{"workspace": c.ws}); code != http.StatusOK {
			t.Fatalf("%s = %d %v", c.ws, code, out)
		}
		v := jt.runViewIn(id)
		if v["approved"] != c.approved || v["changed"] == true == c.approved || v["folder"] != c.folder {
			t.Errorf("%s: %v", c.ws, v)
		}
		if want := map[bool]string{true: "run_approved", false: "run_unapproved"}[c.approved]; v["cliStart"] != want {
			t.Errorf("%s: cliStart %v", c.ws, v["cliStart"])
		}
		snap, _ := jt.agent.activity.lastSnapshot()
		if _, _, ok := jt.agent.nextDispatch(snap); ok != c.approved {
			t.Errorf("%s: picked %v", c.ws, ok)
		}
	}
	// Approved again there, it is that folder's.
	jt.patch("socket", id, map[string]any{"workspace": "w3"})
	if code, out := jt.approveShown(id); code != http.StatusOK || jt.runViewIn(id)["approved"] != true {
		t.Fatalf("again = %d %v", code, out)
	}
	jt.patch("socket", id, map[string]any{"workspace": "w1"})
	if jt.runViewIn(id)["approved"] != false {
		t.Error("the linked worktree's approval holds in the main checkout")
	}
	// No one folder to name: nothing to approve.
	g := repoGroup("w1", "/src/app")
	g.Tabs = append(g.Tabs, Tab{ID: "w1:t2", Panes: []Pane{{ID: "w1:p2", Process: &ProcessInfo{Name: "zsh", Cwd: "/src/app/docs"}}}})
	jt.setGroups(g)
	warmRepos(t, jt, 1)
	if v := jt.runViewIn(id); v["folder"] != nil || v["blocked"] != "run_no_folder" {
		t.Errorf("two folders: %v", v)
	}
	if code, out := jt.approveShown(id); code != http.StatusConflict || out["code"] != "run_no_folder" {
		t.Errorf("two folders = %d %v", code, out)
	}
}

// A run with a worktree of its own is approved for that worktree, whatever
// workspace of the repository it is made from.
func TestRunFolderOwnWorktree(t *testing.T) {
	jt, id := runTest(t)
	if v := jt.runViewIn(id); v["folder"] != nil {
		t.Errorf("folder %v", v["folder"])
	}
	if code, out := jt.approveShown(id); code != http.StatusOK {
		t.Fatalf("approve = %d %v", code, out)
	}
	jt.setGroups(repoGroup("w1", "/src/app"), repoGroup("w3", "/src/app-wt"))
	warmRepos(t, jt, 2)
	jt.patch("socket", id, map[string]any{"workspace": "w3"})
	if jt.runViewIn(id)["approved"] != true {
		t.Error("not approved in another workspace")
	}
}

// An approval that names no folder (given before they did) starts nothing.
func TestRunFolderOlderApproval(t *testing.T) {
	j := job{Repo: "/src/app", Prompt: "fix it", State: "todo", Workspace: "w1", Run: &jobRun{Kind: "claude", Setup: runSetupFull,
		Approval: &jobRunApproval{By: "password", Digest: "a80962bd45111202a37fa9a6a6dd3c963ca734bca207a7d76c03153a5f3301f6"}}}
	if runApproved(j) {
		t.Error("the older approval holds")
	}
	j.Run.Approval.Digest = runDigest(j)
	if runApproved(j) {
		t.Error("an approval without a folder holds")
	}
	j.Run.Approval.Folder = "/src/app"
	if !runApproved(j) {
		t.Error("approved for a folder, it does not hold")
	}
	// A schedule saved before is saved again too.
	sc := schedule{Title: "N", Prompt: "p", Repo: "/src/app", Run: jobRun{Kind: "claude", Setup: runSetupFull,
		Approval: &jobRunApproval{By: "password", Digest: "dd5eaeae083a987e83015dd1f705c389b938cb32ea2f7696d90cb7d30c084c8c"}}}
	if sc.approved() {
		t.Error("the older approval of a schedule holds")
	}
}

// Panes in one folder are in one folder however each spells it: through a link
// here, by its short name on Windows. Two folders are none.
func TestRunFolderSpelledTwice(t *testing.T) {
	dir := tempDirReal(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	group := func(dirs ...string) Group {
		g := Group{ID: "g"}
		for _, d := range dirs {
			g.Tabs = append(g.Tabs, Tab{Panes: []Pane{{Process: &ProcessInfo{Cwd: d}}}})
		}
		return g
	}
	j := job{Run: &jobRun{Kind: "claude"}}
	for _, c := range []struct {
		g    Group
		want string
	}{
		{group(dir, link), dir}, {group(link, "", dir), dir}, {group(link), dir},
		{group(dir, t.TempDir()), ""}, {group("/no/such", "/no/such"), "/no/such"}, {group(), ""},
	} {
		if got := folderIn(j, c.g); got != c.want {
			t.Errorf("%+v = %q, want %q", c.g.Tabs, got, c.want)
		}
	}
}

// moveTo has the job's workspace work in dir, a linked worktree of its
// repository.
func (rt runStartTest) moveTo(dir string) {
	rt.t.Helper()
	main := rt.f.dir
	rt.a.nester = newTestNester((&fakeRepos{repos: map[string]gitRepoInfo{
		main: {Top: main, Main: main}, dir: {Top: dir, Main: main, Linked: true}}}).lookup)
	rt.f.mu.Lock()
	rt.f.snap.Groups[0].Tabs[0].Panes[0].Process.Cwd = dir
	rt.f.mu.Unlock()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		snap, _ := rt.a.freshSnapshot(context.Background())
		if len(rt.a.groupRepos(snap, true)) == 1 {
			return
		}
		if time.Now().After(deadline) {
			rt.t.Fatal("the nester does not know the worktree")
		}
	}
}

// start --job refuses a run whose workspace is in another folder now, and
// starts it once it is back.
func TestRunFolderStartJob(t *testing.T) {
	rt := newRunStartTest(t, "plan")
	rt.moveTo(t.TempDir())
	rt.refused("moved", nil, http.StatusConflict, "run_unapproved")
	rt.moveTo(rt.f.dir)
	if code, out := rt.start("socket", nil); code != http.StatusAccepted {
		t.Fatalf("back = %d %v", code, out)
	}
	// Its links resolved, as the approval names it
	want, err := evalSymlinks(rt.f.dir)
	if err != nil {
		t.Fatal(err)
	}
	if j := rt.settled(); j.Agent == nil || !slices.Equal(rt.f.tabDirs, []string{want}) {
		t.Errorf("job %+v tabs in %q", j.Dispatch, rt.f.tabDirs)
	}
}

// While the job starts in the folder approved, its run is not approved for
// another one: the start goes on where it was approved.
func TestRunFolderApprovedMidStart(t *testing.T) {
	rt := newRunStartTest(t, "plan")
	was := rt.stored(rt.id).Run.Approval.Folder
	other := tempDirReal(t)
	var code int
	var out map[string]any
	rt.f.onNewTab = func() {
		j := rt.stored(rt.id)
		err := rt.a.jobs.approveRun(nil, &j, j, runApproval{Digest: runDigest(j), Folder: other}, "password")
		if !errors.Is(err, errJobDispatching) || j.Run.Approval.Folder != was {
			t.Errorf("another folder: %v, approved for %q", err, j.Run.Approval.Folder)
		}
		// The same folder again is no other approval.
		if err := rt.a.jobs.approveRun(nil, &j, j, runApproval{Digest: runDigest(j), Folder: was}, "password"); err != nil {
			t.Errorf("the same folder: %v", err)
		}
	}
	if code, out = rt.start("socket", nil); code != http.StatusAccepted {
		t.Fatalf("start = %d %v", code, out)
	}
	if j := rt.settled(); j.Agent == nil || j.Run.Approval.Folder != was || !slices.Equal(rt.f.tabDirs, []string{was}) {
		t.Errorf("job %+v tabs in %q", j.Dispatch, rt.f.tabDirs)
	}
}

// A workspace that went to another folder after the job was picked opens and
// starts nothing.
func TestRunFolderMovedAfterPick(t *testing.T) {
	rt := newRunStartTest(t, "plan")
	rt.a.dispatch.cfg.cur.Enabled = true
	j := rt.stored(rt.id)
	rt.moveTo(t.TempDir())
	rt.a.dispatchJob(context.Background(), j)
	if got := rt.stored(rt.id); len(rt.f.newTabs) != 0 || len(rt.f.typedLines()) != 0 || got.Agent != nil || got.leasing() {
		t.Errorf("tabs %q typed %q job %+v", rt.f.newTabs, rt.f.typedLines(), got.Dispatch)
	}
}

// A schedule without a branch works in its repository's main checkout: with
// only a linked worktree of it open, no job is made and the run is missed;
// one made before starts in the checkout's workspace.
func TestScheduleRunsInCheckout(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(map[string]any{"run": map[string]any{"kind": "claude"}})["id"].(string)
	s.setGroups(repoGroup("$5", "/src/app-wt"))
	warmRepos(t, s.jobsTest, 1)
	s.round(utcAt(3, 0, 10))
	if jobs := s.scheduleJobs(id); len(jobs) != 0 {
		t.Fatalf("a job in the linked worktree: %+v", jobs)
	}
	s.setGroups(repoGroup("$5", "/src/app-wt"), repoGroup("$7", "/src/app"))
	warmRepos(t, s.jobsTest, 2)
	s.round(utcAt(3, 0, 40))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 || jobs[0].Workspace != "$7" || !s.agent.dispatchApproved(jobs[0]) {
		t.Fatalf("jobs %+v", jobs)
	}
	j := jobs[0]
	j.Workspace = "$5"
	snap, _ := s.agent.activity.lastSnapshot()
	if g, ok := s.agent.dispatchGroup(snap, j); !ok || g.ID != "$7" {
		t.Errorf("starts in %q %v", g.ID, ok)
	}
	s.setGroups(repoGroup("$5", "/src/app-wt"))
	warmRepos(t, s.jobsTest, 1)
	snap, _ = s.agent.activity.lastSnapshot()
	if g, ok := s.agent.dispatchGroup(snap, j); ok {
		t.Errorf("starts in the linked worktree's %q", g.ID)
	}
}

// The job of a template without a branch starts in the main checkout, which is
// known whatever folders the workspace's other tabs are in.
func TestTemplateJobStartsBesideOtherFolders(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(map[string]any{"run": map[string]any{"kind": "claude"}})["id"].(string)
	s.round(utcAt(3, 0, 10))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("jobs %+v", jobs)
	}
	s.setGroups(twoFolders("w1"))
	s.snapshot()
	snap, _ := s.agent.activity.lastSnapshot()
	if g, dir, err := s.agent.startGroup(snap, jobs[0]); err != nil || g.ID != "w1" || dir != "/src/app" {
		t.Errorf("starts in %q %q: %v", g.ID, dir, err)
	}
	if j, _, ok := s.agent.nextDispatch(snap); !ok || j.ID != jobs[0].ID {
		t.Errorf("picked %q %v", j.ID, ok)
	}
}

// A resumed session goes on in the folder approved, not in one below it that
// it was in; with a worktree, where it was in that.
func TestResumeFolder(t *testing.T) {
	root := t.TempDir()
	if real, err := evalSymlinks(root); err == nil {
		root = real
	}
	below := filepath.Join(root, "below")
	if err := os.Mkdir(below, 0o755); err != nil {
		t.Fatal(err)
	}
	hs := historySession{absCwd: below}
	if got := resumeFolder(job{Repo: "/src/app", Run: &jobRun{Approval: &jobRunApproval{Folder: root}}}, hs); got != root {
		t.Errorf("no worktree = %q", got)
	}
	if got := resumeFolder(job{Worktree: &jobTree{Dir: root}}, hs); got != below {
		t.Errorf("worktree = %q", got)
	}
}
