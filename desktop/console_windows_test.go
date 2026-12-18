package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// A handle that can be written is kept; none is not; a process with a
// console of its own attaches to no other.
func TestStdWriter(t *testing.T) {
	if stdWriter(nil) != nil {
		t.Fatal("nil kept")
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	if stdWriter(f) == nil {
		t.Fatal("a file refused")
	}
	f.Close()
	if stdWriter(f) != nil {
		t.Fatal("a closed file kept")
	}
	if w := parentConsole(); w == nil {
		t.Fatal("nil writer")
	} else if c, ok := w.(io.Closer); ok {
		c.Close()
	}
}
