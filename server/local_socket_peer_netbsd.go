package main

import (
	"net"

	"golang.org/x/sys/unix"
)

// localPeerEID is NetBSD's LOCAL_PEEREID (sys/un.h), at level 0 (SOL_LOCAL):
// x/sys names neither.
const localPeerEID = 3

// unpcbid reads LOCAL_PEEREID, a struct unpcbid, into a 20-byte buffer: x/sys
// has no getsockopt for that struct, and GetsockoptIPv6Mreq is the exported
// one with a buffer large enough. The kernel copies only the struct's own 12
// bytes.
func unpcbid(fd int) ([]byte, error) {
	m, err := unix.GetsockoptIPv6Mreq(fd, 0, localPeerEID)
	if err != nil {
		return nil, err
	}
	return m.Multiaddr[:], nil
}

// unixPeerUID reads LOCAL_PEEREID: the effective uid of the process that
// made the other end of c, as the kernel recorded it at connect or listen.
func unixPeerUID(c *net.UnixConn) (int, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, err
	}
	var b []byte
	var serr error
	if err := raw.Control(func(fd uintptr) { b, serr = unpcbid(int(fd)) }); err != nil {
		return 0, err
	}
	if serr != nil {
		return 0, serr
	}
	uid, _, err := decodeUnpcbid(b)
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
		if b, err := unpcbid(int(fd)); err == nil {
			if _, p, err := decodeUnpcbid(b); err == nil {
				pid = p
			}
		}
	})
	return pid
}
