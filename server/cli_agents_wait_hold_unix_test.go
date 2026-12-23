//go:build !windows

package main

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// countRoute counts the requests s answers on route.
func countRoute(s *scripted, route string, h http.HandlerFunc) *atomic.Int64 {
	var n atomic.Int64
	s.set(route, func(w http.ResponseWriter, r *http.Request) { n.Add(1); h(w, r) })
	return &n
}

// holdUntil is a hold route that holds each request with its mark until
// change is closed, then answers another mark.
func holdUntil(change <-chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("mark") != "m1" {
			mark := "m1"
			select {
			case <-change:
				mark = "m2"
			default:
			}
			jsonOK(w, activityHoldAnswer{mark})
			return
		}
		ms, _ := time.ParseDuration(r.URL.Query().Get("ms") + "ms")
		select {
		case <-change:
			jsonOK(w, activityHoldAnswer{"m2"})
		case <-time.After(ms):
			jsonOK(w, activityHoldAnswer{"m1"})
		case <-r.Context().Done():
		}
	}
}

func workingJob(id, self string) jobView {
	return mineJob(id, "UI", "active", self, "w1:pB", jobLive{Status: "working"})
}

// While the server holds the pause, a wait polls nothing; a server that does
// not know the route is polled as before, and asked only once.
func TestWaitHeldPollsNothing(t *testing.T) {
	for name, args := range map[string][]string{"pane": {"wait", "w1:pB@0"}, "job": {"wait", "--job", "j1"}, "mine": {"wait", "--mine"}} {
		for _, old := range []bool{false, true} {
			t.Run(name+map[bool]string{true: " on an older server"}[old], func(t *testing.T) {
				tc, s, jobs, self := mineCLI(t)
				agentsWaitGrace = 40 * time.Millisecond
				snap := Snapshot{Backend: "herdr", Groups: []Group{{ID: "w1", Name: "w", Tabs: []Tab{
					{ID: "w1:t1", Name: "orch", Panes: []Pane{{ID: "w1:pO", Agent: &AgentInfo{Name: "claude", Status: "idle"}}}},
					{ID: "w1:t3", Name: "b", Panes: []Pane{{ID: "w1:pB", Agent: &AgentInfo{Name: "claude", Status: "working"}}}},
				}}}}
				jobs(workingJob("j1", self))
				s.set("GET /api/mux/activity", jsonAnswer(activityPage{}))
				polls := countRoute(s, "GET /api/mux/snapshot", jsonAnswer(snap))
				hold := holdUntil(nil)
				if old {
					hold = answer(http.StatusNotFound, `{"error":"not found"}`)
				}
				holds := countRoute(s, "GET "+activityHoldRoute, hold)
				err := tc.dispatch("agents", append(args, "--timeout", "1s"))
				if exitCode(err) != agentsExitTimeout {
					t.Fatalf("exit %v: %s%s", err, tc.stdout, tc.stderr)
				}
				switch n := polls.Load(); {
				case old && (n < 15 || holds.Load() != 1):
					t.Errorf("%d polls, %d holds: an older server is polled at every step, and asked once", n, holds.Load())
				case !old && n > 8:
					t.Errorf("%d polls while nothing changed", n)
				}
			})
		}
	}
}

// A change lets the wait go at once, and a wait held longer than the grace
// still gives an agent the whole grace once it stops working.
func TestWaitHeldThenIdle(t *testing.T) {
	tc, s, jobs, self := mineCLI(t)
	agentsWaitGrace = 300 * time.Millisecond
	jobs(workingJob("j1", self))
	change := make(chan struct{})
	countRoute(s, "GET "+activityHoldRoute, holdUntil(change))
	var changed time.Time
	go func() {
		time.Sleep(700 * time.Millisecond)
		jobs(mineJob("j1", "UI", "active", self, "w1:pB", jobLive{Status: "idle"}))
		changed = time.Now()
		close(change)
	}()
	code, out := waitMine(t, tc, "--timeout", "10s")
	took := time.Since(changed)
	if code != agentsExitIdle || took < agentsWaitGrace-2*agentsWaitEvery || took > 5*time.Second {
		t.Errorf("exit %d %v after the turn: %s", code, took, out)
	}
}

// A pane's turn that ends while the pause is held is reported, by the real
// server, long before the pause would end; the next grace runs from there.
func TestWaitHeldPaneOnServer(t *testing.T) {
	shortWait(t)
	most := agentsHoldMost
	agentsHoldMost = time.Minute
	t.Cleanup(func() { agentsHoldMost = most })
	tc, f := agentsTest(t, lines(0, 1))
	for _, c := range []struct {
		to   string
		exit int
		text string
	}{{"idle", 0, "web/ui (%2) is done"}, {"blocked", agentsExitDialog, "web/ui (%2) waits on a dialog"}, {"", agentsExitGone, "web/ui (%2) no longer runs an agent"}} {
		f.setStatus("%2", "working")
		tc.stdout.Reset()
		go func() { time.Sleep(600 * time.Millisecond); f.setStatus("%2", c.to) }()
		start := time.Now()
		err := tc.dispatch("agents", []string{"wait", "%2"})
		if exitCode(err) != c.exit || !strings.Contains(tc.stdout.String(), c.text) || time.Since(start) > 10*time.Second {
			t.Errorf("to %q: %v after %v: %s", c.to, err, time.Since(start), tc.stdout)
		}
	}
}

