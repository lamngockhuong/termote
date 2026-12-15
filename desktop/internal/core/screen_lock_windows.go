//go:build windows

package core

import (
	"encoding/binary"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wtsapi32                        = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformationW = wtsapi32.NewProc("WTSQuerySessionInformationW")
)

const (
	wtsCurrentSession = ^uint32(0) // WTS_CURRENT_SESSION
	wtsSessionInfoEx  = 25         // WTSSessionInfoEx
)

// screenLocked reads the session's WTSINFOEX_LEVEL1_W.SessionFlags:
// WTS_SESSIONSTATE_LOCK (0) or WTS_SESSIONSTATE_UNLOCK (1).
func screenLocked() (locked, known bool) {
	if procWTSQuerySessionInformationW.Find() != nil {
		return false, false
	}
	var buf *byte
	var n uint32
	r, _, _ := procWTSQuerySessionInformationW.Call(0, uintptr(wtsCurrentSession), wtsSessionInfoEx,
		uintptr(unsafe.Pointer(&buf)), uintptr(unsafe.Pointer(&n)))
	if r == 0 || buf == nil {
		return false, false
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buf)))
	return sessionFlagsLocked(unsafe.Slice(buf, n))
}

// sessionFlagsLocked reads a WTSINFOEXW of level 1: Level (a DWORD), then
// the union, 8-aligned (it holds LARGE_INTEGERs): SessionId, SessionState,
// SessionFlags.
func sessionFlagsLocked(b []byte) (locked, known bool) {
	if len(b) < 20 || binary.LittleEndian.Uint32(b[0:4]) != 1 {
		return false, false
	}
	switch binary.LittleEndian.Uint32(b[16:20]) {
	case 0:
		return true, true
	case 1:
		return false, true
	}
	return false, false
}
