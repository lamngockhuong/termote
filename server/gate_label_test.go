package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGateAutoLabel(t *testing.T) {
	for want, argv := range map[string][]string{
		"":           nil,
		"mysql":      {"mysql", "-pSECRET", "db"},
		"curl":       {"curl", "-u", "me:SECRET", "https://x"},
		"bash":       {"bash", "-c", "export K=SECRET; go build"},
		"make":       {"make", "-C", "/home/someone/secret-project"},
		"make test":  {"/usr/bin/make", "test"},
		"go build":   {`C:\Go\bin\go.EXE`, "build", "./secret"},
		"npm run":    {"npm.cmd", "run", "secret-script"},
		"npm":        {"npm", "secret-script"},
		"evil":       {"ev\u202ei\u200bl"},
		".exe":       {".exe"},
		"two  words": {"two\n words"},
	} {
		if got := gateAutoLabel(argv); got != want && !(want == "two  words" && !strings.ContainsAny(got, "\n\r")) {
			t.Errorf("%q = %q, want %q", argv, got, want)
		}
	}
	if n := len([]rune(gateAutoLabel([]string{strings.Repeat("é", 200)}))); n != gateMaxLabel {
		t.Errorf("a long name has %d characters", n)
	}
}

func TestGateGivenLabel(t *testing.T) {
	for in, want := range map[string]string{
		"nightly build":                   "nightly build",
		" build\n/home/someone/project/ ": "build project",
		`C:\Users\someone\x now`:          "x now",
		"a\u202eb\x1b[31m":                "ab[31m",
		"":                                "",
	} {
		if got := gateGivenLabel(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestGateAgentAndWorktree(t *testing.T) {
	for key, want := range map[string]string{"CLAUDECODE": "claude", "CODEX_SANDBOX": "codex", "CODEX_THREAD_ID": "codex", "CODEX_CI": "codex", "OPENCODE": "opencode", "PATH": ""} {
		if got := gateAgent(func(k string) string { return map[string]string{key: "1"}[k] }); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	top := t.TempDir()
	deep := filepath.Join(top, "a", "b")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := gateWorktree(deep); got != deep {
		t.Errorf("outside a repository = %q", got)
	}
	if err := os.WriteFile(filepath.Join(top, ".git"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := gateWorktree(deep); got != top {
		t.Errorf("worktree = %q, want %q", got, top)
	}
}
