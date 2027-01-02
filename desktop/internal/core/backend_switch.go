package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Moving a target's Termote to another terminal backend, and back, by its
// own CLI (`termote backend switch`, server/cli_backend_switch.go), after the
// user's yes in a native dialog:
//
//   - GET /desktop/backend (token): BackendOffer, what the target's CLI
//     offers; all empty for a Termote without the command.
//   - POST /desktop/backend (token) {"to":"<id>"}: previews the move with
//     --dry-run, asks the user, runs it. 200 {"state"}: "cancelled",
//     "done", "rolled_back" (the new backend did not start, the old one
//     runs again) or "unfinished" (moved, not everything was made: the same
//     again goes on), the last two with "message", the CLI's first line.
//     "agents" are the agents the user took along and those that stayed.
//     409 busy, 502 server_failed as POST /desktop/server.
//
// The page names a backend only; an id of muxChoices is all that reaches the
// CLI's argv.

// BackendPath is both routes.
const BackendPath = "/desktop/backend"

// BackendOffer is `switch` of `termote backend list --json`: the backend in
// use, the ones to move to (the preferred first), the one to go back to, and
// whether the last move was cut short.
type BackendOffer struct {
	Saved  string   `json:"saved"`
	To     []string `json:"to"`
	Back   string   `json:"back"`
	Resume bool     `json:"resume"`
	// SavedName and BackName are how Saved and Back are called there (tmux
	// is psmux on Windows).
	SavedName string `json:"savedName"`
	BackName  string `json:"backName"`
}

// allows reports that moving to id was offered.
func (o BackendOffer) allows(id string) bool {
	return id != "" && (slices.Contains(o.To, id) || id == o.Back || o.Resume && id == o.Saved)
}

// The exit statuses of `termote backend switch` the app tells apart
// (cli_messages.txt).
const (
	switchRolledBackExit = 7
	switchUnfinishedExit = 8
)

// What the CLI tells of an agent (cli_messages.txt): switchAgentMoves in a
// preview, the others after a move that took agents along; and why one stays
// or was not resumed.
const (
	switchAgentMoves  = "moves"
	switchAgentMoved  = "moved"
	switchAgentStays  = "stays"
	switchAgentFailed = "failed"
)

var switchAgentReasons = []string{"background", "changed", "dialog", "draft", "gone", "job", "kind", "no_process", "no_session", "no_shell", "no_workspace", "not_asked", "not_ended", "not_found", "not_shown", "not_started", "self", "session_live", "session_not_found", "shared", "skipped", "started_there", "status", "target_busy", "unreachable", "unread", "windows", "working"}

// SwitchRunning is a program or an agent that runs in the backend left. Tab
// tells it from others of the same name in the workspace, else "". CanMove: an
// agent that stays only when the user takes none along.
type SwitchRunning struct {
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
	Agent     bool   `json:"agent"`
	Tab       string `json:"tab"`
	CanMove   bool   `json:"canMove"`
}

// SwitchAgent is an agent of the backend left: whether it goes along, why
// not, and the command that resumes it by hand.
type SwitchAgent struct {
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
	// Tab tells it from others of the same name in the workspace, else "".
	Tab     string `json:"tab,omitempty"`
	State   string `json:"state"`
	Reason  string `json:"reason,omitempty"`
	Command string `json:"command,omitempty"`
}

// SwitchPlan is what the app reads of `backend switch --dry-run --json`.
type SwitchPlan struct {
	Backend    string   `json:"backend"`
	From       string   `json:"from"`
	Back       bool     `json:"back"`
	Resume     bool     `json:"resume"`
	Stay       int      `json:"stay"`
	Workspaces int      `json:"workspaces"`
	Tabs       int      `json:"tabs"`
	Panes      int      `json:"panes"`
	Kept       int      `json:"kept"`
	AsTabs     int      `json:"asTabs"`
	Left       int      `json:"left"`
	Install    []string `json:"install"`
	Skipped    []struct {
		Workspace string `json:"workspace"`
		Folder    string `json:"folder"`
	} `json:"skipped"`
	Running []SwitchRunning `json:"running"`
	// Agents is empty for a Termote that cannot take them along.
	Agents []SwitchAgent `json:"agents"`
}

