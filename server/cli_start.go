package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// startOptions are the flags of start after merging the saved config.
type startOptions struct {
	// container: the options of container up, whose password is its own.
	container bool
	lan       bool
	// trustNetwork: --trust-network, trust the network this machine is on,
	// as --lan typed in a terminal does. Never saved.
	trustNetwork bool
	noAuth       bool
	// noWeb: --web=false, no TCP port; the server serves its local
	// sockets only.
	noWeb bool
	fresh bool
	// passwordStdin: --password-stdin, the new password is the first line
	// of stdin (never argv); it implies fresh.
	passwordStdin bool
	herdrNoAuth   bool
	hcNoAuth      bool
	// hcBin is hc's absolute path (--mux hc), found by findHc; hcEnv the
	// core's session, from the shell, else as saved.
	hcBin string
	hcEnv hcEnv
	port  int
	// portAuto: --port auto; portPinned: the port was chosen with --port
	// (now or before), so it never moves to a free one.
	portAuto    bool
	portPinned  bool
	tailscale   string
	noTailscale bool
	// proxy holds --cloudflare and --proxy-client-header.
	proxy       proxyFlags
	mux         string
	user        string   // Basic auth username, shared with the container
	allowHosts  []string // user-added names, persisted
	removeHosts []string
	// allowLocalUsers are the OS users, besides the server's own and
	// root/SYSTEM, whose connections from this machine are served.
	allowLocalUsers  []string
	removeLocalUsers []string
	// allowPaths are the folders offered as Places in Files; newPaths the
	// ones of this command line, the only ones a failed check refuses.
	allowPaths  []string
	removePaths []string
	newPaths    []string
	// newLocalUsers are the --allow-local-user names of this command line,
	// the only ones checked to exist: a saved user deleted from the OS
	// since must not stop a plain start (the server skips it).
	newLocalUsers []string
	// dryRun: only check and print what would run (--dry-run), as JSON
	// with jsonOut (--json).
	dryRun  bool
	jsonOut bool
}

// serverStartWait bounds the wait for a started server to answer.
var serverStartWait = 15 * time.Second

func (c *cli) parseStartArgs(args []string) (startOptions, map[string]bool, error) {
	return c.parseOptionArgs("start", args)
}

// parseOptionArgs parses the options of start, or of restart (cmd), which
// takes the same. Both take --dry-run and --json.
func (c *cli) parseOptionArgs(cmd string, args []string) (startOptions, map[string]bool, error) {
	var o startOptions
	var hosts, remove, localUsers, removeLocalUsers, paths, removePaths stringList
	web := true
	fs := c.newFlagSet(cmd)
	fs.BoolVar(&o.lan, "lan", false, "")
	fs.BoolVar(&o.trustNetwork, "trust-network", false, "")
	fs.BoolVar(&web, "web", true, "")
	fs.BoolVar(&o.noAuth, "no-auth", false, "")
	fs.BoolVar(&o.fresh, "fresh", false, "")
	fs.BoolVar(&o.passwordStdin, "password-stdin", false, "")
	fs.BoolVar(&o.dryRun, "dry-run", false, "")
	fs.BoolVar(&o.jsonOut, "json", false, "")
	fs.BoolVar(&o.herdrNoAuth, "allow-herdr-no-auth", false, "")
	fs.BoolVar(&o.hcNoAuth, "allow-hc-no-auth", false, "")
	fs.Var(portFlag{&o.port, &o.portAuto}, "port", "")
	fs.StringVar(&o.tailscale, "tailscale", "", "")
	fs.BoolVar(&o.noTailscale, "no-tailscale", false, "")
	o.proxy.add(fs)
	fs.StringVar(&o.mux, "mux", "", "")
	fs.StringVar(&o.user, "user", "", "")
	fs.Var(&hosts, "allow-host", "")
	fs.Var(&remove, "remove-host", "")
	fs.Var(&localUsers, "allow-local-user", "")
	fs.Var(&removeLocalUsers, "remove-local-user", "")
	fs.Var(&paths, "allow-path", "")
	fs.Var(&removePaths, "remove-path", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return o, nil, flagErr(err)
	}
	if len(pos) > 0 {
		return o, nil, usageError("%s takes no arguments, only options (see: termote help)", cmd)
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if o.jsonOut && !o.dryRun {
		return o, nil, usageError("--json goes with --dry-run")
	}
	o.noWeb = !web
	if o.passwordStdin {
		o.fresh = true
	}
	if set["tailscale"] && o.noTailscale {
		return o, nil, usageError("--tailscale and --no-tailscale cannot be combined")
	}
	if err := o.proxy.checkSet(set); err != nil {
		return o, nil, err
	}
	o.allowHosts, o.removeHosts = hosts, remove
	o.allowLocalUsers, o.removeLocalUsers = localUsers, removeLocalUsers
	o.newLocalUsers = slices.Clone(localUsers)
	if o.newPaths, err = normalizeAllowPaths(paths); err != nil {
		return o, nil, err
	}
	if o.removePaths, err = normalizeAllowPaths(removePaths); err != nil {
		return o, nil, err
	}
	return o, set, nil
}

// mergeSaved applies saved values for every flag not given on the command
// line. --allow-host adds to the saved names, --remove-host drops one, and a
// boolean flag turns a saved value off with =false.
func mergeSaved(o *startOptions, set map[string]bool, s *savedConfig) {
	if s == nil {
		s = &savedConfig{}
	}
	if !set["lan"] {
		o.lan = s.LAN
	}
	if !set["no-auth"] {
		o.noAuth = s.NoAuth
	}
	if !set["web"] {
		o.noWeb = s.NoWeb
	}
	o.port, o.portPinned = mergePort(o.port, o.portAuto, set["port"], s.Port, s.PortPinned)
	if !set["tailscale"] && !o.noTailscale {
		o.tailscale = s.Tailscale
	}
	o.proxy.merge(set, s.Cloudflare, s.ProxyClientHeader)
	if !set["mux"] {
		o.mux = s.Mux
	}
	if !set["allow-herdr-no-auth"] {
		o.herdrNoAuth = s.HerdrAllowNoAuth
	}
	if !set["allow-hc-no-auth"] {
		o.hcNoAuth = s.HcAllowNoAuth
	}
	o.hcEnv = s.HcEnv
	if !set["user"] {
		o.user = s.authUser()
	}
	for _, h := range s.AllowHosts {
		if !slices.Contains(o.allowHosts, h) {
			o.allowHosts = append(o.allowHosts, h)
		}
	}
	o.allowHosts = slices.DeleteFunc(o.allowHosts, func(h string) bool {
		return slices.ContainsFunc(o.removeHosts, func(r string) bool { return strings.EqualFold(r, h) })
	})
	slices.Sort(o.allowHosts)
	for _, u := range s.AllowLocalUsers {
		if !slices.Contains(o.allowLocalUsers, u) {
			o.allowLocalUsers = append(o.allowLocalUsers, u)
		}
	}
	o.allowLocalUsers = slices.DeleteFunc(o.allowLocalUsers, func(u string) bool {
		return slices.Contains(o.removeLocalUsers, u)
	})
	slices.Sort(o.allowLocalUsers)
	o.allowPaths = mergePaths(s.AllowPaths, o.newPaths, o.removePaths)
}

// lookupLocalUserFunc resolves a --allow-local-user name; tests replace it.
var lookupLocalUserFunc = lookupLocalUser

func (c *cli) validateStart(o *startOptions) error {
	if o.port == 0 {
		o.port = c.defaultPort()
	}
	if o.port < 1 || o.port > 65535 {
		return usageError("invalid port: %d", o.port)
	}
	if o.trustNetwork && !o.lan {
		return usageError("--trust-network goes with --lan")
	}
	if err := validateMux(o.mux, o.noAuth, o.herdrNoAuth, o.hcNoAuth); err != nil {
		return err
	}
	if o.mux == "zellij" && !slices.Contains(osMuxes(c.goos, c.hostArch), o.mux) {
		return usageError("%v", errZellijWindows)
	}
	if err := validateUserName(o.user); err != nil {
		return usageError("%v", err)
	}
	for _, h := range append(slices.Clone(o.allowHosts), o.removeHosts...) {
		if err := validateHostName(h); err != nil {
			return usageError("%v", err)
		}
	}
	// Only the names being added: a saved one whose user was removed since
	// is dropped with --remove-local-user, and the server skips it.
	for _, u := range o.newLocalUsers {
		if err := validateLocalUserName(u); err != nil {
			return usageError("%v", err)
		}
	}
	if o.tailscale != "" {
		if err := validTailscale(o.tailscale); err != nil {
			return usageError("%v", err)
		}
	}
	if clear := webOffConflicts(*o); len(clear) > 0 {
		return usageError("--web=false turns the port off, so nothing could reach it from another machine; drop what would (given or saved) with: %s", strings.Join(clear, " "))
	}
	return o.proxy.validate(o.noAuth)
}

// webOffConflicts are the flags that clear what --web=false cannot run
// with: every setting that reaches the port from elsewhere (the LAN,
// Tailscale, a tunnel or proxy the user runs). None with web on.
func webOffConflicts(o startOptions) []string {
	if !o.noWeb {
		return nil
	}
	var clear []string
	if o.lan {
		clear = append(clear, "--lan=false")
	}
	if o.tailscale != "" {
		clear = append(clear, "--no-tailscale")
	}
	if o.proxy.cloudflare != "" {
		clear = append(clear, "--no-cloudflare")
	}
	if o.proxy.proxyHeader != "" {
		clear = append(clear, "--no-proxy-client-header")
	}
	return clear
}

// validateMux checks a --mux value ("" is not chosen yet) and refuses herdr
// or hc without auth unless herdrNoAuth or hcNoAuth accepts it; start and
// container up share it (so zellij is refused on Windows by start alone: the
// container runs it on any host; container up refuses hc itself).
func validateMux(mux string, noAuth, herdrNoAuth, hcNoAuth bool) error {
	switch mux {
	case "tmux", "", "zellij":
	case "herdr":
		if noAuth && !herdrNoAuth {
			return usageError("--mux herdr --no-auth would expose every herdr workspace without a password; add --allow-herdr-no-auth to accept that")
		}
	case "hc":
		if noAuth && !hcNoAuth {
			return usageError("--mux hc --no-auth would expose every herdr-core terminal without a password; add --allow-hc-no-auth to accept that")
		}
	default:
		return usageError("unknown --mux %q (use: tmux, herdr, zellij, hc)", mux)
	}
	return nil
}

// osMuxes are the backends start accepts on goos, in the order a first start
// prefers them and every list offers them: herdr-core, Herdr, tmux (psmux on
// Windows), Zellij. arch is the machine's: herdr-core has no build for Windows
// ARM64, where Herdr comes first (an emulated hc still runs there). Zellij
// runs natively on Linux and macOS only.
func osMuxes(goos, arch string) []string {
	switch {
	case goos == "windows" && arch == "arm64":
		return []string{"herdr", "hc", "tmux"}
	case goos == "windows":
		return []string{"hc", "herdr", "tmux"}
	}
	return []string{"hc", "herdr", "tmux", "zellij"}
}

// availableMuxes are the backends start --mux X would accept here: the same
// check start runs for each (findHc for hc, preflight for the others), so
// the list never offers one start refuses. A Herdr or herdr-core that is
// installed but not running counts: the server starts either itself
// (herdr_autostart.go, hc_autostart.go). It prints and saves nothing.
func (c *cli) availableMuxes() []string {
	muxes := []string{}
	for _, mux := range osMuxes(c.goos, c.hostArch) {
		if c.preflight(mux) == nil {
			muxes = append(muxes, mux)
		}
	}
	return muxes
}

// detectMux picks the backend the first time, among those start would accept
// here (availableMuxes): a Herdr or herdr-core that runs, else the first
// installed one, in osMuxes' order. With several and a terminal it asks,
// that one being the default. With sign-in off, Herdr and herdr-core count
// only when o accepts exposing them (validateMux), so start --no-auth keeps
// running on tmux. The choice is saved; later starts keep it unless --mux is
// given. It only reads: --dry-run runs it too.
func (c *cli) detectMux(o startOptions) (string, error) {
	installed := c.availableMuxes()
	if len(installed) == 0 {
		return "", errors.New("no terminal backend found. " + c.muxInstallHint())
	}
	var muxes, left []string
	for _, mux := range installed {
		if validateMux(mux, o.noAuth, o.herdrNoAuth, o.hcNoAuth) == nil {
			muxes = append(muxes, mux)
		} else {
			left = append(left, mux)
		}
	}
	if len(muxes) == 0 {
		// The caller's check refuses it, naming the flag that accepts it.
		return installed[0], nil
	}
	muxes, running := c.runningFirst(muxes, o.hcEnv)
	if len(muxes) > 1 && c.interactive {
		lines := make([]string, len(muxes))
		for i, mux := range muxes {
			lines[i] = c.muxLine(mux)
			if running[mux] {
				lines[i] += " (running now)"
			}
		}
		return muxes[c.chooseDefault("Terminal backend (several are available):", lines)], nil
	}
	note := ""
	if len(left) > 0 {
		note = fmt.Sprintf("; %s left out, since sign-in is off", strings.Join(left, " and "))
	}
	if len(muxes) > 1 {
		note += fmt.Sprintf("; also here: %s; switch with: termote restart --mux %s", strings.Join(muxes[1:], ", "), muxes[1])
	}
	c.infof("Backend: %s%s", muxes[0], note)
	return muxes[0], nil
}

// runningFirst is muxes with those that run now before the others, and which
// do. One alone is not asked about.
func (c *cli) runningFirst(muxes []string, env hcEnv) ([]string, map[string]bool) {
	running := map[string]bool{}
	if len(muxes) < 2 {
		return muxes, running
	}
	var up, rest []string
	for _, mux := range muxes {
		if mux == "herdr" && c.herdrRunning() || mux == "hc" && c.hcRunning(env) {
			running[mux] = true
			up = append(up, mux)
		} else {
			rest = append(rest, mux)
		}
	}
	return append(up, rest...), running
}

// muxLine is mux in a list to choose from: its --mux value, then what it is.
func (c *cli) muxLine(mux string) string {
	switch mux {
	case "hc":
		return "hc - herdr-core, the terminals herdr-app shows"
	case "herdr":
		return "herdr - Herdr workspaces"
	case "zellij":
		return "zellij - Zellij sessions"
	}
	if c.goos == "windows" {
		return "tmux - psmux, tmux for Windows"
	}
	return "tmux - tmux sessions"
}

// muxInstallHint names the backends to install here, the preferred first.
func (c *cli) muxInstallHint() string {
	const hc, herdr = "herdr-core " + hcMinVersion + " or later (termote backend install hc, https://herdr.dev/core/)", "Herdr (termote backend install herdr, https://herdr.dev)"
	const psmux = "psmux (winget install psmux, https://github.com/psmux/psmux)"
	switch {
	case c.goos == "windows" && c.hostArch == "arm64":
		return "Install one: " + herdr + ", recommended, or " + psmux
	case c.goos == "windows":
		return "Install one: " + hc + ", recommended, " + herdr + " or " + psmux
	}
	return "Install one: " + hc + ", recommended, " + herdr + ", tmux (brew install tmux, or sudo apt install tmux) or Zellij 0.45 or later (brew install zellij, or https://zellij.dev/documentation/installation)"
}

// herdrReachable reports whether herdr's socket (named pipe on Windows)
// accepts a connection.
func herdrReachable() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, err := dialHerdr(ctx, herdrSocketPath())
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// herdrRunningVersion is the version herdr's server answers with, "" when none
// answers.
func herdrRunningVersion() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	p, err := (&herdrRPC{socket: herdrSocketPath()}).ping(ctx)
	if err != nil {
		return ""
	}
	return p.Version
}

