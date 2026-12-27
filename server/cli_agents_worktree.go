package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// termote agents start --worktree <branch>: the agent starts in a new git
// worktree of the workspace's repository, on a new branch, in the first pane
// of the workspace the backend opens for it, so agents working side by side
// never share a checkout. A branch checked out in a linked worktree already
// is opened there, whoever made it: the same command run again after a
// failure goes on in the worktree it made, and one from git worktree add is
// taken up. A branch that exists without a worktree is refused, so an agent
// never works in a branch the user has left half done.
// Nothing made is ever removed: what stays is named.

var (
	// agentsWorktreeBusyMost: how long a create waits, in all, for another
	// worktree change to finish.
	agentsWorktreeBusyMost = 90 * time.Second
	// agentsWorktreeSettle: how long the list is read for a create that did
	// not answer in time, which may still finish.
	agentsWorktreeSettle = 60 * time.Second
	// agentsWorktreePaneWait: how long the new workspace is given to show
	// its pane, with its directory.
	agentsWorktreePaneWait = 15 * time.Second
	agentsWorktreeEvery    = time.Second
)

// errAgentsMaybeSent: the request went and no answer came; it may have
// been carried out.
var errAgentsMaybeSent = errors.New(socketNoAnswerMsg)

// errAgentsAnswerLost: the server answered, but its answer was not read
// whole; what the request changes may have been made.
var errAgentsAnswerLost = errors.New("reading the server's answer")

type worktreeListing struct {
	RepoName  string     `json:"repoName"`
	Worktrees []Worktree `json:"worktrees"`
	Branches  []string   `json:"branches"`
}

func (l worktreeListing) find(branch string) (Worktree, bool) {
	for _, w := range l.Worktrees {
		if w.Branch == branch {
			return w, true
		}
	}
	return Worktree{}, false
}

func (c *cli) worktreeList(port int, groupID string) (worktreeListing, error) {
	var l worktreeListing
	err := c.agentsGet(port, "/api/mux/worktrees?groupId="+url.QueryEscape(groupID), &l)
	return l, err
}

// worktreeTarget makes (or, run again, finds) branch's worktree of g's
// repository and returns the first pane of its workspace.
func (c *cli) worktreeTarget(port int, s Snapshot, g Group, kind, branch, base, label string) (startTarget, error) {
	// Every check before anything is made.
	if kind == "codex" && !s.Caps.AgentStartCodex {
		return startTarget{}, fmt.Errorf("the %s backend of this server cannot start Codex", plainText(s.Backend))
	}
	if !s.Caps.Worktrees {
		return startTarget{}, fmt.Errorf("the %s backend of this server cannot make worktrees", plainText(s.Backend))
	}
	list, err := c.worktreeList(port, g.ID)
	if err != nil {
		return startTarget{}, err
	}
	b := plainText(branch)
	var groupID string
	var setup *createdSetup // the setup run the create started
	fresh := true           // the workspace is opened by this command
	madeIt := false         // the worktree is made by this command
	switch wt, found := list.find(branch); {
	case found && !wt.Linked:
		return startTarget{}, fmt.Errorf("branch %s is the main worktree's; pick a new branch name", b)
	case found && !wt.Openable:
		return startTarget{}, fmt.Errorf("the worktree of branch %s (%s) cannot be opened; pick a new branch name", b, plainText(wt.Path))
	case found:
		// A run before this one made it, or another tool did: go on there.
		var already bool
		groupID, already, err = c.openWorktree(port, g.ID, branch)
		if err != nil {
			return startTarget{}, worktreeStays(err, b, wt.Path)
		}
		fresh = !already
		if base != "" {
			// Not an error: a start run again after a failure still names it.
			fmt.Fprintf(c.errOut, "%s --base %s is not used: branch %s has a worktree already (%s), which is opened as it is\n",
				c.paint(ansiYellow, "[WARN]"), plainText(base), b, plainText(wt.Path))
		}
	case slices.Contains(list.Branches, branch):
		return startTarget{}, fmt.Errorf("branch %s already exists; pick a new name or open it from the PWA", b)
	case clashingBranch(list.Branches, branch) != "":
		return startTarget{}, fmt.Errorf("branch %s exists, so git cannot make %s (a branch name cannot also be a folder of branch names); pick another name",
			plainText(clashingBranch(list.Branches, branch)), b)
	default:
		var made bool
		groupID, made, err = c.createWorktree(port, g.ID, branch, base, label, &setup)
		if err != nil && made {
			return startTarget{}, worktreeStays(err, b, "")
		}
		if err != nil {
			return startTarget{}, err
		}
		madeIt = true
	}
	// From here the worktree exists: every failure names what stays.
	if list, err = c.worktreeList(port, g.ID); err != nil {
		return startTarget{}, worktreeStays(err, b, "")
	}
	wt, found := list.find(branch)
	if !found {
		return startTarget{}, worktreeStays(errors.New("the worktree is not in the list after it was made"), b, "")
	}
	t := startTarget{dir: wt.Path, used: !fresh, worktree: true, made: madeIt, keep: fmt.Sprintf("workspace %s, branch %s, in %s stays", plainText(groupID), b, plainText(wt.Path))}
	p, err := c.worktreePane(port, groupID, wt.Path)
	if err != nil {
		return startTarget{}, t.note(err)
	}
	t.paneID = p.pane.ID
	t.where = fmt.Sprintf("workspace %s, branch %s", plainText(p.group.Name), b)
	// The agent starts once the setup ended: the one the create started, or,
	// run again, one still running there. The dependencies hint is left out
	// when the repository's setup has commands.
	fromCreate := setup != nil
	if setup == nil && wt.Setup != nil && wt.Setup.State == setupRunning {
		setup = &createdSetup{RunID: wt.Setup.RunID, State: setupRunning, HasCommands: true}
	}
	if setup != nil && setup.HasCommands {
		c.waitWorktreeSetup(port, *setup)
	}
	if fromCreate {
		t.setupCommands = setup.HasCommands
	} else {
		t.setupCommands = c.worktreeSetupHasCommands(port, g.ID)
	}
	// Run again while the agent a run before started there still runs:
	// the task goes to that agent, not to a second one.
	if !fresh && p.pane.Agent != nil {
		t.running = &p
	}
	return t, nil
}

