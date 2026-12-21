package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// prDispatchTest is an agent API over a gitWorktreeFake whose group $main
// is a repository on disk, a remote standing for GitHub with pull request
// 7, and an approved review job of it.
type prDispatchTest struct {
	a      *agentAPI
	f      *gitWorktreeFake
	main   string
	remote string
	head   string
	j      job
}

func newPRDispatchTest(t *testing.T) *prDispatchTest {
	t.Helper()
	shortDispatch(t)
	remote, head := prTestRemote(t)
	main := newTestRepo(t)
	f := &gitWorktreeFake{fakeMux: &fakeMux{}}
	f.add("$main", main)
	rr := newTestRoots()
	a := &agentAPI{m: f, files: &filesAPI{git: rr.git, roots: rr}, home: tempDirReal(t), worktreeSlot: newWorktreeSlot()}
	a.prFetch = testPRFetcher(remote)
	store, err := newJobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.jobs = store
	a.dispatch = newDispatcher("")
	j, _ := store.create(job{Title: "Review #7", Prompt: "review", State: "todo", Workspace: "$main", Repo: main,
		Run: &jobRun{Kind: "claude", Setup: runSetupNone, PostReview: "draft", PR: &jobRunPR{Repo: "github.com/o/r", Number: 7, Head: head},
			ApprovedFrom: &jobRunSource{Source: prTriggerSource, ID: "t"}}})
	return &prDispatchTest{a: a, f: f, main: main, remote: remote, head: head, j: j}
}

func (pt *prDispatchTest) lease(t *testing.T) askClaim {
	t.Helper()
	self := askSelfClaim()
	leaseJob(t, pt.a.jobs, pt.j.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken})
	return self
}

func TestDispatchPRWorktree(t *testing.T) {
	pt := newPRDispatchTest(t)
	self := pt.lease(t)
	ctx := context.Background()
	tree, p, err := pt.a.dispatchPRWorktree(ctx, pt.j, self)
	if err != nil {
		t.Fatal(err)
	}
	if !inPRWorktrees(pt.a.home, tree.Dir) || !tree.Made || tree.Branch != "" || p.group.ID != tree.GroupID {
		t.Fatalf("tree %+v pane %s", tree, p.group.ID)
	}
	if _, err := prFetchedHead(ctx, pt.a.files.git, mustRepoInfo(t, pt.a.files.roots, pt.main), 7); err == nil {
		t.Error("the fetched ref stayed")
	}
	// Named after the job too: another trigger's review of the same head
	// gets a workspace of its own
	if got := pt.f.took(); len(got) != 1 || got[0] != "new pr-7-"+pt.head[:7]+"-"+pt.j.ID+" in "+tree.Dir {
		t.Errorf("calls %v", got)
	}
	if a, b := prGroupName(pt.a.m, 7, pt.head, "j1"), prGroupName(pt.a.m, 7, pt.head, "j2"); a == b {
		t.Errorf("one name %q for two jobs", a)
	}
	if got := prGroupName(&hcMux{}, 7, pt.head, "j1"); got != "" {
		t.Errorf("hc %q", got)
	}
	// Detached at the head, the pull request's file there, its agents'
	// config not
	if got := strings.TrimSpace(gitT(t, tree.Dir, "rev-parse", "HEAD")); got != pt.head {
		t.Errorf("HEAD %s", got)
	}
	if _, err := os.Stat(filepath.Join(tree.Dir, "pr.txt")); err != nil {
		t.Error(err)
	}
	l := pt.a.jobs.mustJob(t, pt.j.ID).Dispatch.Lease
	if l == nil || !l.PRTree || !l.TreeMade || l.Tree != tree.Dir || l.TreeGroup != tree.GroupID || l.Pane == "" {
		t.Fatalf("lease %+v", l)
	}
	// A start that fails after: the workspace closed, the worktree gone
	snap, _ := pt.f.Snapshot(ctx)
	if got := pt.a.undoPRTree(ctx, snap, *l); got != undoDone {
		t.Fatalf("undo = %d", got)
	}
	if _, err := os.Stat(tree.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree left: %v", err)
	}
	if got := pt.f.took(); len(got) != 1 || got[0] != "close "+tree.GroupID {
		t.Errorf("calls %v", got)
	}
}

