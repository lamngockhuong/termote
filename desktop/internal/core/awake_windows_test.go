//go:build windows

package core

import "testing"

// A real power request: created, set and cleared; the power status reads.
func TestPowerRequestReal(t *testing.T) {
	b := newSleepBlocker()
	if err := b.Hold(AwakeReason); err != nil {
		t.Fatal(err)
	}
	if err := b.Hold(AwakeReason); err != nil {
		t.Fatal(err)
	}
	if err := b.Release(); err != nil {
		t.Fatal(err)
	}
	if err := b.Release(); err != nil {
		t.Fatal(err)
	}
	// The handle is kept: a second hold reuses it.
	h := b.(*windowsBlocker).handle
	if err := b.Hold(AwakeReason); err != nil || b.(*windowsBlocker).handle != h {
		t.Fatalf("hold again: %v", err)
	}
	if err := b.Release(); err != nil {
		t.Fatal(err)
	}
	on, known := newPowerSource().OnBattery()
	t.Logf("power status: on battery %v, known %v", on, known)
}

func TestPowerLineStatus(t *testing.T) {
	for line, want := range map[byte][2]bool{0: {true, true}, 1: {false, true}, 255: {false, false}, 7: {false, false}} {
		if on, known := windowsLineOnBattery(line); on != want[0] || known != want[1] {
			t.Errorf("%d: %v %v", line, on, known)
		}
	}
}
