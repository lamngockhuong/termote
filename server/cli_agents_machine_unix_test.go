//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// machineAgentsTest is this server (origin) reaching a second, real server
// (the machine, labeled Box) over its bridge, both with the same tmux ids
// (%1 to %5, $1 and $2): the CLI runs in this server's %3.
func machineAgentsTest(t *testing.T) (tc *testCLI, origin, machine *agentsFake, id string) {
	t.Helper()
	shortConfirm(t)
	quickFollow(t)
	machine = newAgentsFake(t, lines(0, 1))
	mdir, mport := socketTestServerOver(t, machine, nil)
	tc, dir := socketCLI(t)
	origin = newAgentsFake(t, lines(0, 1))
	startAgentsServerWith(t, tc, dir, origin, func(cfg *serveConfig) {
		cfg.MachineBridges = "Box=" + strconv.Itoa(mport) + "@" + mdir
	})
	tc.env["TMUX"], tc.env["TMUX_PANE"] = "/tmp/tmux-1000/default,1,0", "%3"
	tc.runner.outputs["tmux display-message -p -t %3 #{window_id}\t#{session_name}"] = "\torchestrator\n"
	port, _ := tc.agentsPort()
	list, err := tc.machinesGet(port)
	if err != nil || len(list) != 1 {
		t.Fatalf("machines %v %v", list, err)
	}
	return tc, origin, machine, list[0].ID
}

// remoteIndexOf reads the index of this server on port.
func remoteIndexOf(t *testing.T, tc *testCLI, port int) []remoteJob {
	t.Helper()
	tc.machine = agentsTarget{port: port}
	defer func() { tc.machine = agentsTarget{} }()
	return tc.remoteIndex()
}

func onMachineRun(t *testing.T, tc *testCLI, args ...string) (int, string) {
	t.Helper()
	tc.stdout.Reset()
	tc.stderr.Reset()
	err := tc.dispatch("agents", args)
	out := tc.stdout.String() + tc.stderr.String()
	if err != nil {
		out += "\nerror: " + err.Error()
	}
	return exitCode(err), out
}

