package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// A wait on this server asks it to hold the time between two polls
// (activityHoldRoute): the next poll comes once something the wait reads may
// have changed, never sooner than agentsWaitEvery after the last one, and at
// the latest after agentsHoldMost. What ends a wait is still told by its
// polls alone. A server that does not know the route, one that holds too
// many already, one that does not answer and a machine reached through this
// server are polled every agentsWaitEvery.

// agentsHoldMost is the longest one pause is held.
var agentsHoldMost = 20 * time.Second

// waitHold is what one wait keeps between its pauses.
type waitHold struct {
	// mark names what the server had before the last poll.
	mark string
	// off: the server does not know the route.
	off bool
}

// waitNextPoll pauses until the next poll, at the latest at until when that
// is further than agentsWaitEvery; false when another part ended the wait.
// polled: the last poll read everything, so nothing it missed is behind the
// mark. what names what the wait waits on (activityHoldRoute's query).
func (c *cli) waitNextPoll(port int, h *waitHold, polled bool, until time.Time, what url.Values) bool {
	start := time.Now()
	most := min(agentsHoldMost, time.Until(until))
	if !polled {
		h.mark = ""
	}
	if h.off || !polled || c.machine.id != "" || most <= agentsWaitEvery || len(what["pane"])+len(what["job"]) > activityHoldNames {
		return c.waitPause()
	}
	// A server that stalls keeps the wait no longer than until.
	ctx, cancel := context.WithDeadline(context.Background(), until)
	defer cancel()
	if w := c.waitCtl; w != nil {
		stop, wake := w.ends()
		go func() {
			select {
			case <-stop:
			case <-wake:
			case <-ctx.Done():
			}
			cancel()
		}()
	}
	c.askHold(ctx, port, h, most, what)
	// Whatever it answered, and however soon, polls keep their distance.
	return c.waitPauseFor(agentsWaitEvery - time.Since(start))
}

// askHold asks the server to hold the pause for at most most, and keeps the
// mark it answers. Any failure leaves no mark: the next poll finds out.
func (c *cli) askHold(ctx context.Context, port int, h *waitHold, most time.Duration, what url.Values) {
	q := url.Values{"ms": {strconv.FormatInt(most.Milliseconds()+1, 10)}, "mark": {h.mark}}
	for k, v := range what {
		q[k] = v
	}
	h.mark = ""
	resp, out := c.socketRequestUntil(ctx, port, http.MethodGet, activityHoldRoute+"?"+q.Encode(), nil, most+agentsReadTimeout)
	if out != socketAnswered {
		return
	}
	defer resp.Body.Close()
	var a activityHoldAnswer
	switch resp.StatusCode {
	case http.StatusOK:
		if json.NewDecoder(resp.Body).Decode(&a) == nil {
			h.mark = a.Mark
		}
	case http.StatusNotFound:
		h.off = true
	}
}

// ends are the channels that end the part's pause: every part's stop, and,
// while the part is idle, the wake.
func (w *waitControl) ends() (stop, wake chan struct{}) {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	if w.p.idle {
		wake = w.d.wake
	}
	return w.d.stop, wake
}

// busyUntil is when a wait's agents were last known busy, after the pause
// that followed a poll that saw them so at last. The server held that pause
// while nothing changed, so they were busy until about one step before now,
// and the grace runs from there.
func busyUntil(last time.Time) time.Time {
	if held := time.Now().Add(-agentsWaitEvery); held.After(last) {
		return held
	}
	return last
}