// hcReachable reports whether a core answers for the session start would use.
// A socket another user serves is not one.
func (c *cli) hcReachable(saved hcEnv) bool {
	running, err := hcCoreRunning(context.Background(), hcChildEnv(c.shellHcEnv(saved)))
	return err == nil && running
}

// hcInstall is how to get hc, the herdr-core client.
const hcInstall = "install herdr-core " + hcMinVersion + " or later (termote backend install hc, https://herdr.dev/core/; its releases carry a checksum, no signature) or use --mux tmux"

// findHc finds hc in PATH as an absolute path, the one the service runs
// (never one found relative to the current directory), and checks its
// version.
func (c *cli) findHc() (string, error) {
	candidates, problem := c.hcPrograms()
	old, oldBin := "", ""
	for _, bin := range candidates {
		v := c.hcVersion(bin)
		switch {
		case v == "":
		case compareVersions(v, hcMinVersion) < 0:
			if old == "" {
				old, oldBin = v, bin
			}
		default:
			return bin, nil
		}
	}
	switch {
	case old != "":
		return "", fmt.Errorf("hc %s is too old; run: %s (Termote needs %s or later)", old, muxQuoteWords(c.goos, []string{oldBin, "update"}), hcMinVersion)
	case problem != nil:
		return "", problem
	case len(candidates) > 0:
		return "", errors.New("could not read the hc version; " + hcInstall)
	}
	return "", errors.New("hc not found in PATH; " + hcInstall)
}

// hcPrograms are the programs that may be herdr-core, PATH's first, and the
// problem with one that PATH does not name absolutely. hc's installer makes
// no hc link where another program has that name: herdr-core is its own.
func (c *cli) hcPrograms() (bins []string, problem error) {
	for _, name := range []string{"hc", "herdr-core"} {
		bin, err := c.run.LookPath(name)
		if errors.Is(err, exec.ErrDot) || (err == nil && !filepath.IsAbs(bin)) {
			problem = cmp.Or(problem, fmt.Errorf("%s was found at %s, not an absolute path; put the folder holding %s in PATH as an absolute path", name, bin, name))
		} else if err == nil {
			bins = append(bins, bin)
		}
	}
	for _, name := range []string{"hc", "herdr-core"} {
		if bin := c.backendSearch().find("hc", name); bin != "" && !slices.Contains(bins, bin) {
			bins = append(bins, bin)
		}
	}
	return bins, problem
}

// hcVersion is the version of the herdr-core at bin, "" when it is not one.
func (c *cli) hcVersion(bin string) string {
	out, err := c.run.Output("", nil, bin, "--version")
	// "hc 0.1.16", perhaps followed by more words
	if f := strings.Fields(string(out)); err == nil && len(f) >= 2 && f[0] == "hc" && validHcVersion(f[1]) {
		return f[1]
	}
	return ""
}

// backendSearch looks for backends as this command sees the machine.
func (c *cli) backendSearch() backendSearch {
	return backendSearch{goos: c.goos, home: c.home, getenv: c.getenv, brewPrefixes: c.brewPrefixes, writable: muxDirWritable}
}

// findBackend is the program of tmux, herdr or zellij: in PATH, else where
// an installer puts it. serve finds it the same way (addBackendToPath).
func (c *cli) findBackend(mux string) (string, error) {
	name := backendCommand(mux)
	bin, err := c.run.LookPath(name)
	if err == nil {
		return bin, nil
	}
	if !errors.Is(err, exec.ErrDot) {
		if bin := c.backendSearch().find(mux, name); bin != "" {
			return bin, nil
		}
	}
	return "", err
}

// shellHcEnv is the core the shell running start talks to: its HC_SESSION
// and HC_SOCKET, each kept as saved when the shell has none.
func (c *cli) shellHcEnv(saved hcEnv) hcEnv {
	if v := c.getenv("HC_SESSION"); v != "" {
		saved.Session = v
	}
	if v := c.getenv("HC_SOCKET"); v != "" {
		saved.Socket = v
	}
	return saved
}

// savedAgentDir is the Claude config dir (claude) or CODEX_HOME saved by
// an earlier start: a start from a shell without the variable (an agent's,
// a service's) keeps it rather than moving the directory read by default.
func savedAgentDir(saved *savedConfig, claude bool) string {
	switch {
	case saved == nil:
		return ""
	case claude:
		return saved.ClaudeConfigDir
	}
	return saved.CodexHome
}

// shellAgentDir is an agent directory variable of the shell running start
// (CLAUDE_CONFIG_DIR, CODEX_HOME), for plan limits: "" when unset, relative,
// or holding what the config cannot save.
func (c *cli) shellAgentDir(key string) string {
	v := c.getenv(key)
	if v == "" || !filepath.IsAbs(v) || strings.ContainsAny(v, "\"\n\r") {
		return ""
	}
	return filepath.Clean(v)
}

// preflight checks that the backend's command is installed.
func (c *cli) preflight(mux string) error {
	switch mux {
	case "hc":
		_, err := c.findHc()
		return err
	case "tmux":
		if _, err := c.findBackend("tmux"); err != nil {
			if c.goos == "windows" {
				return errors.New("psmux not found. Install it: winget install psmux (https://github.com/psmux/psmux)")
			}
			return errors.New("tmux not found. Install it: brew install tmux (macOS) or sudo apt install tmux (Debian/Ubuntu)")
		}
	case "herdr":
		if _, err := c.findBackend("herdr"); err != nil {
			return errors.New("herdr not found in PATH; install it (termote backend install herdr) or use --mux tmux")
		}
	case "zellij":
		const install = "install Zellij 0.45 or later (brew install zellij, or https://zellij.dev/documentation/installation) or use --mux tmux"
		bin, err := c.findBackend("zellij")
		if err != nil {
			return errors.New("zellij not found in PATH; " + install)
		}
		out, err := c.run.Output("", nil, bin, "--version")
		v, ok := parseZellijVersion(string(out))
		if err != nil || !ok {
			return errors.New("could not read the zellij version; " + install)
		}
		if !versionAtLeast(v, zellijMinVersion) {
			return fmt.Errorf("zellij %d.%d.%d is too old; %s", v[0], v[1], v[2], install)
		}
	}
	return nil
}

// startPlan is what the checks of start, and of restart with options,
// settled before anything stops: the options to save and run with, the
// password, and the server running now.
type startPlan struct {
	o     startOptions
	saved *savedConfig
	// auth is the password to run with (setupAuth).
	auth authResult
	// running are the supervisors with the server registered now.
	running []supervisor
	// prevTS, prevPort and prevNoWeb are the running server's (saved)
	// Tailscale name, port and web mode.
	prevTS    string
	prevPort  int
	prevNoWeb bool
	bind      string
	// devicesWillSignOut: every paired device (phones, the desktop app)
	// has to pair again, since their sign-in is bound to the username and
	// the password (device_store.go) and one of them changes.
	devicesWillSignOut bool
	// cmd is start or restart, and given the options its command line
	// named, for the audit line.
	cmd   string
	given map[string]bool
	// serverUp: a registered service runs the server now.
	serverUp bool
	// portMoved: the port was in use and moved from movedFrom to o.port.
	portMoved bool
	movedFrom int
}

