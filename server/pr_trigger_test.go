package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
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
	s.agent.runSources[prTriggerSource] = prTriggerTemplates{s: s.st}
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
	pt.gh.reply(listPRsArgs, fakeGhReply{Out: string(b)})
}

// listPRsArgs is the gh call that lists o/r's open pull requests.
var listPRsArgs = "api --method=GET --hostname=github.com repos/o/r/pulls?state=open&sort=created&direction=desc&per_page=100 --jq=" + ghRepoPRsJq

// openPR is pull request n by alice into main, opened at created, at head.
func openPR(n int, created time.Time, head string) ghRepoPR {
	return ghRepoPR{Number: n, Created: created, HeadSHA: head, Base: "main", UserID: 101, Login: "alice"}
}

// triggerBody is a trigger's input: base main, its prompt with variables,
// claude in a tab.
func triggerBody(patch map[string]any) map[string]any {
	in := map[string]any{"title": "Reviews", "workspace": "w1", "authors": []string{"alice"}, "base": "main",
		"prompt": "/atk:review {pr} --comment", "run": map[string]any{"kind": "claude"}}
	maps.Copy(in, patch)
	return in
}

func (pt *prTriggerTest) addTrigger(patch map[string]any) map[string]any {
	pt.t.Helper()
	code, out := pt.do("full", http.MethodPost, prTriggersRoute, triggerBody(patch))
	if code != http.StatusOK {
		pt.t.Fatalf("add = %d %v", code, out)
	}
	return out["trigger"].(map[string]any)
}

