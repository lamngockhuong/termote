package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const reviewersID = "00000000000000ab"

func shownOf(accounts map[string]int64) []prAccount {
	var out []prAccount
	for l, id := range accounts {
		out = append(out, prAccount{Login: l, ID: id, Host: "github.com"})
	}
	return out
}

var aliceBobShown = map[string]int64{"alice": 101, "bob": 202}

// asked is pr with ids asked to review it.
func asked(pr ghRepoPR, ids ...int64) ghRepoPR {
	pr.ReviewerIDs = ids
	return pr
}

// newReviewersTest is a prTriggerTest where bob is 202 and carol 303.
func newReviewersTest(t *testing.T) *prTriggerTest {
	pt := newPRTriggerTest(t)
	pt.user("bob", 202, "User")
	pt.user("carol", 303, "User")
	return pt
}

// saveAsked saves trigger id at the reviewers path, for reviewers, as the
// accounts shown; updated "" makes it.
func (pt *prTriggerTest) saveAsked(id, updated string, reviewers []string, shown map[string]int64, patch map[string]any) (int, map[string]any) {
	pt.t.Helper()
	in := triggerBody(map[string]any{"id": id, "reviewers": reviewers, "accounts": shownOf(shown)})
	if updated != "" {
		in["updated"] = updated
	}
	for k, v := range patch {
		in[k] = v
	}
	return pt.do("full", http.MethodPost, prTriggersRoute+"/"+id+"/reviewers", in)
}

func (pt *prTriggerTest) askBob(patch map[string]any) string {
	pt.t.Helper()
	if code, out := pt.saveAsked(reviewersID, "", []string{"bob"}, aliceBobShown, patch); code != http.StatusOK {
		pt.t.Fatalf("save = %d %v", code, out)
	}
	return reviewersID
}

func (pt *prTriggerTest) trigger(id string) prTrigger {
	pt.t.Helper()
	tr, ok := pt.st.trigger(id)
	if !ok {
		pt.t.Fatalf("no trigger %s", id)
	}
	return tr
}

