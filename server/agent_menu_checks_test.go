package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// menuBackend is a fakeWriter that counts what a menu check asks of it.
type menuBackend struct {
	*fakeWriter
	captures, lookups atomic.Int32
	captureErr        error
	lookupErr         error
	// held, when set, keeps a capture (already read) until it is closed
	held chan struct{}
}

func (b *menuBackend) Capture(ctx context.Context, target string) (string, error) {
	b.captures.Add(1)
	screen, _ := b.fakeWriter.Capture(ctx, target)
	b.mu.Lock()
	held, err := b.held, b.captureErr
	b.mu.Unlock()
	if held != nil {
		<-held
	}
	return screen, err
}

func (b *menuBackend) AgentSession(ctx context.Context, paneID string) (AgentSession, bool, error) {
	b.lookups.Add(1)
	b.mu.Lock()
	err := b.lookupErr
	b.mu.Unlock()
	if err != nil {
		return AgentSession{}, false, err
	}
	return b.fakeWriter.AgentSession(ctx, paneID)
}

func (b *menuBackend) set(change func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change()
}

// menuTest is the routes over a menuBackend whose pane "0" runs an idle
// Claude Code with an empty box.
type menuTest struct {
	*testing.T
	b        *menuBackend
	mux      *http.ServeMux
	a        *agentAPI
	menu     string
	noMenu   string
	parses   *atomic.Int32
	lastRead int32
}

func newMenuTest(t *testing.T) *menuTest {
	t.Helper()
	shortConfirm(t)
	f, _ := menuWriter(t)
	m := &menuTest{T: t, b: &menuBackend{fakeWriter: f}, mux: http.NewServeMux(), menu: f.screen,
		noMenu: fixtureScreen(t, "2.1.352-draft-statusline"), parses: &atomic.Int32{}}
	read := agentScreenReaders["claude"]
	agentScreenReaders["claude"] = func(s string) agentScreen { m.parses.Add(1); return read(s) }
	t.Cleanup(func() { agentScreenReaders["claude"] = read })
	f.screen = m.noMenu
	f.snap = menuSnapshot("idle")
	m.a = registerMuxRoutes(m.mux, m.b, newStreamTokenStore(), nil, nil)
	return m
}

// want reads the snapshot route and checks pane "0"'s status and how many
// screens that read captured.
func (m *menuTest) want(what, status string, captures int32) {
	m.Helper()
	if got := paneStatusIn(m.T, m.mux); got != status {
		m.Errorf("%s: status %q, want %q", what, got, status)
	}
	n := m.b.captures.Load()
	if n-m.lastRead != captures {
		m.Errorf("%s: %d captures, want %d", what, n-m.lastRead, captures)
	}
	m.lastRead = n
}

func (m *menuTest) snapStatus(status string) {
	m.b.set(func() { m.b.snap = menuSnapshot(status) })
}

func (m *menuTest) snapSession(id string) {
	s := menuSnapshot("idle")
	s.Groups[0].Tabs[0].Panes[0].Agent.sessionID = id
	m.b.set(func() { m.b.snap = s; m.b.session.ID = id })
}

// Every reader of the snapshot shares one check of a pane for menuCheckKeep;
// the next one captures again, and parses only a screen that changed.
func TestMenuCheckSharedByReaders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		w := newPushWatcher(func(ctx context.Context) (Snapshot, error) { return peekSnapshot(ctx, m.b) },
			newTestPushStore(t), (&fakePush{}).send)
		w.activity = m.a.activity
		if err := w.store.add(fcmSub(t, 1)); err != nil {
			t.Fatal(err)
		}
		readers := []func(){
			func() { paneStatusIn(t, m.mux) },
			func() { w.tick(context.Background()) },
			func() { m.a.follower.step() },
			func() { m.a.freshSnapshot(context.Background()) },
		}
		release, ok := m.a.follower.hold(1)
		if !ok {
			t.Fatal("no hold")
		}
		defer func() { release(); time.Sleep(2 * activityFollowEvery) }()
		var wg sync.WaitGroup
		// The push watcher and the follower each read in one loop; the
		// snapshot route answers any number of clients at once.
		for _, read := range append(readers, readers[0], readers[0]) {
			wg.Go(read)
		}
		wg.Wait()
		for range 4 {
			time.Sleep(time.Second)
			for _, read := range readers {
				read()
			}
		}
		if n := m.b.captures.Load(); n != 1 {
			t.Errorf("%d captures within %s, want 1", n, menuCheckKeep)
		}
		time.Sleep(time.Second)
		readers[0]()
		if n, p := m.b.captures.Load(), m.parses.Load(); n != 2 || p != 1 {
			t.Errorf("%d captures and %d parses of one screen, want 2 and 1", n, p)
		}
	})
}

func TestMenuCheckKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		m.want("no menu", "idle", 1)
		m.b.setScreen(m.menu)
		time.Sleep(menuCheckKeep - time.Millisecond)
		m.want("menu just opened", "idle", 0)
		time.Sleep(time.Millisecond)
		m.want("menu open", "blocked", 1)
		m.b.setScreen(m.noMenu)
		time.Sleep(menuCheckKeep - time.Millisecond)
		m.want("menu just closed", "blocked", 0)
		// The status kept outlives the menu, but the overview reads the
		// screen: the card names nothing the agent waits for.
		if full, view := m.a.paneWaiting("0"); full != nil || view != nil {
			t.Errorf("waiting = %+v %+v with the menu closed", full, view)
		}
		m.lastRead = m.b.captures.Load()
		time.Sleep(time.Millisecond)
		m.want("menu closed", "idle", 0) // the overview's capture, still fresh
		if p := m.parses.Load(); p != 4 {
			t.Errorf("%d parses, want 4: one per screen that changed, one of the overview", p)
		}
	})
}

// Another status or session is another check, whether the snapshot tells the
// session or it is looked up.
func TestMenuCheckAgainOnChange(t *testing.T) {
	const other = "00000000-0000-4000-8000-000000000002"
	told := func(m *menuTest) { m.snapSession(testSessionID) }
	for name, tc := range map[string]struct{ start, change func(m *menuTest) }{
		"a turn between two reads": {nil, func(m *menuTest) {
			m.snapStatus("working")
			m.want("working", "working", 0)
			m.snapStatus("idle")
		}},
		"idle to done":            {nil, func(m *menuTest) { m.snapStatus("done"); m.b.set(func() { m.b.session.Status = "done" }) }},
		"session looked up":       {nil, func(m *menuTest) { m.b.set(func() { m.b.session.ID = other }) }},
		"session in the snapshot": {told, func(m *menuTest) { m.snapSession(other) }},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newMenuTest(t)
				if tc.start != nil {
					tc.start(m)
				}
				m.want("before", "idle", 1)
				m.b.setScreen(m.menu)
				time.Sleep(agentCacheTTL)
				tc.change(m)
				m.want("after", "blocked", 1)
			})
		})
	}
}

// A pane back in a state it left is checked again, and a check of a new state
// never takes a capture from before it, however recent.
func TestMenuCheckBackToAState(t *testing.T) {
	const other = "00000000-0000-4000-8000-000000000002"
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		m.snapSession(testSessionID)
		m.want("first", "idle", 1)
		time.Sleep(agentCacheTTL)
		m.snapSession(other)
		m.want("other session", "idle", 1)
		m.b.setScreen(m.menu)
		m.snapSession(testSessionID)
		// The lookup still holds the other session: nothing is read or kept.
		m.want("back, looked up as the other", "idle", 0)
		time.Sleep(agentCacheTTL)
		m.want("back", "blocked", 1)
	})
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		m.want("idle", "idle", 1)
		m.b.setScreen(m.menu)
		m.snapStatus("working")
		m.want("working", "working", 0)
		m.snapStatus("idle")
		m.want("idle again at once", "blocked", 1)
	})
}

// A reader held up between entering a state and its check may check after the
// pane left that state: the pane's return to it does not use that check.
func TestMenuCheckLateReader(t *testing.T) {
	c := newMenuChecks()
	a, b := menuKey("0", "idle", "a", ""), menuKey("0", "idle", "b", "")
	drops := 0
	drop := func() { drops++ }
	c.enter(1, a, drop)
	c.enter(2, b, drop)
	c.check(a, func() (string, bool) { return "", true }) // the late one
	c.enter(3, a, drop)
	read := false
	c.check(a, func() (string, bool) { read = true; return "", true })
	if !read || drops != 3 {
		t.Errorf("screen read again: %v, captures dropped %d times, want 3", read, drops)
	}
	c.enter(4, a, drop)
	c.check(a, func() (string, bool) { t.Error("not shared in the same state"); return "", true })
	if drops != 3 {
		t.Error("captures dropped with no change")
	}
}

