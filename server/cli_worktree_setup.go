package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// termote worktree-setup show|propose: read a repository's worktree setup,
// or propose one the user applies in the PWA. Nothing here changes a setup
// or runs one. The repository is a workspace's, found here on the CLI
// (--workspace, this pane, or the folder this command runs in compared
// with the folders the server reports): no path is ever sent.

const worktreeSetupUsage = `usage: termote worktree-setup show [--workspace <id>] [--json]
       termote worktree-setup propose [--workspace <id>] <json | ->`

// Waiting for a new worktree's setup in agents start --worktree: polled
// every agentsSetupPoll at first, backing off to agentsSetupPollMost, with
// a line every agentsSetupProgress.
var (
	agentsSetupPoll     = time.Second
	agentsSetupPollMost = 5 * time.Second
	agentsSetupProgress = 30 * time.Second
	agentsSetupGrace    = 30 * time.Second
)

func (c *cli) cmdWorktreeSetup(args []string) error {
	if len(args) == 0 {
		return usageError(worktreeSetupUsage)
	}
	switch args[0] {
	case "show":
		return c.worktreeSetupShow(args[1:])
	case "propose":
		return c.worktreeSetupPropose(args[1:])
	}
	return usageError("unknown worktree-setup command: %s\n%s", args[0], worktreeSetupUsage)
}

// worktreeSetupGroup finds the workspace a command names: --workspace,
// else the one of this pane, else the one whose first pane's folder is the
// folder this runs in, or its nearest parent. The comparison is the CLI's
// alone, on folders the server reported; the folder is never sent.
func (c *cli) worktreeSetupGroup(s Snapshot, flagID string) (Group, error) {
	if flagID != "" {
		if i := groupIndex(s.Groups, flagID); i >= 0 {
			return s.Groups[i], nil
		}
		return Group{}, fmt.Errorf("no workspace %s; see: termote agents list", plainText(flagID))
	}
	if id := c.selfPaneID(s); id != "" {
		for _, p := range snapshotPanes(s) {
			if p.pane.ID == id {
				return p.group, nil
			}
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return Group{}, errors.New("cannot tell which workspace this runs in: name it with --workspace <id>")
	}
	var best []snapPane
	bestLen := -1
	seen := map[string]bool{}
	for _, p := range snapshotPanes(s) {
		if seen[p.group.ID] {
			continue
		}
		seen[p.group.ID] = true // the first pane only
		dir := p.cwd()
		if dir == "" || !(sameDirPath(dir, wd) || underDir(dir, wd)) {
			continue
		}
		switch n := len(dir); {
		case n > bestLen:
			best, bestLen = []snapPane{p}, n
		case n == bestLen:
			best = append(best, p)
		}
	}
	if len(best) == 0 {
		return Group{}, errors.New("no workspace shows this folder: run this in a workspace's folder, or name it with --workspace <id>")
	}
	for _, p := range best[1:] {
		if !sameDirPath(p.cwd(), best[0].cwd()) {
			ids := make([]string, 0, len(best))
			for _, b := range best {
				ids = append(ids, plainText(b.group.ID))
			}
			return Group{}, fmt.Errorf("more than one workspace shows this folder (%s): name one with --workspace <id>", strings.Join(ids, ", "))
		}
	}
	return best[0].group, nil
}

// worktreeSetupAnswer is the server's answer to GET /api/mux/worktree-setup.
type worktreeSetupAnswer struct {
	RepoName    string             `json:"repoName"`
	Entry       *worktreeSetupView `json:"entry"`
	ReadOnly    bool               `json:"readOnly"`
	ServerPath  string             `json:"serverPath"`
	HerdrPlugin *herdrPluginState  `json:"herdrPlugin"`
}

// worktreeSetupTarget is the port and workspace a worktree-setup command
// works on.
func (c *cli) worktreeSetupTarget(flagID string) (int, Group, error) {
	port, err := c.agentsPort()
	if err != nil {
		return 0, Group{}, err
	}
	s, err := c.agentsSnapshot(port)
	if err != nil {
		return 0, Group{}, err
	}
	if !s.Caps.WorktreeSetup {
		return 0, Group{}, fmt.Errorf("the %s backend of this server keeps no worktree setup (or the server is older than this command: termote update)", plainText(s.Backend))
	}
	g, err := c.worktreeSetupGroup(s, flagID)
	return port, g, err
}

func (c *cli) worktreeSetupShow(args []string) error {
	var workspace string
	var asJSON bool
	fs := c.newFlagSet("worktree-setup show")
	fs.StringVar(&workspace, "workspace", "", "")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError(worktreeSetupUsage)
	}
	port, g, err := c.worktreeSetupTarget(workspace)
	if err != nil {
		return err
	}
	var ans worktreeSetupAnswer
	if err := c.agentsGet(port, "/api/mux/worktree-setup?groupId="+url.QueryEscape(g.ID), &ans); err != nil {
		return err
	}
	if asJSON {
		out, _ := json.MarshalIndent(map[string]any{"repoName": ans.RepoName, "entry": ans.Entry, "readOnly": ans.ReadOnly,
			"serverPath": ans.ServerPath, "herdrPlugin": ans.HerdrPlugin}, "", "  ")
		fmt.Fprintf(c.out, "%s\n", out)
		return nil
	}
	c.printWorktreeSetup(ans)
	return nil
}

