package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

// herdrAgentPanes are the panes of testdata/herdr-snapshot.json with an agent.
var herdrAgentPanes = []string{"wR:p1V", "wR:p22", "wR:p2A", "w13:p1", "w13:pC", "w13:pA"}

// herdrSessionsTest is the agent API over a fake Herdr whose panes each run
// a Claude Code session of their own, with a transcript saying "answer <id>".
type herdrSessionsTest struct {
	t   *testing.T
	f   *fakeHerdr
	m   *herdrMux
	a   *agentAPI
	dir string
}

func newHerdrSessionsTest(t *testing.T, status string) *herdrSessionsTest {
	t.Helper()
	f := newFakeHerdr(t)
	for _, p := range f.snapshot["panes"].([]any) {
		if pane := p.(map[string]any); pane["agent"] != nil {
			pane["agent_status"] = status
		}
	}
	f.agents = map[string]map[string]any{}
	h := &herdrSessionsTest{t: t, f: f, dir: t.TempDir()}
	t.Setenv("CLAUDE_CONFIG_DIR", h.dir)
	stubHerdrClaudeSession(t, func(string, int) (AgentSession, bool) { return AgentSession{}, false })
	if err := os.MkdirAll(filepath.Join(h.dir, "projects", "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, id := range herdrAgentPanes {
		h.run(id, i+1, status)
	}
	h.m = newTestHerdrMux(t, f)
	h.a = newAgentAPI(h.m)
	snap, err := h.m.peekSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Only the pass under test looks sessions up.
	screens := h.a.activity.screens
	h.a.activity.screens = nil
	h.a.activity.observe(h.a.activity.begin(), snap)
	h.a.activity.screens = screens
	return h
}

func herdrTestSession(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
}

// run puts session n in pane, with no event sent, as Herdr does when a
// /clear or a resume changes only the session.
func (h *herdrSessionsTest) run(pane string, n int, status string) {
	h.t.Helper()
	id := herdrTestSession(n)
	line := fmt.Sprintf(`{"type":"assistant","uuid":"u%d","timestamp":"2026-01-01T00:00:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"answer %s"}]}}`+"\n", n, id)
	if err := os.WriteFile(filepath.Join(h.dir, "projects", "p", id+".jsonl"), []byte(line), 0o600); err != nil {
		h.t.Fatal(err)
	}
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	h.f.agents[pane] = map[string]any{"agent": "claude", "agent_status": status, "agent_session": map[string]any{
		"agent": "claude", "kind": "id", "value": id, "source": "herdr:claude"}}
}

// overview makes one pass and returns each pane's last text, and how many
// agent.list and pane.get calls the pass made.
func (h *herdrSessionsTest) overview() (texts map[string]string, lists, gets int) {
	h.t.Helper()
	lists, gets = h.f.count("agent.list"), h.f.count("pane.get")
	texts = map[string]string{}
	for _, p := range h.a.readOverview("").panes {
		texts[p.PaneID] = p.LastText
	}
	return texts, h.f.count("agent.list") - lists, h.f.count("pane.get") - gets
}

func (h *herdrSessionsTest) check(what string, texts map[string]string, session map[string]int) {
	h.t.Helper()
	if len(texts) != len(herdrAgentPanes) {
		h.t.Errorf("%s: %d panes, want %d", what, len(texts), len(herdrAgentPanes))
	}
	for id, n := range session {
		if want := "answer " + herdrTestSession(n); texts[id] != want {
			h.t.Errorf("%s: pane %s says %q, want %q", what, id, texts[id], want)
		}
	}
}

func firstSessions() map[string]int {
	want := map[string]int{}
	for i, id := range herdrAgentPanes {
		want[id] = i + 1
	}
	return want
}

func TestHerdrOverviewReadsSessionsOnce(t *testing.T) {
	h := newHerdrSessionsTest(t, "working")
	want := firstSessions()
	texts, lists, gets := h.overview()
	h.check("first pass", texts, want)
	if lists != 1 || gets != 0 {
		t.Errorf("first pass: %d agent.list and %d pane.get, want 1 and 0", lists, gets)
	}

	// A /clear in one pane, right after that pass. What precedes a write
	// reads the pane itself, never the list just made.
	h.run("wR:p22", 77, "working")
	want["wR:p22"] = 77
	gets = h.f.count("pane.get")
	s, ok, err := h.m.AgentSessionNow(context.Background(), "wR:p22")
	if err != nil || !ok || s.ID != herdrTestSession(77) {
		t.Errorf("AgentSessionNow = %+v, %v, %v", s, ok, err)
	}
	if n := h.f.count("pane.get") - gets; n != 1 {
		t.Errorf("AgentSessionNow made %d pane.get, want 1", n)
	}

	// The next pass shows it, though Herdr sent no event for it.
	time.Sleep(agentCacheTTL)
	texts, lists, gets = h.overview()
	h.check("pass after /clear", texts, want)
	if lists != 1 || gets != 0 {
		t.Errorf("pass after /clear: %d agent.list and %d pane.get, want 1 and 0", lists, gets)
	}
}

func TestHerdrMenuCheckReadsSessionsOnce(t *testing.T) {
	h := newHerdrSessionsTest(t, "idle")
	snap, _ := h.a.activity.lastSnapshot()
	lists, gets := h.f.count("agent.list"), h.f.count("pane.get")
	h.a.menuBlocked(h.a.activity.begin(), snap)
	lists, gets = h.f.count("agent.list")-lists, h.f.count("pane.get")-gets
	if lists != 1 || gets != 0 {
		t.Errorf("%d agent.list and %d pane.get, want 1 and 0", lists, gets)
	}
	if n := h.f.count("pane.read"); n != len(herdrAgentPanes) {
		t.Errorf("%d screens read, want %d", n, len(herdrAgentPanes))
	}
}

// Whatever the list cannot answer is asked per pane, as without it.
func TestHerdrOverviewSessionsFallBack(t *testing.T) {
	all := len(herdrAgentPanes)
	for name, tc := range map[string]struct {
		set         func(h *herdrSessionsTest)
		lists, gets int
	}{
		"a pane the list lacks": {func(h *herdrSessionsTest) { h.f.unlisted = map[string]bool{"w13:pC": true} }, 1, 1},
		// Read too long ago to be used by the time it is answered.
		"a slow list":                   {func(h *herdrSessionsTest) { h.f.listDelay = agentCacheTTL + 50*time.Millisecond }, 1, all},
		"a Herdr that refuses the list": {func(h *herdrSessionsTest) { h.f.listRefused = true }, 1, all},
		"one session left to look up": {func(h *herdrSessionsTest) {
			h.t.Helper()
			for _, id := range herdrAgentPanes[1:] {
				if _, err := h.a.session(id); err != nil {
					h.t.Fatal(err)
				}
			}
		}, 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHerdrSessionsTest(t, "working")
			tc.set(h)
			texts, lists, gets := h.overview()
			h.check(name, texts, firstSessions())
			if lists != tc.lists || gets != tc.gets {
				t.Errorf("%d agent.list and %d pane.get, want %d and %d", lists, gets, tc.lists, tc.gets)
			}
		})
	}
}

