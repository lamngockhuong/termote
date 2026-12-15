package core

import "testing"

// Whatever this machine's state, reading it never fails the app: locked
// reads only with known.
func TestScreenLocked(t *testing.T) {
	if locked, known := ScreenLocked(); locked && !known {
		t.Fatal("locked but not known")
	}
}
