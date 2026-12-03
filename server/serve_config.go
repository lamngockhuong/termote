package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// serveConfigFromSaved is the one place the server's settings are built from
// the saved config. Bind follows LAN explicitly: without it the server only
// listens on loopback, whatever the environment says.
func serveConfigFromSaved(s savedConfig, defaultPort int) serveConfig {
	port := s.Port
	if port == 0 {
		port = defaultPort
	}
	bind := "127.0.0.1"
	if s.LAN {
		bind = "0.0.0.0"
	}
	mux := s.Mux
	if mux == "" {
		mux = "tmux"
	}
	var hosts []string
	if s.Tailscale != "" {
		host, _ := splitTailscale(s.Tailscale)
		hosts = append(hosts, strings.ToLower(host))
	}
	if s.Cloudflare != "" {
		hosts = append(hosts, strings.ToLower(s.Cloudflare))
	}
	hosts = append(hosts, s.AllowHosts...)
	return serveConfig{
		Port:             strconv.Itoa(port),
		User:             s.authUser(),
		Pass:             s.Password,
		NoAuth:           s.NoAuth,
		Bind:             bind,
		AllowedHosts:     strings.Join(hosts, ","),
		AllowLocalAddr:   s.LAN,
		MuxBackend:       mux,
		HerdrAllowNoAuth: s.HerdrAllowNoAuth,
		HcAllowNoAuth:    s.HcAllowNoAuth,
		HcBin:            s.HcBin,
		HcEnv:            s.HcEnv,
		ClaudeConfigDir:  s.ClaudeConfigDir,
		CodexHome:        s.CodexHome,
		Tailscale:        s.Tailscale,
		Cloudflare:       s.Cloudflare,
		// Natively the proxy (cloudflared, ngrok) reaches the server over
		// loopback only: the header is read from there alone.
		ProxyClientHeader: canonicalProxyHeader(proxyClientHeader(s.Cloudflare, s.ProxyClientHeader)),
		CheckLocalUsers:   true,
		AllowLocalUsers:   s.AllowLocalUsers,
		Places:            placeSpecs(s.AllowPaths),
	}
}

// errConfigUnusable means the saved config exists but cannot run a server.
var errConfigUnusable = errors.New("saved config unusable")

// loadServeConfig reads the saved config when there is one and ignores every
// TERMOTE_* variable then; only without a config file (the container, tests,
// a manual run) does the environment configure the server, TERMOTE_PWA_DIR
// included.
func (c *cli) loadServeConfig() (serveConfig, error) {
	saved, err := c.loadConfig()
	if err != nil {
		return serveConfig{}, fmt.Errorf("%w: cannot read %s: %v", errConfigUnusable, c.configFile(), err)
	}
	if saved == nil {
		return newServeConfigFromEnv(), nil
	}
	if !saved.NoAuth && saved.Password == "" {
		why := "has no password"
		if saved.PasswordUnreadable {
			why = "has a password that cannot be decrypted (was " + c.secretFile() + " removed or replaced?)"
		}
		return serveConfig{}, fmt.Errorf("%w: %s %s; set a new one with: termote start --fresh", errConfigUnusable, c.configFile(), why)
	}
	cfg := serveConfigFromSaved(*saved, c.defaultPort())
	// Native only: the container runs from the environment.
	cfg.LocalSocketDir = c.localSocketDir()
	cfg.MachinesFile = c.machinesFile()
	cfg.MachineSSHDir = c.machineSSHDir()
	cfg.MachineCtlDir = filepath.Join(c.localSocketDir(), "ssh")
	// Desktop spike only: a machine reached over another local server's
	// bridge socket (no sshd), with a saved config.
	cfg.MachineBridges = os.Getenv("SPIKE_MACHINE_BRIDGE")
	return cfg, nil
}
