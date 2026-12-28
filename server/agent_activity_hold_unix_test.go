//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// holdAPI is an agentAPI over an agentsFake with its ledger, whose follower
// reads every few milliseconds and counts its reads.
func holdAPI(t *testing.T) (*agentAPI, *agentsFake, *atomic.Int64) {
	t.Helper()
	f := newAgentsFake(t, tsLine(0, "2026-11-23T09:00:00.000Z", "hello"))
	a := newAgentAPI(f)
	jobs, err := newJobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.jobs = jobs
	var reads atomic.Int64
	read := a.follower.read
	a.follower.every = 5 * time.Millisecond
	a.follower.read = func(ctx context.Context) (Snapshot, error) {
		reads.Add(1)
		return read(ctx)
	}
	snap, _ := f.Snapshot(context.Background())
	a.activity.observe(a.activity.begin(), snap)
	return a, f, &reads
}

func holdRequest(a *agentAPI, q url.Values) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	a.handleActivityHold(rec, onLocalSocket(httptest.NewRequest("GET", activityHoldRoute+"?"+q.Encode(), nil)))
	return rec
}

func holdMarkOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var ans activityHoldAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); rec.Code != http.StatusOK || err != nil || ans.Mark == "" {
		t.Fatalf("answer %d %s", rec.Code, rec.Body)
	}
	return ans.Mark
}

// waitHolds waits until n requests are held.
func waitHolds(t *testing.T, a *agentAPI, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		a.follower.mu.Lock()
		holds := a.follower.holds
		a.follower.mu.Unlock()
		if holds == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d held, want %d", holds, n)
		}
	}
}

