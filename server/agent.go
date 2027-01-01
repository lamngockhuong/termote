package main

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Transcript reading limits. A Claude Code transcript grows without bound and
// a single line can carry megabytes (a pasted image, a large file read).
const (
	// agentCacheTTL lets every client polling one pane share one lookup.
	agentCacheTTL = 500 * time.Millisecond
	// agentMaxEntries is how many entries a first read returns.
	agentMaxEntries = 200
	// agentTailChunk is the first window read back from the end of the file;
	// it doubles until agentMaxEntries are found or agentTailMax is reached.
	agentTailChunk = 256 * 1024
	agentTailMax   = 8 * 1024 * 1024
	// agentMaxLine is the longest line parsed; longer ones become a clipped
	// entry without being decoded.
	agentMaxLine = 2 * 1024 * 1024
	// agentForwardMax caps how much a cursor read takes in one go; a client
	// further behind than this starts over from the end.
	agentForwardMax = 8 * 1024 * 1024
)

// AgentSession is the agent session a pane is running, as its backend found it.
type AgentSession struct {
	Agent string // "claude" | "codex" | "opencode"
	// ID: the agent's session id (a UUID; OpenCode's ses…), empty for an
	// OpenCode pane whose session is not known (its logo only).
	ID        string
	Status    string // working | idle | blocked | done | unknown
	ClaudeDir string // Claude Code: its config dir, where its transcripts live
	// ForkOf: the session a Claude Code started with `--resume <id>
	// --fork-session` was forked from (its argv), whose transcript is the
	// fork's until the fork writes its own with its first message.
	ForkOf string
	// Transcript: for a Claude Code session the history scan found, the
	// transcript it matched to the root, read instead of any other file of
	// the same id (Locate still checks it).
	Transcript string
	// ClaudeWindow: the context window Claude Code's argv chose (--model),
	// 0 when unknown (no --model, or no process to read: Herdr). The
	// overview prefers the model its transcript names (claudeModels).
	ClaudeWindow int64
	// ClaudeCompactEnv: CLAUDE_CODE_AUTO_COMPACT_WINDOW of the Claude Code
	// process's environment ("" when unset or no process to read), which
	// sets the window it compacts at (agent_claude_compact.go).
	ClaudeCompactEnv string
	// Codex: CODEX_HOME of the Codex process holding the rollout, the
	// resolved rollout path it holds open for writing, and the rollout's
	// rolloutIdentity when the process was found.
	CodexHome string
	Rollout   string
	RolloutID string
	// DialogsReadOnly: the status never says a dialog is open (Codex on
	// tmux, read from a rollout that records no approval request), so its
	// dialogs are shown, never answered from the client.
	DialogsReadOnly bool
	// PID and ProcStart identify the agent process (tmux), so a write can
	// check that the same process still runs before it touches the pane.
	PID       int
	ProcStart string
	Target    string // backend address of the pane: tmux "%N", herdr pane id
	// InMode: the pane shows tmux copy mode, which takes the keys sent to it
	// (only looked up for a write).
	InMode bool
	// Starting: the agent's process runs but its session is not known yet
	// (Claude Code has written no session file, Codex no rollout), as while
	// it shows a trust dialog at start. Only startingAgentLocator returns
	// one, never AgentSession: its ID is empty, and only a trust card is
	// read and answered for it.
	Starting bool
}

// startingAgentLocator is implemented by backends that can tell an agent
// process in a pane before its session is known: StartingAgent finds one
// only when AgentSession finds no session there.
type startingAgentLocator interface {
	StartingAgent(ctx context.Context, paneID string) (AgentSession, bool, error)
	StartingAgentNow(ctx context.Context, paneID string) (AgentSession, bool, error)
}

// agentSessionLocator is implemented by backends that can tell which agent
// session a pane runs. It is not part of Mux: a backend without it answers
// 404 on the agent routes.
type agentSessionLocator interface {
	AgentSession(ctx context.Context, paneID string) (AgentSession, bool, error)
}

// agentSessionLister is implemented by backends that can read what every
// pane's AgentSession needs in one call. The locator it returns answers from
// that reading, made when ListAgentSessions is called and never from a
// cache, and reads a pane the reading lacks on its own.
type agentSessionLister interface {
	ListAgentSessions(ctx context.Context) (agentSessionLocator, error)
}

// journalAdapter reads one agent's transcript format. An agent has an adapter
// and a locator that reports it.
type journalAdapter interface {
	Agent() string
	// Locate returns the transcript path of s, never built from client input.
	Locate(s AgentSession) (string, error)
	// Parse reads complete lines from r, which starts at byte offset start of
	// the file, and returns their entries plus the offset after the last
	// complete line. A trailing line without '\n' is still being written and
	// is left for the next read. It is Entries of what Rows returns.
	Parse(r io.Reader, start int64) ([]TranscriptEntry, int64)
	// Rows is Parse up to where one line starts to matter to another: each
	// line decoded on its own, those that can change nothing left out. The
	// rows of two adjacent ranges, joined, are the rows of the whole range.
	Rows(r io.Reader, start int64) ([]journalRow, int64)
	// Entries turns the rows of one range into its entries, leaving the rows
	// and their parts untouched, so rows can be kept and used again.
	Entries(rows []journalRow) []TranscriptEntry
}

// journalRow is one decoded transcript line. entry.off is the line's offset,
// whatever the kind.
type journalRow struct {
	kind   journalRowKind
	known  bool // Codex: a row in a form the parser knows
	entry  TranscriptEntry
	tokens *codexTokenCountRow // rowTokens
	size   int64               // about what keeping the row costs, in bytes
}

type journalRowKind uint8

