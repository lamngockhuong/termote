package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// hcDocRetry is how long after a document read the next one may run: reads
// asked for meanwhile are folded into it.
var hcDocRetry = 250 * time.Millisecond

// hcDocRetryMax bounds the wait before a failed document read is tried
// again (it doubles from hcDocRetry).
const hcDocRetryMax = 10 * time.Second

// hcTopCacheMax bounds the folders whose git checkout is kept.
const hcTopCacheMax = 256

// hcMux is the herdr-core backend (--mux hc): Termote is one more client of
// the core herdr-app talks to. It shows the spaces, tabs and panes of the
// layout source the user chose (termote-layout's source, shared by every
// client of the core): Termote's own layout (mux_hc_layout.go, the default),
// or herdr-app's, from its document and the terminals' labels.
type hcMux struct {
	// ctx is the backend's life: background work (herdr.seen) ends with it.
	ctx    context.Context
	client *hcClient
	state  *hcState
	home   string
	roots  *rootResolver
	// docRetry is hcDocRetry, read once.
	docRetry time.Duration
	// retryWait is hcRetryWait, read once.
	retryWait time.Duration
	// layoutSettle is hcLayoutSettle, read once.
	layoutSettle time.Duration
	// nameWait is hcNameWait, read once.
	nameWait time.Duration

	// live is the connection whose events the state follows, nil while
	// none does; synced is closed when it changes.
	mu     sync.Mutex
	live   *hcConn
	synced chan struct{}

	// Each document's read in progress, whether another was asked for, and
	// how many failed in a row.
	docMu    sync.Mutex
	docReads map[hcDocName]*hcDocRead
	// seed is the run making termote-layout from herdr-app's
	// (mux_hc_layout_seed.go), under docMu too.
	seed hcDocRead

	chgMu sync.Mutex
	chg   chan struct{} // closed at each change of the state (bump)

	inputsMu sync.Mutex
	inputs   map[string]*hcInput // each pane's input writer

	// The stream that drives each terminal's size: the client that asked
	// last (hcStream's follow), and the size the terminal had before the
	// first of them took it, which the last one gives back.
	driveMu     sync.Mutex
	drivers     map[string]*hcStream
	driveBefore map[string]Size
	// inputIdle is hcInputIdle, read once.
	inputIdle time.Duration

	topMu   sync.Mutex
	tops    map[string]string // folder → its git checkout ("" outside one)
	topBusy map[string]bool

	// nester nests linked worktrees as the snapshot route does, for a move
	// (set once by the server; nil moves through the plain order).
	nester *gitNester
}

// newHcMux makes the backend for hc at bin, with env for hc connect, and
// follows the core until ctx ends.
func newHcMux(ctx context.Context, bin string, env []string) *hcMux {
	home, _ := os.UserHomeDir()
	m := &hcMux{
		ctx:          ctx,
		client:       newHcClient(bin, env),
		state:        newHcState(),
		home:         home,
		roots:        newRootResolver(newGitRunner()),
		docRetry:     hcDocRetry,
		retryWait:    hcRetryWait,
		layoutSettle: hcLayoutSettle,
		nameWait:     hcNameWait,
		synced:       make(chan struct{}),
		tops:         map[string]string{},
		topBusy:      map[string]bool{},
		inputs:       map[string]*hcInput{},
		drivers:      map[string]*hcStream{},
		driveBefore:  map[string]Size{},
		inputIdle:    hcInputIdle,
		chg:          make(chan struct{}),
		docReads:     map[hcDocName]*hcDocRead{hcAppDoc: {}, hcOwnDoc: {}},
	}
	go m.follow(ctx)
	return m
}

func (m *hcMux) Name() string { return "hc" }

// selfEndpoint is the cleaned endpoint of the live connection's
// post-connect probe, "" when there is none or it is not absolute. The CLI
// compares HC_TERMINAL_SOCKET with it (selfPaneIn).
func (m *hcMux) selfEndpoint() string {
	ep := m.client.liveEndpoint()
	if ep == "" || !filepath.IsAbs(ep) {
		return ""
	}
	return filepath.Clean(ep)
}

// setLive records which connection the state follows.
func (m *hcMux) setLive(c *hcConn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.live == c {
		return
	}
	m.live = c
	if c == nil {
		m.state.forgetConn()
	}
	close(m.synced)
	m.synced = make(chan struct{})
	defer m.bump()
}

// liveConn is the connection the state follows now, and a channel closed
// when that changes.
func (m *hcMux) liveConn() (*hcConn, <-chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.live, m.synced
}

