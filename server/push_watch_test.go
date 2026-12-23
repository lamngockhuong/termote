package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The cases the PWA runs too (pwa/src/utils/agent-notify.test.ts).
func TestPushTransitionsFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/agent-transitions.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name   string
			Steps  []map[string]*string
			Since  []map[string]fixtureSince
			Events [][]struct {
				PaneID, Kind string
				Worked       *int64
			}
		}
		DoneAllowed []struct {
			Mode    string
			Worked  *int64
			Allowed bool
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	// worked is told for a done event only: nil and a length read apart.
	label := func(pane, kind string, worked *int64) string {
		if kind != "done" {
			return pane + ":" + kind
		}
		if worked == nil {
			return pane + ":done:null"
		}
		return fmt.Sprintf("%s:done:%d", pane, *worked)
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			prev := map[string]paneStatus{}
			for i, step := range c.Steps {
				snap := snapshotOf(step)
				if i < len(c.Since) {
					withSince(snap, c.Since[i])
				}
				next, events := transitions(prev, snap)
				got := []string{}
				for _, e := range events {
					if e.GroupID != "g" || e.TabID != "t-"+e.PaneID {
						t.Errorf("step %d: event ids %+v", i, e)
					}
					got = append(got, label(e.PaneID, e.Kind, e.Worked))
				}
				sort.Strings(got)
				want := []string{}
				for _, e := range c.Events[i] {
					want = append(want, label(e.PaneID, e.Kind, e.Worked))
				}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("step %d: events %v, want %v", i, got, want)
				}
				prev = next
			}
		})
	}
	for _, d := range fixture.DoneAllowed {
		if got := doneAllowed(d.Mode, d.Worked); got != d.Allowed {
			t.Errorf("doneAllowed(%q, %v) = %v, want %v", d.Mode, d.Worked, got, d.Allowed)
		}
	}
}

type fixtureSince struct {
	At        string
	FirstSeen bool
}

// withSince sets each listed pane's since, as the activity tracker would.
func withSince(snap Snapshot, since map[string]fixtureSince) {
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if s, ok := since[p.ID]; ok && p.Agent != nil {
					p.Agent.Since, p.Agent.SinceFirstSeen = s.At, s.FirstSeen
				}
			}
		}
	}
}

// The length of a turn decides who hears of it, and never goes out: the
// payload holds ids and the kind only.
func TestPushEventWorkedNotInPayload(t *testing.T) {
	ms := int64(90_000)
	b, err := json.Marshal(pushEvent{GroupID: "g", TabID: "t", PaneID: "p", Kind: "done", Worked: &ms})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != `{"groupId":"g","tabId":"t","paneId":"p","kind":"done"}` {
		t.Errorf("payload = %s", got)
	}
}

// A pane's since moves with it when a window move shifts its id.
func TestPushTransitionsKeepSinceThroughKeys(t *testing.T) {
	snap := func(p Pane) Snapshot {
		return Snapshot{Groups: []Group{{ID: "main", Tabs: []Tab{{ID: "t", Panes: []Pane{p}}}}}}
	}
	prev, _ := transitions(map[string]paneStatus{}, snap(Pane{ID: "1", key: "%1",
		Agent: &AgentInfo{Name: "claude", Status: "working", Since: "2026-11-30T10:00:00.000Z"}}))
	_, events := transitions(prev, snap(Pane{ID: "4", key: "%1",
		Agent: &AgentInfo{Name: "claude", Status: "idle", Since: "2026-11-30T10:01:30.000Z"}}))
	if len(events) != 1 || events[0].PaneID != "4" || events[0].Worked == nil || *events[0].Worked != 90_000 {
		t.Fatalf("events = %+v", events)
	}
}

// A tmux window move shifts pane ids; panes are known by their key, so two
// panes trading ids raise nothing, and a pane's turn ending is told with
// its new id.
func TestPushTransitionsFollowPaneKeys(t *testing.T) {
	snap := func(panes ...Pane) Snapshot {
		return Snapshot{Groups: []Group{{ID: "main", Tabs: []Tab{{ID: "t", Panes: panes}}}}}
	}
	agent := func(status string) *AgentInfo { return &AgentInfo{Name: "claude", Status: status} }
	prev, _ := transitions(map[string]paneStatus{}, snap(
		Pane{ID: "1", key: "%1", Agent: agent("working")}, Pane{ID: "2", key: "%2", Agent: agent("idle")}))
	next, events := transitions(prev, snap(
		Pane{ID: "1", key: "%2", Agent: agent("idle")}, Pane{ID: "2", key: "%1", Agent: agent("working")}))
	if len(events) != 0 {
		t.Errorf("ids traded without a status change raised %+v", events)
	}
	_, events = transitions(next, snap(Pane{ID: "3", key: "%1", Agent: agent("done")}, Pane{ID: "1", key: "%2", Agent: agent("idle")}))
	if len(events) != 1 || events[0].PaneID != "3" || events[0].Kind != "done" {
		t.Errorf("events = %+v, want one done for pane 3", events)
	}
}

