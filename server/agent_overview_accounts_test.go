package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// accountsOnlyFixture serves an overview with two Codex panes on one
// CODEX_HOME, plan limits read with the user's consent, and a clock for the
// accounts kept.
type accountsOnlyFixture struct {
	mux   *http.ServeMux
	agent *agentAPI
	m     *overviewFakeMux
	plan  *planFixture
	home  string // the panes' CODEX_HOME
	now   time.Time
}

func newAccountsOnlyFixture(t *testing.T) *accountsOnlyFixture {
	t.Helper()
	f := &accountsOnlyFixture{home: t.TempDir(), plan: newPlanFixture(t), now: time.Now()}
	b, err := os.ReadFile("testdata/codex/rollout-usage-0.162.1.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rollout := writeRollout(t, f.home, testCodexID, string(b))
	f.m = &overviewFakeMux{filesFakeMux: filesFakeMux{fakeMux: fakeMux{snap: agentPanes(2)}},
		s: AgentSession{Agent: "codex", ID: testCodexID, CodexHome: f.home, Rollout: rollout}, found: true}
	f.mux, f.agent = newOverviewServer(t, f.m)
	f.agent.accounts.now = func() time.Time { return f.now }
	f.plan.p.setConsent(true, nil)
	f.agent.planLimits = f.plan.p
	return f
}

func (f *accountsOnlyFixture) snapshot() {
	serve(f.mux, httptest.NewRequest(http.MethodGet, "/api/mux/snapshot", nil))
}

func (f *accountsOnlyFixture) get(t *testing.T, query string) (overviewResponse, string) {
	t.Helper()
	return f.do(t, httptest.NewRequest(http.MethodGet, "/api/mux/overview"+query, nil))
}

func (f *accountsOnlyFixture) do(t *testing.T, req *http.Request) (overviewResponse, string) {
	t.Helper()
	rec := serve(f.mux, req)
	var res overviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("%s = %d %s", req.URL, rec.Code, rec.Body)
	}
	return res, rec.Body.String()
}

func hasAccount(res overviewResponse, key string) bool {
	for _, a := range res.Accounts {
		if a.Key == key {
			return true
		}
	}
	return false
}

// Polled with ?only=accounts, the panes are read once a minute; any newer
// read of every pane counts as that one.
func TestOverviewAccountsOnlyReadsPanesOnceAMinute(t *testing.T) {
	f := newAccountsOnlyFixture(t)
	f.snapshot()
	key := accountKey(f.home)
	poll := func(want int32, when string) {
		t.Helper()
		res, body := f.get(t, "?only=accounts&limits=1")
		if !strings.Contains(body, `"panes":[]`) || !hasAccount(res, key) {
			t.Fatalf("%s: %s", when, body)
		}
		if n := f.m.sessions.Load(); n != want {
			t.Fatalf("%s: %d session lookups, want %d", when, n, want)
		}
	}
	// The first read after the server started has the Codex numbers.
	res, _ := f.get(t, "?only=accounts")
	one := f.m.sessions.Load()
	if !hasAccount(res, key) || one == 0 {
		t.Fatalf("first read = %+v after %d lookups", res, one)
	}
	for range 11 {
		f.now = f.now.Add(5 * time.Second)
		poll(one, "within a minute")
	}
	f.now = f.now.Add(5 * time.Second)
	poll(2*one, "a minute later")

	// An overview open elsewhere reads the panes: used for the next minute.
	f.now = f.now.Add(50 * time.Second)
	if res, _ := f.get(t, ""); len(res.Panes) != 2 {
		t.Fatalf("full read = %+v", res)
	}
	f.now = f.now.Add(59 * time.Second)
	poll(3*one, "after a full read")
	f.now = f.now.Add(time.Second)
	poll(4*one, "a minute after the full read")
	f.plan.p.wait()
}

