package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The push watcher sends a Web Push when a pane's agent becomes blocked or
// ends a turn, so a device hears of it with the PWA closed. The rule is the
// PWA's (pwa/src/utils/agent-notify.ts); both run the cases in
// testdata/agent-transitions.json.
const (
	pushWatchInterval = 5 * time.Second
	// pushQueueLen events wait for the sender; past it the oldest goes.
	pushQueueLen = 64
	// pushParallel requests to push services at a time.
	pushParallel = 4
	// pushSendTimeout bounds one request to a push service.
	pushSendTimeout = 5 * time.Second
	// pushDefaultBackoff keeps a push service that timed out, or answered
	// 429 without a Retry-After, from being asked again for a while.
	pushDefaultBackoff = time.Minute
	// pushLogEvery limits repeated log lines per push service.
	pushLogEvery = 10 * time.Second
)

// pushEvent is what a push carries: ids only, never names or screen text.
// The service worker reads the names itself from the snapshot.
type pushEvent struct {
	// The ids are empty for kind "settings" (an agent proposed PWA
	// settings) and "worktree-setup" (an agent proposed a worktree setup),
	// which name no pane.
	GroupID string `json:"groupId,omitempty"`
	TabID   string `json:"tabId,omitempty"`
	PaneID  string `json:"paneId,omitempty"`
	Kind    string `json:"kind"`
	// MachineID: the pane is on that machine (its snapshot is read through
	// the machine poll); empty for this server's own.
	MachineID string `json:"machineId,omitempty"`
	// JobID: the job of kind "job_review" (its agent's work is ready for
	// the user to look at), "job_ci_failed", "job_merged",
	// "job_pr_review" (a pull request of the job has a new review) or
	// "job_dispatch_failed" (Termote gave up starting its agent) or
	// "job_check" (its check did not pass, or it waits for the user); the
	// service worker reads its title itself.
	JobID string `json:"jobId,omitempty"`
	// ScheduleID: the schedule of kind "schedule_missed" (a run did not
	// start: the machine slept, the server was off, no workspace of its
	// repository was open, or its job could not be made) or
	// "schedule_skipped" (one before it was still to do or under way); for
	// the alert webhook's title only, never in a push's payload, which
	// names no schedule (the page shows them). "schedule_proposed" and
	// "pr_trigger_proposed" (an agent proposed one) name none.
	ScheduleID string `json:"-"`
	// Worked: for kind "done", how long the agent worked (ms) before the
	// turn ended, nil when unknown (workedMs). It picks the subscriptions
	// that hear of it and never goes into the payload.
	Worked *int64 `json:"-"`
}

// paneStatus is what the watcher remembers of a pane: its last known status
// and when that status began, as the activity tracker set it (AgentInfo).
type paneStatus struct {
	status    string
	since     string
	firstSeen bool
	// again: blocked, and the last read had this newer since: one more read
	// with it and the dialog is a new one (newDialog).
	again string
}

// newDialog follows a pane blocked in two reads in a row: last is what was
// remembered, since and firstSeen the read's. The dialog is another one when
// since is newer: the one before was answered in between (leftDialog). It is
// told once two reads show it, since the status may lag just after an answer.
// It returns what to remember. The PWA's rule is the same (agent-notify.ts).
func newDialog(last paneStatus, since string, firstSeen bool) (paneStatus, bool) {
	seen := last.again
	last.again = ""
	from, err1 := time.Parse(time.RFC3339Nano, last.since)
	to, err2 := time.Parse(time.RFC3339Nano, since)
	if firstSeen || err1 != nil || err2 != nil || !to.After(from) {
		return last, false
	}
	if since != seen {
		last.again = since
		return last, false
	}
	return paneStatus{status: last.status, since: since}, true
}

// longTurn is the length from which a turn counts as long (doneAllowed).
const longTurn = 60 * time.Second

// doneAllowed reports whether a done event that worked this long goes to a
// subscription in mode ("" is "always"). An unknown length is sent, so a
// real alert is never lost. The PWA's rule is the same (agent-notify.ts).
func doneAllowed(mode string, worked *int64) bool {
	switch mode {
	case "off":
		return false
	case "long":
		return worked == nil || *worked >= longTurn.Milliseconds()
	}
	return true
}

