package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// requireGit skips without git, and isolates the test from the user's own
// git config.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
}

// gitT runs git for test setup, outside the runner under test. Automatic
// maintenance is off: a commit leaves it running in the background, and it
// removes its lock from .git/objects after gitT has returned, a change of the
// repository that a test did not make.
func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "init.defaultBranch=main",
		"-c", "maintenance.auto=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// newTestRepo makes a repo with one commit.
func newTestRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "init", "-q")
	writeFile(t, filepath.Join(dir, "a.txt"), "one\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "init")
	return dir
}

// writeScript writes a shell script and runs it once, before any test
// times it: macOS checks each new executable on its first run, which can
// take longer than the short git limits the tests set. That run exits at its
// first line, so the body's side effects never happen there.
func writeScript(t *testing.T, body string) string {
	t.Helper()
	return writeScriptAt(t, filepath.Join(t.TempDir(), "s.sh"), body)
}

// writeScriptAt is writeScript at path p.
func writeScriptAt(t *testing.T, p, body string) string {
	t.Helper()
	script := "#!/bin/sh\n[ -n \"$TERMOTE_TEST_WARMUP\" ] && exit 0\n" + body + "\n"
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	warm := exec.Command(p)
	warm.Env = append(os.Environ(), "TERMOTE_TEST_WARMUP=1")
	if out, err := warm.CombinedOutput(); err != nil {
		t.Fatalf("warm up %s: %v %s", p, err, out)
	}
	return p
}

func requireUnixShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts")
	}
}

func TestParseRepoOverrides(t *testing.T) {
	got, err := parseRepoOverrides([]byte("filter.lfs.clean\x00filter.lfs.smudge\x00filter.Evil.x.process\x00filter.noname\x00core.x\x00" +
		"hook.lint.command\x00hook.lint.event\x00hook.My.Hook.event\x00hook.jobs\x00Hook.Up.command\x00hooks.x.y\x00hook..command\x00"))
	if err != nil || !slices.Equal(got.filters, []string{"lfs", "Evil.x"}) || !slices.Equal(got.hooks, []string{"lint", "My.Hook", "Up", ""}) {
		t.Fatalf("overrides = %+v, %v", got, err)
	}
	for _, key := range []string{"filter.a=b.clean", "hook.a=b.command", "hook.a\nb.event"} {
		if _, err := parseRepoOverrides([]byte(key + "\x00")); !errors.Is(err, errUnsafeRepoConfig) {
			t.Errorf("%q: %v", key, err)
		}
	}
	if got, err := parseRepoOverrides(nil); err != nil || len(got.filters)+len(got.hooks) != 0 {
		t.Errorf("empty = %+v, %v", got, err)
	}
}

func TestGitArgvOverrides(t *testing.T) {
	g := newGitRunner()
	g.windows = true
	hooks := filepath.Join(t.TempDir(), "no-hooks")
	argv := g.argv(gitCall{root: "/r", safeDir: "/r"}, repoOverrides{filters: []string{"Evil.x"}, hooks: []string{"My.Hook"}}, hooks, []string{"status"})
	joined := strings.Join(argv, " ")
	for _, want := range []string{"-C /r --no-pager", "core.fsmonitor=false", "protocol.allow=never", "safe.directory=/r",
		"core.hooksPath=" + hooks, "diff.autoRefreshIndex=false", "mailmap.file= ", "mailmap.blob= ", "core.excludesFile= ", "core.attributesFile= ",
		"core.symlinks=false", "core.protectNTFS=true",
		"hook.My.Hook.enabled=false",
		"filter.Evil.x.clean=", "filter.Evil.x.smudge=", "filter.Evil.x.process=", "filter.Evil.x.required=false"} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv %q lacks %q", joined, want)
		}
	}
	if argv[len(argv)-1] != "status" {
		t.Errorf("args must come last: %q", argv)
	}
	g.windows = false
	if joined := strings.Join(g.argv(gitCall{root: "/r"}, repoOverrides{}, hooks, nil), " "); strings.Contains(joined, "excludesFile") || strings.Contains(joined, "core.symlinks") {
		t.Errorf("off Windows the user's global excludes are kept: %q", joined)
	}
}

// git resolves a relative core.hooksPath against the worktree, so the
// directory hooks are looked up in must be absolute on every OS (Windows'
// null device, NUL, is relative), real and empty.
func TestNoHooksDir(t *testing.T) {
	base := t.TempDir()
	made, err := makeNoHooksDir(filepath.Join(base, "a", "no-hooks"))
	if err != nil {
		t.Fatalf("makeNoHooksDir: %v", err)
	}
	if fi, err := os.Stat(made); err != nil || !fi.IsDir() {
		t.Fatalf("not made: %v", err)
	} else if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		t.Errorf("mode = %v, want 0700", fi.Mode().Perm())
	}
	if _, err := makeNoHooksDir(made); err != nil {
		t.Errorf("an existing empty dir must do: %v", err)
	}
	if _, err := makeNoHooksDir(os.DevNull); err == nil {
		t.Errorf("%q must be refused", os.DevNull)
	}
	if _, err := makeNoHooksDir("no-hooks"); err == nil {
		t.Error("a relative dir must be refused")
	}
	writeFile(t, filepath.Join(made, "post-index-change"), "#!/bin/sh\n")
	if _, err := makeNoHooksDir(made); err == nil {
		t.Error("a dir holding a hook must be refused")
	}
	file := filepath.Join(base, "file")
	writeFile(t, file, "x")
	if _, err := makeNoHooksDir(file); err == nil {
		t.Error("a file must be refused")
	}
}

// Without its empty hooks dir the runner runs no git at all.
func TestGitRunnerNeedsNoHooksDir(t *testing.T) {
	requireGit(t)
	repo := newTestRepo(t)
	saved := noHooksDir
	t.Cleanup(func() { noHooksDir = saved })
	noHooksDir = func() (string, error) { return "", errors.New("no cache dir") }
	_, _, err := newGitRunner().output(context.Background(), gitCall{root: repo, safeDir: repo}, "status")
	if !errors.Is(err, errNoHooksDir) {
		t.Fatalf("err = %v, want errNoHooksDir", err)
	}
	if !gitDirProbe(newGitRunner())(repo) {
		t.Error("the allow-path probe must count it as a git dir, refused")
	}
	// Files still browses the folder, as with no git at all.
	if r, err := newRootResolver(newGitRunner()).resolve(t.Context(), repo); err != nil || r.IsRepo {
		t.Errorf("resolve = %+v, %v; want a plain directory", r, err)
	}
}