const (
	rowEntry     journalRowKind = iota
	rowSilent                   // Codex: known, shows nothing
	rowTokens                   // Codex: token_count
	rowTurnStart                // Codex: task_started
	rowTurnEnd                  // Codex: task_complete
)

// newJournalRow is the row of a line of n bytes. What an entry holds was
// decoded from its line and each part is capped, so the smaller of the two
// bounds its text.
func newJournalRow(kind journalRowKind, e TranscriptEntry, n int64) journalRow {
	parts := int64(len(e.Parts))
	return journalRow{kind: kind, entry: e, size: 512*(1+parts) + min(n, parts*64*1024)}
}

// lineReader returns a reader of r for ReadSlice, which reports
// bufio.ErrBufferFull for a line longer than agentMaxLine, and what gives it
// back. The few lines a transcript grew by do not take an agentMaxLine buffer,
// which the pool has to allocate again after a garbage collection.
func lineReader(r io.Reader) (*bufio.Reader, func()) {
	if s, ok := r.(*io.SectionReader); ok && s.Size() < 64*1024 {
		return bufio.NewReaderSize(r, int(s.Size())+1), func() {}
	}
	br := lineReaders.Get().(*bufio.Reader)
	br.Reset(r)
	return br, func() {
		br.Reset(nil)
		lineReaders.Put(br)
	}
}

var journalAdapters = map[string]journalAdapter{"claude": claudeJournal{}, "codex": codexJournal{}}

type TranscriptEntry struct {
	ID    string           `json:"id"`
	TS    string           `json:"ts,omitempty"`
	Role  string           `json:"role"` // user | assistant | summary | note
	Parts []TranscriptPart `json:"parts"`
	off   int64            // offset of the line the entry came from
	// command: a Claude Code slash command as typed, whose images are in
	// the row that expands it (claudeJournal.Parse); parent: the uuid of
	// the row a Claude Code row follows. Neither is sent.
	command bool
	parent  string
	// viewHidesText: a view-only client gets none of the entry's text (an
	// OpenCode user message, whose text may be a command template expanded
	// with the output of the shell commands it ran). Never sent.
	viewHidesText bool
	// usage: the context the row's request filled (Claude assistant rows,
	// the last Codex assistant entry before a token_count row), for the
	// overview; never sent with the transcript.
	usage *entryUsage
}

// entryUsage is an assistant row's context size in tokens and its model.
// Codex also names its context window and the account's rate limits; a
// Codex row that carries only limits has noContext set.
type entryUsage struct {
	contextTokens int64
	model         string
	// cwd: the working directory a Claude Code row names, where its
	// project settings are (agent_claude_compact.go)
	cwd string
	// provider: an OpenCode model's provider, which its window is read by
	provider  string
	window    int64
	noContext bool
	limits    *codexLimits
}

// codexLimits is an account's rate limits as a token_count row recorded
// them at ts.
type codexLimits struct {
	plan    string
	windows []usageWindow
	ts      string
}

type TranscriptPart struct {
	Kind    string `json:"kind"` // text | thinking | tool | image
	Text    string `json:"text,omitempty"`
	Tool    string `json:"tool,omitempty"`
	ToolID  string `json:"toolId,omitempty"`
	Input   string `json:"input,omitempty"` // one-line summary of the tool input
	Result  string `json:"result,omitempty"`
	IsError bool   `json:"isError,omitempty"`
	// Declined: the user declined the call in the agent's dialog; not an
	// error (IsError is false)
	Declined bool `json:"declined,omitempty"`
	// Answers: what the user answered a question tool (Claude Code's
	// AskUserQuestion), from the result's record
	Answers []ToolAnswer `json:"answers,omitempty"`
	// Orphan: a tool result whose call is not in this read (older, or in an
	// earlier poll); the client attaches it by ToolID when it has the call.
	Orphan  bool `json:"orphan,omitempty"`
	Clipped bool `json:"clipped,omitempty"`
	// Detail: what the Chat view's card of a tool call shows beyond the
	// one-line Input; absent when the call has nothing more.
	Detail *ToolDetail `json:"detail,omitempty"`
	// Artifact: the claude.ai Artifact a call published, from the result's
	// structured record; the card links to it without opening the output.
	Artifact *ArtifactRef `json:"artifact,omitempty"`
	// Image: an image part's signed reference for agent/image; absent when
	// the agent's transcript keeps no image the server can serve.
	Image string `json:"image,omitempty"`
	// imageN: an image part's place among the images of its row;
	// imageOff: that row's offset when it is not the entry's own (a
	// command's images, in the row that expands it), else 0
	imageN   int
	imageOff int64
	// note: a text part that is one of Claude Code's notices (a command's
	// output, a hook's text) rather than the user's words, wherever it
	// sits in its row; never sent.
	note bool
}

// ToolDetail is a tool call's own description, its whole command and the
// text an edit replaced and put in, each capped.
type ToolDetail struct {
	Description string     `json:"description,omitempty"`
	Command     string     `json:"command,omitempty"`
	Edits       []ToolEdit `json:"edits,omitempty"`
	// Questions: what a question tool (Claude Code's AskUserQuestion) asked
	Questions []ToolQuestion `json:"questions,omitempty"`
	// Some of the above was cut, or edits of a sensitive file were left out
	Clipped bool `json:"clipped,omitempty"`
	Hidden  bool `json:"hidden,omitempty"`
}

// ArtifactRef is a published claude.ai Artifact: its link, whether the call
// created or updated it, and the version it is now at (0 when not given).
type ArtifactRef struct {
	URL     string `json:"url"`
	Action  string `json:"action"` // created | updated
	Version int    `json:"version,omitempty"`
}

