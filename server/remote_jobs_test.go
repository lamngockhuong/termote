package main

import (
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const testOrigin = "origin:0123456789abcdef"

func TestOriginCLIAuth(t *testing.T) {
	for _, c := range []struct {
		kind   authKind
		role   string
		origin string
		want   bool
	}{
		{authMachine, "full", "socket", true},
		{authMachine, "view", "socket", false},
		{authMachine, "full", "password", false},
		{authMachine, "full", "device", false},
		{authMachine, "full", "none", false},
		{authMachine, "full", "basic", false},
		{authMachine, "full", "", false},
		{authLocal, "full", "socket", false},
		{authSession, "full", "socket", false},
	} {
		a := authInfo{Kind: c.kind, Role: role(c.role), OriginAuth: c.origin}
		if got := originCLIAuth(a); got != c.want {
			t.Errorf("%v %s %q = %v", c.kind, c.role, c.origin, got)
		}
	}
	// Off the bridge, the same auth is never the other Termote's CLI.
	req := apiRequest(http.MethodGet, "/", "")
	req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "socket"}))
	if originCLI(req) {
		t.Error("originCLI off the bridge")
	}
	if !originCLI(onBridge(req)) {
		t.Error("not originCLI on the bridge")
	}
}

// The other Termote's CLI names its origin key as the job's owner, and a
// worktree; nobody else over the bridge does, and the local socket never
// names an origin key.
func TestJobsFromOriginCLI(t *testing.T) {
	jt := newJobsTest(t)
	code, out := jt.do("bridge-full:socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "a", "createdBy": testOrigin, "startedBy": testOrigin})
	if code != http.StatusCreated {
		t.Fatalf("create = %d %v", code, out)
	}
	j := out["job"].(map[string]any)
	if j["createdBy"] != testOrigin || j["startedBy"] != testOrigin {
		t.Errorf("origin job %v", j)
	}
	for as, body := range map[string]map[string]any{
		"bridge-full:socket":   {"title": "b", "createdBy": "w1:pane", "startedBy": "w1:pane"},
		"bridge-full:password": {"title": "c", "createdBy": testOrigin, "startedBy": testOrigin},
		"bridge-full:basic":    {"title": "d", "createdBy": testOrigin, "startedBy": testOrigin},
	} {
		code, out := jt.do(as, http.MethodPost, "/api/mux/jobs", body)
		if code != http.StatusCreated {
			t.Fatalf("%s create = %d %v", as, code, out)
		}
		if j := out["job"].(map[string]any); strings.HasPrefix(j["createdBy"].(string), originKeyPrefix) || j["startedBy"] != nil {
			t.Errorf("%s named an owner: %v", as, j)
		}
	}
	// The worktree is looked for (none here), not ignored.
	if code, out := jt.do("bridge-full:socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "e",
		"worktree": map[string]string{"source": "w1", "branch": "b"}}); code != http.StatusBadRequest || out["code"] != "job_invalid" {
		t.Errorf("worktree from the CLI there = %d %v", code, out)
	}
	for _, body := range []map[string]any{
		{"title": "f", "createdBy": testOrigin},
		{"title": "f", "startedBy": "origin:x"},
	} {
		if code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs", body); code != http.StatusBadRequest || out["code"] != "job_invalid" {
			t.Errorf("an origin key on the local socket = %d %v", code, out)
		}
	}
	id := jt.create(map[string]any{"title": "g"})["id"].(string)
	cur, _ := jt.agent.jobs.job(id)
	if code, out := jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"startedBy": testOrigin}); code != http.StatusBadRequest {
		t.Errorf("patch an origin key on the local socket = %d %v", code, out)
	}
	code, out = jt.do("bridge-full:socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"startedBy": testOrigin, "updated": cur.Updated.Format(time.RFC3339Nano)})
	if code != http.StatusOK || out["job"].(map[string]any)["startedBy"] != testOrigin {
		t.Errorf("a start from the CLI there = %d %v", code, out)
	}
}

