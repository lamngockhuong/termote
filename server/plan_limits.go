package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Plan limits: the rate limit windows of every Claude Code and Codex account
// of this machine, in the overview's accounts (agent_overview.go). Three
// sources, one rule:
//
//   - a Claude config dir whose status line reported within planFreshFor
//     (statusline.go) uses that report, and its usage API is not called;
//   - otherwise, once the consent is on (plan_limits_consent.go), the
//     provider's usage API, with the user's own login read where
//     plan_limits_claude.go and plan_limits_codex.go say;
//   - Codex without the API keeps the limits its transcripts record.
//
// The directories are the server's own, never a client's: the default ones
// (CLAUDE_CONFIG_DIR and CODEX_HOME as start saved them, else ~/.claude and
// ~/.codex), and the ones the panes' agents run with, kept in a registry
// (at most planRegistryMax, for planRegistryKeep). A process in a pane can
// name any directory, so each of those is read only once the user confirmed
// it. The provider is asked only when a client that shows the limits asks
// for them (the overview's ?limits=1; a browser with plan limits off never
// does, nor a hidden page), at most every planRefreshEvery per account;
// every other read of the overview or of the popover gets what is kept. A
// refresh asks at once, at most every planManualEvery. A token is read
// again for each request and dropped after it.

const (
	planFreshFor      = 30 * time.Minute // the PWA's USAGE_STALE_MS
	planRefreshEvery  = 15 * time.Minute
	planManualEvery   = time.Minute
	planBackoffMin    = 5 * time.Minute
	planRequestWithin = 10 * time.Second
	planRegistryMax   = 16
	planRegistryKeep  = 24 * time.Hour
	planBodyMax       = 64 << 10
)

type planState string

const (
	planOK          planState = "ok"
	planExpired     planState = "expired"
	planUnreadable  planState = "unreadable"
	planUnavailable planState = "unavailable"
	// planAbsent: no login in that directory; the account is not shown.
	planAbsent planState = "absent"
)

var (
	errPlanNoLogin    = errors.New("no login")
	errPlanUnreadable = errors.New("login unreadable")
)

// planReadingOf is the reading of a login that could not be read.
func planReadingOf(err error) planReading {
	if errors.Is(err, errPlanNoLogin) {
		return planReading{state: planAbsent}
	}
	return planReading{state: planUnreadable}
}

// planDir is one agent's config directory: a Claude config dir or a
// CODEX_HOME. isDefault: the default one, read without its own confirm.
type planDir struct {
	agent     string // claude | codex
	path      string
	isDefault bool
}

// id names the directory inside this server (never sent).
func (d planDir) id() string { return d.agent + "\x00" + d.path }

// key names its account to clients.
func (d planDir) key() string {
	if d.agent == "codex" {
		return accountKey(d.path)
	}
	return claudeAccountKey(d.path)
}

// claudeAccountKey names a Claude config dir's account without its path, as
// accountKey does a CODEX_HOME; the prefix keeps the two apart.
func claudeAccountKey(dir string) string {
	h := hmac.New(sha256.New, agentCursorKey)
	h.Write([]byte("claude-dir\x00" + filepath.Clean(dir)))
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// canonicalDir is dir with its symlinks resolved, else cleaned: two names of
// one Claude config dir make one account.
func canonicalDir(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		return r
	}
	return filepath.Clean(dir)
}

// planReading is one read of an account's limits.
type planReading struct {
	state   planState
	plan    string
	email   string
	windows []usageWindow
	at      time.Time
	// retry: how long a rate limited API asked to wait
	retry time.Duration
}

// planAccount is what is kept of one directory's API reads.
type planAccount struct {
	dir      planDir
	reading  planReading
	tried    time.Time // last attempt
	manual   time.Time // last refresh a client asked for
	inflight bool
	backoff  time.Time // no attempt before
	// authMtime: the login file's mtime when the API refused it; nothing
	// is sent again until it changes (or a client asks).
	authMtime time.Time
	authStuck bool
}

// planSeen is a directory a pane's agent runs with.
type planSeen struct {
	dir planDir
	at  time.Time
}

