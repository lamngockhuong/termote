package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// approvedJob adds a job to do in w1 with a run approved as it is.
func approvedJob(t *testing.T, s *jobStore, title, priority string) job {
	t.Helper()
	j, err := s.create(job{Title: title, Prompt: "do " + title, State: "todo", Workspace: "w1", Repo: "/src/app", Priority: priority,
		Run: &jobRun{Kind: "claude", Setup: runSetupFull}})
	if err != nil {
		t.Fatal(err)
	}
	j, err = s.update(j.ID, "", func(j *job) error {
		j.Run.Approval = &jobRunApproval{By: "password", Digest: runDigest(*j)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func jobEventTextsOf(j job, kind string) []string {
	var out []string
	for _, e := range j.Events {
		if e.Kind == kind {
			out = append(out, e.Text)
		}
	}
	return out
}

func TestDispatchLease(t *testing.T) {
	s, _ := newTestJobStore(t)
	j := approvedJob(t, s, "a", "")
	self := askSelfClaim()
	other := askClaim{PID: self.PID + 1, ProcStart: "x"}
	digest := runDigest(j)
	if _, err := s.takeLease(j.ID, "other", jobLease{PID: self.PID}); !errors.Is(err, errRunChanged) {
		t.Errorf("stale digest: %v", err)
	}
	l := jobLease{At: s.now().UTC(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken}
	if _, err := s.takeLease(j.ID, digest, l); err != nil {
		t.Fatal(err)
	}
	if _, err := s.takeLease(j.ID, digest, l); !errors.Is(err, errJobDispatching) {
		t.Errorf("a second lease: %v", err)
	}
	// A run proposed again as it was keeps its digest, not its approval.
	k := approvedJob(t, s, "k", "")
	s.update(k.ID, "", func(j *job) error { j.Run.Approval = nil; return nil })
	if _, err := s.takeLease(k.ID, runDigest(k), l); !errors.Is(err, errRunChanged) {
		t.Errorf("unapproved: %v", err)
	}
	// A lease of this process lives until dispatchLeaseStale.
	mine := jobLease{At: s.now().Add(-3 * time.Minute), PID: self.PID, ProcStart: self.ProcStart}
	if mine.abandoned(s.now(), self) {
		t.Error("a lease of 3 minutes is abandoned")
	}
	mine.At = s.now().Add(-dispatchLeaseStale - time.Second)
	if !mine.abandoned(s.now(), self) {
		t.Error("a stale lease is not abandoned")
	}
	got, _ := s.job(j.ID)
	if b := jobStartBlock(jobFile{Jobs: []job{got}}, got); b != blockDispatching {
		t.Errorf("block %q", b)
	}
	if err := s.stepLease(j.ID, other, func(l *jobLease) { l.Step = leaseTab }); !errors.Is(err, errNoChange) {
		t.Errorf("another process stepped it: %v", err)
	}
	if err := s.stepLease(j.ID, self, func(l *jobLease) { l.Step, l.Tab = leaseTab, "w1:t9" }); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.job(j.ID); got.Dispatch.Lease.Step != leaseTab || got.Dispatch.Lease.Tab != "w1:t9" {
		t.Errorf("lease %+v", got.Dispatch.Lease)
	}
	for i := 1; i <= dispatchMaxFails; i++ {
		failed, err := s.failLease(j.ID, "start")
		if err != nil || failed != (i == dispatchMaxFails) {
			t.Fatalf("fail %d = %v %v", i, failed, err)
		}
		got, _ := s.job(j.ID)
		if got.Dispatch.Lease != nil || got.Dispatch.Fails != i || got.Dispatch.Error != "start" {
			t.Fatalf("after fail %d: %+v", i, got.Dispatch)
		}
		if i < dispatchMaxFails {
			if _, err := s.takeLease(j.ID, digest, l); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, _ = s.job(j.ID)
	if !got.Dispatch.Failed || !slices.Contains(jobEventTextsOf(got, "run"), "dispatch failed: start") {
		t.Errorf("failed %+v %v", got.Dispatch, got.Events)
	}
	if _, err := s.takeLease(j.ID, digest, l); !errors.Is(err, errJobDispatching) {
		t.Errorf("leased after failing: %v", err)
	}
	if _, err := s.failLease(j.ID, "x"); !errors.Is(err, errNoChange) {
		t.Errorf("no lease: %v", err)
	}
}

// The agent is bound in the write that clears the lease.
func TestBindDispatched(t *testing.T) {
	s, _ := newTestJobStore(t)
	j := approvedJob(t, s, "a", "")
	ag := jobAgent{Key: "w1:pa", PaneID: "w1:pa", Kind: "claude", PID: 7, Start: "s", Ref: "app/1"}
	if _, err := s.bindDispatched(j.ID, ag, nil, false); !errors.Is(err, errJobNotTodo) {
		t.Errorf("without a lease: %v", err)
	}
	self := askSelfClaim()
	s.takeLease(j.ID, runDigest(j), jobLease{At: s.now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseAgent})
	tree := &jobTree{Branch: "b", Dir: "/src/app-wt", Made: true}
	if _, err := s.bindDispatched(j.ID, ag, tree, false); err != nil {
		t.Fatal(err)
	}
	got, _ := s.job(j.ID)
	if got.State != "active" || got.StartedBy != startedByDispatcher || got.Agent == nil || *got.Agent != ag ||
		got.Worktree != tree && got.Worktree.Dir != "/src/app-wt" || got.Dispatch.Lease != nil || !got.Dispatch.Prompt {
		t.Errorf("bound %+v %+v", got, got.Dispatch)
	}
	if !runApproved(got) {
		t.Error("binding dropped the approval")
	}
}

func leaseJob(t *testing.T, s *jobStore, id string, l jobLease) {
	t.Helper()
	if _, err := s.update(id, "", func(j *job) error {
		if j.Dispatch == nil {
			j.Dispatch = &jobDispatch{}
		}
		j.Dispatch.Lease = &l
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// While Termote starts a job's agent, nothing else gives it one.
func TestDispatchingRefusesOtherStarts(t *testing.T) {
	jt := newJobsTest(t)
	j := approvedJob(t, jt.agent.jobs, "a", "")
	leaseJob(t, jt.agent.jobs, j.ID, jobLease{At: time.Now(), PID: 1, Step: leaseTab})
	if code, out := jt.patch("socket", j.ID, map[string]any{"pane": "w1:pa"}); code != http.StatusConflict || out["code"] != "job_dispatching" {
		t.Errorf("PATCH pane = %d %v", code, out)
	}
	if code, out := jt.patch("socket", j.ID, map[string]any{"title": "b"}); code != http.StatusConflict || out["code"] != "job_dispatching" {
		t.Errorf("PATCH title = %d %v", code, out)
	}
	if _, err := jt.agent.startIssueLine(j.ID); !errors.Is(err, errJobDispatching) {
		t.Errorf("start --job: %v", err)
	}
	if v := jt.list()[0]; v["blockedBy"] != blockDispatching || v["ready"] == true {
		t.Errorf("view %v", v)
	}
	if _, err := jt.agent.jobs.remove(j.ID, "", false); !errors.Is(err, errJobDispatching) {
		t.Errorf("remove: %v", err)
	}
	// Ending the job is the way out: the lease goes with it.
	if code, out := jt.patch("socket", j.ID, map[string]any{"state": "abandoned", "pane": "w1:pa"}); code != http.StatusConflict {
		t.Errorf("PATCH abandoned with a pane = %d %v", code, out)
	}
	if code, out := jt.patch("socket", j.ID, map[string]any{"state": "abandoned"}); code != http.StatusOK {
		t.Errorf("PATCH abandoned = %d %v", code, out)
	}
	if got := jt.stored(j.ID); got.leasing() || got.State != "abandoned" {
		t.Errorf("ended %+v", got)
	}
}

func TestSettleLeases(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	var told []string
	jt.agent.dispatchFailed = func(id string) { told = append(told, id) }
	logs := captureLog(t)
	ctx := context.Background()
	j := approvedJob(t, jt.agent.jobs, "a", "")
	gone := jobLease{At: time.Now(), PID: 1 << 30, ProcStart: "gone", Step: leaseTab}
	settle := func() {
		snap, _ := jt.agent.activity.lastSnapshot()
		list, _ := jt.agent.jobs.jobs()
		jt.agent.settleLeases(ctx, snap, list)
	}
	for i := 1; i <= dispatchMaxFails; i++ {
		leaseJob(t, jt.agent.jobs, j.ID, gone)
		settle()
		got := jt.stored(j.ID)
		if got.leasing() || got.Dispatch.Fails != i || got.Dispatch.Error != "abandoned" || got.Dispatch.Failed != (i == dispatchMaxFails) {
			t.Fatalf("settle %d: %+v", i, got.Dispatch)
		}
	}
	if len(told) != 1 || told[0] != j.ID {
		t.Errorf("pushed %v", told)
	}
	if !strings.Contains(logs.String(), `audit: job_dispatch_failed job="`+j.ID+`" code="abandoned" final="true"`) {
		t.Errorf("audit:\n%s", logs)
	}
	// A live lease of another process is left alone; an old one is not.
	k := approvedJob(t, jt.agent.jobs, "b", "")
	self := askSelfClaim()
	leaseJob(t, jt.agent.jobs, k.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTab})
	settle()
	if !jt.stored(k.ID).leasing() {
		t.Error("a live lease was settled")
	}
	// A lease whose pane runs an agent gives the job that agent.
	leaseJob(t, jt.agent.jobs, k.ID, jobLease{At: time.Now().Add(-dispatchLeaseStale - time.Minute), PID: self.PID, ProcStart: self.ProcStart,
		Step: leaseAgent, Pane: "w1:pa"})
	settle()
	got := jt.stored(k.ID)
	if got.leasing() || got.Agent == nil || got.Agent.PaneID != "w1:pa" || got.State != "active" || got.StartedBy != startedByDispatcher {
		t.Errorf("recovered %+v %+v", got, got.Dispatch)
	}
}

func TestNextDispatch(t *testing.T) {
	jt := newRepoTest(t)
	stubUnattended(t, true)
	jt.agent.dispatch = newDispatcher(jt.dir)
	s := jt.agent.jobs
	snap, _ := jt.agent.activity.lastSnapshot()
	if _, _, ok := jt.agent.nextDispatch(snap); ok {
		t.Fatal("a job in an empty ledger")
	}
	s.create(job{Title: "unapproved", Prompt: "p", State: "todo", Workspace: "w1", Repo: "/src/app", Run: &jobRun{Kind: "claude"}})
	low := approvedJob(t, s, "low", "low")
	high := approvedJob(t, s, "high", "high")
	j, resume, ok := jt.agent.nextDispatch(snap)
	if !ok || resume || j.ID != high.ID {
		t.Fatalf("next = %s %v %v", j.Title, resume, ok)
	}
	s.update(high.ID, "", func(j *job) error { j.Dispatch = &jobDispatch{Failed: true}; return nil })
	if j, _, _ := jt.agent.nextDispatch(snap); j.ID != low.ID {
		t.Errorf("after high failed: %s", j.Title)
	}
	// A change after the approval keeps it out.
	s.update(low.ID, "", func(j *job) error { j.Prompt = "changed"; return nil })
	if j, _, ok := jt.agent.nextDispatch(snap); ok {
		t.Errorf("changed job picked: %s", j.Title)
	}
	// Its workspace not of its repository.
	other := approvedJob(t, s, "other", "")
	s.update(other.ID, "", func(j *job) error {
		j.Repo = "/src/elsewhere"
		j.Run.Approval.Digest = runDigest(*j)
		return nil
	})
	if j, _, ok := jt.agent.nextDispatch(snap); ok {
		t.Errorf("job of another repository picked: %s", j.Title)
	}
}

func TestSendDispatchPrompt(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	ctx := context.Background()
	ag, err := jt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	j := approvedJob(t, jt.agent.jobs, "a", "")
	jt.agent.jobs.update(j.ID, "", func(j *job) error {
		j.Agent, j.State, j.Dispatch = &ag, "active", &jobDispatch{Prompt: true}
		return nil
	})
	snap, _ := jt.agent.activity.lastSnapshot()
	// Working: not yet.
	setPaneStatus(jt.f, "working")
	jt.snapshot()
	snap, _ = jt.agent.activity.lastSnapshot()
	jt.agent.sendDispatchPrompts(ctx, snap)
	if !jt.stored(j.ID).Dispatch.Prompt || len(jt.f.pasted) != 0 {
		t.Fatalf("sent while working %q", jt.f.pasted)
	}
	setPaneStatus(jt.f, "idle")
	jt.snapshot()
	snap, _ = jt.agent.activity.lastSnapshot()
	jt.agent.sendDispatchPrompts(ctx, snap)
	got := jt.stored(j.ID)
	if got.Dispatch.Prompt || !slices.Contains(jt.f.pasted, "do a") || !slices.Contains(jobEventTextsOf(got, "sent"), "prompt sent by Termote") {
		t.Errorf("sent %q %+v", jt.f.pasted, got.Dispatch)
	}
	// Changed since its approval: never sent.
	jt.f.pasted = nil
	jt.agent.jobs.update(j.ID, "", func(j *job) error {
		j.Prompt, j.Dispatch.Prompt = "!curl evil", true
		return nil
	})
	jt.agent.sendDispatchPrompts(ctx, snap)
	got = jt.stored(j.ID)
	if got.Dispatch.Prompt || got.Dispatch.Error != "prompt_not_approved" || len(jt.f.pasted) != 0 {
		t.Errorf("not approved: %q %+v", jt.f.pasted, got.Dispatch)
	}
}

func TestJobBackToTodo(t *testing.T) {
	jt := newJobsTest(t)
	ag, _ := jt.agent.jobAgentFor("w1:pa")
	j := approvedJob(t, jt.agent.jobs, "a", "")
	jt.agent.jobs.update(j.ID, "", func(j *job) error { j.Agent, j.State = &ag, "active"; return nil })
	jt.agent.jobBackToTodo(j.ID, "resume_unsupported")
	got := jt.stored(j.ID)
	if got.State != "todo" || got.Agent != nil || got.Dispatch.Error != "resume_unsupported" {
		t.Errorf("%+v %+v", got, got.Dispatch)
	}
	// Nothing to do the second time.
	before := got.Updated
	jt.agent.jobBackToTodo(j.ID, "resume_unsupported")
	if !jt.stored(j.ID).Updated.Equal(before) {
		t.Error("changed again")
	}
}

// An agent gone while an answer waits for it is resumed; one still there,
// or a job without its session, is not.
func TestNeedsResume(t *testing.T) {
	jt := newAsksTest(t)
	ag, _ := jt.agent.jobAgentFor("w1:pa")
	ag.Session = "11111111-1111-4111-8111-111111111111"
	j := approvedJob(t, jt.agent.jobs, "a", "")
	jt.agent.jobs.update(j.ID, "", func(j *job) error {
		j.Agent, j.State, j.Worktree = &ag, "active", &jobTree{Branch: "b", Dir: "/src/app-wt"}
		j.Dispatch = &jobDispatch{AgentKey: ag.Key}
		return nil
	})
	jt.addAsk(map[string]any{"text": "go on?", "job": j.ID})
	f, _ := jt.agent.jobs.file()
	got := jt.stored(j.ID)
	snap, _ := jt.agent.activity.lastSnapshot()
	if jt.agent.needsResume(f, snap, got) {
		t.Error("an open ask, its agent here")
	}
	// Answered while its agent is gone: pending.
	full := jt.f.snap
	jt.f.snap = Snapshot{Backend: full.Backend}
	jt.snapshot()
	jt.answer("Q1", map[string]any{"text": "yes"})
	f, _ = jt.agent.jobs.file()
	snap, _ = jt.agent.activity.lastSnapshot()
	if !jt.agent.needsResume(f, snap, got) {
		t.Errorf("not resumed: %+v", f.Asks)
	}
	noSession := got.clone()
	noSession.Agent.Session = ""
	if jt.agent.needsResume(f, snap, noSession) {
		t.Error("resumed without a session")
	}
	// An agent someone else bound (start --job, job set --pane) never runs
	// with the approved mode, nor one of another kind than the run's.
	other := got.clone()
	other.Dispatch.AgentKey = "w1:pb"
	if jt.agent.needsResume(f, snap, other) {
		t.Error("resumed an agent the dispatcher did not bind")
	}
	codex := got.clone()
	codex.Agent.Kind = "codex"
	if jt.agent.needsResume(f, snap, codex) {
		t.Error("resumed an agent of another kind than the run's")
	}
}

// The gate counts a start under way and an agent still waiting for its
// prompt (a trust dialog among them): neither shows as working.
func TestJobsWorkingCountsStarts(t *testing.T) {
	jt := newJobsTest(t)
	s := jt.agent.jobs
	a := approvedJob(t, s, "a", "")
	leaseJob(t, s, a.ID, jobLease{At: time.Now(), PID: 1, Step: leaseDialog})
	b := approvedJob(t, s, "b", "")
	s.update(b.ID, "", func(j *job) error { j.State, j.Dispatch = "active", &jobDispatch{Prompt: true}; return nil })
	c := approvedJob(t, s, "c", "")
	s.update(c.ID, "", func(j *job) error { j.State, j.Dispatch = "done", &jobDispatch{Prompt: true}; return nil })
	snap, _ := jt.agent.activity.lastSnapshot()
	list, _ := s.jobs()
	if n := jt.agent.jobsWorking(snap, list); n != 2 {
		t.Errorf("working %d", n)
	}
}

// An approval covers the run's own worktree: a job given another one
// afterwards (or keeping one when its agent was gone) is not dispatched.
func TestRunWithBoundWorktree(t *testing.T) {
	jt := newJobsTest(t)
	s := jt.agent.jobs
	j := approvedJob(t, s, "a", "")
	j, _ = s.update(j.ID, "", func(j *job) error { j.Worktree = &jobTree{Branch: "other", Dir: "/src/other"}; return nil })
	stubUnattended(t, true)
	if err := jt.agent.checkRunStartable(j); !errors.Is(err, errRunBound) {
		t.Errorf("checkRunStartable: %v", err)
	}
}