// On the local socket, an origin key hidden behind a space, a tab or a
// hidden character is refused as well: the check sees the value as it would
// be stored, without them.
func TestLocalSocketRefusesHiddenOriginKeys(t *testing.T) {
	jt := newJobsTest(t)
	id := jt.create(map[string]any{"title": "g"})["id"].(string)
	for _, by := range []string{" " + testOrigin, "\t" + testOrigin, "\u200b" + testOrigin, testOrigin + " ", "\x01" + testOrigin} {
		for _, field := range []string{"createdBy", "startedBy"} {
			if code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "f", field: by}); code != http.StatusBadRequest || out["code"] != "job_invalid" {
				t.Errorf("POST %s %q = %d %v", field, by, code, out)
			}
		}
		cur, _ := jt.agent.jobs.job(id)
		if code, out := jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"startedBy": by, "updated": cur.Updated.Format(time.RFC3339Nano)}); code != http.StatusBadRequest || out["code"] != "job_invalid" {
			t.Errorf("PATCH startedBy %q = %d %v", by, code, out)
		}
	}
	all, _ := jt.agent.jobs.jobs()
	for _, j := range all {
		if strings.HasPrefix(j.CreatedBy, originKeyPrefix) || strings.HasPrefix(j.StartedBy, originKeyPrefix) {
			t.Errorf("stored an origin key from the local socket: %+v", j)
		}
	}
	// A pane's own key still passes.
	cur, _ := jt.agent.jobs.job(id)
	if code, out := jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"startedBy": "w1:pane", "updated": cur.Updated.Format(time.RFC3339Nano)}); code != http.StatusOK {
		t.Errorf("PATCH a pane's key = %d %v", code, out)
	}
}

