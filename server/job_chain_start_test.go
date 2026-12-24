package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// chainFake is a dispatchFake that has worktrees.
type chainFake struct{ *dispatchFake }

func (chainFake) Caps() Caps {
	return Caps{Files: true, AgentStart: true, AgentStartCodex: true, Worktrees: true}
}

// chainWM makes real worktrees of a dispatchFake's repository, each opened
// as a workspace whose pane runs an agent.
type chainWM struct {
	fakeWorktreeMux
	f     *dispatchFake
	repo  string
	base  string // where the worktrees go
	bases []string
	from  string // makes the worktree from this commit whatever was asked
}

func (m *chainWM) git(args ...string) error {
	out, err := exec.Command("git", append([]string{"-C", m.repo}, args...)...).CombinedOutput()
	if err != nil {
		return errors.New(string(out))
	}
	return nil
}

func (m *chainWM) dir(branch string) string {
	return filepath.Join(m.base, strings.ReplaceAll(branch, "/", "-"))
}

func (m *chainWM) CreateWorktree(_ context.Context, _, branch, base, _ string) (string, error) {
	m.bases = append(m.bases, base)
	if base = cmp.Or(m.from, base); base == "" {
		base = "HEAD"
	}
	if err := m.git("worktree", "add", "-q", "-b", branch, m.dir(branch), base); err != nil {
		return "", err
	}
	m.f.mu.Lock()
	defer m.f.mu.Unlock()
	id := "wt-" + branch
	p := Pane{ID: shellStartPane, Process: &ProcessInfo{Name: "claude", Cwd: m.dir(branch)}, Agent: &AgentInfo{Name: "claude", Status: "idle"}}
	if m.f.shellOnly {
		p.Process.Name, p.Agent = "zsh", nil
	}
	m.f.snap.Groups = append(slices.Clone(m.f.snap.Groups), Group{ID: id, Tabs: []Tab{{ID: "t", Key: id + ":t", Panes: []Pane{p}}}})
	return id, nil
}

func (m *chainWM) ListWorktrees(context.Context, string) (WorktreeList, error) {
	l := WorktreeList{RepoRoot: m.repo, Worktrees: []Worktree{{Path: m.repo, Branch: "main"}}}
	out, err := exec.Command("git", "-C", m.repo, "worktree", "list", "--porcelain").Output()
	var path string
	for _, line := range strings.Split(string(out), "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			path = p
		}
		if b, ok := strings.CutPrefix(line, "branch refs/heads/"); ok && b != "main" {
			l.Worktrees = append(l.Worktrees, Worktree{Path: filepath.FromSlash(path), Branch: b, Linked: true})
		}
	}
	return l, err
}

func (m *chainWM) RemoveWorktree(_ context.Context, id string, _ bool) error {
	m.close(id)
	return m.git("worktree", "remove", m.dir(strings.TrimPrefix(id, "wt-")))
}

// close takes workspace id off the snapshot, its worktree left.
func (m *chainWM) close(id string) {
	m.f.mu.Lock()
	defer m.f.mu.Unlock()
	m.f.busy[shellStartPane] = false
	m.f.snap.Groups = slices.DeleteFunc(slices.Clone(m.f.snap.Groups), func(g Group) bool { return g.ID == id })
}

type chainStarts struct {
	t  *testing.T
	a  *agentAPI
	f  *dispatchFake
	wm *chainWM
}

// newChainStarts is a server over a real repository whose worktrees are
// real, with no job yet.
func newChainStarts(t *testing.T) *chainStarts {
	t.Helper()
	a, f, j := dispatchStartTest(t)
	set(t, a.jobs, j.ID, func(j *job) { j.State = "abandoned" })
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.name", "t"}, {"config", "user.email", "t@t"},
		{"commit", "-q", "--allow-empty", "-m", "one"}} {
		gitIn(t, f.dir, args...)
	}
	f.setAgent(AgentSession{ID: testSessionID, Agent: "claude", Target: shellStartPane, PID: 4242}, true)
	a.m = chainFake{f}
	if a.files == nil {
		a.files = registerFilesRoutes(http.NewServeMux(), f, hostAllowlist{}, nil)
	}
	a.worktreeSlot = newWorktreeSlot()
	wm := &chainWM{f: f, repo: f.dir, base: tempDirReal(t)}
	a.wm = wm
	return &chainStarts{t: t, a: a, f: f, wm: wm}
}

