package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Defaults shared by every subcommand.
const (
	containerName   = "termote"
	containerPort   = 7680 // server port inside the container
	adminUser       = "admin"
	updateRepo      = "lamngockhuong/termote"
	defaultLogLines = 50
)

// commandRunner runs external programs; tests replace it with a fake.
type commandRunner interface {
	LookPath(name string) (string, error)
	// Output runs a command and returns its stdout.
	Output(dir string, env []string, name string, args ...string) ([]byte, error)
	// Run runs a command attached to the user's terminal (sudo, compose, pnpm).
	Run(dir string, env []string, name string, args ...string) error
	// RunQuiet runs a command with input on its stdin and its output
	// discarded, so a child it leaves running (a browser) holds no pipe open
	// and the call returns when the command itself exits.
	RunQuiet(input string, name string, args ...string) error
	// Interact runs a command attached to the user's terminal for its
	// prompts (ssh asks on the TTY) and stderr, with input on its stdin, and
	// returns its stdout.
	Interact(input string, name string, args ...string) ([]byte, error)
}

type execRunner struct{}

func (execRunner) LookPath(name string) (string, error) { return exec.LookPath(name) }

func (execRunner) Output(dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	return cmd.Output()
}

func (execRunner) RunQuiet(input string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(input)
	return cmd.Run()
}

func (execRunner) Interact(input string, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(input)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func (execRunner) Run(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// cli carries everything a subcommand touches outside the process, so tests
// can point it at temp dirs, fake commands and a fake GitHub.
type cli struct {
	out, errOut io.Writer
	in          *bufio.Reader
	// interactive is true when stdin is a terminal: prompts are allowed.
	interactive bool
	color       bool
	// outTTY is true when stdout is a terminal (OSC 52 copy, panel redraws).
	outTTY bool
	// readKey reads one key press from the terminal without waiting for Enter.
	readKey func() (byte, error)

	home       string
	projectDir string
	exe        string // path of the running binary
	goos       string
	goarch     string
	// hostArch is the machine's architecture: goarch, but for an emulated
	// Termote on Windows ARM64.
	hostArch string
	version  string

	run  commandRunner
	http *http.Client
	// brewPrefixes are where Homebrew may live; a test's cli has none.
	brewPrefixes []string
	// backendHost is what termote backend needs to know of the machine
	// besides the fields here; nil is the real one.
	backendHost *backendHost
	// machine: the machine termote agents --machine reaches (zero: this
	// server), for one command.
	machine agentsTarget
	// unsafeRemoteWarned: this command already said that a machine sent ids
	// not in a form Termote makes (warnUnsafeRemote).
	unsafeRemoteWarned bool
	// waitCtl: the dispatcher of a wait over several machines this CLI
	// copy is one part of (nil: a wait on one server, as always).
	waitCtl *waitControl
	// apiBase and downloadBase point at api.github.com and github.com.
	apiBase      string
	downloadBase string
	// readPassword reads a line without echo from the terminal.
	readPassword func() (string, error)
	// procs lists running processes and terminate stops one, for stopping
	// services.
	procs     func() ([]procInfo, error)
	terminate func(pid int, wait time.Duration) error
	// localIPv4s lists this machine's LAN addresses, as the system orders
	// them; lanAddresses orders them for the user.
	localIPv4s func() []string
	// lanSys reads this machine's networks; nil is platformLAN.
	lanSys func() lanSystem
	// herdrRunning reports whether herdr's server answers on its socket.
	herdrRunning func() bool
	// herdrServerVersion is the version of the Herdr server that runs, ""
	// for none (nil in tests: none).
	herdrServerVersion func() string
	// hcRunning reports whether a herdr-core core answers for the session
	// start would use (saved, or the shell's); it starts none.
	hcRunning func(saved hcEnv) bool
	// detachedExited closes when a server this CLI started detached exits.
	detachedExited <-chan struct{}
	// degradedWarned is set once waitForServer has warned that the backend
	// does not answer, so update's later checks do not repeat it.
	degradedWarned bool
	// startHidden runs a PowerShell script in a detached process with no
	// window that outlives this one (Windows only; uninstall's late cleanup).
	startHidden func(script string) error
	// testSupervisors replaces the OS supervisors in tests.
	testSupervisors []supervisor
	// pid of this process, never stopped.
	pid int
	// getenv reads the environment (XDG and Windows profile dirs).
	getenv func(string) string
}

// exitError ends the CLI with a status code; msg may be empty when the
// command already printed what went wrong.
type exitError struct {
	code int
	msg  string
	// cause is why, alone, for a caller with its own sentence for code; ""
	// when msg is all there is.
	cause string
}

func (e *exitError) Error() string { return e.msg }

// usageError is an invalid invocation; it exits with status 2.
func usageError(format string, a ...any) error {
	return &exitError{code: 2, msg: fmt.Sprintf(format, a...)}
}

// runCLI dispatches a subcommand and returns the process exit status.
func runCLI(args []string) int {
	c, err := newCLI()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		return 1
	}
	return c.main(args)
}

func newCLI() (*cli, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	c := &cli{
		out:         os.Stdout,
		errOut:      os.Stderr,
		in:          bufio.NewReader(os.Stdin),
		interactive: isTerminal(os.Stdin),
		color:       isTerminal(os.Stdout) && enableTerminalColor(),
		outTTY:      isTerminal(os.Stdout),
		readKey:     func() (byte, error) { return readKeyRaw(os.Stdin) },
		home:        home,
		exe:         exe,
		goos:        runtime.GOOS,
		goarch:      runtime.GOARCH,
		hostArch:    hostArch(),
		run:         execRunner{},
		// Bound the wait for headers only; a large tarball on a slow link
		// may take longer than any fixed total timeout.
		http: &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ResponseHeaderTimeout: 30 * time.Second,
			TLSHandshakeTimeout:   15 * time.Second,
		}},
		apiBase:            "https://api.github.com",
		downloadBase:       "https://github.com",
		procs:              listProcesses,
		terminate:          terminateProcess,
		localIPv4s:         localIPv4s,
		herdrRunning:       herdrReachable,
		herdrServerVersion: herdrRunningVersion,
		startHidden:        startHiddenPowerShell,
		pid:                os.Getpid(),
		getenv:             os.Getenv,
	}
	c.hcRunning = c.hcReachable
	c.brewPrefixes = muxBrewPrefixesFor(home)
	c.readPassword = func() (string, error) { return readPasswordNoEcho(os.Stdin, c.in) }
	c.projectDir = findProjectDir(exe, os.Getenv("TERMOTE_PROJECT_DIR"))
	c.version = cliVersion
	return c, nil
}

