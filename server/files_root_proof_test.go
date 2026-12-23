//go:build linux || darwin

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// countedGit is a runner whose every git command is counted; env is set for
// git itself (GIT_* never reaches it through the runner).
func countedGit(t *testing.T, env string) (g *gitRunner, count func() int) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "calls")
	g = newGitRunner()
	g.bin = writeScript(t, fmt.Sprintf("echo x >> '%s'\nexec env %s git \"$@\"", log, env))
	g.overrides = newTTLCache[repoOverrides](0)
	return g, func() int {
		b, _ := os.ReadFile(log)
		os.Remove(log)
		return strings.Count(string(b), "x")
	}
}

// provenRoots is a resolver that keeps nothing but what is proven, and keeps
// that at once.
func provenRoots(g *gitRunner) *rootResolver {
	rr := newRootResolver(g)
	rr.resolved = newTTLCache[filesRoot](0)
	rr.tops.settle, rr.settings.settle = 0, 0
	return rr
}

// tick lets the file system's clock move on, so a repository just written is
// older than the next look at it.
func tick() { time.Sleep(30 * time.Millisecond) }

func mustResolve(t *testing.T, rr *rootResolver, dir string) filesRoot {
	t.Helper()
	r, err := rr.resolve(context.Background(), dir)
	if err != nil {
		t.Fatalf("resolve(%s): %v", dir, err)
	}
	return r
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestResolveUnchangedRepoRunsNoGit(t *testing.T) {
	requireGit(t)
	requireUnixShell(t)
	repo := newTestRepo(t)
	sub := filepath.Join(repo, "deep", "sub")
	noErr(t, os.MkdirAll(sub, 0o755))
	linked := filepath.Join(filepath.Dir(repo), filepath.Base(repo)+"-linked")
	gitT(t, repo, "worktree", "add", "-q", "-b", "other", linked)
	t.Cleanup(func() { os.RemoveAll(linked) })
	writeFile(t, filepath.Join(os.Getenv("HOME"), ".gitconfig"), "[core]\n\texcludesFile = ~/ignore\n")
	tick()

	g, count := countedGit(t, "")
	rr := provenRoots(g)
	for _, dir := range []string{repo, sub, linked} {
		first := mustResolve(t, rr, dir)
		if !first.IsRepo || count() == 0 {
			t.Fatalf("%s: first = %+v, want a repo git was asked about", dir, first)
		}
		// Ordinary work in the repository keeps the answer.
		writeFile(t, filepath.Join(dir, "new.txt"), "x")
		gitT(t, dir, "add", ".")
		gitT(t, dir, "commit", "-q", "-m", "more")
		for range 3 {
			if r := mustResolve(t, rr, dir); r != first {
				t.Errorf("%s: again = %+v, want %+v", dir, r, first)
			}
		}
		if n := count(); n != 0 {
			t.Errorf("%s: %d git commands with nothing changed, want none", dir, n)
		}
	}
}

// Each change git's answer depends on: the resolver answers as one that has
// kept nothing.
func TestResolveSeesRepoChanges(t *testing.T) {
	requireGit(t)
	requireUnixShell(t)
	type fixture struct{ repo, dir, home, other string }
	config := func(f fixture) string { return filepath.Join(f.repo, ".git", "config") }
	toGitfile := func(t *testing.T, f fixture, target string) {
		noErr(t, os.Rename(filepath.Join(f.repo, ".git"), f.repo+"-meta"))
		t.Cleanup(func() { os.RemoveAll(f.repo + "-meta") })
		writeFile(t, filepath.Join(f.repo, ".git"), "gitdir: "+target+"\n")
	}
	appendTo := func(t *testing.T, path, text string) {
		b, _ := os.ReadFile(path)
		writeFile(t, path, string(b)+text)
	}
	for name, tc := range map[string]struct {
		before, change func(t *testing.T, f fixture)
		check          func(f fixture, r filesRoot) bool
	}{
		".git removed": {
			change: func(t *testing.T, f fixture) { noErr(t, os.RemoveAll(filepath.Join(f.repo, ".git"))) },
			check:  func(f fixture, r filesRoot) bool { return r == filesRoot{Root: f.dir} },
		},
		".git replaced by a gitfile to another repo": {
			change: func(t *testing.T, f fixture) { toGitfile(t, f, filepath.Join(f.other, ".git")) },
			check:  func(f fixture, r filesRoot) bool { return r.GitDir == filepath.Join(f.other, ".git") },
		},
		"gitfile rewritten, same size and mtime": {
			before: func(t *testing.T, f fixture) {
				toGitfile(t, f, f.repo+"-meta")
				gitT(t, f.repo, "clone", "-q", "--bare", f.other, f.repo+"-beta")
				t.Cleanup(func() { os.RemoveAll(f.repo + "-beta") })
				gitT(t, f.repo+"-beta", "config", "core.bare", "false")
			},
			change: func(t *testing.T, f fixture) {
				p := filepath.Join(f.repo, ".git")
				fi, err := os.Stat(p)
				noErr(t, err)
				writeFile(t, p, "gitdir: "+f.repo+"-beta\n")
				noErr(t, os.Chtimes(p, fi.ModTime(), fi.ModTime()))
			},
			check: func(f fixture, r filesRoot) bool { return r.GitDir == f.repo+"-beta" },
		},
		"link on the gitfile's path moved": {
			before: func(t *testing.T, f fixture) {
				link := filepath.Join(f.home, "link")
				noErr(t, os.Symlink(f.repo+"-meta", link))
				toGitfile(t, f, link)
			},
			change: func(t *testing.T, f fixture) {
				link := filepath.Join(f.home, "link")
				noErr(t, os.Remove(link))
				noErr(t, os.Symlink(filepath.Join(f.other, ".git"), link))
			},
			check: func(f fixture, r filesRoot) bool { return r.GitDir == filepath.Join(f.other, ".git") },
		},
		"a repo made below": {
			change: func(t *testing.T, f fixture) { gitT(t, f.dir, "init", "-q") },
			check:  func(f fixture, r filesRoot) bool { return r.IsRepo && r.Root == f.dir },
		},
		"HEAD removed": {
			change: func(t *testing.T, f fixture) { noErr(t, os.Remove(filepath.Join(f.repo, ".git", "HEAD"))) },
			check:  func(f fixture, r filesRoot) bool { return !r.IsRepo },
		},
		"objects removed": {
			change: func(t *testing.T, f fixture) { noErr(t, os.RemoveAll(filepath.Join(f.repo, ".git", "objects"))) },
			check:  func(f fixture, r filesRoot) bool { return !r.IsRepo },
		},
		"core.worktree set": {
			change: func(t *testing.T, f fixture) { appendTo(t, config(f), "[core]\n\tworktree = "+f.home+"\n") },
			check:  func(f fixture, r filesRoot) bool { return !r.IsRepo },
		},
		"include added": {
			change: func(t *testing.T, f fixture) {
				appendTo(t, config(f), "[include]\n\tpath = "+filepath.Join(f.home, "inc")+"\n")
				writeFile(t, filepath.Join(f.home, "inc"), "[core]\n\tworktree = "+f.home+"\n")
			},
			// git takes core.worktree from no include; the answer is the same.
			check: func(f fixture, r filesRoot) bool { return r.Root == f.repo && r.IsRepo },
		},
		"config broken": {
			change: func(t *testing.T, f fixture) { appendTo(t, config(f), "[core\n") },
			check:  func(f fixture, r filesRoot) bool { return !r.IsRepo },
		},
		"user config broken": {
			change: func(t *testing.T, f fixture) { writeFile(t, filepath.Join(f.home, ".gitconfig"), "[core\n") },
			check:  func(f fixture, r filesRoot) bool { return !r.IsRepo },
		},
		"core.excludesFile set to a FIFO": {
			change: func(t *testing.T, f fixture) {
				noErr(t, syscall.Mkfifo(filepath.Join(f.home, "ex"), 0o600))
				writeFile(t, filepath.Join(f.home, ".gitconfig"), "[core]\n\texcludesFile = ~/ex\n")
			},
			check: func(f fixture, r filesRoot) bool { return !r.IsRepo && r.GitDir != "" },
		},
		"a FIFO appears where core.excludesFile leads": {
			before: func(t *testing.T, f fixture) {
				writeFile(t, filepath.Join(f.home, ".gitconfig"), "[core]\n\texcludesFile = ~/ex\n")
			},
			change: func(t *testing.T, f fixture) { noErr(t, syscall.Mkfifo(filepath.Join(f.home, "ex"), 0o600)) },
			check:  func(f fixture, r filesRoot) bool { return !r.IsRepo && r.GitDir != "" },
		},
	} {
		t.Run(name, func(t *testing.T) {
			requireGit(t)
			f := fixture{repo: newTestRepo(t), other: newTestRepo(t), home: os.Getenv("HOME")}
			f.dir = filepath.Join(f.repo, "sub")
			noErr(t, os.Mkdir(f.dir, 0o755))
			if tc.before != nil {
				tc.before(t, f)
			}
			tick()
			g, count := countedGit(t, "")
			rr := provenRoots(g)
			if r := mustResolve(t, rr, f.dir); !r.IsRepo || r.Root != f.repo {
				t.Fatalf("before = %+v, want the repo", r)
			}
			count()
			mustResolve(t, rr, f.dir)
			if n := count(); n != 0 {
				t.Fatalf("%d git commands before the change: nothing was kept, so nothing is tested", n)
			}
			tc.change(t, f)
			got, want := mustResolve(t, rr, f.dir), mustResolve(t, newRootResolver(newGitRunner()), f.dir)
			if got != want || !tc.check(f, got) {
				t.Errorf("after = %+v, a new resolver says %+v", got, want)
			}
		})
	}
}

// git itself refusing the owner: allowed by the user's safe.directory, then
// no longer.
func TestResolveSeesSafeDirectoryTakenBack(t *testing.T) {
	requireGit(t)
	requireUnixShell(t)
	repo := newTestRepo(t)
	conf := filepath.Join(os.Getenv("HOME"), ".gitconfig")
	writeFile(t, conf, "[safe]\n\tdirectory = "+repo+"\n")
	tick()
	g, count := countedGit(t, "GIT_TEST_ASSUME_DIFFERENT_OWNER=1")
	rr := provenRoots(g)
	rr.ownedByServer = func(string) bool { return false }
	rr.inContainer = func() bool { return false }
	if r := mustResolve(t, rr, repo); !r.IsRepo {
		t.Fatalf("allowed = %+v, want a repo", r)
	}
	writeFile(t, conf, "[safe]\n\tdirectory = /elsewhere\n")
	if r := mustResolve(t, rr, repo); r != (filesRoot{Root: repo}) {
		t.Errorf("taken back = %+v, want a plain directory", r)
	}
	// A repo the server trusts itself is asked about every time.
	rr.ownedByServer = func(string) bool { return true }
	for range 2 {
		count()
		if r := mustResolve(t, rr, repo); r.SafeDir != repo || count() == 0 {
			t.Errorf("trusted = %+v, want safe.directory and git asked", r)
		}
	}
}

// What a proof does not cover is never kept.
func TestResolveKeepsOnlyWhatIsProven(t *testing.T) {
	requireGit(t)
	requireUnixShell(t)
	for name, setup := range map[string]func(t *testing.T, rr *rootResolver, repo string){
		"no repository": func(t *testing.T, _ *rootResolver, repo string) {
			noErr(t, os.RemoveAll(filepath.Join(repo, ".git")))
		},
		"include": func(t *testing.T, _ *rootResolver, repo string) {
			gitT(t, repo, "config", "include.path", "missing")
		},
		"includeIf in the user's config": func(t *testing.T, _ *rootResolver, _ string) {
			writeFile(t, filepath.Join(os.Getenv("HOME"), ".gitconfig"), "[IncludeIf \"gitdir:/x/\"]\n\tpath = x\n")
		},
		"core.worktree": func(t *testing.T, _ *rootResolver, repo string) {
			gitT(t, repo, "config", "core.worktree", repo)
		},
		"optional ignore file": func(t *testing.T, _ *rootResolver, repo string) {
			b, err := os.ReadFile(filepath.Join(repo, ".git", "config"))
			noErr(t, err)
			writeFile(t, filepath.Join(repo, ".git", "config"), string(b)+"[core]\n\texcludesFile = \":\"\\\n\"(opt\"ional)x\n")
		},
		".git is a link": func(t *testing.T, _ *rootResolver, repo string) {
			noErr(t, os.Rename(filepath.Join(repo, ".git"), filepath.Join(repo, "meta")))
			noErr(t, os.Symlink("meta", filepath.Join(repo, ".git")))
		},
		"another owner": func(t *testing.T, _ *rootResolver, _ string) {
			uid := proofUID
			proofUID = func() int { return uid() + 1 }
			t.Cleanup(func() { proofUID = uid })
		},
		"changed a moment ago": func(_ *testing.T, rr *rootResolver, _ string) {
			rr.tops.settle, rr.settings.settle = time.Hour, time.Hour
		},
	} {
		t.Run(name, func(t *testing.T) {
			requireGit(t)
			repo := newTestRepo(t)
			g, count := countedGit(t, "")
			rr := provenRoots(g)
			setup(t, rr, repo)
			tick()
			first := mustResolve(t, rr, repo)
			want := count()
			if again := mustResolve(t, rr, repo); again != first {
				t.Errorf("again = %+v, want %+v", again, first)
			}
			if n := count(); n != want || n == 0 {
				t.Errorf("%d git commands the second time, want %d as the first", n, want)
			}
			if len(rr.tops.entries)+len(rr.settings.entries) != 0 {
				t.Error("something was kept")
			}
		})
	}
}

func TestProvenCacheLimits(t *testing.T) {
	requireGit(t)
	repo := newTestRepo(t)
	tick()
	c := newProvenCache[int]()
	c.settle = 0
	now := time.Now()
	c.now = func() time.Time { return now }
	loads := 0
	load := func() (int, error) { loads++; return loads, nil }
	fits := func(int, rootProof) bool { return true }
	ask := func(dir string) int {
		v, err := c.do(dir, load, fits)
		noErr(t, err)
		return v
	}
	if ask(repo) != 1 || ask(repo) != 1 {
		t.Error("an unchanged repo was asked about twice")
	}
	now = now.Add(provenMaxAge)
	if ask(repo) != 2 {
		t.Error("an answer outlived provenMaxAge")
	}
	// An answer about another repository than the proof's is not kept.
	c.drop(repo)
	fits = func(int, rootProof) bool { return false }
	if ask(repo) == ask(repo) {
		t.Error("an answer the proof is not about was kept")
	}
	// Nor one given while the files changed.
	fits = func(int, rootProof) bool { return true }
	load = func() (int, error) {
		loads++
		writeFile(t, filepath.Join(repo, ".git", "config.worktree"), strings.Repeat("\n", loads))
		return loads, nil
	}
	if ask(repo) == ask(repo) {
		t.Error("an answer given during a change was kept")
	}
	for i := range provenMax + 10 {
		c.entries[fmt.Sprint(i)] = provenEntry[int]{}
	}
	load = func() (int, error) { return 0, nil }
	tick()
	now = time.Now()
	ask(repo)
	if n := len(c.entries); n != 1 {
		t.Errorf("%d entries after a full cache, want 1", n)
	}
}

func TestProvenCacheConcurrent(t *testing.T) {
	requireGit(t)
	repos := []string{newTestRepo(t), newTestRepo(t)}
	tick()
	rr := provenRoots(newGitRunner())
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			repo := repos[i%2]
			for range 5 {
				top, gitDir, err := rr.toplevel(context.Background(), repo, "")
				if err != nil || top != repo || gitDir != filepath.Join(repo, ".git") {
					t.Errorf("toplevel(%s) = %q, %q, %v", repo, top, gitDir, err)
				}
			}
		}()
	}
	wg.Wait()
}

