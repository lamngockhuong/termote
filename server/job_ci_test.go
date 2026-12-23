package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// ciTest is a job ledger, a repository on disk and a poller reading it
// through the fake gh.
type ciTest struct {
	*jobsTest
	gh      *fakeGh
	p       *ciPoller
	repo    string
	failed  atomic.Int32
	merged  atomic.Int32
	created time.Time
}

func newCITest(t *testing.T, branch string, remotes ...string) *ciTest {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	jt := newJobsTest(t)
	f, g := newFakeGh(t)
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", branch)
	repo, _ = filepath.EvalSymlinks(repo)
	for i := 0; i+1 < len(remotes); i += 2 {
		gitIn(t, repo, "remote", "add", remotes[i], remotes[i+1])
	}
	git := newGitRunner()
	rr := newRootResolver(git)
	ct := &ciTest{jobsTest: jt, gh: f, repo: repo}
	ct.p = &ciPoller{a: jt.agent, gh: g, git: git, resolve: rr.resolve, now: time.Now,
		state: map[string]*ciJobState{}, defaults: map[string]ciDefault{}, targets: map[string]ciTargetAt{}}
	ct.p.onFailed = func(string) { ct.failed.Add(1) }
	ct.p.onMerged = func(string) { ct.merged.Add(1) }
	jt.agent.ci = ct.p
	f.reply("auth status --hostname=github.com", fakeGhReply{Out: "Logged in"})
	f.reply("repo view github.com/o/r --json=defaultBranchRef", fakeGhReply{Out: `{"defaultBranchRef":{"name":"main"}}`})
	return ct
}

// worktreeJob adds a job whose worktree is the test's repository.
func (ct *ciTest) worktreeJob(branch string) string {
	ct.t.Helper()
	j, err := ct.agent.jobs.create(job{Title: "a", State: "active", Worktree: &jobTree{Branch: branch, Dir: ct.repo}})
	if err != nil {
		ct.t.Fatal(err)
	}
	ct.created = j.Created
	return j.ID
}

func ghPRJSON(n int, state, head, owner, created string, checks ...string) string {
	return fmt.Sprintf(`{"number":%d,"state":%q,"url":"https://github.com/o/r/pull/%d","headRefOid":%q,"headRepository":{"name":"r"},`+
		`"headRepositoryOwner":{"login":%q},"author":{"login":"pr-author"},"createdAt":%q,"statusCheckRollup":[%s]}`, n, state, n, strings.Repeat(head, 40), owner, created, strings.Join(checks, ","))
}

// withReviews adds reviews (ghReviewJSON) to a ghPRJSON pull request.
func withReviews(pr string, reviews ...string) string {
	return strings.TrimSuffix(pr, "}") + `,"reviews":[` + strings.Join(reviews, ",") + "]}"
}

// ghReviewJSON is a review as the --jq filter leaves it, made at the commit
// whose hex digits are all head.
func ghReviewJSON(id, state, assoc, login, head string) string {
	return fmt.Sprintf(`{"id":%q,"state":%q,"authorAssociation":%q,"author":{"login":%q},"commit":{"oid":%q}}`,
		id, state, assoc, login, strings.Repeat(head, 40))
}

func failCheck(name string) string {
	return fmt.Sprintf(`{"__typename":"CheckRun","name":%q,"status":"COMPLETED","conclusion":"FAILURE"}`, name)
}

const passCheck = `{"__typename":"CheckRun","name":"ok","status":"COMPLETED","conclusion":"SUCCESS"}`

func (ct *ciTest) list(branch string, prs ...string) {
	ct.gh.reply(prListArgs("github.com/o/r", branch), fakeGhReply{Out: "[" + strings.Join(prs, ",") + "]"})
}

func (ct *ciTest) job(id string) job {
	ct.t.Helper()
	j, ok := ct.agent.jobs.job(id)
	if !ok {
		ct.t.Fatalf("no job %s", id)
	}
	return j
}

func (ct *ciTest) read(id string) job {
	ct.t.Helper()
	j, err := ct.p.read(context.Background(), ct.job(id))
	if err != nil {
		ct.t.Fatalf("read: %v", err)
	}
	return j
}

func (ct *ciTest) now() string { return time.Now().Add(time.Second).UTC().Format(time.RFC3339) }

