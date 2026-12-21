package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// prTriggerTest is a schedules test whose workspace w1 is a repository on
// disk (o/r on github.com as the poller reads it), with the fake gh.
type prTriggerTest struct {
	*scheduleTest
	gh   *fakeGh
	repo string
}

func newPRTriggerTest(t *testing.T) *prTriggerTest {
	t.Helper()
	s := newScheduleTest(t)
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	fr := &fakeRepos{repos: map[string]gitRepoInfo{repo: {Top: repo, Main: repo, Name: filepath.Base(repo)}}}
	s.agent.nester = newTestNester(fr.lookup)
	s.setGroups(repoGroup("w1", repo))
	warmRepos(t, s.jobsTest, 1)
	s.agent.home = t.TempDir()
	f, g := newFakeGh(t)
	gr := ghRepo{Host: "github.com", Owner: "o", Name: "r"}
	s.agent.ci = &ciPoller{a: s.agent, gh: g, now: time.Now, state: map[string]*ciJobState{}, defaults: map[string]ciDefault{},
		targets: map[string]ciTargetAt{"issue\x00" + repo: {t: ciTarget{repo: gr, push: gr}, at: time.Now()}}}
	s.agent.prTriggers = newPRTriggerRunner()
	s.agent.runSources[prTriggerSource] = prTriggerTemplates{s.st}
	pt := &prTriggerTest{scheduleTest: s, gh: f, repo: repo}
	pt.user("alice", 101, "User")
	pt.user("dependabot", 49699333, "Bot")
	return pt
}

func (pt *prTriggerTest) user(login string, id int64, typ string) {
	pt.gh.reply("api --method=GET --hostname=github.com users/"+login+" --jq="+ghUserJq,
		fakeGhReply{Out: fmt.Sprintf(`{"id":%d,"login":%q,"type":%q}`, id, login, typ)})
}

// prs sets the open pull requests the fake gh lists.
func (pt *prTriggerTest) prs(list ...ghRepoPR) {
	b, _ := json.Marshal(list)
	pt.gh.reply("api --method=GET --hostname=github.com repos/o/r/pulls?state=open&sort=created&direction=desc&per_page=100 --jq="+ghRepoPRsJq,
		fakeGhReply{Out: string(b)})
}

func (pt *prTriggerTest) addTrigger(body map[string]any) map[string]any {
	pt.t.Helper()
	in := map[string]any{"title": "Reviews", "workspace": "w1", "authors": []string{"alice"}, "prompt": "review it",
		"run": map[string]any{"kind": "claude", "postReview": "draft"}}
	for k, v := range body {
		in[k] = v
	}
	code, out := pt.do("full", http.MethodPost, prTriggersRoute, in)
	if code != http.StatusOK {
		pt.t.Fatalf("add = %d %v", code, out)
	}
	return out["trigger"].(map[string]any)
}

// pollAt runs a round at now, every trigger's turn come.
func (pt *prTriggerTest) pollAt(now time.Time) {
	pt.agent.prTriggers.wake("")
	pt.agent.prTriggerRound(context.Background(), now)
}

func (pt *prTriggerTest) triggerJobs(id string) []job {
	list, _ := pt.agent.jobs.jobs()
	var out []job
	for _, j := range list {
		if j.CreatedBy == prTriggerSource+":"+id {
			out = append(out, j)
		}
	}
	return out
}

func hexOf(c string) string { return strings.Repeat(c, 40) }

