package core

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func pendingFor(reason string) pendingWork { return pendingWork{Pending: true, Reason: reason} }

// The gap between two jobs: one hold from the first agent to the second, and
// the bound counted again from the second. The server is never asked while
// an agent works.
func TestAwakePendingBridgesGap(t *testing.T) {
	r := newAwakeRig(t)
	r.working = 1
	r.check(t, AwakeHolding, 1, 0)
	if r.asked != 0 {
		t.Fatal("asked while an agent works")
	}
	r.working, r.pending = 0, pendingFor("job")
	for range 3 {
		r.now = r.now.Add(19 * time.Minute)
		r.check(t, AwakeHoldingPending, 1, 0)
	}
	if st := r.w.State(); st.Working != 0 || !st.Holding || r.asked != 3 {
		t.Fatalf("%+v, asked %d", st, r.asked)
	}
	r.now = r.now.Add(time.Minute)
	r.working = 1
	r.check(t, AwakeHolding, 1, 0)
	if r.asked != 3 {
		t.Fatal("asked while an agent works")
	}
	r.working = 0
	r.now = r.now.Add(59 * time.Minute)
	r.check(t, AwakeHoldingPending, 1, 0)
	r.now = r.now.Add(time.Minute)
	r.check(t, AwakeNoAgents, 1, 1)
	// Past the last bound the server is not asked any more.
	r.now = r.now.Add(5 * time.Minute)
	asked := r.asked
	r.check(t, AwakeNoAgents, 1, 1)
	if r.asked != asked {
		t.Fatal("asked past the bound")
	}
}

// How long each kind of work holds after the last agent worked.
func TestAwakePendingBounds(t *testing.T) {
	min := func(n int) time.Duration { return time.Duration(n) * time.Minute }
	for name, c := range map[string]struct {
		p     pendingWork
		until time.Duration // of p, after the last agent worked
		holds time.Duration // the last minute it holds
	}{
		"nothing":                 {pendingWork{}, 0, -1},
		"a job":                   {pendingFor("job"), 0, min(59)},
		"a command that goes on":  {pendingFor("background"), 0, min(59)},
		"a check":                 {pendingFor("check"), min(64), min(59)},
		"a wakeup at 61 minutes":  {pendingFor("wakeup"), min(63), min(62)},
		"a wakeup too far":        {pendingFor("wakeup"), min(600), min(64)},
		"a job, a wakeup at 61":   {pendingFor("job"), min(63), min(62)},
		"a kind not known yet":    {pendingFor("other"), 0, min(59)},
		"a reason but no pending": {pendingWork{Reason: "job"}, min(30), -1},
	} {
		t.Run(name, func(t *testing.T) {
			r := newAwakeRig(t)
			from := r.now
			r.working = 1
			r.check(t, AwakeHolding, 1, 0)
			r.working, r.pending = 0, c.p
			if c.until > 0 {
				r.pending.Until = from.Add(c.until)
			}
			if c.holds >= 0 {
				r.now = from.Add(c.holds)
				r.check(t, AwakeHoldingPending, 1, 0)
			}
			r.now = from.Add(c.holds + time.Minute)
			r.check(t, AwakeNoAgents, 1, 1)
		})
	}
}

// An agent that set a wakeup in 41 minutes: held until it works again.
func TestAwakePendingWakeup(t *testing.T) {
	r := newAwakeRig(t)
	from := r.now
	r.working = 1
	r.check(t, AwakeHolding, 1, 0)
	r.working, r.pending = 0, pendingFor("wakeup")
	r.pending.Until = from.Add(46 * time.Minute)
	for m := 1; m <= 41; m += 10 {
		r.now = from.Add(time.Duration(m) * time.Minute)
		r.check(t, AwakeHoldingPending, 1, 0)
	}
	r.working = 1
	r.check(t, AwakeHolding, 1, 0)
	// It is done, and set nothing: let go at once.
	r.working, r.pending = 0, pendingWork{}
	r.check(t, AwakeNoAgents, 1, 1)
}

