package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
)

// The check of a job the dispatcher started whose run asks for one
// (jobRun.Check). The agent says it is done on the last line of its final
// message (jobMarkPrefix); once it is at rest, the server runs the
// repository's own check commands (worktreeSetup.startCheck) in the worktree
// it made for the job, and moves the job to review with the result. What
// keeps the work from passing is told to the agent in one of three fixed
// messages, at most checkRoundsMost of them; then the job goes to review as
// failed. Every other way it can end moves it to review too, with a code that
// says why, so no job stays active with nobody told.
//
// Only the server writes job.Check and jobDispatch.Tree: a request that
// changes the job's state, prompt or agent drops the result (dropCheck),
// never sets one. The commands are the ones the user approved with the run
// (checkSumHolds), nothing of their output goes to the agent, a push or a
// view-only client, and nothing starts while Automation is off.

// How the agent says its job ends: the last line of its newest message.
const (
	jobMarkPrefix  = "TERMOTE-JOB: "
	jobMarkDone    = "done"
	jobMarkStopped = "stopped"
)

// The states of a job's check; "" is one that waits for the agent.
const (
	checkRunning = "running"
	checkPassed  = "passed"
	checkFailed  = "failed"
	checkStopped = "stopped"
)

// Why a check ended without passing (jobCheck.Error). The first three end
// it as failed, once checkRoundsMost messages did not help.
const (
	checkErrFailed       = "check_failed"
	checkErrCommit       = "not_committed"
	checkErrNoMark       = "no_mark"
	checkErrTimedOut     = "check_timed_out"
	checkAgentStopped    = "agent_stopped"
	checkAgentGone       = "agent_gone"
	checkAgentInterrupt  = "agent_interrupted"
	checkPromptNotSent   = "prompt_not_sent"
	checkNudgeFailed     = "nudge_failed"
	checkInterrupted     = "check_interrupted"
	checkBranchChanged   = "branch_changed"
	checkSessionLive     = "session_live"
	checkWorktreeGone    = "worktree_gone"
	checkSubmodules      = "check_submodules"
	checkUnapproved      = "unapproved"
	checkNoRoom          = "check_no_room"
	checkUnapprovedEvent = "approval ended: the repository's check commands changed"
)

// The messages to the agent, by what they are about.
const (
	nudgeMark   = "mark"
	nudgeCommit = "commit"
	nudgeCheck  = "check"

	nudgePending = "pending"
	nudgeSent    = "sent"
)

const (
	// checkRoundsMost: messages sent to the agent about one job.
	checkRoundsMost = 3
	// checkSendsMost: failed sends of one message; checkLostMost: runs of
	// the check that ended without a result.
	checkSendsMost = 5
	checkLostMost  = 5
	// checkRestRounds: rounds in a row an agent shows at rest with the
	// same newest entry before its turn is judged; checkGoneRounds, those
	// it is gone before it counts as lost.
	checkRestRounds = 2
	checkGoneRounds = 4
	// checkQuiet: how long a pane somebody typed into is left alone.
	checkQuiet = 10 * time.Minute
	// checkStallAfter: a checked job with no news for this long is told to
	// the user, once.
	checkStallAfter = 6 * time.Hour
	checkGitTimeout = time.Minute
	// maxCheckMade files the check commands made are remembered.
	maxCheckMade = 200
)

// checkBeginMost bounds the last look before the commands begin, which keeps
// Automation from being turned off meanwhile. A variable for tests.
var checkBeginMost = 10 * time.Second

var (
	// checkMarkWaits: how long an agent whose turn ended without the mark
	// is left before each message: it may have reached a usage limit, which
	// nothing here can tell.
	checkMarkWaits = []time.Duration{2 * time.Minute, 15 * time.Minute, time.Hour}
	// checkSendWaits: before each next try of a message that could not be
	// typed (a draft in the box).
	checkSendWaits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute}
)

var (
	errRunCheckTemplate = runInvalid("run.check is for a job, not for a schedule or a pull request trigger")
	errJobChecking      = &codedError{"job_checking", "Termote runs the job's check now: wait for it, or end the job to stop it", http.StatusConflict}
)

// errCheckMoved: the work a check waited to run on is not there any more.
var errCheckMoved = errors.New("the work changed while the check waited")

// jobCheck is how the check of a job goes.
type jobCheck struct {
	State string `json:"state,omitempty"`
	// Rounds: messages sent to the agent; Lost: runs without a result;
	// Resumes: how often its agent, gone before it was done, was resumed.
	Rounds  int `json:"rounds,omitempty"`
	Lost    int `json:"lost,omitempty"`
	Resumes int `json:"resumes,omitempty"`
	// NoResume: the agent's pane was closed in Termote: left closed.
	NoResume bool `json:"noResume,omitempty"`
	// HeldResume: NoResume is only a finish's, for as long as it holds the job
	// (holdFinish).
	HeldResume bool `json:"heldResume,omitempty"`
	// RunID: the newest run (its log), PID and ProcStart the server it
	// runs in, Head the commit it checks, At when it started.
	RunID     string     `json:"runId,omitempty"`
	PID       int        `json:"pid,omitempty"`
	ProcStart string     `json:"procStart,omitempty"`
	Head      string     `json:"head,omitempty"`
	At        *time.Time `json:"at,omitempty"`
	// Waiting: since when a running check waits for a slot of termote gate,
	// none of its commands run yet. An older client shows it as running.
	Waiting *time.Time `json:"waiting,omitempty"`
	// TurnTS: the time of the agent's entry judged last: only a newer one
	// is judged.
	TurnTS string      `json:"turnTs,omitempty"`
	Nudge  *checkNudge `json:"nudge,omitempty"`
	// Made: untracked paths the check commands left, never counted as the
	// agent's changes.
	Made []string `json:"made,omitempty"`
	// Stalled: the time of the news the user was told is the last.
	Stalled string `json:"stalled,omitempty"`
	Error   string `json:"error,omitempty"`
}

// checkNudge is the newest message to the agent.
type checkNudge struct {
	Kind  string    `json:"kind"`
	State string    `json:"state"`
	At    time.Time `json:"at"`
	// Fails, Next: sends that failed, and when the next is tried.
	Fails int        `json:"fails,omitempty"`
	Next  *time.Time `json:"next,omitempty"`
}

