package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Sending a job's failed checks to its agent: the pull requests' numbers
// and the failed checks' names, in a fixed English message, never a log
// (the agent reads those with gh itself). The user sends from the PWA, the
// orchestrator with termote agents job ci --send (after asking the user),
// and the server on its own only under a ci grant the user gave in the PWA,
// at most maxCIRounds times, each for a set of failures not sent before,
// to an agent at rest. A send is recorded before it is made (the round
// spent, the set marked sent) and undone when it fails, so no two sends of
// one set ever race.

const (
	maxCIRounds = 3
	// ciSendTries: an automatic send of one set refused this many times
	// (a draft in the box, the screen busy) is not tried again.
	ciSendTries   = 5
	ciSendBackoff = time.Minute
	// ciMessagePRs, ciMessageNames: what a message names at most.
	ciMessagePRs   = 3
	ciMessageNames = 5
	// ciBody bounds the ci route's body.
	ciBody = 1 << 10
)

var (
	errCINothingFailed  = &codedError{"ci_nothing_failed", "no check of the job's pull requests failed", http.StatusConflict}
	errJobNoAgent       = &codedError{"job_no_agent", "the job's agent does not run", http.StatusConflict}
	errReviewNothingNew = &codedError{"review_nothing_new", "no pull request of the job has a review to send", http.StatusConflict}
	// errCISkip: an automatic send has nothing to do (nothing new, no
	// grant, no round left).
	errCISkip = errors.New("nothing to send")
)

// ciMessage is the message for the failing pull requests of prs (foreign
// ones too when foreign), or "". withNames names the failed checks: a send
// from the PWA, whose user saw the names first, or from the CLI (job ci
// --send), whose orchestrator was printed them by job ci. A send under a
// ci grant names none, since a check's name is written by whoever wrote
// the workflow or the app that posts it, a third party for an upstream
// repo or an installed app, and would reach the agent with nobody reading
// it. Neither adds text the agent cannot reach: it reads them with gh pr
// checks.
func ciMessage(prs []jobPR, foreign, withNames bool, workRepo string) string {
	var failing []jobPR
	for _, p := range prs {
		if p.State == prOpen && p.Checks == ciFail && (foreign || !p.Foreign) {
			failing = append(failing, p)
		}
	}
	if len(failing) == 0 {
		return ""
	}
	var heads, reads []string
	for i, p := range failing {
		if i == ciMessagePRs {
			heads = append(heads, fmt.Sprintf("%d more pull requests", len(failing)-i))
			break
		}
		var names []string
		for k, n := range p.Failing {
			if !withNames {
				break
			}
			if k == ciMessageNames {
				names = append(names, fmt.Sprintf("(%d more)", len(p.Failing)-k))
				break
			}
			names = append(names, strconv.Quote(ciCheckName(n)))
		}
		head := "PR #" + strconv.Itoa(p.Number)
		if len(names) > 0 {
			head += ": " + strings.Join(names, ", ")
		}
		heads = append(heads, head)
		repo := ""
		if p.Repo != "" && p.Repo != workRepo {
			repo = " --repo " + p.Repo
		}
		read := "gh pr checks " + strconv.Itoa(p.Number) + repo
		if p.FailRun > 0 {
			read += " and gh run view " + strconv.FormatInt(p.FailRun, 10) + repo + " --log-failed"
		}
		reads = append(reads, read)
	}
	return "CI failed on " + strings.Join(heads, "; ") + ". Read the failures with " + strings.Join(reads, "; ") +
		", fix them and push."
}

// reviewMessage is the message for the reviews key names, of the pull
// requests prs: their numbers, how many reviews each, and the gh commands
// that read them. Never a review's text or its author's login, which a
// third party wrote: the agent reads them with gh itself.
func reviewMessage(prs []jobPR, key, workRepo string) string {
	nums, counts := reviewKeyCounts(key)
	var heads, reads []string
	shown := 0
	for _, p := range prs {
		i := slices.Index(nums, p.Number)
		// As reviewKey: another repository's pull request of that number
		// is not the one named
		if i < 0 || p.State != prOpen || p.Foreign {
			continue
		}
		if shown == ciMessagePRs {
			heads = append(heads, fmt.Sprintf("%d more pull requests", len(nums)-shown))
			break
		}
		shown++
		plural := "s"
		if counts[i] == 1 {
			plural = ""
		}
		heads = append(heads, fmt.Sprintf("PR #%d (%d review%s)", p.Number, counts[i], plural))
		r, ok := parseRepoString(p.Repo)
		if !ok {
			r, _ = parseRepoString(workRepo)
		}
		repo, host := "", ""
		if p.Repo != "" && p.Repo != workRepo {
			repo = " --repo " + p.Repo
		}
		if r.Host != "" && r.Host != "github.com" {
			host = " --hostname " + r.Host
		}
		n := strconv.Itoa(p.Number)
		read := "gh pr view " + n + repo + " --comments"
		if r.Owner != "" {
			read += " and gh api" + host + " repos/" + r.Owner + "/" + r.Name + "/pulls/" + n + "/comments"
		}
		reads = append(reads, read)
	}
	if shown == 0 {
		return ""
	}
	return "New review on " + strings.Join(heads, "; ") + ". Read them with " + strings.Join(reads, "; ") +
		". Address them and push."
}