// With no agent seen working since the app started, only a job holds,
// counted from the start.
func TestAwakePendingBeforeAnyAgent(t *testing.T) {
	for _, reason := range []string{"check", "wakeup", "background"} {
		r := newAwakeRig(t)
		r.pending = pendingFor(reason)
		r.pending.Until = r.now.Add(time.Hour)
		r.check(t, AwakeNoAgents, 0, 0)
	}
	r := newAwakeRig(t)
	r.pending = pendingFor("job")
	r.check(t, AwakeHoldingPending, 1, 0)
	r.now = r.now.Add(awakePendingMost)
	r.check(t, AwakeNoAgents, 1, 1)
}

// What lets go at once still does with work pending: the battery, the
// setting, a server that cannot be reached, another target, quitting.
func TestAwakePendingLetsGo(t *testing.T) {
	held := func(t *testing.T) *awakeRig {
		t.Helper()
		r := newAwakeRig(t)
		r.working = 1
		r.check(t, AwakeHolding, 1, 0)
		r.working, r.pending = 0, pendingFor("background")
		r.check(t, AwakeHoldingPending, 1, 0)
		return r
	}
	t.Run("battery", func(t *testing.T) {
		r := held(t)
		r.power.on.Store(true)
		r.power.known.Store(true)
		asked := r.asked
		r.check(t, AwakeBattery, 1, 1)
		if r.asked != asked {
			t.Fatal("asked on battery")
		}
	})
	t.Run("off", func(t *testing.T) {
		r := held(t)
		r.settings.WhileWorking = boolp(false)
		asked := r.asked
		r.check(t, AwakeOff, 1, 1)
		if r.asked != asked {
			t.Fatal("asked while off")
		}
	})
	t.Run("unreachable", func(t *testing.T) {
		r := held(t)
		r.readOK = false
		r.check(t, AwakeUnreachable, 1, 1)
		// Back within the bound: the same span goes on.
		r.readOK = true
		r.w.Reset()
		r.check(t, AwakeHoldingPending, 2, 1)
	})
	t.Run("another target", func(t *testing.T) {
		r := held(t)
		r.w.Reset()
		if _, rel, on := r.blocker.counts(); rel != 1 || on {
			t.Fatal("held for another target")
		}
		r.backend = &Backend{Target: WSLTarget("Ubuntu")}
		r.check(t, AwakeNoAgents, 1, 1)
	})
	t.Run("quit", func(t *testing.T) {
		r := held(t)
		r.w.Stop()
		if _, rel, on := r.blocker.counts(); rel != 1 || on {
			t.Fatal("held after quitting")
		}
	})
	t.Run("a clock set back", func(t *testing.T) {
		r := held(t)
		r.now = r.now.Add(-time.Hour)
		r.check(t, AwakeNoAgents, 1, 1)
	})
}

// The log tells each turn from agents to pending work and why it ended, with
// fixed names only.
func TestAwakePendingLog(t *testing.T) {
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prev) })
	r := newAwakeRig(t)
	r.working = 1
	r.check(t, AwakeHolding, 1, 0)
	r.working, r.pending = 0, pendingFor("job")
	r.check(t, AwakeHoldingPending, 1, 0)
	r.check(t, AwakeHoldingPending, 1, 0)
	r.working = 1
	r.check(t, AwakeHolding, 1, 0)
	r.working, r.pending = 0, pendingFor("a/secret name")
	r.check(t, AwakeHoldingPending, 1, 0)
	r.now = r.now.Add(awakePendingMost)
	r.check(t, AwakeNoAgents, 1, 1)
	var got []string
	for line := range strings.Lines(logs.String()) {
		_, msg, _ := strings.Cut(strings.TrimSpace(line), "awake: ")
		got = append(got, msg)
	}
	want := []string{
		"holding (1 working, on battery false)",
		"holding (pending job, on battery false)",
		"holding (1 working, on battery false)",
		"holding (pending other, on battery false)",
		"let go (limit)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("logged:\n%s", logs.String())
	}
}

func TestPendingName(t *testing.T) {
	for _, reason := range []string{"job", "check", "wakeup", "background"} {
		if got := pendingFor(reason).name(); got != reason {
			t.Errorf("%s: %s", reason, got)
		}
	}
}

