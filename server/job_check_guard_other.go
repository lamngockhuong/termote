//go:build !linux && !darwin

package main

import (
	"context"
	"io"
	"os"
)

// runGuardedCommand is runSetupCommand. On Windows the kill-on-close job the
// command runs in ends with the server, as the slot does, so no guard is
// needed; elsewhere there is none.
func runGuardedCommand(ctx context.Context, _ string, _ []*os.File, dir string, env []string, line string, lg io.Writer) (int, error) {
	return runSetupCommand(ctx, dir, env, line, lg)
}
