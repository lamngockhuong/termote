package main

import (
	"net"

	"golang.org/x/sys/unix"
)

// sockpeercred reads SO_PEERCRED, a struct sockpeercred, into a 20-byte
// buffer: x/sys has no getsockopt for that struct, and GetsockoptIPv6Mreq is
// the exported one with a buffer large enough. The kernel copies only the
// struct's own 12 bytes; OpenBSD refuses a raw getsockopt syscall made
// outside libc, so unix.Syscall6 is no way around it.
func sockpeercred(fd int) ([]byte, error) {
	m, err := unix.GetsockoptIPv6Mreq(fd, unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil {
		return nil, err
	}
	return m.Multiaddr[:], nil
}

// unixPeerUID reads SO_PEERCRED: the uid of the process that made the other
// end of c, as the kernel recorded it.
func unixPeerUID(c *net.UnixConn) (int, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, err
	}
	var b []byte
	var serr error
	if err := raw.Control(func(fd uintptr) { b, serr = sockpeercred(int(fd)) }); err != nil {
		return 0, err
	}
	if serr != nil {
		return 0, serr
	}
	uid, _, err := decodeSockpeercred(b)
	return uid, err
}

// connPeerPID is the pid of the process that made the other end of c (a
// local socket connection), as the kernel recorded it at connect, or 0.
func connPeerPID(c net.Conn) int {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return 0
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return 0
	}
	pid := 0
	raw.Control(func(fd uintptr) {
		if b, err := sockpeercred(int(fd)); err == nil {
			if _, p, err := decodeSockpeercred(b); err == nil {
				pid = p
			}
		}
	})
	return pid
}
