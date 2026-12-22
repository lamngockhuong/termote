package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"text/tabwriter"
	"time"
)

// termote agents schedule list|propose: the schedules that add jobs to the
// ledger on a cron expression (schedule_store.go). An agent reads them and
// proposes one, here or on a machine (--machine); only the user creates,
// changes or approves one, in the PWA.

const scheduleUsage = `usage: termote agents schedule list [--json]
       termote agents schedule propose [--workspace <id | name>] <json | ->
         json: {"title", "cron", "timezone", "prompt", "run": {"kind", "mode", "branch", "base", "setup"}, "keep"}`

type schedulesListing struct {
	// Machine: the machine listed (--machine); absent for this server.
	Machine   *machineName           `json:"machine,omitempty"`
	Schedules []scheduleView         `json:"schedules"`
	Proposals []scheduleProposalView `json:"proposals"`
	ReadOnly  bool                   `json:"readOnly"`
}

func (c *cli) agentsSchedule(args []string) error {
	if len(args) == 0 {
		return usageError(scheduleUsage)
	}
	switch args[0] {
	case "list", "ls":
		return c.agentsScheduleList(args[1:])
	case "propose":
		return c.agentsSchedulePropose(args[1:])
	}
	return usageError("unknown agents schedule command: %s\n%s", args[0], scheduleUsage)
}

// scheduleCall is agentsCall for the schedules' routes. A machine that
// refuses them all, or does not know them, runs an older Termote.
func (c *cli) scheduleCall(port int, method, path string, body any) (agentsReply, error) {
	r, err := c.agentsCall(port, method, path, body, agentsReadTimeout)
	if err != nil {
		return r, err
	}
	if code := r.failure().Code; c.machine.id != "" &&
		(r.status == http.StatusForbidden && code == errMachineForbidden.code || r.status == http.StatusNotFound && code == "") {
		return r, fmt.Errorf("machine %s runs an older Termote, whose schedules are its own; update it: termote machine update %s",
			plainText(c.machine.label), c.machine.ref)
	}
	if r.status != http.StatusOK {
		return r, agentsRefusal(r)
	}
	return r, nil
}

