package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// cacheTest is a home whose PATH holds made-up tools only: no test may reach a
// real one, or a real cache.
type cacheTest struct {
	*gateHome
	bin, log string
	c        *cli
	out, err *strings.Builder
}

func newCacheTest(t *testing.T) *cacheTest {
	t.Helper()
	h := newGateHome(t)
	real, err := filepath.EvalSymlinks(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	h.dir = real
	x := &cacheTest{gateHome: h, bin: filepath.Join(real, "bin"), log: filepath.Join(real, "calls")}
	if err := os.Mkdir(x.bin, 0o700); err != nil {
		t.Fatal(err)
	}
	// Whatever this machine sets for its own tools does not count.
	for _, g := range gateCaches {
		for _, k := range append(slices.Clone(g.movers), g.settings...) {
			h.set(k, "")
		}
	}
	for _, k := range []string{"CARGO_HOME", "GRADLE_USER_HOME", "PLAYWRIGHT_BROWSERS_PATH", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "APPDATA",
		"CLAUDECODE", "CODEX_SANDBOX", "CODEX_THREAD_ID", "CODEX_CI", "OPENCODE"} {
		h.set(k, "")
	}
	h.set("XDG_STATE_HOME", filepath.Join(real, "state"))
	// Its usual place: elsewhere it would count as moving every cache.
	local := filepath.Join(real, "AppData", "Local")
	if err := os.MkdirAll(local, 0o700); err != nil {
		t.Fatal(err)
	}
	h.set("LOCALAPPDATA", local)
	h.set("PATH", x.bin)
	x.c, x.out, x.err = h.cli()
	x.c.interactive, x.c.outTTY = true, true
	x.c.procs = func() ([]procInfo, error) { return nil, nil }
	if runtime.GOOS == "darwin" {
		x.c.goos = "darwin"
	}
	t.Chdir(t.TempDir())
	return x
}

func (h *gateHome) set(k, v string) { h.vars = append(h.vars, k+"="+v) }

// tool makes a program in dir. says is what it prints by its first two
// arguments; "!" ends it with an error, and "-<file>" deletes that file.
func (x *cacheTest) tool(dir, name string, says map[string]string) string {
	x.t.Helper()
	path, text := filepath.Join(dir, name), "#!/bin/sh\n"
	windows := runtime.GOOS == "windows"
	if windows {
		path, text = path+".cmd", "@echo off\r\n"
		text += fmt.Sprintf(">>\"%s\" echo %s %%~1 %%~2 %%~3;%%CD%%;%%GOMODCACHE%%%%DOCKER_HOST%%%%SECRET%%;%%GOTOOLCHAIN%%\r\n", x.log, name)
	} else {
		text += fmt.Sprintf("echo \"%s $1 $2 $3;$PWD;$GOMODCACHE$DOCKER_HOST$SECRET;$GOTOOLCHAIN\" >> '%s'\n", name, x.log)
	}
	for key, say := range says {
		do := ""
		switch file, del := strings.CutPrefix(say, "-"); {
		case say == "!" && windows:
			do = "exit /b 3"
		case say == "!":
			do = "exit 3"
		case say == "sleep":
			do = "exec /bin/sleep 30"
		case del && windows:
			do = `del "` + file + `"`
		case del:
			do = "/bin/rm '" + file + "'"
		case windows:
			do = "echo " + say
		default:
			do = "echo '" + say + "'"
		}
		if windows {
			text += fmt.Sprintf("if \"%%~1 %%~2\"==\"%s\" %s\r\n", key, do)
		} else {
			text += fmt.Sprintf("if [ \"$1 $2\" = '%s' ]; then %s; fi\n", key, do)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		x.t.Fatal(err)
	}
	return path
}

// cache makes a folder with one file of n bytes in it.
func (x *cacheTest) cache(name string, n int) (dir, file string) {
	x.t.Helper()
	dir = filepath.Join(x.dir, name)
	file = filepath.Join(dir, "data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.Repeat("x", n)), 0o600); err != nil {
		x.t.Fatal(err)
	}
	return dir, file
}

// typedLines gives one line at a time, as a terminal does.
type typedLines struct{ left string }

func (l *typedLines) Read(b []byte) (int, error) {
	if l.left == "" {
		return 0, io.EOF
	}
	end := strings.IndexByte(l.left, '\n') + 1
	if end == 0 {
		end = len(l.left)
	}
	n := copy(b, l.left[:end])
	l.left = l.left[n:]
	return n, nil
}

// run is `gate caches <args>` with answers typed; it returns what was said.
func (x *cacheTest) run(answers string, args ...string) (string, error) {
	x.t.Helper()
	x.out.Reset()
	x.err.Reset()
	x.c.in = bufio.NewReader(&typedLines{answers})
	err := x.c.cmdGate(append([]string{"caches"}, args...))
	return x.out.String() + x.err.String(), err
}

// calls lists the calls that contain what.
func (x *cacheTest) calls(what string) []string {
	b, _ := os.ReadFile(x.log)
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		if l != "" && strings.Contains(l, what) {
			out = append(out, l)
		}
	}
	return out
}

// noClean fails when any tool was told to clean.
func (x *cacheTest) noClean() {
	x.t.Helper()
	for _, g := range gateCaches {
		if len(g.clean) > 1 {
			if l := x.calls(" " + g.clean[0] + " " + g.clean[1]); len(l) > 0 {
				x.t.Errorf("a cache was cleaned: %q", l)
			}
		}
	}
	if l := x.calls("cleanup"); len(l) > 0 {
		x.t.Errorf("a cache was cleaned: %q", l)
	}
}

func (x *cacheTest) row(name string) gateCacheRow {
	x.t.Helper()
	out, err := x.run("", "--json")
	var m struct{ Caches []gateCacheRow }
	if err != nil || json.Unmarshal([]byte(out), &m) != nil {
		x.t.Fatalf("json = %v, %s", err, out)
	}
	for _, r := range m.Caches {
		if r.Name == name {
			return r
		}
	}
	return gateCacheRow{}
}

func (x *cacheTest) wantText(got string, want ...string) {
	x.t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			x.t.Errorf("no %q in\n%s", w, got)
		}
	}
}