func TestAgentsOnMachine(t *testing.T) {
	tc, origin, machine, id := machineAgentsTest(t)

	// list: the machine's agents, named as the machine's; none of them is
	// this command's pane, though %3 is there too.
	code, out := onMachineRun(t, tc, "--machine", "Box", "list", "--json")
	var l agentsListing
	if code != 0 || json.Unmarshal([]byte(out), &l) != nil {
		t.Fatalf("list = %d %s", code, out)
	}
	if l.Machine == nil || l.Machine.ID != id || l.Machine.Label != "Box" || l.Self != "" || len(l.Agents) != 3 {
		t.Errorf("listing %+v", l)
	}
	for _, a := range l.Agents {
		if a.Self {
			t.Errorf("a machine's pane is this command's: %+v", a)
		}
	}
	if code, out := onMachineRun(t, tc, "list", "--machine="+id); code != 0 || !strings.HasPrefix(out, "Machine Box ("+id+")") {
		t.Errorf("list by id = %d %s", code, out)
	}

	// send reaches the machine's %2, never this server's, and the wait it
	// names reaches the machine too.
	code, out = onMachineRun(t, tc, "--machine", "Box", "send", "%2", "hello")
	if code != 0 || len(machine.pasted) != 1 || len(origin.pasted) != 0 {
		t.Fatalf("send = %d %s; machine %q, origin %q", code, out, machine.pasted, origin.pasted)
	}
	if !regexp.MustCompile(`termote agents --machine Box wait %2@\d+`).MatchString(out) {
		t.Errorf("the hint does not name the machine: %s", out)
	}
	// Even to the machine's %3: this command's pane is this server's.
	if code, out := onMachineRun(t, tc, "--machine", "Box", "send", "%3", "x"); code != 0 {
		t.Errorf("send to the machine's %%3 = %d %s", code, out)
	}
	if code, out := onMachineRun(t, tc, "send", "%3", "x"); code == 0 {
		t.Errorf("send to this pane = %d %s", code, out)
	}

	// A job added there is the machine's, owned there by this server, and
	// this pane's here.
	code, out = onMachineRun(t, tc, "--machine", "Box", "job", "add", "--title", "Remote work", "--json")
	var j jobView
	if code != 0 || json.Unmarshal([]byte(out), &j) != nil {
		t.Fatalf("job add = %d %s", code, out)
	}
	port, _ := tc.agentsPort()
	snap, _ := tc.agentsSnapshot(port)
	if !originKeyRe.MatchString(j.CreatedBy) || j.CreatedBy != originKey(snap.InstanceID) {
		t.Errorf("created by %q, this server is %s", j.CreatedBy, snap.InstanceID)
	}
	if local, _ := tc.jobsGet(port, true); len(local) != 0 {
		t.Errorf("the job is on this server: %+v", local)
	}
	index := remoteIndexOf(t, tc, port)
	if len(index) != 1 || index[0].Machine != id || index[0].Job != j.ID || index[0].Owner != tc.selfKey(snap) {
		t.Errorf("index %+v", index)
	}
	mine := func(args ...string) []jobView {
		t.Helper()
		code, out := onMachineRun(t, tc, append(args, "jobs", "--mine", "--json")...)
		var got struct{ Jobs []jobView }
		if code != 0 || json.Unmarshal([]byte(out), &got) != nil {
			t.Fatalf("jobs --mine = %d %s", code, out)
		}
		return got.Jobs
	}
	if got := mine("--machine", "Box"); len(got) != 1 || got[0].ID != j.ID {
		t.Errorf("--mine on the machine %+v", got)
	}
	if got := mine(); len(got) != 0 {
		t.Errorf("--mine here %+v", got)
	}
	// Another pane of this server does not own it.
	tc.env["TMUX_PANE"] = "%1"
	tc.runner.outputs["tmux display-message -p -t %1 #{window_id}\t#{session_name}"] = "\tweb\n"
	if got := mine("--machine", "Box"); len(got) != 0 {
		t.Errorf("--mine from %%1 %+v", got)
	}
	tc.env["TMUX_PANE"] = "%3"

	// Finished there, it stays this pane's but leaves the PWA's count; a
	// job set back to review joins the count again.
	finished := func() bool {
		t.Helper()
		index := remoteIndexOf(t, tc, port)
		if len(index) != 1 || index[0].Owner != tc.selfKey(snap) {
			t.Fatalf("index %+v", index)
		}
		return index[0].Finished
	}
	if code, out := onMachineRun(t, tc, "--machine", "Box", "job", "set", j.ID, "--state", "review"); code != 0 {
		t.Fatalf("job set review = %d %s", code, out)
	}
	if finished() {
		t.Error("a job in review is noted finished")
	}
	if code, out := onMachineRun(t, tc, "--machine", "Box", "job", "finish", j.ID, "--close"); code != 0 {
		t.Fatalf("job finish = %d %s", code, out)
	}
	if !finished() {
		t.Error("a job finished is not noted finished")
	}
	if code, out := onMachineRun(t, tc, "--machine", "Box", "job", "set", j.ID, "--state", "review"); code != 0 {
		t.Fatalf("job set review = %d %s", code, out)
	}
	if finished() {
		t.Error("a job set back to review is still noted finished")
	}
	if code, out := onMachineRun(t, tc, "--machine", "Box", "job", "set", j.ID, "--state", "done"); code != 0 {
		t.Fatalf("job set = %d %s", code, out)
	}
	// A note gone stale (the job finished by the machine's own agent) is
	// set right by the next listing of the machine's unfinished jobs.
	tc.machine = agentsTarget{port: port}
	if r, err := tc.agentsCallOn(port, "", http.MethodPatch, remoteJobsRoute, map[string]any{"machine": id, "job": j.ID, "finished": false}, agentsReadTimeout); err != nil || r.status != http.StatusOK {
		t.Fatalf("patch = %v %+v", err, r)
	}
	tc.machine = agentsTarget{}
	if code, out := onMachineRun(t, tc, "--machine", "Box", "jobs"); code != 0 {
		t.Fatalf("jobs = %d %s", code, out)
	}
	if !finished() {
		t.Error("a job left out of the unfinished listing is not noted finished")
	}

	// job remove forgets it here too, once finished.
	if code, out := onMachineRun(t, tc, "--machine", "Box", "job", "remove", j.ID); code != 0 {
		t.Fatalf("job remove = %d %s", code, out)
	}
	if index := remoteIndexOf(t, tc, port); len(index) != 0 {
		t.Errorf("index after remove %+v", index)
	}
}