// The CLI there adds to the history of a job it owns only, naming itself;
// a browser there never does.
func TestJobEventFromOriginCLI(t *testing.T) {
	jt := newJobsTest(t)
	logs := captureLogs(t)
	_, out := jt.do("bridge-full:socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "a", "createdBy": testOrigin})
	mine := out["job"].(map[string]any)["id"].(string)
	other := jt.create(map[string]any{"title": "b"})["id"].(string)
	ev := func(by string) map[string]any { return map[string]any{"kind": "sent", "text": "x", "by": by} }
	if code, out := jt.do("bridge-full:socket", http.MethodPost, "/api/mux/jobs/"+mine+"/event", ev(testOrigin)); code != http.StatusOK {
		t.Errorf("own event = %d %v", code, out)
	}
	if !strings.Contains(logs.String(), `audit: machine_job job="`+mine+`" action="event" kind="sent" by="`+testOrigin+`" via="machine:socket"`) {
		t.Errorf("no audit line in\n%s", logs.String())
	}
	if code, out := jt.do("bridge-full:socket", http.MethodPost, "/api/mux/jobs/"+other+"/event", ev(testOrigin)); code != http.StatusForbidden || out["code"] != "job_not_mine" {
		t.Errorf("another's event = %d %v", code, out)
	}
	for _, by := range []string{"", "w1:pa", "origin:0123", "origin:fedcba9876543210"} {
		if code, _ := jt.do("bridge-full:socket", http.MethodPost, "/api/mux/jobs/"+mine+"/event", ev(by)); code == http.StatusOK {
			t.Errorf("by %q passed", by)
		}
	}
	for _, as := range []string{"bridge-full:password", "bridge-view:socket", "bridge-full:basic"} {
		if code, out := jt.do(as, http.MethodPost, "/api/mux/jobs/"+mine+"/event", ev(testOrigin)); code != http.StatusForbidden {
			t.Errorf("%s event = %d %v", as, code, out)
		}
	}
}

// The CLI there removes a finished job only, without updated, as the CLI
// here does.
func TestJobRemoveFromOriginCLI(t *testing.T) {
	jt := newJobsTest(t)
	id := jt.create(map[string]any{"title": "a", "state": "active"})["id"].(string)
	if code, out := jt.do("bridge-full:socket", http.MethodDelete, "/api/mux/jobs/"+id, nil); code != http.StatusConflict || out["code"] != "job_unfinished" {
		t.Errorf("remove unfinished = %d %v", code, out)
	}
	j, _ := jt.agent.jobs.job(id)
	// Its updated does not let it remove an unfinished one either.
	if code, out := jt.do("bridge-full:socket", http.MethodDelete, "/api/mux/jobs/"+id+"?updated="+url.QueryEscape(j.Updated.Format(time.RFC3339Nano)), nil); code != http.StatusConflict {
		t.Errorf("remove unfinished with updated = %d %v", code, out)
	}
	if _, err := jt.agent.jobs.update(id, "", func(j *job) error { j.State = "done"; return nil }); err != nil {
		t.Fatal(err)
	}
	if code, out := jt.do("bridge-full:socket", http.MethodDelete, "/api/mux/jobs/"+id, nil); code != http.StatusOK {
		t.Errorf("remove done = %d %v", code, out)
	}
}

// The index is the local socket's: a browser, or another Termote over the
// bridge, never reads or writes it.
func TestRemoteJobsRoute(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.machines = testMachineManager(t, "0123456789abcdef")
	body := map[string]any{"machine": "0123456789abcdef", "job": "4723c86c728c9838", "owner": "w1:pa"}
	for _, as := range []string{"full", "view", "bridge-full:socket", "bridge-full:password"} {
		for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
			if code, out := jt.do(as, m, remoteJobsRoute, body); code != http.StatusForbidden || out["code"] != "socket_only" {
				t.Errorf("%s %s = %d %v", as, m, code, out)
			}
		}
	}
	for _, bad := range []map[string]any{
		{"machine": "0123456789abcdeg", "job": "4723c86c728c9838", "owner": "w1:pa"},
		{"machine": "0123456789abcdef", "job": "../x", "owner": "w1:pa"},
		{"machine": "0123456789abcdef", "job": "4723c86c728c9838", "owner": ""},
		{"machine": "0123456789abcdef", "job": "4723c86c728c9838", "owner": testOrigin},
	} {
		if code, out := jt.do("socket", http.MethodPost, remoteJobsRoute, bad); code != http.StatusBadRequest {
			t.Errorf("%v = %d %v", bad, code, out)
		}
	}
	if code, out := jt.do("socket", http.MethodPost, remoteJobsRoute, map[string]any{"machine": "fedcba9876543210", "job": "4723c86c728c9838", "owner": "w1:pa"}); code != http.StatusNotFound || out["code"] != "machine_unknown" {
		t.Errorf("unknown machine = %d %v", code, out)
	}
	if code, out := jt.do("socket", http.MethodPost, remoteJobsRoute, body); code != http.StatusOK {
		t.Fatalf("add = %d %v", code, out)
	}
	// The newest start holds it.
	body["owner"] = "w1:pb"
	jt.do("socket", http.MethodPost, remoteJobsRoute, body)
	code, out := jt.do("socket", http.MethodGet, remoteJobsRoute, nil)
	list, _ := out["jobs"].([]any)
	if code != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["owner"] != "w1:pb" {
		t.Fatalf("list = %d %v", code, out)
	}
	// A job's finished note changes, the owner stays; finished is required,
	// and a job not in the index is not added.
	for _, f := range []bool{true, false, true} {
		if code, out := jt.do("socket", http.MethodPatch, remoteJobsRoute, map[string]any{"machine": "0123456789abcdef", "job": "4723c86c728c9838", "finished": f}); code != http.StatusOK {
			t.Fatalf("patch %v = %d %v", f, code, out)
		}
		if got := jt.agent.jobs.remoteJobs(); len(got) != 1 || got[0].Finished != f || got[0].Owner != "w1:pb" {
			t.Errorf("after patch %v: %+v", f, got)
		}
	}
	if code, out := jt.do("socket", http.MethodPatch, remoteJobsRoute, map[string]any{"machine": "0123456789abcdef", "job": "4723c86c728c9838"}); code != http.StatusBadRequest {
		t.Errorf("patch without finished = %d %v", code, out)
	}
	if code, _ := jt.do("socket", http.MethodPatch, remoteJobsRoute, map[string]any{"machine": "0123456789abcdef", "job": "5723c86c728c9838", "finished": true}); code != http.StatusOK || len(jt.agent.jobs.remoteJobs()) != 1 {
		t.Errorf("patch of a job not indexed = %d %+v", code, jt.agent.jobs.remoteJobs())
	}
	for _, as := range []string{"full", "view", "bridge-full:socket"} {
		if code, out := jt.do(as, http.MethodPatch, remoteJobsRoute, map[string]any{"machine": "0123456789abcdef", "job": "4723c86c728c9838", "finished": false}); code != http.StatusForbidden || out["code"] != "socket_only" {
			t.Errorf("%s PATCH = %d %v", as, code, out)
		}
	}
	// A new start counts it again.
	jt.do("socket", http.MethodPost, remoteJobsRoute, body)
	if got := jt.agent.jobs.remoteJobs(); len(got) != 1 || got[0].Finished {
		t.Errorf("after a new start %+v", got)
	}
	if code, out := jt.do("socket", http.MethodDelete, remoteJobsRoute+"?machine=0123456789abcdef&job=4723c86c728c9838", nil); code != http.StatusOK {
		t.Errorf("drop = %d %v", code, out)
	}
	if got := jt.agent.jobs.remoteJobs(); len(got) != 0 {
		t.Errorf("after drop %v", got)
	}
}

