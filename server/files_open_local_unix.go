//go:build !windows

package main

import (
	"errors"
	"io/fs"
	"strconv"
	"syscall"
)

// fileID names the item fi read (Lstat) at abs by its device and inode,
// which the desktop app compares with its own Lstat right before it opens
// the path.
func fileID(_ string, fi fs.FileInfo) (string, error) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.New("no device and inode for the file")
	}
	return strconv.FormatUint(uint64(st.Dev), 10) + ":" + strconv.FormatUint(st.Ino, 10), nil
}

// windowsLinksOnWay is only asked on Windows.
func windowsLinksOnWay(string) (bool, error) { return false, nil }
