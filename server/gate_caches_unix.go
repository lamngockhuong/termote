//go:build !windows

package main

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

func diskUseOf(fi fs.FileInfo) diskUse {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return diskUse{bytes: uint64(fi.Size())}
	}
	// A block is 512 bytes here whatever the filesystem's own.
	return diskUse{id: cacheFileID{uint64(st.Dev), uint64(st.Ino)}, bytes: uint64(st.Blocks) * 512, links: uint64(st.Nlink)}
}

// cacheCommand is the program exe with args, started in dir.
func cacheCommand(ctx context.Context, exe string, args []string, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	return cmd
}

// dropTyped forgets what was typed at the terminal f and not read yet.
func dropTyped(f *os.File) {
	fd := int(f.Fd())
	if now, err := unix.IoctlGetTermios(fd, ioctlGetTermios); err == nil {
		_ = unix.IoctlSetTermios(fd, ioctlFlushTermios, now)
	}
}
