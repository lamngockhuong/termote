package main

import (
	"net/http"
	"regexp"
	"strings"
)

// The permission mode an agent starts or resumes in (agent/start and
// agent/resume take it as "mode"), and the extra flags the desktop app keeps
// for each kind (agent_start_flags_store.go). A request names a mode, never
// a flag: the server turns it into the flags of agentModeFlags. A mode that
// loosens the agent's permissions is taken only from a request canGrant lets
// through (a browser or the desktop app, signed in); the CLI, the local
// socket and the bridge's CLI pick default, plan or read-only alone, since a
// mode for the session is only the user's to pick. A CLI start that names no
// mode takes the one the user set for them (cli_start_mode_store.go).

// agentModeFlags are each kind's modes and the flags each one adds after the
// server's own arguments (checked on Claude Code 2.1.346, Codex 0.174.0,
// OpenCode 2.3.2). A mode left out is "default", but for a CLI start (above). Claude Code's "default" is
// its manual mode, named on the line: with no flag, Claude Code starts in
// the account's own default, which can be auto (2.1.355 makes it auto for
// some accounts with no setting at all), and a start from the CLI or a job
// would then act unasked. "manual" is a --permission-mode choice from 2.1.200
// (checked on 2.1.351 and 2.1.355); an older Claude Code refuses it and does
// not start. Codex's and OpenCode's "default" add no flag, so their own
// configured default applies: neither has a flag that makes it ask.
var agentModeFlags = map[string]map[string][]string{
	"claude": {
		"default":     {"--permission-mode", "manual"},
		"acceptEdits": {"--permission-mode", "acceptEdits"},
		"plan":        {"--permission-mode", "plan"},
		"auto":        {"--permission-mode", "auto"},
		"bypass":      {"--dangerously-skip-permissions"},
	},
	"codex": {
		"default":         nil,
		"read-only":       {"-s", "read-only"},
		"workspace-write": {"-s", "workspace-write", "-a", "on-request"},
		"bypass":          {"--dangerously-bypass-approvals-and-sandbox"},
	},
	"opencode": {
		"default": nil,
		"auto":    {"--auto"},
	},
}

// agentModesLoosen are the modes that let the agent do more than it would
// unasked: edit files, run commands, or leave its sandbox.
var agentModesLoosen = map[string]map[string]bool{
	"claude":   {"acceptEdits": true, "auto": true, "bypass": true},
	"codex":    {"workspace-write": true, "bypass": true},
	"opencode": {"auto": true},
}

var (
	errInvalidAgentMode = &codedError{code: "invalid_mode", msg: "this agent has no such mode", status: http.StatusBadRequest}
	errModeRefused      = &codedError{code: "mode_refused",
		msg: "a mode that loosens the agent's permissions is picked by the user, in the PWA or the desktop app", status: http.StatusForbidden}
)

// agentModeArgs are the flags mode adds to kind's arguments, and the mode's
// name as the answer reports it ("default" for none); errInvalidAgentMode for a
// mode kind does not have.
func agentModeArgs(kind, mode string) ([]string, string, error) {
	if mode == "" {
		mode = "default"
	}
	modes, ok := agentModeFlags[kind]
	if !ok {
		return nil, "", errInvalidAgentMode
	}
	flags, ok := modes[mode]
	if !ok {
		return nil, "", errInvalidAgentMode
	}
	return append([]string(nil), flags...), mode, nil
}

// agentModesBypass are the modes that let the agent do anything without
// asking: bypass by name, and OpenCode's auto, which approves whatever its
// config does not deny.
var agentModesBypass = map[string]map[string]bool{
	"claude":   {"bypass": true},
	"codex":    {"bypass": true},
	"opencode": {"auto": true},
}

// modeBypasses: mode lets kind's agent do anything without asking.
func modeBypasses(kind, mode string) bool {
	return agentModesBypass[kind][mode]
}

// modeLoosens: mode lets kind's agent do more than it would unasked.
func modeLoosens(kind, mode string) bool {
	return agentModesLoosen[kind][mode]
}

// checkAgentMode is the mode of a start or resume from r: its flags and
// name, or the refusal to answer with (invalid_mode, or mode_refused for a
// mode that loosens from a request canGrant does not let through).
func checkAgentMode(r *http.Request, kind, mode string) ([]string, string, error) {
	args, name, err := agentModeArgs(kind, mode)
	if err != nil {
		return nil, "", err
	}
	if modeLoosens(kind, name) && !canGrant(r) {
		return nil, "", errModeRefused
	}
	return args, name, nil
}

const (
	// maxStartFlags tokens are kept for each kind, each at most
	// maxStartFlagLen bytes.
	maxStartFlags   = 32
	maxStartFlagLen = 256
)

// startFlagRe: a token typed into the shell unquoted would be safe in every
// shell an agent starts from, and every token goes through shellQuote anyway;
// the set also leaves nothing for cmd.exe to reparse in an agent installed by
// npm on Windows (a .cmd shim): no space, quote, %, !, ^, &, |, <, >, ( or ).
var startFlagRe = regexp.MustCompile(`^[A-Za-z0-9_@+=:,./~-]{1,256}$`)