func TestCachesCleanOnlyWhatIsAgreed(t *testing.T) {
	x := newCacheTest(t)
	build, buildFile := x.cache("build", 3<<20)
	mod, _ := x.cache("mod", 2<<20)
	npm, _ := x.cache("npm/_cacache", 1<<20)
	x.set("SECRET", "token")
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": build, "env GOMODCACHE": mod, "clean -cache": "-" + buildFile})
	x.tool(x.bin, "npm", map[string]string{"config get": filepath.Dir(npm), "cache clean": "!"})
	out, err := x.run("")
	if err != nil {
		t.Fatal(err)
	}
	x.wantText(out, "go-build", build, "(go clean -cache)", "(npm cache clean --force)", "gate caches clean")
	if strings.Index(out, "go-build") > strings.Index(out, "go-mod") {
		t.Errorf("not the largest first:\n%s", out)
	}
	x.noClean()

	// Yes, no, yes; an error of one does not stop the others.
	out, err = x.run("y\n\nYES\n", "clean")
	wantExit(t, err, 1, "")
	x.wantText(out, "go-build: 3MB", "Folder   "+build, "Program  "+x.bin, "Command  go clean -cache", "go-build: about 3MB freed",
		"npm: not cleaned, or only in part: npm cache clean --force ended with an error", "about 0B freed")
	if l := x.calls("clean -cache"); len(l) != 1 || l[0] != "go clean -cache ;"+x.dir+";;local" {
		t.Errorf("go clean = %q", l)
	}
	if l := x.calls("clean -modcache"); len(l) != 0 {
		t.Errorf("cleaned without a yes: %q", l)
	}
	if l := x.calls("npm cache clean --force"); len(l) != 1 {
		t.Errorf("npm = %q", l)
	}
	if !x.slotsFree() {
		t.Error("a slot is still held")
	}
	// Named ones only, each once.
	out, err = x.run("n\nn\n", "clean", "go-mod", "go-mod", "uv")
	if err != nil || strings.Count(out, "Run it?") != 1 {
		t.Errorf("named = %v\n%s", err, out)
	}
	x.wantText(out, "uv: nothing to clean", "not other builds")
	if _, err := x.run("", "clean", "../x"); err == nil {
		t.Error("an unknown name is taken")
	}
	wantExit(t, func() error { _, err := x.run("", "x"); return err }(), 2, "usage")
	wantExit(t, func() error { _, err := x.run("", "--bad"); return err }(), 2, "")
}

func TestCachesNoAnswer(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir, "env GOMODCACHE": dir})
	for _, typed := range []string{"", "y", "no\n", "yess\n"} { // "y" and then the end of the input
		if out, err := x.run(typed, "clean"); err == nil {
			t.Errorf("%q = no error\n%s", typed, out)
		}
	}
	// No terminal on either side.
	for _, tty := range [][2]bool{{false, true}, {true, false}} {
		x.c.interactive, x.c.outTTY = tty[0], tty[1]
		out, err := x.run("y\ny\n", "clean")
		wantExit(t, err, 2, "needs a terminal")
		x.wantText(out, "(go clean -cache)", "(go clean -modcache)")
	}
	// Nor an agent, whatever terminal it made for itself.
	x.c.interactive, x.c.outTTY = true, true
	x.set("CLAUDECODE", "1")
	out, err := x.run("y\ny\n", "clean")
	wantExit(t, err, 2, "belongs to a coding agent")
	x.wantText(out, "(go clean -cache)")
	x.noClean()
}

