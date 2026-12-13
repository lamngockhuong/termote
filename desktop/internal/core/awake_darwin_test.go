//go:build darwin && cgo

package core

import "testing"

func ownAssertions(t *testing.T) int {
	t.Helper()
	n := ownAssertionCount(AwakeReason)
	if n < 0 {
		t.Fatal("cannot read the assertions")
	}
	return n
}

// A real assertion: listed for this process while held, gone once released.
func TestDarwinAssertionReal(t *testing.T) {
	b := newSleepBlocker()
	if n := ownAssertions(t); n != 0 {
		t.Fatalf("%d before", n)
	}
	if err := b.Hold(AwakeReason); err != nil {
		t.Fatal(err)
	}
	if err := b.Hold(AwakeReason); err != nil {
		t.Fatal(err)
	}
	if n := ownAssertions(t); n != 1 {
		t.Fatalf("%d while held", n)
	}
	if err := b.Release(); err != nil {
		t.Fatal(err)
	}
	if err := b.Release(); err != nil {
		t.Fatal(err)
	}
	if n := ownAssertions(t); n != 0 {
		t.Fatalf("%d after", n)
	}
	on, known := newPowerSource().OnBattery()
	t.Logf("power source: on battery %v, known %v", on, known)
}
