package main

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shownTS is the time of the last answer in jobsTranscript, as the PWA was
// shown it.
const shownTS = "2026-11-23T09:00:02.000Z"

// laterTurn is an answer the agent wrote after it.
const laterTurn = `{"type":"assistant","uuid":"00000000-0000-4000-8000-0000000000a3","timestamp":"2026-11-23T09:05:00.000Z","message":{"id":"m2","role":"assistant","content":[{"type":"text","text":"More."}]}}`

// finishUser posts the user's own finish of the job as read now.
func (ft *finishTest) finishUser(as string, body map[string]any) (int, map[string]any) {
	ft.t.Helper()
	b := map[string]any{"updated": ft.job().Updated.Format(time.RFC3339Nano)}
	maps.Copy(b, body)
	return ft.do(as, http.MethodPost, "/api/mux/jobs/"+ft.id+"/finish/user", b)
}

// userRefused checks a refusal of it that closed and removed nothing.
func (ft *finishTest) userRefused(name string, body map[string]any, status int, code string) {
	ft.t.Helper()
	before := ft.job()
	got, out := ft.finishUser("full", body)
	if got != status || out["code"] != code {
		ft.t.Errorf("%s = %d %v, want %d %s", name, got, out, status, code)
	}
	if len(ft.ff.closed) > 0 || ft.wm != nil && len(ft.wm.removed) > 0 {
		ft.t.Errorf("%s closed %v", name, ft.ff.closed)
	}
	if after := ft.job(); after.State != before.State || len(after.Events) != len(before.Events) {
		ft.t.Errorf("%s changed the job: %+v", name, after)
	}
}

// cleanup is what the list tells a client about what the job left.
func (ft *finishTest) cleanup(as string) map[string]any {
	ft.t.Helper()
	ft.snapshot()
	_, out := ft.do(as, http.MethodGet, "/api/mux/jobs?all=1", nil)
	for _, j := range out["jobs"].([]any) {
		if m := j.(map[string]any); m["id"] == ft.id {
			c, _ := m["cleanup"].(map[string]any)
			return c
		}
	}
	ft.t.Fatal("job not listed")
	return nil
}

// The user finishes a job whoever made it, and in review it becomes done.
func TestJobFinishUserCloseTab(t *testing.T) {
	for _, by := range []string{"w1:self", "gone", "pwa", "cli", "machine", testOrigin} {
		ft := newFinishTest(t, false)
		logs := captureLog(t)
		ft.set(func(j *job) { j.CreatedBy, j.StartedBy = by, "" })
		code, out := ft.finishUser("full", map[string]any{"close": true, "agent": true, "readTs": shownTS})
		if code != http.StatusOK || out["closed"] != true || out["jobUpdated"] != true {
			t.Fatalf("%s: finish = %d %v", by, code, out)
		}
		if j := ft.job(); j.State != "done" || lastEvent(j).Text != "tab closed" {
			t.Errorf("%s: job %+v", by, j)
		}
		for _, want := range []string{
			`audit: job_finish_user job="` + ft.id + `" close="true" worktree="false" via="session"`,
			`audit: job_tab_closed job="` + ft.id + `" tab="w1:t1" pane="w1:pa" agent="claude" by="pwa"`,
		} {
			if !strings.Contains(logs.String(), want) {
				t.Errorf("%s: no %q in\n%s", by, want, logs)
			}
		}
	}
}

func TestJobFinishUserRemoveWorktree(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	ft.set(func(j *job) { j.State = "abandoned" })
	code, out := ft.finishUser("bridge-full:password", map[string]any{"close": true, "removeWorktree": true, "agent": true, "readTs": shownTS})
	if code != http.StatusOK || out["closed"] != true || out["worktreeRemoved"] != true || out["branch"] != "deleted" {
		t.Fatalf("finish = %d %v", code, out)
	}
	if _, err := os.Stat(ft.repo.wt); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree still there: %v", err)
	}
	if j := ft.job(); j.State != "abandoned" {
		t.Errorf("state %s", j.State)
	}
}