func (c *jobCheck) clone() *jobCheck {
	if c == nil {
		return nil
	}
	o := *c
	if c.At != nil {
		t := *c.At
		o.At = &t
	}
	if c.Waiting != nil {
		t := *c.Waiting
		o.Waiting = &t
	}
	if c.Nudge != nil {
		n := *c.Nudge
		if n.Next != nil {
			t := *n.Next
			n.Next = &t
		}
		o.Nudge = &n
	}
	o.Made = slices.Clone(c.Made)
	return &o
}

// check is j's check, made when it has none yet (only on a store's copy).
func (j *job) check() *jobCheck {
	if j.Check == nil {
		j.Check = &jobCheck{}
	}
	return j.Check
}

// checking: j's check runs or waits, or a finish holds its place.
func (j job) checking() bool {
	return j.Check != nil && (j.Check.State == checkRunning || j.finishing())
}

// checkWaits: j's check waits for its slot, none of its commands run yet.
func (j job) checkWaits() bool { return j.checking() && j.Check.Waiting != nil }

// finishing: a finish took the place of j's check, which waited
// (finishUnchecked), and is not over.
func (j job) finishing() bool { return j.Check != nil && j.Check.Waiting != nil && j.Check.RunID == "" }

// heldAs: the finish that holds j is the one that took the place of the check of
// before, which waited, and not of a later one. When a check began to wait
// tells it from every other of the job.
func (j job) heldAs(before job) bool {
	return j.finishing() && before.checkWaits() && j.Check.Waiting.Equal(*before.Check.Waiting)
}

// holdFinish makes c the record of a finish of the server self, since at. Its
// state is not running: an older version, which does not know Waiting, would
// take that for a run lost with its server and judge the job again, in a
// worktree perhaps half taken apart. It reads a turn judged already and an
// agent nobody resumes, and so leaves the job to the user.
func (c *jobCheck) holdFinish(self askClaim, at *time.Time) {
	c.State, c.RunID, c.PID, c.ProcStart, c.Waiting = "", "", self.PID, self.ProcStart, at
	if !c.NoResume {
		c.NoResume, c.HeldResume = true, true
	}
}

// unwait ends the wait of c, or a finish's hold, with nothing run; its turn stays
// judged.
func (c *jobCheck) unwait() {
	c.State, c.RunID, c.PID, c.ProcStart, c.Waiting = "", "", 0, "", nil
	c.mayResume()
}

// mayResume takes back what a finish made of NoResume.
func (c *jobCheck) mayResume() {
	if c.HeldResume {
		c.NoResume, c.HeldResume = false, false
	}
}

// judgeAgain has the turn of cur's check judged again, nothing spent.
func judgeAgain(cur *job) { cur.Check.State, cur.Check.TurnTS = "", "" }

// goOn has the agent, resumed after it was lost, told to go on, unless
// another message already waits for it.
func (c *jobCheck) goOn(now time.Time) {
	if c.Nudge == nil || c.Nudge.State != nudgePending {
		c.Nudge = &checkNudge{Kind: nudgeMark, State: nudgePending, At: now.UTC()}
	}
}

// jobChecks is what this process remembers between two rounds.
type jobChecks struct {
	mu   sync.Mutex
	rest map[string]checkRest
	gone map[string]checkGone
	// job, run: the check this process starts or runs now, one at a time;
	// last: the job that had it last.
	job, run, last string
	// finish: the jobs a finish of this process ends the wait of, and how many
	// try to.
	finish map[string]int
}

type checkRest struct {
	ts     string
	rounds int
}

type checkGone struct {
	since  time.Time
	rounds int
}

// rested counts a round in which id's agent is at rest, its newest entry of
// ts, and reports whether it was so for checkRestRounds.
func (c *jobChecks) rested(id, ts string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rest == nil {
		c.rest = map[string]checkRest{}
	}
	r := c.rest[id]
	if r.ts != ts || r.rounds == 0 {
		r = checkRest{ts: ts}
	}
	r.rounds++
	c.rest[id] = r
	return r.rounds >= checkRestRounds
}

func (c *jobChecks) notRested(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.rest, id)
}

// lost counts a round in which id's agent is gone.
func (c *jobChecks) lost(id string, now time.Time) checkGone {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone == nil {
		c.gone = map[string]checkGone{}
	}
	g := c.gone[id]
	if g.rounds == 0 {
		g.since = now
	}
	g.rounds++
	c.gone[id] = g
	return g
}

func (c *jobChecks) notLost(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.gone, id)
}

func (c *jobChecks) isLost(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gone[id].rounds >= checkGoneRounds
}

// take keeps the one check of this process for job id.
func (c *jobChecks) take(id, run string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job != "" {
		return false
	}
	c.job, c.run, c.last = id, run, id
	return true
}

func (c *jobChecks) release() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.job, c.run = "", ""
}

// inTurn is list with the job that had the check last at its end, so one
// whose worktree cannot be read never keeps the others from theirs.
func (c *jobChecks) inTurn(list []job) []job {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := slices.IndexFunc(list, func(j job) bool { return j.ID == c.last }) + 1
	return slices.Concat(list[i:], list[:i])
}

// runs reports whether this process holds run of job id, "" being a finish.
func (c *jobChecks) runs(id, run string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.job == id && c.run == run || run == "" && c.finish[id] > 0
}

// finishes keeps job id for a finish until over is called.
func (c *jobChecks) finishes(id string) (over func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.finish == nil {
		c.finish = map[string]int{}
	}
	c.finish[id]++
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.finish[id]--; c.finish[id] == 0 {
			delete(c.finish, id)
		}
	}
}

// transcriptMark is the mark on the last line of the agent's newest message
// that is not blank, and its time; "" when a message of the user's side is
// newer, or the newest entry ends with something else than text.
func transcriptMark(entries []TranscriptEntry) (mark, ts string) {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Role == "user" {
			return "", ""
		}
		if e.Role != "assistant" {
			continue
		}
		for k := len(e.Parts) - 1; k >= 0; k-- {
			p := e.Parts[k]
			if p.Kind == "thinking" || p.Kind == "text" && strings.TrimSpace(p.Text) == "" {
				continue
			}
			if p.Kind != "text" || p.Clipped {
				return "", ""
			}
			if mark = markLine(p.Text); mark == "" {
				return "", ""
			}
			return mark, e.TS
		}
		// Nothing written in it (a row of usage only): the one before.
	}
	return "", ""
}

// markLine is the mark text's last line that is not blank holds, alone but
// for the marks Markdown sets code or bold in.
func markLine(text string) string {
	text = strings.TrimSpace(text)
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		text = text[i+1:]
	}
	v, ok := strings.CutPrefix(strings.Trim(strings.TrimSpace(text), "`*"), jobMarkPrefix)
	if ok && (v == jobMarkDone || v == jobMarkStopped) {
		return v
	}
	return ""
}

