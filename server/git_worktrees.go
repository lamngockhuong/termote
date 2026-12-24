package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode"
)

// Git worktrees managed by Termote itself, for the backends that have no
// worktree support of their own (tmux, Zellij, herdr-core): what repository
// a folder belongs to, the repository's worktrees, where a new checkout goes,
// and the add and remove calls. Every git call goes through gitRunner (hooks,
// fsmonitor and, where set, filters off; GIT_* and TERMOTE_* stripped). No
// path comes from a client: a new checkout's path is built here from the
// branch name and the repository's main checkout.

// gitRepoInfo is what a folder's repository looks like from that folder.
type gitRepoInfo struct {
	// Top is the folder's work tree, resolved.
	Top string
	// Main is the repository's main checkout; empty when the repository
	// has none (a bare one) or it cannot be told.
	Main string
	// GitDir is Top's git directory, Common the one every work tree
	// shares (a linked worktree's GitDir is <Common>/worktrees/<name>).
	GitDir, Common string
	// SafeDir is passed to git as safe.directory (see filesRoot.SafeDir).
	SafeDir string
	// Name is the base name of Main (Top when there is no Main).
	Name string
	// Linked: Top is a linked worktree, not the main checkout.
	Linked bool
	// Branch is Top's checked out branch, empty when detached or when
	// validBranchName refuses it.
	Branch string
}

// gitDir is where git runs for a change to the whole repository: the main
// checkout, else the shared git directory (a bare main).
func (r gitRepoInfo) gitDir() string {
	if r.Main != "" {
		return r.Main
	}
	return r.Common
}

// repoInfo resolves dir's repository. ok is false outside a repository.
func repoInfo(ctx context.Context, rr *rootResolver, dir string) (gitRepoInfo, bool, error) {
	root, err := rr.resolve(ctx, dir)
	if errors.Is(err, errDirNotAvailable) {
		return gitRepoInfo{}, false, nil
	}
	if err != nil || !root.IsRepo || root.GitDir == "" {
		return gitRepoInfo{}, false, err
	}
	info := gitRepoInfo{Top: root.Root, GitDir: root.GitDir, Common: commonGitDir(root.GitDir), SafeDir: root.SafeDir}
	info.Linked = !sameAllowPath(info.Common, info.GitDir)
	switch {
	case !info.Linked:
		info.Main = info.Top
	case filepath.Base(info.Common) == ".git" && gitEntryLeadsTo(filepath.Dir(info.Common), info.Common):
		info.Main = filepath.Dir(info.Common)
	}
	info.Name = filepath.Base(info.Top)
	if info.Main != "" {
		info.Name = filepath.Base(info.Main)
	}
	out, _, err := rr.git.output(ctx, gitCall{root: info.Top, safeDir: info.SafeDir, limit: 4 << 10},
		"symbolic-ref", "-q", "--short", "HEAD")
	if b := strings.TrimSpace(string(out)); err == nil && validBranchName(b) {
		info.Branch = b
	}
	return info, true, nil
}

// sameFolder: a and b are one directory, whatever each is written through: a
// symlink (macOS's /var), a junction or an 8.3 name on Windows. git answers
// with the real path, a backend with the one it was given. Two names alike are
// one (sameAllowPath); any others only when both are there and the file system
// says they are the same directory. A link to another computer's share is
// never followed.
func sameFolder(a, b string) bool {
	return sameAllowPath(a, b) || checkLocalLinks(a) == nil && checkLocalLinks(b) == nil && sameFile(a, b)
}

// worktreeEntry is one work tree of `git worktree list`.
type worktreeEntry struct {
	Path     string // resolved
	Branch   string // empty when detached, bare or refused by validBranchName
	Bare     bool
	Detached bool
	Prunable bool
	// Locked: git refuses to remove it, even with --force once.
	Locked bool
	// Linked: not the main checkout (git lists that one first).
	Linked bool
}

// openable: a linked worktree on a valid branch, not bare, prunable or
// detached, which Open worktree can open by its branch.
func (e worktreeEntry) openable() bool {
	return e.Linked && e.Branch != "" && !e.Bare && !e.Prunable && !e.Detached
}

