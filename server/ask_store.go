package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The orchestrator's questions for the user (asks), kept in the job ledger's
// file under its lock (job_store.go), so a question outlives a compacted
// conversation and keeps its id: Q1, Q2... from a counter that only grows.
// The orchestrator adds and closes them over the local socket (Termote
// agents ask); the user answers one in the PWA's Plan, and the server types
// the answer into the input box of the orchestrator that asked
// (ask_routes.go), or dismisses it: nothing is typed then, and wait --mine
// tells the orchestrator once.
//
// An ask belongs to the pane of the agent that added it: CreatedBy is that
// pane's activity key, as a job's is, and Agent the agent that ran there,
// which an answer from the PWA must still find there. The orchestrator that
// made or started a job asks about it, and so does the agent the job was
// given to (job.Agent).
//
// An answer or a dismissal is recorded first (Delivery pending), then typed
// into the asker's input box: by the route at once, else by the deliverer
// (ask_deliver.go) once the agent is back at rest. A delivery is claimed
// under the ledger's lock before the text is pasted, so the route, the
// deliverer and another Termote process never paste it twice at once; a
// process that dies between the paste and the record may still deliver it
// again, which the message's Qn lets the agent ignore.

const (
	askOpen     = "open"
	askAnswered = "answered"
	// askDismissed: the user chose in the PWA not to answer it.
	askDismissed = "dismissed"
	// maxAskText and maxAskChoice are in runes, maxAskAnswer in bytes: an
	// answer with its fixed prefix stays far below agentMaxText.
	maxAskText    = 500
	maxAskChoices = 6
	maxAskChoice  = 80
	maxAskAnswer  = 2 << 10
	// maxOpenAsksPerPane bounds the open asks of one orchestrator,
	// maxAsks the asks of the file (answered ones make room, oldest first).
	maxOpenAsksPerPane = 20
	maxAsks            = 200
	// askBody bounds the ask routes' bodies.
	askBody = 8 << 10
	// askReview: an ask about files of its job's worktree, answered
	// with Approve or Request changes and an optional note, by the user
	// only (canGrant).
	askReview = "review"
	// maxReviewFiles bounds the files of a review ask.
	maxReviewFiles = 20
	// The delivery of an answer or a dismissal: pending until it is typed
	// into the asker's box (delivered), or after askDeliverTries failed
	// tries, undeliverable.
	deliveryPending       = "pending"
	deliveryDone          = "delivered"
	deliveryUndeliverable = "undeliverable"
	askDeliverTries       = 5
	// askClaimTTL: a claim older than this is given up, whoever made it.
	askClaimTTL = 2 * time.Minute
)

// reviewChoices are a review ask's choices, set by the server.
var reviewChoices = []string{"Approve", "Request changes"}

// askDeliverBackoff is the wait after the nth failed try (1-based): 1, 2,
// 4, then 8 minutes.
func askDeliverBackoff(tries int) time.Duration {
	return time.Minute << min(max(tries-1, 0), 3)
}

var askIDRe = regexp.MustCompile(`^Q[1-9][0-9]{0,8}$`)

var (
	errReviewNoWorktree = &codedError{"review_no_worktree", "a review is of files in the job's worktree, and the job has none", http.StatusConflict}
	errAskNotFound      = &codedError{"ask_not_found", "no such question", http.StatusNotFound}
	errTooManyAsks      = &codedError{"too_many_asks", fmt.Sprintf("up to %d open questions for each pane, %d in all", maxOpenAsksPerPane, maxAsks), http.StatusConflict}
)

func invalidAsk(msg string) *codedError {
	return &codedError{"ask_invalid", msg, http.StatusBadRequest}
}

// askError is an ask that was answered or dismissed already (ask_closed)
// or changed since the client read it (ask_conflict). It carries the ask as
// it is, so the CLI can print the answer it has.
type askError struct {
	codedError
	ask ask
}

// Which process types an answer is the server's own business: an error
// carries the ask without its claim, as every other answer does.
func askClosed(q ask) *askError {
	q.Delivering = nil
	return &askError{codedError{"ask_closed", "the question was answered or dismissed already", http.StatusConflict}, q}
}

