//go:build !windows

package main

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// gateSignals end a command, and reach the gate before or beside it.
func gateSignals() []os.Signal {
	return []os.Signal{syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP}
}

// gateStopSignals stop a job of a shell: Ctrl-Z, or a job in the background
// that touches the terminal.
func gateStopSignals() []os.Signal {
	return []os.Signal{syscall.SIGTSTP, syscall.SIGTTIN, syscall.SIGTTOU}
}

// stopSelf stops this process as the signal it took would have, until the
// shell continues it. Like the kernel it does nothing where no shell could: a
// gate stopped there would keep its slot for good. It returns only once it was
// continued: the caller holds what keeps the queue's lock from being taken.
func stopSelf() {
	if !gateOrphaned() {
		stopProcess()
	}
}

// fromTerminal reports whether sig came from the terminal, which gives Ctrl-C
// and Ctrl-\ to every process of the group in the foreground, the command too.
// Standard input says nothing of it: it may be a file.
func fromTerminal(sig os.Signal) bool {
	if sig != syscall.SIGINT && sig != syscall.SIGQUIT {
		return false
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDONLY|syscall.O_NOCTTY, 0)
	if err != nil {
		return false
	}
	defer tty.Close()
	group, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCGPGRP)
	return err == nil && group == syscall.Getpgrp()
}
