package main

import (
	"context"
	"errors"
	"log"
	"os"
	"strconv"
	"sync"
	"time"
)

// Delivering an answer or a dismissal to the agent that asked (ask_store.go
// keeps it, pending, before anything is typed). The route answering or
// dismissing tries once at once; the deliverer tries again every
// askDeliverTick for each ask still pending, only while its agent is at rest
// (idle, nothing running in the background), from a snapshot it reads and
// folds into the activity tracker itself: no client needs to be open. A try
// that finds the agent busy spends nothing; one that fails (the agent is
// gone, a draft or a dialog in its box) waits askDeliverBackoff, and after
// askDeliverTries the ask is undeliverable, which the PWA shows.
//
// One try at a time for an ask in this process (the asking reservation, the
// route's too), one across processes (the claim written under the ledger's
// lock before anything is typed, checked again under the pane's lock right
// before the paste). The message always names the ask (Qn): a process that
// dies after the paste and before recording it leaves a claim the next one
// gives up on after askClaimTTL and delivers again, which the agent ignores.

// askDeliverTick: how often the deliverer looks for asks to deliver.
var askDeliverTick = 15 * time.Second

// errAskerBusy: the agent that asked works, or waits on a dialog or on
// work in the background: an automatic delivery waits, spending no try.
var errAskerBusy = errors.New("the agent that asked is busy")

// errAskDeliveryGone: the ask needs no delivery any more (delivered,
// reported, given to another agent) or another process claims it.
var errAskDeliveryGone = errors.New("the ask is not waiting for a delivery")

// askSelfClaim is this process, as a claim names it.
var askSelfClaim = sync.OnceValue(func() askClaim {
	pid := os.Getpid()
	start, _ := procStartTime(pid)
	return askClaim{PID: pid, ProcStart: start}
})

// askDelivery is how a try ended: the ask as written after it, and whether
// the message went (queued: into the agent's queue, it was working).
type askDelivery struct {
	ask       ask
	delivered bool
	queued    bool
}

// askDeliveryMessage is what the agent that asked gets: fixed English the
// skill knows, from the ask as recorded (its choice's label), and where it
// came from: an answer from a command is never "in the PWA". A review's
// answer says only that there is one: ask close prints it.
func askDeliveryMessage(q ask) string {
	where := "in the PWA"
	if q.AnsweredVia == "cli" {
		where = "over the CLI"
	}
	if q.State == askDismissed {
		return q.ID + " dismissed " + where + ": the user chose not to answer it; do not ask it again"
	}
	if q.Kind == askReview {
		// Never the verdict: any local process can type a line into the
		// box, so the agent reads the answer from the ledger.
		return q.ID + " was answered " + where + "; run termote agents ask close " + q.ID
	}
	if q.Choice > 0 {
		return q.ID + " answered " + where + " (choice " + strconv.Itoa(q.Choice) + "): " + q.Answer
	}
	return q.ID + " answered " + where + ": " + q.Answer
}

// reviewVerdict is a review's answer as ask close prints it: approved or
// changes requested, with the user's note.
func reviewVerdict(q ask) string {
	verdict := "approved"
	if q.Choice == 2 {
		verdict = "changes requested"
	}
	if q.Note != "" {
		return verdict + ": " + q.Note
	}
	return verdict
}

// deliveryErrorCode is the code recorded for a failed try: never an OS or
// backend text.
func deliveryErrorCode(err error) string {
	var ce *codedError
	if errors.As(err, &ce) {
		return ce.code
	}
	var f *agentFailure
	if errors.As(err, &f) {
		return f.code
	}
	return "agent_unavailable"
}

// deliverAsk tries to type ask id's answer or dismissal into its agent's
// box; auto (the deliverer) only while that agent is at rest. The caller
// holds the ask's reservation (a.asking).
func (a *agentAPI) deliverAsk(ctx context.Context, id string, auto bool) askDelivery {
	return a.deliverAskIn(ctx, id, auto, nil)
}

