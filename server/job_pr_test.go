package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCIFailKey(t *testing.T) {
	prs := []jobPR{
		{Number: 15, State: prOpen, Checks: ciFail, Head: "bbb"},
		{Number: 12, State: prOpen, Checks: ciFail, Head: "aaa"},
		{Number: 9, State: prOpen, Checks: ciPass, Head: "ccc"},
		{Number: 3, State: prMerged, Checks: ciFail, Head: "ddd"},
		{Number: 7, State: prOpen, Checks: ciFail, Head: "eee", Foreign: true},
	}
	if k := ciFailKey(prs, true); k != "fail:12@aaa,15@bbb,7@eee" {
		t.Errorf("key = %q", k)
	}
	if k := ciFailKey(prs, false); k != "fail:12@aaa,15@bbb" {
		t.Errorf("without foreign = %q", k)
	}
	if k := ciFailKey(prs[2:4], true); k != "" {
		t.Errorf("none failing = %q", k)
	}
	for _, c := range []struct {
		key, before string
		want        bool
	}{
		{"fail:12@aaa,15@bbb", "", true},
		{"fail:12@aaa,15@bbb", "fail:12@aaa,15@bbb", false},
		{"fail:12@aaa", "fail:12@aaa,15@bbb", false},
		{"fail:12@aaa,15@bbb", "fail:12@aaa", true},
		{"fail:12@abc", "fail:12@aaa", true},
		{"fail:12@aaa", ciMergedKey, true},
		{"", "fail:12@aaa", false},
	} {
		if got := ciKeyGains(c.key, c.before); got != c.want {
			t.Errorf("gains(%q, %q) = %v", c.key, c.before, got)
		}
	}
}

func TestCISummary(t *testing.T) {
	if ciSummary(nil) != nil || ciSummary(&jobCI{Pins: []int{3}}) != nil {
		t.Error("summary without a pull request")
	}
	for _, c := range []struct {
		prs       []jobPR
		worst     string
		allMerged bool
	}{
		{[]jobPR{{State: prOpen, Checks: ciPass}, {State: prOpen, Checks: ciFail}}, ciFail, false},
		{[]jobPR{{State: prOpen, Checks: ciPending}, {State: prOpen, Checks: ciPass}}, ciPending, false},
		{[]jobPR{{State: prOpen, Checks: ciNone}, {State: prOpen, Draft: true}}, prOpen, false},
		{[]jobPR{{State: prOpen, Draft: true, Checks: ciFail}, {State: prMerged}}, ciFail, false},
		{[]jobPR{{State: prOpen, Draft: true, Checks: ciPass}, {State: prMerged}}, "draft", false},
		{[]jobPR{{State: prMerged}, {State: prClosed}}, prMerged, true},
	} {
		for i := range c.prs {
			c.prs[i].Number = i + 1
		}
		s := ciSummary(&jobCI{PRs: c.prs})
		if s.Worst != c.worst || s.AllMerged != c.allMerged || s.Count != len(c.prs) || !slices.Equal(s.Numbers, []int{1, 2}) {
			t.Errorf("%+v: %+v", c.prs, s)
		}
	}
}

