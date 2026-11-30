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
