package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const baseMainArgs = "api --method=GET --hostname=github.com repos/o/r/git/ref/heads/main --jq=.ref"

// proposalTest is a prTriggerTest whose repository is a real one with the
// remote origin, o/r on github.com, and its base main fetched.
type proposalTest struct {
	*prTriggerTest
	store  *prProposalStore
	alerts []string
}

func newProposalTest(t *testing.T) *proposalTest {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	pt := newPRTriggerTest(t)
	dir := tempDirReal(t)
	gitT(t, dir, "init", "-q", "-b", "main")
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "first")
	gitT(t, dir, "remote", "add", "origin", "https://github.com/o/r.git")
	gitT(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	git := newGitRunner()
	rr := newRootResolver(git)
	pt.agent.ci.git = git
	pt.agent.ci.resolve = func(ctx context.Context, d string) (filesRoot, error) {
		if d == pt.repo {
			d = dir
		}
		return rr.resolve(ctx, d)
	}
	st, err := newPRProposalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pt.agent.prProposals, pt.agent.prLooks = st, newPRLooks()
	p := &proposalTest{prTriggerTest: pt, store: st}
	pt.agent.scheduleRun.notify = func(kind, id string) { p.alerts = append(p.alerts, kind+":"+id) }
	return p
}

func (p *proposalTest) propose(patch map[string]any) string {
	p.t.Helper()
	code, out := p.do("socket", http.MethodPost, prProposalsRoute, triggerBody(patch))
	if code != http.StatusOK {
		p.t.Fatalf("propose = %d %v", code, out)
	}
	return out["id"].(string)
}

func (p *proposalTest) triggers() []prTrigger {
	list, _, _ := p.st.triggers()
	return list
}

func (p *proposalTest) proposals() []any {
	p.t.Helper()
	code, out := p.do("full", http.MethodGet, prTriggersRoute, nil)
	list, ok := out["proposals"].([]any)
	if code != http.StatusOK || !ok {
		p.t.Fatalf("list = %d %v", code, out)
	}
	return list
}

func aliceShown() []prAccount { return []prAccount{{Login: "alice", ID: 101, Host: "github.com"}} }

func (p *proposalTest) save(id string, patch map[string]any) (int, map[string]any) {
	p.t.Helper()
	in := triggerBody(map[string]any{"id": id, "proposal": id, "accounts": aliceShown()})
	for k, v := range patch {
		in[k] = v
	}
	return p.do("full", http.MethodPost, prTriggersRoute+"/"+id, in)
}

// An agent's proposal is kept apart from the triggers, its logins unread,
// and shown with where it came from.
func TestPRProposalIsNoTrigger(t *testing.T) {
	p := newProposalTest(t)
	snap, _ := p.agent.activity.lastSnapshot()
	pane := snapshotPanes(snap)[0]
	logs := captureLogs(t)
	id := p.propose(map[string]any{"pane": pane.pane.ID, "authors": []string{"@alice", "nobody"}})
	if n := len(p.gh.calls()); n != 0 {
		t.Errorf("%d gh calls with the base fetched here", n)
	}
	v := p.proposals()[0].(map[string]any)
	from, _ := v["pane"].(map[string]any)
	if v["id"] != id || v["workspace"] != "w1" || v["repo"] != nil || v["quietMinutes"] == nil || v["from"] != nil ||
		from["ref"] != pane.ref() || from["workspace"] != pane.group.ID || fmt.Sprint(v["authors"]) != "[alice nobody]" {
		t.Errorf("proposal %v", v)
	}
	if list := p.triggers(); len(list) != 0 {
		t.Errorf("triggers %+v", list)
	}
	p.prs(openPR(7, p.clock.Add(time.Minute), hexOf("a")))
	p.pollAt(p.clock.Add(time.Hour))
	if jobs, _ := p.agent.jobs.jobs(); len(jobs) != 0 || len(p.gh.calls()) != 0 {
		t.Errorf("a proposal was read as a trigger: %+v", jobs)
	}
	if !slices.Equal(p.alerts, []string{prTriggerProposedKind + ":"}) || !strings.Contains(logs.String(), "pr_trigger_proposed") {
		t.Errorf("alerts %v, log %s", p.alerts, logs)
	}
	// The same one again keeps the first, and tells nobody
	if again := p.propose(map[string]any{"authors": []string{"NOBODY", "Alice"}}); again != id || len(p.alerts) != 1 {
		t.Errorf("again %s, alerts %v", again, p.alerts)
	}
	// Another Termote's CLI: named, its pane not looked for here
	code, out := p.do("bridge-full:socket", http.MethodPost, prProposalsRoute, triggerBody(map[string]any{"title": "Far", "pane": pane.pane.ID}))
	if code != http.StatusOK {
		t.Fatalf("over the bridge = %d %v", code, out)
	}
	if v := p.proposals()[1].(map[string]any); v["from"] == nil || v["pane"] != nil {
		t.Errorf("over the bridge %v", v)
	}
	// An unknown pane is none
	if p.agent.proposalPane("%999") != nil {
		t.Error("a pane that is not there")
	}
}