// Movable is how many agents can go along.
func (p SwitchPlan) Movable() int {
	n := 0
	for _, a := range p.Agents {
		if a.State == switchAgentMoves {
			n++
		}
	}
	return n
}

// SwitchAnswer is what POST /desktop/backend answers.
type SwitchAnswer struct {
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
	// Agents are those taken along and those that stayed, when the user took
	// agents along.
	Agents []SwitchAgent `json:"agents,omitempty"`
}

// The states of SwitchAnswer.
const (
	SwitchCancelled  = "cancelled"
	SwitchDone       = "done"
	SwitchRolledBack = "rolled_back"
	SwitchUnfinished = "unfinished"
)

// switchPlanTimeout bounds the preview: it reads every pane, and the newest
// release when the backend is installed first.
const switchPlanTimeout = 90 * time.Second

// BackendOffer reads what t's CLI offers; the zero offer when it cannot tell
// (an older Termote).
func (s *ServerControl) BackendOffer(ctx context.Context, t Target) BackendOffer {
	ctx, cancel := context.WithTimeout(ctx, backendsTimeout)
	defer cancel()
	none := BackendOffer{To: []string{}}
	argv, env := t.StartCommand(s.userPath(ctx, t).Path, "backend", "list", "--json")
	out, err := s.RunEnv(ctx, argv, env)
	var l struct {
		Saved  string        `json:"saved"`
		Switch *BackendOffer `json:"switch"`
	}
	if err != nil || json.Unmarshal(out, &l) != nil || l.Switch == nil {
		return none
	}
	known := muxChoices(TargetGOOS(t))
	if !slices.Contains(known, l.Saved) {
		return none
	}
	o := BackendOffer{Saved: l.Saved, SavedName: BackendName(TargetGOOS(t), l.Saved), To: []string{}, Resume: l.Switch.Resume}
	for _, id := range l.Switch.To {
		if slices.Contains(known, id) && id != l.Saved && !slices.Contains(o.To, id) {
			o.To = append(o.To, id)
		}
	}
	if slices.Contains(known, l.Switch.Back) && l.Switch.Back != l.Saved {
		o.Back, o.BackName = l.Switch.Back, BackendName(TargetGOOS(t), l.Switch.Back)
	}
	return o
}

// errNotOffered: the page asked for a backend the target's CLI does not
// offer now.
var errNotOffered = errors.New("this Termote cannot move to that backend now")

// PlanSwitch previews the move of t to backend to, once t's CLI offers it.
// The caller holds t in the operation gate.
func (s *ServerControl) PlanSwitch(ctx context.Context, t Target, to string) (SwitchPlan, error) {
	if !s.BackendOffer(ctx, t).allows(to) {
		return SwitchPlan{}, errNotOffered
	}
	ctx, cancel := context.WithTimeout(ctx, switchPlanTimeout)
	defer cancel()
	var p SwitchPlan
	said, _, err := s.runSwitch(ctx, t, &p, to, "--dry-run", "--json")
	if err != nil {
		return p, errors.New(said)
	}
	if p.Backend != to || !slices.Contains(muxChoices(TargetGOOS(t)), p.From) {
		return p, errors.New("termote backend switch answered something else")
	}
	return p, nil
}

