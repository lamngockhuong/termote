package main

import (
	"os"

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
