package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// answeredAsk adds an ask of askKey's and answers it from the PWA: pending.
func answeredAsk(t *testing.T, s *jobStore, text string) ask {
	t.Helper()
	q := mustAddAsk(t, s, testAsk(text))
	q, err := s.answerAsk(q.ID, q.Updated.Format(time.RFC3339Nano), "yes", 0, "", "pwa")
	if err != nil {
		t.Fatal(err)
	}
	return q
}

// One process at a time types an answer: a live claim of another process
// holds it, one of a process gone or older than askClaimTTL does not.
func TestAskDeliveryClaim(t *testing.T) {
	s, _ := newTestJobStore(t)
	q := answeredAsk(t, s, "q")
	if q.Delivery != deliveryPending || !q.deliverable(s.now(), askSelfClaim()) {
		t.Fatalf("answered %+v", q)
	}
	self := askSelfClaim()
	// The parent of this test runs, with its own start time
	ppid := os.Getppid()
	start, ok := procStartTime(ppid)
	if !ok {
		t.Skip("no process start times on this system")
	}
	other := askClaim{PID: ppid, ProcStart: start}
	if _, err := s.claimDelivery(q.ID, q.Agent, other); err != nil {
		t.Fatal(err)
	}
	if _, err := s.claimDelivery(q.ID, q.Agent, self); !errors.Is(err, errNoChange) {
		t.Errorf("claimed over a live one: %v", err)
	}
	if got, _ := s.askByID(q.ID); got.deliverable(s.now(), self) {
		t.Error("deliverable while claimed")
	}
	// Another agent's (a repin since) is never claimed for the old one
	if _, err := s.claimDelivery(q.ID, jobAgent{Key: askKey, Kind: "claude", PID: 8, Start: "t"}, self); !errors.Is(err, errNoChange) {
		t.Errorf("claimed for another agent: %v", err)
	}
	// Past askClaimTTL it is given up
	now := time.Now().Add(askClaimTTL + time.Second)
	s.now = func() time.Time { return now }
	if _, err := s.claimDelivery(q.ID, q.Agent, self); err != nil {
		t.Errorf("stale claim held: %v", err)
	}
	// A finish by a process that no longer holds the claim changes nothing
	if _, err := s.finishDelivery(q.ID, other, true, false, ""); !errors.Is(err, errNoChange) {
		t.Errorf("finished by another: %v", err)
	}
	if got, _ := s.finishDelivery(q.ID, self, true, false, ""); got.Delivery != deliveryDone || got.Delivering != nil {
		t.Errorf("finished %+v", got)
	}
	if _, err := s.claimDelivery(q.ID, q.Agent, self); !errors.Is(err, errNoChange) {
		t.Errorf("claimed a delivered one: %v", err)
	}
	// A claim of a process gone is given up at once
	q2 := answeredAsk(t, s, "q2")
	if _, err := s.claimDelivery(q2.ID, q2.Agent, askClaim{PID: 1 << 30, ProcStart: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.claimDelivery(q2.ID, q2.Agent, self); err != nil {
		t.Errorf("a dead process's claim held: %v", err)
	}
}

// Failed tries back off 1, 2, 4, 8 minutes and end undeliverable; a busy
// agent spends none.
func TestAskDeliveryBackoff(t *testing.T) {
	s, _ := newTestJobStore(t)
	q := answeredAsk(t, s, "q")
	self := askSelfClaim()
	at := time.Now()
	s.now = func() time.Time { return at }
	for i, wait := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute} {
		if _, err := s.claimDelivery(q.ID, q.Agent, self); err != nil {
			t.Fatalf("try %d: claim %v", i+1, err)
		}
		got, _ := s.finishDelivery(q.ID, self, false, true, "input_has_draft")
		if got.DeliveryTries != i+1 || !got.DeliveryNext.Equal(at.Add(wait)) || got.Delivery != deliveryPending {
			t.Fatalf("try %d: %+v", i+1, got)
		}
		if got.deliverable(at, self) || !got.deliverable(at.Add(wait), self) {
			t.Errorf("try %d: due at the wrong time", i+1)
		}
		// Before the backoff ends no one claims it, a route either
		if _, err := s.claimDelivery(q.ID, q.Agent, self); !errors.Is(err, errNoChange) {
			t.Errorf("try %d: claimed before its time: %v", i+1, err)
		}
		at = at.Add(wait)
	}
	s.claimDelivery(q.ID, q.Agent, self)
	if got, _ := s.finishDelivery(q.ID, self, false, false, ""); got.DeliveryTries != 4 || got.Delivering != nil {
		t.Errorf("busy spent a try %+v", got)
	}
	s.claimDelivery(q.ID, q.Agent, self)
	got, _ := s.finishDelivery(q.ID, self, false, true, "ask_no_agent")
	if got.Delivery != deliveryUndeliverable || got.DeliveryTries != askDeliverTries || got.deliverable(at.Add(time.Hour), self) || !got.undelivered() {
		t.Errorf("given up %+v", got)
	}
}

// The check before the paste renews the claim: a process that waited long
// for the pane's lock still holds it while it types; another's claim, or an
// ask no longer pending, is refused.
func TestAskDeliveryRenew(t *testing.T) {
	s, _ := newTestJobStore(t)
	q := answeredAsk(t, s, "q")
	self := askSelfClaim()
	at := time.Now()
	s.now = func() time.Time { return at }
	if _, err := s.claimDelivery(q.ID, q.Agent, self); err != nil {
		t.Fatal(err)
	}
	at = at.Add(askClaimTTL - time.Second)
	if err := s.renewDelivery(q.ID, q.Agent, self); err != nil {
		t.Fatal(err)
	}
	at = at.Add(askClaimTTL - time.Second)
	if _, err := s.claimDelivery(q.ID, q.Agent, askClaim{PID: self.PID + 1}); !errors.Is(err, errNoChange) {
		t.Errorf("taken over while typing: %v", err)
	}
	if err := s.renewDelivery(q.ID, q.Agent, askClaim{PID: self.PID + 1}); !errors.Is(err, errNoChange) {
		t.Errorf("another's claim renewed: %v", err)
	}
	s.finishDelivery(q.ID, self, true, false, "")
	if err := s.renewDelivery(q.ID, q.Agent, self); !errors.Is(err, errNoChange) {
		t.Errorf("a delivered ask renewed: %v", err)
	}
}

// A full ledger never drops an answer still to deliver, nor one a live
// process is typing.
func TestAskDeliveryNotDroppedWhenFull(t *testing.T) {
	s, _ := newTestJobStore(t)
	if err := s.changeFile(func(f *jobFile) error {
		for i := range maxAsks {
			q := testAsk("filler")
			q.ID, q.CreatedBy = "Q"+string(rune('A'+i%26))+strings.Repeat("x", i/26), "%F"+strings.Repeat("x", i)
			q.State, q.AnsweredBy, q.Updated = askAnswered, "pwa", time.Now()
			q.pendDelivery()
			if i == 0 {
				// Delivered, but a live process still holds it
				q.Delivery, q.Delivering = deliveryDone, &askClaim{PID: 1, At: time.Now()}
			}
			f.Asks = append(f.Asks, q)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.addAsk(testAsk("q"), ""); !errors.Is(err, errTooManyAsks) {
		t.Errorf("dropped one still to deliver: %v", err)
	}
}

// An older Termote rewriting jobs.json drops Delivery: an answer from the
// PWA it never reported, recorded since this ledger first recorded
// deliveries, waits to be delivered again; one from before does not.
func TestAskDeliveryAfterDowngrade(t *testing.T) {
	s, dir := newTestJobStore(t)
	old := answeredAsk(t, s, "before")
	q := answeredAsk(t, s, "after")
	reported := answeredAsk(t, s, "reported")
	s.markAskReported(reported.ID, askKey)
	since, err := os.ReadFile(filepath.Join(dir, askDeliveryMark))
	if err != nil {
		t.Fatal(err)
	}
	// The first one predates the mark
	mark, _ := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(since)))
	b, _ := os.ReadFile(filepath.Join(dir, jobsFile))
	b = regexp.MustCompile(`,"delivery":"[a-z]+"`).ReplaceAll(b, nil)
	b = bytes.Replace(b, []byte(old.Updated.Format(time.RFC3339Nano)), []byte(mark.Add(-time.Hour).Format(time.RFC3339Nano)), 1)
	if err := os.WriteFile(filepath.Join(dir, jobsFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := newJobStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s2.askByID(q.ID); got.Delivery != deliveryPending {
		t.Errorf("lost delivery %+v", got)
	}
	if got, _ := s2.askByID(old.ID); got.Delivery != "" {
		t.Errorf("an answer from before the mark %+v", got)
	}
	if got, _ := s2.askByID(reported.ID); got.Delivery != "" {
		t.Errorf("a reported one %+v", got)
	}
	// The mark is kept: a store opened again reads the same
	if s3, _ := newJobStore(dir); !s3.deliverySince.Equal(mark) {
		t.Errorf("mark %v, want %v", s3.deliverySince, mark)
	}
}

// rebindJobAgent moves the job and the asks its agent made about it, open
// or still to deliver, to the agent the server started or resumed, in one
// write; the orchestrator's asks about the job stay its own.
func TestRebindJobAgent(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	ag, err := jt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	j, _ := jt.agent.jobs.create(job{Title: "given", State: "active", CreatedBy: "%O", Agent: &ag})
	jt.addAsk(map[string]any{"text": "open", "job": j.ID})
	jt.addAsk(map[string]any{"text": "answered", "job": j.ID})
	jt.addAsk(map[string]any{"text": "of no job"})
	// The orchestrator's own question about the job
	jt.agent.jobs.changeFile(func(f *jobFile) error {
		f.Asks = append(f.Asks, ask{ID: "Q9", Text: "o", Job: j.ID, CreatedBy: "%O", State: askOpen, Updated: time.Now(),
			Agent: jobAgent{Key: "%O", Kind: "claude", PID: 9, Start: "o"}})
		return nil
	})
	// Q2 answered while the agent was away: pending
	snap := jt.f.snap
	jt.f.snap = Snapshot{Backend: snap.Backend}
	jt.answer("Q2", map[string]any{"text": "yes"})
	jt.f.snap = snap

	next := jobAgent{Key: "w1:pb", PaneID: "w1:pb", Kind: "claude", PID: 77, Start: "n", Ref: "web/2"}
	moved, err := jt.agent.jobs.rebindJobAgent(j.ID, next)
	if err != nil || moved != 2 {
		t.Fatalf("rebind = %d %v", moved, err)
	}
	for id, want := range map[string]string{"Q1": "w1:pb", "Q2": "w1:pb", "Q3": "w1:pa", "Q9": "%O"} {
		if q, _ := jt.agent.jobs.askByID(id); q.CreatedBy != want || q.Agent.Key != want {
			t.Errorf("%s: %s %+v", id, q.CreatedBy, q.Agent)
		}
	}
	if q, _ := jt.agent.jobs.askByID("Q2"); q.Delivery != deliveryPending || q.DeliveryTries != 0 {
		t.Errorf("Q2 not tried again %+v", q)
	}
	if got, _ := jt.agent.jobs.job(j.ID); got.Agent == nil || *got.Agent != next {
		t.Errorf("job agent %+v", got.Agent)
	}
	if !strings.Contains(logs.String(), `audit: job_agent_rebound job="`+j.ID+`" pane="w1:pb" asks="2"`) {
		t.Errorf("audit:\n%s", logs)
	}
	// The same again writes nothing
	if moved, err := jt.agent.jobs.rebindJobAgent(j.ID, next); err != nil || moved != 0 {
		t.Errorf("again = %d %v", moved, err)
	}
	if _, err := jt.agent.jobs.rebindJobAgent("nope", next); !errors.Is(err, errJobNotFound) {
		t.Errorf("no job: %v", err)
	}
	// The old pane, now running another agent of the same session, gets
	// none of them: the deliverer finds no w1:pb
	jt.deliverLater(time.Hour)
	for _, p := range jt.f.pasted {
		if strings.HasPrefix(p, "Q2") {
			t.Errorf("typed into the old pane %q", p)
		}
	}
}

// The route and the deliverer racing for one answer type it once.
func TestAskDeliveryRace(t *testing.T) {
	jt := newAsksTest(t)
	captureLog(t)
	for range 5 {
		jt.addAsk(map[string]any{"text": "q"})
	}
	jt.agent.jobs.now = func() time.Time { return time.Now().Add(time.Hour) }
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 20 {
			jt.agent.deliverDue(t.Context())
		}
	}()
	for _, id := range []string{"Q1", "Q2", "Q3", "Q4", "Q5"} {
		for {
			code, out := jt.answer(id, map[string]any{"text": "yes"})
			if code == 200 {
				break
			}
			if out["code"] != "ask_busy" {
				t.Fatalf("%s = %d %v", id, code, out)
			}
		}
	}
	<-done
	jt.agent.deliverDue(t.Context())
	pasted := func() []string {
		jt.f.mu.Lock()
		defer jt.f.mu.Unlock()
		return slices.Clone(jt.f.pasted)
	}
	seen := map[string]int{}
	for _, p := range pasted() {
		seen[strings.Fields(p)[0]]++
	}
	for _, id := range []string{"Q1", "Q2", "Q3", "Q4", "Q5"} {
		if seen[id] != 1 {
			t.Errorf("%s typed %d times: %q", id, seen[id], pasted())
		}
	}
	// A route holding the reservation keeps the deliverer off it
	jt.addAsk(map[string]any{"text": "q6"})
	// Under the fake's lock: the follower a delivery started reads it
	jt.f.mu.Lock()
	snap := jt.f.snap
	jt.f.snap = Snapshot{Backend: snap.Backend}
	jt.f.mu.Unlock()
	jt.answer("Q6", map[string]any{"text": "no"})
	jt.f.mu.Lock()
	jt.f.snap = snap
	jt.f.mu.Unlock()
	release, _ := jt.agent.asking.take("Q6")
	jt.agent.deliverDue(t.Context())
	if q, _ := jt.agent.jobs.askByID("Q6"); q.Delivery != deliveryPending || len(pasted()) != 5 {
		t.Errorf("delivered under a route's reservation %+v", q)
	}
	release()
}

// An agent recorded with neither a process nor a session is claimed by its
// own record, so its answer is tried, then given up on, never stuck.
func TestAskDeliveryUnidentifiedAgent(t *testing.T) {
	s, _ := newTestJobStore(t)
	q := testAsk("q")
	q.Agent.PID, q.Agent.Start = 0, ""
	q = mustAddAsk(t, s, q)
	q, _ = s.answerAsk(q.ID, q.Updated.Format(time.RFC3339Nano), "yes", 0, "", "pwa")
	self := askSelfClaim()
	for range askDeliverTries {
		if _, err := s.claimDelivery(q.ID, q.Agent, self); err != nil {
			t.Fatalf("claim: %v", err)
		}
		s.finishDelivery(q.ID, self, false, true, "ask_no_agent")
		now := s.now().Add(time.Hour)
		s.now = func() time.Time { return now }
	}
	if got, _ := s.askByID(q.ID); got.Delivery != deliveryUndeliverable {
		t.Errorf("never given up %+v", got)
	}
}

// An answer still to deliver follows the agent that continues the one that
// asked (the same process, or its conversation resumed), never an unrelated
// conversation started at that pane since, nor while another process types
// it; an open ask still follows any agent of the kind.
func TestAskRepinUndelivered(t *testing.T) {
	s, _ := newTestJobStore(t)
	base := testAsk("q")
	base.Agent.Session = "c1"
	open := mustAddAsk(t, s, base)
	q := mustAddAsk(t, s, base)
	q, _ = s.answerAsk(q.ID, q.Updated.Format(time.RFC3339Nano), "yes", 0, "", "pwa")
	other := jobAgent{Key: askKey, PaneID: "%P", Kind: "claude", PID: 9, Start: "n", Session: "c2"}
	if err := s.repinAsks(askKey, other); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.askByID(q.ID); got.Agent != q.Agent {
		t.Errorf("an unrelated conversation took the answer %+v", got.Agent)
	}
	if got, _ := s.askByID(open.ID); got.Agent != other {
		t.Errorf("the open ask stayed %+v", got.Agent)
	}
	// Another live process types it: left to it
	ppid := os.Getppid()
	start, ok := procStartTime(ppid)
	if ok {
		if _, err := s.claimDelivery(q.ID, q.Agent, askClaim{PID: ppid, ProcStart: start}); err != nil {
			t.Fatal(err)
		}
	}
	resumed := jobAgent{Key: askKey, PaneID: "%P", Kind: "claude", PID: 10, Start: "r", Session: "c1"}
	s.repinAsks(askKey, resumed)
	if got, _ := s.askByID(q.ID); ok && (got.Agent != q.Agent || got.Delivering == nil) {
		t.Errorf("a live claim was reset %+v", got)
	}
	s.finishDelivery(q.ID, askClaim{PID: ppid, ProcStart: start}, false, false, "")
	s.repinAsks(askKey, resumed)
	if got, _ := s.askByID(q.ID); got.Agent != resumed || got.Delivery != deliveryPending {
		t.Errorf("the resumed conversation did not take it %+v", got)
	}
}

// The PWA lists an answer given up on for a day, a dismissal given up on
// never: there is nothing left for the user to do about it.
func TestAskOnItsWay(t *testing.T) {
	now := time.Now()
	q := ask{State: askAnswered, AnsweredBy: "pwa", Delivery: deliveryPending, Updated: now.Add(-48 * time.Hour)}
	if !askOnItsWay(q, now) {
		t.Error("pending")
	}
	q.Delivery = deliveryUndeliverable
	if askOnItsWay(q, now) || !askOnItsWay(ask{State: askAnswered, AnsweredBy: "pwa", Delivery: deliveryUndeliverable, Updated: now.Add(-time.Hour)}, now) {
		t.Error("an answer given up on")
	}
	if askOnItsWay(ask{State: askDismissed, AnsweredBy: "pwa", Delivery: deliveryUndeliverable, Updated: now}, now) {
		t.Error("a dismissal given up on")
	}
	if askOnItsWay(ask{State: askAnswered, AnsweredBy: "pwa", Delivery: deliveryDone, Updated: now}, now) {
		t.Error("delivered")
	}
}

// The asks a job's agent made about the job go with it once it is finished,
// open ones too; an answer from the PWA only once the agent reported it (ask
// close or wait --mine), typed in or not: the agent confirms a review's answer
// from the ledger. An ask about a job still to finish stays, though the pane
// that asked has only finished jobs of its own.
func TestAskPruneJobAgent(t *testing.T) {
	s, _ := newTestJobStore(t)
	ag := jobAgent{Key: "%J", PaneID: "%J", Kind: "claude", PID: 3, Start: "j"}
	j, _ := s.create(job{Title: "t", State: "active", CreatedBy: "%O", Agent: &ag})
	q := ask{Text: "open", CreatedBy: "%J", Agent: ag, Job: j.ID}
	mustAddAsk(t, s, q)
	a := mustAddAsk(t, s, q)
	a, _ = s.answerAsk(a.ID, a.Updated.Format(time.RFC3339Nano), "yes", 0, "", "pwa")
	deliveredNow(t, s, a.ID)
	free := mustAddAsk(t, s, ask{Text: "no job", CreatedBy: "%J", Agent: ag})
	// The pane's own job, finished: the asks about the job it was given stay
	if _, err := s.create(job{Title: "own", State: "done", CreatedBy: "%J"}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.asksList(); len(list) != 3 {
		t.Fatalf("an ask about a job still to finish pruned: %+v", list)
	}
	if _, err := s.update(j.ID, "", func(j *job) error { j.State = "done"; return nil }); err != nil {
		t.Fatal(err)
	}
	list, _ := s.asksList()
	if len(list) != 2 || list[0].ID != a.ID || list[1].ID != free.ID {
		t.Fatalf("typed in, not reported: %+v", list)
	}
	if err := s.markAskReported(a.ID, "%J"); err != nil {
		t.Fatal(err)
	}
	list, _ = s.asksList()
	if len(list) != 1 || list[0].ID != free.ID {
		t.Errorf("left %+v", list)
	}
}
