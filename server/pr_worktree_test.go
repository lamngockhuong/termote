package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPRAgentConfigPath(t *testing.T) {
	for p, want := range map[string]bool{
		".claude/settings.json": true, ".mcp.json": true, "a/b/.codex/config.toml": true, ".opencode/x": true,
		"pkg/opencode.json": true, "opencode.jsonc": true, ".Claude/x": true, "main.go": false,
		"docs/.mcp.json.md": false, "claude/x": false, "a.codex": false,
		"CLAUDE.md": true, "pkg/claude.local.md": true, "AGENTS.md": true, "x/AGENTS.override.md": true,
		".agents/skills/a/SKILL.md": true, "docs/CLAUDE.md.txt": false, "agents.go": false,
		".env": true, "api/.env.local": true, ".ENV.production": true, ".envrc": false, "env.go": false,
	} {
		if got := prAgentConfigPath(p); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
}

func TestPRWorktreePath(t *testing.T) {
	home := tempDirReal(t)
	head := strings.Repeat("ab", 20)
	p, err := prWorktreePath(home, "repo", 12, head, nil)
	if want := filepath.Join(home, ".termote", "pr-worktrees", "repo", "pr-12-"+head[:12]); err != nil || p != want {
		t.Fatalf("path %s %v, want %s", p, err, want)
	}
	for _, bad := range []struct {
		n    int
		head string
	}{{0, head}, {1, "abc"}, {1, strings.Repeat("G", 40)}} {
		if _, err := prWorktreePath(home, "repo", bad.n, bad.head, nil); err == nil {
			t.Errorf("%+v taken", bad)
		}
	}
	if _, err := prWorktreePath("", "repo", 1, head, nil); err == nil {
		t.Error("no home taken")
	}
	if _, err := prWorktreePath(home, "repo", 1, head, []string{filepath.Join(home, ".termote")}); err == nil {
		t.Error("a denied folder taken")
	}
	// An agent's config in a folder above the worktree, below home.
	for _, dir := range []string{filepath.Join(home, ".termote"), filepath.Join(home, ".termote", "pr-worktrees", "repo")} {
		for _, name := range []string{".mcp.json", ".claude", "opencode.json"} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			cfg := filepath.Join(dir, name)
			writeFile(t, cfg, "{}")
			if _, err := prWorktreePath(home, "repo", 1, head, nil); !errors.Is(err, errPRWorktreeParent) {
				t.Errorf("%s: %v", cfg, err)
			}
			os.Remove(cfg)
		}
	}
	// The home directory's own config is the user's: allowed.
	writeFile(t, filepath.Join(home, ".mcp.json"), "{}")
	if _, err := prWorktreePath(home, "repo", 1, head, nil); err != nil {
		t.Errorf("home's own config: %v", err)
	}
	if err := checkPRWorktreeParents(home, filepath.Join(filepath.Dir(home), "x")); err == nil {
		t.Error("a path outside home taken")
	}
}

func TestAddPRWorktree(t *testing.T) {
	main := newTestRepo(t)
	for _, f := range []string{".claude/settings.json", ".mcp.json", "sub/.codex/config.toml", "sub/opencode.json", ".opencode/a", "main.go", "docs/.mcp.json.md"} {
		writeFile(t, filepath.Join(main, filepath.FromSlash(f)), "x\n")
	}
	gitT(t, main, "add", "-A")
	gitT(t, main, "commit", "-q", "-m", "pr")
	head := strings.TrimSpace(gitT(t, main, "rev-parse", "HEAD"))
	gitT(t, main, "reset", "-q", "--hard", "HEAD~1")
	// An untracked file of the main checkout (its secrets) never reaches it.
	secret := "." + "env"
	writeFile(t, filepath.Join(main, secret), "SECRET=1\n")
	rr := newTestRoots()
	repo := mustRepoInfo(t, rr, main)
	path := filepath.Join(tempDirReal(t), "pr", "repo", prWorktreeName(3, head))
	ctx := context.Background()
	if err := addPRWorktree(ctx, rr.git, repo, path, head); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"main.go", "a.txt", "docs/.mcp.json.md"} {
		if _, err := os.Stat(filepath.Join(path, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s missing: %v", f, err)
		}
	}
	for _, f := range []string{".claude", ".mcp.json", "sub/.codex", "sub/opencode.json", ".opencode", secret} {
		if _, err := os.Lstat(filepath.Join(path, filepath.FromSlash(f))); err == nil {
			t.Errorf("%s checked out", f)
		}
	}
	if st := gitT(t, path, "status", "--porcelain"); st != "" {
		t.Errorf("status: %q", st)
	}
	if got := strings.TrimSpace(gitT(t, path, "rev-parse", "HEAD")); got != head {
		t.Errorf("HEAD %s", got)
	}
	if b := strings.TrimSpace(gitT(t, path, "branch", "--show-current")); b != "" {
		t.Errorf("on branch %q, not detached", b)
	}
	// Even a hard reset by the agent leaves them out.
	gitT(t, path, "reset", "-q", "--hard")
	if _, err := os.Lstat(filepath.Join(path, ".mcp.json")); err == nil {
		t.Error(".mcp.json after reset --hard")
	}
	wt := mustRepoInfo(t, newTestRoots(), path)
	if err := removeWorktree(ctx, rr.git, wt, path); err != nil {
		t.Fatal(err)
	}
	// A commit the repository does not have: nothing is left.
	if err := addPRWorktree(ctx, rr.git, repo, path, strings.Repeat("c", 40)); !errors.Is(err, errWorktreeCreateFailed) {
		t.Errorf("unknown commit: %v", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("folder left")
	}
	if err := addPRWorktree(ctx, rr.git, repo, path, "HEAD"); !errors.Is(err, errWorktreeCreateFailed) {
		t.Errorf("HEAD taken: %v", err)
	}
	if base := prWorktreeBase(""); base != "" {
		t.Errorf("base without home: %s", base)
	}
}