// Switch moves t to backend to. Nothing cuts it short: the CLI bounds its own
// waits. The caller holds t in the operation gate, and the user said yes; to
// agents too, with agents.
func (s *ServerControl) Switch(ctx context.Context, t Target, to string, agents bool) (SwitchAnswer, error) {
	if !slices.Contains(muxChoices(TargetGOOS(t)), to) {
		return SwitchAnswer{}, errNotOffered
	}
	defer s.forget(t)
	flags := []string{"--yes", "--json"}
	if agents {
		flags = append(flags, "--agents")
	}
	var done SwitchPlan
	said, cause, err := s.runSwitch(ctx, t, &done, to, flags...)
	list := knownAgents(done.Agents)
	if err == nil {
		return SwitchAnswer{State: SwitchDone, Agents: list}, nil
	}
	switch exitStatus(err) {
	case switchRolledBackExit:
		return SwitchAnswer{State: SwitchRolledBack, Message: firstLine(cause)}, nil
	case switchUnfinishedExit:
		return SwitchAnswer{State: SwitchUnfinished, Message: firstLine(cause), Agents: list}, nil
	}
	return SwitchAnswer{}, errors.New(said)
}

// knownAgents is list as the page may show it: states and reasons it has
// words for.
func knownAgents(list []SwitchAgent) []SwitchAgent {
	var out []SwitchAgent
	for _, a := range list {
		if a.State != switchAgentMoved && a.State != switchAgentStays && a.State != switchAgentFailed {
			continue
		}
		if !slices.Contains(switchAgentReasons, a.Reason) {
			a.Reason = ""
		}
		a.Workspace, a.Name, a.Command = cutText(oneLine(a.Workspace), 80), cutText(oneLine(a.Name), 40), oneLine(a.Command)
		a.Tab = cutText(oneLine(a.Tab), 80)
		out = append(out, a)
	}
	return out
}

// exitStatus is the exit status err carries, -1 for none.
func exitStatus(err error) int {
	var e interface{ ExitCode() int }
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return -1
}

// runSwitch runs `backend switch to flags...` on t and reads its answer into
// plan (nil: not read). said is how it failed, in the CLI's words, and cause
// only why, for a move the page tells the end of itself ("" when the CLI gives
// none).
func (s *ServerControl) runSwitch(ctx context.Context, t Target, plan *SwitchPlan, to string, flags ...string) (said, cause string, err error) {
	argv, env := t.StartCommand(s.userPath(ctx, t).Path, append([]string{"backend", "switch", to}, flags...)...)
	// It may run a backend's installer: nothing of the app's own goes there.
	out, err := s.RunEnv(ctx, argv, InstallerEnv(env))
	if err != nil {
		var a struct {
			Error string `json:"error"`
			Cause string `json:"cause"`
		}
		if said = err.Error(); json.Unmarshal(out, &a) == nil && a.Error != "" {
			said, cause = a.Error, a.Cause
			if plan != nil {
				_ = json.Unmarshal(out, plan)
			}
		}
		return said, cause, err
	}
	if plan != nil {
		err = json.Unmarshal(out, plan)
	}
	if err != nil {
		said = "termote backend switch gave no answer the app can read"
	}
	return said, "", err
}

// switchListMax is how many running programs, or skipped folders, the dialog
// names.
const switchListMax = 6