func countEvents(j job, kind string) int {
	n := 0
	for _, e := range j.Events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func TestCIPollerTwoFailingPRsPushOnce(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	ct.list("feat")
	if j := ct.read(id); j.CI == nil || j.CI.Notified != ciNoneKey || j.CI.Repo != "github.com/o/r" {
		t.Fatalf("first read %+v", j.CI)
	}
	ct.list("feat", ghPRJSON(12, "OPEN", "a", "o", ct.now(), failCheck("lint")), ghPRJSON(15, "OPEN", "b", "o", ct.now(), failCheck("e2e")))
	var j job
	for range 10 {
		j = ct.read(id)
	}
	if ct.failed.Load() != 1 || countEvents(j, "ci") != 1 {
		t.Errorf("pushes %d, ci events %d", ct.failed.Load(), countEvents(j, "ci"))
	}
	if ev := j.Events[len(j.Events)-1].Text; ev != "CI failed on #15: e2e; #12: lint" {
		t.Errorf("event %q", ev)
	}
	// One of them fixed: nothing new. A new commit failing again: a push.
	ct.list("feat", ghPRJSON(12, "OPEN", "a", "o", ct.now(), failCheck("lint")), ghPRJSON(15, "OPEN", "b", "o", ct.now(), passCheck))
	ct.read(id)
	ct.list("feat", ghPRJSON(12, "OPEN", "a", "o", ct.now(), failCheck("lint")), ghPRJSON(15, "OPEN", "c", "o", ct.now(), failCheck("e2e")))
	ct.read(id)
	if ct.failed.Load() != 2 {
		t.Errorf("new failure pushes = %d", ct.failed.Load())
	}
	// A restart (a new store and poller on the same file) pushes nothing again.
	store, err := newJobStore(ct.dir)
	if err != nil {
		t.Fatal(err)
	}
	ct.agent.jobs = store
	ct.read(id)
	if ct.failed.Load() != 2 {
		t.Errorf("after restart = %d", ct.failed.Load())
	}
}

func TestCIPollerFirstReadAndMerged(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "git@github.com:o/r.git")
	id := ct.worktreeJob("feat")
	// Failing already at the first read: the mark only.
	ct.list("feat", ghPRJSON(12, "OPEN", "a", "o", ct.now(), failCheck("lint")))
	ct.read(id)
	if ct.failed.Load() != 0 {
		t.Error("first read pushed")
	}
	ct.list("feat", ghPRJSON(12, "MERGED", "a", "o", ct.now()))
	j := ct.read(id)
	ct.read(id)
	if ct.merged.Load() != 1 || !ciSummary(j.CI).AllMerged || countEvents(j, "ci") != 1 {
		t.Errorf("merged pushes %d, %+v", ct.merged.Load(), j.CI)
	}
	if next := ciNextRead(j, time.Now()); next != ciSlowEvery {
		t.Errorf("merged next read %s", next)
	}
}

func TestCIPollerFiltersPRs(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	old := ct.created.Add(-time.Hour).UTC().Format(time.RFC3339)
	ct.list("feat",
		ghPRJSON(1, "CLOSED", "a", "o", old),          // closed before the job
		ghPRJSON(2, "OPEN", "b", "o", old, passCheck), // open, older: kept
		ghPRJSON(3, "OPEN", "c", "other", ct.now()),   // another fork's branch of that name
		ghPRJSON(4, "MERGED", "d", "o", ct.now(), passCheck))
	j := ct.read(id)
	var got []int
	for _, pr := range j.CI.PRs {
		got = append(got, pr.Number)
	}
	if fmt.Sprint(got) != "[4 2]" {
		t.Errorf("kept %v", got)
	}
	if j.CI.PRs[1].Checks != ciPass {
		t.Errorf("checks %+v", j.CI.PRs[1])
	}
}

