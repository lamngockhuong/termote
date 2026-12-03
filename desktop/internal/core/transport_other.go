//go:build !windows

package core

import "os/exec"

// hideWindow: only Windows opens a console window for a child.
func hideWindow(*exec.Cmd) {}
