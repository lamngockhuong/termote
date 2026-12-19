//go:build !windows

package core

import (
	"context"
	"errors"
)

// ListTargets is this computer's Termote: WSL is Windows only.
func ListTargets(bin string) []Target {
	return []Target{NativeTarget(bin)}
}

// ProbeWSL: WSL is Windows only.
func ProbeWSL(context.Context, string) error { return errors.New("no WSL here") }
