//go:build !linux && !darwin && !windows

package main

// collectLoad has nothing to read on other systems.
func collectLoad(scope string, prev cpuTimes) (systemStats, cpuTimes, sysErrors) {
	return systemStats{Scope: scope}, prev, sysErrors{}
}
