package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// scheduleTest is a jobs test with repositories (w1 /src/app, w2
// /src/web), every kind startable, the schedules and a clock.
type scheduleTest struct {
	*jobsTest
	st     *scheduleStore
	clock  time.Time
	mu     sync.Mutex
	alerts []string
}

func newScheduleTest(t *testing.T) *scheduleTest {
	t.Helper()
	jt := newRepoTest(t)
	stubUnattended(t, true)
	jt.agent.dispatch = newDispatcher(jt.dir)
	st, err := newScheduleStore(jt.dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &scheduleTest{jobsTest: jt, st: st, clock: time.Date(2026, 12, 19, 2, 59, 30, 0, time.UTC)}
	st.now = func() time.Time { return s.clock }
	jt.agent.schedules = st
	jt.agent.runSources = map[string]runTemplateSource{scheduleSource: st}
	jt.agent.scheduleRun.notify = func(kind, id string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.alerts = append(s.alerts, kind+":"+id)
	}
	return s
}

func (s *scheduleTest) add(body map[string]any) map[string]any {
	s.t.Helper()
	in := map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1",
		"prompt": "update the dependencies", "run": map[string]any{"kind": "claude", "mode": "bypass", "branch": "deps", "base": "main"}}
	for k, v := range body {
		in[k] = v
	}
	code, out := s.do("full", http.MethodPost, schedulesRoute, in)
	if code != http.StatusOK {
		s.t.Fatalf("add = %d %v", code, out)
	}
	return out["schedule"].(map[string]any)
}

func (s *scheduleTest) round(at time.Time) {
	s.t.Helper()
	s.agent.scheduleRound(context.Background(), at)
}

// missedBody is a Run now or Skip of schedule id's missed run as it is now,
// as the Plan sends it.
func (s *scheduleTest) missedBody(id, action string) map[string]any {
	s.t.Helper()
	body := map[string]any{"action": action, "at": "2000-01-01T00:00:00Z", "count": 1}
	if m := s.sched(id).Missed; m != nil {
		body["at"], body["count"] = m.At.Format(time.RFC3339Nano), m.Count
	}
	return body
}

func (s *scheduleTest) sched(id string) schedule {
	s.t.Helper()
	sc, ok := s.st.get(id)
	if !ok {
		s.t.Fatalf("no schedule %s", id)
	}
	return sc
}

func (s *scheduleTest) scheduleJobs(id string) []job {
	list, _ := s.agent.jobs.jobs()
	return scheduleJobs(list, id)
}

func (s *scheduleTest) takeAlerts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.alerts
	s.alerts = nil
	return out
}

func utcAt(h, m, sec int) time.Time { return time.Date(2026, 12, 19, h, m, sec, 0, time.UTC) }

