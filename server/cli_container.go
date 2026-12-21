package main

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

// procInfo describes a running process. Cmdline is argv joined by spaces
// (Unix) or the image name (Windows); Exe is the image path when known.
type procInfo struct {
	PID     int
	Cmdline string
	Exe     string
}

// containerImage is the published image `container up` runs; its tag is the
// version of this binary, so the CLI and the server inside always match.
const containerImage = "ghcr.io/lamngockhuong/termote"

// localImage is the tag `container up --build` gives an image built from a
// checkout.
const localImage = "termote:local"

// containerWorkspace is where the container mounts the workspace, and its
// working directory.
const containerWorkspace = "/workspace"

// containerPlacesDir holds the Places mounted in the container.
const containerPlacesDir = "/places"

// containerStartWait bounds the wait for a freshly started container (an
// image pull happens before it, so this is only the server's start).
var containerStartWait = 30 * time.Second

// containerOptions are the flags of container up after merging the saved
// container settings.
type containerOptions struct {
	lan    bool
	noAuth bool
	fresh  bool
	build  bool
	port   int
	// portAuto and portPinned are as in startOptions.
	portAuto    bool
	portPinned  bool
	tailscale   string
	noTailscale bool
	proxy       proxyFlags
	workspace   string
	mux         string
	herdrNoAuth bool
	user        string // Basic auth username, shared with the native server (the password is not)
	allowHosts  []string
	removeHosts []string
	// allowPaths are the host folders mounted as Places; newPaths the ones
	// of this command line, mounted the ones that pass the checks now.
	allowPaths  []string
	removePaths []string
	newPaths    []string
	mounted     []string
}

func (c *cli) cmdContainer(args []string) error {
	if len(args) == 0 {
		return usageError("usage: termote container <up|down|logs|status> [options]")
	}
	switch args[0] {
	case "up":
		return c.containerUp(args[1:])
	case "down":
		return c.containerDown(args[1:])
	case "logs":
		return c.containerLogs(args[1:])
	case "status":
		return c.containerStatus(args[1:])
	}
	return usageError("unknown container command %q (use: up, down, logs, status)", args[0])
}