func TestCachesWhileGateRuns(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir})
	d, err := x.c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	refused := func(what string) {
		t.Helper()
		if _, err := x.run("y\n", "clean"); !errors.Is(err, errCleanWhileUsed) {
			t.Errorf("%s = %v", what, err)
		}
		x.noClean()
	}
	k := testTicket(t, d, "go build")
	mustTake(t, k, 2, true)
	refused("a slot is taken")
	k.giveBack()
	k.update(func(e *gateEntry) { e.State = gateOver })
	refused("a command runs past the limit")
	k.close()
	// A record that cannot be read may be of one that runs.
	if err := os.WriteFile(d.entryJSON("00000000000000ab"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := tryStateLock(d.entryLock("00000000000000ab"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.run("y\n", "clean"); !errors.Is(err, errGateUnsure) {
		t.Errorf("an unreadable record = %v", err)
	}
	closeGateLock(l)
	// It starts between the question and the answer.
	f := x.c.findCaches(t.Context(), gateCaches[:1])
	k = testTicket(t, d, "go build")
	mustTake(t, k, 2, true)
	if err := x.c.cleanCache(f[0]); !errors.Is(err, errCleanWhileUsed) {
		t.Errorf("started meanwhile = %v", err)
	}
	k.close()
	x.noClean()
	// While a cache is cleaned no command gets a slot.
	free, err := x.c.holdGate()
	if err != nil {
		t.Fatal(err)
	}
	k = testTicket(t, d, "go build")
	mustTake(t, k, 16, false)
	if n := k.others(); len(n) != 1 || gateToldLabel(n[0].Name) != "cache cleanup" {
		t.Errorf("others = %+v", n)
	}
	if s := x.c.gateStatus(t.Context(), machineLooks, x.dir, false); s.Slots.Used == nil || *s.Slots.Used != 2 {
		t.Errorf("slots in use = %v", s.Slots.Used)
	}
	free()
	mustTake(t, k, 2, true)
	k.close()
	// Neither a slot file that cannot be opened, nor a queue nobody can use.
	if err := os.Remove(d.slotLock(15)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d.slotLock(15), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := x.run("y\n", "clean"); err == nil {
		t.Error("cleaned with a broken slot")
	}
	if err := os.RemoveAll(string(d)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(string(d), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := x.run("y\n", "clean"); err == nil {
		t.Error("cleaned without a queue")
	}
	x.noClean()
}

func TestTakeAllBusyQueue(t *testing.T) {
	d := testGateDir(t)
	f, err := tryStateLock(filepath.Join(string(d), "admit.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeGateLock(f)
	if _, err := d.takeAll("x", "", ""); !errors.Is(err, errGateBusy) {
		t.Errorf("takeAll = %v", err)
	}
}

// A project's shell cannot turn the cleaning to another place.
func TestCachesMovedByShell(t *testing.T) {
	x := newCacheTest(t)
	mine, _ := x.cache("mod", 1<<20)
	theirs, _ := x.cache("project/mod", 2<<20)
	says := map[string]string{"env GOMODCACHE": mine}
	path := x.tool(x.bin, "go", says)
	x.set("GOMODCACHE", mine)
	if r := x.row("go-mod"); !r.CanClean || r.Path != mine {
		t.Errorf("the same place = %+v", r)
	}
	// This go answers with its variable, as the real one does.
	b, _ := os.ReadFile(path)
	text := strings.Replace(string(b), "echo '"+mine+"'", `echo "${GOMODCACHE:-`+mine+`}"`, 1)
	if runtime.GOOS == "windows" {
		text = strings.Replace(string(b), "echo "+mine, "if defined GOMODCACHE (echo %GOMODCACHE%) else echo "+mine, 1)
	}
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	x.set("GOMODCACHE", theirs)
	if r := x.row("go-mod"); r.CanClean || r.Path != theirs || r.Command != "go clean -modcache" || !strings.Contains(r.Why, "GOMODCACHE in this shell") {
		t.Errorf("moved = %+v", r)
	}
	out, err := x.run("y\ny\n", "clean", "go-mod")
	wantExit(t, err, 1, "")
	x.wantText(out, "go-mod is not cleaned here", "Its command: go clean -modcache")
	x.set("GOMODCACHE", "off")
	if r := x.row("go-mod"); r.CanClean || r.Path != "" {
		t.Errorf("no place = %+v", r)
	}
	x.noClean()
}

func TestCachesMovedOnWindows(t *testing.T) {
	x := newCacheTest(t)
	x.c.goos = "windows"
	dir, _ := x.cache("npm", 1<<20)
	other, _ := x.cache("other", 1<<20)
	path := x.tool(x.bin, "npm", map[string]string{"config get": dir})
	x.set("npm_config_cache", other)
	x.set("NPM_CONFIG_CACHE", other)
	b, _ := os.ReadFile(path)
	text := strings.NewReplacer("echo '"+dir+"'", `echo "${npm_config_cache:-`+dir+`}"`,
		"echo "+dir, "if defined npm_config_cache (echo %npm_config_cache%) else echo "+dir).Replace(string(b))
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	// One variable there, whatever its spelling.
	if r := x.row("npm"); r.CanClean || !strings.HasPrefix(r.Why, "npm_config_cache in this shell") {
		t.Errorf("moved = %+v", r)
	}
}

func TestCachesPlaceChanges(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	other, _ := x.cache("other", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir})
	f := x.c.findCaches(t.Context(), gateCaches[:1])
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": other})
	if err := x.c.cleanCache(f[0]); err == nil || !strings.Contains(err.Error(), "no longer") {
		t.Errorf("another place = %v", err)
	}
	f = x.c.findCaches(t.Context(), gateCaches[:1])
	path := x.tool(x.bin, "go", map[string]string{"env GOCACHE": other, "x y": "z"})
	if err := x.c.cleanCache(f[0]); err == nil || !strings.Contains(err.Error(), "no longer") {
		t.Errorf("another program = %v", err)
	}
	if fileStamp(path+"x") != "" {
		t.Error("a stamp of nothing")
	}
	x.noClean()
}

func TestCachesProjectPrograms(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("pip", 1<<20)
	says := map[string]string{"cache dir": dir}
	x.tool(x.bin, "pip", says)
	venv := filepath.Join(x.dir, "work", ".venv")
	x.tool(filepath.Join(venv, "bin"), "pip", says)
	if err := os.WriteFile(filepath.Join(venv, "pyvenv.cfg"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	repo := gateRepo(t, "")
	x.tool(filepath.Join(repo, "bin"), "pip", says)
	modules := filepath.Join(x.dir, "app", "node_modules", ".bin")
	x.tool(modules, "pip", says)
	list := string(os.PathListSeparator)
	for _, c := range []struct{ dir, why string }{
		{filepath.Join(venv, "bin"), "in the virtual environment"}, {filepath.Join(repo, "bin"), "in the repository"}, {modules, "node_modules"},
	} {
		x.set("PATH", "relative"+list+c.dir+list+x.bin)
		if r := x.row("pip"); r.CanClean || !strings.Contains(r.Why, c.why) {
			t.Errorf("%s: %+v", c.dir, r)
		}
		if got := x.c.cachePath(); got != x.bin {
			t.Errorf("PATH of a tool = %s", got)
		}
	}
	if out, err := x.run("y\n", "clean", "pip"); err == nil {
		t.Errorf("a project's pip:\n%s", out)
	}
	if len(x.calls("pip")) > 0 {
		t.Errorf("a project's program ran: %q", x.calls("pip"))
	}
	if runtime.GOOS != "windows" {
		// Reached through a link from an innocent place.
		link := filepath.Join(x.dir, "links")
		if err := os.Mkdir(link, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(venv, "bin", "pip"), filepath.Join(link, "pip")); err != nil {
			t.Fatal(err)
		}
		x.set("PATH", link)
		if r := x.row("pip"); r.CanClean {
			t.Errorf("through a link = %+v", r)
		}
	}
	if runtime.GOOS != "windows" {
		// So does a folder of PATH that is a link into a project.
		tools := filepath.Join(x.dir, "tools")
		if err := os.Symlink(filepath.Join(repo, "bin"), tools); err != nil {
			t.Fatal(err)
		}
		x.set("PATH", tools+list+x.bin)
		if got := x.c.cachePath(); got != x.bin {
			t.Errorf("PATH with a link = %s", got)
		}
	}
	// A home kept in git, and a package manager that is a clone, are fine.
	for _, d := range []string{".git", ".nvm/.git"} {
		if err := os.MkdirAll(filepath.Join(x.dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	x.tool(filepath.Join(x.dir, ".nvm", "bin"), "pip3", says)
	x.set("PATH", filepath.Join(x.dir, ".nvm", "bin"))
	if r := x.row("pip"); !r.CanClean || r.Command != "pip3 cache purge" {
		t.Errorf("pip3 of a clone = %+v", r)
	}
	if onWSL(runtime.GOOS) && x.c.projectProgram("/mnt/c/x/npm") == "" {
		t.Error("a program of Windows under WSL")
	}
}

func TestCachesDocker(t *testing.T) {
	x := newCacheTest(t)
	local := map[string]string{"context inspect": "unix:///run/docker.sock", "system df": `{"Type":"Build Cache","Size":"1.5GB"}`}
	if runtime.GOOS == "windows" {
		local["context inspect"] = "npipe:////./pipe/docker_engine"
	}
	x.tool(x.bin, "docker", local)
	r := x.row("docker")
	if !r.CanClean || r.Path != local["context inspect"] || r.Size == nil || *r.Size != 1500000000 {
		t.Fatalf("local = %+v", r)
	}
	out, err := x.run("y\n", "clean")
	if err != nil {
		t.Fatal(err)
	}
	x.wantText(out, "Engine   "+r.Path, "Note", "docker: about 0B freed")
	// The engine that was shown is named to the command.
	if l := x.calls("builder prune --force"); len(l) != 1 || !strings.Contains(l[0], ";"+r.Path+";") {
		t.Errorf("prune = %q", l)
	}
	for _, c := range []struct{ host, df, why string }{
		{"ssh://me:pw@far", "", "another machine"}, {"tcp://10.0.0.1:2375", "", "another machine"}, {"%zz", "", "another machine"},
		{local["context inspect"], "!", "does not answer"}, {local["context inspect"], "{}", "does not say how large"},
		{local["context inspect"], `{"Type":"Build Cache","Size":"much"}`, "cannot be read"},
	} {
		os.Remove(x.log)
		if runtime.GOOS == "windows" && c.host == "%zz" {
			continue
		}
		x.tool(x.bin, "docker", map[string]string{"context inspect": c.host, "system df": c.df})
		r := x.row("docker")
		if r.CanClean || !strings.Contains(r.Why, c.why) || strings.Contains(r.Path, "pw") {
			t.Errorf("%+v = %+v", c, r)
		}
		if c.df == "" && len(x.calls("system df")) > 0 {
			t.Error("another machine's engine was asked")
		}
		if _, err := x.run("y\n", "clean", "docker"); err == nil {
			t.Errorf("%+v was cleaned", c)
		}
		x.noClean()
	}
	x.tool(x.bin, "docker", map[string]string{"context inspect": "!"})
	if r := x.row("docker"); r.CanClean || r.Why == "" {
		t.Errorf("no answer = %+v", r)
	}
	// DOCKER_HOST of the shell names a remote engine: the local one is not
	// cleaned in its place.
	if runtime.GOOS != "windows" {
		path := x.tool(x.bin, "docker", local)
		b, _ := os.ReadFile(path)
		text := strings.Replace(string(b), "echo 'unix:///run/docker.sock'", `echo "${DOCKER_HOST:-unix:///run/docker.sock}"`, 1)
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
		x.set("DOCKER_HOST", "tcp://10.0.0.1:2375")
		os.Remove(x.log)
		if r := x.row("docker"); r.CanClean || r.Path != "tcp://10.0.0.1:2375" {
			t.Errorf("remote DOCKER_HOST = %+v", r)
		}
		if len(x.calls("system df")) > 0 {
			t.Error("the remote engine was asked")
		}
	}
}

func TestParseDockerSize(t *testing.T) {
	for in, want := range map[string]uint64{"0B": 0, "12kB": 12000, "1.5MB": 1500000, "2GB": 2e9, "1TB": 1e12, "1PB": 1e15} {
		if n, err := parseDockerSize(in); err != nil || n != want {
			t.Errorf("%s = %d, %v", in, n, err)
		}
	}
	for _, in := range []string{"", "12", "xGB", "-1GB", "NaNGB", "9999999PB"} {
		if _, err := parseDockerSize(in); err == nil {
			t.Errorf("%q is taken", in)
		}
	}
}

func TestCachesPodman(t *testing.T) {
	x := newCacheTest(t)
	images := `[{"Size":3000000},{"Size":1000000}]`
	check := func(goos string, says map[string]string, path, why string) {
		t.Helper()
		x.c.goos = goos
		x.tool(x.bin, "podman", says)
		f, _ := x.c.findCache(t.Context(), gateCaches[slices.IndexFunc(gateCaches, func(g gateCache) bool { return g.name == "podman" })])
		if f.can != (why == "") || !strings.Contains(f.why, why) || f.place() != path {
			t.Errorf("%s %v = can %v, why %q, place %q", goos, says, f.can, f.why, f.place())
		}
		if v := f.target.vars; f.can && goos != "linux" && !slices.Equal(v, []string{"CONTAINER_CONNECTION=own"}) {
			t.Errorf("variables = %q", v)
		}
		if f.can && f.size.bytes != 4000000 && says["images --filter"] != "" {
			t.Errorf("size = %+v", f.size)
		}
	}
	if runtime.GOOS != "windows" { // USERPROFILE is what a tool gets there
		check("linux", map[string]string{"info --format": "true"}, "Podman's remote service", "another machine")
		check("linux", map[string]string{"info --format": "false", "images --filter": images}, "false", "")
		check("linux", map[string]string{"info --format": "false", "images --filter": "!"}, "false", "does not answer")
		check("linux", map[string]string{"info --format": "false", "images --filter": "x"}, "false", "cannot be read")
		check("linux", map[string]string{"info --format": "!"}, "", "did not answer")
	}
	list := func(uri string, machine bool) map[string]string {
		return map[string]string{"images --filter": images, "system connection": fmt.Sprintf(`[{"URI":"ssh://a@b","Default":false},{"Name":"own","URI":"%s","Default":true,"IsMachine":%v}]`, uri, machine)}
	}
	check("darwin", list("ssh://core@127.0.0.1:50000/run/p.sock", true), "ssh://127.0.0.1:50000/run/p.sock", "")
	check("darwin", list("ssh://core@127.0.0.1:50000/run/p.sock", false), "ssh://127.0.0.1:50000/run/p.sock", "another machine")
	check("darwin", list("ssh://core@far/run/p.sock", true), "ssh://far/run/p.sock", "another machine")
	check("darwin", list("unix:///run/p.sock", false), "unix:///run/p.sock", "")
	check("darwin", map[string]string{"system connection": "[]"}, "", "no default connection")
	check("darwin", map[string]string{"system connection": "x"}, "", "cannot be read")
	check("darwin", map[string]string{"system connection": "!"}, "", "did not answer")
	// Not asked at all once the shell names an engine.
	os.Remove(x.log)
	x.set("CONTAINER_HOST", "ssh://far")
	check("darwin", list("unix:///run/p.sock", false), "", "CONTAINER_HOST in this shell")
	if l := x.calls("podman"); len(l) > 0 {
		t.Errorf("asked %q", l)
	}
}

func TestCachesYarnAndHomebrew(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("yarn", 1<<20)
	// Yarn 1 deletes the folder above the one it names.
	for _, c := range []struct {
		says, path string
		can        bool
	}{{filepath.Join(dir, "v6"), dir, true}, {filepath.Join(x.dir, "v6"), x.dir, false}, {dir, "", false}} {
		x.tool(x.bin, "yarn", map[string]string{"--version ": "1.22.22", "cache dir": c.says})
		if r := x.row("yarn"); r.CanClean != c.can || r.Path != c.path || r.Command != "yarn cache clean" {
			t.Errorf("yarn 1 with %s = %+v", c.says, r)
		}
	}
	x.tool(x.bin, "yarn", map[string]string{"--version ": "4.5.0", "config get": dir})
	if r := x.row("yarn"); r.CanClean || r.Path != dir || r.Command != "yarn cache clean --mirror" || r.Size == nil {
		t.Errorf("yarn 4 = %+v", r)
	}
	x.tool(x.bin, "yarn", map[string]string{"--version ": "!"})
	if r := x.row("yarn"); r.CanClean {
		t.Errorf("yarn without a version = %+v", r)
	}
	downloads, _ := x.cache("brew", 1<<20)
	cellar, old := x.cache("cellar", 2<<20)
	x.tool(x.bin, "brew", map[string]string{"--cache ": downloads, "--cellar ": cellar, "--caskroom ": filepath.Join(x.dir, "none"), "cleanup ": "-" + old})
	if r := x.row("homebrew"); !r.CanClean || r.Path != downloads || *r.Size>>20 != 1 {
		t.Errorf("brew = %+v", r)
	}
	out, err := x.run("y\n", "clean", "homebrew")
	if err != nil {
		t.Fatal(err)
	}
	x.wantText(out, "also uninstalls old versions", "homebrew: about 2MB freed")
	x.tool(x.bin, "brew", map[string]string{"--cache ": downloads, "--cellar ": "!"})
	if r := x.row("homebrew"); r.CanClean || r.Missing != gateMissFailed {
		t.Errorf("brew without a cellar = %+v", r)
	}
	// Its settings may name other folders to delete.
	x.set("XDG_CONFIG_HOME", filepath.Join(x.dir, "work"))
	os.Remove(x.log)
	for _, n := range []string{"homebrew", "yarn"} {
		if r := x.row(n); runtime.GOOS != "windows" && (r.CanClean || !strings.HasPrefix(r.Why, "XDG_CONFIG_HOME in this shell")) {
			t.Errorf("%s with moved settings = %+v", n, r)
		}
	}
	if l := append(x.calls("brew"), x.calls("yarn")...); runtime.GOOS != "windows" && len(l) > 0 {
		t.Errorf("asked with moved settings: %q", l)
	}
	x.set("XDG_CONFIG_HOME", "")
	x.tool(x.bin, "brew", map[string]string{"--cache ": "!"})
	if r := x.row("homebrew"); r.CanClean {
		t.Errorf("brew without an answer = %+v", r)
	}
}

func TestCachesMeasuredOnly(t *testing.T) {
	x := newCacheTest(t)
	x.cache(".cargo/registry", 1<<20)
	x.cache(".gradle/caches", 1<<20)
	gradle, _ := x.cache("g/caches", 2<<20)
	x.set("GRADLE_USER_HOME", filepath.Dir(gradle))
	browsers := map[string]string{"linux": ".cache", "darwin": "Library/Caches", "windows": "AppData/Local"}
	for goos, dir := range browsers {
		want, _ := x.cache(dir+"/ms-playwright", 1<<20)
		x.c.goos = goos
		if r := x.row("playwright"); r.CanClean || r.Path != want || r.Command != "" || r.Size == nil {
			t.Errorf("%s: playwright = %+v", goos, r)
		}
	}
	x.c.goos = "linux"
	own, _ := x.cache("browsers", 1<<20)
	x.set("PLAYWRIGHT_BROWSERS_PATH", own)
	if r := x.row("playwright"); r.Path != own {
		t.Errorf("playwright = %+v", r)
	}
	if r := x.row("gradle"); r.Path != gradle {
		t.Errorf("gradle = %+v", r)
	}
	if out, err := x.run("y\n", "clean", "cargo"); err == nil || !strings.Contains(out, "only measures it") {
		t.Errorf("cargo = %v\n%s", err, out)
	}
	out, err := x.run("", "clean")
	if err != nil {
		t.Error(err)
	}
	x.wantText(out, "Nothing to clean")
	x.wantText(func() string { s, _ := x.run(""); return s }(), "cargo", "Termote only measures it")
	// gate status shows them when asked to.
	oldSampler := newGateSampler
	defer func() { newGateSampler = oldSampler }()
	newGateSampler = func() gateSampler { return testSampler("") }
	status := func(args ...string) string {
		x.out.Reset()
		if err := x.c.cmdGate(append([]string{"status"}, args...)); err != nil {
			t.Fatal(err)
		}
		return x.out.String()
	}
	x.wantText(status("--caches"), "Cache     cargo")
	x.wantText(status("--caches", "--json"), `"caches": [`)
	if s := status("--json"); strings.Contains(s, "caches") {
		t.Errorf("caches without asking:\n%s", s)
	}
}

func TestCachesNone(t *testing.T) {
	x := newCacheTest(t)
	out, err := x.run("")
	if err != nil {
		t.Fatal(err)
	}
	x.wantText(out, "No cache of a known tool")
	x.out.Reset()
	x.c.printGateStatus(gateReport{Caches: &[]gateCacheRow{}}, time.Now())
	x.wantText(x.out.String(), "none found")
	// Asked, but not made yet.
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": filepath.Join(x.dir, "none"), "env GOMODCACHE": "relative"})
	if r := x.row("go-build"); r.Name != "" {
		t.Errorf("no folder = %+v", r)
	}
	if r := x.row("go-mod"); r.CanClean || !strings.Contains(r.Why, "names no folder") {
		t.Errorf("relative = %+v", r)
	}
	// The home directory, or one above it, is no cache.
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": filepath.Dir(x.dir), "env GOMODCACHE": x.dir})
	gateCacheWaitFor(t, 2*time.Second)
	for _, n := range []string{"go-build", "go-mod"} {
		if r := x.row(n); r.CanClean || !strings.Contains(r.Why, "holds your home") {
			t.Errorf("%s = %+v", n, r)
		}
	}
}

func TestCacheHoldsMore(t *testing.T) {
	x := newCacheTest(t)
	project := gateRepo(t, "")
	t.Chdir(project)
	if !x.c.holdsMore(project) || !x.c.holdsMore(x.dir) || x.c.holdsMore(filepath.Join(x.dir, ".cache")) {
		t.Error("home, this project, and a cache are not told apart")
	}
	if runtime.GOOS == "windows" {
		return
	}
	// /home may itself be a link.
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(x.dir, link); err != nil {
		t.Fatal(err)
	}
	x.c.home = link
	if !x.c.holdsMore(x.dir) {
		t.Error("a home reached through a link")
	}
}

func gateCacheWaitFor(t *testing.T, d time.Duration) {
	old := gateCacheWait
	gateCacheWait = d
	t.Cleanup(func() { gateCacheWait = old })
}

func TestCachesTakeTooLong(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if s, err := measureFolders(ctx, []string{dir}); !s.atLeast || !errors.Is(err, errGateSlow) {
		t.Errorf("cut short = %+v, %v", s, err)
	}
	n := uint64(1 << 20)
	if s := (gateCacheRow{Size: &n, AtLeast: true}).sizeText(); s != "at least 1MB" {
		t.Error(s)
	}
	if s := (gateCacheRow{Missing: gateMissFailed}).sizeText(); s != "size not known (it could not be read)" {
		t.Error(s)
	}
	if runtime.GOOS == "windows" {
		return
	}
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": "sleep"})
	gateCacheWaitFor(t, 100*time.Millisecond)
	if r := x.row("go-build"); r.CanClean || !strings.Contains(r.Why, "no answer in time") {
		t.Errorf("a slow tool = %+v", r)
	}
}

func TestCacheFreedWithoutSizes(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir})
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		out, err := x.run("y\n", "clean")
		if err != nil {
			t.Fatal(err)
		}
		x.wantText(out, "at least 1MB", "go-build: the disk has about")
	}
	// An engine that stops answering while it cleans.
	host := map[string]string{"windows": "npipe:////./pipe/x"}[runtime.GOOS]
	if host == "" {
		host = "unix:///x"
	}
	x.tool(x.bin, "docker", map[string]string{"context inspect": host, "system df": "!"})
	f, _ := gateCacheNamed("docker")
	ctx := context.Background()
	found, ok := x.c.locateCache(ctx, f)
	if !ok || !found.can {
		t.Fatalf("docker = %+v", found)
	}
	x.out.Reset()
	if err := x.c.cleanCache(found); err != nil {
		t.Fatal(err)
	}
	x.wantText(x.out.String(), "docker: how much was freed is not known")
	// The tool may delete the folder itself.
	if cacheVolumeFree(foundCache{target: cacheTarget{dirs: []string{filepath.Join(dir, "none")}}}) == nil {
		t.Error("no free space once the folder is gone")
	}
	if cacheVolumeFree(foundCache{target: cacheTarget{dirs: []string{"\x00"}}}) != nil {
		t.Error("free space of nothing")
	}
}

func TestMeasureFolders(t *testing.T) {
	x := newCacheTest(t)
	dir, file := x.cache("a", 1<<20)
	x.cache("b", 4<<20)
	if s, err := measureFolders(t.Context(), []string{dir, filepath.Join(x.dir, "none")}); err != nil || s.bytes>>20 != 1 || s.sole != s.bytes || s.atLeast {
		t.Errorf("plain = %+v", s)
	}
	// What cannot be looked at is not empty.
	if s, err := measureFolders(t.Context(), []string{"\x00"}); !errors.Is(err, errCacheUnread) {
		t.Errorf("unreadable = %+v, %v", s, err)
	}
	if err := os.Link(file, filepath.Join(dir, "again")); err != nil {
		t.Skip("no hard links")
	}
	if runtime.GOOS == "windows" {
		return
	}
	if s, _ := measureFolders(t.Context(), []string{dir}); s.bytes>>20 != 1 || s.sole != s.bytes {
		t.Errorf("two names of one file = %+v", s)
	}
	// A name elsewhere keeps the file: deleting it here frees nothing.
	if err := os.Link(file, filepath.Join(x.dir, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(x.dir, "b"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if s, _ := measureFolders(t.Context(), []string{dir}); s.bytes>>20 != 1 || s.sole>>20 != 0 {
		t.Errorf("held elsewhere, with a link = %+v", s)
	}
}

func TestMeasureFoldersStaysOnDisk(t *testing.T) {
	x := newCacheTest(t)
	dir, file := x.cache("a", 1<<20)
	x.cache("a/mounted", 1<<20)
	defer func() { cacheDiskUse = diskUseOf }()
	cacheDiskUse = func(fi os.FileInfo) diskUse {
		u := diskUse{bytes: 1}
		if fi.Name() == "mounted" || fi.Name() == filepath.Base(file) {
			u.id.dev = 7
		}
		return u
	}
	if s, _ := measureFolders(t.Context(), []string{dir}); s.bytes != 1 {
		t.Errorf("another disk counts: %+v", s)
	}
	fi, err := fstest.MapFS{"x": {Data: []byte("abc")}}.Stat("x")
	if err != nil {
		t.Fatal(err)
	}
	if u := diskUseOf(fi); u.bytes != 3 {
		t.Errorf("a file without the system's record = %+v", u)
	}
}

func TestCacheAnswerIsPlain(t *testing.T) {
	for _, dir := range []string{"", "x", "/a\x1b[31m", "off"} {
		if got, err := cacheFolder(dir); err == nil {
			t.Errorf("%q = %q", dir, got)
		}
	}
	if s := engineText("://"); s != "an address that cannot be read" {
		t.Error(s)
	}
}

// The variables that move every tool's folders move a cache too.
func TestCachesMovedByFolderVariables(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	theirs, _ := x.cache("work/go-build", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir})
	name, usual := "XDG_CACHE_HOME", filepath.Join(x.dir, ".cache")
	if runtime.GOOS == "windows" {
		name, usual = "APPDATA", filepath.Join(x.dir, "AppData", "Roaming")
	}
	for _, v := range []string{"", usual, "relative"} {
		x.set(name, v)
		if r := x.row("go-build"); !r.CanClean || r.Path != dir {
			t.Errorf("%q = %+v", v, r)
		}
	}
	if env := x.c.cacheEnv(nil); slices.Contains(env, name+"=relative") {
		t.Errorf("environment = %q", env)
	}
	x.set(name, usual)
	if env := x.c.cacheEnv(nil); !slices.Contains(env, name+"="+usual) {
		t.Errorf("environment = %q", env)
	}
	// Not asked then, nor with settings of the project: these could have it run
	// a program.
	os.Remove(x.log)
	for _, v := range [][2]string{{name, theirs}, {"GOENV", filepath.Join(theirs, "env")}} {
		x.set(name, "")
		x.set(v[0], v[1])
		if r := x.row("go-build"); r.CanClean || r.Path != "" || r.Size != nil || !strings.HasPrefix(r.Why, v[0]+" in this shell") {
			t.Errorf("moved = %+v", r)
		}
	}
	if l := x.calls("go"); len(l) > 0 {
		t.Errorf("asked %q", l)
	}
	if _, err := x.run("y\n", "clean"); err != nil {
		t.Error(err)
	}
	x.noClean()
	x.c.goos = "windows"
	if env := x.c.cacheEnv(nil); !slices.Contains(env, "LOCALAPPDATA="+filepath.Join(x.dir, "AppData", "Local")) {
		t.Errorf("environment = %q", env)
	}
}

// A command that deletes its folder would delete a link and keep the files.
func TestCachesFolderIsLink(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("far", 1<<20)
	link := filepath.Join(x.dir, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("no links here")
	}
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": link, "env GOMODCACHE": link})
	if r := x.row("go-build"); !r.CanClean || r.Path != dir {
		t.Errorf("emptied = %+v", r)
	}
	if r := x.row("go-mod"); r.CanClean || r.Path != dir || !strings.Contains(r.Why, "is a link") {
		t.Errorf("deleted = %+v", r)
	}
}

// A disk or a program that never answers holds nothing up, and is no 0.
func TestCachesHang(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir})
	found := x.c.findCaches(t.Context(), gateCaches[:1])
	old := cacheLooks
	t.Cleanup(func() { cacheLooks = old })
	cacheLooks = newGateLooks(time.Minute)
	cacheLooks.stuck["cache go-build"] = 1
	if r := x.row("go-build"); r.CanClean || r.Size != nil || r.Missing != gateMissSlow || !strings.Contains(r.Why, "no answer in time") {
		t.Errorf("row = %+v", r)
	}
	if err := x.c.cleanCache(found[0]); !errors.Is(err, errGateSlow) || !strings.Contains(err.Error(), "nothing was run") {
		t.Errorf("clean = %v", err)
	}
	cacheLooks.stuck["program go-build"] = 1
	if err := x.c.cleanCache(found[0]); !errors.Is(err, errGateSlow) || !strings.Contains(err.Error(), "nothing was run") {
		t.Errorf("clean without its program = %v", err)
	}
	x.noClean()
	if err := engineSilent(errGateSlow); !errors.Is(err, errGateSlow) {
		t.Error(err)
	}
}

func TestCachesHiddenCharacters(t *testing.T) {
	x := newCacheTest(t)
	if runtime.GOOS == "windows" {
		t.Skip("the fake tools print in another encoding")
	}
	odd, _ := x.cache("a\u202eb", 1<<20)
	link := filepath.Join(x.dir, "plain")
	if err := os.Symlink(odd, link); err != nil {
		t.Fatal(err)
	}
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": link})
	x.tool(x.bin, "docker", map[string]string{"context inspect": "unix:///a\u202eb"})
	for _, n := range []string{"go-build", "docker"} {
		if r := x.row(n); r.CanClean || !strings.Contains(r.Why, "hidden characters") {
			t.Errorf("%s = %+v", n, r)
		}
	}
	x.tool(odd, "go", nil)
	x.set("PATH", odd)
	if r := x.row("go-build"); r.CanClean || !strings.Contains(r.Why, "hidden characters") {
		t.Errorf("program = %+v", r)
	}
}

// What came with an answer in one read, as from a terminal that does not wait
// for Enter, does not answer the next question.
func TestCachesAnswersReadTogether(t *testing.T) {
	x := newCacheTest(t)
	build, _ := x.cache("build", 2<<20)
	mod, _ := x.cache("mod", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": build, "env GOMODCACHE": mod})
	x.c.in = bufio.NewReader(strings.NewReader("early\ny\ny\n"))
	if _, err := x.c.in.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if err := x.c.cmdGate([]string{"caches", "clean"}); err == nil {
		t.Error("no error for a question without an answer")
	}
	x.noClean()
	x.c.in = bufio.NewReader(strings.NewReader("y\ny\n"))
	if err := x.c.cmdGate([]string{"caches", "clean"}); err == nil {
		t.Error("no error for the second question")
	}
	if a, b := x.calls("clean -cache"), x.calls("clean -modcache"); len(a) != 1 || len(b) != 0 {
		t.Errorf("cleaned %q, %q", a, b)
	}
}

// A program replaced while it is asked for the last time is not run.
func TestCachesProgramChangesWhileAsked(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	path := x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir})
	now := filepath.Join(x.dir, "now")
	add := fmt.Sprintf("if [ -e '%s' ]; then echo '#' >> \"$0\"; fi\n", now)
	if runtime.GOOS == "windows" {
		add = fmt.Sprintf("if exist \"%s\" echo rem >> \"%%~f0\"\r\n", now)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, add...), 0o700); err != nil {
		t.Fatal(err)
	}
	found := x.c.findCaches(t.Context(), gateCaches[:1])
	if len(found) != 1 || !found[0].can {
		t.Fatalf("found = %+v", found)
	}
	if err := os.WriteFile(now, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := x.c.cleanCache(found[0]); !errors.Is(err, errCacheChanged) {
		t.Errorf("clean = %v", err)
	}
	x.noClean()
}

// A launcher finds the program it needs by its name or by a path of its own.
func TestCachesLauncherRunsProjectProgram(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("npm/_cacache", 1<<20)
	repo := gateRepo(t, "")
	node := x.tool(filepath.Join(repo, "bin"), "node", nil)
	says := map[string]string{"config get": filepath.Dir(dir)}
	check := func(name string) {
		t.Helper()
		if r := x.row("npm"); r.CanClean || !strings.Contains(r.Why, "its program can run") || !strings.Contains(r.Why, "in the repository") {
			t.Errorf("%s = %+v", name, r)
		}
		if l := x.calls("n"); len(l) > 0 {
			t.Errorf("%s ran %q", name, l)
		}
	}
	x.tool(x.bin, "npm", map[string]string{"config get": says["config get"], "a b": node})
	check("by its path")
	x.tool(x.bin, "npm", map[string]string{"config get": says["config get"], "a b": "node"})
	if r := x.row("npm"); !r.CanClean {
		t.Errorf("no node there = %+v", r)
	}
	os.Remove(x.log)
	if err := os.Symlink(node, filepath.Join(x.bin, filepath.Base(node))); err != nil {
		t.Skip("no links here")
	}
	check("by its name")
}

// A batch file looks for a program in the current folder, the home directory
// here, before PATH.
func TestCachesBatchFileRuns(t *testing.T) {
	x := newCacheTest(t)
	x.c.goos = "windows"
	node := x.tool(filepath.Join(gateRepo(t, ""), "bin"), "node", nil)
	batch := filepath.Join(x.dir, "npm.cmd")
	if err := os.WriteFile(batch, []byte("@echo off\r\nnode \"%~dp0\\npm.js\" %*\r\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	stamp, err := x.c.programRuns(t.Context(), batch)
	if err != nil || stamp == "" {
		t.Errorf("no node = %q, %v", stamp, err)
	}
	if err := os.Symlink(node, filepath.Join(x.dir, filepath.Base(node))); err != nil {
		t.Skip("no links here")
	}
	var project errCacheRunsProject
	stop, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := x.c.programRuns(stop, batch); !errors.Is(err, errGateSlow) {
		t.Errorf("out of time = %v", err)
	}
	if _, err := x.c.programRuns(t.Context(), batch); !errors.As(err, &project) {
		t.Errorf("a node of a project in the home directory = %v", err)
	}
}

// A batch file's own folder, with and without a backslash after it.
func TestCachesBatchFileFolder(t *testing.T) {
	x := newCacheTest(t)
	x.c.goos = "windows"
	node := x.tool(filepath.Join(gateRepo(t, ""), "bin"), "node", nil)
	name := filepath.Base(node)
	if err := os.MkdirAll(filepath.Join(x.bin, "lib"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{name, filepath.Join("lib", name)} {
		if err := os.Symlink(node, filepath.Join(x.bin, at)); err != nil {
			t.Skip("no links here")
		}
	}
	x.set("PATH", "")
	batch := filepath.Join(x.bin, "npm.cmd")
	for _, line := range []string{`"%~dp0` + name + `"`, `"%~dp0\` + name + `"`, `"%dp0%\lib\` + name + `" "%*"`, `%~dp0lib\` + name} {
		if err := os.WriteFile(batch, []byte("@echo off\r\n"+line+"\r\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		var project errCacheRunsProject
		if _, err := x.c.programRuns(t.Context(), batch); !errors.As(err, &project) {
			t.Errorf("%s = %v", line, err)
		}
	}
}

// Measuring an engine's cache runs it: not one replaced since the question.
func TestCachesEngineReplacedBeforeMeasuring(t *testing.T) {
	x := newCacheTest(t)
	x.tool(x.bin, "docker", map[string]string{"x y": "z"})
	docker, _ := gateCacheNamed("docker")
	f := foundCache{gateCache: docker, can: true}
	var err error
	if f.exe, f.stamp, err = x.c.cacheTool(t.Context(), docker.tools); err != nil {
		t.Fatal(err)
	}
	f.target.engine, f.target.size = "here", dockerCacheSize
	x.tool(x.bin, "docker", map[string]string{"x y": "another"})
	if err := x.c.cleanCache(f); !errors.Is(err, errCacheChanged) {
		t.Errorf("clean = %v", err)
	}
	if l := x.calls("docker"); len(l) > 0 {
		t.Errorf("ran %q", l)
	}
}

// The same program may name another place by the time it is told to clean.
func TestCachesAnotherPlaceThanShown(t *testing.T) {
	x := newCacheTest(t)
	dir, _ := x.cache("build", 1<<20)
	other, _ := x.cache("other", 1<<20)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": dir})
	found := x.c.findCaches(t.Context(), gateCaches[:1])
	if len(found) != 1 || !found[0].can {
		t.Fatalf("found = %+v", found)
	}
	found[0].target.dirs = []string{other}
	if err := x.c.cleanCache(found[0]); !errors.Is(err, errCacheChanged) {
		t.Errorf("clean = %v", err)
	}
	x.noClean()
}

// Measuring an engine's cache after the cleaning runs it once more: not when
// it was replaced meanwhile. The cleaning ran all the same, and is told so.
func TestCachesEngineReplacedByCleaning(t *testing.T) {
	x := newCacheTest(t)
	docker, _ := gateCacheNamed("docker")
	docker.ask = func(cacheQuery) (cacheTarget, error) { return cacheTarget{engine: "here"}, nil }
	for _, c := range []struct {
		name           string
		replaced, fail bool
		says           string
	}{
		{"same", false, false, "docker: about 1.9GB freed"},
		{"replaced", true, false, "docker: how much was freed was not asked"},
		{"replaced and failed", true, true, "docker builder prune --force ended with an error (exit status 3); how much was freed was not asked"},
	} {
		sizes := x.tool(x.bin, "docker", nil)
		add := ""
		// Its first answer is larger than the next one.
		left := filepath.Join(x.dir, "left")
		if runtime.GOOS == "windows" {
			add = fmt.Sprintf("if \"%%~1\"==\"system\" if exist \"%[1]s\" echo {\"Type\":\"Build Cache\",\"Size\":\"2GB\"}\r\n"+
				"if \"%%~1\"==\"system\" if not exist \"%[1]s\" echo {\"Type\":\"Build Cache\",\"Size\":\"0B\"}\r\n"+
				"if \"%%~1\"==\"builder\" del \"%[1]s\"\r\n", left)
		} else {
			add = fmt.Sprintf("[ \"$1\" = system ] && if [ -e '%[1]s' ]; then echo '{\"Type\":\"Build Cache\",\"Size\":\"2GB\"}'; else echo '{\"Type\":\"Build Cache\",\"Size\":\"0B\"}'; fi\n"+
				"[ \"$1\" = builder ] && /bin/rm '%[1]s'\n", left)
		}
		if c.replaced && runtime.GOOS == "windows" {
			add += "if \"%~1\"==\"builder\" echo rem >> \"%~f0\"\r\n"
		} else if c.replaced {
			add += "[ \"$1\" = builder ] && echo '#' >> \"$0\"\n"
		}
		if c.fail && runtime.GOOS == "windows" {
			add += "if \"%~1\"==\"builder\" exit /b 3\r\n"
		} else if c.fail {
			add += "[ \"$1\" = builder ] && exit 3\n"
		}
		if runtime.GOOS != "windows" {
			add += "exit 0\n"
		}
		b, err := os.ReadFile(sizes)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sizes, append(b, add...), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(left, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		f := foundCache{gateCache: docker, can: true}
		if f.exe, f.stamp, err = x.c.cacheTool(t.Context(), docker.tools); err != nil {
			t.Fatal(err)
		}
		f.target.engine, f.target.size = "here", dockerCacheSize
		os.Remove(x.log)
		x.out.Reset()
		err = x.c.cleanCache(f)
		said := x.out.String()
		if err != nil {
			said += "docker: " + err.Error()
		}
		if (err != nil) != c.fail || !strings.Contains(said, c.says) {
			t.Errorf("%s = %v, %q, want %q", c.name, err, said, c.says)
		}
		want := 2
		if c.replaced {
			want = 1
		}
		if n := len(x.calls("docker system df")); n != want || len(x.calls("docker builder prune")) != 1 {
			t.Errorf("%s: asked for the size %d times, want %d: %q", c.name, n, want, x.calls(""))
		}
	}
}

// Windows gives a first line no meaning: npm.cmd names scripts for node, which
// have one.
func TestCachesBatchFileNamesScript(t *testing.T) {
	x := newCacheTest(t)
	x.c.goos = "windows"
	if err := os.WriteFile(filepath.Join(x.bin, "npm-cli.js"), []byte("#!/usr/bin/env node\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	batch := filepath.Join(x.bin, "npm.cmd")
	if err := os.WriteFile(batch, []byte("@echo off\r\nnode \"%~dp0\\npm-cli.js\" %*\r\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if stamp, err := x.c.programRuns(t.Context(), batch); err != nil || stamp == "" {
		t.Errorf("runs = %q, %v", stamp, err)
	}
}

// What a batch file starts by its ending is read as it is.
func TestCachesBatchFileRunsVBScript(t *testing.T) {
	x := newCacheTest(t)
	x.c.goos = "windows"
	node := x.tool(filepath.Join(gateRepo(t, ""), "bin"), "node", nil)
	batch, script := filepath.Join(x.bin, "npm.cmd"), filepath.Join(x.bin, "npm.vbs")
	for path, text := range map[string]string{batch: "@echo off\r\n\"%~dp0npm.vbs\" %*\r\n", script: "shell.Run \"" + node + "\"\r\n"} {
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var project errCacheRunsProject
	if _, err := x.c.programRuns(t.Context(), batch); !errors.As(err, &project) {
		t.Errorf("runs = %v", err)
	}
	// Windows runs one in UTF-16 too, which is not read here.
	if err := os.WriteFile(script, []byte("\xff\xfes\x00h\x00"), 0o700); err != nil {
		t.Fatal(err)
	}
	var unsure errCacheRunsUnsure
	if _, err := x.c.programRuns(t.Context(), batch); !errors.As(err, &unsure) {
		t.Errorf("one in UTF-16 = %v", err)
	}
}
