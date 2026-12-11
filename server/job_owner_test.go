package main

import (
	"net/http"
	"testing"
)

// setSnap gives the fake snap and has the tracker read it.
func (jt *jobsTest) setSnap(snap Snapshot) {
	jt.f.mu.Lock()
	jt.f.snap = snap
	jt.f.mu.Unlock()
	jt.snapshot()
}

// ownedJob adds a job straight to the ledger with its owner keys.
func (jt *jobsTest) ownedJob(createdBy, startedBy string) string {
	jt.t.Helper()
	j, err := jt.agent.jobs.create(job{Title: "owned", State: "todo", CreatedBy: createdBy, StartedBy: startedBy})
	if err != nil {
		jt.t.Fatal(err)
	}
	return j.ID
}

// owners is the owners the full list gives job id.
func (jt *jobsTest) owners(id string) []map[string]any {
	jt.t.Helper()
	for _, j := range jt.list() {
		if j["id"] != id {
			continue
		}
		var out []map[string]any
		list, _ := j["owners"].([]any)
		for _, o := range list {
			out = append(out, o.(map[string]any))
		}
		return out
	}
	jt.t.Fatalf("job %s not listed", id)
	return nil
}

// A job made by one pane and started by another names both, the one that
// started it first.
func TestJobOwnersResolve(t *testing.T) {
	jt := newJobsTest(t)
	jt.setSnap(agentPanes(2))
	id := jt.ownedJob("w1:pa", "w1:pb")
	got := jt.owners(id)
	if len(got) != 2 || got[0]["role"] != "started" || got[0]["paneId"] != "w1:pb" || got[0]["status"] != "running" ||
		got[1]["role"] != "created" || got[1]["paneId"] != "w1:pa" || got[1]["status"] != "running" {
		t.Fatalf("owners %v", got)
	}
	if got[0]["ref"] == nil || got[0]["ref"] == "" {
		t.Errorf("ref %v", got[0]["ref"])
	}
	// The same pane made and started it: once.
	id2 := jt.ownedJob("w1:pa", "w1:pa")
	if got := jt.owners(id2); len(got) != 1 || got[0]["role"] != "started" {
		t.Errorf("same pane %v", got)
	}
	// A single job's view (a write's answer) names them too.
	if v := jt.agent.viewJob(jt.stored(id)); len(v.Owners) != 2 {
		t.Errorf("viewJob owners %+v", v.Owners)
	}
}

// The PWA, a machine, a CLI that named no pane, another Termote's
// orchestrator: no pane here owns the job.
func TestJobOwnersSkipNonPaneKeys(t *testing.T) {
	jt := newJobsTest(t)
	for _, by := range []string{"pwa", "machine", "cli", "origin:0123456789abcdef"} {
		id := jt.ownedJob(by, "")
		if got := jt.owners(id); len(got) != 0 {
			t.Errorf("%s: owners %v", by, got)
		}
	}
}

// A key with no agent at it now: gone, with no pane.
func TestJobOwnersGone(t *testing.T) {
	jt := newJobsTest(t)
	id := jt.ownedJob("w1:shell", "")
	got := jt.owners(id)
	if len(got) != 1 || got[0]["status"] != "gone" || got[0]["paneId"] != nil || got[0]["role"] != "created" {
		t.Errorf("owners %v", got)
	}
}

// A start the CLI could not tell the pane of (psmux, herdr-core without a
// match) clears StartedBy; with a job the CLI made, nothing owns it.
func TestJobOwnersHerdrCore(t *testing.T) {
	jt := newJobsTest(t)
	id := jt.ownedJob("cli", "")
	if got := jt.owners(id); len(got) != 0 {
		t.Errorf("owners %v", got)
	}
}

