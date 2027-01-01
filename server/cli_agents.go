package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"
)

// termote agents: the coding agents in the running server's panes, for an
// agent that coordinates them (the orchestrator skill). Every command calls
// a route the PWA uses, over the local socket only: the socket signs the
// CLI in as its own OS user, so no password or token is ever sent, printed
// or needed, and --no-auth makes no difference. A pane is named by its id
// or a name only one pane has; a command that writes reaches one pane,
// and only wait reads several.

const agentsUsage = `usage: termote agents list [--json]
       termote agents read <pane> [--all] [--json]
       termote agents send <pane> <text | ->
       termote agents wait <pane>[@<seq>]... [--after <seq>] [--timeout <duration>]
       termote agents wait --job <id>... [--timeout <duration>]
       termote agents wait --mine [--timeout <duration>]
       termote agents answer <pane> [<option number> | cancel | next | --text <answer> | --delegated]
       termote agents answer <pane> <answer per question>... [--field <n>=<answer>]... (a form: <number>, <n>,<n> or -)
       termote agents stop <pane> --cursor <cursor>
       termote agents diff <pane> [--stat] [--base <branch>]
       termote agents start --workspace <id | name> --kind <claude | codex | opencode> [--name <tab name>]
                            [--worktree <new branch, or one with a worktree> [--base <branch>]] [--title <title> | --job <id>]
                            [--mode default | plan | read-only] [<prompt> | -]
       termote agents start --job <id> [--name <tab name>] (a job whose run the user approved: as approved, in that mode)
       termote agents jobs [--workspace <id | name>] [--mine] [--ready] [--auto] [--all] [--json]
       termote agents job add [--title <title>] [--issue <number>] [--pane <pane>] [--note <text | ->] [--priority high|normal|low] [--after <job>]... [--workspace <id | name>] [--kind claude|codex|opencode [--mode <mode>] [--worktree <branch> [--base <ref>]] [--setup full|none] [--check | --no-check] [--after-check | --no-after-check]] [--json]
       termote agents job show <id> [--json]
       termote agents job set <id> [--state active|review|done|failed|abandoned] [--title <title>] [--note <text | ->] [--pane <pane>] [--pr <number>]... [--no-pr <number>]... [--priority high|normal|low] [--after <job>]... [--no-after <job>]... [--workspace <id | name> | --no-workspace] [--issue <number> | --no-issue] [--kind claude|codex|opencode [--mode <mode>] [--worktree <branch> [--base <ref>]] [--setup full|none] [--check | --no-check] [--after-check | --no-after-check]] [--no-run]
       termote agents job ci <id> [--refresh] [--send | --send-review] [--json]
       termote agents job remove <id>
       termote agents job finish <id> [--close] [--remove-worktree] [--close-tabs <key>[,<key>...]] [--json]
       termote agents job export <id>... [--out <file>]
       termote agents job import <file | -> [--workspace <id | name>] [--dry-run] [--json]
       termote agents jobs prune [--older-than <duration>] [--dry-run] [--json]
       termote agents ask add --text <question | -> [--choice <choice>]... [--job <id>] [--json]
       termote agents ask list [--all] [--json]
       termote agents ask close <Qn> [--answer <answer>]
       termote agents schedule list [--json]
       termote agents schedule propose [--workspace <id | name>] <json | -> (the user applies it in the PWA)
       termote agents trigger list [--json]
       termote agents trigger propose [--workspace <id | name>] <json | -> (the user saves it in the PWA)
       termote agents automation off (Termote starts no job on its own; the user turns it on again in the PWA)
       termote agents --machine <label | id> <command> (any but ask and automation: on one of your machines)`

// The exit statuses of agents wait besides 0 (a turn ended), 1 (an error)
// and 2 (usage). With several panes ending at once, the gravest wins. stop
// has its own (agentsExitStillWorking).
const (
	agentsExitDialog  = 3 // the agent waits on a dialog
	agentsExitTimeout = 4 // still working when --timeout passed
	agentsExitGone    = 5 // the pane no longer runs an agent
	agentsExitIdle    = 6 // no pane works and none ended since the mark
	agentsExitReset   = 7 // the server dropped the changes after the mark
	// agentsExitStillWorking: stop sent Esc but the agent still works
	agentsExitStillWorking = 8
	// agentsExitNotDelegated: answer --delegated found no grant that covers
	// the dialog; the user answers it
	agentsExitNotDelegated = 9
	// agentsExitNothingFailed: job ci --send found no failed check, or
	// --send-review no review
	agentsExitNothingFailed = 10
	// agentsExitNoAgent: job ci --send or --send-review found the job's
	// agent gone
	agentsExitNoAgent = 11
	// agentsExitOffline (12, cli_agents_wait_multi.go): the machines a
	// wait was left with stopped answering
)

// The longest each kind of request may take. A message can wait minutes for
// the pane's lock and a long paste (agentRequestMost); a start polls the
// pane for a few seconds; reads answer at once.
var (
	agentsReadTimeout  = 15 * time.Second
	agentsWriteTimeout = agentRequestMost + 30*time.Second
	agentsStartTimeout = 2 * time.Minute
	// agentsWaitEvery: how often wait polls at most (waitNextPoll holds the
	// pause longer while nothing changes); agentsWaitGrace:
	// how long an agent that has not started working (a message just sent)
	// is given to start before wait reports it done.
	agentsWaitEvery = 2 * time.Second
	agentsWaitGrace = 10 * time.Second
	// agentsWaitFailures snapshot reads in a row that fail end a wait.
	agentsWaitFailures = 5
	// agentsStartEvery: how often start follows the agent's start.
	agentsStartEvery = time.Second
	// agentsStopEvery: how often stop looks whether the turn ended, for at
	// most agentsStopWait.
	agentsStopEvery = time.Second
	agentsStopWait  = 8 * time.Second
	// agentsTabPaneWait: how long start gives a new tab's pane to show, and
	// to show its workspace's folder, read every agentsTabPaneEvery.
	agentsTabPaneWait  = 5 * time.Second
	agentsTabPaneEvery = 200 * time.Millisecond
)

// agentsReadMax bounds an answer the CLI reads: a transcript tail is up to
// 8 MiB of the file, which JSON escaping can make several times larger.
var agentsReadMax = 64 << 20

func (c *cli) cmdAgents(args []string) error {
	machine, args, onMachine, err := splitMachineFlag(args)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return usageError(agentsUsage)
	}
	if onMachine {
		return c.agentsOnMachine(machine, args)
	}
	return c.agentsDispatch(args)
}

// agentsDispatch runs one agents command, on the machine c.machine names.
func (c *cli) agentsDispatch(args []string) error {
	switch args[0] {
	case "list", "ls":
		return c.agentsList(args[1:])
	case "read":
		return c.agentsRead(args[1:])
	case "send":
		return c.agentsSend(args[1:])
	case "wait":
		return c.agentsWaitRoute(args[1:])
	case "answer":
		return c.agentsAnswer(args[1:])
	case "stop":
		return c.agentsStop(args[1:])
	case "diff":
		return c.agentsDiff(args[1:])
	case "start":
		return c.agentsStart(args[1:])
	case "jobs":
		return c.agentsJobs(args[1:])
	case "job":
		return c.agentsJob(args[1:])
	case "ask":
		return c.agentsAsk(args[1:])
	case "schedule":
		return c.agentsSchedule(args[1:])
	case "trigger":
		return c.agentsTrigger(args[1:])
	case "automation":
		return c.agentsAutomation(args[1:])
	}
	return usageError("unknown agents command: %s\n%s", args[0], agentsUsage)
}

// agentsPort is the port of the native server to talk to, or why there is
// none to reach over a local socket.
func (c *cli) agentsPort() (int, error) {
	port, ok := c.nativePort()
	if !ok {
		return 0, errors.New("termote agents is not supported in container mode (the container has no local socket); " +
			"run Termote natively (termote start) to coordinate agents from the command line")
	}
	return port, nil
}

// nativePort is the port of the native server, false when Termote runs in a
// container instead.
func (c *cli) nativePort() (int, bool) {
	saved, _ := c.loadConfig()
	if saved != nil && saved.Container != nil && c.installedSupervisor() == nil {
		return 0, false
	}
	return c.savedPort(saved), true
}

// agentsReply is the server's answer to one request.
type agentsReply struct {
	status int
	body   []byte
}

// agentsErrorBody is what a refused agent request carries.
type agentsErrorBody struct {
	Error  string          `json:"error"`
	Code   string          `json:"code"`
	Prompt json.RawMessage `json:"prompt"`
}

func (r agentsReply) failure() agentsErrorBody {
	var e agentsErrorBody
	json.Unmarshal(r.body, &e)
	return e
}

// agentsCall sends method path with body (JSON when not nil) over the local
// socket and reads the answer. It never falls back to TCP. Under --machine,
// a route of the machine goes through this server's proxy to it.
func (c *cli) agentsCall(port int, method, path string, body any, timeout time.Duration) (agentsReply, error) {
	r, err := c.agentsCallOn(port, c.machine.id, method, path, body, timeout)
	if err == nil {
		err = c.machineReplyError(r)
	}
	return r, err
}

// agentsCallOn is agentsCall on machine (this server when "").
func (c *cli) agentsCallOn(port int, machine, method, path string, body any, timeout time.Duration) (agentsReply, error) {
	r, err := c.agentsCallUpTo(agentsReadMax, port, machine, method, path, body, timeout)
	if err == nil && len(r.body) > agentsReadMax {
		return agentsReply{}, fmt.Errorf("the server's answer is larger than %d MB", agentsReadMax>>20)
	}
	return r, err
}

// agentsCallUpTo is agentsCallOn reading one byte past most, and no further.
func (c *cli) agentsCallUpTo(most, port int, machine, method, path string, body any, timeout time.Duration) (agentsReply, error) {
	path = machineAPIPath(machine, path)
	var data []byte
	// A json.RawMessage goes as written: json.Marshal would escape its <, >
	// and & again (job import's bodies keep them, rawJSON).
	if raw, ok := body.(json.RawMessage); ok {
		data = raw
	} else if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return agentsReply{}, err
		}
	}
	resp, out := c.socketRequestWithin(port, method, path, data, timeout)
	switch out {
	case socketUnused:
		return agentsReply{}, fmt.Errorf("Termote did not answer on port %d over its local socket: it is not running natively (start it: termote start), or it did not answer in time (check: termote status)", port)
	case socketMaybeSent:
		return agentsReply{}, errAgentsMaybeSent
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(most)+1))
	if err != nil {
		return agentsReply{}, fmt.Errorf("%w: %v", errAgentsAnswerLost, err)
	}
	return agentsReply{status: resp.StatusCode, body: b}, nil
}

// agentsGet reads path into out, or says why the server refused.
func (c *cli) agentsGet(port int, path string, out any) error {
	return c.agentsGetWithin(port, path, out, agentsReadTimeout)
}

// agentsGetWithin is agentsGet with a timeout of its own.
func (c *cli) agentsGetWithin(port int, path string, out any, timeout time.Duration) error {
	r, err := c.agentsCall(port, http.MethodGet, path, nil, timeout)
	if err != nil {
		return err
	}
	if r.status != http.StatusOK {
		return agentsRefusal(r)
	}
	if err := json.Unmarshal(r.body, out); err != nil {
		return fmt.Errorf("unexpected answer from the server: %v", err)
	}
	c.keepSafeRemote(out)
	return nil
}

