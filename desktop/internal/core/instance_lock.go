package core

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Every running copy of the app holds a shared lock on running.lock for its
// whole life. Its own update needs self-update.lock exclusively from its
// download (the stage) to its end, and running.lock exclusively from the
// moment it replaces the files (the commit): no other copy may run from the
// files it replaces. While the update only downloads and waits for the
// user's restart, which may take hours, running.lock stays shared, so
// another launch starts normally (the commit then refuses while it runs).
// The old copy lets go of running.lock just before it starts the new one,
// and holds self-update.lock until it ends, so the new copy removes what the
// old one left only once it is alone. Only one copy runs at all, its
// primary.lock says (primary.go): another launch shows the running copy's
// window instead, so a copy started meanwhile is rare; the commit still
// refuses while one holds running.lock.

const (
	runningLockName    = "running.lock"
	selfUpdateLockName = "self-update.lock"
	// lockOpenWait is how long a starting copy waits for the shared lock
	// while an update holds it.
	lockOpenWait = 3 * time.Second
)

// ErrOtherCopies is an update refused while other copies of the app run.
var ErrOtherCopies = errors.New("other Termote windows are open (another copy of the app runs): close them, then try again")

// errLocked is a lock another holder has.
var errLocked = errors.New("locked")

// InstanceLock is this copy's hold on the two lock files.
type InstanceLock struct {
	dir string
	mu  sync.Mutex
	run *os.File
	upd *os.File
	// prim is primary.lock while this copy is the primary (primary.go); ln
	// its channel, lnDone what closing it leaves to clean.
	prim   *os.File
	ln     net.Listener
	lnDone func()
	// onDump answers a dump line (SetDump); srv answers the channel.
	onDump func() (string, error)
	srv    *instanceServer
}

func openLockFile(dir, name string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, name), os.O_RDWR|os.O_CREATE, 0o600)
}

// OpenInstanceLock takes the shared lock in dir, waiting a moment while an
// update holds it.
func OpenInstanceLock(dir string) (*InstanceLock, error) {
	return OpenInstanceLockWait(dir, lockOpenWait)
}

// OpenInstanceLockWait is OpenInstanceLock waiting at most wait.
// Opening the file is tried again too: the Windows installer opens it for a
// moment with no sharing, to see whether a copy holds it.
func OpenInstanceLockWait(dir string, wait time.Duration) (*InstanceLock, error) {
	deadline := time.Now().Add(wait)
	var f *os.File
	for {
		var err error
		if f == nil {
			f, err = openLockFile(dir, runningLockName)
		}
		if err == nil {
			if err = lockFile(f, false); err == nil {
				return &InstanceLock{dir: dir, run: f}, nil
			}
		}
		if time.Now().After(deadline) {
			if f == nil {
				return nil, err
			}
			f.Close()
			return nil, errors.New("the app is updating itself: start it again in a moment")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// exclusive turns the running lock exclusive: false (still shared) while
// another copy holds it; l.mu held.
func (l *InstanceLock) exclusive() bool {
	if l.run == nil {
		return false
	}
	_ = unlockFile(l.run)
	if lockFile(l.run, true) == nil {
		return true
	}
	// Shared again: another copy holds it shared, which never stops ours.
	for lockFile(l.run, false) != nil {
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// shared turns the running lock back to shared; l.mu held.
func (l *InstanceLock) shared() {
	if l.run == nil {
		return
	}
	_ = unlockFile(l.run)
	for lockFile(l.run, false) != nil {
		time.Sleep(10 * time.Millisecond)
	}
}

// takeUpdate takes the update lock; l.mu held.
func (l *InstanceLock) takeUpdate() error {
	if l.upd != nil {
		return errLocked
	}
	f, err := openLockFile(l.dir, selfUpdateLockName)
	if err != nil {
		return err
	}
	if err := lockFile(f, true); err != nil {
		f.Close()
		return errLocked
	}
	l.upd = f
	return nil
}

// dropUpdate lets go of the update lock; l.mu held.
func (l *InstanceLock) dropUpdate() {
	if l.upd != nil {
		_ = unlockFile(l.upd)
		l.upd.Close()
		l.upd = nil
	}
}

// BeginUpdate takes both locks exclusively: ErrOtherCopies while another
// copy runs or updates.
func (l *InstanceLock) BeginUpdate() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.takeUpdate(); err != nil {
		return ErrOtherCopies
	}
	if !l.exclusive() {
		l.dropUpdate()
		return ErrOtherCopies
	}
	return nil
}

// BeginStage takes the update lock, once no other copy runs (checked once:
// the running lock stays shared, so a copy may start meanwhile):
// ErrOtherCopies while another copy runs or updates. CommitUpdate then turns
// the running lock exclusive, EndUpdate gives both back.
func (l *InstanceLock) BeginStage() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.takeUpdate(); err != nil {
		return ErrOtherCopies
	}
	if !l.exclusive() {
		l.dropUpdate()
		return ErrOtherCopies
	}
	l.shared()
	return nil
}

// CommitUpdate turns the running lock exclusive for an update BeginStage
// began: ErrOtherCopies while another copy runs (the running lock back to
// shared, the update lock still held: Staged.Commit keeps the stage).
func (l *InstanceLock) CommitUpdate() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.upd == nil {
		return errors.New("no update begun")
	}
	if !l.exclusive() {
		return ErrOtherCopies
	}
	return nil
}

// EndUpdate gives both back after an update that did not go on.
func (l *InstanceLock) EndUpdate() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.shared()
	l.dropUpdate()
}

// ReleaseRunning lets go of the running lock, primary.lock and the instance
// channel (the old copy, just before it starts the new one); the update lock
// stays held.
func (l *InstanceLock) ReleaseRunning() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.dropPrimaryLocked()
	if l.run != nil {
		_ = unlockFile(l.run)
		l.run.Close()
		l.run = nil
	}
}

// Alone runs fn when this copy holds both locks exclusively (no other copy
// runs, no old copy waits), then gives them back; false when it is not.
func (l *InstanceLock) Alone(fn func()) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.takeUpdate() != nil {
		return false
	}
	defer l.dropUpdate()
	if !l.exclusive() {
		return false
	}
	defer l.shared()
	fn()
	return true
}

// Close lets go of everything.
func (l *InstanceLock) Close() {
	l.ReleaseRunning()
	l.mu.Lock()
	l.dropUpdate()
	l.mu.Unlock()
}