// snapshotOf lists each pane in a tab of its own; a nil status is an agent
// with no status, "none" a pane with no agent.
func snapshotOf(step map[string]*string) Snapshot {
	g := Group{ID: "g"}
	for id, status := range step {
		p := Pane{ID: id}
		switch {
		case status == nil:
			p.Agent = &AgentInfo{Name: "claude"}
		case *status != "none":
			p.Agent = &AgentInfo{Name: "claude", Status: *status}
		}
		g.Tabs = append(g.Tabs, Tab{ID: "t-" + id, Panes: []Pane{p}})
	}
	return Snapshot{Groups: []Group{g}}
}

func statusSnap(statuses map[string]string) Snapshot {
	step := map[string]*string{}
	for id, s := range statuses {
		step[id] = &s
	}
	return snapshotOf(step)
}

// fakePush records sends and answers with reply(sub).
type fakePush struct {
	mu    sync.Mutex
	sent  []string // endpoint + payload
	reply func(sub pushSub) (int, time.Duration, error)
}

func (f *fakePush) send(ctx context.Context, sub pushSub, payload []byte, topic string) (int, time.Duration, error) {
	f.mu.Lock()
	f.sent = append(f.sent, sub.Endpoint+" "+string(payload))
	f.mu.Unlock()
	if f.reply == nil {
		return 201, 0, nil
	}
	return f.reply(sub)
}

func (f *fakePush) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

func newTestWatcher(t *testing.T, snaps func() (Snapshot, error)) (*pushWatcher, *fakePush, *atomic.Int32) {
	t.Helper()
	var peeks atomic.Int32
	f := &fakePush{}
	w := newPushWatcher(func(context.Context) (Snapshot, error) {
		peeks.Add(1)
		return snaps()
	}, newTestPushStore(t), f.send)
	return w, f, &peeks
}

// captureLog collects log lines for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	var mu sync.Mutex
	log.SetOutput(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return buf.Write(p)
	}))
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buf
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestPushWatcherNoPeekWithoutSubscriptions(t *testing.T) {
	w, _, peeks := newTestWatcher(t, func() (Snapshot, error) {
		return statusSnap(map[string]string{"p1": "working"}), nil
	})
	w.prev["p1"] = paneStatus{status: "working"}
	w.tick(context.Background())
	if peeks.Load() != 0 || len(w.prev) != 0 {
		t.Fatalf("peeks %d, prev %v", peeks.Load(), w.prev)
	}
}

// Subscriptions whose sign-in has ended, still in the store until their
// expiry timer fires late after the host slept, read no pane and queue no
// machine event: nothing would be sent to them.
func TestPushWatcherNoPeekWithOnlyEndedSubscriptions(t *testing.T) {
	w, _, peeks := newTestWatcher(t, func() (Snapshot, error) {
		return statusSnap(map[string]string{"p1": "blocked"}), nil
	})
	alive := map[string]bool{"s1": true}
	w.store.sessionAlive = func(id string) bool { return alive[id] }
	sub := fcmSub(t, 1)
	sub.Session = "s1"
	if err := w.store.add(sub); err != nil {
		t.Fatal(err)
	}
	if !w.store.anySendable() {
		t.Fatal("a live session's subscription is not sendable")
	}
	alive["s1"] = false
	w.prev["p1"] = paneStatus{status: "working"}
	w.machinePrev["m1/p1"] = paneStatus{status: "working"}
	w.tick(context.Background())
	w.observeMachine("m1", statusSnap(map[string]string{"p1": "blocked"}))
	if peeks.Load() != 0 || len(w.prev) != 0 || len(w.machinePrev) != 0 || len(w.queue) != 0 {
		t.Fatalf("peeks %d, prev %v, machinePrev %v, queued %d", peeks.Load(), w.prev, w.machinePrev, len(w.queue))
	}
	if w.store.anySendable() || len(w.store.list()) != 1 {
		t.Fatalf("anySendable %v with %d stored", w.store.anySendable(), len(w.store.list()))
	}
}