func TestPRTriggerRoutesPermissions(t *testing.T) {
	pt := newPRTriggerTest(t)
	body := map[string]any{"title": "Reviews", "workspace": "w1", "authors": []string{"alice"}, "prompt": "review it",
		"run": map[string]any{"kind": "claude", "postReview": "draft"}}
	for _, as := range []string{"socket", "bridge", "bridge-full:session", "view"} {
		if code, out := pt.do(as, http.MethodPost, prTriggersRoute, body); code != http.StatusForbidden {
			t.Errorf("create as %s = %d %v", as, code, out)
		}
	}
	if code, _ := pt.do("view", http.MethodGet, prTriggersRoute, nil); code != http.StatusForbidden {
		t.Errorf("a view-only device read the triggers: %d", code)
	}
	for _, p := range []string{prTriggersRoute, prTriggersRoute + "/x"} {
		if !machineForbidden(p, authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "session"}) {
			t.Errorf("%s reached over the bridge", p)
		}
		if machineRouteRe.MatchString(strings.TrimPrefix(p, "/api/mux/")) {
			t.Errorf("%s forwarded to a machine", p)
		}
	}
	// Never bypass, never a branch of its own, a post choice and authors
	for name, c := range map[string]struct {
		patch map[string]any
		code  string
	}{
		"bypass":   {map[string]any{"run": map[string]any{"kind": "claude", "mode": "bypass", "postReview": "draft"}}, "pr_trigger_bypass"},
		"oc auto":  {map[string]any{"run": map[string]any{"kind": "opencode", "mode": "auto", "postReview": "draft"}}, "pr_trigger_bypass"},
		"branch":   {map[string]any{"run": map[string]any{"kind": "claude", "branch": "x", "postReview": "draft"}}, "pr_trigger_invalid"},
		"no post":  {map[string]any{"run": map[string]any{"kind": "claude"}}, "pr_trigger_invalid"},
		"no run":   {map[string]any{"run": nil}, "pr_trigger_invalid"},
		"authors":  {map[string]any{"authors": []string{}}, "pr_trigger_invalid"},
		"login":    {map[string]any{"authors": []string{"a b"}}, "pr_trigger_invalid"},
		"unknown":  {map[string]any{"authors": []string{"nobody"}}, ""},
		"no repo":  {map[string]any{"workspace": "nope"}, "schedule_no_repo"},
		"rounds":   {map[string]any{"maxRounds": 99}, "pr_trigger_invalid"},
		"no title": {map[string]any{"title": " "}, "pr_trigger_invalid"},
	} {
		in := map[string]any{}
		for k, v := range body {
			in[k] = v
		}
		for k, v := range c.patch {
			in[k] = v
		}
		code, out := pt.do("full", http.MethodPost, prTriggersRoute, in)
		if code == http.StatusOK || c.code != "" && out["code"] != c.code {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	// Saved: the logins as ids, approved, its setup none
	v := pt.addTrigger(map[string]any{"authors": []string{"@alice", "Alice", "dependabot"}})
	tr, _ := pt.st.trigger(v["id"].(string))
	if len(tr.Authors) != 2 || tr.Authors[0].ID != 101 || !tr.Authors[1].Bot || tr.Run.Setup != runSetupNone || !tr.approved() ||
		tr.Repo != pt.repo || v["repo"] != nil || v["workspace"] != "w1" {
		t.Errorf("trigger %+v view %v", tr, v)
	}
	// Removed by the write role, with the version read
	if code, out := pt.do("full", http.MethodDelete, prTriggersRoute+"/"+tr.ID+"?updated=x", nil); code != http.StatusConflict || out["code"] != "pr_trigger_changed" {
		t.Errorf("stale remove = %d %v", code, out)
	}
	if code, out := pt.do("full", http.MethodDelete, prTriggersRoute+"/"+tr.ID+"?updated="+v["updated"].(string), nil); code != http.StatusOK {
		t.Errorf("remove = %d %v", code, out)
	}
}

func TestPRTriggerMakesReviewJobs(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 5, "maxRounds": 2})["id"].(string)
	after := at.Add(time.Minute)
	pt.prs(
		ghRepoPR{Number: 7, Created: after, HeadSHA: hexOf("a"), UserID: 101},
		ghRepoPR{Number: 8, Created: after, HeadSHA: hexOf("b"), UserID: 999},              // another author
		ghRepoPR{Number: 9, Created: after, HeadSHA: hexOf("c"), UserID: 101, Draft: true}, // a draft
		ghRepoPR{Number: 5, Created: at.Add(-time.Hour), HeadSHA: hexOf("d"), UserID: 101}, // opened before
	)
	pt.pollAt(at.Add(2 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("jobs %d", len(jobs))
	}
	j := jobs[0]
	if j.Title != "Review #7" || j.State != "todo" || j.Workspace != "w1" || j.Run.PR == nil || *j.Run.PR != (jobRunPR{Repo: "github.com/o/r", Number: 7, Head: hexOf("a")}) ||
		j.Run.Worktree != nil || j.Run.Setup != runSetupNone || j.Run.Mode == "bypass" {
		t.Fatalf("job %+v run %+v", j, j.Run)
	}
	if !strings.Contains(j.Prompt, "review it") || !strings.Contains(j.Prompt, "#7") || !strings.Contains(j.Prompt, hexOf("a")) ||
		!strings.Contains(j.Prompt, "ask add --job "+j.ID+" --review "+prReviewFile) {
		t.Errorf("prompt %q", j.Prompt)
	}
	// The prompt names what the checkout left out, the shell hooks' files too.
	for _, name := range []string{"AGENTS.md", ".envrc", ".tool-versions", "mise.toml", ".nvmrc", ".venv/", "git show HEAD:<path>"} {
		if !strings.Contains(j.Prompt, name) {
			t.Errorf("prompt does not name %s", name)
		}
	}
	if !pt.agent.dispatchApproved(j) || checkPRRun(j.Run) != nil {
		t.Error("the review job is not approved by its trigger")
	}
	if j.CI == nil || len(j.CI.Pins) != 1 || j.CI.Pins[0] != 7 {
		t.Errorf("pins %+v", j.CI)
	}
	// The same head is never reviewed twice
	pt.pollAt(at.Add(3 * time.Minute))
	if len(pt.triggerJobs(id)) != 1 {
		t.Fatal("reviewed twice")
	}
	// A new head: another round once the head is quiet and the round
	// before is over
	pt.prs(ghRepoPR{Number: 7, Created: after, HeadSHA: hexOf("e"), UserID: 101})
	pt.pollAt(at.Add(4 * time.Minute))
	if len(pt.triggerJobs(id)) != 1 {
		t.Fatal("a round while the first is to do")
	}
	if _, err := pt.agent.jobs.update(j.ID, "", func(j *job) error { j.State = "done"; return nil }); err != nil {
		t.Fatal(err)
	}
	pt.pollAt(at.Add(6 * time.Minute))
	if len(pt.triggerJobs(id)) != 1 {
		t.Fatal("a round before the head was quiet")
	}
	pt.pollAt(at.Add(10 * time.Minute))
	jobs = pt.triggerJobs(id)
	if len(jobs) != 2 {
		t.Fatalf("round 2: jobs %d", len(jobs))
	}
	r2 := jobs[0]
	if r2.Title != "Review #7 (round 2)" || r2.Run.PR.Head != hexOf("e") || !strings.Contains(r2.Prompt, hexOf("a")) {
		t.Errorf("round 2 %+v", r2)
	}
	// maxRounds: no third
	pt.agent.jobs.update(r2.ID, "", func(j *job) error { j.State = "done"; return nil })
	pt.prs(ghRepoPR{Number: 7, Created: after, HeadSHA: hexOf("f"), UserID: 101})
	pt.pollAt(at.Add(11 * time.Minute))
	pt.pollAt(at.Add(30 * time.Minute))
	if len(pt.triggerJobs(id)) != 2 {
		t.Error("past maxRounds")
	}
	// A closed pull request is forgotten
	pt.prs()
	pt.pollAt(at.Add(31 * time.Minute))
	if tr, _ := pt.st.trigger(id); len(tr.PRs) != 0 || tr.GHRepo != "github.com/o/r" || tr.Error != "" {
		t.Errorf("trigger %+v", tr)
	}
}

