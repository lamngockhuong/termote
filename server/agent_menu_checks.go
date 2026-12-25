package main

import (
	"context"
	"crypto/sha256"
	"slices"
	"strings"
	"sync"
	"time"
)

// Whether a Claude Code at rest shows a menu, or a held message ("menu" below
// is either, AgentPrompt.screenOnly), its status does not report is
// read off its screen (agentAPI.menuBlocked) before every snapshot observed:
// each open PWA's, the push watcher's, the held waits'. They share one check
// of a pane for menuCheckKeep. What is kept only sets the status a snapshot
// shows: a key sent, a dialog's card and a message all read the screen
// themselves (handlePrompt, answer, noDialog).

// menuCheckKeep is how long a pane's check is used again, counted from before
// its screen was asked for. A menu that opens or closes with no change of the
// agent's status or session shows that much later at most, plus the age of a
// shared capture: agentCacheTTL and the time it took.
const menuCheckKeep = 5 * time.Second

// menuCheck is one check of a pane. failed: its screen was not read, so it
// shows no menu and is not kept.
type menuCheck struct{ menu, failed bool }

// menuScreen is what a pane's last screen read as, by its hash: the screen's
// text is never kept.
type menuScreen struct {
	sum  [sha256.Size]byte
	menu bool
}

// menuChecks keeps the menu checks of the panes at rest, in memory only.
type menuChecks struct {
	// kept, by menuKey: another status, session or target is another check
	kept *ttlCache[menuCheck]
	mu   sync.Mutex
	// screens by pane id: a screen that did not change is not parsed again
	screens map[string]menuScreen
	// states is each pane of the newest snapshot, by id; newest numbers the
	// read of it. A pane without a state was not in it.
	states map[string]menuState
	newest uint64
}

// menuState is the state a pane was last seen in: its menuKey, empty when it
// was not at rest, and the number of the snapshot read that saw it.
type menuState struct {
	key string
	gen uint64
}

func newMenuChecks() *menuChecks {
	return &menuChecks{kept: newTTLCache[menuCheck](menuCheckKeep), screens: map[string]menuScreen{}, states: map[string]menuState{}}
}

// menuKey starts with the pane id, which menuKeyPane takes back.
func menuKey(paneID, status, sessionID, target string) string {
	return strings.Join([]string{paneID, status, sessionID, target}, "\x00")
}

func menuKeyPane(key string) string {
	id, _, _ := strings.Cut(key, "\x00")
	return id
}

// The snapshot reads are numbered as they start (activityTracker.gen) and may
// end in any order. What enter, leave and keepOnly make of that:
//   - only a read no older than the one that found a pane's present state sets
//     its state;
//   - any read that found another state, however old, drops the pane's checks:
//     the pane was in that state at some time a check may have looked at it;
//   - a check is registered after enter, so maybe after the pane left that
//     state: entering a state drops the checks under it as well.

