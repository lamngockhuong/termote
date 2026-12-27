package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"text/tabwriter"
	"time"
)

// `termote machine` adds the machines this Termote reaches over SSH, lists,
// checks, disables and removes them. Only this CLI changes the list: the PWA picks a
// machine by its id and never sees its alias. See machine_store.go.

func (c *cli) machinesFile() string { return filepath.Join(c.configDir(), "machines.json") }

// machineSSHDir holds Termote's own key and known_hosts, under the config
// dir that uninstall --purge removes.
func (c *cli) machineSSHDir() string { return filepath.Join(c.configDir(), "ssh") }

func (c *cli) machineSSHPaths() sshPaths {
	return sshPaths{
		Key:        filepath.Join(c.machineSSHDir(), "id_ed25519"),
		KnownHosts: filepath.Join(c.machineSSHDir(), "known_hosts"),
	}
}

// interact runs argv at the user's terminal (Interact).
func (c *cli) interact(input string, argv []string) ([]byte, error) {
	return c.run.Interact(input, argv[0], argv[1:]...)
}

func (c *cli) cmdMachine(args []string) error {
	if len(args) == 0 {
		return c.machineList(nil)
	}
	switch args[0] {
	case "add":
		return c.machineAdd(args[1:])
	case "list", "ls":
		return c.machineList(args[1:])
	case "remove", "rm":
		return c.machineRemove(args[1:])
	case "disable":
		return c.machineSetDisabled(args[1:], true)
	case "enable":
		return c.machineSetDisabled(args[1:], false)
	case "status":
		return c.machineStatusCmd(args[1:])
	case "import":
		return c.machineImport(args[1:])
	case "whereami":
		return c.machineWhereami()
	case "user-key":
		return c.machineUserKey(args[1:])
	case "ssh-hosts":
		return c.machineSSHHosts(args[1:])
	case "update":
		return c.machineUpdate(args[1:])
	}
	return usageError("unknown machine command: %s (use: add, list, remove, disable, enable, status, update, import --herdr, user-key, ssh-hosts)", args[0])
}

// machineAddOpts are the flags of machine add.
type machineAddOpts struct {
	label, remoteExe, remoteSocketDir string
	printKey, noCheck, yes            bool
	// scan only reads the host's keys (--scan-host-key), dryRun only checks
	// (--dry-run), asJSON prints either as JSON (cli_machine_consent.go).
	scan, dryRun, asJSON bool
	// hostKeys are the fingerprints the user accepted (--host-key): the add
	// then asks nothing, and does only what the --allow-* flags agree to.
	hostKeys                  stringList
	allowKey                  bool
	allowInstall, allowUpdate string
}

func (c *cli) machineAdd(args []string) error {
	var o machineAddOpts
	fs := c.newFlagSet("machine add")
	fs.StringVar(&o.label, "label", "", "")
	fs.StringVar(&o.remoteExe, "remote-exe", "", "")
	fs.StringVar(&o.remoteSocketDir, "remote-socket-dir", "", "")
	fs.BoolVar(&o.printKey, "print-key", false, "")
	fs.BoolVar(&o.noCheck, "no-check", false, "")
	fs.BoolVar(&o.yes, "yes", false, "")
	fs.BoolVar(&o.scan, "scan-host-key", false, "")
	fs.BoolVar(&o.dryRun, "dry-run", false, "")
	fs.BoolVar(&o.asJSON, "json", false, "")
	fs.Var(&o.hostKeys, "host-key", "")
	fs.BoolVar(&o.allowKey, "allow-key", false, "")
	fs.StringVar(&o.allowInstall, "allow-install", "", "")
	fs.StringVar(&o.allowUpdate, "allow-update", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError("usage: termote machine add <ssh alias> [--label <name>] [--print-key] [--no-check]\n" +
			"       termote machine add <ssh alias> --scan-host-key [--json]\n" +
			"       termote machine add <ssh alias> --host-key <fingerprint> [--dry-run [--json]] [--allow-key] [--allow-install <version>] [--allow-update <version>]")
	}
	if err := o.checkFlags(); err != nil {
		return usageError("%v", err)
	}
	switch {
	case o.scan:
		return c.machineScan(pos[0], o)
	case o.dryRun:
		return c.machineAddDryRun(pos[0], o)
	}
	return c.addMachine(pos[0], o)
}

