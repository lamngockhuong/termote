//go:build !linux && !darwin && !windows

package main

func readGateDisks() (gateDiskTable, error) { return gateDiskTable{}, nil }

func gateVolumeID(path string) string { return path }

func gateDisksOf(string) []string { return nil }

func gateLocalFS(string) bool { return true }