// A repository shipping NUL/post-index-change: with core.hooksPath=NUL, the
// value Windows' null device gave, git runs it; through the runner it does
// not run.
func TestGitRunnerRunsNoRepoHookDir(t *testing.T) {
	requireGit(t)
	requireUnixShell(t)
	repo := newTestRepo(t)
	marker := filepath.Join(t.TempDir(), "ran")
	writeFile(t, filepath.Join(repo, "NUL", "post-index-change"), "#!/bin/sh\ntouch '"+marker+"'\n")
	if err := os.Chmod(filepath.Join(repo, "NUL", "post-index-change"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "a.txt"), "control\n")
	gitT(t, repo, "-c", "core.hooksPath=NUL", "add", "a.txt")
	if _, err := os.Stat(marker); err != nil {
		t.Skipf("this git does not run a relative hooksPath's hook: %v", err)
	}
	os.Remove(marker)

	writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
	g := newGitRunner()
	c := gitCall{root: repo, safeDir: repo, write: true}
	if _, _, err := g.output(context.Background(), c, "add", "b.txt"); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the repository's NUL/post-index-change ran")
	}
}

// A git that runs hooks defined in config (2.54 and later) runs them whatever
// core.hooksPath says; one that does not ignores hook.<name>.enabled. Either
// way, an index write through the runner runs no hook and still works.
func TestGitRunnerTurnsOffConfigHooks(t *testing.T) {
	requireGit(t)
	requireUnixShell(t)
	repo := newTestRepo(t)
	marker := filepath.Join(t.TempDir(), "ran")
	inc := filepath.Join(t.TempDir(), "inc")
	// An empty name is a hook too.
	writeFile(t, inc, "[hook \"Inc.x\"]\n\tevent = post-index-change\n\tcommand = touch "+marker+"\n"+
		"[hook \"\"]\n\tevent = post-index-change\n\tcommand = touch "+marker+"\n")
	gitT(t, repo, "config", "include.path", inc)
	gitT(t, repo, "config", "hook.evil.event", "post-index-change")
	gitT(t, repo, "config", "hook.evil.command", "touch "+marker)
	gitT(t, repo, "config", "hook.evil.enabled", "true")

	// Without the runner: does this git run hooks from config at all?
	writeFile(t, filepath.Join(repo, "a.txt"), "control\n")
	gitT(t, repo, "-c", "core.hooksPath="+os.DevNull, "add", "a.txt")
	_, err := os.Stat(marker)
	supported := err == nil
	os.Remove(marker)
	t.Logf("git runs hooks defined in config: %v", supported)

	writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
	g := newGitRunner()
	if _, _, err := g.output(context.Background(), gitCall{root: repo, write: true}, "add", "--", ":(literal)b.txt"); err != nil {
		t.Fatalf("add: %v", err)
	}
	if !strings.Contains(gitT(t, repo, "ls-files", "--stage", "b.txt"), "b.txt") {
		t.Error("add through the runner did not stage the file")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a hook defined in the repo config ran")
	}
}

// What the runner passes for each hook, on a fake git that lists one: the
// override reaches every command, a light one included.
func TestGitRunnerPassesHookOverrides(t *testing.T) {
	requireUnixShell(t)
	log := filepath.Join(t.TempDir(), "argv")
	g := newGitRunner()
	g.bin = writeScript(t, `echo "$*" >>`+log+`
case "$*" in *"config -z --name-only"*) printf 'hook.evil.command\0hook.evil.event\0' ;; esac`)
	if _, _, err := g.output(context.Background(), gitCall{root: t.TempDir()}, "rev-parse", "--show-toplevel"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], "-c hook.evil.enabled=false") || !strings.HasSuffix(lines[1], "rev-parse --show-toplevel") {
		t.Errorf("git calls = %q", lines)
	}
}

func TestGitRunnerFailsClosedOnUnsafeHookName(t *testing.T) {
	requireGit(t)
	repo := newTestRepo(t)
	gitT(t, repo, "config", "hook.a=b.command", "x")
	g := newGitRunner()
	// A light command too: the hook would not be turned off.
	if _, _, err := g.output(context.Background(), gitCall{root: repo}, "rev-parse", "HEAD"); !errors.Is(err, errUnsafeRepoConfig) {
		t.Errorf("err = %v, want errUnsafeRepoConfig", err)
	}
}

func TestGitEnv(t *testing.T) {
	t.Setenv("GIT_DIR", "/evil")
	t.Setenv("GIT_CONFIG_PARAMETERS", "'core.fsmonitor'='/evil'")
	t.Setenv("TERMOTE_PASS", "secret")
	t.Setenv("LANGUAGE", "vi")
	t.Setenv("KEEP_ME", "1")
	env := gitEnv()
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if k == "GIT_DIR" || k == "GIT_CONFIG_PARAMETERS" || k == "TERMOTE_PASS" || k == "LANGUAGE" {
			t.Errorf("env keeps %s", kv)
		}
	}
	for _, want := range []string{"KEEP_ME=1", "LC_ALL=C", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="} {
		if !slices.Contains(env, want) {
			t.Errorf("env lacks %s", want)
		}
	}
}

func TestDubiousRepo(t *testing.T) {
	msg := "fatal: detected dubious ownership in repository at '/srv/my repo'\nTo add an exception for this directory, call:\n"
	if p, ok := dubiousRepo(msg); !ok || p != filepath.Clean("/srv/my repo") {
		t.Errorf("dubiousRepo = %q, %v", p, ok)
	}
	if p, ok := dubiousRepo("fatal: detected dubious ownership in repository at '/x'"); !ok || p != filepath.Clean("/x") {
		t.Errorf("without newline = %q, %v", p, ok)
	}
	for _, s := range []string{"fatal: not a git repository", "dubious ownership in repository at '"} {
		if _, ok := dubiousRepo(s); ok {
			t.Errorf("dubiousRepo(%q) matched", s)
		}
	}
}

