package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"time"
)

// How the terminal backend's binary was installed, which says how it is
// updated. Only the kinds a button may run (muxButtonKind) are updated by
// Termote, unprivileged; every other kind shows its command.
const (
	muxKindHomebrew      = "homebrew"
	muxKindHerdrSelf     = "herdr-installer"
	muxKindHcSelf        = "hc-installer"
	muxKindCargo         = "cargo"
	muxKindWinget        = "winget"
	muxKindWingetMachine = "winget-machine"
	muxKindScoop         = "scoop"
	muxKindScoopGlobal   = "scoop-global"
	muxKindChoco         = "choco"
	muxKindPsmuxSetup    = "psmux-setup"
	muxKindNix           = "nix"
	muxKindMise          = "mise"
	muxKindSnap          = "snap"
	muxKindMacPorts      = "macports"
	muxKindApt           = "apt"
	muxKindDnf           = "dnf"
	muxKindZypper        = "zypper"
	muxKindPacman        = "pacman"
	muxKindApk           = "apk"
	muxKindContainer     = "container"
	muxKindManual        = "manual"
	muxKindNotFound      = "not-found"
)

// The warnings the route gives, each a sentence in the PWA.
const (
	// The newer release is older than the oldest Termote drives.
	muxWarnBelowMinimum = "below_minimum"
	// Herdr's newer release speaks another protocol, herdr-core's is of
	// another generation: Termote would not reach it.
	muxWarnProtocol = "protocol_mismatch"
	// The newer version could not be read.
	muxWarnCheckFailed = "check_failed"
	// brew keeps a pinned formula where it is.
	muxWarnPinned = "pinned"
	// Homebrew's Cellar is not this user's to write, or the server runs
	// as root (brew refuses root): its command runs in a terminal.
	muxWarnBrewNotWritable = "brew_not_writable"
	// The command needs an administrator's terminal (winget's machine
	// scope, a global scoop, choco).
	muxWarnElevated = "elevated"
	// psmux's running server locks its exe: it has to be stopped, which
	// ends every session.
	muxWarnEndsSessions = "ends_sessions"
	// The running backend server is older than its binary: it uses the
	// new one once the user restarts it, which Termote never does.
	muxWarnRestartBackend = "restart_backend"
)

// muxUpdateEnv is what classifying a binary reads of the machine; tests set
// every field.
type muxUpdateEnv struct {
	goos      string
	home      string
	container bool
	root      bool
	getenv    func(string) string
	stat      func(string) (fs.FileInfo, error)
	readFile  func(string) ([]byte, error)
	// writable reports whether this user may write dir.
	writable func(dir string) bool
	// owner names the system package manager that installed path (apt,
	// dnf, zypper, pacman, apk) or "".
	owner func(ctx context.Context, path string) string
	// real resolves a directory's symlinks (macOS's /var is /private/var,
	// Fedora Atomic's /home is /var/home), or returns it as it is; nil is
	// muxRealDir.
	real func(dir string) string
}

// realDir is dir resolved as the binary's path is: both sides of a
// comparison resolved, never one.
func (e muxUpdateEnv) realDir(dir string) string {
	if e.real == nil {
		return muxRealDir(dir)
	}
	return e.real(dir)
}

// under is muxUnder against dir as written, then against dir resolved:
// the binary's path is resolved, a prefix or a variable may not be.
func (e muxUpdateEnv) under(p, dir string) (string, bool) {
	if rest, ok := muxUnder(e.goos, p, dir); ok {
		return rest, true
	}
	return muxUnder(e.goos, p, e.realDir(dir))
}

// inDir: p sits directly in dir, as written or resolved.
func (e muxUpdateEnv) inDir(p, dir string) bool {
	d := path.Dir(p)
	return d == path.Clean(dir) || d == e.realDir(dir)
}

// muxInstall is a classified binary.
type muxInstall struct {
	Kind string
	// Bin is the path the backend runs, Resolved the file it points at.
	Bin, Resolved string
	// Prefix is Homebrew's prefix, Dir cargo's bin directory.
	Prefix, Dir string
	// Package is the backend's name in its package manager.
	Package string
	// NoWrite: Homebrew's Cellar cannot be written by this user.
	NoWrite bool
}

// muxPackage is the backend's package name: psmux on Windows (its tmux.exe
// is an alias), herdr-core for hc.
func muxPackage(backend string) string {
	switch backend {
	case "hc":
		return "herdr-core"
	}
	return backend
}

// muxPath normalizes p for comparing: forward slashes everywhere, and on
// Windows lower case (its paths ignore case).
func muxPath(goos, p string) string {
	if goos == "windows" {
		return strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	}
	return p
}