// listWorktrees lists repo's work trees through git (run in repo.Top). A
// path that does not resolve (a prunable entry whose folder is gone) or
// whose .git does not lead back to the repository is left out. A list git
// cut short is an error, never half a list. A git older than 2.36 has no
// -z: its lines are read instead (a path holding a newline then resolves
// to nothing and is left out).
func listWorktrees(ctx context.Context, git *gitRunner, repo gitRepoInfo) ([]worktreeEntry, error) {
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, limit: maxWorktreeList}
	out, truncated, err := git.output(ctx, c, "worktree", "list", "--porcelain", "-z")
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 129 {
		out, truncated, err = git.output(ctx, c, "worktree", "list", "--porcelain")
		out = bytes.ReplaceAll(out, []byte{'\n'}, []byte{0})
	}
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, errors.New("git worktree list: output too long")
	}
	var own []worktreeEntry
	for _, e := range parseWorktreeEntries(out) {
		if real, err := evalSymlinks(e.Path); err == nil && ownWorktree(real, repo.Common) {
			e.Path = filepath.Clean(real)
			own = append(own, e)
		}
	}
	return own, nil
}

// parseWorktreeEntries reads `git worktree list --porcelain -z`: NUL-ended
// lines, a record per work tree ended by an empty one, the main one first.
// Paths are as git gives them (absolute; a relative one is dropped, and so
// is one off a drive letter on Windows: see worktreeListPath).
func parseWorktreeEntries(out []byte) []worktreeEntry {
	var list []worktreeEntry
	var cur *worktreeEntry
	n := 0
	flush := func() {
		if cur != nil && worktreeListPath(cur.Path, runtime.GOOS == "windows") {
			cur.Linked = n > 0
			list = append(list, *cur)
		}
		if cur != nil {
			n++
		}
		cur = nil
	}
	for _, line := range bytes.Split(out, []byte{0}) {
		s := string(line)
		switch {
		case s == "":
			flush()
		case strings.HasPrefix(s, "worktree "):
			flush()
			cur = &worktreeEntry{Path: filepath.FromSlash(s[len("worktree "):])}
		case cur == nil:
		case strings.HasPrefix(s, "branch "):
			if b, ok := strings.CutPrefix(s[len("branch "):], "refs/heads/"); ok && validBranchName(b) {
				cur.Branch = b
			}
		case s == "bare":
			cur.Bare = true
		case s == "detached":
			cur.Detached = true
		case s == "prunable" || strings.HasPrefix(s, "prunable "):
			cur.Prunable = true
		case s == "locked" || strings.HasPrefix(s, "locked "):
			cur.Locked = true
		}
	}
	flush()
	return list
}

// worktreeListPath accepts a path git lists: absolute and, on Windows, on
// a drive letter (C:\...). A UNC path (\\host\share, \\?\, \\.\) is refused
// as validCwdForm refuses it: resolving it would open an SMB connection to
// that host with the user's NTLM hash.
func worktreeListPath(p string, windows bool) bool {
	if windows {
		return validCwdForm(p, true)
	}
	return filepath.IsAbs(p)
}

// branchSlugRe is what herdr-app turns into a "-" in a branch's folder name.
var branchSlugRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// branchSlug is a branch's folder name, herdr-app's rule: every run of
// characters other than ASCII letters, digits, '.', '_' and '-' becomes one
// '-', leading and trailing '-' trimmed. A name with nothing left, only
// dots, or a git directory's name is refused, and on Windows one that ends
// in '.' or names a device (con, nul, com1).
func branchSlug(branch string) (string, error) {
	return branchSlugFor(branch, runtime.GOOS == "windows")
}

func branchSlugFor(branch string, windows bool) (string, error) {
	s := strings.Trim(branchSlugRe.ReplaceAllString(branch, "-"), "-")
	// A folder named like a git directory would make its parent look like
	// a repository.
	if strings.Trim(s, ".") == "" || isGitDirName(s) {
		return "", errWorktreeName
	}
	// Windows drops a trailing dot (git would then list another path than
	// the one built here) and opens a device name as the device.
	if windows && (strings.HasSuffix(s, ".") || deviceName(s)) {
		return "", errWorktreeName
	}
	return s, nil
}

