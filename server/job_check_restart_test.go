package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// The server goes away at each step of a check, and the next one goes on:
// nothing stands still, runs twice for one result or is typed twice.

func TestJobCheckRunLostWithTheServer(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	// Killed during a run: the ledger says running, by a process that is
	// gone.
	ct.edit(func(j *job) {
		c := j.check()
		c.State, c.RunID, c.PID, c.ProcStart, c.TurnTS = checkRunning, newSetupRunID(), 1<<30, "gone", ct.at.Format("2006-01-02T15:04:05.000Z")
	})
	ct.serve(t)
	ct.round()
	if j := ct.want("active", "", ""); j.Check.Lost != 1 || j.Check.Rounds != 0 {
		t.Fatalf("%+v", j.Check)
	}
	ct.rounds(2)
	ct.want("review", checkPassed, "")
	if ct.ran() != 1 {
		t.Errorf("%d runs", ct.ran())
	}
}

// Another server over the same ledger that still runs keeps its check.
func TestJobCheckRunOfAnotherServer(t *testing.T) {
	ct := newCheckTest(t, nil)
	pid := os.Getppid()
	start, ok := procStartTime(pid)
	if !ok {
		t.Skip("no start time of another process here")
	}
	ct.edit(func(j *job) {
		c := j.check()
		c.State, c.RunID, c.PID, c.ProcStart = checkRunning, newSetupRunID(), pid, start
	})
	ct.rounds(3)
	if j := ct.want("active", checkRunning, ""); j.Check.Lost != 0 {
		t.Errorf("%+v", j.Check)
	}
}

func TestJobCheckNudgeAcrossARestart(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("bad.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	if j := ct.job(); j.Check.Nudge == nil || j.Check.Nudge.State != nudgePending || len(ct.sentTexts()) != 0 {
		t.Fatalf("%+v", j.Check)
	}
	// Before it was typed: typed once by the next server.
	ct.serve(t)
	ct.rounds(3)
	if j := ct.job(); j.Check.Rounds != 1 || len(ct.sentTexts()) != 1 {
		t.Fatalf("%+v, sent %q", j.Check, ct.sentTexts())
	}
	// Typed, and the server gone before it was recorded.
	text := ct.sentTexts()[0]
	ct.say("user", text)
	ct.say("assistant", "Still at it.")
	ct.edit(func(j *job) {
		j.Check.Rounds = 0
		j.Check.Nudge = &checkNudge{Kind: nudgeCheck, State: nudgePending, At: ct.at.Add(-2 * time.Second)}
	})
	ct.serve(t)
	ct.rounds(3)
	if j := ct.job(); j.Check.Rounds != 1 || j.Check.Nudge.State != nudgeSent || len(ct.sentTexts()) != 1 {
		t.Errorf("%+v %+v, sent %q", j.Check, j.Check.Nudge, ct.sentTexts())
	}
}

// A ledger with a checked job is only read by a Termote from before checks.
func TestJobCheckLedgerFormat(t *testing.T) {
	ct := newCheckTest(t, nil)
	b, err := os.ReadFile(ct.dir + "/" + jobsFile)
	if err != nil || !strings.HasPrefix(string(b), `{"v":4,`) {
		t.Errorf("%.40s %v", b, err)
	}
	s, dir := newTestJobStore(t)
	approvedJob(t, s, "a", "")
	b, _ = os.ReadFile(dir + "/" + jobsFile)
	if !strings.HasPrefix(string(b), `{"v":1,`) {
		t.Errorf("without a check: %.40s", b)
	}
}
