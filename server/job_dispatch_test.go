package main

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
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
		j.Run.Approval = &jobRunApproval{By: "password", Digest: runDigest(*j), Folder: "/src/app"}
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
	if got.Dispatch.Preamble != "" {
		t.Errorf("preamble without a system start: %q", got.Dispatch.Preamble)
	}
	// A start that handed the agent the preamble says so once bound.
	k := approvedJob(t, s, "k", "")
	s.takeLease(k.ID, runDigest(k), jobLease{At: s.now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseAgent, System: true})
	if _, err := s.bindDispatched(k.ID, ag, nil, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.job(k.ID); got.Dispatch.Preamble != preambleSystem {
		t.Errorf("system start: %+v", got.Dispatch)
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
	// Its start handed the agent the preamble: the prompt goes alone.
	jt.agent.jobs.update(j.ID, "", func(j *job) error {
		j.Agent, j.State, j.Dispatch = &ag, "active", &jobDispatch{Prompt: true, Preamble: preambleSystem}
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
	if got.Dispatch.Preamble != preambleSystem {
		t.Errorf("preamble %q", got.Dispatch.Preamble)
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

// Without the preamble at its start, the agent gets it before its prompt,
// never before a command; a prompt too long with it is not sent.
func TestSendDispatchPromptPreamble(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	ctx := context.Background()
	ag, err := jt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	send := func(prompt string) job {
		t.Helper()
		j := approvedJob(t, jt.agent.jobs, "a", "")
		jt.agent.jobs.update(j.ID, "", func(j *job) error {
			j.Prompt = prompt
			j.Run.Approval.Digest = runDigest(*j)
			j.Agent, j.State, j.Dispatch = &ag, "active", &jobDispatch{Prompt: true}
			return nil
		})
		jt.f.pasted = nil
		snap, _ := jt.agent.activity.lastSnapshot()
		jt.agent.sendDispatchPrompts(ctx, snap)
		got := jt.stored(j.ID)
		jt.agent.jobs.update(j.ID, "", func(j *job) error { j.State, j.Agent = "done", nil; return nil })
		return got
	}
	got := send("do it")
	if want := jobPreamble(got) + "\n\ndo it"; strings.Join(jt.f.pasted, "") != want || got.Dispatch.Preamble != preamblePrefix {
		t.Errorf("prefix: %q %+v", jt.f.pasted, got.Dispatch)
	}
	got = send("/review 5")
	if strings.Join(jt.f.pasted, "") != "/review 5" || got.Dispatch.Preamble != preambleSkippedSlash {
		t.Errorf("command: %q %+v", jt.f.pasted, got.Dispatch)
	}
	var told []string
	jt.agent.jobs.setOnReview(func(id string) { told = append(told, id) })
	got = send(strings.Repeat("x", agentMaxText-10))
	if len(jt.f.pasted) != 0 || got.Dispatch.Prompt || got.Dispatch.Error != errPromptTooLong.code ||
		!slices.Contains(jobEventTextsOf(got, "run"), "prompt not sent: too long with Termote's preamble in front of it") {
		t.Errorf("too long: %d %+v", len(jt.f.pasted), got.Dispatch)
	}
	// Refused for good: it no longer counts as under way, so its schedule
	// goes on, and its agent stays for the user.
	if got.State != "review" || got.Agent == nil || !slices.Equal(told, []string{got.ID}) || !slices.Contains(jobEventTextsOf(got, "state"), "review") {
		t.Errorf("too long: the job is %s, agent %v, told of %v", got.State, got.Agent, told)
	}
}

// The job left "active" after the round read it: its state is kept, only the
// refusal is recorded, and nobody is told that it waits for review.
func TestPromptTooLongKeepsAnEndedJob(t *testing.T) {
	for _, state := range []string{"active", "done", "failed", "abandoned", "review"} {
		t.Run(state, func(t *testing.T) {
			jt := newJobsTest(t)
			jt.agent.dispatch = newDispatcher(jt.dir)
			ag, err := jt.agent.jobAgentFor("w1:pa")
			if err != nil {
				t.Fatal(err)
			}
			set := func(id string, op func(*job)) job {
				t.Helper()
				j, err := jt.agent.jobs.update(id, "", func(j *job) error { op(j); return nil })
				if err != nil {
					t.Fatal(err)
				}
				return j
			}
			read := set(approvedJob(t, jt.agent.jobs, "a", "").ID, func(j *job) {
				j.Prompt = strings.Repeat("x", agentMaxText-10)
				j.Run.Approval.Digest = runDigest(*j)
				j.Agent, j.State, j.Dispatch = &ag, "active", &jobDispatch{Prompt: true}
			})
			set(read.ID, func(j *job) { j.State = state })
			var told []string
			jt.agent.jobs.setOnReview(func(id string) { told = append(told, id) })
			snap, _ := jt.agent.activity.lastSnapshot()
			jt.agent.sendDispatchPrompt(context.Background(), snap, read)

			got := jt.stored(read.ID)
			if got.Dispatch.Prompt || got.Dispatch.Error != errPromptTooLong.code ||
				!slices.Contains(jobEventTextsOf(got, "run"), "prompt not sent: too long with Termote's preamble in front of it") {
				t.Errorf("refusal not recorded: %+v", got.Dispatch)
			}
			want, moved := state, state == "active"
			if moved {
				want = "review"
			}
			if got.State != want || (len(told) == 1) != moved || slices.Contains(jobEventTextsOf(got, "state"), "review") != moved {
				t.Errorf("now %s, told of %v, events %v", got.State, told, jobEventTextsOf(got, "state"))
			}
		})
	}
}

// A prompt refused for good leaves its job with an agent that has nothing to
// do: the job waits for the user in review, and no longer holds its schedule
// up. A failed try that is not the last changes nothing, nor does a refusal
// change a job ended since.
func TestPromptRefusedForGoodGoesToReview(t *testing.T) {
	for _, tc := range []struct {
		name, code, state, want string
		tries                   int
	}{
		{"not approved", "prompt_not_approved", "active", "review", 0},
		{"last try", "input_has_draft", "active", "review", dispatchPromptMost - 1},
		{"agent left", "agent_gone", "active", "review", 0},
		{"last try, maybe submitted", promptUnsure, "active", "active", dispatchPromptMost - 1},
		{"maybe submitted, at rest since", promptUnsure, "active", "review", dispatchPromptMost},
		{"not the last try", "input_has_draft", "active", "active", dispatchPromptMost - 2},
		{"not approved, ended since", "prompt_not_approved", "done", "done", 0},
		{"agent left, ended since", "agent_gone", "failed", "failed", 0},
		{"last try, ended since", "input_has_draft", "abandoned", "abandoned", dispatchPromptMost - 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jt := newJobsTest(t)
			jt.agent.dispatch = newDispatcher(jt.dir)
			ag, err := jt.agent.jobAgentFor("w1:pa")
			if err != nil {
				t.Fatal(err)
			}
			by := scheduleSource + ":s1"
			j, err := jt.agent.jobs.update(approvedJob(t, jt.agent.jobs, "a", "").ID, "", func(j *job) error {
				j.CreatedBy, j.Agent, j.State = by, &ag, tc.state
				j.Dispatch = &jobDispatch{Prompt: true, PromptTries: tc.tries}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			var told []string
			jt.agent.jobs.setOnReview(func(id string) { told = append(told, id) })
			jt.agent.promptDone(j.ID, false, tc.code, "")

			got := jt.stored(j.ID)
			moved := tc.want == "review"
			if got.State != tc.want || (len(told) == 1) != moved || slices.Contains(jobEventTextsOf(got, "state"), "review") != moved {
				t.Errorf("now %s, told of %v, events %v", got.State, told, jobEventTextsOf(got, "state"))
			}
			if got.Dispatch.Error != tc.code || got.Dispatch.Prompt != (tc.want == "active") || got.Agent == nil {
				t.Errorf("refusal not recorded, or its agent lost: %+v", got.Dispatch)
			}
			if busy := scheduleBusy([]job{got}, schedule{ID: "s1"}); busy != (tc.want == "active") {
				t.Errorf("its schedule busy: %v", busy)
			}
		})
	}
}

// The last try's submit was not seen: while its agent works the job stays
// under way, and once it is at rest nothing is typed again.
func TestPromptMaybeSubmittedWaitsForRest(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	ag, err := jt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	j := approvedJob(t, jt.agent.jobs, "a", "")
	jt.agent.jobs.update(j.ID, "", func(j *job) error {
		j.Agent, j.State = &ag, "active"
		j.Dispatch = &jobDispatch{Prompt: true, PromptTries: dispatchPromptMost, Error: promptUnsure}
		return nil
	})
	for _, tc := range []struct{ status, state string }{{"working", "active"}, {"idle", "review"}} {
		setPaneStatus(jt.f, tc.status)
		jt.snapshot()
		snap, _ := jt.agent.activity.lastSnapshot()
		jt.agent.sendDispatchPrompts(context.Background(), snap)
		if got := jt.stored(j.ID); got.State != tc.state || got.Dispatch.Prompt != (tc.state == "active") || len(jt.f.pasted) != 0 {
			t.Errorf("agent %s: %s, typed %q, %+v", tc.status, got.State, jt.f.pasted, got.Dispatch)
		}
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

// A lease bound after its process is gone binds only the agent it
// launched: another in its pane (the user's, a pane id come back) is left
// as it is, never the job's.
func TestSettleLeasesVouch(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	ctx := context.Background()
	ag, err := jt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	// The pane shows the lease's folder: only the agent's identity tells.
	jt.f.mu.Lock()
	jt.f.snap.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "claude", Cwd: "/src/app"}
	jt.f.mu.Unlock()
	jt.snapshot()
	foreign := jobLease{At: time.Now(), PID: 1 << 30, ProcStart: "gone", Step: leaseDialog, Pane: "w1:pa", Dir: "/src/app"}
	settle := func() {
		snap, _ := jt.agent.activity.lastSnapshot()
		list, _ := jt.agent.jobs.jobs()
		jt.agent.settleLeases(ctx, snap, list)
	}
	for _, c := range []struct {
		name     string
		pid      int
		start    string
		bound    bool
		leftOpen bool
	}{
		{"none recorded", 0, "", false, true},
		{"another agent", ag.PID + 1, ag.Start, false, true},
		{"its own agent", ag.PID, ag.Start, true, false},
	} {
		j := approvedJob(t, jt.agent.jobs, c.name, "")
		l := foreign
		l.AgentPID, l.AgentStart = c.pid, c.start
		leaseJob(t, jt.agent.jobs, j.ID, l)
		settle()
		got := jt.stored(j.ID)
		if got.leasing() || (got.Agent != nil) != c.bound {
			t.Errorf("%s: %+v %+v", c.name, got.Agent, got.Dispatch)
		}
		if !c.bound && (got.Dispatch.Error != "abandoned" || got.Dispatch.Fails != 1) {
			t.Errorf("%s: %+v", c.name, got.Dispatch)
		}
	}
	jt.f.mu.Lock()
	defer jt.f.mu.Unlock()
	for _, c := range jt.f.calls {
		if strings.HasPrefix(c, "close ") {
			t.Errorf("closed a tab: %v", jt.f.calls)
		}
	}
}

// A lease vouches for the agent it recorded, or for any in its pane while
// it is this process's own (it typed the start there).
func TestLeaseVouches(t *testing.T) {
	self := askSelfClaim()
	ag := jobAgent{PID: 7, Start: "s"}
	for _, c := range []struct {
		l    jobLease
		want bool
	}{
		{jobLease{PID: self.PID, ProcStart: self.ProcStart}, true},
		{jobLease{PID: 1 << 30}, false},
		{jobLease{PID: 1 << 30, AgentPID: 7, AgentStart: "s"}, true},
		{jobLease{PID: self.PID, ProcStart: self.ProcStart, AgentPID: 7, AgentStart: "t"}, false},
	} {
		if got := c.l.vouches(ag, self); got != c.want {
			t.Errorf("%+v = %v", c.l, got)
		}
	}
}

// Automation turned off takes no lease after; a start the route made keeps
// the dispatcher off its job a while.
func TestDispatcherHoldAndOff(t *testing.T) {
	d := newDispatcher(t.TempDir())
	if err := d.whileOn(func() error { t.Error("a lease taken while off"); return nil }); !errors.Is(err, errNoChange) {
		t.Errorf("off = %v", err)
	}
	on := dispatchSettings{Enabled: true, MaxWorking: 1, CPUPercent: 70, MemPercent: 80, PlanPercent: 90}
	off := d.cfg.get()
	if err := d.setSettings(on, &off); err != nil {
		t.Fatal(err)
	}
	ran := false
	if err := d.whileOn(func() error { ran = true; return nil }); err != nil || !ran {
		t.Errorf("on = %v %v", err, ran)
	}
	d.hold("j", time.Minute)
	if d.take("j") || !d.busy("j") {
		t.Error("a held job taken")
	}
	d.hold("j", -time.Second)
	if !d.take("j") {
		t.Error("a hold that ended still holds")
	}
	var none *dispatcher
	none.hold("j", time.Minute)
}

// A run without a worktree resumes in the folder it was approved for: a
// template's in its repository's checkout.
func TestResumeRoot(t *testing.T) {
	if got := resumeRoot(job{Repo: "/src/app", Run: &jobRun{Approval: &jobRunApproval{Folder: "/src/app-wt"}}}); got != "/src/app-wt" {
		t.Errorf("no worktree = %q", got)
	}
	if got := resumeRoot(job{Repo: "/src/app", Run: &jobRun{Approval: &jobRunApproval{}}}); got != "" {
		t.Errorf("no folder approved = %q", got)
	}
	if got := resumeRoot(job{Repo: "/src/app", Run: &jobRun{ApprovedFrom: &jobRunSource{}}}); got != "/src/app" {
		t.Errorf("a template's = %q", got)
	}
	if got := resumeRoot(job{Repo: "/src/app", Worktree: &jobTree{Dir: "/src/app-wt"}}); got != "/src/app-wt" {
		t.Errorf("worktree = %q", got)
	}
	if got := resumeRoot(job{}); got != "" {
		t.Errorf("none = %q", got)
	}
}

// A worktree the start made that cannot be removed (its workspace not
// known) is left for the user, and the job stops, with a push.
func TestDispatchWorktreeLeft(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	jt.agent.wm = &fakeWorktreeMux{}
	var told []string
	jt.agent.dispatchFailed = func(id string) { told = append(told, id) }
	self := askSelfClaim()
	j := approvedJob(t, jt.agent.jobs, "a", "")
	leaseJob(t, jt.agent.jobs, j.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseWorktree,
		Tree: "/src/app-wt", TreeGroup: "gone", TreeMade: true})
	jt.agent.failDispatch(context.Background(), j.ID, "worktree")
	got := jt.stored(j.ID)
	if got.leasing() || !got.Dispatch.Failed || got.Dispatch.Error != worktreeLeft || got.Dispatch.Fails != 0 || len(told) != 1 {
		t.Errorf("%+v told %v", got.Dispatch, told)
	}
}

// A start undone with its worktree removed left nothing: an approval it used
// is good again.
func TestUndoLeaseRemovesWorktree(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	jt.agent.wm, jt.agent.worktreeSlot = &fakeWorktreeMux{}, newWorktreeSlot()
	g := &jt.f.snap.Groups[0]
	for i := range g.Tabs {
		for k := range g.Tabs[i].Panes {
			g.Tabs[i].Panes[k].Process = &ProcessInfo{Name: "zsh", Cwd: "/src/app-wt"}
		}
	}
	if got := jt.agent.undoLease(t.Context(), jobLease{Tree: "/src/app-wt", TreeGroup: g.ID, TreeMade: true}); got != undoDone {
		t.Errorf("undo = %d (%q)", got, groupCwd(*g))
	}
}

// A prompt typed whose record failed is recorded at the next round, never
// typed twice; one whose agent left before it is dropped.
func TestDispatchPromptOnce(t *testing.T) {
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
	jt.agent.dispatch.sent[j.ID] = ag.Key
	snap, _ := jt.agent.activity.lastSnapshot()
	jt.agent.sendDispatchPrompts(ctx, snap)
	got := jt.stored(j.ID)
	if got.Dispatch.Prompt || len(jt.f.pasted) != 0 || jt.agent.dispatch.sent[j.ID] != "" {
		t.Errorf("typed again %q %+v", jt.f.pasted, got.Dispatch)
	}
	// Its agent gone: nothing typed, the prompt dropped.
	jt.agent.jobs.update(j.ID, "", func(j *job) error { j.Dispatch.Prompt = true; return nil })
	jt.f.snap = Snapshot{Backend: jt.f.snap.Backend}
	jt.snapshot()
	snap, _ = jt.agent.activity.lastSnapshot()
	jt.agent.sendDispatchPrompts(ctx, snap)
	got = jt.stored(j.ID)
	if got.Dispatch.Prompt || got.Dispatch.Error != "agent_gone" || len(jt.f.pasted) != 0 ||
		!slices.Contains(jobEventTextsOf(got, "run"), "prompt not sent: its agent left before it") {
		t.Errorf("gone: %q %+v", jt.f.pasted, got.Dispatch)
	}
}

// openFailWM makes the worktree and fails to open its workspace, as git's
// checkout succeeding and the backend's group failing does.
type openFailWM struct {
	fakeWorktreeMux
	opened int
}

func (m *openFailWM) CreateWorktree(context.Context, string, string, string, string) (string, error) {
	return "", errWorktreeOpenFailed
}
func (m *openFailWM) OpenWorktree(context.Context, string, string) (string, bool, error) {
	m.opened++
	return "", false, errWorktreeOpenFailed
}

// A checkout made whose workspace did not open is the start's: tried open
// once more, then recorded in the lease, so a failure finds (and leaves) it.
func TestDispatchWorktreeOpenFailed(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	jt.f.caps = &Caps{Worktrees: true}
	main, tree := t.TempDir(), t.TempDir()
	wm := &openFailWM{fakeWorktreeMux: fakeWorktreeMux{list: WorktreeList{Worktrees: []Worktree{
		{Path: main, Branch: "main"},
		{Path: tree, Branch: "fix", Linked: true},
	}}}}
	jt.agent.wm = wm
	jt.agent.worktreeSlot = newWorktreeSlot()
	self := askSelfClaim()
	j := approvedJob(t, jt.agent.jobs, "a", "")
	j.Repo, j.Run.Worktree = main, &jobRunTree{Branch: "fix"}
	leaseJob(t, jt.agent.jobs, j.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken})
	if _, _, err := jt.agent.dispatchWorktree(context.Background(), j, Group{ID: "w1"}, "", self); !errors.Is(err, errWorktreeOpenFailed) {
		t.Fatalf("err %v", err)
	}
	l := jt.stored(j.ID).Dispatch.Lease
	if wm.opened != 1 || l == nil || !l.TreeMade || l.Tree != tree || l.Step != leaseWorktree {
		t.Errorf("opened %d lease %+v", wm.opened, l)
	}
}

// A worktree is never made in another repository than the job's; one of the
// repository's linked checkouts is the job's repository too (a bare one).
func TestDispatchWorktreeOtherRepo(t *testing.T) {
	main, tree, other := t.TempDir(), t.TempDir(), t.TempDir()
	for _, c := range []struct {
		name, repo string
		want       error
		opened     int
	}{
		{"main checkout", main, errWorktreeOpenFailed, 1},
		{"linked checkout", tree, errWorktreeOpenFailed, 1},
		{"another repository", other, errWorktreeChanged, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			jt := newJobsTest(t)
			jt.agent.dispatch = newDispatcher(jt.dir)
			jt.f.caps = &Caps{Worktrees: true}
			wm := &openFailWM{fakeWorktreeMux: fakeWorktreeMux{list: WorktreeList{Worktrees: []Worktree{
				{Path: main, Branch: "main"},
				{Path: tree, Branch: "fix", Linked: true},
			}}}}
			jt.agent.wm, jt.agent.worktreeSlot = wm, newWorktreeSlot()
			self := askSelfClaim()
			j := approvedJob(t, jt.agent.jobs, "a", "")
			j.Repo, j.Run.Worktree = c.repo, &jobRunTree{Branch: "fix"}
			leaseJob(t, jt.agent.jobs, j.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken})
			if _, _, err := jt.agent.dispatchWorktree(t.Context(), j, Group{ID: "w1"}, "", self); !errors.Is(err, c.want) {
				t.Fatalf("err %v, want %v", err, c.want)
			} else if code := startCode(err, "worktree"); (code == "no_workspace") != (c.opened == 0) {
				t.Errorf("kept as %q", code)
			}
			if l := jt.stored(j.ID).Dispatch.Lease; wm.opened != c.opened || l.TreeMade != (c.opened == 1) {
				t.Errorf("opened %d, lease %+v", wm.opened, l)
			}
			// The slot is free again.
			release, ok := jt.agent.worktreeSlot.take(t.Context())
			if !ok {
				t.Fatal("the worktree slot stayed taken")
			}
			release()
		})
	}
}

// A trigger job's checkout left because its workspace did not open still
// loses its upstream: the user may push from it later.
func TestDispatchWorktreeOpenFailedUntracks(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	jt.f.caps = &Caps{Worktrees: true}
	ct := newCITest(t, "main", "origin", "https://github.com/o/r.git")
	rr := newTestRoots()
	jt.agent.files = &filesAPI{git: rr.git, roots: rr}
	branch := "review-pr1-r1-abcdef"
	for _, kv := range [][2]string{{"remote", "origin"}, {"merge", "refs/heads/main"}} {
		if err := exec.Command("git", "-C", ct.repo, "config", "branch."+branch+"."+kv[0], kv[1]).Run(); err != nil {
			t.Fatal(err)
		}
	}
	jt.agent.wm = &openFailWM{fakeWorktreeMux: fakeWorktreeMux{list: WorktreeList{Worktrees: []Worktree{
		{Path: ct.repo, Branch: "main"},
		{Path: t.TempDir(), Branch: branch, Linked: true},
	}}}}
	jt.agent.worktreeSlot = newWorktreeSlot()
	self := askSelfClaim()
	j := approvedJob(t, jt.agent.jobs, "a", "")
	j.CreatedBy, j.Repo = prTriggerSource+":t1", ct.repo
	j.Run.Worktree = &jobRunTree{Branch: branch}
	leaseJob(t, jt.agent.jobs, j.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken})
	if _, _, err := jt.agent.dispatchWorktree(context.Background(), j, Group{ID: "w1"}, "origin/main", self); !errors.Is(err, errWorktreeOpenFailed) {
		t.Fatalf("err %v", err)
	}
	for _, key := range []string{"remote", "merge"} {
		if out, err := exec.Command("git", "-C", ct.repo, "config", "--get", "branch."+branch+"."+key).Output(); err == nil {
			t.Errorf("%s still %q", key, out)
		}
	}
}
