package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// The overview (/api/mux/overview) gives, for every pane with an agent in the
// last snapshot the activity tracker observed, what the snapshot does not: the
// agent's last message, when it last wrote, how full its context is, and the
// branch and number of changed files of its directory, plus the rate limits
// of every Codex account a pane uses (agent_context_window.go). One read serves every
// card, so the PWA polls once instead of once per card. The request never
// reads the panes itself and never runs git: changes come from a cache filled
// in the background, one git status at a time, only when a slot is free.

const (
	// overviewTTL: every client polling the overview shares one read.
	overviewTTL = 2 * time.Second
	// overviewMaxPanes panes with an agent are summarized, in snapshot order.
	overviewMaxPanes = 64
	// overviewParallel transcripts are read at once.
	overviewParallel = 4
	// overviewTextMax runes of the last message are sent.
	overviewTextMax = 280
	// overviewChangesTTL: a directory's changes are read again after this.
	overviewChangesTTL = 30 * time.Second
	// overviewChangesKeep: changes of a pane not asked for in this long are
	// dropped.
	overviewChangesKeep = 5 * time.Minute
)

// overviewBudget bounds the transcript reads of one overview; a pane not
// read by then answers unavailable: ["transcript"]. A variable for tests.
var overviewBudget = 3 * time.Second

// overviewUsage is how full a pane's context is. ContextPercent is absent
// when the window is not known; Exact is false when it is assumed (Claude
// Code without --model in its argv).
type overviewUsage struct {
	ContextTokens  int64    `json:"contextTokens"`
	Model          string   `json:"model,omitempty"`
	ContextWindow  int64    `json:"contextWindow,omitempty"`
	ContextPercent *float64 `json:"contextPercent,omitempty"`
	Exact          bool     `json:"exact"`
}

// overviewAccount is one account's rate limits: a Codex account's as the
// newest token_count row of any pane using it recorded them, or a Claude or
// Codex account's plan limits (plan_limits.go). Key is a keyed hash of its
// CODEX_HOME (accountKey) or Claude config dir (claudeAccountKey), never
// the path. State says whether the limits could be read (ok, expired,
// unreadable, unavailable; absent means ok), Source where they came from
// (transcript, api, statusline). Email is sent to a full client only.
type overviewAccount struct {
	Key       string        `json:"key"`
	Agent     string        `json:"agent"`
	Plan      string        `json:"plan,omitempty"`
	Email     string        `json:"email,omitempty"`
	State     string        `json:"state,omitempty"`
	Source    string        `json:"source,omitempty"`
	Windows   []usageWindow `json:"windows"`
	UpdatedAt string        `json:"updatedAt,omitempty"`
}

// usageWindow is one rate limit window: the share used, its length and when
// it resets (RFC 3339, absent when unknown). Kind (session, weekly,
// monthly), Model (a weekly window of one model: "Weekly · Opus") and Label
// (a limit the provider names) come with the plan limits.
type usageWindow struct {
	UsedPercent   float64 `json:"usedPercent"`
	WindowMinutes int     `json:"windowMinutes"`
	ResetsAt      string  `json:"resetsAt,omitempty"`
	Kind          string  `json:"kind,omitempty"`
	Model         string  `json:"model,omitempty"`
	Label         string  `json:"label,omitempty"`
}

