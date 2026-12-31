package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Start options: Settings > Termote on this computer reads the options the
// target's Termote runs with and changes them, by running its CLI as the
// user would:
//
//   - Read: `restart --dry-run --json`, which reads the saved options with
//     every check of restart and changes nothing; without a service yet,
//     `start --dry-run --json`.
//   - Preview: the same dry run, with the flags the change makes.
//   - Apply: after the dry run passed and the user said yes in a native
//     dialog (main.go), `restart <flags>` when a service is registered (it
//     keeps the service's environment, the user's PATH), else `start
//     <flags>` with the PATH read from the user's shell (userpath.go). When
//     the command fails after the server stopped, or the server does not
//     come back, the app runs `restart` again with the options it read
//     before (never --fresh), and says so.
//
// A password the user chose (StartChange.Password) goes to the CLI only on
// the standard input of Apply's command, with --password-stdin: never in
// argv, a dry run, an answer to the page or a log.
//
// The page sends a StartChange, typed values, never an argv: Go checks each
// value and builds every flag as one argument, --flag=value, so no value
// can become another flag. Nothing it runs is ever killed: the CLI bounds
// its own waits.

// StartOptionsInfo is what `start|restart --dry-run --json` prints
// (server/cli_start.go dryRunResult): never a password.
type StartOptionsInfo struct {
	Command string `json:"command"`
	User    string `json:"user"`
	Port    int    `json:"port"`
	// PortMoved: the port was in use, so the command would use Port
	// instead of PreviousPort (false from a Termote that does not move it).
	PortMoved          bool     `json:"portMoved"`
	PreviousPort       int      `json:"previousPort"`
	Web                bool     `json:"web"`
	LAN                bool     `json:"lan"`
	NoAuth             bool     `json:"noAuth"`
	Mux                string   `json:"mux"`
	Tailscale          string   `json:"tailscale"`
	Cloudflare         string   `json:"cloudflare"`
	ProxyClientHeader  string   `json:"proxyClientHeader"`
	AllowHosts         []string `json:"allowHosts"`
	AllowPaths         []string `json:"allowPaths"`
	AllowLocalUsers    []string `json:"allowLocalUsers"`
	AllowHerdrNoAuth   bool     `json:"allowHerdrNoAuth"`
	AllowHcNoAuth      bool     `json:"allowHcNoAuth"`
	HasSavedConfig     bool     `json:"hasSavedConfig"`
	HasService         bool     `json:"hasService"`
	DevicesWillSignOut bool     `json:"devicesWillSignOut"`
	// AvailableMuxes are the backends --mux would take on the target (nil:
	// a Termote that predates the list).
	AvailableMuxes []string `json:"availableMuxes"`
	// SupportsTrustNetwork: this Termote takes --trust-network (false from one
	// that predates it).
	SupportsTrustNetwork bool     `json:"supportsTrustNetwork"`
	Warnings             []string `json:"warnings"`
}

// StartChange is what the page asks to change; a field left out keeps its
// value. The lists are the whole list wanted: the app turns them into
// --allow-x and --remove-x by comparing with what Read gave. Fresh asks for
// a new password, generated; Password for the one the user typed (it
// implies Fresh).
type StartChange struct {
	Port              *int      `json:"port,omitempty"`
	Web               *bool     `json:"web,omitempty"`
	LAN               *bool     `json:"lan,omitempty"`
	NoAuth            *bool     `json:"noAuth,omitempty"`
	Mux               *string   `json:"mux,omitempty"`
	Tailscale         *string   `json:"tailscale,omitempty"`
	Cloudflare        *string   `json:"cloudflare,omitempty"`
	ProxyClientHeader *string   `json:"proxyClientHeader,omitempty"`
	AllowHerdrNoAuth  *bool     `json:"allowHerdrNoAuth,omitempty"`
	AllowHcNoAuth     *bool     `json:"allowHcNoAuth,omitempty"`
	User              *string   `json:"user,omitempty"`
	AllowHosts        *[]string `json:"allowHosts,omitempty"`
	AllowPaths        *[]string `json:"allowPaths,omitempty"`
	AllowLocalUsers   *[]string `json:"allowLocalUsers,omitempty"`
	Fresh             bool      `json:"fresh,omitempty"`
	Password          *string   `json:"password,omitempty"`
	// LeaveTrust: LAN access comes on without trusting the network this
	// computer is on (RemoteAccess.Change). The page cannot set it.
	LeaveTrust bool `json:"-"`
}