// startFlagsRefused are the flags an extra flag may never be, per kind, in
// the form --flag or --flag=value, nor a prefix of one (an abbreviation
// some parsers take). A short flag is refused anywhere in a cluster of short
// flags (-xs) and with its value attached (-sread-only). Each is refused for
// one of these reasons:
//   - it changes what the agent may do unasked, its sandbox or what it may
//     reach: that goes through a mode, which the server checks (the flags of
//     agentModeFlags among them);
//   - it loads settings, a profile, configuration, plugins or MCP servers,
//     which can carry the same;
//   - it is one of the server's own arguments, or opens another session,
//     directory or server than the one the start makes.
var startFlagsRefused = map[string][]string{
	"claude": {
		// permissions
		"--permission-mode", "--dangerously-skip-permissions", "--allow-dangerously-skip-permissions",
		"--permission-prompt-tool", "--permission-prompts", "--allowedTools", "--allowed-tools", "--add-dir",
		// settings, plugins, MCP servers, agent definitions (which carry a
		// permission mode, MCP servers and hooks)
		"--settings", "--setting-sources", "--mcp-config", "--plugin-dir", "--plugin-url", "--agents", "--agent",
		// what it may reach: a browser, a cloud environment, a file it writes
		"--chrome", "--environment", "--desktop", "--debug-file",
		// the session the start makes
		"-p", "--print", "-c", "--continue", "-r", "--resume", "--session-id", "--fork-session",
		"-w", "--worktree", "--bg", "--tmux", "--teleport", "--cloud", "--from-pr", "--remote-control",
	},
	"codex": {
		// permissions and sandbox
		"-s", "--sandbox", "-a", "--ask-for-approval", "--full-auto", "--yolo", "--approve-for-me", "--not-so-yolo",
		"--dangerously-bypass-approvals-and-sandbox", "--dangerously-bypass-hook-trust", "--add-dir",
		// configuration and profiles
		"-c", "--config", "-p", "--profile", "--enable", "--disable",
		// web search, which runs without asking
		"--search",
		// the server's argument, another server, directory or session
		"--no-daemon", "--remote", "--remote-auth-token-env", "--cloud", "--env", "-C", "--cd", "--worktree",
	},
	"opencode": {
		// permissions, and their aliases
		"--auto", "--yolo", "--dangerously-skip-permissions",
		// another server
		"--server", "--standalone", "--hostname", "--port",
		// the server's arguments, another session
		"-s", "--session", "--prompt", "-c", "--continue",
	},
}

// startFlagError is a token checkStartFlags refuses, with its index (-1:
// the list as a whole).
type startFlagError struct {
	codedError
	index int
}

func invalidStartFlag(i int, why string) *startFlagError {
	return &startFlagError{codedError{code: "invalid_flag", msg: why, status: http.StatusBadRequest}, i}
}

// checkStartFlags checks kind's extra flags: on save, and again at each
// start, where a list it refuses (the file edited by hand) is dropped whole.
func checkStartFlags(kind string, flags []string) *startFlagError {
	refused, ok := startFlagsRefused[kind]
	if !ok {
		return invalidStartFlag(-1, "unknown agent")
	}
	if len(flags) > maxStartFlags {
		return invalidStartFlag(maxStartFlags, "too many flags")
	}
	for i, f := range flags {
		switch {
		case !startFlagRe.MatchString(f):
			return invalidStartFlag(i, "a flag holds only letters, digits and _@+=:,./~-")
		case f[0] == '@' || f[0] == '~':
			return invalidStartFlag(i, "a flag never starts with @ or ~")
		case f == "--" || f == "-":
			return invalidStartFlag(i, "a flag is never -- or -")
		case f[0] != '-':
			// A word anywhere picks a subcommand (claude mcp add, codex
			// sandbox, opencode serve), a prompt or a directory: a value
			// goes with its flag, --flag=value
			return invalidStartFlag(i, "every flag starts with -; write a value as --flag=value")
		case refusedStartFlag(refused, f):
			return invalidStartFlag(i, "this flag changes the agent's permissions, sandbox or configuration, or the session the start makes")
		}
	}
	return nil
}

// refusedStartFlag: token f is, or abbreviates, or carries a flag of
// refused.
func refusedStartFlag(refused []string, f string) bool {
	if strings.HasPrefix(f, "--") {
		name, _, _ := strings.Cut(f, "=")
		for _, r := range refused {
			if !strings.HasPrefix(r, "--") {
				continue
			}
			// --x=y, --x, or an abbreviation of --x (at least --ab)
			if name == r || (len(name) >= 4 && strings.HasPrefix(r, name)) {
				return true
			}
		}
		return false
	}
	// A cluster of short flags, or one with its value attached: each
	// letter up to the first that is not one may be a flag. A harmless
	// flag whose value is attached (-nfoo) can be refused this way too;
	// written apart (-n foo) it is not.
	for _, c := range f[1:] {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			break
		}
		for _, r := range refused {
			if len(r) == 2 && r[0] == '-' && rune(r[1]) == c {
				return true
			}
		}
	}
	return false
}
