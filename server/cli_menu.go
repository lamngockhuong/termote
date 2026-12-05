package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// cmdMenu is the interactive menu `termote` opens without arguments. It uses
// numbered prompts, so it needs no extra tool.
func (c *cli) cmdMenu() error {
	if !c.interactive {
		c.printHelp()
		return usageError("the menu needs a terminal; pass a command instead")
	}
	c.printMenuHeader()
	switch c.choose("Select action:", []string{
		"Start (set options)", "Stop", "Restart", "Status", "Update", "View logs", "Clean logs",
		"Show password", "Container up", "Container down", "Uninstall", "Exit",
	}) {
	case "Start (set options)":
		return c.menuStart()
	case "Stop":
		return c.cmdStop(nil)
	case "Restart":
		return c.cmdRestart(nil)
	case "Status":
		return c.cmdStatus(nil)
	case "Update":
		return c.cmdUpdate(nil)
	case "View logs":
		return c.cmdLogs([]string{"follow"})
	case "Clean logs":
		return c.cmdLogs([]string{"clean"})
	case "Show password":
		return c.cmdShowPassword(nil)
	case "Container up":
		return c.cmdContainer([]string{"up"})
	case "Container down":
		return c.cmdContainer([]string{"down"})
	case "Uninstall":
		if c.confirm("Also delete the config, password and logs?") {
			return c.cmdUninstall([]string{"--purge"})
		}
		return c.cmdUninstall(nil)
	}
	return nil
}

// menuOwl is the Prompt Owl filled, in Code Page 437 blocks, scaled down
// from a drawing of the mark: half blocks keep the silhouette sharp and the
// shades (░▒▓) keep the `> <` eyes and the beak readable at this size. The
// left half is mirrored to keep it symmetric, and every line is the same
// width, so the text beside it lines up.
var menuOwl = []string{
	"█▓▄▄▄▄                  ▄▄▄▄▓█",
	" ███████▓▄▄▄▄    ▄▄▄▄▓███████ ",
	" ▒██████████████████████████▒ ",
	" ████████████████████████████ ",
	" ███▓████████████████████▓███ ",
	" ███▄ ▀▓██████████████▓▀ ▄███ ",
	" ████▀ ░▓████████████▓░ ▀████ ",
	" ███▒▄██████████████████▄▒███ ",
	" ████████████▀▀▀▀████████████ ",
	" █████████████░░█████████████ ",
	" ░██████████████████████████░ ",
	"   ▀██████████████████████▀   ",
	"      ▀▀▓████████████▓▀▀      ",
	"          ░▀▀▓██▓▀▀░          ",
}

// printMenuHeader prints the owl with the name beside its eyes and the
// version below that. Only the interactive menu shows it: help, status and
// version stay plain for scripts and agents.
func (c *cli) printMenuHeader() {
	beside := map[int]string{
		5: c.paint(ansiBold, "TERMOTE - Terminal + Remote"),
		6: c.paint(ansiDim, "v"+c.version),
	}
	fmt.Fprintln(c.out)
	for i, line := range menuOwl {
		if s, ok := beside[i]; ok {
			line += "  " + s
		}
		fmt.Fprintln(c.out, strings.TrimRight("  "+line, " "))
	}
	fmt.Fprintln(c.out)
}

// choose prints numbered options and returns the chosen one ("" on EOF).
func (c *cli) choose(header string, options []string) string {
	fmt.Fprintln(c.out, c.paint(ansiCyan, header))
	for i, o := range options {
		fmt.Fprintf(c.out, "  [%d] %s\n", i+1, o)
	}
	for {
		a := c.prompt(fmt.Sprintf("Select (1-%d): ", len(options)))
		if a == "" {
			if _, err := c.in.Peek(1); err != nil {
				return ""
			}
			continue
		}
		if n, err := strconv.Atoi(a); err == nil && n >= 1 && n <= len(options) {
			fmt.Fprintln(c.out)
			return options[n-1]
		}
	}
}

