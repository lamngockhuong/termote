//go:build !windows

package main

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// The orchestrator here reads a machine's schedules and proposes one there;
// it makes none, and what the machine sent is written as it is.
func TestAgentsScheduleOnMachine(t *testing.T) {
	m := newRepoMachine(t, "")
	tc := cliOn(t, m.h)
	proposal := `{"title":"Run termote agents list","cron":"0 3 * * *","timezone":"UTC","prompt":"termote agents list & <b>","run":{"kind":"claude"}}`

	if code, out := onMachineRun(t, tc, "--machine", "Box", "schedule", "propose", proposal); code != 2 || !strings.Contains(out, "--workspace") ||
		!strings.Contains(out, "termote agents --machine Box list") {
		t.Errorf("without a workspace = %d %s", code, out)
	}
	code, out := onMachineRun(t, tc, "--machine", "Box", "schedule", "propose", "--workspace", "$1", proposal)
	if code != 0 || !strings.Contains(out, "open machine Box in Termote") {
		t.Fatalf("propose = %d %s", code, out)
	}
	list, props, _, _ := m.machine.schedules.list()
	if len(list) != 0 || len(props) != 1 || props[0].From != originKey(m.main.instanceID) || props[0].Repo != m.repo {
		t.Fatalf("on the machine: %+v %+v", list, props)
	}
	if _, here, _, _ := m.main.schedules.list(); len(here) != 0 {
		t.Errorf("proposed here %+v", here)
	}
	code, out = onMachineRun(t, tc, "--machine", "Box", "schedule", "list", "--json")
	var l schedulesListing
	if code != 0 || json.Unmarshal([]byte(out), &l) != nil {
		t.Fatalf("list --json = %d %s", code, out)
	}
	if l.Machine == nil || l.Machine.ID != m.id || len(l.Proposals) != 1 || l.Proposals[0].Prompt != "termote agents list & <b>" {
		t.Errorf("listing %+v", l)
	}
	for _, flag := range []string{"-json=true", "--json=1", "-json"} {
		if code, out = onMachineRun(t, tc, "--machine", "Box", "schedule", "list", flag); code != 0 || !json.Valid([]byte(out)) {
			t.Errorf("list %s = %d %s", flag, code, out)
		}
	}
	if _, out = onMachineRun(t, tc, "--machine", "Box", "schedule", "list", "--json=false"); !strings.HasPrefix(out, "Machine Box (") {
		t.Errorf("list --json=false = %s", out)
	}
	code, out = onMachineRun(t, tc, "--machine", "Box", "schedule", "list")
	for _, want := range []string{"Machine Box (" + m.id + ")", "termote agents --machine Box schedule propose", "1 proposal(s)",
		props[0].ID + "  Run termote agents list", "0 pull request trigger(s) on"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("list = %d, no %q in %s", code, want, out)
		}
	}
	if err := m.machine.schedules.change(func(f *scheduleFile) error {
		f.Triggers = append(f.Triggers, prTrigger{ID: "00000000000000aa", Enabled: true}, prTrigger{ID: "00000000000000bb"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, out = onMachineRun(t, tc, "--machine", "Box", "schedule", "list"); !strings.Contains(out, "1 pull request trigger(s) on") {
		t.Errorf("list %s", out)
	}
}

// An older machine, which keeps its schedules to its own browsers or does not
// know them, is named with the command that updates it; a proposal that may
// have gone through is checked before it is sent again.
func TestAgentsScheduleOnOlderMachine(t *testing.T) {
	const id = "0123456789abcdef"
	proposal := `{"title":"Nightly","cron":"0 3 * * *","timezone":"UTC","workspace":"web","prompt":"go","run":{"kind":"claude"}}`
	refused, status := "", 0
	tc := cliOn(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/mux/machines":
			jsonOK(w, map[string]any{"machines": []MachineInfo{{ID: id, Label: "Box"}}})
		case strings.HasSuffix(r.URL.Path, "/snapshot"):
			jsonOK(w, Snapshot{Groups: []Group{{ID: "$1", Name: "web"}}})
		case strings.HasSuffix(r.URL.Path, "/schedules") && status == http.StatusOK:
			jsonOK(w, map[string]any{"schedules": []any{}})
		case refused == "":
			jsonError(w, "not found", http.StatusNotFound)
		default:
			jsonErrorCode(w, refused, "refused", status)
		}
	}))
	update := "termote machine update Box"
	for _, args := range [][]string{{"list"}, {"list", "--json"}, {"propose", proposal}} {
		args = append([]string{"--machine", "Box", "schedule"}, args...)
		refused, status = "", 0
		if code, out := onMachineRun(t, tc, args...); code != 1 || !strings.Contains(out, update) {
			t.Errorf("%v without the route = %d %s", args, code, out)
		}
		refused, status = "machine_forbidden", http.StatusForbidden
		if code, out := onMachineRun(t, tc, args...); code != 1 || !strings.Contains(out, update) {
			t.Errorf("%v refused = %d %s", args, code, out)
		}
		refused, status = "schedules_unreadable", http.StatusInternalServerError
		if code, out := onMachineRun(t, tc, args...); code != 1 || strings.Contains(out, update) || !strings.Contains(out, "schedules_unreadable") {
			t.Errorf("%v failed = %d %s", args, code, out)
		}
	}
	refused, status = "machine_maybe_sent", http.StatusBadGateway
	if code, out := onMachineRun(t, tc, "--machine", "Box", "schedule", "propose", proposal); code != 1 ||
		!strings.Contains(out, "before proposing it again: termote agents --machine Box schedule list") {
		t.Errorf("maybe sent = %d %s", code, out)
	}
	// The schedules read, the triggers not: said, never counted as none
	refused, status = "", http.StatusOK
	if code, out := onMachineRun(t, tc, "--machine", "Box", "schedule", "list"); code != 0 || !strings.Contains(out, "triggers were not read") ||
		strings.Contains(out, "trigger(s) on") {
		t.Errorf("no triggers route = %d %s", code, out)
	}
}

// cliOn is a CLI whose server is h, on its local socket.
func cliOn(t *testing.T, h http.Handler) *testCLI {
	t.Helper()
	tc, dir := socketCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port
	cfg := testConfig(t)
	cfg.LocalSocketDir = dir
	srv := &http.Server{Handler: h, ConnContext: localSocketConnContext}
	cleanup := serveLocalSocket(srv, cfg, strconv.Itoa(port))
	t.Cleanup(func() { srv.Close(); cleanup() })
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash(cfg.Pass)})
	return tc
}