func TestDispatchPRHeadMoved(t *testing.T) {
	pt := newPRDispatchTest(t)
	self := pt.lease(t)
	gitT(t, pt.remote, "commit", "-q", "--allow-empty", "-m", "moved")
	gitT(t, pt.remote, "update-ref", "refs/pull/7/head", strings.TrimSpace(gitT(t, pt.remote, "rev-parse", "HEAD")))
	if _, _, err := pt.a.dispatchPRWorktree(context.Background(), pt.j, self); !errors.Is(err, errPRHeadMoved) {
		t.Fatalf("err %v", err)
	}
	if got := pt.f.took(); len(got) != 0 {
		t.Errorf("calls %v", got)
	}
	if l := pt.a.jobs.mustJob(t, pt.j.ID).Dispatch.Lease; l == nil || l.TreeMade {
		t.Errorf("lease %+v", l)
	}
	// Nothing of the author's left in the repository's refs
	if out := gitT(t, pt.main, "for-each-ref", "refs/termote/"); strings.TrimSpace(out) != "" {
		t.Errorf("refs left: %s", out)
	}
	// Ended: the trigger makes a new round once the head is quiet
	pt.a.jobs.update(pt.j.ID, "", func(j *job) error { j.Dispatch = nil; return nil })
	pt.a.prTriggers = newPRTriggerRunner()
	now := time.Now()
	pt.a.prTriggers.due("t", now, time.Hour)
	pt.a.prTriggers.due("other", now, time.Hour)
	pt.a.abandonPRRound(pt.j, "moved", prMovedCode)
	if got := pt.a.jobs.mustJob(t, pt.j.ID); got.State != "abandoned" {
		t.Errorf("state %s", got.State)
	}
	// Its own trigger reads again at the next round; another keeps its turn
	if !pt.a.prTriggers.due("t", now, time.Hour) || pt.a.prTriggers.due("other", now, time.Hour) {
		t.Error("wake reset another trigger's turn")
	}
}

func TestDispatchPRRefusesLinkedRepo(t *testing.T) {
	pt := newPRDispatchTest(t)
	self := pt.lease(t)
	j := pt.j
	j.Repo = t.TempDir()
	if _, _, err := pt.a.dispatchPRWorktree(context.Background(), j, self); !errors.Is(err, errNoRepo) {
		t.Errorf("not a repository: %v", err)
	}
}