// menuStart asks every option and passes each answer explicitly, so the
// answers replace the saved values.
func (c *cli) menuStart() error {
	var args []string
	backend, _, _ := strings.Cut(c.choose("Terminal backend:", []string{
		"auto - herdr when it runs, else tmux",
		"tmux - tmux (psmux on Windows)",
		"herdr - Herdr workspaces",
		"zellij - Zellij sessions (Linux, macOS)",
		"hc - herdr-core, the terminals herdr-app shows",
	}), " ")
	if backend == "" {
		return errors.New("cancelled")
	}
	herdr := backend == "herdr"
	hc := backend == "hc"
	if backend != "auto" {
		args = append(args, "--mux", backend)
	}
	args = append(args, "--lan="+strconv.FormatBool(c.confirm("Expose to LAN?")))
	noAuth := c.confirm("Disable authentication?")
	if noAuth && herdr {
		if !c.confirm("Herdr without auth exposes every workspace. Continue?") {
			return errors.New("cancelled")
		}
		args = append(args, "--allow-herdr-no-auth")
	}
	if noAuth && hc {
		if !c.confirm("herdr-core without auth exposes every terminal. Continue?") {
			return errors.New("cancelled")
		}
		args = append(args, "--allow-hc-no-auth")
	}
	args = append(args, "--no-auth="+strconv.FormatBool(noAuth))
	if c.confirm("Publish over Tailscale HTTPS?") {
		if h := c.prompt("Tailscale hostname (e.g. myhost.ts.net): "); h != "" {
			args = append(args, "--tailscale", h)
		}
	} else {
		args = append(args, "--no-tailscale")
	}
	// Refused without auth: the tunnel opens the server to the Internet.
	if !noAuth && c.confirm("Serve through a Cloudflare Tunnel you run (cloudflared)?") {
		if h := c.prompt("Cloudflare hostname (e.g. term.example.com): "); h != "" {
			args = append(args, "--cloudflare", h)
		}
	} else {
		args = append(args, "--no-cloudflare")
	}
	return c.cmdStart(args)
}

// showPasswordJSON is what `show-password --json` prints: the username and
// each side's password, "" for a side without one (never set up, --no-auth,
// unreadable). The desktop app reads it, after the user's yes in its own
// dialog, to show the native password in its window.
type showPasswordJSON struct {
	User      string `json:"user"`
	Native    string `json:"native"`
	Container string `json:"container"`
}

// cmdShowPassword prints the username and the saved passwords, the native
// server's and the container's, each labelled; a side without one (never
// set up, --no-auth, unreadable) is named instead. --json prints them as
// one object instead.
func (c *cli) cmdShowPassword(args []string) error {
	var asJSON bool
	fs := c.newFlagSet("show-password")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError("show-password takes no arguments")
	}
	cfg, err := c.loadConfig()
	if err != nil {
		return err
	}
	if cfg == nil {
		return fmt.Errorf("no saved config at %s; run 'termote start' first", c.configFile())
	}
	type side struct {
		label, pass, fresh string
		noAuth, unreadable bool
	}
	if asJSON {
		out := showPasswordJSON{User: cfg.authUser()}
		if !cfg.NoAuth && !cfg.PasswordUnreadable {
			out.Native = cfg.Password
		}
		if cc := cfg.Container; cc != nil && !cc.NoAuth && !cc.PasswordUnreadable {
			out.Container = cc.Password
		}
		return json.NewEncoder(c.out).Encode(out)
	}
	var sides []side
	// A config only container up saved has no native server to name.
	if cfg.Container == nil || cfg.Port != 0 || cfg.Password != "" || cfg.PasswordUnreadable {
		sides = append(sides, side{label: "Native password", pass: cfg.Password, fresh: freshCommand(false), noAuth: cfg.NoAuth, unreadable: cfg.PasswordUnreadable})
	}
	if cc := cfg.Container; cc != nil {
		sides = append(sides, side{label: "Container password", pass: cc.Password, fresh: freshCommand(true), noAuth: cc.NoAuth, unreadable: cc.PasswordUnreadable})
	}
	var lines, notes []string
	allNoAuth := true
	for _, s := range sides {
		allNoAuth = allNoAuth && s.noAuth
		switch {
		case s.noAuth:
			notes = append(notes, fmt.Sprintf("%s: none, authentication is disabled (--no-auth)", s.label))
		case s.unreadable:
			notes = append(notes, fmt.Sprintf("%s: cannot be decrypted by this user on this machine; reset it with: %s", s.label, s.fresh))
		case s.pass == "":
			notes = append(notes, fmt.Sprintf("%s: none saved; set one with: %s", s.label, s.fresh))
		default:
			lines = append(lines, fmt.Sprintf("%s: %s", s.label, s.pass))
		}
	}
	if len(lines) == 0 {
		if allNoAuth {
			c.infof("Authentication is disabled (started with --no-auth)")
			return nil
		}
		return errors.New(strings.Join(notes, "; "))
	}
	fmt.Fprintf(c.out, "Username: %s\n%s\n", cfg.authUser(), strings.Join(lines, "\n"))
	for _, n := range notes {
		c.infof("%s", n)
	}
	return nil
}