// agentsRefusal words a refused request, with the server's code when it
// sent one. The server's text is a safe message (codedError, agentFailure);
// it is still printed without control characters.
func agentsRefusal(r agentsReply) error {
	e := r.failure()
	msg := plainText(e.Error)
	switch {
	case r.status == http.StatusNotFound && msg == "not found":
		return errors.New("the running server does not know this request; update it: termote update")
	case msg == "" && e.Code == "":
		return fmt.Errorf("the server answered HTTP %d", r.status)
	case e.Code == "":
		return fmt.Errorf("the server refused: %s", msg)
	}
	hint := ""
	switch e.Code {
	case "input_has_draft":
		hint = "; the user typed something in the terminal's input box: ask them to send or clear it"
	case "input_busy":
		hint = "; try again in a moment"
	case "session_changed", "target_changed":
		hint = "; check the pane again: termote agents list"
	case "prompt_changed":
		hint = "; read the dialog again: termote agents answer <pane>"
	case "held_same_dialog":
		hint = "; read the dialog again before another answer: termote agents answer <pane>"
	case "agent_not_working":
		hint = "; nothing to stop"
	case "agent_no_turn":
		hint = "; its answer may be written already: read it (termote agents read <pane>)"
	case "agent_blocked":
		hint = "; it waits on a dialog: termote agents answer <pane>"
		var p AgentPrompt
		if json.Unmarshal(e.Prompt, &p) == nil && strings.TrimSpace(p.Title) != "" {
			hint = fmt.Sprintf("; it waits on the dialog \"%s\": termote agents answer <pane>", clipLine(p.Title, 120))
		}
	case "answer_always_refused":
		hint = "; only the user picks an option that stops it asking, that trusts, or that delivers a held message: ask the user, or answer another option (Yes this once, No, Not now, Deny)"
	case "answer_dialog_cut":
		hint = "; the card is not the whole dialog: ask the user to read and answer it in the terminal, or refuse it (No)"
	case "grant_pwa_only":
		hint = "; only the user gives a grant, from the PWA"
	case "ci_gh_auth":
		hint = "; the user runs gh auth login on the server's machine"
	case "ci_gh_missing":
		hint = "; the user installs the GitHub CLI (gh) on the server's machine"
	case "ci_no_repo":
		hint = "; attach the pull request's number with termote agents job set <id> --pr <number> once the job's branch is on GitHub"
	case "ci_busy":
		hint = "; try again in a minute"
	case "job_workspace_bound":
		hint = "; its workspace is the one it was started in"
	case "job_cycle":
		hint = "; see the order: termote agents job show <id>"
	case "job_after_missing":
		hint = "; see the jobs: termote agents jobs --all"
	case "job_workspace_unknown":
		hint = "; see the workspaces: termote agents list"
	case "interrupt_pending":
		hint = "; it was just stopped: check it with termote agents list"
	case "busy":
		hint = "; another worktree change is still running: try again in a moment"
	case "linked_source":
		hint = "; run start from the main checkout's workspace, not from a worktree"
	case "pane_busy":
		hint = "; the pane runs a program, not its bare shell"
	case "branch_exists":
		hint = "; pick a new branch name"
	case "invalid_name":
		hint = "; it is not a valid branch name"
	case "open_failed":
		hint = "; the worktree was made: open it from the PWA, then start the agent there"
	case "unknown":
		hint = "; check the PWA's worktrees before trying again"
	case "job_unfinished":
		hint = "; finish it first: termote agents job set <id> --state abandoned"
	case "run_changed":
		hint = "; the job changed: read it again (termote agents job show <id>); the user approves it as it is now"
	case "run_mismatch":
		hint = "; leave out what the run already says (termote agents start --job <id>), or propose another run for the user to approve"
	case "run_bound":
		hint = "; a worktree is bound to the job already, not the one its run would make: start the task without --job, then give the job that pane (termote agents job set <id> --pane <pane>)"
	case "run_stopped":
		hint = "; see why: termote agents job show <id>"
	case "run_no_workspace":
		hint = "; open its repository in a workspace first"
	case "run_no_folder":
		hint = "; the user opens a workspace in the folder its run was approved for, with its panes in that folder (termote agents job show <id>)"
	case "job_conflict":
		hint = "; read it again: termote agents job show <id>"
	}
	if e.Code == "input_not_ready" && strings.Contains(msg, "dialog") {
		hint = "; answer it first: termote agents answer <pane>"
	}
	return fmt.Errorf("the server refused: %s (%s)%s", msg, plainText(e.Code), hint)
}

// snapPane is one pane of the snapshot, with where it is.
type snapPane struct {
	group Group
	tab   Tab
	pane  Pane
}

// label is the name the pane goes by: the name the user gave it, else its
// tab's.
func (p snapPane) label() string {
	if p.pane.Name != "" {
		return p.pane.Name
	}
	return p.tab.Name
}

// ref names the pane for a person: workspace/label.
func (p snapPane) ref() string {
	return p.group.Name + "/" + p.label()
}

// key names the pane as the server's activity does (activityKey): its
// tab's key when the pane's id is the tab's, else the pane's id.
func (p snapPane) key() string {
	return activityKey(p.tab, p.pane)
}

func (p snapPane) status() string {
	if p.pane.Agent == nil {
		return ""
	}
	return p.pane.Agent.Status
}

func (p snapPane) cwd() string {
	if p.pane.Process == nil {
		return ""
	}
	return p.pane.Process.Cwd
}

// snapshotPanes lists every pane of s in order.
func snapshotPanes(s Snapshot) []snapPane {
	var out []snapPane
	for _, g := range s.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				out = append(out, snapPane{group: g, tab: t, pane: p})
			}
		}
	}
	return out
}

// resolvePane finds the pane name names: its id, else the only pane whose
// label or workspace/label it is. Several matches are refused with the
// candidates, never guessed between.
func resolvePane(s Snapshot, name string) (snapPane, error) {
	panes := snapshotPanes(s)
	for _, p := range panes {
		if p.pane.ID == name {
			return p, nil
		}
	}
	// A name counts the panes that run an agent: a shell pane beside an
	// agent in its tab shares the tab's name without making it ambiguous.
	// Only a name no agent has falls back to every pane.
	var found, any []snapPane
	for _, p := range panes {
		if p.label() == name || p.ref() == name {
			any = append(any, p)
			if p.pane.Agent != nil {
				found = append(found, p)
			}
		}
	}
	if len(found) == 0 {
		found = any
	}
	switch len(found) {
	case 0:
		return snapPane{}, fmt.Errorf("no pane is named %q; see: termote agents list", plainText(name))
	case 1:
		return found[0], nil
	}
	names := make([]string, len(found))
	for i, p := range found {
		names[i] = fmt.Sprintf("%s (id %s)", plainText(p.ref()), plainText(p.pane.ID))
	}
	return snapPane{}, fmt.Errorf("%d panes are named %q; name one by its id: %s", len(found), plainText(name), strings.Join(names, ", "))
}

// agentsSnapshot reads the server's snapshot.
func (c *cli) agentsSnapshot(port int) (Snapshot, error) {
	var s Snapshot
	err := c.agentsGet(port, "/api/mux/snapshot", &s)
	return s, err
}

// agentsPane resolves name to a pane running an agent.
func (c *cli) agentsPane(port int, name string) (snapPane, error) {
	p, _, err := c.agentsPaneIn(port, name)
	return p, err
}

// agentsPaneIn is agentsPane with the snapshot it resolved name in.
func (c *cli) agentsPaneIn(port int, name string) (snapPane, Snapshot, error) {
	s, err := c.agentsSnapshot(port)
	if err != nil {
		return snapPane{}, s, err
	}
	p, err := resolvePane(s, name)
	if err != nil {
		return snapPane{}, s, err
	}
	if p.pane.Agent == nil {
		return snapPane{}, s, fmt.Errorf("pane %s (%s) runs no agent", plainText(p.pane.ID), plainText(p.ref()))
	}
	return p, s, nil
}

// agentsOtherPane is agentsPane refusing the pane this command runs in,
// with refusal (its %s the pane id), when its environment says so for sure
// (selfPaneID); where it cannot tell (psmux), the pane is not
// refused.
func (c *cli) agentsOtherPane(port int, name, refusal string) (snapPane, error) {
	p, s, err := c.agentsPaneIn(port, name)
	if err != nil {
		return snapPane{}, err
	}
	if p.pane.ID == c.selfPaneID(s) {
		return snapPane{}, fmt.Errorf(refusal, plainText(p.pane.ID))
	}
	return p, nil
}

func panePath(id, rest string) string {
	return "/api/mux/panes/" + url.PathEscape(id) + rest
}

// agentRow is one agent as list prints it.
type agentRow struct {
	Pane           string   `json:"pane"`
	Name           string   `json:"name"`
	Workspace      string   `json:"workspace"`
	WorkspaceID    string   `json:"workspaceId"`
	Tab            string   `json:"tab"`
	TabID          string   `json:"tabId"`
	Agent          string   `json:"agent"`
	Status         string   `json:"status"`
	Since          string   `json:"since,omitempty"`
	Cwd            string   `json:"cwd,omitempty"`
	Branch         string   `json:"branch,omitempty"`
	Changed        *int     `json:"changed,omitempty"`
	ContextPercent *float64 `json:"contextPercent,omitempty"`
	LastText       string   `json:"lastText,omitempty"`
	LastTS         string   `json:"lastTs,omitempty"`
	// Self: the pane this command runs in, when its environment says so
	// for sure (selfPaneID).
	Self bool `json:"self,omitempty"`
	// Background: what Claude Code still runs in the background once its
	// turn's answer is written ("1 background agent", "2 shells"), as its
	// screen says; with status working, the turn only waits on it.
	Background string `json:"background,omitempty"`
}

// workspaceRow is one workspace: its directory when every pane that reports
// one is in the same, else empty (not clear which).
type workspaceRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Cwd  string `json:"cwd,omitempty"`
}

type agentsListing struct {
	Backend    string `json:"backend"`
	AgentStart bool   `json:"agentStart"`
	// Latest: the mark a first wait on any of these agents starts from,
	// read after the snapshot listed, so a change it showed is not after it;
	// absent when the server could not say (one older than the activity).
	Latest *uint64 `json:"latest,omitempty"`
	// Self: the pane this command runs in, empty when not known for sure.
	Self string `json:"self,omitempty"`
	// Machine: the machine listed (--machine); absent for this server.
	Machine    *machineName   `json:"machine,omitempty"`
	Agents     []agentRow     `json:"agents"`
	Workspaces []workspaceRow `json:"workspaces"`
}

