package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The exit statuses of termote backend install, besides 2 for its usage.
const (
	// backendRefused: nothing was tried (root, a container, no build, no
	// yes, one too old is there).
	backendRefused = 3
	// backendIncompatible: upstream's release is not one Termote drives.
	backendIncompatible = 4
	// backendDownload: the release could not be read or downloaded, or was
	// damaged.
	backendDownload = 5
	// backendFailed: the installer failed, or what it left does not run.
	backendFailed = 6
	// backendRolledBack: termote backend switch could not use the new
	// backend, and Termote runs the old one again.
	backendRolledBack = 7
	// backendUnfinished: it changed the backend, but not everything was made
	// there yet; the same command goes on.
	backendUnfinished = 8
)

var backendCodes = map[int]string{backendRefused: "refused", backendIncompatible: "incompatible",
	backendDownload: "download", backendFailed: "failed", backendRolledBack: "rolled_back", backendUnfinished: "unfinished"}

// backendInstallLock is held in the state dir while an install runs.
const backendInstallLock = "backend-install.lock"

// backendResult is install --json.
type backendResult struct {
	Backend string `json:"backend"`
	OK      bool   `json:"ok"`
	// Already: it was there and nothing was installed.
	Already bool   `json:"already,omitempty"`
	Version string `json:"version,omitempty"`
	Code    string `json:"code,omitempty"`
	Error   string `json:"error,omitempty"`
}

