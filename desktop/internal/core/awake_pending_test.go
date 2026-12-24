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

// A server that answers, one without the route (an older one), one that
// refuses, one that answers something else and one that cannot be reached.
func TestReadPending(t *testing.T) {
	until := time.Date(2026, 12, 13, 1, 46, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		code int
		body string
		want pendingWork
	}{
		"a wakeup":    {200, `{"pending":true,"reason":"wakeup","until":"2026-12-13T01:46:00Z","more":1}`, pendingWork{true, "wakeup", until}},
		"a job":       {200, `{"pending":true,"reason":"job"}`, pendingFor("job")},
		"nothing":     {200, `{"pending":false}`, pendingWork{}},
		"no route":    {404, `404 page not found`, pendingWork{}},
		"view only":   {403, `{"error":"no","pending":true,"reason":"job"}`, pendingWork{}},
		"broken":      {200, `{"pending":true,"reason":"job","until":"soon"}`, pendingWork{}},
		"another":     {200, `[]`, pendingWork{}},
		"far too big": {200, `{"pending":true,"reason":"job","x":"` + strings.Repeat("x", pendingMostBytes) + `"}`, pendingWork{}},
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
			if got := readPending(context.Background(), b); !got.Until.Equal(c.want.Until) || got.Pending != c.want.Pending || got.Reason != c.want.Reason {
				t.Errorf("%+v, want %+v", got, c.want)
			}
			if asked != "GET /api/mux/pending-work" {
				t.Errorf("asked %q", asked)
			}
		})
	}
	if got := readPending(context.Background(), newFakeBackend(t, "fail")); got.Pending {
		t.Errorf("unreachable: %+v", got)
	}
}