// overviewPane is one card's data. Unavailable names what could not be read
// this time ("transcript", "changes"); the client shows it as pending.
type overviewPane struct {
	PaneID           string         `json:"paneId"`
	Key              string         `json:"key"`
	LastText         string         `json:"lastText,omitempty"`
	LastTS           string         `json:"lastTs,omitempty"`
	Branch           string         `json:"branch,omitempty"`
	Changed          *int           `json:"changed,omitempty"`
	ChangedTruncated bool           `json:"changedTruncated,omitempty"`
	Usage            *overviewUsage `json:"usage,omitempty"`
	// SessionUsage: the session's tokens and cost so far, once read in the
	// background (agent_overview_usage.go).
	SessionUsage *overviewSessionUsage `json:"sessionUsage,omitempty"`
	AccountKey   string                `json:"accountKey,omitempty"`
	Unavailable  []string              `json:"unavailable,omitempty"`
	// Cursor: the signed cursor of the conversation the card sums up, which
	// its Stop button names so it never reaches another session.
	Cursor string `json:"cursor,omitempty"`
	// Background: what a working Claude Code pane only waits for, as its
	// working line names it ("1 background agent"); its turn is done, so
	// the card shows no Stop button.
	Background string `json:"background,omitempty"`
	// Waiting: what a blocked agent's dialog waits for (agent_waiting.go);
	// a view-only client gets viewWaiting in its place.
	Waiting     *overviewWaiting `json:"waiting,omitempty"`
	viewWaiting *overviewWaiting
	// working: a Claude Code pane the snapshot shows working, whose screen
	// is read for Background.
	working bool
	// blocked: a pane the snapshot shows blocked, whose dialog is read for
	// Waiting.
	blocked bool
	// change: the pane's directory as last read, for the role check of
	// each request (a view-only client never sees a home dir's changes).
	change *overviewChange
	// claudeDir: a Claude Code pane's config dir, whose account's plan
	// limits the pane is given (AccountKey) when there are any.
	claudeDir string
}

type overviewResponse struct {
	ServerNow string            `json:"serverNow"`
	Panes     []overviewPane    `json:"panes"`
	Accounts  []overviewAccount `json:"accounts,omitempty"`
	// AccountsLoading: with ?limits=1, the agents whose accounts a provider
	// is being asked for now (their numbers come with a later read)
	AccountsLoading []string `json:"accountsLoading,omitempty"`
}

// overviewRead is one read of the overview, shared by every client.
type overviewRead struct {
	panes    []overviewPane
	accounts []overviewAccount
}

func (a *agentAPI) handleOverview(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	// A read naming every agent's last words: same-site only, as the
	// transcript.
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !requireAgentRead(w, r) {
		return
	}
	// ?pane=<id> (the header's usage chip): that pane alone, without changes.
	// Only a pane with an agent in the snapshot gets a cache entry, so an
	// arbitrary id costs nothing.
	only := r.URL.Query().Get("pane")
	if only != "" {
		// A tmux tab id names its active pane (findSnapshotPane).
		snap, _ := a.activity.lastSnapshot()
		if _, _, p, ok := findSnapshotPane(snap, only, !a.m.Caps().ClientSideSelect); ok {
			only = p.ID
		}
	}
	var read overviewRead
	switch {
	case only == "" && r.URL.Query().Get("only") == "accounts":
		// The plan limits alone (agent_overview_accounts.go).
		read = a.overviewAccounts()
	case only == "":
		read = a.overviewAll()
	case a.agentPaneInSnapshot(only):
		read, _ = a.overview.do("pane\x00"+only, func() (overviewRead, error) { return a.readOverview(only), nil })
	default:
		read = overviewRead{panes: []overviewPane{}}
	}
	viewOnly := isViewOnly(r)
	// A view-only client never gets an account's email, here or through
	// another Termote; through another Termote a full one gets it only from
	// a browser signed in there, as plan limits' paths take (planMaySee).
	noEmail := viewOnly || !planMaySee(r)
	// ?limits=1: the client shows plan limits, so the reads that are due
	// may start; any other read gets only what is kept.
	ask := r.URL.Query().Get("limits") == "1"
	accs, loading := a.planLimits.accountsWithLoading(read.accounts, noEmail, ask)
	res := overviewResponse{ServerNow: time.Now().UTC().Format(activityTimeFormat),
		Panes: make([]overviewPane, len(read.panes)), Accounts: accs, AccountsLoading: loading}
	accounts := map[string]bool{}
	for _, acc := range res.Accounts {
		accounts[acc.Key] = true
	}
	for i, p := range read.panes {
		if c := p.change; c != nil && c.status && !(viewOnly && c.viewHidden) {
			n := c.changed
			p.Branch, p.Changed, p.ChangedTruncated = c.branch, &n, c.truncated
		}
		if viewOnly {
			p.Waiting = p.viewWaiting
		}
		if p.AccountKey == "" && p.claudeDir != "" {
			if k := claudeAccountKey(canonicalDir(p.claudeDir)); accounts[k] {
				p.AccountKey = k
			}
		}
		res.Panes[i] = p
	}
	jsonOK(w, res)
}

