package main

import (
	"errors"
	"fmt"
)

// The web port turned off (start --web=false): the native server listens on
// no TCP port and serves its local sockets only (the CLI's, the machine
// bridge's and the desktop app's). Only the CLI, run as this user, turns the
// port on again (start --web); no route can.

// webOffLine is how status, start and the panel name the mode.
const webOffLine = "off (no TCP port; the CLI and the desktop app reach the server over its local socket)"

// errWebOff refuses what needs a link a browser opens: with web off there is
// no address to open.
var errWebOff = errors.New("the web port is off (termote start --web=false), so there is no link to open; turn it on with: termote start --web")

// firstNoWebVersion is the first release that reads NoWeb. An older one
// would ignore it and open the port again, so update refuses to go below it
// while web is off.
const firstNoWebVersion = "2.38.0"

// webOff reports that the saved native server runs with web off.
func (s *savedConfig) webOff() bool { return s != nil && s.NoWeb }

// webOffOn reports that the native server saved on port runs with web off:
// nothing of it listens on TCP there, so the CLI never falls back to TCP on
// that port, where another program could answer. A container saved on the
// same port keeps TCP: it may be the one listening.
func (s *savedConfig) webOffOn(port, defaultPort int) bool {
	if !s.webOff() {
		return false
	}
	saved := s.Port
	if saved == 0 {
		saved = defaultPort
	}
	return port == saved && (s.Container == nil || s.Container.Port != port)
}

// socketOnly is webOffOn for the saved config.
func (c *cli) socketOnly(port int) bool {
	saved, _ := c.loadConfig()
	return saved.webOffOn(port, c.defaultPort())
}

// noWebDowngrade refuses an update to target, older than firstNoWebVersion,
// while the saved config has web off: that version would open the port.
func noWebDowngrade(saved *savedConfig, port int, target string) error {
	if !saved.webOff() || compareVersions(target, firstNoWebVersion) >= 0 {
		return nil
	}
	return fmt.Errorf("v%s does not know --web=false and would open port %d again; turn the port on first (termote start --web), or update to v%s or later", target, port, firstNoWebVersion)
}