// Only a browser that may give a grant: never the local socket, another
// Termote's CLI, Basic auth or a server without sign-in, nor a view-only
// device.
func TestJobFinishUserPWAOnly(t *testing.T) {
	ft := newFinishTest(t, false)
	for _, as := range []string{"socket", "", "bridge", "bridge-full:socket", "bridge-full:basic", "bridge-full:none"} {
		code, out := ft.finishUser(as, map[string]any{"close": true, "agent": true, "readTs": shownTS})
		if code != http.StatusForbidden || out["code"] != "finish_user_pwa_only" {
			t.Errorf("as %q = %d %v", as, code, out)
		}
	}
	for _, as := range []string{"view", "bridge-view:password"} {
		if code, _ := ft.finishUser(as, map[string]any{"close": true, "agent": true, "readTs": shownTS}); code != http.StatusForbidden {
			t.Errorf("as %q = %d", as, code)
		}
	}
	// The CLI's own route takes none of the user's claims from its body.
	ft.appendTranscript(laterTurn)
	ft.set(func(j *job) { j.CreatedBy = "w1:other" })
	claims := map[string]any{"close": true, "user": true, "confirmed": true, "readTs": "2027-01-01T00:00:00Z", "readTS": "2027-01-01T00:00:00Z"}
	ft.refused("claims to be the user", claims, http.StatusForbidden, "finish_not_mine")
	ft.set(func(j *job) { j.CreatedBy = "w1:self" })
	ft.refused("claims a read", claims, http.StatusConflict, "finish_unread")
	if len(ft.ff.closed) > 0 {
		t.Errorf("closed %v", ft.ff.closed)
	}
}

func TestJobFinishUserRequestRefused(t *testing.T) {
	ft := newFinishTest(t, false)
	path := "/api/mux/jobs/" + ft.id + "/finish/user"
	if code, _ := ft.do("full", http.MethodGet, path, nil); code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", code)
	}
	if code, _ := ft.do("full", http.MethodPost, path, "{"); code != http.StatusBadRequest {
		t.Errorf("bad JSON = %d", code)
	}
	if code, out := ft.do("full", http.MethodPost, path, `{"updated":"`+strings.Repeat("a", finishUserBody)+`"}`); code != http.StatusRequestEntityTooLarge {
		t.Errorf("too large = %d %v", code, out)
	}
	ft.userRefused("nothing to do", map[string]any{"readTs": shownTS}, http.StatusBadRequest, "invalid_request")
	ft.userRefused("no updated", map[string]any{"close": true, "updated": ""}, http.StatusBadRequest, "invalid_request")
	ft.userRefused("not a time", map[string]any{"close": true, "readTs": "yesterday"}, http.StatusBadRequest, "invalid_request")
	ft.userRefused("stale", map[string]any{"close": true, "updated": "2026-01-01T00:00:00Z"}, http.StatusConflict, "job_conflict")
	for _, id := range []string{"0123456789abcdef", "nope"} {
		if code, out := ft.do("full", http.MethodPost, "/api/mux/jobs/"+id+"/finish/user", map[string]any{"updated": "x", "close": true}); code != http.StatusNotFound {
			t.Errorf("%s = %d %v", id, code, out)
		}
	}
	store := ft.agent.jobs
	ft.agent.jobs = nil
	if code, out := ft.do("full", http.MethodPost, path, map[string]any{"updated": "x", "close": true}); code != http.StatusServiceUnavailable {
		t.Errorf("no ledger = %d %v", code, out)
	}
	ft.agent.jobs = store
}

