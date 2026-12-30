package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// termote agents job finish <id> [--close] [--remove-worktree]
// [--close-tabs <key>,...]: after the user's yes, the orchestrator closes the
// tab of a job it started and removes the worktree the job made (its branch
// too once a merged pull request has its head), and the other tabs of the
// worktree's workspace, idle shells, the user agreed to close, through POST
// /api/mux/jobs/{id}/finish
// (job_finish.go), which checks everything again under its locks. What the
// CLI can tell itself is refused before anything is sent; the request goes
// once and is never sent again.

const jobFinishUsage = "usage: termote agents job finish <id> [--close] [--remove-worktree] [--close-tabs <key>[,<key>...]] [--json]"

// agentsFinishTimeout is above the server's worst case (the reads of the
// worktree twice, a pull request read, the pane's lock, the worktree slot,
// the remove: about 280 s).
var agentsFinishTimeout = 5 * time.Minute

// jobFinishReply is the server's answer to a finish.
type jobFinishReply struct {
	Job             jobView `json:"job"`
	Closed          bool    `json:"closed"`
	AlreadyClosed   bool    `json:"alreadyClosed"`
	WorktreeRemoved bool    `json:"worktreeRemoved"`
	// WorktreeLeft: its workspace closed with its last tab, and the
	// worktree, which the job did not make, is still on disk.
	WorktreeLeft bool   `json:"worktreeLeft"`
	Branch       string `json:"branch"`
	BranchReason string `json:"branchReason"`
	JobUpdated   bool   `json:"jobUpdated"`
	// TabsClosed: the other tabs of the worktree's workspace it closed.
	TabsClosed []finishTab `json:"tabsClosed"`
}

// branchKeptWhy says why a finish kept the job's branch.
var branchKeptWhy = map[string]string{
	"no_merged_pr":     "no merged pull request at its head is known",
	"ci_busy":          "Termote could not read its pull requests now",
	"ci_timeout":       "Termote could not read its pull requests in time",
	"ci_failed":        "Termote could not read its pull requests",
	"ci_unavailable":   "this server does not follow pull requests",
	"job_finished":     "the job was finished already, so its pull requests were not read",
	branchMoved:        "it moved since it was checked",
	branchCheckedOut:   "another worktree has it checked out",
	branchDeleteFailed: "git could not delete it",
}