// statuslineReading is what a Claude config dir's status line last
// reported.
type statuslineReading struct {
	windows []usageWindow
	at      time.Time
}

type planLimits struct {
	// stateDir holds consent.json and statusline.json; "" turns the
	// consent off for good (tests, no state dir).
	stateDir      string
	home          string
	claudeDefault string
	codexDefault  string
	goos          string
	getenv        func(string) string
	now           func() time.Time
	client        *http.Client
	readFile      func(dir, name string, limit int64) ([]byte, error)
	keychain      func(ctx context.Context, service, account string) ([]byte, error)
	// statusline installs and removes the wrapper (statusline.go); nil
	// where the status line cannot report (the container).
	statusline *statuslineInstaller

	mu         sync.Mutex
	consent    planConsent
	registry   map[string]planSeen
	accounts   map[string]*planAccount
	reports    map[string]statuslineReading // by canonical Claude dir
	background sync.WaitGroup
}

// newPlanLimits reads the consent in stateDir. claudeDefault and
// codexDefault are the default directories ("" gives ~/.claude, ~/.codex).
func newPlanLimits(stateDir, home, claudeDefault, codexDefault string) *planLimits {
	if claudeDefault == "" {
		claudeDefault = filepath.Join(home, ".claude")
	}
	if codexDefault == "" {
		codexDefault = filepath.Join(home, ".codex")
	}
	p := &planLimits{
		stateDir: stateDir, home: home, claudeDefault: claudeDefault, codexDefault: codexDefault,
		goos: runtime.GOOS, getenv: os.Getenv, now: time.Now,
		client: &http.Client{Timeout: planRequestWithin,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		readFile: readPlanFile,
		keychain: planKeychain,
		registry: map[string]planSeen{},
		accounts: map[string]*planAccount{},
		reports:  map[string]statuslineReading{},
	}
	p.consent = loadPlanConsent(stateDir)
	return p
}

// defaultDirs are the directories read without a confirm of their own.
func (p *planLimits) defaultDirs() []planDir {
	return []planDir{
		{agent: "claude", path: canonicalDir(p.claudeDefault), isDefault: true},
		{agent: "codex", path: filepath.Clean(p.codexDefault), isDefault: true},
	}
}

// isDefault reports whether d names a default directory.
func (p *planLimits) isDefault(agent, path string) bool {
	for _, d := range p.defaultDirs() {
		if d.agent == agent && d.path == path {
			return true
		}
	}
	return false
}

// seen records the directory a pane's agent runs with (agent claude: its
// config dir; codex: its CODEX_HOME).
func (p *planLimits) seen(agent, path string) {
	if p == nil || path == "" || !filepath.IsAbs(path) || isUNCOrDevice(path) {
		return
	}
	if agent == "claude" {
		path = canonicalDir(path)
	} else {
		path = filepath.Clean(path)
	}
	if p.isDefault(agent, path) {
		return
	}
	d := planDir{agent: agent, path: path}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	p.pruneRegistry(now)
	if _, ok := p.registry[d.id()]; !ok && len(p.registry) >= planRegistryMax {
		oldest := ""
		for id, s := range p.registry {
			if oldest == "" || s.at.Before(p.registry[oldest].at) {
				oldest = id
			}
		}
		delete(p.registry, oldest)
	}
	p.registry[d.id()] = planSeen{dir: d, at: now}
}

func (p *planLimits) pruneRegistry(now time.Time) {
	for id, s := range p.registry {
		if now.Sub(s.at) >= planRegistryKeep {
			delete(p.registry, id)
		}
	}
}

// readDirs are the directories whose logins may be read now (p.mu held).
func (p *planLimits) readDirs() []planDir {
	if !p.consent.Enabled {
		return nil
	}
	dirs := p.defaultDirs()
	for _, s := range p.sortedRegistry() {
		if p.consent.allows(s.dir.agent, s.dir.path) {
			dirs = append(dirs, s.dir)
		}
	}
	return dirs
}

// pendingDirs are the panes' directories waiting for a confirm (p.mu
// held).
func (p *planLimits) pendingDirs() []planDir {
	if !p.consent.Enabled {
		return nil
	}
	var out []planDir
	for _, s := range p.sortedRegistry() {
		if !p.consent.allows(s.dir.agent, s.dir.path) {
			out = append(out, s.dir)
		}
	}
	return out
}

// sortedRegistry is the registry by path, for a stable order (p.mu held).
func (p *planLimits) sortedRegistry() []planSeen {
	p.pruneRegistry(p.now())
	out := make([]planSeen, 0, len(p.registry))
	for _, s := range p.registry {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b planSeen) int {
		if a.dir.id() < b.dir.id() {
			return -1
		}
		if a.dir.id() > b.dir.id() {
			return 1
		}
		return 0
	})
	return out
}