func TestRootFromToplevel(t *testing.T) {
	if r := rootFromToplevel("/d", "", "", ""); r != (filesRoot{Root: "/d"}) {
		t.Errorf("empty toplevel = %+v", r)
	}
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(top, "sub")
	os.MkdirAll(sub, 0o755)
	// An absolute path on every OS (git gives one with a drive on Windows),
	// written into the gitfile with '/' as git does.
	gitDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// core.worktree naming a directory with no .git (even /): the pane's
	// directory itself, not a tree over the toplevel.
	if r := rootFromToplevel(sub, top, gitDir, "/s"); r != (filesRoot{Root: sub}) {
		t.Errorf("toplevel without .git = %+v", r)
	}
	writeFile(t, filepath.Join(top, ".git"), "gitdir: "+filepath.ToSlash(gitDir)+"\n")
	if r := rootFromToplevel(sub, top, gitDir, "/s"); r != (filesRoot{Root: top, IsRepo: true, SafeDir: "/s", GitDir: gitDir}) {
		t.Errorf("toplevel = %+v", r)
	}
	// A gitfile naming another git dir is not this repo's.
	if r := rootFromToplevel(sub, top, filepath.Join(gitDir, "other"), "/s"); r != (filesRoot{Root: sub}) {
		t.Errorf("gitfile of another repo = %+v", r)
	}
	// A toplevel the pane's directory is not under.
	elsewhere := filepath.Join(gitDir, "elsewhere")
	if r := rootFromToplevel(elsewhere, top, gitDir, ""); r != (filesRoot{Root: elsewhere}) {
		t.Errorf("toplevel not above dir = %+v", r)
	}
}

// core.worktree naming a parent that holds another repo (a home directory
// under dotfiles): its .git is not this repo's, so the pane's directory
// stays the root.
func TestRootResolverWorktreeInAnotherRepo(t *testing.T) {
	requireGit(t)
	home := newTestRepo(t)
	inner := filepath.Join(home, "proj")
	os.MkdirAll(inner, 0o755)
	gitT(t, inner, "init", "-q")
	gitT(t, inner, "config", "core.worktree", home)
	rr := newRootResolver(newGitRunner())
	if r, err := rr.resolve(t.Context(), inner); err != nil || r != (filesRoot{Root: inner}) {
		t.Errorf("core.worktree=%s resolves to %+v, %v", home, r, err)
	}
	// The parent repo itself still resolves as one.
	if r, err := rr.resolve(t.Context(), home); err != nil || !r.IsRepo || r.Root != home {
		t.Errorf("parent repo = %+v, %v", r, err)
	}
}

// A linked worktree (.git is a gitfile into the main repo) is a repo.
func TestRootResolverLinkedWorktree(t *testing.T) {
	requireGit(t)
	repo := newTestRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, repo, "worktree", "add", "-q", wt)
	wt, _ = filepath.EvalSymlinks(wt)
	rr := newRootResolver(newGitRunner())
	if r, err := rr.resolve(t.Context(), wt); err != nil || !r.IsRepo || r.Root != wt {
		t.Errorf("linked worktree = %+v, %v", r, err)
	}
}

// A repo whose core.worktree is / browses as the pane's own directory, so
// the Files view does not cover the whole file system.
func TestRootResolverWorktreeElsewhere(t *testing.T) {
	requireGit(t)
	repo := newTestRepo(t)
	gitT(t, repo, "config", "core.worktree", "/")
	rr := newRootResolver(newGitRunner())
	if r, err := rr.resolve(t.Context(), repo); err != nil || r != (filesRoot{Root: repo}) {
		t.Errorf("core.worktree=/ resolves to %+v, %v", r, err)
	}
}

func TestTrustRepo(t *testing.T) {
	rr := newRootResolver(newGitRunner())
	owned, container := false, false
	rr.ownedByServer = func(string) bool { return owned }
	rr.inContainer = func() bool { return container }
	if rr.trustRepo("/workspace/a") {
		t.Error("trusted outside a container without ownership")
	}
	owned = true
	if !rr.trustRepo("/anywhere") {
		t.Error("owned repo not trusted")
	}
	owned, container = false, true
	for path, want := range map[string]bool{"/workspace/a": true, "/workspace": true, "/home/x": false, "/workspace/../etc": false} {
		if got := rr.trustRepo(path); got != want {
			t.Errorf("trustRepo(%q) in container = %v, want %v", path, got, want)
		}
	}
}

func TestRunningInContainerAndOwnership(t *testing.T) {
	// Only checks that they answer; the results depend on the machine.
	runningInContainer()
	if runtime.GOOS != "windows" && !ownedByServer(t.TempDir()) {
		t.Error("a temp dir the test created is not owned by it")
	}
	if ownedByServer(filepath.Join(t.TempDir(), "missing")) {
		t.Error("missing path reported as owned")
	}
}

func TestResolveFilesRoot(t *testing.T) {
	requireGit(t)
	ctx := context.Background()
	repo := newTestRepo(t)
	sub := filepath.Join(repo, "deep", "sub")
	os.MkdirAll(sub, 0o755)
	rr := newRootResolver(newGitRunner())

	if r, err := rr.resolve(ctx, sub); err != nil || r != (filesRoot{Root: repo, IsRepo: true, GitDir: filepath.Join(repo, "."+"git")}) {
		t.Errorf("subdir of repo = %+v, %v", r, err)
	}
	plain, _ := filepath.EvalSymlinks(t.TempDir())
	if r, err := rr.resolve(ctx, plain); err != nil || r != (filesRoot{Root: plain}) {
		t.Errorf("plain dir = %+v, %v", r, err)
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(sub, link); err != nil {
			t.Fatal(err)
		}
		if r, err := rr.resolve(ctx, link); err != nil || r.Root != repo || !r.IsRepo {
			t.Errorf("symlinked cwd = %+v, %v", r, err)
		}
	}
	for _, bad := range []string{filepath.Join(plain, "gone"), filepath.Join(repo, "a.txt")} {
		if _, err := rr.resolve(ctx, bad); !errors.Is(err, errDirNotAvailable) {
			t.Errorf("resolve(%q) = %v, want directory not available", bad, err)
		}
	}
	// A caller that leaves does not turn the shared answer into "not a repo".
	gone, cancel := context.WithCancel(ctx)
	cancel()
	fresh := newRootResolver(newGitRunner())
	if r, err := fresh.resolve(gone, sub); err != nil || !r.IsRepo {
		t.Errorf("canceled caller = %+v, %v", r, err)
	}
	// No git: browsed as a plain directory.
	nogit := newRootResolver(&gitRunner{bin: "termote-no-such-git", timeout: time.Second,
		sem: make(chan struct{}, 1), overrides: newTTLCache[repoOverrides](0), failedAt: map[string]time.Time{}})
	if r, err := nogit.resolve(ctx, sub); err != nil || r != (filesRoot{Root: sub}) {
		t.Errorf("without git = %+v, %v", r, err)
	}
}

