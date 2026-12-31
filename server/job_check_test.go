package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// checkTest is a job at work in a worktree of its own, started by the
// dispatcher with a run that is checked, its agent the fake Claude Code in
// w1:pa. The clock moves only through at.
type checkTest struct {
	*jobsTest
	repo, wt string
	id       string
	at       time.Time
	told     []string // jobs the user was told need them
	reviews  []string // jobs that moved to review
	runs     string   // a file the check adds a line to
}

// passes is a check command that writes a line to the runs file and passes
// unless the worktree holds bad.txt.
func (ct *checkTest) passes() string {
	return shellLines("echo run >> '"+ct.runs+"'; test ! -e bad.txt",
		"Add-Content -Path '"+ct.runs+"' -Value run; if (Test-Path bad.txt) { exit 1 }")
}

func newCheckTest(t *testing.T, cfg func(*checkTest) worktreeSetupConfig) *checkTest {
	t.Helper()
	shortConfirm(t)
	ct := &checkTest{jobsTest: newJobsTest(t), repo: worktreeRepo(t), at: time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)}
	ct.wt = filepath.Join(tempDirReal(t), "wt")
	ct.runs = filepath.Join(t.TempDir(), "runs")
	gitIn(t, ct.repo, "config", "user.name", "t")
	gitIn(t, ct.repo, "config", "user.email", "t@t")
	gitIn(t, ct.repo, "config", "core.autocrlf", "false")
	gitIn(t, ct.repo, "worktree", "add", "-q", "-b", "feat/job", ct.wt)
	ct.serve(t)
	c := worktreeSetupConfig{Check: []string{ct.passes()}}
	if cfg != nil {
		c = cfg(ct)
	}
	ct.setCheck(c)
	ag, err := ct.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	start, err := ct.agent.treeHead(t.Context(), ct.wt)
	if err != nil {
		t.Fatal(err)
	}
	j, err := ct.agent.jobs.create(job{Title: "a", Prompt: "do it", State: "active", Workspace: "w1", Repo: ct.repo, Agent: &ag,
		Worktree: &jobTree{Dir: ct.wt, Branch: "feat/job", Made: true},
		Run:      &jobRun{Kind: "claude", Worktree: &jobRunTree{Branch: "feat/job"}, Setup: runSetupFull, Check: true}})
	if err != nil {
		t.Fatal(err)
	}
	ct.id = j.ID
	ct.edit(func(j *job) {
		at := ct.at
		j.Run.Approval = &jobRunApproval{By: "password", Digest: runDigest(*j), CheckSum: ct.agent.setup.checkSum(ct.repo)}
		j.Dispatch = &jobDispatch{AgentKey: ag.Key, PromptAt: &at, Tree: &dispatchTree{Dir: ct.wt, Branch: "feat/job", Start: start}}
	})
	return ct
}

