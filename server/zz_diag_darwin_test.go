//go:build darwin

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Temporary: how often a just-closed socket still answers or survives its
// cleanup on macOS, and why.
func TestDiagSocketCleanupDarwin(t *testing.T) {
	run := func(spawn bool) (map[string]int, []string) {
		counts := map[string]int{}
		var first []string
		stop := make(chan struct{})
		if spawn {
			// What other tests do meanwhile: start child processes.
			for w := 0; w < 4; w++ {
				go func() {
					for {
						select {
						case <-stop:
							return
						default:
						}
						exec.Command("/usr/bin/true").Run()
					}
				}()
			}
		}
		defer close(stop)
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
		return counts, first
	}
	c1, f1 := run(false)
	c2, f2 := run(true)
	t.Errorf("alone: counts=%v first=%v | with children starting: counts=%v first=%v", c1, f1, c2, f2)
}