func (c *cli) agentsList(args []string) error {
	asJSON := false
	fs := c.newFlagSet("agents list")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError(agentsUsage)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	s, err := c.agentsSnapshot(port)
	if err != nil {
		return err
	}
	// The overview adds each agent's last words, branch and context; the
	// list stands without it.
	var ov overviewResponse
	if err := c.agentsGet(port, "/api/mux/overview", &ov); err != nil {
		ov = overviewResponse{}
	}
	byPane := map[string]overviewPane{}
	for _, p := range ov.Panes {
		byPane[p.PaneID] = p
	}
	l := agentsListing{Backend: s.Backend, AgentStart: s.Caps.AgentStart, Self: c.selfPaneID(s),
		Agents: []agentRow{}, Workspaces: []workspaceRow{}}
	if c.machine.id != "" {
		l.Machine = &machineName{ID: c.machine.id, Label: c.machine.label}
	}
	if latest, err := c.activityLatest(port); err == nil {
		l.Latest = &latest
	}
	for _, g := range s.Groups {
		l.Workspaces = append(l.Workspaces, workspaceRow{ID: g.ID, Name: g.Name, Cwd: groupCwd(g)})
	}
	for _, p := range snapshotPanes(s) {
		if p.pane.Agent == nil {
			continue
		}
		row := agentRow{Pane: p.pane.ID, Name: p.label(), Workspace: p.group.Name, WorkspaceID: p.group.ID,
			Tab: p.tab.Name, TabID: p.tab.ID, Agent: p.pane.Agent.Name, Status: p.pane.Agent.Status,
			Since: p.pane.Agent.Since, Cwd: p.cwd(), Self: l.Self != "" && p.pane.ID == l.Self}
		if row.Agent == "claude" && row.Status != "blocked" {
			// A dialog its status does not report (a menu over the box)
			// still makes it wait on the user.
			if dialog, bg := c.paneScreen(port, p.pane.ID); dialog {
				row.Status = "blocked"
			} else {
				row.Background = bg
			}
		}
		if o, ok := byPane[p.pane.ID]; ok {
			row.Branch, row.Changed, row.LastText, row.LastTS = o.Branch, o.Changed, o.LastText, o.LastTS
			if o.Usage != nil {
				row.ContextPercent = o.Usage.ContextPercent
			}
		}
		l.Agents = append(l.Agents, row)
	}
	if asJSON {
		return c.agentsJSON(l)
	}
	if len(l.Agents) == 0 {
		fmt.Fprintln(c.out, "No agent runs in any pane.")
	} else {
		tw := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "PANE\tWORKSPACE/NAME\tAGENT\tSTATUS\tSINCE\tDIR")
		for _, r := range l.Agents {
			name := r.Workspace + "/" + r.Name
			if r.Self {
				name += " (this pane)"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", plainText(r.Pane), plainText(name),
				plainText(r.Agent), dash(plainText(statusText(r))), dash(sinceText(r.Since)), dash(plainText(r.Cwd)))
		}
		tw.Flush()
		for _, r := range l.Agents {
			if r.Background != "" {
				fmt.Fprintf(c.out, "%s still runs in the background: %s\n", plainText(r.Workspace+"/"+r.Name), clipLine(r.Background, 80))
			}
		}
		for _, r := range l.Agents {
			if r.LastText != "" {
				fmt.Fprintf(c.out, "\n%s: %s", plainText(r.Workspace+"/"+r.Name), clipLine(r.LastText, 200))
			}
		}
		fmt.Fprintln(c.out)
	}
	if l.Latest != nil {
		fmt.Fprintf(c.out, "\nA first wait starts after %d (termote agents wait <pane>@%d).\n", *l.Latest, *l.Latest)
	}
	fmt.Fprintln(c.out, "\nWorkspaces:")
	tw := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	for _, w := range l.Workspaces {
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", plainText(w.ID), plainText(w.Name), dash(plainText(w.Cwd)))
	}
	tw.Flush()
	return nil
}

// statusText is the status list prints: background for a turn that only
// waits on background work, its answer written.
func statusText(r agentRow) string {
	if r.Status == "working" && r.Background != "" {
		return "background"
	}
	return r.Status
}

// groupCwd is the directory every pane of g that reports one is in, or ""
// when they differ or none reports one.
func groupCwd(g Group) string {
	return oneFolder(g, func(dir string) string { return dir })
}

// oneFolder is the folder every pane of g is in, each as name gives it, ""
// when they are in different ones or none tells its own.
func oneFolder(g Group, name func(string) string) string {
	var dirs []string
	for _, t := range g.Tabs {
		for _, p := range t.Panes {
			if p.Process != nil {
				dirs = append(dirs, p.Process.Cwd)
			}
		}
		for _, p := range t.Processes {
			dirs = append(dirs, p.Cwd)
		}
	}
	slices.Sort(dirs)
	one := ""
	for _, d := range slices.Compact(dirs) {
		if d == "" {
			continue
		}
		if d = name(d); one != "" && one != d {
			return ""
		}
		one = d
	}
	return one
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// sinceText is how long ago an RFC 3339 time was, in a few characters.
func sinceText(ts string) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return ""
	}
	d := max(time.Since(t).Truncate(time.Second), 0)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// cleanOut is text from the server as the CLI prints it: without control
// characters other than newline and tab, nor hidden or bidi ones that
// would reorder what the terminal shows.
func cleanOut(s string) string {
	return strings.Map(func(r rune) rune {
		if hiddenRune(r) {
			return -1
		}
		return r
	}, cleanText(s))
}

