//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func hideWindow(*exec.Cmd) {}

func rssOf(pid int) int64 {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "kB")), 10, 64)
			return kb * 1024
		}
	}
	return 0
}

func selfRSS() int64 { return rssOf(os.Getpid()) }

// treeRSS adds the RSS of every descendant (WebKitWebProcess,
// WebKitNetworkProcess) to this process's (Linux /proc; 0 elsewhere).
func treeRSS() int64 {
	parent := map[int]int{}
	dirs, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, d := range dirs {
		b, err := os.ReadFile(d)
		if err != nil {
			continue
		}
		s := string(b)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			continue
		}
		f := strings.Fields(s[i+1:])
		if len(f) < 2 {
			continue
		}
		pid, _ := strconv.Atoi(strings.Split(d, "/")[2])
		pp, _ := strconv.Atoi(f[1])
		parent[pid] = pp
	}
	self := os.Getpid()
	var total int64
	for pid := range parent {
		for p := pid; p > 1; p = parent[p] {
			if p == self {
				total += rssOf(pid)
				break
			}
		}
	}
	return total + rssOf(self)
}