// agentPaneInSnapshot reports whether the tracker's last snapshot has an
// agent in pane id.
func (a *agentAPI) agentPaneInSnapshot(id string) bool {
	snap, _ := a.activity.lastSnapshot()
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.ID == id && p.Agent != nil {
					return true
				}
			}
		}
	}
	return false
}

// readOverview summarizes every pane with an agent in the tracker's last
// snapshot, and gathers the accounts of the Codex panes read in time. With
// only set, it reads that pane alone and leaves its changes out (no git
// status is queued for it).
func (a *agentAPI) readOverview(only string) overviewRead {
	snap, _ := a.activity.lastSnapshot()
	var panes []overviewPane
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.Agent != nil && len(panes) < overviewMaxPanes && (only == "" || p.ID == only) {
					panes = append(panes, overviewPane{PaneID: p.ID, Key: activityKey(t, p),
						working: p.Agent.Name == "claude" && p.Agent.Status == "working",
						blocked: p.Agent.Status == "blocked"})
				}
			}
		}
	}
	if panes == nil {
		return overviewRead{panes: []overviewPane{}}
	}
	f := a.files
	filesOn := f != nil && f.dirs != nil && a.m.Caps().Files
	for i := range panes {
		if only != "" {
			break
		}
		p := &panes[i]
		if !filesOn {
			p.Unavailable = append(p.Unavailable, "changes")
			continue
		}
		c, ok := a.changes.lookup(f, p.Key, p.PaneID)
		switch {
		case !ok || c.failed:
			p.Unavailable = append(p.Unavailable, "changes")
		default:
			p.change = &c
		}
	}

	type result struct {
		i           int
		sum         transcriptSummary
		err         error
		usage       *overviewSessionUsage
		usageFailed bool
		background  string
	}
	type dialog struct {
		i          int
		full, view *overviewWaiting
	}
	results := make(chan result, len(panes))
	dialogs := make(chan dialog, len(panes))
	sem := make(chan struct{}, overviewParallel)
	// The dialogs are read beside the transcripts, with turns of their own,
	// so a slow capture never holds up a transcript or loses one read.
	dialogSem := make(chan struct{}, overviewParallel)
	ids := make([]string, len(panes))
	for i := range panes {
		ids[i] = panes[i].PaneID
	}
	share := a.sharedSessions(ids)
	for i := range panes {
		go func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			share(panes[i].PaneID)
			sum, err := a.summarizePane(panes[i].PaneID)
			res := result{i: i, sum: sum, err: err}
			if err == nil {
				res.usage, res.usageFailed = a.paneSessionUsage(panes[i].PaneID)
			}
			if panes[i].working {
				res.background = a.paneBackground(panes[i].PaneID)
			}
			results <- res
		}()
	}
	left := len(panes)
	for i := range panes {
		if !panes[i].blocked {
			continue
		}
		left++
		go func() {
			dialogSem <- struct{}{}
			defer func() { <-dialogSem }()
			share(panes[i].PaneID)
			d := dialog{i: i}
			d.full, d.view = a.paneWaiting(panes[i].PaneID)
			dialogs <- d
		}()
	}
	deadline := time.NewTimer(overviewBudget)
	defer deadline.Stop()
	done := make([]bool, len(panes))
	// By pane, so the accounts keep the panes' order whatever read ends first.
	limits := make([]*codexLimits, len(panes))
	for ; left > 0; left-- {
		select {
		case d := <-dialogs:
			panes[d.i].Waiting, panes[d.i].viewWaiting = d.full, d.view
		case r := <-results:
			done[r.i] = true
			p := &panes[r.i]
			p.Background = r.background
			switch {
			case r.err == nil:
				p.LastText, p.LastTS, p.Usage, p.Cursor = r.sum.lastText, r.sum.lastTS, r.sum.usage, r.sum.cursor
				p.SessionUsage = r.usage
				if r.usageFailed {
					p.Unavailable = append(p.Unavailable, "sessionUsage")
				}
				if r.sum.limits != nil {
					p.AccountKey = accountKey(r.sum.codexHome)
					limits[r.i] = r.sum.limits
				}
				p.claudeDir = r.sum.claudeDir
			case errors.Is(r.err, errNoAgentSession), errors.Is(r.err, errNoTranscript), errors.Is(r.err, errAgentUnsupported):
				// Nothing to summarize: no card text, nothing pending.
			default:
				log.Printf("overview: pane %s: %v", p.PaneID, r.err)
				p.Unavailable = append(p.Unavailable, "transcript")
			}
		case <-deadline.C:
			// The reads still running fill the caches for the next one.
			for i := range panes {
				if !done[i] {
					panes[i].Unavailable = append(panes[i].Unavailable, "transcript")
				}
			}
			return overviewRead{panes, gatherAccounts(paneLimitsOf(panes, limits))}
		}
	}
	return overviewRead{panes, gatherAccounts(paneLimitsOf(panes, limits))}
}

