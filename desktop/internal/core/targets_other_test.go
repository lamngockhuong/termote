//go:build !windows

package core

import (
	"context"
	"testing"
)

// Without Windows there is no WSL to probe.
func TestProbeWSLWithoutWindows(t *testing.T) {
	if err := ProbeWSL(context.Background(), "Ubuntu"); err == nil {
		t.Fatal("no error")
	}
}
