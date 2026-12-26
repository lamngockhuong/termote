package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// waitingSnapshot: in "proj", a done agent, a blocked one named by its pane,
// one working and a pane without an agent; "secret" (hidden in the tests)
// and its linked worktree each hold a blocked agent.
const waitingSnapshot = `{"groups":[
 {"id":"$1","name":"proj","tabs":[{"id":"@1","name":"main","panes":[
  {"id":"%1","agent":{"name":"Claude Code","status":"done"}},
  {"id":"%2","name":"rev​iewer","agent":{"name":"Codex","status":"blocked"}},
  {"id":"%5","agent":{"name":"Claude Code","status":"working"}},
  {"id":"%6"}]}]},
 {"id":"$2","name":"secret","tabs":[{"id":"@2","name":"work","panes":[{"id":"%3","agent":{"name":"Codex","status":"blocked"}}]}]},
 {"id":"$3","name":"secret-wt","worktree":{"parent":"$2"},"tabs":[{"id":"@3","name":"wt","panes":[{"id":"%4","agent":{"status":"done"}}]}]}
]}`

func parseSnapshot(t *testing.T, s string) snapshot {
	t.Helper()
	var snap snapshot
	if err := json.Unmarshal([]byte(s), &snap); err != nil {
		t.Fatal(err)
	}
	return snap
}

func postPrefs(t *testing.T, p *Prefs, body string) {
	t.Helper()
	w := httptest.NewRecorder()
	p.serveHTTP(w, httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(body)))
	if w.Code != http.StatusNoContent {
		t.Fatalf("prefs: %d", w.Code)
	}
}

// Until the page told which workspaces are hidden, only the count; then
// blocked first, in the snapshot's order, hidden workspaces (a worktree of
// one too) only counted, names cleaned, links of the target only.
func TestBuildWaiting(t *testing.T) {
	snap := parseSnapshot(t, waitingSnapshot)
	p := &Prefs{}
	p.hidden = map[string]bool{"\x00secret": true}
	if l := buildWaiting(snap, p); l.Total != 4 || l.Named || len(l.Agents) != 0 || l.Hidden != 0 || l.More != 0 {
		t.Fatalf("unknown: %+v", l)
	}
	postPrefs(t, p, `{"hidden":["\u0000secret"]}`)
	l := buildWaiting(snap, p)
	want := []WaitingAgent{
		{Name: "reviewer", Group: "proj", Tab: "main", Blocked: true, Link: "/#/s/%241/%401/%252"},
		{Name: "Claude Code", Group: "proj", Tab: "main", Link: "/#/s/%241/%401/%251"},
	}
	if l.Total != 4 || !l.Named || l.Hidden != 2 || l.More != 0 || len(l.Agents) != 2 || l.Agents[0] != want[0] || l.Agents[1] != want[1] {
		t.Fatalf("%+v", l)
	}
	for _, a := range l.Agents {
		if !ValidLink(a.Link) || strings.Contains(a.Link, "machine") {
			t.Fatalf("link %q", a.Link)
		}
	}
	// Nothing hidden: every one named, the worktree's agent without a name.
	postPrefs(t, p, `{"hidden":[]}`)
	l = buildWaiting(snap, p)
	if l.Hidden != 0 || len(l.Agents) != 4 || l.Agents[1].Group != "secret" || l.Agents[3] != (WaitingAgent{Group: "secret-wt", Tab: "wt", Link: "/#/s/%243/%403/%254"}) {
		t.Fatalf("%+v", l)
	}
	if !l.equal(buildWaiting(snap, p)) || l.equal(WaitingList{}) {
		t.Fatal("equal")
	}
}

