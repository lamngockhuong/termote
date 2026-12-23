//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

const multiMachine = "0123456789abcdef"

// multiCLI serves this server and its machine Box on one scripted socket:
// both with oneAgent's panes (%1 runs Claude Code), this server's in
// originStatus, the machine's in machineStatus, no change recorded yet.
func multiCLI(t *testing.T, originStatus, machineStatus string) (*testCLI, *scripted, string) {
	t.Helper()
	tc, s := scriptedCLI(t)
	shortWait(t)
	after := machineOfflineAfter
	machineOfflineAfter = 300 * time.Millisecond
	t.Cleanup(func() { machineOfflineAfter = after })
	s.set("GET /api/mux/machines", jsonAnswer(map[string]any{"machines": []MachineInfo{{ID: multiMachine, Label: "Box", Status: "online"}}}))
	s.set("GET "+remoteJobsRoute, jsonAnswer(map[string]any{"jobs": []remoteJob{}}))
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent(originStatus)))
	s.set("GET /api/mux/activity", jsonAnswer(activityPage{Latest: 5}))
	s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", jsonAnswer(oneAgent(machineStatus)))
	s.set("GET /api/machines/"+multiMachine+"/mux/activity", jsonAnswer(activityPage{Latest: 5}))
	p, _ := findAgentPane(oneAgent("idle"), "%1")
	return tc, s, p.key()
}

func multiRun(t *testing.T, tc *testCLI, args ...string) (int, string) {
	t.Helper()
	tc.stdout.Reset()
	tc.stderr.Reset()
	err := tc.dispatch("agents", append([]string{"wait"}, args...))
	out := tc.stdout.String() + tc.stderr.String()
	if err != nil {
		out += "\nerror: " + err.Error()
	}
	return exitCode(err), out
}

// A dialog on the machine ends a wait whose other pane, on this server, is
// idle: printed with the machine named, one next: line for both.
func TestWaitMultiDialogBeatsIdle(t *testing.T) {
	tc, s, key := multiCLI(t, "idle", "working")
	go func() {
		time.Sleep(80 * time.Millisecond)
		s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", jsonAnswer(oneAgent("blocked")))
		s.set("GET /api/machines/"+multiMachine+"/mux/activity", jsonAnswer(activityPage{Latest: 6,
			Events: []activityEvent{{Seq: 6, Key: key, PaneID: "%1", From: "working", To: "blocked"}}}))
	}()
	code, out := multiRun(t, tc, "%1@5", "Box::%1@5")
	if code != agentsExitDialog {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{"[Box] w/api (%1) waits on a dialog; see it: termote agents --machine Box answer %1",
		"next: termote agents wait %1@5 Box::%1@6"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in %s", want, out)
		}
	}
	if n := strings.Count(out, "next:"); n != 1 {
		t.Errorf("%d next: lines in %s", n, out)
	}
}

// Idle only once every part is: both idle after the grace.
func TestWaitMultiAllIdle(t *testing.T) {
	tc, _, _ := multiCLI(t, "idle", "idle")
	code, out := multiRun(t, tc, "%1@5", "Box::%1@5")
	if code != agentsExitIdle || strings.Count(out, "Nothing to wait for") != 2 || !strings.Contains(out, "next: termote agents wait %1@5 Box::%1@5") {
		t.Errorf("exit %d: %s", code, out)
	}
}