// A snapshot read before the pane changed and observed after a newer one is
// answered by the screen, and changes nothing of what the newer one found.
func TestMenuCheckOlderSnapshot(t *testing.T) {
	for name, newer := range map[string]string{"at rest otherwise": "done", "at work": "working"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newMenuTest(t)
				see := func(gen uint64, snap Snapshot) string {
					snap.Groups[0].Tabs[0].Panes[0].Agent.sessionID = testSessionID
					p, _ := findAgentPane(m.a.menuBlocked(gen, snap), "0")
					return p.status()
				}
				see(1, menuSnapshot("idle"))
				see(3, menuSnapshot(newer))
				m.b.setScreen(m.menu)
				time.Sleep(agentCacheTTL)
				if got := see(2, menuSnapshot("idle")); got != "blocked" {
					t.Errorf("older read = %q, want what the screen shows", got)
				}
				m.a.menuBlocked(2, Snapshot{})
				see(2, menuSnapshot("working"))
				if got, want := m.a.menus.states["0"], (menuState{gen: 3}); got != want {
					t.Errorf("state = %+v, want %+v", got, want)
				}
				m.b.setScreen(m.noMenu)
				if got := see(4, menuSnapshot("idle")); got != "idle" {
					t.Errorf("back at rest = %q, want idle", got)
				}
			})
		})
	}
}

// A read that ends after its pane closed (a check under way, a job's status)
// leaves nothing behind, though no snapshot has the pane any more.
func TestMenuCheckReadAfterClose(t *testing.T) {
	c := newMenuChecks()
	c.enter(1, menuKey("0", "idle", "a", ""), func() {})
	c.enter(3, menuKey("1", "idle", "b", ""), func() {})
	c.read("1", "")
	c.keepOnly(2, nil)
	c.read("0", "")
	c.keepOnly(2, nil)
	if _, ok := c.screens["0"]; ok {
		t.Error("the closed pane's screen is still held")
	}
	if _, ok := c.screens["1"]; !ok {
		t.Error("the screen of a pane a newer read found was dropped")
	}
}

// A snapshot read before a pane closed keeps nothing of it, nor does it bring
// the pane back; a pane a newer snapshot has for the first time is open to
// any read of it.
func TestMenuCheckOlderThanTheClose(t *testing.T) {
	c := newMenuChecks()
	key := menuKey("0", "idle", "a", "")
	drop := func() {}
	c.keepOnly(1, map[string]bool{"0": true})
	if !c.enter(1, key, drop) {
		t.Error("a pane at rest was not entered")
	}
	c.keepOnly(3, nil)
	c.leave(2, "0")
	c.keepOnly(2, map[string]bool{"0": true})
	if c.enter(2, key, drop) || len(c.states) != 0 {
		t.Errorf("states = %v after an older read", c.states)
	}
	c.keepOnly(5, map[string]bool{"0": true})
	if !c.enter(4, key, drop) || !c.enter(5, key, drop) {
		t.Error("the pane is back but was not entered")
	}
}

// A pane that went to another state and back, the read that found the other
// one looked at last: it does not set the state, but what was kept may have
// been read off the screen of that state and is dropped, with its captures.
func TestMenuCheckOlderOtherState(t *testing.T) {
	a, b := menuKey("0", "idle", "a", ""), menuKey("0", "idle", "b", "")
	for name, late := range map[string]func(c *menuChecks){
		"at rest": func(c *menuChecks) {
			if c.enter(2, b, func() { t.Error("an older read dropped captures") }) {
				t.Error("an older read set the state")
			}
		},
		"at work": func(c *menuChecks) { c.leave(2, "0") },
	} {
		c := newMenuChecks()
		c.enter(1, a, func() {})
		c.check(a, func() (string, bool) { return "", true })
		c.enter(3, a, func() {})
		late(c)
		dropped, read := false, false
		if !c.enter(4, a, func() { dropped = true }) {
			t.Errorf("%s: the next read did not set the state", name)
		}
		c.check(a, func() (string, bool) { read = true; return "", true })
		if !dropped || !read {
			t.Errorf("%s: captures dropped %v, screen read %v, want both", name, dropped, read)
		}
	}
}