func (c *cli) parseContainerArgs(args []string) (containerOptions, map[string]bool, error) {
	var o containerOptions
	var hosts, remove stringList
	fs := c.newFlagSet("container up")
	fs.BoolVar(&o.lan, "lan", false, "")
	fs.BoolVar(&o.noAuth, "no-auth", false, "")
	fs.BoolVar(&o.fresh, "fresh", false, "")
	fs.BoolVar(&o.build, "build", false, "")
	fs.Var(portFlag{&o.port, &o.portAuto}, "port", "")
	fs.StringVar(&o.tailscale, "tailscale", "", "")
	fs.BoolVar(&o.noTailscale, "no-tailscale", false, "")
	o.proxy.add(fs)
	fs.StringVar(&o.workspace, "workspace", "", "")
	fs.StringVar(&o.mux, "mux", "", "")
	fs.BoolVar(&o.herdrNoAuth, "allow-herdr-no-auth", false, "")
	fs.StringVar(&o.user, "user", "", "")
	fs.Var(&hosts, "allow-host", "")
	fs.Var(&remove, "remove-host", "")
	var paths, removePaths stringList
	fs.Var(&paths, "allow-path", "")
	fs.Var(&removePaths, "remove-path", "")
	// Only to refuse it: the container is reached over its port alone.
	var web bool
	fs.BoolVar(&web, "web", true, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return o, nil, flagErr(err)
	}
	if len(pos) > 0 {
		return o, nil, usageError("container up takes no arguments, only options (see: termote help)")
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["web"] {
		return o, nil, usageError("--web is for the native server only (termote start): the container is reached over its port alone")
	}
	if set["tailscale"] && o.noTailscale {
		return o, nil, usageError("--tailscale and --no-tailscale cannot be combined")
	}
	if err := o.proxy.checkSet(set); err != nil {
		return o, nil, err
	}
	o.allowHosts, o.removeHosts = hosts, remove
	if o.newPaths, err = normalizeAllowPaths(paths); err != nil {
		return o, nil, err
	}
	if o.removePaths, err = normalizeAllowPaths(removePaths); err != nil {
		return o, nil, err
	}
	return o, set, nil
}

// mergeContainer applies the saved container settings to every flag not
// given, like mergeSaved does for the native server.
func (c *cli) mergeContainer(o *containerOptions, set map[string]bool, s *containerConfig) error {
	if s == nil {
		s = &containerConfig{}
	}
	if !set["lan"] {
		o.lan = s.LAN
	}
	if !set["no-auth"] {
		o.noAuth = s.NoAuth
	}
	o.port, o.portPinned = mergePort(o.port, o.portAuto, set["port"], s.Port, s.PortPinned)
	if !set["tailscale"] && !o.noTailscale {
		o.tailscale = s.Tailscale
	}
	o.proxy.merge(set, s.Cloudflare, s.ProxyClientHeader)
	if !set["workspace"] {
		o.workspace = s.Workspace
	}
	if !set["mux"] {
		o.mux = s.Mux
	}
	if !set["allow-herdr-no-auth"] {
		o.herdrNoAuth = s.HerdrAllowNoAuth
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
	o.allowPaths = mergePaths(s.AllowPaths, o.newPaths, o.removePaths)

	if o.port == 0 {
		o.port = containerPort
	}
	if o.port < 1 || o.port > 65535 {
		return usageError("invalid port: %d", o.port)
	}
	// herdr-core has no auth of its own and is this machine's: a container
	// never reaches it, nor offers it.
	switch o.mux {
	case "", "tmux", "herdr", "zellij":
	case "hc":
		return usageError("--mux hc is not available in a container; run it natively: termote start --mux hc")
	default:
		return usageError("unknown --mux %q (use: tmux, herdr, zellij)", o.mux)
	}
	if err := validateMux(o.mux, o.noAuth, o.herdrNoAuth, false); err != nil {
		return err
	}
	for _, h := range append(slices.Clone(o.allowHosts), o.removeHosts...) {
		if err := validateHostName(h); err != nil {
			return usageError("%v", err)
		}
	}
	if o.tailscale != "" {
		if err := validTailscale(o.tailscale); err != nil {
			return usageError("%v", err)
		}
	}
	if err := o.proxy.validate(o.noAuth); err != nil {
		return err
	}
	// The container trusts the client header from any source (a proxy on
	// the host comes in from the bridge gateway), so its port must not be
	// open to the LAN, whose machines come in the same way.
	if h := o.proxy.header(); h != "" && o.lan {
		return usageError("--lan with a proxy client header (%s) would let any machine on the LAN set it; run the tunnel (cloudflared) on this host, pointed at http://127.0.0.1:%d, and drop --lan (--lan=false)", h, o.port)
	}
	if o.workspace == "" {
		o.workspace = filepath.Join(c.home, "termote-workspace")
	}
	if !filepath.IsAbs(o.workspace) {
		abs, err := filepath.Abs(o.workspace)
		if err != nil {
			return err
		}
		o.workspace = abs
	}
	o.workspace = diskSpelling(o.workspace)
	// The path goes in --mount's comma-separated value.
	if strings.ContainsAny(o.workspace, "\"\n\r,") {
		return usageError("invalid --workspace %q", o.workspace)
	}
	c.unknownRemovedPaths(s.AllowPaths, o.removePaths)
	mounted, err := c.checkAllowPaths(o.allowPaths, o.newPaths, "container up", func(p string) error {
		// The path goes in --mount's comma-separated value.
		if strings.Contains(p, ",") {
			return errors.New("',' cannot be mounted")
		}
		if underDir(p, o.workspace) || underDir(o.workspace, p) {
			return errors.New("overlaps the workspace")
		}
		return nil
	})
	if err != nil {
		return err
	}
	o.mounted = mounted
	if o.mux == "" {
		o.mux = c.chooseContainerMux()
		return validateMux(o.mux, o.noAuth, o.herdrNoAuth, false)
	}
	return nil
}

// chooseContainerMux picks the container's backend the first time. The image
// has all three, so there is nothing to detect: a terminal is asked (tmux first),
// otherwise it is tmux. The choice is saved; later ups keep it unless --mux
// is given.
func (c *cli) chooseContainerMux() string {
	if !c.interactive {
		c.infof("Backend: tmux (switch with: termote container up --mux herdr)")
		return "tmux"
	}
	choice, _, _ := strings.Cut(c.choose("Terminal backend of the container:", []string{
		"tmux - one tmux session",
		"herdr - Herdr workspaces, with agent status",
		"zellij - Zellij sessions",
	}), " ")
	if choice == "herdr" || choice == "zellij" {
		return choice
	}
	return "tmux"
}

// containerPortRelease bounds the wait for the old container's port after
// rm; a test shortens it.
var containerPortRelease = 2 * time.Second

// containerUp runs the image for this version (or, from a checkout, one
// built from its Dockerfile) with the saved container settings.
func (c *cli) containerUp(args []string) error {
	o, set, err := c.parseContainerArgs(args)
	if err != nil {
		return err
	}
	// The config is read here and saved after the image is pulled or built:
	// no start, restart, update or serve's migration may save it meanwhile,
	// or one of the two would put the other's password hash back.
	unlock, err := c.holdLifecycleLock()
	if err != nil {
		return err
	}
	defer unlock()
	saved, err := c.loadConfig()
	if err != nil {
		return fmt.Errorf("cannot read %s (%v); fix or delete it, then run again", c.configFile(), err)
	}
	var prev *containerConfig
	if saved != nil {
		prev = saved.Container
	}
	if err := c.mergeContainer(&o, set, prev); err != nil {
		return err
	}
	// The username is shared with the native server, so it is not in prev.
	if !set["user"] {
		o.user = saved.authUser()
	}
	if err := validateUserName(o.user); err != nil {
		return usageError("%v", err)
	}
	// On Windows a port the registered native server is saved on is the
	// native server's: the CLI would take the container's server there for
	// the native one. A port that may move skips it instead.
	nativeOwns := func(int) bool { return false }
	if c.goos == "windows" && c.installedSupervisor() != nil {
		nativePort := c.savedPort(saved)
		nativeOwns = func(p int) bool { return p == nativePort }
	}
	autoPort := autoPortAllowed(o.portPinned, o.proxy)
	if nativeOwns(o.port) && !autoPort {
		return usageError("port %d is the registered native server's; choose another with --port", o.port)
	}
	rt := c.containerRuntime()
	if rt == "" {
		return errors.New("neither podman nor docker found; install one")
	}
	// A checkout builds unless --build=false asks for the published image.
	build := o.build || (!set["build"] && c.isCheckout())
	if build && !fileExists(filepath.Join(c.projectDir, "Dockerfile")) {
		return errors.New("--build needs a git checkout (it builds the image from its Dockerfile)")
	}
	// The container has its own password, never the native server's: one
	// saved before it had one (by an older version, which shared it) is
	// replaced by a new one.
	side := containerAuth(saved)
	auth, err := c.setupAuth(startOptions{noAuth: o.noAuth, fresh: o.fresh}, side)
	if err != nil {
		return err
	}
	bind := "127.0.0.1"
	if o.lan && c.goos != "windows" {
		bind = "0.0.0.0" // Windows maps to localhost; LAN goes through portproxy
	}
	portErr := func(err error) error {
		if !o.portPinned {
			// Not pinned, so a tunnel or a proxy keeps it where it is.
			return fmt.Errorf("port %d is in use (%v); it is not moved to a free one, since the tunnel or proxy you run points at it: stop what holds it, or choose --port and point that there", o.port, err)
		}
		return fmt.Errorf("port %d is in use (%v); is the native server running? Choose another with --port", o.port, err)
	}
	// movePort takes a free port instead of o.port, in use (cause), when it
	// may move; movedFrom is the port it had.
	movedFrom := 0
	movePort := func(cause error) error {
		if !autoPort {
			return portErr(cause)
		}
		if cause != nil {
			if err := otherUserHolds(o.port); err != nil {
				return err
			}
		}
		// Nor does it move to the native server's saved port, on any OS: the
		// native server would not start there, and the CLI would ask the
		// container through exec for what the native server answers.
		skip := func(p int) bool { return nativeOwns(p) || saved != nil && saved.Port != 0 && p == saved.Port }
		port, err := pickPort(bind, o.port, containerPort, skip)
		if err != nil {
			return err
		}
		movedFrom = cmp.Or(movedFrom, o.port)
		o.port = port
		return nil
	}
	// What can fail is checked before the running container is replaced: a
	// port other than its own now, its own port once it is removed.
	prevPort := 0
	if prev != nil {
		prevPort = prev.Port
	}
	if nativeOwns(o.port) {
		if err := movePort(nil); err != nil {
			return err
		}
	} else if o.port != prevPort {
		if err := portFreeFunc(bind, o.port); err != nil {
			if err := movePort(err); err != nil {
				return err
			}
		}
	}
	if o.tailscale != "" {
		// The server runs in the container, so no serve re-applies this at
		// boot; tailscaled keeps a --bg mapping across reboots itself.
		if err := c.setupTailscale(o.tailscale, o.port, prevPort); err != nil {
			return err
		}
	}

	// A LAN port forward left from the previous up (Windows) would keep the
	// LAN reaching the container, which then trusts a client header from
	// any source: it goes before anything is replaced, and a header is
	// refused while it stays.
	if prev != nil && prev.LAN && c.goos == "windows" && (!o.lan || o.port != prev.Port) {
		if err := c.runElevated(portProxyScript(prev.Port, false)); err != nil {
			if h := o.proxy.header(); h != "" {
				return fmt.Errorf("could not remove the LAN port forwarding of port %d (%v), so LAN machines could still set %s; run as Administrator: netsh interface portproxy delete v4tov4 listenport=%d listenaddress=0.0.0.0", prev.Port, err, h, prev.Port)
			}
			c.warnf("Could not remove the LAN port forwarding of port %d: %v", prev.Port, err)
		}
	}

	c.heading("Termote Container")
	image := containerImage + ":" + c.version
	if build {
		image = localImage
		if err := c.buildImage(rt); err != nil {
			return err
		}
	} else {
		if releaseSigned(c.version) {
			ref, err := c.signedImageRef(c.version)
			if err != nil {
				return err
			}
			image = ref
		}
		c.infof("Pulling %s...", image)
		if err := c.run.Run("", nil, rt, "pull", image); err != nil {
			return fmt.Errorf("cannot pull %s (%v); a pre-release has no image until it is published", image, err)
		}
	}

	// Replace the old container, then check the port is free for the new.
	c.run.Output("", nil, rt, "rm", "-f", containerName)
	err = portFreeFunc(bind, o.port)
	// The runtime's port proxy may let go of the old container's port a
	// moment after rm: a short wait, so that does not move it for good.
	for deadline := time.Now().Add(containerPortRelease); err != nil && o.port == prevPort && time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
		err = portFreeFunc(bind, o.port)
	}
	if err != nil {
		// The old container is gone already: a port that moves now is
		// published on Tailscale, and forwarded to the LAN, anew.
		held := o.port
		if err := movePort(err); err != nil {
			return err
		}
		if o.tailscale != "" {
			if err := c.setupTailscale(o.tailscale, o.port, held); err != nil {
				return err
			}
		}
		if prev != nil && prev.LAN && o.lan && c.goos == "windows" && prev.Port == held {
			if err := c.runElevated(portProxyScript(prev.Port, false)); err != nil {
				c.warnf("Could not remove the LAN port forwarding of port %d: %v", prev.Port, err)
			}
		}
	}
	if movedFrom != 0 {
		c.infof("%s", portMoveNote(movedFrom, o.port))
	}
	c.warnSensitiveDirs(o.workspace)
	// Docker Desktop does not create a missing bind-mount source, and Docker
	// on Linux would create it owned by root.
	if err := ensureDir(o.workspace); err != nil {
		return err
	}
	if prev != nil && prev.Tailscale != "" && prev.Tailscale != o.tailscale {
		c.removeTailscale(prev.Tailscale, prev.Port)
	}
	hosts := computeAllowedHosts(o.lan, o.tailscale, o.proxy.cloudflare, o.allowHosts, c.localIPv4s())
	// --no-auth gives the container no hash either: code in it could guess
	// the password from one offline.
	passHash := auth.hash
	if o.noAuth {
		passHash = ""
	}
	if err := c.runContainer(rt, image, bind, o, passHash, hosts); err != nil {
		return err
	}

	cfg := savedConfig{}
	if saved != nil {
		cfg = *saved
	}
	cfg.User = o.user
	// --no-auth runs the container without a password but keeps its saved
	// one; the native server's is never touched here.
	cfg.Container = &containerConfig{LAN: o.lan, NoAuth: o.noAuth, Port: o.port, PortPinned: o.portPinned, Tailscale: o.tailscale,
		Cloudflare: o.proxy.cloudflare, ProxyClientHeader: o.proxy.proxyHeader, AllowHosts: o.allowHosts, AllowPaths: o.allowPaths,
		Workspace: o.workspace, Mux: o.mux, HerdrAllowNoAuth: o.herdrNoAuth, PasswordHash: auth.hash, legacyPassword: auth.legacy}
	if err := c.saveConfig(cfg); err != nil {
		c.warnf("Could not save the container settings: %v", err)
	}
	if o.lan && c.goos == "windows" {
		c.setupPortProxy(o.port)
	}
	version := c.version
	if build {
		version = cliVersion
	}
	if err := c.waitForContainer(version, containerStartWait); err != nil {
		return fmt.Errorf("the container started but the server does not answer (%v); see: termote container logs", err)
	}
	if rt == "podman" && c.goos == "linux" {
		c.infof("Podman has no daemon to restart the container after a reboot; to keep it, run it as a Quadlet unit (see: https://docs.podman.io/en/latest/markdown/podman-systemd.unit.5.html)")
	}
	c.infof("Container running (%s, image %s)", rt, image)
	c.showAccessInfo(startOptions{container: true, lan: o.lan, noAuth: o.noAuth, port: o.port, tailscale: o.tailscale, proxy: o.proxy, mux: o.mux, user: o.user, allowHosts: o.allowHosts, allowPaths: o.mounted}, auth)
	if o.proxy.cloudflare != "" {
		c.reportCloudflareAccess(o.proxy.cloudflare)
	}
	// A container an older version ran had the native server's password.
	if auth.newPass() && prev != nil && side.hash == "" && side.legacy == "" && !side.unreadable {
		c.infof("The container now has its own password, apart from the native server's, which is unchanged: browsers signed in to the container with the password must sign in again, and devices paired with the container must be paired again (the native server's browsers and devices are unaffected)")
		if saved.hasPassword() {
			c.infof("Code that ran in the container could read the password it shared with the native server; to change that one: termote start --fresh")
		}
	}
	// The username is shared: the native server takes a new one at its next
	// restart.
	if saved != nil && saved.Port != 0 && o.user != saved.authUser() {
		c.infof("The native server shares this username; it takes it at its next restart (termote restart)")
	}
	return nil
}

// runContainer starts the container. The password's hash (the container
// never gets the password itself: code running there could read it) and the
// settings are named with -e but their values come from the environment of
// the docker/podman process: never on a command line (ps shows those to
// every user) and never in a file.
func (c *cli) runContainer(rt, image, bind string, o containerOptions, passHash string, hosts []string) error {
	env := environ(map[string]string{
		"NO_AUTH":                     strconv.FormatBool(o.noAuth),
		"TERMOTE_USER":                o.user,
		"TERMOTE_PASS_HASH":           passHash,
		"TERMOTE_ALLOWED_HOSTS":       strings.Join(hosts, ","),
		"TERMOTE_MUX":                 o.mux,
		"TERMOTE_HERDR_ALLOW_NO_AUTH": strconv.FormatBool(o.herdrNoAuth),
		"TERMOTE_WORKSPACE_HOME":      c.workspaceHome(o.workspace),
		// The CLI reaches the server through it (container_socket.go).
		"TERMOTE_CONTAINER_CLI_SOCKET_DIR": containerCLISocketDir,
	})
	// Set only without --lan (see mergeContainer): the port is then
	// published on loopback, and the server trusts the header from any
	// source.
	if h := o.proxy.header(); h != "" {
		env = append(env, "TERMOTE_PROXY_CLIENT_HEADER="+h)
	}
	places, mounts := containerPlaces(o.mounted)
	if len(places) > 0 {
		b, err := json.Marshal(places)
		if err != nil {
			return err
		}
		env = append(env, "TERMOTE_PLACES="+string(b))
	}
	args := []string{"run", "-d", "--name", containerName, "--restart", "unless-stopped",
		"-p", fmt.Sprintf("%s:%d:%d", bind, o.port, containerPort),
		"--mount", "type=bind,src=" + o.workspace + ",dst=" + containerWorkspace, "-w", containerWorkspace,
		// Paired devices and push subscriptions outlive the container.
		"--mount", "type=volume,src=" + containerStateVolume() + ",dst=/home/termote/.local/state",
		"-e", "NO_AUTH", "-e", "TERMOTE_USER", "-e", "TERMOTE_PASS_HASH", "-e", "TERMOTE_ALLOWED_HOSTS",
		"-e", "TERMOTE_MUX", "-e", "TERMOTE_HERDR_ALLOW_NO_AUTH", "-e", "TERMOTE_WORKSPACE_HOME", "-e", "TERMOTE_CONTAINER_CLI_SOCKET_DIR"}
	args = append(args, mounts...)
	if len(places) > 0 {
		args = append(args, "-e", "TERMOTE_PLACES")
	}
	if o.proxy.header() != "" {
		args = append(args, "-e", "TERMOTE_PROXY_CLIENT_HEADER")
	}
	args = append(args, c.containerUserArgs(rt)...)
	if _, err := c.run.Output("", env, rt, append(args, image)...); err != nil {
		return fmt.Errorf("%s run %s: %w", rt, image, withStderr(err))
	}
	return nil
}

// containerPlaces mounts each host folder at /places/<id>-<name>: the id is
// the host path's, so a mount never moves when another Place is removed.
// The server inside gets the host ids and names with the mount paths.
func containerPlaces(hostPaths []string) ([]placeSpec, []string) {
	var places []placeSpec
	var mounts []string
	for _, s := range placeSpecs(hostPaths) {
		dst := path.Join(containerPlacesDir, s.ID+"-"+placeMountName(filepath.Base(s.Path)))
		mounts = append(mounts, "--mount", "type=bind,src="+s.Path+",dst="+dst)
		places = append(places, placeSpec{ID: s.ID, Name: s.Name, Path: dst})
	}
	return places, mounts
}

// placeMountName keeps [A-Za-z0-9._-] of a folder name, the rest as '_'.
func placeMountName(name string) string {
	return strings.Map(func(r rune) rune {
		if r < 128 && (r == '.' || r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '_'
	}, name)
}

// withStderr adds what a command that exited with an error wrote to stderr:
// its exit status alone does not say why (podman: "statfs /users/a: no such
// file or directory").
func withStderr(err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if msg := strings.TrimSpace(string(ee.Stderr)); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
	}
	return err
}

// diskSpelling is p with each name spelled as its directory lists it, so a
// workspace typed in another case (/users/a for /Users/a on macOS) is mounted
// by its own name: a container runtime's VM shares /Users and compares names
// with case. A name the directory does not list exactly takes the one entry
// equal to it without case; with none or several, or a directory that cannot
// be read, it is kept. The first name that does not exist ends the walk.
func diskSpelling(p string) string {
	p = filepath.Clean(p)
	vol := filepath.VolumeName(p)
	sep := string(filepath.Separator)
	out := vol + sep
	rest := strings.TrimPrefix(p[len(vol):], sep)
	if rest == "" {
		return p
	}
	names := strings.Split(rest, sep)
	for i, name := range names {
		if _, err := os.Lstat(filepath.Join(out, name)); err != nil {
			return filepath.Join(append([]string{out}, names[i:]...)...)
		}
		if entries, err := os.ReadDir(out); err == nil &&
			!slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == name }) {
			var folded []string
			for _, e := range entries {
				if strings.EqualFold(e.Name(), name) {
					folded = append(folded, e.Name())
				}
			}
			if len(folded) == 1 {
				name = folded[0]
			}
		}
		out = filepath.Join(out, name)
	}
	return out
}

