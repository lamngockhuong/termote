package main

import (
	"context"
	"errors"
	"log"
	"maps"
	"slices"
	"time"
)

// Pane layout on Zellij. None of these actions can be run twice safely (a
// toggle undone, a resize or a move doubled, a second shell), so each runs
// once and the listing says what it did; none goes through zellijRepeat.
// Only a run Zellij refused as if the session were not running is run
// again, and only while the listing shows it did not act
// (zellijLayoutAction).

// zellijPaneLayoutMin is the first Zellij checked to take --pane-id on
// toggle-fullscreen, move-pane, move-pane-backwards and resize, and to list
// is_fullscreen.
var zellijPaneLayoutMin = [3]int{0, 45, 1}

// zellijResizeStep is about how many cells one Zellij resize moves an edge
// (5% of a 100 column tab). zellijResizeRounds caps the rounds of one call.
const (
	zellijResizeStep   = 5
	zellijResizeRounds = 5
)

// zellijZoomSettle bounds the wait for the listing to report a toggled
// fullscreen: list-panes can still show the old state just after
// toggle-fullscreen, and a zoom that did happen must not answer busy (nor
// be toggled back by the next one, read from the old state).
const (
	zellijZoomSettle = time.Second
	zellijZoomPoll   = 100 * time.Millisecond
)

// zellijRetrySettle bounds the wait for the listing to show a refused action
// done before it runs again: longer than zellijZoomSettle, since running it
// again when Zellij applied it late does it twice (a var for the tests).
var zellijRetrySettle = 2500 * time.Millisecond

// zellijLayoutAttempts bounds the runs of one layout action that Zellij
// keeps refusing as if the session were not running.
const zellijLayoutAttempts = 3

// zellijCanPaneLayout reports whether this Zellij has the layout actions.
func zellijCanPaneLayout(ctx context.Context) bool {
	v, err := zellijCheckVersion(ctx)
	return err == nil && versionAtLeast(v, zellijPaneLayoutMin)
}

// layoutPane checks that this Zellij has the layout actions and returns the
// session of paneID and the pane as listed now.
func (m *zellijMux) layoutPane(ctx context.Context, paneID string) (string, zellijPaneInfo, error) {
	if !zellijCanPaneLayout(ctx) {
		return "", zellijPaneInfo{}, errPaneLayoutUnsupported
	}
	session, n, ok := parseZellijPaneID(paneID)
	if !ok {
		return "", zellijPaneInfo{}, inputError("invalid pane id")
	}
	p, err := zellijFindPane(ctx, session, n)
	return session, p, err
}

// lockedLayoutPane is layoutPane under the session's slot, held until the
// returned unlock: the pane is read and changed with no client positioning
// in between. A positioning's focus-pane-id onto another pane of a zoomed
// tab ends the zoom, and one that finds a client the zoom moved puts it
// back the same way; move-pane in a zoomed tab moves nothing. The listing
// the pane was found in comes with it.
func (m *zellijMux) lockedLayoutPane(ctx context.Context, paneID string) (string, zellijPaneInfo, []zellijPaneInfo, func(), error) {
	if !zellijCanPaneLayout(ctx) {
		return "", zellijPaneInfo{}, nil, nil, errPaneLayoutUnsupported
	}
	session, n, ok := parseZellijPaneID(paneID)
	if !ok {
		return "", zellijPaneInfo{}, nil, nil, inputError("invalid pane id")
	}
	unlock, err := m.lockSession(ctx, session)
	if err != nil {
		return "", zellijPaneInfo{}, nil, nil, err
	}
	panes, p, err := zellijListPane(ctx, session, n)
	if err != nil {
		unlock()
		return "", zellijPaneInfo{}, nil, nil, err
	}
	return session, p, panes, unlock, nil
}

// zellijZoomed reports whether terminal_n fills its tab: listed
// is_fullscreen and wider than every other terminal pane of the tab. Just
// after a toggle the listing can flag another pane of the tab as well.
func zellijZoomed(panes []zellijPaneInfo, n int) bool {
	i := slices.IndexFunc(panes, func(p zellijPaneInfo) bool { return !p.IsPlugin && p.ID == n })
	if i < 0 || !panes[i].IsFullscreen {
		return false
	}
	p := panes[i]
	return !slices.ContainsFunc(panes, func(o zellijPaneInfo) bool {
		return !o.IsPlugin && o.TabID == p.TabID && o.ID != p.ID && o.ContentCols >= p.ContentCols
	})
}

