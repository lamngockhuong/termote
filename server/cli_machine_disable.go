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
	list, err := storedMachines(c.machinesFile())
	if err != nil {
		return err
	}
	i := findMachine(list, pos[0])
	if i < 0 {
		return fmt.Errorf("no machine %q (list them: termote machine list)", pos[0])
	}
	if list[i].Disabled == disabled {
		c.infof("%s is already %s", list[i].Label, state)
		return nil
	}
	list[i].Disabled = disabled
	if err := saveMachines(c.machinesFile(), list); err != nil {
		return err
	}
	c.reloadMachines()
	if disabled {
		c.infof("Disabled %s: this Termote no longer connects to it (connect again: termote machine enable %s). Its agents and Automation go on there", list[i].Label, list[i].ID)
	} else {
		c.infof("Enabled %s: this Termote connects to it again", list[i].Label)
	}
	return nil
}