func askConflict(q ask) *askError {
	q.Delivering = nil
	return &askError{codedError{"ask_conflict", "the question was changed elsewhere", http.StatusConflict}, q}
}

// ask is one question of an orchestrator for the user.
type ask struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Choices []string `json:"choices,omitempty"`
	// Job: a job of the same orchestrator, unfinished when the ask was added.
	Job string `json:"job,omitempty"`
	// Machine: the id of the machine Job is on (remote_jobs.go); "" for a
	// job of this server's ledger.
	Machine   string   `json:"machine,omitempty"`
	CreatedBy string   `json:"createdBy"`
	Agent     jobAgent `json:"agent"`
	State     string   `json:"state"`
	Answer    string   `json:"answer,omitempty"`
	// Choice: the 1-based choice an answer from the PWA picked.
	Choice int `json:"choice,omitempty"`
	// AnsweredBy: pwa (the user, through the server: an answer or a
	// dismissal), agent (the orchestrator closed it: the user answered
	// somewhere else) or termote (retired by the server: what it asked no
	// longer exists, retireAsk).
	AnsweredBy string `json:"answeredBy,omitempty"`
	// Reported: wait --mine told the orchestrator of an answer or a
	// dismissal from the PWA.
	Reported bool `json:"reported,omitempty"`
	// Kind: "" for a question, review for files to review (Files, paths
	// in the job's worktree, "/"-separated).
	Kind  string   `json:"kind,omitempty"`
	Files []string `json:"files,omitempty"`
	// Hashes: the SHA-256 (hex) of each of Files, in order, as read when
	// the ask was added: an answer approves that content only.
	Hashes []string `json:"hashes,omitempty"`
	// Note: what the user wrote with a review's choice.
	Note string `json:"note,omitempty"`
	// AnsweredVia: where an answer or a dismissal from the server's routes
	// came from: pwa (a browser) or cli (the local socket, Basic auth). The
	// message typed says which: one from a command is never "in the PWA".
	AnsweredVia string `json:"answeredVia,omitempty"`
	// Delivery: pending, delivered or undeliverable, for an answer or a
	// dismissal from the routes; Delivering, the claim of the process
	// typing it now; DeliveryTries and DeliveryNext, the failed tries and
	// when the next may run; DeliveryError, the last failure's code.
	Delivery      string    `json:"delivery,omitempty"`
	Delivering    *askClaim `json:"delivering,omitempty"`
	DeliveryTries int       `json:"deliveryTries,omitempty"`
	DeliveryNext  time.Time `json:"deliveryNext,omitzero"`
	DeliveryError string    `json:"deliveryError,omitempty"`
	Created       time.Time `json:"created"`
	Updated       time.Time `json:"updated"`
}

// askClaim is a process typing an ask's answer now: its pid and start
// time (a reused pid differs) and when it claimed it.
type askClaim struct {
	PID       int       `json:"pid"`
	ProcStart string    `json:"procStart,omitempty"`
	At        time.Time `json:"at"`
}

// abandoned: the claim's process is gone (another pid, not running with that
// start time any more) or the claim is older than askClaimTTL.
func (c *askClaim) abandoned(now time.Time, self askClaim) bool {
	if c == nil || now.Sub(c.At) > askClaimTTL {
		return true
	}
	if c.PID == self.PID && c.ProcStart == self.ProcStart {
		return false
	}
	start, ok := procStartTime(c.PID)
	return !ok || c.ProcStart == "" || start != c.ProcStart
}

func (q ask) clone() ask {
	q.Choices = slices.Clone(q.Choices)
	q.Files = slices.Clone(q.Files)
	q.Hashes = slices.Clone(q.Hashes)
	if q.Delivering != nil {
		c := *q.Delivering
		q.Delivering = &c
	}
	return q
}

// undelivered: an answer or a dismissal from the routes still to type into
// the asker's box, or given up on, that wait --mine has not reported.
func (q ask) undelivered() bool {
	return q.State != askOpen && q.AnsweredBy == "pwa" && !q.Reported &&
		(q.Delivery == deliveryPending || q.Delivery == deliveryUndeliverable)
}

// deliverable: q waits for the deliverer now.
func (q ask) deliverable(now time.Time, self askClaim) bool {
	return q.undelivered() && q.Delivery == deliveryPending && !now.Before(q.DeliveryNext) && q.Delivering.abandoned(now, self)
}

