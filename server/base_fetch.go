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
	"strings"
	"sync"
	"time"
)

// baseFetcher brings the base branch of a pull request trigger's template
// into its repository's main checkout (refs/remotes/<remote>/<base>), right
// before the dispatcher makes a job's worktree from it: the only git the
// server runs that reaches the network. gitRunner allows no transport at all
// and stays so; this runner is built on its argv and environment (hooks,
// config-defined hooks, filters and fsmonitor off; GIT_* and TERMOTE_*
// dropped), and is as narrow:
//
//   - https only (GIT_ALLOW_PROTOCOL and protocol.allow), to a URL built
//     from the repository gh resolved (https://<host>/<owner>/<name>.git),
//     never the URL a remote names (an SSH remote works the same); a
//     url.*.insteadOf of the repository's or the user's is mapped back to
//     that URL, and a fetch whose URL git still rewrites is refused
//     (ls-remote --get-url);
//   - the credential only from gh auth git-credential: every
//     credential.helper is reset first, and core.askPass emptied (a
//     repository's would run when gh has no login);
//   - a repository whose own config sets any http.* key is refused (a
//     proxy, a CA, a header or sslVerify would reach the token); redirects
//     are not followed;
//   - one branch, named by the template (validBranchName), into the
//     remote-tracking ref of the remote the server reads the repository's
//     pull requests from (issueRemote); automatic gc and maintenance off; no
//     tags, no submodules, no FETCH_HEAD; a timeout.

var (
	errBaseFetchFailed = &codedError{"base_fetch_failed", "the base branch could not be fetched", http.StatusBadGateway}
	errBaseFetchConfig = &codedError{"base_fetch_config", "the repository's own git config sets http or rewrites the URL, or that config and the user's own together have too many http and remote settings to check: Termote fetches nothing there", http.StatusConflict}
)

var baseFetchTimeout = 3 * time.Minute

type baseFetcher struct {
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

func newBaseFetcher(git *gitRunner, ghPath func() string) *baseFetcher {
	return &baseFetcher{git: git, ghPath: ghPath, protocol: "https", url: ghHTTPSURL}
}

func ghHTTPSURL(r ghRepo) string {
	return "https://" + r.Host + "/" + r.Owner + "/" + r.Name + ".git"
}

// remoteBase is the remote-tracking name of base on remote, what a worktree
// is made from once fetched.
func remoteBase(remote, base string) string { return remote + "/" + base }

// fetch brings branch base of gh repository r into repo as
// refs/remotes/<remote>/<base>.
func (f *baseFetcher) fetch(ctx context.Context, repo gitRepoInfo, r ghRepo, remote, base string) error {
	if !remoteNameRe.MatchString(remote) || !validBranchName(base) {
		return errBaseFetchFailed
	}
	gh := f.ghPath()
	if gh == "" || strings.ContainsAny(gh, "'\n\r\x00") {
		return errGhMissing
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, baseFetchTimeout)
	defer cancel()
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir}
	// The repository's own config, its worktree's and what they include
	// (the user's global and system config are the user's own): any http
	// key, or a remote named by a URL (its proxy), refuses the fetch, and so
	// does a list longer than is read, which may name one in the rest.
	out, truncated, err := f.git.output(ctx, c, "config", "--show-scope", "--includes", "-z", "--name-only", "--get-regexp", `^(http|remote)\.`)
	var ee *exec.ExitError
	switch {
	case err == nil && (truncated || repoHTTPConfigRefused(out)):
		return errBaseFetchConfig
	case err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 1):
		log.Printf("base fetch: read the config of %s: %v", repo.Top, err)
		return errBaseFetchFailed
	}
	url := f.url(r)
	got, err := f.run(ctx, c, gh, url, "ls-remote", "--get-url", url)
	if err != nil {
		log.Printf("base fetch: get-url in %s: %v", repo.Top, err)
		return errBaseFetchFailed
	}
	if strings.TrimSpace(string(got)) != url {
		return errBaseFetchConfig
	}
	spec := "+refs/heads/" + base + ":refs/remotes/" + remoteBase(remote, base)
	if _, err := f.run(ctx, c, gh, url, "fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head",
		"--quiet", "--", url, spec); err != nil {
		log.Printf("base fetch: %s of %s: %v", base, r, err)
		return errBaseFetchFailed
	}
	return nil
}

