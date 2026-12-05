package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// machine add without a terminal, for the desktop app (and anyone who wants
// to see every question before anything changes):
//
//   - --scan-host-key [--json] reads the machine's host key with the user's
//     own ssh (their ~/.ssh/config, ProxyJump included) into a known_hosts
//     file of its own, empty and removed after, under a HostKeyAlias of its
//     own, without logging in: it prints the key's SHA256 fingerprint and
//     writes nothing of Termote's. One connection only: the key ssh picks
//     is the one every later ssh checks, and sshd (OpenSSH 9.8 and later)
//     penalises an address that keeps connecting without authenticating.
//   - --host-key <fingerprint> (repeatable) pins the keys the user accepted:
//     the key the machine offers is read again and must be one of them, and
//     every later ssh of the add checks that key only (BatchMode, no
//     prompt). Only then is it written to Termote's known_hosts, under
//     termote-<id>.
//   - --dry-run --json with --host-key logs in with the user's key, asks
//     Termote there where it lives, and prints the questions the add would
//     ask, each with the flag that agrees to it; it writes nothing.
//   - With --host-key the add asks nothing: --allow-key, --allow-install=<v>
//     and --allow-update=<v> agree to one question each, and the add refuses
//     any question it reaches without its flag, or with another version (the
//     machine changed since it was checked). --yes is refused with it.
//
// `machine user-key [--create] [--json]` prints the user's own public SSH
// key, which they add to a machine that only takes a password; --create
// makes one (ed25519, no passphrase) when they have none.

// machineQuestion is one question of machine add, with the flag that agrees
// to it without asking (Flag, and Value when it names a version).
type machineQuestion struct {
	Flag  string `json:"flag"`
	Value string `json:"value,omitempty"`
	Text  string `json:"text"`
}

// arg is the question's flag as the add takes it.
func (q machineQuestion) arg() string {
	if q.Value == "" {
		return "--" + q.Flag
	}
	return "--" + q.Flag + "=" + q.Value
}

// latestRelease is --allow-install's value when this Termote is no release
// (a checkout): the installer then lays out the newest.
const latestRelease = "latest"

func installQuestion(alias, pin string) machineQuestion {
	what, value := "the latest Termote", latestRelease
	if pin != "" {
		what, value = "Termote "+pin, pin
	}
	return machineQuestion{Flag: "allow-install", Value: value,
		Text: fmt.Sprintf("Termote was not found on %s. Install %s there and start it?", alias, what)}
}

func tooOldQuestion(alias, old, pin string) machineQuestion {
	return machineQuestion{Flag: "allow-update", Value: pin,
		Text: fmt.Sprintf("Termote on %s is %s, too old to be reached. Update it there to %s (its server restarts)?", alias, old, pin)}
}

func olderQuestion(alias, from, pin string) machineQuestion {
	return machineQuestion{Flag: "allow-update", Value: pin,
		Text: fmt.Sprintf("Termote on %s is %s, this one %s. Update it there (its server restarts)?", alias, from, pin)}
}

func keyQuestion(alias string) machineQuestion {
	return machineQuestion{Flag: "allow-key", Text: fmt.Sprintf("Install a key on %s that can only run 'termote bridge'?", alias)}
}

// errTooOldNoUpdate is a Termote too old to be reached that the add cannot
// update itself.
func errTooOldNoUpdate(alias, old string) error {
	return fmt.Errorf("%s: Termote there is %s, too old to be reached: update it there (termote update), then add it again", alias, old)
}

// errDeclined is a question answered no at the terminal.
var errDeclined = errors.New("declined")

// errHostKeyChanged: the key the machine offers is not one the user
// accepted.
var errHostKeyChanged = errors.New("the machine's host key is not the one accepted: nothing was written (check it again)")

// errWindowsPinned: a Windows machine is added at a terminal.
var errWindowsPinned = errors.New("a Windows machine is added in a terminal: termote machine add <alias> --remote-exe <path of termote.exe> --print-key")

// pinned reports an add that asks nothing (--host-key).
func (o machineAddOpts) pinned() bool { return len(o.hostKeys) > 0 }

