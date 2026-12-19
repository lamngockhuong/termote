package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Run now and Skip name the missed entry the user saw: one the runner
// changed since is refused, and a run Run now still has to make is not
// skipped.
func TestScheduleMissedSeen(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(map[string]any{"cron": "0 * * * *"})["id"].(string)
	s.round(utcAt(10, 59, 0))
	seen := s.missedBody(id, "skip")
	// Another miss folds in before the user's action arrives
	s.round(utcAt(12, 30, 0))
	for _, action := range []string{"skip", "run"} {
		seen["action"] = action
		if code, out := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", seen); code != http.StatusConflict || out["code"] != "schedule_changed" {
			t.Errorf("%s of a changed entry = %d %v", action, code, out)
		}
	}
	if code, out := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", map[string]any{"action": "skip"}); code != http.StatusBadRequest {
		t.Errorf("no entry named = %d %v", code, out)
	}
	if s.sched(id).Missed == nil || len(s.scheduleJobs(id)) != 0 {
		t.Fatal("a refused action changed the schedule")
	}
	// Run now recorded its run, the ledger busy: Skip waits for it
	if _, err := s.st.update(id, "", func(sc *schedule) error {
		sc.PendingFire = &schedulePending{At: sc.Missed.At, Job: "00000000000000cd", Missed: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, out := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "skip")); code != http.StatusConflict || out["code"] != "schedule_run_pending" {
		t.Errorf("skip while pending = %d %v", code, out)
	}
	s.round(utcAt(12, 31, 0))
	if sc := s.sched(id); sc.Missed != nil || sc.PendingFire != nil || len(s.scheduleJobs(id)) != 1 {
		t.Errorf("after the round %+v", sc)
	}
}

// A job made before a restart, its run not recorded yet, is that run's
// even when its repository is closed now: no missed run for it.
func TestSchedulePendingJobMadeRepoClosed(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	s.round(utcAt(3, 0, 10))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("jobs %d", len(jobs))
	}
	if _, err := s.st.update(id, "", func(sc *schedule) error {
		sc.PendingFire = &schedulePending{At: utcAt(3, 0, 0), Job: jobs[0].ID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.setGroups(repoGroup("w2", "/src/web"))
	s.snapshot()
	s.round(utcAt(3, 30, 0))
	if sc := s.sched(id); sc.PendingFire != nil || sc.Missed != nil {
		t.Errorf("schedule %+v", sc)
	}
	if got := s.takeAlerts(); len(got) != 0 {
		t.Errorf("alerts %v", got)
	}
}

// A job of a schedule stays its own when its run is taken away: it still
// holds the next run back.
func TestScheduleJobWithoutRun(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	s.round(utcAt(3, 0, 10))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("jobs %d", len(jobs))
	}
	if err := s.agent.jobs.change(func(list []job) ([]job, error) {
		for i := range list {
			if list[i].ID == jobs[0].ID {
				list[i].Run = nil
			}
		}
		return list, nil
	}); err != nil {
		t.Fatal(err)
	}
	if jobs := s.scheduleJobs(id); len(jobs) != 1 {
		t.Fatalf("its job left the schedule: %d", len(jobs))
	}
	s.clock = time.Date(2026, 12, 20, 3, 0, 10, 0, time.UTC)
	s.agent.scheduleRound(t.Context(), s.clock)
	if jobs := s.scheduleJobs(id); len(jobs) != 1 || s.sched(id).Skipped != 1 {
		t.Errorf("the next run did not wait: %d jobs, %+v", len(jobs), s.sched(id))
	}
	// The CLI cannot make a job that passes for a schedule's
	code, out := s.do("socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "x", "createdBy": "schedule:" + id})
	if code != http.StatusCreated {
		t.Fatalf("add = %d %v", code, out)
	}
	if j := out["job"].(map[string]any); j["createdBy"] == "schedule:"+id {
		t.Errorf("createdBy %v", j["createdBy"])
	}
}

// Past the counted runs, the run before the latest is the one just before
// it, not the last one counted.
func TestScheduleDueRunsPrevious(t *testing.T) {
	sc := schedule{Cron: "0 * * * *", Timezone: "UTC", Since: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)}
	latest, prev, _, ok := dueRuns(sc, utcAt(3, 0, 10))
	if !ok || !latest.Equal(utcAt(3, 0, 0)) || !prev.Equal(utcAt(2, 0, 0)) {
		t.Errorf("dueRuns = %v %v", latest, prev)
	}
}

func TestScheduleInputEdges(t *testing.T) {
	s := newScheduleTest(t)
	// A blank prompt is none
	in := map[string]any{"title": "x", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "  \t ",
		"run": map[string]any{"kind": "claude"}}
	if code, out := s.do("full", http.MethodPost, schedulesRoute, in); out["code"] != "run_prompt" {
		t.Errorf("blank prompt = %d %v", code, out)
	}
	// A proposal makes one schedule, saved from two tabs or not
	in["prompt"] = "go"
	_, out := s.do("socket", http.MethodPost, scheduleProposalRoute, in)
	pid := out["id"].(string)
	in["proposal"] = pid
	if code, out := s.do("full", http.MethodPost, schedulesRoute, in); code != http.StatusOK {
		t.Fatalf("apply = %d %v", code, out)
	}
	if code, out := s.do("full", http.MethodPost, schedulesRoute, in); code != http.StatusConflict || out["code"] != "proposal_gone" {
		t.Errorf("apply again = %d %v", code, out)
	}
	if list, _, _, _ := s.st.list(); len(list) != 1 {
		t.Errorf("%d schedules", len(list))
	}
	// A schedule kept off may be changed while its agent is not one this
	// server starts, enabled left out
	id := s.add(map[string]any{"enabled": false})["id"].(string)
	prev := unattendedFor
	unattendedFor = func(Mux, string) unattended { return unattended{} }
	defer func() { unattendedFor = prev }()
	put := map[string]any{"title": "Renamed", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "go",
		"run": map[string]any{"kind": "claude"}, "updated": s.sched(id).Updated.Format(time.RFC3339Nano)}
	if code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, put); code != http.StatusOK {
		t.Errorf("rename off = %d %v", code, out)
	}
	if sc := s.sched(id); sc.Enabled || sc.Title != "Renamed" {
		t.Errorf("schedule %+v", sc)
	}
}

// A schedules.json that cannot be read is an error to the list, not none.
func TestScheduleListUnreadable(t *testing.T) {
	s := newScheduleTest(t)
	s.add(nil)
	if err := os.WriteFile(filepath.Join(s.dir, schedulesFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := s.do("full", http.MethodGet, schedulesRoute, nil); code != http.StatusInternalServerError || out["code"] != "schedules_unreadable" {
		t.Errorf("list = %d %v", code, out)
	}
}

// A staging file another server is about to rename stays while it holds
// the lock.
func TestRemoveStatePartsLocked(t *testing.T) {
	dir := t.TempDir()
	part := filepath.Join(dir, ".schedules-0123456789abcdef.part")
	if err := os.WriteFile(part, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockStateFile(filepath.Join(dir, schedulesLock), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	removeStatePartsLocked(dir, schedulesLock, 50*time.Millisecond, schedulePartRe)
	if _, err := os.Stat(part); err != nil {
		t.Errorf("removed under another's lock: %v", err)
	}
	unlock()
	removeStatePartsLocked(dir, schedulesLock, time.Second, schedulePartRe)
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Errorf("kept: %v", err)
	}
}