// machineAddCheck checks what machine add can check without the network:
// the alias and label (o.label defaults to the alias), the list's room, the
// OpenSSH tools. It returns the list.
func (c *cli) machineAddCheck(alias string, o *machineAddOpts) ([]machineRecord, error) {
	if err := validAlias(alias); err != nil {
		return nil, usageError("%v", err)
	}
	if o.label == "" {
		o.label = alias
	}
	if err := validLabel(o.label); err != nil {
		return nil, usageError("%v", err)
	}
	// termote agents names a machine's pane or job as <machine>::<pane>.
	if strings.Contains(o.label, machineSep) {
		return nil, usageError("invalid label %q: %q separates a machine from a pane in termote agents; choose another (--label)", o.label, machineSep)
	}
	list, err := storedMachines(c.machinesFile())
	if err != nil {
		return nil, err
	}
	for _, m := range list {
		if m.Alias == alias || m.Label == o.label {
			if m.Disabled {
				return nil, fmt.Errorf("a machine named %q is already added, but disabled (enable it: termote machine enable %s)", o.label, m.ID)
			}
			return nil, fmt.Errorf("a machine named %q is already added (remove it first: termote machine remove %s)", o.label, m.Label)
		}
	}
	if len(list) >= maxMachines {
		return nil, fmt.Errorf("at most %d machines can be added", maxMachines)
	}
	for _, tool := range []string{"ssh", "ssh-keygen"} {
		if _, err := c.run.LookPath(tool); err != nil {
			return nil, fmt.Errorf("%s was not found: install the OpenSSH client", tool)
		}
	}
	return list, nil
}