// transcriptUser is the newest message of the user's side.
func transcriptUser(entries []TranscriptEntry) (ts, text string) {
	for i := len(entries) - 1; i >= 0; i-- {
		if e := entries[i]; e.Role == "user" {
			return e.TS, entryText(e)
		}
	}
	return "", ""
}

// transcriptStopped is when the user stopped the turn the transcript ends
// with (Esc in the terminal among the ways), "" when it does not end so.
func transcriptStopped(entries []TranscriptEntry) string {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Role != "note" {
			return ""
		}
		switch entryText(e) {
		case "Interrupted", "Tool interrupted":
			return e.TS
		}
	}
	return ""
}

func entryText(e TranscriptEntry) string {
	var b strings.Builder
	for _, p := range e.Parts {
		if p.Kind == "text" {
			b.WriteString(p.Text)
			b.WriteByte('\n')
		}
	}
	return strings.TrimSpace(b.String())
}

// checkSumHolds: j's run asks for no check, or its approval names the check
// commands its repository has now.
func (a *agentAPI) checkSumHolds(j job) bool {
	if j.Run == nil || !j.Run.Check {
		return true
	}
	sum := a.setup.checkSum(j.Repo)
	return sum != "" && j.Run.Approval != nil && j.Run.Approval.CheckSum == sum
}

// endCheckApprovals ends the approval of each job still to do whose check
// commands are not the approved ones any more, and tells the user.
func (a *agentAPI) endCheckApprovals() {
	list, _ := a.jobs.jobs()
	for _, j := range list {
		if j.State != "todo" || j.leasing() || j.Run == nil || !j.Run.Check || !runApproved(j) || a.checkSumHolds(j) {
			continue
		}
		_, err := a.jobs.update(j.ID, "", func(cur *job) error {
			if cur.State != "todo" || cur.leasing() || cur.Run == nil || cur.Run.Approval == nil ||
				cur.Run.Approval.CheckSum != j.Run.Approval.CheckSum {
				return errNoChange
			}
			cur.Run.Approval = nil
			a.jobs.addEvent(cur, "run", checkUnapprovedEvent)
			return nil
		})
		if err != nil {
			continue
		}
		auditf("job_run_unapproved", "job", j.ID, "reason", "check_changed")
		a.tellCheck(j.ID)
	}
}

// tellCheck tells the user that job id needs them: its id only.
func (a *agentAPI) tellCheck(id string) {
	if a.checkNeedsUser != nil {
		a.checkNeedsUser(id)
	}
}

// checkWatched: the server judges j's turns: it is at work with the agent
// the dispatcher gave it.
func checkWatched(j job) bool {
	return j.Run != nil && j.Run.Check && j.State == "active" && j.Agent != nil && j.Dispatch != nil && !j.leasing() &&
		!j.Dispatch.Prompt && j.Dispatch.AgentKey != "" && j.Dispatch.AgentKey == j.Agent.Key
}

// checkPending: a turn of j's agent that ends is the server's to judge, not
// yet the orchestrator's or the user's.
func (a *agentAPI) checkPending(f jobFile, j job) bool {
	return checkWatched(j) && a.dispatch != nil && a.dispatch.cfg.get().Enabled && len(jobOpenAsks(f.Asks, j.ID)) == 0 &&
		a.dispatchApproved(j)
}

// checkSettled: j's newest turn, ended at agentTS, was judged already and
// the job then given back: nothing is judged until the agent has a newer one.
func (j job) checkSettled(agentTS string) bool {
	c := j.Check
	return c != nil && !j.checking() && c.State == "" && c.Nudge == nil && c.TurnTS != "" && !tsAfter(agentTS, c.TurnTS)
}

// checkPendingNow is checkPending with what j's agent does now: a turn judged
// already, the job then given back, is nobody's but the user's.
func (a *agentAPI) checkPendingNow(f jobFile, j job, live jobLive) bool {
	return a.checkPending(f, j) && !(live.Status == "idle" && live.Background == "" && j.checkSettled(live.LastTS))
}

// canResume: a lost agent is resumed once, and only while a message is left
// to tell it to go on.
func (c jobCheck) canResume() bool {
	return c.Resumes == 0 && !c.NoResume && c.Rounds < checkRoundsMost
}

// checkResumes: j's agent was lost before the job was done, and is to be
// resumed, once.
func (a *agentAPI) checkResumes(j job) bool {
	return checkWatched(j) && !j.checking() && (j.Check == nil || j.Check.canResume()) &&
		a.dispatch.checks.isLost(j.ID)
}

// checkRound judges every checked job once. Only while Automation is on: a
// run going on ends on its own (runCheck).
func (a *agentAPI) checkRound(ctx context.Context, snap Snapshot, s dispatchSettings) {
	f, ok := a.jobs.file()
	if !ok {
		return
	}
	for _, j := range a.dispatch.checks.inTurn(f.Jobs) {
		if ctx.Err() != nil {
			return
		}
		if checkWatched(j) {
			a.checkJob(ctx, snap, s, f, j)
		}
	}
}

// settleLostChecks takes back each run no process holds any more. While
// Automation is off too, or its job would show it as running for good;
// nothing is started here.
func (a *agentAPI) settleLostChecks(ctx context.Context) {
	list, _ := a.jobs.jobs()
	for _, j := range list {
		if checkWatched(j) && j.checking() && !a.dispatch.checks.runs(j.ID, j.Check.RunID) && !otherServerRuns(*j.Check) {
			if j.finishing() {
				// How far that finish came nobody knows: the user's.
				a.settleRun(j.ID, "", func(cur *job) {
					cur.Check.unwait()
					a.jobs.addEvent(cur, "check", "did not run: the server stopped while the job was being finished")
					cur.State = "review"
					a.jobs.addEvent(cur, "state", "review")
				})
				continue
			}
			if j.checkWaits() {
				// Nothing ran, so nothing is lost.
				a.settleRun(j.ID, j.Check.RunID, judgeAgain)
				continue
			}
			a.lostCheck(ctx, j, j.Check.RunID)
		}
	}
}