// errNotSetUp is restart's refusal without a saved config or a service; the
// desktop app reads its words ("not set up yet") to run start instead.
var errNotSetUp = errors.New("Termote is not set up yet; run: termote start")

// serviceExeGone refuses a restart of a service whose registered binary no
// longer exists: a checkout or worktree whose dev shim ran start, removed
// since. The service manager cannot start it (systemd: 203/EXEC), so a
// restart would only wait for a server that never answers. start registers
// the binary that runs it instead; the refusal keeps the words of
// errNotSetUp, so the desktop app runs start too.
func (c *cli) serviceExeGone() error {
	reg, ok := c.installedSupervisor().(exeRegistrar)
	if !ok {
		return nil
	}
	exe, ok := reg.RegisteredExe()
	if !ok {
		return nil
	}
	if _, err := os.Stat(exe); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("Termote is not set up yet here: the service runs %s, which no longer exists (a checkout or worktree removed since?); register it again with: termote start", exe)
}

// planStart runs every check of start (restart: of restart with options)
// that comes before the running server stops: the user may be connected
// through it, so nothing that can fail is left for later. dryRun checks
// Tailscale without publishing anything; nothing else here writes.
func (c *cli) planStart(o startOptions, set map[string]bool, restart, dryRun bool) (*startPlan, error) {
	saved, err := c.loadConfig()
	if err != nil {
		return nil, fmt.Errorf("cannot read %s (%v); fix or delete it, then start again", c.configFile(), err)
	}
	if restart {
		if saved == nil || c.installedSupervisor() == nil {
			return nil, errNotSetUp
		}
		if err := c.serviceExeGone(); err != nil {
			return nil, err
		}
		if saved.passwordUnreadable() {
			// Saving again would drop the password that cannot be read.
			return nil, errors.New("the saved password cannot be read; change the options with: termote start <options> (it sets a new password)")
		}
	}
	mergeSaved(&o, set, saved)
	if o.passwordStdin && o.noAuth {
		return nil, errors.New("--password-stdin sets a password, but sign-in is off (--no-auth); turn it on with --no-auth=false")
	}
	if err := c.validateStart(&o); err != nil {
		return nil, err
	}
	if o.mux == "" {
		if o.mux, err = c.detectMux(o); err != nil {
			return nil, err
		}
	}
	if err := c.validateStart(&o); err != nil {
		return nil, err
	}
	// restart keeps the registered service, and its PATH: the backend it
	// already runs is not looked up in this caller's PATH (the desktop app
	// runs restart without the user's own); a new one is.
	switch {
	case restart && o.mux == saved.Mux:
		o.hcBin = saved.HcBin
		if o.mux == "hc" {
			o.hcEnv = c.shellHcEnv(o.hcEnv)
		}
	case o.mux == "hc":
		if o.hcBin, err = c.findHc(); err != nil {
			return nil, err
		}
		o.hcEnv = c.shellHcEnv(o.hcEnv)
	default:
		if err := c.preflight(o.mux); err != nil {
			return nil, err
		}
	}
	if err := c.startAllowPaths(o, saved); err != nil {
		return nil, err
	}
	p := &startPlan{o: o, saved: saved, prevPort: c.defaultPort(), bind: "127.0.0.1", cmd: "start", given: set}
	if restart {
		p.cmd = "restart"
	}
	if p.auth, err = c.setupAuth(o, nativeAuth(saved)); err != nil {
		return nil, err
	}
	if saved != nil {
		p.prevTS = saved.Tailscale
		p.prevNoWeb = saved.NoWeb
		if saved.Port != 0 {
			p.prevPort = saved.Port
		}
		// A password saved before hashes is hashed now, and the devices
		// paired with it sign out too: once, without a warning.
		p.devicesWillSignOut = !o.noAuth && (p.auth.newPass() || o.user != saved.authUser())
	}
	if o.lan {
		p.bind = "0.0.0.0"
	}
	for _, s := range c.supervisors() {
		if s.Installed() {
			p.running = append(p.running, s)
		}
	}
	// A port other than the running server's is checked now; the same port
	// only once that server is gone (a server with web off holds none). A
	// registered service that does not run holds nothing: whatever holds its
	// port is another program's. With web off nothing binds it.
	p.serverUp = c.serviceRunning(p.running)
	if !o.noWeb && (!p.serverUp || o.port != p.prevPort || p.prevNoWeb) {
		if err := c.movePortIfBusy(p); err != nil {
			return nil, err
		}
		o = p.o
	}
	// With sign-in on the CLI reaches the server over its local socket only,
	// so the server does not start without it.
	if !o.noAuth {
		if err := checkSocketPath(c.localSocketDir(), strconv.Itoa(o.port)); err != nil {
			return nil, fmt.Errorf("the CLI could not reach the server: %v%s", err, socketPathHint(err))
		}
	}
	if o.tailscale != "" {
		ownPort := 0
		if len(p.running) > 0 {
			ownPort = p.prevPort
		}
		check := c.setupTailscale
		if dryRun {
			check = c.checkTailscale
		}
		if err := check(o.tailscale, o.port, ownPort); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// serviceRunning reports that one of the registered supervisors runs the
// server now.
func (c *cli) serviceRunning(registered []supervisor) bool {
	for _, s := range registered {
		if running, _, err := s.Status(); err != nil || running {
			// Unknown counts as running: its port is checked once it stopped.
			return true
		}
	}
	return false
}

// startAgain starts the stopped server again as it ran, on port with the
// saved config (nothing new was saved), after cause stopped the command
// once the server was down, and says so with cause.
func (c *cli) startAgain(sup supervisor, port int, saved *savedConfig, cause error) error {
	if sup == nil {
		return cause
	}
	if err := sup.Start(); err != nil {
		return fmt.Errorf("%v; nothing was saved, and starting Termote again as before failed too: %v", cause, err)
	}
	// Any version: the registered service may run another install's.
	if err := c.waitForServer(port, "", serverStartWait, c.detachedExited); err != nil {
		return fmt.Errorf("%v; nothing was saved, and Termote was started again as before on port %d, but does not answer there (%v)", cause, port, err)
	}
	return fmt.Errorf("%v; nothing was saved, and Termote was started again as before on port %d", cause, port)
}

func (p *startPlan) portErr(err error) error {
	switch {
	case p.o.proxy.cloudflare != "":
		return fmt.Errorf("port %d is in use by another program (%v); it is not moved to a free one, since your Cloudflare Tunnel points at it: stop that program, or choose --port and point the tunnel there", p.o.port, err)
	case p.o.proxy.proxyHeader != "":
		return fmt.Errorf("port %d is in use by another program (%v); it is not moved to a free one, since the proxy you run points at it: stop that program, or choose --port and point the proxy there", p.o.port, err)
	}
	return fmt.Errorf("port %d is in use by another program (%v); stop it or choose --port", p.o.port, err)
}

// notContainerPort rules out the container's saved port for the native
// server: the CLI tells the two apart by their saved ports.
func notContainerPort(saved *savedConfig) func(int) bool {
	return func(port int) bool {
		return saved != nil && saved.Container != nil && saved.Container.Port == port
	}
}

// movePortIfBusy checks the plan's port, and when it is in use and may move
// (autoPortAllowed), moves it to a free one (pickPort), noting the port it
// had. A pinned port in use is refused as before.
func (c *cli) movePortIfBusy(p *startPlan) error {
	err := portFreeFunc(p.bind, p.o.port)
	if err == nil {
		return nil
	}
	if !autoPortAllowed(p.o.portPinned, p.o.proxy) {
		return p.portErr(err)
	}
	if err := otherUserHolds(p.o.port); err != nil {
		return err
	}
	port, err := pickPort(p.bind, p.o.port, c.defaultPort(), notContainerPort(p.saved))
	if err != nil {
		return err
	}
	if !p.portMoved {
		p.portMoved, p.movedFrom = true, p.o.port
	}
	p.o.port = port
	return nil
}

// stopAndSave stops the running server, waits until its port is free, and
// saves the plan's options; with a new password, the devices paired with
// the old one go.
func (c *cli) stopAndSave(p *startPlan) error {
	o, saved := p.o, p.saved
	// Stop what runs now, under any supervisor, so the port is free and a
	// registration left from another one (detached before systemd was
	// enabled) does not linger.
	for _, s := range p.running {
		if err := s.Stop(); err != nil {
			c.warnf("Could not stop the server (%s): %v", s.Name(), err)
		}
	}
	if p.serverUp {
		if err := c.waitStopped(p.prevPort, p.prevNoWeb, serverStopWait); err != nil {
			// The server is gone but its port still answers: another program
			// took it (or held it while the service was stopped). The same
			// port then moves below when it may; anything else fails here.
			_, alive := c.serverProcess()
			if alive || p.prevNoWeb || o.noWeb || o.port != p.prevPort || !autoPortAllowed(o.portPinned, o.proxy) {
				return err
			}
		}
		if !o.noWeb && !p.prevNoWeb && o.port == p.prevPort {
			// The server is stopped already: a port that moves now is
			// published on Tailscale again here.
			// A failure here leaves nothing saved: the server starts again as
			// it ran.
			err := c.movePortIfBusy(p)
			if err == nil && p.o.port != o.port && o.tailscale != "" {
				err = c.setupTailscale(o.tailscale, p.o.port, o.port)
			}
			if err != nil {
				return c.startAgain(c.installedSupervisor(), p.prevPort, saved, err)
			}
			o = p.o
		}
	}
	if p.portMoved {
		c.infof("%s", portMoveNote(p.movedFrom, o.port))
	}
	if p.prevTS != "" && p.prevTS != o.tailscale {
		c.removeTailscale(p.prevTS, p.prevPort)
	}
	if err := c.saveConfig(savedConfig{
		LAN:               o.lan,
		NoAuth:            o.noAuth,
		NoWeb:             o.noWeb,
		Port:              o.port,
		PortPinned:        o.portPinned,
		Tailscale:         o.tailscale,
		Cloudflare:        o.proxy.cloudflare,
		ProxyClientHeader: o.proxy.proxyHeader,
		Mux:               o.mux,
		AllowHosts:        o.allowHosts,
		AllowLocalUsers:   o.allowLocalUsers,
		AllowPaths:        o.allowPaths,
		HerdrAllowNoAuth:  o.herdrNoAuth,
		HcAllowNoAuth:     o.hcNoAuth,
		HcBin:             o.hcBin,
		HcEnv:             o.hcEnv,
		ClaudeConfigDir:   cmp.Or(c.shellAgentDir("CLAUDE_CONFIG_DIR"), savedAgentDir(saved, true)),
		CodexHome:         cmp.Or(c.shellAgentDir("CODEX_HOME"), savedAgentDir(saved, false)),
		User:              o.user,
		PasswordHash:      p.auth.hash,
		legacyPassword:    p.auth.legacy,
		Container:         c.savedContainer(saved),
	}); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	c.auditToServerLog(c.startOptionsAudit(p.cmd, saved, o, p.given, p.devicesWillSignOut, p.movedFrom))
	// Only what the user typed: a program passes --lan too (the desktop app,
	// restoring the options it saved), on whatever network it runs. Both ends
	// are a terminal then: a script may keep one of them.
	if o.lan && (o.trustNetwork || p.given["lan"] && c.interactive && c.outTTY) {
		c.trustNetworkNow(p.cmd)
	}
	if o.fresh {
		// A new password takes back the consent to read the agents'
		// logins: whoever had the old one gave it.
		c.revokePlanLimits()
	}
	if p.auth.newPass() {
		c.pruneDevices(o.user, hashVerifier(p.auth.hash).genSecret())
	}
	return nil
}

// reportStarted says how the started server is reached.
func (c *cli) reportStarted(p *startPlan, sup supervisor) {
	o, saved := p.o, p.saved
	if !sup.AutoStart() {
		c.warnf("No service manager found: the server will not start again after a reboot or crash; run 'termote start' then")
	}
	c.lanLingerWarning(o.lan, o.port, sup)
	c.showAccessInfo(o, p.auth)
	if o.noWeb && saved != nil && !p.prevNoWeb {
		c.infof("Port %d is off now: stop any tunnel or reverse proxy you run that points at it (cloudflared, ngrok, a web server)", o.port)
	}
	if o.proxy.cloudflare != "" {
		c.reportCloudflareAccess(o.proxy.cloudflare)
	}
	c.showLocalUsers(o)
	if saved != nil && saved.Container != nil && o.user != saved.authUser() {
		c.infof("The container shares this username; it takes it at its next 'termote container up'")
	}
	c.warnSharedPassword(saved)
}

func (c *cli) cmdStart(args []string) error {
	o, set, err := c.parseOptionArgs("start", args)
	if err != nil {
		return err
	}
	if o.dryRun {
		return c.dryRunStart(o, set, false)
	}
	unlock, err := c.holdLifecycleLock()
	if err != nil {
		return err
	}
	defer unlock()
	p, err := c.planStart(o, set, false, false)
	if err != nil {
		return err
	}
	c.heading("Termote Start")
	if err := c.stopAndSave(p); err != nil {
		return err
	}
	sup, err := c.registerService()
	if err != nil {
		return err
	}
	mark := c.logMark()
	if err := sup.Start(); err != nil {
		return err
	}
	if err := c.waitStarted(p.o.port, c.version, serverStartWait, c.detachedExited); err != nil {
		return c.startFailure(err, sup, mark)
	}
	c.infof("Server running under %s (backend: %s)", sup.Name(), p.o.mux)
	c.refreshSkillsOnStart()
	c.reportStarted(p, sup)
	return nil
}

// restartWithOptions is restart given options of start: the same checks and
// the same saved config as start, then the registered service starts again
// without being registered again, so it keeps the environment (PATH) of the
// shell that ran start.
func (c *cli) restartWithOptions(o startOptions, set map[string]bool) error {
	unlock, err := c.holdLifecycleLock()
	if err != nil {
		return err
	}
	defer unlock()
	p, err := c.planStart(o, set, true, false)
	if err != nil {
		return err
	}
	sup := c.installedSupervisor()
	c.heading("Termote Restart")
	if err := c.stopAndSave(p); err != nil {
		return err
	}
	mark := c.logMark()
	if err := sup.Start(); err != nil {
		return err
	}
	if err := c.waitStarted(p.o.port, c.restartVersion(), serverStartWait, c.detachedExited); err != nil {
		return c.startFailure(err, sup, mark)
	}
	c.infof("Termote restarted (%s, backend: %s)", sup.Name(), p.o.mux)
	c.refreshSkillsOnStart()
	c.reportStarted(p, sup)
	return nil
}

// dryRunResult is what start --dry-run and restart --dry-run print: the
// options the command would run with, never a password or a secret.
type dryRunResult struct {
	Command string `json:"command"`
	User    string `json:"user"`
	Port    int    `json:"port"`
	// PortMoved: port is in use, so the command would use port instead of
	// PreviousPort. The port of a server that runs now is not checked (it
	// is free only once that server stops), so it never moves here.
	PortMoved          bool     `json:"portMoved"`
	PreviousPort       int      `json:"previousPort,omitempty"`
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
	// AvailableMuxes are the backends --mux would accept on this machine
	// (availableMuxes), for the desktop app's first start and its Settings.
	AvailableMuxes []string `json:"availableMuxes"`
	// SupportsTrustNetwork: this Termote takes --trust-network.
	SupportsTrustNetwork bool `json:"supportsTrustNetwork"`
	// Warnings are what the checks warned about, without the mark.
	Warnings []string `json:"warnings"`
}

// dryRunStart runs the checks of start (restart: of restart with options)
// up to where the running server would stop, and prints what it would run
// with. It saves nothing, touches no service, asks nothing and publishes
// nothing on Tailscale; a refusal exits as the command would.
func (c *cli) dryRunStart(o startOptions, set map[string]bool, restart bool) error {
	out, interactive := c.out, c.interactive
	var notes bytes.Buffer
	// What the checks print goes aside: stdout carries only the answer.
	c.out, c.interactive = &notes, false
	p, err := c.planStart(o, set, restart, true)
	c.out, c.interactive = out, interactive
	if err != nil {
		return err
	}
	r := dryRunResult{
		Command:              "start",
		User:                 p.o.user,
		Port:                 p.o.port,
		PortMoved:            p.portMoved,
		PreviousPort:         p.movedFrom,
		Web:                  !p.o.noWeb,
		LAN:                  p.o.lan,
		NoAuth:               p.o.noAuth,
		Mux:                  p.o.mux,
		Tailscale:            p.o.tailscale,
		Cloudflare:           p.o.proxy.cloudflare,
		ProxyClientHeader:    p.o.proxy.proxyHeader,
		AllowHosts:           nonNil(p.o.allowHosts),
		AllowPaths:           nonNil(p.o.allowPaths),
		AllowLocalUsers:      nonNil(p.o.allowLocalUsers),
		AllowHerdrNoAuth:     p.o.herdrNoAuth,
		AllowHcNoAuth:        p.o.hcNoAuth,
		HasSavedConfig:       p.saved != nil,
		HasService:           len(p.running) > 0,
		DevicesWillSignOut:   p.devicesWillSignOut,
		AvailableMuxes:       c.availableMuxes(),
		SupportsTrustNetwork: true,
		Warnings:             warnLines(notes.String()),
	}
	if restart {
		r.Command = "restart"
	}
	if o.jsonOut {
		b, err := json.Marshal(r)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.out, "%s\n", b)
		return nil
	}
	c.infof("Every check of %s passed; nothing was changed. It would run with:", r.Command)
	fmt.Fprintf(c.out, "  Port: %d (web %s, LAN %s)\n  Backend: %s\n  Backends available: %s\n  User: %s (auth %s)\n", r.Port, onOff(r.Web), onOff(r.LAN), r.Mux, strings.Join(r.AvailableMuxes, ", "), r.User, onOff(!r.NoAuth))
	if r.PortMoved {
		c.infof("%s", portMoveNote(r.PreviousPort, r.Port))
	}
	for _, w := range r.Warnings {
		c.warnf("%s", w)
	}
	if r.DevicesWillSignOut {
		c.warnf("Every paired device would have to pair again (the username or the password changes)")
	}
	return nil
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// warnLines are the [WARN] lines of out, without the mark and colors.
func warnLines(out string) []string {
	lines := []string{}
	for line := range strings.SplitSeq(stripANSI(out), "\n") {
		if w, ok := strings.CutPrefix(strings.TrimSpace(line), "[WARN] "); ok && w != "" {
			lines = append(lines, w)
		}
	}
	return lines
}

// nonNil is s, or an empty list for nil (JSON [] rather than null).
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// registerService installs the server with the preferred supervisor and
// removes any other registration. A Scheduled Task refused by policy falls
// back to the Startup folder.
func (c *cli) registerService() (supervisor, error) {
	exe := c.stableExe()
	env := c.serviceEnv()
	// systemd and launchd open the log themselves, before serve runs.
	if err := c.ensureStateDir(); err != nil {
		return nil, err
	}
	// Every install of this user shares one registration (the systemd unit,
	// the launchd plist, the Windows task): start takes it from another
	// binary, and says so. Read before Install rewrites it.
	previous := c.registeredOtherExe(exe)
	sup := c.preferredSupervisor()
	if err := sup.Install(exe, env); err != nil {
		if _, ok := sup.(*taskSupervisor); !ok {
			return nil, fmt.Errorf("register with %s: %w", sup.Name(), err)
		}
		c.warnf("Could not create the Scheduled Task (%v); using the Startup folder instead (no restart after a crash)", err)
		sup = &startupSupervisor{c: c}
		if err := sup.Install(exe, env); err != nil {
			return nil, err
		}
	}
	for _, s := range c.supervisors() {
		if s.Name() != sup.Name() && s.Installed() {
			if err := s.Uninstall(); err != nil {
				c.warnf("Could not remove the old %s registration: %v", s.Name(), err)
			}
		}
	}
	if previous != "" {
		c.warnf("The service ran %s, another install; it runs this install (%s) from now on", previous, exe)
	}
	return sup, nil
}

// restartVersion is the version a restart waits for: this binary's, or any
// when the registered service runs another binary (a checkout's dev shim
// registered it, or another install did). restart never registers the
// service again, so that binary answers with its own version.
func (c *cli) restartVersion() string {
	if c.registeredOtherExe(c.stableExe()) != "" {
		return ""
	}
	return c.version
}

// registeredOtherExe is the binary the current registration runs when it is
// not exe, or "" (none, the same file, or unreadable: never an error).
func (c *cli) registeredOtherExe(exe string) string {
	if sup, ok := c.installedSupervisor().(exeRegistrar); ok {
		if other, ok := sup.RegisteredExe(); ok && !sameFile(other, exe) {
			return other
		}
	}
	return ""
}

// authSide is the saved password of one server, the native one or the
// container, as setupAuth reads it. Each has its own: code running in the
// container could sign in to the native server with the native password.
type authSide struct {
	container bool
	// hash is the saved password's hash; legacy the password of a config
	// saved before hashes, until it is saved again.
	hash, legacy string
	unreadable   bool
	// otherHash and otherLegacy are the other server's, which this one
	// never takes.
	otherHash, otherLegacy string
}

// isOther reports whether p is the other server's saved password.
func (a authSide) isOther(p string) bool {
	if a.otherHash != "" {
		return verifyPassword(a.otherHash, p)
	}
	return a.otherLegacy != "" && p == a.otherLegacy
}

// nativeAuth is the native server's side of saved.
func nativeAuth(saved *savedConfig) authSide {
	if saved == nil {
		return authSide{}
	}
	a := authSide{hash: saved.PasswordHash, legacy: saved.legacyPassword, unreadable: saved.PasswordUnreadable}
	if cc := saved.Container; cc != nil {
		a.otherHash, a.otherLegacy = cc.PasswordHash, cc.legacyPassword
	}
	return a
}

// containerAuth is the container's side of saved.
func containerAuth(saved *savedConfig) authSide {
	a := authSide{container: true}
	if saved == nil {
		return a
	}
	a.otherHash, a.otherLegacy = saved.PasswordHash, saved.legacyPassword
	if cc := saved.Container; cc != nil {
		a.hash, a.legacy, a.unreadable = cc.PasswordHash, cc.legacyPassword, cc.PasswordUnreadable
	}
	return a
}

// sharesNativePassword reports whether saved holds a container with sign-in
// on but no password of its own while the native server has one: one that an
// older version (2.33.0 or earlier) started, with the native server's password,
// and that no container up has run since. Read from the saved config alone: the
// container may have been taken down since.
func sharesNativePassword(saved *savedConfig) bool {
	if !saved.hasPassword() {
		return false
	}
	cc := saved.Container
	return cc != nil && !cc.NoAuth && !cc.hasPassword() && !cc.PasswordUnreadable
}

// warnSharedPassword warns, while sharesNativePassword, how to give the
// container its own password and the native server a new one. It never names
// either password.
func (c *cli) warnSharedPassword(saved *savedConfig) {
	if sharesNativePassword(saved) {
		c.warnf("The saved container was started by an older Termote with the native server's password and may still run with it: give the container its own with 'termote container up', then change the native server's with 'termote start --fresh'")
	}
}

// freshCommand is the command that sets a new password on the container or
// the native server.
func freshCommand(container bool) string {
	if container {
		return "termote container up --fresh"
	}
	return "termote start --fresh"
}

// authResult is the password a server runs with, as setupAuth settles it.
// The password itself is known only when it is new (pass), and is never
// saved: hash is.
type authResult struct {
	// pass is a new password, "" when the saved one is kept or sign-in is
	// off.
	pass string
	// hash is the password's hash: the new one's, or the saved one's;
	// "" with sign-in off, when the saved one is kept as it is.
	hash string
	// legacy is the saved password of a config saved before hashes, kept as
	// it is while sign-in is off (saveConfig hashes it).
	legacy string
	// fromStdin: pass was read with --password-stdin, never printed back.
	fromStdin bool
}

// newPass reports whether the server gets a new password.
func (a authResult) newPass() bool { return a.pass != "" }

// setupAuth settles the password one side runs with: with sign-in off, the
// saved one is kept as it is (for when it is turned on again); else the saved
// one unless --fresh, or a new one, read with --password-stdin, typed at the
// terminal or generated. A password saved before hashes is hashed here.
func (c *cli) setupAuth(o startOptions, side authSide) (authResult, error) {
	if o.noAuth {
		return authResult{hash: side.hash, legacy: side.legacy}, nil
	}
	whose, fresh := "", freshCommand(side.container)
	if side.container {
		whose = "container "
	}
	if !o.fresh {
		switch {
		case side.hash != "":
			return authResult{hash: side.hash}, nil
		case side.legacy != "":
			h, err := hashPassword(side.legacy)
			return authResult{hash: h}, err
		case side.unreadable:
			c.warnf("Saved %spassword cannot be used (an edited hash, or %s missing or changed); setting a new one", whose, c.secretFile())
		}
	}
	p, stdin, err := c.newPassword(o, side, whose, fresh)
	if err != nil {
		return authResult{}, err
	}
	h, err := hashPassword(p)
	if err != nil {
		return authResult{}, err
	}
	return authResult{pass: p, hash: h, fromStdin: stdin}, nil
}

// newPassword is a new password for side: --password-stdin's, one typed at
// the terminal, or a generated one; never the other server's.
func (c *cli) newPassword(o startOptions, side authSide, whose, fresh string) (p string, stdin bool, err error) {
	if o.passwordStdin && !o.dryRun {
		p, err := c.readStdinPassword()
		if err != nil {
			return "", false, err
		}
		if side.isOther(p) {
			return "", false, errors.New("that is the other server's password (native and container each have their own): choose another")
		}
		return p, true, nil
	}
	if c.interactive {
		fmt.Fprintf(c.out, "Enter the %spassword for admin (Enter = auto-generate): ", whose)
		p, err := c.readPassword()
		switch {
		case err != nil || p == "":
		case side.isOther(p):
			// One password for both would let code in the container sign
			// in to the native server.
			c.warnf("That is the other server's password (native and container each have their own); using a generated one (set another with: %s)", fresh)
		default:
			return p, false, nil
		}
	}
	// A generated password is never the other one: 62^12 to one.
	p, err = generatePassword()
	return p, false, err
}

// The length a password read with --password-stdin may have: at least
// stdinPasswordMin characters, at most stdinPasswordMax bytes.
const (
	stdinPasswordMin = 8
	stdinPasswordMax = 256
)

// readStdinPassword reads --password-stdin's password: the first line of
// stdin, without its line ending. It reads at most stdinPasswordMax bytes
// and the line ending (CRLF), refusing a longer line as soon as it is seen,
// so a producer that never ends the line cannot hold the lifecycle lock
// while its input grows. It refuses an empty one, one shorter than
// stdinPasswordMin, and one holding a control character. The password itself
// never goes into the error.
func (c *cli) readStdinPassword() (string, error) {
	var line []byte
	for {
		b, err := c.in.ReadByte()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("--password-stdin: cannot read stdin: %w", err)
		}
		if b == '\n' {
			break
		}
		if len(line) == stdinPasswordMax+1 {
			return "", fmt.Errorf("--password-stdin: the password is longer than %d bytes", stdinPasswordMax)
		}
		line = append(line, b)
	}
	p := strings.TrimSuffix(string(line), "\r")
	return p, checkNewPassword(p)
}

// checkNewPassword is the rule of a password the user chose without a
// terminal (--password-stdin).
func checkNewPassword(p string) error {
	switch {
	case p == "":
		return errors.New("--password-stdin: no password on stdin")
	case utf8.RuneCountInString(p) < stdinPasswordMin:
		return fmt.Errorf("--password-stdin: the password is shorter than %d characters", stdinPasswordMin)
	case len(p) > stdinPasswordMax:
		return fmt.Errorf("--password-stdin: the password is longer than %d bytes", stdinPasswordMax)
	case !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl):
		return errors.New("--password-stdin: the password holds a control character")
	}
	return nil
}