// change saves trigger id with patch over triggerBody, as read now.
func (pt *prTriggerTest) change(id string, patch map[string]any) (int, map[string]any) {
	pt.t.Helper()
	in := triggerBody(patch)
	delete(in, "workspace")
	in["updated"] = pt.viewTrigger(id)["updated"]
	return pt.do("full", http.MethodPut, prTriggersRoute+"/"+id, in)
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

func hexOf(c string) string { return strings.Repeat(c, 40) }

// The CLI cannot make a job that passes for a trigger's.
func TestPRTriggerJobNotFromTheCLI(t *testing.T) {
	pt := newPRTriggerTest(t)
	pt.user("alice", 101, "User")
	id := pt.addTrigger(nil)["id"].(string)
	code, out := pt.do("socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "x", "createdBy": " " + prTriggerSource + ":" + id})
	if code != http.StatusCreated {
		t.Fatalf("add = %d %v", code, out)
	}
	if j := out["job"].(map[string]any); j["createdBy"] != "cli" {
		t.Errorf("createdBy %v", j["createdBy"])
	}
	if jobs := pt.triggerJobs(id); len(jobs) != 0 {
		t.Errorf("the trigger lists it: %+v", jobs)
	}
}

func TestPRTriggerRoutesPermissions(t *testing.T) {
	pt := newPRTriggerTest(t)
	body := triggerBody(nil)
	for _, as := range []string{"socket", "bridge", "bridge-full:none", "bridge-full:basic", "bridge-full:socket", "view"} {
		if code, out := pt.do(as, http.MethodPost, prTriggersRoute, body); code != http.StatusForbidden || as != "view" && out["code"] != "run_user_only" {
			t.Errorf("create as %s = %d %v", as, code, out)
		}
	}
	if code, _ := pt.do("view", http.MethodGet, prTriggersRoute, nil); code != http.StatusForbidden {
		t.Errorf("a view-only device read the triggers: %d", code)
	}
	long := strings.Repeat("x", runPromptMax-prVarMaxLen("url")+1) + "{url}"
	for name, c := range map[string]struct {
		patch map[string]any
		code  string
	}{
		"bypass":       {map[string]any{"run": map[string]any{"kind": "claude", "mode": "bypass"}}, "pr_trigger_bypass"},
		"oc auto":      {map[string]any{"run": map[string]any{"kind": "opencode", "mode": "auto"}}, "pr_trigger_bypass"},
		"check":        {map[string]any{"run": map[string]any{"kind": "claude", "branch": "x", "check": true}}, "run_invalid"},
		"afterCheck":   {map[string]any{"run": map[string]any{"kind": "claude", "branch": "x", "afterCheck": true}}, "run_invalid"},
		"post":         {map[string]any{"run": map[string]any{"kind": "claude", "postReview": "draft"}}, "run_invalid"},
		"unknown var":  {map[string]any{"prompt": "review {title}"}, "pr_trigger_placeholder"},
		"lone brace":   {map[string]any{"prompt": "review } it"}, "pr_trigger_placeholder"},
		"open brace":   {map[string]any{"prompt": "review {pr"}, "pr_trigger_placeholder"},
		"too long":     {map[string]any{"prompt": long}, "prompt_too_long"},
		"shell":        {map[string]any{"prompt": " !rm -rf ."}, "run_prompt"},
		"no base":      {map[string]any{"base": ""}, "pr_trigger_invalid"},
		"bad base":     {map[string]any{"base": "a..b"}, "pr_trigger_invalid"},
		"long base":    {map[string]any{"base": strings.Repeat("b", maxBranchName-len("refs/remotes/upstream/")+1)}, "pr_trigger_invalid"},
		"shell base":   {map[string]any{"base": "!release", "prompt": " {base} now"}, "run_prompt"},
		"other base":   {map[string]any{"run": map[string]any{"kind": "claude", "branch": "r", "base": "dev"}}, "pr_trigger_invalid"},
		"long branch":  {map[string]any{"run": map[string]any{"kind": "claude", "branch": strings.Repeat("b", maxBranchName-10)}}, "pr_trigger_invalid"},
		"no run":       {map[string]any{"run": nil}, "pr_trigger_invalid"},
		"authors":      {map[string]any{"authors": []string{}}, "pr_trigger_invalid"},
		"login":        {map[string]any{"authors": []string{"a b"}}, "pr_trigger_invalid"},
		"unknown":      {map[string]any{"authors": []string{"nobody"}}, ""},
		"no repo":      {map[string]any{"workspace": "nope"}, "schedule_no_repo"},
		"rounds":       {map[string]any{"maxRounds": 99}, "pr_trigger_invalid"},
		"no title":     {map[string]any{"title": " "}, "pr_trigger_invalid"},
		"long title":   {map[string]any{"title": strings.Repeat("t", prTitleMost+1)}, "pr_trigger_invalid"},
		"empty prompt": {map[string]any{"prompt": " "}, "run_prompt"},
	} {
		code, out := pt.do("full", http.MethodPost, prTriggersRoute, triggerBody(c.patch))
		if code == http.StatusOK || c.code != "" && out["code"] != c.code {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	// The same base in the middle of the prompt is no shell command
	if v := pt.addTrigger(map[string]any{"base": "!release", "prompt": "Review {base}"}); v["base"] != "!release" {
		t.Errorf("base in the prompt: %v", v)
	}
	// Saved: the logins as ids, approved, of the event kind, its setup none
	v := pt.addTrigger(map[string]any{"authors": []string{"@alice", "Alice", "dependabot"}})
	tr, _ := pt.st.trigger(v["id"].(string))
	if len(tr.Authors) != 2 || tr.Authors[0].ID != 101 || !tr.Authors[1].Bot || tr.Run.Setup != runSetupNone || !tr.approved() ||
		tr.Rule != prEventRule || tr.Base != "main" || tr.Repo != pt.repo || v["repo"] != nil || v["workspace"] != "w1" || v["base"] != "main" {
		t.Errorf("trigger %+v view %v", tr, v)
	}
	// A worktree: setup none unless asked for, the base the trigger's
	wt := pt.addTrigger(map[string]any{"run": map[string]any{"kind": "claude", "branch": "review"}})
	tr, _ = pt.st.trigger(wt["id"].(string))
	if tr.Run.Setup != runSetupNone || tr.Run.Worktree == nil || tr.Run.Worktree.Base != "main" {
		t.Errorf("worktree run %+v", tr.Run)
	}
	full := pt.addTrigger(map[string]any{"run": map[string]any{"kind": "claude", "branch": "review", "base": "main", "setup": "full"}})
	if tr, _ = pt.st.trigger(full["id"].(string)); tr.Run.Setup != runSetupFull {
		t.Errorf("setup asked for: %+v", tr.Run)
	}
	// A tab never runs a setup
	tab := pt.addTrigger(map[string]any{"run": map[string]any{"kind": "claude", "setup": "full"}})
	if tr, _ = pt.st.trigger(tab["id"].(string)); tr.Run.Setup != runSetupNone {
		t.Errorf("tab with a setup: %+v", tr.Run)
	}
	// Removed by the write role, with the version read
	id := v["id"].(string)
	if code, out := pt.do("full", http.MethodDelete, prTriggersRoute+"/"+id+"?updated=x", nil); code != http.StatusConflict || out["code"] != "pr_trigger_changed" {
		t.Errorf("stale remove = %d %v", code, out)
	}
	if code, out := pt.do("full", http.MethodDelete, prTriggersRoute+"/"+id+"?updated="+v["updated"].(string), nil); code != http.StatusOK {
		t.Errorf("remove = %d %v", code, out)
	}
}

func TestPRTriggerMakesJobs(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	prompt := "/atk:review {pr} --comment ({head7} {repo} {base} {author} r{round} {url}) {{ok}}"
	id := pt.addTrigger(map[string]any{"quietMinutes": 5, "maxRounds": 2, "prompt": prompt,
		"run": map[string]any{"kind": "claude", "branch": "review"}})["id"].(string)
	after := at.Add(time.Minute)
	other := openPR(8, after, hexOf("b"))
	other.UserID = 999
	draft := openPR(9, after, hexOf("c"))
	draft.Draft = true
	dev := openPR(10, after, hexOf("d"))
	dev.Base = "dev"
	pt.prs(openPR(7, after, hexOf("a")), other, draft, dev, openPR(5, at.Add(-time.Hour), hexOf("d")))
	pt.pollAt(at.Add(2 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("jobs %d", len(jobs))
	}
	j := jobs[0]
	want := "/atk:review 7 --comment (aaaaaaa o/r main alice r1 https://github.com/o/r/pull/7) {ok}"
	if j.Title != "Reviews · PR #7" || j.Prompt != want || j.State != "todo" || j.Workspace != "w1" ||
		j.Run.Worktree == nil || j.Run.Worktree.Branch != "review-pr7-r1-"+j.ID[:6] || j.Run.Worktree.Base != "main" ||
		j.Run.Setup != runSetupNone || len(j.Run.LegacyPR) != 0 {
		t.Fatalf("job %+v prompt %q run %+v", j, j.Prompt, j.Run)
	}
	if p := j.Run.ApprovedFrom.Params; p.Event != prEventOpened || p.Base != "main" || p.Login != "alice" || p.Round != 1 {
		t.Errorf("params %+v", p)
	}
	if !pt.agent.dispatchApproved(j) {
		t.Error("the job is not approved by its trigger")
	}
	if j.CI == nil || len(j.CI.Pins) != 1 || j.CI.Pins[0] != 7 {
		t.Errorf("pins %+v", j.CI)
	}
	// Nothing of the review kind: no file, no worktree of the pull request
	if strings.Contains(j.Prompt, "TERMOTE_REVIEW") || strings.Contains(j.Prompt, "checked out") {
		t.Errorf("prompt %q", j.Prompt)
	}
	// The same head never makes a job twice
	pt.pollAt(at.Add(3 * time.Minute))
	if len(pt.triggerJobs(id)) != 1 {
		t.Fatal("made twice")
	}
	// A new head: another round once the head is quiet and the round
	// before is over
	pt.prs(openPR(7, after, hexOf("e")))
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
	if r2.Title != "Reviews · PR #7 (round 2)" || !strings.Contains(r2.Prompt, "eeeeeee") || !strings.Contains(r2.Prompt, " r2 ") ||
		r2.Run.Worktree.Branch != "review-pr7-r2-"+r2.ID[:6] || r2.Run.ApprovedFrom.Params.Event != prEventHead {
		t.Errorf("round 2 %+v %q", r2.Run.Worktree, r2.Prompt)
	}
	// maxRounds: no third
	pt.agent.jobs.update(r2.ID, "", func(j *job) error { j.State = "done"; return nil })
	pt.prs(openPR(7, after, hexOf("f")))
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

// A pull request opened again at the same head, or two triggers of the same
// branch, never make the same branch name.
func TestPRTriggerBranchNamesDiffer(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	run := map[string]any{"kind": "claude", "branch": "review"}
	a := pt.addTrigger(map[string]any{"run": run})["id"].(string)
	b := pt.addTrigger(map[string]any{"run": run, "title": "Other"})["id"].(string)
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(2 * time.Minute))
	pt.prs()
	pt.pollAt(at.Add(3 * time.Minute))
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	// Opened again at the same head: a new round 1, a new job
	pt.pollAt(at.Add(4 * time.Minute))
	names := map[string]bool{}
	n := 0
	for _, id := range []string{a, b} {
		for _, j := range pt.triggerJobs(id) {
			names[j.Run.Worktree.Branch] = true
			n++
		}
	}
	if n != 4 || len(names) != 4 {
		t.Errorf("%d jobs, branches %v", n, names)
	}
}

func TestPRTriggerAuthorRemovedUnapproves(t *testing.T) {
	pt := newPRTriggerTest(t)
	pt.user("bob", 202, "User")
	id := pt.addTrigger(map[string]any{"authors": []string{"alice", "bob"}})["id"].(string)
	pt.prs(openPR(3, pt.clock.Add(time.Minute), hexOf("a")))
	pt.pollAt(pt.clock.Add(2 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 1 || !pt.agent.dispatchApproved(jobs[0]) {
		t.Fatalf("jobs %v", jobs)
	}
	if code, out := pt.change(id, map[string]any{"authors": []string{"bob"}}); code != http.StatusOK {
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
	pt.prs(openPR(4, pt.clock.Add(time.Minute), hexOf("a")))
	pt.setGroups()
	pt.snapshot()
	pt.pollAt(pt.clock.Add(2 * time.Minute))
	if len(pt.triggerJobs(id)) != 0 {
		t.Fatal("a job with no workspace open")
	}
	tr, _ := pt.st.trigger(id)
	st := tr.PRs[4]
	if st == nil || st.Made || st.Job == "" || st.Event != prEventOpened {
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

// A round whose job was not made yet (no workspace open) when its pull
// request moved to another head is made at the new head, once quiet, as
// the same round, even with further rounds off.
func TestPRTriggerUnmadeRoundMovesHead(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 5, "maxRounds": 1, "rereview": false})["id"].(string)
	pt.prs(openPR(4, at.Add(time.Minute), hexOf("a")))
	pt.setGroups()
	pt.snapshot()
	pt.pollAt(at.Add(2 * time.Minute))
	tr, _ := pt.st.trigger(id)
	old := tr.PRs[4].Job
	pt.prs(openPR(4, at.Add(time.Minute), hexOf("b")))
	pt.pollAt(at.Add(3 * time.Minute))
	if tr, _ := pt.st.trigger(id); !tr.PRs[4].Stale || tr.PRs[4].Made {
		t.Fatalf("not retired %+v", tr.PRs[4])
	}
	// The workspace opens before the head is quiet: no job at the old head
	pt.setGroups(repoGroup("w1", pt.repo))
	warmRepos(t, pt.jobsTest, 1)
	pt.pollAt(at.Add(5 * time.Minute))
	if jobs := pt.triggerJobs(id); len(jobs) != 0 {
		t.Fatalf("a job at the old head %v", jobs)
	}
	pt.pollAt(at.Add(9 * time.Minute))
	pt.pollAt(at.Add(10 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 1 || jobs[0].ID == old || jobs[0].Run.ApprovedFrom.Params.Head != hexOf("b") ||
		jobs[0].Run.ApprovedFrom.Params.Round != 1 || !pt.agent.dispatchApproved(pt.stored(jobs[0].ID)) {
		t.Fatalf("jobs %+v", jobs)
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
	if code, out := pt.change(id, map[string]any{"enabled": false}); code != http.StatusOK {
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
	id := pt.addTrigger(nil)["id"].(string)
	// The repository's cache gone and its GitHub repository unreadable, gh
	// answering nothing
	pt.agent.ci.mu.Lock()
	delete(pt.agent.ci.targets, "issue\x00"+pt.repo)
	pt.agent.ci.resolve = func(context.Context, string) (filesRoot, error) { return filesRoot{}, errNoRepo }
	pt.agent.ci.mu.Unlock()
	pt.gh.save(map[string]fakeGhReply{})
	before := len(pt.gh.calls())
	code, out := pt.change(id, map[string]any{"enabled": false})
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
	for _, patch := range []map[string]any{{"authors": []string{"alice", "bob"}, "enabled": false}, {"enabled": true}} {
		if code, _ := pt.change(id, patch); code == http.StatusOK {
			t.Errorf("%v saved without GitHub", patch)
		}
	}
}

// A job waiting to start that is no longer approved ends (abandoned): its
// round is over, and only a new head makes another. One that started is
// never ended by the trigger.
func TestPRTriggerStaleJobsEnd(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 5})["id"].(string)
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(2 * time.Minute))
	j1 := pt.triggerJobs(id)[0]
	// The trigger changed while the job waited: ended, not made again at
	// the same head
	if code, out := pt.change(id, map[string]any{"prompt": "/atk:review {pr}", "quietMinutes": 5}); code != http.StatusOK {
		t.Fatalf("change = %d %v", code, out)
	}
	pt.pollAt(at.Add(3 * time.Minute))
	if got := pt.stored(j1.ID); got.State != "abandoned" || len(pt.triggerJobs(id)) != 1 {
		t.Fatalf("state %s jobs %d", got.State, len(pt.triggerJobs(id)))
	}
	if ev := pt.stored(j1.ID).Events; len(ev) == 0 || !strings.Contains(ev[len(ev)-1].Text, "before the job started") {
		t.Errorf("events %+v", ev)
	}
	// A new head makes the next round under the new template
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("b")))
	pt.pollAt(at.Add(4 * time.Minute))
	pt.pollAt(at.Add(10 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 2 || jobs[0].Prompt != "/atk:review 7" || !pt.agent.dispatchApproved(jobs[0]) {
		t.Fatalf("jobs %d %q", len(jobs), jobs[0].Prompt)
	}
	// Closed: the waiting job ends
	pt.prs()
	pt.pollAt(at.Add(11 * time.Minute))
	pt.pollAt(at.Add(12 * time.Minute))
	if got := pt.stored(jobs[0].ID).State; got != "abandoned" {
		t.Errorf("after closing: %s", got)
	}
	// A job that started is never ended
	pt.prs(openPR(8, at.Add(13*time.Minute), hexOf("c")))
	pt.pollAt(at.Add(14 * time.Minute))
	j4 := pt.triggerJobs(id)[0]
	pt.agent.jobs.update(j4.ID, "", func(j *job) error { j.Agent = &jobAgent{Key: "k"}; return nil })
	pt.prs()
	pt.pollAt(at.Add(15 * time.Minute))
	if pt.stored(j4.ID).State != "todo" {
		t.Error("a started job ended")
	}
}

// A pull request turned back to a draft while its job waits: the job waits
// with it, unapproved, and starts once the pull request is ready again.
func TestPRTriggerDraftHoldsRound(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 5, "maxRounds": 1})["id"].(string)
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(2 * time.Minute))
	j1 := pt.triggerJobs(id)[0]
	draft := openPR(7, at.Add(time.Minute), hexOf("a"))
	draft.Draft = true
	pt.prs(draft)
	pt.pollAt(at.Add(3 * time.Minute))
	pt.pollAt(at.Add(4 * time.Minute))
	if got := pt.stored(j1.ID); got.State != "todo" || pt.agent.dispatchApproved(got) {
		t.Fatalf("while a draft: %s", got.State)
	}
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(10 * time.Minute))
	if got := pt.stored(j1.ID); got.State != "todo" || !pt.agent.dispatchApproved(got) || len(pt.triggerJobs(id)) != 1 {
		t.Fatalf("ready again: %s, jobs %d", got.State, len(pt.triggerJobs(id)))
	}
}

// A pull request ready again at another head than its waiting job's ends
// that job; the new head makes the next round, even with rereview off.
func TestPRTriggerDraftNewHeadMakesRound(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 5, "maxRounds": 1, "rereview": false})["id"].(string)
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(2 * time.Minute))
	j1 := pt.triggerJobs(id)[0]
	draft := openPR(7, at.Add(time.Minute), hexOf("b"))
	draft.Draft = true
	pt.prs(draft)
	pt.pollAt(at.Add(3 * time.Minute))
	pt.pollAt(at.Add(4 * time.Minute))
	if got := pt.stored(j1.ID); got.State != "todo" {
		t.Fatalf("while a draft: %s", got.State)
	}
	// Ready at the head pushed while a draft
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("b")))
	pt.pollAt(at.Add(5 * time.Minute))
	if got := pt.stored(j1.ID); pt.agent.dispatchApproved(got) {
		t.Fatal("the job of the old head still approved")
	}
	pt.pollAt(at.Add(6 * time.Minute))
	if got := pt.stored(j1.ID); got.State != "abandoned" {
		t.Fatalf("old head's job: %s", got.State)
	}
	// Quiet since the push (3 min), then the new round
	pt.pollAt(at.Add(9 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 2 {
		t.Fatalf("jobs %d", len(jobs))
	}
	j2 := jobs[0]
	if j2.ID == j1.ID {
		j2 = jobs[1]
	}
	if !strings.Contains(j2.Title, "(round 2)") || j2.Run.ApprovedFrom.Params.Head != hexOf("b") ||
		!pt.agent.dispatchApproved(pt.stored(j2.ID)) {
		t.Errorf("new round %q %+v", j2.Title, j2.Run.ApprovedFrom.Params)
	}
	// Ready at the same head as its job: that job stays (TestPRTriggerDraftHoldsRound)
}

// A waiting job held by its draft still ends when its trigger is turned
// off: the hold covers the draft only.
func TestPRTriggerDraftHoldEndsWhenOff(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(nil)["id"].(string)
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(2 * time.Minute))
	j1 := pt.triggerJobs(id)[0]
	draft := openPR(7, at.Add(time.Minute), hexOf("a"))
	draft.Draft = true
	pt.prs(draft)
	pt.pollAt(at.Add(3 * time.Minute))
	if got := pt.stored(j1.ID); got.State != "todo" {
		t.Fatalf("while a draft: %s", got.State)
	}
	if code, out := pt.change(id, map[string]any{"enabled": false}); code != http.StatusOK {
		t.Fatalf("off: %d %v", code, out)
	}
	pt.pollAt(at.Add(4 * time.Minute))
	if got := pt.stored(j1.ID); got.State != "abandoned" {
		t.Errorf("held past the trigger turned off: %s", got.State)
	}
}

// A pull request moved to another base while its job waits leaves that job
// unapproved, and the round ends.
func TestPRTriggerBaseMovedEndsJob(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(nil)["id"].(string)
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(2 * time.Minute))
	j1 := pt.triggerJobs(id)[0]
	if !pt.agent.dispatchApproved(pt.stored(j1.ID)) {
		t.Fatal("not approved")
	}
	moved := openPR(7, at.Add(time.Minute), hexOf("a"))
	moved.Base = "dev"
	pt.prs(moved)
	// The read records the move; the next round ends the job
	pt.pollAt(at.Add(3 * time.Minute))
	pt.pollAt(at.Add(4 * time.Minute))
	if got := pt.stored(j1.ID); got.State != "abandoned" {
		t.Errorf("job of a pull request into another base: %s", got.State)
	}
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(5 * time.Minute))
	if n := len(pt.triggerJobs(id)); n != 1 {
		t.Errorf("back on the base at the same head made %d jobs", n)
	}
}