// clashingBranch is a branch of list git keeps branch from being made
// beside: one whose name is a folder of branch's (test for test/x), or one
// inside branch as a folder (test/x for test); "" when none is listed (the
// server checks again).
func clashingBranch(list []string, branch string) string {
	for _, b := range list {
		if strings.HasPrefix(branch, b+"/") || strings.HasPrefix(b, branch+"/") {
			return b
		}
	}
	return ""
}

// agentStillRuns says that the worktree's first pane p already runs this
// task's agent, and how to give it the task.
func agentStillRuns(p snapPane) error {
	id := plainText(p.pane.ID)
	return fmt.Errorf("the agent of this task still runs in pane %s (%s, %s); nothing was started: give it the task there: termote agents send %s -",
		id, plainText(p.ref()), plainText(p.pane.Agent.Name), shellArg(id))
}

// worktreeLockfiles are the lockfiles whose dependencies a new worktree
// does not have yet (no node_modules), with the command that installs them.
var worktreeLockfiles = []struct{ file, install string }{
	{"pnpm-lock.yaml", "pnpm install"},
	{"package-lock.json", "npm install"},
	{"yarn.lock", "yarn install"},
	{"bun.lock", "bun install"},
	{"bun.lockb", "bun install"},
}

// worktreeDepsHint is the line that reminds the caller to install the
// dependencies of the worktree at dir: its git hooks (lefthook, husky) and
// scripts are skipped until then. Empty when dir has no lockfile, or has
// node_modules already.
func worktreeDepsHint(dir string) string {
	if dir == "" {
		return ""
	}
	if _, err := os.Lstat(filepath.Join(dir, "node_modules")); err == nil {
		return ""
	}
	for _, l := range worktreeLockfiles {
		if st, err := os.Lstat(filepath.Join(dir, l.file)); err == nil && st.Mode().IsRegular() {
			return fmt.Sprintf("The worktree has no node_modules yet, so its git hooks and scripts are skipped: install its dependencies there first (%s in %s)",
				l.install, plainText(dir))
		}
	}
	return ""
}

// worktreeStays is err of a start that failed once branch's worktree exists,
// with what stays named: its directory when known, else where to find it.
// branch is already printable.
func worktreeStays(err error, branch, dir string) error {
	if dir != "" {
		return fmt.Errorf("%w (branch %s, in %s stays)", err, branch, plainText(dir))
	}
	return fmt.Errorf("%w (branch %s and its worktree stay; see the PWA's worktrees)", err, branch)
}

