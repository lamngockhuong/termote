package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCIMessage(t *testing.T) {
	prs := []jobPR{
		{Number: 12, Repo: "github.com/o/r", State: prOpen, Checks: ciFail, Failing: []string{"lint", `e2e "x"`}, FailRun: 456},
		{Number: 13, Repo: "github.com/o/r", State: prOpen, Checks: ciPass},
		{Number: 14, Repo: "github.com/o/r", State: prOpen, Checks: ciFail, Foreign: true, Failing: []string{"evil"}},
		{Number: 15, Repo: "github.com/up/r", State: prOpen, Checks: ciFail, Failing: []string{"a", "b", "c", "d", "e", "f", "g"}},
	}
	want := `CI failed on PR #12: "lint", "e2e ?x?"; PR #15: "a", "b", "c", "d", "e", (2 more). ` +
		`Read the failures with gh pr checks 12 and gh run view 456 --log-failed; gh pr checks 15 --repo github.com/up/r, fix them and push.`
	if got := ciMessage(prs, false, true, "github.com/o/r"); got != want {
		t.Errorf("message\n got %s\nwant %s", got, want)
	}
	if got := ciMessage(prs, true, true, "github.com/o/r"); !strings.Contains(got, "PR #14") {
		t.Errorf("with foreign: %s", got)
	}
	// Under a grant: no check name, which a third party may have written.
	wantAuto := `CI failed on PR #12; PR #15. Read the failures with gh pr checks 12 and gh run view 456 --log-failed; ` +
		`gh pr checks 15 --repo github.com/up/r, fix them and push.`
	if got := ciMessage(prs, false, false, "github.com/o/r"); got != wantAuto {
		t.Errorf("auto message\n got %s\nwant %s", got, wantAuto)
	}
	if ciMessage(prs[1:2], true, true, "") != "" {
		t.Error("message without a failure")
	}
	if ciKeyPRs("fail:12@aaa,15@bbb") != "#12, #15" {
		t.Error("ciKeyPRs")
	}
}

// ciSendTest is a job given to the fake's agent, its pull requests set by
// hand, and a poller to answer the ci route.
func newCISendTest(t *testing.T) (*jobsTest, string) {
	t.Helper()
	shortConfirm(t)
	jt := newJobsTest(t)
	jt.agent.ci = &ciPoller{a: jt.agent, now: time.Now, state: map[string]*ciJobState{}, defaults: map[string]ciDefault{}, targets: map[string]ciTargetAt{}}
	id := jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})["id"].(string)
	setFailing(t, jt, id, "aaa")
	return jt, id
}

