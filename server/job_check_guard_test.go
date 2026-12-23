package main

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func checkWith(unix, windows string) func(*checkTest) worktreeSetupConfig {
	return func(*checkTest) worktreeSetupConfig {
		return worktreeSetupConfig{Check: []string{shellLines(unix, windows)}}
	}
}

// Commands that rewrite a tracked file pass on what the commit does not
// have: never a pass, the agent is told to commit it.
func TestJobCheckCommandsRewriteAFile(t *testing.T) {
	ct := newCheckTest(t, checkWith("echo good > a.txt", "Set-Content a.txt good"))
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	if j := ct.want("active", "", checkErrCommit); j.Check.Nudge == nil || j.Check.Nudge.Kind != nudgeCommit {
		t.Fatalf("%+v", j.Check)
	}
	gitIn(t, ct.wt, "commit", "-qam", "good")
	ct.rounds(2)
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(3)
	ct.want("review", checkPassed, "")
}

// A change the index hides from git status is a change.
func TestJobCheckHiddenChange(t *testing.T) {
	for _, flag := range []string{"--skip-worktree", "--assume-unchanged"} {
		ct := newCheckTest(t, nil)
		ct.commit("a.txt")
		gitIn(t, ct.wt, "update-index", flag, "a.txt")
		os.WriteFile(filepath.Join(ct.wt, "a.txt"), []byte("other"), 0o600)
		ct.say("assistant", "TERMOTE-JOB: done")
		ct.rounds(2)
		ct.want("active", "", checkErrCommit)
		if ct.ran() != 0 {
			t.Errorf("%s: the check ran", flag)
		}
	}
}

// A sparse checkout leaves files out with the same flag, and hides nothing.
func TestJobCheckSparseCheckout(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("a.txt")
	gitIn(t, ct.wt, "update-index", "--skip-worktree", "a.txt")
	os.Remove(filepath.Join(ct.wt, "a.txt"))
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkPassed, "")
}

// The worktree of a clone in the job's folder is not the job's.
func TestJobCheckWorktreeOfAClone(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("a.txt")
	clone := filepath.Join(tempDirReal(t), "clone")
	gitIn(t, ct.repo, "clone", "-q", ct.repo, clone)
	gitIn(t, ct.repo, "worktree", "remove", "--force", ct.wt)
	gitIn(t, clone, "worktree", "add", "-q", "-b", "feat/job", ct.wt, "origin/feat/job")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkStopped, checkWorktreeGone)
	if ct.ran() != 0 {
		t.Error("the check ran")
	}
}

// waitRunning waits for the run of the job's check to go on, and names it.
func (ct *checkTest) waitRunning() string {
	ct.t.Helper()
	id := ""
	waitUntil(ct.t, "the run", func() bool {
		j := ct.job()
		if !j.checking() {
			return false
		}
		id = j.Check.RunID
		return ct.agent.setup.runs.isActive(id)
	})
	return id
}

