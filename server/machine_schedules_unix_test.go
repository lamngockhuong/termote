//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// newScheduleMachine is a repoMachine whose repository is o/r on github.com,
// read with a fake gh.
func newScheduleMachine(t *testing.T) (repoMachine, *fakeGh) {
	t.Helper()
	f, g := newFakeGh(t)
	m := newRepoMachine(t, os.Args[0])
	m.machine.ci.gh.prefix, m.machine.ci.gh.same = g.prefix, g.same
	gr := ghRepo{Host: "github.com", Owner: "o", Name: "r"}
	m.machine.ci.mu.Lock()
	m.machine.ci.targets["issue\x00"+m.repo] = ciTargetAt{t: ciTarget{repo: gr, push: gr}, at: m.machine.ci.now()}
	m.machine.ci.mu.Unlock()
	f.reply("api --method=GET --hostname=github.com users/alice --jq="+ghUserJq, fakeGhReply{Out: `{"id":101,"login":"alice","type":"User"}`})
	f.reply("repo view github.com/o/r --json=defaultBranchRef", fakeGhReply{Out: `{"defaultBranchRef":{"name":"trunk"}}`})
	return m, f
}

func bodyOf(t *testing.T, v map[string]any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// saved is the schedule or trigger an answer holds, as its id and updated.
func saved(t *testing.T, rec *httptest.ResponseRecorder, key string) (id, updated string) {
	t.Helper()
	var out map[string]struct{ ID, Updated string }
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != http.StatusOK || out[key].ID == "" {
		t.Fatalf("%s: %d %s", key, rec.Code, rec.Body)
	}
	return out[key].ID, out[key].Updated
}

// A browser signed in here creates, changes and removes a machine's schedules
// and pull request triggers, kept there and approved in its name.
func TestMachineSchedulesFromSignedInBrowser(t *testing.T) {
	m, f := newScheduleMachine(t)
	full := pairDevice(t, m.h, "full")
	by := "machine:" + m.main.instanceID + "/device:" + deviceIDOf(t, m.h, "Test full")
	do := func(method, path string, body map[string]any) *httptest.ResponseRecorder {
		return serve(m.h, asDevice(method, m.base+path, bodyOf(t, body), full))
	}
	logs := captureLogs(t)
	if rec := serve(m.h, asDevice("GET", m.base+"schedule-preview?cron=0+3+*+*+*&timezone=UTC", "", full)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "T03:00:00Z") {
		t.Errorf("preview: %d %s", rec.Code, rec.Body)
	}

	in := scheduleJSON(map[string]any{"workspace": "$1", "id": "00000000000000aa"})
	id, updated := saved(t, do("POST", "schedules", in), "schedule")
	if again, _ := saved(t, do("POST", "schedules", in), "schedule"); again != id {
		t.Errorf("sent again made %s", again)
	}
	sc, ok := m.machine.schedules.get(id)
	if !ok || !sc.approved() || sc.Run.Approval.By != by || sc.Repo != m.repo {
		t.Fatalf("schedule on the machine %+v, want by %s", sc, by)
	}
	in["title"], in["updated"], in["enabled"] = "Weekly", updated, false
	_, updated = saved(t, do("PUT", "schedules/"+id, in), "schedule")
	if rec := do("GET", "schedules", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Weekly") || !strings.Contains(rec.Body.String(), `"canGrant":true`) {
		t.Errorf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := do("DELETE", "schedules/"+id+"?updated="+updated, nil); rec.Code != http.StatusOK {
		t.Errorf("remove: %d %s", rec.Code, rec.Body)
	}

	if rec := do("GET", "pr-triggers/default-base?workspace=$1", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "trunk") {
		t.Errorf("default base: %d %s", rec.Code, rec.Body)
	}
	tr := triggerBody(map[string]any{"workspace": "$1", "id": "00000000000000bb", "enabled": false})
	id, updated = saved(t, do("POST", "pr-triggers", tr), "trigger")
	if got, ok := m.machine.schedules.trigger(id); !ok || !got.approved() || got.Run.Approval.By != by || got.Authors[0].ID != 101 {
		t.Fatalf("trigger on the machine %+v", got)
	}
	tr["title"], tr["updated"] = "Audits", updated
	_, updated = saved(t, do("PUT", "pr-triggers/"+id, tr), "trigger")
	if rec := do("DELETE", "pr-triggers/"+id+"?updated="+updated, nil); rec.Code != http.StatusOK {
		t.Errorf("remove trigger: %d %s", rec.Code, rec.Body)
	}
	if rec := do("DELETE", "pr-triggers/legacy", nil); rec.Code != http.StatusOK {
		t.Errorf("legacy: %d %s", rec.Code, rec.Body)
	}
	if list, _, _, _ := m.main.schedules.list(); len(list) != 0 {
		t.Errorf("this server's schedules %+v", list)
	}

	// The form's reads, and a proposal seen, saved and dismissed there
	if rec := do("GET", "pr-trigger-authors?workspace=$1&login=alice", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":101`) {
		t.Errorf("authors: %d %s", rec.Code, rec.Body)
	}
	f.reply(listPRsArgs, fakeGhReply{Out: `[]`})
	if rec := do("GET", "pr-trigger-matches?workspace=$1&login=alice&base=main", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"prs":[]`) {
		t.Errorf("matches: %d %s", rec.Code, rec.Body)
	}
	now := m.machine.prProposals.now().UTC()
	for _, id := range []string{"00000000000000cc", "00000000000000dd"} {
		if _, _, err := m.machine.prProposals.add(prTriggerProposal{ID: id, Repo: m.repo, RepoLabel: "r", Created: now, Expires: now.Add(prProposalTTL),
			Input: prTriggerInput{Title: "T" + id, Workspace: "$1", Authors: []string{"alice"}, Base: "main", Prompt: "/x {pr}", Run: json.RawMessage(`{"kind":"claude"}`)}}); err != nil {
			t.Fatal(err)
		}
	}
	tr = triggerBody(map[string]any{"workspace": "$1", "id": "00000000000000cc", "proposal": "00000000000000cc", "enabled": false,
		"accounts": []prAccount{{Login: "alice", ID: 101, Host: "github.com"}}})
	id, _ = saved(t, do("POST", "pr-triggers/00000000000000cc", tr), "trigger")
	if got, ok := m.machine.schedules.trigger(id); !ok || got.Run.Approval.By != by {
		t.Errorf("saved proposal %+v, want by %s", got, by)
	}
	// With reviewers, at the path of their own
	f.reply("api --method=GET --hostname=github.com users/bob --jq="+ghUserJq, fakeGhReply{Out: `{"id":202,"login":"bob","type":"User"}`})
	tr = triggerBody(map[string]any{"workspace": "$1", "id": "00000000000000ee", "enabled": false, "reviewers": []string{"bob"},
		"accounts": []prAccount{{Login: "alice", ID: 101, Host: "github.com"}, {Login: "bob", ID: 202, Host: "github.com"}}})
	id, _ = saved(t, do("POST", "pr-triggers/00000000000000ee/reviewers", tr), "trigger")
	if got, ok := m.machine.schedules.trigger(id); !ok || len(got.Reviewers) != 1 || got.Reviewers[0].ID != 202 {
		t.Errorf("with reviewers %+v", got)
	}
	if rec := do("DELETE", "pr-trigger-proposals/00000000000000dd", nil); rec.Code != http.StatusOK {
		t.Errorf("dismiss: %d %s", rec.Code, rec.Body)
	}
	for _, want := range []string{"pr_trigger_proposal_dismissed proposal=00000000000000dd by=" + by, "proposal=00000000000000cc by=" + by} {
		if !strings.Contains(strings.ReplaceAll(logs.String(), `"`, ""), want) {
			t.Errorf("audit lacks %s: %s", want, logs)
		}
	}
	if left, err := m.machine.prProposals.list(); err != nil || len(left) != 0 {
		t.Errorf("left %+v %v", left, err)
	}
	for _, p := range []string{"schedules", "schedules/*", "pr-triggers", "pr-triggers/*", "pr-triggers/legacy", "pr-triggers/*/reviewers", "pr-trigger-proposals/*"} {
		if !strings.Contains(logs.String(), `path="`+p+`"`) {
			t.Errorf("no machine-request for %s: %s", p, logs)
		}
	}
}

func TestMachineSchedulesRefusals(t *testing.T) {
	m, _ := newScheduleMachine(t)
	view := pairDevice(t, m.h, "view")
	sched, trig := bodyOf(t, scheduleJSON(map[string]any{"workspace": "$1"})), bodyOf(t, triggerBody(map[string]any{"workspace": "$1"}))
	twoBridges := onBridge(apiRequest("POST", m.base+"schedules", sched))
	twoBridges.Header.Set(bridgeRoleHeader, "full")
	twoBridges.Header.Set(bridgeOriginAuthHeader, "password")
	for _, c := range []struct {
		name string
		req  *http.Request
		code int
		want string
	}{
		{"basic schedule", apiRequest("POST", m.base+"schedules", sched), http.StatusForbidden, "run_user_only"},
		{"basic trigger", apiRequest("POST", m.base+"pr-triggers", trig), http.StatusForbidden, "run_user_only"},
		{"basic proposal", apiRequest("POST", m.base+"schedule-proposals", sched), http.StatusForbidden, "cli_only"},
		{"basic trigger proposal", apiRequest("POST", m.base+"pr-trigger-proposals", trig), http.StatusForbidden, "cli_only"},
		{"basic authors", apiRequest("GET", m.base+"pr-trigger-authors?workspace=$1&login=alice", ""), http.StatusForbidden, "run_user_only"},
		{"basic matches", apiRequest("GET", m.base+"pr-trigger-matches?workspace=$1&login=alice&base=main", ""), http.StatusForbidden, "run_user_only"},
		{"view matches", asDevice("GET", m.base+"pr-trigger-matches", "", view), http.StatusForbidden, "view_only"},
		{"two bridges", twoBridges, http.StatusForbidden, "run_user_only"},
		{"view list", asDevice("GET", m.base+"schedules", "", view), http.StatusForbidden, "view_only"},
		{"view triggers", asDevice("GET", m.base+"pr-triggers", "", view), http.StatusForbidden, "view_only"},
		{"view create", asDevice("POST", m.base+"schedules", sched, view), http.StatusForbidden, "view_only"},
	} {
		if rec := serve(m.h, c.req); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}
	for _, p := range []string{"schedules/", "schedules/a/missed/x", "schedules/a/x", "schedulesx", "schedule", "schedule-preview/x", "schedule-previews",
		"schedule-proposals/a/b", "schedule-proposal", "pr-triggers/a/b", "pr-triggers/a/reviewers/x", "schedules/a/reviewers", "pr-triggers/legacy/x", "pr-triggersx", "pr-trigger",
		"pr-trigger-proposals/a/b", "pr-trigger-proposal", "pr-trigger-authors/x", "pr-trigger-matches/x", "pr-trigger-"} {
		if rec := serve(m.h, apiRequest("GET", m.base+p, "")); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "machine_route_forbidden") {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
	if list, _, _, _ := m.machine.schedules.list(); len(list) != 0 {
		t.Errorf("made by a refused request: %+v", list)
	}
}