func TestCIPollerDefaultBranchAndPins(t *testing.T) {
	ct := newCITest(t, "main", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("main")
	ct.p.read(context.Background(), ct.job(id))
	if n := ct.gh.callsOf("pr list"); n != 0 {
		t.Errorf("asked the default branch's pull requests %d times", n)
	}
	// A pull request attached by number is read on its own.
	ct.agent.jobs.update(id, "", func(j *job) error { return applyPRPins(ct.agent.jobs, j, []int{7}, nil) })
	ct.gh.reply("pr view 7 --repo=github.com/o/r --json="+ghPRFields+" --jq="+ghPRViewJq, fakeGhReply{Out: ghPRJSON(7, "OPEN", "e", "x", ct.now(), failCheck("lint"))})
	j := ct.read(id)
	if len(j.CI.PRs) != 1 || !j.CI.PRs[0].Pinned || !j.CI.PRs[0].Foreign {
		t.Errorf("pinned %+v", j.CI.PRs)
	}
	// Detached while gh runs: it stays detached.
	ct.gh.reply("pr view 7 --repo=github.com/o/r --json="+ghPRFields+" --jq="+ghPRViewJq, fakeGhReply{Out: ghPRJSON(7, "OPEN", "f", "x", ct.now()), SleepMS: 600})
	done := make(chan job)
	go func() { j, _ := ct.p.read(context.Background(), ct.job(id)); done <- j }()
	time.Sleep(200 * time.Millisecond)
	if _, err := ct.agent.jobs.update(id, "", func(j *job) error { return applyPRPins(ct.agent.jobs, j, nil, []int{7}) }); err != nil {
		t.Fatal(err)
	}
	<-done
	if j, _ := ct.agent.jobs.job(id); len(j.CI.PRs) != 0 {
		t.Errorf("detached pull request came back: %+v", j.CI.PRs)
	}
}

// A pull request found by the branch can be detached: it is excluded, the
// poller skips it while the branch's other pull requests stay, and
// attaching it by number takes it off the list again.
func TestCIPollerExcludeBranchPR(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	ct.list("feat", ghPRJSON(12, "OPEN", "a", "o", ct.now()), ghPRJSON(15, "OPEN", "b", "o", ct.now()))
	if j := ct.read(id); len(j.CI.PRs) != 2 {
		t.Fatalf("first read %+v", j.CI.PRs)
	}
	j, err := ct.agent.jobs.update(id, "", func(j *job) error { return applyPRPins(ct.agent.jobs, j, nil, []int{12}) })
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(j.CI.Excluded) != "[12]" || len(j.CI.PRs) != 1 || j.CI.PRs[0].Number != 15 || len(j.CI.Pins) != 0 {
		t.Fatalf("detached %+v", j.CI)
	}
	if e := j.Events[len(j.Events)-1]; e.Kind != "pr" || e.Text != "excluded #12" {
		t.Errorf("event %+v", e)
	}
	// The branch still lists it: the poller skips it, and keeps the other
	j = ct.read(id)
	if len(j.CI.PRs) != 1 || j.CI.PRs[0].Number != 15 || fmt.Sprint(j.CI.Excluded) != "[12]" {
		t.Errorf("read after detach %+v", j.CI)
	}
	// Detached while gh runs: it stays detached.
	ct.gh.reply(prListArgs("github.com/o/r", "feat"), fakeGhReply{Out: "[" + ghPRJSON(12, "OPEN", "a", "o", ct.now()) + "," + ghPRJSON(15, "OPEN", "b", "o", ct.now()) + "]", SleepMS: 600})
	done := make(chan job)
	go func() { j, _ := ct.p.read(context.Background(), ct.job(id)); done <- j }()
	time.Sleep(200 * time.Millisecond)
	if _, err := ct.agent.jobs.update(id, "", func(j *job) error { return applyPRPins(ct.agent.jobs, j, nil, []int{15}) }); err != nil {
		t.Fatal(err)
	}
	<-done
	if j, _ = ct.agent.jobs.job(id); len(j.CI.PRs) != 0 || fmt.Sprint(j.CI.Excluded) != "[12 15]" {
		t.Errorf("detached pull request came back: %+v", j.CI)
	}
	// Attached again by number: off the list, listed and pinned
	j, err = ct.agent.jobs.update(id, "", func(j *job) error { return applyPRPins(ct.agent.jobs, j, []int{12}, nil) })
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(j.CI.Excluded) != "[15]" || fmt.Sprint(j.CI.Pins) != "[12]" {
		t.Fatalf("attached again %+v", j.CI)
	}
	ct.list("feat", ghPRJSON(12, "OPEN", "a", "o", ct.now()), ghPRJSON(15, "OPEN", "b", "o", ct.now()))
	j = ct.read(id)
	if len(j.CI.PRs) != 1 || j.CI.PRs[0].Number != 12 || !j.CI.PRs[0].Pinned {
		t.Errorf("read after attaching again %+v", j.CI.PRs)
	}
	// Detaching it again, pinned and the branch's: unpinned and excluded
	j, err = ct.agent.jobs.update(id, "", func(j *job) error { return applyPRPins(ct.agent.jobs, j, nil, []int{12}) })
	if err != nil {
		t.Fatal(err)
	}
	if len(j.CI.PRs) != 0 || len(j.CI.Pins) != 0 || fmt.Sprint(j.CI.Excluded) != "[15 12]" {
		t.Errorf("detached again %+v", j.CI)
	}
}

// A pull request only attached by number, on a job that follows no branch,
// is only unpinned; a number the job does not list is not excluded; the
// list is capped.
func TestApplyPRPinsExclude(t *testing.T) {
	jt := newJobsTest(t)
	j := &job{CI: &jobCI{Pins: []int{7}, PRs: []jobPR{{Number: 7, Pinned: true}}}}
	if err := applyPRPins(jt.agent.jobs, j, nil, []int{7, 8}); err != nil {
		t.Fatal(err)
	}
	if len(j.CI.Excluded) != 0 || len(j.CI.Pins) != 0 || len(j.CI.PRs) != 0 {
		t.Errorf("pin only %+v", j.CI)
	}
	j = &job{CI: &jobCI{Branch: "feat"}}
	var all []int
	for n := 1; n <= maxJobExcluded+1; n++ {
		j.CI.PRs = append(j.CI.PRs, jobPR{Number: n})
		all = append(all, n)
	}
	if err := applyPRPins(jt.agent.jobs, j, nil, all); err == nil {
		t.Error("excluded more than the cap")
	}
	if err := applyPRPins(jt.agent.jobs, j, nil, all[:maxJobExcluded]); err != nil || len(j.CI.Excluded) != maxJobExcluded {
		t.Errorf("up to the cap: %v %+v", err, j.CI.Excluded)
	}
}

func TestCIPollerFork(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/me/r.git", "upstream", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	ct.list("feat", ghPRJSON(5, "OPEN", "a", "me", ct.now(), passCheck), ghPRJSON(6, "OPEN", "b", "someone", ct.now()))
	j := ct.read(id)
	if j.CI.Repo != "github.com/o/r" || j.CI.Push != "github.com/me/r" || len(j.CI.PRs) != 1 || j.CI.PRs[0].Number != 5 || j.CI.PRs[0].Foreign {
		t.Errorf("fork %+v", j.CI)
	}
}

func TestCIPollerHostsAndErrors(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://ghe.example.com/o/r.git")
	id := ct.worktreeJob("feat")
	ct.gh.reply("auth status --hostname=ghe.example.com", fakeGhReply{Err: "not logged in", Code: 1})
	if _, err := ct.p.read(context.Background(), ct.job(id)); !errors.Is(err, errNoRepo) {
		t.Errorf("host without a login = %v", err)
	}
	if j, _ := ct.agent.jobs.job(id); j.CI.Error != "ci_no_repo" {
		t.Errorf("error kept %+v", j.CI)
	}
	// github.com without a login: ci_gh_auth, through refresh, at once.
	ct2 := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id2 := ct2.worktreeJob("feat")
	ct2.gh.reply("auth status --hostname=github.com", fakeGhReply{Err: "gh auth login", Code: 1})
	ct2.p.gh.auth = map[string]ghAuth{}
	if _, err := ct2.p.refresh(context.Background(), id2); err != nil {
		t.Fatal(err)
	}
	if j, _ := ct2.agent.jobs.job(id2); j.CI == nil || j.CI.Error != "ci_gh_auth" {
		t.Errorf("auth error %+v", j.CI)
	}
	if ct2.p.checkedAt(id2).IsZero() {
		t.Error("no check time after a failed read")
	}
	// A second refresh right away gets that read.
	n := len(ct2.gh.calls())
	ct2.p.refresh(context.Background(), id2)
	if len(ct2.gh.calls()) != n {
		t.Error("refresh within the gap read again")
	}
}

func TestCIPollerAgentFolderKept(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	ct.f.mu.Lock()
	ct.f.snap.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Cwd: ct.repo}
	ct.f.mu.Unlock()
	ct.snapshot()
	id := ct.create(map[string]any{"title": "Parser", "pane": "w1:pa"})["id"].(string)
	ct.list("feat", ghPRJSON(9, "OPEN", "a", "o", ct.now(), passCheck))
	j := ct.read(id)
	if j.CI == nil || j.CI.Branch != "feat" || len(j.CI.PRs) != 1 {
		t.Fatalf("from the agent's folder %+v", j.CI)
	}
	// The agent leaves and the folder changes branch: the kept one is read.
	gitIn(t, ct.repo, "checkout", "-q", "-b", "other")
	ct.f.mu.Lock()
	ct.f.session.PID = 99
	ct.f.mu.Unlock()
	if j = ct.read(id); j.CI.Branch != "feat" || len(j.CI.PRs) != 1 {
		t.Errorf("after the agent left %+v", j.CI)
	}
}

