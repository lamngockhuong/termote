package main

import (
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
		"Container up", "Container down", "Uninstall", "Exit",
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

// chooseDefault is choose taking Enter (or the end of the input) as the first
// option; it returns the index chosen.
func (c *cli) chooseDefault(header string, options []string) int {
	fmt.Fprintln(c.out, c.paint(ansiCyan, header))
	for i, o := range options {
		fmt.Fprintf(c.out, "  [%d] %s\n", i+1, o)
	}
	for {
		a := c.prompt(fmt.Sprintf("Select (1-%d, Enter for 1): ", len(options)))
		if a == "" {
			return 0
		}
		if n, err := strconv.Atoi(a); err == nil && n >= 1 && n <= len(options) {
			fmt.Fprintln(c.out)
			return n - 1
		}
	}
}

// menuStart asks every option and passes each answer explicitly, so the
// answers replace the saved values.
func (c *cli) menuStart() error {
	var args []string
	muxes := osMuxes(c.goos, c.hostArch)
	lines := []string{"auto - the one used before; the first time, of those installed: " + strings.Join(muxes, ", ")}
	for _, mux := range muxes {
		lines = append(lines, c.muxLine(mux))
	}
	backend, _, _ := strings.Cut(c.choose("Terminal backend:", lines), " ")
	if backend == "" {
		return errors.New("cancelled")
	}
	herdr := backend == "herdr"
	hc := backend == "hc"
	if backend != "auto" {
		args = append(args, "--mux", backend)
	}
	args = append(args, "--lan="+strconv.FormatBool(c.confirm("Expose to LAN (and trust the network this machine is on now)?")))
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

// errShowPasswordGone is all show-password says now: Termote keeps only a
// hash of each password (password_hash.go), so none can be shown again.
var errShowPasswordGone = errors.New("Termote no longer keeps the password, so it cannot be shown again. Set a new one in your own terminal: termote restart --fresh (a generated one, shown once) or termote restart --password-stdin (one of your own); the container's: termote container up --fresh")

// cmdShowPassword is kept, out of help and the menu, so a user or script of
// an older version learns what replaced it. It fails with --json too.
func (c *cli) cmdShowPassword([]string) error { return errShowPasswordGone }