// containerStateVolume names the volume holding the container's state dir
// (paired devices, push), so a new container (`container up`, `update`)
// keeps it. It carries the uid: two users of one rootful daemon keep apart.
func containerStateVolume() string {
	if uid := os.Getuid(); uid >= 0 {
		return "termote-state-" + strconv.Itoa(uid)
	}
	return "termote-state"
}

// removeContainerStateVolume deletes the state volume, if a runtime has one
// (`uninstall --purge`). In use by a container, it stays and the user is
// told how to free it.
func (c *cli) removeContainerStateVolume() {
	rt := c.containerRuntime()
	if rt == "" {
		return
	}
	vol := containerStateVolume()
	if _, err := c.run.Output("", nil, rt, "volume", "inspect", vol); err != nil {
		return
	}
	if _, err := c.run.Output("", nil, rt, "volume", "rm", vol); err != nil {
		c.warnf("Could not remove the container's state volume %s (stop the container first: termote container down): %v", vol, err)
		return
	}
	c.infof("Removed the container's state volume %s", vol)
}

// containerUserArgs makes the workspace writable from the container. A
// rootful runtime runs as the user's uid:gid. Rootless, the user's uid is
// root inside the container, so --user would map to a sub-uid that cannot
// write the workspace: podman keeps the uid with keep-id, and rootless
// Docker runs as the container's root, which is the user on the host.
func (c *cli) containerUserArgs(rt string) []string {
	uid, gid := os.Getuid(), os.Getgid()
	if uid < 0 || gid < 0 { // Windows
		return nil
	}
	switch rt {
	case "podman":
		if out, err := c.run.Output("", nil, rt, "info", "--format", "{{.Host.Security.Rootless}}"); err == nil && strings.TrimSpace(string(out)) == "true" {
			return []string{"--userns=keep-id"}
		}
	case "docker":
		if out, err := c.run.Output("", nil, rt, "info", "--format", "{{.SecurityOptions}}"); err == nil && strings.Contains(string(out), "rootless") {
			return nil
		}
	}
	return []string{"--user", strconv.Itoa(uid) + ":" + strconv.Itoa(gid)}
}

