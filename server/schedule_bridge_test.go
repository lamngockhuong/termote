package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// bridgeSavers are the origins of another Termote's requests that may save a
// schedule or a trigger here: a full browser signed in there.
var bridgeSavers = []string{"bridge-full:password", "bridge-full:device"}

// bridgeOthers are the full ones that may not.
var bridgeOthers = []string{"bridge", "bridge-full:none", "bridge-full:basic", "bridge-full:socket"}

func scheduleJSON(patch map[string]any) map[string]any {
	in := map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": "go",
		"run": map[string]any{"kind": "claude"}}
	maps.Copy(in, patch)
	return in
}

// Over the bridge a full client reads, removes and dismisses, a browser
// signed in there alone saves, and that Termote's CLI alone proposes.
func TestScheduleRoutesOverTheBridge(t *testing.T) {
	s := newScheduleTest(t)
	updatedOf := func(id string) string { return s.sched(id).Updated.Format(time.RFC3339Nano) }
	missed := func(id string) {
		s.st.update(id, "", func(sc *schedule) error {
			sc.Missed = &scheduleMissed{At: utcAt(1, 0, 0), Count: 1, Reason: missedLate}
			return nil
		})
	}
	for _, as := range bridgeSavers {
		code, out := s.do(as, http.MethodPost, schedulesRoute, scheduleJSON(nil))
		if code != http.StatusOK {
			t.Fatalf("%s create = %d %v", as, code, out)
		}
		id := out["schedule"].(map[string]any)["id"].(string)
		if sc := s.sched(id); !sc.approved() {
			t.Errorf("%s: not approved %+v", as, sc.Run.Approval)
		}
		if code, out := s.do(as, http.MethodPut, schedulesRoute+"/"+id, scheduleJSON(map[string]any{"title": "B", "updated": updatedOf(id)})); code != http.StatusOK {
			t.Errorf("%s change = %d %v", as, code, out)
		}
		missed(id)
		if code, out := s.do(as, http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run")); code != http.StatusOK {
			t.Errorf("%s run = %d %v", as, code, out)
		}
		if _, out := s.do(as, http.MethodGet, schedulesRoute, nil); out["canGrant"] != true {
			t.Errorf("%s canGrant = %v", as, out["canGrant"])
		}
	}
	id := s.add(nil)["id"].(string)
	for _, as := range bridgeOthers {
		if code, out := s.do(as, http.MethodPut, schedulesRoute+"/"+id, scheduleJSON(map[string]any{"updated": updatedOf(id)})); code != http.StatusForbidden || out["code"] != "run_user_only" {
			t.Errorf("%s change = %d %v", as, code, out)
		}
		missed(id)
		if code, out := s.do(as, http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "run")); code != http.StatusForbidden || out["code"] != "run_user_only" {
			t.Errorf("%s run = %d %v", as, code, out)
		}
		if code, out := s.do(as, http.MethodGet, schedulesRoute, nil); code != http.StatusOK || out["canGrant"] != false {
			t.Errorf("%s list = %d %v", as, code, out)
		}
	}
	// The write role is enough for what only takes runs away
	for _, as := range slices.Concat(bridgeSavers, bridgeOthers) {
		id := s.add(nil)["id"].(string)
		missed(id)
		if code, out := s.do(as, http.MethodPost, schedulesRoute+"/"+id+"/missed", s.missedBody(id, "skip")); code != http.StatusOK {
			t.Errorf("%s skip = %d %v", as, code, out)
		}
		if code, out := s.do(as, http.MethodDelete, schedulesRoute+"/"+id+"?updated="+updatedOf(id), nil); code != http.StatusOK {
			t.Errorf("%s remove = %d %v", as, code, out)
		}
		if code, out := s.do(as, http.MethodGet, schedulePreviewRoute+"?cron=0+3+*+*+*&timezone=UTC", nil); code != http.StatusOK {
			t.Errorf("%s preview = %d %v", as, code, out)
		}
		_, out := s.do("socket", http.MethodPost, scheduleProposalRoute, scheduleJSON(nil))
		if code, out := s.do(as, http.MethodDelete, scheduleProposalRoute+"/"+out["id"].(string), nil); code != http.StatusOK {
			t.Errorf("%s dismiss = %d %v", as, code, out)
		}
		code, out := s.do(as, http.MethodPost, scheduleProposalRoute, scheduleJSON(nil))
		if as == "bridge-full:socket" {
			if code != http.StatusOK {
				t.Errorf("%s propose = %d %v", as, code, out)
			}
			s.do("full", http.MethodDelete, scheduleProposalRoute+"/"+out["id"].(string), nil)
		} else if code != http.StatusForbidden || out["code"] != "cli_only" {
			t.Errorf("%s propose = %d %v", as, code, out)
		}
	}
	// A view role there reaches none of them
	for _, as := range []string{"bridge-view:password", "bridge-view:device", "bridge-view:socket"} {
		for _, r := range [][2]string{{"GET", schedulesRoute}, {"POST", schedulesRoute}, {"PUT", schedulesRoute + "/" + id}, {"DELETE", schedulesRoute + "/" + id},
			{"POST", schedulesRoute + "/" + id + "/missed"}, {"GET", schedulePreviewRoute}, {"POST", scheduleProposalRoute}, {"DELETE", scheduleProposalRoute + "/x"}} {
			if code, out := s.do(as, r[0], r[1], scheduleJSON(nil)); code != http.StatusForbidden {
				t.Errorf("%s %v = %d %v", as, r, code, out)
			}
		}
	}
}

