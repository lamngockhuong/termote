package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// termote agents wait reads the snapshot, the activity and the jobs again
// at every poll. Between two polls it asks this route to hold the request
// until something it waits on may have changed, so a wait on agents that
// work for minutes polls only every activityHoldMost, and any number of
// waits share the follower's one read of the backend (activityFollower).
//
// The route decides nothing: it answers a mark, which names what the wait's
// own reads would show, and holds a request carrying the mark while that
// stays the same. The CLI takes each mark before the poll that follows it,
// so a change that poll missed makes the next request answer at once.

const (
	activityHoldRoute = "/api/mux/activity/hold"
	// activityHoldMost is the longest a request is held, well under
	// requestReadTimeout, past which net/http would cancel it.
	activityHoldMost = 25 * time.Second
	// activityHoldsMost requests are held or read their mark at once; past it
	// a wait polls.
	activityHoldsMost = 32
	// activityHoldNames panes and jobs may be named by one request.
	activityHoldNames = 64
)

// activityHolds is what the held requests share.
type activityHolds struct {
	// boot names this run of the server in every mark: the activity's
	// numbers start again with each.
	boot string
	once sync.Once
	// done is closed when the server starts shutting down, so no held
	// request keeps it waiting.
	done chan struct{}
}

func newActivityHolds() *activityHolds {
	return &activityHolds{boot: rand.Text(), done: make(chan struct{})}
}

func (h *activityHolds) close() { h.once.Do(func() { close(h.done) }) }

// activityHoldAnswer answers the route: the mark of what the wait would
// read now.
type activityHoldAnswer struct {
	Mark string `json:"mark"`
}

// handleActivityHold answers GET /api/mux/activity/hold?mark=&ms=&pane=...
// &jobs=1&job=...: at once when the mark is no longer the one given (or
// none was), else once it changes, a read of the backend fails, or ms
// passed (with the mark given, none if the first is not read by then). On the CLI's local socket only.
func (a *agentAPI) handleActivityHold(w http.ResponseWriter, r *http.Request) {
	if !isLocalSocket(r.Context()) {
		jsonError(w, "not found", http.StatusNotFound)
		return
	}
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	q := r.URL.Query()
	ms, err := strconv.Atoi(q.Get("ms"))
	if err != nil || ms < 0 || len(q["pane"])+len(q["job"]) > activityHoldNames {
		jsonError(w, "ms must be a non-negative integer, with at most "+strconv.Itoa(activityHoldNames)+" panes and jobs", http.StatusBadRequest)
		return
	}
	// A slot covers the mark's reads too, the first included: they may read
	// sessions and screens, and nothing else bounds how many do at once.
	release, ok := a.follower.hold(activityHoldsMost)
	if !ok {
		jsonError(w, "too many held waits", http.StatusTooManyRequests)
		return
	}
	var reading chan string
	defer func() {
		if reading == nil {
			release()
			return
		}
		go func() { <-reading; release() }()
	}()
	timer := time.NewTimer(min(time.Duration(ms)*time.Millisecond, activityHoldMost))
	defer timer.Stop()
	given, done := q.Get("mark"), a.holds.done
	// wait waits for ready; false once the request ended first (its client
	// left, the server stops, ms passed), which it then answered.
	wait := func(ready <-chan struct{}) (got bool) {
		select {
		case <-ready:
			return true
		case <-r.Context().Done():
		case <-done:
			jsonErrorCode(w, errShuttingDown.code, errShuttingDown.msg, errShuttingDown.status)
		case <-timer.C:
			jsonOK(w, activityHoldAnswer{given})
		}
		return false
	}
	// read is the mark now. A slow backend may keep it past the request's
	// end: the request does not wait for it, its slot does. The lookups are
	// shared with other requests, so they are not cancelled with this one.
	read := func() (mark string, ok bool) {
		out, ready := make(chan string, 1), make(chan struct{})
		reading = out
		go func() {
			out <- a.holdMark(q["pane"], q.Get("jobs") == "1", q["job"])
			close(ready)
		}()
		if !wait(ready) {
			return "", false
		}
		reading = nil
		return <-out, true
	}
	for {
		// Taken before the mark is read: a read of the backend in between
		// is looked at in the next turn.
		next := a.follower.next()
		mark, ok := read()
		if !ok {
			return
		}
		if given == "" || mark != given {
			jsonOK(w, activityHoldAnswer{mark})
			return
		}
		if !wait(next) {
			return
		}
		// What the read would have shown is unknown: the wait's own reads
		// tell it, and they may start a backend that this one does not.
		if a.follower.lastFailed() {
			jsonOK(w, activityHoldAnswer{mark})
			return
		}
	}
}

