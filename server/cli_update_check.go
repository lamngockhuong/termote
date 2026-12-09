package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// updateLockName is the lock `termote update` holds from its first check
// to its last restart, so a second update (another terminal, the desktop
// app) refuses instead of switching current under the first one's rollback.
const updateLockName = "update.lock"

// The command that updates each install kind that updates itself; the
// desktop app accepts exactly these lines (desktop/internal/core/release.go).
const (
	updateCommandRelease  = "termote update"
	updateCommandHomebrew = "brew upgrade termote && termote restart"
)

// updateCheck is what `termote update --check --json` prints: the version
// this install runs, the newest release update would take without a pin,
// how the install updates, and why latest cannot be used when it cannot.
type updateCheck struct {
	Current         string `json:"current"`
	Latest          string `json:"latest,omitempty"`
	Install         string `json:"install"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Command         string `json:"command,omitempty"`
	// Reason: rate_limited, unreachable, no_release (no latest), or
	// older_than_current, unsigned (a latest update refuses without a pin),
	// or service_elsewhere (the service runs another binary, so update
	// refuses; Command is then empty, whatever latest is).
	Reason string `json:"reason,omitempty"`
}

// foreignServiceExe is the binary the registered service runs when it is
// not this install's current one (a checkout's dev shim registered it):
// update would switch versions the service never runs, so it refuses.
func (c *cli) foreignServiceExe() (string, bool) {
	if sup, ok := c.installedSupervisor().(exeRegistrar); ok {
		if exe, ok := sup.RegisteredExe(); ok && !sameFile(exe, c.currentExe()) {
			return exe, true
		}
	}
	return "", false
}

// unpinnedRefusal is why an update without --version refuses to go from
// current to latest ("" when it may), with the message it says.
// Whoever can publish a release picks the unpinned target: never let it lead
// a signed install back to a release with no signature to check, nor back to
// an older release (whoever can mark the newer ones as pre-releases or
// drafts would pick one with a fixed flaw). A pre-release install still goes
// back to the newest stable, as the docs tell its user to (a pre-release
// sorts above the release before it).
func unpinnedRefusal(current, latest string) (string, error) {
	if releaseSigned(current) && !releaseSigned(latest) {
		return "unsigned", fmt.Errorf("the newest release on GitHub, v%s, predates signed releases and this install is on v%s; refusing to go back without a pin. If you mean it: termote update --version %s", latest, current, latest)
	}
	if compareVersions(latest, current) < 0 && !strings.Contains(current, "-") {
		return "older_than_current", fmt.Errorf("the newest release on GitHub, v%s, is older than this install's v%s; refusing to go back without a pin. If you mean it: termote update --version %s", latest, current, latest)
	}
	return "", nil
}

// runningVersion is the version this install runs: current's for an
// installer layout, else this binary's.
func (c *cli) runningVersion() string {
	if c.isInstalledRelease() {
		if v := c.currentVersion(); v != "" {
			return v
		}
	}
	return c.version
}

// updateCommand is the line that updates an install of kind; "" for one
// that does not update itself (a checkout, a container, a copied binary).
func updateCommand(kind string) string {
	switch kind {
	case "release":
		return updateCommandRelease
	case "homebrew":
		return updateCommandHomebrew
	}
	return ""
}

// checkUpdate answers `update --check`: it reads the releases list and
// changes nothing.
func (c *cli) checkUpdate() updateCheck {
	kind := c.installKind()
	ans := updateCheck{Current: c.runningVersion(), Install: kind, Command: updateCommand(kind)}
	// The desktop app runs this install's CLI for the server it reaches,
	// which may be another one: no command tells it this install does not
	// update that server.
	elsewhere := false
	if kind == "release" {
		if _, elsewhere = c.foreignServiceExe(); elsewhere {
			ans.Command = ""
		}
	}
	latest, err := c.latestRelease()
	if err != nil {
		ans.Reason = "unreachable"
		var le *releaseListError
		if errors.As(err, &le) {
			ans.Reason = le.reason
		}
		return ans
	}
	ans.Latest = latest
	if !versionRe.MatchString(ans.Current) {
		// A build without a release version (a checkout's dev build) has
		// nothing to compare.
		return ans
	}
	if elsewhere {
		ans.Reason = "service_elsewhere"
	} else {
		ans.Reason, _ = unpinnedRefusal(ans.Current, latest)
	}
	ans.UpdateAvailable = ans.Reason == "" && latest != ans.Current
	return ans
}

// printUpdateCheck prints ans as one JSON object, or one line for a person.
func (c *cli) printUpdateCheck(ans updateCheck, asJSON bool) {
	if asJSON {
		b, _ := json.Marshal(ans) // strings and a bool: it cannot fail
		fmt.Fprintf(c.out, "%s\n", b)
		return
	}
	switch {
	case ans.Reason == "service_elsewhere":
		fmt.Fprintf(c.out, "The service runs another Termote than this install (v%s), so termote update does not update it; the newest release is v%s.\n", ans.Current, ans.Latest)
	case ans.Latest == "":
		fmt.Fprintf(c.out, "Could not check for updates (%s); this install runs v%s.\n", strings.ReplaceAll(ans.Reason, "_", " "), ans.Current)
	case ans.UpdateAvailable && ans.Command != "":
		fmt.Fprintf(c.out, "v%s is available (this install runs v%s); update with: %s\n", ans.Latest, ans.Current, ans.Command)
	case ans.UpdateAvailable:
		fmt.Fprintf(c.out, "v%s is available (this install runs v%s); this %s install does not update itself.\n", ans.Latest, ans.Current, ans.Install)
	case ans.Reason != "":
		fmt.Fprintf(c.out, "The newest release, v%s, is not one update takes without a pin (%s); this install runs v%s.\n", ans.Latest, strings.ReplaceAll(ans.Reason, "_", " "), ans.Current)
	default:
		fmt.Fprintf(c.out, "This install runs v%s, the newest release is v%s.\n", ans.Current, ans.Latest)
	}
}

// errUpdateRunning is the refusal of a start, stop or restart while an
// update holds its lock.
var errUpdateRunning = errors.New("an update is running; wait for it to finish, then try again")

// holdLifecycleLock takes the update lock for start, stop and restart: none
// runs while `termote update` switches versions and restarts the service
// (the desktop app or another terminal), and an update started meanwhile
// refuses. Without an install root no update can run, so nothing is made
// and nothing is taken (a checkout, Homebrew). The lock goes with the
// process.
func (c *cli) holdLifecycleLock() (func(), error) {
	if st, err := os.Stat(c.dataDir()); err != nil || !st.IsDir() {
		return func() {}, nil
	}
	unlock, err := lockStateFile(filepath.Join(c.dataDir(), updateLockName), 0)
	if errors.Is(err, errStateLockTimeout) {
		return nil, errUpdateRunning
	}
	if err != nil {
		return nil, fmt.Errorf("cannot take the update lock: %w", err)
	}
	return unlock, nil
}

// lockUpdate takes the update lock in the install root, or refuses while
// another update holds it. The lock goes with the process.
func (c *cli) lockUpdate() (func(), error) {
	if err := ensureDir(c.dataDir()); err != nil {
		return nil, err
	}
	unlock, err := lockStateFile(filepath.Join(c.dataDir(), updateLockName), 0)
	if errors.Is(err, errStateLockTimeout) {
		return nil, errors.New("an update is already running; wait for it to finish")
	}
	if err != nil {
		return nil, fmt.Errorf("cannot take the update lock: %w", err)
	}
	return unlock, nil
}