// titledSnapshot: tabs nobody named whose agent titled its conversation, in a
// workspace shown, one hidden in the tests and that one's worktree; the last
// tab was given its name.
const titledSnapshot = `{"groups":[
 {"id":"$1","name":"proj","tabs":[
  {"id":"@1","name":"6","autoNamed":true,"panes":[
   {"id":"%1","title":"Write the docs","agent":{"name":"claude","status":"done"}},
   {"id":"%2","active":true,"title":"✳ Fix the\u202e login bug","agent":{"name":"claude","status":"blocked"}}]},
  {"id":"@5","name":"api","panes":[{"id":"%5","active":true,"title":"Add a retry","agent":{"name":"codex","status":"done"}}]},
  {"id":"@6","name":"7","autoNamed":true,"panes":[{"id":"%6","active":true,"title":"\u202e\u2066","agent":{"name":"codex","status":"done"}}]}]},
 {"id":"$2","name":"secret","tabs":[{"id":"@2","name":"8","autoNamed":true,"panes":[{"id":"%3","active":true,"title":"Ship the secret","agent":{"name":"claude","status":"blocked"}}]}]},
 {"id":"$3","name":"secret-wt","worktree":{"parent":"$2"},"tabs":[{"id":"@3","name":"9","autoNamed":true,"panes":[{"id":"%4","active":true,"title":"Ship the secret","agent":{"name":"claude","status":"done"}}]}]}
]}`

// A tab nobody named is called by its conversation's title, cleaned, the
// active pane's for every row of the tab; its link stays the pane's. Nothing
// of a hidden workspace or its worktree is, nor before the page told which
// ones are hidden.
func TestBuildWaitingTitles(t *testing.T) {
	snap := parseSnapshot(t, titledSnapshot)
	p := &Prefs{}
	if l := buildWaiting(snap, p); l.Total != 6 || len(l.Agents) != 0 {
		t.Fatalf("unknown: %+v", l)
	}
	postPrefs(t, p, `{"hidden":["\u0000secret"]}`)
	l := buildWaiting(snap, p)
	want := []WaitingAgent{
		{Name: "claude", Group: "proj", Tab: "Fix the login bug", Blocked: true, Link: "/#/s/%241/%401/%252"},
		{Name: "claude", Group: "proj", Tab: "Fix the login bug", Link: "/#/s/%241/%401/%251"},
		{Name: "codex", Group: "proj", Tab: "api", Link: "/#/s/%241/%405/%255"},
		{Name: "codex", Group: "proj", Tab: "7", Link: "/#/s/%241/%406/%256"},
	}
	if l.Hidden != 2 || !slices.Equal(l.Agents, want) {
		t.Fatalf("%+v", l)
	}
	p.ForgetHidden()
	if l := buildWaiting(snap, p); len(l.Agents) != 0 {
		t.Fatalf("forgotten: %+v", l)
	}
}

// At most WaitingMax named; the others counted.
func TestBuildWaitingMore(t *testing.T) {
	var panes []string
	for i := range WaitingMax + 3 {
		panes = append(panes, fmt.Sprintf(`{"id":"%%%d","agent":{"status":"done"}}`, i))
	}
	snap := parseSnapshot(t, `{"groups":[{"id":"$1","name":"g","tabs":[{"id":"@1","name":"t","panes":[`+strings.Join(panes, ",")+`]}]}]}`)
	p := &Prefs{hiddenKnown: true}
	l := buildWaiting(snap, p)
	if l.Total != WaitingMax+3 || len(l.Agents) != WaitingMax || l.More != 3 {
		t.Fatalf("%+v", l)
	}
	other := l
	other.Agents = append([]WaitingAgent(nil), l.Agents...)
	other.Agents[9].Blocked = true
	if l.equal(other) {
		t.Fatal("a status change is a change")
	}
}

// A row reads as a notification's body, with the status; "Agent" without a
// name; the page's language.
func TestWaitingLabel(t *testing.T) {
	cases := []struct {
		lang string
		a    WaitingAgent
		want string
	}{
		{"en", WaitingAgent{Name: "Claude Code", Group: "proj", Tab: "main", Blocked: true}, "Claude Code · proj / main — needs you"},
		{"vi", WaitingAgent{Name: "reviewer", Tab: "main"}, "reviewer · main — đã xong"},
		{"en", WaitingAgent{}, "Agent — finished"},
		{"fr", WaitingAgent{Blocked: true}, "Agent — needs you"},
	}
	for _, c := range cases {
		if got := WaitingLabel(c.lang, c.a); got != c.want {
			t.Errorf("%s %+v: %q, want %q", c.lang, c.a, got, c.want)
		}
	}
}