// workedMs is the working stretch that ended in next: since of next minus
// since of the working status before it, so time blocked on the user is not
// in it. Nil when either is missing or unreadable, the working one was first
// seen already in it, or it goes back.
func workedMs(last, next paneStatus) *int64 {
	if last.status != "working" || last.firstSeen || last.since == "" || next.since == "" {
		return nil
	}
	from, err1 := time.Parse(time.RFC3339Nano, last.since)
	to, err2 := time.Parse(time.RFC3339Nano, next.since)
	if err1 != nil || err2 != nil || to.Before(from) {
		return nil
	}
	ms := to.Sub(from).Milliseconds()
	return &ms
}

// pushSendFunc sends one push (sendPush through the hardened client).
type pushSendFunc func(ctx context.Context, sub pushSub, payload []byte, topic string) (status int, retryAfter time.Duration, err error)

type pushWatcher struct {
	peek func(ctx context.Context) (Snapshot, error)
	// store holds the Web Push subscriptions (nil without one); feed the
	// desktop app's readers (nil without it). Either is a sink.
	store *pushStore
	feed  *desktopFeed
	// webhook is the outside destination of the alerts (nil without one):
	// a sink too, which gets the names the others never do.
	webhook *alertWebhook
	// activity is told every snapshot the tick reads (may be nil).
	activity *activityTracker
	send     pushSendFunc
	now      func() time.Time
	queue    chan pushEvent

	// prev is the last known status of each pane; only the tick reads it.
	prev map[string]paneStatus
	// machinePrev is prev for the machines' panes, keyed <id>/<paneKey>;
	// the machine poll writes it under mmu.
	mmu         sync.Mutex
	machinePrev map[string]paneStatus

	// mu guards the sender's per-host state.
	mu      sync.Mutex
	backoff map[string]time.Time // push service host → not asked before
	logged  map[string]time.Time // host (or "*") → last log line
}

func newPushWatcher(peek func(context.Context) (Snapshot, error), store *pushStore, send pushSendFunc) *pushWatcher {
	return &pushWatcher{
		peek:    peek,
		store:   store,
		send:    send,
		now:     time.Now,
		queue:   make(chan pushEvent, pushQueueLen),
		prev:    map[string]paneStatus{},
		backoff: map[string]time.Time{},

		machinePrev: map[string]paneStatus{},
		logged:      map[string]time.Time{},
	}
}

// startPushWatcher runs the watcher until ctx is done and returns it;
// nothing (nil) without a store, a feed and a webhook. Its reads feed
// activity too.
func startPushWatcher(ctx context.Context, m Mux, store *pushStore, feed *desktopFeed, activity *activityTracker, machines *machinePoller, webhook *alertWebhook) *pushWatcher {
	if store == nil && feed == nil && webhook == nil {
		return nil
	}
	var send pushSendFunc
	if store != nil {
		client := pushHTTPClient()
		send = func(ctx context.Context, sub pushSub, payload []byte, topic string) (int, time.Duration, error) {
			return sendPush(ctx, client, store, sub, payload, topic)
		}
	}
	w := newPushWatcher(func(ctx context.Context) (Snapshot, error) { return peekSnapshot(ctx, m) }, store, send)
	w.feed = feed
	w.webhook = webhook
	w.activity = activity
	if machines != nil {
		// The machines' agents notify through this server's subscriptions:
		// a device subscribes here only.
		machines.setOnSnapshot(w.observeMachine)
	}
	go w.run(ctx)
	if store != nil {
		go w.deliver(ctx)
	}
	return w
}

// active reports whether an event has anywhere to go: a subscription a push
// can be sent to, a reader of the desktop feed, or an outside destination
// with an alert on.
func (w *pushWatcher) active() bool {
	return w.store != nil && w.store.anySendable() || w.feed.active() || w.webhook.active()
}

// notifySettings queues the push saying an agent proposed PWA settings:
// its kind only, never a value.
func (w *pushWatcher) notifySettings() {
	w.enqueue(pushEvent{Kind: "settings"})
}

// notifyWorktreeSetup queues the push saying an agent proposed a worktree
// setup: its kind only, never a command, a path or the proposal's id.
func (w *pushWatcher) notifyWorktreeSetup() {
	w.enqueue(pushEvent{Kind: "worktree-setup"})
}