// A server that gives no answer keeps a hold there is once; the second ask
// in a row without one lets go. It never starts a hold, nor passes a bound.
func TestAwakePendingUnanswered(t *testing.T) {
	type step struct {
		after   time.Duration // since the last step
		working int
		silent  bool
		p       pendingWork
		want    string
	}
	work := step{working: 1, want: AwakeHolding}
	silent := func(after time.Duration, want string) step {
		return step{after: after, silent: true, want: want}
	}
	job := step{p: pendingFor("job"), want: AwakeHoldingPending}
	wakeup := step{p: pendingWork{true, "wakeup", time.Date(2026, 12, 13, 2, 3, 0, 0, time.UTC)}, want: AwakeHoldingPending}
	const tick = awakeInterval
	for name, c := range map[string]struct {
		steps []step
		end   string // the last line logged
	}{
		"right after an agent worked":     {[]step{work, silent(tick, AwakeHoldingPending)}, "holding (pending unanswered, on battery false)"},
		"twice after an agent worked":     {[]step{work, silent(tick, AwakeHoldingPending), silent(tick, AwakeNoAgents)}, "let go (unanswered)"},
		"while held for a job":            {[]step{work, job, silent(tick, AwakeHoldingPending)}, "holding (pending job, on battery false)"},
		"twice while held for a job":      {[]step{work, job, silent(tick, AwakeHoldingPending), silent(tick, AwakeNoAgents)}, "let go (unanswered)"},
		"an answer counts anew":           {[]step{work, silent(tick, AwakeHoldingPending), job, silent(tick, AwakeHoldingPending), silent(tick, AwakeNoAgents)}, "let go (unanswered)"},
		"an agent counts anew":            {[]step{work, silent(tick, AwakeHoldingPending), work, silent(tick, AwakeHoldingPending)}, "holding (pending unanswered, on battery false)"},
		"then nothing is pending":         {[]step{work, silent(tick, AwakeHoldingPending), {want: AwakeNoAgents}}, "let go (noAgents)"},
		"nothing pending lets go at once": {[]step{work, {want: AwakeNoAgents}}, "let go (noAgents)"},
		"not held, nothing starts":        {[]step{silent(0, AwakeNoAgents), silent(tick, AwakeNoAgents)}, ""},
		"let go, nothing starts again":    {[]step{work, {want: AwakeNoAgents}, silent(tick, AwakeNoAgents)}, "let go (noAgents)"},
		"held for a job, no agent yet":    {[]step{job, silent(tick, AwakeHoldingPending), silent(tick, AwakeNoAgents)}, "let go (unanswered)"},
		"a job, at 60 minutes":            {[]step{work, job, silent(awakePendingMost, AwakeNoAgents)}, "let go (limit)"},
		"an agent, at 60 minutes":         {[]step{work, silent(awakePendingMost, AwakeNoAgents)}, "let go (limit)"},
		"a wakeup, at 62 minutes":         {[]step{work, wakeup, silent(62*time.Minute, AwakeHoldingPending)}, "holding (pending wakeup, on battery false)"},
		"a wakeup, past its time":         {[]step{work, wakeup, silent(63*time.Minute, AwakeNoAgents)}, "let go (limit)"},
	} {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			prev := log.Writer()
			log.SetOutput(&logs)
			t.Cleanup(func() { log.SetOutput(prev) })
			r := newAwakeRig(t)
			for i, s := range c.steps {
				r.now = r.now.Add(s.after)
				r.working, r.silent, r.pending = s.working, s.silent, s.p
				r.w.check(context.Background())
				_, _, held := r.blocker.counts()
				if st := r.w.State(); st.Reason != s.want || held != (s.want != AwakeNoAgents) || st.Holding != held {
					t.Fatalf("step %d: %+v, held %v, want %s", i, st, held, s.want)
				}
			}
			lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
			if _, last, _ := strings.Cut(lines[len(lines)-1], "awake: "); last != c.end {
				t.Errorf("logged last %q, want %q", last, c.end)
			}
		})
	}
}