func (a *agentAPI) checkJob(ctx context.Context, snap Snapshot, s dispatchSettings, f jobFile, j job) {
	now, ck := a.jobs.now(), &a.dispatch.checks
	c := jobCheck{}
	if j.Check != nil {
		c = *j.Check
	}
	if j.checking() {
		return
	}
	if askHolds(f.Asks, j.ID) {
		// The user's turn, or an answer on its way to the agent.
		ck.notRested(j.ID)
		ck.notLost(j.ID)
		return
	}
	if !a.dispatchApproved(j) {
		a.stopCheck(j.ID, checkUnapproved)
		return
	}
	if j.Dispatch.PromptAt == nil {
		code := checkPromptNotSent
		if j.Dispatch.Error == checkAgentGone {
			code = checkAgentGone
		}
		a.stopCheck(j.ID, code)
		return
	}
	news := newest(*j.Dispatch.PromptAt, timeOf(c.At))
	if c.Nudge != nil {
		news = newest(news, c.Nudge.At)
	}
	live := a.jobLiveIn(snap, j)
	switch live.Status {
	case "unknown":
		a.checkStall(j, news)
		return
	case "gone":
		ck.notRested(j.ID)
		g := ck.lost(j.ID, now)
		if g.rounds < checkGoneRounds {
			return
		}
		if !c.canResume() || j.Dispatch.Failed || j.Agent.Session == "" || !a.unattendedSupport(j.Run.Kind).resume {
			a.stopCheck(j.ID, checkAgentGone)
			return
		}
		// nextDispatch resumes it once the machine has room.
		a.checkStall(j, newest(news, g.since))
		return
	}
	ck.notLost(j.ID)
	var sum transcriptSummary
	atRest := live.Status == "idle" && live.Background == ""
	if atRest || now.Sub(news) >= checkStallAfter {
		var err error
		if sum, err = a.summarizePane(live.PaneID); err != nil {
			a.checkStall(j, news)
			return
		}
		news = newest(news, parseTS(sum.agentTS))
		a.checkStall(j, news)
	}
	if !atRest {
		ck.notRested(j.ID)
		return
	}
	if !ck.rested(j.ID, sum.agentTS) {
		return
	}
	if sum.mark != "" && tsAfter(sum.markTS, c.TurnTS) {
		if sum.mark == jobMarkStopped {
			a.stopCheckAt(j.ID, checkAgentStopped, sum.markTS)
			return
		}
		if t := j.Dispatch.Tree; t != nil && a.setup != nil && a.setup.runs != nil {
			if _, busy := a.setup.runs.running(t.Dir); busy {
				// A setup there, the start's or one the user runs again: after it.
				return
			}
		}
		run := newSetupRunID()
		if ck.take(j.ID, run) {
			go func() {
				defer ck.release()
				a.runCheck(ctx, j, run, sum.markTS)
			}()
		}
		return
	}
	if sum.stoppedTS != "" && tsAfter(sum.stoppedTS, c.TurnTS) {
		// Stopped by the user in the terminal: theirs to go on with, and
		// told as such once they leave it so.
		if now.Sub(newest(news, parseTS(sum.stoppedTS))) >= checkQuiet {
			a.stopCheckAt(j.ID, checkAgentInterrupt, sum.stoppedTS)
		}
		return
	}
	typed := typedByOthers(j, sum)
	if typed && now.Sub(newest(news, parseTS(sum.userTS))) < checkQuiet {
		return
	}
	if c.Nudge != nil && c.Nudge.State == nudgePending {
		a.sendCheckNudge(ctx, snap, s, j)
		return
	}
	if j.checkSettled(sum.agentTS) {
		return
	}
	if now.Sub(news) < checkMarkWaits[min(c.Rounds, len(checkMarkWaits)-1)] {
		return
	}
	if c.Rounds >= checkRoundsMost {
		a.stopCheckAt(j.ID, checkErrNoMark, sum.agentTS)
		return
	}
	a.updateCheck(j.ID, func(cur *job) error {
		cc := cur.check()
		if cur.checking() || cc.State != "" || cc.TurnTS != c.TurnTS || cc.Rounds != c.Rounds {
			return errNoChange
		}
		cc.TurnTS = sum.agentTS
		cc.Nudge = &checkNudge{Kind: nudgeMark, State: nudgePending, At: now.UTC()}
		return nil
	})
}

// typedByOthers: the newest message in j's agent's pane is neither the
// prompt nor one of the check's.
func typedByOthers(j job, sum transcriptSummary) bool {
	at := parseTS(sum.userTS)
	return !at.IsZero() && at.After(j.Dispatch.PromptAt.Add(time.Minute)) && !strings.HasPrefix(sum.userText, checkNudgePrefix)
}

func parseTS(ts string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}
	}
	return t
}

