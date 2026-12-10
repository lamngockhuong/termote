package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A tool grant's word, its folders and the home-folder check never follow
// a link to another computer's share: each is refused before anything
// opens the share.
func TestToolGrantRefusesRemoteLinks(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	wt := filepath.Join(home, "proj")
	writeFile(t, filepath.Join(wt, "src", "a.ts"), "a\n")
	remote := `\\termote-test.invalid\share\f`
	if err := os.Symlink(remote, filepath.Join(wt, "unc")); err != nil {
		t.Skipf("no symbolic links here (Developer Mode off): %v", err)
	}
	if err := os.Symlink(`\\termote-test.invalid\share`, filepath.Join(home, "uncdir")); err != nil {
		t.Fatal(err)
	}
	// Called alone too: checkToolCommand runs checkToolPaths first.
	if got := toolWordSensitive(wt, "unc"); got != "outside" {
		t.Errorf("toolWordSensitive(unc) = %q, want outside", got)
	}
	for _, tc := range []struct{ dir, cwd, cmd string }{
		{wt, wt, "cat unc"},
		{wt, wt, "cat unc/x"},
		{filepath.Join(home, "uncdir"), filepath.Join(home, "uncdir"), "cat x"},
	} {
		if got := checkToolCommand(tc.dir, tc.cwd, home, strings.Fields(tc.cmd)); got != "outside" {
			t.Errorf("%q in %s = %q, want outside", tc.cmd, tc.cwd, got)
		}
	}
	if got := checkToolCommand(wt, wt, home, []string{"cat", "src/a.ts"}); got != "" {
		t.Errorf("a local file = %q", got)
	}
	if !jobDirTooWide(filepath.Join(home, "uncdir"), home) {
		t.Error("a folder through a link to a share passed")
	}
	if jobDirTooWide(wt, home) {
		t.Error("a local folder was refused")
	}
}
