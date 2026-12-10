//go:build !windows

package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// openNonblock opens a FIFO without waiting for a writer, so a request for
// one never hangs; regular files ignore it.
const openNonblock = syscall.O_NONBLOCK

// createBadChars: a Unix file name takes every character but '/' and NUL.
const createBadChars = ""

// systemDenyDirs hold process environments and devices; never served.
var systemDenyDirs = []string{"/proc", "/sys", "/dev"}

// ownedByServer reports whether path belongs to the user the server runs as.
func ownedByServer(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}

// fileLinks is the number of hard links to the file fi describes.
func fileLinks(_ *os.File, fi fs.FileInfo) (uint64, error) {
	return uint64(fi.Sys().(*syscall.Stat_t).Nlink), nil
}

// fileOwnedByServer reports whether the file fi describes belongs to the
// user the server runs as.
func fileOwnedByServer(fi fs.FileInfo) bool {
	return int(fi.Sys().(*syscall.Stat_t).Uid) == os.Geteuid()
}

// isStorageFull reports whether err is a full disk or quota.
func isStorageFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

// isReadOnlyFS reports whether err is a write to a read-only mount.
func isReadOnlyFS(err error) bool { return errors.Is(err, syscall.EROFS) }

// isLinkUnsupported reports whether err is a file system without hard
// links (FAT and exFAT answer EPERM, some network shares ENOTSUP, a FUSE
// mount without link ENOSYS).
func isLinkUnsupported(err error) bool {
	return errors.Is(err, errors.ErrUnsupported) || errors.Is(err, syscall.EPERM) ||
		errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EXDEV) || errors.Is(err, syscall.ENOSYS)
}

// interruptProcess stops a git that writes the index with SIGINT: git
// removes its index.lock before it exits (WaitDelay kills it past that).
func interruptProcess(cmd *exec.Cmd) func() error {
	return func() error { return cmd.Process.Signal(os.Interrupt) }
}

// evalSymlinks is filepath.EvalSymlinks: only Windows reaches another host
// through a link (files_links_windows.go).
// errRemoteLink is never returned off Windows, where no link leads to another
// computer's share by itself.
var errRemoteLink = errors.New("a link leads off a local drive")

func evalSymlinks(p string) (string, error) { return filepath.EvalSymlinks(p) }

// checkLocalLinks is nil: off Windows no link leads to another computer.
func checkLocalLinks(string) error { return nil }