// A ledger a newer Termote wrote cannot say the job is done: nothing closes.
func TestJobFinishUserNewerLedger(t *testing.T) {
	ft := newFinishTest(t, false)
	updated := ft.job().Updated.Format(time.RFC3339Nano)
	p := ft.agent.jobs.path()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	newer := strings.Replace(string(data), `"v":`, `"v":9`, 1)
	if newer == string(data) {
		newer = strings.Replace(string(data), `"v": `, `"v": 9`, 1)
	}
	if err := os.WriteFile(p, []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	if ft.agent.jobs, err = newJobStore(ft.dir); err != nil {
		t.Fatal(err)
	}
	code, out := ft.do("full", http.MethodPost, "/api/mux/jobs/"+ft.id+"/finish/user", map[string]any{"updated": updated, "close": true, "agent": true, "readTs": shownTS})
	if code != http.StatusConflict || out["code"] != "newer_format" || len(ft.ff.closed) > 0 {
		t.Errorf("finish = %d %v, closed %v", code, out, ft.ff.closed)
	}
}

// Every other check of a finish holds for the user's.
func TestJobFinishUserKeepsChecks(t *testing.T) {
	ft := newFinishTest(t, true)
	both := map[string]any{"close": true, "removeWorktree": true, "agent": true, "readTs": shownTS}
	ft.userRefused("not pushed", both, http.StatusConflict, "worktree_not_pushed")
	os.WriteFile(filepath.Join(ft.repo.wt, "new.txt"), []byte("x"), 0o600)
	ft.userRefused("dirty", both, http.StatusConflict, "dirty")
	os.Remove(filepath.Join(ft.repo.wt, "new.txt"))
	ft.push()
	ft.set(func(j *job) { j.State = "active" })
	ft.userRefused("active", both, http.StatusConflict, "finish_job_active")
	ft.set(func(j *job) { j.State, j.Worktree.Made = "review", false })
	ft.userRefused("not made", both, http.StatusConflict, "finish_worktree_not_made")
	ft.set(func(j *job) { j.Worktree.Made = true })
	q, err := ft.agent.jobs.addAsk(ask{Text: "Merge?", Job: ft.id, CreatedBy: "w1:self", State: askOpen}, "")
	if err != nil {
		t.Fatal(err)
	}
	ft.userRefused("open ask", both, http.StatusConflict, "finish_open_ask")
	if _, err := ft.agent.jobs.closeAsk(q.ID, "w1:self", ""); err != nil {
		t.Fatal(err)
	}
	setPaneStatus(ft.f, "working")
	ft.f.mu.Lock()
	ft.f.snap.Groups[1].Tabs[0].Panes[0].Agent = &AgentInfo{Name: "claude", Status: "working"}
	ft.f.mu.Unlock()
	ft.userRefused("working", both, http.StatusConflict, "finish_agent_working")
	ft.f.mu.Lock()
	ft.f.snap.Groups[1].Tabs[0].Panes[0].Agent = &AgentInfo{Name: "claude", Status: "idle"}
	ft.f.snap.Groups[0].Tabs[0].Panes[0].Process.Cwd = ft.repo.wt
	ft.f.mu.Unlock()
	ft.userRefused("another pane in the worktree", both, http.StatusConflict, "finish_worktree_shared")
}

// The user's yes stands for the read mark up to the answer they were shown;
// one written since refuses.
func TestJobFinishUserNewTurn(t *testing.T) {
	ft := newFinishTest(t, false)
	ft.appendTranscript(laterTurn)
	ft.userRefused("a newer answer", map[string]any{"close": true, "agent": true, "readTs": shownTS}, http.StatusConflict, "finish_new_turn")
	ft.userRefused("no answer shown", map[string]any{"close": true}, http.StatusConflict, "finish_new_turn")
	ft.refused("the CLI", map[string]any{"close": true}, http.StatusConflict, "finish_unread")
	code, out := ft.finishUser("full", map[string]any{"close": true, "readTs": "2026-11-23T09:05:00.000Z"})
	if code != http.StatusOK || out["closed"] != true {
		t.Errorf("shown = %d %v", code, out)
	}
}

// A refusal over env files and other tabs waits for the user as the CLI's
// does, marked as theirs; the confirm keeps what they were shown, and one
// out of date asks anew.
func TestJobFinishUserEnvConfirm(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	ft.set(func(j *job) { j.CreatedBy = "gone" })
	writeEnv(t, ft.repo.wt, ".env.local", secretValue)
	both := map[string]any{"close": true, "removeWorktree": true, "agent": true, "readTs": shownTS}
	ft.userRefused("env file", both, http.StatusConflict, "finish_worktree_env")
	if c := ft.envConfirmOf(); c == nil || c["user"] != true {
		t.Fatalf("envConfirm %v", c)
	}
	// An open question since is not answered by it.
	q, err := ft.agent.jobs.addAsk(ask{Text: "Merge?", Job: ft.id, CreatedBy: "gone", State: askOpen}, "")
	if err != nil {
		t.Fatal(err)
	}
	if code, out := ft.confirmEnv("full", ".env.local"); code != http.StatusConflict || out["code"] != "finish_open_ask" {
		t.Errorf("confirm with an open ask = %d %v", code, out)
	}
	if _, err := ft.agent.jobs.closeAsk(q.ID, "gone", ""); err != nil {
		t.Fatal(err)
	}
	ft.appendTranscript(laterTurn)
	if code, out := ft.confirmEnv("full", ".env.local"); code != http.StatusConflict || out["code"] != "finish_new_turn" {
		t.Fatalf("confirm after a newer answer = %d %v", code, out)
	}
	if ft.envConfirmOf() != nil {
		t.Error("the ask out of date is kept")
	}
	both["readTs"] = "2026-11-23T09:05:00.000Z"
	ft.f.mu.Lock()
	ft.f.snap.Groups[1].Tabs = append(ft.f.snap.Groups[1].Tabs, Tab{ID: "w9:t2", Key: "k92", Panes: []Pane{{ID: "w9:sh"}}})
	ft.f.mu.Unlock()
	ft.userRefused("other tab", both, http.StatusConflict, "finish_tabs_open")
	code, out := ft.do("full", http.MethodPost, "/api/mux/jobs/"+ft.id+"/finish/env", map[string]any{
		"updated": ft.job().Updated.Format(time.RFC3339Nano), "files": []string{".env.local"}, "tabs": []string{"k92"}, "id": ft.envConfirmOf()["id"]})
	if code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Fatalf("confirm = %d %v", code, out)
	}
	if ft.job().State != "done" {
		t.Errorf("job %+v", ft.job())
	}
}