func TestPRTriggerRoutesOverTheBridge(t *testing.T) {
	pt := newPRTriggerTest(t)
	pt.gh.reply("repo view github.com/o/r --json=defaultBranchRef", fakeGhReply{Out: `{"defaultBranchRef":{"name":"trunk"}}`})
	for _, as := range bridgeSavers {
		code, out := pt.do(as, http.MethodPost, prTriggersRoute, triggerBody(nil))
		if code != http.StatusOK {
			t.Fatalf("%s create = %d %v", as, code, out)
		}
		id := out["trigger"].(map[string]any)["id"].(string)
		in := triggerBody(map[string]any{"title": "B", "updated": pt.viewTrigger(id)["updated"]})
		if code, out := pt.do(as, http.MethodPut, prTriggersRoute+"/"+id, in); code != http.StatusOK {
			t.Errorf("%s change = %d %v", as, code, out)
		}
	}
	for _, as := range slices.Concat(bridgeSavers, bridgeOthers) {
		v := pt.addTrigger(nil)
		path := prTriggersRoute + "/" + v["id"].(string)
		if !slices.Contains(bridgeSavers, as) {
			if code, out := pt.do(as, http.MethodPut, path, triggerBody(map[string]any{"updated": v["updated"]})); code != http.StatusForbidden || out["code"] != "run_user_only" {
				t.Errorf("%s change = %d %v", as, code, out)
			}
		}
		if code, out := pt.do(as, http.MethodGet, prTriggersRoute, nil); code != http.StatusOK || out["canGrant"] != slices.Contains(bridgeSavers, as) {
			t.Errorf("%s list = %d %v", as, code, out)
		}
		if code, out := pt.do(as, http.MethodGet, prTriggersDefaultRoute+"?workspace=w1", nil); code != http.StatusOK || out["base"] != "trunk" {
			t.Errorf("%s default base = %d %v", as, code, out)
		}
		if code, out := pt.do(as, http.MethodDelete, prTriggersLegacyRoute, nil); code != http.StatusOK {
			t.Errorf("%s legacy = %d %v", as, code, out)
		}
		if code, out := pt.do(as, http.MethodDelete, path+"?updated="+v["updated"].(string), nil); code != http.StatusOK {
			t.Errorf("%s remove = %d %v", as, code, out)
		}
	}
	for _, r := range [][2]string{{"GET", prTriggersRoute}, {"POST", prTriggersRoute}, {"PUT", prTriggersRoute + "/x"}, {"DELETE", prTriggersRoute + "/x"},
		{"DELETE", prTriggersLegacyRoute}, {"GET", prTriggersDefaultRoute}} {
		if code, out := pt.do("bridge-view:device", r[0], r[1], triggerBody(nil)); code != http.StatusForbidden {
			t.Errorf("view %v = %d %v", r, code, out)
		}
	}
}