// paneLimitsOf pairs each pane's account key with the limits its read
// found, in pane order.
func paneLimitsOf(panes []overviewPane, limits []*codexLimits) []paneLimits {
	var out []paneLimits
	for i, l := range limits {
		if l != nil {
			out = append(out, paneLimits{panes[i].AccountKey, l})
		}
	}
	return out
}

// paneLimits is the rate limits a pane's transcript recorded for its account.
type paneLimits struct {
	key    string
	limits *codexLimits
}

// gatherAccounts keeps, for each account, the limits recorded last by any of
// its panes, in the order the panes came.
func gatherAccounts(limits []paneLimits) []overviewAccount {
	var out []overviewAccount
	at := map[string]int{}
	for _, l := range limits {
		acc := overviewAccount{Key: l.key, Agent: "codex", Plan: l.limits.plan, Windows: l.limits.windows, UpdatedAt: l.limits.ts}
		i, ok := at[l.key]
		switch {
		case !ok:
			at[l.key] = len(out)
			out = append(out, acc)
		case l.limits.ts > out[i].UpdatedAt: // one UTC format: text order is time order
			out[i] = acc
		}
	}
	return out
}

// paneBackground is what a working Claude Code pane only waits for, read
// off its screen through the capture cache the prompt route uses: empty when
// a turn runs, a dialog is open, or the screen cannot be read.
func (a *agentAPI) paneBackground(paneID string) string {
	return a.screenBackground(paneID, true)
}

// screenBackground is the background work a Claude Code pane's screen
// names: with working, only while its session works (what it only waits
// for); else also once its turn ended ("1 shell still running"), never
// while it is blocked.
func (a *agentAPI) screenBackground(paneID string, working bool) string {
	wr, ok := a.m.(agentWriter)
	if !ok || a.loc == nil {
		return ""
	}
	s, err := a.session(paneID)
	if err != nil || s.Agent != "claude" || (working && s.Status != "working") || s.Status == "blocked" {
		return ""
	}
	screen, err := a.captureScreen(wr, paneID, s)
	if err != nil {
		return ""
	}
	sc := readAgentScreen(s.Agent, screen)
	if sc.prompt != nil || sc.activity == nil {
		return ""
	}
	return sc.activity.Background
}

// captureScreen is the screen of paneID, whose session is s, through the
// capture cache the prompt route uses.
func (a *agentAPI) captureScreen(wr agentWriter, paneID string, s AgentSession) (string, error) {
	return a.input.captures.do(paneID+"\x00"+s.Target, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
		defer cancel()
		return wr.Capture(ctx, s.Target)
	})
}

