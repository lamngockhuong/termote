package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func testAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	s, err := windows.WaitForSingleObject(h, 0)
	return err == nil && s == uint32(windows.WAIT_TIMEOUT)
}

func testKill(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

// testHasChild reports whether a process of these tests started by pid, which
// has ended, is still there, a suspended one too.
func testHasChild(pid int) bool {
	exe, _ := os.Executable()
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if int(e.ParentProcessID) == pid && strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), filepath.Base(exe)) {
			return true
		}
	}
	return false
}

// testPriority is this process's priority class and disk priority.
func testPriority() string {
	class, _ := windows.GetPriorityClass(windows.CurrentProcess())
	var disk uint32
	_, _, _ = gateNtdll.NewProc("NtQueryInformationProcess").Call(uintptr(windows.CurrentProcess()), processIoPriority, uintptr(unsafe.Pointer(&disk)), unsafe.Sizeof(disk), 0)
	return fmt.Sprintf("%#x %d", class, disk)
}

// leaveGroup is only asked for on Unix.
func leaveGroup(bool) {}
