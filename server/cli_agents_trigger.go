package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"text/tabwriter"
	"time"
)

// termote agents trigger list|propose: the pull request triggers that add a
// job for each new pull request of the authors they name, asked of one of the
// reviewers they name, if any (pr_trigger.go). An
// agent reads them and proposes one, here or on a machine (--machine); only
// the user creates, changes or approves one, in the PWA.

const triggerUsage = `usage: termote agents trigger list [--json]
       termote agents trigger propose [--workspace <id | name>] <json | ->
         json: {"title", "authors": ["<login>"], "reviewers": ["<login>"], "base", "prompt", "run": {"kind", "mode", "branch", "setup"}, "drafts", "rereview", "quietMinutes", "maxRounds"}`

// agentsProposeTimeout: the server may ask GitHub whether the base exists.
var agentsProposeTimeout = prProposeMost + 15*time.Second

type triggersListing struct {
	// Machine: the machine listed (--machine); absent for this server.
	Machine  *machineName    `json:"machine,omitempty"`
	Triggers []prTriggerView `json:"triggers"`
	// Proposals: nil from a server that sends none (it could not read them,
	// or is older).
	Proposals []prProposalView `json:"proposals"`
	ReadOnly  bool             `json:"readOnly"`
}

func (c *cli) agentsTrigger(args []string) error {
	if len(args) == 0 {
		return usageError(triggerUsage)
	}
	switch args[0] {
	case "list", "ls":
		return c.agentsTriggerList(args[1:])
	case "propose":
		return c.agentsTriggerPropose(args[1:])
	}
	return usageError("unknown agents trigger command: %s\n%s", args[0], triggerUsage)
}

func (c *cli) agentsTriggerList(args []string) error {
	asJSON := false
	fs := c.newFlagSet("agents trigger list")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError(triggerUsage)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	var ans triggersListing
	r, err := c.scheduleCall(port, http.MethodGet, prTriggersRoute, nil, agentsReadTimeout)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(r.body, &ans); err != nil {
		return fmt.Errorf("unexpected answer from the server: %v", err)
	}
	// Written as the server sent them, as schedule list does.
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
	if len(ans.Triggers) == 0 {
		fmt.Fprintln(c.out, "No pull request triggers. Propose one with: termote agents trigger propose '<json>' (the user saves it in the PWA)")
	} else {
		tw := tabwriter.NewWriter(raw, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tTITLE\tREPO\tBASE\tAUTHORS\tREVIEWERS\tON\tLAST READ\tERROR")
		for _, t := range ans.Triggers {
			on, failed := "no", "-"
			if t.Enabled {
				on = "yes"
			}
			if t.Error != "" {
				failed = t.Error
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", plainText(t.ID), plainText(t.Title), plainText(t.RepoLabel), plainText(t.Base),
				plainText(accountLogins(t.Authors)), plainText(cmp.Or(accountLogins(t.Reviewers), "-")), on, scheduleTime(t.LastPoll), plainText(failed))
		}
		tw.Flush()
	}
	if ans.Proposals == nil {
		fmt.Fprintf(c.errOut, "%s the proposed triggers were not read\n", c.paint(ansiYellow, "[WARN]"))
	}
	if n := len(ans.Proposals); n > 0 {
		fmt.Fprintf(c.out, "%d proposal(s) wait for the user in the PWA:\n", n)
		for _, p := range ans.Proposals {
			fmt.Fprintf(raw, "  %s  %s\n", plainText(p.ID), plainText(p.Title))
		}
	}
	return nil
}

func accountLogins(list []prAuthor) string {
	logins := make([]string, len(list))
	for i, a := range list {
		logins[i] = a.Login
	}
	return strings.Join(logins, ",")
}

// proposeTrigger sends in to the server, one with reviewers to the path only
// a server that knows them has: an older one refuses it rather than keep the
// proposal without them.
func (c *cli) proposeTrigger(port int, path string, in any) (agentsReply, error) {
	if path == prProposalsRoute {
		return c.scheduleCall(port, http.MethodPost, path, in, agentsProposeTimeout)
	}
	r, err := c.agentsCall(port, http.MethodPost, path, in, agentsProposeTimeout)
	switch {
	case err != nil:
		return r, err
	case r.status != http.StatusMethodNotAllowed && (r.status != http.StatusNotFound || r.failure().Code != ""):
		return r, c.scheduleRefusal(r)
	case c.machine.id != "":
		return r, fmt.Errorf("machine %s runs an older Termote, which does not know a trigger's reviewers, so nothing was proposed; update it: termote machine update %s",
			plainText(c.machine.label), c.machine.ref)
	}
	return r, errors.New("the running server is older and does not know a trigger's reviewers, so nothing was proposed; restart it: termote restart")
}

func (c *cli) agentsTriggerPropose(args []string) error {
	var workspace string
	fs := c.newFlagSet("agents trigger propose")
	fs.StringVar(&workspace, "workspace", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError(triggerUsage)
	}
	var in struct {
		prTriggerInput
		Pane string `json:"pane,omitempty"`
	}
	if err := c.readProposal(pos[0], "a trigger's", triggerUsage, &in.prTriggerInput); err != nil {
		return err
	}
	if in.Enabled != nil {
		return usageError("a proposal is never on: the user turns it on by saving it in the PWA")
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	g, s, err := c.proposalGroup(port, workspace, in.Workspace)
	if err != nil {
		return err
	}
	in.Workspace, in.Pane = g.ID, c.selfPaneID(s)
	path := prProposalsRoute
	if len(in.Reviewers) > 0 {
		path = prProposalsAskedRoute
	}
	r, err := c.proposeTrigger(port, path, in)
	if errors.Is(err, errAgentsMaybeSent) || errors.Is(err, errAgentsAnswerLost) {
		return fmt.Errorf("%w; see whether it is there before proposing it again: termote agents trigger list", err)
	}
	if err != nil {
		return err
	}
	var ans struct {
		ID string `json:"id"`
	}
	json.Unmarshal(r.body, &ans)
	c.infof("Proposed a pull request trigger (id %s) for workspace %s", plainText(ans.ID), plainText(g.Name))
	where := "open Termote"
	if c.machine.id != "" {
		where = "open machine " + plainText(c.machine.label) + " in Termote"
	}
	fmt.Fprintf(c.out, "Ask the user to %s and save it under Plan > Pull request triggers; nothing runs until they do.\n", where)
	return nil
}