func TestCIPollerTickAndReadOnly(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	ct.list("feat")
	ct.p.tick(context.Background())
	if ct.p.checkedAt(id).IsZero() {
		t.Fatal("tick read nothing")
	}
	if code, out := ct.do("socket", "GET", "/api/mux/jobs", nil); code != 200 || out["ciAvailable"] != true ||
		out["jobs"].([]any)[0].(map[string]any)["ciChecked"] == nil {
		t.Errorf("list = %d %v", code, out)
	}
	n := ct.gh.callsOf("pr list")
	ct.p.tick(context.Background())
	if ct.gh.callsOf("pr list") != n {
		t.Error("read again before it was due")
	}
	// A ledger a newer Termote wrote stops the poller.
	os.WriteFile(filepath.Join(ct.dir, jobsFile), []byte(`{"v":99,"jobs":[]}`), 0o600)
	ct.p.tick(context.Background())
	if ct.p.available() {
		t.Error("still following a newer ledger")
	}
	if _, err := ct.p.refresh(context.Background(), id); !errors.Is(err, errCIUnavailable) {
		t.Errorf("refresh when off = %v", err)
	}
}

// A failed read of an attached pull request is a failed read, never the
// pull request gone: the set of failures is not pushed again when it comes
// back. A number gh cannot find is left out.
func TestCIPollerPinReadFails(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	ct.agent.jobs.update(id, "", func(j *job) error { return applyPRPins(ct.agent.jobs, j, []int{12, 99}, nil) })
	view := func(n int) string {
		return fmt.Sprintf("pr view %d --repo=github.com/o/r --json=%s --jq=%s", n, ghPRFields, ghPRViewJq)
	}
	ct.list("feat")
	ct.gh.reply(view(99), fakeGhReply{Err: "GraphQL: Could not resolve to a PullRequest with the number of 99.", Code: 1})
	ct.gh.reply(view(12), fakeGhReply{Out: ghPRJSON(12, "OPEN", "a", "o", ct.now(), passCheck)})
	ct.read(id)
	ct.gh.reply(view(12), fakeGhReply{Out: ghPRJSON(12, "OPEN", "a", "o", ct.now(), failCheck("lint"))})
	j := ct.read(id)
	if ct.failed.Load() != 1 || len(j.CI.PRs) != 1 {
		t.Fatalf("first failure: pushes %d, %+v", ct.failed.Load(), j.CI.PRs)
	}
	ct.gh.reply(view(12), fakeGhReply{Err: "error connecting to api.github.com", Code: 1})
	if _, err := ct.p.read(context.Background(), ct.job(id)); !errors.Is(err, errGhFailed) {
		t.Errorf("failed read = %v", err)
	}
	if j, _ = ct.agent.jobs.job(id); len(j.CI.PRs) != 1 || j.CI.Error != "ci_failed" {
		t.Errorf("after a failed read %+v", j.CI)
	}
	ct.gh.reply(view(12), fakeGhReply{Out: ghPRJSON(12, "OPEN", "a", "o", ct.now(), failCheck("lint"))})
	j = ct.read(id)
	if ct.failed.Load() != 1 || countEvents(j, "ci") != 1 || j.CI.Error != "" {
		t.Errorf("pushed again after a failed read: %d, %d events, %+v", ct.failed.Load(), countEvents(j, "ci"), j.CI)
	}
}