// clipLine is s on one line, cut to max runes.
func clipLine(s string, max int) string {
	s = strings.Join(strings.Fields(cleanOut(s)), " ")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

func (c *cli) agentsRead(args []string) error {
	asJSON, all := false, false
	fs := c.newFlagSet("agents read")
	fs.BoolVar(&asJSON, "json", false, "")
	fs.BoolVar(&all, "all", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError(agentsUsage)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	p, err := c.agentsPane(port, pos[0])
	if err != nil {
		return err
	}
	// The job's mark is read first: what the transcript holds by then is
	// printed below, so the read covers it.
	jobs, jobsErr := c.jobsGet(port, false)
	var t transcriptResponse
	if err := c.agentsGet(port, panePath(p.pane.ID, "/agent/transcript"), &t); err != nil {
		return err
	}
	// The open questions of the pane's job, and those the user may have
	// answered in the pane since they were asked.
	var openAsks, wroteAfter []string
	if jobsErr != nil {
		c.jobWarn(jobsErr)
	} else if js := readJobs(jobs, p.pane.ID); len(js) > 0 {
		if t.Cursor != "" {
			for _, j := range js {
				if err := c.jobEvent(port, j.ID, jobEventInput{Kind: "read", LastTS: j.Live.LastTS, Cursor: t.Cursor}); err != nil {
					c.jobWarn(err)
				}
			}
		}
		openAsks, wroteAfter = c.askHints(port, js[0], t.Entries)
	}
	entries := t.Entries
	if !all {
		entries = lastTurn(entries)
	}
	question := endsWithQuestion(t.Entries)
	if asJSON {
		// cursor: the conversation read, which a stop names so it never
		// reaches another session.
		out := map[string]any{"pane": p.pane.ID, "agent": t.Agent, "status": p.status(), "cursor": t.Cursor,
			"endsWithQuestion": question, "entries": entries}
		if len(openAsks) > 0 {
			out["openAsks"], out["userWroteAfter"] = openAsks, append([]string{}, wroteAfter...)
		}
		return c.agentsJSON(out)
	}
	if len(entries) == 0 {
		fmt.Fprintf(c.out, "%s (%s) has no messages yet.\n", plainText(p.ref()), plainText(p.pane.ID))
		return nil
	}
	for i, e := range entries {
		if i > 0 {
			fmt.Fprintln(c.out)
		}
		fmt.Fprintf(c.out, "## %s", plainText(e.Role))
		if e.TS != "" {
			fmt.Fprintf(c.out, " (%s)", plainText(e.TS))
		}
		fmt.Fprintln(c.out)
		for _, part := range e.Parts {
			fmt.Fprintln(c.out, partText(part))
		}
	}
	if st := p.status(); st != "" {
		fmt.Fprintf(c.out, "\n[status: %s]\n", plainText(st))
	}
	if question {
		fmt.Fprintln(c.out, "[it ends with a question for the user: ask them, and send their answer]")
	}
	for _, id := range wroteAfter {
		fmt.Fprintf(c.out, "[the user wrote in this pane after %s was asked; if that answers it: termote agents ask close %s --answer '…']\n", id, shellArg(id))
	}
	return nil
}

// lastTurn is the entries from the last message of the user on: the request
// the agent works on and everything it has answered since.
func lastTurn(entries []TranscriptEntry) []TranscriptEntry {
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Role == "user" {
			return entries[i:]
		}
	}
	return entries
}

// partText is one part of an entry as read prints it: text whole, a tool
// call on a line of its own with its result cut short.
func partText(p TranscriptPart) string {
	switch p.Kind {
	case "text":
		return cleanOut(p.Text)
	case "thinking":
		return "(thinking) " + clipLine(p.Text, 300)
	case "tool":
		s := "[" + plainText(p.Tool) + "]"
		if p.Input != "" {
			s += " " + clipLine(p.Input, 200)
		}
		if p.Result != "" {
			mark := "→"
			if p.IsError {
				mark = "→ error:"
			} else if p.Declined {
				mark = "→ declined:"
			}
			s += "\n  " + mark + " " + clipLine(p.Result, 300)
		}
		return s
	case "image":
		return "[image]"
	}
	return "[" + plainText(p.Kind) + "]"
}

// readText is args' one text: the argument itself, or standard input for
// "-".
func (c *cli) readText(arg string) (string, error) {
	if arg != "-" {
		return arg, nil
	}
	b, err := io.ReadAll(io.LimitReader(c.in, agentMessageBody+1))
	if err != nil {
		return "", fmt.Errorf("reading the message: %v", err)
	}
	if len(b) > agentMessageBody {
		return "", fmt.Errorf("the message is longer than %d KB", agentMaxText/1024)
	}
	return strings.TrimRight(string(b), "\n"), nil
}

func (c *cli) agentsSend(args []string) error {
	if len(args) != 2 {
		return usageError(agentsUsage)
	}
	text, err := c.readText(args[1])
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return usageError("the message is empty")
	}
	if len(text) > agentMaxText {
		return fmt.Errorf("the message is longer than %d KB", agentMaxText/1024)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	p, err := c.agentsOtherPane(port, args[0], "pane %s is the pane this command runs in; send the message to the agent that does the work, nothing was sent")
	if err != nil {
		return err
	}
	// The mark is taken before the message goes, so the turn it starts is
	// after it however soon it ends.
	hint := c.afterHint(port, p.pane.ID)
	queued, err := c.sendToAgent(port, p.pane.ID, text)
	if err != nil {
		return err
	}
	if queued {
		c.infof("Queued for %s (%s): the agent is working and reads it when it is ready%s", plainText(p.ref()), plainText(p.pane.ID), hint)
	} else {
		c.infof("Sent to %s (%s)%s", plainText(p.ref()), plainText(p.pane.ID), hint)
	}
	c.jobNote(port, p.pane.ID, jobEventInput{Kind: "sent", Text: text})
	return nil
}

// sendToAgent sends text as the PWA does: with the cursor of the
// conversation it reads first, once more with a new one when the pane runs
// another session by then. An agent with no session yet (a Codex before its
// first message) gets it as a starting one, without a cursor: the server
// sends it only to a starting Codex whose composer shows empty.
func (c *cli) sendToAgent(port int, paneID, text string) (queued bool, err error) {
	for attempt := 0; ; attempt++ {
		body := map[string]any{"text": text}
		tr, err := c.agentsCall(port, http.MethodGet, panePath(paneID, "/agent/transcript"), nil, agentsReadTimeout)
		switch {
		case err != nil:
			return false, err
		case tr.status == http.StatusNotFound && tr.failure().Error == errNoAgentSession.Error():
			body["starting"] = true
		case tr.status != http.StatusOK:
			return false, agentsRefusal(tr)
		default:
			var t transcriptResponse
			if err := json.Unmarshal(tr.body, &t); err != nil {
				return false, fmt.Errorf("unexpected answer from the server: %v", err)
			}
			body["cursor"] = t.Cursor
		}
		r, err := c.agentsCall(port, http.MethodPost, panePath(paneID, "/agent/message"), body, agentsWriteTimeout)
		if err != nil {
			return false, err
		}
		switch {
		case r.status == http.StatusNoContent:
			return false, nil
		case r.status == http.StatusAccepted:
			return true, nil
		case attempt == 0 && r.failure().Code == "session_changed":
			continue
		}
		return false, agentsRefusal(r)
	}
}

// agentsWaitMost panes are waited on at once.
const agentsWaitMost = 32

// waitEnd is how a waited pane ended since the mark: its turn ended, a
// dialog waits, or its agent is gone.
type waitEnd string

const (
	waitDone   waitEnd = "done"
	waitDialog waitEnd = "dialog"
	waitGone   waitEnd = "gone"
	// waitBackground: its turn's answer is written and it only waits on
	// background work, still busy for its session file (Claude Code).
	waitBackground waitEnd = "background"
)

// waitExit is the exit status for an end: the gravest one wins (gone over
// a dialog over a turn that ended).
func (e waitEnd) exit() int {
	switch e {
	case waitGone:
		return agentsExitGone
	case waitDialog:
		return agentsExitDialog
	}
	return 0
}

// waitVerdict is how each of keys ended in events, the activity after its
// mark (marks, by key), with s the snapshot read just before them. A pane is
// followed by its activity key, not its id: a tmux pane whose id is its
// window's changes id when the tab moves, and keeps its key. A pane ends when
// its turn ends (working or blocked to idle or done), when it goes to a
// dialog that it still shows, or when its agent goes. A status it had before
// its mark (a dialog shown, a turn done) ends nothing: only a change after it
// does, so a pane that finished while the caller was busy elsewhere is still
// reported, and one already reported is not reported again. Each pane has
// its own mark: a turn of one pane that ended before the mark another pane's
// send printed is still after its own.
func waitVerdict(events []activityEvent, keys []string, marks map[string]uint64, s Snapshot) map[string]waitEnd {
	out := map[string]waitEnd{}
	for _, key := range keys {
		ended, blocked, gone := false, false, false
		for _, e := range events {
			if e.Key != key || e.Seq <= marks[key] {
				continue
			}
			gone = e.To == ""
			switch {
			case e.To == "blocked":
				blocked = true
			case (e.From == "working" || e.From == "blocked") && (e.To == "idle" || e.To == "done"):
				ended = true
			}
		}
		now, ok := findPaneByKey(s, key)
		switch {
		case gone || !ok || now.pane.Agent == nil:
			out[key] = waitGone
		case blocked && now.status() == "blocked":
			out[key] = waitDialog
		case ended:
			out[key] = waitDone
		}
	}
	return out
}

// activityLatest is the seq of the newest status change the server
// recorded, read after a snapshot so the changes it showed are counted.
func (c *cli) activityLatest(port int) (uint64, error) {
	var page activityPage
	if err := c.agentsGet(port, "/api/mux/activity", &page); err != nil {
		return 0, err
	}
	return page.Latest, nil
}

// afterHint is how a command that just gave an agent work says where a wait
// for it starts, so the turn is counted even when it ends before the wait.
// The mark is the pane's own (pane@seq): a wait on several panes takes one
// for each, so a turn another pane ended before this mark is still
// reported from that pane's mark.
func (c *cli) afterHint(port int, paneID string) string {
	latest, err := c.activityLatest(port)
	if err != nil {
		return ""
	}
	return "; wait for it: termote agents wait " + shellArg(fmt.Sprintf("%s@%d", paneID, latest))
}

// splitWaitMark reads a pane named with its own mark, pane@seq; a name
// without a number after its last "@" has none.
func splitWaitMark(arg string) (name string, mark uint64, ok bool) {
	i := strings.LastIndex(arg, "@")
	if i <= 0 || i == len(arg)-1 {
		return arg, 0, false
	}
	n, err := strconv.ParseUint(arg[i+1:], 10, 64)
	if err != nil {
		return arg, 0, false
	}
	return arg[:i], n, true
}

func (c *cli) agentsWait(args []string) error {
	timeout := 30 * time.Minute
	after, hasAfter := uint64(0), false
	fs := c.newFlagSet("agents wait")
	fs.DurationVar(&timeout, "timeout", timeout, "")
	fs.Func("after", "", func(v string) error {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return errors.New("--after is the number a previous command printed")
		}
		after, hasAfter = n, true
		return nil
	})
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) == 0 || timeout <= 0 {
		return usageError(agentsUsage)
	}
	if len(pos) > agentsWaitMost {
		return usageError("wait takes at most %d panes", agentsWaitMost)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	// Not while the agents go along with termote backend switch.
	if _, ok := c.waitSwitch(time.Now().Add(timeout)); !ok {
		return errWaitStopped
	}
	var s Snapshot
	if err := c.waitRead(func() (err error) { s, err = c.agentsSnapshot(port); return err }); err != nil {
		return err
	}
	// Every name is resolved before the wait starts, and a pane named twice
	// is waited on once, from the older of its marks. A pane is followed by
	// its key; seen keeps how it was named then, for a pane no longer in the
	// snapshot. own: the marks given as pane@seq, by key.
	var keys []string
	seen := map[string]snapPane{}
	own := map[string]uint64{}
	for _, arg := range pos {
		name, mark, hasMark := splitWaitMark(arg)
		p, err := resolvePane(s, name)
		if err != nil {
			return err
		}
		if p.pane.Agent == nil {
			return fmt.Errorf("pane %s (%s) runs no agent", plainText(p.pane.ID), plainText(p.ref()))
		}
		key := p.key()
		if _, dup := seen[key]; !dup {
			keys = append(keys, key)
			seen[key] = p
		}
		if m, had := own[key]; hasMark && (!had || mark < m) {
			own[key] = mark
		}
	}
	w := waitPanes{keys: keys, seen: seen}
	// A pane without a mark of its own waits from --after, else from now.
	if !hasAfter && len(own) < len(keys) {
		if err := c.waitRead(func() (err error) { after, err = c.activityLatest(port); return err }); err != nil {
			return err
		}
	}
	marks := map[string]uint64{}
	from := uint64(0)
	for i, key := range keys {
		m, ok := own[key]
		if !ok {
			m = after
		}
		marks[key] = m
		if i == 0 || m < from {
			from = m
		}
	}
	start := time.Now()
	deadline := start.Add(timeout)
	// busyAt: when a pane was last seen busy (from the start): the next turn
	// starts a moment after background work ends, so the grace runs again
	// from there.
	busyAt := start
	// marks: where this wait started for each pane, which a pane that did
	// not end keeps for the next wait; from moves on with each page read,
	// and events keeps the waited panes' changes since the oldest mark.
	var events []activityEvent
	waited := map[string]bool{}
	for _, key := range keys {
		waited[key] = true
	}
	// Failed reads in a row, of the activity and of the snapshot.
	actFailures, snapFailures := 0, 0
	// busy: the last poll past the grace saw a pane busy.
	var hold waitHold
	busy := false
	// unread: polls in a row that could not tell whether a dialog reported is
	// still there; menuRead: the panes were read once for a menu before the
	// wait says that nothing would end it.
	unread, menuRead := 0, false
	for {
		// Agents that go along with termote backend switch are not lost: the
		// wait goes on for them in their new panes, from there.
		if held, ok := c.waitSwitch(deadline); !ok {
			c.waitNext(s, w, keys, marks)
			return errWaitStopped
		} else if held {
			if err := c.waitRead(func() (err error) { s, err = c.agentsSnapshot(port); return err }); err != nil {
				return err
			}
			if err := c.waitRead(func() (err error) { from, err = c.activityLatest(port); return err }); err != nil {
				return err
			}
			keys = c.followSwitch(s, &w)
			waited, marks, events = map[string]bool{}, sameMarks(keys, from), nil
			for _, key := range keys {
				waited[key] = true
			}
			actFailures, snapFailures, unread, menuRead, busy, busyAt = 0, 0, 0, false, false, time.Now()
		}
		// again: the next poll is not to wait for a change
		again := false
		var page activityPage
		if err := c.agentsGet(port, "/api/mux/activity?after="+strconv.FormatUint(from, 10), &page); err != nil {
			if c.waitGivesUp(err, &actFailures) {
				return err
			}
		} else {
			actFailures = 0
			c.waitReadOK()
			// A mark past the newest change is from before the server
			// restarted (its seqs start again): reset, as for an old one,
			// rather than skip the pane's changes up to it.
			if page.Reset || marksPast(marks, page.Latest) {
				return c.waitReset(port, s, w, page.Latest)
			}
			for _, e := range page.Events {
				if waited[e.Key] {
					events = append(events, e)
				}
			}
			from = max(from, page.Latest)
			ends := waitVerdict(events, keys, marks, s)
			now, closed, err := c.dialogClosed(port, s, ends, deadline)
			if closed {
				s, unread = now, 0
				continue
			}
			// Read again at the next polls. After agentsWaitFailures of them
			// the snapshot is believed: a menu it still tells of was found
			// since (menuCheckKeep is shorter).
			if err == nil || unread+1 >= agentsWaitFailures || time.Now().After(deadline) {
				unread = 0
			} else {
				unread++
			}
			if len(ends) > 0 && unread == 0 {
				c.screenDialogEnds(port, s, ends)
				w.jobs = c.paneJobIDs(port)
				return c.waitEnded(port, s, w, ends, nil, marks, page.Latest)
			}
			if ends, what := c.waitBackgroundOnly(port, s, events, keys, marks); len(ends) > 0 && unread == 0 {
				w.jobs = c.paneJobIDs(port)
				return c.waitEnded(port, s, w, ends, what, marks, page.Latest)
			}
			// A pane whose turn ended while work it started runs in the
			// background (a shell, a background agent) is still waited on:
			// that work ending starts its next turn.
			if unread == 0 && time.Since(start) >= agentsWaitGrace {
				if busy = len(c.busyPanes(port, s, w, keys)) > 0; busy {
					busyAt = time.Now()
					c.waitIdle(false)
				} else if time.Since(busyAt) >= agentsWaitGrace {
					// A menu that just opened may not show in s yet: reading
					// the screen lets the next snapshot tell of it.
					if again = !menuRead && c.anyScreenDialog(port, s, keys, deadline); again {
						menuRead = true
					} else if snapFailures == 0 && !c.waitIdle(true) {
						return c.waitNothing(port, s, w, page.Latest)
					}
				}
			}
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(c.out, "still working after %s: %s\n", timeout, dash(strings.Join(c.busyPanes(port, s, w, keys), ", ")))
			c.waitNext(s, w, keys, marks)
			return &exitError{code: agentsExitTimeout}
		}
		// The next poll is no later than the end of the grace, which only a
		// poll can tell.
		until := deadline
		if idleAt := busyAt.Add(agentsWaitGrace); !busy && idleAt.After(time.Now()) && idleAt.Before(until) {
			until = idleAt
		}
		what := url.Values{}
		for _, key := range keys {
			if p, ok := findPaneByKey(s, key); ok {
				what.Add("pane", p.pane.ID)
			}
		}
		if !c.waitNextPoll(port, &hold, actFailures == 0 && snapFailures == 0 && unread == 0 && !again, until, what) {
			// Another part of a wait over several machines ended it.
			c.waitNext(s, w, keys, marks)
			return errWaitStopped
		}
		if busy {
			busyAt = busyUntil(busyAt)
		}
		// The snapshot first: reading it records the status changes the
		// activity read then returns, with no page open in a browser.
		// A server restarting (an update) or a backend slow for a moment
		// does not end a long wait; a few failed reads in a row do.
		if now, err := c.agentsSnapshot(port); err != nil {
			if c.waitGivesUp(err, &snapFailures) {
				return err
			}
		} else {
			s, snapFailures = now, 0
			c.waitReadOK()
		}
	}
}