func TestPRFinishTree(t *testing.T) {
	pt := newPRDispatchTest(t)
	self := pt.lease(t)
	ctx := context.Background()
	tree, _, err := pt.a.dispatchPRWorktree(ctx, pt.j, self)
	if err != nil {
		t.Fatal(err)
	}
	j := pt.j
	j.Worktree = tree
	if !pt.a.prTreeJob(j) {
		t.Fatal("not a review's worktree")
	}
	// The review's draft is no change; anything else is
	writeFile(t, filepath.Join(tree.Dir, prReviewFile), "looks good\n")
	f, err := readPRFinishTree(ctx, pt.a.files, pt.a.home, j)
	if err != nil || !f.safe(nil) {
		t.Fatalf("draft only: %+v %v", f, err)
	}
	// Nor what the agent wrote where the checkout left the agents' files out
	writeFile(t, filepath.Join(tree.Dir, ".claude", "settings.local.json"), "{}\n")
	writeFile(t, filepath.Join(tree.Dir, "CLAUDE.md"), "notes\n")
	if f, err := readPRFinishTree(ctx, pt.a.files, pt.a.home, j); err != nil || !f.safe(nil) {
		t.Fatalf("the agent's own files: %+v %v", f, err)
	}
	// A left-out file in a folder status shows whole (".config/")
	writeFile(t, filepath.Join(tree.Dir, ".config", "mise", "config.toml"), "[tools]\n")
	if f, err := readPRFinishTree(ctx, pt.a.files, pt.a.home, j); err != nil || !f.safe(nil) {
		t.Fatalf(".config/mise/config.toml: %+v %v", f, err)
	}
	writeFile(t, filepath.Join(tree.Dir, ".config", "notes.txt"), "mine\n")
	if f, _ := readPRFinishTree(ctx, pt.a.files, pt.a.home, j); f.safe(nil) {
		t.Error("an untracked file beside it is safe")
	}
	if err := os.RemoveAll(filepath.Join(tree.Dir, ".config")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(tree.Dir, "pr.txt"), "changed\n")
	if f, _ := readPRFinishTree(ctx, pt.a.files, pt.a.home, j); f.safe(nil) {
		t.Error("a changed file is safe")
	}
	gitT(t, tree.Dir, "checkout", "-q", "--", "pr.txt")
	gitT(t, tree.Dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "agent's")
	if f, _ := readPRFinishTree(ctx, pt.a.files, pt.a.home, j); f.safe(nil) {
		t.Error("a commit of the agent's is safe")
	}
	if err := pt.a.removePRTreeOf(ctx, tree.GroupID, tree.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Error("worktree left")
	}
	// Already gone (a failed checkout removed it): done, so an undo does
	// not leave the job stopped for a worktree that is not there
	if err := removePRTree(ctx, pt.a.files, pt.a.home, tree.Dir); err != nil {
		t.Errorf("gone: %v", err)
	}
	// Outside the review worktrees' folder: never removed
	if err := removePRTree(ctx, pt.a.files, pt.a.home, pt.main); !errors.Is(err, errWorktreeNotLinked) {
		t.Errorf("main checkout: %v", err)
	}
	j.Worktree = &jobTree{Dir: pt.main, Made: true}
	if pt.a.prTreeJob(j) {
		t.Error("the main checkout is a review's worktree")
	}
}

func (s *jobStore) mustJob(t *testing.T, id string) job {
	t.Helper()
	j, ok := s.job(id)
	if !ok {
		t.Fatalf("no job %s", id)
	}
	return j
}

