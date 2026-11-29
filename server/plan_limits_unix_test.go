//go:build unix

package main

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A FIFO in place of a login file never hangs the read.
func TestReadPlanFileFIFO(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, ".credentials.json"), 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := readPlanFile(dir, ".credentials.json", 1024)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errPlanUnreadable) {
			t.Fatalf("= %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reading a FIFO hung")
	}
}
