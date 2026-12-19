package main

import (
	"context"
	"log"
	"time"
)

// webhookRetries are the waits before each new try of an alert the
// destination failed with a network error, a 429 or a 5xx.
var webhookRetries = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}

// webhookMaxRetryAfter caps a destination's Retry-After.
const webhookMaxRetryAfter = 2 * time.Minute

// waitResult is how a wait ended.
type waitResult int

const (
	waitElapsed waitResult = iota
	waitWoken
	waitCancelled
)

// waitOrWake sleeps d, or until ctx ends or wake fires.
func waitOrWake(ctx context.Context, d time.Duration, wake <-chan struct{}) waitResult {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return waitCancelled
	case <-wake:
		return waitWoken
	case <-t.C:
		return waitElapsed
	}
}

// webhookTestCall is a test message being sent: a second test at the same
// time waits for its result instead of sending another.
type webhookTestCall struct {
	done chan struct{}
	res  webhookResult
}

// offer sends e, with the names read from its snapshot, to the destination
// when it wants that alert. A machine's event names the machine by its
// label; a job's names the job by its title.
func (a *alertWebhook) offer(e pushEvent, names eventNames) {
	if a == nil {
		return
	}
	a.mu.Lock()
	wanted := a.cfg != nil && a.cfg.Events.wants(e)
	a.mu.Unlock()
	if !wanted {
		return
	}
	m := &webhookMessage{
		Kind: e.Kind, MachineID: e.MachineID, GroupID: e.GroupID, TabID: e.TabID, PaneID: e.PaneID,
		Workspace: webhookName(names.Workspace), Tab: webhookName(names.Tab), Pane: webhookName(names.Pane),
		Agent: webhookName(names.Agent), BlockKind: names.BlockKind, JobID: e.JobID, Worked: e.Worked,
	}
	m.Machine = a.hostname
	if e.MachineID != "" {
		m.Machine = ""
		if a.label != nil {
			m.Machine = a.label(e.MachineID)
		}
		if m.Machine == "" {
			m.Machine = e.MachineID
		}
	}
	m.Machine = webhookName(m.Machine)
	if e.JobID != "" && a.jobTitle != nil {
		m.JobTitle = webhookTitle(a.jobTitle(e.JobID))
	}
	if e.ScheduleID != "" {
		m.ScheduleID = e.ScheduleID
		if a.scheduleTitle != nil {
			m.ScheduleTitle = webhookTitle(a.scheduleTitle(e.ScheduleID))
		}
	}
	a.send(m)
}

// send queues m. One alert is sent at a time and one waits; an alert that
// comes while one waits is folded into it: the more urgent of the two
// stays (the newer when equal), counting the other, so a blocked agent is
// never replaced by a finished turn.
func (a *alertWebhook) send(m *webhookMessage) {
	a.mu.Lock()
	if p := a.pending; p != nil {
		if webhookPriority(m.Kind) >= webhookPriority(p.Kind) {
			m.extra = p.extra + 1
			a.pending = m
		} else {
			p.extra++
		}
	} else {
		a.pending = m
	}
	a.mu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// take returns the waiting alert, the destination and its generation; nil
// when none waits or no destination is set.
func (a *alertWebhook) take() (*webhookMessage, webhookConfig, uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	m := a.pending
	a.pending = nil
	if m == nil || a.cfg == nil {
		return nil, webhookConfig{}, 0
	}
	return m, *a.cfg, a.generation
}

// run sends the waiting alerts until ctx ends. runServer starts it.
func (a *alertWebhook) run(ctx context.Context) {
	if a == nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.wake:
		}
		for ctx.Err() == nil {
			m, cfg, gen := a.take()
			if m == nil {
				break
			}
			a.deliver(ctx, m, cfg, gen)
		}
	}
}

