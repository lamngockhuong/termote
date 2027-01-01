package core

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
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
	// WSL: wsl.exe failed itself and ran nothing; Message is all it said
	// (wslFailure), the cause first.
	WSL bool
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
	return runCommandInput(ctx, argv, env, waitDelay, nil)
}

// runCommandInput is runCommand with stdin as the command's standard input
// (nil: none).
func runCommandInput(ctx context.Context, argv, env []string, waitDelay time.Duration, stdin []byte) ([]byte, error) {
	if len(argv) == 0 {
		return nil, errors.New("no command")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	hideWindow(cmd)
	cmd.Env, cmd.WaitDelay = env, waitDelay
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	stdout, stderr := &cappedBuffer{max: commandOutMax}, &cappedBuffer{max: commandOutMax}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		msg, wsl := commandMessage(stderr.buf.String(), err), false
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			if m := wslFailure(argv, ee.ExitCode(), stdout.buf.Bytes()); m != "" {
				msg, wsl = m, true
			}
		}
		return stdout.buf.Bytes(), &CommandError{Message: msg, Stderr: stderr.buf.String(), Err: err, WSL: wsl}
	}
	return stdout.buf.Bytes(), nil
}

// wslExitFailed is the exit code of wsl.exe when it failed itself (the
// distro is missing, the WSL service did not answer) and ran nothing:
// 0xffffffff, which no Linux command can exit with.
const wslExitFailed = 0xffffffff

// wslTrailer starts the line wsl.exe adds after some failures, which says
// nothing of the cause (in English; another language's is kept).
const wslTrailer = "If this error was unexpected"

// wslFailure is why wsl.exe failed itself, as it said: on stdout, not
// stderr, in UTF-16LE (UTF-8 with WSL_UTF8=1), without its trailer when it
// said more; "" when argv is not wsl.exe, it did not fail itself, or it
// said nothing.
func wslFailure(argv []string, code int, stdout []byte) string {
	if len(argv) == 0 || !strings.EqualFold(argv[0], "wsl.exe") || uint32(code) != wslExitFailed {
		return ""
	}
	var lines, trailer []string
	for line := range strings.SplitSeq(wslText(stdout), "\n") {
		switch line = strings.Trim(line, " \r\t\x00\ufeff"); {
		case line == "":
		case strings.HasPrefix(line, wslTrailer):
			trailer = append(trailer, line)
		default:
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		lines = trailer
	}
	return strings.Join(lines, "\n")
}

// commandMessage is what the CLI said on stderr, without colour codes and
// its "[ERROR] " marks, else err. "[WARN] " and "[INFO] " lines (the dev
// shim's "Go not found", progress) are left out when anything else was
// said: they are not why the command failed.
func commandMessage(stderr string, err error) string {
	var lines, notes []string
	for line := range strings.SplitSeq(ansiRe.ReplaceAllString(stderr, ""), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "[WARN] "), strings.HasPrefix(line, "[INFO] "):
			notes = append(notes, line[len("[WARN] "):])
		default:
			lines = append(lines, strings.TrimPrefix(line, "[ERROR] "))
		}
	}
	if len(lines) == 0 {
		lines = notes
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
	// Via is how the CLI reached the server that answered: "socket" for the
	// native one's own, else "tcp", or "exec" for a container's.
	Via     string `json:"via"`
	Backend string `json:"backend"`
	// Configured: start saved options there (from 2.40.0; false before).
	Configured bool       `json:"configured"`
	URLs       ServerURLs `json:"urls"`
}

// ServerURLs is where the server is reached from (status --json's urls).
type ServerURLs struct {
	// Primary is the one another device most likely reaches, as `termote url`
	// picks; "" from a Termote that does not say.
	Primary    string   `json:"primary"`
	Local      string   `json:"local"`
	LAN        []string `json:"lan"`
	Tailscale  string   `json:"tailscale"`
	Cloudflare string   `json:"cloudflare"`
}

// WebLinks are the addresses the menu offers once web access is on, from
// status: open is this computer's, which the browser opens; copy is the one
// another device most likely reaches, as `termote url` picks it. A Termote that
// does not say which gets Tailscale, else Cloudflare, else the first LAN
// address, else this computer's. Both are
// "" while the server is not running or its web port is off, and either is
// "" when it is not a plain http or https link. Neither carries the password
// or a sign-in token: the browser signs in as any other.
func WebLinks(s ServerStatus) (open, copy string) {
	if !s.answers() || !s.Web {
		return "", ""
	}
	open = webLink(s.URLs.Local)
	var lan string
	if len(s.URLs.LAN) > 0 {
		lan = s.URLs.LAN[0]
	}
	for _, u := range []string{s.URLs.Primary, s.URLs.Tailscale, s.URLs.Cloudflare, lan, s.URLs.Local} {
		if l := webLink(u); l != "" {
			return open, l
		}
	}
	return open, ""
}