// agreed reports whether o's flags agree to q.
func (o machineAddOpts) agreed(q machineQuestion) bool {
	switch q.Flag {
	case "allow-key":
		return o.allowKey
	case "allow-install":
		return o.allowInstall != "" && o.allowInstall == q.Value
	case "allow-update":
		return o.allowUpdate != "" && o.allowUpdate == q.Value
	}
	return false
}

// agree asks q: at the terminal (or --yes) without --host-key, else by its
// flag, refusing a question no flag agreed to. errDeclined is a no.
func (c *cli) agree(o machineAddOpts, q machineQuestion) error {
	if o.pinned() {
		if o.agreed(q) {
			return nil
		}
		return fmt.Errorf("not added: the machine changed since it was checked, and %q was not agreed to (%s): check it again", q.Text, q.arg())
	}
	if o.yes || c.confirm(q.Text) {
		return nil
	}
	return errDeclined
}

var fingerprintRe = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// checkAddFlags refuses flags machine add cannot take together.
func (o machineAddOpts) checkFlags() error {
	switch {
	case o.scan && (o.dryRun || o.pinned() || o.allowKey || o.allowInstall != "" || o.allowUpdate != "" || o.yes || o.printKey ||
		o.noCheck || o.remoteExe != "" || o.remoteSocketDir != ""):
		return errors.New("--scan-host-key takes only --json")
	case o.asJSON && !o.scan && !o.dryRun:
		return errors.New("--json goes with --scan-host-key or --dry-run")
	case !o.pinned() && (o.dryRun || o.allowKey || o.allowInstall != "" || o.allowUpdate != ""):
		return errors.New("--dry-run, --allow-key, --allow-install and --allow-update need --host-key")
	case o.pinned() && (o.yes || o.printKey || o.noCheck || o.remoteExe != "" || o.remoteSocketDir != ""):
		return errors.New("--host-key asks nothing: agree with --allow-key, --allow-install and --allow-update, not --yes; " +
			"--print-key, --remote-exe and --no-check are for a terminal")
	case o.allowInstall != "" && o.allowInstall != latestRelease && !versionRe.MatchString(o.allowInstall):
		return fmt.Errorf("--allow-install: %q is not a version (or latest)", o.allowInstall)
	case o.allowUpdate != "" && !versionRe.MatchString(o.allowUpdate):
		return fmt.Errorf("--allow-update: %q is not a version", o.allowUpdate)
	}
	for _, fp := range o.hostKeys {
		if !fingerprintRe.MatchString(fp) {
			return fmt.Errorf("--host-key: %q is not a SHA256 fingerprint (SHA256:...)", fp)
		}
	}
	return nil
}

// scanHostID names the host in the known_hosts files of a scan and a dry
// run (HostKeyAlias termote-scan): their own files, removed after.
const scanHostID = "scan"

// scannedKey is one host key the machine offers.
type scannedKey struct {
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
	// Known: the user's own known_hosts already trusts it for this host.
	Known bool   `json:"known"`
	blob  string // base64, as known_hosts holds it
}