func (c *cli) addMachine(alias string, o machineAddOpts) (err error) {
	if _, err := c.machineAddCheck(alias, &o); err != nil {
		return err
	}
	var pinned scannedKey
	if o.pinned() {
		// The key the machine offers now, before anything is written.
		if pinned, err = c.pinHostKey(alias, o.hostKeys); err != nil {
			return err
		}
	}
	pub, err := c.ensureMachineKey()
	if err != nil {
		return err
	}
	id, err := newMachineID()
	if err != nil {
		return err
	}
	rec := machineRecord{ID: id, Label: o.label, Alias: alias, AddedAt: time.Now().UTC()}
	paths := c.machineSSHPaths()
	sshCfg := c.sshConfigOf(alias)
	c.warnProxy(alias, sshCfg)
	defer func() {
		// Not added: the host's lines, copied, learnt or pinned, go with it.
		if err != nil {
			c.forgetMachineHost(paths.KnownHosts, rec.ID)
		}
	}()
	if o.pinned() {
		if err := writePinnedHostKey(paths.KnownHosts, rec.ID, pinned); err != nil {
			return err
		}
	} else {
		c.seedHostKeys(alias, sshCfg, paths.KnownHosts, rec.ID)
	}

	// The user's own ssh: OpenSSH asks about the host key (saved in
	// Termote's known_hosts), then Termote there says where it lives.
	if o.remoteExe != "" {
		rec.RemoteExe = strings.ReplaceAll(o.remoteExe, `\`, "/")
		rec.SocketDir = o.remoteSocketDir
		rec.RemoteOS = "linux"
		if winAbsRe.MatchString(rec.RemoteExe) {
			rec.RemoteOS, rec.SocketDir = "windows", ""
		}
		if err := checkMachineRecord(rec); err != nil {
			return usageError("%v", err)
		}
		c.stepf("ssh", "Connecting to %s to learn its host key", alias)
		if _, err := c.interact("", sshUserArgv(paths.KnownHosts, rec, "exit")); err != nil {
			return fmt.Errorf("ssh %s failed: %v", alias, err)
		}
	} else {
		w, err := c.findRemoteTermote(alias, rec, paths, o)
		if err != nil {
			return err
		}
		rec.RemoteExe, rec.SocketDir, rec.RemoteOS = w.Exe, w.SocketDir, w.OS
		if !w.Native {
			c.warnf("Termote on %s has no saved config: run 'termote start' there (container mode cannot be reached)", alias)
		}
		if w.APIVersion != 0 && w.APIVersion != apiVersion {
			c.warnf("Termote on %s speaks API %d, this one %d: update the older one", alias, w.APIVersion, apiVersion)
		}
	}

	line := authorizedKeyLine(rec, pub)
	if o.printKey || rec.RemoteOS == "windows" {
		if o.pinned() {
			return errWindowsPinned
		}
		c.printKeyLine(alias, rec, line)
	} else {
		if err := c.agree(o, keyQuestion(alias)); errors.Is(err, errDeclined) {
			return errors.New("not added: the key was not installed (use --print-key to install it yourself)")
		} else if err != nil {
			return err
		}
		c.stepf("ssh", "Installing the key on %s", alias)
		if _, err := c.userSSH(o, line+"\n", paths.KnownHosts, rec, installKeyScript); err != nil {
			return fmt.Errorf("installing the key on %s failed: %v", alias, err)
		}
	}

	if !o.noCheck {
		if err := c.checkMachine(rec); err != nil {
			return fmt.Errorf("%s: %v; not added (fix it and add again, or add with --no-check)", alias, machineCheckHint(err))
		}
		c.infof("%s answers", alias)
	}
	// Read again: the add may have taken minutes.
	if err := changeMachines(c.machinesFile(), func(list []machineRecord) ([]machineRecord, error) {
		for _, m := range list {
			if m.Alias == alias || m.Label == rec.Label {
				return nil, fmt.Errorf("a machine named %q was added meanwhile", m.Label)
			}
		}
		return append(list, rec), nil
	}); err != nil {
		return err
	}
	c.infof("Added %s (id %s)", rec.Label, rec.ID)
	c.reloadMachines()
	return nil
}

// userSSH runs command on the machine with the user's own ssh: at the
// terminal, or for a pinned add without any prompt.
func (c *cli) userSSH(o machineAddOpts, input, kh string, rec machineRecord, command string) ([]byte, error) {
	if o.pinned() {
		return c.interact(input, sshPinnedUserArgv(kh, rec, command))
	}
	return c.interact(input, sshUserArgv(kh, rec, command))
}

// whereamiOn asks Termote on the machine where it lives (whereamiScript).
func (c *cli) whereamiOn(alias string, rec machineRecord, paths sshPaths, o machineAddOpts) (whereami, error) {
	out, err := c.userSSH(o, "", paths.KnownHosts, rec, whereamiScript)
	w, perr := parseWhereami(out)
	// The script exits 3 or 4 after saying Termote is missing or too old:
	// that answer came from the machine, so it wins over ssh's exit status.
	if errors.Is(perr, errTermoteNotFound) || errors.Is(perr, errTermoteTooOld) {
		return w, perr
	}
	if perr != nil && err != nil {
		return w, fmt.Errorf("ssh %s failed: %v (a Windows machine: add it with --remote-exe <path of termote.exe> --print-key)", alias, err)
	}
	return w, perr
}

// findRemoteTermote finds Termote on a Unix machine. Where it is missing,
// it offers to install this release there and start it; where it is older
// than this one, to update it. Both run the machine's own installer or
// Termote, over the user's ssh, after a yes (--yes, or for a pinned add the
// flag that agrees to that question).
func (c *cli) findRemoteTermote(alias string, rec machineRecord, paths sshPaths, o machineAddOpts) (whereami, error) {
	c.stepf("ssh", "Connecting to %s to find Termote there", alias)
	w, err := c.whereamiOn(alias, rec, paths, o)
	pin := c.pinVersion()
	switch {
	case errors.Is(err, errTermoteNotFound):
		q := installQuestion(alias, pin)
		if aerr := c.agree(o, q); errors.Is(aerr, errDeclined) {
			return w, fmt.Errorf("%s: %w", alias, err)
		} else if aerr != nil {
			return w, aerr
		}
		what := "the latest Termote"
		if pin != "" {
			what = "Termote " + pin
		}
		c.stepf("ssh", "Installing %s on %s", what, alias)
		if _, err := c.userSSH(o, "", paths.KnownHosts, rec, remoteInstallScript(pin)); err != nil {
			return w, fmt.Errorf("installing Termote on %s failed: %v", alias, err)
		}
		if w, err = c.whereamiOn(alias, rec, paths, o); err != nil {
			return w, fmt.Errorf("%s: %w", alias, err)
		}
		// Started even when a saved config is there: one left by an
		// uninstall without --purge says nothing runs, and a Termote
		// just installed cannot be running yet. start keeps its options.
		c.stepf("ssh", "Starting Termote on %s", alias)
		if _, err := c.userSSH(o, "", paths.KnownHosts, rec, remoteExeScript(w.Exe, "start")); err != nil {
			return w, fmt.Errorf("starting Termote on %s failed: %v (run 'termote start' there)", alias, err)
		}
		return c.whereamiOn(alias, rec, paths, o)
	case errors.Is(err, errTermoteTooOld):
		// Too old for whereami, so too old for the bridge: it has to be
		// updated before it can be added.
		old := "an older version"
		if w.Version != "" {
			old = w.Version
		}
		if pin == "" || w.Exe == "" {
			return w, errTooOldNoUpdate(alias, old)
		}
		if aerr := c.agree(o, tooOldQuestion(alias, old, pin)); errors.Is(aerr, errDeclined) {
			return w, errTooOldNoUpdate(alias, old)
		} else if aerr != nil {
			return w, aerr
		}
		c.stepf("ssh", "Updating Termote on %s to %s", alias, pin)
		if _, err := c.userSSH(o, "", paths.KnownHosts, rec, remoteExeScript(w.Exe, "update", "--version", pin)); err != nil {
			return w, fmt.Errorf("updating Termote on %s failed: %v (update it there, then add it again)", alias, err)
		}
		if w, err = c.whereamiOn(alias, rec, paths, o); err != nil {
			return w, fmt.Errorf("%s: %w", alias, err)
		}
		return w, nil
	case err != nil:
		return w, err
	}
	older := pin != "" && versionRe.MatchString(w.Version) && compareVersions(w.Version, pin) < 0
	if older && w.NoUpdate {
		// A checkout or a Homebrew install there: termote update refuses it.
		c.infof("Termote on %s is %s, this one %s (update it there)", alias, w.Version, pin)
		return w, nil
	}
	if !older {
		return w, nil
	}
	if aerr := c.agree(o, olderQuestion(alias, w.Version, pin)); errors.Is(aerr, errDeclined) {
		return w, nil
	} else if aerr != nil {
		return w, aerr
	}
	c.stepf("ssh", "Updating Termote on %s to %s", alias, pin)
	if _, err := c.userSSH(o, "", paths.KnownHosts, rec, remoteExeScript(w.Exe, "update", "--version", pin)); err != nil {
		c.warnf("updating Termote on %s failed: %v", alias, err)
		return w, nil
	}
	return c.whereamiOn(alias, rec, paths, o)
}

// printKeyLine prints the line to install by hand.
func (c *cli) printKeyLine(alias string, rec machineRecord, line string) {
	c.heading("Key for " + alias)
	if rec.RemoteOS == "windows" {
		fmt.Fprintln(c.out, "Add this line to the account's .ssh\\authorized_keys on the machine, or for an administrator")
		fmt.Fprintln(c.out, "to C:\\ProgramData\\ssh\\administrators_authorized_keys:")
	} else {
		fmt.Fprintln(c.out, "Add this line to ~/.ssh/authorized_keys on the machine:")
	}
	fmt.Fprintf(c.out, "\n%s\n\n", line)
}

// ensureMachineKey makes Termote's key the first time and returns its
// public half. The private key is never printed.
func (c *cli) ensureMachineKey() (string, error) {
	p := c.machineSSHPaths()
	if err := os.MkdirAll(c.machineSSHDir(), 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(c.machineSSHDir(), 0o700); err != nil {
		return "", err
	}
	if !fileExists(p.Key) {
		host, _ := os.Hostname()
		if host == "" {
			host = "host"
		}
		argv := sshKeygenArgv(p.Key, "termote@"+host)
		if _, err := c.run.Output("", nil, argv[0], argv[1:]...); err != nil {
			return "", fmt.Errorf("ssh-keygen failed: %v", err)
		}
	}
	pub, err := os.ReadFile(p.Key + ".pub")
	if err != nil {
		return "", err
	}
	if publicKeyBlob(string(pub)) == "" {
		return "", fmt.Errorf("%s.pub is not a public key", p.Key)
	}
	return strings.TrimSpace(string(pub)), nil
}

// sshConfigOf is what the user's ssh resolves for alias (ssh -G): each
// option's first value line, the words after its name; nil when ssh cannot
// say.
func (c *cli) sshConfigOf(alias string) map[string][]string {
	out, err := c.run.Output("", nil, "ssh", "-G", "--", alias)
	if err != nil {
		return nil
	}
	cfg := map[string][]string{}
	for _, l := range strings.Split(string(out), "\n") {
		if f := strings.Fields(l); len(f) >= 2 && cfg[f[0]] == nil {
			cfg[f[0]] = f[1:]
		}
	}
	return cfg
}

// warnProxy warns when the alias reaches its machine through a
// ProxyCommand or ProxyJump: Termote's key would have to open the jump
// host too.
func (c *cli) warnProxy(alias string, cfg map[string][]string) {
	for _, k := range []string{"proxycommand", "proxyjump"} {
		if v := cfg[k]; len(v) > 0 && v[0] != "none" {
			c.warnf("%s goes through a %s, which Termote does not support: it may not connect", alias, k)
			return
		}
	}
}

// hostKeyLine is one key line of the user's own known_hosts for a host:
// marker "" or "@revoked", the key's type and base64 blob.
type hostKeyLine struct{ marker, typ, blob string }

// userHostKeyLines are the keys the user's own known_hosts files hold for
// alias's host as their ssh names it (cfg, ssh -G: HostKeyAlias, or host and
// port): trusted ones and revoked ones. A certificate authority's line never
// names the host, so it is not among them.
func (c *cli) userHostKeyLines(cfg map[string][]string) []hostKeyLine {
	name := ""
	if v := cfg["hostkeyalias"]; len(v) > 0 && v[0] != "none" {
		name = v[0]
	} else if v := cfg["hostname"]; len(v) > 0 {
		name = v[0]
		if p := cfg["port"]; len(p) > 0 && p[0] != "22" {
			name = "[" + name + "]:" + p[0]
		}
	}
	if name == "" {
		return nil
	}
	home, _ := os.UserHomeDir()
	var lines []hostKeyLine
	for _, file := range append(slices.Clone(cfg["userknownhostsfile"]), cfg["globalknownhostsfile"]...) {
		if rest, ok := strings.CutPrefix(file, "~/"); ok && home != "" {
			file = filepath.Join(home, rest)
		}
		if strings.Contains(file, "%") {
			continue
		}
		if fi, err := os.Stat(file); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		out, err := c.run.Output("", nil, "ssh-keygen", "-F", name, "-f", file)
		if err != nil {
			continue
		}
		for _, l := range strings.Split(string(out), "\n") {
			f := strings.Fields(l)
			marker := ""
			if len(f) > 0 && strings.HasPrefix(f[0], "@") {
				marker, f = f[0], f[1:]
			}
			if len(f) < 3 || strings.HasPrefix(f[0], "#") || marker != "" && marker != "@revoked" {
				continue
			}
			if k := (hostKeyLine{marker, f[1], f[2]}); !slices.Contains(lines, k) {
				lines = append(lines, k)
			}
		}
	}
	return lines
}

// seedHostKeys copies the keys the user's own known_hosts files hold for
// alias's host (userHostKeyLines) into Termote's known_hosts kh under the
// machine's name, revoked ones marked so. The first connection then checks
// the key the user already trusts, and refuses a changed one, instead of
// asking about it as a new host. A host they never connected to, or trust
// only through a CA (a certificate never names the machine's name), is
// still asked about.
func (c *cli) seedHostKeys(alias string, cfg map[string][]string, kh, id string) {
	var lines []string
	trusted := false
	for _, k := range c.userHostKeyLines(cfg) {
		marker := ""
		if k.marker != "" {
			marker = k.marker + " "
		}
		trusted = trusted || k.marker == ""
		lines = append(lines, marker+"termote-"+id+" "+k.typ+" "+k.blob)
	}
	if len(lines) == 0 {
		return
	}
	fh, err := os.OpenFile(kh, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		c.warnf("cannot write %s: %v", kh, err)
		return
	}
	_, err = fh.WriteString(strings.Join(lines, "\n") + "\n")
	if cerr := fh.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		c.warnf("cannot write %s: %v", kh, err)
		return
	}
	if trusted {
		c.infof("%s is in your known_hosts: its host key is checked against it, and a changed one refused (reinstalled? remove the old key from your known_hosts first)", alias)
	}
}

// machineDial dials a machine for the CLI's check. Tests replace it.
var machineDial = func(ctx context.Context, p sshPaths, m machineRecord) (net.Conn, string, error) {
	return dialMachineSSH(ctx, sshBridgeArgv(p, m, ""))
}

// checkMachine connects as the service will (Termote's key, no prompt),
// reads the bridge's greeting and its health.
func (c *cli) checkMachine(m machineRecord) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, _, err := machineDial(ctx, c.machineSSHPaths(), m)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = checkMachineHealth(ctx, conn)
	return err
}

// machineHealthWait bounds the wait for a machine's health answer, which
// it gives at once: a machine that hangs after its greeting is offline
// soon, not after machineResponseHeaderWait.
var machineHealthWait = 20 * time.Second

// checkMachineHealth asks the bridge for health over conn, waiting at most
// machineHealthWait for its answer: an apiVersion other than this one's is
// incompatible. The version is the release of the server that answered
// (readMachineHealth).
func checkMachineHealth(ctx context.Context, conn net.Conn) (version string, err error) {
	var used atomic.Bool
	cl := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: machineHealthWait,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			if used.Swap(true) {
				return nil, errors.New("connection already used")
			}
			return conn, nil
		}}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+localSocketHost+"/api/mux/health", nil)
	resp, err := cl.Do(req)
	if err != nil {
		return "", errMachineOffline
	}
	defer resp.Body.Close()
	version, api, ok := readMachineHealth(resp)
	if !ok || api != apiVersion {
		return "", errMachineIncompatible
	}
	return version, nil
}

// readMachineHealth reads a machine's health answer: its apiVersion, and the
// release its server runs, "" when it is no version (a build without one).
func readMachineHealth(resp *http.Response) (version string, api int, ok bool) {
	var h struct {
		APIVersion int    `json:"apiVersion"`
		Version    string `json:"version"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&h) != nil {
		return "", 0, false
	}
	if !versionRe.MatchString(h.Version) {
		h.Version = ""
	}
	return h.Version, h.APIVersion, true
}

// machineCheckHint says what to do about a failed check.
func machineCheckHint(err error) string {
	switch {
	case errors.Is(err, errMachineUnauthorized):
		return "unauthorized: the key is not installed there (or without the forced command)"
	case errors.Is(err, errMachineHostKey):
		return "host key changed: if that is expected, remove the machine and the old key from your own known_hosts, then add it again"
	case errors.Is(err, errMachineIncompatible):
		return "incompatible: update Termote on both machines to the same release"
	case errors.Is(err, errMachineNoServer):
		return "no Termote server: run 'termote start' on the machine"
	}
	return "offline: the machine did not answer over SSH"
}

func (c *cli) machineList(args []string) error {
	asJSON := false
	fs := c.newFlagSet("machine list")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError("usage: termote machine list [--json]")
	}
	list, err := storedMachines(c.machinesFile())
	if err != nil {
		return err
	}
	list, leftOut := splitMachines(list)
	if asJSON {
		if list == nil {
			list = []machineRecord{}
		}
		return json.NewEncoder(c.out).Encode(map[string]any{"machines": list})
	}
	for _, m := range leftOut {
		c.warnf("%s is left out: its stored path %v (termote machine remove %s, then add it again)", m.Label, errPathHidden, m.ID)
	}
	c.heading("Machines")
	if len(list) == 0 {
		fmt.Fprintln(c.out, "  None. Add one: termote machine add <ssh alias>")
		fmt.Fprintln(c.out)
		return nil
	}
	tw := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  ID\tLABEL\tALIAS\tADDED\tSTATE")
	for _, m := range list {
		state := "enabled"
		if m.Disabled {
			state = machineDisabled
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\n", m.ID, m.Label, m.Alias, m.AddedAt.Local().Format("2006-01-02"), state)
	}
	tw.Flush()
	fmt.Fprintln(c.out)
	return nil
}

func (c *cli) machineRemove(args []string) error {
	var yes, keepKey bool
	fs := c.newFlagSet("machine remove")
	fs.BoolVar(&yes, "yes", false, "")
	fs.BoolVar(&keepKey, "keep-remote-key", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError("usage: termote machine remove <id|label>")
	}
	var m machineRecord
	if err := changeMachines(c.machinesFile(), func(list []machineRecord) ([]machineRecord, error) {
		i := findMachine(list, pos[0])
		if i < 0 {
			return nil, fmt.Errorf("no machine %q (list them: termote machine list)", pos[0])
		}
		m = list[i]
		return slices.Delete(list, i, i+1), nil
	}); err != nil {
		return err
	}
	c.infof("Removed %s", m.Label)
	c.reloadMachines()
	paths := c.machineSSHPaths()
	if !keepKey && m.RemoteOS != "windows" && (yes || c.confirm(fmt.Sprintf("Remove Termote's key from %s too (over your ssh)?", m.Alias))) {
		if pub, err := os.ReadFile(paths.Key + ".pub"); err == nil && publicKeyBlob(string(pub)) != "" {
			if _, err := c.interact(publicKeyBlob(string(pub))+"\n", sshUserArgv(paths.KnownHosts, m, removeKeyScript)); err != nil {
				c.warnf("the key could not be removed from %s: %v", m.Alias, err)
			}
		}
	}
	c.forgetMachineHost(paths.KnownHosts, m.ID)
	c.infof("If Automation is on there, it stays on and keeps starting the jobs you approved. To stop that, run on %s: termote agents automation off (a start already under way and running agents go on; its schedules and pull request triggers may still add jobs, which wait; an older Termote there needs termote update first)", m.Label)
	return nil
}

// forgetMachineHost drops machine id's host key lines from Termote's
// known_hosts kh: ssh-keygen -R (which also finds a hashed one), then the
// @revoked and @cert-authority lines it keeps.
func (c *cli) forgetMachineHost(kh, id string) {
	if !fileExists(kh) {
		return
	}
	argv := sshForgetHostArgv(kh, id)
	if _, err := c.run.Output("", nil, argv[0], argv[1:]...); err != nil {
		c.warnf("its host key stays in %s: %v", kh, err)
		return
	}
	if err := dropMarkedHostLines(kh, "termote-"+id); err != nil {
		c.warnf("its host key stays in %s: %v", kh, err)
	}
}

// dropMarkedHostLines removes the lines of known_hosts file kh that name
// host after a marker (@revoked, @cert-authority), rewriting it from a
// whole copy only when one does.
func dropMarkedHostLines(kh, host string) error {
	b, err := os.ReadFile(kh)
	if err != nil {
		return err
	}
	var keep []string
	for _, l := range strings.SplitAfter(string(b), "\n") {
		if f := strings.Fields(l); len(f) >= 2 && strings.HasPrefix(f[0], "@") && f[1] == host {
			continue
		}
		keep = append(keep, l)
	}
	if out := strings.Join(keep, ""); out != string(b) {
		return writePrivateFile(kh, []byte(out))
	}
	return nil
}

// machineStatusView is a machine's status as status prints it.
type machineStatusView struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

func (c *cli) machineStatusCmd(args []string) error {
	asJSON := false
	fs := c.newFlagSet("machine status")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError("usage: termote machine status [--json]")
	}
	views, err := c.machineStatuses()
	if err != nil {
		return err
	}
	if asJSON {
		return json.NewEncoder(c.out).Encode(map[string]any{"machines": views})
	}
	c.heading("Machines")
	if len(views) == 0 {
		fmt.Fprintln(c.out, "  None. Add one: termote machine add <ssh alias>")
		fmt.Fprintln(c.out)
		return nil
	}
	tw := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  ID\tLABEL\tSTATUS")
	for _, v := range views {
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", v.ID, v.Label, v.Status)
	}
	tw.Flush()
	fmt.Fprintln(c.out)
	return nil
}

