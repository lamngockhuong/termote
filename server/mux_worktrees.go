package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Git worktree workspaces (/api/mux/worktrees*: Herdr's own, or Termote's
// git implementation for tmux, Zellij and herdr-core, git_worktree_mux.go): list a
// workspace's worktrees and its local branches, create a worktree (a new
// branch, or an existing one checked out as it is), open an existing
// worktree as a workspace, and remove a worktree workspace with its checkout.

// worktreeMux manages git worktree workspaces: Herdr itself, or
// gitWorktreeMux.
type worktreeMux interface {
	// ValidGroupID reports whether id has the form of a group id.
	ValidGroupID(id string) bool
	// ListWorktrees lists the worktrees of sourceID's repository.
	ListWorktrees(ctx context.Context, sourceID string) (WorktreeList, error)
	// CreateWorktree checks out branch (made from base when it is new) in a
	// new worktree of sourceID's repository and opens it as a workspace.
	CreateWorktree(ctx context.Context, sourceID, branch, base, label string) (newID string, err error)
	// OpenWorktree opens the existing worktree of branch as a workspace.
	OpenWorktree(ctx context.Context, sourceID, branch string) (newID string, alreadyOpen bool, err error)
	// RemoveWorktree deletes groupID's checkout and closes the workspace,
	// ending its processes.
	RemoveWorktree(ctx context.Context, groupID string, force bool) error
}

// WorktreeList is a repository's worktrees, as the GET answers them.
type WorktreeList struct {
	RepoName string `json:"repoName"`
	RepoRoot string `json:"-"` // for the branch list only, never sent
	// SafeDir is passed to git as safe.directory in RepoRoot (see
	// filesRoot.SafeDir); never sent.
	SafeDir   string     `json:"-"`
	Worktrees []Worktree `json:"worktrees"`
	Branches  []string   `json:"branches"` // filled by the route
}

// Worktree is one checkout of the repository, its main one included.
type Worktree struct {
	Path   string `json:"path,omitempty"` // none for a view-only client
	Branch string `json:"branch,omitempty"`
	Linked bool   `json:"linked"`
	// Openable: a linked worktree on a valid branch, not bare, prunable or
	// detached, which Open worktree can open by its branch.
	Openable bool   `json:"openable"`
	GroupID  string `json:"groupId,omitempty"` // the workspace showing it
	// Removable: no workspace shows it and a remove with closed takes it
	// (removable, worktree_closed.go); filled by the list route, for a full
	// client only. An older server never says it.
	Removable bool `json:"removable,omitempty"`
	// Setup: the newest setup run in a linked worktree (its state only),
	// filled by the list route.
	Setup *setupRunRef `json:"setup,omitempty"`
	// groups: every group working in it, NUL-separated (gitWorktreeMux;
	// GroupID is the first), any of which a remove may name. A string keeps
	// Worktree comparable. Never sent.
	groups string
}

// groupIDs lists the groups working in the worktree.
func (w Worktree) groupIDs() []string {
	if w.groups == "" {
		return nil
	}
	return strings.Split(w.groups, "\x00")
}

// shownBy reports whether group id shows the worktree.
func (w Worktree) shownBy(id string) bool {
	return w.GroupID == id || slices.Contains(w.groupIDs(), id)
}

const (
	// maxBranchName caps a branch name, in bytes.
	maxBranchName = 255
	// maxBranchList is how many local branches the GET lists, newest first.
	maxBranchList = 500
	// branchListLimit caps git's output for the branch list.
	branchListLimit = 160 << 10
)

// worktreeTimeout bounds a create or a remove once it holds the slot: git
// (a checkout, hooks, LFS) answers only when done. worktreeLockWait bounds
// the wait for the slot, worktreeCallTimeout the other Herdr calls. Tests
// shorten them.
var (
	worktreeTimeout     = 60 * time.Second
	worktreeLockWait    = muxTimeout
	worktreeCallTimeout = muxTimeout
)

// Errors of the worktree routes; the backend's or git's own message is
// logged, never sent.
var (
	errWorktreeUnsupported  = &codedError{"unsupported", "this backend cannot manage worktrees", http.StatusNotImplemented}
	errWorktreeName         = &codedError{"invalid_name", "invalid branch name", http.StatusBadRequest}
	errWorktreeRequest      = &codedError{"invalid_request", "force, path and branch are required", http.StatusBadRequest}
	errWorktreeNotFound     = &codedError{"not_found", "no such worktree", http.StatusNotFound}
	errWorktreeNotGit       = &codedError{"not_git", "this workspace is not in a git repository", http.StatusConflict}
	errWorktreeLinkedSource = &codedError{"linked_source", "the source workspace is a linked worktree", http.StatusConflict}
	errWorktreeNotLinked    = &codedError{"not_linked", "this workspace is not a linked worktree", http.StatusConflict}
	errWorktreeChanged      = &codedError{"changed", "the worktree changed", http.StatusConflict}
	errWorktreeBranchExists = &codedError{"branch_exists", "the branch exists, so it is checked out without a base", http.StatusConflict}
	// errWorktreeBranchClash: git keeps a branch's name from being a folder
	// of another's (a branch test and test/x cannot both exist).
	errWorktreeBranchClash  = &codedError{"branch_clash", "another branch's name is a folder of this one, or this one of it (test and test/x cannot both exist): pick another name", http.StatusConflict}
	errWorktreeAmbiguous    = &codedError{"ambiguous", "more than one worktree uses this branch", http.StatusConflict}
	errWorktreeCreateFailed = &codedError{"create_failed", "git could not create the worktree", http.StatusConflict}
	errWorktreeOpenFailed   = &codedError{"open_failed", "the worktree exists but its workspace did not open", http.StatusConflict}
	errWorktreeDirty        = &codedError{"dirty", "the worktree has uncommitted or untracked changes", http.StatusConflict}
	errWorktreeInUse        = &codedError{"in_use", "a file in the worktree is still in use", http.StatusConflict}
	errWorktreeBusy         = &codedError{"busy", "another worktree change is still running; try again", http.StatusServiceUnavailable}
	errWorktreeUnknown      = &codedError{"unknown", "the worktree change did not finish in time; check the list", http.StatusGatewayTimeout}
	errWorktreeFailed       = &codedError{"worktree_failed", "could not change the worktree", http.StatusInternalServerError}
	// errWorktreeFolderMoved: the backend keeps a folder of the repository
	// that is gone (renamed or moved since), and the workspace's first pane
	// is in no repository to go on from.
	errWorktreeFolderMoved = &codedError{"worktree_folder_moved", "the repository's folder was renamed or moved: go to it in the workspace's first terminal, or close the workspace and create it again", http.StatusConflict}
	// errWorktreeRunsTermote: the worktree holds the binary this server
	// runs (its dev shim ran termote start). Removed, the service could not
	// start again at the next reboot or stop.
	errWorktreeRunsTermote = &codedError{"worktree_runs_termote", "Termote runs from this worktree: run termote start from another checkout or install first", http.StatusConflict}
)

// runningExe is this server's own binary, its links resolved; "" when it
// cannot be read. A variable for the tests.
var runningExe = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real
	}
	return exe
}

