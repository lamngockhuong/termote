package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// muxUpdateInfo is what GET /api/mux/mux-update answers: the backend, how
// it was installed, its version and the newer one when known, and what
// updates it. Action: "button" (the mux-update task runs Command), "command"
// (Command or URL, for the user to run), "none" (current, or nothing to
// offer).
type muxUpdateInfo struct {
	Backend       string   `json:"backend"`
	Kind          string   `json:"kind"`
	Version       string   `json:"version,omitempty"`
	ServerVersion string   `json:"serverVersion,omitempty"`
	Latest        string   `json:"latest,omitempty"`
	Newer         bool     `json:"newer"`
	Action        string   `json:"action"`
	Command       string   `json:"command,omitempty"`
	URL           string   `json:"url,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
	// SwitchTo is the backend Settings suggests to move to (termote backend
	// switch): herdr-core, or Herdr where it has no build. Only for tmux,
	// psmux and Zellij, and never in a container, whose backend comes with
	// its image.
	SwitchTo string `json:"switchTo,omitempty"`
}

const (
	muxActionButton  = "button"
	muxActionCommand = "command"
	muxActionNone    = "none"
)

// muxUpdateVersionWait bounds `<backend> --version` and the running server's
// version read. A variable only so tests can raise it on a loaded runner, or
// lower it to check the bound.
var muxUpdateVersionWait = 5 * time.Second

// muxOutputDrain is how long muxOutput still reads stdout once the wait is
// over: a child that outlives the command (a launcher's or a shim's) would
// otherwise keep the pipe open, and the read, past the wait.
const muxOutputDrain = time.Second

// muxUpdater finds, checks and builds the update of the server's backend.
type muxUpdater struct {
	backend string
	// resolve is the binary the backend runs, as it finds it.
	resolve func() (string, error)
	env     muxUpdateEnv
	// output runs bin with args and returns its stdout.
	output func(ctx context.Context, bin string, args ...string) ([]byte, error)
	// serverVersion is the running backend server's version, "" unknown.
	serverVersion func(ctx context.Context) string
	latest        *muxLatestSource
	// mu: one evaluation at a time, the route's and a run's; a second
	// waits for it (a route's then reads the cache it filled).
	mu sync.Mutex
}

// muxUpdaterFor is newMuxUpdater; tests give a backend a fake one.
var muxUpdaterFor = newMuxUpdater

// newMuxUpdater returns the updater of m, nil for a backend without one.
func newMuxUpdater(m Mux) *muxUpdater {
	u := &muxUpdater{env: defaultMuxUpdateEnv(), output: muxOutput, serverVersion: func(context.Context) string { return "" },
		latest: newMuxLatestSource(cliVersion)}
	switch mm := m.(type) {
	case tmuxMux:
		u.backend = "tmux"
		if tmuxIsPsmux {
			u.backend = "psmux"
		}
		u.resolve = func() (string, error) { return muxLookPath(tmuxBin) }
		u.serverVersion = tmuxServerVersion
	case *herdrMux:
		u.backend = "herdr"
		u.resolve = func() (string, error) { return herdrResolveBin(herdrBin) }
		u.serverVersion = func(context.Context) string { v, _ := mm.version.Load().(string); return v }
	case *zellijMux:
		u.backend = "zellij"
		u.resolve = func() (string, error) { return muxLookPath(zellijBin) }
	case *hcMux:
		u.backend = "hc"
		u.resolve = func() (string, error) { return mm.client.bin, nil }
	default:
		return nil
	}
	return u
}

func defaultMuxUpdateEnv() muxUpdateEnv {
	home, _ := os.UserHomeDir()
	return muxUpdateEnv{goos: runtime.GOOS, home: home, container: runningInContainer(), root: os.Geteuid() == 0,
		getenv: os.Getenv, stat: os.Stat, readFile: os.ReadFile, writable: muxDirWritable, owner: muxPackageOwner,
		real: muxRealDir}
}

// muxRealDir is dir with its symlinks resolved, or dir when that fails.
func muxRealDir(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		return r
	}
	return dir
}

// muxLookPath finds name in PATH as an absolute path: never one in the
// current directory.
func muxLookPath(name string) (string, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		return "", errors.New(name + " is not at an absolute path")
	}
	return p, nil
}

// muxOutput runs bin and returns its stdout. The read, not only the command,
// is bounded by muxUpdateVersionWait: stdout is a pipe muxOutput reads itself,
// so a command that exits at once while its child writes later still gives
// that output within the wait, and a child that keeps the pipe open past it is
// left behind after muxOutputDrain.
func muxOutput(ctx context.Context, bin string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, muxUpdateVersionWait)
	defer cancel()
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdout = pw
	err = cmd.Start()
	pw.Close()
	if err != nil {
		pr.Close()
		return nil, err
	}
	var out strings.Builder
	read := make(chan struct{})
	go func() {
		io.Copy(&cappedWriter{w: &out, n: 4 << 10}, pr)
		close(read)
	}()
	err = cmd.Wait()
	complete := true
	select {
	case <-read:
	case <-ctx.Done():
		select {
		case <-read:
		case <-time.After(muxOutputDrain):
			complete = false
		}
	}
	pr.Close()
	<-read
	if err == nil && !complete {
		err = ctx.Err()
	}
	return []byte(out.String()), err
}

// tmuxServerVersion reads the running tmux server's version ("" when none
// runs): one newer binary than its server waits for the user to restart it.
func tmuxServerVersion(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, muxUpdateVersionWait)
	defer cancel()
	out, err := tmuxCmd(ctx, "display-message", "-p", "#{version}").Output()
	if err != nil {
		return ""
	}
	return parseMuxVersion("tmux", "tmux "+strings.TrimSpace(string(out)))
}

// muxUpdateCheck is one evaluation: what the route shows and, for a
// button, the argv the task runs.
type muxUpdateCheck struct {
	info muxUpdateInfo
	argv []string
}

// check reads the backend's install, version and newer release (fresh:
// never from the cache, as a run does) and decides what updates it.
func (u *muxUpdater) check(ctx context.Context, fresh bool) muxUpdateCheck {
	info := muxUpdateInfo{Backend: u.backend, Kind: muxKindNotFound, Action: muxActionNone}
	if u.backend != "hc" && u.backend != "herdr" && !u.env.container {
		info.SwitchTo = osMuxes(u.env.goos, hostArch())[0]
	}
	bin, err := u.resolve()
	if err != nil || !muxIsAbs(u.env.goos, bin) {
		if err != nil {
			log.Printf("mux update: %s: %v", u.backend, err)
		}
		return muxUpdateCheck{info: info}
	}
	resolved := bin
	if r, err := filepath.EvalSymlinks(bin); err == nil {
		resolved = r
	}
	in := classifyMuxBin(ctx, u.env, u.backend, bin, resolved)
	info.Kind = in.Kind
	if out, err := u.output(ctx, bin, muxVersionArgs(u.backend)...); err == nil {
		info.Version = parseMuxVersion(u.backend, string(out))
	}
	info.ServerVersion = u.serverVersion(ctx)
	if muxNewer(info.ServerVersion, info.Version) {
		info.Warnings = append(info.Warnings, muxWarnRestartBackend)
	}
	if u.backend == "psmux" {
		info.Warnings = append(info.Warnings, muxWarnEndsSessions)
	}
	if in.Kind == muxKindContainer {
		// The image brings the backend: updating Termote makes it again.
		return muxUpdateCheck{info: info}
	}
	l, lerr := muxLatest{}, errMuxNoSource
	// Homebrew refuses root, and a root server runs no brew of another
	// user's prefix: the command alone.
	if in.Kind != muxKindHomebrew || !u.env.root {
		l, lerr = u.latest.latest(ctx, u.backend, in, fresh)
	}
	sourced := !errors.Is(lerr, errMuxNoSource)
	if lerr != nil && sourced {
		log.Printf("mux update: %s newer version: %v", u.backend, lerr)
	}
	switch {
	case lerr != nil:
	case in.Kind == muxKindHomebrew && l.Version == "":
		// brew lists only what is outdated.
		info.Latest = info.Version
	default:
		info.Latest = l.Version
		info.Newer = muxNewer(info.Version, l.Version) || in.Kind == muxKindHomebrew && l.Version != info.Version
	}
	known := lerr == nil
	if muxButtonKind(u.backend, in) {
		return u.buttonCheck(ctx, info, in, l, known, sourced, fresh)
	}
	if known && sourced && !info.Newer {
		return muxUpdateCheck{info: info}
	}
	// Its warning goes with the command shown.
	command, warn := muxShownCommand(u.env.goos, u.backend, in)
	if warn != "" {
		info.Warnings = append(info.Warnings, warn)
	}
	if lerr != nil && sourced {
		info.Warnings = append(info.Warnings, muxWarnCheckFailed)
	}
	info.Command = command
	if command == "" {
		info.URL = muxReleaseURL(u.backend)
	}
	if info.Command != "" || info.URL != "" {
		info.Action = muxActionCommand
	}
	return muxUpdateCheck{info: info}
}

// buttonCheck decides a kind Termote may update: a button only for a newer
// release the guards pass, else the command (a failed check, a pinned
// formula) or nothing (a release Termote would not reach).
func (u *muxUpdater) buttonCheck(ctx context.Context, info muxUpdateInfo, in muxInstall, l muxLatest, known, sourced, fresh bool) muxUpdateCheck {
	argv := muxUpdateArgv(u.env, u.backend, in, l.Version)
	shown := muxQuoteWords(u.env.goos, argv)
	if argv == nil {
		shown, _ = muxShownCommand(u.env.goos, u.backend, in)
	}
	switch {
	case !known:
		if sourced {
			info.Warnings = append(info.Warnings, muxWarnCheckFailed)
		}
		info.Action, info.Command = muxActionCommand, shown
		return muxUpdateCheck{info: info}
	case !info.Newer:
		return muxUpdateCheck{info: info}
	case l.Pinned:
		info.Warnings = append(info.Warnings, muxWarnPinned)
		info.Action, info.Command = muxActionCommand, shown
		return muxUpdateCheck{info: info}
	}
	if w := u.guard(ctx, in, l, fresh); w != "" {
		info.Warnings = append(info.Warnings, w)
		if w == muxWarnCheckFailed {
			info.Action, info.Command = muxActionCommand, shown
		}
		return muxUpdateCheck{info: info}
	}
	if argv == nil {
		info.Action, info.Command = muxActionCommand, shown
		return muxUpdateCheck{info: info}
	}
	info.Action, info.Command = muxActionButton, shown
	return muxUpdateCheck{info: info, argv: argv}
}

// guard: the newer release is one Termote drives. Its minimum (Zellij,
// herdr-core), Herdr's protocol (from Herdr's manifest, also for a brew
// install), herdr-core's generation.
func (u *muxUpdater) guard(ctx context.Context, in muxInstall, l muxLatest, fresh bool) string {
	switch u.backend {
	case "zellij":
		if compareVersions(l.Version, muxMinString(zellijMinVersion)) < 0 {
			return muxWarnBelowMinimum
		}
	case "hc":
		if compareVersions(l.Version, hcMinVersion) < 0 {
			return muxWarnBelowMinimum
		}
		if l.Generation != hcGeneration {
			return muxWarnProtocol
		}
	case "herdr":
		m := l
		if in.Kind == muxKindHomebrew {
			var err error
			// The manifest's protocol is its release's: one brew does not
			// install yet is no answer for brew's.
			if m, err = u.latest.latest(ctx, "herdr", muxInstall{Kind: muxKindManual}, fresh); err != nil || m.Version != l.Version {
				return muxWarnCheckFailed
			}
		}
		if m.Protocol != herdrProtocol {
			return muxWarnProtocol
		}
	}
	return ""
}

func muxMinString(v [3]int) string {
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}

// muxUpdateTimeout bounds the route's evaluation: brew and the newer
// version's read each have their own, shorter, limit.
const muxUpdateTimeout = 30 * time.Second

// steps is the mux-update task's line, from a fresh evaluation: nil when no
// button would show now.
func (u *muxUpdater) steps(ctx context.Context) [][]string {
	ctx, cancel := context.WithTimeout(ctx, muxUpdateTimeout)
	defer cancel()
	u.mu.Lock()
	defer u.mu.Unlock()
	c := u.check(ctx, true)
	if c.argv == nil {
		return nil
	}
	return [][]string{c.argv}
}

// muxUpdateRoute serves GET /api/mux/mux-update.
type muxUpdateRoute struct {
	u       *muxUpdater
	allowed hostAllowlist
}

// handle answers a same-site GET of a full client: the answer names paths
// under the user's home.
func (rt *muxUpdateRoute) handle(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if msg := crossSiteRejection(rt.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), muxUpdateTimeout)
	defer cancel()
	rt.u.mu.Lock()
	defer rt.u.mu.Unlock()
	// Never fresh: a page cannot make the server ask the sources more
	// often than the cache allows.
	jsonOK(w, rt.u.check(ctx, false).info)
}