func cloneAsks(list []ask) []ask {
	out := make([]ask, len(list))
	for i, q := range list {
		out[i] = q.clone()
	}
	return out
}

// askNum is n of the id Qn, or 0.
func askNum(id string) int {
	if !askIDRe.MatchString(id) {
		return 0
	}
	n, _ := strconv.Atoi(id[1:])
	return n
}

func validAskID(id string) bool { return askIDRe.MatchString(id) }

// pruneAsks drops the asks a write leaves with nothing to wait for. Once
// every job of an orchestrator (made or started by it) is finished (one with no job yet is left
// alone), its answered and dismissed asks go, but an answer or a dismissal
// from the PWA that wait --mine has not reported yet, and its open asks of a job; an open ask of no job
// stays ("what next?" asked after the last job), as does an open ask of a
// machine's job. An ask not changed since cutoff goes in any case.
func pruneAsks(f *jobFile, cutoff time.Time) {
	if len(f.Asks) == 0 {
		return
	}
	done := map[string]bool{}
	for _, j := range f.Jobs {
		fin := jobFinished(j.State)
		for _, by := range []string{j.CreatedBy, j.StartedBy} {
			if by == "" {
				continue
			}
			if prev, ok := done[by]; ok {
				done[by] = prev && fin
			} else {
				done[by] = fin
			}
		}
	}
	// The agents a finished job was given to, by job: their asks about it
	// go with it, as its owner's do. An ask about a job still to finish
	// stays whoever asked it.
	agentDone := map[string]string{}
	unfinished := map[string]bool{}
	for _, j := range f.Jobs {
		if jobFinished(j.State) && j.Agent != nil {
			agentDone[j.ID] = j.Agent.Key
		}
		if !jobFinished(j.State) {
			unfinished[j.ID] = true
		}
	}
	f.Asks = slices.DeleteFunc(f.Asks, func(q ask) bool {
		switch {
		case q.Updated.Before(cutoff):
			return true
		case q.Machine != "" && q.State == askOpen:
			// Of a machine's job, which this ledger does not hold: only
			// the cutoff (or the machine's removal) ends it.
			return false
		case !done[q.CreatedBy] && (q.Job == "" || agentDone[q.Job] != q.CreatedBy):
			return false
		case q.Job != "" && unfinished[q.Job]:
			return false
		case q.State == askAnswered || q.State == askDismissed:
			// One from a route goes once ask close or wait --mine reported
			// it: typed in is not enough, the agent confirms a review's
			// answer from the ledger
			return q.AnsweredBy != "pwa" || q.Reported
		}
		return q.Job != ""
	})
}

// askDeliveryMark, in the jobs dir, holds when a Termote that records an
// answer's delivery first opened the ledger. An older one rewriting
// jobs.json drops the fields it does not know (Delivery among them) but
// never touches this file.
const askDeliveryMark = "ask-delivery"

// loadAskDeliverySince reads the mark, writing it (now) when there is none
// or it cannot be read: a mark written again only narrows what is recovered.
func loadAskDeliverySince(dir string, now time.Time) time.Time {
	path := filepath.Join(dir, askDeliveryMark)
	if b, err := readStateFile(path); err == nil {
		if t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(b))); err == nil {
			return t
		}
	}
	now = now.UTC()
	if err := writeStateFile("jobs", dir, "jobs", path, []byte(now.Format(time.RFC3339Nano)+"\n"), false); err != nil {
		log.Printf("jobs: write %s: %v", askDeliveryMark, err)
	}
	return now
}

// recoverDeliveries has each answer or dismissal from the PWA that an
// older Termote wrote over since the mark (it lost Delivery, and was never
// reported) wait to be delivered again. One recorded before the mark was
// typed by the Termote that took it (or, a dismissal, needed no typing).
func recoverDeliveries(list []ask, since time.Time) {
	for i := range list {
		q := &list[i]
		if q.State != askOpen && q.AnsweredBy == "pwa" && !q.Reported && q.Delivery == "" && q.Updated.After(since) {
			q.pendDelivery()
		}
	}
}