// freshReport is the status line's report of a Claude dir still within
// planFreshFor (p.mu held).
func (p *planLimits) freshReport(path string) (statuslineReading, bool) {
	r, ok := p.reports[path]
	return r, ok && p.now().Sub(r.at) < planFreshFor
}

// accountsFor merges the plan limits into the accounts the transcripts gave
// (Codex only). With ask (a client showing the limits asked for them), it
// also starts the reads that are due; without, it only gives what is kept.
// A view-only client gets no email.
func (p *planLimits) accountsFor(transcript []overviewAccount, viewOnly, ask bool) []overviewAccount {
	accs, _ := p.accountsWithLoading(transcript, viewOnly, ask)
	return accs
}

// accountsWithLoading is accountsFor plus, with ask, the agents (claude,
// codex) of the accounts a provider is being asked for now: their numbers
// land in the background, so the client reads again soon.
func (p *planLimits) accountsWithLoading(transcript []overviewAccount, viewOnly, ask bool) ([]overviewAccount, []string) {
	if p == nil {
		return transcript, nil
	}
	var loading []string
	p.mu.Lock()
	now := p.now()
	out := slices.Clone(transcript)
	for i := range out {
		out[i].Source = "transcript"
	}
	at := map[string]int{}
	for i, a := range out {
		at[a.Key] = i
	}
	put := func(a overviewAccount) {
		if viewOnly {
			a.Email = ""
		}
		if i, ok := at[a.Key]; ok {
			t := out[i]
			if len(a.Windows) == 0 {
				// The API could not tell: the transcript's limits stay,
				// with what went wrong.
				a.Windows, a.UpdatedAt, a.Source = t.Windows, t.UpdatedAt, t.Source
				if a.Plan == "" {
					a.Plan = t.Plan
				}
			}
			out[i] = a
			return
		}
		at[a.Key] = len(out)
		out = append(out, a)
	}
	// The status line's reports, consent or not.
	for path, r := range p.reports {
		if now.Sub(r.at) >= planFreshFor {
			continue
		}
		d := planDir{agent: "claude", path: path}
		a := overviewAccount{Key: d.key(), Agent: "claude", Windows: r.windows, UpdatedAt: r.at.UTC().Format(activityTimeFormat),
			State: string(planOK), Source: "statusline"}
		if acc, ok := p.accounts[d.id()]; ok {
			a.Plan, a.Email = acc.reading.plan, acc.reading.email
		}
		put(a)
	}
	var due []*planAccount
	for _, d := range p.readDirs() {
		if d.agent == "claude" {
			if _, ok := p.freshReport(d.path); ok {
				continue
			}
		}
		acc := p.accounts[d.id()]
		if acc == nil {
			acc = &planAccount{dir: d}
			p.accounts[d.id()] = acc
		}
		if ask && p.dueLocked(acc, now) {
			acc.inflight = true
			due = append(due, acc)
		}
		if ask && acc.inflight && !slices.Contains(loading, d.agent) {
			loading = append(loading, d.agent)
		}
		r := acc.reading
		if r.state == "" || r.state == planAbsent {
			continue
		}
		a := overviewAccount{Key: d.key(), Agent: d.agent, Plan: r.plan, Email: r.email, State: string(r.state), Source: "api",
			Windows: r.windows}
		if a.Windows == nil {
			a.Windows = []usageWindow{}
		}
		if !r.at.IsZero() && r.state == planOK {
			a.UpdatedAt = r.at.UTC().Format(activityTimeFormat)
		}
		put(a)
	}
	p.mu.Unlock()
	for _, acc := range due {
		p.background.Add(1)
		go func() {
			defer p.background.Done()
			p.fetch(acc, false)
		}()
	}
	slices.Sort(loading)
	return out, loading
}

