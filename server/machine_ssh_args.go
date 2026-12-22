package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Every ssh Termote runs for a machine is OpenSSH's own client with argv
// built here: the destination always follows "--", and no option ever comes
// from data (the alias is checked by validAlias, the paths are Termote's).
// The options below override whatever the alias's ~/.ssh/config block says
// (the command line wins over the config file): no forwarding, no agent, no
// local or remote command, no TTY, no master the user's config would share.

// sshPaths are Termote's own SSH files: its key and its known_hosts.
type sshPaths struct {
	Key        string
	KnownHosts string
}

// sshOptValue quotes a path for an -o option, which ssh splits on spaces.
func sshOptValue(p string) string {
	return `"` + strings.ReplaceAll(p, `\`, `/`) + `"`
}

// sshHardenOpts are the options every machine ssh takes: what the alias's
// config block may switch on, switched off, and the host key looked up under
// the machine's own name in Termote's known_hosts.
func sshHardenOpts(kh, id string) []string {
	return []string{
		"-o", "UserKnownHostsFile=" + sshOptValue(kh),
		"-o", "HostKeyAlias=termote-" + id,
		"-o", "CheckHostIP=no",
		"-o", "UpdateHostKeys=no",
		"-o", "ClearAllForwardings=yes",
		"-o", "ForwardAgent=no",
		"-o", "ForwardX11=no",
		"-o", "PermitLocalCommand=no",
		"-o", "RemoteCommand=none",
		"-o", "RequestTTY=no",
		"-o", "Tunnel=no",
		"-o", "ControlMaster=no",
		"-o", "ControlPath=none",
	}
}

// sshServiceOpts are the options of the ssh the server runs: no prompt, a
// host key it already knows, Termote's key only.
func sshServiceOpts(p sshPaths, id string) []string {
	return append([]string{
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "IdentitiesOnly=yes",
		"-o", "IdentityAgent=none",
		"-i", p.Key,
		"-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
	}, sshHardenOpts(p.KnownHosts, id)...)
}

// sshBridgeArgv is one bridge connection: through the master at ctl when
// there is one, else a connection of its own. The command is ignored by the
// key's forced command; it is written so `ps` reads well.
func sshBridgeArgv(p sshPaths, m machineRecord, ctl string) []string {
	argv := []string{"ssh"}
	if ctl != "" {
		argv = append(argv, "-S", ctl)
	}
	argv = append(argv, sshServiceOpts(p, m.ID)...)
	return append(argv, "--", m.Alias, "bridge")
}

// sshMasterArgv is the master of a machine at ctl: no command, no
// ControlPersist (it would leave the server's sight), killed with it.
func sshMasterArgv(p sshPaths, m machineRecord, ctl string) []string {
	argv := []string{"ssh", "-M", "-N", "-S", ctl, "-o", "ControlPersist=no"}
	argv = append(argv, sshServiceOpts(p, m.ID)...)
	return append(argv, "--", m.Alias)
}

// sshMasterExitArgv asks a master left at ctl to exit.
func sshMasterExitArgv(p sshPaths, m machineRecord, ctl string) []string {
	argv := []string{"ssh", "-S", ctl, "-O", "exit"}
	argv = append(argv, sshServiceOpts(p, m.ID)...)
	return append(argv, "--", m.Alias)
}

// sshUserArgv is an ssh of the user's own, at the terminal, for adding and
// removing a machine: their keys and agent, OpenSSH asking about a host key
// it does not know (saved in Termote's known_hosts), and command run there.
func sshUserArgv(kh string, m machineRecord, command string) []string {
	argv := []string{"ssh", "-o", "StrictHostKeyChecking=ask"}
	argv = append(argv, sshHardenOpts(kh, m.ID)...)
	return append(argv, "--", m.Alias, command)
}

// sshKeygenArgv makes Termote's key, without a passphrase (the service runs
// unattended).
func sshKeygenArgv(key, comment string) []string {
	return []string{"ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", comment, "-f", key}
}

// sshForgetHostArgv removes a machine's host key from Termote's known_hosts.
func sshForgetHostArgv(kh, id string) []string {
	return []string{"ssh-keygen", "-R", "termote-" + id, "-f", kh}
}

// whereamiScript finds Termote on a Unix machine, even when the shell ssh
// runs there reads no profile, and asks it where it lives. A Termote too old
// to know machine whereami gets TERMOTE-OLD, its path and its version line.
const whereamiScript = `sh -c 'PATH="$PATH:$HOME/.local/bin:/opt/homebrew/bin:/usr/local/bin:/home/linuxbrew/.linuxbrew/bin"; ` +
	`t=$(command -v termote) || { echo TERMOTE-NOT-FOUND; exit 3; }; ` +
	`o=$("$t" machine whereami 2>/dev/null) && { printf "%s\n" "$o"; exit 0; }; ` +
	`echo TERMOTE-OLD; printf "exe=%s\n" "$t"; "$t" version 2>/dev/null | head -n 1; exit 4'`

// installScriptURL is the online installer, which verifies the release it
// lays out.
const installScriptURL = "https://termote.ohnice.app/install.sh"

// remoteInstallScript runs the online installer on a Unix machine, pinned to
// version when it is one (a checkout's version may not be). The installer is
// saved first, so a failed download fails here instead of feeding sh nothing.
// Its output goes to stderr: the user's terminal.
func remoteInstallScript(version string) string {
	env := ""
	if versionRe.MatchString(version) {
		env = "TERMOTE_VERSION=" + version + " "
	}
	return `sh -c 'command -v curl >/dev/null || { echo "curl is required on the machine" >&2; exit 1; }; ` +
		`f=$(mktemp) || exit 1; curl -fsSL ` + installScriptURL + ` -o "$f" && ` + env + `sh "$f" >&2 </dev/null; rc=$?; rm -f "$f"; exit $rc'`
}

// remoteExeScript runs Termote at exe (a path validRemotePath accepted, so
// it holds no quote) with args (fixed words or a checked version) on a Unix
// machine, without a terminal, so start makes a password and asks nothing.
// Its output goes to the user's terminal, as when run there by hand.
func remoteExeScript(exe string, args ...string) string {
	return `sh -c 'exec "$0" "$@" </dev/null >&2' '` + exe + `' ` + strings.Join(args, " ")
}

// installKeyScript appends the line on its stdin to ~/.ssh/authorized_keys,
// once; a new dir and file get 0700 and 0600.
const installKeyScript = `sh -c 'umask 077; f="$HOME/.ssh/authorized_keys"; mkdir -p "$HOME/.ssh" && touch "$f" && line=$(cat) && ` +
	`{ grep -qxF "$line" "$f" || { [ ! -s "$f" ] || tail -c1 "$f" | read -r _ || echo >> "$f"; printf "%s\n" "$line" >> "$f"; }; }'`

// removeKeyScript drops every line of ~/.ssh/authorized_keys holding the key
// on its stdin, keeping the file's mode. The file is rewritten only once the
// copy without those lines is whole (grep exits 0, or 1 when no line is
// left): a copy cut short (a full disk) never replaces it, so no other key
// is lost. The copy is created before grep runs: bash (macOS's sh) exits 1
// when a redirection fails, which would read as grep's "no line left".
const removeKeyScript = `sh -c 'f="$HOME/.ssh/authorized_keys"; t="$f.termote"; key=$(cat); [ -n "$key" ] && [ -f "$f" ] || exit 0; ` +
	`umask 077; : > "$t" || exit 1; grep -vF "$key" "$f" > "$t"; rc=$?; if [ "$rc" -le 1 ] && [ -f "$t" ]; then cat "$t" > "$f" || exit 1; fi; rm -f "$t"; [ "$rc" -le 1 ]'`

// whereami is what `termote machine whereami` prints: where Termote runs on a
// machine, for the forced command of its key.
type whereami struct {
	Exe        string `json:"exe"`
	SocketDir  string `json:"socketDir,omitempty"`
	OS         string `json:"os"`
	Version    string `json:"version"`
	APIVersion int    `json:"apiVersion"`
	Native     bool   `json:"native"`
	// NoUpdate: termote update refuses this binary (a checkout, Homebrew,
	// a binary the installer did not lay out).
	NoUpdate bool `json:"noUpdate,omitempty"`
}

var winAbsRe = regexp.MustCompile(`^[A-Za-z]:/`)

// errPathHidden is validRemotePath's refusal of a control character or one
// that turns the text around.
var errPathHidden = errors.New("holds a control character or one that changes the text's direction")

// validRemotePath checks a path of the machine (goos: its OS) goes into the
// forced command unchanged: absolute, and nothing a shell or the
// authorized_keys format reads (quotes, backslash, $, `, newline). Nor does it
// hold a control character, C1 ones included, or a bidi one, since the key's
// line is printed for the user to copy. A Windows path is written with '/'.
func validRemotePath(p, goos string) error {
	if goos == "windows" {
		if !winAbsRe.MatchString(p) {
			return fmt.Errorf("%q is not an absolute path", p)
		}
	} else if !strings.HasPrefix(p, "/") {
		return fmt.Errorf("%q is not an absolute path", p)
	}
	for _, r := range p {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return fmt.Errorf("%q %w", p, errPathHidden)
		}
		if strings.ContainsRune("\"'\\$`", r) {
			return fmt.Errorf("%q holds a character the forced command cannot take", p)
		}
	}
	return nil
}

