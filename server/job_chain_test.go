package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	shaA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	shaB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func chainRun(check bool) *jobRun {
	return &jobRun{Kind: "claude", Setup: runSetupNone, Worktree: &jobRunTree{Branch: "feat/x"}, Check: check, AfterCheck: true}
}

// approveNow approves j as it is, as an approval in the PWA records it.
func approveNow(j *job) {
	j.Run.Approval = &jobRunApproval{By: "password", Digest: runDigest(*j), After: slices.Clone(j.After)}
}

func TestChainMet(t *testing.T) {
	tree := &jobTree{Dir: "/wt", Branch: "b"}
	passed := &jobCheck{State: checkPassed, Head: shaA}
	for name, c := range map[string]struct {
		j           job
		sha, reason string
	}{
		"passed in review":         {job{State: "review", Check: passed}, shaA, ""},
		"passed and done":          {job{State: "done", Check: passed}, shaA, ""},
		"passed, no commit":        {job{State: "done", Check: &jobCheck{State: checkPassed}}, "", chainWaitUser},
		"failed in review":         {job{State: "review", Check: &jobCheck{State: checkFailed}}, "", chainWaitCheckFailed},
		"done, check stopped":      {job{State: "done", Check: &jobCheck{State: checkStopped}}, "", chainWaitCheckFailed},
		"done by a command":        {job{State: "done"}, "", chainWaitUser},
		"let through":              {job{State: "done", Worktree: tree, Cleared: &jobCleared{Head: shaB}, Check: &jobCheck{State: checkFailed}}, shaB, ""},
		"let through, no worktree": {job{State: "done", Cleared: &jobCleared{}}, "", ""},
		"let through over a pass":  {job{State: "done", Worktree: tree, Cleared: &jobCleared{Head: shaB}, Check: passed}, shaB, ""},
		"passed, being resumed":    {job{State: "review", Check: passed, Dispatch: &jobDispatch{Lease: &jobLease{Resume: true}}}, "", chainWaitCheck},
		"let through, unread":      {job{State: "done", Worktree: tree, Cleared: &jobCleared{}}, "", chainWaitUser},
		"failed":                   {job{State: "failed", Check: passed}, "", chainWaitFailed},
		"abandoned":                {job{State: "abandoned"}, "", chainWaitFailed},
		"to do, checked":           {job{State: "todo", Run: &jobRun{Check: true}}, "", chainWaitCheck},
		"active, unchecked":        {job{State: "active"}, "", chainWaitDone},
	} {
		if sha, reason := chainMet(c.j); sha != c.sha || reason != c.reason {
			t.Errorf("%s = %q %q", name, sha, reason)
		}
	}
}

func TestAutoWaits(t *testing.T) {
	passed := &jobCheck{State: checkPassed, Head: shaA}
	list := graph(map[int][]int{3: {0, 1, 2}}, 4)
	list[0].State, list[1].State = "done", "failed"
	// A job that does not go on from checks waits as start --job says.
	if waits, _ := autoWaits(list, list[3]); !slices.Equal(waits, []autoWait{{jid(1), chainWaitFailed}, {jid(2), chainWaitDone}}) {
		t.Errorf("plain: %v", waits)
	}
	list[3].Run = chainRun(false)
	list[3].Run.AfterHeads = []string{shaB}
	list[3].After = append(list[3].After, jid(9))
	list[0].Check = passed
	list[1].State, list[1].Check = "review", &jobCheck{State: checkPassed, Head: shaB}
	list[2].State, list[2].Cleared = "done", &jobCleared{}
	waits, work := autoWaits(list, list[3])
	if len(waits) != 0 || work.review != (chainHead{jid(1), shaB}) || !slices.Equal(work.done, []chainHead{{"", shaB}, {jid(0), shaA}}) {
		t.Errorf("met: %v %+v", waits, work)
	}
	if autoStartBlock(jobFile{Jobs: list}, list[3]) != "" {
		t.Error("blocked though met")
	}
	// Two still in review: only one start holds.
	list[0].State = "review"
	if waits, work = autoWaits(list, list[3]); len(waits) != 0 || work.review != (chainHead{jid(0), shaA}) ||
		!slices.Equal(work.unsure, []chainHead{{jid(1), shaB}}) || !strings.Contains(work.key(), jid(1)+"@"+shaB) {
		t.Errorf("two in review, of repositories not kept: %v %+v", waits, work)
	}
	list[3].Repo = "/r"
	list[0].Check, list[1].Check = &jobCheck{State: checkPassed, Head: shaA, Repo: "/r"}, &jobCheck{State: checkPassed, Head: shaB, Repo: "/r"}
	if waits, _ = autoWaits(list, list[3]); !slices.Equal(waits, []autoWait{{jid(1), chainWaitDone}}) {
		t.Errorf("two in review: %v", waits)
	}
	f := jobFile{Jobs: list}
	if autoStartBlock(f, list[3]) != blockWaitsOn {
		t.Error("not blocked")
	}
	// The plain rule is start --job's still: neither is done.
	if jobStartBlock(f, list[3]) != blockWaitsOn {
		t.Error("start --job would start it")
	}
	// Work in another repository only has to be found good.
	list[0].Repo, list[1].Repo, list[3].Repo = "/r", "/r", "/r"
	list[0].Check = &jobCheck{State: checkPassed, Head: shaA, Repo: "/other"}
	if waits, work = autoWaits(list, list[3]); len(waits) != 0 || work.review != (chainHead{jid(1), shaB}) || len(work.done) != 1 {
		t.Errorf("another repository: %v %+v", waits, work)
	}
	list[3].State = "active"
	if autoStartBlock(f, list[3]) == "" {
		t.Error("an active job may start")
	}
}

