package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A pull request trigger's review runs in a worktree of its own, made by
// the dispatcher at the commit the trigger saw and fetched (pr_fetch.go):
//
//   - detached at that commit, never a branch, and made with git directly,
//     never through the worktree routes: no Copy, Symlink, Setup nor
//     Teardown of the workspace's worktree setup runs, so no file of the
//     main checkout (a .env) is there and nothing of the author's runs
//     before the agent;
//   - every path an agent reads as its own config when it starts
//     (prAgentConfigNames, at any depth: .claude/, .codex/, .opencode/,
//     .mcp.json, opencode.json), as instructions (prAgentTextNames:
//     CLAUDE.md, AGENTS.md, .agents/) or as its environment (prEnvName),
//     and every file the user's shell hooks read when a shell starts or
//     changes folder there (prShellHookPath: .envrc, .tool-versions,
//     mise.toml, .nvmrc...), is in the index with skip-worktree and never
//     written to the disk (prLeftOutPath), so the files are not there and
//     git status shows nothing of them;
//   - under ~/.termote/pr-worktrees/<repo>/pr-<n>-<head12>-<job>, a folder of its
//     own: Claude Code reads a .mcp.json and OpenCode an opencode.json in
//     the folders above the one they start in, so no folder between the
//     home directory and the worktree may hold one of those names.

var prAgentConfigNames = []string{".claude", ".codex", ".opencode", ".mcp.json", "opencode.json", "opencode.jsonc"}

const prWorktreesDir = "pr-worktrees"

var errPRWorktreeParent = &codedError{"pr_worktree_parent", "a folder above the pull request's worktree holds an agent's config", http.StatusConflict}

// prWorktreeBase is where the pull request worktrees go: ~/.termote/pr-worktrees.
func prWorktreeBase(home string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".termote", prWorktreesDir)
}

// prAgentTextNames are the files an agent reads as instructions (Claude
// Code's CLAUDE.md, Codex's and OpenCode's AGENTS.md, their skills under
// .agents/): left out of the checkout as the config is, so nothing the
// author wrote reaches the agent as the user's instructions.
var prAgentTextNames = []string{"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", "AGENTS.override.md", ".agents"}

// prEnvName: name is an environment file (.env, .env.<anything>), which
// tools built on Bun (Claude Code, OpenCode among them) read from the
// folder they start in.
func prEnvName(name string) bool {
	n := strings.ToLower(name)
	return n == ".env" || strings.HasPrefix(n, ".env.")
}

// prShellHookNames are the files the user's shell hooks read from the
// folder a shell starts in or changes to, and from the folders above it:
// direnv's .envrc, mise's and asdf's config and version files, the version
// files of nvm, fnm, pyenv, rbenv, jenv, goenv, tfenv and SDKMAN!, the
// scripts zsh-autoenv sources, and the virtualenvs a shell plugin activates
// (sourcing the activate script inside). The pane's shell opens in the
// review's worktree before the agent runs, and the agent's own shell
// (Claude Code's reads the user's shell config there) does the same: none
// of the author's files may be there for a hook to load, trust or run.
var prShellHookNames = []string{
	".envrc", ".tool-versions", ".rtx.toml", ".miserc.toml", ".mise",
	".nvmrc", ".node-version", ".python-version", ".ruby-version", ".java-version", ".go-version",
	".terraform-version", ".sdkmanrc", ".autoenv.zsh", ".autoenv_leave.zsh", ".venv", "venv",
}

// prShellHookName: name is one of prShellHookNames, or mise's config:
// mise.toml, .mise.toml, mise.local.toml, mise.<env>.toml and their dotted
// forms.
func prShellHookName(name string) bool {
	n := strings.ToLower(name)
	for _, h := range prShellHookNames {
		if n == h {
			return true
		}
	}
	n = strings.TrimPrefix(n, ".")
	return strings.HasPrefix(n, "mise.") && strings.HasSuffix(n, ".toml")
}

// prShellHookPath: parts (a path of the index, split) holds a shell hook's
// file (prShellHookName) or mise's config in a folder: .config/mise/,
// .config/mise.toml, mise/config.toml.
func prShellHookPath(parts []string) bool {
	for i, part := range parts {
		if prShellHookName(part) {
			return true
		}
		if i+1 == len(parts) {
			break
		}
		next := strings.ToLower(parts[i+1])
		switch strings.ToLower(part) {
		case ".config":
			if next == "mise" || strings.HasPrefix(next, "mise.") {
				return true
			}
		case "mise":
			if next == "config.toml" {
				return true
			}
		}
	}
	return false
}

