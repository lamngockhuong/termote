//go:build !production && !windows

package core

import (
	"errors"
	"os"
	"syscall"
)

// checkDriveDir refuses a folder of the drive's socket that is not this
// user's own, a link, or open to anyone else.
func checkDriveDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.IsDir() || !ok || int(st.Uid) != os.Getuid() || fi.Mode().Perm()&0o077 != 0 {
		return errors.New("the drive's folder must be your own and closed to others (0700)")
	}
	return nil
}
