package main

import "slices"

// Why Termote does not start a job whose run is approved: what startGroup
// refuses at every round, though nothing failed. A run waiting for its user,
// or with something wrong in the job itself, has its own word (runView).

// The codes of runView.Waits. run_no_workspace and run_no_folder are those
// start --job is refused with.
const (
	// waitElsewhere: the job's workspace is open, in no folder of its
	// repository.
	waitElsewhere = "workspace_elsewhere"
	// waitCheckout: the job works in the main checkout of its repository, and
	// only other worktrees of it are open.
	waitCheckout = "checkout_closed"
	// waitMoved: the workspace is in another folder than the one approved.
	waitMoved = "folder_moved"
)

var startWaitTexts = map[string]string{
	errRunNoWorkspace.code: "no workspace of its repository is open; open the repository in one",
	errRunNoFolder.code:    "the panes of its workspace are in different folders; put them all in the folder it is to run in",
	waitElsewhere:          "its workspace is no longer in its repository; bring its first pane back there, or move the job to a workspace of the repository",
	waitCheckout:           "the main checkout of its repository, where it works, is not open in a workspace; open it in one",
	waitMoved:              "its workspace is in another folder than the one approved; bring it back, or the user approves the run again in the PWA",
}

// startWaitText is code's sentence with the code after it; a code this
// version does not know alone.
func startWaitText(code string) string { return codeText(startWaitTexts, code) }

// startWait is what j, whose run v tells of as far as it is known now, waits
// for before it can start: "" when nothing keeps it, when it is not approved
// (it waits for the user) or when something in the job itself does.
func (a *agentAPI) startWait(j job, v *runView) string {
	noFolder := v.Blocked == errRunNoFolder.code
	switch {
	case v.Used, v.Blocked != "" && !noFolder:
		return ""
	case v.ApprovedFolder != "":
		return waitMoved
	case !v.Approved && !noFolder, v.Folder != "":
		return ""
	}
	snap, ok := a.activity.lastSnapshot()
	if !ok {
		return ""
	}
	if _, ok := a.dispatchGroup(snap, j); ok {
		if noFolder {
			return errRunNoFolder.code
		}
		return ""
	}
	// The job's own workspace, while open, is the only one it starts in.
	groups := snap.Groups
	own := groupIndex(groups, j.Workspace)
	if own >= 0 && !j.inCheckout() {
		groups = groups[own : own+1]
	}
	switch {
	case !a.foldersRead(groups):
		return ""
	case j.inCheckout():
		if openRepoGroup(a.groupRepos(snap, false), j.Repo) != "" {
			return waitCheckout
		}
	case own >= 0:
		return waitElsewhere
	}
	return errRunNoWorkspace.code
}

// foldersRead: the nester has read the folder of each of groups, so one
// without a repository has none.
func (a *agentAPI) foldersRead(groups []Group) bool {
	return a.nester != nil && !slices.ContainsFunc(groups, func(g Group) bool {
		dir := groupFolder(g)
		return dir != "" && !a.nester.read(dir)
	})
}