// buildImage builds the image from the checkout: the PWA, then the Linux
// binary that embeds it, then the Dockerfile.
func (c *cli) buildImage(rt string) error {
	if err := c.setupPWA(false); err != nil {
		return err
	}
	if err := c.buildImageBinary(); err != nil {
		return err
	}
	c.infof("Building the image %s...", localImage)
	if err := c.run.Run(c.projectDir, nil, rt, "build", "-t", localImage, "."); err != nil {
		return fmt.Errorf("%s build: %w", rt, err)
	}
	return nil
}

// buildImageBinary compiles the Linux binary the Dockerfile copies, with the
// PWA build embedded.
func (c *cli) buildImageBinary() error {
	name := "termote-linux-" + c.goarch
	c.infof("Building the server (linux/%s)...", c.goarch)
	env := environ(map[string]string{"CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": c.goarch})
	if err := c.run.Run(filepath.Join(c.projectDir, "server"), env, "go", "build", "-ldflags=-s -w", "-o", name, "."); err != nil {
		return fmt.Errorf("build server: %w", err)
	}
	return nil
}

func (c *cli) containerDown(args []string) error {
	if _, err := parseArgs(c.newFlagSet("container down"), args); err != nil {
		return flagErr(err)
	}
	rt := c.containerRuntime()
	if rt == "" {
		return errors.New("neither podman nor docker found")
	}
	if _, err := c.run.Output("", nil, rt, "rm", "-f", containerName); err != nil {
		c.infof("No container named %s", containerName)
	} else {
		c.infof("Container removed")
	}
	saved, _ := c.loadConfig()
	if saved != nil && saved.Container != nil {
		c.removeTailscale(saved.Container.Tailscale, saved.Container.Port)
		if saved.Container.LAN && c.goos == "windows" {
			if err := c.runElevated(portProxyScript(saved.Container.Port, false)); err != nil {
				c.warnf("Could not remove LAN port forwarding: %v", err)
			}
		}
	}
	return nil
}