// serverHealth is /api/mux/health.
type serverHealth struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Backend string `json:"backend"`
	PID     int    `json:"pid"`
	// Devices: pairing works (nil without sign-in, or an older server).
	Devices *bool `json:"devices"`
	// InstanceID: the server's instance id ("" from an older server).
	InstanceID string `json:"instanceId"`
	// Starting: degraded, but the backend's own server is being started or
	// may be (never from an older server).
	Starting bool `json:"starting"`
}

// How the CLI reached the server.
const (
	transportSocket = "socket" // the local socket
	transportTCP    = "tcp"    // 127.0.0.1:port, without a password
)

// fetchHealthTCP asks the server on port for its health over TCP, without a
// password (see tcpRequest): it tells a stopped server from one whose local
// socket did not answer.
func fetchHealthTCP(port int) (serverHealth, int) {
	resp, code := checkedRequest(port, http.MethodGet, "/api/mux/health", nil)
	return decodeHealth(resp, code), code
}

// fetchHealth asks the native server on port for its health, over the local
// socket when it can (see localRequest).
func (c *cli) fetchHealth(port int) (serverHealth, int) {
	h, code, _ := c.fetchHealthVia(port)
	return h, code
}

// fetchHealthVia is fetchHealth that also says how the server was reached
// (transportSocket or transportTCP).
func (c *cli) fetchHealthVia(port int) (serverHealth, int, string) {
	resp, code, via := c.localRequest(port, http.MethodGet, "/api/mux/health", nil)
	return decodeHealth(resp, code), code, via
}

