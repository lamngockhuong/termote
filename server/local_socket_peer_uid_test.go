//go:build linux || darwin || freebsd || openbsd || netbsd

package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

// Both ends of a local socket connection read the uid of the process at the
// other end: the CLI checks the server's, which here is this test's own.
func TestUnixPeerUID(t *testing.T) {
	dir, err := os.MkdirTemp("", "tu")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	ln, err := net.Listen("unix", filepath.Join(dir, "s.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := net.Dial("unix", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for name, conn := range map[string]net.Conn{"client": c, "server": s} {
		uid, err := unixPeerUID(conn.(*net.UnixConn))
		if err != nil {
			t.Fatalf("%s end: %v", name, err)
		}
		if uid != os.Getuid() {
			t.Errorf("%s end: peer uid %d, want %d", name, uid, os.Getuid())
		}
	}
}