// A request without a mark is answered at once; one with the mark of what is
// there now is held, and let go by each thing a wait decides from.
func TestActivityHoldChanges(t *testing.T) {
	bg := strings.Repeat("\n", 3) + "✻ Waiting for 2 background agents to finish\n" + fixtureScreen(t, "2.1.330-wait-background-agent")
	bash := fixtureScreen(t, "2.1.286-permission-bash")
	addJobTo := func(t *testing.T, a *agentAPI, pane string) job {
		t.Helper()
		ag, err := a.jobAgentFor(pane)
		if err != nil {
			t.Fatal(err)
		}
		j, err := a.jobs.create(job{Title: "j", State: "active", Agent: &ag})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	for name, c := range map[string]struct {
		// before sets the state the mark is taken in and names what is
		// waited on; change is what must let the request go.
		before func(t *testing.T, a *agentAPI, f *agentsFake) url.Values
		change func(t *testing.T, a *agentAPI, f *agentsFake)
	}{
		"a turn ends":   {change: func(_ *testing.T, _ *agentAPI, f *agentsFake) { f.setStatus("%2", "idle") }},
		"an agent goes": {change: func(_ *testing.T, _ *agentAPI, f *agentsFake) { f.setStatus("%2", "") }},
		"a pane's id changes": {change: func(_ *testing.T, _ *agentAPI, f *agentsFake) {
			f.snapMu.Lock()
			defer f.snapMu.Unlock()
			f.snapNow.Groups[0].Tabs[1].Panes[0].ID = "%9"
		}},
		"a dialog is answered here": {
			before: func(t *testing.T, a *agentAPI, f *agentsFake) url.Values {
				f.setStatus("%2", "blocked")
				snap, _ := f.Snapshot(context.Background())
				a.activity.observe(a.activity.begin(), snap)
				return url.Values{"pane": {"%2"}}
			},
			change: func(_ *testing.T, a *agentAPI, _ *agentsFake) { a.activity.leftDialog("%2", false) }},
		"only background work left": {change: func(_ *testing.T, _ *agentAPI, f *agentsFake) { f.setScreen(bg) }},
		"the ledger changes": {
			before: func(*testing.T, *agentAPI, *agentsFake) url.Values { return url.Values{"jobs": {"1"}} },
			change: func(t *testing.T, a *agentAPI, _ *agentsFake) { addJobTo(t, a, "%1") }},
		"a job's turn is written": {
			before: func(t *testing.T, a *agentAPI, _ *agentsFake) url.Values {
				j := addJobTo(t, a, "%1")
				if _, err := a.jobs.update(j.ID, "", func(j *job) error {
					j.ReadConv, j.ReadTS = testSessionID, "2026-11-23T09:00:00.000Z"
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				return url.Values{"jobs": {"1"}, "job": {j.ID}}
			},
			change: func(t *testing.T, _ *agentAPI, f *agentsFake) {
				writeTranscript(t, f.session.ClaudeDir, testSessionID,
					tsLine(0, "2026-11-23T09:00:00.000Z", "hello")+tsLine(1, "2026-11-23T09:05:00.000Z", "more"))
			}},
		"a job's dialog is another": {
			before: func(t *testing.T, a *agentAPI, f *agentsFake) url.Values {
				j := addJobTo(t, a, "%2")
				f.setStatus("%2", "blocked")
				f.mu.Lock()
				f.session.Status = "blocked"
				f.mu.Unlock()
				snap, _ := f.Snapshot(context.Background())
				a.activity.observe(a.activity.begin(), snap)
				return url.Values{"jobs": {"1"}, "job": {j.ID}}
			},
			change: func(_ *testing.T, _ *agentAPI, f *agentsFake) { f.setScreen(bash) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, f, _ := holdAPI(t)
			q := url.Values{"pane": {"%1", "%2"}}
			if c.before != nil {
				q = c.before(t, a, f)
			}
			settle()
			q.Set("ms", "20000")
			q.Set("mark", holdMarkOf(t, holdRequest(a, q)))
			got := make(chan *httptest.ResponseRecorder, 1)
			go func() { got <- holdRequest(a, q) }()
			waitHolds(t, a, 1)
			select {
			case rec := <-got:
				t.Fatalf("answered with nothing changed: %d %s", rec.Code, rec.Body)
			case <-time.After(agentCacheTTL + 200*time.Millisecond):
			}
			c.change(t, a, f)
			select {
			case rec := <-got:
				if holdMarkOf(t, rec) == q.Get("mark") {
					t.Error("the mark did not change")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("still held after the change")
			}
			waitHolds(t, a, 0)
		})
	}
}

// Any number of held requests share the follower's reads, which stop once
// none is left; one past the most is refused.
func TestActivityHoldShared(t *testing.T) {
	a, _, reads := holdAPI(t)
	a.follower.every = 100 * time.Millisecond
	q := url.Values{"ms": {"20000"}, "pane": {"%2"}}
	q.Set("mark", holdMarkOf(t, holdRequest(a, q)))
	if n := reads.Load(); n != 0 {
		t.Errorf("%d reads for a request that is not held", n)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	for range activityHoldsMost {
		go func() {
			req := onLocalSocket(httptest.NewRequest("GET", activityHoldRoute+"?"+q.Encode(), nil))
			a.handleActivityHold(httptest.NewRecorder(), req.WithContext(mergeDone(req.Context(), ctx)))
			done <- struct{}{}
		}()
	}
	waitHolds(t, a, activityHoldsMost)
	if rec := holdRequest(a, q); rec.Code != http.StatusTooManyRequests {
		t.Errorf("one too many: %d %s", rec.Code, rec.Body)
	}
	from := reads.Load()
	time.Sleep(550 * time.Millisecond)
	if n := reads.Load() - from; n < 1 || n > 7 {
		t.Errorf("%d reads of the backend in 5 ticks for %d held requests", n, activityHoldsMost)
	}
	// Clients that leave let go of the loop.
	cancel()
	for range activityHoldsMost {
		<-done
	}
	waitHolds(t, a, 0)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		a.follower.mu.Lock()
		running := a.follower.running
		a.follower.mu.Unlock()
		if !running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the loop still reads with nothing held")
		}
	}
}

// mergeDone is ctx, done also once other is.
func mergeDone(ctx, other context.Context) context.Context {
	out, cancel := context.WithCancel(ctx)
	context.AfterFunc(other, cancel)
	return out
}

// A held request ends at its limit with the same mark, at once when a read
// of the backend fails, and at once when the server shuts down.
func TestActivityHoldEnds(t *testing.T) {
	a, _, _ := holdAPI(t)
	var fail atomic.Bool
	read := a.follower.read
	a.follower.read = func(ctx context.Context) (Snapshot, error) {
		if fail.Load() {
			return Snapshot{}, errors.New("no server")
		}
		return read(ctx)
	}
	q := url.Values{"ms": {"60"}, "pane": {"%2"}}
	mark := holdMarkOf(t, holdRequest(a, q))
	q.Set("mark", mark)
	start := time.Now()
	if got := holdMarkOf(t, holdRequest(a, q)); got != mark || time.Since(start) < 60*time.Millisecond {
		t.Errorf("limit: mark %q, want %q, after %v", got, mark, time.Since(start))
	}
	q.Set("ms", "20000")
	fail.Store(true)
	start = time.Now()
	if got := holdMarkOf(t, holdRequest(a, q)); got != mark || time.Since(start) > 5*time.Second {
		t.Errorf("failed read: mark %q after %v", got, time.Since(start))
	}
	fail.Store(false)
	got := make(chan *httptest.ResponseRecorder, 1)
	go func() { got <- holdRequest(a, q) }()
	waitHolds(t, a, 1)
	a.holds.close()
	a.holds.close() // twice is once
	select {
	case rec := <-got:
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "shutting_down") {
			t.Errorf("shutdown: %d %s", rec.Code, rec.Body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still held at shutdown")
	}
	// Another run of the server never answers the same mark.
	waitHolds(t, a, 0)
	a.holds = newActivityHolds()
	if got := holdMarkOf(t, holdRequest(a, q)); got == mark {
		t.Error("the mark outlives the server")
	}
}

// A held request does not keep the server from stopping.
func TestActivityHoldServerStops(t *testing.T) {
	// Longer than the server's own shutdown budget: only the hold's end
	// lets it stop sooner.
	var stopped time.Time
	got := make(chan int, 2)
	t.Run("server", func(t *testing.T) {
		dir, port := socketTestServerOver(t, newAgentsFake(t, lines(0, 1)), nil)
		client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true,
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				return net.Dial("unix", filepath.Join(dir, strconv.Itoa(port)+".sock"))
			}}}
		get := func(mark string) (int, string) {
			resp, err := client.Get("http://" + localSocketHost + activityHoldRoute + "?ms=20000&mark=" + mark)
			if err != nil {
				return 0, ""
			}
			defer resp.Body.Close()
			var a activityHoldAnswer
			json.NewDecoder(resp.Body).Decode(&a)
			return resp.StatusCode, a.Mark
		}
		// The first read of the backend may still change the mark once.
		_, mark := get("")
		go func() {
			for {
				code, next := get(mark)
				if code != http.StatusOK {
					got <- code
					return
				}
				mark = next
			}
		}()
		time.Sleep(300 * time.Millisecond)
		select {
		case code := <-got:
			t.Fatalf("not held: %d", code)
		default:
		}
		stopped = time.Now()
	})
	if d := time.Since(stopped); d > shutdownTimeout/2 {
		t.Errorf("the server took %v to stop", d)
	}
	if code := <-got; code != http.StatusServiceUnavailable {
		t.Errorf("answer at shutdown: %d", code)
	}
}

// Only the CLI's local socket has the route, only for GET, with bounds.
func TestActivityHoldRefusals(t *testing.T) {
	a, _, _ := holdAPI(t)
	get := httptest.NewRequest("GET", activityHoldRoute+"?ms=0", nil)
	for name, c := range map[string]struct {
		req  *http.Request
		code int
	}{
		"over TCP":       {get.Clone(context.Background()), http.StatusNotFound},
		"on the bridge":  {onBridge(get.Clone(context.Background())), http.StatusNotFound},
		"on the desktop": {onDesktop(get.Clone(context.Background())), http.StatusNotFound},
		"POST":           {onLocalSocket(httptest.NewRequest("POST", activityHoldRoute+"?ms=0", nil)), http.StatusMethodNotAllowed},
		"no ms":          {onLocalSocket(httptest.NewRequest("GET", activityHoldRoute, nil)), http.StatusBadRequest},
		"negative ms":    {onLocalSocket(httptest.NewRequest("GET", activityHoldRoute+"?ms=-1", nil)), http.StatusBadRequest},
		"too many names": {onLocalSocket(httptest.NewRequest("GET", activityHoldRoute+"?"+url.Values{"ms": {"0"}, "job": slices.Repeat([]string{"x"}, activityHoldNames+1)}.Encode(), nil)), http.StatusBadRequest},
	} {
		rec := httptest.NewRecorder()
		a.handleActivityHold(rec, c.req)
		if rec.Code != c.code {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.code)
		}
	}
}