// webLink is raw when it is an http or https link with a host and nothing
// a menu label or a browser should not get (user info, control characters),
// else "".
func webLink(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		strings.ContainsFunc(raw, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return ""
	}
	return raw
}

// answers reports a server that runs and answers its health check. Degraded
// counts: only its terminal backend does not answer (yet). The server starts a
// stopped Herdr or herdr-core for the page the app opens once this is true,
// so waiting for "ok" would wait for that page.
func (s ServerStatus) answers() bool {
	return s.Running && (s.Status == "ok" || s.Status == healthDegraded)
}

// nativeAnswers is answers for the target's own server: where start saved no
// options and no service is, only one that answered over its socket. Else a
// container, or a server the user runs, holds the default port: there is
// none to join (desktop-link says so), and start is still to be done.
func (s ServerStatus) nativeAnswers() bool {
	return s.answers() && (s.Configured || s.Supervisor != "" || s.Via == "" || s.Via == "socket")
}

// healthDegraded is the health of a server whose terminal backend does not
// answer.
const healthDegraded = "degraded"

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
	if !prev.answers() {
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
		if now, err := w.Status(ctx); err == nil && now.answers() && now.Web == prev.Web {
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
		if s, err := w.Status(ctx); err == nil && s.answers() && s.Web == on {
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

// WebOffChange is the change that turns web access off together with
// every saved setting the CLI refuses --web=false with (LAN, Tailscale,
// Cloudflare, a proxy client header); false when none is set, and plain
// --web=false is enough.
func WebOffChange(info StartOptionsInfo) (StartChange, bool) {
	off, none := false, ""
	c := StartChange{Web: &off}
	if info.LAN {
		c.LAN = &off
	}
	if info.Tailscale != "" {
		c.Tailscale = &none
	}
	if info.Cloudflare != "" {
		c.Cloudflare = &none
	}
	if info.ProxyClientHeader != "" {
		c.ProxyClientHeader = &none
	}
	return c, c.LAN != nil || c.Tailscale != nil || c.Cloudflare != nil || c.ProxyClientHeader != nil
}

// WebOffExposedText is the question, in lang, before web access goes off
// with what opens Termote beyond this computer: each of them, with the
// addresses other devices use now (from status), that they lose it, and that
// the app remembers it.
func WebOffExposedText(lang string, info StartOptionsInfo, s ServerStatus) string {
	text := NativeText(lang, "web.confirm.offExposed", remoteAccessLines(lang, RemoteAccessOf(info), s.URLs), info.Port) +
		"\n\n" + NativeText(lang, "web.offExposed.remembered")
	if info.Cloudflare != "" || info.ProxyClientHeader != "" {
		// Nothing holds the port afterwards: a tunnel or proxy still
		// pointing at it would forward to whatever listens there next.
		text += "\n\n" + NativeText(lang, "web.offExposed.tunnel", info.Port)
	}
	return text
}

// WebConfirmText is the question the app asks, in lang, before the change,
// naming what changes. next is what turning it on would run with
// (WebOnPreview; zero when unknown): a port that moves is named, old and new.
func WebConfirmText(lang string, s ServerStatus, on bool, next StartOptionsInfo) string {
	switch {
	case on && next.PortMoved && next.Port != 0:
		return NativeText(lang, "web.confirm.onMoved", cmp.Or(next.PreviousPort, s.Port), next.Port)
	case on:
		return NativeText(lang, "web.confirm.on", s.Port)
	}
	return NativeText(lang, "web.confirm.off", s.Port)
}

// WebMovedText says, in lang, where web access answers now that its port
// moved from prev; "" when it did not move.
func WebMovedText(lang string, prev int, now ServerStatus) string {
	if !now.Web || now.Port == 0 || now.Port == prev {
		return ""
	}
	return NativeText(lang, "web.moved", prev, cmpOr(now.URLs.Local, fmt.Sprintf("http://127.0.0.1:%d", now.Port)))
}
