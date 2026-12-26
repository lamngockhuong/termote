//go:build !linux && !darwin && !windows

package main

func machineCPUs() int      { return 0 }
func machineMemory() uint64 { return 0 }