// A check under way when a newer read corrects it is not used again.
func TestMenuCheckCorrectedUnderWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		m.b.setScreen(m.menu)
		held := make(chan struct{})
		m.b.set(func() { m.b.held = held })
		go m.a.freshSnapshot(context.Background())
		synctest.Wait()
		m.a.menus.correct("0", false)
		m.b.setScreen(m.noMenu)
		m.b.set(func() { m.b.held = nil })
		close(held)
		synctest.Wait()
		time.Sleep(agentCacheTTL)
		if got := paneStatusIn(t, m.mux); got != "idle" {
			t.Errorf("status = %q, want idle", got)
		}
	})
}

// The snapshot's own session spares the lookup: only a capture needs it.
func TestMenuCheckLooksUpForCaptureOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		m.snapSession(testSessionID)
		for range 4 {
			paneStatusIn(t, m.mux)
			time.Sleep(time.Second)
		}
		if n := m.b.lookups.Load(); n != 1 {
			t.Errorf("%d session lookups in %s, want 1", n, menuCheckKeep)
		}
		// The agent works again, which the snapshot does not show yet:
		// nothing is read off its screen, nor kept.
		m.b.set(func() { m.b.session.Status = "working"; m.b.screen = m.menu })
		m.lastRead = m.b.captures.Load()
		time.Sleep(time.Second)
		m.want("works again", "idle", 0)
		m.b.set(func() { m.b.session.Status = "idle" })
		time.Sleep(agentCacheTTL)
		m.want("at rest again", "blocked", 1)
	})
}

// A dialog the agent's own status reports shows at once, with no screen read.
func TestMenuCheckNotForBlocked(t *testing.T) {
	m := newMenuTest(t)
	m.want("idle", "idle", 1)
	m.snapStatus("blocked")
	m.want("blocked", "blocked", 0)
}

func TestMenuCheckFailedNotKept(t *testing.T) {
	failure := errors.New("no answer")
	for name, fail := range map[string]func(m *menuTest, err error){
		"capture":        func(m *menuTest, err error) { m.b.set(func() { m.b.captureErr = err }) },
		"session lookup": func(m *menuTest, err error) { m.b.set(func() { m.b.lookupErr = err }) },
		"session lookup, told by the snapshot": func(m *menuTest, err error) {
			m.snapSession(testSessionID)
			m.b.set(func() { m.b.lookupErr = err })
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newMenuTest(t)
				m.b.setScreen(m.menu)
				fail(m, failure)
				if got := paneStatusIn(t, m.mux); got != "idle" {
					t.Errorf("status = %q, want idle", got)
				}
				fail(m, nil)
				time.Sleep(agentCacheTTL)
				if got := paneStatusIn(t, m.mux); got != "blocked" {
					t.Errorf("status of the next read = %q, want blocked", got)
				}
			})
		})
	}
}

// Whatever an answer comes to, the next read of the pane reads its screen
// again, never a capture made before the keys.
func TestMenuCheckAgainAfterAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		set    func(m *menuTest)
		status int
		code   string
		want   string
	}{
		"answered": {func(*menuTest) {}, http.StatusNoContent, "", "idle"},
		"not seen to close": {func(m *menuTest) {
			keys := m.b.onKeys
			m.b.onKeys = func(f *fakeWriter, k []string) {
				if k[0] != "Enter" {
					keys(f, k)
				}
			}
		}, http.StatusBadGateway, "answer_not_confirmed", "blocked"},
		"screen changed": {func(m *menuTest) { m.b.setScreen(m.noMenu) }, http.StatusConflict, "prompt_changed", "idle"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newMenuTest(t)
				m.b.setScreen(m.menu)
				m.want("menu", "blocked", 1)
				p := getPrompt(t, m.mux, "0")
				tc.set(m)
				code, body := postJSON(t, m.mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": p["promptId"], "choice": 2})
				if got, _ := body["code"].(string); code != tc.status || got != tc.code {
					t.Fatalf("answer = %d %v, want %d %q", code, body, tc.status, tc.code)
				}
				if name == "screen changed" && len(m.b.keys) != 0 {
					t.Errorf("keys %v sent to a menu that is gone", m.b.keys)
				}
				m.lastRead = m.b.captures.Load()
				m.want("right after", tc.want, 1)
			})
		})
	}
}

