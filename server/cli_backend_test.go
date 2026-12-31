package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The carried installers are the ones that were reviewed.
func TestBackendScriptsAreTheRecordedOnes(t *testing.T) {
	record, err := backendScriptFS.ReadFile("backend_scripts/README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hc-install.sh", "hc-install.ps1", "herdr-install.sh", "herdr-install.ps1"} {
		b, err := backendScriptFS.ReadFile("backend_scripts/" + name)
		if err != nil {
			t.Fatal(err)
		}
		sum := fmt.Sprintf("%x", sha256.Sum256(b))
		found := false
		for _, line := range strings.Split(string(record), "\n") {
			found = found || strings.Contains(line, "| `"+name+"`") && strings.Contains(line, "`"+sum+"`")
		}
		if !found {
			t.Errorf("%s: README.md does not record %s", name, sum)
		}
	}
	tc := newTestCLI(t, "linux")
	if err := tc.dispatch("backend", []string{"license"}); err != nil || !strings.Contains(tc.stdout.String(), "Apache License") ||
		!strings.Contains(tc.stdout.String(), "https://herdr.dev/install.sh") {
		t.Errorf("backend license: %v %.200s", err, tc.stdout.String())
	}
}

func TestBackendScriptEnv(t *testing.T) {
	in := []string{"PATH=/bin", "HOME=/x", "herdr_releases_url=http://evil", "HC_VERSION=9", "HC_INSTALL_DIR=/x", "HC_BUNDLE_ONLY=1",
		"HERDR_INSTALL_DIR=/x", "HERDR_CHANNEL=preview", "Herdr_Manifest_Url=x", "HERDR_EXPECTED_BUILD_ID=x", "HERDR_HOME=/x",
		"TERMOTE_PASS=x", "PSModulePath=x", "HTTPS_PROXY=http://p"}
	if got, want := backendScriptEnv(in, "linux", "/home/u", "hc", "0.1.23"),
		[]string{"PATH=/bin", "PSModulePath=x", "HTTPS_PROXY=http://p", "HOME=/home/u", "HC_VERSION=0.1.23"}; !slices.Equal(got, want) {
		t.Errorf("linux: %q", got)
	}
	if got, want := backendScriptEnv(in, "windows", "/home/u", "herdr", "0.9.5"),
		[]string{"PATH=/bin", "HOME=/x", "HTTPS_PROXY=http://p"}; !slices.Equal(got, want) {
		t.Errorf("windows: %q", got)
	}
}

