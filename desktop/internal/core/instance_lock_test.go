package core

import "testing"

// Two InstanceLocks in one process stand for two copies of the app: both
// flock and LockFileEx tell two opens of a file apart.
func TestInstanceLock(t *testing.T) {
	dir := t.TempDir()
	a, err := OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ran := false
	if !a.Alone(func() { ran = true }) || !ran {
		t.Fatal("alone, Alone refused")
	}
	if err := a.BeginUpdate(); err != nil {
		t.Fatal(err)
	}
	a.EndUpdate()
	b, err := OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.BeginUpdate(); err != ErrOtherCopies {
		t.Fatalf("with another copy: %v", err)
	}
	if a.Alone(func() { t.Fatal("ran with another copy") }) {
		t.Fatal("Alone with another copy")
	}
	b.Close()
	if err := a.BeginUpdate(); err != nil {
		t.Fatalf("after the other closed: %v", err)
	}
	// While a updates, no copy starts, and none may update.
	if _, err := OpenInstanceLockWait(dir, 0); err == nil {
		t.Fatal("a copy started during the update")
	}
	if err := a.BeginUpdate(); err != ErrOtherCopies {
		t.Fatalf("a second update: %v", err)
	}
	// The old copy lets go of running.lock before the new one starts; the
	// new one is not alone while the old still waits.
	a.ReleaseRunning()
	c, err := OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Alone(func() {}) {
		t.Fatal("alone while the old copy holds the update lock")
	}
	a.Close()
	if !c.Alone(func() {}) {
		t.Fatal("not alone once the old copy ended")
	}
	// Shared again after Alone: another copy starts.
	d, err := OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
}

// The stage holds the update lock only: other copies start, and the
// commit refuses while they run.
func TestInstanceLockStage(t *testing.T) {
	dir := t.TempDir()
	a, err := OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.CommitUpdate(); err == nil {
		t.Fatal("commit without a stage")
	}
	b, err := OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.BeginStage(); err != ErrOtherCopies {
		t.Fatalf("stage with another copy: %v", err)
	}
	b.Close()
	if err := a.BeginStage(); err != nil {
		t.Fatal(err)
	}
	if err := a.BeginStage(); err != ErrOtherCopies {
		t.Fatalf("a second stage: %v", err)
	}
	// A copy starts during the stage, and holds the commit off.
	c, err := OpenInstanceLockWait(dir, 0)
	if err != nil {
		t.Fatalf("a copy could not start during the stage: %v", err)
	}
	if err := a.CommitUpdate(); err != ErrOtherCopies {
		t.Fatalf("commit with another copy: %v", err)
	}
	if c.Alone(func() {}) {
		t.Fatal("alone while the stage holds the update lock")
	}
	c.Close()
	if err := a.CommitUpdate(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenInstanceLockWait(dir, 0); err == nil {
		t.Fatal("a copy started after the commit")
	}
	a.EndUpdate()
	d, err := OpenInstanceLockWait(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
}