// A value read before the call is kept for ttl from its reading, not from
// the call, so a shared reading makes no session older than a lookup would.
func TestTTLCacheDoAtCountsFromTheReading(t *testing.T) {
	c := newTTLCache[int](time.Hour)
	at := func(v int, ago time.Duration) func() (int, time.Time, error) {
		return func() (int, time.Time, error) { return v, time.Now().Add(-ago), nil }
	}
	c.doAt("k", at(1, 2*time.Hour))
	if v, _ := c.doAt("k", at(2, time.Minute)); v != 2 {
		t.Errorf("a value past ttl was served: %d", v)
	}
	if v, _ := c.doAt("k", at(3, 0)); v != 2 {
		t.Errorf("a value within ttl was read again: %d", v)
	}
}

// A caller that joins a lookup under way never gets a value read longer than
// ttl ago: it looks up its own.
func TestTTLCacheDoAtJoinedLookupPastTTL(t *testing.T) {
	for name, tc := range map[string]struct {
		ago  time.Duration
		want int
	}{"past ttl": {2 * time.Hour, 2}, "within ttl": {time.Minute, 1}} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newTTLCache[int](time.Hour)
				release, got := make(chan struct{}), make(chan int, 1)
				go c.doAt("k", func() (int, time.Time, error) {
					<-release
					return 1, time.Now().Add(-tc.ago), nil
				})
				synctest.Wait()
				go func() {
					v, _ := c.do("k", func() (int, error) { return 2, nil })
					got <- v
				}()
				// The second caller waits for the first one's lookup.
				synctest.Wait()
				close(release)
				if v := <-got; v != tc.want {
					t.Errorf("the joined caller got %d, want %d", v, tc.want)
				}
			})
		})
	}
}

// A pane whose session is cached does not wait for the list the others need.
func TestHerdrSharedSessionsSkipCachedPane(t *testing.T) {
	h := newHerdrSessionsTest(t, "working")
	cached := herdrAgentPanes[0]
	if _, err := h.a.session(cached); err != nil {
		t.Fatal(err)
	}
	// Not to expire on a slow machine
	h.a.sessions.ttl = time.Hour
	share := h.a.sharedSessions(herdrAgentPanes)
	share(cached)
	if n := h.f.count("agent.list"); n != 0 {
		t.Errorf("%d agent.list for a cached pane, want none", n)
	}
	share(herdrAgentPanes[1])
	if n := h.f.count("agent.list"); n != 1 {
		t.Errorf("%d agent.list for a pane not cached, want 1", n)
	}
}