// Something moved away and back while git ran leaves the files as they were:
// git may have answered about the other one, so nothing is kept.
func TestProvenCacheSeesSwapAndBack(t *testing.T) {
	requireGit(t)
	for name, swap := range map[string]func(t *testing.T, repo, home string){
		"git dir": func(t *testing.T, repo, _ string) {
			dir := filepath.Join(repo, ".git")
			noErr(t, os.Rename(dir, dir+"-away"))
			noErr(t, os.Rename(dir+"-away", dir))
		},
		"config link": func(t *testing.T, _, home string) {
			link := filepath.Join(home, ".gitconfig")
			for _, to := range []string{"b", "a"} {
				noErr(t, os.Remove(link))
				noErr(t, os.Symlink(to, link))
			}
		},
		"link of a config's folder": func(t *testing.T, _, home string) {
			link := filepath.Join(home, ".config")
			for _, to := range []string{"other", "dots"} {
				noErr(t, os.Remove(link))
				noErr(t, os.Symlink(to, link))
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			requireGit(t)
			repo, home := newTestRepo(t), os.Getenv("HOME")
			for _, f := range []string{"a", "b"} {
				writeFile(t, filepath.Join(home, f), "[core]\n\texcludesFile = "+f+"\n")
			}
			for _, d := range []string{"dots", "other"} {
				noErr(t, os.MkdirAll(filepath.Join(home, d, "git"), 0o755))
				writeFile(t, filepath.Join(home, d, "git", "config"), "[x]\n\ty = "+d+"\n")
			}
			noErr(t, os.Symlink("a", filepath.Join(home, ".gitconfig")))
			noErr(t, os.Symlink("dots", filepath.Join(home, ".config")))
			tick()
			c := newProvenCache[int]()
			c.settle = 0
			loads, during := 0, func() {}
			ask := func() int {
				v, err := c.do(repo, func() (int, error) { loads++; during(); return loads, nil },
					func(int, rootProof) bool { return true })
				noErr(t, err)
				return v
			}
			if ask() != ask() {
				t.Fatal("nothing is kept even without a swap")
			}
			c.drop(repo)
			during = func() { tick(); swap(t, repo, home) }
			if ask() == ask() {
				t.Error("an answer given during the swap was kept")
			}
		})
	}
}