// An orchestrator's finish the user confirms goes through though its panes
// closed while it waited.
func TestJobFinishEnvConfirmOrphan(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	ft.set(func(j *job) { j.CreatedBy = "gone" })
	writeEnv(t, ft.repo.wt, ".env.local", secretValue)
	ft.refused("env file", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_worktree_env")
	if c := ft.envConfirmOf(); c == nil || c["user"] != nil {
		t.Fatalf("envConfirm %v", c)
	}
	ft.f.mu.Lock()
	ft.f.snap.Groups = ft.f.snap.Groups[1:]
	ft.f.mu.Unlock()
	ft.agent.wm.(*finishWM).list.Worktrees[0].GroupID = ""
	if code, out := ft.confirmEnv("full", ".env.local"); code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Errorf("confirm = %d %v", code, out)
	}
}

// Another job uses the agent or the worktree now: neither offered nor closed.
func TestJobFinishUserOtherJob(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	both := map[string]any{"close": true, "removeWorktree": true, "agent": true, "readTs": shownTS}
	j := ft.job()
	add := func(o job) string {
		t.Helper()
		o.Title = "next"
		saved, err := ft.agent.jobs.create(o)
		if err != nil {
			t.Fatal(err)
		}
		return saved.ID
	}
	id := add(job{State: "active", CreatedBy: "w1:self", Agent: j.Agent})
	ft.userRefused("same agent", both, http.StatusConflict, "finish_other_job")
	if c := ft.cleanup("full"); c != nil {
		t.Errorf("offered: %v", c)
	}
	ft.agent.jobs.update(id, "", func(o *job) error { o.State = "done"; return nil })
	if c := ft.cleanup("full"); c == nil {
		t.Error("not offered once the other job is done")
	}
	tree := *j.Worktree
	id = add(job{State: "done", CreatedBy: "w1:self", Worktree: &tree})
	ft.userRefused("made again later", both, http.StatusConflict, "finish_other_job")
	ft.agent.jobs.update(id, "", func(o *job) error { o.Worktree.Dir += "x"; return nil })
	if code, out := ft.finishUser("full", both); code != http.StatusOK {
		t.Errorf("finish = %d %v", code, out)
	}
}

// What a job left behind, as the list tells a full client.
func TestJobCleanupView(t *testing.T) {
	ft := newFinishTest(t, true)
	c := ft.cleanup("full")
	tab, _ := c["tab"].(map[string]any)
	if c["worktree"] != true || tab["group"] != "feat" {
		t.Fatalf("cleanup %v", c)
	}
	// The tab's key, for the PWA to find the name it shows; never the title
	// the agent gave its conversation.
	ft.f.mu.Lock()
	open := &ft.f.snap.Groups[1].Tabs[0]
	was, wasTitle := open.Name, open.Panes[0].Title
	open.Name, open.AutoNamed, open.Panes[0].Title = "6", true, "Fix the login bug"
	key := open.Key
	ft.f.mu.Unlock()
	tab, _ = ft.cleanup("full")["tab"].(map[string]any)
	if key == "" || !maps.Equal(tab, map[string]any{"key": key, "name": "6", "group": "feat"}) {
		t.Errorf("tab %v, want key %q", tab, key)
	}
	ft.f.mu.Lock()
	open.Name, open.AutoNamed, open.Panes[0].Title = was, false, wasTitle
	ft.f.mu.Unlock()
	if c := ft.cleanup("view"); c != nil {
		t.Errorf("view-only: %v", c)
	}
	ft.set(func(j *job) { j.State = "active" })
	if c := ft.cleanup("full"); c != nil {
		t.Errorf("active: %v", c)
	}
	ft.set(func(j *job) { j.State = "done" })
	// A shell where the agent was, then another workspace's shell there.
	ft.f.mu.Lock()
	ft.f.snap.Groups[1].Tabs[0].Panes[0].Agent = nil
	ft.f.mu.Unlock()
	if c := ft.cleanup("full"); c["tab"] == nil {
		t.Errorf("shell: %v", c)
	}
	ft.set(func(j *job) { j.Agent.GroupID = "w7" })
	if c := ft.cleanup("full"); c["tab"] != nil || c["worktree"] != true {
		t.Errorf("another workspace: %v", c)
	}
	// Not made by the job, or removed: nothing is left.
	ft.set(func(j *job) { j.Worktree.Made = false })
	if c := ft.cleanup("full"); c != nil {
		t.Errorf("not made: %v", c)
	}
	ft.set(func(j *job) { j.Worktree.Made, j.Worktree.Dir = true, filepath.Join(ft.repo.home, "nope") })
	if c := ft.cleanup("full"); c != nil {
		t.Errorf("removed: %v", c)
	}
}