// follow keeps the state in step with the core: on each connection it
// subscribes, takes the snapshot and the document, then applies events. A
// stalled or closed subscription is taken again on the same connection.
func (m *hcMux) follow(ctx context.Context) {
	for ctx.Err() == nil {
		conn, changed := m.client.current()
		if conn == nil {
			m.setLive(nil)
			select {
			case <-changed:
			case <-ctx.Done():
			}
			continue
		}
		err := m.followConn(ctx, conn)
		m.setLive(nil)
		if ctx.Err() != nil {
			break
		}
		if conn.alive() {
			log.Printf("hc events: %v; subscribing again", err)
			select {
			case <-time.After(time.Second):
			case <-ctx.Done():
			}
		}
	}
	m.client.close()
}

func (m *hcMux) followConn(ctx context.Context, conn *hcConn) error {
	sub, err := conn.subscribeEvents(ctx)
	if err != nil {
		return err
	}
	m.state.reset(sub.Seq, sub.Terminals)
	m.resetOpencode()
	// Subscribe first, then read: a change in between arrives as an event.
	m.readDoc(ctx, conn, hcAppDoc, true)
	m.readDoc(ctx, conn, hcOwnDoc, true)
	m.setLive(conn)
	return sub.run(ctx, func(l hcEventLine) {
		switch l.Method {
		case "event":
			var ev hcEvent
			if json.Unmarshal(l.Params, &ev) != nil {
				return
			}
			if name, v, ok := m.state.apply(ev); ok && v > m.state.docVersion(name) {
				m.readDoc(ctx, conn, name, false)
			}
			m.opencodeEvent(ev)
			// A turn ends with a status event, then this one: decide here.
			if ev.Type == "turn" {
				if turn, ok := m.state.turnSeen(ev.Terminal); ok {
					m.writeSeen(ev.Terminal, turn)
				}
			}
			m.bump()
		case "missed":
			var ms hcMissed
			if json.Unmarshal(l.Params, &ms) == nil {
				m.state.reset(ms.Seq, ms.Terminals)
				m.resetOpencode()
				m.readDoc(ctx, conn, hcAppDoc, false)
				m.readDoc(ctx, conn, hcOwnDoc, false)
				m.bump()
			}
		}
	})
}

// hcDocRead is one document's background reads.
type hcDocRead struct {
	running, again bool
	fails          int
}

// readDoc reads document name: wait reads it now (the first read on a
// connection); otherwise one read runs at a time in the background and those
// asked for meanwhile become one more read after it. A read that fails is
// tried again while the connection lives, waiting longer each time.
func (m *hcMux) readDoc(ctx context.Context, conn *hcConn, name hcDocName, wait bool) {
	if wait {
		if m.fetchDoc(ctx, conn, name, true) == nil {
			return
		}
	}
	m.docMu.Lock()
	r := m.docReads[name]
	if r.running {
		r.again = true
		m.docMu.Unlock()
		return
	}
	r.running = true
	m.docMu.Unlock()
	go func() {
		for {
			err := m.fetchDoc(ctx, conn, name, false)
			pause := m.docRetry
			m.docMu.Lock()
			if err != nil && conn.alive() {
				r.fails++
				pause = min(m.docRetry<<min(r.fails, 8), hcDocRetryMax)
				r.again = true
			} else {
				r.fails = 0
			}
			m.docMu.Unlock()
			select {
			case <-time.After(pause):
			case <-ctx.Done():
			}
			m.docMu.Lock()
			if !r.again || ctx.Err() != nil || !conn.alive() {
				r.running, r.again = false, false
				m.docMu.Unlock()
				return
			}
			r.again = false
			m.docMu.Unlock()
		}
	}()
}

// fetchDoc reads and parses document name outside the state's lock.
// herdr-app's: unwritten or deleted is absent, one that does not parse
// foreign (labels place the terminals, logged once per version), a failed
// read unknown. termote-layout's: one Termote cannot read is kept as bad
// (logged once per version); a failed read keeps what was read before.
func (m *hcMux) fetchDoc(ctx context.Context, conn *hcConn, name hcDocName, fresh bool) error {
	var res struct {
		Value   json.RawMessage `json:"value"`
		Version uint64          `json:"version"`
	}
	cctx, cancel := context.WithTimeout(ctx, muxTimeout)
	err := conn.call(cctx, hcDocGetParams{Name: name}, &res)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("hc doc.get %s: %v", name, err)
		}
		if name == hcAppDoc {
			m.state.forgetApp()
			m.bump()
		}
		return err
	}
	if name == hcOwnDoc {
		l, err := parseHcLayout(res.Value)
		if err != nil {
			m.state.mu.Lock()
			first := m.state.ownBadVer != res.Version
			m.state.ownBadVer = res.Version
			m.state.mu.Unlock()
			if first {
				log.Printf("hc: termote-layout version %d is not one Termote reads; following labels, not writing it", res.Version)
			}
		}
		first := m.state.setOwn(res.Version, l, err != nil, fresh)
		m.bump()
		// The first read on a connection that finds the source Termote and
		// the layout never seeded makes it from herdr-app's, once.
		if first && err == nil && hcModeOf(l) == hcModeTermote && !l.Seeded {
			m.seedOwnLayout(ctx, conn)
		}
		return nil
	}
	app, doc := m.state.appOf(res.Version, res.Value)
	m.state.setApp(res.Version, app, doc, fresh)
	m.bump()
	return nil
}

