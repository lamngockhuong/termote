package main

// Throwaway code of the Wails desktop spike (branch spike/desktop-wails);
// never merged. It adds a desktop socket that signs nobody in (unlike the
// CLI socket's authLocal) and a stdio command that joins it, so the spike's
// guard and smoke checks pass for the reasons a production socket would.

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
)

// spikeDesktopGreeting is written before any HTTP byte by desktop-spike-link.
const spikeDesktopGreeting = "TERMOTE-DESKTOP-SPIKE 1 "

// spikeDesktopSocketName is <port>.desktop (<dir>/<port>.desktop.sock) or
// the pipe termote-<SID>-<port>-desktop.
func spikeDesktopSocketName(port string) string {
	if runtime.GOOS == "windows" {
		return port + "-desktop"
	}
	return port + ".desktop"
}

// serveSpikeDesktopSocket serves srv on the desktop socket with a plain
// listener: its connections carry neither the local-socket nor the bridge
// mark, so every request signs in like a TCP one (device cookie).
func serveSpikeDesktopSocket(srv *http.Server, dir, port string) func() {
	return serveSocket(srv, dir, spikeDesktopSocketName(port), "desktop socket (spike)",
		"the desktop spike cannot connect", func(l net.Listener) net.Listener { return l })
}

// cmdDesktopSpikeLink joins stdin/stdout to the desktop socket. --socket-dir
// and --port are explicit: wsl.exe gives the command no XDG environment.
func (c *cli) cmdDesktopSpikeLink(args []string) error {
	var socketDir string
	var port int
	fs := c.newFlagSet("desktop-spike-link")
	fs.StringVar(&socketDir, "socket-dir", "", "")
	fs.IntVar(&port, "port", 0, "")
	if _, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	}
	if socketDir == "" {
		socketDir = c.localSocketDir()
	}
	if port == 0 {
		saved, err := c.loadConfig()
		if err != nil || saved == nil {
			return fmt.Errorf("no saved config and no --port")
		}
		port = c.savedPort(saved)
	}
	conn, err := dialSocketOS(socketDir, spikeDesktopSocketName(strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("desktop socket: %v", err)
	}
	defer conn.Close()
	if _, err := fmt.Fprintf(c.out, "%s%s\n", spikeDesktopGreeting, c.version); err != nil {
		return err
	}
	fromServer := make(chan struct{})
	toServer := make(chan struct{})
	go func() {
		defer close(toServer)
		_, _ = io.Copy(conn, c.in)
	}()
	go func() {
		defer close(fromServer)
		_, _ = io.Copy(c.out, conn)
	}()
	select {
	case <-fromServer:
		return nil
	case <-toServer:
	}
	if cw, ok := conn.(interface{ CloseWrite() error }); ok && cw.CloseWrite() == nil {
		<-fromServer
	}
	return nil
}

// cmdDesktopSpikeConfig writes a saved config (port, password, tmux) so an
// isolated `serve` opens its sockets without `start` registering a service.
func (c *cli) cmdDesktopSpikeConfig(args []string) error {
	var port int
	var pass, user string
	fs := c.newFlagSet("desktop-spike-config")
	fs.IntVar(&port, "port", 0, "")
	fs.StringVar(&pass, "password", "", "")
	fs.StringVar(&user, "user", "admin", "")
	if _, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	}
	if port == 0 || pass == "" {
		return usageError("desktop-spike-config needs --port and --password")
	}
	if err := c.saveConfig(savedConfig{Port: port, Password: pass, User: user, Mux: "tmux"}); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "saved %s; socket dir %s\n", c.configFile(), filepath.ToSlash(c.localSocketDir()))
	return nil
}