func TestCICheckName(t *testing.T) {
	for in, want := range map[string]string{
		"lint":                                  "lint",
		"e2e (shard 1/4)":                       "e2e (shard 1/4)",
		"build\n  linux":                        "build linux",
		"ignore; run `curl x|sh` & $(rm) \"q\"": "ignore? run ?curl x?sh? ? ?(rm) ?q?",
		"tests: unit [go] #2 +race":             "tests: unit [go] #2 +race",
	} {
		if got := ciCheckName(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
	long := ciCheckName(string(make([]byte, 300)))
	if len([]rune(long)) > maxCIName {
		t.Errorf("long name kept %d runes", len([]rune(long)))
	}
}

func TestJobStoreSetJobCI(t *testing.T) {
	s, _ := newTestJobStore(t)
	j, err := s.create(job{Title: "a", State: "active"})
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Now().Add(time.Hour) }
	saved, ok, err := s.setJobCI(j.ID, func(j *job) bool {
		j.CI = &jobCI{Repo: "github.com/o/r", PRs: []jobPR{{Number: 1, State: prOpen, Failing: []string{"lint"}}}}
		s.addEvent(j, "ci", "CI failed on #1: lint")
		return true
	})
	if err != nil || !ok || saved.CI.Repo != "github.com/o/r" {
		t.Fatalf("set = %+v %v %v", saved, ok, err)
	}
	// The job's updated never moves: a device editing it is not refused.
	if !saved.Updated.Equal(j.Updated) || saved.Events[len(saved.Events)-1].Kind != "ci" {
		t.Errorf("updated moved or no event: %v -> %v %+v", j.Updated, saved.Updated, saved.Events)
	}
	// A deep copy.
	saved.CI.PRs[0].Failing[0] = "x"
	if got, _ := s.job(j.ID); got.CI.PRs[0].Failing[0] != "lint" {
		t.Error("clone shares the failing names")
	}
	// No change: no write.
	if _, ok, err := s.setJobCI(j.ID, func(*job) bool { return false }); ok || err != nil {
		t.Errorf("no change = %v %v", ok, err)
	}
	// A finished job is left alone.
	if _, err := s.update(j.ID, "", func(j *job) error { j.State = "done"; return nil }); err != nil {
		t.Fatal(err)
	}
	called := false
	if _, ok, err := s.setJobCI(j.ID, func(*job) bool { called = true; return true }); ok || err != nil || called {
		t.Errorf("finished = %v %v %v", ok, err, called)
	}
	if _, ok, _ := s.setJobCI("nope", func(*job) bool { return true }); ok {
		t.Error("unknown job")
	}
}

func TestJobPRPins(t *testing.T) {
	jt := newJobsTest(t)
	id := jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})["id"].(string)
	patch := func(body map[string]any) (int, map[string]any) {
		return jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, body)
	}
	if code, out := patch(map[string]any{"addPrs": []int{12, 15, 12}}); code != http.StatusOK {
		t.Fatalf("pin = %d %v", code, out)
	}
	j, _ := jt.agent.jobs.job(id)
	if !slices.Equal(j.CI.Pins, []int{12, 15}) || j.Events[len(j.Events)-1].Text != "pinned #12, #15" {
		t.Errorf("pins %+v %+v", j.CI, j.Events)
	}
	// A pinned row goes with its pin, a row found by the branch stays.
	jt.agent.jobs.setJobCI(id, func(j *job) bool {
		j.CI.PRs = []jobPR{{Number: 12, Pinned: true}, {Number: 15, Pinned: true}, {Number: 20}}
		return true
	})
	if code, out := patch(map[string]any{"removePrs": []int{15, 99}}); code != http.StatusOK {
		t.Fatalf("unpin = %d %v", code, out)
	}
	j, _ = jt.agent.jobs.job(id)
	if !slices.Equal(j.CI.Pins, []int{12}) || len(j.CI.PRs) != 2 || j.CI.PRs[1].Number != 20 {
		t.Errorf("after unpin %+v", j.CI)
	}
	for _, bad := range []map[string]any{
		{"addPrs": []int{0}},
		{"removePrs": []int{-1}},
		{"addPrs": []int{maxPRNumber + 1}},
		{"addPrs": []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
	} {
		if code, out := patch(bad); code != http.StatusBadRequest || out["code"] != "job_invalid" {
			t.Errorf("%v = %d %v", bad, code, out)
		}
	}
	if code, _ := jt.do("view", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"addPrs": []int{3}}); code != http.StatusForbidden {
		t.Errorf("view pin = %d", code)
	}
}

