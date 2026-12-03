//go:build darwin

package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

// Temporary: reports each step of a socket's cleanup on macOS.
func TestDiagSocketCleanupDarwin(t *testing.T) {
	dir := filepath.Join(shortDir(t), "run")
	path := localSocketPath(dir, "7700")
	ln, cleanup, err := openLocalSocket(dir, "7700")
	if err != nil {
		t.Fatal(err)
	}
	made, _ := os.Lstat(path)
	cerr := ln.Close()
	cur, lerr := os.Lstat(path)
	same := lerr == nil && os.SameFile(made, cur)
	c, derr := net.DialTimeout("unix", path, localDialTimeout)
	if c != nil {
		c.Close()
	}
	c2, derr2 := net.DialTimeout("unix", path, localDialTimeout)
	if c2 != nil {
		c2.Close()
	}
	cleanup()
	_, after := os.Lstat(path)
	t.Errorf("close=%v lstat=%v same=%v dial1=%v dial2=%v afterCleanup=%v madeSys=%+v curSys=%+v",
		cerr, lerr, same, derr, derr2, after, made.Sys(), func() any {
			if cur != nil {
				return cur.Sys()
			}
			return nil
		}())
}