func TestPRTriggerAuthorRemovedUnapproves(t *testing.T) {
	pt := newPRTriggerTest(t)
	pt.user("bob", 202, "User")
	v := pt.addTrigger(map[string]any{"authors": []string{"alice", "bob"}})
	id := v["id"].(string)
	pt.prs(ghRepoPR{Number: 3, Created: pt.clock.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.pollAt(pt.clock.Add(2 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 1 || !pt.agent.dispatchApproved(jobs[0]) {
		t.Fatalf("jobs %v", jobs)
	}
	in := map[string]any{"title": "Reviews", "authors": []string{"bob"}, "prompt": "review it",
		"run": map[string]any{"kind": "claude", "postReview": "draft"}, "updated": v["updated"]}
	if code, out := pt.do("full", http.MethodPut, prTriggersRoute+"/"+id, in); code != http.StatusOK {
		t.Fatalf("change = %d %v", code, out)
	}
	if pt.agent.dispatchApproved(pt.stored(jobs[0].ID)) {
		t.Error("approved after its author left the allowlist")
	}
	// bob kept his id: not read again
	calls := 0
	for _, c := range pt.gh.calls() {
		if strings.Contains(strings.Join(c.Args, " "), "users/bob") {
			calls++
		}
	}
	if calls != 1 {
		t.Errorf("users/bob read %d times", calls)
	}
}

func TestPRTriggerWaitsForWorkspace(t *testing.T) {
	pt := newPRTriggerTest(t)
	id := pt.addTrigger(nil)["id"].(string)
	pt.prs(ghRepoPR{Number: 4, Created: pt.clock.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.setGroups()
	pt.snapshot()
	pt.pollAt(pt.clock.Add(2 * time.Minute))
	if len(pt.triggerJobs(id)) != 0 {
		t.Fatal("a job with no workspace open")
	}
	tr, _ := pt.st.trigger(id)
	st := tr.PRs[4]
	if st == nil || st.Made || st.Job == "" {
		t.Fatalf("recorded %+v", st)
	}
	pt.setGroups(repoGroup("w1", pt.repo))
	warmRepos(t, pt.jobsTest, 1)
	pt.pollAt(pt.clock.Add(3 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 1 || jobs[0].ID != st.Job {
		t.Fatalf("jobs %v, want %s", jobs, st.Job)
	}
	if tr, _ := pt.st.trigger(id); !tr.PRs[4].Made {
		t.Error("not marked made")
	}
}

func TestPRTriggerGhError(t *testing.T) {
	pt := newPRTriggerTest(t)
	id := pt.addTrigger(nil)["id"].(string)
	pt.pollAt(pt.clock.Add(time.Minute))
	tr, _ := pt.st.trigger(id)
	if tr.Error == "" || tr.LastPoll.IsZero() {
		t.Errorf("trigger %+v", tr)
	}
	// Off: never read
	before := len(pt.gh.calls())
	v := pt.viewTrigger(id)
	in := map[string]any{"title": "Reviews", "authors": []string{"alice"}, "prompt": "review it", "enabled": false,
		"run": map[string]any{"kind": "claude", "postReview": "draft"}, "updated": v["updated"]}
	if code, out := pt.do("full", http.MethodPut, prTriggersRoute+"/"+id, in); code != http.StatusOK {
		t.Fatalf("off = %d %v", code, out)
	}
	pt.pollAt(pt.clock.Add(time.Hour))
	if len(pt.gh.calls()) != before {
		t.Error("an off trigger read its pull requests")
	}
}

// Turning a trigger off never waits on GitHub: with its repository and
// authors as saved, it keeps their ids, gh signed out or not. Turning it
// back on reads them again.
func TestPRTriggerOffWithoutGitHub(t *testing.T) {
	pt := newPRTriggerTest(t)
	v := pt.addTrigger(nil)
	id := v["id"].(string)
	// The repository's cache gone and its GitHub repository unreadable, gh
	// answering nothing
	pt.agent.ci.mu.Lock()
	delete(pt.agent.ci.targets, "issue\x00"+pt.repo)
	pt.agent.ci.resolve = func(context.Context, string) (filesRoot, error) { return filesRoot{}, errNoRepo }
	pt.agent.ci.mu.Unlock()
	pt.gh.save(map[string]fakeGhReply{})
	before := len(pt.gh.calls())
	in := map[string]any{"title": "Reviews", "authors": []string{"alice"}, "prompt": "review it", "enabled": false,
		"run": map[string]any{"kind": "claude", "postReview": "draft"}, "updated": v["updated"]}
	code, out := pt.do("full", http.MethodPut, prTriggersRoute+"/"+id, in)
	if code != http.StatusOK {
		t.Fatalf("off = %d %v", code, out)
	}
	if tr, _ := pt.st.trigger(id); tr.Enabled || len(tr.Authors) != 1 || tr.Authors[0].ID != 101 {
		t.Errorf("trigger %+v", tr)
	}
	if n := len(pt.gh.calls()) - before; n != 0 {
		t.Errorf("gh called %d times", n)
	}
	// Another author, or on again: read, so refused without gh
	for _, change := range []map[string]any{{"authors": []string{"alice", "bob"}}, {"enabled": true}} {
		next := maps.Clone(in)
		maps.Copy(next, change)
		next["updated"] = out["trigger"].(map[string]any)["updated"]
		if code, _ := pt.do("full", http.MethodPut, prTriggersRoute+"/"+id, next); code == http.StatusOK {
			t.Errorf("%v saved without GitHub", change)
		}
	}
}

func TestPRTriggerRedoesRounds(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	v := pt.addTrigger(map[string]any{"quietMinutes": 5, "maxRounds": 1, "rereview": false})
	id := v["id"].(string)
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.pollAt(at.Add(2 * time.Minute))
	j1 := pt.triggerJobs(id)[0]
	// The head moved before the review started: the same round again, at
	// the new head once it is quiet, whatever rereview and maxRounds say
	pt.agent.abandonPRRound(j1, "moved", prMovedCode)
	if pt.stored(j1.ID).State != "abandoned" {
		t.Fatal("not ended")
	}
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("b"), UserID: 101})
	pt.pollAt(at.Add(3 * time.Minute))
	if len(pt.triggerJobs(id)) != 1 {
		t.Fatal("made again before the head was quiet")
	}
	pt.pollAt(at.Add(9 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 2 {
		t.Fatalf("jobs %d", len(jobs))
	}
	j2 := jobs[0]
	if j2.Title != "Review #7" || j2.Run.PR.Head != hexOf("b") || strings.Contains(j2.Prompt, "Round") || !pt.agent.dispatchApproved(j2) {
		t.Fatalf("again %+v", j2)
	}
	if pt.agent.dispatchApproved(pt.stored(j1.ID)) {
		t.Error("the ended job approved")
	}
	// The trigger changed while the job waited: ended, and made again
	// under the new approval
	in := map[string]any{"title": "Reviews", "authors": []string{"alice"}, "prompt": "review it closely", "quietMinutes": 5,
		"maxRounds": 1, "rereview": false, "run": map[string]any{"kind": "claude", "postReview": "draft"}, "updated": pt.viewTrigger(id)["updated"]}
	if code, out := pt.do("full", http.MethodPut, prTriggersRoute+"/"+id, in); code != http.StatusOK {
		t.Fatalf("change = %d %v", code, out)
	}
	pt.pollAt(at.Add(10 * time.Minute))
	jobs = pt.triggerJobs(id)
	if len(jobs) != 3 || pt.stored(j2.ID).State != "abandoned" {
		t.Fatalf("jobs %d, the stale one %s", len(jobs), pt.stored(j2.ID).State)
	}
	j3 := jobs[0]
	if !strings.Contains(j3.Prompt, "review it closely") || j3.Run.PR.Head != hexOf("b") || !pt.agent.dispatchApproved(j3) {
		t.Fatalf("after the change %+v", j3)
	}
	// Closed: the waiting job ends, and nothing is made again
	pt.prs()
	pt.pollAt(at.Add(11 * time.Minute))
	if pt.agent.dispatchApproved(pt.stored(j3.ID)) {
		t.Error("approved after the pull request closed")
	}
	pt.pollAt(at.Add(12 * time.Minute))
	if len(pt.triggerJobs(id)) != 3 || pt.stored(j3.ID).State != "abandoned" {
		t.Errorf("after closing: jobs %d, state %s", len(pt.triggerJobs(id)), pt.stored(j3.ID).State)
	}
	// A job that started is never ended by the trigger
	pt.prs(ghRepoPR{Number: 8, Created: at.Add(13 * time.Minute), HeadSHA: hexOf("c"), UserID: 101})
	pt.pollAt(at.Add(14 * time.Minute))
	j4 := pt.triggerJobs(id)[0]
	pt.agent.jobs.update(j4.ID, "", func(j *job) error { j.Agent = &jobAgent{Key: "k"}; return nil })
	pt.agent.abandonPRRound(j4, "moved", prMovedCode)
	if pt.stored(j4.ID).State != "todo" {
		t.Error("a started review ended")
	}
}

func (pt *prTriggerTest) viewTrigger(id string) map[string]any {
	pt.t.Helper()
	code, out := pt.do("full", http.MethodGet, prTriggersRoute, nil)
	if code != http.StatusOK {
		pt.t.Fatalf("list = %d %v", code, out)
	}
	for _, v := range out["triggers"].([]any) {
		if m := v.(map[string]any); m["id"] == id {
			return m
		}
	}
	pt.t.Fatalf("no trigger %s", id)
	return nil
}

func TestDecidePRRoundsBounds(t *testing.T) {
	now := time.Date(2026, 12, 19, 3, 0, 0, 0, time.UTC)
	tr := &prTrigger{Authors: []prAuthor{{ID: 1, Host: "github.com"}}, GHRepo: "github.com/o/r", Since: now.Add(-time.Hour),
		Rereview: true, QuietMinutes: 1, MaxRounds: 3}
	// An id read on another host is someone else there
	other := &prTrigger{Authors: []prAuthor{{ID: 1, Host: "ghe.example.com"}}, GHRepo: "github.com/o/r", Since: now.Add(-time.Hour)}
	decidePRRounds(other, []ghRepoPR{{Number: 1, Created: now, HeadSHA: hexOf("a"), UserID: 1}}, func(string) bool { return true }, now)
	if len(other.PRs) != 0 {
		t.Error("an author of another host taken")
	}
	var prs []ghRepoPR
	for n := 1; n <= prNewMost+3; n++ {
		prs = append(prs, ghRepoPR{Number: n, Created: now, HeadSHA: hexOf("a"), UserID: 1})
	}
	prs = append(prs, ghRepoPR{Number: 50, Created: now, HeadSHA: "nothex", UserID: 1})
	decidePRRounds(tr, prs, func(string) bool { return true }, now)
	if len(tr.PRs) != prNewMost {
		t.Fatalf("new %d", len(tr.PRs))
	}
	// Not made yet: no second round, whatever the head
	prs[0].HeadSHA = hexOf("b")
	decidePRRounds(tr, prs, func(string) bool { return true }, now.Add(time.Hour))
	if st := tr.PRs[1]; st.Round != 1 || st.Head != hexOf("a") {
		t.Errorf("round before made %+v", st)
	}
	// Rereview off: none
	tr.PRs[1].Made, tr.Rereview = true, false
	decidePRRounds(tr, prs, func(string) bool { return true }, now.Add(2*time.Hour))
	if tr.PRs[1].Round != 1 {
		t.Error("a round with rereview off")
	}
	// A list cut at prListMax forgets nothing
	tr.Rereview = true
	full := make([]ghRepoPR, prListMax)
	decidePRRounds(tr, full, func(string) bool { return true }, now.Add(3*time.Hour))
	if len(tr.PRs) == 0 {
		t.Error("forgot pull requests past the list's end")
	}
}

func TestCheckPRRun(t *testing.T) {
	ok := jobRun{Kind: "claude", Setup: runSetupNone, PostReview: "draft", PR: &jobRunPR{Repo: "github.com/o/r", Number: 1, Head: hexOf("a")},
		ApprovedFrom: &jobRunSource{Source: prTriggerSource, ID: "t"}}
	if err := checkPRRun(&ok); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(r *jobRun){
		"bypass":   func(r *jobRun) { r.Mode = "bypass" },
		"oc auto":  func(r *jobRun) { r.Kind, r.Mode = "opencode", "auto" },
		"setup":    func(r *jobRun) { r.Setup = runSetupFull },
		"worktree": func(r *jobRun) { r.Worktree = &jobRunTree{Branch: "x"} },
		"head":     func(r *jobRun) { r.PR = &jobRunPR{Repo: "github.com/o/r", Number: 1, Head: "HEAD"} },
		"number":   func(r *jobRun) { r.PR = &jobRunPR{Repo: "github.com/o/r", Head: hexOf("a")} },
		"repo":     func(r *jobRun) { r.PR = &jobRunPR{Repo: "o", Number: 1, Head: hexOf("a")} },
		"source":   func(r *jobRun) { r.ApprovedFrom = &jobRunSource{Source: scheduleSource} },
		"approval": func(r *jobRun) { r.ApprovedFrom = nil },
	} {
		r := ok
		r.PR = &jobRunPR{Repo: ok.PR.Repo, Number: ok.PR.Number, Head: ok.PR.Head}
		edit(&r)
		if err := checkPRRun(&r); err == nil {
			t.Errorf("%s: started", name)
		}
	}
}

func TestPRPollInterval(t *testing.T) {
	if prPollInterval(1) != prPollEvery {
		t.Error("one trigger")
	}
	if got := prPollInterval(maxPRTriggers); got < prPollEvery || time.Duration(maxPRTriggers)*time.Hour/got > prPollShare {
		t.Errorf("%d triggers every %s", maxPRTriggers, got)
	}
}

func TestPRAgentAtRest(t *testing.T) {
	for _, c := range []struct {
		live jobLive
		want bool
	}{
		{jobLive{Status: "idle"}, true},
		{jobLive{Status: "gone"}, true},
		{jobLive{Status: "idle", Background: "1 shell"}, false},
		{jobLive{Status: "background", Background: "1 shell"}, false},
		{jobLive{Status: "working"}, false},
		{jobLive{Status: "blocked"}, false},
		{jobLive{Status: "unknown"}, false},
	} {
		if got := prAgentAtRest(c.live); got != c.want {
			t.Errorf("%+v: %v", c.live, got)
		}
	}
}

// A round is marked made only once its job follows the pull request: a pin
// not saved is tried again on the same job, never a second one.
func TestPRTriggerPinsBeforeMade(t *testing.T) {
	pt := newPRTriggerTest(t)
	id := pt.addTrigger(nil)["id"].(string)
	pt.prs(ghRepoPR{Number: 5, Created: pt.clock.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.pollAt(pt.clock.Add(2 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("jobs %v", jobs)
	}
	// As a pin that failed to save leaves it
	pt.agent.jobs.setJobCI(jobs[0].ID, func(j *job) bool { j.CI.Pins = nil; return true })
	pt.st.updateTrigger(id, "", false, func(t *prTrigger) error { t.PRs[5].Made = false; return nil })
	pt.pollAt(pt.clock.Add(3 * time.Minute))
	again := pt.triggerJobs(id)
	if len(again) != 1 || again[0].ID != jobs[0].ID || again[0].CI == nil || !slices.Contains(again[0].CI.Pins, 5) {
		t.Fatalf("jobs %+v", again)
	}
	if tr, _ := pt.st.trigger(id); !tr.PRs[5].Made {
		t.Error("not marked made")
	}
}

func TestPRForgetClosed(t *testing.T) {
	track := func(nums ...int) map[int]*prTriggerPR {
		m := map[int]*prTriggerPR{}
		for _, n := range nums {
			m[n] = &prTriggerPR{}
		}
		return m
	}
	list := func(from, to int) []ghRepoPR {
		var out []ghRepoPR
		for n := to; n >= from; n-- {
			out = append(out, ghRepoPR{Number: n})
		}
		return out
	}
	keys := func(m map[int]*prTriggerPR) []int {
		out := slices.Collect(maps.Keys(m))
		slices.Sort(out)
		return out
	}
	// Not cut: every one missing is closed
	m := track(1, 5, 9)
	prForgetClosed(m, list(5, 6))
	if got := keys(m); !slices.Equal(got, []int{5}) {
		t.Errorf("short list: %v", got)
	}
	// Cut at prListMax (101..200 open): 250 is newer than the oldest
	// listed, so closed; 50 may be open beyond the page
	m = track(50, 150, 250)
	prForgetClosed(m, list(101, 100+prListMax))
	if got := keys(m); !slices.Equal(got, []int{50, 150}) {
		t.Errorf("full list: %v", got)
	}
	// Beyond prTrackedMost, the oldest not listed go first
	m = track()
	for n := 1; n <= prTrackedMost+5; n++ {
		m[n] = &prTriggerPR{}
	}
	page := list(prTrackedMost+5-prListMax+1, prTrackedMost+5)
	prForgetClosed(m, page)
	if got := keys(m); len(got) != prTrackedMost || got[0] != 6 {
		t.Errorf("bounded: %d kept from %d", len(got), got[0])
	}
}

// A pull request turned back to a draft while its review waits: the job is
// ended before it starts, and the same round made again once it is ready.
func TestPRTriggerDraftHoldsRound(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 5, "maxRounds": 1})["id"].(string)
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.pollAt(at.Add(2 * time.Minute))
	j1 := pt.triggerJobs(id)[0]
	if !pt.agent.dispatchApproved(j1) {
		t.Fatal("not approved")
	}
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101, Draft: true})
	pt.pollAt(at.Add(3 * time.Minute))
	if pt.agent.dispatchApproved(pt.stored(j1.ID)) {
		t.Error("approved while a draft")
	}
	pt.pollAt(at.Add(4 * time.Minute))
	if got := pt.stored(j1.ID).State; got != "abandoned" || len(pt.triggerJobs(id)) != 1 {
		t.Fatalf("state %s, jobs %d", got, len(pt.triggerJobs(id)))
	}
	// Ready again: the same round, not another one
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.pollAt(at.Add(10 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 2 || !pt.agent.dispatchApproved(jobs[0]) {
		t.Fatalf("jobs %d", len(jobs))
	}
	if tr, _ := pt.st.trigger(id); tr.PRs[7].Round != 1 {
		t.Errorf("round %d", tr.PRs[7].Round)
	}
}

// The agent that posts its own review posts it on the commit it reviewed.
func TestPRReviewPromptPost(t *testing.T) {
	p := runParams{PR: 7, GHRepo: "github.com/o/r", Head: hexOf("a"), Job: "j"}
	got := prReviewPrompt("Review it.", "post", p)
	want := "gh api --method POST --hostname github.com repos/o/r/pulls/7/reviews -f commit_id=" + hexOf("a") +
		" -f event=COMMENT -F body=@<file>"
	if !strings.Contains(got, want) || strings.Contains(got, "ask add") {
		t.Errorf("prompt %q", got)
	}
}

// A round whose job ends before the trigger marked it made is made again,
// and a job whose round is to be made again is no longer approved (a stop
// between the mark and the job's end).
func TestPRTriggerRedoMarks(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 5, "rereview": false})["id"].(string)
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.pollAt(at.Add(2 * time.Minute))
	j := pt.triggerJobs(id)[0]
	pt.st.updateTrigger(id, "", false, func(t *prTrigger) error { t.PRs[7].Made = false; return nil })
	pt.agent.abandonPRRound(j, "moved", prMovedCode)
	tr, _ := pt.st.trigger(id)
	if st := tr.PRs[7]; !st.Made || !st.Redo {
		t.Fatalf("round %+v", st)
	}
	// Redo recorded, the job not ended yet (a stop in between): unapproved
	src := prTriggerTemplates{pt.st}
	pt.st.updateTrigger(id, "", false, func(t *prTrigger) error { t.PRs[7].Redo = false; return nil })
	if !src.runParamsOK(id, j.Run.ApprovedFrom.Params) {
		t.Fatal("the round's job unapproved before the mark")
	}
	pt.st.updateTrigger(id, "", false, func(t *prTrigger) error { t.PRs[7].Redo = true; return nil })
	if src.runParamsOK(id, j.Run.ApprovedFrom.Params) {
		t.Error("a round to make again approved")
	}
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.pollAt(at.Add(9 * time.Minute))
	if tr, _ := pt.st.trigger(id); tr.PRs[7].Redo || tr.PRs[7].Job == j.ID || tr.PRs[7].Round != 1 {
		t.Errorf("not made again: %+v", tr.PRs[7])
	}
}

// A save whose author reads end after its time is up saves nothing.
func TestPRTriggerAuthorsPastDeadline(t *testing.T) {
	pt := newPRTriggerTest(t)
	most := prAuthorResolveMost
	prAuthorResolveMost = 50 * time.Millisecond
	t.Cleanup(func() { prAuthorResolveMost = most })
	pt.gh.reply("api --method=GET --hostname=github.com users/slow --jq="+ghUserJq,
		fakeGhReply{Out: `{"id":303,"login":"slow","type":"User"}`, SleepMS: 300})
	in := map[string]any{"title": "Reviews", "workspace": "w1", "authors": []string{"slow"}, "prompt": "review it",
		"run": map[string]any{"kind": "claude", "postReview": "draft"}}
	if code, out := pt.do("full", http.MethodPost, prTriggersRoute, in); code == http.StatusOK {
		t.Fatalf("saved past its time: %v", out)
	}
	if list, _, _ := pt.st.triggers(); len(list) != 0 {
		t.Errorf("triggers %d", len(list))
	}
}

// A moved head's round is marked to redo while its job still holds the
// lease, before the failure is recorded: a stop between the two leaves the
// job unapproved, so a round of the trigger ends it and makes the round
// again, rereview off.
func TestPRTriggerRedoBeforeFailure(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 5, "rereview": false})["id"].(string)
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("a"), UserID: 101})
	pt.pollAt(at.Add(2 * time.Minute))
	j := pt.triggerJobs(id)[0]
	self := askSelfClaim()
	if _, err := pt.agent.jobs.takeLease(j.ID, runDigest(j), jobLease{At: at, PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken}); err != nil {
		t.Fatal(err)
	}
	if !pt.agent.redoPRRound(j) {
		t.Fatal("not recorded")
	}
	if tr, _ := pt.st.trigger(id); !tr.PRs[7].Redo || pt.agent.dispatchApproved(pt.agent.jobs.mustJob(t, j.ID)) {
		t.Fatalf("round %+v", tr.PRs[7])
	}
	// The stop: the lease is undone on the next start, the failure never
	// recorded
	pt.agent.jobs.update(j.ID, "", func(j *job) error { j.Dispatch = nil; return nil })
	pt.prs(ghRepoPR{Number: 7, Created: at.Add(time.Minute), HeadSHA: hexOf("b"), UserID: 101})
	pt.pollAt(at.Add(3 * time.Minute))
	pt.pollAt(at.Add(9 * time.Minute))
	if got := pt.agent.jobs.mustJob(t, j.ID); got.State != "abandoned" {
		t.Errorf("old job %s", got.State)
	}
	if tr, _ := pt.st.trigger(id); tr.PRs[7].Job == j.ID || tr.PRs[7].Head != hexOf("b") || tr.PRs[7].Round != 1 {
		t.Errorf("not made again: %+v", tr.PRs[7])
	}
}
