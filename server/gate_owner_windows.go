package main

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// gateOwnFile reports whether path belongs to the user running this process,
// or to the owner this user's token gives new files (Administrators, when
// elevated).
func gateOwnFile(path string) bool {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return false
	}
	mine, err := herdrExpectedOwners()
	if err != nil {
		return false
	}
	for _, sid := range mine {
		if owner.Equals(sid) {
			return true
		}
	}
	return false
}

// closeGateLock frees a lock. Windows frees the locks of a closed file at a
// moment of its own choosing, so this one is unlocked first.
func closeGateLock(f *os.File) {
	unlockFile(f)
	f.Close()
}

// renameEntry puts from in the place of to, trying again for a moment: Windows
// refuses while another gate reads to.
func renameEntry(from, to string) error {
	for range 20 {
		err := os.Rename(from, to)
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
	return os.Rename(from, to)
}