// repoHTTPConfigRefused: the scopes and names of git config --show-scope -z
// --name-only (each NUL-terminated) hold, in the repository's own scopes
// (local, worktree), an http key or a key of a remote named by a URL.
func repoHTTPConfigRefused(out []byte) bool {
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

// env is gitEnv with only f's protocol allowed, and nothing that
// points gh, run as the credential helper, at another host, nor any
// askpass program.
func (f *baseFetcher) env() []string {
	env := slices.DeleteFunc(gitEnv(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return k == "GIT_ALLOW_PROTOCOL" || containsFold(ghEnvDrop, k) || strings.EqualFold(k, "SSH_ASKPASS") ||
			strings.EqualFold(k, "GCM_INTERACTIVE")
	})
	return append(env, "GIT_ALLOW_PROTOCOL="+f.protocol, "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GCM_INTERACTIVE=never")
}

// run runs a networked git command in c.root with the fetcher's
// settings, the url's own (insteadOf back to itself, sslVerify).
func (f *baseFetcher) run(ctx context.Context, c gitCall, gh, url string, args ...string) ([]byte, error) {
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

// fetchTriggerBase fetches the base of trigger job j's worktree into the
// remote-tracking ref of the remote its repository's pull requests are read
// from (issueRemote), and returns that ref's name to make the worktree from.
// The repository must still be the one the event came from.
func (a *agentAPI) fetchTriggerBase(ctx context.Context, j job) (string, error) {
	if a.baseFetch == nil || a.files == nil || !a.ci.available() || j.Run.ApprovedFrom == nil {
		return "", errBaseFetchFailed
	}
	repo, ok, err := repoInfo(ctx, a.files.roots, j.Repo)
	switch {
	case err != nil:
		return "", err
	case !ok || repo.Linked || !sameAllowPath(repo.Top, j.Repo):
		return "", errNoRepo
	}
	remote, gr, err := a.ci.issueRemote(ctx, j.Repo)
	if err != nil {
		return "", err
	}
	if gr.String() != j.Run.ApprovedFrom.Params.GHRepo {
		log.Printf("dispatch %s: the repository is %s now, not %s", j.ID, gr, j.Run.ApprovedFrom.Params.GHRepo)
		return "", errBaseFetchFailed
	}
	base := j.Run.Worktree.Base
	if !validBase(prBaseRef(remote, base)) {
		// A remote name long enough to push the whole ref past a branch
		// name's limit (a trigger keeps room for "upstream").
		log.Printf("dispatch %s: refs/remotes/%s is too long", j.ID, remoteBase(remote, base))
		return "", errBaseFetchFailed
	}
	if err := a.baseFetch.fetch(ctx, repo, gr, remote, base); err != nil {
		return "", err
	}
	// The whole ref: a local branch or tag named <remote>/<base> would
	// otherwise be taken before it.
	return prBaseRef(remote, base), nil
}

// prBaseRef is the ref a trigger job's worktree starts from.
func prBaseRef(remote, base string) string { return "refs/remotes/" + remoteBase(remote, base) }

// untrackTriggerBranch leaves the branch of a trigger's job, made from
// <remote>/<base>, with no upstream: git sets one by default when a branch
// starts from a remote-tracking branch, on every backend, and a plain git
// push (push.default upstream or tracking) or pull would then go to the
// base itself. The keys are removed from the repository's config with the
// server's own git; one not set (exit 5) is no upstream already.
func (a *agentAPI) untrackTriggerBranch(ctx context.Context, j job, branch string) error {
	if a.files == nil || !validBranchName(branch) {
		return errWorktreeCreateFailed
	}
	repo, ok, err := repoInfo(ctx, a.files.roots, j.Repo)
	if err != nil || !ok {
		return errWorktreeCreateFailed
	}
	c := gitCall{root: repo.Top, safeDir: repo.SafeDir, write: true}
	for _, key := range []string{"remote", "merge"} {
		_, _, err := a.files.git.output(ctx, c, "config", "--unset-all", "branch."+branch+"."+key)
		var ee *exec.ExitError
		if err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 5) {
			log.Printf("dispatch %s: untrack %s: %v", j.ID, branch, err)
			return errWorktreeCreateFailed
		}
	}
	return nil
}
