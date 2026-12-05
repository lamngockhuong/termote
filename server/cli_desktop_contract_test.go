package main

import (
	"os"
	"path/filepath"
	"runtime"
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