// A check under way when the pane is answered is not kept: it may have read
// the screen from before the keys.
func TestMenuCheckUnderWayAtAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		held := make(chan struct{})
		m.b.set(func() { m.b.screen, m.b.held = m.menu, held })
		got := make(chan string, 1)
		go func() { got <- paneStatusIn(t, m.mux) }()
		synctest.Wait()
		m.b.set(func() { m.b.screen, m.b.held = m.noMenu, nil })
		m.a.screenAnswered("0")
		m.lastRead = m.b.captures.Load()
		m.want("while the old check runs", "idle", 1)
		close(held)
		if s := <-got; s != "blocked" {
			t.Errorf("the old check says %q, want what it read", s)
		}
		m.want("once the old check ended", "idle", 0)
	})
}

// What is kept never stands for the screen: the card, a message and an answer
// read it themselves.
func TestMenuCheckNeverDecidesAWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		m.want("no menu", "idle", 1)
		m.b.setScreen(m.menu)
		time.Sleep(agentCacheTTL)
		m.want("menu just opened", "idle", 0)
		if p := getPrompt(t, m.mux, "0"); p == nil || p["kind"] != "select" || p["promptId"] == nil {
			t.Errorf("card = %v", p)
		}
		code, body := postJSON(t, m.mux, "/api/mux/panes/0/agent/message", map[string]string{"text": "2", "cursor": cursorFor(testSessionID)})
		if code != http.StatusConflict || body["code"] != "agent_blocked" {
			t.Errorf("message = %d %v", code, body)
		}
		if len(m.b.pasted) != 0 || len(m.b.keys) != 0 {
			t.Errorf("pasted %v, keys %v onto a menu", m.b.pasted, m.b.keys)
		}
	})
}

// Nothing is kept of a pane that closed or no longer rests, so an id used
// again starts over and the memory follows the panes.
func TestMenuCheckForgetsGonePanes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		m.b.setScreen(m.menu)
		m.want("menu", "blocked", 1)
		m.b.set(func() { m.b.snap = Snapshot{Groups: []Group{{ID: "w1"}}} })
		m.a.freshSnapshot(context.Background())
		if n, s := len(m.a.menus.kept.entries), len(m.a.menus.screens); n != 0 || s != 0 {
			t.Errorf("%d checks and %d screens kept of no pane", n, s)
		}
		m.b.setScreen(m.noMenu)
		time.Sleep(agentCacheTTL)
		m.snapStatus("idle")
		m.want("the id used again", "idle", 1)
	})
}

// menuHerdr makes a pass over h's snapshot and returns the calls it made.
func menuHerdr(h *herdrSessionsTest) string {
	h.t.Helper()
	snap, _ := h.a.activity.lastSnapshot()
	from := len(h.f.callLog())
	h.a.menuBlocked(h.a.activity.begin(), snap)
	n := map[string]int{}
	for _, c := range h.f.callLog()[from:] {
		n[strings.Fields(c)[0]]++
	}
	var out []string
	for _, c := range []string{"agent.list", "pane.get", "pane.read"} {
		out = append(out, c+"="+string(rune('0'+n[c])))
	}
	return strings.Join(out, " ")
}

// On Herdr a pass asks one agent.list and looks at no process, whether or not
// its checks are kept; another session, which Herdr sends no event for, is
// checked again.
func TestMenuCheckHerdrCalls(t *testing.T) {
	h := newHerdrSessionsTest(t, "idle")
	h.a.menus.kept.ttl = time.Hour // not to expire on a slow machine
	// Not counted by pane.process_info, which the snapshot also asks, in the
	// background, for the panes' program names.
	var walks atomic.Int32
	stubHerdrClaudeSession(t, func(string, int) (AgentSession, bool) { walks.Add(1); return AgentSession{}, false })
	if got := menuHerdr(h); got != "agent.list=1 pane.get=0 pane.read=6" {
		t.Errorf("first pass: %s", got)
	}
	if got := menuHerdr(h); got != "agent.list=1 pane.get=0 pane.read=0" {
		t.Errorf("second pass: %s", got)
	}
	time.Sleep(agentCacheTTL)
	h.run("wR:p22", 77, "idle")
	h.run("w13:pC", 5, "working") // the snapshot does not show it yet
	if got := menuHerdr(h); got != "agent.list=1 pane.get=0 pane.read=1" {
		t.Errorf("pass after /clear: %s", got)
	}
	if n := walks.Load(); n != 0 {
		t.Errorf("%d panes had their processes looked at, want none", n)
	}
}