// runsFromTree refuses a remove of the worktree at dir when this server
// runs from a binary inside it.
func runsFromTree(dir string) error {
	if dirInTree(dir, runningExe()) {
		return errWorktreeRunsTermote
	}
	return nil
}

// validBranchName accepts what `git check-ref-format --branch` accepts,
// and refuses more: every Unicode control, format (bidi, zero-width) and
// space character, so a name cannot show as another one in a confirmation.
func validBranchName(s string) bool {
	if s == "" || len(s) > maxBranchName || !utf8.ValidString(s) || s == "@" || s == "HEAD" ||
		strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") ||
		strings.HasSuffix(s, ".") || strings.Contains(s, "..") || strings.Contains(s, "@{") ||
		strings.Contains(s, "//") || strings.ContainsAny(s, "~^:?*[\\") {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.IsSpace(r) {
			return false
		}
	}
	for _, c := range strings.Split(s, "/") {
		if strings.HasPrefix(c, ".") || strings.HasSuffix(c, ".lock") {
			return false
		}
	}
	return true
}

// validBase accepts the base of a new branch: empty (Herdr uses HEAD),
// HEAD, or a branch name. Herdr passes it to git without "--" before it.
func validBase(s string) bool {
	return s == "" || s == "HEAD" || validBranchName(s)
}

// worktreeSlot is the one slot every worktree create, open and remove
// takes, the worktree routes' and job finish's (job_finish.go) alike, so
// two never run at once.
type worktreeSlot chan struct{}