// decodeHealth reads a health answer and closes it (resp nil: none).
func decodeHealth(resp *http.Response, code int) serverHealth {
	var h serverHealth
	if resp == nil {
		return h
	}
	defer resp.Body.Close()
	if code == http.StatusOK {
		json.NewDecoder(resp.Body).Decode(&h)
	}
	return h
}

// localRequest sends method path to the native server on port: over its
// local socket when one answers and its server end belongs to this user or
// root, else over TCP without a password (tcpRequest), which reaches a
// server without sign-in. via says which; with web off (socketOnly) there is
// no TCP fallback, and code is 0 when the socket did not answer. A write
// that may have reached the server over the socket is never sent again over
// TCP: code is socketNoAnswer then. The CLI sends no password anywhere: the
// server keeps only its hash, and with sign-in on it does not run without
// its local socket.
func (c *cli) localRequest(port int, method, path string, body []byte) (resp *http.Response, code int, via string) {
	switch resp, out := c.socketRequest(port, method, path, body); out {
	case socketAnswered:
		return resp, resp.StatusCode, transportSocket
	case socketMaybeSent:
		return nil, socketNoAnswer, transportSocket
	}
	// With web off nothing of the server listens on TCP: whatever answers
	// there is not it.
	if c.socketOnly(port) {
		return nil, 0, transportSocket
	}
	resp, code = tcpRequest(port, method, path, body)
	return resp, code, transportTCP
}

// tcpRequest sends method path to 127.0.0.1:port without a password, to a
// trusted listener only (checkedRequest). A server that asks for one gives
// healthNoSocket: it runs with sign-in on, and its local socket did not
// answer.
func tcpRequest(port int, method, path string, body []byte) (resp *http.Response, code int) {
	resp, code = checkedRequest(port, method, path, body)
	if code == http.StatusUnauthorized {
		resp.Body.Close()
		resp, code = nil, healthNoSocket
	}
	return resp, code
}

// healthNoSocket is tcpRequest's code when the server asks for a password
// over TCP: its local socket did not answer.
const healthNoSocket = -4

// noSocketMsg explains healthNoSocket.
const noSocketMsg = "the server runs with sign-in on, but did not answer over its local socket, and the CLI sends no password; see: termote logs"

// socketOutcome is how a request over the local socket went.
type socketOutcome int

const (
	// socketUnused: nothing reached the server (no socket, its server end
	// not trusted, or a read that failed and can be sent again); the
	// caller may use TCP.
	socketUnused socketOutcome = iota
	// socketAnswered: the server answered.
	socketAnswered
	// socketMaybeSent: a write was sent but no answer came; the server
	// may have applied it, so it must not be sent again.
	socketMaybeSent
)

// socketNoAnswer is localRequest's code for socketMaybeSent.
const socketNoAnswer = -3

// socketNoAnswerMsg explains socketNoAnswer.
const socketNoAnswerMsg = "the server did not answer over the local socket; the change may have been made (check, then try again)"

// socketRequest sends method path over the local socket for port.
func (c *cli) socketRequest(port int, method, path string, body []byte) (*http.Response, socketOutcome) {
	return c.socketRequestWithin(port, method, path, body, 2*time.Second)
}

// socketRequestWithin is socketRequest giving the whole request, answer
// included, up to timeout: an agent write can take minutes.
func (c *cli) socketRequestWithin(port int, method, path string, body []byte, timeout time.Duration) (*http.Response, socketOutcome) {
	return c.socketRequestUntil(context.Background(), port, method, path, body, timeout)
}

