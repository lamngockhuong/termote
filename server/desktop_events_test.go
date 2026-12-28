package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// recvEvent waits for the next event of reader ch.
func recvEvent(t *testing.T, ch chan desktopEvent) desktopEvent {
	t.Helper()
	select {
	case e := <-ch:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
	return desktopEvent{}
}

// With no Web Push subscription and no push store at all, a connected
// reader is a sink: the watcher reads the panes and the reader gets an
// agent's blocked transition. Nothing goes to the Web Push queue.
func TestDesktopFeedBlockedWithoutPush(t *testing.T) {
	status := "working"
	w := newPushWatcher(func(context.Context) (Snapshot, error) {
		return statusSnap(map[string]string{"p1": status}), nil
	}, nil, nil)
	w.feed = newDesktopFeed()
	ch, last, err := w.feed.subscribe()
	if err != nil || last != 0 {
		t.Fatalf("subscribe: %d %v", last, err)
	}
	w.tick(context.Background())
	status = "blocked"
	w.tick(context.Background())
	e := recvEvent(t, ch)
	if e.Kind != "blocked" || e.PaneID != "p1" || e.Seq != 1 {
		t.Errorf("event %+v", e)
	}
	if len(w.queue) != 0 {
		t.Errorf("%d events queued for Web Push without a store", len(w.queue))
	}
	// A finished turn carries how long the agent worked when known.
	status = "working"
	w.tick(context.Background())
	status = "done"
	w.tick(context.Background())
	if e := recvEvent(t, ch); e.Kind != "done" || e.Seq != 2 {
		t.Errorf("done event %+v", e)
	}
}

// Without a reader and a subscription, the watcher reads nothing and
// forgets the statuses, as it did with Web Push alone; the job and
// machine events are dropped too.
func TestDesktopFeedNoReaderNoPeek(t *testing.T) {
	peeks := 0
	w := newPushWatcher(func(context.Context) (Snapshot, error) {
		peeks++
		return statusSnap(map[string]string{"p1": "blocked"}), nil
	}, nil, nil)
	w.feed = newDesktopFeed()
	w.prev["p1"] = paneStatus{status: "working"}
	w.tick(context.Background())
	if peeks != 0 || len(w.prev) != 0 {
		t.Errorf("peeks %d, prev %v", peeks, w.prev)
	}
	w.notifyJobReview("j1")
	if w.feed.seq != 0 {
		t.Error("a job event was published with no reader")
	}
	ch, _, _ := w.feed.subscribe()
	w.notifyJobReview("j1")
	w.notifyJobCIFailed("j1")
	w.notifyJobMerged("j1")
	w.notifySettings()
	w.observeMachine("m1", statusSnap(map[string]string{"p": "working"}))
	w.observeMachine("m1", statusSnap(map[string]string{"p": "blocked"}))
	for _, want := range []string{"job_review", "job_ci_failed", "job_merged", "settings", "blocked"} {
		if e := recvEvent(t, ch); e.Kind != want || (want == "blocked" && e.MachineID != "m1") || (want == "job_review" && e.JobID != "j1") {
			t.Errorf("event %+v, want %s", e, want)
		}
	}
}

// startPushWatcher runs with a feed and no push store, and sends nothing to
// a push service.
func TestStartPushWatcherFeedOnly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := startPushWatcher(ctx, &fakeMux{}, nil, newDesktopFeed(), nil, nil, nil)
	if w == nil || w.send != nil {
		t.Fatalf("watcher %v", w)
	}
	// The queue is Web Push's: with no store nothing waits there.
	for range pushQueueLen + 1 {
		w.notifySettings()
	}
	if len(w.queue) != 0 {
		t.Errorf("%d events queued", len(w.queue))
	}
}