func newWorktreeSlot() worktreeSlot { return make(worktreeSlot, 1) }

// take waits at most worktreeLockWait, and only while ctx lives, for the
// slot; release gives it back. ok is false when it stayed taken.
func (s worktreeSlot) take(ctx context.Context) (release func(), ok bool) {
	timer := time.NewTimer(worktreeLockWait)
	defer timer.Stop()
	select {
	case s <- struct{}{}:
		return func() { <-s }, true
	case <-timer.C:
	case <-ctx.Done():
	}
	return nil, false
}

// worktreeAPI serves /api/mux/worktrees*. Creates, opens and removes run one
// at a time (sem, shared with job finish), apart from the group routes'
// mutex.
type worktreeAPI struct {
	m       Mux
	wm      worktreeMux // nil when the backend has none
	git     *gitRunner
	roots   *rootResolver
	allowed hostAllowlist
	sem     worktreeSlot
	setup   *worktreeSetup // nil without the worktree setup
}

// registerWorktreeRoutes mounts the worktree routes. wm is the backend's
// worktree implementation (worktreeMuxFor), nil for none. rr is the files
// routes' resolver, its runner the branch list's and the existing-branch
// check's; slot the
// one worktree change slot. Patterns carry no method so a wrong one gets a
// JSON 405.
func registerWorktreeRoutes(mux *http.ServeMux, m Mux, wm worktreeMux, rr *rootResolver, allowed hostAllowlist, slot worktreeSlot, setup *worktreeSetup) {
	a := &worktreeAPI{m: m, wm: wm, git: rr.git, roots: rr, allowed: allowed, sem: slot, setup: setup}
	mux.HandleFunc("/api/mux/worktrees", a.handleWorktrees)
	mux.HandleFunc("/api/mux/worktrees/open", a.handleOpen)
	mux.HandleFunc("/api/mux/worktrees/{id}", a.handleRemove)
	mux.HandleFunc("/api/mux/worktrees/{id}/nested-repos", a.handleNestedRepos)
}

// supported: the backend manages worktrees and says so now (its version).
func (a *worktreeAPI) supported() bool {
	return a.wm != nil && a.m.Caps().Worktrees
}