// The tick times a turn from the since the activity tracker set on the
// snapshot it read.
func TestPushWatcherTimesTurnFromTracker(t *testing.T) {
	snap := statusSnap(map[string]string{"p1": "working"})
	w, _, _ := newTestWatcher(t, func() (Snapshot, error) { return snap, nil })
	tracker, clock := newTestTracker()
	w.activity = tracker
	if e := w.store.add(fcmSub(t, 1)); e != nil {
		t.Fatal(e)
	}
	w.tick(context.Background())
	clock.advance(30 * time.Second)
	w.tick(context.Background())
	clock.advance(45 * time.Second)
	snap = statusSnap(map[string]string{"p1": "idle"})
	w.tick(context.Background())
	if len(w.queue) != 1 {
		t.Fatalf("queued %d", len(w.queue))
	}
	// The tracker first saw p1 working, so its turn has no known length.
	if e := <-w.queue; e.Kind != "done" || e.Worked != nil {
		t.Fatalf("event = %+v", e)
	}
	snap = statusSnap(map[string]string{"p1": "working"})
	w.tick(context.Background())
	clock.advance(75 * time.Second)
	snap = statusSnap(map[string]string{"p1": "idle"})
	w.tick(context.Background())
	if e := <-w.queue; e.Kind != "done" || e.Worked == nil || *e.Worked != 75_000 {
		t.Fatalf("event = %+v (worked %v)", e, e.Worked)
	}
}

func TestPushWatcherQueuesTransitions(t *testing.T) {
	snap := statusSnap(map[string]string{"p1": "working", "p2": "idle"})
	var err error
	w, _, peeks := newTestWatcher(t, func() (Snapshot, error) { return snap, err })
	if e := w.store.add(fcmSub(t, 1)); e != nil {
		t.Fatal(e)
	}
	w.tick(context.Background())
	// A failed read keeps what was known.
	err = errors.New("tmux gone")
	w.tick(context.Background())
	err = nil
	snap = statusSnap(map[string]string{"p1": "done", "p2": "idle"})
	w.tick(context.Background())
	if peeks.Load() != 3 || len(w.queue) != 1 {
		t.Fatalf("peeks %d, queued %d", peeks.Load(), len(w.queue))
	}
	if e := <-w.queue; e != (pushEvent{GroupID: "g", TabID: "t-p1", PaneID: "p1", Kind: "done"}) {
		t.Fatalf("event = %+v", e)
	}
	// Panes that are gone are forgotten.
	snap = statusSnap(map[string]string{"p2": "idle"})
	w.tick(context.Background())
	if _, ok := w.prev["p1"]; ok || len(w.prev) != 1 {
		t.Fatalf("prev = %v", w.prev)
	}
}

func TestPushWatcherQueueDropsOldest(t *testing.T) {
	w, _, _ := newTestWatcher(t, nil)
	for i := range pushQueueLen + 3 {
		w.enqueue(pushEvent{PaneID: fmt.Sprint(i)})
	}
	if len(w.queue) != pushQueueLen {
		t.Fatalf("queued %d", len(w.queue))
	}
	if e := <-w.queue; e.PaneID != "3" {
		t.Fatalf("oldest kept = %s, want 3", e.PaneID)
	}
}