func TestScheduleRoutesPermissions(t *testing.T) {
	s := newScheduleTest(t)
	body := map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "go",
		"run": map[string]any{"kind": "claude"}}
	for _, as := range []string{"socket", "bridge", "bridge-full:none", "bridge-full:basic", "bridge-full:socket", "view"} {
		if code, out := s.do(as, http.MethodPost, schedulesRoute, body); code != http.StatusForbidden || as != "view" && out["code"] != "run_user_only" {
			t.Errorf("create as %s = %d %v", as, code, out)
		}
	}
	if code, _ := s.do("view", http.MethodGet, schedulesRoute, nil); code != http.StatusForbidden {
		t.Errorf("a view-only device read the schedules: %d", code)
	}
	// A proposal: the local socket only
	if code, out := s.do("full", http.MethodPost, scheduleProposalRoute, body); code != http.StatusForbidden || out["code"] != "cli_only" {
		t.Errorf("proposal from a browser = %d %v", code, out)
	}
	code, out := s.do("socket", http.MethodPost, scheduleProposalRoute, body)
	if code != http.StatusOK {
		t.Fatalf("proposal = %d %v", code, out)
	}
	pid := out["id"].(string)
	if got := s.takeAlerts(); !slices.Equal(got, []string{"schedule_proposed:"}) {
		t.Errorf("alerts %v", got)
	}
	// The CLI reads them; nothing is made from a proposal on its own
	code, out = s.do("socket", http.MethodGet, schedulesRoute, nil)
	props, _ := out["proposals"].([]any)
	if code != http.StatusOK || len(props) != 1 || props[0].(map[string]any)["repoLabel"] != "app" || out["canGrant"] != false {
		t.Fatalf("list = %d %v", code, out)
	}
	if s.round(utcAt(3, 0, 10)); len(s.scheduleJobs(pid)) != 0 {
		t.Error("a proposal made a job")
	}
	if list, _, _, _ := s.st.list(); len(list) != 0 {
		t.Error("a proposal made a schedule")
	}
	// Applying it in the PWA removes it and approves the schedule
	in := map[string]any{"proposal": pid}
	for k, v := range body {
		in[k] = v
	}
	code, out = s.do("full", http.MethodPost, schedulesRoute, in)
	if code != http.StatusOK {
		t.Fatalf("apply = %d %v", code, out)
	}
	v := out["schedule"].(map[string]any)
	if v["approved"] != true || v["workspace"] != "w1" || v["repoLabel"] != "app" || v["repo"] != nil {
		t.Errorf("view %v", v)
	}
	if _, props, _, _ := s.st.list(); len(props) != 0 {
		t.Error("the proposal stayed")
	}
	// The repository never comes from a request, and a workspace that is
	// not a repository's is refused
	if code, out := s.do("full", http.MethodPost, schedulesRoute, map[string]any{"title": "x", "cron": "* * * * *",
		"timezone": "UTC", "workspace": "nope", "prompt": "go", "run": map[string]any{"kind": "claude"}}); code != http.StatusConflict || out["code"] != "schedule_no_repo" {
		t.Errorf("no repo = %d %v", code, out)
	}
	code, out = s.do("full", http.MethodPost, schedulesRoute, map[string]any{"title": "x", "cron": "* * * * *",
		"timezone": "UTC", "workspace": "w1", "prompt": "go", "repo": "/etc", "run": map[string]any{"kind": "claude"}})
	if code != http.StatusOK {
		t.Fatalf("repo in the body = %d %v", code, out)
	}
	if sc := s.sched(out["schedule"].(map[string]any)["id"].(string)); sc.Repo != "/src/app" {
		t.Errorf("the repository came from the request: %q", sc.Repo)
	}
	// Dismissing a proposal
	_, out = s.do("socket", http.MethodPost, scheduleProposalRoute, body)
	pid = out["id"].(string)
	if code, _ := s.do("view", http.MethodDelete, scheduleProposalRoute+"/"+pid, nil); code != http.StatusForbidden {
		t.Errorf("view dismissed: %d", code)
	}
	if code, out := s.do("full", http.MethodDelete, scheduleProposalRoute+"/"+pid, nil); code != http.StatusOK {
		t.Errorf("dismiss = %d %v", code, out)
	}
	if code, out := s.do("full", http.MethodDelete, scheduleProposalRoute+"/"+pid, nil); code != http.StatusConflict || out["code"] != "proposal_gone" {
		t.Errorf("dismiss again = %d %v", code, out)
	}
}