// asksList returns a copy of every ask, by id, and whether a newer
// version's file makes them read-only.
func (s *jobStore) asksList() ([]ask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maybeReloadLocked()
	out := cloneAsks(s.asks)
	slices.SortFunc(out, func(a, b ask) int { return askNum(a.ID) - askNum(b.ID) })
	return out, s.readOnly
}

// askByID returns the ask with id, as the file holds it now.
func (s *jobStore) askByID(id string) (ask, bool) {
	list, _ := s.asksList()
	i := slices.IndexFunc(list, func(q ask) bool { return q.ID == id })
	if i < 0 {
		return ask{}, false
	}
	return list[i], true
}

// addAsk adds q, open, with the next id. Its job, if any, must be an
// unfinished job the same pane made or started, or one given to the very
// agent asking (q.Agent), checked under the lock; a review ask's job must
// still have the worktree its files were checked in (reviewDir).
func (s *jobStore) addAsk(q ask, reviewDir string) (ask, error) {
	err := s.changeFile(func(f *jobFile) error {
		open := 0
		for _, o := range f.Asks {
			if o.CreatedBy == q.CreatedBy && o.State == askOpen {
				open++
			}
		}
		if open >= maxOpenAsksPerPane {
			return errTooManyAsks
		}
		switch {
		case q.Machine != "":
			// A machine's job: one this pane made or started there, by
			// this server's index (the machine's ledger is read by the
			// CLI before it asks).
			if q.Job == "" || remoteOwner(f.Remote, q.Machine, q.Job) != q.CreatedBy {
				return invalidAsk("no job this pane made or started on that machine has that id")
			}
		case q.Job != "" && !slices.ContainsFunc(f.Jobs, func(j job) bool {
			return j.ID == q.Job && !jobFinished(j.State) && (j.ownedBy(q.CreatedBy) || j.Agent != nil && j.Agent.same(q.Agent))
		}):
			return invalidAsk("no unfinished job of this pane has that id")
		}
		if q.Kind == askReview {
			i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == q.Job })
			if i < 0 || f.Jobs[i].Worktree == nil || f.Jobs[i].Worktree.Dir != reviewDir {
				return errReviewNoWorktree
			}
		}
		if len(f.Asks) >= maxAsks {
			// An answer wait --mine has reported, or that never needs
			// reporting, goes before one from the PWA not reported yet;
			// never one still to deliver or being delivered.
			now := s.now()
			at := oldestAnswered(f.Asks, true, now)
			if at < 0 {
				at = oldestAnswered(f.Asks, false, now)
			}
			if at < 0 {
				return errTooManyAsks
			}
			f.Asks = slices.Delete(f.Asks, at, at+1)
		}
		// Past every id the file holds, even one a file without a counter
		// kept: an id is never given twice.
		for _, o := range f.Asks {
			f.AskSeq = max(f.AskSeq, askNum(o.ID))
		}
		f.AskSeq++
		q.ID = "Q" + strconv.Itoa(f.AskSeq)
		q.State, q.Answer, q.Choice, q.AnsweredBy, q.Reported = askOpen, "", 0, "", false
		q.Note, q.AnsweredVia, q.Delivery, q.Delivering, q.DeliveryTries, q.DeliveryNext, q.DeliveryError = "", "", "", nil, 0, time.Time{}, ""
		q.Created = s.stamp(time.Time{})
		q.Updated = q.Created
		f.Asks = append(f.Asks, q.clone())
		return nil
	})
	return q, err
}

// oldestAnswered is the index of the answered or dismissed ask changed
// longest ago (only one that needs no report with settled), or -1. One still
// to deliver, or that a live process is delivering, is never picked.
func oldestAnswered(list []ask, settled bool, now time.Time) int {
	at := -1
	for i, o := range list {
		switch {
		case o.State != askAnswered && o.State != askDismissed,
			settled && o.AnsweredBy == "pwa" && !o.Reported,
			o.undelivered() && o.Delivery == deliveryPending,
			o.Delivering != nil && now.Sub(o.Delivering.At) <= askClaimTTL:
			continue
		}
		if at < 0 || o.Updated.Before(list[at].Updated) {
			at = i
		}
	}
	return at
}