// zellijFills reports whether terminal_n is the zoomed pane of its tab, for
// ZoomPane. It is listed with is_fullscreen and is either the only terminal
// pane of its tab so flagged, or no other terminal pane of the tab is at
// least as large both ways. Zellij 0.45 flags the zoomed pane only (just
// after a toggle another one too, for a moment); 0.46 flags, in a zoomed
// tab, every pane a client is focused on, a hidden one keeping its size.
func zellijFills(panes []zellijPaneInfo, n int) bool {
	i := slices.IndexFunc(panes, func(p zellijPaneInfo) bool { return !p.IsPlugin && p.ID == n })
	if i < 0 || !panes[i].IsFullscreen {
		return false
	}
	p := panes[i]
	others := func(o zellijPaneInfo) bool { return !o.IsPlugin && o.TabID == p.TabID && o.ID != p.ID }
	if !slices.ContainsFunc(panes, func(o zellijPaneInfo) bool { return others(o) && o.IsFullscreen }) {
		return true
	}
	return !slices.ContainsFunc(panes, func(o zellijPaneInfo) bool {
		return others(o) && o.ContentCols >= p.ContentCols && o.ContentRows >= p.ContentRows
	})
}

// keepZellijZoom zooms terminal_n again when a client attached while it was
// zoomed landed on another pane of its tab, which ends the zoom. Only a tab
// listed with no fullscreen pane left is zoomed again, so a listing that lags
// never toggles a zoom off. A failure is logged only: the client is placed,
// the zoom is lost as Zellij left it.
func keepZellijZoom(ctx context.Context, session string, n int) {
	panes, err := zellijPanes(ctx, session)
	if err != nil {
		return
	}
	i := slices.IndexFunc(panes, func(p zellijPaneInfo) bool { return !p.IsPlugin && p.ID == n })
	if i < 0 || slices.ContainsFunc(panes, func(o zellijPaneInfo) bool {
		return !o.IsPlugin && o.TabID == panes[i].TabID && o.IsFullscreen
	}) {
		return
	}
	log.Printf("zellij: an attaching client ended the zoom of terminal_%d, zooming it again", n)
	if _, err := zellijAction(ctx, session, "toggle-fullscreen", "--pane-id", zellijTerminal(n)); err != nil {
		log.Printf("zellij: zooming terminal_%d again: %v", n, err)
	}
}

// zellijLayoutAction runs one action on terminal_n; a failure while the pane
// is gone is errUnknownPane. Zellij can drop a command as it runs and answer
// that the session is not running (zellijGate) while the session runs on,
// the action done or not. done decides from the listing: the action runs
// again only when done has not held within zellijRetrySettle (a listing can
// lag the change), at most zellijLayoutAttempts runs in all. The listing
// done held for is returned (nil when the action was not refused).
func zellijLayoutAction(ctx context.Context, session string, n int, done func([]zellijPaneInfo) bool, args ...string) ([]zellijPaneInfo, error) {
	for i := 1; ; i++ {
		_, err := zellijAction(ctx, session, args...)
		if err == nil {
			return nil, nil
		}
		if i >= zellijLayoutAttempts || !errors.Is(err, errZellijNoSession) || zellijFinal(err) {
			if _, ferr := zellijFindPane(ctx, session, n); errors.Is(ferr, errUnknownPane) {
				return nil, errUnknownPane
			}
			return nil, err
		}
		panes, acted, werr := zellijLayoutDone(ctx, session, n, done)
		if werr != nil {
			return nil, werr
		}
		if acted {
			return panes, nil
		}
		log.Printf("zellij %s: refused as if the session were not running, running it again", zellijArgSummary(args))
	}
}

// zellijLayoutDone polls the listing until done holds for it, at most
// zellijRetrySettle; false when it never did. A listing refused as if the
// session were not running, as the action was, is read again within that
// time: only a session not listed for all of it, or a listing without
// terminal_n, is errUnknownPane.
func zellijLayoutDone(ctx context.Context, session string, n int, done func([]zellijPaneInfo) bool) ([]zellijPaneInfo, bool, error) {
	for deadline := time.Now().Add(zellijRetrySettle); ; {
		panes, err := zellijPanes(ctx, session)
		late := time.Now().After(deadline)
		switch {
		case errors.Is(err, errZellijNoSession):
			if late {
				return nil, false, errUnknownPane
			}
		case err != nil:
			return nil, false, err
		case !slices.ContainsFunc(panes, func(p zellijPaneInfo) bool { return !p.IsPlugin && p.ID == n }):
			return nil, false, errUnknownPane
		case done(panes):
			return panes, true, nil
		case late:
			return nil, false, nil
		}
		select {
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-time.After(zellijZoomPoll):
		}
	}
}

