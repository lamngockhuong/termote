//go:build !windows

package main

import (
	"errors"
	"io/fs"
	"os"
)

// makeSetupLink makes rel in the worktree a symlink to target (absolute, in
// the main checkout); "" when made, "exists" when something is there, or
// why it was refused.
func makeSetupLink(dst *os.Root, _ string, rel, target string, _ bool) string {
	err := dst.Symlink(target, rel)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, fs.ErrExist):
		return "exists"
	}
	return "the symlink cannot be made"
}
