package main

import "os"

func machineCPUs() int {
	b, _ := os.ReadFile("/proc/stat")
	return countProcStatCPUs(b)
}

func machineMemory() uint64 {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	m, _, err := parseMeminfo(b)
	if err != nil {
		return 0
	}
	return m.Total
}
