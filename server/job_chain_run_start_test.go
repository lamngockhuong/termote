package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// Where start --job of an approved run (job_run_start.go) meets the jobs that
// go on from checked ones (job_chain.go).

// newChainCLI is newChainStarts with the dispatcher running, Automation off
// and the job routes served, for start --job.
func newChainCLI(t *testing.T) (*chainStarts, *jobsTest) {
	t.Helper()
	cs := newChainStarts(t)
	cs.a.dispatch.cfg.cur.Enabled = false
	cs.a.dispatch.begin(t.Context())
	mux := http.NewServeMux()
	cs.a.registerJobRoutes(mux)
	return cs, &jobsTest{t: t, mux: mux, agent: cs.a}
}

// bypassed approves job id again in bypass mode.
func (cs *chainStarts) bypassed(id string) {
	cs.t.Helper()
	set(cs.t, cs.a.jobs, id, func(j *job) { j.Run.Mode = "bypass"; approveNow(j) })
}

// ask asks for the start of job id as start --job does.
func (cs *chainStarts) ask(jt *jobsTest, id string) (int, string) {
	cs.t.Helper()
	code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs/"+id+"/run/start", map[string]any{"digest": runDigest(got(cs.t, cs.a.jobs, id))})
	c, _ := out["code"].(string)
	return code, c
}

// settle waits for the start under way of job id to end.
func (cs *chainStarts) settle(id string) job {
	cs.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if j := got(cs.t, cs.a.jobs, id); !j.leasing() && !cs.a.dispatch.busy(id) {
			return j
		}
		if time.Now().After(deadline) {
			cs.t.Fatalf("still starting: %+v", got(cs.t, cs.a.jobs, id).Dispatch)
		}
	}
}

