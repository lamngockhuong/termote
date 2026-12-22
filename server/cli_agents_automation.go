package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// termote agents automation off: stops this machine from starting jobs on
// its own, without a browser (a machine run with --web=false has none of its
// own). It only turns Automation off: turning it on, and its thresholds, are
// the user's, in the PWA.

const automationUsage = `usage: termote agents automation off`

func (c *cli) agentsAutomation(args []string) error {
	if len(args) != 1 || args[0] != "off" {
		return usageError("%s", automationUsage)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	r, err := c.agentsCall(port, http.MethodPost, dispatchOffRoute, map[string]any{}, agentsReadTimeout)
	if err != nil {
		return err
	}
	if r.status != http.StatusOK {
		return agentsRefusal(r)
	}
	var ans struct {
		Changed bool `json:"changed"`
	}
	if err := json.Unmarshal(r.body, &ans); err != nil {
		return fmt.Errorf("unexpected answer from the server: %v", err)
	}
	if !ans.Changed {
		c.infof("Automation was off already: Termote takes no job to start on its own. A start already under way goes on.")
		return nil
	}
	c.infof("Automation is off: Termote takes no more jobs to start on its own. A start already under way and agents already running go on, and schedules and pull request triggers may still add jobs, which wait. Turn it on again in the PWA: Settings > Automation.")
	return nil
}
