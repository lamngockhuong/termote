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
func runGuardedCommand(ctx context.Context, _ string, _ []*os.File, dir string, env []string, line string, lg io.Writer) (code int, kept bool, err error) {
	code, err = runSetupCommand(ctx, dir, env, line, lg)
	return code, false, err
}
