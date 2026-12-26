package core

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"
)

// The Termote menu lists the agents waiting for the user on the target's own
// server: blocked (it needs you) first, then done (it finished its turn), in
// the sidebar's order. Go reads the target's snapshot itself (?peek=1 through
// readTargetSnapshot, which keeping the computer awake shares; never a
// machine's over /api/machines) every waitingInterval, at once after an event
// of the target's feed, and when the feed connected again. Wails tells
// nothing before a menu opens, so the menu is kept up to date beforehand.
//
// The names follow the notifications' rules (cleanName): a pane in a
// workspace hidden on this device has no row of its own, only a count, and
// until the page told which workspaces are hidden (Prefs.HiddenKnown) the
// menu names nobody, it only counts. No question an agent asks and no text of
// its screen is shown (the snapshot holds none, and nothing else is read);
// no name or title is logged.

const (
	// waitingInterval is the wait between two reads of the snapshot.
	waitingInterval = 15 * time.Second
	// waitingDelay gathers the changes of the list before the menu is built
	// again (a Linux tray menu rebuilt while open may close).
	waitingDelay = 500 * time.Millisecond
	// WaitingMax is the most agents the menu lists by name.
	WaitingMax = 10
)

// WaitingAgent is one waiting agent the menu names.
type WaitingAgent struct {
	// Name is the pane's name, else its agent's, cleaned; "" when neither
	// has one (the label says "Agent").
	Name string
	// Group and Tab are the workspace's and the tab's names, cleaned; a tab
	// nobody named goes by its conversation's title (shownTabName).
	Group, Tab string
	// Blocked: the agent needs the user; else it finished its turn.
	Blocked bool
	// Link opens the pane (paneLink, never on a machine; ValidLink).
	Link string
}

// WaitingList is what the menu shows.
type WaitingList struct {
	// Total counts every waiting agent, hidden workspaces' too.
	Total int
	// Named: the page told which workspaces are hidden, so Agents, More and
	// Hidden are filled; else only Total is.
	Named bool
	// Agents are the first WaitingMax agents outside hidden workspaces.
	Agents []WaitingAgent
	// More counts the others outside hidden workspaces, Hidden those inside.
	More, Hidden int
}

func (l WaitingList) equal(o WaitingList) bool {
	if l.Total != o.Total || l.Named != o.Named || l.More != o.More || l.Hidden != o.Hidden || len(l.Agents) != len(o.Agents) {
		return false
	}
	for i := range l.Agents {
		if l.Agents[i] != o.Agents[i] {
			return false
		}
	}
	return true
}

// buildWaiting is the list of snap's waiting agents, named as prefs allow.
// The server reports an agent's status per pane, so each pane counts once.
func buildWaiting(snap snapshot, prefs *Prefs) WaitingList {
	named := prefs.HiddenKnown()
	var blocked, done []WaitingAgent
	list := WaitingList{Named: named}
	for _, g := range snap.Groups {
		hidden := named && groupHidden(prefs, snap, "", g.ID)
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.Agent == nil || p.Agent.Status != "blocked" && p.Agent.Status != "done" {
					continue
				}
				list.Total++
				if !named {
					continue
				}
				if hidden {
					list.Hidden++
					continue
				}
				name := cleanName(p.Name)
				if name == "" {
					name = cleanName(p.Agent.Name)
				}
				a := WaitingAgent{Name: name, Group: cleanName(g.Name), Tab: shownTabName(t, named && !hidden), Blocked: p.Agent.Status == "blocked",
					Link: paneLink("", feedEvent{GroupID: g.ID, TabID: t.ID, PaneID: p.ID})}
				if a.Blocked {
					blocked = append(blocked, a)
				} else {
					done = append(done, a)
				}
			}
		}
	}
	all := append(blocked, done...)
	if len(all) > WaitingMax {
		list.More = len(all) - WaitingMax
		all = all[:WaitingMax]
	}
	list.Agents = all
	return list
}

// WaitingLabel is a's row in lang, as a notification names its pane:
// "<agent> · <workspace> / <tab> — <status>".
func WaitingLabel(lang string, a WaitingAgent) string {
	name := a.Name
	if name == "" {
		text := texts[lang]
		if text == nil {
			text = texts["en"]
		}
		name = text["agent"]
	}
	var place []string
	for _, s := range []string{a.Group, a.Tab} {
		if s != "" {
			place = append(place, s)
		}
	}
	if len(place) > 0 {
		name += " · " + strings.Join(place, " / ")
	}
	status := NativeText(lang, "menu.waitingDone")
	if a.Blocked {
		status = NativeText(lang, "menu.waitingBlocked")
	}
	return name + " — " + status
}

// MenuLabel is s as a native menu item of goos shows it as written: a menu
// on Windows reads & as the mark of an access key, a Linux menu (GTK's, and
// the tray icon's over D-Bus) reads _ so; Wails passes labels through as
// they are.
func MenuLabel(goos, s string) string {
	switch goos {
	case "windows":
		return strings.ReplaceAll(s, "&", "&&")
	case "linux":
		return strings.ReplaceAll(s, "_", "__")
	}
	return s
}