// add adds an approved job on branch, going on from after when it names any.
func (cs *chainStarts) add(branch string, after ...string) string {
	cs.t.Helper()
	j, err := cs.a.jobs.create(job{Title: branch, Prompt: "do " + branch, State: "todo", Workspace: "g", Repo: cs.f.dir, After: after,
		Run: &jobRun{Kind: "claude", Setup: runSetupNone, Worktree: &jobRunTree{Branch: branch}, AfterCheck: len(after) > 0}})
	if err != nil {
		cs.t.Fatal(err)
	}
	set(cs.t, cs.a.jobs, j.ID, approveNow)
	return j.ID
}

// next is the job the dispatcher would start now, "" for none.
func (cs *chainStarts) next() string {
	cs.t.Helper()
	snap, err := cs.a.freshSnapshot(context.Background())
	if err != nil {
		cs.t.Fatal(err)
	}
	j, _, ok := cs.a.nextDispatch(snap)
	if !ok {
		return ""
	}
	return j.ID
}

// start starts job id as a round does.
func (cs *chainStarts) start(id string) job {
	cs.t.Helper()
	cs.a.dispatchJob(context.Background(), got(cs.t, cs.a.jobs, id))
	return got(cs.t, cs.a.jobs, id)
}

// passes commits in job id's worktree and has its check pass there; its
// workspace is closed, so the next agent is the only one.
func (cs *chainStarts) passes(id, state string) string {
	cs.t.Helper()
	j := got(cs.t, cs.a.jobs, id)
	gitIn(cs.t, j.Worktree.Dir, "commit", "-q", "--allow-empty", "-m", "work of "+j.Title)
	sha := headOf(cs.t, j.Worktree.Dir, "HEAD")
	set(cs.t, cs.a.jobs, id, func(j *job) {
		j.State, j.Agent, j.Check = state, nil, &jobCheck{State: checkPassed, Head: sha, Repo: cs.f.dir}
	})
	cs.wm.close("wt-" + j.Worktree.Branch)
	return sha
}