// appOf is what herdr-app's document read at version as raw is: absent
// (never written, or deleted), parsed, or foreign (logged once per version).
func (s *hcState) appOf(version uint64, raw json.RawMessage) (hcAppState, *hcDoc) {
	doc, err := parseHcDoc(raw)
	switch {
	case err != nil:
		s.mu.Lock()
		first := s.docBad != version
		s.docBad = version
		s.mu.Unlock()
		if first {
			log.Printf("hc: herdr-app document version %d not understood, placing terminals by label: %v", version, err)
		}
		return hcAppForeign, nil
	case doc == nil || version == 0:
		return hcAppAbsent, nil
	}
	return hcAppParsed, doc
}

// view waits until the state follows a connection, connecting when the core
// runs (mayStart: starting it, under the autostart policy).
func (m *hcMux) view(ctx context.Context, mayStart bool) error {
	for {
		live, synced := m.liveConn()
		if live != nil && live.alive() {
			return nil
		}
		if _, err := m.client.get(ctx, mayStart); err != nil {
			return err
		}
		select {
		case <-synced:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Snapshot never starts the core: only a full client's page does
// (startingSnapshot).
func (m *hcMux) Snapshot(ctx context.Context) (Snapshot, error) { return m.snapshot(ctx, false) }

// peekSnapshot is Snapshot: reading changes nothing.
func (m *hcMux) peekSnapshot(ctx context.Context) (Snapshot, error) { return m.snapshot(ctx, false) }

// startingSnapshot is the snapshot of a full client opening the page, the
// one read that starts the core when it does not run.
func (m *hcMux) startingSnapshot(ctx context.Context) (Snapshot, error) {
	return m.snapshot(ctx, true)
}

func (m *hcMux) snapshot(ctx context.Context, mayStart bool) (Snapshot, error) {
	if err := m.view(ctx, mayStart); err != nil {
		return Snapshot{}, err
	}
	in := m.state.input()
	in.home = m.home
	in.top = m.top
	snap := buildHcSnapshot(in)
	m.startingAgents(ctx, &snap, in.terminals)
	return snap, nil
}

// top is dir's git checkout when known; an unknown one is looked up in the
// background, for a later snapshot.
func (m *hcMux) top(dir string) string {
	m.topMu.Lock()
	defer m.topMu.Unlock()
	if t, ok := m.tops[dir]; ok {
		return t
	}
	if !m.topBusy[dir] {
		m.topBusy[dir] = true
		go m.resolveTop(dir)
	}
	return ""
}

func (m *hcMux) resolveTop(dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
	defer cancel()
	top := ""
	if r, err := m.roots.resolve(ctx, dir); err == nil && r.IsRepo {
		top = r.Root
	}
	m.topMu.Lock()
	defer m.topMu.Unlock()
	delete(m.topBusy, dir)
	if len(m.tops) >= hcTopCacheMax {
		clear(m.tops)
	}
	m.tops[dir] = top
}

// Health asks the core, never starting it.
func (m *hcMux) Health(ctx context.Context) error {
	conn, err := m.client.get(ctx, false)
	if err != nil {
		return err
	}
	return conn.call(ctx, hcStatusParams{}, nil)
}

// conn is the connection for an operation; the core must already run.
func (m *hcMux) conn(ctx context.Context) (*hcConn, error) {
	conn, err := m.client.get(ctx, false)
	if errors.Is(err, errHcNotRunning) {
		return nil, errHcUnavailable
	}
	return conn, err
}

// errHcUnavailable: the core does not answer (stopped, or restarting).
var errHcUnavailable = &codedError{"unavailable", "herdr-core is not running", 503}

// errHcRefused: herdr-core's socket or pipe is served by another OS user, so
// Termote neither uses it nor starts the core (hcCoreRunning).
var errHcRefused = &codedError{"unavailable", "herdr-core's socket is served by another user", 503}