// A finished turn goes to each subscription by its mode; a subscription
// saved before modes existed has none, and hears of every one.
func TestPushWatcherDeliverByDoneMode(t *testing.T) {
	w, f, _ := newTestWatcher(t, nil)
	old, long, off, always := fcmSub(t, 1), fcmSub(t, 2), fcmSub(t, 3), fcmSub(t, 4)
	long.DoneMode, off.DoneMode, always.DoneMode = "long", "off", "always"
	for _, s := range []pushSub{old, long, off, always} {
		if err := w.store.add(s); err != nil {
			t.Fatal(err)
		}
	}
	reached := func(e pushEvent) []string {
		t.Helper()
		f.mu.Lock()
		f.sent = nil
		f.mu.Unlock()
		w.deliverEvent(context.Background(), e)
		var got []string
		for _, s := range f.sent {
			ep, payload, _ := strings.Cut(s, " ")
			if strings.Contains(payload, "worked") {
				t.Errorf("payload carries the length: %s", payload)
			}
			for name, sub := range map[string]pushSub{"old": old, "long": long, "off": off, "always": always} {
				if sub.Endpoint == ep {
					got = append(got, name)
				}
			}
		}
		sort.Strings(got)
		return got
	}
	ms := func(n int64) *int64 { return &n }
	for _, c := range []struct {
		e    pushEvent
		want string
	}{
		{pushEvent{PaneID: "1", Kind: "done", Worked: ms(10_000)}, "[always old]"},
		{pushEvent{PaneID: "1", Kind: "done", Worked: ms(90_000)}, "[always long old]"},
		{pushEvent{PaneID: "1", Kind: "done"}, "[always long old]"},
		{pushEvent{PaneID: "1", Kind: "blocked"}, "[always long off old]"},
	} {
		if got := fmt.Sprint(reached(c.e)); got != c.want {
			t.Errorf("%+v reached %s, want %s", c.e, got, c.want)
		}
	}
}

func TestPushWatcherDeliver(t *testing.T) {
	w, f, _ := newTestWatcher(t, nil)
	logs := captureLog(t)
	ok, gone, forbidden := fcmSub(t, 1), fcmSub(t, 2), fcmSub(t, 3)
	for _, s := range []pushSub{ok, gone, forbidden} {
		if err := w.store.add(s); err != nil {
			t.Fatal(err)
		}
	}
	f.reply = func(sub pushSub) (int, time.Duration, error) {
		switch sub.Endpoint {
		case gone.Endpoint:
			return 410, 0, nil
		case forbidden.Endpoint:
			return 403, 0, nil
		}
		return 201, 0, nil
	}
	e := pushEvent{GroupID: "g", TabID: "t", PaneID: "%1", Kind: "blocked"}
	w.deliverEvent(context.Background(), e)
	if f.count() != 3 {
		t.Fatalf("sent %d", f.count())
	}
	for _, s := range f.sent {
		if !strings.HasSuffix(s, ` {"groupId":"g","tabId":"t","paneId":"%1","kind":"blocked"}`) {
			t.Errorf("payload: %s", s)
		}
	}
	var left []string
	for _, s := range w.store.list() {
		left = append(left, s.Endpoint)
	}
	if fmt.Sprint(left) != fmt.Sprint([]string{ok.Endpoint, forbidden.Endpoint}) {
		t.Fatalf("left %v: 410 drops, 403 keeps", left)
	}
	out := logs.String()
	if !strings.Contains(out, "push to fcm.googleapis.com rejected: 403") || strings.Contains(out, "every service") {
		t.Errorf("log: %s", out)
	}
	if strings.Contains(out, "/fcm/send/") {
		t.Errorf("log names an endpoint path: %s", out)
	}
}

// A session past its expiry on the wall clock gets no push, even while its
// expiry timer (monotonic, late after the host slept) has not removed it.
func TestPushWatcherSkipsEndedSession(t *testing.T) {
	w, f, _ := newTestWatcher(t, nil)
	alive := map[string]bool{"s1": true, "s2": true}
	w.store.sessionAlive = func(id string) bool { return alive[id] }
	ended, live, basic := fcmSub(t, 1), fcmSub(t, 2), fcmSub(t, 3)
	ended.Session, live.Session = "s1", "s2"
	for _, sub := range []pushSub{ended, live, basic} {
		if err := w.store.add(sub); err != nil {
			t.Fatal(err)
		}
	}
	alive["s1"] = false
	w.deliverEvent(context.Background(), pushEvent{PaneID: "%1", Kind: "blocked"})
	if f.count() != 2 {
		t.Fatalf("sent %d, want 2: %v", f.count(), f.sent)
	}
	for _, s := range f.sent {
		if strings.HasPrefix(s, ended.Endpoint+" ") {
			t.Fatalf("sent to the ended session: %s", s)
		}
	}
}

