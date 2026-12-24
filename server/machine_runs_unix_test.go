//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// repoMachine is a main server (sign-in and devices on) reaching a second,
// real server over its bridge, whose workspace $1 works in a git repository.
type repoMachine struct {
	h             http.Handler // the main server
	main, machine *agentAPI
	id            string // the machine's id on the main server
	base          string // its routes there
	repo          string
	cli           *testCLI // the machine's own CLI
}

// newRepoMachine builds one; every kind can be started unattended there. gh
// stands for the machine's GitHub CLI: its path, "" when it has none.
func newRepoMachine(t *testing.T, gh string) repoMachine {
	t.Helper()
	shortConfirm(t)
	stubUnattended(t, true)
	repo := tempDirReal(t)
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	f := newAgentsFake(t, lines(0, 1))
	for i := range f.snapNow.Groups[0].Tabs {
		f.snapNow.Groups[0].Tabs[i].Panes[0].Process.Cwd = repo
	}
	tc, dir := socketCLI(t)
	machine := startAgentsServerWith(t, tc, dir, f, nil)
	if machine.ci != nil {
		machine.ci.gh.look = func() string { return gh }
	}
	port, err := tc.agentsPort()
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		snap, _ := peekSnapshot(t.Context(), f)
		machine.activity.observe(machine.activity.begin(), snap)
		if machine.workspaceMainRepo("$1") == repo {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the machine does not know its repository")
		}
	}

	h, agent := mainReaching(t, port, dir)
	id := agent.machines.all()[0].rec.ID
	return repoMachine{h: h, main: agent, machine: machine, id: id, base: "/api/machines/" + id + "/mux/", repo: repo, cli: tc}
}

// mainReaching is a main server (sign-in and devices on) reaching the
// server on port over its bridge in dir, as Box.
func mainReaching(t *testing.T, port int, dir string) (http.Handler, *agentAPI) {
	t.Helper()
	cfg := testConfig(t)
	cfg.DevicesDir = filepath.Join(t.TempDir(), "devices")
	cfg.JobsDir = filepath.Join(t.TempDir(), "jobs")
	cfg.InstanceDir = t.TempDir()
	cfg.MachineBridges = "Box=" + strconv.Itoa(port) + "@" + dir
	h, hub, _, agent, err := buildServerWith(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		hub.shutdown(context.Background())
		agent.machines.stop()
	})
	return h, agent
}

// addJob makes a job to do with a run on the machine, as req's client.
func (m repoMachine) addJob(t *testing.T, as func(method, path, body string) *http.Request) job {
	t.Helper()
	rec := serve(m.h, as("POST", m.base+"jobs", `{"title":"A","prompt":"fix the parser","workspace":"$1","run":{"kind":"claude","branch":"fix/parser"}}`))
	var made struct{ Job struct{ ID string } }
	json.Unmarshal(rec.Body.Bytes(), &made)
	j, ok := m.machine.jobs.job(made.Job.ID)
	if rec.Code != http.StatusCreated || !ok || j.Repo != m.repo {
		t.Fatalf("job on the machine: %d %s", rec.Code, rec.Body)
	}
	return j
}

func approveBody(j job) string {
	return `{"updated":"` + j.Updated.Format(time.RFC3339Nano) + `","digest":"` + runDigest(j) + `"}`
}