// holdMark names everything a wait's poll decides from: the activity, every
// pane's agent and status, for each Claude Code pane of panes the background
// work its screen names, and with jobs the ledger (its questions included)
// and what the agent of each of ids does.
func (a *agentAPI) holdMark(panes []string, jobs bool, ids []string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s %d\n", a.holds.boot, a.activity.latest())
	snap, _ := a.activity.lastSnapshot()
	for _, p := range snapshotPanes(snap) {
		ag := p.pane.Agent
		if ag == nil {
			continue
		}
		fmt.Fprintf(h, "%q %q %q %q\n", p.key(), p.pane.ID, ag.Name, ag.Status)
		if ag.Name == "claude" && slices.Contains(panes, p.pane.ID) {
			fmt.Fprintf(h, "background %q\n", a.screenBackground(p.pane.ID, false))
		}
	}
	if jobs && a.jobs != nil {
		a.holdJobs(h, snap, ids)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// holdJobs writes to h the ledger's mark and, for each unfinished job of
// ids, what wait --job decides from (jobEnds, jobsAllIdle). Whether the server
// still judges the job's turns is written as the jobs route tells it: the
// ledger does not show Automation turned on or off, nor an approval that ends
// because the repository's check commands or the job's template changed. What
// moves while nothing it would report does is left out: the last entry of an
// agent that is not blocked.
func (a *agentAPI) holdJobs(h io.Writer, snap Snapshot, ids []string) {
	file, ledger := a.jobs.jobsNamed(ids)
	fmt.Fprintf(h, "jobs %s %q\n", ledger, ids)
	list := slices.DeleteFunc(file.Jobs, func(j job) bool { return jobFinished(j.State) })
	for i, l := range a.jobLives(snap, list, false) {
		fmt.Fprintf(h, "%q %q %q %t %q %t\n", list[i].ID, l.PaneID, l.Status, l.Unread, l.Background, a.checkPendingNow(file, list[i], l))
		if l.Status == "blocked" {
			fmt.Fprintf(h, "dialog %q %q\n", l.EntryTS, a.dialogMark(l.PaneID))
		}
	}
}

// dialogMark names the dialog the agent/prompt route would show for a
// blocked pane, without making a card of it (no prompt id is issued).
func (a *agentAPI) dialogMark(paneID string) string {
	wr, ok := a.m.(agentWriter)
	if !ok {
		return ""
	}
	s, err := a.session(paneID)
	if err != nil {
		return "unread"
	}
	if s.Agent == "opencode" {
		read, err := readOpencodePrompt(s)
		if err != nil {
			return "unread"
		}
		return read.sig
	}
	screen, err := a.captureScreen(wr, paneID, s)
	if err != nil {
		return "unread"
	}
	mark := ""
	if p := readAgentScreen(s.Agent, screen).prompt; p != nil {
		mark = reportedSig(*p)
	}
	if s.Agent == "claude" {
		mark += "|" + a.claudeHook.currentState(paneID, s.ID) + "|" + strconv.FormatBool(a.claudeHook.justDecided(paneID))
	}
	return mark
}