// muxIsAbs reports whether p is absolute on goos: a drive or a share on
// Windows (never one relative to the current drive), a leading / elsewhere.
func muxIsAbs(goos, p string) bool {
	if goos != "windows" {
		return strings.HasPrefix(p, "/")
	}
	if strings.HasPrefix(p, `\\`) {
		return len(p) > 2
	}
	return len(p) >= 3 && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// muxUnder reports whether p is inside dir (never dir itself), and the rest
// of p after it.
func muxUnder(goos, p, dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	d := strings.TrimSuffix(muxPath(goos, dir), "/") + "/"
	n := muxPath(goos, p)
	if !strings.HasPrefix(n, d) {
		return "", false
	}
	return n[len(d):], true
}

// muxJoin joins path elements with the OS's separator.
func muxJoin(goos string, elem ...string) string {
	if goos == "windows" {
		return strings.Join(elem, `\`)
	}
	return path.Join(elem...)
}

// muxBase is p's file name without .exe, in lower case on Windows.
func muxBase(goos, p string) string {
	b := path.Base(muxPath(goos, p))
	if goos == "windows" {
		b = strings.TrimSuffix(b, ".exe")
	}
	return b
}

// muxBrewPrefixesFor is muxBrewPrefixes; tests use a temporary one.
var muxBrewPrefixesFor = muxBrewPrefixes

// muxBrewPrefixes are where Homebrew and Linuxbrew live.
func muxBrewPrefixes(home string) []string {
	return []string{"/opt/homebrew", "/usr/local", "/home/linuxbrew/.linuxbrew", path.Join(home, ".linuxbrew")}
}

// classifyMuxBin says how the binary at bin (resolved: the file it points
// at) was installed, first match wins. Everything it reads comes from the
// server's own resolution of its backend, never from a client.
func classifyMuxBin(ctx context.Context, e muxUpdateEnv, backend, bin, resolved string) muxInstall {
	in := muxInstall{Kind: muxKindManual, Bin: bin, Resolved: resolved, Package: muxPackage(backend)}
	g := e.goos
	if e.container {
		in.Kind = muxKindContainer
		return in
	}
	exists := func(p string) bool { _, err := e.stat(p); return err == nil }
	if g != "windows" {
		for _, prefix := range muxBrewPrefixesFor(e.home) {
			rest, ok := e.under(resolved, path.Join(prefix, "Cellar"))
			if !ok {
				continue
			}
			formula, _, _ := strings.Cut(rest, "/")
			if formula != in.Package || !exists(path.Join(prefix, "bin", "brew")) {
				break
			}
			in.Kind, in.Prefix = muxKindHomebrew, prefix
			in.NoWrite = e.root || !e.writable(path.Join(prefix, "Cellar"))
			return in
		}
		if _, ok := e.under(resolved, "/nix/store"); ok {
			in.Kind = muxKindNix
			return in
		}
	}
	miseData := e.getenv("MISE_DATA_DIR")
	if miseData == "" {
		miseData = muxJoin(g, e.home, ".local", "share", "mise")
		if g == "windows" && e.getenv("LOCALAPPDATA") != "" {
			miseData = muxJoin(g, e.getenv("LOCALAPPDATA"), "mise")
		}
	}
	if _, ok := e.under(resolved, miseData); ok {
		in.Kind = muxKindMise
		return in
	}
	switch backend {
	case "hc":
		if muxHcInstaller(e, resolved) {
			in.Kind = muxKindHcSelf
			return in
		}
	case "herdr":
		if muxHerdrInstaller(e, resolved) {
			in.Kind = muxKindHerdrSelf
			return in
		}
	}
	if dir, ok := muxCargo(e, backend, resolved); ok {
		in.Kind, in.Dir = muxKindCargo, dir
		return in
	}
	if g == "windows" {
		if k := muxWindowsKind(e, resolved); k != "" {
			in.Kind = k
			return in
		}
		return in
	}
	// /snap/bin/tmux points at snap itself: the path the backend runs says.
	_, snapBin := muxUnder(g, bin, "/snap")
	if _, ok := muxUnder(g, resolved, "/snap"); ok || snapBin {
		in.Kind = muxKindSnap
		return in
	}
	if _, ok := muxUnder(g, resolved, "/opt/local"); ok && g == "darwin" {
		in.Kind = muxKindMacPorts
		return in
	}
	if g == "linux" {
		if k := e.owner(ctx, resolved); k != "" {
			in.Kind = k
		}
	}
	return in
}

// muxHcInstaller: herdr-core's installer put resolved there:
// $HC_INSTALL_DIR or ~/.local/bin/herdr-core, the signed Herdr Core.app on
// macOS, %LOCALAPPDATA%\Programs\herdr-core on Windows.
func muxHcInstaller(e muxUpdateEnv, resolved string) bool {
	g := e.goos
	if g == "windows" {
		_, ok := muxUnder(g, resolved, muxJoin(g, e.getenv("LOCALAPPDATA"), "Programs", "herdr-core"))
		return ok && e.getenv("LOCALAPPDATA") != ""
	}
	if g == "darwin" && strings.Contains(resolved, "/Herdr Core.app/Contents/MacOS/") {
		return true
	}
	dir := e.getenv("HC_INSTALL_DIR")
	if dir == "" {
		dir = path.Join(e.home, ".local", "bin")
	}
	return e.inDir(resolved, dir) && path.Base(resolved) == "herdr-core"
}

// muxHerdrInstaller: Herdr's installer put resolved there:
// $HERDR_INSTALL_DIR or ~/.local/bin/herdr; on Windows a release folder of
// ~\.herdr\packages\standalone ($HERDR_HOME), which the links in
// %LOCALAPPDATA%\Programs\Herdr point at.
func muxHerdrInstaller(e muxUpdateEnv, resolved string) bool {
	g := e.goos
	if g == "windows" {
		home := e.getenv("HERDR_HOME")
		if home == "" {
			home = muxJoin(g, e.home, ".herdr")
		}
		if _, ok := e.under(resolved, muxJoin(g, home, "packages", "standalone")); ok {
			return true
		}
		_, ok := muxUnder(g, resolved, muxJoin(g, e.getenv("LOCALAPPDATA"), "Programs", "Herdr"))
		return ok && e.getenv("LOCALAPPDATA") != ""
	}
	dir := e.getenv("HERDR_INSTALL_DIR")
	if dir == "" {
		dir = path.Join(e.home, ".local", "bin")
	}
	return e.inDir(resolved, dir) && path.Base(resolved) == "herdr"
}

// muxCargo: resolved is in cargo's bin directory and cargo's list of
// installs names the backend's crate with that binary.
func muxCargo(e muxUpdateEnv, backend, resolved string) (string, bool) {
	g := e.goos
	home := e.getenv("CARGO_HOME")
	if home == "" {
		home = muxJoin(g, e.home, ".cargo")
	}
	dir := muxJoin(g, home, "bin")
	rest, ok := e.under(resolved, dir)
	if !ok || strings.Contains(rest, "/") {
		return "", false
	}
	b, err := e.readFile(muxJoin(g, home, ".crates2.json"))
	if err != nil || len(b) > 4<<20 {
		return "", false
	}
	var list struct {
		Installs map[string]struct {
			Bins []string `json:"bins"`
		} `json:"installs"`
	}
	if json.Unmarshal(b, &list) != nil {
		return "", false
	}
	crate := muxPackage(backend)
	for key, v := range list.Installs {
		// "zellij 0.46.0 (registry+https://github.com/rust-lang/crates.io-index)"
		if name, _, _ := strings.Cut(key, " "); name != crate {
			continue
		}
		for _, b := range v.Bins {
			if muxBase(g, b) == muxBase(g, rest) {
				return dir, true
			}
		}
	}
	return "", false
}

// muxWindowsKind classifies a Windows path: winget (user or machine scope),
// scoop (user or global), choco, psmux's own setup.
func muxWindowsKind(e muxUpdateEnv, resolved string) string {
	g := e.goos
	local := e.getenv("LOCALAPPDATA")
	under := func(dir string, elem ...string) bool {
		if dir == "" {
			return false
		}
		_, ok := muxUnder(g, resolved, muxJoin(g, append([]string{dir}, elem...)...))
		return ok
	}
	scoop := e.getenv("SCOOP")
	if scoop == "" && e.getenv("USERPROFILE") != "" {
		scoop = muxJoin(g, e.getenv("USERPROFILE"), "scoop")
	}
	scoopGlobal := e.getenv("SCOOP_GLOBAL")
	if scoopGlobal == "" && e.getenv("ProgramData") != "" {
		scoopGlobal = muxJoin(g, e.getenv("ProgramData"), "scoop")
	}
	switch {
	case under(local, "Microsoft", "WinGet", "Packages"):
		return muxKindWinget
	case under(e.getenv("ProgramFiles"), "WinGet", "Packages"):
		return muxKindWingetMachine
	case under(scoop):
		return muxKindScoop
	case under(scoopGlobal):
		return muxKindScoopGlobal
	case under(e.getenv("ProgramData"), "chocolatey"):
		return muxKindChoco
	case under(local, "psmux"):
		return muxKindPsmuxSetup
	}
	return ""
}

// muxZypperPath says an rpm system is openSUSE's; a test moves it.
var muxZypperPath = "/usr/bin/zypper"

// muxPackageOwner asks the system's package manager which package owns p:
// argv only, a fixed absolute path for each tool (never PATH), 5 s each.
func muxPackageOwner(ctx context.Context, p string) string {
	type q struct {
		bin  string
		args []string
		kind string
	}
	rpm := muxKindDnf
	if _, err := os.Stat(muxZypperPath); err == nil {
		rpm = muxKindZypper
	}
	for _, c := range []q{
		{"/usr/bin/dpkg-query", []string{"-S", p}, muxKindApt},
		{"/usr/bin/rpm", []string{"-qf", p}, rpm},
		{"/usr/bin/pacman", []string{"-Qo", p}, muxKindPacman},
		{"/sbin/apk", []string{"info", "--who-owns", p}, muxKindApk},
	} {
		if _, err := os.Stat(c.bin); err != nil {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := exec.CommandContext(cctx, c.bin, c.args...).Run()
		cancel()
		if err == nil {
			return c.kind
		}
	}
	return ""
}

// muxButtonKind: a kind whose update this user runs without admin rights,
// and which Termote runs (psmux's never: it ends every session).
func muxButtonKind(backend string, in muxInstall) bool {
	switch in.Kind {
	case muxKindHomebrew:
		return !in.NoWrite && (backend == "tmux" || backend == "zellij" || backend == "herdr")
	case muxKindHerdrSelf:
		return backend == "herdr"
	case muxKindHcSelf:
		return backend == "hc"
	case muxKindCargo:
		return backend == "zellij"
	}
	return false
}

// muxUpdateArgv is the update a button runs: absolute paths, no shell. nil
// when the kind has none, or cargo's tools are not beside the binary.
func muxUpdateArgv(e muxUpdateEnv, backend string, in muxInstall, latest string) []string {
	if !muxButtonKind(backend, in) {
		return nil
	}
	exe := ""
	if e.goos == "windows" {
		exe = ".exe"
	}
	switch in.Kind {
	case muxKindHomebrew:
		return []string{path.Join(in.Prefix, "bin", "brew"), "upgrade", "--formula", in.Package}
	case muxKindHerdrSelf:
		// Never --handoff: the running server keeps its panes.
		return []string{in.Bin, "update"}
	case muxKindHcSelf:
		// The version the guards checked, never --force (another generation).
		if latest == "" {
			return nil
		}
		return []string{in.Bin, "update", "--version", latest, "--json"}
	case muxKindCargo:
		// The cargo of the binary's own bin directory, never PATH's;
		// cargo-binstall without QuickInstall, a third party's builds.
		if b := muxJoin(e.goos, in.Dir, "cargo-binstall"+exe); muxExists(e, b) {
			return []string{b, "-y", "--disable-strategies", "quick-install", in.Package}
		}
		if b := muxJoin(e.goos, in.Dir, "cargo"+exe); muxExists(e, b) {
			return []string{b, "install", "--locked", in.Package}
		}
	}
	return nil
}

func muxExists(e muxUpdateEnv, p string) bool {
	_, err := e.stat(p)
	return err == nil
}

// muxShownCommand is the command a kind without a button shows, to run in
// a terminal (some as an administrator), and the warning that goes with it.
func muxShownCommand(goos, backend string, in muxInstall) (string, string) {
	p := in.Package
	switch in.Kind {
	case muxKindHomebrew:
		return muxQuoteWords(goos, []string{path.Join(in.Prefix, "bin", "brew"), "upgrade", "--formula", p}), muxWarnBrewNotWritable
	case muxKindApt:
		return "sudo apt install --only-upgrade " + p, ""
	case muxKindDnf:
		return "sudo dnf upgrade " + p, ""
	case muxKindZypper:
		return "sudo zypper update " + p, ""
	case muxKindPacman:
		// Arch never upgrades one package alone.
		return "sudo pacman -Syu", ""
	case muxKindApk:
		return "sudo apk upgrade " + p, ""
	case muxKindMacPorts:
		return "sudo port selfupdate && sudo port upgrade " + p, ""
	case muxKindSnap:
		return "sudo snap refresh " + p, ""
	case muxKindNix:
		return "nix profile upgrade " + p, ""
	case muxKindMise:
		return "mise upgrade " + p, ""
	case muxKindCargo:
		return "cargo install --locked " + p, ""
	case muxKindWinget:
		return "winget upgrade --id marlocarlo.psmux --exact", ""
	case muxKindWingetMachine:
		return "winget upgrade --id marlocarlo.psmux --exact", muxWarnElevated
	case muxKindScoop:
		return "scoop update psmux", ""
	case muxKindScoopGlobal:
		return "scoop update -g psmux", muxWarnElevated
	case muxKindChoco:
		return "choco upgrade psmux -y", muxWarnElevated
	case muxKindHerdrSelf, muxKindHcSelf:
		return muxQuoteWords(goos, []string{in.Bin, "update"}), ""
	case muxKindManual:
		// The self-updaters work on a copy put in place by hand.
		if backend == "herdr" || backend == "hc" {
			return muxQuoteWords(goos, []string{in.Bin, "update"}), ""
		}
	}
	return "", ""
}

// muxReleaseURL is the release page a backend without an updater links to.
func muxReleaseURL(backend string) string {
	switch backend {
	case "zellij":
		return "https://github.com/zellij-org/zellij/releases/latest"
	case "psmux":
		return "https://github.com/psmux/psmux/releases/latest"
	case "tmux":
		return "https://github.com/tmux/tmux/releases/latest"
	}
	return ""
}

var muxSafeWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./\\-]+$`)

// muxQuoteWords shows argv as one line a user can paste into a shell: a
// word with anything but safe characters in single quotes, POSIX's, or on
// Windows PowerShell's (a quote doubled, & before a quoted program).
func muxQuoteWords(goos string, argv []string) string {
	words := make([]string, len(argv))
	for i, a := range argv {
		switch {
		case muxSafeWord.MatchString(a):
			words[i] = a
		case goos == "windows":
			words[i] = "'" + strings.ReplaceAll(a, "'", "''") + "'"
			if i == 0 {
				words[i] = "& " + words[i]
			}
		default:
			words[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(words, " ")
}

// Versions each backend prints: tmux -V ("tmux 3.6a", "tmux next-3.7",
// psmux's first line "tmux 3.4.0"), zellij/herdr/hc --version.
var (
	muxTmuxVersionRe = regexp.MustCompile(`^tmux ((?:next-)?[0-9]{1,4}\.[0-9]{1,4}(?:\.[0-9]{1,4})?[a-z]?)$`)
	muxSemverRe      = regexp.MustCompile(`^(?:zellij|herdr|hc|herdr-core) ([0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(?:-[0-9A-Za-z.]{1,32})?)(?: .*)?$`)
)

// parseMuxVersion reads the version from the first line of a backend's
// version output, "" when it is not one.
func parseMuxVersion(backend, out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	line = strings.TrimSpace(line)
	if backend == "tmux" || backend == "psmux" {
		if m := muxTmuxVersionRe.FindStringSubmatch(line); m != nil {
			return m[1]
		}
		return ""
	}
	if m := muxSemverRe.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}

// muxVersionArgs is how each backend prints its version.
func muxVersionArgs(backend string) []string {
	if backend == "tmux" || backend == "psmux" {
		return []string{"-V"}
	}
	return []string{"--version"}
}

// muxNewer reports whether latest is newer than installed. tmux versions
// ("3.6a") compare by their numbers, then the letter.
func muxNewer(installed, latest string) bool {
	if installed == "" || latest == "" {
		return false
	}
	a, b := strings.TrimPrefix(installed, "next-"), strings.TrimPrefix(latest, "next-")
	ta, tb := muxTmuxSuffix(a), muxTmuxSuffix(b)
	a, b = strings.TrimSuffix(a, ta), strings.TrimSuffix(b, tb)
	if !validHcVersion(muxThree(a)) || !validHcVersion(muxThree(b)) {
		return false
	}
	if c := compareVersions(muxThree(b), muxThree(a)); c != 0 {
		return c > 0
	}
	return tb > ta
}

// muxTmuxSuffix is a tmux version's trailing letter ("a" of "3.6a").
func muxTmuxSuffix(v string) string {
	if n := len(v); n > 0 && v[n-1] >= 'a' && v[n-1] <= 'z' && !strings.Contains(v, "-") {
		return v[n-1:]
	}
	return ""
}

// muxThree pads "3.6" to "3.6.0".
func muxThree(v string) string {
	core, pre, hasPre := strings.Cut(v, "-")
	if strings.Count(core, ".") == 1 {
		core += ".0"
	}
	if hasPre {
		return core + "-" + pre
	}
	return core
}