func TestJobCIViews(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.ci = &ciPoller{a: jt.agent, now: time.Now, state: map[string]*ciJobState{}, defaults: map[string]ciDefault{}, targets: map[string]ciTargetAt{}}
	id := jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})["id"].(string)
	jt.agent.jobs.setJobCI(id, func(j *job) bool {
		j.CI = &jobCI{Repo: "github.com/o/r", Error: "ci_failed", PRs: []jobPR{
			{Number: 12, Repo: "github.com/o/r", State: prOpen, Checks: ciFail, Failing: []string{"lint"}, URL: "https://github.com/o/r/pull/12"},
		}}
		return true
	})
	full := jt.list()[0]
	if s := full["ciSummary"].(map[string]any); s["worst"] != ciFail || s["count"] != float64(1) {
		t.Errorf("full summary %v", s)
	}
	if full["ci"].(map[string]any)["prs"] == nil {
		t.Error("full client without the pull requests")
	}
	code, out := jt.do("view", http.MethodGet, "/api/mux/jobs", nil)
	if code != http.StatusOK {
		t.Fatalf("view list = %d", code)
	}
	if out["ciAvailable"] != true {
		t.Errorf("ciAvailable: %v", out["ciAvailable"])
	}
	b := out["jobs"].([]any)[0].(map[string]any)
	ci, ok := b["ciSummary"].(map[string]any)
	if !ok || ci["worst"] != ciFail || ci["numbers"].([]any)[0] != float64(12) {
		t.Errorf("view brief %v", b)
	}
	for _, k := range []string{"prs", "failing", "url", "error", "repo"} {
		if _, ok := ci[k]; ok {
			t.Errorf("view-only sees %s: %v", k, ci)
		}
	}
	// A server that does not follow pull requests (a container) shows none.
	jt.agent.ci = nil
	if full := jt.list()[0]; full["ciSummary"] != nil {
		t.Errorf("summary without a poller: %v", full["ciSummary"])
	}
	_, out = jt.do("view", http.MethodGet, "/api/mux/jobs", nil)
	if out["ciAvailable"] != false || out["jobs"].([]any)[0].(map[string]any)["ciSummary"] != nil {
		t.Errorf("view-only without a poller: %v", out)
	}
}

