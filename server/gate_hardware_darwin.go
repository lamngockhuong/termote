package main

import "golang.org/x/sys/unix"

func machineCPUs() int {
	n, _ := unix.SysctlUint32("hw.ncpu")
	return int(n)
}

func machineMemory() uint64 {
	n, _ := unix.SysctlUint64("hw.memsize")
	return n
}