// notifyJobReview queues the push saying job id moved to review: its id
// only, never its title or prompt. Nothing is queued while no device can
// be sent one and no desktop app reads the feed.
func (w *pushWatcher) notifyJobReview(id string) {
	if !w.active() {
		return
	}
	w.enqueue(pushEvent{Kind: "job_review", JobID: id})
}

// notifyJobCIFailed queues the push saying job id's checks failed anew,
// its id only, never a check's name.
func (w *pushWatcher) notifyJobCIFailed(id string) {
	if !w.active() {
		return
	}
	w.enqueue(pushEvent{Kind: "job_ci_failed", JobID: id})
}

// notifyJobDispatchFailed queues the push saying Termote gave up
// starting job id's agent (dispatch_failed): its id only, never why.
func (w *pushWatcher) notifyJobDispatchFailed(id string) {
	if !w.active() {
		return
	}
	w.enqueue(pushEvent{Kind: "job_dispatch_failed", JobID: id})
}

// notifyJobCheck queues the push saying job id needs the user: its check
// did not pass or stopped, its approval ended or it stands still. Its id
// only, never why.
func (w *pushWatcher) notifyJobCheck(id string) {
	if !w.active() {
		return
	}
	w.enqueue(pushEvent{Kind: "job_check", JobID: id})
}

// notifySchedule queues the push of a schedule's kind (scheduleRunner):
// the kind only reaches a device, never the schedule's id, title or
// prompt; the alert webhook names its title.
func (w *pushWatcher) notifySchedule(kind, id string) {
	if !w.active() {
		return
	}
	w.enqueue(pushEvent{Kind: kind, ScheduleID: id})
}

// notifyJobPRReview queues the push saying a pull request of job id has a
// new review: its id only, never a login or a review's text.
func (w *pushWatcher) notifyJobPRReview(id string) {
	if !w.active() {
		return
	}
	w.enqueue(pushEvent{Kind: "job_pr_review", JobID: id})
}

// notifyJobMerged queues the push saying every pull request of job id
// merged or closed.
func (w *pushWatcher) notifyJobMerged(id string) {
	if !w.active() {
		return
	}
	w.enqueue(pushEvent{Kind: "job_merged", JobID: id})
}

// pushStatuses are the statuses that count as an observation; anything
// else (none, "unknown") keeps the last known one.
var pushStatuses = map[string]bool{"blocked": true, "working": true, "done": true, "idle": true}

// pushTransitionKind is the event a status change raises, if any. A first
// sighting raises nothing.
func pushTransitionKind(prev, next string) string {
	switch {
	case prev == "":
		return ""
	case next == "blocked" && prev != "blocked":
		return "blocked"
	case prev == "working" && (next == "done" || next == "idle"):
		return "done"
	}
	return ""
}

// foldPaneStatus is the status to remember for a pane whose agent is a,
// given the last known one: "" forgets the pane. A pane listed without an
// agent is forgotten, so the next agent there is a first sighting; an agent
// with no status (none, "unknown") keeps the last known one. The push watcher
// and the activity tracker both fold this way.
func foldPaneStatus(last string, a *AgentInfo) string {
	if a == nil {
		return ""
	}
	if pushStatuses[a.Status] {
		return a.Status
	}
	return last
}

// transitions returns the last known status of every pane in snap and the
// events since prev. A pane no longer listed, or listed without an agent, is
// forgotten (foldPaneStatus): a killed working agent and a new one's first
// idle raise no finished turn. Panes are known by their key (paneKey), so a
// tmux pane whose id a window move shifted is still the same pane, and never
// takes the status of the one that had the id before.
//
// Each pane keeps when its status began with the status (paneStatus), so a
// done event carries the length of the working stretch it ends (workedMs).
func transitions(prev map[string]paneStatus, snap Snapshot) (map[string]paneStatus, []pushEvent) {
	next, events, _ := transitionsNamed(prev, snap)
	return next, events
}