func (a *worktreeAPI) handleWorktrees(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleList(w, r)
	case http.MethodPost:
		a.handleCreate(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleList answers a workspace's worktrees and its repository's local
// branches (the bases a new branch can start from). A read, but it names
// paths on the host: another site's page gets nothing.
// A view-only client gets neither a worktree's path nor its setup run.
func (a *worktreeAPI) handleList(w http.ResponseWriter, r *http.Request) {
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !a.supported() {
		worktreeFailure(w, "list worktrees", errWorktreeUnsupported)
		return
	}
	id := r.URL.Query().Get("groupId")
	if !a.wm.ValidGroupID(id) {
		worktreeFailure(w, "list worktrees", errInvalidGroupID)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), worktreeCallTimeout)
	defer cancel()
	list, err := a.wm.ListWorktrees(ctx, id)
	if err != nil {
		worktreeFailure(w, "list worktrees", listFailure(err))
		return
	}
	list.Branches = a.branches(r.Context(), list.RepoRoot, list.SafeDir)
	if list.Worktrees == nil {
		list.Worktrees = []Worktree{}
	}
	// A view-only client is sent no worktree's folder, as a snapshot sends it
	// no pane's (withoutMeta), nor its setup run.
	view := isViewOnly(r)
	for i, wt := range list.Worktrees {
		switch {
		case view:
			list.Worktrees[i].Path = ""
		case wt.Linked:
			list.Worktrees[i].Removable = wt.removable()
			list.Worktrees[i].Setup = a.setup.latestRef(wt.Path, "setup")
		}
	}
	jsonOK(w, list)
}

// branches lists the repository's local branches, most recently committed
// first, without the names validBranchName refuses. A failure (git refused
// the repository) gives none.
func (a *worktreeAPI) branches(ctx context.Context, root, safeDir string) []string {
	out := []string{}
	if root == "" {
		return out
	}
	raw, truncated, err := a.git.output(ctx, gitCall{root: root, safeDir: safeDir, heavy: true, noBackoff: true, limit: branchListLimit},
		"for-each-ref", "--count=500", "--sort=-committerdate", "--format=%(refname:lstrip=2)", "refs/heads")
	if err != nil {
		log.Printf("worktrees: branch list in %s: %v", root, err)
		return out
	}
	lines := strings.Split(string(raw), "\n")
	if truncated && len(lines) > 0 {
		lines = lines[:len(lines)-1] // cut short
	}
	for _, l := range lines {
		if validBranchName(l) && len(out) < maxBranchList {
			out = append(out, l)
		}
	}
	return out
}

func (a *worktreeAPI) handleCreate(w http.ResponseWriter, r *http.Request) {
	if !requireWriteRole(w, r) {
		return
	}
	if !a.supported() {
		worktreeFailure(w, "create worktree", errWorktreeUnsupported)
		return
	}
	var body struct {
		GroupID string `json:"groupId"`
		Branch  string `json:"branch"`
		Base    string `json:"base"`
		Label   string `json:"label"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	switch {
	case !a.wm.ValidGroupID(body.GroupID):
		worktreeFailure(w, "create worktree", errInvalidGroupID)
		return
	case !validBranchName(body.Branch) || !validBase(body.Base) || body.Label != "" && !validateTmuxTarget(body.Label):
		worktreeFailure(w, "create worktree", errWorktreeName)
		return
	}
	ctx, release, ok := a.acquire(w, r, worktreeTimeout)
	if !ok {
		return
	}
	defer release()
	if err := a.createChecks(ctx, body.GroupID, body.Branch, body.Base); err != nil {
		worktreeFailure(w, "create worktree", err)
		return
	}
	id, err := a.wm.CreateWorktree(ctx, body.GroupID, body.Branch, body.Base, body.Label)
	if err != nil {
		worktreeFailure(w, "create worktree", err)
		return
	}
	ans := map[string]any{"ok": true, "id": id}
	if m := a.startSetup(ctx, body.GroupID, body.Branch); m != nil {
		ans["setup"] = runAnswer(m)
	}
	jsonOK(w, ans)
}

// startSetup sets the worktree of branch just made up, still in the slot:
// the copies and links before the create answers, the commands after. A
// failure here never fails the create: the worktree is made, and the run's
// log says what went wrong.
func (a *worktreeAPI) startSetup(ctx context.Context, sourceID, branch string) *setupRunMeta {
	if a.setup == nil {
		return nil
	}
	repo, err := repoFor(ctx, a.wm, sourceID)
	if err != nil {
		log.Printf("worktree setup: list after create: %v", err)
		return nil
	}
	wt, ok := linkedWorktree(repo.List, branch)
	if !ok {
		return nil
	}
	m, err := a.setup.startSetup(ctx, repo, wt.Path, wt.Branch)
	if err != nil {
		log.Printf("worktree setup: start in %s: %v", repo.Name, err)
		return nil
	}
	return m
}

// createChecks refuses, before anything is made, a new branch git would
// refuse to make: one whose name clashes with another branch's as a folder
// (git's own refusal only says it could not create the worktree), and, with
// a base, one that exists: Herdr ignores the base of a branch that exists,
// so say so rather than check out something other than what was asked.
func (a *worktreeAPI) createChecks(ctx context.Context, sourceID, branch, base string) error {
	lctx, cancel := context.WithTimeout(ctx, worktreeCallTimeout)
	defer cancel()
	list, err := a.wm.ListWorktrees(lctx, sourceID)
	if err != nil {
		if base == "" {
			return nil // the create says what is wrong
		}
		return listFailure(err)
	}
	if list.RepoRoot == "" {
		if base == "" {
			return nil
		}
		return errors.New("worktree.list named no repository root")
	}
	c := gitCall{root: list.RepoRoot, safeDir: list.SafeDir}
	if base != "" {
		exists, err := branchExistsIn(ctx, a.git, c, branch)
		if err != nil {
			return err
		}
		if exists {
			return errWorktreeBranchExists
		}
	}
	clash, err := branchClash(ctx, a.git, c, branch)
	if err != nil {
		log.Printf("worktrees: branch check in %s: %v", list.RepoRoot, err)
		return nil // the create says what is wrong
	}
	if clash {
		return errWorktreeBranchClash
	}
	return nil
}

// branchClash reports whether a local branch keeps git from making branch:
// one whose name is a folder of branch's (test for test/x), or one inside
// branch as a folder (test/x for test). branch passed validBranchName, so
// it holds no pattern character.
func branchClash(ctx context.Context, git *gitRunner, c gitCall, branch string) (bool, error) {
	for i := range len(branch) {
		if branch[i] != '/' {
			continue
		}
		ok, err := branchExistsIn(ctx, git, c, branch[:i])
		if err != nil || ok {
			return ok, err
		}
	}
	out, _, err := git.output(ctx, c, "for-each-ref", "--count=1", "--format=%(refname)", "refs/heads/"+branch+"/")
	return strings.TrimSpace(string(out)) != "", err
}

func (a *worktreeAPI) handleOpen(w http.ResponseWriter, r *http.Request) {
	if !requireWriteRole(w, r) || !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !a.supported() {
		worktreeFailure(w, "open worktree", errWorktreeUnsupported)
		return
	}
	var body struct {
		GroupID string `json:"groupId"`
		Branch  string `json:"branch"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	switch {
	case !a.wm.ValidGroupID(body.GroupID):
		worktreeFailure(w, "open worktree", errInvalidGroupID)
		return
	case !validBranchName(body.Branch):
		worktreeFailure(w, "open worktree", errWorktreeName)
		return
	}
	ctx, release, ok := a.acquire(w, r, worktreeCallTimeout)
	if !ok {
		return
	}
	defer release()
	id, already, err := a.wm.OpenWorktree(ctx, body.GroupID, body.Branch)
	if err != nil {
		worktreeFailure(w, "open worktree", err)
		return
	}
	jsonOK(w, map[string]any{"ok": true, "id": id, "alreadyOpen": already})
}

// handleRemove removes the worktree the client confirmed: the request names
// its path and branch, and nothing is removed unless the workspace still
// shows that checkout. With closed, the workspace is only one of the
// repository, and what is removed is a worktree no workspace shows
// (worktree_closed.go); an older server ignores the field and answers
// changed or not_linked.
func (a *worktreeAPI) handleRemove(w http.ResponseWriter, r *http.Request) {
	if !requireWriteRole(w, r) || !requireMethod(w, r, http.MethodDelete) {
		return
	}
	if !a.supported() {
		worktreeFailure(w, "remove worktree", errWorktreeUnsupported)
		return
	}
	id := r.PathValue("id")
	if !a.wm.ValidGroupID(id) {
		worktreeFailure(w, "remove worktree", errInvalidGroupID)
		return
	}
	var body struct {
		Force  *bool   `json:"force"`
		Path   *string `json:"path"`
		Branch *string `json:"branch"`
		Closed bool    `json:"closed"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Force == nil || body.Path == nil ||
		*body.Path == "" || body.Branch == nil {
		worktreeFailure(w, "remove worktree", errWorktreeRequest)
		return
	}
	confirmed := func(list WorktreeList) error {
		if body.Closed {
			return confirmedClosed(list, *body.Path, *body.Branch)
		}
		return a.confirmed(list, id, *body.Path, *body.Branch)
	}
	// The teardown runs first, out of the slot, in the worktree the client
	// confirmed; the remove checks it again in the slot.
	var teardown *setupRunMeta
	if a.setup != nil {
		repo, err := repoFor(r.Context(), a.wm, id)
		if err == nil {
			err = confirmed(repo.List)
		}
		if err == nil && body.Closed {
			// Before the teardown too: it would run under those programs.
			sctx, cancel := context.WithTimeout(r.Context(), worktreeCallTimeout)
			err = listFailure(a.notOccupied(sctx, *body.Path))
			cancel()
		}
		if err == nil {
			// Before the teardown: the remove would be refused after it.
			err = runsFromTree(*body.Path)
		}
		home, _ := os.UserHomeDir()
		switch {
		case errors.Is(err, errWorktreeNotGit):
			// No main checkout to key a setup by: nothing to tear down.
		case err != nil:
			worktreeFailure(w, "remove worktree", err)
			return
		case inLegacyPRTrees(home, *body.Path):
			// A review worktree of the old trigger kind holds a pull
			// request's author's code: no command of the user's setup ever
			// runs there.
		default:
			if t := a.setup.teardownTimeout(repo); t > 0 {
				// Fails only on a writer without a connection (tests).
				_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(t + worktreeLockWait + worktreeTimeout + 2*muxTimeout))
			}
			teardown = a.setup.teardown(r.Context(), repo, *body.Path, *body.Branch, nil)
		}
	}
	ctx, release, ok := a.acquire(w, r, worktreeTimeout)
	if !ok {
		return
	}
	defer release()
	lctx, cancel := context.WithTimeout(ctx, worktreeCallTimeout)
	list, err := a.wm.ListWorktrees(lctx, id)
	cancel()
	err = listFailure(err)
	if err == nil {
		err = confirmed(list)
	}
	if err == nil && body.Closed {
		err = a.notOccupied(ctx, *body.Path)
	}
	if err == nil {
		err = runsFromTree(*body.Path)
	}
	if err == nil {
		a.setup.stopSetup(*body.Path)
		if !*body.Force {
			a.dropSetupLinks(ctx, list, *body.Path)
		}
		if body.Closed {
			err = a.removeClosed(ctx, *body.Path, *body.Force)
		} else {
			err = a.wm.RemoveWorktree(ctx, id, *body.Force)
		}
	}
	if err != nil {
		worktreeFailure(w, "remove worktree", err)
		return
	}
	ans := map[string]any{"ok": true}
	if teardown != nil {
		ans["teardown"] = teardown.ref()
	}
	jsonOK(w, ans)
}

// dropSetupLinks unlinks, from the linked worktree at path (confirmed in
// list), the links its repository's setup made (heldSetupLinks) when they
// are all that keeps it from clean: git lists such a link as untracked even
// where the name is ignored as a folder, and a remove without force would
// refuse it. A worktree with any other change keeps its links, for the
// remove to refuse as dirty.
func (a *worktreeAPI) dropSetupLinks(ctx context.Context, list WorktreeList, path string) {
	main := mainCheckout(list)
	if main == "" || a.roots == nil {
		return
	}
	links := heldSetupLinks(main, path, a.setup.symlinks(main))
	if len(links) == 0 {
		return
	}
	repo, ok, err := repoInfo(ctx, a.roots, path)
	if err != nil || !ok || !repo.Linked || !sameAllowPath(repo.Top, path) {
		return
	}
	if dirty, err := worktreeDirtyExcept(ctx, a.git, repo, links); err != nil || dirty {
		return
	}
	unlinkSetupLinks(main, path, links)
}

// confirmed checks that group id still shows the linked checkout at path
// on branch in list.
func (a *worktreeAPI) confirmed(list WorktreeList, id, path, branch string) error {
	for _, wt := range list.Worktrees {
		if wt.shownBy(id) {
			return confirmedWorktree(wt, path, branch)
		}
	}
	return errWorktreeChanged
}

// confirmedWorktree checks that the worktree a workspace shows is still the
// linked checkout the client confirmed removing.
func confirmedWorktree(wt Worktree, path, branch string) error {
	switch {
	case !wt.Linked:
		return errWorktreeNotLinked
	case wt.Path != path || wt.Branch != branch:
		return errWorktreeChanged
	}
	return nil
}

// acquire takes the one slot, waiting at most worktreeLockWait, then
// extends the request's read deadline and returns the context the change
// runs under: it outlives the client (the change finishes, and the client
// reads the list again) and is bounded by limit.
func (a *worktreeAPI) acquire(w http.ResponseWriter, r *http.Request, limit time.Duration) (context.Context, func(), bool) {
	release, ok := a.sem.take(r.Context())
	if !ok {
		worktreeFailure(w, "worktree", errWorktreeBusy)
		return nil, nil, false
	}
	// Fails only on a writer without a connection (tests).
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(limit + muxTimeout))
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), limit)
	return ctx, func() { cancel(); release() }, true
}

// listFailure is a worktree.list error: one that ran out of time changed
// nothing, so it is busy (try again), not unknown.
func listFailure(err error) error {
	if isContextError(err) {
		log.Printf("worktree list: %v", err)
		return errWorktreeBusy
	}
	return err
}

func isContextError(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// worktreeFailure answers err: a change that ran out of time may still
// complete (unknown); a coded error with its code; anything else is
// logged and answered generically.
func worktreeFailure(w http.ResponseWriter, op string, err error) {
	var ce *codedError
	switch {
	case isContextError(err):
		log.Printf("worktree %s: %v", op, err)
		err = errWorktreeUnknown
	case errors.Is(err, errUnsupported):
		err = errWorktreeUnsupported
	case !errors.As(err, &ce):
		log.Printf("worktree %s: %v", op, err)
		err = errWorktreeFailed
	}
	errors.As(err, &ce)
	jsonErrorCode(w, ce.code, ce.msg, ce.status)
}
