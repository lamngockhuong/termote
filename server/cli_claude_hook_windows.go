package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// openParent watches the hook's parent through a handle to it: Windows
// keeps the parent pid in the hook's own process entry after the parent
// exits, so os.Getppid never changes.
func openParent() parentWatch {
	return openProcessWatch(os.Getppid(), windows.CurrentProcess())
}

// openProcessWatch opens pid with SYNCHRONIZE; alive reports whether the
// process is not yet signalled (has not exited). A pid that cannot be
// opened, or whose process was created after self (the parent exited and
// its pid went to a new process before the handle was opened), is taken as
// gone.
func openProcessWatch(pid int, self windows.Handle) parentWatch {
	gone := parentWatch{alive: func() bool { return false }, release: func() {}}
	if pid <= 0 {
		return gone
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return gone
	}
	parentCreated, ok1 := processCreated(h)
	selfCreated, ok2 := processCreated(self)
	if !ok1 || !ok2 || parentCreated > selfCreated {
		windows.CloseHandle(h)
		return gone
	}
	return parentWatch{
		alive: func() bool {
			ev, err := windows.WaitForSingleObject(h, 0)
			return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
		},
		release: func() { windows.CloseHandle(h) },
	}
}

// processCreated is the process's creation time as a FILETIME count.
func processCreated(h windows.Handle) (uint64, bool) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return 0, false
	}
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime), true
}