// deliver sends m, trying again on webhookRetries. A newer alert waiting
// ends the retries: it is sent instead. Nothing is recorded or tried again
// once the destination changed (gen).
func (a *alertWebhook) deliver(ctx context.Context, m *webhookMessage, cfg webhookConfig, gen uint64) {
	for try := 0; ; try++ {
		// The device that set the destination ended: nothing goes there.
		if cfg.Owner != "" && a.ownerAlive != nil && !a.ownerAlive(cfg.Owner) {
			return
		}
		res := a.post(ctx, cfg, m)
		if ctx.Err() != nil || !a.record(gen, cfg.Preset, res) {
			return
		}
		if res.ok || !res.retry || try >= len(webhookRetries) {
			return
		}
		d := webhookRetries[try]
		if res.retryAfter > 0 {
			d = min(res.retryAfter, webhookMaxRetryAfter)
		}
		switch a.waitRetry(ctx, d) {
		case waitCancelled:
			return
		case waitWoken:
			// run's loop takes the newer alert next, with this one folded in.
			a.foldBack(m)
			return
		}
		if !a.current(gen) {
			return
		}
	}
}

// waitRetry waits d before trying again, ending early only for a newer
// alert: a wake left over from an alert already taken does not count.
func (a *alertWebhook) waitRetry(ctx context.Context, d time.Duration) waitResult {
	deadline := a.now().Add(d)
	for {
		r := a.wait(ctx, d, a.wake)
		if r != waitWoken || a.hasPending() {
			return r
		}
		if d = deadline.Sub(a.now()); d <= 0 {
			return waitElapsed
		}
	}
}

// foldBack puts an alert whose retries a newer one ended into the waiting
// one: it stays the alert sent when it ranks higher (a dialog waiting over a
// finished turn), else it counts in the waiting one's "+N".
func (a *alertWebhook) foldBack(m *webhookMessage) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.pending
	switch {
	case p == nil:
		a.pending = m
	case webhookPriority(m.Kind) > webhookPriority(p.Kind):
		m.extra += p.extra + 1
		a.pending = m
	default:
		p.extra += m.extra + 1
	}
}

func (a *alertWebhook) hasPending() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pending != nil
}

// current reports whether gen is still the destination's generation.
func (a *alertWebhook) current(gen uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg != nil && a.generation == gen
}

// record keeps res as the last result when gen is still the destination's
// generation, and reports whether it was.
func (a *alertWebhook) record(gen uint64, preset string, res webhookResult) bool {
	a.mu.Lock()
	if a.cfg == nil || a.generation != gen {
		a.mu.Unlock()
		return false
	}
	now := a.now()
	if res.ok {
		a.lastOK = now
	} else {
		a.lastFail, a.lastError = now, res.errText
	}
	a.mu.Unlock()
	if !res.ok {
		a.logf(preset, "alert webhook (%s): %s", preset, res.errText)
	}
	return true
}

// test sends the test message now, outside the queue, and returns its
// result; errWebhookNotConfigured without a destination. Two tests at the
// same time share one send.
func (a *alertWebhook) test(ctx context.Context) (webhookResult, error) {
	a.mu.Lock()
	if a.cfg == nil {
		a.mu.Unlock()
		return webhookResult{}, errWebhookNotConfigured
	}
	if c := a.testing; c != nil {
		a.mu.Unlock()
		select {
		case <-c.done:
			return c.res, nil
		case <-ctx.Done():
			return webhookResult{errText: "timed out"}, nil
		}
	}
	c := &webhookTestCall{done: make(chan struct{})}
	a.testing = c
	cfg, gen := *a.cfg, a.generation
	a.mu.Unlock()
	// Not the request's ctx: a page closed mid-test leaves the other
	// waiter its result.
	c.res = a.post(context.Background(), cfg, nil)
	a.record(gen, cfg.Preset, c.res)
	a.mu.Lock()
	a.testing = nil
	a.mu.Unlock()
	close(c.done)
	return c.res, nil
}

// logf logs at most one line per key every pushLogEvery. Lines name the
// preset and fixed words, never the URL, token, chat id or a message.
func (a *alertWebhook) logf(key, format string, args ...any) {
	now := a.now()
	a.mu.Lock()
	for k, at := range a.logged {
		if now.Sub(at) >= pushLogEvery {
			delete(a.logged, k)
		}
	}
	if _, seen := a.logged[key]; seen {
		a.mu.Unlock()
		return
	}
	a.logged[key] = now
	a.mu.Unlock()
	log.Printf(format, args...)
}
