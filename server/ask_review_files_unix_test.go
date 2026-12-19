//go:build unix

package main

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A file swapped for a FIFO is refused at once, never waited on for a
// writer.
func TestReviewFileHashFIFO(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := reviewFileHash(dir, "pipe")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a FIFO hashed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("hashing a FIFO waited for a writer")
	}
}
