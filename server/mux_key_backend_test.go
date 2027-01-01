package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A job and a question of an agent in the backend Termote left: the agent is
// not taken for gone, so the job is not resumed or judged and its answer
// waits, until Termote is back there.
func TestAgentInTheBackendLeft(t *testing.T) {
	jt := newAsksTest(t)
	jt.f.name = "herdr"
	ag, _ := jt.agent.jobAgentFor("w1:pa")
	ag.Session = "11111111-1111-4111-8111-111111111111"
	j := approvedJob(t, jt.agent.jobs, "a", "")
	jt.agent.jobs.update(j.ID, "", func(j *job) error {
		j.Agent, j.State, j.Worktree = &ag, "active", &jobTree{Branch: "b", Dir: "/src/app-wt"}
		j.Dispatch = &jobDispatch{AgentKey: ag.Key}
		return nil
	})
	jt.addAsk(map[string]any{"text": "go on?", "job": j.ID})
	full := jt.f.snap
	resumes := func() bool {
		jt.snapshot()
		f, _ := jt.agent.jobs.file()
		snap, _ := jt.agent.activity.lastSnapshot()
		return jt.agent.needsResume(f, snap, jt.stored(j.ID))
	}
	move := func(name string, snap Snapshot) { jt.f.name, jt.f.snap = name, snap }

	// hc gives its terminals ids of its own: nothing there is w1:pa.
	hc := agentPanes(1)
	hc.Groups[0].Tabs[0].Panes[0].ID = "t7"
	move("hc", hc)
	jt.snapshot()
	jt.answer("Q1", map[string]any{"text": "yes"})
	if resumes() {
		t.Error("resumed while its agent runs in Herdr")
	}
	snap, _ := jt.agent.activity.lastSnapshot()
	if l := jt.agent.jobLiveIn(snap, jt.stored(j.ID)); l.Status != "unknown" || l.runs() {
		t.Errorf("live %+v", l)
	}
	f, _ := jt.agent.jobs.file()
	if err := jt.agent.askerReady(context.Background(), f.Asks[0], nil); !errors.Is(err, errAskerBusy) {
		t.Errorf("its answer: %v", err)
	}
	if f.Asks[0].Delivery != deliveryPending {
		t.Errorf("delivery %q", f.Asks[0].Delivery)
	}
	// Back, and the agent ended meanwhile: resumed as ever.
	move("herdr", Snapshot{Backend: full.Backend})
	if !resumes() {
		t.Error("not resumed once back")
	}
}

// A start under way when the backend changed is neither undone nor tried
// again.
func TestLeaseInTheBackendLeft(t *testing.T) {
	jt := newJobsTest(t)
	jt.f.name = "hc"
	jt.agent.dispatch = newDispatcher(jt.dir)
	j := approvedJob(t, jt.agent.jobs, "a", "")
	leaseJob(t, jt.agent.jobs, j.ID, jobLease{At: time.Now(), PID: 1 << 30, ProcStart: "gone", Step: leaseAgent, Tab: "$1:2", Pane: "%4", Dir: "/src/app"})
	n := len(jt.f.calls)
	snap, _ := jt.agent.activity.lastSnapshot()
	list, _ := jt.agent.jobs.jobs()
	jt.agent.settleLeases(context.Background(), snap, list)
	if d := jt.stored(j.ID).Dispatch; d.Lease != nil || !d.Failed || d.Error != tabLeft {
		t.Errorf("%+v", d)
	}
	for _, c := range jt.f.calls[n:] {
		if c != "snapshot" {
			t.Errorf("did %q", c)
		}
	}
}

func TestJobCheckInTheBackendLeft(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.f.name = "zellij"
	before := ct.job()
	ct.rounds(checkGoneRounds + 2)
	if j := ct.job(); j.State != "active" || j.Check != nil && j.Check.State != "" && (before.Check == nil || j.Check.State != before.Check.State) {
		t.Errorf("judged: %s %+v", j.State, j.Check)
	}
	if ct.ran() != 0 {
		t.Error("ran its commands")
	}
}
