package main

import (
	"encoding/binary"
	"errors"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// gateIODiskOnly: ri_diskio_bytes* count the disk alone.
const gateIODiskOnly = true

// proc_info(2) as libproc calls it (sys/proc_info.h, sys/resource.h).
const (
	procInfoPIDInfo   = 2
	procInfoPIDRusage = 9
	pidVnodePathInfo  = 9 // PROC_PIDVNODEPATHINFO
	rusageInfoV2      = 2

	// struct rusage_info_v2: a 16-byte UUID and 18 counters of 8 bytes, the
	// last two the bytes read from and written to the disk.
	rusageSize  = 16 + 18*8
	rusageRead  = 16 + 16*8
	rusageWrite = 16 + 17*8

	// struct proc_vnodepathinfo: the working directory, then the root, each a
	// struct vnode_info of 152 bytes and a path of 1024.
	vnodeInfoSize = 152
	vnodePathMax  = 1024
	vnodePathSize = 2 * (vnodeInfoSize + vnodePathMax)
)

// darwinProcInfo fills buf through proc_info(2), which reads only this user's
// processes, and returns what the call did.
func darwinProcInfo(call, pid, flavor, size uintptr, buf []byte) (int, error) {
	n, _, errno := syscall.Syscall6(unix.SYS_PROC_INFO, call, pid, flavor, 0, uintptr(unsafe.Pointer(&buf[0])), size)
	runtime.KeepAlive(buf)
	if errno != 0 {
		return 0, errno
	}
	return int(n), nil
}

func readGateIO() (gateIOTable, error) {
	t := gateIOTable{At: time.Now(), Procs: map[int]ioCounts{}}
	last := errors.New("the processes cannot be listed")
	for _, p := range gateProcs() {
		buf := make([]byte, rusageSize)
		if _, err := darwinProcInfo(procInfoPIDRusage, uintptr(p.pid), rusageInfoV2, 0, buf); err != nil {
			last = err
			continue
		}
		t.Procs[p.pid] = ioCounts{Start: p.start, Read: binary.LittleEndian.Uint64(buf[rusageRead:]), Write: binary.LittleEndian.Uint64(buf[rusageWrite:])}
	}
	if len(t.Procs) == 0 {
		return t, last
	}
	return t, nil
}

// procCwd is pid's working directory, "" when it cannot be read.
func procCwd(pid int) string {
	buf := make([]byte, vnodePathSize)
	n, err := darwinProcInfo(procInfoPIDInfo, uintptr(pid), pidVnodePathInfo, vnodePathSize, buf)
	if err != nil || n < vnodePathSize {
		return ""
	}
	return unix.ByteSliceToString(buf[vnodeInfoSize : vnodeInfoSize+vnodePathMax])
}