// zellijFullscreen is a done for zellijLayoutAction: terminal_n is listed
// and zoomed (zellijFills) as want.
func zellijFullscreen(n int, want bool) func([]zellijPaneInfo) bool {
	return func(panes []zellijPaneInfo) bool {
		i := slices.IndexFunc(panes, func(p zellijPaneInfo) bool { return !p.IsPlugin && p.ID == n })
		return i >= 0 && zellijFills(panes, n) == want
	}
}

// zellijTabLayout is where each terminal pane of tab sits, by id.
func zellijTabLayout(panes []zellijPaneInfo, tab int) map[int][4]int {
	out := map[int][4]int{}
	for _, p := range panes {
		if !p.IsPlugin && p.TabID == tab {
			out[p.ID] = [4]int{p.X, p.Y, p.Columns, p.Rows}
		}
	}
	return out
}

// zellijLayoutChanged is a done for zellijLayoutAction: a terminal pane of
// tab moved or changed size since the listing before.
func zellijLayoutChanged(before []zellijPaneInfo, tab int) func([]zellijPaneInfo) bool {
	was := zellijTabLayout(before, tab)
	return func(panes []zellijPaneInfo) bool { return !maps.Equal(zellijTabLayout(panes, tab), was) }
}

// SplitPane opens a pane beside or under paneID. new-pane has no pane
// target, so it runs as the session's hidden client, moved onto paneID
// first: the no-op key makes that client the one CLI actions act on, and
// the action follows at once (see zellij_client.go). The new pane takes that
// client's focus only; a stream's client and the user's stay where they
// were, checked against the listing, any moved one put back. The listing
// before and after names the new pane: exactly one new terminal pane in
// paneID's tab, else the new ones there are closed (never another tab's)
// and the split is 503 busy.
// It starts in paneID's directory: Zellij 0.45.1 ignores new-pane --cwd,
// so another directory is refused.
func (m *zellijMux) SplitPane(ctx context.Context, paneID string, dir SplitDir, cwd string) (string, error) {
	session, src, err := m.layoutPane(ctx, paneID)
	if err != nil {
		return "", err
	}
	if cwd != "" && cwd != src.Cwd {
		return "", errPaneLayoutUnsupported
	}
	unlock, err := m.lockSession(ctx, session)
	if err != nil {
		return "", err
	}
	defer unlock()
	before, err := zellijPanes(ctx, session)
	if err != nil {
		return "", zellijTransient(err)
	}
	c, err := m.hiddenClientOn(ctx, session, src.ID)
	if err != nil {
		return "", zellijTransient(err)
	}
	clients, err := zellijClients(ctx, session)
	if err != nil {
		return "", zellijTransient(err)
	}
	if _, err := c.term.Write([]byte(zellijNoopKey)); err != nil {
		return "", err
	}
	_, runErr := zellijAction(ctx, session, "new-pane", "--direction", string(dir))
	after, err := zellijPanes(ctx, session)
	if err != nil {
		return "", zellijTransient(err)
	}
	now, err := zellijClients(ctx, session)
	if err != nil {
		return "", zellijTransient(err)
	}
	var moved []string
	for id, pane := range clients {
		if id != c.id && now[id] != "" && now[id] != pane {
			moved = append(moved, id)
		}
	}
	if len(moved) > 0 {
		if err := restoreZellijClients(ctx, session, moved, clients); err != nil {
			return "", err
		}
	}
	// Only paneID's tab counts: a pane opened meanwhile in another tab is
	// someone else's and never closed here
	var added []zellijPaneInfo
	for _, p := range after {
		if !p.IsPlugin && p.TabID == src.TabID && !slices.ContainsFunc(before, func(b zellijPaneInfo) bool { return !b.IsPlugin && b.ID == p.ID }) {
			added = append(added, p)
		}
	}
	if len(added) != 1 {
		// Closed even past the action's deadline, yet never waiting forever
		// on a Zellij that hangs while the session's slot is held
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), muxTimeout)
		defer cancel()
		for _, p := range added {
			zellijAction(cctx, session, "close-pane", "--pane-id", zellijTerminal(p.ID))
		}
		if len(added) == 0 && runErr != nil {
			if _, ferr := zellijFindPane(ctx, session, src.ID); errors.Is(ferr, errUnknownPane) {
				return "", errUnknownPane
			}
			return "", runErr
		}
		return "", errZellijBusy
	}
	c.setPane(added[0].ID)
	return zellijPaneID(session, added[0].ID), nil
}