// Each OS's access key mark is doubled, so a name shows as written.
func TestMenuLabel(t *testing.T) {
	s := "a&b_c"
	if got := MenuLabel("windows", s); got != "a&&b_c" {
		t.Error(got)
	}
	if got := MenuLabel("linux", s); got != "a&b__c" {
		t.Error(got)
	}
	if got := MenuLabel("darwin", s); got != s {
		t.Error(got)
	}
}

// fakeSnapReads stands in for the reads of the snapshot: each blocks until
// released, and counts.
type fakeSnapReads struct {
	calls    atomic.Int32
	machines []string
	mu       sync.Mutex
	release  chan struct{}
	answer   string
	fail     bool
}

func installFakeSnapReads(t *testing.T, answer string) *fakeSnapReads {
	t.Helper()
	f := &fakeSnapReads{release: make(chan struct{}), answer: answer}
	orig := snapshotRead
	t.Cleanup(func() { snapshotRead = orig })
	snapshotRead = func(ctx context.Context, b *Backend, machine string) (snapshot, bool) {
		f.calls.Add(1)
		f.mu.Lock()
		f.machines = append(f.machines, machine)
		rel, fail := f.release, f.fail
		f.mu.Unlock()
		<-rel
		if fail {
			return snapshot{}, false
		}
		return parseSnapshot(t, f.answer), true
	}
	return f
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Two reads at the same time make one request; a read asked after an event
// that came once the request started makes a new one; once a read ended,
// the next reads again. Only the target's snapshot is read.
func TestReadTargetSnapshot(t *testing.T) {
	f := installFakeSnapReads(t, waitingSnapshot)
	b := &Backend{}
	ctx := context.Background()
	type result struct {
		snap snapshot
		ok   bool
	}
	got := make(chan result, 4)
	read := func(after time.Time) {
		snap, ok := readTargetSnapshot(ctx, b, after)
		got <- result{snap, ok}
	}
	go read(time.Time{})
	waitUntil(t, "the first request", func() bool { return f.calls.Load() == 1 })
	go read(time.Time{})
	time.Sleep(20 * time.Millisecond)
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("%d requests for two reads in flight", n)
	}
	// An event after the request started: a new request.
	go read(time.Now())
	waitUntil(t, "the request after the event", func() bool { return f.calls.Load() == 2 })
	close(f.release)
	for range 3 {
		if r := <-got; !r.ok || len(r.snap.Groups) != 3 {
			t.Fatalf("%+v", r)
		}
	}
	// Nothing kept: the next call reads again.
	if _, ok := readTargetSnapshot(ctx, b, time.Time{}); !ok || f.calls.Load() != 3 {
		t.Fatalf("%d requests", f.calls.Load())
	}
	for _, m := range f.machines {
		if m != "" {
			t.Fatalf("read machine %q", m)
		}
	}
	// A caller that gives up gets nothing; the read goes on for others.
	f.mu.Lock()
	f.release = make(chan struct{})
	rel := f.release
	f.mu.Unlock()
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, ok := readTargetSnapshot(cctx, b, time.Time{}); ok {
		t.Fatal("cancelled read answered")
	}
	close(rel)
	waitUntil(t, "the read to end", func() bool {
		b.snapMu.Lock()
		defer b.snapMu.Unlock()
		return b.snapCall == nil
	})
}

// The watcher of the awake hold and the menu's, poked by the same event,
// make one request.
func TestAwakeAndWaitingShareARead(t *testing.T) {
	f := installFakeSnapReads(t, waitingSnapshot)
	b := &Backend{}
	ww := NewWaitingWatcher(&Prefs{}, func() *Backend { return b })
	ww.Poke()
	after := ww.poked
	ctx := context.Background()
	done := make(chan struct{}, 2)
	go func() { ww.check(ctx); done <- struct{}{} }()
	waitUntil(t, "the menu's request", func() bool { return f.calls.Load() == 1 })
	go func() {
		if n, ok := readWorking(ctx, b, after); !ok || n != 1 {
			t.Errorf("working %d %v", n, ok)
		}
		done <- struct{}{}
	}()
	time.Sleep(20 * time.Millisecond)
	close(f.release)
	<-done
	<-done
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("%d requests", n)
	}
	if l := ww.List(); l.Total != 4 {
		t.Fatalf("%+v", l)
	}
}

