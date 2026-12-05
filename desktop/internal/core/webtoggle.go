package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// The menu item "Web access" turns the target's web port on or off by
// running its CLI, `termote restart --web` or `--web=false`: no route of the
// server can open the port. restart, unlike start, keeps the registered
// service: start would register it again with the app's environment, whose
// PATH (a login shell, or wsl.exe) lacks the user's own, so the backend
// would not be found and the panes would lose the user's tools. The CLI
// refuses --web=false while LAN, Tailscale, Cloudflare or a proxy header is
// saved, and changes nothing then; the app shows its message. When the
// server does not come back after the restart, the app runs restart again
// with the mode it had.

// Runner runs argv and returns what it wrote to stdout; a failure's error
// carries what it wrote to stderr.
type Runner func(ctx context.Context, argv []string) ([]byte, error)

// CommandError is a command that failed, with what it said.
type CommandError struct {
	Message string
	// Stderr is what it wrote on stderr, as written.
	Stderr string
	// Err is how it failed (an exit status, exec.ErrWaitDelay), when known.
	Err error
}

func (e *CommandError) Error() string { return e.Message }

func (e *CommandError) Unwrap() error { return e.Err }

// commandOutMax bounds what RunCommand keeps of stdout and of stderr: the
// CLI's answers are a few KB, and a reader (the update check) refuses one
// over its own, smaller limit.
const commandOutMax = 1 << 20