// dueLocked reports whether acc's limits should be read again now (p.mu
// held).
func (p *planLimits) dueLocked(acc *planAccount, now time.Time) bool {
	switch {
	case acc.inflight, now.Before(acc.backoff):
		return false
	case !acc.tried.IsZero() && now.Sub(acc.tried) < planRefreshEvery:
		return false
	case acc.authStuck:
		// Read again only once the login file changed (Claude Code or
		// Codex signed in again).
		m, ok := p.loginMtime(acc.dir)
		return ok && !m.Equal(acc.authMtime)
	}
	return true
}

// loginMtime is the mtime of a directory's login file (false: none, or the
// Keychain holds it).
func (p *planLimits) loginMtime(d planDir) (time.Time, bool) {
	name := claudeCredFile
	if d.agent == "codex" {
		name = codexAuthFile
	}
	fi, err := os.Stat(filepath.Join(d.path, name))
	if err != nil {
		return time.Time{}, false
	}
	return fi.ModTime(), true
}

// fetch reads acc's limits once (acc.inflight is set by the caller) and
// keeps the reading.
func (p *planLimits) fetch(acc *planAccount, manual bool) {
	ctx, cancel := context.WithTimeout(context.Background(), planRequestWithin+keychainWait)
	defer cancel()
	if !p.mayRead(acc.dir) {
		// The consent was taken back since this read was scheduled.
		p.mu.Lock()
		acc.inflight = false
		p.mu.Unlock()
		return
	}
	var r planReading
	if acc.dir.agent == "codex" {
		r = p.fetchCodex(ctx, acc.dir)
	} else {
		r = p.fetchClaude(ctx, acc.dir)
	}
	now := p.now()
	r.at = now
	p.mu.Lock()
	defer p.mu.Unlock()
	acc.inflight, acc.tried = false, now
	if manual {
		acc.manual = now
	}
	if !p.readableLocked(acc.dir) {
		// The consent was taken back during the request: the answer is
		// dropped, when it was asked is kept.
		return
	}
	acc.authStuck = false
	switch r.state {
	case planExpired, planUnreadable:
		// Refused, timed out (a Keychain prompt) or expired: asked again
		// only once the login file changes or a client refreshes, so a
		// denied Keychain prompt never comes back on its own.
		acc.authStuck = true
		acc.authMtime, _ = p.loginMtime(acc.dir)
	case planOK:
	default:
		if r.retry > 0 {
			acc.backoff = now.Add(max(r.retry, planBackoffMin))
		}
	}
	if r.state == planUnavailable && (acc.reading.state == planOK || acc.reading.state == planUnavailable) {
		// A failed read keeps the last limits, marked unavailable, however
		// many fail in a row: the gate counts them until they reset.
		r.windows, r.email = acc.reading.windows, acc.reading.email
		if r.plan == "" {
			r.plan = acc.reading.plan
		}
		r.at = acc.reading.at
	}
	acc.reading = r
}

// mayRead reports whether d's login may still be read: the consent is on
// and covers it.
func (p *planLimits) mayRead(d planDir) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.readableLocked(d)
}

// readableLocked is mayRead with p.mu held.
func (p *planLimits) readableLocked(d planDir) bool {
	return slices.ContainsFunc(p.readDirs(), func(x planDir) bool { return x.id() == d.id() })
}

// keychainWait leaves the Keychain its timeout on top of the request's.
const keychainWait = 5 * time.Second