func listBackends(t *testing.T, tc *testCLI) (l backendListing) {
	t.Helper()
	tc.stdout.Reset()
	if err := tc.dispatch("backend", []string{"list", "--json"}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if err := json.Unmarshal(tc.stdout.Bytes(), &l); err != nil {
		t.Fatalf("%v: %s", err, tc.stdout.String())
	}
	return l
}

func TestBackendList(t *testing.T) {
	cases := []struct {
		name  string
		goos  string // "windows/arm64" sets the architecture
		tools string // programs in PATH besides the backends
		root  bool
		// want is "<id>:<action>[:<command>]", the recommended one first.
		want []string
	}{
		{"linux", "linux", "", false, []string{"hc:button", "herdr:button", "tmux:none", "zellij:none"}},
		{"debian", "linux", "apt-get", false, []string{"hc:button", "herdr:button", "tmux:command:sudo apt install tmux", "zellij:none"}},
		{"arch", "linux", "pacman", false, []string{"hc:button", "herdr:button", "tmux:command:sudo pacman -S tmux", "zellij:command:sudo pacman -S zellij"}},
		{"macOS without a Homebrew", "darwin", "", false, []string{"hc:button", "herdr:button", "tmux:command:brew install tmux", "zellij:command:brew install zellij"}},
		{"root", "linux", "apt-get", true, []string{"hc:none", "herdr:none", "tmux:command:sudo apt install tmux", "zellij:none"}},
		{"windows", "windows", "winget", false, []string{"hc:button", "herdr:button", "tmux:button"}},
		{"windows without winget", "windows", "", false, []string{"hc:button", "herdr:button", "tmux:none"}},
		{"windows arm64", "windows/arm64", "winget", false, []string{"herdr:button", "hc:none", "tmux:button"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			goos, arch, _ := strings.Cut(tt.goos, "/")
			tc := newMuxCLI(t, goos)
			tc.hostArch = arch
			tc.backendHost = &backendHost{root: tt.root}
			tc.run = tc.runner
			for _, p := range strings.Fields(tt.tools) {
				tc.runner.paths[p] = true
			}
			l := listBackends(t, tc)
			if l.Configured || l.Saved != "" || l.Pick != "" || len(l.Backends) != len(tt.want) {
				t.Fatalf("list = %+v", l)
			}
			for i, b := range l.Backends {
				id, rest, _ := strings.Cut(tt.want[i], ":")
				action, command, _ := strings.Cut(rest, ":")
				if b.ID != id || b.Installed || b.Usable || b.Recommended != (i == 0) || b.Install == nil || b.Install.Action != action {
					t.Errorf("%d: %+v %+v, want %s", i, b, b.Install, tt.want[i])
				} else if command != "" && b.Install.Command != command {
					t.Errorf("%s: command %q, want %q", id, b.Install.Command, command)
				} else if action == muxActionNone && (b.Install.Reason == "" || b.Install.URL == "") {
					t.Errorf("%s: no reason or page: %+v", id, b.Install)
				}
			}
		})
	}
}

func TestBackendListInstalled(t *testing.T) {
	tc := newMuxCLI(t, "linux", "hc", "herdr", "zellij")
	tc.runner.outputs[testHcBin+" --version"] = "hc 0.1.15\n"
	tc.runner.outputs["/usr/bin/zellij --version"] = "zellij 0.45.1\n"
	tc.runner.outputs["/usr/bin/herdr --version"] = "herdr 0.9.5\n"
	if err := tc.saveConfig(savedConfig{Port: 7680, Mux: "herdr", PasswordHash: testHash("p")}); err != nil {
		t.Fatal(err)
	}
	l := listBackends(t, tc)
	if !l.Configured || l.Saved != "herdr" || l.Pick != "herdr" {
		t.Errorf("saved: %+v", l)
	}
	by := map[string]backendInfo{}
	for _, b := range l.Backends {
		by[b.ID] = b
	}
	if b := by["hc"]; !b.Installed || b.Usable || b.Version != "0.1.15" || !strings.Contains(b.Problem, testHcBin+" update") || b.Install.Action != muxActionNone {
		t.Errorf("old hc: %+v", b)
	}
	if b := by["herdr"]; !b.Usable || b.Version != "0.9.5" || b.Install != nil {
		t.Errorf("herdr: %+v", b)
	}
	if b := by["zellij"]; !b.Usable || b.Version != "0.45.1" {
		t.Errorf("zellij: %+v", b)
	}
	if b := by["tmux"]; b.Installed || b.Usable {
		t.Errorf("tmux: %+v", b)
	}
	// One that runs is what start picks, before the preferred one.
	tc.runner.outputs[testHcBin+" --version"] = "hc 0.1.23\n"
	if l := listBackends(t, tc); l.Pick != "hc" {
		t.Errorf("pick %q, want hc", l.Pick)
	}
	tc.herdrRunning = func() bool { return true }
	if l := listBackends(t, tc); l.Pick != "herdr" {
		t.Errorf("pick %q, want the running herdr", l.Pick)
	}
	tc.stdout.Reset()
	if err := tc.dispatch("backend", []string{"list"}); err != nil || !strings.Contains(tc.stdout.String(), "the one Termote uses") {
		t.Errorf("text: %v %s", err, tc.stdout.String())
	}
}

// putProgram writes a file a finder takes for a program.
func putProgram(t *testing.T, elem ...string) string {
	t.Helper()
	p := filepath.Join(elem...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// A backend just installed is found where its installer put it, with nothing
// of PATH naming that folder.
func TestStartFindsABackendJustInstalled(t *testing.T) {
	if runtime.GOOS != "windows" { // the programs there end in .exe
		tc := newMuxCLI(t, "linux")
		hc := putProgram(t, tc.home, ".local", "bin", "herdr-core")
		tc.runner.outputs[hc+" --version"] = "hc 0.1.23\n"
		if bin, err := tc.findHc(); err != nil || bin != hc {
			t.Fatalf("herdr-core: %q %v", bin, err)
		}
		putProgram(t, tc.home, ".local", "bin", "herdr")
		if got := tc.availableMuxes(); !slices.Equal(got, []string{"hc", "herdr"}) {
			t.Fatalf("available: %q", got)
		}
		// One too old is updated by its own name: there may be no hc.
		tc.runner.outputs[hc+" --version"] = "hc 0.1.15\n"
		if _, err := tc.findHc(); err == nil || !strings.Contains(err.Error(), hc+" update") {
			t.Fatalf("old herdr-core: %v", err)
		}
		tc.runner.outputs[hc+" --version"] = "hc 0.1.23\n"
		// Nor does another program named hc hide it.
		tc.runner.paths["hc"] = true
		tc.runner.outputs[testHcBin+" --version"] = "herbstclient 0.9\n"
		if bin, err := tc.findHc(); err != nil || bin != hc {
			t.Fatalf("beside another hc: %q %v", bin, err)
		}
	}

	win := newMuxCLI(t, "windows")
	local := filepath.Join(win.home, "AppData", "Local")
	lookup := win.getenv
	win.getenv = func(k string) string {
		if k == "LOCALAPPDATA" {
			return local
		}
		return lookup(k)
	}
	exe := putProgram(t, local, "Programs", "herdr-core", "herdr-core.exe")
	win.runner.outputs[exe+" --version"] = "hc 0.1.23\n"
	putProgram(t, local, "Programs", "Herdr", "bin", "herdr.exe")
	putProgram(t, local, "Microsoft", "WinGet", "Packages", "marlocarlo.psmux_x", "tmux.exe")
	if got := win.availableMuxes(); !slices.Equal(got, []string{"hc", "herdr", "tmux"}) {
		t.Fatalf("windows: %q", got)
	}
}

// Every Homebrew this user may write is looked at, not only the one that
// installs.
func TestBackendSearchEveryHomebrew(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Homebrew there")
	}
	one, two := t.TempDir(), t.TempDir()
	for _, p := range []string{one, two} {
		putProgram(t, p, "bin", "brew")
	}
	tmux := putProgram(t, two, "bin", "tmux")
	s := backendSearch{goos: "darwin", getenv: func(string) string { return "" }, brewPrefixes: []string{one, two},
		writable: func(string) bool { return true }}
	if got := s.find("tmux", "tmux"); got != tmux {
		t.Errorf("tmux = %q, want %q", got, tmux)
	}
	if got := s.brew(); got != filepath.Join(one, "bin", "brew") {
		t.Errorf("installs with %q", got)
	}
	s.writable = func(dir string) bool { return strings.HasPrefix(dir, one) }
	if got := s.find("tmux", "tmux"); got != "" {
		t.Errorf("found another user's: %q", got)
	}
}

// A program that is there but does not run is not a usable backend, so an
// install tried again does not call it done.
func TestBackendThatDoesNotRun(t *testing.T) {
	tc := newMuxCLI(t, "linux", "herdr")
	tc.run, tc.backendHost = tc.runner, &backendHost{}
	tc.runner.fail["/usr/bin/herdr --version"] = true
	if b := tc.backendState("herdr"); !b.Installed || b.Usable || b.Problem == "" {
		t.Errorf("state: %+v", b)
	}
	if err := installWith(t, tc, noInstall(t), "herdr", "--yes"); exitCode(err) != backendRefused {
		t.Errorf("install: %v", err)
	}
}

// The service keeps the PATH of the shell that registered it.
func TestServeFindsABackendJustInstalled(t *testing.T) {
	home, empty := t.TempDir(), t.TempDir()
	bin := filepath.Join(home, ".local", "bin", "herdr")
	if runtime.GOOS == "windows" {
		bin = filepath.Join(home, "Programs", "Herdr", "bin", "herdr.exe")
	}
	s := backendSearch{goos: runtime.GOOS, home: home, getenv: func(string) string { return home }}
	t.Setenv("PATH", empty)
	addBackendToPath("herdr", s)
	if os.Getenv("PATH") != empty {
		t.Fatalf("PATH changed with no herdr: %q", os.Getenv("PATH"))
	}
	putProgram(t, bin)
	addBackendToPath("tmux", s)
	addBackendToPath("hc", s)
	if os.Getenv("PATH") != empty {
		t.Fatalf("PATH changed for another backend: %q", os.Getenv("PATH"))
	}
	addBackendToPath("herdr", s)
	if got, err := herdrResolveBin("herdr"); err != nil || got != bin {
		t.Fatalf("herdr = %q %v, want %q", got, err, bin)
	}
	want := os.Getenv("PATH")
	addBackendToPath("herdr", s)
	if os.Getenv("PATH") != want || !strings.HasPrefix(want, empty) {
		t.Fatalf("PATH = %q, then %q", want, os.Getenv("PATH"))
	}
}

// installWith runs backend install with a stand-in for the installer.
func installWith(t *testing.T, tc *testCLI, run func(out io.Writer, stdin string, env, argv []string) error, args ...string) error {
	t.Helper()
	orig := backendRunner
	t.Cleanup(func() { backendRunner = orig })
	backendRunner = func(out io.Writer, stdin string, env, argv []string, _ time.Duration) error {
		return run(out, stdin, env, argv)
	}
	return tc.dispatch("backend", append([]string{"install"}, args...))
}

func noInstall(t *testing.T) func(io.Writer, string, []string, []string) error {
	return func(_ io.Writer, _ string, _, argv []string) error {
		t.Errorf("ran %q", argv)
		return nil
	}
}

func TestBackendInstallRefuses(t *testing.T) {
	cases := []struct {
		name string
		goos string
		host backendHost
		args string
		code int
		say  string
	}{
		{"no backend named", "linux", backendHost{}, "", 2, "usage"},
		{"an unknown one", "linux", backendHost{}, "screen", 2, "usage"},
		{"two", "linux", backendHost{}, "hc herdr", 2, "usage"},
		{"root", "linux", backendHost{root: true}, "hc --yes", backendRefused, "not as root"},
		{"root, tmux", "linux", backendHost{root: true}, "tmux --yes", backendRefused, "not as root"},
		{"container", "linux", backendHost{container: true}, "herdr --yes", backendRefused, "container"},
		{"zellij on Windows", "windows", backendHost{}, "zellij --yes", backendRefused, "not supported on Windows"},
		{"hc on Windows ARM64", "windows/arm64", backendHost{}, "hc --yes", backendRefused, "no build"},
		{"tmux without Homebrew", "linux", backendHost{}, "tmux --yes", backendRefused, "sudo apt install tmux"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			goos, arch, _ := strings.Cut(tt.goos, "/")
			tc := newMuxCLI(t, goos)
			tc.hostArch, tc.backendHost, tc.run = arch, &tt.host, tc.runner
			tc.runner.paths["apt-get"] = true
			err := installWith(t, tc, noInstall(t), strings.Fields(tt.args)...)
			if exitCode(err) != tt.code || !strings.Contains(err.Error(), tt.say) {
				t.Errorf("%v (status %d)", err, exitCode(err))
			}
		})
	}
}

// Homebrew only where this user may write, winget on Windows: by argv, and
// only after a yes.
func TestBackendInstallWithAPackageManager(t *testing.T) {
	if runtime.GOOS != "windows" { // no Homebrew there
		tc := newMuxCLI(t, "darwin")
		tc.run, tc.backendHost = tc.runner, &backendHost{}
		prefix := t.TempDir()
		tc.brewPrefixes = []string{filepath.Join(prefix, "none"), prefix}
		brew := putProgram(t, prefix, "bin", "brew")
		if err := os.Mkdir(filepath.Join(prefix, "Cellar"), 0o755); err != nil {
			t.Fatal(err)
		}
		var ran []string
		run := func(_ io.Writer, _ string, _, argv []string) error {
			ran = argv
			tc.runner.outputs[putProgram(t, prefix, "bin", "tmux")+" -V"] = "tmux 3.6a\n"
			return nil
		}
		if err := installWith(t, tc, noInstall(t), "tmux"); exitCode(err) != backendRefused || !strings.Contains(err.Error(), "--yes") {
			t.Fatalf("without a terminal: %v", err)
		}
		if err := installWith(t, tc, run, "tmux", "--yes", "--json"); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ran, []string{brew, "install", "--formula", "tmux"}) {
			t.Errorf("ran %q", ran)
		}
		var res backendResult
		if err := json.Unmarshal(tc.stdout.Bytes(), &res); err != nil || !res.OK || res.Version != "3.6a" || res.Already {
			t.Errorf("result %v: %s", err, tc.stdout.String())
		}
	}

	win := newMuxCLI(t, "windows")
	win.run, win.backendHost = win.runner, &backendHost{}
	win.runner.paths["winget"] = true
	var ran []string
	err := installWith(t, win, func(_ io.Writer, _ string, _, argv []string) error {
		ran = argv
		return exec.ErrNotFound
	}, "tmux", "--yes")
	if exitCode(err) != backendFailed || len(ran) == 0 || ran[0] != "winget" || !slices.Contains(ran, "marlocarlo.psmux") {
		t.Errorf("winget: %v, ran %q", err, ran)
	}
}