// A dialog's name: what it shows, the question held for Claude Code's hook,
// a request of OpenCode's, and nothing where no screen can be read.
func TestDialogMark(t *testing.T) {
	a, f, _ := holdAPI(t)
	f.setScreen(fixtureScreen(t, "2.1.286-permission-bash"))
	shown := a.dialogMark("%2")
	settle()
	f.setScreen("")
	if none := a.dialogMark("%2"); none == shown || strings.HasPrefix(shown, "|") {
		t.Errorf("dialog %q, none %q", shown, none)
	}
	input := json.RawMessage(`{"questions":[{"question":"Which?","header":"H","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"multiSelect":false}]}`)
	qs, ok := claudeQuestionsOf(input)
	if !ok {
		t.Fatal("no question")
	}
	before := a.dialogMark("%2")
	if _, err := a.claudeHook.add("%2", f.session.ID, input, qs); err != nil {
		t.Fatal(err)
	}
	if held := a.dialogMark("%2"); held == before {
		t.Error("a held question changes nothing")
	}
	settle()
	f.mu.Lock()
	f.found = false
	f.mu.Unlock()
	if got := a.dialogMark("%2"); got != "unread" {
		t.Errorf("no session: %q", got)
	}
	if got := newAgentAPI(&fakeMux{}).dialogMark("%2"); got != "" {
		t.Errorf("a backend without screens: %q", got)
	}
}

