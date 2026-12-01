//go:build !windows

package main

import (
	"errors"
	"io"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// zellijMetadataName reads the session name from the metadata file at path:
// a regular file of the current user, opened without following a symlink.
// zellijMetaKnown: the file names a session; zellijMetaAbsent: there is no
// such file; zellijMetaUnreadable: anything else.
func zellijMetadataName(path string) (string, zellijMetaState) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return "", zellijMetaAbsent
	}
	if err != nil {
		return "", zellijMetaUnreadable
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return "", zellijMetaUnreadable
	}
	if uid, ok := fileOwner(fi); !ok || uid != os.Getuid() {
		return "", zellijMetaUnreadable
	}
	b, err := io.ReadAll(io.LimitReader(f, zellijMetadataMax))
	name, ok := parseZellijMetadataName(b)
	if err != nil || !ok {
		return "", zellijMetaUnreadable
	}
	return name, zellijMetaKnown
}