// ciGrant is the job's ci grant in force, or nil.
func ciGrant(j *job, now time.Time) *grant {
	return jobGrantOf(j, "ci", now)
}

// reviewGrant is the job's review grant in force, or nil.
func reviewGrant(j *job, now time.Time) *grant {
	return jobGrantOf(j, "review", now)
}

// jobSend is what a send to a job's agent is about: the job's failed
// checks (ciSend) or its pull requests' new reviews (reviewSend).
type jobSend struct {
	// grant: the kind of the grant an automatic send spends.
	grant string
	// nothing: there is nothing to send.
	nothing error
	// key names what is sent; manual: a send by the user or the
	// orchestrator, which counts what an automatic one leaves out. bots:
	// the grant's, for an automatic send.
	key   func(c *jobCI, bots []string, manual bool) string
	gains func(key, before string) bool
	// mark: where the key last sent is kept.
	mark func(c *jobCI) *string
	// message is the fixed message for what key names.
	message func(c *jobCI, key string, manual bool) string
	// prs is "#12, #15" for a key; use, what a grant's use records.
	prs func(key string) string
	use func(key string) string
	// event, failedEvent: the job's history lines; sentText and failedText
	// begin their text. audit: the audit line's name.
	event, failedEvent   string
	sentText, failedText string
	audit                string
}

var ciSend = &jobSend{
	grant:       "ci",
	nothing:     errCINothingFailed,
	key:         func(c *jobCI, _ []string, manual bool) string { return ciFailKey(c.PRs, manual) },
	gains:       ciKeyGains,
	mark:        func(c *jobCI) *string { return &c.Sent },
	message:     func(c *jobCI, _ string, manual bool) string { return ciMessage(c.PRs, manual, manual, c.Repo) },
	prs:         ciKeyPRs,
	use:         func(key string) string { return strings.TrimPrefix(key, "fail:") },
	event:       "ci_sent",
	failedEvent: "ci_failed_send",
	sentText:    "sent CI failure of ",
	failedText:  "could not send the CI failure of ",
	audit:       "ci_sent",
}

var reviewSend = &jobSend{
	grant:   "review",
	nothing: errReviewNothingNew,
	// By hand every review counts: the user saw them first.
	key:     func(c *jobCI, bots []string, manual bool) string { return reviewKey(c.PRs, bots, manual) },
	gains:   reviewKeyGains,
	mark:    func(c *jobCI) *string { return &c.ReviewSent },
	message: func(c *jobCI, key string, _ bool) string { return reviewMessage(c.PRs, key, c.Repo) },
	prs:     func(key string) string { prs, _ := reviewKeyPRs(key); return prs },
	use: func(key string) string {
		nums, _ := reviewKeyCounts(key)
		var out []string
		for _, n := range nums {
			out = append(out, strconv.Itoa(n))
		}
		return strings.Join(out, ",")
	},
	event:       "review_sent",
	failedEvent: "review_failed_send",
	sentText:    "sent the reviews of ",
	failedText:  "could not send the reviews of ",
	audit:       "review_sent",
}

// jobGrantOf is the job's grant of kind in force, or nil.
func jobGrantOf(j *job, kind string, now time.Time) *grant {
	for i := range j.Grants {
		if j.Grants[i].Kind == kind && grantInForce(*j, j.Grants[i], now) {
			return &j.Grants[i]
		}
	}
	return nil
}

// sendCI sends job id's failed checks to its agent. by and via name the
// sender and how it signed in for the audit line; auto is a send under the
// job's ci grant. queued: the agent was working and took the message into
// its queue.
func (a *agentAPI) sendCI(ctx context.Context, id, by, via string, auto bool) (queued bool, saved job, err error) {
	return a.sendJob(ctx, ciSend, id, by, via, auto)
}

