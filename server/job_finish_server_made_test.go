package main

import (
	"net/http"
	"testing"
	"time"
)

// serverMadeJob makes ft's job one a schedule made and Termote started.
func serverMadeJob(ft *finishTest, source string) {
	ft.set(func(j *job) {
		j.CreatedBy, j.StartedBy = source+":0123456789abcdef", startedByDispatcher
		j.Run = &jobRun{Kind: "claude", ApprovedFrom: &jobRunSource{Source: source, ID: "0123456789abcdef"}}
	})
}

// A job a schedule or a trigger made is finished from the orchestrator's
// pane after the user's yes, as one it made, with every check kept.
func TestJobFinishServerMade(t *testing.T) {
	for _, source := range []string{scheduleSource, prTriggerSource} {
		ft := newFinishTest(t, false)
		serverMadeJob(ft, source)
		code, out := ft.finish(map[string]any{"close": true})
		if code != http.StatusOK || out["closed"] != true {
			t.Fatalf("%s: finish = %d %v", source, code, out)
		}
		if j := ft.job(); j.State != "done" {
			t.Errorf("%s: job %+v", source, j)
		}
	}
}

func TestJobFinishServerMadeRefused(t *testing.T) {
	ft := newFinishTest(t, false)
	serverMadeJob(ft, prTriggerSource)
	// Still active: the checks of every finish hold.
	ft.set(func(j *job) { j.State = "active" })
	ft.refused("active", map[string]any{"close": true}, http.StatusConflict, "finish_job_active")
	ft.set(func(j *job) { j.State = "review" })
	// An open question of the job's (asked by its own agent).
	q := ask{Text: "Merge?", Job: ft.id, CreatedBy: "w1:pa", State: askOpen}
	if a := ft.job().Agent; a != nil {
		q.Agent = *a
	}
	ask, err := ft.agent.jobs.addAsk(q, "")
	if err != nil {
		t.Fatal(err)
	}
	ft.refused("open ask", map[string]any{"close": true}, http.StatusConflict, "finish_open_ask")
	if _, err := ft.agent.jobs.closeAsk(ask.ID, "w1:pa", ""); err != nil {
		t.Fatal(err)
	}
	// From the pane of its own agent.
	ft.set(func(j *job) { j.Agent.Key = "w1:self" })
	ft.refused("its own agent", map[string]any{"close": true}, http.StatusForbidden, "finish_from_job_agent")
	ft.set(func(j *job) { j.Agent.Key = "w1:pa" })
	// From the pane of the agent of another such job not finished.
	var other job
	other, err = ft.agent.jobs.create(job{Title: "other", State: "active", CreatedBy: "schedule:fedcba9876543210",
		StartedBy: startedByDispatcher, Agent: &jobAgent{Key: "w1:self", PaneID: "w1:self", Kind: "claude"},
		Run: &jobRun{Kind: "claude", ApprovedFrom: &jobRunSource{Source: scheduleSource, ID: "fedcba9876543210"}}})
	if err != nil {
		t.Fatal(err)
	}
	ft.refused("another job's agent", map[string]any{"close": true}, http.StatusForbidden, "finish_from_job_agent")
	ft.agent.jobs.update(other.ID, "", func(j *job) error { j.State = "done"; return nil })
	// An origin key here keeps its own rule.
	ft.refused("origin key", map[string]any{"close": true, "by": testOrigin}, http.StatusForbidden, "finish_not_mine")
	// Over the bridge: refused as before.
	body := map[string]any{"updated": ft.job().Updated.Format(time.RFC3339Nano), "by": testOrigin, "close": true}
	if code, out := ft.do("bridge-full:socket", http.MethodPost, "/api/mux/jobs/"+ft.id+"/finish", body); code != http.StatusForbidden || out["code"] != "finish_not_mine" {
		t.Errorf("bridge = %d %v", code, out)
	}
	// A job made by a pane that names a template's creator, without the
	// run a template gives, is no server-made job.
	ft.set(func(j *job) { j.Run.ApprovedFrom = nil })
	ft.refused("no template", map[string]any{"close": true}, http.StatusForbidden, "finish_not_mine")
	// Started again by another pane: that pane's.
	serverMadeJob(ft, scheduleSource)
	ft.set(func(j *job) { j.StartedBy = "w1:other" })
	ft.refused("started by a pane", map[string]any{"close": true}, http.StatusForbidden, "finish_not_mine")
}

// The pane that changes a job's state over the local socket is kept in its
// history; a browser or an origin key names none.
func TestJobStateChangedBy(t *testing.T) {
	ft := newFinishTest(t, false)
	serverMadeJob(ft, scheduleSource)
	ft.set(func(j *job) { j.State = "active" })
	if code, out := ft.patch("socket", ft.id, map[string]any{"state": "review", "changedBy": "w1:self"}); code != http.StatusOK {
		t.Fatalf("patch = %d %v", code, out)
	}
	if e := lastEvent(ft.job()); e.Kind != "state" || e.Text != "review" || e.By != "w1:self" {
		t.Errorf("event %+v", e)
	}
	for _, by := range []string{testOrigin, "\u200b" + testOrigin, " " + testOrigin} {
		ft.patch("socket", ft.id, map[string]any{"state": "active", "changedBy": by})
		if e := lastEvent(ft.job()); e.Text != "active" || e.By != "" {
			t.Errorf("origin key %q kept: %+v", by, e)
		}
		ft.patch("socket", ft.id, map[string]any{"state": "review"})
	}
	ft.patch("full", ft.id, map[string]any{"state": "review", "changedBy": "w1:self"})
	if e := lastEvent(ft.job()); e.Text != "review" || e.By != "" {
		t.Errorf("browser named a pane: %+v", e)
	}
}