// deliverAskIn is deliverAsk with the panes the deliverer read for this
// round (snap), so a busy agent costs no read of its own; nil reads them.
func (a *agentAPI) deliverAskIn(ctx context.Context, id string, auto bool, snap *Snapshot) askDelivery {
	q, ok := a.jobs.askByID(id)
	if !ok || !q.undelivered() || q.Delivery != deliveryPending {
		return askDelivery{ask: q}
	}
	// Kept for the deliverer: its agent may be moving to another backend.
	if a.switching() != nil {
		return askDelivery{ask: q}
	}
	self := askSelfClaim()
	// Busy: nothing written, as often as the deliverer looks.
	if auto {
		if err := a.askerReady(ctx, q, snap); errors.Is(err, errAskerBusy) {
			return askDelivery{ask: q}
		}
	}
	claimed, err := a.jobs.claimDelivery(id, q.Agent, self)
	if err != nil {
		if !errors.Is(err, errNoChange) {
			log.Printf("asks: claim the delivery of %s: %v", id, err)
		}
		return askDelivery{ask: claimed}
	}
	queued, err := a.typeAskDelivery(ctx, claimed, auto, self)
	delivered := err == nil
	counted := err != nil && !errors.Is(err, errAskerBusy) && !errors.Is(err, errAskDeliveryGone)
	code := ""
	if counted {
		code = deliveryErrorCode(err)
	}
	saved, ferr := a.jobs.finishDelivery(id, self, delivered, counted, code)
	if ferr != nil && !errors.Is(ferr, errNoChange) {
		// The claim stays: after askClaimTTL another try may type it again.
		log.Printf("asks: record the delivery of %s: %v", id, ferr)
	}
	if errors.Is(ferr, errNoChange) || ferr != nil {
		saved, _ = a.jobs.askByID(id)
	}
	switch {
	case delivered:
		auditf("ask_delivered", "ask", id, "pane", claimed.Agent.PaneID, "by", deliveryBy(auto))
	case counted && saved.Delivery == deliveryUndeliverable:
		auditf("ask_undeliverable", "ask", id, "pane", claimed.Agent.PaneID, "code", code)
	}
	return askDelivery{ask: saved, delivered: delivered, queued: queued}
}

func deliveryBy(auto bool) string {
	if auto {
		return "deliverer"
	}
	return "route"
}

// askerReady reports errAskerBusy when q's agent runs in snap (read now
// when nil, folded into the activity tracker, so a status is fresh with no
// client open) and is not at rest; nil otherwise (gone counts as a try).
func (a *agentAPI) askerReady(ctx context.Context, q ask, read *Snapshot) error {
	if keptElsewhere(a.m, q.Agent.Key) {
		// Typed once Termote is back on that backend.
		return errAskerBusy
	}
	var snap Snapshot
	if read != nil {
		snap = *read
	} else {
		var err error
		if snap, err = a.freshSnapshot(ctx); err != nil {
			return nil
		}
	}
	p, ok := findJobPane(snap, q.Agent.Key)
	if !ok {
		return nil
	}
	s, err := a.session(p.pane.ID)
	if err != nil || !q.Agent.matches(p, s) {
		return nil
	}
	if !a.askerAtRest(p, s) {
		return errAskerBusy
	}
	return nil
}

// freshSnapshot reads the panes and folds them into the activity tracker.
func (a *agentAPI) freshSnapshot(ctx context.Context) (Snapshot, error) {
	gen := a.activity.begin()
	snap, err := peekSnapshot(ctx, a.m)
	if err != nil {
		return Snapshot{}, err
	}
	return a.activity.observe(gen, snap), nil
}