// worktreeBase is the folder new checkouts go under for backend: herdr-core
// uses herdr-app's own (~/.herdr/worktrees), so herdr-app finds them; tmux
// and Zellij ~/.termote/worktrees. In a container both are under the
// workspace, the bind-mounted host folder: the container's home does not
// survive `container down`.
func worktreeBase(backend string) string {
	home, _ := os.UserHomeDir()
	return worktreeBaseFor(backend, home, runningInContainer())
}

func worktreeBaseFor(backend, home string, inContainer bool) string {
	if inContainer {
		home = containerWorkspace
	}
	if home == "" {
		return ""
	}
	dir := ".termote"
	if backend == "hc" {
		dir = ".herdr"
	}
	return filepath.Join(home, dir, "worktrees")
}

// newWorktreePath is where branch's checkout of repoName goes under base:
// base/<repoName>/<branch slug>. It refuses a repo name that is not one
// clean path element, a target that exists, and one under a deny dir (as
// given or, for the part that exists, resolved).
func newWorktreePath(base, repoName, branch string, deny []string) (string, error) {
	if base == "" || !filepath.IsAbs(base) {
		return "", fmt.Errorf("worktree base %q is not absolute: %w", base, errWorktreeCreateFailed)
	}
	if repoName == "" || repoName == "." || repoName == ".." || filepath.Base(repoName) != repoName ||
		strings.ContainsAny(repoName, `/\`) || strings.IndexFunc(repoName, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("repository name %q: %w", repoName, errWorktreeCreateFailed)
	}
	slug, err := branchSlug(branch)
	if err != nil {
		return "", err
	}
	path := filepath.Join(base, repoName, slug)
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("worktree target %s exists: %w", path, errWorktreeCreateFailed)
	}
	paths := []string{path}
	if real, ok := resolveExisting(path); ok {
		paths = append(paths, real)
	}
	for _, p := range paths {
		for _, d := range deny {
			if underDir(d, p) {
				return "", fmt.Errorf("worktree target %s is denied: %w", path, errWorktreeCreateFailed)
			}
		}
	}
	return path, nil
}

// worktreeTrust is the folder below which a new checkout's path holds no
// link: in a container the workspace, since the base is inside a repository
// the user did not write (one committed as a link sends the checkout to its
// target); natively the base itself, which may be the user's own link.
func worktreeTrust(base string) string {
	if runningInContainer() {
		return containerWorkspace
	}
	return base
}

// checkWorktreeTarget refuses path, a new checkout's, when a folder between
// trust and it is a symlink, a junction or anything but a plain directory
// (makeWorktreeParent and git would follow it), and when it leads into one of
// gitDirs (the repository's own git directories): a checkout there would put
// the branch's files among the repository's config and hooks.
func checkWorktreeTarget(trust, path string, gitDirs ...string) error {
	rel, err := filepath.Rel(trust, path)
	if trust == "" || err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("worktree target %s is not under %s: %w", path, trust, errWorktreeCreateFailed)
	}
	dir := trust
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		dir = filepath.Join(dir, part)
		fi, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			break // made below as a plain folder
		}
		if err != nil || fi.Mode().Type() != fs.ModeDir || isJunction(dir) {
			return fmt.Errorf("worktree target %s: %s is not a plain folder: %w", path, dir, errWorktreeCreateFailed)
		}
	}
	paths := []string{path}
	if real, ok := resolveExisting(path); ok {
		paths = append(paths, real)
	}
	for _, d := range gitDirs {
		if d == "" {
			continue
		}
		dirs := []string{d}
		if real, err := resolveLinkedDir(d); err == nil {
			dirs = append(dirs, real)
		}
		for _, g := range dirs {
			for _, p := range paths {
				if underDir(g, p) {
					return fmt.Errorf("worktree target %s is in the git directory %s: %w", path, d, errWorktreeCreateFailed)
				}
			}
		}
	}
	return nil
}

// resolveExisting resolves the deepest folder of p that exists and joins the
// rest back on. On Windows a junction is resolved too (resolveLinkedDir):
// filepath.EvalSymlinks leaves one as it is.
func resolveExisting(p string) (string, bool) {
	rest := ""
	for dir := p; ; {
		if real, err := resolveLinkedDir(dir); err == nil {
			return filepath.Join(real, rest), true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = parent
	}
}

// addWorktree checks branch out at path, a new worktree of repo (run where
// repo.gitDir says): an existing branch as it is, else a new branch made
// from base (HEAD when empty). Filters stay off (a Git LFS repository gets
// pointer files) and so do hooks (no post-checkout). git's message is logged,
// never answered.
//
// The files are checked out in a second command run in the new worktree, not
// by worktree add: gitRunner turns off the filters the config read in its
// root lists, and a filter the repository declares for its worktrees only
// (an includeIf on gitdir:worktrees/, a config.worktree) is listed only
// there. worktree add would check out in a child git of its own.
func addWorktree(ctx context.Context, git *gitRunner, repo gitRepoInfo, path, branch, base string, exists bool) error {
	if err := makeWorktreeParent(filepath.Dir(path)); err != nil {
		log.Printf("worktree add: %v", err)
		return errWorktreeCreateFailed
	}
	args := []string{"worktree", "add", "--no-checkout", "--", path, branch}
	if !exists {
		if base == "" {
			base = "HEAD"
		}
		args = []string{"worktree", "add", "--no-checkout", "-b", branch, "--", path, base}
	}
	if _, _, err := git.output(ctx, gitCall{root: repo.gitDir(), safeDir: repo.SafeDir, noFilters: true, write: true}, args...); err != nil {
		log.Printf("worktree add %s in %s: %v", path, repo.gitDir(), err)
		return errWorktreeCreateFailed
	}
	c := gitCall{root: path, safeDir: repo.SafeDir, noFilters: true, write: true}
	if _, _, err := git.output(ctx, c, "reset", "--hard", "--no-recurse-submodules", "--quiet"); err != nil {
		log.Printf("worktree checkout %s: %v", path, err)
		// Nothing of the branch is checked out yet: the folder goes.
		if err := removeWorktree(ctx, git, repo, path); err != nil {
			log.Printf("worktree add: %s left after a failed checkout", path)
		}
		return errWorktreeCreateFailed
	}
	return nil
}

// makeWorktreeParent makes dir (a repository's folder under the worktree
// base) for the current user only: mode 0700, on Windows an owner-only ACL
// its checkouts inherit, set when dir is made (a folder that exists keeps
// its own, as with mkdir -p).
func makeWorktreeParent(dir string) error {
	if _, err := os.Lstat(dir); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := restrictWorktreeDir(dir); err != nil {
		// Not left behind with the inherited ACL: the next create would
		// take the folder as it is.
		os.Remove(dir)
		return err
	}
	return nil
}

// removeWorktree deletes the linked worktree at path, whatever it holds: the
// caller checks it first (worktreeDirty) unless the user asked for force.
// --force always, so git never runs its own status in the worktree: that
// status would run in a child git where a filter declared for the worktrees
// only is not turned off (see addWorktree). One --force still refuses a
// locked worktree. git's message is logged, never answered.
func removeWorktree(ctx context.Context, git *gitRunner, repo gitRepoInfo, path string) error {
	c := gitCall{root: repo.gitDir(), safeDir: repo.SafeDir, noFilters: true, write: true}
	if _, _, err := git.output(ctx, c, "worktree", "remove", "--force", "--", path); err != nil {
		log.Printf("worktree remove %s in %s: %v", path, repo.gitDir(), err)
		return errWorktreeFailed
	}
	return nil
}

// worktreeDirty reports whether the work tree has changes git keeps it for:
// modified, staged or untracked (not ignored) files, or a submodule
// (gitDir/modules, or a gitlink in the index), which git refuses to remove.
// status never enters a submodule: gitRunner turns off only the filters the
// repository's own config names, and a submodule's config can define more.
func worktreeDirty(ctx context.Context, git *gitRunner, repo gitRepoInfo) (bool, error) {
	return worktreeDirtyExcept(ctx, git, repo, nil)
}

// worktreeDirtyExcept is worktreeDirty with the untracked paths in links
// left out: each a symlink (a junction on Windows) the worktree setup made
// to the main checkout's own item, which the caller checked
// (heldSetupLinks). git lists such a link as untracked even when the
// repository ignores the name as a folder (node_modules/), and a remove
// loses nothing with it. Only an untracked entry that is exactly one of
// them is left out; a cut list is dirty still.
func worktreeDirtyExcept(ctx context.Context, git *gitRunner, repo gitRepoInfo, links []string) (bool, error) {
	return worktreeDirtyBut(ctx, git, repo, func(p string) bool { return slices.Contains(links, p) })
}

// worktreeDirtyBut is worktreeDirty with the untracked paths keep takes
// left out.
func worktreeDirtyBut(ctx context.Context, git *gitRunner, repo gitRepoInfo, keep func(string) bool) (bool, error) {
	if fileExists(filepath.Join(repo.GitDir, "modules")) {
		return true, nil
	}
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, heavy: true, noFilters: true, limit: worktreeIndexLimit}
	// ls-files reads the index only; a cut list counts as dirty.
	index, truncated, err := git.output(ctx, c, "ls-files", "--stage", "-z")
	if err != nil {
		return false, err
	}
	if truncated || hasGitlink(index) {
		return true, nil
	}
	// Room for the paths keep takes; a longer list counts as dirty.
	c.limit = 64 << 10
	args := append(windowsCheckoutEOL(ctx, git, c),
		"status", "--porcelain", "-z", "--untracked-files=normal", "--ignore-submodules=all")
	out, truncated, err := git.output(ctx, c, args...)
	if err != nil {
		return false, err
	}
	if truncated {
		return true, nil
	}
	// status shows a folder holding only untracked files as that folder
	// (".config/"): one keep does not take is read file by file, so a file
	// keep takes in it (.config/mise/config.toml) is left out as well.
	var dirs []string
	clean := onlyUntrackedFunc(out, func(p string) bool {
		if keep(p) {
			return true
		}
		if strings.HasSuffix(p, "/") && len(dirs) < 8 {
			dirs = append(dirs, p)
			return true
		}
		return false
	})
	if !clean {
		return true, nil
	}
	for _, d := range dirs {
		all := append(windowsCheckoutEOL(ctx, git, c),
			"status", "--porcelain", "-z", "--untracked-files=all", "--ignore-submodules=all", "--", ":(literal)"+d)
		out, truncated, err := git.output(ctx, c, all...)
		if err != nil {
			return false, err
		}
		if truncated || !onlyUntrackedFunc(out, keep) {
			return true, nil
		}
	}
	return false, nil
}

// onlyUntracked reports whether every entry of `status --porcelain -z`
// output is an untracked path ("?? <path>") in paths; true for none.
func onlyUntracked(out []byte, paths []string) bool {
	return onlyUntrackedFunc(out, func(p string) bool { return slices.Contains(paths, p) })
}

// onlyUntrackedFunc is onlyUntracked with the paths keep takes.
func onlyUntrackedFunc(out []byte, keep func(string) bool) bool {
	// Any other entry ends the check, so a rename's second path is never
	// read as one.
	for rec := range bytes.SplitSeq(out, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		path, ok := bytes.CutPrefix(rec, []byte("?? "))
		if !ok || !keep(string(path)) {
			return false
		}
	}
	return true
}

// windowsCheckoutEOL is the -c that reads a Windows checkout's line endings
// as git for Windows wrote them. gitRunner reads no system config
// (GIT_CONFIG_NOSYSTEM), where Git for Windows sets core.autocrlf=true, so a
// worktree that git made (Herdr's worktree.create, the user's own git
// worktree add) has CRLF files status would call modified. Unless the
// user's or the repository's own config sets core.autocrlf, status runs
// with it true: only a change of line endings reads as none (a file whose
// committed text has CRLF is left as it is), any other change still shows.
func windowsCheckoutEOL(ctx context.Context, git *gitRunner, c gitCall) []string {
	if !git.windows {
		return nil
	}
	c.heavy, c.noFilters, c.limit = false, false, 1<<10
	if _, _, err := git.output(ctx, c, "config", "--get", "core.autocrlf"); err == nil {
		return nil // set: the checkout followed it
	}
	return []string{"-c", "core.autocrlf=true"}
}

// worktreeIndexLimit caps the index list worktreeDirty reads (some 200k
// entries); a larger index is dirty, and only a forced remove takes it.
const worktreeIndexLimit = 16 << 20

// hasGitlink reports whether `ls-files --stage -z` output ("<mode> <oid>
// <stage>\t<path>" records) holds a gitlink (mode 160000).
func hasGitlink(out []byte) bool {
	for rec := range bytes.SplitSeq(out, []byte{0}) {
		if bytes.HasPrefix(rec, []byte("160000 ")) {
			return true
		}
	}
	return false
}