// menuBlocked is snap with every Claude Code agent whose status says its
// turn is over (idle, done) but whose screen shows a select menu
// (AgentPrompt.menu: an onboarding nudge over its input box, which leaves
// its status idle) marked blocked, so the sidebar, the activity ring, the
// push alerts and job waits see it waiting on the user. Only those agents'
// screens are read, through the capture cache the prompt read shares, a few
// at once; snap itself is never written (Herdr's is shared with its cache).
func (a *agentAPI) menuBlocked(snap Snapshot) Snapshot {
	if _, ok := a.m.(agentWriter); !ok || a.loc == nil {
		return snap
	}
	var ids []string
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if ag := p.Agent; ag != nil && ag.Name == "claude" && (ag.Status == "idle" || ag.Status == "done") {
					ids = append(ids, p.ID)
				}
			}
		}
	}
	if len(ids) == 0 {
		return snap
	}
	menus := make([]bool, len(ids))
	share := a.sharedSessions(ids)
	sem := make(chan struct{}, overviewParallel)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			share(ids[i])
			menus[i] = a.screenMenu(ids[i])
		}()
	}
	wg.Wait()
	if !slices.Contains(menus, true) {
		return snap
	}
	blocked := map[string]bool{}
	for i, id := range ids {
		blocked[id] = menus[i]
	}
	out := copySnapshot(snap)
	for gi := range out.Groups {
		for ti := range out.Groups[gi].Tabs {
			for pi := range out.Groups[gi].Tabs[ti].Panes {
				p := &out.Groups[gi].Tabs[ti].Panes[pi]
				if p.Agent != nil && blocked[p.ID] {
					ag := *p.Agent
					ag.Status, ag.screenMenu = "blocked", true
					p.Agent = &ag
				}
			}
		}
	}
	return out
}

// screenMenu: the Claude Code pane's session says its turn is over and its
// screen shows a select menu; a read that fails shows none.
func (a *agentAPI) screenMenu(paneID string) bool {
	wr, ok := a.m.(agentWriter)
	if !ok {
		return false
	}
	s, err := a.session(paneID)
	if err != nil || !claudeAtRest(s) {
		return false
	}
	screen, err := a.captureScreen(wr, paneID, s)
	if err != nil {
		return false
	}
	p := readAgentScreen(s.Agent, screen).prompt
	return p != nil && p.menu
}

// summarizePane reads the end of the pane's transcript through the cache
// the Chat view's first read uses.
func (a *agentAPI) summarizePane(paneID string) (transcriptSummary, error) {
	s, err := a.session(paneID)
	if err != nil {
		return transcriptSummary{}, err
	}
	res, err := a.readCached(s, "", "")
	if err != nil {
		return transcriptSummary{}, err
	}
	if s.Agent == "claude" {
		s.ClaudeWindow = a.claudeWindow(s)
	}
	sum := summarizeTranscript(res.Entries, s)
	sum.cursor = res.Cursor
	if s.Agent == "opencode" && sum.usage != nil {
		if w := opencodeWindow(s.ID, sum.provider, sum.usage.Model); w > 0 {
			window, pct, exact := contextShare(s.Agent, sum.usage.ContextTokens, sum.usage.Model, 0, w)
			sum.usage.ContextWindow, sum.usage.ContextPercent, sum.usage.Exact = window, &pct, exact
		}
	}
	switch s.Agent {
	case "codex":
		home := codexAccountHome(s, a.codexEnv, a.home)
		if sum.limits != nil {
			sum.codexHome = home
		}
		if s.CodexHome != "" {
			a.planLimits.seen("codex", home)
		}
	case "claude":
		sum.claudeDir = s.ClaudeDir
		a.planLimits.seen("claude", s.ClaudeDir)
		a.applyClaudeCompact(s, sum.usage, sum.cwd)
	}
	// An agent waiting on its subagents writes nothing itself: when one of
	// them wrote later, that is the agent's last activity.
	if w, err := a.subagentLastWrite(s); err == nil && !w.IsZero() {
		if last, err := time.Parse(time.RFC3339Nano, sum.lastTS); err != nil || w.After(last) {
			sum.lastTS = w.UTC().Format(activityTimeFormat)
		}
		if last, err := time.Parse(time.RFC3339Nano, sum.agentTS); err != nil || w.After(last) {
			sum.agentTS = w.UTC().Format(activityTimeFormat)
		}
	}
	return sum, nil
}