// SwitchConfirmText is the question the app asks, in lang, before it moves t
// as p says.
func SwitchConfirmText(lang string, t Target, p SwitchPlan) string {
	goos := TargetGOOS(t)
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	to, from := BackendName(goos, p.Backend), BackendName(goos, p.From)
	var b strings.Builder
	part := func(s string) { b.WriteString("\n\n" + s) }
	switch {
	case p.Resume:
		b.WriteString(tr("switch.ask.resume", to, t.Label))
		part(tr("switch.makes", p.Workspaces, p.Tabs, p.Panes))
	case p.Back:
		b.WriteString(tr("switch.ask.back", from, to, t.Label))
		part(tr("switch.back", to))
		if p.Stay > 0 {
			part(tr("switch.stay", from, p.Stay))
		}
	default:
		b.WriteString(tr("switch.ask.move", from, to, t.Label))
		part(tr("switch.makes", p.Workspaces, p.Tabs, p.Panes))
		if p.Kept > 0 {
			part(tr("switch.kept", p.Kept))
		}
	}
	if p.AsTabs > 0 {
		part(tr("switch.asTabs", p.AsTabs))
	}
	list := func(key string, lines []string, a ...any) {
		if len(lines) == 0 {
			return
		}
		more := ""
		if n := len(lines) - switchListMax; n > 0 {
			lines, more = lines[:switchListMax], "\n"+tr("switch.more", n)
		}
		part(tr(key, a...) + "\n" + strings.Join(lines, "\n") + more)
	}
	colon := marksOf(lang).colon
	line := func(workspace, what string) string {
		return "• " + cutText(oneLine(workspace), 40) + colon + cutText(oneLine(what), 80)
	}
	// who names what runs, by its tab too where the workspace has two alike.
	who := func(workspace, tab, name string) string {
		if tab == "" {
			return line(workspace, name)
		}
		return "• " + cutText(oneLine(workspace), 40) + " / " + cutText(oneLine(tab), 40) + colon + cutText(oneLine(name), 80)
	}
	var lines []string
	for _, s := range p.Skipped {
		lines = append(lines, line(s.Workspace, s.Folder))
	}
	list("switch.skipped", lines)
	if !p.Resume {
		if p.Movable() > 0 {
			part(tr("switch.stays.some", from))
		} else {
			part(tr("switch.stays", from))
		}
		lines = nil
		for _, r := range p.Running {
			// Told below, with what becomes of it.
			if !r.CanMove {
				lines = append(lines, who(r.Workspace, r.Tab, r.Name))
			}
		}
		list("switch.running", lines)
	}
	if n := p.Movable(); n > 0 {
		lines = nil
		for _, a := range p.Agents {
			if a.State == switchAgentMoves {
				lines = append(lines, who(a.Workspace, a.Tab, a.Name))
			}
		}
		list("switch.agents", lines, n, from, to)
		part(tr("switch.agents.mode"))
	}
	if n := len(p.Agents) - p.Movable(); n > 0 {
		if slices.ContainsFunc(p.Agents, func(a SwitchAgent) bool { return a.Reason == "windows" }) {
			part(tr("switch.agents.windows"))
		} else {
			part(tr("switch.agents.stay", n, from))
		}
	}
	if len(p.Install) > 0 {
		note := ""
		if p.Backend == "hc" || p.Backend == "herdr" {
			note = backendNote(lang, goos, p.Backend)
		} else {
			note = cutText(oneLine(strings.Join(p.Install, " ")), 400)
		}
		part(tr("switch.install", to, note))
	}
	part(tr("switch.drop"))
	return b.String()
}

// oneLine is s without control and format characters, which a name could use
// to write its own lines in a dialog.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if hasControl(string(r)) {
			return -1
		}
		return r
	}, s)
}

func (p *Proxy) serveBackend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		To string `json:"to"`
	}
	if r.Method == http.MethodPost {
		body, err := io.ReadAll(io.LimitReader(r.Body, serverBodyMax+1))
		if err != nil || len(body) > serverBodyMax || json.Unmarshal(body, &req) != nil {
			writeJSONError(w, http.StatusBadRequest, "bad request body")
			return
		}
		if !slices.Contains(muxChoices(""), req.To) {
			writeJSONCode(w, http.StatusBadRequest, "bad_backend", "unknown backend")
			return
		}
	}
	if p.BackendOffer == nil || p.SwitchBackend == nil || p.backend() == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "server_unsupported", "the app cannot control this Termote")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, p.BackendOffer(r.Context()))
		return
	}
	ans, err := p.SwitchBackend(r.Context(), req.To)
	switch {
	case IsBusy(err):
		writeJSONCode(w, http.StatusConflict, "busy", err.Error())
	case err != nil:
		writeJSONCode(w, http.StatusBadGateway, "server_failed", firstLine(err.Error()))
	default:
		writeJSON(w, ans)
	}
}
