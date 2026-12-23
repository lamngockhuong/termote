package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	offBox = "0123456789abcdef"
	offPi  = "1123456789abcdef"
)

// disable keeps the machine and only marks it; status never dials it.
func TestMachineDisableEnableCLI(t *testing.T) {
	tc := machineCLI(t, "", nil)
	saveMachines(tc.machinesFile(), []machineRecord{testMachine(offBox, "Box", "box"), testMachine(offPi, "Pi", "pi")})
	old := machineDial
	var dialled []string
	machineDial = func(ctx context.Context, p sshPaths, m machineRecord) (net.Conn, string, error) {
		dialled = append(dialled, m.Label)
		return old(ctx, p, m)
	}
	t.Cleanup(func() { machineDial = old })
	run := func(args ...string) string {
		t.Helper()
		tc.stdout.Reset()
		tc.stderr.Reset()
		if err := tc.cmdMachine(args); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		return tc.stdout.String() + tc.stderr.String()
	}
	if out := run("disable", "Box"); !strings.Contains(out, "Box is disabled; no running Termote") {
		t.Errorf("disable: %s", out)
	}
	list, _ := loadMachines(tc.machinesFile())
	if len(list) != 2 || !list[0].Disabled || list[1].Disabled {
		t.Fatalf("stored: %+v", list)
	}
	if out := run("disable", offBox); !strings.Contains(out, "Box is disabled") {
		t.Errorf("disable again: %s", out)
	}
	if out := run("list"); strings.Count(out, "disabled") != 1 || strings.Count(out, "enabled") != 1 {
		t.Errorf("list: %s", out)
	}
	if out := run("status", "--json"); !strings.Contains(out, `"status":"disabled"`) || !strings.Contains(out, `"status":"online"`) {
		t.Errorf("status: %s", out)
	}
	if len(dialled) != 1 || dialled[0] != "Pi" {
		t.Errorf("dialled %v", dialled)
	}
	if err := tc.cmdMachine([]string{"add", "box"}); err == nil || !strings.Contains(err.Error(), "machine enable "+offBox) {
		t.Errorf("add of a disabled machine: %v", err)
	}
	if out := run("enable", offBox); !strings.Contains(out, "Box is enabled") {
		t.Errorf("enable: %s", out)
	}
	if list, _ := loadMachines(tc.machinesFile()); list[0].Disabled {
		t.Error("still disabled")
	}
	// An id is never taken for another machine's label.
	saveMachines(tc.machinesFile(), []machineRecord{testMachine(offPi, offBox, "pi")})
	if err := tc.cmdMachine([]string{"disable", offBox}); err == nil {
		t.Error("a missing id disabled the machine labeled so")
	}
	for _, args := range [][]string{{"disable"}, {"enable"}, {"disable", "nope"}, {"enable", "--bogus"}, {"disable", "Box", "Pi"}} {
		if err := tc.cmdMachine(args); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
	writeFile(t, tc.machinesFile(), "{")
	if err := tc.cmdMachine([]string{"disable", "Box"}); err == nil {
		t.Error("a broken store was taken")
	}
}

// A disabled machine is listed but has no link: its connections are closed,
// nothing polls, retries or forwards to it; its jobs stay, and enabling it
// connects again.
func TestMachineDisabledServer(t *testing.T) {
	captureLog(t)
	cfg := testConfig(t)
	store := filepath.Join(t.TempDir(), "machines.json")
	cfg.MachinesFile, cfg.MachineSSHDir = store, t.TempDir()
	h, hub, _, agent, err := buildServerWith(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.shutdown(context.Background()); agent.machines.stop() })
	if agent.jobs == nil {
		if agent.jobs, err = newJobStore(t.TempDir()); err != nil {
			t.Fatal(err)
		}
	}
	d := &fakeDialer{t: t, v: apiVersion}
	agent.machines.dialer = d
	box, pi := testMachine(offBox, "Box", "box"), testMachine(offPi, "Pi", "pi")
	reload := func() {
		t.Helper()
		saveMachines(store, []machineRecord{box, pi})
		if rec := serve(h, onLocalSocket(apiRequest("POST", "/api/mux/machines/reload", `{}`))); rec.Code != http.StatusOK || decodeBody(t, rec)["machines"] != float64(2) {
			t.Fatalf("reload: %d %s", rec.Code, rec.Body)
		}
	}
	reload()
	was := agent.machines.link(offBox)
	if _, err := was.dial(context.Background()); err != nil {
		t.Fatal(err)
	}
	agent.machinePoll.mu.Lock()
	agent.machinePoll.last[offBox] = oneTabSnapshot()
	agent.machinePoll.mu.Unlock()
	if err := agent.jobs.addRemoteJob(remoteJob{Machine: offBox, Job: "4723c86c728c9838", Owner: "w1:pa"}); err != nil {
		t.Fatal(err)
	}

	box.Disabled = true
	reload()
	if !was.isRetired() || len(was.conns) != 0 || len(d.forgot) != 1 {
		t.Errorf("retired %v, %d connections, forgot %v", was.isRetired(), len(was.conns), d.forgot)
	}
	if agent.machines.isCurrent(box) || len(agent.machines.all()) != 1 {
		t.Error("a disabled machine kept a link")
	}
	if _, ok := agent.machinePoll.last[offBox]; ok {
		t.Error("its snapshot was kept")
	}
	if rec := serve(h, apiRequest("GET", "/api/mux/machines", "")); !strings.Contains(rec.Body.String(), `{"id":"`+offBox+`","label":"Box","status":"disabled"}`) {
		t.Errorf("list: %s", rec.Body)
	}
	n := d.dials
	for _, r := range []*http.Request{
		apiRequest("POST", "/api/mux/machines/retry", `{"id":"`+offBox+`"}`),
		apiRequest("GET", "/api/machines/"+offBox+"/mux/snapshot", ""),
	} {
		if rec := serve(h, r); rec.Code != http.StatusBadGateway || decodeBody(t, rec)["code"] != "machine_disabled" {
			t.Errorf("%s: %d %s", r.URL.Path, rec.Code, rec.Body)
		}
	}
	if d.dials != n {
		t.Errorf("%d dials to a disabled machine", d.dials-n)
	}
	if got := agent.jobs.remoteJobs(); len(got) != 1 {
		t.Errorf("its jobs were dropped: %+v", got)
	}
	if label, ok := agent.machines.label(offBox); !ok || label != "Box" {
		t.Errorf("label %q %v", label, ok)
	}

	box.Disabled = false
	reload()
	if rec := serve(h, apiRequest("POST", "/api/mux/machines/retry", `{"id":"`+offBox+`"}`)); decodeBody(t, rec)["status"] != "online" {
		t.Errorf("retry once enabled: %s", rec.Body)
	}
}

