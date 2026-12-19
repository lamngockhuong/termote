package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

// prTestRemote is a repository standing for GitHub: a commit at
// refs/pull/7/head, returned with its id.
func prTestRemote(t *testing.T) (string, string) {
	t.Helper()
	remote := newTestRepo(t)
	writeFile(t, filepath.Join(remote, "pr.txt"), "pr\n")
	gitT(t, remote, "add", ".")
	gitT(t, remote, "commit", "-q", "-m", "pr")
	head := strings.TrimSpace(gitT(t, remote, "rev-parse", "HEAD"))
	gitT(t, remote, "update-ref", "refs/pull/7/head", head)
	gitT(t, remote, "reset", "-q", "--hard", "HEAD~1")
	return remote, head
}

func fileURL(dir string) string {
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

// testPRFetcher fetches from a local repository over file://.
func testPRFetcher(remote string) *prFetcher {
	f := newPRFetcher(newGitRunner(), func() string { return "gh-not-run" })
	f.protocol = "file"
	f.url = func(ghRepo) string { return fileURL(remote) }
	return f
}

func TestPRFetch(t *testing.T) {
	remote, head := prTestRemote(t)
	main := newTestRepo(t)
	rr := newTestRoots()
	repo := mustRepoInfo(t, rr, main)
	f := testPRFetcher(remote)
	ctx := context.Background()
	if err := f.fetch(ctx, repo, testRepo, 7, head); err != nil {
		t.Fatal(err)
	}
	if got, err := prFetchedHead(ctx, rr.git, repo, 7); err != nil || got != head {
		t.Errorf("fetched %s %v, want %s", got, err, head)
	}
	// No tag, no FETCH_HEAD, nothing checked out.
	if _, err := os.Stat(filepath.Join(main, ".git", "FETCH_HEAD")); err == nil {
		t.Error("FETCH_HEAD written")
	}
	if _, err := os.Stat(filepath.Join(main, "pr.txt")); err == nil {
		t.Error("the pull request was checked out")
	}
	// A head other than the one seen: refused, the ref holds the fetched one.
	other := strings.Repeat("a", 40)
	if err := f.fetch(ctx, repo, testRepo, 7, other); !errors.Is(err, errPRHeadMoved) {
		t.Errorf("moved head: %v", err)
	}
	// A force-push (the head no descendant of the one before) fetches too.
	gitT(t, remote, "commit", "-q", "--allow-empty", "-m", "rewritten")
	newHead := strings.TrimSpace(gitT(t, remote, "rev-parse", "HEAD"))
	gitT(t, remote, "update-ref", "refs/pull/7/head", newHead)
	if err := f.fetch(ctx, repo, testRepo, 7, newHead); err != nil {
		t.Errorf("force-pushed head: %v", err)
	}
	removePRRef(ctx, rr.git, repo, 7)
	if _, err := prFetchedHead(ctx, rr.git, repo, 7); err == nil {
		t.Error("the ref is still there")
	}
	// Bad input fetches nothing.
	if err := f.fetch(ctx, repo, testRepo, 0, head); !errors.Is(err, errPRFetchFailed) {
		t.Errorf("pr 0: %v", err)
	}
	if err := f.fetch(ctx, repo, testRepo, 7, "HEAD"); !errors.Is(err, errPRFetchFailed) {
		t.Errorf("head HEAD: %v", err)
	}
	// No pull request of that number on the remote.
	if err := f.fetch(ctx, repo, testRepo, 8, head); !errors.Is(err, errPRFetchFailed) {
		t.Errorf("no such pull request: %v", err)
	}
}

func TestPRFetchNoGh(t *testing.T) {
	remote, head := prTestRemote(t)
	repo := mustRepoInfo(t, newTestRoots(), newTestRepo(t))
	f := testPRFetcher(remote)
	for _, gh := range []string{"", "it's"} {
		f.ghPath = func() string { return gh }
		if err := f.fetch(context.Background(), repo, testRepo, 7, head); !errors.Is(err, errGhMissing) {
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
func TestPRFetchRepoConfig(t *testing.T) {
	remote, head := prTestRemote(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		kv   [2]string
		want error
	}{
		{"proxy", [2]string{"http.proxy", "http://127.0.0.1:1"}, errPRFetchConfig},
		{"url header", [2]string{"http." + fileURL(remote) + ".extraHeader", "X: y"}, errPRFetchConfig},
		{"same-length rewrite", [2]string{"url.file:///nowhere/x.git.insteadOf", fileURL(remote)}, errPRFetchConfig},
		{"shorter rewrite", [2]string{"url.file:///nowhere/.insteadOf", "file:///"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			main := newTestRepo(t)
			gitT(t, main, "config", tc.kv[0], tc.kv[1])
			repo := mustRepoInfo(t, newTestRoots(), main)
			if err := testPRFetcher(remote).fetch(ctx, repo, testRepo, 7, head); !errors.Is(err, tc.want) && err != tc.want {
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
	if err := testPRFetcher(remote).fetch(ctx, repo, testRepo, 7, head); !errors.Is(err, errPRFetchConfig) {
		t.Errorf("included http key: %v", err)
	}
	// The worktree's own config, and a remote named by the URL (its proxy)
	main = newTestRepo(t)
	gitT(t, main, "config", "extensions.worktreeConfig", "true")
	gitT(t, main, "config", "--worktree", "http.proxy", "http://127.0.0.1:1")
	if err := testPRFetcher(remote).fetch(ctx, mustRepoInfo(t, newTestRoots(), main), testRepo, 7, head); !errors.Is(err, errPRFetchConfig) {
		t.Errorf("worktree http key: %v", err)
	}
	main = newTestRepo(t)
	gitT(t, main, "config", "remote."+fileURL(remote)+".proxy", "http://127.0.0.1:1")
	if err := testPRFetcher(remote).fetch(ctx, mustRepoInfo(t, newTestRoots(), main), testRepo, 7, head); !errors.Is(err, errPRFetchConfig) {
		t.Errorf("remote named by the URL: %v", err)
	}
}

func TestPRRepoConfigRefused(t *testing.T) {
	for out, want := range map[string]bool{
		"":                                        false,
		"global\x00http.proxy\x00":                false,
		"system\x00http.sslcainfo\x00":            false,
		"local\x00remote.origin.url\x00":          false,
		"local\x00HTTP.Proxy\x00":                 true,
		"worktree\x00http.followredirects\x00":    true,
		"local\x00remote.https://h/o/r.proxy\x00": true,
	} {
		if got := prRepoConfigRefused([]byte(out)); got != want {
			t.Errorf("%q: %v", out, got)
		}
	}
}

// Over http(s), the credential comes from gh only: the repository's
// credential helpers and askpass never run, and a redirect is not
// followed.
func TestPRFetchCredentialOnlyFromGh(t *testing.T) {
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
	f := newPRFetcher(newGitRunner(), func() string { return gh })
	f.protocol = "http"
	f.url = func(ghRepo) string { return srv.URL + "/o/r.git" }
	err := f.fetch(context.Background(), repo, testRepo, 7, strings.Repeat("b", 40))
	if !errors.Is(err, errPRFetchFailed) {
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

func TestPRFetchEnv(t *testing.T) {
	t.Setenv("GH_HOST", "ghe.example.com")
	t.Setenv("GH_ENTERPRISE_TOKEN", "x")
	t.Setenv("SSH_ASKPASS", "/bin/x")
	t.Setenv("GIT_ASKPASS", "/bin/x")
	env := newPRFetcher(newGitRunner(), nil).env()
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
	if u := prHTTPSURL(testRepo); u != "https://github.com/o/r.git" {
		t.Errorf("url %s", u)
	}
	if c := prFetchErrorCode(errors.New("x")); c != "pr_fetch_failed" {
		t.Errorf("code %s", c)
	}
	if c := prFetchErrorCode(errPRHeadMoved); c != "pr_head_moved" {
		t.Errorf("code %s", c)
	}
}
