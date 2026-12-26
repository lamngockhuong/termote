package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// allProcessorGroups is ALL_PROCESSOR_GROUPS.
const allProcessorGroups = 0xffff

func machineCPUs() int { return int(windows.GetActiveProcessorCount(allProcessorGroups)) }

func machineMemory() uint64 {
	m := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0
	}
	return m.TotalPhys
}