// keyFingerprint is the SHA256 fingerprint of a key's base64 blob, as ssh
// prints it; "" when blob is no base64.
func keyFingerprint(blob string) string {
	b, err := base64.StdEncoding.DecodeString(blob)
	if err != nil || len(b) == 0 {
		return ""
	}
	sum := sha256.Sum256(b)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// sshScanArgv reads alias's host key into kh (empty) under termote-scan,
// without logging in: every way to authenticate is off, so the connection
// ends once the key is known.
func sshScanArgv(kh, alias string) []string {
	argv := []string{"ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new",
		"-o", "GlobalKnownHostsFile=" + sshOptValue(kh), "-o", "ConnectTimeout=15",
		"-o", "PubkeyAuthentication=no", "-o", "PasswordAuthentication=no", "-o", "KbdInteractiveAuthentication=no",
		"-o", "GSSAPIAuthentication=no", "-o", "HostbasedAuthentication=no", "-o", "NumberOfPasswordPrompts=0"}
	argv = append(argv, sshHardenOpts(kh, scanHostID)...)
	return append(argv, "--", alias, "exit")
}

// sshPinnedUserArgv is the user's own ssh for a pinned add: no prompt of any
// kind, and only the host key kh holds for the machine.
func sshPinnedUserArgv(kh string, m machineRecord, command string) []string {
	argv := []string{"ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "GlobalKnownHostsFile=" + sshOptValue(kh),
		"-o", "ConnectTimeout=15"}
	argv = append(argv, sshHardenOpts(kh, m.ID)...)
	return append(argv, "--", m.Alias, command)
}

// sshFailure is the last line ssh wrote on stderr when it failed.
func sshFailure(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		lines := strings.Split(strings.TrimSpace(string(ee.Stderr)), "\n")
		if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
			return l
		}
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

// tempKnownHosts makes a directory of its own with a known_hosts file in
// it, holding keys under termote-<id>; remove the directory after.
func tempKnownHosts(id string, keys ...scannedKey) (dir, kh string, err error) {
	dir, err = os.MkdirTemp("", "termote-hostkey-")
	if err != nil {
		return "", "", err
	}
	var b strings.Builder
	for _, k := range keys {
		b.WriteString("termote-" + id + " " + k.Type + " " + k.blob + "\n")
	}
	kh = filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(kh, []byte(b.String()), 0o600); err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	return dir, kh, nil
}

// readScannedKeys reads the keys a scan left in kh.
func readScannedKeys(kh string) []scannedKey {
	b, err := os.ReadFile(kh)
	if err != nil {
		return nil
	}
	var keys []scannedKey
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[0] != "termote-"+scanHostID {
			continue
		}
		if fp := keyFingerprint(f[2]); fp != "" {
			keys = append(keys, scannedKey{Type: f[1], Fingerprint: fp, blob: f[2]})
		}
	}
	return keys
}

// scanHostKey reads the host key alias offers to the user's ssh (the kind
// it picks), refusing a key the user's known_hosts revoked.
func (c *cli) scanHostKey(alias string) (scannedKey, error) {
	dir, kh, err := tempKnownHosts(scanHostID)
	if err != nil {
		return scannedKey{}, err
	}
	defer os.RemoveAll(dir)
	argv := sshScanArgv(kh, alias)
	_, runErr := c.run.Output("", nil, argv[0], argv[1:]...)
	got := readScannedKeys(kh)
	if len(got) == 0 {
		return scannedKey{}, fmt.Errorf("ssh %s gave no host key: %s", alias, cmp.Or(sshFailure(runErr), "no answer"))
	}
	k := got[0]
	for _, u := range c.userHostKeyLines(c.sshConfigOf(alias)) {
		if u.blob != k.blob {
			continue
		}
		if u.marker == "@revoked" {
			return scannedKey{}, fmt.Errorf("%s offers a host key your known_hosts revoked (%s): not added", alias, k.Fingerprint)
		}
		k.Known = true
	}
	return k, nil
}

// pinHostKey reads the key alias offers and returns it when its
// fingerprint is one of fps.
func (c *cli) pinHostKey(alias string, fps []string) (scannedKey, error) {
	k, err := c.scanHostKey(alias)
	if err != nil {
		return scannedKey{}, err
	}
	if !slices.Contains(fps, k.Fingerprint) {
		return scannedKey{}, fmt.Errorf("%s: %w", alias, errHostKeyChanged)
	}
	return k, nil
}