func timeOf(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func newest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// otherServerRuns: another server that still lives runs c's check.
func otherServerRuns(c jobCheck) bool {
	self := askSelfClaim()
	if c.PID == 0 || c.PID == self.PID {
		return false
	}
	start, ok := procStartTime(c.PID)
	return ok && c.ProcStart != "" && start == c.ProcStart
}

// checkStall tells the user, once, that nothing happened on j since news.
func (a *agentAPI) checkStall(j job, news time.Time) {
	mark := news.UTC().Format(activityTimeFormat)
	if a.jobs.now().Sub(news) < checkStallAfter || j.Check != nil && j.Check.Stalled == mark {
		return
	}
	if a.updateCheck(j.ID, func(cur *job) error {
		cur.check().Stalled = mark
		a.jobs.addEvent(cur, "check", "nothing new for "+checkStallAfter.String())
		return nil
	}) {
		auditf("job_check_stalled", "job", j.ID)
		a.tellCheck(j.ID)
	}
}

// updateCheck writes job id under op while the server still judges it, and
// reports whether it was written.
func (a *agentAPI) updateCheck(id string, op func(*job) error) bool {
	_, err := a.jobs.update(id, "", func(j *job) error {
		if !checkWatched(*j) {
			return errNoChange
		}
		return op(j)
	})
	if err != nil && !errors.Is(err, errNoChange) && !errors.Is(err, errJobNotFound) {
		log.Printf("job check %s: %v", id, err)
	}
	return err == nil
}

// stopCheck ends job id's check without a pass and moves the job to review.
func (a *agentAPI) stopCheck(id, code string) { a.stopCheckAt(id, code, "") }

// stopCheckAt is stopCheck naming the entry judged last.
func (a *agentAPI) stopCheckAt(id, code, turnTS string) {
	var done job
	if a.updateCheck(id, func(j *job) error {
		if j.checking() {
			return errNoChange
		}
		a.endCheck(j, code, turnTS)
		done = j.clone()
		return nil
	}) {
		auditCheckDone(done)
	}
}

// endCheck writes how j's check ended (code "" is a pass) and moves j to
// review; the store's onReview tells the user.
func (a *agentAPI) endCheck(j *job, code, turnTS string) {
	c := j.check()
	c.Error, c.Nudge, c.PID, c.ProcStart, c.Waiting = code, nil, 0, "", nil
	if turnTS != "" {
		c.TurnTS = turnTS
	}
	text := "passed at " + shortSHA(c.Head)
	switch code {
	case "":
		c.State = checkPassed
	case checkErrFailed, checkErrTimedOut, checkErrCommit, checkErrNoMark:
		c.State, text = checkFailed, "failed: "+code
	default:
		c.State, text = checkStopped, "stopped: "+code
	}
	a.jobs.addEvent(j, "check", text)
	j.State = "review"
	a.jobs.addEvent(j, "state", "review")
}

func auditCheckDone(j job) {
	auditf("job_check_done", "job", j.ID, "state", j.Check.State, "code", j.Check.Error, "run", j.Check.RunID,
		"head", shortSHA(j.Check.Head), "round", j.Check.Rounds)
}

func shortSHA(sha string) string { return sha[:min(len(sha), 12)] }

// lostCheck takes back run of job id, which ended without a result (the
// server stopped, HEAD moved under it): the turn is judged again, and no
// round is spent; after checkLostMost of them the check stops. The files the
// commands left are remembered as after any run, or the agent would be told
// to commit them.
func (a *agentAPI) lostCheck(ctx context.Context, j job, run string) {
	id := j.ID
	var made []string
	if t := j.Dispatch.Tree; t != nil && a.files != nil {
		// The agent at rest on the same turn made none of them.
		if head, _, all, _, err := a.treeAfterCheck(ctx, *t, j.Repo, j.check().Made); err == nil && head == j.Check.Head &&
			!a.turnMoved(ctx, j, j.Check.TurnTS) {
			made = all
		}
	}
	var done *job
	a.updateCheck(id, func(j *job) error {
		if !j.checking() || j.Check.RunID != run {
			return errNoChange
		}
		c := j.Check
		if made != nil {
			c.Made = made
		}
		c.Lost++
		if c.Lost >= checkLostMost {
			a.endCheck(j, checkInterrupted, "")
			d := j.clone()
			done = &d
			return nil
		}
		c.State, c.TurnTS, c.PID, c.ProcStart, c.Waiting = "", "", 0, "", nil
		a.jobs.addEvent(j, "check", "the run ended without a result: it runs again")
		return nil
	})
	if done != nil {
		auditCheckDone(*done)
	}
}

// turnMoved: j's agent is not at rest on the message of ts any more: it works
// again, or somebody wrote to it. One that is gone left its work as it is,
// one that cannot be read counts as moved.
func (a *agentAPI) turnMoved(ctx context.Context, j job, ts string) bool {
	moved, err := a.turnRead(ctx, j, ts)
	return err != nil || moved
}

// turnRead is turnMoved, telling one that cannot be read apart.
func (a *agentAPI) turnRead(ctx context.Context, j job, ts string) (moved bool, err error) {
	snap, err := a.freshSnapshot(ctx)
	if err != nil {
		return false, err
	}
	live := a.jobLiveIn(snap, j)
	switch live.Status {
	case "gone":
		return false, nil
	case "idle":
	case "unknown":
		return false, errors.New("the agent's session cannot be read")
	default:
		return true, nil
	}
	sum, err := a.summarizePane(live.PaneID)
	if err != nil {
		return false, err
	}
	return sum.mark != jobMarkDone || sum.markTS != ts, nil
}

// runCheck judges job j's work, its agent done at turn: the worktree first,
// then, once the check has a slot, its commands (as run), then what they
// were run on again.
func (a *agentAPI) runCheck(ctx context.Context, j job, run, turn string) {
	t := j.Dispatch.Tree
	if t == nil || a.files == nil {
		a.stopCheckAt(j.ID, checkWorktreeGone, turn)
		return
	}
	head, problem, err := a.checkTree(ctx, *t, j.Repo, j.check().Made)
	switch {
	case err != nil:
		// git was slow or could not read it: the next round tries again,
		// and checkStall speaks up when that goes on.
		log.Printf("job check %s: %v", j.ID, err)
		return
	case problem == checkErrCommit:
		a.failRound(j.ID, "", nudgeCommit, checkErrCommit, turn, nil)
		return
	case problem != "":
		a.stopCheckAt(j.ID, problem, turn)
		return
	}
	self := askSelfClaim()
	var off <-chan struct{}
	// Before the lock: it reads where the repository is, from a disk that may
	// not answer. The update sees an approval taken back since.
	if !a.dispatchApproved(j) {
		log.Printf("job check %s: %v", j.ID, errDispatchUnapproved)
		return
	}
	err = a.dispatch.whileOn(func() error {
		off = a.dispatch.off
		saved, err := a.jobs.updateIn(j.ID, "", func(f *jobFile, cur *job) error {
			if askHolds(f.Asks, j.ID) || !checkWatched(*cur) || cur.checking() || cur.Agent.Session != j.Agent.Session || !reflect.DeepEqual(cur.Run, j.Run) ||
				runDigest(*cur) != runDigest(j) {
				return errNoChange
			}
			at := a.jobs.now().UTC()
			c := cur.check()
			c.State, c.RunID, c.PID, c.ProcStart, c.Head = checkRunning, run, self.PID, self.ProcStart, head
			c.TurnTS, c.Nudge, c.Error = turn, nil, ""
			if a.checkGate != nil {
				c.Waiting = &at
				return nil
			}
			a.checkStarted(cur)
			return nil
		})
		if err == nil {
			j = saved
		}
		return err
	})
	if err != nil {
		if !errors.Is(err, errNoChange) {
			log.Printf("job check %s: %v", j.ID, err)
		}
		return
	}
	var wait func(context.Context, io.Writer, func() bool) setupSlot
	var waited error // why the commands did not begin; written before the run ends
	if a.checkGate == nil {
		auditCheckStarted(j)
	} else {
		wait = func(ctx context.Context, lg io.Writer, begin func() bool) setupSlot {
			slot, err := a.checkGate.wait(ctx, t.Dir, off, lg)
			if err != nil {
				waited = err
				return nil
			}
			if waited = a.beginCheck(ctx, j, off, begin); waited != nil {
				slot.close()
				return nil
			}
			slot.begun()
			return slot
		}
	}
	if _, err := a.setup.startCheck(run, j.Repo, t.Dir, t.Branch, j.Run.Approval.CheckSum, wait); err != nil {
		log.Printf("job check %s: start: %v", j.ID, err)
		switch {
		case errors.Is(err, errCheckMissing):
			a.settleRun(j.ID, run, func(cur *job) { a.endCheck(cur, checkUnapproved, "") })
		case errors.Is(err, errSetupRunning):
			// A setup the user runs again: after it.
			a.settleRun(j.ID, run, judgeAgain)
		default:
			a.lostCheck(ctx, j, run)
		}
		return
	}
	if !a.checkRuns(j.ID, run) {
		// Ended between the record and the start: its stop found no run.
		a.setup.runs.stopRun(run)
	}
	m := a.setup.runs.wait(ctx, run)
	if ctx.Err() != nil {
		// The server stops: the next one finds the run lost.
		return
	}
	if waited != nil {
		log.Printf("job check %s: %v", j.ID, waited)
		a.settleRun(j.ID, run, func(cur *job) {
			if errors.Is(waited, errCheckNoRoom) {
				a.endCheck(cur, checkNoRoom, "")
				return
			}
			judgeAgain(cur)
			if errors.Is(waited, errCheckMoved) {
				a.jobs.addEvent(cur, "check", "the work changed while it waited: judged again")
			}
		})
		return
	}
	code := ""
	switch m.State {
	case setupOK:
	case setupFailed:
		code = checkErrFailed
	case setupTimedOut:
		code = checkErrTimedOut
	default:
		a.lostCheck(ctx, j, run)
		return
	}
	after, branch, made, changed, err := a.treeAfterCheck(ctx, *t, j.Repo, j.check().Made)
	if err == nil && a.turnMoved(ctx, j, turn) {
		// Files may have changed under the commands: the agent's next turn
		// is judged instead, and nothing is spent.
		a.settleRun(j.ID, run, func(cur *job) {
			judgeAgain(cur)
			a.jobs.addEvent(cur, "check", "its agent went on meanwhile: judged again after its turn")
		})
		return
	}
	if err != nil || after != head {
		// Not what the commands ran on.
		log.Printf("job check %s: HEAD after the run: %v (moved: %t)", j.ID, err, err == nil)
		a.lostCheck(ctx, j, run)
		return
	}
	switch {
	case branch != t.Branch:
		a.settleRun(j.ID, run, func(cur *job) { a.endCheck(cur, checkBranchChanged, "") })
	case code == "" && changed:
		// The commands passed on files the commit does not have (they
		// rewrote some of them): the agent commits those, or undoes them.
		a.failRound(j.ID, run, nudgeCommit, checkErrCommit, turn, made)
	case code != "":
		a.failRound(j.ID, run, nudgeCheck, code, turn, made)
	case !a.dispatchApproved(j):
		a.settleRun(j.ID, run, func(cur *job) { a.endCheck(cur, checkUnapproved, "") })
	default:
		a.settleRun(j.ID, run, func(cur *job) { a.endCheck(cur, "", "") })
	}
}

// checkStarted records in cur that the commands of its check begin.
func (a *agentAPI) checkStarted(cur *job) {
	at := a.jobs.now().UTC()
	cur.Check.At, cur.Check.Waiting = &at, nil
	a.jobs.addEvent(cur, "check", "started at "+shortSHA(cur.Check.Head))
}

func auditCheckStarted(j job) {
	auditf("job_check_started", "job", j.ID, "run", j.Check.RunID, "head", shortSHA(j.Check.Head), "round", j.Check.Rounds)
}

// checkLooked runs between beginCheck's two looks. A variable for tests.
var checkLooked = func() {}

// beginCheck has the commands of j's check, which waited, begin: only on the
// work, the approval and the turn it was recorded for, and while Automation is
// on, and was all along (off, closed once it is turned off). The look and the
// step from waiting to running are one with respect to Automation turned off,
// a change to the job, a question about it and an end of the wait.
func (a *agentAPI) beginCheck(ctx context.Context, j job, off <-chan struct{}, begin func() bool) error {
	t, c := *j.Dispatch.Tree, *j.Check
	// All of the worktree, which may take a while, before the lock.
	// Beside this, as the disk may be gone while the slot is held.
	type tree struct{ head, problem string }
	read, stop := context.WithTimeout(ctx, checkGitTimeout)
	now, err := gateTry(read, checkLooks, "worktree of job "+j.ID, func() (tree, error) {
		head, problem, err := a.checkTree(read, t, j.Repo, c.Made)
		return tree{head, problem}, err
	})
	stop()
	if err != nil {
		return err
	}
	if head, problem := now.head, now.problem; head != c.Head || problem != "" {
		return errCheckMoved
	}
	checkLooked()
	return a.dispatch.whileOn(func() error {
		select {
		case <-off:
			return errCheckUnwaited
		default:
		}
		ctx, cancel := context.WithTimeout(ctx, checkBeginMost)
		defer cancel()
		// Beside this, which only waits so long: a read may wait for others of
		// a transcript, or for a disk, that take no notice of ctx.
		now, err := gateTry(ctx, checkLooks, "job "+j.ID, func() (job, error) { return a.lastLook(ctx, j) })
		if err != nil {
			return err
		}
		saved, err := a.jobs.updateIn(j.ID, "", func(f *jobFile, cur *job) error {
			if askHolds(f.Asks, j.ID) || !checkWatched(*cur) || !cur.checkWaits() || cur.Check.RunID != c.RunID ||
				!reflect.DeepEqual(cur.Run, now.Run) || runDigest(*cur) != runDigest(j) || !begin() {
				return errCheckUnwaited
			}
			a.checkStarted(cur)
			return nil
		})
		if err == nil {
			auditCheckStarted(saved)
		}
		return err
	})
}

// checkLooks are the looks of beginCheck and of a finish that did not come back,
// whose time is that of their context.
var checkLooks = newGateLooks(time.Hour)

// lastLook reads what the check of j, which has its slot, is to run on: errors
// say what is not as recorded. It returns the job as it is now.
func (a *agentAPI) lastLook(ctx context.Context, j job) (job, error) {
	now, ok := a.jobs.job(j.ID)
	if !ok || !a.dispatchApproved(now) {
		return now, errDispatchUnapproved
	}
	if head, err := a.treeHead(ctx, j.Dispatch.Tree.Dir); err != nil {
		return now, err
	} else if head != j.Check.Head {
		return now, errCheckMoved
	}
	moved, err := a.turnRead(ctx, j, j.Check.TurnTS)
	if err == nil && moved {
		err = errCheckMoved
	}
	return now, err
}

// askHolds: a question about job id is the user's to answer, or its answer is on
// its way to the agent: nothing is judged or run before.
func askHolds(asks []ask, id string) bool {
	return len(jobOpenAsks(asks, id)) > 0 || askPending(asks, id)
}

// checkRuns: run is still the check going on of job id.
func (a *agentAPI) checkRuns(id, run string) bool {
	list, _ := a.jobs.jobs()
	return slices.ContainsFunc(list, func(j job) bool { return j.ID == id && j.checking() && j.Check.RunID == run })
}

// settleRun writes the end of run of job id, unless the job changed since.
func (a *agentAPI) settleRun(id, run string, op func(*job)) {
	var done job
	if a.updateCheck(id, func(j *job) error {
		if !j.checking() || j.Check.RunID != run {
			return errNoChange
		}
		op(j)
		j.Check.PID, j.Check.ProcStart, j.Check.Waiting = 0, "", nil
		done = j.clone()
		return nil
	}) && done.State == "review" {
		auditCheckDone(done)
	}
}

// failRound records that job id's work did not pass (code) and has the agent
// told so (kind), or ends the check once it was told checkRoundsMost times.
// run names the run that failed, "" for work that was never run.
func (a *agentAPI) failRound(id, run, kind, code, turn string, made []string) {
	var done job
	if a.updateCheck(id, func(j *job) error {
		c := j.check()
		if run == "" && (c.State != "" || j.checking()) || run != "" && (c.State != checkRunning || c.RunID != run) {
			return errNoChange
		}
		c.PID, c.ProcStart, c.TurnTS = 0, "", turn
		if made != nil {
			c.Made = made
		}
		if c.Rounds >= checkRoundsMost {
			a.endCheck(j, code, turn)
			done = j.clone()
			return nil
		}
		c.State, c.Error = "", code
		c.Nudge = &checkNudge{Kind: kind, State: nudgePending, At: a.jobs.now().UTC()}
		a.jobs.addEvent(j, "check", fmt.Sprintf("did not pass: %s", code))
		done = j.clone()
		return nil
	}) && (run != "" || done.State == "review") {
		auditCheckDone(done)
	}
}

// checkNudgePrefix begins every message of the check, which tells them from
// what a person types into the pane.
const checkNudgePrefix = "Termote check of job "

// checkNudgeText is the message of kind to j's agent, the n-th: fixed text,
// the job's id and n, never a command, an output or a name of the
// repository's.
func checkNudgeText(j job, kind string, n int) string {
	what := "Your last message did not say whether the work is done. Go on with the task if anything is left."
	switch kind {
	case nudgeCommit:
		what = "The work is not committed: the worktree has changes that are not in a commit, or there is no commit since the job started. " +
			"Commit what belongs to the task, and leave out files the worktree came with."
	case nudgeCheck:
		what = "The repository's check commands did not pass on your last commit. " +
			"`termote worktree-setup show` prints them: run them here, fix what fails and commit the fix. Do not weaken a check to make it pass."
	}
	return fmt.Sprintf("%s%s, message %d of %d: %s When all of the work is done and committed, end your final message with a last line that says exactly `%s%s`; if you cannot go further, end it with `%s%s`.",
		checkNudgePrefix, j.ID, n, checkRoundsMost, what, jobMarkPrefix, jobMarkDone, jobMarkPrefix, jobMarkStopped)
}

// sendCheckNudge types the message that waits for j's agent, at rest in snap.
// A message found in its transcript already (typed, and not recorded before
// the server stopped) is recorded, never typed again.
func (a *agentAPI) sendCheckNudge(ctx context.Context, snap Snapshot, s dispatchSettings, j job) {
	n := *j.Check.Nudge
	now := a.jobs.now()
	if n.Next != nil && now.Before(*n.Next) {
		return
	}
	if u := a.planLimits.gateUse(); u.Known && u.Highest >= float64(s.PlanPercent) {
		return
	}
	p, ok := findJobPane(snap, j.Agent.Key)
	if !ok {
		return
	}
	ag, err := a.session(p.pane.ID)
	if err != nil || !j.Agent.matches(p, ag) || !a.askerAtRest(p, ag) {
		return
	}
	text := checkNudgeText(j, n.Kind, j.Check.Rounds+1)
	typed, err := a.typedSince(ag, n.At.Add(-time.Minute), text)
	if err != nil {
		return
	}
	if typed {
		a.nudgeDone(j.ID, n, "")
		return
	}
	err = a.typeCheckNudge(ctx, p, j, n, text)
	switch {
	case err == nil || errors.Is(err, errQueued):
		a.follower.follow(p.pane.ID)
		auditf("job_check_nudged", "job", j.ID, "pane", p.pane.ID, "kind", n.Kind, "round", j.Check.Rounds+1)
		a.nudgeDone(j.ID, n, "")
	case errors.Is(err, errAskerBusy) || errors.Is(err, errAgentWorking) || errors.Is(err, errNoChange):
		// Not the time: nothing is spent.
	default:
		a.nudgeDone(j.ID, n, deliveryErrorCode(err))
	}
}

// typedSince: a message holding text is in s's transcript, written after at,
// looked for back to at (a few pages at most).
func (a *agentAPI) typedSince(s AgentSession, at time.Time, text string) (bool, error) {
	before := ""
	for range 10 {
		res, err := a.readCached(s, "", before)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(res.Entries, func(e TranscriptEntry) bool {
			return e.Role == "user" && parseTS(e.TS).After(at) && strings.Contains(entryText(e), text)
		}) {
			return true, nil
		}
		if res.Before == "" || slices.ContainsFunc(res.Entries, func(e TranscriptEntry) bool {
			t := parseTS(e.TS)
			return !t.IsZero() && t.Before(at)
		}) {
			break
		}
		before = res.Before
	}
	return false, nil
}

// typeCheckNudge types text into j's agent's box under the pane's lock, once
// the pane still runs that agent at rest and the job still waits for n.
func (a *agentAPI) typeCheckNudge(ctx context.Context, p snapPane, j job, n checkNudge, text string) error {
	wr, ok := a.m.(agentWriter)
	if !ok {
		return errNoChange
	}
	budget := messageBudget(0, pasteGrowMost(text))
	unlock, err := a.lockPane(ctx, p.pane.ID, budget)
	if err != nil {
		return err
	}
	defer unlock()
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
	defer cancel()
	now, err := sessionNow(sctx, wr, p.pane.ID)
	if err != nil {
		return err
	}
	if !j.Agent.matches(p, now) || !a.askerAtRest(p, now) {
		return errAskerBusy
	}
	// A change that ends the job waits for the line, or is seen here.
	defer a.dispatch.typingLock(j.ID)()
	f, _ := a.jobs.file()
	i := slices.IndexFunc(f.Jobs, func(o job) bool { return o.ID == j.ID })
	if i < 0 || !checkWatched(f.Jobs[i]) || !sameNudge(f.Jobs[i].Check, n) || !a.checkPending(f, f.Jobs[i]) {
		return errNoChange
	}
	parts, _ := messageParts(text, nil, 0)
	return a.sendMessage(sctx, wr, p.pane.ID, now.ID, parts, nil, draftKeepAtRest)
}

func sameNudge(c *jobCheck, n checkNudge) bool {
	return c != nil && c.State == "" && c.Nudge != nil && c.Nudge.State == nudgePending && c.Nudge.Kind == n.Kind && c.Nudge.At.Equal(n.At)
}

// nudgeDone records a send of n: sent, which spends a round, or failed with
// code, which spends none and ends the check after checkSendsMost.
func (a *agentAPI) nudgeDone(id string, n checkNudge, code string) {
	var done *job
	a.updateCheck(id, func(j *job) error {
		c := j.Check
		if !sameNudge(c, n) {
			return errNoChange
		}
		now := a.jobs.now().UTC()
		if code == "" {
			c.Rounds++
			c.Nudge = &checkNudge{Kind: n.Kind, State: nudgeSent, At: now}
			a.jobs.addEvent(j, "check", fmt.Sprintf("told the agent (%s, %d of %d)", n.Kind, c.Rounds, checkRoundsMost))
			return nil
		}
		c.Nudge.Fails++
		if c.Nudge.Fails >= checkSendsMost {
			a.endCheck(j, checkNudgeFailed, "")
			d := j.clone()
			done = &d
			return nil
		}
		next := now.Add(checkSendWaits[min(c.Nudge.Fails, len(checkSendWaits))-1])
		c.Nudge.Next = &next
		return nil
	})
	if code != "" {
		auditf("job_check_nudge_failed", "job", id, "code", code)
	}
	if done != nil {
		auditCheckDone(*done)
	}
}

// dropCheck drops the result of j's check once a request changed the job
// (before is the job as it was): its state, its prompt or its agent. A
// finished job keeps what the check said of it. cli: a command changed it,
// which an agent runs too: what was spent on the same agent and prompt stays
// spent. It returns the run going on that is to be stopped, "" for none.
func (j *job) dropCheck(before job, cli bool) string {
	if j.Check == nil {
		return ""
	}
	if before.finishing() {
		// The finish holds the job as long as Automation would judge it.
		defer func(at *time.Time, by askClaim) {
			if checkWatched(*j) {
				j.check().holdFinish(by, at)
			}
		}(j.Check.Waiting, askClaim{PID: j.Check.PID, ProcStart: j.Check.ProcStart})
	}
	sameAgent := j.Agent == nil && before.Agent == nil || j.Agent != nil && before.Agent != nil && *j.Agent == *before.Agent
	if j.State == before.State && j.Prompt == before.Prompt && sameAgent {
		return ""
	}
	old, run := j.Check, ""
	if j.checking() {
		run = old.RunID
	}
	if jobFinished(j.State) && !j.checking() && sameAgent && j.Prompt == before.Prompt {
		return ""
	}
	j.Check = nil
	if sameAgent && (old.TurnTS != "" || cli) {
		// What was judged stays so: only a newer turn is judged again. The
		// files the commands left are still theirs.
		j.Check = &jobCheck{TurnTS: old.TurnTS, Made: old.Made}
		if cli && j.Prompt == before.Prompt {
			j.Check.Rounds, j.Check.Lost, j.Check.Resumes, j.Check.NoResume = old.Rounds, old.Lost, old.Resumes, old.NoResume && !old.HeldResume
		}
	}
	return run
}

// stopCheckRun stops run, "" for none.
func (a *agentAPI) stopCheckRun(run string) {
	if run != "" && a.setup != nil && a.setup.runs != nil {
		a.setup.runs.stopRun(run)
	}
}

// otherTree: t is not the worktree a checked, unfinished j was started in.
func otherTree(j job, t *jobTree) bool {
	if t == nil || j.Run == nil || !j.Run.Check || jobFinished(j.State) {
		return false
	}
	own := j.Dispatch
	return own == nil || own.Tree == nil || t.Branch != own.Tree.Branch || !sameAllowPath(t.Dir, own.Tree.Dir)
}

// checkedPanes are the keys of the panes match takes in the last snapshot
// that run the agent of a job the server checks.
func (a *agentAPI) checkedPanes(match func(snapPane) bool) []string {
	if a == nil || a.jobs == nil {
		return nil
	}
	list, _ := a.jobs.jobs()
	var keys []string
	var snap *Snapshot
	for _, j := range list {
		if !checkWatched(j) {
			continue
		}
		if snap == nil {
			s, _ := a.activity.lastSnapshot()
			snap = &s
		}
		if p, ok := findJobPane(*snap, j.Agent.Key); ok && match(p) {
			keys = append(keys, j.Agent.Key)
		}
	}
	return keys
}

// checkedPanesClosed records that the panes of keys were closed in Termote:
// their agents are not resumed.
func (a *agentAPI) checkedPanesClosed(keys []string) {
	for _, j := range a.checkedJobs(keys) {
		a.updateCheck(j.ID, func(cur *job) error {
			c := cur.check()
			c.NoResume, c.HeldResume = true, false // the user's, whatever a finish does
			return nil
		})
	}
}

// checkedPaneStopped ends the check of the job whose agent's turn was
// stopped in paneID: the user or an orchestrator wants it to stop.
func (a *agentAPI) checkedPaneStopped(paneID string) {
	for _, j := range a.checkedJobs(a.checkedPanes(func(p snapPane) bool { return p.pane.ID == paneID })) {
		a.stopCheck(j.ID, checkAgentInterrupt)
	}
}

func (a *agentAPI) checkedJobs(keys []string) []job {
	if len(keys) == 0 {
		return nil
	}
	list, _ := a.jobs.jobs()
	return slices.DeleteFunc(list, func(j job) bool { return !checkWatched(j) || !slices.Contains(keys, j.Agent.Key) })
}

// closingGroup finds the checked jobs whose agents are in group id; what it
// returns, run once the group closed, records that.
func (a *agentAPI) closingGroup(id string) func() {
	checked := a.checkedPanes(func(p snapPane) bool { return p.group.ID == id })
	return func() { a.checkedPanesClosed(checked) }
}