// A read cut short (a refresh whose client left, the server stopping)
// leaves nothing on the job.
func TestCIPollerCancelledRead(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ct.p.read(ctx, ct.job(id)); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled read = %v", err)
	}
	if j, _ := ct.agent.jobs.job(id); j.CI != nil {
		t.Errorf("a cut read wrote %+v", j.CI)
	}
	if ciErrorCode(context.DeadlineExceeded) != "" {
		t.Error("a deadline is a job's failure")
	}
}

// A job without a worktree whose agent is still on the default branch is
// read again from its folder, so the branch it moves to is followed.
func TestCIPollerDefaultBranchNotKept(t *testing.T) {
	ct := newCITest(t, "main", "origin", "https://github.com/o/r.git")
	ct.f.mu.Lock()
	ct.f.snap.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Cwd: ct.repo}
	ct.f.mu.Unlock()
	ct.snapshot()
	id := ct.create(map[string]any{"title": "Parser", "pane": "w1:pa"})["id"].(string)
	if j := ct.read(id); j.CI == nil || j.CI.Branch != "" {
		t.Fatalf("default branch kept %+v", j.CI)
	}
	gitIn(t, ct.repo, "checkout", "-q", "-b", "fix-x")
	ct.p.targets = map[string]ciTargetAt{}
	ct.list("fix-x", ghPRJSON(4, "OPEN", "a", "o", ct.now(), passCheck))
	if j := ct.read(id); j.CI.Branch != "fix-x" || len(j.CI.PRs) != 1 {
		t.Errorf("new branch not followed %+v", j.CI)
	}
}

// An SSH alias (a host without a dot) is github.com only when github.com is
// the one host gh is signed in to; with another one, or when gh cannot
// list its hosts, the alias may name a GitHub Enterprise: ci_no_repo.
func TestCIPollerSSHAlias(t *testing.T) {
	hosts := func(names ...string) string {
		var parts []string
		for _, h := range names {
			parts = append(parts, fmt.Sprintf(`%q:[{"state":"success","active":true}]`, h))
		}
		return `{"hosts":{` + strings.Join(parts, ",") + `}}`
	}
	for _, c := range []struct {
		name  string
		reply fakeGhReply
		want  string
	}{
		{"github.com alone", fakeGhReply{Out: hosts("github.com")}, ""},
		{"another host too", fakeGhReply{Out: hosts("github.com", "ghe.example.com")}, "ci_no_repo"},
		{"only another host", fakeGhReply{Out: hosts("ghe.example.com")}, "ci_no_repo"},
		{"a failed login only", fakeGhReply{Out: `{"hosts":{"github.com":[{"state":"error"}]}}`}, "ci_no_repo"},
		{"gh cannot list them", fakeGhReply{Err: "unknown flag: --json", Code: 1}, "ci_no_repo"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ct := newCITest(t, "feat", "origin", "git@github-work:o/r.git")
			id := ct.worktreeJob("feat")
			ct.gh.reply("auth status --json=hosts", c.reply)
			ct.list("feat", ghPRJSON(3, "OPEN", "a", "o", ct.now(), passCheck))
			ct.p.read(context.Background(), ct.job(id))
			j, _ := ct.agent.jobs.job(id)
			if j.CI == nil {
				t.Fatal("nothing written")
			}
			if j.CI.Error != c.want {
				t.Errorf("error %q, want %q", j.CI.Error, c.want)
			}
			if c.want == "" && (j.CI.Repo != "github.com/o/r" || len(j.CI.PRs) != 1) {
				t.Errorf("alias not read as github.com: %+v", j.CI)
			}
			if c.want != "" && ct.gh.callsOf("pr list") != 0 {
				t.Error("asked github.com for an alias that may be another host")
			}
		})
	}
}

