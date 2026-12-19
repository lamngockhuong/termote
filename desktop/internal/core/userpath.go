package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path"
	"runtime"
	"strings"
	"time"
)

// The first start of a target registers its service with the environment
// of the process that runs `termote start` (server/cli_service.go), and
// every later start keeps it (restart). An app started from a desktop menu
// has a short PATH (no nvm, no ~/.cargo/bin, no Homebrew on Linux), so the
// panes would miss the user's tools. Before that first start the app reads
// the PATH of the user's own shell once, as an interactive login shell
// prints it, and runs start with it: no profile runs on start's own way.
// The shell is the user's login shell ($SHELL, else the account's entry),
// taken only when it is one of shellNames; another runs /bin/sh -lc, whose
// PATH may miss tools, which the app then says.

// userPathTimeout bounds one read of the PATH: a profile that waits for
// input must not hold the start.
const userPathTimeout = 10 * time.Second

// userPathMax bounds the PATH taken.
const userPathMax = 16 << 10

// shellNames are the login shells whose interactive PATH the app reads.
var shellNames = map[string]bool{"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true}

// The marks around the PATH a shell prints: whatever a profile writes
// before or after them is left out. pathMark is the user's shell's,
// shPathMark the /bin/sh fallback's.
const (
	pathMark   = "__TERMOTE_PATH__"
	shPathMark = "__TERMOTE_SH_PATH__"
)

// pathProbe prints the PATH between marks in every shell of shellNames:
// echo and printenv, no expansion of the shell's own syntax (fish's $PATH
// is a list).
func pathProbe(mark string) string {
	return "echo " + mark + "; printenv PATH; echo " + mark
}

// wslPathScript is the code /bin/sh runs inside WSL to read the PATH: the
// account's login shell from getent, run as an interactive login shell
// when it is one of shellNames (its probe is "$0"), else /bin/sh -lc (its
// probe "$1").
const wslPathScript = `s=$(getent passwd "$(id -un)" | cut -d: -f7)
case "${s##*/}" in sh|bash|zsh|fish|dash|ksh) ;; *) s= ;; esac
case "$s" in /*) ;; *) s= ;; esac
if [ -n "$s" ] && [ -x "$s" ]; then exec "$s" -ilc "$0"; fi
exec /bin/sh -lc "$1"`

// wslStartScript runs the target's Termote with the PATH read before: the
// login shell finds termote as Tool does ($0, else the install's current
// version), then PATH ($1) is set for what it runs; neither is ever parsed
// as code.
const wslStartScript = `p=$(command -v "$0") || {
  p=${XDG_DATA_HOME:-$HOME/.local/share}/termote/current/bin/termote
  [ "$0" = termote ] && [ -x "$p" ] || exit 127
}
PATH=$1
export PATH
shift
exec "$p" "$@"`

// EnvRunner runs argv with env (nil: the app's own) and returns what it
// wrote to stdout; a failure's error carries what it wrote to stderr.
type EnvRunner func(ctx context.Context, argv, env []string) ([]byte, error)

// InputRunner is an EnvRunner that writes stdin to the command's standard
// input: what must never be in argv, such as a password.
type InputRunner func(ctx context.Context, argv, env []string, stdin []byte) ([]byte, error)

// RunCommandInput runs argv with env and stdin without a console window.
func RunCommandInput(ctx context.Context, argv, env []string, stdin []byte) ([]byte, error) {
	return runCommandInput(ctx, argv, env, 0, stdin)
}

// RunCommandEnv runs argv with env without a console window.
func RunCommandEnv(ctx context.Context, argv, env []string) ([]byte, error) {
	return runCommand(ctx, argv, env, 0)
}

// runProbe runs a shell that reads the PATH: a profile may start something
// that keeps the output open after the shell ended, so Wait gives up on it
// after a moment instead of holding the start.
func runProbe(ctx context.Context, argv, env []string) ([]byte, error) {
	out, err := runCommand(ctx, argv, env, time.Second)
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return out, err
}

// UserPath is the PATH read for a target's first start: Full when it came
// from the user's own shell, else from /bin/sh -lc ("" when neither
// answered, and the start runs with the app's own environment).
type UserPath struct {
	Path string
	Full bool
}

// PathReader reads the user's PATH on a target.
type PathReader struct {
	Run    EnvRunner
	Getenv func(string) string
	GOOS   string
	// User is the account's name (dscl on macOS).
	User string
}

// NewPathReader returns the reader of this process's user.
func NewPathReader() *PathReader {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	return &PathReader{Run: runProbe, Getenv: os.Getenv, GOOS: runtime.GOOS, User: name}
}

// Read reads the PATH on t. A Windows target has none to read: the app's
// environment is the user's own there.
func (r *PathReader) Read(ctx context.Context, t Target) UserPath {
	if t.Distro == "" && r.GOOS == "windows" {
		return UserPath{}
	}
	if t.Distro != "" {
		argv := []string{"wsl.exe", "-d", t.Distro, "--exec", "/bin/sh", "-c", wslPathScript, pathProbe(pathMark), pathProbe(shPathMark)}
		if p, mark, ok := r.probe(ctx, argv); ok {
			return UserPath{Path: p, Full: mark == pathMark}
		}
		return r.fallback(ctx, []string{"wsl.exe", "-d", t.Distro, "--exec", "/bin/sh", "-lc", pathProbe(shPathMark)})
	}
	if argv := shellArgv(r.loginShell(ctx)); argv != nil {
		if p, _, ok := r.probe(ctx, argv); ok {
			return UserPath{Path: p, Full: true}
		}
	}
	return r.fallback(ctx, []string{"/bin/sh", "-lc", pathProbe(shPathMark)})
}

func (r *PathReader) fallback(ctx context.Context, argv []string) UserPath {
	if p, _, ok := r.probe(ctx, argv); ok {
		return UserPath{Path: p}
	}
	return UserPath{}
}

// loginShell is the user's shell: $SHELL, on macOS the account's when it is
// unset.
func (r *PathReader) loginShell(ctx context.Context) string {
	if s := r.Getenv("SHELL"); s != "" {
		return s
	}
	if r.GOOS != "darwin" || r.User == "" || strings.ContainsAny(r.User, "/\x00") {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, userPathTimeout)
	defer cancel()
	out, err := r.Run(ctx, []string{"/usr/bin/dscl", ".", "-read", "/Users/" + r.User, "UserShell"}, nil)
	if err != nil {
		return ""
	}
	s, _ := strings.CutPrefix(strings.TrimSpace(string(out)), "UserShell:")
	return strings.TrimSpace(s)
}

// shellArgv is the interactive login shell that prints the PATH; nil for a
// shell not in shellNames or not an absolute, clean path.
func shellArgv(shell string) []string {
	if !path.IsAbs(shell) || path.Clean(shell) != shell || !shellNames[path.Base(shell)] {
		return nil
	}
	return []string{shell, "-ilc", pathProbe(pathMark)}
}

// probe runs argv and reads the PATH between its marks.
func (r *PathReader) probe(ctx context.Context, argv []string) (string, string, bool) {
	ctx, cancel := context.WithTimeout(ctx, userPathTimeout)
	defer cancel()
	out, _ := r.Run(ctx, argv, nil)
	for _, mark := range []string{pathMark, shPathMark} {
		if p, ok := parsePathProbe(string(out), mark); ok {
			return p, mark, true
		}
	}
	return "", "", false
}

// parsePathProbe is the one line between two lines of mark, when it is a
// PATH worth taking: bounded, with no control character, and at least one
// absolute dir.
func parsePathProbe(out, mark string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	for i := 0; i+2 < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != mark || strings.TrimSpace(lines[i+2]) != mark {
			continue
		}
		p := strings.TrimSpace(lines[i+1])
		if p == "" || len(p) > userPathMax || strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
			return "", false
		}
		for dir := range strings.SplitSeq(p, ":") {
			if strings.HasPrefix(dir, "/") {
				return p, true
			}
		}
		return "", false
	}
	return "", false
}

// StartCommand is the argv and environment that run Termote with args on t
// with the PATH up read before ("" keeps the app's own). On this computer
// the environment is the app's without TERMOTE_* (the CLI reads some of
// them) and PATH replaced; inside WSL the PATH goes as an argument
// (wslStartScript).
func (t Target) StartCommand(up string, args ...string) (argv, env []string) {
	if t.Distro != "" {
		if up == "" {
			return t.Command(args...), nil
		}
		return append([]string{"wsl.exe", "-d", t.Distro, "--exec", "/bin/sh", "-lc", wslStartScript, "termote", up}, args...), nil
	}
	return t.Command(args...), startEnv(os.Environ(), up)
}

// startEnv is environ without TERMOTE_*, with PATH set to up when given.
func startEnv(environ []string, up string) []string {
	out := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(name), "TERMOTE_") || up != "" && strings.EqualFold(name, "PATH") {
			continue
		}
		out = append(out, kv)
	}
	if up != "" {
		out = append(out, "PATH="+up)
	}
	return out
}
