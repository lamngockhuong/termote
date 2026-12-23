package main

import "fmt"

// machineSetDisabled is machine disable and machine enable: a disabled
// machine stays in the list with its key and host key, but this Termote
// opens no connection to it and polls nothing there until it is enabled.
func (c *cli) machineSetDisabled(args []string, disabled bool) error {
	cmd, state := "enable", "enabled"
	if disabled {
		cmd, state = "disable", "disabled"
	}
	pos, err := parseArgs(c.newFlagSet("machine "+cmd), args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError("usage: termote machine %s <id|label>", cmd)
	}
	var m machineRecord
	if err := changeMachines(c.machinesFile(), func(list []machineRecord) ([]machineRecord, error) {
		i := findMachine(list, pos[0])
		// An id names that machine only, never another one's label: the
		// desktop app sends the id of a row that may be gone.
		if i < 0 || machineIDRe.MatchString(pos[0]) && list[i].ID != pos[0] {
			return nil, fmt.Errorf("no machine %q (list them: termote machine list)", pos[0])
		}
		list[i].Disabled = disabled
		m = list[i]
		return list, nil
	}); err != nil {
		return err
	}
	// Told even when the machine already was so: a repeated command mends a
	// server that missed the first one.
	told, err := c.reloadMachines()
	switch {
	case err != nil:
		return fmt.Errorf("%s is saved as %s, but %w: run this again, or termote restart", m.Label, state, err)
	case !told:
		c.infof("%s is %s; no running Termote was reached, so it applies when Termote starts", m.Label, state)
	case disabled:
		c.infof("Disabled %s: this Termote no longer connects to it (connect again: termote machine enable %s). Its agents and Automation go on there", m.Label, m.ID)
	default:
		c.infof("Enabled %s: this Termote connects to it again", m.Label)
	}
	return nil
}