// enter says that the read numbered gen found the pane of key in that state.
// Entering it also drops the pane's captures (dropCaptures), which may show
// the state it left; no reader checks the new state before that is done. It
// is false for an older read: what it sees is not kept.
func (c *menuChecks) enter(gen uint64, key string, dropCaptures func()) bool {
	paneID := menuKeyPane(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	if st := c.states[paneID]; st.key == key {
		c.states[paneID] = menuState{key, max(gen, st.gen)}
		return true
	}
	if !c.leaveLocked(gen, paneID) {
		return false
	}
	c.states[paneID] = menuState{key, gen}
	dropCaptures()
	return true
}

// leave says that the read numbered gen found paneID not at rest.
func (c *menuChecks) leave(gen uint64, paneID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.leaveLocked(gen, paneID)
}

// leaveLocked drops the checks of paneID, which the read numbered gen found
// in another state than its present one, and leaves it in none, to be entered
// again; false when a newer read found that state, or found the pane closed.
func (c *menuChecks) leaveLocked(gen uint64, paneID string) bool {
	if c.closedLocked(gen, paneID) {
		return false
	}
	st := c.states[paneID]
	c.states[paneID] = menuState{gen: max(gen, st.gen)}
	c.dropLocked(paneID)
	return gen >= st.gen
}

// closedLocked: a read newer than the one numbered gen no longer had paneID.
func (c *menuChecks) closedLocked(gen uint64, paneID string) bool {
	_, known := c.states[paneID]
	return !known && gen < c.newest
}

// keepOnly drops all that is known of the panes the snapshot read numbered
// gen does not have (has), but for one a newer read found.
func (c *menuChecks) keepOnly(gen uint64, has map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, st := range c.states {
		if !has[id] && gen >= st.gen {
			delete(c.states, id)
			c.dropLocked(id)
		}
	}
	if gen >= c.newest {
		c.newest = gen
		for id := range has {
			if _, known := c.states[id]; !known {
				// Open, in no state yet: any read may say which
				c.states[id] = menuState{}
			}
		}
	}
	// Read after its pane was dropped, by a check then under way
	for id := range c.screens {
		if _, known := c.states[id]; !known && !has[id] {
			delete(c.screens, id)
		}
	}
}

// dropLocked drops the checks of paneID and its last screen's hash. A check
// under way still answers those waiting for it, but is not used again.
func (c *menuChecks) dropLocked(paneID string) {
	c.kept.forgetPrefix(paneID + "\x00")
	delete(c.screens, paneID)
}

// check is whether the screen of paneID, asked for under key (menuKey), shows
// a menu: the check kept, or one that reads capture (false: not read), shared
// by every caller that arrives meanwhile.
func (c *menuChecks) check(key string, capture func() (string, bool)) bool {
	v, _ := c.kept.doAt(key, func() (menuCheck, time.Time, error) {
		at := time.Now()
		screen, ok := capture()
		if !ok {
			return menuCheck{failed: true}, time.Now(), nil
		}
		return menuCheck{menu: c.read(menuKeyPane(key), screen)}, at, nil
	})
	if v.failed {
		c.kept.forgetIf(key, func(v menuCheck) bool { return v.failed })
	}
	return v.menu
}

// read is whether a Claude Code's screen shows a menu, parsed only when it
// is not the pane's last one.
func (c *menuChecks) read(paneID, screen string) bool {
	sum := sha256.Sum256([]byte(screen))
	c.mu.Lock()
	last, ok := c.screens[paneID]
	c.mu.Unlock()
	if ok && last.sum == sum {
		return last.menu
	}
	p := readAgentScreen("claude", screen).prompt
	menu := p.screenOnly()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.screens[paneID] = menuScreen{sum: sum, menu: menu}
	return menu
}

// correct drops the checks of paneID that do not say menu, or are under way:
// those may have read an older screen.
func (c *menuChecks) correct(paneID string, menu bool) {
	c.kept.forgetUnless(paneID+"\x00", func(v menuCheck) bool { return v.menu == menu })
}

// forget drops the checks of paneID, whose state did not change.
func (c *menuChecks) forget(paneID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dropLocked(paneID)
}

// screenAnswered: keys were sent to the dialog of paneID, or may have been,
// so its next reader reads the screen again. The captures go first: a check
// that starts in between then never keeps a screen from before the keys.
func (a *agentAPI) screenAnswered(paneID string) {
	a.input.captures.forgetPrefix(paneID + "\x00")
	a.menus.forget(paneID)
}

// agentStateLister is implemented by backends that can tell every pane's
// agent, status, session id and target in one call, without looking at a
// process: ClaudeDir and ForkOf are not set, and a pane with no session it
// can name has an empty ID. It never answers from a cache.
type agentStateLister interface {
	ListAgentStates(ctx context.Context) (map[string]AgentSession, error)
}

// agentStates is the backend's list of its panes' agents, nil when it has
// none or could not be read.
func (a *agentAPI) agentStates() map[string]AgentSession {
	lister, ok := a.loc.(agentStateLister)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
	defer cancel()
	states, err := lister.ListAgentStates(ctx)
	if err != nil {
		return nil
	}
	return states
}

// restingClaude is a Claude Code pane whose snapshot status says its turn is
// over.
type restingClaude struct {
	paneID string
	agent  AgentInfo
}

func restingClaudes(snap Snapshot) []restingClaude {
	var out []restingClaude
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if ag := p.Agent; ag != nil && ag.Name == "claude" && (ag.Status == "idle" || ag.Status == "done") {
					out = append(out, restingClaude{p.ID, *ag})
				}
			}
		}
	}
	return out
}