func (c *cli) printWorktreeSetup(ans worktreeSetupAnswer) {
	fmt.Fprintf(c.out, "Worktree setup of %s\n", plainText(ans.RepoName))
	if ans.Entry == nil {
		fmt.Fprintln(c.out, "None. Propose one with: termote worktree-setup propose '<json>' (the user applies it in the PWA)")
	} else {
		e := ans.Entry
		list := func(title string, items []string, numbered bool) {
			if len(items) == 0 {
				fmt.Fprintf(c.out, "%s: none\n", title)
				return
			}
			fmt.Fprintf(c.out, "%s:\n", title)
			for i, it := range items {
				if numbered {
					fmt.Fprintf(c.out, "  %d. %s\n", i+1, plainText(it))
				} else {
					fmt.Fprintf(c.out, "  %s\n", plainText(it))
				}
			}
		}
		list("Copy", e.Copy, false)
		list("Symlink", e.Symlink, false)
		list("Setup commands", e.Setup, true)
		list("Teardown commands", e.Teardown, true)
		list("Check commands", e.Check, true)
		fmt.Fprintf(c.out, "Timeouts: setup %d min, teardown %d min", e.SetupTimeout, e.TeardownTimeout)
		if e.CheckTimeout > 0 {
			fmt.Fprintf(c.out, ", check %d min", e.CheckTimeout)
		}
		fmt.Fprintln(c.out)
		if t, err := time.Parse(time.RFC3339Nano, e.Updated); err == nil {
			fmt.Fprintf(c.out, "Updated: %s\n", t.Local().Format("2006-01-02 15:04"))
		}
	}
	if ans.ReadOnly {
		fmt.Fprintln(c.out, "Saved by a newer Termote: read only here")
	}
	fmt.Fprintf(c.out, "Commands run with the server's PATH: %s\n", plainText(ans.ServerPath))
	if p := ans.HerdrPlugin; p != nil && p.Enabled {
		fmt.Fprintf(c.out, "Note: the Herdr plugin %s is on; it sets up every new worktree too\n", herdrSetupPluginID)
		if p.RepoConfig {
			fmt.Fprintf(c.out, "Note: this repository has %s, so setup commands may run twice\n", herdrRepoSetupFile)
		}
	}
}

// parseWorktreeSetupJSON reads a proposed setup, refusing a field it does
// not know (a typo would drop a part of the setup unseen). A proposal that
// names no check stays without one (nil), so the server keeps the
// repository's.
func parseWorktreeSetupJSON(raw []byte) (worktreeSetupConfig, error) {
	var cfg worktreeSetupConfig
	if len(raw) > worktreeSetupBody {
		return cfg, fmt.Errorf("the proposal is larger than %d KiB", worktreeSetupBody>>10)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("the proposal is not a worktree setup (JSON with copy, symlink, setup, teardown, check, setupTimeout, teardownTimeout, checkTimeout): %v", err)
	}
	if dec.More() {
		return cfg, errors.New("the proposal holds more than one JSON value")
	}
	n := cfg.normalized()
	if cfg.Check == nil {
		n.Check = nil
	}
	return n, nil
}

func (c *cli) printSetupProblems(problems []setupProblem) {
	for _, p := range problems {
		if p.Index < 0 {
			c.errorf("%s: %s", plainText(p.Field), plainText(p.Reason))
		} else {
			c.errorf("%s[%d]: %s", plainText(p.Field), p.Index, plainText(p.Reason))
		}
	}
}

func (c *cli) worktreeSetupPropose(args []string) error {
	var workspace string
	fs := c.newFlagSet("worktree-setup propose")
	fs.StringVar(&workspace, "workspace", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError(worktreeSetupUsage)
	}
	raw := []byte(pos[0])
	if pos[0] == "-" {
		if raw, err = io.ReadAll(io.LimitReader(c.in, worktreeSetupBody+1)); err != nil {
			return fmt.Errorf("reading the proposal: %v", err)
		}
	}
	cfg, err := parseWorktreeSetupJSON(raw)
	if err != nil {
		return err
	}
	if problems := validateWorktreeSetup(cfg); len(problems) > 0 {
		c.printSetupProblems(problems)
		return &exitError{code: 1}
	}
	port, g, err := c.worktreeSetupTarget(workspace)
	if err != nil {
		return err
	}
	r, err := c.agentsCall(port, http.MethodPost, worktreeSetupProposalRoute, map[string]any{"groupId": g.ID, "entry": cfg}, agentsReadTimeout)
	if err != nil {
		return err
	}
	var ans struct {
		ID        string         `json:"id"`
		RepoName  string         `json:"repoName"`
		ExpiresAt string         `json:"expiresAt"`
		Code      string         `json:"code"`
		Problems  []setupProblem `json:"problems"`
	}
	json.Unmarshal(r.body, &ans)
	switch {
	case r.status == http.StatusOK && ans.ID != "":
	case ans.Code == "invalid_worktree_setup" && len(ans.Problems) > 0:
		c.printSetupProblems(ans.Problems)
		return &exitError{code: 1}
	case ans.Code == "cli_only":
		return errors.New("the server takes a proposal only from the Termote CLI over its local socket")
	default:
		return agentsRefusal(r)
	}
	expires := ans.ExpiresAt
	if t, err := time.Parse(time.RFC3339, ans.ExpiresAt); err == nil {
		expires = t.Local().Format("15:04")
	}
	c.infof("Proposed a worktree setup for %s (id %s), waiting until %s; it replaces any earlier proposal", plainText(ans.RepoName), plainText(ans.ID), expires)
	fmt.Fprintln(c.out, "Ask the user to open Termote and apply it under Worktrees > Setup.")
	return nil
}