// machineStatuses asks the running server (over the local socket), else
// checks each machine itself, but a disabled one.
func (c *cli) machineStatuses() ([]machineStatusView, error) {
	saved, _ := c.loadConfig()
	if resp, out := c.socketRequest(c.savedPort(saved), http.MethodGet, "/api/mux/machines", nil); out == socketAnswered {
		defer resp.Body.Close()
		var res struct {
			Machines []machineStatusView `json:"machines"`
		}
		if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&res) == nil {
			if res.Machines == nil {
				res.Machines = []machineStatusView{}
			}
			return res.Machines, nil
		}
	}
	list, err := loadMachines(c.machinesFile())
	if err != nil {
		return nil, err
	}
	views := []machineStatusView{}
	for _, m := range list {
		status := machineDisabled
		if !m.Disabled {
			status = machineStatus(c.checkMachine(m))
		}
		views = append(views, machineStatusView{ID: m.ID, Label: m.Label, Status: status})
	}
	return views, nil
}

// reloadMachines tells the running server the list changed, so no restart
// is needed, and says whether it did: true once the server has the list,
// false with no server running (it reads the list when it starts), an error
// when a running one refused, did not answer or could not be reached.
func (c *cli) reloadMachines() (bool, error) {
	saved, _ := c.loadConfig()
	port := c.savedPort(saved)
	resp, out := c.socketRequestWithin(port, http.MethodPost, "/api/mux/machines/reload", []byte("{}"), machineReloadWait)
	switch out {
	case socketUnused:
		if c.runsUnreached(port) {
			return false, errors.New("the running Termote could not be reached over its local socket")
		}
		return false, nil
	case socketMaybeSent:
		return false, errors.New("the running Termote did not answer")
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, errors.New("the running Termote could not read the machines again (see: termote logs server)")
	}
	return true, nil
}