func (c *cli) containerLogs(args []string) error {
	var follow bool
	fs := c.newFlagSet("container logs")
	fs.BoolVar(&follow, "f", false, "")
	fs.BoolVar(&follow, "follow", false, "")
	if _, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	}
	rt := c.containerRuntime()
	if rt == "" {
		return errors.New("neither podman nor docker found")
	}
	a := []string{"logs", "--tail", strconv.Itoa(defaultLogLines)}
	if follow {
		a = append(a, "-f")
	}
	return c.run.Run("", nil, rt, append(a, containerName)...)
}

func (c *cli) containerStatus(args []string) error {
	if _, err := parseArgs(c.newFlagSet("container status"), args); err != nil {
		return flagErr(err)
	}
	rt := c.containerRuntime()
	if rt == "" {
		return errors.New("neither podman nor docker found")
	}
	c.heading("Termote Container")
	out, err := c.run.Output("", nil, rt, "ps", "-a", "--filter", "name=^"+containerName+"$", "--format", "{{.Status}}\t{{.Image}}")
	state := strings.TrimSpace(string(out))
	if err != nil || state == "" {
		fmt.Fprintf(c.out, "  %s no container (run: termote container up)\n\n", c.paint(ansiRed, "[--]"))
		return &exitError{code: 1}
	}
	status, image, _ := strings.Cut(state, "\t")
	fmt.Fprintf(c.out, "  Runtime: %s\n  Image: %s\n  State: %s\n", rt, image, status)
	saved, _ := c.loadConfig()
	if saved == nil || saved.Container == nil {
		fmt.Fprintln(c.out)
		return nil
	}
	port := saved.Container.Port
	// Through exec (containerRequest): no password goes anywhere.
	resp, code := c.containerRequest(http.MethodGet, "/api/mux/health", nil)
	h := decodeHealth(resp, code)
	if code == 200 {
		fmt.Fprintf(c.out, "  %s server :%d - %s (v%s)\n", c.paint(ansiGreen, "[OK]"), port, h.Status, h.Version)
		if h.Devices != nil && !*h.Devices {
			fmt.Fprintf(c.out, "  %s device pairing is off: the state volume %s is not usable (see the container's log)\n", c.paint(ansiYellow, "[!!]"), containerStateVolume())
		}
		fmt.Fprintln(c.out)
		return nil
	}
	fmt.Fprintf(c.out, "  %s server :%d - %s\n\n", c.paint(ansiRed, "[--]"), port, describeCode(code))
	return &exitError{code: 1}
}

