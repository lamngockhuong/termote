package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// prFetcher brings a pull request's head into its repository's main
// checkout (refs/termote/pr/<n>) for a pull request trigger's review: the
// only git the server runs that reaches the network. gitRunner allows no
// transport at all and stays so; this runner is its own, and as narrow:
//
//   - https only (GIT_ALLOW_PROTOCOL and protocol.allow), to a URL built
//     from the repository gh resolved (https://<host>/<owner>/<name>.git),
//     never a remote the repository names; a url.*.insteadOf of the
//     repository's or the user's is mapped back to that URL, and a fetch
//     whose URL git still rewrites is refused (ls-remote --get-url);
//   - the credential only from gh auth git-credential: every
//     credential.helper is reset first, and core.askPass emptied (a
//     repository's would run when gh has no login);
//   - a repository whose own config sets any http.* key is refused (a
//     proxy, a CA, a header or sslVerify would reach the token); redirects
//     are not followed;
//   - hooks, config-defined hooks, fsmonitor, automatic gc and maintenance
//     off as for gitRunner; no tags, no submodules, no FETCH_HEAD; a
//     timeout.
//
// The commit fetched is compared with the head the trigger saw
// (headRefOid): another one is refused, nothing checked out.

var (
	errPRFetchFailed = &codedError{"pr_fetch_failed", "the pull request could not be fetched", http.StatusBadGateway}
	errPRFetchConfig = &codedError{"pr_fetch_config", "the repository's own git config sets http or rewrites the URL: Termote fetches no pull request there", http.StatusConflict}
	errPRHeadMoved   = &codedError{"pr_head_moved", "the pull request's head is not the commit seen", http.StatusConflict}
)

var prFetchTimeout = 3 * time.Minute

// prRefPrefix holds the heads fetched, one ref per pull request.
const prRefPrefix = "refs/termote/pr/"

type prFetcher struct {
	git *gitRunner
	// ghPath is gh's path for the credential helper ("" when gh is
	// missing: no fetch).
	ghPath func() string
	// protocol and url are https and the repository's https URL; tests
	// fetch a local repository over file:// instead.
	protocol string
	url      func(ghRepo) string
	// mu runs one fetch at a time.
	mu sync.Mutex
}

func newPRFetcher(git *gitRunner, ghPath func() string) *prFetcher {
	return &prFetcher{git: git, ghPath: ghPath, protocol: "https", url: prHTTPSURL}
}

func prHTTPSURL(r ghRepo) string {
	return "https://" + r.Host + "/" + r.Owner + "/" + r.Name + ".git"
}

// prRef is the ref pull request n's head is fetched into.
func prRef(n int) string { return prRefPrefix + strconv.Itoa(n) }

// fetch brings pull request n of gh repository r into repo and checks its
// head is want (40 hex digits).
func (f *prFetcher) fetch(ctx context.Context, repo gitRepoInfo, r ghRepo, n int, want string) error {
	if n < 1 || !ghHeadRe.MatchString(want) {
		return errPRFetchFailed
	}
	gh := f.ghPath()
	if gh == "" || strings.ContainsAny(gh, "'\n\r\x00") {
		return errGhMissing
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, prFetchTimeout)
	defer cancel()
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir}
	// The repository's own config, its worktree's and what they include
	// (the user's global and system config are the user's own): any http
	// key, or a remote named by a URL (its proxy), refuses the fetch.
	out, _, err := f.git.output(ctx, c, "config", "--show-scope", "--includes", "-z", "--name-only", "--get-regexp", `^(http|remote)\.`)
	var ee *exec.ExitError
	switch {
	case err == nil && prRepoConfigRefused(out):
		return errPRFetchConfig
	case err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 1):
		log.Printf("pr fetch: read the config of %s: %v", repo.Top, err)
		return errPRFetchFailed
	}
	url := f.url(r)
	got, err := f.run(ctx, c, gh, url, "ls-remote", "--get-url", url)
	if err != nil {
		log.Printf("pr fetch: get-url in %s: %v", repo.Top, err)
		return errPRFetchFailed
	}
	if strings.TrimSpace(string(got)) != url {
		return errPRFetchConfig
	}
	spec := "+refs/pull/" + strconv.Itoa(n) + "/head:" + prRef(n)
	if _, err := f.run(ctx, c, gh, url, "fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head",
		"--quiet", "--", url, spec); err != nil {
		log.Printf("pr fetch: #%d of %s: %v", n, r, err)
		return errPRFetchFailed
	}
	head, err := prFetchedHead(ctx, f.git, repo, n)
	if err != nil {
		return err
	}
	if head != want {
		return errPRHeadMoved
	}
	return nil
}

