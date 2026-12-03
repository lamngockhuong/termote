//go:build darwin

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Temporary: where the CLI socket survives a failed start on macOS.
func TestDiagSocketCleanupDarwin(t *testing.T) {
	state := func(path string) string {
		fi, err := os.Lstat(path)
		if err != nil {
			return "gone"
		}
		c, derr := net.DialTimeout("unix", path, localDialTimeout)
		if c != nil {
			c.Close()
		}
		return fmt.Sprintf("present mode=%v ino=%v dial=%v", fi.Mode(), fi.Sys(), derr)
	}
	setup := func() (string, serveConfig) {
		dir := filepath.Join(shortDir(t), "run")
		if err := ensureSocketDir(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(localSocketPath(dir, desktopSocketName("7700")), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir, serveConfig{NoWeb: true, LocalSocketDir: dir}
	}
	dir, cfg := setup()
	_, err := serveSockets(&http.Server{}, cfg, "7700", nil)
	a := state(localSocketPath(dir, "7700"))
	b := state(localSocketPath(dir, bridgeSocketName("7700")))

	dir2, cfg2 := setup()
	tc := testConfig(t)
	tc.NoWeb, tc.LocalSocketDir, tc.Port = true, cfg2.LocalSocketDir, "7700"
	err2 := runServer(context.Background(), tc, &fakeMux{snap: oneTabSnapshot()}, nil)
	c := state(localSocketPath(dir2, "7700"))
	t.Errorf("serveSockets err=%v cli=%s bridge=%s | runServer err=%v cli=%s", err, a, b, err2, c)
}