func TestPRProposalRefusals(t *testing.T) {
	p := newProposalTest(t)
	for _, as := range append([]string{"full", "view"}, slices.Concat(bridgeSavers, []string{"bridge", "bridge-full:none", "bridge-full:basic", "bridge-view:socket"})...) {
		if code, out := p.do(as, http.MethodPost, prProposalsRoute, triggerBody(nil)); code != http.StatusForbidden {
			t.Errorf("%s = %d %v", as, code, out)
		}
	}
	for name, c := range map[string]struct {
		patch map[string]any
		code  string
	}{
		"bypass":      {map[string]any{"run": map[string]any{"kind": "claude", "mode": "bypass"}}, "pr_trigger_bypass"},
		"oc auto":     {map[string]any{"run": map[string]any{"kind": "opencode", "mode": "auto"}}, "pr_trigger_bypass"},
		"placeholder": {map[string]any{"prompt": "review {title}"}, "pr_trigger_placeholder"},
		"no title":    {map[string]any{"title": ""}, "pr_trigger_invalid"},
		"no authors":  {map[string]any{"authors": nil}, "pr_trigger_invalid"},
		"workspace":   {map[string]any{"workspace": "nope"}, "schedule_no_repo"},
		"hidden text": {map[string]any{"prompt": "review {url}" + string(rune(0xE0158))}, "pr_proposal_hidden"},
	} {
		if code, out := p.do("socket", http.MethodPost, prProposalsRoute, triggerBody(c.patch)); code == http.StatusOK || out["code"] != c.code {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if list, err := p.store.list(); err != nil || len(list) != 0 || len(p.gh.calls()) != 0 || len(p.alerts) != 0 {
		t.Errorf("kept %+v %v, %d gh calls, alerts %v", list, err, len(p.gh.calls()), p.alerts)
	}
	stubUnattended(t, false)
	unattendedFor = func(Mux, string) unattended { return unattended{} }
	if code, out := p.do("socket", http.MethodPost, prProposalsRoute, triggerBody(nil)); code == http.StatusOK || out["code"] != "run_unsupported" {
		t.Errorf("unsupported = %d %v", code, out)
	}
	for _, r := range [][2]string{{"GET", prProposalsRoute}, {"POST", prProposalsRoute + "/x"}} {
		if code, _ := p.do("socket", r[0], r[1], nil); code != http.StatusMethodNotAllowed {
			t.Errorf("%v = %d", r, code)
		}
	}
}

// A base not fetched here is asked of GitHub once; what gh says never
// reaches the agent.
// An agent's prompt holds nothing its reader does not see, and may hold emoji
// and the scripts that need a joiner.
func TestHidesText(t *testing.T) {
	seq := func(rs ...rune) string { return "a" + string(rs) + "b" }
	for _, s := range []string{seq(0x202E), seq(0xE0041), seq(0xE0158), seq(0x200B), seq(0x2028), seq(0x3164), seq(0xFE01), seq(0x034F), seq(0x17B4), seq(0x180B), seq(0x2065), seq(0xFFF0), seq(0xE0FFF),
		seq(0x200D, 0x200C), seq(0xFE0F, 0xFE0F), seq(0x200D, 0xFE0F)} {
		if !hidesText(s) {
			t.Errorf("%+q taken", s)
		}
	}
	for _, s := range []string{"", "Review {pr}\n\tđọc kỹ", seq(0x0301), seq(0x0323, 0x0302), seq(0x2764, 0xFE0F, 0x200D, 0x1F525), seq(0x1F469, 0x200D, 0x1F4BB), seq(0x0645, 0x200C, 0x0634)} {
		if hidesText(s) {
			t.Errorf("%+q refused", s)
		}
	}
}

func TestPRProposalBase(t *testing.T) {
	p := newProposalTest(t)
	args := func(base string) string { return strings.Replace(baseMainArgs, "heads/main", "heads/"+base, 1) }
	p.gh.reply(args("release/1.0"), fakeGhReply{Out: "refs/heads/release/1.0"})
	p.propose(map[string]any{"base": "release/1.0"})
	if n := p.gh.callsOf(args("release/1.0")); n != 1 {
		t.Errorf("%d calls", n)
	}
	p.gh.reply(args("gone"), fakeGhReply{Err: "gh: Not Found (HTTP 404)", Code: 1})
	p.gh.reply(args("%7Bowner%7D"), fakeGhReply{Err: "gh: Not Found (HTTP 404)", Code: 1})
	for _, base := range []string{"gone", "{owner}"} {
		if code, out := p.do("socket", http.MethodPost, prProposalsRoute, triggerBody(map[string]any{"base": base})); code != http.StatusBadRequest || out["code"] != "pr_trigger_base_unknown" {
			t.Errorf("%s = %d %v", base, code, out)
		}
	}
	p.gh.reply(args("odd"), fakeGhReply{Err: "secret words of gh", Code: 1})
	if code, out := p.do("socket", http.MethodPost, prProposalsRoute, triggerBody(map[string]any{"base": "odd"})); code == http.StatusOK ||
		out["code"] == "pr_trigger_base_unknown" || strings.Contains(fmt.Sprint(out), "secret") {
		t.Errorf("gh failing = %d %v", code, out)
	}
	// Its reads are bounded apart from the form's
	p.agent.prLooks.proposals = slices.Repeat([]time.Time{time.Now()}, prProposalLooksPerHour)
	if code, out := p.do("socket", http.MethodPost, prProposalsRoute, triggerBody(map[string]any{"base": "gone"})); code != http.StatusTooManyRequests || out["code"] != "ci_busy" {
		t.Errorf("past the bound = %d %v", code, out)
	}
	if !p.agent.prLooks.spend() {
		t.Error("the proposals' reads used up the form's")
	}
	p.agent.prLooks.proposals[0] = time.Now().Add(-2 * time.Hour)
	if !p.agent.prLooks.spendProposal() || (*prLooks)(nil).spend() || (*prLooks)(nil).spendProposal() {
		t.Error("the bound does not move with the hour")
	}
	if err := p.agent.ci.baseExists(t.Context(), t.TempDir(), "main", p.agent.prLooks.spend); err == nil {
		t.Error("a folder without a repository has a base")
	}
}

// Ten wait at most; the next is refused, none pushed out, no gh call made.
func TestPRProposalLimit(t *testing.T) {
	p := newProposalTest(t)
	first := p.propose(map[string]any{"title": "T0"})
	for i := 1; i < maxPRProposals; i++ {
		p.propose(map[string]any{"title": fmt.Sprint("T", i)})
	}
	if code, out := p.do("socket", http.MethodPost, prProposalsRoute, triggerBody(map[string]any{"title": "more", "base": "far"})); code != http.StatusConflict ||
		out["code"] != "too_many_pr_proposals" || len(p.gh.calls()) != 0 {
		t.Errorf("one more = %d %v", code, out)
	}
	if again := p.propose(map[string]any{"title": "T0"}); again != first {
		t.Errorf("the first again = %s", again)
	}
	if _, _, err := p.store.add(prTriggerProposal{ID: "x", Repo: "/elsewhere", Input: prTriggerInput{}, Expires: time.Now().Add(time.Hour)}); !errors.Is(err, errTooManyPRProposals) {
		t.Errorf("under the lock: %v", err)
	}
	// Expired ones make room and are listed no more
	p.store.now = func() time.Time { return time.Now().Add(prProposalTTL + time.Hour) }
	if n := len(p.proposals()); n != 0 {
		t.Errorf("%d expired listed", n)
	}
	p.propose(map[string]any{"title": "fresh"})
	if f, _ := p.store.read(); len(f.Proposals) != 1 {
		t.Errorf("file %+v", f)
	}
	if code, out := p.save(first, map[string]any{"title": "T0"}); code != http.StatusConflict || out["code"] != "proposal_gone" {
		t.Errorf("an expired one saved = %d %v", code, out)
	}
}

// Saving makes the trigger under the proposal's id, with the accounts shown.
func TestPRProposalSave(t *testing.T) {
	p := newProposalTest(t)
	id := p.propose(nil)
	for _, as := range append([]string{"socket", "view"}, bridgeOthers...) {
		if code, _ := p.do(as, http.MethodPost, prTriggersRoute+"/"+id, triggerBody(map[string]any{"id": id, "proposal": id, "accounts": aliceShown()})); code != http.StatusForbidden {
			t.Errorf("%s saved it: %d", as, code)
		}
	}
	for name, c := range map[string]struct {
		patch map[string]any
		code  string
	}{
		"no accounts":   {map[string]any{"accounts": nil}, "pr_author_changed"},
		"another id":    {map[string]any{"accounts": []prAccount{{Login: "alice", ID: 7}}}, "pr_author_changed"},
		"another login": {map[string]any{"accounts": []prAccount{{Login: "bob", ID: 101, Host: "github.com"}}}, "pr_author_changed"},
		"another host":  {map[string]any{"accounts": []prAccount{{Login: "alice", ID: 101, Host: "ghe.example.com"}}}, "pr_author_changed"},
		"no host":       {map[string]any{"accounts": []prAccount{{Login: "alice", ID: 101}}}, "pr_author_changed"},
		"other id":      {map[string]any{"id": "00000000000000ff"}, "pr_trigger_invalid"},
	} {
		if code, out := p.save(id, c.patch); code == http.StatusOK || out["code"] != c.code {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if len(p.triggers()) != 0 || len(p.proposals()) != 1 {
		t.Fatal("a refused save changed something")
	}
	logs := captureLogs(t)
	code, out := p.save(id, map[string]any{"title": "Edited"})
	if code != http.StatusOK {
		t.Fatalf("save = %d %v", code, out)
	}
	tr, ok := p.st.trigger(id)
	if !ok || !tr.approved() || tr.Title != "Edited" || tr.Authors[0].ID != 101 || len(p.proposals()) != 0 {
		t.Errorf("trigger %+v", tr)
	}
	if !strings.Contains(logs.String(), "pr_trigger_created") || !strings.Contains(strings.ReplaceAll(logs.String(), `"`, ""), "proposal="+id) {
		t.Errorf("audit %s", logs)
	}
	// Sent again (the answer lost): the same trigger, though it waits no more
	if code, out := p.save(id, map[string]any{"title": "Edited"}); code != http.StatusOK || out["trigger"].(map[string]any)["id"] != id || len(p.triggers()) != 1 {
		t.Errorf("again = %d %v", code, out)
	}
	if code, out := p.save(id, map[string]any{"title": "Another tab"}); code != http.StatusConflict || out["code"] != "pr_trigger_changed" {
		t.Errorf("another tab = %d %v", code, out)
	}
	if code, out := p.save("00000000000000ff", nil); code != http.StatusConflict || out["code"] != "proposal_gone" {
		t.Errorf("one that never was = %d %v", code, out)
	}
	// One left by a save whose clean-up failed is not shown, and goes with
	// the save sent again
	now := time.Now().UTC()
	if _, _, err := p.store.add(prTriggerProposal{ID: id, Repo: p.repo, Created: now, Expires: now.Add(time.Hour),
		Input: prTriggerInput{Title: "T", Authors: []string{"alice"}, Base: "main", Prompt: "x", Run: json.RawMessage(`{"kind":"claude"}`)}}); err != nil {
		t.Fatal(err)
	}
	if n := len(p.proposals()); n != 0 {
		t.Errorf("%d shown beside their trigger", n)
	}
	p.save(id, map[string]any{"title": "Edited"})
	if list, _ := p.store.list(); len(list) != 0 {
		t.Errorf("left %+v", list)
	}
	// Another account of the login was shown than the one it was saved as
	// (it changed hands between two tabs): not this save's
	bob := []prAccount{{Login: "alice", ID: 202, Host: "github.com"}}
	if code, out := p.save(id, map[string]any{"title": "Edited", "accounts": bob}); code != http.StatusConflict || out["code"] != "pr_trigger_changed" {
		t.Errorf("saved as another account = %d %v", code, out)
	}
	// Any new trigger may be held to the accounts shown, at its own path
	// only: an older Termote would leave them out at the usual one
	const own = "00000000000000ee"
	if code, out := p.save(own, map[string]any{"proposal": "", "accounts": bob}); code != http.StatusConflict || out["code"] != "pr_author_changed" {
		t.Errorf("another account = %d %v", code, out)
	}
	for _, patch := range []map[string]any{{"id": own, "accounts": aliceShown()}, {"id": own, "proposal": own}} {
		if code, out := p.do("full", http.MethodPost, prTriggersRoute, triggerBody(patch)); code != http.StatusBadRequest || out["code"] != "pr_trigger_invalid" {
			t.Errorf("%v at the usual path = %d %v", patch, code, out)
		}
	}
	if code, out := p.save(own, map[string]any{"title": "Own", "proposal": ""}); code != http.StatusOK {
		t.Errorf("a new one as shown = %d %v", code, out)
	}
	// So is a change, posted there with what it changes
	change := func(patch map[string]any) (int, map[string]any) {
		in := triggerBody(patch)
		delete(in, "workspace")
		in["updated"] = p.viewTrigger(id)["updated"]
		return p.do("full", http.MethodPost, prTriggersRoute+"/"+id, in)
	}
	for _, accounts := range [][]prAccount{nil, bob} {
		if code, out := change(map[string]any{"accounts": accounts}); code != http.StatusConflict || out["code"] != "pr_author_changed" {
			t.Errorf("change to another account = %d %v", code, out)
		}
	}
	if code, out := change(map[string]any{"title": "Changed", "accounts": aliceShown()}); code != http.StatusOK || out["trigger"].(map[string]any)["title"] != "Changed" {
		t.Errorf("change = %d %v", code, out)
	}
	if code, out := p.change(id, map[string]any{"accounts": aliceShown()}); code != http.StatusBadRequest || out["code"] != "pr_trigger_invalid" {
		t.Errorf("accounts in a PUT = %d %v", code, out)
	}
}

// A proposal its save left behind takes no place, answers none proposed
// again, and never shows again once its trigger is removed.
func TestPRProposalLeftBehind(t *testing.T) {
	p := newProposalTest(t)
	leave := func(id string) {
		t.Helper()
		now := time.Now().UTC()
		if _, _, err := p.store.add(prTriggerProposal{ID: id, Repo: p.repo, Created: now, Expires: now.Add(time.Hour),
			Input: prTriggerInput{Title: "Left", Authors: []string{"alice"}, Base: "main", Prompt: "x", Run: json.RawMessage(`{"kind":"claude"}`)}}); err != nil {
			t.Fatal(err)
		}
	}
	id := p.propose(nil)
	if code, out := p.save(id, nil); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, out)
	}
	leave(id)
	next := p.propose(map[string]any{"title": "Next"})
	if list, _ := p.store.list(); len(list) != 1 || list[0].ID != next {
		t.Errorf("after the next proposal %+v", list)
	}
	leave(id)
	tr, _ := p.st.trigger(id)
	if code, out := p.do("full", http.MethodDelete, prTriggersRoute+"/"+id+"?updated="+tr.Updated.Format(time.RFC3339Nano), nil); code != http.StatusOK {
		t.Fatalf("remove = %d %v", code, out)
	}
	if list := p.proposals(); len(list) != 1 || list[0].(map[string]any)["id"] != next {
		t.Errorf("after the removal %v", list)
	}

	// One that cannot be taken out keeps its trigger, which hides it; a file
	// nobody can read shows none, and keeps no trigger
	if code, out := p.save(next, map[string]any{"title": "Next"}); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, out)
	}
	leave(next)
	tr, _ = p.st.trigger(next)
	remove := func() (int, map[string]any) {
		return p.do("full", http.MethodDelete, prTriggersRoute+"/"+next+"?updated="+tr.Updated.Format(time.RFC3339Nano), nil)
	}
	f, err := p.store.read()
	if err != nil {
		t.Fatal(err)
	}
	f.V = prProposalsFormat + 1
	b, _ := json.Marshal(f)
	if err := os.WriteFile(p.store.path(), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := remove(); code == http.StatusOK || out["code"] != errSchedulesNewer.code {
		t.Errorf("beside a newer file = %d %v", code, out)
	}
	if n := len(p.proposals()); n != 0 || len(p.triggers()) != 1 {
		t.Errorf("%d proposals, triggers %+v", n, p.triggers())
	}
	if err := os.WriteFile(p.store.path(), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := remove(); code != http.StatusOK {
		t.Errorf("beside a file nobody can read = %d %v", code, out)
	}
}

// slowly runs act in another goroutine, and meanwhile once act's gh call args
// has begun: that call answers only after meanwhile is over.
func (p *proposalTest) slowly(args string, reply fakeGhReply, act, meanwhile func()) {
	p.t.Helper()
	reply.Until = filepath.Join(p.t.TempDir(), "answer")
	p.gh.reply(args, reply)
	before := p.gh.callsOf(args)
	done := make(chan struct{})
	go func() { defer close(done); act() }()
	for end := time.Now().Add(10 * time.Second); p.gh.callsOf(args) == before; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			p.t.Fatal("gh was not called")
		}
	}
	meanwhile()
	if err := os.WriteFile(reply.Until, nil, 0o600); err != nil {
		p.t.Error(err)
	}
	<-done
}

