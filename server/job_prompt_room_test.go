package main

import (
	"log"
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

// overRoomSchedule is a schedule whose run at 3:00 made a job with a prompt
// too long for the preamble, which waits to start.
func overRoomSchedule(t *testing.T) (*scheduleTest, string) {
	t.Helper()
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
	if jobs := s.scheduleJobs(id); len(jobs) != 1 || !runOverRoom(jobs[0]) || jobs[0].State != "todo" {
		t.Fatalf("jobs %+v", jobs)
	}
	return s, id
}

// shortenSchedule saves schedule id with a prompt that fits, while the ledger
// is locked by another process: its old job cannot be ended then, which is
// logged, and does not show the schedule as busy.
func shortenSchedule(s *scheduleTest, id string) {
	s.t.Helper()
	defer s.lockLedger()()
	if s.viewOf(id)["busy"] != true {
		s.t.Error("not busy while its own prompt is too long")
	}
	logs := captureLogs(s.t)
	code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, map[string]any{"title": "Nightly", "cron": "0 3 * * *",
		"timezone": "UTC", "prompt": "shorter", "run": map[string]any{"kind": "claude", "mode": "bypass", "branch": "deps", "base": "main"},
		"updated": s.sched(id).Updated.Format(time.RFC3339Nano)})
	if code != http.StatusOK {
		s.t.Fatalf("saved = %d %v", code, out)
	}
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 || jobs[0].State != "todo" {
		s.t.Fatalf("ended while the ledger was locked: %+v", jobs)
	}
	if !strings.Contains(logs.String(), "jobs: end the job "+jobs[0].ID) {
		s.t.Errorf("the failed write is not logged: %q", logs)
	}
	if v := out["schedule"].(map[string]any); v["busy"] != nil || s.viewOf(id)["busy"] != nil {
		s.t.Errorf("busy for a job that never starts: %v", v)
	}
}

// The ledger was locked when the schedule was saved: its next run ends the
// job that could not start, rather than be skipped for it.
func TestScheduleRunEndsJobOverRoom(t *testing.T) {
	s, id := overRoomSchedule(t)
	shortenSchedule(s, id)
	s.round(utcAt(27, 0, 10))
	states := map[string]string{}
	for _, j := range s.scheduleJobs(id) {
		states[j.Prompt] = j.State
	}
	if len(states) != 2 || states[longPrompt] != "abandoned" || states["shorter"] != "todo" || s.sched(id).Skipped != 0 {
		t.Errorf("%d jobs, the old one %s, the new one %s, skipped %d", len(states), states[longPrompt], states["shorter"], s.sched(id).Skipped)
	}
	if s.viewOf(id)["busy"] != true {
		t.Error("not busy with the new job to do")
	}
}

// lockLedger locks the job ledger as another process would, until the func it
// returns is called.
func (s *scheduleTest) lockLedger() func() {
	s.t.Helper()
	old := jobsLockWait
	jobsLockWait = 50 * time.Millisecond
	unlock, err := lockStateFile(filepath.Join(s.dir, jobsLock), 0)
	if err != nil {
		s.t.Fatal(err)
	}
	return func() { unlock(); jobsLockWait = old }
}

// The ledger is locked at the next run as well: the run waits, and a round
// within the grace ends the old job and makes the new one.
func TestScheduleRunWaitsWhileLedgerIsLocked(t *testing.T) {
	s, id := overRoomSchedule(t)
	shortenSchedule(s, id)
	unlock := s.lockLedger()
	s.round(utcAt(27, 0, 10))
	unlock()
	if sc := s.sched(id); sc.Skipped != 0 || sc.Missed != nil || !sc.LastFire.Equal(utcAt(3, 0, 0)) || len(s.scheduleJobs(id)) != 1 {
		t.Errorf("the run did not wait: %+v, %d jobs", sc, len(s.scheduleJobs(id)))
	}
	s.round(utcAt(27, 0, 40))
	if sc := s.sched(id); sc.Skipped != 0 || sc.Missed != nil || !sc.LastFire.Equal(utcAt(27, 0, 0)) || len(s.scheduleJobs(id)) != 2 {
		t.Errorf("then %+v, %d jobs", sc, len(s.scheduleJobs(id)))
	}
}