// fakeWaitingWatcher is a watcher whose reads answer at once from snap.
func fakeWaitingWatcher(t *testing.T, p *Prefs, b *Backend) (*WaitingWatcher, *atomic.Pointer[string], chan WaitingList) {
	t.Helper()
	var snap atomic.Pointer[string]
	s := waitingSnapshot
	snap.Store(&s)
	w := NewWaitingWatcher(p, func() *Backend { return b })
	w.delay = 10 * time.Millisecond
	w.read = func(_ context.Context, _ *Backend, _ time.Time) (snapshot, bool) {
		cur := snap.Load()
		if cur == nil {
			return snapshot{}, false
		}
		return parseSnapshot(t, *cur), true
	}
	changes := make(chan WaitingList, 16)
	w.OnChange = func(l WaitingList) { changes <- l }
	return w, &snap, changes
}

func nextChange(t *testing.T, changes chan WaitingList) WaitingList {
	t.Helper()
	select {
	case l := <-changes:
		return l
	case <-time.After(5 * time.Second):
		t.Fatal("no change")
	}
	return WaitingList{}
}

// The list changes the menu once per change, after the delay; the page's
// word on the hidden workspaces names the agents, losing it counts only; a
// read that fails keeps the list; a reset empties it.
func TestWaitingWatcher(t *testing.T) {
	p := &Prefs{}
	b := &Backend{}
	w, snap, changes := fakeWaitingWatcher(t, p, b)
	p.OnHidden = w.Rebuild
	ctx := context.Background()

	w.check(ctx)
	if l := nextChange(t, changes); l.Total != 4 || l.Named {
		t.Fatalf("before prefs: %+v", l)
	}
	// The same list again: no change.
	w.check(ctx)
	postPrefs(t, p, `{"hidden":["\u0000secret"]}`)
	if l := nextChange(t, changes); !l.Named || len(l.Agents) != 2 || l.Hidden != 2 {
		t.Fatalf("named: %+v", l)
	}
	// The page reloads: no names until it posts again.
	p.ForgetHidden()
	if l := nextChange(t, changes); l.Named || len(l.Agents) != 0 || l.Total != 4 {
		t.Fatalf("forgotten: %+v", l)
	}
	p.ForgetHidden()
	postPrefs(t, p, `{"hidden":[]}`)
	if l := nextChange(t, changes); len(l.Agents) != 4 {
		t.Fatalf("%+v", l)
	}
	// A failed read keeps the list.
	snap.Store(nil)
	w.check(ctx)
	w.check(ctx)
	if l := w.List(); len(l.Agents) != 4 {
		t.Fatalf("after failures: %+v", l)
	}
	s := `{"groups":[]}`
	snap.Store(&s)
	w.check(ctx)
	if l := nextChange(t, changes); l.Total != 0 {
		t.Fatalf("%+v", l)
	}
	// A reset empties the list; a read of the old target that ends after it
	// is dropped.
	s2 := waitingSnapshot
	snap.Store(&s2)
	w.check(ctx)
	nextChange(t, changes)
	started := make(chan struct{})
	finish := make(chan struct{})
	w.read = func(context.Context, *Backend, time.Time) (snapshot, bool) {
		close(started)
		<-finish
		return parseSnapshot(t, waitingSnapshot), true
	}
	checked := make(chan struct{})
	go func() { w.check(ctx); close(checked) }()
	<-started
	w.Reset()
	close(finish)
	<-checked
	if l := nextChange(t, changes); l.Total != 0 {
		t.Fatalf("after reset: %+v", l)
	}
	if l := w.List(); l.Total != 0 {
		t.Fatalf("old target's read kept: %+v", l)
	}
	// Without a snapshot, a rebuild changes nothing.
	w.Rebuild()
	// Without a backend, nothing is read.
	nb := NewWaitingWatcher(p, func() *Backend { return nil })
	nb.read = func(context.Context, *Backend, time.Time) (snapshot, bool) { t.Fatal("read"); return snapshot{}, false }
	nb.check(ctx)
}

