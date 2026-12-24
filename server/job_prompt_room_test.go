package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// longPrompt is one approved while the preamble was shorter: it no longer
// leaves room for it.
var longPrompt = strings.Repeat("p", runPromptMax+1)

// A job approved with a prompt that no longer leaves room for the preamble is
// not started, whatever its agent, and says why; its prompt is not cut.
func TestJobPromptOverRoomIsNotStarted(t *testing.T) {
	for _, kind := range []string{"claude", "codex", "opencode"} {
		jt := newRepoTest(t)
		stubUnattended(t, true)
		jt.agent.dispatch = newDispatcher(jt.dir)
		j := approvedJob(t, jt.agent.jobs, "a", "")
		set := func(prompt string) {
			t.Helper()
			if _, err := jt.agent.jobs.update(j.ID, "", func(j *job) error {
				j.Prompt, j.Run.Kind = prompt, kind
				j.Run.Approval.Digest = runDigest(*j)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		snap, _ := jt.agent.activity.lastSnapshot()
		set(longPrompt)
		if next, _, ok := jt.agent.nextDispatch(snap); ok {
			t.Fatalf("%s: started %s", kind, next.ID)
		}
		got := jt.stored(j.ID)
		if v := jt.agent.runViewOf(got); !v.Approved || v.Blocked != "prompt_too_long" {
			t.Errorf("%s: view %+v", kind, v)
		}
		if got.Prompt != longPrompt || got.State != "todo" || got.Agent != nil {
			t.Errorf("%s: %d characters, %s", kind, len(got.Prompt), got.State)
		}
		// One character less fits.
		set(longPrompt[1:])
		if next, _, ok := jt.agent.nextDispatch(snap); !ok || next.ID != j.ID {
			t.Errorf("%s: at the bound: %v %s", kind, ok, next.ID)
		}
	}
}

// A schedule saved with such a prompt makes a job that says why it does not
// start; the schedule can be turned off as it is, not on again, nor saved
// with another prompt as long.
func TestSchedulePromptOverRoom(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	if _, err := s.st.update(id, "", func(sc *schedule) error {
		sc.Prompt = longPrompt
		sc.Run.Approval.Digest = templateDigest(sc.template())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.round(utcAt(3, 0, 10))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 || jobs[0].Prompt != longPrompt {
		t.Fatalf("%d jobs", len(jobs))
	}
	if v := s.agent.runViewOf(jobs[0]); v.Blocked != "prompt_too_long" {
		t.Errorf("view %+v", v)
	}
	snap, _ := s.agent.activity.lastSnapshot()
	if _, _, ok := s.agent.nextDispatch(snap); ok {
		t.Error("started")
	}
	put := func(prompt string, enabled any) (int, any) {
		t.Helper()
		in := map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "prompt": prompt,
			"run":     map[string]any{"kind": "claude", "mode": "bypass", "branch": "deps", "base": "main"},
			"updated": s.sched(id).Updated.Format(time.RFC3339Nano)}
		if enabled != nil {
			in["enabled"] = enabled
		}
		code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, in)
		return code, out["code"]
	}
	if s.round(utcAt(27, 0, 10)); len(s.scheduleJobs(id)) != 1 || s.sched(id).Skipped != 1 {
		t.Error("a second job while the first waits")
	}
	if code, c := put(longPrompt, nil); code != http.StatusBadRequest || c != "prompt_too_long" {
		t.Errorf("saved on = %d %v", code, c)
	}
	if code, c := put(longPrompt, false); code != http.StatusOK || s.sched(id).Enabled || s.sched(id).Prompt != longPrompt {
		t.Errorf("off = %d %v", code, c)
	}
	if code, c := put("q"+longPrompt, false); c != "prompt_too_long" {
		t.Errorf("another long prompt = %d %v", code, c)
	}
	if code, c := put(longPrompt, true); c != "prompt_too_long" || s.sched(id).Enabled {
		t.Errorf("on again = %d %v", code, c)
	}
	if code, c := put(longPrompt[1:], true); code != http.StatusOK || !s.sched(id).Enabled {
		t.Errorf("shorter = %d %v", code, c)
	}
	// The job that could not start is over, and the next run makes another.
	if got := s.scheduleJobs(id); len(got) != 1 || got[0].State != "abandoned" || got[0].Prompt != longPrompt {
		t.Fatalf("the old job: %+v", got)
	}
	s.round(utcAt(51, 0, 10))
	got := s.scheduleJobs(id)
	if len(got) != 2 {
		t.Fatalf("%d jobs after the next run", len(got))
	}
	// One whose prompt fits stays when the schedule is saved.
	if code, c := put("shorter still", nil); code != http.StatusOK {
		t.Errorf("saved = %d %v", code, c)
	}
	for _, j := range s.scheduleJobs(id) {
		if fits := j.Prompt != longPrompt; fits != (j.State == "todo") {
			t.Errorf("%d characters: %s", len(j.Prompt), j.State)
		}
	}
}

// The ledger cannot be written: said in the log, the job left as it is.
func TestEndUnstartedJobUnsaved(t *testing.T) {
	jt := newRepoTest(t)
	j := approvedJob(t, jt.agent.jobs, "a", "")
	logs := captureLogs(t)
	// A directory in the place of the ledger, which no system reads as a file.
	jobsFile := filepath.Join(jt.dir, "jobs.json")
	if err := os.Remove(jobsFile); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(jobsFile, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if jt.agent.endUnstartedJob(j.ID, "why", errPromptTooLong.code) {
		t.Error("said to be ended")
	}
	if !strings.Contains(logs.String(), "jobs: end the job "+j.ID) || strings.Contains(logs.String(), "audit:") {
		t.Errorf("logs %q", logs)
	}
	if got := jt.stored(j.ID); got.State != "todo" {
		t.Errorf("the job is %s", got.State)
	}
}

// The same for a pull request trigger, whose variables count at their longest.
func TestPRTriggerPromptOverRoom(t *testing.T) {
	pt := newPRTriggerTest(t)
	id := pt.addTrigger(nil)["id"].(string)
	long := strings.Repeat("p", runPromptMax-prVarMaxLen("url")+1) + "{url}"
	if _, err := pt.st.updateTrigger(id, "", false, func(tr *prTrigger) error {
		tr.Prompt = long
		tr.Run.Approval.Digest = templateDigest(tr.template())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, out := pt.change(id, map[string]any{"prompt": long}); out["code"] != "prompt_too_long" {
		t.Errorf("saved on = %d %v", code, out)
	}
	if code, out := pt.change(id, map[string]any{"prompt": long, "enabled": false}); code != http.StatusOK || pt.viewTrigger(id)["enabled"] != false {
		t.Errorf("off = %d %v", code, out)
	}
	if code, out := pt.change(id, map[string]any{"prompt": "q" + long, "enabled": false}); out["code"] != "prompt_too_long" {
		t.Errorf("another long prompt = %d %v", code, out)
	}
	if code, out := pt.change(id, map[string]any{"prompt": long, "enabled": true}); out["code"] != "prompt_too_long" {
		t.Errorf("on again = %d %v", code, out)
	}
}
