package main

import "net/http"

// The folder a run without a worktree of its own starts in. Its approval is
// for that folder alone: the agent works in what is checked out there. A job
// the user approves names the folder its workspace's panes share as the page
// showed it (jobRunApproval.Folder); moved to a workspace in another folder, a
// linked worktree of the same repository included, or its workspace gone to
// one, it waits for another approval, while any workspace in that folder keeps
// it. A job a template makes starts in the main checkout of the template's
// repository, which the template's digest names. A run with a worktree makes
// its own folder, and is approved for that.

// errRunNoFolder: the folder a run would start in cannot be told.
var errRunNoFolder = &codedError{"run_no_folder",
	"the job's workspace is not open, or its panes are in different folders: which folder it starts in cannot be told", http.StatusConflict}

// inPlace: j's run works in a folder that is there already, not in a
// worktree made for it.
func (j job) inPlace() bool { return j.Run != nil && j.Run.Worktree == nil }

// inCheckout: j starts in the main checkout of its repository: a template
// made it, without a worktree.
func (j job) inCheckout() bool { return j.inPlace() && j.Run.ApprovedFrom != nil }

// approvedFolder is the one folder the approval of an in-place j is for, ""
// when it names none.
func (j job) approvedFolder() string {
	switch {
	case !j.inPlace():
		return ""
	case j.Run.ApprovedFrom != nil:
		return j.Repo
	case j.Run.Approval != nil:
		return j.Run.Approval.Folder
	}
	return ""
}

// folderIn is the folder an in-place j would start in from group g, as an
// approval names it: with its links resolved, so one that later leads
// elsewhere is another folder. "" when g does not tell one.
func folderIn(j job, g Group) string {
	if j.inCheckout() {
		return j.Repo
	}
	// Resolved before they are compared: two panes in one folder may each
	// spell it another way (a link, a short name on Windows).
	return oneFolder(g, func(dir string) string {
		if real, err := evalSymlinks(dir); err == nil {
			return real
		}
		return dir
	})
}

// runFolder is the folder an in-place j would start in in snap, "" when it
// cannot be told.
func (a *agentAPI) runFolder(snap Snapshot, j job) string {
	g, ok := a.dispatchGroup(snap, j)
	if !ok || !j.inPlace() {
		return ""
	}
	return folderIn(j, g)
}

// folderMoved: j, still to start, would start in another folder than the one
// approved, as last seen. A folder that cannot be told now is not another one:
// nothing starts there (startGroup), and the approval stays.
func (a *agentAPI) folderMoved(j job) bool {
	if !j.inPlace() || j.inCheckout() || j.State != "todo" || j.Agent != nil || j.leasing() {
		return false
	}
	approved := j.approvedFolder()
	if approved == "" {
		return false
	}
	snap, _ := a.activity.lastSnapshot()
	now := a.runFolder(snap, j)
	return now != "" && !sameDirPath(now, approved)
}

// startGroup is the open workspace j starts in in snap and, for an in-place
// run, the folder its tab opens in: the approved one, and only while the
// workspace is in it (else the workspace comes with the error).
func (a *agentAPI) startGroup(snap Snapshot, j job) (g Group, dir string, err error) {
	g, ok := a.dispatchGroup(snap, j)
	switch {
	case !ok:
		return Group{}, "", errRunNoWorkspace
	case !j.inPlace():
		return g, "", nil
	}
	now, dir := folderIn(j, g), j.approvedFolder()
	switch {
	case now == "":
		return g, "", errRunNoFolder
	case dir == "" || !sameDirPath(now, dir):
		return g, "", errRunUnapproved
	}
	return g, dir, nil
}

// openRunGroup is the open workspace a template on repo makes run's jobs in: a
// run with a worktree of its own in any of the repository's, one without only
// in the main checkout's. "" when none is open.
func openRunGroup(repos []groupRepo, repo string, run jobRun) string {
	if run.Worktree != nil {
		return openRepoGroup(repos, repo)
	}
	for _, r := range repos {
		if repo != "" && r.repo == repo && !r.linked {
			return r.id
		}
	}
	return ""
}

// checkoutClosed: a workspace of repo is open, but none in its main checkout,
// where run works.
func checkoutClosed(repos []groupRepo, repo string, run jobRun) bool {
	return openRunGroup(repos, repo, run) == "" && openRepoGroup(repos, repo) != ""
}

// checkouts is the main checkout of each open workspace's repository, for the
// forms that approve a template to name the folder its jobs work in.
func checkouts(repos []groupRepo) map[string]string {
	out := make(map[string]string, len(repos))
	for _, r := range repos {
		out[r.id] = r.repo
	}
	return out
}

// checkoutGroup is dispatchGroup for a job that starts in the main checkout:
// its own workspace while that is there, else the first that is.
func checkoutGroup(repos []groupRepo, j job) string {
	for _, r := range repos {
		if r.id == j.Workspace && r.repo == j.Repo && !r.linked {
			return r.id
		}
	}
	return openRunGroup(repos, j.Repo, *j.Run)
}