// Locked past the grace: the run is missed, which the user is told, and Run
// now says that the ledger is busy for as long as it is.
func TestScheduleRunMissedWhileLedgerIsLocked(t *testing.T) {
	s, id := overRoomSchedule(t)
	shortenSchedule(s, id)
	unlock := s.lockLedger()
	s.round(utcAt(27, 0, 10))
	s.round(utcAt(27, 1, 40))
	s.round(utcAt(27, 2, 10))
	sc := s.sched(id)
	if sc.Missed == nil || sc.Missed.Reason != missedFailed || sc.Missed.Count != 1 || !sc.Missed.At.Equal(utcAt(27, 0, 0)) || sc.Skipped != 0 {
		t.Fatalf("missed %+v, skipped %d", sc.Missed, sc.Skipped)
	}
	run := func() (int, map[string]any) {
		return s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run"))
	}
	if code, out := run(); code != http.StatusServiceUnavailable || out["code"] != errJobsBusy.code {
		t.Errorf("run now while locked = %d %v", code, out)
	}
	unlock()
	if code, out := run(); code != http.StatusOK || len(s.scheduleJobs(id)) != 2 {
		t.Errorf("run now = %d %v", code, out)
	}
}

// Run now of a missed run does the same.
func TestScheduleRunNowEndsJobOverRoom(t *testing.T) {
	s, id := overRoomSchedule(t)
	shortenSchedule(s, id)
	if _, err := s.st.update(id, "", func(sc *schedule) error {
		sc.Missed = &scheduleMissed{At: utcAt(4, 0, 0), Count: 1, Reason: missedLate}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, out := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run")); code != http.StatusOK {
		t.Errorf("run now = %d %v", code, out)
	}
	if got := s.scheduleJobs(id); len(got) != 2 {
		t.Errorf("%d jobs", len(got))
	}
}

// onLog calls do once, when a line with want is logged.
type onLog struct {
	want string
	do   func()
}

func (l *onLog) Write(b []byte) (int, error) {
	if do := l.do; do != nil && strings.Contains(string(b), l.want) {
		l.do = nil
		do()
	}
	return len(b), nil
}

// A job whose prompt was made to fit after the jobs were read is not ended.
func TestEndOverRoomJobsReadsThePromptAgain(t *testing.T) {
	s, id := overRoomSchedule(t)
	list := s.scheduleJobs(id)
	first := list[0].ID
	if err := s.agent.jobs.change(func(jobs []job) ([]job, error) {
		again := jobs[0].clone()
		again.ID = strings.Repeat("a", jobIDLen)
		return append(jobs, again), nil
	}); err != nil {
		t.Fatal(err)
	}
	// Once the first of the two is ended, the other gets a shorter prompt.
	shortened := ""
	log.SetOutput(&onLog{want: "job_dispatch_failed", do: func() {
		for _, j := range s.scheduleJobs(id) {
			if j.State == "todo" {
				shortened = j.ID
				if _, err := s.agent.jobs.update(j.ID, "", func(j *job) error { j.Prompt = "fits"; return nil }); err != nil {
					t.Error(err)
				}
			}
		}
	}})
	defer log.SetOutput(os.Stderr)
	s.agent.endOverRoomJobs(id)
	if shortened == "" {
		t.Fatalf("neither job ended (the first is %s)", first)
	}
	if got := s.stored(shortened); got.State != "todo" || got.Prompt != "fits" {
		t.Errorf("the job that fits is %s", got.State)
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
	if jt.agent.endUnstartedJob(j.ID, "why", errPromptTooLong.code, nil) {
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