// WaitingWatcher keeps the list of the target's waiting agents.
type WaitingWatcher struct {
	prefs   *Prefs
	backend func() *Backend
	// read reads the backend's snapshot, through a read that started at or
	// after after.
	read func(ctx context.Context, b *Backend, after time.Time) (snapshot, bool)
	// OnChange runs, off the lock, once the list changed and waitingDelay
	// passed without another change.
	OnChange func(WaitingList)

	interval, delay time.Duration
	wake            chan struct{}

	mu sync.Mutex
	// gen counts the Resets: a read that started before one is dropped.
	gen uint64
	// poked is when Poke last ran (zero once a check took it).
	poked time.Time
	// snap is the last snapshot read of the current target, nil before one.
	snap *snapshot
	// list is the list now, shown the one OnChange was given last.
	list, shown WaitingList
	timer       *time.Timer
	// failures counts the reads that failed in a row.
	failures int
	stopped  bool
}

// NewWaitingWatcher returns the watcher of the backend backend returns,
// naming agents as prefs allows.
func NewWaitingWatcher(prefs *Prefs, backend func() *Backend) *WaitingWatcher {
	return &WaitingWatcher{prefs: prefs, backend: backend, read: readTargetSnapshot,
		interval: waitingInterval, delay: waitingDelay, wake: make(chan struct{}, 1)}
}

// List is the list now.
func (w *WaitingWatcher) List() WaitingList {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.list
}

// Poke makes the watcher read again now, through a read that starts after
// this call: an event of the target came, the feed connected again.
func (w *WaitingWatcher) Poke() {
	w.mu.Lock()
	w.poked = time.Now()
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// OnFeedEvent pokes the watcher for an event of the target's feed that may
// change who waits.
func (w *WaitingWatcher) OnFeedEvent(kind string) {
	if kind == "done" || kind == "blocked" {
		w.Poke()
	}
}

// Rebuild builds the list again from the last snapshot: the hidden
// workspaces, or whether they are known, changed.
func (w *WaitingWatcher) Rebuild() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.snap != nil {
		w.set(buildWaiting(*w.snap, w.prefs))
	}
}

// Reset empties the list at once (the target changed, or cannot be
// reached: the last read no longer tells), then reads again.
func (w *WaitingWatcher) Reset() {
	w.mu.Lock()
	w.gen++
	w.snap = nil
	w.set(WaitingList{})
	w.mu.Unlock()
	w.Poke()
}

// Stop ends the changes for good: the app quits.
func (w *WaitingWatcher) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopped = true
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
}

// set makes l the list, under w.mu; OnChange runs waitingDelay later when it
// differs from the one shown.
func (w *WaitingWatcher) set(l WaitingList) {
	w.list = l
	if w.stopped || w.timer != nil || l.equal(w.shown) {
		return
	}
	w.timer = time.AfterFunc(w.delay, w.emit)
}

// emit gives OnChange the list now, when it differs from the one shown.
func (w *WaitingWatcher) emit() {
	w.mu.Lock()
	w.timer = nil
	l := w.list
	if w.stopped || l.equal(w.shown) {
		w.mu.Unlock()
		return
	}
	w.shown = l
	cb := w.OnChange
	w.mu.Unlock()
	if cb != nil {
		cb(l)
	}
}

// Run reads every interval, and when poked, until ctx ends.
func (w *WaitingWatcher) Run(ctx context.Context) {
	defer w.Stop()
	for {
		w.check(ctx)
		timer := time.NewTimer(w.interval)
		select {
		case <-ctx.Done():
		case <-w.wake:
		case <-timer.C:
		}
		timer.Stop()
		if ctx.Err() != nil {
			return
		}
	}
}

// check reads the target's snapshot and builds the list from it. A read
// that fails keeps the list until the next one; only the count of failures
// is logged.
func (w *WaitingWatcher) check(ctx context.Context) {
	b := w.backend()
	w.mu.Lock()
	gen, after := w.gen, w.poked
	w.poked = time.Time{}
	w.mu.Unlock()
	if b == nil {
		return
	}
	rctx, cancel := context.WithTimeout(ctx, snapshotTimeout)
	snap, ok := w.read(rctx, b, after)
	cancel()
	w.mu.Lock()
	defer w.mu.Unlock()
	if gen != w.gen {
		return
	}
	if !ok {
		w.failures++
		if w.failures == 1 {
			log.Printf("waiting agents: cannot read the target's snapshot")
		}
		return
	}
	if w.failures > 0 {
		log.Printf("waiting agents: read the target's snapshot again after %d failed reads", w.failures)
		w.failures = 0
	}
	w.snap = &snap
	w.set(buildWaiting(snap, w.prefs))
}