// start --job starts a chained job from the commit that passed, before its
// job is done, and uses that job's approval only, once.
func TestRunStartChained(t *testing.T) {
	logs := captureLog(t)
	cs, jt := newChainCLI(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	c := cs.add("feat/c", b)
	for _, id := range []string{a, b, c} {
		cs.bypassed(id)
	}
	if code, _ := cs.ask(jt, a); code != http.StatusAccepted {
		t.Fatalf("a = %d", code)
	}
	if j := cs.settle(a); j.State != "active" || !j.Dispatch.Used {
		t.Fatalf("a %+v\n%s", j.Dispatch, logs)
	}
	passed := cs.passes(a, "review")
	for _, id := range []string{b, c} {
		if j := got(t, cs.a.jobs, id); j.Dispatch != nil && j.Dispatch.Used || !runApproved(j) {
			t.Errorf("a's start used the approval of %s: %+v", j.Title, j.Dispatch)
		}
	}
	if code, _ := cs.ask(jt, b); code != http.StatusAccepted {
		t.Fatalf("b = %d", code)
	}
	j := cs.settle(b)
	if j.State != "active" || !j.Dispatch.Used || !j.Dispatch.Manual || j.Dispatch.Tree == nil || j.Dispatch.Tree.Base != passed ||
		j.Dispatch.Tree.From != a || headOf(t, j.Worktree.Dir, "HEAD") != passed {
		t.Fatalf("b %+v\n%s", j.Dispatch, logs)
	}
	if typed := cs.f.typedLines(); len(typed) != 2 || !strings.Contains(typed[1], "bypass") && !strings.Contains(typed[1], "--dangerously-skip-permissions") {
		t.Errorf("typed %q", typed)
	}
	if want := `by="socket"`; !strings.Contains(logs.String(), `base="`+passed+`" from="`+a+`"`) || !strings.Contains(logs.String(), want) {
		t.Errorf("audit: %s", logs)
	}
	// Back to do, it waits for a new approval on both ways, though the one
	// before it still lets it.
	cs.wm.close("wt-feat/b")
	cs.a.jobBackToTodo(b, "gone")
	if code, why := cs.ask(jt, b); code != http.StatusConflict || why != "run_used" {
		t.Errorf("b again = %d %s", code, why)
	}
	if n := cs.next(); n != "" {
		t.Errorf("Automation takes %q", n)
	}
}

// Automation uses the approval of a chained job up as well, and one approval
// of the whole chain gives each job one more start, never two.
func TestChainApprovalIsForOneStart(t *testing.T) {
	stubUnattended(t, true)
	cs, jt := newChainCLI(t)
	cs.a.dispatch.cfg.cur.Enabled = true
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	sha := commitOn(t, cs.f.dir, "x", "main")
	set(t, cs.a.jobs, a, func(j *job) { j.State, j.Check = "review", &jobCheck{State: checkPassed, Head: sha} })
	cs.bypassed(b)
	if j := cs.start(b); j.State != "active" || !j.Dispatch.Used {
		t.Fatalf("b %+v", j.Dispatch)
	}
	cs.wm.close("wt-feat/b")
	cs.a.jobBackToTodo(b, "gone")
	if j := cs.start(b); j.State != "todo" || j.leasing() || len(cs.wm.bases) != 1 {
		t.Errorf("started twice: %+v", j.Dispatch)
	}
	approve := func() (int, map[string]any) {
		j := got(t, cs.a.jobs, b)
		return jt.do("full", http.MethodPost, "/api/mux/jobs/runs/approve", map[string]any{"jobs": []any{map[string]any{"id": b,
			"updated": j.Updated.Format(time.RFC3339Nano), "digest": runDigest(j), "after": j.After, "shown": []string{"afterCheck"}}}})
	}
	// Not while a start that used the last one is still under way.
	set(t, cs.a.jobs, b, func(j *job) { j.Worktree, j.Dispatch.Lease = nil, &jobLease{Step: leaseTaken} })
	if code, out := approve(); code != http.StatusConflict || refusedCodes(out)[b] != "job_dispatching" {
		t.Errorf("under way = %d %v", code, out)
	}
	set(t, cs.a.jobs, b, func(j *job) {
		j.Dispatch.Lease = nil
		j.Dispatch.Failed, j.Dispatch.Fails, j.Dispatch.Error = true, 1, "bind"
	})
	if code, out := approve(); code != http.StatusOK {
		t.Fatalf("approve = %d %v", code, out)
	}
	if d := got(t, cs.a.jobs, b).Dispatch; d.Used || d.Failed || d.Fails != 0 || d.Error != "" {
		t.Errorf("after the approval %+v", d)
	}
	if n := cs.next(); n != b {
		t.Errorf("next %q", n)
	}
}

// A chained job the one before does not let start yet starts nothing, with
// why, and its approval stays.
func TestRunStartChainedWaits(t *testing.T) {
	passed := func(cs *chainStarts, branch string) *jobCheck {
		return &jobCheck{State: checkPassed, Head: commitOn(cs.t, cs.f.dir, branch, "main")}
	}
	for name, c := range map[string]struct {
		prepare func(cs *chainStarts, a, b string)
		code    string
	}{
		"to do": {func(*chainStarts, string, string) {}, "job_waits"},
		"done by a command": {func(cs *chainStarts, a, _ string) {
			set(cs.t, cs.a.jobs, a, func(j *job) { j.State = "done" })
		}, "job_waits"},
		"done, its check failed": {func(cs *chainStarts, a, _ string) {
			set(cs.t, cs.a.jobs, a, func(j *job) { j.State, j.Check = "done", &jobCheck{State: checkFailed} })
		}, "job_waits"},
		"let through, no commit read": {func(cs *chainStarts, a, _ string) {
			set(cs.t, cs.a.jobs, a, func(j *job) {
				j.State, j.Worktree, j.Cleared = "done", &jobTree{Dir: "/gone", Branch: "x"}, &jobCleared{}
			})
		}, "job_waits"},
		"two branches not merged": {func(cs *chainStarts, a, b string) {
			other := cs.add("feat/other")
			for id, branch := range map[string]string{a: "x", other: "y"} {
				check := passed(cs, branch)
				set(cs.t, cs.a.jobs, id, func(j *job) { j.State, j.Check = "done", check })
			}
			set(cs.t, cs.a.jobs, b, func(j *job) { j.After = []string{a, other} })
			set(cs.t, cs.a.jobs, b, approveNow)
		}, "chain_unmerged"},
		"approved for other jobs": {func(cs *chainStarts, a, b string) {
			check := passed(cs, "x")
			set(cs.t, cs.a.jobs, a, func(j *job) { j.State, j.Check = "done", check })
			set(cs.t, cs.a.jobs, b, func(j *job) { j.Run.Approval.After = nil })
		}, "run_unapproved"},
	} {
		t.Run(name, func(t *testing.T) {
			cs, jt := newChainCLI(t)
			a := cs.add("feat/a")
			b := cs.add("feat/b", a)
			cs.bypassed(b)
			c.prepare(cs, a, b)
			if code, why := cs.ask(jt, b); code != http.StatusConflict || why != c.code {
				t.Errorf("= %d %s, want %s", code, why, c.code)
			}
			if j := got(t, cs.a.jobs, b); j.State != "todo" || j.leasing() || j.Dispatch != nil || len(cs.wm.bases) != 0 || len(cs.f.typedLines()) != 0 || cs.a.dispatch.busy(b) {
				t.Errorf("started %+v bases %q", j.Dispatch, cs.wm.bases)
			}
		})
	}
}

// A start that ends before the agent's line leaves the approval unused: the
// commit it goes on from is gone, or its workspace closed since.
func TestRunStartChainedStops(t *testing.T) {
	cs, jt := newChainCLI(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	cs.bypassed(b)
	set(t, cs.a.jobs, a, func(j *job) { j.State, j.Check = "review", &jobCheck{State: checkPassed, Head: shaA, Repo: cs.f.dir} })
	if code, _ := cs.ask(jt, b); code != http.StatusAccepted {
		t.Fatalf("start = %d", code)
	}
	if j := cs.settle(b); j.State != "todo" || !j.Dispatch.Failed || j.Dispatch.Used || j.Dispatch.Error != chainBaseMissing {
		t.Errorf("gone commit %+v", j.Dispatch)
	}
	if code, why := cs.ask(jt, b); code != http.StatusConflict || why != "run_stopped" {
		t.Errorf("again = %d %s", code, why)
	}
	sha := commitOn(t, cs.f.dir, "x", "main")
	set(t, cs.a.jobs, a, func(j *job) { j.Check.Head = sha })
	set(t, cs.a.jobs, b, func(j *job) { j.Dispatch = nil })
	j := got(t, cs.a.jobs, b)
	l := jobLease{Step: leaseTaken, Manual: true, group: "closed"}
	self := askSelfClaim()
	l.PID, l.ProcStart = self.PID, self.ProcStart
	if err := cs.a.chainLease(t.Context(), j, &l); err != nil {
		t.Fatal(err)
	}
	leased, err := cs.a.jobs.takeLease(b, runDigest(j), l)
	if err != nil {
		t.Fatal(err)
	}
	cs.a.runLease(t.Context(), leased, self)
	if j := got(t, cs.a.jobs, b); j.Dispatch.Error != errRunMismatch || j.Dispatch.Failed || j.Dispatch.Used || len(cs.wm.bases) != 0 {
		t.Errorf("closed workspace %+v bases %q", j.Dispatch, cs.wm.bases)
	}
	if !cs.a.runViewOf(got(t, cs.a.jobs, b)).Approved {
		t.Error("the approval is gone")
	}
}

// A chained job never starts as one without a run, from this machine's CLI
// or a machine's: that start knows no commit. A browser's is the user's own.
func TestCLIJobStartChained(t *testing.T) {
	cs, _ := newChainCLI(t)
	b := cs.add("feat/b", cs.add("feat/a"))
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	as := func(auth authInfo) *http.Request { return req.WithContext(withAuth(req.Context(), auth)) }
	for what, r := range map[string]*http.Request{
		"socket":    onLocalSocket(req),
		"a machine": onBridge(as(authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "socket"})),
	} {
		if err := cs.a.checkCLIJobStart(r, b); !errors.Is(err, errRunApproved) {
			t.Errorf("%s, approved: %v", what, err)
		}
	}
	set(t, cs.a.jobs, b, func(j *job) { j.Run.Approval = nil })
	for what, r := range map[string]*http.Request{
		"socket":    onLocalSocket(req),
		"a machine": onBridge(as(authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "socket"})),
	} {
		if err := cs.a.checkCLIJobStart(r, b); !errors.Is(err, errRunUnapproved) {
			t.Errorf("%s, not approved: %v", what, err)
		}
	}
	if err := cs.a.checkCLIJobStart(as(authInfo{Kind: authSession, Role: roleFull}), b); err != nil {
		t.Errorf("a browser: %v", err)
	}
	// Where no run can be approved (a container) it is no other.
	cs.a.dispatch = nil
	if err := cs.a.checkCLIJobStart(onLocalSocket(req), b); !errors.Is(err, errRunUnapproved) {
		t.Errorf("no dispatcher: %v", err)
	}
}