// ToolQuestion is one question a question tool asked: its short header,
// its text, whether several options could be picked, and the options.
type ToolQuestion struct {
	Header      string       `json:"header,omitempty"`
	Question    string       `json:"question"`
	MultiSelect bool         `json:"multiSelect,omitempty"`
	Options     []ToolOption `json:"options,omitempty"`
}

// ToolOption is one option of a ToolQuestion.
type ToolOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// ToolAnswer is the user's answer to one question, by the question's text
// (several picked options are one answer, as the agent got it).
type ToolAnswer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// ToolEdit is one replacement of an edit; a new file has only New.
type ToolEdit struct {
	Old string `json:"old,omitempty"`
	New string `json:"new,omitempty"`
}

type transcriptResponse struct {
	Agent     string            `json:"agent"`
	SessionID string            `json:"sessionId"`
	Status    string            `json:"status"`
	Entries   []TranscriptEntry `json:"entries"`
	// Cursor continues a forward read; empty on a reply to a before read.
	Cursor string `json:"cursor"`
	// Before reads the entries older than this reply; empty at the start.
	Before string `json:"before,omitempty"`
	// Reset: the entries replace everything the client holds.
	Reset bool `json:"reset"`
}

// transcriptHead answers agent/transcript?head=1: the session alone.
type transcriptHead struct {
	Agent     string `json:"agent"`
	SessionID string `json:"sessionId"`
	Cursor    string `json:"cursor"`
}

// agentCursor is a position in one transcript file. Tokens are signed with a
// key that lives as long as the process, so a client can only send back a
// position the server issued.
type agentCursor struct {
	Session string `json:"s"`
	Offset  int64  `json:"o"`
	File    string `json:"f"` // file identity (device and inode where known)
}

var agentCursorKey = func() []byte {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		panic(err)
	}
	return k
}()

func cursorMAC(payload []byte) []byte {
	h := hmac.New(sha256.New, agentCursorKey)
	h.Write(payload)
	return h.Sum(nil)[:16]
}

func encodeCursor(c agentCursor) string {
	payload, _ := json.Marshal(c)
	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(cursorMAC(payload))
}

func decodeCursor(s string) (agentCursor, bool) {
	var c agentCursor
	p, sig, ok := strings.Cut(s, ".")
	if !ok {
		return c, false
	}
	enc := base64.RawURLEncoding
	payload, err1 := enc.DecodeString(p)
	mac, err2 := enc.DecodeString(sig)
	if err1 != nil || err2 != nil || !hmac.Equal(mac, cursorMAC(payload)) {
		return c, false
	}
	if json.Unmarshal(payload, &c) != nil || c.Offset < 0 {
		return c, false
	}
	return c, true
}

// ttlCache runs fn once per key for every caller that arrives while it runs
// or within ttl after, so N clients polling one pane cost one lookup.
type ttlCache[V any] struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[string]*ttlEntry[V]
}

type ttlEntry[V any] struct {
	done chan struct{}
	at   time.Time
	val  V
	err  error
}

func newTTLCache[V any](ttl time.Duration) *ttlCache[V] {
	return &ttlCache[V]{ttl: ttl, entries: map[string]*ttlEntry[V]{}}
}

func (c *ttlCache[V]) do(key string, fn func() (V, error)) (V, error) {
	return c.doAt(key, func() (V, time.Time, error) {
		v, err := fn()
		return v, time.Now(), err
	})
}

// doAt is do for an fn that also says when its value was read, so a value
// read before the call is not kept past ttl from that time.
func (c *ttlCache[V]) doAt(key string, fn func() (V, time.Time, error)) (V, error) {
	c.mu.Lock()
	now := time.Now()
	if e, ok := c.entries[key]; ok {
		select {
		case <-e.done:
			if now.Sub(e.at) < c.ttl {
				c.mu.Unlock()
				return e.val, e.err
			}
		default:
			c.mu.Unlock()
			<-e.done
			if time.Since(e.at) >= c.ttl {
				// Read too long before it was done (doAt): this caller's own.
				return c.doAt(key, fn)
			}
			return e.val, e.err
		}
	}
	for k, e := range c.entries {
		select {
		case <-e.done:
			if now.Sub(e.at) >= c.ttl {
				delete(c.entries, k)
			}
		default:
		}
	}
	e := &ttlEntry[V]{done: make(chan struct{}), err: errors.New("lookup failed")}
	c.entries[key] = e
	c.mu.Unlock()
	// Close done even if fn panics, or every later caller of key would wait
	// forever; they get the error set above.
	defer func() {
		if e.at.IsZero() {
			e.at = time.Now()
		}
		close(e.done)
	}()
	e.val, e.at, e.err = fn()
	return e.val, e.err
}

// peek is key's value when a call finished without error within ttl,
// without running anything.
func (c *ttlCache[V]) peek(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		select {
		case <-e.done:
			if e.err == nil && time.Since(e.at) < c.ttl {
				return e.val, true
			}
		default:
		}
	}
	var zero V
	return zero, false
}

// forgetFunc drops every entry whose key drop matches, as forgetPrefix does.
func (c *ttlCache[V]) forgetFunc(drop func(key string) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if drop(k) {
			delete(c.entries, k)
		}
	}
}

// forgetIf drops key's entry when its call is done and drop holds for its
// value; a call in flight is kept.
func (c *ttlCache[V]) forgetIf(key string, drop func(V) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		select {
		case <-e.done:
			if drop(e.val) {
				delete(c.entries, key)
			}
		default:
		}
	}
}

// forgetUnless drops every entry whose key starts with prefix, but for one
// whose call is done with a value keep holds for. A read in flight still
// answers its own waiters.
func (c *ttlCache[V]) forgetUnless(prefix string, keep func(V) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		select {
		case <-e.done:
			if keep(e.val) {
				continue
			}
		default:
		}
		delete(c.entries, k)
	}
}

