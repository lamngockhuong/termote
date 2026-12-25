package main

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Disk activity for the gate. Each OS reads the counters of its physical disks
// (readGateDisks) and names the ones behind a path (gateDisksOf); what follows
// is free of build tags, so every OS tests it.

// diskCounters are one disk's cumulative counters. IOTime adds up the time
// every request took; Busy is the time at least one was in flight, valid with
// HasBusy.
type diskCounters struct {
	ReadBytes, WriteBytes uint64
	Ops                   uint64
	IOTime                time.Duration
	Busy                  time.Duration
	HasBusy               bool
}

// gateDiskTable is every physical disk's counters at one moment.
type gateDiskTable struct {
	At    time.Time
	Disks map[string]diskCounters
}

// gateMinOps is how many requests must end between two samples for their
// average time to say anything: one slow flush on an idle disk does not.
const gateMinOps = 10

// diskActivity compares two samples, sorted by name. A disk that came, went
// or whose counters started again is left out.
func diskActivity(prev, cur gateDiskTable) []gateDiskActivity {
	wall := cur.At.Sub(prev.At)
	if wall <= 0 {
		return nil
	}
	var out []gateDiskActivity
	for name, c := range cur.Disks {
		p, ok := prev.Disks[name]
		if !ok || c.Ops < p.Ops || c.ReadBytes < p.ReadBytes || c.WriteBytes < p.WriteBytes || c.IOTime < p.IOTime {
			continue
		}
		a := gateDiskActivity{
			Name:     name,
			ReadBps:  round1(float64(c.ReadBytes-p.ReadBytes) / wall.Seconds()),
			WriteBps: round1(float64(c.WriteBytes-p.WriteBytes) / wall.Seconds()),
		}
		if c.HasBusy {
			// An idle clock read late makes the busy time go back a little.
			v := round1(min(max(float64(c.Busy-p.Busy)/float64(wall)*100, 0), 100))
			a.Busy = &v
		}
		if n := c.Ops - p.Ops; n >= gateMinOps {
			v := round1(float64(c.IOTime-p.IOTime) / float64(n) / float64(time.Millisecond))
			a.LatencyMs = &v
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// virtualDisk matches the names of Linux block devices that are not a disk of
// their own: memory, files, and what is layered on other disks.
var virtualDisk = regexp.MustCompile(`^(loop|ram|zram|dm-|md|sr|fd)\d`)

// parseDiskstats reads Linux /proc/diskstats: major, minor, name, then reads
// completed, merged, sectors, ms reading, writes completed, merged, sectors,
// ms writing, in flight, ms busy, weighted ms, and more on newer kernels. A
// sector is 512 bytes whatever the disk's own. Partitions are left out: their
// disk counts the same requests.
func parseDiskstats(b []byte) (map[string]diskCounters, error) {
	all := map[string]diskCounters{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) < 14 {
			return nil, errSysFormat
		}
		if virtualDisk.MatchString(f[2]) {
			continue
		}
		var v [10]uint64
		for i := range v {
			n, err := strconv.ParseUint(f[3+i], 10, 64)
			if err != nil {
				return nil, errSysFormat
			}
			v[i] = n
		}
		all[f[2]] = diskCounters{
			ReadBytes: v[2] * 512, WriteBytes: v[6] * 512, Ops: v[0] + v[4],
			IOTime: time.Duration(v[3]+v[7]) * time.Millisecond,
			Busy:   time.Duration(v[9]) * time.Millisecond, HasBusy: true,
		}
	}
	for name := range all {
		if _, ok := all[partitionDisk(name)]; ok {
			delete(all, name)
		}
	}
	return all, nil
}

// partitionDisk is the disk a partition name belongs to by Linux's naming:
// sda1 is on sda, nvme0n1p2 on nvme0n1. "" for a name that is no partition's.
func partitionDisk(name string) string {
	base := strings.TrimRight(name, "0123456789")
	if base == name || base == "" {
		return ""
	}
	if p, ok := strings.CutSuffix(base, "p"); ok && p != "" && p[len(p)-1] >= '0' && p[len(p)-1] <= '9' {
		return p
	}
	return base
}

// ioregStat matches one counter of an IOBlockStorageDriver's "Statistics".
var ioregStat = regexp.MustCompile(`"([^"]+)"=(\d+)`)

// ioregName matches the BSD name of a disk, partition or volume.
var ioregName = regexp.MustCompile(`"BSD Name" = "([^"]+)"`)

// parseIoreg reads `ioreg -r -c IOBlockStorageDriver -l -w 0` (macOS): one tree
// for each driver, with its counters, over the disk, the partitions and the
// volumes on it. It returns the counters by the disk's name (the first in the
// tree) and the disk of every name in the tree. Times are nanoseconds. macOS
// gives no busy time.
func parseIoreg(b []byte) (map[string]diskCounters, map[string]string, error) {
	disks, on := map[string]diskCounters{}, map[string]string{}
	var cur *diskCounters
	disk := ""
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "+-o ") {
			cur, disk = nil, ""
			continue
		}
		if _, stats, ok := strings.Cut(line, `"Statistics" = {`); ok && cur == nil {
			n := map[string]uint64{}
			for _, m := range ioregStat.FindAllStringSubmatch(stats, -1) {
				if v, err := strconv.ParseUint(m[2], 10, 64); err == nil {
					n[m[1]] = v
				}
			}
			cur = &diskCounters{
				ReadBytes: n["Bytes (Read)"], WriteBytes: n["Bytes (Write)"],
				Ops:    n["Operations (Read)"] + n["Operations (Write)"],
				IOTime: time.Duration(n["Total Time (Read)"] + n["Total Time (Write)"]),
			}
			continue
		}
		m := ioregName.FindStringSubmatch(line)
		if m == nil || cur == nil {
			continue
		}
		if disk == "" {
			disk = m[1]
			disks[disk] = *cur
		}
		on[m[1]] = disk
	}
	if len(disks) == 0 {
		return nil, nil, errSysFormat
	}
	return disks, on, nil
}