// The ready list holds a chained job by the rule its start goes by.
func TestJobReadyChained(t *testing.T) {
	list := graph(map[int][]int{1: {0}}, 2)
	list[0].State = "done"
	f := jobFile{Jobs: list}
	if !jobReady(f, list[1]) {
		t.Error("a plain job after one done is not ready")
	}
	list[1].Run = chainRun(true)
	if jobReady(f, list[1]) {
		t.Error("ready after one done by a command")
	}
	list[0].State, list[0].Check = "review", &jobCheck{State: checkPassed, Head: shaA}
	if !jobReady(f, list[1]) {
		t.Error("not ready after a passed check")
	}
	// The list says the same.
	cr := newChainRoutes(t)
	cr.edit(func(j *job) { j.State, j.Check = "review", &jobCheck{State: checkPassed, Head: shaA} })
	if v := cr.agent.viewJob(cr.stored(cr.next)); v.BlockedBy != "" || !v.Ready {
		t.Errorf("view after a pass: %q %v", v.BlockedBy, v.Ready)
	}
	cr.edit(func(j *job) { j.State, j.Check = "done", nil })
	if v := cr.agent.viewJob(cr.stored(cr.next)); v.BlockedBy != blockWaitsOn || v.Ready {
		t.Errorf("view after done by a command: %q %v", v.BlockedBy, v.Ready)
	}
}

