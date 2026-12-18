package main

import (
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// attachParentProcess is AttachConsole's ATTACH_PARENT_PROCESS.
const attachParentProcess = ^uintptr(0)

var procAttachConsole = windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")

// dumpConsole is where --dump writes: stdout and stderr when the launch has
// them (redirected, piped), else the console of the terminal it was run
// from (a windowsgui build has none of its own), else nowhere.
func dumpConsole() (out, errOut io.Writer) {
	out, errOut = stdWriter(os.Stdout), stdWriter(os.Stderr)
	if out != nil && errOut != nil {
		return out, errOut
	}
	con := parentConsole()
	if out == nil {
		out = con
	}
	if errOut == nil {
		errOut = con
	}
	return out, errOut
}

// stdWriter is f when it is a handle that can be written, else nil.
func stdWriter(f *os.File) io.Writer {
	if f == nil {
		return nil
	}
	if _, err := windows.GetFileType(windows.Handle(f.Fd())); err != nil {
		return nil
	}
	return f
}

// parentConsole attaches to the console of the process that started this
// one and opens it for writing; io.Discard when there is none.
func parentConsole() io.Writer {
	if procAttachConsole.Find() != nil {
		return io.Discard
	}
	if r, _, _ := procAttachConsole.Call(attachParentProcess); r == 0 {
		return io.Discard
	}
	f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return io.Discard
	}
	return f
}
