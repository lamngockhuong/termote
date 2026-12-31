//go:build !windows

package core

import "runtime"

// hostArch is this machine's processor architecture, as GOARCH names it.
func hostArch() string { return runtime.GOARCH }