func setFailing(t *testing.T, jt *jobsTest, id, head string, more ...jobPR) {
	t.Helper()
	_, _, err := jt.agent.jobs.setJobCI(id, func(j *job) bool {
		if j.CI == nil {
			j.CI = &jobCI{Repo: "github.com/o/r", Notified: ciNoneKey}
		}
		j.CI.PRs = append([]jobPR{{Number: 12, Repo: "github.com/o/r", State: prOpen, Checks: ciFail, Head: head, Failing: []string{"lint"}}}, more...)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestJobCIRoute(t *testing.T) {
	jt, id := newCISendTest(t)
	path := "/api/mux/jobs/" + id + "/ci"
	logs := captureLog(t)
	for _, as := range []string{"view", "bridge-view:password"} {
		if code, out := jt.do(as, http.MethodPost, path, map[string]any{"action": "send"}); code != http.StatusForbidden || out["code"] != "view_only" {
			t.Errorf("%s send = %d %v", as, code, out)
		}
	}
	if code, _ := jt.do("full", http.MethodPost, path, `{"action":"`+strings.Repeat("x", 2000)+`"}`); code != http.StatusRequestEntityTooLarge {
		t.Errorf("large body = %d", code)
	}
	if code, out := jt.do("full", http.MethodPost, path, map[string]any{"action": "merge"}); code != http.StatusBadRequest || out["code"] != "job_invalid" {
		t.Errorf("unknown action = %d %v", code, out)
	}
	if code, _ := jt.do("full", http.MethodGet, path, nil); code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", code)
	}
	code, out := jt.do("full", http.MethodPost, path, map[string]any{"action": "send"})
	if code != http.StatusOK || out["queued"] != false {
		t.Fatalf("send = %d %v", code, out)
	}
	want := `CI failed on PR #12: "lint". Read the failures with gh pr checks 12, fix them and push.`
	if len(jt.f.pasted) != 1 || jt.f.pasted[0] != want {
		t.Errorf("pasted %q", jt.f.pasted)
	}
	if !strings.Contains(logs.String(), `audit: ci_sent job="`+id+`" prs="#12" by="session:s" via="session"`) {
		t.Errorf("audit\n%s", logs)
	}
	j, _ := jt.agent.jobs.job(id)
	if j.CI.Sent != "fail:12@aaa" || j.Events[len(j.Events)-1].Text != "sent CI failure of #12" {
		t.Errorf("recorded %+v %+v", j.CI, j.Events[len(j.Events)-1])
	}
	// Nothing failing.
	jt.agent.jobs.setJobCI(id, func(j *job) bool { j.CI.PRs[0].Checks = ciPass; return true })
	if code, out := jt.do("socket", http.MethodPost, path, map[string]any{"action": "send"}); code != http.StatusConflict || out["code"] != "ci_nothing_failed" {
		t.Errorf("nothing failed = %d %v", code, out)
	}
	// Not followed on this server (a container).
	jt.agent.ci = nil
	if code, out := jt.do("full", http.MethodPost, path, map[string]any{"action": "refresh"}); code != http.StatusServiceUnavailable || out["code"] != "ci_unavailable" {
		t.Errorf("no poller = %d %v", code, out)
	}
}

func TestJobCISendRefusals(t *testing.T) {
	jt, id := newCISendTest(t)
	ctx := context.Background()
	// A draft in the box: refused, and what was recorded is given back.
	jt.f.mu.Lock()
	jt.f.screen = boxScreen("half typed")
	jt.f.mu.Unlock()
	if _, _, err := jt.agent.sendCI(ctx, id, "u", "", false); err == nil || !strings.Contains(err.Error(), "draft") {
		t.Fatalf("draft = %v", err)
	}
	j, _ := jt.agent.jobs.job(id)
	if j.CI.Sent != "" || j.Events[len(j.Events)-1].Kind != "ci_failed_send" || len(jt.f.pasted) != 0 {
		t.Errorf("after a refused send %+v %+v %q", j.CI, j.Events[len(j.Events)-1], jt.f.pasted)
	}
	// The pane runs another agent now.
	jt.f.mu.Lock()
	jt.f.screen = boxScreen("")
	jt.f.session.PID = 4242
	jt.f.mu.Unlock()
	if _, _, err := jt.agent.sendCI(ctx, id, "u", "", false); !errors.Is(err, errJobNoAgent) {
		t.Errorf("another agent = %v", err)
	}
	// A job without an agent.
	other, _ := jt.agent.jobs.create(job{Title: "b", State: "active"})
	setFailing(t, jt, other.ID, "bbb")
	if _, _, err := jt.agent.sendCI(ctx, other.ID, "u", "", false); !errors.Is(err, errJobNoAgent) {
		t.Errorf("no agent = %v", err)
	}
}

func TestJobCIGrantAutoSend(t *testing.T) {
	jt, id := newCISendTest(t)
	ctx := context.Background()
	p := jt.agent.ci
	auto := func() {
		j, _ := jt.agent.jobs.job(id)
		p.autoSend(ctx, j)
	}
	// No grant: nothing is sent on its own.
	auto()
	if len(jt.f.pasted) != 0 {
		t.Fatal("sent without a grant")
	}
	gpath := "/api/mux/jobs/" + id + "/grants"
	if code, out := jt.do("socket", http.MethodPost, gpath, map[string]any{"kind": "ci"}); code != http.StatusForbidden || out["code"] != "grant_pwa_only" {
		t.Errorf("grant from the CLI = %d %v", code, out)
	}
	if code, out := jt.do("full", http.MethodPost, gpath, map[string]any{"kind": "ci", "prefix": "x"}); code != http.StatusBadRequest {
		t.Errorf("ci grant with a prefix = %d %v", code, out)
	}
	code, out := jt.do("full", http.MethodPost, gpath, map[string]any{"kind": "ci"})
	if code != http.StatusCreated {
		t.Fatalf("grant = %d %v", code, out)
	}
	if j, _ := jt.agent.jobs.job(id); j.Events[len(j.Events)-1].Text != "send failed checks to the agent (up to 3 times)" {
		t.Errorf("grant event %+v", j.Events[len(j.Events)-1])
	}
	auto()
	auto() // the same set: once
	if len(jt.f.pasted) != 1 {
		t.Fatalf("sent %d", len(jt.f.pasted))
	}
	// A working agent waits; a foreign pull request is never sent alone.
	setFailing(t, jt, id, "bbb")
	setPaneStatus(jt.f, "working")
	jt.snapshot()
	auto()
	setPaneStatus(jt.f, "idle")
	jt.snapshot()
	if len(jt.f.pasted) != 1 {
		t.Fatalf("sent to a working agent: %d", len(jt.f.pasted))
	}
	auto()
	setFailing(t, jt, id, "bbb", jobPR{Number: 30, State: prOpen, Checks: ciFail, Head: "zzz", Foreign: true})
	auto()
	setFailing(t, jt, id, "ccc")
	auto()
	setFailing(t, jt, id, "ddd")
	auto()
	j, _ := jt.agent.jobs.job(id)
	g := ciGrant(&j, time.Now())
	if len(jt.f.pasted) != 3 || g == nil || len(g.Uses) != maxCIRounds {
		t.Errorf("rounds: sent %d, grant %+v", len(jt.f.pasted), g)
	}
	for _, s := range jt.f.pasted {
		if strings.Contains(s, "#30") || strings.Contains(s, "lint") {
			t.Errorf("foreign pull request or a check name sent on its own: %s", s)
		}
	}
	// A new grant replaces the old one; revoking it stops the sends.
	jt.do("full", http.MethodPost, gpath, map[string]any{"kind": "ci"})
	j, _ = jt.agent.jobs.job(id)
	g = ciGrant(&j, time.Now())
	if g == nil || len(g.Uses) != 0 {
		t.Fatalf("new grant %+v", g)
	}
	jt.do("full", http.MethodDelete, gpath+"/"+g.ID, nil)
	setFailing(t, jt, id, "eee")
	auto()
	if len(jt.f.pasted) != 3 {
		t.Errorf("sent after the grant ended: %d", len(jt.f.pasted))
	}
	// The ci grant answers no dialog.
	if got := jt.agent.grantsFor(snapPane{}, AgentSession{}, "bash"); len(got) != 0 {
		t.Errorf("ci grant used for a dialog: %+v", got)
	}
}

func TestJobCIAutoSendBacksOff(t *testing.T) {
	jt, id := newCISendTest(t)
	ctx := context.Background()
	if code, out := jt.do("full", http.MethodPost, "/api/mux/jobs/"+id+"/grants", map[string]any{"kind": "ci"}); code != http.StatusCreated {
		t.Fatalf("grant = %d %v", code, out)
	}
	jt.f.mu.Lock()
	jt.f.screen = boxScreen("half typed")
	jt.f.mu.Unlock()
	p := jt.agent.ci
	j, _ := jt.agent.jobs.job(id)
	p.autoSend(ctx, j)
	p.autoSend(ctx, j)
	j, _ = jt.agent.jobs.job(id)
	g := ciGrant(&j, time.Now())
	if len(g.Uses) != 0 || j.CI.Sent != "" || countEvents(j, "ci_failed_send") != 1 {
		t.Errorf("a refused send spent a round or was retried at once: %+v %+v", g, j.CI)
	}
	if s := p.state[id]; s.sendTries != 1 || !s.sendNext.After(time.Now()) {
		t.Errorf("backoff %+v", s)
	}
	// Refused again by hand: still one history line for the set
	jt.agent.sendCI(ctx, id, "u", "", false)
	if j, _ = jt.agent.jobs.job(id); countEvents(j, "ci_failed_send") != 1 {
		t.Errorf("%d ci_failed_send lines", countEvents(j, "ci_failed_send"))
	}
}

// Another termote's browser sends the failures over the bridge; the audit
// line names the bridge and how that browser signed in there.
func TestJobCISendOverBridge(t *testing.T) {
	jt, id := newCISendTest(t)
	logs := captureLog(t)
	if code, out := jt.do("bridge-full:device", http.MethodPost, "/api/mux/jobs/"+id+"/ci", map[string]any{"action": "send"}); code != http.StatusOK {
		t.Fatalf("bridge send = %d %v", code, out)
	}
	if len(jt.f.pasted) != 1 || !strings.Contains(logs.String(), `audit: ci_sent job="`+id+`" prs="#12" by="machine" via="machine:device"`) {
		t.Errorf("pasted %q, audit\n%s", jt.f.pasted, logs)
	}
}

func TestReviewMessage(t *testing.T) {
	prs := []jobPR{
		{Number: 15, Repo: "github.com/up/r", State: prOpen, Reviews: []jobReview{{ID: "c", Author: "evil-login"}}},
		{Number: 12, Repo: "github.com/o/r", State: prOpen, Reviews: []jobReview{{ID: "a", Trusted: true, Author: "alice"}, {ID: "b", Trusted: true, Author: "bob"}}},
	}
	want := `New review on PR #15 (1 review); PR #12 (2 reviews). Read them with gh pr view 15 --repo github.com/up/r --comments and ` +
		`gh api repos/up/r/pulls/15/comments; gh pr view 12 --comments and gh api repos/o/r/pulls/12/comments. Address them and push.`
	got := reviewMessage(prs, reviewKey(prs, nil, true), "github.com/o/r")
	if got != want {
		t.Errorf("message\n got %s\nwant %s", got, want)
	}
	for _, s := range []string{"alice", "bob", "evil", "@a", "@c"} {
		if strings.Contains(got, s) {
			t.Errorf("message names %q", s)
		}
	}
	// Another repository's pull request of the same number is not named.
	same := append(prs, jobPR{Number: 12, Repo: "github.com/x/r", State: prOpen, Foreign: true})
	if got := reviewMessage(same, reviewKey(prs, nil, true), "github.com/o/r"); got != want {
		t.Errorf("same number\n got %s", got)
	}
	// Another host: gh api is told it.
	ghe := []jobPR{{Number: 3, Repo: "ghe.example.com/o/r", State: prOpen, Reviews: []jobReview{{ID: "a", Trusted: true}}}}
	if got := reviewMessage(ghe, reviewKey(ghe, nil, false), "ghe.example.com/o/r"); !strings.Contains(got, "gh api --hostname ghe.example.com repos/o/r/pulls/3/comments") {
		t.Errorf("ghe %s", got)
	}
	// Up to ciMessagePRs pull requests are named.
	var many []jobPR
	for n := 1; n <= 5; n++ {
		many = append(many, jobPR{Number: n, Repo: "github.com/o/r", State: prOpen, Reviews: []jobReview{{ID: "x", Trusted: true}}})
	}
	if got := reviewMessage(many, reviewKey(many, nil, false), "github.com/o/r"); !strings.Contains(got, "PR #3 (1 review); 2 more pull requests.") {
		t.Errorf("many %s", got)
	}
	if reviewMessage(prs, "", "github.com/o/r") != "" {
		t.Error("message without a review")
	}
}

// setReviews gives the job's pull request #12 these reviews.
func setReviews(t *testing.T, jt *jobsTest, id string, reviews ...jobReview) {
	t.Helper()
	_, _, err := jt.agent.jobs.setJobCI(id, func(j *job) bool {
		j.CI.PRs[0].Checks, j.CI.PRs[0].Failing, j.CI.PRs[0].Reviews = ciPass, nil, reviews
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestJobReviewGrant(t *testing.T) {
	jt, id := newCISendTest(t)
	gpath := "/api/mux/jobs/" + id + "/grants"
	logs := captureLog(t)
	for _, c := range []struct {
		in   map[string]any
		code int
	}{
		{map[string]any{"kind": "review", "bots": []string{"bad login"}}, http.StatusBadRequest},
		{map[string]any{"kind": "review", "bots": []string{"x[bot]x"}}, http.StatusBadRequest},
		{map[string]any{"kind": "review", "bots": []string{strings.Repeat("a", 40)}}, http.StatusBadRequest},
		{map[string]any{"kind": "review", "prefix": "git"}, http.StatusBadRequest},
		{map[string]any{"kind": "ci", "bots": []string{"a"}}, http.StatusBadRequest},
		{map[string]any{"kind": "bash", "prefix": "git status", "bots": []string{"a"}}, http.StatusBadRequest},
		{map[string]any{"kind": "review", "bots": []string{"b1", "b2", "b3", "b4", "b5", "b6", "b7", "b8", "b9", "b10", "b11"}}, http.StatusBadRequest},
	} {
		if code, out := jt.do("full", http.MethodPost, gpath, c.in); code != c.code || out["code"] != "grant_invalid" {
			t.Errorf("%v = %d %v", c.in, code, out)
		}
	}
	if code, out := jt.do("socket", http.MethodPost, gpath, map[string]any{"kind": "review"}); code != http.StatusForbidden || out["code"] != "grant_pwa_only" {
		t.Errorf("review grant from the CLI = %d %v", code, out)
	}
	code, out := jt.do("full", http.MethodPost, gpath, map[string]any{"kind": "review",
		"bots": []string{"copilot-pull-request-reviewer", "Copilot-Pull-Request-Reviewer", " coderabbitai[bot] "}})
	if code != http.StatusCreated {
		t.Fatalf("grant = %d %v", code, out)
	}
	j, _ := jt.agent.jobs.job(id)
	g := reviewGrant(&j, time.Now())
	if g == nil || len(g.Bots) != 2 || g.Bots[1] != "coderabbitai[bot]" || j.Events[len(j.Events)-1].Text != "send new reviews to the agent (up to 3 times)" {
		t.Fatalf("grant %+v, event %+v", g, j.Events[len(j.Events)-1])
	}
	if !strings.Contains(logs.String(), `kind="review" bots="2"`) || strings.Contains(logs.String(), "coderabbit") {
		t.Errorf("audit\n%s", logs)
	}
	// A ci grant beside it stays; a new review grant replaces the old one.
	jt.do("full", http.MethodPost, gpath, map[string]any{"kind": "ci"})
	jt.do("full", http.MethodPost, gpath, map[string]any{"kind": "review"})
	j, _ = jt.agent.jobs.job(id)
	if g2 := reviewGrant(&j, time.Now()); g2 == nil || g2.ID == g.ID || len(g2.Bots) != 0 || ciGrant(&j, time.Now()) == nil {
		t.Errorf("after a new grant %+v", j.Grants)
	}
	if !strings.Contains(logs.String(), `audit: grant_revoked grant="`+g.ID+`" job="`+id+`" reason="replaced"`) {
		t.Errorf("replaced audit\n%s", logs)
	}
	// The review grant answers no dialog.
	for _, kind := range []string{"bash", "edit"} {
		if got := jt.agent.grantsFor(snapPane{}, AgentSession{}, kind); len(got) != 0 {
			t.Errorf("review grant used for a dialog: %+v", got)
		}
	}
}

func TestJobReviewAutoSend(t *testing.T) {
	jt, id := newCISendTest(t)
	ctx := context.Background()
	p := jt.agent.ci
	logs := captureLog(t)
	auto := func() {
		j, _ := jt.agent.jobs.job(id)
		p.autoSend(ctx, j)
	}
	setReviews(t, jt, id, jobReview{ID: "R1", State: reviewChanges, Trusted: true, Author: "alice"})
	// No grant: nothing is sent on its own.
	auto()
	if len(jt.f.pasted) != 0 {
		t.Fatal("sent without a grant")
	}
	if code, out := jt.do("full", http.MethodPost, "/api/mux/jobs/"+id+"/grants", map[string]any{"kind": "review", "bots": []string{"copilot-pull-request-reviewer"}}); code != http.StatusCreated {
		t.Fatalf("grant = %d %v", code, out)
	}
	auto()
	auto() // the same review: once
	want := "New review on PR #12 (1 review). Read them with gh pr view 12 --comments and gh api repos/o/r/pulls/12/comments. Address them and push."
	if len(jt.f.pasted) != 1 || jt.f.pasted[0] != want {
		t.Fatalf("sent %q", jt.f.pasted)
	}
	j, _ := jt.agent.jobs.job(id)
	if j.CI.ReviewSent != "review:12@R1" || j.Events[len(j.Events)-1].Text != "sent the reviews of #12 (auto)" ||
		!strings.Contains(logs.String(), `audit: review_sent job="`+id+`" prs="#12" by="grant" grant="`) {
		t.Errorf("recorded %+v %+v\n%s", j.CI, j.Events[len(j.Events)-1], logs)
	}
	// A restart (a new store) sends it no more.
	store, err := newJobStore(jt.dir)
	if err != nil {
		t.Fatal(err)
	}
	jt.agent.jobs = store
	auto()
	// A contributor not among the bots: nothing; a bot of the grant: sent.
	setReviews(t, jt, id, jobReview{ID: "R1", State: reviewChanges, Trusted: true, Author: "alice"},
		jobReview{ID: "R2", State: reviewCommented, Author: "someone"})
	auto()
	if len(jt.f.pasted) != 1 {
		t.Fatalf("sent a contributor's review: %q", jt.f.pasted)
	}
	setReviews(t, jt, id, jobReview{ID: "R3", State: reviewCommented, Author: "Copilot-Pull-Request-Reviewer"})
	// A working agent waits, no round spent.
	setPaneStatus(jt.f, "working")
	jt.snapshot()
	auto()
	if j, _ = jt.agent.jobs.job(id); len(jt.f.pasted) != 1 || len(reviewGrant(&j, time.Now()).Uses) != 1 || reviewGrant(&j, time.Now()).Uses[0].Command != "12" {
		t.Fatalf("sent to a working agent: %d", len(jt.f.pasted))
	}
	setPaneStatus(jt.f, "idle")
	jt.snapshot()
	auto()
	if len(jt.f.pasted) != 2 {
		t.Fatalf("bot review not sent: %q", jt.f.pasted)
	}
	// A foreign pull request is never sent; three rounds, then no more.
	_, _, _ = jt.agent.jobs.setJobCI(id, func(j *job) bool {
		j.CI.PRs = append(j.CI.PRs, jobPR{Number: 30, State: prOpen, Foreign: true, Reviews: []jobReview{{ID: "F", Trusted: true, Author: "x"}}})
		return true
	})
	auto()
	if len(jt.f.pasted) != 2 {
		t.Fatalf("foreign review sent: %q", jt.f.pasted)
	}
	setReviews(t, jt, id, jobReview{ID: "R4", State: reviewChanges, Trusted: true, Author: "alice"})
	auto()
	setReviews(t, jt, id, jobReview{ID: "R5", State: reviewChanges, Trusted: true, Author: "alice"})
	auto()
	j, _ = jt.agent.jobs.job(id)
	if g := reviewGrant(&j, time.Now()); len(jt.f.pasted) != 3 || g == nil || len(g.Uses) != maxCIRounds {
		t.Errorf("rounds: sent %d, grant %+v", len(jt.f.pasted), g)
	}
	for _, s := range jt.f.pasted {
		for _, bad := range []string{"alice", "opilot", "someone", "R1", "R3", "#30"} {
			if strings.Contains(s, bad) {
				t.Errorf("message names %q: %s", bad, s)
			}
		}
	}
}

func TestJobReviewSendByHand(t *testing.T) {
	jt, id := newCISendTest(t)
	path := "/api/mux/jobs/" + id + "/ci"
	logs := captureLog(t)
	setReviews(t, jt, id)
	if code, out := jt.do("full", http.MethodPost, path, map[string]any{"action": "send_review"}); code != http.StatusConflict || out["code"] != "review_nothing_new" {
		t.Errorf("no review = %d %v", code, out)
	}
	setReviews(t, jt, id, jobReview{ID: "R1", State: reviewCommented, Author: "someone"})
	for _, as := range []string{"view", "bridge-view:password"} {
		if code, out := jt.do(as, http.MethodPost, path, map[string]any{"action": "send_review"}); code != http.StatusForbidden || out["code"] != "view_only" {
			t.Errorf("%s send_review = %d %v", as, code, out)
		}
	}
	// No grant needed, every review counts, no round spent.
	code, out := jt.do("full", http.MethodPost, path, map[string]any{"action": "send_review"})
	if code != http.StatusOK || out["queued"] != false || len(jt.f.pasted) != 1 || strings.Contains(jt.f.pasted[0], "someone") {
		t.Fatalf("send_review = %d %v %q", code, out, jt.f.pasted)
	}
	j, _ := jt.agent.jobs.job(id)
	if j.CI.ReviewSent != "review:12@R1" || j.Events[len(j.Events)-1].Text != "sent the reviews of #12" ||
		!strings.Contains(logs.String(), `audit: review_sent job="`+id+`" prs="#12" by="session:s" via="session"`) {
		t.Errorf("recorded %+v %+v\n%s", j.CI, j.Events[len(j.Events)-1], logs)
	}
	// From the CLI, under a review grant: still no round spent.
	jt.do("full", http.MethodPost, "/api/mux/jobs/"+id+"/grants", map[string]any{"kind": "review"})
	if code, out := jt.do("socket", http.MethodPost, path, map[string]any{"action": "send_review"}); code != http.StatusOK {
		t.Fatalf("socket send_review = %d %v", code, out)
	}
	if j, _ = jt.agent.jobs.job(id); len(reviewGrant(&j, time.Now()).Uses) != 0 {
		t.Errorf("a send by hand spent a round")
	}
	// A draft in the box: refused, and the mark is given back.
	jt.agent.jobs.setJobCI(id, func(j *job) bool { j.CI.ReviewSent = ""; return true })
	jt.f.mu.Lock()
	jt.f.screen = boxScreen("half typed")
	jt.f.mu.Unlock()
	if _, _, err := jt.agent.sendJob(context.Background(), reviewSend, id, "u", "", false); err == nil {
		t.Fatal("sent over a draft")
	}
	if j, _ = jt.agent.jobs.job(id); j.CI.ReviewSent != "" || j.Events[len(j.Events)-1].Kind != "review_failed_send" {
		t.Errorf("after a refused send %+v %+v", j.CI, j.Events[len(j.Events)-1])
	}
}

// Another termote's browser sends the reviews over the bridge, as it sends
// the failed checks.
func TestJobReviewSendOverBridge(t *testing.T) {
	jt, id := newCISendTest(t)
	setReviews(t, jt, id, jobReview{ID: "R1", State: reviewChanges, Trusted: true, Author: "alice"})
	logs := captureLog(t)
	if code, out := jt.do("bridge-full:device", http.MethodPost, "/api/mux/jobs/"+id+"/ci", map[string]any{"action": "send_review"}); code != http.StatusOK {
		t.Fatalf("bridge send_review = %d %v", code, out)
	}
	if len(jt.f.pasted) != 1 || !strings.Contains(logs.String(), `audit: review_sent job="`+id+`" prs="#12" by="machine" via="machine:device"`) {
		t.Errorf("pasted %q, audit\n%s", jt.f.pasted, logs)
	}
}

// Failed checks and reviews new at once: the checks go first, the reviews
// at a later read, the agent working on the checks.
func TestJobReviewAfterCISend(t *testing.T) {
	jt, id := newCISendTest(t)
	ctx := context.Background()
	gpath := "/api/mux/jobs/" + id + "/grants"
	jt.do("full", http.MethodPost, gpath, map[string]any{"kind": "ci"})
	jt.do("full", http.MethodPost, gpath, map[string]any{"kind": "review"})
	jt.agent.jobs.setJobCI(id, func(j *job) bool {
		j.CI.PRs[0].Reviews = []jobReview{{ID: "R1", State: reviewChanges, Trusted: true, Author: "alice"}}
		return true
	})
	j, _ := jt.agent.jobs.job(id)
	jt.agent.ci.autoSend(ctx, j)
	if len(jt.f.pasted) != 1 || !strings.HasPrefix(jt.f.pasted[0], "CI failed") {
		t.Fatalf("first pass %q", jt.f.pasted)
	}
	j, _ = jt.agent.jobs.job(id)
	jt.agent.ci.autoSend(ctx, j)
	if len(jt.f.pasted) != 2 || !strings.HasPrefix(jt.f.pasted[1], "New review") {
		t.Errorf("second pass %q", jt.f.pasted)
	}
}
