package main

import (
	"log"
	"os"
	"slices"
	"strings"
)

// Applying start options (start, restart with options, restart --web, from a
// terminal or the desktop app) leaves one "audit: start_options" line in the
// server log (termote.log, which every supervisor writes to): the command,
// and the names of the options it changed. Only names: never a value, so no
// password, host, folder or user name ever reaches the line. A first start
// says first="true" with the options it was given. A start or restart that
// changes nothing writes no line.

// startOptionsChanged are the names of the options that differ between the
// saved config prev and o, in the order start's help lists them; nil when
// prev is nil (nothing was saved yet).
func (c *cli) startOptionsChanged(prev *savedConfig, o startOptions) []string {
	if prev == nil {
		return nil
	}
	var out []string
	add := func(changed bool, name string) {
		if changed {
			out = append(out, name)
		}
	}
	add(c.savedPort(prev) != o.port, "port")
	add(prev.NoWeb != o.noWeb, "web")
	add(prev.LAN != o.lan, "lan")
	add(prev.NoAuth != o.noAuth, "no-auth")
	add(prev.Mux != "" && prev.Mux != o.mux, "mux")
	add(prev.Tailscale != o.tailscale, "tailscale")
	add(prev.Cloudflare != o.proxy.cloudflare, "cloudflare")
	add(prev.ProxyClientHeader != o.proxy.proxyHeader, "proxy-client-header")
	add(prev.HerdrAllowNoAuth != o.herdrNoAuth, "allow-herdr-no-auth")
	add(prev.HcAllowNoAuth != o.hcNoAuth, "allow-hc-no-auth")
	add(prev.authUser() != o.user, "user")
	for _, l := range []struct {
		before, after []string
		name          string
		eq            func(a, b string) bool
	}{
		{prev.AllowHosts, o.allowHosts, "host", strings.EqualFold},
		{prev.AllowPaths, o.allowPaths, "path", sameName},
		{prev.AllowLocalUsers, o.allowLocalUsers, "local-user", sameName},
	} {
		add(slices.ContainsFunc(l.after, func(v string) bool { return !containsBy(l.before, v, l.eq) }), "allow-"+l.name)
		add(slices.ContainsFunc(l.before, func(v string) bool { return !containsBy(l.after, v, l.eq) }), "remove-"+l.name)
	}
	add(o.fresh, "fresh")
	return out
}

func sameName(a, b string) bool { return a == b }

func containsBy(l []string, v string, eq func(a, b string) bool) bool {
	return slices.ContainsFunc(l, func(x string) bool { return eq(x, v) })
}

// startOptionsAudit is the audit line of cmd applying o over prev, or ""
// when nothing changed. given are the options named on the command line,
// what a first start reports.
func (c *cli) startOptionsAudit(cmd string, prev *savedConfig, o startOptions, given map[string]bool, devicesSignedOut bool, portMovedFrom int) string {
	kv := []any{"command", cmd}
	if prev == nil {
		names := make([]string, 0, len(given))
		for name := range given {
			if name != "dry-run" && name != "json" {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		kv = append(kv, "first", true, "options", names)
	} else {
		changed := c.startOptionsChanged(prev, o)
		if len(changed) == 0 {
			return ""
		}
		kv = append(kv, "changed", changed)
	}
	if devicesSignedOut {
		kv = append(kv, "devicesSignedOut", true)
	}
	if portMovedFrom != 0 {
		// The port was in use, so it moved from portMovedFrom to o.port.
		kv = append(kv, "portMovedFrom", portMovedFrom, "port", o.port)
	}
	return auditLine("start_options", append(kv, "by", "cli")...)
}

// auditToServerLog appends line to the server log, as the server's own log
// lines are written (a log.LstdFlags time first); "" writes nothing. A log
// that cannot be opened is only warned about: the options are applied.
func (c *cli) auditToServerLog(line string) {
	if line == "" {
		return
	}
	if err := c.ensureStateDir(); err != nil {
		c.warnf("Could not write the audit line to the server log: %v", err)
		return
	}
	f, err := os.OpenFile(c.serverLog(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		c.warnf("Could not write the audit line to the server log: %v", err)
		return
	}
	defer f.Close()
	log.New(f, "", log.LstdFlags).Print(line)
}