// createdSetup is a setup run as the create (or the worktree list) names
// it.
type createdSetup struct {
	RunID       string `json:"runId"`
	State       string `json:"state"`
	HasCommands bool   `json:"hasCommands"`
	Warnings    int    `json:"warnings"`
	TimeoutSec  int    `json:"timeoutSec"`
}

// worktreeSetupHasCommands reports whether the workspace's repository has
// setup commands (the dependencies hint is left out then); false when that
// cannot be read.
func (c *cli) worktreeSetupHasCommands(port int, groupID string) bool {
	var ans worktreeSetupAnswer
	if err := c.agentsGet(port, "/api/mux/worktree-setup?groupId="+url.QueryEscape(groupID), &ans); err != nil {
		return false
	}
	return ans.Entry != nil && len(ans.Entry.Setup) > 0
}

// waitWorktreeSetup waits for run to end, at most its timeout and a grace,
// printing where it stands; the agent starts after it whatever the run's
// end. Its output is never printed: the PWA shows the log.
func (c *cli) waitWorktreeSetup(port int, run createdSetup) {
	most := time.Duration(run.TimeoutSec) * time.Second
	if most <= 0 {
		most = maxSetupTimeout * time.Minute
	}
	start := time.Now()
	until := start.Add(most + agentsSetupGrace)
	c.infof("Running the worktree setup (run %s); the agent starts once it ends", plainText(run.RunID))
	pause, lastLine := agentsSetupPoll, start
	var meta setupRunMeta
	for {
		err := c.agentsGet(port, "/api/mux/worktree-setup/runs/"+url.PathEscape(run.RunID), &meta)
		if err == nil && meta.State != setupRunning {
			break
		}
		if time.Now().After(until) {
			fmt.Fprintf(c.errOut, "%s the worktree setup did not end in time; the agent starts anyway (log: Termote PWA > Worktrees, run %s)\n",
				c.paint(ansiYellow, "[WARN]"), plainText(run.RunID))
			return
		}
		if time.Since(lastLine) >= agentsSetupProgress {
			lastLine = time.Now()
			fmt.Fprintf(c.errOut, "still running the worktree setup (%s)\n", time.Since(start).Round(time.Second))
		}
		time.Sleep(pause)
		pause = min(2*pause, agentsSetupPollMost)
	}
	warn := ""
	if meta.Warnings > 0 {
		warn = fmt.Sprintf(", %s refused", plural(meta.Warnings, "copied or linked item"))
	}
	switch meta.State {
	case setupOK:
		c.infof("Worktree setup done (run %s%s)", plainText(run.RunID), warn)
		if warn != "" {
			c.infof("See its log: Termote PWA > Worktrees, run %s", plainText(run.RunID))
		}
	default:
		state := plainText(meta.State)
		if meta.State == setupFailed {
			state = fmt.Sprintf("failed (exit %d)", meta.Exit)
		}
		fmt.Fprintf(c.errOut, "%s the worktree setup %s%s; the agent starts anyway (log: Termote PWA > Worktrees, run %s)\n",
			c.paint(ansiYellow, "[WARN]"), state, warn, plainText(run.RunID))
	}
}

// teardownWait is how much longer a finish of job j may take for its
// repository's teardown (its timeout, and the time to stop a setup and end
// the commands); 0 without one, or when it cannot be read.
func (c *cli) teardownWait(port int, j jobView) time.Duration {
	if j.Worktree == nil {
		return 0
	}
	group := j.Worktree.GroupID
	if group == "" {
		group = j.Workspace
	}
	if group == "" {
		return 0
	}
	var ans worktreeSetupAnswer
	if err := c.agentsGet(port, "/api/mux/worktree-setup?groupId="+url.QueryEscape(group), &ans); err != nil || ans.Entry == nil || len(ans.Entry.Teardown) == 0 {
		return 0
	}
	return time.Duration(ans.Entry.TeardownTimeout)*time.Minute + setupKillWait + setupStopWait
}