// changeAsk runs op on the ask with id (of the orchestrator key, unless key
// is "") and stamps it; op returning errNoChange writes nothing.
func (s *jobStore) changeAsk(id, key string, op func(q *ask) error) (ask, error) {
	var saved ask
	err := s.changeFile(func(f *jobFile) error {
		i := slices.IndexFunc(f.Asks, func(q ask) bool { return q.ID == id && (key == "" || q.CreatedBy == key) })
		if i < 0 {
			return errAskNotFound
		}
		if err := op(&f.Asks[i]); err != nil {
			saved = f.Asks[i].clone()
			return err
		}
		f.Asks[i].Updated = s.stamp(f.Asks[i].Updated)
		saved = f.Asks[i].clone()
		return nil
	})
	return saved, err
}

// closeAsk records that the user answered ask id of the orchestrator key
// somewhere else (answer may be empty). An answered or dismissed one is
// ask_closed, with its answer; one the PWA answered or dismissed counts as
// reported then: the orchestrator knows of it, wait --mine need not print it.
func (s *jobStore) closeAsk(id, key, answer string) (ask, error) {
	closed := false
	q, err := s.changeAsk(id, key, func(q *ask) error {
		if q.State != askOpen {
			if q.AnsweredBy != "pwa" || q.Reported {
				return askClosed(q.clone())
			}
			q.Reported, closed = true, true
			return nil
		}
		// A review is the user's to answer: the agent closes one only
		// once the user did
		if q.Kind == askReview {
			return errReviewUserOnly
		}
		q.State, q.Answer, q.Choice, q.AnsweredBy = askAnswered, answer, 0, "agent"
		return nil
	})
	if err == nil && closed {
		return q, askClosed(q)
	}
	return q, err
}

// answerAsk records the user's answer from the PWA (or a command, via),
// refusing an ask answered or dismissed already or changed since updated.
// It waits to be delivered (Delivery pending).
func (s *jobStore) answerAsk(id, updated, answer string, choice int, note, via string) (ask, error) {
	return s.changeAsk(id, "", func(q *ask) error {
		if q.State != askOpen {
			return askClosed(q.clone())
		}
		if q.Updated.Format(time.RFC3339Nano) != updated {
			return askConflict(q.clone())
		}
		q.State, q.Answer, q.Choice, q.AnsweredBy, q.Reported = askAnswered, answer, choice, "pwa", false
		q.Note, q.AnsweredVia = note, via
		q.pendDelivery()
		return nil
	})
}

// dismissAsk records that the user chose in the PWA not to answer ask id,
// refusing one answered or dismissed already or changed since updated.
// The asker is told as for an answer (Delivery pending), and wait --mine
// tells the orchestrator (reported).
func (s *jobStore) dismissAsk(id, updated, via string) (ask, error) {
	return s.changeAsk(id, "", func(q *ask) error {
		if q.State != askOpen {
			return askClosed(q.clone())
		}
		if q.Updated.Format(time.RFC3339Nano) != updated {
			return askConflict(q.clone())
		}
		q.State, q.Answer, q.Choice, q.AnsweredBy, q.Reported = askDismissed, "", 0, "pwa", false
		q.Note, q.AnsweredVia = "", via
		q.pendDelivery()
		return nil
	})
}

// retireAsk closes open ask id as dismissed by Termote itself, nothing
// typed to its agent and nothing to report: what it asked for no longer
// exists. errNoChange when it is not open.
func (s *jobStore) retireAsk(id string) (ask, error) {
	return s.changeAsk(id, "", func(q *ask) error {
		if q.State != askOpen {
			return errNoChange
		}
		q.State, q.Answer, q.Choice, q.AnsweredBy, q.Reported = askDismissed, "", 0, "termote", true
		q.Note, q.AnsweredVia = "", ""
		return nil
	})
}

// pendDelivery has q's answer or dismissal wait to be delivered, from the
// first try.
func (q *ask) pendDelivery() {
	q.Delivery, q.Delivering, q.DeliveryTries, q.DeliveryNext, q.DeliveryError = deliveryPending, nil, 0, time.Time{}, ""
}

