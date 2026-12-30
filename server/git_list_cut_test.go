package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// longConfigSection is a config section whose keys, listed by name, take
// about 1 KiB each.
func longConfigSection(section string, keys int) string {
	return fmt.Sprintf("[%s %q]\n", section, strings.Repeat("a", 1000)) + strings.Repeat("\tk\n", keys)
}

const (
	keysPastLimit   = 1300 // more than the 1 MiB read of a config list
	keysWithinLimit = 900
)

// appendConfig adds text to the end of repo's own config.
func appendConfig(t *testing.T, repo, text string) {
	t.Helper()
	p := filepath.Join(repo, ".git", "config")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, p, string(b)+text)
}

// markedFilterRepo is a repository with a changed file whose clean filter,
// defined after a section of so many keys, would make the file marker.
func markedFilterRepo(t *testing.T, keys int) (repo, marker string) {
	t.Helper()
	requireGit(t)
	requireUnixShell(t)
	repo = newTestRepo(t)
	marker = filepath.Join(t.TempDir(), "ran")
	prog := writeScript(t, "touch '"+marker+"'; cat")
	writeFile(t, filepath.Join(repo, ".gitattributes"), "*.txt filter=late\n")
	appendConfig(t, repo, longConfigSection("filter", keys)+"[filter \"late\"]\n\tclean = "+prog+"\n")
	writeFile(t, filepath.Join(repo, "a.txt"), "two\n")
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(repo, "a.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	return repo, marker
}

func ranFile(marker string) bool {
	_, err := os.Stat(marker)
	return err == nil
}

// A list of filters and hooks too long to read whole refuses the command;
// one within the limit turns its last filter off as any other.
func TestGitRunnerRefusesAConfigListCutShort(t *testing.T) {
	for name, c := range map[string]gitCall{
		"status":     {noFilters: true},
		"background": {noFilters: true, heavy: true, noBackoff: true, tryOnly: true},
		"write":      {noFilters: true, write: true},
	} {
		t.Run(name, func(t *testing.T) {
			repo, marker := markedFilterRepo(t, keysPastLimit)
			c.root = repo
			if _, _, err := newGitRunner().output(context.Background(), c, "status", "--porcelain"); !errors.Is(err, errUnsafeRepoConfig) {
				t.Errorf("err = %v, want errUnsafeRepoConfig", err)
			}
			if ranFile(marker) {
				t.Error("the filter ran")
			}
		})
	}
	t.Run("within the limit", func(t *testing.T) {
		repo, marker := markedFilterRepo(t, keysWithinLimit)
		out, _, err := newGitRunner().output(context.Background(), gitCall{root: repo, noFilters: true}, "status", "--porcelain")
		if err != nil || !strings.Contains(string(out), "a.txt") {
			t.Errorf("status = %q, %v", out, err)
		}
		if ranFile(marker) {
			t.Error("the filter ran")
		}
	})
	t.Run("hook", func(t *testing.T) {
		requireGit(t)
		for keys, want := range map[int]error{keysPastLimit: errUnsafeRepoConfig, keysWithinLimit: nil} {
			repo := newTestRepo(t)
			appendConfig(t, repo, longConfigSection("hook", keys)+"[hook \"late\"]\n\tcommand = true\n\tevent = post-index-change\n")
			// A light command too, through the cached list.
			if _, _, err := newGitRunner().output(context.Background(), gitCall{root: repo}, "rev-parse", "HEAD"); !errors.Is(err, want) {
				t.Errorf("%d keys: err = %v, want %v", keys, err, want)
			}
		}
	})
}

// The overview's own status fails for such a repository, and says so.
func TestOverviewChangesConfigListCutShort(t *testing.T) {
	refresh := func(repo string) overviewChange {
		f := registerFilesRoutes(http.NewServeMux(), &filesFakeMux{dir: repo, files: true}, parseAllowedHosts("", false), nil)
		v, ok := newOverviewChanges().refresh(f, overviewJob{"k", "p"})
		if !ok {
			t.Fatal("no git slot")
		}
		return v
	}
	repo, marker := markedFilterRepo(t, keysPastLimit)
	if v := refresh(repo); !v.failed || v.status || ranFile(marker) {
		t.Errorf("cut list = %+v, filter ran: %v", v, ranFile(marker))
	}
	repo, marker = markedFilterRepo(t, keysWithinLimit)
	if v := refresh(repo); v.failed || !v.status || v.changed == 0 || ranFile(marker) {
		t.Errorf("whole list = %+v, filter ran: %v", v, ranFile(marker))
	}
}

func TestBaseFetchConfigListCutShort(t *testing.T) {
	remote, head := baseTestRemote(t)
	for name, tc := range map[string]struct {
		config string
		want   error
	}{
		"http key past the limit":   {longConfigSection("remote", keysPastLimit) + "[http]\n\tproxy = http://127.0.0.1:1\n", errBaseFetchConfig},
		"http key within the limit": {longConfigSection("remote", keysWithinLimit) + "[http]\n\tproxy = http://127.0.0.1:1\n", errBaseFetchConfig},
		"no http key":               {longConfigSection("remote", keysWithinLimit), nil},
		// The runner refuses every command there, the fetch included.
		"filters past the limit": {longConfigSection("filter", keysPastLimit), errBaseFetchFailed},
	} {
		t.Run(name, func(t *testing.T) {
			main := newTestRepo(t)
			repo := mustRepoInfo(t, newTestRoots(), main)
			appendConfig(t, main, tc.config)
			if err := testBaseFetcher(remote).fetch(context.Background(), repo, testRepo, "origin", "release"); !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			want := ""
			if tc.want == nil {
				want = head
			}
			if got := fetchedBase(t, main, "refs/remotes/origin/release"); got != want {
				t.Errorf("fetched %q, want %q", got, want)
			}
		})
	}
	// The networked commands read the filters and hooks afresh themselves.
	main := newTestRepo(t)
	appendConfig(t, main, longConfigSection("hook", keysPastLimit))
	if _, err := testBaseFetcher(remote).run(context.Background(), gitCall{root: main}, "gh-not-run", fileURL(remote), "ls-remote"); !errors.Is(err, errUnsafeRepoConfig) {
		t.Errorf("run = %v, want errUnsafeRepoConfig", err)
	}
}

// An index list too long to read whole may name a submodule in the rest:
// such a worktree is not checked, and its agent is not asked to commit.
func TestJobCheckIndexListCutShort(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("paths longer than Windows takes")
	}
	ct := newCheckTest(t, nil)
	ct.commit("a.txt")
	blob := gitOut(t, ct.wt, "rev-parse", "HEAD:a.txt")
	var in strings.Builder
	dir := strings.Repeat(strings.Repeat("d", 200)+"/", 15)
	for i := range worktreeIndexLimit/len(dir) + 1 {
		fmt.Fprintf(&in, "100644 %s\t%s%d\n", blob, dir, i)
	}
	fmt.Fprintf(&in, "160000 %s\tsub\n", strings.Repeat("1", 40))
	list := filepath.Join(t.TempDir(), "index")
	writeFile(t, list, in.String())
	f, err := os.Open(list)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cmd := exec.Command("git", "-C", ct.wt, "update-index", "--index-info")
	cmd.Stdin = f
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("update-index: %v %s", err, out)
	}
	gitIn(t, ct.wt, "commit", "-q", "-m", "many")
	ct.say("assistant", "TERMOTE-JOB: done")
	ct.rounds(2)
	ct.want("review", checkStopped, checkSubmodules)
	if ct.ran() != 0 || len(ct.sentTexts()) != 0 {
		t.Errorf("%d runs, sent %v", ct.ran(), ct.sentTexts())
	}
}