func TestDecidePRRounds(t *testing.T) {
	now := time.Date(2026, 12, 19, 3, 0, 0, 0, time.UTC)
	tr := &prTrigger{ID: "t", Authors: []prAuthor{{ID: 1, Host: "github.com"}}, GHRepo: "github.com/o/r", Base: "main",
		Since: now.Add(-time.Hour), Rereview: true, QuietMinutes: 1, MaxRounds: 3}
	var skips []string
	skipped := func(id string, n int, why, key string) { skips = append(skips, fmt.Sprintf("%d %s", n, why)) }
	all := func(string) prRoundState { return prRoundOver }
	pr := func(n int, head string) ghRepoPR {
		return ghRepoPR{Number: n, Created: now, HeadSHA: head, Base: "main", UserID: 1, Login: "alice"}
	}
	// An id read on another host is someone else there
	other := &prTrigger{Authors: []prAuthor{{ID: 1, Host: "ghe.example.com"}}, GHRepo: "github.com/o/r", Base: "main", Since: now.Add(-time.Hour)}
	decidePRRounds(other, []ghRepoPR{pr(1, hexOf("a"))}, all, now, skipped)
	if len(other.PRs) != 0 {
		t.Error("an author of another host taken")
	}
	var prs []ghRepoPR
	for n := 1; n <= prNewMost+3; n++ {
		prs = append(prs, pr(n, hexOf("a")))
	}
	decidePRRounds(tr, prs, all, now, skipped)
	if len(tr.PRs) != prNewMost {
		t.Fatalf("new %d", len(tr.PRs))
	}
	if st := tr.PRs[1]; st.Event != prEventOpened || st.Base != "main" || st.Login != "alice" || len(st.Job) != jobIDLen {
		t.Errorf("round %+v", st)
	}
	// Not made yet: no second round, whatever the head; the round moves to
	// the new head once quiet, with a job of its own
	first := tr.PRs[1].Job
	prs[0].HeadSHA = hexOf("b")
	decidePRRounds(tr, prs, all, now.Add(time.Hour), skipped)
	if st := tr.PRs[1]; st.Round != 1 || st.Head != hexOf("a") || !st.Stale {
		t.Errorf("round before made %+v", st)
	}
	decidePRRounds(tr, prs, all, now.Add(2*time.Hour), skipped)
	if st := tr.PRs[1]; st.Round != 1 || st.Head != hexOf("b") || st.Stale || st.Made || st.Job == first {
		t.Errorf("round moved %+v", st)
	}
	// Rereview off: none
	tr.PRs[1].Made, tr.Rereview = true, false
	prs[0].HeadSHA = hexOf("c")
	decidePRRounds(tr, prs, all, now.Add(3*time.Hour), skipped)
	decidePRRounds(tr, prs, all, now.Add(4*time.Hour), skipped)
	if tr.PRs[1].Round != 1 {
		t.Error("a round with rereview off")
	}
	// Another base, or values the variables do not take: no round, a skip
	// each; read again, a new head that checks makes it
	tr.Rereview = true
	if len(skips) != 0 {
		t.Fatalf("skips %v", skips)
	}
	tr2 := &prTrigger{ID: "t2", Authors: tr.Authors, GHRepo: "github.com/o/r", Base: "main", Since: now.Add(-time.Hour), Rereview: true,
		QuietMinutes: 1, MaxRounds: 3}
	dev := pr(20, hexOf("a"))
	dev.Base = "dev"
	badLogin := pr(21, hexOf("a"))
	badLogin.Login = "not a login"
	badHead := pr(22, "nothex")
	decidePRRounds(tr2, []ghRepoPR{dev, badLogin, badHead}, all, now, skipped)
	if len(tr2.PRs) != 0 || len(skips) != 3 {
		t.Fatalf("recorded %v skips %v", tr2.PRs, skips)
	}
	badLogin.Login, badLogin.HeadSHA = "alice", hexOf("c")
	decidePRRounds(tr2, []ghRepoPR{badLogin}, all, now.Add(time.Minute), skipped)
	if st := tr2.PRs[21]; st == nil || st.Head != hexOf("c") {
		t.Errorf("not made once it checked: %+v", st)
	}
	// A list cut at prListMax forgets nothing
	full := make([]ghRepoPR, prListMax)
	decidePRRounds(tr, full, all, now.Add(3*time.Hour), skipped)
	if len(tr.PRs) == 0 {
		t.Error("forgot pull requests past the list's end")
	}
}

