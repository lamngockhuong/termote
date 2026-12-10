//go:build !windows

package main

import "os"

// openParent: once Claude Code exits, the hook is reparented (to init or a
// subreaper), so its parent pid changes.
func openParent() parentWatch {
	parent := os.Getppid()
	return parentWatch{
		alive:   func() bool { return os.Getppid() == parent },
		release: func() {},
	}
}
