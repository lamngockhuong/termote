//go:build windows

package core

import (
	"encoding/binary"
	"testing"
)

func TestScreenLockWindows(t *testing.T) {
	info := func(level, flags uint32) []byte {
		b := make([]byte, 24)
		binary.LittleEndian.PutUint32(b[0:4], level)
		binary.LittleEndian.PutUint32(b[16:20], flags)
		return b
	}
	for _, tt := range []struct {
		b             []byte
		locked, known bool
	}{
		{info(1, 0), true, true},
		{info(1, 1), false, true},
		{info(1, 0xffffffff), false, false},
		{info(2, 1), false, false},
		{make([]byte, 8), false, false},
	} {
		if locked, known := sessionFlagsLocked(tt.b); locked != tt.locked || known != tt.known {
			t.Errorf("%v: %v %v", tt.b, locked, known)
		}
	}
	// This session's: a desktop session answers.
	if _, known := ScreenLocked(); !known {
		t.Log("the lock state of this session is not known")
	}
}
