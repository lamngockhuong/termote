package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ciPoller follows the pull requests of every unfinished job in the
// background, with the user's gh (gh_runner.go), whether a client is open
// or not, so a failed check or a merge can be pushed. Where a job's pull
// requests are asked is worked out once from its worktree, or from its
// agent's folder for a job without one, and kept on the job: a job whose
// agent left is still followed. Each read is one write of the ledger,
// which decides there (under jobs.lock) whether something is new: a push
// only follows a write that succeeded, and a set of failures already
// pushed is never pushed again, a restart included.

const (
	ciTick         = 10 * time.Second
	ciEvery        = 60 * time.Second
	ciPendingEvery = 20 * time.Second
	ciSlowEvery    = 5 * time.Minute
	ciMostBackoff  = 15 * time.Minute
	// ciQuietAfter: a job without a pull request this long after it was
	// made is read every ciSlowEvery.
	ciQuietAfter = 30 * time.Minute
	// ciRefreshGap: a refresh of one job within this long of its last read
	// gets that read.
	ciRefreshGap = 10 * time.Second
	// ciRefreshPerMinute gh calls a server's refreshes make in a minute, a
	// refresh that needs none counted as one.
	ciRefreshPerMinute = 30
	// ciRefreshShare: the refreshes of an hour together stay within this
	// many gh calls, a third of ghHourBudget: with the triggers' half
	// (prPollShare) also spent, a sixth is left to follow the jobs. One job
	// with one pull request refreshed every ciRefreshGap stays within it.
	ciRefreshShare = ghHourBudget / 3
	// ciRefreshSpare: the gh calls a read makes now and then: the hosts gh
	// has a login for, the login, the default branch, and a list or view
	// asked again without a field an older gh does not know.
	ciRefreshSpare = 4
	ciDefaultTTL   = time.Hour
	// ciRefreshMost bounds a refresh's read.
	ciRefreshMost = 90 * time.Second
	// ciTargetTTL: where a folder's pull requests are asked is read again
	// after this long (git runs a few times for it).
	ciTargetTTL = 2 * time.Minute
	ciNoneKey   = "none"
)

type ciPoller struct {
	a   *agentAPI
	gh  *ghRunner
	git *gitRunner
	// resolve is the files routes' root resolver (rootResolver.resolve).
	resolve func(ctx context.Context, dir string) (filesRoot, error)
	// sshHost is the host ssh connects to for an SSH remote's host (an
	// alias of ~/.ssh/config), "" when it cannot tell; nil asks nothing.
	sshHost func(ctx context.Context, host string) string
	now     func() time.Time

	// onFailed, onMerged are told the id of a job whose checks failed anew
	// or whose pull requests all merged or closed, after the write.
	onFailed func(id string)
	onMerged func(id string)
	// onReviewed is told the id of a job whose pull requests have a review
	// not pushed before, after the write.
	onReviewed func(id string)
	// afterRead runs after a read was written (the CI grant, job_ci_send.go).
	afterRead func(ctx context.Context, j job)

	mu        sync.Mutex
	state     map[string]*ciJobState
	defaults  map[string]ciDefault
	targets   map[string]ciTargetAt
	refreshes []*ciRefresh
	off       bool
	// issueLists: the open issues of each repository (job_issue.go);
	// searchBy, searches: the issue searches each client and the server
	// made lately.
	issueLists *ttlCache[[]jobIssueItem]
	searchBy   map[string]time.Time
	searches   []time.Time
}

type ciJobState struct {
	next    time.Time
	fails   int
	checked time.Time
	// running is closed when the job's read in flight ends.
	running chan struct{}
	// sendKey, sendTries, sendNext: the set of failures an automatic send
	// tries, how often the agent refused it, and when to try again.
	sendKey   string
	sendTries int
	sendNext  time.Time
	// reviewSendKey, reviewTries, reviewNext: the same for the reviews.
	reviewSendKey string
	reviewTries   int
	reviewNext    time.Time
	// sending: an automatic send of the job runs
	sending bool
}

