package main

import (
	"fmt"
	"io"
	"net"
	"sync/atomic"

	"github.com/hashicorp/yamux"
)

// cmdDesktopLink joins the desktop app to the desktop socket of the server
// running here, over stdin and stdout: the app starts it (natively, or
// through wsl.exe for a server inside WSL) and keeps it for as long as it
// runs, never typed by hand. After the greeting line, stdio carries a yamux
// session the app opens streams on; each stream is one connection to the
// desktop socket. One process for every connection: starting one per
// connection costs about 300 ms on Windows, more through wsl.exe.
//
// It dials the way the CLI does (dialSocketOS: the socket dir must be the
// user's own, and the server end must belong to the user or root/SYSTEM),
// for every stream. A dial that fails reads the saved port again, so the
// link follows a server that came back on another port. The socket signs nobody in, so the link gives a caller
// nothing it could not get from TCP on loopback.
func (c *cli) cmdDesktopLink(args []string) error {
	var socketDir string
	fs := c.newFlagSet("desktop-link")
	fs.StringVar(&socketDir, "socket-dir", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) > 0 {
		return usageError("desktop-link takes no arguments but --socket-dir")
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
		return fmt.Errorf("no native Termote here: run 'termote start' on this machine first")
	}
	port := c.savedPort(saved)
	// Once before the greeting, so a server that is not running, or a
	// socket another user holds, is reported as such and not as a stream
	// that closes at once.
	probe, err := dialDesktopServer(dir, port)
	if err != nil {
		return fmt.Errorf("the Termote server is not running here: %v", err)
	}
	probe.Close()
	var current atomic.Int64
	current.Store(int64(port))
	dial := func() (net.Conn, error) {
		p := int(current.Load())
		conn, err := dialDesktopServer(dir, p)
		if err == nil {
			return conn, nil
		}
		// The server may have come back on another port (restart --port,
		// or a port that moved): it names its sockets after its port, and
		// the port it runs on is the one restart saved. Read it again and
		// follow it, or the link keeps dialling a socket that is gone.
		saved, lerr := c.loadConfig()
		if lerr != nil || saved == nil {
			return nil, err
		}
		next := c.savedPort(saved)
		if next == p {
			return nil, err
		}
		current.CompareAndSwap(int64(p), int64(next))
		return dialDesktopServer(dir, next)
	}
	if _, err := fmt.Fprintf(c.out, "%s%s\n", desktopGreeting, c.version); err != nil {
		return err
	}
	sess, err := yamux.Server(stdioConn{in: c.in, out: c.out}, desktopLinkConfig())
	if err != nil {
		return err
	}
	defer sess.Close()
	for {
		st, err := sess.Accept()
		if err != nil {
			// The app ended the session, or stdin ended with it.
			return nil
		}
		go func() {
			defer st.Close()
			conn, err := dial()
			if err != nil {
				// The stream closing unanswered tells the app.
				return
			}
			defer conn.Close()
			joinConn(conn, st, st)
		}()
	}
}

// desktopLinkConfig is yamux's default with its log silenced: stderr is the
// app's, and a session ending is no error to report.
func desktopLinkConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.LogOutput = io.Discard
	return cfg
}

// stdioConn is stdin and stdout as the one connection yamux runs on.
type stdioConn struct {
	in  io.Reader
	out io.Writer
}

func (s stdioConn) Read(p []byte) (int, error)  { return s.in.Read(p) }
func (s stdioConn) Write(p []byte) (int, error) { return s.out.Write(p) }

// Close closes whichever of stdin and stdout can be closed: the process ends
// right after anyway.
func (s stdioConn) Close() error {
	if c, ok := s.in.(io.Closer); ok {
		c.Close()
	}
	if c, ok := s.out.(io.Closer); ok {
		c.Close()
	}
	return nil
}