// transitionsNamed is transitions that also returns, for each event, the
// names of its pane in snap: they go to the alert webhook alone, never into
// a pushEvent (a Web Push payload, the desktop feed).
func transitionsNamed(prev map[string]paneStatus, snap Snapshot) (map[string]paneStatus, []pushEvent, []eventNames) {
	next := map[string]paneStatus{}
	var events []pushEvent
	var names []eventNames
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				key := paneKey(p)
				last := prev[key]
				status := foldPaneStatus(last.status, p.Agent)
				if status == "" {
					continue
				}
				// A status seen again keeps the since it began with: a read
				// that began before a newer one carries that one's since
				// (activityTracker.annotate), which would cut the turn short.
				cur := last
				if p.Agent != nil && pushStatuses[p.Agent.Status] && (status != last.status || last.since == "") {
					cur = paneStatus{status: status, since: p.Agent.Since, firstSeen: p.Agent.SinceFirstSeen}
				}
				kind := pushTransitionKind(last.status, status)
				if p.Agent != nil && p.Agent.Status == "blocked" && last.status == "blocked" && last.since != "" {
					var asked bool
					if cur, asked = newDialog(last, p.Agent.Since, p.Agent.SinceFirstSeen); asked {
						kind = "blocked"
					}
				}
				next[key] = cur
				if kind != "" {
					e := pushEvent{GroupID: g.ID, TabID: t.ID, PaneID: p.ID, Kind: kind}
					if kind == "done" {
						e.Worked = workedMs(last, cur)
					}
					events = append(events, e)
					n := eventNames{Workspace: g.Name, Tab: t.Name, Pane: p.Name}
					if p.Agent != nil {
						n.Agent, n.BlockKind = p.Agent.Name, p.Agent.Kind
					}
					names = append(names, n)
				}
			}
		}
	}
	return next, events, names
}

func (w *pushWatcher) run(ctx context.Context) {
	tick := time.NewTicker(pushWatchInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			w.tick(ctx)
		}
	}
}

// tick reads the panes and queues the events. Without a subscription to send
// to (anySendable), a reader of the desktop feed and an outside destination
// with an alert on it reads nothing, and
// forgets the statuses: they would be stale by the time one arrives. A failed
// read keeps them.
func (w *pushWatcher) tick(ctx context.Context) {
	if !w.active() {
		clear(w.prev)
		return
	}
	gen := w.activity.begin()
	pctx, cancel := context.WithTimeout(ctx, muxTimeout)
	snap, err := w.peek(pctx)
	cancel()
	if err != nil {
		w.logf("peek", "push: reading the panes: %v", err)
		return
	}
	// The tracker's copy carries each agent's since, which times a turn.
	snap = w.activity.observe(gen, snap)
	next, events, names := transitionsNamed(w.prev, snap)
	w.prev = next
	for i, e := range events {
		w.enqueueNamed(e, names[i], true)
	}
}

// observeMachine queues the events of a machine's snapshot, as tick does
// for this server's: its panes are keyed under the machine's id, and each
// event names the machine. A machine that sends its alerts to an outside
// destination itself (AlertWebhookOn) sends none through this server's,
// so the user never gets one twice; Web Push and the desktop feed still
// get them.
func (w *pushWatcher) observeMachine(id string, snap Snapshot) {
	w.mmu.Lock()
	defer w.mmu.Unlock()
	if !w.active() {
		clear(w.machinePrev)
		return
	}
	prefix := id + "/"
	prev := map[string]paneStatus{}
	for k, v := range w.machinePrev {
		if rest, ok := strings.CutPrefix(k, prefix); ok {
			prev[rest] = v
			delete(w.machinePrev, k)
		}
	}
	next, events, names := transitionsNamed(prev, snap)
	for k, v := range next {
		w.machinePrev[prefix+k] = v
	}
	for i, e := range events {
		e.MachineID = id
		w.enqueueNamed(e, names[i], !snap.AlertWebhookOn)
	}
}

// enqueue never blocks the tick: a full queue loses its oldest event. The
// tick and the machine poll send to the queue. The desktop feed gets the
// event at once, through its readers' own buffers, and the alert webhook
// through its own one-alert queue; the queue is Web Push's only, and there
// is none without a store.
func (w *pushWatcher) enqueue(e pushEvent) {
	w.enqueueNamed(e, eventNames{}, true)
}

