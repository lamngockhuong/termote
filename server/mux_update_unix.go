//go:build !windows

package main

import "golang.org/x/sys/unix"

// muxDirWritable reports whether this user may write dir (Homebrew's
// Cellar), as the kernel decides, without writing anything there.
func muxDirWritable(dir string) bool { return unix.Access(dir, unix.W_OK) == nil }