func TestMenuCheckHerdrFallsBack(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(h *herdrSessionsTest)
		want string
	}{
		"list refused":  {func(h *herdrSessionsTest) { h.f.listRefused = true }, "agent.list=1 pane.get=6 "},
		"pane unlisted": {func(h *herdrSessionsTest) { h.f.unlisted = map[string]bool{"w13:pC": true} }, "agent.list=1 pane.get=1 "},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHerdrSessionsTest(t, "idle")
			tc.set(h)
			if got := menuHerdr(h); !strings.HasPrefix(got, tc.want) || !strings.HasSuffix(got, " pane.read=6") {
				t.Errorf("calls %s, want %s... pane.read=6", got, tc.want)
			}
		})
	}
}

// ListAgentStates names a Claude Code's session and no other agent's.
func TestHerdrListAgentStates(t *testing.T) {
	h := newHerdrSessionsTest(t, "idle")
	h.f.mu.Lock()
	h.f.agents["wR:p1V"]["agent_status"] = "odd"
	h.f.agents["wR:p22"]["agent"] = "codex"
	h.f.agents["wR:p2A"]["agent_session"] = nil
	h.f.mu.Unlock()
	got, err := h.m.ListAgentStates(context.Background())
	if err != nil || len(got) != len(herdrAgentPanes) {
		t.Fatalf("states = %v %v", got, err)
	}
	for id, want := range map[string]AgentSession{
		"wR:p1V": {Agent: "claude", ID: herdrTestSession(1), Status: "unknown", Target: "wR:p1V"},
		"wR:p22": {Agent: "codex", Status: "idle", Target: "wR:p22"},
		"wR:p2A": {Agent: "claude", Status: "idle", Target: "wR:p2A"},
		"w13:p1": {Agent: "claude", ID: herdrTestSession(4), Status: "idle", Target: "w13:p1"},
	} {
		if got[id] != want {
			t.Errorf("%s = %+v, want %+v", id, got[id], want)
		}
	}
}

// A backend whose screens cannot be read shows the statuses it reports.
func TestMenuCheckNeedsScreens(t *testing.T) {
	got := newAgentAPI(&fakeMux{}).menuBlocked(1, menuSnapshot("idle"))
	if p, ok := findAgentPane(got, "0"); !ok || p.status() != "idle" {
		t.Errorf("pane = %+v %v", p, ok)
	}
}

// The other way round: a menu the user closed in the terminal stops nothing.
func TestMenuCheckOldMenuStopsNoWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		m.b.setScreen(m.menu)
		m.want("menu", "blocked", 1)
		m.b.setScreen(boxScreen(""))
		typing(m.b.fakeWriter)
		time.Sleep(agentCacheTTL)
		m.want("menu just closed", "blocked", 0)
		snap, err := m.a.freshSnapshot(context.Background())
		p, ok := findAgentPane(snap, "0")
		if err != nil || !ok || p.status() != "blocked" {
			t.Fatalf("pane = %+v %v", p, err)
		}
		m.b.set(func() { m.b.captureErr = errors.New("no answer") })
		if m.a.askerAtRest(p, labSession) {
			t.Error("at rest with the screen not read")
		}
		m.b.set(func() { m.b.captureErr = nil })
		time.Sleep(agentCacheTTL)
		if !m.a.askerAtRest(p, labSession) {
			t.Error("not at rest with the menu closed")
		}
		p.pane.Agent = &AgentInfo{Name: "claude", Status: "blocked"}
		if m.a.askerAtRest(p, labSession) {
			t.Error("at rest with a dialog of the agent's own status")
		}
		if p := getPrompt(t, m.mux, "0"); p != nil {
			t.Errorf("card = %v", p)
		}
		code, body := postJSON(t, m.mux, "/api/mux/panes/0/agent/message", map[string]string{"text": "go on", "cursor": cursorFor(testSessionID)})
		if code != http.StatusNoContent {
			t.Errorf("message = %d %v", code, body)
		}
		time.Sleep(activityFollowGrace + 2*activityFollowEvery) // the follower lets go
	})
}

