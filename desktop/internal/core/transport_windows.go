//go:build windows

package core

import (
	"os/exec"
	"syscall"
)

// createNoWindow keeps a console child of this GUI app (Termote, wsl.exe)
// from opening a console window of its own.
const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