// A fake git that refuses the repo for its owner unless safe.directory is
// passed, as git does for a repo owned by another user.
func TestResolveFilesRootDubiousOwnership(t *testing.T) {
	requireUnixShell(t)
	ctx := context.Background()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	fake := writeScript(t, fmt.Sprintf(`case "$*" in
*safe.directory=%[1]s*) printf '%%s\n' %[1]s %[1]s/meta ;;
*) echo "fatal: detected dubious ownership in repository at '%[1]s'" >&2; exit 128 ;;
esac`, dir))
	writeFile(t, filepath.Join(dir, "."+"git"), "gitdir: meta\n")
	g := newGitRunner()
	g.bin = fake
	rr := newRootResolver(g)
	trusted, gitDirOwned, entryOwned := false, true, true
	entry := filepath.Join(dir, "."+"git")
	rr.ownedByServer = func(p string) bool {
		switch {
		case p == entry:
			return trusted && entryOwned
		case p == dir:
			return trusted
		}
		return trusted && gitDirOwned && underDir(dir, p)
	}
	rr.inContainer = func() bool { return false }

	if r, err := rr.resolve(ctx, dir); err != nil || r != (filesRoot{Root: dir}) {
		t.Errorf("untrusted = %+v, %v, want a plain directory", r, err)
	}
	trusted = true
	rr.resolved = newTTLCache[filesRoot](0)
	if r, err := rr.resolve(ctx, dir); err != nil || r != (filesRoot{Root: dir, IsRepo: true, SafeDir: dir, GitDir: filepath.Join(dir, "meta")}) {
		t.Errorf("trusted = %+v, %v", r, err)
	}
	// The worktree is the server user's, but its git dir and gitfile are
	// another user's: git would read their config, so it is not trusted.
	gitDirOwned = false
	rr.resolved = newTTLCache[filesRoot](0)
	if r, err := rr.resolve(ctx, dir); err != nil || r != (filesRoot{Root: dir}) {
		t.Errorf("git dir of another user = %+v, %v, want a plain directory", r, err)
	}
	// Only the gitfile is another user's: refused before git runs with
	// safe.directory.
	gitDirOwned, entryOwned = true, false
	rr.resolved = newTTLCache[filesRoot](0)
	if r, err := rr.resolve(ctx, dir); err != nil || r != (filesRoot{Root: dir}) {
		t.Errorf("gitfile of another user = %+v, %v, want a plain directory", r, err)
	}
}

// A repo whose config points core.fsmonitor and a filter driver (set through
// an include, with a mixed-case dotted name) at a program: status and diff
// through the runner run neither. Without the overrides, the same status runs
// the filter, so the setup does trigger it.
func TestGitRunnerDoesNotRunRepoPrograms(t *testing.T) {
	requireGit(t)
	requireUnixShell(t)
	ctx := context.Background()
	repo := newTestRepo(t)
	writeFile(t, filepath.Join(repo, ".gitattributes"), "*.txt filter=Evil.x\n*.md filter=proc\n")
	writeFile(t, filepath.Join(repo, "b.md"), "md\n")
	gitT(t, repo, "add", ".")
	gitT(t, repo, "commit", "-q", "-m", "attrs")

	marker := filepath.Join(t.TempDir(), "ran")
	evil := writeScript(t, "touch "+marker+"; cat")
	inc := filepath.Join(t.TempDir(), "inc")
	writeFile(t, inc, "[filter \"Evil.x\"]\n\tclean = "+evil+"\n\tsmudge = "+evil+"\n\trequired = true\n")
	gitT(t, repo, "config", "include.path", inc)
	gitT(t, repo, "config", "core.fsmonitor", evil)
	gitT(t, repo, "config", "filter.proc.process", evil)
	gitT(t, repo, "config", "filter.proc.required", "true")
	// Changed content and mtime, so git must re-read (and clean) the files.
	writeFile(t, filepath.Join(repo, "a.txt"), "two\n")
	writeFile(t, filepath.Join(repo, "b.md"), "md2\n")
	later := time.Now().Add(time.Minute)
	os.Chtimes(filepath.Join(repo, "a.txt"), later, later)

	g := newGitRunner()
	c := gitCall{root: repo, noFilters: true}
	if out, _, err := g.output(ctx, c, "status", "--porcelain=v2", "-z", "--untracked-files=all"); err != nil || !strings.Contains(string(out), "a.txt") {
		t.Fatalf("status = %q, %v", out, err)
	}
	if out, _, err := g.output(ctx, c, "diff", "--no-ext-diff", "--no-textconv", "--", ":(literal)a.txt"); err != nil || !strings.Contains(string(out), "+two") {
		t.Fatalf("diff = %q, %v", out, err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a program from the repo config ran")
	}

	g.output(ctx, gitCall{root: repo}, "status", "--porcelain=v2")
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("control: the filter did not run without the overrides, so the test proves nothing")
	}
}

func TestGitRunnerFailsClosedOnUnsafeDriverName(t *testing.T) {
	requireGit(t)
	repo := newTestRepo(t)
	writeFile(t, filepath.Join(repo, ".git", "config"), "[filter \"a=b\"]\n\tclean = x\n")
	g := newGitRunner()
	if _, _, err := g.output(context.Background(), gitCall{root: repo, noFilters: true}, "status"); !errors.Is(err, errUnsafeRepoConfig) {
		t.Errorf("err = %v, want errUnsafeRepoConfig", err)
	}
	// A broken config is an error too, never a run without overrides.
	writeFile(t, filepath.Join(repo, ".git", "config"), "[broken\n")
	g = newGitRunner()
	if _, _, err := g.output(context.Background(), gitCall{root: repo, noFilters: true}, "status"); err == nil {
		t.Error("broken config: status ran")
	}
}

