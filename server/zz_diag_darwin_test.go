//go:build darwin

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// Temporary: how often a just-closed socket still answers or survives its
// cleanup on macOS, and why.
func TestDiagSocketCleanupDarwin(t *testing.T) {
	counts := map[string]int{}
	var first []string
	for i := 0; i < 400; i++ {
		dir := filepath.Join(shortDir(t), "run")
		path := localSocketPath(dir, "7700")
		ln, cleanup, err := openLocalSocket(dir, "7700")
		if err != nil {
			t.Fatal(err)
		}
		made, _ := os.Lstat(path)
		ln.Close()
		cur, lerr := os.Lstat(path)
		same := lerr == nil && os.SameFile(made, cur)
		c, derr := net.DialTimeout("unix", path, localDialTimeout)
		if c != nil {
			c.Close()
		}
		cleanup()
		_, after := os.Lstat(path)
		key := fmt.Sprintf("same=%v dialOK=%v left=%v", same, derr == nil, after == nil)
		counts[key]++
		if after == nil && len(first) < 3 {
			first = append(first, fmt.Sprintf("i=%d lstat=%v dial=%v", i, lerr, derr))
		}
	}
	t.Errorf("counts=%v first=%v", counts, first)
}
