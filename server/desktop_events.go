package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// The desktop app's Go side reads GET /api/mux/desktop/events over the
// desktop socket and raises a native notification for each event, with its
// window hidden and no Web Push subscription. The push watcher feeds it the
// same events it would push (pushEvent: ids only, never names or screen
// text), and the LAN monitor one when this machine's addresses change; while a reader is connected the watcher reads the panes even without
// a subscription.
//
// The answer is one JSON object per line. The first, kind "hello", carries
// the sequence number of the last event published; every later one carries
// its own, one more than the one before it. A reader whose buffer filled up
// loses its oldest events: a gap in the numbers, or a new connection, tells
// the app to read the snapshot again.

const (
	desktopEventsRoute = "/api/mux/desktop/events"
	// desktopFeedBuffer events wait for one reader; past it the oldest go.
	desktopFeedBuffer = 64
	// desktopFeedMaxReaders readers at a time; the app needs one.
	desktopFeedMaxReaders = 8
)

// desktopFeedWriteTimeout bounds writing one line: a reader that stopped
// reading would otherwise hold the handler in a write, out of reach of the
// shutdown, until the server's whole shutdown budget is spent.
var desktopFeedWriteTimeout = 10 * time.Second

var errDesktopFeedBusy = &codedError{code: "desktop_feed_busy", msg: "too many desktop event readers", status: http.StatusTooManyRequests}

// desktopEvent is one line of the feed.
type desktopEvent struct {
	Seq       uint64 `json:"seq"`
	Kind      string `json:"kind"`
	GroupID   string `json:"groupId,omitempty"`
	TabID     string `json:"tabId,omitempty"`
	PaneID    string `json:"paneId,omitempty"`
	MachineID string `json:"machineId,omitempty"`
	JobID     string `json:"jobId,omitempty"`
	// WorkedMs: for kind "done", how long the agent worked, so the app
	// applies its own rule for short turns (doneAllowed); absent when
	// unknown.
	WorkedMs *int64 `json:"workedMs,omitempty"`
}

// desktopFeed hands the push watcher's events to the connected readers,
// each through a bounded buffer of its own, apart from the Web Push queue.
type desktopFeed struct {
	mu      sync.Mutex
	seq     uint64
	readers map[chan desktopEvent]struct{}
	// done is closed when the server starts shutting down: every reader's
	// handler returns, so none holds srv.Shutdown.
	done   chan struct{}
	closed bool
}

func newDesktopFeed() *desktopFeed {
	return &desktopFeed{readers: map[chan desktopEvent]struct{}{}, done: make(chan struct{})}
}

// active reports whether a reader is connected. A nil feed has none.
func (f *desktopFeed) active() bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.readers) > 0
}

// publish numbers e and gives it to every reader without blocking: a full
// buffer loses its oldest event. A nil feed drops it.
func (f *desktopFeed) publish(e pushEvent) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	ev := desktopEvent{Seq: f.seq, Kind: e.Kind, GroupID: e.GroupID, TabID: e.TabID, PaneID: e.PaneID,
		MachineID: e.MachineID, JobID: e.JobID, WorkedMs: e.Worked}
	for ch := range f.readers {
		// Only publish sends, under f.mu: once the oldest is taken there
		// is room.
		select {
		case ch <- ev:
			continue
		default:
		}
		select {
		case <-ch:
		default:
		}
		ch <- ev
	}
}

// desktopAddressesKind is the feed's event for new addresses of this machine:
// the app reads those its menu and page offer again. It names none.
const desktopAddressesKind = "addresses"

// publishAddresses tells the readers that this machine's addresses changed;
// never pushed.
func (f *desktopFeed) publishAddresses() { f.publish(pushEvent{Kind: desktopAddressesKind}) }

// subscribe adds a reader and returns its buffer and the last sequence
// number, or why it cannot: the feed closed, or too many readers.
func (f *desktopFeed) subscribe() (ch chan desktopEvent, last uint64, err *codedError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, 0, errShuttingDown
	}
	if len(f.readers) >= desktopFeedMaxReaders {
		return nil, 0, errDesktopFeedBusy
	}
	ch = make(chan desktopEvent, desktopFeedBuffer)
	f.readers[ch] = struct{}{}
	return ch, f.seq, nil
}

func (f *desktopFeed) unsubscribe(ch chan desktopEvent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.readers, ch)
}

// close ends every reader's handler and refuses new ones. The server
// registers it with RegisterOnShutdown.
func (f *desktopFeed) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.closed = true
		close(f.done)
	}
}

var errShuttingDown = &codedError{code: "shutting_down", msg: "the server is shutting down", status: http.StatusServiceUnavailable}

// serveHTTP answers GET /api/mux/desktop/events: on the desktop socket only
// (404 anywhere else, the bridge and the CLI's socket included), for a full
// role.
func (f *desktopFeed) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if !isDesktopSocket(r.Context()) {
		apiNotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	ch, last, err := f.subscribe()
	if err != nil {
		jsonErrorCode(w, err.code, err.msg, err.status)
		return
	}
	defer f.unsubscribe(ch)
	rc := http.NewResponseController(w)
	// The feed stays open: readDeadline's limit would cut it (and cancel
	// its context) after requestReadTimeout.
	_ = rc.SetReadDeadline(time.Time{})
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	send := func(e desktopEvent) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(desktopFeedWriteTimeout))
		return enc.Encode(e) == nil && rc.Flush() == nil
	}
	if !send(desktopEvent{Seq: last, Kind: "hello"}) {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-f.done:
			return
		case e := <-ch:
			if !send(e) {
				return
			}
		}
	}
}