// A create sent again under its form's id answers the schedule the first one
// made, with its proposal gone too; other content under that id is refused.
func TestScheduleCreateAgain(t *testing.T) {
	s := newScheduleTest(t)
	const id = "00000000000000aa"
	_, out := s.do("socket", http.MethodPost, scheduleProposalRoute, scheduleJSON(nil))
	in := scheduleJSON(map[string]any{"id": id, "proposal": out["id"]})
	logs := captureLogs(t)
	for i := range 2 {
		code, out := s.do("full", http.MethodPost, schedulesRoute, in)
		if v, _ := out["schedule"].(map[string]any); code != http.StatusOK || v["id"] != id {
			t.Fatalf("create %d = %d %v", i, code, out)
		}
	}
	if n := strings.Count(logs.String(), "schedule_created"); n != 1 {
		t.Errorf("%d audit lines: %s", n, logs)
	}
	for name, patch := range map[string]map[string]any{"title": {"title": "Other"}, "cron": {"cron": "0 4 * * *"}, "zone": {"timezone": "Asia/Tokyo"},
		"keep": {"keep": 9}, "off": {"enabled": false}, "repository": {"workspace": "w2"}, "prompt": {"prompt": "stop"}} {
		patch["id"] = id
		if code, out := s.do("full", http.MethodPost, schedulesRoute, scheduleJSON(patch)); code != http.StatusConflict || out["code"] != "schedule_changed" {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if list, _, _, _ := s.st.list(); len(list) != 1 {
		t.Errorf("%d schedules", len(list))
	}
	if code, out := s.do("full", http.MethodPost, schedulesRoute, scheduleJSON(map[string]any{"id": id, "cron": "nope"})); code != http.StatusBadRequest {
		t.Errorf("invalid again = %d %v", code, out)
	}
	for _, bad := range []string{"x", "../../etc/passwd", "00000000000000AG", strings.Repeat("a", 17)} {
		if code, out := s.do("full", http.MethodPost, schedulesRoute, scheduleJSON(map[string]any{"id": bad})); code != http.StatusBadRequest || out["code"] != "schedule_invalid" {
			t.Errorf("id %q = %d %v", bad, code, out)
		}
	}
}

// The same for a trigger, which asks GitHub for its authors once only.
func TestPRTriggerCreateAgain(t *testing.T) {
	pt := newPRTriggerTest(t)
	const id = "00000000000000bb"
	in := triggerBody(map[string]any{"id": id, "authors": []string{"alice", "dependabot"}})
	for i := range 2 {
		in["authors"] = [][]string{{"alice", "dependabot"}, {"@Dependabot", "ALICE"}}[i]
		code, out := pt.do("full", http.MethodPost, prTriggersRoute, in)
		if v, _ := out["trigger"].(map[string]any); code != http.StatusOK || v["id"] != id {
			t.Fatalf("create %d = %d %v", i, code, out)
		}
	}
	if n := pt.gh.callsOf("api --method=GET --hostname=github.com users/"); n != 2 {
		t.Errorf("%d logins read", n)
	}
	for name, patch := range map[string]map[string]any{"title": {"title": "Other"}, "base": {"base": "dev"}, "drafts": {"drafts": true},
		"rereview": {"rereview": false}, "quiet": {"quietMinutes": 30}, "rounds": {"maxRounds": 2}, "off": {"enabled": false},
		"fewer authors": {"authors": []string{"alice"}}, "new author": {"authors": []string{"alice", "dependabot", "bob"}}, "prompt": {"prompt": "stop"}} {
		body := maps.Clone(in)
		maps.Copy(body, patch)
		if code, out := pt.do("full", http.MethodPost, prTriggersRoute, body); code != http.StatusConflict || out["code"] != "pr_trigger_changed" {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	bad := maps.Clone(in)
	bad["base"] = "a..b"
	if code, out := pt.do("full", http.MethodPost, prTriggersRoute, bad); code != http.StatusBadRequest {
		t.Errorf("invalid again = %d %v", code, out)
	}
	if code, out := pt.do("full", http.MethodPost, prTriggersRoute, triggerBody(map[string]any{"id": "x"})); code != http.StatusBadRequest || out["code"] != "pr_trigger_invalid" {
		t.Errorf("bad id = %d %v", code, out)
	}
	if list, _, _ := pt.st.triggers(); len(list) != 1 {
		t.Errorf("%d triggers", len(list))
	}
}

// Sent again once its workspace is closed and its agent gone, a create still
// answers the entry it made; a new one, or other content, is refused.
func TestCreateAgainWorkspaceClosed(t *testing.T) {
	pt := newPRTriggerTest(t)
	const id = "00000000000000dd"
	sc := scheduleJSON(map[string]any{"id": id})
	tr := triggerBody(map[string]any{"id": id})
	for route, in := range map[string]map[string]any{schedulesRoute: sc, prTriggersRoute: tr} {
		if code, out := pt.do("full", http.MethodPost, route, in); code != http.StatusOK {
			t.Fatalf("%s = %d %v", route, code, out)
		}
	}
	pt.setGroups()
	pt.snapshot()
	unattendedFor = func(Mux, string) unattended { return unattended{} }
	for route, in := range map[string]map[string]any{schedulesRoute: sc, prTriggersRoute: tr} {
		if code, out := pt.do("full", http.MethodPost, route, in); code != http.StatusOK {
			t.Errorf("%s again = %d %v", route, code, out)
		}
		for name, c := range map[string]struct {
			patch map[string]any
			code  int
		}{"other content": {map[string]any{"title": "Other"}, http.StatusConflict}, "no workspace": {map[string]any{"workspace": ""}, http.StatusConflict},
			"a new one": {map[string]any{"id": "00000000000000ee"}, http.StatusConflict}} {
			body := maps.Clone(in)
			maps.Copy(body, c.patch)
			code, out := pt.do("full", http.MethodPost, route, body)
			if code != c.code || (name == "a new one") != (out["code"] == "schedule_no_repo") {
				t.Errorf("%s %s = %d %v", route, name, code, out)
			}
		}
		if code, _ := pt.do("cli", http.MethodPost, route, in); code == http.StatusOK {
			t.Errorf("%s again from the CLI = %d", route, code)
		}
	}
}

// Two of the same create at once, both past the first look: one trigger.
func TestPRTriggerCreateAtOnce(t *testing.T) {
	pt := newPRTriggerTest(t)
	pt.gh.reply("api --method=GET --hostname=github.com users/alice --jq="+ghUserJq, fakeGhReply{Out: `{"id":101,"login":"alice","type":"User"}`, SleepMS: 300})
	type answer struct {
		code int
		out  map[string]any
	}
	send := func(title string) chan answer {
		c := make(chan answer, 1)
		go func() {
			code, out := pt.do("full", http.MethodPost, prTriggersRoute, triggerBody(map[string]any{"id": "00000000000000cc", "title": title}))
			c <- answer{code, out}
		}()
		return c
	}
	a, b, other := send("Reviews"), send("Reviews"), send("Else")
	codes := []int{(<-a).code, (<-b).code, (<-other).code}
	if list, _, _ := pt.st.triggers(); len(list) != 1 {
		t.Fatalf("%d triggers after %v", len(list), codes)
	}
	if codes[0] != codes[1] || codes[0] == codes[2] {
		t.Errorf("answers %v", codes)
	}
}

// A proposal says which Termote it came from, and one proposed again while
// the first waits is that first one, so it pushes no other out.
func TestScheduleProposalFromAndAgain(t *testing.T) {
	s := newScheduleTest(t)
	const instance = "0123456789abcdef"
	propose := func(by string, body map[string]any) string {
		t.Helper()
		b, _ := json.Marshal(body)
		req := onBridge(apiRequest(http.MethodPost, scheduleProposalRoute, string(b)))
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "socket", OriginBy: by}))
		rec := serve(s.mux, req)
		var out struct{ ID string }
		if json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK {
			t.Fatalf("propose: %d %s", rec.Code, rec.Body)
		}
		return out.ID
	}
	logs := captureLogs(t)
	named := propose(instance+"/cli", scheduleJSON(nil))
	unnamed := propose("", scheduleJSON(map[string]any{"title": "Weekly"}))
	_, out := s.do("socket", http.MethodPost, scheduleProposalRoute, scheduleJSON(map[string]any{"title": "Local"}))
	local := out["id"].(string)
	from := map[string]any{}
	_, out = s.do("full", http.MethodGet, schedulesRoute, nil)
	for _, p := range out["proposals"].([]any) {
		m := p.(map[string]any)
		from[m["id"].(string)] = m["from"]
	}
	if want := map[string]any{named: "origin:" + instance, unnamed: "origin", local: nil}; !maps.Equal(from, want) {
		t.Errorf("from %v, want %v", from, want)
	}
	if !strings.Contains(logs.String(), `from="origin:`+instance+`"`) {
		t.Errorf("audit %s", logs)
	}
	s.takeAlerts()
	for range maxScheduleProposals {
		if id := propose(instance+"/cli", scheduleJSON(map[string]any{"keep": scheduleKeep})); id != named {
			t.Fatalf("again = %s, want %s", id, named)
		}
	}
	if _, props, _, _ := s.st.list(); len(props) != 3 {
		t.Errorf("%d proposals", len(props))
	}
	if got := s.takeAlerts(); len(got) != 0 {
		t.Errorf("alerts for a repeat %v", got)
	}
	// Another repository's, or one after the first expired, is a new one
	if id := propose("", scheduleJSON(map[string]any{"workspace": "w2"})); id == named {
		t.Error("another repository's proposal taken for the first")
	}
	s.clock = s.clock.Add(scheduleProposalTTL + time.Minute)
	if id := propose("", scheduleJSON(nil)); id == named {
		t.Error("an expired proposal answered")
	}
}

// from is an addition to the file: a file without it reads as this machine's
// own, and one with it keeps its format, which an older Termote writes.
func TestScheduleProposalFromFormat(t *testing.T) {
	dir := t.TempDir()
	st, err := newScheduleStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := func(from string) string {
		return fmt.Sprintf(`{"v":1,"schedules":[],"proposals":[{"id":"00000000000000aa","input":{"title":"A"}%s,"created":"2026-12-01T00:00:00Z","expires":"2999-01-01T00:00:00Z"}]}`, from)
	}
	for from, want := range map[string]string{"": "", `,"from":"origin"`: "origin"} {
		if err := os.WriteFile(filepath.Join(dir, schedulesFile), []byte(p(from)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := st.change(func(*scheduleFile) error { return nil }); err != nil {
			t.Fatal(err)
		}
		f, newer, err := st.read()
		if err != nil || newer || f.V != 1 || len(f.Proposals) != 1 || f.Proposals[0].From != want {
			t.Errorf("%q read as %+v %v %v", from, f, newer, err)
		}
	}
}

// A client that saved from a linked worktree's workspace is told every
// workspace open on the repository, not only the one a run would take.
func TestOpenRepoGroups(t *testing.T) {
	repos := []groupRepo{{id: "w2", repo: "/r", linked: true}, {id: "w1", repo: "/r"}, {id: "w3", repo: "/other"}, {id: "w4"}}
	if got := openRepoGroups(repos, "/r"); !slices.Equal(got, []string{"w2", "w1"}) {
		t.Errorf("several = %v", got)
	}
	for _, repo := range []string{"/other", "/none", ""} {
		if got := openRepoGroups(repos, repo); got != nil {
			t.Errorf("%q = %v", repo, got)
		}
	}
	a := &agentAPI{}
	if v := a.viewSchedule(schedule{Repo: "/r"}, nil, repos); v.Workspace != "w1" || len(v.Workspaces) != 2 {
		t.Errorf("schedule = %+v", v)
	}
	if v := a.viewPRTrigger(prTrigger{Repo: "/r"}, nil, repos); v.Workspace != "w1" || len(v.Workspaces) != 2 {
		t.Errorf("trigger = %+v", v)
	}
}
