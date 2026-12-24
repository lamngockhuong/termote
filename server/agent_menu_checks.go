package main

import (
	"context"
	"crypto/sha256"
	"slices"
	"strings"
	"sync"
	"time"
)

// Whether a Claude Code at rest shows a menu its status does not report is
// read off its screen (agentAPI.menuBlocked) before every snapshot observed:
// each open PWA's, the push watcher's, the held waits'. They share one check
// of a pane for menuCheckKeep. What is kept only sets the status a snapshot
// shows: a key sent, a dialog's card and a message all read the screen
// themselves (handlePrompt, answer, noDialog).

// menuCheckKeep is how long a pane's check is used again, counted from before
// its screen was asked for. A menu that opens or closes with no change of the
// agent's status or session shows that much later at most (plus the age of a
// shared capture, agentCacheTTL).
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
	// states is the menuKey each pane was last checked under
	states map[string]string
}

func newMenuChecks() *menuChecks {
	return &menuChecks{kept: newTTLCache[menuCheck](menuCheckKeep), screens: map[string]menuScreen{}, states: map[string]string{}}
}

// menuKey starts with the pane id, which menuKeyPane takes back.
func menuKey(paneID, status, sessionID, target string) string {
	return strings.Join([]string{paneID, status, sessionID, target}, "\x00")
}

func menuKeyPane(key string) string {
	id, _, _ := strings.Cut(key, "\x00")
	return id
}

// enter says key is the state of its pane from now on. When it was in another,
// the checks of the others are dropped, for a pane that goes back to one, and
// so are its captures (dropCaptures), which may show the state it left; no
// reader checks the new state before that is done.
func (c *menuChecks) enter(key string, dropCaptures func()) {
	paneID := menuKeyPane(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.states[paneID] == key {
		return
	}
	c.states[paneID] = key
	c.kept.forgetFunc(func(k string) bool { return k != key && menuKeyPane(k) == paneID })
	dropCaptures()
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
	menu := p != nil && p.menu
	c.mu.Lock()
	defer c.mu.Unlock()
	c.screens[paneID] = menuScreen{sum: sum, menu: menu}
	return menu
}

// forgetFunc drops what is kept of the panes drop matches. A check under way
// still answers those waiting for it, but is not used again.
func (c *menuChecks) forgetFunc(drop func(paneID string) bool) {
	c.kept.forgetFunc(func(key string) bool { return drop(menuKeyPane(key)) })
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.screens {
		if drop(id) {
			delete(c.screens, id)
		}
	}
	for id := range c.states {
		if drop(id) {
			delete(c.states, id)
		}
	}
}

// correct drops the finished checks of paneID that do not say menu.
func (c *menuChecks) correct(paneID string, menu bool) {
	c.kept.forgetValue(func(key string, v menuCheck) bool { return menuKeyPane(key) == paneID && v.menu != menu })
}

func (c *menuChecks) forget(paneID string) {
	c.forgetFunc(func(id string) bool { return id == paneID })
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
// its status idle) marked blocked, so the sidebar, the activity ring, the
// push alerts and job waits see it waiting on the user. Only those agents'
// screens are read, a few at once, and a check is kept for menuCheckKeep;
// a pane not at rest in snap loses its own. snap itself is never written
// (Herdr's is shared with its cache).
func (a *agentAPI) menuBlocked(snap Snapshot) Snapshot {
	wr, ok := a.m.(agentWriter)
	if !ok || a.loc == nil {
		return snap
	}
	resting := restingClaudes(snap)
	rests := make(map[string]bool, len(resting))
	for _, r := range resting {
		rests[r.paneID] = true
	}
	a.menus.forgetFunc(func(paneID string) bool { return !rests[paneID] })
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
			menus[i] = a.screenMenu(wr, r, states)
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
func (a *agentAPI) screenMenu(wr agentWriter, r restingClaude, states map[string]AgentSession) bool {
	if r.agent.sessionID != "" {
		// The session is looked up whole only for a capture, which needs its
		// target; another one, or one that no longer rests, is not kept.
		return a.menuCheck(menuKey(r.paneID, r.agent.Status, r.agent.sessionID, ""), func() (string, bool) {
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
		a.menus.forget(r.paneID)
		return false
	}
	return a.menuCheck(menuKey(r.paneID, s.Status, s.ID, s.Target), func() (string, bool) {
		return a.menuCapture(wr, r.paneID, s)
	})
}

// menuCheck is menuChecks.check for a pane now in the state key names.
func (a *agentAPI) menuCheck(key string, capture func() (string, bool)) bool {
	a.menus.enter(key, func() { a.input.captures.forgetPrefix(menuKeyPane(key) + "\x00") })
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
