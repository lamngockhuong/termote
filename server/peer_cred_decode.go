package main

import (
	"encoding/binary"
	"errors"
)

// errShortPeerCred is a peer credential buffer shorter than its struct.
var errShortPeerCred = errors.New("peer credentials are too short")

// decodeSockpeercred reads OpenBSD's struct sockpeercred { uid_t uid; gid_t
// gid; pid_t pid; }, in the host's byte order, into its uid and pid.
func decodeSockpeercred(b []byte) (uid, pid int, err error) {
	if len(b) < 12 {
		return 0, 0, errShortPeerCred
	}
	return int(binary.NativeEndian.Uint32(b[0:4])), int(int32(binary.NativeEndian.Uint32(b[8:12]))), nil
}

// decodeUnpcbid reads NetBSD's struct unpcbid { pid_t unp_pid; uid_t
// unp_euid; gid_t unp_egid; }, in the host's byte order, into its uid and
// pid.
func decodeUnpcbid(b []byte) (uid, pid int, err error) {
	if len(b) < 12 {
		return 0, 0, errShortPeerCred
	}
	return int(binary.NativeEndian.Uint32(b[4:8])), int(int32(binary.NativeEndian.Uint32(b[0:4]))), nil
}