// send makes one request to a usage API with the client's limits, and
// classifies its answer. The status, never the body, is logged on a
// failure.
func (p *planLimits) send(req *http.Request) ([]byte, planReading) {
	resp, err := p.client.Do(req)
	if err != nil {
		log.Printf("plan limits: %s usage: %v", req.URL.Host, err)
		return nil, planReading{state: planUnavailable}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		log.Printf("plan limits: %s usage: login refused (%d)", req.URL.Host, resp.StatusCode)
		return nil, planReading{state: planExpired}
	case resp.StatusCode == http.StatusTooManyRequests:
		retry := planBackoffMin
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			retry = max(time.Duration(s)*time.Second, planBackoffMin)
		}
		log.Printf("plan limits: %s usage: rate limited", req.URL.Host)
		return nil, planReading{state: planUnavailable, retry: retry}
	case resp.StatusCode != http.StatusOK:
		log.Printf("plan limits: %s usage: status %d", req.URL.Host, resp.StatusCode)
		return nil, planReading{state: planUnavailable}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, planBodyMax+1))
	if err != nil || len(b) > planBodyMax {
		log.Printf("plan limits: %s usage: answer unreadable or too large", req.URL.Host)
		return nil, planReading{state: planUnavailable}
	}
	return b, planReading{state: planOK}
}

// errPlanOff and errPlanThrottled refuse a refresh.
var (
	errPlanOff       = &codedError{"plan_limits_off", "reading the logins for plan limits is off", http.StatusConflict}
	errPlanThrottled = &codedError{"plan_limits_throttled", "plan limits were refreshed less than a minute ago", http.StatusTooManyRequests}
)

// refresh reads every account's limits now, waiting for them: a client
// asked. An account read by a refresh less than planManualEvery ago is left
// alone; when all were, errPlanThrottled.
func (p *planLimits) refresh() error {
	p.mu.Lock()
	if !p.consent.Enabled {
		p.mu.Unlock()
		return errPlanOff
	}
	now := p.now()
	var due []*planAccount
	throttled := 0
	for _, d := range p.readDirs() {
		if d.agent == "claude" {
			if _, ok := p.freshReport(d.path); ok {
				continue
			}
		}
		acc := p.accounts[d.id()]
		if acc == nil {
			acc = &planAccount{dir: d}
			p.accounts[d.id()] = acc
		}
		if acc.inflight || now.Before(acc.backoff) || !acc.manual.IsZero() && now.Sub(acc.manual) < planManualEvery {
			throttled++
			continue
		}
		acc.inflight = true
		due = append(due, acc)
	}
	p.mu.Unlock()
	if len(due) == 0 && throttled > 0 {
		return errPlanThrottled
	}
	var wg sync.WaitGroup
	for _, acc := range due {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.fetch(acc, true)
		}()
	}
	wg.Wait()
	return nil
}