// forgetPrefix drops every entry whose key starts with prefix, so the next
// do reads again. A read in flight still answers its own waiters.
func (c *ttlCache[V]) forgetPrefix(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if strings.HasPrefix(k, prefix) {
			delete(c.entries, k)
		}
	}
}

var (
	errNoAgentSession = inputError("no agent session in this pane")
	errNoTranscript   = inputError("transcript not found")
	// errTranscriptNotWritten: the session is known but its transcript does
	// not exist yet (Claude Code writes it with the first message).
	errTranscriptNotWritten = inputError("transcript not written yet")
	errInvalidBefore        = inputError("invalid before")
	errAgentUnsupported     = errors.New("agent not available")
)

// agentAPI serves /api/mux/panes/{id}/agent/*.
type agentAPI struct {
	m Mux
	// follower reads the snapshot while an agent given a message or just
	// started works, so its turn is in the activity ring.
	follower *activityFollower
	// holds are the requests of termote agents wait the server holds until
	// something they wait on changes.
	holds *activityHolds
	// nester nests linked worktrees by git in the snapshot (tmux, Zellij,
	// herdr-core); nil leaves the snapshot as the backend gives it.
	nester *gitNester
	// lan tells a full client that --lan is on in a network not trusted.
	lan *lanNetworkAPI
	// machines are the machines this server reaches, machinePoll reads
	// their snapshots; nil without any.
	machines    *machineManager
	machinePoll *machinePoller
	// desktopFeed hands the push watcher's events to the desktop app
	// (desktop_events.go).
	desktopFeed *desktopFeed
	// clientDebug: the UI debug log is on (client_debug.go)
	clientDebug bool
	// webhook sends the alerts to an outside destination (nil when the
	// server has no push dir).
	webhook  *alertWebhook
	loc      agentSessionLocator // nil when the backend has none
	sessions *ttlCache[agentLookup]
	reads    *ttlCache[transcriptResponse]
	input    *agentInput
	starts   *agentStarts
	// Set by registerCommandsRoute: the files routes' pane roots, the host
	// allowlist, the custom command listings and the server user's home
	// (for ~/.agents/skills).
	files    *filesAPI
	allowed  hostAllowlist
	commands *ttlCache[commandsResponse]
	home     string
	// history lists and reads the sessions of a pane's root.
	history *historyAPI
	// usage reads token usage from the journals; usageJobs fills the
	// overview's session totals in the background.
	usage     *usageAPI
	usageJobs *overviewUsageJobs
	// touched reads the files a session changed from its journals.
	touched *touchedAPI
	// uploads resolves image ids in a message; nil when the server has none.
	uploads *uploadStore
	// activity records each agent's status changes from the snapshots read.
	activity *activityTracker
	// menus keeps the menu checks of the agents at rest
	// (agent_menu_checks.go).
	menus *menuChecks
	// system samples the host's CPU, memory, disk and battery.
	system *systemSampler
	// gateWatch watches the machine while `termote gate` is used; nil without.
	gateWatch *gateWatch
	// overview shares one summary of every agent between clients; changes
	// holds their directories' changes, read in the background.
	overview *ttlCache[overviewRead]
	accounts *keptAccounts // agent_overview_accounts.go
	changes  *overviewChanges
	// subagents shares one read of a session's subagent tree between
	// clients; subagentState keeps how far each transcript was read.
	subagents     *ttlCache[subagentsResponse]
	subagentState *subagentStore
	// subagentWrites: the overview's read of when running subagents wrote
	subagentWrites *ttlCache[time.Time]
	// pending shares one read of the work about to go on (pending_work.go)
	pending *ttlCache[pendingWork]
	// claudeModels: the model each Claude transcript last names, for the
	// overview's context window.
	claudeModels *claudeModels
	// claudeCompact: the windows Claude sessions' status lines reported
	// they compact at (agent_claude_compact.go)
	claudeCompact *claudeCompactReports
	// devices: devices can be paired (the snapshot's caps.devices); set by
	// buildServer.
	devices bool
	// signins: password sessions can be listed and revoked (the
	// snapshot's caps.signins); set by buildServer.
	signins bool
	// templates: the prompt templates are usable (the snapshot's
	// caps.templates); set by buildServer.
	templates bool
	// recentGroups: the groups created last are kept (the snapshot's
	// caps.recentGroups, for a full client); set by buildServer.
	recentGroups bool
	// userTasks: the user's tasks are usable (the snapshot's
	// caps.userTasks); tasks: the pane tasks routes are mounted (the
	// snapshot's caps.tasks, with caps.files). Set by buildServer.
	userTasks bool
	tasks     bool
	// muxUpdate: GET /api/mux/mux-update answers (the backend has an
	// updater).
	muxUpdate bool
	// jobs is the job ledger, nil when it cannot be kept; wm makes and
	// lists worktrees, for the directory of a job's. Set by buildServer.
	jobs *jobStore
	// holdDir is where termote backend switch keeps its hold
	// (switch_hold.go), "" for none; openLeft opens the backend it left.
	holdDir  string
	switchMu sync.Mutex
	openLeft func(ctx context.Context, backend string) (Mux, error)
	// asking holds the asks an answer from the PWA is being sent for, or a
	// close or a dismissal is written for
	// (ask_routes.go): in memory only, so a server that stops mid-send
	// leaves no ask stuck.
	asking askReservations
	// ci follows the jobs' pull requests (job_ci.go); nil in a container
	// or without the files routes.
	ci *ciPoller
	// dispatch starts the jobs whose run the user approved
	// (job_dispatch.go); nil without the ledger or in a container.
	dispatch *dispatcher
	// checkGate: the slots the checks of jobs wait for; nil: none.
	checkGate *checkGate
	// dispatchFailed tells the user a job's dispatch failed for good (a
	// push); nil for none.
	dispatchFailed func(id string)
	// checkNeedsUser tells the user a job whose run is checked needs them:
	// it ended without a pass, lost its approval or stands still.
	checkNeedsUser func(id string)
	// runSources: the templates a derived job's approval comes from, by
	// source name: the schedules.
	runSources map[string]runTemplateSource
	// schedules: the cron schedules (schedule_store.go), nil without the
	// ledger; scheduleRun, their loop's state (schedule_runner.go).
	schedules   *scheduleStore
	scheduleRun scheduleRunner
	// prTriggers: the pull request triggers' loop (pr_trigger.go), nil
	// without the schedules; baseFetch fetches a trigger's base branch
	// before a job's worktree is made from it (base_fetch.go).
	prTriggers *prTriggerRunner
	// prProposals: the triggers agents proposed (pr_trigger_proposal.go),
	// kept apart from the triggers; prLooks, what the trigger's form read
	// of GitHub lately (pr_trigger_match.go).
	prProposals *prProposalStore
	prLooks     *prLooks
	baseFetch   *baseFetcher
	// finishEnv: the finishes refused over ignored .env files, waiting for
	// the user's confirm in the PWA (job_finish_env.go).
	finishEnv finishEnvAsks
	wm        worktreeMux
	// worktreeSlot is the worktree routes' change slot, which job finish
	// takes too; set by buildServer.
	worktreeSlot worktreeSlot
	// instanceID: this server's id (the snapshot's instanceId); set by
	// buildServer.
	instanceID string
	// settings holds an agent's proposal of PWA settings (the snapshot's
	// settingsProposal); set by buildServer.
	settings *settingsProposals
	// planLimits reads the accounts' plan limits (plan_limits.go); nil
	// leaves the overview's accounts to the transcripts. Set by
	// buildServer.
	planLimits *planLimits
	// claudeHook holds the Claude Code questions its hook relays
	// (claude_hook.go); claudeHookInst adds and removes the hook in Claude's
	// settings.json, nil on a server without the local socket. Set by
	// buildServer.
	claudeHook     *claudeHookStore
	claudeHookInst *claudeHookInstaller
	// setup: the worktree setup store and runs (nil when the state dir
	// cannot hold them); setupProposals the agent's proposal of one. Set
	// by buildServer.
	setup          *worktreeSetup
	setupProposals *worktreeSetupProposals
	// startFlags: the extra flags each agent kind starts with, set from the
	// desktop app (agent_start_flags_store.go); nil when the state dir
	// cannot hold them. Set by buildServer.
	startFlags *agentStartFlagsStore
	// cliStartMode: the mode a CLI start that names none takes
	// (cli_start_mode_store.go); nil when the state dir cannot hold it, and
	// such a start asks first. Set by buildServer.
	cliStartMode *cliStartModeStore
}