func TestScheduleInputChecks(t *testing.T) {
	s := newScheduleTest(t)
	base := map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "go",
		"run": map[string]any{"kind": "claude"}}
	for name, c := range map[string]struct {
		k    string
		v    any
		code string
	}{
		"cron":       {"cron", "61 * * * *", "schedule_invalid"},
		"never":      {"cron", "0 0 30 2 *", "schedule_invalid"},
		"zone":       {"timezone", "Local", "schedule_invalid"},
		"title":      {"title", strings.Repeat("t", maxScheduleTitle+1), "schedule_invalid"},
		"prompt":     {"prompt", "", "run_prompt"},
		"shell":      {"prompt", "!rm -rf ~", "run_prompt"},
		"long":       {"prompt", strings.Repeat("p", runPromptMax+1), "prompt_too_long"},
		"no run":     {"run", nil, "schedule_invalid"},
		"approval":   {"run", map[string]any{"kind": "claude", "approval": map[string]any{}}, "run_invalid"},
		"review":     {"run", map[string]any{"kind": "claude", "postReview": "post"}, "run_invalid"},
		"check":      {"run", map[string]any{"kind": "claude", "branch": "x", "check": true}, "run_invalid"},
		"afterCheck": {"run", map[string]any{"kind": "claude", "branch": "x", "afterCheck": true}, "run_invalid"},
		"branch":     {"run", map[string]any{"kind": "claude", "branch": strings.Repeat("b", 250)}, ""},
		"keep":       {"keep", 51, "schedule_invalid"},
		"bad branch": {"run", map[string]any{"kind": "claude", "branch": "a..b"}, "run_invalid"},
	} {
		in := map[string]any{}
		for k, v := range base {
			in[k] = v
		}
		in[c.k] = c.v
		code, out := s.do("full", http.MethodPost, schedulesRoute, in)
		if code < 400 || c.code != "" && out["code"] != c.code {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
}

// A run due within the grace makes one job, approved by its schedule; the
// dispatcher's check derives it again.
func TestScheduleFires(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	s.round(utcAt(2, 59, 50))
	if len(s.scheduleJobs(id)) != 0 {
		t.Fatal("fired early")
	}
	s.round(utcAt(3, 1, 30))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("jobs %d", len(jobs))
	}
	j := jobs[0]
	if j.Title != "Nightly 2026-12-19 03:00" || j.Run.Worktree.Branch != "deps-20261219-0300" || j.Workspace != "w1" ||
		j.Repo != "/src/app" || j.State != "todo" || j.CreatedBy != "schedule:"+id {
		t.Errorf("job %+v %+v", j, j.Run)
	}
	if !s.agent.dispatchApproved(j) {
		t.Error("the job is not approved by its schedule")
	}
	sc := s.sched(id)
	if !sc.LastFire.Equal(utcAt(3, 0, 0)) || sc.PendingFire != nil || sc.Missed != nil {
		t.Errorf("schedule %+v", sc)
	}
	// The same run is never made twice; the next is tomorrow
	s.round(utcAt(3, 1, 50))
	if len(s.scheduleJobs(id)) != 1 {
		t.Error("fired twice")
	}
	if v := s.viewOf(id); v["next"] != "2026-12-20T03:00:00Z" || v["lastFire"] != "2026-12-19T03:00:00Z" || v["busy"] != true {
		t.Errorf("view %v", v)
	}
	// Changing the schedule's prompt leaves its waiting job unapproved
	in := map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "something else",
		"run": map[string]any{"kind": "claude", "mode": "bypass", "branch": "deps", "base": "main"}, "updated": sc.Updated.Format(time.RFC3339Nano)}
	for _, as := range []string{"socket", "view", "bridge"} {
		if code, _ := s.do(as, http.MethodPut, schedulesRoute+"/"+id, in); code != http.StatusForbidden {
			t.Errorf("%s changed it: %d", as, code)
		}
	}
	if code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, in); code != http.StatusOK {
		t.Fatalf("change = %d %v", code, out)
	}
	if s.agent.dispatchApproved(s.stored(j.ID)) {
		t.Error("approved after its schedule changed")
	}
	if code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, in); code != http.StatusConflict || out["code"] != "schedule_changed" {
		t.Errorf("stale updated = %d %v", code, out)
	}
}

func (s *scheduleTest) viewOf(id string) map[string]any {
	s.t.Helper()
	_, out := s.do("full", http.MethodGet, schedulesRoute, nil)
	for _, v := range out["schedules"].([]any) {
		if m := v.(map[string]any); m["id"] == id {
			return m
		}
	}
	s.t.Fatalf("no view of %s in %v", id, out)
	return nil
}