// claimDelivery claims the delivery of ask id for self, after checking under
// the lock that it still waits for one (pending, not reported) from the
// agent ag, and that no live process claims it: errNoChange otherwise, with
// the ask as it is.
func (s *jobStore) claimDelivery(id string, ag jobAgent, self askClaim) (ask, error) {
	now := s.now()
	return s.changeAsk(id, "", func(q *ask) error {
		if !q.undelivered() || q.Delivery != deliveryPending || !q.Agent.recorded(ag) || !q.Delivering.abandoned(now, self) ||
			now.Before(q.DeliveryNext) {
			return errNoChange
		}
		c := self
		c.At = now
		q.Delivering = &c
		return nil
	})
}

// renewDelivery is the check right before the paste, as a write: ask id is
// still pending, from the agent ag and claimed by self, and the claim starts
// again now, so no other process takes it over (askClaimTTL) while this one
// types it. errNoChange otherwise.
func (s *jobStore) renewDelivery(id string, ag jobAgent, self askClaim) error {
	now := s.now()
	_, err := s.changeAsk(id, "", func(q *ask) error {
		if !q.undelivered() || q.Delivery != deliveryPending || !q.Agent.recorded(ag) || q.Delivering == nil ||
			q.Delivering.PID != self.PID || q.Delivering.ProcStart != self.ProcStart {
			return errNoChange
		}
		q.Delivering.At = now
		return nil
	})
	return err
}

// finishDelivery records how the delivery self claimed ended: delivered,
// or a failed try (code), the next one after askDeliverBackoff, the ask
// undeliverable after askDeliverTries. counted false: the agent was busy,
// no try is spent. A claim that is not self's any more changes nothing.
func (s *jobStore) finishDelivery(id string, self askClaim, delivered, counted bool, code string) (ask, error) {
	now := s.now()
	return s.changeAsk(id, "", func(q *ask) error {
		if q.Delivering == nil || q.Delivering.PID != self.PID || q.Delivering.ProcStart != self.ProcStart {
			return errNoChange
		}
		q.Delivering = nil
		switch {
		case delivered:
			q.Delivery, q.DeliveryNext, q.DeliveryError = deliveryDone, time.Time{}, ""
		case counted:
			q.DeliveryTries++
			q.DeliveryError = code
			q.DeliveryNext = now.Add(askDeliverBackoff(q.DeliveryTries))
			if q.DeliveryTries >= askDeliverTries {
				q.Delivery, q.DeliveryNext = deliveryUndeliverable, time.Time{}
			}
		}
		return nil
	})
}

// markAskReported records that wait --mine told the orchestrator key of
// the PWA's answer to ask id, or that the user dismissed it there.
func (s *jobStore) markAskReported(id, key string) error {
	_, err := s.changeAsk(id, key, func(q *ask) error {
		if q.AnsweredBy != "pwa" {
			return invalidAsk("only an answer or a dismissal from the PWA is reported")
		}
		if q.Reported {
			return errNoChange
		}
		q.Reported = true
		return nil
	})
	if errors.Is(err, errNoChange) {
		return nil
	}
	return err
}

// repinAsks gives the asks of the pane key, open or still to deliver, its
// agent now: one that cleared its conversation or resumed another (a new
// session or process) at the same pane still gets the PWA's answers. Only an
// agent of the same kind takes the open ones over; an answer still to
// deliver goes only to an agent that continues the one that asked (the same
// process after a /clear, the same conversation resumed), never into an
// unrelated conversation started there since. One given up on is tried
// again, and one another live process is typing is left to it. Nothing is
// written when nothing changes.
func (s *jobStore) repinAsks(key string, ag jobAgent) error {
	now := s.now()
	err := s.changeFile(func(f *jobFile) error {
		changed := false
		for i := range f.Asks {
			q := &f.Asks[i]
			if q.CreatedBy != key || q.Agent.Kind != ag.Kind || !(q.State == askOpen || q.undelivered()) {
				continue
			}
			if q.undelivered() && (!q.Agent.continuedBy(ag) || !q.Delivering.abandoned(now, askClaim{})) {
				continue
			}
			// The agent is there: one given up on is tried again
			if q.Agent != ag || q.Delivery == deliveryUndeliverable {
				q.Agent = ag
				if q.undelivered() {
					q.pendDelivery()
				}
				changed = true
			}
		}
		if !changed {
			return errNoChange
		}
		return nil
	})
	if errors.Is(err, errNoChange) {
		return nil
	}
	return err
}