// A Zellij group renamed: the owner key moves with it, and resolves to the
// renamed pane.
func TestJobOwnersAfterRename(t *testing.T) {
	jt := newJobsTest(t)
	snap := func(g string) Snapshot {
		return Snapshot{Groups: []Group{{ID: g, Name: g, Tabs: []Tab{{ID: g + ":t1", Key: g + ":t1",
			Panes: []Pane{{ID: g + ":p1", Agent: &AgentInfo{Name: "claude", Status: "working"}}}}}}}}
	}
	jt.setSnap(snap("zold"))
	id := jt.ownedJob("zold:p1", "")
	jt.agent.jobs.renameGroup("zold", "znew")
	jt.setSnap(snap("znew"))
	if got := jt.owners(id); len(got) != 1 || got[0]["status"] != "running" || got[0]["paneId"] != "znew:p1" {
		t.Errorf("owners %v", got)
	}
}

// A view-only device reads neither who owns a job nor the machine jobs'
// owners.
func TestJobListOwnersViewOnly(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.machines = testMachineManager(t, "0123456789abcdef")
	jt.ownedJob("w1:pa", "w1:pa")
	jt.agent.jobs.addRemoteJob(remoteJob{Machine: "0123456789abcdef", Job: "4723c86c728c9838", Owner: "w1:pa"})
	code, out := jt.do("view", http.MethodGet, "/api/mux/jobs", nil)
	if code != http.StatusOK {
		t.Fatalf("view list = %d %v", code, out)
	}
	if _, ok := out["remoteOwned"]; ok {
		t.Errorf("view-only reads remoteOwned: %v", out)
	}
	for _, j := range out["jobs"].([]any) {
		for _, k := range []string{"owners", "createdBy", "startedBy"} {
			if _, ok := j.(map[string]any)[k]; ok {
				t.Errorf("view-only reads %s: %v", k, j)
			}
		}
	}
	code, out = jt.do("full", http.MethodGet, "/api/mux/jobs", nil)
	if l, _ := out["remoteOwned"].([]any); code != http.StatusOK || len(l) != 1 {
		t.Errorf("full list = %d %v", code, out)
	}
}

// A machine's job owned here: its label and its owner resolved; one of a
// machine no longer known is left out. An empty index is an empty list.
func TestJobListRemoteOwned(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.machines = testMachineManager(t, "0123456789abcdef")
	code, out := jt.do("full", http.MethodGet, "/api/mux/jobs", nil)
	if l, ok := out["remoteOwned"].([]any); code != http.StatusOK || !ok || len(l) != 0 {
		t.Fatalf("empty = %d %v", code, out["remoteOwned"])
	}
	jt.agent.jobs.addRemoteJob(remoteJob{Machine: "0123456789abcdef", Job: "4723c86c728c9838", Owner: "w1:pa"})
	jt.agent.jobs.addRemoteJob(remoteJob{Machine: "fedcba9876543210", Job: "5723c86c728c9838", Owner: "w1:pa"})
	jt.agent.jobs.addRemoteJob(remoteJob{Machine: "0123456789abcdef", Job: "6723c86c728c9838", Owner: "w1:shell"})
	_, out = jt.do("full", http.MethodGet, "/api/mux/jobs", nil)
	l, _ := out["remoteOwned"].([]any)
	if len(l) != 2 {
		t.Fatalf("remoteOwned %v", out["remoteOwned"])
	}
	r := l[0].(map[string]any)
	o, _ := r["owner"].(map[string]any)
	if r["machine"] != "0123456789abcdef" || r["machineLabel"] != "Box0" || r["job"] != "4723c86c728c9838" ||
		o["status"] != "running" || o["paneId"] != "w1:pa" || o["role"] != "started" {
		t.Errorf("row %v", r)
	}
	if o := l[1].(map[string]any)["owner"].(map[string]any); o["status"] != "gone" {
		t.Errorf("gone owner %v", o)
	}
	// A job the CLI last saw finished there is not counted.
	jt.agent.jobs.setRemoteFinished("0123456789abcdef", "4723c86c728c9838", true)
	_, out = jt.do("full", http.MethodGet, "/api/mux/jobs", nil)
	if l, _ := out["remoteOwned"].([]any); len(l) != 1 || l[0].(map[string]any)["job"] != "6723c86c728c9838" {
		t.Errorf("remoteOwned with a finished job %v", out["remoteOwned"])
	}
}