// An automatic send reads the screen before it counts the agent at rest, so
// a menu that just opened costs it no try; the kept check is then corrected.
func TestMenuNowCorrectsTheCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		atRest := func() bool {
			snap, err := m.a.freshSnapshot(context.Background())
			p, ok := findAgentPane(snap, "0")
			if err != nil || !ok {
				t.Fatal(err)
			}
			return m.a.askerAtRest(p, labSession)
		}
		if !atRest() {
			t.Error("an empty box is not at rest")
		}
		m.lastRead = m.b.captures.Load()
		m.b.setScreen(m.menu)
		time.Sleep(agentCacheTTL)
		m.want("menu just opened", "idle", 0)
		if atRest() {
			t.Error("a menu counts as at rest")
		}
		if got := paneStatusIn(t, m.mux); got != "blocked" {
			t.Errorf("status once corrected = %q, want blocked", got)
		}
		m.b.set(func() { m.b.captureErr = errors.New("no answer") })
		time.Sleep(agentCacheTTL)
		if menu, ok := m.a.menuNow("0", labSession); menu || ok {
			t.Errorf("a failed capture = %v %v", menu, ok)
		}
		working := labSession
		working.Status = "working"
		if menu, ok := m.a.menuNow("0", working); menu || ok {
			t.Errorf("a working agent = %v %v", menu, ok)
		}
	})
}

// A job's status goes by the screen, not by the menu a snapshot was told of;
// with no screen to tell, no wait may end on it. A dialog the agent's own
// status tells of needs no screen.
func TestJobStatusReadsTheMenu(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMenuTest(t)
		runs := false
		status := func(ag AgentInfo) string {
			snap := menuSnapshot("")
			snap.Groups[0].Tabs[0].Panes[0].Agent = &ag
			p, _ := findAgentPane(snap, "0")
			j := job{Agent: &jobAgent{Key: p.key(), PaneID: "0", Kind: "claude", PID: labSession.PID, Start: labSession.ProcStart}}
			time.Sleep(agentCacheTTL)
			live := m.a.jobLiveRead(snap, j, false)
			runs = live.runs()
			return live.Status
		}
		idle, menu := AgentInfo{Name: "claude", Status: "idle"}, AgentInfo{Name: "claude", Status: "blocked", screenMenu: true}
		check := func(what string, ag AgentInfo, want string) {
			t.Helper()
			if got := status(ag); got != want {
				t.Errorf("%s: %q, want %q", what, got, want)
			}
			if !runs {
				t.Errorf("%s: the job's agent does not run", what)
			}
		}
		check("menu closed since", menu, "idle")
		m.b.setScreen(m.menu)
		check("menu opened since", idle, "blocked")
		m.b.set(func() { m.b.captureErr = errors.New("no answer") })
		check("menu, screen not read", menu, "unknown")
		check("no menu, screen not read", idle, "idle")
		check("dialog of its own", AgentInfo{Name: "claude", Status: "blocked"}, "blocked")
	})
}

// The agent of a job runs only when it was found in its pane.
func TestJobLiveRuns(t *testing.T) {
	for _, l := range []jobLive{{}, {Status: "gone"}, {Status: "unknown"}} {
		if l.runs() {
			t.Errorf("%+v runs", l)
		}
	}
}

// forgetUnless drops, of the keys with its prefix, any call under way too:
// its value is not known yet, and those waiting for it still get it.
func TestTTLCacheForgetUnless(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newTTLCache[int](time.Hour)
		one := func(v int) func() (int, error) { return func() (int, error) { return v, nil } }
		c.do("k a", one(1))
		c.do("k b", one(2))
		c.do("other", one(1))
		release := make(chan struct{})
		go c.do("k under way", func() (int, error) { <-release; return 1, nil })
		synctest.Wait()
		c.forgetUnless("k", func(v int) bool { return v == 2 })
		close(release)
		synctest.Wait()
		for key, want := range map[string]bool{"k a": false, "k b": true, "k under way": false, "other": true} {
			if _, ok := c.peek(key); ok != want {
				t.Errorf("%s kept: %v, want %v", key, ok, want)
			}
		}
	})
}