// A commit counts as on the push remote only by a ref read whole.
func TestOnRemoteRefListCutShort(t *testing.T) {
	r := newFinishRepo(t)
	head := gitOut(t, r.wt, "rev-parse", "HEAD")
	remotes := []string{"origin", "origin/fork"}
	read := func(limit int) bool {
		t.Helper()
		on, err := onRemoteRef(context.Background(), newGitRunner(), gitCall{root: r.wt, limit: int64(limit)}, head, "origin", remotes)
		if err != nil {
			t.Fatal(err)
		}
		return on
	}
	gitIn(t, r.wt, "update-ref", "refs/remotes/origin/fork/x", head)
	if read(len("refs/remotes/origin/fo")) {
		t.Error("a ref of origin/fork, cut in its name, taken for one of origin")
	}
	gitIn(t, r.wt, "update-ref", "refs/remotes/origin/done", head)
	if !read(len("refs/remotes/origin/done\nrefs/remotes/origin/fo")) {
		t.Error("a whole ref of origin before the cut is not counted")
	}
}

// A list of remotes too long to read whole names none: the rest may hold
// the remote a ref belongs to.
func TestFinishTreeRemoteListCutShort(t *testing.T) {
	for _, n := range []int{0, 70} {
		r := newFinishRepo(t)
		head := gitOut(t, r.wt, "rev-parse", "HEAD")
		var cfg strings.Builder
		for i := range n {
			fmt.Fprintf(&cfg, "[remote \"origin-%s%02d\"]\n\turl = x\n", strings.Repeat("a", 1000), i)
		}
		cfg.WriteString("[remote \"origin/fork\"]\n\turl = x\n")
		appendConfig(t, r.main, cfg.String())
		gitIn(t, r.main, "update-ref", "refs/remotes/origin/fork/x", head)
		if f := r.mustRead(t); f.onRemote {
			t.Errorf("%d more remotes: a ref of origin/fork counts as one of origin", n)
		}
	}
}