func (c *cli) agentsJobFinish(args []string) error {
	var closeTab, removeTree, asJSON bool
	var tabLists stringList
	fs := c.newFlagSet("agents job finish")
	fs.BoolVar(&closeTab, "close", false, "")
	fs.BoolVar(&removeTree, "remove-worktree", false, "")
	fs.Var(&tabLists, "close-tabs", "")
	fs.BoolVar(&asJSON, "json", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	closeTabs := splitCloseTabs(tabLists)
	switch {
	case len(pos) != 1:
		return usageError("job finish takes one job id\n%s", jobFinishUsage)
	case !closeTab && !removeTree:
		return usageError("job finish needs --close, --remove-worktree or both\n%s", jobFinishUsage)
	case len(tabLists) > 0 && (!closeTab || !removeTree):
		return usageError("--close-tabs goes with --close --remove-worktree\n%s", jobFinishUsage)
	case len(tabLists) > 0 && (len(closeTabs) == 0 || !validCloseTabs(closeTabs)):
		return usageError("--close-tabs takes the keys a refusal named, at most %d, each once\n%s", finishTabsMost, jobFinishUsage)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	snap, err := c.agentsSnapshot(port)
	if err != nil {
		return err
	}
	list, err := c.jobsGet(port, true)
	if err != nil {
		return err
	}
	j, ok := findJob(list, pos[0])
	if !ok {
		return fmt.Errorf("no job %s; see: termote agents jobs --all", plainText(pos[0]))
	}
	id := plainText(j.ID)
	self := c.selfKey(snap)
	switch {
	case self == "":
		return fmt.Errorf("Termote cannot tell which pane this command runs in; finish the job in the PWA: close its tab, then remove its worktree under Worktrees")
	case !c.mineJob(j, self) && (c.machine.id != "" || !j.serverMade() && !orphanedIn(snap, j.job)):
		return fmt.Errorf("job %s was not made or started from this pane; only a job you made or started, or one whose own panes "+
			"are all closed, is finished here: the user finishes it in the PWA (Finish and clean up, in the job's details)", id)
	case j.State != "review" && !jobFinished(j.State):
		what := ""
		switch {
		case j.checkWaits():
			what = ", which ends the wait of its check for a free slot"
		case j.checking():
			return fmt.Errorf("job %s is %s, and its check runs now: wait for it (termote agents wait --job %s), as moving the job to review stops it", id, plainText(j.State), shellArg(id))
		}
		return fmt.Errorf("job %s is %s; after the user's yes: termote agents job set %s --state review%s", id, plainText(j.State), shellArg(id), what)
	case removeTree && j.Worktree == nil:
		return fmt.Errorf("job %s has no worktree; finish it with --close alone", id)
	case removeTree && !j.Worktree.Made:
		return fmt.Errorf("the worktree of job %s was not made by it (or was made before Termote kept track, or a finish removed it already), so it is not removed here: "+
			"after the user's yes, --close alone closes its tab and leaves the worktree, its branch and its files; the user removes it in the PWA", id)
	}
	body := map[string]any{"updated": j.Updated.Format(time.RFC3339Nano), "by": self, "close": closeTab, "removeWorktree": removeTree}
	if len(closeTabs) > 0 {
		body["closeTabs"] = closeTabs
	}
	timeout := agentsFinishTimeout
	if removeTree {
		// The repository's teardown runs first, as long as its timeout.
		if t := c.teardownWait(port, j); t > 0 {
			c.infof("Running the worktree teardown first (up to %s)", t.Round(time.Minute))
			timeout += t
		}
	}
	r, err := c.agentsCall(port, http.MethodPost, "/api/mux/jobs/"+url.PathEscape(j.ID)+"/finish", body, timeout)
	if errors.Is(err, errAgentsMaybeSent) {
		err = fmt.Errorf("%w; see: termote agents jobs --all and termote agents list", err)
	}
	if err != nil {
		return err
	}
	if r.status != http.StatusOK {
		return finishRefusal(r, j)
	}
	var out jobFinishReply
	if err := json.Unmarshal(r.body, &out); err != nil {
		return fmt.Errorf("unexpected answer from the server to the finish")
	}
	if out.JobUpdated {
		c.noteRemoteJobs([]jobView{out.Job}, false, time.Time{})
	}
	if !out.JobUpdated && j.State == "review" {
		fmt.Fprintf(c.errOut, "%s the job ledger was not updated: termote agents job set %s --state done\n", c.paint(ansiYellow, "[WARN]"), shellArg(id))
	}
	if asJSON {
		out.Job = out.Job.withoutLogins()
		return c.agentsJSON(out)
	}
	c.infof("Finished job %s: %s", id, finishedLine(out, j))
	if line := issueLinkText(out.Job.job); line != "" {
		c.infof("%s", line)
	}
	return nil
}

// finishedLine says what a finish did to job j.
func finishedLine(out jobFinishReply, j jobView) string {
	var parts []string
	if len(out.TabsClosed) > 0 {
		parts = append(parts, tabsNamed(out.TabsClosed)+" closed")
	}
	switch {
	case out.Closed:
		parts = append(parts, "tab closed")
	case out.AlreadyClosed:
		parts = append(parts, "its tab was closed already")
	}
	if out.WorktreeRemoved && j.Worktree != nil {
		b := plainText(j.Worktree.Branch)
		parts = append(parts, fmt.Sprintf("worktree %s removed (ignored files too)", plainText(j.Worktree.Dir)))
		switch out.Branch {
		case "deleted":
			parts = append(parts, "branch "+b+" deleted")
		case "kept":
			why := branchKeptWhy[out.BranchReason]
			if why == "" {
				why = "Termote did not delete it"
			}
			parts = append(parts, fmt.Sprintf("branch %s kept (%s: %s)", b, plainText(out.BranchReason), why))
		}
	}
	if out.WorktreeLeft && j.Worktree != nil {
		parts = append(parts, fmt.Sprintf("worktree %s (branch %s) stays, as this job did not make it",
			plainText(j.Worktree.Dir), plainText(j.Worktree.Branch)))
	}
	state := plainText(j.State)
	if out.JobUpdated {
		state = plainText(out.Job.State)
	}
	parts = append(parts, "the job is "+state)
	return strings.Join(parts, "; ")
}

// splitCloseTabs reads --close-tabs: each value a comma-separated list of
// tab keys (no backend's key holds a comma), blanks dropped.
func splitCloseTabs(lists []string) []string {
	var keys []string
	for _, l := range lists {
		for k := range strings.SplitSeq(l, ",") {
			if k = strings.TrimSpace(k); k != "" {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// tabsNamed lists tabs as `tab "2" (key w1:t3), tab "logs" (key @7)`.
func tabsNamed(tabs []finishTab) string {
	names := make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = fmt.Sprintf("tab %q (key %s)", cmp.Or(plainText(t.Name), plainText(t.ID)), plainText(t.Key))
	}
	return strings.Join(names, ", ")
}

// closeTabsArg is the --close-tabs value naming tabs, quoted for a shell
// when a key holds more than letters, digits and @:/_.- (zsh expands a word
// that starts with =, old fish one that starts with %); "" when a key
// cannot go in it (empty, a comma, a character plainText drops).
func closeTabsArg(tabs []finishTab) string {
	keys := make([]string, len(tabs))
	for i, t := range tabs {
		if t.Key == "" || strings.Contains(t.Key, ",") || plainText(t.Key) != t.Key {
			return ""
		}
		keys[i] = t.Key
	}
	arg := strings.Join(keys, ",")
	if !closeTabsPlainRe.MatchString(arg) {
		arg = shellQuote("", arg)
	}
	return arg
}

var closeTabsPlainRe = regexp.MustCompile(`^[A-Za-z0-9@:/_.,-]+$`)

// tabsHint says what to do about the other tabs of the worktree's
// workspace a refusal named: ask the user, and only with their yes run the
// finish again naming exactly those tabs.
func tabsHint(code, id string, tabs []finishTab) string {
	if len(tabs) == 0 {
		return "; the user closes the other tabs of the worktree's workspace"
	}
	hint := "; the other tabs of the worktree's workspace, idle shells: " + tabsNamed(tabs)
	if code == "finish_tabs_changed" {
		hint = "; the tabs changed since the user agreed, so nothing was closed; now: " + tabsNamed(tabs) + "; ask the user again"
	} else {
		hint += "; ask the user whether to close them (termote agents ask add --job " + id + "), never decide it yourself"
	}
	arg := closeTabsArg(tabs)
	if arg == "" {
		return hint + "; the user closes them, then run this again"
	}
	return hint + "; only with their yes: termote agents job finish " + id + " --close --remove-worktree --close-tabs " + arg
}

// finishRefusal words a refused finish with what to do about it.
func finishRefusal(r agentsReply, j jobView) error {
	id := plainText(j.ID)
	var extra struct {
		Closed      bool        `json:"closed"`
		Confirmable bool        `json:"confirmable"`
		Tabs        []finishTab `json:"tabs"`
		Tab         *finishTab  `json:"tab"`
		Reason      string      `json:"reason"`
		TabsClosed  []finishTab `json:"tabsClosed"`
		Files       []string    `json:"files"`
	}
	json.Unmarshal(r.body, &extra)
	hint := ""
	switch r.failure().Code {
	case "finish_unread":
		hint = "; read its last turn first: termote agents read " + plainText(j.Live.PaneID)
	case "finish_agent_working", "agent_blocked", "finish_agent_background":
		hint = "; wait for the agent (termote agents wait --job " + id + ") or ask the user"
	case "worktree_not_pushed":
		hint = "; ask the agent to push its branch, or, when its pull request merged with another head, check: termote agents job ci " + id +
			" --refresh (never push a merged branch again: that makes it again on the remote)"
	case "dirty":
		hint = "; ask the agent to commit its changes; never discard them"
	case "finish_worktree_env":
		those := "those files"
		if files, repos := splitEnvNames(extra.Files); len(repos) > 0 {
			those = "those repositories"
			if len(files) > 0 {
				those = "those files and repositories"
			}
		}
		if extra.Confirmable {
			hint = "; tell the user: they confirm the removal of " + those + " in the PWA (the job's details), which then " +
				"finishes the job there, or they save or delete them and you run this again"
		} else {
			hint = "; the user saves or deletes " + those + ", then run this again"
		}
		hint += "; never read, copy or delete them yourself"
	case "finish_worktree_unreadable":
		hint = "; tell the user, then run this again once they have; never change its permissions or delete it yourself"
	case "finish_tabs_open", "finish_tabs_changed":
		hint = tabsHint(r.failure().Code, id, extra.Tabs)
	case "finish_tab_busy":
		switch {
		case extra.Tab == nil:
			hint = "; another pane of the job's tab runs a program: ask the user to close it first"
		case extra.Reason == "typed":
			hint = "; a command may be typed at its prompt, so Termote keeps it: ask the user to clear or close that tab"
		default:
			hint = "; it runs a program or an agent, so Termote keeps it: ask the user to finish or close that tab"
		}
	case "finish_worktree_shared":
		hint = "; another workspace works in the worktree (or its workspace has too many tabs): ask the user to close it first"
	case "finish_needs_close", "finish_needs_remove":
		hint = "; run it with both: termote agents job finish " + id + " --close --remove-worktree"
	case "finish_not_mine", "finish_self_unknown":
		hint = "; the user finishes it in the PWA (Finish and clean up, in the job's details)"
	case "finish_worktree_not_made":
		hint = "; after the user's yes, close its tab alone: termote agents job finish " + id + " --close"
	case "tab_confirm_required":
		hint = "; the user finishes it in the PWA"
	case "finish_from_job_agent":
		hint = "; this pane runs the agent of a job a schedule or a trigger made: the orchestrator or the user finishes it"
	case "finish_git_timeout":
		hint = "; git was slow (often a machine short of memory): wait half a minute, then run the same command once more; " +
			"if it times out again, tell the user"
	}
	if len(extra.TabsClosed) > 0 {
		hint += "; closed already: " + tabsNamed(extra.TabsClosed)
	}
	if extra.Closed {
		hint += "; the tab is closed: run the same command again to remove the worktree"
	}
	return fmt.Errorf("%w%s", agentsRefusal(r), hint)
}