func TestGitRunnerTruncates(t *testing.T) {
	requireUnixShell(t)
	g := newGitRunner()
	g.bin = writeScript(t, `case "$*" in *"config -z --name-only"*) exit 1 ;; esac; yes x`)
	out, truncated, err := g.output(context.Background(), gitCall{root: t.TempDir(), limit: 100}, "status")
	if err != nil || !truncated || len(out) != 100 {
		t.Errorf("out=%d truncated=%v err=%v", len(out), truncated, err)
	}
	g.bin = writeScript(t, "echo ok")
	out, truncated, err = g.output(context.Background(), gitCall{root: t.TempDir()}, "status")
	if err != nil || truncated || string(out) != "ok\n" {
		t.Errorf("out=%q truncated=%v err=%v", out, truncated, err)
	}
	g.bin = writeScript(t, `case "$*" in *"config -z --name-only"*) exit 1 ;; esac; echo nope >&2; exit 3`)
	var ge *gitError
	if _, _, err = g.output(context.Background(), gitCall{root: t.TempDir()}, "status"); !errors.As(err, &ge) || !strings.Contains(ge.Error(), "nope") {
		t.Errorf("failing git: %v", err)
	}
}

// A timed-out git makes the root back off: the next call fails at once
// without running git.
func TestGitRunnerTimeoutBacksOff(t *testing.T) {
	requireUnixShell(t)
	root := t.TempDir()
	count := filepath.Join(t.TempDir(), "count")
	g := newGitRunner()
	// Only status is slow: the config lookup before it answers at once.
	g.bin = writeScript(t, `case "$*" in *status*) echo x >> `+count+`; sleep 5 ;; esac`)
	g.timeout = 200 * time.Millisecond
	start := time.Now()
	heavy := gitCall{root: root, heavy: true}
	if _, _, err := g.output(context.Background(), heavy, "status"); !errors.Is(err, errGitTimeout) {
		t.Fatalf("err = %v, want timeout", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("timeout took %s", d)
	}
	if _, _, err := g.output(context.Background(), heavy, "status"); !errors.Is(err, errGitTimeout) {
		t.Fatalf("second call = %v, want timeout", err)
	}
	if b, _ := os.ReadFile(count); strings.Count(string(b), "x") != 1 {
		t.Errorf("git ran %d times, want 1", strings.Count(string(b), "x"))
	}
	// A light command (rev-parse) still runs in a root that backs off.
	g.bin = writeScript(t, "echo light")
	if out, _, err := g.output(context.Background(), gitCall{root: root}, "rev-parse"); err != nil || string(out) != "light\n" {
		t.Errorf("light command while backing off = %q, %v", out, err)
	}
	g.mu.Lock()
	g.failedAt[root] = time.Now().Add(-gitFailBackoff)
	g.mu.Unlock()
	if g.backingOff(root) {
		t.Error("still backing off after gitFailBackoff")
	}
}

func TestGitRunnerSemaphore(t *testing.T) {
	g := newGitRunner()
	g.timeout = 100 * time.Millisecond
	for i := 0; i < gitMaxRunning; i++ {
		g.sem <- struct{}{}
	}
	if _, _, err := g.output(context.Background(), gitCall{root: t.TempDir(), heavy: true}, "status"); !errors.Is(err, errGitTimeout) {
		t.Errorf("full semaphore: %v, want timeout", err)
	}
	// Light commands do not wait for a slot.
	if runtime.GOOS != "windows" {
		g.bin = writeScript(t, "echo ok")
		if _, _, err := g.output(context.Background(), gitCall{root: t.TempDir()}, "rev-parse"); err != nil {
			t.Errorf("light command with a full semaphore: %v", err)
		}
	}
}

type fakePaneDirer struct {
	dir, key string
	err      error
}

func (f *fakePaneDirer) PaneDir(context.Context, string) (string, string, error) {
	return f.dir, f.key, f.err
}

// announcingPaneDirer is a backend whose pane directory can come from what
// the pane printed (psmux).
type announcingPaneDirer struct{ fakePaneDirer }

func (*announcingPaneDirer) dirFromPaneOutput() bool { return true }

// A directory a pane can announce is taken only on a drive letter or inside
// a Place: \\host\share would make the server's stat send the NTLM hash.
// Elsewhere than Windows the temp dir is on no drive letter, so it stands in
// for a UNC path that exists.
func TestPaneRootAnnouncedDirOnlyOnDriveOrPlace(t *testing.T) {
	ctx := context.Background()
	a, _ := filepath.EvalSymlinks(t.TempDir())
	rr := newRootResolver(newGitRunner())
	off := a
	if runtime.GOOS == "windows" {
		off = `\\termote-test.invalid\share`
	}
	d := &announcingPaneDirer{fakePaneDirer{dir: off, key: "%1"}}
	if _, err := rr.paneRoot(ctx, d, "0"); !errors.Is(err, errDirNotAvailable) {
		t.Fatalf("a directory off a drive letter, not a Place: err = %v", err)
	}
	if r, err := rr.paneRoot(ctx, &fakePaneDirer{dir: a, key: "%2"}, "1"); err != nil || r.Root != a {
		t.Fatalf("a backend reporting the process's directory: %+v %v", r, err)
	}
	if runtime.GOOS == "windows" {
		d.dir = a
		if r, err := rr.paneRoot(ctx, d, "0"); err != nil || r.Root != a {
			t.Fatalf("on a drive letter: %+v %v", r, err)
		}
		// Herdr reports its own process's directory, which may come from
		// what the pane printed: every backend is checked on Windows.
		if _, err := rr.paneRoot(ctx, &fakePaneDirer{dir: off, key: "%3"}, "2"); !errors.Is(err, errDirNotAvailable) {
			t.Fatalf("a UNC directory from any backend: err = %v", err)
		}
		// The \\?\ form of a drive path is a drive path.
		if _, err := rr.paneRoot(ctx, &fakePaneDirer{dir: `\\?\` + a, key: "%4"}, "3"); err != nil {
			t.Fatalf(`a drive path in the \\?\ form: %v`, err)
		}
		return
	}
	rr.placeDirs = []string{filepath.Dir(a)}
	if r, err := rr.paneRoot(ctx, d, "0"); err != nil || r.Root != a {
		t.Fatalf("inside a Place: %+v %v", r, err)
	}
}

func TestPaneRootSettles(t *testing.T) {
	requireGit(t)
	ctx := context.Background()
	a, _ := filepath.EvalSymlinks(t.TempDir())
	b, _ := filepath.EvalSymlinks(t.TempDir())
	rr := newRootResolver(newGitRunner())
	now := time.Now()
	rr.now = func() time.Time { return now }
	d := &fakePaneDirer{dir: a, key: "%1"}
	root := func() string {
		t.Helper()
		r, err := rr.paneRoot(ctx, d, "0")
		if err != nil {
			t.Fatal(err)
		}
		return r.Root
	}
	if got := root(); got != a {
		t.Fatalf("first root = %q", got)
	}
	d.dir = b // `make -C b` for a moment
	if got := root(); got != a {
		t.Errorf("one read of b moved the root to %q", got)
	}
	d.dir = a
	if got := root(); got != a {
		t.Errorf("root = %q", got)
	}
	d.dir = b
	root()
	now = now.Add(rootSettle - time.Millisecond)
	if got := root(); got != a {
		t.Errorf("b moved the root before rootSettle: %q", got)
	}
	now = now.Add(time.Millisecond)
	if got := root(); got != b {
		t.Errorf("b seen for rootSettle, root still %q", got)
	}
	// Another pane has its own state; idle state is dropped.
	if r, _ := rr.paneRoot(ctx, &fakePaneDirer{dir: a, key: "%2"}, "1"); r.Root != a {
		t.Errorf("other pane = %q", r.Root)
	}
	now = now.Add(rootStateIdle)
	rr.paneRoot(ctx, &fakePaneDirer{dir: a, key: "%3"}, "2")
	rr.mu.Lock()
	n := len(rr.panes)
	rr.mu.Unlock()
	if n != 1 {
		t.Errorf("%d pane states kept, want only the fresh one", n)
	}

	d.err = inputError("unknown pane")
	if _, err := rr.paneRoot(ctx, d, "0"); err == nil {
		t.Error("PaneDir error not returned")
	}
	d.err, d.dir = nil, filepath.Join(a, "gone")
	if _, err := rr.paneRoot(ctx, d, "0"); !errors.Is(err, errDirNotAvailable) {
		t.Errorf("gone dir: %v", err)
	}
}

// Asked for (Refresh), the root is where the pane is now, and stays so: a
// read that follows does not move it back to the root it left.
func TestPaneRootNow(t *testing.T) {
	requireGit(t)
	ctx := context.Background()
	a, _ := filepath.EvalSymlinks(t.TempDir())
	b, _ := filepath.EvalSymlinks(t.TempDir())
	rr := newRootResolver(newGitRunner())
	now := time.Now()
	rr.now = func() time.Time { return now }
	d := &fakePaneDirer{dir: a, key: "%1"}
	if r, err := rr.paneRoot(ctx, d, "0"); err != nil || r.Root != a {
		t.Fatalf("first root = %q, %v", r.Root, err)
	}
	d.dir = b
	r, err := rr.paneRootNow(ctx, d, "0")
	if err != nil || r.Root != b || r.Dir != b {
		t.Fatalf("asked root = %q dir %q, %v; want %q at once", r.Root, r.Dir, err, b)
	}
	if r, _ := rr.paneRoot(ctx, d, "0"); r.Root != b {
		t.Errorf("read after the ask = %q, want %q", r.Root, b)
	}
	// Back to a: an ordinary read waits for rootSettle again
	d.dir = a
	if r, _ := rr.paneRoot(ctx, d, "0"); r.Root != b {
		t.Errorf("one read of a moved the root to %q", r.Root)
	}
	// A pane never read before: asked or not, where it is
	if r, _ := rr.paneRootNow(ctx, &fakePaneDirer{dir: a, key: "%2"}, "1"); r.Root != a {
		t.Errorf("new pane = %q", r.Root)
	}
	d.err = inputError("unknown pane")
	if _, err := rr.paneRootNow(ctx, d, "0"); err == nil {
		t.Error("PaneDir error not returned")
	}
}

func TestHerdrPaneDir(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()
	set := func(extra map[string]any) {
		f.mu.Lock()
		f.paneExtra = extra
		f.mu.Unlock()
	}
	set(map[string]any{"cwd": "/home/u", "foreground_cwd": "/home/u/proj"})
	if dir, key, err := m.PaneDir(ctx, "wR:p3"); err != nil || dir != "/home/u/proj" || key != "wR:p3" {
		t.Errorf("PaneDir = %q, %q, %v", dir, key, err)
	}
	set(map[string]any{"cwd": "/home/u"})
	if dir, _, err := m.PaneDir(ctx, "wR:p3"); err != nil || dir != "/home/u" {
		t.Errorf("without foreground_cwd = %q, %v", dir, err)
	}
	set(nil)
	if _, _, err := m.PaneDir(ctx, "wR:p3"); !errors.Is(err, errUnsupported) {
		t.Errorf("old herdr = %v, want errUnsupported", err)
	}
	var ie inputError
	if _, _, err := m.PaneDir(ctx, "-x"); !errors.As(err, &ie) {
		t.Errorf("bad pane id: %v", err)
	}
	f.close()
	if _, _, err := m.PaneDir(ctx, "wR:p3"); err == nil {
		t.Error("herdr down: no error")
	}
}

func TestTmuxPaneDirRejectsBadIDs(t *testing.T) {
	for _, bad := range []string{"-t", "main:0", "name", ""} {
		var ie inputError
		if _, _, err := (tmuxMux{}).PaneDir(context.Background(), bad); !errors.As(err, &ie) {
			t.Errorf("PaneDir(%q) = %v", bad, err)
		}
	}
}

// A real tmux: the window's directory and pane id; an index that no longer
// exists is "unknown pane" even when a window name starts with it (tmux would
// otherwise match the name).
func TestTmuxPaneDirInRealSession(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs tmux with a private socket")
	}
	origSocket, origSession := tmuxSocket, tmuxSession
	tmuxSocket = filepath.Join(shortTempDir(t), "tmux.sock")
	tmuxSession = fmt.Sprintf("termote-panedir-%d", os.Getpid())
	t.Cleanup(func() {
		tmuxCmd(context.Background(), "kill-server").Run()
		tmuxSocket, tmuxSession = origSocket, origSession
	})
	ctx := context.Background()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	if err := tmuxCmd(ctx, "-f", "/dev/null", "new-session", "-d", "-s", tmuxSession, "-c", dir, "-n", "5-x", "exec sleep 60").Run(); err != nil {
		t.Fatal(err)
	}
	// The pane reports the server's directory until its process has started.
	var got, key string
	var err error
	waitUntil(t, "pane directory", func() bool {
		got, key, err = tmuxMux{}.PaneDir(ctx, "0")
		return got == dir
	})
	if id, pid, ok := strings.Cut(key, "@"); err != nil || got != dir || !ok || !tmuxPaneIDRe.MatchString(id) || pid == "" {
		t.Fatalf("PaneDir(0) = %q, %q, %v", got, key, err)
	}
	if _, _, err := (tmuxMux{}).PaneDir(ctx, "5"); !errors.Is(err, errUnknownPane) {
		t.Errorf("PaneDir(5) with a window named 5-x = %v, want unknown pane", err)
	}
}

// A restarted tmux server numbers its panes from %0 again: the new pane's
// root is its own directory at once, not the one the old pane with its id
// settled on (a route with the new root would answer root changed).
func TestTmuxPaneRootAfterServerRestart(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs tmux with a private socket")
	}
	origSocket, origSession := tmuxSocket, tmuxSession
	tmuxSocket = filepath.Join(shortTempDir(t), "tmux.sock")
	tmuxSession = fmt.Sprintf("termote-restart-%d", os.Getpid())
	t.Cleanup(func() {
		tmuxCmd(context.Background(), "kill-server").Run()
		tmuxSocket, tmuxSession = origSocket, origSession
	})
	ctx := context.Background()
	rr := newRootResolver(newGitRunner())
	open := func(dir string) (filesRoot, string) {
		t.Helper()
		if out, err := tmuxCmd(ctx, "-f", "/dev/null", "new-session", "-d", "-s", tmuxSession, "-c", dir, "exec sleep 60").CombinedOutput(); err != nil {
			t.Fatalf("new-session: %v %s", err, out)
		}
		var key string
		waitUntil(t, "pane directory", func() bool {
			got, k, _ := tmuxMux{}.PaneDir(ctx, "0")
			key = k
			return got == dir
		})
		root, err := rr.paneRoot(ctx, tmuxMux{}, "0")
		if err != nil {
			t.Fatal(err)
		}
		return root, key
	}
	a, _ := filepath.EvalSymlinks(t.TempDir())
	b, _ := filepath.EvalSymlinks(t.TempDir())
	rootA, keyA := open(a)
	if rootA.Root != a {
		t.Fatalf("root before restart = %q, want %q", rootA.Root, a)
	}
	if err := tmuxCmd(ctx, "kill-server").Run(); err != nil {
		t.Fatal(err)
	}
	// kill-server returns before the server has ended, and one on its way
	// out drops a new client ("server exited unexpectedly").
	waitUntil(t, "the old server gone", func() bool {
		_, err := tmuxCmd(ctx, "list-sessions").Output()
		return tmuxNoServer(err)
	})
	rootB, keyB := open(b)
	if rootB.Root != b {
		t.Errorf("root after restart = %q (keys %q, %q), want %q", rootB.Root, keyA, keyB, b)
	}
}

// A partial clone whose config re-enables a transport (protocol.<name>.allow
// wins over protocol.allow) must still fetch nothing on a git older than
// GIT_NO_LAZY_FETCH (2.44), simulated here by dropping that variable: the
// repo's ext:: remote and its core.sshCommand never run.
func TestGitLazyFetchRunsNothingWithoutNoLazyFetch(t *testing.T) {
	requireGit(t)
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in transport is a shell script")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv, clone, marker := filepath.Join(dir, "srv"), filepath.Join(dir, "clone"), filepath.Join(dir, "ran")
	script := filepath.Join(dir, "transport.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+marker+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(srv, 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, srv, "init", "-q")
	os.WriteFile(filepath.Join(srv, "a.txt"), []byte("v1\n"), 0o644)
	gitT(t, srv, "add", "a.txt")
	gitT(t, srv, "commit", "-qm", "1")
	os.WriteFile(filepath.Join(srv, "a.txt"), []byte("v2\n"), 0o644)
	gitT(t, srv, "commit", "-qam", "2")
	gitT(t, srv, "config", "uploadpack.allowFilter", "true")
	gitT(t, dir, "clone", "-q", "--filter=blob:none", "--no-checkout", "file://"+srv, clone)

	var env []string
	for _, kv := range gitEnv() {
		if !strings.HasPrefix(kv, "GIT_NO_LAZY_FETCH=") {
			env = append(env, kv)
		}
	}
	g := newGitRunner()
	for _, cfg := range [][]string{
		{"remote.origin.url", "ext::" + script, "protocol.ext.allow", "always"},
		{"remote.origin.url", "ssh://host/repo", "core.sshCommand", script, "protocol.ssh.allow", "always"},
	} {
		for i := 0; i < len(cfg); i += 2 {
			gitT(t, clone, "config", cfg[i], cfg[i+1])
		}
		cmd := exec.Command("git", g.argv(gitCall{root: clone}, repoOverrides{}, t.TempDir(), []string{"cat-file", "blob", "HEAD~1:a.txt"})...)
		cmd.Env = env
		out, _ := cmd.CombinedOutput()
		if _, err := os.Stat(marker); err == nil {
			t.Errorf("%s: the repo's transport ran (git said %q)", cfg[1], out)
			os.Remove(marker)
		}
	}
}

// The pane's directory comes with its root, and settles as the root does:
// a foreground process passing through a subdir does not move it.
func TestPaneRootDir(t *testing.T) {
	requireGit(t)
	ctx := context.Background()
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	gitInit(t, repo)
	sub := filepath.Join(repo, "a", "b")
	os.MkdirAll(sub, 0o755)
	rr := newRootResolver(newGitRunner())
	now := time.Now()
	rr.now = func() time.Time { return now }
	d := &fakePaneDirer{dir: repo, key: "%1"}
	get := func() filesRoot {
		t.Helper()
		r, err := rr.paneRoot(ctx, d, "0")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := get(); r.Root != repo || r.Dir != repo || !r.IsRepo {
		t.Fatalf("first = %+v", r)
	}
	d.dir = sub
	if r := get(); r.Root != repo || r.Dir != repo {
		t.Errorf("one read of a subdir moved the dir: %+v", r)
	}
	now = now.Add(rootSettle)
	if r := get(); r.Root != repo || r.Dir != sub {
		t.Errorf("subdir seen for rootSettle: %+v", r)
	}
}

// A git that outlasts its timeout is an error: the resolver decides no root
// from it, and does not fall back to a plain directory.
func TestResolveGitTimeoutIsAnError(t *testing.T) {
	requireUnixShell(t)
	g := newGitRunner()
	g.bin = writeScript(t, "sleep 5")
	g.timeout = 200 * time.Millisecond
	rr := newRootResolver(g)
	if _, err := rr.resolve(context.Background(), t.TempDir()); !errors.Is(err, errGitTimeout) {
		t.Errorf("err = %v, want timeout", err)
	}
}

// A .git file that is not a "gitdir:" line does not lead to the git dir.
func TestGitEntryLeadsToNotAGitfile(t *testing.T) {
	top := t.TempDir()
	gitDir := filepath.Join(top, ".git")
	writeFile(t, gitDir, "not a gitfile\n")
	if gitEntryLeadsTo(top, gitDir) {
		t.Error("a .git file without gitdir: leads to the git dir")
	}
}

// A pane moving between dirs of a new repo still moves the root once the
// repo has been seen for rootSettle: the directory settles apart.
func TestPaneRootSettlesAcrossSubdirs(t *testing.T) {
	requireGit(t)
	ctx := context.Background()
	a, _ := filepath.EvalSymlinks(t.TempDir())
	b, _ := filepath.EvalSymlinks(t.TempDir())
	gitInit(t, b)
	sub := filepath.Join(b, "sub")
	os.MkdirAll(sub, 0o755)
	rr := newRootResolver(newGitRunner())
	now := time.Now()
	rr.now = func() time.Time { return now }
	d := &fakePaneDirer{dir: a, key: "%1"}
	rr.paneRoot(ctx, d, "0")
	var r filesRoot
	for i := range 6 {
		d.dir = []string{b, sub}[i%2]
		r, _ = rr.paneRoot(ctx, d, "0")
		now = now.Add(rootSettle * 3 / 4)
	}
	if r.Root != b {
		t.Errorf("root still %q after moving within the new repo", r.Root)
	}
}

// resolveTried reports whether resolve looked dir up (stat, git) rather than
// refusing it first.
func resolveTried(rr *rootResolver, dir string) bool {
	rr.resolved.mu.Lock()
	defer rr.resolved.mu.Unlock()
	_, ok := rr.resolved.entries[dir]
	return ok
}

// On Windows a directory off a drive letter is refused before anything
// opens it, wherever it comes from, unless it is in a Place.
func TestRefusesDirOffDrive(t *testing.T) {
	rr := newTestRoots()
	rr.placeDirs = []string{"//nas/share"}
	for _, c := range []struct {
		dir     string
		refused bool
	}{
		{`\\host\share`, true},
		{`\\host\share\repo`, true},
		{`\\?\UNC\host\share\repo`, true},
		{`\\.\pipe\x`, true},
		{`\\?\GLOBALROOT\Device\Mup\host\share`, true},
		{`C:relative`, true},
		{`C:\Users\me\repo`, false},
		{`c:/Users/me/repo`, false},
		{`\\?\C:\Users\me\repo`, false},
		{"//nas/share", false},
		{"//nas/share/repo", false},
		{"//other/share/repo", true},
	} {
		if got := rr.refusesDir(c.dir, true); got != c.refused {
			t.Errorf("refusesDir(%q, windows) = %v, want %v", c.dir, got, c.refused)
		}
		if rr.refusesDir(c.dir, false) {
			t.Errorf("refusesDir(%q) refused off Windows", c.dir)
		}
	}
}

// resolve refuses such a directory itself, so a caller other than the Files
// routes (worktrees, nesting by git, herdr-core) never opens it. Elsewhere
// than Windows the temp dir is on no drive letter, so it stands in for a UNC
// path that exists.
func TestResolveRefusesDirOffDrive(t *testing.T) {
	ctx := context.Background()
	a := tempDirReal(t)
	rr := newTestRoots()
	rr.windows = true
	off := a
	if runtime.GOOS == "windows" {
		off = `\\termote-test.invalid\share`
	}
	if _, err := rr.resolve(ctx, off); !errors.Is(err, errDirNotAvailable) {
		t.Fatalf("resolve(%s) err = %v", off, err)
	}
	if resolveTried(rr, off) {
		t.Fatalf("%s was looked up before being refused", off)
	}
	if _, ok, err := repoInfo(ctx, rr, off); ok || err != nil {
		t.Fatalf("repoInfo(%s) = %v %v", off, ok, err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	rr.placeDirs = []string{filepath.Dir(a)}
	if r, err := rr.resolve(ctx, a); err != nil || r.Root != a {
		t.Fatalf("inside a Place: %+v %v", r, err)
	}
	rr.placeDirs, rr.windows = nil, false
	if r, err := rr.resolve(ctx, a); err != nil || r.Root != a {
		t.Fatalf("off Windows: %+v %v", r, err)
	}
}

// herdr-core's repository tops go through the same refusal.
func TestHcTopRefusesDirOffDrive(t *testing.T) {
	a := tempDirReal(t)
	rr := newTestRoots()
	rr.windows = true
	off := a
	if runtime.GOOS == "windows" {
		off = `\\termote-test.invalid\share`
	}
	m := &hcMux{roots: rr, tops: map[string]string{}, topBusy: map[string]bool{off: true}}
	m.resolveTop(off)
	if top, ok := m.tops[off]; !ok || top != "" {
		t.Fatalf("top of %s = %q %v", off, top, ok)
	}
	if resolveTried(rr, off) {
		t.Fatalf("%s was looked up before being refused", off)
	}
}