func (c *cli) backendInstall(args []string) error {
	asJSON, yes := false, false
	fs := c.newFlagSet("backend install")
	fs.BoolVar(&asJSON, "json", false, "")
	fs.BoolVar(&yes, "yes", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 || backendCommand(pos[0]) == "" {
		return usageError(backendUsage)
	}
	mux := pos[0]
	res := backendResult{Backend: mux}
	out := c.out
	if asJSON {
		// Only the result goes to stdout.
		c.out = c.errOut
	}
	if err = c.installBackend(mux, yes, &res); err == nil && !res.Already {
		c.sayInstalled(mux)
	}
	c.out = out
	if !asJSON {
		return err
	}
	res.OK = err == nil
	if err != nil {
		res.Error, res.Code = err.Error(), backendCodes[backendFailed]
		var ee *exitError
		if errors.As(err, &ee) {
			res.Code = backendCodes[ee.code]
			err = &exitError{code: ee.code}
		}
	}
	if jerr := c.backendJSON(res); jerr != nil {
		return jerr
	}
	return err
}

func backendErr(code int, format string, a ...any) error {
	return &exitError{code: code, msg: fmt.Sprintf(format, a...)}
}

// because is err, made by backendErr, with its cause in one line.
func because(err error, cause string) error {
	var ee *exitError
	if errors.As(err, &ee) {
		cause, _, _ = strings.Cut(strings.TrimSpace(cause), "\n")
		ee.cause = cause
	}
	return err
}

func (c *cli) installBackend(mux string, yes bool, res *backendResult) error {
	name := c.backendName(mux)
	if mux == "zellij" && c.goos == "windows" {
		return backendErr(backendRefused, "%v", errZellijWindows)
	}
	host := c.backendMachine()
	if host.container {
		return backendErr(backendRefused, "this is a container: its backend comes with its image (termote container up --mux <backend>)")
	}
	if host.root {
		return backendErr(backendRefused, "run it as your own user, not as root and not with sudo: %s is installed for one user", name)
	}
	now := c.backendState(mux)
	if now.Usable {
		res.Already, res.Version = true, now.Version
		c.infof("%s is already here", strings.TrimSpace(name+" "+now.Version))
		return nil
	}
	if now.Installed {
		return backendErr(backendRefused, "%s", now.Problem)
	}
	way := c.backendWayFor(mux)
	if way.Action != muxActionButton {
		how := way.Command
		if how == "" {
			how = way.Reason + "; see " + way.URL
		} else {
			how = "install it yourself: " + how
		}
		return backendErr(backendRefused, "Termote cannot install %s here: %s", name, how)
	}
	latest := muxLatest{}
	if way.argv == nil {
		var err error
		if latest, err = c.backendRelease(mux); err != nil {
			return err
		}
	}
	if !yes {
		if !c.interactive {
			return backendErr(backendRefused, "nothing was installed: without a terminal to ask in, pass --yes")
		}
		for _, line := range c.backendQuestion(mux, latest.Version, way) {
			fmt.Fprintln(c.out, line)
		}
		if !c.confirm("Install it?") {
			return backendErr(backendRefused, "nothing was installed")
		}
	}
	if err := c.ensureStateDir(); err != nil {
		return err
	}
	unlock, err := lockStateFile(filepath.Join(c.stateDir(), backendInstallLock), 0)
	if errors.Is(err, errStateLockTimeout) {
		return backendErr(backendRefused, "another termote backend install is running")
	} else if err != nil {
		return err
	}
	defer unlock()
	c.infof("Installing %s...", strings.TrimSpace(name+" "+latest.Version))
	if err := c.runBackendInstaller(mux, latest.Version, way); err != nil {
		return err
	}
	if res.Version, err = c.checkInstalled(mux, latest); err != nil {
		return err
	}
	c.auditToServerLog(auditLine("backend_install", "backend", mux, "version", res.Version, "by", "cli"))
	c.infof("%s is installed", strings.TrimSpace(name+" "+res.Version))
	return nil
}

// sayInstalled says how Termote uses mux, just installed on its own.
func (c *cli) sayInstalled(mux string) {
	if cfg, err := c.loadConfig(); err == nil && cfg == nil {
		c.infof("Next: termote start --mux %s", mux)
	} else if err == nil && cfg.Mux != mux {
		c.infof("Termote keeps the backend it uses (%s); to move to this one: termote backend switch %s", cfg.Mux, mux)
	}
}

// backendRelease reads the newest release and refuses one Termote would not
// reach, as an update does (muxUpdater.guard).
func (c *cli) backendRelease(mux string) (muxLatest, error) {
	name := c.backendName(mux)
	src := newMuxLatestSource(c.version)
	l, err := src.latest(context.Background(), mux, muxInstall{Kind: muxKindManual}, true)
	if err != nil {
		return l, backendErr(backendDownload, "could not read the newest %s release: %v", name, err)
	}
	u := &muxUpdater{backend: mux, latest: src}
	switch u.guard(context.Background(), muxInstall{Kind: muxKindManual}, l, false) {
	case "":
		return l, nil
	case muxWarnBelowMinimum:
		return l, backendErr(backendIncompatible, "the newest %s, %s, is older than the oldest this Termote works with", name, l.Version)
	}
	return l, backendErr(backendIncompatible, "%s %s is made for a newer Termote than this one; run: termote update", name, l.Version)
}

// backendQuestion says what a yes installs.
func (c *cli) backendQuestion(mux, version string, way backendWay) []string {
	name := c.backendName(mux)
	if way.argv != nil {
		lines := []string{"Termote runs: " + strings.Join(way.argv, " ")}
		if c.goos == "windows" {
			lines = append(lines, "This accepts the agreements of winget's source and of the package.")
		}
		return lines
	}
	from, dir := "https://herdr.dev", "~/.local/bin"
	if mux == "hc" {
		from = "https://releases.herdr.dev"
	}
	if c.goos == "windows" {
		dir = `%LOCALAPPDATA%\Programs\herdr-core`
		if mux == "herdr" {
			dir = `%USERPROFILE%\.herdr`
		}
	}
	lines := []string{
		fmt.Sprintf("%s %s, for your user only, into %s.", name, version, dir),
		fmt.Sprintf("Termote runs the copy it carries of %s's installer. It downloads the release that %s names and checks its SHA-256.", name, from),
	}
	if mux == "hc" {
		early := "herdr-core is an early version."
		if c.goos != "darwin" {
			early = "herdr-core is an early version, and its files are not signed."
		}
		lines = append(lines, early)
		if c.goos == "linux" {
			lines = append(lines, "When it starts it turns on systemd linger for your user: your services then keep running after you log out.")
		}
	}
	return lines
}

// backendScriptDrop are the variables that would change what the carried
// scripts download, check or write. A user who wants them runs upstream's
// installer.
var backendScriptDrop = []string{
	"HERDR_RELEASES_URL", "HC_VERSION", "HC_INSTALL_DIR", "HC_BUNDLE_ONLY",
	"HERDR_INSTALL_DIR", "HERDR_CHANNEL", "HERDR_MANIFEST_URL", "HERDR_EXPECTED_BUILD_ID", "HERDR_HOME",
}

// backendScriptEnv is env for a carried script: without backendScriptDrop
// and TERMOTE_*, names compared without case. version pins herdr-core's.
func backendScriptEnv(env []string, goos, home, mux, version string) []string {
	var out []string
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		k = strings.ToUpper(k)
		drop := strings.HasPrefix(k, "TERMOTE_")
		for _, d := range backendScriptDrop {
			drop = drop || k == d
		}
		// PowerShell 7's module folders break the commands of Windows' own.
		drop = drop || goos == "windows" && k == "PSMODULEPATH"
		drop = drop || goos != "windows" && k == "HOME"
		if !drop {
			out = append(out, kv)
		}
	}
	if goos != "windows" {
		out = append(out, "HOME="+home)
	}
	if mux == "hc" {
		out = append(out, "HC_VERSION="+version)
	}
	return out
}

// withTempDir is env with dir as the folder for temporary files.
func withTempDir(env []string, goos, dir string) []string {
	names := []string{"TMPDIR"}
	if goos == "windows" {
		names = []string{"TMP", "TEMP"}
	}
	var out []string
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, k) }) {
			out = append(out, kv)
		}
	}
	for _, n := range names {
		out = append(out, n+"="+dir)
	}
	return out
}