// codexEnv is the environment a Codex pane's account is looked up in: the
// default CODEX_HOME is the one start saved (planLimits), the server's own
// otherwise.
func (a *agentAPI) codexEnv(k string) string {
	if k == "CODEX_HOME" && a.planLimits != nil {
		return a.planLimits.codexDefault
	}
	return os.Getenv(k)
}

type agentLookup struct {
	s     AgentSession
	found bool
}

func newAgentAPI(m Mux) *agentAPI {
	loc, _ := m.(agentSessionLocator)
	backend := ""
	if m != nil {
		backend = m.Name()
	}
	a := &agentAPI{
		m:        m,
		loc:      loc,
		sessions: newTTLCache[agentLookup](agentCacheTTL),
		reads:    newTTLCache[transcriptResponse](agentCacheTTL),
		input:    newAgentInput(),
		starts:   newAgentStarts(),
		activity: newActivityTracker(time.Now, overlayBackend(backend), backend == "tmux"),
		menus:    newMenuChecks(),
		overview: newTTLCache[overviewRead](overviewTTL),
		accounts: newKeptAccounts(),
		changes:  newOverviewChanges(),

		usageJobs: newOverviewUsageJobs(),

		subagents:      newTTLCache[subagentsResponse](subagentsTTL),
		subagentState:  newSubagentStore(time.Now),
		subagentWrites: newTTLCache[time.Time](subagentsTTL),
		pending:        newTTLCache[pendingWork](agentCacheTTL),
		claudeModels:   newClaudeModels(),
		claudeCompact:  newClaudeCompactReports(),
		claudeHook:     newClaudeHookStore(),
	}
	a.follower = newActivityFollower(a.activity, m)
	a.holds = newActivityHolds()
	a.activity.screens = a.menuBlocked
	return a
}

func registerAgentRoutes(mux *http.ServeMux, m Mux, uploads *uploadStore) *agentAPI {
	a := newAgentAPI(m)
	a.uploads = uploads
	mux.HandleFunc("/api/mux/panes/{id}/agent/transcript", a.handleTranscript)
	mux.HandleFunc("/api/mux/panes/{id}/agent/subagents", a.handleSubagents)
	mux.HandleFunc("/api/mux/panes/{id}/agent/subagents/{agentId}/transcript", a.handleSubagentTranscript)
	mux.HandleFunc("/api/mux/panes/{id}/agent/image", a.handleImage)
	mux.HandleFunc("/api/mux/overview", a.handleOverview)
	mux.HandleFunc(pendingWorkRoute, a.handlePendingWork)
	a.registerInputRoutes(mux)
	a.registerJobRoutes(mux)
	return a
}