// menuBlocked is snap with every Claude Code agent whose status says its
// turn is over (idle, done) but whose screen shows a select menu
// (AgentPrompt.menu: an onboarding nudge over its input box, which leaves
// its status idle) or a message it holds (heldMessage) marked blocked, so the sidebar, the activity ring, the
// push alerts and job waits see it waiting on the user. Only those agents'
// screens are read, a few at once, and a check is kept for menuCheckKeep;
// a pane not at rest in snap loses its own. gen numbers the read of snap: an
// older one changes nothing a newer one found. snap itself is never written
// (Herdr's is shared with its cache).
func (a *agentAPI) menuBlocked(gen uint64, snap Snapshot) Snapshot {
	wr, ok := a.m.(agentWriter)
	if !ok || a.loc == nil {
		return snap
	}
	resting := restingClaudes(snap)
	rests := make(map[string]bool, len(resting))
	for _, r := range resting {
		rests[r.paneID] = true
	}
	has := map[string]bool{}
	for _, p := range snapshotPanes(snap) {
		has[p.pane.ID] = true
		if !rests[p.pane.ID] {
			a.menus.leave(gen, p.pane.ID)
		}
	}
	a.menus.keepOnly(gen, has)
	if len(resting) == 0 {
		return snap
	}
	states := a.agentStates()
	menus := make([]bool, len(resting))
	sem := make(chan struct{}, overviewParallel)
	var wg sync.WaitGroup
	for i, r := range resting {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			menus[i] = a.screenMenu(wr, gen, r, states)
		}()
	}
	wg.Wait()
	if !slices.Contains(menus, true) {
		return snap
	}
	blocked := map[string]bool{}
	for i, r := range resting {
		blocked[r.paneID] = menus[i]
	}
	out := copySnapshot(snap)
	for gi := range out.Groups {
		for ti := range out.Groups[gi].Tabs {
			for pi := range out.Groups[gi].Tabs[ti].Panes {
				p := &out.Groups[gi].Tabs[ti].Panes[pi]
				if p.Agent != nil && blocked[p.ID] {
					ag := *p.Agent
					ag.Status, ag.screenMenu = "blocked", true
					p.Agent = &ag
				}
			}
		}
	}
	return out
}

// screenMenu: the Claude Code pane's session says its turn is over and its
// screen shows a select menu; a read that fails shows none. The session is
// the one the snapshot's own lookup found (tmux, Zellij), else the one in
// states (Herdr), else looked up.
func (a *agentAPI) screenMenu(wr agentWriter, gen uint64, r restingClaude, states map[string]AgentSession) bool {
	if r.agent.sessionID != "" {
		// The session is looked up whole only for a capture, which needs its
		// target; another one, or one that no longer rests, is not kept.
		return a.menuCheck(gen, menuKey(r.paneID, r.agent.Status, r.agent.sessionID, ""), func() (string, bool) {
			s, err := a.session(r.paneID)
			if err != nil || s.ID != r.agent.sessionID || !claudeAtRest(s) {
				return "", false
			}
			return a.menuCapture(wr, r.paneID, s)
		})
	}
	s, listed := states[r.paneID]
	if !listed {
		var err error
		if s, err = a.session(r.paneID); err != nil {
			s = AgentSession{}
		}
	}
	if s.ID == "" || !claudeAtRest(s) {
		a.menus.leave(gen, r.paneID)
		return false
	}
	return a.menuCheck(gen, menuKey(r.paneID, s.Status, s.ID, s.Target), func() (string, bool) {
		return a.menuCapture(wr, r.paneID, s)
	})
}

// menuCheck is menuChecks.check for a pane the snapshot read numbered gen
// found in the state key names; one that has changed since is only read.
func (a *agentAPI) menuCheck(gen uint64, key string, capture func() (string, bool)) bool {
	paneID := menuKeyPane(key)
	if !a.menus.enter(gen, key, func() { a.input.captures.forgetPrefix(paneID + "\x00") }) {
		screen, ok := capture()
		return ok && a.menus.read(paneID, screen)
	}
	return a.menus.check(key, capture)
}

// menuNow is whether the Claude Code pane, whose session s rests, shows a menu
// on its screen now, for a reader that acts on it (a job's status, an
// automatic send) and must not go by a kept check; ok is false when the
// screen was not read. A kept check that says otherwise is dropped.
func (a *agentAPI) menuNow(paneID string, s AgentSession) (menu, ok bool) {
	wr, isWriter := a.m.(agentWriter)
	if !isWriter || !claudeAtRest(s) {
		return false, false
	}
	screen, ok := a.menuCapture(wr, paneID, s)
	if !ok {
		return false, false
	}
	menu = a.menus.read(paneID, screen)
	a.menus.correct(paneID, menu)
	return menu, true
}

// menuCapture is the pane's screen through the capture cache the prompt read
// shares.
func (a *agentAPI) menuCapture(wr agentWriter, paneID string, s AgentSession) (string, bool) {
	screen, err := a.captureScreen(wr, paneID, s)
	return screen, err == nil
}
