package main

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// hardware is what this machine has, or a container may use of it; 0 is not
// known. It is the same for every process here: runtime.NumCPU follows the
// affinity a process was started with, so two gates could count differently.
type hardware struct {
	cpus   int
	memory uint64 // bytes
}

// gateHardware is read once per process. A variable for tests.
var gateHardware = sync.OnceValue(func() hardware { return readHardware(systemScope(), "/sys/fs/cgroup") })

// gateDefaultSlots is the number of slots of a user who set none.
func gateDefaultSlots() int { return gateHardware().slots() }

// slots is how many heavy commands h has room for: one for every 4 CPUs and
// every 6 GB, from 2 to 6. 2 where either is not known.
func (h hardware) slots() int {
	const cpus, memory, least, most = 4, 6 << 30, 2, 6
	if h.cpus <= 0 || h.memory == 0 {
		return least
	}
	return max(least, min(h.cpus/cpus, int(min(h.memory/memory, most)), most))
}

func readHardware(scope, cgroup string) hardware {
	h := hardware{machineCPUs(), machineMemory()}
	if scope == scopeContainer {
		h = containerHardware(cgroup, h)
	}
	return h
}

// containerHardware is what the container whose cgroup is mounted at root may
// use of the machine h: the least of its CPU quota, rounded up, its cpuset and
// the machine's CPUs, and its memory limit. Where no file says whether there is
// a limit it is not known: the machine's own number would be a guess.
func containerHardware(root string, h hardware) hardware {
	read := func(names ...string) (string, bool) {
		for _, name := range names {
			if b, err := os.ReadFile(filepath.Join(root, name)); err == nil {
				return strings.TrimSpace(string(b)), true
			}
		}
		return "", false
	}
	least, told := h.cpus, false
	limit := func(n int) {
		if n > 0 {
			least = min(least, n)
		}
	}
	if s, ok := read("cpu.max"); ok {
		told = true
		quota, period, _ := strings.Cut(s, " ")
		limit(quotaCPUs(quota, period))
	} else if quota, ok := read("cpu/cpu.cfs_quota_us"); ok {
		told = true
		period, _ := read("cpu/cpu.cfs_period_us")
		limit(quotaCPUs(quota, period))
	}
	// The machine's own root cgroup has a cpuset and neither limit: a container
	// that sees that one cannot tell what it may use.
	_, limited := read("memory.max")
	_, v1 := read("cpuset/cpuset.cpus")
	if s, ok := read("cpuset.cpus.effective", "cpuset/cpuset.effective_cpus", "cpuset/cpuset.cpus"); ok && (told || limited || v1) {
		told = true
		limit(cpusetCPUs(s))
	}
	if !told {
		least = 0
	}
	if s, ok := read("memory.max", "memory/memory.limit_in_bytes"); !ok {
		h.memory = 0
	} else if n, err := strconv.ParseUint(s, 10, 64); err == nil && n > 0 {
		h.memory = min(h.memory, n) // without a limit "max", or more than any machine has
	}
	h.cpus = least
	return h
}

// quotaCPUs is a CPU quota in whole CPUs, 0 without one ("max", -1).
func quotaCPUs(quota, period string) int {
	q, err1 := strconv.ParseFloat(quota, 64)
	p, err2 := strconv.ParseFloat(period, 64)
	if err1 != nil || err2 != nil || !(q > 0) || !(p > 0) || q/p > math.MaxInt32 {
		return 0
	}
	return int(math.Ceil(q / p))
}

// cpusetCPUs counts the CPUs of a list such as 0-3,8; 0 when it is not one.
func cpusetCPUs(list string) int {
	n := 0
	for _, part := range strings.Split(list, ",") {
		from, to, ranged := strings.Cut(strings.TrimSpace(part), "-")
		if !ranged {
			to = from
		}
		a, err1 := strconv.ParseUint(from, 10, 16)
		b, err2 := strconv.ParseUint(to, 10, 16)
		if err1 != nil || err2 != nil || b < a {
			return 0
		}
		n += int(b-a) + 1
	}
	return n
}

// countProcStatCPUs counts the cpuN lines of Linux /proc/stat: the CPUs that
// are online, whichever of them this process may use.
func countProcStatCPUs(b []byte) int {
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		name, _, _ := strings.Cut(line, " ")
		if id, ok := strings.CutPrefix(name, "cpu"); ok && id != "" {
			if _, err := strconv.Atoi(id); err == nil {
				n++
			}
		}
	}
	return n
}
