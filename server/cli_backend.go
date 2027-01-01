package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// termote backend: which terminal backends this computer has, and installing
// one for this user. Only switch (cli_backend_switch.go) changes which one is
// saved.

//go:embed backend_scripts/README.md backend_scripts/LICENSE
//go:embed backend_scripts/hc-install.sh backend_scripts/hc-install.ps1
//go:embed backend_scripts/herdr-install.sh backend_scripts/herdr-install.ps1
var backendScriptFS embed.FS

const backendUsage = `usage: termote backend list [--json]
       termote backend install <hc|herdr|tmux|zellij> [--yes] [--json]
       termote backend switch <hc|herdr|tmux|zellij> [--agents] [--dry-run] [--yes] [--json]
       termote backend license`

// backendHost is what termote backend reads of the machine, for tests to set.
type backendHost struct {
	root, container bool
}

func (c *cli) backendMachine() backendHost {
	if c.backendHost != nil {
		return *c.backendHost
	}
	return backendHost{root: os.Geteuid() == 0, container: runningInContainer()}
}

func (c *cli) cmdBackend(args []string) error {
	if len(args) == 0 {
		return usageError(backendUsage)
	}
	switch args[0] {
	case "list":
		return c.backendList(args[1:])
	case "install":
		return c.backendInstall(args[1:])
	case "switch":
		return c.backendSwitch(args[1:])
	case "license":
		if len(args) > 1 {
			return usageError(backendUsage)
		}
		for _, name := range []string{"README.md", "LICENSE"} {
			b, err := backendScriptFS.ReadFile("backend_scripts/" + name)
			if err != nil {
				return err
			}
			fmt.Fprintf(c.out, "%s\n", b)
		}
		return nil
	}
	return usageError(backendUsage)
}

// backendWay is how a backend gets onto this computer: "button" (termote
// backend install does it), "command" (Command, for the user to run), or
// "none" (URL when there is a page to read, Reason why).
type backendWay struct {
	Action  string `json:"action"`
	Command string `json:"command,omitempty"`
	URL     string `json:"url,omitempty"`
	Reason  string `json:"reason,omitempty"`
	// argv is the package manager's command; empty: the script Termote
	// carries.
	argv []string
}

// backendInfo is one backend in list --json.
type backendInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Installed: a program was found; Usable: start takes it. Problem says
	// why not.
	Installed   bool   `json:"installed"`
	Usable      bool   `json:"usable"`
	Version     string `json:"version,omitempty"`
	Problem     string `json:"problem,omitempty"`
	Recommended bool   `json:"recommended"`
	// Install is left out for a usable one.
	Install *backendWay `json:"install,omitempty"`
}

// backendListing is list --json.
type backendListing struct {
	// Configured: start saved options here, Saved the backend among them.
	Configured bool   `json:"configured"`
	Saved      string `json:"saved,omitempty"`
	// Pick is the usable one a first start takes without --mux, "" without
	// a usable one.
	Pick     string        `json:"pick,omitempty"`
	Backends []backendInfo `json:"backends"`
	// Switch is what termote backend switch offers; left out before the
	// first start. The desktop app shows its button for it only.
	Switch *backendOffer `json:"switch,omitempty"`
}

// backendName is how a person knows a backend.
func (c *cli) backendName(mux string) string {
	switch {
	case mux == "hc":
		return "herdr-core"
	case mux == "herdr":
		return "Herdr"
	case mux == "zellij":
		return "Zellij"
	case c.goos == "windows":
		return "psmux"
	}
	return "tmux"
}

// backendState looks for mux as start does.
func (c *cli) backendState(mux string) backendInfo {
	b := backendInfo{ID: mux, Name: c.backendName(mux)}
	bin, err := "", error(nil)
	if mux == "hc" {
		if bin, err = c.findHc(); err != nil {
			// Another program may have the name hc: only one that says it is
			// herdr-core counts as installed.
			bins, _ := c.hcPrograms()
			for _, p := range bins {
				if c.hcVersion(p) != "" {
					bin = p
					break
				}
			}
		}
	} else {
		bin, _ = c.findBackend(mux)
		err = c.preflight(mux)
	}
	b.Installed, b.Usable = bin != "", err == nil
	if !b.Installed {
		return b
	}
	if out, verr := c.run.Output("", nil, bin, muxVersionArgs(mux)...); verr == nil {
		b.Version = parseMuxVersion(mux, string(out))
	} else if err == nil {
		b.Usable, err = false, fmt.Errorf("%s is there, but it does not run: %s", b.Name, bin)
	}
	if err != nil {
		b.Problem = err.Error()
	}
	return b
}

