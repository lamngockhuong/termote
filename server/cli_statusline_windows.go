//go:build windows

package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// rawStatuslineCmdLine gives cmd.exe the user's command as written: Go
// would escape its quotes with backslashes, which cmd.exe does not read.
func rawStatuslineCmdLine(cmd *exec.Cmd, name, command string) {
	if !strings.EqualFold(filepath.Base(name), "cmd.exe") {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + command + `"`}
}