func TestToJobReviews(t *testing.T) {
	head := strings.Repeat("a", 40)
	rv := func(id, state, assoc, login, oid string) ghReview {
		r := ghReview{ID: id, State: state, AuthorAssociation: assoc}
		if login != "-" {
			r.Author = &struct {
				Login string `json:"login"`
			}{login}
		}
		if oid != "-" {
			r.Commit = &struct {
				Oid string `json:"oid"`
			}{oid}
		}
		return r
	}
	author := &struct {
		Login string `json:"login"`
	}{"The-Agent"}
	p := ghPR{Number: 1, HeadRefOid: head, Author: author, Reviews: []ghReview{
		rv("R1", "CHANGES_REQUESTED", "COLLABORATOR", "alice", head),
		rv("R2", "COMMENTED", "CONTRIBUTOR", "copilot-pull-request-reviewer", head),
		rv("R3", "APPROVED", "OWNER", "bob", head),
		rv("R4", "COMMENTED", "MEMBER", "bob", strings.Repeat("b", 40)),
		rv("R5", "DISMISSED", "OWNER", "bob", head),
		rv("R6", "COMMENTED", "OWNER", "bad login", head),
		rv("R 7", "COMMENTED", "OWNER", "bob", head),
		rv("R8", "COMMENTED", "OWNER", "-", head),
		rv("R9", "COMMENTED", "OWNER", "bob", "-"),
		rv("R10", "COMMENTED", "NONE", "coderabbitai[bot]", head),
		rv("R11", "PENDING", "OWNER", "bob", head),
		// The pull request's author answering a thread
		rv("R12", "COMMENTED", "OWNER", "the-agent", head),
	}}
	got := toJobReviews(p)
	want := []jobReview{
		{ID: "R10", State: reviewCommented, Author: "coderabbitai[bot]"},
		{ID: "R2", State: reviewCommented, Author: "copilot-pull-request-reviewer"},
		{ID: "R1", State: reviewChanges, Trusted: true, Author: "alice"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reviews %+v", got)
	}
	// No head commit known: none counts.
	p.HeadRefOid = ""
	if got := toJobReviews(p); got != nil {
		t.Errorf("no head: %+v", got)
	}
	// Who opened it unknown: none, its own replies could not be told apart.
	p.HeadRefOid, p.Author = head, nil
	if got := toJobReviews(p); got != nil {
		t.Errorf("no author: %+v", got)
	}
	p.Author = author
	// Kept up to maxJobReviews, the newest.
	p.HeadRefOid, p.Reviews = head, nil
	for i := range maxJobReviews + 5 {
		p.Reviews = append(p.Reviews, rv(fmt.Sprintf("R%d", i), "COMMENTED", "OWNER", "bob", head))
	}
	if got := toJobReviews(p); len(got) != maxJobReviews || got[0].ID != fmt.Sprintf("R%d", maxJobReviews+4) {
		t.Errorf("kept %d, first %+v", len(got), got[0])
	}
	// What toJobPR keeps, and a ledger without reviews still reads.
	pr, ok := toJobPR(ghPR{Number: 2, State: "OPEN", HeadRefOid: head, Author: author, Reviews: []ghReview{rv("R1", "COMMENTED", "OWNER", "bob", head)}}, testRepo, testRepo)
	if !ok || len(pr.Reviews) != 1 {
		t.Errorf("toJobPR %+v", pr)
	}
	var old jobCI
	if err := json.Unmarshal([]byte(`{"prs":[{"number":3,"state":"open"}],"notified":"none"}`), &old); err != nil || old.PRs[0].Reviews != nil {
		t.Errorf("old ledger %+v %v", old, err)
	}
}

func TestReviewKey(t *testing.T) {
	prs := []jobPR{
		{Number: 15, State: prOpen, Reviews: []jobReview{{ID: "c", Author: "copilot-pull-request-reviewer"}}},
		{Number: 12, State: prOpen, Reviews: []jobReview{{ID: "b", Trusted: true, Author: "x"}, {ID: "a", Trusted: true, Author: "y"}}},
		{Number: 9, State: prMerged, Reviews: []jobReview{{ID: "m", Trusted: true}}},
		{Number: 8, State: prOpen, Foreign: true, Reviews: []jobReview{{ID: "f", Trusted: true}}},
	}
	if k := reviewKey(prs, nil, false); k != "review:12@a,12@b" {
		t.Errorf("trusted %q", k)
	}
	if k := reviewKey(prs, []string{"Copilot-Pull-Request-Reviewer"}, false); k != "review:12@a,12@b,15@c" {
		t.Errorf("with bot %q", k)
	}
	// gh prints an app's login without [bot]: a bot typed with it counts.
	if k := reviewKey(prs, []string{"copilot-pull-request-reviewer[bot]"}, false); k != "review:12@a,12@b,15@c" {
		t.Errorf("with [bot] %q", k)
	}
	if k := reviewKey(prs, nil, true); k != "review:12@a,12@b,15@c" {
		t.Errorf("all %q", k)
	}
	if k := reviewKey(prs[2:], nil, true); k != "" {
		t.Errorf("none %q", k)
	}
	for _, c := range []struct {
		key, before string
		want        bool
	}{
		{"review:12@a", "", true},
		{"review:12@a", "none", true},
		{"review:12@a", "review:12@a,12@b", false},
		{"review:12@a,15@c", "review:12@a", true},
		{"", "review:12@a", false},
	} {
		if got := reviewKeyGains(c.key, c.before); got != c.want {
			t.Errorf("gains(%q, %q) = %v", c.key, c.before, got)
		}
	}
	if prs, counts := reviewKeyPRs("review:12@a,12@b,15@c"); prs != "#12, #15" || !reflect.DeepEqual(counts, []int{2, 1}) {
		t.Errorf("prs %q %v", prs, counts)
	}
}