// backendDownloadRe is what the carried scripts and curl say when the
// release could not be had; backendSpaceRe a full disk, which curl reports
// while downloading too.
var (
	backendDownloadRe = regexp.MustCompile(`(?i)can(?:not|'t) reach|download failed|failed to download|checksum`)
	backendSpaceRe    = regexp.MustCompile(`(?i)no space left|not enough space|curl: \(23\)`)
)

// runBackendInstaller runs the package manager's command, or the carried
// script: on standard input for sh, as its authors have it run, and as a
// file for PowerShell, whose exit status then says how it went.
func (c *cli) runBackendInstaller(mux, version string, way backendWay) error {
	argv, stdin, env, limit := way.argv, "", os.Environ(), time.Duration(0)
	var absent []string
	if argv == nil {
		limit, absent = backendTimeLimits[mux], c.backendLeftovers(mux)
		// Its temporary files go here, so none stay when it is ended.
		tmp, err := os.MkdirTemp("", "termote-backend-*")
		if err != nil {
			return backendErr(backendFailed, "could not make a temporary folder: %v", err)
		}
		defer os.RemoveAll(tmp)
		env = withTempDir(env, c.goos, tmp)
		ext := ".sh"
		if c.goos == "windows" {
			ext = ".ps1"
		}
		script, err := backendScriptFS.ReadFile("backend_scripts/" + mux + "-install" + ext)
		if err != nil {
			return err
		}
		if c.goos == "windows" {
			file := filepath.Join(tmp, "install.ps1")
			if err := os.WriteFile(file, script, 0o600); err != nil {
				return backendErr(backendFailed, "could not write the installer: %v", err)
			}
			argv = []string{"powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file}
			if mux == "herdr" {
				// Named, it never runs a herdr it finds to ask for its channel.
				argv = append(argv, "-Channel", "stable")
			}
		} else {
			argv, stdin = []string{"/bin/sh", "-s"}, string(script)
		}
	}
	tail := &tailWriter{max: 4 << 10}
	err := backendRunner(io.MultiWriter(c.out, tail), stdin, backendScriptEnv(env, c.goos, c.home, mux, version), argv, limit)
	if err == nil {
		return nil
	}
	for _, p := range absent {
		os.Remove(p)
	}
	switch name := c.backendName(mux); {
	case errors.Is(err, errBackendTime):
		return backendErr(backendDownload, "%s was not installed: its installer did not end within %d minutes and was stopped", name, int(limit.Minutes()))
	case errors.Is(err, errBackendStopped):
		return backendErr(backendFailed, "%s was not installed: its installer was stopped", name)
	}
	said := tail.lastLine()
	if said == "" {
		said = err.Error()
	}
	code := backendFailed
	if text := string(tail.b); way.argv == nil && backendDownloadRe.MatchString(text) && !backendSpaceRe.MatchString(text) {
		code = backendDownload
	}
	return backendErr(code, "%s was not installed: %s", c.backendName(mux), said)
}

// checkInstalled runs what the installer left: it must be the release that
// was checked, and one start takes.
func (c *cli) checkInstalled(mux string, checked muxLatest) (string, error) {
	name := c.backendName(mux)
	bin, err := c.backendInstalledAt(mux)
	if err != nil {
		return "", backendErr(backendFailed, "the installer ended well, but %s is not there: %v", name, err)
	}
	out, err := c.run.Output("", nil, bin, muxVersionArgs(mux)...)
	version := parseMuxVersion(mux, string(out))
	if err != nil || version == "" {
		return "", backendErr(backendFailed, "%s was installed, but it does not run on this computer", name)
	}
	if checked.Version != "" && version != checked.Version {
		// Herdr's installer takes no version: a release made since the check
		// is checked now.
		again, err := c.backendRelease(mux)
		if err != nil {
			return "", err
		}
		if version != again.Version {
			return "", backendErr(backendFailed, "%s %s was installed instead of %s", name, version, checked.Version)
		}
	}
	if err := c.preflight(mux); err != nil {
		return "", backendErr(backendFailed, "%s %s was installed, but Termote cannot use it: %v", name, version, err)
	}
	return version, nil
}

// tailWriter keeps the last max bytes written.
type tailWriter struct {
	b   []byte
	max int
}

func (t *tailWriter) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if n := len(t.b) - t.max; n > 0 {
		t.b = append([]byte(nil), t.b[n:]...)
	}
	return len(p), nil
}

// lastLine is the last line with text, without colours.
func (t *tailWriter) lastLine() string {
	lines := bytes.Split(ansiRe.ReplaceAll(t.b, nil), []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if s := strings.TrimSpace(plainText(string(lines[i]))); s != "" {
			return s
		}
	}
	return ""
}