func TestPostDraftReview(t *testing.T) {
	pt := newPRDispatchTest(t)
	ctx := context.Background()
	tree, _, err := pt.a.dispatchPRWorktree(ctx, pt.j, pt.lease(t))
	if err != nil {
		t.Fatal(err)
	}
	pt.a.jobs.update(pt.j.ID, "", func(j *job) error { j.Dispatch, j.Worktree, j.State = nil, tree, "review"; return nil })
	fg, g := newFakeGh(t)
	pt.a.ci = &ciPoller{a: pt.a, gh: g, now: time.Now, state: map[string]*ciJobState{}, defaults: map[string]ciDefault{},
		targets: map[string]ciTargetAt{}}
	// Answers shared for ghSameCall as in production: the check must not
	// take one
	g.same = newTTLCache[[]byte](ghSameCall)
	// A page of the reviews, going back from before ("": the newest)
	page := func(before string) string {
		b := "-F before=null"
		if before != "" {
			b = "-f before=" + before
		}
		return "api graphql --hostname=github.com -f owner=o -f name=r -F n=7 " + b + " -f query=" + ghReviewsQuery +
			" --jq=" + ghReviewsJq(pt.head)
	}
	fg.reply(page(""), fakeGhReply{Out: `{"more":false,"cursor":"C0","bodies":[]}`})
	post := "api --method=POST --hostname=github.com repos/o/r/pulls/7/reviews --input="
	fg.reply(post+"*", fakeGhReply{Out: "1"})
	body := "Looks good, one nit.\n"
	writeFile(t, filepath.Join(tree.Dir, prReviewFile), body)
	sum, err := reviewFileHash(tree.Dir, prReviewFile)
	if err != nil {
		t.Fatal(err)
	}
	q := ask{ID: "Q1", Kind: askReview, Job: pt.j.ID, Files: []string{prReviewFile}, Hashes: []string{sum}}
	full := apiRequest("POST", "/", "")
	full = full.WithContext(withAuth(full.Context(), authInfo{Kind: authSession, Role: roleFull, SessionID: "s"}))
	// Not from the user's own browser: never posted
	for name, r := range map[string]*http.Request{
		"socket": onLocalSocket(apiRequest("POST", "/", "")),
		"bridge": onBridge(apiRequest("POST", "/", "")).WithContext(withAuth(context.Background(), authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "session"})),
	} {
		if got := pt.a.postDraftReview(ctx, r, q); got != errRunUserOnly.code {
			t.Errorf("%s: %q", name, got)
		}
	}
	// Changed since it was asked: not posted
	if got := pt.a.postDraftReview(ctx, full, ask{ID: "Q2", Kind: askReview, Job: pt.j.ID, Files: q.Files, Hashes: []string{strings.Repeat("0", 64)}}); got != errReviewFile.code {
		t.Errorf("changed: %q", got)
	}
	if got := pt.a.postDraftReview(ctx, full, q); got != reviewPosted {
		t.Fatalf("post: %q", got)
	}
	// A comment on the commit reviewed: never an approval
	calls := fg.calls()
	if len(calls) != 2 || !strings.HasPrefix(strings.Join(calls[1].Args, " "), post) {
		t.Fatalf("calls %+v", calls)
	}
	var sent map[string]string
	if err := json.Unmarshal([]byte(calls[1].Body), &sent); err != nil || len(sent) != 3 || sent["commit_id"] != pt.head ||
		sent["event"] != "COMMENT" || sent["body"] != body {
		t.Fatalf("sent %s: %v", calls[1].Body, err)
	}
	if got := pt.a.jobs.mustJob(t, pt.j.ID); !slices.Contains(jobEventTextsOf(got, "pr"), "review posted as a comment on #7") {
		t.Errorf("events %+v", got.Events)
	}
	// Approved again at once (its answer lost), the review on a page further
	// back: read fresh, found there, not posted twice
	fg.reply(page(""), fakeGhReply{Out: `{"more":true,"cursor":"C1","bodies":["Another one."]}`})
	fg.reply(page("C1"), fakeGhReply{Out: `{"more":false,"cursor":"C2","bodies":["Looks good, one nit.\r\n"]}`})
	if got := pt.a.postDraftReview(ctx, full, q); got != reviewPosted {
		t.Fatalf("again: %q", got)
	}
	if n := fg.callsOf(post); n != 1 {
		t.Errorf("posted %d times", n)
	}
	// Only the account's own reviews on the commit reviewed are read
	if jq := ghReviewsJq(pt.head); !strings.Contains(jq, "viewerDidAuthor") || !strings.Contains(jq, `.commit.oid == "`+pt.head+`"`) {
		t.Errorf("jq %s", jq)
	}
	// A history past the pages read: posted
	fg.reply(page("C1"), fakeGhReply{Out: `{"more":true,"cursor":"C1","bodies":[]}`})
	if got := pt.a.postDraftReview(ctx, full, q); got != reviewPosted || fg.callsOf(post) != 2 ||
		fg.callsOf(page("C1")) != 1+prReviewPagesMost-1 {
		t.Errorf("long history: %q, %d posts, %d pages", got, fg.callsOf(post), fg.callsOf(page("C1")))
	}
	// The reviews not read: not posted, the reason kept
	fg.reply(page(""), fakeGhReply{Err: "HTTP 401: Bad credentials", Code: 1})
	if got := pt.a.postDraftReview(ctx, full, q); got != errGhAuth.code || fg.callsOf(post) != 2 {
		t.Errorf("reviews unread: %q", got)
	}
	// Not a trigger's draft: nothing
	for name, edit := range map[string]func(j *job){
		"post":     func(j *job) { j.Run.PostReview = "post" },
		"schedule": func(j *job) { j.Run.PostReview, j.Run.ApprovedFrom.Source = "draft", scheduleSource },
	} {
		pt.a.jobs.update(pt.j.ID, "", func(j *job) error { edit(j); return nil })
		if got := pt.a.postDraftReview(ctx, full, q); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := pt.a.postDraftReview(ctx, full, ask{Kind: askReview, Job: pt.j.ID, Files: []string{"other.md"}, Hashes: []string{sum}}); got != "" {
		t.Errorf("another file: %q", got)
	}
}