// Three jobs in a row, approved once: each starts by itself, from the commit
// the one before passed at, and nothing that one does later moves it.
func TestChainOfThree(t *testing.T) {
	logs := captureLog(t)
	cs := newChainStarts(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	c := cs.add("feat/c", b)
	if n := cs.next(); n != a {
		t.Fatalf("first %q", n)
	}
	first := cs.start(a)
	if first.State != "active" || first.Worktree == nil {
		t.Fatalf("a %+v %+v\n%s", first, first.Dispatch, logs)
	}
	if n := cs.next(); n != "" {
		t.Errorf("%q starts before a passed", n)
	}
	passed := cs.passes(a, "review")
	if n := cs.next(); n != b {
		t.Fatalf("second %q", n)
	}
	second := cs.start(b)
	if second.State != "active" || second.Dispatch.Tree == nil || second.Dispatch.Tree.Base != passed || second.Dispatch.Tree.Start != passed ||
		second.Dispatch.Tree.From != a || headOf(t, second.Worktree.Dir, "HEAD") != passed {
		t.Fatalf("b %+v tree %+v\n%s", second.Dispatch, second.Dispatch.Tree, logs)
	}
	if !strings.Contains(logs.String(), `base="`+passed+`" from="`+a+`"`) {
		t.Errorf("audit names no base: %s", logs)
	}
	// Later work in a's worktree moves nothing any more.
	gitIn(t, first.Worktree.Dir, "commit", "-q", "--allow-empty", "-m", "later")
	sha := cs.passes(b, "done")
	if n := cs.next(); n != c {
		t.Fatalf("third %q", n)
	}
	if third := cs.start(c); third.State != "active" || third.Dispatch.Tree.Base != sha {
		t.Fatalf("c %+v\n%s", third.Dispatch, logs)
	}
}

// A job set done by a command with a failed check never starts the next one,
// and a job that asks for no check starts the next as before.
func TestChainWaitsForTheCheck(t *testing.T) {
	cs := newChainStarts(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	set(t, cs.a.jobs, a, func(j *job) { j.State, j.Check = "done", &jobCheck{State: checkFailed} })
	if n := cs.next(); n != "" {
		t.Errorf("%q starts after a failed check", n)
	}
	// Even picked before that was known, the lease is refused.
	if j := cs.start(b); j.State != "todo" || j.leasing() || len(cs.wm.bases) != 0 {
		t.Errorf("started %+v", j)
	}
	set(t, cs.a.jobs, b, func(j *job) { j.Run.AfterCheck = false; approveNow(j) })
	if n := cs.next(); n != b {
		t.Errorf("the plain rule: %q", n)
	}
	if j := cs.start(b); j.State != "active" || cs.wm.bases[0] != "" || j.Dispatch.Tree != nil {
		t.Errorf("plain start %+v bases %q", j.Dispatch, cs.wm.bases)
	}
}

// Two branches nobody merged wait for the user, told in the list, and keep
// no other job from starting.
func TestChainWaitsForAMerge(t *testing.T) {
	cs := newChainStarts(t)
	done := func(branch string) string {
		sha := commitOn(t, cs.f.dir, branch, "main")
		j, err := cs.a.jobs.create(job{Title: branch, State: "done", Check: &jobCheck{State: checkPassed, Head: sha}})
		if err != nil {
			t.Fatal(err)
		}
		return j.ID
	}
	x, y := done("x"), done("y")
	b := cs.add("feat/b", x, y)
	other := cs.add("feat/other")
	if n := cs.next(); n != other {
		t.Errorf("next %q, want the other job", n)
	}
	want := []autoWait{{x, chainWaitMerge}, {y, chainWaitMerge}}
	view := cs.a.viewJob(got(t, cs.a.jobs, b))
	if !slices.Equal(view.AutoWaits, want) {
		t.Errorf("waits %v", view.AutoWaits)
	}
	if view.Ready || view.BlockedBy != blockWaitsOn {
		t.Errorf("ready though it waits: %q", view.BlockedBy)
	}
	// With Automation off too, so start --job is not tried in vain.
	cs.a.dispatch.cfg.cur.Enabled = false
	if view := cs.a.viewJob(got(t, cs.a.jobs, b)); !slices.Equal(view.AutoWaits, want) {
		t.Errorf("off: waits %v", view.AutoWaits)
	}
	cs.a.dispatch.cfg.cur.Enabled = true
	if j := cs.start(b); j.State != "todo" || len(cs.wm.bases) != 0 {
		t.Errorf("started %+v", j)
	}
	gitIn(t, cs.f.dir, "merge", "-q", "-m", "m", "x", "y")
	set(t, cs.a.jobs, other, func(j *job) { j.State = "abandoned" })
	if n := cs.next(); n != b {
		t.Errorf("merged: next %q", n)
	}
	if view := cs.a.viewJob(got(t, cs.a.jobs, b)); len(view.AutoWaits) != 0 {
		t.Errorf("still waits %v", view.AutoWaits)
	}
	if j := cs.start(b); j.State != "active" || j.Dispatch.Tree.From != "" || j.Dispatch.Tree.Base != headOf(t, cs.f.dir, "main") {
		t.Errorf("merged start %+v", j.Dispatch)
	}
	// A repository that cannot be read waits, and says nothing wrong.
	cs.a.files = nil
	c := cs.add("feat/c", x)
	if n := cs.next(); n != "" {
		t.Errorf("no git: next %q", n)
	}
	if j := cs.start(c); j.State != "todo" || j.Dispatch != nil {
		t.Errorf("no git: %+v", j.Dispatch)
	}
}

// The lease is for the work the base was chosen from: other work since
// refuses it.
func TestChainLeaseOfOtherWork(t *testing.T) {
	cs := newChainStarts(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	sha := commitOn(t, cs.f.dir, "x", "main")
	set(t, cs.a.jobs, a, func(j *job) { j.State, j.Check = "review", &jobCheck{State: checkPassed, Head: sha} })
	j := got(t, cs.a.jobs, b)
	var l jobLease
	if err := cs.a.chainLease(t.Context(), j, &l); err != nil || l.Base != sha || l.From != a {
		t.Fatalf("lease %+v %v", l, err)
	}
	set(t, cs.a.jobs, a, func(j *job) { j.Check.Head = headOf(t, cs.f.dir, "main") })
	if _, err := cs.a.jobs.takeLease(b, runDigest(j), l); err != errRunChanged {
		t.Errorf("lease of other work: %v", err)
	}
}

func TestChainStartStops(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(cs *chainStarts, a string)
		code    string
	}{
		"the commit is gone": {func(cs *chainStarts, a string) {
			set(cs.t, cs.a.jobs, a, func(j *job) { j.Check.Head, j.Check.Repo = shaA, cs.f.dir })
		}, chainBaseMissing},
		"the branch exists": {func(cs *chainStarts, _ string) { gitIn(cs.t, cs.f.dir, "branch", "feat/b") }, chainBranchExists},
		"another commit":    {func(cs *chainStarts, _ string) { cs.wm.from = "main" }, chainBaseOther},
	} {
		t.Run(name, func(t *testing.T) {
			cs := newChainStarts(t)
			cs.f.shellOnly = true // no agent keeps the workspace
			var told []string
			cs.a.dispatchFailed = func(id string) { told = append(told, id) }
			a := cs.add("feat/a")
			b := cs.add("feat/b", a)
			sha := commitOn(t, cs.f.dir, "x", "main")
			set(t, cs.a.jobs, a, func(j *job) { j.State, j.Check = "review", &jobCheck{State: checkPassed, Head: sha} })
			c.prepare(cs, a)
			j := cs.start(b)
			if j.leasing() || j.State != "todo" || !j.Dispatch.Failed || j.Dispatch.Error != c.code || !slices.Equal(told, []string{b}) ||
				!slices.Contains(jobEventTextsOf(j, "run"), chainStopText[c.code]) {
				t.Errorf("job %+v told %v", j.Dispatch, told)
			}
			if n := cs.next(); n != "" {
				t.Errorf("starts again: %q", n)
			}
			// A branch that is not at the commit it was to start from stays.
			if exists := cs.wm.git("rev-parse", "--verify", "refs/heads/feat/b") == nil; exists != (c.code != chainBaseMissing) {
				t.Errorf("branch there: %v", exists)
			}
		})
	}
}

// A first start that fails once its worktree is made leaves nothing in the
// way of the second.
func TestChainSecondStart(t *testing.T) {
	cs := newChainStarts(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	sha := commitOn(t, cs.f.dir, "x", "main")
	set(t, cs.a.jobs, a, func(j *job) { j.State, j.Check = "review", &jobCheck{State: checkPassed, Head: sha} })
	cs.f.shellOnly, cs.f.busy[shellStartPane] = true, true
	if j := cs.start(b); j.Dispatch.Fails != 1 || j.Dispatch.Failed || j.leasing() {
		t.Fatalf("first %+v", j.Dispatch)
	}
	if cs.wm.git("rev-parse", "--verify", "refs/heads/feat/b") == nil {
		t.Error("the branch is left")
	}
	cs.f.shellOnly, cs.f.busy[shellStartPane] = false, false
	if j := cs.start(b); j.State != "active" || j.Dispatch.Tree.Base != sha {
		t.Errorf("second %+v", j.Dispatch)
	}
}

func TestDropChainBranch(t *testing.T) {
	cs := newChainStarts(t)
	a := cs.add("feat/a")
	j := got(t, cs.a.jobs, cs.add("feat/b", a))
	main := headOf(t, cs.f.dir, "main")
	there := func() bool { return cs.wm.git("rev-parse", "--verify", "refs/heads/feat/b") == nil }
	drop := func(l jobLease) {
		j.Dispatch = &jobDispatch{Lease: &l}
		cs.a.dropChainBranch(t.Context(), j)
	}
	own := jobLease{BranchNew: true, Base: main}
	drop(own) // none there
	gitIn(t, cs.f.dir, "branch", "feat/b")
	drop(jobLease{Base: main})
	if !there() {
		t.Error("deleted a branch it did not make")
	}
	gitIn(t, cs.f.dir, "branch", "-f", "feat/b", commitOn(t, cs.f.dir, "x", "main"))
	if drop(own); !there() {
		t.Error("deleted a branch with commits on it")
	}
	gitIn(t, cs.f.dir, "branch", "-f", "feat/b", main)
	files := cs.a.files
	cs.a.files = nil
	if drop(own); !there() {
		t.Error("deleted without git")
	}
	cs.a.files = files
	if drop(own); there() {
		t.Error("its own branch is left")
	}
}

// chainStart gives up once the lease is gone, and says so when it cannot
// read the repository.
func TestChainStartReads(t *testing.T) {
	cs := newChainStarts(t)
	a := cs.add("feat/a")
	id := cs.add("feat/b", a)
	self := askSelfClaim()
	if _, err := cs.a.chainStart(t.Context(), got(t, cs.a.jobs, id), self); err != errJobNotTodo {
		t.Errorf("no lease: %v", err)
	}
	main := headOf(t, cs.f.dir, "main")
	leaseJob(t, cs.a.jobs, id, jobLease{PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken, Base: main})
	j := got(t, cs.a.jobs, id)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := cs.a.chainStart(ctx, j, self); err == nil {
		t.Error("started though stopped")
	}
	if base, err := cs.a.chainStart(t.Context(), j, self); err != nil || base != main || !got(t, cs.a.jobs, id).Dispatch.Lease.BranchNew {
		t.Errorf("%q %v", base, err)
	}
	cs.a.files = nil
	if _, err := cs.a.chainStart(t.Context(), j, self); err != errWorktreeUnsupported {
		t.Errorf("no git: %v", err)
	}
}