// The commit that passed is where the next job starts though the workspace of
// the job before shows another repository since: what is written of that job
// later moves its repository, not the commit's.
func TestChainKeepsCommitOfMovedWorkspace(t *testing.T) {
	cs := newChainStarts(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	sha := commitOn(t, cs.f.dir, "x", "main")
	set(t, cs.a.jobs, a, func(j *job) {
		j.State, j.Check, j.Repo = "review", &jobCheck{State: checkPassed, Head: sha, Repo: cs.f.dir}, "/elsewhere"
	})
	if j := cs.start(b); j.State != "active" || j.Dispatch.Tree.Base != sha {
		t.Fatalf("b %+v", j.Dispatch)
	}
	here, there := job{Repo: "/r"}, job{Repo: "/other"}
	let := job{State: "done", Repo: "/other", Cleared: &jobCleared{Head: shaA, Repo: "/r"}}
	if chainFrom(let, here, shaA) != shaA || chainFrom(let, there, shaA) != "" {
		t.Error("the repository of a job let through is not the commit's")
	}
}

// Once its start is under way the jobs waited on only note the order: a
// change to them ends no approval.
func TestChainAfterOfRunningJob(t *testing.T) {
	cr := newChainRoutes(t)
	other := cr.todo("other")
	run := func(state string) job {
		if _, err := cr.agent.jobs.update(cr.next, "", func(j *job) error {
			j.State, j.After, j.Run.AfterHeads = state, []string{cr.id}, []string{shaA}
			approveNow(j)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if code, out := cr.patch("socket", cr.next, map[string]any{"after": []string{other}}); code != http.StatusOK {
			t.Fatalf("%s: %d %v", state, code, out)
		}
		return cr.stored(cr.next)
	}
	if j := run("active"); !runApproved(j) || !slices.Equal(j.Run.AfterHeads, []string{shaA}) {
		t.Errorf("active: %+v", j.Run)
	}
	if j := run("todo"); runApproved(j) || j.Run.AfterHeads != nil {
		t.Errorf("to do: %+v", j.Run)
	} else if v := cr.agent.runViewOf(j); !v.Changed || v.CLIStart != "run_unapproved" {
		t.Errorf("the view does not say it changed: %+v", v)
	}
	if code, out := cr.approveAll("full", cr.entryOf(cr.next), cr.entryOf(other)); code != http.StatusOK {
		t.Fatalf("approve = %d %v", code, out)
	}
	j := cr.stored(cr.next)
	if cr.agent.runViewOf(j).Changed {
		t.Error("changed though approved again")
	}
	j.Run.Approval = nil
	if approvalEnded(j) {
		t.Error("an approval not ended reads as ended")
	}
	if approvalEnded(job{Run: chainRun(true), Events: []jobEvent{{Kind: "note", Text: "approved"}}}) || approvalEnded(job{}) {
		t.Error("never approved reads as ended")
	}
}
