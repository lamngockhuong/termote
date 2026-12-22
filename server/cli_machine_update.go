package main

import (
	"cmp"
	"errors"
	"fmt"
)

// machineUpdate updates Termote on an added machine over the user's own ssh
// (Termote's key runs only the bridge there): the machine's own
// `termote update`, to the latest release or --version, after a yes. Its
// output goes to the terminal; then the machine is asked where it lives
// again and checked as the service reaches it.
func (c *cli) machineUpdate(args []string) error {
	var version string
	var yes bool
	fs := c.newFlagSet("machine update")
	fs.StringVar(&version, "version", "", "")
	fs.BoolVar(&yes, "yes", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError("usage: termote machine update <id|label> [--version <X.Y.Z>] [--yes]")
	}
	if version != "" && !versionRe.MatchString(version) {
		return usageError("invalid --version %q: expected X.Y.Z", version)
	}
	list, err := loadMachines(c.machinesFile())
	if err != nil {
		return err
	}
	i := findMachine(list, pos[0])
	if i < 0 {
		return fmt.Errorf("no machine %q (list them: termote machine list)", pos[0])
	}
	m := list[i]
	if m.RemoteOS == "windows" {
		return fmt.Errorf("%s is a Windows machine: update it there (termote update) or from the PWA (Settings > About, with %s open)", m.Label, m.Label)
	}
	if !yes && !c.interactive {
		return usageError("updating %s restarts its server: run it in a terminal, or add --yes", m.Label)
	}
	if _, err := c.run.LookPath("ssh"); err != nil {
		return errors.New("ssh was not found: install the OpenSSH client")
	}

	paths := c.machineSSHPaths()
	c.stepf("ssh", "Connecting to %s to find Termote there", m.Label)
	w, err := c.whereamiOn(m.Alias, m, paths, machineAddOpts{})
	switch {
	case errors.Is(err, errTermoteNotFound):
		return fmt.Errorf("%s: %w", m.Label, err)
	case errors.Is(err, errTermoteTooOld):
		// Too old for whereami, yet its update still runs: its exe= line
		// passed validRemotePath.
		if w.Exe == "" {
			return fmt.Errorf("%s: %w", m.Label, err)
		}
	case err != nil:
		return err
	}
	if w.NoUpdate {
		return fmt.Errorf("termote update refuses the Termote on %s (a Homebrew install or a checkout): "+
			"update it there (Homebrew: brew upgrade termote && termote restart; a checkout: pull and build it again)", m.Label)
	}
	now := w.Version
	if now == "" {
		now = "an older version"
	}
	target := "the latest release"
	if version != "" {
		target = version
	}
	if !yes && !c.confirm(fmt.Sprintf("Update Termote on %s (now %s) to %s? Its server restarts.", m.Label, now, target)) {
		return errors.New("not updated")
	}

	argv := []string{"update"}
	if version != "" {
		argv = append(argv, "--version", version)
	}
	c.stepf("ssh", "Updating Termote on %s to %s", m.Label, target)
	if _, err := c.interact("", sshUserArgv(paths.KnownHosts, m, remoteExeScript(w.Exe, argv...))); err != nil {
		return fmt.Errorf("updating Termote on %s failed: %v (its own update puts the previous version back)", m.Label, err)
	}

	// The update ran: a failed read after it is a warning, never its failure.
	after, err := c.whereamiOn(m.Alias, m, paths, machineAddOpts{})
	switch {
	case err != nil:
		c.warnf("%s was updated, but its version could not be read: %v", m.Label, err)
	case after.Version == w.Version && after.Version != "":
		c.infof("%s: already on %s", m.Label, after.Version)
	default:
		c.infof("%s: %s -> %s", m.Label, now, cmp.Or(after.Version, "an unknown version"))
	}
	if mine := c.pinVersion(); mine != "" && versionRe.MatchString(after.Version) && compareVersions(after.Version, mine) > 0 {
		c.warnf("%s is now newer than this Termote (%s): update this one too (termote update)", m.Label, mine)
	}

	err = c.checkMachine(m)
	switch {
	case after.APIVersion != 0 && after.APIVersion != apiVersion:
		c.warnf("Termote on %s speaks API %d, this one %d: update this Termote too (termote update), or the PWA cannot reach it", m.Label, after.APIVersion, apiVersion)
	case err != nil:
		c.warnf("%s: %s", m.Label, machineCheckHint(err))
	default:
		c.infof("%s answers", m.Label)
	}
	c.reloadMachines()
	return nil
}