// claudeWindow is the context window of s's model: the one its transcript
// last names, else the one its argv chose (0: neither tells).
func (a *agentAPI) claudeWindow(s AgentSession) int64 {
	path, err := claudeJournal{}.Locate(s)
	if err != nil {
		return s.ClaudeWindow
	}
	model, err := a.claudeModels.model(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errClaudeModelBusy) {
			log.Printf("overview: claude model: %v", err)
		}
		return s.ClaudeWindow
	}
	if w, ok := claudeWindowOfModel(model); ok {
		return w
	}
	return s.ClaudeWindow
}

// transcriptSummary is what a card shows of a transcript, and the rate
// limits it recorded for the account of codexHome.
type transcriptSummary struct {
	cursor   string // the conversation read (transcriptResponse.Cursor)
	lastText string
	lastTS   string
	// agentTS: the time of the agent's newest entry (assistant), or of a
	// later write of one of its subagents: what the job ledger counts as
	// a turn to read (a message of the user's is not one)
	agentTS string
	// entryTS: agentTS from the transcript alone, never a subagent's write
	entryTS string
	usage   *overviewUsage
	// provider: the provider of an OpenCode answer's model
	provider  string
	limits    *codexLimits
	codexHome string
	// claudeDir: a Claude Code session's config dir
	claudeDir string
	// cwd: the working directory the usage's Claude row names
	cwd string
	// mark, markTS: how the agent said its job ends (jobMarkDone,
	// jobMarkStopped) on the last line of its newest message, and when;
	// "" when that message says neither (job_check.go)
	mark   string
	markTS string
	// userTS, userText: the newest message of the user's side (typed by a
	// person, an orchestrator or Termote), as written.
	userTS   string
	userText string
	// stoppedTS: when the user stopped the newest turn, "" once anybody
	// wrote after it.
	stoppedTS string
}

// summarizeTranscript reads, from the newest entry back: the time of the
// last one that has one, the text of the last assistant entry with text
// (never a tool result), the usage of the last assistant row that has one,
// and the last rate limits. Every row of one message repeats its usage, so
// the last one is the message's, never a sum. s gives the agent and the
// session's Claude window.
func summarizeTranscript(entries []TranscriptEntry, s AgentSession) transcriptSummary {
	var sum transcriptSummary
	sum.mark, sum.markTS = transcriptMark(entries)
	sum.userTS, sum.userText = transcriptUser(entries)
	sum.stoppedTS = transcriptStopped(entries)
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if sum.lastTS == "" && e.TS != "" {
			sum.lastTS = e.TS
		}
		if sum.agentTS == "" && e.TS != "" && e.Role == "assistant" {
			sum.agentTS, sum.entryTS = e.TS, e.TS
		}
		if e.Role != "assistant" {
			continue
		}
		if u := e.usage; u != nil {
			if sum.usage == nil && !u.noContext {
				sum.usage = &overviewUsage{ContextTokens: u.contextTokens, Model: u.model}
				sum.provider, sum.cwd = u.provider, u.cwd
				window, pct, exact := contextShare(s.Agent, u.contextTokens, u.model, s.ClaudeWindow, u.window)
				if window > 0 {
					sum.usage.ContextWindow, sum.usage.ContextPercent, sum.usage.Exact = window, &pct, exact
				}
			}
			if sum.limits == nil {
				sum.limits = u.limits
			}
		}
		if sum.lastText == "" {
			for j := len(e.Parts) - 1; j >= 0; j-- {
				if p := e.Parts[j]; p.Kind == "text" && strings.TrimSpace(p.Text) != "" {
					sum.lastText = cutRunes(strings.Join(strings.Fields(p.Text), " "), overviewTextMax)
					break
				}
			}
		}
	}
	return sum
}