// A machine that stops answering is offline after machineOfflineAfter: it
// never hides another part's end, and alone (or with the rest idle) the
// wait ends with agentsExitOffline.
func TestWaitMultiOffline(t *testing.T) {
	tc, s, key := multiCLI(t, "idle", "working")
	offline := answer(502, `{"error":"the machine is offline","code":"machine_offline"}`)
	s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", offline)
	s.set("GET /api/machines/"+multiMachine+"/mux/activity", offline)
	code, out := multiRun(t, tc, "%1@5", "Box::%1@5")
	if code != agentsExitOffline || !strings.Contains(out, "Machine Box ("+multiMachine+") has not answered") ||
		!strings.Contains(out, "next: termote agents wait %1@5 Box::%1@5") {
		t.Errorf("idle and offline: exit %d: %s", code, out)
	}
	if code, out := multiRun(t, tc, "--machine", "Box", "%1@5"); code != agentsExitOffline {
		t.Errorf("offline alone: exit %d: %s", code, out)
	}

	// A dialog here while the machine is offline: the dialog's.
	s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("working")))
	go func() {
		time.Sleep(1500 * time.Millisecond)
		s.set("GET /api/mux/snapshot", jsonAnswer(oneAgent("blocked")))
		s.set("GET /api/mux/activity", jsonAnswer(activityPage{Latest: 6,
			Events: []activityEvent{{Seq: 6, Key: key, PaneID: "%1", From: "working", To: "blocked"}}}))
	}()
	if code, out := multiRun(t, tc, "%1@5", "Box::%1@5"); code != agentsExitDialog || !strings.Contains(out, "has not answered") {
		t.Errorf("dialog and offline: exit %d: %s", code, out)
	}
}

// A machine removed while waited on ends that part: alone, an error.
func TestWaitMultiUnknown(t *testing.T) {
	tc, s, _ := multiCLI(t, "idle", "working")
	gone := answer(404, `{"error":"no such machine","code":"machine_unknown"}`)
	s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", gone)
	if code, out := multiRun(t, tc, "Box::%1@5"); code != 1 || !strings.Contains(out, "machine Box was removed") {
		t.Errorf("exit %d: %s", code, out)
	}
	// With another part: printed, and the other goes on.
	if code, out := multiRun(t, tc, "%1@5", "Box::%1@5"); code != agentsExitIdle || !strings.Contains(out, "[Box] [ERROR] machine Box was removed") {
		t.Errorf("exit %d: %s", code, out)
	}
}

// A disabled machine ends its part at once, naming how to enable it.
func TestWaitMultiDisabled(t *testing.T) {
	tc, s, _ := multiCLI(t, "idle", "working")
	s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", answer(502, `{"error":"the machine is disabled","code":"machine_disabled"}`))
	if code, out := multiRun(t, tc, "Box::%1@5"); code != 1 || !strings.Contains(out, "termote machine enable "+multiMachine) {
		t.Errorf("exit %d: %s", code, out)
	}
	// With another part idle: not a plain idle, as Box was not read.
	if code, out := multiRun(t, tc, "%1@5", "Box::%1@5"); code != agentsExitOffline || !strings.Contains(out, "is disabled") {
		t.Errorf("idle and disabled: exit %d: %s", code, out)
	}
}

func TestWaitMultiUsage(t *testing.T) {
	tc, _, _ := multiCLI(t, "idle", "idle")
	for _, args := range [][]string{{"Box::"}, {"::%1"}, {"%1", "Box::%1", "--after", "5"}, {"--job", "Box::"}} {
		if code, out := multiRun(t, tc, args...); code != 2 {
			t.Errorf("%v: exit %d: %s", args, code, out)
		}
	}
	if code, out := multiRun(t, tc, "Nope::%1@5"); code != 2 || !strings.Contains(out, "no machine is named") {
		t.Errorf("unknown label: exit %d: %s", code, out)
	}
}