// Files that hang (a dead network mount) hold a lookup no longer than the
// timeout, and hung looks do not pile up.
func TestProvenCacheLookThatHangs(t *testing.T) {
	c := newProvenCache[int]()
	c.timeout = 20 * time.Millisecond
	release, started := make(chan struct{}), make(chan struct{}, 100)
	c.prove = func(string) (rootProof, bool) {
		started <- struct{}{}
		<-release
		return rootProof{}, false
	}
	ask := func(dir string) {
		v, err := c.do(dir, func() (int, error) { return 7, nil }, func(int, rootProof) bool { return true })
		if v != 7 || err != nil {
			t.Errorf("%s = %d, %v, want git's answer", dir, v, err)
		}
	}
	ask("/same")
	ask("/same")
	if n := len(started); n != 1 {
		t.Errorf("%d looks at one directory that hangs, want 1", n)
	}
	for i := range proofMaxRunning + 5 {
		ask(fmt.Sprint("/", i))
	}
	if n := len(started); n != proofMaxRunning {
		t.Errorf("%d looks hang, want at most %d", n, proofMaxRunning)
	}
	close(release)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		c.mu.Lock()
		n := len(c.looking)
		c.mu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d looks still held after they returned", n)
		}
	}
}

// A FIFO with a writer that sends nothing: opening it succeeds, and a read
// would wait.
func TestReadAtMostRefusesFIFO(t *testing.T) {
	p := filepath.Join(t.TempDir(), "fifo")
	noErr(t, syscall.Mkfifo(p, 0o600))
	w, err := os.OpenFile(p, os.O_RDWR, 0)
	noErr(t, err)
	defer w.Close()
	done := make(chan error, 1)
	go func() { _, err := readAtMost(p, 10); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a FIFO was read")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reading a FIFO did not return")
	}
}