// The host of an SSH remote is the one ssh connects to (an alias of
// ~/.ssh/config with dots, Host work.github.com), as gh reads it; an https
// remote is never looked up, and an alias naming a host gh is not signed in
// to stays ci_no_repo.
func TestCIPollerSSHConfigHost(t *testing.T) {
	for _, c := range []struct {
		name, url string
		alias     map[string]string
		want      string
		asked     int
	}{
		{"alias of github.com", "git@work.github.com:o/r.git", map[string]string{"work.github.com": "github.com"}, "", 1},
		{"ssh:// alias", "ssh://git@github.com-work/o/r.git", map[string]string{"github.com-work": "github.com"}, "", 1},
		{"alias of another host", "git@work.github.com:o/r.git", map[string]string{"work.github.com": "ghe.example.com"}, "ci_no_repo", 1},
		{"ssh cannot tell", "git@work.github.com:o/r.git", nil, "ci_no_repo", 1},
		{"https is not looked up", "https://github.com/o/r.git", map[string]string{"github.com": "ghe.example.com"}, "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			ct := newCITest(t, "feat", "origin", c.url)
			asked := 0
			ct.p.sshHost = func(_ context.Context, host string) string {
				asked++
				return c.alias[host]
			}
			ct.gh.reply("auth status --hostname=ghe.example.com", fakeGhReply{Err: "not logged in", Code: 1})
			ct.gh.reply("auth status --hostname=work.github.com", fakeGhReply{Err: "not logged in", Code: 1})
			id := ct.worktreeJob("feat")
			ct.list("feat", ghPRJSON(3, "OPEN", "a", "o", ct.now(), passCheck))
			ct.p.read(context.Background(), ct.job(id))
			j, _ := ct.agent.jobs.job(id)
			if j.CI == nil {
				t.Fatal("nothing written")
			}
			if j.CI.Error != c.want {
				t.Errorf("error %q, want %q", j.CI.Error, c.want)
			}
			if c.want == "" && (j.CI.Repo != "github.com/o/r" || len(j.CI.PRs) != 1) {
				t.Errorf("remote not read as github.com: %+v", j.CI)
			}
			if asked != c.asked {
				t.Errorf("ssh asked %d times, want %d", asked, c.asked)
			}
		})
	}
}

// A new review of a job's pull request, whoever wrote it, is pushed once:
// not at the first read, not again after a restart, and with no more gh
// calls per read than without reviews.
func TestCIPollerReviewPush(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	reviewed := atomic.Int32{}
	ct.p.onReviewed = func(string) { reviewed.Add(1) }
	id := ct.worktreeJob("feat")
	pr := ghPRJSON(12, "OPEN", "a", "o", ct.now(), passCheck)
	// A review already there at the first read: the mark only.
	ct.list("feat", withReviews(pr, ghReviewJSON("R1", "COMMENTED", "CONTRIBUTOR", "someone", "a")))
	j := ct.read(id)
	if reviewed.Load() != 0 || j.CI.ReviewNotified != "review:12@R1" || len(j.CI.PRs[0].Reviews) != 1 {
		t.Fatalf("first read pushed %d, %+v", reviewed.Load(), j.CI)
	}
	calls := ct.gh.callsOf("pr list")
	ct.list("feat", withReviews(pr, ghReviewJSON("R1", "COMMENTED", "CONTRIBUTOR", "someone", "a"),
		ghReviewJSON("R2", "CHANGES_REQUESTED", "COLLABORATOR", "alice", "a")))
	for range 3 {
		j = ct.read(id)
	}
	if reviewed.Load() != 1 || countEvents(j, "review") != 1 || j.Events[len(j.Events)-1].Text != "new review on #12" {
		t.Errorf("pushes %d, events %+v", reviewed.Load(), j.Events)
	}
	if n := ct.gh.callsOf("pr list") - calls; n != 3 {
		t.Errorf("gh pr list ran %d times for 3 reads", n)
	}
	// An approval and a review of an older commit are no new review.
	ct.list("feat", withReviews(pr, ghReviewJSON("R1", "COMMENTED", "CONTRIBUTOR", "someone", "a"),
		ghReviewJSON("R2", "CHANGES_REQUESTED", "COLLABORATOR", "alice", "a"),
		ghReviewJSON("R3", "APPROVED", "OWNER", "bob", "a"), ghReviewJSON("R4", "COMMENTED", "OWNER", "bob", "b")))
	ct.read(id)
	if reviewed.Load() != 1 {
		t.Errorf("approval pushed: %d", reviewed.Load())
	}
	store, err := newJobStore(ct.dir)
	if err != nil {
		t.Fatal(err)
	}
	ct.agent.jobs = store
	ct.read(id)
	if reviewed.Load() != 1 {
		t.Errorf("after restart = %d", reviewed.Load())
	}
}

// pinnedJob adds a job on branch with n pull requests attached that gh does
// not know, each still one gh call per read.
func (ct *ciTest) pinnedJob(branch string, n int) string {
	ct.t.Helper()
	id := ct.worktreeJob(branch)
	ct.list(branch)
	pins := make([]int, n)
	for i := range pins {
		pins[i] = 100 + i
		ct.gh.reply("pr view "+strconv.Itoa(pins[i])+" --repo=github.com/o/r --json="+ghPRFields+" --jq="+ghPRViewJq,
			fakeGhReply{Err: "no pull requests found", Code: 1})
	}
	if _, _, err := ct.agent.jobs.setJobCI(id, func(j *job) bool { return applyPRPins(ct.agent.jobs, j, pins, nil) == nil }); err != nil {
		ct.t.Fatal(err)
	}
	return id
}

