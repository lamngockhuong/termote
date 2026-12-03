package main

import (
	"strconv"
	"strings"
	"testing"
)

// The desktop socket is a pipe of its own beside the CLI's and the bridge's,
// named after the port with -desktop, open to the current user only, and a
// second server on the port cannot take its name.
func TestDesktopPipe(t *testing.T) {
	const port = 47915
	name := desktopSocketName(strconv.Itoa(port))
	pipe, err := localPipeName(name)
	if err != nil || !strings.HasSuffix(pipe, "-47915-desktop") || len(pipe) > 256 {
		t.Fatalf("desktop pipe name %q, %v", pipe, err)
	}
	ln, cleanup, err := openLocalSocket("", name)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	defer ln.Close()
	if _, _, err := openLocalSocket("", name); err == nil {
		t.Error("a second desktop pipe of the same name was created")
	}
	go func() {
		if c, err := ln.Accept(); err == nil {
			c.Close()
		}
	}()
	c, err := dialDesktopServer("", port)
	if err != nil {
		t.Fatalf("own desktop pipe: %v", err)
	}
	c.Close()
}