// writePinnedHostKey adds k to Termote's known_hosts kh under the
// machine's own name.
func writePinnedHostKey(kh, id string, k scannedKey) error {
	if err := os.MkdirAll(filepath.Dir(kh), 0o700); err != nil {
		return err
	}
	fh, err := os.OpenFile(kh, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = fh.WriteString("termote-" + id + " " + k.Type + " " + k.blob + "\n")
	if cerr := fh.Close(); err == nil {
		err = cerr
	}
	return err
}

// hostKeyScan is what --scan-host-key prints: Keys holds the one key read
// (a list, so a later version may read more).
type hostKeyScan struct {
	Alias string       `json:"alias"`
	Keys  []scannedKey `json:"keys"`
	// Via names the jump host the alias goes through (ProxyJump), or
	// "ProxyCommand"; "" when it connects directly.
	Via string `json:"via,omitempty"`
}

func (c *cli) machineScan(alias string, o machineAddOpts) error {
	if _, err := c.machineAddCheck(alias, &o); err != nil {
		return err
	}
	k, err := c.scanHostKey(alias)
	if err != nil {
		return err
	}
	res := hostKeyScan{Alias: alias, Keys: []scannedKey{k}}
	cfg := c.sshConfigOf(alias)
	if v := cfg["proxyjump"]; len(v) > 0 && v[0] != "none" {
		res.Via = v[0]
	} else if v := cfg["proxycommand"]; len(v) > 0 && v[0] != "none" {
		res.Via = "ProxyCommand"
	}
	if o.asJSON {
		return writeJSON(c.out, res)
	}
	c.heading("Host key of " + alias)
	for _, k := range res.Keys {
		known := ""
		if k.Known {
			known = "  (in your known_hosts)"
		}
		fmt.Fprintf(c.out, "  %s %s%s\n", k.Type, k.Fingerprint, known)
	}
	fmt.Fprintf(c.out, "\nIf it is the machine's, add it: termote machine add %s --host-key <fingerprint> --dry-run\n", alias)
	return nil
}

// machineCheck is what --dry-run prints.
type machineCheck struct {
	HostKey string `json:"hostKey"`
	// Login: the user's own ssh logged in without a prompt (their key). When
	// false, nothing else was asked: their public key goes on the machine
	// first (machine user-key).
	Login     bool              `json:"login"`
	Version   string            `json:"version,omitempty"`
	OS        string            `json:"os,omitempty"`
	Questions []machineQuestion `json:"questions"`
	// Message is ssh's line when Login is false.
	Message string `json:"message,omitempty"`
}

// remoteQuestions are the questions of findRemoteTermote for what whereami
// answered (w, werr), this Termote's version being pin ("" for none).
func remoteQuestions(alias string, w whereami, werr error, pin string) ([]machineQuestion, error) {
	switch {
	case errors.Is(werr, errTermoteNotFound):
		return []machineQuestion{installQuestion(alias, pin)}, nil
	case errors.Is(werr, errTermoteTooOld):
		old := cmp.Or(w.Version, "an older version")
		if pin == "" || w.Exe == "" {
			return nil, errTooOldNoUpdate(alias, old)
		}
		return []machineQuestion{tooOldQuestion(alias, old, pin)}, nil
	case werr != nil:
		return nil, werr
	case w.OS == "windows":
		return nil, errWindowsPinned
	}
	if pin != "" && versionRe.MatchString(w.Version) && compareVersions(w.Version, pin) < 0 && !w.NoUpdate {
		return []machineQuestion{olderQuestion(alias, w.Version, pin)}, nil
	}
	return nil, nil
}

// pinVersion is this Termote's version when it is a release, else "".
func (c *cli) pinVersion() string {
	if versionRe.MatchString(c.version) {
		return c.version
	}
	return ""
}

func (c *cli) machineAddDryRun(alias string, o machineAddOpts) error {
	if _, err := c.machineAddCheck(alias, &o); err != nil {
		return err
	}
	key, err := c.pinHostKey(alias, o.hostKeys)
	if err != nil {
		return err
	}
	dir, kh, err := tempKnownHosts(scanHostID, key)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	res := machineCheck{HostKey: key.Fingerprint, Questions: []machineQuestion{}}
	argv := sshPinnedUserArgv(kh, machineRecord{ID: scanHostID, Alias: alias}, whereamiScript)
	out, runErr := c.run.Output("", nil, argv[0], argv[1:]...)
	w, werr := parseWhereami(out)
	if werr != nil && runErr != nil && !errors.Is(werr, errTermoteNotFound) && !errors.Is(werr, errTermoteTooOld) {
		msg := sshFailure(runErr)
		switch {
		case strings.Contains(msg, "Host key verification failed"):
			return fmt.Errorf("%s: %w", alias, errHostKeyChanged)
		case strings.Contains(msg, "Permission denied") || strings.Contains(msg, "Too many authentication failures"):
			res.Message = msg
			return c.printMachineCheck(res, o)
		}
		return fmt.Errorf("ssh %s failed: %s", alias, msg)
	}
	res.Login = true
	qs, err := remoteQuestions(alias, w, werr, c.pinVersion())
	if err != nil {
		return err
	}
	res.Version, res.OS = w.Version, w.OS
	res.Questions = append(append(res.Questions, qs...), keyQuestion(alias))
	return c.printMachineCheck(res, o)
}

func (c *cli) printMachineCheck(res machineCheck, o machineAddOpts) error {
	if o.asJSON {
		return writeJSON(c.out, res)
	}
	if !res.Login {
		fmt.Fprintf(c.out, "Your ssh could not log in without a prompt (%s): add your public key to the machine first (termote machine user-key)\n", res.Message)
		return nil
	}
	fmt.Fprintln(c.out, "Adding it would ask:")
	for _, q := range res.Questions {
		fmt.Fprintf(c.out, "  %s  (%s)\n", q.Text, q.arg())
	}
	return nil
}

// userKeyNames are the user's key files machine user-key looks for, in
// ~/.ssh, in that order; ssh uses each by default.
var userKeyNames = []string{"id_ed25519", "id_ecdsa", "id_rsa"}

// userKey is what machine user-key prints.
type userKey struct {
	Found       bool   `json:"found"`
	Created     bool   `json:"created,omitempty"`
	Path        string `json:"path"`
	Key         string `json:"key,omitempty"`
	Type        string `json:"type,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// findUserKey is the first of the user's public keys, or where --create
// writes one.
func (c *cli) findUserKey() userKey {
	dir := filepath.Join(c.home, ".ssh")
	for _, n := range userKeyNames {
		p := filepath.Join(dir, n+".pub")
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 16<<10 {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		line := strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0])
		f := strings.Fields(line)
		if len(f) < 2 || keyFingerprint(f[1]) == "" {
			continue
		}
		return userKey{Found: true, Path: p, Key: line, Type: f[0], Fingerprint: keyFingerprint(f[1])}
	}
	return userKey{Path: filepath.Join(dir, userKeyNames[0]+".pub")}
}

func (c *cli) machineUserKey(args []string) error {
	var create, asJSON bool
	fs := c.newFlagSet("machine user-key")
	fs.BoolVar(&create, "create", false, "")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError("usage: termote machine user-key [--create] [--json]")
	}
	k := c.findUserKey()
	if !k.Found && create {
		priv := strings.TrimSuffix(k.Path, ".pub")
		if _, err := os.Lstat(priv); err == nil {
			return fmt.Errorf("%s exists without its public key: make it with ssh-keygen -y -f %s > %s.pub", priv, priv, priv)
		}
		if _, err := c.run.LookPath("ssh-keygen"); err != nil {
			return errors.New("ssh-keygen was not found: install the OpenSSH client")
		}
		if err := os.MkdirAll(filepath.Dir(priv), 0o700); err != nil {
			return err
		}
		// No passphrase: whoever asks for one makes the key themselves.
		if _, err := c.run.Output("", nil, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", priv); err != nil {
			return fmt.Errorf("ssh-keygen failed: %v", err)
		}
		if k = c.findUserKey(); !k.Found {
			return fmt.Errorf("ssh-keygen made no %s", k.Path)
		}
		k.Created = true
	}
	if asJSON {
		return json.NewEncoder(c.out).Encode(k)
	}
	if !k.Found {
		fmt.Fprintf(c.out, "You have no SSH key (%s): make one with termote machine user-key --create, or ssh-keygen\n", k.Path)
		return nil
	}
	c.heading("Your SSH key (" + k.Path + ")")
	fmt.Fprintf(c.out, "Add this line to ~/.ssh/authorized_keys on the machine:\n\n%s\n\n", k.Key)
	return nil
}