// Refreshes are limited by the gh calls they make, not by their number: jobs
// with many pull requests attached cannot spend the server's hour.
func TestCIRefreshCountsGhCalls(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	// Every read asks gh, none gets another's answer.
	ct.p.gh.same = newTTLCache[[]byte](0)
	var ids []string
	for i := range 4 {
		ids = append(ids, ct.pinnedJob("feat"+strconv.Itoa(i), maxJobPins))
	}
	busy := 0
	for _, id := range ids {
		if code, out := ct.do("full", "POST", "/api/mux/jobs/"+id+"/ci", map[string]any{"action": "refresh"}); code == http.StatusTooManyRequests && out["code"] == "ci_busy" {
			busy++
		} else if code != http.StatusOK {
			t.Fatalf("refresh = %d %v", code, out)
		}
	}
	// The login and the default branch are read once, by the first.
	if n := len(ct.gh.calls()); busy != 2 || n != 2*(1+maxJobPins)+2 {
		t.Errorf("%d refused, %d gh calls", busy, n)
	}
	// Each is counted by the calls it made, those two included.
	counted := 0
	for _, r := range ct.p.refreshes {
		counted += r.calls
	}
	if n := len(ct.gh.calls()); counted != n {
		t.Errorf("counted %d gh calls of %d", counted, n)
	}
	// The background still reads the refused ones, and another minute lets
	// refreshes in again.
	ct.p.tick(context.Background())
	if ct.p.checkedAt(ids[3]).IsZero() {
		t.Error("a refused refresh kept the job from being followed")
	}
	ct.p.now = func() time.Time { return time.Now().Add(61 * time.Second) }
	if _, err := ct.p.refresh(context.Background(), ids[3]); err != nil {
		t.Errorf("a minute later = %v", err)
	}
}

// One job with one pull request, refreshed as often as a refresh reads, is
// never refused; the refreshes' share of the hour spent, only refreshes are.
func TestCIRefreshHourShare(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	ct.p.gh.same = newTTLCache[[]byte](0)
	id := ct.worktreeJob("feat")
	ct.list("feat", ghPRJSON(12, "OPEN", "a", "o", ct.now(), passCheck))
	start := time.Now()
	at := start
	ct.p.now = func() time.Time { return at }
	for i := range int(time.Hour / ciRefreshGap) {
		at = start.Add(time.Duration(i) * ciRefreshGap)
		r := ct.p.takeRefresh(at, ciRefreshCalls(ct.job(id)))
		if r == nil {
			t.Fatalf("refresh %d of one pull request refused", i)
		}
		ct.p.endRefresh(r, 1)
	}
	at = start.Add(time.Hour - time.Second)
	ct.p.refreshes = append(ct.p.refreshes, &ciRefresh{at: start.Add(time.Minute), calls: ciRefreshShare - int(time.Hour/ciRefreshGap)})
	if _, err := ct.p.refresh(context.Background(), id); !errors.Is(err, errCIBusy) {
		t.Errorf("refresh past the share = %v", err)
	}
	if n := len(ct.gh.calls()); n != 0 {
		t.Errorf("a refused refresh made %d gh calls", n)
	}
	ct.p.tick(context.Background())
	if j, _ := ct.agent.jobs.job(id); j.CI == nil || len(j.CI.PRs) != 1 {
		t.Errorf("not followed in the background: %+v", j.CI)
	}
	// An hour on, refreshes read again, counted by the calls made.
	at = start.Add(3 * time.Hour)
	if _, err := ct.p.refresh(context.Background(), id); err != nil {
		t.Errorf("an hour later = %v", err)
	}
	if len(ct.p.refreshes) != 1 || ct.p.refreshes[0].calls < 1 {
		t.Errorf("kept %d refreshes", len(ct.p.refreshes))
	}
	if left := ghHourBudget - prPollShare - ciRefreshShare; left < ghHourBudget/6 {
		t.Errorf("%d calls an hour left to follow the jobs", left)
	}
}