// openWorktree opens branch's existing worktree, or names the workspace
// that shows it.
// already: the workspace was open before.
func (c *cli) openWorktree(port int, sourceID, branch string) (id string, already bool, err error) {
	r, err := c.agentsCall(port, http.MethodPost, "/api/mux/worktrees/open", map[string]string{"groupId": sourceID, "branch": branch},
		worktreeCallTimeout+15*time.Second)
	if err != nil {
		return "", false, err
	}
	return worktreeGroupID(r)
}

func worktreeGroupID(r agentsReply) (string, bool, error) {
	if r.status != http.StatusOK {
		return "", false, agentsRefusal(r)
	}
	var made struct {
		ID          string `json:"id"`
		AlreadyOpen bool   `json:"alreadyOpen"`
	}
	if json.Unmarshal(r.body, &made) != nil || made.ID == "" {
		return "", false, errors.New("unexpected answer from the server to the worktree")
	}
	return made.ID, made.AlreadyOpen, nil
}

// createWorktree makes branch's worktree and its workspace. Another change
// running (busy) is waited for; a create that did not answer in time is
// followed in the list, never made again.
// made: the worktree exists, even when err is set.
// setup, when not nil, gets the setup run the create started.
func (c *cli) createWorktree(port int, sourceID, branch, base, label string, setup **createdSetup) (id string, made bool, err error) {
	body := map[string]string{"groupId": sourceID, "branch": branch, "base": base, "label": label}
	until := time.Now().Add(agentsWorktreeBusyMost)
	pause := agentsWorktreeEvery
	for {
		r, err := c.agentsCall(port, http.MethodPost, "/api/mux/worktrees", body, worktreeTimeout+15*time.Second)
		switch {
		case errors.Is(err, errAgentsMaybeSent):
			return c.settleWorktree(port, sourceID, branch)
		case err != nil:
			return "", false, err
		case r.status == http.StatusOK:
			id, _, err := worktreeGroupID(r)
			if setup != nil {
				var ans struct {
					Setup *createdSetup `json:"setup"`
				}
				if json.Unmarshal(r.body, &ans) == nil && ans.Setup != nil && ans.Setup.RunID != "" {
					*setup = ans.Setup
				}
			}
			return id, true, err
		}
		switch r.failure().Code {
		case "busy":
			if time.Now().Add(pause).After(until) {
				return "", false, agentsRefusal(r)
			}
			time.Sleep(pause)
			pause = min(2*pause, 10*time.Second)
			continue
		case "unknown":
			return c.settleWorktree(port, sourceID, branch)
		}
		return "", false, agentsRefusal(r)
	}
}

// settleWorktree reads the list until branch's worktree shows, for a create
// whose end the server could not wait for.
// made: the worktree showed, even when err is set.
func (c *cli) settleWorktree(port int, sourceID, branch string) (string, bool, error) {
	until := time.Now().Add(agentsWorktreeSettle)
	for {
		if list, err := c.worktreeList(port, sourceID); err == nil {
			if wt, ok := list.find(branch); ok && wt.Linked {
				// Opened by the create this command sent.
				if wt.GroupID != "" {
					return wt.GroupID, true, nil
				}
				id, _, err := c.openWorktree(port, sourceID, branch)
				return id, true, err
			}
		}
		if time.Now().After(until) {
			return "", false, fmt.Errorf("the worktree of branch %s did not show up; nothing was started (check the PWA's worktrees before trying again)", plainText(branch))
		}
		time.Sleep(agentsWorktreeEvery)
	}
}

// worktreePane waits for workspace groupID to show its first pane in dir,
// the worktree's directory.
func (c *cli) worktreePane(port int, groupID, dir string) (snapPane, error) {
	until := time.Now().Add(agentsWorktreePaneWait)
	for {
		s, err := c.agentsSnapshot(port)
		if err != nil {
			return snapPane{}, err
		}
		for _, p := range snapshotPanes(s) {
			if p.group.ID != groupID {
				continue
			}
			switch cwd := p.cwd(); {
			case cwd == "":
			case sameDirPath(cwd, dir):
				return p, nil
			default:
				return snapPane{}, fmt.Errorf("the worktree's workspace opened in %s, not in %s; nothing was started", plainText(cwd), plainText(dir))
			}
			break // the first pane only
		}
		if time.Now().After(until) {
			return snapPane{}, errors.New("the worktree's workspace did not show its pane and directory in time; nothing was started")
		}
		time.Sleep(agentsWorktreeEvery)
	}
}

// sameDirPath: a and b are one directory, through symlinks.
func sameDirPath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}
