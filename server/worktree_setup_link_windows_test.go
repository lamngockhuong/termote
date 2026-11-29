//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder is linked with a junction, which needs no privilege; a file
// symlink Windows refuses is reported, never copied instead.
func TestLinkSetupItemsWindows(t *testing.T) {
	main, wt := setupDirs(t)
	os.MkdirAll(filepath.Join(main, "data"), 0o755)
	writeSetupFile(t, filepath.Join(main, "shared.txt"), "x", 0o600)
	var log bytes.Buffer
	rs := linkSetupItems(main, wt, []string{"data", "shared.txt"}, &log)
	if r := resultOf(rs, "data"); r.State != "linked" || !isJunction(filepath.Join(wt, "data")) {
		t.Fatalf("folder = %+v, junction %v", r, isJunction(filepath.Join(wt, "data")))
	}
	switch r := resultOf(rs, "shared.txt"); r.State {
	case "linked":
		fi, err := os.Lstat(filepath.Join(wt, "shared.txt"))
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("file link = %v %v", fi, err)
		}
	case "refused":
		if !strings.Contains(r.Reason, "symlink_not_permitted") {
			t.Errorf("refusal = %+v", r)
		}
		if _, err := os.Lstat(filepath.Join(wt, "shared.txt")); err == nil {
			t.Error("a refused file link was copied instead")
		}
	default:
		t.Errorf("file = %+v", r)
	}
}