// findProjectDir locates the install (or checkout) root: the shim exports
// TERMOTE_PROJECT_DIR; otherwise a release binary sits in the root and a
// checkout build sits in server/.
func findProjectDir(exe, env string) string {
	if env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs
		}
		return env
	}
	dir := filepath.Dir(exe)
	if filepath.Base(dir) == "server" && isDir(filepath.Join(filepath.Dir(dir), "scripts")) {
		return filepath.Dir(dir)
	}
	return dir
}

func (c *cli) main(args []string) int {
	if len(args) == 0 {
		args = []string{"help"}
	}
	err := c.dispatch(args[0], args[1:])
	if err == nil {
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) {
		if ee.msg != "" {
			c.errorf("%s", ee.msg)
		}
		return ee.code
	}
	c.errorf("%v", err)
	return 1
}

func (c *cli) dispatch(cmd string, args []string) error {
	switch cmd {
	case "start":
		return c.cmdStart(args)
	case "stop":
		return c.cmdStop(args)
	case "restart":
		return c.cmdRestart(args)
	case "status", "health":
		return c.cmdStatus(args)
	case "url":
		return c.cmdURL(args)
	case "panel":
		return c.cmdPanel(args)
	case "pair":
		return c.cmdPair(args)
	case "devices":
		return c.cmdDevices(args)
	case "signins":
		return c.cmdSignins(args)
	case "network":
		return c.cmdNetwork(args)
	case "container":
		return c.cmdContainer(args)
	case "uninstall":
		return c.cmdUninstall(args)
	case "update":
		return c.cmdUpdate(args)
	case "logs":
		return c.cmdLogs(args)
	case "link":
		return c.cmdLink()
	case "unlink":
		return c.cmdUnlink()
	case "show-password":
		// Gone: it only says what replaced it (no help entry, no menu item).
		return c.cmdShowPassword(args)
	case "bridge":
		return c.cmdBridge(args)
	case "desktop-link":
		return c.cmdDesktopLink(args)
	case "socket-request":
		return c.cmdSocketRequest(args)
	case "statusline":
		return c.cmdStatusline(args)
	case "claude-hook":
		return c.cmdClaudeHook(args)
	case "machine", "machines":
		return c.cmdMachine(args)
	case "settings":
		return c.cmdSettings(args)
	case "worktree-setup":
		return c.cmdWorktreeSetup(args)
	case "agents":
		return c.cmdAgents(args)
	case "skills":
		return c.cmdSkills(args)
	case "gate":
		return c.cmdGate(args)
	case "backend":
		return c.cmdBackend(args)
	case "debug":
		return c.cmdDebug(args)
	case "menu":
		return c.cmdMenu()
	case "version", "-v", "--version":
		fmt.Fprintf(c.out, "Termote v%s\n", c.version)
		return nil
	case "help", "-h", "--help":
		return c.cmdHelp(args)
	case "install":
		c.printHelp()
		return usageError("install was replaced by: termote start [options] (native) and termote container up (container)")
	}
	c.printHelp()
	return usageError("unknown command: %s", cmd)
}