// describeCode names an HTTP status from fetchHealth.
func describeCode(code int) string {
	switch code {
	case 0:
		return "not answering"
	case 401:
		return "running (it asked for a password, which the CLI does not send)"
	case healthNoSocket:
		return noSocketMsg
	case healthOldContainer:
		return oldContainerMsg
	case healthUntrusted:
		return untrustedListenerMsg
	case healthUnverified:
		return unverifiedListenerMsg
	}
	return "HTTP " + strconv.Itoa(code)
}

// webuiDist is where the PWA build is copied before `go build` embeds it.
func (c *cli) webuiDist() string {
	return filepath.Join(c.projectDir, "server", "webui", "dist")
}

// setupPWA builds the PWA in a checkout and copies it where the server build
// embeds it. A release binary already carries it.
func (c *cli) setupPWA(release bool) error {
	if release {
		return nil
	}
	if err := c.run.Run(c.projectDir, nil, "pnpm", "install", "--frozen-lockfile", "--filter", "termote..."); err != nil {
		return fmt.Errorf("pnpm install: %w", err)
	}
	if err := c.run.Run(c.projectDir, nil, "pnpm", "--filter", "termote", "build"); err != nil {
		return fmt.Errorf("PWA build: %w", err)
	}
	return syncPWABuild(filepath.Join(c.projectDir, "pwa", "dist"), c.webuiDist())
}

