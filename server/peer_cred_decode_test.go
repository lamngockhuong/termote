package main

import (
	"encoding/binary"
	"errors"
	"testing"
)

// peerCredBytes lays out three 32-bit fields in the host's byte order, as
// the kernel copies a peer credential struct, padded to the 20-byte buffer
// it is read into.
func peerCredBytes(a, b, c uint32) []byte {
	buf := make([]byte, 20)
	binary.NativeEndian.PutUint32(buf[0:4], a)
	binary.NativeEndian.PutUint32(buf[4:8], b)
	binary.NativeEndian.PutUint32(buf[8:12], c)
	return buf
}

func TestDecodeSockpeercred(t *testing.T) {
	uid, pid, err := decodeSockpeercred(peerCredBytes(1001, 20, 4242))
	if err != nil || uid != 1001 || pid != 4242 {
		t.Errorf("got uid %d pid %d err %v, want 1001 4242", uid, pid, err)
	}
	if uid, _, err := decodeSockpeercred(peerCredBytes(0, 0, 1)); err != nil || uid != 0 {
		t.Errorf("root: uid %d err %v", uid, err)
	}
	if _, _, err := decodeSockpeercred(make([]byte, 11)); !errors.Is(err, errShortPeerCred) {
		t.Errorf("a short buffer: %v", err)
	}
}

func TestDecodeUnpcbid(t *testing.T) {
	uid, pid, err := decodeUnpcbid(peerCredBytes(4242, 1001, 20))
	if err != nil || uid != 1001 || pid != 4242 {
		t.Errorf("got uid %d pid %d err %v, want 1001 4242", uid, pid, err)
	}
	if _, _, err := decodeUnpcbid(nil); !errors.Is(err, errShortPeerCred) {
		t.Errorf("no buffer: %v", err)
	}
}
