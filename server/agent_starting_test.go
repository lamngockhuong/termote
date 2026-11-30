package main

import "testing"

func TestIsClaudeArgv0(t *testing.T) {
	for arg, want := range map[string]bool{
		"claude":                        true,
		"/home/u/.local/bin/claude":     true,
		`C:\Users\u\bin\claude.exe`:     true,
		"Claude.EXE":                    true,
		"claude-code":                   false,
		"node":                          false,
		"/usr/bin/claudette":            false,
		"":                              false,
		`C:\tools\claude\node.exe`:      false,
		"/home/u/claude/versions/2.1.1": false,
	} {
		if got := isClaudeArgv0(arg); got != want {
			t.Errorf("isClaudeArgv0(%q) = %v, want %v", arg, got, want)
		}
	}
}

// A Codex with no rollout is starting; a Claude Code found proven, an
// OpenCode or nothing never is.
func TestStartingOfProc(t *testing.T) {
	codex := claudeProc{agent: "codex", pid: 1 << 30, procStart: "9", codexHome: t.TempDir()}
	s, ok := startingOfProc(codex)
	if !ok || !s.Starting || s.Agent != "codex" || !s.DialogsReadOnly || s.CodexHome != codex.codexHome || s.PID != codex.pid || s.ID != "" {
		t.Errorf("codex = %+v %v", s, ok)
	}
	for name, p := range map[string]claudeProc{
		"proven claude": {agent: "claude", pid: 1 << 30, claudeDir: t.TempDir()},
		"opencode":      {agent: "opencode", pid: 1 << 30},
		"nothing":       {},
	} {
		if s, ok := startingOfProc(p); ok {
			t.Errorf("%s: starting = %+v", name, s)
		}
	}
}
