//go:build !windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCopySetupFilesRefusesFIFO(t *testing.T) {
	main, wt := setupDirs(t)
	if err := syscall.Mkfifo(filepath.Join(main, "pipe"), 0o600); err != nil {
		t.Skip(err)
	}
	var log bytes.Buffer
	rs := copySetupFiles(main, wt, []string{"pipe"}, &log)
	if rs[0].State != "refused" || rs[0].Reason != "not a regular file" {
		t.Fatalf("fifo = %+v", rs[0])
	}
	if _, err := os.Lstat(filepath.Join(wt, "pipe")); err == nil {
		t.Error("the fifo was written")
	}
}

// A symlink placed in the worktree where a copy's folder goes is never
// followed out of it.
func TestCopySetupFilesRefusesSymlinkInWorktree(t *testing.T) {
	main, wt := setupDirs(t)
	writeSetupFile(t, filepath.Join(main, "conf", "a"), "a", 0o600)
	out := t.TempDir()
	os.Symlink(out, filepath.Join(wt, "conf"))
	var log bytes.Buffer
	if rs := copySetupFiles(main, wt, []string{"conf/a"}, &log); rs[0].State != "refused" {
		t.Fatalf("copy through a worktree symlink = %+v", rs[0])
	}
	if _, err := os.Lstat(filepath.Join(out, "a")); err == nil {
		t.Error("the copy went outside the worktree")
	}
}