// report keeps what a Claude config dir's status line reported. Only a
// directory the status line was installed in counts; ok is false otherwise.
func (p *planLimits) report(dir string, windows []usageWindow) bool {
	if p == nil || p.statusline == nil || !filepath.IsAbs(dir) {
		return false
	}
	path := canonicalDir(dir)
	if !p.statusline.installedIn(path) {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reports[path] = statuslineReading{windows: windows, at: p.now()}
	return true
}

// lastReport is when any status line last reported ("" for never).
func (p *planLimits) lastReport() string {
	var last time.Time
	for _, r := range p.reports {
		if r.at.After(last) {
			last = r.at
		}
	}
	if last.IsZero() {
		return ""
	}
	return last.UTC().Format(activityTimeFormat)
}

// setConsent turns the consent on or off; keys confirms pending
// directories by their account keys (only with on). Turning it off forgets
// every reading but keeps when each account was last asked, refreshed and
// told to wait: turning it on again asks no provider before
// planRefreshEvery (or a backoff) has passed.
func (p *planLimits) setConsent(on bool, keys []string) (confirmed int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stateDir == "" {
		return 0, errPlanOff
	}
	c := p.consent
	c.Dirs = slices.Clone(c.Dirs)
	c.enable(on, p.now())
	if on {
		for _, d := range p.pendingDirsOf(c) {
			if slices.Contains(keys, d.key()) {
				c.confirm(d.agent, d.path)
				confirmed++
			}
		}
	}
	if err := savePlanConsent(p.stateDir, c); err != nil {
		return 0, err
	}
	p.consent = c
	if !on {
		for _, acc := range p.accounts {
			acc.reading = planReading{}
			acc.authStuck, acc.authMtime = false, time.Time{}
		}
	}
	return confirmed, nil
}

// pendingDirsOf is pendingDirs under consent c (p.mu held).
func (p *planLimits) pendingDirsOf(c planConsent) []planDir {
	saved := p.consent
	p.consent = c
	defer func() { p.consent = saved }()
	if !c.Enabled {
		c.Enabled = true
		p.consent = c
	}
	return p.pendingDirs()
}

// planDirOfKey finds the default or pane directory with account key k.
func (p *planLimits) planDirOfKey(agent, k string) (planDir, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, d := range p.defaultDirs() {
		if d.key() == k && (agent == "" || d.agent == agent) {
			return d, true
		}
	}
	for _, s := range p.sortedRegistry() {
		if s.dir.key() == k && (agent == "" || s.dir.agent == agent) {
			return s.dir, true
		}
	}
	return planDir{}, false
}

// wait lets the reads started in the background end (tests).
func (p *planLimits) wait() { p.background.Wait() }

// newServePlanLimits builds the plan limits of a server: the status line can
// report only to a native one (it has the local socket).
func newServePlanLimits(cfg serveConfig) *planLimits {
	home, _ := os.UserHomeDir()
	p := newPlanLimits(cfg.PlanLimitsDir, home, cfg.ClaudeConfigDir, cfg.CodexHome)
	if cfg.LocalSocketDir != "" && cfg.PlanLimitsDir != "" {
		p.statusline = newStatuslineInstaller(cfg.PlanLimitsDir, cfg.StatuslineExe, cfg.StatuslineInstall)
	}
	return p
}

// absEnv is an environment variable naming an absolute path, else "".
func absEnv(key string) string {
	if v := os.Getenv(key); filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return ""
}

// confirmed reports whether d is a default directory or a pane's the user
// confirmed: only those get the status line wrapper written.
func (p *planLimits) confirmed(d planDir) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.isDefault(d.agent, d.path) || p.consent.allows(d.agent, d.path)
}

// planUse is what the dispatcher's gate reads of the plan limits: the
// highest share used of any window of any account it has a reading of,
// fresh or not (a stale reading counts as it last read), and whether there
// was any reading at all.
type planUse struct {
	Highest float64
	Known   bool
	// Stale: the highest comes from a reading older than planFreshFor.
	Stale bool
}

// gateUse asks for the readings that are due (in the background, only once
// the consent is on, as an open client would) and returns the highest share
// used of every reading kept: the status line's reports and the API's.
func (p *planLimits) gateUse() planUse {
	if p == nil {
		return planUse{}
	}
	p.accountsWithLoading(nil, false, true)
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	var u planUse
	consider := func(windows []usageWindow, at time.Time) {
		for _, w := range windows {
			// A window that has reset since the reading is used no more.
			if reset, err := time.Parse(time.RFC3339, w.ResetsAt); err == nil && !now.Before(reset) {
				continue
			}
			stale := now.Sub(at) >= planFreshFor
			switch {
			case !u.Known || w.UsedPercent > u.Highest:
				u.Highest, u.Stale = w.UsedPercent, stale
			case w.UsedPercent == u.Highest && !stale:
				// A fresh reading at the same height is the one shown.
				u.Stale = false
			}
			u.Known = true
		}
	}
	for _, r := range p.reports {
		consider(r.windows, r.at)
	}
	// A failed refresh keeps the last limits (planUnavailable with its
	// windows and time): they still count, as stale, until they reset.
	for _, acc := range p.accounts {
		if acc.reading.state == planOK || acc.reading.state == planUnavailable {
			consider(acc.reading.windows, acc.reading.at)
		}
	}
	return u
}