// orphan makes ft's job one of panes createdBy and startedBy.
func orphan(ft *finishTest, createdBy, startedBy string) {
	ft.set(func(j *job) { j.CreatedBy, j.StartedBy = createdBy, startedBy })
}

// A job whose own panes are all closed is finished from another pane here.
// The fake says "gone" does not exist, and answers for any other pane.
func TestJobFinishOrphan(t *testing.T) {
	for _, c := range [][2]string{{"gone", ""}, {"gone", "gone"}, {"pwa", "gone"}, {"gone", startedByDispatcher},
		{"schedule:0123456789abcdef", "gone"}, {"pr:0123456789abcdef", "gone"}} {
		ft := newFinishTest(t, false)
		orphan(ft, c[0], c[1])
		code, out := ft.finish(map[string]any{"close": true})
		if code != http.StatusOK || out["closed"] != true || ft.job().State != "done" {
			t.Errorf("%v: finish = %d %v", c, code, out)
		}
	}
}

func TestJobFinishOrphanRefused(t *testing.T) {
	ft := newFinishTest(t, false)
	ft.f.mu.Lock()
	ft.f.snap.Groups[0].Tabs = append(ft.f.snap.Groups[0].Tabs, Tab{ID: "w1:t5", Key: "k5", Panes: []Pane{{ID: "w1:shell"}}})
	ft.f.mu.Unlock()
	closeTab := map[string]any{"close": true}
	for _, c := range [][2]string{
		// One of the two is still open, if only as a shell.
		{"gone", "w1:shell"}, {"w1:shell", "gone"}, {"w1:shell", ""},
		// Missing from the snapshot, but the backend knows it.
		{"w1:other", ""}, {"gone", "w1:other"},
		// Owners that are no pane here: nobody can tell they are gone.
		{"cli", "gone"}, {"machine", "gone"}, {testOrigin, "gone"}, {"gone", testOrigin},
		// No pane ever owned it.
		{"gone", "cli"}, {"gone", "machine"}, {"pwa", ""}, {"cli", ""}, {"machine", ""}, {"pwa", startedByDispatcher}, {testOrigin, ""},
	} {
		orphan(ft, c[0], c[1])
		ft.refused(c[0]+" "+c[1], closeTab, http.StatusForbidden, "finish_not_mine")
	}
	orphan(ft, "gone", "")
	ft.refused("by no pane here", map[string]any{"close": true, "by": "w1:nobody"}, http.StatusForbidden, "finish_not_mine")
	ft.refused("by nobody", map[string]any{"close": true, "by": ""}, http.StatusConflict, "finish_self_unknown")
	ft.refused("by an origin key", map[string]any{"close": true, "by": testOrigin}, http.StatusForbidden, "finish_not_mine")
	body := map[string]any{"updated": ft.job().Updated.Format(time.RFC3339Nano), "by": testOrigin, "close": true}
	if code, out := ft.do("bridge-full:socket", http.MethodPost, "/api/mux/jobs/"+ft.id+"/finish", body); code != http.StatusForbidden || out["code"] != "finish_not_mine" {
		t.Errorf("bridge = %d %v", code, out)
	}
	ft.ff.mu.Lock()
	ft.ff.snapErr = errors.New("no server")
	ft.ff.mu.Unlock()
	ft.refused("snapshot fails", closeTab, http.StatusForbidden, "finish_not_mine")
	ft.ff.mu.Lock()
	ft.ff.snapErr = nil
	ft.ff.mu.Unlock()
	// The other checks hold.
	ft.appendTranscript(laterTurn)
	ft.refused("unread", closeTab, http.StatusConflict, "finish_unread")
	ft.set(func(j *job) { j.State = "active" })
	ft.refused("active", closeTab, http.StatusConflict, "finish_job_active")
}