// What lets go at once does so with a server that gives no answer too, and a
// hold let go while it was asked is not taken again.
func TestAwakePendingUnansweredLetsGo(t *testing.T) {
	for name, c := range map[string]struct {
		op   func(r *awakeRig)
		want string
	}{
		"battery": {func(r *awakeRig) {
			r.power.on.Store(true)
			r.power.known.Store(true)
		}, AwakeBattery},
		"off":                        {func(r *awakeRig) { r.settings.WhileWorking = boolp(false) }, AwakeOff},
		"unreachable":                {func(r *awakeRig) { r.readOK = false }, AwakeUnreachable},
		"another target":             {func(r *awakeRig) { r.w.Reset(); r.backend = &Backend{Target: WSLTarget("Ubuntu")} }, AwakeNoAgents},
		"another target while asked": {func(r *awakeRig) { r.onAsk = r.w.Reset }, AwakeNoAgents},
	} {
		t.Run(name, func(t *testing.T) {
			r := newAwakeRig(t)
			r.working = 1
			r.check(t, AwakeHolding, 1, 0)
			r.working, r.silent = 0, true
			c.op(r)
			r.check(t, c.want, 1, 1)
		})
	}
	t.Run("quit while asked", func(t *testing.T) {
		r := newAwakeRig(t)
		r.working = 1
		r.check(t, AwakeHolding, 1, 0)
		r.working, r.silent, r.onAsk = 0, true, r.w.Stop
		r.w.check(context.Background())
		if h, rel, held := r.blocker.counts(); h != 1 || rel != 1 || held {
			t.Fatalf("%d holds, %d releases, held %v", h, rel, held)
		}
	})
}

// A server that answers, one without the route (an older one) and one that
// refuses say what is pending; one that fails, sends something else, takes
// too long or cannot be reached gives no answer.
func TestReadPending(t *testing.T) {
	until := time.Date(2026, 12, 13, 1, 46, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		code int
		body string
		want pendingWork
		ok   bool
	}{
		"a wakeup":    {200, `{"pending":true,"reason":"wakeup","until":"2026-12-13T01:46:00Z","more":1}`, pendingWork{true, "wakeup", until}, true},
		"a job":       {200, `{"pending":true,"reason":"job"}`, pendingFor("job"), true},
		"nothing":     {200, `{"pending":false}`, pendingWork{}, true},
		"no route":    {404, `404 page not found`, pendingWork{}, true},
		"view only":   {403, `{"error":"no","pending":true,"reason":"job"}`, pendingWork{}, true},
		"broken":      {200, `{"pending":true,"reason":"job","until":"soon"}`, pendingWork{}, false},
		"another":     {200, `[]`, pendingWork{}, false},
		"far too big": {200, `{"pending":true,"reason":"job","x":"` + strings.Repeat("x", pendingMostBytes) + `"}`, pendingWork{}, false},
		"no service":  {503, `{"error":"no"}`, pendingWork{}, false},
		"it fails":    {500, `{"pending":true,"reason":"job"}`, pendingWork{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			var asked string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked = r.Method + " " + r.URL.Path
				w.WriteHeader(c.code)
				_, _ = io.WriteString(w, c.body)
			}))
			defer srv.Close()
			b := newFakeBackend(t, "fail")
			b.transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
			}
			if got, ok := readPending(context.Background(), b); ok != c.ok || !got.Until.Equal(c.want.Until) || got.Pending != c.want.Pending || got.Reason != c.want.Reason {
				t.Errorf("%+v %v, want %+v %v", got, ok, c.want, c.ok)
			}
			if asked != "GET /api/mux/pending-work" {
				t.Errorf("asked %q", asked)
			}
		})
	}
	if got, ok := readPending(context.Background(), newFakeBackend(t, "fail")); ok || got.Pending {
		t.Errorf("unreachable: %+v %v", got, ok)
	}
	// Too slow: the ask's time is over before the answer.
	late, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer slow.Close()
	b := newFakeBackend(t, "fail")
	b.transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", slow.Listener.Addr().String())
	}
	if got, ok := readPending(late, b); ok || got.Pending {
		t.Errorf("too slow: %+v %v", got, ok)
	}
}