// Reviewers are saved only at their own path, as the accounts shown, and kept
// as ids: a Termote without that path never saves the trigger without them.
func TestPRTriggerReviewersSave(t *testing.T) {
	pt := newReviewersTest(t)
	named := triggerBody(map[string]any{"id": reviewersID, "reviewers": []string{"bob"}, "accounts": shownOf(aliceBobShown)})
	for _, path := range []string{prTriggersRoute + "/" + reviewersID, prTriggersRoute} {
		if path == prTriggersRoute {
			delete(named, "accounts")
		}
		if code, out := pt.do("full", http.MethodPost, path, named); code != http.StatusBadRequest || out["code"] != "pr_trigger_invalid" {
			t.Errorf("at %s = %d %v", path, code, out)
		}
	}
	for name, c := range map[string]struct {
		reviewers []string
		shown     map[string]int64
		code      string
	}{
		"not shown":       {[]string{"bob"}, map[string]int64{"alice": 101}, "pr_author_changed"},
		"another account": {[]string{"bob"}, map[string]int64{"alice": 101, "bob": 999}, "pr_author_changed"},
		"no account":      {[]string{"ghost"}, aliceBobShown, "pr_author_unknown"},
		"a team":          {[]string{"org/team"}, aliceBobShown, "pr_trigger_invalid"},
		"too many":        {slices.Repeat([]string{"bob"}, maxPRReviewers+1), aliceBobShown, "pr_trigger_invalid"},
	} {
		pt.gh.reply("api --method=GET --hostname=github.com users/ghost --jq="+ghUserJq, fakeGhReply{Err: "gh: Not Found (HTTP 404)", Code: 1})
		if code, out := pt.saveAsked(reviewersID, "", c.reviewers, c.shown, nil); code == http.StatusOK || out["code"] != c.code {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	for _, as := range []string{"socket", "view", "bridge-full:socket"} {
		if code, _ := pt.do(as, http.MethodPost, prTriggersRoute+"/"+reviewersID+"/reviewers", named); code != http.StatusForbidden {
			t.Errorf("saved as %s: %d", as, code)
		}
	}
	if code, _ := pt.do("full", http.MethodPut, prTriggersRoute+"/"+reviewersID+"/reviewers", named); code != http.StatusMethodNotAllowed {
		t.Errorf("PUT = %d", code)
	}
	if list, _, _ := pt.st.triggers(); len(list) != 0 {
		t.Fatalf("saved %+v", list)
	}
	id := pt.askBob(nil)
	tr := pt.trigger(id)
	if !tr.approved() || len(tr.Reviewers) != 1 || tr.Reviewers[0] != (prAuthor{ID: 202, Login: "bob", Host: "github.com"}) {
		t.Errorf("trigger %+v", tr)
	}
	if v := pt.viewTrigger(id)["reviewers"].([]any)[0].(map[string]any); v["login"] != "bob" || v["id"] != 202.0 {
		t.Errorf("view %v", v)
	}
	// Sent again: the same one; other reviewers under its id are not it
	pt.askBob(nil)
	for _, reviewers := range [][]string{{"carol"}, {}, nil} {
		if code, out := pt.saveAsked(id, "", reviewers, aliceBobShown, nil); code != http.StatusConflict || out["code"] != "pr_trigger_changed" {
			t.Errorf("again with %v = %d %v", reviewers, code, out)
		}
	}
}

// A change that says nothing of the reviewers (a page from before them) keeps
// them; an empty list takes them off; new ones need their own path.
func TestPRTriggerReviewersChange(t *testing.T) {
	pt := newReviewersTest(t)
	id := pt.askBob(nil)
	reviewers := func() string { return accountLogins(pt.trigger(id).Reviewers) }
	if code, out := pt.change(id, map[string]any{"title": "Renamed"}); code != http.StatusOK || reviewers() != "bob" {
		t.Errorf("left out = %d %v, %q", code, out, reviewers())
	}
	in := triggerBody(map[string]any{"updated": pt.viewTrigger(id)["updated"], "accounts": aliceShown()})
	if code, out := pt.do("full", http.MethodPost, prTriggersRoute+"/"+id, in); code != http.StatusOK || reviewers() != "bob" {
		t.Errorf("left out, held to the authors shown = %d %v, %q", code, out, reviewers())
	}
	if code, out := pt.change(id, map[string]any{"reviewers": []string{"bob", "carol"}}); code != http.StatusBadRequest || out["code"] != "pr_trigger_invalid" {
		t.Errorf("a new one in a PUT = %d %v", code, out)
	}
	if code, out := pt.saveAsked(id, pt.viewTrigger(id)["updated"].(string), []string{"carol"}, map[string]int64{"alice": 101, "carol": 303}, nil); code != http.StatusOK || reviewers() != "carol" {
		t.Errorf("another = %d %v, %q", code, out, reviewers())
	}
	// Off with gh answering nothing, its reviewers kept
	pt.gh.save(map[string]fakeGhReply{})
	if code, out := pt.change(id, map[string]any{"enabled": false}); code != http.StatusOK || reviewers() != "carol" || !pt.trigger(id).approved() {
		t.Errorf("off = %d %v, %q", code, out, reviewers())
	}
	if code, out := pt.change(id, map[string]any{"enabled": false, "reviewers": []string{}}); code != http.StatusOK || reviewers() != "" {
		t.Errorf("taken off = %d %v, %q", code, out, reviewers())
	}
}

// A file with reviewers is one an older Termote only reads; without any it is
// written as before.
func TestPRTriggerReviewersFormat(t *testing.T) {
	pt := newReviewersTest(t)
	format := func() int { f, _, _ := pt.st.read(); return f.V }
	pt.addTrigger(nil)
	if got := format(); got != schedulesTriggersFormat {
		t.Errorf("without reviewers v %d", got)
	}
	id := pt.askBob(nil)
	if got := format(); got != schedulesReviewersFormat {
		t.Errorf("with reviewers v %d", got)
	}
	if code, out := pt.change(id, map[string]any{"reviewers": []string{}}); code != http.StatusOK || format() != schedulesTriggersFormat {
		t.Errorf("taken off = %d %v, v %d", code, out, format())
	}
}

// Only a pull request asked of a reviewer makes a job, also when they are
// asked after it opened; further rounds go on once their review is in.
func TestPRTriggerReviewersRounds(t *testing.T) {
	pt := newReviewersTest(t)
	at := pt.clock
	id := pt.askBob(map[string]any{"quietMinutes": 1, "maxRounds": 2})
	pr := func(head string, ids ...int64) ghRepoPR {
		return asked(openPR(7, at.Add(time.Minute), hexOf(head)), ids...)
	}
	pt.prs(pr("a", 303), openPR(8, at.Add(time.Minute), hexOf("a")))
	pt.pollAt(at.Add(2 * time.Minute))
	if jobs := pt.triggerJobs(id); len(jobs) != 0 {
		t.Fatalf("jobs %d before bob was asked", len(jobs))
	}
	pt.prs(pr("a", 303, 202))
	pt.pollAt(at.Add(4 * time.Minute))
	jobs := pt.triggerJobs(id)
	if len(jobs) != 1 || !pt.agent.dispatchApproved(jobs[0]) {
		t.Fatalf("jobs %d once bob was asked", len(jobs))
	}
	// His review is in: the waiting job stays approved
	pt.prs(pr("a", 303))
	pt.pollAt(at.Add(6 * time.Minute))
	pt.pollAt(at.Add(7 * time.Minute))
	if j := pt.stored(jobs[0].ID); j.State != "todo" || !pt.agent.dispatchApproved(j) {
		t.Errorf("after his review: %s", j.State)
	}
	pt.agent.jobs.update(jobs[0].ID, "", func(j *job) error { j.State = "done"; return nil })
	for i, head := range []string{"b", "c"} {
		pt.prs(pr(head))
		pt.pollAt(at.Add(time.Duration(10+10*i) * time.Minute))
		pt.pollAt(at.Add(time.Duration(15+10*i) * time.Minute))
		// Two rounds at most, as without reviewers
		if got := pt.triggerJobs(id); len(got) != 2 {
			t.Fatalf("head %s: %d jobs", head, len(got))
		} else if i == 0 {
			pt.agent.jobs.update(got[0].ID, "", func(j *job) error { j.State = "done"; return nil })
		}
	}
}

// Other reviewers count as other authors do: a waiting job stays unapproved
// until the pull requests are read again, then goes on when one of the new
// ones is asked, and ends when none is.
func TestPRTriggerReviewersReplaced(t *testing.T) {
	pt := newReviewersTest(t)
	at := pt.clock
	id := pt.askBob(nil)
	pt.prs(asked(openPR(7, at.Add(time.Minute), hexOf("a")), 202), asked(openPR(8, at.Add(time.Minute), hexOf("b")), 202))
	pt.pollAt(at.Add(2 * time.Minute))
	byPR := map[int]string{}
	for _, j := range pt.triggerJobs(id) {
		byPR[j.Run.ApprovedFrom.Params.PR] = j.ID
	}
	if len(byPR) != 2 {
		t.Fatalf("jobs %v", byPR)
	}
	before, _, _ := pt.st.triggers()
	pt.clock = at.Add(3 * time.Minute)
	if code, out := pt.saveAsked(id, pt.viewTrigger(id)["updated"].(string), []string{"carol"}, map[string]int64{"alice": 101, "carol": 303}, nil); code != http.StatusOK {
		t.Fatalf("change = %d %v", code, out)
	}
	// Even by a round that began before the save
	pt.agent.endStalePRRounds(before)
	for n, jobID := range byPR {
		if j := pt.stored(jobID); j.State != "todo" || pt.agent.dispatchApproved(j) {
			t.Errorf("#%d before the next read: %s, approved %v", n, j.State, pt.agent.dispatchApproved(j))
		}
	}
	// A read that failed tells nothing yet
	pt.gh.reply(listPRsArgs, fakeGhReply{Err: "boom", Code: 1})
	pt.pollAt(at.Add(4 * time.Minute))
	pt.pollAt(at.Add(5 * time.Minute))
	if j := pt.stored(byPR[8]); j.State != "todo" {
		t.Errorf("after a failed read: %s", j.State)
	}
	pt.prs(asked(openPR(7, at.Add(time.Minute), hexOf("a")), 303), asked(openPR(8, at.Add(time.Minute), hexOf("b")), 202))
	pt.pollAt(at.Add(6 * time.Minute))
	pt.pollAt(at.Add(7 * time.Minute))
	if j := pt.stored(byPR[7]); j.State != "todo" || !pt.agent.dispatchApproved(j) {
		t.Errorf("#7, carol asked: %s", j.State)
	}
	if j := pt.stored(byPR[8]); j.State != "abandoned" {
		t.Errorf("#8, carol not asked: %s", j.State)
	}
	// Asked later at the same head: its round never ran, so it gets a job
	pt.prs(asked(openPR(7, at.Add(time.Minute), hexOf("a")), 303), asked(openPR(8, at.Add(time.Minute), hexOf("b")), 202, 303))
	pt.pollAt(at.Add(30 * time.Minute))
	jobs := pt.triggerJobs(id)
	if i := slices.IndexFunc(jobs, func(j job) bool { return j.State == "todo" && j.Run.ApprovedFrom.Params.PR == 8 }); i < 0 || !pt.agent.dispatchApproved(jobs[i]) {
		t.Errorf("#8, carol asked later: %d jobs", len(jobs))
	}
}

// A trigger given its first reviewers goes on with a pull request one of them
// was asked on before, their review in already; one that asked none of them
// gets no further round.
func TestPRTriggerFirstReviewersLater(t *testing.T) {
	pt := newReviewersTest(t)
	at := pt.clock
	id := pt.addTrigger(map[string]any{"quietMinutes": 1})["id"].(string)
	pt.prs(asked(openPR(7, at.Add(time.Minute), hexOf("a")), 202), asked(openPR(8, at.Add(time.Minute), hexOf("a")), 303))
	pt.pollAt(at.Add(2 * time.Minute))
	for _, j := range pt.triggerJobs(id) {
		pt.agent.jobs.update(j.ID, "", func(j *job) error { j.State = "done"; return nil })
	}
	pt.clock = at.Add(3 * time.Minute)
	if code, out := pt.saveAsked(id, pt.viewTrigger(id)["updated"].(string), []string{"bob"}, aliceBobShown, map[string]any{"quietMinutes": 1}); code != http.StatusOK {
		t.Fatalf("change = %d %v", code, out)
	}
	pt.prs(openPR(7, at.Add(time.Minute), hexOf("b")), openPR(8, at.Add(time.Minute), hexOf("b")))
	pt.pollAt(at.Add(10 * time.Minute))
	pt.pollAt(at.Add(15 * time.Minute))
	rounds := map[int]int{}
	for _, j := range pt.triggerJobs(id) {
		rounds[j.Run.ApprovedFrom.Params.PR]++
	}
	if rounds[7] != 2 || rounds[8] != 1 {
		t.Errorf("jobs %v, want 2 for #7 and 1 for #8", rounds)
	}
}

func TestEverAskedBounded(t *testing.T) {
	ids := make([]int64, prAskedMost+5)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	if got := everAsked(nil, ids); len(got) != prAskedMost {
		t.Errorf("%d kept", len(got))
	}
}

func TestDecidePRRoundsReviewers(t *testing.T) {
	now := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	tr := &prTrigger{ID: "t", Authors: []prAuthor{{ID: 101, Host: "github.com"}}, Reviewers: []prAuthor{{ID: 202, Host: "ghe.example.com"}},
		GHRepo: "github.com/o/r", Base: "main", Since: now.Add(-time.Hour), Rereview: true, QuietMinutes: 1, MaxRounds: 3}
	decide := func(at time.Time, pr ghRepoPR) *prTriggerPR {
		decidePRRounds(tr, []ghRepoPR{pr}, func(string) prRoundState { return prRoundOver }, at, func(string, int, string, string) {})
		return tr.PRs[1]
	}
	if st := decide(now, asked(openPR(1, now, hexOf("a")), 202)); st != nil {
		t.Error("the same number on another host taken")
	}
	tr.Reviewers[0].Host = "GitHub.com"
	if st := decide(now, asked(openPR(1, now, hexOf("a")), 0, 303)); st != nil {
		t.Error("taken with no reviewer of the trigger asked")
	}
	if st := decide(now, asked(openPR(1, now.Add(-2*time.Hour), hexOf("a")), 202)); st != nil {
		t.Error("one opened before the trigger taken")
	}
	st := decide(now, asked(openPR(1, now, hexOf("a")), 202, 202, 0, 303))
	if st == nil || !slices.Equal(st.Reviewers, []int64{202, 303}) {
		t.Fatalf("round %+v", st)
	}
	st.Made = true
	// No reviewer of the trigger's was ever asked: no further round, as with
	// an author taken off
	tr.Reviewers = []prAuthor{{ID: 404, Host: "github.com"}}
	decide(now.Add(time.Hour), openPR(1, now, hexOf("b")))
	if st = decide(now.Add(2*time.Hour), openPR(1, now, hexOf("b"))); st.Round != 1 {
		t.Errorf("round %d for reviewers never asked", st.Round)
	}
	if st = decide(now.Add(3*time.Hour), asked(openPR(1, now, hexOf("b")), 404)); st.Round != 2 || !slices.Equal(st.Reviewers, []int64{202, 303, 404}) {
		t.Errorf("once asked %+v", st)
	}
	c := tr.clone()
	c.PRs[1].Reviewers[0], c.Reviewers[0].ID = 9, 9
	if tr.PRs[1].Reviewers[0] != 202 || tr.Reviewers[0].ID != 404 {
		t.Error("a clone shares its reviewers")
	}
}

// What the form asks GitHub for, the reviewers too: always answered, so a
// Termote that leaves them out is told apart.
func TestPRTriggerLooksReviewers(t *testing.T) {
	p := newProposalTest(t)
	p.user("bob", 202, "User")
	p.gh.reply("api --method=GET --hostname=github.com users/ghost --jq="+ghUserJq, fakeGhReply{Err: "gh: Not Found (HTTP 404)", Code: 1})
	at := p.clock
	p.prs(asked(openPR(7, at, hexOf("a")), 202), asked(openPR(8, at, hexOf("b")), 303), openPR(9, at, hexOf("c")))
	get := func(route, q string) (int, map[string]any) {
		return p.do("full", http.MethodGet, route+"?base=main&login=alice&"+q, nil)
	}
	ids := func(out map[string]any, key, field string) string {
		var got []any
		for _, v := range out[key].([]any) {
			got = append(got, v.(map[string]any)[field])
		}
		return fmt.Sprint(got)
	}
	code, out := get(prAuthorsRoute, "workspace=w1&reviewer=@bob&reviewer=ghost")
	if code != http.StatusOK || ids(out, "authors", "id") != "[101]" || ids(out, "reviewers", "id") != "[202 0]" {
		t.Errorf("accounts = %d %v", code, out)
	}
	if code, out = get(prAuthorsRoute, "workspace=w1"); code != http.StatusOK || ids(out, "reviewers", "id") != "[]" {
		t.Errorf("none = %d %v", code, out)
	}
	if code, out = get(prMatchesRoute, "workspace=w1&reviewer=bob"); code != http.StatusOK || ids(out, "prs", "number") != "[7]" || ids(out, "reviewers", "login") != "[bob]" {
		t.Errorf("matches = %d %v", code, out)
	}
	if code, out = get(prMatchesRoute, "workspace=w1"); code != http.StatusOK || ids(out, "prs", "number") != "[7 8 9]" {
		t.Errorf("without reviewers = %d %v", code, out)
	}
	for q, want := range map[string]string{"workspace=w1&reviewer=ghost": "pr_author_unknown", "workspace=w1&reviewer=o/team": "pr_trigger_invalid"} {
		if code, out := get(prMatchesRoute, q); code == http.StatusOK || out["code"] != want {
			t.Errorf("%s = %d %v", q, code, out)
		}
	}
	// A trigger being changed keeps the account it has for a login
	id := p.askBob(nil)
	p.user("bob", 999, "User")
	p.agent.prLooks.forgetUsers()
	if code, out = get(prAuthorsRoute, "trigger="+id+"&reviewer=bob"); code != http.StatusOK || ids(out, "reviewers", "id") != "[202]" {
		t.Errorf("known = %d %v", code, out)
	}
	if code, out = get(prAuthorsRoute, "workspace=w1&reviewer=bob"); code != http.StatusOK || ids(out, "reviewers", "id") != "[999]" {
		t.Errorf("new = %d %v", code, out)
	}
	// Failing at a reviewer fails the look
	p.gh.reply("api --method=GET --hostname=github.com users/carol --jq="+ghUserJq, fakeGhReply{Err: "boom", Code: 1})
	if code, out = get(prAuthorsRoute, "workspace=w1&reviewer=carol"); code == http.StatusOK {
		t.Errorf("gh failing = %d %v", code, out)
	}
}

// A proposal's reviewers are shown, saved with the accounts shown, and never
// dropped by a page that does not know them.
func TestPRProposalReviewers(t *testing.T) {
	p := newProposalTest(t)
	p.user("bob", 202, "User")
	code, out := p.do("socket", http.MethodPost, prProposalsAskedRoute, triggerBody(map[string]any{"reviewers": []string{"bob"}}))
	if code != http.StatusOK {
		t.Fatalf("propose = %d %v", code, out)
	}
	id := out["id"].(string)
	if again := p.propose(map[string]any{"reviewers": []string{"@BOB"}}); again != id {
		t.Error("the same one proposed again is another")
	}
	if plain := p.propose(nil); plain == id {
		t.Error("one without reviewers taken for it")
	}
	if code, _ := p.do("full", http.MethodPost, prProposalsAskedRoute, triggerBody(nil)); code != http.StatusForbidden {
		t.Errorf("a browser proposed: %d", code)
	}
	if got := p.proposals()[0].(map[string]any)["reviewers"]; fmt.Sprint(got) != "[bob]" {
		t.Errorf("shown %v", got)
	}
	if code, out := p.save(id, nil); code != http.StatusBadRequest || out["code"] != "pr_trigger_invalid" || !strings.Contains(fmt.Sprint(out["error"]), "names reviewers") {
		t.Errorf("saved by an older page = %d %v", code, out)
	}
	if code, out := p.saveAsked(id, "", []string{"bob"}, aliceBobShown, map[string]any{"proposal": id}); code != http.StatusOK || p.trigger(id).Reviewers[0].ID != 202 {
		t.Errorf("save = %d %v", code, out)
	}
	// The user may take them off
	id = p.propose(map[string]any{"title": "Other", "reviewers": []string{"bob"}})
	if code, out := p.save(id, map[string]any{"title": "Other", "reviewers": []string{}}); code != http.StatusOK || len(p.trigger(id).Reviewers) != 0 {
		t.Errorf("without = %d %v", code, out)
	}
}

// In the file, proposals with reviewers are kept where an older Termote,
// which would show them without, does not look, in a format it only reads.
func TestPRProposalReviewersFile(t *testing.T) {
	p := newProposalTest(t)
	file := func() (f prProposalFile) {
		b, _ := os.ReadFile(p.store.path())
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	now := time.Now().UTC()
	add := func(id string, after time.Duration, reviewers ...string) {
		t.Helper()
		if _, _, err := p.store.add(prTriggerProposal{ID: id, Repo: p.repo, Created: now.Add(after), Expires: now.Add(time.Hour),
			Input: prTriggerInput{Title: id, Authors: []string{"alice"}, Reviewers: reviewers, Base: "main", Prompt: "x", Run: json.RawMessage(`{"kind":"claude"}`)}}); err != nil {
			t.Fatal(err)
		}
	}
	add("a", 0, "bob")
	add("b", time.Minute)
	if f := file(); f.V != prProposalsFormat || len(f.Proposals) != 1 || f.Proposals[0].ID != "b" || len(f.Reviewed) != 1 || f.Reviewed[0].ID != "a" {
		t.Errorf("file %+v", f)
	}
	if list, err := p.store.list(); err != nil || len(list) != 2 || list[0].ID != "a" || list[1].ID != "b" {
		t.Errorf("list %+v %v", list, err)
	}
	if err := p.store.remove("a"); err != nil {
		t.Fatal(err)
	}
	if f := file(); f.V != 1 || len(f.Proposals) != 1 || f.Reviewed != nil {
		t.Errorf("without reviewers %+v", f)
	}
}

// Who is asked comes with the list the loop reads already: no other gh call.
func TestPRListReadsReviewers(t *testing.T) {
	f, g := newFakeGh(t)
	f.reply(listPRsArgs, fakeGhReply{Out: `[{"number":7,"reviewer_ids":[202,303]}]`})
	prs, err := g.listRepoPRs(context.Background(), ghRepo{Host: "github.com", Owner: "o", Name: "r"})
	if err != nil || len(prs) != 1 || !slices.Equal(prs[0].ReviewerIDs, []int64{202, 303}) || len(f.calls()) != 1 {
		t.Errorf("%+v %v, %d calls", prs, err, len(f.calls()))
	}
}