// The clock jumps 8 hours (the machine slept): one missed run for all of
// them, no job, an alert; then run or skip it.
func TestScheduleMissedAfterSleep(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(map[string]any{"cron": "0 * * * *"})["id"].(string)
	s.round(utcAt(10, 59, 0))
	if len(s.scheduleJobs(id)) != 0 {
		t.Fatal("a job for a missed run")
	}
	sc := s.sched(id)
	if sc.Missed == nil || !sc.Missed.At.Equal(utcAt(10, 0, 0)) || sc.Missed.Count != 8 || sc.Missed.Reason != missedLate ||
		!sc.LastFire.Equal(utcAt(10, 0, 0)) {
		t.Fatalf("missed %+v %+v", sc.Missed, sc)
	}
	if got := s.takeAlerts(); !slices.Equal(got, []string{"schedule_missed:" + id}) {
		t.Errorf("alerts %v", got)
	}
	// Another missed run folds into it
	s.round(utcAt(12, 30, 0))
	sc = s.sched(id)
	if sc.Missed.Count != 10 || !sc.Missed.At.Equal(utcAt(12, 0, 0)) {
		t.Errorf("folded %+v", sc.Missed)
	}
	// Run it: the CLI, a view-only device and another Termote's CLI cannot
	for _, as := range []string{"socket", "view", "bridge", "bridge-full:socket"} {
		if code, _ := s.do(as, http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run")); code != http.StatusForbidden {
			t.Errorf("%s ran it: %d", as, code)
		}
	}
	code, out := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run"))
	if code != http.StatusOK {
		t.Fatalf("run = %d %v", code, out)
	}
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 || jobs[0].ID != out["job"] || jobs[0].Run.Worktree.Branch != "deps-20261219-1200" || !s.agent.dispatchApproved(jobs[0]) {
		t.Fatalf("jobs %+v", jobs)
	}
	if sc := s.sched(id); sc.Missed != nil || sc.PendingFire != nil {
		t.Errorf("after run %+v", sc)
	}
	if code, out := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run")); code != http.StatusConflict || out["code"] != "schedule_no_missed" {
		t.Errorf("run again = %d %v", code, out)
	}
	// Skip: the write role is enough
	s.round(utcAt(15, 30, 0))
	if code, out := s.do("view", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "skip")); code != http.StatusForbidden {
		t.Errorf("view skipped = %d %v", code, out)
	}
	if code, out := s.do("socket", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "skip")); code != http.StatusOK {
		t.Errorf("skip = %d %v", code, out)
	}
	if sc := s.sched(id); sc.Missed != nil || len(s.scheduleJobs(id)) != 1 {
		t.Errorf("after skip %+v", sc)
	}
	if code, _ := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "later")); code != http.StatusBadRequest {
		t.Errorf("bad action = %d", code)
	}
}