// StartPreview is a change checked by the target's CLI: the options it
// would run with, and the flags.
type StartPreview struct {
	Current StartOptionsInfo `json:"current"`
	Next    StartOptionsInfo `json:"next"`
	// Flags are the options the command gets (shown to nobody: the dialog
	// says what they do).
	Flags []string `json:"-"`
	Fresh bool     `json:"fresh"`
	// OwnPassword: the new password is the one the user typed, Password,
	// which only Apply's standard input carries.
	OwnPassword bool   `json:"ownPassword"`
	Password    string `json:"-"`
}

// StartApplied is how an Apply ended.
type StartApplied struct {
	// Applied: the user said yes and the change runs now.
	Applied bool `json:"applied"`
	// DevicesSignedOut: every paired device had to pair again.
	DevicesSignedOut bool `json:"devicesSignedOut,omitempty"`
}

// The limits of a change's values; a password's are the CLI's
// --password-stdin (server/cli_start.go): at least startPasswordMin
// characters, at most startPasswordMax bytes.
const (
	startListMax     = 64
	startValueMax    = 255
	startPathMax     = 4096
	startPasswordMin = 8
	startPasswordMax = 256
)

var (
	// startHostRe is a host name, perhaps with :port (the CLI's own check
	// decides the rest).
	startHostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?(:[0-9]{1,5})?$`)
	// startUserRe is --user's rule (server/cli_config.go userNameRe).
	startUserRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
	// startLocalUserRe is --allow-local-user's (localUserNameRe).
	startLocalUserRe = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}._@\\ $-]{0,255}$`)
	// startHeaderRe is an HTTP header name.
	startHeaderRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)
	// winAbsRe is an absolute Windows path with a drive.
	winAbsRe = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
)

// ErrStartChange is a value of a change the app refuses.
type ErrStartChange struct{ Msg string }

func (e *ErrStartChange) Error() string { return e.Msg }

func badChange(format string, a ...any) error {
	return &ErrStartChange{Msg: fmt.Sprintf(format, a...)}
}

// IsBadChange reports an ErrStartChange.
func IsBadChange(err error) bool {
	var e *ErrStartChange
	return errors.As(err, &e)
}

// ErrStartOptionsOld: the target's Termote has no --dry-run nor restart with
// options; Settings > About updates it.
var ErrStartOptionsOld = errors.New("this Termote is too old to change its options from the app; update it, then try again")

// CLIRefusal is the CLI refusing a change: its [ERROR] line.
type CLIRefusal struct{ Message string }

func (e *CLIRefusal) Error() string { return e.Message }

// IsCLIRefusal reports a CLIRefusal.
func IsCLIRefusal(err error) bool {
	var e *CLIRefusal
	return errors.As(err, &e)
}

// muxChoices are the backends a target may run, by its OS, in the order the
// CLI prefers them (osMuxes in server/cli_start.go): zellij has no Windows
// build. On Windows ARM64 the CLI prefers Herdr: its dry run's pick is the
// default there.
func muxChoices(goos string) []string {
	if goos == "windows" {
		return []string{"hc", "herdr", "tmux"}
	}
	return []string{"hc", "herdr", "tmux", "zellij"}
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) })
}

func checkHost(what, h string) error {
	if len(h) > 253 || !startHostRe.MatchString(h) {
		return badChange("%s: %q is not a host name", what, h)
	}
	if _, port, ok := strings.Cut(h, ":"); ok {
		if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
			return badChange("%s: %q has no valid port", what, h)
		}
	}
	return nil
}