// askerAtRest: the agent in p waits at its prompt, with nothing it started
// running in the background, as an automatic send to a job's agent needs.
func (a *agentAPI) askerAtRest(p snapPane, s AgentSession) bool {
	switch p.status() {
	case "working":
		return false
	case "blocked":
		// Only a menu the snapshot saw may have closed since, which the
		// screen has to show.
		if !p.pane.Agent.screenMenu {
			return false
		}
		if menu, ok := a.menuNow(p.pane.ID, s); menu || !ok {
			return false
		}
	default:
		if menu, _ := a.menuNow(p.pane.ID, s); menu {
			return false
		}
	}
	return s.Agent != "claude" || a.screenBackground(p.pane.ID, false) == ""
}

// typeAskDelivery types q's message into its agent's box, once the pane is
// found to run that very agent under its lock and q is still claimed by
// self, pending. queued: the agent was working and took it into its queue.
func (a *agentAPI) typeAskDelivery(ctx context.Context, q ask, auto bool, self askClaim) (queued bool, err error) {
	wr, ok := a.m.(agentWriter)
	if !ok || a.loc == nil {
		return false, errAskNoAgent
	}
	p, err := a.askPane(ctx, q)
	if err != nil {
		return false, askAgentErr(err)
	}
	paneID := p.pane.ID
	msg := askDeliveryMessage(q)
	budget := messageBudget(0, pasteGrowMost(msg))
	unlock, err := a.lockPane(ctx, paneID, budget)
	if err != nil {
		return false, askAgentErr(err)
	}
	defer unlock()
	// Once text is pasted, the Enter must follow even if the client goes
	// away, or the text stays stranded in the input box.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
	defer cancel()
	// Under the pane's lock: the pane still runs the agent that asked (a
	// pane reused since would get another agent's answer), at rest for an
	// automatic delivery.
	s, err := sessionNow(ctx, wr, paneID)
	if err != nil {
		return false, askAgentErr(err)
	}
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return false, err
	}
	p, ok = findJobPane(snap, q.Agent.Key)
	if !ok || p.pane.ID != paneID || !q.Agent.matches(p, s) {
		return false, errAskNoAgent
	}
	if auto && !a.askerAtRest(p, s) {
		return false, errAskerBusy
	}
	// Right before the paste: still pending, still this process's to type,
	// its claim renewed so it outlasts the paste (well under askClaimTTL)
	// even after a long wait for the pane's lock.
	if err := a.jobs.renewDelivery(q.ID, q.Agent, self); err != nil {
		if !errors.Is(err, errNoChange) {
			return false, err
		}
		return false, errAskDeliveryGone
	}
	parts, _ := messageParts(msg, nil, 0)
	drafts := draftKeep
	if auto {
		drafts = draftKeepAtRest
	}
	err = a.sendMessage(ctx, wr, paneID, s.ID, parts, nil, drafts)
	if errors.Is(err, errAgentWorking) {
		return false, errAskerBusy
	}
	if err != nil && !errors.Is(err, errQueued) {
		return false, err
	}
	a.follower.follow(paneID)
	return errors.Is(err, errQueued), nil
}

// runAskDeliverer delivers the asks still pending every askDeliverTick
// until ctx ends.
func (a *agentAPI) runAskDeliverer(ctx context.Context) {
	t := time.NewTicker(askDeliverTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.deliverDue(ctx)
		}
	}
}

// deliverDue tries each ask due for a delivery, one at a time; one whose
// reservation a route holds is left to it.
func (a *agentAPI) deliverDue(ctx context.Context) {
	list, readOnly := a.jobs.asksList()
	if readOnly {
		return
	}
	now, self := a.jobs.now(), askSelfClaim()
	// The panes, read once for the round, and only when an ask is due
	var snap *Snapshot
	for _, q := range list {
		if ctx.Err() != nil {
			return
		}
		if !q.deliverable(now, self) {
			continue
		}
		if snap == nil {
			s, err := a.freshSnapshot(ctx)
			if err != nil {
				return
			}
			snap = &s
		}
		release, ok := a.asking.take(q.ID)
		if !ok {
			continue
		}
		a.deliverAskIn(ctx, q.ID, true, snap)
		release()
	}
}