// Each skip is logged once.
func TestPRSkippedOnce(t *testing.T) {
	r := newPRTriggerRunner()
	r.prSkipped("t", 1, "why", "k")
	r.prSkipped("t", 1, "why", "k")
	r.prSkipped("t", 1, "why", "k2")
	if len(r.skipped) != 2 {
		t.Errorf("remembered %d", len(r.skipped))
	}
	for i := range prSkippedMost {
		r.prSkipped("t", i+2, "why", "")
	}
	if len(r.skipped) > prSkippedMost {
		t.Errorf("remembered %d", len(r.skipped))
	}
	var none *prTriggerRunner
	none.prSkipped("t", 1, "why", "k")
}

func TestPRPromptVariables(t *testing.T) {
	p := runParams{Event: prEventHead, GHRepo: "ghe.example.com/team/app", PR: 42, Head: hexOf("a"), Base: "release/2",
		Author: 7, Login: "dependabot[bot]", Round: 3, Job: "0123456789abcdef"}
	if !prRunValuesOK(p) {
		t.Fatal("values refused")
	}
	got := fillPRPrompt("{pr} {head} {head7} {repo} {base} {author} {round} {url} {{x}} }}", p)
	want := "42 " + hexOf("a") + " aaaaaaa team/app release/2 dependabot[bot] 3 https://ghe.example.com/team/app/pull/42 {x} }"
	if got != want {
		t.Errorf("filled %q", got)
	}
	if got := fillPRPrompt("a {nope}", p); got != "a {nope}" {
		t.Errorf("unknown kept %q", got)
	}
	if prJobTitle("T", p) != "T · PR #42 (round 3)" || prJobTitle("T", runParams{PR: 1, Round: 1}) != "T · PR #1" {
		t.Error("title")
	}
	if s := prBranchSuffix(p); s != "-pr42-r3-012345" || !validBranchName("x"+prBranchLongest) {
		t.Errorf("suffix %s longest %s", s, prBranchLongest)
	}
	for name, edit := range map[string]func(*runParams){
		"pr":     func(p *runParams) { p.PR = 0 },
		"big pr": func(p *runParams) { p.PR = prNumberMost + 1 },
		"head":   func(p *runParams) { p.Head = "HEAD" },
		"base":   func(p *runParams) { p.Base = "a b" },
		"login":  func(p *runParams) { p.Login = "x;y" },
		"round":  func(p *runParams) { p.Round = 0 },
		"rounds": func(p *runParams) { p.Round = prRoundsMost + 1 },
		"repo":   func(p *runParams) { p.GHRepo = "o" },
		"owner":  func(p *runParams) { p.GHRepo = "github.com/" + strings.Repeat("o", prOwnerMaxLen+1) + "/r" },
		"name":   func(p *runParams) { p.GHRepo = "github.com/o/" + strings.Repeat("r", prNameMaxLen+1) },
		"host":   func(p *runParams) { p.GHRepo = strings.Repeat("h", prHostMaxLen+1) + "/o/r" },
	} {
		q := p
		edit(&q)
		if prRunValuesOK(q) {
			t.Errorf("%s: accepted", name)
		}
	}
	// The longest a prompt fills in to bounds every value that checks
	for _, name := range prVarNames {
		if n, err := checkPRPrompt("{" + name + "}"); err != nil || n != prVarMaxLen(name) || n < len(prVarValue(name, p)) {
			t.Errorf("%s: %d %v", name, n, err)
		}
	}
	if n, err := checkPRPrompt("ab {{c}} {pr}"); err != nil || n != len("ab {c} ")+prNumberMaxLen {
		t.Errorf("longest %d %v", n, err)
	}
	for _, bad := range []string{"{", "}", "{title}", "{ pr }", "{pr", "a}b"} {
		if _, err := checkPRPrompt(bad); err != errPRTriggerPlaceholder {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// The template's own digest does not depend on any event's values
	tpl := runTemplate{Rule: prEventRule, Title: "T", Prompt: "/x {pr}", Repo: "/src/app",
		Run: jobRun{Kind: "claude", Worktree: &jobRunTree{Branch: "b", Base: "main"}}}
	if j := deriveJob(tpl, runParams{}); j.Prompt != "/x {pr}" || j.Title != "T" || j.Run.Worktree.Branch != "b" {
		t.Errorf("template job %+v", j)
	}
	if j := deriveJob(tpl, p); j.Prompt != "/x 42" || j.Run.Worktree.Branch != "b-pr42-r3-012345" {
		t.Errorf("run job %+v", j)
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
	pt.prs(openPR(5, pt.clock.Add(time.Minute), hexOf("a")))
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

// A job a trigger made reads its pinned pull request before it starts:
// never ci_no_repo for want of a branch.
func TestPRTriggerJobReadsItsPR(t *testing.T) {
	pt := newPRTriggerTest(t)
	id := pt.addTrigger(nil)["id"].(string)
	pt.prs(openPR(5, pt.clock.Add(time.Minute), hexOf("a")))
	pt.pollAt(pt.clock.Add(2 * time.Minute))
	j := pt.triggerJobs(id)[0]
	j.Repo = pt.repo
	pt.gh.reply("pr view 5 --repo=github.com/o/r --json="+ghPRFields+" --jq="+ghPRViewJq, fakeGhReply{Out: ghPRJSON(5, "OPEN", "a", "o", time.Now().UTC().Format(time.RFC3339))})
	got, err := pt.agent.ci.read(context.Background(), j)
	if err != nil || got.CI == nil || got.CI.Error != "" || len(got.CI.PRs) != 1 || got.CI.PRs[0].Number != 5 {
		t.Fatalf("read %v %+v", err, got.CI)
	}
	// Without a repository it is ci_no_repo, as before
	if _, err := pt.agent.ci.target(context.Background(), job{CI: &jobCI{Pins: []int{5}}}); err != errNoRepo {
		t.Errorf("no repo: %v", err)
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

// A save whose author reads end after its time is up saves nothing.
func TestPRTriggerAuthorsPastDeadline(t *testing.T) {
	pt := newPRTriggerTest(t)
	most := prAuthorResolveMost
	prAuthorResolveMost = 50 * time.Millisecond
	t.Cleanup(func() { prAuthorResolveMost = most })
	pt.gh.reply("api --method=GET --hostname=github.com users/slow --jq="+ghUserJq,
		fakeGhReply{Out: `{"id":303,"login":"slow","type":"User"}`, SleepMS: 300})
	if code, out := pt.do("full", http.MethodPost, prTriggersRoute, triggerBody(map[string]any{"authors": []string{"slow"}})); code == http.StatusOK {
		t.Fatalf("saved past its time: %v", out)
	}
	if list, _, _ := pt.st.triggers(); len(list) != 0 {
		t.Errorf("triggers %d", len(list))
	}
}

// Changing a trigger's base makes the pull requests into the new one new to
// it.
func TestPRTriggerBaseChange(t *testing.T) {
	pt := newPRTriggerTest(t)
	at := pt.clock
	id := pt.addTrigger(nil)["id"].(string)
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(2 * time.Minute))
	if code, out := pt.change(id, map[string]any{"base": "dev"}); code != http.StatusOK {
		t.Fatalf("change = %d %v", code, out)
	}
	tr, _ := pt.st.trigger(id)
	if len(tr.PRs) != 0 || tr.Base != "dev" || !tr.Since.Equal(at) {
		t.Errorf("trigger %+v", tr)
	}
}

// The default base a new trigger's form offers: the repository's default
// branch, read with gh.
func TestPRTriggerDefaultBase(t *testing.T) {
	pt := newPRTriggerTest(t)
	pt.gh.reply("repo view github.com/o/r --json=defaultBranchRef", fakeGhReply{Out: `{"defaultBranchRef":{"name":"trunk"}}`})
	code, out := pt.do("full", http.MethodGet, prTriggersDefaultRoute+"?workspace=w1", nil)
	if code != http.StatusOK || out["base"] != "trunk" {
		t.Fatalf("default = %d %v", code, out)
	}
	if code, out := pt.do("full", http.MethodGet, prTriggersDefaultRoute+"?workspace=nope", nil); code == http.StatusOK || out["code"] != "schedule_no_repo" {
		t.Errorf("no repo = %d %v", code, out)
	}
	if code, _ := pt.do("view", http.MethodGet, prTriggersDefaultRoute+"?workspace=w1", nil); code != http.StatusForbidden {
		t.Errorf("view-only = %d", code)
	}
	if code, _ := pt.do("full", http.MethodPost, prTriggersDefaultRoute, map[string]any{}); code != http.StatusMethodNotAllowed {
		t.Errorf("post = %d", code)
	}
	pt.gh.reply("repo view github.com/o/r --json=defaultBranchRef", fakeGhReply{Out: `{"defaultBranchRef":{"name":"a..b"}}`})
	pt.agent.ci.defaults = map[string]ciDefault{}
	if code, out := pt.do("full", http.MethodGet, prTriggersDefaultRoute+"?workspace=w1", nil); code == http.StatusOK {
		t.Errorf("bad name = %d %v", code, out)
	}
}

// Triggers of the review kind are dropped when read, the mark kept through
// every write until the user dismisses it; the jobs they made that never
// started end.
func TestPRTriggerLegacyDropped(t *testing.T) {
	pt := newPRTriggerTest(t)
	sched := pt.add(nil)
	keep := pt.addTrigger(nil)["id"].(string)
	// A trigger of the review kind, written as an older build wrote it
	err := pt.st.change(func(f *scheduleFile) error {
		f.Triggers = append(f.Triggers, prTrigger{ID: "00000000000000aa", Title: "Old", Repo: pt.repo,
			Run: jobRun{Kind: "claude", LegacyPostReview: "draft"}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(pt.st.path())
	if !strings.Contains(string(raw), `"postReview":"draft"`) {
		t.Fatal("the review kind not written")
	}
	list, _, _ := pt.st.triggers()
	if len(list) != 1 || list[0].ID != keep {
		t.Fatalf("triggers %v", list)
	}
	if v := pt.listTriggers(); v["legacyDropped"] != true ||
		!strings.Contains(v["preamble"].(map[string]any)["text"].(string), unattendedTriggerText) {
		t.Errorf("view %v", v["legacyDropped"])
	}
	// The schedules' own writes keep the mark
	if code, out := pt.do("full", http.MethodPut, schedulesRoute+"/"+sched["id"].(string), map[string]any{"title": "Renamed",
		"cron": "0 3 * * *", "timezone": "UTC", "prompt": "update the dependencies", "updated": sched["updated"],
		"run": map[string]any{"kind": "claude", "mode": "bypass", "branch": "deps", "base": "main"}}); code != http.StatusOK {
		t.Fatalf("schedule change = %d %v", code, out)
	}
	if f, _, _ := pt.st.read(); !f.LegacyTriggersDropped || f.V != schedulesTriggersFormat {
		t.Errorf("mark lost: %+v", f.LegacyTriggersDropped)
	}
	// Dismissed by the write role; a view-only device cannot
	if code, _ := pt.do("view", http.MethodDelete, prTriggersLegacyRoute, nil); code != http.StatusForbidden {
		t.Errorf("view-only dismiss = %d", code)
	}
	for range 2 {
		if code, out := pt.do("full", http.MethodDelete, prTriggersLegacyRoute, nil); code != http.StatusOK {
			t.Fatalf("dismiss = %d %v", code, out)
		}
	}
	if code, _ := pt.do("full", http.MethodPost, prTriggersLegacyRoute, map[string]any{}); code != http.StatusMethodNotAllowed {
		t.Errorf("post = %d", code)
	}
	if v := pt.listTriggers(); v["legacyDropped"] != false {
		t.Errorf("after dismiss %v", v["legacyDropped"])
	}
	// No trigger and no mark: format 1 again
	tr, _ := pt.st.trigger(keep)
	if code, out := pt.do("full", http.MethodDelete, prTriggersRoute+"/"+keep+"?updated="+tr.Updated.Format(time.RFC3339Nano), nil); code != http.StatusOK {
		t.Fatalf("remove = %d %v", code, out)
	}
	if f, _, _ := pt.st.read(); f.V != 1 {
		t.Errorf("format %d", f.V)
	}
	// The review kind's jobs: the one waiting ends, the one started stays
	waiting, _ := pt.agent.jobs.create(job{Title: "Review #3", State: "todo", Run: &jobRun{Kind: "claude", LegacyPR: json.RawMessage(`{"number":3}`)}})
	started, _ := pt.agent.jobs.create(job{Title: "Review #4", State: "active", Agent: &jobAgent{Key: "k"},
		Run: &jobRun{Kind: "claude", LegacyPR: json.RawMessage(`{"number":4}`)}})
	// A started one whose approval posted its draft: its open review of the
	// draft closes, another of its asks stays
	drafting, _ := pt.agent.jobs.create(job{Title: "Review #5", State: "active", Agent: &jobAgent{Key: "k2"},
		Run: &jobRun{Kind: "claude", LegacyPostReview: "draft", LegacyPR: json.RawMessage(`{"number":5}`)}})
	at := pt.clock
	err = pt.agent.jobs.changeFile(func(f *jobFile) error {
		f.Asks = append(f.Asks,
			ask{ID: "Q1", State: askOpen, Kind: askReview, Job: drafting.ID, Files: []string{legacyReviewFile}, Created: at, Updated: at},
			ask{ID: "Q2", State: askOpen, Kind: askReview, Job: drafting.ID, Files: []string{"notes.md"}, Created: at, Updated: at},
			ask{ID: "Q3", State: askOpen, Kind: askReview, Job: started.ID, Files: []string{legacyReviewFile}, Created: at, Updated: at})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	pt.pollAt(pt.clock.Add(time.Minute))
	q1, _ := pt.agent.jobs.askByID("Q1")
	q2, _ := pt.agent.jobs.askByID("Q2")
	q3, _ := pt.agent.jobs.askByID("Q3")
	if q1.State != askDismissed || q1.AnsweredBy != "termote" || !q1.Reported || q1.Delivery != "" || q2.State != askOpen || q3.State != askOpen {
		t.Errorf("asks %+v / %s / %s", q1, q2.State, q3.State)
	}
	if got := pt.stored(drafting.ID); got.State != "active" || !strings.Contains(got.Events[len(got.Events)-1].Text, "no longer posts reviews") {
		t.Errorf("drafting %s %+v", got.State, got.Events)
	}
	if got := pt.stored(waiting.ID); got.State != "abandoned" || !strings.Contains(got.Events[len(got.Events)-1].Text, "create the trigger again") {
		t.Errorf("waiting %s %+v", got.State, got.Events)
	}
	if got := pt.stored(started.ID); got.State != "active" {
		t.Errorf("started %s", got.State)
	}
	if !pt.agent.prTriggers.legacyDone {
		t.Error("not done")
	}
	// Its clone keeps the read-only field apart
	r := pt.stored(started.ID).Run.clone()
	r.LegacyPR[0] = 'x'
	if pt.stored(started.ID).Run.LegacyPR[0] != '{' {
		t.Error("clone shares the field")
	}
}

func (pt *prTriggerTest) listTriggers() map[string]any {
	pt.t.Helper()
	code, out := pt.do("full", http.MethodGet, prTriggersRoute, nil)
	if code != http.StatusOK {
		pt.t.Fatalf("list = %d %v", code, out)
	}
	return out
}

// Every job a trigger makes is checked at its start for bypass, whatever
// the template says.
func TestPRTriggerJobNeverBypass(t *testing.T) {
	pt := newPRTriggerTest(t)
	j := job{Repo: pt.repo, Workspace: "w1", Prompt: "/x 1", State: "todo", CreatedBy: prTriggerSource + ":t",
		Run: &jobRun{Kind: "claude", Mode: "bypass"}}
	if err := pt.agent.checkRunStartable(j); err != errPRTriggerBypass {
		t.Errorf("bypass: %v", err)
	}
	j.Run.Mode = ""
	if err := pt.agent.checkRunStartable(j); err != nil {
		t.Errorf("default: %v", err)
	}
}

// A base that cannot be fetched fails the start, as a worktree that cannot
// be made does.
func TestPRTriggerStartFailsWithoutBase(t *testing.T) {
	pt := newPRTriggerTest(t)
	id := pt.addTrigger(map[string]any{"run": map[string]any{"kind": "claude", "branch": "review"}})["id"].(string)
	pt.prs(openPR(7, pt.clock.Add(time.Minute), hexOf("a")))
	pt.pollAt(pt.clock.Add(2 * time.Minute))
	j := pt.triggerJobs(id)[0]
	code, err := pt.agent.dispatchSteps(context.Background(), j, askSelfClaim())
	if code != errBaseFetchFailed.code || err == nil {
		t.Errorf("code %q %v", code, err)
	}
}

// The longest title a trigger takes still makes a job title within
// maxJobTitle, at the largest number and round.
func TestPRTitleMostFits(t *testing.T) {
	title := strings.Repeat("t", prTitleMost)
	got := prJobTitle(title, runParams{PR: prNumberMost, Round: prRoundsMost})
	if _, err := validJobTitle(got); err != nil {
		t.Errorf("%d runes: %v", len([]rune(got)), err)
	}
}