// cappedBuffer keeps the first max bytes written to it and drops the rest,
// so the command never blocks on a full pipe. The buffer is a named field:
// an embedded one would lend its ReadFrom, which io.Copy uses past Write.
type cappedBuffer struct {
	buf bytes.Buffer
	max int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// RunCommand runs argv without a console window.
func RunCommand(ctx context.Context, argv []string) ([]byte, error) {
	return runCommand(ctx, argv, nil, 0)
}

// runCommand runs argv with env (nil: the app's own); waitDelay, when set,
// bounds the wait for its output to close after it ended (exec.Cmd's
// WaitDelay).
func runCommand(ctx context.Context, argv, env []string, waitDelay time.Duration) ([]byte, error) {
	if len(argv) == 0 {
		return nil, errors.New("no command")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	hideWindow(cmd)
	cmd.Env, cmd.WaitDelay = env, waitDelay
	stdout, stderr := &cappedBuffer{max: commandOutMax}, &cappedBuffer{max: commandOutMax}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		return stdout.buf.Bytes(), &CommandError{Message: commandMessage(stderr.buf.String(), err), Stderr: stderr.buf.String(), Err: err}
	}
	return stdout.buf.Bytes(), nil
}

// commandMessage is what the CLI said on stderr, without its "[ERROR] "
// and "[WARN] " marks, else err.
func commandMessage(stderr string, err error) string {
	var lines []string
	for line := range strings.SplitSeq(stderr, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(strings.TrimPrefix(line, "[ERROR] "), "[WARN] ")
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return err.Error()
	}
	return strings.Join(lines, "\n")
}

// ServerStatus is the part of `termote status --json` the app reads.
type ServerStatus struct {
	Running bool   `json:"running"`
	Status  string `json:"status"`
	Version string `json:"version"`
	Port    int    `json:"port"`
	Web     bool   `json:"web"`
	LAN     bool   `json:"lan"`
	// Auth: sign-in is on (nil from a Termote that does not say).
	Auth       *bool  `json:"auth"`
	Tailscale  string `json:"tailscale"`
	Cloudflare string `json:"cloudflare"`
	// Supervisor names the service installed for the native server, ""
	// without one.
	Supervisor string `json:"supervisor"`
	Backend    string `json:"backend"`
	// Configured: start saved options there (from 2.40.0; false before).
	Configured bool       `json:"configured"`
	URLs       ServerURLs `json:"urls"`
}

// ServerURLs is where the server is reached from (status --json's urls).
type ServerURLs struct {
	Local      string   `json:"local"`
	LAN        []string `json:"lan"`
	Tailscale  string   `json:"tailscale"`
	Cloudflare string   `json:"cloudflare"`
}

// healthy reports a server that answers its health check.
func (s ServerStatus) healthy() bool { return s.Running && s.Status == "ok" }

// WebToggle turns the web port of one target on or off.
type WebToggle struct {
	Target Target
	Run    Runner
	// Wait bounds the wait for the server after a start; Poll is how often
	// it is read meanwhile.
	Wait, Poll time.Duration
}

// NewWebToggle returns the toggle of target, running its CLI.
func NewWebToggle(t Target) *WebToggle {
	return &WebToggle{Target: t, Run: RunCommand, Wait: 45 * time.Second, Poll: time.Second}
}

// Status reads `termote status --json` on the target.
func (w *WebToggle) Status(ctx context.Context) (ServerStatus, error) {
	return ReadStatus(ctx, w.Run, w.Target)
}

// ReadStatus reads `termote status --json --no-probe` on t: without the
// probe of Cloudflare Access, which waits on the Internet. A Termote before
// --no-probe refuses the flag while parsing, so it is read again without.
// The answer counts whatever the exit code (1 when not running).
func ReadStatus(ctx context.Context, run Runner, t Target) (ServerStatus, error) {
	var s ServerStatus
	out, err := run(ctx, t.Command("status", "--json", "--no-probe"))
	var ce *CommandError
	if len(out) == 0 && errors.As(err, &ce) && strings.Contains(ce.Message, "not defined: -no-probe") {
		out, err = run(ctx, t.Command("status", "--json"))
	}
	if len(out) > 0 && json.Unmarshal(out, &s) == nil {
		return s, nil
	}
	if err == nil {
		err = errors.New("termote status gave no answer")
	}
	return s, err
}

// errOldServer: the target's Termote has no restart --web.
var errOldServer = errors.New("this Termote is too old to change web access from the app; update it (termote update, or brew upgrade termote), then try again")

// errNotRunning: the toggle needs a running server to read its mode.
var errNotRunning = errors.New("the Termote server is not running")

// Set turns the web port on or off. A refusal of the CLI is returned as a
// *CommandError and changes nothing; a server that does not come back is
// started again with its previous mode, and the error says so.
func (w *WebToggle) Set(ctx context.Context, on bool) error {
	prev, err := w.Status(ctx)
	if err != nil {
		return err
	}
	if !prev.healthy() {
		return errNotRunning
	}
	if prev.Web == on {
		return nil
	}
	_, startErr := w.Run(ctx, w.Target.Command("restart", webFlag(on)))
	var ce *CommandError
	if errors.As(startErr, &ce) && strings.Contains(ce.Message, "not defined: -web") {
		// A Termote before restart --web: refused while parsing, nothing changed.
		return errOldServer
	}
	if startErr != nil {
		// Refused before anything changed: the server runs as before.
		if now, err := w.Status(ctx); err == nil && now.healthy() && now.Web == prev.Web {
			return startErr
		}
	} else if w.waitFor(ctx, on) {
		return nil
	}
	if _, err := w.Run(ctx, w.Target.Command("restart", webFlag(prev.Web))); err != nil {
		return fmt.Errorf("the server did not come back after the change, and starting it again as before failed: %w", err)
	}
	return errors.New("the server did not come back after the change: it was started again as before")
}

// waitFor reports whether the server answers with the web port on (or off)
// within w.Wait.
func (w *WebToggle) waitFor(ctx context.Context, on bool) bool {
	deadline := time.Now().Add(w.Wait)
	for {
		if s, err := w.Status(ctx); err == nil && s.healthy() && s.Web == on {
			return true
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(w.Poll):
		}
	}
}

func webFlag(on bool) string {
	if on {
		return "--web"
	}
	return "--web=false"
}

// WebConfirmText is the question the app asks before the change, naming
// what changes.
func WebConfirmText(s ServerStatus, on bool) string {
	if on {
		return fmt.Sprintf("Turn web access on?\n\ntermote restarts and listens on port %d again, on this computer only "+
			"unless LAN, Tailscale or Cloudflare is set: a browser can then open it with the password or a paired device. "+
			"Open terminals reconnect; anyone signed in with the password, this app too, has to sign in again (a paired device stays signed in).", s.Port)
	}
	return fmt.Sprintf("Turn web access off?\n\ntermote restarts without a TCP port (%d): no browser, on this computer or "+
		"another, can reach it any more. This app and the Termote command keep working. Open terminals reconnect; "+
		"anyone signed in with the password, this app too, has to sign in again (a paired device stays signed in).", s.Port)
}