// backendWayFor is how mux is installed on this computer.
func (c *cli) backendWayFor(mux string) backendWay {
	host := c.backendMachine()
	if host.container {
		return backendWay{Action: muxActionNone, Reason: "a container's backend comes with its image"}
	}
	page := map[string]string{"hc": "https://herdr.dev/core/", "herdr": "https://herdr.dev",
		"zellij": "https://zellij.dev/documentation/installation", "tmux": "https://github.com/tmux/tmux/wiki/Installing"}[mux]
	if mux == "hc" || mux == "herdr" {
		switch {
		case mux == "hc" && c.goos == "windows" && c.hostArch == "arm64":
			return backendWay{Action: muxActionNone, URL: page, Reason: "herdr-core has no build for Windows on ARM yet"}
		case host.root:
			return backendWay{Action: muxActionNone, URL: page, Reason: "it is installed for one user, never as root"}
		}
		return backendWay{Action: muxActionButton, Command: "termote backend install " + mux}
	}
	if c.goos == "windows" {
		argv := []string{"winget", "install", "--id", "marlocarlo.psmux", "--exact", "--source", "winget"}
		if _, err := c.run.LookPath("winget"); err != nil {
			return backendWay{Action: muxActionNone, URL: "https://github.com/psmux/psmux", Reason: "winget is not here"}
		}
		return backendWay{Action: muxActionButton, Command: strings.Join(argv, " "),
			argv: append(argv, "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity")}
	}
	if brew := c.backendSearch().brew(); brew != "" && !host.root {
		argv := []string{brew, "install", "--formula", mux}
		return backendWay{Action: muxActionButton, Command: muxQuoteWords(c.goos, argv), argv: argv}
	}
	if _, err := c.run.LookPath("brew"); err == nil || c.goos == "darwin" {
		return backendWay{Action: muxActionCommand, Command: "brew install " + mux, URL: page}
	}
	for _, m := range []struct{ tool, command string }{
		{"apt-get", "sudo apt install "}, {"dnf", "sudo dnf install "}, {"zypper", "sudo zypper install "},
		{"pacman", "sudo pacman -S "}, {"apk", "sudo apk add "},
	} {
		// Of these only Arch and Alpine have a Zellij, and new enough.
		if mux == "zellij" && m.tool != "pacman" && m.tool != "apk" {
			continue
		}
		if _, err := c.run.LookPath(m.tool); err == nil {
			return backendWay{Action: muxActionCommand, Command: m.command + mux, URL: page}
		}
	}
	return backendWay{Action: muxActionNone, URL: page, Reason: "no package manager Termote knows has it here"}
}

// backends are the backends of this OS, the preferred first.
func (c *cli) backends() []backendInfo {
	list := []backendInfo{}
	for i, mux := range osMuxes(c.goos, c.hostArch) {
		b := c.backendState(mux)
		b.Recommended = i == 0
		if !b.Usable {
			way := c.backendWayFor(mux)
			// An installer adds a backend; one too old has its own update.
			if b.Installed {
				way = backendWay{Action: muxActionNone, URL: way.URL, Reason: b.Problem}
			}
			b.Install = &way
		}
		list = append(list, b)
	}
	return list
}

func (c *cli) backendList(args []string) error {
	asJSON := false
	fs := c.newFlagSet("backend list")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError(backendUsage)
	}
	l := backendListing{Backends: c.backends()}
	var usable []string
	for _, b := range l.Backends {
		if b.Usable {
			usable = append(usable, b.ID)
		}
	}
	if usable, _ = c.runningFirst(usable, hcEnv{}); len(usable) > 0 {
		l.Pick = usable[0]
	}
	// A config that cannot be read is still one: start says what is wrong.
	cfg, err := c.loadConfig()
	if l.Configured = err != nil || cfg != nil; cfg != nil {
		l.Saved = cfg.Mux
		l.Switch = c.switchOffer(l)
	}
	if asJSON {
		return c.backendJSON(l)
	}
	for _, b := range l.Backends {
		state := "not installed"
		switch {
		case b.Usable:
			state = strings.TrimSpace("ready " + b.Version)
		case b.Installed:
			state = b.Problem
		}
		if b.Recommended {
			state += " (recommended)"
		}
		if b.ID == l.Saved {
			state += " (the one Termote uses)"
		}
		fmt.Fprintf(c.out, "%-7s %-11s %s\n", b.ID, b.Name, state)
		if b.Install == nil || b.Installed {
			continue
		}
		switch w := b.Install; {
		case w.Action == muxActionButton:
			fmt.Fprintf(c.out, "%19s install it: termote backend install %s\n", "", b.ID)
		case w.Command != "":
			fmt.Fprintf(c.out, "%19s install it: %s\n", "", w.Command)
		default:
			fmt.Fprintf(c.out, "%19s %s: %s\n", "", w.Reason, w.URL)
		}
	}
	return nil
}

func (c *cli) backendJSON(v any) error {
	enc := json.NewEncoder(c.out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// backendInstalledAt is where mux's own installer puts its program.
func (c *cli) backendInstalledAt(mux string) (string, error) {
	name := map[string]string{"hc": "herdr-core", "herdr": "herdr"}[mux]
	if name == "" {
		return c.findBackend(mux)
	}
	s := c.backendSearch()
	// Homebrew's is not the script's.
	s.brewPrefixes = nil
	if bin := s.find(mux, name); bin != "" {
		return bin, nil
	}
	dir := "its folder"
	if d := s.dirs(mux); len(d) > 0 {
		dir = filepath.Clean(d[0])
	}
	return "", errors.New("no " + name + " in " + dir)
}
