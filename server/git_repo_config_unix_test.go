//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A repository file that is no regular file (a FIFO here, a device such as
// CON on Windows 10) is refused without being read, which would block.
func TestRepoConfigRefusesFifo(t *testing.T) {
	dir := fakeRepo(t, gitDirFiles(".git/", "[include]\n\tpath = ../inc.cfg\n"))
	if err := syscall.Mkfifo(filepath.Join(dir, "inc.cfg"), 0o600); err != nil {
		t.Skipf("no FIFO here: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- newTestRoots().repoConfigRefused(dir) }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("an include that is a FIFO passed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the check blocked on a FIFO")
	}
}

// A .git or git-directory entry that cannot be resolved (a link to
// itself) or a git-directory folder that cannot be listed refuses the
// repository rather than passing it unchecked.
func TestRepoConfigRefusesUnresolvableEntries(t *testing.T) {
	loop := func(at string) func(t *testing.T, dir string) {
		return func(t *testing.T, dir string) {
			p := filepath.Join(dir, filepath.FromSlash(at))
			os.RemoveAll(p)
			if err := os.Symlink(p, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, set := range map[string]func(t *testing.T, dir string){
		".git to itself": loop(".git"),
		"info to itself": loop(".git/info"),
		"an unreadable info folder": func(t *testing.T, dir string) {
			info := filepath.Join(dir, ".git", "info")
			if err := os.Mkdir(info, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(info, 0o700) })
			if f, err := os.Open(info); err == nil {
				f.Close()
				t.Skip("folders stay readable here (root)")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := fakeRepo(t, gitDirFiles(".git/", ""))
			set(t, dir)
			if err := newTestRoots().repoConfigRefused(dir); err == nil {
				t.Error("passed")
			}
		})
	}
}