func TestChainChecked(t *testing.T) {
	list := graph(map[int][]int{1: {0}}, 2)
	if err := chainChecked(list, list[1]); err != nil {
		t.Errorf("plain: %v", err)
	}
	list[1].Run = chainRun(false)
	if err := chainChecked(list, list[1]); err != errChainNoCheck {
		t.Errorf("unchecked: %v", err)
	}
	list[0].Run = &jobRun{Check: true}
	if err := chainChecked(list, list[1]); err != nil {
		t.Errorf("checked: %v", err)
	}
	list[0].Run, list[0].State = nil, "done"
	if err := chainChecked(list, list[1]); err != nil {
		t.Errorf("done: %v", err)
	}
}

func TestChainCode(t *testing.T) {
	err := fmt.Errorf("x: %w", &chainStop{chainBaseMissing})
	if chainCode(err, "worktree") != chainBaseMissing || chainCode(errors.New("x"), "worktree") != "worktree" ||
		!strings.Contains(err.Error(), "not in the repository") {
		t.Errorf("%v", err)
	}
}

// The digest of a run without the new option is what it was, and an approval
// of one says nothing of the jobs it waits on.
func TestChainDigest(t *testing.T) {
	j := job{State: "todo", Prompt: "p", Repo: "/r", After: []string{jid(1)}, Run: chainRun(false)}
	with := runDigest(j)
	j.Run.AfterCheck = false
	if runDigest(j) == with {
		t.Error("the digest leaves the option out")
	}
	j.Run.Approval = &jobRunApproval{Digest: runDigest(j)}
	if !runApproved(j) {
		t.Error("a plain approval asks for the jobs it waits on")
	}
	j.Run.AfterCheck = true
	approveNow(&j)
	j.After = []string{jid(2), jid(1)}
	if runApproved(j) {
		t.Error("approved with other jobs to wait on")
	}
	j.Run.Approval.After = []string{jid(1), jid(2)}
	if !runApproved(j) {
		t.Error("the order counts")
	}
	c := j.Run.clone()
	c.Approval.After[0] = "x"
	if j.Run.Approval.After[0] == "x" {
		t.Error("clone shares after")
	}
}

