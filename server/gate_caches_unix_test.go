//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

// script makes a fake npm whose first line is first.
func (x *cacheTest) script(dir, first, cache string) string {
	x.t.Helper()
	path := x.tool(dir, "npm", map[string]string{"config get": cache})
	b, err := os.ReadFile(path)
	if err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), "#!/bin/sh", first, 1)), 0o700); err != nil {
		x.t.Fatal(err)
	}
	return path
}

// node makes a stand-in for node, which runs a script with sh.
func (x *cacheTest) node(path, first string) {
	x.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(first+"\necho \"node $0\" >> '"+x.log+"'\nexec /bin/sh \"$@\"\n"), 0o700); err != nil {
		x.t.Fatal(err)
	}
}

func (x *cacheTest) link(target, path string) {
	x.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		x.t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		x.t.Fatal(err)
	}
}

// What runs a tool's script is checked as the tool is.
func TestCachesInterpreterOfProject(t *testing.T) {
	x := newCacheTest(t)
	x.cache("npm/_cacache", 1<<20)
	cache := filepath.Join(x.dir, "npm")
	repo := gateRepo(t, "")
	x.node(filepath.Join(repo, "bin", "js"), "#!/bin/sh")
	links, other := filepath.Join(x.dir, "links"), filepath.Join(x.dir, "other")
	js := filepath.Join(links, "js")
	x.link(filepath.Join(repo, "bin", "js"), js)
	x.node(filepath.Join(other, "js"), "#!/bin/sh")
	x.node(filepath.Join(other, "js2"), "#!"+js)
	x.node(filepath.Join(other, "loop"), "#!"+filepath.Join(other, "loop"))
	x.set("PATH", strings.Join([]string{links, other, x.bin}, ":"))
	x.link("/bin/sh", filepath.Join(x.bin, "sh"))
	for _, f := range []string{"run.js", "env.sh"} {
		if err := os.WriteFile(filepath.Join(repo, f), []byte("exit 9\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	x.link(js, filepath.Join(x.bin, "lib", "js"))
	x.link(filepath.Join(repo, "env.sh"), filepath.Join(x.bin, "lib", "env.sh"))
	x.link(js, filepath.Join(x.bin, "beside"))
	// One without a first line, which a shell runs all the same.
	if err := os.WriteFile(filepath.Join(other, "plain"), []byte("exec '"+js+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		x.node(filepath.Join(other, fmt.Sprint("step", i+1)), fmt.Sprintf("#!/bin/sh\n# step%d", i+2))
	}
	x.node(filepath.Join(other, "step9"), "#!/bin/sh\nexec js")
	// A shell under names of its own.
	x.link("/bin/sh", filepath.Join(other, "shell-alias"))
	x.link("/bin/sh", filepath.Join(other, "zsh-5.9"))
	x.link("shell-alias", filepath.Join(other, "alias2"))
	// Copies, which only their own names tell.
	for _, name := range []string{"lksh", "ksh93u+m"} {
		b, err := os.ReadFile("/bin/sh")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(other, name), b, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	nice, err := exec.LookPath("nice")
	if err != nil {
		t.Fatal(err)
	}
	x.link(nice, filepath.Join(x.bin, "nice"))
	at := filepath.Join(x.dir, "a@b,c=d")
	x.link(js, filepath.Join(at, "only"))
	// Programs of launchers, whose own interpreter is not known.
	x.node(filepath.Join(other, "moves"), "#!/usr/bin/env -S PATH="+repo+"/bin js")
	x.node(filepath.Join(other, "needs"), "#!/usr/bin/env none")
	x.node(filepath.Join(other, "deeper"), "#!/bin/sh\nexec moves")
	const project, unsure = "in the repository", "cannot be told"
	for _, c := range [][2]string{
		{"#!/usr/bin/env js", project},
		{"#!/usr/bin/env -S js --x", project},
		{"#!/usr/bin/env -Sjs", project},
		{"#!/usr/bin/env -S A=b js", project},
		{"#!/usr/bin/env --split-string=js", project},
		{"#!/usr/bin/env " + js, project},
		{"#!/usr/bin/env js2", project},
		{"#! " + js, project},
		{"#!/bin/sh\n'''exec' \"" + js + "\" \"$0\" \"$@\"\n' '''", project},
		{"#!/bin/sh\nexec js \"$0\"", project},
		{"#!/usr/bin/env sh\nexec js \"$0\"", project},
		{"#!/bin/sh\nexec js2 \"$0\"", project},
		{"#!/usr/bin/env -S sh " + repo + "/run.js", project},
		{"#!/bin/sh\nexec $(dirname $0)/lib/js", project},
		{"#!/bin/sh\n. \"$here/lib/env.sh\"", project},
		{"#!/bin/sh\nexec \"${0%/*}/beside\"", project},
		{"#!/bin/sh\nplain", project},
		{"#!/bin/sh\nstep1", project},
		{"#!" + other + "/shell-alias\nexec " + js, project},
		{"#!" + other + "/alias2\nexec js", project},
		{"#!" + other + "/zsh-5.9\nexec js", project},
		{"#!/usr/bin/env shell-alias\nexec js", project},
		{"#!/usr/bin/env -S nice sh\nexec js", project},
		{"#!/usr/bin/env -S nice " + other + "/alias2\nexec js", project},
		{"#!" + other + "/lksh\nexec js", project},
		{"#!" + other + "/ksh93u+m\nexec js", project},
		{"#!/bin/sh\nexec " + at + "/only", project},
		{"#!/bin/sh\nN=" + at + "/only\nexec $N", project},
		{"#!/bin/sh\n(" + at + "/only;)", project},
		{"#!/bin/sh\nexec moves \"$@\"", other + "/moves, and what runs that one cannot be told"},
		{"#!/bin/sh\nexec '" + other + "/moves'", other + "/moves, and what runs that one cannot be told"},
		{"#!/bin/sh\nexec needs", other + "/needs, and what runs that one cannot be told"},
		{"#!/bin/sh\nexec deeper", other + "/moves, and what runs that one cannot be told"},
		{"#!/usr/bin/env -S PATH=/x js", unsure},
		{"#!/usr/bin/env -i js", unsure},
		{"#!/usr/bin/env -S 'js'", unsure},
		{"#!/usr/bin/env", unsure},
		{"#!", unsure},
		{"#!js", unsure},
		{"#!/usr/bin/env ./js", unsure},
		{"#!/usr/bin/env loop", unsure},
		{"#!/usr/bin/env none", "none, which was not found"},
		{"#!" + other + "/none", "none, which was not found"},
		{"#!/" + strings.Repeat("x", 5000), unsure},
		{"#!/bin/sh\n#" + strings.Repeat("x", 2<<20), unsure},
	} {
		x.script(x.bin, c[0], cache)
		if r := x.row("npm"); r.CanClean || !strings.Contains(r.Why, c[1]) {
			t.Errorf("%.80q = %+v, want %q", c[0], r, c[1])
		}
	}
	if l := x.calls(""); len(l) > 0 {
		t.Errorf("ran %q", l)
	}
	path := x.script(x.bin, "#!/bin/sh", cache)
	if r := x.row("npm"); !r.CanClean {
		t.Errorf("a plain script = %+v", r)
	}
	if os.Getuid() != 0 {
		if err := os.Chmod(path, 0o100); err != nil {
			t.Fatal(err)
		}
		if r := x.row("npm"); r.CanClean || !strings.Contains(r.Why, unsure) {
			t.Errorf("one that cannot be read = %+v", r)
		}
		// Of a program that a launcher names, what cannot be read may be the
		// interpreter: then nothing of the script was looked at.
		if err := os.WriteFile(filepath.Join(other, "blind"), []byte("x"), 0o100); err != nil {
			t.Fatal(err)
		}
		x.node(filepath.Join(other, "helper"), "#!"+filepath.Join(other, "blind"))
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		x.script(x.bin, "#!/bin/sh\n# helper", cache)
		if r := x.row("npm"); r.CanClean || !strings.Contains(r.Why, other+"/helper, and what runs that one") {
			t.Errorf("an interpreter that cannot be read = %+v", r)
		}
		// The system starts the interpreter of a script all the same.
		x.node(filepath.Join(other, "helper"), "#!/usr/bin/env js")
		if err := os.Chmod(filepath.Join(other, "helper"), 0o100); err != nil {
			t.Fatal(err)
		}
		if r := x.row("npm"); r.CanClean || !strings.Contains(r.Why, other+"/helper, and what runs that one") {
			t.Errorf("a program that cannot be read = %+v", r)
		}
	}
}

// Another program in place of the interpreter is noticed too.
func TestCachesInterpreterChanges(t *testing.T) {
	x := newCacheTest(t)
	x.cache("npm/_cacache", 1<<20)
	node := filepath.Join(x.bin, "node")
	x.node(node, "#!/bin/sh")
	x.script(x.bin, "#!/usr/bin/env node", filepath.Join(x.dir, "npm"))
	npm, _ := gateCacheNamed("npm")
	found := x.c.findCaches(t.Context(), []gateCache{npm})
	if len(found) != 1 || !found[0].can {
		t.Fatalf("found = %+v", found)
	}
	x.node(node, "#!/bin/sh\n# another")
	if err := x.c.cleanCache(found[0]); !errors.Is(err, errCacheChanged) {
		t.Errorf("clean = %v", err)
	}
	x.noClean()
}

// The usual ways to install node stay usable.
func TestCachesUsualInstalls(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(x *cacheTest, cache string) (path string)
	}{
		{"nvm", func(x *cacheTest, cache string) string {
			root := filepath.Join(x.dir, ".nvm", "versions", "node", "v1")
			x.cache(".nvm/.git", 1)
			x.node(filepath.Join(root, "bin", "node"), "#!/bin/sh")
			lib := filepath.Join(root, "lib", "node_modules", "npm", "bin")
			x.link(x.script(lib, "#!/usr/bin/env node", cache), filepath.Join(root, "bin", "npm"))
			return filepath.Join(root, "bin")
		}},
		{"asdf", func(x *cacheTest, cache string) string {
			shims := filepath.Join(x.dir, ".asdf", "shims")
			x.cache(".asdf/.git", 1)
			x.node(filepath.Join(shims, "node"), "#!/usr/bin/env sh")
			x.script(shims, "#!/usr/bin/env sh", cache)
			// Never /bin itself: it may hold real tools.
			x.link("/bin/sh", filepath.Join(x.bin, "sh"))
			return shims + ":" + x.bin
		}},
		{"volta", func(x *cacheTest, cache string) string {
			bin := filepath.Join(x.dir, ".volta", "bin")
			shim := x.script(filepath.Join(x.dir, ".volta", "shim"), "#!/bin/sh", cache)
			x.link(shim, filepath.Join(bin, "npm"))
			x.link(shim, filepath.Join(bin, "node"))
			return bin
		}},
		{"corepack", func(x *cacheTest, cache string) string {
			usr := filepath.Join(x.dir, "usr")
			x.node(filepath.Join(usr, "bin", "node"), "#!/bin/sh")
			dist := filepath.Join(usr, "lib", "node_modules", "corepack", "dist")
			x.link(x.script(dist, "#!/usr/bin/env -S node", cache), filepath.Join(usr, "bin", "npm"))
			return filepath.Join(usr, "bin")
		}},
		{"homebrew", func(x *cacheTest, cache string) string {
			brew := filepath.Join(x.dir, ".linuxbrew")
			x.cache(".linuxbrew/.git", 1)
			// No script: macOS runs none as the interpreter of another.
			x.link("/bin/sh", filepath.Join(brew, "Cellar", "node", "1", "bin", "node"))
			x.link("../Cellar/node/1/bin/node", filepath.Join(brew, "bin", "node"))
			lib := filepath.Join(brew, "lib", "node_modules", "npm", "bin")
			x.link(x.script(lib, "#!"+filepath.Join(brew, "bin", "node"), cache), filepath.Join(brew, "bin", "npm"))
			return filepath.Join(brew, "bin")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newCacheTest(t)
			dir, _ := x.cache("npm/_cacache", 1<<20)
			x.set("PATH", c.setup(x, filepath.Dir(dir)))
			if r := x.row("npm"); !r.CanClean || r.Path != dir {
				t.Errorf("row = %+v", r)
			}
			if _, err := x.run("y\n", "clean", "npm"); err != nil || len(x.calls("cache clean")) != 1 {
				t.Errorf("clean = %v, %q", err, x.calls(""))
			}
		})
	}
}

// What a launcher only seems to name does not refuse a usual tool: sudo, which
// some systems let nobody read, and a long script of an interpreter that is no
// shell.
func TestCachesLauncherNamesHarmless(t *testing.T) {
	x := newCacheTest(t)
	x.cache("npm/_cacache", 1<<20)
	x.link("/bin/sh", filepath.Join(x.bin, "sh"))
	x.link("/usr/bin/env", filepath.Join(x.bin, "js"))
	sudo := filepath.Join(x.bin, "sudo")
	if err := os.WriteFile(sudo, []byte("x"), 0o100); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sudo, 0o100|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	long := "#!/usr/bin/env js\n//" + strings.Repeat("x", 2<<20)
	if err := os.WriteFile(filepath.Join(x.bin, "bundle"), []byte(long), 0o700); err != nil {
		t.Fatal(err)
	}
	x.script(x.bin, "#!/bin/sh\n# sudo bundle", filepath.Join(x.dir, "npm"))
	if r := x.row("npm"); !r.CanClean {
		t.Errorf("row = %+v", r)
	}
	// One that can be read is.
	if err := os.Chmod(sudo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sudo, []byte("#!/usr/bin/env none\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sudo, 0o700|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	if r := x.row("npm"); r.CanClean || !strings.Contains(r.Why, sudo+", and what runs that one") {
		t.Errorf("one that can be read = %+v", r)
	}
}