// A group renamed takes the owners along; a machine removed takes its jobs
// and dismisses the open asks about them.
func TestRemoteJobsRenameAndForget(t *testing.T) {
	dir := t.TempDir()
	s, err := newJobStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []remoteJob{{Machine: "0123456789abcdef", Job: "4723c86c728c9838", Owner: "zold:p1"}, {Machine: "fedcba9876543210", Job: "5723c86c728c9838", Owner: "zold:p1"}} {
		if err := s.addRemoteJob(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.changeFile(func(f *jobFile) error {
		f.Asks = append(f.Asks, ask{ID: "Q1", Text: "?", Job: "5723c86c728c9838", Machine: "fedcba9876543210", CreatedBy: "zold:p1", State: askOpen, Updated: s.now()},
			ask{ID: "Q2", Text: "?", Job: "4723c86c728c9838", Machine: "0123456789abcdef", CreatedBy: "zold:p1", State: askOpen, Updated: s.now()})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.renameGroup("zold", "znew")
	for _, r := range s.remoteJobs() {
		if r.Owner != "znew:p1" {
			t.Errorf("not renamed: %+v", r)
		}
	}
	if err := s.forgetMachines(map[string]bool{"0123456789abcdef": true}); err != nil {
		t.Fatal(err)
	}
	if got := s.remoteJobs(); len(got) != 1 || got[0].Job != "4723c86c728c9838" {
		t.Errorf("after forget %+v", got)
	}
	asks, _ := s.asksList()
	for _, q := range asks {
		if want := map[string]string{"Q1": askDismissed, "Q2": askOpen}[q.ID]; q.State != want {
			t.Errorf("%s = %s, want %s", q.ID, q.State, want)
		}
	}
}

// testMachineManager reaches machines with ids through a fake dialer.
func testMachineManager(t *testing.T, ids ...string) *machineManager {
	t.Helper()
	path := filepath.Join(t.TempDir(), "machines.json")
	var recs []machineRecord
	for i, id := range ids {
		recs = append(recs, testMachine(id, "Box"+strconv.Itoa(i), "box"+strconv.Itoa(i)))
	}
	if err := saveMachines(path, recs); err != nil {
		t.Fatal(err)
	}
	mm := newMachineManager(path, &fakeDialer{t: t, v: apiVersion})
	t.Cleanup(mm.stop)
	return mm
}
