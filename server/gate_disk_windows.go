package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ioctlDiskPerformance = 0x70020
	ioctlVolumeExtents   = 0x560000
	gateMaxDrives        = 32
)

// diskPerformance is DISK_PERFORMANCE (88 bytes); times are 100 ns units.
type diskPerformance struct {
	BytesRead, BytesWritten       int64
	ReadTime, WriteTime, IdleTime int64
	ReadCount, WriteCount         uint32
	QueueDepth, SplitCount        uint32
	QueryTime                     int64
	StorageDeviceNumber           uint32
	StorageManagerName            [8]uint16
	_                             uint32
}

// volumeExtents is VOLUME_DISK_EXTENTS with room for a volume over several
// disks.
type volumeExtents struct {
	Count   uint32
	_       uint32
	Extents [gateMaxDrives]struct {
		Disk           uint32
		_              uint32
		Offset, Length int64
	}
}

// openGateDevice opens a device for its counters only: no access right is
// asked for, so an ordinary user may.
func openGateDevice(name string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}

func gateDriveName(n uint32) string { return fmt.Sprintf("PhysicalDrive%d", n) }

func readGateDisks() (gateDiskTable, error) {
	t := gateDiskTable{At: time.Now(), Disks: map[string]diskCounters{}}
	var last error
	for n := range uint32(gateMaxDrives) {
		name := gateDriveName(n)
		h, err := openGateDevice(`\\.\` + name)
		if err != nil {
			continue
		}
		var p diskPerformance
		var got uint32
		err = windows.DeviceIoControl(h, ioctlDiskPerformance, nil, 0, (*byte)(unsafe.Pointer(&p)), uint32(unsafe.Sizeof(p)), &got, nil)
		windows.CloseHandle(h)
		if err != nil {
			last = err
			continue
		}
		t.Disks[name] = windowsDiskCounters(p)
	}
	if len(t.Disks) == 0 {
		return t, last
	}
	return t, nil
}

func windowsDiskCounters(p diskPerformance) diskCounters {
	return diskCounters{
		ReadBytes: uint64(p.BytesRead), WriteBytes: uint64(p.BytesWritten),
		Ops:    uint64(p.ReadCount) + uint64(p.WriteCount),
		IOTime: time.Duration(p.ReadTime+p.WriteTime) * 100,
		Busy:   time.Duration(max(p.QueryTime-p.IdleTime, 0)) * 100, HasBusy: true,
	}
}

// gateVolumeID is the root of the volume holding path.
func gateVolumeID(path string) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	if windows.GetVolumePathName(p, &buf[0], uint32(len(buf))) != nil {
		return ""
	}
	return strings.ToUpper(windows.UTF16ToString(buf))
}

// gateDisksOf names the physical disks the volume holding path lies on.
func gateDisksOf(path string) []string {
	root, err := windows.UTF16PtrFromString(gateVolumeID(path))
	if err != nil {
		return nil
	}
	buf := make([]uint16, windows.MAX_PATH)
	if windows.GetVolumeNameForVolumeMountPoint(root, &buf[0], uint32(len(buf))) != nil {
		return nil
	}
	h, err := openGateDevice(strings.TrimSuffix(windows.UTF16ToString(buf), `\`))
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(h)
	var e volumeExtents
	var got uint32
	if windows.DeviceIoControl(h, ioctlVolumeExtents, nil, 0, (*byte)(unsafe.Pointer(&e)), uint32(unsafe.Sizeof(e)), &got, nil) != nil {
		return nil
	}
	var out []string
	for _, x := range e.Extents[:min(e.Count, gateMaxDrives)] {
		out = append(out, gateDriveName(x.Disk))
	}
	return out
}

func gateLocalFS(path string) bool {
	if strings.HasPrefix(filepath.VolumeName(path), `\\`) {
		return false
	}
	p, err := windows.UTF16PtrFromString(gateVolumeID(path))
	return err == nil && windows.GetDriveType(p) != windows.DRIVE_REMOTE
}