// ?only=accounts keeps the overview's guards, its email rule and what
// ?limits=1 means; ?pane= is as without it.
func TestOverviewAccountsOnlyGuards(t *testing.T) {
	f := newAccountsOnlyFixture(t)
	f.snapshot()
	f.get(t, "?only=accounts")
	f.plan.p.wait()
	if n := f.plan.api.count(); n != 0 {
		t.Fatalf("without limits=1 the providers were asked %d times", n)
	}
	if res, _ := f.get(t, "?only=accounts&limits=1"); strings.Join(res.AccountsLoading, ",") != "claude,codex" {
		t.Errorf("accountsLoading = %v", res.AccountsLoading)
	}
	f.plan.p.wait()
	if n := f.plan.api.count(); n != 2 {
		t.Fatalf("with limits=1 the providers were asked %d times", n)
	}
	const url = "/api/mux/overview?only=accounts&limits=1"
	if _, body := f.get(t, "?only=accounts&limits=1"); !strings.Contains(body, "@example.test") || strings.Contains(body, f.home) {
		t.Errorf("full client: %s", body)
	}
	if res, body := f.do(t, asView(httptest.NewRequest(http.MethodGet, url, nil))); len(res.Accounts) != 3 || strings.Contains(body, "@example.test") {
		t.Errorf("view-only client: %s", body)
	}
	if _, body := f.do(t, asBridge(httptest.NewRequest(http.MethodGet, url, nil), roleFull, "socket")); strings.Contains(body, "@example.test") {
		t.Errorf("another Termote's CLI: %s", body)
	}
	cross := httptest.NewRequest(http.MethodGet, url, nil)
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(f.mux, cross); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site = %d", rec.Code)
	}
	if res, _ := f.get(t, "?pane=w1:pa&only=accounts"); len(res.Panes) != 1 {
		t.Errorf("one pane = %+v", res.Panes)
	}
	// A value it does not know is ignored.
	if res, _ := f.get(t, "?only=other"); len(res.Panes) != 2 {
		t.Errorf("only=other = %+v", res.Panes)
	}
}

// A read before the first snapshot is not kept: the panes are read as soon
// as they are known.
func TestOverviewAccountsOnlyBeforeASnapshot(t *testing.T) {
	f := newAccountsOnlyFixture(t)
	key := accountKey(f.home)
	if res, body := f.get(t, "?only=accounts"); hasAccount(res, key) || !strings.Contains(body, `"panes":[]`) {
		t.Fatalf("before a snapshot = %s", body)
	}
	f.snapshot()
	if res, _ := f.get(t, "?only=accounts"); !hasAccount(res, key) {
		t.Fatalf("after the snapshot = %+v", res)
	}
}

func TestKeptAccounts(t *testing.T) {
	now := time.Now()
	// read is one read of every pane: "p:a1" gave account a with plan 1,
	// "p" gave none, "p:?" was not read.
	read := func(panes ...string) overviewRead {
		r := overviewRead{panes: []overviewPane{}}
		for _, s := range panes {
			key, acc, _ := strings.Cut(s, ":")
			p := overviewPane{PaneID: key, Key: key, Unavailable: []string{"changes"}}
			switch acc {
			case "":
			case "?":
				p.Unavailable = append(p.Unavailable, "transcript")
			default:
				p.AccountKey = acc[:1]
				if !slices.ContainsFunc(r.accounts, func(a overviewAccount) bool { return a.Key == acc[:1] }) {
					r.accounts = append(r.accounts, overviewAccount{Key: acc[:1], Plan: acc[1:]})
				}
			}
			r.panes = append(r.panes, p)
		}
		return r
	}
	k := newKeptAccounts()
	k.now = func() time.Time { return now }
	check := func(when string, fresh bool, plans string) {
		t.Helper()
		accs, ok := k.get()
		var got []string
		for _, a := range accs {
			got = append(got, a.Key+a.Plan)
		}
		if ok != fresh || strings.Join(got, ",") != plans {
			t.Errorf("%s: fresh %v accounts %v, want %v %s", when, ok, got, fresh, plans)
		}
	}
	check("nothing read", false, "")
	// Until a read got through every pane, one that did not is made again,
	// a few times only; a pane not read this time keeps what it gave.
	k.keep(read("p:a1", "q:?", "r:?"))
	check("first try", false, "a1")
	k.keep(read("p:?", "q:b1", "r:?"))
	check("second try", false, "b1,a1")
	k.keep(read("p:?", "q:?", "r:?"))
	check("last try", true, "a1,b1")
	// A whole read replaces everything; a later partial one keeps what its
	// unread panes gave, once per account, for the whole minute.
	k.keep(read("p:a2", "q:a2", "r:c2", "s"))
	check("whole", true, "a2,c2")
	k.keep(read("p:?", "q:?", "r:c3", "s:?"))
	check("partial after a whole one", true, "c3,a2")
	// The panes that gave an account are gone: so is it, though another
	// pane is never read.
	k.keep(read("r:?", "s:?"))
	check("their panes gone", true, "c3")
	now = now.Add(overviewAccountsEvery)
	check("a minute later", false, "c3")
	// No agent left: nothing kept, and the next request looks again.
	k.keep(read("p:a2"))
	k.keep(read())
	check("no panes", false, "")
}
