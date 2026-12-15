//go:build !windows

package core

// StartupTaskLaunch: only the Store's copy on Windows is started by a
// StartupTask.
func StartupTaskLaunch() bool { return false }