// ZoomPane fills the tab with paneID through toggle-fullscreen, from whether
// the listing shows it zoomed (zellijFills): only when that changes, another
// zoomed pane of the tab first put back. Zellij moves every client of the tab onto the
// pane it makes fullscreen. The tab's only pane has nothing to fill: Zellij
// leaves it as it is, and so does the zoom, as tmux and Herdr do. It runs
// under the session's slot (see lockedLayoutPane).
func (m *zellijMux) ZoomPane(ctx context.Context, paneID string, mode ZoomMode) error {
	session, p, listed, unlock, err := m.lockedLayoutPane(ctx, paneID)
	if err != nil {
		return err
	}
	defer unlock()
	zoomed := zellijFills(listed, p.ID)
	want := mode == ZoomOn || mode == ZoomToggle && !zoomed
	if want == zoomed {
		return nil
	}
	if want {
		panes, err := zellijPanes(ctx, session)
		if err != nil {
			return zellijTransient(err)
		}
		if !slices.ContainsFunc(panes, func(o zellijPaneInfo) bool { return !o.IsPlugin && o.TabID == p.TabID && o.ID != p.ID }) {
			return nil
		}
		for _, o := range panes {
			if !o.IsPlugin && o.TabID == p.TabID && o.ID != p.ID && zellijFills(panes, o.ID) {
				if _, err := zellijLayoutAction(ctx, session, o.ID, zellijFullscreen(o.ID, false), "toggle-fullscreen", "--pane-id", zellijTerminal(o.ID)); err != nil {
					return err
				}
			}
		}
	}
	if _, err := zellijLayoutAction(ctx, session, p.ID, zellijFullscreen(p.ID, want), "toggle-fullscreen", "--pane-id", zellijTerminal(p.ID)); err != nil {
		return err
	}
	for deadline := time.Now().Add(zellijZoomSettle); ; {
		now, _, err := zellijListPane(ctx, session, p.ID)
		if err != nil {
			return err
		}
		if zellijFills(now, p.ID) == want {
			return nil
		}
		if time.Now().After(deadline) {
			return errZellijBusy
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(zellijZoomPoll):
		}
	}
}

// SwapPane moves paneID one place on screen: next is move-pane, prev
// move-pane-backwards. Zellij turns the tab's panes around and keeps their
// ids, and the pane strip lists panes by id, so the strip keeps its order;
// the move wraps around, so there is never no neighbour. It runs under the
// session's slot (see lockedLayoutPane).
func (m *zellijMux) SwapPane(ctx context.Context, paneID string, dir SwapDir) error {
	session, p, before, unlock, err := m.lockedLayoutPane(ctx, paneID)
	if err != nil {
		return err
	}
	defer unlock()
	action := "move-pane"
	if dir == SwapPrev {
		action = "move-pane-backwards"
	}
	_, err = zellijLayoutAction(ctx, session, p.ID, zellijLayoutChanged(before, p.TabID), action, "--pane-id", zellijTerminal(p.ID))
	return err
}

// ResizePane grows paneID toward dir with resize increase. Zellij moves an
// edge by its own step, about zellijResizeStep cells, so amount cells are
// that many steps, rounded up, at most zellijResizeRounds, all under the
// session's slot (see lockedLayoutPane). An edge that cannot move is no
// error. Only the listing the pane was found in is read, and the one a
// refused round was checked in: a round refused after rounds that moved an
// edge is taken as done, one step short at most, never one too many.
func (m *zellijMux) ResizePane(ctx context.Context, paneID string, dir ResizeDir, amount int) error {
	session, p, before, unlock, err := m.lockedLayoutPane(ctx, paneID)
	if err != nil {
		return err
	}
	defer unlock()
	rounds := min((amount+zellijResizeStep-1)/zellijResizeStep, zellijResizeRounds)
	for range rounds {
		listed, err := zellijLayoutAction(ctx, session, p.ID, zellijLayoutChanged(before, p.TabID), "resize", "increase", string(dir), "--pane-id", zellijTerminal(p.ID))
		if err != nil {
			return err
		}
		if listed != nil {
			before = listed
		}
	}
	return nil
}