// enqueueNamed is enqueue that offers e, with its pane's names, to the
// alert webhook too when toWebhook.
func (w *pushWatcher) enqueueNamed(e pushEvent, names eventNames, toWebhook bool) {
	w.feed.publish(e)
	if toWebhook {
		w.webhook.offer(e, names)
	}
	if w.store == nil {
		return
	}
	for {
		select {
		case w.queue <- e:
			return
		default:
		}
		select {
		case <-w.queue:
		default:
		}
	}
}

func (w *pushWatcher) deliver(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-w.queue:
			w.deliverEvent(ctx, e)
		}
	}
}

type pushResult struct {
	host       string
	status     int
	retryAfter time.Duration
	err        error
}

// deliverEvent sends e to every subscription whose push service is not
// backed off and that wants it (a done event: doneAllowed), pushParallel at
// a time, then acts on the answers.
func (w *pushWatcher) deliverEvent(ctx context.Context, e pushEvent) {
	payload, _ := json.Marshal(e)
	_, topicKey := w.store.keys()
	pane := e.PaneID
	if e.MachineID != "" {
		pane = e.MachineID + "/" + pane
	}
	if e.JobID != "" {
		pane = "job/" + e.JobID
	}
	topic := pushTopic(topicKey, pane, e.Kind)
	now := w.now()
	w.mu.Lock()
	for h, until := range w.backoff {
		if !now.Before(until) {
			delete(w.backoff, h)
		}
	}
	for k, at := range w.logged {
		if now.Sub(at) >= pushLogEvery {
			delete(w.logged, k)
		}
	}
	w.mu.Unlock()

	var subs []pushSub
	for _, sub := range w.store.sendable() {
		// A finished turn goes only where its length is wanted.
		if e.Kind == "done" && !doneAllowed(sub.DoneMode, e.Worked) {
			continue
		}
		if !w.backedOff(endpointHost(sub.Endpoint), now) {
			subs = append(subs, sub)
		}
	}
	results := make([]pushResult, len(subs))
	sem := make(chan struct{}, pushParallel)
	var wg sync.WaitGroup
	for i, sub := range subs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			sctx, cancel := context.WithTimeout(ctx, pushSendTimeout)
			defer cancel()
			status, retry, err := w.send(sctx, sub, payload, topic)
			results[i] = pushResult{endpointHost(sub.Endpoint), status, retry, err}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return
	}

	rejected := 0
	for i, r := range results {
		switch {
		case r.err != nil:
			if isTimeout(r.err) {
				w.backOff(r.host, pushDefaultBackoff)
			}
			w.logf(r.host, "push to %s failed: %v", r.host, r.err)
		case r.status >= 200 && r.status < 300:
		case r.status == http.StatusNotFound || r.status == http.StatusGone:
			if err := w.store.drop(subs[i].Endpoint); err != nil {
				log.Printf("push: dropping a subscription of %s: %v", r.host, err)
			}
		case r.status == http.StatusUnauthorized || r.status == http.StatusForbidden:
			rejected++
			w.logf(r.host, "push to %s rejected: %d", r.host, r.status)
		case r.status == http.StatusTooManyRequests:
			w.backOff(r.host, orDefault(r.retryAfter, pushDefaultBackoff))
			w.logf(r.host, "push to %s rate limited", r.host)
		default:
			w.logf(r.host, "push to %s answered %d", r.host, r.status)
		}
	}
	if rejected > 0 && rejected == len(results) {
		w.logf("*", "push rejected by every service: check the server clock")
	}
}

// orDefault is d, or def when d is zero.
func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

func (w *pushWatcher) backedOff(host string, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return now.Before(w.backoff[host])
}

func (w *pushWatcher) backOff(host string, d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.backoff[host] = w.now().Add(min(d, pushMaxRetryAfter))
}

// logf logs at most one line per key every pushLogEvery. Lines name the
// push service's host, never an endpoint's path.
func (w *pushWatcher) logf(key, format string, args ...any) {
	now := w.now()
	w.mu.Lock()
	last, seen := w.logged[key]
	if seen && now.Sub(last) < pushLogEvery {
		w.mu.Unlock()
		return
	}
	w.logged[key] = now
	w.mu.Unlock()
	log.Printf(format, args...)
}

// endpointHost is the host of a push endpoint (its path identifies the
// device, so it is never logged).
func endpointHost(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "?"
	}
	return u.Hostname()
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
}