// runsUnreached tells a server on port whose local socket did not answer from
// a stopped one: it answers on TCP, or its service runs (web off, nothing
// answers there). A listener of another user is not this server.
func (c *cli) runsUnreached(port int) bool {
	if _, code := fetchHealthTCP(port); code != 0 && code != healthUntrusted && code != healthUnverified {
		return true
	}
	for _, s := range c.supervisors() {
		if !s.Installed() {
			continue
		}
		if running, _, err := s.Status(); err == nil && running {
			return true
		}
	}
	return false
}

// machineReloadWait bounds a reload, which stops the ssh of the machines
// removed or disabled before it answers.
const machineReloadWait = 15 * time.Second

// machineImport adds the machines Herdr knows, each after a yes.
func (c *cli) machineImport(args []string) error {
	herdr := false
	fs := c.newFlagSet("machine import")
	fs.BoolVar(&herdr, "herdr", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 || !herdr {
		return usageError("usage: termote machine import --herdr")
	}
	if _, err := c.run.LookPath("herdr"); err != nil {
		return errors.New("herdr was not found: nothing to import")
	}
	out, err := c.run.Output("", nil, "herdr", "machine", "list", "--json")
	if err != nil {
		return fmt.Errorf("herdr machine list failed: %v", err)
	}
	aliases, err := parseHerdrMachines(out)
	if err != nil {
		return err
	}
	if len(aliases) == 0 {
		c.infof("Herdr has no machines")
		return nil
	}
	var failed int
	for _, a := range aliases {
		if validAlias(a) != nil {
			c.warnf("skipped %q: not an ssh alias Termote takes", a)
			continue
		}
		if !c.confirm(fmt.Sprintf("Add %s?", a)) {
			continue
		}
		if err := c.addMachine(a, machineAddOpts{}); err != nil {
			c.errorf("%s: %v", a, err)
			failed++
		}
	}
	if failed > 0 {
		return &exitError{code: 1}
	}
	return nil
}

// parseHerdrMachines reads `herdr machine list --json`: a list of machines,
// bare or under "machines", each a string or an object naming its ssh
// destination.
func parseHerdrMachines(out []byte) ([]string, error) {
	var raw json.RawMessage = out
	var wrapped struct {
		Machines json.RawMessage `json:"machines"`
	}
	if json.Unmarshal(out, &wrapped) == nil && wrapped.Machines != nil {
		raw = wrapped.Machines
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, errors.New("herdr machine list --json gave no list of machines")
	}
	var aliases []string
	for _, it := range items {
		var s string
		if json.Unmarshal(it, &s) == nil {
			aliases = append(aliases, s)
			continue
		}
		var o map[string]any
		if json.Unmarshal(it, &o) != nil {
			continue
		}
		for _, k := range []string{"ssh", "host", "alias", "name"} {
			if v, ok := o[k].(string); ok && v != "" {
				aliases = append(aliases, v)
				break
			}
		}
	}
	return aliases, nil
}

// machineWhereami prints where this Termote lives, for another Termote's
// machine add: the path its forced command runs (a path that survives
// update; on Windows termote.exe itself, since cmd.exe would mangle the
// bridge's bytes) and the socket dir of the bridge.
func (c *cli) machineWhereami() error {
	// The service may run another binary than this one (a checkout's dev
	// shim registered it while an install is on PATH): that binary serves,
	// so it answers, with its own path and version. It finds itself
	// registered, so it answers for itself; one too old to answer leaves
	// the answer to this one.
	if sup, ok := c.installedSupervisor().(exeRegistrar); ok {
		if exe, ok := sup.RegisteredExe(); ok && !sameFile(exe, c.exe) && !sameFile(exe, c.stableExe()) && fileExists(exe) {
			if out, err := c.run.Output("", nil, exe, "machine", "whereami"); err == nil {
				var w whereami
				if json.Unmarshal(out, &w) == nil && w.Exe != "" {
					_, err := c.out.Write(out)
					return err
				}
			}
		}
	}
	saved, _ := c.loadConfig()
	w := whereami{Exe: c.stableExe(), OS: c.goos, Version: c.version, APIVersion: apiVersion, Native: saved != nil,
		NoUpdate: !c.isInstalledRelease()}
	if c.goos == "windows" {
		if strings.HasSuffix(strings.ToLower(w.Exe), ".cmd") {
			w.Exe = c.exe
		}
		w.Exe = strings.ReplaceAll(w.Exe, `\`, "/")
	} else {
		w.SocketDir = c.localSocketDir()
	}
	return json.NewEncoder(c.out).Encode(w)
}
