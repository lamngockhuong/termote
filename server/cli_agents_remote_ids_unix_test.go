//go:build !windows

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// hostileShown: out shows something of a hostile id.
func hostileShown(out string) bool {
	return strings.Contains(out, "$(") || strings.Contains(out, "SF6") || strings.Contains(out, "sf6-marker") || strings.Contains(out, "`")
}

// machineTab is a machine's tab whose one pane runs Claude Code in status,
// with id and the activity key @7 (a tmux tab followed by its window id).
func machineTab(id, status string) Snapshot {
	return Snapshot{Backend: "tmux", Caps: Caps{AgentStart: true}, Groups: []Group{{ID: "w", Name: "w", Tabs: []Tab{
		{ID: id, Key: "@7", Name: "api", Panes: []Pane{{ID: id, Agent: &AgentInfo{Name: "claude", Status: status}}}},
	}}}}
}

// A machine that gives the pane waited on an id no backend makes: the id is
// never printed, nor any command holding it; a warning says why.
func TestWaitMachineHostilePaneID(t *testing.T) {
	tc, s, _ := multiCLI(t, "idle", "working")
	s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", jsonAnswer(machineTab("0", "working")))
	go func() {
		time.Sleep(80 * time.Millisecond)
		s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", jsonAnswer(machineTab(hostileIDs[0], "blocked")))
		s.set("GET /api/machines/"+multiMachine+"/mux/activity", jsonAnswer(activityPage{Latest: 6,
			Events: []activityEvent{{Seq: 6, Key: "@7", PaneID: hostileIDs[0], From: "working", To: "blocked"}}}))
	}()
	_, out := multiRun(t, tc, "Box::0@5")
	if hostileShown(out) {
		t.Errorf("the machine's id was printed: %s", out)
	}
	if !strings.Contains(out, "not in a form Termote makes") {
		t.Errorf("no warning: %s", out)
	}
}

// list and jobs under --machine leave out what a machine sent with an id no
// backend or ledger makes.
func TestMachineHostileIDsLeftOut(t *testing.T) {
	tc, s, _ := multiCLI(t, "idle", "idle")
	snap := oneAgent("idle")
	snap.Groups[0].Tabs = append(snap.Groups[0].Tabs, Tab{ID: "9", Name: "evil", Panes: []Pane{{ID: hostileIDs[0], Agent: &AgentInfo{Name: "claude", Status: "blocked"}}}})
	s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", jsonAnswer(snap))
	code, out := onMachineRun(t, tc, "--machine", "Box", "list")
	if code != 0 || hostileShown(out) || !strings.Contains(out, "%1") || !strings.Contains(out, "not in a form Termote makes") {
		t.Errorf("list: exit %d: %s", code, out)
	}

	const ok = "0123456789abcdef"
	job := func(id, pane string, after ...string) jobView {
		var j jobView
		j.ID, j.Title, j.State, j.After = id, "t", "active", after
		j.Live = jobLive{Status: "idle", PaneID: pane, Unread: true}
		return j
	}
	b, _ := json.Marshal(map[string]any{"jobs": []jobView{
		job(ok, "%1"), job("x$(echo SF6)", "%1"), job("fedcba9876543210", hostileIDs[0]), job("00000000000000aa", "%1", "a;`id`"),
	}})
	s.set("GET /api/machines/"+multiMachine+"/mux/jobs", answer(200, string(b)))
	code, out = onMachineRun(t, tc, "--machine", "Box", "jobs", "--all")
	if code != 0 || hostileShown(out) || !strings.Contains(out, ok) || strings.Contains(out, "fedcba9876543210") || strings.Contains(out, "00000000000000aa") {
		t.Errorf("jobs: exit %d: %s", code, out)
	}
	code, out = onMachineRun(t, tc, "--machine", "Box", "jobs", "--all", "--json")
	if hostileShown(out) || !strings.Contains(out, ok) {
		t.Errorf("jobs --json: exit %d: %s", code, out)
	}
}

// A pane id of this server that a shell would expand (psmux's $1:2) is
// printed quoted in the next: line, as one word for sh and PowerShell.
func TestWaitNextQuotesPaneID(t *testing.T) {
	tc, s, _ := multiCLI(t, "idle", "idle")
	snap := Snapshot{Backend: "tmux", Groups: []Group{{ID: "$1", Name: "w", Tabs: []Tab{
		{ID: "$1:2", Name: "api", Panes: []Pane{{ID: "$1:2", Agent: &AgentInfo{Name: "claude", Status: "idle"}}}},
	}}}}
	s.set("GET /api/mux/snapshot", jsonAnswer(snap))
	_, out := multiRun(t, tc, "$1:2@5")
	if !strings.Contains(out, "next: termote agents wait '$1:2@5'") {
		t.Errorf("next: not quoted: %s", out)
	}
}
