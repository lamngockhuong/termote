package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func readGateDisks() (gateDiskTable, error) {
	b, err := os.ReadFile("/proc/diskstats")
	if err != nil {
		return gateDiskTable{}, err
	}
	disks, err := parseDiskstats(b)
	return gateDiskTable{At: time.Now(), Disks: disks}, err
}

// gateVolumeID tells filesystems apart; "" when it cannot.
func gateVolumeID(path string) string {
	var st unix.Stat_t
	if unix.Stat(path, &st) != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", unix.Major(uint64(st.Dev)), unix.Minor(uint64(st.Dev)))
}

// gateDisksOf names the physical disks behind path, none for a filesystem in
// memory or over a network.
func gateDisksOf(path string) []string {
	return linuxDisksOf(gateVolumeID(path), "/sys/dev/block", "/proc/self/mountinfo")
}

// linuxDisksOf follows the device number id (major:minor) through sysfs. A
// filesystem with a number of its own (btrfs) is looked up in mountinfo for
// the device it is on.
func linuxDisksOf(id, blockDir, mountinfo string) []string {
	if id == "" {
		return nil
	}
	if strings.HasPrefix(id, "0:") {
		dev := mountSource(mountinfo, id)
		if !strings.HasPrefix(dev, "/dev/") {
			return nil
		}
		var st unix.Stat_t
		if unix.Stat(dev, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFBLK {
			return nil
		}
		id = fmt.Sprintf("%d:%d", unix.Major(uint64(st.Rdev)), unix.Minor(uint64(st.Rdev)))
	}
	dir, err := filepath.EvalSymlinks(filepath.Join(blockDir, id))
	if err != nil {
		return nil
	}
	var out []string
	physicalDisks(dir, 0, &out)
	return out
}

// physicalDisks adds the disks under the sysfs block device dir: what an
// encrypted, LVM or RAID device is built on, and the disk of a partition.
func physicalDisks(dir string, depth int, out *[]string) {
	slaves, _ := os.ReadDir(filepath.Join(dir, "slaves"))
	if len(slaves) > 0 && depth < 8 {
		for _, s := range slaves {
			if d, err := filepath.EvalSymlinks(filepath.Join(dir, "slaves", s.Name())); err == nil {
				physicalDisks(d, depth+1, out)
			}
		}
		return
	}
	if fileExists(filepath.Join(dir, "partition")) {
		dir = filepath.Dir(dir)
	}
	if name := filepath.Base(dir); !slices.Contains(*out, name) {
		*out = append(*out, name)
	}
}

// mountSource is the source of the mount whose device number is id: the
// field after the filesystem type, past the " - " separator.
func mountSource(mountinfo, id string) string {
	f, err := os.Open(mountinfo)
	if err != nil {
		return ""
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		left, right, ok := strings.Cut(sc.Text(), " - ")
		l, r := strings.Fields(left), strings.Fields(right)
		if ok && len(l) > 2 && len(r) > 1 && l[2] == id {
			return r[1]
		}
	}
	return ""
}

// gateLocalFS reports whether path is on a filesystem of this machine.
func gateLocalFS(path string) bool {
	var st unix.Statfs_t
	if unix.Statfs(path, &st) != nil {
		return false
	}
	switch uint32(st.Type) {
	case unix.NFS_SUPER_MAGIC, unix.SMB_SUPER_MAGIC, unix.SMB2_SUPER_MAGIC, unix.CIFS_SUPER_MAGIC,
		unix.CEPH_SUPER_MAGIC, unix.AFS_SUPER_MAGIC, unix.FUSE_SUPER_MAGIC:
		return false
	}
	return true
}