// The agent of a job a schedule or a trigger made, not finished, takes no
// orphan either, though a pane started it again.
func TestJobFinishOrphanFromJobAgent(t *testing.T) {
	ft := newFinishTest(t, false)
	orphan(ft, "gone", "")
	for _, startedBy := range []string{startedByDispatcher, "w1:other"} {
		o, err := ft.agent.jobs.create(job{Title: "other", State: "review", CreatedBy: "pr:fedcba9876543210", StartedBy: startedBy,
			Agent: &jobAgent{Key: "w1:self", PaneID: "w1:self", Kind: "claude"},
			Run:   &jobRun{Kind: "claude", ApprovedFrom: &jobRunSource{Source: prTriggerSource, ID: "fedcba9876543210"}}})
		if err != nil {
			t.Fatal(err)
		}
		ft.refused("started by "+startedBy, map[string]any{"close": true}, http.StatusForbidden, "finish_from_job_agent")
		ft.agent.jobs.update(o.ID, "", func(j *job) error { j.State = "done"; return nil })
	}
	if code, out := ft.finish(map[string]any{"close": true}); code != http.StatusOK {
		t.Errorf("once they are done = %d %v", code, out)
	}
}

// An owner's address used again during the finish is caught under the locks.
func TestJobFinishOrphanRecheck(t *testing.T) {
	orig := jobFinishRefresh
	t.Cleanup(func() { jobFinishRefresh = orig })
	ft := newFinishTest(t, true)
	ft.push()
	orphan(ft, "gone", "")
	ft.agent.ci = &ciPoller{}
	jobFinishRefresh = func(*ciPoller, context.Context, string) (job, error) {
		ft.f.mu.Lock()
		ft.f.snap.Groups[0].Tabs = append(ft.f.snap.Groups[0].Tabs, Tab{ID: "w1:t5", Key: "k5", Panes: []Pane{{ID: "gone"}}})
		ft.f.mu.Unlock()
		return ft.job(), nil
	}
	ft.refused("owner back", map[string]any{"close": true, "removeWorktree": true}, http.StatusForbidden, "finish_not_mine")
}

func TestPaneGone(t *testing.T) {
	ctx := ctx5s(t)
	if (&agentAPI{m: &fakeMux{}}).paneGone(ctx, "gone") {
		t.Error("a backend that cannot tell")
	}
	// herdr-core: only an id of its own shape the core does not have.
	s := newHcSim(t)
	a := &agentAPI{m: s.m}
	for id, want := range map[string]bool{"t99": true, "t1": false, "w1:p1": false, "%5": false} {
		if got := a.paneGone(ctx, id); got != want {
			t.Errorf("paneGone(%q) = %v", id, got)
		}
	}
	// One it has but does not show is not gone.
	editHcTerm(t, s, "t1", func(h *hcTerminal) { h.Labels = nil })
	if a.paneGone(ctx, "t1") {
		t.Error("a hidden terminal reads as gone")
	}
	if (&agentAPI{m: newHcMuxDown(t)}).paneGone(ctx, "t99") {
		t.Error("a core that does not run")
	}
}

// The job's agent is in the backend Termote left: it may still work there, so
// its worktree is neither offered nor removed.
func TestJobFinishAgentInTheBackendLeft(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	ft.f.mu.Lock()
	ft.f.name = "hc"
	ft.f.mu.Unlock()
	ft.set(func(j *job) { j.State = "review"; j.Agent.Key = "w9:p9" })
	for _, in := range []map[string]any{{"close": true}, {"close": true, "removeWorktree": true}} {
		ft.refused("elsewhere", in, http.StatusConflict, "finish_agent_elsewhere")
	}
	if c := ft.agent.cleanupOf(ft.f.snap, nil, ft.job(), jobLive{Status: "unknown"}); c != nil {
		t.Errorf("offered %+v", c)
	}
}