// parseArgs parses flags that may appear before, between or after positional
// arguments ("install --lan native" and "install native --lan" both work).
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		if rest[0] == "--" {
			return append(pos, rest[1:]...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

// newFlagSet returns a FlagSet whose errors come back as usage errors.
func (c *cli) newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func flagErr(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return usageError("see: termote help")
	}
	return usageError("%v", err)
}

// stringList is a repeatable string flag.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// Output helpers: [INFO]/[WARN]/[ERROR] lines.
const (
	ansiRed    = "\033[0;31m"
	ansiGreen  = "\033[0;32m"
	ansiYellow = "\033[1;33m"
	ansiCyan   = "\033[0;36m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiReset  = "\033[0m"
)

func (c *cli) paint(color, s string) string {
	if !c.color {
		return s
	}
	return color + s + ansiReset
}

func (c *cli) infof(format string, a ...any) {
	fmt.Fprintf(c.out, "%s %s\n", c.paint(ansiGreen, "[INFO]"), fmt.Sprintf(format, a...))
}

func (c *cli) warnf(format string, a ...any) {
	fmt.Fprintf(c.out, "%s %s\n", c.paint(ansiYellow, "[WARN]"), fmt.Sprintf(format, a...))
}

func (c *cli) errorf(format string, a ...any) {
	fmt.Fprintf(c.errOut, "%s %s\n", c.paint(ansiRed, "[ERROR]"), fmt.Sprintf(format, a...))
}

func (c *cli) stepf(step, format string, a ...any) {
	fmt.Fprintf(c.out, "%s %s\n", c.paint(ansiCyan, "["+step+"]"), fmt.Sprintf(format, a...))
}

func (c *cli) heading(s string) {
	fmt.Fprintf(c.out, "\n%s\n\n", c.paint(ansiBold, "=== "+s+" ==="))
}

// configDir holds the config file: $XDG_CONFIG_HOME/termote (default
// ~/.config/termote), or %APPDATA%\termote on Windows.
func (c *cli) configDir() string {
	if c.goos == "windows" {
		return filepath.Join(c.envDir("APPDATA", filepath.Join(c.home, "AppData", "Roaming")), "termote")
	}
	return filepath.Join(c.envDir("XDG_CONFIG_HOME", filepath.Join(c.home, ".config")), "termote")
}

// stateDir holds logs and the PID file: $XDG_STATE_HOME/termote (default
// ~/.local/state/termote), or %LOCALAPPDATA%\termote\state on Windows.
func (c *cli) stateDir() string {
	if c.goos == "windows" {
		return filepath.Join(c.envDir("LOCALAPPDATA", filepath.Join(c.home, "AppData", "Local")), "termote", "state")
	}
	return filepath.Join(c.envDir("XDG_STATE_HOME", filepath.Join(c.home, ".local", "state")), "termote")
}

// localSocketDir holds the native server's local socket (local_socket.go).
func (c *cli) localSocketDir() string { return filepath.Join(c.stateDir(), "run") }

func (c *cli) logDir() string  { return c.stateDir() }
func (c *cli) pidFile() string { return filepath.Join(c.stateDir(), "termote.pid") }

// startingPIDFile names a serve that has not bound its port yet (pidFile is
// written only then), so stop can end it too.
func (c *cli) startingPIDFile() string { return filepath.Join(c.stateDir(), "termote-starting.pid") }

// envDir returns the directory in env var key, or fallback when it is unset
// or relative (the XDG spec says to ignore a relative path).
func (c *cli) envDir(key, fallback string) string {
	if c.getenv != nil {
		if v := c.getenv(key); v != "" && filepath.IsAbs(v) {
			return v
		}
	}
	return fallback
}

func (c *cli) configFile() string {
	if c.goos == "windows" {
		return filepath.Join(c.configDir(), "config.json")
	}
	return filepath.Join(c.configDir(), "config")
}

// defaultPort is 7690 on Windows, which keeps 7680 free for the container,
// and 7680 elsewhere.
func (c *cli) defaultPort() int {
	if c.goos == "windows" {
		return 7690
	}
	return containerPort
}

func (c *cli) exeSuffix() string {
	if c.goos == "windows" {
		return ".exe"
	}
	return ""
}

// isCheckout reports a git checkout (dev mode) rather than an installed release.
func (c *cli) isCheckout() bool {
	return fileExists(filepath.Join(c.projectDir, "pwa", "package.json")) ||
		fileExists(filepath.Join(c.projectDir, ".git"))
}

// shimPath is the checkout shim `link` points the global command at.
func (c *cli) shimPath() string {
	if c.goos == "windows" {
		return filepath.Join(c.projectDir, "scripts", "termote.ps1")
	}
	return filepath.Join(c.projectDir, "scripts", "termote.sh")
}

// environ returns the current environment with overrides applied.
func environ(overrides map[string]string) []string {
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if _, ok := overrides[k]; ok {
			continue
		}
		env = append(env, kv)
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env
}

// prompt asks a question and returns the trimmed answer.
func (c *cli) prompt(question string) string {
	fmt.Fprint(c.out, question)
	line, _ := c.in.ReadString('\n')
	return strings.TrimSpace(line)
}

// confirm asks a yes/no question; the default is no.
func (c *cli) confirm(question string) bool {
	a := strings.ToLower(c.prompt(question + " [y/N]: "))
	return a == "y" || a == "yes"
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func (c *cli) printHelp() {
	fmt.Fprintf(c.out, `Termote v%s - Terminal + Remote

Usage: termote [command] [options]

Commands:
  start [options]      Save the options, register the service and start it
  stop                 Stop the server (it starts again at the next login)
  restart [options]    Stop and start with the saved options; the options of start change
                       them first, without registering the service again
  status [--json]      Show what the running server reports (alias: health);
                       --no-probe skips the Cloudflare Access check
  url [options]        Print the link to open, or to one session (see below)
  panel                Status, links and a QR code; keys open, copy, start, stop, restart
  pair [options]       Make a code that signs a new device in without the password
  devices              List the paired devices; devices revoke <id> signs one out
  signins              List the browsers signed in with the password;
                       signins revoke <id> | --all signs them out
  network [status]     The network this machine is on and those trusted for --lan [--json];
                       trust [<id>] (this one), forget <id>, block on|off (serve other
                       machines only on a trusted network; native only)
  container <cmd>      Run the server in a container: up, down, logs [-f], status
  update               Update to the latest release
  uninstall [--purge]  Remove the service, the command, the install, caches and the skill,
                       take back the plan limits consent and put Claude's status line back
                       (config, logs, recent group directories and deleted files stay;
                       --purge removes them too)
  logs [service]       View logs (server, client, all, follow, clean); --lines <n> (default 50),
                       --max-bytes <n> (only the end of each log); clean empties them,
                       clean --json says how each went
  link / unlink        Create or remove the 'termote' command in ~/.local/bin
  machine <cmd>        Machines this Termote reaches over SSH: add <ssh alias>, list,
                       remove <id|label> [--yes | --keep-remote-key], status,
                       disable <id|label> (keep it, but connect to it no more), enable <id|label>,
                       update <id|label> [--version <X.Y.Z>] [--yes], import --herdr,
                       user-key [--create] [--json] (your own public SSH key, for a machine
                       that only takes a password; --create makes one without a passphrase),
                       ssh-hosts [--json] (the Host names of ~/.ssh/config not added yet)
  settings <cmd>       PWA settings an agent may propose: schema [--json] lists them,
                       propose <json|-> shows a change the user applies in the PWA
  worktree-setup <cmd> A repository's worktree setup (native only): show [--workspace <id>]
                       [--json], propose [--workspace <id>] <json|-> (the user applies it
                       in the PWA under Worktrees > Setup)
  agents <cmd>         The coding agents in the panes, for an agent that coordinates them
                       (native only): list, read, send, wait, answer [--field <n>=<answer>]
                       (a form, one answer per question), stop, diff, start,
                       jobs [--ready], job add|show|set [--pr <n>]|ci [--refresh] [--send] [--send-review],
                       job add|set [--priority] [--after <job>] [--no-after <job>]
                       [--workspace] [--no-workspace] (the order and workspace of a job),
                       job add|set [--issue <n>] [--no-issue] (a GitHub issue of the
                       workspace's repository, read with the user's gh),
                       jobs --auto, job add|set [--kind] [--mode] [--worktree] [--base]
                       [--setup] [--check] [--after-check] [--no-run] (how Termote may
                       start it on its own, once the user approved it in the PWA; --check:
                       it runs the repository's check commands once the agent is done;
                       --after-check: it goes on from the commit of the job it waits on
                       once that one's check passed),
                       job finish <id> [--close] [--remove-worktree] [--close-tabs <key>,...]
                       (after the user's yes),
                       job export <id>... [--out <file>], job import <file|-> [--workspace]
                       [--dry-run] (jobs to do moved to another machine in a file),
                       schedule list, schedule propose <json|-> (a job made on a cron
                       expression; the user saves it in the PWA),
                       trigger list, trigger propose <json|-> (a job made for each new pull
                       request; the user saves it in the PWA),
                       ask add --text [--choice]... [--job], ask add --job --review <path>...
                       (files for the user to review), ask list [--all],
                       ask close <Qn> [--answer] (your questions for the user),
                       automation off (Termote takes no more jobs to start on its own; run
                       it on that machine itself, or use the PWA);
                       --machine <label|id>: the same on one of your machines, but for ask
                       and automation
  backend <cmd>        The terminal backends of this computer (native only):
                       list [--json] says which are here, whether Termote can use them and how
                       to get the others; install <hc|herdr|tmux|zellij> [--yes] [--json]
                       installs one for this user after a yes, never with sudo (tmux, zellij:
                       with your Homebrew, on Windows psmux with winget);
                       switch <hc|herdr|tmux|zellij> [--agents] [--dry-run] [--yes] [--json]
                       changes the backend Termote uses after a yes, and makes your workspaces
                       again in hc or herdr (tabs, names, folders, splits; programs stay in
                       the old one); --agents takes your idle agents along: each is ended
                       there and its conversation goes on in the new one;
                       the old backend's name goes back; license prints where the installers
                       it carries come from
  skills <cmd>         The orchestrator skill for Claude Code and Codex, embedded here:
                       install, uninstall [--agent claude|codex|all], status [--json],
                       refresh (what an update runs: rewrites one installed before that
                       nobody changed)
  gate [options] -- <cmd>  Run a heavy command (a build, a test run) once the machine has room:
                       it waits for a slot (2 to 6 by the machine's CPUs and memory; gate
                       config set slots) and while the machine is overloaded, then runs it
                       unchanged and ends with its status (75: it did not run)
                       [--max-wait <10m>] [--run-anyway] [--low-priority[=auto|on|off]]
                       [--pause-on-hold] [--max-pause <5m>] [--min-free <10GB>] [--label <name>]
  gate status          How loaded the machine is, the slots, the commands that run and wait, and
                       the programs that read and write most [--fresh] (measure now)
                       [--caches] (and what build caches take) [--json];
                       --machine <label|id>: of one of your machines, --all-machines: of this
                       one and all of them (through the running server)
  gate watch           Measure the machine for every gate; the server does it while one is used
                       [--interval <5s>] [--detach] [--notify] (desktop notifications)
                       [--caches] (when a disk is almost full, tell what build caches take)
                       [--idle-exit <30m>] (0: never) [--stop]
  gate caches          What the caches of build tools and package managers take, and the command
                       that cleans each [--json]; caches clean [<name>...] asks for each one,
                       in a terminal only, and has its own tool clean it
  gate advise          Whether more or fewer slots would suit this machine, from its commands of the
                       last 14 days [--json]; it changes nothing
  gate config <cmd>    Its settings: list, get <key>, set <key> <value>, unset <key>
                       [--project] (this repository's .termote/gate.json) [--json]
  debug profile <kind> The running server's Go profile (cpu, heap, goroutine, allocs) into a file
                       for go tool pprof (native only): [--seconds <n>] (cpu, default 30) [--out <file>]
  version              Show version
  help agent           A guide for coding agents that install and run Termote
  serve                Run the server in the foreground (what the service runs)
  bridge               What another Termote's key runs here over SSH (never by hand)
  desktop-link         What the desktop app runs to reach this server (never by hand)
  socket-request       What the CLI runs in the container to reach its server (never by hand)
  statusline           What Claude Code's status line runs once the PWA turned it on
                       (never by hand; uninstall puts the original back)
  claude-hook          What Claude Code runs for a question once the PWA turned Claude Code
                       questions on (never by hand; uninstall removes it)
  (no command)         Interactive menu

Options of start (saved; a flag not given keeps its saved value):
  --port <port|auto>         Port (default: %d). A port not chosen with --port that is in
                             use moves to a free one (default +10000 ... +40000, else
                             one the OS gives) and stays there; auto lets it move again
                             (never with --cloudflare or --proxy-client-header)
  --lan[=false]              Listen on every interface, not only this machine; typed in a
                             terminal, it trusts the network this machine is on
                             (see: termote network)
  --trust-network            Trust that network without a terminal too (goes with --lan)
  --web[=false]              Serve on the port (default); =false opens no TCP port, only the
                             local sockets the CLI and the desktop app use (refused while
                             --lan, --tailscale, --cloudflare or --proxy-client-header is set)
  --tailscale <host[:port]>  Publish over Tailscale HTTPS (default port 443)
  --no-tailscale             Stop publishing over Tailscale
  --cloudflare <host>        Allow the public hostname of a Cloudflare Tunnel you run
                             (cloudflared to http://127.0.0.1:<port>), show its URL and
                             count failed sign-ins per client (refused with --no-auth)
  --no-cloudflare            Forget the Cloudflare hostname
  --proxy-client-header <name>  Header a proxy on this machine sets to the client's
                             address (default with --cloudflare: CF-Connecting-IP;
                             X-Forwarded-For takes its last entry)
  --no-proxy-client-header   Stop reading it
  --no-auth[=false]          Disable authentication
  --mux <tmux|herdr|zellij|hc>  Terminal backend. Default: the saved one; the first time
                             a running herdr-core or herdr, else the first installed
                             of hc, herdr, tmux, zellij (asked when there are several).
                             zellij: Linux and macOS; hc: herdr-core, native only
  --allow-host <name>        Allow another Host name (repeatable)
  --remove-host <name>       Remove an allowed Host name (repeatable)
  --allow-local-user <name>  Serve connections of another OS user of this machine, e.g.
                             a reverse proxy (repeatable; Linux and Windows)
  --remove-local-user <name> Stop serving that user's connections (repeatable)
  --allow-path <dir>         Offer a folder as a Place in Files (repeatable; not your
                             home, ~/.ssh, ~/.gnupg, Termote's own dirs or a .git)
  --remove-path <dir>        Remove an allowed folder (repeatable)
  --allow-herdr-no-auth      Allow herdr without auth
  --allow-hc-no-auth         Allow hc without auth
  --user <name>              Login username (default: admin; shared with the container)
  --fresh                    Set a new password (the native server's only)
  --password-stdin           Set the new password to the first line of stdin (at least 8
                             characters; implies --fresh), e.g. for a program without a terminal
  --dry-run [--json]         Only check, as far as the running server would stop, and print
                             what would run (no password); saves and starts nothing (also
                             restart --dry-run)

Options of container up (saved apart from start's, the password too; the username is shared):
  --port --lan --tailscale --no-tailscale --no-auth --allow-host --remove-host --user --fresh
  --cloudflare --no-cloudflare --proxy-client-header --no-proxy-client-header
                             As for start, with the tunnel on this host; refused with --lan
  --allow-path <dir>         Mount a host folder as a Place in Files (repeatable; not one
                             holding or inside the workspace; --remove-path drops one)
  --workspace <dir>          Directory mounted at /workspace (default: ~/termote-workspace)
  --mux <tmux|herdr|zellij>  Backend inside the container (asked the first time, else tmux)
  --allow-herdr-no-auth      Allow herdr without auth
  --build                    Build the image from a checkout instead of pulling it

Options of url (the Herdr plugin runs: url --herdr --open):
  --herdr                    The session the Herdr plugin was invoked on
  --group <id> --tab <id> [--pane <id>]   Select a session (ids of /api/mux/snapshot)
  --view <terminal|chat|files|changes|tasks>  The view to open on it
  --open / --copy / --qr     Open it in the browser, copy it, print a QR code
  With web off (start --web=false) a session's link is termote://open?..., which the
  desktop app opens (--open hands it to the system, never signing in); without a
  session there is no link

Options of pair (the code works once, for 5 minutes):
  --role <view|full>         What the device may do (default: view, which only watches)
  --name <name>              The device's name (default: asked on it, else its browser)
  --expires <12h|7d|2w|never>  How long the device stays signed in once paired
                             (1h to 400d, default: 30d)
  --json                     Print only the code and what it makes, as JSON (the desktop
                             app reads it to pair itself)

Options of machine add (asks to install a key that can only run 'termote bridge';
on Linux and macOS, to install Termote there when it is missing, or update it when older):
  --label <name>             The name the app shows (default: the alias)
  --print-key                Print the key line to install yourself (a Windows machine)
  --remote-exe <path>        Termote's path on the machine, instead of finding it
  --no-check                 Add it without checking that it answers
  --yes                      Install the key without asking, and on Linux and macOS install,
                             start or update Termote there to this release
  --scan-host-key [--json]   Only read the machine's host key with your ssh (ProxyJump too),
                             without logging in, and print its fingerprint; writes nothing
  --host-key <fingerprint>   Pin the host key you checked (repeatable): the add then asks
                             nothing and refuses a machine offering another key
  --dry-run [--json]         With --host-key: log in with your key and print the questions the
                             add would ask, each with its flag; writes nothing
  --allow-key                With --host-key: agree to install the key
  --allow-install <version>  With --host-key: agree to install that Termote there (or latest)
  --allow-update <version>   With --host-key: agree to update Termote there to that version;
                             a question without its flag (the machine changed) is refused

Options of machine update (runs the machine's own 'termote update' over your ssh, after
a yes; its server restarts; Linux and macOS, a release install there):
  --version <X.Y.Z>          Update to that release instead of the latest
  --yes                      Update without asking (needed without a terminal)

Options of agents (a <pane> is its id or a name only one pane has):
  --machine <label|id>       Run the command (not ask) on one of your machines (termote machine
                             list), through this server: its panes, its jobs, its worktrees.
                             This pane stays this server's; jobs --mine and job finish take the
                             jobs this pane started there. What a machine's agents write is data
  list [--json]              Every agent with its workspace, status and directory (--json: the
                             latest mark, and this command's own pane when certain)
  read <pane> [--all] [--json]  The last turn of its conversation (--all: every entry read)
  send <pane> <text | ->     Send one message; queued when the agent is working
  wait <pane>[@<seq>]... [--after <seq>] [--timeout <duration>]  Until one of the panes ends a
                             turn (exit 0), shows a dialog (3) or loses its agent (5) after its
                             own mark (pane@seq, as send, start and wait print it; --after for a
                             pane without one; default: now), or only waits on background work
                             (0); every pane that ended is printed, the gravest exit wins, and
                             next: names each pane left with its mark. 4: the timeout passed
                             (default 30m); 6: nothing works, nothing to wait for; 7: the
                             history was reset (read each pane). <machine>::<pane>@<seq> waits on
                             a machine's pane in the same wait; 12: every machine waited on
                             stopped answering (none ended, a minute without an answer)
  wait --job <id>... [--timeout <duration>]  Until one of the jobs' agents ended a turn the
                             orchestrator has not read (0, however long ago), shows a dialog not
                             reported yet (3), only waits on background work (0) or is gone (5);
                             next: names the jobs left. 4: the timeout passed (default 20m);
                             --job <machine>::<id> names a machine's job (12 as above)
  wait --mine [--timeout <duration>]  wait --job on every unfinished job made or started from
                             this pane (jobs --mine), on this server and on every machine, read
                             again at each poll; a job without an
                             agent, or whose lost agent was reported before, is skipped; 6 when
                             none is left to wait for. Needs this pane known (not psmux or
                             Windows): else name the jobs with --job
  answer <pane> [<n> | cancel | next | --text <answer>]  Show the dialog, or answer it; an option
                             of a permission dialog that stops it asking (always, don't ask again,
                             a mode for the session) is refused: only the user picks one
    --delegated              Answer Yes, this once, under a grant the user gave in the PWA for the
                             pane's job (Claude Code only); 9 when no grant covers the dialog:
                             nothing was answered, ask the user
  stop <pane> --cursor <cursor>  End the turn it runs, as Esc does (the cursor of read --json:
                             refused for another session, an agent not working, one on a
                             dialog or one whose screen shows no turn; never sent twice within 3s),
                             then follow it up to 8s: 8 when it still works after Esc
  diff <pane> [--stat] [--base <branch>]  What it changed: the branch's commits since it left
                             the base (default: the main worktree's branch), then what is not
                             committed; sensitive files by name only, 64 KB of diff at most
  start --workspace <id|name> --kind <claude|codex|opencode> [--name <tab name>] [<prompt> | -]
                             Open a tab in the workspace (refused when it would open in another
                             directory than list shows) and start the agent there, the prompt
                             as its first message (refused in a pwsh pane and on Windows)
    --worktree <branch> [--base <branch>]  Instead, make a git worktree of the workspace's
                             repository on a new branch (from --base, default its HEAD) and start
                             the agent in its new workspace (--name labels it). A branch checked
                             out in a linked worktree already (made by an earlier run, or by git
                             worktree add) is opened there, --base not used: an idle agent there
                             gets the prompt and its job goes on (refused while it works or waits
                             on a dialog); a branch with no worktree is refused. For the next task
                             there, name the worktree's own workspace, without --worktree
    --title <title>          The job's title (default: "<kind> in <branch or workspace>", never
                             the prompt); every start records a job: termote agents jobs
    --mode <mode>            The agent's permission mode: default (Claude Code asks first),
                             plan (Claude Code) or read-only (Codex); without it Claude Code
                             starts in the mode set in the PWA (Settings, Permissions; auto until
                             changed). A mode that loosens them is only the user's to pick there
    --job <id>               Take up a job the user added in the PWA (todo); its prompt is used
                             when none is given. A job whose run the user approved starts exactly
                             as approved, in that mode, with nothing else to name; one that waits
                             for their approval starts nothing
  jobs [--workspace <id|name>] [--mine] [--all] [--json]  The job ledger: each job's pane, what its
                             agent does, a turn not read yet, branch and directory; unfinished jobs
                             of every creator by default (--mine: made or started from this pane,
                             not on psmux or Windows; --all: finished ones too)
  job add --title <title> [--pane <pane>] [--note <text | ->] [--json]  Add a job
  job show <id> [--json]     A job with its prompt, note, grants and history
  job set <id> [--state active|review|done|failed|abandoned] [--title <title>] [--note <text | ->]
                             [--pane <pane>]  Change a job; another pane ends every grant it has
  job remove <id>            Remove a done, failed or abandoned job from the ledger, as read (its
                             worktree and branch stay); an unfinished one is refused
  job finish <id> [--close] [--remove-worktree] [--close-tabs <key>[,<key>...]]  After the user's
                             yes: close the tab of a job you started, remove the worktree it made
                             (clean, pushed or merged) and its branch once a merged pull request has
                             its head; review becomes done. A worktree the job did not make is
                             never removed: --close alone closes the tab, the workspace's last one
                             too, and leaves its folder, files and branch. --close-tabs (with --close
                             --remove-worktree): the other tabs of the worktree's workspace, idle
                             shells, that a refusal named and the user agreed to close
  jobs prune [--older-than <duration>] [--dry-run] [--json]  Remove every finished job, or those
                             not changed for --older-than (12h, 7d, 2w); --dry-run lists them
  job export <id>... [--out <file>]  Write jobs to do (todo) to a JSON file (stdout without --out;
                             --out makes a new file, 0600 on Linux and macOS): title, prompt, note,
                             priority, the jobs of the file each waits on and its issue; the jobs stay
  job import <file | -> [--workspace <id|name>] [--dry-run] [--json]  Make the jobs of an exported
                             file here, each checked first; one already here is skipped, and a
                             failure halfway takes back the jobs it made. --dry-run only says what
                             it would do, with the start of each job's prompt
  trigger list [--json]      The pull request triggers, and the proposed ones the user has not saved
  trigger propose [--workspace <id|name>] <json | ->  Propose a trigger: a job for each new pull
                             request of the authors named into its base, only those asked of
                             one of its "reviewers" when it names some. Checked here (its
                             fields, the workspace, the base on GitHub); the user looks at it,
                             changes it and saves it in the PWA, and nothing runs until then. At
                             most 10 wait, 7 days each; the same one again keeps the first

Options of update:
  --version <X.Y.Z>          Update to a specific version
  --force                    Reinstall the current version
  --check [--json]           Only say whether a newer release exists and how this install
                             updates; changes nothing (--json: one object, what the desktop
                             app reads)
`, c.version, c.defaultPort())
}