// checkPath refuses a folder that is not absolute on goos, or holds a
// control character.
func checkPath(goos, p string) error {
	abs := strings.HasPrefix(p, "/")
	if goos == "windows" {
		abs = winAbsRe.MatchString(p)
	}
	if !abs || len(p) > startPathMax || hasControl(p) {
		return badChange("folder: %q is not an absolute path", p)
	}
	return nil
}

func checkList(what string, l []string, check func(string) error) error {
	if len(l) > startListMax {
		return badChange("%s: at most %d", what, startListMax)
	}
	for _, v := range l {
		if err := check(v); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks every value of c for a target running goos.
func (c StartChange) Validate(goos string) error {
	if c.Port != nil && (*c.Port < 1 || *c.Port > 65535) {
		return badChange("port: %d is not between 1 and 65535", *c.Port)
	}
	if c.Mux != nil && !slices.Contains(muxChoices(goos), *c.Mux) {
		return badChange("backend: %q is not available here", *c.Mux)
	}
	if c.Tailscale != nil && *c.Tailscale != "" {
		if err := checkHost("Tailscale", *c.Tailscale); err != nil {
			return err
		}
	}
	if c.Cloudflare != nil && *c.Cloudflare != "" {
		if err := checkHost("Cloudflare", *c.Cloudflare); err != nil {
			return err
		}
	}
	if c.ProxyClientHeader != nil && *c.ProxyClientHeader != "" && !startHeaderRe.MatchString(*c.ProxyClientHeader) {
		return badChange("proxy header: %q is not a header name", *c.ProxyClientHeader)
	}
	if c.User != nil && !startUserRe.MatchString(*c.User) {
		return badChange("username: use 1 to 64 letters, digits, '.', '_', '-' or '@', starting with a letter or digit")
	}
	if c.AllowHosts != nil {
		if err := checkList("hosts", *c.AllowHosts, func(h string) error { return checkHost("host", h) }); err != nil {
			return err
		}
	}
	if c.AllowPaths != nil {
		if err := checkList("folders", *c.AllowPaths, func(p string) error { return checkPath(goos, p) }); err != nil {
			return err
		}
	}
	if c.Password != nil {
		if err := checkPassword(*c.Password); err != nil {
			return err
		}
	}
	if c.AllowLocalUsers != nil {
		if err := checkList("local users", *c.AllowLocalUsers, func(u string) error {
			if len(u) > startValueMax || !startLocalUserRe.MatchString(u) || strings.TrimSpace(u) != u {
				return badChange("local user: %q is not a user name", u)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// checkPassword refuses a password the CLI would refuse; its message never
// names the password.
func checkPassword(p string) error {
	switch {
	case utf8.RuneCountInString(p) < startPasswordMin:
		return badChange("password: use at least %d characters", startPasswordMin)
	case len(p) > startPasswordMax:
		return badChange("password: use at most %d bytes", startPasswordMax)
	case !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl):
		return badChange("password: no control characters")
	}
	return nil
}

func boolFlag(name string, v bool) string { return "--" + name + "=" + strconv.FormatBool(v) }

func strFlag(name, v string) string { return "--" + name + "=" + v }

// Flags are the options of start or restart that make c out of cur: only
// what changes, each one argument, and --fresh for a new password (with
// --password-stdin for the user's own).
func (c StartChange) Flags(cur StartOptionsInfo) []string {
	var f []string
	if c.Port != nil && *c.Port != cur.Port {
		f = append(f, strFlag("port", strconv.Itoa(*c.Port)))
	}
	if c.Web != nil && *c.Web != cur.Web {
		f = append(f, boolFlag("web", *c.Web))
	}
	if c.LAN != nil && *c.LAN != cur.LAN {
		f = append(f, boolFlag("lan", *c.LAN))
		// The user turns LAN access on now, on the network this computer is
		// on, and the dialog says so: as typing --lan in a
		// terminal. Never in restoreFlags, which runs on its own, nor with
		// LeaveTrust.
		if *c.LAN && cur.SupportsTrustNetwork && !c.LeaveTrust {
			f = append(f, trustNetworkFlag)
		}
	}
	if c.NoAuth != nil && *c.NoAuth != cur.NoAuth {
		f = append(f, boolFlag("no-auth", *c.NoAuth))
	}
	if c.Mux != nil && *c.Mux != cur.Mux {
		f = append(f, strFlag("mux", *c.Mux))
	}
	f = append(f, clearable(c.Tailscale, cur.Tailscale, "tailscale")...)
	f = append(f, clearable(c.Cloudflare, cur.Cloudflare, "cloudflare")...)
	f = append(f, clearable(c.ProxyClientHeader, cur.ProxyClientHeader, "proxy-client-header")...)
	if c.AllowHerdrNoAuth != nil && *c.AllowHerdrNoAuth != cur.AllowHerdrNoAuth {
		f = append(f, boolFlag("allow-herdr-no-auth", *c.AllowHerdrNoAuth))
	}
	if c.AllowHcNoAuth != nil && *c.AllowHcNoAuth != cur.AllowHcNoAuth {
		f = append(f, boolFlag("allow-hc-no-auth", *c.AllowHcNoAuth))
	}
	if c.User != nil && *c.User != cur.User {
		f = append(f, strFlag("user", *c.User))
	}
	f = append(f, listFlags(c.AllowHosts, cur.AllowHosts, "host", strings.EqualFold)...)
	f = append(f, listFlags(c.AllowPaths, cur.AllowPaths, "path", sameString)...)
	f = append(f, listFlags(c.AllowLocalUsers, cur.AllowLocalUsers, "local-user", sameString)...)
	if c.Fresh || c.Password != nil {
		f = append(f, "--fresh")
	}
	if c.Password != nil {
		f = append(f, "--password-stdin")
	}
	return f
}

// trustNetworkFlag has the CLI trust the network the computer is on.
const trustNetworkFlag = "--trust-network"

func sameString(a, b string) bool { return a == b }

// clearable is the flag that sets name to *v, or --no-<name> for "".
func clearable(v *string, cur, name string) []string {
	switch {
	case v == nil || *v == cur:
		return nil
	case *v == "":
		return []string{"--no-" + name}
	}
	return []string{strFlag(name, *v)}
}

// listFlags turns the list wanted into --allow-<name> for each one cur
// lacks and --remove-<name> for each one want lacks.
func listFlags(want *[]string, cur []string, name string, eq func(a, b string) bool) []string {
	if want == nil {
		return nil
	}
	var f []string
	has := func(l []string, v string) bool {
		return slices.ContainsFunc(l, func(x string) bool { return eq(x, v) })
	}
	for _, v := range *want {
		if !has(cur, v) {
			f = append(f, strFlag("allow-"+name, v))
		}
	}
	for _, v := range cur {
		if !has(*want, v) {
			f = append(f, strFlag("remove-"+name, v))
		}
	}
	return f
}

// restoreFlags are the options of restart that bring back before, after a
// change that applied flags: every value, and the lists' entries the change
// added or removed. Never --fresh: a new password cannot be undone. Never
// --trust-network: only the user trusts a network. The port
// only when the change named one: --port pins it, and a port Termote chose
// itself (moved off one in use) stays free to move.
func restoreFlags(before StartOptionsInfo, flags []string) []string {
	var f []string
	if namesPort(flags) {
		f = append(f, strFlag("port", strconv.Itoa(before.Port)))
	}
	f = append(f,
		boolFlag("web", before.Web),
		boolFlag("lan", before.LAN),
		boolFlag("no-auth", before.NoAuth),
		strFlag("mux", before.Mux),
		boolFlag("allow-herdr-no-auth", before.AllowHerdrNoAuth),
		boolFlag("allow-hc-no-auth", before.AllowHcNoAuth),
		strFlag("user", before.User),
	)
	for _, kv := range [][2]string{{"tailscale", before.Tailscale}, {"cloudflare", before.Cloudflare}, {"proxy-client-header", before.ProxyClientHeader}} {
		if kv[1] == "" {
			f = append(f, "--no-"+kv[0])
		} else {
			f = append(f, strFlag(kv[0], kv[1]))
		}
	}
	for _, flag := range flags {
		switch name, v, _ := strings.Cut(flag, "="); {
		case strings.HasPrefix(name, "--allow-") && slices.Contains([]string{"--allow-host", "--allow-path", "--allow-local-user"}, name):
			f = append(f, "--remove-"+strings.TrimPrefix(name, "--allow-")+"="+v)
		case strings.HasPrefix(name, "--remove-"):
			f = append(f, "--allow-"+strings.TrimPrefix(name, "--remove-")+"="+v)
		}
	}
	return f
}

// namesPort reports a --port among flags.
func namesPort(flags []string) bool {
	return slices.ContainsFunc(flags, func(f string) bool { return strings.HasPrefix(f, "--port=") })
}

// StartOptions reads and changes the options of the targets' Termote.
type StartOptions struct {
	Run    Runner
	RunEnv EnvRunner
	// RunInput runs Apply's command when it carries a password on stdin.
	RunInput InputRunner
	// Path reads the user's PATH (nil: none read); a read is kept
	// pathKeep.
	Path func(ctx context.Context, t Target) UserPath
	// Wait bounds the wait for the server after a change; Poll paces it.
	Wait, Poll time.Duration
	// GOOS is this computer's OS (a WSL target's is linux).
	GOOS string

	mu    sync.Mutex
	paths map[string]keptPath
}

type keptPath struct {
	p  UserPath
	at time.Time
}

// pathKeep is how long a PATH read is used again.
const pathKeep = 5 * time.Minute

// NewStartOptions returns the options of the targets, run with their CLI.
func NewStartOptions() *StartOptions {
	pr := NewPathReader()
	return &StartOptions{Run: RunCommand, RunEnv: RunCommandEnv, RunInput: RunCommandInput, Path: pr.Read, Wait: 45 * time.Second, Poll: time.Second, GOOS: runtime.GOOS}
}

// TargetGOOS is the OS t's Termote runs on.
func (s *StartOptions) TargetGOOS(t Target) string { return targetGOOS(t, s.GOOS) }

// targetGOOS is the OS t's Termote runs on, this computer's being goos.
func targetGOOS(t Target, goos string) string {
	if t.Distro != "" {
		return "linux"
	}
	return goos
}

// userPath is t's PATH, read again after pathKeep.
func (s *StartOptions) userPath(ctx context.Context, t Target) string {
	if s.Path == nil {
		return ""
	}
	s.mu.Lock()
	k, ok := s.paths[t.ID]
	s.mu.Unlock()
	if ok && time.Since(k.at) < pathKeep {
		return k.p.Path
	}
	p := s.Path(ctx, t)
	s.mu.Lock()
	if s.paths == nil {
		s.paths = map[string]keptPath{}
	}
	s.paths[t.ID] = keptPath{p: p, at: time.Now()}
	s.mu.Unlock()
	return p.Path
}

// run runs termote cmd with flags on t, with the user's PATH.
func (s *StartOptions) run(ctx context.Context, t Target, cmd string, flags ...string) ([]byte, error) {
	argv, env := t.StartCommand(s.userPath(ctx, t), append([]string{cmd}, flags...)...)
	return s.RunEnv(ctx, argv, env)
}

// runInput is run with stdin as the command's standard input.
func (s *StartOptions) runInput(ctx context.Context, t Target, stdin []byte, cmd string, flags ...string) ([]byte, error) {
	argv, env := t.StartCommand(s.userPath(ctx, t), append([]string{cmd}, flags...)...)
	return s.RunInput(ctx, argv, env, stdin)
}

// dryRun runs `<cmd> --dry-run --json <flags>` and reads its answer.
func (s *StartOptions) dryRun(ctx context.Context, t Target, cmd string, flags []string) (StartOptionsInfo, error) {
	var info StartOptionsInfo
	out, err := s.run(ctx, t, cmd, append([]string{"--dry-run", "--json"}, flags...)...)
	if err != nil {
		if optionFlagRefused(err, "dry-run") || optionFlagRefused(err, "password-stdin") {
			return info, ErrStartOptionsOld
		}
		return info, cliRefusal(err)
	}
	if len(out) > commandOutMax || json.Unmarshal(out, &info) != nil || info.Mux == "" || info.Port == 0 {
		return info, errors.New("termote gave no answer to read")
	}
	return info, nil
}

// WebOnPreview is what `restart --web` would run with on t, checked by its
// CLI (`restart --web --dry-run --json`): the port, and whether it moves
// because it is in use.
func (s *StartOptions) WebOnPreview(ctx context.Context, t Target) (StartOptionsInfo, error) {
	return s.dryRun(ctx, t, "restart", []string{"--web"})
}

// optionFlagRefused reports the CLI refusing --<name> while parsing: a
// Termote that predates it.
func optionFlagRefused(err error, name string) bool {
	var ce *CommandError
	return errors.As(err, &ce) && strings.Contains(ce.Message, "flag provided but not defined: -"+name)
}

// cliRefusal is err as the CLI said it: its last [ERROR] line, else the last
// line it wrote on stderr, cleaned and bounded. When wsl.exe failed itself
// it is all wsl.exe said on one line, the cause first: its last line is only
// an error code, or a line that names no cause.
func cliRefusal(err error) error {
	var ce *CommandError
	if !errors.As(err, &ce) {
		return err
	}
	if ce.WSL {
		return &CLIRefusal{Message: firstLine(cleanMessage(strings.Join(strings.Fields(ce.Message), " ")))}
	}
	stderr := ce.Stderr
	if stderr == "" {
		stderr = ce.Message
	}
	last, lastErr := "", ""
	for line := range strings.SplitSeq(ansiRe.ReplaceAllString(stderr, ""), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		last = line
		if e, ok := strings.CutPrefix(line, "[ERROR] "); ok {
			lastErr = e
		}
	}
	msg := firstLine(cleanMessage(cmpOr(lastErr, last, err.Error())))
	return &CLIRefusal{Message: msg}
}

func cmpOr(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// notSetUpErr reports restart refusing a target without a service.
func notSetUpErr(err error) bool {
	var r *CLIRefusal
	return errors.As(err, &r) && strings.Contains(r.Message, notSetUp)
}

// Read reads the options t's Termote runs with.
func (s *StartOptions) Read(ctx context.Context, t Target) (StartOptionsInfo, error) {
	info, err := s.dryRun(ctx, t, "restart", nil)
	if notSetUpErr(err) {
		return s.dryRun(ctx, t, "start", nil)
	}
	return info, err
}

// command is the command a change runs with: restart once a service is
// registered, else start.
func command(cur StartOptionsInfo) string {
	if cur.HasService {
		return "restart"
	}
	return "start"
}

// Preview checks c with the target's CLI and says what would run. A refusal
// is a *CLIRefusal; a value the app refuses an *ErrStartChange.
func (s *StartOptions) Preview(ctx context.Context, t Target, c StartChange) (StartPreview, error) {
	if err := c.Validate(s.TargetGOOS(t)); err != nil {
		return StartPreview{}, err
	}
	cur, err := s.Read(ctx, t)
	if err != nil {
		return StartPreview{}, err
	}
	return s.PreviewFrom(ctx, t, cur, c)
}

// PreviewFrom is Preview of c from cur, the options Read gave just now.
func (s *StartOptions) PreviewFrom(ctx context.Context, t Target, cur StartOptionsInfo, c StartChange) (StartPreview, error) {
	if err := c.Validate(s.TargetGOOS(t)); err != nil {
		return StartPreview{}, err
	}
	cmd := command(cur)
	flags := c.Flags(cur)
	p := StartPreview{Current: cur, Next: cur, Flags: flags, Fresh: c.Fresh || c.Password != nil}
	if c.Password != nil {
		p.OwnPassword, p.Password = true, *c.Password
	}
	if len(flags) == 0 {
		return p, nil
	}
	var err error
	if p.Next, err = s.dryRun(ctx, t, cmd, flags); err != nil {
		return StartPreview{}, err
	}
	return p, nil
}

// Apply runs the change p previewed: confirm asks the user first (false:
// nothing runs). The caller holds t in the operation gate. When the command
// fails after the server stopped, or the server does not come back, the
// options read before come back with restart.
func (s *StartOptions) Apply(ctx context.Context, t Target, p StartPreview, confirm func(StartPreview) bool) (StartApplied, error) {
	if len(p.Flags) == 0 {
		return StartApplied{}, nil
	}
	if !confirm(p) {
		return StartApplied{}, nil
	}
	ctx = context.WithoutCancel(ctx)
	done := StartApplied{Applied: true, DevicesSignedOut: p.Next.DevicesWillSignOut}
	cmd := command(p.Current)
	var runErr error
	if p.OwnPassword {
		_, runErr = s.runInput(ctx, t, []byte(p.Password+"\n"), cmd, p.Flags...)
	} else {
		_, runErr = s.run(ctx, t, cmd, p.Flags...)
	}
	if runErr == nil {
		if s.waitFor(ctx, t, p.Next, namesPort(p.Flags)) {
			return done, nil
		}
	} else if now, err := s.Read(ctx, t); err == nil && sameOptions(now, p.Current) && s.answers(ctx, t) {
		// Refused before anything changed: the server runs as before.
		done.DevicesSignedOut = false
		return done, cliRefusal(runErr)
	}
	reason := "the server did not come back after the change"
	if runErr != nil {
		reason = cliRefusal(runErr).Error()
	}
	// What it trusted is not taken back: which of the networks were trusted
	// before is not known here.
	kept := ""
	if slices.Contains(p.Flags, trustNetworkFlag) {
		kept = ". The network this computer is on may stay trusted for LAN access; see: termote network"
	}
	if _, err := s.run(ctx, t, "restart", restoreFlags(p.Current, p.Flags)...); err != nil {
		return done, fmt.Errorf("%s, and starting it again as before failed too: %s. Run in a terminal there: termote logs server%s", reason, cliRefusal(err).Error(), kept)
	}
	if !s.waitFor(ctx, t, p.Current, namesPort(p.Flags)) {
		return done, fmt.Errorf("%s; it was started again as before, but does not answer yet. Run in a terminal there: termote logs server%s", reason, kept)
	}
	return done, fmt.Errorf("%s; it was started again as before%s", reason, kept)
}

// sameOptions reports two reads of the same options.
func sameOptions(a, b StartOptionsInfo) bool {
	a.Warnings, b.Warnings = nil, nil
	a.Command, b.Command = "", ""
	a.DevicesWillSignOut, b.DevicesWillSignOut = false, false
	// What the machine has installed, not an option.
	a.AvailableMuxes, b.AvailableMuxes = nil, nil
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

func (s *StartOptions) answers(ctx context.Context, t Target) bool {
	st, err := ReadStatus(ctx, s.Run, t)
	return err == nil && st.answers()
}

// waitFor reports whether t's server answers with want's web mode, and with
// checkPort its port, within s.Wait. Without a port named, the server may
// have moved off its own port, taken while it was stopped: its CLI already
// waited for it on the new one.
func (s *StartOptions) waitFor(ctx context.Context, t Target, want StartOptionsInfo, checkPort bool) bool {
	deadline := time.Now().Add(s.Wait)
	for {
		if st, err := ReadStatus(ctx, s.Run, t); err == nil && st.answers() && st.Web == want.Web && (!want.Web || !checkPort || st.Port == want.Port) {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(s.Poll):
		}
	}
}