// A reader whose buffer is full loses its oldest events: the numbers it
// reads then show the gap.
func TestDesktopFeedGap(t *testing.T) {
	f := newDesktopFeed()
	ch, _, _ := f.subscribe()
	slow, _, _ := f.subscribe()
	for range desktopFeedBuffer + 6 {
		f.publish(pushEvent{Kind: "blocked", PaneID: "p"})
	}
	if e := recvEvent(t, ch); e.Seq != 7 {
		t.Errorf("first kept event %d, want 7", e.Seq)
	}
	if len(slow) != desktopFeedBuffer {
		t.Errorf("buffer holds %d", len(slow))
	}
	f.unsubscribe(slow)
	f.unsubscribe(ch)
	if f.active() {
		t.Error("active with no reader")
	}
	_, last, _ := f.subscribe()
	if last != desktopFeedBuffer+6 {
		t.Errorf("a new reader starts after %d", last)
	}
	var none *desktopFeed
	none.publish(pushEvent{Kind: "blocked"})
	if none.active() {
		t.Error("a nil feed is active")
	}
}

// At most desktopFeedMaxReaders read at once; none once the feed closed.
func TestDesktopFeedLimits(t *testing.T) {
	f := newDesktopFeed()
	for range desktopFeedMaxReaders {
		if _, _, err := f.subscribe(); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := f.subscribe(); err != errDesktopFeedBusy {
		t.Errorf("one reader too many: %v", err)
	}
	f.close()
	f.close()
	if _, _, err := f.subscribe(); err != errShuttingDown {
		t.Errorf("after close: %v", err)
	}
}

// desktopFeedServer serves f behind readDeadline on a server whose every
// connection is the desktop socket's, closing f when shutdown starts, as
// runServer does.
func desktopFeedServer(t *testing.T, f *desktopFeed, a *authInfo) *httptest.Server {
	t.Helper()
	var h http.Handler = http.HandlerFunc(f.serveHTTP)
	if a != nil {
		inner := h
		h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { serveAs(inner, w, r, *a) })
	}
	srv := httptest.NewUnstartedServer(readDeadline(h))
	srv.Config.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
		return context.WithValue(ctx, desktopKey{}, true)
	}
	srv.Config.RegisterOnShutdown(f.close)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

