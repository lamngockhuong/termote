//go:build !windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/creack/pty"
)

// The question at a real terminal: only a typed yes lets the tool run.
func TestCachesCleanAtTerminal(t *testing.T) {
	for _, c := range []struct {
		name, early, typed string
		code               int
		cleaned            bool
	}{{"yes", "", "y\n", 0, true}, {"enter", "", "\n", 0, false}, {"ctrl-c", "", "y\x03", -1, false}, {"ctrl-d", "", "\x04", 1, false},
		{"yes cut short", "", "y\x04\x04", 1, false}, {"yes before the question", "y\ny\n", "\n", 0, false}} {
		t.Run(c.name, func(t *testing.T) {
			x := newCacheTest(t)
			dir, file := x.cache("build", 1<<20)
			x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir, "clean -cache": "-" + file})
			cmd := x.command("gate", "caches", "clean")
			ptmx, slave, err := pty.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer ptmx.Close()
			if _, err := ptmx.WriteString(c.early); err != nil {
				t.Fatal(err)
			}
			cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
			err = cmd.Start()
			slave.Close()
			if err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			var seen strings.Builder
			said := func() string { mu.Lock(); defer mu.Unlock(); return seen.String() }
			go func() {
				buf := make([]byte, 4096)
				for {
					n, err := ptmx.Read(buf)
					mu.Lock()
					seen.Write(buf[:n])
					mu.Unlock()
					if err != nil {
						return
					}
				}
			}()
			gateUntil(t, "it asks", func() bool { return strings.Contains(said(), "[y/N]") })
			if _, err := ptmx.WriteString(c.typed); err != nil {
				t.Fatal(err)
			}
			if code := gateExitCode(cmd.Wait()); code != c.code {
				t.Errorf("status = %d, want %d\n%s", code, c.code, said())
			}
			if _, err := os.Stat(file); os.IsNotExist(err) != c.cleaned {
				t.Errorf("cleaned = %v\n%s", !c.cleaned, said())
			}
			if !x.slotsFree() {
				t.Error("a slot is still held")
			}
		})
	}
}

// An agent's shell has no terminal: it gets the commands, for its user.
func TestCachesCleanInPipe(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir})
	cmd := exec.Command(x.exe, "gate", "caches", "clean")
	cmd.Env, cmd.Dir, cmd.Stdin = x.vars, x.dir, strings.NewReader("y\ny\n")
	out, err := cmd.CombinedOutput()
	if gateExitCode(err) != 2 || !strings.Contains(string(out), "(go clean -cache)") {
		t.Errorf("status = %d\n%s", gateExitCode(err), out)
	}
	x.noClean()
}
