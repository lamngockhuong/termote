//go:build !windows

package core

import "os"

// openAppend opens name for appending, made 0600 when new.
func openAppend(name string) (*os.File, error) {
	return os.OpenFile(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
}

// readShared reads name.
func readShared(name string) ([]byte, error) { return os.ReadFile(name) }

// openRead opens name for reading.
func openRead(name string) (*os.File, error) { return os.Open(name) }

// truncateShared empties name; an appending handle writes at its new end.
func truncateShared(name string) error { return os.Truncate(name, 0) }

// realFolder is dir: no folder is redirected here.
func realFolder(dir string) string { return dir }