// The user writes to the agent while the commands run: what they said is of
// no commit, so the next turn is judged, and nothing is spent.
func TestJobCheckAgentGoesOnMeanwhile(t *testing.T) {
	ct := newCheckTest(t, checkWith("while [ ! -e ../go ]; do sleep 0.05; done", "while (!(Test-Path ../go)) { Start-Sleep -Milliseconds 50 }"))
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.round()
	ct.startRound()
	ct.waitRunning()
	ct.say("user", "also add b.txt")
	os.WriteFile(filepath.Join(ct.wt, "b.txt"), nil, 0o600)
	os.WriteFile(filepath.Join(filepath.Dir(ct.wt), "go"), nil, 0o600)
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Rounds != 0 || j.Check.Lost != 0 || len(j.Check.Made) != 0 {
		t.Fatalf("%+v", j.Check)
	}
	ct.commit("b.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkPassed, "")
}

// The session of a lost agent runs in another pane: the user resumed it by
// hand, and no second agent is started on it.
func TestJobCheckNeverResumesALiveSession(t *testing.T) {
	ct := newCheckTest(t, nil)
	orig := unattendedFor
	t.Cleanup(func() { unattendedFor = orig })
	unattendedFor = func(Mux, string) unattended { return unattended{start: true, resume: true} }
	ct.edit(func(j *job) { j.Agent.PID++ })
	ct.rounds(checkGoneRounds)
	if !ct.agent.checkResumes(ct.job()) {
		t.Fatal("not lost")
	}
	ct.agent.resumeJob(t.Context(), ct.job())
	if j := ct.want("review", checkStopped, checkSessionLive); j.leasing() || len(ct.sentTexts()) != 0 {
		t.Errorf("lease %+v, typed %q", j.Dispatch.Lease, ct.sentTexts())
	}
}

// A turn stopped in the terminal is the user's to go on with.
func TestJobCheckStoppedInTheTerminal(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.say("assistant", "Looking.")
	ct.say("user", "[Request interrupted by user]")
	ct.at = ct.at.Add(checkMarkWaits[0] + time.Second)
	ct.rounds(4)
	ct.want("active", "", "")
	ct.at = ct.at.Add(checkQuiet)
	ct.rounds(2)
	ct.want("review", checkStopped, checkAgentInterrupt)
	if len(ct.sentTexts()) != 0 {
		t.Errorf("told %q", ct.sentTexts())
	}
}

// A run lost with the server is taken back with Automation off too, and the
// files it left are not the agent's to commit.
func TestJobCheckLostWhileOff(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("a.txt")
	head, _ := ct.agent.treeHead(t.Context(), ct.wt)
	ct.say("assistant", "TERMOTE-JOB: done")
	os.WriteFile(filepath.Join(ct.wt, "report.xml"), nil, 0o600)
	ct.edit(func(j *job) {
		c := j.check()
		c.State, c.RunID, c.PID, c.ProcStart, c.Head, c.TurnTS = checkRunning, newSetupRunID(), 1<<30, "gone", head, ct.at.Format("2006-01-02T15:04:05.000Z")
	})
	ct.serve(t)
	s := ct.agent.dispatch.cfg.get()
	s.Enabled = false
	if err := ct.agent.dispatch.cfg.set(s); err != nil {
		t.Fatal(err)
	}
	ct.agent.dispatchRound(t.Context())
	if j := ct.want("active", "", ""); j.Check.Lost != 1 || !slices.Equal(j.Check.Made, []string{"report.xml"}) {
		t.Fatalf("%+v", j.Check)
	}
	s.Enabled = true
	if err := ct.agent.dispatch.cfg.set(s); err != nil {
		t.Fatal(err)
	}
	ct.rounds(2)
	ct.want("review", checkPassed, "")
}

// Told as often as it may be, a lost agent is not resumed for one more.
func TestJobCheckNoMessageAfterTheLast(t *testing.T) {
	for rounds, want := range map[int]bool{checkRoundsMost - 1: true, checkRoundsMost: false} {
		if got := (jobCheck{Rounds: rounds}).canResume(); got != want {
			t.Errorf("after %d messages = %v", rounds, got)
		}
	}
}

// An agent whose transcript cannot be read is told to the user in the end.
func TestJobCheckUnreadableStandsStill(t *testing.T) {
	ct := newCheckTest(t, nil)
	if err := os.Remove(ct.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(ct.path, 0o700); err != nil {
		t.Fatal(err)
	}
	ct.at = ct.at.Add(checkStallAfter + time.Minute)
	ct.rounds(3)
	if !slices.Equal(ct.told, []string{ct.id}) {
		t.Errorf("told %v", ct.told)
	}
}

// A judged job given back waits for a newer turn: nothing is pending, so a
// wait on it ends. From a command, what was spent stays spent.
func TestJobCheckGivenBack(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkPassed, "")
	ct.edit(func(j *job) { j.Check.Rounds, j.Check.Resumes = 2, 1 })
	for _, as := range []string{"socket", "full"} {
		body := map[string]any{"state": "active", "updated": ct.job().Updated}
		if code, out := ct.do(as, http.MethodPatch, "/api/mux/jobs/"+ct.id, body); code != http.StatusOK {
			t.Fatalf("%s: %d %v", as, code, out)
		}
		ct.rounds(3)
		j := ct.want("active", "", "")
		want := map[string]int{"socket": 2, "full": 0}[as]
		if j.Check.Rounds != want || j.Check.TurnTS == "" {
			t.Errorf("%s: %+v", as, j.Check)
		}
		if ct.view("full")["checkPending"] == true {
			t.Errorf("%s: pending", as)
		}
		body = map[string]any{"state": "review", "updated": ct.job().Updated}
		ct.do(as, http.MethodPatch, "/api/mux/jobs/"+ct.id, body)
	}
}

// A setup going on in the worktree is waited for, with nothing written.
func TestJobCheckWaitsForASetup(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	m, err := ct.agent.setup.runs.start(setupRunSpec{Kind: "setup", Worktree: ct.wt, Branch: "feat/job", Main: ct.repo,
		Commands: []string{shellLines("sleep 60", "Start-Sleep 60")}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	was := ct.job()
	ct.rounds(4)
	if j := ct.job(); !j.Updated.Equal(was.Updated) || len(j.Events) != len(was.Events) {
		t.Errorf("written: %+v", j.Check)
	}
	ct.agent.setup.runs.stopRun(m.RunID)
	ct.agent.setup.runs.wait(t.Context(), m.RunID)
	ct.rounds(2)
	ct.want("review", checkPassed, "")
}

func TestJobChecksInTurn(t *testing.T) {
	list := []job{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	order := func(ck *jobChecks) string {
		s := ""
		for _, j := range ck.inTurn(list) {
			s += j.ID
		}
		return s
	}
	ck := &jobChecks{}
	if got := order(ck); got != "abc" {
		t.Errorf("at first %s", got)
	}
	ck.take("b", "r")
	if got := order(ck); got != "cab" {
		t.Errorf("after b %s", got)
	}
}

func TestTranscriptStopped(t *testing.T) {
	e := func(role, ts, text string) TranscriptEntry {
		return TranscriptEntry{Role: role, TS: ts, Parts: []TranscriptPart{{Kind: "text", Text: text}}}
	}
	for want, entries := range map[string][]TranscriptEntry{
		"2": {e("assistant", "1", "a"), e("note", "2", "Interrupted"), e("note", "3", "Set model")},
		"4": {e("user", "1", "a"), e("note", "4", "Tool interrupted")},
		"":  {e("note", "2", "Interrupted"), e("user", "3", "go on")},
	} {
		if got := transcriptStopped(entries); got != want {
			t.Errorf("%q, want %q: %s", got, want, strings.TrimSpace(entryText(entries[0])))
		}
	}
}
