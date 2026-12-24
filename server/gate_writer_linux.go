package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// gateWriterGap is how far apart the two looks of gateTopWriter are.
const gateWriterGap = 500 * time.Millisecond

// gateTopWriter names the program writing most to the disk, "" when none
// stands out or its counters are another user's.
func gateTopWriter(ctx context.Context) string {
	before := writtenBytes("/proc")
	select {
	case <-ctx.Done():
		return ""
	case <-time.After(gateWriterGap):
	}
	return topWriter("/proc", before, writtenBytes("/proc"))
}

func topWriter(proc string, before, after map[string]uint64) string {
	best, most := "", uint64(0)
	for pid, n := range after {
		if was, ok := before[pid]; ok && n > was && n-was > most {
			best, most = pid, n-was
		}
	}
	if best == "" {
		return ""
	}
	name, _ := os.ReadFile(filepath.Join(proc, best, "comm"))
	return cutLabel(string(name))
}

// writtenBytes reads write_bytes of every /proc/<pid>/io it may.
func writtenBytes(proc string) map[string]uint64 {
	dirs, _ := os.ReadDir(proc)
	out := map[string]uint64{}
	for _, d := range dirs {
		if _, err := strconv.Atoi(d.Name()); err != nil {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(proc, d.Name(), "io"))
		_, rest, ok := bytes.Cut(b, []byte("\nwrite_bytes: "))
		if !ok {
			continue
		}
		line, _, _ := bytes.Cut(rest, []byte("\n"))
		if n, err := strconv.ParseUint(string(line), 10, 64); err == nil {
			out[d.Name()] = n
		}
	}
	return out
}