// prRepoConfigRefused: the scopes and names of git config --show-scope -z
// --name-only (each NUL-terminated) hold, in the repository's own scopes
// (local, worktree), an http key or a key of a remote named by a URL.
func prRepoConfigRefused(out []byte) bool {
	parts := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		scope, name := parts[i], strings.ToLower(parts[i+1])
		if scope != "local" && scope != "worktree" {
			continue
		}
		if strings.HasPrefix(name, "http.") || strings.HasPrefix(name, "remote.") && strings.Contains(name, "://") {
			return true
		}
	}
	return false
}

// prFetchedHead is the commit refs/termote/pr/<n> holds in repo.
func prFetchedHead(ctx context.Context, git *gitRunner, repo gitRepoInfo, n int) (string, error) {
	out, _, err := git.output(ctx, gitCall{root: repo.Top, safeDir: repo.SafeDir}, "rev-parse", "--verify", "--quiet", prRef(n)+"^{commit}")
	head := strings.TrimSpace(string(out))
	if err != nil || !ghHeadRe.MatchString(head) {
		return "", errPRFetchFailed
	}
	return head, nil
}

// env is gitEnv with only f's protocol allowed, and nothing that
// points gh, run as the credential helper, at another host, nor any
// askpass program.
func (f *prFetcher) env() []string {
	env := slices.DeleteFunc(gitEnv(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return k == "GIT_ALLOW_PROTOCOL" || containsFold(ghEnvDrop, k) || strings.EqualFold(k, "SSH_ASKPASS") ||
			strings.EqualFold(k, "GCM_INTERACTIVE")
	})
	return append(env, "GIT_ALLOW_PROTOCOL="+f.protocol, "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GCM_INTERACTIVE=never")
}

// run runs a networked git command in c.root with the fetcher's
// settings, the url's own (insteadOf back to itself, sslVerify).
func (f *prFetcher) run(ctx context.Context, c gitCall, gh, url string, args ...string) ([]byte, error) {
	if f.git.checkRoot != nil {
		if err := f.git.checkRoot(c.root); err != nil {
			return nil, err
		}
	}
	hooksDir, err := noHooksDir()
	if err != nil {
		return nil, errNoHooksDir
	}
	o, err := f.git.repoOverrides(ctx, gitCall{root: c.root, safeDir: c.safeDir, write: true})
	if err != nil {
		return nil, err
	}
	o.filters = nil
	set := []string{
		"-c", "protocol." + f.protocol + ".allow=always",
		"-c", "credential.helper=",
		"-c", "credential.helper=!'" + gh + "' auth git-credential",
		"-c", "credential.interactive=false",
		"-c", "core.askPass=",
		"-c", "http.followRedirects=false",
		"-c", "http." + url + ".sslVerify=true",
		"-c", "url." + url + ".insteadOf=" + url,
		"-c", "gc.auto=0",
		"-c", "maintenance.auto=false",
		"-c", "fetch.recurseSubmodules=false",
		"-c", "submodule.recurse=false",
	}
	argv := f.git.argv(c, o, hooksDir, append(set, args...))
	cmd := exec.CommandContext(ctx, f.git.bin, argv...)
	cmd.Env = f.env()
	cmd.Dir = c.root
	cmd.Cancel = interruptProcess(cmd)
	cmd.WaitDelay = 5 * time.Second
	stdout := &capWriter{limit: 1 << 20, full: func() {}}
	var stderr bytes.Buffer
	cmd.Stdout = stdout
	cmd.Stderr = &limitedWriter{w: &stderr, n: gitStderrMax}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%w: %v", errGitTimeout, ctx.Err())
		}
		return nil, &gitError{err: err, stderr: stderr.String()}
	}
	return stdout.buf.Bytes(), nil
}

// removePRRef drops the ref pull request n was fetched into (the
// worktrees made from it hold their commit themselves).
func removePRRef(ctx context.Context, git *gitRunner, repo gitRepoInfo, n int) {
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, write: true}
	if _, _, err := git.output(ctx, c, "update-ref", "-d", prRef(n)); err != nil {
		log.Printf("pr fetch: drop %s in %s: %v", prRef(n), repo.Top, err)
	}
}

// prFetchErrorCode is the code a failed fetch leaves.
func prFetchErrorCode(err error) string {
	return codeOr(err, errPRFetchFailed.code)
}

// codeOr is err's code, or fallback for an error without one.
func codeOr(err error, fallback string) string {
	var ce *codedError
	if errors.As(err, &ce) {
		return ce.code
	}
	return fallback
}

// ghPathOf is a ghRunner's gh path, for the credential helper.
func ghPathOf(g *ghRunner) func() string {
	return func() string {
		if g == nil {
			return ""
		}
		return g.path()
	}
}
