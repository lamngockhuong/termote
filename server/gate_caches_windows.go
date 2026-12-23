package main

import (
	"cmp"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// diskUseOf gives the length of a file: Windows tells neither its links nor
// its blocks without opening it. A folder that is a mount point is no folder
// to Go, so none is entered.
func diskUseOf(fi fs.FileInfo) diskUse {
	if fi.IsDir() {
		return diskUse{}
	}
	return diskUse{bytes: uint64(fi.Size())}
}

// cacheCommand is the program exe with args, started in dir; a batch file goes
// through cmd.exe as in the gate.
func cacheCommand(ctx context.Context, exe string, args []string, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir, cmd.SysProcAttr = dir, &syscall.SysProcAttr{}
	cmd.Err = cmp.Or(cmd.Err, throughCmd(cmd, dir)) // told when it is started
	return cmd
}

// dropTyped forgets what was typed at the terminal f and not read yet.
func dropTyped(f *os.File) { _ = windows.FlushConsoleInputBuffer(windows.Handle(f.Fd())) }
