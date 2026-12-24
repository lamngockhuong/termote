package main

import (
	"bytes"
	"cmp"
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

// scheduleCall is agentsCall for the routes of the schedules and the pull
// request triggers. A machine that refuses them all, or does not know them,
// runs an older Termote.
func (c *cli) scheduleCall(port int, method, path string, body any, timeout time.Duration) (agentsReply, error) {
	r, err := c.agentsCall(port, method, path, body, timeout)
	if err != nil {
		return r, err
	}
	return r, c.scheduleRefusal(r)
}

// scheduleRefusal is nil when r is an answer, else why the server refused.
func (c *cli) scheduleRefusal(r agentsReply) error {
	if code := r.failure().Code; c.machine.id != "" &&
		(r.status == http.StatusForbidden && code == errMachineForbidden.code || r.status == http.StatusNotFound && code == "") {
		return fmt.Errorf("machine %s runs an older Termote, which takes this only from its own pages; update it: termote machine update %s",
			plainText(c.machine.label), c.machine.ref)
	}
	if r.status != http.StatusOK {
		return agentsRefusal(r)
	}
	return nil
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
	r, err := c.scheduleCall(port, http.MethodGet, schedulesRoute, nil, agentsReadTimeout)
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

// printTriggersOn says how many pull request triggers are on, and how many
// wait for the user: they add jobs as the schedules do.
func (c *cli) printTriggersOn(port int) {
	var ans struct {
		Triggers []struct {
			Enabled bool `json:"enabled"`
		} `json:"triggers"`
		// nil: an older Termote, or they could not be read
		Proposals []struct{} `json:"proposals"`
	}
	r, err := c.scheduleCall(port, http.MethodGet, prTriggersRoute, nil, agentsReadTimeout)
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
	proposed := ""
	if ans.Proposals != nil {
		proposed = fmt.Sprintf(", %d proposed", len(ans.Proposals))
	}
	fmt.Fprintf(c.out, "%d pull request trigger(s) on%s; see them: termote agents trigger list\n", on, proposed)
}

func scheduleTime(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}

// readProposal reads a proposal's JSON (stdin for "-") into in, a schedule's
// or a trigger's (whose), refusing a field it does not have.
func (c *cli) readProposal(arg, whose, usage string, in any) error {
	raw := []byte(arg)
	if arg == "-" {
		var err error
		if raw, err = io.ReadAll(io.LimitReader(c.in, scheduleBody+1)); err != nil {
			return fmt.Errorf("reading the proposal: %v", err)
		}
	}
	if len(raw) > scheduleBody {
		return fmt.Errorf("the proposal is larger than %d KB", scheduleBody>>10)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(in); err != nil {
		return usageError("the proposal is not %s JSON: %v\n%s", whose, err, usage)
	}
	if _, err := dec.Token(); err != io.EOF {
		return usageError("the proposal is one JSON object, with nothing after it\n%s", usage)
	}
	return nil
}

// proposalGroup is the workspace a proposal is for, with the snapshot it was
// found in: the one named (flag, else the JSON's own) by its id or its name
// (the only one with it), never the panes outside every workspace; else this
// pane's, or the folder's, never on a machine, whose panes these are not.
func (c *cli) proposalGroup(port int, flag, own string) (Group, Snapshot, error) {
	workspace := cmp.Or(flag, own)
	if workspace == "" && c.machine.id != "" {
		return Group{}, Snapshot{}, usageError("name the machine's workspace: --workspace <id | name> (see: termote agents list)")
	}
	s, err := c.agentsSnapshot(port)
	if err != nil {
		return Group{}, s, err
	}
	if workspace == "" {
		g, err := c.worktreeSetupGroup(s, "")
		return g, s, err
	}
	g, err := resolveGroup(s, workspace)
	if err == nil && g.Other {
		err = fmt.Errorf("no workspace %s; see: termote agents list", plainText(workspace))
	}
	return g, s, err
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
	var in scheduleInput
	if err := c.readProposal(pos[0], "a schedule's", scheduleUsage, &in); err != nil {
		return err
	}
	if in.Enabled != nil {
		return usageError("a proposal is never on: the user turns it on in the PWA")
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	g, _, err := c.proposalGroup(port, workspace, in.Workspace)
	if err != nil {
		return err
	}
	in.Workspace = g.ID
	r, err := c.scheduleCall(port, http.MethodPost, scheduleProposalRoute, in, agentsReadTimeout)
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
