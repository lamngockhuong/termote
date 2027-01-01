package main

import (
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// readDesktopContract reads the commands and flags the desktop app runs
// (desktop/internal/core/cli_contract.txt): command -> flags.
func readDesktopContract(t *testing.T) map[string][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "desktop", "internal", "core", "cli_contract.txt"))
	if err != nil {
		t.Fatalf("the desktop app's contract: %v", err)
	}
	found := map[string][]string{}
	for line := range strings.SplitSeq(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		found[f[0]] = append(found[f[0]], f[1:]...)
	}
	return found
}

// The desktop app tells some states by the commands' words: it looks for the
// texts of desktop/internal/core/cli_messages.txt, which its own test ties to
// its code.
func TestDesktopMessages(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "desktop", "internal", "core", "cli_messages.txt"))
	if err != nil {
		t.Fatal(err)
	}
	tc := newTestCLI(t, runtime.GOOS)
	never, restart := tc.cmdDesktopLink(nil), tc.dispatch("restart", nil)
	if err := tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("secret")}); err != nil {
		t.Fatal(err)
	}
	old := dialDesktopServer
	t.Cleanup(func() { dialDesktopServer = old })
	dialDesktopServer = func(string, int) (net.Conn, error) { return nil, os.ErrNotExist }
	says := map[string]string{
		"desktop-link-never-started":      fmt.Sprint(never),
		"desktop-link-not-running":        fmt.Sprint(tc.cmdDesktopLink(nil)),
		"restart-never-started":           fmt.Sprint(restart),
		"backend-install-download-exit":   strconv.Itoa(backendDownload),
		"backend-switch-rolled-back-exit": strconv.Itoa(backendRolledBack),
		"backend-switch-unfinished-exit":  strconv.Itoa(backendUnfinished),
		"backend-switch-agent-states":     strings.Join([]string{agentFailed, agentMoved, agentMoves, agentStays}, " "),
		"backend-switch-agent-reasons":    strings.Join(slices.Sorted(maps.Keys(staysWords)), " "),
	}
	found := 0
	for line := range strings.SplitSeq(string(b), "\n") {
		name, text, ok := strings.Cut(line, ": ")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		found++
		if got, ok := says[name]; !ok || !strings.Contains(got, strings.TrimSpace(text)) {
			t.Errorf("%s: the app looks for %q, the command says %q", name, text, got)
		}
	}
	if found != len(says) {
		t.Errorf("%d texts in cli_messages.txt, %d checked", found, len(says))
	}
}

// Every command and flag the desktop app runs exists: help lists it, and
// start's and restart's options are accepted by their parser.
func TestDesktopContract(t *testing.T) {
	found := readDesktopContract(t)
	if len(found["start"]) < 10 || len(found["restart"]) < 10 {
		t.Fatalf("the contract lacks start's or restart's options: %v", found)
	}
	checkTermoteInvocations(t, "the desktop app", found)
	tc := newTestCLI(t, runtime.GOOS)
	for _, cmd := range []string{"start", "restart"} {
		for _, f := range found[cmd] {
			if _, _, err := tc.parseOptionArgs(cmd, []string{f}); err != nil && strings.Contains(err.Error(), "not defined") {
				t.Errorf("termote %s does not take %s: %v", cmd, f, err)
			}
		}
	}
}