// OpenCode's dialog is named by its request, never read off the screen.
func TestDialogMarkOpencode(t *testing.T) {
	oc := newFakeOpencode(t)
	a, f, _ := holdAPI(t)
	f.session = AgentSession{Agent: "opencode", ID: "ses_in5", Status: "blocked", Target: "%2"}
	if got := a.dialogMark("%2"); got != "" {
		t.Errorf("no request: %q", got)
	}
	oc.set(func() {
		oc.permissions["ses_in5"] = json.RawMessage(`{"data":[{"id":"per_1","sessionID":"ses_in5","action":"shell","resources":["ls"]}]}`)
	})
	if got := a.dialogMark("%2"); got != "per:per_1" {
		t.Errorf("a request: %q", got)
	}
	captureLogs(t)
	oc.set(func() { oc.permissions["ses_in5"] = json.RawMessage(`{"nope":`) })
	if got := a.dialogMark("%2"); got != "unread" {
		t.Errorf("an answer that cannot be read: %q", got)
	}
}

// noScreen is an agentsFake whose screens cannot be read.
type noScreen struct{ *agentsFake }

func (noScreen) Capture(context.Context, string) (string, error) { return "", errors.New("no pane") }

func TestDialogMarkNoScreen(t *testing.T) {
	if got := newAgentAPI(noScreen{newAgentsFake(t, "")}).dialogMark("%2"); got != "unread" {
		t.Errorf("no screen: %q", got)
	}
}

// A hold let go before the loop's next read costs no read.
func TestActivityFollowerHoldLetGo(t *testing.T) {
	a, _, reads := holdAPI(t)
	release, ok := a.follower.hold(1)
	if !ok {
		t.Fatal("not held")
	}
	if _, ok := a.follower.hold(1); ok {
		t.Error("held past the most")
	}
	release()
	before := reads.Load()
	if a.follower.step() || reads.Load() != before {
		t.Errorf("%d reads with nothing to follow", reads.Load()-before)
	}
}

// slowScreen is an agentsFake whose screens, once slow, are read only when
// gate is closed.
type slowScreen struct {
	*agentsFake
	slow *atomic.Bool
	gate chan struct{}
}

func (m slowScreen) Capture(ctx context.Context, id string) (string, error) {
	if m.slow.Load() {
		<-m.gate
	}
	return m.agentsFake.Capture(ctx, id)
}

// A backend that keeps a mark's read keeps neither the request past its end
// nor the server's stop, only the slot, so such reads are bounded.
func TestActivityHoldSlowRead(t *testing.T) {
	m := slowScreen{newAgentsFake(t, tsLine(0, "2026-11-23T09:00:00.000Z", "hello")), &atomic.Bool{}, make(chan struct{})}
	a := newAgentAPI(m)
	a.follower.every = 5 * time.Millisecond
	snap, _ := m.Snapshot(context.Background())
	a.activity.observe(a.activity.begin(), snap)
	settle()
	m.slow.Store(true)
	ask := func(ctx context.Context, ms, mark string) (*httptest.ResponseRecorder, time.Duration) {
		start := time.Now()
		rec := httptest.NewRecorder()
		q := url.Values{"ms": {ms}, "mark": {mark}, "pane": {"%1", "%2"}}
		a.handleActivityHold(rec, onLocalSocket(httptest.NewRequest("GET", activityHoldRoute+"?"+q.Encode(), nil)).WithContext(
			mergeDone(onLocalSocket(httptest.NewRequest("GET", "/", nil)).Context(), ctx)))
		return rec, time.Since(start)
	}
	for _, mark := range []string{"", "m1"} {
		rec, took := ask(t.Context(), "50", mark)
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"mark":"`+mark+`"}` || took > 2*time.Second {
			t.Errorf("at the limit with mark %q: %d %s after %v", mark, rec.Code, rec.Body, took)
		}
	}
	gone, leave := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, leave)
	if _, took := ask(gone, "20000", ""); took > 2*time.Second {
		t.Errorf("the client left, and the request took %v more", took)
	}
	for range activityHoldsMost - 4 {
		ask(t.Context(), "1", "")
	}
	time.AfterFunc(50*time.Millisecond, a.holds.close)
	if rec, took := ask(t.Context(), "20000", ""); rec.Code != http.StatusServiceUnavailable || took > 2*time.Second {
		t.Errorf("at the server's stop: %d after %v", rec.Code, took)
	}
	waitHolds(t, a, activityHoldsMost)
	if rec, _ := ask(t.Context(), "1", ""); rec.Code != http.StatusTooManyRequests {
		t.Errorf("one read too many: %d %s", rec.Code, rec.Body)
	}
	close(m.gate)
	waitHolds(t, a, 0)
	a.holds = newActivityHolds()
	if rec, _ := ask(t.Context(), "5000", ""); rec.Code != http.StatusOK || holdMarkOf(t, rec) == "" {
		t.Errorf("once it answers: %d %s", rec.Code, rec.Body)
	}
}