// A save still reading GitHub makes no trigger once another tab saved the
// proposal and removed its trigger.
func TestPRProposalSavedMeanwhile(t *testing.T) {
	p := newProposalTest(t)
	id := p.propose(nil)
	var code int
	var out map[string]any
	p.slowly("api --method=GET --hostname=github.com users/alice --jq="+ghUserJq, fakeGhReply{Out: `{"id":101,"login":"alice","type":"User"}`},
		func() { code, out = p.save(id, nil) },
		func() {
			if err := p.store.remove(id); err != nil {
				t.Error(err)
			}
		})
	if code != http.StatusConflict || out["code"] != "proposal_gone" || len(p.triggers()) != 0 {
		t.Errorf("save = %d %v, triggers %+v", code, out, p.triggers())
	}
}

// A read begun for a trigger since removed says nothing of another one made
// under its id.
func TestPRTriggerReadOfRemovedOne(t *testing.T) {
	p := newProposalTest(t)
	id := p.addTrigger(nil)["id"].(string)
	p.slowly(listPRsArgs, fakeGhReply{Out: `[]`},
		func() { p.pollAt(p.clock.Add(time.Hour)) },
		func() {
			if _, err := p.st.updateTrigger(id, "", false, func(cur *prTrigger) error {
				cur.Created, cur.GHRepo, cur.LastPoll = cur.Created.Add(time.Minute), "", time.Time{}
				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	if tr, _ := p.st.trigger(id); tr.GHRepo != "" || !tr.LastPoll.IsZero() {
		t.Errorf("trigger %+v", tr)
	}
}

func TestPRProposalDismiss(t *testing.T) {
	p := newProposalTest(t)
	id := p.propose(nil)
	if code, _ := p.do("view", http.MethodDelete, prProposalsRoute+"/"+id, nil); code != http.StatusForbidden {
		t.Errorf("view = %d", code)
	}
	if code, out := p.do("bridge-full:password", http.MethodDelete, prProposalsRoute+"/"+id, nil); code != http.StatusOK {
		t.Errorf("dismiss = %d %v", code, out)
	}
	if code, out := p.do("full", http.MethodDelete, prProposalsRoute+"/"+id, nil); code != http.StatusConflict || out["code"] != "proposal_gone" {
		t.Errorf("again = %d %v", code, out)
	}
}

// A file that cannot be read is never overwritten, one of a newer Termote is
// read only, and neither hides the triggers.
func TestPRProposalStoreFile(t *testing.T) {
	p := newProposalTest(t)
	p.propose(nil)
	kept, _ := os.ReadFile(p.store.path())
	for name, data := range map[string]string{"corrupt": "{", "no version": `{"proposals":[]}`, "large": strings.Repeat(" ", maxPRProposalsRead+1)} {
		if err := os.WriteFile(p.store.path(), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := newPRProposalStore(p.store.dir); err == nil {
			t.Errorf("%s: opened", name)
		}
		if code, out := p.do("socket", http.MethodPost, prProposalsRoute, triggerBody(nil)); code != http.StatusInternalServerError || out["code"] != "schedules_unreadable" {
			t.Errorf("%s: propose = %d %v", name, code, out)
		}
		if code, out := p.do("full", http.MethodDelete, prProposalsRoute+"/x", nil); code == http.StatusOK {
			t.Errorf("%s: dismiss = %d %v", name, code, out)
		}
		if code, out := p.do("full", http.MethodGet, prTriggersRoute, nil); code != http.StatusOK || out["proposals"] != nil {
			t.Errorf("%s: list = %d %v", name, code, out)
		}
		if now, _ := os.ReadFile(p.store.path()); string(now) != data {
			t.Errorf("%s: overwritten", name)
		}
	}
	newer := strings.Replace(string(kept), `"v":1`, fmt.Sprintf(`"v":%d`, prProposalsFormat+1), 1)
	os.WriteFile(p.store.path(), []byte(newer), 0o600)
	if err := p.store.remove("x"); !errors.Is(err, errSchedulesNewer) {
		t.Errorf("newer: %v", err)
	}
	if list, err := p.store.list(); err != nil || len(list) != 1 {
		t.Errorf("newer: %+v %v", list, err)
	}
	if _, err := newPRProposalStore(""); err == nil {
		t.Error("no dir")
	}
	part := filepath.Join(p.store.dir, ".pr-trigger-proposals-0123456789abcdef.part")
	os.WriteFile(part, nil, 0o600)
	if _, err := newPRProposalStore(p.store.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(part); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("part left: %v", err)
	}
	// One this Termote no longer takes is not shown
	if _, ok := viewPRProposal(prTriggerProposal{Input: prTriggerInput{}}, nil); ok {
		t.Error("an invalid one shown")
	}
	// Without a store everything else goes on
	p.agent.prProposals = nil
	for _, r := range [][2]string{{"POST", prProposalsRoute}, {"DELETE", prProposalsRoute + "/x"}} {
		if code, out := p.do("socket", r[0], r[1], triggerBody(nil)); code != http.StatusServiceUnavailable {
			t.Errorf("%v = %d %v", r, code, out)
		}
	}
	if code, out := p.save("00000000000000ff", nil); code != http.StatusServiceUnavailable {
		t.Errorf("save = %d %v", code, out)
	}
	if code, out := p.do("full", http.MethodGet, prTriggersRoute, nil); code != http.StatusOK || out["proposals"] != nil {
		t.Errorf("list = %d %v", code, out)
	}
	p.addTrigger(nil)
}

// What the form asks before a save: the accounts, and the pull requests that
// meet its conditions as the loop would find them. Nothing is kept.
func TestPRTriggerLooks(t *testing.T) {
	p := newProposalTest(t)
	at := p.clock
	draft, other, dev := openPR(8, at, hexOf("b")), openPR(9, at, hexOf("c")), openPR(10, at, hexOf("d"))
	draft.Draft, other.UserID, dev.Base = true, 999, "dev"
	old := openPR(3, at.Add(-time.Hour), hexOf("e"))
	p.prs(openPR(7, at, hexOf("a")), draft, other, dev, old)
	get := func(route, q string) (int, map[string]any) { return p.do("full", http.MethodGet, route+"?"+q, nil) }
	numbers := func(q string) string {
		t.Helper()
		code, out := get(prMatchesRoute, "workspace=w1&base=main&login=alice"+q)
		if code != http.StatusOK || out["more"] != false {
			t.Fatalf("matches %s = %d %v", q, code, out)
		}
		var ns []any
		for _, v := range out["prs"].([]any) {
			ns = append(ns, v.(map[string]any)["number"])
		}
		return fmt.Sprint(ns)
	}
	// Opened before a save too: they show what the conditions take
	if got := numbers(""); got != "[7 3]" {
		t.Errorf("matches %s", got)
	}
	if got := numbers("&drafts=1"); got != "[7 8 3]" {
		t.Errorf("with drafts %s", got)
	}
	if n := p.gh.callsOf(listPRsArgs); n != 1 {
		t.Errorf("listed %d times", n)
	}
	if code, out := get(prMatchesRoute, "workspace=w1&base=main&login=alice"); code != http.StatusOK ||
		out["prs"].([]any)[0].(map[string]any)["url"] != "https://github.com/o/r/pull/7" {
		t.Errorf("url %d %v", code, out)
	}
	p.gh.reply("api --method=GET --hostname=github.com users/nobody --jq="+ghUserJq, fakeGhReply{Err: "gh: Not Found (HTTP 404)", Code: 1})
	code, out := get(prAuthorsRoute, "workspace=w1&login=@Alice&login=dependabot&login=nobody")
	list, _ := out["authors"].([]any)
	if code != http.StatusOK || len(list) != 3 || list[0].(map[string]any)["id"] != 101.0 || list[1].(map[string]any)["bot"] != true {
		t.Fatalf("authors = %d %v", code, out)
	}
	if jobs, _ := p.agent.jobs.jobs(); len(jobs) != 0 || len(p.triggers()) != 0 {
		t.Error("a look made something")
	}
	for name, c := range map[string]struct{ route, q, code string }{
		"no login":     {prAuthorsRoute, "workspace=w1", "pr_trigger_invalid"},
		"bad login":    {prAuthorsRoute, "workspace=w1&login=a/b", "pr_trigger_invalid"},
		"no workspace": {prAuthorsRoute, "login=alice", "schedule_no_repo"},
		"no base":      {prMatchesRoute, "workspace=w1&login=alice", "pr_trigger_invalid"},
	} {
		if code, out := get(c.route, c.q); code == http.StatusOK || out["code"] != c.code {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	for _, as := range append([]string{"socket", "view"}, bridgeOthers...) {
		for _, r := range []string{prAuthorsRoute, prMatchesRoute} {
			if code, _ := p.do(as, http.MethodGet, r+"?workspace=w1&login=alice&base=main", nil); code != http.StatusForbidden {
				t.Errorf("%s read %s: %d", as, r, code)
			}
		}
	}
	for _, r := range []string{prAuthorsRoute, prMatchesRoute} {
		if code, _ := p.do("full", http.MethodPost, r, nil); code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d", r, code)
		}
	}
}

// A trigger being changed keeps the accounts it holds, whatever their logins
// name now, and its repository when it names no workspace.
func TestPRTriggerLooksOfTrigger(t *testing.T) {
	p := newProposalTest(t)
	id := p.addTrigger(nil)["id"].(string)
	p.user("alice", 555, "User")
	code, out := p.do("full", http.MethodGet, prAuthorsRoute+"?trigger="+id+"&login=alice", nil)
	if code != http.StatusOK || out["authors"].([]any)[0].(map[string]any)["id"] != 101.0 {
		t.Errorf("known = %d %v", code, out)
	}
	if code, out = p.do("full", http.MethodGet, prAuthorsRoute+"?workspace=w1&login=alice", nil); out["authors"].([]any)[0].(map[string]any)["id"] != 555.0 {
		t.Errorf("new = %d %v", code, out)
	}
	// A save that finds another account has the next look read it again
	p.user("alice", 777, "User")
	if code, out := p.save("00000000000000ee", map[string]any{"proposal": "", "accounts": []prAccount{{Login: "alice", ID: 555, Host: "github.com"}}}); out["code"] != "pr_author_changed" {
		t.Fatalf("save = %d %v", code, out)
	}
	if _, out = p.do("full", http.MethodGet, prAuthorsRoute+"?workspace=w1&login=alice", nil); out["authors"].([]any)[0].(map[string]any)["id"] != 777.0 {
		t.Errorf("after the save %v", out)
	}
}

func TestPRTriggerLooksFailures(t *testing.T) {
	p := newProposalTest(t)
	const q = "?workspace=w1&login=alice&base=main"
	p.gh.reply(listPRsArgs, fakeGhReply{Err: "secret words of gh", Code: 1})
	if code, out := p.do("full", http.MethodGet, prMatchesRoute+q, nil); code == http.StatusOK || out["code"] == nil || strings.Contains(fmt.Sprint(out), "secret") {
		t.Errorf("gh failing = %d %v", code, out)
	}
	p.gh.reply(listPRsArgs, fakeGhReply{Err: "gh: Not Found (HTTP 404)", Code: 1})
	if code, out := p.do("full", http.MethodGet, prMatchesRoute+q, nil); code != http.StatusBadGateway || out["code"] != errGhFailed.code {
		t.Errorf("a repository gh cannot see = %d %v", code, out)
	}
	p.gh.reply("api --method=GET --hostname=github.com users/ghost --jq="+ghUserJq, fakeGhReply{Err: "gh: Not Found (HTTP 404)", Code: 1})
	if code, out := p.do("full", http.MethodGet, prMatchesRoute+"?workspace=w1&login=ghost&base=main", nil); out["code"] != errPRAuthorUnknown.code {
		t.Errorf("no such account = %d %v", code, out)
	}
	if code, out := p.do("full", http.MethodGet, prAuthorsRoute+"?workspace=w1&login=ghost", nil); code != http.StatusOK || out["authors"].([]any)[0].(map[string]any)["id"] != 0.0 {
		t.Errorf("no such account = %d %v", code, out)
	}
	p.agent.prLooks.calls = slices.Repeat([]time.Time{time.Now()}, prLooksPerHour)
	for _, r := range []string{prMatchesRoute + q, prAuthorsRoute + "?workspace=w1&login=dependabot"} {
		if code, out := p.do("full", http.MethodGet, r, nil); code != http.StatusTooManyRequests || out["code"] != "ci_busy" {
			t.Errorf("past the bound %s = %d %v", r, code, out)
		}
	}
	// What was read goes out of date
	p.agent.prLooks.calls = nil
	p.agent.prLooks.now = func() time.Time { return time.Now().Add(time.Hour) }
	p.prs()
	if code, out := p.do("full", http.MethodGet, prMatchesRoute+q, nil); code != http.StatusOK || len(out["prs"].([]any)) != 0 {
		t.Errorf("read again = %d %v", code, out)
	}
	p.agent.prLooks.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	p.prs(make([]ghRepoPR, prListMax)...)
	if code, out := p.do("full", http.MethodGet, prMatchesRoute+q, nil); code != http.StatusOK || out["more"] != true {
		t.Errorf("a full list = %d %v", code, out)
	}
	p.agent.prLooks = nil
	if code, out := p.do("full", http.MethodGet, prMatchesRoute+q, nil); code == http.StatusOK {
		t.Errorf("without gh = %d %v", code, out)
	}
	p.agent.prLooks.forgetUsers()
}
