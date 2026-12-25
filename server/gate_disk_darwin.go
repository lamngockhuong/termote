package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// gateDiskNames maps every disk, partition and volume of the last reading to
// its physical disk, for gateDisksOf.
var gateDiskNames struct {
	sync.Mutex
	on map[string]string
}

func readGateDisks() (gateDiskTable, error) {
	out, err := runSysCommand("ioreg", "-r", "-c", "IOBlockStorageDriver", "-l", "-w", "0")
	if err != nil {
		return gateDiskTable{}, err
	}
	disks, on, err := parseIoreg(out)
	if err != nil {
		return gateDiskTable{}, err
	}
	gateDiskNames.Lock()
	gateDiskNames.on = on
	gateDiskNames.Unlock()
	return gateDiskTable{At: time.Now(), Disks: disks}, nil
}

func gateVolumeID(path string) string {
	var st unix.Stat_t
	if unix.Stat(path, &st) != nil {
		return ""
	}
	return fmt.Sprint(st.Dev)
}

// gateDisksOf names the physical disk under path's volume (/dev/disk3s5).
func gateDisksOf(path string) []string {
	var st unix.Statfs_t
	if unix.Statfs(path, &st) != nil {
		return nil
	}
	name := strings.TrimPrefix(unix.ByteSliceToString(st.Mntfromname[:]), "/dev/")
	gateDiskNames.Lock()
	on := gateDiskNames.on
	gateDiskNames.Unlock()
	if on == nil {
		if _, err := readGateDisks(); err != nil {
			return nil
		}
		gateDiskNames.Lock()
		on = gateDiskNames.on
		gateDiskNames.Unlock()
	}
	if d := on[name]; d != "" {
		return []string{d}
	}
	return nil
}

func gateLocalFS(path string) bool {
	var st unix.Statfs_t
	return unix.Statfs(path, &st) == nil && st.Flags&unix.MNT_LOCAL != 0
}