// screenDialogEnds makes a turn that ended on a Claude Code pane whose screen
// then shows a dialog its status does not report (a menu over its input box,
// its status idle) a dialog to answer rather than a turn done.
func (c *cli) screenDialogEnds(port int, s Snapshot, ends map[string]waitEnd) {
	for key, end := range ends {
		if end != waitDone {
			continue
		}
		if p, ok := findPaneByKey(s, key); ok && c.screenDialog(port, p) {
			ends[key] = waitDialog
		}
	}
}

// dialogClosed: a pane s shows blocked, for which ends reports a dialog, has
// none any more; now is the snapshot that says so. The server keeps for a
// few seconds that a Claude Code shows a menu (menuCheckKeep), which the user
// may have closed in the terminal: reading its screen corrects that. A
// dialog the screen shows no card of stays blocked in now too. err: a read
// failed, and no pane is known to have closed its dialog.
func (c *cli) dialogClosed(port int, s Snapshot, ends map[string]waitEnd, deadline time.Time) (now Snapshot, closed bool, err error) {
	var none []string
	for key, end := range ends {
		p, ok := findPaneByKey(s, key)
		if end != waitDialog || !ok || p.pane.Agent.Name != "claude" {
			continue
		}
		var pr promptResponse
		if e := c.agentsGetWithin(port, panePath(p.pane.ID, "/agent/prompt"), &pr, waitReadTimeout(deadline)); e != nil {
			err = e
		} else if pr.Prompt == nil {
			none = append(none, key)
		}
	}
	if len(none) == 0 {
		return s, false, err
	}
	now, e := c.agentsSnapshot(port)
	return now, e == nil && slices.ContainsFunc(none, func(key string) bool {
		p, ok := findPaneByKey(now, key)
		return !ok || p.status() != "blocked"
	}), errors.Join(err, e)
}

// waitReadTimeout is the timeout of one read of a wait that ends at deadline:
// a screen that does not answer keeps the wait little longer than that.
func waitReadTimeout(deadline time.Time) time.Duration {
	return min(agentsReadTimeout, max(time.Until(deadline), agentsWaitEvery))
}

// anyScreenDialog: screenDialog for one of the panes of keys in s; it looks
// at no further pane once the wait's deadline has passed.
func (c *cli) anyScreenDialog(port int, s Snapshot, keys []string, deadline time.Time) bool {
	return slices.ContainsFunc(keys, func(key string) bool {
		p, ok := findPaneByKey(s, key)
		return ok && time.Now().Before(deadline) && c.screenDialogWithin(port, p, waitReadTimeout(deadline))
	})
}

// waitBackgroundOnly finds the panes among keys whose Claude Code started
// working after its mark and is still busy in s, but whose screen shows its
// turn's answer written and only background work left ("Waiting for 1
// background agent to finish"): a wait would otherwise last until that work
// ends. Once reported, the next wait's mark is past the start, so the same
// wait on background work is not reported again; the turn's end is.
func (c *cli) waitBackgroundOnly(port int, s Snapshot, events []activityEvent, keys []string, marks map[string]uint64) (map[string]waitEnd, map[string]string) {
	ends, what := map[string]waitEnd{}, map[string]string{}
	for _, key := range keys {
		p, ok := findPaneByKey(s, key)
		if !ok || p.status() != "working" || p.pane.Agent.Name != "claude" || !startedAfter(events, key, marks[key]) {
			continue
		}
		if bg := c.paneBackground(port, p.pane.ID); bg != "" {
			ends[key], what[key] = waitBackground, bg
		}
	}
	return ends, what
}

// startedAfter: key went to working after mark in events.
func startedAfter(events []activityEvent, key string, mark uint64) bool {
	for _, e := range events {
		if e.Key == key && e.Seq > mark && e.To == "working" {
			return true
		}
	}
	return false
}

// paneBackground is the background work the agent's screen says it still
// runs once its turn's answer is written ("1 background agent", "2
// shells"), or "" when it shows none or cannot be read.
func (c *cli) paneBackground(port int, paneID string) string {
	_, bg := c.paneScreen(port, paneID)
	return bg
}

// paneScreen reads the pane's agent/prompt once: whether its screen shows a
// dialog, and else the background work it says it still runs. A read that
// fails shows neither.
func (c *cli) paneScreen(port int, paneID string) (dialog bool, background string) {
	return c.paneScreenWithin(port, paneID, agentsReadTimeout)
}

// paneScreenWithin is paneScreen with a timeout of its own.
func (c *cli) paneScreenWithin(port int, paneID string, timeout time.Duration) (dialog bool, background string) {
	var pr promptResponse
	if err := c.agentsGetWithin(port, panePath(paneID, "/agent/prompt"), &pr, timeout); err != nil {
		return false, ""
	}
	if pr.Prompt != nil {
		return true, ""
	}
	if pr.Activity == nil {
		return false, ""
	}
	return false, pr.Activity.Background
}

// screenDialog: the Claude Code pane p shows a dialog its status does not
// report (a menu over its input box), read off its screen.
func (c *cli) screenDialog(port int, p snapPane) bool {
	return c.screenDialogWithin(port, p, agentsReadTimeout)
}

// screenDialogWithin is screenDialog with a timeout of its own.
func (c *cli) screenDialogWithin(port int, p snapPane, timeout time.Duration) bool {
	if p.pane.Agent == nil || p.pane.Agent.Name != "claude" || p.status() == "blocked" {
		return false
	}
	dialog, _ := c.paneScreenWithin(port, p.pane.ID, timeout)
	return dialog
}

// busyPanes names the panes of keys whose agent works in s, or whose
// Claude Code ended its turn but still runs work it started in the
// background ("1 shell"), which starts its next turn when it ends; the
// background work is named.
func (c *cli) busyPanes(port int, s Snapshot, w waitPanes, keys []string) []string {
	var busy []string
	for _, key := range keys {
		p, ok := findPaneByKey(s, key)
		if !ok || p.pane.Agent == nil {
			continue
		}
		ref, pid := w.name(s, key)
		switch {
		case p.status() == "working":
			busy = append(busy, fmt.Sprintf("%s (%s)", ref, pid))
		case p.pane.Agent.Name == "claude" && p.status() != "blocked":
			if bg := c.paneBackground(port, p.pane.ID); bg != "" {
				busy = append(busy, fmt.Sprintf("%s (%s, in the background: %s)", ref, pid, plainText(clipLine(bg, 80))))
			}
		}
	}
	return busy
}

// waitPanes are the panes a wait follows, by key in the order named, and
// each as it was named when the wait started.
type waitPanes struct {
	keys []string
	seen map[string]snapPane
	// jobs: the active job of each pane id, read once the wait ends
	jobs map[string]string
}

// name is how the pane of key is printed: its ref and id in s, the ones
// they have now (a tmux tab that moved has another id), else the ones it
// had when the wait started.
func (w waitPanes) name(s Snapshot, key string) (ref, id string) {
	p, ok := findPaneByKey(s, key)
	if !ok {
		p = w.seen[key]
	}
	ref = plainText(p.ref())
	if j := w.jobs[p.pane.ID]; j != "" {
		ref += " [job " + plainText(j) + "]"
	}
	return ref, plainText(p.pane.ID)
}

// paneJobIDs maps each pane id to its active job's id; none when the
// ledger cannot be read.
func (c *cli) paneJobIDs(port int) map[string]string {
	list, err := c.jobsGet(port, false)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for i := len(list) - 1; i >= 0; i-- { // newest last, so it wins
		j := list[i]
		if j.State == "active" && j.Live.PaneID != "" && j.Live.Status != "gone" {
			out[j.Live.PaneID] = j.ID
		}
	}
	return out
}

// waitNext prints the wait that follows, always in one form: each of keys
// by its current id with its own mark (pane@seq), or that none is left.
func (c *cli) waitNext(s Snapshot, w waitPanes, keys []string, marks map[string]uint64) {
	out := make([]string, len(keys))
	for i, key := range keys {
		_, id := w.name(s, key)
		out[i] = fmt.Sprintf("%s@%d", id, marks[key])
	}
	if c.waitCtl != nil {
		// A wait over several machines prints one next: line for all.
		c.waitCtl.nextPanes(out)
		return
	}
	if len(keys) == 0 {
		fmt.Fprintln(c.out, "next: no pane left to wait on (send and start print the pane@seq to wait on for the pane they give work to)")
		return
	}
	fmt.Fprintf(c.out, "next: termote agents wait %s\n", shellArgs(out))
}

// marksPast: a mark is after latest, the newest change the server has.
func marksPast(marks map[string]uint64, latest uint64) bool {
	for _, m := range marks {
		if m > latest {
			return true
		}
	}
	return false
}

// sameMarks is every key with mark m.
func sameMarks(keys []string, m uint64) map[string]uint64 {
	out := make(map[string]uint64, len(keys))
	for _, key := range keys {
		out[key] = m
	}
	return out
}