// prLeftOutPath: p (a "/"-separated path of the index) is one a review's
// checkout leaves out: an element of it is the name of an agent's config
// or instructions or of an environment file, or it is a file a shell hook
// reads (prShellHookPath).
func prLeftOutPath(p string) bool {
	parts := strings.Split(p, "/")
	if prShellHookPath(parts) {
		return true
	}
	for _, part := range parts {
		if prEnvName(part) {
			return true
		}
		for _, n := range append(prAgentConfigNames[:len(prAgentConfigNames):len(prAgentConfigNames)], prAgentTextNames...) {
			if strings.EqualFold(part, n) {
				return true
			}
		}
	}
	return false
}

// prWorktreeName is the folder of pull request n's worktree at head for
// job: the job's id keeps two reviews of the same head (two triggers, or a
// head that came back) in folders of their own.
func prWorktreeName(n int, head, job string) string {
	return "pr-" + strconv.Itoa(n) + "-" + head[:12] + "-" + job
}

// prWorktreePath is where job's review of pull request n of repoName at
// head is checked out: base/<repoName>/pr-<n>-<head12>-<job>. It refuses
// what newWorktreePath refuses, and a folder above it, below home, that
// holds an agent's config.
func prWorktreePath(home, repoName string, n int, head, job string, deny []string) (string, error) {
	if n < 1 || !ghHeadRe.MatchString(head) || !validTemplateID(job) {
		return "", errWorktreeCreateFailed
	}
	base := prWorktreeBase(home)
	path, err := newWorktreePath(base, repoName, prWorktreeName(n, head, job), deny)
	if err != nil {
		return "", err
	}
	if err := checkWorktreeTarget(base, path); err != nil {
		return "", err
	}
	if err := checkPRWorktreeParents(home, path); err != nil {
		return "", err
	}
	return path, nil
}

// checkPRWorktreeParents refuses path when a folder above it, below home,
// holds an entry named as an agent's config.
func checkPRWorktreeParents(home, path string) error {
	rel, err := filepath.Rel(home, path)
	if home == "" || err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("%s is not under the home directory: %w", path, errWorktreeCreateFailed)
	}
	for dir := filepath.Dir(path); dir != home && len(dir) > len(home); dir = filepath.Dir(dir) {
		for _, n := range prAgentConfigNames {
			if _, err := os.Lstat(filepath.Join(dir, n)); err == nil {
				log.Printf("pr worktree: %s holds %s", dir, n)
				return errPRWorktreeParent
			}
		}
	}
	return nil
}

// addPRWorktree checks head out at path, a new detached worktree of repo,
// without the agents' config nor the shell hooks' files (prLeftOutPath). Nothing runs: hooks and filters off as for
// addWorktree, and the files are written by checkout-index from the index,
// the config paths marked skip-worktree first.
func addPRWorktree(ctx context.Context, git *gitRunner, repo gitRepoInfo, path, head string) error {
	if !ghHeadRe.MatchString(head) {
		return errWorktreeCreateFailed
	}
	if err := makeWorktreeParent(filepath.Dir(path)); err != nil {
		log.Printf("pr worktree add: %v", err)
		return errWorktreeCreateFailed
	}
	add := gitCall{root: repo.gitDir(), safeDir: repo.SafeDir, noFilters: true, write: true}
	if _, _, err := git.output(ctx, add, "worktree", "add", "--no-checkout", "--detach", "--", path, head); err != nil {
		log.Printf("pr worktree add %s in %s: %v", path, repo.gitDir(), err)
		return errWorktreeCreateFailed
	}
	if err := checkoutPRWorktree(ctx, git, repo, path, head); err != nil {
		log.Printf("pr worktree checkout %s: %v", path, err)
		if err := removeWorktree(ctx, git, repo, path); err != nil {
			log.Printf("pr worktree add: %s left after a failed checkout", path)
		}
		return errWorktreeCreateFailed
	}
	return nil
}

func checkoutPRWorktree(ctx context.Context, git *gitRunner, repo gitRepoInfo, path, head string) error {
	c := gitCall{root: path, safeDir: repo.SafeDir, noFilters: true, write: true}
	if _, _, err := git.output(ctx, c, "read-tree", head); err != nil {
		return err
	}
	ls := c
	ls.limit = 64 << 20
	out, more, err := git.output(ctx, ls, "ls-files", "-z")
	if err != nil {
		return err
	}
	if more {
		return errors.New("the index lists too many files")
	}
	var skip bytes.Buffer
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" && prLeftOutPath(p) {
			skip.WriteString(p)
			skip.WriteByte(0)
		}
	}
	if skip.Len() > 0 {
		up := c
		up.stdin = skip.Bytes()
		if _, _, err := git.output(ctx, up, "update-index", "--skip-worktree", "-z", "--stdin"); err != nil {
			return err
		}
	}
	// -a leaves the skip-worktree entries out, and a submodule's gitlink.
	_, _, err = git.output(ctx, c, "checkout-index", "-a")
	return err
}
