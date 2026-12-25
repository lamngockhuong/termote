//go:build linux

package main

import "golang.org/x/sys/unix"

const (
	ioctlGetTermios = unix.TCGETS
	ioctlSetTermios = unix.TCSETS
	// ioctlFlushTermios also drops what was typed and not read yet.
	ioctlFlushTermios = unix.TCSETSF
)