// The feed answers one JSON object per line: hello with the last number,
// then each event; it outlives the request read deadline.
func TestDesktopFeedHandler(t *testing.T) {
	old := requestReadTimeout
	requestReadTimeout = 50 * time.Millisecond
	t.Cleanup(func() { requestReadTimeout = old })
	f := newDesktopFeed()
	f.publish(pushEvent{Kind: "settings"})
	srv := desktopFeedServer(t, f, nil)
	resp, err := http.Get(srv.URL + desktopEventsRoute)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("status %d, type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	rd := bufio.NewReader(resp.Body)
	var hello desktopEvent
	line, _ := rd.ReadBytes('\n')
	if json.Unmarshal(line, &hello) != nil || hello.Kind != "hello" || hello.Seq != 1 {
		t.Fatalf("hello %q", line)
	}
	for !f.active() {
		time.Sleep(time.Millisecond)
	}
	// Past the read deadline the feed still delivers.
	time.Sleep(4 * requestReadTimeout)
	worked := int64(90000)
	f.publish(pushEvent{Kind: "done", GroupID: "g", TabID: "t", PaneID: "p", Worked: &worked})
	line, err = rd.ReadBytes('\n')
	if err != nil {
		t.Fatalf("event after the read deadline: %v", err)
	}
	var e desktopEvent
	json.Unmarshal(line, &e)
	if e.Seq != 2 || e.Kind != "done" || e.PaneID != "p" || e.WorkedMs == nil || *e.WorkedMs != worked {
		t.Errorf("event %s", line)
	}
}

// Shutdown ends the feed at once, well within processKillWait, and the
// handler's reader is gone.
func TestDesktopFeedShutdown(t *testing.T) {
	f := newDesktopFeed()
	srv := desktopFeedServer(t, f, nil)
	resp, err := http.Get(srv.URL + desktopEventsRoute)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	bufio.NewReader(resp.Body).ReadBytes('\n')
	ctx, cancel := context.WithTimeout(context.Background(), processKillWait)
	defer cancel()
	start := time.Now()
	if err := srv.Config.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if d := time.Since(start); d > processKillWait/2 {
		t.Errorf("shutdown took %v", d)
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Errorf("body after shutdown: %v", err)
	}
	if f.active() {
		t.Error("a reader is left")
	}
}

// A reader that stops reading is dropped once a write cannot finish within
// desktopFeedWriteTimeout, so it never holds the handler past shutdown.
func TestDesktopFeedStuckReader(t *testing.T) {
	old := desktopFeedWriteTimeout
	desktopFeedWriteTimeout = 100 * time.Millisecond
	t.Cleanup(func() { desktopFeedWriteTimeout = old })
	f := newDesktopFeed()
	srv := desktopFeedServer(t, f, nil)
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.(*net.TCPConn).SetReadBuffer(4096)
	conn.Write([]byte("GET " + desktopEventsRoute + " HTTP/1.1\r\nHost: x\r\n\r\n"))
	for !f.active() {
		time.Sleep(time.Millisecond)
	}
	// Never read: the buffers fill, a write times out, the reader goes.
	deadline := time.Now().Add(10 * time.Second)
	for f.active() {
		if time.Now().After(deadline) {
			t.Fatal("a reader that never reads is still connected")
		}
		for range 200 {
			f.publish(pushEvent{Kind: "blocked", GroupID: "group", TabID: "tab", PaneID: strings.Repeat("p", 200)})
		}
		time.Sleep(time.Millisecond)
	}
}

// Only the desktop socket has the feed, only for GET, only for a full role.
func TestDesktopFeedRefusals(t *testing.T) {
	f := newDesktopFeed()
	rec := httptest.NewRecorder()
	f.serveHTTP(rec, httptest.NewRequest("GET", desktopEventsRoute, nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("off the desktop socket: %d", rec.Code)
	}
	for name, req := range map[string]*http.Request{
		"cli":    onLocalSocket(httptest.NewRequest("GET", desktopEventsRoute, nil)),
		"bridge": onBridge(httptest.NewRequest("GET", desktopEventsRoute, nil)),
	} {
		rec := httptest.NewRecorder()
		f.serveHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	rec = httptest.NewRecorder()
	f.serveHTTP(rec, onDesktop(httptest.NewRequest("POST", desktopEventsRoute, nil)))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
	view := authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}
	srv := desktopFeedServer(t, f, &view)
	resp, err := http.Get(srv.URL + desktopEventsRoute)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("view role: %d", resp.StatusCode)
	}
	f.close()
	rec = httptest.NewRecorder()
	f.serveHTTP(rec, onDesktop(httptest.NewRequest("GET", desktopEventsRoute, nil)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("after close: %d", rec.Code)
	}
}

// Through the whole server the feed is a route of its own: 404 over TCP,
// 401 without sign-in on the desktop socket.
func TestDesktopFeedRoute(t *testing.T) {
	h := newDesktopServer(t, false)
	tcp := apiRequest("GET", desktopEventsRoute, "")
	if rec := serve(h, tcp); rec.Code != http.StatusNotFound {
		t.Errorf("over TCP: %d", rec.Code)
	}
	if rec := serve(h, onDesktop(apiRequest("GET", desktopEventsRoute, ""))); rec.Code != http.StatusUnauthorized {
		t.Errorf("unsigned on the desktop socket: %d", rec.Code)
	}
}

// New addresses of this machine go to the readers without naming one.
func TestDesktopFeedAddresses(t *testing.T) {
	f := newDesktopFeed()
	ch, _, _ := f.subscribe()
	f.publishAddresses()
	e := recvEvent(t, ch)
	if b, _ := json.Marshal(e); string(b) != `{"seq":1,"kind":"addresses"}` {
		t.Errorf("event %s", b)
	}
	var none *desktopFeed
	none.publishAddresses()
}
