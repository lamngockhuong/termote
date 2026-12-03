package main

import (
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
)

// cmdBridge joins stdin and stdout to the machine bridge of the server
// running here. It is the forced command of the key another termote
// installed (`termote machine add`), never typed by hand: it reads no
// SSH_ORIGINAL_COMMAND and runs nothing else. --socket-dir is fixed in that
// command, since sshd's environment may not give the XDG_STATE_HOME the
// service runs with. Before any HTTP byte it writes the greeting line, so the
// other end can tell it from a shell that answered instead.
func (c *cli) cmdBridge(args []string) error {
	var socketDir string
	fs := c.newFlagSet("bridge")
	fs.StringVar(&socketDir, "socket-dir", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) > 0 {
		return usageError("bridge takes no arguments but --socket-dir")
	}
	dir, err := c.socketDirArg(socketDir)
	if err != nil {
		return err
	}
	saved, err := c.loadConfig()
	if err != nil {
		return err
	}
	if saved == nil {
		return fmt.Errorf("no native termote here: run 'termote start' on this machine first")
	}
	conn, err := dialBridgeServer(dir, c.savedPort(saved))
	if err != nil {
		return fmt.Errorf("the termote server is not running here: %v", err)
	}
	defer conn.Close()
	if _, err := fmt.Fprintf(c.out, "%s%s\n", bridgeGreeting, c.version); err != nil {
		return err
	}
	// The server's side ending (an idle connection closed) ends the bridge.
	// stdin ending (the other termote closed its SSH session, or a client
	// sent its last request) closes only the way to the server: what the
	// server still answers is copied out before the bridge ends.
	joinConn(conn, c.in, c.out)
	return nil
}

// socketDirArg is the socket dir a forced or spawned command names with
// --socket-dir (absolute, in this machine's own form), or the CLI's own when
// it names none: sshd and wsl.exe may not give the command the
// XDG_STATE_HOME the service runs with.
func (c *cli) socketDirArg(socketDir string) (string, error) {
	if socketDir == "" {
		return c.localSocketDir(), nil
	}
	abs := strings.HasPrefix(socketDir, "/")
	if c.goos == "windows" {
		abs = filepath.IsAbs(socketDir)
	}
	if !abs {
		return "", usageError("--socket-dir must be an absolute path")
	}
	return socketDir, nil
}

// joinConn copies in to conn and conn to out until conn's side ends. in
// ending closes only the way to conn (CloseWrite, where conn has one): what
// conn still sends is copied to out before joinConn returns. Otherwise it
// returns at once, and the caller's close of conn and in ends the copy still
// running.
func joinConn(conn net.Conn, in io.Reader, out io.Writer) {
	fromServer := make(chan struct{})
	toServer := make(chan struct{})
	go func() {
		defer close(toServer)
		_, _ = io.Copy(conn, in)
	}()
	go func() {
		defer close(fromServer)
		_, _ = io.Copy(out, conn)
	}()
	select {
	case <-fromServer:
		return
	case <-toServer:
	}
	cw, ok := conn.(interface{ CloseWrite() error })
	if !ok || cw.CloseWrite() != nil {
		return
	}
	<-fromServer
}