// sendJob sends what k names to job id's agent.
func (a *agentAPI) sendJob(ctx context.Context, k *jobSend, id, by, via string, auto bool) (queued bool, saved job, err error) {
	j, ok := a.jobs.job(id)
	if !ok || jobFinished(j.State) {
		return false, job{}, errJobNotFound
	}
	if j.Agent == nil {
		return false, j, errJobNoAgent
	}
	wr, ok := a.m.(agentWriter)
	if !ok || a.loc == nil {
		return false, j, errAgentUnsupported
	}
	text := ""
	if j.CI != nil {
		var bots []string
		if g := jobGrantOf(&j, k.grant, a.jobs.now()); auto && g != nil {
			bots = g.Bots
		}
		if key := k.key(j.CI, bots, !auto); key != "" {
			text = k.message(j.CI, key, !auto)
		}
	}
	if text == "" {
		return false, j, k.nothing
	}
	snap, err := peekSnapshot(ctx, a.m)
	if err != nil {
		return false, j, err
	}
	p, ok := findJobPane(snap, j.Agent.Key)
	if !ok {
		return false, j, errJobNoAgent
	}
	paneID := p.pane.ID
	// The message is made again under the lock, from the pull requests as
	// they are then; this one only sizes the wait, with room for a longer.
	budget := messageBudget(0, pasteGrowMost(text+text))
	unlock, err := a.lockPane(ctx, paneID, budget)
	if err != nil {
		return false, j, err
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
	defer cancel()
	// Under the pane's lock: the pane still runs the job's agent (a pane
	// reused since would get another agent's message), at rest for an
	// automatic send.
	s, err := sessionNow(ctx, wr, paneID)
	if err != nil {
		return false, j, err
	}
	if snap, err = peekSnapshot(ctx, a.m); err != nil {
		return false, j, err
	}
	if p, ok = findJobPane(snap, j.Agent.Key); !ok || p.pane.ID != paneID || !j.Agent.matches(p, s) {
		return false, j, errJobNoAgent
	}
	if auto {
		if live := a.jobLiveIn(snap, j); live.Status != "idle" || live.Background != "" {
			return false, j, errCISkip
		}
	}
	// Recorded before the send: the set marked sent, a round of the grant
	// spent. Another send of the same set finds it marked.
	now := a.jobs.now()
	use := grantUse{At: now.UTC().Format(activityTimeFormat)}
	var prevSent, key, gid, prs, msg string
	var reserveErr error
	_, wrote, err := a.jobs.setJobCI(id, func(j *job) bool {
		if j.CI == nil || j.Agent == nil || !j.Agent.matches(p, s) {
			reserveErr = errJobNoAgent
			return false
		}
		var g *grant
		var bots []string
		if auto {
			if g = jobGrantOf(j, k.grant, now); g != nil {
				bots = g.Bots
			}
		}
		key = k.key(j.CI, bots, !auto)
		if key == "" {
			reserveErr = k.nothing
			return false
		}
		mark := k.mark(j.CI)
		if auto {
			if g == nil || len(g.Uses) >= maxCIRounds || !g.Agent.matches(p, s) || !k.gains(key, *mark) {
				reserveErr = errCISkip
				return false
			}
			use.Command = k.use(key)
			g.Uses = append(g.Uses, use)
			gid = g.ID
		}
		// The message names the set that is marked sent
		msg = k.message(j.CI, key, !auto)
		prs = k.prs(key)
		prevSent, *mark = *mark, key
		text := k.sentText + prs
		if auto {
			text += " (auto)"
		}
		a.jobs.addEvent(j, k.event, text)
		return true
	})
	switch {
	case err != nil:
		return false, j, err
	case reserveErr != nil:
		return false, j, reserveErr
	case !wrote:
		return false, j, errJobNotFound
	}
	parts, _ := messageParts(msg, nil, 0)
	err = a.sendMessage(ctx, wr, paneID, s.ID, parts, nil, draftKeep)
	if err != nil && !errors.Is(err, errQueued) {
		a.undoSend(k, id, key, prevSent, gid, use.At)
		j, _ = a.jobs.job(id)
		return false, j, err
	}
	a.follower.follow(paneID)
	if auto {
		auditf(k.audit, "job", id, "prs", prs, "by", "grant", "grant", gid)
	} else {
		auditf(k.audit, "job", id, "prs", prs, "by", by, "via", via)
	}
	saved, _ = a.jobs.job(id)
	return errors.Is(err, errQueued), saved, nil
}

// ciKeyPRs is "#12, #15" for the key "fail:12@abc,15@def".
func ciKeyPRs(key string) string {
	var out []string
	for _, p := range strings.Split(strings.TrimPrefix(key, "fail:"), ",") {
		n, _, _ := strings.Cut(p, "@")
		out = append(out, "#"+n)
	}
	return strings.Join(out, ", ")
}

// undoSend gives back what a send that failed recorded: the round, and the
// mark (unless another send moved it since). A failure to write it leaves
// the round spent: the safe way round.
func (a *agentAPI) undoSend(k *jobSend, id, key, prevSent, gid, at string) {
	a.jobs.setJobCI(id, func(j *job) bool {
		if j.CI == nil {
			return false
		}
		if mark := k.mark(j.CI); *mark == key {
			*mark = prevSent
		}
		for i := range j.Grants {
			if j.Grants[i].ID == gid {
				j.Grants[i].Uses = slices.DeleteFunc(j.Grants[i].Uses, func(u grantUse) bool { return u.At == at })
			}
		}
		// The send did not happen: its line goes too
		if n := len(j.Events); n > 0 && j.Events[n-1].Kind == k.event &&
			strings.HasPrefix(j.Events[n-1].Text, k.sentText+k.prs(key)) {
			j.Events = j.Events[:n-1]
		}
		// Once for a set, however often it is tried
		text := k.failedText + k.prs(key)
		if n := len(j.Events); n == 0 || j.Events[n-1].Kind != k.failedEvent || j.Events[n-1].Text != text {
			a.jobs.addEvent(j, k.failedEvent, text)
		}
		return true
	})
}

// autoSend sends a job's new failures, then its new reviews, to its agent
// when the user gave the job a ci or a review grant, backing off while the
// agent refuses the message. One after the other, in the job's one
// sendAfter: after the failures were sent the reviews wait for a later read,
// the agent working on them.
func (p *ciPoller) autoSend(ctx context.Context, j job) {
	if j.CI == nil {
		return
	}
	now := p.a.jobs.now()
	if ciGrant(&j, now) != nil {
		sent := p.autoSendOne(ctx, j, ciSend, ciFailKey(j.CI.PRs, false), func(s *ciJobState) *sendBackoff {
			return &sendBackoff{&s.sendKey, &s.sendTries, &s.sendNext}
		})
		if sent {
			return
		}
	}
	if g := reviewGrant(&j, now); g != nil {
		p.autoSendOne(ctx, j, reviewSend, reviewKey(j.CI.PRs, g.Bots, false), func(s *ciJobState) *sendBackoff {
			return &sendBackoff{&s.reviewSendKey, &s.reviewTries, &s.reviewNext}
		})
	}
}

// sendBackoff points at a job's backoff for one kind of send.
type sendBackoff struct {
	key   *string
	tries *int
	next  *time.Time
}

// autoSendOne makes k's automatic send of key, unless it is sent already or
// refused too often; sent: the message went.
func (p *ciPoller) autoSendOne(ctx context.Context, j job, k *jobSend, key string, of func(*ciJobState) *sendBackoff) (sent bool) {
	if !k.gains(key, *k.mark(j.CI)) {
		return false
	}
	p.mu.Lock()
	s := p.state[j.ID]
	if s == nil {
		s = &ciJobState{}
		p.state[j.ID] = s
	}
	b := of(s)
	if *b.key != key {
		*b.key, *b.tries, *b.next = key, 0, time.Time{}
	}
	blocked := *b.tries >= ciSendTries || p.now().Before(*b.next)
	p.mu.Unlock()
	if blocked {
		return false
	}
	_, _, err := p.a.sendJob(ctx, k, j.ID, "grant", "", true)
	if err == nil || errors.Is(err, errCISkip) {
		return err == nil
	}
	p.mu.Lock()
	*b.tries++
	*b.next = p.now().Add(min(ciSendBackoff<<min(*b.tries-1, 4), ciMostBackoff))
	p.mu.Unlock()
	return false
}

// handleJobCI: POST /api/mux/jobs/{id}/ci {"action": "refresh" | "send" |
// "send_review"}.
func (a *agentAPI) handleJobCI(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	var in struct {
		Action string `json:"action"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, ciBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJobError(w, errJobsTooLarge)
			return
		}
		writeJobError(w, invalidJob("invalid JSON body"))
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	id := r.PathValue("id")
	if !validTemplateID(id) {
		writeJobError(w, errJobNotFound)
		return
	}
	if !a.ci.available() {
		writeJobError(w, errCIUnavailable)
		return
	}
	switch in.Action {
	case "refresh":
		j, err := a.ci.refresh(r.Context(), id)
		if err != nil {
			writeJobError(w, err)
			return
		}
		jsonOK(w, map[string]any{"job": a.viewJob(j)})
	case "send", "send_review":
		by, via := "cli", "none"
		if _, ok := authFrom(r.Context()); ok {
			by, via = auditWho(r)
		}
		k := ciSend
		if in.Action == "send_review" {
			k = reviewSend
		}
		queued, j, err := a.sendJob(r.Context(), k, id, by, via, false)
		if err != nil {
			a.writeCIError(w, err)
			return
		}
		jsonOK(w, map[string]any{"job": a.viewJob(j), "queued": queued})
	default:
		writeJobError(w, invalidJob("action is refresh, send or send_review"))
	}
}

// writeCIError answers a failed send: the job and ci codes as the job
// routes do, the agent's (input_has_draft...) as the agent routes do.
func (a *agentAPI) writeCIError(w http.ResponseWriter, err error) {
	var ce *codedError
	if errors.As(err, &ce) {
		writeJobError(w, err)
		return
	}
	a.writeFailure(w, err)
}