// wait --mine takes this pane's jobs on a machine from this server's index:
// a job the machine says this server made, but that the index does not
// give this pane, is not waited on.
func TestWaitMultiMine(t *testing.T) {
	tc, s, _, key := mineCLI(t)
	const inst = "00000000000000aa"
	claude := &AgentInfo{Name: "claude", Status: "idle"}
	snap := Snapshot{Backend: "herdr", InstanceID: inst, Groups: []Group{{ID: "w1", Name: "w", Tabs: []Tab{
		{ID: "w1:t1", Name: "orch", Panes: []Pane{{ID: "w1:pO", Agent: claude}}},
	}}}}
	s.set("GET /api/mux/snapshot", jsonAnswer(snap))
	s.set("GET /api/mux/jobs", jsonAnswer(map[string]any{"jobs": []jobView{}}))
	s.set("GET /api/mux/machines", jsonAnswer(map[string]any{"machines": []MachineInfo{{ID: multiMachine, Label: "Box"}}}))
	s.set("GET "+remoteJobsRoute, jsonAnswer(map[string]any{"jobs": []remoteJob{{Machine: multiMachine, Job: "0000000000000001", Owner: key}}}))
	origin := originKey(inst)
	mine := mineJob("0000000000000001", "Mine there", "active", origin, "%1", jobLive{Status: "idle", Unread: true})
	fake := mineJob("0000000000000002", "Not mine", "active", origin, "%2", jobLive{Status: "idle", Unread: true})
	b, _ := json.Marshal(map[string]any{"jobs": []jobView{mine, fake}})
	s.set("GET /api/machines/"+multiMachine+"/mux/jobs", answer(200, string(b)))
	s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", jsonAnswer(oneAgent("idle")))
	code, out := waitMine(t, tc)
	if code != 0 || !strings.Contains(out, "[Box] ") || !strings.Contains(out, "0000000000000001") || strings.Contains(out, "0000000000000002") ||
		!strings.Contains(out, "next: termote agents wait --mine") {
		t.Errorf("exit %d: %s", code, out)
	}
	// Disabled: said, and only this server is waited on.
	s.set("GET /api/mux/machines", jsonAnswer(map[string]any{"machines": []MachineInfo{{ID: multiMachine, Label: "Box", Status: machineDisabled}}}))
	if code, out := waitMine(t, tc); code != agentsExitOffline || !strings.Contains(out+tc.stderr.String(), "machine Box is disabled") || strings.Contains(out, "[Box] ") {
		t.Errorf("disabled: exit %d: %s", code, out)
	}
	// Only a finished job there: nothing was left out.
	s.set("GET "+remoteJobsRoute, jsonAnswer(map[string]any{"jobs": []remoteJob{{Machine: multiMachine, Job: "0000000000000001", Owner: key, Finished: true}}}))
	if code, out := waitMine(t, tc); code == agentsExitOffline {
		t.Errorf("finished on a disabled machine: exit %d: %s", code, out)
	}
}

// ask add --job <machine>::<id> names a job this pane started on that
// machine, by this server's index, and unfinished there; the server gets
// the machine's id and the job's.
func TestAgentsAskAddMachineJob(t *testing.T) {
	tc, s, _, key := mineCLI(t)
	s.set("POST /api/mux/asks", answer(http.StatusCreated, `{"ask":{"id":"Q3","text":"Merge?","state":"open"}}`))
	s.set("GET /api/mux/machines", jsonAnswer(map[string]any{"machines": []MachineInfo{{ID: multiMachine, Label: "Box"}}}))
	s.set("GET "+remoteJobsRoute, jsonAnswer(map[string]any{"jobs": []remoteJob{{Machine: multiMachine, Job: "0000000000000001", Owner: key}}}))
	b, _ := json.Marshal(map[string]any{"jobs": []jobView{
		mineJob("0000000000000001", "Mine there", "active", "origin:00000000000000aa", "", jobLive{}),
		mineJob("0000000000000002", "Not mine", "active", "origin:00000000000000aa", "", jobLive{}),
	}})
	s.set("GET /api/machines/"+multiMachine+"/mux/jobs", answer(200, string(b)))
	s.set("GET /api/machines/"+multiMachine+"/mux/snapshot", jsonAnswer(oneAgent("idle")))
	code, out := runAgents(tc, "ask", "add", "--text", "Merge?", "--job", "Box::0000000000000001")
	if p := lastPost(s, "/api/mux/asks"); code != 0 || !strings.Contains(p, `"job":"0000000000000001"`) || !strings.Contains(p, `"machine":"`+multiMachine+`"`) {
		t.Errorf("add: %d %s; posted %s", code, out, p)
	}
	for _, job := range []string{"Box::0000000000000002", "Box::", "Nope::j1"} {
		if code, out := runAgents(tc, "ask", "add", "--text", "Merge?", "--job", job); code == 0 {
			t.Errorf("%s: %d %s", job, code, out)
		}
	}
}
