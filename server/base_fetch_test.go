package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

// baseTestRemote is a repository standing for GitHub: a commit on branch
// release, returned with its id.
func baseTestRemote(t *testing.T) (string, string) {
	t.Helper()
	remote := newTestRepo(t)
	gitT(t, remote, "checkout", "-q", "-b", "release")
	writeFile(t, filepath.Join(remote, "base.txt"), "base\n")
	gitT(t, remote, "add", ".")
	gitT(t, remote, "commit", "-q", "-m", "base")
	head := strings.TrimSpace(gitT(t, remote, "rev-parse", "HEAD"))
	return remote, head
}

func fileURL(dir string) string {
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

// testBaseFetcher fetches from a local repository over file://.
func testBaseFetcher(remote string) *baseFetcher {
	f := newBaseFetcher(newGitRunner(), func() string { return "gh-not-run" })
	f.protocol = "file"
	f.url = func(ghRepo) string { return fileURL(remote) }
	return f
}

// fetchedBase is the commit ref names in the repository at dir, "" for none.
func fetchedBase(t *testing.T, dir, ref string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func TestBaseFetch(t *testing.T) {
	remote, head := baseTestRemote(t)
	main := newTestRepo(t)
	repo := mustRepoInfo(t, newTestRoots(), main)
	f := testBaseFetcher(remote)
	ctx := context.Background()
	if err := f.fetch(ctx, repo, testRepo, "upstream", "release"); err != nil {
		t.Fatal(err)
	}
	if got := fetchedBase(t, main, "refs/remotes/upstream/release"); got != head {
		t.Errorf("fetched %q, want %s", got, head)
	}
	// No tag, no FETCH_HEAD, nothing checked out.
	if _, err := os.Stat(filepath.Join(main, ".git", "FETCH_HEAD")); err == nil {
		t.Error("FETCH_HEAD written")
	}
	if _, err := os.Stat(filepath.Join(main, "base.txt")); err == nil {
		t.Error("the base was checked out")
	}
	// A force-push (the branch no descendant of the one before) fetches too.
	gitT(t, remote, "reset", "-q", "--hard", "HEAD~1")
	gitT(t, remote, "commit", "-q", "--allow-empty", "-m", "rewritten")
	newHead := strings.TrimSpace(gitT(t, remote, "rev-parse", "HEAD"))
	if err := f.fetch(ctx, repo, testRepo, "upstream", "release"); err != nil {
		t.Errorf("force-pushed: %v", err)
	}
	if got := fetchedBase(t, main, "refs/remotes/upstream/release"); got != newHead {
		t.Errorf("fetched %q after the force-push, want %s", got, newHead)
	}
	// Bad input fetches nothing.
	for _, in := range [][2]string{{"-o", "release"}, {"upstream", "-x"}, {"upstream", "a..b"}, {"", "release"}} {
		if err := f.fetch(ctx, repo, testRepo, in[0], in[1]); !errors.Is(err, errBaseFetchFailed) {
			t.Errorf("%q: %v", in, err)
		}
	}
	// No such branch on the remote.
	if err := f.fetch(ctx, repo, testRepo, "upstream", "nowhere"); !errors.Is(err, errBaseFetchFailed) {
		t.Errorf("no such branch: %v", err)
	}
}

func TestBaseFetchNoGh(t *testing.T) {
	remote, _ := baseTestRemote(t)
	repo := mustRepoInfo(t, newTestRoots(), newTestRepo(t))
	f := testBaseFetcher(remote)
	for _, gh := range []string{"", "it's"} {
		f.ghPath = func() string { return gh }
		if err := f.fetch(context.Background(), repo, testRepo, "origin", "release"); !errors.Is(err, errGhMissing) {
			t.Errorf("gh %q: %v", gh, err)
		}
	}
	if p := ghPathOf(nil)(); p != "" {
		t.Errorf("no runner: %q", p)
	}
}

// The repository's own http config, and a rewrite of the URL as long as
// the URL itself, refuse the fetch; a shorter rewrite (a user's
// https-to-ssh) is mapped back.
func TestBaseFetchRepoConfig(t *testing.T) {
	remote, _ := baseTestRemote(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		kv   [2]string
		want error
	}{
		{"proxy", [2]string{"http.proxy", "http://127.0.0.1:1"}, errBaseFetchConfig},
		{"url header", [2]string{"http." + fileURL(remote) + ".extraHeader", "X: y"}, errBaseFetchConfig},
		{"same-length rewrite", [2]string{"url.file:///nowhere/x.git.insteadOf", fileURL(remote)}, errBaseFetchConfig},
		{"shorter rewrite", [2]string{"url.file:///nowhere/.insteadOf", "file:///"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			main := newTestRepo(t)
			gitT(t, main, "config", tc.kv[0], tc.kv[1])
			repo := mustRepoInfo(t, newTestRoots(), main)
			if err := testBaseFetcher(remote).fetch(ctx, repo, testRepo, "origin", "release"); !errors.Is(err, tc.want) && err != tc.want {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
	// An http key the repository includes from another file counts too.
	main := newTestRepo(t)
	inc := filepath.Join(t.TempDir(), "inc")
	writeFile(t, inc, "[http]\n\tsslVerify = false\n")
	gitT(t, main, "config", "include.path", inc)
	repo := mustRepoInfo(t, newTestRoots(), main)
	if err := testBaseFetcher(remote).fetch(ctx, repo, testRepo, "origin", "release"); !errors.Is(err, errBaseFetchConfig) {
		t.Errorf("included http key: %v", err)
	}
	// The worktree's own config, and a remote named by the URL (its proxy)
	main = newTestRepo(t)
	gitT(t, main, "config", "extensions.worktreeConfig", "true")
	gitT(t, main, "config", "--worktree", "http.proxy", "http://127.0.0.1:1")
	if err := testBaseFetcher(remote).fetch(ctx, mustRepoInfo(t, newTestRoots(), main), testRepo, "origin", "release"); !errors.Is(err, errBaseFetchConfig) {
		t.Errorf("worktree http key: %v", err)
	}
	main = newTestRepo(t)
	gitT(t, main, "config", "remote."+fileURL(remote)+".proxy", "http://127.0.0.1:1")
	if err := testBaseFetcher(remote).fetch(ctx, mustRepoInfo(t, newTestRoots(), main), testRepo, "origin", "release"); !errors.Is(err, errBaseFetchConfig) {
		t.Errorf("remote named by the URL: %v", err)
	}
}

func TestRepoHTTPConfigRefused(t *testing.T) {
	for out, want := range map[string]bool{
		"":                                        false,
		"global\x00http.proxy\x00":                false,
		"system\x00http.sslcainfo\x00":            false,
		"local\x00remote.origin.url\x00":          false,
		"local\x00HTTP.Proxy\x00":                 true,
		"worktree\x00http.followredirects\x00":    true,
		"local\x00remote.https://h/o/r.proxy\x00": true,
	} {
		if got := repoHTTPConfigRefused([]byte(out)); got != want {
			t.Errorf("%q: %v", out, got)
		}
	}
}

// Over http(s), the credential comes from gh only: the repository's
// credential helpers and askpass never run, and a redirect is not
// followed.
func TestBaseFetchCredentialOnlyFromGh(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts")
	}
	dir := t.TempDir()
	marks := filepath.Join(dir, "marks")
	gh := writeScript(t, "echo \"gh $*\" >> "+marks+"\ncat >/dev/null\necho username=u\necho password=p\n")
	helper := writeScript(t, "echo repo-helper >> "+marks+"\n")
	askpass := writeScript(t, "echo askpass >> "+marks+"\necho x\n")
	var redirected atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected.Store(true)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer other.Close()
	var authed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); !ok {
			w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		authed.Store(true)
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	defer srv.Close()
	main := newTestRepo(t)
	gitT(t, main, "config", "credential.helper", helper)
	gitT(t, main, "config", "credential."+srv.URL+".helper", helper)
	gitT(t, main, "config", "core.askPass", askpass)
	gitT(t, main, "config", "core.sshCommand", helper)
	repo := mustRepoInfo(t, newTestRoots(), main)
	f := newBaseFetcher(newGitRunner(), func() string { return gh })
	f.protocol = "http"
	f.url = func(ghRepo) string { return srv.URL + "/o/r.git" }
	err := f.fetch(context.Background(), repo, testRepo, "origin", "main")
	if !errors.Is(err, errBaseFetchFailed) {
		t.Errorf("err = %v", err)
	}
	b, _ := os.ReadFile(marks)
	got := string(b)
	if !strings.Contains(got, "gh auth git-credential get") || strings.Contains(got, "repo-helper") || strings.Contains(got, "askpass") {
		t.Errorf("ran: %q", got)
	}
	if !authed.Load() || redirected.Load() {
		t.Errorf("authed %v redirected %v", authed.Load(), redirected.Load())
	}
}

func TestBaseFetchEnv(t *testing.T) {
	t.Setenv("GH_HOST", "ghe.example.com")
	t.Setenv("GH_ENTERPRISE_TOKEN", "x")
	t.Setenv("SSH_ASKPASS", "/bin/x")
	t.Setenv("GIT_ASKPASS", "/bin/x")
	env := newBaseFetcher(newGitRunner(), nil).env()
	joined := "\n" + strings.Join(env, "\n") + "\n"
	for _, no := range []string{"\nGH_HOST=", "\nGH_ENTERPRISE_TOKEN=", "\nSSH_ASKPASS=", "\nGIT_ASKPASS=", "\nGIT_ALLOW_PROTOCOL=\n"} {
		if strings.Contains(joined, no) {
			t.Errorf("env has %q", strings.TrimSpace(no))
		}
	}
	for _, want := range []string{"\nGIT_ALLOW_PROTOCOL=https\n", "\nGIT_TERMINAL_PROMPT=0\n", "\nGIT_CONFIG_NOSYSTEM=1\n", "\nGH_PROMPT_DISABLED=1\n"} {
		if !strings.Contains(joined, want) {
			t.Errorf("env without %q", strings.TrimSpace(want))
		}
	}
	if u := ghHTTPSURL(testRepo); u != "https://github.com/o/r.git" {
		t.Errorf("url %s", u)
	}
	if c := codeOr(errors.New("x"), errBaseFetchFailed.code); c != "base_fetch_failed" {
		t.Errorf("code %s", c)
	}
	if b := remoteBase("upstream", "release/2"); b != "upstream/release/2" {
		t.Errorf("remote base %s", b)
	}
}

// A trigger's job fetches its base into the remote the repository's pull
// requests are read from, and is made from there; a repository now on
// another GitHub repository fetches nothing.
func TestFetchTriggerBase(t *testing.T) {
	ct := newCITest(t, "main", "upstream", "https://github.com/o/r.git", "origin", "https://github.com/me/r.git")
	remote, head := baseTestRemote(t)
	rr := newTestRoots()
	j := job{ID: "j", Repo: ct.repo, CreatedBy: prTriggerSource + ":t", Run: &jobRun{Kind: "claude",
		Worktree:     &jobRunTree{Branch: "review-pr1-r1-abcdef", Base: "release"},
		ApprovedFrom: &jobRunSource{Source: prTriggerSource, ID: "t", Params: runParams{GHRepo: "github.com/o/r"}}}}
	ctx := context.Background()
	if _, err := ct.agent.fetchTriggerBase(ctx, j); !errors.Is(err, errBaseFetchFailed) {
		t.Errorf("no fetcher: %v", err)
	}
	ct.agent.files = &filesAPI{git: rr.git, roots: rr}
	ct.agent.baseFetch = testBaseFetcher(remote)
	base, err := ct.agent.fetchTriggerBase(ctx, j)
	if err != nil || base != "refs/remotes/upstream/release" {
		t.Fatalf("base %q %v", base, err)
	}
	if got := fetchedBase(t, ct.repo, "refs/remotes/upstream/release"); got != head {
		t.Errorf("fetched %q, want %s", got, head)
	}
	moved := j
	moved.Run = j.Run.clone()
	moved.Run.ApprovedFrom.Params.GHRepo = "github.com/o/other"
	if _, err := ct.agent.fetchTriggerBase(ctx, moved); !errors.Is(err, errBaseFetchFailed) {
		t.Errorf("another repository: %v", err)
	}
	gone := j
	gone.Repo = t.TempDir()
	if _, err := ct.agent.fetchTriggerBase(ctx, gone); err == nil {
		t.Error("fetched outside a repository")
	}
	// A base whose whole ref would pass a branch name's limit
	long := j
	long.Run = j.Run.clone()
	long.Run.Worktree.Base = strings.Repeat("b", maxBranchName-len("refs/remotes/upstream/")+1)
	if _, err := ct.agent.fetchTriggerBase(ctx, long); !errors.Is(err, errBaseFetchFailed) {
		t.Errorf("too long a ref: %v", err)
	}
}

// A trigger's branch made from <remote>/<base> is left with no upstream, so
// a plain push or pull never goes to the base; one with none passes too.
func TestUntrackTriggerBranch(t *testing.T) {
	ct := newCITest(t, "main", "origin", "https://github.com/o/r.git")
	rr := newTestRoots()
	j := job{ID: "j", Repo: ct.repo}
	ctx := context.Background()
	branch := "review-pr1-r1-abcdef"
	if err := ct.agent.untrackTriggerBranch(ctx, j, branch); !errors.Is(err, errWorktreeCreateFailed) {
		t.Errorf("no files API: %v", err)
	}
	ct.agent.files = &filesAPI{git: rr.git, roots: rr}
	cfg := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", ct.repo, "config"}, args...)...).Output()
		return strings.TrimSpace(string(out)), err
	}
	if _, err := cfg("branch."+branch+".remote", "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg("branch."+branch+".merge", "refs/heads/main"); err != nil {
		t.Fatal(err)
	}
	if err := ct.agent.untrackTriggerBranch(ctx, j, branch); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"remote", "merge"} {
		if v, err := cfg("--get", "branch."+branch+"."+key); err == nil {
			t.Errorf("%s still %q", key, v)
		}
	}
	if err := ct.agent.untrackTriggerBranch(ctx, j, branch); err != nil {
		t.Errorf("no upstream already: %v", err)
	}
	if err := ct.agent.untrackTriggerBranch(ctx, j, "-bad"); !errors.Is(err, errWorktreeCreateFailed) {
		t.Errorf("invalid branch: %v", err)
	}
	gone := j
	gone.Repo = t.TempDir()
	if err := ct.agent.untrackTriggerBranch(ctx, gone, branch); !errors.Is(err, errWorktreeCreateFailed) {
		t.Errorf("outside a repository: %v", err)
	}
}