// session returns the pane's agent session, shared between concurrent
// requests for the same pane.
func (a *agentAPI) session(paneID string) (AgentSession, error) {
	if a.loc == nil {
		return AgentSession{}, errAgentUnsupported
	}
	r, err := a.sessions.do(paneID, func() (agentLookup, error) {
		ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
		defer cancel()
		s, ok, err := a.loc.AgentSession(ctx, paneID)
		return agentLookup{s, ok}, err
	})
	if err != nil {
		return AgentSession{}, err
	}
	if !r.found || r.s.ID == "" {
		return AgentSession{}, errNoAgentSession
	}
	return r.s, nil
}

// sharedSessions is for a pass that looks up the session of each of panes:
// the func it returns, called right before a pane's lookups, puts that
// pane's session in the cache from one reading of every pane, so the
// backend is not asked again for each. The reading is made at the first
// call, and counts from before it was asked: like any lookup, it is used
// for agentCacheTTL at most, after which session reads the pane itself, as
// it does when the reading failed, for fewer than two panes to look up, or
// on a backend that has none.
func (a *agentAPI) sharedSessions(panes []string) func(paneID string) {
	lister, ok := a.loc.(agentSessionLister)
	if !ok {
		return func(string) {}
	}
	var at time.Time
	list := sync.OnceValue(func() agentSessionLocator {
		missing := 0
		for _, id := range panes {
			if _, ok := a.sessions.peek(id); !ok {
				missing++
			}
		}
		if missing < 2 {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
		defer cancel()
		at = time.Now()
		l, err := lister.ListAgentSessions(ctx)
		if err != nil {
			return nil
		}
		return l
	})
	return func(paneID string) {
		if _, ok := a.sessions.peek(paneID); ok {
			return // nothing to wait for the list for
		}
		l := list()
		if l == nil || time.Since(at) >= a.sessions.ttl {
			return
		}
		a.sessions.doAt(paneID, func() (agentLookup, time.Time, error) {
			ctx, cancel := context.WithTimeout(context.Background(), muxTimeout)
			defer cancel()
			s, ok, err := l.AgentSession(ctx, paneID)
			return agentLookup{s, ok}, at, err
		})
	}
}

func (a *agentAPI) handleTranscript(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	// A read, but a cross-site page has no reason to start one (with
	// --no-auth it would make the server read the transcript for nothing).
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !requireAgentRead(w, r) {
		return
	}
	paneID := r.PathValue("id")
	s, err := a.session(paneID)
	if err != nil {
		a.agentError(w, "agent session", err)
		return
	}
	q := r.URL.Query()
	if q.Get("head") == "1" {
		// Only the session and a cursor naming it, what a reply to the agent
		// needs (agent/message): no entry is read, so no word of the
		// conversation is sent and no transcriptReads slot is taken. A read
		// of the transcript with that cursor starts at its tail.
		jsonOK(w, transcriptHead{Agent: s.Agent, SessionID: s.ID, Cursor: encodeCursor(agentCursor{Session: s.ID})})
		return
	}
	cursor, before := q.Get("cursor"), q.Get("before")
	// Only server-issued positions reach the cache key, so junk cursors
	// cannot each start a read of their own.
	if _, ok := decodeCursor(cursor); !ok {
		cursor = ""
	}
	if _, ok := decodeCursor(before); before != "" && !ok {
		a.agentError(w, "transcript", errInvalidBefore)
		return
	}
	res, err := a.readCached(s, cursor, before)
	if err != nil {
		a.agentError(w, "transcript", err)
		return
	}
	if isViewOnly(r) {
		res = viewTranscript(res)
	}
	jsonOK(w, res)
}

// transcriptReads bounds the transcript reads that run at once: each may
// hold agentTailMax of a file and a line buffer, and every signed cursor a
// client paged through is a read of its own, so many at once from one
// device, of any role, would grow the server's memory without bound. The
// next read waits for a slot.
var transcriptReads = make(chan struct{}, 4)

// readCached is readTranscript shared by every client asking for the same
// read within agentCacheTTL (the overview reads the tail, as the Chat view's
// first read does).
func (a *agentAPI) readCached(s AgentSession, cursor, before string) (transcriptResponse, error) {
	key := strings.Join([]string{s.Agent, s.ID, s.ClaudeDir, s.Transcript, s.CodexHome, s.Rollout, s.RolloutID, cursor, before}, "\x00")
	return a.reads.do(key, func() (transcriptResponse, error) {
		transcriptReads <- struct{}{}
		defer func() { <-transcriptReads }()
		return readTranscript(s, cursor, before)
	})
}

// compactedText is what a compaction summary reads as where its text is not
// shown: Codex's in every transcript, Claude Code's for a view-only client.
const compactedText = "Context compacted"

// viewTranscript is res as a view-only client reads it: the user's and the
// agent's words (text, thinking) and the images the user pasted. No tool
// part at all, so no tool's input, result or detail whatever file or command
// it names; no note (a shell command's output the user ran with `!`, a slash
// command's, a hook's), neither an entry nor a part of one beside the user's
// words; and of a compaction summary, which quotes what tools read, only
// compactedText. An entry left with no part is dropped. res is shared by
// every client through the read cache, so an entry changed is a copy.
func viewTranscript(res transcriptResponse) transcriptResponse {
	entries := make([]TranscriptEntry, 0, len(res.Entries))
	isTool := func(p TranscriptPart) bool { return p.Kind == "tool" || p.note }
	isText := func(p TranscriptPart) bool { return p.Kind == "text" }
	for _, e := range res.Entries {
		switch e.Role {
		case "note":
			continue
		case "summary":
			e.Parts = []TranscriptPart{{Kind: "text", Text: compactedText}}
		}
		if slices.ContainsFunc(e.Parts, isTool) {
			e.Parts = slices.DeleteFunc(slices.Clone(e.Parts), isTool)
		}
		if e.viewHidesText && slices.ContainsFunc(e.Parts, isText) {
			e.Parts = slices.DeleteFunc(slices.Clone(e.Parts), isText)
		}
		if len(e.Parts) > 0 {
			entries = append(entries, e)
		}
	}
	res.Entries = entries
	return res
}

// agentError answers like muxError, plus 404 for a pane without an agent.
func (a *agentAPI) agentError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, errAgentUnsupported):
		jsonError(w, errAgentUnsupported.Error(), http.StatusNotFound)
	case errors.Is(err, errNoAgentSession), errors.Is(err, errNoTranscript):
		jsonError(w, err.Error(), http.StatusNotFound)
	default:
		muxError(w, a.m, op, err)
	}
}