// Many waits at once each report their own end, and none twice.
func TestWaitHeldSeveral(t *testing.T) {
	shortWait(t)
	tc, f := agentsTest(t, lines(0, 1))
	port, err := tc.agentsPort()
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	outs := make([]string, activityHoldsMost+4)
	for i := range outs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cc := *tc.cli
			var out strings.Builder
			cc.out = &out
			cc.agentsWait([]string{"%2", "--timeout", "20s"})
			outs[i] = out.String()
		}()
	}
	time.Sleep(700 * time.Millisecond)
	// Past the most held, other requests are still answered.
	if _, err := tc.agentsSnapshot(port); err != nil {
		t.Errorf("a read beside the waits: %v", err)
	}
	f.setStatus("%2", "idle")
	wg.Wait()
	for i, out := range outs {
		if strings.Count(out, "is done") != 1 {
			t.Errorf("wait %d: %s", i, out)
		}
	}
}

// waitNextPoll keeps the distance between polls whatever the server says,
// starts again without a mark after a poll that failed, and asks nothing for
// a machine, a short pause or too many names.
func TestWaitNextPoll(t *testing.T) {
	tc, s := scriptedCLI(t)
	shortWait(t)
	var marks []string
	reply := answer(http.StatusOK, `{"mark":"m9"}`)
	s.set("GET "+activityHoldRoute, func(w http.ResponseWriter, r *http.Request) {
		marks = append(marks, r.URL.Query().Get("mark"))
		reply(w, r)
	})
	far := func() time.Time { return time.Now().Add(time.Hour) }
	var h waitHold
	pause := func(polled bool, until time.Time, what url.Values) {
		t.Helper()
		start := time.Now()
		if !tc.waitNextPoll(scriptedPort, &h, polled, until, what) {
			t.Error("stopped alone")
		}
		if d := time.Since(start); d < agentsWaitEvery {
			t.Errorf("polls %v apart", d)
		}
	}
	pause(true, far(), nil)
	pause(true, far(), nil)
	if strings.Join(marks, ",") != ",m9" {
		t.Errorf("marks %q", marks)
	}
	pause(false, far(), nil)
	pause(true, time.Now().Add(agentsWaitEvery/2), nil)
	pause(true, far(), url.Values{"job": make([]string, activityHoldNames+1)})
	tc.machine.id = multiMachine
	pause(true, far(), nil)
	tc.machine.id = ""
	if len(marks) != 2 || h.mark != "" {
		t.Errorf("asked %q, mark %q", marks, h.mark)
	}
	// Refused, unreadable or unanswered: no mark, asked again next time.
	for _, bad := range []http.HandlerFunc{answer(http.StatusTooManyRequests, `{"error":"too many held waits"}`), answer(http.StatusOK, "nope"), hangUp} {
		h.mark, reply = "m1", bad
		pause(true, far(), nil)
		if h.mark != "" || h.off {
			t.Errorf("after a failure: %+v", h)
		}
	}
}

// Another part that ends the wait, or every part idle, ends a held pause.
func TestWaitHeldPartEnds(t *testing.T) {
	tc, s := scriptedCLI(t)
	shortWait(t)
	s.set("GET "+activityHoldRoute, holdUntil(nil))
	for name, c := range map[string]struct {
		idle bool
		end  func(d *waitDispatch)
		on   bool
	}{
		"stop": {false, func(d *waitDispatch) { d.mu.Lock(); d.halt(); d.mu.Unlock() }, false},
		"wake": {true, func(d *waitDispatch) { close(d.wake) }, true},
	} {
		d := &waitDispatch{stop: make(chan struct{}), wake: make(chan struct{}), changed: make(chan struct{}, 1)}
		cc := *tc.cli
		cc.waitCtl = &waitControl{d: d, p: &waitPart{idle: c.idle}}
		go func() { time.Sleep(100 * time.Millisecond); c.end(d) }()
		start := time.Now()
		on := cc.waitNextPoll(scriptedPort, &waitHold{mark: "m1"}, true, time.Now().Add(time.Hour), nil)
		if took := time.Since(start); on != c.on || took < 50*time.Millisecond || took > 5*time.Second {
			t.Errorf("%s: %v after %v", name, on, took)
		}
	}
}

// The busy time a pause leaves never goes back.
func TestBusyUntil(t *testing.T) {
	now := time.Now()
	if got := busyUntil(now); !got.Equal(now) {
		t.Errorf("a short pause moved it to %v", got)
	}
	if got := busyUntil(now.Add(-time.Hour)); time.Since(got) > agentsWaitEvery+time.Second {
		t.Errorf("a long pause left it %v ago", time.Since(got))
	}
}

// A server that stalls keeps the pause no longer than the time it is for.
func TestWaitHeldStalls(t *testing.T) {
	tc, s := scriptedCLI(t)
	shortWait(t)
	s.set("GET "+activityHoldRoute, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	h := waitHold{mark: "m1"}
	start := time.Now()
	on := tc.waitNextPoll(scriptedPort, &h, true, start.Add(300*time.Millisecond), nil)
	if took := time.Since(start); !on || h.mark != "" || took < 300*time.Millisecond || took > 3*time.Second {
		t.Errorf("%t, mark %q after %v", on, h.mark, took)
	}
}
