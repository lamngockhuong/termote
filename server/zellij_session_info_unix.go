//go:build !windows

package main

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// zellijMetadataName reads the session name from the metadata file at path:
// a regular file of the current user, opened without following a symlink.
// known: the file names a session.
func zellijMetadataName(path string) (name string, known bool) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	if uid, ok := fileOwner(fi); !ok || uid != os.Getuid() {
		return "", false
	}
	b, err := io.ReadAll(io.LimitReader(f, zellijMetadataMax))
	if err != nil {
		return "", false
	}
	return parseZellijMetadataName(b)
}