// No command of the user's worktree setup runs in a review's worktree:
// neither a job finish's teardown nor the Worktrees route's.
func TestPRTreeRunsNoTeardown(t *testing.T) {
	home := tempDirReal(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	remote, head := prTestRemote(t)
	main := newTestRepo(t)
	rr := newTestRoots()
	repo := mustRepoInfo(t, rr, main)
	ctx := context.Background()
	if err := testPRFetcher(remote).fetch(ctx, repo, testRepo, 7, head); err != nil {
		t.Fatal(err)
	}
	path, err := prWorktreePath(home, repo.Name, 7, head, strings.Repeat("7", 16), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := addPRWorktree(ctx, rr.git, repo, path, head); err != nil {
		t.Fatal(err)
	}
	setup := testSetup(t)
	marker := filepath.Join(t.TempDir(), "teardown")
	key, _ := worktreeSetupKey(main)
	if _, err := setup.store.put(key, worktreeSetupConfig{Teardown: []string{shellLines("pwd > "+marker, "(Get-Location).Path | Set-Content '"+marker+"'")}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	f := &gitWorktreeFake{fakeMux: &fakeMux{}}
	f.add("$main", main)
	f.add("$pr", path)
	a := &agentAPI{m: f, files: &filesAPI{git: rr.git, roots: rr}, home: home, setup: setup}
	j := job{Run: &jobRun{PR: &jobRunPR{Repo: "github.com/o/r", Number: 7, Head: head}}, Worktree: &jobTree{Dir: path, Made: true}}
	a.finishTeardown(ctx, nil, j, finishPlan{tree: finishTree{repo: mustRepoInfo(t, rr, path)}})
	gm := &gitWorktreeMux{m: f, git: rr.git, roots: rr, nest: newGitNester(rr), base: filepath.Join(home, "worktrees"), validName: nameCheck(true)}
	h := http.NewServeMux()
	registerWorktreeRoutes(h, f, gm, rr, hostAllowlist{}, newWorktreeSlot(), setup)
	b, _ := json.Marshal(map[string]any{"force": false, "path": path, "branch": ""})
	rec := serve(h, apiRequest("DELETE", "/api/mux/worktrees/$pr", string(b)))
	if rec.Code != http.StatusOK {
		t.Fatalf("remove = %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a teardown ran in the review's worktree")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree left: %v", err)
	}
}

// herdrLikeMux is a backend with worktrees of its own, as Herdr is: its
// list never holds a review's detached worktree.
type herdrLikeMux struct {
	*fakeMux
	*finishWM
}

func TestPRFinishGroupsOnWorktreeBackend(t *testing.T) {
	home := tempDirReal(t)
	dir := filepath.Join(home, ".termote", "pr-worktrees", "r", "pr-7-"+strings.Repeat("a", 12))
	a := &agentAPI{m: herdrLikeMux{fakeMux: &fakeMux{}, finishWM: &finishWM{}}, home: home}
	a.wm = a.m.(worktreeMux)
	j := job{Run: &jobRun{PR: &jobRunPR{Repo: "github.com/o/r", Number: 7, Head: strings.Repeat("a", 40)}},
		Worktree: &jobTree{Dir: dir, GroupID: "$pr", Made: true}}
	snap := Snapshot{Groups: []Group{{ID: "$pr", Tabs: []Tab{{Panes: []Pane{{ID: "%1", Process: &ProcessInfo{Cwd: dir}}}}}}}}
	groups, _, err := a.worktreeGroups(context.Background(), snap, j)
	if err != nil || !slices.Equal(groups, []string{"$pr"}) {
		t.Fatalf("groups = %v, %v", groups, err)
	}
	// Any other job's worktree must still be in the backend's list
	j.Run.PR = nil
	j.Worktree.Dir = filepath.Join(home, "worktrees", "b")
	if _, _, err := a.worktreeGroups(context.Background(), snap, j); !errors.Is(err, errWorktreeChanged) {
		t.Errorf("another job's worktree: %v", err)
	}
}
