//go:build !windows

package main

import (
	"io"
	"os"
)

// dumpConsole is where --dump writes: stdout and stderr.
func dumpConsole() (out, errOut io.Writer) { return os.Stdout, os.Stderr }