func (c *cli) agentsScheduleList(args []string) error {
	asJSON := false
	fs := c.newFlagSet("agents schedule list")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError(scheduleUsage)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	var ans schedulesListing
	r, err := c.scheduleCall(port, http.MethodGet, schedulesRoute, nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(r.body, &ans); err != nil {
		return fmt.Errorf("unexpected answer from the server: %v", err)
	}
	// Titles and prompts are written as the server sent them, never with a
	// command they hold reworded for the machine.
	raw := unhinted(c.out)
	if asJSON {
		ans.Machine = nil
		if c.machine.id != "" {
			ans.Machine = &machineName{ID: c.machine.id, Label: c.machine.label}
		}
		out, _ := json.MarshalIndent(ans, "", "  ")
		fmt.Fprintf(raw, "%s\n", out)
		return nil
	}
	if len(ans.Schedules) == 0 {
		fmt.Fprintln(c.out, "No schedules. Propose one with: termote agents schedule propose '<json>' (the user applies it in the PWA)")
	} else {
		tw := tabwriter.NewWriter(raw, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tTITLE\tCRON\tZONE\tREPO\tON\tNEXT\tLAST\tMISSED")
		for _, s := range ans.Schedules {
			on := "no"
			if s.Enabled {
				on = "yes"
			}
			missed := "-"
			if s.Missed != nil {
				missed = fmt.Sprintf("%d (%s)", s.Missed.Count, plainText(s.Missed.Reason))
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", plainText(s.ID), plainText(s.Title), plainText(s.Cron),
				plainText(s.Timezone), plainText(s.RepoLabel), on, scheduleTime(s.Next), scheduleTime(s.LastFire), missed)
		}
		tw.Flush()
	}
	if n := len(ans.Proposals); n > 0 {
		fmt.Fprintf(c.out, "%d proposal(s) wait for the user in the PWA:\n", n)
		for _, p := range ans.Proposals {
			fmt.Fprintf(raw, "  %s  %s\n", plainText(p.ID), plainText(p.Title))
		}
	}
	c.printTriggersOn(port)
	return nil
}

// printTriggersOn says how many pull request triggers are on: they add jobs
// as the schedules do, and the CLI lists them nowhere else.
func (c *cli) printTriggersOn(port int) {
	var ans struct {
		Triggers []struct {
			Enabled bool `json:"enabled"`
		} `json:"triggers"`
	}
	r, err := c.scheduleCall(port, http.MethodGet, prTriggersRoute, nil)
	if err == nil {
		err = json.Unmarshal(r.body, &ans)
	}
	if err != nil {
		fmt.Fprintf(c.errOut, "%s the pull request triggers were not read: %v\n", c.paint(ansiYellow, "[WARN]"), err)
		return
	}
	on := 0
	for _, t := range ans.Triggers {
		if t.Enabled {
			on++
		}
	}
	fmt.Fprintf(c.out, "%d pull request trigger(s) on (see them in the PWA).\n", on)
}

func scheduleTime(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}

func (c *cli) agentsSchedulePropose(args []string) error {
	var workspace string
	fs := c.newFlagSet("agents schedule propose")
	fs.StringVar(&workspace, "workspace", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError(scheduleUsage)
	}
	raw := []byte(pos[0])
	if pos[0] == "-" {
		if raw, err = io.ReadAll(io.LimitReader(c.in, scheduleBody+1)); err != nil {
			return fmt.Errorf("reading the proposal: %v", err)
		}
	}
	if len(raw) > scheduleBody {
		return fmt.Errorf("the proposal is larger than %d KB", scheduleBody>>10)
	}
	var in scheduleInput
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return usageError("the proposal is not a schedule's JSON: %v\n%s", err, scheduleUsage)
	}
	if in.Enabled != nil {
		return usageError("a proposal is never on: the user turns it on in the PWA")
	}
	if workspace == "" {
		workspace = in.Workspace
	}
	if workspace == "" && c.machine.id != "" {
		// This pane and this folder are this server's, never the machine's.
		return usageError("name the machine's workspace: --workspace <id | name> (see: termote agents list)")
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	s, err := c.agentsSnapshot(port)
	if err != nil {
		return err
	}
	// Named: by its id or its name (the only one with it), never the
	// panes outside every workspace; else this pane's, or the folder's.
	var g Group
	if workspace != "" {
		g, err = resolveGroup(s, workspace)
		if err == nil && g.Other {
			err = fmt.Errorf("no workspace %s; see: termote agents list", plainText(workspace))
		}
	} else {
		g, err = c.worktreeSetupGroup(s, "")
	}
	if err != nil {
		return err
	}
	in.Workspace = g.ID
	r, err := c.scheduleCall(port, http.MethodPost, scheduleProposalRoute, in)
	if errors.Is(err, errAgentsMaybeSent) || errors.Is(err, errAgentsAnswerLost) {
		return fmt.Errorf("%w; see whether it is there before proposing it again: termote agents schedule list", err)
	}
	if err != nil {
		return err
	}
	var ans struct {
		ID string `json:"id"`
	}
	json.Unmarshal(r.body, &ans)
	c.infof("Proposed a schedule (id %s) for workspace %s", plainText(ans.ID), plainText(g.Name))
	if c.machine.id != "" {
		fmt.Fprintf(c.out, "Ask the user to open machine %s in Termote and apply it under Plan > Schedules; nothing runs until they do.\n", plainText(c.machine.label))
		return nil
	}
	fmt.Fprintln(c.out, "Ask the user to open Termote and apply it under Plan > Schedules; nothing runs until they do.")
	return nil
}