// Commands changing the store at once lose nothing.
func TestChangeMachinesConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "machines.json")
	saveMachines(path, []machineRecord{testMachine(offBox, "Box", "box"), testMachine(offPi, "Pi", "pi")})
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() {
			if err := changeMachines(path, func(l []machineRecord) ([]machineRecord, error) {
				time.Sleep(20 * time.Millisecond)
				l[i].Disabled = true
				return l, nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if l, err := storedMachines(path); err != nil || len(l) != 2 || !l[0].Disabled || !l[1].Disabled {
		t.Errorf("stored %+v %v", l, err)
	}
}

// A snapshot read before the machine was disabled is not kept after.
func TestMachinePollRetired(t *testing.T) {
	l := newMachineLink(testMachine(offBox, "Box", "box"), &fakeDialer{t: t, v: apiVersion})
	p := newMachinePoller(&machineManager{})
	notified := false
	p.setOnSnapshot(func(string, Snapshot) { notified = true })
	l.transport.Transport = &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() {
			http.ReadRequest(bufio.NewReader(b))
			l.retire()
			io.WriteString(b, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}")
		}()
		return a, nil
	}}
	p.poll(context.Background(), l)
	if len(p.last) != 0 || notified {
		t.Errorf("kept %v, notified %v", p.last, notified)
	}
}