// A machine not known, a label held by two machines, the questions (this
// server's) and --machine given twice are refused as usage.
func TestAgentsOnMachineRefusals(t *testing.T) {
	tc, _, _, _ := machineAgentsTest(t)
	for _, args := range [][]string{
		{"--machine", "Nope", "list"},
		{"--machine", "Box", "ask", "list"},
		{"--machine", "Box", "--machine", "Box", "list"},
		{"list", "--machine"},
	} {
		if code, out := onMachineRun(t, tc, args...); code != 2 {
			t.Errorf("%v = %d %s", args, code, out)
		}
	}
}

func TestMachineAPIPath(t *testing.T) {
	for in, want := range map[string]string{
		"/api/mux/snapshot":              "/api/machines/0123456789abcdef/mux/snapshot",
		"/api/mux/jobs/x/finish":         "/api/machines/0123456789abcdef/mux/jobs/x/finish",
		"/api/mux/panes/%251/agent":      "/api/machines/0123456789abcdef/mux/panes/%251/agent",
		"/api/mux/machines":              "/api/mux/machines",
		"/api/mux/remote-jobs":           "/api/mux/remote-jobs",
		"/api/mux/remote-jobs?machine=x": "/api/mux/remote-jobs?machine=x",
		"/api/mux/asks/Q1/answer":        "/api/mux/asks/Q1/answer",
		"/api/mux/asks":                  "/api/mux/asks",
		"/api/mux/asksx":                 "/api/machines/0123456789abcdef/mux/asksx",
		"/api/health":                    "/api/health",
	} {
		if got := machineAPIPath("0123456789abcdef", in); got != want {
			t.Errorf("machineAPIPath(%q) = %q", in, got)
		}
		if got := machineAPIPath("", in); got != in {
			t.Errorf("machineAPIPath without a machine (%q) = %q", in, got)
		}
	}
}

func TestMachineHint(t *testing.T) {
	for in, want := range map[string]string{
		"wait for it: termote agents wait %2@5":                  "wait for it: termote agents --machine Box wait %2@5",
		"see: termote agents jobs --all and termote agents list": "see: termote agents --machine Box jobs --all and termote agents --machine Box list",
		"termote agents ask add --text x":                        "termote agents ask add --text x",
		"termote agentsx list":                                   "termote agentsx list",
	} {
		if got := machineHint(in, "Box"); got != want {
			t.Errorf("machineHint(%q) = %q", in, got)
		}
	}
	// A status survives the rewording.
	if err := machineHintError(usageError("termote agents read %%1"), "Box"); exitCode(err) != 2 || err.Error() != "termote agents --machine Box read %1" {
		t.Errorf("usage error %v", err)
	}
	if err := machineHintError(errAgentsMaybeSent, "Box"); exitCode(err) != 1 || err == nil {
		t.Errorf("error %v", err)
	}
}

func TestFindMachineInfo(t *testing.T) {
	list := []MachineInfo{{ID: "0123456789abcdef", Label: "Box"}, {ID: "fedcba9876543210", Label: "Twin"},
		{ID: "1111111111111111", Label: "Twin"}, {ID: "2222222222222222", Label: "a::b"}, {ID: "3333333333333333", Label: "0123456789abcdef"}}
	if m, err := findMachineInfo(list, "0123456789abcdef"); err != nil || m.Label != "Box" {
		t.Errorf("by id: %v %v", m, err)
	}
	if m, err := findMachineInfo(list, "Box"); err != nil || m.ID != "0123456789abcdef" || machineRefFor(list, m) != "Box" {
		t.Errorf("by label: %v %v", m, err)
	}
	for _, key := range []string{"Twin", "a::b", "nope"} {
		if _, err := findMachineInfo(list, key); exitCode(err) != 2 {
			t.Errorf("%q = %v", key, err)
		}
	}
	if m, _ := findMachineInfo(list, "2222222222222222"); machineRefFor(list, m) != m.ID {
		t.Error("a label with :: names the machine in a hint")
	}
	if ref := machineRefFor(list, MachineInfo{ID: "4444444444444444", Label: "my box"}); ref != "4444444444444444" {
		t.Errorf("a label with a space: %q", ref)
	}
}
