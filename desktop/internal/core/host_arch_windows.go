package core

import (
	"runtime"

	"golang.org/x/sys/windows"
)

// imageFileMachineARM64 is IMAGE_FILE_MACHINE_ARM64 (winnt.h).
const imageFileMachineARM64 = 0xAA64

// hostArch is this machine's processor architecture, as GOARCH names it.
// The x64 app runs emulated on an ARM64 machine, and runtime.GOARCH is then
// not the machine's.
func hostArch() string {
	var process, native uint16
	if err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &native); err == nil && native == imageFileMachineARM64 {
		return "arm64"
	}
	return runtime.GOARCH
}