// serve gives the agent API what a server has beside the ledger; run again,
// it is another process over the same files.
func (ct *checkTest) serve(t *testing.T) {
	t.Helper()
	a := ct.agent
	jobs, err := newJobStore(ct.dir)
	if err != nil {
		t.Fatal(err)
	}
	jobs.now = func() time.Time { return ct.at }
	a.jobs = jobs
	jobs.setOnReview(func(id string) { ct.reviews = append(ct.reviews, id) })
	a.checkNeedsUser = func(id string) { ct.told = append(ct.told, id) }
	if a.files == nil {
		a.files = registerFilesRoutes(http.NewServeMux(), ct.f, hostAllowlist{}, nil)
	}
	dir := filepath.Join(ct.dir, "setup")
	store, err := newWorktreeSetupStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := newWorktreeSetupRuns(filepath.Join(dir, "logs"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runs.stopAll)
	a.setup = &worktreeSetup{store: store, runs: runs}
	a.dispatch = newDispatcher(ct.dir)
	s := defaultDispatchSettings
	s.Enabled = true
	if err := a.dispatch.cfg.set(s); err != nil {
		t.Fatal(err)
	}
}

func (ct *checkTest) setCheck(c worktreeSetupConfig) {
	ct.t.Helper()
	key, err := worktreeSetupKey(ct.repo)
	if err != nil {
		ct.t.Fatal(err)
	}
	var was time.Time
	if e, _ := ct.agent.setup.store.get(key); e != nil {
		was = e.Updated
	}
	if _, err := ct.agent.setup.store.put(key, c, was); err != nil {
		ct.t.Fatal(err)
	}
}

func (ct *checkTest) edit(op func(*job)) {
	ct.t.Helper()
	if _, err := ct.agent.jobs.update(ct.id, "", func(j *job) error { op(j); return nil }); err != nil {
		ct.t.Fatal(err)
	}
}

func (ct *checkTest) job() job { return ct.stored(ct.id) }

// say adds an entry of role with text to the transcript, a second later.
func (ct *checkTest) say(role, text string) {
	ct.t.Helper()
	ct.at = ct.at.Add(time.Second)
	var content any = text
	if role == "assistant" {
		content = []map[string]string{{"type": "text", "text": text}}
	}
	ct.entry(role, content)
}

func (ct *checkTest) entry(role string, content any) {
	ct.t.Helper()
	id := newSetupRunID()
	b, _ := json.Marshal(map[string]any{"type": role, "uuid": "00000000-0000-4000-8000-" + id[:12],
		"timestamp": ct.at.Format("2006-01-02T15:04:05.000Z"), "message": map[string]any{"id": "m" + id, "role": role, "content": content}})
	f, err := os.OpenFile(ct.path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		ct.t.Fatal(err)
	}
	defer f.Close()
	f.Write(append(b, '\n'))
}

// commit adds a commit with file name to the worktree.
func (ct *checkTest) commit(name string) {
	ct.t.Helper()
	os.WriteFile(filepath.Join(ct.wt, name), []byte(name), 0o600)
	gitIn(ct.t, ct.wt, "add", name)
	gitIn(ct.t, ct.wt, "commit", "-q", "-m", name)
}

// round is one round of the check and, when it starts a run, its end.
func (ct *checkTest) round() {
	ct.t.Helper()
	ct.startRound()
	ct.settle()
}

func (ct *checkTest) startRound() {
	ct.t.Helper()
	snap, err := ct.agent.freshSnapshot(ct.t.Context())
	if err != nil {
		ct.t.Fatal(err)
	}
	ct.agent.settleLostChecks(ct.t.Context())
	ct.agent.checkRound(ct.t.Context(), snap, ct.agent.dispatch.cfg.get())
}

func (ct *checkTest) settle() {
	ct.t.Helper()
	ck := &ct.agent.dispatch.checks
	gateUntil(ct.t, "the check's end", func() bool {
		ck.mu.Lock()
		defer ck.mu.Unlock()
		return ck.job == ""
	})
}

func (ct *checkTest) rounds(n int) {
	ct.t.Helper()
	for range n {
		ct.round()
	}
}

func (ct *checkTest) ran() int {
	b, _ := os.ReadFile(ct.runs)
	return strings.Count(string(b), "run")
}

// sentTexts are the messages typed into the pane.
func (ct *checkTest) sentTexts() []string {
	ct.f.mu.Lock()
	defer ct.f.mu.Unlock()
	return slices.Clone(ct.f.pasted)
}

// want fails unless the job is in state with a check of cs and code.
func (ct *checkTest) want(state, cs, code string) job {
	ct.t.Helper()
	j := ct.job()
	c := jobCheck{}
	if j.Check != nil {
		c = *j.Check
	}
	if j.State != state || c.State != cs || c.Error != code {
		ct.t.Fatalf("job %s, check %+v; want %s %q %q", j.State, c, state, cs, code)
	}
	return j
}

func TestTranscriptMark(t *testing.T) {
	text := func(role, ts string, texts ...string) TranscriptEntry {
		e := TranscriptEntry{Role: role, TS: ts}
		for _, s := range texts {
			e.Parts = append(e.Parts, TranscriptPart{Kind: "text", Text: s})
		}
		return e
	}
	long := strings.Repeat("A long summary.\n", 60) + "\nTERMOTE-JOB: done\n\n"
	tool := TranscriptEntry{Role: "assistant", TS: "3", Parts: []TranscriptPart{{Kind: "tool"}}}
	clipped := text("assistant", "2", "TERMOTE-JOB: done")
	clipped.Parts[0].Clipped = true
	for name, c := range map[string]struct {
		in       []TranscriptEntry
		mark, ts string
	}{
		"the last line of a long answer":   {[]TranscriptEntry{text("user", "1", "go"), text("assistant", "2", long)}, "done", "2"},
		"stopped":                          {[]TranscriptEntry{text("assistant", "2", "I cannot.\nTERMOTE-JOB: stopped")}, "stopped", "2"},
		"set as code":                      {[]TranscriptEntry{text("assistant", "2", "Done.\n`TERMOTE-JOB: done`")}, "done", "2"},
		"progress before the answer":       {[]TranscriptEntry{text("assistant", "2", "Working on it"), text("assistant", "3", "x\nTERMOTE-JOB: done")}, "done", "3"},
		"a mark in an earlier message":     {[]TranscriptEntry{text("assistant", "2", "TERMOTE-JOB: done"), text("assistant", "3", "One more thing.")}, "", ""},
		"a turn of tools after it":         {[]TranscriptEntry{text("assistant", "2", "TERMOTE-JOB: done"), tool}, "", ""},
		"an entry with nothing in it":      {[]TranscriptEntry{text("assistant", "2", "TERMOTE-JOB: done"), {Role: "assistant", TS: "3"}}, "done", "2"},
		"a message of the user's after":    {[]TranscriptEntry{text("assistant", "2", "TERMOTE-JOB: done"), text("user", "3", "go on")}, "", ""},
		"the user writes the mark":         {[]TranscriptEntry{text("user", "2", "TERMOTE-JOB: done")}, "", ""},
		"text after it on the line":        {[]TranscriptEntry{text("assistant", "2", "TERMOTE-JOB: done, I think")}, "", ""},
		"a line after it":                  {[]TranscriptEntry{text("assistant", "2", "TERMOTE-JOB: done\nBye")}, "", ""},
		"an answer longer than it is kept": {[]TranscriptEntry{clipped}, "", ""},
	} {
		if mark, ts := transcriptMark(c.in); mark != c.mark || ts != c.ts {
			t.Errorf("%s: %q %q, want %q %q", name, mark, ts, c.mark, c.ts)
		}
	}
}

func TestJobCheckPasses(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("a.txt")
	ct.say("assistant", strings.Repeat("Long summary line.\n", 40)+"\nTERMOTE-JOB: done")
	// Judged only once at rest in two rounds in a row.
	ct.round()
	if ct.ran() != 0 {
		t.Fatal("checked after one round")
	}
	setPaneStatus(ct.f, "working")
	ct.round()
	setPaneStatus(ct.f, "idle")
	ct.round()
	if ct.ran() != 0 {
		t.Fatal("the work between two rests did not count")
	}
	ct.round()
	j := ct.want("review", checkPassed, "")
	head, _ := ct.agent.treeHead(t.Context(), ct.wt)
	if j.Check.Head != head || j.Check.Repo != j.Repo || j.Repo == "" || j.Check.PID != 0 || ct.ran() != 1 || !slices.Equal(ct.reviews, []string{ct.id}) || len(ct.sentTexts()) != 0 {
		t.Errorf("check %+v, %d runs, reviews %v, sent %v", j.Check, ct.ran(), ct.reviews, ct.sentTexts())
	}
	// Given back by the user: the result goes, and the same turn never
	// passes again.
	if code, out := ct.do("full", http.MethodPatch, "/api/mux/jobs/"+ct.id, map[string]any{"state": "active", "updated": j.Updated}); code != http.StatusOK {
		t.Fatalf("back = %d %v", code, out)
	}
	ct.at = ct.at.Add(3 * time.Hour)
	ct.rounds(4)
	if j := ct.want("active", "", ""); j.Check.TurnTS == "" || ct.ran() != 1 || len(ct.sentTexts()) != 0 {
		t.Errorf("after the user gave it back: %+v, %d runs, sent %v", j.Check, ct.ran(), ct.sentTexts())
	}
	ct.commit("b.txt")
	ct.say("assistant", "More.\nTERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkPassed, "")
}

func TestJobCheckStoppedByTheAgent(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.say("assistant", "No access.\nTERMOTE-JOB: stopped")
	ct.rounds(2)
	ct.want("review", checkStopped, checkAgentStopped)
	if ct.ran() != 0 {
		t.Error("the check ran")
	}
}

// Work that does not pass is told to the agent three times, then the job
// goes to review as failed.
func TestJobCheckFailsAfterItsRounds(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("bad.txt")
	for n := 1; n <= checkRoundsMost; n++ {
		ct.say("assistant", "Tried.\nTERMOTE-JOB: done")
		ct.rounds(4)
		j := ct.want("active", "", checkErrFailed)
		if j.Check.Rounds != n || j.Check.Nudge == nil || j.Check.Nudge.State != nudgeSent || ct.ran() != n {
			t.Fatalf("round %d: %+v %+v, %d runs", n, j.Check, j.Check.Nudge, ct.ran())
		}
		sent := ct.sentTexts()
		if len(sent) != n || !strings.HasPrefix(sent[n-1], checkNudgePrefix+ct.id) || !strings.Contains(sent[n-1], "check commands did not pass") {
			t.Fatalf("sent %q", sent)
		}
		ct.say("user", sent[n-1])
	}
	ct.say("assistant", "Tried again.\nTERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkFailed, checkErrFailed)
	if ct.ran() != checkRoundsMost+1 || len(ct.sentTexts()) != checkRoundsMost || len(ct.reviews) != 1 {
		t.Errorf("%d runs, %d sent, reviews %v", ct.ran(), len(ct.sentTexts()), ct.reviews)
	}
}

func TestJobCheckNotCommitted(t *testing.T) {
	ct := newCheckTest(t, nil)
	// No commit at all.
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(4)
	ct.want("active", "", checkErrCommit)
	// A commit, and a change beside it.
	ct.commit("a.txt")
	os.WriteFile(filepath.Join(ct.wt, "left.txt"), []byte("x"), 0o600)
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(4)
	j := ct.want("active", "", checkErrCommit)
	if s := ct.sentTexts(); j.Check.Rounds != 2 || len(s) != 2 || !strings.Contains(s[1], "not committed") || ct.ran() != 0 {
		t.Errorf("%+v, sent %q, %d runs", j.Check, s, ct.ran())
	}
}

// What the setup put into the worktree is not the agent's to commit, unless
// it changed; and neither is what the check leaves there.
func TestJobCheckKeepsSetupFilesOut(t *testing.T) {
	ct := newCheckTest(t, func(ct *checkTest) worktreeSetupConfig {
		return worktreeSetupConfig{Copy: []string{"dev.json"}, Symlink: []string{"node_modules"},
			Check: []string{shellLines("echo run >> '"+ct.runs+"'; mkdir -p out; echo x > out/report.txt; test ! -e bad.txt",
				"Add-Content -Path '"+ct.runs+"' -Value run; New-Item -Force -ItemType Directory out | Out-Null; Set-Content out/report.txt x; if (Test-Path bad.txt) { exit 1 }")}}
	})
	os.WriteFile(filepath.Join(ct.repo, "dev.json"), []byte("{}"), 0o600)
	os.WriteFile(filepath.Join(ct.wt, "dev.json"), []byte("{}"), 0o600)
	os.MkdirAll(filepath.Join(ct.repo, "node_modules", "x"), 0o755)
	if err := os.Symlink(filepath.Join(ct.repo, "node_modules"), filepath.Join(ct.wt, "node_modules")); err != nil {
		t.Skip("no symlinks here")
	}
	ct.commit("bad.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(4)
	if j := ct.want("active", "", checkErrFailed); !slices.Equal(j.Check.Made, []string{"out/"}) {
		t.Fatalf("made %v", j.Check.Made)
	}
	gitIn(t, ct.wt, "rm", "-q", "bad.txt")
	gitIn(t, ct.wt, "commit", "-q", "-m", "fix")
	os.WriteFile(filepath.Join(ct.wt, "dev.json"), []byte(`{"changed":true}`), 0o600)
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(4)
	ct.want("active", "", checkErrCommit)
	os.WriteFile(filepath.Join(ct.wt, "dev.json"), []byte("{}"), 0o600)
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkPassed, "")
}

func TestJobCheckOfAnotherTree(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(ct *checkTest)
		code string
	}{
		"another branch": {func(ct *checkTest) {
			gitIn(ct.t, ct.wt, "checkout", "-q", "-b", "feat/other")
			ct.commit("a.txt")
		}, checkBranchChanged},
		"another history": {func(ct *checkTest) {
			ct.commit("a.txt")
			ct.edit(func(j *job) {
				head, _ := ct.agent.treeHead(ct.t.Context(), ct.wt)
				j.Dispatch.Tree.Start = head
			})
			gitIn(ct.t, ct.wt, "reset", "-q", "--hard", "HEAD~1")
			ct.commit("b.txt")
		}, checkBranchChanged},
		"a removed worktree": {func(ct *checkTest) {
			gitIn(ct.t, ct.repo, "worktree", "remove", "--force", ct.wt)
		}, checkWorktreeGone},
		"a submodule": {func(ct *checkTest) {
			gitIn(ct.t, ct.wt, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",sub")
			gitIn(ct.t, ct.wt, "commit", "-q", "-m", "sub")
		}, checkSubmodules},
	} {
		t.Run(name, func(t *testing.T) {
			ct := newCheckTest(t, nil)
			c.do(ct)
			ct.say("assistant", "TERMOTE-JOB: done")
			ct.rounds(2)
			ct.want("review", checkStopped, c.code)
			if ct.ran() != 0 || len(ct.sentTexts()) != 0 {
				t.Errorf("%d runs, sent %v", ct.ran(), ct.sentTexts())
			}
		})
	}
	ct := newCheckTest(t, nil)
	other := filepath.Join(tempDirReal(t), "other")
	if !otherTree(ct.job(), &jobTree{Dir: other, Branch: "feat/job"}) || !otherTree(ct.job(), &jobTree{Dir: ct.wt, Branch: "x"}) ||
		otherTree(ct.job(), &jobTree{Dir: ct.wt, Branch: "feat/job"}) {
		t.Error("another worktree is taken, or its own refused")
	}
}

// A commit made while the check runs: what passed is not what is there.
func TestJobCheckHeadMovesMeanwhile(t *testing.T) {
	ct := newCheckTest(t, func(ct *checkTest) worktreeSetupConfig {
		return worktreeSetupConfig{Check: []string{"git commit -q --allow-empty -m moved"}}
	})
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	if j := ct.want("active", "", ""); j.Check.Lost != 1 || j.Check.Rounds != 0 {
		t.Fatalf("%+v", j.Check)
	}
	ct.rounds(checkLostMost)
	ct.want("review", checkStopped, checkInterrupted)
}

// An agent that stops without the mark (a usage limit looks like that) is
// asked later and later.
func TestJobCheckWithoutAMark(t *testing.T) {
	ct := newCheckTest(t, nil)
	for n, wait := range checkMarkWaits {
		ct.say("assistant", "You've hit your limit.")
		ct.rounds(3)
		ct.at = ct.at.Add(wait - 2*time.Second)
		ct.rounds(3)
		if len(ct.sentTexts()) != n {
			t.Fatalf("asked before %s: %q", wait, ct.sentTexts())
		}
		ct.at = ct.at.Add(3 * time.Second)
		ct.rounds(3)
		sent := ct.sentTexts()
		if len(sent) != n+1 || !strings.Contains(sent[n], "did not say whether") {
			t.Fatalf("after %s: %q", wait, sent)
		}
		ct.say("user", sent[n])
	}
	ct.at = ct.at.Add(time.Hour)
	ct.rounds(3)
	ct.want("review", checkFailed, checkErrNoMark)
	if ct.ran() != 0 {
		t.Error("the check ran")
	}
}

// Nothing is sent over the plan limits' threshold, with Automation off, or
// with a question open; nor while somebody types into the pane.
func TestJobCheckHoldsBack(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("bad.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	ct.edit(func(j *job) { j.Check.Nudge.At = ct.at })
	ct.at = ct.at.Add(5 * time.Minute)
	ct.say("user", "wait, look at the tests first")
	ct.rounds(3)
	if len(ct.sentTexts()) != 0 {
		t.Fatalf("typed over a person: %q", ct.sentTexts())
	}
	ct.say("assistant", "Looked.")
	ct.at = ct.at.Add(checkQuiet - time.Minute)
	ct.rounds(3)
	if len(ct.sentTexts()) != 0 {
		t.Fatalf("typed before the quiet: %q", ct.sentTexts())
	}
	ct.at = ct.at.Add(2 * time.Minute)
	q := ct.addAsk(map[string]any{"text": "Which?", "job": ct.id})
	ct.rounds(3)
	if len(ct.sentTexts()) != 0 {
		t.Fatalf("typed with a question open: %q", ct.sentTexts())
	}
	if v := ct.view("full"); v["checkPending"] == true {
		t.Error("checkPending with a question open")
	}
	if code, out := ct.do("socket", http.MethodPost, "/api/mux/asks/"+q["id"].(string)+"/close", map[string]any{"pane": "w1:pa", "answer": "that"}); code != http.StatusOK {
		t.Fatalf("close = %d %v", code, out)
	}
	if v := ct.view("full"); v["checkPending"] != true {
		t.Error("not checkPending while the server judges its turns")
	}
	ct.rounds(3)
	if len(ct.sentTexts()) != 1 {
		t.Fatalf("not sent: %q", ct.sentTexts())
	}
}

// view is the job as the list shows it to as.
func (ct *checkTest) view(as string) map[string]any {
	ct.t.Helper()
	_, out := ct.do(as, http.MethodGet, "/api/mux/jobs?all=1", nil)
	list, _ := out["jobs"].([]any)
	for _, v := range list {
		if j := v.(map[string]any); j["id"] == ct.id {
			return j
		}
	}
	ct.t.Fatalf("jobs = %v", out)
	return nil
}

// A draft in the box spends no round; after its tries the job goes to the
// user.
func TestJobCheckNudgeNotTyped(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.commit("bad.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.f.setScreen(boxScreen("half a thought"))
	ct.rounds(4)
	if j := ct.want("active", "", checkErrFailed); j.Check.Rounds != 0 || j.Check.Nudge.Fails != 1 || j.Check.Nudge.Next == nil {
		t.Fatalf("%+v %+v", j.Check, j.Check.Nudge)
	}
	ct.rounds(3)
	if j := ct.job(); j.Check.Nudge.Fails != 1 {
		t.Fatal("tried again before its time")
	}
	for range checkSendsMost - 1 {
		ct.at = ct.at.Add(31 * time.Minute)
		ct.rounds(1)
	}
	ct.want("review", checkStopped, checkNudgeFailed)
	if len(ct.sentTexts()) != 0 {
		t.Errorf("typed %q", ct.sentTexts())
	}
}

// The check commands changed: a job still to do loses its approval, one at
// work goes to review; neither runs commands nobody approved.
func TestJobCheckCommandsChanged(t *testing.T) {
	ct := newCheckTest(t, nil)
	todo, err := ct.agent.jobs.create(job{Title: "b", Prompt: "do b", State: "todo", Workspace: "w1", Repo: ct.repo,
		Run: &jobRun{Kind: "claude", Worktree: &jobRunTree{Branch: "feat/b"}, Setup: runSetupFull, Check: true}})
	if err != nil {
		t.Fatal(err)
	}
	ct.agent.jobs.update(todo.ID, "", func(j *job) error {
		j.Run.Approval = &jobRunApproval{By: "password", Digest: runDigest(*j), CheckSum: ct.agent.setup.checkSum(ct.repo)}
		return nil
	})
	ct.agent.endCheckApprovals()
	if !ct.agent.dispatchApproved(ct.stored(todo.ID)) || len(ct.told) != 0 {
		t.Fatal("an approval ended with nothing changed")
	}
	ct.setCheck(worktreeSetupConfig{Check: []string{ct.passes(), "echo more"}})
	ct.agent.endCheckApprovals()
	ct.agent.endCheckApprovals()
	if got := ct.stored(todo.ID); got.Run.Approval != nil || !slices.Equal(ct.told, []string{todo.ID}) ||
		!slices.Contains(jobEventTextsOf(got, "run"), checkUnapprovedEvent) {
		t.Errorf("approval %+v, told %v", got.Run.Approval, ct.told)
	}
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkStopped, checkUnapproved)
	if ct.ran() != 0 {
		t.Error("ran commands nobody approved")
	}
}

func TestJobCheckAgentGone(t *testing.T) {
	ct := newCheckTest(t, nil)
	orig := unattendedFor
	t.Cleanup(func() { unattendedFor = orig })
	unattendedFor = func(Mux, string) unattended { return unattended{start: true, resume: true} }
	gone := func() {
		ct.f.mu.Lock()
		defer ct.f.mu.Unlock()
		ct.f.snap.Groups[0].Tabs[0].Panes[0].Agent, ct.f.found = nil, false
	}
	gone()
	ct.rounds(checkGoneRounds - 1)
	snap, _ := ct.agent.activity.lastSnapshot()
	f, _ := ct.agent.jobs.file()
	if ct.agent.needsResume(f, snap, ct.job()) {
		t.Fatal("resumed too early")
	}
	ct.round()
	if !ct.agent.needsResume(f, snap, ct.job()) {
		t.Fatal("not resumed")
	}
	// Its one resume, spent as the lease is taken and told to go on.
	self := askSelfClaim()
	l := jobLease{At: ct.at, PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken, Resume: true, Lost: true}
	if _, err := ct.agent.jobs.takeLease(ct.id, runDigest(ct.job()), l); err != nil {
		t.Fatal(err)
	}
	if j := ct.job(); j.Check.Resumes != 1 {
		t.Fatalf("resumes %d", j.Check.Resumes)
	}
	if _, err := ct.agent.jobs.bindDispatched(ct.id, *ct.job().Agent, nil, true); err != nil {
		t.Fatal(err)
	}
	if j := ct.job(); j.Check.Nudge == nil || j.Check.Nudge.Kind != nudgeMark || j.Dispatch.Tree == nil {
		t.Fatalf("after the resume %+v, tree %+v", j.Check, j.Dispatch.Tree)
	}
	ct.rounds(checkGoneRounds + 1)
	ct.want("review", checkStopped, checkAgentGone)

	// Closed in Termote: never resumed.
	ct = newCheckTest(t, nil)
	if code, _ := ct.do("full", http.MethodDelete, "/api/mux/panes/w1:pa", nil); code != http.StatusOK {
		t.Fatalf("close = %d", code)
	}
	gone()
	if j := ct.job(); j.Check == nil || !j.Check.NoResume {
		t.Fatalf("closed: %+v", j.Check)
	}
	ct.rounds(checkGoneRounds)
	ct.want("review", checkStopped, checkAgentGone)
}

func TestJobCheckTurnStopped(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.agent.checkedPaneStopped("w1:other")
	ct.want("active", "", "")
	ct.agent.checkedPaneStopped("w1:pa")
	ct.want("review", checkStopped, checkAgentInterrupt)
}

func TestJobCheckStandsStill(t *testing.T) {
	ct := newCheckTest(t, nil)
	setPaneStatus(ct.f, "working")
	ct.at = ct.at.Add(checkStallAfter - time.Minute)
	ct.round()
	if len(ct.told) != 0 {
		t.Fatal("told too early")
	}
	ct.at = ct.at.Add(2 * time.Minute)
	ct.rounds(3)
	if !slices.Equal(ct.told, []string{ct.id}) {
		t.Fatalf("told %v", ct.told)
	}
	ct.want("active", "", "")
}

// A prompt that was never sent leaves nothing to wait for.
func TestJobCheckPromptNotSent(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.edit(func(j *job) { j.Dispatch.PromptAt, j.Dispatch.Error = nil, "input_has_draft" })
	ct.round()
	ct.want("review", checkStopped, checkPromptNotSent)
}

// A prompt refused for good leaves a checked job to the check round, which
// records why it stopped.
func TestJobCheckPromptRefused(t *testing.T) {
	for code, want := range map[string]string{
		errPromptTooLong.code: checkPromptNotSent, errRunPromptHidden.code: checkPromptNotSent, "input_has_draft": checkPromptNotSent, "agent_gone": checkAgentGone,
	} {
		t.Run(code, func(t *testing.T) {
			ct := newCheckTest(t, nil)
			ct.edit(func(j *job) {
				j.Dispatch.PromptAt, j.Dispatch.Prompt, j.Dispatch.PromptTries = nil, true, dispatchPromptMost-1
			})
			ct.agent.promptDone(ct.id, false, code, "")
			ct.want("active", "", "")
			ct.round()
			ct.want("review", checkStopped, want)
		})
	}
}

// A run going on is seen by every way to end the job, and stopped by it.
func TestJobCheckEndedFromOutside(t *testing.T) {
	ct := newCheckTest(t, func(ct *checkTest) worktreeSetupConfig {
		return worktreeSetupConfig{Check: []string{shellLines("sleep 60", "Start-Sleep 60")}}
	})
	ct.commit("a.txt")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(1)
	ct.startRound()
	waitUntil(t, "the run", func() bool {
		j := ct.job()
		if !j.checking() {
			return false
		}
		m, ok := ct.agent.setup.runs.get(j.Check.RunID)
		return ok && m.State == setupRunning
	})
	j := ct.job()
	if n := ct.agent.jobsWorking(Snapshot{}, []job{j}); n != 1 {
		t.Errorf("the gate counts %d", n)
	}
	if _, err := ct.agent.finishCheck(t.Context(), j, jobFinishInput{}); err != errJobChecking {
		t.Errorf("finish = %v", err)
	}
	if code, out := ct.do("full", http.MethodPatch, "/api/mux/jobs/"+ct.id, map[string]any{"state": "abandoned", "updated": j.Updated}); code != http.StatusOK {
		t.Fatalf("abandon = %d %v", code, out)
	}
	ct.settle()
	m, _ := ct.agent.setup.runs.get(j.Check.RunID)
	if got := ct.job(); got.State != "abandoned" || got.checking() || m.State != setupStopped {
		t.Errorf("after: %s %+v, run %s", got.State, got.Check, m.State)
	}
}

// digestBeforeChecks is the digest of that test's run as a Termote from
// before checks makes it.
const digestBeforeChecks = "d6be92d7d878471a1d77ab8457f670d0e00a3e816470294da11a754114fc936b"

func TestJobRunCheckInput(t *testing.T) {
	if _, _, err := parseRunInput(json.RawMessage(`{"kind":"claude","check":true}`)); err == nil {
		t.Error("a check without a worktree")
	}
	r, _, err := parseRunInput(json.RawMessage(`{"kind":"claude","branch":"feat/x","check":true}`))
	if err != nil || !r.Check {
		t.Fatalf("%+v %v", r, err)
	}
	// A run without it keeps the digest it was approved with.
	j := job{Repo: "/src/app", Prompt: "do it", Run: &jobRun{Kind: "claude", Setup: runSetupFull, Worktree: &jobRunTree{Branch: "feat/x"}}}
	off := runDigest(j)
	if off != digestBeforeChecks {
		t.Errorf("digest %s, want %s", off, digestBeforeChecks)
	}
	j.Run.Check = true
	if runDigest(j) == off {
		t.Error("the check is not in the digest")
	}
	if runPromptMaxFor(j.Run) >= runPromptMax || runPromptMaxFor(&jobRun{}) != runPromptMax || len(jobPreamble(j)) > preambleMaxLen+len(unattendedCheckText)+1 {
		t.Error("the prompt's room")
	}
}

func TestJobCheckApproval(t *testing.T) {
	ct := newCheckTest(t, nil)
	ct.edit(func(j *job) { j.State, j.Agent, j.Dispatch, j.Run.Approval, j.Worktree = "todo", nil, nil, nil, nil })
	orig := unattendedFor
	t.Cleanup(func() { unattendedFor = orig })
	unattendedFor = func(Mux, string) unattended { return unattended{start: true, resume: true} }
	v := ct.view("full")
	rv := v["runView"].(map[string]any)
	if cmds, _ := rv["checkCommands"].([]any); len(cmds) != 1 || rv["checkSum"] != ct.agent.setup.checkSum(ct.repo) || rv["blocked"] != nil {
		t.Fatalf("run view %v", rv)
	}
	approve := func(body map[string]any) (int, map[string]any) {
		j := ct.job()
		body["updated"], body["digest"] = j.Updated, runDigest(j)
		return ct.do("full", http.MethodPost, "/api/mux/jobs/"+ct.id+"/run/approve", body)
	}
	for _, body := range []map[string]any{{}, {"checkSum": rv["checkSum"]}, {"shown": []string{"check"}}} {
		if code, out := approve(body); out["code"] != errClientTooOld.code || ct.job().Run.Approval != nil {
			t.Errorf("approve %v = %d %v", body, code, out)
		}
	}
	if code, out := approve(map[string]any{"shown": []string{"check"}, "checkSum": strings.Repeat("0", 64)}); out["code"] != errRunChanged.code {
		t.Errorf("other commands = %d %v", code, out)
	}
	if code, out := approve(map[string]any{"shown": []string{"check"}, "checkSum": rv["checkSum"]}); code != http.StatusOK || !ct.agent.dispatchApproved(ct.job()) {
		t.Fatalf("approve = %d %v", code, out)
	}
	if w := ct.view("view"); w["runView"] != nil && w["runView"].(map[string]any)["checkCommands"] != nil {
		t.Error("a view-only client gets the commands")
	}
	ct.setCheck(worktreeSetupConfig{Setup: []string{"make"}})
	if err := ct.agent.checkRunStartable(ct.job()); err != errCheckMissing {
		t.Errorf("without commands = %v", err)
	}
}

// openLateWM makes the worktree and opens its workspace on the second try.
type openLateWM struct{ openFailWM }

func (m *openLateWM) OpenWorktree(context.Context, string, string) (string, bool, error) {
	return "w9", false, nil
}

// The start records the commit, branch and base of the worktree it made,
// and an agent bound to it later, by another server too, keeps them.
func TestJobCheckLeaseKeepsTheTree(t *testing.T) {
	shortDispatch(t)
	dispatchPaneWait = 50 * time.Millisecond
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	jt.f.caps = &Caps{Worktrees: true}
	jt.agent.files = registerFilesRoutes(http.NewServeMux(), jt.f, hostAllowlist{}, nil)
	repo, dir := worktreeRepo(t), filepath.Join(tempDirReal(t), "wt")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "fix", dir)
	wm := &openLateWM{openFailWM{fakeWorktreeMux: fakeWorktreeMux{list: WorktreeList{Worktrees: []Worktree{
		{Path: repo, Branch: "main"}, {Path: dir, Branch: "fix", Linked: true}}}}}}
	jt.agent.wm, jt.agent.worktreeSlot = wm, newWorktreeSlot()
	start, err := jt.agent.treeHead(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	self := askSelfClaim()
	j := approvedJob(t, jt.agent.jobs, "a", "")
	j, _ = jt.agent.jobs.update(j.ID, "", func(j *job) error {
		j.Run.Worktree, j.Run.Check = &jobRunTree{Branch: "fix"}, true
		return nil
	})
	leaseJob(t, jt.agent.jobs, j.ID, jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken})
	j.Repo = repo
	// Its workspace shows no pane: the lease stays as it was written.
	jt.agent.dispatchWorktree(t.Context(), j, Group{ID: "w1"}, "main", self)
	l := jt.stored(j.ID).Dispatch.Lease
	if l == nil || l.Start != start || l.Branch != "fix" || l.Base != "main" || l.Tree != dir {
		t.Fatalf("lease %+v, want start %s", l, start)
	}
	ag, err := jt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	if !jt.agent.bindLeaseAgent(j.ID, *l, ag) {
		t.Fatal("not bound")
	}
	got := jt.stored(j.ID)
	if tr := got.Dispatch.Tree; tr == nil || *tr != (dispatchTree{Dir: dir, Branch: "fix", Start: start, Base: "main"}) {
		t.Errorf("tree %+v", tr)
	}
	if got.Worktree == nil || got.Worktree.Branch != "fix" || got.Worktree.Base != "main" || got.Dispatch.PromptAt != nil {
		t.Errorf("worktree %+v, dispatch %+v", got.Worktree, got.Dispatch)
	}
}