// Changes within the delay make one OnChange, with the last list; none
// after Stop.
func TestWaitingWatcherGathersChanges(t *testing.T) {
	p := &Prefs{hiddenKnown: true}
	w, _, changes := fakeWaitingWatcher(t, p, &Backend{})
	w.delay = 50 * time.Millisecond
	w.mu.Lock()
	w.set(WaitingList{Total: 1})
	w.set(WaitingList{Total: 2})
	w.mu.Unlock()
	if l := nextChange(t, changes); l.Total != 2 {
		t.Fatalf("%+v", l)
	}
	select {
	case l := <-changes:
		t.Fatalf("second change %+v", l)
	case <-time.After(100 * time.Millisecond):
	}
	// Back to the list shown before the delay ends: nothing to tell.
	w.mu.Lock()
	w.set(WaitingList{Total: 3})
	w.set(WaitingList{Total: 2})
	w.mu.Unlock()
	select {
	case l := <-changes:
		t.Fatalf("unchanged list told: %+v", l)
	case <-time.After(100 * time.Millisecond):
	}
	w.mu.Lock()
	w.set(WaitingList{Total: 5})
	w.mu.Unlock()
	w.Stop()
	w.mu.Lock()
	w.set(WaitingList{Total: 6})
	w.mu.Unlock()
	w.emit()
	select {
	case l := <-changes:
		t.Fatalf("told after Stop: %+v", l)
	case <-time.After(100 * time.Millisecond):
	}
	// Without OnChange, nothing runs.
	w2 := NewWaitingWatcher(p, func() *Backend { return nil })
	w2.delay = time.Millisecond
	w2.mu.Lock()
	w2.set(WaitingList{Total: 1})
	w2.mu.Unlock()
	waitUntil(t, "the list shown", func() bool {
		w2.mu.Lock()
		defer w2.mu.Unlock()
		return w2.shown.Total == 1
	})
}

// Run reads at once, on each event of the target that may change who waits
// and on its interval, and ends with ctx.
func TestWaitingWatcherRun(t *testing.T) {
	p := &Prefs{}
	w, _, _ := fakeWaitingWatcher(t, p, &Backend{})
	// Each read's after is kept before the read counts, so a wait that sees
	// the count also sees the value.
	var mu sync.Mutex
	var afters []time.Time
	reads := func() int { mu.Lock(); defer mu.Unlock(); return len(afters) }
	w.read = func(_ context.Context, _ *Backend, after time.Time) (snapshot, bool) {
		mu.Lock()
		afters = append(afters, after)
		mu.Unlock()
		return snapshot{}, true
	}
	w.interval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	waitUntil(t, "the first read", func() bool { return reads() == 1 })
	w.OnFeedEvent("settings")
	time.Sleep(20 * time.Millisecond)
	if reads() != 1 {
		t.Fatal("read for an event that changes nobody")
	}
	before := time.Now()
	w.OnFeedEvent("blocked")
	waitUntil(t, "the read after the event", func() bool { return reads() == 2 })
	mu.Lock()
	second := afters[1]
	mu.Unlock()
	if second.Before(before) {
		t.Fatal("the read after an event may join an older one")
	}
	w.OnFeedEvent("done")
	waitUntil(t, "the read after done", func() bool { return reads() == 3 })
	cancel()
	<-done
	// The interval reads too.
	w2, _, _ := fakeWaitingWatcher(t, p, &Backend{})
	var reads2 atomic.Int32
	w2.read = func(context.Context, *Backend, time.Time) (snapshot, bool) { reads2.Add(1); return snapshot{}, true }
	w2.interval = 10 * time.Millisecond
	ctx2, cancel2 := context.WithCancel(context.Background())
	done2 := make(chan struct{})
	go func() { w2.Run(ctx2); close(done2) }()
	waitUntil(t, "reads on the interval", func() bool { return reads2.Load() >= 3 })
	cancel2()
	<-done2
}

// The feed tells the target's own events apart from a machine's.
func TestFeedTargetEvents(t *testing.T) {
	f, _ := newTestFeed(t, "serve")
	var mu sync.Mutex
	var all, target []string
	f.OnEvent = func(kind string) { mu.Lock(); all = append(all, kind); mu.Unlock() }
	f.OnTargetEvent = func(kind string) { mu.Lock(); target = append(target, kind); mu.Unlock() }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	waitUntil(t, "the events", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(all) >= 4
	})
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(all[:4], ",") != "blocked,done,settings,done" || strings.Join(target[:3], ",") != "blocked,done,settings" || len(target) != 3 {
		t.Fatalf("all %v, target %v", all, target)
	}
}
