package main

import (
	"errors"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// gateIODiskOnly: GetProcessIoCounters adds up files, pipes and the network.
const gateIODiskOnly = false

var procGetProcessIoCounters = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessIoCounters")

func readGateIO() (gateIOTable, error) {
	t := gateIOTable{At: time.Now(), Procs: map[int]ioCounts{}}
	err := toolhelpProcesses(func(pid, _ int) {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		if err != nil {
			return
		}
		defer windows.CloseHandle(h)
		start, _ := gateStartOfHandle(h)
		var c windows.IO_COUNTERS
		if ok, _, _ := procGetProcessIoCounters.Call(uintptr(h), uintptr(unsafe.Pointer(&c))); ok != 0 {
			t.Procs[pid] = ioCounts{Read: c.ReadTransferCount, Write: c.WriteTransferCount, Start: start}
		}
	})
	if err == nil && len(t.Procs) == 0 {
		err = errors.New("no process can be read")
	}
	return t, err
}

// procCwd is pid's working directory from its process parameters, as procEnv
// reads its environment. Only a path on a drive letter is returned: a share
// would be visited to find its repository.
func procCwd(pid int) string {
	h, params, ok := procParameters(pid)
	if !ok {
		return ""
	}
	defer windows.CloseHandle(h)
	var layout windows.RTL_USER_PROCESS_PARAMETERS
	at := params + unsafe.Offsetof(layout.CurrentDirectory) + unsafe.Offsetof(layout.CurrentDirectory.DosPath)
	var length uint16
	if windows.ReadProcessMemory(h, at+unsafe.Offsetof(layout.CurrentDirectory.DosPath.Length), (*byte)(unsafe.Pointer(&length)), unsafe.Sizeof(length), nil) != nil || length < 2 {
		return ""
	}
	text, ok := procReadWord(h, at+unsafe.Offsetof(layout.CurrentDirectory.DosPath.Buffer))
	if !ok || text == 0 {
		return ""
	}
	buf := make([]uint16, length/2)
	if windows.ReadProcessMemory(h, text, (*byte)(unsafe.Pointer(&buf[0])), uintptr(len(buf))*2, nil) != nil {
		return ""
	}
	dir := windows.UTF16ToString(buf)
	if !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 {
		return ""
	}
	return filepath.Clean(dir)
}
