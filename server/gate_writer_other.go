//go:build !linux

package main

import "context"

// gateTopWriter: this system gives no cheap figure for one process's writes to
// a disk, so the waiting line names none.
func gateTopWriter(context.Context) string { return "" }