// waitEnded prints every pane that ended, in the order named, and the wait
// that follows the others: each from its own mark still, so a change of
// theirs recorded after the snapshot this verdict read is not skipped.
// what: the background work of each pane that ended with it, which a later
// wait from latest follows to its turn's end.
func (c *cli) waitEnded(port int, s Snapshot, w waitPanes, ends map[string]waitEnd, what map[string]string, marks map[string]uint64, latest uint64) error {
	code := 0
	var rest []string
	next := maps.Clone(marks)
	for _, key := range w.keys {
		end, ok := ends[key]
		if !ok {
			rest = append(rest, key)
			continue
		}
		// A pane on a dialog or only waiting on background work is still
		// in its turn: the next wait follows it from latest, past what was
		// reported (after an answer: the dialog's next question, or the
		// turn's end).
		if end == waitBackground || end == waitDialog {
			rest = append(rest, key)
			next[key] = latest
		}
		ref, pid := w.name(s, key)
		switch end {
		case waitDone:
			if p, ok := findPaneByKey(s, key); ok && c.paneEndsWithQuestion(port, p.pane.ID) {
				fmt.Fprintf(c.out, "%s (%s) is done and ends with a question for the user; read it: termote agents read %s\n", ref, pid, shellArg(pid))
			} else {
				fmt.Fprintf(c.out, "%s (%s) is done; read it: termote agents read %s\n", ref, pid, shellArg(pid))
			}
		case waitBackground:
			fmt.Fprintf(c.out, "%s (%s) wrote its answer and only waits on background work (%s); read it: termote agents read %s; its turn ends when that work does (next: waits on it)\n",
				ref, pid, clipLine(what[key], 80), shellArg(pid))
		case waitDialog:
			fmt.Fprintf(c.out, "%s (%s) waits on a dialog; see it: termote agents answer %s\n", ref, pid, shellArg(pid))
		case waitGone:
			fmt.Fprintf(c.out, "%s (%s) no longer runs an agent\n", ref, pid)
		}
		code = max(code, end.exit())
	}
	c.waitNext(s, w, rest, next)
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// waitStatus prints what each pane shows now, for a wait that cannot tell
// what ended.
func (c *cli) waitStatus(port int, s Snapshot, w waitPanes) {
	for _, key := range w.keys {
		ref, pid := w.name(s, key)
		p, ok := findPaneByKey(s, key)
		switch {
		case !ok && keyBackend(key) != "" && keyBackend(key) != s.Backend && backendCommand(s.Backend) != "":
			fmt.Fprintf(c.out, "%s (%s) stayed in %s, which Termote does not use now\n", ref, pid, c.backendName(keyBackend(key)))
		case !ok || p.pane.Agent == nil:
			fmt.Fprintf(c.out, "%s (%s) no longer runs an agent\n", ref, pid)
		case p.status() == "blocked" || c.screenDialog(port, p):
			fmt.Fprintf(c.out, "%s (%s) waits on a dialog; see it: termote agents answer %s\n", ref, pid, shellArg(pid))
		default:
			fmt.Fprintf(c.out, "%s (%s) is %s; read it: termote agents read %s\n", ref, pid, dash(plainText(p.status())), shellArg(pid))
		}
	}
}

// waitNothing: no pane works and none ended since its mark, so nothing
// would ever end the wait.
func (c *cli) waitNothing(port int, s Snapshot, w waitPanes, latest uint64) error {
	fmt.Fprintln(c.out, "Nothing to wait for: no pane is working and none ended a turn since its mark.")
	c.waitStatus(port, s, w)
	c.waitNext(s, w, w.keys, sameMarks(w.keys, latest))
	return &exitError{code: agentsExitIdle}
}

// waitReset: the server dropped the changes after a mark (too many, or it
// restarted), so each pane is read again rather than guessed.
func (c *cli) waitReset(port int, s Snapshot, w waitPanes, latest uint64) error {
	fmt.Fprintln(c.out, "history was reset; check each pane with read")
	c.waitStatus(port, s, w)
	c.waitNext(s, w, w.keys, sameMarks(w.keys, latest))
	return &exitError{code: agentsExitReset}
}

// findPaneByKey finds the pane whose activity key is key in s.
func findPaneByKey(s Snapshot, key string) (snapPane, bool) {
	for _, p := range snapshotPanes(s) {
		if p.key() == key {
			return p, true
		}
	}
	return snapPane{}, false
}

// findAgentPane finds pane id in s.
func findAgentPane(s Snapshot, id string) (snapPane, bool) {
	for _, p := range snapshotPanes(s) {
		if p.pane.ID == id {
			return p, true
		}
	}
	return snapPane{}, false
}

func (c *cli) agentsAnswer(args []string) error {
	text := ""
	hasText, delegated := false, false
	var fields []formFieldArg
	fs := c.newFlagSet("agents answer")
	fs.Func("text", "", func(s string) error { text, hasText = s, true; return nil })
	fs.Func("field", "", func(s string) error {
		f, err := parseFormField(s)
		fields = append(fields, f)
		return err
	})
	fs.BoolVar(&delegated, "delegated", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	// Several answers, or --field: a form's, one per question in order.
	form := len(pos) > 2 || len(fields) > 0
	if len(pos) < 1 || (hasText && (len(pos) > 1 || form)) || (delegated && (hasText || form || len(pos) != 1)) {
		return usageError(agentsUsage)
	}
	var choice any
	switch {
	case hasText:
		choice = map[string]string{"text": text}
	case len(pos) == 2 && !form && (pos[1] == "cancel" || pos[1] == "next"):
		choice = pos[1]
	case len(pos) == 2 && !form:
		if n, err := strconv.Atoi(pos[1]); err == nil {
			choice = n
		} else if formAnswerRe.MatchString(pos[1]) {
			form = true
		} else {
			return usageError("the answer is an option's number, cancel, next or --text <answer>; a form's, one per question\n%s", agentsUsage)
		}
	}
	if form {
		for _, a := range pos[1:] {
			if !formAnswerRe.MatchString(a) {
				return usageError("a form's answers are option numbers (1,3 for several), - to leave one out, or --field <n>=<answer>\n%s", agentsUsage)
			}
		}
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	p, err := c.agentsPane(port, pos[0])
	if err != nil {
		return err
	}
	var pr promptResponse
	if err := c.agentsGet(port, panePath(p.pane.ID, "/agent/prompt"), &pr); err != nil {
		return err
	}
	if pr.Prompt == nil {
		fmt.Fprintf(c.out, "%s (%s) shows no dialog.\n", plainText(p.ref()), plainText(p.pane.ID))
		if choice != nil {
			return &exitError{code: 1}
		}
		return nil
	}
	if choice == nil && !form && !delegated {
		c.printPrompt(*pr.Prompt, p.pane.ID)
		return nil
	}
	if pr.Prompt.PromptID == "" {
		c.printPrompt(*pr.Prompt, p.pane.ID)
		if pr.Prompt.Kind == "unsupported" {
			return errors.New("this dialog cannot be answered from Termote; ask the user to answer it in the terminal")
		}
		return errors.New("the dialog cannot be answered right now (it was just answered, or the agent does not show it waiting yet); check again in a moment")
	}
	switch {
	case pr.Prompt.Kind == "form" && !delegated && choice != "cancel":
		if hasText {
			c.printPrompt(*pr.Prompt, p.pane.ID)
			return usageError("a form takes one answer per question; a typed one with --field <n>=<answer>")
		}
		// One number answers a form's first question.
		if choice, err = formChoice(*pr.Prompt, pos[1:], fields); err != nil {
			c.printPrompt(*pr.Prompt, p.pane.ID)
			return err
		}
	case form:
		c.printPrompt(*pr.Prompt, p.pane.ID)
		return usageError("this dialog is not a form: answer it with one option's number, cancel, next or --text <answer>")
	}
	req := map[string]any{"promptId": pr.Prompt.PromptID, "choice": choice}
	if delegated {
		req = map[string]any{"promptId": pr.Prompt.PromptID, "delegated": true}
	}
	r, err := c.agentsCall(port, http.MethodPost, panePath(p.pane.ID, "/agent/answer"), req, agentsWriteTimeout)
	if err != nil {
		return err
	}
	if r.status == http.StatusNoContent && delegated {
		// The server noted it on the job, with the grant used.
		c.infof("Answered the dialog of %s (%s) under the user's grant: Yes, this once", plainText(p.ref()), plainText(p.pane.ID))
		return nil
	}
	if r.status == http.StatusNoContent {
		c.infof("Answered the dialog of %s (%s)", plainText(p.ref()), plainText(p.pane.ID))
		c.jobNote(port, p.pane.ID, jobEventInput{Kind: "answered", Text: answerText(*pr.Prompt, choice)})
		return nil
	}
	e := r.failure()
	if delegated && e.Code == "delegation_out_of_scope" {
		var why struct {
			Reason string `json:"reason"`
		}
		json.Unmarshal(r.body, &why)
		c.printPrompt(*pr.Prompt, p.pane.ID)
		fmt.Fprintf(c.out, "No grant of the user covers this dialog (%s); nothing was answered: ask the user\n", plainText(why.Reason))
		return &exitError{code: agentsExitNotDelegated}
	}
	var now AgentPrompt
	if e.Code == "prompt_changed" && json.Unmarshal(e.Prompt, &now) == nil && now.Kind != "" {
		fmt.Fprintln(c.out, "The dialog changed; it now reads:")
		c.printPrompt(now, p.pane.ID)
	}
	return agentsRefusal(r)
}

// answerText is an answer as a job's history keeps it: the option's number
// and label, cancel, next, or that a text was typed (never the text).
func answerText(p AgentPrompt, choice any) string {
	if p.Kind == "form" && choice != "cancel" {
		return formAnswerText(p, choice)
	}
	switch v := choice.(type) {
	case int:
		for i, o := range p.Options {
			if i+1 == v {
				return fmt.Sprintf("%d. %s (%s)", v, o.Label, p.Title)
			}
		}
		return fmt.Sprintf("%d (%s)", v, p.Title)
	case string:
		return v + " (" + p.Title + ")"
	}
	return "a typed answer (" + p.Title + ")"
}

// agentsStop ends the turn the agent in a pane is running, as Esc in its
// terminal, only in the session cursor (from read --json) names. A session
// changed since is refused and never tried again: the caller looks again.
func (c *cli) agentsStop(args []string) error {
	cursor := ""
	fs := c.newFlagSet("agents stop")
	fs.StringVar(&cursor, "cursor", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 || cursor == "" {
		return usageError(agentsUsage)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	p, err := c.agentsPane(port, pos[0])
	if err != nil {
		return err
	}
	r, err := c.agentsCall(port, http.MethodPost, panePath(p.pane.ID, "/agent/interrupt"), map[string]string{"cursor": cursor}, agentsWriteTimeout)
	if err != nil {
		return err
	}
	if r.status != http.StatusNoContent {
		return agentsRefusal(r)
	}
	id := plainText(p.pane.ID)
	stopped, background := c.followStop(port, p)
	result := "stopped"
	switch {
	case !stopped:
		result = "still working after Esc"
	case background != "":
		result = "stopped; still waits for background work"
	}
	c.jobNote(port, p.pane.ID, jobEventInput{Kind: "stopped", Text: result})
	switch {
	case !stopped:
		c.infof("Esc was sent, but %s (%s) still works; look at it: termote agents read %s", plainText(p.ref()), id, shellArg(id))
		return &exitError{code: agentsExitStillWorking}
	case background != "":
		c.infof("Stopped the turn of %s (%s); it still waits for background work (%s)", plainText(p.ref()), id, plainText(background))
	default:
		c.infof("Stopped the turn of %s (%s)", plainText(p.ref()), id)
	}
	if p.pane.Agent.Name == "claude" {
		// Claude Code puts the messages it had queued back into its input
		// box when its turn is interrupted.
		c.warnf("a message queued for it may be back in its input box; a send is then refused (input_has_draft) until the user sends or clears it")
	}
	return nil
}

// followStop reads the pane until its agent stops working, or only waits for
// background work (what it names), for at most agentsStopWait. A pane gone
// or no longer running an agent counts as stopped; reads that fail are
// tried again.
func (c *cli) followStop(port int, p snapPane) (stopped bool, background string) {
	deadline := time.Now().Add(agentsStopWait)
	for {
		if s, err := c.agentsSnapshot(port); err == nil {
			now, ok := findPaneByKey(s, p.key())
			if !ok || now.status() != "working" {
				return true, ""
			}
			if bg := c.paneBackground(port, now.pane.ID); bg != "" {
				return true, bg
			}
		}
		if !time.Now().Before(deadline) {
			return false, ""
		}
		time.Sleep(agentsStopEvery)
	}
}

// printPrompt prints a dialog and how to answer it.
func (c *cli) printPrompt(p AgentPrompt, paneID string) {
	fmt.Fprintf(c.out, "Dialog (%s): %s\n", plainText(p.Kind), plainText(p.Title))
	if p.Body != "" {
		fmt.Fprintf(c.out, "%s\n", cleanOut(p.Body))
	}
	if p.Kind == "held" {
		fmt.Fprintln(c.out, "The message and its sender are shown only to the user, in the PWA or the terminal.")
	}
	for _, o := range p.Options {
		mark := ""
		if o.Checked {
			mark = " [x]"
		}
		if o.Grants {
			mark = " (only the user chooses this, in the PWA or the terminal)"
		}
		fmt.Fprintf(c.out, "  %d. %s%s", o.Index, plainText(o.Label), mark)
		if o.Detail != "" {
			fmt.Fprintf(c.out, " - %s", clipLine(o.Detail, 200))
		}
		fmt.Fprintln(c.out)
	}
	if p.FreeText != nil {
		fmt.Fprintf(c.out, "  %d. %s (answer with --text)\n", p.FreeText.Index, plainText(p.FreeText.Label))
	}
	if p.Kind == "form" {
		c.printForm(p)
	}
	if p.Kind == "unsupported" {
		fmt.Fprintln(c.out, "This dialog cannot be answered from Termote: the user answers it in the terminal.")
		return
	}
	if p.PromptID == "" {
		fmt.Fprintln(c.out, "It cannot be answered right now (just answered, or not shown as waiting yet); check again in a moment.")
		return
	}
	id := plainText(paneID)
	if p.Kind == "form" {
		fmt.Fprintf(c.out, "Answer: termote agents answer %s <number per question, in order; 1,3 for several; - leaves an optional one out> [--field <n>=<answer>] | cancel\n", shellArg(id))
		return
	}
	fmt.Fprintf(c.out, "Answer: termote agents answer %s <number> | cancel", shellArg(id))
	if p.Kind == "multiselect" {
		fmt.Fprint(c.out, " | next")
	}
	if p.FreeText != nil {
		fmt.Fprintf(c.out, " | --text <answer>")
	}
	fmt.Fprintln(c.out)
}

func (c *cli) agentsStart(args []string) error {
	var workspace, kind, name, branch, base, title, jobID, mode string
	fs := c.newFlagSet("agents start")
	fs.StringVar(&mode, "mode", "", "")
	fs.StringVar(&workspace, "workspace", "", "")
	fs.StringVar(&kind, "kind", "", "")
	fs.StringVar(&name, "name", "", "")
	fs.StringVar(&branch, "worktree", "", "")
	fs.StringVar(&base, "base", "", "")
	fs.StringVar(&title, "title", "", "")
	fs.StringVar(&jobID, "job", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	// A job started as approved names its own workspace and agent.
	if jobID == "" && (workspace == "" || kind == "") || mode != "" && kind == "" || len(pos) > 1 || base != "" && branch == "" || title != "" && jobID != "" {
		return usageError(agentsUsage)
	}
	if title != "" {
		if _, err := validJobTitle(title); err != nil {
			return usageError("--title: %v", err)
		}
	}
	if _, ok := agentStartArgs[kind]; !ok && kind != "" {
		return usageError("--kind is claude, codex or opencode")
	}
	// The mode is checked before a tab or a worktree is made: one the
	// kind lacks, or one that loosens the agent's permissions, which only
	// the user picks (the server refuses it to the CLI too).
	mode, err = cliStartMode(kind, mode)
	if err != nil {
		return err
	}
	// The prompt is the agent's first message, handed to it at its start
	// (the server reads it from a file, never typing it): Codex has no
	// session to send one to before that, and an OpenCode session named at
	// its start is made by it.
	prompt := ""
	if len(pos) == 1 {
		if prompt, err = c.readText(pos[0]); err != nil {
			return err
		}
		if strings.TrimSpace(prompt) == "" {
			return usageError("the prompt is empty")
		}
		if len(prompt) > agentMaxText {
			return fmt.Errorf("the prompt is longer than %d KB", agentMaxText/1024)
		}
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	s, err := c.agentsSnapshot(port)
	if err != nil {
		return err
	}
	if !s.Caps.AgentStart {
		return fmt.Errorf("the %s backend of this server cannot start agents", plainText(s.Backend))
	}
	// A job the user made in the PWA: started as its approved run says, or
	// with its prompt, when none is given.
	var todo *jobView
	if jobID != "" {
		if todo, err = c.startJob(port, jobID); err != nil {
			return err
		}
		approved, err := c.approvedStart(*todo)
		if err != nil {
			return err
		}
		if approved {
			given := map[string]any{}
			if workspace != "" {
				g, err := resolveGroup(s, workspace)
				if err != nil {
					return err
				}
				given["workspace"] = g.ID
			}
			for k, v := range map[string]string{"kind": kind, "mode": mode, "branch": branch, "base": base, "prompt": prompt} {
				if v != "" {
					given[k] = v
				}
			}
			return c.startAsApproved(port, s, *todo, given, name)
		}
		if workspace == "" || kind == "" {
			return usageError("--workspace and --kind are needed: job %s has no run the user approved", plainText(jobID))
		}
	}
	// An older server, or machine, would start the agent in its default
	// mode without a word.
	if mode != "" && !s.Caps.AgentStartModes {
		return fmt.Errorf("this server cannot start an agent in a mode (it is older, or its backend cannot): run termote update there, or start without --mode")
	}
	g, err := resolveGroup(s, workspace)
	if err != nil {
		return err
	}
	if todo != nil {
		j := *todo
		if prompt == "" {
			prompt = j.Prompt
		}
		// A job made from an issue starts in the workspace whose repository
		// the issue is of: given an agent elsewhere, it would keep its
		// workspace and its agent would work in another repository.
		if j.Issue != nil && j.Workspace != g.ID {
			return fmt.Errorf("job %s is issue %s of workspace %s; start it there: --workspace %s",
				plainText(jobID), plainText(j.Issue.short()), plainText(j.Workspace), shellArg(j.Workspace))
		}
		// The server puts the sentence about the issue first.
		if most := agentMaxText - len(j.IssueLine) - 2; j.IssueLine != "" && len(prompt) > most {
			return fmt.Errorf("the prompt is longer than %d bytes, the room left by the sentence about the job's issue", most)
		}
	}
	// A prompt the server refuses for sure is refused before a worktree or
	// a tab is made for it: one the agent would run as a shell command
	// (shellEscape), and on Windows every shell is refused one
	// (startShellOK). This command reaches the server over the local socket
	// only, so the server runs on this OS. A pane's shell (pwsh) is known
	// only once its pane is open, and that refusal names what stays.
	if shellEscape([]string{prompt}) {
		return errors.New("a prompt sent from the CLI never starts with \"!\": the agent would run it as a shell command; nothing was started")
	}
	if prompt != "" && startPromptGOOS == "windows" {
		return fmt.Errorf("a prompt cannot be handed to an agent at its start on Windows; start it without one, " +
			"then give it the task (Claude Code: termote agents send <pane> -)")
	}
	var t startTarget
	if branch != "" {
		t, err = c.worktreeTarget(port, s, g, kind, branch, base, name)
	} else {
		t, err = c.tabTarget(port, g, name)
	}
	if err != nil {
		return err
	}
	rec := startRecord{snap: s, group: g, kind: kind, title: title, prompt: prompt, todo: todo, branch: branch, base: base, made: t.made}
	if t.running != nil {
		if mode != "" {
			return t.note(fmt.Errorf("an agent runs in the worktree already, in its own mode: --mode applies to a new start only; nothing was sent"))
		}
		return c.continueInWorktree(port, t, rec)
	}
	err = c.startInPane(port, t, kind, prompt, mode, todo)
	var ee *exitError
	if err == nil || errors.As(err, &ee) && ee.code == agentsExitDialog {
		c.recordStart(port, t, rec)
	}
	return err
}

// startTarget is the fresh shell an agent starts in, and how to name it.
type startTarget struct {
	paneID string
	dir    string
	where  string // workspace, and branch for a worktree, as printed
	// undo removes what the start made when it was refused for sure; nil
	// keeps it (a worktree is never removed).
	undo func()
	// keep is said of what stays after a failure, nil when nothing does.
	keep string
	// used: the pane was not opened by this command (a worktree workspace
	// a run before opened), so its shell may hold the user's typing.
	used bool
	// worktree: dir is a git worktree the start made or went on in; made:
	// this start made it.
	worktree, made bool
	// setupCommands: the worktree's repository has setup commands, which
	// install what the dependencies hint would remind of.
	setupCommands bool
	// running: the worktree's first pane, which runs an agent already (a
	// start run again): the task goes to it, if it can take it.
	running *snapPane
}

// fail is err of a start refused for sure, with what it made undone, or
// named when it stays.
func (t startTarget) fail(err error) error {
	if t.undo != nil {
		t.undo()
		return err
	}
	return t.note(err)
}

// note is err with what the start made and keeps named.
func (t startTarget) note(err error) error {
	if t.keep != "" {
		return fmt.Errorf("%w (%s)", err, t.keep)
	}
	return err
}

// tabTarget opens a new tab of g, which opens where the backend opens a tab
// of it (tmux: the session's own directory; Zellij: where its first pane
// works), not necessarily where its panes are now, and waits for its pane to
// show that folder (awaitNewTab).
func (c *cli) tabTarget(port int, g Group, name string) (startTarget, error) {
	r, err := c.agentsCall(port, http.MethodPost, "/api/mux/tabs", map[string]string{"groupId": g.ID, "name": name}, agentsReadTimeout)
	if err != nil {
		return startTarget{}, err
	}
	if r.status != http.StatusOK {
		return startTarget{}, agentsRefusal(r)
	}
	var tab struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(r.body, &tab) != nil || tab.ID == "" {
		return startTarget{}, errors.New("unexpected answer from the server to the new tab")
	}
	// The folder list showed, and the user agreed to, is where the agent
	// starts, or nothing starts.
	want := groupCwd(g)
	p, err := c.awaitNewTab(port, g.ID, tab.ID, want)
	if err != nil && !errors.Is(err, errTabElsewhere) {
		return startTarget{}, err
	}
	// undo removes the new tab when the start was refused for sure, so a
	// refused start leaves no shell tab behind.
	t := startTarget{paneID: p.pane.ID, dir: p.cwd(), where: plainText(g.Name), undo: func() {
		c.agentsCall(port, http.MethodDelete, "/api/mux/tabs/"+url.PathEscape(tab.ID)+"?key="+url.QueryEscape(p.tab.Key), nil, agentsReadTimeout)
	}}
	if errors.Is(err, errTabElsewhere) {
		return startTarget{}, t.fail(fmt.Errorf("a new tab of %s opens in %s, not in %s where its panes are; nothing was started (ask the user which workspace to use)",
			plainText(g.Name), plainText(p.cwd()), plainText(want)))
	}
	return t, nil
}

// errTabElsewhere: the new tab's pane still showed another folder than its
// workspace's when the wait ran out.
var errTabElsewhere = errors.New("the new tab opened in another folder")

// awaitNewTab waits for tab tabID of group groupID to show its first pane,
// in want when want is set. tmux shows a new window's pane in the tmux
// server's own folder for a moment before its shell's shows, so a pane in
// another folder is waited for too, up to agentsTabPaneWait: only one still
// elsewhere then opened elsewhere (the pane, with errTabElsewhere). A pane
// that reports no folder is taken as it is.
func (c *cli) awaitNewTab(port int, groupID, tabID, want string) (snapPane, error) {
	until := time.Now().Add(agentsTabPaneWait)
	for {
		s, err := c.agentsSnapshot(port)
		if err != nil {
			return snapPane{}, err
		}
		var p snapPane
		found := false
		for _, sp := range snapshotPanes(s) {
			if sp.group.ID == groupID && sp.tab.ID == tabID {
				p, found = sp, true
				break
			}
		}
		cwd := p.cwd()
		if found && (want == "" || cwd == "" || sameDirPath(cwd, want)) {
			return p, nil
		}
		if time.Now().After(until) {
			if !found {
				return snapPane{}, fmt.Errorf("the new tab %s is not in the snapshot", plainText(tabID))
			}
			return p, errTabElsewhere
		}
		time.Sleep(agentsTabPaneEvery)
	}
}

// startInPane starts kind in t's pane, a shell opened just now, and follows
// the start until it is final. todo is the job it starts for, nil for none.
func (c *cli) startInPane(port int, t startTarget, kind, prompt, mode string, todo *jobView) error {
	paneID := t.paneID
	// newTab: the shell was opened just now (a new tab, or a new worktree's
	// workspace), so it gets no C-c: its rc files may still run, and the
	// C-c would cut them short. A pane opened before gets the C-c and the
	// idle checks, which clear what the user may have half typed.
	start := map[string]any{"kind": kind, "newTab": !t.used}
	if prompt != "" {
		start["prompt"] = prompt
	}
	// None named: the server takes the user's setting.
	if mode != "" {
		start["mode"] = mode
	}
	issue := ""
	if todo != nil {
		start["job"] = todo.ID
		issue = todo.IssueLine
	}
	hint := c.afterHint(port, paneID)
	r, err := c.agentsCall(port, http.MethodPost, panePath(paneID, "/agent/start"), start, agentsStartTimeout)
	if err != nil {
		return t.note(err)
	}
	// start_unknown: the server could not tell whether the command was
	// typed and follows the start as if it was; starting: one is already
	// under way there. Both are followed, as the PWA does.
	if code := r.failure().Code; r.status != http.StatusOK && code != "start_unknown" && code != "starting" {
		// A pane a run before opened may run this task's agent by now.
		if code == "pane_busy" && t.used {
			if s, err := c.agentsSnapshot(port); err == nil {
				if p, ok := findAgentPane(s, paneID); ok && p.pane.Agent != nil {
					return t.fail(agentStillRuns(p))
				}
			}
		}
		return t.fail(agentsRefusal(r))
	}
	// Another start under way there was not asked for this mode: followed,
	// it could report an agent in another mode as this one.
	if code := r.failure().Code; code == "starting" && mode != "" {
		return t.note(fmt.Errorf("another start of an agent is under way in pane %s, not in %s mode as asked; nothing was started by this command: wait for it, then check its mode",
			plainText(paneID), mode))
	}
	// Only a 200 says whether the prompt was taken; start_unknown and
	// starting are followed without claiming it.
	took := r.status == http.StatusOK && startTookPrompt(r)
	if r.status == http.StatusOK && prompt != "" && !took {
		return t.note(fmt.Errorf("the running server is older than this command: %s runs in pane %s without the prompt; restart the server (termote restart), then give it the task there (Claude Code: termote agents send %s -)",
			kind, plainText(paneID), shellArg(paneID)))
	}
	got := startMode(r)
	if r.status == http.StatusOK && mode != "" && got != mode {
		return t.note(fmt.Errorf("the server did not start %s in pane %s in %s mode (it is older than this command): it runs in its default mode; stop it there if that is not what the user wants",
			kind, plainText(paneID), mode))
	}
	st, err := c.followAgentStartState(port, paneID, agentStartTimeout+agentStartGrace+10*time.Second)
	if err != nil {
		return t.note(err)
	}
	state := st.State
	if issue != "" && !st.IssueDelivered && (state == startReady || state == startBlocked) {
		defer c.giveIssueLine(port, paneID, kind, state, issue)
	}
	dir := dash(plainText(t.dir))
	withPrompt := ""
	if took {
		withPrompt = " with the prompt" + hint
	}
	// Named when the agent may act unasked: the setting may have picked it
	inMode := ""
	// (the start's own record: after start_unknown or starting, the only word)
	if st.Mode != "" {
		got = st.Mode
	}
	if modeLoosens(kind, got) {
		inMode = " in " + got + " mode"
	}
	deps := ""
	if t.worktree && !t.setupCommands {
		deps = worktreeDepsHint(t.dir)
	}
	switch state {
	case startReady:
	case startBlocked:
		c.infof("Started %s%s in pane %s (%s, in %s)%s; it waits on a dialog: termote agents answer %s", kind, inMode, plainText(paneID), t.where, dir, withPrompt, shellArg(paneID))
		if deps != "" {
			c.infof("%s", deps)
		}
		return &exitError{code: agentsExitDialog}
	case startExited:
		return t.fail(fmt.Errorf("%s did not start in pane %s: its command ended (is it installed?)", kind, plainText(paneID)))
	default:
		return t.note(fmt.Errorf("%s did not start in pane %s (%s); see: termote agents list", kind, plainText(paneID), plainText(state)))
	}
	c.infof("Started %s%s in pane %s (%s, in %s)%s", kind, inMode, plainText(paneID), t.where, dir, withPrompt)
	if deps != "" {
		c.infof("%s", deps)
	}
	return nil
}

// cliStartMode checks --mode for kind: "" when not given (the server then
// takes the user's setting for CLI starts), a mode the
// kind lacks or one that loosens its permissions refused.
func cliStartMode(kind, mode string) (string, error) {
	if mode == "" {
		return "", nil
	}
	_, name, err := agentModeArgs(kind, mode)
	if err != nil {
		var modes []string
		for m := range agentModeFlags[kind] {
			if !modeLoosens(kind, m) {
				modes = append(modes, m)
			}
		}
		slices.Sort(modes)
		return "", usageError("--mode for %s is one of: %s", kind, strings.Join(modes, ", "))
	}
	if modeLoosens(kind, name) {
		return "", fmt.Errorf("only the user picks a mode that loosens the agent's permissions (%s), in the PWA or the desktop app; nothing was started", name)
	}
	return name, nil
}

// startMode is the mode the start's answer says the agent started in; ""
// from a server older than the modes.
func startMode(r agentsReply) string {
	var m struct {
		Mode string `json:"mode"`
	}
	json.Unmarshal(r.body, &m)
	return m.Mode
}

// startTookPrompt: the start's answer says the prompt was taken; a server
// older than this command ignores it and starts the agent without it.
func startTookPrompt(r agentsReply) bool {
	var took struct {
		Prompt bool `json:"prompt"`
	}
	return json.Unmarshal(r.body, &took) == nil && took.Prompt
}

// followAgentStart polls the start in paneID until it is final, a little
// past the server's own deadline for it.
func (c *cli) followAgentStart(port int, paneID string) (string, error) {
	return c.followAgentStartWithin(port, paneID, agentStartTimeout+agentStartGrace+10*time.Second)
}

// followAgentStartWithin is followAgentStart giving up after limit.
func (c *cli) followAgentStartWithin(port int, paneID string, limit time.Duration) (string, error) {
	st, err := c.followAgentStartState(port, paneID, limit)
	return st.State, err
}

// startFollow is a start's state as the server reports it, and for a job
// with an issue, whether the line typed handed its agent the sentence. Mode
// is the mode it was started in, "" from an older server.
type startFollow struct {
	State          string `json:"state"`
	Mode           string `json:"mode"`
	IssueLine      string `json:"issueLine"`
	IssueDelivered bool   `json:"issueDelivered"`
}

// followAgentStartState is followAgentStartWithin with the whole state.
func (c *cli) followAgentStartState(port int, paneID string, limit time.Duration) (startFollow, error) {
	deadline := time.Now().Add(limit)
	for {
		var st startFollow
		if err := c.agentsGet(port, panePath(paneID, "/agent/start"), &st); err != nil {
			return startFollow{}, err
		}
		if startFinal(st.State) {
			return st, nil
		}
		if time.Now().After(deadline) {
			st.State = startTimeout
			return st, nil
		}
		time.Sleep(agentsStartEvery)
	}
}

// agentsIssueSendTries: a Claude Code just started may have no session to
// send to yet; its first message is tried this often, agentsStartEvery
// apart.
var agentsIssueSendTries = 5

// giveIssueLine hands an agent whose start could not carry the sentence
// about its job's issue that sentence: as its first message for Claude Code
// once ready, else printed with a warning, never left out in silence.
// Codex and OpenCode take no message before their first one is typed in
// their terminal.
func (c *cli) giveIssueLine(port int, paneID, kind, state, line string) {
	if kind == "claude" && state == startReady {
		var err error
		for try := 0; try < agentsIssueSendTries; try++ {
			if try > 0 {
				time.Sleep(agentsStartEvery)
			}
			if _, err = c.sendToAgent(port, paneID, line); err == nil {
				c.infof("Sent the sentence about the job's issue to pane %s as its first message", plainText(paneID))
				return
			}
		}
		c.warnf("the sentence about the job's issue could not be sent to pane %s (%v); send it: termote agents send %s -", plainText(paneID), err, shellArg(paneID))
	} else {
		c.warnf("%s in pane %s did not get the sentence about the job's issue at its start; type it in that pane's terminal as its first message:", kind, plainText(paneID))
	}
	fmt.Fprintln(c.out, line)
}

// resolveGroup finds the workspace name names: its id, else the only one
// with that name.
func resolveGroup(s Snapshot, name string) (Group, error) {
	for _, g := range s.Groups {
		if g.ID == name {
			return g, nil
		}
	}
	var found []Group
	for _, g := range s.Groups {
		if g.Name == name {
			found = append(found, g)
		}
	}
	switch len(found) {
	case 0:
		return Group{}, fmt.Errorf("no workspace is named %q; see: termote agents list", plainText(name))
	case 1:
		return found[0], nil
	}
	ids := make([]string, len(found))
	for i, g := range found {
		ids[i] = plainText(g.ID)
	}
	return Group{}, fmt.Errorf("%d workspaces are named %q; name one by its id: %s", len(found), plainText(name), strings.Join(ids, ", "))
}