// syncPWABuild replaces everything in dst but .gitkeep with a copy of src, so
// stale hashed assets are never embedded again.
func syncPWABuild(src, dst string) error {
	if !fileExists(filepath.Join(src, "index.html")) {
		return fmt.Errorf("PWA build not found in %s", src)
	}
	entries, err := os.ReadDir(dst)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		if e.Name() == ".gitkeep" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return os.CopyFS(dst, os.DirFS(src))
}

// computeAllowedHosts is the container's TERMOTE_ALLOWED_HOSTS: LAN
// addresses with --lan, the Tailscale and Cloudflare names and the
// --allow-host names. The server always adds loopback. (A native server
// checks its own local address instead of a LAN list.)
func computeAllowedHosts(lan bool, ts, cloudflare string, allowHosts, lanIPs []string) []string {
	var hosts []string
	add := func(h string) {
		h = strings.ToLower(h)
		if h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	if lan {
		for _, ip := range lanIPs {
			add(ip)
		}
	}
	if ts != "" {
		host, _ := splitTailscale(ts)
		add(host)
	}
	add(cloudflare)
	for _, h := range allowHosts {
		add(h)
	}
	return hosts
}

// localIPv4s lists the non-loopback, non-link-local IPv4 addresses of the
// interfaces that are up.
func localIPv4s() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var ips []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip.IsLinkLocalUnicast() || ip.IsLoopback() {
				continue
			}
			ips = append(ips, ip.String())
		}
	}
	return ips
}