// readTranscript reads s's transcript: from the end when cursor is empty or no
// longer valid, after cursor when it is, or the entries older than before.
func readTranscript(s AgentSession, cursor, before string) (transcriptResponse, error) {
	if s.Agent == "opencode" {
		return readOpencodeTranscript(s, cursor, before)
	}
	adapter, ok := journalAdapters[s.Agent]
	if !ok {
		return transcriptResponse{}, errAgentUnsupported
	}
	path, err := adapter.Locate(s)
	if errors.Is(err, errTranscriptNotWritten) {
		// An empty conversation: its cursor names the session, so the
		// client can send the first message. The file it then finds has
		// another identity than this cursor's, so that read starts over.
		return transcriptResponse{
			Agent: s.Agent, SessionID: s.ID, Status: s.Status,
			Entries: []TranscriptEntry{}, Reset: true,
			Cursor: encodeCursor(agentCursor{Session: s.ID}),
		}, nil
	}
	if err != nil {
		return transcriptResponse{}, err
	}
	f, size, id, err := openTranscript(s, path)
	if err != nil {
		return transcriptResponse{}, err
	}
	defer f.Close()
	res := transcriptResponse{Agent: s.Agent, SessionID: s.ID, Status: s.Status}
	return readJournal(adapter, f, size, id, s.ID, res, cursor, before)
}

// readJournal reads f, a transcript open with its size and identity id, into
// res: from the end when cursor is empty or no longer valid, after cursor
// when it is, or the entries older than before. session is what its cursors
// name, so a cursor of another transcript starts the read over.
func readJournal(adapter journalAdapter, f journalReader, size int64, id, session string, res transcriptResponse, cursor, before string) (transcriptResponse, error) {
	sameFile := func(c agentCursor) bool { return c.Session == session && c.File == id && c.Offset <= size }
	var err error

	var page transcriptPage
	switch {
	case before != "":
		c, ok := decodeCursor(before)
		if !ok {
			return transcriptResponse{}, errInvalidBefore
		}
		if !sameFile(c) {
			// The session or file changed since the client's first read.
			page, err = readTailMemo(adapter, f, size, session, id)
			res.Reset = true
			res.Cursor = encodeCursor(agentCursor{session, page.end, id})
			break
		}
		// An older page is read once, as the Chat view pages back: it is not
		// remembered, so it never takes the place of the tail the overview reads.
		page, err = readTail(adapter, f, c.Offset)
	default:
		c, ok := decodeCursor(cursor)
		if cursor != "" && ok && sameFile(c) && size-c.Offset <= agentForwardMax && atLineStart(f, c.Offset) {
			page, err = parseRange(adapter, f, c.Offset, size)
			page.entries = foldToolResults(page.entries)
			res.Cursor = encodeCursor(agentCursor{session, page.end, id})
			break
		}
		page, err = readTailMemo(adapter, f, size, session, id)
		res.Reset = true
		res.Cursor = encodeCursor(agentCursor{session, page.end, id})
	}
	if err != nil {
		return transcriptResponse{}, err
	}
	res.Entries = page.entries
	if _, ok := adapter.(journalImageReader); ok {
		addImageRefs(res.Entries, session, id)
	}
	if res.Entries == nil {
		res.Entries = []TranscriptEntry{}
	}
	if page.start > 0 && (before != "" || res.Reset) {
		res.Before = encodeCursor(agentCursor{session, page.start, id})
	}
	return res, nil
}

// openJournal opens the transcript at path (found by the adapter's Locate)
// and returns it with its size and identity: device and inode where known,
// a Codex rollout's own id, else the file name.
func openJournal(s AgentSession, path string) (*os.File, int64, string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, 0, "", errNoTranscript
		}
		return nil, 0, "", err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, "", err
	}
	size, id := fi.Size(), fileIdentity(fi)
	if s.RolloutID != "" {
		// A Codex rollout's identity, read from the open file on Windows.
		if id = rolloutIdentity(path, f, fi); id != s.RolloutID {
			f.Close()
			return nil, 0, "", errNoTranscript // replaced since the locator found it
		}
	}
	if id == "" {
		// No device and inode (Windows): the file name still tells a new
		// rollout of the same session from the old one.
		id = filepath.Base(path)
	}
	return f, size, id, nil
}

// journalReader is a transcript as read: one file, or a Codex fork's
// rollout after the part of its parent's it was forked from.
type journalReader interface {
	io.ReaderAt
	io.Closer
}

// openTranscript is openJournal plus, for a Codex thread forked from
// another, the conversation before the fork (codexForkView).
func openTranscript(s AgentSession, path string) (journalReader, int64, string, error) {
	f, size, id, err := openJournal(s, path)
	if err != nil {
		return nil, 0, "", err
	}
	if s.Agent != "codex" {
		return f, size, id, nil
	}
	r, size, id := codexForkView(s.CodexHome, path, f, size, id)
	return r, size, id, nil
}

