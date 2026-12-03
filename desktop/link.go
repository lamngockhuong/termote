package main

// How the app reaches the server: every HTTP connection is one process of
// `termote desktop-spike-link` (natively, or in a WSL distro through
// wsl.exe), its stdin/stdout the connection. "unix:<path>" dials the
// desktop socket directly, a baseline for the per-process cost only.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const linkGreeting = "TERMOTE-DESKTOP-SPIKE 1 "

type linkStats struct {
	mu     sync.Mutex
	starts []float64 // ms from spawn to greeting, per connection
	open   int
	total  int
}

func (s *linkStats) add(ms float64) {
	s.mu.Lock()
	s.starts = append(s.starts, ms)
	s.total++
	s.open++
	s.mu.Unlock()
}

func (s *linkStats) closed() {
	s.mu.Lock()
	s.open--
	s.mu.Unlock()
}

func (s *linkStats) snapshot() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{"startsMs": append([]float64(nil), s.starts...), "open": s.open, "total": s.total}
}

type linker struct {
	mode  string   // "cmd" or "unix"
	argv  []string // cmd: program and args
	path  string   // unix: socket path
	stats *linkStats
}

func newLinker(spec string) (*linker, error) {
	l := &linker{stats: &linkStats{}}
	switch {
	case strings.HasPrefix(spec, "unix:"):
		l.mode, l.path = "unix", strings.TrimPrefix(spec, "unix:")
	case strings.HasPrefix(spec, "tcp:"):
		// Benchmark baseline only (the server's own port): never the app's link.
		l.mode, l.path = "tcp", strings.TrimPrefix(spec, "tcp:")
	case strings.HasPrefix(spec, "cmd:"):
		l.mode, l.argv = "cmd", strings.Fields(strings.TrimPrefix(spec, "cmd:"))
	case strings.HasPrefix(spec, "wsl:"):
		// wsl:<distro>:<linux command...>
		rest := strings.TrimPrefix(spec, "wsl:")
		distro, cmd, ok := strings.Cut(rest, ":")
		if !ok {
			return nil, errors.New("wsl:<distro>:<command>")
		}
		l.mode = "cmd"
		l.argv = append([]string{"wsl.exe", "-d", distro, "--"}, strings.Fields(cmd)...)
	default:
		return nil, fmt.Errorf("unknown link %q", spec)
	}
	return l, nil
}

func (l *linker) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	t0 := time.Now()
	if l.mode == "unix" || l.mode == "tcp" {
		var d net.Dialer
		c, err := d.DialContext(ctx, l.mode, l.path)
		if err != nil {
			return nil, err
		}
		l.stats.add(float64(time.Since(t0).Microseconds()) / 1000)
		return &countedConn{Conn: c, stats: l.stats}, nil
	}
	cmd := exec.Command(l.argv[0], l.argv[1:]...)
	hideWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4096}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(stdout, 64<<10)
	type res struct {
		line string
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		line, err := br.ReadString('\n')
		ch <- res{line, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil || !strings.HasPrefix(r.line, linkGreeting) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return nil, fmt.Errorf("link: no greeting (%q, %v, stderr %q)", r.line, r.err, stderr.String())
		}
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, errors.New("link: no greeting in 15 s")
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, ctx.Err()
	}
	l.stats.add(float64(time.Since(t0).Microseconds()) / 1000)
	return &procConn{cmd: cmd, r: br, w: stdin, stats: l.stats}, nil
}

type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}

type countedConn struct {
	net.Conn
	stats *linkStats
	once  sync.Once
}

func (c *countedConn) Close() error {
	c.once.Do(c.stats.closed)
	return c.Conn.Close()
}

// procConn is a net.Conn over a child's stdout (read) and stdin (write).
type procConn struct {
	cmd   *exec.Cmd
	r     *bufio.Reader
	w     io.WriteCloser
	stats *linkStats
	once  sync.Once
}

func (c *procConn) Read(p []byte) (int, error)  { return c.r.Read(p) }
func (c *procConn) Write(p []byte) (int, error) { return c.w.Write(p) }
func (c *procConn) Close() error {
	c.once.Do(func() {
		c.stats.closed()
		c.w.Close()
		done := make(chan struct{})
		go func() { _ = c.cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = c.cmd.Process.Kill()
			<-done
		}
	})
	return nil
}
func (c *procConn) LocalAddr() net.Addr                { return pipeAddr{} }
func (c *procConn) RemoteAddr() net.Addr               { return pipeAddr{} }
func (c *procConn) SetDeadline(time.Time) error        { return nil }
func (c *procConn) SetReadDeadline(time.Time) error    { return nil }
func (c *procConn) SetWriteDeadline(t time.Time) error { return nil }

type pipeAddr struct{}

func (pipeAddr) Network() string { return "stdio" }
func (pipeAddr) String() string  { return "stdio" }
