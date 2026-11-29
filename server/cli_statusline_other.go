//go:build !windows

package main

import "os/exec"

// rawStatuslineCmdLine: only Windows has a command line to keep raw.
func rawStatuslineCmdLine(*exec.Cmd, string, string) {}