// containerRunning says the runtime reports the termote container running.
func (c *cli) containerRunning() bool {
	rt := c.containerRuntime()
	if rt == "" {
		return false
	}
	out, err := c.run.Output("", nil, rt, "ps", "--filter", "name=^"+containerName+"$", "--filter", "status=running", "--format", "{{.Names}}")
	return err == nil && strings.TrimSpace(string(out)) == containerName
}

// containerRuntime prefers podman, the lighter of the two.
func (c *cli) containerRuntime() string {
	for _, rt := range []string{"podman", "docker"} {
		if _, err := c.run.LookPath(rt); err == nil {
			return rt
		}
	}
	return ""
}

// workspaceHome is where the host user's home dir sits inside the workspace,
// '/'-separated ("." for the workspace itself), through symlinks, or "" when
// the workspace does not hold it: the server in the container then shows a
// view-only client nothing of that dir (TERMOTE_WORKSPACE_HOME).
func (c *cli) workspaceHome(workspace string) string {
	home := c.home
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	if real, err := filepath.EvalSymlinks(workspace); err == nil {
		workspace = real
	}
	if !underDir(workspace, home) {
		return ""
	}
	if rel, err := filepath.Rel(workspace, home); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	// underDir matched without case (/users/a holds /Users/a on macOS): as
	// many of home's own trailing names as the folded path has below it.
	rel, err := filepath.Rel(strings.ToLower(workspace), strings.ToLower(home))
	if err != nil || rel == "." {
		return "."
	}
	n := len(strings.Split(rel, string(filepath.Separator)))
	names := strings.Split(filepath.Clean(home), string(filepath.Separator))
	return strings.Join(names[len(names)-n:], "/")
}

func (c *cli) warnSensitiveDirs(workspace string) {
	var found []string
	for _, d := range []string{".ssh", ".gnupg", ".aws", filepath.Join(".config", "gcloud")} {
		if isDir(filepath.Join(workspace, d)) {
			found = append(found, d)
		}
	}
	if len(found) > 0 {
		c.warnf("WORKSPACE contains sensitive directories: %s", strings.Join(found, ", "))
		c.warnf("These will be accessible inside the container. Consider using a subdirectory.")
	}
}

// runElevated runs a PowerShell script through a UAC prompt. The script is
// passed as -EncodedCommand so no quoting survives two shells.
func (c *cli) runElevated(script string) error {
	outer := "Start-Process powershell -Verb RunAs -Wait -WindowStyle Hidden -ArgumentList '-NoProfile','-EncodedCommand','" + encodePowerShell(script) + "'"
	return c.run.Run("", nil, "powershell", "-NoProfile", "-Command", outer)
}

// encodePowerShell encodes a script for -EncodedCommand: base64 of UTF-16LE.
func encodePowerShell(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(u))
	for i, r := range u {
		b[2*i], b[2*i+1] = byte(r), byte(r>>8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func portProxyScript(port int, add bool) string {
	p := strconv.Itoa(port)
	s := "netsh interface portproxy delete v4tov4 listenport=" + p + " listenaddress=0.0.0.0 2>$null; " +
		"netsh advfirewall firewall delete rule name='Termote LAN' 2>$null"
	if add {
		s += "; netsh interface portproxy add v4tov4 listenport=" + p + " listenaddress=0.0.0.0 connectport=" + p + " connectaddress=127.0.0.1" +
			"; netsh advfirewall firewall add rule name='Termote LAN' dir=in action=allow protocol=tcp localport=" + p
	}
	return s
}

func (c *cli) setupPortProxy(port int) {
	c.infof("Setting up LAN port forwarding (netsh portproxy, needs Administrator)...")
	if err := c.runElevated(portProxyScript(port, true)); err != nil {
		c.warnf("LAN port forwarding failed (%v). Run as Administrator:", err)
		c.warnf("  netsh interface portproxy add v4tov4 listenport=%d listenaddress=0.0.0.0 connectport=%d connectaddress=127.0.0.1", port, port)
		c.warnf("  netsh advfirewall firewall add rule name=\"Termote LAN\" dir=in action=allow protocol=tcp localport=%d", port)
	}
}

// waitForContainer waits until the container's server reports ok for version
// (any when empty), through containerRequest, or timeout passes. An old image
// is reported at once: it never answers socket-request.
func (c *cli) waitForContainer(version string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	last := "no answer"
	for time.Now().Before(deadline) {
		resp, code := c.containerRequest(http.MethodGet, "/api/mux/health", nil)
		h := decodeHealth(resp, code)
		switch {
		case code == healthOldContainer:
			return errors.New(oldContainerMsg)
		case code == http.StatusOK && (h.Status == "ok" || h.Status == "degraded") && (version == "" || h.Version == version):
			return nil
		case code == http.StatusOK:
			last = fmt.Sprintf("version %s, status %q", h.Version, h.Status)
		case code != 0:
			last = describeCode(code)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("no healthy answer within %s (%s)", timeout, last)
}
