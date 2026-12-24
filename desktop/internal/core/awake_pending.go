package core

import (
	"context"
	"net/http"
	"time"
)

// Holding on while no agent works but work is about to go on by itself: the
// next approved job, a job's check, a wakeup an agent set, a command in the
// background. The target's own server says whether there is any
// (/api/mux/pending-work, never a machine's), asked only when no agent
// works; this app alone decides how long at most it holds, whatever the
// server answers, so a command that never ends does not keep the computer
// awake. An older server has no such route: no work, as before.

const (
	// awakePendingMost is how long the computer is held at most after the
	// last agent worked; awakeUntilMost, for work with a time of its own,
	// however late the server says that is (never a check's: awakePendingMost).
	awakePendingMost = 60 * time.Minute
	awakeUntilMost   = 65 * time.Minute
	pendingTimeout   = 3 * time.Second
	pendingMostBytes = 4 << 10
	pendingJob       = "job"
	pendingCheck     = "check"
)

// pendingWork is the server's answer. Reason is job, check, wakeup or
// background; Until, when it is there, when the work is over at the latest.
type pendingWork struct {
	Pending bool      `json:"pending"`
	Reason  string    `json:"reason"`
	Until   time.Time `json:"until"`
}

// readPending asks b's server; one that cannot be read, or does not know the
// route, has no pending work.
func readPending(ctx context.Context, b *Backend) pendingWork {
	ctx, cancel := context.WithTimeout(ctx, pendingTimeout)
	defer cancel()
	var p pendingWork
	if code, err := b.GetJSONMax(ctx, muxBase("")+"/pending-work", &p, pendingMostBytes); err != nil || code != http.StatusOK {
		return pendingWork{}
	}
	return p
}

// name is p's reason for the log: one of the fixed names, never the
// server's own text.
func (p pendingWork) name() string {
	switch p.Reason {
	case pendingJob, pendingCheck, "wakeup", "background":
		return p.Reason
	}
	return "other"
}

// awakeSpan is what the bounds count from for one target, in wall time: a
// monotonic clock may stand still while the computer sleeps.
type awakeSpan struct {
	target string
	// worked: when an agent of target was last seen working, zero when none
	// was; started: when the app first read target.
	worked, started time.Time
}

// of is s for target at now: s itself, kept while its server cannot be
// reached for a while, or a new one for another target.
func (s awakeSpan) of(target string, now time.Time) awakeSpan {
	if s.started.IsZero() || s.target != target {
		return awakeSpan{target: target, started: now}
	}
	return s
}

// from is where the bounds count from.
func (s awakeSpan) from() time.Time {
	if s.worked.IsZero() {
		return s.started
	}
	return s.worked
}

// over reports that nothing may hold at now any more: the server need not be
// asked. A clock set back before the span says nothing: over too.
func (s awakeSpan) over(now time.Time) bool {
	return now.Before(s.from()) || !now.Before(s.from().Add(awakeUntilMost))
}

// allows reports whether p may hold at now. With no agent seen working yet,
// only a job does.
func (s awakeSpan) allows(p pendingWork, now time.Time) bool {
	if !p.Pending || s.over(now) || s.worked.IsZero() && p.Reason != pendingJob {
		return false
	}
	return now.Before(s.from().Add(awakePendingMost)) || p.Reason != pendingCheck && now.Before(p.Until)
}

// awakeLimit is the reason logged when the computer is let go with work
// still pending, for the bound was reached; the state then says noAgents.
const awakeLimit = "limit"