// ciRefresh is a refresh made lately and the gh calls it takes: the most it
// may make (ciRefreshCalls) while it runs, then those it made, as if all
// were made when it ended (at), so none is forgotten too early.
type ciRefresh struct {
	running bool
	at      time.Time
	calls   int
}

type ciDefault struct {
	name string
	at   time.Time
}

func newCIPoller(a *agentAPI, files *filesAPI, dir string) *ciPoller {
	p := &ciPoller{a: a, gh: newGhRunner(dir), git: files.git, resolve: files.roots.resolve, sshHost: sshHostName,
		now: time.Now, state: map[string]*ciJobState{}, defaults: map[string]ciDefault{}, targets: map[string]ciTargetAt{}}
	p.afterRead = p.autoSend
	return p
}

// available: the server follows pull requests.
func (p *ciPoller) available() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.off
}

// checkedAt is when a job's pull requests were last read (or tried), kept
// in memory only.
func (p *ciPoller) checkedAt(id string) time.Time {
	if p == nil {
		return time.Time{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.state[id]; s != nil {
		return s.checked
	}
	return time.Time{}
}

// run reads the due jobs every ciTick until ctx ends.
func (p *ciPoller) run(ctx context.Context) {
	t := time.NewTicker(ciTick)
	defer t.Stop()
	for {
		p.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// tick starts a read of every unfinished job that is due and not being
// read; gh's own semaphore bounds how many run at once.
func (p *ciPoller) tick(ctx context.Context) {
	if !p.available() {
		return
	}
	list, readOnly := p.a.jobs.jobs()
	if readOnly {
		p.stop("the job ledger was saved by a newer Termote")
		return
	}
	now := p.now()
	live := map[string]bool{}
	var due []job
	p.mu.Lock()
	for _, j := range list {
		if jobFinished(j.State) {
			continue
		}
		live[j.ID] = true
		s := p.state[j.ID]
		if s == nil {
			s = &ciJobState{}
			p.state[j.ID] = s
		}
		if s.running == nil && !now.Before(s.next) {
			s.running = make(chan struct{})
			due = append(due, j)
		}
	}
	for id, s := range p.state {
		if !live[id] && s.running == nil {
			delete(p.state, id)
		}
	}
	p.mu.Unlock()
	var wg sync.WaitGroup
	for _, j := range due {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.readClaimed(ctx, j)
		}()
	}
	wg.Wait()
}

func (p *ciPoller) stop(why string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.off {
		log.Printf("ci: pull requests are not followed any more: %s", why)
		p.off = true
	}
}

// readClaimed reads job j, whose running channel the caller made, then
// sets when it is due next.
func (p *ciPoller) readClaimed(ctx context.Context, j job) {
	id := j.ID
	saved, err := p.read(ctx, j)
	p.mu.Lock()
	s := p.state[id]
	if s == nil {
		s = &ciJobState{}
		p.state[id] = s
	}
	now := p.now()
	s.checked = now
	switch {
	case errors.Is(err, errCIBusy):
		s.next = now.Add(ciEvery)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// Cut short: no failure of the job's, read at the next tick.
	case err != nil:
		s.fails++
		s.next = now.Add(min(ciEvery<<min(s.fails, 6), ciMostBackoff))
	default:
		s.fails = 0
		s.next = now.Add(ciNextRead(saved, now))
	}
	if s.running != nil {
		close(s.running)
		s.running = nil
	}
	p.mu.Unlock()
}

// ciNextRead is how long until j's pull requests are read again.
func ciNextRead(j job, now time.Time) time.Duration {
	sum := ciSummary(j.CI)
	switch {
	case sum == nil && now.Sub(j.Created) > ciQuietAfter, sum != nil && sum.AllMerged:
		return ciSlowEvery
	case j.CI != nil && slices.ContainsFunc(j.CI.PRs, func(pr jobPR) bool { return pr.State == prOpen && pr.Checks == ciPending }):
		return ciPendingEvery
	}
	return ciEvery
}

// ciRefreshCalls is the most gh calls a refresh of j makes: its branch's
// list, one per pull request attached by number, and the spare.
func ciRefreshCalls(j job) int {
	n := 1 + ciRefreshSpare
	if j.CI != nil {
		n += len(j.CI.Pins)
	}
	return n
}

// takeRefresh reserves up to calls gh calls for a refresh, until endRefresh;
// nil when the refreshes running and those ended in the last minute or hour
// leave no room for them. Under p.mu.
func (p *ciPoller) takeRefresh(now time.Time, calls int) *ciRefresh {
	p.refreshes = slices.DeleteFunc(p.refreshes, func(r *ciRefresh) bool { return !r.running && r.at.Before(now.Add(-time.Hour)) })
	minute, hour := calls, calls
	for _, r := range p.refreshes {
		hour += r.calls
		if r.running || !r.at.Before(now.Add(-time.Minute)) {
			minute += max(r.calls, 1)
		}
	}
	if minute > ciRefreshPerMinute || hour > ciRefreshShare {
		return nil
	}
	r := &ciRefresh{running: true, at: now, calls: calls}
	p.refreshes = append(p.refreshes, r)
	return r
}

// endRefresh keeps, of what r reserved, the calls it made.
func (p *ciPoller) endRefresh(r *ciRefresh, made int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r.running, r.at, r.calls = false, p.now(), made
}

// refresh reads job id now (or waits for the read in flight) and returns
// it as that read left it, a ci_* error included.
func (p *ciPoller) refresh(ctx context.Context, id string) (job, error) {
	if !p.available() {
		return job{}, errCIUnavailable
	}
	// The job the calls are reserved for is the one read: a pull request
	// attached meanwhile waits for the next read.
	known, ok := p.a.jobs.job(id)
	if !ok {
		return job{}, errJobNotFound
	}
	p.mu.Lock()
	s := p.state[id]
	if s == nil {
		s = &ciJobState{}
		p.state[id] = s
	}
	now := p.now()
	if w := s.running; w != nil {
		p.mu.Unlock()
		select {
		case <-w:
		case <-ctx.Done():
			return job{}, ctx.Err()
		}
		j, _ := p.a.jobs.job(id)
		return j, nil
	}
	if !s.checked.IsZero() && now.Sub(s.checked) < ciRefreshGap {
		p.mu.Unlock()
		j, _ := p.a.jobs.job(id)
		return j, nil
	}
	taken := p.takeRefresh(now, ciRefreshCalls(known))
	if taken == nil {
		p.mu.Unlock()
		return job{}, errCIBusy
	}
	s.running = make(chan struct{})
	p.mu.Unlock()
	// The read ends even when the client leaves: a cut one would read as a
	// failure of the job's.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ciRefreshMost)
	defer cancel()
	rctx, made := countGhCalls(rctx)
	p.readClaimed(rctx, known)
	p.endRefresh(taken, int(made.Load()))
	j, ok := p.a.jobs.job(id)
	if !ok {
		return job{}, errJobNotFound
	}
	return j, nil
}

// ciTarget is where a job's pull requests are asked.
type ciTarget struct {
	repo, push ghRepo
	branch     string
	// byBranch: pull requests are looked for by the branch (not the
	// repository's default branch).
	byBranch bool
}

// read reads job j's pull requests and writes what changed.
func (p *ciPoller) read(ctx context.Context, j job) (job, error) {
	id := j.ID
	if jobFinished(j.State) {
		return j, nil
	}
	t, err := p.target(ctx, j)
	if err != nil && errors.Is(err, errCIWait) {
		return j, nil
	}
	var prs []jobPR
	if err == nil {
		prs, err = p.pullRequests(ctx, j, t)
	}
	var pushFail, pushMerged, pushReview bool
	saved, wrote, werr := p.a.jobs.setJobCI(id, func(j *job) bool {
		before := j.CI.clone()
		c := j.CI.clone()
		if c == nil {
			c = &jobCI{}
		}
		if err != nil {
			code := ciErrorCode(err)
			if code == "" || code == c.Error {
				return false
			}
			c.Error = code
			j.CI = c
			return true
		}
		// What the job is followed by changed while gh ran: this read is
		// another branch's.
		if j.Worktree == nil && c.Branch != "" && c.Branch != t.branch {
			return false
		}
		// Kept only once it is a branch of the job's own: a pane still on
		// the default branch is read again from its folder next time.
		if j.Worktree == nil && t.byBranch {
			c.Branch = t.branch
		}
		c.Repo, c.Push, c.Error = t.repo.String(), t.push.String(), ""
		// A pull request detached while gh ran stays detached.
		c.PRs = keptPRs(prs, c)
		pushFail, pushMerged = ciTransition(c, p.a.jobs, j)
		pushReview = reviewTransition(c, p.a.jobs, j)
		if reflect.DeepEqual(before, c) {
			return false
		}
		j.CI = c
		return true
	})
	if werr != nil {
		if errors.Is(werr, errJobsNewer) {
			p.stop("the job ledger was saved by a newer Termote")
		}
		log.Printf("ci: write job %s: %v", id, werr)
		return j, werr
	}
	if !wrote {
		saved, _ = p.a.jobs.job(id)
	}
	if pushFail && p.onFailed != nil {
		p.onFailed(id)
	}
	if pushMerged && p.onMerged != nil {
		p.onMerged(id)
	}
	if pushReview && p.onReviewed != nil {
		p.onReviewed(id)
	}
	if err == nil && p.afterRead != nil {
		p.sendAfter(ctx, saved)
	}
	return saved, err
}

// sendAfter runs afterRead (the automatic send, which can wait for the
// pane's lock and a paste) apart from the reads, one per job at a time, so
// a slow pane holds up neither the other jobs' reads nor a refresh.
func (p *ciPoller) sendAfter(ctx context.Context, j job) {
	p.mu.Lock()
	s := p.state[j.ID]
	if s == nil {
		s = &ciJobState{}
		p.state[j.ID] = s
	}
	if s.sending {
		p.mu.Unlock()
		return
	}
	s.sending = true
	p.mu.Unlock()
	go func() {
		defer func() {
			p.mu.Lock()
			s.sending = false
			p.mu.Unlock()
		}()
		p.afterRead(context.WithoutCancel(ctx), j)
	}()
}

// ciTransition moves c.Notified to what c's pull requests show now and
// adds the job's history line; it says what to push. The first read of a
// job only sets the mark, so an upgrade pushes nothing old.
func ciTransition(c *jobCI, s *jobStore, j *job) (fail, merged bool) {
	sum := ciSummary(c)
	key := ciFailKey(c.PRs, true)
	first := c.Notified == ""
	switch {
	case sum != nil && sum.AllMerged:
		if c.Notified != ciMergedKey && !first {
			merged = true
			s.addEvent(j, "ci", "all pull requests merged or closed")
		}
		c.Notified = ciMergedKey
	case key != "":
		if !first && ciKeyGains(key, c.Notified) {
			fail = true
			s.addEvent(j, "ci", ciFailText(c.PRs))
		}
		c.Notified = key
	default:
		c.Notified = ciNoneKey
	}
	return fail, merged
}

// reviewTransition moves c.ReviewNotified to the reviews c's pull requests
// have now, whoever wrote them, and adds the job's history line; it says
// whether to push. As with ciTransition, the first read only sets the mark.
func reviewTransition(c *jobCI, s *jobStore, j *job) bool {
	key := reviewKey(c.PRs, nil, true)
	first := c.ReviewNotified == ""
	if key == "" {
		c.ReviewNotified = ciNoneKey
		return false
	}
	gains := !first && reviewKeyGains(key, c.ReviewNotified)
	if gains {
		prs, _ := reviewKeyPRs(newReviews(key, c.ReviewNotified))
		s.addEvent(j, "review", "new review on "+prs)
	}
	c.ReviewNotified = key
	return gains
}

// newReviews is the part of key that before does not name, a key too.
func newReviews(key, before string) string {
	had := map[string]bool{}
	for _, p := range strings.Split(strings.TrimPrefix(before, "review:"), ",") {
		had[p] = true
	}
	var parts []string
	for _, p := range strings.Split(strings.TrimPrefix(key, "review:"), ",") {
		if !had[p] {
			parts = append(parts, p)
		}
	}
	return "review:" + strings.Join(parts, ",")
}

// ciFailText is "CI failed on #12: lint, e2e; #15: build".
func ciFailText(prs []jobPR) string {
	var parts []string
	for _, pr := range prs {
		if pr.State == prOpen && pr.Checks == ciFail {
			parts = append(parts, "#"+strconv.Itoa(pr.Number)+": "+strings.Join(pr.Failing, ", "))
		}
	}
	return "CI failed on " + strings.Join(parts, "; ")
}

// pullRequests reads the job's pull requests: those of its branch (opened
// from the pushed repo, and a closed one only when made after the job, and
// none the user detached), then each one attached by number.
func (p *ciPoller) pullRequests(ctx context.Context, j job, t ciTarget) ([]jobPR, error) {
	var out []jobPR
	var excluded []int
	if j.CI != nil {
		excluded = j.CI.Excluded
	}
	if t.byBranch {
		list, err := p.gh.listPRs(ctx, t.repo, t.branch)
		if err != nil {
			return nil, err
		}
		for _, g := range list {
			pr, ok := toJobPR(g, t.repo, t.push)
			if !ok || pr.Foreign || (pr.State != prOpen && g.CreatedAt.Before(j.Created)) || slices.Contains(excluded, pr.Number) {
				continue
			}
			out = append(out, pr)
		}
	}
	var pins []int
	if j.CI != nil {
		pins = j.CI.Pins
	}
	for _, n := range pins {
		if i := slices.IndexFunc(out, func(pr jobPR) bool { return pr.Number == n }); i >= 0 {
			out[i].Pinned = true
			continue
		}
		g, err := p.gh.viewPR(ctx, t.repo, n)
		if errors.Is(err, errPRNotFound) {
			// No such pull request in the repo: nothing to show for it
			// (the PWA lists the number to detach it).
			continue
		}
		if err != nil {
			return nil, err
		}
		if pr, ok := toJobPR(g, t.repo, t.push); ok {
			pr.Pinned = true
			out = append(out, pr)
		}
	}
	slices.SortStableFunc(out, func(a, b jobPR) int { return b.Number - a.Number })
	if len(out) > maxJobPRs {
		out = out[:maxJobPRs]
	}
	return out, nil
}

var (
	errCIWait        = errors.New("nothing to read yet")
	errCIUnavailable = &codedError{"ci_unavailable", "pull requests are not followed on this server", http.StatusServiceUnavailable}
	remoteNameRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`)
)

// target works out where j's pull requests are asked: from its worktree
// while the folder is there, else from what was kept; for a job without a
// worktree, from its agent's folder the first time, then from what was
// kept; for a job with neither, only its pinned pull requests, from its
// repository's main checkout. errCIWait: nothing known yet (the agent's
// folder is not read yet).
func (p *ciPoller) target(ctx context.Context, j job) (ciTarget, error) {
	var dir, branch string
	switch {
	case j.Worktree != nil:
		branch = j.Worktree.Branch
		if fi, err := os.Stat(j.Worktree.Dir); err == nil && fi.IsDir() {
			dir = j.Worktree.Dir
		}
	case j.CI != nil && j.CI.Branch != "" && j.CI.Repo != "":
		branch = j.CI.Branch
	case j.Agent != nil:
		snap, err := peekSnapshot(ctx, p.a.m)
		if err != nil {
			return ciTarget{}, errCIWait
		}
		live := p.a.jobLiveIn(snap, j)
		if live.Dir == "" || live.Status == "gone" || live.Status == "unknown" {
			return ciTarget{}, errCIWait
		}
		dir = live.Dir
	default:
		if j.CI == nil || len(j.CI.Pins) == 0 {
			return ciTarget{}, errCIWait
		}
		if j.Repo == "" {
			return ciTarget{}, errNoRepo
		}
		// Pull requests pinned to a job not started yet (a trigger's): read
		// by number from its repository's, no branch of its own to list.
		repo, err := p.issueRepo(ctx, j.Repo)
		if err != nil {
			return ciTarget{}, err
		}
		return ciTarget{repo: repo, push: repo}, nil
	}
	t := ciTarget{branch: branch}
	if dir != "" {
		if jobDirTooWide(dir, p.a.home) {
			return ciTarget{}, errNoRepo
		}
		var err error
		t, err = p.targetIn(ctx, dir, branch)
		if err != nil {
			return ciTarget{}, err
		}
	} else {
		r, ok1 := parseRepoString(ciField(j, func(c *jobCI) string { return c.Repo }))
		pu, ok2 := parseRepoString(ciField(j, func(c *jobCI) string { return c.Push }))
		if !ok1 || !ok2 || !validBranchName(branch) {
			return ciTarget{}, errNoRepo
		}
		t.repo, t.push = r, pu
	}
	if err := p.checkHost(ctx, &t); err != nil {
		return ciTarget{}, err
	}
	def, err := p.defaultBranch(ctx, t.repo)
	if err != nil {
		return ciTarget{}, err
	}
	t.byBranch = t.branch != "" && !(t.repo == t.push && t.branch == def)
	return t, nil
}

func ciField(j job, f func(*jobCI) string) string {
	if j.CI == nil {
		return ""
	}
	return f(j.CI)
}

// parseRepoString reads a kept host/owner/repo.
func parseRepoString(s string) (ghRepo, bool) {
	host, rest, ok := strings.Cut(s, "/")
	if !ok {
		return ghRepo{}, false
	}
	return parseRemoteURL("https://" + host + "/" + rest)
}

// targetIn reads, with git in dir's repository, the branch (when not
// given), the repo it is pushed to, and where its pull requests are: the
// upstream remote when there is one besides (a fork), else the same.
func (p *ciPoller) targetIn(ctx context.Context, dir, branch string) (ciTarget, error) {
	key := dir + "\x00" + branch
	p.mu.Lock()
	c, ok := p.targets[key]
	p.mu.Unlock()
	if ok && p.now().Sub(c.at) < ciTargetTTL {
		return c.t, nil
	}
	t, err := p.readTarget(ctx, dir, branch)
	if err == nil {
		p.mu.Lock()
		p.targets[key] = ciTargetAt{t: t, at: p.now()}
		p.mu.Unlock()
	}
	return t, err
}

type ciTargetAt struct {
	t  ciTarget
	at time.Time
}

// readTarget is targetIn without the cache. A read cut short is ctx's
// error, never ci_no_repo.
func (p *ciPoller) readTarget(ctx context.Context, dir, branch string) (t ciTarget, err error) {
	defer func() {
		if err != nil && ctx.Err() != nil {
			err = ctx.Err()
		}
	}()
	root, err := p.resolve(ctx, dir)
	if err != nil || !root.IsRepo {
		return ciTarget{}, errNoRepo
	}
	git := func(args ...string) string {
		out, _, err := p.git.output(ctx, gitCall{root: root.Root, safeDir: root.SafeDir, limit: 64 << 10}, args...)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	if branch == "" {
		branch = git("symbolic-ref", "--short", "-q", "HEAD")
	}
	if !validBranchName(branch) {
		return ciTarget{}, errNoRepo
	}
	remotes := strings.Fields(git("remote"))
	pushName := pushRemoteName(git, remotes, branch)
	if pushName == "" {
		return ciTarget{}, errNoRepo
	}
	push, ok := p.remoteRepo(ctx, git("remote", "get-url", pushName))
	if !ok {
		return ciTarget{}, errNoRepo
	}
	repo := push
	if up := pickRemote(remotes, "upstream"); up != "" && up != pushName {
		if r, ok := p.remoteRepo(ctx, git("remote", "get-url", up)); ok && r.Host == push.Host {
			repo = r
		}
	}
	return ciTarget{repo: repo, push: push, branch: branch}, nil
}

// remoteRepo reads a remote's URL as parseRemoteURL does; the host of an
// SSH URL is then the one ssh connects to, as gh reads it: an alias of
// ~/.ssh/config (Host work.github.com, HostName github.com) is the host it
// names. An https URL is taken as it is.
func (p *ciPoller) remoteRepo(ctx context.Context, raw string) (ghRepo, bool) {
	r, ok := parseRemoteURL(raw)
	if !ok || p.sshHost == nil || !isSSHRemote(raw) {
		return r, ok
	}
	if h := p.sshHost(ctx, r.Host); h != "" {
		r.Host = h
	}
	return r, true
}

// pushRemoteName is the remote branch is pushed to, as git push picks it
// (branch.<b>.pushRemote, remote.pushDefault, branch.<b>.remote, origin),
// among remotes; "" when none of them is one. git runs a git command in the
// branch's repository and answers its trimmed output, "" on failure.
func pushRemoteName(git func(args ...string) string, remotes []string, branch string) string {
	return pickRemote(remotes, git("config", "--get", "branch."+branch+".pushRemote"), git("config", "--get", "remote.pushDefault"),
		git("config", "--get", "branch."+branch+".remote"), "origin")
}

// pickRemote is the first of names that is a remote of remotes.
func pickRemote(remotes []string, names ...string) string {
	for _, n := range names {
		if n != "" && remoteNameRe.MatchString(n) && slices.Contains(remotes, n) {
			return n
		}
	}
	return ""
}

// checkHost maps an SSH alias (a host without a dot, a Host entry of
// ~/.ssh/config) to github.com only when github.com is the one host gh is
// signed in to: with another one the alias may name a GitHub Enterprise,
// and a repository of the same name on github.com would be read instead,
// so it is ci_no_repo, as when gh cannot list its hosts. Then only a host
// gh is signed in to is accepted: github.com not signed in is ci_gh_auth,
// any other host ci_no_repo (gh would send it nothing, and gh auth login
// is not the user's fix for a remote elsewhere).
func (p *ciPoller) checkHost(ctx context.Context, t *ciTarget) error {
	// Asked once for both: the calls a refresh reserved count one.
	var (
		hosts []string
		err   error
		asked bool
	)
	for _, r := range []*ghRepo{&t.repo, &t.push} {
		if strings.Contains(r.Host, ".") {
			continue
		}
		if !asked {
			hosts, err = p.gh.signedInHosts(ctx)
			asked = true
		}
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, errCIBusy), errors.Is(err, errGhMissing):
			return err
		case err != nil || !slices.Equal(hosts, []string{"github.com"}):
			return errNoRepo
		}
		r.Host = "github.com"
	}
	ok, err := p.gh.signedIn(ctx, t.repo.Host)
	switch {
	case err != nil:
		return err
	case !ok && t.repo.Host == "github.com":
		return errGhAuth
	case !ok:
		return errNoRepo
	}
	return nil
}

// defaultBranch is repo's default branch, kept an hour.
func (p *ciPoller) defaultBranch(ctx context.Context, repo ghRepo) (string, error) {
	key := repo.String()
	p.mu.Lock()
	d, ok := p.defaults[key]
	p.mu.Unlock()
	if ok && p.now().Sub(d.at) < ciDefaultTTL {
		return d.name, nil
	}
	name, err := p.gh.defaultBranch(ctx, repo)
	if err != nil {
		if errors.Is(err, errGhAuth) {
			p.gh.forgetAuth(repo.Host)
		}
		return "", err
	}
	p.mu.Lock()
	p.defaults[key] = ciDefault{name: name, at: p.now()}
	p.mu.Unlock()
	return name, nil
}
