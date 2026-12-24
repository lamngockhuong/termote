package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// gateIODiskOnly: read_bytes and write_bytes are what went to storage.
const gateIODiskOnly = true

// readGateIO reads /proc/<pid>/io of every process it may: this user's.
func readGateIO() (gateIOTable, error) {
	t := gateIOTable{At: time.Now(), Procs: map[int]ioCounts{}, Parents: map[int]int{}}
	for _, p := range gateProcs() {
		t.Parents[p.pid] = p.ppid
		b, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(p.pid), "io"))
		if err != nil {
			continue
		}
		if c, ok := parseProcIO(b); ok {
			c.Start = p.start
			t.Procs[p.pid] = c
		}
	}
	if len(t.Procs) == 0 {
		return t, errSysFormat // not even this process: a kernel without the file
	}
	return t, nil
}

func parseProcIO(b []byte) (c ioCounts, ok bool) {
	found := 0
	for _, line := range bytes.Split(b, []byte("\n")) {
		name, value, _ := strings.Cut(string(line), ": ")
		into := map[string]*uint64{"read_bytes": &c.Read, "write_bytes": &c.Write}[name]
		if into == nil {
			continue
		}
		n, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return ioCounts{}, false
		}
		*into = n
		found++
	}
	return c, found == 2
}

// procCwd is pid's working directory, "" when it cannot be read or is gone.
func procCwd(pid int) string {
	dir, err := os.Readlink(filepath.Join(procRoot, strconv.Itoa(pid), "cwd"))
	if err != nil || !filepath.IsAbs(dir) || strings.HasSuffix(dir, " (deleted)") {
		return ""
	}
	return dir
}