// The calls of a refresh are held while it runs, however long, then counted
// from its end.
func TestCIRefreshHeldWhileRunning(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	ct.list("feat")
	at := time.Now()
	ct.p.now = func() time.Time { return at }
	resolve := ct.p.resolve
	ct.p.resolve = func(ctx context.Context, dir string) (filesRoot, error) {
		at = at.Add(2 * time.Hour)
		ct.p.mu.Lock()
		defer ct.p.mu.Unlock()
		if ct.p.takeRefresh(at, ciRefreshPerMinute) != nil {
			t.Error("the calls of a running refresh were let to another")
		}
		return resolve(ctx, dir)
	}
	if _, err := ct.p.refresh(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	ct.p.mu.Lock()
	defer ct.p.mu.Unlock()
	made := len(ct.gh.calls())
	if made == 0 || ct.p.takeRefresh(at.Add(59*time.Second), ciRefreshPerMinute-made+1) != nil {
		t.Errorf("%d calls made less than a minute ago were forgotten", made)
	}
	if ct.p.takeRefresh(at.Add(61*time.Second), ciRefreshPerMinute) == nil {
		t.Error("still counted a minute after the refresh ended")
	}
}

// A refresh reserves every call its read may make, the login's and the
// default branch's included, and gives back those it did not make.
func TestCIRefreshReservesEveryCall(t *testing.T) {
	// The most a read makes: an SSH alias, nothing cached, an older gh.
	ct := newCITest(t, "feat", "origin", "git@work:o/r.git")
	ct.gh.reply("auth status --json=hosts", fakeGhReply{Out: `{"hosts":{"github.com":[{"state":"success"}]}}`})
	id := ct.pinnedJob("feat", 2)
	ct.gh.reply(prListArgs("github.com/o/r", "feat"), fakeGhReply{Err: `Unknown JSON field: "closingIssuesReferences"`, Code: 1})
	ct.gh.reply("pr list --repo=github.com/o/r --head=feat --state=all --limit=20 --json="+ghPRFieldsOld+" --jq="+ghPRListJq, fakeGhReply{Out: "[]"})
	for _, n := range []string{"100", "101"} {
		ct.gh.reply("pr view "+n+" --repo=github.com/o/r --json="+ghPRFieldsOld+" --jq="+ghPRViewJq, fakeGhReply{Err: "no pull requests found", Code: 1})
	}
	most := ciRefreshCalls(ct.job(id))
	// One call short of it: refused before any is made.
	other := &ciRefresh{at: time.Now(), calls: ciRefreshPerMinute - most + 1}
	ct.p.refreshes = []*ciRefresh{other}
	if _, err := ct.p.refresh(context.Background(), id); !errors.Is(err, errCIBusy) || len(ct.gh.calls()) != 0 {
		t.Errorf("without room = %v, %d gh calls", err, len(ct.gh.calls()))
	}
	other.calls--
	if _, err := ct.p.refresh(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if n := len(ct.gh.calls()); n != most {
		t.Errorf("%d gh calls, %d reserved", n, most)
	}
	// Read again, all of it known: what it does not need is given back.
	ct.p.gh.same = newTTLCache[[]byte](0)
	ct.p.refreshes = nil
	ct.p.state[id].checked = time.Time{}
	if _, err := ct.p.refresh(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if got := ct.p.refreshes[0].calls; got != 3 {
		t.Errorf("%d calls kept of a read that made 3", got)
	}
	// The most pull requests a job takes still fit in a quiet minute.
	if n := 1 + ciRefreshSpare + maxJobPins; n > ciRefreshPerMinute {
		t.Errorf("a full job needs %d calls, over a minute's", n)
	}
}

// The hosts gh is signed in to are asked for once, for the repository and the
// one pushed to alike, even when nothing keeps the answer between the two.
func TestCICheckHostAsksOnce(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "git@work:o/r.git")
	ct.gh.reply("auth status --json=hosts", fakeGhReply{Out: `{"hosts":{"github.com":[{"state":"success"}]}}`})
	ct.p.gh.same = newTTLCache[[]byte](0)
	clock := time.Now()
	ct.p.gh.now = func() time.Time { clock = clock.Add(2 * ghAuthTTL); return clock }
	target := ciTarget{repo: ghRepo{Host: "work", Owner: "o", Name: "r"}, push: ghRepo{Host: "work", Owner: "me", Name: "r"}}
	if err := ct.p.checkHost(context.Background(), &target); err != nil {
		t.Fatal(err)
	}
	if target.repo.Host != "github.com" || target.push.Host != "github.com" {
		t.Errorf("hosts %q and %q", target.repo.Host, target.push.Host)
	}
	if n := len(ct.gh.calls()); n != 2 {
		t.Errorf("%d gh calls, want the hosts and the login", n)
	}
}

// Pull requests attached between the reservation and the read wait for the
// next read: never more calls than were reserved.
func TestCIRefreshReadsTheJobReserved(t *testing.T) {
	ct := newCITest(t, "feat", "origin", "https://github.com/o/r.git")
	id := ct.worktreeJob("feat")
	ct.list("feat")
	attached := false
	ct.p.now = func() time.Time {
		if !attached {
			attached = true
			if _, _, err := ct.agent.jobs.setJobCI(id, func(j *job) bool { return applyPRPins(ct.agent.jobs, j, []int{100, 101}, nil) == nil }); err != nil {
				t.Error(err)
			}
		}
		return time.Now()
	}
	j, err := ct.p.refresh(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if n := ct.gh.callsOf("pr view"); !attached || n != 0 {
		t.Errorf("read %d pull requests attached after the reservation", n)
	}
	if j.CI == nil || len(j.CI.Pins) != 2 {
		t.Errorf("the pull requests attached meanwhile were lost: %+v", j.CI)
	}
}