// errTermoteNotFound is the machine's answer when no Termote is on its PATH
// (nor in ~/.local/bin or Homebrew's bin).
var errTermoteNotFound = errors.New("Termote was not found on the machine: install it there first (https://termote.ohnice.app), " +
	"run 'termote link' there, or add it with --remote-exe <path of termote>")

// errTermoteTooOld is the machine's answer when its Termote predates
// machine whereami (and the bridge): whereami then holds only its path and,
// when it said, its version.
var errTermoteTooOld = errors.New("Termote on the machine is too old to be reached: update it there (termote update)")

// reportedVersionRe and reportedOSRe are the version and OS taken from a
// machine's whereami, which are printed at the user's terminal: a release or
// a development build's name (dev, v2.49.0-3-gabc1234), and a GOOS.
var (
	reportedVersionRe = regexp.MustCompile(`^[0-9A-Za-z.+_-]{1,64}$`)
	reportedOSRe      = regexp.MustCompile(`^[a-z0-9]{1,16}$`)
)

var oldVersionRe = regexp.MustCompile(`(?m)^Termote v(\S+)$`)

// parseWhereami reads whereami's output: the last line, as JSON. A version or
// an OS that is no plain word is dropped, as if the machine had not said.
func parseWhereami(out []byte) (whereami, error) {
	s := strings.TrimSpace(string(out))
	if strings.Contains(s, "TERMOTE-NOT-FOUND") {
		return whereami{}, errTermoteNotFound
	}
	if strings.Contains(s, "TERMOTE-OLD") {
		var w whereami
		for _, l := range strings.Split(s, "\n") {
			if exe, ok := strings.CutPrefix(strings.TrimSpace(l), "exe="); ok && validRemotePath(exe, "linux") == nil {
				w.Exe = exe
			}
		}
		if m := oldVersionRe.FindStringSubmatch(s); m != nil && versionRe.MatchString(m[1]) {
			w.Version = m[1]
		}
		return w, errTermoteTooOld
	}
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	var w whereami
	if err := json.Unmarshal([]byte(s), &w); err != nil || w.Exe == "" {
		return whereami{}, errors.New("the machine's Termote did not say where it lives (too old? update it there)")
	}
	if !reportedVersionRe.MatchString(w.Version) {
		w.Version = ""
	}
	if !reportedOSRe.MatchString(w.OS) {
		w.OS = ""
	}
	if w.OS == "windows" {
		w.Exe = strings.ReplaceAll(w.Exe, `\`, "/")
		w.SocketDir = ""
	}
	if err := validRemotePath(w.Exe, w.OS); err != nil {
		return whereami{}, err
	}
	if w.SocketDir != "" {
		if err := validRemotePath(w.SocketDir, w.OS); err != nil {
			return whereami{}, err
		}
	}
	return w, nil
}

// forcedCommand is the command the machine's key may run: its Termote's
// bridge, the socket dir fixed (sshd's environment may differ from the
// service's). Paths were checked by validRemotePath.
func forcedCommand(m machineRecord) string {
	if m.RemoteOS == "windows" {
		return `\"` + m.RemoteExe + `\" bridge`
	}
	cmd := "'" + m.RemoteExe + "' bridge"
	if m.SocketDir != "" {
		cmd += " --socket-dir '" + m.SocketDir + "'"
	}
	return cmd
}

// authorizedKeyLine is the line installed on the machine: the forced
// command, restrict (no PTY, no forwarding of any kind), the public key.
func authorizedKeyLine(m machineRecord, pub string) string {
	return `command="` + forcedCommand(m) + `",restrict ` + strings.TrimSpace(pub)
}

// publicKeyBlob is the base64 field of a public key line.
func publicKeyBlob(pub string) string {
	f := strings.Fields(pub)
	if len(f) < 2 {
		return ""
	}
	return f[1]
}