// rebindJobAgent records that job id's agent is ag now (one the server
// started or resumed for it, in a pane it just opened), and gives ag the
// asks the job's previous agent made about it, open or still to deliver, in
// the same write: their answers go to the agent that works on the job. A
// grant of the previous agent ends. It returns how many asks moved.
func (s *jobStore) rebindJobAgent(id string, ag jobAgent) (int, error) {
	return s.rebindJobAgentWith(id, ag, nil)
}

// rebindJobAgentWith is rebindJobAgent with more changes to the job in
// the same write (op, refusing it with an error); an agent already the
// job's is written again when op is set.
func (s *jobStore) rebindJobAgentWith(id string, ag jobAgent, op func(j *job) error) (int, error) {
	moved := 0
	var ended []string
	err := s.changeFile(func(f *jobFile) error {
		moved, ended = 0, nil
		i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == id })
		if i < 0 {
			return errJobNotFound
		}
		j := &f.Jobs[i]
		if jobFinished(j.State) {
			return errJobNotFound
		}
		prev := j.Agent
		if op != nil {
			if err := op(j); err != nil {
				return err
			}
		} else if prev != nil && prev.same(ag) && *prev == ag {
			return errNoChange
		}
		for k := range f.Asks {
			q := &f.Asks[k]
			if q.Job != id || q.Machine != "" || prev == nil || !q.Agent.recorded(*prev) || !(q.State == askOpen || q.undelivered()) {
				continue
			}
			// One another live process is typing is left to it
			if q.undelivered() && !q.Delivering.abandoned(s.now(), askClaim{}) {
				continue
			}
			q.Agent, q.CreatedBy = ag, ag.Key
			if q.undelivered() {
				q.pendDelivery()
			}
			q.Updated = s.stamp(q.Updated)
			moved++
		}
		if prev != nil && !prev.same(ag) {
			ended = revokeGrants(j, s.now())
		}
		j.Agent = &ag
		s.addEvent(j, "agent", ag.Ref)
		j.Updated = s.stamp(j.Updated)
		return nil
	})
	if errors.Is(err, errNoChange) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	auditf("job_agent_rebound", "job", id, "pane", ag.PaneID, "asks", strconv.Itoa(moved))
	for _, g := range ended {
		auditf("grant_revoked", "grant", g, "job", id, "reason", "agent_changed", "by", "server")
	}
	return moved, nil
}

// validAskText cleans a question: line breaks kept, 1 to maxAskText runes.
func validAskText(t string) (string, error) {
	t = cleanJobText(t, true)
	switch n := utf8.RuneCountInString(t); {
	case n == 0:
		return "", invalidAsk("the question is empty")
	case n > maxAskText:
		return "", invalidAsk(fmt.Sprintf("the question is longer than %d characters", maxAskText))
	}
	return t, nil
}

// askLine is s on one line, cleaned.
func askLine(s string) string {
	return cleanJobText(strings.Join(strings.Fields(s), " "), false)
}

// validAskChoices cleans the choices: up to maxAskChoices, each one line of
// 1 to maxAskChoice runes, no two the same.
func validAskChoices(in []string) ([]string, error) {
	if len(in) > maxAskChoices {
		return nil, invalidAsk(fmt.Sprintf("up to %d choices", maxAskChoices))
	}
	var out []string
	for _, c := range in {
		c = askLine(c)
		switch n := utf8.RuneCountInString(c); {
		case n == 0:
			return nil, invalidAsk("a choice is empty")
		case n > maxAskChoice:
			return nil, invalidAsk(fmt.Sprintf("a choice is longer than %d characters", maxAskChoice))
		case slices.Contains(out, c):
			return nil, invalidAsk("two choices are the same")
		}
		out = append(out, c)
	}
	return out, nil
}

// validAskAnswer cleans an answer: line breaks and tabs kept, at most
// maxAskAnswer bytes; empty is the caller's to refuse.
func validAskAnswer(a string) (string, error) {
	a = cleanJobText(a, true)
	if len(a) > maxAskAnswer {
		return "", invalidAsk(fmt.Sprintf("the answer is larger than %d bytes", maxAskAnswer))
	}
	return a, nil
}