// cutRunes is s cut to at most n runes.
func cutRunes(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}

// overviewChange is a pane's directory as the background read found it:
// its root, and with status set its branch and number of changed files.
// failed: the root or the status could not be read.
type overviewChange struct {
	root      filesRoot
	status    bool
	branch    string
	changed   int
	truncated bool
	failed    bool
	// viewHidden: a view-only client may not read the root (viewHidesRoot)
	viewHidden bool
	at         time.Time // when read
	asked      time.Time // when last looked up
}

type overviewJob struct{ key, paneID string }

// overviewChanges caches each pane's changes by its key, read in the
// background by one worker at a time. A status runs only when a git slot is
// free (tryOnly) and its timeout never backs the root off, so a client's
// Changes view never waits for it; a status the Changes view has just read
// is used instead of running one.
type overviewChanges struct {
	now     func() time.Time
	mu      sync.Mutex
	byKey   map[string]overviewChange
	queue   []overviewJob
	queued  map[string]bool
	running bool
	// runJob is refresh; a test replaces it.
	runJob func(f *filesAPI, j overviewJob) (overviewChange, bool)
}

func newOverviewChanges() *overviewChanges {
	c := &overviewChanges{now: time.Now, byKey: map[string]overviewChange{}, queued: map[string]bool{}}
	c.runJob = c.refresh
	return c
}

// lookup returns the pane's cached changes, and queues a read when there are
// none or they are older than overviewChangesTTL.
func (c *overviewChanges) lookup(f *filesAPI, key, paneID string) (overviewChange, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for k, v := range c.byKey {
		if now.Sub(v.asked) >= overviewChangesKeep {
			delete(c.byKey, k)
		}
	}
	v, ok := c.byKey[key]
	if ok {
		v.asked = now
		c.byKey[key] = v
	}
	if (!ok || now.Sub(v.at) >= overviewChangesTTL) && !c.queued[key] {
		c.queued[key] = true
		c.queue = append(c.queue, overviewJob{key, paneID})
		if !c.running {
			c.running = true
			go c.work(f)
		}
	}
	return v, ok
}

// work reads the queued panes one at a time until none is left.
func (c *overviewChanges) work(f *filesAPI) {
	for {
		c.mu.Lock()
		if len(c.queue) == 0 {
			c.running = false
			c.mu.Unlock()
			return
		}
		j := c.queue[0]
		c.queue = c.queue[1:]
		c.mu.Unlock()
		v, ok := c.runJob(f, j)
		c.mu.Lock()
		delete(c.queued, j.key)
		if ok {
			v.asked = c.now()
			c.byKey[j.key] = v
		}
		c.mu.Unlock()
	}
}

// refresh reads the pane's root and status; ok is false when every git slot
// was taken (nothing is stored: the next lookup queues it again).
func (c *overviewChanges) refresh(f *filesAPI, j overviewJob) (overviewChange, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), filesTimeout)
	defer cancel()
	v := overviewChange{at: c.now()}
	root, err := f.paneRootForRead(ctx, j.paneID)
	if err != nil {
		log.Printf("overview: root of pane %s: %v", j.paneID, err)
		v.failed = true
		return v, true
	}
	v.root, v.viewHidden = root, f.viewHidesRoot(root)
	if !root.IsRepo {
		return v, true
	}
	st, ok := f.statuses.peek(statusKey(root))
	if !ok {
		out, cut, err := f.git.output(ctx, gitCall{root: root.Root, safeDir: root.SafeDir, noFilters: true,
			heavy: true, noBackoff: true, tryOnly: true, limit: maxStatusOutput}, gitStatusArgs...)
		if errors.Is(err, errGitBusy) {
			return v, false
		}
		if err != nil {
			log.Printf("overview: git status of pane %s: %v", j.paneID, err)
			v.failed = true
			return v, true
		}
		st = parseStatus(out, cut)
	}
	v.status, v.branch, v.changed, v.truncated = true, st.Branch, len(st.Entries), st.Truncated
	return v, true
}