// A paired device past its validUntil gets no push even though its expiry
// timer, on the monotonic clock, has not fired yet (the host slept): the
// store reads the limit on the wall clock. A device with no limit still does.
func TestPushWatcherSkipsExpiredDevice(t *testing.T) {
	w, f, _ := newTestWatcher(t, nil)
	devs, clock := clockedStore(t, t.TempDir())
	w.store.deviceAlive = devs.alive
	_, limited, err := devs.add("Phone", roleView, deviceAddOpts{ValidFor: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	_, forever, err := devs.add("Tablet", roleView, deviceAddOpts{})
	if err != nil {
		t.Fatal(err)
	}
	expired, live := fcmSub(t, 1), fcmSub(t, 2)
	expired.Device, live.Device = limited.ID, forever.ID
	for _, sub := range []pushSub{expired, live} {
		if err := w.store.add(sub); err != nil {
			t.Fatal(err)
		}
	}
	*clock = clock.Add(time.Hour)
	w.deliverEvent(context.Background(), pushEvent{PaneID: "%1", Kind: "blocked"})
	if f.count() != 1 || !strings.HasPrefix(f.sent[0], live.Endpoint+" ") {
		t.Fatalf("sent %v, want only the device with no limit", f.sent)
	}
	if !errors.Is(w.store.add(expired), errPushSignedOut) {
		t.Fatal("an expired device subscribed again")
	}
}

func TestPushWatcherAllRejectedLogsOnce(t *testing.T) {
	w, f, _ := newTestWatcher(t, nil)
	logs := captureLog(t)
	w.store.add(fcmSub(t, 1))
	w.store.add(fcmSub(t, 2))
	f.reply = func(pushSub) (int, time.Duration, error) { return 401, 0, nil }
	w.deliverEvent(context.Background(), pushEvent{PaneID: "p"})
	w.deliverEvent(context.Background(), pushEvent{PaneID: "p"})
	if n := strings.Count(logs.String(), "push rejected by every service: check the server clock"); n != 1 {
		t.Fatalf("logged %d times: %s", n, logs)
	}
	if len(w.store.list()) != 2 {
		t.Fatal("401 dropped a subscription")
	}
}

func TestPushWatcherBacksOff(t *testing.T) {
	captureLog(t)
	for _, tc := range []struct {
		name  string
		reply func(pushSub) (int, time.Duration, error)
		want  time.Duration
	}{
		{"429 with Retry-After", func(pushSub) (int, time.Duration, error) { return 429, 10 * time.Minute, nil }, 10 * time.Minute},
		{"429 without", func(pushSub) (int, time.Duration, error) { return 429, 0, nil }, pushDefaultBackoff},
		{"timeout", func(pushSub) (int, time.Duration, error) { return 0, 0, context.DeadlineExceeded }, pushDefaultBackoff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, f, _ := newTestWatcher(t, nil)
			at := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
			w.now = func() time.Time { return at }
			w.store.add(fcmSub(t, 1))
			f.reply = tc.reply
			w.deliverEvent(context.Background(), pushEvent{PaneID: "p"})
			w.deliverEvent(context.Background(), pushEvent{PaneID: "p"})
			if f.count() != 1 {
				t.Fatalf("sent %d while backed off", f.count())
			}
			at = at.Add(tc.want)
			w.deliverEvent(context.Background(), pushEvent{PaneID: "p"})
			if f.count() != 2 || len(w.backoff) != 1 {
				t.Fatalf("after the back-off: sent %d, backoff %v", f.count(), w.backoff)
			}
			if len(w.store.list()) != 1 {
				t.Fatal("a back-off dropped the subscription")
			}
		})
	}
}

// A slow push service delays only the sender: ticks keep reading and
// queueing.
func TestPushWatcherSlowSenderNeverBlocksTicks(t *testing.T) {
	status := "working"
	var mu sync.Mutex
	w, f, _ := newTestWatcher(t, func() (Snapshot, error) {
		mu.Lock()
		defer mu.Unlock()
		return statusSnap(map[string]string{"p1": status}), nil
	})
	w.store.add(fcmSub(t, 1))
	release := make(chan struct{})
	f.reply = func(pushSub) (int, time.Duration, error) {
		<-release
		return 201, 0, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.deliver(ctx)
	w.tick(ctx)
	for i := range 2 * pushQueueLen {
		mu.Lock()
		status = map[int]string{0: "blocked", 1: "working"}[i%2]
		mu.Unlock()
		done := make(chan struct{})
		go func() { w.tick(ctx); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("a tick waited on the sender")
		}
	}
	// The sender holds at most one event, the rest wait in a full queue.
	if n := len(w.queue); n < pushQueueLen-1 {
		t.Fatalf("queued %d, want a full queue", n)
	}
	close(release)
}

func TestPushWatcherPrunesHostState(t *testing.T) {
	w, _, _ := newTestWatcher(t, nil)
	at := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return at }
	w.backoff["old.push.apple.com"] = at.Add(-time.Second)
	w.logged["old.push.apple.com"] = at.Add(-pushLogEvery)
	w.deliverEvent(context.Background(), pushEvent{PaneID: "p"})
	if len(w.backoff) != 0 || len(w.logged) != 0 {
		t.Fatalf("backoff %v, logged %v", w.backoff, w.logged)
	}
}

func TestPushWatcherStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	startPushWatcher(ctx, &fakeMux{}, nil, nil, nil, nil, nil) // no store, no feed: nothing runs
	w, _, _ := newTestWatcher(t, nil)
	done := make(chan struct{})
	go func() { w.run(ctx); w.deliver(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("watcher kept running after cancel")
	}
}

// A job moved to review is pushed by its id alone, never its title or
// prompt, and only while some device can be sent one.
func TestPushJobReview(t *testing.T) {
	w, f, _ := newTestWatcher(t, nil)
	store, _ := newTestJobStore(t)
	store.setOnReview(w.notifyJobReview)
	j, err := store.create(job{Title: "Secret title", Prompt: "secret prompt", State: "active"})
	if err != nil {
		t.Fatal(err)
	}
	store.update(j.ID, "", func(j *job) error { j.State = "review"; return nil })
	if len(w.queue) != 0 {
		t.Fatal("queued with no subscription")
	}
	if err := w.store.add(fcmSub(t, 1)); err != nil {
		t.Fatal(err)
	}
	store.update(j.ID, "", func(j *job) error { j.State = "active"; return nil })
	store.update(j.ID, "", func(j *job) error { j.State = "review"; return nil })
	// Still in review: no second push.
	store.update(j.ID, "", func(j *job) error { j.Note = "n"; return nil })
	if len(w.queue) != 1 {
		t.Fatalf("queued %d", len(w.queue))
	}
	// A job made in review is pushed too.
	if _, err := store.create(job{Title: "t", State: "review"}); err != nil || len(w.queue) != 2 {
		t.Fatalf("made in review: queued %d %v", len(w.queue), err)
	}
	w.deliverEvent(context.Background(), <-w.queue)
	if f.count() != 1 || !strings.HasSuffix(f.sent[0], `{"kind":"job_review","jobId":"`+j.ID+`"}`) || strings.Contains(f.sent[0], "ecret") {
		t.Errorf("sent %v", f.sent)
	}
}

// A job's checks failing and its pull requests merging are pushed by the
// job's id alone, only while some device can be sent one.
func TestPushJobCI(t *testing.T) {
	w, f, _ := newTestWatcher(t, nil)
	w.notifyJobCIFailed("j1")
	w.notifyJobPRReview("j1")
	w.notifyJobDispatchFailed("j1")
	if len(w.queue) != 0 {
		t.Fatal("queued with no subscription")
	}
	if err := w.store.add(fcmSub(t, 1)); err != nil {
		t.Fatal(err)
	}
	w.notifyJobCIFailed("j1")
	w.notifyJobMerged("j2")
	w.notifyJobPRReview("j3")
	w.notifyJobDispatchFailed("j4")
	w.notifyJobCheck("j5")
	w.deliverEvent(context.Background(), <-w.queue)
	w.deliverEvent(context.Background(), <-w.queue)
	w.deliverEvent(context.Background(), <-w.queue)
	w.deliverEvent(context.Background(), <-w.queue)
	w.deliverEvent(context.Background(), <-w.queue)
	if f.count() != 5 || !strings.HasSuffix(f.sent[4], `{"kind":"job_check","jobId":"j5"}`) || !strings.HasSuffix(f.sent[3], `{"kind":"job_dispatch_failed","jobId":"j4"}`) || !strings.HasSuffix(f.sent[0], `{"kind":"job_ci_failed","jobId":"j1"}`) ||
		!strings.HasSuffix(f.sent[1], `{"kind":"job_merged","jobId":"j2"}`) ||
		!strings.HasSuffix(f.sent[2], `{"kind":"job_pr_review","jobId":"j3"}`) {
		t.Errorf("sent %v", f.sent)
	}
	// A schedule's push names its kind only, never the schedule
	w.notifySchedule(scheduleMissedKind, "s1")
	w.deliverEvent(context.Background(), <-w.queue)
	if f.count() != 6 || !strings.HasSuffix(f.sent[5], `{"kind":"schedule_missed"}`) {
		t.Errorf("sent %v", f.sent)
	}
}
