//go:build !windows

package main

import "os"

// gateOwnFile reports whether path belongs to the user running this process.
func gateOwnFile(path string) bool { return ownedByServer(path) }

// closeGateLock lets go of a lock this process may share with the guard: only
// the last one to close it frees it.
func closeGateLock(f *os.File) { f.Close() }

func renameEntry(from, to string) error { return os.Rename(from, to) }