// socketRequestUntil is socketRequestWithin given up once ctx is done.
func (c *cli) socketRequestUntil(ctx context.Context, port int, method, path string, body []byte, timeout time.Duration) (*http.Response, socketOutcome) {
	conn, err := dialLocalServer(c.localSocketDir(), port)
	if err != nil {
		return nil, socketUnused
	}
	var used atomic.Bool
	tr := &http.Transport{DisableKeepAlives: true,
		// The connection already checked, once: never a new one.
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			if used.Swap(true) {
				return nil, errors.New("local socket connection already used")
			}
			return conn, nil
		}}
	defer func() {
		if !used.Load() {
			conn.Close()
		}
	}()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+localSocketHost+path, rd)
	if err != nil {
		return nil, socketUnused
	}
	if body != nil || isWriteMethod(method) {
		req.Header.Set("Content-Type", "application/json")
	}
	// Any byte written may be the whole request: the server can act on it.
	var wrote atomic.Bool
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		WroteHeaders: func() { wrote.Store(true) },
	}))
	client := &http.Client{Timeout: timeout, Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	switch {
	case err == nil:
		return resp, socketAnswered
	case wrote.Load() && isWriteMethod(method):
		return nil, socketMaybeSent
	}
	return nil, socketUnused
}

// checkedRequest sends method path to the server on 127.0.0.1:port, with
// body as JSON when not nil, and no password. code is the HTTP status (0 when
// nothing answers) and resp, whose body the caller closes, is nil without an
// answer. An answer is believed only from a listener of the current user (or
// root); otherwise code is healthUntrusted or healthUnverified. The owner is
// checked once the connection is made, and the request goes over that
// connection.
func checkedRequest(port int, method, path string, body []byte) (resp *http.Response, code int) {
	var refused atomic.Int32
	tr := &http.Transport{DisableKeepAlives: true}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		if code := untrustedConn(port, conn); code != 0 {
			conn.Close()
			refused.Store(int32(code))
			return nil, errors.New(untrustedListenerMsg)
		}
		return conn, nil
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", port, path), rd)
	if err != nil {
		return nil, 0
	}
	// writeGuard takes a write only as JSON, a body or not (DELETE).
	if body != nil || isWriteMethod(method) {
		req.Header.Set("Content-Type", "application/json")
	}
	// A redirect is never followed: it would send the request again, as a
	// GET.
	client := &http.Client{Timeout: 2 * time.Second, Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err = client.Do(req)
	if err != nil {
		return nil, int(refused.Load())
	}
	return resp, resp.StatusCode
}

// degradedGrace is how long a server answering "degraded" (its backend, such
// as a Herdr not started yet, does not answer) gets to turn ok before it is
// taken as running anyway.
var degradedGrace = 3 * time.Second

// backendStartWait bounds how long start and restart wait for the backend the
// server starts for them: longer than either starter takes to give up
// (hcStartWait, herdrStartWait).
var backendStartWait = 40 * time.Second

// degradedBackendMsg is the warning for a server whose backend does not
// answer: Termote starts herdr and herdr-core itself once a page opens.
func degradedBackendMsg(backend string) string {
	if backend == "herdr" {
		return "The server runs, but herdr does not answer yet; Termote starts it when you open the page (see: termote logs)"
	}
	if backend == "hc" {
		return "The server runs, but herdr-core does not answer yet; Termote starts it when you open the page (see: termote logs)"
	}
	return fmt.Sprintf("The server runs, but its %s backend does not answer yet; it connects once that runs (see: termote logs)", backend)
}

// backendNotStartedMsg is the warning when the backend start asked for did
// not come up.
func backendNotStartedMsg(backend string) string {
	name := backend
	if backend == "hc" {
		name = "herdr-core"
	}
	return fmt.Sprintf("The server runs, but %s could not be started; Termote tries again when you open the page (see: termote logs)", name)
}

// warnDegraded warns once that the server runs without its backend; asked:
// it was asked to start it.
func (c *cli) warnDegraded(backend string, asked bool) {
	if c.degradedWarned {
		return
	}
	c.degradedWarned = true
	if asked {
		c.warnf("%s", backendNotStartedMsg(backend))
		return
	}
	c.warnf("%s", degradedBackendMsg(backend))
}

// askBackendStart asks the server on port to start its backend now, and says
// so. False when it was not asked: a backend whose server is not Termote's to
// start, or a server from before the route.
func (c *cli) askBackendStart(port int, backend string) bool {
	name := map[string]string{"herdr": "herdr", "hc": "herdr-core"}[backend]
	if name == "" {
		return false
	}
	// Over the local socket only: the route is nowhere else.
	resp, out := c.socketRequestWithin(port, http.MethodPost, backendStartRoute, nil, muxTimeout+2*time.Second)
	if out != socketAnswered {
		return out == socketMaybeSent
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	c.infof("Starting %s...", name)
	return true
}

// waitForServer waits until the health endpoint reports ok for version (any
// version when empty), the process exits (exited closes) or the timeout
// passes. A server of that version still degraded degradedGrace (at most
// half the timeout) after it first said so runs: it connects to its backend
// once that answers, so this warns instead of failing.
func (c *cli) waitForServer(port int, version string, timeout time.Duration, exited <-chan struct{}) error {
	return c.waitServer(port, version, timeout, exited, false)
}

// waitStarted is waitForServer for start and restart, which the user asked
// for: once the server answers, it is asked to start a stopped Herdr or
// herdr-core (backend_start.go), and gets up to backendStartWait more for it.
// A backend that does not start is a warning: the server runs.
func (c *cli) waitStarted(port int, version string, timeout time.Duration, exited <-chan struct{}) error {
	return c.waitServer(port, version, timeout, exited, true)
}

func (c *cli) waitServer(port int, version string, timeout time.Duration, exited <-chan struct{}, startBackend bool) error {
	deadline := time.Now().Add(timeout)
	last := "no answer"
	grace := min(degradedGrace, timeout/2)
	var degradedSince time.Time
	asked, backend := false, ""
	degraded := false // what the last poll found
	for time.Now().Before(deadline) {
		h, code := c.fetchHealth(port)
		answered := code == http.StatusOK && (version == "" || h.Version == version)
		degraded = answered && h.Status == "degraded"
		switch {
		case answered && h.Status == "ok":
			return nil
		case degraded:
			if degradedSince.IsZero() {
				degradedSince = time.Now()
				if startBackend && c.askBackendStart(port, h.Backend) {
					asked, backend = true, h.Backend
					timeout = backendStartWait
					deadline = time.Now().Add(timeout)
				}
			}
			if asked && h.Starting {
				// Still on its way: the grace counts from when it is not.
				degradedSince = time.Now()
			}
			if time.Since(degradedSince) >= grace {
				c.warnDegraded(h.Backend, asked)
				return nil
			}
			last = fmt.Sprintf("HTTP %d, status %q", code, h.Status)
		case code == http.StatusOK && h.Status == "ok":
			last = fmt.Sprintf("version %s answers, expected %s", h.Version, version)
		case code == healthUntrusted:
			last = untrustedListenerMsg
		case code == healthUnverified:
			last = unverifiedListenerMsg
		case code == healthNoSocket:
			last = noSocketMsg
		case code != 0:
			last = fmt.Sprintf("HTTP %d, status %q", code, h.Status)
		case asked:
			last = "it stopped answering"
		}
		select {
		case <-exited:
			return errors.New("the server exited right after starting")
		case <-time.After(200 * time.Millisecond):
		}
	}
	if asked && degraded {
		// The server still answers; only its backend did not come up in time.
		c.warnDegraded(backend, true)
		return nil
	}
	return fmt.Errorf("the server did not become healthy within %s (%s)", timeout, last)
}

func (c *cli) cmdStop(args []string) error {
	if pos, err := parseArgs(c.newFlagSet("stop"), args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError("stop takes no arguments (the container has its own: termote container down)")
	}
	unlock, err := c.holdLifecycleLock()
	if err != nil {
		return err
	}
	defer unlock()
	saved, _ := c.loadConfig()
	sup := c.installedSupervisor()
	if sup == nil {
		c.infof("Termote is not running")
		return nil
	}
	if err := sup.Stop(); err != nil {
		return err
	}
	if err := c.waitStopped(c.savedPort(saved), saved.webOff(), serverStopWait); err != nil {
		return err
	}
	if saved != nil {
		c.removeTailscale(saved.Tailscale, c.savedPort(saved))
	}
	if sup.AutoStart() {
		c.infof("Termote stopped (%s). It starts again at the next login; 'termote uninstall' removes it.", sup.Name())
	} else {
		c.infof("Termote stopped")
	}
	return nil
}

// cmdRestart stops the registered service and starts it again with the
// saved options. Given options of start, it saves them
// first after the same checks as start (restartWithOptions); --web[=false]
// alone changes only the saved web mode. Unlike start, it never registers
// the service again, so the service keeps the environment (PATH) of the
// shell that ran start, and the backend it runs is not looked up in this
// caller's PATH (the desktop app runs it from a login shell, or wsl.exe,
// without the user's PATH). --dry-run [--json] only checks.
func (c *cli) cmdRestart(args []string) error {
	if pos, err := parseArgs(c.newFlagSet("restart"), args); err == nil && len(pos) > 0 {
		return usageError("restart takes no arguments (the container has its own: termote container down)")
	}
	o, set, err := c.parseOptionArgs("restart", args)
	if err != nil {
		return err
	}
	if o.dryRun {
		return c.dryRunStart(o, set, true)
	}
	for name := range set {
		if name != "web" {
			return c.restartWithOptions(o, set)
		}
	}
	web, setWeb := !o.noWeb, set["web"]
	unlock, err := c.holdLifecycleLock()
	if err != nil {
		return err
	}
	defer unlock()
	saved, err := c.loadConfig()
	if err != nil {
		return err
	}
	sup := c.installedSupervisor()
	if saved == nil || sup == nil {
		return errNotSetUp
	}
	if err := c.serviceExeGone(); err != nil {
		return err
	}
	if saved.Mux == "zellij" && c.goos == "windows" {
		return errZellijWindows
	}
	port := c.savedPort(saved)
	wasOff := saved.webOff()
	if setWeb && saved.passwordUnreadable() {
		// Saving again would drop the password that cannot be read.
		return errors.New("the saved password cannot be read; change web access with: termote start --web or --web=false")
	}
	if setWeb && !web {
		o := startOptions{noWeb: true, lan: saved.LAN, tailscale: saved.Tailscale}
		o.proxy.cloudflare, o.proxy.proxyHeader = saved.Cloudflare, saved.ProxyClientHeader
		if clear := webOffConflicts(o); len(clear) > 0 {
			return usageError("--web=false turns the port off, so nothing could reach it from another machine; turn it off with web access in one step: termote restart --web=false %s", strings.Join(clear, " "))
		}
	}
	bind := "127.0.0.1"
	if saved.LAN {
		bind = "0.0.0.0"
	}
	// The port moves like start's (movePortIfBusy) when it is in use and
	// may: checked before the server stops when nothing of it holds the
	// port (web off, or the service does not run), else once it stopped.
	oldPort := port
	webAfter := !wasOff
	if setWeb {
		webAfter = web
	}
	proxy := proxyFlags{cloudflare: saved.Cloudflare, proxyHeader: saved.ProxyClientHeader}
	move := func(cause error) error {
		if !autoPortAllowed(saved.PortPinned, proxy) {
			p := startPlan{o: startOptions{port: port, proxy: proxy}}
			return p.portErr(cause)
		}
		if err := otherUserHolds(port); err != nil {
			return err
		}
		newPort, err := pickPort(bind, port, c.defaultPort(), notContainerPort(saved))
		if err != nil {
			return err
		}
		if saved.Tailscale != "" {
			if err := c.setupTailscale(saved.Tailscale, newPort, port); err != nil {
				return err
			}
		}
		port = newPort
		return nil
	}
	serverUp := c.serviceRunning([]supervisor{sup})
	if webAfter && (wasOff || !serverUp) {
		if err := portFreeFunc(bind, port); err != nil {
			if err := move(err); err != nil {
				return err
			}
		}
	}
	if err := sup.Stop(); err != nil {
		return err
	}
	if serverUp {
		if err := c.waitStopped(oldPort, wasOff, serverStopWait); err != nil {
			// Gone, but its port still answers: another program holds it,
			// and it moves below when it may.
			if _, alive := c.serverProcess(); alive || wasOff || !webAfter {
				return err
			}
		}
		if webAfter && !wasOff {
			if err := portFreeFunc(bind, port); err != nil {
				if err := move(err); err != nil {
					return c.startAgain(sup, oldPort, saved, err)
				}
			}
		}
	}
	var changed []string
	if setWeb && saved.NoWeb != !web {
		saved.NoWeb = !web
		changed = append(changed, "web")
	}
	if port != oldPort {
		saved.Port = port
		changed = append(changed, "port")
	}
	if len(changed) > 0 {
		kv := []any{"command", "restart", "changed", changed}
		if port != oldPort {
			kv = append(kv, "portMovedFrom", oldPort, "port", port)
		}
		if err := c.saveConfig(*saved); err != nil {
			// Not changed: the server starts again as it ran.
			if startErr := sup.Start(); startErr != nil {
				c.warnf("Could not start the server again: %v", startErr)
			}
			return fmt.Errorf("save config: %w", err)
		}
		c.auditToServerLog(auditLine("start_options", append(kv, "by", "cli")...))
		if port != oldPort {
			c.infof("%s", portMoveNote(oldPort, port))
		}
	} else if saved.hasLegacyPassword() && !saved.passwordUnreadable() {
		// Passwords saved before hashes are saved as hashes now: the user
		// runs this version on purpose.
		if err := c.saveConfig(*saved); err != nil {
			c.warnf("Could not save the passwords as hashes now (%v); the server does once it has run a while", err)
		}
	}
	mark := c.logMark()
	if err := sup.Start(); err != nil {
		return err
	}
	if err := c.waitStarted(port, c.restartVersion(), serverStartWait, c.detachedExited); err != nil {
		return c.startFailure(err, sup, mark)
	}
	c.infof("Termote restarted (%s)", sup.Name())
	c.refreshSkillsOnStart()
	c.warnSharedPassword(saved)
	if setWeb {
		if saved.webOff() {
			c.infof("Web: %s", webOffLine)
			if !wasOff {
				c.infof("Port %d is off now: stop any tunnel or reverse proxy you run that points at it (cloudflared, ngrok, a web server)", port)
			}
		} else {
			c.infof("Web: on, port %d", port)
		}
	}
	return nil
}

func (c *cli) savedPort(saved *savedConfig) int {
	if saved != nil && saved.Port != 0 {
		return saved.Port
	}
	return c.defaultPort()
}

// cmdStatus reports what the running server itself says, then how it is
// supervised and reached.
func (c *cli) cmdStatus(args []string) error {
	port := 0
	asJSON, noProbe := false, false
	fs := c.newFlagSet("status")
	fs.IntVar(&port, "port", 0, "")
	fs.BoolVar(&asJSON, "json", false, "")
	fs.BoolVar(&noProbe, "no-probe", false, "")
	if _, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	}
	if asJSON {
		return c.printStatusJSON(port, !noProbe)
	}
	saved, _ := c.loadConfig()
	if port == 0 {
		port = c.savedPort(saved)
	}
	c.heading("Termote Status")
	resp, code, via := c.serverRequest(saved, port, http.MethodGet, "/api/mux/health", nil)
	h := decodeHealth(resp, code)
	running := code == http.StatusOK
	switch {
	case running:
		fmt.Fprintf(c.out, "  %s server :%d - %s\n", c.paint(ansiGreen, "[OK]"), port, h.Status)
		fmt.Fprintf(c.out, "  Version: v%s\n  Backend: %s\n  PID: %d\n", h.Version, h.Backend, h.PID)
		if instanceIDRe.MatchString(h.InstanceID) {
			fmt.Fprintf(c.out, "  Instance: %s\n", h.InstanceID)
		}
		if line := hostSummary(c.fetchSystem(saved, port)); line != "" {
			fmt.Fprintf(c.out, "  Host: %s\n", line)
		}
	case code == http.StatusUnauthorized, code == healthNoSocket, code == healthOldContainer:
		running = true
		fmt.Fprintf(c.out, "  %s server :%d - running, but %s\n", c.paint(ansiYellow, "[OK]"), port, describeCode(code))
	case code == healthUntrusted:
		fmt.Fprintf(c.out, "  %s server :%d - %s\n", c.paint(ansiRed, "[--]"), port, untrustedListenerMsg)
	case code == healthUnverified:
		fmt.Fprintf(c.out, "  %s server :%d - %s\n", c.paint(ansiYellow, "[??]"), port, unverifiedListenerMsg)
	case code != 0:
		fmt.Fprintf(c.out, "  %s server :%d - HTTP %d\n", c.paint(ansiRed, "[--]"), port, code)
	default:
		fmt.Fprintf(c.out, "  %s server :%d - not running\n", c.paint(ansiRed, "[--]"), port)
	}
	switch {
	case code != 0 && via == transportSocket:
		fmt.Fprintf(c.out, "  Via: socket (no password sent)\n")
	case code != 0 && via == transportExec:
		fmt.Fprintf(c.out, "  Via: the container's runtime (exec, no password sent)\n")
	case code != 0:
		fmt.Fprintf(c.out, "  Via: TCP (no password sent)\n")
	}
	if saved != nil {
		bind, auth := "127.0.0.1 (this machine only)", "on"
		if saved.LAN {
			bind = "0.0.0.0 (LAN)"
		}
		if saved.NoAuth {
			auth = "off"
		}
		if saved.webOffOn(port, c.defaultPort()) {
			fmt.Fprintf(c.out, "  Web: %s\n", webOffLine)
		} else {
			fmt.Fprintf(c.out, "  Bind: %s\n", bind)
			if saved.LAN && running {
				c.networkStatusLines(port)
			}
		}
		fmt.Fprintf(c.out, "  Auth: %s\n", auth)
		if saved.Tailscale != "" {
			host, tsPort := splitTailscale(saved.Tailscale)
			fmt.Fprintf(c.out, "  Tailscale: https://%s:%s\n", host, tsPort)
		}
		if saved.Cloudflare != "" && noProbe {
			fmt.Fprintf(c.out, "  Cloudflare: %s\n", cloudflareURL(saved.Cloudflare))
		} else if saved.Cloudflare != "" {
			r := cloudflareProbe(context.Background(), saved.Cloudflare)
			fmt.Fprintf(c.out, "  Cloudflare: %s (Access: %s)\n", cloudflareURL(saved.Cloudflare), describeAccess(r))
			if r.State == accessOff {
				c.warnf("Cloudflare Access is OFF for %s: anyone on the Internet reaches the sign-in page (%s)", saved.Cloudflare, cloudflareAccessDocs)
			}
		}
		if h := proxyClientHeader(saved.Cloudflare, saved.ProxyClientHeader); h != "" {
			fmt.Fprintf(c.out, "  Client header: %s\n", h)
		}
	}
	if sup := c.installedSupervisor(); sup != nil {
		fmt.Fprintf(c.out, "  Supervisor: %s\n", sup.Name())
	} else {
		fmt.Fprintf(c.out, "  Supervisor: none (run: termote start)\n")
	}
	fmt.Fprintln(c.out)
	if !running {
		return &exitError{code: 1}
	}
	return nil
}

// cmdUninstall removes the service, Termote's Tailscale mapping, the
// `termote` command, the installed versions, the uploaded images and the
// agents start prompts (caches), the gate's queue with its watcher and the
// orchestrator skill it wrote. The
// config (and its saved password), the logs and the files the Files view
// deleted (its trash) stay, so a reinstall keeps the password, the
// container still shares it and nothing deleted is lost; --purge removes
// them too. The worktrees agents started hold the user's code: never
// removed, only named. On Windows what this running binary locks goes once
// it exits.
func (c *cli) cmdUninstall(args []string) error {
	var purge bool
	fs := c.newFlagSet("uninstall")
	fs.BoolVar(&purge, "purge", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError("usage: termote uninstall [--purge] (the container has its own: termote container down)")
	}
	saved, _ := c.loadConfig()
	c.heading("Termote Uninstall")
	for _, s := range c.supervisors() {
		if s.Installed() {
			if err := s.Uninstall(); err != nil {
				c.warnf("Could not remove the %s registration: %v", s.Name(), err)
			} else {
				c.infof("Removed the %s registration", s.Name())
			}
		}
	}
	if saved != nil {
		c.removeTailscale(saved.Tailscale, c.savedPort(saved))
	}
	installed := c.isInstalledRelease()
	// From a checkout or Homebrew, an install elsewhere stays, and so do the
	// command it publishes and the config and logs it uses.
	otherInstall := !installed && isDir(c.versionsDir())
	if !otherInstall || !c.linksInstall() {
		c.cmdUnlink()
	}
	left := c.removeUploads()
	left = append(left, c.removeStartPrompts()...)
	if !otherInstall {
		left = append(left, c.removeGate()...)
		c.removeInstalledSkills()
		c.restoreStatuslines()
		c.restoreClaudeHooks()
		c.revokePlanLimits()
	}
	if purge && !otherInstall {
		// Before the install: on Windows the state dir sits in the install
		// root, which can then go as a whole.
		left = append(left, c.purgeData()...)
		left = append(left, c.removeTrash()...)
		c.removeContainerStateVolume()
	}
	if installed {
		left = append(left, c.removeInstall()...)
	} else if otherInstall {
		c.infof("An install in %s was left alone (this command runs from %s); remove it with: %s uninstall", c.dataDir(), c.exe, c.currentExe())
	}
	if c.isHomebrew() {
		c.infof("Remove the binary with: brew uninstall termote")
	}
	c.removeLater(left)
	if dir := c.worktreesDir(); isDir(dir) {
		c.infof("Kept the worktrees agents started in %s: they hold your code; remove each with git worktree remove", dir)
	}
	switch {
	case purge && otherInstall:
		c.infof("Kept the config in %s and the logs in %s: the install in %s still uses them", c.configDir(), c.stateDir(), c.dataDir())
	case !purge:
		c.infof("Kept the config in %s and the logs in %s; delete them to forget everything", c.configDir(), c.stateDir())
		if isDir(c.trashDir()) {
			c.infof("Kept the files deleted from the Files view in %s; --purge removes them", c.trashDir())
		}
		if dir := c.recentGroupsDir(); fileExists(filepath.Join(dir, recentGroupsFile)) {
			c.infof("Kept the directories of the groups created last in %s; --purge removes them", dir)
		}
		if fileExists(c.machinesFile()) || isDir(c.machineSSHDir()) {
			c.infof("Kept the machines and Termote's SSH key in %s; --purge removes them (their key lines stay on the machines)", c.configDir())
		}
	}
	return nil
}

// warnExposure prints one line whenever auth is off or the LAN can connect.
func (c *cli) warnExposure(o startOptions) {
	switch {
	case o.noAuth && (o.lan || o.tailscale != ""):
		c.warnf("Auth is OFF and other machines can reach this server: anyone on that network gets a shell. Drop it with --no-auth=false.")
	case o.noAuth:
		c.warnf("Auth is off: %s can open a shell through the server (turn it on: --no-auth=false)", noAuthReach(c.goos, onWSL(c.goos), o.allowLocalUsers))
	case o.lan:
		c.warnf("LAN access is on: every device on this network can reach the login page (turn it off: --lan=false)")
	}
	if o.proxy.cloudflare != "" {
		c.warnf("%s is on the Internet through your Cloudflare Tunnel: put Cloudflare Access in front of it, or the password is all that stands in the way", o.proxy.cloudflare)
	}
}

// noAuthReach says who can reach a server without auth that listens on this
// machine only. Linux and Windows refuse connections from other OS users
// (see peer_user_*.go); under WSL 2 a Windows user's program still gets
// through (NAT: root's relay; mirrored: the foreign peer is let in), and
// other systems (macOS) have no check.
func noAuthReach(goos string, wsl bool, allowed []string) string {
	if goos != "linux" && goos != "windows" {
		return "any program on this machine"
	}
	if wsl {
		return "any program on this machine or on Windows"
	}
	// Linux trusts only root besides this user; Windows also SYSTEM and
	// running services (peer_user_*.go).
	who := []string{"any program you run", "root"}
	if goos == "windows" {
		who = []string{"any program you run", "SYSTEM", "services"}
	}
	if len(allowed) > 0 {
		who = append(who, "the users "+strings.Join(allowed, ", "))
	}
	return strings.Join(who[:len(who)-1], ", ") + " and " + who[len(who)-1]
}

// onWSL reports whether this Linux runs under WSL (the kernel release names
// Microsoft, as isWSLRelease in peer_user_linux.go reads it).
func onWSL(goos string) bool {
	if goos != "linux" {
		return false
	}
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
}

// showLocalUsers says which other OS users may connect from this machine,
// so a reverse proxy refused after an update (or a rollback that dropped
// the list) is easy to see.
func (c *cli) showLocalUsers(o startOptions) {
	if c.goos == "darwin" {
		if len(o.allowLocalUsers) > 0 {
			c.infof("macOS does not check which local user makes a connection; --allow-local-user has no effect here")
		}
		return
	}
	users := "none"
	if len(o.allowLocalUsers) > 0 {
		users = strings.Join(o.allowLocalUsers, ", ")
	}
	fmt.Fprintf(c.out, "Other local users allowed: %s\n", users)
	fmt.Fprintf(c.out, "%s\n", c.paint(ansiDim, "  (connections from this machine by any other user are refused; a reverse proxy running as one: termote start --allow-local-user <name>)"))
}

func (c *cli) showAccessInfo(o startOptions, auth authResult) {
	c.heading("Access Info")
	if o.tailscale != "" {
		host, port := splitTailscale(o.tailscale)
		fmt.Fprintf(c.out, "Tailscale: %s\n", c.paint(ansiCyan, "https://"+host+":"+port))
	}
	if o.proxy.cloudflare != "" {
		fmt.Fprintf(c.out, "Cloudflare: %s\n", c.paint(ansiCyan, cloudflareURL(o.proxy.cloudflare)))
	}
	if o.noWeb {
		fmt.Fprintf(c.out, "Web: %s\n", webOffLine)
		fmt.Fprintf(c.out, "%s\n", c.paint(ansiDim, "  (turn the port on again: termote start --web)"))
	} else {
		fmt.Fprintf(c.out, "Local: %s\n", c.paint(ansiCyan, fmt.Sprintf("http://127.0.0.1:%d", o.port)))
	}
	if o.lan {
		for _, ip := range c.lanAddresses().ips {
			fmt.Fprintf(c.out, "LAN: %s\n", c.paint(ansiCyan, fmt.Sprintf("http://%s:%d", ip, o.port)))
		}
	}
	fmt.Fprintf(c.out, "Backend: %s\n", o.mux)
	hosts := slices.Clone(loopbackHosts)
	if o.lan {
		hosts = append(hosts, "this machine's addresses")
	}
	if o.tailscale != "" {
		host, _ := splitTailscale(o.tailscale)
		hosts = append(hosts, host)
	}
	if o.proxy.cloudflare != "" {
		hosts = append(hosts, o.proxy.cloudflare)
	}
	fmt.Fprintf(c.out, "Allowed hosts: %s\n", strings.Join(append(hosts, o.allowHosts...), ", "))
	fmt.Fprintf(c.out, "%s\n", c.paint(ansiDim, "  (another name? add it with: termote start --allow-host <name>)"))
	paths := "none"
	if len(o.allowPaths) > 0 {
		paths = strings.Join(o.allowPaths, ", ")
	}
	fmt.Fprintf(c.out, "Allowed paths: %s\n", paths)
	fmt.Fprintf(c.out, "%s\n", c.paint(ansiDim, "  (add a folder to Files: termote start --allow-path <dir>)"))
	c.warnExposure(o)
	if o.noAuth {
		return
	}
	// The username is no secret, so it is shown even when the password is not.
	switch {
	case !auth.newPass():
		c.infof("Username: %s, with the saved password (forgot it? set a new one in your own terminal: %s)", o.user, restartFreshCommand(o.container))
		return
	case auth.fromStdin:
		// The caller's own: never printed back, even to a terminal.
		c.infof("Username: %s, with the password read from stdin", o.user)
		return
	}
	// A new password is printed only to a terminal, and only now: Termote
	// keeps its hash alone. A Herdr plugin action's output is kept in
	// Herdr's plugin log, and output that is not a terminal (a coding agent,
	// a pipe, a log file) can end up in a transcript.
	if c.getenv("HERDR_PLUGIN_ID") != "" || !c.outTTY {
		set := "'termote restart --password-stdin' to set a password of your own"
		if o.container {
			set = "'termote container up --fresh' to get a new one shown there"
		}
		c.infof("Username: %s, with a new password, not shown since this command does not run in a terminal. Run in your own terminal, not through an agent: %s, or 'termote url --open' to sign in", o.user, set)
		return
	}
	c.showCredentials(o.user, auth.pass)
}

// restartFreshCommand is the command that runs the native server or the
// container again with a new password.
func restartFreshCommand(container bool) string {
	if container {
		return "termote container up --fresh"
	}
	return "termote restart --fresh"
}

func (c *cli) showCredentials(user, pass string) {
	line := c.paint(ansiBold, "============================================")
	fmt.Fprintf(c.out, "\n%s\n  %s\n  Username: %s\n  Password: %s\n%s\n%s\n", line,
		c.paint(ansiGreen, "TERMOTE CREDENTIALS"),
		c.paint(ansiCyan, user), c.paint(ansiCyan, pass),
		c.paint(ansiDim, "  (shown only now: Termote keeps no copy of it, write it down)"), line)
}

// portFree reports an error when bind:port cannot be listened on.
func portFree(bind string, port int) error {
	ln, err := net.Listen("tcp", net.JoinHostPort(bind, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return ln.Close()
}

// failureReporter is a supervisor that can say why the server it runs
// stopped (systemd's result and exit status).
type failureReporter interface {
	LastFailure() string
}

// logMark is the size of the server's log now: what a start writes comes
// after it.
func (c *cli) logMark() int64 {
	st, err := os.Stat(c.serverLog())
	if err != nil {
		return 0
	}
	return st.Size()
}

// startFailure is err, from a server that did not become healthy after sup
// started it, with what sup says went wrong and only the log lines written
// since mark: lines from an earlier run read as this one's.
func (c *cli) startFailure(err error, sup supervisor, mark int64) error {
	why, lines := c.startFailureParts(err, sup, mark)
	return fmt.Errorf("%s; last log lines:\n%s", why, lines)
}

// startFailureParts are startFailure's reason and log lines.
func (c *cli) startFailureParts(err error, sup supervisor, mark int64) (why, lines string) {
	why = err.Error()
	if r, ok := sup.(failureReporter); ok {
		if last := r.LastFailure(); last != "" {
			why += "; " + last
		}
	}
	lines = "(no log)"
	if st, statErr := os.Stat(c.serverLog()); statErr == nil {
		if st.Size() < mark {
			// Emptied since (termote logs clean): all of it is new.
			mark = 0
		}
		lines = "(the server wrote nothing to its log after it was started)"
		if st.Size() > mark {
			lines = foldLog(tailFileMax(c.serverLog(), 300, st.Size()-mark), 15)
		}
	}
	return why, lines
}

// logTimeRe is the time a line of the server's log starts with.
var logTimeRe = regexp.MustCompile(`^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d `)

// foldLog is the last n lines of text, a line written several times in a row
// (but for its time) shown once, the last one, with how often.
func foldLog(text string, n int) string {
	var out []string
	times, last := 1, ""
	for i, line := range strings.Split(text, "\n") {
		said := logTimeRe.ReplaceAllString(line, "")
		if i > 0 && said == last && said != "" {
			times++
			out[len(out)-1] = fmt.Sprintf("%s (%d times)", line, times)
			continue
		}
		times, last = 1, said
		out = append(out, line)
	}
	return strings.Join(out[max(len(out)-n, 0):], "\n")
}

// tailFile returns the last n lines of a file.
func tailFile(path string, n int) string { return tailFileMax(path, n, 0) }

// tailChunk is how much tailFileMax reads at a time, from the end.
const tailChunk = 64 << 10

// tailFileMax is the last n lines of path, read from its end: never the
// whole file, and at most maxBytes of it when maxBytes > 0. A line the limit
// cuts is left out, unless it is the only one. "(no log)" when it cannot be
// read.
func tailFileMax(path string, n int, maxBytes int64) string {
	f, err := os.Open(path)
	if err != nil {
		return "(no log)"
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "(no log)"
	}
	size := st.Size()
	floor := int64(0)
	if maxBytes > 0 && size > maxBytes {
		floor = size - maxBytes
	}
	var buf []byte
	off := size
	for off > floor {
		step := min(int64(tailChunk), off-floor)
		off -= step
		chunk := make([]byte, step)
		if _, err := f.ReadAt(chunk, off); err != nil && !errors.Is(err, io.EOF) {
			return "(no log)"
		}
		buf = append(chunk, buf...)
		// n lines and the end of the one before them are in.
		if bytes.Count(bytes.TrimRight(buf, "\n"), []byte{'\n'}) >= n {
			break
		}
	}
	text := strings.TrimRight(string(buf), "\n")
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	cut := false
	if off > 0 {
		b := make([]byte, 1)
		_, err := f.ReadAt(b, off-1)
		cut = err != nil || b[0] != '\n'
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	} else if cut && len(lines) > 1 {
		lines = lines[1:]
	}
	return strings.Join(lines, "\n")
}

// startAllowPaths checks the --allow-path folders before anything stops:
// a new one that fails refuses the start, a saved one is reported, and a
// --remove-path that names no saved folder is said to.
func (c *cli) startAllowPaths(o startOptions, saved *savedConfig) error {
	var before []string
	if saved != nil {
		before = saved.AllowPaths
	}
	c.unknownRemovedPaths(before, o.removePaths)
	_, err := c.checkAllowPaths(o.allowPaths, o.newPaths, "start", nil)
	return err
}
