package core

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// cliMessages reads cli_messages.txt.
func cliMessages(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile("cli_messages.txt")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for line := range strings.SplitSeq(string(b), "\n") {
		if name, text, ok := strings.Cut(line, ": "); ok && !strings.HasPrefix(line, "#") {
			m[name] = strings.TrimSpace(text)
		}
	}
	return m
}

// The server's test runs the commands and checks them against the same file.
func TestCLIMessages(t *testing.T) {
	want := map[string]string{
		"desktop-link-not-running":        notRunningText,
		"desktop-link-never-started":      neverStartedText,
		"restart-never-started":           notSetUp,
		"backend-install-download-exit":   strconv.Itoa(backendDownloadExit),
		"backend-switch-rolled-back-exit": strconv.Itoa(switchRolledBackExit),
		"backend-switch-unfinished-exit":  strconv.Itoa(switchUnfinishedExit),
		"backend-switch-agent-states":     strings.Join([]string{switchAgentFailed, switchAgentMoved, switchAgentMoves, switchAgentStays}, " "),
		"backend-switch-agent-reasons":    strings.Join(switchAgentReasons, " "),
	}
	got := cliMessages(t)
	if len(got) != len(want) {
		t.Errorf("cli_messages.txt has %d texts, the app looks for %d", len(got), len(want))
	}
	for name, text := range want {
		if got[name] != text {
			t.Errorf("%s: the app looks for %q, cli_messages.txt says %q", name, text, got[name])
		}
	}
}