// A server that stopped between recording a run and making its job makes
// that very job at its next start, once.
func TestSchedulePendingFire(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	const jobID = "00000000000000ab"
	if _, err := s.st.update(id, "", func(sc *schedule) error {
		sc.PendingFire = &schedulePending{At: utcAt(3, 0, 0), Job: jobID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Long after the grace: the run was decided on time
	s.round(utcAt(9, 0, 0))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 || jobs[0].ID != jobID {
		t.Fatalf("jobs %+v", jobs)
	}
	if sc := s.sched(id); sc.PendingFire != nil || !sc.LastFire.Equal(utcAt(3, 0, 0)) || sc.Missed != nil {
		t.Errorf("schedule %+v", sc)
	}
	// The job made, the record not: made again, no second job
	if _, err := s.st.update(id, "", func(sc *schedule) error {
		sc.PendingFire = &schedulePending{At: utcAt(3, 0, 0), Job: jobID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.round(utcAt(9, 0, 30))
	if jobs := s.scheduleJobs(id); len(jobs) != 1 {
		t.Errorf("jobs %d", len(jobs))
	}
}

// No workspace of the repository: the run waits within the grace, then is
// missed as repo_closed, never run in another repository.
func TestScheduleRepoClosed(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	web := repoGroup("w2", "/src/web")
	s.setGroups(web)
	s.snapshot()
	s.round(utcAt(3, 0, 10))
	if sc := s.sched(id); len(s.scheduleJobs(id)) != 0 || sc.Missed != nil || !sc.LastFire.IsZero() {
		t.Fatalf("within the grace %+v", sc)
	}
	s.round(utcAt(3, 2, 30))
	sc := s.sched(id)
	if len(s.scheduleJobs(id)) != 0 || sc.Missed == nil || sc.Missed.Reason != missedRepoClosed {
		t.Fatalf("missed %+v", sc.Missed)
	}
	if v := s.viewOf(id); v["workspace"] != nil {
		t.Errorf("view %v", v)
	}
	// Running it needs the repository open
	if code, out := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run")); code != http.StatusConflict || out["code"] != "schedule_repo_closed" {
		t.Errorf("run = %d %v", code, out)
	}
	// Turned off or given another time while it is closed: no workspace
	// named keeps its repository; naming another repository's takes that
	in := map[string]any{"title": "Nightly", "cron": "0 4 * * *", "timezone": "UTC", "workspace": "", "prompt": "update the dependencies",
		"run": map[string]any{"kind": "claude", "mode": "bypass", "branch": "deps", "base": "main"}, "enabled": false,
		"updated": s.sched(id).Updated.Format(time.RFC3339Nano)}
	prev := unattendedFor
	unattendedFor = func(Mux, string) unattended { return unattended{} }
	if code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, in); code != http.StatusOK {
		t.Fatalf("off = %d %v", code, out)
	}
	if sc := s.sched(id); sc.Repo != "/src/app" || sc.Enabled || sc.Cron != "0 4 * * *" {
		t.Errorf("off %+v", sc)
	}
	in["enabled"], in["updated"] = true, s.sched(id).Updated.Format(time.RFC3339Nano)
	if code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, in); out["code"] != "run_unsupported" {
		t.Errorf("on with a kind not started here = %d %v", code, out)
	}
	unattendedFor = prev
	in["workspace"] = "w2"
	if code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, in); code != http.StatusOK {
		t.Fatalf("move = %d %v", code, out)
	}
	if sc := s.sched(id); sc.Repo != "/src/web" || !sc.Enabled {
		t.Errorf("moved %+v", sc)
	}
}

// A proposal's form offers the workspace open on its repository now, not
// the id the agent gave.
func TestScheduleProposalFollowsRepository(t *testing.T) {
	s := newScheduleTest(t)
	body := map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "go",
		"run": map[string]any{"kind": "claude"}}
	if code, out := s.do("socket", http.MethodPost, scheduleProposalRoute, body); code != http.StatusOK {
		t.Fatalf("proposal = %d %v", code, out)
	}
	s.setGroups(repoGroup("w1", "/src/web"), repoGroup("w5", "/src/app"))
	s.snapshot()
	_, out := s.do("full", http.MethodGet, schedulesRoute, nil)
	p := out["proposals"].([]any)[0].(map[string]any)
	if p["workspace"] != "w5" || p["repoLabel"] != "app" || p["repo"] != nil {
		t.Errorf("proposal %v", p)
	}
	s.setGroups(repoGroup("w1", "/src/web"))
	s.snapshot()
	_, out = s.do("full", http.MethodGet, schedulesRoute, nil)
	if p := out["proposals"].([]any)[0].(map[string]any); p["workspace"] != "" {
		t.Errorf("closed proposal %v", p)
	}
}

// A run recorded before a restart whose repository is not open: it waits
// while the repositories may not be known yet, then is missed; it never
// takes the workspace id it saw before, which tmux may have given another
// repository.
func TestSchedulePendingRepoUnknown(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	if _, err := s.st.update(id, "", func(sc *schedule) error {
		sc.PendingFire = &schedulePending{At: utcAt(3, 0, 0), Job: "00000000000000ac"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.setGroups(repoGroup("w1", "/src/web"))
	s.snapshot()
	s.round(utcAt(9, 0, 0))
	if sc := s.sched(id); sc.PendingFire == nil || sc.Missed != nil || len(s.scheduleJobs(id)) != 0 {
		t.Fatalf("while starting %+v", sc)
	}
	if got := s.takeAlerts(); len(got) != 0 {
		t.Errorf("alerts %v", got)
	}
	s.round(utcAt(9, 2, 30))
	sc := s.sched(id)
	if sc.PendingFire != nil || sc.Missed == nil || sc.Missed.Reason != missedRepoClosed || !sc.LastFire.Equal(utcAt(3, 0, 0)) ||
		len(s.scheduleJobs(id)) != 0 {
		t.Fatalf("after %+v %+v", sc, sc.Missed)
	}
	if got := s.takeAlerts(); !slices.Equal(got, []string{"schedule_missed:" + id}) {
		t.Errorf("alerts %v", got)
	}
}

// Runs missed before one still on time are recorded as missed, whether the
// on-time one runs or is skipped.
func TestScheduleMissedBeforeOnTime(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(map[string]any{"cron": "0 * * * *"})["id"].(string)
	s.round(utcAt(3, 0, 10))
	first := s.scheduleJobs(id)
	if len(first) != 1 {
		t.Fatalf("jobs %d", len(first))
	}
	if code, out := s.patch("socket", first[0].ID, map[string]any{"state": "review"}); code != http.StatusOK {
		t.Fatalf("review = %d %v", code, out)
	}
	s.takeAlerts()
	// Off from 03:00 to 05:01: 05:00 runs, 04:00 was missed
	s.round(utcAt(5, 1, 0))
	sc := s.sched(id)
	if len(s.scheduleJobs(id)) != 2 || !sc.LastFire.Equal(utcAt(5, 0, 0)) || sc.Missed == nil || sc.Missed.Count != 1 ||
		!sc.Missed.At.Equal(utcAt(4, 0, 0)) || sc.Missed.Reason != missedLate {
		t.Fatalf("after %+v %+v", sc, sc.Missed)
	}
	if got := s.takeAlerts(); !slices.Equal(got, []string{"schedule_missed:" + id}) {
		t.Errorf("alerts %v", got)
	}
	// 05:00's job is to do: 07:00 is skipped, 06:00 folds into the missed
	s.round(utcAt(7, 1, 0))
	sc = s.sched(id)
	if len(s.scheduleJobs(id)) != 2 || sc.Skipped != 1 || sc.Missed.Count != 2 || !sc.Missed.At.Equal(utcAt(6, 0, 0)) {
		t.Fatalf("skipped %+v %+v", sc, sc.Missed)
	}
	if got := s.takeAlerts(); !slices.Equal(got, []string{"schedule_missed:" + id, "schedule_skipped:" + id}) {
		t.Errorf("alerts %v", got)
	}
}

// A schedule turned off while a round read it is not recorded as missed.
func TestScheduleMissedOff(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	sc := s.sched(id)
	if _, err := s.st.update(id, "", func(cur *schedule) error {
		cur.Enabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.agent.missRuns(sc, utcAt(3, 0, 0), 1, missedLate)
	s.agent.skipRun(sc, utcAt(3, 0, 0), time.Time{}, 1)
	if cur := s.sched(id); cur.Missed != nil || cur.Skipped != 0 || len(s.takeAlerts()) != 0 {
		t.Errorf("recorded %+v", cur)
	}
}

// After scheduleCountMost runs, the count stops but the latest run is still
// the last one due, found without going through every minute.
func TestScheduleDueRunsBounded(t *testing.T) {
	sc := schedule{Cron: "* * * * *", Timezone: "UTC", Since: utcAt(0, 0, 0)}
	now := utcAt(0, 0, 0).Add(366 * 24 * time.Hour).Add(30 * time.Second)
	start := time.Now()
	latest, prev, count, ok := dueRuns(sc, now)
	if !ok || count != scheduleCountMost || !latest.Equal(now.Truncate(time.Minute)) || !prev.Equal(latest.Add(-time.Minute)) {
		t.Errorf("dueRuns = %v %v %d", latest, prev, count)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

// tmux numbers its workspaces again: the schedule runs in its repository's
// workspace, whatever its id now.
func TestScheduleFollowsRepository(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(nil)["id"].(string)
	s.setGroups(repoGroup("$5", "/src/web"), repoGroup("$7", "/src/app"))
	warmRepos(t, s.jobsTest, 2)
	s.round(utcAt(3, 0, 10))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 || jobs[0].Workspace != "$7" || jobs[0].Repo != "/src/app" || !s.agent.dispatchApproved(jobs[0]) {
		t.Fatalf("jobs %+v", jobs)
	}
}

// A run due while one before is to do or under way is skipped, the first
// skip pushed; one in review does not count.
func TestScheduleOverlap(t *testing.T) {
	s := newScheduleTest(t)
	id := s.add(map[string]any{"cron": "0 * * * *"})["id"].(string)
	s.round(utcAt(3, 0, 10))
	first := s.scheduleJobs(id)
	if len(first) != 1 {
		t.Fatalf("jobs %d", len(first))
	}
	s.takeAlerts()
	s.round(utcAt(4, 0, 10))
	s.round(utcAt(5, 0, 10))
	if len(s.scheduleJobs(id)) != 1 {
		t.Fatal("ran beside the run before")
	}
	if got := s.takeAlerts(); !slices.Equal(got, []string{"schedule_skipped:" + id}) {
		t.Errorf("alerts %v", got)
	}
	if sc := s.sched(id); sc.Skipped != 2 || !sc.LastFire.Equal(utcAt(5, 0, 0)) {
		t.Errorf("schedule %+v", sc)
	}
	if code, out := s.patch("socket", first[0].ID, map[string]any{"state": "review"}); code != http.StatusOK {
		t.Fatalf("review = %d %v", code, out)
	}
	s.round(utcAt(6, 0, 10))
	if len(s.scheduleJobs(id)) != 2 || s.sched(id).Skipped != 0 {
		t.Error("a run in review blocked the next")
	}
	// Running a missed run while one is to do is refused
	s.round(utcAt(9, 30, 0))
	if code, out := s.do("full", http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run")); code != http.StatusConflict || out["code"] != "schedule_overlap" {
		t.Errorf("run = %d %v", code, out)
	}
}

// Off, a schedule makes nothing and owes nothing: turned on again, it counts
// from then.
func TestScheduleDisabled(t *testing.T) {
	s := newScheduleTest(t)
	v := s.add(map[string]any{"enabled": false})
	id := v["id"].(string)
	if v["next"] != nil {
		t.Errorf("an off schedule has a next run: %v", v)
	}
	s.round(utcAt(3, 0, 10))
	if len(s.scheduleJobs(id)) != 0 {
		t.Fatal("an off schedule ran")
	}
	s.clock = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	sc := s.sched(id)
	in := map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "update the dependencies",
		"run": map[string]any{"kind": "claude", "mode": "bypass", "branch": "deps", "base": "main"}, "enabled": true,
		"updated": sc.Updated.Format(time.RFC3339Nano)}
	if code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, in); code != http.StatusOK {
		t.Fatalf("on = %d %v", code, out)
	}
	s.round(time.Date(2026, 12, 21, 12, 0, 30, 0, time.UTC))
	if sc := s.sched(id); sc.Missed != nil || len(s.scheduleJobs(id)) != 0 {
		t.Errorf("owed runs from before: %+v", sc)
	}
	// Removing it keeps its jobs; a view-only device cannot
	sc = s.sched(id)
	path := schedulesRoute + "/" + id + "?updated=" + sc.Updated.Format(time.RFC3339Nano)
	if code, _ := s.do("view", http.MethodDelete, path, nil); code != http.StatusForbidden {
		t.Errorf("view removed it: %d", code)
	}
	if code, out := s.do("full", http.MethodDelete, path, nil); code != http.StatusOK {
		t.Errorf("remove = %d %v", code, out)
	}
	if _, ok := s.st.get(id); ok {
		t.Error("still there")
	}
}

// 50 nightly schedules whose jobs nobody starts for a month: each keeps one
// job to do, the ledger far from its limit.
func TestScheduleManyNights(t *testing.T) {
	s := newScheduleTest(t)
	for i := range maxSchedules {
		s.add(map[string]any{"title": "N" + string(rune('A'+i%26)) + string(rune('a'+i/26))})
	}
	if code, out := s.do("full", http.MethodPost, schedulesRoute, map[string]any{"title": "one more", "cron": "0 3 * * *",
		"timezone": "UTC", "workspace": "w1", "prompt": "go", "run": map[string]any{"kind": "claude"}}); code != http.StatusConflict || out["code"] != "too_many_schedules" {
		t.Errorf("51st = %d %v", code, out)
	}
	for d := range 5 {
		s.round(time.Date(2026, 12, 19+d, 3, 0, 10, 0, time.UTC))
	}
	list, _ := s.agent.jobs.jobs()
	if len(list) != maxSchedules {
		t.Errorf("jobs %d", len(list))
	}
}

func TestScheduleStoreFormat(t *testing.T) {
	dir := t.TempDir()
	st, err := newScheduleStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.change(func(f *scheduleFile) error {
		f.Schedules = append(f.Schedules, schedule{ID: "0000000000000001", Title: "A"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// A newer Termote's file is read, never written
	newer, _ := json.Marshal(scheduleFile{V: schedulesFormat + 1, Schedules: []schedule{{ID: "0000000000000002", Title: "B"}}})
	if err := os.WriteFile(filepath.Join(dir, schedulesFile), newer, 0o600); err != nil {
		t.Fatal(err)
	}
	list, _, ro, _ := st.list()
	if !ro || len(list) != 1 || list[0].Title != "B" {
		t.Errorf("newer %v %v", list, ro)
	}
	if err := st.change(func(*scheduleFile) error { return nil }); err != errSchedulesNewer {
		t.Errorf("wrote a newer file: %v", err)
	}
	// A corrupt file is an error, never overwritten
	if err := os.WriteFile(filepath.Join(dir, schedulesFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newScheduleStore(dir); err == nil {
		t.Error("opened a corrupt file")
	}
	if err := st.change(func(*scheduleFile) error { return nil }); err == nil {
		t.Error("wrote over a corrupt file")
	}
}

func TestSchedulePreview(t *testing.T) {
	s := newScheduleTest(t)
	code, out := s.do("full", http.MethodGet, schedulePreviewRoute+"?cron=*/5+*+*+*+*&timezone=Asia/Ho_Chi_Minh", nil)
	if next, _ := out["next"].([]any); code != http.StatusOK || len(next) != schedulePreviewCount || !strings.HasSuffix(next[0].(string), "+07:00") {
		t.Errorf("preview = %d %v", code, out)
	}
	if code, out := s.do("full", http.MethodGet, schedulePreviewRoute+"?cron=x&timezone=UTC", nil); code != http.StatusBadRequest || out["code"] != "schedule_invalid" {
		t.Errorf("bad = %d %v", code, out)
	}
	if code, _ := s.do("view", http.MethodGet, schedulePreviewRoute+"?cron=*+*+*+*+*&timezone=UTC", nil); code != http.StatusForbidden {
		t.Errorf("view = %d", code)
	}
}

// A schedule's job is titled with its run's time in the schedule's zone.
func TestDeriveScheduleJob(t *testing.T) {
	loc, _ := loadScheduleZone("Asia/Ho_Chi_Minh")
	at := time.Date(2026, 12, 19, 3, 0, 0, 0, loc)
	tpl := runTemplate{Rule: scheduleRule, Title: "Nightly", Prompt: "p", Repo: "/src/app", Run: jobRun{Kind: "claude", Worktree: &jobRunTree{Branch: "deps"}}}
	j := deriveJob(tpl, runParams{At: at, Suffix: at.Format(scheduleBranchTime)})
	if j.Title != "Nightly 2026-12-19 03:00" || j.Run.Worktree.Branch != "deps-20261219-0300" {
		t.Errorf("job %+v %+v", j, j.Run)
	}
	// Through the ledger's JSON the time keeps its offset, so the job
	// derives the same
	b, _ := json.Marshal(runParams{At: at})
	var p runParams
	json.Unmarshal(b, &p)
	if again := deriveJob(tpl, p); again.Title != j.Title {
		t.Errorf("after JSON: %q", again.Title)
	}
	if deriveJob(tpl, runParams{}).Title != "Nightly" {
		t.Error("a template's own job is titled with a time")
	}
}

// A view-only read (a device that only watches, or another Termote's poll of
// this one every few seconds) is answered without the panes' folders, and
// leaves them to everyone else: the schedule's repository is still known.
func TestScheduleEditAfterViewOnlyRead(t *testing.T) {
	s := newScheduleTest(t)
	sc := s.add(nil)
	for _, path := range []string{"/api/mux/snapshot", "/api/mux/snapshot?peek=1"} {
		code, out := s.do("view", http.MethodGet, path, nil)
		if b, _ := json.Marshal(out); code != http.StatusOK || !strings.Contains(string(b), `"w1"`) || strings.Contains(string(b), "/src/app") {
			t.Fatalf("%s = %d %s", path, code, b)
		}
		code, out = s.do("full", http.MethodPut, schedulesRoute+"/"+sc["id"].(string), map[string]any{"title": "Nightly",
			"cron": "30 4 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "update the dependencies",
			"run": map[string]any{"kind": "claude", "mode": "plan"}, "updated": sc["updated"]})
		if code != http.StatusOK {
			t.Fatalf("edit after %s = %d %v", path, code, out)
		}
		sc = out["schedule"].(map[string]any)
	}
}

// An agent's schedule holds nothing its reader does not see, since saving it
// approves what the form shows: it is refused, and nothing is kept.
func TestScheduleProposalHiddenText(t *testing.T) {
	s := newScheduleTest(t)
	body := func(prompt string) map[string]any {
		return map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": prompt,
			"run": map[string]any{"kind": "claude"}}
	}
	for name, hidden := range map[string]string{
		"tags":       "\U000e0041\U000e0042",
		"zero width": "\u200b",
		"bidi":       "\u202e",
		"selectors":  "\ufe01",
		"joiners":    "\u200d\u200c",
	} {
		in := body("update deps" + hidden + " now")
		for _, as := range []string{"socket", "bridge-full:socket"} {
			if code, out := s.do(as, http.MethodPost, scheduleProposalRoute, in); code != http.StatusBadRequest || out["code"] != "schedule_proposal_hidden" {
				t.Errorf("%s from %s = %d %v", name, as, code, out)
			}
		}
	}
	if _, props, _, err := s.agent.schedules.list(); err != nil || len(props) != 0 || len(s.takeAlerts()) != 0 {
		t.Errorf("kept %+v %v", props, err)
	}
	// Emoji and the scripts that need a joiner stay.
	in := body("cập nhật \u2764\ufe0f\u200d\U0001f525 \u0645\u200c\u0634")
	if code, out := s.do("socket", http.MethodPost, scheduleProposalRoute, in); code != http.StatusOK {
		t.Errorf("ordinary text = %d %v", code, out)
	}
}