// chainStore is a ledger with job a to do and b waiting on it, approved.
func chainStore(t *testing.T) (s *jobStore, a, b job, lost *[]string) {
	t.Helper()
	s, _ = newTestJobStore(t)
	a, err := s.create(job{Title: "a", Prompt: "a", State: "todo", Repo: "/r", Run: &jobRun{Kind: "claude", Check: true, Worktree: &jobRunTree{Branch: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	b, err = s.create(job{Title: "b", Prompt: "b", State: "todo", Repo: "/r", After: []string{a.ID}, Run: chainRun(false)})
	if err != nil {
		t.Fatal(err)
	}
	set(t, s, b.ID, approveNow)
	lost = &[]string{}
	s.setOnUnapproved(func(id string) {
		// The locks are free: the hook may read and write.
		s.update(id, "", func(*job) error { return nil })
		*lost = append(*lost, id)
	})
	return s, a, b, lost
}

func set(t *testing.T, s *jobStore, id string, op func(*job)) {
	t.Helper()
	if _, err := s.update(id, "", func(j *job) error { op(j); return nil }); err != nil {
		t.Fatal(err)
	}
}

func got(t *testing.T, s *jobStore, id string) job {
	t.Helper()
	j, ok := s.job(id)
	if !ok {
		t.Fatalf("no job %s", id)
	}
	return j
}

func TestChainApprovalEnds(t *testing.T) {
	s, _, b, lost := chainStore(t)
	logs := captureLog(t)
	set(t, s, b.ID, func(j *job) { j.Title = "other" })
	if len(*lost) != 0 || !runApproved(got(t, s, b.ID)) {
		t.Fatalf("a title ended it: %v", *lost)
	}
	set(t, s, b.ID, func(j *job) { j.After = nil })
	j := got(t, s, b.ID)
	if !slices.Equal(*lost, []string{b.ID}) || j.Run.Approval != nil || !slices.Contains(jobEventTextsOf(j, "run"), chainUnapprovedEvent) {
		t.Errorf("lost %v job %+v", *lost, j.Run)
	}
	if !strings.Contains(logs.String(), `job_run_unapproved job="`+b.ID+`"`) {
		t.Errorf("audit %s", logs)
	}
	// Once: a later write tells nothing more.
	set(t, s, b.ID, func(j *job) { j.Title = "again" })
	if len(*lost) != 1 {
		t.Errorf("told again: %v", *lost)
	}
	// The run dropped ends it too.
	set(t, s, b.ID, func(j *job) { approveNow(j) })
	set(t, s, b.ID, func(j *job) { j.Run = nil })
	if len(*lost) != 2 {
		t.Errorf("run dropped: %v", *lost)
	}
}

// An approval the check commands' change ended was told already.
func TestChainApprovalEndToldOnce(t *testing.T) {
	s, _, b, lost := chainStore(t)
	set(t, s, b.ID, func(j *job) {
		j.Run.Approval = nil
		s.addEvent(j, "run", checkUnapprovedEvent)
	})
	if len(*lost) != 0 {
		t.Errorf("told %v", *lost)
	}
}

func TestChainRemovePredecessor(t *testing.T) {
	s, a, b, lost := chainStore(t)
	set(t, s, a.ID, func(j *job) {
		j.State, j.Check = "done", &jobCheck{State: checkPassed, Head: shaA}
	})
	vouch := func(gone, j job) (string, bool) { return chainFrom(gone, j, gone.Check.Head), true }
	if _, err := s.removeVouched(a.ID, "", true, vouch); err != nil {
		t.Fatal(err)
	}
	j := got(t, s, b.ID)
	if len(*lost) != 0 || !runApproved(j) || len(j.After) != 0 || !slices.Equal(j.Run.AfterHeads, []string{shaA}) {
		t.Errorf("met: lost %v job %+v", *lost, j.Run)
	}
	// Proposed again, the commit is kept.
	run := chainRun(true)
	if err := applyRunInput(&j, run, false); err != nil || !slices.Equal(j.Run.AfterHeads, []string{shaA}) {
		t.Errorf("proposed again: %v %+v", err, j.Run)
	}
	// It is part of what is approved, and goes with the option.
	with := runDigest(j)
	if err := applyRunInput(&j, &jobRun{Kind: "claude", Worktree: run.Worktree}, false); err != nil || j.Run.AfterHeads != nil {
		t.Errorf("option off: %v %+v", err, j.Run)
	}
	j.Run = chainRun(true)
	if runDigest(j) == with {
		t.Error("the digest leaves the kept commit out")
	}
	// Work in another repository leaves no commit to start from.
	s, a, b, lost = chainStore(t)
	set(t, s, a.ID, func(j *job) {
		j.State, j.Check = "done", &jobCheck{State: checkPassed, Head: shaA, Repo: "/other"}
	})
	if _, err := s.removeVouched(a.ID, "", true, vouch); err != nil {
		t.Fatal(err)
	}
	if j := got(t, s, b.ID); len(*lost) != 0 || !runApproved(j) || j.Run.AfterHeads != nil {
		t.Errorf("another repository: lost %v job %+v", *lost, j.Run)
	}
	// A pass nobody looked at again says nothing: what it waits on changed.
	s, a, b, lost = chainStore(t)
	set(t, s, a.ID, func(j *job) { j.State, j.Check = "done", &jobCheck{State: checkPassed, Head: shaA} })
	if _, err := s.remove(a.ID, "", true); err != nil {
		t.Fatal(err)
	}
	if j := got(t, s, b.ID); !slices.Equal(*lost, []string{b.ID}) || j.Run.Approval != nil || j.Run.AfterHeads != nil {
		t.Errorf("not vouched for: lost %v job %+v", *lost, j.Run)
	}
	// Removed before it met the condition: what it waits on changed.
	s, a, b, lost = chainStore(t)
	set(t, s, a.ID, func(j *job) { j.State = "done" })
	if _, err := s.remove(a.ID, "", true); err != nil {
		t.Fatal(err)
	}
	if j := got(t, s, b.ID); !slices.Equal(*lost, []string{b.ID}) || j.Run.Approval != nil {
		t.Errorf("unmet: lost %v job %+v", *lost, j.Run)
	}
}

// The ledger drops no finished job a chained one still waits on, neither for
// its age nor for room; any other it drops as before.
func TestChainLedgerKeepsPredecessors(t *testing.T) {
	s, a, b, lost := chainStore(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	other, _ := s.create(job{Title: "old", State: "done"})
	set(t, s, a.ID, func(j *job) { j.State = "done" })
	now = now.Add(jobsDoneKeep + time.Hour)
	set(t, s, b.ID, func(*job) {})
	if _, ok := s.job(other.ID); ok {
		t.Error("the other old job stays")
	}
	if j := got(t, s, b.ID); !slices.Equal(j.After, []string{a.ID}) || !runApproved(j) {
		t.Errorf("after %v", j.After)
	}
	for i := 0; ; i++ {
		list, _ := s.jobs()
		if len(list) >= maxJobs {
			break
		}
		if _, err := s.create(job{Title: fmt.Sprint(i), State: "todo"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.create(job{Title: "one more", State: "todo"}); err == nil {
		t.Error("room made by dropping the job waited on")
	}
	if len(*lost) != 0 || !runApproved(got(t, s, b.ID)) {
		t.Errorf("unapproved: %v", *lost)
	}
}

func TestChainFormatAndCleared(t *testing.T) {
	s, a, b, _ := chainStore(t)
	v := func() string {
		raw, _ := os.ReadFile(filepath.Join(s.dir, jobsFile))
		return string(raw[:bytes.IndexByte(raw, ',')])
	}
	if v() != `{"v":5` {
		t.Errorf("chained: %s", v())
	}
	set(t, s, b.ID, func(j *job) { j.Run = nil })
	if v() != `{"v":4` {
		t.Errorf("checked: %s", v())
	}
	set(t, s, a.ID, func(j *job) { j.State = "done"; s.clear(j, &jobCleared{Head: shaA}); s.clear(j, nil) })
	j := got(t, s, a.ID)
	if v() != `{"v":5` || j.Cleared == nil || !slices.Contains(jobEventTextsOf(j, "check"), "the jobs waiting on it go on from "+shortSHA(shaA)) {
		t.Errorf("cleared: %s %+v", v(), j)
	}
	c := j.clone()
	if c.Cleared.Head = shaB; j.Cleared.Head != shaA {
		t.Error("clone shares cleared")
	}
	// No longer done: no longer let through.
	set(t, s, a.ID, func(j *job) { j.State = "active" })
	if got(t, s, a.ID).Cleared != nil {
		t.Error("still let through")
	}
}

// A job added to a full ledger takes the room of none it waits on.
func TestChainAddedToAFullLedger(t *testing.T) {
	s, a, b, _ := chainStore(t)
	set(t, s, a.ID, func(j *job) { j.State = "done" })
	if _, err := s.remove(b.ID, "", false); err != nil {
		t.Fatal(err)
	}
	for {
		if list, _ := s.jobs(); len(list) >= maxJobs {
			break
		}
		if _, err := s.create(job{Title: "x", State: "todo"}); err != nil {
			t.Fatal(err)
		}
	}
	next := job{Title: "b", State: "todo", After: []string{a.ID}, Run: chainRun(true)}
	if _, err := s.create(next); err != errTooManyJobs {
		t.Errorf("chained: %v", err)
	}
	next.Run = nil
	if j, err := s.create(next); err != nil || len(j.After) != 0 {
		t.Errorf("plain: %v %v", j.After, err)
	}
}

func TestChainRunInput(t *testing.T) {
	r, _, err := parseRunInput(json.RawMessage(`{"kind":"claude","branch":"x","afterCheck":true}`))
	if err != nil || !r.AfterCheck {
		t.Errorf("%+v %v", r, err)
	}
	if _, _, err := parseRunInput(json.RawMessage(`{"kind":"claude","afterCheck":true}`)); err == nil {
		t.Error("without a worktree")
	}
	jt, id := runTest(t)
	run := map[string]any{"kind": "claude", "branch": "fix/b", "afterCheck": true}
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "B", "workspace": "w1", "run": run}); code != http.StatusBadRequest || out["code"] != "run_invalid" {
		t.Errorf("no after = %d %v", code, out)
	}
	if code, out := jt.patch("socket", id, map[string]any{"run": run}); code != http.StatusBadRequest || out["code"] != "run_invalid" {
		t.Errorf("no after, changed = %d %v", code, out)
	}
	b := jt.create(map[string]any{"title": "B", "workspace": "w1", "prompt": "b", "after": []string{id}, "run": run})
	next := b["id"].(string)
	if !jt.stored(next).Run.AfterCheck {
		t.Error("not kept")
	}
	// Other jobs to wait on: the commits kept of those removed go. The run
	// may still be changed once it waits on none.
	set(t, jt.agent.jobs, next, func(j *job) { j.Run.AfterHeads = []string{shaA} })
	if code, out := jt.patch("socket", next, map[string]any{"after": []string{}}); code != http.StatusOK || jt.stored(next).Run.AfterHeads != nil {
		t.Errorf("other jobs = %d %v", code, out)
	}
	run["mode"] = "plan"
	if code, out := jt.patch("socket", next, map[string]any{"run": run}); code != http.StatusOK || jt.stored(next).Run.Mode != "plan" {
		t.Errorf("changed again = %d %v", code, out)
	}
}

// chainRoutes is a checkTest's repository, whose job (feat/job) a chained job
// waits on, both to be approved in a browser.
type chainRoutes struct {
	*checkTest
	next string
}

func newChainRoutes(t *testing.T) *chainRoutes {
	t.Helper()
	stubUnattended(t, true)
	ct := newCheckTest(t, nil)
	j, err := ct.agent.jobs.create(job{Title: "b", Prompt: "go on", State: "todo", Workspace: "w1", Repo: ct.repo, After: []string{ct.id},
		Run: &jobRun{Kind: "claude", Setup: runSetupNone, Worktree: &jobRunTree{Branch: "feat/next"}, Check: true, AfterCheck: true}})
	if err != nil {
		t.Fatal(err)
	}
	return &chainRoutes{checkTest: ct, next: j.ID}
}

// entryOf names job id as a page that shows every part of it does.
func (cr *chainRoutes) entryOf(id string) map[string]any {
	j := cr.stored(id)
	return map[string]any{"id": id, "updated": j.Updated.Format(time.RFC3339Nano), "digest": runDigest(j), "after": j.After,
		"shown": []string{"check", "afterCheck"}, "checkSum": cr.agent.setup.checkSum(cr.repo)}
}

func (cr *chainRoutes) approveAll(as string, entries ...map[string]any) (int, map[string]any) {
	return cr.do(as, http.MethodPost, "/api/mux/jobs/runs/approve", map[string]any{"jobs": entries})
}

// todo adds a checked job to do, waiting on after.
func (cr *chainRoutes) todo(title string, after ...string) string {
	cr.t.Helper()
	j, err := cr.agent.jobs.create(job{Title: title, Prompt: title, State: "todo", Workspace: "w1", Repo: cr.repo, After: after,
		Run: &jobRun{Kind: "claude", Setup: runSetupNone, Worktree: &jobRunTree{Branch: "feat/" + title}, Check: true, AfterCheck: len(after) > 0}})
	if err != nil {
		cr.t.Fatal(err)
	}
	return j.ID
}

func refusedCodes(out map[string]any) map[string]string {
	codes := map[string]string{}
	list, _ := out["jobs"].([]any)
	for _, e := range list {
		m := e.(map[string]any)
		codes[m["id"].(string)], _ = m["code"].(string)
	}
	return codes
}

func TestRunsApproveChain(t *testing.T) {
	cr := newChainRoutes(t)
	a := cr.todo("a")
	b := cr.todo("b", a)
	c := cr.todo("c", b)
	logs := captureLog(t)
	for _, as := range []string{"socket", "bridge", "bridge-full:socket", "bridge-full:basic", "bridge-full:none", "bridge-view:password", "view"} {
		if code, out := cr.approveAll(as, cr.entryOf(a)); code != http.StatusForbidden {
			t.Errorf("%s = %d %v", as, code, out)
		}
	}
	// One changed since: none is approved, and it says which.
	stale := cr.entryOf(b)
	stale["digest"] = "x"
	code, out := cr.approveAll("full", cr.entryOf(a), stale, cr.entryOf(c))
	if code != http.StatusConflict || out["code"] != "runs_refused" || len(refusedCodes(out)) != 1 || refusedCodes(out)[b] != "run_changed" {
		t.Errorf("stale = %d %v", code, out)
	}
	old := cr.entryOf(c)
	old["updated"] = "2020-01-01T00:00:00Z"
	if code, out := cr.approveAll("full", cr.entryOf(a), old); code != http.StatusConflict || refusedCodes(out)[c] != "run_changed" {
		t.Errorf("old = %d %v", code, out)
	}
	for _, id := range []string{a, b, c} {
		if cr.stored(id).Run.Approval != nil {
			t.Errorf("%s approved", id)
		}
	}
	// Nothing drained it yet: woken only by an approval.
	select {
	case <-cr.agent.dispatch.wakeCh:
	default:
	}
	code, out = cr.approveAll("full", cr.entryOf(a), cr.entryOf(b), cr.entryOf(c))
	if code != http.StatusOK || len(out["jobs"].([]any)) != 3 {
		t.Fatalf("approve = %d %v", code, out)
	}
	for _, id := range []string{a, b, c} {
		j := cr.stored(id)
		if !runApproved(j) || j.Run.Approval.CheckSum == "" || !sameJobs(j.Run.Approval.After, j.After) ||
			!strings.Contains(logs.String(), `job_run_approve job="`+id+`"`) {
			t.Errorf("%s: %+v", id, j.Run.Approval)
		}
	}
	if strings.Count(logs.String(), `batch="3"`) != 3 {
		t.Errorf("audit %s", logs)
	}
	select {
	case <-cr.agent.dispatch.wakeCh:
	default:
		t.Error("not woken")
	}
}

func TestRunsApproveRefusals(t *testing.T) {
	cr := newChainRoutes(t)
	a := cr.todo("a")
	b := cr.todo("b", a)
	many := make([]map[string]any, maxRunsApprove+1)
	for i := range many {
		many[i] = map[string]any{"id": jid(i), "updated": "x"}
	}
	noTime := cr.entryOf(a)
	noTime["updated"] = ""
	for name, list := range map[string][]map[string]any{"none": {}, "too many": many, "twice": {cr.entryOf(a), cr.entryOf(a)},
		"no time": {noTime}, "bad id": {{"id": "../x", "updated": "x"}}} {
		if code, out := cr.approveAll("full", list...); code != http.StatusBadRequest {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if code, _ := cr.do("full", http.MethodPost, "/api/mux/jobs/runs/approve", "{"); code != http.StatusBadRequest {
		t.Errorf("no JSON = %d", code)
	}
	if code, _ := cr.do("full", http.MethodGet, "/api/mux/jobs/runs/approve", nil); code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", code)
	}
	with := func(id, key string, v any) map[string]any { e := cr.entryOf(id); e[key] = v; return e }
	for want, e := range map[string]map[string]any{
		"job_not_found":  {"id": jid(1), "updated": "x"},
		"client_too_old": with(b, "shown", []string{"check"}),
		"run_changed":    with(b, "after", []string{}),
	} {
		if code, out := cr.approveAll("full", e); code != http.StatusConflict || refusedCodes(out)[e["id"].(string)] != want {
			t.Errorf("%s = %d %v", want, code, out)
		}
	}
	// The single route asks for the same.
	e := with(b, "shown", []string{"check"})
	if code, out := cr.runOp("full", b, "approve", e); code != http.StatusConflict || out["code"] != "client_too_old" {
		t.Errorf("single = %d %v", code, out)
	}
	if code, out := cr.runOp("full", b, "approve", cr.entryOf(b)); code != http.StatusOK || !runApproved(cr.stored(b)) {
		t.Errorf("single = %d %v", code, out)
	}
	// A job it waits on that is not checked never lets it start.
	c := cr.todo("c", a)
	set(t, cr.agent.jobs, a, func(j *job) { j.Run.Check = false })
	if code, out := cr.approveAll("full", cr.entryOf(c)); code != http.StatusConflict || refusedCodes(out)[c] != "chain_no_check" {
		t.Errorf("no check = %d %v", code, out)
	}
	for _, v := range cr.list() {
		if v["id"] == c && v["runView"].(map[string]any)["blocked"] != "chain_no_check" {
			t.Errorf("view %v", v["runView"])
		}
	}
	// Given an agent meanwhile, or no run at all.
	set(t, cr.agent.jobs, c, func(j *job) { j.Run = nil })
	bound := cr.job()
	for id, want := range map[string]string{c: "run_none", bound.ID: "run_bound"} {
		e := cr.entryOfAny(id)
		if want == "run_bound" {
			e = cr.entryOf(id)
		}
		if code, out := cr.approveAll("full", e); code != http.StatusConflict || refusedCodes(out)[id] != want {
			t.Errorf("%s = %d %v", want, code, out)
		}
	}
	list, _ := cr.agent.jobs.jobs()
	for _, j := range []job{{}, {State: "active", Run: &jobRun{}}} {
		if err := cr.agent.jobs.approveRun(list, &j, j, runApproval{}, "x"); err != errRunNone && err != errRunBound {
			t.Errorf("under the lock: %v", err)
		}
	}
	// A ledger a newer Termote wrote is not written.
	raw, _ := os.ReadFile(filepath.Join(cr.dir, jobsFile))
	os.WriteFile(filepath.Join(cr.dir, jobsFile), bytes.Replace(raw, []byte(`{"v":5`), []byte(`{"v":99`), 1), 0o600)
	if code, out := cr.approveAll("full", cr.entryOf(a)); code != http.StatusConflict || out["code"] == "runs_refused" {
		t.Errorf("newer ledger = %d %v", code, out)
	}
	cr.agent.jobs = nil
	if code, out := cr.approveAll("full", map[string]any{"id": a, "updated": "x"}); out["code"] != "jobs_unavailable" {
		t.Errorf("no ledger = %d %v", code, out)
	}
}

// entryOfAny is entryOf for a job that may have no run.
func (cr *chainRoutes) entryOfAny(id string) map[string]any {
	return map[string]any{"id": id, "updated": cr.stored(id).Updated.Format(time.RFC3339Nano), "digest": "x"}
}

// waitsOf is what the list says job id waits for.
func (cr *chainRoutes) waitsOf(id string) string {
	for _, v := range cr.list() {
		if v["id"] == id {
			b, _ := json.Marshal(v["autoWaits"])
			return string(b)
		}
	}
	return "no job"
}

// Done said by a command does not let the next job go on; the user does, in
// their browser, and the commit of the branch then is the one it starts at.
func TestChainLetThrough(t *testing.T) {
	cr := newChainRoutes(t)
	wait := func(reason string) string { return `[{"job":"` + cr.id + `","reason":"` + reason + `"}]` }
	cr.edit(func(j *job) { j.State, j.Check = "review", &jobCheck{State: checkFailed} })
	if w := cr.waitsOf(cr.next); w != wait(chainWaitCheckFailed) {
		t.Errorf("check failed: %s", w)
	}
	if code, out := cr.patch("socket", cr.id, map[string]any{"state": "done"}); code != http.StatusOK || cr.job().Cleared != nil {
		t.Fatalf("by a command = %d %v", code, out)
	}
	if w := cr.waitsOf(cr.next); w != wait(chainWaitCheckFailed) {
		t.Errorf("done by a command: %s", w)
	}
	for _, as := range []string{"bridge-full:socket", "bridge-full:basic"} {
		cr.patch(as, cr.id, map[string]any{"state": "done"})
		if cr.job().Cleared != nil {
			t.Errorf("%s let it through", as)
		}
	}
	// Work not committed: which commit is meant cannot be told.
	stray := filepath.Join(cr.wt, "stray")
	os.WriteFile(stray, []byte("x"), 0o600)
	if code, out := cr.patch("full", cr.id, map[string]any{"state": "done"}); code != http.StatusConflict || out["code"] != "chain_head_unread" {
		t.Errorf("not committed = %d %v", code, out)
	}
	os.Remove(stray)
	cr.commit("work")
	head, _ := cr.agent.treeHead(t.Context(), cr.wt)
	if code, out := cr.patch("full", cr.id, map[string]any{"state": "done", "updated": "2020-01-01T00:00:00Z"}); code != http.StatusConflict || out["code"] == "chain_head_unread" {
		t.Errorf("old = %d %v", code, out)
	}
	if code, out := cr.patch("full", cr.id, map[string]any{"state": "done"}); code != http.StatusOK {
		t.Fatalf("let through = %d %v", code, out)
	}
	if c := cr.job().Cleared; c == nil || c.Head != head || c.Repo != cr.repo || c.By == "" {
		t.Errorf("cleared %+v, want %s", c, head)
	}
	if w := cr.waitsOf(cr.next); w != "null" {
		t.Errorf("still waits: %s", w)
	}
}

func TestChainLetThroughRecordsOnlyWhenNeeded(t *testing.T) {
	cr := newChainRoutes(t)
	done := "done"
	req := func() *http.Request {
		r, _ := http.NewRequest(http.MethodPatch, "/", nil)
		return r.WithContext(withAuth(r.Context(), authInfo{Kind: authSession, Role: roleFull, SessionID: "s"}))
	}
	ask := func(id string) *jobCleared {
		in := jobInput{State: &done}
		if j, ok := cr.agent.jobs.job(id); ok {
			in.Updated = j.Updated.Format(time.RFC3339Nano)
		}
		c, _, err := cr.agent.clearedFor(req(), id, in)
		if err != nil {
			t.Errorf("%s: %v", id, err)
		}
		return c
	}
	head := headOf(t, cr.wt, "HEAD")
	cr.edit(func(j *job) { j.State, j.Agent, j.Check = "review", nil, &jobCheck{State: checkPassed, Head: head} })
	if ask(cr.id) != nil || ask("gone") != nil || ask(cr.next) != nil {
		t.Error("recorded for a passed check, no job, or one nothing waits on")
	}
	// A job without a worktree has no commit to start from.
	cr.edit(func(j *job) { j.Check, j.Worktree = nil, nil })
	if c := ask(cr.id); c == nil || c.Head != "" {
		t.Errorf("no worktree: %+v", c)
	}
}

func TestClearedHead(t *testing.T) {
	cr := newChainRoutes(t)
	j := cr.job()
	j.Check = &jobCheck{Made: []string{"built"}}
	os.WriteFile(filepath.Join(cr.wt, "built"), []byte("x"), 0o600)
	want, _ := cr.agent.treeHead(t.Context(), cr.wt)
	if sha, main, err := cr.agent.clearedHead(t.Context(), nil, j); err != nil || sha != want || main != cr.repo {
		t.Errorf("a file of the check's own: %s %s %v", sha, main, err)
	}
	other := j.clone()
	other.Worktree = &jobTree{Dir: cr.wt, Branch: "other"}
	if _, _, err := cr.agent.clearedHead(t.Context(), nil, other); err != errWorktreeChanged {
		t.Errorf("another branch: %v", err)
	}
	other.Worktree = &jobTree{Dir: cr.repo, Branch: "main"}
	if _, _, err := cr.agent.clearedHead(t.Context(), nil, other); err != errWorktreeChanged {
		t.Errorf("the main checkout: %v", err)
	}
	other.Worktree = &jobTree{Dir: filepath.Join(cr.wt, "gone"), Branch: "feat/job"}
	if _, _, err := cr.agent.clearedHead(t.Context(), nil, other); err != errWorktreeNotFound {
		t.Errorf("gone: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := cr.agent.clearedHead(ctx, nil, j); err == nil {
		t.Error("read though stopped")
	}
	cr.agent.files = nil
	if _, _, err := cr.agent.clearedHead(t.Context(), nil, j); err != errWorktreeUnsupported {
		t.Errorf("no files: %v", err)
	}
}

func headOf(t *testing.T, dir, rev string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", rev).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// commitOn adds a commit to a new branch made from base and returns it.
func commitOn(t *testing.T, repo, branch, base string) string {
	t.Helper()
	dir := filepath.Join(tempDirReal(t), "wt")
	gitIn(t, repo, "worktree", "add", "-q", "-b", branch, dir, base)
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", branch)
	sha := headOf(t, dir, "HEAD")
	gitIn(t, repo, "worktree", "remove", "--force", dir)
	return sha
}

func TestChainBase(t *testing.T) {
	cr := newChainRoutes(t)
	main := headOf(t, cr.repo, "main")
	a := commitOn(t, cr.repo, "a", "main")
	onA := commitOn(t, cr.repo, "a2", "a")
	b := commitOn(t, cr.repo, "b", "main")
	j := cr.stored(cr.next)
	h := func(id, sha string) chainHead { return chainHead{id, sha} }
	for name, c := range map[string]struct {
		base  string
		work  chainWork
		head  chainHead
		waits []autoWait
	}{
		"nothing":                 {"", chainWork{}, h("", main), nil},
		"in review":               {"", chainWork{review: h("A", a)}, h("A", a), nil},
		"in review, merged":       {"a2", chainWork{review: h("A", a)}, h("A", a), nil},
		"done, not merged":        {"", chainWork{done: []chainHead{h("A", a)}}, h("A", a), nil},
		"done, in the run's base": {"a2", chainWork{done: []chainHead{h("A", a)}}, h("", onA), nil},
		"one holds the other":     {"", chainWork{done: []chainHead{h("A", a), h("A2", onA)}}, h("A2", onA), nil},
		"two apart":               {"", chainWork{done: []chainHead{h("A", a), h("B", b)}}, chainHead{}, []autoWait{{"A", chainWaitMerge}, {"B", chainWaitMerge}}},
		"review apart from done":  {"", chainWork{review: h("A", a), done: []chainHead{h("B", b)}}, chainHead{}, []autoWait{{"B", chainWaitMerge}}},
		"review below done":       {"", chainWork{review: h("A", a), done: []chainHead{h("A2", onA)}}, chainHead{}, []autoWait{{"A2", chainWaitMerge}}},
		"review lacks a merged":   {"b", chainWork{review: h("A", a), done: []chainHead{h("B", b)}}, chainHead{}, []autoWait{{"A", chainWaitMerge}}},
		"done lacks a merged":     {"b", chainWork{done: []chainHead{h("A", a), h("B", b)}}, chainHead{}, []autoWait{{"A", chainWaitMerge}}},
		"gone":                    {"", chainWork{done: []chainHead{h("A", shaA)}}, h("A", shaA), nil},
		"no such base":            {"nope", chainWork{done: []chainHead{h("A", a)}}, h("A", a), nil},
	} {
		j.Run.Worktree.Base = c.base
		head, waits, err := cr.agent.chainBase(t.Context(), j, c.work)
		if err != nil || head != c.head || !slices.Equal(waits, c.waits) {
			t.Errorf("%s = %+v %v %v", name, head, waits, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := cr.agent.chainBase(ctx, j, chainWork{}); err == nil {
		t.Error("read though stopped")
	}
	j.Repo = t.TempDir()
	if _, _, err := cr.agent.chainBase(t.Context(), j, chainWork{}); err != errWorktreeNotGit {
		t.Errorf("no repository: %v", err)
	}
	cr.agent.files = nil
	if _, _, err := cr.agent.chainBase(t.Context(), j, chainWork{}); err != errWorktreeUnsupported {
		t.Errorf("no files: %v", err)
	}
}
