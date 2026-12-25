//go:build !windows && !linux

package main

import "golang.org/x/sys/unix"

const (
	ioctlGetTermios = unix.TIOCGETA
	ioctlSetTermios = unix.TIOCSETA
	// ioctlFlushTermios also drops what was typed and not read yet.
	ioctlFlushTermios = unix.TIOCSETAF
)