// A browser signed in here turns the machine's Automation on and approves a
// run there; the machine records which Termote and device it was, whatever
// the client says itself.
func TestMachineRunsFromSignedInBrowser(t *testing.T) {
	m := newRepoMachine(t, "")
	full, session := pairDevice(t, m.h, "full"), signIn(t, m.h, "Test")
	device := func(method, path, body string) *http.Request { return asDevice(method, path, body, full) }
	password := func(method, path, body string) *http.Request { return asDevice(method, path, body, session) }
	devID := deviceIDOf(t, m.h, "Test full")
	logs := captureLogs(t)

	was, _ := json.Marshal(m.machine.dispatch.cfg.get())
	on := `{"enabled":true,"maxWorking":1,"cpuPercent":50,"memPercent":60,"planPercent":70,"was":` + string(was) + `}`
	if rec := serve(m.h, device("PUT", m.base+"dispatch", on)); rec.Code != http.StatusOK || !m.machine.dispatch.cfg.get().Enabled {
		t.Fatalf("Automation on: %d %s", rec.Code, rec.Body)
	}
	if m.main.dispatch.cfg.get().Enabled {
		t.Error("this server's Automation changed")
	}
	if rec := serve(m.h, device("GET", m.base+"dispatch", "")); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"canGrant":true`) {
		t.Errorf("read: %d %s", rec.Code, rec.Body)
	}
	m.machine.dispatch.turnOff()

	for _, c := range []struct {
		as func(method, path, body string) *http.Request
		by string
	}{
		{device, "machine:" + m.main.instanceID + "/device:" + devID},
		{password, "machine:" + m.main.instanceID + "/password"},
	} {
		j := m.addJob(t, c.as)
		req := c.as("POST", m.base+"jobs/"+j.ID+"/run/approve", approveBody(j))
		req.Header.Set(bridgeOriginByHeader, "0000000000000000/cli")
		req.Header.Set(bridgeOriginAuthHeader, "socket")
		if rec := serve(m.h, req); rec.Code != http.StatusOK {
			t.Fatalf("approve: %d %s", rec.Code, rec.Body)
		}
		j, _ = m.machine.jobs.job(j.ID)
		if !runApproved(j) || j.Run.Approval.By != c.by {
			t.Errorf("approval %+v, want by %s", j.Run.Approval, c.by)
		}
		if !strings.Contains(logs.String(), `by="`+c.by+`"`) {
			t.Errorf("the machine's audit does not name %s: %s", c.by, logs)
		}
		m.machine.jobs.update(j.ID, "", func(j *job) error { j.Dispatch = &jobDispatch{Failed: true, Fails: 3}; return nil })
		j, _ = m.machine.jobs.job(j.ID)
		if rec := serve(m.h, c.as("POST", m.base+"jobs/"+j.ID+"/run/retry", approveBody(j))); rec.Code != http.StatusOK {
			t.Errorf("retry: %d %s", rec.Code, rec.Body)
		}
	}
	// This server's own audit names the route, never the job
	for _, p := range []string{"dispatch", "jobs/*/run/approve", "jobs/*/run/retry"} {
		if !strings.Contains(logs.String(), `path="`+p+`"`) {
			t.Errorf("no machine-request for %s: %s", p, logs)
		}
	}
}

// Basic auth (a script) and a view-only device change nothing there, and
// the routes beside the ones opened stay closed at this server.
func TestMachineRunsRefusals(t *testing.T) {
	m := newRepoMachine(t, "")
	view := pairDevice(t, m.h, "view")
	j := m.addJob(t, apiRequest)
	approve := m.base + "jobs/" + j.ID + "/run/approve"
	put := `{"enabled":true,"maxWorking":1,"cpuPercent":50,"memPercent":60,"planPercent":70}`
	for _, c := range []struct {
		name string
		req  *http.Request
		code int
		want string
	}{
		{"basic approve", apiRequest("POST", approve, approveBody(j)), http.StatusForbidden, "machine_forbidden"},
		{"basic settings", apiRequest("PUT", m.base+"dispatch", put), http.StatusForbidden, "run_user_only"},
		{"view approve", asDevice("POST", approve, approveBody(j), view), http.StatusForbidden, "view_only"},
		{"basic approve several", apiRequest("POST", m.base+"jobs/runs/approve", approveRunsBody(j)), http.StatusForbidden, "machine_forbidden"},
		{"view approve several", asDevice("POST", m.base+"jobs/runs/approve", approveRunsBody(j), view), http.StatusForbidden, "view_only"},
		{"runs", apiRequest("POST", m.base+"jobs/runs/x", "{}"), http.StatusNotFound, "machine_route_forbidden"},
		{"runs/approve/x", apiRequest("POST", m.base+"jobs/runs/approve/x", "{}"), http.StatusNotFound, "machine_route_forbidden"},
		{"view settings", asDevice("PUT", m.base+"dispatch", put, view), http.StatusForbidden, "view_only"},
		{"off", apiRequest("POST", m.base+"dispatch/off", "{}"), http.StatusNotFound, "machine_route_forbidden"},
		{"dispatch/x", apiRequest("GET", m.base+"dispatch/x", ""), http.StatusNotFound, "machine_route_forbidden"},
		{"run", apiRequest("POST", m.base+"jobs/"+j.ID+"/run", "{}"), http.StatusNotFound, "machine_route_forbidden"},
		{"run/x", apiRequest("POST", m.base+"jobs/"+j.ID+"/run/x", "{}"), http.StatusNotFound, "machine_route_forbidden"},
		{"run/start", apiRequest("POST", m.base+"jobs/"+j.ID+"/run/start", "{}"), http.StatusNotFound, "machine_route_forbidden"},
		{"run/approve/x", apiRequest("POST", approve+"/x", "{}"), http.StatusNotFound, "machine_route_forbidden"},
	} {
		if rec := serve(m.h, c.req); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}
	if j, _ := m.machine.jobs.job(j.ID); j.Run.Approval != nil || m.machine.dispatch.cfg.get().Enabled {
		t.Errorf("changed by a refused request: %+v", j.Run)
	}
}

func approveRunsBody(j job) string {
	return `{"jobs":[{"id":"` + j.ID + `",` + strings.TrimPrefix(approveBody(j), "{") + `]}`
}

// A browser signed in here approves several of a machine's runs at once: the
// machine records who it was for each, this server only the route.
func TestMachineRunsApproveSeveral(t *testing.T) {
	m := newRepoMachine(t, "")
	full := pairDevice(t, m.h, "full")
	as := func(method, path, body string) *http.Request { return asDevice(method, path, body, full) }
	logs := captureLogs(t)
	j := m.addJob(t, as)
	if rec := serve(m.h, as("POST", m.base+"jobs/runs/approve", approveRunsBody(j))); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	j, _ = m.machine.jobs.job(j.ID)
	by := "machine:" + m.main.instanceID + "/device:" + deviceIDOf(t, m.h, "Test full")
	if !runApproved(j) || j.Run.Approval.By != by {
		t.Errorf("approval %+v, want by %s", j.Run.Approval, by)
	}
	if !strings.Contains(logs.String(), `path="jobs/runs/approve"`) {
		t.Errorf("no machine-request: %s", logs)
	}
	if req := onBridge(as("POST", m.base+"jobs/runs/approve", approveRunsBody(j))); serve(m.h, req).Code != http.StatusForbidden {
		t.Error("approved through two bridges")
	}
}

// A request that came to this server over a bridge of its own carries
// neither an origin nor a person to the machine: nobody approves through two
// Termotes.
func TestMachineRunsThroughTwoBridges(t *testing.T) {
	m := newRepoMachine(t, "")
	j := m.addJob(t, apiRequest)
	req := onBridge(apiRequest("POST", m.base+"jobs/"+j.ID+"/run/approve", approveBody(j)))
	req.Header.Set(bridgeRoleHeader, "full")
	req.Header.Set(bridgeOriginAuthHeader, "password")
	req.Header.Set(bridgeOriginByHeader, "0123456789abcdef/password")
	if rec := serve(m.h, req); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "machine_forbidden") {
		t.Errorf("approve through two bridges: %d %s", rec.Code, rec.Body)
	}
	if j, _ := m.machine.jobs.job(j.ID); j.Run.Approval != nil {
		t.Errorf("approved: %+v", j.Run.Approval)
	}
}

// The snapshot read over the bridge says the machine takes runs and schedules
// from here; this server's own does not carry it.
func TestSnapshotBridgeRuns(t *testing.T) {
	m := newRepoMachine(t, "")
	read := func(path string) (caps map[string]any) {
		snap := decodeBody(t, serve(m.h, apiRequest("GET", path, "")))
		return snap["caps"].(map[string]any)
	}
	machine, own := read(m.base+"snapshot"), read("/api/mux/snapshot")
	for _, k := range []string{"bridgeRuns", "bridgeSchedules"} {
		if machine[k] != true {
			t.Errorf("the machine's caps lack %s: %v", k, machine)
		}
		if v, there := own[k]; there {
			t.Errorf("this server's %s = %v", k, v)
		}
	}
}

// termote agents automation off stops a machine where it runs; it takes no
// other word and never runs under --machine.
func TestAgentsAutomationOff(t *testing.T) {
	m := newRepoMachine(t, "")
	on := dispatchSettings{Enabled: true, MaxWorking: 1, CPUPercent: 50, MemPercent: 60, PlanPercent: 70}
	m.machine.dispatch.cfg.set(on)
	for _, args := range [][]string{{"automation"}, {"automation", "on"}, {"automation", "off", "x"}, {"--machine", "Box", "automation", "off"}} {
		if err := m.cli.dispatch("agents", args); exitCode(err) != 2 || !m.machine.dispatch.cfg.get().Enabled {
			t.Errorf("%q = %v", args, err)
		}
	}
	for _, want := range []string{"Automation is off", "off already"} {
		m.cli.stdout.Reset()
		if err := m.cli.dispatch("agents", []string{"automation", "off"}); err != nil || !strings.Contains(m.cli.stdout.String(), want) {
			t.Errorf("off = %v %s, want %q", err, m.cli.stdout, want)
		}
	}
	if m.machine.dispatch.cfg.get().Enabled {
		t.Error("still on")
	}
	m.machine.dispatch = nil
	if err := m.cli.dispatch("agents", []string{"automation", "off"}); err == nil || !strings.Contains(err.Error(), "jobs_unavailable") {
		t.Errorf("without a dispatcher: %v", err)
	}
}

// status names the server's instance id, which a machine's audit log holds.
func TestStatusInstanceID(t *testing.T) {
	m := newRepoMachine(t, "")
	if err := m.cli.dispatch("status", []string{"--no-probe"}); err != nil || !strings.Contains(m.cli.stdout.String(), "Instance: "+m.machine.instanceID) {
		t.Errorf("status = %v %s", err, m.cli.stdout)
	}
	m.cli.stdout.Reset()
	if err := m.cli.dispatch("status", []string{"--json", "--no-probe"}); err != nil || !strings.Contains(m.cli.stdout.String(), `"instanceId": "`+m.machine.instanceID+`"`) &&
		!strings.Contains(m.cli.stdout.String(), `"instanceId":"`+m.machine.instanceID+`"`) {
		t.Errorf("status --json = %v %s", err, m.cli.stdout)
	}
}
