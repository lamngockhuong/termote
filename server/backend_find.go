package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// backendSearch looks for a terminal backend where its installer puts it.
// A backend just installed is in the user's PATH of the next login or the
// next shell, not in the PATH of a process that already runs.
type backendSearch struct {
	goos   string
	home   string
	getenv func(string) string
	// brewPrefixes are the Homebrew prefixes looked at, only those this user
	// may write: another user's is not trusted unless PATH names it.
	brewPrefixes []string
	writable     func(dir string) bool
}

// backendCommand is the program of a backend.
func backendCommand(mux string) string {
	if mux == "tmux" || mux == "herdr" || mux == "zellij" || mux == "hc" {
		return mux
	}
	return ""
}

// brew is the first Homebrew this user may install with, "" without one.
func (s backendSearch) brew() string {
	if p := s.userBrews(); len(p) > 0 {
		return filepath.Join(p[0], "bin", "brew")
	}
	return ""
}

// userBrews are the prefixes of the Homebrews this user may install with.
func (s backendSearch) userBrews() (prefixes []string) {
	if s.goos == "windows" {
		return nil
	}
	for _, p := range s.brewPrefixes {
		if s.runnable(filepath.Join(p, "bin", "brew")) && s.writable(filepath.Join(p, "Cellar")) {
			prefixes = append(prefixes, p)
		}
	}
	return prefixes
}

// dirs are the folders an installer puts mux in, besides PATH's.
func (s backendSearch) dirs(mux string) []string {
	var dirs []string
	if s.goos == "windows" {
		local := s.getenv("LOCALAPPDATA")
		if local == "" {
			return nil
		}
		switch mux {
		case "hc":
			dirs = append(dirs, filepath.Join(local, "Programs", "herdr-core"))
		case "herdr":
			dirs = append(dirs, filepath.Join(local, "Programs", "Herdr", "bin"))
		case "tmux":
			// winget links a program here, or without the right to make
			// links puts the package's own folder in PATH.
			winget := filepath.Join(local, "Microsoft", "WinGet")
			dirs = append(dirs, filepath.Join(winget, "Links"))
			for _, p := range []string{"marlocarlo.psmux_*", filepath.Join("marlocarlo.psmux_*", "*")} {
				found, _ := filepath.Glob(filepath.Join(winget, "Packages", p))
				dirs = append(dirs, found...)
			}
		}
		return dirs
	}
	if s.home != "" && (mux == "hc" || mux == "herdr") {
		dirs = append(dirs, filepath.Join(s.home, ".local", "bin"))
	}
	if mux != "hc" {
		for _, p := range s.userBrews() {
			dirs = append(dirs, filepath.Join(p, "bin"))
		}
	}
	return dirs
}

// find is name's path in one of mux's folders, "" when it is in none.
func (s backendSearch) find(mux, name string) string {
	if s.goos == "windows" {
		name += ".exe"
	}
	for _, d := range s.dirs(mux) {
		if p := filepath.Join(d, name); filepath.IsAbs(p) && s.runnable(p) {
			return p
		}
	}
	return ""
}

func (s backendSearch) runnable(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() && (runtime.GOOS == "windows" || s.goos == "windows" || st.Mode()&0o111 != 0)
}

// addBackendToPath puts the folder of the backend's program at the end of
// this process's PATH when no folder of PATH has it: the service keeps the
// PATH of the shell that registered it, which may be older than the backend.
// herdr-core is run by its saved path instead (HcBin).
func addBackendToPath(mux string, s backendSearch) {
	name := backendCommand(mux)
	if name == "" || mux == "hc" {
		return
	}
	if _, err := exec.LookPath(name); err == nil || errors.Is(err, exec.ErrDot) {
		return
	}
	bin := s.find(mux, name)
	if bin == "" {
		return
	}
	dir := filepath.Dir(bin)
	path := dir
	if old := os.Getenv("PATH"); old != "" {
		path = strings.TrimRight(old, string(os.PathListSeparator)) + string(os.PathListSeparator) + dir
	}
	if os.Setenv("PATH", path) == nil {
		log.Printf("%s found in %s, which PATH does not name: added for this run", name, dir)
	}
}

// hostBackendSearch looks on this machine.
func hostBackendSearch() backendSearch {
	home, _ := os.UserHomeDir()
	return backendSearch{goos: runtime.GOOS, home: home, getenv: os.Getenv, brewPrefixes: muxBrewPrefixesFor(home), writable: muxDirWritable}
}
