package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"
)

// With blocking on, a connection from another machine is served only from the
// subnet of a trusted network the machine is on now; any other one is closed
// before a byte of it is read, and one already open once it no longer holds.
// Loopback, this machine's own addresses and the local sockets are never
// refused. The other machine is told nothing.

// errLANRefused is what a refused connection's reads and writes return.
var errLANRefused = errors.New("connection from a network that is not trusted refused")

// lanGatedListener wraps the TCP listener, outside the local-user check, so
// each connection is judged on its first read or write; Accept never waits.
type lanGatedListener struct {
	net.Listener
	m *lanMonitor
}

func (m *lanMonitor) listener(ln net.Listener) net.Listener {
	return &lanGatedListener{Listener: ln, m: m}
}

func (l *lanGatedListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &lanGatedConn{Conn: c, m: l.m, accepted: time.Now()}, nil
}

type lanGatedConn struct {
	net.Conn
	m        *lanMonitor
	accepted time.Time
	once     sync.Once
	err      error

	// Guarded by m.mu.
	closed bool
	// admitted: let in, so a change of status is this connection's too;
	// before that it is judged again when the status changed meanwhile.
	admitted bool
	// okGen is the last status (lanStatus.gen) found to let it in.
	okGen uint64
	// misses counts the regular reads in a row that did not let it in.
	misses int
}

func (c *lanGatedConn) verify() error {
	c.once.Do(func() {
		if c.err = c.m.admit(c); c.err != nil {
			c.Close()
		}
	})
	return c.err
}

func (c *lanGatedConn) Read(b []byte) (int, error) {
	if err := c.verify(); err != nil {
		return 0, err
	}
	return c.Conn.Read(b)
}

func (c *lanGatedConn) Write(b []byte) (int, error) {
	if err := c.verify(); err != nil {
		return 0, err
	}
	return c.Conn.Write(b)
}

func (c *lanGatedConn) Close() error {
	c.m.mu.Lock()
	c.closed = true
	delete(c.m.conns, c)
	c.m.mu.Unlock()
	return c.Conn.Close()
}

// lanOutside refuses a machine that is in no trusted network this one is on.
const lanOutside = "outside the trusted networks"

// lanVerdict says whether a connection from src to dst may be served under s,
// else why not. since: this machine's addresses are read after it.
func (m *lanMonitor) lanVerdict(s lanStatus, src, dst netip.Addr, since time.Time) (ok bool, reason string) {
	switch {
	case !s.blocking(), src.IsLoopback(), src == dst, s.inTrusted(src):
		return true, ""
	}
	switch m.addrs.ownerSince(src, since) {
	case addrThisMachine:
		return true, ""
	case addrUnknown:
		return false, "this machine's addresses cannot be read"
	}
	switch s.state {
	case lanTrusted:
		return false, lanOutside
	case lanUnknown:
		return false, "network not trusted"
	case lanOffline:
		return false, "no network"
	}
	return false, "network not identified"
}

// admit decides whether c may be served. It is in the list before it is
// judged, and let in only under the status it was judged by: a status that
// changes in between has it judged again, one that changes later closes it
// (sweep).
func (m *lanMonitor) admit(c *lanGatedConn) error {
	src, ok1 := connAddrPort(c.RemoteAddr())
	dst, ok2 := connAddrPort(c.LocalAddr())
	if !ok1 || !ok2 {
		return errLANRefused
	}
	m.mu.Lock()
	if c.closed {
		m.mu.Unlock()
		return net.ErrClosed
	}
	m.conns[c] = struct{}{}
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), m.connWait)
	defer cancel()
	for {
		s := m.status()
		judged := s
		if s.blocking() && !src.Addr().IsLoopback() && src.Addr() != dst.Addr() && m.stale(s) {
			if err := m.refresh(ctx, true); err != nil {
				// What the last reading said may no longer hold.
				judged.state = lanUnidentified
			} else {
				s = m.status()
				judged = s
			}
		}
		ok, reason := m.lanVerdict(judged, src.Addr(), dst.Addr(), c.accepted)
		if m.decided != nil {
			m.decided()
		}
		m.mu.Lock()
		if m.cur.gen != s.gen && ctx.Err() == nil {
			m.mu.Unlock()
			continue
		}
		ok = ok && m.cur.gen == s.gen
		c.admitted, c.okGen = ok, s.gen
		m.mu.Unlock()
		if !ok {
			m.refused(src.Addr(), reason, judged.state)
			return errLANRefused
		}
		return nil
	}
}

// refused logs a refusal, at most one line per rejectLogEvery.
func (m *lanMonitor) refused(from netip.Addr, reason string, state lanState) {
	kv := []any{"from", from.String(), "reason", reason}
	if state == lanUnknown {
		kv = append(kv, "allow_with", "termote network trust")
	}
	m.refusals.printf("%s", auditLine("lan-network-refused", kv...))
}

// sweep closes the connections s no longer lets in: at once on a network
// that is not trusted, for a source in no network this machine is still on, or
// when the user changed what is let in since it was (whichever sweep gets to
// it), else after lanGraceReads regular reads in a row.
func (m *lanMonitor) sweep(s lanStatus, regular bool) {
	m.mu.Lock()
	var open []*lanGatedConn
	for c := range m.conns {
		if c.admitted {
			open = append(open, c)
		}
	}
	m.mu.Unlock()
	since := time.Now()
	for _, c := range open {
		src, _ := connAddrPort(c.RemoteAddr())
		dst, _ := connAddrPort(c.LocalAddr())
		ok, reason := m.lanVerdict(s, src.Addr(), dst.Addr(), since)
		// Its network may be the one that could not be identified this time.
		outside := reason == lanOutside && !s.unidentified(src.Addr())
		m.mu.Lock()
		// A newer status has a sweep of its own.
		drop := false
		if m.cur.gen == s.gen {
			switch {
			case ok:
				c.misses, c.okGen = 0, s.gen
			case s.state == lanUnknown, outside, c.okGen < m.userGen:
				drop = true
			case regular:
				c.misses++
				drop = c.misses >= lanGraceReads
			}
		}
		m.mu.Unlock()
		if drop {
			c.Close()
		}
	}
}