// transcriptPage is the entries parsed from the byte range [start, end).
type transcriptPage struct {
	entries    []TranscriptEntry
	start, end int64
}

// readTail returns the last agentMaxEntries entries that end at or before
// end (a line boundary, or the file size). It reads back in windows that
// double from agentTailChunk, parsing each byte once, until it has enough
// entries or has read agentTailMax.
func readTail(a journalAdapter, f io.ReaderAt, end int64) (transcriptPage, error) {
	return tailPage(end, func(lo, hi int64) (transcriptPage, error) { return parseRange(a, f, lo, hi) })
}

// tailPage is readTail over parse, which is parseRange or answers as it does.
func tailPage(end int64, parse func(lo, hi int64) (transcriptPage, error)) (transcriptPage, error) {
	var chunks [][]TranscriptEntry // newest first
	hi, lo, pageEnd := end, end, int64(-1)
	var folded []TranscriptEntry
	for window := int64(agentTailChunk); lo > 0 && end-lo < agentTailMax; window *= 2 {
		lo = max(0, hi-window, end-agentTailMax)
		page, err := parse(lo, hi)
		if err != nil {
			return transcriptPage{}, err
		}
		if page.start >= hi {
			continue // no line starts in [lo, hi): a long line, read further back
		}
		if pageEnd < 0 {
			pageEnd = page.end
		}
		chunks = append(chunks, page.entries)
		hi = page.start
		folded = foldToolResults(oldestFirst(chunks))
		if len(folded) >= agentMaxEntries {
			break
		}
	}
	if pageEnd < 0 {
		return transcriptPage{start: lo, end: lo}, nil // no complete line
	}
	if len(folded) <= agentMaxEntries {
		return transcriptPage{entries: folded, start: hi, end: pageEnd}, nil
	}
	// Keep the rows from the first kept entry on and fold them again, so a
	// result whose call is cut off stays an orphan instead of being lost with
	// its call.
	boundary := folded[len(folded)-agentMaxEntries].off
	var kept []TranscriptEntry
	for _, e := range oldestFirst(chunks) {
		if e.off >= boundary {
			kept = append(kept, e)
		}
	}
	entries := foldToolResults(kept)
	// Results whose call was cut off stay as orphan entries; drop the oldest
	// so the page holds agentMaxEntries, and the next page starts at them.
	if n := len(entries) - agentMaxEntries; n > 0 {
		entries = entries[n:]
		boundary = entries[0].off
	}
	return transcriptPage{entries: entries, start: boundary, end: pageEnd}, nil
}

func oldestFirst(chunks [][]TranscriptEntry) []TranscriptEntry {
	var out []TranscriptEntry
	for i := len(chunks) - 1; i >= 0; i-- {
		out = append(out, chunks[i]...)
	}
	return out
}

// foldToolResults moves each orphan tool result onto the call with the same
// tool id earlier in entries, dropping entries left empty. It returns new
// entries and leaves the given ones untouched.
func foldToolResults(entries []TranscriptEntry) []TranscriptEntry {
	out := make([]TranscriptEntry, 0, len(entries))
	type ref struct{ entry, part int }
	calls := map[string]ref{}
	for _, e := range entries {
		kept := make([]TranscriptPart, 0, len(e.Parts))
		for _, p := range e.Parts {
			if p.Kind != "tool" || p.ToolID == "" {
				kept = append(kept, p)
				continue
			}
			if !p.Orphan {
				calls[p.ToolID] = ref{len(out), len(kept)}
				kept = append(kept, p)
				continue
			}
			r, ok := calls[p.ToolID]
			if !ok {
				kept = append(kept, p)
				continue
			}
			delete(calls, p.ToolID)
			parts := kept // the call is in this same row
			if r.entry < len(out) {
				parts = out[r.entry].Parts
			}
			call := &parts[r.part]
			call.Result, call.IsError, call.Clipped = p.Result, p.IsError, call.Clipped || p.Clipped
			call.Declined, call.Answers = p.Declined, p.Answers
			call.Artifact = p.Artifact
		}
		if len(kept) > 0 {
			e.Parts = kept
			out = append(out, e)
		}
	}
	return out
}

// parseRange parses the complete lines in [start, end), with tool results not
// yet folded. A start inside a line skips to the next one; a range in which no
// line starts returns start = end.
func parseRange(a journalAdapter, f io.ReaderAt, start, end int64) (transcriptPage, error) {
	start, ok := lineStartIn(f, start, end)
	if !ok {
		return transcriptPage{start: end, end: end}, nil
	}
	entries, next := a.Parse(io.NewSectionReader(f, start, end-start), start)
	return transcriptPage{entries: entries, start: start, end: next}, nil
}

// lineStartIn is the first offset from start on that begins a line, as far as
// end; ok is false when no line ends in [start, end) for one to begin after.
func lineStartIn(f io.ReaderAt, start, end int64) (at int64, ok bool) {
	if start <= 0 || atLineStart(f, start) {
		return start, true
	}
	br := bufio.NewReader(io.NewSectionReader(f, start, end-start))
	for {
		b, err := br.ReadSlice('\n')
		start += int64(len(b))
		if err == nil {
			return start, true
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return 0, false
		}
	}
}

// atLineStart reports whether off begins a line: the start of the file, or
// right after a '\n'.
func atLineStart(f io.ReaderAt, off int64) bool {
	if off == 0 {
		return true
	}
	var b [1]byte
	n, err := f.ReadAt(b[:], off-1)
	if n != 1 || (err != nil && !errors.Is(err, io.EOF)) {
		log.Printf("agent transcript: read at %d: %v", off-1, err)
		return false
	}
	return b[0] == '\n'
}
